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
        float doorPulseTime)
    {
        EnsureTextures();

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

        // 2. Boss / 精英房中央地面法阵纹饰
        if (map.Kind is BattleRoomKind.Boss or BattleRoomKind.Elite)
        {
            var center = bounds.GetCenter();
            var ringColor = map.Kind == BattleRoomKind.Boss
                ? new Color("ef4444", 0.16f)
                : new Color("facc15", 0.14f);
            canvas.DrawArc(center, 92f, 0f, Mathf.Tau, 40, ringColor, 2.5f);
            canvas.DrawArc(center, 66f, 0f, Mathf.Tau, 32, ringColor, 1.8f);
        }

        // 3. 地面细节装饰（碎石、裂纹、苔草、头骨）
        EnsureFloorProps(map, wallRects, cols, rows, tile, floorColor);
        if (_detailTex != null)
        {
            foreach (var (pos, src, tint) in _floorProps)
                canvas.DrawTextureRectRegion(_detailTex, new Rect2(pos, new Vector2(24f, 24f)), src, tint);
        }

        // 4. 出口传送区与宝石柱
        DrawExitGate(canvas, map.ExitZoneGodot, doorOpen, doorPulseTime);

        // 5. 2.5D 立体墙体（地面投影 + 顶盖 + 立面）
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

    private void DrawExitGate(CanvasItem canvas, Rect2 exitRect, bool doorOpen, float doorPulseTime)
    {
        if (doorOpen)
        {
            var pulse = 0.28f + 0.14f * MathF.Sin(doorPulseTime);
            canvas.DrawRect(exitRect, new Color(0.18f, 0.85f, 0.45f, pulse));
            canvas.DrawRect(exitRect, new Color("4ade80"), false, 2.5f);
            var center = exitRect.GetCenter();
            canvas.DrawLine(center + new Vector2(-14, 0), center + new Vector2(14, 0), new Color("bbf7d0"), 3f);
            canvas.DrawLine(center + new Vector2(4, -9), center + new Vector2(14, 0), new Color("bbf7d0"), 3f);
            canvas.DrawLine(center + new Vector2(4, 9), center + new Vector2(14, 0), new Color("bbf7d0"), 3f);
        }
        else
        {
            canvas.DrawRect(exitRect, new Color(0.75f, 0.22f, 0.22f, 0.20f));
            canvas.DrawRect(exitRect, new Color("ef4444", 0.75f), false, 2f);
            for (var barY = exitRect.Position.Y + 12f; barY < exitRect.End.Y; barY += 16f)
            {
                canvas.DrawLine(
                    new Vector2(exitRect.Position.X + 4f, barY),
                    new Vector2(exitRect.End.X - 4f, barY),
                    new Color("fca5a5", 0.55f),
                    2.5f);
            }
        }

        if (_dungeonTex != null)
        {
            var orbSrc = doorOpen ? BlueOrbPedestal : RedOrbPedestal;
            var topPost = new Rect2(exitRect.Position.X - 4f, exitRect.Position.Y - 26f, 28f, 28f);
            var botPost = new Rect2(exitRect.Position.X - 4f, exitRect.End.Y - 2f, 28f, 28f);
            canvas.DrawTextureRectRegion(_dungeonTex, topPost, orbSrc);
            canvas.DrawTextureRectRegion(_dungeonTex, botPost, orbSrc);
        }
    }

    private void EnsureFloorProps(
        BattleMapDefinition map,
        IReadOnlyList<Rect2> wallRects,
        int cols,
        int rows,
        float tile,
        Color floorColor)
    {
        if (_cachedMapId == map.MapId)
            return;

        _cachedMapId = map.MapId;
        _floorProps.Clear();

        var exit = map.ExitZoneGodot.Grow(16f);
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
                if (exit.Intersects(propRect))
                    continue;

                var blocked = false;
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
