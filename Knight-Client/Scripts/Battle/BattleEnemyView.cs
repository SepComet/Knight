#nullable enable
using System;
using System.Collections.Generic;
using Godot;
using SepCore.Definition;
using SepCore.Runtime.ObjectPool;

namespace SepCore.Battle;

/// <summary>敌怪头顶像素元素附着徽章类别（严格不含 Stun，Stun 已有旋转像素星）。</summary>
public enum EnemyElementBadgeKind
{
    Burn = 1,
    Freeze = 2,
    Shock = 3,
    Poison = 4,
}

/// <summary>敌怪头顶元素附着徽章与可反应预备态解析器（纯 C#，可脱离 Godot 单元测试）。</summary>
public static class EnemyElementBadgeResolver
{
    public static IReadOnlyList<EnemyElementBadgeKind> ResolveBadges(uint elementStatusMask)
    {
        if (elementStatusMask == 0u)
            return Array.Empty<EnemyElementBadgeKind>();

        var badges = new List<EnemyElementBadgeKind>(4);
        if ((elementStatusMask & (uint)ElementStatusFlag.ElementStatusBurn) != 0u)
            badges.Add(EnemyElementBadgeKind.Burn);
        if ((elementStatusMask & (uint)ElementStatusFlag.ElementStatusFreeze) != 0u)
            badges.Add(EnemyElementBadgeKind.Freeze);
        if ((elementStatusMask & (uint)ElementStatusFlag.ElementStatusShock) != 0u)
            badges.Add(EnemyElementBadgeKind.Shock);
        if ((elementStatusMask & (uint)ElementStatusFlag.ElementStatusPoison) != 0u)
            badges.Add(EnemyElementBadgeKind.Poison);
        return badges;
    }

    public static bool IsReactionPrimed(uint elementStatusMask)
    {
        var burn = (elementStatusMask & (uint)ElementStatusFlag.ElementStatusBurn) != 0u;
        var freeze = (elementStatusMask & (uint)ElementStatusFlag.ElementStatusFreeze) != 0u;
        var shock = (elementStatusMask & (uint)ElementStatusFlag.ElementStatusShock) != 0u;
        var poison = (elementStatusMask & (uint)ElementStatusFlag.ElementStatusPoison) != 0u;

        return (freeze && (burn || shock))
            || (poison && burn)
            || (burn && shock);
    }
}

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

/// <summary>敌怪/Boss 覆盖层像素化视觉规划结果（纯 C#，可脱离 Godot 单元测试）。</summary>
public readonly record struct EnemyOverlayVisualPlan(
    bool ShowEliteCrown,
    int Phase2EmberCount,
    bool ShowDirectionalFrontShield,
    bool ShowRearWeakpointCore,
    bool ShowInvulnerableHex,
    int TotemOrbitPlateCount,
    bool ShowVulnerableCrown,
    int EnragedSparkCount,
    bool UsesFullCircleArcs);

/// <summary>敌怪/Boss 覆盖层像素化视觉规划器（纯 C#，可脱离 Godot 单元测试）。</summary>
public static class EnemyOverlayVisualPlanner
{
    public static EnemyOverlayVisualPlan Resolve(bool isElite, bool isPhase2, bool isInvulnerable, uint bossMechFlags)
    {
        var mech = BossMechVisualResolver.Resolve(bossMechFlags);
        return new EnemyOverlayVisualPlan(
            ShowEliteCrown: isElite,
            Phase2EmberCount: isPhase2 ? 4 : 0,
            ShowDirectionalFrontShield: mech.FrontShield,
            ShowRearWeakpointCore: mech.BackWeakpoint,
            ShowInvulnerableHex: isInvulnerable,
            TotemOrbitPlateCount: mech.TotemLinked ? 4 : 0,
            ShowVulnerableCrown: mech.Vulnerable,
            EnragedSparkCount: mech.Enraged ? 6 : 0,
            UsesFullCircleArcs: false);
    }
}

/// <summary>敌怪/Boss 精灵帧与朝向纯解析结果（纯 C#，可脱离 Godot 单元测试）。</summary>
public readonly record struct EnemySpriteAnimFrame(int Frame, bool FlipH, int DirectionColumn);

/// <summary>
/// 敌怪/Boss 精灵动画解析器（纯 C#，可脱离 Godot 单元测试）。
/// - 4x4 方向表（Ninja Adventure 小怪）：列 0..3 = [下/+Y, 上/-Y, 左/-X, 右/+X]，行 0..3 = 行走帧；始终 FlipH = false。
/// - 1xN 单行表（Boss Idle.png）：无论是否移动都持续循环，水平朝向通过 FlipH 翻转。
/// </summary>
public static class EnemySpriteAnimator
{
    private const float AxisHysteresis = 0.08f;
    private const float AxisDirectionDeadzone = 0.05f;
    private const float SingleRowFlipDeadzone = 0.1f;

