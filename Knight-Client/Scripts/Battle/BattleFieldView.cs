#nullable enable
using System;
using Godot;
using SepCore.Definition;
using SepCore.Runtime.ObjectPool;

namespace SepCore.Battle;

/// <summary>
/// 战场部署型交互物/场域实体视图（实现 <see cref="IBattleEntityView"/>，对应 <see cref="EntityType.EntityField"/>）。
/// 采用高辨识度像素风 Node2D._Draw 绘制 5 类协作技能场域：
/// - 烈焰战旗（FieldFlameBanner）：竖直增幅门 + 火焰光带 + 蓄能环
/// - 奥术棱镜（FieldArcanePrism）：旋转紫色棱镜水晶 + 蓄能光晕
/// - 共鸣圣光阵（FieldResonanceAura）：按 FieldTier（1/2/3）分级金色光圈 + 3 人净化外环
/// - 单向转换光盾（FieldConversionShield）：朝向 Facing 的弧形青蓝光壁 + 蓄能高亮
/// - 暗影残像（FieldShadowClone）：暗红半透明残影 + 队友增速圈
/// - 敌方危险池（FieldHazardPool）：沸腾冒泡的橙红熔岩/毒液危险地面池（醒目红边与危险警示圈）
/// - 跨大关次元传送门（FieldStagePortal）：旋转紫金次元漩涡光环、星尘粒子与中心提示光柱
/// </summary>
public partial class BattleFieldView : Node2D, IBattleEntityView, IPoolable
{
    public Node2D Node => this;
    public FieldKind FieldKind { get; private set; }
    public uint OwnerId { get; private set; }
    public float RadiusTiles { get; private set; } = 2.0f;
    public float ChargeRatio { get; private set; }
    public uint Tier { get; private set; } = 1u;
    public bool Alive { get; private set; } = true;

    public const float ConversionShieldHalfSpanRad = 0.92f; // ~105 度弧形光壁
    public const float ConversionShieldEnhanceThreshold = 0.50f; // 对齐服务端 conversionShieldEnhanceRatio = 0.5
    public const float ShadowCloneBoostRadiusTiles = 1.6f;

    /// <summary>烈焰战旗半宽像素（精确对齐服务端权威半宽 radiusPx）。</summary>
    public static float ComputeFlameBannerHalfWidthPx(float radiusPx) => MathF.Max(0f, radiusPx);

    /// <summary>单向转换光盾弧半径像素（使弧两端锚点精确落在权威 ±radiusPx 弦端点）。</summary>
    public static float ComputeConversionShieldArcRadiusPx(float radiusPx)
        => MathF.Max(0f, radiusPx) / MathF.Sin(ConversionShieldHalfSpanRad);

    /// <summary>暗影残像队友增速光环半径像素（1.6u 权威半径）。</summary>
    public static float ComputeShadowCloneBoostRadiusPx(float tileSizePixels)
        => ShadowCloneBoostRadiusTiles * MathF.Max(1f, tileSizePixels);

    /// <summary>判定场域是否处于跨角色协同高阶态（Tier >= 2：奥术棱镜火奥充能态 / 转换光盾圣域堡垒态 / 圣光阵共鸣态）。</summary>
    public static bool IsSynergyActive(FieldKind kind, uint tier)
        => tier >= 2u && kind is FieldKind.FieldArcanePrism
            or FieldKind.FieldConversionShield
            or FieldKind.FieldResonanceAura;

    /// <summary>判定单向转换光盾是否已激活友军子弹雷电穿透强化（圣域协同或充能 >= 50%）。</summary>
    public static bool IsConversionShieldThunderReady(float chargeRatio, uint tier)
        => IsSynergyActive(FieldKind.FieldConversionShield, tier)
            || (float.IsFinite(chargeRatio) && chargeRatio >= ConversionShieldEnhanceThreshold - 1e-4f);

    /// <summary>部署型交互物落地与状态跃迁时短暂显示的 4 字战术微标签（严格零数字）。</summary>
    public static string ResolveTacticalHintTag(FieldKind kind, float chargeRatio, uint tier) => kind switch
    {
        FieldKind.FieldFlameBanner => "穿弹附火",
        FieldKind.FieldArcanePrism => IsSynergyActive(kind, tier) ? "火奥分裂!" : "射入分裂",
        FieldKind.FieldResonanceAura => tier >= 3u ? "净化圣阵!" : (tier == 2u ? "共鸣回蓝!" : "入阵回盾"),
        FieldKind.FieldConversionShield => IsConversionShieldThunderReady(chargeRatio, tier) ? "穿盾附雷!" : "挡弹充能",
        FieldKind.FieldShadowClone => "近身加速",
        _ => "",
    };

    /// <summary>判定场域是否为敌方持续危险区（用于区分敌方红边危险池与友方协作场域）。</summary>
    public static bool IsHostileField(FieldKind kind)
        => kind == FieldKind.FieldHazardPool;

    /// <summary>判定场域是否为 Boss 房跨大关次元传送门（1-5 / 2-5 通关开启）。</summary>
    public static bool IsStagePortal(FieldKind kind)
        => kind == FieldKind.FieldStagePortal;

    private float _facingRadians;
    private float _animTime;
    private float _tileSizePixels = 32f;
    private Label? _hintTagLabel;
    private float _hintTagTimer;
    private string _lastHintTag = "";

