#nullable enable
using System;
using System.Collections.Generic;
using Godot;
using SepCore.Definition;
using SepCore.Runtime.Sound;

namespace SepCore.Battle;

/// <summary>道具拾取飘字类别。</summary>
public enum PickupPopupKind
{
    Weapon,
    Gold,
    Heal,
    Energy,
    Buff,
    Chest,
}

/// <summary>道具拾取飘字条目（纯 C#，可直接单元测试）。</summary>
public readonly record struct PickupPopupEntry(
    PickupPopupKind Kind,
    string Text,
    string ColorHex,
    float Scale);

/// <summary>
/// 道具拾取飘字/音效决策器（纯 C#，可脱离 Godot 单元测试）：
/// - 武器/金币/回血/回蓝按实际正增量生成对应条目；
/// - 复原药水（5）同时携带正回血与正回蓝时，依次产出两条叠层飘字（<c>+HP</c> 绿色 + <c>+能量</c> 蓝色）；
/// - 当增量均为 0 时仅对宝箱（<c>OpenRewardChest</c>/<c>OpenWeaponChest</c>）生成开启飘字，
///   5 种药水（1~5）与自动吸附资源（11/12/13）的 0 增量事件一律跳过，不弹出误导性“道具拾取”。
/// </summary>
public static class PickupPopupResolver
{
    public static IReadOnlyList<PickupPopupEntry> Resolve(
        int healedHp,
        uint itemConfigId,
        uint newWeaponId = 0,
        int restoredEnergy = 0,
        uint goldGained = 0)
    {
        var entries = new List<PickupPopupEntry>(4);

        if (newWeaponId > 0)
        {
            var wp = GameCatalog.GetWeapon(newWeaponId);
            entries.Add(new PickupPopupEntry(PickupPopupKind.Weapon, $"装备: {wp.DisplayName}", wp.GlowColorHex, 1.05f));
        }

        if (goldGained > 0)
        {
            entries.Add(new PickupPopupEntry(PickupPopupKind.Gold, $"+{goldGained} 金币", "fbbf24", 1.08f));
        }

        if (healedHp > 0)
        {
            entries.Add(new PickupPopupEntry(PickupPopupKind.Heal, $"+{healedHp} HP", "4ade80", 1.1f));
        }

        if (restoredEnergy > 0)
        {
            entries.Add(new PickupPopupEntry(PickupPopupKind.Energy, $"+{restoredEnergy} 能量", "38bdf8", 1.1f));
        }

        if (entries.Count > 0)
            return entries;

        if (TryResolveChestPopup(itemConfigId, out var chestEntry))
            entries.Add(chestEntry);

        return entries;
    }

    public static bool TryResolveChestPopup(uint itemConfigId, out PickupPopupEntry entry)
    {
        if (GameCatalog.IsChestPickup(itemConfigId) && GameCatalog.TryGetItem(itemConfigId, out var item))
        {
            var isWeaponChest = item.HasEffect(ItemEffectType.OpenWeaponChest);
            var text = $"开启{item.DisplayName}!";
            var colorHex = GameCatalog.ResolveItemAccentColorHex(item);
            var scale = isWeaponChest ? 1.22f : 1.15f;
            entry = new PickupPopupEntry(PickupPopupKind.Chest, text, colorHex, scale);
            return true;
        }

        entry = default;
        return false;
    }
}

/// <summary>近战攻击交互物增幅视觉分类（纯 C#，可直接单元测试）。</summary>
public enum MeleeEnhanceVisualKind
{
    None = 0,
    Flame = 1,
    Thunder = 2,
    FlameThunder = 3,
}

/// <summary>跨角色化学反应 / 团队救援 / 武器特效高光提示配置（纯 C#，不含任何伤害数字）。</summary>
public readonly record struct ComboEventVfxInfo(
    ComboEventKind Kind,
    string BannerText,
    string PrimaryColorHex,
    string SecondaryColorHex,
    bool ShowTopBanner = true);

/// <summary>瞬时穿透光束配色方案（纯 C#，可直接单元测试）。</summary>
public enum BeamColorScheme
{
    DefaultPulse = 0,
    Flame = 1,
    Thunder = 2,
    FlameThunder = 3,
    Arcane = 4,
    FlameArcane = 5,
    EnemyCrimson = 6,
    BossColossusGoldRed = 7,
}

/// <summary>瞬时穿透光束调色板（纯 C#）。</summary>
public readonly record struct BeamVisualPalette(
    BeamColorScheme Scheme,
    string OuterColorHex,
    string MidColorHex,
    string CoreColorHex,
    string SparkColorHex,
    bool DualTone = false,
    float WidthMultiplier = 1.0f);

/// <summary>瞬时穿透光束交互物增幅与敌方/巨像激光配色解析器（纯 C#，可脱离 Godot 单元测试）。</summary>
public static class BeamVfxResolver
{
    public const float DefaultBeamDurationSec = 0.22f;
    public const float BossBeamDurationSec = 0.38f;

    public static BeamVisualPalette Resolve(uint enhanceFlags, bool isEnemyBeam = false, bool isBossBeam = false)
    {
        if (isBossBeam)
            return new BeamVisualPalette(BeamColorScheme.BossColossusGoldRed, "dc2626", "f59e0b", "fef9c3", "fb923c", DualTone: true, WidthMultiplier: 1.65f);
        if (isEnemyBeam)
            return new BeamVisualPalette(BeamColorScheme.EnemyCrimson, "b91c1c", "ef4444", "fecaca", "fca5a5", DualTone: false, WidthMultiplier: 1.15f);

        var hasFlame = (enhanceFlags & ((uint)ProjectileEnhanceFlag.EnhanceFlagFlame
            | (uint)ProjectileEnhanceFlag.EnhanceFlagFlameArcane)) != 0u;
        var hasThunder = (enhanceFlags & (uint)ProjectileEnhanceFlag.EnhanceFlagThunder) != 0u;
        var hasArcane = (enhanceFlags & ((uint)ProjectileEnhanceFlag.EnhanceFlagArcane
            | (uint)ProjectileEnhanceFlag.EnhanceFlagFlameArcane)) != 0u;

        if (hasFlame && hasThunder)
            return new BeamVisualPalette(BeamColorScheme.FlameThunder, "f97316", "38bdf8", "ffffff", "fef08a", DualTone: true);
        if (hasFlame && hasArcane)
            return new BeamVisualPalette(BeamColorScheme.FlameArcane, "fb923c", "c084fc", "ffffff", "fef08a", DualTone: true);
        if (hasFlame)
            return new BeamVisualPalette(BeamColorScheme.Flame, "ef4444", "fb923c", "fef9c3", "fde047", DualTone: false);
        if (hasThunder)
            return new BeamVisualPalette(BeamColorScheme.Thunder, "0284c7", "38bdf8", "f0f9ff", "fde047", DualTone: false);
        if (hasArcane)
            return new BeamVisualPalette(BeamColorScheme.Arcane, "9333ea", "e879f9", "ffffff", "f5d0fe", DualTone: false);

        return new BeamVisualPalette(BeamColorScheme.DefaultPulse, "06b6d4", "67e8f9", "ffffff", "cffafe", DualTone: false);
    }
}

/// <summary>攻击前摇预警几何形态（纯 C#，可直接单元测试）。</summary>
public enum TelegraphShapeKind
{
    Line = 1,
    Circle = 2,
    WideBand = 3,
    LaserBeam = 4,
}

/// <summary>攻击前摇预警视觉配置（纯 C#，可直接单元测试）。</summary>
public readonly record struct TelegraphVisualSpec(
    TelegraphKind Kind,
    TelegraphShapeKind Shape,
    string PrimaryColorHex,
    string SecondaryColorHex,
    string CoreColorHex,
    float DefaultDurationSec,
    float DefaultRadiusOrWidthTiles,
    bool HasDirectionArrows,
    bool HasCountdownRing,
    SoundId CueSound);

/// <summary>攻击前摇预警世界坐标起止点解析结果（纯 C#，在世界坐标系内完成缺省回退，彻底避免 WorldToGodot(0,0)=(0,H*32) 翻转陷阱）。</summary>
public readonly record struct TelegraphWorldEndpoints(
    BattleVec2 Start,
    BattleVec2 End);

/// <summary>
/// 按 source_entity_id 索引活跃前摇预警句柄的纯 C# 注册表（可脱离 Godot 单元测试）：
/// - 支持同一源实体并存多条预警；
/// - 节点到期销毁或源实体死亡/眩晕撤销时自动摘除；
/// - 切房清场时整体重置。
/// </summary>
public sealed class ActiveTelegraphTracker<THandle> where THandle : class
{
    private readonly Dictionary<uint, List<THandle>> _bySource = new();

    public int ActiveSourceCount => _bySource.Count;

    public int ActiveTelegraphCount
    {
        get
        {
            var total = 0;
            foreach (var list in _bySource.Values)
                total += list.Count;
            return total;
        }
    }

    public int GetCountForSource(uint sourceEntityId)
        => sourceEntityId != 0u && _bySource.TryGetValue(sourceEntityId, out var list) ? list.Count : 0;

    public void Register(uint sourceEntityId, THandle handle)
    {
        ArgumentNullException.ThrowIfNull(handle);
        if (sourceEntityId == 0u)
            return;

        if (!_bySource.TryGetValue(sourceEntityId, out var list))
        {
            list = new List<THandle>(2);
            _bySource[sourceEntityId] = list;
        }
        list.Add(handle);
    }

    public bool Unregister(uint sourceEntityId, THandle handle)
    {
        if (sourceEntityId == 0u || handle == null)
            return false;
        if (!_bySource.TryGetValue(sourceEntityId, out var list))
            return false;

        var removed = list.Remove(handle);
        if (list.Count == 0)
            _bySource.Remove(sourceEntityId);
        return removed;
    }

    /// <summary>撤销指定源实体的全部活跃预警并返回被撤销句柄列表（由调用方释放节点）。</summary>
    public List<THandle> CancelBySource(uint sourceEntityId)
    {
        if (sourceEntityId == 0u || !_bySource.Remove(sourceEntityId, out var list))
            return new List<THandle>(0);
        return list;
    }

    public void Clear() => _bySource.Clear();
}

/// <summary>D3 敌怪/Boss 攻击前摇预警解析器（纯 C#，可脱离 Godot 单元测试）。</summary>
public static class TelegraphVfxResolver
{
    public static bool TryResolve(TelegraphKind kind, out TelegraphVisualSpec spec)
    {
        switch (kind)
        {
            case TelegraphKind.TelegraphSniperLine:
                spec = new TelegraphVisualSpec(
                    kind,
                    TelegraphShapeKind.Line,
                    PrimaryColorHex: "dc2626",
                    SecondaryColorHex: "f87171",
                    CoreColorHex: "ffffff",
                    DefaultDurationSec: 0.8f,
                    DefaultRadiusOrWidthTiles: 0.12f,
                    HasDirectionArrows: false,
                    HasCountdownRing: false,
                    CueSound: SoundId.Skill);
                return true;
            case TelegraphKind.TelegraphKamikazeCircle:
                spec = new TelegraphVisualSpec(
                    kind,
                    TelegraphShapeKind.Circle,
                    PrimaryColorHex: "f97316",
                    SecondaryColorHex: "ef4444",
                    CoreColorHex: "fef08a",
                    DefaultDurationSec: 0.6f,
                    DefaultRadiusOrWidthTiles: 2.8f,
                    HasDirectionArrows: false,
                    HasCountdownRing: true,
                    CueSound: SoundId.Fireball);
                return true;
            case TelegraphKind.TelegraphHazardDrop:
                spec = new TelegraphVisualSpec(
                    kind,
                    TelegraphShapeKind.Circle,
                    PrimaryColorHex: "a855f7",
                    SecondaryColorHex: "f97316",
                    CoreColorHex: "fde047",
                    DefaultDurationSec: 0.7f,
                    DefaultRadiusOrWidthTiles: 2.2f,
                    HasDirectionArrows: false,
                    HasCountdownRing: true,
                    CueSound: SoundId.Magic1);
                return true;
            case TelegraphKind.TelegraphChargerLine:
                spec = new TelegraphVisualSpec(
                    kind,
                    TelegraphShapeKind.WideBand,
                    PrimaryColorHex: "ef4444",
                    SecondaryColorHex: "fb923c",
                    CoreColorHex: "fef08a",
                    DefaultDurationSec: 0.8f,
                    DefaultRadiusOrWidthTiles: 1.1f,
                    HasDirectionArrows: true,
                    HasCountdownRing: false,
                    CueSound: SoundId.MeleeThrust);
                return true;
            case TelegraphKind.TelegraphColossusLaser:
                spec = new TelegraphVisualSpec(
                    kind,
                    TelegraphShapeKind.LaserBeam,
                    PrimaryColorHex: "f59e0b",
                    SecondaryColorHex: "dc2626",
                    CoreColorHex: "fef9c3",
                    DefaultDurationSec: 1.2f,
                    DefaultRadiusOrWidthTiles: 1.2f,
                    HasDirectionArrows: false,
                    HasCountdownRing: false,
                    CueSound: SoundId.MeleeThunder);
                return true;
            default:
                spec = default;
                return false;
        }
    }

    public static float ResolveDurationSec(TelegraphVisualSpec spec, float eventDurationSec)
        => float.IsFinite(eventDurationSec) && eventDurationSec > 0.05f ? eventDurationSec : spec.DefaultDurationSec;

    public static float ResolveRadiusOrWidthTiles(TelegraphVisualSpec spec, float eventRadiusOrWidth)
        => float.IsFinite(eventRadiusOrWidth) && eventRadiusOrWidth > 0.05f ? eventRadiusOrWidth : spec.DefaultRadiusOrWidthTiles;

    /// <summary>
    /// 在世界坐标系内解析 5 类前摇预警的真实起止点（必须在 <c>WorldToGodot</c> 之前调用）：
    /// - <see cref="TelegraphKind.TelegraphKamikazeCircle"/>：圆心恒为 (startX, startY)，end 同样取 (startX, startY)；
    /// - <see cref="TelegraphKind.TelegraphHazardDrop"/>：start 为投掷手发射点、end 为落点（仅当世界坐标 endX==0 &amp;&amp; endY==0 时回退至 start）；
    /// - 其余射线/激光类（SniperLine / ChargerLine / ColossusLaser）：保留精确 start -&gt; end 映射。
    /// </summary>
    public static TelegraphWorldEndpoints ResolveWorldEndpoints(
        TelegraphKind kind,
        float startX,
        float startY,
        float endX,
        float endY)
    {
        var sx = float.IsFinite(startX) ? startX : 0f;
        var sy = float.IsFinite(startY) ? startY : 0f;
        var ex = float.IsFinite(endX) ? endX : 0f;
        var ey = float.IsFinite(endY) ? endY : 0f;
        var start = new BattleVec2(sx, sy);

        return kind switch
        {
            TelegraphKind.TelegraphKamikazeCircle => new TelegraphWorldEndpoints(start, start),
            TelegraphKind.TelegraphHazardDrop => ex == 0f && ey == 0f
                ? new TelegraphWorldEndpoints(start, start)
                : new TelegraphWorldEndpoints(start, new BattleVec2(ex, ey)),
            _ => new TelegraphWorldEndpoints(start, new BattleVec2(ex, ey)),
        };
    }

    /// <summary>判定敌怪/Boss 是否首次进入眩晕（ElementStatusStun），用于即时撤销其残留前摇预警。</summary>
    public static bool ShouldCancelTelegraphOnStunTransition(uint previousElementStatusMask, uint currentElementStatusMask)
    {
        const uint stunBit = (uint)ElementStatusFlag.ElementStatusStun;
        return (previousElementStatusMask & stunBit) == 0u && (currentElementStatusMask & stunBit) != 0u;
    }
}

/// <summary>感电连锁电弧端点解析结果（纯 C#，可脱离 Godot 单元测试）。</summary>
public readonly record struct ShockChainArcResolution(
    bool HasDistinctTarget,
    BattleVec2 OriginGodotPos,
    BattleVec2? TargetGodotPos);

/// <summary>D1/D2 协作高光事件与多波次预警纯逻辑格式化器（可脱离 Godot 单元测试）。</summary>
public static class ComboEventVfxResolver
{
    /// <summary>感电连锁点对点闪电弧最小像素距离平方（4px）。</summary>
    public const float ShockChainMinArcDistanceSqPx = 16f;

    public static bool HasValidShockChainArc(BattleVec2 origin, BattleVec2? target)
    {
        if (!float.IsFinite(origin.X) || !float.IsFinite(origin.Y) || !target.HasValue)
            return false;

        var dst = target.Value;
        if (!float.IsFinite(dst.X) || !float.IsFinite(dst.Y))
            return false;

        var dx = dst.X - origin.X;
        var dy = dst.Y - origin.Y;
        return dx * dx + dy * dy > ShockChainMinArcDistanceSqPx;
    }

    /// <summary>
    /// 按 P1-2 协议契约（<c>ActorId = sourceEnemyID</c>、<c>TargetId = victimEnemyID</c>）
    /// 解析感电连锁 <see cref="ComboEvent"/> 的起点与受害目标坐标：
    /// - 仅在 <c>Kind == ComboShockChain</c>、<c>TargetId != 0</c> 且非自指（<c>TargetId != ActorId</c>）时查询目标坐标；
    /// - 目标坐标有限且与起点间距超过 4px 时启用点对点锯齿闪电弧；
    /// - 无目标、已销毁、自指或重合时安全降级为 <c>HasDistinctTarget = false</c>（放射兜底电弧）。
    /// </summary>
    public static ShockChainArcResolution ResolveShockChainArc(
        ComboEvent combo,
        BattleVec2 originGodotPos,
        Func<uint, BattleVec2?>? resolveTargetGodotPos)
    {
        if (!float.IsFinite(originGodotPos.X) || !float.IsFinite(originGodotPos.Y))
            return new ShockChainArcResolution(false, default, null);

        if (combo.Kind != ComboEventKind.ComboShockChain
            || combo.TargetId == 0u
            || (combo.ActorId != 0u && combo.TargetId == combo.ActorId)
            || resolveTargetGodotPos == null)
        {
            return new ShockChainArcResolution(false, originGodotPos, null);
        }

        var targetPos = resolveTargetGodotPos(combo.TargetId);
        if (!HasValidShockChainArc(originGodotPos, targetPos))
            return new ShockChainArcResolution(false, originGodotPos, null);

        return new ShockChainArcResolution(true, originGodotPos, targetPos);
    }
    public static MeleeEnhanceVisualKind ResolveMeleeEnhanceVisual(uint enhanceFlags)
    {
        var hasFlame = (enhanceFlags & ((uint)ProjectileEnhanceFlag.EnhanceFlagFlame
            | (uint)ProjectileEnhanceFlag.EnhanceFlagFlameArcane)) != 0u;
        var hasThunder = (enhanceFlags & (uint)ProjectileEnhanceFlag.EnhanceFlagThunder) != 0u;
        if (hasFlame && hasThunder)
            return MeleeEnhanceVisualKind.FlameThunder;
        if (hasFlame)
            return MeleeEnhanceVisualKind.Flame;
        if (hasThunder)
            return MeleeEnhanceVisualKind.Thunder;
        return MeleeEnhanceVisualKind.None;
    }

