#nullable enable
using System.Collections.Generic;
using SepCore.Definition;
using SepCore.Gameplay.Player;

namespace SepCore.Battle;

/// <summary>大字号地面信息气泡数据模型（纯 C#，可直接单元测试）。</summary>
public readonly record struct GroundPromptInfo(
    uint EntityId,
    PrimaryInteractKind InteractKind,
    string Title,
    string Detail,
    string AccentColorHex,
    uint Price = 0)
{
    public string CombinedText => string.IsNullOrEmpty(Detail) ? Title : $"{Title}\n{Detail}";
}

/// <summary>
/// 地面手动可交互物（药水/增益/武器箱/商店展台）大字号信息气泡格式化器（纯 C#）。
/// 自动吸附资源掉落（config_id 11/12/13）严禁触发手动拾取切换或地面信息气泡。
/// </summary>
public static class GroundPromptFormatter
{
    /// <summary>零分配预过滤：仅放行存活的手动拾取物（排除 11/12/13 自动吸附资源）与未售罄商店展台。</summary>
    public static bool IsEligibleCandidate(EntityState? entity)
    {
        if (entity == null || entity.State == EntityAnimState.AnimDead)
            return false;

        if (entity.Type == EntityType.EntityPickup)
            return !GameCatalog.IsAutoMagnetResourcePickup(entity.ConfigId);

        if (entity.Type == EntityType.EntityShopStand)
            return entity.ShopItemConfigId != 0;

        return false;
    }

    public static bool TryFormat(EntityState? entity, out GroundPromptInfo info)
    {
        if (entity == null)
        {
            info = default;
            return false;
        }

        var alive = entity.State != EntityAnimState.AnimDead;
        return TryFormat(
            entity.Type,
            entity.EntityId,
            entity.ConfigId,
            entity.ShopItemConfigId,
            entity.ShopPrice,
            alive,
            out info);
    }

    public static bool TryFormat(
        EntityType entityType,
        uint entityId,
        uint configId,
        uint shopItemConfigId,
        uint shopPrice,
        bool alive,
        out GroundPromptInfo info)
    {
        info = default;
        if (!alive)
            return false;

        if (entityType == EntityType.EntityPickup)
        {
            if (GameCatalog.IsAutoMagnetResourcePickup(configId))
                return false;

            var (title, detail, colorHex) = DescribeItem(configId, isShop: false);
            info = new GroundPromptInfo(
                EntityId: entityId,
                InteractKind: PrimaryInteractKind.Pickup,
                Title: title,
                Detail: detail,
                AccentColorHex: colorHex,
                Price: 0u);
            return true;
        }

        if (entityType == EntityType.EntityShopStand)
        {
            if (shopItemConfigId == 0)
                return false;

            var (itemName, itemDetail, _) = DescribeItem(shopItemConfigId, isShop: true);
            var detailWithPrice = string.IsNullOrEmpty(itemDetail)
                ? $"{shopPrice} 金币"
                : $"{itemDetail} · {shopPrice} 金币";
            info = new GroundPromptInfo(
                EntityId: entityId,
                InteractKind: PrimaryInteractKind.Buy,
                Title: itemName,
                Detail: detailWithPrice,
                AccentColorHex: "fbbf24",
                Price: shopPrice);
            return true;
        }

        return false;
    }

    public static (string Title, string Detail, string AccentColorHex) DescribeItem(uint itemConfigId, bool isShop)
    {
        if (GameCatalog.TryGetWeaponIdFromPickup(itemConfigId, out var weaponId))
        {
            var weapon = GameCatalog.GetWeapon(weaponId);
            var title = isShop ? weapon.DisplayName : $"武器箱 · {weapon.DisplayName}";
            return (title, weapon.StatsSummary, weapon.GlowColorHex);
        }

        return itemConfigId switch
        {
            GameCatalog.PickupConfigHealth => (isShop ? "小生命药水" : "回血药水", "恢复 +35 HP", "4ade80"),
            GameCatalog.PickupConfigAtkBuff => (isShop ? "攻击增益核心" : "攻击增益", "15s 伤害 +50%", "fbbf24"),
            GameCatalog.PickupConfigShield => (isShop ? "护盾强化核心" : "护盾核心", "回满护盾 · 5s 减伤 50%", "38bdf8"),
            GameCatalog.PickupConfigSmallEnergy => ("小能量药水", "恢复 +60 能量", "38bdf8"),
            GameCatalog.PickupConfigLargeHealth => ("大生命药水", "恢复 +70 HP", "22c55e"),
            GameCatalog.PickupConfigLargeEnergy => ("大能量药水", "恢复 +150 能量", "0ea5e9"),
            21u => ("攻击增益核心", "15s 伤害 +50%", "fbbf24"),
            22u => ("护盾强化核心", "回满护盾 · 5s 减伤 50%", "38bdf8"),
            _ => ("补给道具", "点击交互使用", "a3e635"),
        };
    }
}

