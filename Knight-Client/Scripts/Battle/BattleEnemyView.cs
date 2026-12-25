#nullable enable
using System;
using Godot;
using SepCore.Definition;
using SepCore.Runtime.ObjectPool;

namespace SepCore.Battle;

/// <summary>敌怪元素异常、眩晕与信号枪暴击标记的纯视觉解析结果（纯 C#，可直接单元测试，严格零伤害数字）。</summary>
public readonly record struct ElementStatusVisualState(
    bool Burn,
    bool Freeze,
    bool Shock,
    bool Poison,
    bool Stun,
    bool FlareMarked,
    string PrimaryTintHex)
{
    public bool HasAnyStatus => Burn || Freeze || Shock || Poison || Stun;
    public int ActiveStatusCount => (Burn ? 1 : 0) + (Freeze ? 1 : 0) + (Shock ? 1 : 0) + (Poison ? 1 : 0) + (Stun ? 1 : 0);
}

/// <summary>敌怪元素异常与信号枪标记视觉解析器（纯 C#，可脱离 Godot 单元测试）。</summary>
public static class ElementStatusVisualResolver
{
    public static ElementStatusVisualState Resolve(uint elementStatusMask, uint markMask)
    {
        var burn = (elementStatusMask & (uint)ElementStatusFlag.ElementStatusBurn) != 0u;
        var freeze = (elementStatusMask & (uint)ElementStatusFlag.ElementStatusFreeze) != 0u;
        var shock = (elementStatusMask & (uint)ElementStatusFlag.ElementStatusShock) != 0u;
        var poison = (elementStatusMask & (uint)ElementStatusFlag.ElementStatusPoison) != 0u;
        var stun = (elementStatusMask & (uint)ElementStatusFlag.ElementStatusStun) != 0u;
        var flare = (markMask & GameCatalog.MarkFlagFlareCrit) != 0u;

        var tintHex = freeze
            ? "93c5fd"
            : poison
                ? "86efac"
                : burn
                    ? "fdba74"
                    : shock
                        ? "a5f3fc"
                        : stun
                            ? "fde68a"
                            : "ffffff";

        return new ElementStatusVisualState(burn, freeze, shock, poison, stun, flare, tintHex);
    }
}

/// <summary>敌怪/Boss 协作机制状态（BossMechFlag）纯视觉解析结果（纯 C#，可直接单元测试）。</summary>
public readonly record struct BossMechVisualState(
    bool FrontShield,
    bool BackWeakpoint,
    bool TotemLinked,
    bool Vulnerable,
    bool Enraged)
{
    public bool HasAnyMech => FrontShield || BackWeakpoint || TotemLinked || Vulnerable || Enraged;
    public int ActiveMechCount => (FrontShield ? 1 : 0)
        + (BackWeakpoint ? 1 : 0)
        + (TotemLinked ? 1 : 0)
        + (Vulnerable ? 1 : 0)
        + (Enraged ? 1 : 0);
}

/// <summary>敌怪/Boss 协作机制纯视觉解析器（纯 C#，可脱离 Godot 单元测试）。</summary>
public static class BossMechVisualResolver
{
    public static BossMechVisualState Resolve(uint bossMechFlags)
    {
        return new BossMechVisualState(
            FrontShield: (bossMechFlags & (uint)BossMechFlag.BossMechFrontShield) != 0u,
            BackWeakpoint: (bossMechFlags & (uint)BossMechFlag.BossMechBackWeakpoint) != 0u,
            TotemLinked: (bossMechFlags & (uint)BossMechFlag.BossMechTotemLinked) != 0u,
            Vulnerable: (bossMechFlags & (uint)BossMechFlag.BossMechVulnerable) != 0u,
            Enraged: (bossMechFlags & (uint)BossMechFlag.BossMechEnraged) != 0u);
    }
}

/// <summary>
/// 小怪与 Boss 实体视图（实现 <see cref="IBattleEntityView"/>）。
/// - 存活时加入 "attackable" 组供触屏自动瞄准（<see cref="SepCore.Gameplay.Player.PlayerAim"/>）；
/// - 按 <see cref="GameCatalog"/> 区分 7 种普通怪、精英词条（StatusFlagElite=16）光环与 2 种 Boss（101 地牢领主 / 102 虚空大法师）。
/// </summary>
public partial class BattleEnemyView : Node2D, IBattleEntityView, IPoolable
{
    public const uint StatusBossPhase2 = GameCatalog.StatusFlagBossPhase2;
    public const uint StatusElite = GameCatalog.StatusFlagElite;
    public const uint StatusInvulnerable = GameCatalog.StatusFlagInvulnerable;

