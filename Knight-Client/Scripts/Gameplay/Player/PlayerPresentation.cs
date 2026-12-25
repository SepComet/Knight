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

/// <summary>玩家角色姿态像素视觉参数（纯 C#，可脱离 Godot 单元测试）。</summary>
public readonly record struct PlayerPoseVisualSpec(
    bool UseDeadTexture,
    float RotationRadians,
    Vector2 BaseScale,
    bool FlipH,
    float SnappedBobOffsetY);

/// <summary>玩家角色姿态视觉解析器：强制 2× 整数像素缩放与 0 弧度旋转，避免亚像素呼吸抖动。</summary>
public static class PlayerPoseVisualResolver
{
    public static PlayerPoseVisualSpec Resolve(
        bool alive,
        bool isDowned,
        bool isMoving,
        bool facingLeft,
        double walkTime,
        float walkFps,
        float spriteScale)
    {
        var safeScale = float.IsFinite(spriteScale) && spriteScale > 0f ? spriteScale : BattlePixelScale.Sprite;
        var baseScale = new Vector2(safeScale, safeScale);
        var safeWalkTime = double.IsFinite(walkTime) && walkTime > 0.0 ? walkTime : 0.0;
        var safeWalkFps = float.IsFinite(walkFps) && walkFps > 0f ? walkFps : 8f;

        if (!alive)
            return new PlayerPoseVisualSpec(true, 0f, baseScale, false, 0f);

        if (isDowned)
        {
            var stepIdx = safeWalkTime * 6.0;
            var downedBob = isMoving && double.IsFinite(stepIdx) && ((long)(stepIdx % 2.0) == 1L) ? -2f : 0f;
            return new PlayerPoseVisualSpec(true, 0f, baseScale, facingLeft, downedBob);
        }

        if (!isMoving)
            return new PlayerPoseVisualSpec(false, 0f, baseScale, false, 0f);

        var stepPhase = (float)(safeWalkTime * safeWalkFps * MathF.PI * 0.5f);
        var rawBob = float.IsFinite(stepPhase) ? -MathF.Round(MathF.Abs(MathF.Sin(stepPhase))) * 2f : 0f;
        var walkBob = rawBob == 0f ? 0f : rawBob;
        return new PlayerPoseVisualSpec(false, 0f, baseScale, false, walkBob);
    }
}

/// <summary>枪口火焰像素原型分类（纯 C#）。</summary>
public enum MuzzleFlashArchetype
{
    None = 0,
    CrispCross = 1,
    WideBlast = 2,
    LongSpike = 3,
    EnergyPulse = 4,
}

/// <summary>武器贴图挂接、握持、后坐力与枪口焰视觉参数（纯 C#，可脱离 Godot 单元测试）。</summary>
public readonly record struct WeaponVisualProfile(
    uint WeaponId,
    string TexturePath,
    Vector2 GripOffsetPx,
    float MuzzleTipX,
    float RecoilKickPx,
    float MuzzleClimbRad,
    MuzzleFlashArchetype FlashArchetype,
    bool TwoHandedGrip,
    bool EjectsBrassShell);

/// <summary>全量 1..23 武器像素视觉参数解析器（纯 C#）。</summary>
public static class WeaponVisualProfileResolver
{
    public static string ResolveTexturePath(uint weaponId)
    {
        var clampedId = Math.Clamp(weaponId == 0u ? 8u : weaponId, 1u, 23u);
        return $"res://Textures/UI/Weapons/weapon_{clampedId}.png";
    }

    public static int ResolveWeaponZIndex(float facingRadians)
        => float.IsFinite(facingRadians) && MathF.Sin(facingRadians) < -0.25f ? -1 : 1;

    public static float ComputeMuzzleClimbRotationOffset(float climbMagnitudeRad, float flipY)
    {
        if (!float.IsFinite(climbMagnitudeRad))
            return 0f;
        return -MathF.Abs(climbMagnitudeRad) * (flipY < 0f ? -1f : 1f);
    }

