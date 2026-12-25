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
        buf.WriteInt(0);           // UnlockCost
        buf.WriteFloat(4.0f);      // ShieldRegenDelay
        buf.WriteFloat(1.0f);      // ShieldRegenInterval
        buf.WriteInt(10);          // ShieldRegenAmount
        buf.WriteBool(true);       // ShieldOverflowProtection
        buf.WriteFloat(0.05f);     // BaseCrit
        buf.WriteInt(1);           // PassiveId
        buf.WriteString("测试角色"); // Description
        buf.WriteString("60a5fa"); // AccentColorHex
        buf.WriteString("Knight"); // EntityName
        buf.WriteString("Char_Knight_Portrait"); // PortraitSpriteKey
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
        Assert.Equal("Knight", cfg.EntityName);
        Assert.Equal("Char_Knight_Portrait", cfg.PortraitSpriteKey);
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
            Assert.Equal(24, tables.TbProjectileConfig.DataList.Count);
            Assert.Equal(serverMap.Count, tables.TbProjectileConfig.DataList.Count);
            foreach (var c in tables.TbProjectileConfig.DataList)
            {
                var s = serverMap[c.Id];
                Assert.Equal(s.GetProperty("codeName").GetString(), c.CodeName);
                Assert.Equal((float)s.GetProperty("colliderRadius").GetDouble(), c.ColliderRadius, precision: 4);
                Assert.Equal((float)s.GetProperty("speed").GetDouble(), c.Speed, precision: 3);
                Assert.Equal((float)s.GetProperty("range").GetDouble(), c.Range, precision: 3);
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
        var expectedOldMaxHp = new Dictionary<int, int>
        {
            [1] = 60,
            [2] = 50,
            [3] = 110,
            [4] = 48,
            [5] = 85,
            [6] = 42,
            [7] = 70,
            [8] = 95,
            [9] = 75,
            [10] = 65,
            [11] = 62,
            [12] = 88,
            [101] = 1100,
            [102] = 1250,
            [103] = 780,
            [104] = 780,
            [105] = 1350,
            [106] = 1280,
        };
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
                Assert.Equal(expectedOldMaxHp[c.Id], c.MaxHp);
                Assert.Equal((float)s.GetProperty("speed").GetDouble(), c.Speed, precision: 3);
                Assert.Equal(s.GetProperty("damage").GetInt32(), c.Damage);
                Assert.Equal(s.GetProperty("projectileId").GetInt32(), c.ProjectileId);

                var sStats = ParseEnemyStats(s.GetProperty("specialStats"));
                Assert.Equal(sStats.Count, c.SpecialStats.Count);
                foreach (var (k, v) in sStats)
                {
                    Assert.True(c.SpecialStats.TryGetValue(k, out var cv), $"Enemy id={c.Id} missing stat {k}");
                    Assert.Equal(v, cv);
                }

                // 校验 TbEntityConfig 外键引用
                var entityCfg = tables.TbEntityConfig.GetOrDefault(c.EntityName);
                Assert.NotNull(entityCfg);
                Assert.False(string.IsNullOrWhiteSpace(entityCfg!.TscnPath));
            }
        }

        // 5b. TbSpriteConfig 贴图真实文件存在性（6 个角色 UI 头像）
        var texturesDir = Path.GetFullPath(Path.Combine(
            AppContext.BaseDirectory,
            "..", "..", "..", "..",
            "Knight-Client", "Textures"));
        Assert.Equal(6, tables.TbSpriteConfig.DataList.Count);
        foreach (var sp in tables.TbSpriteConfig.DataList)
        {
            Assert.False(string.IsNullOrWhiteSpace(sp.TexturePath));
            var fullPath = Path.Combine(texturesDir, sp.TexturePath.Replace('/', Path.DirectorySeparatorChar));
            Assert.True(File.Exists(fullPath), $"Missing sprite texture for {sp.Key}: {fullPath}");
        }

        // 5c. TbPassiveConfig 双端对齐
        using (var doc = JsonDocument.Parse(File.ReadAllText(Path.Combine(serverDir, "tbpassiveconfig.json"))))
        {
            var serverMap = IndexById(doc.RootElement);
            Assert.Equal(6, tables.TbPassiveConfig.DataList.Count);
            Assert.Equal(serverMap.Count, tables.TbPassiveConfig.DataList.Count);
            foreach (var c in tables.TbPassiveConfig.DataList)
            {
                var s = serverMap[c.Id];
                Assert.Equal(s.GetProperty("codeName").GetString(), c.CodeName);
                Assert.Equal(s.GetProperty("displayName").GetString(), c.DisplayName);
                Assert.Equal(s.GetProperty("description").GetString(), c.Description);
                var sStats = ParsePassiveStats(s.GetProperty("stats"));
                Assert.Equal(sStats.Count, c.Stats.Count);
                foreach (var (k, v) in sStats)
                {
                    Assert.True(c.Stats.TryGetValue(k, out var cv), $"Passive id={c.Id} missing stat {k}");
                    Assert.Equal(v, cv);
                }
            }
        }

        // 5d. TbCharacterStatsConfig 双端对齐及外键校验
        using (var doc = JsonDocument.Parse(File.ReadAllText(Path.Combine(serverDir, "tbcharacterstatsconfig.json"))))
        {
            var serverMap = IndexById(doc.RootElement);
            Assert.Equal(6, tables.TbCharacterStatsConfig.DataList.Count);
            Assert.Equal(serverMap.Count, tables.TbCharacterStatsConfig.DataList.Count);
            foreach (var c in tables.TbCharacterStatsConfig.DataList)
            {
                var s = serverMap[c.Id];
                Assert.Equal(s.GetProperty("codeName").GetString(), c.CodeName);
                Assert.Equal(s.GetProperty("skillId").GetInt32(), c.SkillId);
                Assert.Equal(s.GetProperty("passiveId").GetInt32(), c.PassiveId);
                Assert.NotNull(tables.TbSkillConfig.GetOrDefault(c.SkillId));
                Assert.NotNull(tables.TbPassiveConfig.GetOrDefault(c.PassiveId));
                Assert.NotNull(tables.TbEntityConfig.GetOrDefault(c.EntityName));
                Assert.NotNull(tables.TbSpriteConfig.GetOrDefault(c.PortraitSpriteKey));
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
                Assert.Equal(s.GetProperty("codeName").GetString(), c.CodeName);
                Assert.Equal(s.GetProperty("displayName").GetString(), c.DisplayName);
                Assert.Equal(s.GetProperty("autoMagnet").GetBoolean(), c.AutoMagnet);
                Assert.Equal(s.GetProperty("shopPrice").GetInt32(), c.ShopPrice);
                Assert.NotNull(tables.TbEntityConfig.GetOrDefault(c.EntityName));

                var sEffects = s.GetProperty("effects");
                Assert.Equal(JsonValueKind.Array, sEffects.ValueKind);
                Assert.Equal(sEffects.GetArrayLength(), c.Effects.Count);
                for (var i = 0; i < c.Effects.Count; i++)
                {
                    var se = sEffects[i];
                    Assert.Equal((ItemEffectType)se.GetProperty("type").GetInt32(), c.Effects[i].Type);
                    Assert.Equal(se.GetProperty("value").GetInt32(), c.Effects[i].Value);
                }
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

    [Fact]
    public void EnemySpecialStats_AndProjectileInitialSpeeds_MatchRefactoredTables()
    {
        var tables = LubanTestBootstrap.LoadTablesFromExportedTres();
        var bossLord = tables.TbEnemyConfig.Get(101);
        Assert.Equal(500, bossLord.SpecialStats[EnemyStatType.Phase2HpRatio]);
        Assert.Equal(2600, bossLord.SpecialStats[EnemyStatType.BossChargeSpeedMult]);
        Assert.Equal(650, bossLord.SpecialStats[EnemyStatType.BossChargeDurationMs]);
        Assert.Equal(8, bossLord.SpecialStats[EnemyStatType.BossRingShotCount]);

        var archmage = tables.TbEnemyConfig.Get(102);
        Assert.Equal(3000, archmage.SpecialStats[EnemyStatType.Phase2ShieldDurationMs]);
        Assert.Equal(22500, archmage.SpecialStats[EnemyStatType.BossSpiralStepDeg]);
        Assert.Equal(6, archmage.SpecialStats[EnemyStatType.BossSpiralP1Count]);
        Assert.Equal(10, archmage.SpecialStats[EnemyStatType.BossSpiralP2Count]);

        Assert.Equal((9.5f, false), ProjectileMotionTracker.ResolveInitialSpeed(11u));
        Assert.Equal((8.5f, false), ProjectileMotionTracker.ResolveInitialSpeed(12u));
        Assert.Equal((22.0f, false), ProjectileMotionTracker.ResolveInitialSpeed(13u));
        Assert.Equal((8.5f, false), ProjectileMotionTracker.ResolveInitialSpeed(14u));
        Assert.Equal((8.5f, false), ProjectileMotionTracker.ResolveInitialSpeed(15u));
        Assert.Equal((9.0f, false), ProjectileMotionTracker.ResolveInitialSpeed(16u));
    }

    private static Dictionary<EnemyStatType, int> ParseEnemyStats(JsonElement elem)
    {
        var map = new Dictionary<EnemyStatType, int>();
        if (elem.ValueKind == JsonValueKind.Array)
        {
            foreach (var pair in elem.EnumerateArray())
            {
                var key = (EnemyStatType)pair[0].GetInt32();
                var val = pair[1].GetInt32();
                map[key] = val;
            }
        }
        else if (elem.ValueKind == JsonValueKind.Object)
        {
            foreach (var prop in elem.EnumerateObject())
            {
                var key = (EnemyStatType)int.Parse(prop.Name);
                map[key] = prop.Value.GetInt32();
            }
        }
        return map;
    }

    private static Dictionary<PassiveStatType, int> ParsePassiveStats(JsonElement elem)
    {
        var map = new Dictionary<PassiveStatType, int>();
        if (elem.ValueKind == JsonValueKind.Array)
        {
            foreach (var pair in elem.EnumerateArray())
            {
                var key = (PassiveStatType)pair[0].GetInt32();
                var val = pair[1].GetInt32();
                map[key] = val;
            }
        }
        else if (elem.ValueKind == JsonValueKind.Object)
        {
            foreach (var prop in elem.EnumerateObject())
            {
                var key = (PassiveStatType)int.Parse(prop.Name);
                map[key] = prop.Value.GetInt32();
            }
        }
        return map;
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