    public static bool TryResolve(ComboEventKind kind, out ComboEventVfxInfo info)
    {
        switch (kind)
        {
            case ComboEventKind.ComboFlamePrismStorm:
                info = new ComboEventVfxInfo(kind, "烈焰折射风暴！", "fb923c", "c084fc", ShowTopBanner: true);
                return true;
            case ComboEventKind.ComboSanctuaryBastion:
                info = new ComboEventVfxInfo(kind, "圣域堡垒共鸣！", "facc15", "38bdf8", ShowTopBanner: true);
                return true;
            case ComboEventKind.ComboExecutionChain:
                info = new ComboEventVfxInfo(kind, "处决连锁！", "c084fc", "fbbf24", ShowTopBanner: true);
                return true;
            case ComboEventKind.ComboTeamRevive:
                info = new ComboEventVfxInfo(kind, "救援成功！", "4ade80", "fde047", ShowTopBanner: true);
                return true;
            case ComboEventKind.ComboShockChain:
                info = new ComboEventVfxInfo(kind, "", "38bdf8", "f0f9ff", ShowTopBanner: false);
                return true;
            case ComboEventKind.ComboGravityPull:
                info = new ComboEventVfxInfo(kind, "", "7c3aed", "c084fc", ShowTopBanner: false);
                return true;
            case ComboEventKind.ComboAllyHeal:
                info = new ComboEventVfxInfo(kind, "", "4ade80", "fef08a", ShowTopBanner: false);
                return true;
            case ComboEventKind.ComboChargerWallStun:
                info = new ComboEventVfxInfo(kind, "撞墙破防！", "f59e0b", "fde047", ShowTopBanner: true);
                return true;
            case ComboEventKind.ComboHiveCrystalsBroken:
                info = new ComboEventVfxInfo(kind, "核心瘫痪！全队集火！", "c084fc", "facc15", ShowTopBanner: true);
                return true;
            case ComboEventKind.ComboTwinShieldBreak:
                info = new ComboEventVfxInfo(kind, "双子共鸣变动！", "fb923c", "38bdf8", ShowTopBanner: true);
                return true;
            case ComboEventKind.ComboElementShatter:
                info = new ComboEventVfxInfo(kind, "超导碎冰 · 破甲!", "38bdf8", "e0f2fe", ShowTopBanner: false);
                return true;
            case ComboEventKind.ComboElementVenomBlast:
                info = new ComboEventVfxInfo(kind, "剧毒爆燃 · 传染!", "4ade80", "f97316", ShowTopBanner: false);
                return true;
            case ComboEventKind.ComboElementOverload:
                info = new ComboEventVfxInfo(kind, "雷火过载 · 眩晕!", "fb923c", "818cf8", ShowTopBanner: false);
                return true;
            default:
                info = default;
                return false;
        }
    }

    public static string FormatWaveWarningBanner(uint waveIndex, uint totalWaves)
    {
        var idx = Math.Max(1u, waveIndex);
        var total = Math.Max(idx, totalWaves);
        return $"第 {idx}/{total} 波敌军来袭！";
    }
}

/// <summary>敌怪死亡像素化表现与残骸留存规格（纯 C#，可脱离 Godot 单元测试，严格零向量扩散环）。</summary>
public readonly record struct EnemyDeathVfxSpec(
    Vector2 KnockbackDir,
    float KnockbackDistancePx,
    float HopHeightPx,
    float CorpseHoldSec,
    float CorpseFadeSec,
    int SparkCount,
    int SmokeBurstCount,
    bool UseExplosionSheet,
    float SpriteScale);

/// <summary>敌怪死亡瞬间抓取的贴图快照，用于生成独立残骸节点（在对象池回收清零之前读取）。</summary>
public readonly record struct EnemyCorpseSpriteSnapshot(
    Texture2D? Texture,
    int Hframes,
    int Vframes,
    int Frame,
    bool FlipH,
    Color Tint);

/// <summary>敌怪死亡 VFX 参数解析器（纯 C#，可脱离 Godot 单元测试，严格 2× 整数像素缩放）。</summary>
public static class EnemyDeathVfxResolver
{
    public static EnemyDeathVfxSpec Resolve(
        bool isBoss,
        bool isElite,
        Vector2 enemyGodotPos,
        Vector2? referenceAttackerGodotPos)
    {
        var knockbackDir = new Vector2(0f, -1f);
        if (referenceAttackerGodotPos.HasValue
            && enemyGodotPos.IsFinite()
            && referenceAttackerGodotPos.Value.IsFinite())
        {
            var delta = enemyGodotPos - referenceAttackerGodotPos.Value;
            var distSq = delta.LengthSquared();
            if (float.IsFinite(distSq) && distSq > 1f)
            {
                var normalized = delta.Normalized();
                if (normalized.IsFinite() && normalized.LengthSquared() > 0.0001f)
                    knockbackDir = normalized;
            }
        }

        if (isBoss)
        {
            return new EnemyDeathVfxSpec(
                KnockbackDir: knockbackDir,
                KnockbackDistancePx: 18f,
                HopHeightPx: 6f,
                CorpseHoldSec: 3.0f,
                CorpseFadeSec: 0.60f,
                SparkCount: 14,
                SmokeBurstCount: 2,
                UseExplosionSheet: true,
                SpriteScale: BattlePixelScale.Sprite);
        }

        if (isElite)
        {
            return new EnemyDeathVfxSpec(
                KnockbackDir: knockbackDir,
                KnockbackDistancePx: 14f,
                HopHeightPx: 4f,
                CorpseHoldSec: 2.4f,
                CorpseFadeSec: 0.50f,
                SparkCount: 8,
                SmokeBurstCount: 1,
                UseExplosionSheet: false,
                SpriteScale: BattlePixelScale.Sprite);
        }

        return new EnemyDeathVfxSpec(
            KnockbackDir: knockbackDir,
            KnockbackDistancePx: 12f,
            HopHeightPx: 4f,
            CorpseHoldSec: 2.0f,
            CorpseFadeSec: 0.45f,
            SparkCount: 5,
            SmokeBurstCount: 1,
            UseExplosionSheet: false,
            SpriteScale: BattlePixelScale.Sprite);
    }
}

/// <summary>伤害反馈细分分类（区分直击、持续 DoT 跳伤、破甲易伤增幅与元素反应爆发，严格零伤害数字）。</summary>
public enum DamageFeedbackKind
{
    DirectHit = 0,
    BurnDoT = 1,
    PoisonDoT = 2,
    VulnerableDirectHit = 3,
    ReactionBlast = 4,
}

/// <summary>伤害反馈表现规格（纯 C#，可直接单元测试）。</summary>
public readonly record struct DamageFeedbackSpec(
    DamageFeedbackKind Kind,
    bool TriggerCameraTrauma,
    bool TriggerFullHitFlash,
    bool PlayHitSound,
    string PrimaryColorHex,
    string SecondaryColorHex,
    float SmokeScaleMultiplier);

/// <summary>伤害反馈表现解析器（纯 C#，可脱离 Godot 单元测试）。</summary>
public static class DamageFeedbackResolver
{
    public static DamageFeedbackSpec Resolve(uint damageFlags, bool isCrit, bool isLocalTarget)
    {
        if ((damageFlags & (uint)DamageFeedbackFlag.DamageFeedbackDotBurn) != 0u)
        {
            return new DamageFeedbackSpec(
                DamageFeedbackKind.BurnDoT,
                TriggerCameraTrauma: false,
                TriggerFullHitFlash: false,
                PlayHitSound: false,
                PrimaryColorHex: "f97316",
                SecondaryColorHex: "fef08a",
                SmokeScaleMultiplier: 0.55f);
        }

        if ((damageFlags & (uint)DamageFeedbackFlag.DamageFeedbackDotPoison) != 0u)
        {
            return new DamageFeedbackSpec(
                DamageFeedbackKind.PoisonDoT,
                TriggerCameraTrauma: false,
                TriggerFullHitFlash: false,
                PlayHitSound: false,
                PrimaryColorHex: "4ade80",
                SecondaryColorHex: "dcfce7",
                SmokeScaleMultiplier: 0.55f);
        }

        if ((damageFlags & (uint)DamageFeedbackFlag.DamageFeedbackReactionBlast) != 0u)
        {
            return new DamageFeedbackSpec(
                DamageFeedbackKind.ReactionBlast,
                TriggerCameraTrauma: false,
                TriggerFullHitFlash: true,
                PlayHitSound: false,
                PrimaryColorHex: "e879f9",
                SecondaryColorHex: "fef08a",
                SmokeScaleMultiplier: 0.90f);
        }

        if (!isLocalTarget && (damageFlags & (uint)DamageFeedbackFlag.DamageFeedbackVulnerableAmp) != 0u)
        {
            return new DamageFeedbackSpec(
                DamageFeedbackKind.VulnerableDirectHit,
                TriggerCameraTrauma: true,
                TriggerFullHitFlash: true,
                PlayHitSound: true,
                PrimaryColorHex: "e879f9",
                SecondaryColorHex: "facc15",
                SmokeScaleMultiplier: 1.25f);
        }

        return new DamageFeedbackSpec(
            DamageFeedbackKind.DirectHit,
            TriggerCameraTrauma: true,
            TriggerFullHitFlash: true,
            PlayHitSound: true,
            PrimaryColorHex: isLocalTarget ? "ff6b6b" : (isCrit ? "fbbf24" : "ffe066"),
            SecondaryColorHex: "ffffff",
            SmokeScaleMultiplier: 1.0f);
    }
}

/// <summary>
/// 战斗特效与音效管理器：
/// - 战斗伤害不显示具体数字，仅以受击火花 / 暴击星爆 / 护盾蓝光与音效反馈
/// - 弹跳描边飘字（仅保留拾取 / 回血 / 回蓝 / 金币 / 商店 / 增益提示）
/// - Ninja Adventure FX 序列帧动画（斩击、爆发、治疗、烟尘火花）
/// - 音效统一通过 SoundComponent 播放，静默兼容无音频设备（headless）环境
/// </summary>
public partial class BattleVfxAndAudio : Node2D
{
    public const float BulletImpactSmokeScale = 0.75f;
    public const float ExplosiveImpactSmokeScale = 1.35f;
    private const int MaxCorpseRemnants = 24;
    private const string HitFlashShaderPath = "res://Shaders/HitFlash.gdshader";

    private readonly Dictionary<string, Texture2D?> _textureCache = new();
    private readonly Queue<EnemyCorpseRemnantNode> _corpseRemnants = new();
    private Shader? _hitFlashShader;
    private bool _hitFlashShaderLoaded;

    /// <summary>纯视觉微顿帧开关（由 BattleAtmosphereDirector 按帧同步，仅暂停瞬态特效动画，不影响网络同步）。</summary>
    public bool VisualFrozen { get; set; }

    private const string FxCircularSlash = "res://Textures/Ninja Adventure - Asset Pack/FX/Attack/CircularSlash/SpriteSheet.png";
    private const string FxSlashCurved = "res://Textures/Ninja Adventure - Asset Pack/FX/Attack/SlashCurved/SpriteSheet.png";
    private const string FxSlashDoubleCurved = "res://Textures/Ninja Adventure - Asset Pack/FX/Attack/SlashDoubleCurved/SpriteSheet.png";
    private const string FxCutX = "res://Textures/Ninja Adventure - Asset Pack/FX/Attack/CutX/SpriteSheet.png";
    private const string FxThunder = "res://Textures/Ninja Adventure - Asset Pack/FX/Elemental/Thunder/SpriteSheet.png";
    private const string FxMagicSparkCircle = "res://Textures/Ninja Adventure - Asset Pack/FX/Magic/Circle/SpriteSheetSpark.png";
    private const string FxMagicCircleWhite = "res://Textures/Ninja Adventure - Asset Pack/FX/Magic/Circle/SpriteSheetWhite.png";
    private const string FxMagicSpark = "res://Textures/Ninja Adventure - Asset Pack/FX/Magic/Spark/SpriteSheet.png";
    private const string FxMagicAura = "res://Textures/Ninja Adventure - Asset Pack/FX/Magic/Aura/SpriteSheet.png";
    private const string FxShieldBlue = "res://Textures/Ninja Adventure - Asset Pack/FX/Magic/Shield/SpriteSheetBlue.png";
    private const string FxExplosion = "res://Textures/Ninja Adventure - Asset Pack/FX/Elemental/Explosion/SpriteSheet.png";
    private const string FxSmoke = "res://Textures/Ninja Adventure - Asset Pack/FX/Smoke/Smoke/SpriteSheet.png";
    private const string FxSmokeCircular = "res://Textures/Ninja Adventure - Asset Pack/FX/Smoke/SmokeCircular/SpriteSheet.png";

    public override void _Ready()
    {
        ZIndex = 50;
    }

    public void SpawnDamagePopup(
        Vector2 godotPos,
        int damage,
        bool isLocalTarget,
        bool isCrit = false,
        int shieldAbsorbed = 0,
        uint damageFlags = 0u)
    {
        if (damage <= 0 && shieldAbsorbed > 0)
        {
            SpawnImpactEffect(godotPos, new Color("60a5fa"), false);
            SoundComponent.Instance?.PlaySound(SoundId.Hit);
            return;
        }

        var feedback = DamageFeedbackResolver.Resolve(damageFlags, isCrit, isLocalTarget);
        var primary = new Color(feedback.PrimaryColorHex);
        var secondary = new Color(feedback.SecondaryColorHex);

        switch (feedback.Kind)
        {
            case DamageFeedbackKind.BurnDoT:
                SpawnPixelSparks(godotPos + new Vector2(0f, -6f), -MathF.PI * 0.5f, primary, secondary, 3, 34f, 65f);
                return;

            case DamageFeedbackKind.PoisonDoT:
                SpawnPixelSparks(godotPos + new Vector2(0f, -6f), -MathF.PI * 0.5f, primary, secondary, 3, 30f, 65f);
                return;

            case DamageFeedbackKind.ReactionBlast:
                SpawnPixelSparks(godotPos, 0f, primary, secondary, 4, 52f, 360f);
                return;
        }

        var showCrit = isCrit && !isLocalTarget;
        if (shieldAbsorbed > 0)
            SpawnImpactEffect(godotPos, new Color("60a5fa"), false);

        if (showCrit)
        {
            SpawnPixelSparks(godotPos, 0f, new Color("fbbf24"), Colors.White, 8, 60f, 360f);
        }
        else
        {
            var impactColor = isLocalTarget ? new Color("ff6b6b") : new Color("ffe066");
            SpawnImpactEffect(godotPos, impactColor, false);
        }

        if (feedback.Kind == DamageFeedbackKind.VulnerableDirectHit)
        {
            SpawnPixelSparks(godotPos, 0f, primary, secondary, 6, 58f, 360f);
        }

        if (feedback.PlayHitSound)
            SoundComponent.Instance?.PlaySound(SoundId.Hit);
    }

    /// <summary>友方子弹穿过队友部署场域（战旗/棱镜/光盾）的即时强化闪烁与清脆音效。</summary>
    public void SpawnFieldPassSpark(Vector2 godotPos, uint newlyAddedEnhanceFlags, bool playChime)
    {
        if (!godotPos.IsFinite())
            return;

        Color primary;
        Color secondary;
        if ((newlyAddedEnhanceFlags & (uint)ProjectileEnhanceFlag.EnhanceFlagFlame) != 0u)
        {
            primary = new Color("fb923c");
            secondary = new Color("fef08a");
        }
        else if ((newlyAddedEnhanceFlags & (uint)ProjectileEnhanceFlag.EnhanceFlagThunder) != 0u)
        {
            primary = new Color("fde047");
            secondary = new Color("38bdf8");
        }
        else
        {
            primary = new Color("e879f9");
            secondary = new Color("faf5ff");
        }

        SpawnPixelSparks(godotPos, 0f, primary, secondary, 7, 54f, 360f);
        SpawnSpriteSheetFx(godotPos, FxMagicSpark, 4, 24f, 0f, primary, 1f);
        if (playChime)
            SoundComponent.Instance?.PlaySound(SoundId.Magic2);
    }

    /// <summary>反弹等离子球撞墙弹射火花与轻脆回弹音效。</summary>
    public void SpawnBounceSpark(Vector2 godotPos, Color color)
    {
        SpawnPixelSparks(godotPos, 0f, color, Colors.White, 6, 48f, 360f);
        SoundComponent.Instance?.PlaySound(SoundId.Bounce);
    }

    /// <summary>瞬时直线穿透光束特效（脉冲激光枪与重甲巨像激光等）：外发光 + 亮白核心 + 终点火花，支持交互物增幅与敌方/Boss 猩红金红配色。</summary>
    public void SpawnBeamEffect(
        Vector2 startGodot,
        Vector2 endGodot,
        uint enhanceFlags = 0u,
        bool isEnemyBeam = false,
        bool isBossBeam = false)
    {
        if (!startGodot.IsFinite() || !endGodot.IsFinite())
            return;

        var palette = BeamVfxResolver.Resolve(enhanceFlags, isEnemyBeam, isBossBeam);
        var outer = new Color(palette.OuterColorHex);
        var mid = new Color(palette.MidColorHex);
        var core = new Color(palette.CoreColorHex);
        var spark = new Color(palette.SparkColorHex);
        var duration = isBossBeam ? BeamVfxResolver.BossBeamDurationSec : BeamVfxResolver.DefaultBeamDurationSec;

        var beamNode = new BeamEffectNode(
            startGodot,
            endGodot,
            outer,
            mid,
            core,
            palette.DualTone,
            duration,
            palette.WidthMultiplier)
        {
            ZIndex = 49,
        };
        AddChild(beamNode);

        SpawnSparkBurst(endGodot, spark, isBossBeam ? 14 : 8, isBossBeam ? 38f : 28f);
        if (isBossBeam)
            SpawnSpriteSheetFx(endGodot, FxSmoke, 6, 22f, 0f, mid, BattlePixelScale.Sprite);
        SpawnSparkBurst(startGodot, mid, isBossBeam ? 8 : 4, isBossBeam ? 24f : 16f);

        if (isBossBeam)
        {
            SoundComponent.Instance?.PlaySound(SoundId.MeleeThunder);
            SoundComponent.Instance?.PlaySound(SoundId.Fireball);
        }
        else if (isEnemyBeam)
        {
            SoundComponent.Instance?.PlaySound(SoundId.MeleeLightsaber);
        }
        else
        {
            SoundComponent.Instance?.PlaySound(SoundId.MeleeLightsaber);
            if (palette.Scheme is BeamColorScheme.Thunder or BeamColorScheme.FlameThunder)
                SoundComponent.Instance?.PlaySound(SoundId.MeleeThunder);
            else if (palette.Scheme is BeamColorScheme.Flame or BeamColorScheme.FlameArcane)
                SoundComponent.Instance?.PlaySound(SoundId.Fireball);
        }
    }

    private readonly ActiveTelegraphTracker<AttackTelegraphNode> _activeTelegraphs = new();

    /// <summary>敌怪/Boss 攻击前摇预警（狙击红线 / 自爆预警圈 / 投掷落点圈 / 冲锋红带 / 巨像蓄力激光束）。按 sourceEntityId 建索引，支持死亡/眩晕即时撤销与切房统一清理。</summary>
    public void SpawnTelegraphEffect(
        TelegraphKind kind,
        Vector2 startGodot,
        Vector2 endGodot,
        float radiusOrWidthPx,
        float durationSec,
        uint sourceEntityId = 0u)
    {
        if (!TelegraphVfxResolver.TryResolve(kind, out var spec))
            return;
        if (!startGodot.IsFinite() || !endGodot.IsFinite())
            return;

        var duration = TelegraphVfxResolver.ResolveDurationSec(spec, durationSec);
        var safeSizePx = float.IsFinite(radiusOrWidthPx) && radiusOrWidthPx > 2f
            ? radiusOrWidthPx
            : spec.DefaultRadiusOrWidthTiles * 32f;

        var primary = new Color(spec.PrimaryColorHex);
        var secondary = new Color(spec.SecondaryColorHex);
        var core = new Color(spec.CoreColorHex);

        Action<AttackTelegraphNode>? onDispose = sourceEntityId != 0u
            ? finishedNode => _activeTelegraphs.Unregister(sourceEntityId, finishedNode)
            : null;

        var node = new AttackTelegraphNode(
            kind,
            startGodot,
            endGodot,
            safeSizePx,
            duration,
            primary,
            secondary,
            core,
            onDispose)
        {
            ZIndex = kind is TelegraphKind.TelegraphSniperLine or TelegraphKind.TelegraphColossusLaser ? 44 : 11,
        };
        if (sourceEntityId != 0u)
            _activeTelegraphs.Register(sourceEntityId, node);
        AddChild(node);

        if (spec.CueSound != SoundId.None)
            SoundComponent.Instance?.PlaySound(spec.CueSound);
    }

    /// <summary>撤销指定敌怪/Boss 发射的全部活跃前摇预警节点（源实体死亡或被眩晕打断时调用）。</summary>
    public int CancelTelegraphsBySource(uint sourceEntityId)
    {
        var nodes = _activeTelegraphs.CancelBySource(sourceEntityId);
        var cancelled = 0;
        for (var i = 0; i < nodes.Count; i++)
        {
            var node = nodes[i];
            if (!IsInstanceValid(node))
                continue;
            if (node.GetParent() == this)
                RemoveChild(node);
            if (!node.IsQueuedForDeletion())
                node.QueueFree();
            cancelled++;
        }
        return cancelled;
    }

