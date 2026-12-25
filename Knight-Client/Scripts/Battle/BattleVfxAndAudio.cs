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
}

/// <summary>瞬时穿透光束调色板（纯 C#）。</summary>
public readonly record struct BeamVisualPalette(
    BeamColorScheme Scheme,
    string OuterColorHex,
    string MidColorHex,
    string CoreColorHex,
    string SparkColorHex,
    bool DualTone = false);

/// <summary>瞬时穿透光束交互物增幅配色解析器（纯 C#，可脱离 Godot 单元测试）。</summary>
public static class BeamVfxResolver
{
    public const float DefaultBeamDurationSec = 0.22f;

    public static BeamVisualPalette Resolve(uint enhanceFlags)
    {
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

    private readonly Dictionary<string, Texture2D?> _textureCache = new();

    private const string FxCircularSlash = "res://Textures/Ninja Adventure - Asset Pack/FX/Attack/CircularSlash/SpriteSheet.png";
    private const string FxSlashCurved = "res://Textures/Ninja Adventure - Asset Pack/FX/Attack/SlashCurved/SpriteSheet.png";
    private const string FxSlashDoubleCurved = "res://Textures/Ninja Adventure - Asset Pack/FX/Attack/SlashDoubleCurved/SpriteSheet.png";
    private const string FxCutX = "res://Textures/Ninja Adventure - Asset Pack/FX/Attack/CutX/SpriteSheet.png";
    private const string FxThunder = "res://Textures/Ninja Adventure - Asset Pack/FX/Elemental/Thunder/SpriteSheet.png";
    private const string FxMagicSparkCircle = "res://Textures/Ninja Adventure - Asset Pack/FX/Magic/Circle/SpriteSheetSpark.png";
    private const string FxMagicAura = "res://Textures/Ninja Adventure - Asset Pack/FX/Magic/Aura/SpriteSheet.png";
    private const string FxShieldBlue = "res://Textures/Ninja Adventure - Asset Pack/FX/Magic/Shield/SpriteSheetBlue.png";
    private const string FxExplosion = "res://Textures/Ninja Adventure - Asset Pack/FX/Elemental/Explosion/SpriteSheet.png";
    private const string FxSmoke = "res://Textures/Ninja Adventure - Asset Pack/FX/Smoke/Smoke/SpriteSheet.png";

    public override void _Ready()
    {
        ZIndex = 50;
    }

    public void SpawnDamagePopup(
        Vector2 godotPos,
        int damage,
        bool isLocalTarget,
        bool isCrit = false,
        int shieldAbsorbed = 0)
    {
        if (damage <= 0 && shieldAbsorbed > 0)
        {
            SpawnImpactEffect(godotPos, new Color("60a5fa"), false);
            SoundComponent.Instance?.PlaySound(SoundId.Hit);
            return;
        }

        var showCrit = isCrit && !isLocalTarget;
        if (shieldAbsorbed > 0)
            SpawnImpactEffect(godotPos, new Color("60a5fa"), false);

        if (showCrit)
        {
            SpawnSparkBurst(godotPos, new Color("fbbf24"), 7, 24f);
            SpawnRingEffect(godotPos, 18f, new Color("fde047"), 0.16f);
        }
        else
        {
            var impactColor = isLocalTarget ? new Color("ff6b6b") : new Color("ffe066");
            SpawnImpactEffect(godotPos, impactColor, false);
        }

        SoundComponent.Instance?.PlaySound(SoundId.Hit);
    }

    /// <summary>反弹等离子球撞墙弹射火花与轻脆回弹音效。</summary>
    public void SpawnBounceSpark(Vector2 godotPos, Color color)
    {
        SpawnSparkBurst(godotPos, color, 6, 20f);
        SpawnRingEffect(godotPos, 16f, color, 0.16f);
        SoundComponent.Instance?.PlaySound(SoundId.Bounce);
    }

    /// <summary>瞬时直线穿透光束特效（脉冲激光枪等）：外发光 + 亮白核心 + 终点火花 + 0.22s 淡出，支持交互物增幅染色与激光音效。</summary>
    public void SpawnBeamEffect(Vector2 startGodot, Vector2 endGodot, uint enhanceFlags = 0u)
    {
        if (!startGodot.IsFinite() || !endGodot.IsFinite())
            return;

        var palette = BeamVfxResolver.Resolve(enhanceFlags);
        var outer = new Color(palette.OuterColorHex);
        var mid = new Color(palette.MidColorHex);
        var core = new Color(palette.CoreColorHex);
        var spark = new Color(palette.SparkColorHex);

        var beamNode = new BeamEffectNode(
            startGodot,
            endGodot,
            outer,
            mid,
            core,
            palette.DualTone,
            BeamVfxResolver.DefaultBeamDurationSec)
        {
            ZIndex = 49,
        };
        AddChild(beamNode);

        SpawnSparkBurst(endGodot, spark, 8, 28f);
        SpawnRingEffect(endGodot, 20f, mid, 0.18f);
        SpawnSparkBurst(startGodot, mid, 4, 16f);

        SoundComponent.Instance?.PlaySound(SoundId.MeleeLightsaber);
        if (palette.Scheme is BeamColorScheme.Thunder or BeamColorScheme.FlameThunder)
            SoundComponent.Instance?.PlaySound(SoundId.MeleeThunder);
        else if (palette.Scheme is BeamColorScheme.Flame or BeamColorScheme.FlameArcane)
            SoundComponent.Instance?.PlaySound(SoundId.Fireball);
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
            };
            AddChild(slamNode);

            var (slamPrimary, slamAccent) = enhanceVisual switch
            {
                MeleeEnhanceVisualKind.Flame => (new Color("f97316"), new Color("fef08a")),
                MeleeEnhanceVisualKind.Thunder => (new Color("38bdf8"), new Color("fde047")),
                MeleeEnhanceVisualKind.FlameThunder => (new Color("fb923c"), new Color("38bdf8")),
                _ => (new Color("f59e0b"), new Color("d6d3d1")),
            };
            SpawnRingEffect(godotPos, safeRange, slamPrimary, 0.28f);
            SpawnRingEffect(godotPos, safeRange * 0.68f, slamAccent, 0.22f);
            SpawnSparkBurst(godotPos, slamPrimary, 14, MathF.Min(56f, safeRange * 0.72f));
            SpawnSparkBurst(godotPos, slamAccent, 10, MathF.Min(44f, safeRange * 0.56f));
            SpawnSpriteSheetFx(godotPos, FxSmoke, 6, 20f, 0f, new Color(slamPrimary.R, slamPrimary.G, slamPrimary.B, 0.65f), 1.45f);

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
            SpawnRingEffect(sparkPos, 22f + Math.Min(16f, destroyedBullets * 4f), sparkColor, 0.20f);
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
                    SpawnRingEffect(pos, isElite ? 42f : 32f, strikeColor, 0.24f);
                    SpawnSparkBurst(pos, accent, isElite ? 12 : 8, isElite ? 34f : 24f);
                    SpawnSpriteSheetFx(pos, FxThunder, 8, 24f, 0f, strikeColor, isElite ? 1.55f : 1.2f);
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
                // 火奥超新星双色冲击波
                SpawnRingEffect(godotPos, safeRadius * 1.15f, primary, 0.48f);
                SpawnRingEffect(godotPos, safeRadius * 0.85f, secondary, 0.36f);
                SpawnSpriteSheetFx(godotPos, FxExplosion, 9, 22f, 0f, primary, 2.2f);
                SpawnSpriteSheetFx(godotPos, FxMagicSparkCircle, 6, 16f, 0f, secondary, 2.0f);
                SpawnSparkBurst(godotPos, primary, 14, 42f);
                SpawnSparkBurst(godotPos, secondary, 12, 36f);
                SpawnFloatingText(godotPos + new Vector2(0f, -30f), info.BannerText, new Color("fef08a"), 1.22f, lifetime: 1.05f, driftRange: 6f);
                SoundComponent.Instance?.PlaySound(SoundId.Fireball);
                SoundComponent.Instance?.PlaySound(SoundId.Magic1);
                break;

            case ComboEventKind.ComboSanctuaryBastion:
                // 圣域金蓝护盾共鸣波
                SpawnRingEffect(godotPos, safeRadius * 1.08f, primary, 0.44f);
                SpawnRingEffect(godotPos, safeRadius * 0.78f, secondary, 0.34f);
                SpawnSpriteSheetFx(godotPos, FxShieldBlue, 6, 16f, 0f, secondary, 2.0f);
                SpawnSpriteSheetFx(godotPos, FxMagicAura, 5, 14f, 0f, primary, 2.1f);
                SpawnSparkBurst(godotPos, primary, 10, 30f);
                SpawnSparkBurst(godotPos, secondary, 10, 28f);
                SpawnFloatingText(godotPos + new Vector2(0f, -28f), info.BannerText, primary, 1.15f, lifetime: 0.95f, driftRange: 4f);
                SoundComponent.Instance?.PlaySound(SoundId.Magic2);
                break;

            case ComboEventKind.ComboExecutionChain:
                // 暗紫金处决十字爆环
                AddChild(new ExecutionCrossBurstNode(safeRadius * 0.95f, primary, secondary, 0.42f) { Position = godotPos, ZIndex = 52 });
                SpawnRingEffect(godotPos, safeRadius, primary, 0.38f);
                SpawnRingEffect(godotPos, safeRadius * 0.65f, secondary, 0.28f);
                SpawnSpriteSheetFx(godotPos, FxCutX, 4, 18f, 0f, primary, 2.2f);
                SpawnSparkBurst(godotPos, secondary, 14, 40f);
                SpawnSparkBurst(godotPos, primary, 10, 32f);
                SpawnFloatingText(godotPos + new Vector2(0f, -30f), info.BannerText, secondary, 1.20f, lifetime: 1.0f, driftRange: 6f);
                SoundComponent.Instance?.PlaySound(SoundId.Magic5);
                break;

            case ComboEventKind.ComboTeamRevive:
                // 圣金翠绿复活光柱
                AddChild(new RevivePillarNode(primary, secondary, 0.75f) { Position = godotPos, ZIndex = 52 });
                SpawnRingEffect(godotPos, MathF.Max(48f, safeRadius * 0.85f), primary, 0.50f);
                SpawnRingEffect(godotPos, MathF.Max(32f, safeRadius * 0.55f), secondary, 0.38f);
                SpawnSpriteSheetFx(godotPos, FxMagicAura, 5, 14f, 0f, primary, 2.2f);
                SpawnSparkBurst(godotPos, secondary, 12, 34f);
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
                SpawnSparkBurst(godotPos, secondary, 6, 22f);
                if (validSecondary.HasValue)
                    SpawnSparkBurst(validSecondary.Value, primary, 6, 22f);
                SoundComponent.Instance?.PlaySound(SoundId.MeleeThunder);
                break;

            case ComboEventKind.ComboGravityPull:
                // 深紫向心坍缩引力环 + 空间音效（无伤害数字）
                AddChild(new GravityImplosionNode(safeRadius, primary, secondary, 0.36f) { Position = godotPos, ZIndex = 47 });
                SpawnSparkBurst(godotPos, secondary, 10, 26f);
                SoundComponent.Instance?.PlaySound(SoundId.Magic5);
                break;

            case ComboEventKind.ComboAllyHeal:
                // 翠绿圣光十字/波纹 + 治疗音效（绝无伤害数字）
                AddChild(new AllyHealCrossNode(MathF.Min(safeRadius, 46f), primary, secondary, 0.42f) { Position = godotPos, ZIndex = 51 });
                SpawnRingEffect(godotPos, 28f, primary, 0.32f);
                SpawnSparkBurst(godotPos, secondary, 8, 22f);
                SoundComponent.Instance?.PlaySound(SoundId.Heal);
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
        SpawnSpriteSheetFx(godotPos, FxSmoke, 6, 22f, (float)GD.RandRange(0.0, Math.Tau), new Color(color.R, color.G, color.B, 0.85f), smokeScale);
        SpawnSparkBurst(godotPos, color, big ? 8 : 5, big ? 26f : 16f);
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
    {
        var primary = isEnergyOre ? new Color("38bdf8") : new Color("fbbf24");
        var bright = isEnergyOre ? new Color("bae6fd") : new Color("fef08a");

        SpawnSparkBurst(godotPos, primary, destroyed ? 14 : 7, destroyed ? 36f : 20f);
        SpawnSparkBurst(godotPos, bright, destroyed ? 8 : 4, destroyed ? 28f : 14f);

        if (destroyed)
        {
            SpawnRingEffect(godotPos, 38f, primary, 0.34f);
            SpawnSpriteSheetFx(godotPos, FxSmoke, 6, 20f, (float)GD.RandRange(0.0, Math.Tau), new Color(primary.R, primary.G, primary.B, 0.72f));
            SoundComponent.Instance?.PlaySound(SoundId.Buff);
        }
    }

    /// <summary>地牢商店展台购买成功时的金光环与飘字反馈。</summary>
    public void SpawnShopPurchaseEffect(Vector2 godotPos, uint shopPrice)
    {
        var gold = new Color("fbbf24");
        SpawnRingEffect(godotPos, 36f, gold, 0.38f);
        SpawnSparkBurst(godotPos, gold, 10, 26f);
        SpawnSpriteSheetFx(godotPos, FxMagicAura, 5, 16f, 0f, gold);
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
            SpawnRingEffect(godotPos, 28f, new Color("c084fc"), 0.32f);

        var playedHealSfx = false;
        var yOffset = -18f;
        foreach (var entry in entries)
        {
            var color = new Color(entry.ColorHex);
            switch (entry.Kind)
            {
                case PickupPopupKind.Weapon:
                    SpawnFloatingText(godotPos + new Vector2(0, yOffset - 2f), entry.Text, color, entry.Scale);
                    SpawnSpriteSheetFx(godotPos, FxMagicAura, 5, 16f, 0f, color);
                    SpawnRingEffect(godotPos, 30f, color, 0.36f);
                    SoundComponent.Instance?.PlaySound(SoundId.Buff);
                    yOffset -= 16f;
                    break;
                case PickupPopupKind.Gold:
                    SpawnFloatingText(godotPos + new Vector2(0, yOffset), entry.Text, color, entry.Scale);
                    SpawnSparkBurst(godotPos, color, 6, 18f);
                    SoundComponent.Instance?.PlaySound(SoundId.Buff);
                    yOffset -= 16f;
                    break;
                case PickupPopupKind.Heal:
                    SpawnFloatingText(godotPos + new Vector2(0, yOffset), entry.Text, color, entry.Scale);
                    SpawnSpriteSheetFx(godotPos, FxMagicAura, 5, 16f, 0f, color);
                    if (!playedHealSfx)
                    {
                        SoundComponent.Instance?.PlaySound(SoundId.Heal);
                        playedHealSfx = true;
                    }
                    yOffset -= 16f;
                    break;
                case PickupPopupKind.Energy:
                    SpawnFloatingText(godotPos + new Vector2(0, yOffset), entry.Text, color, entry.Scale);
                    SpawnSpriteSheetFx(godotPos, FxMagicAura, 5, 16f, 0f, color);
                    if (!playedHealSfx)
                    {
                        SoundComponent.Instance?.PlaySound(SoundId.Heal);
                        playedHealSfx = true;
                    }
                    yOffset -= 16f;
                    break;
                case PickupPopupKind.Buff:
                    SpawnFloatingText(godotPos + new Vector2(0, yOffset), entry.Text, color, entry.Scale);
                    SpawnSpriteSheetFx(godotPos, FxMagicAura, 5, 16f, 0f, color);
                    SoundComponent.Instance?.PlaySound(SoundId.Buff);
                    yOffset -= 16f;
                    break;
                case PickupPopupKind.Chest:
                    SpawnFloatingText(godotPos + new Vector2(0, yOffset - 4f), entry.Text, color, entry.Scale, lifetime: 0.92f);
                    SpawnRingEffect(godotPos, 36f, color, 0.40f);
                    SpawnSparkBurst(godotPos, color, 12, 30f);
                    SpawnSpriteSheetFx(godotPos, FxMagicAura, 5, 16f, 0f, color);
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
        var ringRadius = skill.VfxRingRadiusPx > 8f ? skill.VfxRingRadiusPx : 40f;
        switch (skill.Id)
        {
            case 1: // 骑士：烈焰战旗
                SpawnSpriteSheetFx(godotPos, FxMagicAura, 5, 16f, 0f, color);
                SpawnSpriteSheetFx(godotPos, FxExplosion, 9, 24f, 0f, new Color("fb923c"));
                SpawnSparkBurst(godotPos, new Color("fef08a"), 10, 26f);
                SpawnRingEffect(godotPos, ringRadius, color, 0.36f);
                SpawnFloatingText(godotPos + new Vector2(0, -24), skill.PopupText, color, 1.12f);
                SoundComponent.Instance?.PlaySound(SoundId.Fireball);
                break;
            case 2: // 游侠：弱点信标
                SpawnSpriteSheetFx(godotPos + Vector2.FromAngle(facingRadians) * 14f, FxSlashCurved, 4, 22f, facingRadians, color);
                SpawnSpriteSheetFx(godotPos, FxMagicAura, 5, 16f, 0f, new Color("fde047"));
                SpawnRingEffect(godotPos, ringRadius, color, 0.34f);
                SpawnFloatingText(godotPos + new Vector2(0, -24), skill.PopupText, color, 1.10f);
                SoundComponent.Instance?.PlaySound(SoundId.Skill);
                break;
            case 3: // 法师：奥术棱镜
                SpawnSpriteSheetFx(godotPos, FxMagicSparkCircle, 6, 18f, 0f, color);
                SpawnSpriteSheetFx(godotPos, FxExplosion, 9, 24f, 0f, new Color("e879f9"));
                SpawnRingEffect(godotPos, ringRadius, color, 0.36f);
                SpawnFloatingText(godotPos + new Vector2(0, -24), skill.PopupText, color, 1.15f);
                SoundComponent.Instance?.PlaySound(SoundId.Magic1);
                break;
            case 4: // 牧师：共鸣圣光阵
                SpawnSpriteSheetFx(godotPos, FxMagicSparkCircle, 6, 16f, 0f, color);
                SpawnSpriteSheetFx(godotPos, FxMagicAura, 5, 16f, 0f, new Color("fef08a"));
                SpawnRingEffect(godotPos, ringRadius, color, 0.38f);
                SpawnFloatingText(godotPos + new Vector2(0, -24), skill.PopupText, color, 1.10f);
                SoundComponent.Instance?.PlaySound(SoundId.Heal);
                break;
            case 5: // 圣骑士：单向转换光盾
                SpawnSpriteSheetFx(godotPos, FxShieldBlue, 6, 16f, 0f, color);
                SpawnSparkBurst(godotPos, new Color("bae6fd"), 8, 22f);
                SpawnRingEffect(godotPos, ringRadius, color, 0.36f);
                SpawnFloatingText(godotPos + new Vector2(0, -24), skill.PopupText, color, 1.12f);
                SoundComponent.Instance?.PlaySound(SoundId.Magic2);
                break;
            case 6: // 刺客：暗影裂隙
                SpawnSpriteSheetFx(godotPos + Vector2.FromAngle(facingRadians) * 18f, FxCutX, 4, 22f, facingRadians, color);
                SpawnSpriteSheetFx(godotPos, FxCircularSlash, 4, 20f, facingRadians, new Color("f43f5e"));
                SpawnSparkBurst(godotPos, new Color("fda4af"), 9, 26f);
                SpawnRingEffect(godotPos, ringRadius, color, 0.34f);
                SpawnFloatingText(godotPos + new Vector2(0, -24), skill.PopupText, color, 1.12f);
                SoundComponent.Instance?.PlaySound(SoundId.Magic5);
                break;
            default:
                var slashOffset = Vector2.FromAngle(facingRadians) * 18f;
                SpawnSpriteSheetFx(godotPos + slashOffset, FxSlashCurved, 4, 22f, facingRadians, color);
                SpawnSpriteSheetFx(godotPos, FxCircularSlash, 4, 20f, facingRadians, new Color("bae6fd"));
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

    private void SpawnRingEffect(Vector2 pos, float maxRadius, Color color, float duration)
    {
        var ring = new ExpandingRingNode(maxRadius, color, duration) { Position = pos };
        AddChild(ring);
    }

    private void SpawnSparkBurst(Vector2 pos, Color color, int count, float speed)
    {
        var burst = new SparkBurstNode(color, count, speed) { Position = pos };
        AddChild(burst);
    }

    private void SpawnSpriteSheetFx(Vector2 pos, string texturePath, int hframes, float fps, float rotation, Color tint, float scale = BattlePixelScale.Sprite)
    {
        var tex = LoadCachedTexture(texturePath);
        if (tex == null)
            return;

        var fx = new SpriteSheetFxNode(tex, hframes, fps, rotation, tint, scale) { Position = pos };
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
                var p = dir * (speed * Lifetime * distScale * 3.0f);
                var s = size * (1f - t * 0.6f);
                DrawRect(new Rect2(p - new Vector2(s * 0.5f, s * 0.5f), new Vector2(s, s)),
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

    private sealed partial class ExpandingRingNode : Node2D
    {
        private readonly float _maxRadius;
        private readonly Color _color;
        private readonly float _duration;
        private float _elapsed;

        public ExpandingRingNode(float maxRadius, Color color, float duration)
        {
            _maxRadius = maxRadius;
            _color = color;
            _duration = Math.Max(0.05f, duration);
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
            var radius = 6f + (_maxRadius - 6f) * t;
            var alpha = (1f - t) * 0.85f;
            DrawArc(Vector2.Zero, radius, 0f, Mathf.Tau, 24, new Color(_color.R, _color.G, _color.B, alpha), 2.5f);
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
            DrawCircle(Vector2.Zero, 6f * alpha, Colors.White with { A = alpha });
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

            // 脚底光环
            DrawArc(Vector2.Zero, 18f + 16f * t, 0f, Mathf.Tau, 24, _gold with { A = 0.85f * alpha }, 2.6f);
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
        private readonly Color _glowColor;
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
            _start = start;
            _end = end;
            _duration = Math.Max(0.01f, duration);
            _radius = radius;
            _elongated = elongated;
            _lengthScale = lengthScale;
            _coreColor = coreColor;
            _glowColor = glowColor;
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
            if (_elongated)
            {
                var halfLen = _radius * _lengthScale * 0.5f;
                var halfWidth = _radius * 0.6f;
                DrawRect(new Rect2(-halfLen * 1.2f, -halfWidth * 1.65f, halfLen * 2.4f, halfWidth * 3.3f), _glowColor);
                DrawRect(new Rect2(-halfLen, -halfWidth, halfLen * 2f, halfWidth * 2f), _coreColor);
                DrawRect(new Rect2(-halfLen * 0.6f, -halfWidth * 0.45f, halfLen * 1.2f, halfWidth * 0.9f), Colors.White);
            }
            else
            {
                DrawCircle(Vector2.Zero, _radius * 1.9f, _glowColor);
                DrawCircle(Vector2.Zero, _radius, _coreColor);
                DrawCircle(Vector2.Zero, _radius * 0.48f, Colors.White);
            }
        }
    }

    /// <summary>瞬时直线穿透激光束节点（外发光 + 亮白核心 + 终点闪光 + 0.22s 淡出）。</summary>
    private sealed partial class BeamEffectNode : Node2D
    {
        private readonly Vector2 _start;
        private readonly Vector2 _end;
        private readonly Color _outer;
        private readonly Color _mid;
        private readonly Color _core;
        private readonly bool _dualTone;
        private readonly float _duration;
        private float _elapsed;

        public BeamEffectNode(
            Vector2 start,
            Vector2 end,
            Color outer,
            Color mid,
            Color core,
            bool dualTone,
            float duration)
        {
            _start = start;
            _end = end;
            _outer = outer;
            _mid = mid;
            _core = core;
            _dualTone = dualTone;
            _duration = Math.Max(0.08f, duration);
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
            var widthScale = 1f - t * 0.65f;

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

            // 起点枪口爆闪 + 终点命中光晕
            DrawCircle(_start, 9f * widthScale, _mid with { A = 0.65f * alpha });
            DrawCircle(_start, 4.5f * widthScale, _core with { A = alpha });
            DrawCircle(_end, 12f * widthScale, _outer with { A = 0.50f * alpha });
            DrawCircle(_end, 6f * widthScale, _core with { A = alpha });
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
            var curR = MathF.Max(8f, _maxRadius * eased);

            // 地面震荡波填充 + 双层扩散环
            DrawCircle(Vector2.Zero, curR, _primary with { A = 0.18f * alpha });
            DrawArc(Vector2.Zero, curR, 0f, Mathf.Tau, 32, _primary with { A = 0.92f * alpha }, 4.2f * (1f - t * 0.5f));
            DrawArc(Vector2.Zero, curR * 0.72f, 0f, Mathf.Tau, 28, _secondary with { A = 0.80f * alpha }, 2.4f * (1f - t * 0.4f));

            // 8 道全向地裂锯齿纹
            for (var i = 0; i < 8; i++)
            {
                var ang = i * (Mathf.Tau / 8f);
                var dir = Vector2.FromAngle(ang);
                var perp = new Vector2(-dir.Y, dir.X);
                var len = _maxRadius * Math.Min(1f, eased * 1.1f);
                var p0 = dir * 6f;
                var p1 = dir * (len * 0.52f) + perp * ((i & 1) == 0 ? 4.5f : -4.5f);
                var p2 = dir * len;
                DrawLine(p0, p1, _crackColor with { A = 0.88f * alpha }, 2.4f);
                DrawLine(p1, p2, _secondary with { A = 0.78f * alpha }, 1.6f);
            }

            // 飞溅像素碎石块
            for (var i = 0; i < _debris.Length; i++)
            {
                var (dir, spd, size) = _debris[i];
                var dist = spd * eased;
                var jumpY = -MathF.Sin(t * MathF.PI) * 10f;
                var pos = dir * dist + new Vector2(0f, jumpY);
                var col = (i & 1) == 0 ? _secondary : new Color("a8a29e");
                DrawRect(new Rect2(pos - new Vector2(size * 0.5f, size * 0.5f), new Vector2(size, size)), col with { A = alpha });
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
                DrawCircle(_target.Value, 7f * alpha, _secondary with { A = alpha * 0.9f });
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
            DrawCircle(_origin, 6f * alpha, _primary with { A = alpha * 0.85f });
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

            // 外环与内环向中心快速坍缩
            var outerR = MathF.Max(4f, _maxRadius * (1f - t * 0.85f));
            var innerR = MathF.Max(2f, _maxRadius * 0.62f * (1f - t * 0.90f));
            DrawCircle(Vector2.Zero, outerR, _primary with { A = 0.16f * alpha });
            DrawArc(Vector2.Zero, outerR, 0f, Mathf.Tau, 30, _secondary with { A = 0.92f * alpha }, 2.8f);
            DrawArc(Vector2.Zero, innerR, t * 4f, t * 4f + Mathf.Tau, 24, _primary with { A = 0.95f * alpha }, 2.4f);

            // 8 道向心引力流线
            for (var i = 0; i < 8; i++)
            {
                var ang = i * (Mathf.Tau / 8f) + t * 1.4f;
                var dir = Vector2.FromAngle(ang);
                var pOuter = dir * outerR;
                var pInner = dir * MathF.Max(4f, outerR * 0.45f);
                DrawLine(pOuter, pInner, _secondary with { A = 0.82f * alpha }, 1.8f);
            }

            // 中心坍缩奇点核
            DrawCircle(Vector2.Zero, 8f * (1f - t * 0.4f), new Color("1e1b4b", 0.92f * alpha));
            DrawArc(Vector2.Zero, 8.5f * (1f - t * 0.35f), 0f, Mathf.Tau, 16, new Color("f5d0fe", alpha), 1.8f);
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
            var riseY = -12f - 22f * t;

            // 脚下翠绿圣光波纹
            DrawArc(Vector2.Zero, 8f + _maxRadius * t, 0f, Mathf.Tau, 24, _emerald with { A = 0.88f * alpha }, 2.4f);
            DrawArc(Vector2.Zero, 5f + _maxRadius * 0.65f * t, 0f, Mathf.Tau, 20, _gold with { A = 0.72f * alpha }, 1.6f);

            // 缓缓升起的圣光像素十字（纯图形，零数字）
            var crossCenter = new Vector2(0f, riseY);
            var arm = 8.5f * (1f + 0.15f * MathF.Sin(t * MathF.PI));
            var thick = 3.6f;
            DrawRect(new Rect2(crossCenter.X - thick * 0.5f - 1f, crossCenter.Y - arm - 1f, thick + 2f, arm * 2f + 2f), _gold with { A = 0.55f * alpha });
            DrawRect(new Rect2(crossCenter.X - arm - 1f, crossCenter.Y - thick * 0.5f - 1f, arm * 2f + 2f, thick + 2f), _gold with { A = 0.55f * alpha });
            DrawRect(new Rect2(crossCenter.X - thick * 0.5f, crossCenter.Y - arm, thick, arm * 2f), _emerald with { A = alpha });
            DrawRect(new Rect2(crossCenter.X - arm, crossCenter.Y - thick * 0.5f, arm * 2f, thick), _emerald with { A = alpha });
            DrawRect(new Rect2(crossCenter.X - 1.5f, crossCenter.Y - 1.5f, 3f, 3f), Colors.White with { A = alpha });
        }
    }
}
