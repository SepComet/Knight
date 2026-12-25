#nullable enable
using System;
using Godot;
using SepCore.Battle;
using SepCore.Definition;

namespace SepCore.Gameplay.Player;

/// <summary>蓄力武器视觉阶段分类（纯 C#，可直接单元测试）。</summary>
public enum ChargeVisualStage
{
    None = 0,
    Charging = 1,
    Full = 2,
}

/// <summary>蓄力武器视觉渲染参数（纯 C#）。</summary>
public readonly record struct ChargeVisualInfo(
    ChargeVisualStage Stage,
    float Ratio,
    string PrimaryColorHex,
    string AccentColorHex);

/// <summary>蓄力武器视觉解析器（纯 C#，可脱离 Godot 单元测试）。</summary>
public static class ChargeVisualResolver
{
    public const float MinVisibleChargeRatio = 0.01f;
    public const float FullChargeThreshold = 0.95f;

    public static ChargeVisualInfo Resolve(float chargeRatio)
    {
        if (!float.IsFinite(chargeRatio) || chargeRatio <= MinVisibleChargeRatio)
            return new ChargeVisualInfo(ChargeVisualStage.None, 0f, "facc15", "fef08a");

        var clamped = Math.Clamp(chargeRatio, 0f, 1f);
        if (clamped >= FullChargeThreshold)
            return new ChargeVisualInfo(ChargeVisualStage.Full, clamped, "fef9c3", "ffffff");

        return new ChargeVisualInfo(ChargeVisualStage.Charging, clamped, "facc15", "fde047");
    }
}

/// <summary>
/// Renders Ninja Adventure direction columns and walk animation rows,
/// plus foot shadow, breathing/walk bob, squash &amp; stretch, hit-flash shader,
/// movement dust, and dash afterimages.
/// </summary>
public partial class PlayerPresentation : Node2D
{
    private const string HitFlashShaderPath = "res://Shaders/HitFlash.gdshader";

    /// <summary>武器挂点相对角色脚底原点的局部偏移（与枪口、鼠标瞄准原点共享唯一真源）。</summary>
    public static readonly Vector2 WeaponPivotOffset = new(0f, -6.5f);

    [Export] public PlayerMotor Motor { get; set; } = null!;
    [Export] public Texture2D IdleTexture { get; set; } = null!;
    [Export] public Texture2D WalkTexture { get; set; } = null!;
    [Export] public Texture2D DeadTexture { get; set; } = null!;
    [Export(PropertyHint.Range, "1,30,1")] public float WalkFramesPerSecond { get; set; } = 8;
    /// <summary>全局 2× 像素规则（1 源像素 = 2 世界像素），见 <see cref="SepCore.Battle.BattlePixelScale"/>。</summary>
    [Export(PropertyHint.Range, "1,4,1")] public float SpriteScale { get; set; } = SepCore.Battle.BattlePixelScale.Sprite;

    private Sprite2D _sprite = null!;
    private ShaderMaterial? _flashMaterial;
    private CpuParticles2D? _dustParticles;
    private WeaponRigNode? _weaponRig;
    private Vector2 _baseSpritePos;
    private Vector2 _squashScale = Vector2.One;
    private double _walkTime;
    private double _animTime;
    private float _hitFlashTimer;
    private float _hitFlashDuration = 0.11f;
    private float _dashTrailTimer;
    private float _dashTrailSpawnCooldown;
    private bool _facingLeft;

    public override void _Ready()
    {
        _sprite = GetNode<Sprite2D>("%BodySprite");
        _baseSpritePos = new Vector2(_sprite.Position.X, _sprite.Position.Y * SpriteScale);
        _sprite.Position = _baseSpritePos;
        _sprite.Scale = new Vector2(SpriteScale, SpriteScale);
        if (_sprite.Texture == null && IdleTexture != null)
            _sprite.Texture = IdleTexture;

        if (ResourceLoader.Exists(HitFlashShaderPath))
        {
            var shader = GD.Load<Shader>(HitFlashShaderPath);
            if (shader != null)
            {
                _flashMaterial = new ShaderMaterial { Shader = shader };
                _sprite.Material = _flashMaterial;
            }
        }

        _dustParticles = CreateDustParticles();
        AddChild(_dustParticles);
        MoveChild(_dustParticles, 0);

        _weaponRig = new WeaponRigNode { Position = WeaponPivotOffset };
        AddChild(_weaponRig);
    }

    private uint _characterId = 1;

    public uint CharacterId => _characterId;

    public static string GetCharacterFolderName(uint characterId)
    {
        if (SepCore.Battle.GameCatalog.IsLoaded)
        {
            var path = SepCore.Battle.GameCatalog.GetCharacter(characterId).PortraitTexturePath;
            const string marker = "/Actor/Character/";
            var idx = path.IndexOf(marker, StringComparison.Ordinal);
            if (idx >= 0)
            {
                var start = idx + marker.Length;
                var end = path.IndexOf('/', start);
                if (end > start)
                    return path[start..end];
            }
        }
        return "Knight";
    }

    /// <summary>记录当前角色 ID，并直接使用角色预制体导出的 Idle/Walk/Dead 贴图刷新精灵。</summary>
    public void SetCharacterAppearance(uint characterId)
    {
        _characterId = characterId > 0 ? characterId : 1u;

        if (_sprite != null && IsInstanceValid(_sprite))
        {
            if (Motor != null && !Motor.Alive)
                _sprite.Texture = DeadTexture;
            else if (Motor != null && Motor.IsMoving)
                _sprite.Texture = WalkTexture;
            else
                _sprite.Texture = IdleTexture;
        }
    }

    /// <summary>Triggers a white hit-flash on the character sprite.</summary>
    public void TriggerHitFlash(float duration = 0.11f)
    {
        _hitFlashDuration = Math.Max(0.02f, duration);
        _hitFlashTimer = _hitFlashDuration;
        _flashMaterial?.SetShaderParameter("flash_amount", 1.0f);
    }

