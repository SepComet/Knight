#nullable enable
using System;
using SepCore.Battle;
using SepCore.Definition;
using Xunit;

namespace SepCore.Tests;

public sealed class ProjectileMotionTests
{
    private static BattleCollisionWorld CreateHorizontalWallWorld() => new(
        widthTiles: 30f,
        heightTiles: 20f,
        collisionWalls: new[]
        {
            new BattleWallAabb(15f, 8f, 20f, 9f), // 1-tile 水平墙（同 Room_001）
        });

    [Fact]
    public void SweepCircleAgainstWalls_MatchesServerExactWallContactAndNoTunneling()
    {
        var world = CreateHorizontalWallWorld();
        var wallR = BattleCollision.GetProjectileWallRadius(0.25f);
        Assert.Equal(BattleCollision.ProjectileWallRadiusMax, wallR, 5);

        // 垂直向上射向 [15, 8, 20, 9]
        var (hitPos, hit) = BattleCollision.SweepCircleAgainstWalls(
            new BattleVec2(17.5f, 7.4f),
            new BattleVec2(17.5f, 9.4f),
            wallR,
            world);

        Assert.True(hit);
        Assert.Equal(17.5f, hitPos.X, 4);
        Assert.Equal(8.0f - wallR, hitPos.Y, 4);

        // 离墙 0.15 tile 平行飞过不应碰墙
        var (endPos, grazed) = BattleCollision.SweepCircleAgainstWalls(
            new BattleVec2(14.0f, 7.85f),
            new BattleVec2(21.0f, 7.85f),
            wallR,
            world);

        Assert.False(grazed);
        Assert.Equal(21.0f, endPos.X, 4);
    }

    [Fact]
    public void Tracker_ZeroDelayAdvancesImmediatelyAndConvergesMuzzleOffset()
    {
        var world = CreateHorizontalWallWorld();
        var wallR = BattleCollision.GetProjectileWallRadius(0.25f);
        var spawnLogical = new BattleVec2(10f, 4f);
        // 模拟枪口相对脚底逻辑生成点的偏移（向右 +0.32 tile、向上 +0.20 tile）
        var muzzleOffset = new BattleVec2(0.32f, 0.20f);

        var tracker = new ProjectileMotionTracker(
            configId: 1u,
            spawnPos: spawnLogical,
            facingDegrees: 0f,
            spawnTimeSeconds: 0.0,
            initialSpeedTilesPerSec: 18f,
            wallCollisionRadius: wallR,
            initialVisualOffsetTiles: muzzleOffset,
            fixedSpeed: true,
            smoothEnabled: true);

        // 第 0 帧渲染位置必须 100% 落在枪口，而不是脚底
        var p0 = tracker.GetRenderWorldPosition(world);
        Assert.Equal(spawnLogical.X + muzzleOffset.X, p0.X, 4);
        Assert.Equal(spawnLogical.Y + muzzleOffset.Y, p0.Y, 4);

        // 推进 1 帧 (1/60s) 立刻向前飞行，绝不冻结 100ms
        tracker.Advance(1f / 60f, world);
        Assert.True(tracker.LogicalPosition.X > spawnLogical.X + 0.25f);
        var p1 = tracker.GetRenderWorldPosition(world);
        Assert.True(p1.X > p0.X);

        // 飞行 0.25s 后视觉偏移已基本收敛回逻辑弹道
        for (var i = 0; i < 15; i++)
            tracker.Advance(1f / 60f, world);
        var pLater = tracker.GetRenderWorldPosition(world);
        Assert.InRange(MathF.Abs(pLater.Y - spawnLogical.Y), 0f, 0.02f);
    }

