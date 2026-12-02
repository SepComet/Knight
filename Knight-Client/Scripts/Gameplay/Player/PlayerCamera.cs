#nullable enable
using System;
using Godot;

namespace SepCore.Gameplay.Player;

/// <summary>
/// Local view only. Limits are supplied by the room, in Godot pixel coordinates.
/// Supports smooth follow, aim look-ahead, and trauma-based screen shake.
/// </summary>
public partial class PlayerCamera : Camera2D
{
    [Export] public Node2D? Target { get; set; }
    [Export(PropertyHint.Range, "1,30,0.5")] public float FollowSmoothing { get; set; } = 12f;
    [Export(PropertyHint.Range, "0,80,1")] public float LookAheadDistance { get; set; } = 26f;
    [Export(PropertyHint.Range, "1,20,0.5")] public float LookAheadSmoothing { get; set; } = 7f;
    [Export(PropertyHint.Range, "0,30,0.5")] public float MaxShakeOffset { get; set; } = 11f;
    [Export(PropertyHint.Range, "0,0.1,0.005")] public float MaxShakeRollRadians { get; set; } = 0.025f;
    [Export(PropertyHint.Range, "0.5,6,0.1")] public float TraumaDecay { get; set; } = 2.4f;

    private Vector2 _lookAheadOffset;
    private float _trauma;
    private bool _hasTargetPosition;
    private Node2D? _lastTarget;

    public void SetRoomBounds(Rect2 bounds)
    {
        LimitLeft = (int)bounds.Position.X;
        LimitTop = (int)bounds.Position.Y;
        LimitRight = (int)bounds.End.X;
        LimitBottom = (int)bounds.End.Y;
    }

    /// <summary>Adds screen shake trauma in [0, 1].</summary>
    public void AddTrauma(float amount)
    {
        if (!float.IsFinite(amount) || amount <= 0f)
            return;
        _trauma = Math.Clamp(_trauma + amount, 0f, 1f);
    }

    /// <summary>Immediately snaps camera to the current target without smoothing.</summary>
    public void SnapToTarget()
    {
        _lookAheadOffset = Vector2.Zero;
        if (IsInstanceValid(Target))
        {
            GlobalPosition = Target.GlobalPosition;
            _hasTargetPosition = true;
        }
    }

    public override void _Process(double delta)
    {
        var dt = (float)Math.Clamp(delta, 0.0, 0.1);

        if (IsInstanceValid(Target))
        {
            if (_lastTarget != Target)
            {
                _lastTarget = Target;
                _hasTargetPosition = false;
            }

            var desiredLookAhead = Vector2.Zero;
            if (Target is PlayerMotor motor && motor.Alive && float.IsFinite(motor.FacingRadians))
                desiredLookAhead = Vector2.FromAngle(motor.FacingRadians) * LookAheadDistance;

            var lookAheadAlpha = 1f - MathF.Exp(-LookAheadSmoothing * dt);
            _lookAheadOffset = _lookAheadOffset.Lerp(desiredLookAhead, lookAheadAlpha);

            var desiredPos = Target.GlobalPosition + _lookAheadOffset;
            if (!_hasTargetPosition || GlobalPosition.DistanceSquaredTo(desiredPos) > 220f * 220f)
            {
                GlobalPosition = desiredPos;
                _hasTargetPosition = true;
            }
            else
            {
                var followAlpha = 1f - MathF.Exp(-FollowSmoothing * dt);
                GlobalPosition = GlobalPosition.Lerp(desiredPos, followAlpha);
            }
        }
        else
        {
            _lastTarget = null;
            _hasTargetPosition = false;
        }

        UpdateShake(dt);
    }

    private void UpdateShake(float dt)
    {
        if (_trauma <= 0f)
        {
            if (!Offset.IsZeroApprox())
                Offset = Vector2.Zero;
            if (!Mathf.IsZeroApprox(Rotation))
                Rotation = 0f;
            return;
        }

        _trauma = Math.Max(0f, _trauma - TraumaDecay * dt);
        var shake = _trauma * _trauma;
        Offset = new Vector2(
            (float)GD.RandRange(-1.0, 1.0) * MaxShakeOffset * shake,
            (float)GD.RandRange(-1.0, 1.0) * MaxShakeOffset * shake
        );
        Rotation = (float)GD.RandRange(-1.0, 1.0) * MaxShakeRollRadians * shake;
    }
}
