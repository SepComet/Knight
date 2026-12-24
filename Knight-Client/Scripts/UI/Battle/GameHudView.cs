#nullable enable
using System;
using Godot;
using SepCore.Battle;
using SepCore.Runtime.UI;
using SepCore.UI.Common;

namespace SepCore.UI.Battle;

public partial class GameHudView : UIForm
{
    public event Action<bool>? PredictionToggled;
    public event Action<bool>? InterpolationToggled;
    public event Action<bool>? TelemetryToggled;
    public event Action? NetDebugToggleRequested;

    private Button? _netDebugToggleButton;
    private Control? _netDebugBody;
    private Label? _fpsValueLabel;
    private Label? _rttValueLabel;
    private Label? _lossValueLabel;
    private Label? _reconcileValueLabel;
    private Label? _posErrorValueLabel;
    private CheckButton? _predictionToggle;
    private CheckButton? _interpolationToggle;
    private CheckButton? _telemetryToggle;
    private bool _netDebugWired;

    private Control? _bossPanel;
    private Label? _bossNameLabel;
    private ProgressBar? _bossHealthBar;
    private Label? _bossHealthText;

    private Control? _skillPanel;
    private Label? _skillNameLabel;
    private ProgressBar? _skillCooldownBar;
    private Label? _skillCooldownText;
    private Label? _buffStatusLabel;

    private Label? _goldLabel;
    private HBoxContainer? _goldBadgeHost;
    private CurrencyBadge? _goldBadge;
    private Label? _roomProgressLabel;
    private TextureRect? _doorLockIcon;
    private Label? _doorStateLabel;
    private Label? _minimapLabel;
    private DungeonMinimapControl? _minimapCanvas;
    private PanelContainer? _softHintPanel;
    private Label? _softHintLabel;
    private PanelContainer? _topBannerPanel;
    private Label? _topBannerLabel;
    private PanelContainer? _downedBannerPanel;
    private Label? _downedStatusLabel;
    private ProgressBar? _downedBleedBar;
    private ProgressBar? _downedReviveBar;
    private bool _isDowned;
    private PanelContainer? _netDebugPanel;
    private StyleBoxFlat? _netDebugCollapsedStyle;
    private HBoxContainer? _buffChipsRow;
    private uint _lastBuffFlags = uint.MaxValue;
    private bool _touchControlsVisible;

    private ProgressBar? _healthBar;
    private ProgressBar? _healthTrailBar;
    private float _healthTrailValue;
    private float _healthTrailHoldTimer;
    private float _lastHealthValue = -1f;
    private float _healthRatio = 1f;

    private ProgressBar? _bossTrailBar;
    private float _bossTrailValue;
    private float _bossTrailHoldTimer;
    private float _lastBossValue = -1f;

    private ColorRect? _lowHpVignette;
    private ShaderMaterial? _vignetteMaterial;
    private float _vignettePulseTime;
    private bool _wasSkillReady = true;

    public override void OnOpen(object? userData)
    {
        WireControls();
        Render(userData as GameHudModel ?? GameHudModel.Empty);
        RenderSkill(SkillHudModel.Default);
        RenderBoss(BossHudModel.Hidden);
        RenderDungeonProgress(DungeonProgressModel.Empty);
        RenderSoftHint(SoftHintHudModel.Hidden);
        RenderTopBanner(TopBannerHudModel.Hidden);
        RenderDowned(DownedHudModel.Hidden);
        RenderNetDebug(NetSyncDebugModel.Default);
    }

    public override void OnClose()
    {
        UnwireNetDebugControls();
    }

    public override void _UnhandledInput(InputEvent @event)
    {
        if (@event is InputEventKey key && key.Pressed && !key.Echo && key.Keycode == Key.F3)
        {
            NetDebugToggleRequested?.Invoke();
            GetViewport()?.SetInputAsHandled();
        }
    }

