#nullable enable
using System;
using System.Collections.Generic;
using Godot;

namespace SepCore.Battle;

/// <summary>
/// 复用 Ninja Adventure 现有地牢/地面/装饰图集与房间调色盘（<see cref="BattleRoomPalette"/>），
/// 为战斗房间绘制带颗粒细节的地砖、随机地面点缀、2.5D 立体墙体与宝石门柱。
/// </summary>
public sealed class BattleRoomRenderer
{
    private const string FloorTilesetPath = "res://Textures/Ninja Adventure - Asset Pack/Backgrounds/Tilesets/TilesetFloor.png";
    private const string FloorDetailPath = "res://Textures/Ninja Adventure - Asset Pack/Backgrounds/Tilesets/TilesetFloorDetail.png";
    private const string ReliefTilesetPath = "res://Textures/Ninja Adventure - Asset Pack/Backgrounds/Tilesets/TilesetRelief.png";
    private const string DungeonTilesetPath = "res://Textures/Ninja Adventure - Asset Pack/Backgrounds/Tilesets/TilesetDungeon.png";

    private static readonly Rect2[] FloorVariants =
    {
        new(16, 224, 16, 16),
        new(112, 240, 16, 16),
        new(144, 240, 16, 16),
        new(160, 256, 16, 16),
    };

    private static readonly Rect2[] DetailSprites =
    {
        new(16, 0, 16, 16),   // 碎石
        new(48, 0, 16, 16),   // 小圆石
        new(80, 0, 16, 16),   // 地面裂纹 A
        new(96, 0, 16, 16),   // 地面裂纹 B
        new(144, 0, 16, 16),  // 石块纹理
        new(0, 48, 16, 16),   // 浅色苔草 A（可染色）
        new(16, 48, 16, 16),  // 浅色苔草 B（可染色）
    };

    private static readonly Rect2 SkullSprite = new(208, 0, 16, 16);
    private static readonly Rect2 BoneSprite = new(224, 0, 16, 16);
    private static readonly Rect2 WallTopTile = new(32, 16, 16, 16);
    private static readonly Rect2 WallFaceTile = new(80, 16, 16, 16);
    private static readonly Rect2 BlueOrbPedestal = new(64, 32, 16, 16);
    private static readonly Rect2 RedOrbPedestal = new(96, 32, 16, 16);

    private Texture2D? _floorTex;
    private Texture2D? _detailTex;
    private Texture2D? _reliefTex;
    private Texture2D? _dungeonTex;
    private bool _loaded;

    private uint _cachedMapId = uint.MaxValue;
    private uint _cachedDoorsMask = uint.MaxValue;
    private readonly List<(Vector2 Pos, Rect2 Src, Color Tint)> _floorProps = new();

    private void EnsureTextures()
    {
        if (_loaded)
            return;
        _loaded = true;
        _floorTex = LoadIfExists(FloorTilesetPath);
        _detailTex = LoadIfExists(FloorDetailPath);
        _reliefTex = LoadIfExists(ReliefTilesetPath);
        _dungeonTex = LoadIfExists(DungeonTilesetPath);
    }

    private static Texture2D? LoadIfExists(string path)
        => ResourceLoader.Exists(path) ? GD.Load<Texture2D>(path) : null;

