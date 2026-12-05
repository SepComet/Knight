#nullable enable
using System;
using System.Collections.Generic;
using System.Threading;
using SepCore.Definition;

namespace SepCore.Battle;

/// <summary>角色配置（与服务端 internal/world/catalog.go 及 Luban TbCharacterStatsConfig 100% 对齐）。</summary>
public sealed record CharacterCatalogEntry(
    uint Id,
    string CodeName,
    string DisplayName,
    int BaseHp,
    float Speed,
    uint SkillId,
    string SkillName,
    int UnlockCost,
    string AccentColorHex,
    string Description,
    int BaseShield = 50,
    int BaseEnergy = 180,
    float ShieldRegenDelay = 4.0f,
    float ShieldRegenInterval = 1.0f,
    int ShieldRegenAmount = 10,
    bool ShieldOverflowProtection = true)
{
    public int MaxHpAtLevel(int level)
    {
        var lv = Math.Clamp(level, 1, GameCatalog.MaxCharacterLevel);
        return BaseHp + (lv - 1) * GameCatalog.HpPerLevel;
    }

    public float DamageMultiplierAtLevel(int level)
    {
        var lv = Math.Clamp(level, 1, GameCatalog.MaxCharacterLevel);
        return 1.0f + GameCatalog.DamageBonusPerLevel * (lv - 1);
    }
}

/// <summary>武器配置（与服务端 7 把差异化武器对齐，含客户端弹道表现参数与耗蓝配置）。</summary>
public sealed record WeaponCatalogEntry(
    uint Id,
    string CodeName,
    string DisplayName,
    string Description,
    float ProjectileRadius,
    string CoreColorHex,
    string GlowColorHex,
    bool Elongated,
    float LengthScale,
    int PierceCount = 1,
    float SplashRadius = 0f,
    int EnergyCost = 0,
    int Damage = 20,
    int PelletCount = 1,
    string ShortName = "")
{
    public string CompactName => !string.IsNullOrWhiteSpace(ShortName) ? ShortName : DisplayName;

    public string StatsSummary
    {
        get
        {
            var dmg = PelletCount > 1 ? $"伤害 {Damage}×{PelletCount}" : $"伤害 {Damage}";
            var extra = SplashRadius > 0f && PierceCount > 1
                ? $" · 穿透{PierceCount}"
                : SplashRadius > 0f
                    ? " · 范围爆炸"
                    : PierceCount > 1
                        ? $" · 穿透{PierceCount}"
                        : "";
            return $"{dmg}{extra} · 耗蓝 {EnergyCost}";
        }
    }
}

/// <summary>敌人与 Boss 配置（含 7 种普通怪 + 2 种 Boss 101/102 的视觉参数）。</summary>
public sealed record EnemyCatalogEntry(
    uint Id,
    bool IsBoss,
    string DisplayName,
    float RadiusPixels,
    string FallbackColorHex,
    string TexturePath,
    int HFrames,
    int VFrames,
    float SpriteScale,
    string TintHex);

/// <summary>
/// M4 客户端玩法数据目录（纯 C#，可脱离 Godot 单元测试）。
/// 常量与服务端 <c>GET /api/v1/catalog</c> 及协议 ID 严格对齐。
/// </summary>
public static class GameCatalog
{
    public const int MaxCharacterLevel = 10;
    public const int HpPerLevel = 10;
    public const float DamageBonusPerLevel = 0.05f;
    public const int UpgradeCostPerLevel = 50;

    public const uint DefaultCharacterId = 1u;
    public const uint DefaultWeaponId = 1u;
    public const uint PickupConfigHealth = 1u;
    public const uint PickupConfigSmallHealth = 1u;
    public const uint PickupConfigAtkBuff = 2u;
    public const uint PickupConfigShield = 3u;
    public const uint PickupConfigSmallEnergy = 4u;
    public const uint PickupConfigLargeHealth = 5u;
    public const uint PickupConfigLargeEnergy = 6u;
    public const uint PickupConfigSmallGold = 11u;
    public const uint PickupConfigLargeGold = 12u;
    public const uint PickupConfigEnergyOrb = 13u;
    public const uint PickupConfigWeaponBase = 100u;
    public const uint DestructibleConfigGoldOre = 201u;
    public const uint DestructibleConfigEnergyOre = 202u;