    /// <summary>Applies an instantaneous squash/stretch impulse that smoothly recovers.</summary>
    public void TriggerSquash(Vector2 scale)
    {
        _squashScale = scale;
    }

    /// <summary>Spawns fading afterimages over a short duration (e.g. dash/skill).</summary>
    public void TriggerDashTrail(float duration = 0.22f)
    {
        _dashTrailTimer = Math.Max(_dashTrailTimer, duration);
        _dashTrailSpawnCooldown = 0f;
    }

    /// <summary>Updates the visual style of the held weapon.</summary>
    public void SetWeaponStyle(Color coreColor, Color glowColor, float barrelLength = 10f, uint weaponId = 1)
    {
        _weaponRig?.SetStyle(coreColor, glowColor, barrelLength, weaponId);
    }

    /// <summary>Triggers weapon recoil kickback, muzzle flash, and subtle body squash.</summary>
    public void TriggerAttackVisual()
    {
        _weaponRig?.TriggerRecoil();
        TriggerSquash(new Vector2(1.10f, 0.90f));
    }

    /// <summary>Triggers melee slash swing or spear thrust visual feedback on the held weapon. Returns the slash swing sign (+1/-1).</summary>
    public int TriggerMeleeAttackVisual(MeleeAttackStyle style, uint weaponId, float arcDeg = 135f)
    {
        var swingSign = _weaponRig?.TriggerMeleeAction(style, weaponId, arcDeg) ?? 1;
        if (style == MeleeAttackStyle.MeleeStyleThrust)
        {
            TriggerDashTrail(0.14f);
            TriggerSquash(new Vector2(1.22f, 0.82f));
        }
        else if (style == MeleeAttackStyle.MeleeStyleSlam)
        {
            TriggerSquash(new Vector2(1.30f, 0.72f));
        }
        else
        {
            TriggerSquash(new Vector2(1.10f, 0.90f));
        }
        return swingSign;
    }

    /// <summary>Returns the current world-space muzzle position of the held weapon.</summary>
    public Vector2 GetMuzzleGlobalPosition(float aimRadians)
    {
        if (_weaponRig != null)
            return _weaponRig.GetMuzzleGlobalPosition(aimRadians);
        return GlobalPosition + WeaponPivotOffset + Vector2.FromAngle(aimRadians) * 26f;
    }

    public override void _Process(double delta)
    {
        var dt = (float)Math.Clamp(delta, 0.0, 0.1);
        _animTime += dt;

        // Recover squash & stretch smoothly
        var squashAlpha = 1f - MathF.Exp(-18f * dt);
        _squashScale = _squashScale.Lerp(Vector2.One, squashAlpha);

        // Update hit flash
        if (_hitFlashTimer > 0f)
        {
            _hitFlashTimer = Math.Max(0f, _hitFlashTimer - dt);
            var amount = _hitFlashTimer / _hitFlashDuration;
            _flashMaterial?.SetShaderParameter("flash_amount", amount);
        }

        if (!Motor.Alive)
        {
            _sprite.Texture = DeadTexture;
            _sprite.Hframes = _sprite.Vframes = 1;
            _sprite.Frame = 0;
            _sprite.Scale = _squashScale * SpriteScale;
            _sprite.Rotation = 0f;
            _sprite.Position = _baseSpritePos;
            _sprite.Modulate = Colors.White;
            _walkTime = 0;
            _dashTrailTimer = 0f;
            if (_dustParticles != null)
                _dustParticles.Emitting = false;
            if (_weaponRig != null)
                _weaponRig.Visible = false;
            QueueRedraw();
            return;
        }

        if (Motor.IsDowned)
        {
            var crawling = Motor.IsMoving;
            _walkTime = crawling ? _walkTime + delta * 0.55 : 0;
            var downedFacing = Vector2.FromAngle(Motor.FacingRadians);
            if (downedFacing.X < -0.05f)
                _facingLeft = true;
            else if (downedFacing.X > 0.05f)
                _facingLeft = false;
            var downedDirection = _facingLeft ? 2 : 3;

            _sprite.Texture = crawling ? WalkTexture : IdleTexture;
            _sprite.Hframes = 4;
            _sprite.Vframes = crawling ? 4 : 1;
            _sprite.Frame = downedDirection + (crawling ? (int)(_walkTime * WalkFramesPerSecond) % 4 * 4 : 0);

            // 压低倒地爬行姿态 + 暗红脉动染色
            var pulse = 0.5f + 0.5f * MathF.Sin((float)_animTime * 6.5f);
            var crawlWobble = crawling ? MathF.Sin((float)_walkTime * 10f) * 0.12f : 0f;
            _sprite.Scale = new Vector2(1.16f, 0.66f) * SpriteScale;
            _sprite.Rotation = (_facingLeft ? -0.34f : 0.34f) + crawlWobble;
            _sprite.Position = _baseSpritePos + new Vector2(0f, 5.0f * SpriteScale);
            _sprite.Modulate = Motor.ReviveRatio > 0.01f
                ? new Color(0.88f, 1.0f, 0.88f, 1f).Lerp(new Color("86efac"), 0.35f * pulse)
                : new Color(0.95f, 0.36f, 0.36f, 1f).Lerp(new Color(0.68f, 0.16f, 0.20f, 1f), pulse);

            _dashTrailTimer = 0f;
            if (_dustParticles != null)
                _dustParticles.Emitting = crawling;
            if (_weaponRig != null)
                _weaponRig.Visible = false;
            QueueRedraw();
            return;
        }

        _sprite.Modulate = Colors.White;

        if (_weaponRig != null)
        {
            _weaponRig.Visible = true;
            _weaponRig.UpdateAim(Motor.FacingRadians, dt);
        }

        var walking = Motor.IsMoving;
        _walkTime = walking ? _walkTime + delta : 0;
        var facing = Vector2.FromAngle(Motor.FacingRadians);
        if (facing.X < -0.05f)
            _facingLeft = true;
        else if (facing.X > 0.05f)
            _facingLeft = false;
        var direction = _facingLeft ? 2 : 3;

        _sprite.Texture = walking ? WalkTexture : IdleTexture;
        _sprite.Hframes = 4;
        _sprite.Vframes = walking ? 4 : 1;
        _sprite.Frame = direction + (walking ? (int)(_walkTime * WalkFramesPerSecond) % 4 * 4 : 0);

        // Subtle breathing when idle, rhythmic bounce + tilt when walking
        var animScale = Vector2.One;
        var bobOffsetY = 0f;
        var tilt = 0f;
        if (walking)
        {
            var stepPhase = (float)(_walkTime * WalkFramesPerSecond * MathF.PI * 0.5f);
            bobOffsetY = -MathF.Abs(MathF.Sin(stepPhase)) * 1.6f;
            tilt = MathF.Sin(stepPhase) * 0.045f;
        }
        else
        {
            var breath = MathF.Sin((float)_animTime * 3.6f);
            animScale = new Vector2(1f - breath * 0.025f, 1f + breath * 0.04f);
            bobOffsetY = -breath * 0.35f;
        }

        var finalScale = new Vector2(_squashScale.X * animScale.X, _squashScale.Y * animScale.Y);
        _sprite.Scale = finalScale * SpriteScale;
        _sprite.Rotation = tilt;
        // Anchor squash/stretch near feet so the character doesn't float off the ground
        _sprite.Position = _baseSpritePos + new Vector2(0f, bobOffsetY + (1f - finalScale.Y) * 8f * SpriteScale);

        if (_dustParticles != null)
            _dustParticles.Emitting = walking;

        if (_dashTrailTimer > 0f)
        {
            _dashTrailTimer = Math.Max(0f, _dashTrailTimer - dt);
            _dashTrailSpawnCooldown -= dt;
            if (_dashTrailSpawnCooldown <= 0f)
            {
                SpawnGhostAfterimage();
                _dashTrailSpawnCooldown = 0.045f;
            }
        }

        QueueRedraw();
    }