    public void Render(GameHudModel model)
    {
        RenderResource("Health", model.Health);
        RenderResource("Mana", model.Mana);
        RenderResource("Shield", model.Shield);
        var manaText = GetNodeOrNull<Label>("%ManaText");
        if (manaText != null)
            manaText.Modulate = model.InsufficientEnergyHint ? new Color("f87171") : Colors.White;
        GetNode<Label>("%StageLabel").Text = model.StageText;
        var playerLabel = GetNodeOrNull<Label>("%PlayerNameLabel");
        if (playerLabel != null)
        {
            playerLabel.Text = model.LoadoutText;
            playerLabel.Visible = false;
        }

        _goldLabel ??= GetNodeOrNull<Label>("%GoldLabel");
        if (_goldLabel != null)
        {
            _goldLabel.Text = model.GoldText;
            _goldLabel.Visible = false;
        }

        if (_goldBadge == null && _goldBadgeHost != null)
        {
            _goldBadge = new CurrencyBadge(CurrencyKind.DungeonGold, iconSizePx: 22, fontSizePx: UiPalette.FontBody, outlineSizePx: 4);
            _goldBadgeHost.AddChild(_goldBadge);
        }
        _goldBadge?.SetBalance(CurrencyKind.DungeonGold, model.Gold);
    }

    public void SetTouchControlsVisible(bool visible)
    {
        _touchControlsVisible = visible;
        WireControls();
        if (_skillPanel != null)
            _skillPanel.Visible = !visible;
    }

    public void RenderSkill(SkillHudModel model)
    {
        WireControls();
        if (_skillNameLabel != null)
            _skillNameLabel.Text = model.SkillName;

        var total = float.IsFinite(model.CooldownTotal) && model.CooldownTotal > 0f ? model.CooldownTotal : 1f;
        var rem = float.IsFinite(model.CooldownRemaining) ? Math.Clamp(model.CooldownRemaining, 0f, total) : 0f;
        if (_skillCooldownBar != null)
        {
            _skillCooldownBar.MaxValue = total;
            _skillCooldownBar.Value = total - rem;
        }
        if (_skillCooldownText != null)
        {
            _skillCooldownText.Text = model.StatusText;
            _skillCooldownText.Modulate = model.IsReady ? new Color("86efac") : new Color("fde047");
        }
        if (model.IsReady && !_wasSkillReady && _skillCooldownBar != null)
        {
            _skillCooldownBar.PivotOffset = _skillCooldownBar.Size * 0.5f;
            var tween = _skillCooldownBar.CreateTween();
            tween.TweenProperty(_skillCooldownBar, "scale", new Vector2(1.08f, 1.25f), 0.08f);
            tween.TweenProperty(_skillCooldownBar, "scale", Vector2.One, 0.14f);
        }
        _wasSkillReady = model.IsReady;
        RenderBuffChips(model.StatusFlags);
        if (_buffStatusLabel != null)
        {
            var flags = model.StatusFlags;
            var buffText = "";
            if ((flags & GameCatalog.StatusFlagInvulnerable) != 0) buffText += "[无敌] ";
            if ((flags & GameCatalog.StatusFlagShield) != 0) buffText += "[护盾] ";
            _buffStatusLabel.Text = buffText.Trim();
            _buffStatusLabel.Visible = false;
        }
    }

    private void RenderBuffChips(uint flags)
    {
        if (_buffChipsRow == null || _lastBuffFlags == flags)
            return;

        _lastBuffFlags = flags;
        foreach (var child in _buffChipsRow.GetChildren())
        {
            _buffChipsRow.RemoveChild(child);
            child.QueueFree();
        }

        if ((flags & GameCatalog.StatusFlagInvulnerable) != 0)
            _buffChipsRow.AddChild(new StatBadge(UiStatKind.TrophyGold, "无敌", 16, UiPalette.FontCaption));
        if ((flags & GameCatalog.StatusFlagShield) != 0)
            _buffChipsRow.AddChild(new StatBadge(UiStatKind.Shield, "护盾", 16, UiPalette.FontCaption));

        _buffChipsRow.Visible = _buffChipsRow.GetChildCount() > 0;
    }

    public void RenderBoss(BossHudModel model)
    {
        WireControls();
        if (_bossPanel == null)
            return;

        _bossPanel.Visible = model.Visible;
        UpdateTopBannerOffset();
        if (!model.Visible)
            return;

        if (_bossNameLabel != null)
        {
            _bossNameLabel.Text = model.DisplayTitle;
            _bossNameLabel.Modulate = model.IsPhase2 ? new Color("ff5c8a") : new Color("fca5a5");
        }

        var maxHp = Math.Max(1, model.MaxHp);
        var curHp = Math.Clamp(model.CurrentHp, 0, maxHp);
        if (_bossHealthBar != null)
        {
            _bossHealthBar.MaxValue = maxHp;
            _bossHealthBar.Value = curHp;
            _bossHealthBar.Modulate = model.IsPhase2 ? new Color("ff2e63") : Colors.White;
            UpdateTrailOnValue(_bossHealthBar, _bossTrailBar, curHp, maxHp,
                ref _bossTrailValue, ref _bossTrailHoldTimer, ref _lastBossValue);
        }
        if (_bossHealthText != null)
            _bossHealthText.Text = $"{curHp} / {maxHp}";
    }