    private const float SpawnHintDurationSec = 1.8f;
    private const float UpgradeHintDurationSec = 1.5f;
    private const float HintFadeWindowSec = 0.45f;

    public override void _Ready()
    {
        ZIndex = 8;
        TextureFilter = TextureFilterEnum.Nearest;
    }

    public void OnSpawn()
    {
        Alive = true;
        Visible = true;
        _animTime = 0f;
        _hintTagTimer = SpawnHintDurationSec;
        _lastHintTag = "";
    }

    public void OnDespawn()
    {
        Alive = false;
        Visible = false;
        ChargeRatio = 0f;
        _animTime = 0f;
        _facingRadians = 0f;
        FieldKind = default;
        OwnerId = 0;
        RadiusTiles = 2.0f;
        Tier = 1u;
        _hintTagTimer = 0f;
        _lastHintTag = "";
        if (_hintTagLabel != null && IsInstanceValid(_hintTagLabel))
            _hintTagLabel.Visible = false;
        SelfModulate = Colors.White;
    }

    public void Configure(
        FieldKind kind,
        uint ownerId,
        float radiusTiles,
        float chargeRatio,
        uint tier,
        float tileSizePixels = 32f)
    {
        FieldKind = kind;
        OwnerId = ownerId;
        _tileSizePixels = float.IsFinite(tileSizePixels) && tileSizePixels > 1f ? tileSizePixels : 32f;
        UpdateFieldState(radiusTiles, chargeRatio, tier, _facingRadians);
    }

    public void UpdateFieldState(float radiusTiles, float chargeRatio, uint tier, float facingRadians)
    {
        RadiusTiles = float.IsFinite(radiusTiles) && radiusTiles > 0.1f ? radiusTiles : 2.0f;
        ChargeRatio = float.IsFinite(chargeRatio) ? Math.Clamp(chargeRatio, 0f, 1f) : 0f;
        Tier = Math.Max(1u, tier);
        if (float.IsFinite(facingRadians))
            _facingRadians = facingRadians;
        var thunderReady = FieldKind == FieldKind.FieldConversionShield
            && IsConversionShieldThunderReady(ChargeRatio, Tier);
        var hdr = FieldKind == FieldKind.FieldStagePortal || IsSynergyActive(FieldKind, Tier) || thunderReady
            ? 1.52f
            : FieldKind is FieldKind.FieldFlameBanner or FieldKind.FieldArcanePrism
                or FieldKind.FieldResonanceAura or FieldKind.FieldConversionShield
                ? 1.36f
                : 1.22f;
        SelfModulate = new Color(hdr, hdr, hdr, 1f);

        var tag = ResolveTacticalHintTag(FieldKind, ChargeRatio, Tier);
        if (!string.IsNullOrEmpty(tag))
        {
            if (_lastHintTag.Length > 0 && tag != _lastHintTag)
                _hintTagTimer = UpgradeHintDurationSec;
            _lastHintTag = tag;
            EnsureHintTagLabel(tag);
        }
        else if (_hintTagLabel != null && IsInstanceValid(_hintTagLabel))
        {
            _hintTagLabel.Visible = false;
        }

        QueueRedraw();
    }

    private void EnsureHintTagLabel(string text)
    {
        if (_hintTagLabel == null || !IsInstanceValid(_hintTagLabel))
        {
            _hintTagLabel = new Label
            {
                Name = "FieldHintTag",
                HorizontalAlignment = HorizontalAlignment.Center,
                VerticalAlignment = VerticalAlignment.Center,
                MouseFilter = Control.MouseFilterEnum.Ignore,
                Size = new Vector2(96f, 18f),
                Position = new Vector2(-48f, -44f),
                ZIndex = 24,
            };
            _hintTagLabel.AddThemeFontSizeOverride("font_size", 11);
            _hintTagLabel.AddThemeConstantOverride("outline_size", 3);
            _hintTagLabel.AddThemeColorOverride("font_outline_color", new Color(0.03f, 0.04f, 0.08f, 0.96f));
            AddChild(_hintTagLabel);
        }

        var tagColor = FieldKind switch
        {
            FieldKind.FieldFlameBanner => new Color("fed7aa"),
            FieldKind.FieldArcanePrism => IsSynergyActive(FieldKind, Tier) ? new Color("fde047") : new Color("f0abfc"),
            FieldKind.FieldResonanceAura => Tier >= 3u ? new Color("67e8f9") : new Color("fef08a"),
            FieldKind.FieldConversionShield => IsConversionShieldThunderReady(ChargeRatio, Tier) ? new Color("fde047") : new Color("bae6fd"),
            FieldKind.FieldShadowClone => new Color("fda4af"),
            _ => Colors.White,
        };
        _hintTagLabel.Text = text;
        _hintTagLabel.AddThemeColorOverride("font_color", tagColor);
        var radiusOffset = MathF.Max(22f, RadiusTiles * _tileSizePixels * 0.55f);
        _hintTagLabel.Position = new Vector2(-48f, -MathF.Min(64f, radiusOffset + 18f));
        _hintTagLabel.Visible = Alive && _hintTagTimer > 0f;
    }

