#nullable enable
using System;
using System.Collections.Generic;
using Godot;
using SepCore.UI.Battle;

namespace SepCore.Gameplay.Player;

/// <summary>Connects input sources to a local motor. Does not move nodes or implement combat.</summary>
public partial class LocalPlayerInput : Node
{
    [Export] public PlayerMotor Motor { get; set; } = null!;
    [Export] public bool TouchMode { get; set; }
    public event Action<PlayerCommand>? CommandSampled;
    public event Action? SwitchWeaponRequested;
    public event Action? SkillRequested;

    public PrimaryInteractKind InteractionKind { get; set; } = PrimaryInteractKind.None;

    public bool InteractionAvailable
    {
        get => InteractionKind != PrimaryInteractKind.None;
        set => InteractionKind = value
            ? (InteractionKind != PrimaryInteractKind.None ? InteractionKind : PrimaryInteractKind.Pickup)
            : PrimaryInteractKind.None;
    }

    public PrimaryInteractKind EffectiveInteractKind => _primary.GetEffectiveInteractKind(InteractionKind);
    public bool IsInteractionMode => _primary.IsInteractionMode(InteractionKind);
    public bool HasSyntheticInput => _synthetic.IsActive;
    public bool IsFocused => _focused;
    public bool IsEnabled => _enabled;

    private bool _actionsBlocked;
    /// <summary>
    /// 屏蔽开火/技能/交互/切枪动作但仍允许移动摇杆/WASD（用于濒死倒地缓慢爬行态）。
    /// </summary>
    public bool ActionsBlocked
    {
        get => _actionsBlocked;
        set
        {
            if (_actionsBlocked == value)
                return;
            _actionsBlocked = value;
            if (value)
            {
                _primary.Reset();
                _input.AttackHeld = false;
                _touchGuard.ResolveValid(OnTouchInvalidated)?.SetCombatActionsBlocked(true);
            }
            else
            {
                _touchGuard.ResolveValid(OnTouchInvalidated)?.SetCombatActionsBlocked(false);
            }
        }
    }

    /// <summary>可选外部自动瞄准候选集提供器（由 BattleWorld 注入，避免场景树组扫描）。</summary>
    public Func<IReadOnlyList<AutoAimCandidate>>? AutoAimCandidatesProvider { get; set; }

    /// <summary>移动端自动瞄准最大锁敌半径（Godot 像素单位，由 Luban TbGlobalConfig 驱动）。</summary>
    public float AutoAimMaxRange { get; set; } = AutoAimSelector.DefaultMaxRangeWorldTiles * SepCore.Battle.BattleMapCatalog.DefaultTileSizePixels;

    /// <summary>最近一次触屏自动瞄准决策结果（用于绘制准星指示环与 DevAgent 查询）。</summary>
    public AutoAimResult LastAutoAimResult { get; private set; }

    private readonly PrimaryActionState _primary = new();
    private readonly PlayerInputBuffer _input = new();
    private readonly SyntheticInputOverride _synthetic = new();
    private readonly TouchBindingGuard<TouchControlsView> _touchGuard = new(IsTouchViewAlive);
    private bool _focused = true;
    private bool _enabled = true;
    private bool _wasAlive = true;

    private static bool IsTouchViewAlive(TouchControlsView view)
        => GodotObject.IsInstanceValid(view) && !view.IsQueuedForDeletion();

    public override void _Ready() => Motor.InputSource = Sample;

    public void SetSyntheticInput(
        Vector2 movement,
        float? aimRadians = null,
        bool attackHeld = false,
        bool interact = false,
        double? durationSeconds = null,
        bool skill = false,
        bool switchWeapon = false)
        => _synthetic.Set(movement, aimRadians, attackHeld, interact, durationSeconds, skill, switchWeapon);

    public void ClearSyntheticInput() => _synthetic.Clear();

