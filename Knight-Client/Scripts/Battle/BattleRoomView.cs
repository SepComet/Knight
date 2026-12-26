#nullable enable
using System;
using System.Collections.Generic;
using Godot;
using SepCore.Map;

namespace SepCore.Battle;

/// <summary>
/// 战斗房间画面根（挂在 Main.tscn 的 y-sort 根下，与实体共享 y-sort 以便墙体正确遮挡）：
/// - 切房时实例化 <c>res://Prefabs/Map/Rooms/Room_NNN.tscn</c>（静态 TileMapLayer，零逐帧重绘）；
/// - 按 doors_mask + 门状态切换 <c>%DoorX</c> 的 <c>Closed</c> / <c>Open</c> 子节点（契约 §4）；
/// - 开门方向与传送门法阵用自驱动小节点（Tween 调制，不触发父节点重绘）。
/// </summary>
public partial class BattleRoomView : Node2D
{
    public const string RoomScenePathFormat = "res://Prefabs/Map/Rooms/Room_{0:D3}.tscn";

    private readonly Dictionary<uint, BattleDoorGlow> _doorGlows = new();
    private Node2D? _roomInstance;
    private Node2D? _fxRoot;
    private BattlePortalGlow? _portalGlow;
    private BattleMapDefinition? _map;
    private Color _floorTint = Colors.White;

    /// <summary>当前已实例化的房间模板 id（0 = 未实例化）。</summary>
    public uint InstancedMapId { get; private set; }

    /// <summary>当前已实例化的房间场景根节点（供氛围控制器读取 %Props 火盆/篝火位置）。</summary>
    public Node2D? RoomInstance => _roomInstance;

    public static string GetRoomScenePath(uint mapId) => string.Format(RoomScenePathFormat, mapId);

    public override void _Ready()
    {
        YSortEnabled = true;
        TextureFilter = TextureFilterEnum.Nearest;
    }

    /// <summary>按大关生物群系为静态地面层施加轻度色调（保持墙体与角色贴图原色锐利）。</summary>
    public void ApplyFloorTint(Color floorTint)
    {
        _floorTint = floorTint;
        ApplyFloorLayerConfig(_roomInstance);
    }

    private void ApplyFloorLayerConfig(Node2D? room)
    {
        if (room == null || !IsInstanceValid(room))
            return;

        if (room.GetNodeOrNull<CanvasItem>("%Floor") is { } floor)
        {
            floor.ZAsRelative = false;
            floor.ZIndex = -3;
            floor.Modulate = _floorTint;
        }
        if (room.GetNodeOrNull<CanvasItem>("%FloorDetail") is { } floorDetail)
        {
            floorDetail.ZAsRelative = false;
            floorDetail.ZIndex = -2;
            floorDetail.Modulate = _floorTint;
        }
    }

    /// <summary>切换到指定房间模板（同模板不重复实例化）。</summary>
    public void ShowRoom(BattleMapDefinition map)
    {
        ArgumentNullException.ThrowIfNull(map);
        if (InstancedMapId == map.MapId && _roomInstance != null && IsInstanceValid(_roomInstance))
        {
            _map = map;
            ApplyFloorLayerConfig(_roomInstance);
            return;
        }

        ClearRoom();
        _map = map;
        InstancedMapId = map.MapId;

        var path = GetRoomScenePath(map.MapId);
        if (ResourceLoader.Exists(path) && GD.Load<PackedScene>(path)?.Instantiate() is Node2D room)
        {
            room.Name = $"Room_{map.MapId:D3}";
            AddChild(room);
            _roomInstance = room;
            ApplyFloorLayerConfig(room);
        }
        else
        {
            GD.PushError($"[BattleRoomView] 房间场景缺失或根节点不是 Node2D：{path}");
        }

        _fxRoot = new Node2D { Name = "RoomFx", YSortEnabled = false, Position = new Vector2(0f, 1f) };
        AddChild(_fxRoot);

        foreach (var dir in RoomDoorDirection.CollisionOrder)
        {
            var glow = new BattleDoorGlow(map.WallToGodotRect(map.GetDoor(dir).Trigger), dir, _fxRoot.Position)
            {
                Name = $"DoorGlow{RoomDoorDirection.ToKey(dir)}",
                Visible = false,
            };
            _fxRoot.AddChild(glow);
            _doorGlows[dir] = glow;
        }

        if (map.PortalZone is { } portalZone)
        {
            _portalGlow = new BattlePortalGlow(map.WallToGodotRect(portalZone), _fxRoot.Position) { Name = "PortalGlow" };
            _fxRoot.AddChild(_portalGlow);
        }
    }