    public void RenderDungeonProgress(DungeonProgressModel model)
    {
        WireControls();
        if (_roomProgressLabel != null)
        {
            _roomProgressLabel.Text = model.ProgressText;
            _roomProgressLabel.Visible = false;
        }
        if (_doorLockIcon != null)
            _doorLockIcon.Visible = false;
        if (_doorStateLabel != null)
        {
            _doorStateLabel.Text = model.DoorText;
            _doorStateLabel.Visible = false;
        }
        if (_minimapLabel != null)
        {
            _minimapLabel.Text = model.MinimapText;
            _minimapLabel.Visible = false;
        }

        if (_minimapCanvas != null)
        {
            _minimapCanvas.Visible = true;
            _minimapCanvas.SetDoorOpen(model.DoorOpen);
            _minimapCanvas.SetModel(model.HasGridMinimap
                ? model.Minimap
                : BuildLinearMinimapFallback(model));
        }
    }

    public void RenderSoftHint(SoftHintHudModel model)
    {
        WireControls();
        if (_softHintPanel == null || _softHintLabel == null)
            return;

        var show = model.Visible && !string.IsNullOrWhiteSpace(model.Message);
        _softHintPanel.Visible = show;
        if (!show)
        {
            _softHintLabel.Text = "";
            return;
        }

        _softHintLabel.Text = model.Message;
        var tint = string.IsNullOrWhiteSpace(model.ColorHex)
            ? new Color("e2e8f0")
            : new Color(model.ColorHex);
        _softHintLabel.Modulate = tint;
    }

    public void RenderTopBanner(TopBannerHudModel model)
    {
        WireControls();
        if (_topBannerPanel == null || _topBannerLabel == null)
            return;

        var show = model.Visible && !string.IsNullOrWhiteSpace(model.Message);
        _topBannerPanel.Visible = show;
        if (!show)
        {
            _topBannerLabel.Text = "";
            return;
        }

        UpdateTopBannerOffset();
        _topBannerLabel.Text = model.Message;
        var tint = string.IsNullOrWhiteSpace(model.ColorHex)
            ? new Color("fde047")
            : new Color(model.ColorHex);
        _topBannerLabel.Modulate = tint;
    }

    public void RenderDowned(DownedHudModel model)
    {
        WireControls();
        _isDowned = model.IsDowned;
        if (_downedBannerPanel == null)
            return;

        _downedBannerPanel.Visible = model.IsDowned;
        if (!model.IsDowned)
            return;

        if (_downedStatusLabel != null)
        {
            _downedStatusLabel.Text = model.StatusText;
            _downedStatusLabel.Modulate = model.IsBeingRevived ? new Color("86efac") : new Color("fca5a5");
        }

        if (_downedBleedBar != null)
        {
            _downedBleedBar.MaxValue = 1.0;
            _downedBleedBar.Value = model.SafeDownedRatio;
        }

        if (_downedReviveBar != null)
        {
            _downedReviveBar.Visible = model.IsBeingRevived;
            _downedReviveBar.MaxValue = 1.0;
            _downedReviveBar.Value = model.SafeReviveRatio;
        }
    }

    private void UpdateTopBannerOffset()
    {
        if (_topBannerPanel == null)
            return;
        var bossVisible = _bossPanel != null && _bossPanel.Visible;
        var top = bossVisible ? 100f : 22f;
        _topBannerPanel.OffsetTop = top;
        _topBannerPanel.OffsetBottom = top + 40f;
    }

