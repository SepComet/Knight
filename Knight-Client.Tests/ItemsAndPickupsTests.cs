#nullable enable
using System;
using System.Collections.Generic;
using Google.Protobuf;
using SepCore.Battle;
using SepCore.Definition;
using SepCore.Gameplay.Player;
using SepCore.Runtime.Network;
using SepCore.UI.Battle;
using Xunit;

namespace SepCore.Tests;

[Collection("GameCatalog")]
public sealed class ItemsAndPickupsTests
{
    [Theory]
    [InlineData(PickupRejectReason.PickupRejectHpFull, "生命值已满", "4ade80")]
    [InlineData(PickupRejectReason.PickupRejectEnergyFull, "能量已满", "38bdf8")]
    [InlineData(PickupRejectReason.PickupRejectBothFull, "生命与能量已满", "c084fc")]
    [InlineData(PickupRejectReason.PickupRejectInsufficientGold, "金币不足", "fbbf24")]
    [InlineData(PickupRejectReason.PickupRejectAlreadyOwnedWeapon, "已持有该武器", "cbd5e1")]
    public void PickupRejectFormatter_MapsAllRejectReasons(
        PickupRejectReason reason,
        string expectedMessage,
        string expectedColorHex)
    {
        Assert.True(PickupRejectFormatter.TryFormat(reason, out var hint));
        Assert.Equal(reason, hint.Reason);
        Assert.Equal(expectedMessage, hint.Message);
        Assert.Equal(expectedColorHex, hint.ColorHex);
        Assert.Equal(expectedMessage, PickupRejectFormatter.FormatMessage(reason));
    }

    [Fact]
    public void PickupRejectFormatter_ReturnsFalseForNoneAndUnknown()
    {
        Assert.False(PickupRejectFormatter.TryFormat(PickupRejectReason.PickupRejectNone, out _));
        Assert.Equal("", PickupRejectFormatter.FormatMessage(PickupRejectReason.PickupRejectNone));
        Assert.False(PickupRejectFormatter.TryFormat((PickupRejectReason)999, out _));
        Assert.Equal("", PickupRejectFormatter.FormatMessage((PickupRejectReason)999));
    }

    [Fact]
    public void PickupRejected_EnvelopeRoundTripAndSessionClientSubscription()
    {
        Assert.Equal(21u, NetworkClient.ProtoVersion);
        Assert.Equal(MsgId.MsgPickupRejected, EnvelopeCodec.MsgIdFor<PickupRejected>());
        Assert.Equal(76, (int)MsgId.MsgPickupRejected);

        var original = new PickupRejected
        {
            TargetEntityId = 42,
            ItemConfigId = GameCatalog.PickupConfigRestorePotion,
            Reason = PickupRejectReason.PickupRejectBothFull,
        };

        var bytes = EnvelopeCodec.Encode(MsgId.MsgPickupRejected, original);
        var env = EnvelopeCodec.Decode(bytes);
        Assert.Equal(MsgId.MsgPickupRejected, env.MsgId);
        var decoded = Assert.IsType<PickupRejected>(EnvelopeCodec.Extract(env));
        Assert.Equal(42u, decoded.TargetEntityId);
        Assert.Equal(GameCatalog.PickupConfigRestorePotion, decoded.ItemConfigId);
        Assert.Equal(PickupRejectReason.PickupRejectBothFull, decoded.Reason);

        var fakeNet = new FakeNetworkClient();
        using var session = new BattleSessionClient(fakeNet);
        PickupRejected? received = null;
        session.PickupRejectedReceived += r => received = r;

        fakeNet.Deliver(original);
        Assert.NotNull(received);
        Assert.NotSame(original, received);
        Assert.Equal(42u, received!.TargetEntityId);
        Assert.Equal(GameCatalog.PickupConfigRestorePotion, received.ItemConfigId);
        Assert.Equal(PickupRejectReason.PickupRejectBothFull, received.Reason);
    }

