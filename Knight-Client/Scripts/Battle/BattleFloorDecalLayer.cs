#nullable enable
using System;
using System.Collections.Generic;
using Godot;

namespace SepCore.Battle;

/// <summary>地面持久战斗留痕类型（渲染在 Floor 之上、Walls/Entities 之下）。</summary>
public enum BattleDecalKind
{
    ScorchCrater = 1,
    QuakeCracks = 2,
    FrostPatch = 3,
    VenomStain = 4,
    ArcaneScorch = 5,
}

/// <summary>地面战斗留痕规格（纯 C#）。</summary>
public readonly record struct BattleDecalSpec(
    BattleDecalKind Kind,
    float HoldSec,
    float FadeSec,
    float CoolEmberSec,
    float BaseAlpha);

/// <summary>高频喷射/命中地面留痕节流器（纯 C#，防止凛冬喷射器等高频武器瞬间刷爆 FIFO 队列）。</summary>
public sealed class BattleDecalThrottle
{
    private readonly float _minDistanceSq;
    private readonly double _minIntervalSec;
    private readonly Dictionary<BattleDecalKind, (Vector2 Pos, double Time)> _lastByKind = new();

    public BattleDecalThrottle(float minDistancePx = 20f, double minIntervalSec = 0.25)
    {
        var safeDist = float.IsFinite(minDistancePx) && minDistancePx >= 0f ? minDistancePx : 20f;
        _minDistanceSq = safeDist * safeDist;
        _minIntervalSec = double.IsFinite(minIntervalSec) && minIntervalSec >= 0.0 ? minIntervalSec : 0.25;
    }

    public bool Allow(BattleDecalKind kind, Vector2 godotPos, double nowSec)
    {
        if (!godotPos.IsFinite() || !double.IsFinite(nowSec))
            return false;

        if (_lastByKind.TryGetValue(kind, out var prev))
        {
            var elapsed = nowSec - prev.Time;
            if (elapsed >= 0.0 && elapsed < _minIntervalSec && prev.Pos.DistanceSquaredTo(godotPos) < _minDistanceSq)
                return false;
        }

        _lastByKind[kind] = (godotPos, nowSec);
        return true;
    }

    public void Reset() => _lastByKind.Clear();
}

/// <summary>
/// 地面战斗留痕层（ZIndex = -1, ZAsRelative = false）：
/// - 在 %Floor (-3) / %FloorDetail (-2) 之上、Walls/Entities (0) 之下渲染 2× 像素弹坑、裂纹、冰霜、毒渍与奥术焦痕；
/// - FIFO 上限 28 个，留存 5.5s 后 2.0s 平滑淡出。
/// </summary>
public partial class BattleFloorDecalLayer : Node2D
{
    public const int MaxDecals = 28;

    private static readonly Dictionary<BattleDecalKind, ImageTexture> TextureCache = new();
    private readonly Queue<DecalNode> _decals = new();
    private readonly BattleDecalThrottle _throttle = new(minDistancePx: 20f, minIntervalSec: 0.25);
    private double _clockSeconds;

    public int ActiveDecalCount => _decals.Count;

    public static BattleDecalSpec ResolveSpec(BattleDecalKind kind) => kind switch
    {
        BattleDecalKind.ScorchCrater => new BattleDecalSpec(kind, 5.5f, 2.0f, 0.60f, 0.86f),
        BattleDecalKind.QuakeCracks => new BattleDecalSpec(kind, 5.5f, 2.0f, 0.35f, 0.82f),
        BattleDecalKind.FrostPatch => new BattleDecalSpec(kind, 4.5f, 1.8f, 0.0f, 0.72f),
        BattleDecalKind.VenomStain => new BattleDecalSpec(kind, 5.5f, 2.0f, 0.0f, 0.76f),
        BattleDecalKind.ArcaneScorch => new BattleDecalSpec(kind, 5.5f, 2.0f, 0.55f, 0.80f),
        _ => new BattleDecalSpec(kind, 5.0f, 1.8f, 0.0f, 0.75f),
    };

    public override void _Ready()
    {
        ZAsRelative = false;
        ZIndex = -1;
        TextureFilter = TextureFilterEnum.Nearest;
    }

    public override void _Process(double delta)
    {
        _clockSeconds += Math.Clamp(delta, 0.0, 0.1);
    }

    public void SpawnDecal(BattleDecalKind kind, Vector2 godotPos, float scaleMultiplier = 1.0f, bool bypassThrottle = false)
    {
        if (!godotPos.IsFinite())
            return;
        if (!bypassThrottle && !_throttle.Allow(kind, godotPos, _clockSeconds))
            return;

        PruneAndCap();
        var spec = ResolveSpec(kind);
        var tex = GetOrCreateTexture(kind);
        var safeScale = float.IsFinite(scaleMultiplier) ? Math.Clamp(scaleMultiplier, 0.5f, 2.0f) : 1.0f;
        var snapped = new Vector2(MathF.Round(godotPos.X * 0.5f) * 2f, MathF.Round(godotPos.Y * 0.5f) * 2f);

        var node = new DecalNode(tex, spec, safeScale)
        {
            Position = snapped,
        };
        _decals.Enqueue(node);
        AddChild(node);
    }

