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

/// <summary>
/// 投射物实体视图（实现 <see cref="IBattleEntityView"/>）。
/// 按服务端 config_id 区分玩家武器弹道（含 7 反弹等离子球、8 制式手枪弹、9 元素法球、10 加特林密集弹等）、远程怪火球与 Boss 弹幕，
/// 并支持 C5/D1 子弹多交互物增幅位掩码视觉（单色烈焰/奥术/雷电/弹反 + 火奥联动/火雷复合/奥雷/三元）与世界坐标渐变拖尾。
/// </summary>
public partial class BattleProjectileView : Node2D, IBattleEntityView, IPoolable
{
    public Node2D Node => this;
    public uint ConfigId { get; private set; }
    public ProjectileEnhanceKind Enhancement { get; private set; } = ProjectileEnhanceKind.ProjEnhanceNone;
    public uint EnhanceFlags { get; private set; }
    public ProjectileVisualStyle VisualStyle { get; private set; } = ProjectileVisualStyle.None;
    public Color CoreColor => _coreColor;

    private Color _baseCoreColor = new("fff4a3");
    private Color _baseGlowColor = new("ff9f43", 0.45f);
    private Color _coreColor = new("fff4a3");
    private Color _glowColor = new("ff9f43", 0.45f);
    private Color? _secondaryTrailColor;
    private float _radius = 4.5f;
    private float _lengthScale = 3.2f;
    private bool _elongated = true;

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

    private Line2D? _trail;
    private const int MaxTrailPoints = 8;
    private readonly Vector2[] _trailRing = new Vector2[MaxTrailPoints];
    private readonly Vector2[][] _trailScratchByLen = CreateTrailScratchBuffers();
    private int _trailHead;
    private int _trailCount;
    private bool _hasPosition;
    private float _pulseTime;
    private float _spinAngle;

    private static Vector2[][] CreateTrailScratchBuffers()
    {
        var buffers = new Vector2[MaxTrailPoints + 1][];
        buffers[0] = Array.Empty<Vector2>();
        for (var i = 1; i <= MaxTrailPoints; i++)
            buffers[i] = new Vector2[i];
        return buffers;
    }

    private void ClearTrailPoints()
    {
        _trailHead = 0;
        _trailCount = 0;
    }

    public override void _Ready()
    {
        EnsureTrail();
    }

    public void OnSpawn()
    {
        Visible = true;
        _hasPosition = false;
        _pulseTime = 0f;
        _spinAngle = 0f;
        ClearTrailPoints();
        Enhancement = ProjectileEnhanceKind.ProjEnhanceNone;
        EnhanceFlags = 0u;
        VisualStyle = ProjectileVisualStyle.None;
        _secondaryTrailColor = null;
        Rotation = 0f;
        if (_trail != null)
        {
            _trail.Points = Array.Empty<Vector2>();
            _trail.Visible = true;
        }
    }

    public void OnDespawn()
    {
        ClearTrailPoints();
        _hasPosition = false;
        _spinAngle = 0f;
        Visible = false;
        if (_trail != null)
        {
            _trail.Points = Array.Empty<Vector2>();
            _trail.Visible = false;
        }
    }

    public void Configure(uint configId)
    {
        ConfigId = configId;
        var proj = GameCatalog.GetProjectile(configId);
        _radius = proj.VisualRadiusPx;
        _baseCoreColor = new Color(proj.CoreColorHex);
        var glow = new Color(proj.GlowColorHex);
        _baseGlowColor = new Color(glow.R, glow.G, glow.B, proj.IsExplosiveVfx ? 0.6f : 0.55f);
        _coreColor = _baseCoreColor;
        _glowColor = _baseGlowColor;
        _secondaryTrailColor = null;
        Enhancement = ProjectileEnhanceKind.ProjEnhanceNone;
        EnhanceFlags = 0u;
        VisualStyle = ProjectileVisualStyle.None;
        _elongated = proj.Elongated;
        _lengthScale = proj.LengthScale;

        ClearTrailPoints();
        _hasPosition = false;
        _spinAngle = 0f;
        if (_trail != null)
            _trail.Points = Array.Empty<Vector2>();
        ConfigureTrailAppearance();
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
        _secondaryTrailColor = null;

        switch (style)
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
                // 烈焰×棱镜联动弹：炽金橙 + 奥术紫双色强化外观与拖尾
                _coreColor = new Color("fef08a");
                _glowColor = new Color("fb923c", 0.92f);
                _secondaryTrailColor = new Color("a855f7", 0.88f);
                break;
            case ProjectileVisualStyle.FlameThunder:
                // 火焰+雷电复合：橙青双色电火外观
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
                _coreColor = _baseCoreColor;
                _glowColor = _baseGlowColor;
                break;
        }

