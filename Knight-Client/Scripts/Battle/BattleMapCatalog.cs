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
}

/// <summary>房间风格类型（与服务端 RoomRole 0..7 严格对齐，用于小地图标识与视觉配色）。</summary>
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

/// <summary>房间视觉配色主题（用于区分不同预制房间模板的视觉风格）。</summary>
public readonly record struct BattleRoomPalette(
    string FloorHex,
    string GridHex,
    string WallHex,
    string WallTopHex,
    string WallShadowHex);

/// <summary>单张战斗房间的几何与坐标换算定义（与服务端 internal/world 保持逐坐标一致）。</summary>
public sealed class BattleMapDefinition
{
    public uint MapId { get; }
    public string Name { get; }
    public BattleRoomKind Kind { get; }
    public float WidthTiles { get; }
    public float HeightTiles { get; }
    public float TileSizePixels { get; }
    public BattleWallAabb ExitZone { get; }
    public BattleRoomPalette Palette { get; }
    public IReadOnlyList<BattleWallAabb> Walls { get; }

    public BattleMapDefinition(
        uint mapId,
        float widthTiles,
        float heightTiles,
        float tileSizePixels,
        IReadOnlyList<BattleWallAabb> walls,
        string name = "",
        BattleRoomKind kind = BattleRoomKind.Normal,
        BattleWallAabb? exitZone = null,
        BattleRoomPalette? palette = null)
    {
        MapId = mapId;
        Name = string.IsNullOrWhiteSpace(name) ? $"房间 #{mapId}" : name;
        Kind = kind;
        WidthTiles = widthTiles;
        HeightTiles = heightTiles;
        TileSizePixels = tileSizePixels;
        ExitZone = exitZone ?? BattleMapCatalog.DefaultExitZone;
        Palette = palette ?? BattleMapCatalog.DefaultPalette;
        Walls = walls;
    }

    public Rect2 RoomBoundsGodot => new(0, 0, WidthTiles * TileSizePixels, HeightTiles * TileSizePixels);
    public Rect2 ExitZoneGodot => WallToGodotRect(ExitZone);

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

/// <summary>内置战斗地图几何表（12 张预制房间模板 + 四向门动态装配，与服务端 internal/world 100% 同构）。</summary>
public static class BattleMapCatalog
{
    public static float DefaultTileSizePixels => GameCatalog.Global.TileSizePixels;
    public const float DefaultRoomWidthTiles = 30f;
    public const float DefaultRoomHeightTiles = 20f;
    public static float DefaultPlayerMoveSpeedTiles => GameCatalog.Global.DefaultPlayerMoveSpeed;
    public static int DefaultPlayerMaxHp => GameCatalog.Global.DefaultPlayerMaxHp;

    public const uint DoorNorth = 1u;
    public const uint DoorSouth = 2u;
    public const uint DoorEast = 4u;
    public const uint DoorWest = 8u;

    /// <summary>四向门触发区 AABB（均在 [1,29]×[1,19] 可行走区以内，与服务端 100% 同构）。</summary>
    public static BattleWallAabb NorthDoorZone { get; } = new(13.5f, 16.5f, 16.5f, 19.0f);
    public static BattleWallAabb SouthDoorZone { get; } = new(13.5f, 1.0f, 16.5f, 3.5f);
    public static BattleWallAabb EastDoorZone { get; } = new(26.5f, 8.5f, 29.0f, 11.5f);
    public static BattleWallAabb WestDoorZone { get; } = new(1.0f, 8.5f, 3.5f, 11.5f);

    /// <summary>传送门房（RolePortal）中央传送门触发区 AABB（中心 (15, 10)）。</summary>
    public static BattleWallAabb PortalZone { get; } = new(13.5f, 8.5f, 16.5f, 11.5f);

    /// <summary>统一出口区域（兼容旧模式右侧中央门，与 EastDoorZone 一致）。</summary>
    public static BattleWallAabb DefaultExitZone => EastDoorZone;

    /// <summary>解析有效门掩码（0 兼容旧线性模式仅东门）。</summary>
    public static uint ResolveEffectiveDoorsMask(uint doorsMask)
    {
        var masked = doorsMask & (DoorNorth | DoorSouth | DoorEast | DoorWest);
        return masked != 0 ? masked : DoorEast;
    }

    public static IReadOnlyList<(uint DirBit, BattleWallAabb Zone)> GetActiveDoorZones(uint doorsMask)
    {
        var mask = ResolveEffectiveDoorsMask(doorsMask);
        var list = new List<(uint, BattleWallAabb)>(4);
        if ((mask & DoorNorth) != 0) list.Add((DoorNorth, NorthDoorZone));
        if ((mask & DoorSouth) != 0) list.Add((DoorSouth, SouthDoorZone));
        if ((mask & DoorEast) != 0) list.Add((DoorEast, EastDoorZone));
        if ((mask & DoorWest) != 0) list.Add((DoorWest, WestDoorZone));
        return list;
    }

