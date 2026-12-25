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
using SepCore.Battle;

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

/// <summary>服务端公开目录摘要与热更覆盖数据（对齐 GET /api/v1/catalog）。</summary>
public sealed record RemoteCatalogData(
    int MaxCharacterLevel,
    int HpPerLevel,
    float DamageBonusPerLevel,
    int UpgradeCostPerLevel,
    int CharacterCount,
    int WeaponCount,
    ulong ConfigVersion = 1,
    CatalogRuntimeParams? RuntimeParams = null,
    IReadOnlyList<CharacterCatalogOverride>? Characters = null,
    IReadOnlyList<WeaponCatalogOverride>? Weapons = null,
    string? ETag = null,
    IReadOnlyList<int>? UpgradeCosts = null,
    int? Lv2HpBonus = null,
    int? Lv3ShieldBonus = null,
    int? Lv4EnergyBonus = null,
    float? Lv5SkillCooldownScale = null,
    float? Lv7DamageBonus = null,
    float? Lv7CritBonus = null)
{
    public CatalogRuntimeParams EffectiveRuntimeParams => RuntimeParams ?? new CatalogRuntimeParams();
    public IReadOnlyList<CharacterCatalogOverride> CharacterOverrides => Characters ?? Array.Empty<CharacterCatalogOverride>();
    public IReadOnlyList<WeaponCatalogOverride> WeaponOverrides => Weapons ?? Array.Empty<WeaponCatalogOverride>();

    public RemoteCatalogPatch ToCatalogPatch() => new(
        ConfigVersion: ConfigVersion > 0 ? ConfigVersion : 1UL,
        RuntimeParams: EffectiveRuntimeParams,
        MaxCharacterLevel: MaxCharacterLevel > 0 ? MaxCharacterLevel : null,
        HpPerLevel: HpPerLevel > 0 ? HpPerLevel : null,
        DamageBonusPerLevel: float.IsFinite(DamageBonusPerLevel) && DamageBonusPerLevel > 0f ? DamageBonusPerLevel : null,
        UpgradeCostPerLevel: UpgradeCostPerLevel > 0 ? UpgradeCostPerLevel : null,
        Characters: CharacterOverrides,
        Weapons: WeaponOverrides,
        ETag: ETag,
        UpgradeCosts: UpgradeCosts,
        Lv2HpBonus: Lv2HpBonus,
        Lv3ShieldBonus: Lv3ShieldBonus,
        Lv4EnergyBonus: Lv4EnergyBonus,
        Lv5SkillCooldownScale: Lv5SkillCooldownScale,
        Lv7DamageBonus: Lv7DamageBonus,
        Lv7CritBonus: Lv7CritBonus);
}

/// <summary>条件请求 GET /api/v1/catalog 的结果（支持 ETag 与 304 Not Modified）。</summary>
public sealed record RemoteCatalogFetchResult(
    bool NotModified,
    string? ETag,
    RemoteCatalogData? Catalog);

