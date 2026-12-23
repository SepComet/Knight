#nullable enable
using System;
using System.Collections.Generic;
using System.IO;
using System.Text.Json;
using System.Text.RegularExpressions;
using SepCore.Battle;
using SepCore.Definition;
using SepCore.Runtime.Network;
using SepCore.UI.Battle;
using Xunit;

namespace SepCore.Tests;

[CollectionDefinition("GameCatalog", DisableParallelization = true)]
public sealed class GameCatalogCollectionDefinition;

[Collection("GameCatalog")]
public sealed class TriStatResourceTests
{
    private static ByteBuf BuildCharacterStatsTableBin()
    {
        var buf = new ByteBuf();
        buf.WriteSize(2);

        // Row 1: Knight (modified values to verify ApplyCharacterStatsTable overrides loaded data)
        buf.WriteInt(1);
        buf.WriteString("Knight");
        buf.WriteString("骑士");
        buf.WriteBool(true);
        buf.WriteInt(1);
        buf.WriteInt(135);
        buf.WriteInt(75);
        buf.WriteInt(200);
        buf.WriteFloat(5.2f);
        buf.WriteFloat(0.15625f);
        buf.WriteInt(1);
        buf.WriteString("冲刺闪避斩");
        buf.WriteInt(0);
        buf.WriteFloat(3.5f);
        buf.WriteFloat(0.8f);
        buf.WriteInt(12);
        buf.WriteBool(true);
        buf.WriteString("60a5fa");
        buf.WriteString("ffffff");
        buf.WriteString("测试骑士配置");
        buf.WriteFloat(0.05f);
        buf.WriteInt(1);
        buf.WriteString("破盾庇护");
        buf.WriteString("护盾被击破时免疫溢出伤害并获得0.5秒无敌。");

        // Row 3: Mage
        buf.WriteInt(3);
        buf.WriteString("Mage");
        buf.WriteString("法师");
        buf.WriteBool(false);
        buf.WriteInt(1);
        buf.WriteInt(90);
        buf.WriteInt(50);
        buf.WriteInt(260);
        buf.WriteFloat(4.8f);
        buf.WriteFloat(0.15625f);
        buf.WriteInt(3);
        buf.WriteString("奥术新星");
        buf.WriteInt(150);
        buf.WriteFloat(4.0f);
        buf.WriteFloat(1.0f);
        buf.WriteInt(10);
        buf.WriteBool(false);
        buf.WriteString("c084fc");
        buf.WriteString("e9d5ff");
        buf.WriteString("测试法师配置");
        buf.WriteFloat(0.10f);
        buf.WriteInt(3);
        buf.WriteString("奥术虹吸");
        buf.WriteString("释放主动技能或暴击击杀敌人时恢复20点能量。");

        return buf;
    }

    [Fact]
    public void ProtoVersion_Is13_AndTriStatMessagesRoundTrip()
    {
        Assert.Equal(15u, NetworkClient.ProtoVersion);

        var snapshot = new Snapshot
        {
            Tick = 120,
            Entities =
            {
                new EntityState
                {
                    EntityId = 10,
                    Type = EntityType.EntityPlayer,
                    ConfigId = 3,
                    WeaponId = 7,
                    Hp = 82,
                    MaxHp = 90,
                    Shield = 35,
                    MaxShield = 50,
                    Energy = 215,
                    MaxEnergy = 260,
                }
            }
        };
        var snapDecoded = Assert.IsType<Snapshot>(
            EnvelopeCodec.Extract(EnvelopeCodec.Decode(EnvelopeCodec.Encode(MsgId.MsgSnapshot, snapshot))));
        var ent = Assert.Single(snapDecoded.Entities);
        Assert.Equal(82, ent.Hp);
        Assert.Equal(90, ent.MaxHp);
        Assert.Equal(35, ent.Shield);
        Assert.Equal(50, ent.MaxShield);
        Assert.Equal(215, ent.Energy);
        Assert.Equal(260, ent.MaxEnergy);

        var dmg = new DamageEvent
        {
            AttackerId = 20,
            TargetId = 10,
            PosX = 5.5f,
            PosY = 6.5f,
            NewHp = 82,
            Damage = 0,
            IsCrit = true,
            ShieldAbsorbed = 25,
        };
        var dmgDecoded = Assert.IsType<DamageEvent>(
            EnvelopeCodec.Extract(EnvelopeCodec.Decode(EnvelopeCodec.Encode(MsgId.MsgDamageEvent, dmg))));
        Assert.Equal(0, dmgDecoded.Damage);
        Assert.True(dmgDecoded.IsCrit);
        Assert.Equal(25, dmgDecoded.ShieldAbsorbed);
        Assert.Equal(82, dmgDecoded.NewHp);

        var picked = new ItemPicked
        {
            ItemEntityId = 99,
            Uid = 1001,
            HealedHp = 0,
            ItemConfigId = 4,
            NewWeaponId = 0,
            RestoredEnergy = 45,
        };
        var pickedDecoded = Assert.IsType<ItemPicked>(
            EnvelopeCodec.Extract(EnvelopeCodec.Decode(EnvelopeCodec.Encode(MsgId.MsgItemPicked, picked))));
        Assert.Equal(45, pickedDecoded.RestoredEnergy);
        Assert.Equal(4u, pickedDecoded.ItemConfigId);
    }

