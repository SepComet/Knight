#nullable enable
using System;
using System.Collections.Generic;
using Godot;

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
/// - 当增量均为 0 时仅在 Luban 配置显式提供 <c>PopupText</c> 时生成增益飘字，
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
        {
            entries.Add(chestEntry);
            return entries;
        }

        if (TryResolveBuffPopup(itemConfigId, out var buffEntry))
            entries.Add(buffEntry);

        return entries;
    }

    public static bool TryResolveChestPopup(uint itemConfigId, out PickupPopupEntry entry)
    {
        if (GameCatalog.IsChestPickup(itemConfigId) && GameCatalog.TryGetItem(itemConfigId, out var item))
        {
            var text = !string.IsNullOrWhiteSpace(item.PopupText)
                ? item.PopupText
                : (item.EffectType == GameCatalog.ItemEffectWeaponChest ? "开启武器宝箱!" : "开启奖励宝箱!");
            var colorHex = !string.IsNullOrWhiteSpace(item.AccentColorHex) ? item.AccentColorHex : "fbbf24";
            var scale = item.EffectType == GameCatalog.ItemEffectWeaponChest ? 1.22f : 1.15f;
            entry = new PickupPopupEntry(PickupPopupKind.Chest, text, colorHex, scale);
            return true;
        }

        entry = default;
        return false;
    }

    public static bool TryResolveBuffPopup(uint itemConfigId, out PickupPopupEntry entry)
    {
        if (GameCatalog.TryGetItem(itemConfigId, out var item) && !string.IsNullOrWhiteSpace(item.PopupText))
        {
            entry = new PickupPopupEntry(PickupPopupKind.Buff, item.PopupText, item.AccentColorHex, 1.05f);
            return true;
        }
        entry = default;
        return false;
    }
}

/// <summary>
/// 战斗特效与音效管理器：
/// - 战斗伤害不显示具体数字，仅以受击火花 / 暴击星爆 / 护盾蓝光与音效反馈
/// - 弹跳描边飘字（仅保留拾取 / 回血 / 回蓝 / 金币 / 商店 / 增益提示）
/// - Ninja Adventure FX 序列帧动画（斩击、爆发、治疗、烟尘火花）
/// - 复用 Ninja Adventure 音效资源，静默兼容无音频设备（headless）环境
/// </summary>
public partial class BattleVfxAndAudio : Node2D
{
    public const float BulletImpactSmokeScale = 0.75f;
    public const float ExplosiveImpactSmokeScale = 1.35f;

    private const int AudioPoolSize = 6;
    private readonly List<AudioStreamPlayer> _audioPool = new();
    private readonly Dictionary<string, AudioStream?> _streamCache = new();
    private readonly Dictionary<string, Texture2D?> _textureCache = new();
    private int _audioIndex;