    public override void _Draw()
    {
        // Soft layered pixel-art ground shadow beneath the character's feet
        var shadowAlpha = Motor.Alive ? 0.36f : 0.2f;
        var shadowScale = (Motor.Alive ? (Motor.IsDowned ? 1.15f : 1f) : 0.85f) * SpriteScale;
        DrawEllipse(new Vector2(0f, 3f * SpriteScale), 7.5f * shadowScale, 3.2f * shadowScale, new Color(0f, 0f, 0f, shadowAlpha));
        DrawEllipse(new Vector2(0f, 3f * SpriteScale), 5.2f * shadowScale, 2.0f * shadowScale, new Color(0f, 0f, 0f, shadowAlpha * 0.65f));

        if (Motor.Alive && Motor.IsDowned)
            DrawDownedOverlay();
        else if (Motor.Alive && Motor.ChargeRatio > ChargeVisualResolver.MinVisibleChargeRatio)
            DrawChargeOverlay(Motor.ChargeRatio);
    }

    private void DrawChargeOverlay(float chargeRatio)
    {
        var info = ChargeVisualResolver.Resolve(chargeRatio);
        if (info.Stage == ChargeVisualStage.None)
            return;

        var t = (float)_animTime;
        var isFull = info.Stage == ChargeVisualStage.Full;
        var pulse = 0.5f + 0.5f * MathF.Sin(t * (isFull ? 16f : 7f));
        var center = new Vector2(0f, 2f * SpriteScale);
        var ringRadius = 18.5f;
        var startAngle = -MathF.PI * 0.5f;
        var sweep = Mathf.Tau * info.Ratio;

        // 脚下深色底环
        DrawArc(center, ringRadius, 0f, Mathf.Tau, 28, new Color(0.05f, 0.07f, 0.12f, 0.70f), 3.6f);

        // 平滑填充的蓄力弧（暖黄 -> 满蓄金白高光）
        var primary = new Color(info.PrimaryColorHex);
        var accent = new Color(info.AccentColorHex);
        var fillColor = isFull ? primary.Lerp(accent, pulse) : primary.Lerp(accent, info.Ratio);
        DrawArc(center, ringRadius, startAngle, startAngle + sweep, Math.Max(8, (int)(28 * info.Ratio)), fillColor, isFull ? 4.2f : 3.4f);

        // 满蓄金白高光外闪环与四向星芒
        if (isFull)
        {
            var outerR = ringRadius + 4.0f + 1.8f * pulse;
            DrawArc(center, outerR, 0f, Mathf.Tau, 28, new Color(accent.R, accent.G, accent.B, 0.65f + 0.30f * pulse), 2.0f);
            for (var i = 0; i < 4; i++)
            {
                var ang = t * 2.4f + i * (MathF.PI * 0.5f);
                var pt = center + Vector2.FromAngle(ang) * outerR;
                DrawRect(new Rect2(pt - new Vector2(1.6f, 1.6f), new Vector2(3.2f, 3.2f)), Colors.White);
            }
        }

        // 脚下紧凑蓄力条（便于移动端窄视野快速读数）
        const float barW = 28f;
        const float barH = 3.5f;
        var barPos = new Vector2(-barW * 0.5f, 15.5f);
        DrawRect(new Rect2(barPos - Vector2.One, new Vector2(barW + 2f, barH + 2f)), new Color(0.05f, 0.06f, 0.10f, 0.90f));
        DrawRect(new Rect2(barPos, new Vector2(barW, barH)), new Color(0.16f, 0.19f, 0.26f, 0.85f));
        DrawRect(new Rect2(barPos, new Vector2(barW * info.Ratio, barH)), fillColor);
    }