    [Export] public float RadiusPixels { get; set; } = 14f;
    [Export] public Color FallbackColor { get; set; } = new("e05a47");
    [Export] public Color TintColor { get; set; } = Colors.White;
    [Export] public Color Phase2AuraColor { get; set; } = new("ff3b5c");

    public Node2D Node => this;
    public bool IsBoss { get; private set; }
    public uint ConfigId { get; private set; }
    public int CurrentHp { get; private set; }
    public int MaxHp { get; private set; } = 1;
    public bool IsPhase2 { get; private set; }
    public bool IsElite { get; private set; }
    public bool IsInvulnerable { get; private set; }
    public uint MarkMask { get; private set; }
    public uint MarkStacks { get; private set; }
    public uint ElementStatusMask { get; private set; }
    public uint LinkedTargetId { get; private set; }
    public uint BossMechFlags { get; private set; }
    public bool Alive { get; private set; } = true;

    private const string HitFlashShaderPath = "res://Shaders/HitFlash.gdshader";
    private const float HitFlashDuration = 0.12f;
    private const float HitFlashFadeWindow = 0.07f;

    private Sprite2D? _sprite;
    private ShaderMaterial? _flashMaterial;
    private bool _spriteInitialized;
    private Label? _markStackLabel;
    private float _hitFlashTimer;
    private float _phasePulseTime;
    private float _facingRadians;
    private bool _moving;
    private Vector2 _squashScale = Vector2.One;

    public override void _Ready()
    {
        EnsureSprite();
    }

    private void EnsureSprite()
    {
        if (_spriteInitialized && _sprite != null && IsInstanceValid(_sprite))
            return;

        _sprite = GetNodeOrNull<Sprite2D>("%Sprite");
        if (_sprite == null)
            return;

        if (_sprite.Material is ShaderMaterial sharedMaterial)
        {
            _flashMaterial = (ShaderMaterial)sharedMaterial.Duplicate();
            _sprite.Material = _flashMaterial;
        }
        else if (ResourceLoader.Exists(HitFlashShaderPath))
        {
            var shader = GD.Load<Shader>(HitFlashShaderPath);
            if (shader != null)
            {
                _flashMaterial = new ShaderMaterial { Shader = shader };
                _sprite.Material = _flashMaterial;
            }
        }

        _flashMaterial?.SetShaderParameter("flash_amount", 0f);
        _sprite.Scale = new Vector2(BattlePixelScale.Sprite, BattlePixelScale.Sprite);
        _sprite.Modulate = TintColor;
        _sprite.Visible = _sprite.Texture != null;
        _spriteInitialized = true;
    }

    public void Configure(bool isBoss, uint configId, int hp, int maxHp)
    {
        IsBoss = isBoss;
        ConfigId = configId;
        var spec = GameCatalog.GetEnemy(configId, isBoss);
        MaxHp = Math.Max(1, maxHp > 0 ? maxHp : Math.Max(1, hp > 0 ? hp : spec.MaxHp));
        CurrentHp = Math.Clamp(hp, 0, MaxHp);
        Alive = CurrentHp > 0;

        EnsureSprite();
        if (_sprite != null && IsInstanceValid(_sprite))
        {
            _sprite.Frame = 0;
            _sprite.FlipH = false;
            _sprite.Scale = new Vector2(BattlePixelScale.Sprite, BattlePixelScale.Sprite);
            _sprite.Modulate = TintColor;
            _sprite.Visible = _sprite.Texture != null;
        }

        SyncAttackableGroup();
        QueueRedraw();
    }

    public void UpdateCombatState(int hp, int maxHp, uint statusFlags)
    {
        if (maxHp > 0)
            MaxHp = maxHp;
        CurrentHp = Math.Clamp(hp, 0, MaxHp);
        IsPhase2 = IsBoss && (statusFlags & StatusBossPhase2) != 0;
        IsElite = !IsBoss && (statusFlags & StatusElite) != 0;
        IsInvulnerable = (statusFlags & StatusInvulnerable) != 0;
        if (CurrentHp <= 0)
            Alive = false;

        SyncAttackableGroup();
        QueueRedraw();
    }

