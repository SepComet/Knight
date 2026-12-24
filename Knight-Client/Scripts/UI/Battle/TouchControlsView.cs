#nullable enable
using System;
using Godot;
using SepCore.Battle;
using SepCore.Gameplay.Player;
using SepCore.Runtime.UI;
using SepCore.UI.Common;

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
    private bool _combatActionsBlocked;
    private bool _closedNotified;
    private Vector2 _movement;
    private Vector2 _joystickHomePos;
    private bool _hasJoystickHome;

    private Label? _primaryHint;
    private SkillCooldownMask? _skillCooldownMask;
    private ButtonVisual? _attackVisual;
    private TextureRect? _attackIcon;
    private PrimaryInteractKind _primaryMode = PrimaryInteractKind.None;
    private bool _primaryHintInitialized;
    private bool _weaponInfoInitialized;
    private uint _lastPrimaryWeaponId;
    private uint _lastSecondaryWeaponId;

    private StyleBoxTexture? _atkNormalStyle;
    private StyleBoxTexture? _atkHoverStyle;
    private StyleBoxTexture? _atkPressedStyle;
    private StyleBoxTexture? _pickupNormalStyle;
    private StyleBoxTexture? _pickupHoverStyle;
    private StyleBoxTexture? _pickupPressedStyle;
    private StyleBoxTexture? _buyNormalStyle;
    private StyleBoxTexture? _buyHoverStyle;
    private StyleBoxTexture? _buyPressedStyle;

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
        _attack!.Modulate = Colors.White;

        switch (kind)
        {
            case PrimaryInteractKind.Pickup:
                _primaryHint!.Text = "拾取";
                _primaryHint.Modulate = new Color("a7f3d0");
                _primaryHint.Visible = true;
                ApplyPrimaryVisual(_pickupNormalStyle, _pickupHoverStyle, _pickupPressedStyle, UiIcons.ActionPickupIconPath, iconOffsetY: -8f);
                break;
            case PrimaryInteractKind.Buy:
                _primaryHint!.Text = "购买";
                _primaryHint.Modulate = new Color("fde68a");
                _primaryHint.Visible = true;
                ApplyPrimaryVisual(_buyNormalStyle, _buyHoverStyle, _buyPressedStyle, UiIcons.ActionBuyIconPath, iconOffsetY: -8f);
                break;
            default:
                _primaryHint!.Text = "攻击";
                _primaryHint.Modulate = Colors.White;
                _primaryHint.Visible = false;
                ApplyPrimaryVisual(_atkNormalStyle, _atkHoverStyle, _atkPressedStyle, UiIcons.ActionAttackIconPath, iconOffsetY: 0f);
                break;
        }
    }

    private void ApplyPrimaryVisual(StyleBoxTexture? normal, StyleBoxTexture? hover, StyleBoxTexture? pressed, string iconPath, float iconOffsetY = 0f)
    {
        if (IsNodeAlive(_attackIcon))
        {
            _attackIcon!.Texture = UiIcons.Load(iconPath);
            _attackIcon.OffsetTop = -24f + iconOffsetY;
            _attackIcon.OffsetBottom = 24f + iconOffsetY;
        }

        if (IsNodeAlive(_attackVisual) && normal != null && pressed != null)
        {
            _attackVisual!.NormalStyle = normal;
            _attackVisual.HoverStyle = hover ?? normal;
            _attackVisual.FocusStyle = hover ?? normal;
            _attackVisual.PressedStyle = pressed;
            _attackVisual.DisabledStyle = pressed;
            _attackVisual.RefreshAppearance();
        }
    }

    private void EnsurePrimaryStyleBoxes()
    {
        if (_atkNormalStyle != null)
            return;

        (_atkNormalStyle, _atkHoverStyle, _atkPressedStyle) = BuildCircleStyleTriplet(
            UiIcons.CircleAttackNormalPath, UiIcons.CircleAttackPressedPath, new Color(1.06f, 1.04f, 1.0f, 1f));
        (_pickupNormalStyle, _pickupHoverStyle, _pickupPressedStyle) = BuildCircleStyleTriplet(
            UiIcons.CirclePickupNormalPath, UiIcons.CirclePickupPressedPath, new Color(1.04f, 1.08f, 1.04f, 1f));
        (_buyNormalStyle, _buyHoverStyle, _buyPressedStyle) = BuildCircleStyleTriplet(
            UiIcons.CircleBuyNormalPath, UiIcons.CircleBuyPressedPath, new Color(1.08f, 1.06f, 1.0f, 1f));
    }

    private static (StyleBoxTexture Normal, StyleBoxTexture Hover, StyleBoxTexture Pressed) BuildCircleStyleTriplet(
        string normalPath, string pressedPath, Color hoverModulate)
    {
        var texNorm = UiIcons.Load(normalPath);
        var texPress = UiIcons.Load(pressedPath) ?? texNorm;
        return (
            new StyleBoxTexture { Texture = texNorm },
            new StyleBoxTexture { Texture = texNorm, ModulateColor = hoverModulate },
            new StyleBoxTexture { Texture = texPress }
        );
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

        if (!IsSelfAlive() || !IsNodeAlive(_switch))
            return;

        _weaponInfoInitialized = true;
        _lastPrimaryWeaponId = resolvedPrimary;
        _lastSecondaryWeaponId = secondaryWeaponId;

        _switch!.Modulate = secondaryWeaponId > 0
            ? Colors.White
            : new Color(0.75f, 0.80f, 0.88f, 0.72f);
    }

    public override void _Ready()
    {
        _joystick = GetNode<Control>("%MoveJoystick");
        _combatActions = GetNode<Control>("%CombatActions");
        _knob = GetNode<Button>("%JoystickKnob");
        _attack = GetNode<Button>("%AttackButton");
        _attackVisual = GetNodeOrNull<ButtonVisual>("%AttackButtonVisual");
        _attackIcon = _attackVisual?.GetNodeOrNull<TextureRect>("Icon");
        _switch = GetNode<Button>("%SwitchWeaponButton");
        _skill = GetNode<Button>("%SkillButton");
        _interact = GetNode<Button>("%InteractButton");
        _interact.Pressed += OnInteract;
        _interact.Hide();

        EnsurePrimaryStyleBoxes();

        _primaryHint = new Label
        {
            Name = "PrimaryHintLabel",
            MouseFilter = MouseFilterEnum.Ignore,
            HorizontalAlignment = HorizontalAlignment.Center,
            VerticalAlignment = VerticalAlignment.Bottom,
            Visible = false,
        };
        _primaryHint.AddThemeFontSizeOverride("font_size", UiPalette.FontCaption);
        _primaryHint.AddThemeConstantOverride("outline_size", 4);
        _primaryHint.AddThemeColorOverride("font_outline_color", new Color(0.04f, 0.06f, 0.10f, 0.96f));
        _attack.AddChild(_primaryHint);
        _primaryHint.SetAnchorsAndOffsetsPreset(LayoutPreset.FullRect);
        _primaryHint.OffsetBottom = -12f;
        SetPrimaryInteractKind(PrimaryInteractKind.None);

        _skillCooldownMask = new SkillCooldownMask { Name = "SkillCooldownMask" };
        _skill.AddChild(_skillCooldownMask);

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
        UpdateJoystickVisualState();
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

        var joySize = _joystick!.Size.X > 1f ? _joystick.Size : new Vector2(192f, 192f);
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
        ApplyCombatButtonAvailability();
    }

    /// <summary>屏蔽攻击/技能/切枪/交互按钮（保留左下移动摇杆，用于濒死倒地缓慢爬行）。</summary>
    public void SetCombatActionsBlocked(bool blocked)
    {
        if (_combatActionsBlocked == blocked)
            return;

        _combatActionsBlocked = blocked;
        if (blocked)
        {
            _attackMouse = false;
            _attackPressedFromPointer = false;
            RefreshAttack();
        }
        ApplyCombatButtonAvailability();
    }

    private void ApplyCombatButtonAvailability()
    {
        if (!IsSelfAlive())
            return;

        var actionsEnabled = _active && !_combatActionsBlocked;
        var combatModulate = _combatActionsBlocked ? new Color(0.55f, 0.55f, 0.60f, 0.55f) : Colors.White;
        if (IsNodeAlive(_attack)) _attack!.Disabled = !actionsEnabled;
        if (IsNodeAlive(_switch)) _switch!.Disabled = !actionsEnabled;
        if (IsNodeAlive(_skill)) _skill!.Disabled = !actionsEnabled;
        if (IsNodeAlive(_interact)) _interact!.Disabled = !actionsEnabled;
        if (IsNodeAlive(_combatActions)) _combatActions!.Modulate = combatModulate;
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
        if (!_active || _combatActionsBlocked || _inputDedup.IsActionTouched(TouchControlAction.Attack))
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
        if (!_active || _combatActionsBlocked || fromPointer || !_inputDedup.ShouldAcceptButtonPressed(TouchControlAction.Attack, NowMs))
            return;
        // Programmatic press (e.g. DevAgent click_button) on interact mode triggers one interaction cleanly.
        if (_primaryMode != PrimaryInteractKind.None)
            InteractRequested?.Invoke();
    }

    private void OnSwitch()
    {
        if (!_active || _combatActionsBlocked || !_inputDedup.ShouldAcceptButtonPressed(TouchControlAction.SwitchWeapon, NowMs))
            return;
        TriggerSwitchWeapon();
    }

    private void OnInteract()
    {
        if (!_active || _combatActionsBlocked || !_inputDedup.ShouldAcceptButtonPressed(TouchControlAction.Interact, NowMs))
            return;
        TriggerInteract();
    }

    private void OnSkill()
    {
        if (!_active || _combatActionsBlocked || !_inputDedup.ShouldAcceptButtonPressed(TouchControlAction.Skill, NowMs))
            return;
        TriggerSkill();
    }

    private void TriggerSwitchWeapon()
    {
        if (_active && !_combatActionsBlocked) SwitchWeaponRequested?.Invoke();
    }

    private void TriggerInteract()
    {
        if (_active && !_combatActionsBlocked) InteractRequested?.Invoke();
    }

    private void TriggerSkill()
    {
        if (_active && !_combatActionsBlocked) SkillRequested?.Invoke();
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
                    UpdateJoystickVisualState();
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
                UpdateJoystickVisualState();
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
                    UpdateJoystickVisualState();
                    Consume();
                }
                else if (!mouse.Pressed)
                {
                    if (_moveMouse)
                    {
                        _moveMouse = false;
                        RestoreJoystickHome();
                        SetMovement(Vector2.Zero);
                        UpdateJoystickVisualState();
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

    private void UpdateJoystickVisualState()
    {
        if (!IsNodeAlive(_joystick))
            return;
        var active = _moveTouch != null || _moveMouse;
        _joystick!.Modulate = active ? Colors.White : new Color(1f, 1f, 1f, 0.80f);
    }

    private void RefreshAttack()
    {
        var held = !_combatActionsBlocked && (_attackMouse || _inputDedup.IsActionTouched(TouchControlAction.Attack));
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
            UpdateJoystickVisualState();
        }
        else
        {
            _movement = Vector2.Zero;
        }
        RefreshAttack();
    }
}
