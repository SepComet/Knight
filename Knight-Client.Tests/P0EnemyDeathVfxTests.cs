#nullable enable
using Godot;
using SepCore.Battle;
using SepCore.Definition;
using Xunit;

namespace SepCore.Tests;

public class P0EnemyDeathVfxTests
{
    [Fact]
    public void ShouldSpawnEnemyDeathVfx_OnlyWhenNotClearingAndKilled()
    {
        Assert.True(BattleWorld.ShouldSpawnEnemyDeathVfx(clearingEntities: false, DespawnReason.DespawnKilled));

        Assert.False(BattleWorld.ShouldSpawnEnemyDeathVfx(clearingEntities: false, DespawnReason.DespawnRoomCleanup));
        Assert.False(BattleWorld.ShouldSpawnEnemyDeathVfx(clearingEntities: false, DespawnReason.DespawnConsumed));
        Assert.False(BattleWorld.ShouldSpawnEnemyDeathVfx(clearingEntities: false, DespawnReason.DespawnLifetimeEnd));

        Assert.False(BattleWorld.ShouldSpawnEnemyDeathVfx(clearingEntities: true, DespawnReason.DespawnKilled));
        Assert.False(BattleWorld.ShouldSpawnEnemyDeathVfx(clearingEntities: true, DespawnReason.DespawnRoomCleanup));
        Assert.False(BattleWorld.ShouldSpawnEnemyDeathVfx(clearingEntities: true, DespawnReason.DespawnConsumed));
        Assert.False(BattleWorld.ShouldSpawnEnemyDeathVfx(clearingEntities: true, DespawnReason.DespawnLifetimeEnd));
    }

    [Fact]
    public void EnemyDeathVfxResolver_NormalizesKnockbackDirectionAwayFromAttacker()
    {
        var spec = EnemyDeathVfxResolver.Resolve(
            isBoss: false,
            isElite: false,
            enemyGodotPos: new Vector2(100f, 100f),
            referenceAttackerGodotPos: new Vector2(70f, 60f));

        Assert.Equal(0.6f, spec.KnockbackDir.X, precision: 4);
        Assert.Equal(0.8f, spec.KnockbackDir.Y, precision: 4);
        Assert.Equal(1f, spec.KnockbackDir.Length(), precision: 4);
    }

    [Fact]
    public void EnemyDeathVfxResolver_FallsBackUpwardForNullCoincidentOrNonFinitePositions()
    {
        var expected = new Vector2(0f, -1f);

        Assert.Equal(expected, EnemyDeathVfxResolver.Resolve(false, false, new Vector2(50f, 50f), null).KnockbackDir);
        Assert.Equal(expected, EnemyDeathVfxResolver.Resolve(false, false, new Vector2(50f, 50f), new Vector2(50f, 50f)).KnockbackDir);
        Assert.Equal(expected, EnemyDeathVfxResolver.Resolve(false, false, new Vector2(50f, 50f), new Vector2(50.5f, 50.5f)).KnockbackDir);
        Assert.Equal(expected, EnemyDeathVfxResolver.Resolve(false, false, new Vector2(float.NaN, 50f), new Vector2(10f, 10f)).KnockbackDir);
        Assert.Equal(expected, EnemyDeathVfxResolver.Resolve(false, false, new Vector2(50f, 50f), new Vector2(float.PositiveInfinity, 10f)).KnockbackDir);
        Assert.Equal(expected, EnemyDeathVfxResolver.Resolve(false, false, new Vector2(50f, float.NaN), new Vector2(10f, float.NaN)).KnockbackDir);
    }

    [Fact]
    public void EnemyDeathVfxResolver_ReturnsDistinctSpecsWithInteger2xScale()
    {
        var normal = EnemyDeathVfxResolver.Resolve(isBoss: false, isElite: false, new Vector2(10f, 10f), new Vector2(0f, 10f));
        var elite = EnemyDeathVfxResolver.Resolve(isBoss: false, isElite: true, new Vector2(10f, 10f), new Vector2(0f, 10f));
        var boss = EnemyDeathVfxResolver.Resolve(isBoss: true, isElite: false, new Vector2(10f, 10f), new Vector2(0f, 10f));
        var eliteBoss = EnemyDeathVfxResolver.Resolve(isBoss: true, isElite: true, new Vector2(10f, 10f), new Vector2(0f, 10f));

        Assert.Equal(BattlePixelScale.Sprite, normal.SpriteScale);
        Assert.Equal(2f, normal.SpriteScale);
        Assert.Equal(2f, elite.SpriteScale);
        Assert.Equal(2f, boss.SpriteScale);
        Assert.Equal(2f, eliteBoss.SpriteScale);

        // Normal
        Assert.Equal(12f, normal.KnockbackDistancePx);
        Assert.Equal(4f, normal.HopHeightPx);
        Assert.Equal(2.0f, normal.CorpseHoldSec);
        Assert.Equal(0.45f, normal.CorpseFadeSec);
        Assert.Equal(5, normal.SparkCount);
        Assert.Equal(1, normal.SmokeBurstCount);
        Assert.False(normal.UseExplosionSheet);

        // Elite
        Assert.Equal(14f, elite.KnockbackDistancePx);
        Assert.Equal(4f, elite.HopHeightPx);
        Assert.Equal(2.4f, elite.CorpseHoldSec);
        Assert.Equal(0.50f, elite.CorpseFadeSec);
        Assert.Equal(8, elite.SparkCount);
        Assert.Equal(1, elite.SmokeBurstCount);
        Assert.False(elite.UseExplosionSheet);

        // Boss (takes precedence over isElite)
        Assert.Equal(18f, boss.KnockbackDistancePx);
        Assert.Equal(6f, boss.HopHeightPx);
        Assert.Equal(3.0f, boss.CorpseHoldSec);
        Assert.Equal(0.60f, boss.CorpseFadeSec);
        Assert.Equal(14, boss.SparkCount);
        Assert.Equal(2, boss.SmokeBurstCount);
        Assert.True(boss.UseExplosionSheet);
        Assert.Equal(boss, eliteBoss);
    }
}
