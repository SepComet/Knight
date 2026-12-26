#nullable enable
using System;
using System.Collections.Generic;
using Godot;
using SepCore.Battle;

namespace SepCore.Gameplay.Player;

/// <summary>移动端自动瞄准锁定目标类别。</summary>
public enum AutoAimTargetKind
{
    None = 0,
    Enemy = 1,
    Destructible = 2,
    Ally = 3,
}

/// <summary>自动瞄准候选实体快照（纯值对象，与场景树解耦）。</summary>
public readonly record struct AutoAimCandidate(
    uint EntityId,
    AutoAimTargetKind Kind,
    Vector2 Position,
    bool Alive = true,
    float HealthRatio = 1.0f);

/// <summary>自动瞄准决策输出（仅决定初始发射角 aim_angle，服务端仍生成独立飞行子弹，绝非 Hitscan）。</summary>
public readonly record struct AutoAimResult(
    float AimRadians,
    uint TargetEntityId,
    AutoAimTargetKind TargetKind,
    Vector2 TargetPosition)
{
    public bool HasTarget => TargetKind != AutoAimTargetKind.None && TargetEntityId != 0;

    public string TargetKindName => TargetKind switch
    {
        AutoAimTargetKind.Ally => "ally",
        AutoAimTargetKind.Enemy => "enemy",
        AutoAimTargetKind.Destructible => "destructible",
        _ => "none",
    };
}

/// <summary>
/// 移动端自动瞄准 4 级优先级决策器（纯 C#，可直接单元测试）：
/// 0. 缺血/缺盾的存活站立队友（仅持有圣光医疗枪等医疗武器时进入候选，血盾比例最低优先、近似时最近优先）；
/// 1. 敌对怪物 / Boss（最近优先，距离 &lt;= maxRange）；
/// 2. 可破坏矿石（ENTITY_DESTRUCTIBLE，最近优先，仅在无敌怪时锁定，方便单键挖矿）；
/// 3. 当前摇杆移动方向（无目标且移动向量非零时沿移动方向瞄准；静止且无目标则保持当前朝向）。
/// </summary>
public static class AutoAimSelector
{
    public static float DefaultMaxRangeWorldTiles => GameCatalog.Global.AutoAimMaxRange;
    private static float MoveDeadzoneSq => GameCatalog.Global.MoveInputDeadzoneSq;
    private const float CoincidentEpsilonSq = 1e-8f;
    private const float AllyPriorityRatioTieEpsilon = 0.05f;

    public static AutoAimResult Select(
        Vector2 origin,
        IReadOnlyList<AutoAimCandidate>? candidates,
        Vector2 movement,
        float currentFacingRadians,
        float? maxRange = null)
    {
        var safeFacing = float.IsFinite(currentFacingRadians) ? currentFacingRadians : 0f;
        var effectiveMaxRange = maxRange ?? DefaultMaxRangeWorldTiles;
        var safeRange = float.IsFinite(effectiveMaxRange) && effectiveMaxRange > 0f ? effectiveMaxRange : 0f;
        var maxRangeSq = safeRange * safeRange;

        if (candidates != null && candidates.Count > 0 && maxRangeSq > 0f)
        {
            AutoAimCandidate? bestAlly = null;
            var bestAllyRatio = float.PositiveInfinity;
            var bestAllyDistSq = float.PositiveInfinity;

            AutoAimCandidate? bestEnemy = null;
            var bestEnemyDistSq = float.PositiveInfinity;

            AutoAimCandidate? bestDestructible = null;
            var bestDestructibleDistSq = float.PositiveInfinity;

            for (var i = 0; i < candidates.Count; i++)
            {
                var c = candidates[i];
                if (!c.Alive || c.EntityId == 0 || c.Kind == AutoAimTargetKind.None)
                    continue;
                if (!float.IsFinite(c.Position.X) || !float.IsFinite(c.Position.Y))
                    continue;

                var dx = c.Position.X - origin.X;
                var dy = c.Position.Y - origin.Y;
                var distSq = dx * dx + dy * dy;
                if (distSq > maxRangeSq)
                    continue;

                if (c.Kind == AutoAimTargetKind.Ally)
                {
                    var ratio = float.IsFinite(c.HealthRatio) ? Math.Clamp(c.HealthRatio, 0f, 1f) : 1f;
                    if (!bestAlly.HasValue
                        || ratio < bestAllyRatio - AllyPriorityRatioTieEpsilon
                        || (MathF.Abs(ratio - bestAllyRatio) <= AllyPriorityRatioTieEpsilon && distSq < bestAllyDistSq))
                    {
                        bestAllyRatio = ratio;
                        bestAllyDistSq = distSq;
                        bestAlly = c;
                    }
                }
                else if (c.Kind == AutoAimTargetKind.Enemy)
                {
                    if (distSq < bestEnemyDistSq)
                    {
                        bestEnemyDistSq = distSq;
                        bestEnemy = c;
                    }
                }
                else if (c.Kind == AutoAimTargetKind.Destructible)
                {
                    if (distSq < bestDestructibleDistSq)
                    {
                        bestDestructibleDistSq = distSq;
                        bestDestructible = c;
                    }
                }
            }

            if (bestAlly.HasValue)
            {
                var target = bestAlly.Value;
                var aim = ComputeAimAngle(origin, target.Position, safeFacing);
                return new AutoAimResult(aim, target.EntityId, AutoAimTargetKind.Ally, target.Position);
            }

            if (bestEnemy.HasValue)
            {
                var target = bestEnemy.Value;
                var aim = ComputeAimAngle(origin, target.Position, safeFacing);
                return new AutoAimResult(aim, target.EntityId, AutoAimTargetKind.Enemy, target.Position);
            }

            if (bestDestructible.HasValue)
            {
                var target = bestDestructible.Value;
                var aim = ComputeAimAngle(origin, target.Position, safeFacing);
                return new AutoAimResult(aim, target.EntityId, AutoAimTargetKind.Destructible, target.Position);
            }
        }

        if (float.IsFinite(movement.X) && float.IsFinite(movement.Y))
        {
            var moveLenSq = movement.X * movement.X + movement.Y * movement.Y;
            if (moveLenSq > MoveDeadzoneSq)
            {
                var moveAim = MathF.Atan2(movement.Y, movement.X);
                return new AutoAimResult(moveAim, 0u, AutoAimTargetKind.None, Vector2.Zero);
            }
        }

        return new AutoAimResult(safeFacing, 0u, AutoAimTargetKind.None, Vector2.Zero);
    }

    private static float ComputeAimAngle(Vector2 origin, Vector2 target, float fallbackRadians)
    {
        var dx = target.X - origin.X;
        var dy = target.Y - origin.Y;
        if (dx * dx + dy * dy <= CoincidentEpsilonSq)
            return fallbackRadians;
        return MathF.Atan2(dy, dx);
    }
}