    public void DrawRoom(
        CanvasItem canvas,
        BattleMapDefinition map,
        IReadOnlyList<Rect2> wallRects,
        bool doorOpen,
        float doorPulseTime,
        uint doorsMask = BattleMapCatalog.DoorEast,
        BattleRoomKind? overrideRole = null)
    {
        EnsureTextures();

        var effectiveMask = BattleMapCatalog.ResolveEffectiveDoorsMask(doorsMask);
        var effectiveRole = overrideRole ?? map.Kind;
        var bounds = map.RoomBoundsGodot;
        var tile = map.TileSizePixels;
        var palette = map.Palette;
        var floorColor = new Color(palette.FloorHex);
        var gridColor = new Color(palette.GridHex);

        // 1. 地面底色与调色盘染色石板纹理
        canvas.DrawRect(bounds, floorColor);
        var cols = Math.Max(1, Mathf.CeilToInt(bounds.Size.X / tile));
        var rows = Math.Max(1, Mathf.CeilToInt(bounds.Size.Y / tile));

        if (_floorTex != null)
        {
            // 灰白石板贴图本身略带阴影，用 FloorHex 提亮少许做染色基准
            var tileTint = floorColor.Lightened(0.14f);
            for (var r = 0; r < rows; r++)
            {
                for (var c = 0; c < cols; c++)
                {
                    var h = HashTile(map.MapId, c, r);
                    var src = (h & 7u) == 0u
                        ? FloorVariants[(h >> 3) % (uint)FloorVariants.Length]
                        : FloorVariants[0];
                    var dst = new Rect2(c * tile, r * tile, tile, tile);
                    canvas.DrawTextureRectRegion(_floorTex, dst, src, tileTint);
                }
            }
        }

        // 轻量砖缝网格线
        var subtleGrid = new Color(gridColor.R, gridColor.G, gridColor.B, 0.32f);
        for (var x = 0f; x <= bounds.Size.X; x += tile)
            canvas.DrawLine(new Vector2(x, 0), new Vector2(x, bounds.Size.Y), subtleGrid);
        for (var y = 0f; y <= bounds.Size.Y; y += tile)
            canvas.DrawLine(new Vector2(0, y), new Vector2(bounds.Size.X, y), subtleGrid);

        // 2. 特殊房间专属地面氛围装饰（Boss / 精英 / 商店 / 矿洞 / 传送门）
        DrawRoomRoleAmbiance(canvas, map, bounds, effectiveRole, doorOpen, doorPulseTime);

        // 3. 地面细节装饰（碎石、裂纹、苔草、头骨）
        EnsureFloorProps(map, wallRects, effectiveMask, cols, rows, tile, floorColor);
        if (_detailTex != null)
        {
            foreach (var (pos, src, tint) in _floorProps)
                canvas.DrawTextureRectRegion(_detailTex, new Rect2(pos, new Vector2(24f, 24f)), src, tint);
        }

        // 4. 四向动态通道门与宝石柱（仅绘制 doors_mask 对应的方向）
        foreach (var (dirBit, zone) in BattleMapCatalog.GetActiveDoorZones(effectiveMask))
            DrawDirectionalGate(canvas, map.WallToGodotRect(zone), dirBit, doorOpen, doorPulseTime);

        // 5. 2.5D 立体墙体（地面投影 + 顶盖 + 立面；无门方向保持连续外墙）
        var shadowColor = new Color(palette.WallShadowHex);
        var wallColor = new Color(palette.WallHex);
        var topColor = new Color(palette.WallTopHex);

        foreach (var wall in wallRects)
        {
            // 墙根投影
            canvas.DrawRect(new Rect2(wall.Position + new Vector2(4, 7), wall.Size), shadowColor);

            var faceHeight = wall.Size.Y > 22f ? 12f : 0f;
            var topRect = new Rect2(wall.Position, new Vector2(wall.Size.X, wall.Size.Y - faceHeight));

            if (_reliefTex != null)
            {
                DrawTiledRegion(canvas, _reliefTex, topRect, WallTopTile, tile, topColor.Lightened(0.08f));
                if (faceHeight > 0f)
                {
                    var faceRect = new Rect2(
                        new Vector2(wall.Position.X, wall.End.Y - faceHeight),
                        new Vector2(wall.Size.X, faceHeight));
                    DrawTiledRegion(canvas, _reliefTex, faceRect, WallFaceTile, tile, wallColor.Lightened(0.06f));
                }
            }
            else
            {
                canvas.DrawRect(topRect, topColor);
                if (faceHeight > 0f)
                    canvas.DrawRect(new Rect2(wall.Position.X, wall.End.Y - faceHeight, wall.Size.X, faceHeight), wallColor);
            }

            // 墙体边缘高光与底边描线
            canvas.DrawLine(wall.Position, new Vector2(wall.End.X, wall.Position.Y), topColor.Lightened(0.22f), 2f);
            canvas.DrawRect(wall, new Color(0.04f, 0.05f, 0.09f, 0.45f), false, 1.5f);
        }
    }