    /// <summary>近战挥砍/前戳/360°震地重锤像素风特效（2× 像素预烘焙逐帧动画，严格对齐真实攻击范围与圆心角）、交互物增幅染色、消弹火花与差异化音效。</summary>
    public void SpawnMeleeEffect(
        Vector2 godotPos,
        float facingRadians,
        uint weaponId,
        SepCore.Definition.MeleeAttackStyle attackStyle,
        float rangePx,
        float arcDegOrHalfWidthPx,
        int destroyedBullets,
        int swingSign = 1,
        uint enhanceFlags = 0u)
    {
        var safeRange = float.IsFinite(rangePx) && rangePx > 8f ? rangePx : 52f;
        var safeSign = swingSign >= 0 ? 1 : -1;
        var enhanceVisual = ComboEventVfxResolver.ResolveMeleeEnhanceVisual(enhanceFlags);

        if (attackStyle == SepCore.Definition.MeleeAttackStyle.MeleeStyleSlam)
        {
            var slamNode = new QuakeSlamNode(safeRange, enhanceVisual, 0.34f)
            {
                Position = godotPos,
                ZIndex = 46,
                SelfModulate = new Color(1.38f, 1.38f, 1.38f, 1f),
            };
            AddChild(slamNode);

            var (slamPrimary, slamAccent) = enhanceVisual switch
            {
                MeleeEnhanceVisualKind.Flame => (new Color("f97316"), new Color("fef08a")),
                MeleeEnhanceVisualKind.Thunder => (new Color("38bdf8"), new Color("fde047")),
                MeleeEnhanceVisualKind.FlameThunder => (new Color("fb923c"), new Color("38bdf8")),
                _ => (new Color("f59e0b"), new Color("d6d3d1")),
            };
            SpawnSpriteSheetFx(godotPos, FxSmokeCircular, 8, 22f, 0f, slamPrimary, BattlePixelScale.Sprite);
            SpawnSpriteSheetFx(godotPos, FxSmoke, 6, 20f, 0f, new Color(slamPrimary.R, slamPrimary.G, slamPrimary.B, 0.72f), BattlePixelScale.Sprite);
            SpawnPixelSparks(godotPos, 0f, slamPrimary, slamAccent, 14, MathF.Min(82f, safeRange * 1.15f), 360f);

            if (enhanceVisual is MeleeEnhanceVisualKind.Thunder or MeleeEnhanceVisualKind.FlameThunder)
                SoundComponent.Instance?.PlaySound(SoundId.MeleeThunder);
            if (enhanceVisual is MeleeEnhanceVisualKind.Flame or MeleeEnhanceVisualKind.FlameThunder)
                SoundComponent.Instance?.PlaySound(SoundId.Fireball);
            else
                SoundComponent.Instance?.PlaySound(SoundId.MeleeSlash);
        }
        else if (attackStyle == SepCore.Definition.MeleeAttackStyle.MeleeStyleThrust)
        {
            var isThunder = weaponId == 14u;
            var halfWidth = float.IsFinite(arcDegOrHalfWidthPx) && arcDegOrHalfWidthPx > 4f
                ? arcDegOrHalfWidthPx
                : 14f;

            var frames = PixelMeleeVfxCache.GetThrustFrames(safeRange, halfWidth, isThunder, enhanceVisual);
            var thrustNode = new PixelMeleeFrameNode(frames.Textures, frames.PivotPx, 0.16f, facingRadians, 1, isAdditive: false)
            {
                Position = godotPos,
                ZIndex = 48,
                SelfModulate = (isThunder || enhanceVisual != MeleeEnhanceVisualKind.None)
                    ? new Color(1.48f, 1.48f, 1.48f, 1f)
                    : Colors.White,
            };
            AddChild(thrustNode);

            // 矛尖破风像素火星，标注真实最远打击点
            var tip = godotPos + Vector2.FromAngle(facingRadians) * safeRange;
            var (sparkColor, sparkAccent) = enhanceVisual switch
            {
                MeleeEnhanceVisualKind.Flame => (new Color("fb923c"), new Color("fef08a")),
                MeleeEnhanceVisualKind.Thunder => (new Color("38bdf8"), new Color("fde047")),
                MeleeEnhanceVisualKind.FlameThunder => (new Color("fb923c"), new Color("38bdf8")),
                _ => (isThunder ? new Color("7dd3fc") : new Color("fef08a"), Colors.White),
            };
            SpawnPixelSparks(tip, facingRadians, sparkColor, sparkAccent,
                (isThunder || enhanceVisual != MeleeEnhanceVisualKind.None) ? 9 : 5, 62f, 44f);

            if (isThunder || enhanceVisual is MeleeEnhanceVisualKind.Thunder or MeleeEnhanceVisualKind.FlameThunder)
                SoundComponent.Instance?.PlaySound(SoundId.MeleeThunder);
            SoundComponent.Instance?.PlaySound(SoundId.MeleeThrust);
        }
        else
        {
            var isLightsaber = weaponId == 12u;
            var arcDeg = float.IsFinite(arcDegOrHalfWidthPx) && arcDegOrHalfWidthPx > 15f
                ? arcDegOrHalfWidthPx
                : (isLightsaber ? 150f : 105f);

            var frames = PixelMeleeVfxCache.GetSlashFrames(safeRange, arcDeg, isLightsaber, enhanceVisual);
            var slashNode = new PixelMeleeFrameNode(frames.Textures, frames.PivotPx, 0.17f, facingRadians, safeSign, isAdditive: false)
            {
                Position = godotPos,
                ZIndex = 48,
                SelfModulate = (isLightsaber || enhanceVisual != MeleeEnhanceVisualKind.None)
                    ? new Color(1.48f, 1.48f, 1.48f, 1f)
                    : Colors.White,
            };
            AddChild(slashNode);

            // 沿挥砍外弧切线撒出干净的 2×2 像素火星
            var arcRad = arcDeg * (MathF.PI / 180f);
            var leadAngle = facingRadians + arcRad * 0.25f * safeSign;
            var tangentAngle = leadAngle + MathF.PI * 0.5f * safeSign;
            var arcPoint = godotPos + Vector2.FromAngle(leadAngle) * (safeRange * 0.88f);
            var (sparkMain, sparkAccent) = enhanceVisual switch
            {
                MeleeEnhanceVisualKind.Flame => (new Color("fb923c"), new Color("fef08a")),
                MeleeEnhanceVisualKind.Thunder => (new Color("38bdf8"), new Color("fde047")),
                MeleeEnhanceVisualKind.FlameThunder => (new Color("fb923c"), new Color("38bdf8")),
                _ => (isLightsaber ? new Color("7dd3fc") : new Color("e2e8f0"), isLightsaber ? new Color("fef08a") : Colors.White),
            };
            SpawnPixelSparks(arcPoint, tangentAngle, sparkMain, sparkAccent,
                enhanceVisual != MeleeEnhanceVisualKind.None ? 9 : 6, 52f, 56f);

            if (enhanceVisual is MeleeEnhanceVisualKind.Thunder or MeleeEnhanceVisualKind.FlameThunder)
                SoundComponent.Instance?.PlaySound(SoundId.MeleeThunder);
            SoundComponent.Instance?.PlaySound(isLightsaber ? SoundId.MeleeLightsaber : SoundId.MeleeSlash);
        }

        if (destroyedBullets > 0)
        {
            var sparkPos = godotPos + Vector2.FromAngle(facingRadians) * MathF.Min(safeRange * 0.72f, 56f);
            var sparkColor = new Color("fef08a");
            SpawnPixelSparks(sparkPos, facingRadians, sparkColor, new Color("38bdf8"), Math.Min(14, 6 + destroyedBullets * 2), 68f, 180f);
            SpawnSpriteSheetFx(sparkPos, FxMagicCircleWhite, 4, 24f, 0f, sparkColor, 1f);
            var label = destroyedBullets > 1 ? $"消弹×{destroyedBullets}" : "格挡!";
            SpawnFloatingText(sparkPos + new Vector2(0, -14f), label, sparkColor, 1.02f, lifetime: 0.55f, driftRange: 8f);
            SoundComponent.Instance?.PlaySound(SoundId.Deflect);
        }
    }

    /// <summary>多波次战斗房落雷预警：在每个刷怪点生成持续 delaySec 的地面预警圈、收缩内环与收尾闪光，并播放预警音效。</summary>
    public void SpawnWaveWarningEffects(IReadOnlyList<(Vector2 Position, bool IsElite)> points, float delaySec)
    {
        var duration = float.IsFinite(delaySec) && delaySec > 0.08f ? delaySec : 1.2f;
        for (var i = 0; i < points.Count; i++)
        {
            var (pos, isElite) = points[i];
            var telegraph = new WaveWarningTelegraphNode(
                duration,
                isElite,
                onStrike: () =>
                {
                    var strikeColor = isElite ? new Color("e879f9") : new Color("fb923c");
                    var accent = isElite ? new Color("facc15") : new Color("fef08a");
                    SpawnPixelSparks(pos, 0f, strikeColor, accent, isElite ? 12 : 8, isElite ? 76f : 58f, 360f);
                    SpawnSpriteSheetFx(pos, FxThunder, 8, 24f, 0f, strikeColor, BattlePixelScale.Sprite);
                })
            {
                Position = pos,
                ZIndex = 12,
            };
            AddChild(telegraph);
        }

        if (points.Count > 0)
            SoundComponent.Instance?.PlaySound(SoundId.MeleeThunder);
    }

    /// <summary>跨角色技能化学反应 / 团队救援 / 武器联动表现（纯非数字视觉特效与音效）。</summary>
    public void SpawnComboEffect(Vector2 godotPos, float radiusPx, ComboEventKind kind, Vector2? secondaryGodotPos = null)
    {
        if (!ComboEventVfxResolver.TryResolve(kind, out var info))
            return;

        var primary = new Color(info.PrimaryColorHex);
        var secondary = new Color(info.SecondaryColorHex);
        var safeRadius = float.IsFinite(radiusPx) && radiusPx > 16f ? radiusPx : 68f;

        switch (kind)
        {
            case ComboEventKind.ComboFlamePrismStorm:
                // 火奥超新星双色像素爆发
                SpawnSpriteSheetFx(godotPos, FxExplosion, 9, 22f, 0f, primary, BattlePixelScale.Sprite);
                SpawnSpriteSheetFx(godotPos, FxMagicSparkCircle, 6, 16f, 0f, secondary, BattlePixelScale.Sprite);
                SpawnPixelSparks(godotPos, 0f, primary, secondary, 18, 84f, 360f);
                SpawnFloatingText(godotPos + new Vector2(0f, -30f), info.BannerText, new Color("fef08a"), 1.22f, lifetime: 1.05f, driftRange: 6f);
                SoundComponent.Instance?.PlaySound(SoundId.Fireball);
                SoundComponent.Instance?.PlaySound(SoundId.Magic1);
                break;

            case ComboEventKind.ComboSanctuaryBastion:
                // 圣域金蓝护盾共鸣波
                SpawnSpriteSheetFx(godotPos, FxShieldBlue, 6, 16f, 0f, secondary, BattlePixelScale.Sprite);
                SpawnSpriteSheetFx(godotPos, FxMagicAura, 5, 14f, 0f, primary, BattlePixelScale.Sprite);
                SpawnPixelSparks(godotPos, 0f, primary, secondary, 14, 68f, 360f);
                SpawnFloatingText(godotPos + new Vector2(0f, -28f), info.BannerText, primary, 1.15f, lifetime: 0.95f, driftRange: 4f);
                SoundComponent.Instance?.PlaySound(SoundId.Magic2);
                break;

            case ComboEventKind.ComboExecutionChain:
                // 暗紫金处决十字爆环
                AddChild(new ExecutionCrossBurstNode(safeRadius * 0.95f, primary, secondary, 0.42f) { Position = godotPos, ZIndex = 52 });
                SpawnSpriteSheetFx(godotPos, FxCutX, 4, 18f, 0f, primary, BattlePixelScale.Sprite);
                SpawnPixelSparks(godotPos, 0f, secondary, primary, 16, 80f, 360f);
                SpawnFloatingText(godotPos + new Vector2(0f, -30f), info.BannerText, secondary, 1.20f, lifetime: 1.0f, driftRange: 6f);
                SoundComponent.Instance?.PlaySound(SoundId.Magic5);
                break;

            case ComboEventKind.ComboTeamRevive:
                // 圣金翠绿复活光柱
                AddChild(new RevivePillarNode(primary, secondary, 0.75f) { Position = godotPos, ZIndex = 52 });
                SpawnSpriteSheetFx(godotPos, FxMagicAura, 5, 14f, 0f, primary, BattlePixelScale.Sprite);
                SpawnPixelSparks(godotPos, 0f, secondary, primary, 12, 72f, 360f);
                SpawnFloatingText(godotPos + new Vector2(0f, -32f), info.BannerText, primary, 1.18f, lifetime: 1.05f, driftRange: 0f);
                SoundComponent.Instance?.PlaySound(SoundId.Heal);
                break;

            case ComboEventKind.ComboShockChain:
                // 青白锯齿连锁闪电弧 + 电击音效（不弹大横幅、无伤害数字）
                if (!float.IsFinite(godotPos.X) || !float.IsFinite(godotPos.Y))
                    break;
                var validSecondary = secondaryGodotPos.HasValue
                    && ComboEventVfxResolver.HasValidShockChainArc(
                        new BattleVec2(godotPos.X, godotPos.Y),
                        new BattleVec2(secondaryGodotPos.Value.X, secondaryGodotPos.Value.Y))
                    ? secondaryGodotPos
                    : null;
                AddChild(new ShockChainArcNode(godotPos, validSecondary, safeRadius, primary, secondary, 0.24f) { ZIndex = 51 });
                SpawnPixelSparks(godotPos, 0f, secondary, primary, 6, 52f, 360f);
                if (validSecondary.HasValue)
                    SpawnPixelSparks(validSecondary.Value, 0f, primary, secondary, 6, 52f, 360f);
                SoundComponent.Instance?.PlaySound(SoundId.MeleeThunder);
                break;

            case ComboEventKind.ComboGravityPull:
                // 深紫向心坍缩引力核 + 空间音效（无伤害数字）
                AddChild(new GravityImplosionNode(safeRadius, primary, secondary, 0.36f) { Position = godotPos, ZIndex = 47 });
                SpawnPixelSparks(godotPos, 0f, secondary, primary, 10, 58f, 360f);
                SoundComponent.Instance?.PlaySound(SoundId.Magic5);
                break;

            case ComboEventKind.ComboAllyHeal:
                // 翠绿圣光像素十字 + 治疗音效（绝无伤害数字）
                AddChild(new AllyHealCrossNode(MathF.Min(safeRadius, 46f), primary, secondary, 0.42f) { Position = godotPos, ZIndex = 51 });
                SpawnPixelSparks(godotPos, 0f, secondary, primary, 8, 52f, 360f);
                SoundComponent.Instance?.PlaySound(SoundId.Heal);
                break;

            case ComboEventKind.ComboChargerWallStun:
                // 橙黄撞墙碎石爆尘 + 战术轻提示（绝无伤害数字）
                SpawnPixelSparks(godotPos, 0f, primary, new Color("a8a29e"), 16, 80f, 360f);
                SpawnSpriteSheetFx(godotPos, FxSmoke, 6, 20f, 0f, new Color(primary.R, primary.G, primary.B, 0.85f), BattlePixelScale.Sprite);
                SpawnFloatingText(godotPos + new Vector2(0f, -28f), info.BannerText, secondary, 1.15f, lifetime: 0.95f, driftRange: 4f);
                SoundComponent.Instance?.PlaySound(SoundId.MeleeSlash);
                SoundComponent.Instance?.PlaySound(SoundId.Hit);
                break;

            case ComboEventKind.ComboHiveCrystalsBroken:
                // 紫金破盾爆发 + 核心瘫痪反馈（绝无伤害数字）
                SpawnSpriteSheetFx(godotPos, FxMagicCircleWhite, 4, 18f, 0f, primary, BattlePixelScale.Sprite);
                SpawnSpriteSheetFx(godotPos, FxMagicSparkCircle, 6, 16f, 0f, primary, BattlePixelScale.Sprite);
                SpawnSpriteSheetFx(godotPos, FxExplosion, 9, 22f, 0f, secondary, BattlePixelScale.Sprite);
                SpawnPixelSparks(godotPos, 0f, primary, secondary, 20, 92f, 360f);
                SpawnFloatingText(godotPos + new Vector2(0f, -34f), "核心瘫痪！", secondary, 1.24f, lifetime: 1.15f, driftRange: 4f);
                SoundComponent.Instance?.PlaySound(SoundId.Magic5);
                SoundComponent.Instance?.PlaySound(SoundId.Magic1);
                break;

            case ComboEventKind.ComboTwinShieldBreak:
                // 冰火双色共鸣爆发 + 双子共鸣变动反馈（绝无伤害数字）
                SpawnSpriteSheetFx(godotPos, FxMagicAura, 5, 16f, 0f, primary, BattlePixelScale.Sprite);
                SpawnSpriteSheetFx(godotPos, FxShieldBlue, 6, 16f, 0f, secondary, BattlePixelScale.Sprite);
                SpawnPixelSparks(godotPos, 0f, primary, secondary, 16, 78f, 360f);
                SpawnFloatingText(godotPos + new Vector2(0f, -30f), info.BannerText, new Color("fef08a"), 1.16f, lifetime: 1.0f, driftRange: 4f);
                SoundComponent.Instance?.PlaySound(SoundId.Magic2);
                SoundComponent.Instance?.PlaySound(SoundId.Fireball);
                break;

            case ComboEventKind.ComboElementShatter:
                // 冰晶破盾碎裂（纯非数字像素爆发与音效）
                SpawnSpriteSheetFx(godotPos, FxShieldBlue, 6, 20f, 0f, primary, BattlePixelScale.Sprite);
                SpawnSpriteSheetFx(godotPos, FxMagicSparkCircle, 6, 18f, 0f, secondary, BattlePixelScale.Sprite);
                SpawnPixelSparks(godotPos, 0f, secondary, primary, 16, 82f, 360f);
                SpawnFloatingText(godotPos + new Vector2(0f, -26f), info.BannerText, secondary, 1.12f, lifetime: 1.08f, driftRange: 5f);
                SoundComponent.Instance?.PlaySound(SoundId.Magic2);
                SoundComponent.Instance?.PlaySound(SoundId.Hit);
                break;

            case ComboEventKind.ComboElementVenomBlast:
                // 毒火剧烈爆燃（双色像素爆炸 + 毒烟，绝无伤害数字）
                SpawnSpriteSheetFx(godotPos, FxExplosion, 9, 22f, 0f, secondary, BattlePixelScale.Sprite);
                SpawnSpriteSheetFx(godotPos, FxSmokeCircular, 8, 18f, 0f, primary, BattlePixelScale.Sprite);
                SpawnPixelSparks(godotPos, 0f, primary, secondary, 18, 88f, 360f);
                SpawnFloatingText(godotPos + new Vector2(0f, -26f), info.BannerText, primary, 1.14f, lifetime: 1.08f, driftRange: 5f);
                SoundComponent.Instance?.PlaySound(SoundId.Fireball);
                SoundComponent.Instance?.PlaySound(SoundId.Magic1);
                break;

            case ComboEventKind.ComboElementOverload:
                // 雷火电磁过载（雷暴 + 火焰像素爆发，绝无伤害数字）
                SpawnSpriteSheetFx(godotPos, FxThunder, 8, 22f, 0f, secondary, BattlePixelScale.Sprite);
                SpawnSpriteSheetFx(godotPos, FxExplosion, 9, 22f, 0f, primary, BattlePixelScale.Sprite);
                SpawnPixelSparks(godotPos, 0f, primary, secondary, 18, 86f, 360f);
                SpawnFloatingText(godotPos + new Vector2(0f, -26f), info.BannerText, new Color("fef08a"), 1.14f, lifetime: 1.08f, driftRange: 5f);
                SoundComponent.Instance?.PlaySound(SoundId.MeleeThunder);
                SoundComponent.Instance?.PlaySound(SoundId.Fireball);
                break;
        }
    }

