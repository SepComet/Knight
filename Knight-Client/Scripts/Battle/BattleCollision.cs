#nullable enable
using System;
using System.Collections.Generic;

namespace SepCore.Battle;

/// <summary>纯 C# 服务端世界坐标系下的二维向量（1 单位 = 1 tile，+X 右，+Y 上）。</summary>
public readonly record struct BattleVec2(float X, float Y);

/// <summary>
/// 纯 C# 圆形与 AABB 碰撞解算（与服务端 <c>Knight-Server/internal/world/collision.go</c> 逐行数学等价）。
/// 供 M2 客户端本地预测与校正重放使用，不依赖 Godot 物理引擎。
/// </summary>
public static class BattleCollision
{
    /// <summary>玩家碰撞半径（世界单位，由 Luban TbGlobalConfig 驱动）。</summary>
    public static float DefaultPlayerRadius => GameCatalog.Global.DefaultPlayerColliderRadius;

    /// <summary>子弹碰墙判定使用的紧凑半径上限（与服务端 combat.go projectileWallRadiusMax 一致）。</summary>
    public const float ProjectileWallRadiusMax = 0.06f;

    public static float GetProjectileWallRadius(float projColliderRadius)
    {
        if (!float.IsFinite(projColliderRadius) || projColliderRadius <= 0f)
            return 0f;
        return MathF.Min(projColliderRadius, ProjectileWallRadiusMax);
    }

    private static int MaxIterations => Math.Max(1, GameCatalog.Global.CollisionMaxIterations);

    /// <summary>
    /// 将圆心为 <paramref name="pos"/>、半径为 <paramref name="radius"/> 的圆形约束在房间范围内且不穿透任何墙体 AABB。
    /// 迭代解算多墙拐角接触，沿最短穿透法线推出，天然支持贴墙滑动。
    /// </summary>
    public static BattleVec2 ResolveCollisions(BattleVec2 pos, float radius, IBattleCollisionWorld world)
    {
        ArgumentNullException.ThrowIfNull(world);
        return ResolveCollisions(pos, radius, world.WidthTiles, world.HeightTiles, world.CollisionWalls);
    }

    /// <inheritdoc cref="ResolveCollisions(BattleVec2, float, IBattleCollisionWorld)"/>
    public static BattleVec2 ResolveCollisions(
        BattleVec2 pos,
        float radius,
        float roomWidth,
        float roomHeight,
        IReadOnlyList<BattleWallAabb> walls)
    {
        ArgumentNullException.ThrowIfNull(walls);
        pos = ClampToRoomBounds(pos, radius, roomWidth, roomHeight);
        for (var i = 0; i < MaxIterations; i++)
        {
            var moved = false;
            for (var w = 0; w < walls.Count; w++)
            {
                var (next, hit) = ResolveCircleAabb(pos, radius, walls[w]);
                if (hit)
                {
                    pos = next;
                    moved = true;
                }
            }
            if (!moved)
                break;
        }
        return ClampToRoomBounds(pos, radius, roomWidth, roomHeight);
    }

    /// <summary>将圆心约束在房间边界内 [radius, width - radius] x [radius, height - radius]。</summary>
    public static BattleVec2 ClampToRoomBounds(BattleVec2 pos, float radius, float roomWidth, float roomHeight)
    {
        var minX = radius;
        var maxX = roomWidth - radius;
        var minY = radius;
        var maxY = roomHeight - radius;
        var x = pos.X;
        var y = pos.Y;

        if (minX <= maxX)
        {
            if (x < minX)
                x = minX;
            else if (x > maxX)
                x = maxX;
        }

        if (minY <= maxY)
        {
            if (y < minY)
                y = minY;
            else if (y > maxY)
                y = maxY;
        }

        return new BattleVec2(x, y);
    }

