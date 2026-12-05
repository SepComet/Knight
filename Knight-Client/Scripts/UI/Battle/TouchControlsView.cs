#nullable enable
using System;
using Godot;
using SepCore.Battle;
using SepCore.Gameplay.Player;
using SepCore.Runtime.UI;

namespace SepCore.UI.Battle;

public partial class TouchControlsView : UIForm
{
    public event Action<Vector2>? MovementChanged;
    public event Action<bool>? AttackChanged;
    public event Action? SwitchWeaponRequested;
    public event Action? SkillRequested;
    public event Action? InteractRequested;
    public event Action? Closed;

    private const float MinSafeInsetPx = 28f;
    private const float BaseJoystickLeft = 44f;
    private const float BaseJoystickBottom = 44f;
    private const float BaseCombatRight = 28f;
    private const float BaseCombatBottom = 28f;

    private Window? _window;
    private Control? _joystick;
    private Control? _combatActions;
    private Button? _knob;
    private Button? _attack;
    private Button? _switch;
    private Button? _skill;
    private Button? _interact;
    private readonly TouchInputDeduplicator _inputDedup = new();
    private int? _moveTouch;
    private bool _moveMouse;
    private bool _attackMouse;
    private bool _attackHeld;
    private bool _attackPressedFromPointer;
    private bool _active = true;
    private bool _closedNotified;
    private Vector2 _movement;
    private Vector2 _joystickHomePos;
    private bool _hasJoystickHome;

    private Label? _primaryHint;
    private SkillCooldownMask? _skillCooldownMask;
    private Label? _weaponNameLabel;
    private Label? _weaponEnergyBadge;
    private PrimaryInteractKind _primaryMode = PrimaryInteractKind.None;
    private bool _primaryHintInitialized;
    private bool _weaponInfoInitialized;
    private uint _lastPrimaryWeaponId;
    private uint _lastSecondaryWeaponId;

    public PrimaryInteractKind PrimaryMode => _primaryMode;
    public string PrimaryHintText => IsNodeAlive(_primaryHint) ? _primaryHint!.Text : "攻击";

    private static bool IsNodeAlive(GodotObject? obj)
        => obj != null && GodotObject.IsInstanceValid(obj) && (obj is not Node n || !n.IsQueuedForDeletion());

    private bool IsSelfAlive() => IsNodeAlive(this);

    public void SetPrimaryInteraction(bool interaction)
        => SetPrimaryInteractKind(interaction ? PrimaryInteractKind.Pickup : PrimaryInteractKind.None);

    public void SetPrimaryInteractKind(PrimaryInteractKind kind)
    {
        if (_primaryHintInitialized && _primaryMode == kind)
            return;

        _primaryMode = kind;
        if (!IsSelfAlive() || !IsNodeAlive(_primaryHint) || !IsNodeAlive(_attack))
            return;

        _primaryHintInitialized = true;
        switch (kind)
        {
            case PrimaryInteractKind.Pickup:
                _primaryHint!.Text = "拾取";
                _primaryHint.Modulate = new Color("d1fae5");
                _attack!.Modulate = new Color("4ade80");
                break;
            case PrimaryInteractKind.Buy:
                _primaryHint!.Text = "购买";
                _primaryHint.Modulate = new Color("fef3c7");
                _attack!.Modulate = new Color("fbbf24");
                break;
            default:
                _primaryHint!.Text = "攻击";
                _primaryHint.Modulate = Colors.White;
                _attack!.Modulate = Colors.White;
                break;
        }
    }

    public void SetSkillCooldown(SkillHudModel model)
    {
        if (!IsSelfAlive() || !IsNodeAlive(_skillCooldownMask))
            return;
        _skillCooldownMask!.SetCooldown(model.CooldownRatio, model.StatusText, model.IsReady);
    }

    public void SetWeaponSlot(uint primaryWeaponId, uint secondaryWeaponId)
        => SetWeaponInfo(primaryWeaponId, secondaryWeaponId);

