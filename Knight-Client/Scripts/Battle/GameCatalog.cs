#nullable enable
using System;
using System.Collections.Generic;
using System.Threading;
using SepCore.Definition;
using SepCore.Runtime.Entity;

namespace SepCore.Battle;

/// <summary>角色配置（由 Luban TbCharacterStatsConfig 驱动，零硬编码兜底）。</summary>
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
    int BaseShield,
    int BaseEnergy,
    float ShieldRegenDelay,
    float ShieldRegenInterval,
    int ShieldRegenAmount,
    bool ShieldOverflowProtection,
    bool InitiallyOwned = false,
    uint DefaultWeaponId = 8u,
    float ColliderRadius = 0.15625f,
    float BaseCrit = 0f,
    int PassiveId = 0,
    string PassiveName = "",
    string PassiveDescription = "",
    string EntityName = "",
    string PortraitSpriteKey = "",
    string PortraitTexturePath = "")
{
    public int MaxHpAtLevel(int level)
    {
        var lv = Math.Clamp(level, 1, GameCatalog.MaxCharacterLevel);
        return lv >= 2 ? BaseHp + GameCatalog.Lv2HpBonus : BaseHp;
    }

    public int MaxShieldAtLevel(int level)
    {
        var lv = Math.Clamp(level, 1, GameCatalog.MaxCharacterLevel);
        return lv >= 3 ? BaseShield + GameCatalog.Lv3ShieldBonus : BaseShield;
    }

    public int MaxEnergyAtLevel(int level)
    {
        var lv = Math.Clamp(level, 1, GameCatalog.MaxCharacterLevel);
        return lv >= 4 ? BaseEnergy + GameCatalog.Lv4EnergyBonus : BaseEnergy;
    }

    public float SkillCooldownScaleAtLevel(int level)
    {
        var lv = Math.Clamp(level, 1, GameCatalog.MaxCharacterLevel);
        return lv >= 5 && GameCatalog.Lv5SkillCooldownScale > 0f
            ? GameCatalog.Lv5SkillCooldownScale
            : 1.0f;
    }

    public bool IsPassiveUnlockedAtLevel(int level)
    {
        var lv = Math.Clamp(level, 1, GameCatalog.MaxCharacterLevel);
        return lv >= 6;
    }

    public float DamageMultiplierAtLevel(int level)
    {
        var lv = Math.Clamp(level, 1, GameCatalog.MaxCharacterLevel);
        return lv >= 7 ? 1.0f + GameCatalog.Lv7DamageBonus : 1.0f;
    }

    public float CritRateAtLevel(int level)
    {
        var lv = Math.Clamp(level, 1, GameCatalog.MaxCharacterLevel);
        var crit = lv >= 7 ? BaseCrit + GameCatalog.Lv7CritBonus : BaseCrit;
        return float.IsFinite(crit) ? Math.Clamp(crit, 0f, 1f) : 0f;
    }
}

/// <summary>武器配置（由 Luban TbWeaponConfig + TbProjectileConfig 驱动，零硬编码兜底）。</summary>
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
    int PierceCount,
    float SplashRadius,
    int EnergyCost,
    int Damage,
    int PelletCount,
    string ShortName,
    int FireMode = 0,
    int Rarity = 2,
    int ShopPrice = 0,
    float CooldownSec = 0.25f,
    float ProjectileSpeed = 18f,
    float Range = 16f,
    float SpreadDeg = 0f,
    uint ProjectileConfigId = 1u,
    float VisualBarrelLengthPx = 15f,
    float VisualMuzzleOffsetPx = 4.5f,
    int Category = 0,
    float InaccuracyDeg = 0f,
    float CritRate = 0f,
    int BounceCount = 0,
    bool CanDestroyBullets = false,
    float MeleeArcDeg = 0f,
    float MeleeHalfWidth = 0f,
    float LungeDistance = 0f,
    float KnockbackForce = 0f,
    float ChainRadius = 0f,
    float HomingTurnRateDeg = 0f,
    float ChargeMaxSec = 0f,
    int ElementType = 0,
    float SpecialValue = 0f)
{
    public bool IsMelee => Category == GameCatalog.WeaponCategoryMelee;
    public bool IsChargeWeapon => FireMode == GameCatalog.FireModeCharge && ChargeMaxSec > 0f;

    public MeleeAttackStyle AttackStyle => FireMode switch
    {
        GameCatalog.FireModeMeleeSlash => MeleeAttackStyle.MeleeStyleSlash,
        GameCatalog.FireModeMeleeThrust => MeleeAttackStyle.MeleeStyleThrust,
        GameCatalog.FireModeMeleeSlam => MeleeAttackStyle.MeleeStyleSlam,
        _ => MeleeAttackStyle.MeleeStyleNone,
    };

    public string CompactName => !string.IsNullOrWhiteSpace(ShortName) ? ShortName : DisplayName;

    public string ElementTag => GameCatalog.FormatElementTag(ElementType);

    public string ModeShortTag => FireMode switch
    {
        GameCatalog.FireModeCharge => "蓄力",
        GameCatalog.FireModeBeam => "光束",
        GameCatalog.FireModeSpray => "喷射",
        GameCatalog.FireModeBoomerang => "回旋",
        GameCatalog.FireModeMine => "毒雷",
        GameCatalog.FireModeMeleeSlam => "震地",
        GameCatalog.FireModeMedic => "医疗",
        GameCatalog.FireModeGravity => "牵引",
        GameCatalog.FireModeFlare => "标记",
        _ => ElementTag,
    };

    public string StatsSummary
    {
        get
        {
            var elemSuffix = string.IsNullOrEmpty(ElementTag) ? "" : $" · {ElementTag}";
            if (IsMelee)
            {
                var style = AttackStyle switch
                {
                    MeleeAttackStyle.MeleeStyleThrust => "突刺",
                    MeleeAttackStyle.MeleeStyleSlam => "震地",
                    _ => "挥砍",
                };
                var extra = CanDestroyBullets ? " · 消弹" : "";
                if (AttackStyle == MeleeAttackStyle.MeleeStyleSlam && SpecialValue > 0f)
                    extra += " · 眩晕";
                if (ChainRadius > 0f)
                    extra += " · 连锁";
                return $"近战{style} · 伤害 {Damage}{extra}{elemSuffix} · 耗蓝 {EnergyCost}";
            }

            var dmg = PelletCount > 1 ? $"伤害 {Damage}×{PelletCount}" : $"伤害 {Damage}";
            var rangedExtra = FireMode switch
            {
                GameCatalog.FireModeCharge => " · 蓄力",
                GameCatalog.FireModeBeam => " · 穿透光束",
                GameCatalog.FireModeSpray => " · 扇形喷射",
                GameCatalog.FireModeBoomerang => " · 回旋穿透",
                GameCatalog.FireModeMine => " · 感应地雷",
                GameCatalog.FireModeMedic => " · 治疗队友",
                GameCatalog.FireModeGravity => " · 引力聚怪",
                GameCatalog.FireModeFlare => " · 暴击标记",
                _ => BounceCount > 0
                    ? $" · 反弹{BounceCount}"
                    : HomingTurnRateDeg > 0f
                        ? " · 追踪"
                        : SplashRadius > 0f && PierceCount > 1
                            ? $" · 穿透{PierceCount}"
                            : SplashRadius > 0f
                                ? " · 范围爆炸"
                                : PierceCount > 1
                                    ? $" · 穿透{PierceCount}"
                                    : "",
            };
            return $"{dmg}{rangedExtra}{elemSuffix} · 耗蓝 {EnergyCost}";
        }
    }
}

/// <summary>弹道视觉、碰撞与运动配置（由 Luban TbProjectileConfig 驱动）。</summary>
public sealed record ProjectileCatalogEntry(
    uint Id,
    string CodeName,
    float ColliderRadius,
    float Speed,
    float Range,
    float VisualRadiusPx,
    string CoreColorHex,
    string GlowColorHex,
    bool Elongated,
    float LengthScale,
    bool IsExplosiveVfx);

/// <summary>角色 Lv6 专属被动天赋配置（由 Luban TbPassiveConfig 驱动）。</summary>
public sealed record PassiveCatalogEntry(
    uint Id,
    string CodeName,
    string DisplayName,
    string Description,
    IReadOnlyDictionary<PassiveStatType, int> Stats);

/// <summary>精灵图集配置（由 Luban TbSpriteConfig 驱动）。</summary>
public sealed record SpriteCatalogEntry(
    string Key,
    string TexturePath,
    int HFrames,
    int VFrames,
    string TintHex);

/// <summary>角色主动技能配置（由 Luban TbSkillConfig 驱动）。</summary>
public sealed record SkillCatalogEntry(
    uint Id,
    string CodeName,
    string DisplayName,
    string HudShortName,
    string PopupText,
    float CooldownSec,
    int EnergyCost,
    float DurationSec,
    float InvulnSec,
    float DashDistance,
    int DashSteps,
    float AoeRadius,
    int BaseDamage,
    int HealHp,
    int HealShield,
    float DamageReduction,
    float DashTrailDurationSec,
    float VfxRingRadiusPx,
    string VfxColorHex);