    [Fact]
    public void TbCharacterStatsConfig_BinaryDeserialize_AndApplyToGameCatalog()
    {
        try
        {
            var table = new TbCharacterStatsConfig(BuildCharacterStatsTableBin());
            Assert.Equal(2, table.DataList.Count);
            Assert.Equal(75, table.Get(1).BaseShield);
            Assert.Equal(200, table.Get(1).BaseEnergy);
            Assert.Equal(3.5f, table.Get(1).ShieldRegenDelay);
            Assert.Equal(0.8f, table.Get(1).ShieldRegenInterval);
            Assert.Equal(12, table.Get(1).ShieldRegenAmount);
            Assert.True(table.Get(1).ShieldOverflowProtection);
            Assert.False(table.Get(3).ShieldOverflowProtection);

            var applied = GameCatalog.ApplyCharacterStatsTable(table);
            Assert.Equal(2, applied);
            Assert.Equal(2, GameCatalog.Characters.Count);

            var knight = GameCatalog.GetCharacter(1);
            Assert.Equal(135, knight.BaseHp);
            Assert.Equal(75, knight.BaseShield);
            Assert.Equal(200, knight.BaseEnergy);
            Assert.Equal(3.5f, knight.ShieldRegenDelay);
            Assert.Equal(0.8f, knight.ShieldRegenInterval);
            Assert.Equal(12, knight.ShieldRegenAmount);
            Assert.True(knight.ShieldOverflowProtection);

            var mage = GameCatalog.GetCharacter(3);
            Assert.Equal(260, mage.BaseEnergy);
            Assert.False(mage.ShieldOverflowProtection);

            // Null table is a no-op and preserves current catalog.
            Assert.Equal(0, GameCatalog.ApplyCharacterStatsTable(null));
            Assert.Equal(2, GameCatalog.Characters.Count);
        }
        finally
        {
            LubanTestBootstrap.ReloadFromExportedTres();
        }
    }

    [Fact]
    public void ExportedTresBin_MatchesGameCatalogDefaultFourCharacters()
    {
        LubanTestBootstrap.ReloadFromExportedTres();

        var tresPath = Path.GetFullPath(Path.Combine(
            AppContext.BaseDirectory,
            "..", "..", "..", "..",
            "Knight-Client", "DataTable", "tbcharacterstatsconfig.tres"));
        Assert.True(File.Exists(tresPath), $"Missing exported tres: {tresPath}");

        var content = File.ReadAllText(tresPath);
        var match = Regex.Match(content, @"metadata/bin\s*=\s*""([^""]+)""");
        Assert.True(match.Success, "tbcharacterstatsconfig.tres missing metadata/bin");

        var bytes = Convert.FromBase64String(match.Groups[1].Value);
        var table = new TbCharacterStatsConfig(new ByteBuf(bytes));
        Assert.Equal(6, table.DataList.Count);

        try
        {
            var applied = GameCatalog.ApplyCharacterStatsTable(table);
            Assert.Equal(6, applied);

            AssertCharacterTriStats(1, "Knight", "骑士", 120, 60, 180, 5.0f, 1, 0);
            AssertCharacterTriStats(2, "Ranger", "游侠", 85, 40, 180, 5.8f, 2, 120);
            AssertCharacterTriStats(3, "Mage", "法师", 80, 50, 260, 4.8f, 3, 150);
            AssertCharacterTriStats(4, "Priest", "牧师", 90, 50, 220, 4.8f, 4, 150);
            AssertCharacterTriStats(5, "Paladin", "圣骑士", 60, 100, 140, 4.6f, 5, 300);
            AssertCharacterTriStats(6, "Assassin", "刺客", 95, 50, 180, 5.5f, 6, 300);
        }
        finally
        {
            LubanTestBootstrap.ReloadFromExportedTres();
        }
    }

