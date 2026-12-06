#nullable enable
using System;
using Godot;

namespace SepCore.UI.Common;

/// <summary>
/// 去框化像素列表行容器：废除四边实线套娃框，采用奇偶微弱底色差、悬停底色与选中左侧琥珀指示柱。
/// 同时支持静态展示行（排行榜、历史战绩、结算）与可点击单选行（房间列表）。
/// </summary>
public partial class BorderlessListRow : PanelContainer
{
    public event Action? Clicked;

    private int _rowIndex;
    private bool _interactive;
    private bool _selected;
    private bool _hovered;
    private bool _showBottomDivider;
    private StyleBoxFlat? _styleBox;

    public int RowIndex => _rowIndex;
    public bool Selected => _selected;
    public HBoxContainer ContentRow { get; private set; } = null!;

    public BorderlessListRow()
    {
        EnsureBuilt();
    }

    public BorderlessListRow(int rowIndex, bool interactive = false, bool showBottomDivider = true, float minHeight = 44f)
    {
        _rowIndex = rowIndex;
        _interactive = interactive;
        _showBottomDivider = showBottomDivider;
        CustomMinimumSize = new Vector2(0f, minHeight);
        EnsureBuilt();
        ApplyVisualState();
    }

    public static Color ResolveBackgroundColor(int rowIndex, bool selected, bool hovered)
    {
        if (selected)
            return UiPalette.RowSelected;
        if (hovered)
            return UiPalette.RowHover;
        return (rowIndex & 1) == 0 ? UiPalette.RowEven : UiPalette.RowOdd;
    }

    public void Configure(int rowIndex, bool interactive = false, bool showBottomDivider = true)
    {
        _rowIndex = rowIndex;
        _interactive = interactive;
        _showBottomDivider = showBottomDivider;
        MouseFilter = interactive ? MouseFilterEnum.Stop : MouseFilterEnum.Pass;
        MouseDefaultCursorShape = interactive ? CursorShape.PointingHand : CursorShape.Arrow;
        EnsureBuilt();
        ApplyVisualState();
    }

    public void SetSelected(bool selected)
    {
        if (_selected == selected)
            return;
        _selected = selected;
        ApplyVisualState();
    }

    public override void _GuiInput(InputEvent @event)
    {
        if (!_interactive)
            return;

        if (@event is InputEventMouseButton { ButtonIndex: MouseButton.Left, Pressed: true })
        {
            Clicked?.Invoke();
            AcceptEvent();
        }
    }

    private void EnsureBuilt()
    {
        if (_styleBox != null)
            return;

        TextureFilter = TextureFilterEnum.Nearest;
        SizeFlagsHorizontal = SizeFlags.ExpandFill;
        MouseFilter = _interactive ? MouseFilterEnum.Stop : MouseFilterEnum.Pass;

        _styleBox = new StyleBoxFlat
        {
            AntiAliasing = false,
            ContentMarginLeft = 16f,
            ContentMarginRight = 16f,
            ContentMarginTop = 8f,
            ContentMarginBottom = 8f,
        };
        AddThemeStyleboxOverride("panel", _styleBox);

        ContentRow = new HBoxContainer
        {
            Name = "ContentRow",
            SizeFlagsHorizontal = SizeFlags.ExpandFill,
            SizeFlagsVertical = SizeFlags.ExpandFill,
            MouseFilter = MouseFilterEnum.Ignore,
        };
        ContentRow.AddThemeConstantOverride("separation", 16);
        AddChild(ContentRow);

        MouseEntered += OnMouseEntered;
        MouseExited += OnMouseExited;
        ApplyVisualState();
    }

    private void OnMouseEntered()
    {
        if (!_interactive)
            return;
        _hovered = true;
        ApplyVisualState();
    }

    private void OnMouseExited()
    {
        if (!_hovered)
            return;
        _hovered = false;
        ApplyVisualState();
    }

    private void ApplyVisualState()
    {
        if (_styleBox == null)
            return;

        _styleBox.BgColor = ResolveBackgroundColor(_rowIndex, _selected, _interactive && _hovered);
        _styleBox.BorderWidthLeft = _selected ? 4 : 0;
        _styleBox.BorderWidthTop = 0;
        _styleBox.BorderWidthRight = 0;
        _styleBox.BorderWidthBottom = !_selected && _showBottomDivider ? 2 : 0;
        _styleBox.BorderColor = _selected ? UiPalette.RowSelectedBar : UiPalette.Divider;
        QueueRedraw();
    }
}