    [Fact]
    public void Tracker_DespawnLifetimeEnd_SnapsImpactToExactWallFace()
    {
        var world = CreateHorizontalWallWorld();
        var wallR = BattleCollision.GetProjectileWallRadius(0.25f);

        // 子弹位于墙前 0.5 tile 处，尚未到墙就收到服务端 DESPAWN_LIFETIME_END
        var tracker = new ProjectileMotionTracker(
            configId: 1u,
            spawnPos: new BattleVec2(17.5f, 7.5f),
            facingDegrees: 90f,
            spawnTimeSeconds: 0.0,
            initialSpeedTilesPerSec: 18f,
            wallCollisionRadius: wallR,
            fixedSpeed: true,
            smoothEnabled: true);

        var impact = tracker.ResolveDespawnImpactWorldPosition(DespawnReason.DespawnLifetimeEnd, world);
        Assert.Equal(17.5f, impact.X, 4);
        Assert.Equal(8.0f - wallR, impact.Y, 4);
    }

    [Fact]
    public void Tracker_DespawnLifetimeEnd_OpenSpaceKeepsCurrentPosition()
    {
        var world = CreateHorizontalWallWorld();
        var wallR = BattleCollision.GetProjectileWallRadius(0.25f);

        // 朝开阔空间飞行射程到期（前方无墙）
        var tracker = new ProjectileMotionTracker(
            configId: 1u,
            spawnPos: new BattleVec2(5f, 4f),
            facingDegrees: 0f,
            spawnTimeSeconds: 0.0,
            initialSpeedTilesPerSec: 18f,
            wallCollisionRadius: wallR,
            fixedSpeed: true,
            smoothEnabled: true);

        var impact = tracker.ResolveDespawnImpactWorldPosition(DespawnReason.DespawnLifetimeEnd, world);
        Assert.Equal(5f, impact.X, 4);
        Assert.Equal(4f, impact.Y, 4);
    }

    [Fact]
    public void Tracker_EnemyProjectile_RefinesSpeedFromSnapshots()
    {
        var world = CreateHorizontalWallWorld();
        var tracker = new ProjectileMotionTracker(
            configId: 11u,
            spawnPos: new BattleVec2(5f, 5f),
            facingDegrees: 0f,
            spawnTimeSeconds: 1.0,
            initialSpeedTilesPerSec: 9.0f,
            wallCollisionRadius: 0.06f,
            fixedSpeed: false,
            smoothEnabled: true);

        // 真实敌方弹道速度为 12 u/s，0.1s 后前进 1.2 tiles
        tracker.PushSnapshot(new BattleVec2(6.2f, 5f), 0f, alive: true, timestampSeconds: 1.1);
        Assert.InRange(tracker.SpeedTilesPerSec, 11.5f, 12.5f);

        tracker.Advance(0.05f, world);
        Assert.True(tracker.LogicalPosition.X > 5.5f);
    }

    [Fact]
    public void SweepCircleAgainstWallsWithNormal_ReturnsExactOutwardNormals()
    {
        var world = CreateHorizontalWallWorld();
        var wallR = BattleCollision.GetProjectileWallRadius(0.25f);

        // Hit bottom face of wall [15,8,20,9] moving +Y -> outward normal (0, -1)
        var (posBottom, normBottom, hitBottom) = BattleCollision.SweepCircleAgainstWallsWithNormal(
            new BattleVec2(17.5f, 7.2f),
            new BattleVec2(17.5f, 9.2f),
            wallR,
            world);
        Assert.True(hitBottom);
        Assert.Equal(8.0f - wallR, posBottom.Y, 4);
        Assert.Equal(0f, normBottom.X, 4);
        Assert.Equal(-1f, normBottom.Y, 4);

        // Hit top face of wall moving -Y -> outward normal (0, 1)
        var (posTop, normTop, hitTop) = BattleCollision.SweepCircleAgainstWallsWithNormal(
            new BattleVec2(17.5f, 9.8f),
            new BattleVec2(17.5f, 7.8f),
            wallR,
            world);
        Assert.True(hitTop);
        Assert.Equal(9.0f + wallR, posTop.Y, 4);
        Assert.Equal(0f, normTop.X, 4);
        Assert.Equal(1f, normTop.Y, 4);

        // Hit right room boundary moving +X -> outward normal (-1, 0)
        var (posRight, normRight, hitRight) = BattleCollision.SweepCircleAgainstWallsWithNormal(
            new BattleVec2(29.2f, 5f),
            new BattleVec2(30.5f, 5f),
            wallR,
            world);
        Assert.True(hitRight);
        Assert.Equal(30.0f - wallR, posRight.X, 4);
        Assert.Equal(-1f, normRight.X, 4);
        Assert.Equal(0f, normRight.Y, 4);
    }

