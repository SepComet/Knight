#nullable enable
using System;
using System.Collections.Generic;
using System.Globalization;
using System.IO;
using System.Net;
using System.Net.Http;
using System.Net.Http.Headers;
using System.Text;
using System.Text.Json;
using System.Threading;
using System.Threading.Tasks;

namespace SepCore.UI.Auth.Services;

/// <summary>玩家已持有角色信息（对齐 GET /api/v1/users/{uid}/profile）。</summary>
public sealed record OwnedCharacterData(
    uint CharacterId,
    int Level,
    int Exp,
    string AcquiredAt);

/// <summary>玩家局外养成档案（对齐 GET /api/v1/users/{uid}/profile）。</summary>
public sealed record UserProfileData(
    ulong Uid,
    string Name,
    int Coins,
    IReadOnlyList<OwnedCharacterData> Characters);

/// <summary>角色解锁结果（对齐 POST /api/v1/users/{uid}/characters/unlock）。</summary>
public sealed record UnlockCharacterResult(
    int Coins,
    OwnedCharacterData Character);

/// <summary>角色升级结果（对齐 POST /api/v1/users/{uid}/characters/upgrade）。</summary>
public sealed record UpgradeCharacterResult(
    int Coins,
    uint CharacterId,
    int Level);

/// <summary>排行榜单条记录（兼容 speedrun 与 kills 两种榜单）。</summary>
public sealed record LeaderboardEntryData(
    int Rank,
    string MatchId,
    int DurationSec,
    string Seed,
    IReadOnlyList<string> Players,
    string FinishedAt,
    ulong Uid,
    string Name,
    int TotalKills,
    int Matches)
{
    public string FormattedDuration
    {
        get
        {
            var sec = Math.Max(0, DurationSec);
            return $"{sec / 60:00}:{sec % 60:00}";
        }
    }
}

/// <summary>排行榜响应（对齐 GET /api/v1/leaderboard?type=speedrun|kills&amp;limit=20）。</summary>
public sealed record LeaderboardData(
    string Type,
    IReadOnlyList<LeaderboardEntryData> Entries);

/// <summary>服务端公开目录摘要（对齐 GET /api/v1/catalog）。</summary>
public sealed record RemoteCatalogData(
    int MaxCharacterLevel,
    int HpPerLevel,
    float DamageBonusPerLevel,
    int UpgradeCostPerLevel,
    int CharacterCount,
    int WeaponCount);

public sealed class AccountHttpException : Exception
{
    public HttpStatusCode? StatusCode { get; }
    public AccountHttpException(string message, HttpStatusCode? statusCode = null) : base(message)
        => StatusCode = statusCode;
}

/// <summary>
/// M4 局外养成/排行榜/目录 HTTP 客户端（纯 C#，可脱离 Godot 单元测试）。
/// 不持有 HttpClient 生命周期。
/// </summary>
public sealed class AccountHttpClient
{
    private readonly HttpClient _client;
    private readonly Uri _baseUri;
    private const int MaxResponseBytes = 256 * 1024;

    public AccountHttpClient(HttpClient client, Uri baseUri)
    {
        if (!baseUri.IsAbsoluteUri || (baseUri.Scheme != "http" && baseUri.Scheme != "https"))
            throw new ArgumentException("HTTP API address must be an absolute HTTP(S) URL.", nameof(baseUri));
        _client = client ?? throw new ArgumentNullException(nameof(client));
        _baseUri = baseUri;
    }

    public async Task<UserProfileData> GetProfileAsync(
        ulong uid,
        string token,
        CancellationToken cancellationToken = default)
    {
        ValidateAuth(uid, token);
        var endpoint = new Uri(_baseUri, $"/api/v1/users/{uid.ToString(CultureInfo.InvariantCulture)}/profile");
        using var doc = await SendJsonAsync(HttpMethod.Get, endpoint, token, bodyJson: null, cancellationToken);
        return ParseProfile(doc.RootElement);
    }