    private void SpawnPixelSparks(Vector2 pos, float dirRad, Color mainColor, Color accentColor, int count, float maxSpeed, float spreadDeg)
    {
        var node = new PixelSparkNode(dirRad, mainColor, accentColor, count, maxSpeed, spreadDeg)
        {
            Position = pos,
            ZIndex = 49,
        };
        AddChild(node);
    }

    public void SpawnImpactEffect(Vector2 godotPos, Color color, bool big = false)
    {
        var smokeScale = big ? ExplosiveImpactSmokeScale : BulletImpactSmokeScale;
        SpawnSpriteSheetFx(godotPos, FxSmoke, 6, 22f, 0f, new Color(color.R, color.G, color.B, 0.85f), smokeScale);
        SpawnPixelSparks(godotPos, 0f, color, Colors.White, big ? 8 : 5, big ? 64f : 44f, 360f);
    }

    /// <summary>
    /// 敌怪/Boss 像素化击杀特效（参考《元气骑士》：零向量扩散环、2× 整数像素缩放、烟雾序列帧零旋转）：
    /// - 闪白击退小跳残骸（挂于地面 Z=2，最多保留 24 具 FIFO 淘汰）；
    /// - 2× FxSmoke 序列帧烟尘（Boss 额外叠加中心 FxExplosion + 偏移双烟雾 + 爆炸音效）；
    /// - 2×2 像素网格对齐火星。
    /// </summary>
    public void SpawnEnemyDeathEffect(
        Vector2 godotPos,
        bool isBoss,
        bool isElite,
        EnemyCorpseSpriteSnapshot? spriteSnapshot,
        Vector2? attackerGodotPos = null)
    {
        if (!godotPos.IsFinite())
            return;

        var spec = EnemyDeathVfxResolver.Resolve(isBoss, isElite, godotPos, attackerGodotPos);

        if (spriteSnapshot is { Texture: not null } snap)
        {
            PruneAndCapCorpseRemnants();
            var corpse = new EnemyCorpseRemnantNode(godotPos, spec, snap, LoadHitFlashShader())
            {
                ZAsRelative = false,
                ZIndex = 2,
            };
            _corpseRemnants.Enqueue(corpse);
            AddChild(corpse);
        }

        // 像素烟雾序列帧（严格 0° 旋转、2× 整数像素缩放）
        var smokeTint = new Color(0.92f, 0.94f, 0.98f, 0.90f);
        SpawnSpriteSheetFx(godotPos, FxSmoke, 6, 22f, 0f, smokeTint, BattlePixelScale.Sprite);
        if (spec.UseExplosionSheet)
        {
            SpawnSpriteSheetFx(godotPos, FxExplosion, 9, 22f, 0f, Colors.White, BattlePixelScale.Sprite);
            SpawnSpriteSheetFx(godotPos + new Vector2(-14f, -8f), FxSmoke, 6, 22f, 0f, smokeTint, BattlePixelScale.Sprite);
            SpawnSpriteSheetFx(godotPos + new Vector2(14f, 8f), FxSmoke, 6, 22f, 0f, smokeTint, BattlePixelScale.Sprite);
            SoundComponent.Instance?.PlaySound(SoundId.Fireball);

            // Boss 击杀二段/三段延迟连环像素爆散（纯视觉，不动 Engine.TimeScale）
            AddChild(new DelayedBurstNode(0.10f, () =>
            {
                SpawnSpriteSheetFx(godotPos + new Vector2(-18f, -12f), FxExplosion, 9, 24f, 0f, new Color("fde047"), BattlePixelScale.Sprite);
                SpawnPixelSparks(godotPos + new Vector2(-18f, -12f), 0f, new Color("fb923c"), Colors.White, 10, 74f, 360f);
                SoundComponent.Instance?.PlaySound(SoundId.Fireball);
            }));
            AddChild(new DelayedBurstNode(0.22f, () =>
            {
                SpawnSpriteSheetFx(godotPos + new Vector2(18f, 10f), FxExplosion, 9, 24f, 0f, new Color("fb923c"), BattlePixelScale.Sprite);
                SpawnPixelSparks(godotPos + new Vector2(18f, 10f), 0f, new Color("fef08a"), new Color("f97316"), 12, 82f, 360f);
                SoundComponent.Instance?.PlaySound(SoundId.Fireball);
            }));
        }

        // 2×2 像素网格对齐火星
        var (sparkMain, sparkAccent) = (isBoss || isElite)
            ? (new Color("fef08a"), new Color("fb923c"))
            : (new Color("f8fafc"), new Color("cbd5e1"));
        SpawnPixelSparks(
            godotPos,
            spec.KnockbackDir.Angle(),
            sparkMain,
            sparkAccent,
            spec.SparkCount,
            isBoss ? 72f : 56f,
            isBoss ? 160f : 110f);
    }

    /// <summary>
    /// 弹道碰墙销毁时的极短末段滑行（≤60ms）：让子弹视觉上完整触碰墙面后再在墙面落点爆发烟尘与火花，
    /// 避免在墙前留白处突然消失并弹出命中特效。
    /// </summary>
    public void SpawnProjectileTerminalImpact(
        Vector2 startPos,
        Vector2 impactPos,
        float rotation,
        uint configId,
        Color coreColor,
        bool big,
        float speedPxPerSec)
    {
        var dist = startPos.DistanceTo(impactPos);
        if (!float.IsFinite(dist) || dist <= 4f)
        {
            SpawnImpactEffect(impactPos, coreColor, big);
            return;
        }

        var safeSpeed = float.IsFinite(speedPxPerSec) && speedPxPerSec > 32f ? speedPxPerSec : 576f;
        var duration = Math.Clamp(dist / safeSpeed, 0.012f, 0.06f);
        var proj = GameCatalog.IsLoaded && GameCatalog.TryGetProjectile(configId, out var cfg) ? cfg : null;
        var radius = proj?.VisualRadiusPx ?? 4.2f;
        var elongated = proj?.Elongated ?? true;
        var lengthScale = proj?.LengthScale ?? 3.2f;
        var glowHex = proj?.GlowColorHex ?? "f7b731";
        var glowColor = new Color(glowHex);
        glowColor = new Color(glowColor.R, glowColor.G, glowColor.B, 0.55f);

        var glide = new TerminalProjectileGlideNode(
            startPos,
            impactPos,
            duration,
            rotation,
            radius,
            elongated,
            lengthScale,
            coreColor,
            glowColor,
            () => SpawnImpactEffect(impactPos, coreColor, big));
        AddChild(glide);
    }

    /// <summary>矿石受击/击碎时的金色（金币矿 201）或蓝色（能量矿 202）晶簇碎屑粒子特效。</summary>
    public void SpawnOreDebrisEffect(Vector2 godotPos, bool isEnergyOre, bool destroyed)
        => SpawnDestructibleDebrisEffect(
            godotPos,
            isEnergyOre ? GameCatalog.DestructibleConfigEnergyOre : GameCatalog.DestructibleConfigGoldOre,
            destroyed);

    /// <summary>可破坏场景实体受击/击碎碎屑粒子（201 金币矿 / 202 能量矿 / 203 虚空水晶 / 204 巨像掩体巨石）。</summary>
    public void SpawnDestructibleDebrisEffect(Vector2 godotPos, uint configId, bool destroyed)
    {
        var (primaryHex, brightHex) = DestructibleVisualResolver.ResolveDebrisColors(configId);
        var primary = new Color(primaryHex);
        var bright = new Color(brightHex);

        SpawnPixelSparks(godotPos, 0f, primary, bright, destroyed ? 16 : 8, destroyed ? 76f : 48f, 360f);

        if (destroyed)
        {
            SpawnSpriteSheetFx(godotPos, FxSmoke, 6, 20f, 0f, new Color(primary.R, primary.G, primary.B, 0.78f), BattlePixelScale.Sprite);
            if (configId == GameCatalog.DestructibleConfigVoidCrystal)
                SpawnSpriteSheetFx(godotPos, FxMagicSparkCircle, 6, 20f, 0f, primary, BattlePixelScale.Sprite);
            SoundComponent.Instance?.PlaySound(configId == GameCatalog.DestructibleConfigVoidCrystal ? SoundId.Magic5 : SoundId.Buff);
        }
    }

    /// <summary>地牢商店展台购买成功时的金光火花与飘字反馈。</summary>
    public void SpawnShopPurchaseEffect(Vector2 godotPos, uint shopPrice)
    {
        var gold = new Color("fbbf24");
        SpawnPixelSparks(godotPos, 0f, gold, new Color("fef08a"), 10, 62f, 360f);
        SpawnSpriteSheetFx(godotPos, FxMagicSpark, 9, 22f, 0f, gold, BattlePixelScale.Sprite);
        SpawnSpriteSheetFx(godotPos, FxMagicAura, 5, 16f, 0f, gold, BattlePixelScale.Sprite);
        var label = shopPrice > 0 ? $"购买 -{shopPrice}G" : "已购买!";
        SpawnFloatingText(godotPos + new Vector2(0, -24), label, new Color("fde047"), 1.05f);
        SoundComponent.Instance?.PlaySound(SoundId.Buff);
    }

    /// <summary>
    /// 轻量世界空间提示飘字公共能力（无伤害音效、轻柔上浮）。
    /// 注：防误拾/购买拒绝文案统一由 HUD 底部居中 <c>%SoftHintPanel</c> 承载，不在 <c>OnPickupRejected</c> 中重复调用本方法。
    /// </summary>
    public void SpawnSoftHintPopup(Vector2 godotPos, string text, string colorHex)
    {
        if (string.IsNullOrWhiteSpace(text))
            return;

        var color = string.IsNullOrWhiteSpace(colorHex)
            ? new Color("e2e8f0")
            : new Color(colorHex);
        SpawnFloatingText(
            godotPos + new Vector2(0, -28f),
            text,
            color,
            scale: 1.0f,
            lifetime: 1.05f,
            driftRange: 0f);
    }

    public void SpawnHealOrBuffPopup(
        Vector2 godotPos,
        int healedHp,
        uint itemConfigId,
        uint newWeaponId = 0,
        int restoredEnergy = 0,
        uint goldGained = 0)
    {
        var entries = PickupPopupResolver.Resolve(healedHp, itemConfigId, newWeaponId, restoredEnergy, goldGained);
        if (entries.Count == 0)
            return;

        if (itemConfigId == GameCatalog.PickupConfigRestorePotion && healedHp > 0 && restoredEnergy > 0)
        {
            var restoreColor = new Color("c084fc");
            SpawnSpriteSheetFx(godotPos, FxMagicSpark, 9, 22f, 0f, restoreColor, BattlePixelScale.Sprite);
            SpawnPixelSparks(godotPos, 0f, restoreColor, Colors.White, 8, 56f, 360f);
        }

        var playedHealSfx = false;
        var yOffset = -18f;
        foreach (var entry in entries)
        {
            var color = new Color(entry.ColorHex);
            switch (entry.Kind)
            {
                case PickupPopupKind.Weapon:
                    SpawnFloatingText(godotPos + new Vector2(0, yOffset - 2f), entry.Text, color, entry.Scale);
                    SpawnSpriteSheetFx(godotPos, FxMagicSpark, 9, 22f, 0f, color, BattlePixelScale.Sprite);
                    SpawnSpriteSheetFx(godotPos, FxMagicAura, 5, 16f, 0f, color, BattlePixelScale.Sprite);
                    SpawnPixelSparks(godotPos, 0f, color, Colors.White, 8, 58f, 360f);
                    SoundComponent.Instance?.PlaySound(SoundId.Buff);
                    yOffset -= 16f;
                    break;
                case PickupPopupKind.Gold:
                    SpawnFloatingText(godotPos + new Vector2(0, yOffset), entry.Text, color, entry.Scale);
                    SpawnPixelSparks(godotPos, 0f, color, new Color("fef08a"), 6, 48f, 360f);
                    SoundComponent.Instance?.PlaySound(SoundId.Buff);
                    yOffset -= 16f;
                    break;
                case PickupPopupKind.Heal:
                    SpawnFloatingText(godotPos + new Vector2(0, yOffset), entry.Text, color, entry.Scale);
                    SpawnSpriteSheetFx(godotPos, FxMagicAura, 5, 16f, 0f, color, BattlePixelScale.Sprite);
                    if (!playedHealSfx)
                    {
                        SoundComponent.Instance?.PlaySound(SoundId.Heal);
                        playedHealSfx = true;
                    }
                    yOffset -= 16f;
                    break;
                case PickupPopupKind.Energy:
                    SpawnFloatingText(godotPos + new Vector2(0, yOffset), entry.Text, color, entry.Scale);
                    SpawnSpriteSheetFx(godotPos, FxMagicAura, 5, 16f, 0f, color, BattlePixelScale.Sprite);
                    if (!playedHealSfx)
                    {
                        SoundComponent.Instance?.PlaySound(SoundId.Heal);
                        playedHealSfx = true;
                    }
                    yOffset -= 16f;
                    break;
                case PickupPopupKind.Buff:
                    SpawnFloatingText(godotPos + new Vector2(0, yOffset), entry.Text, color, entry.Scale);
                    SpawnSpriteSheetFx(godotPos, FxMagicAura, 5, 16f, 0f, color, BattlePixelScale.Sprite);
                    SoundComponent.Instance?.PlaySound(SoundId.Buff);
                    yOffset -= 16f;
                    break;
                case PickupPopupKind.Chest:
                    SpawnFloatingText(godotPos + new Vector2(0, yOffset - 4f), entry.Text, color, entry.Scale, lifetime: 0.92f);
                    SpawnPixelSparks(godotPos, 0f, color, new Color("fef08a"), 12, 68f, 360f);
                    SpawnSpriteSheetFx(godotPos, FxMagicSpark, 9, 22f, 0f, color, BattlePixelScale.Sprite);
                    SpawnSpriteSheetFx(godotPos, FxMagicAura, 5, 16f, 0f, color, BattlePixelScale.Sprite);
                    SoundComponent.Instance?.PlaySound(SoundId.Buff);
                    yOffset -= 18f;
                    break;
            }
        }
    }

    public void SpawnSkillEffect(Vector2 godotPos, float facingRadians, uint skillId = 1)
    {
        var skill = GameCatalog.GetSkill(skillId);
        var color = new Color(skill.VfxColorHex);
        switch (skill.Id)
        {
            case 1: // 骑士：烈焰战旗
                SpawnSpriteSheetFx(godotPos, FxMagicAura, 5, 16f, 0f, color, BattlePixelScale.Sprite);
                SpawnSpriteSheetFx(godotPos, FxExplosion, 9, 24f, 0f, new Color("fb923c"), BattlePixelScale.Sprite);
                SpawnPixelSparks(godotPos, 0f, new Color("fef08a"), new Color("fb923c"), 10, 62f, 360f);
                SpawnFloatingText(godotPos + new Vector2(0, -24), skill.PopupText, color, 1.12f);
                SoundComponent.Instance?.PlaySound(SoundId.Fireball);
                break;
            case 2: // 游侠：弱点信标
                SpawnSpriteSheetFx(godotPos + Vector2.FromAngle(facingRadians) * 14f, FxSlashCurved, 4, 22f, facingRadians, color, BattlePixelScale.Sprite);
                SpawnSpriteSheetFx(godotPos, FxMagicAura, 5, 16f, 0f, new Color("fde047"), BattlePixelScale.Sprite);
                SpawnFloatingText(godotPos + new Vector2(0, -24), skill.PopupText, color, 1.10f);
                SoundComponent.Instance?.PlaySound(SoundId.Skill);
                break;
            case 3: // 法师：奥术棱镜
                SpawnSpriteSheetFx(godotPos, FxMagicSparkCircle, 6, 18f, 0f, color, BattlePixelScale.Sprite);
                SpawnSpriteSheetFx(godotPos, FxExplosion, 9, 24f, 0f, new Color("e879f9"), BattlePixelScale.Sprite);
                SpawnFloatingText(godotPos + new Vector2(0, -24), skill.PopupText, color, 1.15f);
                SoundComponent.Instance?.PlaySound(SoundId.Magic1);
                break;
            case 4: // 牧师：共鸣圣光阵
                SpawnSpriteSheetFx(godotPos, FxMagicSparkCircle, 6, 16f, 0f, color, BattlePixelScale.Sprite);
                SpawnSpriteSheetFx(godotPos, FxMagicAura, 5, 16f, 0f, new Color("fef08a"), BattlePixelScale.Sprite);
                SpawnFloatingText(godotPos + new Vector2(0, -24), skill.PopupText, color, 1.10f);
                SoundComponent.Instance?.PlaySound(SoundId.Heal);
                break;
            case 5: // 圣骑士：单向转换光盾
                SpawnSpriteSheetFx(godotPos, FxShieldBlue, 6, 16f, 0f, color, BattlePixelScale.Sprite);
                SpawnPixelSparks(godotPos, 0f, new Color("bae6fd"), Colors.White, 8, 56f, 360f);
                SpawnFloatingText(godotPos + new Vector2(0, -24), skill.PopupText, color, 1.12f);
                SoundComponent.Instance?.PlaySound(SoundId.Magic2);
                break;
            case 6: // 刺客：暗影裂隙
                SpawnSpriteSheetFx(godotPos + Vector2.FromAngle(facingRadians) * 18f, FxCutX, 4, 22f, facingRadians, color, BattlePixelScale.Sprite);
                SpawnSpriteSheetFx(godotPos, FxCircularSlash, 4, 20f, facingRadians, new Color("f43f5e"), BattlePixelScale.Sprite);
                SpawnPixelSparks(godotPos, 0f, new Color("fda4af"), new Color("f43f5e"), 9, 62f, 360f);
                SpawnFloatingText(godotPos + new Vector2(0, -24), skill.PopupText, color, 1.12f);
                SoundComponent.Instance?.PlaySound(SoundId.Magic5);
                break;
            default:
                var slashOffset = Vector2.FromAngle(facingRadians) * 18f;
                SpawnSpriteSheetFx(godotPos + slashOffset, FxSlashCurved, 4, 22f, facingRadians, color, BattlePixelScale.Sprite);
                SpawnSpriteSheetFx(godotPos, FxCircularSlash, 4, 20f, facingRadians, new Color("bae6fd"), BattlePixelScale.Sprite);
                SpawnFloatingText(godotPos + new Vector2(0, -24), skill.PopupText, color, 1.1f);
                SoundComponent.Instance?.PlaySound(skill.HealHp > 0 || skill.HealShield > 0 ? SoundId.Heal : SoundId.Skill);
                break;
        }
    }

    public void PlayShootSfx() => SoundComponent.Instance?.PlaySound(SoundId.Shoot);
    public void PlayDoorOpenSfx() => SoundComponent.Instance?.PlaySound(SoundId.DoorOpen);
    public void PlayResultSfx(bool victory) => SoundComponent.Instance?.PlaySound(victory ? SoundId.Victory : SoundId.Defeat);

    /// <summary>切房或清空战场时释放全部瞬态视觉特效子节点（飘字/光环/火花/序列帧等）。</summary>
    public void ClearTransientEffects()
    {
        _activeTelegraphs.Clear();
        _corpseRemnants.Clear();
        foreach (var child in GetChildren())
        {
            if (!IsInstanceValid(child))
                continue;
            if (child.GetParent() == this)
                RemoveChild(child);
            if (!child.IsQueuedForDeletion())
                child.QueueFree();
        }
    }

    private void SpawnFloatingText(Vector2 pos, string text, Color color, float scale = 1f, float lifetime = 0.72f, float driftRange = 14f)
    {
        var popup = new FloatingTextNode(text, color, scale, lifetime, driftRange) { Position = pos };
        AddChild(popup);
    }

    private void SpawnSparkBurst(Vector2 pos, Color color, int count, float speed)
    {
        var burst = new SparkBurstNode(color, count, speed) { Position = pos };
        AddChild(burst);
    }

    private static float Snap2(float v) => MathF.Round(v * 0.5f) * 2f;

    private static Vector2 Snap2(Vector2 p) => new(Snap2(p.X), Snap2(p.Y));