    public const uint StatusFlagInvulnerable = 1u;
    public const uint StatusFlagShield = 2u;
    public const uint StatusFlagDamageBuff = 4u;
    public const uint StatusFlagBossPhase2 = 8u;
    public const uint StatusFlagElite = 16u;

    private static readonly IReadOnlyList<CharacterCatalogEntry> DefaultCharacters = Array.AsReadOnly(new[]
    {
        new CharacterCatalogEntry(
            Id: 1,
            CodeName: "Knight",
            DisplayName: "骑士",
            BaseHp: 120,
            Speed: 5.0f,
            SkillId: 1,
            SkillName: "冲刺闪避斩",
            UnlockCost: 0,
            AccentColorHex: "60a5fa",
            Description: "均衡的近战突击骑士，冲刺期间短暂无敌并对落点造成范围斩击。",
            BaseShield: 60,
            BaseEnergy: 180,
            ShieldRegenDelay: 4.0f,
            ShieldRegenInterval: 1.0f,
            ShieldRegenAmount: 10,
            ShieldOverflowProtection: true),
        new CharacterCatalogEntry(
            Id: 2,
            CodeName: "Ranger",
            DisplayName: "游侠",
            BaseHp: 95,
            Speed: 5.8f,
            SkillId: 2,
            SkillName: "圣盾守护",
            UnlockCost: 100,
            AccentColorHex: "4ade80",
            Description: "高机动远程游侠，开启护盾大幅减免所受伤害。",
            BaseShield: 40,
            BaseEnergy: 180,
            ShieldRegenDelay: 4.0f,
            ShieldRegenInterval: 1.0f,
            ShieldRegenAmount: 10,
            ShieldOverflowProtection: true),
        new CharacterCatalogEntry(
            Id: 3,
            CodeName: "Mage",
            DisplayName: "法师",
            BaseHp: 90,
            Speed: 4.8f,
            SkillId: 3,
            SkillName: "奥术新星",
            UnlockCost: 150,
            AccentColorHex: "c084fc",
            Description: "高爆发奥术法师，低血高蓝，释放大范围奥术新星清场。",
            BaseShield: 50,
            BaseEnergy: 260,
            ShieldRegenDelay: 4.0f,
            ShieldRegenInterval: 1.0f,
            ShieldRegenAmount: 10,
            ShieldOverflowProtection: true),
        new CharacterCatalogEntry(
            Id: 4,
            CodeName: "Priest",
            DisplayName: "牧师",
            BaseHp: 110,
            Speed: 4.8f,
            SkillId: 4,
            SkillName: "群体治疗光环",
            UnlockCost: 150,
            AccentColorHex: "fde047",
            Description: "团队辅助牧师，释放治疗光环为附近所有队友恢复生命与护盾。",
            BaseShield: 50,
            BaseEnergy: 220,
            ShieldRegenDelay: 4.0f,
            ShieldRegenInterval: 1.0f,
            ShieldRegenAmount: 10,
            ShieldOverflowProtection: true),
    });

    private sealed record CharacterCatalogState(
        IReadOnlyList<CharacterCatalogEntry> List,
        Dictionary<uint, CharacterCatalogEntry> ById);

    private const float MinCharacterSpeed = 0.1f;
    private const float MinShieldRegenInterval = 0.05f;

    private static readonly CharacterCatalogState DefaultCharacterState = new(
        DefaultCharacters,
        BuildMap(DefaultCharacters, c => c.Id));

    private static CharacterCatalogState _characterState = DefaultCharacterState;

    public static IReadOnlyList<CharacterCatalogEntry> Characters => Volatile.Read(ref _characterState).List;