    public static WeaponVisualProfile Resolve(uint weaponId)
    {
        var id = weaponId == 0u ? 8u : weaponId;
        var path = ResolveTexturePath(id);
        return id switch
        {
            // Melee (11,12,13,14,20): zero recoil/climb, no muzzle flash or shell
            11u => new WeaponVisualProfile(id, path, new Vector2(14f, -1f), 36f, 0f, 0f, MuzzleFlashArchetype.None, false, false),
            12u => new WeaponVisualProfile(id, path, new Vector2(14f, -1f), 38f, 0f, 0f, MuzzleFlashArchetype.None, false, false),
            13u => new WeaponVisualProfile(id, path, new Vector2(14f, -1f), 38f, 0f, 0f, MuzzleFlashArchetype.None, true, false),
            14u => new WeaponVisualProfile(id, path, new Vector2(14f, -1f), 38f, 0f, 0f, MuzzleFlashArchetype.None, true, false),
            20u => new WeaponVisualProfile(id, path, new Vector2(12f, -1f), 34f, 0f, 0f, MuzzleFlashArchetype.None, true, false),

            // Bow (15) & Boomerang (18)
            15u => new WeaponVisualProfile(id, path, new Vector2(6f, 0f), 18f, 3.0f, 0f, MuzzleFlashArchetype.None, true, false),
            18u => new WeaponVisualProfile(id, path, new Vector2(6f, 0f), 16f, 2.5f, 0f, MuzzleFlashArchetype.None, false, false),

            // Light rapid (6,10,17)
            6u  => new WeaponVisualProfile(id, path, new Vector2(8f, -1f), 28f, 2.5f, Mathf.DegToRad(3.5f), MuzzleFlashArchetype.CrispCross, true, true),
            10u => new WeaponVisualProfile(id, path, new Vector2(10f, 0f), 32f, 2.5f, Mathf.DegToRad(3.5f), MuzzleFlashArchetype.WideBlast, true, true),
            17u => new WeaponVisualProfile(id, path, new Vector2(8f, -1f), 28f, 2.5f, Mathf.DegToRad(3.5f), MuzzleFlashArchetype.EnergyPulse, true, false),

            // Standard (1,3,8,21,23)
            1u  => new WeaponVisualProfile(id, path, new Vector2(8f, -1f), 30f, 4.0f, Mathf.DegToRad(7.5f), MuzzleFlashArchetype.CrispCross, true, true),
            3u  => new WeaponVisualProfile(id, path, new Vector2(8f, -1f), 32f, 4.0f, Mathf.DegToRad(7.5f), MuzzleFlashArchetype.CrispCross, true, true),
            8u  => new WeaponVisualProfile(id, path, new Vector2(4f, -1f), 22f, 4.0f, Mathf.DegToRad(7.5f), MuzzleFlashArchetype.CrispCross, false, true),
            21u => new WeaponVisualProfile(id, path, new Vector2(8f, -1f), 28f, 4.0f, Mathf.DegToRad(7.5f), MuzzleFlashArchetype.CrispCross, true, false),
            23u => new WeaponVisualProfile(id, path, new Vector2(4f, -1f), 22f, 4.0f, Mathf.DegToRad(7.5f), MuzzleFlashArchetype.CrispCross, false, false),

            // Staff / energy special (7,9,22)
            7u  => new WeaponVisualProfile(id, path, new Vector2(8f, -1f), 30f, 3.8f, Mathf.DegToRad(6.5f), MuzzleFlashArchetype.EnergyPulse, true, false),
            9u  => new WeaponVisualProfile(id, path, new Vector2(10f, -1f), 30f, 3.8f, 0f, MuzzleFlashArchetype.EnergyPulse, true, false),
            22u => new WeaponVisualProfile(id, path, new Vector2(8f, -1f), 30f, 3.8f, Mathf.DegToRad(6.5f), MuzzleFlashArchetype.EnergyPulse, true, false),

            // Heavy (2,4,5,16,19)
            2u  => new WeaponVisualProfile(id, path, new Vector2(8f, -1f), 30f, 6.5f, Mathf.DegToRad(13.5f), MuzzleFlashArchetype.WideBlast, true, true),
            4u  => new WeaponVisualProfile(id, path, new Vector2(8f, -1f), 30f, 6.5f, Mathf.DegToRad(13.5f), MuzzleFlashArchetype.WideBlast, true, false),
            5u  => new WeaponVisualProfile(id, path, new Vector2(10f, -1f), 34f, 6.5f, Mathf.DegToRad(13.5f), MuzzleFlashArchetype.LongSpike, true, true),
            16u => new WeaponVisualProfile(id, path, new Vector2(8f, -1f), 32f, 6.5f, Mathf.DegToRad(13.5f), MuzzleFlashArchetype.LongSpike, true, false),
            19u => new WeaponVisualProfile(id, path, new Vector2(8f, -1f), 28f, 6.5f, Mathf.DegToRad(13.5f), MuzzleFlashArchetype.WideBlast, true, false),

            _   => new WeaponVisualProfile(id, path, new Vector2(8f, -1f), 30f, 4.0f, Mathf.DegToRad(7.5f), MuzzleFlashArchetype.CrispCross, true, true),
        };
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

        // Recover squash & stretch smoothly and snap strictly to Vector2.One
        var squashAlpha = 1f - MathF.Exp(-18f * dt);
        _squashScale = _squashScale.Lerp(Vector2.One, squashAlpha);
        if ((_squashScale - Vector2.One).LengthSquared() < 0.0004f)
            _squashScale = Vector2.One;

        // Update hit flash
        if (_hitFlashTimer > 0f)
        {
            _hitFlashTimer = Math.Max(0f, _hitFlashTimer - dt);
            var amount = _hitFlashTimer / _hitFlashDuration;
            _flashMaterial?.SetShaderParameter("flash_amount", amount);
        }

        if (!Motor.Alive)
        {
            var deadPose = PlayerPoseVisualResolver.Resolve(
                false, false, false, _facingLeft, 0.0, WalkFramesPerSecond, SpriteScale);
            _sprite.Texture = DeadTexture;
            _sprite.Hframes = _sprite.Vframes = 1;
            _sprite.Frame = 0;
            _sprite.FlipH = false;
            _sprite.Scale = deadPose.BaseScale * _squashScale;
            _sprite.Rotation = 0f;
            _sprite.Position = _baseSpritePos;
            _sprite.Modulate = Colors.White;
            _walkTime = 0;
            _dashTrailTimer = 0f;
            if (_dustParticles != null)
                _dustParticles.Emitting = false;
            if (_weaponRig != null)
            {
                _weaponRig.SetChargeRatio(0f, (float)_animTime);
                _weaponRig.Visible = false;
            }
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

            var downedPose = PlayerPoseVisualResolver.Resolve(
                true, true, crawling, _facingLeft, _walkTime, WalkFramesPerSecond, SpriteScale);
            _sprite.Texture = DeadTexture;
            _sprite.Hframes = 1;
            _sprite.Vframes = 1;
            _sprite.Frame = 0;
            _sprite.FlipH = downedPose.FlipH;
            _sprite.Rotation = 0f;
            _sprite.Scale = downedPose.BaseScale;
            _sprite.Position = _baseSpritePos + new Vector2(0f, 2f * SpriteScale + downedPose.SnappedBobOffsetY);

            var pulse = 0.5f + 0.5f * MathF.Sin((float)_animTime * 6.5f);
            _sprite.Modulate = Motor.ReviveRatio > 0.01f
                ? new Color(0.88f, 1.0f, 0.88f, 1f).Lerp(new Color("86efac"), 0.35f * pulse)
                : new Color(0.95f, 0.36f, 0.36f, 1f).Lerp(new Color(0.68f, 0.16f, 0.20f, 1f), pulse);

            _dashTrailTimer = 0f;
            if (_dustParticles != null)
                _dustParticles.Emitting = crawling;
            if (_weaponRig != null)
            {
                _weaponRig.SetChargeRatio(0f, (float)_animTime);
                _weaponRig.Visible = false;
            }
            QueueRedraw();
            return;
        }

        var elemMask = Motor.ElementStatusMask;
        if (elemMask != 0u)
        {
            var elem = ElementStatusVisualResolver.Resolve(elemMask, 0u);
            var elemPulse = 0.5f + 0.5f * MathF.Sin((float)_animTime * 8.5f);
            if (elem.Freeze && elem.Burn)
                _sprite.Modulate = new Color("7dd3fc").Lerp(new Color("fb923c"), elemPulse);
            else if (elem.Freeze)
                _sprite.Modulate = Colors.White.Lerp(new Color("7dd3fc"), 0.34f + 0.10f * elemPulse);
            else if (elem.Burn)
                _sprite.Modulate = Colors.White.Lerp(new Color("fb923c"), 0.24f + 0.16f * elemPulse);
            else
                _sprite.Modulate = Colors.White;
        }
        else
        {
            _sprite.Modulate = Colors.White;
        }

        if (_weaponRig != null)
        {
            _weaponRig.Visible = true;
            _weaponRig.UpdateAim(Motor.FacingRadians, dt);
            _weaponRig.SetChargeRatio(Motor.ChargeRatio, (float)_animTime);
        }

        var walking = Motor.IsMoving;
        _walkTime = walking ? _walkTime + delta : 0;
        var facing = Vector2.FromAngle(Motor.FacingRadians);
        if (facing.X < -0.05f)
            _facingLeft = true;
        else if (facing.X > 0.05f)
            _facingLeft = false;
        var direction = _facingLeft ? 2 : 3;

        var pose = PlayerPoseVisualResolver.Resolve(
            true, false, walking, _facingLeft, _walkTime, WalkFramesPerSecond, SpriteScale);

        _sprite.Texture = walking ? WalkTexture : IdleTexture;
        _sprite.Hframes = 4;
        _sprite.Vframes = walking ? 4 : 1;
        _sprite.Frame = direction + (walking ? (int)(_walkTime * WalkFramesPerSecond) % 4 * 4 : 0);
        _sprite.FlipH = false;
        _sprite.Rotation = 0f;

        // Integer 2× pixel scale; apply only transient combat squash/stretch impulse
        var finalScale = new Vector2(pose.BaseScale.X * _squashScale.X, pose.BaseScale.Y * _squashScale.Y);
        _sprite.Scale = finalScale;
        // Anchor squash/stretch near feet so the character doesn't float off the ground
        var squashAnchorY = _squashScale == Vector2.One ? 0f : (1f - _squashScale.Y) * 8f * SpriteScale;
        _sprite.Position = _baseSpritePos + new Vector2(0f, pose.SnappedBobOffsetY + squashAnchorY);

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

    private static float Snap2(float v) => MathF.Round(v * 0.5f) * 2f;

    public override void _Draw()
    {
        // Stepped 2px-grid-snapped pixel ground shadow beneath the character's feet
        var shadowAlpha = Motor.Alive ? 0.36f : 0.22f;
        var outerShadow = new Color(0f, 0f, 0f, shadowAlpha * 0.65f);
        var innerShadow = new Color(0f, 0f, 0f, shadowAlpha * 0.60f);
        if (!Motor.Alive)
        {
            DrawRect(new Rect2(-12f, 4f, 24f, 4f), outerShadow);
            DrawRect(new Rect2(-8f, 2f, 16f, 8f), innerShadow);
        }
        else if (Motor.IsDowned)
        {
            DrawRect(new Rect2(-16f, 4f, 32f, 4f), outerShadow);
            DrawRect(new Rect2(-12f, 2f, 24f, 8f), innerShadow);
        }
        else
        {
            DrawRect(new Rect2(-14f, 4f, 28f, 4f), outerShadow);
            DrawRect(new Rect2(-10f, 2f, 20f, 8f), innerShadow);
        }

        if (Motor.Alive && Motor.IsDowned)
        {
            DrawDownedOverlay();
        }
        else if (Motor.Alive)
        {
            if (Motor.ElementStatusMask != 0u)
                DrawElementStatusOverlay(Motor.ElementStatusMask);
            if (Motor.ChargeRatio > ChargeVisualResolver.MinVisibleChargeRatio)
                DrawChargeOverlay(Motor.ChargeRatio);
        }
    }

    /// <summary>玩家灼烧/寒霜轻量化像素微粒呈现（配合精灵染色脉冲，严格零圆环/菱形/伤害数字）。</summary>
    private void DrawElementStatusOverlay(uint elementStatusMask)
    {
        var status = ElementStatusVisualResolver.Resolve(elementStatusMask, 0u);
        if (!status.Burn && !status.Freeze)
            return;

        var t = (float)_animTime;
        var feetCenter = new Vector2(0f, 2f * SpriteScale);

        // 寒霜（Freeze=2）：4 颗 2px 网格对齐的像素冰晶十字
        if (status.Freeze)
        {
            var iceOuter = new Color("38bdf8", 0.88f);
            var iceBright = new Color("e0f2fe", 0.96f);
            for (var i = 0; i < 4; i++)
            {
                var ang = t * 1.4f + i * (MathF.PI * 0.5f);
                var px = Snap2(MathF.Cos(ang) * 14f);
                var py = Snap2(feetCenter.Y - 4f + MathF.Sin(ang) * 8f);
                DrawRect(new Rect2(px - 2f, py, 2f, 2f), iceOuter);
                DrawRect(new Rect2(px + 2f, py, 2f, 2f), iceOuter);
                DrawRect(new Rect2(px, py - 2f, 2f, 2f), iceOuter);
                DrawRect(new Rect2(px, py + 2f, 2f, 2f), iceOuter);
                DrawRect(new Rect2(px, py, 2f, 2f), iceBright);
            }
        }

        // 灼烧（Burn=1）：4 颗 2px 网格对齐的上升像素火苗块
        if (status.Burn)
        {
            for (var i = 0; i < 4; i++)
            {
                var phase = (t * 1.35f + i * 0.25f) % 1f;
                var ang = i * (MathF.PI * 0.5f) + MathF.Sin(t * 3.0f + i) * 0.32f;
                var px = Snap2(MathF.Cos(ang) * 10f);
                var py = Snap2(feetCenter.Y - 4f - phase * 22f);
                var alpha = (1f - phase) * 0.92f;
                if (phase < 0.65f)
                {
                    DrawRect(new Rect2(px - 2f, py - 2f, 4f, 4f), new Color("f97316", alpha));
                    DrawRect(new Rect2(px, py - 2f, 2f, 2f), new Color("fef08a", alpha));
                }
                else
                {
                    DrawRect(new Rect2(px, py, 2f, 2f), new Color("ef4444", alpha));
                }
            }
        }
    }

    private void DrawChargeOverlay(float chargeRatio)
    {
        var info = ChargeVisualResolver.Resolve(chargeRatio);
        if (info.Stage == ChargeVisualStage.None)
            return;

        var t = (float)_animTime;
        var isFull = info.Stage == ChargeVisualStage.Full;
        var pulse = 0.5f + 0.5f * MathF.Sin(t * (isFull ? 16f : 7f));
        var primary = new Color(info.PrimaryColorHex);
        var accent = new Color(info.AccentColorHex);
        var fillColor = isFull ? primary.Lerp(accent, pulse) : primary.Lerp(accent, info.Ratio);

        // 脚下单条 2px 网格对齐蓄力像素槽（零同心圆弧）
        DrawRect(new Rect2(-16f, 14f, 32f, 6f), new Color(0.05f, 0.06f, 0.10f, 0.90f));
        DrawRect(new Rect2(-14f, 16f, 28f, 2f), new Color(0.16f, 0.19f, 0.26f, 0.85f));
        var fillW = Math.Clamp(Snap2(28f * info.Ratio), info.Ratio > 0f ? 2f : 0f, 28f);
        if (fillW > 0f)
            DrawRect(new Rect2(-14f, 16f, fillW, 2f), fillColor);

        if (isFull)
        {
            var glintColor = pulse > 0.35f ? Colors.White : accent;
            DrawRect(new Rect2(-16f, 16f, 2f, 2f), glintColor);
            DrawRect(new Rect2(14f, 16f, 2f, 2f), glintColor);
        }
    }

    private void DrawDownedOverlay()
    {
        var t = (float)_animTime;
        var pulse = 0.5f + 0.5f * MathF.Sin(t * 6.0f);
        var rescueRadius = MathF.Max(24f, Motor.ReviveRadiusPixels);
        var beingRevived = Motor.ReviveRatio > 0.01f;
        var highlight = Motor.HighlightRescueZone;

        // 1. 脚下外圈 12 段虚线救援边界（无填充圆盘、无内圈叠环）
        var zoneColor = beingRevived
            ? new Color("4ade80")
            : (highlight ? new Color("facc15") : new Color("f87171"));
        var ringAlpha = beingRevived ? 0.90f : (highlight ? 0.72f + 0.20f * pulse : 0.32f);
        var ringWidth = beingRevived || highlight ? 2.0f : 1.6f;

        const int dashCount = 12;
        for (var i = 0; i < dashCount; i++)
        {
            var a0 = t * (beingRevived ? 1.5f : 0.7f) + i * (Mathf.Tau / dashCount);
            var a1 = a0 + (Mathf.Tau / dashCount) * 0.55f;
            DrawArc(Vector2.Zero, rescueRadius, a0, a1, 4, new Color(zoneColor.R, zoneColor.G, zoneColor.B, ringAlpha), ringWidth);
        }

        // 2. 脚下单条 2px 对齐双态像素条：底红为剩余流血，救援中叠绘翠绿/金进度
        DrawRect(new Rect2(-20f, 14f, 40f, 6f), new Color(0.05f, 0.06f, 0.09f, 0.92f));
        DrawRect(new Rect2(-18f, 16f, 36f, 2f), new Color(0.24f, 0.06f, 0.08f, 0.90f));
        var ratio = Math.Clamp(Motor.DownedRatio, 0f, 1f);
        var bleedCol = ratio < 0.30f
            ? new Color("ef4444").Lerp(new Color("fca5a5"), pulse)
            : new Color("dc2626");
        var bleedW = Math.Clamp(Snap2(36f * ratio), ratio > 0.001f ? 2f : 0f, 36f);
        if (bleedW > 0f)
            DrawRect(new Rect2(-18f, 16f, bleedW, 2f), bleedCol);

        if (beingRevived)
        {
            var reviveRatio = Math.Clamp(Motor.ReviveRatio, 0f, 1f);
            var progressCol = new Color("4ade80").Lerp(new Color("fde047"), reviveRatio);
            var reviveW = Math.Clamp(Snap2(36f * reviveRatio), 2f, 36f);
            DrawRect(new Rect2(-18f, 16f, reviveW, 2f), progressCol);

            // 头顶清晰像素救援十字
            DrawRect(new Rect2(-2f, -34f, 4f, 12f), progressCol);
            DrawRect(new Rect2(-6f, -30f, 12f, 4f), progressCol);
        }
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
        private const float BaseRx = 7.5f;
        private const float MuzzleFlashDuration = 0.064f;
        private const float ShellLifetime = 0.28f;
        private const float ShellGravity = 190f;
        private const int MaxShells = 6;

        private struct BrassShell
        {
            public bool Active;
            public float X;
            public float Y;
            public float Vx;
            public float Vy;
            public float Life;
        }

        private static readonly System.Collections.Generic.Dictionary<string, Texture2D?> TextureCache = new();

        private readonly BrassShell[] _shells = new BrassShell[MaxShells];
        private Sprite2D? _weaponSprite;
        private WeaponVisualProfile _profile = WeaponVisualProfileResolver.Resolve(8u);
        private Color _coreColor = new("fff4a3");
        private Color _glowColor = new("ff9f43");
        private uint _weaponId = 8;
        private float _recoilOffset;
        private float _muzzleClimbRad;
        private float _muzzleFlashTimer;
        private float _meleeSwingTimer;
        private float _meleeSwingDuration = 0.16f;
        private float _meleeSwingSign = 1f;
        private float _meleeArcRad = Mathf.DegToRad(135f);
        private MeleeAttackStyle _activeMeleeStyle = MeleeAttackStyle.MeleeStyleNone;
        private float _chargeRatio;
        private float _chargeAnimTime;
        private int _shellSpawnCounter;

        public override void _Ready()
        {
            EnsureWeaponSprite();
            ApplyWeaponTexture();
        }

        private void EnsureWeaponSprite()
        {
            if (_weaponSprite != null)
                return;
            // Pre-2x 48x24 pixel weapon textures use Scale = Vector2.One
            _weaponSprite = new Sprite2D
            {
                Name = "WeaponSprite",
                Centered = true,
                ShowBehindParent = true,
                TextureFilter = CanvasItem.TextureFilterEnum.Nearest,
                Scale = Vector2.One,
            };
            AddChild(_weaponSprite);
        }

        private void ApplyWeaponTexture()
        {
            if (_weaponSprite == null)
                return;
            _weaponSprite.Texture = LoadWeaponTexture(_profile.TexturePath);
        }

        private static Texture2D? LoadWeaponTexture(string resPath)
        {
            if (string.IsNullOrEmpty(resPath))
                return null;
            if (TextureCache.TryGetValue(resPath, out var cached) && cached != null)
                return cached;

            Texture2D? loaded = null;
            if (ResourceLoader.Exists(resPath))
                loaded = GD.Load<Texture2D>(resPath);
            if (loaded == null)
            {
                var absPath = ProjectSettings.GlobalizePath(resPath);
                if (System.IO.File.Exists(absPath))
                {
                    var img = Image.LoadFromFile(absPath);
                    if (img != null && !img.IsEmpty())
                        loaded = ImageTexture.CreateFromImage(img);
                }
            }
            if (loaded != null)
                TextureCache[resPath] = loaded;
            return loaded;
        }

        public void SetChargeRatio(float ratio, float animTime)
        {
            var clamped = float.IsFinite(ratio) ? Math.Clamp(ratio, 0f, 1f) : 0f;
            var wasCharging = _chargeRatio > ChargeVisualResolver.MinVisibleChargeRatio;
            var isCharging = clamped > ChargeVisualResolver.MinVisibleChargeRatio;
            _chargeRatio = clamped;
            _chargeAnimTime = float.IsFinite(animTime) ? animTime : 0f;
            if (isCharging || wasCharging)
                QueueRedraw();
        }

        public void SetStyle(Color coreColor, Color glowColor, float barrelLength, uint weaponId)
        {
            _ = barrelLength;
            _coreColor = coreColor;
            _glowColor = glowColor;
            _weaponId = weaponId;
            _profile = WeaponVisualProfileResolver.Resolve(weaponId);
            EnsureWeaponSprite();
            ApplyWeaponTexture();
            QueueRedraw();
        }

        private bool IsMeleeWeapon => GameCatalog.IsLoaded && GameCatalog.TryGetWeapon(_weaponId, out var w)
            ? w.IsMelee
            : (_weaponId is (>= 11u and <= 14u) or 20u);

        public Vector2 GetMuzzleGlobalPosition(float aimRadians)
        {
            var muzzleX = BaseRx + _profile.MuzzleTipX;
            var flipY = Vector2.FromAngle(aimRadians).X < -0.05f ? -1f : 1f;
            var localMuzzle = new Vector2(muzzleX, -0.5f * flipY);
            return GlobalPosition + localMuzzle.Rotated(aimRadians);
        }

        public void TriggerRecoil()
        {
            if (IsMeleeWeapon)
                return;
            _recoilOffset = _profile.RecoilKickPx;
            _muzzleClimbRad = _profile.MuzzleClimbRad;
            if (_profile.FlashArchetype != MuzzleFlashArchetype.None)
                _muzzleFlashTimer = MuzzleFlashDuration;
            if (_profile.EjectsBrassShell)
                SpawnBrassShell();
            QueueRedraw();
        }

        private void SpawnBrassShell()
        {
            var slot = -1;
            var lowestLife = float.MaxValue;
            for (var i = 0; i < MaxShells; i++)
            {
                if (!_shells[i].Active)
                {
                    slot = i;
                    break;
                }
                if (_shells[i].Life < lowestLife)
                {
                    lowestLife = _shells[i].Life;
                    slot = i;
                }
            }
            if (slot < 0)
                return;

            var variant = _shellSpawnCounter++ & 3;
            var rx = BaseRx - _recoilOffset;
            _shells[slot] = new BrassShell
            {
                Active = true,
                X = rx + 2f,
                Y = -3f,
                Vx = -24f - variant * 7f,
                Vy = -46f - (variant & 1) * 14f,
                Life = ShellLifetime,
            };
        }

        public int TriggerMeleeAction(MeleeAttackStyle style, uint weaponId, float arcDeg = 135f)
        {
            var nextId = weaponId > 0 ? weaponId : _weaponId;
            if (nextId != _weaponId)
            {
                _weaponId = nextId;
                _profile = WeaponVisualProfileResolver.Resolve(_weaponId);
                EnsureWeaponSprite();
                ApplyWeaponTexture();
            }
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

        private float ComputeActionOffset()
        {
            if (_meleeSwingTimer <= 0f)
                return 0f;
            var p = 1f - _meleeSwingTimer / _meleeSwingDuration;
            if (_activeMeleeStyle == MeleeAttackStyle.MeleeStyleThrust)
            {
                var maxReach = _weaponId == 14u ? 20f : 18f;
                if (p < 0.15f)
                    return Mathf.Lerp(0f, -4f, p / 0.15f);
                if (p < 0.42f)
                {
                    var u = (p - 0.15f) / 0.27f;
                    var eased = 1f - MathF.Pow(1f - u, 3f);
                    return Mathf.Lerp(-4f, maxReach, eased);
                }
                var backU = (p - 0.42f) / 0.58f;
                return Mathf.Lerp(maxReach, 0f, backU * backU);
            }
            if (_activeMeleeStyle == MeleeAttackStyle.MeleeStyleSlash)
                return MathF.Sin(p * MathF.PI) * 6f;
            return 0f;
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

            var needsRedraw = _meleeSwingTimer > 0f;
            if (_recoilOffset > 0.05f)
            {
                _recoilOffset = Mathf.Lerp(_recoilOffset, 0f, 1f - MathF.Exp(-24f * dt));
                needsRedraw = true;
            }
            else if (_recoilOffset != 0f)
            {
                _recoilOffset = 0f;
                needsRedraw = true;
            }

            if (_muzzleClimbRad > 0.002f)
            {
                _muzzleClimbRad = Mathf.Lerp(_muzzleClimbRad, 0f, 1f - MathF.Exp(-22f * dt));
                needsRedraw = true;
            }
            else if (_muzzleClimbRad != 0f)
            {
                _muzzleClimbRad = 0f;
                needsRedraw = true;
            }

            if (_muzzleFlashTimer > 0f)
            {
                _muzzleFlashTimer = Math.Max(0f, _muzzleFlashTimer - dt);
                needsRedraw = true;
            }

            for (var i = 0; i < MaxShells; i++)
            {
                if (!_shells[i].Active)
                    continue;
                _shells[i].Life -= dt;
                if (_shells[i].Life <= 0f)
                {
                    _shells[i].Active = false;
                }
                else
                {
                    _shells[i].Vy += ShellGravity * dt;
                    _shells[i].X += _shells[i].Vx * dt;
                    _shells[i].Y += _shells[i].Vy * dt;
                }
                needsRedraw = true;
            }

            var climbOffset = WeaponVisualProfileResolver.ComputeMuzzleClimbRotationOffset(_muzzleClimbRad, flipY);
            Rotation = facingRadians + swingOffsetRad + climbOffset;
            Scale = new Vector2(1f, flipY);
            ZIndex = WeaponVisualProfileResolver.ResolveWeaponZIndex(facingRadians);

            var rx = BaseRx - _recoilOffset + ComputeActionOffset();
            if (_weaponSprite != null)
            {
                _weaponSprite.Position = new Vector2(Snap2(rx + _profile.GripOffsetPx.X), Snap2(_profile.GripOffsetPx.Y));
            }

            if (needsRedraw)
                QueueRedraw();
        }

        private void DrawGripHand(float cx, float cy)
        {
            var hx = Snap2(cx);
            var hy = Snap2(cy);
            DrawRect(new Rect2(hx - 3f, hy - 3f, 6f, 6f), new Color("121726"));
            DrawRect(new Rect2(hx - 2f, hy - 2f, 4f, 4f), new Color("e09f67"));
        }

        private void DrawMuzzleFlash(float rx)
        {
            if (_muzzleFlashTimer <= 0f || _profile.FlashArchetype == MuzzleFlashArchetype.None || IsMeleeWeapon)
                return;

            var isFrame0 = _muzzleFlashTimer > MuzzleFlashDuration * 0.5f;
            var mx = Snap2(rx + _profile.MuzzleTipX);
            var my = Snap2(-0.5f);
            var glow = _glowColor;
            var core = _coreColor;

            switch (_profile.FlashArchetype)
            {
                case MuzzleFlashArchetype.CrispCross:
                    if (isFrame0)
                    {
                        DrawRect(new Rect2(mx, my - 2f, 10f, 4f), glow);
                        DrawRect(new Rect2(mx + 2f, my - 6f, 4f, 12f), glow);
                        DrawRect(new Rect2(mx, my - 2f, 6f, 4f), core);
                        DrawRect(new Rect2(mx, my, 4f, 2f), Colors.White);
                    }
                    else
                    {
                        DrawRect(new Rect2(mx, my - 2f, 6f, 4f), core);
                        DrawRect(new Rect2(mx + 2f, my - 4f, 2f, 8f), core);
                        DrawRect(new Rect2(mx, my, 2f, 2f), Colors.White);
                    }
                    break;
                case MuzzleFlashArchetype.WideBlast:
                    if (isFrame0)
                    {
                        DrawRect(new Rect2(mx, my - 6f, 10f, 12f), glow);
                        DrawRect(new Rect2(mx + 10f, my - 4f, 4f, 8f), glow);
                        DrawRect(new Rect2(mx, my - 4f, 8f, 8f), core);
                        DrawRect(new Rect2(mx, my - 2f, 4f, 4f), Colors.White);
                    }
                    else
                    {
                        DrawRect(new Rect2(mx + 2f, my - 6f, 6f, 4f), core);
                        DrawRect(new Rect2(mx + 2f, my + 2f, 6f, 4f), core);
                        DrawRect(new Rect2(mx + 4f, my - 2f, 4f, 4f), Colors.White);
                    }
                    break;
                case MuzzleFlashArchetype.LongSpike:
                    if (isFrame0)
                    {
                        DrawRect(new Rect2(mx, my - 2f, 16f, 4f), glow);
                        DrawRect(new Rect2(mx, my - 4f, 4f, 8f), glow);
                        DrawRect(new Rect2(mx, my - 2f, 12f, 2f), core);
                        DrawRect(new Rect2(mx, my, 8f, 2f), Colors.White);
                    }
                    else
                    {
                        DrawRect(new Rect2(mx + 2f, my - 2f, 10f, 4f), core);
                        DrawRect(new Rect2(mx + 2f, my, 6f, 2f), Colors.White);
                    }
                    break;
                case MuzzleFlashArchetype.EnergyPulse:
                    if (isFrame0)
                    {
                        DrawRect(new Rect2(mx, my - 4f, 8f, 8f), glow);
                        DrawRect(new Rect2(mx - 2f, my - 6f, 2f, 2f), core);
                        DrawRect(new Rect2(mx + 8f, my - 6f, 2f, 2f), core);
                        DrawRect(new Rect2(mx - 2f, my + 4f, 2f, 2f), core);
                        DrawRect(new Rect2(mx + 8f, my + 4f, 2f, 2f), core);
                        DrawRect(new Rect2(mx + 2f, my - 2f, 4f, 4f), Colors.White);
                    }
                    else
                    {
                        DrawRect(new Rect2(mx + 2f, my - 4f, 2f, 2f), core);
                        DrawRect(new Rect2(mx + 2f, my + 2f, 2f, 2f), core);
                        DrawRect(new Rect2(mx + 6f, my - 2f, 2f, 2f), core);
                        DrawRect(new Rect2(mx + 6f, my + 2f, 2f, 2f), core);
                        DrawRect(new Rect2(mx, my, 2f, 2f), Colors.White);
                    }
                    break;
            }
        }

        public override void _Draw()
        {
            var rx = BaseRx - _recoilOffset + ComputeActionOffset();

            // 像素握持手（前置主手，双手武器附加托护手）
            DrawGripHand(rx, 2f);
            if (_profile.TwoHandedGrip)
                DrawGripHand(rx + 7f, 2f);

            // 2 帧离散像素枪口焰
            DrawMuzzleFlash(rx);

            // 抛壳黄铜弹壳（4×2 像素块，零每发堆分配）
            for (var i = 0; i < MaxShells; i++)
            {
                if (!_shells[i].Active)
                    continue;
                var alpha = Math.Clamp(_shells[i].Life / 0.10f, 0f, 1f);
                var sx = Snap2(_shells[i].X);
                var sy = Snap2(_shells[i].Y);
                DrawRect(new Rect2(sx - 2f, sy - 1f, 4f, 2f), new Color("fbbf24", alpha));
                DrawRect(new Rect2(sx - 2f, sy - 1f, 2f, 2f), new Color("fef08a", alpha));
            }

            if (_chargeRatio > ChargeVisualResolver.MinVisibleChargeRatio)
            {
                var chargeInfo = ChargeVisualResolver.Resolve(_chargeRatio);
                var isFull = chargeInfo.Stage == ChargeVisualStage.Full;
                var tip = new Vector2(rx + _profile.MuzzleTipX, -0.5f);
                var moteCount = isFull ? 3 : 2;
                var primary = new Color(chargeInfo.PrimaryColorHex);
                var accent = new Color(chargeInfo.AccentColorHex);

                for (var i = 0; i < moteCount; i++)
                {
                    var speed = isFull ? 3.2f : 2.0f;
                    var phase = (_chargeAnimTime * speed + i / (float)moteCount) % 1f;
                    var dist = (1f - phase) * (isFull ? 10f : 8f);
                    var ang = i * (Mathf.Tau / moteCount) + _chargeAnimTime * (isFull ? 5.0f : 3.0f);
                    var px = Snap2(tip.X + MathF.Cos(ang) * dist);
                    var py = Snap2(tip.Y + MathF.Sin(ang) * dist);
                    var col = isFull && (i == 0 || phase > 0.6f) ? accent : primary;
                    DrawRect(new Rect2(px - 1f, py - 1f, 2f, 2f), new Color(col.R, col.G, col.B, 0.55f + 0.45f * phase));
                }

                if (isFull)
                {
                    var cx = Snap2(tip.X);
                    var cy = Snap2(tip.Y);
                    DrawRect(new Rect2(cx - 1f, cy - 1f, 2f, 2f), accent);
                }
            }
        }
    }
}