    /// <summary>多人化学反应瞬间的高光双色共鸣连携弧（连接触发者与搭档至反应核心，0.42s HDR 发光）。</summary>
    public void SpawnCoopResonanceTether(
        Vector2 actorPos,
        Vector2 epicenterPos,
        Color primary,
        Color secondary,
        Vector2? partnerPos = null)
    {
        if (!actorPos.IsFinite() || !epicenterPos.IsFinite())
            return;

        var validPartner = partnerPos.HasValue && partnerPos.Value.IsFinite() ? partnerPos : null;
        var tether = new CoopResonanceTetherNode(actorPos, epicenterPos, validPartner, primary, secondary, 0.42f)
        {
            ZIndex = 53,
            SelfModulate = new Color(1.70f, 1.70f, 1.70f, 1f),
        };
        AddChild(tether);
    }

    private void SpawnSpriteSheetFx(Vector2 pos, string texturePath, int hframes, float fps, float rotation, Color tint, float scale = BattlePixelScale.Sprite)
    {
        var tex = LoadCachedTexture(texturePath);
        if (tex == null)
            return;

        var isEnergySheet = texturePath == FxExplosion
            || texturePath == FxThunder
            || texturePath == FxMagicSpark
            || texturePath == FxMagicSparkCircle
            || texturePath == FxShieldBlue;
        var fx = new SpriteSheetFxNode(tex, hframes, fps, rotation, tint, scale)
        {
            Position = pos,
            SelfModulate = isEnergySheet ? new Color(1.45f, 1.45f, 1.45f, 1f) : Colors.White,
        };
        AddChild(fx);
    }

    private Texture2D? LoadCachedTexture(string resourcePath)
    {
        if (_textureCache.TryGetValue(resourcePath, out var cached))
            return cached;

        var tex = ResourceLoader.Exists(resourcePath) ? GD.Load<Texture2D>(resourcePath) : null;
        _textureCache[resourcePath] = tex;
        return tex;
    }

    private Shader? LoadHitFlashShader()
    {
        if (_hitFlashShaderLoaded)
            return _hitFlashShader;

        _hitFlashShaderLoaded = true;
        _hitFlashShader = ResourceLoader.Exists(HitFlashShaderPath)
            ? GD.Load<Shader>(HitFlashShaderPath)
            : null;
        return _hitFlashShader;
    }

    private void PruneAndCapCorpseRemnants()
    {
        var existingCount = _corpseRemnants.Count;
        for (var i = 0; i < existingCount; i++)
        {
            var candidate = _corpseRemnants.Dequeue();
            if (IsInstanceValid(candidate) && !candidate.IsQueuedForDeletion())
                _corpseRemnants.Enqueue(candidate);
        }

        while (_corpseRemnants.Count >= MaxCorpseRemnants)
        {
            var oldest = _corpseRemnants.Dequeue();
            if (!IsInstanceValid(oldest))
                continue;
            if (oldest.GetParent() == this)
                RemoveChild(oldest);
            if (!oldest.IsQueuedForDeletion())
                oldest.QueueFree();
        }
    }

    /// <summary>敌怪死亡像素残骸节点：0.08s 击退小跳（2px 网格对齐）+ 0.06s 闪白 + 暗灰紫色留存 + 线性淡出销毁。</summary>
    private sealed partial class EnemyCorpseRemnantNode : Node2D
    {
        private const float KnockbackDurationSec = 0.08f;
        private const float WhiteFlashDurationSec = 0.06f;
        private static readonly Color CorpseTint = new(0.38f, 0.36f, 0.42f, 0.88f);

        private readonly Vector2 _origin;
        private readonly EnemyDeathVfxSpec _spec;
        private readonly Sprite2D _sprite;
        private readonly ShaderMaterial? _flashMaterial;
        private readonly Color _settledModulate;
        private readonly float _fadeStartSec;
        private readonly float _totalDurationSec;
        private float _elapsed;

        public EnemyCorpseRemnantNode(
            Vector2 origin,
            EnemyDeathVfxSpec spec,
            EnemyCorpseSpriteSnapshot snap,
            Shader? hitFlashShader)
        {
            _origin = origin;
            _spec = spec;
            Position = SnapToPixelGrid(origin);

            var tinted = CorpseTint * snap.Tint;
            _settledModulate = new Color(tinted.R, tinted.G, tinted.B, CorpseTint.A);
            _fadeStartSec = KnockbackDurationSec + MathF.Max(0f, spec.CorpseHoldSec);
            _totalDurationSec = _fadeStartSec + MathF.Max(0.05f, spec.CorpseFadeSec);

            var hframes = Math.Max(1, snap.Hframes);
            var vframes = Math.Max(1, snap.Vframes);
            var maxFrame = Math.Max(0, hframes * vframes - 1);
            _sprite = new Sprite2D
            {
                Texture = snap.Texture,
                Hframes = hframes,
                Vframes = vframes,
                Frame = Math.Clamp(snap.Frame, 0, maxFrame),
                FlipH = snap.FlipH,
                TextureFilter = TextureFilterEnum.Nearest,
                Scale = new Vector2(spec.SpriteScale, spec.SpriteScale),
                Rotation = 0f,
            };

            if (hitFlashShader != null)
            {
                _flashMaterial = new ShaderMaterial { Shader = hitFlashShader };
                _flashMaterial.SetShaderParameter("flash_amount", 1.0f);
                _sprite.Material = _flashMaterial;
                _sprite.Modulate = new Color(_settledModulate.R, _settledModulate.G, _settledModulate.B, 1.0f);
            }
            else
            {
                _sprite.Modulate = Colors.White;
            }

            AddChild(_sprite);
        }

        public override void _Process(double delta)
        {
            _elapsed += (float)Math.Clamp(delta, 0.0, 0.1);
            if (_elapsed >= _totalDurationSec)
            {
                QueueFree();
                return;
            }

            var kbU = Math.Clamp(_elapsed / KnockbackDurationSec, 0f, 1f);
            var inv = 1f - kbU;
            var eased = 1f - inv * inv * inv;
            var hopY = kbU < 1f ? -MathF.Sin(kbU * MathF.PI) * _spec.HopHeightPx : 0f;
            var rawPos = _origin + _spec.KnockbackDir * (_spec.KnockbackDistancePx * eased) + new Vector2(0f, hopY);
            Position = SnapToPixelGrid(rawPos);

            var fadeAlpha = _elapsed <= _fadeStartSec
                ? 1f
                : Math.Clamp(1f - (_elapsed - _fadeStartSec) / MathF.Max(0.05f, _spec.CorpseFadeSec), 0f, 1f);

            if (_elapsed < WhiteFlashDurationSec)
            {
                var flashU = Math.Clamp(_elapsed / WhiteFlashDurationSec, 0f, 1f);
                var flashAmount = 1f - flashU;
                if (_flashMaterial != null)
                {
                    _flashMaterial.SetShaderParameter("flash_amount", flashAmount);
                    _sprite.Modulate = new Color(
                        _settledModulate.R,
                        _settledModulate.G,
                        _settledModulate.B,
                        Mathf.Lerp(1.0f, _settledModulate.A, flashU));
                }
                else
                {
                    _sprite.Modulate = Colors.White.Lerp(_settledModulate, flashU);
                }
            }
            else
            {
                _flashMaterial?.SetShaderParameter("flash_amount", 0f);
                _sprite.Modulate = new Color(
                    _settledModulate.R,
                    _settledModulate.G,
                    _settledModulate.B,
                    _settledModulate.A * fadeAlpha);
            }
        }

        private static Vector2 SnapToPixelGrid(Vector2 pos)
            => new(MathF.Round(pos.X * 0.5f) * 2f, MathF.Round(pos.Y * 0.5f) * 2f);
    }

    private sealed partial class SpriteSheetFxNode : Sprite2D
    {
        private readonly float _fps;
        private float _elapsed;

        public SpriteSheetFxNode(Texture2D texture, int hframes, float fps, float rotation, Color tint, float scale = BattlePixelScale.Sprite)
        {
            Texture = texture;
            Hframes = Math.Max(1, hframes);
            Vframes = 1;
            Frame = 0;
            TextureFilter = TextureFilterEnum.Nearest;
            Scale = new Vector2(scale, scale);
            Rotation = rotation;
            Modulate = tint;
            _fps = Math.Max(1f, fps);
        }

        public override void _Process(double delta)
        {
            if (GetParent() is BattleVfxAndAudio { VisualFrozen: true })
                return;
            _elapsed += (float)Math.Clamp(delta, 0.0, 0.1);
            var frame = (int)(_elapsed * _fps);
            if (frame >= Hframes)
            {
                QueueFree();
                return;
            }
            Frame = frame;
        }
    }

    private sealed partial class SparkBurstNode : Node2D
    {
        private readonly Color _color;
        private readonly (Vector2 Dir, float Speed, float Size)[] _sparks;
        private float _elapsed;
        private const float Lifetime = 0.22f;

        public SparkBurstNode(Color color, int count, float maxSpeed)
        {
            _color = color;
            SelfModulate = new Color(1.55f, 1.55f, 1.55f, 1f);
            _sparks = new (Vector2, float, float)[count];
            for (var i = 0; i < count; i++)
            {
                var angle = (float)GD.RandRange(0.0, Math.Tau);
                var speed = maxSpeed * (float)GD.RandRange(0.55, 1.15);
                var size = (float)GD.RandRange(1.4, 2.6);
                _sparks[i] = (Vector2.FromAngle(angle), speed, size);
            }
        }

        public override void _Process(double delta)
        {
            if (GetParent() is BattleVfxAndAudio { VisualFrozen: true })
                return;
            _elapsed += (float)Math.Clamp(delta, 0.0, 0.1);
            if (_elapsed >= Lifetime)
            {
                QueueFree();
                return;
            }
            QueueRedraw();
        }

        public override void _Draw()
        {
            var t = Math.Clamp(_elapsed / Lifetime, 0f, 1f);
            var alpha = 1f - t;
            var distScale = 1f - (1f - t) * (1f - t);
            foreach (var (dir, speed, size) in _sparks)
            {
                var p = Snap2(dir * (speed * Lifetime * distScale * 3.0f));
                var s = (t > 0.6f || size < 2.2f) ? 2f : 4f;
                DrawRect(new Rect2(p.X - s * 0.5f, p.Y - s * 0.5f, s, s),
                    new Color(_color.R, _color.G, _color.B, alpha));
            }
        }
    }

    private sealed partial class FloatingTextNode : Node2D
    {
        private readonly Label _label;
        private readonly float _baseScale;
        private readonly float _driftX;
        private readonly float _lifetime;
        private float _elapsed;

        public FloatingTextNode(string text, Color color, float baseScale, float lifetime = 0.72f, float driftRange = 14f)
        {
            _baseScale = baseScale;
            _lifetime = Math.Max(0.25f, lifetime);
            _driftX = driftRange > 0f ? (float)GD.RandRange(-driftRange, driftRange) : 0f;
            _label = new Label
            {
                Text = text,
                Position = new Vector2(-90, -12),
                Size = new Vector2(180, 24),
                PivotOffset = new Vector2(90, 12),
                HorizontalAlignment = HorizontalAlignment.Center,
                MouseFilter = Control.MouseFilterEnum.Ignore,
            };
            _label.AddThemeFontSizeOverride("font_size", 13);
            _label.AddThemeConstantOverride("outline_size", 3);
            _label.AddThemeColorOverride("font_outline_color", new Color(0.06f, 0.07f, 0.10f, 0.95f));
            _label.Modulate = color;
            AddChild(_label);
            Scale = Vector2.One * (baseScale * 0.55f);
        }

        public override void _Process(double delta)
        {
            var dt = (float)Math.Clamp(delta, 0.0, 0.1);
            _elapsed += dt;

            // Pop-in scale with overshoot then settle
            float s;
            if (_elapsed < 0.12f)
            {
                var p = _elapsed / 0.12f;
                s = Mathf.Lerp(0.55f, 1.24f, p);
            }
            else if (_elapsed < 0.24f)
            {
                var p = (_elapsed - 0.12f) / 0.12f;
                s = Mathf.Lerp(1.24f, 1.0f, p);
            }
            else
            {
                s = 1.0f;
            }
            Scale = Vector2.One * (_baseScale * s);

            var riseSpeed = _elapsed < 0.2f ? 42f : 22f;
            Position += new Vector2(_driftX * dt, -riseSpeed * dt);
            var fadeStart = _lifetime * 0.55f;
            var alpha = _elapsed < fadeStart
                ? 1f
                : Math.Clamp(1f - (_elapsed - fadeStart) / Math.Max(0.05f, _lifetime - fadeStart), 0f, 1f);
            Modulate = new Color(1f, 1f, 1f, alpha);
            if (_elapsed >= _lifetime)
                QueueFree();
        }
    }

    private readonly record struct CachedMeleeFrames(ImageTexture[] Textures, Vector2 PivotPx);

    /// <summary>
    /// 2× 像素网格近战逐帧 VFX 缓存（参考《元气骑士》干净高对比像素风）：
    /// - 挥砍：新月包络 + 三层锐利色带 + 外弧星点 + 尾端断续像素拖尾；严格按 arcDeg 与 R <= rangePx 烘焙。
    /// - 突刺：扁椭圆破风激波环 + 错落虚线速度线 + 枪尖十字星芒 + 雷矛锯齿闪电；无生硬三角平切边。
    /// </summary>
    private static class PixelMeleeVfxCache
    {
        private const int MaxCacheEntries = 64;
        private const float PixelScale = 2f;
        private static readonly Dictionary<string, CachedMeleeFrames> Cache = new();

        public static CachedMeleeFrames GetSlashFrames(
            float rangePx,
            float arcDeg,
            bool isLightsaber,
            MeleeEnhanceVisualKind enhance = MeleeEnhanceVisualKind.None)
        {
            var radiusPx = Math.Clamp(Mathf.RoundToInt(rangePx / PixelScale), 8, 64);
            var arcKey = Math.Clamp(Mathf.RoundToInt(arcDeg / 5f) * 5, 30, 360);
            var key = $"slash:{radiusPx}:{arcKey}:{(isLightsaber ? 1 : 0)}:{(int)enhance}";
            if (Cache.TryGetValue(key, out var hit))
                return hit;
            if (Cache.Count >= MaxCacheEntries)
                Cache.Clear();

            var built = BuildSlashFrames(radiusPx, arcKey, isLightsaber, enhance);
            Cache[key] = built;
            return built;
        }

        public static CachedMeleeFrames GetThrustFrames(
            float rangePx,
            float halfWidthPx,
            bool isThunder,
            MeleeEnhanceVisualKind enhance = MeleeEnhanceVisualKind.None)
        {
            var lenPx = Math.Clamp(Mathf.RoundToInt(rangePx / PixelScale), 10, 80);
            var hwPx = Math.Clamp(Mathf.RoundToInt(halfWidthPx / PixelScale), 4, 20);
            var key = $"thrust:{lenPx}:{hwPx}:{(isThunder ? 1 : 0)}:{(int)enhance}";
            if (Cache.TryGetValue(key, out var hit))
                return hit;
            if (Cache.Count >= MaxCacheEntries)
                Cache.Clear();

            var built = BuildThrustFrames(lenPx, hwPx, isThunder, enhance);
            Cache[key] = built;
            return built;
        }

        private static CachedMeleeFrames BuildSlashFrames(int r, int arcDeg, bool isLightsaber, MeleeEnhanceVisualKind enhance)
        {
            // 留出 6px 边距容纳尾部切线拖尾与星点，同时主刃外半径严格 <= r
            var pad = 6;
            var size = (r + pad) * 2;
            var cx = r + pad;
            var cy = r + pad;
            var arcRad = arcDeg * (MathF.PI / 180f);
            var startA = -arcRad * 0.5f;
            var endA = arcRad * 0.5f;

            var core = enhance switch
            {
                MeleeEnhanceVisualKind.Flame => new Color("fef08a") with { A = 1f },
                MeleeEnhanceVisualKind.Thunder => new Color("f0f9ff") with { A = 1f },
                MeleeEnhanceVisualKind.FlameThunder => new Color("fef08a") with { A = 1f },
                _ => new Color(1f, 1f, 1f, 1f),
            };
            var mid = enhance switch
            {
                MeleeEnhanceVisualKind.Flame => new Color("fb923c") with { A = 0.96f },
                MeleeEnhanceVisualKind.Thunder => new Color("38bdf8") with { A = 0.96f },
                // 火雷双色双层弧光：中层炽橙 + 外/内层电青
                MeleeEnhanceVisualKind.FlameThunder => new Color("fb923c") with { A = 0.97f },
                _ => isLightsaber ? new Color("7dd3fc") with { A = 0.96f } : new Color("e2e8f0") with { A = 0.94f },
            };
            var edge = enhance switch
            {
                MeleeEnhanceVisualKind.Flame => new Color("ef4444") with { A = 0.88f },
                MeleeEnhanceVisualKind.Thunder => new Color("0284c7") with { A = 0.90f },
                MeleeEnhanceVisualKind.FlameThunder => new Color("38bdf8") with { A = 0.94f },
                _ => isLightsaber ? new Color("38bdf8") with { A = 0.85f } : new Color("94a3b8") with { A = 0.82f },
            };
            var trail = enhance switch
            {
                MeleeEnhanceVisualKind.Flame => new Color("f97316") with { A = 0.92f },
                MeleeEnhanceVisualKind.Thunder => new Color("38bdf8") with { A = 0.92f },
                MeleeEnhanceVisualKind.FlameThunder => new Color("7dd3fc") with { A = 0.94f },
                _ => isLightsaber ? new Color("38bdf8") with { A = 0.90f } : new Color("cbd5e1") with { A = 0.82f },
            };
            var glintCore = enhance switch
            {
                MeleeEnhanceVisualKind.Flame => new Color("fef08a") with { A = 1f },
                MeleeEnhanceVisualKind.Thunder => new Color("fde047") with { A = 1f },
                MeleeEnhanceVisualKind.FlameThunder => Colors.White,
                _ => isLightsaber ? new Color("fef08a") with { A = 1f } : new Color(1f, 1f, 1f, 1f),
            };
            var glintHalo = enhance switch
            {
                MeleeEnhanceVisualKind.Flame => new Color("f97316") with { A = 0.90f },
                MeleeEnhanceVisualKind.Thunder => new Color("38bdf8") with { A = 0.90f },
                MeleeEnhanceVisualKind.FlameThunder => new Color("38bdf8") with { A = 0.92f },
                _ => isLightsaber ? new Color("facc15") with { A = 0.85f } : new Color("bae6fd") with { A = 0.78f },
            };

            // 5 帧：出刀 -> 满月展开+星点 -> 尾部追赶收束 -> 前沿残月 -> 离散星屑
            var ranges = new (float U0, float U1, float ThickScale, float AlphaScale, bool HasGlint, bool HasTrail)[]
            {
                (0.00f, 0.72f, 1.00f, 1.00f, false, true),
                (0.00f, 1.00f, 1.08f, 1.00f, true,  true),
                (0.28f, 1.00f, 0.82f, 0.92f, true,  true),
                (0.58f, 1.00f, 0.52f, 0.76f, false, true),
                (0.82f, 1.00f, 0.25f, 0.48f, false, false),
            };

            var maxThickness = isLightsaber ? Math.Clamp(r * 0.34f, 5f, 9f) : Math.Clamp(r * 0.28f, 4f, 7.5f);
            var textures = new ImageTexture[ranges.Length];

            for (var f = 0; f < ranges.Length; f++)
            {
                var (u0, u1, thickScale, alphaScale, hasGlint, hasTrail) = ranges[f];
                var img = Image.CreateEmpty(size, size, false, Image.Format.Rgba8);

                // 逐像素栅格化干净新月：无生硬平直侧边，两端自然尖收
                for (var py = 0; py < size; py++)
                {
                    var dy = py + 0.5f - cy;
                    for (var px = 0; px < size; px++)
                    {
                        var dx = px + 0.5f - cx;
                        var dist = MathF.Sqrt(dx * dx + dy * dy);
                        if (dist > r + 0.25f || dist < r * 0.35f)
                            continue;

                        var ang = MathF.Atan2(dy, dx);
                        if (ang < startA || ang > endA)
                            continue;

                        var u = (ang - startA) / Math.Max(0.001f, arcRad);
                        if (u < u0 || u > u1)
                            continue;

                        // 帧内归一化进度：头部尖收、尾部拉细（新月包络）
                        var localU = (u - u0) / Math.Max(0.001f, u1 - u0);
                        var envelope = MathF.Sin(MathF.Pow(Math.Clamp(localU, 0f, 1f), 0.72f) * MathF.PI);
                        var w = maxThickness * thickScale * envelope;
                        if (w < 0.75f)
                            continue;

                        var outerR = r - 0.15f - (1f - envelope) * 1.1f;
                        var innerR = outerR - w;
                        if (dist > outerR || dist < innerR)
                            continue;

                        var depth = (outerR - dist) / Math.Max(0.5f, w);
                        Color col;
                        if (depth < 0.30f)
                            col = core;
                        else if (depth < 0.72f)
                            col = mid;
                        else
                            col = edge;

                        // 尾部靠内缘略做稀疏像素削边，避免出现锯齿方块硬边
                        if (localU < 0.18f && depth > 0.55f && ((px + py + f) & 1) == 0)
                            continue;

                        col.A *= alphaScale;
                        img.SetPixel(px, py, col);
                    }
                }

                // 尾端切线断续像素拖尾短线（参考《元气骑士》原图右侧飞散蓝条）
                if (hasTrail)
                {
                    var trailCount = isLightsaber ? 4 : 3;
                    for (var i = 0; i < trailCount; i++)
                    {
                        var tu = Math.Clamp(u0 + 0.04f + i * 0.11f, 0f, 0.90f);
                        var ta = Mathf.Lerp(startA, endA, tu);
                        var tr = r - 1.5f - (i % 2) * 3.5f - f * 0.7f;
                        var tx = cx + MathF.Cos(ta) * tr;
                        var ty = cy + MathF.Sin(ta) * tr;
                        var tangX = MathF.Sin(ta);
                        var tangY = -MathF.Cos(ta);
                        var segLen = 3 + (i % 2);
                        var backShift = 2f + f * 1.6f;
                        for (var s = 0; s < segLen; s++)
                        {
                            var qx = Mathf.RoundToInt(tx + tangX * (backShift + s));
                            var qy = Mathf.RoundToInt(ty + tangY * (backShift + s));
                            var tc = trail;
                            tc.A *= alphaScale * (1f - s * 0.18f);
                            SetPixelSafe(img, qx, qy, tc);
                        }
                        // 散落单颗碎像素
                        var sx = Mathf.RoundToInt(tx + tangX * (backShift + segLen + 1.5f) + (i % 2 == 0 ? 1 : -1));
                        var sy = Mathf.RoundToInt(ty + tangY * (backShift + segLen + 1.5f));
                        var sc = trail;
                        sc.A *= alphaScale * 0.75f;
                        SetPixelSafe(img, sx, sy, sc);
                    }
                }

                // 沿外弧分布亮黄/纯白像素星点（参考原图弧上发光圆点）
                if (hasGlint)
                {
                    var glintFracs = f == 1 ? new[] { 0.24f, 0.56f, 0.86f } : new[] { 0.52f, 0.88f };
                    foreach (var gf in glintFracs)
                    {
                        var gu = Mathf.Lerp(u0, u1, gf);
                        var ga = Mathf.Lerp(startA, endA, gu);
                        var gx = Mathf.RoundToInt(cx + MathF.Cos(ga) * (r - 1.5f));
                        var gy = Mathf.RoundToInt(cy + MathF.Sin(ga) * (r - 1.5f));
                        DrawPixelGlint(img, gx, gy, glintCore, glintHalo, alphaScale, small: f > 1);
                    }
                }

                // 最后一帧仅保留前沿 3 颗消散星屑
                if (f == ranges.Length - 1)
                {
                    for (var i = 0; i < 4; i++)
                    {
                        var ga = Mathf.Lerp(startA, endA, 0.72f + i * 0.08f);
                        var gr = r - 1f - (i % 2) * 2.5f;
                        SetPixelSafe(img, Mathf.RoundToInt(cx + MathF.Cos(ga) * gr), Mathf.RoundToInt(cy + MathF.Sin(ga) * gr), glintCore with { A = 0.7f });
                    }
                }

                textures[f] = ImageTexture.CreateFromImage(img);
            }

            return new CachedMeleeFrames(textures, new Vector2(cx, cy));
        }

