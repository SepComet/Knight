#nullable enable
using System;
using System.Collections.Generic;
using Godot;

namespace SepCore.Battle;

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

    public void SpawnDamagePopup(Vector2 godotPos, int damage, bool isLocalTarget)
    {
        var isCrit = !isLocalTarget && damage >= 25;
        var color = isLocalTarget ? new Color("ff6b6b") : (isCrit ? new Color("fbbf24") : new Color("ffe066"));
        SpawnFloatingText(godotPos + new Vector2(0, -14), isCrit ? $"-{damage}!" : $"-{Math.Max(0, damage)}", color, isCrit ? 1.25f : 1.0f);
        SpawnImpactEffect(godotPos, color, isCrit);
        PlaySfx(SfxHit);
    }

    public void SpawnImpactEffect(Vector2 godotPos, Color color, bool big = false)
    {
        var scale = big ? 0.9f : 0.62f;
        SpawnSpriteSheetFx(godotPos, FxSmoke, 6, 22f, scale, (float)GD.RandRange(0.0, Math.Tau), new Color(color.R, color.G, color.B, 0.85f));
        SpawnSparkBurst(godotPos, color, big ? 8 : 5, big ? 26f : 16f);
    }

    public void SpawnHealOrBuffPopup(Vector2 godotPos, int healedHp, uint itemConfigId, uint newWeaponId = 0)
    {
        if (newWeaponId > 0)
        {
            var wp = GameCatalog.GetWeapon(newWeaponId);
            var wpColor = new Color(wp.GlowColorHex);
            SpawnFloatingText(godotPos + new Vector2(0, -20), $"装备: {wp.DisplayName}", wpColor, 1.05f);
            SpawnSpriteSheetFx(godotPos, FxMagicAura, 5, 16f, 1.4f, 0f, wpColor);
            SpawnRingEffect(godotPos, 30f, wpColor, 0.36f);
            PlaySfx(SfxBuff);
            return;
        }

        if (healedHp > 0)
        {
            var healColor = new Color("4ade80");
            SpawnFloatingText(godotPos + new Vector2(0, -18), $"+{healedHp} HP", healColor, 1.1f);
            SpawnSpriteSheetFx(godotPos, FxMagicAura, 5, 16f, 1.25f, 0f, healColor);
            PlaySfx(SfxHeal);
            return;
        }

        var (text, color) = itemConfigId switch
        {
            2 => ("攻击 +50%", new Color("fbbf24")),
            3 => ("护盾激活", new Color("38bdf8")),
            _ => ("道具拾取", new Color("a3e635")),
        };
        SpawnFloatingText(godotPos + new Vector2(0, -18), text, color, 1.05f);
        SpawnSpriteSheetFx(godotPos, FxMagicAura, 5, 16f, 1.25f, 0f, color);
        PlaySfx(SfxBuff);
    }

    public void SpawnSkillEffect(Vector2 godotPos, float facingRadians, uint skillId = 1)
    {
        switch (skillId)
        {
            case 2:
                SpawnSpriteSheetFx(godotPos, FxMagicAura, 5, 15f, 1.85f, 0f, new Color("4ade80"));
                SpawnRingEffect(godotPos, 46f, new Color("4ade80"), 0.35f);
                SpawnFloatingText(godotPos + new Vector2(0, -24), "圣盾守护!", new Color("4ade80"), 1.1f);
                break;
            case 3:
                SpawnSpriteSheetFx(godotPos, FxMagicSparkCircle, 6, 18f, 2.2f, 0f, new Color("c084fc"));
                SpawnSpriteSheetFx(godotPos, FxExplosion, 9, 24f, 1.45f, 0f, new Color("e879f9"));
                SpawnRingEffect(godotPos, 68f, new Color("c084fc"), 0.35f);
                SpawnFloatingText(godotPos + new Vector2(0, -24), "奥术新星!", new Color("c084fc"), 1.15f);
                break;
            case 4:
                SpawnSpriteSheetFx(godotPos, FxMagicSparkCircle, 6, 16f, 2.0f, 0f, new Color("fde047"));
                SpawnRingEffect(godotPos, 64f, new Color("fde047"), 0.35f);
                SpawnFloatingText(godotPos + new Vector2(0, -24), "群体治疗!", new Color("fde047"), 1.1f);
                break;
            default:
                var slashOffset = Vector2.FromAngle(facingRadians) * 18f;
                SpawnSpriteSheetFx(godotPos + slashOffset, FxSlashCurved, 4, 22f, 1.65f, facingRadians, new Color("7dd3fc"));
                SpawnSpriteSheetFx(godotPos, FxCircularSlash, 4, 20f, 1.35f, facingRadians, new Color("bae6fd"));
                SpawnFloatingText(godotPos + new Vector2(0, -24), "冲刺斩!", new Color("7dd3fc"), 1.1f);
                break;
        }
        PlaySfx(skillId == 4 ? SfxHeal : SfxSkill);
    }

    public void PlayShootSfx() => PlaySfx(SfxShoot);
    public void PlayDoorOpenSfx() => PlaySfx(SfxDoorOpen);
    public void PlayResultSfx(bool victory) => PlaySfx(victory ? SfxVictory : SfxDefeat);

    private void SpawnFloatingText(Vector2 pos, string text, Color color, float scale = 1f)
    {
        var popup = new FloatingTextNode(text, color, scale) { Position = pos };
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

    private void SpawnSpriteSheetFx(Vector2 pos, string texturePath, int hframes, float fps, float scale, float rotation, Color tint)
    {
        var tex = LoadCachedTexture(texturePath);
        if (tex == null)
            return;

        var fx = new SpriteSheetFxNode(tex, hframes, fps, scale, rotation, tint) { Position = pos };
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

        public SpriteSheetFxNode(Texture2D texture, int hframes, float fps, float scale, float rotation, Color tint)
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
        private float _elapsed;
        private const float Lifetime = 0.72f;

        public FloatingTextNode(string text, Color color, float baseScale)
        {
            _baseScale = baseScale;
            _driftX = (float)GD.RandRange(-14.0, 14.0);
            _label = new Label
            {
                Text = text,
                Position = new Vector2(-42, -10),
                Size = new Vector2(84, 22),
                PivotOffset = new Vector2(42, 11),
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

            var riseSpeed = _elapsed < 0.2f ? 48f : 26f;
            Position += new Vector2(_driftX * dt, -riseSpeed * dt);
            var alpha = _elapsed < 0.4f ? 1f : Math.Clamp(1f - (_elapsed - 0.4f) / (Lifetime - 0.4f), 0f, 1f);
            Modulate = new Color(1f, 1f, 1f, alpha);
            if (_elapsed >= Lifetime)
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
}