    public void SetWeaponInfo(uint primaryWeaponId, uint secondaryWeaponId)
    {
        var resolvedPrimary = primaryWeaponId > 0 ? primaryWeaponId : GameCatalog.DefaultWeaponId;
        if (_weaponInfoInitialized
            && _lastPrimaryWeaponId == resolvedPrimary
            && _lastSecondaryWeaponId == secondaryWeaponId)
            return;

        if (!IsSelfAlive() || !IsNodeAlive(_weaponNameLabel) || !IsNodeAlive(_weaponEnergyBadge) || !IsNodeAlive(_switch))
            return;

        _weaponInfoInitialized = true;
        _lastPrimaryWeaponId = resolvedPrimary;
        _lastSecondaryWeaponId = secondaryWeaponId;

        var primary = GameCatalog.GetWeapon(resolvedPrimary);
        if (secondaryWeaponId > 0)
        {
            var secondary = GameCatalog.GetWeapon(secondaryWeaponId);
            _weaponNameLabel!.Text = $"{primary.CompactName}⇄{secondary.CompactName}";
            _switch!.Modulate = Colors.White;
        }
        else
        {
            _weaponNameLabel!.Text = primary.CompactName;
            _switch!.Modulate = new Color(0.86f, 0.90f, 0.95f, 0.92f);
        }

        _weaponEnergyBadge!.Text = $"{primary.EnergyCost}⚡";
        _weaponEnergyBadge.Modulate = primary.EnergyCost > 0
            ? new Color("38bdf8")
            : new Color("86efac");
    }

    public override void _Ready()
    {
        _joystick = GetNode<Control>("%MoveJoystick");
        _combatActions = GetNode<Control>("%CombatActions");
        _knob = GetNode<Button>("%JoystickKnob");
        _attack = GetNode<Button>("%AttackButton");
        _switch = GetNode<Button>("%SwitchWeaponButton");
        _skill = GetNode<Button>("%SkillButton");
        _interact = GetNode<Button>("%InteractButton");
        _interact.Pressed += OnInteract;
        _interact.Hide();

        _primaryHint = new Label
        {
            Name = "PrimaryHintLabel",
            MouseFilter = MouseFilterEnum.Ignore,
            HorizontalAlignment = HorizontalAlignment.Center,
            VerticalAlignment = VerticalAlignment.Bottom,
        };
        _primaryHint.AddThemeFontSizeOverride("font_size", 18);
        _primaryHint.AddThemeConstantOverride("outline_size", 4);
        _primaryHint.AddThemeColorOverride("font_outline_color", new Color(0.05f, 0.07f, 0.11f, 0.95f));
        _attack.AddChild(_primaryHint);
        _primaryHint.SetAnchorsAndOffsetsPreset(LayoutPreset.FullRect);
        _primaryHint.OffsetBottom = -10f;
        SetPrimaryInteractKind(PrimaryInteractKind.None);

        _skillCooldownMask = new SkillCooldownMask { Name = "SkillCooldownMask" };
        _skill.AddChild(_skillCooldownMask);

        _weaponNameLabel = new Label
        {
            Name = "WeaponSlotLabel",
            MouseFilter = MouseFilterEnum.Ignore,
            HorizontalAlignment = HorizontalAlignment.Center,
            VerticalAlignment = VerticalAlignment.Bottom,
            ClipText = true,
        };
        _weaponNameLabel.AddThemeFontSizeOverride("font_size", 11);
        _weaponNameLabel.AddThemeConstantOverride("outline_size", 3);
        _weaponNameLabel.AddThemeColorOverride("font_outline_color", new Color(0.05f, 0.07f, 0.11f, 0.95f));
        _switch.AddChild(_weaponNameLabel);
        _weaponNameLabel.SetAnchorsAndOffsetsPreset(LayoutPreset.FullRect);
        _weaponNameLabel.OffsetLeft = 4f;
        _weaponNameLabel.OffsetRight = -4f;
        _weaponNameLabel.OffsetBottom = -6f;

        _weaponEnergyBadge = new Label
        {
            Name = "WeaponEnergyBadge",
            MouseFilter = MouseFilterEnum.Ignore,
            HorizontalAlignment = HorizontalAlignment.Right,
            VerticalAlignment = VerticalAlignment.Top,
        };
        _weaponEnergyBadge.AddThemeFontSizeOverride("font_size", 12);
        _weaponEnergyBadge.AddThemeConstantOverride("outline_size", 3);
        _weaponEnergyBadge.AddThemeColorOverride("font_outline_color", new Color(0.05f, 0.07f, 0.11f, 0.95f));
        _switch.AddChild(_weaponEnergyBadge);
        _weaponEnergyBadge.SetAnchorsAndOffsetsPreset(LayoutPreset.FullRect);
        _weaponEnergyBadge.OffsetTop = 5f;
        _weaponEnergyBadge.OffsetRight = -8f;

        SetWeaponInfo(GameCatalog.DefaultWeaponId, 0u);

        _knob.MouseFilter = MouseFilterEnum.Ignore;
        _attack.ButtonDown += OnAttackDown;
        _attack.ButtonUp += OnAttackUp;
        _attack.Pressed += OnAttackPressed;
        _switch.Pressed += OnSwitch;
        _skill.Pressed += OnSkill;
        VisibilityChanged += OnVisibilityChanged;
        _window = GetWindow();
        if (IsNodeAlive(_window))
            _window!.FocusExited += ResetInput;

        ApplySafeAreaLayout();
        CenterKnob();
    }

