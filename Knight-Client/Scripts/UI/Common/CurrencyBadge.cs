#nullable enable
using System;
using Godot;

namespace SepCore.UI.Common;

/// <summary>
/// 通用双货币符号组件（[像素货币Icon] + 纯数字），替代“蓝币余额：xx”、“xx 金币”、“xx G”等冗余说明文本。
/// 支持余额态、增减奖励态（+xx）及商品标价态（余额不足时数字自动警示变红）。
/// </summary>
public partial class CurrencyBadge : HBoxContainer
{
    private MarginContainer? _iconHolder;
    private TextureRect? _iconRect;
    private Label? _amountLabel;
    private CurrencyKind _kind = CurrencyKind.BlueCoin;
    private int _iconSizePx = 22;
    private int _fontSizePx = UiPalette.FontBody;
    private int _outlineSizePx;

    public CurrencyKind Kind => _kind;
    public string DisplayedText => _amountLabel?.Text ?? "0";
    public Color DisplayedColor => _amountLabel?.Modulate ?? Colors.White;

    public CurrencyBadge()
    {
    }

    public CurrencyBadge(CurrencyKind kind, int iconSizePx = 22, int fontSizePx = UiPalette.FontBody, int outlineSizePx = 0)
    {
        _kind = kind;
        _iconSizePx = iconSizePx;
        _fontSizePx = fontSizePx;
        _outlineSizePx = Math.Max(0, outlineSizePx);
    }

    public override void _Ready()
    {
        EnsureBuilt();
    }

    public static string FormatNumber(long value, bool showPlusSign = false)
    {
        var formatted = value.ToString("N0", System.Globalization.CultureInfo.InvariantCulture);
        return showPlusSign && value > 0 ? $"+{formatted}" : formatted;
    }

    public void Configure(CurrencyKind kind, int iconSizePx = 22, int fontSizePx = UiPalette.FontBody)
    {
        _kind = kind;
        _iconSizePx = iconSizePx;
        _fontSizePx = fontSizePx;
        EnsureBuilt();
        RefreshIcon();
    }

    /// <summary>渲染玩家当前持有余额（如顶栏资产、局内右上角金币）。</summary>
    public void SetBalance(CurrencyKind kind, long amount)
    {
        _kind = kind;
        EnsureBuilt();
        RefreshIcon();
        _amountLabel!.Text = FormatNumber(Math.Max(0, amount));
        _amountLabel.Modulate = UiPalette.ResolveCurrencyColor(kind, affordable: true);
    }

    /// <summary>渲染本局结算或拾取增量（如 +320）。</summary>
    public void SetDelta(CurrencyKind kind, long delta)
    {
        _kind = kind;
        EnsureBuilt();
        RefreshIcon();
        _amountLabel!.Text = FormatNumber(delta, showPlusSign: true);
        _amountLabel.Modulate = UiPalette.ResolveCurrencyColor(kind, affordable: true);
    }

    /// <summary>渲染解锁/升级/商店购买价格，余额不足时自动变为警示红色。</summary>
    public void SetCost(CurrencyKind kind, long cost, long currentBalance)
    {
        _kind = kind;
        EnsureBuilt();
        RefreshIcon();
        var safeCost = Math.Max(0, cost);
        var affordable = currentBalance >= safeCost;
        _amountLabel!.Text = FormatNumber(safeCost);
        _amountLabel.Modulate = affordable ? UiPalette.TextPrimary : UiPalette.StatusDanger;
    }

    private void EnsureBuilt()
    {
        if (_iconRect != null && _amountLabel != null)
            return;

        MouseFilter = MouseFilterEnum.Ignore;
        TextureFilter = TextureFilterEnum.Nearest;
        Alignment = AlignmentMode.Center;
        AddThemeConstantOverride("separation", 6);

        _iconHolder = UiIcons.CreateInlineIcon(UiIcons.GetCurrencyIconPath(_kind), _iconSizePx, _fontSizePx, out _iconRect);
        AddChild(_iconHolder);

        _amountLabel = new Label
        {
            Text = "0",
            VerticalAlignment = VerticalAlignment.Center,
            MouseFilter = MouseFilterEnum.Ignore,
        };
        _amountLabel.AddThemeFontSizeOverride("font_size", _fontSizePx);
        if (_outlineSizePx > 0)
        {
            _amountLabel.AddThemeConstantOverride("outline_size", _outlineSizePx);
            _amountLabel.AddThemeColorOverride("font_outline_color", new Color(0.03f, 0.04f, 0.07f, 0.94f));
        }
        _amountLabel.Modulate = UiPalette.ResolveCurrencyColor(_kind);
        AddChild(_amountLabel);
    }

    private void RefreshIcon()
    {
        if (_iconRect == null)
            return;
        _iconHolder?.AddThemeConstantOverride("margin_top", UiIcons.ResolveInlineIconTopOffset(_fontSizePx));
        _iconRect.CustomMinimumSize = new Vector2(_iconSizePx, _iconSizePx);
        _iconRect.Texture = UiIcons.Load(UiIcons.GetCurrencyIconPath(_kind));
        if (_amountLabel != null)
            _amountLabel.AddThemeFontSizeOverride("font_size", _fontSizePx);
    }
}
