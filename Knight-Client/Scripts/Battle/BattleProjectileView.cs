#nullable enable
using System;
using System.Collections.Generic;
using Godot;
using SepCore.Definition;
using SepCore.Runtime.ObjectPool;

namespace SepCore.Battle;

/// <summary>子弹多交互物增幅视觉分类（纯 C#，可直接单元测试）。</summary>
public enum ProjectileVisualStyle
{
    None = 0,
    Flame = 1,
    Arcane = 2,
    Thunder = 3,
    Deflected = 4,
    FlameArcane = 5,
    FlameThunder = 6,
    ArcaneThunder = 7,
    TriElement = 8,
}

/// <summary>投射物像素精灵外形分类（纯 C#，可直接单元测试）。</summary>
public enum ProjectilePixelShape
{
    Slug,
    LongDart,
    Pellet,
    HeavyShell,
    Orb,
    Arrow,
    FrostCrystal,
    SpinningGlaive,
    GroundMine,
    CrossBolt,
}

/// <summary>投射物像素视觉解析结果（纯 C#，可直接单元测试）。</summary>
public readonly record struct ProjectilePixelVisualSpec(
    ProjectilePixelShape Shape,
    int TrailCrumbCount,
    int EnhanceWakeSparkCount,
    bool UsesRibbonTrail,
    bool UsesVectorRings);

/// <summary>投射物像素外观与尾迹解析器（纯 C#，可脱离 Godot 单元测试）。</summary>
public static class ProjectilePixelVisualResolver
{
    public static ProjectilePixelVisualSpec Resolve(uint configId, ProjectileVisualStyle style)
    {
        var shape = configId switch
        {
            2u => ProjectilePixelShape.Pellet,
            4u or 23u => ProjectilePixelShape.HeavyShell,
            5u or 13u => ProjectilePixelShape.LongDart,
            7u or 9u or 11u or 12u or 14u or 15u or 16u or 24u => ProjectilePixelShape.Orb,
            17u => ProjectilePixelShape.Arrow,
            19u => ProjectilePixelShape.FrostCrystal,
            20u => ProjectilePixelShape.SpinningGlaive,
            21u => ProjectilePixelShape.GroundMine,
            22u => ProjectilePixelShape.CrossBolt,
            _ => ProjectilePixelShape.Slug,
        };

        var isEnhanced = style != ProjectileVisualStyle.None && configId != 21u;
        var trailCrumbs = isEnhanced
            ? 3
            : configId is 4u or 5u or 7u or 13u or 17u or 23u or 24u
                ? 2
                : 0;
        var wakeSparks = isEnhanced
            ? (style >= ProjectileVisualStyle.FlameArcane ? 3 : 2)
            : 0;

        return new ProjectilePixelVisualSpec(
            Shape: shape,
            TrailCrumbCount: trailCrumbs,
            EnhanceWakeSparkCount: wakeSparks,
            UsesRibbonTrail: false,
            UsesVectorRings: false);
    }
}

/// <summary>像素投射物贴图缓存（容量上限 96，FIFO 淘汰；仅 Godot 运行时调用）。</summary>
internal static class PixelProjectileTextureCache
{
    private const int MaxCapacity = 96;
    private const string ArrowTexturePath = "res://Textures/Ninja Adventure - Asset Pack/FX/Projectile/Arrow.png";
    private const string ShurikenTexturePath = "res://Textures/Ninja Adventure - Asset Pack/FX/Projectile/Shuriken.png";
    private const string BigShurikenTexturePath = "res://Textures/Ninja Adventure - Asset Pack/FX/Projectile/BigShuriken.png";

    private readonly record struct CacheKey(
        ProjectilePixelShape Shape,
        uint BodyRgba,
        uint GlowRgba,
        uint CoreRgba,
        int Variant);

    private static readonly Color OutlineColor = new("121624");
    private static readonly Dictionary<CacheKey, Texture2D> Cache = new();
    private static readonly Queue<CacheKey> Order = new();
    private static Texture2D? _arrowTexture;
    private static bool _arrowLookupDone;
    private static Texture2D? _glaiveTexture;
    private static int _glaiveHframes = 1;
    private static bool _glaiveLookupDone;