        private static CachedMeleeFrames BuildThrustFrames(int lenPx, int halfWidthPx, bool isThunder, MeleeEnhanceVisualKind enhance)
        {
            var padX = 5;
            var padY = 6;
            var w = lenPx + padX * 2;
            var h = halfWidthPx * 2 + padY * 2;
            var cy = h / 2;

            var showLightning = isThunder || enhance is MeleeEnhanceVisualKind.Thunder or MeleeEnhanceVisualKind.FlameThunder;
            var core = enhance switch
            {
                MeleeEnhanceVisualKind.Flame => new Color("fef08a") with { A = 1f },
                MeleeEnhanceVisualKind.FlameThunder => new Color("fef08a") with { A = 1f },
                _ => new Color(1f, 1f, 1f, 1f),
            };
            var main = enhance switch
            {
                MeleeEnhanceVisualKind.Flame => new Color("fb923c") with { A = 0.96f },
                MeleeEnhanceVisualKind.Thunder => new Color("7dd3fc") with { A = 0.96f },
                MeleeEnhanceVisualKind.FlameThunder => new Color("fb923c") with { A = 0.97f },
                _ => isThunder ? new Color("7dd3fc") with { A = 0.96f } : new Color("fde68a") with { A = 0.94f },
            };
            var edge = enhance switch
            {
                MeleeEnhanceVisualKind.Flame => new Color("ef4444") with { A = 0.88f },
                MeleeEnhanceVisualKind.Thunder => new Color("38bdf8") with { A = 0.90f },
                MeleeEnhanceVisualKind.FlameThunder => new Color("38bdf8") with { A = 0.94f },
                _ => isThunder ? new Color("38bdf8") with { A = 0.85f } : new Color("f59e0b") with { A = 0.85f },
            };
            var ringCol = enhance switch
            {
                MeleeEnhanceVisualKind.Flame => new Color("fef08a") with { A = 0.95f },
                MeleeEnhanceVisualKind.Thunder => new Color("e0f2fe") with { A = 0.95f },
                MeleeEnhanceVisualKind.FlameThunder => new Color("7dd3fc") with { A = 0.95f },
                _ => isThunder ? new Color("e0f2fe") with { A = 0.95f } : new Color(1f, 1f, 1f, 0.92f),
            };

            var textures = new ImageTexture[5];
            // 5 条水平速度线的纵向偏移比例与前端/后端比例（错落断续，绝无平直切边）
            var lineOffsets = new[] { -0.78f, -0.36f, 0f, 0.38f, 0.80f };
            var lineBackFracs = new[] { 0.34f, 0.16f, 0.08f, 0.22f, 0.40f };
            var lineFrontFracs = new[] { 0.84f, 0.95f, 1.00f, 0.93f, 0.82f };

            for (var f = 0; f < 5; f++)
            {
                var img = Image.CreateEmpty(w, h, false, Image.Format.Rgba8);
                var alphaScale = f switch { 0 => 1f, 1 => 1f, 2 => 0.92f, 3 => 0.72f, _ => 0.45f };

                // 1. 参差错落像素速度线（前端收尖指向 lenPx，后端虚线散开）
                for (var li = 0; li < lineOffsets.Length; li++)
                {
                    if (f == 4 && (li == 0 || li == 4))
                        continue;

                    var y = Mathf.RoundToInt(cy + lineOffsets[li] * (halfWidthPx * 0.85f));
                    var xStart = Mathf.RoundToInt(lenPx * Math.Clamp(lineBackFracs[li] + f * 0.12f, 0.05f, 0.90f));
                    var xEnd = Mathf.RoundToInt(lenPx * Math.Clamp(lineFrontFracs[li] * (f == 0 ? 0.82f : 1.0f), 0.2f, 1.0f));
                    for (var x = xStart; x <= xEnd; x++)
                    {
                        var prog = (x - xStart) / Math.Max(1f, xEnd - xStart);
                        // 后端稀疏断续，形成自然速度感拖尾
                        if (prog < 0.28f && ((x + li + f) % 3 == 0))
                            continue;
                        if (f >= 3 && ((x + li) & 1) == 0)
                            continue;

                        var col = prog > 0.68f ? core : (MathF.Abs(lineOffsets[li]) < 0.4f ? main : edge);
                        col.A *= alphaScale * (0.55f + 0.45f * prog);
                        SetPixelSafe(img, x, y, col);
                    }
                }

                // 2. 矛尖破风扁椭圆像素激波环（严格收敛在判定半宽内，紧贴枪身沿轴推进并碎裂）
                if (f <= 3)
                {
                    var ringX = Mathf.RoundToInt(lenPx * (f switch { 0 => 0.56f, 1 => 0.76f, 2 => 0.88f, _ => 0.95f }));
                    var ry = halfWidthPx * (f switch { 0 => 0.52f, 1 => 0.70f, 2 => 0.82f, _ => 0.90f });
                    var rx = Math.Max(1.6f, ry * 0.28f);
                    var steps = Math.Max(16, Mathf.RoundToInt(ry * 4f));
                    for (var s = 0; s < steps; s++)
                    {
                        if (f == 3 && (s & 1) == 0)
                            continue;
                        var a = s * Mathf.Tau / steps;
                        var px = Mathf.RoundToInt(ringX + MathF.Cos(a) * rx);
                        var py = Mathf.RoundToInt(cy + MathF.Sin(a) * ry);
                        var rc = MathF.Cos(a) > 0f ? ringCol : main;
                        rc.A *= alphaScale * (f == 3 ? 0.65f : 0.95f);
                        SetPixelSafe(img, px, py, rc);
                    }
                }

                // 3. 枪尖十字像素星芒（精确标注 x = lenPx 最远真实打击点）
                if (f is 1 or 2 or 3)
                {
                    var arm = f == 1 ? 4 : (f == 2 ? 3 : 2);
                    var tipX = lenPx;
                    var starMain = isThunder ? new Color("e0f2fe") with { A = alphaScale } : new Color("fef08a") with { A = alphaScale };
                    SetPixelSafe(img, tipX, cy, core with { A = alphaScale });
                    for (var d = 1; d <= arm; d++)
                    {
                        var fade = 1f - (d - 1f) / (arm + 0.5f);
                        var sc = d == 1 ? core : starMain;
                        sc.A *= alphaScale * fade;
                        SetPixelSafe(img, tipX + d, cy, sc);
                        SetPixelSafe(img, tipX - d, cy, sc);
                        SetPixelSafe(img, tipX, cy + d, sc);
                        SetPixelSafe(img, tipX, cy - d, sc);
                    }
                }

                // 4. 雷电长矛或雷电增幅专属：2 道阶梯锯齿像素闪电（白核 + 电蓝边）
                if (showLightning && f <= 3)
                {
                    var boltStart = Mathf.RoundToInt(lenPx * (0.14f + f * 0.08f));
                    DrawPixelLightning(img, boltStart, lenPx, cy, Math.Max(3, Mathf.RoundToInt(halfWidthPx * 0.72f)), f, 1, core, edge, alphaScale);
                    if (f <= 2)
                        DrawPixelLightning(img, boltStart + 2, lenPx - 1, cy, Math.Max(2, Mathf.RoundToInt(halfWidthPx * 0.52f)), f + 3, -1, core, main, alphaScale * 0.85f);
                }

                textures[f] = ImageTexture.CreateFromImage(img);
            }

            return new CachedMeleeFrames(textures, new Vector2(0f, cy));
        }

        private static void DrawPixelLightning(Image img, int x0, int x1, int cy, int amp, int seed, int sign, Color core, Color edge, float alpha)
        {
            if (x1 <= x0 + 2)
                return;
            var segs = 5;
            var prevX = x0;
            var prevY = cy;
            for (var i = 1; i <= segs; i++)
            {
                var nx = Mathf.RoundToInt(Mathf.Lerp(x0, x1, (float)i / segs));
                var ny = i == segs
                    ? cy
                    : cy + (((i + seed) % 2 == 0) ? 1 : -1) * sign * Math.Max(2, (amp * (2 + ((i * 3 + seed) % 3))) / 4);
                DrawBresenhamPixelLine(img, prevX, prevY, nx, ny, core with { A = alpha }, edge with { A = alpha * 0.7f });
                prevX = nx;
                prevY = ny;
            }
        }

        private static void DrawBresenhamPixelLine(Image img, int x0, int y0, int x1, int y1, Color core, Color edge)
        {
            var dx = Math.Abs(x1 - x0);
            var sx = x0 < x1 ? 1 : -1;
            var dy = -Math.Abs(y1 - y0);
            var sy = y0 < y1 ? 1 : -1;
            var err = dx + dy;
            while (true)
            {
                SetPixelSafe(img, x0, y0 - 1, edge);
                SetPixelSafe(img, x0, y0 + 1, edge);
                SetPixelSafe(img, x0, y0, core);
                if (x0 == x1 && y0 == y1)
                    break;
                var e2 = 2 * err;
                if (e2 >= dy) { err += dy; x0 += sx; }
                if (e2 <= dx) { err += dx; y0 += sy; }
            }
        }

        private static void DrawPixelGlint(Image img, int cx, int cy, Color core, Color halo, float alpha, bool small)
        {
            var h = halo with { A = halo.A * alpha };
            var c = core with { A = core.A * alpha };
            SetPixelSafe(img, cx, cy, c);
            SetPixelSafe(img, cx - 1, cy, c);
            SetPixelSafe(img, cx + 1, cy, c);
            SetPixelSafe(img, cx, cy - 1, c);
            SetPixelSafe(img, cx, cy + 1, c);
            if (!small)
            {
                SetPixelSafe(img, cx - 2, cy, h);
                SetPixelSafe(img, cx + 2, cy, h);
                SetPixelSafe(img, cx, cy - 2, h);
                SetPixelSafe(img, cx, cy + 2, h);
                SetPixelSafe(img, cx - 1, cy - 1, h);
                SetPixelSafe(img, cx + 1, cy - 1, h);
                SetPixelSafe(img, cx - 1, cy + 1, h);
                SetPixelSafe(img, cx + 1, cy + 1, h);
            }
        }

        private static void SetPixelSafe(Image img, int x, int y, Color color)
        {
            if (x < 0 || y < 0 || x >= img.GetWidth() || y >= img.GetHeight())
                return;
            var cur = img.GetPixel(x, y);
            if (color.A >= cur.A)
                img.SetPixel(x, y, color);
        }
    }

    private sealed partial class PixelMeleeFrameNode : Node2D
    {
        private readonly Sprite2D _sprite;
        private readonly ImageTexture[] _frames;
        private readonly float _duration;
        private float _elapsed;

        public PixelMeleeFrameNode(ImageTexture[] frames, Vector2 pivotPx, float duration, float rotation, int flipSign, bool isAdditive)
        {
            _frames = frames;
            _duration = Math.Max(0.06f, duration);
            Rotation = rotation;
            Scale = new Vector2(BattlePixelScale.Sprite, BattlePixelScale.Sprite * (flipSign >= 0 ? 1f : -1f));
            _sprite = new Sprite2D
            {
                Centered = false,
                Offset = -pivotPx,
                Texture = frames.Length > 0 ? frames[0] : null,
                TextureFilter = TextureFilterEnum.Nearest,
            };
            if (isAdditive)
                _sprite.Material = new CanvasItemMaterial { BlendMode = CanvasItemMaterial.BlendModeEnum.Add };
            AddChild(_sprite);
        }

        public override void _Process(double delta)
        {
            if (GetParent() is BattleVfxAndAudio { VisualFrozen: true })
                return;
            _elapsed += (float)Math.Clamp(delta, 0.0, 0.1);
            if (_elapsed >= _duration || _frames.Length == 0)
            {
                QueueFree();
                return;
            }
            var idx = Math.Clamp((int)(_elapsed / _duration * _frames.Length), 0, _frames.Length - 1);
            _sprite.Texture = _frames[idx];
        }
    }

    private sealed partial class PixelSparkNode : Node2D
    {
        private readonly (Vector2 Pos, Vector2 Vel, Color Color, float Size)[] _particles;
        private float _elapsed;
        private const float Lifetime = 0.22f;

        public PixelSparkNode(float dirRad, Color mainColor, Color accentColor, int count, float maxSpeed, float spreadDeg)
        {
            SelfModulate = new Color(1.55f, 1.55f, 1.55f, 1f);
            _particles = new (Vector2, Vector2, Color, float)[count];
            var spreadRad = spreadDeg * (MathF.PI / 180f);
            for (var i = 0; i < count; i++)
            {
                var ang = dirRad + (float)GD.RandRange(-spreadRad * 0.5, spreadRad * 0.5);
                var spd = (float)GD.RandRange(maxSpeed * 0.45, maxSpeed);
                var col = i % 2 == 0 ? mainColor : accentColor;
                var size = i % 3 == 0 ? 3.5f : 2.5f;
                _particles[i] = (Vector2.Zero, Vector2.FromAngle(ang) * spd, col, size);
            }
        }

        public override void _Process(double delta)
        {
            if (GetParent() is BattleVfxAndAudio { VisualFrozen: true })
                return;
            var dt = (float)Math.Clamp(delta, 0.0, 0.1);
            _elapsed += dt;
            if (_elapsed >= Lifetime)
            {
                QueueFree();
                return;
            }
            var drag = MathF.Exp(-6.5f * dt);
            for (var i = 0; i < _particles.Length; i++)
            {
                var p = _particles[i];
                p.Pos += p.Vel * dt;
                p.Vel *= drag;
                _particles[i] = p;
            }
            QueueRedraw();
        }

        public override void _Draw()
        {
            var t = Math.Clamp(_elapsed / Lifetime, 0f, 1f);
            var alpha = t < 0.6f ? 1f : (1f - t) / 0.4f;
            for (var i = 0; i < _particles.Length; i++)
            {
                var p = _particles[i];
                var px = MathF.Round(p.Pos.X * 0.5f) * 2f;
                var py = MathF.Round(p.Pos.Y * 0.5f) * 2f;
                var s = t > 0.7f ? 2f : p.Size;
                DrawRect(new Rect2(px - s * 0.5f, py - s * 0.5f, s, s), p.Color with { A = p.Color.A * alpha });
            }
        }
    }

    /// <summary>多波次刷怪地面落雷预警圈（普通橙红 / 精英紫金 + 收缩内环 + 收尾闪光）。</summary>
    private sealed partial class WaveWarningTelegraphNode : Node2D
    {
        private readonly float _duration;
        private readonly bool _isElite;
        private readonly Action _onStrike;
        private float _elapsed;
        private bool _struck;

        public WaveWarningTelegraphNode(float duration, bool isElite, Action onStrike)
        {
            _duration = Math.Max(0.1f, duration);
            _isElite = isElite;
            _onStrike = onStrike;
        }

        public override void _Process(double delta)
        {
            _elapsed += (float)Math.Clamp(delta, 0.0, 0.1);
            if (_elapsed >= _duration)
            {
                if (!_struck)
                {
                    _struck = true;
                    _onStrike();
                }
                QueueFree();
                return;
            }
            QueueRedraw();
        }