    private void DrawRoomRoleAmbiance(
        CanvasItem canvas,
        BattleMapDefinition map,
        Rect2 bounds,
        BattleRoomKind role,
        bool doorOpen,
        float pulseTime)
    {
        var center = bounds.GetCenter();
        switch (role)
        {
            case BattleRoomKind.Boss:
            case BattleRoomKind.Elite:
            {
                var ringColor = role == BattleRoomKind.Boss
                    ? new Color("ef4444", 0.16f)
                    : new Color("facc15", 0.14f);
                canvas.DrawArc(center, 92f, 0f, Mathf.Tau, 40, ringColor, 2.5f);
                canvas.DrawArc(center, 66f, 0f, Mathf.Tau, 32, ringColor, 1.8f);
                break;
            }
            case BattleRoomKind.Shop:
            {
                // 商店红金迎宾地毯（覆盖三展台下方区域 9.5..20.5 × 8.2..11.8）
                var carpet = map.WallToGodotRect(new BattleWallAabb(9.5f, 8.2f, 20.5f, 11.8f));
                canvas.DrawRect(carpet, new Color("7f1d1d", 0.48f));
                canvas.DrawRect(carpet.Grow(-6f), new Color("991b1b", 0.36f));
                canvas.DrawRect(carpet, new Color("fbbf24", 0.72f), false, 2.5f);
                canvas.DrawRect(carpet.Grow(-6f), new Color("fde047", 0.35f), false, 1.2f);
                break;
            }
            case BattleRoomKind.Ore:
            {
                // 矿洞左右晶脉符文圈（围绕金币矿 (12,10.5) 与能量矿 (18,9.5)）
                var goldCenter = map.WorldToGodot(12f, 10.5f);
                var energyCenter = map.WorldToGodot(18f, 9.5f);
                canvas.DrawCircle(goldCenter, 46f, new Color("fbbf24", 0.08f));
                canvas.DrawArc(goldCenter, 44f, 0f, Mathf.Tau, 28, new Color("fbbf24", 0.24f), 1.8f);
                canvas.DrawCircle(energyCenter, 46f, new Color("38bdf8", 0.08f));
                canvas.DrawArc(energyCenter, 44f, 0f, Mathf.Tau, 28, new Color("38bdf8", 0.24f), 1.8f);
                break;
            }
            case BattleRoomKind.Portal:
            {
                // 蓝紫旋转脉动传送门法阵（标示通往下一小关，与服务端 PortalZone 100% 重合）
                var portalRect = map.WallToGodotRect(BattleMapCatalog.PortalZone);
                var pCenter = portalRect.GetCenter();
                var baseR = MathF.Min(portalRect.Size.X, portalRect.Size.Y) * 0.5f;
                var pulse = 1.0f + 0.08f * MathF.Sin(pulseTime * 1.4f);
                var activeAlpha = doorOpen ? 1.0f : 0.45f;

                canvas.DrawCircle(pCenter, baseR * 1.15f * pulse, new Color(0.45f, 0.22f, 0.92f, 0.20f * activeAlpha));
                canvas.DrawCircle(pCenter, baseR * 0.82f * pulse, new Color(0.32f, 0.55f, 0.98f, 0.34f * activeAlpha));
                canvas.DrawCircle(pCenter, baseR * 0.42f, new Color(0.86f, 0.78f, 1.0f, 0.72f * activeAlpha));

                // 双层反向旋转法阵弧段
                var rotA = pulseTime * 0.65f;
                var rotB = -pulseTime * 1.05f;
                for (var i = 0; i < 4; i++)
                {
                    var a0 = rotA + i * (Mathf.Pi * 0.5f);
                    canvas.DrawArc(pCenter, baseR * 1.02f * pulse, a0, a0 + 0.95f, 16, new Color("c084fc", 0.88f * activeAlpha), 3.0f);
                    var b0 = rotB + i * (Mathf.Pi * 0.5f);
                    canvas.DrawArc(pCenter, baseR * 0.68f, b0, b0 + 0.85f, 14, new Color("60a5fa", 0.90f * activeAlpha), 2.4f);
                }

                // 环绕奥术微粒
                for (var i = 0; i < 6; i++)
                {
                    var angle = rotA * 1.3f + i * (Mathf.Tau / 6f);
                    var orbitPos = pCenter + Vector2.FromAngle(angle) * (baseR * 0.92f);
                    canvas.DrawCircle(orbitPos, 3.2f, new Color("e9d5ff", 0.85f * activeAlpha));
                }
                break;
            }
        }
    }