    public static (Texture2D Texture, int Hframes, bool ExternalAsset) GetTexture(
        ProjectilePixelShape shape,
        Color body,
        Color glow,
        Color core,
        int variant = 0)
    {
        if (shape == ProjectilePixelShape.Arrow)
        {
            if (!_arrowLookupDone)
            {
                _arrowLookupDone = true;
                if (ResourceLoader.Exists(ArrowTexturePath))
                    _arrowTexture = GD.Load<Texture2D>(ArrowTexturePath);
            }
            if (_arrowTexture != null)
                return (_arrowTexture, 1, true);
        }

        if (shape == ProjectilePixelShape.SpinningGlaive)
        {
            if (!_glaiveLookupDone)
            {
                _glaiveLookupDone = true;
                if (ResourceLoader.Exists(ShurikenTexturePath))
                {
                    _glaiveTexture = GD.Load<Texture2D>(ShurikenTexturePath);
                    _glaiveHframes = 2;
                }
                else if (ResourceLoader.Exists(BigShurikenTexturePath))
                {
                    _glaiveTexture = GD.Load<Texture2D>(BigShurikenTexturePath);
                    _glaiveHframes = 2;
                }
            }
            if (_glaiveTexture != null)
                return (_glaiveTexture, _glaiveHframes, true);
        }

        var key = new CacheKey(shape, body.ToRgba32(), glow.ToRgba32(), core.ToRgba32(), variant);
        if (Cache.TryGetValue(key, out var cached))
            return (cached, shape == ProjectilePixelShape.SpinningGlaive ? 2 : 1, false);

        var image = Rasterize(shape, body, glow, core, variant);
        var tex = ImageTexture.CreateFromImage(image);
        if (Cache.Count >= MaxCapacity && Order.Count > 0)
        {
            var oldest = Order.Dequeue();
            Cache.Remove(oldest);
        }
        Cache[key] = tex;
        Order.Enqueue(key);
        return (tex, shape == ProjectilePixelShape.SpinningGlaive ? 2 : 1, false);
    }

    private static Image Rasterize(
        ProjectilePixelShape shape,
        Color body,
        Color glow,
        Color core,
        int variant)
    {
        var opaqueBody = body with { A = 1f };
        var opaqueGlow = glow with { A = 1f };
        var opaqueCore = core with { A = 1f };

        return shape switch
        {
            ProjectilePixelShape.LongDart => BuildLongDart(opaqueBody, opaqueGlow, opaqueCore),
            ProjectilePixelShape.Pellet => BuildPellet(opaqueBody, opaqueCore),
            ProjectilePixelShape.HeavyShell => BuildHeavyShell(opaqueBody, opaqueGlow, opaqueCore),
            ProjectilePixelShape.Orb => BuildOrb(opaqueBody, opaqueGlow, opaqueCore, variant > 0 ? 11 : 9),
            ProjectilePixelShape.Arrow => BuildArrowFallback(opaqueBody, opaqueCore),
            ProjectilePixelShape.FrostCrystal => BuildFrostCrystal(opaqueBody, opaqueGlow, opaqueCore),
            ProjectilePixelShape.SpinningGlaive => BuildGlaiveFallback(opaqueBody, opaqueCore),
            ProjectilePixelShape.GroundMine => BuildGroundMine(variant != 0),
            ProjectilePixelShape.CrossBolt => BuildCrossBolt(opaqueBody, opaqueGlow, opaqueCore),
            _ => BuildSlug(opaqueBody, opaqueGlow, opaqueCore),
        };
    }

    private static Image BuildSlug(Color body, Color glow, Color core)
    {
        const int w = 10;
        const int h = 6;
        var mask = new bool[w, h];
        for (var x = 1; x <= 7; x++)
        {
            mask[x, 2] = true;
            mask[x, 3] = true;
        }
        mask[8, 2] = true;
        mask[8, 3] = true;

        var img = CreateOutlinedCanvas(w, h, mask, glow);
        for (var x = 2; x <= 7; x++)
        {
            img.SetPixel(x, 2, body);
            img.SetPixel(x, 3, body);
        }
        img.SetPixel(1, 2, glow);
        img.SetPixel(1, 3, glow);
        img.SetPixel(5, 2, core);
        img.SetPixel(6, 2, core);
        img.SetPixel(7, 2, core);
        return img;
    }

    private static Image BuildLongDart(Color body, Color glow, Color core)
    {
        const int w = 14;
        const int h = 5;
        var mask = new bool[w, h];
        for (var x = 1; x <= 11; x++)
            mask[x, 2] = true;
        for (var x = 4; x <= 10; x++)
        {
            mask[x, 1] = true;
            mask[x, 3] = true;
        }
        mask[12, 2] = true;

        var img = CreateOutlinedCanvas(w, h, mask, body);
        for (var x = 1; x <= 3; x++)
            img.SetPixel(x, 2, glow);
        for (var x = 4; x <= 11; x++)
            img.SetPixel(x, 2, core);
        img.SetPixel(12, 2, core);
        return img;
    }

