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
}