/// <summary>敌人与 Boss 配置（由 Luban TbEnemyConfig 驱动）。</summary>
public sealed record EnemyCatalogEntry(
    uint Id,
    bool IsBoss,
    string DisplayName,
    string EntityName,
    int MaxHp = 1,
    float Speed = 1f,
    int Damage = 1,
    uint ProjectileId = 0u,
    IReadOnlyDictionary<EnemyStatType, int>? SpecialStats = null);

/// <summary>物品单条效果条目（纯 C#）。</summary>
public readonly record struct ItemEffectEntry(ItemEffectType Type, int Value);

/// <summary>拾取物 / 消耗品 / 资源球配置（由 Luban TbItemConfig 驱动）。</summary>
public sealed record ItemCatalogEntry(
    uint Id,
    string CodeName,
    string DisplayName,
    string Description,
    string EntityName,
    bool AutoMagnet,
    int ShopPrice,
    IReadOnlyList<ItemEffectEntry> Effects)
{
    public bool HasEffect(ItemEffectType type)
    {
        for (var i = 0; i < Effects.Count; i++)
        {
            if (Effects[i].Type == type)
                return true;
        }
        return false;
    }

    public int GetEffectValue(ItemEffectType type)
    {
        for (var i = 0; i < Effects.Count; i++)
        {
            if (Effects[i].Type == type)
                return Effects[i].Value;
        }
        return 0;
    }
}

/// <summary>可破坏物 / 矿石配置（由 Luban TbDestructibleConfig 驱动）。</summary>
public sealed record DestructibleCatalogEntry(
    uint Id,
    string CodeName,
    string DisplayName,
    int MaxHp,
    float ColliderRadius,
    uint DropItemId,
    uint ShatterDropItemId,
    string PrimaryColorHex,
    string HighlightColorHex);

/// <summary>服务端运行时热更参数（对齐 GET /api/v1/catalog runtime_params）。</summary>
public sealed record CatalogRuntimeParams(
    int MinPlayers = 2,
    double CoinMultiplier = 1.0);

/// <summary>服务端下发的角色数值覆盖项（仅非空有效字段覆盖 Luban 基线，保留客户端视觉配置）。</summary>
public sealed record CharacterCatalogOverride(
    uint Id,
    string? CodeName = null,
    string? DisplayName = null,
    bool? InitiallyOwned = null,
    uint? DefaultWeaponId = null,
    int? BaseHp = null,
    int? BaseShield = null,
    int? BaseEnergy = null,
    float? Speed = null,
    float? ColliderRadius = null,
    uint? SkillId = null,
    string? SkillName = null,
    int? UnlockCost = null,
    float? ShieldRegenDelay = null,
    float? ShieldRegenInterval = null,
    int? ShieldRegenAmount = null,
    bool? ShieldOverflowProtection = null,
    string? Description = null,
    float? BaseCrit = null,
    int? PassiveId = null,
    string? PassiveName = null,
    string? PassiveDescription = null);

/// <summary>服务端下发的武器数值覆盖项（仅非空有效字段覆盖 Luban 基线，保留客户端视觉配置）。</summary>
public sealed record WeaponCatalogOverride(
    uint Id,
    string? CodeName = null,
    string? DisplayName = null,
    string? Description = null,
    int? Rarity = null,
    int? ShopPrice = null,
    float? CooldownSec = null,
    int? Damage = null,
    float? ProjectileSpeed = null,
    float? Range = null,
    int? PelletCount = null,
    float? SpreadDeg = null,
    int? PierceCount = null,
    float? SplashRadius = null,
    int? EnergyCost = null,
    int? Category = null,
    float? InaccuracyDeg = null,
    float? CritRate = null,
    int? BounceCount = null,
    bool? CanDestroyBullets = null,
    float? MeleeArcDeg = null,
    float? MeleeHalfWidth = null,
    float? LungeDistance = null,
    float? KnockbackForce = null,
    float? ChainRadius = null,
    float? HomingTurnRateDeg = null,
    float? ChargeMaxSec = null,
    int? ElementType = null,
    float? SpecialValue = null);

/// <summary>服务端 /api/v1/catalog 热更覆盖补丁。</summary>
public sealed record RemoteCatalogPatch(
    ulong ConfigVersion,
    CatalogRuntimeParams? RuntimeParams = null,
    int? MaxCharacterLevel = null,
    int? HpPerLevel = null,
    float? DamageBonusPerLevel = null,
    int? UpgradeCostPerLevel = null,
    IReadOnlyList<CharacterCatalogOverride>? Characters = null,
    IReadOnlyList<WeaponCatalogOverride>? Weapons = null,
    string? ETag = null,
    IReadOnlyList<int>? UpgradeCosts = null,
    int? Lv2HpBonus = null,
    int? Lv3ShieldBonus = null,
    int? Lv4EnergyBonus = null,
    float? Lv5SkillCooldownScale = null,
    float? Lv7DamageBonus = null,
    float? Lv7CritBonus = null);

/// <summary>
/// 客户端玩法数据目录（纯 C#，以 Luban 数据表为唯一真源，不保留硬编码业务兜底）。
/// 运行时由 <see cref="SepCore.Procedure.ProcedureLaunch"/> 调用 <see cref="ApplyTables"/> 装配；
/// 服务端热更数值经 <see cref="ApplyRemoteOverrides"/> 覆盖至内存态，并可随时通过 <see cref="ResetRemoteOverrides"/> 安全回退至 Luban 基线。
/// 单元测试由测试程序集初始化器加载导出的 <c>DataTable/*.tres</c> 或显式注入测试表。
/// </summary>
public static class GameCatalog
{
    // 实体/状态协议逻辑识别键（仅用于按协议 ID 分发查表，数值均在 Luban 表中）。
    public const uint PickupConfigHealth = 1u;
    public const uint PickupConfigSmallHealth = 1u;
    public const uint PickupConfigLargeHealth = 2u;
    public const uint PickupConfigSmallEnergy = 3u;
    public const uint PickupConfigLargeEnergy = 4u;
    public const uint PickupConfigRestorePotion = 5u;
    public const uint PickupConfigSmallGold = 11u;
    public const uint PickupConfigLargeGold = 12u;
    public const uint PickupConfigEnergyOrb = 13u;
    public const uint PickupConfigRewardChest = 31u;
    public const uint PickupConfigWeaponChest = 32u;
    public const uint DestructibleConfigGoldOre = 201u;
    public const uint DestructibleConfigEnergyOre = 202u;
    public const uint DestructibleConfigVoidCrystal = 203u;
    public const uint DestructibleConfigColossusBoulder = 204u;

    public const uint EnemyConfigLinkTotem = 9u;
    public const uint BossConfigTwinFlame = 103u;
    public const uint BossConfigTwinFrost = 104u;
    public const uint BossConfigColossus = 105u;
    public const uint BossConfigVoidHive = 106u;

    public const int WeaponCategoryRanged = 0;
    public const int WeaponCategoryMelee = 1;
    public const int FireModeSingle = 0;
    public const int FireModeSpread = 1;
    public const int FireModeBurst = 2;
    public const int FireModeAoe = 3;
    public const int FireModeBounce = 4;
    public const int FireModeMeleeSlash = 5;
    public const int FireModeMeleeThrust = 6;
    public const int FireModeCharge = 7;
    public const int FireModeBeam = 8;
    public const int FireModeSpray = 9;
    public const int FireModeBoomerang = 10;
    public const int FireModeMine = 11;
    public const int FireModeMeleeSlam = 12;
    public const int FireModeMedic = 13;
    public const int FireModeGravity = 14;
    public const int FireModeFlare = 15;

    public const uint StatusFlagInvulnerable = 1u;
    public const uint StatusFlagShield = 2u;
    /// <summary>圣光阵攻速/增伤增益位（与 StatusFlagDamageBuff 同值，保留旧名兼容）。</summary>
    public const uint StatusFlagHasteBuff = 4u;
    public const uint StatusFlagDamageBuff = 4u;
    public const uint StatusFlagBossPhase2 = 8u;
    public const uint StatusFlagElite = 16u;
    /// <summary>暗影残像移速/暴击增益位。</summary>
    public const uint StatusFlagShadowBoost = 32u;

    public const uint MarkFlagWeaknessBeacon = 1u;
    public const uint MarkFlagShadowRift = 2u;
    /// <summary>信号枪暴击标记位（MarkMask bit2 = 4）。</summary>
    public const uint MarkFlagFlareCrit = 4u;

