#nullable enable
using Godot;
using Godot.Collections;

namespace SepCore.Map;

/// <summary>
/// 房间点位标记（契约 §6）。位置 = 点位（相对房间根的 Godot 像素，编辑器内自动吸附 8 px = 0.25 tile）；
/// PortalZone 的位置为区域左上角（吸附 32 px），大小 = <see cref="ZoneSize"/>（格）。
/// 编辑器内绘制种类图标 / 标签 / 区域；运行时自动隐藏，只供烘焙器读取。
/// </summary>
[Tool]
[GlobalClass]
public partial class MapMarker : Node2D
{
    /// <summary>编辑器里画的玩家碰撞半径参考圈（tile），与 defaultPlayerColliderRadius 对齐。</summary>
    private const float PlayerRadiusTiles = 0.15625f;

    private MapMarkerKind _kind = MapMarkerKind.Enemy;
    private int _configId;
    private bool _elite;
    private bool _boss;
    private int _slot;
    private Vector2I _zoneSize = new(4, 4);
    private bool _snapping;

    [Export]
    public MapMarkerKind Kind
    {
        get => _kind;
        set
        {
            _kind = value;
            NotifyPropertyListChanged();
            SnapPosition();
            QueueRedraw();
        }
    }

    /// <summary>Enemy / Pickup / Ore 的配置 id。</summary>
    [Export]
    public int ConfigId
    {
        get => _configId;
        set { _configId = value; QueueRedraw(); }
    }

    [Export]
    public bool Elite
    {
        get => _elite;
        set { _elite = value; QueueRedraw(); }
    }

    [Export]
    public bool Boss
    {
        get => _boss;
        set { _boss = value; QueueRedraw(); }
    }

    /// <summary>ShopStand 的 SlotIndex（导出顺序按它升序）。</summary>
    [Export]
    public int Slot
    {
        get => _slot;
        set { _slot = value; QueueRedraw(); }
    }

    /// <summary>PortalZone 区域大小（格）。</summary>
    [Export]
    public Vector2I ZoneSize
    {
        get => _zoneSize;
        set { _zoneSize = value; QueueRedraw(); }
    }

    public bool IsEntry => Kind is MapMarkerKind.EntryStart or MapMarkerKind.EntryN or MapMarkerKind.EntryS
        or MapMarkerKind.EntryE or MapMarkerKind.EntryW;

    public override void _Ready()
    {
        if (Engine.IsEditorHint())
        {
            SetNotifyLocalTransform(true);
            SnapPosition();
            return;
        }

        Visible = false;
    }

    public override void _Notification(int what)
    {
        if (what == NotificationLocalTransformChanged && Engine.IsEditorHint())
            SnapPosition();
    }

    public override void _ValidateProperty(Dictionary property)
    {
        var name = property["name"].AsStringName();
        var visible = true;
        if (name == PropertyName.ConfigId)
            visible = Kind is MapMarkerKind.Enemy or MapMarkerKind.Pickup or MapMarkerKind.Ore;
        else if (name == PropertyName.Elite || name == PropertyName.Boss)
            visible = Kind == MapMarkerKind.Enemy;
        else if (name == PropertyName.Slot)
            visible = Kind == MapMarkerKind.ShopStand;
        else if (name == PropertyName.ZoneSize)
            visible = Kind == MapMarkerKind.PortalZone;
        else
            return;

        if (!visible)
            property["usage"] = (int)(property["usage"].As<PropertyUsageFlags>() & ~PropertyUsageFlags.Editor);
    }

    private void SnapPosition()
    {
        if (_snapping || !Engine.IsEditorHint())
            return;
        var step = Kind == MapMarkerKind.PortalZone ? RoomGrid.TilePixels : RoomGrid.SnapPixels;
        var snapped = Position.Snapped(new Vector2(step, step));
        if (snapped == Position)
            return;
        _snapping = true;
        Position = snapped;
        _snapping = false;
    }

    public override void _Draw()
    {
        if (!Engine.IsEditorHint())
            return;

        var color = KindColor(Kind);
        var font = ThemeDB.FallbackFont;
        if (Kind == MapMarkerKind.PortalZone)
        {
            var rect = new Rect2(Vector2.Zero, (Vector2)ZoneSize * RoomGrid.TilePixels);
            DrawRect(rect, new Color(color, 0.15f));
            DrawRect(rect, color, false, 2f);
            DrawString(font, new Vector2(3, 13), "Portal", HorizontalAlignment.Left, -1, 11, color);
            return;
        }

        DrawCircle(Vector2.Zero, PlayerRadiusTiles * RoomGrid.TilePixels, new Color(color, 0.35f));
        DrawArc(Vector2.Zero, 9f, 0f, Mathf.Tau, 20, color, 2f);
        DrawLine(new Vector2(-4, 0), new Vector2(4, 0), color);
        DrawLine(new Vector2(0, -4), new Vector2(0, 4), color);
        DrawString(font, new Vector2(10, -6), Label(), HorizontalAlignment.Left, -1, 10, color);
    }

    private string Label() => Kind switch
    {
        MapMarkerKind.EntryStart => "Start",
        MapMarkerKind.EntryN => "In N",
        MapMarkerKind.EntryS => "In S",
        MapMarkerKind.EntryE => "In E",
        MapMarkerKind.EntryW => "In W",
        MapMarkerKind.Enemy => $"Enemy {ConfigId}{(Elite ? " elite" : "")}{(Boss ? " BOSS" : "")}",
        MapMarkerKind.Pickup => $"Pickup {ConfigId}",
        MapMarkerKind.ShopStand => $"Shop #{Slot}",
        MapMarkerKind.Ore => $"Ore {ConfigId}",
        MapMarkerKind.RewardChest => "Chest",
        _ => Kind.ToString(),
    };

    private static Color KindColor(MapMarkerKind kind) => kind switch
    {
        MapMarkerKind.EntryStart => new Color(0.3f, 0.8f, 1f),
        MapMarkerKind.EntryN or MapMarkerKind.EntryS or MapMarkerKind.EntryE or MapMarkerKind.EntryW => new Color(0.5f, 0.6f, 1f),
        MapMarkerKind.Enemy => new Color(1f, 0.3f, 0.3f),
        MapMarkerKind.Pickup => new Color(1f, 0.85f, 0.25f),
        MapMarkerKind.ShopStand => new Color(1f, 0.6f, 0.2f),
        MapMarkerKind.Ore => new Color(0.75f, 0.45f, 1f),
        MapMarkerKind.PortalZone => new Color(0.7f, 0.35f, 1f),
        MapMarkerKind.RewardChest => new Color(1f, 1f, 0.5f),
        _ => Colors.White,
    };
}