    [Fact]
    public void PickupPopupResolver_RestorePotionEmitsDualPopupsAndPartialRestoreWorks()
    {
        // Dual positive restore -> Heal (+40 HP) then Energy (+80 能量)
        var both = PickupPopupResolver.Resolve(
            healedHp: 40,
            itemConfigId: GameCatalog.PickupConfigRestorePotion,
            restoredEnergy: 80);
        Assert.Equal(2, both.Count);
        Assert.Equal(new PickupPopupEntry(PickupPopupKind.Heal, "+40 HP", "4ade80", 1.1f), both[0]);
        Assert.Equal(new PickupPopupEntry(PickupPopupKind.Energy, "+80 能量", "38bdf8", 1.1f), both[1]);

        // Only HP needed (energy already full) -> single Heal popup
        var hpOnly = PickupPopupResolver.Resolve(
            healedHp: 40,
            itemConfigId: GameCatalog.PickupConfigRestorePotion,
            restoredEnergy: 0);
        var hpEntry = Assert.Single(hpOnly);
        Assert.Equal(PickupPopupKind.Heal, hpEntry.Kind);
        Assert.Equal("+40 HP", hpEntry.Text);

        // Only energy needed (HP already full) -> single Energy popup
        var energyOnly = PickupPopupResolver.Resolve(
            healedHp: 0,
            itemConfigId: GameCatalog.PickupConfigRestorePotion,
            restoredEnergy: 80);
        var energyEntry = Assert.Single(energyOnly);
        Assert.Equal(PickupPopupKind.Energy, energyEntry.Kind);
        Assert.Equal("+80 能量", energyEntry.Text);

        // Both zero -> empty
        Assert.Empty(PickupPopupResolver.Resolve(0, GameCatalog.PickupConfigRestorePotion, restoredEnergy: 0));
    }

    [Fact]
    public void GroundPromptFormatter_CoversAllFivePotionsAndStrictlyExcludesAutoMagnet()
    {
        var expectedPotions = new (uint Id, string Title, string Detail, string ColorHex)[]
        {
            (GameCatalog.PickupConfigSmallHealth, "小生命药水", "恢复 +30 HP", "4ade80"),
            (GameCatalog.PickupConfigLargeHealth, "大生命药水", "恢复 +70 HP", "4ade80"),
            (GameCatalog.PickupConfigSmallEnergy, "小能量药水", "恢复 +60 能量", "38bdf8"),
            (GameCatalog.PickupConfigLargeEnergy, "大能量药水", "恢复 +150 能量", "38bdf8"),
            (GameCatalog.PickupConfigRestorePotion, "复原药水", "恢复 +40 HP · +80 能量", "c084fc"),
        };

        foreach (var (id, title, detail, colorHex) in expectedPotions)
        {
            var ground = new EntityState
            {
                EntityId = 500 + id,
                Type = EntityType.EntityPickup,
                ConfigId = id,
                State = EntityAnimState.AnimIdle,
            };
            Assert.True(GroundPromptFormatter.IsEligibleCandidate(ground));
            Assert.True(GroundPromptFormatter.TryFormat(ground, out var info));
            Assert.Equal(PrimaryInteractKind.Pickup, info.InteractKind);
            Assert.Equal(title, info.Title);
            Assert.Equal(detail, info.Detail);
            Assert.Equal(colorHex, info.AccentColorHex);
        }

        foreach (var autoId in new[]
        {
            GameCatalog.PickupConfigSmallGold,
            GameCatalog.PickupConfigLargeGold,
            GameCatalog.PickupConfigEnergyOrb,
        })
        {
            var autoIdle = new EntityState
            {
                EntityId = 600 + autoId,
                Type = EntityType.EntityPickup,
                ConfigId = autoId,
                State = EntityAnimState.AnimIdle,
            };
            var autoMoving = new EntityState
            {
                EntityId = 700 + autoId,
                Type = EntityType.EntityPickup,
                ConfigId = autoId,
                State = EntityAnimState.AnimMoving,
            };
            Assert.False(GroundPromptFormatter.IsEligibleCandidate(autoIdle));
            Assert.False(GroundPromptFormatter.IsEligibleCandidate(autoMoving));
            Assert.False(GroundPromptFormatter.TryFormat(autoIdle, out _));
            Assert.False(GroundPromptFormatter.TryFormat(autoMoving, out _));
        }
    }

