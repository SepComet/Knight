#nullable enable
using Godot;

namespace SepCore.Map;

/// <summary>
/// 门插槽（契约 §4 / §6）。CellRect 为 Godot 格坐标（相对房间根，i 向下）。
/// 子节点 <c>Sealed</c> / <c>Closed</c> / <c>Open</c>：无邻居显示 Sealed（无缝实墙），战斗锁门显示 Closed，开启显示 Open。
/// 编辑器内绘制门洞 / 触发区矩形与方向标签。
/// </summary>
[Tool]
[GlobalClass]
public partial class DoorSocket : Node2D
{
    private DoorDirection _direction = DoorDirection.N;
    private Rect2I _cellRect = new(14, 0, 2, 1);

    [Export]
    public DoorDirection Direction
    {
        get => _direction;
        set { _direction = value; QueueRedraw(); }
    }

    /// <summary>门洞格（Godot 格坐标：x=列 j，y=行 i）。</summary>
    [Export]
    public Rect2I CellRect
    {
        get => _cellRect;
        set { _cellRect = value; QueueRedraw(); }
    }

    /// <summary>切换门洞三态可见性：Sealed（无邻居实墙）/ Closed（战斗锁门）/ Open（可通行）。</summary>
    public void SetVisualState(DoorVisualState state)
    {
        var sealedNode = GetNodeOrNull<CanvasItem>("Sealed");
        var closedNode = GetNodeOrNull<CanvasItem>("Closed");
        var openNode = GetNodeOrNull<CanvasItem>("Open");
        if (sealedNode != null)
            sealedNode.Visible = state == DoorVisualState.Sealed;
        if (closedNode != null)
            closedNode.Visible = state == DoorVisualState.Closed;
        if (openNode != null)
            openNode.Visible = state == DoorVisualState.Open;
    }

    /// <summary>兼容便捷入口：true = Closed，false = Open。</summary>
    public void SetBlocking(bool blocking) =>
        SetVisualState(blocking ? DoorVisualState.Closed : DoorVisualState.Open);

    public override void _Draw()
    {
        if (!Engine.IsEditorHint())
            return;

        var rect = new Rect2(
            (Vector2)CellRect.Position * RoomGrid.TilePixels - Position,
            (Vector2)CellRect.Size * RoomGrid.TilePixels);
        var color = new Color(0.25f, 1f, 0.45f);
        DrawRect(rect, new Color(color, 0.18f));
        DrawRect(rect, color, false, 2f);
        DrawString(ThemeDB.FallbackFont, rect.Position + new Vector2(3, 13), "Door" + Direction,
            HorizontalAlignment.Left, -1, 11, color);
    }
}