    public static string FormatElementTag(int elementType)
    {
        if (elementType <= 0)
            return "";
        var mask = (uint)elementType;
        var hasBurn = (mask & (uint)ElementStatusFlag.ElementStatusBurn) != 0u;
        var hasFreeze = (mask & (uint)ElementStatusFlag.ElementStatusFreeze) != 0u;
        var hasShock = (mask & (uint)ElementStatusFlag.ElementStatusShock) != 0u;
        var hasPoison = (mask & (uint)ElementStatusFlag.ElementStatusPoison) != 0u;

        var count = (hasBurn ? 1 : 0) + (hasFreeze ? 1 : 0) + (hasShock ? 1 : 0) + (hasPoison ? 1 : 0);
        if (count == 0)
            return "";
        if (count == 1)
        {
            if (hasBurn) return "灼烧";
            if (hasFreeze) return "冰冻";
            if (hasShock) return "感电";
            return "中毒";
        }

        var parts = new List<string>(count);
        if (hasBurn) parts.Add("火");
        if (hasFreeze) parts.Add("冰");
        if (hasShock) parts.Add("雷");
        if (hasPoison) parts.Add("毒");
        return string.Join("/", parts);
    }

    public static string FormatElementSynergyHint(int elementType)
    {
        if (elementType <= 0)
            return "";

        var mask = (uint)elementType;
        const uint burn = (uint)ElementStatusFlag.ElementStatusBurn;
        const uint freeze = (uint)ElementStatusFlag.ElementStatusFreeze;
        const uint shock = (uint)ElementStatusFlag.ElementStatusShock;
        const uint poison = (uint)ElementStatusFlag.ElementStatusPoison;

        if ((mask & (burn | freeze | shock)) == (burn | freeze | shock))
            return "三色轮射：自带火/冰/雷法球，单人即可触发【碎冰破甲】与【雷火过载】";

        return mask switch
        {
            burn => "元素联动：火+冰=碎冰破甲 · 火+毒=爆燃传染 · 火+雷=过载眩晕",
            freeze => "元素联动：冰+火/雷 触发【超导碎冰】范围破甲易伤",
            shock => "元素联动：雷+冰 触发【超导碎冰】破甲 · 雷+火 触发【雷火过载】眩晕",
            poison => "元素联动：毒+火 触发【剧毒爆燃】引爆并传染周围敌军",
            _ => "元素联动：命中异色元素异常目标可触发跨元素剧变爆发",
        };
    }

    /// <summary>刺客暗影残像移速加成倍率（与服务端 ShadowBoost 1.2x 对齐）。</summary>
    public const float ShadowBoostMoveMultiplier = 1.2f;

    /// <summary>濒死倒地爬行移速倍率（与服务端 downedMoveSpeedMult = 0.35 对齐）。</summary>
    public const float DownedMoveSpeedMultiplier = 0.35f;

    /// <summary>玩家受寒霜减速时的移速倍率（与服务端 twinPlayerFreezeSpeedMult = 0.75 对齐）。</summary>
    public const float PlayerFreezeMoveSpeedMultiplier = 0.75f;

    /// <summary>团队救援交互半径（世界单位，与服务端 reviveRadius = 2.0 对齐）。</summary>
    public const float ReviveRadiusTiles = 2.0f;

    /// <summary>游侠弱点信标最大累计层数（与服务端 8 层引爆对齐）。</summary>
    public const uint WeaknessBeaconMaxStacks = 8u;

    /// <summary>弱点信标 × 暗影裂隙双标记处决连锁引爆层数（与服务端 5 击引爆对齐）。</summary>
    public const uint WeaknessBeaconChainMaxStacks = 5u;

    private sealed record CatalogState<T>(
        IReadOnlyList<T> List,
        Dictionary<uint, T> ById);

    private sealed record RemoteMetaState(
        ulong ConfigVersion,
        string? ETag,
        bool HasOverrides,
        CatalogRuntimeParams RuntimeParams,
        int? MaxCharacterLevel,
        int? HpPerLevel,
        float? DamageBonusPerLevel,
        int? UpgradeCostPerLevel,
        IReadOnlyList<int>? UpgradeCosts,
        int? Lv2HpBonus,
        int? Lv3ShieldBonus,
        int? Lv4EnergyBonus,
        float? Lv5SkillCooldownScale,
        float? Lv7DamageBonus,
        float? Lv7CritBonus);

    private static readonly RemoteMetaState EmptyRemoteMeta = new(
        ConfigVersion: 0,
        ETag: null,
        HasOverrides: false,
        RuntimeParams: new CatalogRuntimeParams(MinPlayers: 2, CoinMultiplier: 1.0),
        MaxCharacterLevel: null,
        HpPerLevel: null,
        DamageBonusPerLevel: null,
        UpgradeCostPerLevel: null,
        UpgradeCosts: null,
        Lv2HpBonus: null,
        Lv3ShieldBonus: null,
        Lv4EnergyBonus: null,
        Lv5SkillCooldownScale: null,
        Lv7DamageBonus: null,
        Lv7CritBonus: null);

    /// <summary>敌人特殊属性整型定点缩放倍率（距离/倍率/比例/角度/时长统一 ×1000）。</summary>
    public const float EnemyStatFixedScale = 1000f;

    private static readonly object _syncLock = new();
    private static GlobalConfig? _globalConfig;
    private static CatalogState<CharacterCatalogEntry>? _baseCharacterState;
    private static CatalogState<CharacterCatalogEntry>? _characterState;
    private static CatalogState<ProjectileCatalogEntry>? _projectileState;
    private static CatalogState<SpriteCatalogEntry>? _spriteState;
    private static Dictionary<string, SpriteCatalogEntry>? _spritesByKey;
    private static CatalogState<WeaponCatalogEntry>? _baseWeaponState;
    private static CatalogState<WeaponCatalogEntry>? _weaponState;
    private static CatalogState<SkillCatalogEntry>? _skillState;
    private static CatalogState<PassiveCatalogEntry>? _passiveState;
    private static CatalogState<EnemyCatalogEntry>? _enemyState;
    private static CatalogState<ItemCatalogEntry>? _itemState;
    private static CatalogState<DestructibleCatalogEntry>? _destructibleState;
    private static RemoteMetaState _remoteMeta = EmptyRemoteMeta;

    /// <summary>当前生效的服务端热更配置版本号（0 表示尚未同步远端，使用本地 Luban 基线）。</summary>
    public static ulong CurrentConfigVersion => Volatile.Read(ref _remoteMeta).ConfigVersion;

    /// <summary>当前缓存的目录 ETag（如 <c>"v3"</c>，用于 If-None-Match 条件请求）。</summary>
    public static string? CurrentETag => Volatile.Read(ref _remoteMeta).ETag;

    /// <summary>当前是否已应用服务端热更覆盖层。</summary>
    public static bool HasRemoteOverrides => Volatile.Read(ref _remoteMeta).HasOverrides;

    /// <summary>当前生效的服务端运行时参数（min_players / coin_multiplier）。</summary>
    public static CatalogRuntimeParams RuntimeParams => Volatile.Read(ref _remoteMeta).RuntimeParams;

    /// <summary>服务端热更目录应用成功后触发（参数为最新 ConfigVersion）。</summary>
    public static event Action<ulong>? RemoteCatalogUpdated;

    /// <summary>是否已完成全部核心 Luban 业务表装配。</summary>
    public static bool IsLoaded =>
        Volatile.Read(ref _globalConfig) != null
        && Volatile.Read(ref _characterState) != null
        && Volatile.Read(ref _projectileState) != null
        && Volatile.Read(ref _spriteState) != null
        && Volatile.Read(ref _weaponState) != null
        && Volatile.Read(ref _skillState) != null
        && Volatile.Read(ref _passiveState) != null
        && Volatile.Read(ref _enemyState) != null
        && Volatile.Read(ref _itemState) != null
        && Volatile.Read(ref _destructibleState) != null;

    /// <summary>权威全局数值配置（来自 Luban TbGlobalConfig）。</summary>
    public static GlobalConfig Global =>
        Volatile.Read(ref _globalConfig)
        ?? throw new InvalidOperationException("GameCatalog 尚未加载 Luban TbGlobalConfig，请先执行 ApplyTables。");

    public static int MaxCharacterLevel => Volatile.Read(ref _remoteMeta).MaxCharacterLevel ?? Global.MaxCharacterLevel;
    public static int HpPerLevel => Volatile.Read(ref _remoteMeta).HpPerLevel ?? Global.HpPerCharacterLevel;
    public static float DamageBonusPerLevel => Volatile.Read(ref _remoteMeta).DamageBonusPerLevel ?? Global.DamageBonusPerLevel;
    public static int UpgradeCostPerLevel => Volatile.Read(ref _remoteMeta).UpgradeCostPerLevel ?? Global.UpgradeCostPerLevel;
    public static int Lv2HpBonus => Volatile.Read(ref _remoteMeta).Lv2HpBonus ?? Global.Lv2HpBonus;
    public static int Lv3ShieldBonus => Volatile.Read(ref _remoteMeta).Lv3ShieldBonus ?? Global.Lv3ShieldBonus;
    public static int Lv4EnergyBonus => Volatile.Read(ref _remoteMeta).Lv4EnergyBonus ?? Global.Lv4EnergyBonus;
    public static float Lv5SkillCooldownScale => Volatile.Read(ref _remoteMeta).Lv5SkillCooldownScale ?? Global.Lv5SkillCooldownScale;
    public static float Lv7DamageBonus => Volatile.Read(ref _remoteMeta).Lv7DamageBonus ?? Global.Lv7DamageBonus;
    public static float Lv7CritBonus => Volatile.Read(ref _remoteMeta).Lv7CritBonus ?? Global.Lv7CritBonus;
    public static uint DefaultCharacterId => (uint)Global.DefaultCharacterId;
    public static uint DefaultWeaponId => (uint)Global.DefaultWeaponId;
    public static uint DefaultSkillId => (uint)Global.DefaultSkillId;
    public static uint PickupConfigWeaponBase => (uint)Global.PickupWeaponConfigBase;

