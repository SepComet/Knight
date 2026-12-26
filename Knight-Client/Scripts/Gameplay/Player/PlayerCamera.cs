#nullable enable
using System;
using Godot;

namespace SepCore.Gameplay.Player;

/// <summary>
/// Local view only. Limits are supplied by the room, in Godot pixel coordinates.
/// Supports smooth follow, deadzoned mouse/aim look-ahead, soft room-bounds clamping,
/// and smooth trauma-based screen shake.
/// </summary>
public partial class PlayerCamera : Camera2D
{
    [Export] public Node2D? Target { get; set; }
    [Export(PropertyHint.Range, "1,30,0.5")] public float FollowSmoothing { get; set; } = 8.5f;
    [Export(PropertyHint.Range, "0,80,1")] public float LookAheadDistance { get; set; } = 20f;
    [Export(PropertyHint.Range, "1,20,0.5")] public float LookAheadSmoothing { get; set; } = 6f;
    [Export(PropertyHint.Range, "0,120,1")] public float MouseLookAheadDeadzone { get; set; } = 24f;
    [Export(PropertyHint.Range, "40,400,2")] public float MouseLookAheadMaxRange { get; set; } = 180f;
    [Export(PropertyHint.Range, "0,30,0.5")] public float MaxShakeOffset { get; set; } = 11f;
    [Export(PropertyHint.Range, "0,0.1,0.005")] public float MaxShakeRollRadians { get; set; } = 0.025f;
    [Export(PropertyHint.Range, "0.5,6,0.1")] public float TraumaDecay { get; set; } = 2.4f;
    [Export(PropertyHint.Range, "0,0.3,0.01")] public float MaxZoomPunch { get; set; } = 0.16f;

    /// <summary>为 true 时由宿主（如 BattleWorld）在实体插值完成后显式调用 <see cref="StepFollow"/>，彻底消除跨节点帧序延迟。</summary>
    public bool ManualUpdate { get; set; }

    /// <summary>桌面键鼠模式使用带死区的鼠标距离前瞻；移动端触控模式按移动/朝向温和前瞻。</summary>
    public bool UseMouseLookAhead { get; set; } = true;

    private Vector2 _lookAheadOffset;
    private Vector2 _baseZoom = new(1.5f, 1.5f);
    private float _zoomPunch;
    private float _zoomPunchDecay = 5.5f;
    private float _trauma;
    private float _shakeTime;
    private bool _hasTargetPosition;
    private Node2D? _lastTarget;
    private Rect2 _roomBounds;
    private bool _hasRoomBounds;

    public override void _Ready()
    {
        // 非手动驱动场景（如 PlayerSandbox）下确保在角色更新之后执行，避免 1 帧滞后。
        ProcessPriority = 10;
        _baseZoom = Zoom.X > 0.01f && Zoom.Y > 0.01f ? Zoom : new Vector2(1.5f, 1.5f);
    }

    public const int UnboundedLimit = 10_000_000;

    public readonly record struct CameraLimits(int Left, int Top, int Right, int Bottom);

    public void SetRoomBounds(Rect2 bounds)
    {
        _roomBounds = bounds;
        _hasRoomBounds = bounds.Size.X > 0f && bounds.Size.Y > 0f;
        if (_hasRoomBounds && TryGetHalfView(out var halfView))
            ApplyEffectiveLimits(halfView);
        else
            ApplyLimits(new CameraLimits(-UnboundedLimit, -UnboundedLimit, UnboundedLimit, UnboundedLimit));
    }

    /// <summary>Adds screen shake trauma in [0, 1].</summary>
    public void AddTrauma(float amount)
    {
        if (!float.IsFinite(amount) || amount <= 0f)
            return;
        _trauma = Math.Clamp(_trauma + amount, 0f, 1f);
    }

    /// <summary>Triggers a transient additive zoom punch that decays exponentially back to base zoom.</summary>
    public void AddZoomPunch(float amount, float decayRate = 5.5f)
    {
        if (!float.IsFinite(amount) || amount <= 0f)
            return;
        _zoomPunch = Math.Clamp(MathF.Max(_zoomPunch, amount), 0f, MaxZoomPunch);
        _zoomPunchDecay = float.IsFinite(decayRate) && decayRate > 0.2f ? decayRate : 5.5f;
    }

    /// <summary>Pure decay step for zoom punch (unit-testable).</summary>
    public static float StepZoomPunch(float currentPunch, float decayRate, float dt)
    {
        if (!float.IsFinite(currentPunch) || currentPunch <= 0.0005f)
            return 0f;
        var safeDecay = float.IsFinite(decayRate) && decayRate > 0.2f ? decayRate : 5.5f;
        var safeDt = float.IsFinite(dt) ? Math.Clamp(dt, 0f, 0.1f) : 0f;
        var next = currentPunch * MathF.Exp(-safeDecay * safeDt);
        return next <= 0.0008f ? 0f : next;
    }

