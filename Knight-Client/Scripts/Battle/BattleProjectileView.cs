#nullable enable
using System;
using System.Collections.Generic;
using Godot;

namespace SepCore.Battle;

/// <summary>
/// 投射物实体视图（实现 <see cref="IBattleEntityView"/>）。
/// 按服务端 config_id 区分 7 种玩家武器弹道（含狙击高速细长弹、等离子激光弹等）、远程怪火球与 Boss 弹幕，
/// 并附带世界坐标渐变拖尾与脉动光晕。
/// </summary>
public partial class BattleProjectileView : Node2D, IBattleEntityView
{
    public Node2D Node => this;
    public uint ConfigId { get; private set; }
    public Color CoreColor => _coreColor;

    private Color _coreColor = new("fff4a3");
    private Color _glowColor = new("ff9f43", 0.45f);
    private float _radius = 4.5f;
    private float _lengthScale = 3.2f;
    private bool _elongated = true;

    private Line2D? _trail;
    private readonly Queue<Vector2> _trailPoints = new();
    private const int MaxTrailPoints = 8;
    private bool _hasPosition;
    private float _pulseTime;

    public override void _Ready()
    {
        EnsureTrail();
    }

    public void Configure(uint configId)
    {
        ConfigId = configId;
        if (configId >= 1 && configId <= GameCatalog.Weapons.Count)
        {
            var wp = GameCatalog.GetWeapon(configId);
            _radius = wp.ProjectileRadius;
            _coreColor = new Color(wp.CoreColorHex);
            var glow = new Color(wp.GlowColorHex);
            _glowColor = new Color(glow.R, glow.G, glow.B, 0.55f);
            _elongated = wp.Elongated;
            _lengthScale = wp.LengthScale;
        }
        else
        {
            (_radius, _coreColor, _glowColor, _elongated, _lengthScale) = configId switch
            {
                // 11 = 远程怪火球
                11 => (5.5f, new Color("ff595e"), new Color("ff924c", 0.55f), false, 1.0f),
                // 12 = Boss 暗影弹
                12 => (7.5f, new Color("d66bff"), new Color("7b2cbf", 0.6f), false, 1.0f),
                // 13 = 狙击怪高速弹
                13 => (4.0f, new Color("fca5a5"), new Color("ef4444", 0.55f), true, 4.6f),
                _ => (4.5f, new Color("ffffff"), new Color("74b9ff", 0.45f), false, 1.0f),
            };
        }

        _trailPoints.Clear();
        _hasPosition = false;
        ConfigureTrailAppearance();
        QueueRedraw();
    }

    public void ApplyWorldState(Vector2 godotPosition, float facingRadians, bool moving, bool alive)
    {
        if (godotPosition.IsFinite())
        {
            if (!_hasPosition || GlobalPosition.DistanceSquaredTo(godotPosition) > 120f * 120f)
                _trailPoints.Clear();
            GlobalPosition = godotPosition;
            _hasPosition = true;
            RecordTrailPoint(godotPosition);
        }
        if (float.IsFinite(facingRadians))
            Rotation = facingRadians;
        Visible = alive;
        if (_trail != null)
            _trail.Visible = alive;
    }

    public override void _Process(double delta)
    {
        _pulseTime += (float)Math.Clamp(delta, 0.0, 0.1) * 14f;
        if (!Visible)
            return;
        if (_hasPosition)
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
            ZIndex = -1,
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

        _trail.Width = Math.Max(2.5f, _radius * 1.45f);
        var grad = new Gradient();
        grad.SetColor(0, new Color(_glowColor.R, _glowColor.G, _glowColor.B, 0f));
        grad.SetColor(1, new Color(_coreColor.R, _coreColor.G, _coreColor.B, 0.72f));
        _trail.Gradient = grad;
    }

    private void RecordTrailPoint(Vector2 worldPos)
    {
        EnsureTrail();
        if (_trail == null)
            return;

        _trailPoints.Enqueue(worldPos);
        while (_trailPoints.Count > MaxTrailPoints)
            _trailPoints.Dequeue();

        _trail.Points = new List<Vector2>(_trailPoints).ToArray();
    }

    public override void _Draw()
    {
        var pulse = 1.0f + 0.12f * MathF.Sin(_pulseTime);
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
    }
}