    /// <summary>检测并解算圆形与 AABB 的重叠；未重叠返回 (pos, false)。</summary>
    public static (BattleVec2 Position, bool Hit) ResolveCircleAabb(BattleVec2 pos, float radius, BattleWallAabb wall)
    {
        var cx = ClampF32(pos.X, wall.MinX, wall.MaxX);
        var cy = ClampF32(pos.Y, wall.MinY, wall.MaxY);

        double dx = pos.X - cx;
        double dy = pos.Y - cy;
        double distSq = dx * dx + dy * dy;
        double rad = radius;

        if (distSq >= rad * rad)
            return (pos, false);

        if (distSq > 1e-12)
        {
            double dist = Math.Sqrt(distSq);
            double push = rad - dist;
            return (
                new BattleVec2(
                    pos.X + (float)(dx / dist * push),
                    pos.Y + (float)(dy / dist * push)),
                true);
        }

        // 圆心落入 AABB 内部：沿穿透最浅的边推出（顺序与服务端 collision.go 完全一致）
        float penLeft = pos.X - wall.MinX;
        float penRight = wall.MaxX - pos.X;
        float penBottom = pos.Y - wall.MinY;
        float penTop = wall.MaxY - pos.Y;

        float minPen = penLeft;
        var resolved = new BattleVec2(wall.MinX - radius, pos.Y);
        if (penRight < minPen)
        {
            minPen = penRight;
            resolved = new BattleVec2(wall.MaxX + radius, pos.Y);
        }
        if (penBottom < minPen)
        {
            minPen = penBottom;
            resolved = new BattleVec2(pos.X, wall.MinY - radius);
        }
        if (penTop < minPen)
        {
            resolved = new BattleVec2(pos.X, wall.MaxY + radius);
        }
        return (resolved, true);
    }

    /// <summary>检测圆是否与房间边界外或任一生效墙体 AABB 相交（与服务端 collision.go circleHitsAnyWall 等价）。</summary>
    public static bool CircleHitsAnyWall(BattleVec2 pos, float radius, IBattleCollisionWorld world)
    {
        ArgumentNullException.ThrowIfNull(world);
        return CircleHitsAnyWall(pos, radius, world.WidthTiles, world.HeightTiles, world.CollisionWalls);
    }

    public static bool CircleHitsAnyWall(
        BattleVec2 pos,
        float radius,
        float roomWidth,
        float roomHeight,
        IReadOnlyList<BattleWallAabb> walls)
    {
        ArgumentNullException.ThrowIfNull(walls);
        var r = MathF.Max(0f, radius);
        if (pos.X - r < 0f || pos.X + r > roomWidth || pos.Y - r < 0f || pos.Y + r > roomHeight)
            return true;

        var rSq = (double)r * r;
        for (var i = 0; i < walls.Count; i++)
        {
            var wall = walls[i];
            var cx = ClampF32(pos.X, wall.MinX, wall.MaxX);
            var cy = ClampF32(pos.Y, wall.MinY, wall.MaxY);
            double dx = pos.X - cx;
            double dy = pos.Y - cy;
            if (dx * dx + dy * dy < rSq)
                return true;
        }
        return false;
    }

    /// <summary>
    /// 扫掠检测圆心从 <paramref name="start"/> 到 <paramref name="end"/> 的线段与房间边界及生效墙体的首次接触点
    /// （与服务端 collision.go sweepCircleAgainstWalls 数学等价）。
    /// </summary>
    public static (BattleVec2 Position, bool Hit) SweepCircleAgainstWalls(
        BattleVec2 start,
        BattleVec2 end,
        float radius,
        IBattleCollisionWorld world)
    {
        ArgumentNullException.ThrowIfNull(world);
        return SweepCircleAgainstWalls(start, end, radius, world.WidthTiles, world.HeightTiles, world.CollisionWalls);
    }