    [Fact]
    public void GameCatalog_LubanItemTable_HasExactTenItemsWithAllFieldsAndNoCoreItems()
    {
        LubanTestBootstrap.ReloadFromExportedTres();

        Assert.Equal(10, GameCatalog.Items.Count);
        Assert.False(GameCatalog.TryGetItem(21u, out _));
        Assert.False(GameCatalog.TryGetItem(22u, out _));
        foreach (var item in GameCatalog.Items)
        {
            Assert.DoesNotContain("AtkBuff", item.CodeName, StringComparison.OrdinalIgnoreCase);
            Assert.DoesNotContain("Shield", item.CodeName, StringComparison.OrdinalIgnoreCase);
            Assert.DoesNotContain("核心", item.DisplayName, StringComparison.Ordinal);
        }

        // 1: SmallHealth
        var i1 = GameCatalog.GetItem(GameCatalog.PickupConfigSmallHealth);
        Assert.Equal(1u, i1.Id);
        Assert.Equal("SmallHealth", i1.CodeName);
        Assert.Equal("小生命药水", i1.DisplayName);
        Assert.Equal("恢复 +30 HP", i1.Description);
        Assert.Equal("ItemSmallHealth", i1.EntityName);
        Assert.Single(i1.Effects);
        Assert.True(i1.HasEffect(ItemEffectType.RestoreHealth));
        Assert.Equal(30, i1.GetEffectValue(ItemEffectType.RestoreHealth));
        Assert.Equal(0, i1.GetEffectValue(ItemEffectType.RestoreEnergy));
        Assert.False(i1.AutoMagnet);
        Assert.Equal(15, i1.ShopPrice);
        Assert.Equal("4ade80", GameCatalog.ResolveItemAccentColorHex(i1));

        // 2: LargeHealth
        var i2 = GameCatalog.GetItem(GameCatalog.PickupConfigLargeHealth);
        Assert.Equal(2u, i2.Id);
        Assert.Equal("LargeHealth", i2.CodeName);
        Assert.Equal("大生命药水", i2.DisplayName);
        Assert.Equal("恢复 +70 HP", i2.Description);
        Assert.Equal("ItemLargeHealth", i2.EntityName);
        Assert.Single(i2.Effects);
        Assert.True(i2.HasEffect(ItemEffectType.RestoreHealth));
        Assert.Equal(70, i2.GetEffectValue(ItemEffectType.RestoreHealth));
        Assert.False(i2.AutoMagnet);
        Assert.Equal(35, i2.ShopPrice);
        Assert.Equal("4ade80", GameCatalog.ResolveItemAccentColorHex(i2));

        // 3: SmallEnergy
        var i3 = GameCatalog.GetItem(GameCatalog.PickupConfigSmallEnergy);
        Assert.Equal(3u, i3.Id);
        Assert.Equal("SmallEnergy", i3.CodeName);
        Assert.Equal("小能量药水", i3.DisplayName);
        Assert.Equal("恢复 +60 能量", i3.Description);
        Assert.Equal("ItemSmallEnergy", i3.EntityName);
        Assert.Single(i3.Effects);
        Assert.True(i3.HasEffect(ItemEffectType.RestoreEnergy));
        Assert.Equal(60, i3.GetEffectValue(ItemEffectType.RestoreEnergy));
        Assert.False(i3.AutoMagnet);
        Assert.Equal(15, i3.ShopPrice);
        Assert.Equal("38bdf8", GameCatalog.ResolveItemAccentColorHex(i3));

        // 4: LargeEnergy
        var i4 = GameCatalog.GetItem(GameCatalog.PickupConfigLargeEnergy);
        Assert.Equal(4u, i4.Id);
        Assert.Equal("LargeEnergy", i4.CodeName);
        Assert.Equal("大能量药水", i4.DisplayName);
        Assert.Equal("恢复 +150 能量", i4.Description);
        Assert.Equal("ItemLargeEnergy", i4.EntityName);
        Assert.Single(i4.Effects);
        Assert.True(i4.HasEffect(ItemEffectType.RestoreEnergy));
        Assert.Equal(150, i4.GetEffectValue(ItemEffectType.RestoreEnergy));
        Assert.False(i4.AutoMagnet);
        Assert.Equal(35, i4.ShopPrice);
        Assert.Equal("38bdf8", GameCatalog.ResolveItemAccentColorHex(i4));

        // 5: RestorePotion (multi-effect)
        var i5 = GameCatalog.GetItem(GameCatalog.PickupConfigRestorePotion);
        Assert.Equal(5u, i5.Id);
        Assert.Equal("RestorePotion", i5.CodeName);
        Assert.Equal("复原药水", i5.DisplayName);
        Assert.Equal("恢复 +40 HP · +80 能量", i5.Description);
        Assert.Equal("ItemRestorePotion", i5.EntityName);
        Assert.Equal(2, i5.Effects.Count);
        Assert.True(i5.HasEffect(ItemEffectType.RestoreHealth));
        Assert.True(i5.HasEffect(ItemEffectType.RestoreEnergy));
        Assert.Equal(40, i5.GetEffectValue(ItemEffectType.RestoreHealth));
        Assert.Equal(80, i5.GetEffectValue(ItemEffectType.RestoreEnergy));
        Assert.False(i5.AutoMagnet);
        Assert.Equal(45, i5.ShopPrice);
        Assert.Equal("c084fc", GameCatalog.ResolveItemAccentColorHex(i5));

        // 11: SmallGold
        var i11 = GameCatalog.GetItem(GameCatalog.PickupConfigSmallGold);
        Assert.Equal(11u, i11.Id);
        Assert.Equal("SmallGold", i11.CodeName);
        Assert.Equal("ItemSmallGold", i11.EntityName);
        Assert.Single(i11.Effects);
        Assert.True(i11.HasEffect(ItemEffectType.AddGold));
        Assert.Equal(5, i11.GetEffectValue(ItemEffectType.AddGold));
        Assert.True(i11.AutoMagnet);
        Assert.Equal(0, i11.ShopPrice);
        Assert.Equal("fbbf24", GameCatalog.ResolveItemAccentColorHex(i11));

        // 12: LargeGold
        var i12 = GameCatalog.GetItem(GameCatalog.PickupConfigLargeGold);
        Assert.Equal(12u, i12.Id);
        Assert.Equal("LargeGold", i12.CodeName);
        Assert.Equal("ItemLargeGold", i12.EntityName);
        Assert.Single(i12.Effects);
        Assert.True(i12.HasEffect(ItemEffectType.AddGold));
        Assert.Equal(15, i12.GetEffectValue(ItemEffectType.AddGold));
        Assert.True(i12.AutoMagnet);
        Assert.Equal(0, i12.ShopPrice);

        // 13: EnergyOrb
        var i13 = GameCatalog.GetItem(GameCatalog.PickupConfigEnergyOrb);
        Assert.Equal(13u, i13.Id);
        Assert.Equal("EnergyOrb", i13.CodeName);
        Assert.Equal("ItemEnergyOrb", i13.EntityName);
        Assert.Single(i13.Effects);
        Assert.True(i13.HasEffect(ItemEffectType.RestoreEnergy));
        Assert.Equal(12, i13.GetEffectValue(ItemEffectType.RestoreEnergy));
        Assert.True(i13.AutoMagnet);
        Assert.Equal(0, i13.ShopPrice);

        // 31: RewardChest
        var i31 = GameCatalog.GetItem(GameCatalog.PickupConfigRewardChest);
        Assert.Equal(31u, i31.Id);
        Assert.Equal("RewardChest", i31.CodeName);
        Assert.Equal("奖励宝箱", i31.DisplayName);
        Assert.Equal("开启获取能量球、金币或补给", i31.Description);
        Assert.Equal("ItemRewardChest", i31.EntityName);
        Assert.Single(i31.Effects);
        Assert.True(i31.HasEffect(ItemEffectType.OpenRewardChest));
        Assert.False(i31.AutoMagnet);
        Assert.Equal(0, i31.ShopPrice);
        Assert.Equal("fbbf24", GameCatalog.ResolveItemAccentColorHex(i31));

        // 32: WeaponChest
        var i32 = GameCatalog.GetItem(GameCatalog.PickupConfigWeaponChest);
        Assert.Equal(32u, i32.Id);
        Assert.Equal("WeaponChest", i32.CodeName);
        Assert.Equal("武器宝箱", i32.DisplayName);
        Assert.Equal("开启必得一把随机武器", i32.Description);
        Assert.Equal("ItemWeaponChest", i32.EntityName);
        Assert.Single(i32.Effects);
        Assert.True(i32.HasEffect(ItemEffectType.OpenWeaponChest));
        Assert.False(i32.AutoMagnet);
        Assert.Equal(0, i32.ShopPrice);
        Assert.Equal("f59e0b", GameCatalog.ResolveItemAccentColorHex(i32));

        // ResolvePickupEntityName
        Assert.Equal("ItemSmallHealth", GameCatalog.ResolvePickupEntityName(GameCatalog.PickupConfigSmallHealth));
        Assert.Equal("ItemRewardChest", GameCatalog.ResolvePickupEntityName(GameCatalog.PickupConfigRewardChest));
        Assert.Equal("ItemWeaponDrop", GameCatalog.ResolvePickupEntityName(GameCatalog.PickupConfigWeaponBase + 1u));
        Assert.Equal("BattlePickup", GameCatalog.ResolvePickupEntityName(0u));

        // Destructibles: GoldOre shatters to LargeGold (12), EnergyOre shatters to EnergyOrb (13)
        var goldOre = GameCatalog.GetDestructible(GameCatalog.DestructibleConfigGoldOre);
        Assert.Equal(GameCatalog.PickupConfigSmallGold, goldOre.DropItemId);
        Assert.Equal(GameCatalog.PickupConfigLargeGold, goldOre.ShatterDropItemId);

        var energyOre = GameCatalog.GetDestructible(GameCatalog.DestructibleConfigEnergyOre);
        Assert.Equal(GameCatalog.PickupConfigEnergyOrb, energyOre.DropItemId);
        Assert.Equal(GameCatalog.PickupConfigEnergyOrb, energyOre.ShatterDropItemId);

        // GlobalConfig updated drop, chest & magnet acceleration fields
        Assert.Equal(50, GameCatalog.Global.PickupWeightHealth);
        Assert.Equal(50, GameCatalog.Global.PickupWeightEnergy);
        Assert.Equal(4.0f, GameCatalog.Global.ResourceMagnetStartSpeed, precision: 3);
        Assert.Equal(32.0f, GameCatalog.Global.ResourceMagnetAccel, precision: 3);
        Assert.Equal(0.2f, GameCatalog.Global.ShopRestorePotionChance, precision: 3);
        Assert.Equal(0.5f, GameCatalog.Global.BossRestorePotionChance, precision: 3);
        Assert.Equal(1, GameCatalog.Global.EliteEnemyEnergyOrbMin);
        Assert.Equal(2, GameCatalog.Global.EliteEnemyEnergyOrbMax);
        Assert.Equal(0.3f, GameCatalog.Global.NormalEnemyEnergyDropChance, precision: 3);
        Assert.Equal(0.2f, GameCatalog.Global.NormalEnemyGoldDropChance, precision: 3);
        Assert.Equal(0.6f, GameCatalog.Global.EliteEnemyEnergyDropChance, precision: 3);
        Assert.Equal(0.5f, GameCatalog.Global.EliteEnemyGoldDropChance, precision: 3);
        Assert.Equal(70, GameCatalog.Global.RewardChestWeightResource);
        Assert.Equal(20, GameCatalog.Global.RewardChestWeightPotion);
        Assert.Equal(10, GameCatalog.Global.RewardChestWeightWeapon);
        Assert.Equal(3, GameCatalog.Global.RewardChestEnergyMin);
        Assert.Equal(5, GameCatalog.Global.RewardChestEnergyMax);
        Assert.Equal(2, GameCatalog.Global.RewardChestGoldMin);
        Assert.Equal(4, GameCatalog.Global.RewardChestGoldMax);
        Assert.Equal(0.95f, GameCatalog.Global.ChestLootScatterRadius, precision: 3);
    }