    private static DungeonMinimapModel BuildLinearMinimapFallback(DungeonProgressModel model)
    {
        var count = Math.Max(1, Math.Max(model.TotalRooms, model.MapSequence.Count));
        var curIdx = Math.Clamp(model.RoomIndex, 0, count - 1);
        var nodes = new DungeonMinimapNode[count];
        for (var i = 0; i < count; i++)
        {
            var mapId = i < model.MapSequence.Count ? model.MapSequence[i] : 0u;
            var role = mapId == 9 ? DungeonRoomRole.Boss
                : (i == 0 ? DungeonRoomRole.Start : (i == count - 1 ? DungeonRoomRole.Portal : DungeonRoomRole.Normal));
            var doors = DungeonDoorMask.None;
            if (i > 0) doors |= DungeonDoorMask.West;
            if (i < count - 1) doors |= DungeonDoorMask.East;
            nodes[i] = new DungeonMinimapNode(
                NodeId: (uint)(i + 1),
                GridX: i,
                GridY: 0,
                MapId: mapId,
                Role: role,
                DoorsMask: doors,
                Visited: i <= curIdx,
                Cleared: i < curIdx || (i == curIdx && model.DoorOpen));
        }
        return new DungeonMinimapModel(1, 1, 3, (uint)(curIdx + 1), Array.AsReadOnly(nodes));
    }

    public void RenderNetDebug(NetSyncDebugModel model)
    {
        WireControls();
        if (_netDebugToggleButton == null)
            return;

        _netDebugToggleButton.Text = model.Expanded ? "F3 网络诊断 ▼" : "F3 网络诊断 ▶";
        if (_netDebugBody != null)
            _netDebugBody.Visible = model.Expanded;
        if (_netDebugPanel != null)
        {
            if (model.Expanded)
            {
                _netDebugPanel.RemoveThemeStyleboxOverride("panel");
                _netDebugPanel.ThemeTypeVariation = UiPalette.VarCardPanel;
            }
            else
            {
                _netDebugCollapsedStyle ??= new StyleBoxFlat
                {
                    BgColor = new Color(0.043f, 0.059f, 0.094f, 0.88f),
                    BorderColor = new Color(0.161f, 0.216f, 0.322f, 0.95f),
                    BorderWidthLeft = 2,
                    BorderWidthTop = 2,
                    BorderWidthRight = 2,
                    BorderWidthBottom = 2,
                    AntiAliasing = false,
                    ContentMarginLeft = 10f,
                    ContentMarginRight = 10f,
                    ContentMarginTop = 3f,
                    ContentMarginBottom = 3f,
                };
                _netDebugPanel.AddThemeStyleboxOverride("panel", _netDebugCollapsedStyle);
            }
        }

        var safeFps = float.IsFinite(model.Fps) && model.Fps >= 0f ? model.Fps : 0f;
        var safeRtt = float.IsFinite(model.RttMs) && model.RttMs >= 0f ? model.RttMs : 0f;
        var safeLoss = float.IsFinite(model.LossRate) ? Math.Clamp(model.LossRate, 0f, 1f) : 0f;
        var safeRecon = float.IsFinite(model.ReconciliationsPerSecond) && model.ReconciliationsPerSecond >= 0f
            ? model.ReconciliationsPerSecond
            : 0f;
        var safeErr = float.IsFinite(model.AveragePositionError) && model.AveragePositionError >= 0f
            ? model.AveragePositionError
            : 0f;

        if (_fpsValueLabel != null)
            _fpsValueLabel.Text = $"{safeFps:0}";
        if (_rttValueLabel != null)
            _rttValueLabel.Text = $"{safeRtt:0} ms";
        if (_lossValueLabel != null)
            _lossValueLabel.Text = $"{safeLoss * 100f:0.0}%";
        if (_reconcileValueLabel != null)
            _reconcileValueLabel.Text = $"{safeRecon:0.0} /s";
        if (_posErrorValueLabel != null)
            _posErrorValueLabel.Text = $"{safeErr:0.000} tile";

        _predictionToggle?.SetPressedNoSignal(model.PredictionEnabled);
        _interpolationToggle?.SetPressedNoSignal(model.InterpolationEnabled);
        _telemetryToggle?.SetPressedNoSignal(model.TelemetryEnabled);
    }