    public void UpdateMarks(uint markMask, uint markStacks)
    {
        if (MarkMask == markMask && MarkStacks == markStacks)
            return;

        MarkMask = markMask;
        MarkStacks = markStacks;
        UpdateMarkStackLabel();
        QueueRedraw();
    }

    public void UpdateElementStatus(uint elementStatusMask)
    {
        if (ElementStatusMask == elementStatusMask)
            return;

        ElementStatusMask = elementStatusMask;
        QueueRedraw();
    }

    public void UpdateBossMech(uint linkedTargetId, uint bossMechFlags)
    {
        if (LinkedTargetId == linkedTargetId && BossMechFlags == bossMechFlags)
            return;

        LinkedTargetId = linkedTargetId;
        BossMechFlags = bossMechFlags;
        QueueRedraw();
    }

    private void UpdateMarkStackLabel()
    {
        var hasWeakness = Alive && (MarkMask & GameCatalog.MarkFlagWeaknessBeacon) != 0;
        if (!hasWeakness)
        {
            if (_markStackLabel != null)
                _markStackLabel.Visible = false;
            return;
        }

        if (_markStackLabel == null)
        {
            _markStackLabel = new Label
            {
                Name = "WeaknessMarkLabel",
                HorizontalAlignment = HorizontalAlignment.Center,
                VerticalAlignment = VerticalAlignment.Center,
                MouseFilter = Control.MouseFilterEnum.Ignore,
                Size = new Vector2(56f, 16f),
                Position = new Vector2(-28f, -RadiusPixels - 34f),
                ZIndex = 12,
            };
            _markStackLabel.AddThemeFontSizeOverride("font_size", 11);
            _markStackLabel.AddThemeConstantOverride("outline_size", 3);
            _markStackLabel.AddThemeColorOverride("font_outline_color", new Color(0.05f, 0.06f, 0.1f, 0.95f));
            _markStackLabel.AddThemeColorOverride("font_color", new Color("fde047"));
            AddChild(_markStackLabel);
        }

        var hasDualMark = (MarkMask & GameCatalog.MarkFlagShadowRift) != 0;
        var maxStacks = hasDualMark ? GameCatalog.WeaknessBeaconChainMaxStacks : GameCatalog.WeaknessBeaconMaxStacks;
        _markStackLabel.Position = new Vector2(-28f, -RadiusPixels - 34f);
        _markStackLabel.Text = $"{Math.Min(MarkStacks, maxStacks)}/{maxStacks}";
        _markStackLabel.AddThemeColorOverride("font_color", hasDualMark ? new Color("e879f9") : new Color("fde047"));
        _markStackLabel.Visible = true;
    }

    public void TriggerHitFlash()
    {
        _hitFlashTimer = HitFlashDuration;
        _squashScale = new Vector2(1.28f, 0.74f);
        _flashMaterial?.SetShaderParameter("flash_amount", 1.0f);
        QueueRedraw();
    }

    public void ApplyWorldState(Vector2 godotPosition, float facingRadians, bool moving, bool alive)
    {
        if (godotPosition.IsFinite())
            GlobalPosition = godotPosition;
        if (float.IsFinite(facingRadians))
            _facingRadians = facingRadians;
        _moving = alive && moving;
        Alive = alive;
        UpdateMarkStackLabel();
        SyncAttackableGroup();
    }

