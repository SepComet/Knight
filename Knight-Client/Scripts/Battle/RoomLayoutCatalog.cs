#nullable enable
using System;
using System.Collections.Generic;
using System.IO;
using System.Text.Json;
using SepCore.Map;

namespace SepCore.Battle;

/// <summary>门方向位（与协议 doors_mask 位定义一致：N=1, S=2, E=4, W=8）。</summary>
public static class RoomDoorDirection
{
    public const uint North = 1u;
    public const uint South = 2u;
    public const uint East = 4u;
    public const uint West = 8u;
    public const uint All = North | South | East | West;

    /// <summary>碰撞迭代顺序 N,S,E,W（契约 §4，与服务端一致）。</summary>
    public static IReadOnlyList<uint> CollisionOrder { get; } = Array.AsReadOnly(new[] { North, South, East, West });

    public static string ToKey(uint dirBit) => dirBit switch
    {
        North => "N",
        South => "S",
        East => "E",
        West => "W",
        _ => throw new ArgumentOutOfRangeException(nameof(dirBit), dirBit, "非法门方向位"),
    };

    /// <summary>
    /// 门挡板生效规则（契约 §4，与服务端逐字一致）：该方向无邻居或门未打开时挡板生效。
    /// </summary>
    public static bool IsBlockerActive(uint doorsMask, uint dirBit, bool doorOpen)
        => (doorsMask & dirBit) == 0 || !doorOpen;
}

/// <summary>整数格坐标（世界格 [x, y] 覆盖 [x, x+1) × [y, y+1)）。</summary>
public readonly record struct RoomCell(int X, int Y);

/// <summary>单个方向门洞的烘焙数据。</summary>
public sealed class RoomDoorLayout
{
    public RoomDoorLayout(uint dirBit, IReadOnlyList<RoomCell> cells, IReadOnlyList<BattleWallAabb> blockers, BattleWallAabb trigger)
    {
        DirBit = dirBit;
        Cells = cells;
        Blockers = blockers;
        Trigger = trigger;
    }

    public uint DirBit { get; }
    public IReadOnlyList<RoomCell> Cells { get; }
    public IReadOnlyList<BattleWallAabb> Blockers { get; }
    public BattleWallAabb Trigger { get; }
}

public readonly record struct RoomEnemySpawn(BattleVec2 Position, uint ConfigId, bool Elite, bool Boss);

public readonly record struct RoomConfigPoint(BattleVec2 Position, uint ConfigId);

/// <summary>单个房间的烘焙布局（对应 room_layouts.json 中 rooms[] 的一项，契约 §3）。</summary>
public sealed class RoomLayout
{
    internal RoomLayout(
        uint id,
        string name,
        string displayName,
        BattleRoomKind role,
        int width,
        int height,
        IReadOnlyList<string> solid,
        IReadOnlyList<BattleWallAabb> walls,
        IReadOnlyDictionary<uint, RoomDoorLayout> doors,
        IReadOnlyDictionary<string, IReadOnlyList<BattleVec2>> entrySpawns,
        IReadOnlyList<RoomEnemySpawn> enemies,
        IReadOnlyList<RoomConfigPoint> pickups,
        IReadOnlyList<BattleVec2> shopStands,
        IReadOnlyList<RoomConfigPoint> ores,
        BattleWallAabb? portalZone,
        BattleVec2? rewardChest)
    {
        Id = id;
        Name = name;
        DisplayName = displayName;
        Role = role;
        Width = width;
        Height = height;
        Solid = solid;
        Walls = walls;
        Doors = doors;
        EntrySpawns = entrySpawns;
        Enemies = enemies;
        Pickups = pickups;
        ShopStands = shopStands;
        Ores = ores;
        PortalZone = portalZone;
        RewardChest = rewardChest;
    }

    public uint Id { get; }
    public string Name { get; }
    public string DisplayName { get; }
    public BattleRoomKind Role { get; }
    public int Width { get; }
    public int Height { get; }
    public IReadOnlyList<string> Solid { get; }

    /// <summary>静态墙（贪心合并后的矩形，顺序即碰撞迭代顺序）。</summary>
    public IReadOnlyList<BattleWallAabb> Walls { get; }

    /// <summary>按方向位索引的 4 个门洞。</summary>
    public IReadOnlyDictionary<uint, RoomDoorLayout> Doors { get; }