    public override void OnOpen(object? userData)
    {
        _closedNotified = false;
        ApplySafeAreaLayout();
        ResetInput();
        SetActive(true);
    }

    public override void OnClose()
    {
        ResetInput();
        SetActive(false);
        NotifyClosedOnce();
    }

    public override void OnPause()
    {
        ResetInput();
        SetActive(false);
    }

    public override void OnResume()
    {
        _closedNotified = false;
        SetActive(true);
    }

    public override void _ExitTree()
    {
        if (IsNodeAlive(_window))
        {
            _window!.FocusExited -= ResetInput;
        }
        _window = null;
        ResetInput();
        NotifyClosedOnce();
    }

    private void NotifyClosedOnce()
    {
        if (_closedNotified)
            return;
        _closedNotified = true;
        Closed?.Invoke();
    }

    public override void _Notification(int what)
    {
        if (what == NotificationApplicationFocusOut || what == NotificationDisabled)
        {
            ResetInput();
        }
        else if (what == NotificationResized && IsNodeAlive(_joystick) && IsNodeAlive(_combatActions))
        {
            ApplySafeAreaLayout();
        }
    }

    private void ApplySafeAreaLayout()
    {
        if (!IsSelfAlive() || !IsNodeAlive(_joystick) || !IsNodeAlive(_combatActions))
            return;

        float leftInset = 0f;
        float rightInset = 0f;
        float bottomInset = 0f;

        var winSize = DisplayServer.WindowGetSize();
        var safeArea = DisplayServer.GetDisplaySafeArea();
        var vpSize = GetViewportRect().Size;

        if (winSize.X > 0 && winSize.Y > 0 && safeArea.Size.X > 0 && safeArea.Size.Y > 0 && vpSize.X > 0f && vpSize.Y > 0f)
        {
            var scaleX = vpSize.X / winSize.X;
            var scaleY = vpSize.Y / winSize.Y;
            leftInset = Math.Clamp(safeArea.Position.X * scaleX, 0f, vpSize.X * 0.12f);
            rightInset = Math.Clamp((winSize.X - safeArea.End.X) * scaleX, 0f, vpSize.X * 0.12f);
            bottomInset = Math.Clamp((winSize.Y - safeArea.End.Y) * scaleY, 0f, vpSize.Y * 0.12f);
        }

        var joySize = _joystick!.Size.X > 1f ? _joystick.Size : new Vector2(196f, 196f);
        var joyLeft = Math.Max(MinSafeInsetPx, BaseJoystickLeft + leftInset);
        var joyBottom = Math.Max(MinSafeInsetPx, BaseJoystickBottom + bottomInset);
        _joystick.OffsetLeft = joyLeft;
        _joystick.OffsetRight = joyLeft + joySize.X;
        _joystick.OffsetBottom = -joyBottom;
        _joystick.OffsetTop = -(joyBottom + joySize.Y);
        _joystickHomePos = _joystick.Position;
        _hasJoystickHome = true;

        var combatSize = _combatActions!.Size.X > 1f ? _combatActions.Size : new Vector2(340f, 280f);
        var combatRight = Math.Max(MinSafeInsetPx, BaseCombatRight + rightInset);
        var combatBottom = Math.Max(MinSafeInsetPx, BaseCombatBottom + bottomInset);
        _combatActions.OffsetRight = -combatRight;
        _combatActions.OffsetLeft = -(combatRight + combatSize.X);
        _combatActions.OffsetBottom = -combatBottom;
        _combatActions.OffsetTop = -(combatBottom + combatSize.Y);
    }

