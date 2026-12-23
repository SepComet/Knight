#nullable enable
using System;
using System.Collections.Generic;
using System.IO;
using System.Text.Json;
using SepCore.Battle;
using SepCore.Definition;
using Xunit;

namespace SepCore.Tests;

// bin 载荷 → 生成代码 + 全量 P0+P1 双端表一致性验证。
public class LubanBinTests
{
    private static ByteBuf BuildCharacterStatsTableBin()
    {
        var buf = new ByteBuf();
        buf.WriteSize(1);          // 行数
        buf.WriteInt(1);           // Id
        buf.WriteString("Knight"); // CodeName
        buf.WriteString("骑士");    // DisplayName
        buf.WriteBool(true);       // InitiallyOwned
        buf.WriteInt(1);           // DefaultWeaponId
        buf.WriteInt(120);         // BaseHp
        buf.WriteInt(60);          // BaseShield
        buf.WriteInt(180);         // BaseEnergy
        buf.WriteFloat(5.0f);      // Speed
        buf.WriteFloat(0.15625f);  // ColliderRadius
        buf.WriteInt(1);           // SkillId
        buf.WriteString("冲刺闪避斩");
        buf.WriteInt(0);           // UnlockCost
        buf.WriteFloat(4.0f);      // ShieldRegenDelay
        buf.WriteFloat(1.0f);      // ShieldRegenInterval
        buf.WriteInt(10);          // ShieldRegenAmount
        buf.WriteBool(true);       // ShieldOverflowProtection
        buf.WriteString("60a5fa"); // AccentColorHex
        buf.WriteString("ffffff"); // SpriteTintHex
        buf.WriteString("测试角色");
        buf.WriteFloat(0.05f);     // BaseCrit
        buf.WriteInt(1);           // PassiveId
        buf.WriteString("破盾庇护"); // PassiveName
        buf.WriteString("护盾被击破时免疫溢出伤害并获得0.5秒无敌。"); // PassiveDescription
        return buf;
    }

    [Fact]
    public void TbCharacterStatsConfig_ReadsBin_InSchemaOrder()
    {
        var table = new TbCharacterStatsConfig(BuildCharacterStatsTableBin());

        Assert.Single(table.DataList);
        var cfg = table.Get(1);
        Assert.Equal("Knight", cfg.CodeName);
        Assert.Equal("骑士", cfg.DisplayName);
        Assert.True(cfg.InitiallyOwned);
        Assert.Equal(1, cfg.DefaultWeaponId);
        Assert.Equal(120, cfg.BaseHp);
        Assert.Equal(5.0f, cfg.Speed, precision: 3);
        Assert.Equal(0.15625f, cfg.ColliderRadius, precision: 5);
        Assert.Same(cfg, table.DataList[0]);
        Assert.Null(table.GetOrDefault(9999));
    }

    [Fact]
    public void TbCharacterStatsConfig_TruncatedBin_Throws()
    {
        var buf = new ByteBuf();
        buf.WriteSize(2); // 声称 2 行,实际 0 行数据

        Assert.ThrowsAny<Exception>(() => new TbCharacterStatsConfig(buf));
    }