    [Fact]
    public void GameCatalog_IsChestPickup_IdentifiesOnlyRewardAndWeaponChests()
    {
        Assert.True(GameCatalog.IsChestPickup(GameCatalog.PickupConfigRewardChest));
        Assert.True(GameCatalog.IsChestPickup(GameCatalog.PickupConfigWeaponChest));

        Assert.False(GameCatalog.IsChestPickup(GameCatalog.PickupConfigSmallHealth));
        Assert.False(GameCatalog.IsChestPickup(GameCatalog.PickupConfigLargeHealth));
        Assert.False(GameCatalog.IsChestPickup(GameCatalog.PickupConfigSmallEnergy));
        Assert.False(GameCatalog.IsChestPickup(GameCatalog.PickupConfigLargeEnergy));
        Assert.False(GameCatalog.IsChestPickup(GameCatalog.PickupConfigRestorePotion));
        Assert.False(GameCatalog.IsChestPickup(GameCatalog.PickupConfigSmallGold));
        Assert.False(GameCatalog.IsChestPickup(GameCatalog.PickupConfigLargeGold));
        Assert.False(GameCatalog.IsChestPickup(GameCatalog.PickupConfigEnergyOrb));
        Assert.False(GameCatalog.IsChestPickup(GameCatalog.PickupConfigWeaponBase + 1u));
        Assert.False(GameCatalog.IsChestPickup(0u));
        Assert.False(GameCatalog.IsChestPickup(999u));
    }