    private void DrawDirectionalGate(
        CanvasItem canvas,
        Rect2 gateRect,
        uint dirBit,
        bool doorOpen,
        float doorPulseTime)
    {
        var isVertical = dirBit is BattleMapCatalog.DoorNorth or BattleMapCatalog.DoorSouth;

        if (doorOpen)
        {
            var pulse = 0.26f + 0.14f * MathF.Sin(doorPulseTime);
            canvas.DrawRect(gateRect, new Color(0.18f, 0.85f, 0.45f, pulse));
            canvas.DrawRect(gateRect, new Color("4ade80"), false, 2.5f);

            var center = gateRect.GetCenter();
            var dirVec = dirBit switch
            {
                BattleMapCatalog.DoorNorth => new Vector2(0f, -1f),
                BattleMapCatalog.DoorSouth => new Vector2(0f, 1f),
                BattleMapCatalog.DoorWest => new Vector2(-1f, 0f),
                _ => new Vector2(1f, 0f),
            };
            var perp = new Vector2(-dirVec.Y, dirVec.X);
            var tip = center + dirVec * 14f;
            var tail = center - dirVec * 14f;
            var arrowColor = new Color("bbf7d0");
            canvas.DrawLine(tail, tip, arrowColor, 3f);
            canvas.DrawLine(tip - dirVec * 9f + perp * 9f, tip, arrowColor, 3f);
            canvas.DrawLine(tip - dirVec * 9f - perp * 9f, tip, arrowColor, 3f);
        }
        else
        {
            canvas.DrawRect(gateRect, new Color(0.75f, 0.22f, 0.22f, 0.20f));
            canvas.DrawRect(gateRect, new Color("ef4444", 0.75f), false, 2f);
            var barColor = new Color("fca5a5", 0.55f);
            if (isVertical)
            {
                for (var barX = gateRect.Position.X + 12f; barX < gateRect.End.X; barX += 16f)
                {
                    canvas.DrawLine(
                        new Vector2(barX, gateRect.Position.Y + 4f),
                        new Vector2(barX, gateRect.End.Y - 4f),
                        barColor,
                        2.5f);
                }
            }
            else
            {
                for (var barY = gateRect.Position.Y + 12f; barY < gateRect.End.Y; barY += 16f)
                {
                    canvas.DrawLine(
                        new Vector2(gateRect.Position.X + 4f, barY),
                        new Vector2(gateRect.End.X - 4f, barY),
                        barColor,
                        2.5f);
                }
            }
        }

        if (_dungeonTex != null)
        {
            var orbSrc = doorOpen ? BlueOrbPedestal : RedOrbPedestal;
            Rect2 postA;
            Rect2 postB;
            switch (dirBit)
            {
                case BattleMapCatalog.DoorNorth:
                    postA = new Rect2(gateRect.Position.X - 26f, gateRect.Position.Y - 4f, 28f, 28f);
                    postB = new Rect2(gateRect.End.X - 2f, gateRect.Position.Y - 4f, 28f, 28f);
                    break;
                case BattleMapCatalog.DoorSouth:
                    postA = new Rect2(gateRect.Position.X - 26f, gateRect.End.Y - 24f, 28f, 28f);
                    postB = new Rect2(gateRect.End.X - 2f, gateRect.End.Y - 24f, 28f, 28f);
                    break;
                case BattleMapCatalog.DoorWest:
                    postA = new Rect2(gateRect.Position.X - 4f, gateRect.Position.Y - 26f, 28f, 28f);
                    postB = new Rect2(gateRect.Position.X - 4f, gateRect.End.Y - 2f, 28f, 28f);
                    break;
                default: // East
                    postA = new Rect2(gateRect.End.X - 24f, gateRect.Position.Y - 26f, 28f, 28f);
                    postB = new Rect2(gateRect.End.X - 24f, gateRect.End.Y - 2f, 28f, 28f);
                    break;
            }
            canvas.DrawTextureRectRegion(_dungeonTex, postA, orbSrc);
            canvas.DrawTextureRectRegion(_dungeonTex, postB, orbSrc);
        }
    }