    /// <summary>触发一次切枪边沿请求（兼容键鼠 Q、触屏切枪键与 DevAgent swap_weapon）。</summary>
    public void RequestSwitchWeapon()
    {
        if (!_enabled || !Motor.Alive || _actionsBlocked)
            return;

        if (_synthetic.IsActive)
            _synthetic.RequestSwitchWeapon();
        else
            _input.RequestSwitchWeapon();
        SwitchWeaponRequested?.Invoke();
    }

    public void BindTouch(TouchControlsView view)
    {
        UnbindTouch();
        if (!IsTouchViewAlive(view))
            return;

        _touchGuard.Bind(view);
        view.MovementChanged += OnMovement;
        view.AttackChanged += OnAttack;
        view.SwitchWeaponRequested += OnSwitchWeapon;
        view.SkillRequested += OnSkill;
        view.InteractRequested += OnInteract;
        view.Closed += OnTouchClosed;
        view.SetPrimaryInteractKind(EffectiveInteractKind);
        view.SetCombatActionsBlocked(_actionsBlocked);
    }

    public void UnbindTouch()
    {
        var hadBinding = _touchGuard.Unbind(UnsubscribeTouchEvents);
        if (!hadBinding)
            return;

        _input.Reset();
        _primary.Reset();
    }

    public void SetEnabled(bool enabled)
    {
        _enabled = enabled;
        _input.Reset();
        _primary.Reset();
        if (!enabled)
        {
            _synthetic.Clear();
            LastAutoAimResult = default;
        }
        _touchGuard.ResolveValid(OnTouchInvalidated)?.ResetInput();
    }

    public override void _UnhandledInput(InputEvent input)
    {
        if (!_enabled || !_focused || !Motor.Alive || _actionsBlocked || input.IsEcho()) return;
        // 即使处于桌面 --touch-ui 调试预览态，也允许调试快捷键 Q 切枪
        if (input.IsActionPressed("player_switch_weapon"))
        {
            OnSwitchWeapon();
            return;
        }
        if (TouchMode) return;
        if (input.IsActionPressed("player_attack")) _primary.SetHeld(true, InteractionKind);
        if (input.IsActionReleased("player_attack")) _primary.SetHeld(false, InteractionKind);
        if (input.IsActionPressed("player_interact")) OnInteract();
        if (input.IsActionPressed("player_skill")) OnSkill();
    }

    public override void _Process(double delta)
    {
        if (!_enabled)
        {
            _touchGuard.ResolveValid(OnTouchInvalidated);
            return;
        }

        _synthetic.Advance(delta);
        if (_wasAlive && !Motor.Alive)
        {
            _input.Reset();
            _primary.Reset();
            _synthetic.Clear();
            LastAutoAimResult = default;
            _touchGuard.ResolveValid(OnTouchInvalidated)?.ResetInput();
        }
        _wasAlive = Motor.Alive;

        _touchGuard.TryPushFrameUpdate(
            inputEnabled: _enabled && Motor.Alive,
            push: view => view.SetPrimaryInteractKind(EffectiveInteractKind),
            onInvalidated: OnTouchInvalidated);
    }