    private void DrawShootThroughChevrons(Vector2 localOrigin, float travelSpanPx, Color color)
    {
        const int count = 2;
        for (var i = 0; i < count; i++)
        {
            var phase = (_animTime * 1.15f + i * 0.5f) % 1f;
            var alpha = MathF.Sin(phase * MathF.PI) * 0.85f;
            var cx = localOrigin.X + phase * travelSpanPx;
            var cy = localOrigin.Y;
            var col = color with { A = alpha };
            DrawLine(new Vector2(cx - 5f, cy - 5f), new Vector2(cx + 1f, cy), col, 2.2f);
            DrawLine(new Vector2(cx - 5f, cy + 5f), new Vector2(cx + 1f, cy), col, 2.2f);
        }
    }

    public void ApplyWorldState(Vector2 godotPosition, float facingRadians, bool moving, bool alive)
    {
        if (godotPosition.IsFinite())
            GlobalPosition = godotPosition;
        if (float.IsFinite(facingRadians))
            _facingRadians = facingRadians;
        Alive = alive;
        Visible = alive;
        if (alive)
            QueueRedraw();
    }

    public override void _Process(double delta)
    {
        if (!Alive)
            return;
        var dt = (float)Math.Clamp(delta, 0.0, 0.1);
        _animTime += dt;
        if (_hintTagTimer > 0f)
        {
            _hintTagTimer = Math.Max(0f, _hintTagTimer - dt);
            if (_hintTagLabel != null && IsInstanceValid(_hintTagLabel))
            {
                var alpha = _hintTagTimer < HintFadeWindowSec
                    ? Math.Clamp(_hintTagTimer / HintFadeWindowSec, 0f, 1f)
                    : 1f;
                _hintTagLabel.Modulate = new Color(1f, 1f, 1f, alpha);
                _hintTagLabel.Visible = _hintTagTimer > 0f;
            }
        }
        QueueRedraw();
    }

    public override void _Draw()
    {
        if (!Alive)
            return;

        var radiusPx = MathF.Max(18f, RadiusTiles * _tileSizePixels);
        switch (FieldKind)
        {
            case FieldKind.FieldFlameBanner:
                DrawFlameBanner(radiusPx);
                break;
            case FieldKind.FieldArcanePrism:
                DrawArcanePrism(radiusPx);
                break;
            case FieldKind.FieldResonanceAura:
                DrawResonanceAura(radiusPx);
                break;
            case FieldKind.FieldConversionShield:
                DrawConversionShield(radiusPx);
                break;
            case FieldKind.FieldShadowClone:
                DrawShadowClone(radiusPx);
                break;
            case FieldKind.FieldHazardPool:
                DrawHazardPool(radiusPx);
                break;
            case FieldKind.FieldStagePortal:
                DrawStagePortal(radiusPx);
                break;
            default:
                DrawArc(Vector2.Zero, radiusPx * 0.65f, 0f, Mathf.Tau, 24, new Color("f8fafc", 0.5f), 2f);
                break;
        }
    }

    private void DrawFlameBanner(float radiusPx)
    {
        var pulse = 1f + 0.06f * MathF.Sin(_animTime * 8f);
        var flameOrange = new Color("fb923c");
        var flameHot = new Color("fef08a");
        var flameRed = new Color("ef4444");

        // 地面增幅范围淡环
        DrawCircle(Vector2.Zero, radiusPx * 0.42f, new Color(flameRed.R, flameRed.G, flameRed.B, 0.10f));
        DrawArc(Vector2.Zero, radiusPx * 0.42f * pulse, 0f, Mathf.Tau, 28,
            new Color(flameOrange.R, flameOrange.G, flameOrange.B, 0.55f), 2.0f);

        // 竖直增幅门（按 Facing 旋转，半宽精确对齐权威半径）
        DrawSetTransform(Vector2.Zero, _facingRadians, Vector2.One);
        var gateHalfW = ComputeFlameBannerHalfWidthPx(radiusPx);
        var gateBand = 10f;

        // 火焰光带
        DrawRect(new Rect2(-gateBand * 0.5f, -gateHalfW, gateBand, gateHalfW * 2f),
            new Color(flameOrange.R, flameOrange.G, flameOrange.B, 0.34f + 0.16f * MathF.Sin(_animTime * 11f)));
        DrawRect(new Rect2(-2.5f, -gateHalfW + 4f, 5f, gateHalfW * 2f - 8f),
            new Color(flameHot.R, flameHot.G, flameHot.B, 0.85f));

        // 像素火焰舌沿光带跳跃
        for (var i = -3; i <= 3; i++)
        {
            var y = i * (gateHalfW * 0.26f);
            var flicker = 4f + 4f * MathF.Abs(MathF.Sin(_animTime * 14f + i * 1.3f));
            DrawRect(new Rect2(-flicker * 0.5f, y - 3f, flicker, 6f), flameOrange);
            DrawRect(new Rect2(-1.5f, y - 1.5f, 3f, 3f), flameHot);
        }

        // 上下旗杆柱头
        DrawRect(new Rect2(-5f, -gateHalfW - 6f, 10f, 10f), new Color("7c2d12"));
        DrawRect(new Rect2(-3f, -gateHalfW - 4f, 6f, 6f), flameHot);
        DrawRect(new Rect2(-5f, gateHalfW - 4f, 10f, 10f), new Color("7c2d12"));
        DrawRect(new Rect2(-3f, gateHalfW - 2f, 6f, 6f), flameHot);

        // 地面流动穿弹方向引导箭头（>> 提示队友往战旗里射）
        DrawShootThroughChevrons(new Vector2(-16f, -gateHalfW * 0.45f), 32f, flameHot);
        DrawShootThroughChevrons(new Vector2(-16f, 0f), 32f, flameHot);
        DrawShootThroughChevrons(new Vector2(-16f, gateHalfW * 0.45f), 32f, flameHot);

        DrawSetTransform(Vector2.Zero, 0f, Vector2.One);

        // 蓄能进度弧
        if (ChargeRatio > 0.01f)
        {
            DrawArc(Vector2.Zero, 18f, -MathF.PI * 0.5f, -MathF.PI * 0.5f + Mathf.Tau * ChargeRatio, 24,
                flameHot, 3.0f);
        }
    }