    [Fact]
    public void ExportedP0P1Tables_ClientTresAndServerJson_Are100PercentAligned()
    {
        var tables = LubanTestBootstrap.LoadTablesFromExportedTres();
        var serverDir = Path.GetFullPath(Path.Combine(
            AppContext.BaseDirectory,
            "..", "..", "..", "..",
            "Knight-Server", "internal", "world", "data"));

        // 1. TbGlobalConfig
        using (var doc = JsonDocument.Parse(File.ReadAllText(Path.Combine(serverDir, "tbglobalconfig.json"))))
        {
            var s = doc.RootElement[0];
            var c = tables.TbGlobalConfig.Data;
            Assert.Equal(s.GetProperty("defaultCharacterId").GetInt32(), c.DefaultCharacterId);
            Assert.Equal(s.GetProperty("defaultWeaponId").GetInt32(), c.DefaultWeaponId);
            Assert.Equal(s.GetProperty("maxCharacterLevel").GetInt32(), c.MaxCharacterLevel);
            Assert.Equal(s.GetProperty("hpPerCharacterLevel").GetInt32(), c.HpPerCharacterLevel);
            Assert.Equal((float)s.GetProperty("damageBonusPerLevel").GetDouble(), c.DamageBonusPerLevel, precision: 4);
            Assert.Equal(s.GetProperty("upgradeCostPerLevel").GetInt32(), c.UpgradeCostPerLevel);
            Assert.Equal((float)s.GetProperty("pickupInteractRadius").GetDouble(), c.PickupInteractRadius, precision: 4);
            Assert.Equal((float)s.GetProperty("defaultPlayerColliderRadius").GetDouble(), c.DefaultPlayerColliderRadius, precision: 5);
            Assert.Equal(s.GetProperty("maxPlayerPartySize").GetInt32(), c.MaxPlayerPartySize);
            Assert.Equal(s.GetProperty("eliteEnemyEnergyOrbMin").GetInt32(), c.EliteEnemyEnergyOrbMin);
            Assert.Equal(s.GetProperty("eliteEnemyEnergyOrbMax").GetInt32(), c.EliteEnemyEnergyOrbMax);
            Assert.Equal((float)s.GetProperty("normalEnemyEnergyDropChance").GetDouble(), c.NormalEnemyEnergyDropChance, precision: 4);
            Assert.Equal((float)s.GetProperty("normalEnemyGoldDropChance").GetDouble(), c.NormalEnemyGoldDropChance, precision: 4);
            Assert.Equal((float)s.GetProperty("eliteEnemyEnergyDropChance").GetDouble(), c.EliteEnemyEnergyDropChance, precision: 4);
            Assert.Equal((float)s.GetProperty("eliteEnemyGoldDropChance").GetDouble(), c.EliteEnemyGoldDropChance, precision: 4);
            Assert.Equal(s.GetProperty("rewardChestWeightResource").GetInt32(), c.RewardChestWeightResource);
            Assert.Equal(s.GetProperty("rewardChestWeightPotion").GetInt32(), c.RewardChestWeightPotion);
            Assert.Equal(s.GetProperty("rewardChestWeightWeapon").GetInt32(), c.RewardChestWeightWeapon);
            Assert.Equal(s.GetProperty("rewardChestEnergyMin").GetInt32(), c.RewardChestEnergyMin);
            Assert.Equal(s.GetProperty("rewardChestEnergyMax").GetInt32(), c.RewardChestEnergyMax);
            Assert.Equal(s.GetProperty("rewardChestGoldMin").GetInt32(), c.RewardChestGoldMin);
            Assert.Equal(s.GetProperty("rewardChestGoldMax").GetInt32(), c.RewardChestGoldMax);
            Assert.Equal((float)s.GetProperty("chestLootScatterRadius").GetDouble(), c.ChestLootScatterRadius, precision: 4);
        }

        // 2. TbWeaponConfig
        using (var doc = JsonDocument.Parse(File.ReadAllText(Path.Combine(serverDir, "tbweaponconfig.json"))))
        {
            var serverMap = IndexById(doc.RootElement);
            Assert.Equal(serverMap.Count, tables.TbWeaponConfig.DataList.Count);
            foreach (var c in tables.TbWeaponConfig.DataList)
            {
                var s = serverMap[c.Id];
                Assert.Equal(s.GetProperty("codeName").GetString(), c.CodeName);
                Assert.Equal(s.GetProperty("damage").GetInt32(), c.Damage);
                Assert.Equal(s.GetProperty("energyCost").GetInt32(), c.EnergyCost);
                Assert.Equal((float)s.GetProperty("cooldownSec").GetDouble(), c.CooldownSec, precision: 4);
                Assert.Equal((float)s.GetProperty("projectileSpeed").GetDouble(), c.ProjectileSpeed, precision: 3);
                Assert.Equal((float)s.GetProperty("range").GetDouble(), c.Range, precision: 3);
                Assert.Equal(s.GetProperty("pelletCount").GetInt32(), c.PelletCount);
                Assert.Equal(s.GetProperty("pierceCount").GetInt32(), c.PierceCount);
                Assert.Equal((float)s.GetProperty("splashRadius").GetDouble(), c.SplashRadius, precision: 3);
                Assert.Equal(s.GetProperty("shopPrice").GetInt32(), c.ShopPrice);
            }
        }

        // 3. TbProjectileConfig
        using (var doc = JsonDocument.Parse(File.ReadAllText(Path.Combine(serverDir, "tbprojectileconfig.json"))))
        {
            var serverMap = IndexById(doc.RootElement);
            Assert.Equal(serverMap.Count, tables.TbProjectileConfig.DataList.Count);
            foreach (var c in tables.TbProjectileConfig.DataList)
            {
                var s = serverMap[c.Id];
                Assert.Equal(s.GetProperty("codeName").GetString(), c.CodeName);
                Assert.Equal((float)s.GetProperty("colliderRadius").GetDouble(), c.ColliderRadius, precision: 4);
            }
        }

        // 4. TbSkillConfig
        using (var doc = JsonDocument.Parse(File.ReadAllText(Path.Combine(serverDir, "tbskillconfig.json"))))
        {
            var serverMap = IndexById(doc.RootElement);
            Assert.Equal(serverMap.Count, tables.TbSkillConfig.DataList.Count);
            foreach (var c in tables.TbSkillConfig.DataList)
            {
                var s = serverMap[c.Id];
                Assert.Equal(s.GetProperty("codeName").GetString(), c.CodeName);
                Assert.Equal((float)s.GetProperty("cooldownSec").GetDouble(), c.CooldownSec, precision: 3);
                Assert.Equal(s.GetProperty("baseDamage").GetInt32(), c.BaseDamage);
                Assert.Equal(s.GetProperty("healHp").GetInt32(), c.HealHp);
                Assert.Equal(s.GetProperty("healShield").GetInt32(), c.HealShield);
                Assert.Equal((float)s.GetProperty("aoeRadius").GetDouble(), c.AoeRadius, precision: 3);
            }
        }

        // 5. TbEnemyConfig
        using (var doc = JsonDocument.Parse(File.ReadAllText(Path.Combine(serverDir, "tbenemyconfig.json"))))
        {
            var serverMap = IndexById(doc.RootElement);
            Assert.Equal(serverMap.Count, tables.TbEnemyConfig.DataList.Count);
            foreach (var c in tables.TbEnemyConfig.DataList)
            {
                var s = serverMap[c.Id];
                Assert.Equal(s.GetProperty("codeName").GetString(), c.CodeName);
                Assert.Equal(s.GetProperty("isBoss").GetBoolean(), c.IsBoss);
                Assert.Equal(s.GetProperty("maxHp").GetInt32(), c.MaxHp);
                Assert.Equal((float)s.GetProperty("speed").GetDouble(), c.Speed, precision: 3);
                Assert.Equal(s.GetProperty("damage").GetInt32(), c.Damage);
            }
        }

        // 6. TbItemConfig
        using (var doc = JsonDocument.Parse(File.ReadAllText(Path.Combine(serverDir, "tbitemconfig.json"))))
        {
            var serverMap = IndexById(doc.RootElement);
            Assert.Equal(10, tables.TbItemConfig.DataList.Count);
            Assert.Equal(serverMap.Count, tables.TbItemConfig.DataList.Count);
            foreach (var c in tables.TbItemConfig.DataList)
            {
                var s = serverMap[c.Id];
                Assert.Equal(s.GetProperty("effectType").GetInt32(), c.EffectType);
                Assert.Equal(s.GetProperty("effectValue").GetInt32(), c.EffectValue);
                Assert.Equal(s.GetProperty("secondaryEffectValue").GetInt32(), c.SecondaryEffectValue);
                Assert.Equal(s.GetProperty("autoMagnet").GetBoolean(), c.AutoMagnet);
                Assert.Equal(s.GetProperty("shopPrice").GetInt32(), c.ShopPrice);
            }
        }

        // 7. TbDestructibleConfig
        using (var doc = JsonDocument.Parse(File.ReadAllText(Path.Combine(serverDir, "tbdestructibleconfig.json"))))
        {
            var serverMap = IndexById(doc.RootElement);
            Assert.Equal(serverMap.Count, tables.TbDestructibleConfig.DataList.Count);
            foreach (var c in tables.TbDestructibleConfig.DataList)
            {
                var s = serverMap[c.Id];
                Assert.Equal(s.GetProperty("maxHp").GetInt32(), c.MaxHp);
                Assert.Equal((float)s.GetProperty("colliderRadius").GetDouble(), c.ColliderRadius, precision: 3);
                Assert.Equal(s.GetProperty("dropItemId").GetInt32(), c.DropItemId);
                Assert.Equal(s.GetProperty("shatterDropItemId").GetInt32(), c.ShatterDropItemId);
            }
        }
    }

    private static Dictionary<int, JsonElement> IndexById(JsonElement array)
    {
        var map = new Dictionary<int, JsonElement>();
        foreach (var item in array.EnumerateArray())
        {
            var id = item.GetProperty("id").GetInt32();
            Assert.True(map.TryAdd(id, item), $"Duplicate id={id}");
        }
        return map;
    }
}
