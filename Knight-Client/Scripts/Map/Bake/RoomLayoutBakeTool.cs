#nullable enable
using System;
using System.Collections.Generic;
using System.IO;
using System.Linq;
using System.Text;
using Godot;
using SepCore.Runtime.Luban;

namespace SepCore.Map.Bake;

/// <summary>
/// 房间布局烘焙场景脚本（res://Scenes/Tools/RoomLayoutBake.tscn，契约 §8）：
/// <code>
/// godot-mono --headless --path Knight-Client res://Scenes/Tools/RoomLayoutBake.tscn -- \
///     --out-server=&lt;path&gt; --out-client=&lt;path&gt; [--check]
/// </code>
/// 读取 res://Prefabs/Map/Rooms/Room_*.tscn → 校验 → 写两份字节一致的 room_layouts.json。
/// 退出码：0 成功；1 校验 / 加载失败（不写产物）；2 --check 发现产物与已入库文件不一致；3 参数 / IO 错误。
/// 路径可以是绝对路径或 res:// 路径；缺省分别为服务端 go:embed 路径与客户端 DataTable 路径。
/// </summary>
public partial class RoomLayoutBakeTool : Node
{
    public const string RoomsDir = "res://Prefabs/Map/Rooms";
    public const string TileSetPath = "res://Prefabs/Map/DungeonTileSet.tres";
    private const string DefaultClientOut = "res://DataTable/room_layouts.json";
    private const string DefaultServerOut = "res://../Knight-Server/internal/world/data/room_layouts.json";
    private const double FallbackPlayerRadius = 0.15625;

    public override void _Ready() => CallDeferred(MethodName.Run);

    private void Run()
    {
        int code;
        try
        {
            code = Execute(OS.GetCmdlineUserArgs());
        }
        catch (Exception e)
        {
            GD.PrintErr($"[map_bake] 未处理异常：{e}");
            code = 3;
        }
        GetTree().Quit(code);
    }

    private int Execute(string[] args)
    {
        string serverOut = DefaultServerOut, clientOut = DefaultClientOut;
        var check = false;
        foreach (var a in args)
        {
            if (a.StartsWith("--out-server=", StringComparison.Ordinal))
                serverOut = a["--out-server=".Length..];
            else if (a.StartsWith("--out-client=", StringComparison.Ordinal))
                clientOut = a["--out-client=".Length..];
            else if (a == "--check")
                check = true;
            else
            {
                GD.PrintErr($"[map_bake] 未知参数：{a}");
                return 3;
            }
        }
        serverOut = ToOsPath(serverOut);
        clientOut = ToOsPath(clientOut);

        var radius = LoadPlayerRadius();
        var roomPaths = ListRoomScenes();
        if (roomPaths.Count == 0)
        {
            GD.PrintErr($"[map_bake] {RoomsDir} 下没有 Room_*.tscn");
            return 1;
        }

        var inputs = new List<RoomInput>();
        var loadErrors = new List<string>();
        foreach (var path in roomPaths)
        {
            var input = Extract(path, loadErrors);
            if (input != null)
                inputs.Add(input);
        }

        var sourceHash = RoomLayoutBaker.ComputeSourceHash(SourceFiles(roomPaths));
        var result = RoomLayoutBaker.Bake(inputs, radius, sourceHash);
        result.Errors.InsertRange(0, loadErrors);
        if (result.Errors.Count > 0 || result.Text == null)
        {
            GD.PrintErr($"[map_bake] 烘焙失败，{result.Errors.Count} 个错误（未写产物）：");
            foreach (var e in result.Errors)
                GD.PrintErr("  - " + e);
            return 1;
        }

        var bytes = new UTF8Encoding(false).GetBytes(result.Text);
        if (check)
        {
            var stale = new List<string>();
            foreach (var p in new[] { serverOut, clientOut })
            {
                if (!File.Exists(p) || !File.ReadAllBytes(p).AsSpan().SequenceEqual(bytes))
                    stale.Add(p);
            }
            if (stale.Count > 0)
            {
                GD.PrintErr("[map_bake] --check 失败，以下产物与重新烘焙结果不一致：");
                foreach (var p in stale)
                    GD.PrintErr("  - " + p);
                return 2;
            }
            GD.Print($"[map_bake] check OK：{inputs.Count} 个房间，layout_hash={result.LayoutHash}");
            return 0;
        }

        var staged = new List<(string Tmp, string Target)>();
        try
        {
            var targets = new[] { serverOut, clientOut }.Distinct(StringComparer.Ordinal).ToArray();
            var pid = System.Environment.ProcessId;
            foreach (var p in targets)
            {
                var dir = Path.GetDirectoryName(p);
                if (!string.IsNullOrEmpty(dir))
                    Directory.CreateDirectory(dir);
                var tmp = $"{p}.{pid}.tmp";
                File.WriteAllBytes(tmp, bytes);
                staged.Add((tmp, p));
            }
            foreach (var (tmp, target) in staged)
                File.Move(tmp, target, overwrite: true);
        }
        catch (Exception e)
        {
            foreach (var (tmp, _) in staged)
            {
                try
                {
                    if (File.Exists(tmp))
                        File.Delete(tmp);
                }
                catch
                {
                    // 清理临时文件失败不覆盖主异常日志
                }
            }
            GD.PrintErr($"[map_bake] 写产物失败：{e.Message}");
            return 3;
        }

        GD.Print($"[map_bake] OK：{inputs.Count} 个房间，layout_hash={result.LayoutHash} source_hash={sourceHash}");
        GD.Print($"[map_bake]   server → {serverOut}");
        GD.Print($"[map_bake]   client → {clientOut}");
        return 0;
    }