    public static IReadOnlyList<WeaponCatalogEntry> Weapons { get; } = Array.AsReadOnly(new[]
    {
        new WeaponCatalogEntry(
            Id: 1,
            CodeName: "Rifle",
            DisplayName: "突击步枪",
            Description: "均衡稳定，全距离可靠输出。",
            ProjectileRadius: 4.2f,
            CoreColorHex: "fff2a6",
            GlowColorHex: "f7b731",
            Elongated: true,
            LengthScale: 3.2f,
            EnergyCost: 0,
            Damage: 20,
            PelletCount: 1,
            ShortName: "步枪"),
        new WeaponCatalogEntry(
            Id: 2,
            CodeName: "Shotgun",
            DisplayName: "战术霰弹枪",
            Description: "近距离多发扇形散射，瞬间爆发强。",
            ProjectileRadius: 3.5f,
            CoreColorHex: "ffd166",
            GlowColorHex: "ff7f50",
            Elongated: false,
            LengthScale: 1.0f,
            EnergyCost: 3,
            Damage: 12,
            PelletCount: 5,
            ShortName: "霰弹"),
        new WeaponCatalogEntry(
            Id: 3,
            CodeName: "Burst",
            DisplayName: "脉冲连发枪",
            Description: "高速三连发能量弹，中距离压制。",
            ProjectileRadius: 4.0f,
            CoreColorHex: "74f9ff",
            GlowColorHex: "00b4d8",
            Elongated: true,
            LengthScale: 3.2f,
            EnergyCost: 2,
            Damage: 14,
            PelletCount: 3,
            ShortName: "连发"),
        new WeaponCatalogEntry(
            Id: 4,
            CodeName: "Grenade",
            DisplayName: "榴弹发射器",
            Description: "高伤范围爆炸，清理密集敌群。",
            ProjectileRadius: 6.5f,
            CoreColorHex: "ff6b35",
            GlowColorHex: "ffbe0b",
            Elongated: false,
            LengthScale: 1.0f,
            SplashRadius: 2.5f,
            EnergyCost: 4,
            Damage: 35,
            PelletCount: 1,
            ShortName: "榴弹"),
        new WeaponCatalogEntry(
            Id: 5,
            CodeName: "Sniper",
            DisplayName: "穿透狙击枪",
            Description: "极高速细长光束，最多穿透 3 名目标。",
            ProjectileRadius: 3.2f,
            CoreColorHex: "e0f2fe",
            GlowColorHex: "38bdf8",
            Elongated: true,
            LengthScale: 6.2f,
            PierceCount: 3,
            EnergyCost: 4,
            Damage: 45,
            PelletCount: 1,
            ShortName: "狙击"),
        new WeaponCatalogEntry(
            Id: 6,
            CodeName: "SMG",
            DisplayName: "高速冲锋枪",
            Description: "超高射速持续火力，灵活走射。",
            ProjectileRadius: 3.0f,
            CoreColorHex: "fef08a",
            GlowColorHex: "facc15",
            Elongated: true,
            LengthScale: 2.4f,
            EnergyCost: 1,
            Damage: 11,
            PelletCount: 1,
            ShortName: "冲锋"),
        new WeaponCatalogEntry(
            Id: 7,
            CodeName: "Plasma",
            DisplayName: "等离子激光炮",
            Description: "穿透 2 名敌人并附带等离子溅射。",
            ProjectileRadius: 5.0f,
            CoreColorHex: "f0abfc",
            GlowColorHex: "a855f7",
            Elongated: true,
            LengthScale: 4.8f,
            PierceCount: 2,
            SplashRadius: 1.5f,
            EnergyCost: 3,
            Damage: 28,
            PelletCount: 1,
            ShortName: "等离子"),
    });