    public async Task<UnlockCharacterResult> UnlockCharacterAsync(
        ulong uid,
        string token,
        uint characterId,
        CancellationToken cancellationToken = default)
    {
        ValidateAuth(uid, token);
        if (characterId == 0)
            throw new ArgumentOutOfRangeException(nameof(characterId), "characterId must be positive.");
        var endpoint = new Uri(_baseUri, $"/api/v1/users/{uid.ToString(CultureInfo.InvariantCulture)}/characters/unlock");
        var payload = JsonSerializer.Serialize(new { character_id = characterId });
        using var doc = await SendJsonAsync(HttpMethod.Post, endpoint, token, payload, cancellationToken);
        return ParseUnlockResult(doc.RootElement);
    }

    public async Task<UpgradeCharacterResult> UpgradeCharacterAsync(
        ulong uid,
        string token,
        uint characterId,
        CancellationToken cancellationToken = default)
    {
        ValidateAuth(uid, token);
        if (characterId == 0)
            throw new ArgumentOutOfRangeException(nameof(characterId), "characterId must be positive.");
        var endpoint = new Uri(_baseUri, $"/api/v1/users/{uid.ToString(CultureInfo.InvariantCulture)}/characters/upgrade");
        var payload = JsonSerializer.Serialize(new { character_id = characterId });
        using var doc = await SendJsonAsync(HttpMethod.Post, endpoint, token, payload, cancellationToken);
        return ParseUpgradeResult(doc.RootElement);
    }

    public async Task<LeaderboardData> GetLeaderboardAsync(
        string type,
        int? limit = null,
        CancellationToken cancellationToken = default)
    {
        var boardType = string.Equals(type, "kills", StringComparison.OrdinalIgnoreCase) ? "kills" : "speedrun";
        var global = SepCore.Battle.GameCatalog.Global;
        var safeLimit = Math.Clamp(limit ?? global.LeaderboardDefaultLimit, 1, global.LeaderboardMaxLimit);
        var endpoint = new Uri(_baseUri, $"/api/v1/leaderboard?type={boardType}&limit={safeLimit}");
        using var doc = await SendJsonAsync(HttpMethod.Get, endpoint, token: null, bodyJson: null, cancellationToken);
        return ParseLeaderboard(doc.RootElement, boardType);
    }

    public async Task<RemoteCatalogData> GetCatalogAsync(CancellationToken cancellationToken = default)
    {
        var endpoint = new Uri(_baseUri, "/api/v1/catalog");
        using var doc = await SendJsonAsync(HttpMethod.Get, endpoint, token: null, bodyJson: null, cancellationToken);
        return ParseCatalog(doc.RootElement);
    }

    public static UserProfileData ParseProfile(JsonElement root)
    {
        if (root.ValueKind != JsonValueKind.Object)
            throw new AccountHttpException("档案数据格式错误");

        var uid = ReadUlong(root, "uid");
        var name = ReadString(root, "name");
        var coins = ReadInt(root, "coins");
        var chars = new List<OwnedCharacterData>();
        if (root.TryGetProperty("characters", out var arr) && arr.ValueKind == JsonValueKind.Array)
        {
            foreach (var item in arr.EnumerateArray())
            {
                if (item.ValueKind != JsonValueKind.Object)
                    continue;
                chars.Add(ParseOwnedCharacter(item));
            }
        }
        return new UserProfileData(uid, name, coins, Array.AsReadOnly(chars.ToArray()));
    }

    public static UnlockCharacterResult ParseUnlockResult(JsonElement root)
    {
        if (root.ValueKind != JsonValueKind.Object)
            throw new AccountHttpException("解锁响应格式错误");

        var coins = ReadInt(root, "coins");
        OwnedCharacterData character;
        if (root.TryGetProperty("character", out var charEl) && charEl.ValueKind == JsonValueKind.Object)
            character = ParseOwnedCharacter(charEl);
        else
            character = new OwnedCharacterData(ReadUint(root, "character_id"), Math.Max(1, ReadInt(root, "level")), 0, "");
        return new UnlockCharacterResult(coins, character);
    }

    public static UpgradeCharacterResult ParseUpgradeResult(JsonElement root)
    {
        if (root.ValueKind != JsonValueKind.Object)
            throw new AccountHttpException("升级响应格式错误");

        return new UpgradeCharacterResult(
            Coins: ReadInt(root, "coins"),
            CharacterId: ReadUint(root, "character_id"),
            Level: ReadInt(root, "level"));
    }