    private void DrawArcanePrism(float radiusPx)
    {
        var purple = new Color("a855f7");
        var pink = new Color("e879f9");
        var whiteCore = new Color("faf5ff");
        var flameOrange = new Color("fb923c");
        var flameGold = new Color("fef08a");
        var flameInfused = IsSynergyActive(FieldKind.FieldArcanePrism, Tier);
        var bob = MathF.Sin(_animTime * 4.5f) * 3.5f;
        var pulse = 1f + 0.08f * MathF.Sin(_animTime * (flameInfused ? 10f : 7f));

        // 折射作用真实捕获圈（严格 1.0 × radiusPx 对齐服务端子弹分裂判定范围，含巨化力场 1.35×）
        DrawCircle(Vector2.Zero, radiusPx * 0.42f, new Color(purple.R, purple.G, purple.B, 0.14f + ChargeRatio * 0.16f));
        const int catchSegs = 10;
        var catchColor = flameInfused ? flameOrange : pink;
        for (var i = 0; i < catchSegs; i++)
        {
            var a0 = _animTime * 0.85f + i * (Mathf.Tau / catchSegs);
            var a1 = a0 + (Mathf.Tau / catchSegs) * 0.56f;
            DrawArc(Vector2.Zero, radiusPx, a0, a1, 5,
                new Color(catchColor.R, catchColor.G, catchColor.B, 0.62f + ChargeRatio * 0.25f), 2.0f);
        }
        for (var i = 0; i < 4; i++)
        {
            var dir = Vector2.FromAngle(i * (MathF.PI * 0.5f));
            DrawLine(dir * radiusPx, dir * (radiusPx - 5f), new Color(catchColor.R, catchColor.G, catchColor.B, 0.82f), 2.0f);
        }

        // Tier >= 2：烈焰×棱镜火奥充能态双色共鸣外环
        if (flameInfused)
        {
            var outerR = radiusPx * 0.48f * pulse;
            DrawCircle(Vector2.Zero, outerR, new Color(flameOrange.R, flameOrange.G, flameOrange.B, 0.14f));
            const int segs = 8;
            for (var i = 0; i < segs; i++)
            {
                var a0 = _animTime * 2.4f + i * (Mathf.Tau / segs);
                var a1 = a0 + (Mathf.Tau / segs) * 0.55f;
                var segCol = i % 2 == 0 ? flameOrange : pink;
                DrawArc(Vector2.Zero, outerR, a0, a1, 6, new Color(segCol.R, segCol.G, segCol.B, 0.92f), 2.8f);
            }
        }

        if (ChargeRatio > 0.01f)
        {
            DrawArc(Vector2.Zero, 24f, -MathF.PI * 0.5f, -MathF.PI * 0.5f + Mathf.Tau * ChargeRatio, 28,
                flameInfused ? flameGold : new Color("f0abfc", 0.95f), 3.0f);
        }

        // 旋转紫色棱镜水晶（火奥充能态核心炽金脉动）
        var center = new Vector2(0f, -6f + bob);
        var rot = _animTime * (flameInfused ? 3.2f : 2.2f);
        const int sides = 4;
        var outerPts = new Vector2[sides];
        var innerPts = new Vector2[sides];
        for (var i = 0; i < sides; i++)
        {
            var a = rot + i * (Mathf.Tau / sides);
            outerPts[i] = center + new Vector2(MathF.Cos(a) * 14f, MathF.Sin(a) * 18f);
            innerPts[i] = center + new Vector2(MathF.Cos(a) * 7f, MathF.Sin(a) * 9f);
        }

        DrawColoredPolygon(outerPts, flameInfused
            ? new Color("d946ef", 0.90f)
            : new Color(purple.R, purple.G, purple.B, 0.88f));
        DrawColoredPolygon(innerPts, flameInfused ? flameGold : whiteCore);
        for (var i = 0; i < sides; i++)
            DrawLine(outerPts[i], outerPts[(i + 1) % sides], flameInfused ? flameOrange : pink, flameInfused ? 2.4f : 2.0f);

        // 环绕奥术/火焰微粒
        var moteCount = flameInfused ? 6 : 3;
        for (var i = 0; i < moteCount; i++)
        {
            var a = -_animTime * (flameInfused ? 4.2f : 3.2f) + i * (Mathf.Tau / moteCount);
            var p = center + new Vector2(MathF.Cos(a) * (flameInfused ? 24f : 20f), MathF.Sin(a) * (flameInfused ? 15f : 12f));
            var moteColor = flameInfused ? (i % 2 == 0 ? flameOrange : flameGold) : whiteCore;
            DrawRect(new Rect2(p - new Vector2(2f, 2f), new Vector2(4f, 4f)), moteColor);
        }
    }