    private const string SfxHit = "res://Textures/Ninja Adventure - Asset Pack/Audio/Sounds/Hit & Impact/Hit1.wav";
    private const string SfxShoot = "res://Textures/Ninja Adventure - Asset Pack/Audio/Sounds/Whoosh & Slash/Launch.wav";
    private const string SfxSkill = "res://Textures/Ninja Adventure - Asset Pack/Audio/Sounds/Whoosh & Slash/Slash.wav";
    private const string SfxMeleeSlash = "res://Textures/Ninja Adventure - Asset Pack/Audio/Sounds/Whoosh & Slash/Slash2.wav";
    private const string SfxMeleeLightsaber = "res://Textures/Ninja Adventure - Asset Pack/Audio/Sounds/Whoosh & Slash/Whoosh2.wav";
    private const string SfxMeleeThrust = "res://Textures/Ninja Adventure - Asset Pack/Audio/Sounds/Whoosh & Slash/Sword2.wav";
    private const string SfxMeleeThunder = "res://Textures/Ninja Adventure - Asset Pack/Audio/Sounds/Magic & Skill/Magic3.wav";
    private const string SfxDeflect = "res://Textures/Ninja Adventure - Asset Pack/Audio/Sounds/Hit & Impact/Impact3.wav";
    private const string SfxBounce = "res://Textures/Ninja Adventure - Asset Pack/Audio/Sounds/Jump & Bounce/Bounce2.wav";
    private const string SfxHeal = "res://Textures/Ninja Adventure - Asset Pack/Audio/Sounds/Magic & Skill/Heal.wav";
    private const string SfxBuff = "res://Textures/Ninja Adventure - Asset Pack/Audio/Sounds/Bonus/PowerUp1.wav";
    private const string SfxDoorOpen = "res://Textures/Ninja Adventure - Asset Pack/Audio/Jingles/Secret1.wav";
    private const string SfxVictory = "res://Textures/Ninja Adventure - Asset Pack/Audio/Jingles/Success1.wav";
    private const string SfxDefeat = "res://Textures/Ninja Adventure - Asset Pack/Audio/Jingles/GameOver.wav";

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
    private const string SfxFireball = "res://Textures/Ninja Adventure - Asset Pack/Audio/Sounds/Elemental/Fireball.wav";
    private const string SfxMagic1 = "res://Textures/Ninja Adventure - Asset Pack/Audio/Sounds/Magic & Skill/Magic1.wav";
    private const string SfxMagic2 = "res://Textures/Ninja Adventure - Asset Pack/Audio/Sounds/Magic & Skill/Magic2.wav";
    private const string SfxMagic5 = "res://Textures/Ninja Adventure - Asset Pack/Audio/Sounds/Magic & Skill/Magic5.wav";

    public override void _Ready()
    {
        ZIndex = 50;
        for (var i = 0; i < AudioPoolSize; i++)
        {
            var player = new AudioStreamPlayer { VolumeDb = -8f };
            AddChild(player);
            _audioPool.Add(player);
        }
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
            PlaySfx(SfxHit);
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

        PlaySfx(SfxHit);
    }

    /// <summary>反弹等离子球撞墙弹射火花与轻脆回弹音效。</summary>
    public void SpawnBounceSpark(Vector2 godotPos, Color color)
    {
        SpawnSparkBurst(godotPos, color, 6, 20f);
        SpawnRingEffect(godotPos, 16f, color, 0.16f);
        PlaySfx(SfxBounce);
    }