    private static Image BuildPellet(Color body, Color core)
    {
        const int w = 7;
        const int h = 6;
        var mask = new bool[w, h];
        for (var x = 2; x <= 4; x++)
            for (var y = 1; y <= 4; y++)
                mask[x, y] = true;
        mask[1, 2] = true;
        mask[1, 3] = true;
        mask[5, 2] = true;
        mask[5, 3] = true;

        var img = CreateOutlinedCanvas(w, h, mask, body);
        img.SetPixel(2, 2, core);
        img.SetPixel(3, 2, core);
        return img;
    }

    private static Image BuildHeavyShell(Color body, Color glow, Color core)
    {
        const int s = 11;
        var mask = new bool[s, s];
        const int c = s / 2;
        for (var x = 1; x < s - 1; x++)
        {
            for (var y = 1; y < s - 1; y++)
            {
                var dx = x - c;
                var dy = y - c;
                if (dx * dx + dy * dy <= 16)
                    mask[x, y] = true;
            }
        }

        var img = CreateOutlinedCanvas(s, s, mask, glow);
        for (var x = 2; x < s - 2; x++)
        {
            for (var y = 2; y < s - 2; y++)
            {
                var dx = x - c;
                var dy = y - c;
                var d2 = dx * dx + dy * dy;
                if (d2 <= 9)
                    img.SetPixel(x, y, body);
                if (d2 <= 2)
                    img.SetPixel(x, y, core);
            }
        }
        img.SetPixel(c - 1, c - 2, core);
        return img;
    }

    private static Image BuildOrb(Color body, Color glow, Color core, int size)
    {
        var mask = new bool[size, size];
        var c = size / 2;
        var outerR2 = size >= 11 ? 16 : 9;
        var midR2 = size >= 11 ? 9 : 5;
        for (var x = 1; x < size - 1; x++)
        {
            for (var y = 1; y < size - 1; y++)
            {
                var dx = x - c;
                var dy = y - c;
                if (dx * dx + dy * dy <= outerR2)
                    mask[x, y] = true;
            }
        }

        var img = CreateOutlinedCanvas(size, size, mask, glow);
        for (var x = 1; x < size - 1; x++)
        {
            for (var y = 1; y < size - 1; y++)
            {
                var dx = x - c;
                var dy = y - c;
                var d2 = dx * dx + dy * dy;
                if (d2 <= midR2)
                    img.SetPixel(x, y, body);
                if (d2 <= 1)
                    img.SetPixel(x, y, core);
            }
        }
        img.SetPixel(c - 1, c - 1, core);
        return img;
    }

    private static Image BuildArrowFallback(Color body, Color core)
    {
        const int w = 13;
        const int h = 5;
        var mask = new bool[w, h];
        for (var x = 1; x <= 11; x++)
            mask[x, 2] = true;
        mask[1, 1] = true;
        mask[1, 3] = true;
        mask[2, 1] = true;
        mask[2, 3] = true;
        mask[9, 1] = true;
        mask[9, 3] = true;
        mask[10, 1] = true;
        mask[10, 3] = true;

        var img = CreateOutlinedCanvas(w, h, mask, body);
        var feather = new Color("f43f5e");
        img.SetPixel(1, 1, feather);
        img.SetPixel(1, 3, feather);
        img.SetPixel(2, 1, feather);
        img.SetPixel(2, 3, feather);
        img.SetPixel(9, 1, core);
        img.SetPixel(9, 3, core);
        img.SetPixel(10, 2, core);
        img.SetPixel(11, 2, core);
        return img;
    }

    private static Image BuildFrostCrystal(Color body, Color glow, Color core)
    {
        const int s = 9;
        const int c = 4;
        var mask = new bool[s, s];
        for (var x = 1; x < s - 1; x++)
            for (var y = 1; y < s - 1; y++)
                if (Math.Abs(x - c) + Math.Abs(y - c) <= 3)
                    mask[x, y] = true;

        var img = CreateOutlinedCanvas(s, s, mask, glow);
        for (var x = 1; x < s - 1; x++)
            for (var y = 1; y < s - 1; y++)
                if (Math.Abs(x - c) + Math.Abs(y - c) <= 2)
                    img.SetPixel(x, y, body);
        img.SetPixel(c, c, core);
        img.SetPixel(c - 1, c - 1, core);
        return img;
    }

    private static Image BuildGlaiveFallback(Color body, Color core)
    {
        const int fw = 11;
        const int h = 11;
        var img = Image.CreateEmpty(fw * 2, h, false, Image.Format.Rgba8);

        for (var frame = 0; frame < 2; frame++)
        {
            var mask = new bool[fw, h];
            const int c = 5;
            if (frame == 0)
            {
                for (var i = 1; i <= 9; i++)
                {
                    mask[i, c] = true;
                    mask[c, i] = true;
                }
                mask[c - 1, c - 1] = true;
                mask[c + 1, c + 1] = true;
                mask[c - 1, c + 1] = true;
                mask[c + 1, c - 1] = true;
            }
            else
            {
                for (var d = -3; d <= 3; d++)
                {
                    mask[c + d, c + d] = true;
                    mask[c + d, c - d] = true;
                }
                mask[c - 1, c] = true;
                mask[c + 1, c] = true;
                mask[c, c - 1] = true;
                mask[c, c + 1] = true;
            }

            var sub = CreateOutlinedCanvas(fw, h, mask, body);
            sub.SetPixel(c, c, core);
            for (var x = 0; x < fw; x++)
                for (var y = 0; y < h; y++)
                    img.SetPixel(frame * fw + x, y, sub.GetPixel(x, y));
        }

        return img;
    }

