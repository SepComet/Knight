#nullable enable
using Godot;

namespace SepCore.UI.Common;

/// <summary>
/// 标准四级像素按钮快速构造器：用于在动态代码中创建符合统一视觉规范的动作键、带货币图标标价键及无框幽灵图标键。
/// </summary>
public static class PixelButtonFactory
{
    public static Button CreateButton(string caption, StringName styleVariation, Vector2 minSize = default)
    {
        var btn = new Button
        {
            Text = caption,
            ThemeTypeVariation = styleVariation,
            CustomMinimumSize = minSize == default ? new Vector2(140f, 44f) : minSize,
            TextureFilter = CanvasItem.TextureFilterEnum.Nearest,
        };
        return btn;
    }

    /// <summary>创建内嵌货币图标的价格按钮（如：[解锁] [蓝晶Icon] 500），彻底告别“(500 蓝币)”括号文本。</summary>
    public static Button CreatePriceButton(
        string actionVerb,
        CurrencyKind currencyKind,
        long cost,
        long currentBalance,
        StringName styleVariation,
        out CurrencyBadge priceBadge,
        Vector2 minSize = default)
    {
        var affordable = currentBalance >= cost;
        var btn = new Button
        {
            Text = "",
            ThemeTypeVariation = styleVariation,
            Disabled = !affordable,
            CustomMinimumSize = minSize == default ? new Vector2(150f, 42f) : minSize,
            TextureFilter = CanvasItem.TextureFilterEnum.Nearest,
        };

        var row = new HBoxContainer
        {
            Name = "PriceContent",
            Alignment = BoxContainer.AlignmentMode.Center,
            MouseFilter = Control.MouseFilterEnum.Ignore,
        };
        row.SetAnchorsAndOffsetsPreset(Control.LayoutPreset.FullRect);
        row.AddThemeConstantOverride("separation", 8);

        var verbLabel = new Label
        {
            Text = actionVerb,
            VerticalAlignment = VerticalAlignment.Center,
            MouseFilter = Control.MouseFilterEnum.Ignore,
        };
        verbLabel.AddThemeFontSizeOverride("font_size", UiPalette.FontBody);
        verbLabel.Modulate = affordable ? UiPalette.TextPrimary : UiPalette.TextMuted;
        row.AddChild(verbLabel);

        priceBadge = new CurrencyBadge(currencyKind, iconSizePx: 20, fontSizePx: UiPalette.FontBody);
        priceBadge.SetCost(currencyKind, cost, currentBalance);
        row.AddChild(priceBadge);

        btn.AddChild(row);
        return btn;
    }

    /// <summary>创建常态无边框的幽灵像素图标按钮（用于弹窗右上角关闭 ×、刷新、顶栏工具按钮）。</summary>
    public static Button CreateGhostIconButton(
        string iconResPath,
        string tooltip = "",
        int buttonSizePx = 40,
        int iconSizePx = 20)
    {
        var btn = new Button
        {
            Text = "",
            TooltipText = tooltip,
            ThemeTypeVariation = UiPalette.VarGhostButton,
            CustomMinimumSize = new Vector2(buttonSizePx, buttonSizePx),
            TextureFilter = CanvasItem.TextureFilterEnum.Nearest,
        };

        var center = new CenterContainer
        {
            MouseFilter = Control.MouseFilterEnum.Ignore,
        };
        center.SetAnchorsAndOffsetsPreset(Control.LayoutPreset.FullRect);
        center.AddChild(UiIcons.CreatePixelIcon(iconResPath, iconSizePx));
        btn.AddChild(center);
        return btn;
    }
}