    private void SetActive(bool active)
    {
        _active = active;
        if (!IsSelfAlive())
            return;
        if (IsNodeAlive(_attack)) _attack!.Disabled = !active;
        if (IsNodeAlive(_switch)) _switch!.Disabled = !active;
        if (IsNodeAlive(_skill)) _skill!.Disabled = !active;
        if (IsNodeAlive(_interact)) _interact!.Disabled = !active;
    }

    private void OnVisibilityChanged()
    {
        if (IsSelfAlive() && !IsVisibleInTree())
        {
            ResetInput();
        }
    }

    private static long NowMs => (long)Time.GetTicksMsec();

    private void OnAttackDown()
    {
        if (!_active || _inputDedup.IsActionTouched(TouchControlAction.Attack))
            return;
        _attackPressedFromPointer = true;
        _attackMouse = true;
        RefreshAttack();
    }

    private void OnAttackUp()
    {
        _attackMouse = false;
        RefreshAttack();
    }

    private void OnAttackPressed()
    {
        var fromPointer = _attackPressedFromPointer;
        _attackPressedFromPointer = false;
        if (!_active || fromPointer || !_inputDedup.ShouldAcceptButtonPressed(TouchControlAction.Attack, NowMs))
            return;
        // Programmatic press (e.g. DevAgent click_button) on interact mode triggers one interaction cleanly.
        if (_primaryMode != PrimaryInteractKind.None)
            InteractRequested?.Invoke();
    }

    private void OnSwitch()
    {
        if (!_active || !_inputDedup.ShouldAcceptButtonPressed(TouchControlAction.SwitchWeapon, NowMs))
            return;
        TriggerSwitchWeapon();
    }

    private void OnInteract()
    {
        if (!_active || !_inputDedup.ShouldAcceptButtonPressed(TouchControlAction.Interact, NowMs))
            return;
        TriggerInteract();
    }

    private void OnSkill()
    {
        if (!_active || !_inputDedup.ShouldAcceptButtonPressed(TouchControlAction.Skill, NowMs))
            return;
        TriggerSkill();
    }

    private void TriggerSwitchWeapon()
    {
        if (_active) SwitchWeaponRequested?.Invoke();
    }

    private void TriggerInteract()
    {
        if (_active) InteractRequested?.Invoke();
    }

    private void TriggerSkill()
    {
        if (_active) SkillRequested?.Invoke();
    }

    private bool TryGetTouchActionAt(Vector2 viewportPos, out TouchControlAction action)
    {
        if (IsNodeAlive(_attack) && Contains(_attack!, viewportPos))
        {
            action = TouchControlAction.Attack;
            return true;
        }
        if (IsNodeAlive(_switch) && Contains(_switch!, viewportPos))
        {
            action = TouchControlAction.SwitchWeapon;
            return true;
        }
        if (IsNodeAlive(_skill) && Contains(_skill!, viewportPos))
        {
            action = TouchControlAction.Skill;
            return true;
        }
        if (IsNodeAlive(_interact) && _interact!.Visible && Contains(_interact, viewportPos))
        {
            action = TouchControlAction.Interact;
            return true;
        }
        action = default;
        return false;
    }