    private static Image BuildGroundMine(bool ledBright)
    {
        const int s = 11;
        const int c = 5;
        var mask = new bool[s, s];
        for (var x = 1; x < s - 1; x++)
        {
            for (var y = 1; y < s - 1; y++)
            {
                var adx = Math.Abs(x - c);
                var ady = Math.Abs(y - c);
                if (adx <= 3 && ady <= 3 && adx + ady <= 5)
                    mask[x, y] = true;
            }
        }

        var casing = new Color("334155");
        var trim = new Color("65a30d");
        var led = ledBright ? new Color("dcfce7") : new Color("4ade80");
        var img = CreateOutlinedCanvas(s, s, mask, casing);
        img.SetPixel(c - 2, c - 2, trim);
        img.SetPixel(c + 2, c - 2, trim);
        img.SetPixel(c - 2, c + 2, trim);
        img.SetPixel(c + 2, c + 2, trim);
        img.SetPixel(c - 1, c, led);
        img.SetPixel(c + 1, c, led);
        img.SetPixel(c, c - 1, led);
        img.SetPixel(c, c + 1, led);
        img.SetPixel(c, c, ledBright ? Colors.White : led);
        return img;
    }

    private static Image BuildCrossBolt(Color body, Color glow, Color core)
    {
        const int s = 9;
        const int c = 4;
        var mask = new bool[s, s];
        for (var i = 1; i <= 7; i++)
        {
            mask[c, i] = true;
            mask[i, c] = true;
        }
        mask[c - 1, c - 1] = true;
        mask[c + 1, c - 1] = true;
        mask[c - 1, c + 1] = true;
        mask[c + 1, c + 1] = true;

        var img = CreateOutlinedCanvas(s, s, mask, glow);
        for (var i = 2; i <= 6; i++)
        {
            img.SetPixel(c, i, body);
            img.SetPixel(i, c, body);
        }
        img.SetPixel(c, c, core);
        return img;
    }

    private static Image CreateOutlinedCanvas(int w, int h, bool[,] mask, Color fill)
    {
        var img = Image.CreateEmpty(w, h, false, Image.Format.Rgba8);
        for (var x = 0; x < w; x++)
        {
            for (var y = 0; y < h; y++)
            {
                if (mask[x, y])
                {
                    img.SetPixel(x, y, fill);
                    continue;
                }

                var touchesBody =
                    (x > 0 && mask[x - 1, y])
                    || (x + 1 < w && mask[x + 1, y])
                    || (y > 0 && mask[x, y - 1])
                    || (y + 1 < h && mask[x, y + 1]);
                if (touchesBody)
                    img.SetPixel(x, y, OutlineColor);
            }
        }
        return img;
    }
}

/// <summary>
/// 投射物实体视图（实现 <see cref="IBattleEntityView"/>）。
/// 使用 2× 最近邻像素精灵与离散 2px 尾迹碎屑（零矢量圆环与丝带拖尾），
/// 按服务端 config_id 与增幅位掩码呈现 24 种弹道与多交互物联动视觉。
/// </summary>
public partial class BattleProjectileView : Node2D, IBattleEntityView, IPoolable
{
    public Node2D Node => this;
    public uint ConfigId { get; private set; }
    public ProjectileEnhanceKind Enhancement { get; private set; } = ProjectileEnhanceKind.ProjEnhanceNone;
    public uint EnhanceFlags { get; private set; }
    public uint ElementMask { get; private set; }
    public ProjectileVisualStyle VisualStyle { get; private set; } = ProjectileVisualStyle.None;
    public Color CoreColor => _coreColor;

    private const int MaxTrailCrumbs = 3;
    private const float TrailDisplacementThresholdSq = 7f * 7f;
    private const float GlaiveAnimFps = 18f;

    private Sprite2D? _sprite;
    private Color _baseCoreColor = new("fff4a3");
    private Color _baseGlowColor = new("ff9f43", 0.55f);
    private Color _coreColor = new("fff4a3");
    private Color _glowColor = new("ff9f43", 0.55f);
    private Color? _secondaryTrailColor;
    private ProjectilePixelVisualSpec _pixelSpec;
    private int _elementBonusTrailCrumbs;
    private int _activeSpriteVariant = -1;