    /// <summary>按契约 §4 刷新门洞画面：委托 <see cref="RoomRoot.ApplyDoorState"/> 切换三态，并仅在有邻居且门开时点亮开门指引。</summary>
    public void ApplyDoors(uint doorsMask, bool doorOpen)
    {
        if (_map == null)
            return;

        if (_roomInstance != null && IsInstanceValid(_roomInstance) && _roomInstance is RoomRoot roomRoot)
            roomRoot.ApplyDoorState(doorsMask, doorOpen);

        foreach (var dir in RoomDoorDirection.CollisionOrder)
        {
            if (_doorGlows.TryGetValue(dir, out var glow))
                glow.Visible = (doorsMask & dir) != 0 && doorOpen;
        }

        _portalGlow?.SetActive(doorOpen);
    }

    public void ClearRoom()
    {
        _doorGlows.Clear();
        _portalGlow = null;
        _fxRoot = null;
        _roomInstance = null;
        _map = null;
        InstancedMapId = 0;
        foreach (var child in GetChildren())
        {
            RemoveChild(child);
            child.QueueFree();
        }
    }
}

/// <summary>
/// 开门方向指引：绿色光幕 + 方向箭头，绘制一次后仅用循环 Tween 调制透明度（不逐帧重绘）。
/// 节点原点位于门洞触发区顶边，保证 y-sort 下绘制在门洞内侧实体之下。
/// </summary>
public partial class BattleDoorGlow : Node2D
{
    private readonly Vector2 _size;
    private readonly uint _dirBit;
    private Tween? _tween;

    public BattleDoorGlow()
    {
    }

    public BattleDoorGlow(Rect2 triggerRect, uint dirBit, Vector2 parentOffset)
    {
        Position = triggerRect.Position - parentOffset;
        _size = triggerRect.Size;
        _dirBit = dirBit;
    }

    public override void _Ready()
    {
        TextureFilter = TextureFilterEnum.Nearest;
        SelfModulate = new Color(1.32f, 1.32f, 1.32f, 1f);
        _tween = CreateTween().SetLoops();
        _tween.TweenProperty(this, "modulate:a", 0.45f, 0.9).From(1f).SetTrans(Tween.TransitionType.Sine);
        _tween.TweenProperty(this, "modulate:a", 1f, 0.9).SetTrans(Tween.TransitionType.Sine);
    }

    public override void _ExitTree()
    {
        _tween?.Kill();
        _tween = null;
    }

    public override void _Draw()
    {
        var rect = new Rect2(Vector2.Zero, _size);
        DrawRect(rect, new Color(0.18f, 0.85f, 0.45f, 0.32f));
        DrawRect(rect, new Color("4ade80"), false, 2f);

        var dirVec = _dirBit switch
        {
            RoomDoorDirection.North => new Vector2(0f, -1f),
            RoomDoorDirection.South => new Vector2(0f, 1f),
            RoomDoorDirection.West => new Vector2(-1f, 0f),
            _ => new Vector2(1f, 0f),
        };
        var center = rect.GetCenter();
        var perp = new Vector2(-dirVec.Y, dirVec.X);
        var tip = center + dirVec * 10f;
        var tail = center - dirVec * 10f;
        var arrowColor = new Color("bbf7d0");
        DrawLine(tail, tip, arrowColor, 2f);
        DrawLine(tip - dirVec * 6f + perp * 6f, tip, arrowColor, 2f);
        DrawLine(tip - dirVec * 6f - perp * 6f, tip, arrowColor, 2f);
    }
}

/// <summary>
/// 传送门法阵：静态底盘 + 两层反向旋转符文环，全部由 Tween 驱动旋转 / 缩放（各子节点只绘制一次）。
/// 节点原点位于传送区顶边上方，保证 y-sort 下站在法阵上的实体绘制在其上。
/// </summary>
public partial class BattlePortalGlow : Node2D
{
    private readonly float _radius;
    private readonly Vector2 _centerOffset;
    private Node2D? _outerRing;
    private Node2D? _innerRing;
    private Node2D? _core;
    private readonly List<Tween> _tweens = new();