    public static EnemySpriteAnimFrame Resolve(
        int hframes,
        int vframes,
        float facingRadians,
        bool moving,
        float walkAnimTime,
        float idleAnimTime,
        int previousDirectionColumn = 0,
        bool previousFlipH = false,
        float walkFps = 7.5f,
        float idleFps = 7.0f)
    {
        // Case A: 4-dir multi-row sprite sheet (Ninja Adventure 4x4).
        if (hframes == 4 && vframes > 1)
        {
            var prevCol = previousDirectionColumn is >= 0 and <= 3 ? previousDirectionColumn : 0;
            var col = ResolveDirectionColumn(facingRadians, prevCol);
            var row = moving ? ComputeFrameIndex(walkAnimTime, walkFps, vframes) : 0;
            return new EnemySpriteAnimFrame(col + row * hframes, FlipH: false, DirectionColumn: col);
        }

        var flipH = ResolveSingleRowFlipH(facingRadians, previousFlipH);

        // Case B: Single-row multi-frame sprite sheet (Boss Idle.png, 1x5 / 1x12).
        if (vframes == 1 && hframes > 1)
        {
            var frame = ComputeFrameIndex(idleAnimTime, idleFps, hframes);
            return new EnemySpriteAnimFrame(frame, flipH, 0);
        }

        // Case C: Fallback single-frame or invalid dimensions.
        return new EnemySpriteAnimFrame(0, flipH, 0);
    }

    private static int ResolveDirectionColumn(float facingRadians, int prevCol)
    {
        if (!float.IsFinite(facingRadians))
            return prevCol;

        var cos = MathF.Cos(facingRadians);
        var sin = MathF.Sin(facingRadians);
        var ax = MathF.Abs(cos);
        var ay = MathF.Abs(sin);

        if (prevCol is 2 or 3)
        {
            if (ay > ax + AxisHysteresis)
                return sin >= 0f ? 0 : 1;
            return cos < -AxisDirectionDeadzone ? 2 : (cos > AxisDirectionDeadzone ? 3 : prevCol);
        }

        if (ax > ay + AxisHysteresis)
            return cos < 0f ? 2 : 3;
        return sin < -AxisDirectionDeadzone ? 1 : (sin > AxisDirectionDeadzone ? 0 : prevCol);
    }

    private static bool ResolveSingleRowFlipH(float facingRadians, bool previousFlipH)
    {
        if (!float.IsFinite(facingRadians))
            return previousFlipH;

        var cos = MathF.Cos(facingRadians);
        if (MathF.Abs(cos) > SingleRowFlipDeadzone)
            return cos < 0f;

        return previousFlipH;
    }

    private static int ComputeFrameIndex(float time, float fps, int frameCount)
    {
        if (frameCount <= 1 || time <= 0f || fps <= 0f || !float.IsFinite(time) || !float.IsFinite(fps))
            return 0;

        var scaled = (double)time * fps;
        if (!double.IsFinite(scaled) || scaled <= 0d)
            return 0;

        var index = (int)(Math.Floor(scaled) % frameCount);
        return index >= 0 ? index : index + frameCount;
    }
}

/// <summary>
/// 小怪与 Boss 实体视图（实现 <see cref="IBattleEntityView"/>）。
/// - 存活时加入 "attackable" 组供触屏自动瞄准（<see cref="SepCore.Gameplay.Player.PlayerAim"/>）；
/// - 按 <see cref="GameCatalog"/> 区分 12 种小怪、精英词条（StatusFlagElite=16）光环与 6 种 Boss，并渲染协作机制视觉（前盾/背弱点/图腾减伤环/破防易伤/狂暴气场）。
/// </summary>
public partial class BattleEnemyView : Node2D, IBattleEntityView, IPoolable
{
    public const uint StatusInvulnerable = GameCatalog.StatusFlagInvulnerable;
    public const uint StatusBossPhase2 = GameCatalog.StatusFlagBossPhase2;
    public const uint StatusElite = GameCatalog.StatusFlagElite;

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
    private float _walkAnimTime;
    private float _idleAnimTime;
    private int _directionCol;
    private bool _flipH;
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
        _walkAnimTime = 0f;
        _idleAnimTime = 0f;
        _directionCol = 0;
        _flipH = false;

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
        IsInvulnerable = (statusFlags & GameCatalog.StatusFlagInvulnerable) != 0;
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
        var badgeLift = EnemyElementBadgeResolver.ResolveBadges(ElementStatusMask).Count > 0 ? 12f : 0f;
        var maxStacks = hasDualMark ? GameCatalog.WeaknessBeaconChainMaxStacks : GameCatalog.WeaknessBeaconMaxStacks;
        _markStackLabel.Position = new Vector2(-28f, -RadiusPixels - 34f - badgeLift);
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

        if ((IsPhase2 || IsElite || IsInvulnerable || MarkMask != 0 || ElementStatusMask != 0 || BossMechFlags != 0) && Alive)
        {
            _phasePulseTime += dt * 4.5f;
            needsRedraw = true;
        }

        if (Alive)
        {
            _idleAnimTime += dt * (_moving ? 1.15f : 1.0f);
            _walkAnimTime = _moving ? _walkAnimTime + dt : 0f;
        }

