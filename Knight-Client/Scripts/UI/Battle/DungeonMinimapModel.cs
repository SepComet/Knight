#nullable enable
using System;
using System.Collections.Generic;
using Godot;
using SepCore.Definition;

namespace SepCore.UI.Battle;

/// <summary>地牢网格房间角色分类（与服务端 RoomRole 0..7 严格对齐）。</summary>
public enum DungeonRoomRole : uint
{
    Start = 0,
    Normal = 1,
    Supply = 2,
    Elite = 3,
    Boss = 4,
    Shop = 5,
    Ore = 6,
    Portal = 7,
}

/// <summary>四向门掩码常量（N=1, S=2, E=4, W=8）。</summary>
public static class DungeonDoorMask
{
    public const uint None = 0u;
    public const uint North = 1u;
    public const uint South = 2u;
    public const uint East = 4u;
    public const uint West = 8u;
    public const uint All = North | South | East | West;

    public static bool HasNorth(uint mask) => (mask & North) != 0;
    public static bool HasSouth(uint mask) => (mask & South) != 0;
    public static bool HasEast(uint mask) => (mask & East) != 0;
    public static bool HasWest(uint mask) => (mask & West) != 0;
}

/// <summary>2D 网格小地图节点迷雾可见态。</summary>
public enum DungeonMinimapFogState
{
    Hidden = 0,
    Discovered = 1,
    Visited = 2,
    Current = 3,
}

/// <summary>单个网格节点的小地图数据快照（纯 C#，不依赖协议对象或 Godot 节点）。</summary>
public readonly record struct DungeonMinimapNode(
    uint NodeId,
    int GridX,
    int GridY,
    uint MapId,
    DungeonRoomRole Role,
    uint DoorsMask,
    bool Visited,
    bool Cleared);

/// <summary>当前小关 2D 网格小地图数据模型（纯 C#，可直接单元测试）。</summary>
public sealed record DungeonMinimapModel(
    uint MajorStage,
    uint MinorStage,
    uint TotalMinorStages,
    uint CurrentNodeId,
    IReadOnlyList<DungeonMinimapNode> Nodes)
{
    public static DungeonMinimapModel Empty { get; } = new(1, 1, 5, 0, Array.Empty<DungeonMinimapNode>());

    public string StageText => $"{Math.Clamp((int)MajorStage, 1, 3)}-{Math.Clamp((int)MinorStage, 1, 5)}";

    public static DungeonMinimapModel FromFloorLayout(FloorLayout? layout)
    {
        if (layout == null || layout.Nodes.Count == 0)
            return Empty;

        var nodes = new DungeonMinimapNode[layout.Nodes.Count];
        for (var i = 0; i < layout.Nodes.Count; i++)
        {
            var n = layout.Nodes[i];
            nodes[i] = new DungeonMinimapNode(
                NodeId: n.NodeId,
                GridX: n.GridX,
                GridY: n.GridY,
                MapId: n.MapId,
                Role: (DungeonRoomRole)n.Role,
                DoorsMask: n.DoorsMask,
                Visited: n.Visited,
                Cleared: n.Cleared);
        }

        return new DungeonMinimapModel(
            MajorStage: layout.MajorStage > 0 ? layout.MajorStage : 1u,
            MinorStage: layout.MinorStage > 0 ? layout.MinorStage : 1u,
            TotalMinorStages: layout.TotalMinorStages > 0 ? layout.TotalMinorStages : 5u,
            CurrentNodeId: layout.CurrentNodeId,
            Nodes: Array.AsReadOnly(nodes));
    }

    public bool HasLayout => Nodes.Count > 0;

    public int TotalNodeCount => Nodes.Count;

    public int VisitedNodeCount
    {
        get
        {
            var count = 0;
            foreach (var node in Nodes)
            {
                if (node.Visited || node.NodeId == CurrentNodeId)
                    count++;
            }
            return count;
        }
    }

    public bool TryGetCurrentNode(out DungeonMinimapNode current)
    {
        foreach (var node in Nodes)
        {
            if (node.NodeId == CurrentNodeId)
            {
                current = node;
                return true;
            }
        }
        current = default;
        return false;
    }

    public static string GetRoleDisplayName(DungeonRoomRole role) => role switch
    {
        DungeonRoomRole.Start => "起点",
        DungeonRoomRole.Normal => "战斗房",
        DungeonRoomRole.Supply => "补给房",
        DungeonRoomRole.Elite => "精英房",
        DungeonRoomRole.Boss => "Boss房",
        DungeonRoomRole.Shop => "商店房",
        DungeonRoomRole.Ore => "矿石房",
        DungeonRoomRole.Portal => "传送门房",
        _ => "未知房",
    };

    public static string GetRoleShortIcon(DungeonRoomRole role) => role switch
    {
        DungeonRoomRole.Start => "S",
        DungeonRoomRole.Supply => "C",
        DungeonRoomRole.Elite => "!",
        DungeonRoomRole.Boss => "B",
        DungeonRoomRole.Shop => "$",
        DungeonRoomRole.Ore => "O",
        DungeonRoomRole.Portal => "P",
        _ => "",
    };
}