    private static string ToOsPath(string p)
    {
        if (p.StartsWith("res://", StringComparison.Ordinal))
        {
            var rest = p["res://".Length..];
            return Path.GetFullPath(Path.Combine(ProjectSettings.GlobalizePath("res://"), rest));
        }
        return Path.GetFullPath(p);
    }

    private static double LoadPlayerRadius()
    {
        try
        {
            var luban = LubanComponent.Instance;
            if (luban != null)
            {
                luban.LoadTables();
                var r = luban.Tables?.TbGlobalConfig.DefaultPlayerColliderRadius ?? 0f;
                if (r > 0f)
                    return r;
            }
        }
        catch (Exception e)
        {
            GD.PrintErr($"[map_bake] 读取 defaultPlayerColliderRadius 失败，回退 {FallbackPlayerRadius}：{e.Message}");
        }
        return FallbackPlayerRadius;
    }

    private static List<string> ListRoomScenes()
    {
        var list = new List<string>();
        foreach (var f in DirAccess.GetFilesAt(RoomsDir))
        {
            if (f.StartsWith("Room_", StringComparison.Ordinal) && f.EndsWith(".tscn", StringComparison.Ordinal))
                list.Add($"{RoomsDir}/{f}");
        }
        list.Sort(StringComparer.Ordinal);
        return list;
    }

    /// <summary>烘焙输入：全部房间场景（含 RoomBase 等被继承场景）+ TileSet。</summary>
    private static IEnumerable<(string Path, byte[] Bytes)> SourceFiles(List<string> roomPaths)
    {
        var paths = new SortedSet<string>(roomPaths, StringComparer.Ordinal) { TileSetPath };
        foreach (var f in DirAccess.GetFilesAt(RoomsDir))
        {
            if (f.EndsWith(".tscn", StringComparison.Ordinal))
                paths.Add($"{RoomsDir}/{f}");
        }
        foreach (var p in paths)
            yield return (p, Godot.FileAccess.GetFileAsBytes(p));
    }

