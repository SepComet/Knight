#nullable enable
using System;
using System.Collections.Generic;
using Godot;

namespace SepCore.Battle;

/// <summary>服务端世界单位下的矩形区域 AABB（1 单位 = 1 tile，+X 右，+Y 上）。</summary>
public readonly record struct BattleWallAabb(float MinX, float MinY, float MaxX, float MaxY)
{
    public bool ContainsPoint(float x, float y)
        => x >= MinX && x <= MaxX && y >= MinY && y <= MaxY;

    public bool Overlaps(BattleWallAabb other)
        => MinX < other.MaxX && other.MinX < MaxX && MinY < other.MaxY && other.MinY < MaxY;
}

/// <summary>房间风格类型（与服务端 RoomRole 0..7 严格对齐，用于小地图标识）。</summary>
public enum BattleRoomKind
{
    Start = 0,
    Normal = 1,
    Supply = 2,
    Elite = 3,
    Boss = 4,
    Shop = 5,
    Ore = 6,
    Portal = 7,
}

/// <summary>圆形碰撞解算输入：房间尺寸 + 按迭代顺序排列的墙体列表。</summary>
public interface IBattleCollisionWorld
{
    float WidthTiles { get; }
    float HeightTiles { get; }
    IReadOnlyList<BattleWallAabb> CollisionWalls { get; }
}

/// <summary>某一 (doorsMask, doorOpen) 组合下的碰撞世界（静态墙 + 生效门挡板，契约 §4）。</summary>
public sealed class BattleCollisionWorld : IBattleCollisionWorld
{
    public BattleCollisionWorld(float widthTiles, float heightTiles, IReadOnlyList<BattleWallAabb> collisionWalls)
    {
        WidthTiles = widthTiles;
        HeightTiles = heightTiles;
        CollisionWalls = collisionWalls ?? throw new ArgumentNullException(nameof(collisionWalls));
    }

    public float WidthTiles { get; }
    public float HeightTiles { get; }
    public IReadOnlyList<BattleWallAabb> CollisionWalls { get; }
}

/// <summary>
/// 单张战斗房间的几何与坐标换算定义（数据来自烘焙产物 room_layouts.json，与服务端同源）。
/// 作为 <see cref="IBattleCollisionWorld"/> 使用时代表「四门全关」的保守碰撞。
/// </summary>
public sealed class BattleMapDefinition : IBattleCollisionWorld
{
    private readonly BattleCollisionWorld?[] _collisionCache = new BattleCollisionWorld?[32];

    public BattleMapDefinition(RoomLayout layout, float tileSizePixels)
    {
        Layout = layout ?? throw new ArgumentNullException(nameof(layout));
        TileSizePixels = tileSizePixels;
    }

    public RoomLayout Layout { get; }
    public uint MapId => Layout.Id;
    public string Name => Layout.DisplayName;
    public BattleRoomKind Kind => Layout.Role;
    public float WidthTiles => Layout.Width;
    public float HeightTiles => Layout.Height;
    public float TileSizePixels { get; }

    /// <summary>静态墙（layout.walls，顺序即碰撞迭代顺序）。</summary>
    public IReadOnlyList<BattleWallAabb> StaticWalls => Layout.Walls;

    /// <summary>传送门触发区（仅 Portal 房非空）。</summary>
    public BattleWallAabb? PortalZone => Layout.PortalZone;

    /// <summary>四门全关时的碰撞墙列表（最保守，作为默认碰撞）。</summary>
    public IReadOnlyList<BattleWallAabb> CollisionWalls => GetCollisionWorld(0u, false).CollisionWalls;

    public RoomDoorLayout GetDoor(uint dirBit) => Layout.GetDoor(dirBit);

    /// <summary>
    /// 碰撞墙列表 = walls 按序 + 生效挡板按 N,S,E,W 追加；挡板生效 iff
    /// <c>(doorsMask &amp; dir) == 0 || !doorOpen</c>（契约 §4，与服务端逐字节一致）。
    /// </summary>
    public static List<BattleWallAabb> BuildCollisionWalls(RoomLayout layout, uint doorsMask, bool doorOpen)
    {
        ArgumentNullException.ThrowIfNull(layout);
        var list = new List<BattleWallAabb>(layout.Walls.Count + 4);
        for (var i = 0; i < layout.Walls.Count; i++)
            list.Add(layout.Walls[i]);
        foreach (var dir in RoomDoorDirection.CollisionOrder)
        {
            if (!RoomDoorDirection.IsBlockerActive(doorsMask, dir, doorOpen))
                continue;
            var blockers = layout.GetDoor(dir).Blockers;
            for (var i = 0; i < blockers.Count; i++)
                list.Add(blockers[i]);
        }
        return list;
    }

    /// <summary>取 (doorsMask, doorOpen) 组合的碰撞世界（按组合缓存，调用零分配）。</summary>
    public BattleCollisionWorld GetCollisionWorld(uint doorsMask, bool doorOpen)
    {
        var mask = doorsMask & RoomDoorDirection.All;
        var key = (int)mask * 2 + (doorOpen ? 1 : 0);
        return _collisionCache[key] ??= new BattleCollisionWorld(
            WidthTiles,
            HeightTiles,
            BuildCollisionWalls(Layout, mask, doorOpen).AsReadOnly());
    }

    public Rect2 RoomBoundsGodot => new(0, 0, WidthTiles * TileSizePixels, HeightTiles * TileSizePixels);