    /// <summary>入口出生点：键为 start / N / S / E / W。</summary>
    public IReadOnlyDictionary<string, IReadOnlyList<BattleVec2>> EntrySpawns { get; }
    public IReadOnlyList<RoomEnemySpawn> Enemies { get; }
    public IReadOnlyList<RoomConfigPoint> Pickups { get; }
    public IReadOnlyList<BattleVec2> ShopStands { get; }
    public IReadOnlyList<RoomConfigPoint> Ores { get; }
    public BattleWallAabb? PortalZone { get; }
    public BattleVec2? RewardChest { get; }

    public RoomDoorLayout GetDoor(uint dirBit)
        => Doors.TryGetValue(dirBit, out var door)
            ? door
            : throw new ArgumentOutOfRangeException(nameof(dirBit), dirBit, $"房间 {Id} 缺少该方向门洞");
}

/// <summary>
/// 房间布局目录（纯 C#，System.Text.Json 解析烘焙产物 <c>room_layouts.json</c>）。
/// 运行时由 <see cref="SepCore.Procedure.ProcedureLaunch"/> 从 <c>res://DataTable/room_layouts.json</c> 装配；
/// 单元测试直接读取磁盘上的同一文件。几何契约见 <c>Docs/room-layout-bake.md</c>。
/// </summary>
public sealed class RoomLayoutCatalog
{
    public const int SupportedSchemaVersion = 1;
    public const string GodotResourcePath = "res://DataTable/room_layouts.json";

    private static RoomLayoutCatalog? _current;

    private readonly Dictionary<uint, RoomLayout> _byId;

    private RoomLayoutCatalog(int schemaVersion, float tileSizePixels, string layoutHash, string sourceHash, IReadOnlyList<RoomLayout> rooms)
    {
        SchemaVersion = schemaVersion;
        TileSizePixels = tileSizePixels;
        LayoutHash = layoutHash;
        SourceHash = sourceHash;
        Rooms = rooms;
        _byId = new Dictionary<uint, RoomLayout>(rooms.Count);
        foreach (var room in rooms)
        {
            if (!_byId.TryAdd(room.Id, room))
                throw new InvalidDataException($"room_layouts.json 房间 id 重复：{room.Id}");
        }
    }

    public int SchemaVersion { get; }
    public float TileSizePixels { get; }

    /// <summary>握手比对用的布局哈希（原样上送 HandshakeReq.room_layout_hash）。</summary>
    public string LayoutHash { get; }
    public string SourceHash { get; }
    public IReadOnlyList<RoomLayout> Rooms { get; }

    /// <summary>当前装配的目录；未装配时抛出，禁止静默回退到硬编码几何。</summary>
    public static RoomLayoutCatalog Current
        => _current ?? throw new InvalidOperationException("RoomLayoutCatalog 尚未装配，请先执行 RoomLayoutCatalog.Apply。");

    public static bool IsLoaded => _current != null;

    /// <summary>每次装配递增，供依赖目录的缓存失效判断。</summary>
    public static int Revision { get; private set; }

    public static void Apply(RoomLayoutCatalog catalog)
    {
        ArgumentNullException.ThrowIfNull(catalog);
        _current = catalog;
        Revision++;
    }

    public bool TryGet(uint mapId, out RoomLayout layout) => _byId.TryGetValue(mapId, out layout!);

    public RoomLayout Get(uint mapId)
        => _byId.TryGetValue(mapId, out var layout)
            ? layout
            : throw new KeyNotFoundException($"room_layouts.json 中不存在房间 {mapId}");

    public static RoomLayoutCatalog LoadFile(string path)
        => Parse(File.ReadAllText(path));

    /// <summary>解析烘焙产物 JSON（契约 §3）；格式不符直接抛 <see cref="InvalidDataException"/>。</summary>
    public static RoomLayoutCatalog Parse(string json)
    {
        ArgumentNullException.ThrowIfNull(json);
        using var doc = JsonDocument.Parse(json);
        var root = doc.RootElement;

        var schema = RequireInt(root, "schema_version");
        if (schema != SupportedSchemaVersion)
            throw new InvalidDataException($"room_layouts.json schema_version={schema}，客户端仅支持 {SupportedSchemaVersion}");

        var tileSize = RequireFloat(root, "tile_size_pixels");
        if (!float.IsFinite(tileSize) || tileSize <= 0f)
            throw new InvalidDataException($"room_layouts.json tile_size_pixels={tileSize} 必须为正数");
        var layoutHash = RequireString(root, "layout_hash");
        if (string.IsNullOrWhiteSpace(layoutHash))
            throw new InvalidDataException("room_layouts.json layout_hash 为空");
        var sourceHash = RequireString(root, "source_hash");

        var roomsEl = Require(root, "rooms", JsonValueKind.Array);
        var rooms = new List<RoomLayout>(roomsEl.GetArrayLength());
        foreach (var roomEl in roomsEl.EnumerateArray())
            rooms.Add(ParseRoom(roomEl));

        if (rooms.Count == 0)
            throw new InvalidDataException("room_layouts.json rooms 不能为空");
        for (var i = 0; i < rooms.Count; i++)
        {
            var expectedId = (uint)(i + 1);
            if (rooms[i].Id != expectedId)
                throw new InvalidDataException($"room_layouts.json rooms[{i}].id={rooms[i].Id}，必须按 1..{rooms.Count} 连续升序排列（期望 {expectedId}）");
        }

        return new RoomLayoutCatalog(schema, tileSize, layoutHash, sourceHash, rooms.AsReadOnly());
    }