    public static IReadOnlyList<CharacterCatalogEntry> Characters => RequireState(_characterState, "TbCharacterStatsConfig").List;
    public static IReadOnlyList<ProjectileCatalogEntry> Projectiles => RequireState(_projectileState, "TbProjectileConfig").List;
    public static IReadOnlyList<SpriteCatalogEntry> Sprites => RequireState(_spriteState, "TbSpriteConfig").List;
    public static IReadOnlyList<WeaponCatalogEntry> Weapons => RequireState(_weaponState, "TbWeaponConfig").List;
    public static IReadOnlyList<SkillCatalogEntry> Skills => RequireState(_skillState, "TbSkillConfig").List;
    public static IReadOnlyList<PassiveCatalogEntry> Passives => RequireState(_passiveState, "TbPassiveConfig").List;
    public static IReadOnlyList<EnemyCatalogEntry> Enemies => RequireState(_enemyState, "TbEnemyConfig").List;
    public static IReadOnlyList<ItemCatalogEntry> Items => RequireState(_itemState, "TbItemConfig").List;
    public static IReadOnlyList<DestructibleCatalogEntry> Destructibles => RequireState(_destructibleState, "TbDestructibleConfig").List;

    /// <summary>一次性装配全部 P0+P1 Luban 数据表（缺表或空表立即抛异常，绝不静默回退）。</summary>
    public static void ApplyTables(Tables tables)
    {
        ArgumentNullException.ThrowIfNull(tables);

        ApplyGlobalTable(tables.TbGlobalConfig);
        if (ApplySpriteTable(tables.TbSpriteConfig) == 0)
            throw new InvalidOperationException("Luban TbSpriteConfig 为空或无有效记录。");
        if (ApplyProjectileTable(tables.TbProjectileConfig) == 0)
            throw new InvalidOperationException("Luban TbProjectileConfig 为空或无有效记录。");
        if (ApplySkillTable(tables.TbSkillConfig) == 0)
            throw new InvalidOperationException("Luban TbSkillConfig 为空或无有效记录。");
        if (ApplyPassiveTable(tables.TbPassiveConfig) == 0)
            throw new InvalidOperationException("Luban TbPassiveConfig 为空或无有效记录。");
        if (ApplyCharacterStatsTable(tables.TbCharacterStatsConfig) == 0)
            throw new InvalidOperationException("Luban TbCharacterStatsConfig 为空或无有效记录。");
        if (ApplyWeaponTable(tables.TbWeaponConfig) == 0)
            throw new InvalidOperationException("Luban TbWeaponConfig 为空或无有效记录。");
        if (ApplyEnemyTable(tables.TbEnemyConfig) == 0)
            throw new InvalidOperationException("Luban TbEnemyConfig 为空或无有效记录。");
        if (ApplyItemTable(tables.TbItemConfig) == 0)
            throw new InvalidOperationException("Luban TbItemConfig 为空或无有效记录。");
        if (ApplyDestructibleTable(tables.TbDestructibleConfig) == 0)
            throw new InvalidOperationException("Luban TbDestructibleConfig 为空或无有效记录。");

        lock (_syncLock)
        {
            Volatile.Write(ref _remoteMeta, EmptyRemoteMeta);
        }
    }

    public static void ApplyGlobalTable(TbGlobalConfig? table)
    {
        if (table?.Data == null)
            throw new InvalidOperationException("Luban TbGlobalConfig 缺失。");
        Volatile.Write(ref _globalConfig, table.Data);
    }

    /// <summary>
    /// 从 Luban <see cref="TbCharacterStatsConfig"/> 装配角色属性目录（纯 C#，可单元测试）。
    /// 自动按 Id 去重（后写入覆盖同 Id 前记录）、按 Id 升序排列并对异常数值做安全边界钳制；
    /// 当表为 null 或无有效记录时保留当前配置并返回 0。
    /// </summary>
    public static int ApplyCharacterStatsTable(TbCharacterStatsConfig? table)
    {
        if (table == null || table.DataList.Count == 0)
            return 0;

        var g = Volatile.Read(ref _globalConfig);
        var minSpeed = g != null && g.MinCharacterSpeed > 0f ? g.MinCharacterSpeed : 0.1f;
        var minRegenInterval = g != null && g.MinShieldRegenInterval > 0f ? g.MinShieldRegenInterval : 0.05f;
        var defaultRadius = g != null && g.DefaultPlayerColliderRadius > 0f ? g.DefaultPlayerColliderRadius : 0.15625f;

        var skillsState = Volatile.Read(ref _skillState);
        var passivesState = Volatile.Read(ref _passiveState);
        var spritesByKey = Volatile.Read(ref _spritesByKey);

        string ResolveSpritePath(uint charId, string? key, string fieldName)
        {
            if (string.IsNullOrWhiteSpace(key))
                return "";
            if (spritesByKey == null)
                return "";
            if (!spritesByKey.TryGetValue(key, out var sprite))
                throw new InvalidOperationException($"CharacterStatsConfig id={charId} 引用了不存在的 {fieldName}='{key}'。");
            return sprite.TexturePath;
        }

        var byId = new Dictionary<uint, CharacterCatalogEntry>(table.DataList.Count);
        foreach (var row in table.DataList)
        {
            if (row == null || row.Id <= 0)
                continue;

            var id = (uint)row.Id;
            var baseHp = Math.Max(1, row.BaseHp);
            var baseShield = Math.Max(0, row.BaseShield);
            var baseEnergy = Math.Max(0, row.BaseEnergy);
            var speed = float.IsFinite(row.Speed) && row.Speed > 0f ? row.Speed : minSpeed;
            var radius = float.IsFinite(row.ColliderRadius) && row.ColliderRadius > 0f ? row.ColliderRadius : defaultRadius;
            var shieldRegenDelay = float.IsFinite(row.ShieldRegenDelay) ? Math.Max(0f, row.ShieldRegenDelay) : 0f;
            var shieldRegenAmount = Math.Max(0, row.ShieldRegenAmount);
            var shieldRegenInterval = float.IsFinite(row.ShieldRegenInterval) ? Math.Max(0f, row.ShieldRegenInterval) : 0f;
            if (shieldRegenAmount > 0 && shieldRegenInterval < minRegenInterval)
                shieldRegenInterval = minRegenInterval;

            var skillId = (uint)Math.Max(0, row.SkillId);
            var skillName = skillId > 0 && skillsState != null && skillsState.ById.TryGetValue(skillId, out var sk)
                ? sk.DisplayName
                : "";
            var passiveId = Math.Max(0, row.PassiveId);
            string passiveName = "";
            string passiveDesc = "";
            if (passiveId > 0 && passivesState != null && passivesState.ById.TryGetValue((uint)passiveId, out var pv))
            {
                passiveName = pv.DisplayName;
                passiveDesc = pv.Description;
            }

            byId[id] = new CharacterCatalogEntry(
                Id: id,
                CodeName: row.CodeName,
                DisplayName: row.DisplayName,
                BaseHp: baseHp,
                Speed: speed,
                SkillId: skillId,
                SkillName: skillName,
                UnlockCost: Math.Max(0, row.UnlockCost),
                AccentColorHex: row.AccentColorHex,
                Description: row.Description,
                BaseShield: baseShield,
                BaseEnergy: baseEnergy,
                ShieldRegenDelay: shieldRegenDelay,
                ShieldRegenInterval: shieldRegenInterval,
                ShieldRegenAmount: shieldRegenAmount,
                ShieldOverflowProtection: row.ShieldOverflowProtection,
                InitiallyOwned: row.InitiallyOwned,
                DefaultWeaponId: (uint)Math.Max(1, row.DefaultWeaponId),
                ColliderRadius: radius,
                BaseCrit: float.IsFinite(row.BaseCrit) ? Math.Clamp(row.BaseCrit, 0f, 1f) : 0f,
                PassiveId: passiveId,
                PassiveName: passiveName,
                PassiveDescription: passiveDesc,
                EntityName: row.EntityName ?? "",
                PortraitSpriteKey: row.PortraitSpriteKey ?? "",
                PortraitTexturePath: ResolveSpritePath(id, row.PortraitSpriteKey, nameof(row.PortraitSpriteKey)));
        }

        if (byId.Count == 0)
            return 0;

        var sorted = new List<CharacterCatalogEntry>(byId.Values);
        sorted.Sort((a, b) => a.Id.CompareTo(b.Id));
        var state = new CatalogState<CharacterCatalogEntry>(sorted.AsReadOnly(), byId);
        lock (_syncLock)
        {
            Volatile.Write(ref _baseCharacterState, state);
            Volatile.Write(ref _characterState, state);
        }
        return sorted.Count;
    }