    private bool IsOverTouchControl(Vector2 viewportPos)
        => (IsNodeAlive(_joystick) && Contains(_joystick!, viewportPos))
           || TryGetTouchActionAt(viewportPos, out _);

    public override void _Input(InputEvent input)
    {
        if (!_active || !IsSelfAlive() || !IsVisibleInTree()) return;
        if (!IsNodeAlive(_joystick) || !IsNodeAlive(_attack) || !IsNodeAlive(_switch) || !IsNodeAlive(_skill))
            return;

        if (input is InputEventScreenTouch touch)
        {
            var nowMs = NowMs;
            if (!touch.Pressed || touch.Canceled)
            {
                if (_moveTouch == touch.Index)
                {
                    _moveTouch = null;
                    RestoreJoystickHome();
                    SetMovement(Vector2.Zero);
                    Consume();
                }

                if (_inputDedup.RecordTouchRelease(touch.Index, nowMs, out var releasedAction))
                {
                    if (releasedAction == TouchControlAction.Attack)
                        _attackMouse = false;
                    RefreshAttack();
                    Consume();
                }

                return;
            }

            if (TryGetTouchActionAt(touch.Position, out var action))
            {
                _inputDedup.RecordTouchPress(touch.Index, action, nowMs);
                switch (action)
                {
                    case TouchControlAction.Attack:
                        _attackMouse = false;
                        RefreshAttack();
                        break;
                    case TouchControlAction.SwitchWeapon:
                        TriggerSwitchWeapon();
                        break;
                    case TouchControlAction.Skill:
                        TriggerSkill();
                        break;
                    case TouchControlAction.Interact:
                        TriggerInteract();
                        break;
                }
                Consume();
                return;
            }

            if (_moveTouch == null && !_moveMouse && IsInLeftBottomJoystickZone(touch.Position))
            {
                _moveTouch = touch.Index;
                AnchorJoystickAt(touch.Position);
                UpdateMovement(touch.Position);
                Consume();
            }
        }
        else if (input is InputEventScreenDrag drag && _moveTouch == drag.Index)
        {
            UpdateMovement(drag.Position);
            Consume();
        }
        else if (input is InputEventMouseButton mouse)
        {
            // Android emulate_mouse_from_touch 合成的鼠标事件（Device == DeviceIdEmulation == -1）：
            // 若落在摇杆或任意战斗按钮上则立即消费拦截，防止穿透触发 Button.Pressed / ButtonDown / ButtonUp 双触发；
            // 落在触控控件之外（如右上角 HUD 按钮）时不消费，也不驱动触控摇杆/攻击态。
            if (mouse.Device == InputEvent.DeviceIdEmulation)
            {
                if (TouchInputDeduplicator.ShouldBlockMouseButton(mouse.Device, IsOverTouchControl(mouse.Position)))
                    Consume();
                return;
            }

            if (mouse.ButtonIndex == MouseButton.Left)
            {
                if (mouse.Pressed && TryGetTouchActionAt(mouse.Position, out var mouseAction))
                    _inputDedup.RecordRealMousePress(mouseAction);

                if (mouse.Pressed && _moveTouch == null && Contains(_joystick!, mouse.Position))
                {
                    _moveMouse = true;
                    UpdateMovement(mouse.Position);
                    Consume();
                }
                else if (!mouse.Pressed)
                {
                    if (_moveMouse)
                    {
                        _moveMouse = false;
                        RestoreJoystickHome();
                        SetMovement(Vector2.Zero);
                        Consume();
                    }
                    if (_attackMouse)
                    {
                        _attackMouse = false;
                        RefreshAttack();
                    }
                }
            }
        }
        else if (input is InputEventMouseMotion motion && motion.Device != InputEvent.DeviceIdEmulation && _moveMouse)
        {
            UpdateMovement(motion.Position);
            Consume();
        }
    }