    [Fact]
    public void DefaultCharactersAndWeapons_AlignWithServerTriStatContract()
    {
        LubanTestBootstrap.ReloadFromExportedTres();

        Assert.Equal(6, GameCatalog.Characters.Count);
        AssertCharacterTriStats(1, "Knight", "骑士", 120, 60, 180, 5.0f, 1, 0);
        AssertCharacterTriStats(2, "Ranger", "游侠", 85, 40, 180, 5.8f, 2, 120);
        AssertCharacterTriStats(3, "Mage", "法师", 80, 50, 260, 4.8f, 3, 150);
        AssertCharacterTriStats(4, "Priest", "牧师", 90, 50, 220, 4.8f, 4, 150);
        AssertCharacterTriStats(5, "Paladin", "圣骑士", 60, 100, 140, 4.6f, 5, 300);
        AssertCharacterTriStats(6, "Assassin", "刺客", 95, 50, 180, 5.5f, 6, 300);

        Assert.Equal(14, GameCatalog.Weapons.Count);
        Assert.Equal(8u, GameCatalog.DefaultWeaponId);
        Assert.Equal(1, GameCatalog.GetWeapon(1).EnergyCost); // Rifle
        Assert.Equal(3, GameCatalog.GetWeapon(2).EnergyCost); // Shotgun
        Assert.Equal(2, GameCatalog.GetWeapon(3).EnergyCost); // Burst
        Assert.Equal(4, GameCatalog.GetWeapon(4).EnergyCost); // Grenade
        Assert.Equal(4, GameCatalog.GetWeapon(5).EnergyCost); // Sniper
        Assert.Equal(1, GameCatalog.GetWeapon(6).EnergyCost); // SMG
        Assert.Equal(3, GameCatalog.GetWeapon(7).EnergyCost); // Plasma
        Assert.Equal(0, GameCatalog.GetWeapon(8).EnergyCost); // Pistol
        Assert.Equal(3, GameCatalog.GetWeapon(9).EnergyCost); // ElementStaff
        Assert.Equal(2, GameCatalog.GetWeapon(10).EnergyCost); // Gatling
        Assert.Equal(0, GameCatalog.GetWeapon(11).EnergyCost); // IronSword
        Assert.Equal(0, GameCatalog.GetWeapon(12).EnergyCost); // LightsaberBlue
        Assert.Equal(0, GameCatalog.GetWeapon(13).EnergyCost); // KnightLance
        Assert.Equal(1, GameCatalog.GetWeapon(14).EnergyCost); // ThunderSpear
    }