    private void WireControls()
    {
        if (_netDebugWired)
            return;

        _netDebugPanel = GetNodeOrNull<PanelContainer>("%NetDebugPanel");
        _netDebugToggleButton = GetNodeOrNull<Button>("%NetDebugToggleButton");
        _netDebugBody = GetNodeOrNull<Control>("%NetDebugBody");
        _fpsValueLabel = GetNodeOrNull<Label>("%FpsValueLabel");
        _rttValueLabel = GetNodeOrNull<Label>("%RttValueLabel");
        _lossValueLabel = GetNodeOrNull<Label>("%LossValueLabel");
        _reconcileValueLabel = GetNodeOrNull<Label>("%ReconcileValueLabel");
        _posErrorValueLabel = GetNodeOrNull<Label>("%PosErrorValueLabel");
        _predictionToggle = GetNodeOrNull<CheckButton>("%PredictionToggle");
        _interpolationToggle = GetNodeOrNull<CheckButton>("%InterpolationToggle");
        if ((_telemetryToggle == null || !IsInstanceValid(_telemetryToggle)) && _netDebugBody != null)
        {
            var toggle = new CheckButton
            {
                Name = "TelemetryToggle",
                Text = "遥测上报",
                ButtonPressed = false,
            };
            toggle.AddThemeFontSizeOverride("font_size", 15);
            _netDebugBody.AddChild(toggle);
            _telemetryToggle = toggle;
        }

        _bossPanel = GetNodeOrNull<Control>("%BossPanel");
        _bossNameLabel = GetNodeOrNull<Label>("%BossNameLabel");
        _bossHealthBar = GetNodeOrNull<ProgressBar>("%BossHealthBar");
        _bossHealthText = GetNodeOrNull<Label>("%BossHealthText");
        _healthBar = GetNodeOrNull<ProgressBar>("%HealthBar");

        if (_healthBar != null && _healthTrailBar == null)
            _healthTrailBar = CreateTrailBar(_healthBar, new Color("fde68a"));
        if (_bossHealthBar != null && _bossTrailBar == null)
            _bossTrailBar = CreateTrailBar(_bossHealthBar, new Color("fecaca"));
        EnsureLowHpVignette();

        _skillPanel = GetNodeOrNull<Control>("%SkillPanel");
        if (_skillPanel != null)
            _skillPanel.Visible = !_touchControlsVisible;
        _skillNameLabel = GetNodeOrNull<Label>("%SkillNameLabel");
        _skillCooldownBar = GetNodeOrNull<ProgressBar>("%SkillCooldownBar");
        _skillCooldownText = GetNodeOrNull<Label>("%SkillCooldownText");
        _buffStatusLabel = GetNodeOrNull<Label>("%BuffStatusLabel");

        _buffChipsRow = GetNodeOrNull<HBoxContainer>("%BuffChipsRow");
        _goldLabel = GetNodeOrNull<Label>("%GoldLabel");
        _goldBadgeHost = GetNodeOrNull<HBoxContainer>("%GoldBadgeHost");
        _roomProgressLabel = GetNodeOrNull<Label>("%RoomProgressLabel");
        _doorLockIcon = GetNodeOrNull<TextureRect>("%DoorLockIcon");
        _doorStateLabel = GetNodeOrNull<Label>("%DoorStateLabel");
        _minimapLabel = GetNodeOrNull<Label>("%MinimapLabel");
        _minimapCanvas = GetNodeOrNull<DungeonMinimapControl>("%MinimapCanvas");
        _softHintPanel = GetNodeOrNull<PanelContainer>("%SoftHintPanel");
        _softHintLabel = GetNodeOrNull<Label>("%SoftHintLabel");
        EnsureDynamicTacticalPanels();

        if (_netDebugToggleButton != null)
            _netDebugToggleButton.Pressed += OnNetDebugTogglePressed;
        if (_predictionToggle != null)
            _predictionToggle.Toggled += OnPredictionToggled;
        if (_interpolationToggle != null)
            _interpolationToggle.Toggled += OnInterpolationToggled;
        if (_telemetryToggle != null && IsInstanceValid(_telemetryToggle))
            _telemetryToggle.Toggled += OnTelemetryToggled;

        _netDebugWired = true;
    }

    private void UnwireNetDebugControls()
    {
        if (!_netDebugWired)
            return;

        if (_netDebugToggleButton != null)
            _netDebugToggleButton.Pressed -= OnNetDebugTogglePressed;
        if (_predictionToggle != null)
            _predictionToggle.Toggled -= OnPredictionToggled;
        if (_interpolationToggle != null)
            _interpolationToggle.Toggled -= OnInterpolationToggled;
        if (_telemetryToggle != null && IsInstanceValid(_telemetryToggle))
            _telemetryToggle.Toggled -= OnTelemetryToggled;

        _netDebugWired = false;
    }