    public static int ApplySpriteTable(TbSpriteConfig? table)
    {
        if (table == null || table.DataList.Count == 0)
            return 0;

        var byKey = new Dictionary<string, SpriteCatalogEntry>(table.DataList.Count, StringComparer.Ordinal);
        var byId = new Dictionary<uint, SpriteCatalogEntry>(table.DataList.Count);
        var list = new List<SpriteCatalogEntry>(table.DataList.Count);
        uint idx = 1;
        foreach (var row in table.DataList)
        {
            if (row == null || string.IsNullOrWhiteSpace(row.Key))
                continue;

            var rawPath = row.TexturePath?.Trim() ?? "";
            var texPath = string.IsNullOrEmpty(rawPath) || rawPath.StartsWith("res://", StringComparison.Ordinal)
                ? rawPath
                : $"res://Textures/{rawPath.TrimStart('/')}";

            var entry = new SpriteCatalogEntry(
                Key: row.Key,
                TexturePath: texPath,
                HFrames: Math.Max(1, row.HFrames),
                VFrames: Math.Max(1, row.VFrames),
                TintHex: string.IsNullOrWhiteSpace(row.TintHex) ? "ffffff" : row.TintHex);
            byKey[row.Key] = entry;
            byId[idx++] = entry;
            list.Add(entry);
        }

        if (list.Count == 0)
            return 0;

        Volatile.Write(ref _spritesByKey, byKey);
        Volatile.Write(ref _spriteState, new CatalogState<SpriteCatalogEntry>(list.AsReadOnly(), byId));
        return list.Count;
    }

    public static int ApplyProjectileTable(TbProjectileConfig? table)
    {
        if (table == null || table.DataList.Count == 0)
            return 0;

        var byId = new Dictionary<uint, ProjectileCatalogEntry>(table.DataList.Count);
        foreach (var row in table.DataList)
        {
            if (row == null || row.Id <= 0)
                continue;
            var id = (uint)row.Id;
            byId[id] = new ProjectileCatalogEntry(
                Id: id,
                CodeName: row.CodeName,
                ColliderRadius: row.ColliderRadius,
                Speed: row.Speed,
                Range: row.Range,
                VisualRadiusPx: row.VisualRadiusPx,
                CoreColorHex: row.CoreColorHex,
                GlowColorHex: row.GlowColorHex,
                Elongated: row.Elongated,
                LengthScale: row.LengthScale,
                IsExplosiveVfx: row.IsExplosiveVfx);
        }

        if (byId.Count == 0)
            return 0;

        var sorted = new List<ProjectileCatalogEntry>(byId.Values);
        sorted.Sort((a, b) => a.Id.CompareTo(b.Id));
        Volatile.Write(ref _projectileState, new CatalogState<ProjectileCatalogEntry>(sorted.AsReadOnly(), byId));
        return sorted.Count;
    }

    public static int ApplyWeaponTable(TbWeaponConfig? table)
    {
        if (table == null || table.DataList.Count == 0)
            return 0;

        var projState = Volatile.Read(ref _projectileState);
        var byId = new Dictionary<uint, WeaponCatalogEntry>(table.DataList.Count);
        foreach (var row in table.DataList)
        {
            if (row == null || row.Id <= 0)
                continue;
            var id = (uint)row.Id;
            var isMelee = row.Category == WeaponCategoryMelee;
            var projId = isMelee ? (uint)Math.Max(0, row.ProjectileConfigId) : (uint)Math.Max(1, row.ProjectileConfigId);
            ProjectileCatalogEntry? proj = null;
            if (projId > 0 && projState != null && projState.ById.TryGetValue(projId, out var matchedProj))
                proj = matchedProj;

            byId[id] = new WeaponCatalogEntry(
                Id: id,
                CodeName: row.CodeName,
                DisplayName: row.DisplayName,
                Description: row.Description,
                ProjectileRadius: proj?.VisualRadiusPx ?? 4.2f,
                CoreColorHex: proj?.CoreColorHex ?? "fff2a6",
                GlowColorHex: proj?.GlowColorHex ?? "f7b731",
                Elongated: proj?.Elongated ?? true,
                LengthScale: proj?.LengthScale ?? 3.2f,
                PierceCount: Math.Max(1, row.PierceCount),
                SplashRadius: Math.Max(0f, row.SplashRadius),
                EnergyCost: Math.Max(0, row.EnergyCost),
                Damage: Math.Max(1, row.Damage),
                PelletCount: isMelee ? Math.Max(0, row.PelletCount) : Math.Max(1, row.PelletCount),
                ShortName: row.ShortName,
                FireMode: row.FireMode,
                Rarity: row.Rarity,
                ShopPrice: Math.Max(0, row.ShopPrice),
                CooldownSec: row.CooldownSec,
                ProjectileSpeed: row.ProjectileSpeed,
                Range: row.Range,
                SpreadDeg: row.SpreadDeg,
                ProjectileConfigId: projId,
                VisualBarrelLengthPx: row.VisualBarrelLengthPx,
                VisualMuzzleOffsetPx: row.VisualMuzzleOffsetPx,
                Category: row.Category,
                InaccuracyDeg: Math.Max(0f, row.InaccuracyDeg),
                CritRate: float.IsFinite(row.CritRate) ? Math.Clamp(row.CritRate, 0f, 1f) : 0f,
                BounceCount: Math.Max(0, row.BounceCount),
                CanDestroyBullets: row.CanDestroyBullets,
                MeleeArcDeg: Math.Max(0f, row.MeleeArcDeg),
                MeleeHalfWidth: Math.Max(0f, row.MeleeHalfWidth),
                LungeDistance: Math.Max(0f, row.LungeDistance),
                KnockbackForce: Math.Max(0f, row.KnockbackForce),
                ChainRadius: Math.Max(0f, row.ChainRadius),
                HomingTurnRateDeg: Math.Max(0f, row.HomingTurnRateDeg),
                ChargeMaxSec: float.IsFinite(row.ChargeMaxSec) ? Math.Max(0f, row.ChargeMaxSec) : 0f,
                ElementType: Math.Max(0, row.ElementType),
                SpecialValue: float.IsFinite(row.SpecialValue) ? Math.Max(0f, row.SpecialValue) : 0f);
        }

        if (byId.Count == 0)
            return 0;

        var sorted = new List<WeaponCatalogEntry>(byId.Values);
        sorted.Sort((a, b) => a.Id.CompareTo(b.Id));
        var state = new CatalogState<WeaponCatalogEntry>(sorted.AsReadOnly(), byId);
        lock (_syncLock)
        {
            Volatile.Write(ref _baseWeaponState, state);
            Volatile.Write(ref _weaponState, state);
        }
        return sorted.Count;
    }

    public static int ApplyPassiveTable(TbPassiveConfig? table)
    {
        if (table == null || table.DataList.Count == 0)
            return 0;

        var byId = new Dictionary<uint, PassiveCatalogEntry>(table.DataList.Count);
        foreach (var row in table.DataList)
        {
            if (row == null || row.Id <= 0)
                continue;
            var id = (uint)row.Id;
            var stats = row.Stats != null
                ? new Dictionary<PassiveStatType, int>(row.Stats)
                : new Dictionary<PassiveStatType, int>();
            byId[id] = new PassiveCatalogEntry(
                Id: id,
                CodeName: row.CodeName,
                DisplayName: row.DisplayName,
                Description: row.Description,
                Stats: stats);
        }

        if (byId.Count == 0)
            return 0;

        var sorted = new List<PassiveCatalogEntry>(byId.Values);
        sorted.Sort((a, b) => a.Id.CompareTo(b.Id));
        Volatile.Write(ref _passiveState, new CatalogState<PassiveCatalogEntry>(sorted.AsReadOnly(), byId));
        return sorted.Count;
    }

    public static int ApplySkillTable(TbSkillConfig? table)
    {
        if (table == null || table.DataList.Count == 0)
            return 0;

        var byId = new Dictionary<uint, SkillCatalogEntry>(table.DataList.Count);
        foreach (var row in table.DataList)
        {
            if (row == null || row.Id <= 0)
                continue;
            var id = (uint)row.Id;
            byId[id] = new SkillCatalogEntry(
                Id: id,
                CodeName: row.CodeName,
                DisplayName: row.DisplayName,
                HudShortName: row.HudShortName,
                PopupText: row.PopupText,
                CooldownSec: row.CooldownSec,
                EnergyCost: row.EnergyCost,
                DurationSec: row.DurationSec,
                InvulnSec: row.InvulnSec,
                DashDistance: row.DashDistance,
                DashSteps: row.DashSteps,
                AoeRadius: row.AoeRadius,
                BaseDamage: row.BaseDamage,
                HealHp: row.HealHp,
                HealShield: row.HealShield,
                DamageReduction: row.DamageReduction,
                DashTrailDurationSec: row.DashTrailDurationSec,
                VfxRingRadiusPx: row.VfxRingRadiusPx,
                VfxColorHex: row.VfxColorHex);
        }

        if (byId.Count == 0)
            return 0;

        var sorted = new List<SkillCatalogEntry>(byId.Values);
        sorted.Sort((a, b) => a.Id.CompareTo(b.Id));
        Volatile.Write(ref _skillState, new CatalogState<SkillCatalogEntry>(sorted.AsReadOnly(), byId));
        return sorted.Count;
    }

