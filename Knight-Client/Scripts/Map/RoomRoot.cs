#nullable enable
using Godot;

namespace SepCore.Map;

/// <summary>
/// 房间场景根节点（契约 §6）。Room_NNN.tscn 继承 RoomBase.tscn，根节点挂本脚本。
/// 编辑器内绘制房间边界、32px 网格与房间信息；运行时不绘制任何东西。
/// 碰撞与点位一律由烘焙器导出到 room_layouts.json，运行时不要从本场景推导几何。
/// </summary>
[Tool]
[GlobalClass]
public partial class RoomRoot : Node2D
{
    private int _mapId;
    private string _roomName = "";
    private string _displayName = "";
    private RoomRole _role = RoomRole.Normal;
    private int _roomWidth = RoomGrid.DefaultWidth;
    private int _roomHeight = RoomGrid.DefaultHeight;

    /// <summary>房间 id（1..N），与文件名 Room_NNN 一致。</summary>
    [Export]
    public int MapId
    {
        get => _mapId;
        set { _mapId = value; QueueRedraw(); }
    }

    /// <summary>服务端日志名。</summary>
    [Export]
    public string RoomName
    {
        get => _roomName;
        set { _roomName = value ?? ""; QueueRedraw(); }
    }

    /// <summary>客户端展示名。</summary>
    [Export]
    public string DisplayName
    {
        get => _displayName;
        set { _displayName = value ?? ""; QueueRedraw(); }
    }

    [Export]
    public RoomRole Role
    {
        get => _role;
        set { _role = value; QueueRedraw(); }
    }

    /// <summary>房间宽度（tile 数，偶数且 &gt;= 14）。</summary>
    [Export]
    public int RoomWidth
    {
        get => _roomWidth;
        set { _roomWidth = value; QueueRedraw(); }
    }

    /// <summary>房间高度（tile 数，偶数且 &gt;= 12）。</summary>
    [Export]
    public int RoomHeight
    {
        get => _roomHeight;
        set { _roomHeight = value; QueueRedraw(); }
    }

    /// <summary>按方向取门节点（%DoorN 等唯一名）。</summary>
    public DoorSocket? GetDoor(DoorDirection direction) => GetNodeOrNull<DoorSocket>("%Door" + direction);

    /// <summary>
    /// 刷新 4 个门的三态表现（契约 §4 + P1-1）：
    /// <list type="bullet">
    /// <item><c>(doorsMask &amp; dir) == 0</c> → <see cref="DoorVisualState.Sealed"/>（无邻居无缝实墙）</item>
    /// <item><c>!doorOpen</c> → <see cref="DoorVisualState.Closed"/>（战斗锁门）</item>
    /// <item>其余 → <see cref="DoorVisualState.Open"/>（开启可通行）</item>
    /// </list>
    /// </summary>
    public void ApplyDoorState(uint doorsMask, bool doorOpen)
    {
        foreach (var dir in new[] { DoorDirection.N, DoorDirection.S, DoorDirection.E, DoorDirection.W })
        {
            var state = (doorsMask & (uint)dir) == 0
                ? DoorVisualState.Sealed
                : (!doorOpen ? DoorVisualState.Closed : DoorVisualState.Open);
            GetDoor(dir)?.SetVisualState(state);
        }
    }

    public override void _Draw()
    {
        if (!Engine.IsEditorHint())
            return;

        if (_roomWidth <= 0 || _roomHeight <= 0)
            return;

        var size = new Vector2(_roomWidth, _roomHeight) * RoomGrid.TilePixels;
        var grid = new Color(1f, 1f, 1f, 0.06f);
        for (var x = 1; x < _roomWidth; x++)
            DrawLine(new Vector2(x * RoomGrid.TilePixels, 0), new Vector2(x * RoomGrid.TilePixels, size.Y), grid);
        for (var y = 1; y < _roomHeight; y++)
            DrawLine(new Vector2(0, y * RoomGrid.TilePixels), new Vector2(size.X, y * RoomGrid.TilePixels), grid);
        DrawRect(new Rect2(Vector2.Zero, size), new Color(1f, 0.85f, 0.2f, 0.9f), false, 2f);

        var font = ThemeDB.FallbackFont;
        var title = $"#{MapId:000} {RoomName} / {DisplayName}  [{Role}]  {_roomWidth}x{_roomHeight}";
        DrawString(font, new Vector2(4, -6), title, HorizontalAlignment.Left, -1, 14, new Color(1f, 0.85f, 0.2f));
    }
}