    private void OnNetDebugTogglePressed() => NetDebugToggleRequested?.Invoke();
    private void OnPredictionToggled(bool toggledOn) => PredictionToggled?.Invoke(toggledOn);
    private void OnInterpolationToggled(bool toggledOn) => InterpolationToggled?.Invoke(toggledOn);
    private void OnTelemetryToggled(bool toggledOn) => TelemetryToggled?.Invoke(toggledOn);

    private void RenderResource(string name, ResourceValue resource)
    {
        var bar = GetNode<ProgressBar>("%" + name + "Bar");
        // Godot requires a nonzero range; the display still reports the real zero maximum.
        var maxVal = resource.SafeMaximum > 0 ? resource.SafeMaximum : 1;
        bar.MaxValue = maxVal;
        bar.Value = resource.SafeCurrent;
        GetNode<Label>("%" + name + "Text").Text = $"{resource.SafeCurrent:0.##} / {resource.SafeMaximum:0.##}";

        if (name == "Health")
        {
            var cur = (float)resource.SafeCurrent;
            var max = (float)maxVal;
            _healthRatio = resource.SafeMaximum > 0 ? Math.Clamp(cur / (float)resource.SafeMaximum, 0f, 1f) : 1f;
            UpdateTrailOnValue(bar, _healthTrailBar, cur, max,
                ref _healthTrailValue, ref _healthTrailHoldTimer, ref _lastHealthValue);
        }
    }

    public override void _Process(double delta)
    {
        var dt = (float)Math.Clamp(delta, 0.0, 0.1);
        TickTrail(_healthBar, _healthTrailBar, ref _healthTrailValue, ref _healthTrailHoldTimer, dt);
        TickTrail(_bossHealthBar, _bossTrailBar, ref _bossTrailValue, ref _bossTrailHoldTimer, dt);

        if (_vignetteMaterial != null)
        {
            var targetIntensity = _isDowned
                ? 0.72f
                : (_healthRatio is > 0f and <= 0.30f
                    ? (1f - _healthRatio / 0.30f) * 0.45f + 0.25f
                    : 0f);
            if (targetIntensity > 0f)
            {
                _vignettePulseTime += dt * (_isDowned ? 6.4f : 5.2f);
                var pulse = 0.75f + 0.25f * MathF.Sin(_vignettePulseTime);
                _vignetteMaterial.SetShaderParameter("intensity", targetIntensity * pulse);
            }
            else
            {
                _vignetteMaterial.SetShaderParameter("intensity", 0f);
            }
        }
    }