        if (_sprite != null && IsInstanceValid(_sprite) && _sprite.Visible)
        {
            var anim = EnemySpriteAnimator.Resolve(
                _sprite.Hframes,
                _sprite.Vframes,
                _facingRadians,
                _moving,
                _walkAnimTime,
                _idleAnimTime,
                _directionCol,
                _flipH);
            _directionCol = anim.DirectionColumn;
            _flipH = anim.FlipH;
            _sprite.Frame = anim.Frame;
            _sprite.FlipH = anim.FlipH;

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
                var activeTintCount = (status.Freeze ? 1 : 0)
                    + (status.Poison ? 1 : 0)
                    + (status.Burn ? 1 : 0)
                    + (status.Shock ? 1 : 0);
                if (activeTintCount == 1)
                {
                    if (status.Freeze)
                        baseModulate = baseModulate.Lerp(new Color("7dd3fc"), 0.42f);
                    else if (status.Poison)
                        baseModulate = baseModulate.Lerp(new Color("86efac"), 0.40f);
                    else if (status.Burn)
                        baseModulate = baseModulate.Lerp(new Color("fb923c"), 0.25f + 0.22f * pulse);
                    else if (status.Shock)
                        baseModulate = baseModulate.Lerp(new Color("a5b4fc"), 0.28f + 0.20f * pulse);
                }
                else if (activeTintCount >= 2)
                {
                    Span<Color> palette = stackalloc Color[4];
                    var pIdx = 0;
                    if (status.Freeze) palette[pIdx++] = new Color("7dd3fc");
                    if (status.Poison) palette[pIdx++] = new Color("86efac");
                    if (status.Burn) palette[pIdx++] = new Color("fb923c");
                    if (status.Shock) palette[pIdx++] = new Color("a5b4fc");
                    var cyc = (_phasePulseTime * 0.85f) % pIdx;
                    var i0 = (int)cyc;
                    var i1 = (i0 + 1) % pIdx;
                    var frac = cyc - i0;
                    var shimmer = palette[i0].Lerp(palette[i1], frac);
                    baseModulate = baseModulate.Lerp(shimmer, 0.36f + 0.14f * pulse);
                }
            }

            if (BossMechFlags != 0 && Alive)
            {
                var mech = BossMechVisualResolver.Resolve(BossMechFlags);
                var mechPulse = 0.5f + 0.5f * MathF.Sin(_phasePulseTime * 2.4f);
                if (mech.Enraged)
                    baseModulate = baseModulate.Lerp(new Color("ef4444"), 0.28f + 0.20f * mechPulse);
                else if (mech.Vulnerable)
                    baseModulate = baseModulate.Lerp(new Color("e879f9"), 0.25f + 0.18f * mechPulse);
            }

            if (IsInvulnerable && Alive)
            {
                var invulnPulse = 0.5f + 0.5f * MathF.Sin(_phasePulseTime * 2.6f);
                baseModulate = baseModulate.Lerp(new Color("f3e8ff"), 0.28f + 0.16f * invulnPulse);
            }

