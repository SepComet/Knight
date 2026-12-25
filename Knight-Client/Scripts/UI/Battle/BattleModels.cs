#nullable enable
using System;
using System.Collections.Generic;
using System.Text;
using Godot;
using SepCore.Battle;
using SepCore.Definition;

namespace SepCore.UI.Battle;

public readonly record struct ResourceValue(double Current, double Maximum)
{
    public double SafeMaximum => double.IsFinite(Maximum) ? Math.Max(0, Maximum) : 0;
    public double SafeCurrent => double.IsFinite(Current) ? Math.Clamp(Current, 0, SafeMaximum) : 0;
}

/// <summary>
/// 玩家三围战斗资源状态（HP / Shield / Energy）与纯逻辑缺蓝判定。
/// 纯 C# 实现，不依赖 Godot 场景树，可直接单元测试。
/// </summary>
public readonly record struct BattleResourceState(
    int Hp,
    int MaxHp,
    int Shield,
    int MaxShield,
    int Energy,
    int MaxEnergy)
{
    public static BattleResourceState Empty { get; } = new(0, 0, 0, 0, 0, 0);

    public ResourceValue HealthResource => new(Hp, MaxHp);
    public ResourceValue ShieldResource => new(Shield, MaxShield);
    public ResourceValue EnergyResource => new(Energy, MaxEnergy);

    public static BattleResourceState FromCharacterDefaults(CharacterCatalogEntry character, int level = 1)
    {
        var maxHp = Math.Max(1, character.MaxHpAtLevel(level));
        var maxShield = Math.Max(0, character.BaseShield);
        var maxEnergy = Math.Max(0, character.BaseEnergy);
        return new BattleResourceState(maxHp, maxHp, maxShield, maxShield, maxEnergy, maxEnergy);
    }

    public static BattleResourceState FromEntityState(EntityState entity, CharacterCatalogEntry? fallbackCharacter = null)
    {
        var fallback = fallbackCharacter ?? GameCatalog.GetCharacter(
            entity.ConfigId > 0 ? entity.ConfigId : GameCatalog.DefaultCharacterId);

        var maxHp = entity.MaxHp > 0 ? entity.MaxHp : Math.Max(1, fallback.BaseHp);
        var hp = Math.Clamp(entity.Hp, 0, maxHp);

        var maxShield = entity.MaxShield > 0 ? entity.MaxShield : Math.Max(0, entity.Shield);
        var shield = Math.Clamp(entity.Shield, 0, maxShield);

        var maxEnergy = entity.MaxEnergy > 0 ? entity.MaxEnergy : Math.Max(0, entity.Energy);
        var energy = Math.Clamp(entity.Energy, 0, maxEnergy);

        return new BattleResourceState(hp, maxHp, shield, maxShield, energy, maxEnergy);
    }

    /// <summary>
    /// 切房时决定本地三围状态：仅在开局首房（roomIndex == 0）且尚未同步过真实三围（MaxHp &lt;= 0）时
    /// 使用角色默认配置初始化；后续切房（roomIndex &gt; 0）或已同步过真实三围时保留现有状态，
    /// 等待服务端首帧快照权威对齐，避免切房瞬间把已消耗的 HP/Shield/Energy 闪回满值。
    /// </summary>
    public BattleResourceState ResolveForRoomTransition(uint roomIndex, CharacterCatalogEntry fallbackCharacter, int level = 1)
    {
        if (roomIndex == 0 && MaxHp <= 0)
            return FromCharacterDefaults(fallbackCharacter, level);
        return this;
    }

    /// <summary>判定当前能量是否足以发射指定武器；0 耗蓝武器永不缺蓝。</summary>
    public static bool CanFireWeapon(uint weaponId, int currentEnergy)
    {
        var weapon = GameCatalog.GetWeapon(weaponId);
        return weapon.EnergyCost <= 0 || currentEnergy >= weapon.EnergyCost;
    }

    /// <summary>判定当前能量下使用指定武器是否缺蓝。</summary>
    public static bool IsInsufficientEnergy(uint weaponId, int currentEnergy)
        => !CanFireWeapon(weaponId, currentEnergy);

    public bool CanFire(uint weaponId) => CanFireWeapon(weaponId, Energy);
    public bool IsInsufficientEnergyFor(uint weaponId) => IsInsufficientEnergy(weaponId, Energy);
}