    [Fact]
    public void InsufficientEnergyLogic_HandlesZeroCostAndHighCostWeapons()
    {
        // 0-cost weapons (Pistol 8, IronSword 11, LightsaberBlue 12, KnightLance 13) never run out of energy even at 0.
        foreach (var zeroCostId in new[] { 8u, 11u, 12u, 13u })
        {
            Assert.True(BattleResourceState.CanFireWeapon(zeroCostId, 0));
            Assert.False(BattleResourceState.IsInsufficientEnergy(zeroCostId, 0));
        }

        // Rifle (EnergyCost == 1) & ThunderSpear (14, EnergyCost == 1)
        Assert.False(BattleResourceState.CanFireWeapon(1u, 0));
        Assert.True(BattleResourceState.IsInsufficientEnergy(1u, 0));
        Assert.True(BattleResourceState.CanFireWeapon(1u, 1));
        Assert.False(BattleResourceState.CanFireWeapon(14u, 0));
        Assert.True(BattleResourceState.IsInsufficientEnergy(14u, 0));
        Assert.True(BattleResourceState.CanFireWeapon(14u, 1));
        Assert.False(BattleResourceState.IsInsufficientEnergy(14u, 1));

        // SMG (EnergyCost == 1)
        Assert.False(BattleResourceState.CanFireWeapon(6u, 0));
        Assert.True(BattleResourceState.IsInsufficientEnergy(6u, 0));
        Assert.True(BattleResourceState.CanFireWeapon(6u, 1));
        Assert.False(BattleResourceState.IsInsufficientEnergy(6u, 1));

        // Grenade / Sniper (EnergyCost == 4)
        Assert.False(BattleResourceState.CanFireWeapon(4u, 3));
        Assert.True(BattleResourceState.IsInsufficientEnergy(4u, 3));
        Assert.True(BattleResourceState.CanFireWeapon(4u, 4));
        Assert.False(BattleResourceState.CanFireWeapon(5u, 2));
        Assert.True(BattleResourceState.IsInsufficientEnergy(5u, 2));
        Assert.True(BattleResourceState.CanFireWeapon(5u, 4));

        // Instance helper on BattleResourceState
        var lowEnergy = new BattleResourceState(100, 120, 60, 60, 2, 180);
        Assert.True(lowEnergy.CanFire(8u));   // Pistol (0)
        Assert.True(lowEnergy.CanFire(11u));  // IronSword (0)
        Assert.True(lowEnergy.CanFire(14u));  // ThunderSpear (1)
        Assert.True(lowEnergy.CanFire(3u));   // Burst (2)
        Assert.False(lowEnergy.CanFire(2u));  // Shotgun (3)
        Assert.True(lowEnergy.IsInsufficientEnergyFor(2u));
        Assert.True(lowEnergy.IsInsufficientEnergyFor(7u)); // Plasma (3)
    }

    [Fact]
    public void GameHudModel_MapsRealTriStatsAndInsufficientEnergyHintFromEntityState()
    {
        LubanTestBootstrap.ReloadFromExportedTres();

        var entity = new EntityState
        {
            EntityId = 7,
            Type = EntityType.EntityPlayer,
            ConfigId = 3,  // Mage
            WeaponId = 5,  // Sniper (EnergyCost = 4)
            Hp = 72,
            MaxHp = 90,
            Shield = 30,
            MaxShield = 50,
            Energy = 2,
            MaxEnergy = 260,
        };

        var resources = BattleResourceState.FromEntityState(entity);
        Assert.Equal(72, resources.Hp);
        Assert.Equal(90, resources.MaxHp);
        Assert.Equal(30, resources.Shield);
        Assert.Equal(50, resources.MaxShield);
        Assert.Equal(2, resources.Energy);
        Assert.Equal(260, resources.MaxEnergy);
        Assert.True(resources.IsInsufficientEnergyFor(entity.WeaponId));

        var hud = GameHudModel.FromEntityState(
            entity,
            majorStage: 1,
            minorStage: 2,
            insufficientEnergyHint: resources.IsInsufficientEnergyFor(entity.WeaponId));

        Assert.Equal(72, hud.Health.SafeCurrent);
        Assert.Equal(90, hud.Health.SafeMaximum);
        Assert.Equal(30, hud.Shield.SafeCurrent);
        Assert.Equal(50, hud.Shield.SafeMaximum);
        Assert.Equal(2, hud.Mana.SafeCurrent);
        Assert.Equal(260, hud.Mana.SafeMaximum);
        Assert.Equal("1-2", hud.StageText);
        Assert.Equal("法师 · 穿透狙击枪", hud.LoadoutText);
        Assert.True(hud.InsufficientEnergyHint);
    }