    public static LeaderboardData ParseLeaderboard(JsonElement root, string fallbackType = "speedrun")
    {
        if (root.ValueKind != JsonValueKind.Object)
            return new LeaderboardData(fallbackType, Array.Empty<LeaderboardEntryData>());

        var type = ReadString(root, "type");
        if (string.IsNullOrWhiteSpace(type))
            type = fallbackType;

        var list = new List<LeaderboardEntryData>();
        if (root.TryGetProperty("entries", out var entriesEl) && entriesEl.ValueKind == JsonValueKind.Array)
        {
            foreach (var item in entriesEl.EnumerateArray())
            {
                if (item.ValueKind != JsonValueKind.Object)
                    continue;

                var players = new List<string>();
                if (item.TryGetProperty("players", out var playersEl) && playersEl.ValueKind == JsonValueKind.Array)
                {
                    foreach (var p in playersEl.EnumerateArray())
                    {
                        if (p.ValueKind == JsonValueKind.String)
                            players.Add(p.GetString() ?? "");
                    }
                }

                list.Add(new LeaderboardEntryData(
                    Rank: ReadInt(item, "rank"),
                    MatchId: ReadStringOrNumber(item, "match_id"),
                    DurationSec: ReadInt(item, "duration_sec"),
                    Seed: ReadStringOrNumber(item, "seed"),
                    Players: Array.AsReadOnly(players.ToArray()),
                    FinishedAt: ReadStringOrNumber(item, "finished_at"),
                    Uid: ReadUlong(item, "uid"),
                    Name: ReadString(item, "name"),
                    TotalKills: ReadInt(item, "total_kills"),
                    Matches: ReadInt(item, "matches")));
            }
        }

        return new LeaderboardData(type, Array.AsReadOnly(list.ToArray()));
    }

    public static RemoteCatalogData ParseCatalog(JsonElement root)
    {
        if (root.ValueKind != JsonValueKind.Object)
            throw new AccountHttpException("目录响应格式错误");

        var charCount = root.TryGetProperty("characters", out var charsEl) && charsEl.ValueKind == JsonValueKind.Array
            ? charsEl.GetArrayLength()
            : 0;
        var weaponCount = root.TryGetProperty("weapons", out var weaponsEl) && weaponsEl.ValueKind == JsonValueKind.Array
            ? weaponsEl.GetArrayLength()
            : 0;

        return new RemoteCatalogData(
            MaxCharacterLevel: ReadInt(root, "max_character_level"),
            HpPerLevel: ReadInt(root, "hp_per_level"),
            DamageBonusPerLevel: ReadFloat(root, "damage_bonus_per_level"),
            UpgradeCostPerLevel: ReadInt(root, "upgrade_cost_per_level"),
            CharacterCount: charCount,
            WeaponCount: weaponCount);
    }

    private static OwnedCharacterData ParseOwnedCharacter(JsonElement obj)
    {
        return new OwnedCharacterData(
            CharacterId: ReadUint(obj, "character_id"),
            Level: Math.Max(1, ReadInt(obj, "level")),
            Exp: ReadInt(obj, "exp"),
            AcquiredAt: ReadStringOrNumber(obj, "acquired_at"));
    }

    private async Task<JsonDocument> SendJsonAsync(
        HttpMethod method,
        Uri endpoint,
        string? token,
        string? bodyJson,
        CancellationToken cancellationToken)
    {
        using var request = new HttpRequestMessage(method, endpoint);
        if (!string.IsNullOrWhiteSpace(token))
            request.Headers.Authorization = new AuthenticationHeaderValue("Bearer", token);
        if (bodyJson != null)
            request.Content = new StringContent(bodyJson, Encoding.UTF8, "application/json");

        using var response = await _client.SendAsync(request, HttpCompletionOption.ResponseHeadersRead, cancellationToken);
        await using var stream = await response.Content.ReadAsStreamAsync(cancellationToken);
        using var body = new MemoryStream();
        var buffer = new byte[4096];
        int count;
        while ((count = await stream.ReadAsync(buffer.AsMemory(), cancellationToken)) > 0)
        {
            if (body.Length + count > MaxResponseBytes)
                throw new AccountHttpException("服务端响应过大，请重试");
            body.Write(buffer, 0, count);
        }

        var rawBytes = body.ToArray();
        if (response.StatusCode != HttpStatusCode.OK)
        {
            var serverMessage = TryExtractErrorMessage(rawBytes);
            throw new AccountHttpException(
                !string.IsNullOrWhiteSpace(serverMessage) ? serverMessage : MapStatusMessage(response.StatusCode),
                response.StatusCode);
        }

        try
        {
            return JsonDocument.Parse(rawBytes);
        }
        catch (JsonException)
        {
            throw new AccountHttpException("服务端返回的数据格式错误");
        }
    }