public sealed record GameHudModel(
    ResourceValue Health,
    ResourceValue Mana,
    ResourceValue Shield,
    int MajorStage = 1,
    int MinorStage = 1,
    string LoadoutText = "",
    bool InsufficientEnergyHint = false,
    uint Gold = 0,
    string StageRoomName = "")
{
    public static GameHudModel Empty { get; } = new(new(0, 0), new(0, 0), new(0, 0));
    public string StageText => $"{Math.Clamp(MajorStage, 1, 3)}-{Math.Clamp(MinorStage, 1, 5)}";
    public string StageDisplayText => string.IsNullOrWhiteSpace(StageRoomName)
        ? StageText
        : $"{StageText} · {StageRoomName}";
    public string GoldText => $"金币 {Gold} G";

    public static GameHudModel FromEntityState(
        EntityState entity,
        uint? fallbackCharacterId = null,
        uint? fallbackWeaponId = null,
        int majorStage = 1,
        int minorStage = 1,
        bool insufficientEnergyHint = false)
    {
        var charId = entity.ConfigId > 0 ? entity.ConfigId : (fallbackCharacterId ?? GameCatalog.DefaultCharacterId);
        var weaponId = entity.WeaponId > 0 ? entity.WeaponId : (fallbackWeaponId ?? GameCatalog.DefaultWeaponId);
        var character = GameCatalog.GetCharacter(charId);
        var resources = BattleResourceState.FromEntityState(entity, character);
        var loadoutText = $"{character.DisplayName} · {GameCatalog.GetWeaponName(weaponId)}";
        return new GameHudModel(
            Health: resources.HealthResource,
            Mana: resources.EnergyResource,
            Shield: resources.ShieldResource,
            MajorStage: majorStage,
            MinorStage: Math.Clamp(minorStage, 1, 5),
            LoadoutText: loadoutText,
            InsufficientEnergyHint: insufficientEnergyHint,
            Gold: entity.Gold);
    }
}

/// <summary>主动技能冷却与增益状态显示模型。</summary>
public readonly record struct SkillHudModel(
    string SkillName,
    float CooldownRemaining,
    float CooldownTotal,
    uint StatusFlags)
{
    public static SkillHudModel Default
    {
        get
        {
            var skill = GameCatalog.GetSkill(GameCatalog.DefaultSkillId);
            return new($"{skill.HudShortName} [Space]", 0f, skill.CooldownSec, 0u);
        }
    }
    public bool IsReady => !float.IsFinite(CooldownRemaining) || CooldownRemaining <= 0.05f;
    public float CooldownRatio
    {
        get
        {
            if (IsReady)
                return 0f;
            var total = float.IsFinite(CooldownTotal) && CooldownTotal > 0f ? CooldownTotal : 1f;
            return Math.Clamp(CooldownRemaining / total, 0f, 1f);
        }
    }
    public string StatusText
    {
        get
        {
            if (IsReady)
                return "就绪";
            return $"{Math.Max(0f, CooldownRemaining):0.0}s";
        }
    }
}

/// <summary>Boss 顶部血条与二阶段状态显示模型。</summary>
public readonly record struct BossHudModel(
    bool Visible,
    string BossName,
    int CurrentHp,
    int MaxHp,
    bool IsPhase2)
{
    public static BossHudModel Hidden => new(false, GameCatalog.GetBossName(0u), 0, 1, false);
    public string DisplayTitle => IsPhase2 ? $"【狂暴二阶段】{BossName}" : BossName;
}