/// <summary>单个可见小地图房间的渲染几何与样式描述。</summary>
public readonly record struct DungeonMinimapCellLayout(
    uint NodeId,
    int GridX,
    int GridY,
    DungeonRoomRole Role,
    DungeonMinimapFogState FogState,
    bool Cleared,
    Rect2 Rect,
    string IconGlyph,
    string FillHex,
    string BorderHex,
    string IconHex);

/// <summary>连接两个可见小地图房间的走廊线段。</summary>
public readonly record struct DungeonMinimapCorridorLayout(
    uint FromNodeId,
    uint ToNodeId,
    Vector2 Start,
    Vector2 End,
    bool BothVisited);

/// <summary>2D 网格小地图计算结果（含迷雾裁剪后的房间格与走廊边）。</summary>
public sealed class DungeonMinimapLayout
{
    public static DungeonMinimapLayout Empty { get; } = new(
        Array.Empty<DungeonMinimapCellLayout>(),
        Array.Empty<DungeonMinimapCorridorLayout>(),
        0,
        0);

    public IReadOnlyList<DungeonMinimapCellLayout> Cells { get; }
    public IReadOnlyList<DungeonMinimapCorridorLayout> Corridors { get; }
    public int VisitedCount { get; }
    public int TotalNodeCount { get; }

    public DungeonMinimapLayout(
        IReadOnlyList<DungeonMinimapCellLayout> cells,
        IReadOnlyList<DungeonMinimapCorridorLayout> corridors,
        int visitedCount,
        int totalNodeCount)
    {
        Cells = cells;
        Corridors = corridors;
        VisitedCount = visitedCount;
        TotalNodeCount = totalNodeCount;
    }
}

/// <summary>
/// 2D 网格小地图迷雾与布局纯 C# 计算器：
/// - 仅显示已探索房（Visited）、当前房（Current）及与已探索房通过门相连的未进入邻接房（Discovered）；
/// - 未发现节点保持迷雾隐藏；
/// - 将所有可见节点自动居中缩放进目标画布矩形。
/// </summary>
public static class DungeonMinimapLayoutCalculator
{
    private const float CanvasPadding = 8f;
    private const float MaxCellSize = 22f;
    private const float MinCellSize = 10f;
    private const float GapRatio = 0.42f;

