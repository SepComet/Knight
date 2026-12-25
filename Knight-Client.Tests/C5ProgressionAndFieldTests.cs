#nullable enable
using System;
using System.Text.Json;
using SepCore.Battle;
using SepCore.Definition;
using SepCore.Gameplay.Player;
using SepCore.Runtime.Network;
using SepCore.UI.Auth.Services;
using SepCore.UI.Common;
using Xunit;

namespace SepCore.Tests;

[Collection("GameCatalog")]
public sealed class C5ProgressionAndFieldTests
{
    [Fact]
    public void Catalog_LoadsAllSixCharactersWithPlanASkillsAndPassives()
    {
        LubanTestBootstrap.ReloadFromExportedTres();

        Assert.Equal(6, GameCatalog.Characters.Count);
        Assert.Equal(7, GameCatalog.MaxCharacterLevel);
        Assert.Equal(6, GameCatalog.Skills.Count);

        var expected = new (uint Id, string Code, string Skill, string Passive)[]
        {
            (1u, "Knight", "烈焰战旗", "破盾庇护"),
            (2u, "Ranger", "弱点信标", "致命穿透"),
            (3u, "Mage", "奥术棱镜", "奥术虹吸"),
            (4u, "Priest", "共鸣圣光阵", "药水精通"),
            (5u, "Paladin", "单向转换光盾", "坚壁再生"),
            (6u, "Assassin", "暗影裂隙", "弹反大师"),
        };

        foreach (var (id, code, skill, passive) in expected)
        {
            var entry = GameCatalog.GetCharacter(id);
            Assert.Equal(code, entry.CodeName);
            Assert.Equal(skill, entry.SkillName);
            Assert.Equal((int)id, entry.PassiveId);
            Assert.Equal(passive, entry.PassiveName);
            Assert.False(string.IsNullOrWhiteSpace(entry.PassiveDescription));
        }

        Assert.Contains("KnightGold", UiActorArt.GetCharacterIdleSheetPath(5u));
        Assert.Contains("NinjaDark", UiActorArt.GetCharacterIdleSheetPath(6u));
        Assert.Equal("KnightGold", PlayerPresentation.GetCharacterFolderName(5u));
        Assert.Equal("NinjaDark", PlayerPresentation.GetCharacterFolderName(6u));
    }

    [Fact]
    public void MilestoneProgression_Lv1ToLv7StatsCostsAndDescriptions_MatchContract()
    {
        LubanTestBootstrap.ReloadFromExportedTres();
        var knight = GameCatalog.GetCharacter(1u);

        // Lv1 baseline
        Assert.Equal(120, knight.MaxHpAtLevel(1));
        Assert.Equal(60, knight.MaxShieldAtLevel(1));
        Assert.Equal(180, knight.MaxEnergyAtLevel(1));
        Assert.Equal(1.0f, knight.SkillCooldownScaleAtLevel(1), 4);
        Assert.False(knight.IsPassiveUnlockedAtLevel(1));
        Assert.Equal(1.0f, knight.DamageMultiplierAtLevel(1), 4);
        Assert.Equal(0.05f, knight.CritRateAtLevel(1), 4);

        // Lv2: HP +15
        Assert.Equal(135, knight.MaxHpAtLevel(2));
        Assert.Equal(60, knight.MaxShieldAtLevel(2));

        // Lv3: Shield +15
        Assert.Equal(75, knight.MaxShieldAtLevel(3));
        Assert.Equal(180, knight.MaxEnergyAtLevel(3));

        // Lv4: Energy +40
        Assert.Equal(220, knight.MaxEnergyAtLevel(4));
        Assert.Equal(1.0f, knight.SkillCooldownScaleAtLevel(4), 4);

        // Lv5: Skill CD * 0.8
        Assert.Equal(0.8f, knight.SkillCooldownScaleAtLevel(5), 4);
        Assert.False(knight.IsPassiveUnlockedAtLevel(5));

        // Lv6: Passive unlocked
        Assert.True(knight.IsPassiveUnlockedAtLevel(6));
        Assert.Equal(1.0f, knight.DamageMultiplierAtLevel(6), 4);

        // Lv7: Damage +10%, Crit +5%
        Assert.True(knight.IsPassiveUnlockedAtLevel(7));
        Assert.Equal(1.1f, knight.DamageMultiplierAtLevel(7), 4);
        Assert.Equal(0.10f, knight.CritRateAtLevel(7), 4);

        // Upgrade costs 1->6
        Assert.Equal(50, GameCatalog.GetUpgradeCost(1));
        Assert.Equal(100, GameCatalog.GetUpgradeCost(2));
        Assert.Equal(150, GameCatalog.GetUpgradeCost(3));
        Assert.Equal(250, GameCatalog.GetUpgradeCost(4));
        Assert.Equal(400, GameCatalog.GetUpgradeCost(5));
        Assert.Equal(600, GameCatalog.GetUpgradeCost(6));
        Assert.Equal(0, GameCatalog.GetUpgradeCost(7));

        // Milestone descriptions
        Assert.Equal("生命 +15", GameCatalog.GetMilestoneDescription(knight, 2));
        Assert.Equal("护盾 +15", GameCatalog.GetMilestoneDescription(knight, 3));
        Assert.Equal("能量 +40", GameCatalog.GetMilestoneDescription(knight, 4));
        Assert.Equal("技能CD -20%", GameCatalog.GetMilestoneDescription(knight, 5));
        Assert.Equal("解锁「破盾庇护」", GameCatalog.GetMilestoneDescription(knight, 6));
        Assert.Equal("伤害+10% · 暴击+5%", GameCatalog.GetMilestoneDescription(knight, 7));
    }