    [Fact]
    public void CrossEndConfig_ServerJsonAndClientTres_Are100PercentIdentical()
    {
        var repoRoot = Path.GetFullPath(Path.Combine(AppContext.BaseDirectory, "..", "..", "..", ".."));
        var jsonPath = Path.Combine(repoRoot, "Knight-Server", "internal", "world", "data", "tbcharacterstatsconfig.json");
        var tresPath = Path.Combine(repoRoot, "Knight-Client", "DataTable", "tbcharacterstatsconfig.tres");

        Assert.True(File.Exists(jsonPath), $"Missing server json: {jsonPath}");
        Assert.True(File.Exists(tresPath), $"Missing client tres: {tresPath}");

        using var doc = JsonDocument.Parse(File.ReadAllText(jsonPath));
        Assert.Equal(JsonValueKind.Array, doc.RootElement.ValueKind);
        var serverById = new Dictionary<int, JsonElement>();
        foreach (var item in doc.RootElement.EnumerateArray())
        {
            var id = item.GetProperty("id").GetInt32();
            Assert.True(serverById.TryAdd(id, item), $"Duplicate id {id} in server json");
        }

        var tresContent = File.ReadAllText(tresPath);
        var match = Regex.Match(tresContent, @"metadata/bin\s*=\s*""([^""]+)""");
        Assert.True(match.Success, "tbcharacterstatsconfig.tres missing metadata/bin");

        var clientTable = new TbCharacterStatsConfig(new ByteBuf(Convert.FromBase64String(match.Groups[1].Value)));
        Assert.Equal(6, serverById.Count);
        Assert.Equal(6, clientTable.DataList.Count);

        for (var id = 1; id <= 6; id++)
        {
            Assert.True(serverById.TryGetValue(id, out var s), $"Server json missing character id={id}");
            var c = clientTable.GetOrDefault(id);
            Assert.NotNull(c);

            Assert.Equal(s.GetProperty("id").GetInt32(), c!.Id);
            Assert.Equal(s.GetProperty("codeName").GetString(), c.CodeName);
            Assert.Equal(s.GetProperty("displayName").GetString(), c.DisplayName);
            Assert.Equal(s.GetProperty("baseHp").GetInt32(), c.BaseHp);
            Assert.Equal(s.GetProperty("baseShield").GetInt32(), c.BaseShield);
            Assert.Equal(s.GetProperty("baseEnergy").GetInt32(), c.BaseEnergy);
            Assert.Equal((float)s.GetProperty("speed").GetDouble(), c.Speed, precision: 3);
            Assert.Equal(s.GetProperty("skillId").GetInt32(), c.SkillId);
            Assert.Equal(s.GetProperty("unlockCost").GetInt32(), c.UnlockCost);
            Assert.Equal((float)s.GetProperty("shieldRegenDelay").GetDouble(), c.ShieldRegenDelay, precision: 3);
            Assert.Equal((float)s.GetProperty("shieldRegenInterval").GetDouble(), c.ShieldRegenInterval, precision: 3);
            Assert.Equal(s.GetProperty("shieldRegenAmount").GetInt32(), c.ShieldRegenAmount);
            Assert.Equal(s.GetProperty("shieldOverflowProtection").GetBoolean(), c.ShieldOverflowProtection);
        }
    }

    [Fact]
    public void ApplyCharacterStatsTable_DeduplicatesByIdAndSortsAscending()
    {
        try
        {
            var buf = new ByteBuf();
            buf.WriteSize(2);
            WriteCharacterRow(buf, id: 3, codeName: "Mage", displayName: "法师", baseHp: 90, baseShield: 50, baseEnergy: 260,
                speed: 4.8f, skillId: 3, skillName: "奥术新星", unlockCost: 150,
                regenDelay: 4.0f, regenInterval: 1.0f, regenAmount: 10, overflowProtection: true);
            WriteCharacterRow(buf, id: 1, codeName: "KnightOld", displayName: "旧骑士", baseHp: 100, baseShield: 40, baseEnergy: 150,
                speed: 4.5f, skillId: 1, skillName: "冲刺闪避斩", unlockCost: 0,
                regenDelay: 4.0f, regenInterval: 1.0f, regenAmount: 10, overflowProtection: true);

            var dupRowBuf = new ByteBuf();
            WriteCharacterRow(dupRowBuf, id: 1, codeName: "KnightNew", displayName: "新骑士", baseHp: 140, baseShield: 70, baseEnergy: 210,
                speed: 5.5f, skillId: 1, skillName: "冲刺闪避斩", unlockCost: 0,
                regenDelay: 3.0f, regenInterval: 0.75f, regenAmount: 15, overflowProtection: false);

            var table = new TbCharacterStatsConfig(buf);
            table.DataList.Add(CharacterStatsConfig.DeserializeCharacterStatsConfig(dupRowBuf));
            Assert.Equal(3, table.DataList.Count);
            var applied = GameCatalog.ApplyCharacterStatsTable(table);

            Assert.Equal(2, applied);
            Assert.Equal(2, GameCatalog.Characters.Count);
            Assert.Equal(1u, GameCatalog.Characters[0].Id);
            Assert.Equal(3u, GameCatalog.Characters[1].Id);

            var knight = GameCatalog.GetCharacter(1);
            Assert.Equal("KnightNew", knight.CodeName);
            Assert.Equal("新骑士", knight.DisplayName);
            Assert.Equal(140, knight.BaseHp);
            Assert.Equal(70, knight.BaseShield);
            Assert.Equal(210, knight.BaseEnergy);
            Assert.False(knight.ShieldOverflowProtection);
        }
        finally
        {
            LubanTestBootstrap.ReloadFromExportedTres();
        }
    }