    public void ClearDecals()
    {
        _throttle.Reset();
        _decals.Clear();
        foreach (var child in GetChildren())
        {
            if (!IsInstanceValid(child))
                continue;
            if (child.GetParent() == this)
                RemoveChild(child);
            if (!child.IsQueuedForDeletion())
                child.QueueFree();
        }
    }

    private void PruneAndCap()
    {
        var count = _decals.Count;
        for (var i = 0; i < count; i++)
        {
            var candidate = _decals.Dequeue();
            if (IsInstanceValid(candidate) && !candidate.IsQueuedForDeletion())
                _decals.Enqueue(candidate);
        }

        while (_decals.Count >= MaxDecals)
        {
            var oldest = _decals.Dequeue();
            if (!IsInstanceValid(oldest))
                continue;
            if (oldest.GetParent() == this)
                RemoveChild(oldest);
            if (!oldest.IsQueuedForDeletion())
                oldest.QueueFree();
        }
    }

    private static ImageTexture GetOrCreateTexture(BattleDecalKind kind)
    {
        if (TextureCache.TryGetValue(kind, out var cached))
            return cached;

        var img = kind switch
        {
            BattleDecalKind.ScorchCrater => BuildScorchCrater(),
            BattleDecalKind.QuakeCracks => BuildQuakeCracks(),
            BattleDecalKind.FrostPatch => BuildFrostPatch(),
            BattleDecalKind.VenomStain => BuildVenomStain(),
            BattleDecalKind.ArcaneScorch => BuildArcaneScorch(),
            _ => BuildScorchCrater(),
        };
        var tex = ImageTexture.CreateFromImage(img);
        TextureCache[kind] = tex;
        return tex;
    }

    private static Image BuildScorchCrater()
    {
        const int s = 26;
        const float c = (s - 1) * 0.5f;
        var img = Image.CreateEmpty(s, s, false, Image.Format.Rgba8);
        var darkChar = new Color("0f0d12", 0.90f);
        var soot = new Color("272128", 0.72f);
        var ash = new Color("473e47", 0.55f);

        for (var y = 0; y < s; y++)
        {
            for (var x = 0; x < s; x++)
            {
                var dx = (x - c) / 11f;
                var dy = (y - c) / 9f;
                var d = MathF.Sqrt(dx * dx + dy * dy);
                var jitter = (((x * 17 + y * 31) % 7) - 3) * 0.045f;
                var v = d + jitter;
                if (v < 0.48f)
                    img.SetPixel(x, y, darkChar);
                else if (v < 0.80f)
                    img.SetPixel(x, y, soot);
                else if (v < 0.98f && ((x + y) & 1) == 0)
                    img.SetPixel(x, y, ash);
            }
        }
        return img;
    }

    private static Image BuildQuakeCracks()
    {
        const int s = 30;
        const int c = s / 2;
        var img = Image.CreateEmpty(s, s, false, Image.Format.Rgba8);
        var fissure = new Color("110f14", 0.92f);
        var chip = new Color("4a444d", 0.70f);

        var rays = new (int Dx, int Dy)[]
        {
            (1, 0), (-1, 0), (0, 1), (0, -1),
            (1, 1), (-1, 1), (1, -1), (-1, -1),
        };
        for (var r = 0; r < rays.Length; r++)
        {
            var (dx, dy) = rays[r];
            var len = r < 4 ? 12 : 9;
            var x = c;
            var y = c;
            for (var step = 0; step < len; step++)
            {
                if (x >= 1 && x < s - 1 && y >= 1 && y < s - 1)
                {
                    img.SetPixel(x, y, fissure);
                    if (step % 2 == 0)
                        img.SetPixel(x + dy, y - dx, chip);
                }
                x += dx;
                y += dy;
                if (step == len / 2)
                {
                    if (dx == 0) x += (r % 2 == 0 ? 1 : -1);
                    else y += (r % 2 == 0 ? 1 : -1);
                }
            }
        }
        for (var dx = -2; dx <= 2; dx++)
            for (var dy = -2; dy <= 2; dy++)
                if (dx * dx + dy * dy <= 4)
                    img.SetPixel(c + dx, c + dy, fissure);
        return img;
    }