    [Fact]
    public void Tracker_DirectionFlipOrWallDetach_UnlocksHitWallLocallyAndSnaps()
    {
        var world = CreateHorizontalWallWorld();
        var wallR = BattleCollision.GetProjectileWallRadius(0.25f);

        // Non-bounceable tracker hits the bottom wall face and stops
        var tracker = new ProjectileMotionTracker(
            configId: 1u,
            spawnPos: new BattleVec2(17.5f, 7.6f),
            facingDegrees: 90f,
            spawnTimeSeconds: 0.0,
            initialSpeedTilesPerSec: 18f,
            wallCollisionRadius: wallR,
            fixedSpeed: true,
            smoothEnabled: true,
            bounceable: false);
        tracker.Advance(0.05f, world);
        Assert.True(tracker.HitWallLocally);

        // Authoritative snapshot with > 20° heading flip (rebound downward -90°) unlocks & snaps
        tracker.PushSnapshot(new BattleVec2(17.5f, 7.5f), facingDegrees: -90f, alive: true, timestampSeconds: 0.07, world);
        Assert.False(tracker.HitWallLocally);
        Assert.Equal(-90f, tracker.FacingDegrees, 3);
        Assert.Equal(7.5f, tracker.LogicalPosition.Y, 4);

        // Hit wall again, then snapshot detaches along outward normal (0, -1) with same facing
        tracker.PushSnapshot(new BattleVec2(17.5f, 7.6f), facingDegrees: 90f, alive: true, timestampSeconds: 0.14, world);
        tracker.Advance(0.05f, world);
        Assert.True(tracker.HitWallLocally);

        tracker.PushSnapshot(new BattleVec2(17.5f, 7.2f), facingDegrees: 90f, alive: true, timestampSeconds: 0.21, world);
        Assert.False(tracker.HitWallLocally);
        Assert.Equal(7.2f, tracker.LogicalPosition.Y, 4);
    }

    [Fact]
    public void Tracker_BounceableProjectile_ReflectsSmoothlyOffWallWithoutStopping()
    {
        var world = CreateHorizontalWallWorld();
        var wallR = BattleCollision.GetProjectileWallRadius(0.26f);

        // Launch diagonally up-right (45°) toward horizontal wall at y=8
        var tracker = new ProjectileMotionTracker(
            configId: 7u,
            spawnPos: new BattleVec2(17.0f, 7.5f),
            facingDegrees: 45f,
            spawnTimeSeconds: 0.0,
            initialSpeedTilesPerSec: 20f,
            wallCollisionRadius: wallR,
            fixedSpeed: true,
            smoothEnabled: true,
            bounceable: true);

        tracker.Advance(0.06f, world); // travels 1.2 tiles: hits y=8-wallR and reflects down-right (-45°)
        Assert.False(tracker.HitWallLocally);
        Assert.True(tracker.LocalBounceCount >= 1);
        Assert.InRange(tracker.FacingDegrees, -47f, -43f);
        Assert.True(tracker.LogicalPosition.Y < 8.0f - wallR);
        Assert.True(tracker.LogicalPosition.X > 17.5f);
    }