/// <summary>
/// 顶部 Boss 血条聚合器（纯 C#，可脱离 Godot 单元测试）：
/// - 单 Boss 存活时显示单个 Boss 名称、血量与二阶段/狂暴态；
/// - 多 Boss 同场（如 103 烈焰双子 + 104 寒霜双子）时聚合总血量并显示联合标题（“冰火双子 · 烈焰 &amp; 寒霜”）；
/// - 任一只倒下后平滑切至剩余存活 Boss 血条，直至全部 Boss 击败才隐藏。
/// </summary>
public static class BossHudAggregator
{
    public const string TwinBossCombinedName = "冰火双子 · 烈焰 & 寒霜";

    public static BossHudModel Build(IEnumerable<EntityState> entities)
    {
        ArgumentNullException.ThrowIfNull(entities);

        List<EntityState>? aliveBosses = null;
        foreach (var entity in entities)
        {
            if (entity.Type != EntityType.EntityBoss)
                continue;
            if (entity.State == EntityAnimState.AnimDead || entity.Hp <= 0)
                continue;

            aliveBosses ??= new List<EntityState>(2);
            aliveBosses.Add(entity);
        }

        if (aliveBosses == null || aliveBosses.Count == 0)
            return BossHudModel.Hidden;

        if (aliveBosses.Count == 1)
        {
            var boss = aliveBosses[0];
            var maxHp = boss.MaxHp > 0 ? boss.MaxHp : Math.Max(1, boss.Hp);
            var isPhase2 = IsPhase2OrEnraged(boss);
            return new BossHudModel(
                Visible: true,
                BossName: GameCatalog.GetBossName(boss.ConfigId),
                CurrentHp: Math.Clamp(boss.Hp, 0, maxHp),
                MaxHp: maxHp,
                IsPhase2: isPhase2);
        }

        aliveBosses.Sort((a, b) =>
        {
            var cmp = a.ConfigId.CompareTo(b.ConfigId);
            return cmp != 0 ? cmp : a.EntityId.CompareTo(b.EntityId);
        });

        var totalHp = 0;
        var totalMaxHp = 0;
        var anyPhase2 = false;
        var hasTwinFlame = false;
        var hasTwinFrost = false;
        var uniqueNames = new List<string>(aliveBosses.Count);

        for (var i = 0; i < aliveBosses.Count; i++)
        {
            var boss = aliveBosses[i];
            var maxHp = boss.MaxHp > 0 ? boss.MaxHp : Math.Max(1, boss.Hp);
            totalHp += Math.Clamp(boss.Hp, 0, maxHp);
            totalMaxHp += maxHp;
            if (IsPhase2OrEnraged(boss))
                anyPhase2 = true;
            if (boss.ConfigId == GameCatalog.BossConfigTwinFlame)
                hasTwinFlame = true;
            else if (boss.ConfigId == GameCatalog.BossConfigTwinFrost)
                hasTwinFrost = true;

            var name = GameCatalog.GetBossName(boss.ConfigId);
            if (!uniqueNames.Contains(name))
                uniqueNames.Add(name);
        }

        var combinedName = (hasTwinFlame && hasTwinFrost && aliveBosses.Count == 2)
            ? TwinBossCombinedName
            : string.Join(" & ", uniqueNames);

        return new BossHudModel(
            Visible: totalHp > 0,
            BossName: combinedName,
            CurrentHp: Math.Clamp(totalHp, 0, Math.Max(1, totalMaxHp)),
            MaxHp: Math.Max(1, totalMaxHp),
            IsPhase2: anyPhase2);
    }

    public static bool IsPhase2OrEnraged(EntityState boss)
        => (boss.StatusFlags & GameCatalog.StatusFlagBossPhase2) != 0u
           || (boss.BossMechFlags & (uint)BossMechFlag.BossMechEnraged) != 0u;
}

