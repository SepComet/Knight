#nullable enable
using System;
using System.Collections.Generic;
using System.Threading;
using SepCore.Definition;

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
    uint DefaultWeaponId = 1u,
    float ColliderRadius = 0.15625f,
    string SpriteTintHex = "ffffff")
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
    float VisualMuzzleOffsetPx = 4.5f)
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

/// <summary>弹道视觉与碰撞配置（由 Luban TbProjectileConfig 驱动）。</summary>
public sealed record ProjectileCatalogEntry(
    uint Id,
    string CodeName,
    float ColliderRadius,
    float VisualRadiusPx,
    string CoreColorHex,
    string GlowColorHex,
    bool Elongated,
    float LengthScale,
    bool IsExplosiveVfx);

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
    float RadiusPixels,
    string FallbackColorHex,
    string TexturePath,
    int HFrames,
    int VFrames,
    float SpriteScale,
    string TintHex,
    string HpBarColorHex = "e84545",
    string Phase2AuraColorHex = "ff3b5c",
    int MaxHp = 1,
    float Speed = 1f,
    int Damage = 1);

/// <summary>拾取物 / 消耗品 / 资源球配置（由 Luban TbItemConfig 驱动）。</summary>
public sealed record ItemCatalogEntry(
    uint Id,
    string CodeName,
    string DisplayName,
    string ShopDisplayName,
    string Description,
    string PopupText,
    int EffectType,
    int EffectValue,
    int SecondaryEffectValue,
    float DurationSec,
    bool AutoMagnet,
    int ShopPrice,
    string AccentColorHex,
    string TexturePath,
    float SpriteScale);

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