    [Fact]
    public void SweepCircleAgainstWallsWithNormal_45DegreeCorner_AveragesBothAxesAndReversesBounce()
    {
        var world = CreateHorizontalWallWorld();
        var wallR = BattleCollision.GetProjectileWallRadius(0.25f);
        var invSqrt2 = 1f / MathF.Sqrt(2f);

        // Hit bottom-left expanded corner (15 - wallR, 8 - wallR) along exact 45° diagonal (+1, +1)
        var (hitPos, normal, hit) = BattleCollision.SweepCircleAgainstWallsWithNormal(
            new BattleVec2(14.0f - wallR, 7.0f - wallR),
            new BattleVec2(16.0f - wallR, 9.0f - wallR),
            wallR,
            world);

        Assert.True(hit);
        Assert.Equal(15.0f - wallR, hitPos.X, 4);
        Assert.Equal(8.0f - wallR, hitPos.Y, 4);
        Assert.Equal(-invSqrt2, normal.X, 4);
        Assert.Equal(-invSqrt2, normal.Y, 4);

        // Room top-right corner (30 - wallR, 20 - wallR) along exact 45° diagonal
        var (cornerPos, cornerNormal, cornerHit) = BattleCollision.SweepCircleAgainstWallsWithNormal(
            new BattleVec2(29.0f - wallR, 19.0f - wallR),
            new BattleVec2(31.0f - wallR, 21.0f - wallR),
            wallR,
            world);

        Assert.True(cornerHit);
        Assert.Equal(30.0f - wallR, cornerPos.X, 4);
        Assert.Equal(20.0f - wallR, cornerPos.Y, 4);
        Assert.Equal(-invSqrt2, cornerNormal.X, 4);
        Assert.Equal(-invSqrt2, cornerNormal.Y, 4);

        // Bounceable tracker hitting the AABB 45° corner reflects straight back (-135°)
        var tracker = new ProjectileMotionTracker(
            configId: 7u,
            spawnPos: new BattleVec2(14.5f - wallR, 7.5f - wallR),
            facingDegrees: 45f,
            spawnTimeSeconds: 0.0,
            initialSpeedTilesPerSec: 20f,
            wallCollisionRadius: wallR,
            fixedSpeed: true,
            smoothEnabled: true,
            bounceable: true);

        tracker.Advance(0.06f, world);
        Assert.False(tracker.HitWallLocally);
        Assert.Equal(1, tracker.LocalBounceCount);
        Assert.InRange(tracker.FacingDegrees, -137f, -133f);
        Assert.True(tracker.LogicalPosition.X < 15.0f - wallR);
        Assert.True(tracker.LogicalPosition.Y < 8.0f - wallR);
    }

    [Fact]
    public void SweepCircleAgainstWallsWithNormal_StartOverlapMultiWall_AccumulatesAndHasFallback()
    {
        var invSqrt2 = 1f / MathF.Sqrt(2f);
        var radius = 0.25f;
        var walls = new[]
        {
            new BattleWallAabb(0f, 0f, 2f, 10f),  // left wall
            new BattleWallAabb(0f, 0f, 10f, 2f),  // bottom wall
        };

        // Circle center (2.1, 2.1) overlaps both walls equally -> outward normal (+1/sqrt(2), +1/sqrt(2))
        var (pos, normal, hit) = BattleCollision.SweepCircleAgainstWallsWithNormal(
            new BattleVec2(2.1f, 2.1f),
            new BattleVec2(1.5f, 1.5f),
            radius,
            roomWidth: 20f,
            roomHeight: 20f,
            walls);

        Assert.True(hit);
        Assert.Equal(2.1f, pos.X, 4);
        Assert.Equal(2.1f, pos.Y, 4);
        Assert.Equal(invSqrt2, normal.X, 4);
        Assert.Equal(invSqrt2, normal.Y, 4);

        // Two opposite walls cancel push normals -> fallback uses normalized -direction
        var oppositeWalls = new[]
        {
            new BattleWallAabb(0f, 0f, 5.1f, 10f),  // pushes +X
            new BattleWallAabb(4.9f, 0f, 10f, 10f), // pushes -X
        };
        var (_, fallbackNorm, oppHit) = BattleCollision.SweepCircleAgainstWallsWithNormal(
            new BattleVec2(5.0f, 5.0f),
            new BattleVec2(5.0f, 6.0f),
            radius,
            roomWidth: 20f,
            roomHeight: 20f,
            oppositeWalls);

        Assert.True(oppHit);
        Assert.Equal(0f, fallbackNorm.X, 4);
        Assert.Equal(-1f, fallbackNorm.Y, 4);

        // Zero-length motion with cancelled normals falls back to unit (1, 0) instead of zero vector
        var (_, zeroFallback, zeroHit) = BattleCollision.SweepCircleAgainstWallsWithNormal(
            new BattleVec2(5.0f, 5.0f),
            new BattleVec2(5.0f, 5.0f),
            radius,
            roomWidth: 20f,
            roomHeight: 20f,
            oppositeWalls);

        Assert.True(zeroHit);
        Assert.Equal(1f, zeroFallback.X, 4);
        Assert.Equal(0f, zeroFallback.Y, 4);
    }