    public static int ApplyEnemyTable(TbEnemyConfig? table)
    {
        if (table == null || table.DataList.Count == 0)
            return 0;

        var byId = new Dictionary<uint, EnemyCatalogEntry>(table.DataList.Count);
        foreach (var row in table.DataList)
        {
            if (row == null || row.Id <= 0)
                continue;
            if (string.IsNullOrWhiteSpace(row.EntityName))
                throw new InvalidOperationException($"EnemyConfig id={row.Id} 缺少 entityName 配置。");

            var stats = row.SpecialStats != null
                ? new Dictionary<EnemyStatType, int>(row.SpecialStats)
                : new Dictionary<EnemyStatType, int>();
            var id = (uint)row.Id;
            byId[id] = new EnemyCatalogEntry(
                Id: id,
                IsBoss: row.IsBoss,
                DisplayName: row.DisplayName,
                EntityName: row.EntityName,
                MaxHp: row.MaxHp,
                Speed: row.Speed,
                Damage: row.Damage,
                ProjectileId: (uint)Math.Max(0, row.ProjectileId),
                SpecialStats: stats);
        }

        if (byId.Count == 0)
            return 0;

        var sorted = new List<EnemyCatalogEntry>(byId.Values);
        sorted.Sort((a, b) => a.Id.CompareTo(b.Id));
        Volatile.Write(ref _enemyState, new CatalogState<EnemyCatalogEntry>(sorted.AsReadOnly(), byId));
        return sorted.Count;
    }

    public static int ApplyItemTable(TbItemConfig? table)
    {
        if (table == null || table.DataList.Count == 0)
            return 0;

        var byId = new Dictionary<uint, ItemCatalogEntry>(table.DataList.Count);
        foreach (var row in table.DataList)
        {
            if (row == null || row.Id <= 0)
                continue;
            if (string.IsNullOrWhiteSpace(row.EntityName))
                throw new InvalidOperationException($"ItemConfig id={row.Id} 缺少 entityName 配置。");

            var effects = new List<ItemEffectEntry>(row.Effects?.Count ?? 0);
            if (row.Effects != null)
            {
                for (var i = 0; i < row.Effects.Count; i++)
                {
                    var ef = row.Effects[i];
                    if (ef != null)
                        effects.Add(new ItemEffectEntry(ef.Type, ef.Value));
                }
            }

            var id = (uint)row.Id;
            byId[id] = new ItemCatalogEntry(
                Id: id,
                CodeName: row.CodeName,
                DisplayName: row.DisplayName,
                Description: row.Description,
                EntityName: row.EntityName,
                AutoMagnet: row.AutoMagnet,
                ShopPrice: row.ShopPrice,
                Effects: effects.AsReadOnly());
        }

        if (byId.Count == 0)
            return 0;

        var sorted = new List<ItemCatalogEntry>(byId.Values);
        sorted.Sort((a, b) => a.Id.CompareTo(b.Id));
        Volatile.Write(ref _itemState, new CatalogState<ItemCatalogEntry>(sorted.AsReadOnly(), byId));
        return sorted.Count;
    }

    public static int ApplyDestructibleTable(TbDestructibleConfig? table)
    {
        if (table == null || table.DataList.Count == 0)
            return 0;

        var byId = new Dictionary<uint, DestructibleCatalogEntry>(table.DataList.Count);
        foreach (var row in table.DataList)
        {
            if (row == null || row.Id <= 0)
                continue;
            var id = (uint)row.Id;
            byId[id] = new DestructibleCatalogEntry(
                Id: id,
                CodeName: row.CodeName,
                DisplayName: row.DisplayName,
                MaxHp: row.MaxHp,
                ColliderRadius: row.ColliderRadius,
                DropItemId: (uint)Math.Max(0, row.DropItemId),
                ShatterDropItemId: (uint)Math.Max(0, row.ShatterDropItemId),
                PrimaryColorHex: row.PrimaryColorHex,
                HighlightColorHex: row.HighlightColorHex);
        }

        if (byId.Count == 0)
            return 0;

        var sorted = new List<DestructibleCatalogEntry>(byId.Values);
        sorted.Sort((a, b) => a.Id.CompareTo(b.Id));
        Volatile.Write(ref _destructibleState, new CatalogState<DestructibleCatalogEntry>(sorted.AsReadOnly(), byId));
        return sorted.Count;
    }