/// <summary>目录同步至 <see cref="GameCatalog"/> 的执行结果。</summary>
public sealed record CatalogSyncOutcome(
    bool Updated,
    bool NotModified,
    ulong ConfigVersion,
    string? ETag);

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

    /// <summary>最近一次 /api/v1/catalog 响应缓存的 ETag。</summary>
    public string? CachedCatalogETag { get; private set; }

    /// <summary>最近一次 /api/v1/catalog 响应缓存的配置版本号。</summary>
    public ulong CachedCatalogVersion { get; private set; }

    public AccountHttpClient(HttpClient client, Uri baseUri)
    {
        if (!baseUri.IsAbsoluteUri || (baseUri.Scheme != "http" && baseUri.Scheme != "https"))
            throw new ArgumentException("HTTP API address must be an absolute HTTP(S) URL.", nameof(baseUri));
        _client = client ?? throw new ArgumentNullException(nameof(client));
        _baseUri = baseUri;
    }

    public void ClearCatalogCache()
    {
        CachedCatalogETag = null;
        CachedCatalogVersion = 0;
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
        var result = await FetchCatalogCoreAsync(ifNoneMatch: null, cancellationToken).ConfigureAwait(false);
        return result.Catalog ?? throw new AccountHttpException("服务端目录响应为空");
    }

    /// <summary>
    /// 条件拉取服务端目录（支持 ETag / If-None-Match 与 304 Not Modified）。
    /// 当未显式传入 <paramref name="ifNoneMatch"/> 时，自动使用本实例已缓存的 ETag 或版本号。
    /// </summary>
    public Task<RemoteCatalogFetchResult> FetchCatalogAsync(
        string? ifNoneMatch = null,
        CancellationToken cancellationToken = default)
    {
        var effectiveETag = !string.IsNullOrWhiteSpace(ifNoneMatch)
            ? ifNoneMatch.Trim()
            : !string.IsNullOrWhiteSpace(CachedCatalogETag)
                ? CachedCatalogETag
                : CachedCatalogVersion > 0
                    ? $"\"v{CachedCatalogVersion}\""
                    : null;
        return FetchCatalogCoreAsync(effectiveETag, cancellationToken);
    }

    /// <summary>
    /// 拉取服务端热更目录并直接应用到 <see cref="GameCatalog"/>。
    /// 若服务端返回 304 Not Modified，直接跳过 JSON 解析与覆盖写入。
    /// </summary>
    public async Task<CatalogSyncOutcome> SyncCatalogAsync(CancellationToken cancellationToken = default)
    {
        var cachedETag = GameCatalog.CurrentETag ?? CachedCatalogETag;
        var fetched = await FetchCatalogAsync(cachedETag, cancellationToken);
        if (fetched.NotModified)
        {
            var ver = GameCatalog.CurrentConfigVersion > 0 ? GameCatalog.CurrentConfigVersion : CachedCatalogVersion;
            return new CatalogSyncOutcome(
                Updated: false,
                NotModified: true,
                ConfigVersion: ver,
                ETag: fetched.ETag ?? cachedETag);
        }

        var catalog = fetched.Catalog ?? throw new AccountHttpException("服务端目录响应为空");
        GameCatalog.ApplyRemoteOverrides(catalog.ToCatalogPatch());
        return new CatalogSyncOutcome(
            Updated: true,
            NotModified: false,
            ConfigVersion: GameCatalog.CurrentConfigVersion,
            ETag: GameCatalog.CurrentETag);
    }

    private async Task<RemoteCatalogFetchResult> FetchCatalogCoreAsync(
        string? ifNoneMatch,
        CancellationToken cancellationToken)
    {
        var endpoint = new Uri(_baseUri, "/api/v1/catalog");
        using var request = new HttpRequestMessage(HttpMethod.Get, endpoint);
        if (!string.IsNullOrWhiteSpace(ifNoneMatch))
            request.Headers.TryAddWithoutValidation("If-None-Match", ifNoneMatch);

        using var response = await _client.SendAsync(request, HttpCompletionOption.ResponseHeadersRead, cancellationToken).ConfigureAwait(false);
        var responseETag = ExtractETag(response);

        if (response.StatusCode == HttpStatusCode.NotModified)
        {
            var effectiveETag = !string.IsNullOrWhiteSpace(responseETag) ? responseETag : ifNoneMatch;
            if (!string.IsNullOrWhiteSpace(effectiveETag))
                CachedCatalogETag = effectiveETag;
            return new RemoteCatalogFetchResult(NotModified: true, ETag: effectiveETag, Catalog: null);
        }

        var rawBytes = await ReadBoundedResponseBytesAsync(response, cancellationToken).ConfigureAwait(false);
        if (response.StatusCode != HttpStatusCode.OK)
        {
            var serverMessage = TryExtractErrorMessage(rawBytes);
            throw new AccountHttpException(
                !string.IsNullOrWhiteSpace(serverMessage) ? serverMessage : MapStatusMessage(response.StatusCode),
                response.StatusCode);
        }

        JsonDocument doc;
        try
        {
            doc = JsonDocument.Parse(rawBytes);
        }
        catch (JsonException)
        {
            throw new AccountHttpException("服务端返回的数据格式错误");
        }

        using (doc)
        {
            var catalog = ParseCatalog(doc.RootElement, responseETag);
            CachedCatalogVersion = catalog.ConfigVersion;
            CachedCatalogETag = !string.IsNullOrWhiteSpace(catalog.ETag)
                ? catalog.ETag
                : catalog.ConfigVersion > 0
                    ? $"\"v{catalog.ConfigVersion}\""
                    : null;
            return new RemoteCatalogFetchResult(NotModified: false, ETag: CachedCatalogETag, Catalog: catalog);
        }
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

    public static RemoteCatalogData ParseCatalog(JsonElement root, string? etag = null)
    {
        if (root.ValueKind != JsonValueKind.Object)
            throw new AccountHttpException("目录响应格式错误");

        var configVersion = ReadNullableUlong(root, "config_version") is > 0 and var ver ? ver : 1UL;
        var minPlayers = 2;
        var coinMultiplier = 1.0;
        if (root.TryGetProperty("runtime_params", out var rtEl) && rtEl.ValueKind == JsonValueKind.Object)
        {
            if (ReadNullableInt(rtEl, "min_players") is > 0 and var mp)
                minPlayers = mp;
            if (ReadNullableDouble(rtEl, "coin_multiplier") is var cm && cm.HasValue && double.IsFinite(cm.Value) && cm.Value > 0)
                coinMultiplier = cm.Value;
        }

        var charCount = 0;
        var characters = new List<CharacterCatalogOverride>();
        if (root.TryGetProperty("characters", out var charsEl) && charsEl.ValueKind == JsonValueKind.Array)
        {
            charCount = charsEl.GetArrayLength();
            foreach (var item in charsEl.EnumerateArray())
            {
                if (item.ValueKind != JsonValueKind.Object)
                    continue;
                var id = ReadUint(item, "id");
                if (id == 0)
                    continue;

                characters.Add(new CharacterCatalogOverride(
                    Id: id,
                    CodeName: ReadNullableString(item, "name"),
                    DisplayName: ReadNullableString(item, "display_name"),
                    InitiallyOwned: ReadNullableBool(item, "initially_owned"),
                    DefaultWeaponId: ReadNullableUint(item, "default_weapon_id"),
                    BaseHp: ReadNullableInt(item, "base_hp"),
                    BaseShield: ReadNullableInt(item, "base_shield"),
                    BaseEnergy: ReadNullableInt(item, "base_energy"),
                    Speed: ReadNullableFloat(item, "speed"),
                    ColliderRadius: ReadNullableFloat(item, "collider_radius"),
                    SkillId: ReadNullableUint(item, "skill_id"),
                    SkillName: ReadNullableString(item, "skill_name"),
                    UnlockCost: ReadNullableInt(item, "unlock_cost"),
                    ShieldRegenDelay: ReadNullableFloat(item, "shield_regen_delay"),
                    ShieldRegenInterval: ReadNullableFloat(item, "shield_regen_interval"),
                    ShieldRegenAmount: ReadNullableInt(item, "shield_regen_amount"),
                    ShieldOverflowProtection: ReadNullableBool(item, "shield_overflow_protection"),
                    Description: ReadNullableString(item, "description"),
                    BaseCrit: ReadNullableFloat(item, "base_crit"),
                    PassiveId: ReadNullableInt(item, "passive_id"),
                    PassiveName: ReadNullableString(item, "passive_name"),
                    PassiveDescription: ReadNullableString(item, "passive_description")));
            }
        }

        var weaponCount = 0;
        var weapons = new List<WeaponCatalogOverride>();
        if (root.TryGetProperty("weapons", out var weaponsEl) && weaponsEl.ValueKind == JsonValueKind.Array)
        {
            weaponCount = weaponsEl.GetArrayLength();
            foreach (var item in weaponsEl.EnumerateArray())
            {
                if (item.ValueKind != JsonValueKind.Object)
                    continue;
                var id = ReadUint(item, "id");
                if (id == 0)
                    continue;

                var pellets = ReadNullableInt(item, "pellets") ?? ReadNullableInt(item, "pellet_count");
                weapons.Add(new WeaponCatalogOverride(
                    Id: id,
                    CodeName: ReadNullableString(item, "name"),
                    DisplayName: ReadNullableString(item, "display_name"),
                    Description: ReadNullableString(item, "description"),
                    Rarity: ReadNullableInt(item, "rarity"),
                    ShopPrice: ReadNullableInt(item, "shop_price"),
                    CooldownSec: ReadNullableFloat(item, "cooldown_sec"),
                    Damage: ReadNullableInt(item, "damage"),
                    ProjectileSpeed: ReadNullableFloat(item, "projectile_speed"),
                    Range: ReadNullableFloat(item, "range"),
                    PelletCount: pellets,
                    SpreadDeg: ReadNullableFloat(item, "spread_deg"),
                    PierceCount: ReadNullableInt(item, "pierce_count"),
                    SplashRadius: ReadNullableFloat(item, "splash_radius"),
                    EnergyCost: ReadNullableInt(item, "energy_cost"),
                    Category: ReadNullableInt(item, "category"),
                    InaccuracyDeg: ReadNullableFloat(item, "inaccuracy_deg"),
                    CritRate: ReadNullableFloat(item, "crit_rate"),
                    BounceCount: ReadNullableInt(item, "bounce_count"),
                    CanDestroyBullets: ReadNullableBool(item, "can_destroy_bullets"),
                    MeleeArcDeg: ReadNullableFloat(item, "melee_arc_deg"),
                    MeleeHalfWidth: ReadNullableFloat(item, "melee_half_width"),
                    LungeDistance: ReadNullableFloat(item, "lunge_distance"),
                    KnockbackForce: ReadNullableFloat(item, "knockback_force"),
                    ChainRadius: ReadNullableFloat(item, "chain_radius"),
                    HomingTurnRateDeg: ReadNullableFloat(item, "homing_turn_rate_deg"),
                    ChargeMaxSec: ReadNullableFloat(item, "charge_max_sec"),
                    ElementType: ReadNullableInt(item, "element_type"),
                    SpecialValue: ReadNullableFloat(item, "special_value")));
            }
        }

        var maxCharacterLevel = ReadInt(root, "max_character_level");
        var expectedUpgradeCostCount = (maxCharacterLevel > 0 ? maxCharacterLevel : GameCatalog.MaxCharacterLevel) - 1;
        IReadOnlyList<int>? upgradeCosts = null;
        if (root.TryGetProperty("upgrade_costs", out var costsEl) && costsEl.ValueKind == JsonValueKind.Array)
        {
            var valid = expectedUpgradeCostCount > 0 && costsEl.GetArrayLength() == expectedUpgradeCostCount;
            var parsedCosts = valid ? new List<int>(expectedUpgradeCostCount) : null;
            if (valid && parsedCosts != null)
            {
                foreach (var c in costsEl.EnumerateArray())
                {
                    if (c.ValueKind != JsonValueKind.Number || !c.TryGetInt32(out var cv) || cv <= 0)
                    {
                        valid = false;
                        break;
                    }
                    parsedCosts.Add(cv);
                }
            }
            if (valid && parsedCosts != null && parsedCosts.Count == expectedUpgradeCostCount)
                upgradeCosts = Array.AsReadOnly(parsedCosts.ToArray());
        }

        var normalizedETag = !string.IsNullOrWhiteSpace(etag)
            ? etag.Trim()
            : $"\"v{configVersion}\"";

        return new RemoteCatalogData(
            MaxCharacterLevel: maxCharacterLevel,
            HpPerLevel: ReadInt(root, "hp_per_level"),
            DamageBonusPerLevel: ReadFloat(root, "damage_bonus_per_level"),
            UpgradeCostPerLevel: ReadInt(root, "upgrade_cost_per_level"),
            CharacterCount: charCount,
            WeaponCount: weaponCount,
            ConfigVersion: configVersion,
            RuntimeParams: new CatalogRuntimeParams(minPlayers, coinMultiplier),
            Characters: Array.AsReadOnly(characters.ToArray()),
            Weapons: Array.AsReadOnly(weapons.ToArray()),
            ETag: normalizedETag,
            UpgradeCosts: upgradeCosts,
            Lv2HpBonus: ReadNullableInt(root, "lv2_hp_bonus"),
            Lv3ShieldBonus: ReadNullableInt(root, "lv3_shield_bonus"),
            Lv4EnergyBonus: ReadNullableInt(root, "lv4_energy_bonus"),
            Lv5SkillCooldownScale: ReadNullableFloat(root, "lv5_skill_cooldown_scale"),
            Lv7DamageBonus: ReadNullableFloat(root, "lv7_damage_bonus"),
            Lv7CritBonus: ReadNullableFloat(root, "lv7_crit_bonus"));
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
        var rawBytes = await ReadBoundedResponseBytesAsync(response, cancellationToken);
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

    private static async Task<byte[]> ReadBoundedResponseBytesAsync(
        HttpResponseMessage response,
        CancellationToken cancellationToken)
    {
        await using var stream = await response.Content.ReadAsStreamAsync(cancellationToken).ConfigureAwait(false);
        using var body = new MemoryStream();
        var buffer = new byte[4096];
        int count;
        while ((count = await stream.ReadAsync(buffer.AsMemory(), cancellationToken).ConfigureAwait(false)) > 0)
        {
            if (body.Length + count > MaxResponseBytes)
                throw new AccountHttpException("服务端响应过大，请重试");
            body.Write(buffer, 0, count);
        }
        return body.ToArray();
    }

    private static string? ExtractETag(HttpResponseMessage response)
    {
        if (response.Headers.ETag != null)
            return response.Headers.ETag.ToString();
        if (response.Headers.TryGetValues("ETag", out var values))
        {
            foreach (var v in values)
            {
                if (!string.IsNullOrWhiteSpace(v))
                    return v.Trim();
            }
        }
        return null;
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

    private static string? ReadNullableString(JsonElement obj, string prop)
    {
        if (!obj.TryGetProperty(prop, out var el) || el.ValueKind != JsonValueKind.String)
            return null;
        return el.GetString();
    }

    private static bool? ReadNullableBool(JsonElement obj, string prop)
    {
        if (!obj.TryGetProperty(prop, out var el))
            return null;
        if (el.ValueKind == JsonValueKind.True)
            return true;
        if (el.ValueKind == JsonValueKind.False)
            return false;
        return null;
    }

    private static int? ReadNullableInt(JsonElement obj, string prop)
    {
        if (!obj.TryGetProperty(prop, out var el))
            return null;
        if (el.ValueKind == JsonValueKind.Number && el.TryGetInt32(out var val))
            return val;
        if (el.ValueKind == JsonValueKind.String && int.TryParse(el.GetString(), NumberStyles.Integer, CultureInfo.InvariantCulture, out var parsed))
            return parsed;
        return null;
    }

    private static uint? ReadNullableUint(JsonElement obj, string prop)
    {
        if (!obj.TryGetProperty(prop, out var el))
            return null;
        if (el.ValueKind == JsonValueKind.Number && el.TryGetUInt32(out var val))
            return val;
        if (el.ValueKind == JsonValueKind.String && uint.TryParse(el.GetString(), NumberStyles.None, CultureInfo.InvariantCulture, out var parsed))
            return parsed;
        return null;
    }

    private static ulong? ReadNullableUlong(JsonElement obj, string prop)
    {
        if (!obj.TryGetProperty(prop, out var el))
            return null;
        if (el.ValueKind == JsonValueKind.Number && el.TryGetUInt64(out var val))
            return val;
        if (el.ValueKind == JsonValueKind.String && ulong.TryParse(el.GetString(), NumberStyles.None, CultureInfo.InvariantCulture, out var parsed))
            return parsed;
        return null;
    }

    private static float? ReadNullableFloat(JsonElement obj, string prop)
    {
        if (!obj.TryGetProperty(prop, out var el))
            return null;
        if (el.ValueKind == JsonValueKind.Number && el.TryGetSingle(out var val))
            return val;
        if (el.ValueKind == JsonValueKind.String && float.TryParse(el.GetString(), NumberStyles.Float, CultureInfo.InvariantCulture, out var parsed))
            return parsed;
        return null;
    }

    private static double? ReadNullableDouble(JsonElement obj, string prop)
    {
        if (!obj.TryGetProperty(prop, out var el))
            return null;
        if (el.ValueKind == JsonValueKind.Number && el.TryGetDouble(out var val))
            return val;
        if (el.ValueKind == JsonValueKind.String && double.TryParse(el.GetString(), NumberStyles.Float, CultureInfo.InvariantCulture, out var parsed))
            return parsed;
        return null;
    }
}