    [Fact]
    public void ApplyCharacterStatsTable_EmptyOrAllInvalidRows_FallsBackToDefaults()
    {
        LubanTestBootstrap.ReloadFromExportedTres();
        try
        {
            var emptyBuf = new ByteBuf();
            emptyBuf.WriteSize(0);
            var emptyTable = new TbCharacterStatsConfig(emptyBuf);
            Assert.Equal(0, GameCatalog.ApplyCharacterStatsTable(emptyTable));
            Assert.Equal(6, GameCatalog.Characters.Count);
            Assert.Equal("Knight", GameCatalog.GetCharacter(1).CodeName);

            var invalidBuf = new ByteBuf();
            invalidBuf.WriteSize(2);
            WriteCharacterRow(invalidBuf, id: 0, codeName: "Zero", displayName: "零", baseHp: 100, baseShield: 10, baseEnergy: 10,
                speed: 5.0f, skillId: 1, skillName: "S", unlockCost: 0,
                regenDelay: 4.0f, regenInterval: 1.0f, regenAmount: 10, overflowProtection: true);
            WriteCharacterRow(invalidBuf, id: -5, codeName: "Neg", displayName: "负", baseHp: 100, baseShield: 10, baseEnergy: 10,
                speed: 5.0f, skillId: 1, skillName: "S", unlockCost: 0,
                regenDelay: 4.0f, regenInterval: 1.0f, regenAmount: 10, overflowProtection: true);
            var invalidTable = new TbCharacterStatsConfig(invalidBuf);
            Assert.Equal(0, GameCatalog.ApplyCharacterStatsTable(invalidTable));
            Assert.Equal(6, GameCatalog.Characters.Count);
            Assert.Equal("Assassin", GameCatalog.GetCharacter(6).CodeName);
        }
        finally
        {
            LubanTestBootstrap.ReloadFromExportedTres();
        }
    }

    [Fact]
    public void ApplyCharacterStatsTable_ClampsIllegalNumericValues()
    {
        try
        {
            var buf = new ByteBuf();
            buf.WriteSize(2);
            // Row 1: all out-of-range values, positive regenAmount -> regenInterval clamped to >= 0.05f
            WriteCharacterRow(buf, id: 1, codeName: "Clamped", displayName: "钳制测试", baseHp: -50, baseShield: -10, baseEnergy: -20,
                speed: -3.0f, skillId: -1, skillName: "S", unlockCost: -100,
                regenDelay: -2.5f, regenInterval: 0.001f, regenAmount: 8, overflowProtection: true);
            // Row 2: zero/negative regenAmount -> regenAmount clamped to 0, regenInterval clamped to >= 0
            WriteCharacterRow(buf, id: 2, codeName: "NoRegen", displayName: "无回盾", baseHp: 0, baseShield: 0, baseEnergy: 0,
                speed: 0f, skillId: 2, skillName: "S2", unlockCost: 0,
                regenDelay: -1.0f, regenInterval: -0.5f, regenAmount: -5, overflowProtection: false);

            var table = new TbCharacterStatsConfig(buf);
            var applied = GameCatalog.ApplyCharacterStatsTable(table);
            Assert.Equal(2, applied);

            var c1 = GameCatalog.GetCharacter(1);
            Assert.Equal(1, c1.BaseHp);
            Assert.Equal(0, c1.BaseShield);
            Assert.Equal(0, c1.BaseEnergy);
            Assert.True(c1.Speed > 0f);
            Assert.Equal(0u, c1.SkillId);
            Assert.Equal(0, c1.UnlockCost);
            Assert.Equal(0f, c1.ShieldRegenDelay);
            Assert.Equal(8, c1.ShieldRegenAmount);
            Assert.True(c1.ShieldRegenInterval >= 0.05f);

            var c2 = GameCatalog.GetCharacter(2);
            Assert.Equal(1, c2.BaseHp);
            Assert.Equal(0, c2.BaseShield);
            Assert.Equal(0, c2.BaseEnergy);
            Assert.True(c2.Speed > 0f);
            Assert.Equal(0f, c2.ShieldRegenDelay);
            Assert.Equal(0, c2.ShieldRegenAmount);
            Assert.Equal(0f, c2.ShieldRegenInterval);
        }
        finally
        {
            LubanTestBootstrap.ReloadFromExportedTres();
        }
    }