    /// <summary>Immediately snaps camera to the current target without smoothing.</summary>
    public void SnapToTarget()
    {
        _lookAheadOffset = Vector2.Zero;
        _zoomPunch = 0f;
        Zoom = _baseZoom;
        if (IsInstanceValid(Target))
        {
            _lastTarget = Target;
            GlobalPosition = ClampToRoomBounds(Target.GlobalPosition);
            _hasTargetPosition = true;
            ResetSmoothing();
            ForceUpdateScroll();
        }
    }

    /// <summary>Immediately snaps camera to an arbitrary world position within room bounds.</summary>
    public void SnapToPosition(Vector2 worldPos)
    {
        _lookAheadOffset = Vector2.Zero;
        _zoomPunch = 0f;
        Zoom = _baseZoom;
        GlobalPosition = ClampToRoomBounds(worldPos);
        _hasTargetPosition = true;
        ResetSmoothing();
        ForceUpdateScroll();
    }

    /// <summary>
    /// 计算桌面鼠标前瞻偏移：角色周围 deadzone 内归零，超出后按 smoothstep 柔和增至 maxDistance，
    /// 避免鼠标掠过角色中心时相机瞬间反向猛甩。
    /// </summary>
    public static Vector2 ComputeMouseLookAhead(Vector2 cursorOffset, float deadzone, float maxRange, float maxDistance)
    {
        if (!cursorOffset.IsFinite() || !float.IsFinite(maxDistance) || maxDistance <= 0f)
            return Vector2.Zero;

        var dist = cursorOffset.Length();
        var safeDeadzone = float.IsFinite(deadzone) && deadzone > 0f ? deadzone : 0f;
        if (dist <= safeDeadzone || dist <= 1e-4f)
            return Vector2.Zero;

        var safeMaxRange = float.IsFinite(maxRange) && maxRange > safeDeadzone + 1f
            ? maxRange
            : safeDeadzone + 1f;
        var t = Math.Clamp((dist - safeDeadzone) / (safeMaxRange - safeDeadzone), 0f, 1f);
        var smooth = t * t * (3f - 2f * t);
        return (cursorOffset / dist) * (maxDistance * smooth);
    }

    /// <summary>
    /// 计算应写入 Godot 原生 Limit* 的有效范围：
    /// 当房间某轴不大于视口世界尺寸时解除该轴原生限制（设为 ±UnboundedLimit），
    /// 避免 Godot 原生 Limit 在小房间场景下将镜头钉向左上角，交由 <see cref="ClampPositionToBounds"/> 居中。
    /// </summary>
    public static CameraLimits ComputeEffectiveLimits(Rect2 roomBounds, Vector2 halfView)
    {
        if (roomBounds.Size.X <= 0f || roomBounds.Size.Y <= 0f)
            return new CameraLimits(-UnboundedLimit, -UnboundedLimit, UnboundedLimit, UnboundedLimit);

        var viewWidth = halfView.X * 2f;
        var viewHeight = halfView.Y * 2f;

        int left, right;
        if (float.IsFinite(viewWidth) && viewWidth > 0f && roomBounds.Size.X > viewWidth)
        {
            left = (int)MathF.Floor(roomBounds.Position.X);
            right = (int)MathF.Ceiling(roomBounds.End.X);
        }
        else
        {
            left = -UnboundedLimit;
            right = UnboundedLimit;
        }

        int top, bottom;
        if (float.IsFinite(viewHeight) && viewHeight > 0f && roomBounds.Size.Y > viewHeight)
        {
            top = (int)MathF.Floor(roomBounds.Position.Y);
            bottom = (int)MathF.Ceiling(roomBounds.End.Y);
        }
        else
        {
            top = -UnboundedLimit;
            bottom = UnboundedLimit;
        }

        return new CameraLimits(left, top, right, bottom);
    }

    /// <summary>将期望镜头中心约束在房间可视范围内，使相机贴近墙边时平滑减速且不向墙外空漂。</summary>
    public static Vector2 ClampPositionToBounds(Vector2 pos, Rect2 roomBounds, Vector2 halfView)
    {
        if (!pos.IsFinite() || roomBounds.Size.X <= 0f || roomBounds.Size.Y <= 0f)
            return pos;

        var minX = roomBounds.Position.X + halfView.X;
        var maxX = roomBounds.End.X - halfView.X;
        var minY = roomBounds.Position.Y + halfView.Y;
        var maxY = roomBounds.End.Y - halfView.Y;

        var x = minX <= maxX ? Math.Clamp(pos.X, minX, maxX) : roomBounds.GetCenter().X;
        var y = minY <= maxY ? Math.Clamp(pos.Y, minY, maxY) : roomBounds.GetCenter().Y;
        return new Vector2(x, y);
    }