    private void EnsureFloorProps(
        BattleMapDefinition map,
        IReadOnlyList<Rect2> wallRects,
        uint effectiveDoorsMask,
        int cols,
        int rows,
        float tile,
        Color floorColor)
    {
        if (_cachedMapId == map.MapId && _cachedDoorsMask == effectiveDoorsMask)
            return;

        _cachedMapId = map.MapId;
        _cachedDoorsMask = effectiveDoorsMask;
        _floorProps.Clear();

        var excludedZones = new List<Rect2>(5);
        foreach (var (_, zone) in BattleMapCatalog.GetActiveDoorZones(effectiveDoorsMask))
            excludedZones.Add(map.WallToGodotRect(zone).Grow(16f));
        excludedZones.Add(map.WallToGodotRect(BattleMapCatalog.PortalZone).Grow(16f));

        var mossTint = floorColor.Lightened(0.28f);
        mossTint.A = 0.72f;
        var detailTint = new Color(1f, 1f, 1f, 0.58f);

        for (var r = 1; r < rows - 1; r++)
        {
            for (var c = 1; c < cols - 1; c++)
            {
                var h = HashTile(map.MapId * 31u + 7u, c, r);
                if ((h % 19u) != 0u)
                    continue;

                var pos = new Vector2(c * tile + 4f, r * tile + 4f);
                var propRect = new Rect2(pos, new Vector2(24f, 24f));

                var blocked = false;
                foreach (var ez in excludedZones)
                {
                    if (ez.Intersects(propRect))
                    {
                        blocked = true;
                        break;
                    }
                }
                if (blocked)
                    continue;

                foreach (var w in wallRects)
                {
                    if (w.Grow(4f).Intersects(propRect))
                    {
                        blocked = true;
                        break;
                    }
                }
                if (blocked)
                    continue;

                if (map.Kind is BattleRoomKind.Boss or BattleRoomKind.Elite && ((h >> 5) % 4u) == 0u)
                {
                    var boneSrc = ((h >> 8) & 1u) == 0u ? SkullSprite : BoneSprite;
                    _floorProps.Add((pos, boneSrc, detailTint));
                }
                else
                {
                    var idx = (int)((h >> 6) % (uint)DetailSprites.Length);
                    var tint = idx >= 5 ? mossTint : detailTint;
                    _floorProps.Add((pos, DetailSprites[idx], tint));
                }
            }
        }
    }

    private static void DrawTiledRegion(CanvasItem canvas, Texture2D tex, Rect2 targetRect, Rect2 srcRect, float tile, Color tint)
    {
        if (targetRect.Size.X <= 0f || targetRect.Size.Y <= 0f)
            return;

        for (var y = targetRect.Position.Y; y < targetRect.End.Y; y += tile)
        {
            var h = Math.Min(tile, targetRect.End.Y - y);
            for (var x = targetRect.Position.X; x < targetRect.End.X; x += tile)
            {
                var w = Math.Min(tile, targetRect.End.X - x);
                var dst = new Rect2(x, y, w, h);
                var subSrc = new Rect2(
                    srcRect.Position,
                    new Vector2(srcRect.Size.X * (w / tile), srcRect.Size.Y * (h / tile)));
                canvas.DrawTextureRectRegion(tex, dst, subSrc, tint);
            }
        }
    }

    private static uint HashTile(uint seed, int x, int y)
    {
        unchecked
        {
            var h = seed * 374761393u + (uint)x * 668265263u + (uint)y * 2147483647u;
            h = (h ^ (h >> 13)) * 1274126177u;
            return h ^ (h >> 16);
        }
    }
}