    public static (BattleVec2 Position, bool Hit) SweepCircleAgainstWalls(
        BattleVec2 start,
        BattleVec2 end,
        float radius,
        float roomWidth,
        float roomHeight,
        IReadOnlyList<BattleWallAabb> walls)
    {
        ArgumentNullException.ThrowIfNull(walls);
        var r = MathF.Max(0f, radius);
        if (CircleHitsAnyWall(start, r, roomWidth, roomHeight, walls))
            return (start, true);

        double dx = end.X - start.X;
        double dy = end.Y - start.Y;
        if (dx * dx + dy * dy < 1e-12)
            return (end, false);

        var bestT = 2.0;
        var hit = false;

        double minBoundX = r;
        double maxBoundX = roomWidth - r;
        double minBoundY = r;
        double maxBoundY = roomHeight - r;

        if (dx < -1e-9 && end.X < minBoundX)
        {
            var t = (minBoundX - start.X) / dx;
            if (t >= 0.0 && t < bestT)
            {
                bestT = t;
                hit = true;
            }
        }
        else if (dx > 1e-9 && end.X > maxBoundX)
        {
            var t = (maxBoundX - start.X) / dx;
            if (t >= 0.0 && t < bestT)
            {
                bestT = t;
                hit = true;
            }
        }

        if (dy < -1e-9 && end.Y < minBoundY)
        {
            var t = (minBoundY - start.Y) / dy;
            if (t >= 0.0 && t < bestT)
            {
                bestT = t;
                hit = true;
            }
        }
        else if (dy > 1e-9 && end.Y > maxBoundY)
        {
            var t = (maxBoundY - start.Y) / dy;
            if (t >= 0.0 && t < bestT)
            {
                bestT = t;
                hit = true;
            }
        }

        double r64 = r;
        for (var i = 0; i < walls.Count; i++)
        {
            var wall = walls[i];
            if (TryRaycastExpandedAabb(
                start.X, start.Y, dx, dy,
                wall.MinX - r64, wall.MinY - r64,
                wall.MaxX + r64, wall.MaxY + r64,
                out var t) && t < bestT)
            {
                bestT = t;
                hit = true;
            }
        }

        if (!hit || bestT > 1.0)
            return (end, false);
        if (bestT < 0.0)
            bestT = 0.0;

        return (
            new BattleVec2(
                start.X + (float)(dx * bestT),
                start.Y + (float)(dy * bestT)),
            true);
    }

    private static bool TryRaycastExpandedAabb(
        double sx,
        double sy,
        double dx,
        double dy,
        double minX,
        double minY,
        double maxX,
        double maxY,
        out double hitT)
    {
        hitT = 0.0;
        var tMin = 0.0;
        var tMax = 1.0;

        if (Math.Abs(dx) < 1e-12)
        {
            if (sx <= minX || sx >= maxX)
                return false;
        }
        else
        {
            var invD = 1.0 / dx;
            var t1 = (minX - sx) * invD;
            var t2 = (maxX - sx) * invD;
            if (t1 > t2)
                (t1, t2) = (t2, t1);
            if (t1 > tMin)
                tMin = t1;
            if (t2 < tMax)
                tMax = t2;
            if (tMin > tMax)
                return false;
        }

        if (Math.Abs(dy) < 1e-12)
        {
            if (sy <= minY || sy >= maxY)
                return false;
        }
        else
        {
            var invD = 1.0 / dy;
            var t1 = (minY - sy) * invD;
            var t2 = (maxY - sy) * invD;
            if (t1 > t2)
                (t1, t2) = (t2, t1);
            if (t1 > tMin)
                tMin = t1;
            if (t2 < tMax)
                tMax = t2;
            if (tMin > tMax)
                return false;
        }

        if (tMax < 0.0 || tMin > 1.0)
            return false;

        hitT = tMin < 0.0 ? 0.0 : tMin;
        return true;
    }

    private static float ClampF32(float v, float lo, float hi)
    {
        if (v < lo)
            return lo;
        if (v > hi)
            return hi;
        return v;
    }
}