    /// <summary>
    /// 按四向门掩码构造渲染用墙体列表：有门方向在外墙中点留出 3-tile 门洞，无门方向保持连续外墙；
    /// 碰撞解算仍严格使用 <see cref="BattleMapDefinition.Walls"/>（4 整段外墙 + 内部障碍），保证与服务端 100% 同构。
    /// </summary>
    public static IReadOnlyList<BattleWallAabb> BuildVisualWalls(BattleMapDefinition map, uint doorsMask)
    {
        ArgumentNullException.ThrowIfNull(map);
        var mask = ResolveEffectiveDoorsMask(doorsMask);
        var result = new List<BattleWallAabb>(map.Walls.Count + 4);

        // 南侧底墙 (y: 0..1)
        if ((mask & DoorSouth) != 0)
        {
            result.Add(new BattleWallAabb(0f, 0f, 13.5f, 1f));
            result.Add(new BattleWallAabb(16.5f, 0f, 30f, 1f));
        }
        else
        {
            result.Add(OuterBoundaryWalls[0]);
        }

        // 北侧顶墙 (y: 19..20)
        if ((mask & DoorNorth) != 0)
        {
            result.Add(new BattleWallAabb(0f, 19f, 13.5f, 20f));
            result.Add(new BattleWallAabb(16.5f, 19f, 30f, 20f));
        }
        else
        {
            result.Add(OuterBoundaryWalls[1]);
        }

        // 西侧左墙 (x: 0..1)
        if ((mask & DoorWest) != 0)
        {
            result.Add(new BattleWallAabb(0f, 0f, 1f, 8.5f));
            result.Add(new BattleWallAabb(0f, 11.5f, 1f, 20f));
        }
        else
        {
            result.Add(OuterBoundaryWalls[2]);
        }

        // 东侧右墙 (x: 29..30)
        if ((mask & DoorEast) != 0)
        {
            result.Add(new BattleWallAabb(29f, 0f, 30f, 8.5f));
            result.Add(new BattleWallAabb(29f, 11.5f, 30f, 20f));
        }
        else
        {
            result.Add(OuterBoundaryWalls[3]);
        }

        // 追加内部障碍墙（跳过前 4 段外墙）
        for (var i = OuterBoundaryWalls.Length; i < map.Walls.Count; i++)
            result.Add(map.Walls[i]);

        return result;
    }

    public static BattleRoomPalette DefaultPalette { get; } = new(
        FloorHex: "203440",
        GridHex: "293f4a",
        WallHex: "526d77",
        WallTopHex: "91a8ac",
        WallShadowHex: "142630");

    private static readonly BattleWallAabb[] OuterBoundaryWalls =
    {
        new(0f, 0f, 30f, 1f),    // Bottom -> Godot (0, 608, 960, 32)
        new(0f, 19f, 30f, 20f),  // Top    -> Godot (0, 0, 960, 32)
        new(0f, 0f, 1f, 20f),    // Left   -> Godot (0, 0, 32, 640)
        new(29f, 0f, 30f, 20f),  // Right  -> Godot (928, 0, 32, 640)
    };

    private static IReadOnlyList<BattleWallAabb> BuildWalls(params BattleWallAabb[] innerWalls)
    {
        var all = new BattleWallAabb[OuterBoundaryWalls.Length + innerWalls.Length];
        OuterBoundaryWalls.CopyTo(all, 0);
        innerWalls.CopyTo(all, OuterBoundaryWalls.Length);
        return Array.AsReadOnly(all);
    }

    /// <summary>Map 1：出生前厅（兼容 M1/M2）。</summary>
    public static BattleMapDefinition Map1 { get; } = new(
        mapId: 1,
        widthTiles: DefaultRoomWidthTiles,
        heightTiles: DefaultRoomHeightTiles,
        tileSizePixels: DefaultTileSizePixels,
        walls: BuildWalls(
            new BattleWallAabb(10f, 9f, 11f, 15f),
            new BattleWallAabb(15f, 8f, 20f, 9f),
            new BattleWallAabb(23f, 11f, 24f, 15f)),
        name: "出生前厅",
        kind: BattleRoomKind.Start,
        palette: DefaultPalette);