    private PlayerCommand Sample()
    {
        if (!_enabled || !Motor.Alive)
        {
            _input.Reset();
            _synthetic.Clear();
            LastAutoAimResult = default;
            return new(Vector2.Zero, Motor.FacingRadians, false, false, false, false);
        }
        if (_synthetic.TrySample(Motor.FacingRadians, out var syntheticCommand))
        {
            if (_actionsBlocked)
            {
                syntheticCommand = syntheticCommand with
                {
                    AttackHeld = false,
                    InteractPressed = false,
                    SkillPressed = false,
                    SwitchWeaponPressed = false,
                };
            }
            // 若触屏模式开启且未显式覆盖瞄准角，仍实时计算自动瞄准结果（方便 E2E 观测自动锁敌）
            if (TouchMode && !_synthetic.AimRadians.HasValue)
            {
                var aimResult = ComputeAutoAim(syntheticCommand.Movement);
                LastAutoAimResult = aimResult;
                syntheticCommand = syntheticCommand with { AimRadians = aimResult.AimRadians };
            }
            else if (TouchMode)
            {
                LastAutoAimResult = ComputeAutoAim(syntheticCommand.Movement);
            }
            CommandSampled?.Invoke(syntheticCommand);
            return syntheticCommand;
        }
        if (!_focused)
        {
            _input.Reset();
            return new(Vector2.Zero, Motor.FacingRadians, false, false, false, false);
        }
        var aim = Motor.FacingRadians;
        var canAttack = !_actionsBlocked;
        if (TouchMode)
        {
            var aimResult = ComputeAutoAim(_input.Movement);
            LastAutoAimResult = aimResult;
            aim = aimResult.AimRadians;
        }
        else
        {
            LastAutoAimResult = default;
            _input.Movement = Input.GetVector("player_left", "player_right", "player_up", "player_down");
            // Only unhandled presses begin an action. Always observe release, even over GUI.
            if (!Input.IsActionPressed("player_attack") || _actionsBlocked) _primary.SetHeld(false, InteractionKind);
            var offset = Motor.GetGlobalMousePosition() - (Motor.GlobalPosition + PlayerPresentation.WeaponPivotOffset);
            if (!offset.IsZeroApprox()) aim = offset.Angle();
        }
        _input.AttackHeld = !_actionsBlocked && _primary.AttackHeld;
        if (!_actionsBlocked && _primary.ConsumeInteraction()) _input.RequestInteraction();
        var command = _input.Consume(aim, canAttack);
        if (_actionsBlocked)
        {
            command = command with
            {
                AttackHeld = false,
                InteractPressed = false,
                SkillPressed = false,
                SwitchWeaponPressed = false,
            };
        }
        CommandSampled?.Invoke(command);
        return command;
    }

    private AutoAimResult ComputeAutoAim(Vector2 movement)
    {
        IReadOnlyList<AutoAimCandidate>? candidates = AutoAimCandidatesProvider != null
            ? AutoAimCandidatesProvider()
            : (GetTree() is { } tree ? PlayerAim.CollectAttackableCandidates(tree) : null);

        return AutoAimSelector.Select(
            Motor.GlobalPosition,
            candidates,
            movement,
            Motor.FacingRadians,
            AutoAimMaxRange);
    }

    public override void _Notification(int what)
    {
        if (what == NotificationApplicationFocusOut) { _focused = false; _input.Reset(); _primary.Reset(); }
        if (what == NotificationApplicationFocusIn) _focused = true;
    }

    private void OnMovement(Vector2 movement) => _input.Movement = movement;

    private void OnAttack(bool held)
    {
        if (!held)
        {
            _primary.SetHeld(false, InteractionKind);
            return;
        }
        if (_enabled && _focused && Motor.Alive && !_actionsBlocked) _primary.SetHeld(true, InteractionKind);
    }

    private void OnInteract()
    {
        if (_enabled && _focused && Motor.Alive && !_actionsBlocked) _input.RequestInteraction();
    }

    private void OnSwitchWeapon()
    {
        if (!_enabled || !_focused || !Motor.Alive || _actionsBlocked) return;
        RequestSwitchWeapon();
    }

    private void OnSkill()
    {
        if (!_enabled || !_focused || !Motor.Alive || _actionsBlocked) return;
        _input.RequestSkill();
        SkillRequested?.Invoke();
    }

    private void OnTouchClosed() => UnbindTouch();

    private void OnTouchInvalidated()
    {
        _input.Reset();
        _primary.Reset();
    }

    private void UnsubscribeTouchEvents(TouchControlsView view)
    {
        view.MovementChanged -= OnMovement;
        view.AttackChanged -= OnAttack;
        view.SwitchWeaponRequested -= OnSwitchWeapon;
        view.SkillRequested -= OnSkill;
        view.InteractRequested -= OnInteract;
        view.Closed -= OnTouchClosed;
    }

    public override void _ExitTree()
    {
        UnbindTouch();
        if (GodotObject.IsInstanceValid(Motor)) Motor.InputSource = null;
    }
}