    [Fact]
    public void RemoteCatalog_UpgradeCostsOverride_AppliesAndResetsCleanly()
    {
        LubanTestBootstrap.ReloadFromExportedTres();
        try
        {
            const string json = """
                {
                  "config_version": 42,
                  "max_character_level": 7,
                  "upgrade_costs": [60, 120, 180, 300, 480, 720]
                }
                """;
            using var doc = JsonDocument.Parse(json);
            var catalog = AccountHttpClient.ParseCatalog(doc.RootElement);
            Assert.NotNull(catalog.UpgradeCosts);
            Assert.Equal(6, catalog.UpgradeCosts!.Count);

            GameCatalog.ApplyRemoteOverrides(catalog.ToCatalogPatch());
            Assert.Equal(60, GameCatalog.GetUpgradeCost(1));
            Assert.Equal(720, GameCatalog.GetUpgradeCost(6));

            GameCatalog.ResetRemoteOverrides();
            Assert.Equal(50, GameCatalog.GetUpgradeCost(1));
            Assert.Equal(600, GameCatalog.GetUpgradeCost(6));
        }
        finally
        {
            LubanTestBootstrap.ReloadFromExportedTres();
        }
    }

    [Fact]
    public void StarLevelBar_SupportsSevenStars()
    {
        var locked = StarLevelBar.ComputeState(currentLevel: 3, maxLevel: 7, unlocked: false);
        Assert.False(locked.Unlocked);
        Assert.Equal(0, locked.FilledStars);
        Assert.Equal(7, locked.EmptyStars);
        Assert.Equal(7, locked.MaxStars);

        var lv6 = StarLevelBar.ComputeState(currentLevel: 6, maxLevel: 7, unlocked: true);
        Assert.True(lv6.Unlocked);
        Assert.Equal(6, lv6.FilledStars);
        Assert.Equal(1, lv6.EmptyStars);
        Assert.False(lv6.IsMaxed);

        var lv7 = StarLevelBar.ComputeState(currentLevel: 9, maxLevel: 7, unlocked: true);
        Assert.True(lv7.Unlocked);
        Assert.Equal(7, lv7.FilledStars);
        Assert.Equal(0, lv7.EmptyStars);
        Assert.True(lv7.IsMaxed);
    }