    private int EffectiveTrailCrumbCount => Math.Max(_pixelSpec.TrailCrumbCount, _elementBonusTrailCrumbs);

    private readonly Vector2[] _crumbRing = new Vector2[MaxTrailCrumbs];
    private int _crumbHead;
    private int _crumbCount;
    private Vector2 _lastCrumbPos;
    private bool _hasPosition;
    private float _pulseTime;
    private float _spinAnimTime;

    /// <summary>将旧版单枚举与新版位掩码统一归一化为最终视觉类别（纯 C#，可直接单元测试）。</summary>
    public static ProjectileVisualStyle ResolveVisualStyle(ProjectileEnhanceKind legacyEnhance, uint enhanceFlags)
    {
        var flags = enhanceFlags;
        if (flags == 0u && legacyEnhance != ProjectileEnhanceKind.ProjEnhanceNone)
        {
            flags = legacyEnhance switch
            {
                ProjectileEnhanceKind.ProjEnhanceFlame => (uint)ProjectileEnhanceFlag.EnhanceFlagFlame,
                ProjectileEnhanceKind.ProjEnhanceArcane => (uint)ProjectileEnhanceFlag.EnhanceFlagArcane,
                ProjectileEnhanceKind.ProjEnhanceThunder => (uint)ProjectileEnhanceFlag.EnhanceFlagThunder,
                ProjectileEnhanceKind.ProjEnhanceDeflected => (uint)ProjectileEnhanceFlag.EnhanceFlagDeflected,
                _ => 0u,
            };
        }

        var hasFlame = (flags & (uint)ProjectileEnhanceFlag.EnhanceFlagFlame) != 0u;
        var hasArcane = (flags & (uint)ProjectileEnhanceFlag.EnhanceFlagArcane) != 0u;
        var hasThunder = (flags & (uint)ProjectileEnhanceFlag.EnhanceFlagThunder) != 0u;
        var hasDeflected = (flags & (uint)ProjectileEnhanceFlag.EnhanceFlagDeflected) != 0u;
        var hasFlameArcane = (flags & (uint)ProjectileEnhanceFlag.EnhanceFlagFlameArcane) != 0u
            || (hasFlame && hasArcane);

        if (hasFlameArcane && hasThunder)
            return ProjectileVisualStyle.TriElement;
        if (hasFlameArcane)
            return ProjectileVisualStyle.FlameArcane;
        if (hasFlame && hasThunder)
            return ProjectileVisualStyle.FlameThunder;
        if (hasArcane && hasThunder)
            return ProjectileVisualStyle.ArcaneThunder;
        if (hasDeflected)
            return ProjectileVisualStyle.Deflected;
        if (hasThunder)
            return ProjectileVisualStyle.Thunder;
        if (hasArcane)
            return ProjectileVisualStyle.Arcane;
        if (hasFlame)
            return ProjectileVisualStyle.Flame;
        return ProjectileVisualStyle.None;
    }

    private static float Snap2(float v) => MathF.Round(v * 0.5f) * 2f;

    private void DrawPixelSquare(Vector2 center, float size, Color color)
    {
        var s = MathF.Max(2f, Snap2(size));
        var half = s * 0.5f;
        DrawRect(new Rect2(Snap2(center.X) - half, Snap2(center.Y) - half, s, s), color);
    }

    private void ClearTrailCrumbs()
    {
        _crumbHead = 0;
        _crumbCount = 0;
    }

    private void EnsureSprite()
    {
        if (_sprite != null && IsInstanceValid(_sprite))
            return;

        _sprite = GetNodeOrNull<Sprite2D>("Sprite");
        if (_sprite == null)
        {
            _sprite = new Sprite2D
            {
                Name = "Sprite",
                Centered = true,
                TextureFilter = TextureFilterEnum.Nearest,
                Scale = new Vector2(BattlePixelScale.Sprite, BattlePixelScale.Sprite),
                Rotation = 0f,
            };
            AddChild(_sprite);
        }
        else
        {
            _sprite.Centered = true;
            _sprite.TextureFilter = TextureFilterEnum.Nearest;
            _sprite.Scale = new Vector2(BattlePixelScale.Sprite, BattlePixelScale.Sprite);
            _sprite.Rotation = 0f;
        }
    }

    /// <summary>选择性 2D HDR 自发光倍率（纯 C#，可直接单元测试；实体地雷与普通物理弹保持 1.0f 锐利度）。</summary>
    public static float ResolveHdrSelfModulateMultiplier(uint configId, ProjectileVisualStyle style)
    {
        if (configId == 21u)
            return 1.0f;
        if (style >= ProjectileVisualStyle.FlameArcane)
            return 1.62f;
        if (style != ProjectileVisualStyle.None)
            return 1.46f;
        if (configId is 3u or 5u or 7u or 9u or 12u or 16u or 18u or 19u or 22u or 23u or 24u)
            return 1.32f;
        return 1.0f;
    }