    public override void _Process(double delta)
    {
        var dt = (float)Math.Clamp(delta, 0.0, 0.1);
        var needsRedraw = false;

        var squashAlpha = 1f - MathF.Exp(-18f * dt);
        _squashScale = _squashScale.Lerp(Vector2.One, squashAlpha);

        if (_hitFlashTimer > 0f)
        {
            _hitFlashTimer = Math.Max(0f, _hitFlashTimer - dt);
            var flashAmount = Math.Clamp(_hitFlashTimer / HitFlashFadeWindow, 0f, 1f);
            _flashMaterial?.SetShaderParameter("flash_amount", flashAmount);
            needsRedraw = true;
        }

        if ((IsPhase2 || IsElite || MarkMask != 0 || ElementStatusMask != 0) && Alive)
        {
            _phasePulseTime += dt * 4.5f;
            needsRedraw = true;
        }

        if (_sprite != null && IsInstanceValid(_sprite) && _sprite.Visible)
        {
            var facingX = MathF.Cos(_facingRadians);
            if (MathF.Abs(facingX) > 0.1f)
                _sprite.FlipH = facingX < 0f;

            _sprite.Scale = new Vector2(BattlePixelScale.Sprite * _squashScale.X, BattlePixelScale.Sprite * _squashScale.Y);

            var baseModulate = IsPhase2
                ? Phase2AuraColor.Lightened(0.2f)
                : IsElite
                    ? new Color(1.25f, 1.05f, 0.55f, 1f)
                    : TintColor;

            if (ElementStatusMask != 0 && Alive)
            {
                var status = ElementStatusVisualResolver.Resolve(ElementStatusMask, MarkMask);
                var pulse = 0.5f + 0.5f * MathF.Sin(_phasePulseTime * 2.2f);
                if (status.Freeze)
                    baseModulate = baseModulate.Lerp(new Color("7dd3fc"), 0.42f);
                else if (status.Poison)
                    baseModulate = baseModulate.Lerp(new Color("86efac"), 0.40f);
                else if (status.Burn)
                    baseModulate = baseModulate.Lerp(new Color("fb923c"), 0.25f + 0.22f * pulse);
                else if (status.Shock)
                    baseModulate = baseModulate.Lerp(new Color("cffafe"), 0.25f + 0.20f * pulse);
            }

            _sprite.Modulate = baseModulate;

            if (_moving && _sprite.Hframes * _sprite.Vframes > 1)
                _sprite.Frame = (int)(Time.GetTicksMsec() / 160UL) % Math.Max(1, _sprite.Hframes);
        }

        if (needsRedraw)
            QueueRedraw();
    }

    public override void _Draw()
    {
        if (!Alive)
            return;

        // 脚底阴影
        DrawCircle(new Vector2(0, RadiusPixels * 0.55f), RadiusPixels * 0.75f, new Color(0f, 0f, 0f, 0.35f));

        // 精英怪金色脉冲光环
        if (IsElite)
        {
            var pulse = 1.0f + 0.12f * MathF.Sin(_phasePulseTime);
            DrawArc(Vector2.Zero, RadiusPixels * 1.28f * pulse, 0f, Mathf.Tau, 24, new Color("facc15", 0.9f), 2.2f);
        }

        // Boss 二阶段脉冲光环（颜色由预制体导出属性 Phase2AuraColor 驱动）
        if (IsPhase2)
        {
            var pulse = 1.0f + 0.14f * MathF.Sin(_phasePulseTime);
            var ringColor = new Color(Phase2AuraColor.R, Phase2AuraColor.G, Phase2AuraColor.B, 0.88f);
            DrawArc(Vector2.Zero, RadiusPixels * 1.35f * pulse, 0f, Mathf.Tau, 28, ringColor, 2.5f);
        }

        // 无贴图兜底绘制
        if (_sprite == null || !_sprite.Visible)
        {
            var bodyColor = _hitFlashTimer > 0f ? Colors.White : (IsPhase2 ? Phase2AuraColor : FallbackColor);
            DrawCircle(Vector2.Zero, RadiusPixels, bodyColor);
            DrawArc(Vector2.Zero, RadiusPixels, 0f, Mathf.Tau, 20, new Color("1b1b22"), 1.5f);
        }

        DrawElementStatuses();
        DrawSharedMarks();
    }