    [Fact]
    public void Tracker_HomingHighTurnRate_ConvergesSmoothlyAndHardSnapsOnWallOrLargeJump()
    {
        var world = CreateHorizontalWallWorld();
        var wallR = BattleCollision.GetProjectileWallRadius(0.25f);
        var initialOffset = new BattleVec2(0.25f, 0.15f);

        var tracker = new ProjectileMotionTracker(
            configId: 9u,
            spawnPos: new BattleVec2(5f, 5f),
            facingDegrees: 0f,
            spawnTimeSeconds: 0.0,
            initialSpeedTilesPerSec: 14f,
            wallCollisionRadius: wallR,
            initialVisualOffsetTiles: initialOffset,
            fixedSpeed: true,
            smoothEnabled: true,
            bounceable: false,
            homing: true);

        Assert.True(tracker.Homing);

        // 450°/s at 15Hz => 30° per snapshot (>20° bounce threshold, <=60° homing threshold)
        var authPos = new BattleVec2(5.9f, 5.2f);
        tracker.PushSnapshot(authPos, facingDegrees: 30f, alive: true, timestampSeconds: 0.067, world);

        // Should NOT hard-snap position or clear muzzle visual offset
        Assert.NotEqual(authPos.X, tracker.LogicalPosition.X);
        Assert.True(tracker.LogicalPosition.X > 5.0f && tracker.LogicalPosition.X < authPos.X);
        Assert.Equal(initialOffset.X, tracker.VisualOffsetTiles.X, 4);
        Assert.Equal(0f, tracker.FacingDegrees, 4);

        // Advancing frames converges heading smoothly toward 30°
        tracker.Advance(1f / 60f, world);
        Assert.InRange(tracker.FacingDegrees, 4f, 15f);
        tracker.Advance(1f / 60f, world);
        tracker.Advance(1f / 60f, world);
        Assert.InRange(tracker.FacingDegrees, 12f, 29f);

        // Next 30° turn (30° -> 60°) also avoids hard snap
        var prevX = tracker.LogicalPosition.X;
        var jumpPos = new BattleVec2(prevX + 0.8f, tracker.LogicalPosition.Y + 0.6f);
        tracker.PushSnapshot(jumpPos, facingDegrees: 60f, alive: true, timestampSeconds: 0.133, world);
        Assert.True(tracker.LogicalPosition.X < jumpPos.X - 0.1f);
        Assert.InRange(tracker.FacingDegrees, 12f, 29f);

        // Sudden >60° reversal (60° -> 150°, delta=90°) MUST hard-snap immediately
        var snapPos = new BattleVec2(8.0f, 6.0f);
        tracker.PushSnapshot(snapPos, facingDegrees: 150f, alive: true, timestampSeconds: 0.2, world);
        Assert.Equal(snapPos.X, tracker.LogicalPosition.X, 4);
        Assert.Equal(snapPos.Y, tracker.LogicalPosition.Y, 4);
        Assert.Equal(150f, tracker.FacingDegrees, 3);
        Assert.Equal(0f, tracker.VisualOffsetTiles.X, 4);

        // When HitWallLocally is true, a >20° turn unlocks and hard-snaps immediately
        tracker.PushSnapshot(new BattleVec2(17.5f, 7.6f), facingDegrees: 90f, alive: true, timestampSeconds: 0.25, world);
        tracker.Advance(0.05f, world);
        Assert.True(tracker.HitWallLocally);

        tracker.PushSnapshot(new BattleVec2(17.5f, 7.5f), facingDegrees: 120f, alive: true, timestampSeconds: 0.31, world);
        Assert.False(tracker.HitWallLocally);
        Assert.Equal(120f, tracker.FacingDegrees, 3);
        Assert.Equal(7.5f, tracker.LogicalPosition.Y, 4);
    }
}