    public static IReadOnlyList<EnemyCatalogEntry> Enemies { get; } = Array.AsReadOnly(new[]
    {
        new EnemyCatalogEntry(
            Id: 1, IsBoss: false, DisplayName: "近战追击怪", RadiusPixels: 14f,
            FallbackColorHex: "4cd137",
            TexturePath: "res://Textures/Ninja Adventure - Asset Pack/Actor/Monster/Slime/Slime.png",
            HFrames: 4, VFrames: 4, SpriteScale: 1.4f, TintHex: "ffffff"),
        new EnemyCatalogEntry(
            Id: 2, IsBoss: false, DisplayName: "远程射手", RadiusPixels: 14f,
            FallbackColorHex: "9b59b6",
            TexturePath: "res://Textures/Ninja Adventure - Asset Pack/Actor/Monster/Skull/SpriteSheet.png",
            HFrames: 4, VFrames: 4, SpriteScale: 1.4f, TintHex: "ffffff"),
        new EnemyCatalogEntry(
            Id: 3, IsBoss: false, DisplayName: "精英近战卫士", RadiusPixels: 18f,
            FallbackColorHex: "e67e22",
            TexturePath: "res://Textures/Ninja Adventure - Asset Pack/Actor/Monster/Slime/Slime.png",
            HFrames: 4, VFrames: 4, SpriteScale: 1.85f, TintHex: "ffd97d"),
        new EnemyCatalogEntry(
            Id: 4, IsBoss: false, DisplayName: "远程狙击手", RadiusPixels: 14f,
            FallbackColorHex: "38bdf8",
            TexturePath: "res://Textures/Ninja Adventure - Asset Pack/Actor/Monster/Skull/SpriteSheet.png",
            HFrames: 4, VFrames: 4, SpriteScale: 1.45f, TintHex: "7dd3fc"),
        new EnemyCatalogEntry(
            Id: 5, IsBoss: false, DisplayName: "散射炮台", RadiusPixels: 17f,
            FallbackColorHex: "f97316",
            TexturePath: "res://Textures/Ninja Adventure - Asset Pack/Actor/Monster/Skull/SpriteSheet.png",
            HFrames: 4, VFrames: 4, SpriteScale: 1.75f, TintHex: "fdba74"),
        new EnemyCatalogEntry(
            Id: 6, IsBoss: false, DisplayName: "自爆冲锋怪", RadiusPixels: 15f,
            FallbackColorHex: "ef4444",
            TexturePath: "res://Textures/Ninja Adventure - Asset Pack/Actor/Monster/Slime/Slime.png",
            HFrames: 4, VFrames: 4, SpriteScale: 1.55f, TintHex: "ff6b6b"),
        new EnemyCatalogEntry(
            Id: 7, IsBoss: false, DisplayName: "召唤祭司", RadiusPixels: 15f,
            FallbackColorHex: "2dd4bf",
            TexturePath: "res://Textures/Ninja Adventure - Asset Pack/Actor/Monster/Skull/SpriteSheet.png",
            HFrames: 4, VFrames: 4, SpriteScale: 1.55f, TintHex: "5eead4"),
        new EnemyCatalogEntry(
            Id: 101, IsBoss: true, DisplayName: "地牢领主", RadiusPixels: 30f,
            FallbackColorHex: "c0392b",
            TexturePath: "res://Textures/Ninja Adventure - Asset Pack/Actor/Boss/DemonCyclop/Idle.png",
            HFrames: 5, VFrames: 1, SpriteScale: 1.35f, TintHex: "ffffff"),
        new EnemyCatalogEntry(
            Id: 102, IsBoss: true, DisplayName: "虚空大法师", RadiusPixels: 30f,
            FallbackColorHex: "7c3aed",
            TexturePath: "res://Textures/Ninja Adventure - Asset Pack/Actor/Boss/DemonCyclop/Idle.png",
            HFrames: 5, VFrames: 1, SpriteScale: 1.35f, TintHex: "c4b5fd"),
    });

    private static readonly Dictionary<uint, WeaponCatalogEntry> WeaponsById = BuildMap(Weapons, w => w.Id);
    private static readonly Dictionary<uint, EnemyCatalogEntry> EnemiesById = BuildMap(Enemies, e => e.Id);