    /// <summary>
    /// 将服务端 <c>/api/v1/catalog</c> 返回的热更数值覆盖到内存目录（始终基于 Luban 基线合并，避免旧版本残留）。
    /// 客户端专属视觉字段（颜色、弹道特效、枪管偏移等）保留 Luban <c>.tres</c> 基线值。
    /// </summary>
    public static void ApplyRemoteOverrides(RemoteCatalogPatch patch)
    {
        ArgumentNullException.ThrowIfNull(patch);

        ulong appliedVersion;
        lock (_syncLock)
        {
            var baseChars = RequireState(_baseCharacterState, "TbCharacterStatsConfig");
            var baseWeapons = RequireState(_baseWeaponState, "TbWeaponConfig");
            var g = Volatile.Read(ref _globalConfig);
            var minSpeed = g != null && g.MinCharacterSpeed > 0f ? g.MinCharacterSpeed : 0.1f;
            var minRegenInterval = g != null && g.MinShieldRegenInterval > 0f ? g.MinShieldRegenInterval : 0.05f;

            var charById = new Dictionary<uint, CharacterCatalogEntry>(baseChars.ById);
            if (patch.Characters != null)
            {
                foreach (var ov in patch.Characters)
                {
                    if (ov == null || ov.Id == 0 || !charById.TryGetValue(ov.Id, out var cur))
                        continue;

                    var baseHp = ov.BaseHp is > 0 ? ov.BaseHp.Value : cur.BaseHp;
                    var baseShield = ov.BaseShield is >= 0 ? ov.BaseShield.Value : cur.BaseShield;
                    var baseEnergy = ov.BaseEnergy is >= 0 ? ov.BaseEnergy.Value : cur.BaseEnergy;
                    var speed = ov.Speed is float spd && float.IsFinite(spd) && spd > 0f
                        ? Math.Max(minSpeed, spd)
                        : cur.Speed;
                    var colliderRadius = ov.ColliderRadius is float rad && float.IsFinite(rad) && rad > 0f
                        ? rad
                        : cur.ColliderRadius;
                    var unlockCost = ov.UnlockCost is >= 0 ? ov.UnlockCost.Value : cur.UnlockCost;
                    var regenDelay = ov.ShieldRegenDelay is float delay && float.IsFinite(delay) && delay >= 0f
                        ? delay
                        : cur.ShieldRegenDelay;
                    var regenAmount = ov.ShieldRegenAmount is >= 0 ? ov.ShieldRegenAmount.Value : cur.ShieldRegenAmount;
                    var regenInterval = ov.ShieldRegenInterval is float interval && float.IsFinite(interval) && interval >= 0f
                        ? interval
                        : cur.ShieldRegenInterval;
                    if (regenAmount > 0 && regenInterval < minRegenInterval)
                        regenInterval = minRegenInterval;

                    charById[ov.Id] = cur with
                    {
                        CodeName = !string.IsNullOrWhiteSpace(ov.CodeName) ? ov.CodeName : cur.CodeName,
                        DisplayName = !string.IsNullOrWhiteSpace(ov.DisplayName) ? ov.DisplayName : cur.DisplayName,
                        InitiallyOwned = ov.InitiallyOwned ?? cur.InitiallyOwned,
                        DefaultWeaponId = ov.DefaultWeaponId is > 0 ? ov.DefaultWeaponId.Value : cur.DefaultWeaponId,
                        BaseHp = baseHp,
                        BaseShield = baseShield,
                        BaseEnergy = baseEnergy,
                        Speed = speed,
                        ColliderRadius = colliderRadius,
                        SkillId = ov.SkillId ?? cur.SkillId,
                        SkillName = !string.IsNullOrWhiteSpace(ov.SkillName) ? ov.SkillName : cur.SkillName,
                        UnlockCost = unlockCost,
                        ShieldRegenDelay = regenDelay,
                        ShieldRegenInterval = regenInterval,
                        ShieldRegenAmount = regenAmount,
                        ShieldOverflowProtection = ov.ShieldOverflowProtection ?? cur.ShieldOverflowProtection,
                        Description = !string.IsNullOrWhiteSpace(ov.Description) ? ov.Description : cur.Description,
                        BaseCrit = ov.BaseCrit is float bc && float.IsFinite(bc) && bc >= 0f && bc <= 1f ? bc : cur.BaseCrit,
                        PassiveId = ov.PassiveId is >= 0 ? ov.PassiveId.Value : cur.PassiveId,
                        PassiveName = !string.IsNullOrWhiteSpace(ov.PassiveName) ? ov.PassiveName : cur.PassiveName,
                        PassiveDescription = !string.IsNullOrWhiteSpace(ov.PassiveDescription) ? ov.PassiveDescription : cur.PassiveDescription,
                    };
                }
            }

            var weaponById = new Dictionary<uint, WeaponCatalogEntry>(baseWeapons.ById);
            if (patch.Weapons != null)
            {
                foreach (var ov in patch.Weapons)
                {
                    if (ov == null || ov.Id == 0 || !weaponById.TryGetValue(ov.Id, out var cur))
                        continue;

                    var nextCategory = ov.Category is WeaponCategoryRanged or WeaponCategoryMelee
                        ? ov.Category.Value
                        : cur.Category;
                    var nextIsMelee = nextCategory == WeaponCategoryMelee;

                    weaponById[ov.Id] = cur with
                    {
                        CodeName = !string.IsNullOrWhiteSpace(ov.CodeName) ? ov.CodeName : cur.CodeName,
                        DisplayName = !string.IsNullOrWhiteSpace(ov.DisplayName) ? ov.DisplayName : cur.DisplayName,
                        Description = !string.IsNullOrWhiteSpace(ov.Description) ? ov.Description : cur.Description,
                        Rarity = ov.Rarity is > 0 ? ov.Rarity.Value : cur.Rarity,
                        ShopPrice = ov.ShopPrice is >= 0 ? ov.ShopPrice.Value : cur.ShopPrice,
                        CooldownSec = ov.CooldownSec is float cd && float.IsFinite(cd) && cd > 0f ? cd : cur.CooldownSec,
                        Damage = ov.Damage is > 0 ? ov.Damage.Value : cur.Damage,
                        ProjectileSpeed = ov.ProjectileSpeed is float ps && float.IsFinite(ps) && (nextIsMelee || cur.FireMode == FireModeBeam ? ps >= 0f : ps > 0f) ? ps : cur.ProjectileSpeed,
                        Range = ov.Range is float rng && float.IsFinite(rng) && rng > 0f ? rng : cur.Range,
                        PelletCount = ov.PelletCount is int pc && (nextIsMelee ? pc >= 0 : pc > 0) ? pc : cur.PelletCount,
                        SpreadDeg = ov.SpreadDeg is float spr && float.IsFinite(spr) && spr >= 0f ? spr : cur.SpreadDeg,
                        PierceCount = ov.PierceCount is > 0 ? ov.PierceCount.Value : cur.PierceCount,
                        SplashRadius = ov.SplashRadius is float splash && float.IsFinite(splash) && splash >= 0f ? splash : cur.SplashRadius,
                        EnergyCost = ov.EnergyCost is >= 0 ? ov.EnergyCost.Value : cur.EnergyCost,
                        Category = nextCategory,
                        InaccuracyDeg = ov.InaccuracyDeg is float inacc && float.IsFinite(inacc) && inacc >= 0f && inacc <= 360f ? inacc : cur.InaccuracyDeg,
                        CritRate = ov.CritRate is float cr && float.IsFinite(cr) && cr >= 0f && cr <= 1f ? cr : cur.CritRate,
                        BounceCount = ov.BounceCount is >= 0 ? ov.BounceCount.Value : cur.BounceCount,
                        CanDestroyBullets = ov.CanDestroyBullets ?? cur.CanDestroyBullets,
                        MeleeArcDeg = ov.MeleeArcDeg is float arc && float.IsFinite(arc) && arc >= 0f && arc <= 360f ? arc : cur.MeleeArcDeg,
                        MeleeHalfWidth = ov.MeleeHalfWidth is float hw && float.IsFinite(hw) && hw >= 0f ? hw : cur.MeleeHalfWidth,
                        LungeDistance = ov.LungeDistance is float ld && float.IsFinite(ld) && ld >= 0f ? ld : cur.LungeDistance,
                        KnockbackForce = ov.KnockbackForce is float kb && float.IsFinite(kb) && kb >= 0f ? kb : cur.KnockbackForce,
                        ChainRadius = ov.ChainRadius is float ch && float.IsFinite(ch) && ch >= 0f ? ch : cur.ChainRadius,
                        HomingTurnRateDeg = ov.HomingTurnRateDeg is float ht && float.IsFinite(ht) && ht >= 0f ? ht : cur.HomingTurnRateDeg,
                        ChargeMaxSec = ov.ChargeMaxSec is float chgMax && float.IsFinite(chgMax) && chgMax >= 0f ? chgMax : cur.ChargeMaxSec,
                        ElementType = ov.ElementType is >= 0 ? ov.ElementType.Value : cur.ElementType,
                        SpecialValue = ov.SpecialValue is float sv && float.IsFinite(sv) && sv >= 0f ? sv : cur.SpecialValue,
                    };
                }
            }

            var sortedChars = new List<CharacterCatalogEntry>(charById.Values);
            sortedChars.Sort((a, b) => a.Id.CompareTo(b.Id));
            var sortedWeapons = new List<WeaponCatalogEntry>(weaponById.Values);
            sortedWeapons.Sort((a, b) => a.Id.CompareTo(b.Id));

            appliedVersion = patch.ConfigVersion > 0 ? patch.ConfigVersion : 1UL;
            var etag = !string.IsNullOrWhiteSpace(patch.ETag)
                ? patch.ETag.Trim()
                : $"\"v{appliedVersion}\"";
            var rtMinPlayers = patch.RuntimeParams is { MinPlayers: > 0 } ? patch.RuntimeParams.MinPlayers : 2;
            var rtCoinMult = patch.RuntimeParams is { CoinMultiplier: var cm } && double.IsFinite(cm) && cm > 0
                ? cm
                : 1.0;

            var nextMeta = new RemoteMetaState(
                ConfigVersion: appliedVersion,
                ETag: etag,
                HasOverrides: true,
                RuntimeParams: new CatalogRuntimeParams(rtMinPlayers, rtCoinMult),
                MaxCharacterLevel: patch.MaxCharacterLevel is > 0 ? patch.MaxCharacterLevel : null,
                HpPerLevel: patch.HpPerLevel is > 0 ? patch.HpPerLevel : null,
                DamageBonusPerLevel: patch.DamageBonusPerLevel is float dmgBonus && float.IsFinite(dmgBonus) && dmgBonus > 0f
                    ? dmgBonus
                    : null,
                UpgradeCostPerLevel: patch.UpgradeCostPerLevel is > 0 ? patch.UpgradeCostPerLevel : null,
                UpgradeCosts: patch.UpgradeCosts is { Count: > 0 } ? new List<int>(patch.UpgradeCosts).AsReadOnly() : null,
                Lv2HpBonus: patch.Lv2HpBonus is >= 0 ? patch.Lv2HpBonus : null,
                Lv3ShieldBonus: patch.Lv3ShieldBonus is >= 0 ? patch.Lv3ShieldBonus : null,
                Lv4EnergyBonus: patch.Lv4EnergyBonus is >= 0 ? patch.Lv4EnergyBonus : null,
                Lv5SkillCooldownScale: patch.Lv5SkillCooldownScale is float cdScale && float.IsFinite(cdScale) && cdScale > 0f && cdScale <= 1f
                    ? cdScale
                    : null,
                Lv7DamageBonus: patch.Lv7DamageBonus is float l7Dmg && float.IsFinite(l7Dmg) && l7Dmg >= 0f
                    ? l7Dmg
                    : null,
                Lv7CritBonus: patch.Lv7CritBonus is float l7Crit && float.IsFinite(l7Crit) && l7Crit >= 0f && l7Crit <= 1f
                    ? l7Crit
                    : null);

            Volatile.Write(ref _characterState, new CatalogState<CharacterCatalogEntry>(sortedChars.AsReadOnly(), charById));
            Volatile.Write(ref _weaponState, new CatalogState<WeaponCatalogEntry>(sortedWeapons.AsReadOnly(), weaponById));
            Volatile.Write(ref _remoteMeta, nextMeta);
        }

        RemoteCatalogUpdated?.Invoke(appliedVersion);
    }

    /// <summary>清除所有服务端热更覆盖，安全还原至本地 Luban <c>.tres</c> 基线默认值。</summary>
    public static void ResetRemoteOverrides()
    {
        lock (_syncLock)
        {
            var baseChars = Volatile.Read(ref _baseCharacterState);
            if (baseChars != null)
                Volatile.Write(ref _characterState, baseChars);

            var baseWeapons = Volatile.Read(ref _baseWeaponState);
            if (baseWeapons != null)
                Volatile.Write(ref _weaponState, baseWeapons);

            Volatile.Write(ref _remoteMeta, EmptyRemoteMeta);
        }
    }