    private void DrawDownedOverlay()
    {
        var t = (float)_animTime;
        var pulse = 0.5f + 0.5f * MathF.Sin(t * 6.0f);
        var rescueRadius = MathF.Max(24f, Motor.ReviveRadiusPixels);
        var beingRevived = Motor.ReviveRatio > 0.01f;
        var highlight = Motor.HighlightRescueZone;

        // 1. 脚下 2.0u 救援提示圈（对存活队友高亮翠绿/金色）
        var zoneColor = beingRevived
            ? new Color("4ade80")
            : (highlight ? new Color("facc15") : new Color("f87171"));
        var fillAlpha = beingRevived ? 0.18f + 0.08f * pulse : (highlight ? 0.14f + 0.08f * pulse : 0.08f + 0.04f * pulse);
        var ringAlpha = beingRevived ? 0.92f : (highlight ? 0.72f + 0.22f * pulse : 0.45f + 0.20f * pulse);
        var ringWidth = beingRevived || highlight ? 2.6f : 1.8f;

        DrawCircle(Vector2.Zero, rescueRadius, new Color(zoneColor.R, zoneColor.G, zoneColor.B, fillAlpha));
        const int dashCount = 16;
        for (var i = 0; i < dashCount; i++)
        {
            var a0 = t * (beingRevived ? 1.5f : 0.7f) + i * (Mathf.Tau / dashCount);
            var a1 = a0 + (Mathf.Tau / dashCount) * 0.62f;
            DrawArc(Vector2.Zero, rescueRadius, a0, a1, 4, new Color(zoneColor.R, zoneColor.G, zoneColor.B, ringAlpha), ringWidth);
        }

        // 2. 暗红脉动倒地描边环（角色身周）
        var dangerRingColor = beingRevived
            ? new Color("86efac", 0.85f)
            : new Color("ef4444", 0.55f + 0.40f * pulse);
        DrawArc(new Vector2(0f, -2f), 17f + 1.5f * pulse, 0f, Mathf.Tau, 24, dangerRingColor, 2.2f);

        // 3. 翠绿/金色救援进度环（ReviveRatio > 0 时高亮推进）
        var progressRadius = 23f;
        DrawArc(new Vector2(0f, -2f), progressRadius, 0f, Mathf.Tau, 28,
            new Color(0.06f, 0.09f, 0.14f, beingRevived ? 0.75f : 0.35f), 3.6f);
        if (beingRevived)
        {
            var startAngle = -MathF.PI * 0.5f;
            var sweep = Mathf.Tau * Math.Clamp(Motor.ReviveRatio, 0f, 1f);
            var progressCol = new Color("4ade80").Lerp(new Color("fde047"), Math.Clamp(Motor.ReviveRatio, 0f, 1f));
            DrawArc(new Vector2(0f, -2f), progressRadius, startAngle, startAngle + sweep, 32, progressCol, 4.2f);
            // 救援十字徽标脉冲
            var crossCenter = new Vector2(0f, -28f);
            DrawRect(new Rect2(crossCenter.X - 2f, crossCenter.Y - 6f, 4f, 12f), progressCol);
            DrawRect(new Rect2(crossCenter.X - 6f, crossCenter.Y - 2f, 12f, 4f), progressCol);
        }

        // 4. 脚下红色剩余流血条（DownedRatio）
        const float barW = 38f;
        const float barH = 5f;
        var barOrigin = new Vector2(-barW * 0.5f, 15f);
        DrawRect(new Rect2(barOrigin - Vector2.One, new Vector2(barW + 2f, barH + 2f)), new Color(0.05f, 0.06f, 0.09f, 0.92f));
        DrawRect(new Rect2(barOrigin, new Vector2(barW, barH)), new Color(0.24f, 0.06f, 0.08f, 0.90f));
        var ratio = Math.Clamp(Motor.DownedRatio, 0f, 1f);
        var bleedCol = ratio < 0.30f
            ? new Color("ef4444").Lerp(new Color("fca5a5"), pulse)
            : new Color("dc2626");
        if (ratio > 0.001f)
            DrawRect(new Rect2(barOrigin, new Vector2(barW * ratio, barH)), bleedCol);
    }

    private void DrawEllipse(Vector2 center, float rx, float ry, Color color)
    {
        const int segments = 16;
        var points = new Vector2[segments];
        for (var i = 0; i < segments; i++)
        {
            var angle = i * Mathf.Tau / segments;
            points[i] = center + new Vector2(MathF.Cos(angle) * rx, MathF.Sin(angle) * ry);
        }
        DrawColoredPolygon(points, color);
    }

    private void SpawnGhostAfterimage()
    {
        var parent = GetParent()?.GetParent();
        if (parent == null || _sprite.Texture == null)
            return;

        var ghost = new Sprite2D
        {
            Texture = _sprite.Texture,
            Hframes = _sprite.Hframes,
            Vframes = _sprite.Vframes,
            Frame = _sprite.Frame,
            TextureFilter = TextureFilterEnum.Nearest,
            GlobalPosition = _sprite.GlobalPosition - new Vector2(0f, 0.5f),
            Scale = _sprite.Scale,
            Rotation = _sprite.Rotation,
            Modulate = new Color(0.55f, 0.85f, 1.0f, 0.55f),
        };
        parent.AddChild(ghost);

        var tween = ghost.CreateTween();
        tween.TweenProperty(ghost, "modulate:a", 0f, 0.18f);
        tween.TweenCallback(Callable.From(ghost.QueueFree));
    }

