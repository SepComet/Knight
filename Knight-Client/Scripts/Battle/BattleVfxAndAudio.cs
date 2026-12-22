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
/// - 弹跳描边飘字（受击扣血 / 回血 / 增益提示）
/// - Ninja Adventure FX 序列帧动画（斩击、爆发、治疗、烟尘火花）
/// - 复用 Ninja Adventure 音效资源，静默兼容无音频设备（headless）环境
/// </summary>
public partial class BattleVfxAndAudio : Node2D
{
    private const int AudioPoolSize = 6;
    private readonly List<AudioStreamPlayer> _audioPool = new();
    private readonly Dictionary<string, AudioStream?> _streamCache = new();
    private readonly Dictionary<string, Texture2D?> _textureCache = new();
    private int _audioIndex;

    private const string SfxHit = "res://Textures/Ninja Adventure - Asset Pack/Audio/Sounds/Hit & Impact/Hit1.wav";
    private const string SfxShoot = "res://Textures/Ninja Adventure - Asset Pack/Audio/Sounds/Whoosh & Slash/Launch.wav";
    private const string SfxSkill = "res://Textures/Ninja Adventure - Asset Pack/Audio/Sounds/Whoosh & Slash/Slash.wav";
    private const string SfxHeal = "res://Textures/Ninja Adventure - Asset Pack/Audio/Sounds/Magic & Skill/Heal.wav";
    private const string SfxBuff = "res://Textures/Ninja Adventure - Asset Pack/Audio/Sounds/Bonus/PowerUp1.wav";
    private const string SfxDoorOpen = "res://Textures/Ninja Adventure - Asset Pack/Audio/Jingles/Secret1.wav";
    private const string SfxVictory = "res://Textures/Ninja Adventure - Asset Pack/Audio/Jingles/Success1.wav";
    private const string SfxDefeat = "res://Textures/Ninja Adventure - Asset Pack/Audio/Jingles/GameOver.wav";

    private const string FxCircularSlash = "res://Textures/Ninja Adventure - Asset Pack/FX/Attack/CircularSlash/SpriteSheet.png";
    private const string FxSlashCurved = "res://Textures/Ninja Adventure - Asset Pack/FX/Attack/SlashCurved/SpriteSheet.png";
    private const string FxMagicSparkCircle = "res://Textures/Ninja Adventure - Asset Pack/FX/Magic/Circle/SpriteSheetSpark.png";
    private const string FxMagicAura = "res://Textures/Ninja Adventure - Asset Pack/FX/Magic/Aura/SpriteSheet.png";
    private const string FxExplosion = "res://Textures/Ninja Adventure - Asset Pack/FX/Elemental/Explosion/SpriteSheet.png";
    private const string FxSmoke = "res://Textures/Ninja Adventure - Asset Pack/FX/Smoke/Smoke/SpriteSheet.png";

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
            var shieldColor = new Color("60a5fa");
            SpawnFloatingText(godotPos + new Vector2(0, -14), $"-{shieldAbsorbed} 盾", shieldColor, 0.95f);
            SpawnImpactEffect(godotPos, shieldColor, false);
            PlaySfx(SfxHit);
            return;
        }

        var effectiveCrit = isCrit || (!isLocalTarget && damage >= GameCatalog.Global.CritDisplayDamageThreshold);
        var color = isLocalTarget ? new Color("ff6b6b") : (effectiveCrit ? new Color("fbbf24") : new Color("ffe066"));
        SpawnFloatingText(godotPos + new Vector2(0, -14), effectiveCrit ? $"-{damage}!" : $"-{Math.Max(0, damage)}", color, effectiveCrit ? 1.25f : 1.0f);
        if (shieldAbsorbed > 0)
            SpawnFloatingText(godotPos + new Vector2(0, -28), $"-{shieldAbsorbed} 盾", new Color("60a5fa"), 0.85f);
        SpawnImpactEffect(godotPos, color, effectiveCrit);
        PlaySfx(SfxHit);
    }

    public void SpawnImpactEffect(Vector2 godotPos, Color color, bool big = false)
    {
        SpawnSpriteSheetFx(godotPos, FxSmoke, 6, 22f, (float)GD.RandRange(0.0, Math.Tau), new Color(color.R, color.G, color.B, 0.85f));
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
        switch (skill.Id)
        {
            case 2:
                SpawnSpriteSheetFx(godotPos, FxMagicAura, 5, 15f, 0f, color);
                SpawnRingEffect(godotPos, skill.VfxRingRadiusPx, color, 0.35f);
                SpawnFloatingText(godotPos + new Vector2(0, -24), skill.PopupText, color, 1.1f);
                break;
            case 3:
                SpawnSpriteSheetFx(godotPos, FxMagicSparkCircle, 6, 18f, 0f, color);
                SpawnSpriteSheetFx(godotPos, FxExplosion, 9, 24f, 0f, new Color("e879f9"));
                SpawnRingEffect(godotPos, skill.VfxRingRadiusPx, color, 0.35f);
                SpawnFloatingText(godotPos + new Vector2(0, -24), skill.PopupText, color, 1.15f);
                break;
            case 4:
                SpawnSpriteSheetFx(godotPos, FxMagicSparkCircle, 6, 16f, 0f, color);
                SpawnRingEffect(godotPos, skill.VfxRingRadiusPx, color, 0.35f);
                SpawnFloatingText(godotPos + new Vector2(0, -24), skill.PopupText, color, 1.1f);
                break;
            default:
                var slashOffset = Vector2.FromAngle(facingRadians) * 18f;
                SpawnSpriteSheetFx(godotPos + slashOffset, FxSlashCurved, 4, 22f, facingRadians, color);
                SpawnSpriteSheetFx(godotPos, FxCircularSlash, 4, 20f, facingRadians, new Color("bae6fd"));
                SpawnFloatingText(godotPos + new Vector2(0, -24), skill.PopupText, color, 1.1f);
                break;
        }
        PlaySfx(skill.HealHp > 0 || skill.HealShield > 0 ? SfxHeal : SfxSkill);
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

    private void SpawnSpriteSheetFx(Vector2 pos, string texturePath, int hframes, float fps, float rotation, Color tint)
    {
        var tex = LoadCachedTexture(texturePath);
        if (tex == null)
            return;

        var fx = new SpriteSheetFxNode(tex, hframes, fps, rotation, tint) { Position = pos };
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

        public SpriteSheetFxNode(Texture2D texture, int hframes, float fps, float rotation, Color tint)
        {
            Texture = texture;
            Hframes = Math.Max(1, hframes);
            Vframes = 1;
            Frame = 0;
            TextureFilter = TextureFilterEnum.Nearest;
            Scale = new Vector2(BattlePixelScale.Sprite, BattlePixelScale.Sprite); // 全局 2× 像素规则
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
