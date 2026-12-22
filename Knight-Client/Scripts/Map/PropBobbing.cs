#nullable enable
using System;
using Godot;

namespace SepCore.Map;

/// <summary>
/// 场景装饰纯视觉待机动画（呼吸缩放、上下轻浮、轻微摇摆、透明脉冲与可选 Sprite2D 帧动画）。
/// 仅影响表现层，不改动碰撞或导航。
/// </summary>
public partial class PropBobbing : Node2D
{
    [Export] public float AmplitudeY { get; set; }
    [Export] public float Frequency { get; set; } = 2.6f;
    [Export] public float ScaleBreath { get; set; } = 0.03f;
    [Export] public float RotationSwayRadians { get; set; }
    [Export] public float AlphaPulse { get; set; }
    [Export] public float PhaseOffset { get; set; }
    [Export] public bool RandomizePhaseOnReady { get; set; } = true;

    [Export] public Sprite2D? TargetSprite { get; set; }
    [Export] public bool SpriteFrameAnimate { get; set; }
    [Export] public int AnimStartFrame { get; set; }
    [Export] public int AnimFrameCount { get; set; } = 1;
    [Export] public float AnimFps { get; set; } = 4f;

    private Vector2 _basePosition;
    private Vector2 _baseScale;
    private float _baseRotation;
    private Color _baseModulate;
    private float _time;

    public override void _Ready()
    {
        _basePosition = Position;
        _baseScale = Scale;
        _baseRotation = Rotation;
        _baseModulate = Modulate;
        _time = PhaseOffset;
        if (RandomizePhaseOnReady)
            _time += GD.Randf() * Mathf.Tau;
    }

    public override void _Process(double delta)
    {
        var dt = (float)Math.Clamp(delta, 0.0, 0.1);
        _time += dt;

        var phase = _time * Frequency;
        var wave = MathF.Sin(phase);

        if (AmplitudeY != 0f)
            Position = new Vector2(_basePosition.X, _basePosition.Y + wave * AmplitudeY);

        if (ScaleBreath != 0f)
        {
            var sx = 1f - wave * ScaleBreath * 0.55f;
            var sy = 1f + wave * ScaleBreath;
            Scale = new Vector2(_baseScale.X * sx, _baseScale.Y * sy);
        }

        if (RotationSwayRadians != 0f)
            Rotation = _baseRotation + MathF.Cos(phase * 0.85f) * RotationSwayRadians;

        if (AlphaPulse != 0f)
        {
            var alpha = Math.Clamp(_baseModulate.A + wave * AlphaPulse, 0.05f, 1f);
            Modulate = new Color(_baseModulate.R, _baseModulate.G, _baseModulate.B, alpha);
        }

        if (SpriteFrameAnimate && TargetSprite != null && AnimFrameCount > 1 && AnimFps > 0f)
        {
            var totalFrames = Math.Max(1, TargetSprite.Hframes * TargetSprite.Vframes);
            var offset = (int)MathF.Floor(_time * AnimFps) % AnimFrameCount;
            TargetSprite.Frame = Math.Clamp(AnimStartFrame + offset, 0, totalFrames - 1);
        }
    }
}