    public static CharacterCatalogEntry GetCharacter(uint id)
    {
        var state = RequireState(_characterState, "TbCharacterStatsConfig");
        return state.ById.TryGetValue(id, out var entry) ? entry : state.List[0];
    }

    public static WeaponCatalogEntry GetWeapon(uint id)
    {
        var state = RequireState(_weaponState, "TbWeaponConfig");
        return state.ById.TryGetValue(id, out var entry) ? entry : state.List[0];
    }

    public static bool TryGetWeapon(uint id, out WeaponCatalogEntry entry)
    {
        var state = RequireState(_weaponState, "TbWeaponConfig");
        return state.ById.TryGetValue(id, out entry!);
    }

    public static bool TryGetWeaponByProjectileConfigId(uint projectileConfigId, out WeaponCatalogEntry entry)
    {
        var state = RequireState(_weaponState, "TbWeaponConfig");
        for (var i = 0; i < state.List.Count; i++)
        {
            if (state.List[i].ProjectileConfigId == projectileConfigId)
            {
                entry = state.List[i];
                return true;
            }
        }
        entry = default!;
        return false;
    }

    public static SpriteCatalogEntry GetSprite(string key)
    {
        var map = Volatile.Read(ref _spritesByKey)
            ?? throw new InvalidOperationException("GameCatalog 尚未加载 Luban TbSpriteConfig，请先执行 ApplyTables。");
        if (map.TryGetValue(key, out var entry))
            return entry;
        throw new KeyNotFoundException($"TbSpriteConfig 中不存在 key='{key}'。");
    }

    public static bool TryGetSprite(string key, out SpriteCatalogEntry entry)
    {
        var map = Volatile.Read(ref _spritesByKey)
            ?? throw new InvalidOperationException("GameCatalog 尚未加载 Luban TbSpriteConfig，请先执行 ApplyTables。");
        return map.TryGetValue(key, out entry!);
    }

    public static ProjectileCatalogEntry GetProjectile(uint id)
    {
        var state = RequireState(_projectileState, "TbProjectileConfig");
        return state.ById.TryGetValue(id, out var entry) ? entry : state.List[0];
    }

    public static bool TryGetProjectile(uint id, out ProjectileCatalogEntry entry)
    {
        var state = RequireState(_projectileState, "TbProjectileConfig");
        return state.ById.TryGetValue(id, out entry!);
    }

    public static PassiveCatalogEntry GetPassive(uint id)
    {
        var state = RequireState(_passiveState, "TbPassiveConfig");
        return state.ById.TryGetValue(id, out var entry) ? entry : state.List[0];
    }

    public static bool TryGetPassive(uint id, out PassiveCatalogEntry entry)
    {
        var state = RequireState(_passiveState, "TbPassiveConfig");
        return state.ById.TryGetValue(id, out entry!);
    }

    public static SkillCatalogEntry GetSkill(uint id)
    {
        var state = RequireState(_skillState, "TbSkillConfig");
        return state.ById.TryGetValue(id, out var entry) ? entry : state.List[0];
    }

    public static bool TryGetSkill(uint id, out SkillCatalogEntry entry)
    {
        var state = RequireState(_skillState, "TbSkillConfig");
        return state.ById.TryGetValue(id, out entry!);
    }

    public static EnemyCatalogEntry GetEnemy(uint id, bool isBoss)
    {
        var state = RequireState(_enemyState, "TbEnemyConfig");
        if (state.ById.TryGetValue(id, out var entry))
            return entry;
        if (isBoss)
        {
            foreach (var e in state.List)
            {
                if (e.IsBoss)
                    return e;
            }
        }
        return state.List[0];
    }

    public static ItemCatalogEntry GetItem(uint id)
    {
        var state = RequireState(_itemState, "TbItemConfig");
        return state.ById.TryGetValue(id, out var entry) ? entry : state.List[0];
    }

    public static bool TryGetItem(uint id, out ItemCatalogEntry entry)
    {
        var state = RequireState(_itemState, "TbItemConfig");
        return state.ById.TryGetValue(id, out entry!);
    }

    public static DestructibleCatalogEntry GetDestructible(uint id)
    {
        var state = RequireState(_destructibleState, "TbDestructibleConfig");
        return state.ById.TryGetValue(id, out var entry) ? entry : state.List[0];
    }

    public static bool TryGetDestructible(uint id, out DestructibleCatalogEntry entry)
    {
        var state = RequireState(_destructibleState, "TbDestructibleConfig");
        return state.ById.TryGetValue(id, out entry!);
    }

    public static string GetCharacterName(uint id) => GetCharacter(id).DisplayName;
    public static string GetWeaponName(uint id) => GetWeapon(id).DisplayName;
    public static string GetBossName(uint configId) => GetEnemy(configId, isBoss: true).DisplayName;

    public static string GetSkillName(uint skillId)
    {
        var state = RequireState(_skillState, "TbSkillConfig");
        return state.ById.TryGetValue(skillId, out var entry) ? entry.DisplayName : "主动技能";
    }

    public static int GetUpgradeCost(int currentLevel)
    {
        if (currentLevel < 1 || currentLevel >= MaxCharacterLevel)
            return 0;

        var remoteCosts = Volatile.Read(ref _remoteMeta).UpgradeCosts;
        var idx = currentLevel - 1;
        if (remoteCosts != null && idx < remoteCosts.Count && remoteCosts[idx] > 0)
            return remoteCosts[idx];

        var g = Global;
        return currentLevel switch
        {
            1 => g.UpgradeCostLv2 > 0 ? g.UpgradeCostLv2 : 50,
            2 => g.UpgradeCostLv3 > 0 ? g.UpgradeCostLv3 : 100,
            3 => g.UpgradeCostLv4 > 0 ? g.UpgradeCostLv4 : 150,
            4 => g.UpgradeCostLv5 > 0 ? g.UpgradeCostLv5 : 250,
            5 => g.UpgradeCostLv6 > 0 ? g.UpgradeCostLv6 : 400,
            6 => g.UpgradeCostLv7 > 0 ? g.UpgradeCostLv7 : 600,
            _ => currentLevel * UpgradeCostPerLevel,
        };
    }

    public static string GetMilestoneDescription(CharacterCatalogEntry entry, int targetLevel)
    {
        return targetLevel switch
        {
            2 => $"生命 +{Lv2HpBonus}",
            3 => $"护盾 +{Lv3ShieldBonus}",
            4 => $"能量 +{Lv4EnergyBonus}",
            5 => $"技能CD -{(int)MathF.Round((1f - Lv5SkillCooldownScale) * 100f)}%",
            6 => !string.IsNullOrWhiteSpace(entry.PassiveName) ? $"解锁「{entry.PassiveName}」" : "解锁专属被动",
            7 => $"伤害+{(int)MathF.Round(Lv7DamageBonus * 100f)}% · 暴击+{(int)MathF.Round(Lv7CritBonus * 100f)}%",
            _ => "",
        };
    }

    public static bool IsAutoMagnetResourcePickup(uint pickupConfigId)
        => TryGetItem(pickupConfigId, out var item) && item.AutoMagnet;

    public static bool IsChestPickup(uint configId)
        => TryGetItem(configId, out var item)
           && (item.HasEffect(ItemEffectType.OpenRewardChest)
               || item.HasEffect(ItemEffectType.OpenWeaponChest));

    public static string ResolveItemAccentColorHex(ItemCatalogEntry item)
    {
        var hasHealth = item.HasEffect(ItemEffectType.RestoreHealth);
        var hasEnergy = item.HasEffect(ItemEffectType.RestoreEnergy);
        if (hasHealth && hasEnergy)
            return "c084fc";
        if (hasHealth)
            return "4ade80";
        if (hasEnergy)
            return "38bdf8";
        if (item.HasEffect(ItemEffectType.OpenWeaponChest))
            return "f59e0b";
        return "fbbf24";
    }

    public static string ResolvePickupEntityName(uint configId)
    {
        if (IsWeaponPickup(configId))
            return EntityAssetNames.ItemWeaponDrop;
        if (TryGetItem(configId, out var item) && !string.IsNullOrWhiteSpace(item.EntityName))
            return item.EntityName;
        return EntityAssetNames.BattlePickup;
    }

    public static bool IsWeaponPickup(uint pickupConfigId)
    {
        var baseId = PickupConfigWeaponBase;
        return pickupConfigId > baseId && TryGetWeapon(pickupConfigId - baseId, out _);
    }

    public static bool TryGetWeaponIdFromPickup(uint pickupConfigId, out uint weaponId)
    {
        var baseId = PickupConfigWeaponBase;
        if (pickupConfigId > baseId && TryGetWeapon(pickupConfigId - baseId, out _))
        {
            weaponId = pickupConfigId - baseId;
            return true;
        }
        weaponId = 0;
        return false;
    }

    private static CatalogState<T> RequireState<T>(CatalogState<T>? field, string tableName)
        => Volatile.Read(ref field)
           ?? throw new InvalidOperationException($"GameCatalog 尚未加载 Luban {tableName}，请先执行 ApplyTables。");
}