            _sprite.Modulate = baseModulate;
        }

        if (needsRedraw)
            QueueRedraw();
    }

    private static float Snap2(float v) => MathF.Round(v * 0.5f) * 2f;

    private void DrawPixelSquare(Vector2 center, float size, Color color)
    {
        var s = MathF.Max(2f, Snap2(size));
        var half = s * 0.5f;
        DrawRect(new Rect2(Snap2(center.X) - half, Snap2(center.Y) - half, s, s), color);
    }

    public override void _Draw()
    {
        if (!Alive)
            return;

        var overlay = EnemyOverlayVisualPlanner.Resolve(IsElite, IsPhase2, IsInvulnerable, BossMechFlags);

        // 脚底像素阶梯阴影（2px 网格对齐）
        var shadowHalf = MathF.Max(8f, Snap2(RadiusPixels * 0.75f));
        var shadowInnerHalf = MathF.Max(6f, shadowHalf - 2f);
        var shadowY = Snap2(RadiusPixels * 0.55f);
        var shadowColor = new Color(0f, 0f, 0f, 0.35f);
        DrawRect(new Rect2(-shadowHalf, shadowY - 2f, shadowHalf * 2f, 4f), shadowColor);
        DrawRect(new Rect2(-shadowInnerHalf, shadowY + 2f, shadowInnerHalf * 2f, 2f), shadowColor);

        // 无贴图兜底绘制（供纯代码占位靶等使用）
        if (_sprite == null || !_sprite.Visible)
        {
            var bodyColor = _hitFlashTimer > 0f ? Colors.White : (IsPhase2 ? Phase2AuraColor : FallbackColor);
            var half = MathF.Max(6f, Snap2(RadiusPixels * 0.85f));
            DrawRect(new Rect2(-half - 2f, -half - 2f, (half + 2f) * 2f, (half + 2f) * 2f), new Color("1b1b22"));
            DrawRect(new Rect2(-half, -half, half * 2f, half * 2f), bodyColor);
        }

        // 精英怪头顶三尖像素金冠 + 2 颗缓慢升起的金粒子（有共享标记或元素徽章时上移避让）
        if (overlay.ShowEliteCrown)
        {
            var badgeLift = EnemyElementBadgeResolver.ResolveBadges(ElementStatusMask).Count > 0 ? 12f : 0f;
            var crownY = Snap2(-RadiusPixels - (MarkMask != 0 ? 28f : 12f) - badgeLift);
            var backing = new Color("14161f", 0.96f);
            var gold = new Color("facc15");
            var tip = new Color("fef08a");

            DrawRect(new Rect2(-10f, crownY - 2f, 20f, 8f), backing);
            DrawRect(new Rect2(-10f, crownY - 6f, 6f, 4f), backing);
            DrawRect(new Rect2(-4f, crownY - 8f, 8f, 6f), backing);
            DrawRect(new Rect2(4f, crownY - 6f, 6f, 4f), backing);

            DrawRect(new Rect2(-8f, crownY, 16f, 4f), gold);
            DrawRect(new Rect2(-8f, crownY - 2f, 4f, 2f), gold);
            DrawRect(new Rect2(-2f, crownY - 4f, 4f, 4f), gold);
            DrawRect(new Rect2(4f, crownY - 2f, 4f, 2f), gold);

            DrawRect(new Rect2(-8f, crownY - 4f, 2f, 2f), tip);
            DrawRect(new Rect2(-2f, crownY - 6f, 2f, 2f), tip);
            DrawRect(new Rect2(6f, crownY - 4f, 2f, 2f), tip);

            for (var i = 0; i < 2; i++)
            {
                var phase = (_phasePulseTime * 0.35f + i * 0.5f) % 1f;
                var mx = Snap2((i == 0 ? -1f : 1f) * (RadiusPixels * 0.8f));
                var my = Snap2(RadiusPixels * 0.25f - phase * (RadiusPixels * 1.4f));
                var alpha = (1f - phase) * 0.9f;
                DrawPixelSquare(new Vector2(mx, my), 2f, gold with { A = alpha });
            }
        }

        // Boss 二阶段：4 颗升腾像素余烬（颜色由预制体导出属性 Phase2AuraColor 驱动）
        if (overlay.Phase2EmberCount > 0)
        {
            for (var i = 0; i < overlay.Phase2EmberCount; i++)
            {
                var phase = (_phasePulseTime * 0.55f + i * 0.25f) % 1f;
                var sideOffset = (i - 1.5f) * (RadiusPixels * 0.45f);
                var sway = MathF.Sin(_phasePulseTime * 1.1f + i * 1.9f) * 3f;
                var pos = new Vector2(
                    Snap2(sideOffset + sway),
                    Snap2(RadiusPixels * 0.5f - phase * (RadiusPixels * 1.8f)));
                var size = phase < 0.55f ? 4f : 2f;
                var alpha = (1f - phase * 0.85f) * 0.95f;
                DrawPixelSquare(pos, size, Phase2AuraColor with { A = alpha });
            }
        }

        DrawBossMechs(overlay);
        if (overlay.ShowInvulnerableHex)
            DrawInvulnerableShield();
        DrawElementStatuses();
        DrawElementStatusBadges();
        DrawSharedMarks();
    }

    /// <summary>绘制虚空母巢等无敌状态的高辨识度紫白六角无敌屏障框（无实心底晕与外圈断弧）。</summary>
    private void DrawInvulnerableShield()
    {
        var t = _phasePulseTime;
        var pulse = 0.5f + 0.5f * MathF.Sin(t * 2.5f);
        var hexRadius = RadiusPixels * (1.38f + 0.06f * pulse);
        var violetEdge = new Color("c084fc", 0.94f);
        var whiteCore = new Color("f5f3ff", 0.96f);

        // 旋转六角无敌屏障主框（紫边 + 亮白内芯）
        var rot = t * 0.35f;
        var pts = new Vector2[6];
        for (var i = 0; i < 6; i++)
        {
            var ang = rot + i * (Mathf.Tau / 6f);
            pts[i] = Vector2.FromAngle(ang) * hexRadius;
        }
        for (var i = 0; i < 6; i++)
        {
            var a = pts[i];
            var b = pts[(i + 1) % 6];
            DrawLine(a, b, violetEdge, 3.6f);
            DrawLine(a, b, whiteCore, 2.0f);
        }

        // 六角顶点像素能量块
        for (var i = 0; i < 6; i++)
        {
            DrawPixelSquare(pts[i], 4f, violetEdge);
            DrawPixelSquare(pts[i], 2f, Colors.White);
        }
    }

    private void DrawBossMechs(EnemyOverlayVisualPlan overlay)
    {
        if (BossMechFlags == 0u)
            return;

        var t = _phasePulseTime;
        var pulse = 0.5f + 0.5f * MathF.Sin(t * 2.0f);

        // 1. BossMechEnraged (16)：6 颗快速升腾的猩红/炽橙狂暴像素余烬
        if (overlay.EnragedSparkCount > 0)
        {
            var crimson = new Color("ef4444");
            var orange = new Color("f97316");
            for (var i = 0; i < overlay.EnragedSparkCount; i++)
            {
                var phase = (t * 0.95f + i * (1f / overlay.EnragedSparkCount)) % 1f;
                var xSpread = (i - (overlay.EnragedSparkCount - 1) * 0.5f) * (RadiusPixels * 0.36f);
                var sway = MathF.Sin(t * 2.2f + i * 1.7f) * 3f;
                var pos = new Vector2(
                    Snap2(xSpread + sway),
                    Snap2(RadiusPixels * 0.55f - phase * (RadiusPixels * 2.0f)));
                var size = phase < 0.5f ? 4f : 2f;
                var col = (i & 1) == 0 ? crimson : orange;
                var alpha = (1f - phase * 0.85f) * 0.95f;
                DrawPixelSquare(pos, size, col with { A = alpha });
            }
        }

        // 2. BossMechTotemLinked (4)：4 块环绕冰蓝像素减伤护盾板
        if (overlay.TotemOrbitPlateCount > 0)
        {
            var orbitR = RadiusPixels * 1.24f;
            var iceBlue = new Color("38bdf8", 0.94f);
            var iceBright = new Color("e0f2fe", 0.98f);
            for (var i = 0; i < overlay.TotemOrbitPlateCount; i++)
            {
                var ang = -t * 0.7f + i * (Mathf.Tau / overlay.TotemOrbitPlateCount);
                var platePos = new Vector2(
                    Snap2(MathF.Cos(ang) * orbitR),
                    Snap2(MathF.Sin(ang) * orbitR));
                DrawPixelSquare(platePos, 4f, iceBlue);
                DrawRect(new Rect2(platePos.X - 2f, platePos.Y - 2f, 2f, 2f), iceBright);
            }
        }

        // 3. BossMechVulnerable (8)：头顶 12×12 像素裂盾破防图标 + 四角 2px 易伤刻度（纯视觉，零伤害数字）
        if (overlay.ShowVulnerableCrown)
        {
            var purple = new Color("c084fc");
            var gold = new Color("facc15");
            var bright = new Color("fef08a");
            var crack = new Color("0f172a");
            var extraLift = EnemyElementBadgeResolver.ResolveBadges(ElementStatusMask).Count > 0 ? 12f : 0f;
            var crownY = Snap2(-RadiusPixels - 14f - extraLift - (pulse > 0.6f ? 2f : 0f));

            // 12×12 裂盾外框与盾体（仅 DrawRect，零圆形）
            DrawRect(new Rect2(-6f, crownY - 6f, 12f, 8f), purple);
            DrawRect(new Rect2(-4f, crownY + 2f, 8f, 4f), purple);
            DrawRect(new Rect2(-4f, crownY - 4f, 8f, 6f), gold);
            DrawRect(new Rect2(-2f, crownY + 2f, 4f, 2f), gold);

            // 锯齿竖向裂纹 + 破甲亮斑
            DrawRect(new Rect2(0f, crownY - 6f, 2f, 4f), crack);
            DrawRect(new Rect2(-2f, crownY - 2f, 2f, 4f), crack);
            DrawRect(new Rect2(0f, crownY + 2f, 2f, 4f), crack);
            DrawRect(new Rect2(2f, crownY - 4f, 2f, 2f), bright);

            var corner = MathF.Max(8f, Snap2(RadiusPixels * 1.1f));
            foreach (var sx in new[] { -1f, 1f })
            {
                foreach (var sy in new[] { -1f, 1f })
                {
                    var cx = sx * corner;
                    var cy = sy * corner;
                    DrawRect(new Rect2(cx - (sx > 0f ? 4f : 0f), cy - (sy > 0f ? 2f : 0f), 4f, 2f), gold);
                    DrawRect(new Rect2(cx - (sx > 0f ? 2f : 0f), cy - (sy > 0f ? 4f : 0f), 2f, 4f), purple);
                }
            }
        }

        // 4. BossMechFrontShield (1)：在敌怪/Boss 面向侧保留 ~110° 银金弧形重盾 + 4×4 金色铆钉
        if (overlay.ShowDirectionalFrontShield)
        {
            const float halfSpan = 0.96f; // ~110° 正面重盾覆盖
            var shieldR = RadiusPixels * 1.18f + 2.5f;
            var silver = new Color("cbd5e1");
            var goldTrim = new Color("facc15");

            DrawArc(Vector2.Zero, shieldR, _facingRadians - halfSpan, _facingRadians + halfSpan, 18,
                new Color(goldTrim.R, goldTrim.G, goldTrim.B, 0.94f), 6.0f);
            DrawArc(Vector2.Zero, shieldR, _facingRadians - halfSpan + 0.06f, _facingRadians + halfSpan - 0.06f, 18,
                new Color(silver.R, silver.G, silver.B, 0.96f), 3.6f);

            foreach (var sign in new[] { -1f, 1f })
            {
                var endA = _facingRadians + halfSpan * sign;
                var tip = Vector2.FromAngle(endA) * shieldR;
                DrawPixelSquare(tip, 4f, goldTrim);
            }
        }

        // 5. BossMechBackWeakpoint (2)：在重甲巨像背后绘制脉动阶梯像素弱点核心 + 4 颗白色锁定像素
        if (overlay.ShowRearWeakpointCore)
        {
            var backAngle = _facingRadians + MathF.PI;
            var backRaw = Vector2.FromAngle(backAngle) * (RadiusPixels * 0.95f);
            var backPos = new Vector2(Snap2(backRaw.X), Snap2(backRaw.Y));
            var orange = new Color("f97316");
            var gold = new Color("fbbf24");
            var core = new Color("fef9c3");
            var outerSize = pulse > 0.5f ? 10f : 8f;

            DrawPixelSquare(backPos, outerSize, orange);
            DrawPixelSquare(backPos, 6f, gold);
            DrawPixelSquare(backPos, 2f, core);

            var lockOffset = pulse > 0.5f ? 8f : 6f;
            DrawPixelSquare(backPos + new Vector2(lockOffset, 0f), 2f, Colors.White);
            DrawPixelSquare(backPos + new Vector2(-lockOffset, 0f), 2f, Colors.White);
            DrawPixelSquare(backPos + new Vector2(0f, lockOffset), 2f, Colors.White);
            DrawPixelSquare(backPos + new Vector2(0f, -lockOffset), 2f, Colors.White);
        }
    }

    private void DrawElementStatuses()
    {
        if (ElementStatusMask == 0)
            return;

        var status = ElementStatusVisualResolver.Resolve(ElementStatusMask, MarkMask);
        var t = _phasePulseTime;

        // 1. 冰冻 (Freeze=2)：4 朵环绕 2px 对齐像素冰晶十字（支持多状态共存）
        if (status.Freeze)
        {
            var iceOuter = new Color("38bdf8", 0.94f);
            var iceBright = new Color("e0f2fe", 0.98f);
            var rx = RadiusPixels * 0.95f;
            var ry = RadiusPixels * 0.8f;
            for (var i = 0; i < 4; i++)
            {
                var ang = i * (MathF.PI * 0.5f) + t * 0.45f;
                var c = new Vector2(
                    Snap2(MathF.Cos(ang) * rx),
                    Snap2(MathF.Sin(ang) * ry));
                DrawPixelSquare(c, 2f, iceBright);
                DrawPixelSquare(c + new Vector2(-2f, 0f), 2f, iceOuter);
                DrawPixelSquare(c + new Vector2(2f, 0f), 2f, iceOuter);
                DrawPixelSquare(c + new Vector2(0f, -2f), 2f, iceOuter);
                DrawPixelSquare(c + new Vector2(0f, 2f), 2f, iceOuter);
            }
        }

        // 2. 灼烧 (Burn=1)：4 颗升腾 2px 对齐像素火苗方块
        if (status.Burn)
        {
            for (var i = 0; i < 4; i++)
            {
                var phase = (t * 0.72f + i * 0.25f) % 1f;
                var ang = i * (MathF.PI * 0.5f) + MathF.Sin(t * 1.4f + i) * 0.3f;
                var pos = new Vector2(
                    Snap2(MathF.Cos(ang) * (RadiusPixels * 0.78f)),
                    Snap2(RadiusPixels * 0.4f - phase * (RadiusPixels * 1.35f)));
                var alpha = (1f - phase * 0.8f) * 0.95f;
                if (phase < 0.55f)
                {
                    DrawPixelSquare(pos, 4f, new Color("f97316", alpha));
                    DrawPixelSquare(pos, 2f, new Color("fef08a", alpha));
                }
                else
                {
                    DrawPixelSquare(pos, 2f, new Color("ef4444", alpha));
                }
            }
        }

        // 3. 中毒 (Poison=8)：4 颗升腾 2px 对齐像素毒液方块（左上 2×2 高光）
        if (status.Poison)
        {
            for (var i = 0; i < 4; i++)
            {
                var phase = (t * 0.52f + i * 0.25f) % 1f;
                var sway = MathF.Sin(t * 1.8f + i * 1.7f) * 3f;
                var pos = new Vector2(
                    Snap2((i - 1.5f) * (RadiusPixels * 0.46f) + sway),
                    Snap2(RadiusPixels * 0.5f - phase * (RadiusPixels * 1.65f)));
                var alpha = (1f - phase * 0.8f) * 0.92f;
                DrawRect(new Rect2(pos.X - 2f, pos.Y - 2f, 4f, 4f), new Color("4ade80", alpha));
                DrawRect(new Rect2(pos.X - 2f, pos.Y - 2f, 2f, 2f), new Color("dcfce7", alpha));
            }
        }

        // 4. 感电 (Shock=4)：2 条闪烁电光紫蓝锯齿电弧（与冰冻冰青色彻底拉开，顶点 2px 对齐）
        if (status.Shock)
        {
            var flickerStep = (int)(t * 3.2f);
            var electricViolet = new Color("818cf8", 0.96f);
            var bright = new Color("f5d0fe", 0.98f);
            for (var b = 0; b < 2; b++)
            {
                var a0 = (flickerStep * 1.7f + b * MathF.PI) % Mathf.Tau;
                var a1 = a0 + 1.85f + (b == 0 ? 0.3f : -0.25f);
                var p0Raw = Vector2.FromAngle(a0) * (RadiusPixels * 1.02f);
                var p3Raw = Vector2.FromAngle(a1) * (RadiusPixels * 1.02f);
                var midDir = (p0Raw + p3Raw).Normalized();
                var perp = new Vector2(-midDir.Y, midDir.X);
                var jag = ((flickerStep + b) & 1) == 0 ? 6f : -6f;
                var p0 = new Vector2(Snap2(p0Raw.X), Snap2(p0Raw.Y));
                var p1Raw = p0Raw.Lerp(p3Raw, 0.35f) + perp * jag;
                var p2Raw = p0Raw.Lerp(p3Raw, 0.70f) - perp * (jag * 0.8f);
                var p1 = new Vector2(Snap2(p1Raw.X), Snap2(p1Raw.Y));
                var p2 = new Vector2(Snap2(p2Raw.X), Snap2(p2Raw.Y));
                var p3 = new Vector2(Snap2(p3Raw.X), Snap2(p3Raw.Y));

                DrawLine(p0, p1, electricViolet, 3.0f);
                DrawLine(p1, p2, electricViolet, 3.0f);
                DrawLine(p2, p3, electricViolet, 3.0f);
                DrawLine(p0, p1, bright, 2.0f);
                DrawLine(p1, p2, bright, 2.0f);
                DrawLine(p2, p3, bright, 2.0f);
            }
        }

        // 5. 眩晕 (Stun=16)：头顶 3 颗环绕像素星十字（无椭圆轨道线）
        if (status.Stun)
        {
            var orbitCenter = new Vector2(0f, Snap2(-RadiusPixels - 4f));
            var rx = RadiusPixels * 0.82f;
            var ry = 4f;
            var gold = new Color("facc15");
            var bright = new Color("fef08a");

            for (var i = 0; i < 3; i++)
            {
                var ang = t * 1.9f + i * (Mathf.Tau / 3f);
                var starPos = new Vector2(
                    Snap2(orbitCenter.X + MathF.Cos(ang) * rx),
                    Snap2(orbitCenter.Y + MathF.Sin(ang) * ry));
                DrawPixelStar(starPos, gold, bright);
            }
        }
    }

    private void DrawPixelStar(Vector2 center, Color outer, Color core)
    {
        var cx = Snap2(center.X);
        var cy = Snap2(center.Y);
        DrawRect(new Rect2(cx - 3f, cy - 1f, 6f, 2f), outer);
        DrawRect(new Rect2(cx - 1f, cy - 3f, 2f, 6f), outer);
        DrawRect(new Rect2(cx - 1f, cy - 1f, 2f, 2f), core);
    }

    private void DrawElementStatusBadges()
    {
        var badges = EnemyElementBadgeResolver.ResolveBadges(ElementStatusMask);
        if (badges.Count == 0)
            return;

        var primed = EnemyElementBadgeResolver.IsReactionPrimed(ElementStatusMask);
        var pulse = 0.5f + 0.5f * MathF.Sin(_phasePulseTime * 2.6f);
        var plateBg = new Color("0f172a", 0.92f);
        var primedEdge = new Color("fde047", 0.70f + 0.28f * pulse);
        const float pitch = 12f;
        var startX = -((badges.Count - 1) * pitch) * 0.5f;
        var badgeY = Snap2(-RadiusPixels - 12f);

        for (var i = 0; i < badges.Count; i++)
        {
            var cx = Snap2(startX + i * pitch);
            if (primed)
                DrawRect(new Rect2(cx - 6f, badgeY - 6f, 12f, 12f), primedEdge);
            DrawRect(new Rect2(cx - 5f, badgeY - 5f, 10f, 10f), plateBg);

            switch (badges[i])
            {
                case EnemyElementBadgeKind.Burn:
                    DrawRect(new Rect2(cx - 3f, badgeY, 6f, 4f), new Color("ef4444"));
                    DrawRect(new Rect2(cx - 2f, badgeY - 2f, 4f, 4f), new Color("f97316"));
                    DrawRect(new Rect2(cx - 1f, badgeY - 4f, 2f, 2f), new Color("fef08a"));
                    DrawRect(new Rect2(cx - 1f, badgeY, 2f, 2f), new Color("fef08a"));
                    break;

                case EnemyElementBadgeKind.Freeze:
                    DrawRect(new Rect2(cx - 3f, badgeY - 1f, 6f, 2f), new Color("38bdf8"));
                    DrawRect(new Rect2(cx - 1f, badgeY - 3f, 2f, 6f), new Color("38bdf8"));
                    DrawRect(new Rect2(cx - 3f, badgeY - 3f, 2f, 2f), new Color("38bdf8"));
                    DrawRect(new Rect2(cx + 1f, badgeY - 3f, 2f, 2f), new Color("38bdf8"));
                    DrawRect(new Rect2(cx - 3f, badgeY + 1f, 2f, 2f), new Color("38bdf8"));
                    DrawRect(new Rect2(cx + 1f, badgeY + 1f, 2f, 2f), new Color("38bdf8"));
                    DrawRect(new Rect2(cx - 1f, badgeY - 1f, 2f, 2f), new Color("e0f2fe"));
                    break;

                case EnemyElementBadgeKind.Shock:
                    DrawRect(new Rect2(cx, badgeY - 4f, 4f, 2f), new Color("818cf8"));
                    DrawRect(new Rect2(cx - 2f, badgeY - 2f, 4f, 2f), new Color("818cf8"));
                    DrawRect(new Rect2(cx - 2f, badgeY, 4f, 2f), new Color("818cf8"));
                    DrawRect(new Rect2(cx - 4f, badgeY + 2f, 4f, 2f), new Color("818cf8"));
                    DrawRect(new Rect2(cx - 1f, badgeY - 1f, 2f, 2f), new Color("fef08a"));
                    break;

                case EnemyElementBadgeKind.Poison:
                    DrawRect(new Rect2(cx - 3f, badgeY - 2f, 6f, 4f), new Color("4ade80"));
                    DrawRect(new Rect2(cx - 2f, badgeY + 2f, 4f, 2f), new Color("14532d"));
                    DrawRect(new Rect2(cx - 2f, badgeY - 2f, 2f, 2f), new Color("dcfce7"));
                    break;
            }
        }
    }

    private void DrawSharedMarks()
    {
        if (MarkMask == 0)
            return;

        var badgeLift = EnemyElementBadgeResolver.ResolveBadges(ElementStatusMask).Count > 0 ? 12f : 0f;
        var topCenter = new Vector2(0f, Snap2(-RadiusPixels - 14f - badgeLift));
        var hasWeakness = (MarkMask & GameCatalog.MarkFlagWeaknessBeacon) != 0;
        var hasShadow = (MarkMask & GameCatalog.MarkFlagShadowRift) != 0;
        var hasFlare = (MarkMask & GameCatalog.MarkFlagFlareCrit) != 0;

        // 1 = 游侠弱点信标（4 个 2px 像素 L 角括号 + 2×2 白芯，层数由 Label 绘制）
        if (hasWeakness)
        {
            var gold = new Color("facc15");
            var cx = topCenter.X;
            var cy = topCenter.Y;
            DrawRect(new Rect2(cx - 7f, cy - 7f, 4f, 2f), gold);
            DrawRect(new Rect2(cx - 7f, cy - 7f, 2f, 4f), gold);
            DrawRect(new Rect2(cx + 3f, cy - 7f, 4f, 2f), gold);
            DrawRect(new Rect2(cx + 5f, cy - 7f, 2f, 4f), gold);
            DrawRect(new Rect2(cx - 7f, cy + 5f, 4f, 2f), gold);
            DrawRect(new Rect2(cx - 7f, cy + 3f, 2f, 4f), gold);
            DrawRect(new Rect2(cx + 3f, cy + 5f, 4f, 2f), gold);
            DrawRect(new Rect2(cx + 5f, cy + 3f, 2f, 4f), gold);
            DrawPixelSquare(topCenter, 2f, Colors.White);
        }

        // 2 = 刺客暗影裂痕（猩红像素 X + 2×2 亮粉核心）
        if (hasShadow)
        {
            var crimson = new Color("f43f5e");
            var pink = new Color("fecdd3");
            var offset = hasWeakness ? new Vector2(16f, 0f) : Vector2.Zero;
            var center = new Vector2(Snap2(topCenter.X + offset.X), Snap2(topCenter.Y + offset.Y));
            const float s = 6f;
            DrawLine(center + new Vector2(-s, -s), center + new Vector2(s, s), crimson, 3.0f);
            DrawLine(center + new Vector2(s, -s), center + new Vector2(-s, s), crimson, 3.0f);
            DrawPixelSquare(center, 2f, pink);
        }

        // 4 = 信号枪暴击标记（2px 对齐橙金像素准星：4 向刻度 + 4 角像素 + 2×2 白芯）
        if (hasFlare)
        {
            var flareOffset = hasWeakness
                ? new Vector2(-16f, 0f)
                : (hasShadow ? new Vector2(-16f, 0f) : Vector2.Zero);
            var center = new Vector2(Snap2(topCenter.X + flareOffset.X), Snap2(topCenter.Y + flareOffset.Y));
            var orangeGold = new Color("fb923c");
            var brightGold = new Color("fbbf24");
            var coreWhite = new Color("fff7ed");

            // 4 向主刻度 (4×2 / 2×4)
            DrawRect(new Rect2(center.X - 8f, center.Y - 1f, 4f, 2f), brightGold);
            DrawRect(new Rect2(center.X + 4f, center.Y - 1f, 4f, 2f), brightGold);
            DrawRect(new Rect2(center.X - 1f, center.Y - 8f, 2f, 4f), brightGold);
            DrawRect(new Rect2(center.X - 1f, center.Y + 4f, 2f, 4f), brightGold);

            // 4 角锁定像素 (2×2)
            DrawPixelSquare(center + new Vector2(-6f, -6f), 2f, orangeGold);
            DrawPixelSquare(center + new Vector2(6f, -6f), 2f, orangeGold);
            DrawPixelSquare(center + new Vector2(-6f, 6f), 2f, orangeGold);
            DrawPixelSquare(center + new Vector2(6f, 6f), 2f, orangeGold);

            // 亮白核心像素
            DrawPixelSquare(center, 2f, coreWhite);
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
        _walkAnimTime = 0f;
        _idleAnimTime = 0f;
        _directionCol = 0;
        _flipH = false;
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
        _walkAnimTime = 0f;
        _idleAnimTime = 0f;
        _directionCol = 0;
        _flipH = false;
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

        if (Alive && CurrentHp > 0 && !IsInvulnerable)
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