    public override void _Process(double delta)
    {
        if (ManualUpdate)
            return;
        StepFollow((float)Math.Clamp(delta, 0.0, 0.1));
    }

    /// <summary>推进本帧相机跟随与震屏，并立即同步视口 CanvasTransform 供同帧 UI/头顶名牌投影。</summary>
    public void StepFollow(float deltaSeconds)
    {
        var dt = float.IsFinite(deltaSeconds) ? Math.Clamp(deltaSeconds, 0f, 0.1f) : 0f;

        if (IsInstanceValid(Target))
        {
            if (_lastTarget != Target)
            {
                _lastTarget = Target;
                _hasTargetPosition = false;
            }

            var desiredLookAhead = ComputeDesiredLookAhead();
            var lookAheadAlpha = dt > 0f ? 1f - MathF.Exp(-LookAheadSmoothing * dt) : 1f;
            _lookAheadOffset = _lookAheadOffset.Lerp(desiredLookAhead, lookAheadAlpha);

            var desiredPos = ClampToRoomBounds(Target.GlobalPosition + _lookAheadOffset);
            if (!_hasTargetPosition || GlobalPosition.DistanceSquaredTo(desiredPos) > 220f * 220f)
            {
                GlobalPosition = desiredPos;
                _hasTargetPosition = true;
            }
            else if (dt > 0f)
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
        _zoomPunch = StepZoomPunch(_zoomPunch, _zoomPunchDecay, dt);
        var desiredZoom = _zoomPunch > 0f ? _baseZoom * (1f + _zoomPunch) : _baseZoom;
        if (Zoom != desiredZoom)
            Zoom = desiredZoom;
        ForceUpdateScroll();
    }

    private Vector2 ComputeDesiredLookAhead()
    {
        if (Target is not PlayerMotor motor || !motor.Alive)
            return Vector2.Zero;

        if (UseMouseLookAhead)
        {
            var cursorOffset = GetGlobalMousePosition() - motor.GlobalPosition;
            return ComputeMouseLookAhead(cursorOffset, MouseLookAheadDeadzone, MouseLookAheadMaxRange, LookAheadDistance);
        }

        if (motor.IsMoving && float.IsFinite(motor.FacingRadians))
            return Vector2.FromAngle(motor.FacingRadians) * (LookAheadDistance * 0.65f);

        return Vector2.Zero;
    }

    private bool TryGetHalfView(out Vector2 halfView)
    {
        var viewport = GetViewport();
        if (viewport == null)
        {
            halfView = Vector2.Zero;
            return false;
        }

        var zoom = _baseZoom.X > 0.01f && _baseZoom.Y > 0.01f ? _baseZoom : Zoom;
        var safeZoomX = zoom.X > 0.01f ? zoom.X : 1f;
        var safeZoomY = zoom.Y > 0.01f ? zoom.Y : 1f;
        halfView = viewport.GetVisibleRect().Size / new Vector2(safeZoomX, safeZoomY) * 0.5f;
        return halfView.X > 0f && halfView.Y > 0f;
    }

    private void ApplyEffectiveLimits(Vector2 halfView)
        => ApplyLimits(ComputeEffectiveLimits(_roomBounds, halfView));

    private void ApplyLimits(CameraLimits limits)
    {
        if (LimitLeft != limits.Left)
            LimitLeft = limits.Left;
        if (LimitTop != limits.Top)
            LimitTop = limits.Top;
        if (LimitRight != limits.Right)
            LimitRight = limits.Right;
        if (LimitBottom != limits.Bottom)
            LimitBottom = limits.Bottom;
    }

    private Vector2 ClampToRoomBounds(Vector2 pos)
    {
        if (!_hasRoomBounds || !TryGetHalfView(out var halfView))
            return pos;

        ApplyEffectiveLimits(halfView);
        return ClampPositionToBounds(pos, _roomBounds, halfView);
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
        _shakeTime += dt;
        var shake = _trauma * _trauma;
        Offset = new Vector2(
            MathF.Sin(_shakeTime * 37.3f) * MaxShakeOffset * shake,
            MathF.Cos(_shakeTime * 43.7f) * MaxShakeOffset * shake
        );
        Rotation = MathF.Sin(_shakeTime * 29.1f) * MaxShakeRollRadians * shake;
    }
}