    private void DrawElementStatuses()
    {
        if (ElementStatusMask == 0)
            return;

        var status = ElementStatusVisualResolver.Resolve(ElementStatusMask, MarkMask);
        var t = _phasePulseTime;
        var pulse = 0.5f + 0.5f * MathF.Sin(t * 2.4f);

        // 1. 冰冻 (Freeze=2)：冰蓝霜晶六角环 + 4 颗霜晶菱形（支持多状态共存）
        if (status.Freeze)
        {
            var r = RadiusPixels * 1.18f;
            var iceOuter = new Color("38bdf8", 0.85f);
            var iceBright = new Color("e0f2fe", 0.92f);
            var hex = new Vector2[7];
            for (var i = 0; i <= 6; i++)
            {
                var ang = i * (Mathf.Tau / 6f) + t * 0.25f;
                hex[i] = new Vector2(MathF.Cos(ang) * r, MathF.Sin(ang) * r * 0.72f + RadiusPixels * 0.28f);
            }
            for (var i = 0; i < 6; i++)
                DrawLine(hex[i], hex[i + 1], iceOuter, 2.0f);

            for (var i = 0; i < 4; i++)
            {
                var ang = i * (MathF.PI * 0.5f) + 0.4f;
                var c = new Vector2(MathF.Cos(ang) * (RadiusPixels * 0.95f), MathF.Sin(ang) * (RadiusPixels * 0.85f));
                DrawDiamond(c, 3.2f + 0.6f * pulse, iceBright, iceOuter);
            }
        }

        // 2. 灼烧 (Burn=1)：暖橙脉动底晕 + 周身跳动橙红像素火苗粒子
        if (status.Burn)
        {
            DrawArc(Vector2.Zero, RadiusPixels * (1.05f + 0.10f * pulse), 0f, Mathf.Tau, 20,
                new Color("f97316", 0.45f + 0.30f * pulse), 2.0f);
            for (var i = 0; i < 5; i++)
            {
                var phase = (t * 0.72f + i * 0.21f) % 1f;
                var ang = i * (Mathf.Tau / 5f) + MathF.Sin(t * 1.4f + i) * 0.35f;
                var baseX = MathF.Cos(ang) * (RadiusPixels * 0.82f);
                var baseY = MathF.Sin(ang) * (RadiusPixels * 0.55f) - phase * (RadiusPixels * 0.95f);
                var flameSize = (1f - phase * 0.55f) * 4.2f;
                var outerCol = new Color("ef4444", (1f - phase) * 0.92f);
                var midCol = new Color("f97316", (1f - phase) * 0.95f);
                var coreCol = new Color("fef08a", (1f - phase) * 0.98f);
                var pos = new Vector2(baseX, baseY);
                DrawDiamond(pos, flameSize, midCol, outerCol);
                DrawRect(new Rect2(pos - new Vector2(1.2f, 1.2f), new Vector2(2.4f, 2.4f)), coreCol);
            }
        }

        // 3. 中毒 (Poison=8)：酸绿上升毒泡 + 酸绿柔和边晕
        if (status.Poison)
        {
            DrawArc(Vector2.Zero, RadiusPixels * 0.96f, 0f, Mathf.Tau, 18,
                new Color("4ade80", 0.38f + 0.20f * pulse), 1.6f);
            for (var i = 0; i < 4; i++)
            {
                var phase = (t * 0.52f + i * 0.27f) % 1f;
                var sway = MathF.Sin(t * 1.8f + i * 1.7f) * 3.5f;
                var x = ((i - 1.5f) * RadiusPixels * 0.46f) + sway;
                var y = RadiusPixels * 0.55f - phase * (RadiusPixels * 1.75f);
                var bubbleR = 2.1f + (i % 2) * 1.0f - phase * 0.6f;
                var alpha = (1f - phase) * 0.90f;
                DrawCircle(new Vector2(x, y), bubbleR, new Color("4ade80", alpha * 0.68f));
                DrawArc(new Vector2(x, y), bubbleR, 0f, Mathf.Tau, 10, new Color("bef264", alpha), 1.1f);
            }
        }

        // 4. 感电 (Shock=4)：青白锯齿电弧闪烁
        if (status.Shock)
        {
            var flickerStep = (int)(t * 3.2f);
            var cyan = new Color("38bdf8", 0.92f);
            var bright = new Color("f0f9ff", 0.98f);
            for (var b = 0; b < 2; b++)
            {
                var a0 = (flickerStep * 1.7f + b * MathF.PI) % Mathf.Tau;
                var a1 = a0 + 1.85f + (b == 0 ? 0.3f : -0.25f);
                var p0 = Vector2.FromAngle(a0) * (RadiusPixels * 1.02f);
                var p3 = Vector2.FromAngle(a1) * (RadiusPixels * 1.02f);
                var midDir = (p0 + p3).Normalized();
                var perp = new Vector2(-midDir.Y, midDir.X);
                var jag = ((flickerStep + b) & 1) == 0 ? 5.2f : -5.2f;
                var p1 = p0.Lerp(p3, 0.35f) + perp * jag;
                var p2 = p0.Lerp(p3, 0.70f) - perp * (jag * 0.85f);

                DrawLine(p0, p1, cyan, 2.4f);
                DrawLine(p1, p2, cyan, 2.4f);
                DrawLine(p2, p3, cyan, 2.4f);
                DrawLine(p0, p1, bright, 1.1f);
                DrawLine(p1, p2, bright, 1.1f);
                DrawLine(p2, p3, bright, 1.1f);
            }
        }

        // 5. 眩晕 (Stun=16)：头顶旋转金黄眩晕星环
        if (status.Stun)
        {
            var orbitCenter = new Vector2(0f, -RadiusPixels - 4f);
            var rx = RadiusPixels * 0.82f;
            var ry = 4.2f;
            var gold = new Color("facc15");
            var bright = new Color("fef08a");

            for (var i = 0; i < 12; i++)
            {
                var a0 = i * (Mathf.Tau / 12f);
                var a1 = (i + 1) * (Mathf.Tau / 12f);
                DrawLine(
                    orbitCenter + new Vector2(MathF.Cos(a0) * rx, MathF.Sin(a0) * ry),
                    orbitCenter + new Vector2(MathF.Cos(a1) * rx, MathF.Sin(a1) * ry),
                    new Color("facc15", 0.55f),
                    1.2f);
            }

            for (var i = 0; i < 3; i++)
            {
                var ang = t * 1.9f + i * (Mathf.Tau / 3f);
                var starPos = orbitCenter + new Vector2(MathF.Cos(ang) * rx, MathF.Sin(ang) * ry);
                DrawPixelStar(starPos, 3.6f, gold, bright);
            }
        }
    }