    private static RoomLayout ParseRoom(JsonElement el)
    {
        var id = (uint)RequireInt(el, "id");
        var width = RequireInt(el, "width");
        var height = RequireInt(el, "height");
        if (width < RoomGrid.MinWidth || height < RoomGrid.MinHeight || width % 2 != 0 || height % 2 != 0)
            throw new InvalidDataException($"房间 {id} 尺寸 {width}×{height} 无效（须为偶数且至少 {RoomGrid.MinWidth}×{RoomGrid.MinHeight}）");
        var role = RequireInt(el, "role");
        if (role is < 0 or > 7)
            throw new InvalidDataException($"房间 {id} role={role} 越界");

        var solid = new List<string>(height);
        foreach (var row in Require(el, "solid", JsonValueKind.Array).EnumerateArray())
        {
            var rowStr = row.GetString() ?? "";
            if (rowStr.Length != width)
                throw new InvalidDataException($"房间 {id} solid[{solid.Count}] 长度 {rowStr.Length} ≠ width {width}");
            solid.Add(rowStr);
        }
        if (solid.Count != height)
            throw new InvalidDataException($"房间 {id} solid 行数 {solid.Count} ≠ height {height}");

        var walls = ParseRects(Require(el, "walls", JsonValueKind.Array), $"房间 {id} walls");

        var doorsEl = Require(el, "doors", JsonValueKind.Object);
        var doors = new Dictionary<uint, RoomDoorLayout>(4);
        foreach (var dir in RoomDoorDirection.CollisionOrder)
        {
            var key = RoomDoorDirection.ToKey(dir);
            var doorEl = Require(doorsEl, key, JsonValueKind.Object);
            var cells = new List<RoomCell>();
            foreach (var c in Require(doorEl, "cells", JsonValueKind.Array).EnumerateArray())
            {
                var xy = ReadFloats(c, 2, $"房间 {id} 门 {key} cell");
                cells.Add(new RoomCell((int)xy[0], (int)xy[1]));
            }
            var blockers = ParseRects(Require(doorEl, "blockers", JsonValueKind.Array), $"房间 {id} 门 {key} blockers");
            if (blockers.Count == 0)
                throw new InvalidDataException($"房间 {id} 门 {key} blockers 不能为空");
            var trigger = ToRect(ReadFloats(Require(doorEl, "trigger", JsonValueKind.Array), 4, $"房间 {id} 门 {key} trigger"));
            doors[dir] = new RoomDoorLayout(dir, cells.AsReadOnly(), blockers, trigger);
        }

        var spawns = new Dictionary<string, IReadOnlyList<BattleVec2>>(5, StringComparer.Ordinal);
        foreach (var prop in Require(el, "entry_spawns", JsonValueKind.Object).EnumerateObject())
            spawns[prop.Name] = ParsePoints(prop.Value, $"房间 {id} entry_spawns.{prop.Name}");

        var enemies = new List<RoomEnemySpawn>();
        if (TryGet(el, "enemies", JsonValueKind.Array, out var enemiesEl))
        {
            foreach (var e in enemiesEl.EnumerateArray())
            {
                enemies.Add(new RoomEnemySpawn(
                    ToVec(ReadFloats(Require(e, "pos", JsonValueKind.Array), 2, $"房间 {id} enemy pos")),
                    (uint)RequireInt(e, "config_id"),
                    OptionalBool(e, "elite"),
                    OptionalBool(e, "boss")));
            }
        }

        var pickups = ParseConfigPoints(el, "pickups", id);
        var ores = ParseConfigPoints(el, "ores", id);
        var shopStands = TryGet(el, "shop_stands", JsonValueKind.Array, out var shopEl)
            ? ParsePoints(shopEl, $"房间 {id} shop_stands")
            : Array.Empty<BattleVec2>();

        BattleWallAabb? portalZone = TryGet(el, "portal_zone", JsonValueKind.Array, out var pz)
            ? ToRect(ReadFloats(pz, 4, $"房间 {id} portal_zone"))
            : null;
        BattleVec2? chest = TryGet(el, "reward_chest", JsonValueKind.Array, out var rc)
            ? ToVec(ReadFloats(rc, 2, $"房间 {id} reward_chest"))
            : null;

        var name = OptionalString(el, "name");
        var displayName = OptionalString(el, "display_name");
        return new RoomLayout(
            id,
            name,
            string.IsNullOrWhiteSpace(displayName) ? (string.IsNullOrWhiteSpace(name) ? $"房间 #{id}" : name) : displayName,
            (BattleRoomKind)role,
            width,
            height,
            solid.AsReadOnly(),
            walls,
            doors,
            spawns,
            enemies.AsReadOnly(),
            pickups,
            shopStands,
            ores,
            portalZone,
            chest);
    }

