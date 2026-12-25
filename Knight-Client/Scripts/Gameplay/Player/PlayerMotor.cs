#nullable enable
using System;
using Godot;
using SepCore.Battle;

namespace SepCore.Gameplay.Player;

/// <summary>Local fixed-step movement. Receives commands; does not read devices or animate.</summary>
public partial class PlayerMotor : CharacterBody2D, IBattleEntityView
{
    public Node2D Node => this;
    [Export(PropertyHint.Range, "1,1000,1")] public float MoveSpeed { get; set; } = 96;
    [Export(PropertyHint.Range, "0.001,0.1,0.001")] public float FixedStep { get; set; } = 1f / 30;

    /// <summary>
    /// 联机权威驱动模式：为 true 时 _PhysicsProcess 仍按 30Hz 采样 InputSource，
    /// 但位置与朝向由服务端快照经 <see cref="ApplyAuthoritativeState"/> 驱动，不执行本地位移。
    /// </summary>
    public bool AuthoritativeDrive { get; set; }

    public Func<PlayerCommand>? InputSource { get; set; }
    public PlayerCommand Command { get; set; }
    public Vector2 LastMovement { get; private set; }
    public bool IsMoving { get; private set; }
    public float FacingRadians { get; private set; }
    private double _accumulator;

    /// <summary>
    /// 当前渲染帧在 30Hz 固定模拟步长内的插值进度 [0, 1]，
    /// 结合固定步长累积器与引擎物理帧插值分数，使 30Hz 预测结果平滑展开到任意渲染帧率。
    /// </summary>
    public float StepInterpolationAlpha => ComputeStepInterpolationAlpha(
        _accumulator,
        FixedStep,
        Engine.GetPhysicsInterpolationFraction(),
        Engine.PhysicsTicksPerSecond);

    /// <summary>纯数学步长子帧插值计算（脱离引擎可直接单元测试）。</summary>
    public static float ComputeStepInterpolationAlpha(
        double accumulatorSeconds,
        float fixedStepSeconds,
        double physicsInterpolationFraction,
        int physicsTicksPerSecond)
    {
        var step = float.IsFinite(fixedStepSeconds) ? Math.Clamp(fixedStepSeconds, 0.001f, 0.1f) : 1f / 30f;
        var safeAcc = double.IsFinite(accumulatorSeconds) && accumulatorSeconds > 0.0 ? accumulatorSeconds : 0.0;
        var safeFrac = double.IsFinite(physicsInterpolationFraction)
            ? Math.Clamp(physicsInterpolationFraction, 0.0, 1.0)
            : 0.0;
        var physStep = 1.0 / Math.Max(1, physicsTicksPerSecond);
        var elapsed = safeAcc + safeFrac * physStep;
        return (float)Math.Clamp(elapsed / step, 0.0, 1.0);
    }
    private bool _alive = true;
    public bool IsDowned { get; private set; }
    public float DownedRatio { get; private set; }
    public float ReviveRatio { get; private set; }
    public float ChargeRatio { get; private set; }
    public uint ElementStatusMask { get; private set; }
    public bool IsLocalPlayer { get; set; }
    /// <summary>存活队友观察倒地队友时高亮 2.0u 救援圈。</summary>
    public bool HighlightRescueZone { get; set; }
    /// <summary>救援圈像素半径（默认 2.0u × 32px = 64px，由 BattleWorld 按房间 tile 尺寸同步）。</summary>
    public float ReviveRadiusPixels { get; set; } = GameCatalog.ReviveRadiusTiles * BattleMapCatalog.DefaultTileSizePixels;

    public bool Alive
    {
        get => _alive;
        set
        {
            var wasAlive = _alive;
            _alive = value;
            if (!value)
            {
                Command = default;
                LastMovement = Velocity = Vector2.Zero;
                IsMoving = false;
                IsDowned = false;
                DownedRatio = 0f;
                ReviveRatio = 0f;
                ChargeRatio = 0f;
                ElementStatusMask = 0u;
                HighlightRescueZone = false;
                _accumulator = 0;
            }
            else if (!wasAlive)
            {
                // 复活瞬间清零残留元素异常，等待服务端权威快照重新下发
                ElementStatusMask = 0u;
            }
        }
    }

    /// <summary>同步服务端权威濒死倒地状态与流血/救援进度。</summary>
    public void ApplyDownedState(bool downed, float downedRatio, float reviveRatio)
    {
        var wasDowned = IsDowned;
        IsDowned = _alive && downed;
        DownedRatio = IsDowned && float.IsFinite(downedRatio) ? Math.Clamp(downedRatio, 0f, 1f) : 0f;
        ReviveRatio = IsDowned && float.IsFinite(reviveRatio) ? Math.Clamp(reviveRatio, 0f, 1f) : 0f;
        if (IsDowned)
        {
            ChargeRatio = 0f;
            ElementStatusMask = 0u;
        }
        else if (wasDowned)
        {
            // 被队友救起复活时清零残留灼烧/寒霜视觉
            ElementStatusMask = 0u;
        }
    }