    /// <summary>近战挥砍/前戳像素风特效（2× 像素预烘焙逐帧动画，严格对齐真实攻击范围与圆心角）、消弹火花与差异化音效。</summary>
    public void SpawnMeleeEffect(
        Vector2 godotPos,
        float facingRadians,
        uint weaponId,
        SepCore.Definition.MeleeAttackStyle attackStyle,
        float rangePx,
        float arcDegOrHalfWidthPx,
        int destroyedBullets,
        int swingSign = 1)
    {
        var safeRange = float.IsFinite(rangePx) && rangePx > 8f ? rangePx : 52f;
        var safeSign = swingSign >= 0 ? 1 : -1;

        if (attackStyle == SepCore.Definition.MeleeAttackStyle.MeleeStyleThrust)
        {
            var isThunder = weaponId == 14u;
            var halfWidth = float.IsFinite(arcDegOrHalfWidthPx) && arcDegOrHalfWidthPx > 4f
                ? arcDegOrHalfWidthPx
                : 14f;

            var frames = PixelMeleeVfxCache.GetThrustFrames(safeRange, halfWidth, isThunder);
            var thrustNode = new PixelMeleeFrameNode(frames.Textures, frames.PivotPx, 0.16f, facingRadians, 1, isAdditive: false)
            {
                Position = godotPos,
                ZIndex = 48,
            };
            AddChild(thrustNode);

            // 矛尖破风像素火星，标注真实最远打击点
            var tip = godotPos + Vector2.FromAngle(facingRadians) * safeRange;
            var sparkColor = isThunder ? new Color("7dd3fc") : new Color("fef08a");
            SpawnPixelSparks(tip, facingRadians, sparkColor, Colors.White, isThunder ? 7 : 5, 58f, 40f);

            if (isThunder)
                PlaySfx(SfxMeleeThunder);
            PlaySfx(SfxMeleeThrust);
        }
        else
        {
            var isLightsaber = weaponId == 12u;
            var arcDeg = float.IsFinite(arcDegOrHalfWidthPx) && arcDegOrHalfWidthPx > 15f
                ? arcDegOrHalfWidthPx
                : (isLightsaber ? 150f : 105f);

            var frames = PixelMeleeVfxCache.GetSlashFrames(safeRange, arcDeg, isLightsaber);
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
            var sparkMain = isLightsaber ? new Color("7dd3fc") : new Color("e2e8f0");
            var sparkAccent = isLightsaber ? new Color("fef08a") : Colors.White;
            SpawnPixelSparks(arcPoint, tangentAngle, sparkMain, sparkAccent, 6, 46f, 52f);

            PlaySfx(isLightsaber ? SfxMeleeLightsaber : SfxMeleeSlash);
        }

        if (destroyedBullets > 0)
        {
            var sparkPos = godotPos + Vector2.FromAngle(facingRadians) * MathF.Min(safeRange * 0.72f, 56f);
            var sparkColor = new Color("fef08a");
            SpawnPixelSparks(sparkPos, facingRadians, sparkColor, new Color("38bdf8"), Math.Min(14, 6 + destroyedBullets * 2), 68f, 180f);
            SpawnRingEffect(sparkPos, 22f + Math.Min(16f, destroyedBullets * 4f), sparkColor, 0.20f);
            var label = destroyedBullets > 1 ? $"消弹×{destroyedBullets}" : "格挡!";
            SpawnFloatingText(sparkPos + new Vector2(0, -14f), label, sparkColor, 1.02f, lifetime: 0.55f, driftRange: 8f);
            PlaySfx(SfxDeflect);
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
            PlaySfx(SfxBuff);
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
        PlaySfx(SfxBuff);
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
                    PlaySfx(SfxBuff);
                    yOffset -= 16f;
                    break;
                case PickupPopupKind.Gold:
                    SpawnFloatingText(godotPos + new Vector2(0, yOffset), entry.Text, color, entry.Scale);
                    SpawnSparkBurst(godotPos, color, 6, 18f);
                    PlaySfx(SfxBuff);
                    yOffset -= 16f;
                    break;
                case PickupPopupKind.Heal:
                    SpawnFloatingText(godotPos + new Vector2(0, yOffset), entry.Text, color, entry.Scale);
                    SpawnSpriteSheetFx(godotPos, FxMagicAura, 5, 16f, 0f, color);
                    if (!playedHealSfx)
                    {
                        PlaySfx(SfxHeal);
                        playedHealSfx = true;
                    }
                    yOffset -= 16f;
                    break;
                case PickupPopupKind.Energy:
                    SpawnFloatingText(godotPos + new Vector2(0, yOffset), entry.Text, color, entry.Scale);
                    SpawnSpriteSheetFx(godotPos, FxMagicAura, 5, 16f, 0f, color);
                    if (!playedHealSfx)
                    {
                        PlaySfx(SfxHeal);
                        playedHealSfx = true;
                    }
                    yOffset -= 16f;
                    break;
                case PickupPopupKind.Buff:
                    SpawnFloatingText(godotPos + new Vector2(0, yOffset), entry.Text, color, entry.Scale);
                    SpawnSpriteSheetFx(godotPos, FxMagicAura, 5, 16f, 0f, color);
                    PlaySfx(SfxBuff);
                    yOffset -= 16f;
                    break;
                case PickupPopupKind.Chest:
                    SpawnFloatingText(godotPos + new Vector2(0, yOffset - 4f), entry.Text, color, entry.Scale, lifetime: 0.92f);
                    SpawnRingEffect(godotPos, 36f, color, 0.40f);
                    SpawnSparkBurst(godotPos, color, 12, 30f);
                    SpawnSpriteSheetFx(godotPos, FxMagicAura, 5, 16f, 0f, color);
                    PlaySfx(SfxBuff);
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
                PlaySfx(SfxFireball);
                break;
            case 2: // 游侠：弱点信标
                SpawnSpriteSheetFx(godotPos + Vector2.FromAngle(facingRadians) * 14f, FxSlashCurved, 4, 22f, facingRadians, color);
                SpawnSpriteSheetFx(godotPos, FxMagicAura, 5, 16f, 0f, new Color("fde047"));
                SpawnRingEffect(godotPos, ringRadius, color, 0.34f);
                SpawnFloatingText(godotPos + new Vector2(0, -24), skill.PopupText, color, 1.10f);
                PlaySfx(SfxSkill);
                break;
            case 3: // 法师：奥术棱镜
                SpawnSpriteSheetFx(godotPos, FxMagicSparkCircle, 6, 18f, 0f, color);
                SpawnSpriteSheetFx(godotPos, FxExplosion, 9, 24f, 0f, new Color("e879f9"));
                SpawnRingEffect(godotPos, ringRadius, color, 0.36f);
                SpawnFloatingText(godotPos + new Vector2(0, -24), skill.PopupText, color, 1.15f);
                PlaySfx(SfxMagic1);
                break;
            case 4: // 牧师：共鸣圣光阵
                SpawnSpriteSheetFx(godotPos, FxMagicSparkCircle, 6, 16f, 0f, color);
                SpawnSpriteSheetFx(godotPos, FxMagicAura, 5, 16f, 0f, new Color("fef08a"));
                SpawnRingEffect(godotPos, ringRadius, color, 0.38f);
                SpawnFloatingText(godotPos + new Vector2(0, -24), skill.PopupText, color, 1.10f);
                PlaySfx(SfxHeal);
                break;
            case 5: // 圣骑士：单向转换光盾
                SpawnSpriteSheetFx(godotPos, FxShieldBlue, 6, 16f, 0f, color);
                SpawnSparkBurst(godotPos, new Color("bae6fd"), 8, 22f);
                SpawnRingEffect(godotPos, ringRadius, color, 0.36f);
                SpawnFloatingText(godotPos + new Vector2(0, -24), skill.PopupText, color, 1.12f);
                PlaySfx(SfxMagic2);
                break;
            case 6: // 刺客：暗影裂隙
                SpawnSpriteSheetFx(godotPos + Vector2.FromAngle(facingRadians) * 18f, FxCutX, 4, 22f, facingRadians, color);
                SpawnSpriteSheetFx(godotPos, FxCircularSlash, 4, 20f, facingRadians, new Color("f43f5e"));
                SpawnSparkBurst(godotPos, new Color("fda4af"), 9, 26f);
                SpawnRingEffect(godotPos, ringRadius, color, 0.34f);
                SpawnFloatingText(godotPos + new Vector2(0, -24), skill.PopupText, color, 1.12f);
                PlaySfx(SfxMagic5);
                break;
            default:
                var slashOffset = Vector2.FromAngle(facingRadians) * 18f;
                SpawnSpriteSheetFx(godotPos + slashOffset, FxSlashCurved, 4, 22f, facingRadians, color);
                SpawnSpriteSheetFx(godotPos, FxCircularSlash, 4, 20f, facingRadians, new Color("bae6fd"));
                SpawnFloatingText(godotPos + new Vector2(0, -24), skill.PopupText, color, 1.1f);
                PlaySfx(skill.HealHp > 0 || skill.HealShield > 0 ? SfxHeal : SfxSkill);
                break;
        }
    }

