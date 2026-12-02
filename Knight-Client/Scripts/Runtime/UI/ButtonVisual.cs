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

    private Button _button = null!;
    private Label _label = null!;
    private Panel _focus = null!;
    private BaseButton.DrawMode _lastDrawMode = BaseButton.DrawMode.Normal;
    private Tween? _scaleTween;

    public override void _Ready()
    {
        _button = GetParent<Button>();
        _label = GetNode<Label>(new NodePath(CaptionName));
        _focus = GetNode<Panel>("Focus");
        _button.Draw += Refresh;
        _button.ThemeChanged += Refresh;
        _button.Resized += UpdatePivot;
        UpdatePivot();
        Refresh();
    }

    public override void _ExitTree()
    {
        _button.Draw -= Refresh;
        _button.ThemeChanged -= Refresh;
        _button.Resized -= UpdatePivot;
        _scaleTween?.Kill();
    }

    private void UpdatePivot()
    {
        if (IsInstanceValid(_button))
            _button.PivotOffset = _button.Size * 0.5f;
    }

    private void Refresh()
    {
        var state = _button.GetDrawMode();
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
        AddThemeStyleboxOverride("panel", customStyle ?? NormalStyle ?? GetThemeStylebox(styleName, StyleType));
        var colorName = styleName == "normal" ? "font_color" : $"font_{styleName}_color";
        var colorsType = HasThemeColor(colorName, StyleType) ? StyleType : new StringName("Button");
        _label.AddThemeColorOverride("font_color", GetThemeColor(colorName, colorsType));
        // Textured circular controls use their hover appearance for focus.
        // An opaque focus texture would cover the icon and the pressed state.
        _focus.Visible = _button.HasFocus() && NormalStyle == null;
        _focus.AddThemeStyleboxOverride("panel", FocusStyle ?? GetThemeStylebox("focus", StyleType));

        if (!Engine.IsEditorHint() && EnableMotionAndSound && state != _lastDrawMode)
        {
            OnDrawModeChanged(_lastDrawMode, state);
            _lastDrawMode = state;
        }
    }

    private void OnDrawModeChanged(BaseButton.DrawMode previous, BaseButton.DrawMode next)
    {
        UpdatePivot();
        var targetScale = next switch
        {
            BaseButton.DrawMode.Pressed or BaseButton.DrawMode.HoverPressed => new Vector2(0.94f, 0.94f),
            BaseButton.DrawMode.Hover => new Vector2(1.04f, 1.04f),
            _ => Vector2.One
        };

        _scaleTween?.Kill();
        _scaleTween = _button.CreateTween();
        _scaleTween.SetTrans(Tween.TransitionType.Back).SetEase(Tween.EaseType.Out);
        _scaleTween.TweenProperty(_button, "scale", targetScale, 0.09f);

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
