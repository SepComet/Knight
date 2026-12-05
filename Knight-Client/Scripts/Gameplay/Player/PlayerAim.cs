#nullable enable
using System.Collections.Generic;
using Godot;

namespace SepCore.Gameplay.Player;

/// <summary>Local aim selection; targets opt in through the attackable group and leave it on death.</summary>
public static class PlayerAim
{
    public static Node2D? NearestTarget(SceneTree tree, Vector2 origin)
    {
        Node2D? nearest = null;
        var best = float.PositiveInfinity;
        foreach (var node in tree.GetNodesInGroup("attackable"))
        {
            if (node is not Node2D target || !target.IsVisibleInTree() || target.IsQueuedForDeletion()) continue;
            var distance = origin.DistanceSquaredTo(target.GlobalPosition);
            if (distance >= best) continue;
            nearest = target;
            best = distance;
        }
        return nearest;
    }

    /// <summary>将场景树中 attackable 节点转换为自动瞄准候选列表（用于单机训练场回退路径）。</summary>
    public static List<AutoAimCandidate> CollectAttackableCandidates(SceneTree tree)
    {
        var list = new List<AutoAimCandidate>();
        uint syntheticId = 1;
        foreach (var node in tree.GetNodesInGroup("attackable"))
        {
            if (node is not Node2D target || !target.IsVisibleInTree() || target.IsQueuedForDeletion())
                continue;
            var kind = target.IsInGroup("destructible")
                ? AutoAimTargetKind.Destructible
                : AutoAimTargetKind.Enemy;
            list.Add(new AutoAimCandidate(syntheticId++, kind, target.GlobalPosition, Alive: true));
        }
        return list;
    }
}
