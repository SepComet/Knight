#nullable enable
using System.Collections.Generic;
using Godot;

namespace SepCore.Runtime.UI;

/// <summary>Draws button state on a child panel; the parent Button owns input only.</summary>
[Tool]
public partial class ButtonVisual : Panel
{
    private const string HoverSfxPath = "res://Textures/Ninja Adventure - Asset Pack/Audio/Sounds/Menu/Move1.wav";
    private const string ClickSfxPath = "res://Textures/Ninja Adventure - Asset Pack/Audio/Sounds/Menu/Accept.wav";

    private static AudioStreamPlayer? _sfxPlayer;
    private static readonly Dictionary<string, AudioStream?> _sfxCache = new();

    [Export] public StringName StyleType { get; set; } = "PrimaryButton";
    [Export] public StringName CaptionName { get; set; } = "Label";
    [Export] public StyleBox? NormalStyle { get; set; }
    [Export] public StyleBox? HoverStyle { get; set; }
    [Export] public StyleBox? PressedStyle { get; set; }
    [Export] public StyleBox? DisabledStyle { get; set; }
    [Export] public StyleBox? FocusStyle { get; set; }
    [Export] public bool EnableMotionAndSound { get; set; } = true;
    [Export] public float PressedContentOffsetY { get; set; } = 2f;

    private Button? _button;
    private Label? _label;
    private Control? _icon;
    private Panel? _focus;
    private float _labelBaseTop;
    private float _labelBaseBottom;
    private bool _capturedLabelOffsets;
    private Vector2 _iconBasePos;
    private bool _capturedIconPos;
    private BaseButton.DrawMode _lastDrawMode = BaseButton.DrawMode.Normal;
    private Tween? _scaleTween;

    public override void _Ready()
    {
        _button = GetParentOrNull<Button>();
        if (_button == null)
            return;

        _label = GetNodeOrNull<Label>(new NodePath(CaptionName));
        _icon = GetNodeOrNull<Control>("Icon");
        _focus = GetNodeOrNull<Panel>("Focus");

        if (_label != null)
        {
            _labelBaseTop = _label.OffsetTop;
            _labelBaseBottom = _label.OffsetBottom;
            _capturedLabelOffsets = true;
        }

        if (_icon != null)
        {
            _iconBasePos = _icon.Position;
            _capturedIconPos = true;
        }

        _button.Draw += Refresh;
        _button.ThemeChanged += Refresh;
        _button.Resized += UpdatePivot;
        UpdatePivot();
        Refresh();
    }

    public override void _ExitTree()
    {
        if (_button != null && IsInstanceValid(_button))
        {
            _button.Draw -= Refresh;
            _button.ThemeChanged -= Refresh;
            _button.Resized -= UpdatePivot;
        }
        _scaleTween?.Kill();
    }

    private void UpdatePivot()
    {
        if (_button != null && IsInstanceValid(_button))
            _button.PivotOffset = _button.Size * 0.5f;
    }

    private bool UsesPixelPressSink()
    {
        if (NormalStyle != null)
            return false;
        var st = StyleType.ToString();
        return st is "PrimaryButton" or "SecondaryButton" or "DangerButton";
    }

    private void ApplyPressedContentSink(bool pressed)
    {
        var dy = UsesPixelPressSink()
            ? (pressed ? -2f + PressedContentOffsetY : -2f)
            : 0f;
        if (_label != null && _capturedLabelOffsets)
        {
            _label.OffsetTop = _labelBaseTop + dy;
            _label.OffsetBottom = _labelBaseBottom + dy;
        }
        if (_icon != null && _capturedIconPos)
        {
            _icon.Position = _iconBasePos + new Vector2(0f, dy);
        }
    }

    public void RefreshAppearance() => Refresh();

