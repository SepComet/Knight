#nullable enable
using System;
using Godot;
using SepCore.UI.Common;

namespace SepCore.UI.Rooms;

public partial class RoomListItemView : Button
{
    private string _id = "";
    private int _rowIndex;
    private bool _showBottomDivider = true;
    private bool _hovered;
    private bool _selected;
    private StyleBoxFlat? _rowStyle;

    public event Action<string>? Selected;

    public override void _Ready()
    {
        Pressed += OnSelected;
        MouseEntered += OnMouseEntered;
        MouseExited += OnMouseExited;
        EnsureRowStyle();
        RefreshRowStyle();
    }

    private void OnSelected()
    {
        if (!Disabled && _id.Length > 0)
            Selected?.Invoke(_id);
    }

    private void OnMouseEntered()
    {
        _hovered = true;
        RefreshRowStyle();
    }

    private void OnMouseExited()
    {
        _hovered = false;
        RefreshRowStyle();
    }

    public void Render(RoomSummary room, int rowIndex = 0, bool showBottomDivider = true)
    {
        _id = room.Id;
        _rowIndex = rowIndex;
        _showBottomDivider = showBottomDivider;
        Disabled = !RoomBrowserModel.CanJoin(room);
        _selected = false;
        SetPressedNoSignal(false);

        var codeLabel = GetNode<Label>("%RoomCodeLabel");
        codeLabel.Text = $"#{room.Number}";
        codeLabel.Modulate = Disabled ? UiPalette.TextMuted : UiPalette.TextPrimary;

        var countLabel = GetNode<Label>("%PlayerCountLabel");
        countLabel.Text = $"{room.PlayerCount}/{room.Capacity}";
        countLabel.Modulate = Disabled ? UiPalette.TextMuted : UiPalette.TextSecondary;

        var statusLabel = GetNode<Label>("%StatusLabel");
        statusLabel.Text = room.Status;
        statusLabel.Modulate = Disabled ? UiPalette.TextMuted : UiPalette.StatusReady;

        var lockIcon = GetNodeOrNull<TextureRect>("%PasswordIcon");
        if (lockIcon != null)
            lockIcon.Visible = room.HasPassword;

        var legacyPwdLabel = GetNodeOrNull<Label>("%PasswordLabel");
        if (legacyPwdLabel != null)
            legacyPwdLabel.Visible = false;

        RefreshRowStyle();
    }

    public void SetSelected(bool selected)
    {
        _selected = !Disabled && selected;
        SetPressedNoSignal(_selected);
        RefreshRowStyle();
    }

    private void EnsureRowStyle()
    {
        if (_rowStyle != null)
            return;

        _rowStyle = new StyleBoxFlat { AntiAliasing = false };
        AddThemeStyleboxOverride("normal", _rowStyle);
        AddThemeStyleboxOverride("hover", _rowStyle);
        AddThemeStyleboxOverride("pressed", _rowStyle);
        AddThemeStyleboxOverride("disabled", _rowStyle);
        AddThemeStyleboxOverride("focus", _rowStyle);
    }

    private void RefreshRowStyle()
    {
        EnsureRowStyle();
        if (_rowStyle == null)
            return;

        _rowStyle.BgColor = BorderlessListRow.ResolveBackgroundColor(_rowIndex, _selected, !Disabled && _hovered);
        _rowStyle.BorderWidthLeft = _selected ? 4 : 0;
        _rowStyle.BorderWidthTop = 0;
        _rowStyle.BorderWidthRight = 0;
        _rowStyle.BorderWidthBottom = !_selected && _showBottomDivider ? 2 : 0;
        _rowStyle.BorderColor = _selected ? UiPalette.RowSelectedBar : UiPalette.Divider;
    }

    public override void _ExitTree()
    {
        Pressed -= OnSelected;
        MouseEntered -= OnMouseEntered;
        MouseExited -= OnMouseExited;
        Selected = null;
    }
}