/// <summary>地牢房间进度、出口门状态与 2D 网格小地图模型。</summary>
public sealed record DungeonProgressModel(
    int RoomIndex,
    int TotalRooms,
    uint CurrentMapId,
    string RoomName,
    bool DoorOpen,
    IReadOnlyList<uint> MapSequence,
    DungeonMinimapModel? Minimap = null,
    DungeonRoomRole RoomRole = DungeonRoomRole.Normal,
    uint DoorsMask = 0u)
{
    public static DungeonProgressModel Empty { get; } = new(0, 0, 0, "", false, Array.Empty<uint>());

    public bool HasGridMinimap => Minimap is { HasLayout: true };

    public string ProgressText
    {
        get
        {
            if (Minimap is { HasLayout: true })
                return $"已探索 {Minimap.VisitedNodeCount}/{Minimap.TotalNodeCount} · {RoomName}";
            return TotalRooms > 0
                ? $"房间 {Math.Clamp(RoomIndex + 1, 1, TotalRooms)}/{TotalRooms} · {RoomName}"
                : RoomName;
        }
    }

    public string DoorText
    {
        get
        {
            if (RoomRole == DungeonRoomRole.Portal && DoorOpen)
                return "传送门已激活（进入下一小关）";
            return DoorOpen ? "出口已开启 →" : "出口锁定（清怪解锁）";
        }
    }

    public string MinimapText
    {
        get
        {
            var count = Math.Max(TotalRooms, MapSequence.Count);
            if (count <= 0)
                return "[1]";

            var sb = new StringBuilder();
            for (var i = 0; i < count; i++)
            {
                if (i > 0) sb.Append("─");
                var mapId = i < MapSequence.Count ? MapSequence[i] : 0u;
                var label = mapId is 9 or 19 or 20 ? "B" : (i + 1).ToString();
                if (i < RoomIndex)
                    sb.Append($"[{label}✓]");
                else if (i == RoomIndex)
                    sb.Append($"[{label}★]");
                else
                    sb.Append($"[{label}]");
            }
            return sb.ToString();
        }
    }
}

public readonly record struct TouchInputState(Vector2 Movement, bool AttackHeld);

/// <summary>战斗 HUD 底部居中防误拾/操作轻提示数据模型（短时展示后自动隐藏）。</summary>
public readonly record struct SoftHintHudModel(
    bool Visible,
    string Message,
    string ColorHex)
{
    public static SoftHintHudModel Hidden { get; } = new(false, "", "e2e8f0");
}

/// <summary>战斗 HUD 顶部居中战术轻提示数据模型（波次落雷预警、化学反应与团队救援高光提示）。</summary>
public readonly record struct TopBannerHudModel(
    bool Visible,
    string Message,
    string ColorHex)
{
    public static TopBannerHudModel Hidden { get; } = new(false, "", "fde047");
}

/// <summary>本地玩家濒死倒地与被救援进度 HUD 数据模型。</summary>
public readonly record struct DownedHudModel(
    bool IsDowned,
    float DownedRatio,
    float ReviveRatio)
{
    public static DownedHudModel Hidden { get; } = new(false, 0f, 0f);

    public float SafeDownedRatio => float.IsFinite(DownedRatio) ? Math.Clamp(DownedRatio, 0f, 1f) : 0f;
    public float SafeReviveRatio => float.IsFinite(ReviveRatio) ? Math.Clamp(ReviveRatio, 0f, 1f) : 0f;
    public bool IsBeingRevived => IsDowned && SafeReviveRatio > 0.01f;

    public string StatusText => IsBeingRevived
        ? $"队友正在救援… {Math.Clamp((int)MathF.Round(SafeReviveRatio * 100f), 0, 100)}%"
        : "濒死倒地 · 等待队友靠近救援（可缓慢爬行）";
}

/// <summary>战斗 HUD 网络同步调试悬浮窗数据模型。</summary>
public readonly record struct NetSyncDebugModel(
    float Fps,
    float RttMs,
    float LossRate,
    float ReconciliationsPerSecond,
    float AveragePositionError,
    bool PredictionEnabled,
    bool InterpolationEnabled,
    bool Expanded,
    bool TelemetryEnabled = false)
{
    public static NetSyncDebugModel Default { get; } = new(0f, 0f, 0f, 0f, 0f, true, true, false, false);
}