    /// <summary>世界坐标（+Y 上）→ Godot 像素坐标（+Y 下）。</summary>
    public Vector2 WorldToGodot(float worldX, float worldY)
        => new(worldX * TileSizePixels, (HeightTiles - worldY) * TileSizePixels);

    /// <summary>Godot 像素坐标（+Y 下）→ 世界坐标（+Y 上）。</summary>
    public (float X, float Y) GodotToWorld(Vector2 godotPos)
        => (godotPos.X / TileSizePixels, HeightTiles - godotPos.Y / TileSizePixels);

    /// <summary>世界 AABB [minX, minY, maxX, maxY] → Godot Rect2。</summary>
    public Rect2 WallToGodotRect(BattleWallAabb wall)
    {
        var x = wall.MinX * TileSizePixels;
        var y = (HeightTiles - wall.MaxY) * TileSizePixels;
        var w = (wall.MaxX - wall.MinX) * TileSizePixels;
        var h = (wall.MaxY - wall.MinY) * TileSizePixels;
        return new Rect2(x, y, w, h);
    }

    /// <summary>Godot 移动向量（+Y 下）→ 协议世界移动向量（+Y 上，模长钳制 ≤ 1）。</summary>
    public static (float MoveX, float MoveY) GodotMoveToWorld(Vector2 godotMove)
    {
        var x = float.IsFinite(godotMove.X) ? godotMove.X : 0f;
        var y = float.IsFinite(godotMove.Y) ? -godotMove.Y : 0f;
        var lenSq = x * x + y * y;
        if (lenSq > 1f)
        {
            var inv = 1f / MathF.Sqrt(lenSq);
            x *= inv;
            y *= inv;
        }
        return (x, y);
    }

    /// <summary>Godot 瞄准弧度（0=+X, +90°=+Y下）→ 协议世界角度（度，0°=+X, +90°=+Y上，逆时针）。</summary>
    public static float GodotAimRadiansToWorldDegrees(float godotRadians)
        => float.IsFinite(godotRadians) ? -godotRadians * (180f / MathF.PI) : 0f;

    /// <summary>协议世界角度（度，0°=+X, +90°=+Y上，逆时针）→ Godot 弧度（0=+X, +90°=+Y下）。</summary>
    public static float WorldDegreesToGodotRadians(float worldDegrees)
        => float.IsFinite(worldDegrees) ? -worldDegrees * (MathF.PI / 180f) : 0f;
}

/// <summary>
/// 战斗地图目录：20 张预制房间几何全部来自 <see cref="RoomLayoutCatalog"/>（room_layouts.json），
/// 客户端不再硬编码任何墙体 / 门区 / 传送门坐标。
/// </summary>
public static class BattleMapCatalog
{
    public static float DefaultTileSizePixels => GameCatalog.Global.TileSizePixels;
    public static float DefaultPlayerMoveSpeedTiles => GameCatalog.Global.DefaultPlayerMoveSpeed;
    public static int DefaultPlayerMaxHp => GameCatalog.Global.DefaultPlayerMaxHp;

    public const uint DoorNorth = RoomDoorDirection.North;
    public const uint DoorSouth = RoomDoorDirection.South;
    public const uint DoorEast = RoomDoorDirection.East;
    public const uint DoorWest = RoomDoorDirection.West;

    /// <summary>未知 mapId 时的回退房间（出生前厅）。</summary>
    public const uint FallbackMapId = 1;

    private static readonly object CacheLock = new();
    private static int _cacheRevision = -1;
    private static RoomLayoutCatalog? _cacheCatalog;
    private static Dictionary<uint, BattleMapDefinition> _cache = new();
    private static IReadOnlyList<BattleMapDefinition> _all = Array.Empty<BattleMapDefinition>();

    /// <summary>当前目录中的全部房间（按 id 升序）。</summary>
    public static IReadOnlyList<BattleMapDefinition> AllMaps
    {
        get
        {
            EnsureCache();
            return _all;
        }
    }

    /// <summary>按 mapId 取房间定义；未知 id 回退到 <see cref="FallbackMapId"/>。</summary>
    public static BattleMapDefinition Get(uint mapId)
    {
        EnsureCache();
        if (_cache.TryGetValue(mapId, out var map))
            return map;
        return _cache.TryGetValue(FallbackMapId, out var fallback)
            ? fallback
            : throw new InvalidOperationException("room_layouts.json 缺少回退房间 1");
    }

    public static bool Contains(uint mapId)
    {
        EnsureCache();
        return _cache.ContainsKey(mapId);
    }

    private static void EnsureCache()
    {
        var catalog = RoomLayoutCatalog.Current;
        if (ReferenceEquals(catalog, _cacheCatalog) && _cacheRevision == RoomLayoutCatalog.Revision)
            return;

        lock (CacheLock)
        {
            if (ReferenceEquals(catalog, _cacheCatalog) && _cacheRevision == RoomLayoutCatalog.Revision)
                return;

            var tileSize = catalog.TileSizePixels > 0f ? catalog.TileSizePixels : DefaultTileSizePixels;
            var dict = new Dictionary<uint, BattleMapDefinition>(catalog.Rooms.Count);
            var list = new List<BattleMapDefinition>(catalog.Rooms.Count);
            foreach (var room in catalog.Rooms)
            {
                var def = new BattleMapDefinition(room, tileSize);
                dict[room.Id] = def;
                list.Add(def);
            }
            list.Sort((a, b) => a.MapId.CompareTo(b.MapId));
            _cache = dict;
            _all = list.AsReadOnly();
            _cacheCatalog = catalog;
            _cacheRevision = RoomLayoutCatalog.Revision;
        }
    }
}