    [Fact]
    public void RoomTransition_PreservesExistingTriStatsAndOnlyInitializesOnFirstRoomWhenEmpty()
    {
        LubanTestBootstrap.ReloadFromExportedTres();
        var knight = GameCatalog.GetCharacter(1);

        // Room 0 with uninitialized (Empty) resources -> initializes from character defaults.
        var initial = BattleResourceState.Empty.ResolveForRoomTransition(roomIndex: 0, knight);
        Assert.Equal(120, initial.Hp);
        Assert.Equal(120, initial.MaxHp);
        Assert.Equal(60, initial.Shield);
        Assert.Equal(60, initial.MaxShield);
        Assert.Equal(180, initial.Energy);
        Assert.Equal(180, initial.MaxEnergy);

        // Subsequent room transitions (roomIndex > 0) preserve damaged/consumed tri-stats.
        var damaged = new BattleResourceState(Hp: 65, MaxHp: 120, Shield: 10, MaxShield: 60, Energy: 42, MaxEnergy: 180);
        var room1 = damaged.ResolveForRoomTransition(roomIndex: 1, knight);
        Assert.Equal(damaged, room1);

        var room2 = damaged.ResolveForRoomTransition(roomIndex: 2, knight);
        Assert.Equal(damaged, room2);

        // Even if room 0 fires again after real stats were synced (MaxHp > 0), do not overwrite.
        var room0Resynced = damaged.ResolveForRoomTransition(roomIndex: 0, knight);
        Assert.Equal(damaged, room0Resynced);
    }

    private static void WriteCharacterRow(
        ByteBuf buf,
        int id,
        string codeName,
        string displayName,
        int baseHp,
        int baseShield,
        int baseEnergy,
        float speed,
        int skillId,
        string skillName,
        int unlockCost,
        float regenDelay,
        float regenInterval,
        int regenAmount,
        bool overflowProtection)
    {
        buf.WriteInt(id);
        buf.WriteString(codeName);
        buf.WriteString(displayName);
        buf.WriteBool(id == 1);
        buf.WriteInt(1);
        buf.WriteInt(baseHp);
        buf.WriteInt(baseShield);
        buf.WriteInt(baseEnergy);
        buf.WriteFloat(speed);
        buf.WriteFloat(0.15625f);
        buf.WriteInt(skillId);
        buf.WriteString(skillName);
        buf.WriteInt(unlockCost);
        buf.WriteFloat(regenDelay);
        buf.WriteFloat(regenInterval);
        buf.WriteInt(regenAmount);
        buf.WriteBool(overflowProtection);
        buf.WriteString("60a5fa");
        buf.WriteString("ffffff");
        buf.WriteString("test");
        buf.WriteFloat(0.05f);
        buf.WriteInt(Math.Max(0, id));
        buf.WriteString($"Passive_{id}");
        buf.WriteString($"PassiveDesc_{id}");
    }

    private static void AssertCharacterTriStats(
        uint id,
        string codeName,
        string displayName,
        int baseHp,
        int baseShield,
        int baseEnergy,
        float speed,
        uint skillId,
        int unlockCost)
    {
        var c = GameCatalog.GetCharacter(id);
        Assert.Equal(id, c.Id);
        Assert.Equal(codeName, c.CodeName);
        Assert.Equal(displayName, c.DisplayName);
        Assert.Equal(baseHp, c.BaseHp);
        Assert.Equal(baseShield, c.BaseShield);
        Assert.Equal(baseEnergy, c.BaseEnergy);
        Assert.Equal(speed, c.Speed, precision: 3);
        Assert.Equal(skillId, c.SkillId);
        Assert.Equal(unlockCost, c.UnlockCost);
        Assert.Equal(4.0f, c.ShieldRegenDelay, precision: 3);
        Assert.Equal(1.0f, c.ShieldRegenInterval, precision: 3);
        Assert.Equal(10, c.ShieldRegenAmount);
        Assert.True(c.ShieldOverflowProtection);
    }
}