    /// <summary>Map 2：四柱神殿（普通战斗房）。</summary>
    public static BattleMapDefinition Map2 { get; } = new(
        mapId: 2,
        widthTiles: DefaultRoomWidthTiles,
        heightTiles: DefaultRoomHeightTiles,
        tileSizePixels: DefaultTileSizePixels,
        walls: BuildWalls(
            new BattleWallAabb(9f, 13f, 11f, 15f),
            new BattleWallAabb(9f, 5f, 11f, 7f),
            new BattleWallAabb(19f, 13f, 21f, 15f),
            new BattleWallAabb(19f, 5f, 21f, 7f)),
        name: "四柱神殿",
        kind: BattleRoomKind.Normal,
        palette: new BattleRoomPalette("23303d", "2c3c4c", "5b6b7d", "9cb0c4", "141c26"));

    /// <summary>Map 3：十字走廊（普通战斗房，腾空南北门道）。</summary>
    public static BattleMapDefinition Map3 { get; } = new(
        mapId: 3,
        widthTiles: DefaultRoomWidthTiles,
        heightTiles: DefaultRoomHeightTiles,
        tileSizePixels: DefaultTileSizePixels,
        walls: BuildWalls(
            new BattleWallAabb(14f, 11f, 16f, 13.5f),
            new BattleWallAabb(14f, 6.5f, 16f, 9f),
            new BattleWallAabb(9f, 9f, 13f, 11f),
            new BattleWallAabb(17f, 9f, 21f, 11f)),
        name: "十字走廊",
        kind: BattleRoomKind.Normal,
        palette: new BattleRoomPalette("283034", "333d42", "636e72", "a4b0b5", "181e21"));

    /// <summary>Map 4：双翼掩体（普通战斗房）。</summary>
    public static BattleMapDefinition Map4 { get; } = new(
        mapId: 4,
        widthTiles: DefaultRoomWidthTiles,
        heightTiles: DefaultRoomHeightTiles,
        tileSizePixels: DefaultTileSizePixels,
        walls: BuildWalls(
            new BattleWallAabb(8f, 13f, 14f, 14f),
            new BattleWallAabb(16f, 6f, 22f, 7f),
            new BattleWallAabb(12f, 9f, 18f, 10f)),
        name: "双翼掩体",
        kind: BattleRoomKind.Normal,
        palette: new BattleRoomPalette("253430", "2f423d", "527067", "8cb0a5", "16211e"));

    /// <summary>Map 5：U 形堡垒（普通战斗房）。</summary>
    public static BattleMapDefinition Map5 { get; } = new(
        mapId: 5,
        widthTiles: DefaultRoomWidthTiles,
        heightTiles: DefaultRoomHeightTiles,
        tileSizePixels: DefaultTileSizePixels,
        walls: BuildWalls(
            new BattleWallAabb(11f, 6f, 12f, 14f),
            new BattleWallAabb(12f, 13f, 19f, 14f),
            new BattleWallAabb(12f, 6f, 19f, 7f)),
        name: "U 形堡垒",
        kind: BattleRoomKind.Normal,
        palette: new BattleRoomPalette("2e2a36", "3a3545", "6b617d", "a89ec2", "1d1924"));

    /// <summary>Map 6：泉水圣坛（补给宝箱房）。</summary>
    public static BattleMapDefinition Map6 { get; } = new(
        mapId: 6,
        widthTiles: DefaultRoomWidthTiles,
        heightTiles: DefaultRoomHeightTiles,
        tileSizePixels: DefaultTileSizePixels,
        walls: BuildWalls(
            new BattleWallAabb(11f, 13f, 13f, 15f),
            new BattleWallAabb(17f, 13f, 19f, 15f),
            new BattleWallAabb(11f, 5f, 13f, 7f),
            new BattleWallAabb(17f, 5f, 19f, 7f)),
        name: "泉水圣坛",
        kind: BattleRoomKind.Supply,
        palette: new BattleRoomPalette("1c383b", "24474a", "427d7a", "7cc4bf", "112527"));

    /// <summary>Map 7：军械库房（补给宝箱房，腾空南北门道）。</summary>
    public static BattleMapDefinition Map7 { get; } = new(
        mapId: 7,
        widthTiles: DefaultRoomWidthTiles,
        heightTiles: DefaultRoomHeightTiles,
        tileSizePixels: DefaultTileSizePixels,
        walls: BuildWalls(
            new BattleWallAabb(9f, 14f, 12f, 15f),
            new BattleWallAabb(18f, 14f, 21f, 15f),
            new BattleWallAabb(9f, 5f, 12f, 6f),
            new BattleWallAabb(18f, 5f, 21f, 6f)),
        name: "军械库房",
        kind: BattleRoomKind.Supply,
        palette: new BattleRoomPalette("2b3228", "374033", "6c7559", "a8b391", "1b2119"));