    public BattlePortalGlow()
    {
    }

    public BattlePortalGlow(Rect2 zoneRect, Vector2 parentOffset)
    {
        Position = zoneRect.Position - parentOffset;
        _centerOffset = zoneRect.Size * 0.5f;
        _radius = MathF.Min(zoneRect.Size.X, zoneRect.Size.Y) * 0.5f;
    }

    public override void _Ready()
    {
        TextureFilter = TextureFilterEnum.Nearest;
        _core = new PortalLayer(_radius, PortalLayerKind.Core) { Position = _centerOffset };
        _outerRing = new PortalLayer(_radius, PortalLayerKind.OuterRing) { Position = _centerOffset };
        _innerRing = new PortalLayer(_radius, PortalLayerKind.InnerRing) { Position = _centerOffset };
        AddChild(_core);
        AddChild(_outerRing);
        AddChild(_innerRing);

        var spinOuter = CreateTween().SetLoops();
        spinOuter.TweenProperty(_outerRing, "rotation", Mathf.Tau, 9.0).From(0f);
        var spinInner = CreateTween().SetLoops();
        spinInner.TweenProperty(_innerRing, "rotation", -Mathf.Tau, 6.0).From(0f);
        var pulse = CreateTween().SetLoops();
        pulse.TweenProperty(_core, "scale", new Vector2(1.08f, 1.08f), 1.1).From(Vector2.One).SetTrans(Tween.TransitionType.Sine);
        pulse.TweenProperty(_core, "scale", Vector2.One, 1.1).SetTrans(Tween.TransitionType.Sine);
        _tweens.Add(spinOuter);
        _tweens.Add(spinInner);
        _tweens.Add(pulse);
    }

    public override void _ExitTree()
    {
        foreach (var t in _tweens)
            t.Kill();
        _tweens.Clear();
    }

    /// <summary>门开（房间清空）时满亮度并启用 HDR 辉光，否则半透明待机。</summary>
    public void SetActive(bool active)
    {
        Modulate = new Color(1f, 1f, 1f, active ? 1f : 0.45f);
        SelfModulate = active ? new Color(1.45f, 1.45f, 1.45f, 1f) : Colors.White;
    }

    private enum PortalLayerKind
    {
        Core,
        OuterRing,
        InnerRing,
    }

    private sealed partial class PortalLayer : Node2D
    {
        private readonly float _radius;
        private readonly PortalLayerKind _kind;

        public PortalLayer()
        {
        }

        public PortalLayer(float radius, PortalLayerKind kind)
        {
            _radius = radius;
            _kind = kind;
        }

        public override void _Draw()
        {
            switch (_kind)
            {
                case PortalLayerKind.Core:
                    DrawCircle(Vector2.Zero, _radius * 1.1f, new Color(0.45f, 0.22f, 0.92f, 0.20f));
                    DrawCircle(Vector2.Zero, _radius * 0.8f, new Color(0.32f, 0.55f, 0.98f, 0.32f));
                    DrawCircle(Vector2.Zero, _radius * 0.4f, new Color(0.86f, 0.78f, 1.0f, 0.70f));
                    break;
                case PortalLayerKind.OuterRing:
                    for (var i = 0; i < 4; i++)
                    {
                        var a0 = i * (Mathf.Pi * 0.5f);
                        DrawArc(Vector2.Zero, _radius, a0, a0 + 0.95f, 12, new Color("c084fc", 0.88f), 2f);
                    }
                    for (var i = 0; i < 6; i++)
                        DrawCircle(Vector2.FromAngle(i * (Mathf.Tau / 6f)) * (_radius * 0.9f), 2f, new Color("e9d5ff", 0.85f));
                    break;
                case PortalLayerKind.InnerRing:
                    for (var i = 0; i < 4; i++)
                    {
                        var b0 = i * (Mathf.Pi * 0.5f) + 0.4f;
                        DrawArc(Vector2.Zero, _radius * 0.66f, b0, b0 + 0.85f, 10, new Color("60a5fa", 0.9f), 2f);
                    }
                    break;
            }
        }
    }
}