    private static IReadOnlyList<RoomConfigPoint> ParseConfigPoints(JsonElement el, string key, uint roomId)
    {
        if (!TryGet(el, key, JsonValueKind.Array, out var arr))
            return Array.Empty<RoomConfigPoint>();
        var list = new List<RoomConfigPoint>(arr.GetArrayLength());
        foreach (var p in arr.EnumerateArray())
        {
            list.Add(new RoomConfigPoint(
                ToVec(ReadFloats(Require(p, "pos", JsonValueKind.Array), 2, $"房间 {roomId} {key} pos")),
                (uint)RequireInt(p, "config_id")));
        }
        return list.AsReadOnly();
    }

    private static IReadOnlyList<BattleWallAabb> ParseRects(JsonElement arr, string ctx)
    {
        var list = new List<BattleWallAabb>(arr.GetArrayLength());
        foreach (var r in arr.EnumerateArray())
            list.Add(ToRect(ReadFloats(r, 4, ctx)));
        return list.AsReadOnly();
    }

    private static IReadOnlyList<BattleVec2> ParsePoints(JsonElement arr, string ctx)
    {
        if (arr.ValueKind != JsonValueKind.Array)
            throw new InvalidDataException($"{ctx} 不是数组");
        var list = new List<BattleVec2>(arr.GetArrayLength());
        foreach (var p in arr.EnumerateArray())
            list.Add(ToVec(ReadFloats(p, 2, ctx)));
        return list.AsReadOnly();
    }

    private static BattleWallAabb ToRect(float[] v)
    {
        for (var i = 0; i < 4; i++)
        {
            if (!float.IsFinite(v[i]) || v[i] != MathF.Floor(v[i]))
                throw new InvalidDataException($"矩形坐标必须整格对齐：[{v[0]}, {v[1]}, {v[2]}, {v[3]}]");
        }
        if (v[2] <= v[0] || v[3] <= v[1])
            throw new InvalidDataException($"非法矩形（面积必须为正）[{v[0]}, {v[1]}, {v[2]}, {v[3]}]");
        return new BattleWallAabb(v[0], v[1], v[2], v[3]);
    }

    private static BattleVec2 ToVec(float[] v) => new(v[0], v[1]);

    private static float[] ReadFloats(JsonElement arr, int count, string ctx)
    {
        if (arr.ValueKind != JsonValueKind.Array || arr.GetArrayLength() != count)
            throw new InvalidDataException($"{ctx} 必须是长度 {count} 的数组");
        var result = new float[count];
        var i = 0;
        foreach (var n in arr.EnumerateArray())
            result[i++] = n.GetSingle();
        return result;
    }

    private static JsonElement Require(JsonElement el, string key, JsonValueKind kind)
    {
        if (!el.TryGetProperty(key, out var v) || v.ValueKind != kind)
            throw new InvalidDataException($"room_layouts.json 缺少字段 {key}（期望 {kind}）");
        return v;
    }

    private static bool TryGet(JsonElement el, string key, JsonValueKind kind, out JsonElement value)
    {
        if (el.TryGetProperty(key, out value) && value.ValueKind == kind)
            return true;
        value = default;
        return false;
    }

    private static int RequireInt(JsonElement el, string key) => Require(el, key, JsonValueKind.Number).GetInt32();
    private static float RequireFloat(JsonElement el, string key) => Require(el, key, JsonValueKind.Number).GetSingle();
    private static string RequireString(JsonElement el, string key) => Require(el, key, JsonValueKind.String).GetString() ?? "";

    private static string OptionalString(JsonElement el, string key)
        => el.TryGetProperty(key, out var v) && v.ValueKind == JsonValueKind.String ? v.GetString() ?? "" : "";

    private static bool OptionalBool(JsonElement el, string key)
        => el.TryGetProperty(key, out var v) && v.ValueKind == JsonValueKind.True;
}
