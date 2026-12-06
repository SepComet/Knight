#nullable enable
using System;
using Godot;

namespace SepCore.UI.Common;

/// <summary>
/// 标准模态弹窗全屏暗化遮罩（#050811B8），统一压暗底层背景并支持点击空白关闭弹窗。
/// </summary>
public partial class ModalBackdrop : ColorRect
{
    public event Action? DismissRequested;

    public ModalBackdrop()
    {
        Color = UiPalette.ModalDimmer;
        MouseFilter = MouseFilterEnum.Stop;
        SetAnchorsAndOffsetsPreset(LayoutPreset.FullRect);
    }

    public override void _GuiInput(InputEvent @event)
    {
        if (@event is InputEventMouseButton { ButtonIndex: MouseButton.Left, Pressed: true })
        {
            DismissRequested?.Invoke();
            AcceptEvent();
        }
    }
}