    private static string MapStatusMessage(HttpStatusCode statusCode) => statusCode switch
    {
        HttpStatusCode.Unauthorized => "登录态已失效，请重新登录",
        HttpStatusCode.Forbidden => "无权执行该操作",
        HttpStatusCode.NotFound => "目标角色或接口不存在",
        HttpStatusCode.Conflict => "蓝币不足或状态冲突",
        HttpStatusCode.BadRequest => "请求参数无效",
        _ => $"请求失败 ({(int)statusCode})，请稍后重试",
    };

    private static string? TryExtractErrorMessage(byte[] rawBytes)
    {
        if (rawBytes.Length == 0)
            return null;
        try
        {
            using var doc = JsonDocument.Parse(rawBytes);
            if (doc.RootElement.ValueKind == JsonValueKind.Object)
            {
                if (doc.RootElement.TryGetProperty("error", out var err) && err.ValueKind == JsonValueKind.String)
                    return err.GetString();
                if (doc.RootElement.TryGetProperty("message", out var msg) && msg.ValueKind == JsonValueKind.String)
                    return msg.GetString();
            }
        }
        catch (JsonException)
        {
            // Ignore non-JSON error body.
        }
        return null;
    }

    private static void ValidateAuth(ulong uid, string token)
    {
        if (uid == 0)
            throw new ArgumentOutOfRangeException(nameof(uid), "UID must be positive.");
        if (string.IsNullOrWhiteSpace(token))
            throw new ArgumentException("Bearer token is required.", nameof(token));
    }

    private static string ReadString(JsonElement obj, string prop)
    {
        if (!obj.TryGetProperty(prop, out var el) || el.ValueKind != JsonValueKind.String)
            return "";
        return el.GetString() ?? "";
    }

    private static string ReadStringOrNumber(JsonElement obj, string prop)
    {
        if (!obj.TryGetProperty(prop, out var el))
            return "";
        return el.ValueKind switch
        {
            JsonValueKind.String => el.GetString() ?? "",
            JsonValueKind.Number => el.GetRawText(),
            _ => "",
        };
    }

    private static int ReadInt(JsonElement obj, string prop)
    {
        if (!obj.TryGetProperty(prop, out var el))
            return 0;
        if (el.ValueKind == JsonValueKind.Number && el.TryGetInt32(out var val))
            return val;
        if (el.ValueKind == JsonValueKind.String && int.TryParse(el.GetString(), NumberStyles.Integer, CultureInfo.InvariantCulture, out var parsed))
            return parsed;
        return 0;
    }

    private static uint ReadUint(JsonElement obj, string prop)
    {
        if (!obj.TryGetProperty(prop, out var el))
            return 0;
        if (el.ValueKind == JsonValueKind.Number && el.TryGetUInt32(out var val))
            return val;
        if (el.ValueKind == JsonValueKind.String && uint.TryParse(el.GetString(), NumberStyles.None, CultureInfo.InvariantCulture, out var parsed))
            return parsed;
        return 0;
    }

    private static ulong ReadUlong(JsonElement obj, string prop)
    {
        if (!obj.TryGetProperty(prop, out var el))
            return 0;
        if (el.ValueKind == JsonValueKind.Number && el.TryGetUInt64(out var val))
            return val;
        if (el.ValueKind == JsonValueKind.String && ulong.TryParse(el.GetString(), NumberStyles.None, CultureInfo.InvariantCulture, out var parsed))
            return parsed;
        return 0;
    }

    private static float ReadFloat(JsonElement obj, string prop)
    {
        if (!obj.TryGetProperty(prop, out var el))
            return 0f;
        if (el.ValueKind == JsonValueKind.Number && el.TryGetSingle(out var val))
            return val;
        if (el.ValueKind == JsonValueKind.String && float.TryParse(el.GetString(), NumberStyles.Float, CultureInfo.InvariantCulture, out var parsed))
            return parsed;
        return 0f;
    }
}