        public override void _Draw()
        {
            var t = Math.Clamp(_elapsed / _duration, 0f, 1f);
            var outerR = _isElite ? 30f : 23f;
            var primary = _isElite ? new Color("a855f7") : new Color("f97316");
            var accent = _isElite ? new Color("facc15") : new Color("ef4444");
            var flash = _isElite ? new Color("f5d0fe") : new Color("fef08a");

            // 地面半透明预警填充（越接近落雷越亮）
            var fillAlpha = 0.14f + 0.24f * t;
            DrawCircle(Vector2.Zero, outerR, new Color(primary.R, primary.G, primary.B, fillAlpha));

            // 固定外圈 + 旋转四向警示刻度
            DrawArc(Vector2.Zero, outerR, 0f, Mathf.Tau, 28, new Color(primary.R, primary.G, primary.B, 0.85f), _isElite ? 2.6f : 2.1f);
            for (var i = 0; i < 4; i++)
            {
                var ang = t * MathF.PI * 1.6f + i * (MathF.PI * 0.5f);
                var dir = Vector2.FromAngle(ang);
                DrawLine(dir * (outerR - 4f), dir * (outerR + 4f), accent, 2.0f);
            }

            // 收缩内环（从 outerR 收缩至中心）
            var innerR = MathF.Max(2f, outerR * (1f - t));
            DrawArc(Vector2.Zero, innerR, 0f, Mathf.Tau, 24, new Color(accent.R, accent.G, accent.B, 0.95f), 2.2f);
            DrawCircle(Vector2.Zero, 3.0f + 2.0f * t, flash);

            // 收尾闪光（最后 15% 时长拉出垂直落雷预兆光束）
            if (t >= 0.82f)
            {
                var p = (t - 0.82f) / 0.18f;
                var beamW = MathF.Max(3f, (1f - p * 0.4f) * (_isElite ? 12f : 8f));
                DrawRect(new Rect2(-beamW * 0.5f, -96f, beamW, 96f), new Color(flash.R, flash.G, flash.B, 0.72f * p));
                DrawCircle(Vector2.Zero, outerR * (0.4f + 0.6f * p), new Color(flash.R, flash.G, flash.B, 0.45f * p));
            }
        }
    }

    /// <summary>弱点信标 × 暗影裂隙：暗紫金处决十字爆环特效节点。</summary>
    private sealed partial class ExecutionCrossBurstNode : Node2D
    {
        private readonly float _maxRadius;
        private readonly Color _primary;
        private readonly Color _secondary;
        private readonly float _duration;
        private float _elapsed;

        public ExecutionCrossBurstNode(float maxRadius, Color primary, Color secondary, float duration)
        {
            _maxRadius = Math.Max(18f, maxRadius);
            _primary = primary;
            _secondary = secondary;
            _duration = Math.Max(0.12f, duration);
            SelfModulate = new Color(1.62f, 1.62f, 1.62f, 1f);
        }

        public override void _Process(double delta)
        {
            _elapsed += (float)Math.Clamp(delta, 0.0, 0.1);
            if (_elapsed >= _duration)
            {
                QueueFree();
                return;
            }
            QueueRedraw();
        }

        public override void _Draw()
        {
            var t = Math.Clamp(_elapsed / _duration, 0f, 1f);
            var alpha = 1f - t;
            var arm = _maxRadius * (0.35f + 0.75f * (1f - (1f - t) * (1f - t)));
            var w = MathF.Max(2f, 7f * alpha);

            // 斜向暗紫大十字 + 正向金色锐芒
            var diag = arm * 0.707f;
            DrawLine(new Vector2(-diag, -diag), new Vector2(diag, diag), _primary with { A = alpha * 0.95f }, w);
            DrawLine(new Vector2(diag, -diag), new Vector2(-diag, diag), _primary with { A = alpha * 0.95f }, w);
            DrawLine(new Vector2(-arm * 0.85f, 0f), new Vector2(arm * 0.85f, 0f), _secondary with { A = alpha }, w * 0.65f);
            DrawLine(new Vector2(0f, -arm * 0.85f), new Vector2(0f, arm * 0.85f), _secondary with { A = alpha }, w * 0.65f);
            var coreSize = t < 0.45f ? 8f : (t < 0.78f ? 6f : 4f);
            DrawRect(new Rect2(-coreSize * 0.5f, -coreSize * 0.5f, coreSize, coreSize), Colors.White with { A = alpha });
        }
    }

    /// <summary>团队救援成功：圣金翠绿垂直复活光柱节点。</summary>
    private sealed partial class RevivePillarNode : Node2D
    {
        private readonly Color _emerald;
        private readonly Color _gold;
        private readonly float _duration;
        private float _elapsed;

        public RevivePillarNode(Color emerald, Color gold, float duration)
        {
            _emerald = emerald;
            _gold = gold;
            _duration = Math.Max(0.2f, duration);
            SelfModulate = new Color(1.52f, 1.52f, 1.52f, 1f);
        }

        public override void _Process(double delta)
        {
            _elapsed += (float)Math.Clamp(delta, 0.0, 0.1);
            if (_elapsed >= _duration)
            {
                QueueFree();
                return;
            }
            QueueRedraw();
        }

        public override void _Draw()
        {
            var t = Math.Clamp(_elapsed / _duration, 0f, 1f);
            var alpha = t < 0.25f ? t / 0.25f : (1f - (t - 0.25f) / 0.75f);
            var pillarH = 128f + 24f * t;
            var outerW = 28f * (1f - t * 0.35f);
            var innerW = 12f * (1f - t * 0.45f);

            DrawRect(new Rect2(-outerW * 0.5f, -pillarH, outerW, pillarH + 8f), _emerald with { A = 0.40f * alpha });
            DrawRect(new Rect2(-innerW * 0.5f, -pillarH * 0.92f, innerW, pillarH * 0.92f + 4f), _gold with { A = 0.78f * alpha });
            DrawRect(new Rect2(-3f, -pillarH * 0.85f, 6f, pillarH * 0.85f), Colors.White with { A = 0.85f * alpha });

            // 脚底 4 颗上升金/翠绿 2×2 像素微粒
            for (var i = 0; i < 4; i++)
            {
                var phase = (t * 1.4f + i * 0.25f) % 1f;
                var mx = Snap2(((i - 1.5f) * 10f) + MathF.Sin(phase * MathF.PI * 2f + i) * 2f);
                var my = Snap2(4f - phase * 22f);
                var col = (i & 1) == 0 ? _gold : _emerald;
                DrawRect(new Rect2(mx - 1f, my - 1f, 2f, 2f), col with { A = (1f - phase) * alpha });
            }
        }
    }

    private sealed partial class TerminalProjectileGlideNode : Node2D
    {
        private readonly Vector2 _start;
        private readonly Vector2 _end;
        private readonly float _duration;
        private readonly float _radius;
        private readonly bool _elongated;
        private readonly float _lengthScale;
        private readonly Color _coreColor;
        private readonly Action _onArrive;
        private float _elapsed;
        private bool _arrived;

        public TerminalProjectileGlideNode(
            Vector2 start,
            Vector2 end,
            float duration,
            float rotation,
            float radius,
            bool elongated,
            float lengthScale,
            Color coreColor,
            Color glowColor,
            Action onArrive)
        {
            _ = glowColor;
            _start = start;
            _end = end;
            _duration = Math.Max(0.01f, duration);
            _radius = radius;
            _elongated = elongated;
            _lengthScale = lengthScale;
            _coreColor = coreColor;
            _onArrive = onArrive;
            Position = start;
            Rotation = rotation;
        }

        public override void _Process(double delta)
        {
            if (_arrived)
                return;

            _elapsed += (float)Math.Clamp(delta, 0.0, 0.1);
            var t = Math.Clamp(_elapsed / _duration, 0f, 1f);
            Position = _start.Lerp(_end, t);
            if (t >= 1f)
            {
                _arrived = true;
                _onArrive();
                QueueFree();
            }
        }

        public override void _Draw()
        {
            var outlineColor = new Color("121624");
            if (_elongated)
            {
                var bodyW = MathF.Max(6f, Snap2(_radius * _lengthScale));
                var bodyH = MathF.Max(4f, Snap2(_radius * 1.2f));
                var outW = bodyW + 4f;
                var outH = bodyH + 4f;
                DrawRect(new Rect2(-outW * 0.5f, -outH * 0.5f, outW, outH), outlineColor);
                DrawRect(new Rect2(-bodyW * 0.5f, -bodyH * 0.5f, bodyW, bodyH), _coreColor);
                DrawRect(new Rect2(-1f, -1f, 2f, 2f), Colors.White);
            }
            else
            {
                var bodySize = MathF.Max(4f, Snap2(_radius * 2f));
                var outSize = bodySize + 4f;
                DrawRect(new Rect2(-outSize * 0.5f, -outSize * 0.5f, outSize, outSize), outlineColor);
                DrawRect(new Rect2(-bodySize * 0.5f, -bodySize * 0.5f, bodySize, bodySize), _coreColor);
                DrawRect(new Rect2(-1f, -1f, 2f, 2f), Colors.White);
            }
        }
    }

    /// <summary>瞬时直线穿透激光束节点（外发光 + 亮白核心 + 终点闪光 + 淡出，支持巨像加粗激光）。</summary>
    private sealed partial class BeamEffectNode : Node2D
    {
        private readonly Vector2 _start;
        private readonly Vector2 _end;
        private readonly Color _outer;
        private readonly Color _mid;
        private readonly Color _core;
        private readonly bool _dualTone;
        private readonly float _duration;
        private readonly float _widthMultiplier;
        private float _elapsed;

        public BeamEffectNode(
            Vector2 start,
            Vector2 end,
            Color outer,
            Color mid,
            Color core,
            bool dualTone,
            float duration,
            float widthMultiplier = 1.0f)
        {
            _start = start;
            _end = end;
            _outer = outer;
            _mid = mid;
            _core = core;
            _dualTone = dualTone;
            _duration = Math.Max(0.08f, duration);
            _widthMultiplier = Math.Clamp(widthMultiplier, 0.6f, 2.5f);
            SelfModulate = new Color(1.82f, 1.82f, 1.82f, 1f);
        }

        public override void _Process(double delta)
        {
            _elapsed += (float)Math.Clamp(delta, 0.0, 0.1);
            if (_elapsed >= _duration)
            {
                QueueFree();
                return;
            }
            QueueRedraw();
        }

        public override void _Draw()
        {
            var t = Math.Clamp(_elapsed / _duration, 0f, 1f);
            var alpha = 1f - t * t;
            var widthScale = (1f - t * 0.65f) * _widthMultiplier;

            // 外发光层 -> 中段饱和层 -> 亮白核心
            DrawLine(_start, _end, _outer with { A = 0.45f * alpha }, 14f * widthScale);
            DrawLine(_start, _end, _mid with { A = 0.88f * alpha }, 7.5f * widthScale);
            DrawLine(_start, _end, _core with { A = alpha }, 3.2f * widthScale);

            // 双色增幅融合时叠加沿光束缠绕的锯齿副色电火线
            if (_dualTone)
            {
                var diff = _end - _start;
                var len = diff.Length();
                if (len > 16f)
                {
                    var dir = diff / len;
                    var perp = new Vector2(-dir.Y, dir.X);
                    var segs = Math.Clamp((int)(len / 28f), 4, 16);
                    var prev = _start;
                    for (var i = 1; i <= segs; i++)
                    {
                        var frac = (float)i / segs;
                        var amp = i == segs ? 0f : ((i & 1) == 0 ? 5.5f : -5.5f) * widthScale;
                        var next = _start.Lerp(_end, frac) + perp * amp;
                        DrawLine(prev, next, _outer with { A = 0.85f * alpha }, 2.2f * widthScale);
                        prev = next;
                    }
                }
            }

            // 起点枪口爆闪 + 终点命中像素闪块（2px 网格对齐）
            var sStart = Snap2(_start);
            var sEnd = Snap2(_end);
            var startOuter = Snap2(MathF.Max(4f, 14f * widthScale));
            var startCore = Snap2(MathF.Max(2f, 6f * widthScale));
            var endOuter = Snap2(MathF.Max(6f, 18f * widthScale));
            var endCore = Snap2(MathF.Max(4f, 8f * widthScale));

            DrawRect(new Rect2(sStart.X - startOuter * 0.5f, sStart.Y - startOuter * 0.5f, startOuter, startOuter), _mid with { A = 0.65f * alpha });
            DrawRect(new Rect2(sStart.X - startOuter * 0.8f, sStart.Y - 1f, startOuter * 1.6f, 2f), _core with { A = 0.85f * alpha });
            DrawRect(new Rect2(sStart.X - 1f, sStart.Y - startOuter * 0.8f, 2f, startOuter * 1.6f), _core with { A = 0.85f * alpha });
            DrawRect(new Rect2(sStart.X - startCore * 0.5f, sStart.Y - startCore * 0.5f, startCore, startCore), _core with { A = alpha });

            DrawRect(new Rect2(sEnd.X - endOuter * 0.5f, sEnd.Y - endOuter * 0.5f, endOuter, endOuter), _outer with { A = 0.55f * alpha });
            DrawRect(new Rect2(sEnd.X - endOuter * 0.8f, sEnd.Y - 1f, endOuter * 1.6f, 2f), _core with { A = 0.90f * alpha });
            DrawRect(new Rect2(sEnd.X - 1f, sEnd.Y - endOuter * 0.8f, 2f, endOuter * 1.6f), _core with { A = 0.90f * alpha });
            DrawRect(new Rect2(sEnd.X - endCore * 0.5f, sEnd.Y - endCore * 0.5f, endCore, endCore), _core with { A = alpha });
        }
    }

    /// <summary>360° 震地重锤全向震地波纹 + 放射裂纹 + 碎石飞溅节点。</summary>
    private sealed partial class QuakeSlamNode : Node2D
    {
        private readonly float _maxRadius;
        private readonly Color _primary;
        private readonly Color _secondary;
        private readonly Color _crackColor;
        private readonly float _duration;
        private readonly (Vector2 Dir, float Speed, float Size)[] _debris;
        private float _elapsed;

        public QuakeSlamNode(float maxRadius, MeleeEnhanceVisualKind enhance, float duration)
        {
            _maxRadius = Math.Max(28f, maxRadius);
            _duration = Math.Max(0.14f, duration);
            (_primary, _secondary, _crackColor) = enhance switch
            {
                MeleeEnhanceVisualKind.Flame => (new Color("f97316"), new Color("fef08a"), new Color("ef4444")),
                MeleeEnhanceVisualKind.Thunder => (new Color("38bdf8"), new Color("fde047"), new Color("0284c7")),
                MeleeEnhanceVisualKind.FlameThunder => (new Color("fb923c"), new Color("38bdf8"), new Color("fef08a")),
                _ => (new Color("f59e0b"), new Color("fef3c7"), new Color("92400e")),
            };

            _debris = new (Vector2, float, float)[12];
            for (var i = 0; i < _debris.Length; i++)
            {
                var ang = i * (Mathf.Tau / _debris.Length) + (i % 2 == 0 ? 0.14f : -0.14f);
                var spd = _maxRadius * (0.72f + (i % 3) * 0.16f);
                var size = 3.0f + (i % 3) * 1.2f;
                _debris[i] = (Vector2.FromAngle(ang), spd, size);
            }
        }

        public override void _Process(double delta)
        {
            _elapsed += (float)Math.Clamp(delta, 0.0, 0.1);
            if (_elapsed >= _duration)
            {
                QueueFree();
                return;
            }
            QueueRedraw();
        }

        public override void _Draw()
        {
            var t = Math.Clamp(_elapsed / _duration, 0f, 1f);
            var eased = 1f - (1f - t) * (1f - t);
            var alpha = 1f - t;

            // 8 道全向地裂锯齿纹（2px 网格对齐顶点）
            for (var i = 0; i < 8; i++)
            {
                var ang = i * (Mathf.Tau / 8f);
                var dir = Vector2.FromAngle(ang);
                var perp = new Vector2(-dir.Y, dir.X);
                var len = _maxRadius * Math.Min(1f, eased * 1.1f);
                var p0 = Snap2(dir * 6f);
                var p1 = Snap2(dir * (len * 0.52f) + perp * ((i & 1) == 0 ? 4.5f : -4.5f));
                var p2 = Snap2(dir * len);
                DrawLine(p0, p1, _crackColor with { A = 0.90f * alpha }, 2.4f);
                DrawLine(p1, p2, _secondary with { A = 0.80f * alpha }, 2.0f);
            }

            // 飞溅像素碎石块（2px 网格对齐）
            for (var i = 0; i < _debris.Length; i++)
            {
                var (dir, spd, size) = _debris[i];
                var dist = spd * eased;
                var jumpY = -MathF.Sin(t * MathF.PI) * 10f;
                var pos = Snap2(dir * dist + new Vector2(0f, jumpY));
                var s = size >= 3.5f ? 4f : 2f;
                var col = (i & 1) == 0 ? _primary : ((i % 3 == 0) ? _secondary : new Color("a8a29e"));
                DrawRect(new Rect2(pos.X - s * 0.5f, pos.Y - s * 0.5f, s, s), col with { A = alpha });
            }
        }
    }

    /// <summary>感电连锁电弧节点（青白锯齿闪电弧，无伤害数字、不弹大横幅）。</summary>
    private sealed partial class ShockChainArcNode : Node2D
    {
        private readonly Vector2 _origin;
        private readonly Vector2? _target;
        private readonly float _radius;
        private readonly Color _primary;
        private readonly Color _secondary;
        private readonly float _duration;
        private float _elapsed;

        public ShockChainArcNode(Vector2 origin, Vector2? target, float radius, Color primary, Color secondary, float duration)
        {
            _origin = origin;
            _target = target;
            _radius = Math.Max(28f, radius);
            _primary = primary;
            _secondary = secondary;
            _duration = Math.Max(0.10f, duration);
            SelfModulate = new Color(1.72f, 1.72f, 1.72f, 1f);
        }

        public override void _Process(double delta)
        {
            _elapsed += (float)Math.Clamp(delta, 0.0, 0.1);
            if (_elapsed >= _duration)
            {
                QueueFree();
                return;
            }
            QueueRedraw();
        }

        public override void _Draw()
        {
            var t = Math.Clamp(_elapsed / _duration, 0f, 1f);
            var alpha = 1f - t;
            var flicker = (int)(_elapsed * 32f);

            if (_target.HasValue && _origin.DistanceSquaredTo(_target.Value) > ComboEventVfxResolver.ShockChainMinArcDistanceSqPx)
            {
                DrawJaggedBolt(_origin, _target.Value, flicker, alpha);
                var tPos = Snap2(_target.Value);
                var ts = t < 0.5f ? 8f : 4f;
                DrawRect(new Rect2(tPos.X - ts * 0.5f, tPos.Y - ts * 0.5f, ts, ts), _secondary with { A = alpha * 0.92f });
            }
            else
            {
                // 若目标已销毁或未提供，则围绕触发点绘制 3 道放射状连锁电弧
                for (var i = 0; i < 3; i++)
                {
                    var ang = i * (Mathf.Tau / 3f) + 0.35f;
                    var end = _origin + Vector2.FromAngle(ang) * MathF.Min(_radius * 0.72f, 56f);
                    DrawJaggedBolt(_origin, end, flicker + i * 3, alpha);
                }
            }
            var oPos = Snap2(_origin);
            var os = t < 0.5f ? 8f : 4f;
            DrawRect(new Rect2(oPos.X - os * 0.5f, oPos.Y - os * 0.5f, os, os), _primary with { A = alpha * 0.88f });
        }

        private void DrawJaggedBolt(Vector2 a, Vector2 b, int seed, float alpha)
        {
            var diff = b - a;
            var len = diff.Length();
            if (len < 2f)
                return;
            var perp = new Vector2(-diff.Y / len, diff.X / len);
            const int segs = 5;
            var prev = a;
            for (var i = 1; i <= segs; i++)
            {
                var frac = (float)i / segs;
                var jag = i == segs ? 0f : (((i + seed) & 1) == 0 ? 1f : -1f) * (5.5f + ((i * 3 + seed) % 4));
                var next = a.Lerp(b, frac) + perp * jag;
                DrawLine(prev, next, _primary with { A = 0.90f * alpha }, 3.4f * alpha);
                DrawLine(prev, next, _secondary with { A = alpha }, 1.5f * alpha);
                prev = next;
            }
        }
    }

    /// <summary>引力牵引枪：深紫向心坍缩引力环节点（无伤害数字）。</summary>
    private sealed partial class GravityImplosionNode : Node2D
    {
        private readonly float _maxRadius;
        private readonly Color _primary;
        private readonly Color _secondary;
        private readonly float _duration;
        private float _elapsed;

        public GravityImplosionNode(float maxRadius, Color primary, Color secondary, float duration)
        {
            _maxRadius = Math.Max(32f, maxRadius);
            _primary = primary;
            _secondary = secondary;
            _duration = Math.Max(0.16f, duration);
        }

        public override void _Process(double delta)
        {
            _elapsed += (float)Math.Clamp(delta, 0.0, 0.1);
            if (_elapsed >= _duration)
            {
                QueueFree();
                return;
            }
            QueueRedraw();
        }