    [Fact]
    public void ProtoV15_EntityFieldMarksAndProjectileEnhance_RoundTrip()
    {
        Assert.Equal(18u, NetworkClient.ProtoVersion);
        Assert.Equal(4u, GameCatalog.StatusFlagHasteBuff);
        Assert.Equal(32u, GameCatalog.StatusFlagShadowBoost);

        var snapshot = new Snapshot
        {
            Tick = 500,
            Entities =
            {
                new EntityState
                {
                    EntityId = 41,
                    Type = EntityType.EntityField,
                    FieldKind = FieldKind.FieldResonanceAura,
                    FieldOwnerId = 1,
                    FieldRadius = 3.4f,
                    FieldChargeRatio = 0.75f,
                    FieldTier = 3,
                    PosX = 10f,
                    PosY = 12f,
                },
                new EntityState
                {
                    EntityId = 42,
                    Type = EntityType.EntityEnemy,
                    Hp = 50,
                    MaxHp = 100,
                    MarkMask = GameCatalog.MarkFlagWeaknessBeacon | GameCatalog.MarkFlagShadowRift,
                    MarkStacks = 6,
                },
                new EntityState
                {
                    EntityId = 43,
                    Type = EntityType.EntityProjectile,
                    ConfigId = 8,
                    ProjectileEnhance = ProjectileEnhanceKind.ProjEnhanceThunder,
                },
            }
        };

        var decoded = Assert.IsType<Snapshot>(
            EnvelopeCodec.Extract(EnvelopeCodec.Decode(EnvelopeCodec.Encode(MsgId.MsgSnapshot, snapshot))));
        Assert.Equal(3, decoded.Entities.Count);

        var field = decoded.Entities[0];
        Assert.Equal(EntityType.EntityField, field.Type);
        Assert.Equal(FieldKind.FieldResonanceAura, field.FieldKind);
        Assert.Equal(1u, field.FieldOwnerId);
        Assert.Equal(3.4f, field.FieldRadius, 3);
        Assert.Equal(0.75f, field.FieldChargeRatio, 3);
        Assert.Equal(3u, field.FieldTier);
        Assert.True(BattleWorld.IsEntityAlive(field));

        var enemy = decoded.Entities[1];
        Assert.Equal(3u, enemy.MarkMask);
        Assert.Equal(6u, enemy.MarkStacks);

        var proj = decoded.Entities[2];
        Assert.Equal(ProjectileEnhanceKind.ProjEnhanceThunder, proj.ProjectileEnhance);
    }

    [Theory]
    [InlineData("[50, 0, 150, 250, 400, 600]")]
    [InlineData("[50, -10, 150, 250, 400, 600]")]
    [InlineData("[50, \"bad\", 150, 250, 400, 600]")]
    [InlineData("[50, 100, 150]")]
    public void RemoteCatalog_InvalidUpgradeCosts_RejectedAtomicallyWithoutLeftShift(string costsJson)
    {
        LubanTestBootstrap.ReloadFromExportedTres();
        try
        {
            var json = $$"""
                {
                  "config_version": 99,
                  "max_character_level": 7,
                  "upgrade_costs": {{costsJson}}
                }
                """;
            using var doc = JsonDocument.Parse(json);
            var catalog = AccountHttpClient.ParseCatalog(doc.RootElement);
            Assert.Null(catalog.UpgradeCosts);

            GameCatalog.ApplyRemoteOverrides(catalog.ToCatalogPatch());
            Assert.Equal(50, GameCatalog.GetUpgradeCost(1));
            Assert.Equal(100, GameCatalog.GetUpgradeCost(2));
            Assert.Equal(150, GameCatalog.GetUpgradeCost(3));
            Assert.Equal(250, GameCatalog.GetUpgradeCost(4));
            Assert.Equal(400, GameCatalog.GetUpgradeCost(5));
            Assert.Equal(600, GameCatalog.GetUpgradeCost(6));
        }
        finally
        {
            LubanTestBootstrap.ReloadFromExportedTres();
        }
    }

