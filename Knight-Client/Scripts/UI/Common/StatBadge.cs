#nullable enable
using Godot;

namespace SepCore.UI.Common;

/// <summary>
/// 通用属性/状态符号芯片（[像素小图标] + 数值），替代“HP 100 · 移速 5.0 · 伤害 +10%”等文字堆砌。
/// </summary>
public partial class StatBadge : HBoxContainer
{
    private MarginContainer? _iconHolder;
    private TextureRect? _iconRect;
    private Label? _valueLabel;
    private UiStatKind _kind;
    private int _iconSizePx = 18;
    private int _fontSizePx = UiPalette.FontBody;

    public UiStatKind Kind => _kind;
    public string ValueText => _valueLabel?.Text ?? "";

    public StatBadge()
    {
    }

    public StatBadge(UiStatKind kind, string valueText, int iconSizePx = 18, int fontSizePx = UiPalette.FontBody)
    {
        _kind = kind;
        _iconSizePx = iconSizePx;
        _fontSizePx = fontSizePx;
        SetValue(kind, valueText, iconSizePx, fontSizePx);
    }

    public void SetValue(UiStatKind kind, string valueText, int iconSizePx = 18, int fontSizePx = UiPalette.FontBody)
    {
        _kind = kind;
        _iconSizePx = iconSizePx;
        _fontSizePx = fontSizePx;
        EnsureBuilt();

        _iconHolder?.AddThemeConstantOverride("margin_top", UiIcons.ResolveInlineIconTopOffset(_fontSizePx));
        _iconRect!.CustomMinimumSize = new Vector2(_iconSizePx, _iconSizePx);
        _iconRect.Texture = UiIcons.Load(UiIcons.GetStatIconPath(kind));

        _valueLabel!.Text = valueText;
        _valueLabel.AddThemeFontSizeOverride("font_size", _fontSizePx);
        _valueLabel.Modulate = UiPalette.ResolveStatColor(kind);
    }

    private void EnsureBuilt()
    {
        if (_iconRect != null && _valueLabel != null)
            return;

        MouseFilter = MouseFilterEnum.Ignore;
        TextureFilter = TextureFilterEnum.Nearest;
        AddThemeConstantOverride("separation", 5);

        _iconHolder = UiIcons.CreateInlineIcon(UiIcons.GetStatIconPath(_kind), _iconSizePx, _fontSizePx, out _iconRect);
        AddChild(_iconHolder);

        _valueLabel = new Label
        {
            VerticalAlignment = VerticalAlignment.Center,
            MouseFilter = MouseFilterEnum.Ignore,
        };
        _valueLabel.AddThemeFontSizeOverride("font_size", _fontSizePx);
        AddChild(_valueLabel);
    }
}