    public static DungeonMinimapLayout Build(
        DungeonMinimapModel? model,
        float canvasWidth,
        float canvasHeight,
        bool northIsPositiveY = true,
        float padding = CanvasPadding)
    {
        if (model == null || model.Nodes.Count == 0 || canvasWidth <= 0f || canvasHeight <= 0f)
            return DungeonMinimapLayout.Empty;

        var byCoord = new Dictionary<(int X, int Y), DungeonMinimapNode>(model.Nodes.Count);
        var fogById = new Dictionary<uint, DungeonMinimapFogState>(model.Nodes.Count);
        var visitedCount = 0;

        foreach (var node in model.Nodes)
        {
            byCoord[(node.GridX, node.GridY)] = node;
            if (node.NodeId == model.CurrentNodeId)
            {
                fogById[node.NodeId] = DungeonMinimapFogState.Current;
                visitedCount++;
            }
            else if (node.Visited)
            {
                fogById[node.NodeId] = DungeonMinimapFogState.Visited;
                visitedCount++;
            }
            else
            {
                fogById[node.NodeId] = DungeonMinimapFogState.Hidden;
            }
        }

        var dyNorth = northIsPositiveY ? 1 : -1;
        var edgeSet = new HashSet<(uint A, uint B)>();
        var edges = new List<(DungeonMinimapNode From, DungeonMinimapNode To, bool BothVisited)>();

        foreach (var node in model.Nodes)
        {
            var state = fogById[node.NodeId];
            if (state is not (DungeonMinimapFogState.Current or DungeonMinimapFogState.Visited))
                continue;

            TryRevealNeighbor(node, DungeonDoorMask.North, 0, dyNorth, byCoord, fogById, edgeSet, edges);
            TryRevealNeighbor(node, DungeonDoorMask.South, 0, -dyNorth, byCoord, fogById, edgeSet, edges);
            TryRevealNeighbor(node, DungeonDoorMask.East, 1, 0, byCoord, fogById, edgeSet, edges);
            TryRevealNeighbor(node, DungeonDoorMask.West, -1, 0, byCoord, fogById, edgeSet, edges);
        }

        var visibleNodes = new List<DungeonMinimapNode>(model.Nodes.Count);
        var minX = int.MaxValue;
        var maxX = int.MinValue;
        var minY = int.MaxValue;
        var maxY = int.MinValue;

        foreach (var node in model.Nodes)
        {
            if (fogById[node.NodeId] == DungeonMinimapFogState.Hidden)
                continue;

            visibleNodes.Add(node);
            if (node.GridX < minX) minX = node.GridX;
            if (node.GridX > maxX) maxX = node.GridX;
            if (node.GridY < minY) minY = node.GridY;
            if (node.GridY > maxY) maxY = node.GridY;
        }

        if (visibleNodes.Count == 0)
            return new DungeonMinimapLayout(
                Array.Empty<DungeonMinimapCellLayout>(),
                Array.Empty<DungeonMinimapCorridorLayout>(),
                visitedCount,
                model.Nodes.Count);

        var safePadding = Math.Max(0f, padding);
        var cols = Math.Max(1, maxX - minX + 1);
        var rows = Math.Max(1, maxY - minY + 1);
        var availW = Math.Max(16f, canvasWidth - safePadding * 2f);
        var availH = Math.Max(16f, canvasHeight - safePadding * 2f);

        // cols * cell + (cols - 1) * (cell * GapRatio) <= availW
        var widthFactor = cols + (cols - 1) * GapRatio;
        var heightFactor = rows + (rows - 1) * GapRatio;
        var rawCell = Math.Min(availW / widthFactor, availH / heightFactor);
        var cellSize = Math.Clamp(rawCell, MinCellSize, MaxCellSize);
        var gap = Math.Max(3f, cellSize * GapRatio);
        var step = cellSize + gap;

        var totalW = cols * cellSize + (cols - 1) * gap;
        var totalH = rows * cellSize + (rows - 1) * gap;
        var originX = (canvasWidth - totalW) * 0.5f;
        var originY = (canvasHeight - totalH) * 0.5f;

        var rectById = new Dictionary<uint, Rect2>(visibleNodes.Count);
        var cells = new List<DungeonMinimapCellLayout>(visibleNodes.Count);

        foreach (var node in visibleNodes)
        {
            var col = node.GridX - minX;
            var row = northIsPositiveY ? (maxY - node.GridY) : (node.GridY - minY);
            var rect = new Rect2(originX + col * step, originY + row * step, cellSize, cellSize);
            rectById[node.NodeId] = rect;

            var fogState = fogById[node.NodeId];
            var (fillHex, borderHex, iconHex) = ResolveColors(node.Role, fogState, node.Cleared);
            var iconGlyph = DungeonMinimapModel.GetRoleShortIcon(node.Role);
            cells.Add(new DungeonMinimapCellLayout(
                node.NodeId,
                node.GridX,
                node.GridY,
                node.Role,
                fogState,
                node.Cleared,
                rect,
                iconGlyph,
                fillHex,
                borderHex,
                iconHex));
        }

        var corridors = new List<DungeonMinimapCorridorLayout>(edges.Count);
        foreach (var (from, to, bothVisited) in edges)
        {
            if (!rectById.TryGetValue(from.NodeId, out var fromRect) || !rectById.TryGetValue(to.NodeId, out var toRect))
                continue;

            corridors.Add(new DungeonMinimapCorridorLayout(
                from.NodeId,
                to.NodeId,
                fromRect.GetCenter(),
                toRect.GetCenter(),
                bothVisited));
        }

        return new DungeonMinimapLayout(cells, corridors, visitedCount, model.Nodes.Count);
    }