    public void PlayShootSfx() => PlaySfx(SfxShoot);
    public void PlayDoorOpenSfx() => PlaySfx(SfxDoorOpen);
    public void PlayResultSfx(bool victory) => PlaySfx(victory ? SfxVictory : SfxDefeat);

    /// <summary>切房或清空战场时释放全部瞬态视觉特效子节点（飘字/光环/火花/序列帧等），保留音频播放器池。</summary>
    public void ClearTransientEffects()
    {
        foreach (var child in GetChildren())
        {
            if (child is AudioStreamPlayer or AudioStreamPlayer2D)
                continue;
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

    private void PlaySfx(string resourcePath)
    {
        if (_audioPool.Count == 0 || !ResourceLoader.Exists(resourcePath))
            return;

        if (!_streamCache.TryGetValue(resourcePath, out var stream))
        {
            stream = GD.Load<AudioStream>(resourcePath);
            _streamCache[resourcePath] = stream;
        }

        if (stream == null)
            return;

        var player = _audioPool[_audioIndex];
        _audioIndex = (_audioIndex + 1) % _audioPool.Count;
        player.Stream = stream;
        player.Play();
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

        public static CachedMeleeFrames GetSlashFrames(float rangePx, float arcDeg, bool isLightsaber)
        {
            var radiusPx = Math.Clamp(Mathf.RoundToInt(rangePx / PixelScale), 8, 64);
            var arcKey = Math.Clamp(Mathf.RoundToInt(arcDeg / 5f) * 5, 30, 360);
            var key = $"slash:{radiusPx}:{arcKey}:{(isLightsaber ? 1 : 0)}";
            if (Cache.TryGetValue(key, out var hit))
                return hit;
            if (Cache.Count >= MaxCacheEntries)
                Cache.Clear();

            var built = BuildSlashFrames(radiusPx, arcKey, isLightsaber);
            Cache[key] = built;
            return built;
        }

        public static CachedMeleeFrames GetThrustFrames(float rangePx, float halfWidthPx, bool isThunder)
        {
            var lenPx = Math.Clamp(Mathf.RoundToInt(rangePx / PixelScale), 10, 80);
            var hwPx = Math.Clamp(Mathf.RoundToInt(halfWidthPx / PixelScale), 4, 20);
            var key = $"thrust:{lenPx}:{hwPx}:{(isThunder ? 1 : 0)}";
            if (Cache.TryGetValue(key, out var hit))
                return hit;
            if (Cache.Count >= MaxCacheEntries)
                Cache.Clear();

            var built = BuildThrustFrames(lenPx, hwPx, isThunder);
            Cache[key] = built;
            return built;
        }

        private static CachedMeleeFrames BuildSlashFrames(int r, int arcDeg, bool isLightsaber)
        {
            // 留出 6px 边距容纳尾部切线拖尾与星点，同时主刃外半径严格 <= r
            var pad = 6;
            var size = (r + pad) * 2;
            var cx = r + pad;
            var cy = r + pad;
            var arcRad = arcDeg * (MathF.PI / 180f);
            var startA = -arcRad * 0.5f;
            var endA = arcRad * 0.5f;

            var core = new Color(1f, 1f, 1f, 1f);
            var mid = isLightsaber ? new Color("7dd3fc") with { A = 0.96f } : new Color("e2e8f0") with { A = 0.94f };
            var edge = isLightsaber ? new Color("38bdf8") with { A = 0.85f } : new Color("94a3b8") with { A = 0.82f };
            var trail = isLightsaber ? new Color("38bdf8") with { A = 0.90f } : new Color("cbd5e1") with { A = 0.82f };
            var glintCore = isLightsaber ? new Color("fef08a") with { A = 1f } : new Color(1f, 1f, 1f, 1f);
            var glintHalo = isLightsaber ? new Color("facc15") with { A = 0.85f } : new Color("bae6fd") with { A = 0.78f };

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

        private static CachedMeleeFrames BuildThrustFrames(int lenPx, int halfWidthPx, bool isThunder)
        {
            var padX = 5;
            var padY = 6;
            var w = lenPx + padX * 2;
            var h = halfWidthPx * 2 + padY * 2;
            var cy = h / 2;

            var core = new Color(1f, 1f, 1f, 1f);
            var main = isThunder ? new Color("7dd3fc") with { A = 0.96f } : new Color("fde68a") with { A = 0.94f };
            var edge = isThunder ? new Color("38bdf8") with { A = 0.85f } : new Color("f59e0b") with { A = 0.85f };
            var ringCol = isThunder ? new Color("e0f2fe") with { A = 0.95f } : new Color(1f, 1f, 1f, 0.92f);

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

                // 4. 雷电长矛专属：2 道阶梯锯齿像素闪电（白核 + 电蓝边）
                if (isThunder && f <= 3)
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
}
