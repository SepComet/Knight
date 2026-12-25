#nullable enable
using System;
using System.Collections.Generic;
using System.IO;
using SepCore.Runtime.Entity;
using SepCore.Runtime.ObjectPool;
using Xunit;

namespace SepCore.Tests;

public class EntityComponentTests
{
    private sealed class FakePoolableEntity : IPoolable
    {
        public string AssetName { get; }
        public int Id { get; }
        public int SpawnCount { get; private set; }
        public int DespawnCount { get; private set; }
        public List<string> Events { get; } = new();

        public FakePoolableEntity(string assetName, int id)
        {
            AssetName = assetName;
            Id = id;
        }

        public void OnSpawn()
        {
            SpawnCount++;
            Events.Add("OnSpawn");
        }

        public void OnDespawn()
        {
            DespawnCount++;
            Events.Add("OnDespawn");
        }
    }

    private static string ClientRootDir => Path.GetFullPath(Path.Combine(
        AppContext.BaseDirectory,
        "..", "..", "..", "..",
        "Knight-Client"));

    private static string ResolveDiskPathFromResPath(string resPath)
    {
        Assert.StartsWith("res://", resPath, StringComparison.OrdinalIgnoreCase);
        var rel = resPath["res://".Length..].Replace('/', Path.DirectorySeparatorChar);
        return Path.Combine(ClientRootDir, rel);
    }

    [Fact]
    public void EntityPoolRegistry_PooledShowAndHide_ReusesInstanceAndInvokesPoolableLifecycle()
    {
        var nextId = 0;
        var registry = new EntityPoolRegistry<FakePoolableEntity>(
            asset => new FakePoolableEntity(asset, ++nextId));

        var first = registry.Show(EntityAssetNames.BattleProjectile);
        Assert.Equal(1, nextId);
        Assert.Equal(1, first.SpawnCount);
        Assert.Equal(0, first.DespawnCount);
        Assert.True(registry.IsManaged(first));
        Assert.Equal(1, registry.ActiveCount);
        Assert.Equal((0, 1), registry.GetPoolStats(EntityAssetNames.BattleProjectile));

        Assert.True(registry.Hide(first));
        Assert.Equal(1, first.DespawnCount);
        Assert.False(registry.IsManaged(first));
        Assert.Equal(0, registry.ActiveCount);
        Assert.Equal((1, 0), registry.GetPoolStats(EntityAssetNames.BattleProjectile));

        var second = registry.Show(EntityAssetNames.BattleProjectile);
        Assert.Same(first, second);
        Assert.Equal(1, nextId);
        Assert.Equal(2, second.SpawnCount);
        Assert.Equal(1, second.DespawnCount);
        Assert.True(registry.IsManaged(second));
        Assert.Equal(1, registry.ActiveCount);
        Assert.Equal((0, 1), registry.GetPoolStats(EntityAssetNames.BattleProjectile));
    }

    [Fact]
    public void EntityPoolRegistry_UnpooledShowAndHide_InvokesLifecycleAndDisposeCallback()
    {
        var nextId = 0;
        var registry = new EntityPoolRegistry<FakePoolableEntity>(
            asset => new FakePoolableEntity(asset, ++nextId));

        var player = registry.Show(EntityAssetNames.Knight, usePool: false);
        Assert.Equal(1, player.SpawnCount);
        Assert.Equal(0, player.DespawnCount);
        Assert.True(registry.IsManaged(player));
        Assert.Equal(1, registry.ActiveCount);
        Assert.Equal((0, 1), registry.GetPoolStats(EntityAssetNames.Knight));

        var disposed = new List<FakePoolableEntity>();
        Assert.True(registry.Hide(player, item =>
        {
            item.Events.Add("Dispose");
            disposed.Add(item);
        }));

        Assert.Single(disposed);
        Assert.Same(player, disposed[0]);
        Assert.Equal(new[] { "OnSpawn", "OnDespawn", "Dispose" }, player.Events);
        Assert.False(registry.IsManaged(player));
        Assert.Equal(0, registry.ActiveCount);
        Assert.Equal((0, 0), registry.GetPoolStats(EntityAssetNames.Knight));

        // Subsequent unpooled Show creates a brand new instance rather than reusing.
        var player2 = registry.Show(EntityAssetNames.Knight, usePool: false);
        Assert.NotSame(player, player2);
        Assert.Equal(2, nextId);
    }