        ConfigureTrailAppearance();
        QueueRedraw();
    }

    public void ApplyWorldState(Vector2 godotPosition, float facingRadians, bool moving, bool alive)
    {
        if (godotPosition.IsFinite())
        {
            if (!_hasPosition || GlobalPosition.DistanceSquaredTo(godotPosition) > 120f * 120f)
                ClearTrailPoints();
            GlobalPosition = godotPosition;
            _hasPosition = true;
            if (ConfigId != 21u)
                RecordTrailPoint(godotPosition);
        }
        if (float.IsFinite(facingRadians))
            Rotation = ConfigId is 20u or 21u ? 0f : facingRadians;
        Visible = alive;
        if (_trail != null)
            _trail.Visible = alive && ConfigId != 21u;
    }

    public override void _Process(double delta)
    {
        var dt = (float)Math.Clamp(delta, 0.0, 0.1);
        _pulseTime += dt * 14f;
        if (ConfigId == 20u)
            _spinAngle = (_spinAngle + dt * 24f) % Mathf.Tau;
        if (!Visible)
            return;
        if (_hasPosition && ConfigId != 21u)
            RecordTrailPoint(GlobalPosition);
        QueueRedraw();
    }

    private void EnsureTrail()
    {
        if (_trail != null)
            return;

        _trail = new Line2D
        {
            TopLevel = true,
            BeginCapMode = Line2D.LineCapMode.Round,
            EndCapMode = Line2D.LineCapMode.Round,
            JointMode = Line2D.LineJointMode.Round,
            ShowBehindParent = true,
        };
        var curve = new Curve();
        curve.AddPoint(new Vector2(0f, 0.05f));
        curve.AddPoint(new Vector2(1f, 1.0f));
        _trail.WidthCurve = curve;
        AddChild(_trail);
        ConfigureTrailAppearance();
    }

    private void ConfigureTrailAppearance()
    {
        if (_trail == null)
            return;

        var isComposite = _secondaryTrailColor.HasValue;
        _trail.Width = Math.Max(2.5f, _radius * (isComposite ? 1.85f : 1.45f));
        var grad = new Gradient();
        if (_secondaryTrailColor is { } sec)
        {
            grad.SetColor(0, new Color(sec.R, sec.G, sec.B, 0f));
            grad.AddPoint(0.45f, new Color(sec.R, sec.G, sec.B, 0.72f));
            grad.SetColor(1, new Color(_glowColor.R, _glowColor.G, _glowColor.B, 0.88f));
        }
        else
        {
            grad.SetColor(0, new Color(_glowColor.R, _glowColor.G, _glowColor.B, 0f));
            grad.SetColor(1, new Color(_coreColor.R, _coreColor.G, _coreColor.B, 0.72f));
        }
        _trail.Gradient = grad;
    }

    private void RecordTrailPoint(Vector2 worldPos)
    {
        EnsureTrail();
        if (_trail == null)
            return;

        if (_trailCount < MaxTrailPoints)
        {
            _trailRing[(_trailHead + _trailCount) % MaxTrailPoints] = worldPos;
            _trailCount++;
        }
        else
        {
            _trailRing[_trailHead] = worldPos;
            _trailHead = (_trailHead + 1) % MaxTrailPoints;
        }

        var buffer = _trailScratchByLen[_trailCount];
        for (var i = 0; i < _trailCount; i++)
            buffer[i] = _trailRing[(_trailHead + i) % MaxTrailPoints];

        _trail.Points = buffer;
    }

    public override void _Draw()
    {
        var pulse = 1.0f + 0.12f * MathF.Sin(_pulseTime);
        switch (ConfigId)
        {
            case 7u: // 反弹等离子球：高亮双环能量球
            {
                var r = MathF.Max(5.2f, _radius * 1.15f);
                DrawCircle(Vector2.Zero, r * 2.1f * pulse, new Color(_glowColor.R, _glowColor.G, _glowColor.B, 0.42f));
                DrawArc(Vector2.Zero, r * 1.45f * pulse, _pulseTime * 0.4f, _pulseTime * 0.4f + Mathf.Tau, 16,
                    new Color("e0f2fe", 0.85f), 1.8f);
                DrawCircle(Vector2.Zero, r, _coreColor);
                DrawCircle(Vector2.Zero, r * 0.52f, Colors.White);
                break;
            }
            case 8u: // 制式手枪弹：紧凑清晰铜黄弹头
            {
                var halfLen = MathF.Max(5.0f, _radius * 2.2f);
                var halfW = MathF.Max(2.0f, _radius * 0.55f);
                DrawRect(new Rect2(-halfLen * 1.15f, -halfW * 1.45f, halfLen * 2.3f, halfW * 2.9f), _glowColor);
                DrawRect(new Rect2(-halfLen, -halfW, halfLen * 2f, halfW * 2f), _coreColor);
                DrawRect(new Rect2(-halfLen * 0.35f, -halfW * 0.5f, halfLen * 1.1f, halfW), Colors.White);
                break;
            }
            case 9u: // 元素/奥术法球：紫青辉光法球 + 环绕微粒
            {
                var r = MathF.Max(5.4f, _radius * 1.2f);
                DrawCircle(Vector2.Zero, r * 2.0f * pulse, _glowColor);
                DrawCircle(Vector2.Zero, r * 0.95f, _coreColor);
                var orbA = new Vector2(MathF.Cos(_pulseTime * 0.55f), MathF.Sin(_pulseTime * 0.55f)) * (r * 1.1f);
                var orbB = -orbA;
                DrawCircle(orbA, 1.8f, Colors.White);
                DrawCircle(orbB, 1.5f, new Color("f0abfc"));
                DrawCircle(Vector2.Zero, r * 0.42f, Colors.White);
                break;
            }
            case 10u: // 加特林密集弹：高对比细长亮线弹
            {
                var halfLen = MathF.Max(7.0f, _radius * 3.4f);
                var halfW = MathF.Max(1.6f, _radius * 0.42f);
                DrawRect(new Rect2(-halfLen * 1.1f, -halfW * 1.4f, halfLen * 2.2f, halfW * 2.8f), _glowColor);
                DrawRect(new Rect2(-halfLen, -halfW, halfLen * 2f, halfW * 2f), _coreColor);
                DrawRect(new Rect2(-halfLen * 0.5f, -halfW * 0.45f, halfLen * 1.2f, halfW * 0.9f), Colors.White);
                break;
            }
            case 17u: // 复合长弓箭矢：细长金白羽箭
            {
                var halfLen = MathF.Max(8.5f, _radius * 3.2f);
                DrawLine(new Vector2(-halfLen, 0f), new Vector2(halfLen, 0f), _glowColor, 3.2f);
                DrawLine(new Vector2(-halfLen + 1f, 0f), new Vector2(halfLen, 0f), _coreColor, 1.8f);
                DrawColoredPolygon(new[]
                {
                    new Vector2(halfLen + 3f, 0f),
                    new Vector2(halfLen - 3f, -3.2f),
                    new Vector2(halfLen - 3f, 3.2f),
                }, Colors.White);
                DrawLine(new Vector2(-halfLen, 0f), new Vector2(-halfLen - 3f, -2.8f), _coreColor, 1.4f);
                DrawLine(new Vector2(-halfLen, 0f), new Vector2(-halfLen - 3f, 2.8f), _coreColor, 1.4f);
                break;
            }
            case 19u: // 凛冬喷射器寒霜粒子：冰蓝菱形雪晶
            {
                var r = MathF.Max(5.2f, _radius * 1.3f) * pulse;
                DrawCircle(Vector2.Zero, r * 1.55f, new Color(_glowColor.R, _glowColor.G, _glowColor.B, 0.35f));
                DrawColoredPolygon(new[]
                {
                    new Vector2(0f, -r),
                    new Vector2(r * 0.85f, 0f),
                    new Vector2(0f, r),
                    new Vector2(-r * 0.85f, 0f),
                }, _coreColor);
                DrawCircle(Vector2.Zero, r * 0.38f, Colors.White);
                break;
            }
            case 20u: // 回旋飞刃：高速旋转双刃月牙飞轮
            {
                var r = MathF.Max(8.2f, _radius * 1.65f);
                DrawArc(Vector2.Zero, r * 1.25f, 0f, Mathf.Tau, 18, new Color(_glowColor.R, _glowColor.G, _glowColor.B, 0.42f), 2.2f);
                for (var blade = 0; blade < 2; blade++)
                {
                    var baseAng = _spinAngle + blade * MathF.PI;
                    DrawArc(Vector2.Zero, r, baseAng - 0.85f, baseAng + 0.85f, 10, _coreColor, 3.6f);
                    DrawArc(Vector2.Zero, r * 0.92f, baseAng - 0.65f, baseAng + 0.65f, 8, Colors.White, 1.5f);
                    var tip = Vector2.FromAngle(baseAng + 0.85f) * r;
                    DrawCircle(tip, 2.0f, Colors.White);
                }
                DrawCircle(Vector2.Zero, 3.0f, new Color("1e293b"));
                DrawCircle(Vector2.Zero, 1.8f, _coreColor);
                break;
            }
            case 21u: // 感应毒雷：深铁圆壳 + 绿光闪烁中心灯 + 脉动感应圈
            {
                var blink = 0.5f + 0.5f * MathF.Sin(_pulseTime * 1.35f);
                var sensorR = 17.5f + 3.0f * blink;
                var green = new Color("4ade80");
                var acid = new Color("a3e635");

                // 绿色感应圈（虚线圆弧 + 柔和底填充）
                DrawCircle(Vector2.Zero, sensorR, new Color(green.R, green.G, green.B, 0.10f + 0.10f * blink));
                const int dashes = 10;
                for (var i = 0; i < dashes; i++)
                {
                    var a0 = _pulseTime * 0.08f + i * (Mathf.Tau / dashes);
                    var a1 = a0 + (Mathf.Tau / dashes) * 0.55f;
                    DrawArc(Vector2.Zero, sensorR, a0, a1, 3, new Color(acid.R, acid.G, acid.B, 0.55f + 0.40f * blink), 1.8f);
                }

                // 地雷壳体与闪烁绿灯
                var bodyR = MathF.Max(6.2f, _radius * 1.15f);
                DrawCircle(Vector2.Zero, bodyR + 1.2f, new Color("14161f"));
                DrawCircle(Vector2.Zero, bodyR, new Color("334155"));
                DrawArc(Vector2.Zero, bodyR * 0.72f, 0f, Mathf.Tau, 12, new Color("65a30d"), 1.4f);
                DrawCircle(Vector2.Zero, 2.6f + 0.8f * blink, blink > 0.55f ? new Color("dcfce7") : green);
                break;
            }
            case 22u: // 圣光医疗弹：翠绿圣光十字弹
            {
                var r = MathF.Max(5.8f, _radius * 1.25f) * pulse;
                DrawCircle(Vector2.Zero, r * 1.65f, new Color("4ade80", 0.38f));
                DrawRect(new Rect2(-r * 0.35f, -r, r * 0.70f, r * 2f), new Color("a7f3d0"));
                DrawRect(new Rect2(-r, -r * 0.35f, r * 2f, r * 0.70f), new Color("a7f3d0"));
                DrawCircle(Vector2.Zero, r * 0.38f, Colors.White);
                break;
            }
            case 23u: // 引力牵引球：深紫坍缩黑洞球
            {
                var r = MathF.Max(6.4f, _radius * 1.3f) * pulse;
                DrawCircle(Vector2.Zero, r * 2.0f, new Color("7c3aed", 0.35f));
                DrawArc(Vector2.Zero, r * 1.45f, _pulseTime * 0.5f, _pulseTime * 0.5f + Mathf.Tau, 16, new Color("c084fc", 0.90f), 1.9f);
                DrawCircle(Vector2.Zero, r * 0.85f, new Color("1e1b4b"));
                DrawArc(Vector2.Zero, r * 0.85f, 0f, Mathf.Tau, 14, new Color("e879f9"), 1.6f);
                break;
            }
            case 24u: // 信号枪信号弹：炽亮橙金拖尾弹
            {
                var r = MathF.Max(5.4f, _radius * 1.2f) * pulse;
                DrawCircle(Vector2.Zero, r * 2.0f, new Color("fb923c", 0.48f));
                DrawCircle(Vector2.Zero, r, new Color("fbbf24"));
                DrawCircle(Vector2.Zero, r * 0.52f, Colors.White);
                break;
            }
            default:
            {
                if (_elongated)
                {
                    var halfLen = _radius * _lengthScale * 0.5f;
                    var halfWidth = _radius * 0.6f;
                    DrawRect(new Rect2(-halfLen * 1.2f, -halfWidth * 1.65f * pulse, halfLen * 2.4f, halfWidth * 3.3f * pulse), _glowColor);
                    DrawRect(new Rect2(-halfLen, -halfWidth, halfLen * 2f, halfWidth * 2f), _coreColor);
                    DrawRect(new Rect2(-halfLen * 0.6f, -halfWidth * 0.45f, halfLen * 1.2f, halfWidth * 0.9f), Colors.White);
                }
                else
                {
                    DrawCircle(Vector2.Zero, _radius * 1.9f * pulse, _glowColor);
                    DrawCircle(Vector2.Zero, _radius, _coreColor);
                    DrawCircle(Vector2.Zero, _radius * 0.48f, Colors.White);
                }
                break;
            }
        }

        DrawEnhancementOverlay(pulse);
    }

    private void DrawEnhancementOverlay(float pulse)
    {
        switch (VisualStyle)
        {
            case ProjectileVisualStyle.Flame:
                DrawArc(Vector2.Zero, MathF.Max(6.5f, _radius * 1.65f) * pulse, 0f, Mathf.Tau, 14,
                    new Color("fb923c", 0.88f), 2.0f);
                DrawRect(new Rect2(-_radius * 2.2f, -2.5f, _radius * 1.4f, 5f), new Color("ef4444", 0.85f));
                break;
            case ProjectileVisualStyle.Arcane:
                DrawArc(Vector2.Zero, MathF.Max(7.0f, _radius * 1.8f) * pulse, _pulseTime * 0.6f, _pulseTime * 0.6f + Mathf.Tau, 12,
                    new Color("e879f9", 0.90f), 1.8f);
                var p = new Vector2(MathF.Cos(_pulseTime), MathF.Sin(_pulseTime)) * (_radius * 1.8f);
                DrawCircle(p, 2.0f, new Color("f5d0fe"));
                DrawCircle(-p, 2.0f, new Color("c084fc"));
                break;
            case ProjectileVisualStyle.Thunder:
                var tr = MathF.Max(7.5f, _radius * 1.9f) * pulse;
                DrawArc(Vector2.Zero, tr, 0f, Mathf.Tau, 16, new Color("38bdf8", 0.92f), 2.0f);
                DrawLine(new Vector2(-tr, -3f), new Vector2(0f, 3f), new Color("fde047", 0.95f), 1.6f);
                DrawLine(new Vector2(0f, 3f), new Vector2(tr, -3f), new Color("fde047", 0.95f), 1.6f);
                break;
            case ProjectileVisualStyle.Deflected:
                var dr = MathF.Max(7.0f, _radius * 1.8f) * pulse;
                DrawArc(Vector2.Zero, dr, 0f, Mathf.Tau, 16, new Color("f43f5e", 0.95f), 2.2f);
                DrawCircle(Vector2.Zero, MathF.Max(3.5f, _radius * 0.72f), Colors.White);
                break;
            case ProjectileVisualStyle.FlameArcane:
            {
                // 炽金橙外火环 + 旋转奥术紫内环 + 双色环绕光粒
                var outerR = MathF.Max(8.5f, _radius * 2.15f) * pulse;
                var innerR = MathF.Max(6.0f, _radius * 1.45f);
                DrawArc(Vector2.Zero, outerR, 0f, Mathf.Tau, 18, new Color("fb923c", 0.94f), 2.2f);
                DrawArc(Vector2.Zero, innerR, _pulseTime * 0.7f, _pulseTime * 0.7f + Mathf.Tau, 14,
                    new Color("c084fc", 0.94f), 2.0f);
                DrawRect(new Rect2(-_radius * 2.6f, -3f, _radius * 1.7f, 6f), new Color("f97316", 0.85f));
                var orb = new Vector2(MathF.Cos(_pulseTime * 1.2f), MathF.Sin(_pulseTime * 1.2f)) * outerR;
                DrawCircle(orb, 2.4f, new Color("fef08a"));
                DrawCircle(-orb, 2.4f, new Color("e879f9"));
                break;
            }
            case ProjectileVisualStyle.FlameThunder:
            {
                // 炽橙外环 + 青雷内弧 + 金青锯齿电火
                var r = MathF.Max(8.5f, _radius * 2.1f) * pulse;
                DrawArc(Vector2.Zero, r, 0f, Mathf.Tau, 18, new Color("f97316", 0.92f), 2.2f);
                DrawArc(Vector2.Zero, r * 0.74f, -_pulseTime * 0.8f, -_pulseTime * 0.8f + Mathf.Tau, 14,
                    new Color("38bdf8", 0.94f), 1.9f);
                DrawLine(new Vector2(-r, -3.5f), new Vector2(0f, 3.5f), new Color("7dd3fc", 0.95f), 1.8f);
                DrawLine(new Vector2(0f, 3.5f), new Vector2(r, -3.5f), new Color("fde047", 0.95f), 1.8f);
                break;
            }
            case ProjectileVisualStyle.ArcaneThunder:
            {
                var r = MathF.Max(8.2f, _radius * 2.05f) * pulse;
                DrawArc(Vector2.Zero, r, 0f, Mathf.Tau, 16, new Color("38bdf8", 0.92f), 2.0f);
                DrawArc(Vector2.Zero, r * 0.72f, _pulseTime * 0.8f, _pulseTime * 0.8f + Mathf.Tau, 12,
                    new Color("e879f9", 0.92f), 1.8f);
                DrawLine(new Vector2(-r * 0.9f, -3f), new Vector2(r * 0.9f, 3f), new Color("f5d0fe", 0.92f), 1.5f);
                break;
            }
            case ProjectileVisualStyle.TriElement:
            {
                var r = MathF.Max(9.2f, _radius * 2.3f) * pulse;
                DrawArc(Vector2.Zero, r, 0f, Mathf.Tau, 20, new Color("fb923c", 0.95f), 2.3f);
                DrawArc(Vector2.Zero, r * 0.76f, _pulseTime * 0.9f, _pulseTime * 0.9f + Mathf.Tau, 16,
                    new Color("c084fc", 0.95f), 2.0f);
                DrawLine(new Vector2(-r, -3.5f), new Vector2(0f, 3.5f), new Color("38bdf8", 0.96f), 1.8f);
                DrawLine(new Vector2(0f, 3.5f), new Vector2(r, -3.5f), new Color("fde047", 0.96f), 1.8f);
                var orb = new Vector2(MathF.Cos(_pulseTime * 1.3f), MathF.Sin(_pulseTime * 1.3f)) * r;
                DrawCircle(orb, 2.4f, new Color("fef08a"));
                DrawCircle(-orb, 2.4f, new Color("7dd3fc"));
                break;
            }
        }
    }
}