        public override void _Draw()
        {
            var t = Math.Clamp(_elapsed / _duration, 0f, 1f);
            var alpha = t < 0.75f ? 1f : (1f - t) / 0.25f;
            var outerR = MathF.Max(4f, _maxRadius * (1f - t * 0.85f));

            // 8 道向心引力流线（2px 网格对齐端点）
            for (var i = 0; i < 8; i++)
            {
                var ang = i * (Mathf.Tau / 8f) + t * 1.4f;
                var dir = Vector2.FromAngle(ang);
                var pOuter = Snap2(dir * outerR);
                var pInner = Snap2(dir * MathF.Max(4f, outerR * 0.45f));
                DrawLine(pOuter, pInner, _secondary with { A = 0.85f * alpha }, 2.0f);
                DrawRect(new Rect2(pOuter.X - 1f, pOuter.Y - 1f, 2f, 2f), _primary with { A = 0.92f * alpha });
            }

            // 阶梯状深紫奇点像素核 + 亮粉像素边框（无向量圆/弧）
            var rimSize = t < 0.6f ? 14f : 10f;
            var coreSize = rimSize - 4f;
            DrawRect(new Rect2(-rimSize * 0.5f, -rimSize * 0.5f, rimSize, rimSize), new Color("f5d0fe", 0.90f * alpha));
            DrawRect(new Rect2(-coreSize * 0.5f, -coreSize * 0.5f, coreSize, coreSize), new Color("1e1b4b", 0.95f * alpha));
            DrawRect(new Rect2(-2f, -2f, 4f, 4f), _secondary with { A = 0.92f * alpha });
        }
    }

    /// <summary>圣光医疗枪命中队友：翠绿圣光十字与波纹节点（绝无伤害数字）。</summary>
    private sealed partial class AllyHealCrossNode : Node2D
    {
        private readonly float _maxRadius;
        private readonly Color _emerald;
        private readonly Color _gold;
        private readonly float _duration;
        private float _elapsed;

        public AllyHealCrossNode(float maxRadius, Color emerald, Color gold, float duration)
        {
            _maxRadius = Math.Max(20f, maxRadius);
            _emerald = emerald;
            _gold = gold;
            _duration = Math.Max(0.18f, duration);
        }

        public override void _Process(double delta)
        {
            _elapsed += (float)Math.Clamp(delta, 0.0, 0.1);
            if (_elapsed >= _duration)
            {
                QueueFree();
                return;
            }
            QueueRedraw();
        }

        public override void _Draw()
        {
            var t = Math.Clamp(_elapsed / _duration, 0f, 1f);
            var alpha = 1f - t;
            var riseY = Snap2(-12f - 22f * t);

            // 4 颗上升翠绿/圣金 2×2 像素微粒（无地面向量波纹环）
            for (var i = 0; i < 4; i++)
            {
                var phase = Math.Clamp(t * 1.15f - i * 0.08f, 0f, 1f);
                var mx = Snap2(((i - 1.5f) * 8f) + MathF.Sin(phase * MathF.PI * 2f + i) * 2f);
                var my = Snap2(2f - phase * MathF.Min(26f, _maxRadius * 0.65f));
                var col = (i & 1) == 0 ? _emerald : _gold;
                DrawRect(new Rect2(mx - 1f, my - 1f, 2f, 2f), col with { A = alpha });
            }

            // 缓缓升起的圣光像素十字（纯图形，零数字）
            var crossCenter = new Vector2(0f, riseY);
            var arm = 8.5f * (1f + 0.15f * MathF.Sin(t * MathF.PI));
            var thick = 3.6f;
            DrawRect(new Rect2(crossCenter.X - thick * 0.5f - 1f, crossCenter.Y - arm - 1f, thick + 2f, arm * 2f + 2f), _gold with { A = 0.55f * alpha });
            DrawRect(new Rect2(crossCenter.X - arm - 1f, crossCenter.Y - thick * 0.5f - 1f, arm * 2f + 2f, thick + 2f), _gold with { A = 0.55f * alpha });
            DrawRect(new Rect2(crossCenter.X - thick * 0.5f, crossCenter.Y - arm, thick, arm * 2f), _emerald with { A = alpha });
            DrawRect(new Rect2(crossCenter.X - arm, crossCenter.Y - thick * 0.5f, arm * 2f, thick), _emerald with { A = alpha });
            DrawRect(new Rect2(crossCenter.X - 1f, crossCenter.Y - 1f, 2f, 2f), Colors.White with { A = alpha });
        }
    }

    /// <summary>
    /// D3 敌怪/Boss 攻击前摇预警渲染节点：
    /// 1. TelegraphSniperLine：猩红激光瞄准线（随时间变细变亮闪烁）
    /// 2. TelegraphKamikazeCircle：膨胀闪烁橙红爆炸预警圈 + 收缩倒计时环
    /// 3. TelegraphHazardDrop：紫橙落点危险区预警圈
    /// 4. TelegraphChargerLine：宽红带方向箭头的冲锋预警红带
    /// 5. TelegraphColossusLaser：粗金红巨像蓄力激光预警束
    /// </summary>
    private sealed partial class AttackTelegraphNode : Node2D
    {
        private readonly TelegraphKind _kind;
        private readonly Vector2 _start;
        private readonly Vector2 _end;
        private readonly float _sizePx;
        private readonly float _duration;
        private readonly Color _primary;
        private readonly Color _secondary;
        private readonly Color _core;
        private readonly Action<AttackTelegraphNode>? _onDispose;
        private float _elapsed;
        private bool _disposed;

        public AttackTelegraphNode(
            TelegraphKind kind,
            Vector2 start,
            Vector2 end,
            float sizePx,
            float duration,
            Color primary,
            Color secondary,
            Color core,
            Action<AttackTelegraphNode>? onDispose = null)
        {
            _kind = kind;
            _start = start;
            _end = end;
            _sizePx = Math.Max(4f, sizePx);
            _duration = Math.Max(0.08f, duration);
            _primary = primary;
            _secondary = secondary;
            _core = core;
            _onDispose = onDispose;
        }

        private void NotifyDisposed()
        {
            if (_disposed)
                return;
            _disposed = true;
            _onDispose?.Invoke(this);
        }

        public override void _ExitTree()
        {
            NotifyDisposed();
        }

        public override void _Process(double delta)
        {
            _elapsed += (float)Math.Clamp(delta, 0.0, 0.1);
            if (_elapsed >= _duration)
            {
                NotifyDisposed();
                QueueFree();
                return;
            }
            QueueRedraw();
        }

        public override void _Draw()
        {
            var t = Math.Clamp(_elapsed / _duration, 0f, 1f);
            switch (_kind)
            {
                case TelegraphKind.TelegraphSniperLine:
                    DrawSniperLine(t);
                    break;
                case TelegraphKind.TelegraphKamikazeCircle:
                    DrawKamikazeCircle(t);
                    break;
                case TelegraphKind.TelegraphHazardDrop:
                    DrawHazardDrop(t);
                    break;
                case TelegraphKind.TelegraphChargerLine:
                    DrawChargerBand(t);
                    break;
                case TelegraphKind.TelegraphColossusLaser:
                    DrawColossusLaserCharge(t);
                    break;
            }
        }

        private void DrawSniperLine(float t)
        {
            // 随时间变细变亮，末段高频闪烁提示即将击发
            var flickerFreq = t > 0.65f ? 38f : 16f;
            var flicker = 0.68f + 0.32f * MathF.Sin(_elapsed * flickerFreq);
            var outerWidth = Mathf.Lerp(7.5f, 2.2f, t);
            var coreWidth = Mathf.Lerp(2.2f, 1.3f, t);
            var intensity = Mathf.Lerp(0.55f, 1.0f, t) * flicker;

            DrawLine(_start, _end, _primary with { A = 0.42f * intensity }, outerWidth);
            DrawLine(_start, _end, _secondary with { A = 0.90f * intensity }, outerWidth * 0.45f);
            DrawLine(_start, _end, _core with { A = intensity }, coreWidth);

            // 起点狙击红点与终点 2px 像素 L 型锁定角标
            var startSnap = Snap2(_start);
            var endSnap = Snap2(_end);
            DrawRect(new Rect2(startSnap.X - 2f, startSnap.Y - 2f, 4f, 4f), _secondary with { A = intensity });
            DrawRect(new Rect2(endSnap.X - 2f, endSnap.Y - 2f, 4f, 4f), _core with { A = intensity });

            var bracketOffset = Snap2(MathF.Max(4f, Mathf.Lerp(12f, 4f, t)));
            const float arm = 4f;
            const float thick = 2f;
            var bracketColor = _primary with { A = intensity };
            // 左上
            DrawRect(new Rect2(endSnap.X - bracketOffset, endSnap.Y - bracketOffset, arm, thick), bracketColor);
            DrawRect(new Rect2(endSnap.X - bracketOffset, endSnap.Y - bracketOffset, thick, arm), bracketColor);
            // 右上
            DrawRect(new Rect2(endSnap.X + bracketOffset - arm, endSnap.Y - bracketOffset, arm, thick), bracketColor);
            DrawRect(new Rect2(endSnap.X + bracketOffset - thick, endSnap.Y - bracketOffset, thick, arm), bracketColor);
            // 左下
            DrawRect(new Rect2(endSnap.X - bracketOffset, endSnap.Y + bracketOffset - thick, arm, thick), bracketColor);
            DrawRect(new Rect2(endSnap.X - bracketOffset, endSnap.Y + bracketOffset - arm, thick, arm), bracketColor);
            // 右下
            DrawRect(new Rect2(endSnap.X + bracketOffset - arm, endSnap.Y + bracketOffset - thick, arm, thick), bracketColor);
            DrawRect(new Rect2(endSnap.X + bracketOffset - thick, endSnap.Y + bracketOffset - arm, thick, arm), bracketColor);
        }

        private void DrawKamikazeCircle(float t)
        {
            var center = _start;
            var flashFreq = 14f + 26f * t;
            var flash = 0.60f + 0.40f * MathF.Sin(_elapsed * flashFreq);
            var radius = _sizePx * (0.86f + 0.14f * MathF.Sin(t * MathF.PI * 0.5f));

            // 膨胀闪烁橙红爆炸填充圈
            DrawCircle(center, radius, _secondary with { A = (0.14f + 0.28f * t) * flash });
            DrawArc(center, radius, 0f, Mathf.Tau, 32, _secondary with { A = 0.95f * flash }, 2.8f + 1.2f * t);

            // 收缩倒计时内环（从边界向圆心收敛至引爆点）
            var countdownR = MathF.Max(3f, radius * (1f - t));
            DrawArc(center, countdownR, 0f, Mathf.Tau, 28, _core with { A = 0.96f }, 2.4f);

            // 中心爆炸警示 X 与脉动红心
            var crossArm = 7f + 4f * t;
            DrawLine(center + new Vector2(-crossArm, -crossArm), center + new Vector2(crossArm, crossArm), _primary with { A = flash }, 2.4f);
            DrawLine(center + new Vector2(crossArm, -crossArm), center + new Vector2(-crossArm, crossArm), _primary with { A = flash }, 2.4f);
            DrawCircle(center, 4.5f + 3.5f * t, _core with { A = 0.85f * flash });
        }

        private void DrawHazardDrop(float t)
        {
            var target = _end;
            var radius = MathF.Max(22f, _sizePx);
            var pulse = 0.72f + 0.28f * MathF.Sin(_elapsed * 18f);

            // 紫橙落点危险区底圈（移除外层冗余 12 段旋转虚线环）
            DrawCircle(target, radius, _primary with { A = 0.16f + 0.22f * t });
            DrawArc(target, radius, 0f, Mathf.Tau, 32, _secondary with { A = 0.92f * pulse }, 2.6f);

            // 收缩倒计时落点环 + 抛物线坠落弹体剪影提示
            var innerR = MathF.Max(3f, radius * (1f - t));
            DrawArc(target, innerR, 0f, Mathf.Tau, 24, _core with { A = 0.94f }, 2.0f);
            if (_start.DistanceSquaredTo(target) > 16f)
            {
                var arcPos = _start.Lerp(target, t) + new Vector2(0f, -MathF.Sin(t * MathF.PI) * 46f);
                DrawCircle(arcPos, 6.5f, _secondary with { A = 0.88f });
                DrawCircle(arcPos, 3.2f, _core);
            }
        }

        private void DrawChargerBand(float t)
        {
            var diff = _end - _start;
            var len = diff.Length();
            if (len < 6f)
                return;

            var dir = diff / len;
            var perp = new Vector2(-dir.Y, dir.X);
            var halfW = MathF.Max(14f, _sizePx * 0.5f);
            var pulse = 0.72f + 0.28f * MathF.Sin(_elapsed * 22f);

            // 宽红冲锋预警带矩形
            var poly = new[]
            {
                _start + perp * halfW,
                _end + perp * halfW,
                _end - perp * halfW,
                _start - perp * halfW,
            };
            DrawColoredPolygon(poly, _primary with { A = (0.16f + 0.20f * t) * pulse });

            // 两侧高亮红边轨
            DrawLine(poly[0], poly[1], _primary with { A = 0.94f * pulse }, 2.6f);
            DrawLine(poly[3], poly[2], _primary with { A = 0.94f * pulse }, 2.6f);
            DrawLine(poly[1], poly[2], _secondary with { A = 0.90f }, 2.2f);

            // 沿冲锋方向滚动前进的 V 形方向箭头
            const float arrowSpacing = 34f;
            var scroll = (_elapsed * 96f) % arrowSpacing;
            var arrowHalfW = halfW * 0.62f;
            var arrowBack = 11f;
            for (var d = scroll + 12f; d < len - 6f; d += arrowSpacing)
            {
                var tip = _start + dir * d;
                var left = tip - dir * arrowBack + perp * arrowHalfW;
                var right = tip - dir * arrowBack - perp * arrowHalfW;
                DrawLine(left, tip, _core with { A = 0.92f * pulse }, 2.4f);
                DrawLine(right, tip, _core with { A = 0.92f * pulse }, 2.4f);
            }
        }

        private void DrawColossusLaserCharge(float t)
        {
            var diff = _end - _start;
            var len = diff.Length();
            if (len < 6f)
                return;

            var dir = diff / len;
            var perp = new Vector2(-dir.Y, dir.X);
            var halfW = MathF.Max(16f, _sizePx * 0.5f);
            var strobe = t > 0.72f ? (0.65f + 0.35f * MathF.Sin(_elapsed * 42f)) : (0.78f + 0.22f * MathF.Sin(_elapsed * 16f));

            // 粗金红巨像蓄力激光预警带
            var poly = new[]
            {
                _start + perp * halfW,
                _end + perp * halfW,
                _end - perp * halfW,
                _start - perp * halfW,
            };
            DrawColoredPolygon(poly, _secondary with { A = (0.14f + 0.22f * t) * strobe });

            // 随蓄力从外缘向中心收束的双道炽金蓄力轨
            var convergeOffset = halfW * (1f - t * 0.85f);
            DrawLine(_start + perp * convergeOffset, _end + perp * convergeOffset, _primary with { A = 0.95f * strobe }, 2.6f + 1.2f * t);
            DrawLine(_start - perp * convergeOffset, _end - perp * convergeOffset, _primary with { A = 0.95f * strobe }, 2.6f + 1.2f * t);

            // 中心高能预热金红激光芯
            DrawLine(_start, _end, _primary with { A = (0.45f + 0.50f * t) * strobe }, 3.0f + 5.0f * t);
            DrawLine(_start, _end, _core with { A = (0.55f + 0.45f * t) * strobe }, 1.4f + 2.4f * t);

            // 巨像发射口蓄力能量球与收束环
            var orbR = 10f + 12f * t;
            DrawCircle(_start, orbR, _secondary with { A = 0.35f * strobe });
            DrawArc(_start, orbR * (1.25f - 0.5f * t), 0f, Mathf.Tau, 24, _primary with { A = 0.95f * strobe }, 2.6f);
            DrawCircle(_start, 5f + 5f * t, _core with { A = strobe });
        }
    }

    /// <summary>轻量延迟回调节点（用于 Boss 击杀多段像素连环爆散，严格不动 Engine.TimeScale）。</summary>
    private sealed partial class DelayedBurstNode : Node
    {
        private readonly float _delaySec;
        private readonly Action _callback;
        private float _elapsed;
        private bool _fired;

        public DelayedBurstNode(float delaySec, Action callback)
        {
            _delaySec = MathF.Max(0.01f, delaySec);
            _callback = callback;
        }

        public override void _Process(double delta)
        {
            if (_fired)
                return;
            _elapsed += (float)Math.Clamp(delta, 0.0, 0.1);
            if (_elapsed >= _delaySec)
            {
                _fired = true;
                _callback();
                QueueFree();
            }
        }
    }

    /// <summary>跨角色化学反应双色 HDR 共鸣连携弧（连接触发者/搭档至反应核心，零伤害数字）。</summary>
    private sealed partial class CoopResonanceTetherNode : Node2D
    {
        private readonly Vector2 _actorPos;
        private readonly Vector2 _epicenterPos;
        private readonly Vector2? _partnerPos;
        private readonly Color _primary;
        private readonly Color _secondary;
        private readonly float _duration;
        private float _elapsed;

        public CoopResonanceTetherNode(
            Vector2 actorPos,
            Vector2 epicenterPos,
            Vector2? partnerPos,
            Color primary,
            Color secondary,
            float duration)
        {
            _actorPos = actorPos;
            _epicenterPos = epicenterPos;
            _partnerPos = partnerPos;
            _primary = primary;
            _secondary = secondary;
            _duration = MathF.Max(0.14f, duration);
        }

        public override void _Process(double delta)
        {
            _elapsed += (float)Math.Clamp(delta, 0.0, 0.1);
            if (_elapsed >= _duration)
            {
                QueueFree();
                return;
            }
            QueueRedraw();
        }

        public override void _Draw()
        {
            var t = Math.Clamp(_elapsed / _duration, 0f, 1f);
            var alpha = t < 0.2f ? t / 0.2f : (1f - (t - 0.2f) / 0.8f);
            var seed = (int)(_elapsed * 26f);

            if (_actorPos.DistanceSquaredTo(_epicenterPos) > 16f)
                DrawResonanceArc(_actorPos, _epicenterPos, _primary, _secondary, seed, alpha);
            if (_partnerPos.HasValue && _partnerPos.Value.DistanceSquaredTo(_epicenterPos) > 16f)
                DrawResonanceArc(_partnerPos.Value, _epicenterPos, _secondary, _primary, seed + 5, alpha);

            // 爆心 2px 网格十字星芒
            var ep = Snap2(_epicenterPos);
            var s = t < 0.45f ? 8f : 4f;
            DrawRect(new Rect2(ep.X - s * 0.5f, ep.Y - s * 0.5f, s, s), Colors.White with { A = alpha });
            DrawRect(new Rect2(ep.X - s * 1.5f, ep.Y - 1f, s * 3f, 2f), _primary with { A = alpha * 0.9f });
            DrawRect(new Rect2(ep.X - 1f, ep.Y - s * 1.5f, 2f, s * 3f), _secondary with { A = alpha * 0.9f });
        }

        private void DrawResonanceArc(Vector2 a, Vector2 b, Color outerCol, Color coreCol, int seed, float alpha)
        {
            var diff = b - a;
            var len = diff.Length();
            if (len < 4f)
                return;
            var dir = diff / len;
            var perp = new Vector2(-dir.Y, dir.X);
            const int segs = 10;
            var prev = a;
            for (var i = 1; i <= segs; i++)
            {
                var frac = (float)i / segs;
                var env = MathF.Sin(frac * MathF.PI);
                var wave = MathF.Sin(frac * MathF.PI * 2.5f - _elapsed * 18f) * 8.5f * env;
                var jag = i == segs ? 0f : (((i + seed) & 1) == 0 ? 1.8f : -1.8f) * env;
                var next = a.Lerp(b, frac) + perp * (wave + jag);
                DrawLine(prev, next, outerCol with { A = 0.72f * alpha }, 4.5f * alpha + 1.0f);
                DrawLine(prev, next, coreCol with { A = 0.96f * alpha }, 1.8f * alpha + 0.6f);
                prev = next;
            }
            var sa = Snap2(a);
            DrawRect(new Rect2(sa.X - 3f, sa.Y - 3f, 6f, 6f), coreCol with { A = alpha });
        }
    }
}