    private void DrawResonanceAura(float radiusPx)
    {
        var gold = new Color("facc15");
        var warm = new Color("fef08a");
        var emerald = new Color("4ade80");
        var cleanseCyan = new Color("67e8f9");
        var pulse = 1f + 0.03f * MathF.Sin(_animTime * 5f);

        // 基础底盘光圈（Tier 1）
        var baseFillAlpha = Tier >= 3 ? 0.19f : (Tier == 2 ? 0.15f : 0.10f);
        DrawCircle(Vector2.Zero, radiusPx * pulse, new Color(gold.R, gold.G, gold.B, baseFillAlpha));
        DrawArc(Vector2.Zero, radiusPx * pulse, 0f, Mathf.Tau, 36, new Color(gold.R, gold.G, gold.B, 0.78f), 2.5f);

        // Tier >= 2：内层增伤/回蓝共鸣环与旋转十字符文
        if (Tier >= 2)
        {
            var innerR = radiusPx * 0.68f;
            DrawArc(Vector2.Zero, innerR, _animTime * 1.4f, _animTime * 1.4f + Mathf.Tau, 32,
                new Color(warm.R, warm.G, warm.B, 0.85f), 2.2f);
            for (var i = 0; i < 4; i++)
            {
                var a = _animTime * 1.1f + i * (Mathf.Pi * 0.5f);
                var pt = new Vector2(MathF.Cos(a), MathF.Sin(a)) * innerR;
                DrawCircle(pt, 3.8f, emerald);
                DrawCircle(pt, 1.8f, Colors.White);
            }
        }

        // Tier >= 3：三人净化外环（周期消弹）
        if (Tier >= 3)
        {
            var outerR = radiusPx * 1.10f + 2.5f * MathF.Sin(_animTime * 8f);
            const int segs = 12;
            for (var i = 0; i < segs; i++)
            {
                var a0 = -_animTime * 1.8f + i * (Mathf.Tau / segs);
                var a1 = a0 + (Mathf.Tau / segs) * 0.58f;
                DrawArc(Vector2.Zero, outerR, a0, a1, 6, new Color(cleanseCyan.R, cleanseCyan.G, cleanseCyan.B, 0.92f), 3.0f);
            }
        }

        // 中心圣光十字像素标
        DrawRect(new Rect2(-3f, -10f, 6f, 20f), new Color(warm.R, warm.G, warm.B, 0.88f));
        DrawRect(new Rect2(-10f, -3f, 20f, 6f), new Color(warm.R, warm.G, warm.B, 0.88f));
    }