    [Fact]
    public void GroundPromptFormatter_FormatsRewardAndWeaponChestsWithPickupInteractKind()
    {
        var rewardChest = new EntityState
        {
            EntityId = 801,
            Type = EntityType.EntityPickup,
            ConfigId = GameCatalog.PickupConfigRewardChest,
            PosX = 15f,
            PosY = 10f,
            State = EntityAnimState.AnimIdle,
        };
        Assert.True(GroundPromptFormatter.IsEligibleCandidate(rewardChest));
        Assert.True(GroundPromptFormatter.TryFormat(rewardChest, out var rewardInfo));
        Assert.Equal(PrimaryInteractKind.Pickup, rewardInfo.InteractKind);
        Assert.Equal("奖励宝箱", rewardInfo.Title);
        Assert.Equal("开启获取能量球、金币或补给", rewardInfo.Detail);
        Assert.Equal("fbbf24", rewardInfo.AccentColorHex);

        var weaponChest = new EntityState
        {
            EntityId = 802,
            Type = EntityType.EntityPickup,
            ConfigId = GameCatalog.PickupConfigWeaponChest,
            PosX = 15f,
            PosY = 10f,
            State = EntityAnimState.AnimIdle,
        };
        Assert.True(GroundPromptFormatter.IsEligibleCandidate(weaponChest));
        Assert.True(GroundPromptFormatter.TryFormat(weaponChest, out var weaponInfo));
        Assert.Equal(PrimaryInteractKind.Pickup, weaponInfo.InteractKind);
        Assert.Equal("武器宝箱", weaponInfo.Title);
        Assert.Equal("开启必得一把随机武器", weaponInfo.Detail);
        Assert.Equal("f59e0b", weaponInfo.AccentColorHex);

        // Tracker switches mobile primary button to PrimaryInteractKind.Pickup when player approaches chest
        var tracker = new GroundPromptTracker();
        var update = tracker.Update(
            new[] { weaponChest },
            new BattleVec2(14.5f, 10f),
            GameCatalog.Global.PickupInteractRadius,
            localAlive: true);
        Assert.True(update.Changed);
        Assert.Equal(PrimaryInteractKind.Pickup, update.InteractKind);
        Assert.True(update.ShowPrompt.HasValue);
        Assert.Equal("武器宝箱", update.ShowPrompt!.Value.Title);
    }