    private static CpuParticles2D CreateDustParticles()
    {
        var particles = new CpuParticles2D
        {
            Name = "FootDust",
            Position = new Vector2(0f, 3f),
            LocalCoords = false,
            Emitting = false,
            Amount = 10,
            Lifetime = 0.32f,
            Direction = new Vector2(0f, -1f),
            Spread = 140f,
            Gravity = new Vector2(0f, -10f),
            InitialVelocityMin = 6f,
            InitialVelocityMax = 16f,
            ScaleAmountMin = 1.6f,
            ScaleAmountMax = 3.0f,
            Color = new Color(0.86f, 0.84f, 0.78f, 0.55f),
        };
        var ramp = new Gradient();
        ramp.SetColor(0, new Color(0.9f, 0.88f, 0.82f, 0.6f));
        ramp.SetColor(1, new Color(0.9f, 0.88f, 0.82f, 0f));
        particles.ColorRamp = ramp;
        return particles;
    }

    private sealed partial class WeaponRigNode : Node2D
    {
        private Color _coreColor = new("fff4a3");
        private Color _glowColor = new("ff9f43");
        private float _barrelLength = 13f;
        private uint _weaponId = 8;
        private float _recoilOffset;
        private float _muzzleFlashTimer;
        private float _meleeSwingTimer;
        private float _meleeSwingDuration = 0.16f;
        private float _meleeSwingSign = 1f;
        private float _meleeArcRad = Mathf.DegToRad(135f);
        private MeleeAttackStyle _activeMeleeStyle = MeleeAttackStyle.MeleeStyleNone;

        public void SetStyle(Color coreColor, Color glowColor, float barrelLength, uint weaponId)
        {
            _coreColor = coreColor;
            _glowColor = glowColor;
            _barrelLength = Math.Clamp(barrelLength, 10f, 20f);
            _weaponId = weaponId;
            QueueRedraw();
        }

        private bool IsMeleeWeapon => GameCatalog.IsLoaded && GameCatalog.TryGetWeapon(_weaponId, out var w)
            ? w.IsMelee
            : (_weaponId is (>= 11u and <= 14u) or 20u);

        private float GetBarrelTipOffsetX() => _weaponId switch
        {
            2 => 15.5f,                  // Shotgun: rx + 6.5 + 8.5 + 0.5
            4 => 15.0f,                  // Grenade: rx + 6.0 + 8.5 + 0.5
            5 => _barrelLength + 10.0f,  // Sniper: rx + 6.0 + (_barrelLength + 3.5) + 0.5
            6 => 12.2f,                  // SMG: rx + 6.2 + 5.5 + 0.5
            7 => 16.0f,                  // Plasma: rx + 6.5 + 9.0 + 0.5
            8 => 10.5f,                  // Pistol
            9 => 15.0f,                  // ElementStaff
            10 => 16.5f,                 // Gatling
            11 => 30.5f,                 // IronSword
            12 => 36.5f,                 // LightsaberBlue
            13 => 38.5f,                 // KnightLance
            14 => 42.5f,                 // ThunderSpear
            15 => 12.0f,                 // CompositeBow
            16 => 17.0f,                 // PulseLaser
            17 => 15.5f,                 // FrostFlamer
            18 => 11.0f,                 // BoomerangBlade
            19 => 14.5f,                 // VenomMine
            20 => 32.0f,                 // QuakeHammer
            21 => 15.0f,                 // HolyMedicGun
            22 => 16.5f,                 // GravityGun
            23 => 12.5f,                 // FlareGun
            _ => _barrelLength + 4.2f,   // Rifle / Burst
        };

        public Vector2 GetMuzzleGlobalPosition(float aimRadians)
        {
            const float rx = 7.5f;
            var muzzleX = rx + GetBarrelTipOffsetX();
            var flipY = Vector2.FromAngle(aimRadians).X < -0.05f ? -1f : 1f;
            var localMuzzle = new Vector2(muzzleX, -0.5f * flipY);
            return GlobalPosition + localMuzzle.Rotated(aimRadians);
        }

        public void TriggerRecoil()
        {
            if (IsMeleeWeapon)
                return;
            _recoilOffset = 5.0f;
            _muzzleFlashTimer = 0.075f;
            QueueRedraw();
        }

        public int TriggerMeleeAction(MeleeAttackStyle style, uint weaponId, float arcDeg = 135f)
        {
            _weaponId = weaponId > 0 ? weaponId : _weaponId;
            _activeMeleeStyle = style;
            _meleeArcRad = Mathf.DegToRad(Math.Clamp(float.IsFinite(arcDeg) ? arcDeg : 135f, 30f, 360f));
            _meleeSwingDuration = style == MeleeAttackStyle.MeleeStyleSlam
                ? 0.24f
                : (style == MeleeAttackStyle.MeleeStyleThrust ? 0.16f : 0.17f);
            _meleeSwingTimer = _meleeSwingDuration;
            if (style == MeleeAttackStyle.MeleeStyleSlash)
                _meleeSwingSign = -_meleeSwingSign;
            QueueRedraw();
            return _meleeSwingSign >= 0f ? 1 : -1;
        }

        public void UpdateAim(float facingRadians, float dt)
        {
            var swingOffsetRad = 0f;
            var dir = Vector2.FromAngle(facingRadians);
            var flipY = dir.X < -0.05f ? -1f : 1f;
            if (_meleeSwingTimer > 0f)
            {
                _meleeSwingTimer = Math.Max(0f, _meleeSwingTimer - dt);
                var p = 1f - _meleeSwingTimer / _meleeSwingDuration;
                if (_activeMeleeStyle == MeleeAttackStyle.MeleeStyleSlash)
                {
                    var eased = 1f - MathF.Pow(1f - p, 2.2f);
                    var halfArc = _meleeArcRad * 0.5f;
                    swingOffsetRad = Mathf.Lerp(-halfArc, halfArc, eased) * _meleeSwingSign;
                }
                else if (_activeMeleeStyle == MeleeAttackStyle.MeleeStyleSlam)
                {
                    var eased = 1f - MathF.Pow(1f - p, 2.6f);
                    swingOffsetRad = eased * Mathf.Tau;
                }
            }

            Rotation = facingRadians + swingOffsetRad;
            Scale = new Vector2(1f, flipY);

            var needsRedraw = _meleeSwingTimer > 0f;
            if (_recoilOffset > 0.01f)
            {
                _recoilOffset = Mathf.Lerp(_recoilOffset, 0f, 1f - MathF.Exp(-24f * dt));
                needsRedraw = true;
            }
            else if (_recoilOffset != 0f)
            {
                _recoilOffset = 0f;
                needsRedraw = true;
            }

            if (_muzzleFlashTimer > 0f)
            {
                _muzzleFlashTimer = Math.Max(0f, _muzzleFlashTimer - dt);
                needsRedraw = true;
            }

            if (needsRedraw)
                QueueRedraw();
        }