    /// <summary>
    /// 从 Luban <see cref="TbCharacterStatsConfig"/> 装配角色属性目录（纯 C#，可单元测试）。
    /// 自动按 Id 去重（后写入覆盖同 Id 前记录）、按 Id 升序排列并对异常数值做安全边界钳制；
    /// 通过不可变快照原子替换，消除多线程读取中间态竞态。
    /// 当表为 null 或无有效记录时保留当前配置并返回 0。
    /// </summary>
    public static int ApplyCharacterStatsTable(TbCharacterStatsConfig? table)
    {
        if (table == null || table.DataList.Count == 0)
            return 0;

        var byId = new Dictionary<uint, CharacterCatalogEntry>(table.DataList.Count);
        foreach (var row in table.DataList)
        {
            if (row == null || row.Id <= 0)
                continue;

            var id = (uint)row.Id;
            var baseHp = Math.Max(1, row.BaseHp);
            var baseShield = Math.Max(0, row.BaseShield);
            var baseEnergy = Math.Max(0, row.BaseEnergy);
            var speed = float.IsFinite(row.Speed) && row.Speed > 0f
                ? row.Speed
                : MinCharacterSpeed;
            var shieldRegenDelay = float.IsFinite(row.ShieldRegenDelay)
                ? Math.Max(0f, row.ShieldRegenDelay)
                : 0f;
            var shieldRegenAmount = Math.Max(0, row.ShieldRegenAmount);
            var shieldRegenInterval = float.IsFinite(row.ShieldRegenInterval)
                ? Math.Max(0f, row.ShieldRegenInterval)
                : 0f;
            if (shieldRegenAmount > 0 && shieldRegenInterval < MinShieldRegenInterval)
                shieldRegenInterval = MinShieldRegenInterval;

            byId[id] = new CharacterCatalogEntry(
                Id: id,
                CodeName: row.CodeName,
                DisplayName: row.DisplayName,
                BaseHp: baseHp,
                Speed: speed,
                SkillId: (uint)Math.Max(0, row.SkillId),
                SkillName: row.SkillName,
                UnlockCost: Math.Max(0, row.UnlockCost),
                AccentColorHex: row.AccentColorHex,
                Description: row.Description,
                BaseShield: baseShield,
                BaseEnergy: baseEnergy,
                ShieldRegenDelay: shieldRegenDelay,
                ShieldRegenInterval: shieldRegenInterval,
                ShieldRegenAmount: shieldRegenAmount,
                ShieldOverflowProtection: row.ShieldOverflowProtection);
        }

        if (byId.Count == 0)
            return 0;

        var sorted = new List<CharacterCatalogEntry>(byId.Values);
        sorted.Sort((a, b) => a.Id.CompareTo(b.Id));
        var readOnly = sorted.AsReadOnly();
        Volatile.Write(ref _characterState, new CharacterCatalogState(readOnly, byId));
        return readOnly.Count;
    }

    /// <summary>恢复角色目录为内置默认配置（供测试隔离使用）。</summary>
    public static void ResetCharacterStatsToDefaults()
    {
        Volatile.Write(ref _characterState, DefaultCharacterState);
    }

    public static CharacterCatalogEntry GetCharacter(uint id)
    {
        var state = Volatile.Read(ref _characterState);
        return state.ById.TryGetValue(id, out var entry) ? entry : state.List[0];
    }

    public static WeaponCatalogEntry GetWeapon(uint id)
        => WeaponsById.TryGetValue(id, out var entry) ? entry : Weapons[0];

    public static EnemyCatalogEntry GetEnemy(uint id, bool isBoss)
    {
        if (EnemiesById.TryGetValue(id, out var entry))
            return entry;
        if (isBoss)
            return EnemiesById[101u];
        return Enemies[0];
    }

    public static string GetCharacterName(uint id) => GetCharacter(id).DisplayName;
    public static string GetWeaponName(uint id) => GetWeapon(id).DisplayName;
    public static string GetBossName(uint configId) => GetEnemy(configId, isBoss: true).DisplayName;

    public static string GetSkillName(uint skillId) => skillId switch
    {
        1 => "冲刺闪避斩",
        2 => "圣盾守护",
        3 => "奥术新星",
        4 => "群体治疗光环",
        _ => "主动技能",
    };

    public static int GetUpgradeCost(int currentLevel)
    {
        if (currentLevel < 1 || currentLevel >= MaxCharacterLevel)
            return 0;
        return currentLevel * UpgradeCostPerLevel;
    }

    public static bool IsAutoMagnetResourcePickup(uint pickupConfigId)
        => pickupConfigId is PickupConfigSmallGold or PickupConfigLargeGold or PickupConfigEnergyOrb;

    public static bool IsWeaponPickup(uint pickupConfigId)
        => pickupConfigId > PickupConfigWeaponBase && pickupConfigId <= PickupConfigWeaponBase + (uint)Weapons.Count;

    public static bool TryGetWeaponIdFromPickup(uint pickupConfigId, out uint weaponId)
    {
        if (IsWeaponPickup(pickupConfigId))
        {
            weaponId = pickupConfigId - PickupConfigWeaponBase;
            return true;
        }
        weaponId = 0;
        return false;
    }

    private static Dictionary<uint, T> BuildMap<T>(IReadOnlyList<T> items, Func<T, uint> keySelector)
    {
        var map = new Dictionary<uint, T>(items.Count);
        foreach (var item in items)
            map[keySelector(item)] = item;
        return map;
    }
}