    /// <summary>同步服务端权威蓄力武器当前蓄力进度（0~1）。</summary>
    public void ApplyChargeRatio(float chargeRatio)
    {
        ChargeRatio = _alive && !IsDowned && float.IsFinite(chargeRatio)
            ? Math.Clamp(chargeRatio, 0f, 1f)
            : 0f;
    }

    /// <summary>同步服务端权威元素异常位掩码（灼烧 / 寒霜减速），死亡或倒地时清零。</summary>
    public void ApplyElementStatus(uint elementStatusMask)
    {
        ElementStatusMask = _alive && !IsDowned ? elementStatusMask : 0u;
    }

    /// <summary>实体退场/销毁时清零瞬态表现状态（元素异常、蓄力、倒地进度等）。</summary>
    public void OnDespawn()
    {
        Alive = false;
        ElementStatusMask = 0u;
        ChargeRatio = 0f;
        IsDowned = false;
        DownedRatio = 0f;
        ReviveRatio = 0f;
        HighlightRescueZone = false;
    }

    public override void _Ready() => MotionMode = MotionModeEnum.Floating;

    public override void _PhysicsProcess(double delta)
    {
        if (!Alive) return;
        var step = float.IsFinite(FixedStep) ? Math.Clamp(FixedStep, 0.001f, 0.1f) : 1f / 30;
        _accumulator += delta;
        // Exported steps are floats; tolerate conversion error against double physics deltas.
        while (_accumulator + step * 1e-5 >= step)
        {
            Command = InputSource?.Invoke() ?? Command;
            if (!AuthoritativeDrive)
                Simulate(Command, step);
            _accumulator -= step;
        }
    }

    /// <summary>
    /// 清洗移动输入向量：过滤 NaN/Inf，模长小于 1e-6 归零，仅在模长大于 1 时归一化（保留 0 &lt; len &lt;= 1 的模拟摇杆幅度，
    /// 与服务端 world/room.go sanitizeMove 逐项等价）。
    /// </summary>
    public static Vector2 SanitizeMoveInput(Vector2 raw)
    {
        var fx = float.IsFinite(raw.X) ? (double)raw.X : 0.0;
        var fy = float.IsFinite(raw.Y) ? (double)raw.Y : 0.0;
        var mag = Math.Sqrt(fx * fx + fy * fy);
        if (mag < 1e-6)
            return Vector2.Zero;
        if (mag > 1.0)
        {
            fx /= mag;
            fy /= mag;
        }
        return new Vector2((float)fx, (float)fy);
    }

    /// <summary>Applies one command in Godot pixel coordinates; later replay can call the same path.</summary>
    public void Simulate(PlayerCommand command, float seconds)
    {
        if (!Alive || !float.IsFinite(seconds) || seconds <= 0) return;
        var movement = SanitizeMoveInput(command.Movement);
        if (float.IsFinite(command.AimRadians)) FacingRadians = command.AimRadians;
        var start = Position;
        var speed = float.IsFinite(MoveSpeed) ? Math.Max(0, MoveSpeed) : 0;
        var remaining = movement * speed * seconds;
        for (var attempt = 0; attempt < 3 && !remaining.IsZeroApprox(); attempt++)
        {
            var collision = MoveAndCollide(remaining);
            if (collision == null) break;
            remaining = collision.GetRemainder().Slide(collision.GetNormal());
        }
        LastMovement = Position - start;
        Velocity = LastMovement / seconds;
        IsMoving = !LastMovement.IsZeroApprox();
    }

    public void Teleport(Vector2 position)
    {
        GlobalPosition = position;
        Command = default;
        LastMovement = Velocity = Vector2.Zero;
        IsMoving = false;
        _accumulator = 0;
        ResetPhysicsInterpolation();
    }

    /// <summary>实现 <see cref="IBattleEntityView.ApplyWorldState"/>，委托至权威状态应用路径。</summary>
    public void ApplyWorldState(Vector2 godotPosition, float facingRadians, bool moving, bool alive)
        => ApplyAuthoritativeState(godotPosition, facingRadians, moving, alive);

    /// <summary>应用服务端权威快照状态（位置、朝向、移动动画与存活状态）。</summary>
    public void ApplyAuthoritativeState(Vector2 position, float facingRadians, bool moving, bool alive)
    {
        if (position.IsFinite())
            GlobalPosition = position;
        if (float.IsFinite(facingRadians))
            FacingRadians = facingRadians;
        Alive = alive;
        IsMoving = alive && moving;
    }
}