    private void DrawConversionShield(float radiusPx)
    {
        var shieldBlue = new Color("38bdf8");
        var brightCyan = new Color("bae6fd");
        var thunderGold = new Color("fde047");
        var sanctuaryGold = new Color("facc15");
        var sanctuarySynergy = IsSynergyActive(FieldKind.FieldConversionShield, Tier);
        var thunderReady = IsConversionShieldThunderReady(ChargeRatio, Tier);
        var halfSpan = ConversionShieldHalfSpanRad;
        var arcRadius = ComputeConversionShieldArcRadiusPx(radiusPx);
        var pulse = 1f + 0.05f * MathF.Sin(_animTime * 8f);

        // Tier >= 2：圣域堡垒协同态双色金蓝共鸣光晕与外弧
        if (sanctuarySynergy)
        {
            DrawArc(Vector2.Zero, arcRadius + 9f * pulse, _facingRadians - halfSpan - 0.06f, _facingRadians + halfSpan + 0.06f, 24,
                new Color(sanctuaryGold.R, sanctuaryGold.G, sanctuaryGold.B, 0.55f + 0.25f * MathF.Sin(_animTime * 7f)), 4.0f);
            DrawArc(Vector2.Zero, arcRadius + 3f, _facingRadians - halfSpan, _facingRadians + halfSpan, 24,
                new Color(sanctuaryGold.R, sanctuaryGold.G, sanctuaryGold.B, 0.30f), 11.0f);
        }

        // 蓄能光晕（对齐服务端 >= 50% 即进入雷电强化态）
        if (ChargeRatio > 0.05f || thunderReady)
        {
            var glowColor = thunderReady ? thunderGold : shieldBlue;
            DrawArc(Vector2.Zero, arcRadius + 4f, _facingRadians - halfSpan, _facingRadians + halfSpan, 20,
                new Color(glowColor.R, glowColor.G, glowColor.B, 0.28f + ChargeRatio * 0.45f), 8.0f + ChargeRatio * 4.0f);
        }

        // 主弧形光壁
        DrawArc(Vector2.Zero, arcRadius, _facingRadians - halfSpan, _facingRadians + halfSpan, 20,
            new Color(shieldBlue.R, shieldBlue.G, shieldBlue.B, 0.90f), thunderReady ? 6.0f : 5.0f);
        DrawArc(Vector2.Zero, arcRadius, _facingRadians - halfSpan + 0.08f, _facingRadians + halfSpan - 0.08f, 20,
            thunderReady ? thunderGold : brightCyan, thunderReady ? 2.8f : 2.2f);

        // 两端锚点菱晶
        foreach (var sign in new[] { -1f, 1f })
        {
            var a = _facingRadians + halfSpan * sign;
            var p = new Vector2(MathF.Cos(a), MathF.Sin(a)) * arcRadius;
            DrawRect(new Rect2(p - new Vector2(4f, 4f), new Vector2(8f, 8f)), thunderReady ? sanctuaryGold : shieldBlue);
            DrawRect(new Rect2(p - new Vector2(2f, 2f), new Vector2(4f, 4f)), thunderReady ? Colors.White : brightCyan);
        }

        // >= 50% 充能/圣域激活态：弧面跳动雷电火花提示穿盾附雷已就绪
        if (thunderReady && !sanctuarySynergy)
        {
            for (var i = -1; i <= 1; i++)
            {
                var a = _facingRadians + i * (halfSpan * 0.48f) + MathF.Sin(_animTime * 9f + i * 2.1f) * 0.08f;
                var p = new Vector2(MathF.Cos(a), MathF.Sin(a)) * arcRadius;
                DrawRect(new Rect2(p - new Vector2(2f, 2f), new Vector2(4f, 4f)), thunderGold);
            }
        }

        // 流动穿弹引导箭头
        DrawSetTransform(Vector2.Zero, _facingRadians, Vector2.One);
        var chevronColor = thunderReady ? thunderGold : brightCyan;
        DrawShootThroughChevrons(new Vector2(arcRadius - 14f, -radiusPx * 0.38f), 26f, chevronColor);
        DrawShootThroughChevrons(new Vector2(arcRadius - 12f, 0f), 26f, chevronColor);
        DrawShootThroughChevrons(new Vector2(arcRadius - 14f, radiusPx * 0.38f), 26f, chevronColor);
        DrawSetTransform(Vector2.Zero, 0f, Vector2.One);

        // 圣域堡垒态：沿光盾内侧脉动金色圣徽节点
        if (sanctuarySynergy)
        {
            for (var i = -1; i <= 1; i++)
            {
                var a = _facingRadians + i * (halfSpan * 0.48f);
                var p = new Vector2(MathF.Cos(a), MathF.Sin(a)) * (arcRadius - 6f);
                DrawCircle(p, 2.8f * pulse, thunderGold);
                DrawCircle(p, 1.4f, Colors.White);
            }
        }

        // 地面蓄能进度弧
        if (ChargeRatio > 0.01f)
        {
            DrawArc(Vector2.Zero, arcRadius - 10f, _facingRadians - halfSpan * ChargeRatio,
                _facingRadians + halfSpan * ChargeRatio, 18, thunderGold, 2.4f);
        }
    }

    private void DrawShadowClone(float radiusPx)
    {
        var darkRed = new Color("b91c1c");
        var crimson = new Color("f43f5e");
        var pulse = 1f + 0.07f * MathF.Sin(_animTime * 9f);

        // 2.2u 斩击范围预警外圈
        DrawCircle(Vector2.Zero, radiusPx, new Color(darkRed.R, darkRed.G, darkRed.B, 0.08f));
        DrawArc(Vector2.Zero, radiusPx, 0f, Mathf.Tau, 32,
            new Color(crimson.R, crimson.G, crimson.B, 0.42f * pulse), 1.6f);

        // 1.6u 队友增速光环圈
        var boostRadiusPx = ComputeShadowCloneBoostRadiusPx(_tileSizePixels);
        DrawCircle(Vector2.Zero, boostRadiusPx, new Color(darkRed.R, darkRed.G, darkRed.B, 0.14f));
        DrawArc(Vector2.Zero, boostRadiusPx * pulse, 0f, Mathf.Tau, 28,
            new Color(crimson.R, crimson.G, crimson.B, 0.65f), 2.0f);
        DrawArc(Vector2.Zero, boostRadiusPx * 0.62f, -_animTime * 3.0f, -_animTime * 3.0f + MathF.PI * 1.4f, 18,
            new Color("fda4af", 0.55f), 1.8f);

        // 暗红半透明忍者残影剪影（像素块轮廓）
        var flicker = 0.62f + 0.22f * MathF.Sin(_animTime * 15f);
        var bodyCol = new Color(0.18f, 0.04f, 0.08f, flicker);
        var rimCol = new Color(crimson.R, crimson.G, crimson.B, flicker * 0.9f);
        var bob = MathF.Sin(_animTime * 7f) * 2f;

        // 身体与斗笠/头罩轮廓
        DrawRect(new Rect2(-9f, -14f + bob, 18f, 20f), bodyCol);
        DrawRect(new Rect2(-7f, -24f + bob, 14f, 11f), bodyCol);
        DrawRect(new Rect2(-10f, -15f + bob, 20f, 2f), rimCol);
        // 猩红双目
        DrawRect(new Rect2(-4f, -20f + bob, 3f, 2f), new Color("ff4d6d", 0.95f));
        DrawRect(new Rect2(1f, -20f + bob, 3f, 2f), new Color("ff4d6d", 0.95f));
        // 飘带
        var ribbonShift = MathF.Sin(_animTime * 12f) * 4f;
        DrawLine(new Vector2(-6f, -13f + bob), new Vector2(-18f, -10f + ribbonShift + bob), rimCol, 2.5f);
        DrawLine(new Vector2(6f, -13f + bob), new Vector2(18f, -10f - ribbonShift + bob), rimCol, 2.5f);
    }