    /// <summary>按投射物自身元素属性位掩码解析鲜明的元素配色（纯 C#，可直接单元测试）。</summary>
    public static bool TryResolveElementPalette(uint elementMask, out Color coreColor, out Color glowColor)
    {
        if ((elementMask & (uint)ElementStatusFlag.ElementStatusBurn) != 0u)
        {
            coreColor = new Color("fef08a");
            glowColor = new Color("f97316", 0.88f);
            return true;
        }
        if ((elementMask & (uint)ElementStatusFlag.ElementStatusFreeze) != 0u)
        {
            coreColor = new Color("e0f2fe");
            glowColor = new Color("38bdf8", 0.88f);
            return true;
        }
        if ((elementMask & (uint)ElementStatusFlag.ElementStatusShock) != 0u)
        {
            coreColor = new Color("f5d0fe");
            glowColor = new Color("818cf8", 0.90f);
            return true;
        }
        if ((elementMask & (uint)ElementStatusFlag.ElementStatusPoison) != 0u)
        {
            coreColor = new Color("dcfce7");
            glowColor = new Color("4ade80", 0.88f);
            return true;
        }

        coreColor = default;
        glowColor = default;
        return false;
    }

    private void ApplyEffectiveColors()
    {
        _secondaryTrailColor = null;
        _elementBonusTrailCrumbs = 0;

        switch (VisualStyle)
        {
            case ProjectileVisualStyle.Flame:
                _coreColor = new Color("fef08a");
                _glowColor = new Color("f97316", 0.85f);
                break;
            case ProjectileVisualStyle.Arcane:
                _coreColor = new Color("f5d0fe");
                _glowColor = new Color("a855f7", 0.85f);
                break;
            case ProjectileVisualStyle.Thunder:
                _coreColor = new Color("fef9c3");
                _glowColor = new Color("38bdf8", 0.90f);
                break;
            case ProjectileVisualStyle.Deflected:
                _coreColor = Colors.White;
                _glowColor = new Color("f43f5e", 0.92f);
                break;
            case ProjectileVisualStyle.FlameArcane:
                _coreColor = new Color("fef08a");
                _glowColor = new Color("fb923c", 0.92f);
                _secondaryTrailColor = new Color("a855f7", 0.88f);
                break;
            case ProjectileVisualStyle.FlameThunder:
                _coreColor = new Color("fef9c3");
                _glowColor = new Color("f97316", 0.92f);
                _secondaryTrailColor = new Color("38bdf8", 0.92f);
                break;
            case ProjectileVisualStyle.ArcaneThunder:
                _coreColor = new Color("f5d0fe");
                _glowColor = new Color("a855f7", 0.90f);
                _secondaryTrailColor = new Color("38bdf8", 0.90f);
                break;
            case ProjectileVisualStyle.TriElement:
                _coreColor = Colors.White;
                _glowColor = new Color("fb923c", 0.95f);
                _secondaryTrailColor = new Color("c084fc", 0.92f);
                break;
            default:
                if (ConfigId != 21u && TryResolveElementPalette(ElementMask, out var elemCore, out var elemGlow))
                {
                    _coreColor = elemCore;
                    _glowColor = elemGlow;
                    _elementBonusTrailCrumbs = 2;
                }
                else
                {
                    _coreColor = _baseCoreColor;
                    _glowColor = _baseGlowColor;
                }
                break;
        }

        if (VisualStyle != ProjectileVisualStyle.None
            && !_secondaryTrailColor.HasValue
            && ConfigId != 21u
            && TryResolveElementPalette(ElementMask, out _, out var elemGlow2))
        {
            _secondaryTrailColor = elemGlow2;
        }
    }