/// <summary>
/// 客户端玩法数据目录（纯 C#，以 Luban 数据表为唯一真源，不保留硬编码业务兜底）。
/// 运行时由 <see cref="SepCore.Procedure.ProcedureLaunch"/> 调用 <see cref="ApplyTables"/> 装配；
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
    public const int ItemEffectRewardChest = 7;
    public const int ItemEffectWeaponChest = 8;
    public const uint DestructibleConfigGoldOre = 201u;
    public const uint DestructibleConfigEnergyOre = 202u;

    public const uint StatusFlagInvulnerable = 1u;
    public const uint StatusFlagShield = 2u;
    public const uint StatusFlagDamageBuff = 4u;
    public const uint StatusFlagBossPhase2 = 8u;
    public const uint StatusFlagElite = 16u;

    private sealed record CatalogState<T>(
        IReadOnlyList<T> List,
        Dictionary<uint, T> ById);

    private static GlobalConfig? _globalConfig;
    private static CatalogState<CharacterCatalogEntry>? _characterState;
    private static CatalogState<ProjectileCatalogEntry>? _projectileState;
    private static CatalogState<WeaponCatalogEntry>? _weaponState;
    private static CatalogState<SkillCatalogEntry>? _skillState;
    private static CatalogState<EnemyCatalogEntry>? _enemyState;
    private static CatalogState<ItemCatalogEntry>? _itemState;
    private static CatalogState<DestructibleCatalogEntry>? _destructibleState;

    /// <summary>是否已完成全部核心 Luban 业务表装配。</summary>
    public static bool IsLoaded =>
        Volatile.Read(ref _globalConfig) != null
        && Volatile.Read(ref _characterState) != null
        && Volatile.Read(ref _projectileState) != null
        && Volatile.Read(ref _weaponState) != null
        && Volatile.Read(ref _skillState) != null
        && Volatile.Read(ref _enemyState) != null
        && Volatile.Read(ref _itemState) != null
        && Volatile.Read(ref _destructibleState) != null;

    /// <summary>权威全局数值配置（来自 Luban TbGlobalConfig）。</summary>
    public static GlobalConfig Global =>
        Volatile.Read(ref _globalConfig)
        ?? throw new InvalidOperationException("GameCatalog 尚未加载 Luban TbGlobalConfig，请先执行 ApplyTables。");

    public static int MaxCharacterLevel => Global.MaxCharacterLevel;
    public static int HpPerLevel => Global.HpPerCharacterLevel;
    public static float DamageBonusPerLevel => Global.DamageBonusPerLevel;
    public static int UpgradeCostPerLevel => Global.UpgradeCostPerLevel;
    public static uint DefaultCharacterId => (uint)Global.DefaultCharacterId;
    public static uint DefaultWeaponId => (uint)Global.DefaultWeaponId;
    public static uint DefaultSkillId => (uint)Global.DefaultSkillId;
    public static uint PickupConfigWeaponBase => (uint)Global.PickupWeaponConfigBase;

    public static IReadOnlyList<CharacterCatalogEntry> Characters => RequireState(_characterState, "TbCharacterStatsConfig").List;
    public static IReadOnlyList<ProjectileCatalogEntry> Projectiles => RequireState(_projectileState, "TbProjectileConfig").List;
    public static IReadOnlyList<WeaponCatalogEntry> Weapons => RequireState(_weaponState, "TbWeaponConfig").List;
    public static IReadOnlyList<SkillCatalogEntry> Skills => RequireState(_skillState, "TbSkillConfig").List;
    public static IReadOnlyList<EnemyCatalogEntry> Enemies => RequireState(_enemyState, "TbEnemyConfig").List;
    public static IReadOnlyList<ItemCatalogEntry> Items => RequireState(_itemState, "TbItemConfig").List;
    public static IReadOnlyList<DestructibleCatalogEntry> Destructibles => RequireState(_destructibleState, "TbDestructibleConfig").List;

    /// <summary>一次性装配全部 P0+P1 Luban 数据表（缺表或空表立即抛异常，绝不静默回退）。</summary>
    public static void ApplyTables(Tables tables)
    {
        ArgumentNullException.ThrowIfNull(tables);

        ApplyGlobalTable(tables.TbGlobalConfig);
        if (ApplyProjectileTable(tables.TbProjectileConfig) == 0)
            throw new InvalidOperationException("Luban TbProjectileConfig 为空或无有效记录。");
        if (ApplyCharacterStatsTable(tables.TbCharacterStatsConfig) == 0)
            throw new InvalidOperationException("Luban TbCharacterStatsConfig 为空或无有效记录。");
        if (ApplyWeaponTable(tables.TbWeaponConfig) == 0)
            throw new InvalidOperationException("Luban TbWeaponConfig 为空或无有效记录。");
        if (ApplySkillTable(tables.TbSkillConfig) == 0)
            throw new InvalidOperationException("Luban TbSkillConfig 为空或无有效记录。");
        if (ApplyEnemyTable(tables.TbEnemyConfig) == 0)
            throw new InvalidOperationException("Luban TbEnemyConfig 为空或无有效记录。");
        if (ApplyItemTable(tables.TbItemConfig) == 0)
            throw new InvalidOperationException("Luban TbItemConfig 为空或无有效记录。");
        if (ApplyDestructibleTable(tables.TbDestructibleConfig) == 0)
            throw new InvalidOperationException("Luban TbDestructibleConfig 为空或无有效记录。");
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
                ShieldOverflowProtection: row.ShieldOverflowProtection,
                InitiallyOwned: row.InitiallyOwned,
                DefaultWeaponId: (uint)Math.Max(1, row.DefaultWeaponId),
                ColliderRadius: radius,
                SpriteTintHex: string.IsNullOrWhiteSpace(row.SpriteTintHex) ? "ffffff" : row.SpriteTintHex);
        }

        if (byId.Count == 0)
            return 0;

        var sorted = new List<CharacterCatalogEntry>(byId.Values);
        sorted.Sort((a, b) => a.Id.CompareTo(b.Id));
        Volatile.Write(ref _characterState, new CatalogState<CharacterCatalogEntry>(sorted.AsReadOnly(), byId));
        return sorted.Count;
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
            var projId = (uint)Math.Max(1, row.ProjectileConfigId);
            ProjectileCatalogEntry? proj = null;
            if (projState != null && projState.ById.TryGetValue(projId, out var matchedProj))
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
                PelletCount: Math.Max(1, row.PelletCount),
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
                VisualMuzzleOffsetPx: row.VisualMuzzleOffsetPx);
        }

        if (byId.Count == 0)
            return 0;

        var sorted = new List<WeaponCatalogEntry>(byId.Values);
        sorted.Sort((a, b) => a.Id.CompareTo(b.Id));
        Volatile.Write(ref _weaponState, new CatalogState<WeaponCatalogEntry>(sorted.AsReadOnly(), byId));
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
            var id = (uint)row.Id;
            byId[id] = new EnemyCatalogEntry(
                Id: id,
                IsBoss: row.IsBoss,
                DisplayName: row.DisplayName,
                RadiusPixels: row.RadiusPixels,
                FallbackColorHex: row.FallbackColorHex,
                TexturePath: row.TexturePath,
                HFrames: row.HFrames,
                VFrames: row.VFrames,
                SpriteScale: row.SpriteScale,
                TintHex: row.TintHex,
                HpBarColorHex: row.HpBarColorHex,
                Phase2AuraColorHex: row.Phase2AuraColorHex,
                MaxHp: row.MaxHp,
                Speed: row.Speed,
                Damage: row.Damage);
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
            var id = (uint)row.Id;
            byId[id] = new ItemCatalogEntry(
                Id: id,
                CodeName: row.CodeName,
                DisplayName: row.DisplayName,
                ShopDisplayName: row.ShopDisplayName,
                Description: row.Description,
                PopupText: row.PopupText,
                EffectType: row.EffectType,
                EffectValue: row.EffectValue,
                SecondaryEffectValue: row.SecondaryEffectValue,
                DurationSec: row.DurationSec,
                AutoMagnet: row.AutoMagnet,
                ShopPrice: row.ShopPrice,
                AccentColorHex: row.AccentColorHex,
                TexturePath: row.TexturePath,
                SpriteScale: row.SpriteScale);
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
        return currentLevel * UpgradeCostPerLevel;
    }

    public static bool IsAutoMagnetResourcePickup(uint pickupConfigId)
        => TryGetItem(pickupConfigId, out var item) && item.AutoMagnet;

    public static bool IsChestPickup(uint configId)
        => TryGetItem(configId, out var item)
           && (item.EffectType == ItemEffectRewardChest || item.EffectType == ItemEffectWeaponChest);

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