    [Fact]
    public void EntityPoolRegistry_HideUnknownNullOrDoubleHide_ReturnsFalseSafely()
    {
        var nextId = 0;
        var registry = new EntityPoolRegistry<FakePoolableEntity>(
            asset => new FakePoolableEntity(asset, ++nextId));

        var foreign = new FakePoolableEntity(EntityAssetNames.EnemyMelee, 999);
        var disposeCount = 0;

        Assert.False(registry.Hide(null, _ => disposeCount++));
        Assert.False(registry.Hide(foreign, _ => disposeCount++));
        Assert.Equal(0, foreign.DespawnCount);
        Assert.Equal(0, disposeCount);

        var managed = registry.Show(EntityAssetNames.EnemyMelee);
        Assert.True(registry.Hide(managed, _ => disposeCount++));
        Assert.False(registry.Hide(managed, _ => disposeCount++));
        Assert.Equal(1, managed.DespawnCount);
        Assert.Equal(0, disposeCount);
    }

    [Fact]
    public void EntityPoolRegistry_HideAll_WithFilterAndWithoutFilter_HidesMatchingOnly()
    {
        var nextId = 0;
        var registry = new EntityPoolRegistry<FakePoolableEntity>(
            asset => new FakePoolableEntity(asset, ++nextId));

        var enemy1 = registry.Show(EntityAssetNames.EnemyMelee, usePool: true);
        var enemy2 = registry.Show(EntityAssetNames.EnemyMelee, usePool: true);
        var proj = registry.Show(EntityAssetNames.BattleProjectile, usePool: true);
        var player = registry.Show(EntityAssetNames.Knight, usePool: false);

        Assert.Equal(4, registry.ActiveCount);

        var disposed = new List<FakePoolableEntity>();
        var hiddenEnemies = registry.HideAll(
            e => e.AssetName == EntityAssetNames.EnemyMelee,
            item => disposed.Add(item));

        Assert.Equal(2, hiddenEnemies);
        Assert.Empty(disposed);
        Assert.False(registry.IsManaged(enemy1));
        Assert.False(registry.IsManaged(enemy2));
        Assert.True(registry.IsManaged(proj));
        Assert.True(registry.IsManaged(player));
        Assert.Equal(2, registry.ActiveCount);
        Assert.Equal((2, 0), registry.GetPoolStats(EntityAssetNames.EnemyMelee));

        var hiddenRest = registry.HideAll(onUnpooledDispose: item => disposed.Add(item));
        Assert.Equal(2, hiddenRest);
        Assert.Single(disposed);
        Assert.Same(player, disposed[0]);
        Assert.Equal(0, registry.ActiveCount);
        Assert.Equal((1, 0), registry.GetPoolStats(EntityAssetNames.BattleProjectile));
    }

    [Fact]
    public void EntityPoolRegistry_Preload_PrewarmsPoolWithoutMarkingActive()
    {
        var factoryCalls = 0;
        var created = new List<FakePoolableEntity>();
        var registry = new EntityPoolRegistry<FakePoolableEntity>(asset =>
        {
            var e = new FakePoolableEntity(asset, ++factoryCalls);
            created.Add(e);
            return e;
        });

        registry.Preload(EntityAssetNames.BattleProjectile, count: 4, maxCapacity: 16);

        Assert.Equal(4, factoryCalls);
        Assert.Equal(0, registry.ActiveCount);
        Assert.Equal((4, 0), registry.GetPoolStats(EntityAssetNames.BattleProjectile));
        Assert.All(created, e =>
        {
            Assert.Equal(0, e.SpawnCount);
            Assert.Equal(0, e.DespawnCount);
            Assert.False(registry.IsManaged(e));
        });

        var shown = registry.Show(EntityAssetNames.BattleProjectile);
        Assert.Equal(4, factoryCalls); // Reused preloaded item without new factory call
        Assert.Equal(1, shown.SpawnCount);
        Assert.Equal(1, registry.ActiveCount);
        Assert.Equal((3, 1), registry.GetPoolStats(EntityAssetNames.BattleProjectile));
    }

    [Fact]
    public void EntityPoolRegistry_Clear_ClearsIdleItemsAndKeepsActiveItemsManageable()
    {
        var nextId = 0;
        var registry = new EntityPoolRegistry<FakePoolableEntity>(
            asset => new FakePoolableEntity(asset, ++nextId));

        var idle1 = registry.Show(EntityAssetNames.BattlePickup);
        var active1 = registry.Show(EntityAssetNames.BattlePickup);
        Assert.True(registry.Hide(idle1));

        registry.Preload(EntityAssetNames.BattleField, count: 2, maxCapacity: 8);

        var cleared = new List<FakePoolableEntity>();
        registry.Clear(item => cleared.Add(item));

        Assert.Equal(3, cleared.Count);
        Assert.Contains(idle1, cleared);
        Assert.DoesNotContain(active1, cleared);
        Assert.Equal((0, 1), registry.GetPoolStats(EntityAssetNames.BattlePickup));
        Assert.Equal((0, 0), registry.GetPoolStats(EntityAssetNames.BattleField));
        Assert.True(registry.IsManaged(active1));

        // Still-active item can be hidden normally after Clear.
        Assert.True(registry.Hide(active1));
        Assert.Equal((1, 0), registry.GetPoolStats(EntityAssetNames.BattlePickup));
        Assert.Equal(0, registry.ActiveCount);
    }