    private void DrawDiamond(Vector2 center, float radius, Color fill, Color outline)
    {
        var pts = new[]
        {
            center + new Vector2(0f, -radius),
            center + new Vector2(radius * 0.8f, 0f),
            center + new Vector2(0f, radius),
            center + new Vector2(-radius * 0.8f, 0f),
        };
        DrawColoredPolygon(pts, fill);
        DrawLine(pts[0], pts[1], outline, 1.1f);
        DrawLine(pts[1], pts[2], outline, 1.1f);
        DrawLine(pts[2], pts[3], outline, 1.1f);
        DrawLine(pts[3], pts[0], outline, 1.1f);
    }

    private void DrawPixelStar(Vector2 center, float arm, Color outer, Color core)
    {
        DrawLine(center + new Vector2(-arm, 0f), center + new Vector2(arm, 0f), outer, 1.8f);
        DrawLine(center + new Vector2(0f, -arm), center + new Vector2(0f, arm), outer, 1.8f);
        DrawRect(new Rect2(center - new Vector2(1.4f, 1.4f), new Vector2(2.8f, 2.8f)), core);
    }

    private void DrawSharedMarks()
    {
        if (MarkMask == 0)
            return;

        var topCenter = new Vector2(0f, -RadiusPixels - 14f);
        var pulse = 1f + 0.12f * MathF.Sin(_phasePulseTime * 1.6f);
        var hasWeakness = (MarkMask & GameCatalog.MarkFlagWeaknessBeacon) != 0;
        var hasShadow = (MarkMask & GameCatalog.MarkFlagShadowRift) != 0;
        var hasFlare = (MarkMask & GameCatalog.MarkFlagFlareCrit) != 0;

        // 1 = 游侠弱点信标（金色准星 + 层数由 Label 绘制）
        if (hasWeakness)
        {
            var gold = new Color("facc15");
            var r = 7.5f * pulse;
            DrawArc(topCenter, r, 0f, Mathf.Tau, 16, gold, 1.8f);
            DrawLine(topCenter + new Vector2(-r - 3f, 0f), topCenter + new Vector2(r + 3f, 0f), gold, 1.4f);
            DrawLine(topCenter + new Vector2(0f, -r - 3f), topCenter + new Vector2(0f, r + 3f), gold, 1.4f);
            DrawCircle(topCenter, 2.0f, Colors.White);
        }

        // 2 = 刺客暗影裂痕（猩红十字裂痕）
        if (hasShadow)
        {
            var crimson = new Color("f43f5e");
            var pink = new Color("fecdd3");
            var offset = hasWeakness ? new Vector2(15f, 0f) : Vector2.Zero;
            var center = topCenter + offset;
            var s = 6.5f * pulse;
            DrawLine(center + new Vector2(-s, -s), center + new Vector2(s, s), crimson, 2.6f);
            DrawLine(center + new Vector2(s, -s), center + new Vector2(-s, s), crimson, 2.6f);
            DrawLine(center + new Vector2(-s * 0.6f, -s * 0.6f), center + new Vector2(s * 0.6f, s * 0.6f), pink, 1.1f);
            DrawLine(center + new Vector2(s * 0.6f, -s * 0.6f), center + new Vector2(-s * 0.6f, s * 0.6f), pink, 1.1f);
        }

        // 4 = 信号枪暴击标记（醒目橙金双环瞄准准星 + 四角锁定括号，与信标/裂痕清晰区分）
        if (hasFlare)
        {
            var flareOffset = hasWeakness
                ? new Vector2(-16f, 0f)
                : (hasShadow ? new Vector2(-14f, 0f) : Vector2.Zero);
            var center = topCenter + flareOffset;
            var orangeGold = new Color("fb923c");
            var brightGold = new Color("fbbf24");
            var coreWhite = new Color("fff7ed");
            var r = 8.2f * pulse;

            DrawArc(center, r, 0f, Mathf.Tau, 20, orangeGold, 2.2f);
            DrawArc(center, r * 0.56f, 0f, Mathf.Tau, 14, brightGold, 1.5f);
            DrawCircle(center, 1.8f, coreWhite);

            // 4 个 45° 旋转锁定三角缺口刻度
            for (var i = 0; i < 4; i++)
            {
                var ang = MathF.PI * 0.25f + i * (MathF.PI * 0.5f) + _phasePulseTime * 0.35f;
                var dir = Vector2.FromAngle(ang);
                DrawLine(center + dir * (r - 2.2f), center + dir * (r + 3.6f), brightGold, 2.0f);
            }
        }
    }