    private RoomInput? Extract(string path, List<string> errors)
    {
        var packed = ResourceLoader.Load<PackedScene>(path, null, ResourceLoader.CacheMode.Ignore);
        if (packed == null)
        {
            errors.Add($"{path}: 无法加载");
            return null;
        }
        var node = packed.Instantiate();
        if (node is not RoomRoot room)
        {
            errors.Add($"{path}: 根节点不是 RoomRoot");
            node.Free();
            return null;
        }

        AddChild(room);
        try
        {
            var expectedName = $"Room_{room.MapId:000}.tscn";
            if (!path.EndsWith("/" + expectedName, StringComparison.Ordinal))
                errors.Add($"{path}: 文件名与 MapId {room.MapId} 不符（应为 {expectedName}）");

            var walls = room.GetNodeOrNull<TileMapLayer>("%Walls");
            if (walls == null)
            {
                errors.Add($"{path}: 缺少唯一名 %Walls 的 TileMapLayer");
                return null;
            }

            var w = room.RoomWidth;
            var h = room.RoomHeight;
            if (w < RoomGrid.MinWidth || h < RoomGrid.MinHeight || w % 2 != 0 || h % 2 != 0)
            {
                errors.Add($"{path}: 房间尺寸 {w}×{h} 无效（须为偶数且至少 {RoomGrid.MinWidth}×{RoomGrid.MinHeight}）");
                return null;
            }

            var input = new RoomInput
            {
                Source = path.GetFile(),
                Id = room.MapId,
                Name = room.RoomName,
                DisplayName = room.DisplayName,
                Role = (int)room.Role,
                Solid = new bool[h, w],
            };
            if (walls.Scale != new Vector2(2, 2) || walls.Position != Vector2.Zero)
                input.ExtraErrors.Add("%Walls 必须 position=(0,0)、scale=(2,2)（契约 §2 / §6）");
            if (walls.TileSet == null || walls.TileSet.TileSize != new Vector2I(RoomGrid.SourceTilePixels, RoomGrid.SourceTilePixels))
                input.ExtraErrors.Add("%Walls 的 TileSet 缺失或 tile_size ≠ 16");

            foreach (var cell in walls.GetUsedCells())
            {
                var data = walls.GetCellTileData(cell);
                var solid = data != null && data.HasCustomData("solid") && data.GetCustomData("solid").AsBool();
                if (!solid)
                    continue;
                if (cell.X < 0 || cell.Y < 0 || cell.X >= w || cell.Y >= h)
                {
                    input.ExtraErrors.Add($"%Walls 在房间外有 solid 格 (col {cell.X}, row {cell.Y})（房间尺寸 {w}×{h}）");
                    continue;
                }
                input.Solid[cell.Y, cell.X] = true;
            }

            foreach (var dir in new[] { DoorDirection.N, DoorDirection.S, DoorDirection.E, DoorDirection.W })
            {
                var doorNode = room.GetDoor(dir);
                if (doorNode == null)
                {
                    input.ExtraErrors.Add($"缺少唯一名 %Door{dir} 的 DoorSocket");
                    continue;
                }
                if (doorNode.Direction != dir)
                    input.ExtraErrors.Add($"%Door{dir} 的 Direction={doorNode.Direction} 与节点名不符");
                foreach (var childName in new[] { "Sealed", "Closed", "Open" })
                {
                    if (doorNode.GetNodeOrNull<CanvasItem>(childName) == null)
                        input.ExtraErrors.Add($"%Door{dir} 缺少 CanvasItem 子节点 {childName}");
                }
            }

            foreach (var door in FindAll<DoorSocket>(room))
            {
                var r = door.CellRect;
                input.Doors.Add(new DoorInput(door.Name, door.Direction, r.Position.X, r.Position.Y, r.Size.X, r.Size.Y));
            }

            foreach (var m in FindAll<MapMarker>(room))
            {
                var local = room.ToLocal(m.GlobalPosition);
                var (wx, wy) = RoomGrid.PixelToWorld(local.X, local.Y, h);
                var source = room.GetPathTo(m).ToString();
                if (m.Kind == MapMarkerKind.PortalZone)
                {
                    var minX = (int)Math.Round(wx);
                    var maxY = (int)Math.Round(wy);
                    if (Math.Abs(wx - minX) > 1e-6 || Math.Abs(wy - maxY) > 1e-6)
                        input.ExtraErrors.Add($"{source}: PortalZone 左上角未对齐 32 px 网格");
                    input.Markers.Add(new MarkerInput(source, m.Kind, wx, wy,
                        ZoneMinX: minX, ZoneMinY: maxY - m.ZoneSize.Y, ZoneMaxX: minX + m.ZoneSize.X, ZoneMaxY: maxY));
                    continue;
                }
                input.Markers.Add(new MarkerInput(source, m.Kind, wx, wy, m.ConfigId, m.Elite, m.Boss, m.Slot));
            }
            return input;
        }
        finally
        {
            RemoveChild(room);
            room.Free();
        }
    }

    /// <summary>按场景树先序（即编辑器里的子节点顺序）收集指定类型节点。</summary>
    private static List<T> FindAll<T>(Node root) where T : Node
    {
        var list = new List<T>();
        var stack = new Stack<Node>();
        stack.Push(root);
        while (stack.Count > 0)
        {
            var n = stack.Pop();
            if (n is T t)
                list.Add(t);
            for (var i = n.GetChildCount() - 1; i >= 0; i--)
                stack.Push(n.GetChild(i));
        }
        return list;
    }
}