    [Fact]
    public void ResolveScenePath_HandlesRelativeLeadingSlashAndResPrefix()
    {
        Assert.Equal(
            "res://Prefabs/Entity/Player.tscn",
            EntityComponent.ResolveScenePath("Player.tscn"));
        Assert.Equal(
            "res://Prefabs/Entity/BattleEnemy.tscn",
            EntityComponent.ResolveScenePath("/BattleEnemy.tscn"));
        Assert.Equal(
            "res://Custom/Entity/Custom.tscn",
            EntityComponent.ResolveScenePath("res://Custom/Entity/Custom.tscn"));
        Assert.Equal(string.Empty, EntityComponent.ResolveScenePath(""));
        Assert.Equal(string.Empty, EntityComponent.ResolveScenePath("   "));
        Assert.Equal(string.Empty, EntityComponent.ResolveScenePath(null));
    }

    [Fact]
    public void ExportedEntityConfigTable_ContainsAllThirtyAssetNamesAndPointsToExistingPrefabsOnDisk()
    {
        var tables = LubanTestBootstrap.LoadTablesFromExportedTres();

        var expectedNames = new[]
        {
            EntityAssetNames.Knight,
            EntityAssetNames.Ranger,
            EntityAssetNames.Mage,
            EntityAssetNames.Priest,
            EntityAssetNames.Paladin,
            EntityAssetNames.Assassin,
            EntityAssetNames.EnemyMelee,
            EntityAssetNames.EnemyRanged,
            EntityAssetNames.EnemyElite,
            EntityAssetNames.EnemySniper,
            EntityAssetNames.EnemyTurret,
            EntityAssetNames.EnemyKamikaze,
            EntityAssetNames.EnemyPriest,
            EntityAssetNames.EnemyShieldbearer,
            EntityAssetNames.EnemyLinkTotem,
            EntityAssetNames.EnemySplitter,
            EntityAssetNames.EnemyAreaDenial,
            EntityAssetNames.EnemyCharger,
            EntityAssetNames.BossLord,
            EntityAssetNames.BossVoidArchmage,
            EntityAssetNames.BossTwinFlame,
            EntityAssetNames.BossTwinFrost,
            EntityAssetNames.BossColossus,
            EntityAssetNames.BossVoidHive,
            EntityAssetNames.BattleProjectile,
            EntityAssetNames.BattlePickup,
            EntityAssetNames.BattleDestructible,
            EntityAssetNames.BattleField,
            EntityAssetNames.ItemSmallHealth,
            EntityAssetNames.ItemLargeHealth,
            EntityAssetNames.ItemSmallEnergy,
            EntityAssetNames.ItemLargeEnergy,
            EntityAssetNames.ItemRestorePotion,
            EntityAssetNames.ItemSmallGold,
            EntityAssetNames.ItemLargeGold,
            EntityAssetNames.ItemEnergyOrb,
            EntityAssetNames.ItemRewardChest,
            EntityAssetNames.ItemWeaponChest,
            EntityAssetNames.ItemWeaponDrop,
        };

        Assert.Equal(39, tables.TbEntityConfig.DataList.Count);

        foreach (var assetName in expectedNames)
        {
            var cfg = tables.TbEntityConfig.GetOrDefault(assetName);
            Assert.NotNull(cfg);
            Assert.Equal(assetName, cfg!.AssetName);
            Assert.False(string.IsNullOrWhiteSpace(cfg.TscnPath), $"EntityConfig '{assetName}' has empty TscnPath");
            Assert.EndsWith(".tscn", cfg.TscnPath, StringComparison.OrdinalIgnoreCase);

            var resPath = EntityComponent.ResolveScenePath(cfg.TscnPath);
            Assert.StartsWith(EntityComponent.EntityPrefabRoot, resPath, StringComparison.OrdinalIgnoreCase);

            var diskPath = ResolveDiskPathFromResPath(resPath);
            Assert.True(File.Exists(diskPath), $"Missing entity prefab for '{assetName}': {diskPath}");
        }
    }
}