    /// <summary>Map 8：角斗祭坛（精英房）。</summary>
    public static BattleMapDefinition Map8 { get; } = new(
        mapId: 8,
        widthTiles: DefaultRoomWidthTiles,
        heightTiles: DefaultRoomHeightTiles,
        tileSizePixels: DefaultTileSizePixels,
        walls: BuildWalls(
            new BattleWallAabb(8f, 14f, 10f, 16f),
            new BattleWallAabb(20f, 14f, 22f, 16f),
            new BattleWallAabb(8f, 4f, 10f, 6f),
            new BattleWallAabb(20f, 4f, 22f, 6f),
            new BattleWallAabb(14f, 9f, 16f, 11f)),
        name: "角斗祭坛",
        kind: BattleRoomKind.Elite,
        palette: new BattleRoomPalette("382927", "473431", "805952", "bf8c84", "241917"));

    /// <summary>Map 9：熔岩王座（Boss 房）。</summary>
    public static BattleMapDefinition Map9 { get; } = new(
        mapId: 9,
        widthTiles: DefaultRoomWidthTiles,
        heightTiles: DefaultRoomHeightTiles,
        tileSizePixels: DefaultTileSizePixels,
        walls: BuildWalls(
            new BattleWallAabb(10f, 13f, 12f, 16f),
            new BattleWallAabb(10f, 4f, 12f, 7f),
            new BattleWallAabb(20f, 13f, 22f, 16f),
            new BattleWallAabb(20f, 4f, 22f, 7f)),
        name: "熔岩王座",
        kind: BattleRoomKind.Boss,
        palette: new BattleRoomPalette("361e22", "4a282e", "8c423b", "d47566", "211114"));

    /// <summary>Map 10：地牢商店（RoleShop）。</summary>
    public static BattleMapDefinition Map10 { get; } = new(
        mapId: 10,
        widthTiles: DefaultRoomWidthTiles,
        heightTiles: DefaultRoomHeightTiles,
        tileSizePixels: DefaultTileSizePixels,
        walls: BuildWalls(
            new BattleWallAabb(7f, 14f, 9f, 16f),
            new BattleWallAabb(21f, 14f, 23f, 16f),
            new BattleWallAabb(7f, 4f, 9f, 6f),
            new BattleWallAabb(21f, 4f, 23f, 6f)),
        name: "地牢商店",
        kind: BattleRoomKind.Shop,
        palette: new BattleRoomPalette("332920", "45372a", "826646", "c4a478", "1f1812"));

    /// <summary>Map 11：晶簇矿洞（RoleOre）。</summary>
    public static BattleMapDefinition Map11 { get; } = new(
        mapId: 11,
        widthTiles: DefaultRoomWidthTiles,
        heightTiles: DefaultRoomHeightTiles,
        tileSizePixels: DefaultTileSizePixels,
        walls: BuildWalls(
            new BattleWallAabb(8f, 13f, 10f, 15f),
            new BattleWallAabb(20f, 13f, 22f, 15f),
            new BattleWallAabb(8f, 5f, 10f, 7f),
            new BattleWallAabb(20f, 5f, 22f, 7f)),
        name: "晶簇矿洞",
        kind: BattleRoomKind.Ore,
        palette: new BattleRoomPalette("1c2936", "263747", "4d6578", "85a4bd", "101921"));

    /// <summary>Map 12：传送门大厅（RolePortal）。</summary>
    public static BattleMapDefinition Map12 { get; } = new(
        mapId: 12,
        widthTiles: DefaultRoomWidthTiles,
        heightTiles: DefaultRoomHeightTiles,
        tileSizePixels: DefaultTileSizePixels,
        walls: BuildWalls(
            new BattleWallAabb(9f, 13f, 11f, 15f),
            new BattleWallAabb(19f, 13f, 21f, 15f),
            new BattleWallAabb(9f, 5f, 11f, 7f),
            new BattleWallAabb(19f, 5f, 21f, 7f)),
        name: "传送门大厅",
        kind: BattleRoomKind.Portal,
        palette: new BattleRoomPalette("231d36", "31284a", "5d4c85", "9c86cf", "141021"));

    public static IReadOnlyList<BattleMapDefinition> AllMaps { get; } = Array.AsReadOnly(new[]
    {
        Map1, Map2, Map3, Map4, Map5, Map6, Map7, Map8, Map9, Map10, Map11, Map12,
    });

    public static BattleMapDefinition Get(uint mapId) => mapId switch
    {
        1 => Map1,
        2 => Map2,
        3 => Map3,
        4 => Map4,
        5 => Map5,
        6 => Map6,
        7 => Map7,
        8 => Map8,
        9 => Map9,
        10 => Map10,
        11 => Map11,
        12 => Map12,
        _ => Map1,
    };
}