/// <summary>地面交互气泡增量更新指令（纯 C#，用于脏检查短路与视图联动）。</summary>
public readonly record struct GroundPromptUpdate(
    bool Changed,
    uint HideEntityId,
    GroundPromptInfo? ShowPrompt,
    PrimaryInteractKind InteractKind);

/// <summary>
/// 地面交互气泡选中与脏检查追踪器（纯 C#，可脱离 Godot 单元测试）：
/// - 先按类型/可交互性与平方距离过滤，仅对最终选中的最近目标执行一次 <see cref="GroundPromptFormatter.TryFormat"/>；
/// - 缓存当前目标实体与气泡内容，内容未变时短路返回 <c>Changed = false</c>，消除 60Hz 布局抖动；
/// - 本地玩家阵亡观战或离场时调用 <see cref="Clear"/> 清理缓存并通知隐藏旧气泡。
/// </summary>
public sealed class GroundPromptTracker
{
    public uint ActiveEntityId { get; private set; }
    public GroundPromptInfo? ActivePrompt { get; private set; }

    public GroundPromptUpdate Update(
        IEnumerable<EntityState> entities,
        BattleVec2 localWorldPos,
        float maxRadiusTiles,
        bool localAlive = true)
    {
        if (!localAlive)
            return Clear();

        EntityState? bestEntity = null;
        var maxDistSq = maxRadiusTiles * maxRadiusTiles;
        var bestDistSq = float.PositiveInfinity;

        foreach (var entity in entities)
        {
            if (!GroundPromptFormatter.IsEligibleCandidate(entity))
                continue;

            var dx = entity.PosX - localWorldPos.X;
            var dy = entity.PosY - localWorldPos.Y;
            var distSq = dx * dx + dy * dy;
            if (distSq <= maxDistSq && (bestEntity == null || distSq < bestDistSq))
            {
                bestDistSq = distSq;
                bestEntity = entity;
            }
        }

        GroundPromptInfo? nextPrompt = null;
        if (bestEntity != null && GroundPromptFormatter.TryFormat(bestEntity, out var formatted))
            nextPrompt = formatted;

        var nextEntityId = nextPrompt?.EntityId ?? 0u;
        var nextKind = nextPrompt?.InteractKind ?? PrimaryInteractKind.None;

        if (nextEntityId == ActiveEntityId && ActivePrompt == nextPrompt)
            return new GroundPromptUpdate(Changed: false, HideEntityId: 0u, ShowPrompt: null, InteractKind: nextKind);

        var hideEntityId = ActiveEntityId != 0 && ActiveEntityId != nextEntityId ? ActiveEntityId : 0u;
        ActiveEntityId = nextEntityId;
        ActivePrompt = nextPrompt;
        return new GroundPromptUpdate(Changed: true, HideEntityId: hideEntityId, ShowPrompt: nextPrompt, InteractKind: nextKind);
    }

    public GroundPromptUpdate Clear()
    {
        if (ActiveEntityId == 0 && !ActivePrompt.HasValue)
            return new GroundPromptUpdate(Changed: false, HideEntityId: 0u, ShowPrompt: null, InteractKind: PrimaryInteractKind.None);

        var hideEntityId = ActiveEntityId;
        ActiveEntityId = 0;
        ActivePrompt = null;
        return new GroundPromptUpdate(Changed: true, HideEntityId: hideEntityId, ShowPrompt: null, InteractKind: PrimaryInteractKind.None);
    }

    public bool NotifyEntityDespawned(uint entityId)
    {
        if (entityId == 0 || entityId != ActiveEntityId)
            return false;

        ActiveEntityId = 0;
        ActivePrompt = null;
        return true;
    }
}