    private void RefreshSpriteTexture(int variant = 0)
    {
        EnsureSprite();
        if (_sprite == null || !IsInstanceValid(_sprite))
            return;

        var isEnhancedOrb = _pixelSpec.Shape == ProjectilePixelShape.Orb
            && (VisualStyle != ProjectileVisualStyle.None || ElementMask != 0u || ConfigId is 7u or 9u or 24u);
        var effectiveVariant = _pixelSpec.Shape == ProjectilePixelShape.GroundMine
            ? variant
            : (isEnhancedOrb ? 1 : 0);

        var (texture, hframes, external) = PixelProjectileTextureCache.GetTexture(
            _pixelSpec.Shape,
            _coreColor,
            _glowColor,
            Colors.White,
            effectiveVariant);

        _activeSpriteVariant = effectiveVariant;
        _sprite.Texture = texture;
        _sprite.Hframes = hframes;
        _sprite.Vframes = 1;
        _sprite.Frame = hframes > 1 ? ((int)MathF.Floor(_spinAnimTime * GlaiveAnimFps)) % hframes : 0;
        _sprite.Scale = new Vector2(BattlePixelScale.Sprite, BattlePixelScale.Sprite);
        _sprite.TextureFilter = TextureFilterEnum.Nearest;
        _sprite.Modulate = external && (VisualStyle != ProjectileVisualStyle.None || ElementMask != 0u)
            ? _glowColor.Lerp(Colors.White, 0.35f) with { A = 1f }
            : Colors.White;
        var hdr = ResolveHdrSelfModulateMultiplier(ConfigId, VisualStyle);
        if (ElementMask != 0u && ConfigId != 21u)
            hdr = MathF.Max(hdr, 1.42f);
        _sprite.SelfModulate = new Color(hdr, hdr, hdr, 1f);
    }

    public override void _Ready()
    {
        EnsureSprite();
    }

    public void OnSpawn()
    {
        EnsureSprite();
        Visible = true;
        _hasPosition = false;
        _pulseTime = 0f;
        _spinAnimTime = 0f;
        _activeSpriteVariant = -1;
        ClearTrailCrumbs();
        Enhancement = ProjectileEnhanceKind.ProjEnhanceNone;
        EnhanceFlags = 0u;
        ElementMask = 0u;
        _elementBonusTrailCrumbs = 0;
        VisualStyle = ProjectileVisualStyle.None;
        _secondaryTrailColor = null;
        Rotation = 0f;
        if (_sprite != null && IsInstanceValid(_sprite))
        {
            _sprite.Frame = 0;
            _sprite.Visible = true;
        }
    }

    public void OnDespawn()
    {
        ClearTrailCrumbs();
        _hasPosition = false;
        _spinAnimTime = 0f;
        _activeSpriteVariant = -1;
        Visible = false;
        if (_sprite != null && IsInstanceValid(_sprite))
        {
            _sprite.Visible = false;
            _sprite.SelfModulate = Colors.White;
        }
    }

    public void Configure(uint configId)
    {
        ConfigId = configId;
        var proj = GameCatalog.GetProjectile(configId);
        _baseCoreColor = new Color(proj.CoreColorHex);
        var glow = new Color(proj.GlowColorHex);
        _baseGlowColor = new Color(glow.R, glow.G, glow.B, proj.IsExplosiveVfx ? 0.6f : 0.55f);
        _coreColor = _baseCoreColor;
        _glowColor = _baseGlowColor;
        _secondaryTrailColor = null;
        Enhancement = ProjectileEnhanceKind.ProjEnhanceNone;
        EnhanceFlags = 0u;
        ElementMask = 0u;
        _elementBonusTrailCrumbs = 0;
        VisualStyle = ProjectileVisualStyle.None;
        _pixelSpec = ProjectilePixelVisualResolver.Resolve(configId, VisualStyle);

        ClearTrailCrumbs();
        _hasPosition = false;
        _spinAnimTime = 0f;
        _activeSpriteVariant = -1;
        RefreshSpriteTexture(0);
        QueueRedraw();
    }

    public void UpdateEnhancement(ProjectileEnhanceKind enhance, uint enhanceFlags = 0u)
    {
        var style = ResolveVisualStyle(enhance, enhanceFlags);
        if (Enhancement == enhance && EnhanceFlags == enhanceFlags && VisualStyle == style)
            return;

        Enhancement = enhance;
        EnhanceFlags = enhanceFlags;
        VisualStyle = style;
        ApplyEffectiveColors();

        _pixelSpec = ProjectilePixelVisualResolver.Resolve(ConfigId, VisualStyle);
        RefreshSpriteTexture(_activeSpriteVariant < 0 ? 0 : _activeSpriteVariant);
        QueueRedraw();
    }

    public void UpdateElementMask(uint elementMask)
    {
        if (ElementMask == elementMask)
            return;

        ElementMask = elementMask;
        ApplyEffectiveColors();
        RefreshSpriteTexture(_activeSpriteVariant < 0 ? 0 : _activeSpriteVariant);
        QueueRedraw();
    }

    public void ApplyWorldState(Vector2 godotPosition, float facingRadians, bool moving, bool alive)
    {
        if (godotPosition.IsFinite())
        {
            if (!_hasPosition || _lastCrumbPos.DistanceSquaredTo(godotPosition) > 120f * 120f)
            {
                ClearTrailCrumbs();
                _lastCrumbPos = godotPosition;
            }
            GlobalPosition = godotPosition;
            _hasPosition = true;
            if (EffectiveTrailCrumbCount > 0)
                TryRecordCrumb(godotPosition);
        }

        if (float.IsFinite(facingRadians))
            Rotation = ConfigId is 20u or 21u ? 0f : facingRadians;

        Visible = alive;
        if (_sprite != null && IsInstanceValid(_sprite))
            _sprite.Visible = alive;
    }