    [Fact]
    public void PickupPopupResolver_ResolvesRewardAndWeaponChestPopups()
    {
        var rewardEntries = PickupPopupResolver.Resolve(0, GameCatalog.PickupConfigRewardChest);
        var reward = Assert.Single(rewardEntries);
        Assert.Equal(PickupPopupKind.Chest, reward.Kind);
        Assert.Equal("开启奖励宝箱!", reward.Text);
        Assert.Equal("fbbf24", reward.ColorHex);
        Assert.True(reward.Scale >= 1.1f);

        var weaponEntries = PickupPopupResolver.Resolve(0, GameCatalog.PickupConfigWeaponChest);
        var weapon = Assert.Single(weaponEntries);
        Assert.Equal(PickupPopupKind.Chest, weapon.Kind);
        Assert.Equal("开启武器宝箱!", weapon.Text);
        Assert.Equal("f59e0b", weapon.ColorHex);
        Assert.True(weapon.Scale > reward.Scale);

        Assert.False(PickupPopupResolver.TryResolveChestPopup(GameCatalog.PickupConfigSmallHealth, out _));
        Assert.False(PickupPopupResolver.TryResolveChestPopup(GameCatalog.PickupConfigRestorePotion, out _));
        Assert.False(PickupPopupResolver.TryResolveChestPopup(GameCatalog.PickupConfigSmallGold, out _));
        Assert.False(PickupPopupResolver.TryResolveChestPopup(GameCatalog.PickupConfigWeaponBase + 1u, out _));
    }