    private void EnsureDynamicTacticalPanels()
    {
        if (_topBannerPanel == null || !IsInstanceValid(_topBannerPanel))
        {
            var panel = new PanelContainer
            {
                Name = "TopBannerPanel",
                Visible = false,
                MouseFilter = MouseFilterEnum.Ignore,
                AnchorLeft = 0.5f,
                AnchorRight = 0.5f,
                AnchorTop = 0f,
                AnchorBottom = 0f,
                OffsetLeft = -210f,
                OffsetRight = 210f,
                OffsetTop = 22f,
                OffsetBottom = 62f,
                GrowHorizontal = GrowDirection.Both,
            };
            panel.AddThemeStyleboxOverride("panel", new StyleBoxFlat
            {
                BgColor = new Color(0.05f, 0.07f, 0.12f, 0.88f),
                BorderColor = new Color(0.95f, 0.72f, 0.25f, 0.92f),
                BorderWidthLeft = 2,
                BorderWidthTop = 2,
                BorderWidthRight = 2,
                BorderWidthBottom = 2,
                AntiAliasing = false,
                ContentMarginLeft = 14f,
                ContentMarginRight = 14f,
                ContentMarginTop = 6f,
                ContentMarginBottom = 6f,
            });
            var label = new Label
            {
                Name = "TopBannerLabel",
                HorizontalAlignment = HorizontalAlignment.Center,
                VerticalAlignment = VerticalAlignment.Center,
                MouseFilter = MouseFilterEnum.Ignore,
            };
            label.AddThemeFontSizeOverride("font_size", 18);
            label.AddThemeConstantOverride("outline_size", 4);
            label.AddThemeColorOverride("font_outline_color", new Color(0.04f, 0.05f, 0.08f, 0.95f));
            panel.AddChild(label);
            AddChild(panel);
            _topBannerPanel = panel;
            _topBannerLabel = label;
        }

        if (_downedBannerPanel == null || !IsInstanceValid(_downedBannerPanel))
        {
            var panel = new PanelContainer
            {
                Name = "DownedBannerPanel",
                Visible = false,
                MouseFilter = MouseFilterEnum.Ignore,
                AnchorLeft = 0.5f,
                AnchorRight = 0.5f,
                AnchorTop = 1f,
                AnchorBottom = 1f,
                OffsetLeft = -230f,
                OffsetRight = 230f,
                OffsetTop = -152f,
                OffsetBottom = -86f,
                GrowHorizontal = GrowDirection.Both,
                GrowVertical = GrowDirection.Begin,
            };
            panel.AddThemeStyleboxOverride("panel", new StyleBoxFlat
            {
                BgColor = new Color(0.16f, 0.04f, 0.06f, 0.92f),
                BorderColor = new Color(0.94f, 0.27f, 0.27f, 0.95f),
                BorderWidthLeft = 2,
                BorderWidthTop = 2,
                BorderWidthRight = 2,
                BorderWidthBottom = 2,
                AntiAliasing = false,
                ContentMarginLeft = 14f,
                ContentMarginRight = 14f,
                ContentMarginTop = 8f,
                ContentMarginBottom = 8f,
            });
            var vbox = new VBoxContainer
            {
                MouseFilter = MouseFilterEnum.Ignore,
            };
            vbox.AddThemeConstantOverride("separation", 5);

            var status = new Label
            {
                Name = "DownedStatusLabel",
                Text = "濒死倒地 · 等待队友靠近救援（可缓慢爬行）",
                HorizontalAlignment = HorizontalAlignment.Center,
                VerticalAlignment = VerticalAlignment.Center,
                MouseFilter = MouseFilterEnum.Ignore,
            };
            status.AddThemeFontSizeOverride("font_size", 16);
            status.AddThemeConstantOverride("outline_size", 3);
            status.AddThemeColorOverride("font_outline_color", new Color(0.05f, 0.04f, 0.06f, 0.96f));
            vbox.AddChild(status);

            var bleedBar = new ProgressBar
            {
                Name = "DownedBleedBar",
                ShowPercentage = false,
                MouseFilter = MouseFilterEnum.Ignore,
                CustomMinimumSize = new Vector2(0f, 8f),
                MaxValue = 1.0,
                Value = 1.0,
            };
            bleedBar.AddThemeStyleboxOverride("background", new StyleBoxFlat
            {
                BgColor = new Color(0.10f, 0.04f, 0.06f, 0.95f),
                AntiAliasing = false,
            });
            bleedBar.AddThemeStyleboxOverride("fill", new StyleBoxFlat
            {
                BgColor = new Color("ef4444"),
                AntiAliasing = false,
            });
            vbox.AddChild(bleedBar);

            var reviveBar = new ProgressBar
            {
                Name = "DownedReviveBar",
                Visible = false,
                ShowPercentage = false,
                MouseFilter = MouseFilterEnum.Ignore,
                CustomMinimumSize = new Vector2(0f, 8f),
                MaxValue = 1.0,
                Value = 0.0,
            };
            reviveBar.AddThemeStyleboxOverride("background", new StyleBoxFlat
            {
                BgColor = new Color(0.04f, 0.11f, 0.08f, 0.95f),
                AntiAliasing = false,
            });
            reviveBar.AddThemeStyleboxOverride("fill", new StyleBoxFlat
            {
                BgColor = new Color("4ade80"),
                AntiAliasing = false,
            });
            vbox.AddChild(reviveBar);

            panel.AddChild(vbox);
            AddChild(panel);
            _downedBannerPanel = panel;
            _downedStatusLabel = status;
            _downedBleedBar = bleedBar;
            _downedReviveBar = reviveBar;
        }
    }