    private void DrawHazardPool(float radiusPx)
    {
        var pulse = 1f + 0.04f * MathF.Sin(_animTime * 7.5f);
        var darkMagma = new Color("7f1d1d");
        var lavaRed = new Color("ef4444");
        var moltenOrange = new Color("f97316");
        var hotYellow = new Color("fde047");
        var venomGlow = new Color("fb923c");

        // 1. 深红熔岩底池 + 炽橙内热核心
        DrawCircle(Vector2.Zero, radiusPx * 0.96f, new Color(darkMagma.R, darkMagma.G, darkMagma.B, 0.42f));
        DrawCircle(Vector2.Zero, radiusPx * 0.74f * pulse, new Color(lavaRed.R, lavaRed.G, lavaRed.B, 0.28f));
        DrawCircle(Vector2.Zero, radiusPx * 0.46f * pulse, new Color(moltenOrange.R, moltenOrange.G, moltenOrange.B, 0.26f));

        // 2. 醒目高对比敌方危险红边与旋转警示断弧（一眼区分友方技能池）
        DrawArc(Vector2.Zero, radiusPx, 0f, Mathf.Tau, 36, new Color(lavaRed.R, lavaRed.G, lavaRed.B, 0.96f), 3.4f);
        DrawArc(Vector2.Zero, radiusPx - 3.5f, 0f, Mathf.Tau, 32, new Color(moltenOrange.R, moltenOrange.G, moltenOrange.B, 0.85f), 1.6f);

        const int hazardSegs = 10;
        for (var i = 0; i < hazardSegs; i++)
        {
            var a0 = _animTime * 1.15f + i * (Mathf.Tau / hazardSegs);
            var a1 = a0 + (Mathf.Tau / hazardSegs) * 0.45f;
            var segColor = (i & 1) == 0 ? lavaRed : hotYellow;
            DrawArc(Vector2.Zero, radiusPx + 4.0f, a0, a1, 5, new Color(segColor.R, segColor.G, segColor.B, 0.90f), 2.2f);
        }

        // 3. 池内熔岩裂纹脉动纹路
        for (var i = 0; i < 4; i++)
        {
            var ang = i * (MathF.PI * 0.5f) + 0.35f;
            var dir = Vector2.FromAngle(ang);
            var perp = new Vector2(-dir.Y, dir.X);
            var p0 = dir * (radiusPx * 0.14f);
            var p1 = dir * (radiusPx * 0.48f) + perp * (MathF.Sin(_animTime * 5f + i) * 4.5f);
            var p2 = dir * (radiusPx * 0.78f);
            DrawLine(p0, p1, new Color(moltenOrange.R, moltenOrange.G, moltenOrange.B, 0.72f), 2.2f);
            DrawLine(p1, p2, new Color(hotYellow.R, hotYellow.G, hotYellow.B, 0.55f), 1.4f);
        }

        // 4. 沸腾冒泡动画（6 个错峰膨胀并破裂的高亮熔岩气泡）
        for (var i = 0; i < 6; i++)
        {
            var phase = (_animTime * 0.85f + i * 0.173f) % 1f;
            var angle = i * 1.07f + MathF.Sin(i * 2.1f) * 0.3f;
            var dist = radiusPx * (0.20f + ((i * 37) % 55) * 0.01f);
            var center = Vector2.FromAngle(angle) * dist;
            if (phase < 0.78f)
            {
                var grow = phase / 0.78f;
                var br = 2.4f + grow * 4.6f;
                DrawCircle(center, br, new Color(venomGlow.R, venomGlow.G, venomGlow.B, 0.48f + 0.25f * grow));
                DrawArc(center, br, 0f, Mathf.Tau, 12, new Color(hotYellow.R, hotYellow.G, hotYellow.B, 0.90f), 1.3f);
                DrawCircle(center + new Vector2(-br * 0.3f, -br * 0.3f), MathF.Max(1f, br * 0.28f), Colors.White with { A = 0.85f });
            }
            else
            {
                var pop = (phase - 0.78f) / 0.22f;
                var popR = 7.0f + pop * 4.5f;
                DrawArc(center, popR, 0f, Mathf.Tau, 12, new Color(hotYellow.R, hotYellow.G, hotYellow.B, (1f - pop) * 0.92f), 1.5f);
            }
        }
    }