    private void TryRecordCrumb(Vector2 worldPos)
    {
        if (_lastCrumbPos.DistanceSquaredTo(worldPos) < TrailDisplacementThresholdSq)
            return;

        _lastCrumbPos = worldPos;
        if (_crumbCount < MaxTrailCrumbs)
        {
            _crumbRing[(_crumbHead + _crumbCount) % MaxTrailCrumbs] = worldPos;
            _crumbCount++;
        }
        else
        {
            _crumbRing[_crumbHead] = worldPos;
            _crumbHead = (_crumbHead + 1) % MaxTrailCrumbs;
        }
    }

    public override void _Process(double delta)
    {
        var dt = (float)Math.Clamp(delta, 0.0, 0.1);
        _pulseTime += dt * 14f;

        if (!Visible)
            return;

        if (_pixelSpec.Shape == ProjectilePixelShape.SpinningGlaive && _sprite != null && IsInstanceValid(_sprite) && _sprite.Hframes > 1)
        {
            _spinAnimTime += dt;
            _sprite.Frame = ((int)MathF.Floor(_spinAnimTime * GlaiveAnimFps)) % _sprite.Hframes;
        }
        else if (_pixelSpec.Shape == ProjectilePixelShape.GroundMine)
        {
            var blinkVariant = MathF.Sin(_pulseTime * 1.35f) > 0.1f ? 1 : 0;
            if (blinkVariant != _activeSpriteVariant)
                RefreshSpriteTexture(blinkVariant);
        }

        if (EffectiveTrailCrumbCount > 0 || _pixelSpec.EnhanceWakeSparkCount > 0 || _pixelSpec.Shape == ProjectilePixelShape.GroundMine)
            QueueRedraw();
    }

    private Vector2 WorldToLocalOffset(Vector2 worldPos)
    {
        var d = worldPos - GlobalPosition;
        if (MathF.Abs(Rotation) < 0.0001f)
            return d;
        var c = MathF.Cos(-Rotation);
        var s = MathF.Sin(-Rotation);
        return new Vector2(d.X * c - d.Y * s, d.X * s + d.Y * c);
    }

    public override void _Draw()
    {
        if (_pixelSpec.Shape == ProjectilePixelShape.GroundMine)
        {
            var blink = 0.5f + 0.5f * MathF.Sin(_pulseTime * 1.35f);
            var acid = new Color("a3e635");
            var green = new Color("4ade80");
            const float sensorR = 18f;
            for (var i = 0; i < 8; i++)
            {
                var ang = i * (Mathf.Tau / 8f);
                var pt = new Vector2(Snap2(MathF.Cos(ang) * sensorR), Snap2(MathF.Sin(ang) * sensorR));
                var col = ((i & 1) == 0 ? acid : green) with { A = 0.55f + 0.40f * blink };
                DrawPixelSquare(pt, 2f, col);
            }
            return;
        }

        // 离散 2px 对齐尾迹碎屑（4×4 → 2×2）
        var drawCrumbs = Math.Min(EffectiveTrailCrumbCount, _crumbCount);
        for (var i = 0; i < drawCrumbs; i++)
        {
            var ringIndex = (_crumbHead + _crumbCount - 1 - i) % MaxTrailCrumbs;
            var localPos = WorldToLocalOffset(_crumbRing[ringIndex]);
            var size = i == 0 ? 4f : 2f;
            var alpha = i == 0 ? 0.85f : (i == 1 ? 0.72f : 0.50f);
            var baseCol = (_secondaryTrailColor.HasValue && (i & 1) == 1)
                ? _secondaryTrailColor.Value
                : (i == 1 ? _coreColor : _glowColor);
            DrawPixelSquare(localPos, size, baseCol with { A = alpha });
        }

        // 强化元素尾迹火花（2×2 像素点）
        for (var i = 0; i < _pixelSpec.EnhanceWakeSparkCount; i++)
        {
            var phase = _pulseTime * 0.65f + i * (Mathf.Tau / Math.Max(1, _pixelSpec.EnhanceWakeSparkCount));
            var backX = -8f - i * 4f;
            var sideY = MathF.Sin(phase) * 6f;
            var sparkCol = i switch
            {
                0 => _glowColor with { A = 0.95f },
                1 => (_secondaryTrailColor ?? _coreColor) with { A = 0.95f },
                _ => new Color("fef08a", 0.95f),
            };
            DrawPixelSquare(new Vector2(backX, sideY), 2f, sparkCol);
        }
    }
}