    private void Refresh()
    {
        if (_button == null || !IsInstanceValid(_button))
            return;

        var state = _button.GetDrawMode();
        var isPressed = state is BaseButton.DrawMode.Pressed or BaseButton.DrawMode.HoverPressed;
        var styleName = state switch
        {
            BaseButton.DrawMode.Disabled => "disabled",
            BaseButton.DrawMode.Pressed or BaseButton.DrawMode.HoverPressed => "pressed",
            BaseButton.DrawMode.Hover => "hover",
            _ => "normal"
        };
        if (NormalStyle != null && _button.HasFocus() && styleName == "normal")
            styleName = "hover";

        var customStyle = styleName switch
        {
            "disabled" => DisabledStyle,
            "pressed" => PressedStyle,
            "hover" => HoverStyle,
            _ => NormalStyle
        };

        var fallbackType = HasThemeStylebox(styleName, StyleType) ? StyleType : new StringName("Button");
        AddThemeStyleboxOverride("panel", customStyle ?? NormalStyle ?? GetThemeStylebox(styleName, fallbackType));

        if (_label != null)
        {
            var colorName = styleName == "normal" ? "font_color" : $"font_{styleName}_color";
            var colorsType = HasThemeColor(colorName, StyleType) ? StyleType : new StringName("Button");
            _label.AddThemeColorOverride("font_color", GetThemeColor(colorName, colorsType));

            if (HasThemeColor("font_shadow_color", StyleType))
                _label.AddThemeColorOverride("font_shadow_color", GetThemeColor("font_shadow_color", StyleType));
        }

        ApplyPressedContentSink(isPressed);

        if (_focus != null)
        {
            // Textured circular controls use their hover appearance for focus.
            _focus.Visible = _button.HasFocus() && NormalStyle == null;
            var focusType = HasThemeStylebox("focus", StyleType) ? StyleType : new StringName("Button");
            _focus.AddThemeStyleboxOverride("panel", FocusStyle ?? GetThemeStylebox("focus", focusType));
        }

        if (!Engine.IsEditorHint() && EnableMotionAndSound && state != _lastDrawMode)
        {
            OnDrawModeChanged(_lastDrawMode, state);
            _lastDrawMode = state;
        }
    }

    private void OnDrawModeChanged(BaseButton.DrawMode previous, BaseButton.DrawMode next)
    {
        if (_button == null || !IsInstanceValid(_button))
            return;

        // Rectangular forged pixel buttons rely on crisp 2px sprite sink rather than subpixel scale wobble.
        if (NormalStyle != null)
        {
            UpdatePivot();
            var targetScale = next switch
            {
                BaseButton.DrawMode.Pressed or BaseButton.DrawMode.HoverPressed => new Vector2(0.95f, 0.95f),
                _ => Vector2.One
            };

            _scaleTween?.Kill();
            _scaleTween = _button.CreateTween();
            _scaleTween.SetTrans(Tween.TransitionType.Quad).SetEase(Tween.EaseType.Out);
            _scaleTween.TweenProperty(_button, "scale", targetScale, 0.07f);
        }
        else
        {
            _button.Scale = Vector2.One;
        }

        if (next is BaseButton.DrawMode.Pressed or BaseButton.DrawMode.HoverPressed
            && previous is not (BaseButton.DrawMode.Pressed or BaseButton.DrawMode.HoverPressed))
        {
            PlayUiSfx(ClickSfxPath, -10f);
        }
        else if (next == BaseButton.DrawMode.Hover && previous == BaseButton.DrawMode.Normal)
        {
            PlayUiSfx(HoverSfxPath, -16f);
        }
    }

    private void PlayUiSfx(string path, float volumeDb)
    {
        if (!ResourceLoader.Exists(path))
            return;

        if (!_sfxCache.TryGetValue(path, out var stream))
        {
            stream = GD.Load<AudioStream>(path);
            _sfxCache[path] = stream;
        }
        if (stream == null)
            return;

        if (!IsInstanceValid(_sfxPlayer))
        {
            var root = GetTree()?.Root;
            if (root == null)
                return;
            _sfxPlayer = new AudioStreamPlayer { Name = "UiButtonSfx" };
            root.CallDeferred(Node.MethodName.AddChild, _sfxPlayer);
        }

        if (_sfxPlayer.IsInsideTree())
        {
            _sfxPlayer.Stream = stream;
            _sfxPlayer.VolumeDb = volumeDb;
            _sfxPlayer.Play();
        }
    }
}