    private static Image BuildFrostPatch()
    {
        const int s = 22;
        const float c = (s - 1) * 0.5f;
        var img = Image.CreateEmpty(s, s, false, Image.Format.Rgba8);
        var iceEdge = new Color("38bdf8", 0.58f);
        var iceMid = new Color("7dd3fc", 0.48f);
        var iceSpark = new Color("e0f2fe", 0.78f);

        for (var y = 0; y < s; y++)
        {
            for (var x = 0; x < s; x++)
            {
                var adx = MathF.Abs(x - c);
                var ady = MathF.Abs(y - c);
                var d = (adx + ady) * 0.65f + MathF.Max(adx, ady) * 0.35f;
                var n = ((x * 23 + y * 13) % 5) * 0.45f;
                if (d + n < 5.5f)
                    img.SetPixel(x, y, iceMid);
                else if (d + n < 8.2f && ((x + y) & 1) == 0)
                    img.SetPixel(x, y, iceEdge);
            }
        }
        img.SetPixel(10, 10, iceSpark);
        img.SetPixel(11, 10, iceSpark);
        img.SetPixel(10, 11, iceSpark);
        img.SetPixel(14, 8, iceSpark);
        img.SetPixel(7, 13, iceSpark);
        return img;
    }

    private static Image BuildVenomStain()
    {
        const int s = 26;
        const float c = (s - 1) * 0.5f;
        var img = Image.CreateEmpty(s, s, false, Image.Format.Rgba8);
        var darkRim = new Color("3b0764", 0.68f);
        var sludge = new Color("4d7c0f", 0.62f);
        var accent = new Color("a3e635", 0.55f);

        for (var y = 0; y < s; y++)
        {
            for (var x = 0; x < s; x++)
            {
                var dx = (x - c) / 10.5f;
                var dy = (y - c) / 8.5f;
                var wobble = MathF.Sin(x * 0.9f) * 0.08f + MathF.Cos(y * 1.1f) * 0.08f;
                var d = MathF.Sqrt(dx * dx + dy * dy) + wobble;
                if (d < 0.62f)
                    img.SetPixel(x, y, sludge);
                else if (d < 0.94f)
                    img.SetPixel(x, y, darkRim);
            }
        }
        img.SetPixel(9, 10, accent);
        img.SetPixel(16, 13, accent);
        img.SetPixel(12, 16, accent);
        return img;
    }

    private static Image BuildArcaneScorch()
    {
        const int s = 26;
        const int c = s / 2;
        var img = Image.CreateEmpty(s, s, false, Image.Format.Rgba8);
        var dark = new Color("1e1036", 0.85f);
        var violet = new Color("7e22ce", 0.62f);
        var glint = new Color("e879f9", 0.72f);

        for (var y = 0; y < s; y++)
        {
            for (var x = 0; x < s; x++)
            {
                var dx = Math.Abs(x - c);
                var dy = Math.Abs(y - c);
                if (dx + dy <= 7)
                    img.SetPixel(x, y, dark);
                else if (dx + dy <= 10 && ((x + y) & 1) == 0)
                    img.SetPixel(x, y, violet);
            }
        }
        for (var i = -9; i <= 9; i++)
        {
            img.SetPixel(c + i, c, i % 3 == 0 ? glint : violet);
            img.SetPixel(c, c + i, i % 3 == 0 ? glint : violet);
        }
        img.SetPixel(c, c, new Color("fef08a", 0.85f));
        return img;
    }

    private sealed partial class DecalNode : Sprite2D
    {
        private readonly BattleDecalSpec _spec;
        private readonly float _totalSec;
        private float _elapsed;

        public DecalNode(ImageTexture texture, BattleDecalSpec spec, float scaleMultiplier)
        {
            _spec = spec;
            _totalSec = spec.HoldSec + MathF.Max(0.1f, spec.FadeSec);
            Texture = texture;
            TextureFilter = TextureFilterEnum.Nearest;
            Scale = new Vector2(BattlePixelScale.Sprite * scaleMultiplier, BattlePixelScale.Sprite * scaleMultiplier);
            Modulate = new Color(1f, 1f, 1f, spec.BaseAlpha);
        }

        public override void _Process(double delta)
        {
            _elapsed += (float)Math.Clamp(delta, 0.0, 0.1);
            if (_elapsed >= _totalSec)
            {
                QueueFree();
                return;
            }

            var fade = _elapsed <= _spec.HoldSec
                ? 1f
                : Math.Clamp(1f - (_elapsed - _spec.HoldSec) / MathF.Max(0.1f, _spec.FadeSec), 0f, 1f);

            // 焦痕/奥术痕迹前 0.6s 从余烬暖色冷却为暗焦色
            var coolTint = Colors.White;
            if (_spec.CoolEmberSec > 0f && _elapsed < _spec.CoolEmberSec)
            {
                var heat = 1f - _elapsed / _spec.CoolEmberSec;
                var ember = _spec.Kind == BattleDecalKind.ArcaneScorch
                    ? new Color(1.45f, 0.95f, 1.55f, 1f)
                    : new Color(1.55f, 0.92f, 0.55f, 1f);
                coolTint = Colors.White.Lerp(ember, heat);
            }

            Modulate = new Color(coolTint.R, coolTint.G, coolTint.B, _spec.BaseAlpha * fade);
        }
    }
}