    private static void TryRevealNeighbor(
        DungeonMinimapNode node,
        uint dirBit,
        int dx,
        int dy,
        Dictionary<(int X, int Y), DungeonMinimapNode> byCoord,
        Dictionary<uint, DungeonMinimapFogState> fogById,
        HashSet<(uint A, uint B)> edgeSet,
        List<(DungeonMinimapNode From, DungeonMinimapNode To, bool BothVisited)> edges)
    {
        if ((node.DoorsMask & dirBit) == 0)
            return;

        if (!byCoord.TryGetValue((node.GridX + dx, node.GridY + dy), out var neighbor))
            return;

        if (fogById[neighbor.NodeId] == DungeonMinimapFogState.Hidden)
            fogById[neighbor.NodeId] = DungeonMinimapFogState.Discovered;

        var key = node.NodeId < neighbor.NodeId
            ? (node.NodeId, neighbor.NodeId)
            : (neighbor.NodeId, node.NodeId);
        if (edgeSet.Add(key))
        {
            var bothVisited = fogById[neighbor.NodeId] is DungeonMinimapFogState.Visited or DungeonMinimapFogState.Current;
            edges.Add((node, neighbor, bothVisited));
        }
    }

    private static (string FillHex, string BorderHex, string IconHex) ResolveColors(
        DungeonRoomRole role,
        DungeonMinimapFogState fogState,
        bool cleared)
    {
        var iconHex = role switch
        {
            DungeonRoomRole.Boss => "f87171",
            DungeonRoomRole.Shop => "fbbf24",
            DungeonRoomRole.Ore => "38bdf8",
            DungeonRoomRole.Supply => "34d399",
            DungeonRoomRole.Portal => "c084fc",
            DungeonRoomRole.Elite => "fb923c",
            DungeonRoomRole.Start => "7dd3fc",
            _ => "cbd5e1",
        };

        if (fogState == DungeonMinimapFogState.Discovered)
            return ("1f2937", "64748b", iconHex);

        var fillHex = role switch
        {
            DungeonRoomRole.Start => "1e4e5f",
            DungeonRoomRole.Supply => "165b4c",
            DungeonRoomRole.Elite => cleared ? "5c3a21" : "7c2d12",
            DungeonRoomRole.Boss => cleared ? "7f1d1d" : "991b1b",
            DungeonRoomRole.Shop => "6b4c12",
            DungeonRoomRole.Ore => "155e75",
            DungeonRoomRole.Portal => "4c1d95",
            _ => cleared ? "244c5c" : "475569",
        };

        var borderHex = fogState == DungeonMinimapFogState.Current
            ? "f8fafc"
            : role switch
            {
                DungeonRoomRole.Boss => "fca5a5",
                DungeonRoomRole.Shop => "fde047",
                DungeonRoomRole.Ore => "7dd3fc",
                DungeonRoomRole.Supply => "6ee7b7",
                DungeonRoomRole.Portal => "d8b4fe",
                DungeonRoomRole.Elite => "fdba74",
                _ => cleared ? "67e8f9" : "94a3b8",
            };

        return (fillHex, borderHex, iconHex);
    }
}