    [Fact]
    public void RemoteCatalog_MilestoneBonusesAndPassiveOverrides_ApplyAndResetCleanly()
    {
        LubanTestBootstrap.ReloadFromExportedTres();
        try
        {
            const string json = """
                {
                  "config_version": 100,
                  "max_character_level": 7,
                  "lv2_hp_bonus": 25,
                  "lv3_shield_bonus": 20,
                  "lv4_energy_bonus": 60,
                  "lv5_skill_cooldown_scale": 0.75,
                  "lv7_damage_bonus": 0.2,
                  "lv7_crit_bonus": 0.08,
                  "characters": [
                    {
                      "id": 1,
                      "base_crit": 0.12,
                      "passive_id": 11,
                      "passive_name": "强化庇护",
                      "passive_description": "热更被动说明"
                    }
                  ]
                }
                """;
            using var doc = JsonDocument.Parse(json);
            var catalog = AccountHttpClient.ParseCatalog(doc.RootElement);
            GameCatalog.ApplyRemoteOverrides(catalog.ToCatalogPatch());

            var knight = GameCatalog.GetCharacter(1u);
            Assert.Equal(145, knight.MaxHpAtLevel(2));
            Assert.Equal(80, knight.MaxShieldAtLevel(3));
            Assert.Equal(240, knight.MaxEnergyAtLevel(4));
            Assert.Equal(0.75f, knight.SkillCooldownScaleAtLevel(5), 4);
            Assert.Equal(1.2f, knight.DamageMultiplierAtLevel(7), 4);
            Assert.Equal(0.20f, knight.CritRateAtLevel(7), 4);
            Assert.Equal(11, knight.PassiveId);
            Assert.Equal("强化庇护", knight.PassiveName);
            Assert.Equal("热更被动说明", knight.PassiveDescription);
            Assert.Equal("解锁「强化庇护」", GameCatalog.GetMilestoneDescription(knight, 6));
            Assert.Equal("技能CD -25%", GameCatalog.GetMilestoneDescription(knight, 5));

            GameCatalog.ResetRemoteOverrides();
            var resetKnight = GameCatalog.GetCharacter(1u);
            Assert.Equal(135, resetKnight.MaxHpAtLevel(2));
            Assert.Equal(75, resetKnight.MaxShieldAtLevel(3));
            Assert.Equal(220, resetKnight.MaxEnergyAtLevel(4));
            Assert.Equal(0.8f, resetKnight.SkillCooldownScaleAtLevel(5), 4);
            Assert.Equal(1.1f, resetKnight.DamageMultiplierAtLevel(7), 4);
            Assert.Equal(0.10f, resetKnight.CritRateAtLevel(7), 4);
            Assert.Equal(1, resetKnight.PassiveId);
            Assert.Equal("破盾庇护", resetKnight.PassiveName);
        }
        finally
        {
            LubanTestBootstrap.ReloadFromExportedTres();
        }
    }

    [Fact]
    public void BattleFieldView_GeometryHelpers_AlignWithServerAuthoritativeBounds()
    {
        const float tilePx = 32f;

        // 烈焰战旗：视觉半宽严格等于权威半径（1.6u -> 51.2px）
        var bannerRadiusPx = 1.6f * tilePx;
        Assert.Equal(bannerRadiusPx, BattleFieldView.ComputeFlameBannerHalfWidthPx(bannerRadiusPx), 3);

        // 单向转换光盾：弧两端点半弦宽严格等于权威半径（1.9u -> 60.8px）
        var shieldHalfWidthPx = 1.9f * tilePx;
        var arcRadiusPx = BattleFieldView.ComputeConversionShieldArcRadiusPx(shieldHalfWidthPx);
        var actualHalfChordPx = arcRadiusPx * MathF.Sin(BattleFieldView.ConversionShieldHalfSpanRad);
        Assert.Equal(shieldHalfWidthPx, actualHalfChordPx, 3);

        // 暗影残像队友增速光环半径：1.6u -> 51.2px
        Assert.Equal(1.6f * tilePx, BattleFieldView.ComputeShadowCloneBoostRadiusPx(tilePx), 3);

        Assert.Equal(1.2f, GameCatalog.ShadowBoostMoveMultiplier, 4);
        Assert.Equal(8u, GameCatalog.WeaknessBeaconMaxStacks);
    }
}