    private void DrawStagePortal(float radiusPx)
    {
        var portalR = MathF.Max(34f, radiusPx);
        var pulse = 1f + 0.06f * MathF.Sin(_animTime * 5.2f);
        var deepViolet = new Color("4c1d95");
        var royalPurple = new Color("9333ea");
        var brightViolet = new Color("c084fc");
        var gold = new Color("facc15");
        var paleGold = new Color("fef08a");
        var starWhite = new Color("faf5ff");

        // 1. 次元裂隙深紫底盘与内外层晕光
        DrawCircle(Vector2.Zero, portalR * 1.12f * pulse, new Color(deepViolet.R, deepViolet.G, deepViolet.B, 0.26f));
        DrawCircle(Vector2.Zero, portalR * 0.84f, new Color(royalPurple.R, royalPurple.G, royalPurple.B, 0.34f));
        DrawCircle(Vector2.Zero, portalR * 0.50f * pulse, new Color(brightViolet.R, brightViolet.G, brightViolet.B, 0.36f));

        // 2. 外环顺时针星紫断弧 + 中环逆时针耀金断弧（紫金双漩涡）
        DrawArc(Vector2.Zero, portalR * 1.02f, 0f, Mathf.Tau, 40, new Color(brightViolet.R, brightViolet.G, brightViolet.B, 0.65f), 2.4f);
        const int outerArcs = 8;
        for (var i = 0; i < outerArcs; i++)
        {
            var a0 = _animTime * 1.65f + i * (Mathf.Tau / outerArcs);
            var a1 = a0 + (Mathf.Tau / outerArcs) * 0.56f;
            var col = (i & 1) == 0 ? brightViolet : gold;
            DrawArc(Vector2.Zero, portalR * 1.06f * pulse, a0, a1, 6, new Color(col.R, col.G, col.B, 0.94f), 3.2f);
        }

        const int innerArcs = 6;
        for (var i = 0; i < innerArcs; i++)
        {
            var a0 = -_animTime * 2.4f + i * (Mathf.Tau / innerArcs);
            var a1 = a0 + (Mathf.Tau / innerArcs) * 0.52f;
            DrawArc(Vector2.Zero, portalR * 0.72f, a0, a1, 6, new Color(gold.R, gold.G, gold.B, 0.92f), 2.6f);
        }

        // 3. 4 条旋转紫金漩涡旋臂（收束至中心）
        const int arms = 4;
        const int segs = 7;
        for (var arm = 0; arm < arms; arm++)
        {
            var baseAng = _animTime * 2.1f + arm * (Mathf.Tau / arms);
            var prev = Vector2.Zero;
            for (var s = 1; s <= segs; s++)
            {
                var frac = (float)s / segs;
                var r = portalR * 0.90f * frac;
                var ang = baseAng + frac * 1.85f;
                var cur = new Vector2(MathF.Cos(ang), MathF.Sin(ang)) * r;
                if (s > 1)
                {
                    var armCol = (arm & 1) == 0
                        ? brightViolet.Lerp(paleGold, 1f - frac)
                        : gold.Lerp(starWhite, 1f - frac);
                    DrawLine(prev, cur, new Color(armCol.R, armCol.G, armCol.B, 0.78f * (1.1f - frac * 0.5f)), 2.2f);
                }
                prev = cur;
            }
        }

        // 4. 中心提示光柱（垂直向上的半透明紫金引导光束）
        var pillarHeight = portalR * 2.15f + 6f * MathF.Sin(_animTime * 6.5f);
        var outerPillarW = portalR * 0.44f;
        var innerPillarW = portalR * 0.18f;
        DrawRect(
            new Rect2(-outerPillarW * 0.5f, -pillarHeight, outerPillarW, pillarHeight),
            new Color(brightViolet.R, brightViolet.G, brightViolet.B, 0.22f + 0.08f * MathF.Sin(_animTime * 7f)));
        DrawRect(
            new Rect2(-innerPillarW * 0.5f, -pillarHeight * 0.92f, innerPillarW, pillarHeight * 0.92f),
            new Color(paleGold.R, paleGold.G, paleGold.B, 0.52f + 0.14f * MathF.Sin(_animTime * 9f)));
        DrawRect(
            new Rect2(-2.5f, -pillarHeight * 0.85f, 5f, pillarHeight * 0.85f),
            new Color(starWhite.R, starWhite.G, starWhite.B, 0.78f));

        // 5. 中心菱形星芒核心
        var coreR = 11f * pulse;
        var diamond = new[]
        {
            new Vector2(0f, -coreR * 1.25f),
            new Vector2(coreR * 0.95f, 0f),
            new Vector2(0f, coreR * 1.25f),
            new Vector2(-coreR * 0.95f, 0f),
        };
        DrawColoredPolygon(diamond, new Color(gold.R, gold.G, gold.B, 0.92f));
        DrawCircle(Vector2.Zero, 5.2f, starWhite);

        // 6. 环绕与上升的星尘粒子（10 颗错峰闪烁）
        const int stardustCount = 10;
        for (var i = 0; i < stardustCount; i++)
        {
            var phase = (_animTime * 0.75f + i * 0.137f) % 1f;
            var angle = _animTime * (i % 2 == 0 ? 1.9f : -1.5f) + i * (Mathf.Tau / stardustCount);
            var orbitR = portalR * (0.35f + 0.72f * (1f - phase * 0.55f));
            var liftY = -phase * portalR * 1.45f;
            var pt = new Vector2(MathF.Cos(angle) * orbitR, MathF.Sin(angle) * orbitR * 0.62f + liftY);
            var alpha = MathF.Sin(phase * MathF.PI);
            var size = (i % 3 == 0) ? 4.2f : 3.0f;
            var col = (i % 2 == 0) ? paleGold : starWhite;
            DrawRect(new Rect2(pt - new Vector2(size * 0.5f, size * 0.5f), new Vector2(size, size)),
                new Color(col.R, col.G, col.B, alpha * 0.95f));
        }
    }
}