        private void DrawOutlinedRect(Rect2 rect, Color fill)
        {
            var outline = new Color("14161f");
            DrawRect(new Rect2(rect.Position - Vector2.One, rect.Size + new Vector2(2f, 2f)), outline);
            DrawRect(rect, fill);
        }

        public override void _Draw()
        {
            var actionOffset = 0f;
            if (_meleeSwingTimer > 0f)
            {
                var p = 1f - _meleeSwingTimer / _meleeSwingDuration;
                if (_activeMeleeStyle == MeleeAttackStyle.MeleeStyleThrust)
                {
                    var maxReach = _weaponId == 14u ? 20f : 18f;
                    if (p < 0.15f)
                    {
                        // 极短后收蓄力，强化爆发感
                        actionOffset = Mathf.Lerp(0f, -4f, p / 0.15f);
                    }
                    else if (p < 0.42f)
                    {
                        // 瞬时高速前刺到尖端齐平
                        var u = (p - 0.15f) / 0.27f;
                        var eased = 1f - MathF.Pow(1f - u, 3f);
                        actionOffset = Mathf.Lerp(-4f, maxReach, eased);
                    }
                    else
                    {
                        // 干脆收回
                        var u = (p - 0.42f) / 0.58f;
                        actionOffset = Mathf.Lerp(maxReach, 0f, u * u);
                    }
                }
                else if (_activeMeleeStyle == MeleeAttackStyle.MeleeStyleSlash)
                {
                    // 挥砍前送 6px，让剑尖贴合弧光外沿
                    actionOffset = MathF.Sin(p * MathF.PI) * 6f;
                }
            }

            var rx = 7.5f - _recoilOffset + actionOffset;
            var darkMetal = new Color("2f3347");
            var midMetal = new Color("545b77");
            var lightMetal = new Color("9aa4c2");

            if (!IsMeleeWeapon && _weaponId != 9u)
            {
                // Grip & stock for firearms
                DrawOutlinedRect(new Rect2(rx - 0.5f, 1.0f, 3.8f, 4.8f), darkMetal);
            }

            switch (_weaponId)
            {
                case 2: // Shotgun: chunky body + pump + thick short barrel
                    DrawOutlinedRect(new Rect2(rx - 3.5f, -2.5f, 10.5f, 4.5f), midMetal);
                    DrawOutlinedRect(new Rect2(rx + 6.5f, -2.2f, 8.5f, 3.4f), lightMetal);
                    DrawOutlinedRect(new Rect2(rx + 7.5f, 1.2f, 5.5f, 2.2f), new Color("92400e"));
                    DrawRect(new Rect2(rx + 1.0f, -1.6f, 4.5f, 1.8f), _glowColor);
                    break;
                case 4: // Grenade: drum cylinder + wide launcher barrel
                    DrawOutlinedRect(new Rect2(rx - 2.0f, -3.2f, 8.5f, 6.2f), midMetal);
                    DrawOutlinedRect(new Rect2(rx + 6.0f, -2.4f, 8.5f, 4.4f), lightMetal);
                    DrawRect(new Rect2(rx + 0.5f, -1.8f, 4.2f, 3.2f), _glowColor);
                    break;
                case 5: // Sniper: long sleek barrel + scope
                    DrawOutlinedRect(new Rect2(rx - 3.0f, -2.2f, 9.5f, 3.8f), darkMetal);
                    DrawOutlinedRect(new Rect2(rx + 6.0f, -1.6f, _barrelLength + 3.5f, 2.2f), lightMetal);
                    DrawOutlinedRect(new Rect2(rx + 0.5f, -5.0f, 6.5f, 2.2f), midMetal);
                    DrawRect(new Rect2(rx + 1.5f, -1.3f, 5.0f, 1.4f), _glowColor);
                    break;
                case 6: // SMG: compact body + extended mag
                    DrawOutlinedRect(new Rect2(rx + 2.5f, 2.5f, 2.6f, 5.2f), darkMetal);
                    DrawOutlinedRect(new Rect2(rx - 1.5f, -2.4f, 8.0f, 4.0f), midMetal);
                    DrawOutlinedRect(new Rect2(rx + 6.2f, -1.7f, 5.5f, 2.3f), lightMetal);
                    DrawRect(new Rect2(rx + 0.5f, -1.5f, 4.0f, 1.5f), _glowColor);
                    break;
                case 7: // Plasma: futuristic split emitter + glowing core
                    DrawOutlinedRect(new Rect2(rx - 2.5f, -3.0f, 9.0f, 5.4f), midMetal);
                    DrawOutlinedRect(new Rect2(rx + 6.5f, -2.8f, 9.0f, 1.8f), lightMetal);
                    DrawOutlinedRect(new Rect2(rx + 6.5f, 0.4f, 9.0f, 1.8f), lightMetal);
                    DrawRect(new Rect2(rx + 1.5f, -1.4f, 10.5f, 2.0f), _glowColor);
                    DrawRect(new Rect2(rx + 3.0f, -0.8f, 8.0f, 0.9f), _coreColor);
                    break;
                case 8: // Pistol: compact sidearm
                    DrawOutlinedRect(new Rect2(rx - 1.0f, -2.0f, 10.5f, 3.2f), lightMetal);
                    DrawRect(new Rect2(rx + 1.0f, -1.4f, 5.5f, 1.2f), _glowColor);
                    break;
                case 9: // ElementStaff: wooden shaft + arcane crystal orb
                    DrawOutlinedRect(new Rect2(rx - 3.5f, -1.2f, 14.5f, 2.4f), new Color("78350f"));
                    DrawCircle(new Vector2(rx + 13.0f, 0f), 4.6f, new Color("a855f7", 0.55f));
                    DrawCircle(new Vector2(rx + 13.0f, 0f), 3.0f, new Color("e879f9"));
                    DrawCircle(new Vector2(rx + 13.0f, 0f), 1.4f, Colors.White);
                    break;
                case 10: // Gatling: heavy twin/rotary barrels + ammo drum
                    DrawOutlinedRect(new Rect2(rx - 3.5f, -3.2f, 9.5f, 6.4f), darkMetal);
                    DrawOutlinedRect(new Rect2(rx + 5.5f, -2.8f, 10.8f, 1.9f), lightMetal);
                    DrawOutlinedRect(new Rect2(rx + 5.5f, 0.2f, 10.8f, 1.9f), lightMetal);
                    DrawRect(new Rect2(rx + 0.5f, -1.2f, 11.5f, 1.6f), _glowColor);
                    break;
                case 11: // IronSword: hilt + crossguard + lengthened steel blade (static tip = rx + 30.5 = 38px)
                    DrawOutlinedRect(new Rect2(rx - 2.5f, -1.6f, 5.5f, 3.2f), new Color("78350f"));
                    DrawOutlinedRect(new Rect2(rx + 2.5f, -5.2f, 2.5f, 10.4f), new Color("d97706"));
                    DrawColoredPolygon(new[]
                    {
                        new Vector2(rx + 5.0f, -2.8f),
                        new Vector2(rx + 25.5f, -1.8f),
                        new Vector2(rx + 30.5f, 0f),
                        new Vector2(rx + 25.5f, 1.8f),
                        new Vector2(rx + 5.0f, 2.8f),
                    }, new Color("cbd5e1"));
                    DrawColoredPolygon(new[]
                    {
                        new Vector2(rx + 5.0f, -2.4f),
                        new Vector2(rx + 25.0f, -1.4f),
                        new Vector2(rx + 29.8f, 0f),
                        new Vector2(rx + 5.0f, 0f),
                    }, new Color("f8fafc"));
                    DrawLine(new Vector2(rx + 5.5f, 0f), new Vector2(rx + 28.5f, 0f), Colors.White, 1.2f);
                    break;
                case 12: // LightsaberBlue: sleek metal hilt + lengthened glowing cyan blade (static tip = rx + 36.5 = 44px)
                    DrawOutlinedRect(new Rect2(rx - 2.5f, -2.0f, 7.2f, 4.0f), midMetal);
                    DrawRect(new Rect2(rx + 4.5f, -3.6f, 32.0f, 7.2f), new Color("38bdf8", 0.50f));
                    DrawRect(new Rect2(rx + 4.5f, -2.1f, 31.6f, 4.2f), new Color("7dd3fc"));
                    DrawRect(new Rect2(rx + 4.8f, -1.0f, 30.8f, 2.0f), Colors.White);
                    DrawRect(new Rect2(rx + 35.0f, -0.6f, 1.5f, 1.2f), Colors.White);
                    break;
                case 13: // KnightLance: long wooden shaft + gold handguard + tapered lance (static tip = rx + 38.5 = 46px, peak +18 = 64px = 2.00u)
                    DrawOutlinedRect(new Rect2(rx - 4.5f, -1.6f, 13.0f, 3.2f), new Color("78350f"));
                    DrawOutlinedRect(new Rect2(rx + 7.5f, -4.6f, 3.6f, 9.2f), new Color("f59e0b"));
                    DrawColoredPolygon(new[]
                    {
                        new Vector2(rx + 11.0f, -3.0f),
                        new Vector2(rx + 38.5f, 0f),
                        new Vector2(rx + 11.0f, 3.0f),
                    }, new Color("fde68a"));
                    DrawColoredPolygon(new[]
                    {
                        new Vector2(rx + 11.0f, -2.5f),
                        new Vector2(rx + 37.8f, 0f),
                        new Vector2(rx + 11.0f, 0f),
                    }, new Color("fffbeb"));
                    DrawLine(new Vector2(rx + 11.0f, 0f), new Vector2(rx + 37.0f, 0f), Colors.White, 1.2f);
                    break;
                case 14: // ThunderSpear: dark shaft + gold collar + electric blue spearhead (static tip = rx + 42.5 = 50px, peak +20 = 70px ≈ 2.20u)
                    DrawOutlinedRect(new Rect2(rx - 5.0f, -1.5f, 24.5f, 3.0f), new Color("1e3a8a"));
                    DrawRect(new Rect2(rx + 1.0f, -0.7f, 16.0f, 1.4f), new Color("38bdf8", 0.7f));
                    DrawOutlinedRect(new Rect2(rx + 18.5f, -3.8f, 3.4f, 7.6f), new Color("fbbf24"));
                    DrawColoredPolygon(new[]
                    {
                        new Vector2(rx + 21.8f, -3.8f),
                        new Vector2(rx + 42.5f, 0f),
                        new Vector2(rx + 21.8f, 3.8f),
                    }, new Color("0ea5e9"));
                    DrawColoredPolygon(new[]
                    {
                        new Vector2(rx + 22.0f, -2.2f),
                        new Vector2(rx + 41.2f, 0f),
                        new Vector2(rx + 22.0f, 2.2f),
                    }, new Color("7dd3fc"));
                    DrawLine(new Vector2(rx + 22.5f, 0f), new Vector2(rx + 40.5f, 0f), new Color("f0f9ff"), 1.6f);
                    break;
                case 15: // CompositeBow: curved bow limbs + bowstring + notched arrow
                    DrawArc(new Vector2(rx + 2.5f, 0f), 9.5f, -1.25f, 1.25f, 12, new Color("b45309"), 2.4f);
                    DrawLine(new Vector2(rx + 5.5f, -8.8f), new Vector2(rx + 5.5f, 8.8f), new Color("e2e8f0"), 1.1f);
                    DrawLine(new Vector2(rx + 4.5f, 0f), new Vector2(rx + 13.5f, 0f), new Color("fef08a"), 1.6f);
                    break;
                case 16: // PulseLaser: sleek cyan rail emitter
                    DrawOutlinedRect(new Rect2(rx - 2.5f, -2.8f, 9.5f, 5.2f), darkMetal);
                    DrawOutlinedRect(new Rect2(rx + 6.5f, -2.4f, 10.0f, 4.4f), lightMetal);
                    DrawRect(new Rect2(rx + 1.5f, -1.1f, 13.5f, 1.8f), new Color("22d3ee"));
                    DrawRect(new Rect2(rx + 4.0f, -0.5f, 10.5f, 0.8f), Colors.White);
                    break;
                case 17: // FrostFlamer: cryo tank + wide nozzle
                    DrawOutlinedRect(new Rect2(rx - 3.0f, -3.2f, 9.5f, 5.8f), new Color("1e3a8a"));
                    DrawOutlinedRect(new Rect2(rx + 6.2f, -2.4f, 9.0f, 4.4f), new Color("7dd3fc"));
                    DrawRect(new Rect2(rx + 0.5f, -2.0f, 5.5f, 2.2f), new Color("bae6fd"));
                    break;
                case 18: // BoomerangBlade: curved emerald-silver twin crescent
                    DrawArc(new Vector2(rx + 6.0f, 0f), 7.5f, -1.6f, 1.6f, 12, new Color("34d399"), 3.2f);
                    DrawArc(new Vector2(rx + 6.0f, 0f), 7.5f, -1.3f, 1.3f, 10, Colors.White, 1.3f);
                    break;
                case 19: // VenomMine: toxic canister launcher
                    DrawOutlinedRect(new Rect2(rx - 2.0f, -3.0f, 8.5f, 5.8f), darkMetal);
                    DrawOutlinedRect(new Rect2(rx + 6.0f, -2.6f, 8.2f, 4.8f), new Color("365314"));
                    DrawCircle(new Vector2(rx + 3.0f, 0f), 2.4f, new Color("4ade80"));
                    break;
                case 20: // QuakeHammer: heavy warhammer shaft + massive golden-rimmed stone head
                    DrawOutlinedRect(new Rect2(rx - 4.0f, -1.6f, 24.0f, 3.2f), new Color("78350f"));
                    DrawOutlinedRect(new Rect2(rx + 18.0f, -8.5f, 12.5f, 17.0f), new Color("475569"));
                    DrawRect(new Rect2(rx + 19.5f, -7.2f, 9.5f, 2.4f), new Color("f59e0b"));
                    DrawRect(new Rect2(rx + 19.5f, 4.8f, 9.5f, 2.4f), new Color("f59e0b"));
                    DrawRect(new Rect2(rx + 21.5f, -2.5f, 5.5f, 5.0f), new Color("fef08a"));
                    break;
                case 21: // HolyMedicGun: ivory-gold support carbine + emerald cross core
                    DrawOutlinedRect(new Rect2(rx - 2.0f, -2.6f, 9.5f, 4.8f), new Color("e2e8f0"));
                    DrawOutlinedRect(new Rect2(rx + 7.0f, -1.8f, 7.8f, 3.2f), new Color("facc15"));
                    DrawRect(new Rect2(rx + 1.5f, -1.4f, 4.2f, 1.6f), new Color("4ade80"));
                    break;
                case 22: // GravityGun: violet singularity prongs
                    DrawOutlinedRect(new Rect2(rx - 2.5f, -3.0f, 9.0f, 5.6f), new Color("3b0764"));
                    DrawOutlinedRect(new Rect2(rx + 6.5f, -3.2f, 9.5f, 1.8f), new Color("a855f7"));
                    DrawOutlinedRect(new Rect2(rx + 6.5f, 1.0f, 9.5f, 1.8f), new Color("a855f7"));
                    DrawCircle(new Vector2(rx + 10.5f, 0f), 2.5f, new Color("e879f9"));
                    break;
                case 23: // FlareGun: bright orange-gold signal pistol
                    DrawOutlinedRect(new Rect2(rx - 1.0f, -2.4f, 12.5f, 4.0f), new Color("ea580c"));
                    DrawRect(new Rect2(rx + 1.5f, -1.6f, 8.0f, 1.6f), new Color("fde047"));
                    break;
                default: // Rifle / Burst
                    DrawOutlinedRect(new Rect2(rx - 3.0f, -2.4f, 9.5f, 4.0f), midMetal);
                    DrawOutlinedRect(new Rect2(rx + 6.2f, -1.8f, _barrelLength - 2.5f, 2.5f), lightMetal);
                    DrawRect(new Rect2(rx + 0.5f, -1.5f, 5.0f, 1.6f), _glowColor);
                    break;
            }

            if (_muzzleFlashTimer > 0f && !IsMeleeWeapon)
            {
                var t = _muzzleFlashTimer / 0.075f;
                var muzzleX = rx + GetBarrelTipOffsetX();
                var muzzle = new Vector2(muzzleX, -0.5f);
                DrawCircle(muzzle, 7.2f * t, new Color(_glowColor.R, _glowColor.G, _glowColor.B, 0.58f * t));
                DrawCircle(muzzle, 4.2f * t, new Color(_coreColor.R, _coreColor.G, _coreColor.B, 0.92f * t));
                DrawCircle(muzzle, 2.0f * t, Colors.White);
            }
        }
    }
}