    public void OnSpawn()
    {
        EnsureSprite();
        Visible = true;
        Alive = true;
        Modulate = Colors.White;
        _squashScale = Vector2.One;
        _hitFlashTimer = 0f;
        _phasePulseTime = 0f;
        _moving = false;
        _flashMaterial?.SetShaderParameter("flash_amount", 0f);
        if (_sprite != null && IsInstanceValid(_sprite))
        {
            _sprite.Frame = 0;
            _sprite.FlipH = false;
            _sprite.Scale = new Vector2(BattlePixelScale.Sprite, BattlePixelScale.Sprite);
            _sprite.Modulate = TintColor;
            _sprite.Visible = _sprite.Texture != null;
        }
        QueueRedraw();
    }

    public void OnDespawn()
    {
        Alive = false;
        Visible = false;
        IsPhase2 = false;
        IsElite = false;
        IsInvulnerable = false;
        MarkMask = 0;
        MarkStacks = 0;
        ElementStatusMask = 0;
        LinkedTargetId = 0;
        BossMechFlags = 0;
        CurrentHp = 0;
        MaxHp = 1;
        _hitFlashTimer = 0f;
        _phasePulseTime = 0f;
        _facingRadians = 0f;
        _moving = false;
        _squashScale = Vector2.One;
        _flashMaterial?.SetShaderParameter("flash_amount", 0f);
        if (_sprite != null && IsInstanceValid(_sprite))
        {
            _sprite.Frame = 0;
            _sprite.FlipH = false;
            _sprite.Scale = new Vector2(BattlePixelScale.Sprite, BattlePixelScale.Sprite);
            _sprite.Modulate = TintColor;
        }
        if (_markStackLabel != null)
            _markStackLabel.Visible = false;
        if (IsInGroup("attackable"))
            RemoveFromGroup("attackable");
    }

    public override void _ExitTree()
    {
        if (IsInGroup("attackable"))
            RemoveFromGroup("attackable");
    }

    private void SyncAttackableGroup()
    {
        if (!IsInsideTree())
            return;

        if (Alive && CurrentHp > 0)
        {
            if (!IsInGroup("attackable"))
                AddToGroup("attackable");
        }
        else if (IsInGroup("attackable"))
        {
            RemoveFromGroup("attackable");
        }
    }

    public override void _EnterTree()
    {
        SyncAttackableGroup();
    }
}