    [Fact]
    public void BattlePickupView_ResolveSpriteFrame_SlicesChestsAndWeaponBoxesAndResetsSingleFrameItems()
    {
        // Closed chests (31 / 32) -> 2 horizontal frames, Frame 0 (closed)
        Assert.Equal(
            new PickupSpriteFrameSpec(Hframes: 2, Vframes: 1, Frame: 0),
            BattlePickupView.ResolveSpriteFrame(GameCatalog.PickupConfigRewardChest, isShopStand: false));
        Assert.Equal(
            new PickupSpriteFrameSpec(Hframes: 2, Vframes: 1, Frame: 0),
            BattlePickupView.ResolveSpriteFrame(GameCatalog.PickupConfigWeaponChest, isShopStand: false));

        // Ground weapon drops & shop weapon stands (100 + weaponId) -> 2 horizontal frames, Frame 1 (open)
        foreach (var wp in GameCatalog.Weapons)
        {
            var pickupId = GameCatalog.PickupConfigWeaponBase + wp.Id;
            Assert.Equal(
                new PickupSpriteFrameSpec(Hframes: 2, Vframes: 1, Frame: 1),
                BattlePickupView.ResolveSpriteFrame(pickupId, isShopStand: false));
            Assert.Equal(
                new PickupSpriteFrameSpec(Hframes: 2, Vframes: 1, Frame: 1),
                BattlePickupView.ResolveSpriteFrame(pickupId, isShopStand: true));
        }

        // Single-frame potions, resources, shop potions, and sold-out stand -> reset to Hframes=1, Frame=0
        foreach (var singleFrameId in new[]
        {
            GameCatalog.PickupConfigSmallHealth,
            GameCatalog.PickupConfigLargeHealth,
            GameCatalog.PickupConfigSmallEnergy,
            GameCatalog.PickupConfigLargeEnergy,
            GameCatalog.PickupConfigRestorePotion,
            GameCatalog.PickupConfigSmallGold,
            GameCatalog.PickupConfigLargeGold,
            GameCatalog.PickupConfigEnergyOrb,
        })
        {
            Assert.Equal(
                new PickupSpriteFrameSpec(Hframes: 1, Vframes: 1, Frame: 0),
                BattlePickupView.ResolveSpriteFrame(singleFrameId, isShopStand: false));
            Assert.Equal(
                new PickupSpriteFrameSpec(Hframes: 1, Vframes: 1, Frame: 0),
                BattlePickupView.ResolveSpriteFrame(singleFrameId, isShopStand: true));
        }

        Assert.Equal(
            new PickupSpriteFrameSpec(Hframes: 1, Vframes: 1, Frame: 0),
            BattlePickupView.ResolveSpriteFrame(0u, isShopStand: true));
    }

    [Fact]
    public void BattlePickupView_IsOutlineOnlyInteractable_AppliesOnlyToGroundChests()
    {
        Assert.True(BattlePickupView.IsOutlineOnlyInteractable(GameCatalog.PickupConfigRewardChest, isShopStand: false));
        Assert.True(BattlePickupView.IsOutlineOnlyInteractable(GameCatalog.PickupConfigWeaponChest, isShopStand: false));

        Assert.False(BattlePickupView.IsOutlineOnlyInteractable(GameCatalog.PickupConfigRewardChest, isShopStand: true));
        Assert.False(BattlePickupView.IsOutlineOnlyInteractable(GameCatalog.PickupConfigWeaponChest, isShopStand: true));

        foreach (var nonChestId in new[]
        {
            GameCatalog.PickupConfigSmallHealth,
            GameCatalog.PickupConfigLargeHealth,
            GameCatalog.PickupConfigSmallEnergy,
            GameCatalog.PickupConfigLargeEnergy,
            GameCatalog.PickupConfigRestorePotion,
            GameCatalog.PickupConfigSmallGold,
            GameCatalog.PickupConfigLargeGold,
            GameCatalog.PickupConfigEnergyOrb,
        })
        {
            Assert.False(BattlePickupView.IsOutlineOnlyInteractable(nonChestId, isShopStand: false));
            Assert.False(BattlePickupView.IsOutlineOnlyInteractable(nonChestId, isShopStand: true));
        }

        foreach (var wp in GameCatalog.Weapons)
        {
            var pickupId = GameCatalog.PickupConfigWeaponBase + wp.Id;
            Assert.False(BattlePickupView.IsOutlineOnlyInteractable(pickupId, isShopStand: false));
            Assert.False(BattlePickupView.IsOutlineOnlyInteractable(pickupId, isShopStand: true));
        }
    }

    [Fact]
    public void BattleVfxAndAudio_ImpactSmokeScales_AreSmallerThanDefaultSpriteScale()
    {
        Assert.True(BattleVfxAndAudio.BulletImpactSmokeScale > 0f);
        Assert.True(BattleVfxAndAudio.BulletImpactSmokeScale < BattleVfxAndAudio.ExplosiveImpactSmokeScale);
        Assert.True(BattleVfxAndAudio.ExplosiveImpactSmokeScale < BattlePixelScale.Sprite);
    }