    private static ProgressBar? CreateTrailBar(ProgressBar foregroundBar, Color trailColor)
    {
        var parent = foregroundBar.GetParent();
        if (parent == null)
            return null;

        var trail = new ProgressBar
        {
            Name = foregroundBar.Name + "Trail",
            ShowPercentage = false,
            MouseFilter = MouseFilterEnum.Ignore,
            SizeFlagsHorizontal = foregroundBar.SizeFlagsHorizontal,
            SizeFlagsVertical = foregroundBar.SizeFlagsVertical,
            CustomMinimumSize = foregroundBar.CustomMinimumSize,
            AnchorLeft = foregroundBar.AnchorLeft,
            AnchorTop = foregroundBar.AnchorTop,
            AnchorRight = foregroundBar.AnchorRight,
            AnchorBottom = foregroundBar.AnchorBottom,
            OffsetLeft = foregroundBar.OffsetLeft,
            OffsetTop = foregroundBar.OffsetTop,
            OffsetRight = foregroundBar.OffsetRight,
            OffsetBottom = foregroundBar.OffsetBottom,
            MaxValue = foregroundBar.MaxValue,
            Value = foregroundBar.Value,
        };

        var bgStyle = foregroundBar.GetThemeStylebox("background")?.Duplicate() as StyleBox
            ?? new StyleBoxFlat { BgColor = new Color(0.035f, 0.051f, 0.086f, 0.92f), AntiAliasing = false };
        trail.AddThemeStyleboxOverride("background", bgStyle);
        var fillTex = UiIcons.Load("res://Textures/UI/Theme/bar_fill_white.png");
        StyleBox trailFill = fillTex != null
            ? new StyleBoxTexture
            {
                Texture = fillTex,
                TextureMarginLeft = 4f,
                TextureMarginTop = 4f,
                TextureMarginRight = 4f,
                TextureMarginBottom = 4f,
                ModulateColor = trailColor,
            }
            : new StyleBoxFlat { BgColor = trailColor, AntiAliasing = false };
        trail.AddThemeStyleboxOverride("fill", trailFill);
        foregroundBar.AddThemeStyleboxOverride("background", new StyleBoxEmpty());

        var container = foregroundBar.GetParent();
        if (container is Control)
        {
            // Place trail behind foreground in the same rect if parent is not a BoxContainer;
            // if parent IS a BoxContainer, add trail inside foregroundBar with ShowBehindParent!
            if (container is BoxContainer)
            {
                trail.SetAnchorsPreset(LayoutPreset.FullRect);
                trail.OffsetLeft = 0;
                trail.OffsetTop = 0;
                trail.OffsetRight = 0;
                trail.OffsetBottom = 0;
                trail.ShowBehindParent = true;
                foregroundBar.AddChild(trail);
                return trail;
            }
            parent.AddChild(trail);
            parent.MoveChild(trail, foregroundBar.GetIndex());
            return trail;
        }
        return null;
    }

    private static void UpdateTrailOnValue(
        ProgressBar fg, ProgressBar? trail, float current, float max,
        ref float trailValue, ref float holdTimer, ref float lastValue)
    {
        if (trail == null)
            return;

        trail.MaxValue = max;
        if (lastValue < 0f || current >= lastValue)
        {
            trailValue = current;
            trail.Value = current;
            holdTimer = 0f;
        }
        else if (current < lastValue)
        {
            if (trailValue < lastValue)
                trailValue = lastValue;
            holdTimer = 0.26f;
        }
        lastValue = current;
    }

    private static void TickTrail(ProgressBar? fg, ProgressBar? trail, ref float trailValue, ref float holdTimer, float dt)
    {
        if (fg == null || trail == null)
            return;

        var target = (float)fg.Value;
        if (trailValue <= target)
        {
            trailValue = target;
            trail.Value = target;
            return;
        }

        if (holdTimer > 0f)
        {
            holdTimer = Math.Max(0f, holdTimer - dt);
            return;
        }

        var speed = Math.Max(20f, (float)fg.MaxValue * 0.65f);
        trailValue = Math.Max(target, trailValue - speed * dt);
        trail.Value = trailValue;
    }

    private void EnsureLowHpVignette()
    {
        if (_lowHpVignette != null)
            return;

        var shader = new Shader
        {
            Code = """
                shader_type canvas_item;
                uniform float intensity : hint_range(0.0, 1.0) = 0.0;
                void fragment() {
                    vec2 d = UV - vec2(0.5);
                    float dist = length(d) * 1.4142;
                    float edge = smoothstep(0.48, 1.0, dist);
                    COLOR = vec4(0.9, 0.08, 0.12, edge * intensity);
                }
                """
        };
        _vignetteMaterial = new ShaderMaterial { Shader = shader };
        _lowHpVignette = new ColorRect
        {
            Name = "LowHpVignette",
            MouseFilter = MouseFilterEnum.Ignore,
            ZIndex = -1,
            Material = _vignetteMaterial,
        };
        _lowHpVignette.SetAnchorsPreset(LayoutPreset.FullRect);
        AddChild(_lowHpVignette);
        MoveChild(_lowHpVignette, 0);
    }
}