    private bool IsInLeftBottomJoystickZone(Vector2 viewportPos)
    {
        if (IsNodeAlive(_joystick) && Contains(_joystick!, viewportPos))
            return true;

        var vpSize = GetViewportRect().Size;
        if (vpSize.X <= 0f || vpSize.Y <= 0f)
            return false;

        return viewportPos.X <= vpSize.X * 0.45f && viewportPos.Y >= vpSize.Y * 0.38f;
    }

    private void AnchorJoystickAt(Vector2 viewportPos)
    {
        if (!IsNodeAlive(_joystick))
            return;

        if (!_hasJoystickHome)
        {
            _joystickHomePos = _joystick!.Position;
            _hasJoystickHome = true;
        }

        var localInRoot = Local(this, viewportPos);
        var half = _joystick!.Size * 0.5f;
        var vpSize = Size;
        var minX = MinSafeInsetPx;
        var maxX = Math.Max(minX, vpSize.X * 0.45f - _joystick.Size.X * 0.5f);
        var minY = Math.Max(MinSafeInsetPx, vpSize.Y * 0.38f);
        var maxY = Math.Max(minY, vpSize.Y - _joystick.Size.Y - MinSafeInsetPx);

        var targetX = Math.Clamp(localInRoot.X - half.X, minX, maxX);
        var targetY = Math.Clamp(localInRoot.Y - half.Y, minY, maxY);
        _joystick.Position = new Vector2(targetX, targetY);
    }

    private void RestoreJoystickHome()
    {
        if (_hasJoystickHome && IsNodeAlive(_joystick))
            _joystick!.Position = _joystickHomePos;
    }

    private static Vector2 Local(Control control, Vector2 viewportPosition)
        => control.GetGlobalTransformWithCanvas().AffineInverse() * viewportPosition;

    private static bool Contains(Control control, Vector2 position)
        => new Rect2(Vector2.Zero, control.Size).HasPoint(Local(control, position));

    private void Consume() => GetViewport()?.SetInputAsHandled();

    private float Radius => IsNodeAlive(_joystick) && IsNodeAlive(_knob)
        ? Math.Max(1f, (Math.Min(_joystick!.Size.X, _joystick.Size.Y) - Math.Max(_knob!.Size.X, _knob.Size.Y)) / 2f)
        : 1f;

    private void UpdateMovement(Vector2 position)
    {
        if (!IsNodeAlive(_joystick))
            return;
        var joystick = _joystick!;
        SetMovement(((Local(joystick, position) - joystick.Size / 2) / Radius).LimitLength());
    }

    private void CenterKnob()
    {
        if (!IsNodeAlive(_joystick) || !IsNodeAlive(_knob))
            return;
        _knob!.Position = (_joystick!.Size - _knob.Size) / 2 + _movement * Radius;
    }

    private void SetMovement(Vector2 value)
    {
        var changed = !_movement.IsEqualApprox(value);
        _movement = value;
        CenterKnob();
        if (changed) MovementChanged?.Invoke(value);
    }

    private void RefreshAttack()
    {
        var held = _attackMouse || _inputDedup.IsActionTouched(TouchControlAction.Attack);
        if (held == _attackHeld) return;
        _attackHeld = held;
        AttackChanged?.Invoke(held);
    }

    public void ResetInput()
    {
        _moveTouch = null;
        _moveMouse = _attackMouse = _attackPressedFromPointer = false;
        _inputDedup.Reset();
        if (IsSelfAlive())
        {
            RestoreJoystickHome();
            if (IsNodeAlive(_knob))
                SetMovement(Vector2.Zero);
            else
                _movement = Vector2.Zero;
        }
        else
        {
            _movement = Vector2.Zero;
        }
        RefreshAttack();
    }
}