    [Fact]
    public void SoftHintHudModel_HiddenDefaultIsClean()
    {
        Assert.False(SoftHintHudModel.Hidden.Visible);
        Assert.Equal("", SoftHintHudModel.Hidden.Message);
    }

    [Fact]
    public void GameHudController_SoftHintLifecycle_SetClearAndCloseReset()
    {
        var controller = new GameHudController();
        Assert.Equal(SoftHintHudModel.Hidden, controller.SoftHintModel);
        Assert.False(controller.SoftHintModel.Visible);

        var hpFullHint = new SoftHintHudModel(true, "生命值已满", "4ade80");
        controller.SetSoftHint(hpFullHint);
        Assert.True(controller.SoftHintModel.Visible);
        Assert.Equal("生命值已满", controller.SoftHintModel.Message);
        Assert.Equal("4ade80", controller.SoftHintModel.ColorHex);

        controller.ClearSoftHint();
        Assert.Equal(SoftHintHudModel.Hidden, controller.SoftHintModel);
        Assert.False(controller.SoftHintModel.Visible);
        Assert.Equal("", controller.SoftHintModel.Message);

        var goldShortHint = new SoftHintHudModel(true, "金币不足", "fbbf24");
        controller.SetSoftHint(goldShortHint);
        Assert.True(controller.SoftHintModel.Visible);
        Assert.Equal("金币不足", controller.SoftHintModel.Message);
        Assert.Equal("fbbf24", controller.SoftHintModel.ColorHex);

        controller.OnCloseRequest();
        Assert.Equal(SoftHintHudModel.Hidden, controller.SoftHintModel);
        Assert.False(controller.SoftHintModel.Visible);
        Assert.Equal("", controller.SoftHintModel.Message);
    }

    [Fact]
    public void BattleSessionClient_Dispose_StopsDeliveringPickupRejected()
    {
        var fakeNet = new FakeNetworkClient();
        var session = new BattleSessionClient(fakeNet);
        var receivedCount = 0;
        PickupRejected? lastReceived = null;
        session.PickupRejectedReceived += r =>
        {
            receivedCount++;
            lastReceived = r;
        };

        var beforeDispose = new PickupRejected
        {
            TargetEntityId = 101,
            ItemConfigId = GameCatalog.PickupConfigSmallHealth,
            Reason = PickupRejectReason.PickupRejectHpFull,
        };
        fakeNet.Deliver(beforeDispose);
        Assert.Equal(1, receivedCount);
        Assert.NotNull(lastReceived);
        Assert.Equal(101u, lastReceived!.TargetEntityId);

        session.Dispose();

        var afterDispose = new PickupRejected
        {
            TargetEntityId = 202,
            ItemConfigId = GameCatalog.PickupConfigLargeEnergy,
            Reason = PickupRejectReason.PickupRejectEnergyFull,
        };
        fakeNet.Deliver(afterDispose);
        Assert.Equal(1, receivedCount);
        Assert.Equal(101u, lastReceived.TargetEntityId);
    }

    private sealed class FakeNetworkClient : INetworkMessageClient
    {
        private readonly Dictionary<Type, List<Action<IMessage>>> _handlers = new();
        public NetworkState State => NetworkState.Connected;
        public ulong Uid => 1001;
        public string Name => "Tester";
        public event Action? Connected { add { } remove { } }
        public event Action<string>? Disconnected;

        public void Send<T>(T message) where T : IMessage { }
        public void Disconnect(string reason = "") => Disconnected?.Invoke(reason);

        public IDisposable Subscribe<T>(Action<T> handler) where T : IMessage
        {
            if (!_handlers.TryGetValue(typeof(T), out var list))
                _handlers[typeof(T)] = list = new List<Action<IMessage>>();
            Action<IMessage> wrapped = msg => handler((T)msg);
            list.Add(wrapped);
            return new ActionDisposable(() => list.Remove(wrapped));
        }

        public NetworkTransportStats GetTransportStats() => default;

        public void Deliver<T>(T message) where T : IMessage
        {
            if (!_handlers.TryGetValue(typeof(T), out var list))
                return;
            foreach (var h in list.ToArray())
                h(message);
        }

        private sealed class ActionDisposable(Action onDispose) : IDisposable
        {
            private Action? _onDispose = onDispose;
            public void Dispose() { _onDispose?.Invoke(); _onDispose = null; }
        }
    }
}
