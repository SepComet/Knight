#nullable enable
using System;
using Godot;
using SepCore.Runtime.ObjectPool;

namespace SepCore.Battle;

/// <summary>
/// 小怪与 Boss 实体视图（实现 <see cref="IBattleEntityView"/>）。
/// - 存活时加入 "attackable" 组供触屏自动瞄准（<see cref="SepCore.Gameplay.Player.PlayerAim"/>）；
/// - 按 <see cref="GameCatalog"/> 区分 7 种普通怪、精英词条（StatusFlagElite=16）光环与 2 种 Boss（101 地牢领主 / 102 虚空大法师）。
/// </summary>
public partial class BattleEnemyView : Node2D, IBattleEntityView, IPoolable
{
    public const uint StatusBossPhase2 = GameCatalog.StatusFlagBossPhase2;
    public const uint StatusElite = GameCatalog.StatusFlagElite;

    [Export] public float RadiusPixels { get; set; } = 14f;
    [Export] public Color FallbackColor { get; set; } = new("e05a47");
    [Export] public Color TintColor { get; set; } = Colors.White;
    [Export] public Color Phase2AuraColor { get; set; } = new("ff3b5c");

    public Node2D Node => this;
    public bool IsBoss { get; private set; }
    public uint ConfigId { get; private set; }
    public int CurrentHp { get; private set; }
    public int MaxHp { get; private set; } = 1;
    public bool IsPhase2 { get; private set; }
    public bool IsElite { get; private set; }
    public uint MarkMask { get; private set; }
    public uint MarkStacks { get; private set; }
    public bool Alive { get; private set; } = true;

    private const string HitFlashShaderPath = "res://Shaders/HitFlash.gdshader";
    private const float HitFlashDuration = 0.12f;
    private const float HitFlashFadeWindow = 0.07f;

    private Sprite2D? _sprite;
    private ShaderMaterial? _flashMaterial;
    private bool _spriteInitialized;
    private Label? _markStackLabel;
    private float _hitFlashTimer;
    private float _phasePulseTime;
    private float _facingRadians;
    private bool _moving;
    private Vector2 _squashScale = Vector2.One;

    public override void _Ready()
    {
        EnsureSprite();
    }

    private void EnsureSprite()
    {
        if (_spriteInitialized && _sprite != null && IsInstanceValid(_sprite))
            return;

        _sprite = GetNodeOrNull<Sprite2D>("%Sprite");
        if (_sprite == null)
            return;

        if (_sprite.Material is ShaderMaterial sharedMaterial)
        {
            _flashMaterial = (ShaderMaterial)sharedMaterial.Duplicate();
            _sprite.Material = _flashMaterial;
        }
        else if (ResourceLoader.Exists(HitFlashShaderPath))
        {
            var shader = GD.Load<Shader>(HitFlashShaderPath);
            if (shader != null)
            {
                _flashMaterial = new ShaderMaterial { Shader = shader };
                _sprite.Material = _flashMaterial;
            }
        }

        _flashMaterial?.SetShaderParameter("flash_amount", 0f);
        _sprite.Scale = new Vector2(BattlePixelScale.Sprite, BattlePixelScale.Sprite);
        _sprite.Modulate = TintColor;
        _sprite.Visible = _sprite.Texture != null;
        _spriteInitialized = true;
    }

    public void Configure(bool isBoss, uint configId, int hp, int maxHp)
    {
        IsBoss = isBoss;
        ConfigId = configId;
        var spec = GameCatalog.GetEnemy(configId, isBoss);
        MaxHp = Math.Max(1, maxHp > 0 ? maxHp : Math.Max(1, hp > 0 ? hp : spec.MaxHp));
        CurrentHp = Math.Clamp(hp, 0, MaxHp);
        Alive = CurrentHp > 0;

        EnsureSprite();
        if (_sprite != null && IsInstanceValid(_sprite))
        {
            _sprite.Frame = 0;
            _sprite.FlipH = false;
            _sprite.Scale = new Vector2(BattlePixelScale.Sprite, BattlePixelScale.Sprite);
            _sprite.Modulate = TintColor;
            _sprite.Visible = _sprite.Texture != null;
        }

        SyncAttackableGroup();
        QueueRedraw();
    }

    public void UpdateCombatState(int hp, int maxHp, uint statusFlags)
    {
        if (maxHp > 0)
            MaxHp = maxHp;
        CurrentHp = Math.Clamp(hp, 0, MaxHp);
        IsPhase2 = IsBoss && (statusFlags & StatusBossPhase2) != 0;
        IsElite = !IsBoss && (statusFlags & StatusElite) != 0;
        if (CurrentHp <= 0)
            Alive = false;

        SyncAttackableGroup();
        QueueRedraw();
    }

    public void UpdateMarks(uint markMask, uint markStacks)
    {
        if (MarkMask == markMask && MarkStacks == markStacks)
            return;

        MarkMask = markMask;
        MarkStacks = markStacks;
        UpdateMarkStackLabel();
        QueueRedraw();
    }

    private void UpdateMarkStackLabel()
    {
        var hasWeakness = Alive && (MarkMask & GameCatalog.MarkFlagWeaknessBeacon) != 0;
        if (!hasWeakness)
        {
            if (_markStackLabel != null)
                _markStackLabel.Visible = false;
            return;
        }

        if (_markStackLabel == null)
        {
            _markStackLabel = new Label
            {
                Name = "WeaknessMarkLabel",
                HorizontalAlignment = HorizontalAlignment.Center,
                VerticalAlignment = VerticalAlignment.Center,
                MouseFilter = Control.MouseFilterEnum.Ignore,
                Size = new Vector2(56f, 16f),
                Position = new Vector2(-28f, -RadiusPixels - 34f),
                ZIndex = 12,
            };
            _markStackLabel.AddThemeFontSizeOverride("font_size", 11);
            _markStackLabel.AddThemeConstantOverride("outline_size", 3);
            _markStackLabel.AddThemeColorOverride("font_outline_color", new Color(0.05f, 0.06f, 0.1f, 0.95f));
            _markStackLabel.AddThemeColorOverride("font_color", new Color("fde047"));
            AddChild(_markStackLabel);
        }

        var hasDualMark = (MarkMask & GameCatalog.MarkFlagShadowRift) != 0;
        var maxStacks = hasDualMark ? GameCatalog.WeaknessBeaconChainMaxStacks : GameCatalog.WeaknessBeaconMaxStacks;
        _markStackLabel.Position = new Vector2(-28f, -RadiusPixels - 34f);
        _markStackLabel.Text = $"{Math.Min(MarkStacks, maxStacks)}/{maxStacks}";
        _markStackLabel.AddThemeColorOverride("font_color", hasDualMark ? new Color("e879f9") : new Color("fde047"));
        _markStackLabel.Visible = true;
    }

    public void TriggerHitFlash()
    {
        _hitFlashTimer = HitFlashDuration;
        _squashScale = new Vector2(1.28f, 0.74f);
        _flashMaterial?.SetShaderParameter("flash_amount", 1.0f);
        QueueRedraw();
    }

    public void ApplyWorldState(Vector2 godotPosition, float facingRadians, bool moving, bool alive)
    {
        if (godotPosition.IsFinite())
            GlobalPosition = godotPosition;
        if (float.IsFinite(facingRadians))
            _facingRadians = facingRadians;
        _moving = alive && moving;
        Alive = alive;
        UpdateMarkStackLabel();
        SyncAttackableGroup();
    }

    public override void _Process(double delta)
    {
        var dt = (float)Math.Clamp(delta, 0.0, 0.1);
        var needsRedraw = false;

        var squashAlpha = 1f - MathF.Exp(-18f * dt);
        _squashScale = _squashScale.Lerp(Vector2.One, squashAlpha);

        if (_hitFlashTimer > 0f)
        {
            _hitFlashTimer = Math.Max(0f, _hitFlashTimer - dt);
            var flashAmount = Math.Clamp(_hitFlashTimer / HitFlashFadeWindow, 0f, 1f);
            _flashMaterial?.SetShaderParameter("flash_amount", flashAmount);
            needsRedraw = true;
        }

        if ((IsPhase2 || IsElite || MarkMask != 0) && Alive)
        {
            _phasePulseTime += dt * 4.5f;
            needsRedraw = true;
        }

        if (_sprite != null && IsInstanceValid(_sprite) && _sprite.Visible)
        {
            var facingX = MathF.Cos(_facingRadians);
            if (MathF.Abs(facingX) > 0.1f)
                _sprite.FlipH = facingX < 0f;

            _sprite.Scale = new Vector2(BattlePixelScale.Sprite * _squashScale.X, BattlePixelScale.Sprite * _squashScale.Y);

            if (IsPhase2)
                _sprite.Modulate = Phase2AuraColor.Lightened(0.2f);
            else if (IsElite)
                _sprite.Modulate = new Color(1.25f, 1.05f, 0.55f, 1f);
            else
                _sprite.Modulate = TintColor;

            if (_moving && _sprite.Hframes * _sprite.Vframes > 1)
                _sprite.Frame = (int)(Time.GetTicksMsec() / 160UL) % Math.Max(1, _sprite.Hframes);
        }

        if (needsRedraw)
            QueueRedraw();
    }

    public override void _Draw()
    {
        if (!Alive)
            return;

        // 脚底阴影
        DrawCircle(new Vector2(0, RadiusPixels * 0.55f), RadiusPixels * 0.75f, new Color(0f, 0f, 0f, 0.35f));

        // 精英怪金色脉冲光环
        if (IsElite)
        {
            var pulse = 1.0f + 0.12f * MathF.Sin(_phasePulseTime);
            DrawArc(Vector2.Zero, RadiusPixels * 1.28f * pulse, 0f, Mathf.Tau, 24, new Color("facc15", 0.9f), 2.2f);
        }

        // Boss 二阶段脉冲光环（颜色由预制体导出属性 Phase2AuraColor 驱动）
        if (IsPhase2)
        {
            var pulse = 1.0f + 0.14f * MathF.Sin(_phasePulseTime);
            var ringColor = new Color(Phase2AuraColor.R, Phase2AuraColor.G, Phase2AuraColor.B, 0.88f);
            DrawArc(Vector2.Zero, RadiusPixels * 1.35f * pulse, 0f, Mathf.Tau, 28, ringColor, 2.5f);
        }

        // 无贴图兜底绘制
        if (_sprite == null || !_sprite.Visible)
        {
            var bodyColor = _hitFlashTimer > 0f ? Colors.White : (IsPhase2 ? Phase2AuraColor : FallbackColor);
            DrawCircle(Vector2.Zero, RadiusPixels, bodyColor);
            DrawArc(Vector2.Zero, RadiusPixels, 0f, Mathf.Tau, 20, new Color("1b1b22"), 1.5f);
        }

        DrawSharedMarks();
    }

    private void DrawSharedMarks()
    {
        if (MarkMask == 0)
            return;

        var topCenter = new Vector2(0f, -RadiusPixels - 12f);
        var pulse = 1f + 0.12f * MathF.Sin(_phasePulseTime * 1.6f);

        // 1 = 游侠弱点信标（金色准星 + 层数由 Label 绘制）
        if ((MarkMask & GameCatalog.MarkFlagWeaknessBeacon) != 0)
        {
            var gold = new Color("facc15");
            var r = 7.5f * pulse;
            DrawArc(topCenter, r, 0f, Mathf.Tau, 16, gold, 1.8f);
            DrawLine(topCenter + new Vector2(-r - 3f, 0f), topCenter + new Vector2(r + 3f, 0f), gold, 1.4f);
            DrawLine(topCenter + new Vector2(0f, -r - 3f), topCenter + new Vector2(0f, r + 3f), gold, 1.4f);
            DrawCircle(topCenter, 2.0f, Colors.White);
        }

        // 2 = 刺客暗影裂痕（猩红十字裂痕）
        if ((MarkMask & GameCatalog.MarkFlagShadowRift) != 0)
        {
            var crimson = new Color("f43f5e");
            var pink = new Color("fecdd3");
            var offset = (MarkMask & GameCatalog.MarkFlagWeaknessBeacon) != 0 ? new Vector2(14f, 0f) : Vector2.Zero;
            var center = topCenter + offset;
            var s = 6.5f * pulse;
            DrawLine(center + new Vector2(-s, -s), center + new Vector2(s, s), crimson, 2.6f);
            DrawLine(center + new Vector2(s, -s), center + new Vector2(-s, s), crimson, 2.6f);
            DrawLine(center + new Vector2(-s * 0.6f, -s * 0.6f), center + new Vector2(s * 0.6f, s * 0.6f), pink, 1.1f);
            DrawLine(center + new Vector2(s * 0.6f, -s * 0.6f), center + new Vector2(-s * 0.6f, s * 0.6f), pink, 1.1f);
        }
    }

    public void OnSpawn()
    {
        EnsureSprite();
        Visible = true;
        Alive = true;
        Modulate = Colors.White;
        _squashScale = Vector2.One;
        _hitFlashTimer = 0f;
        _phasePulseTime = 0f;
        _moving = false;
        _flashMaterial?.SetShaderParameter("flash_amount", 0f);
        if (_sprite != null && IsInstanceValid(_sprite))
        {
            _sprite.Frame = 0;
            _sprite.FlipH = false;
            _sprite.Scale = new Vector2(BattlePixelScale.Sprite, BattlePixelScale.Sprite);
            _sprite.Modulate = TintColor;
            _sprite.Visible = _sprite.Texture != null;
        }
        QueueRedraw();
    }

    public void OnDespawn()
    {
        Alive = false;
        Visible = false;
        IsPhase2 = false;
        IsElite = false;
        MarkMask = 0;
        MarkStacks = 0;
        CurrentHp = 0;
        MaxHp = 1;
        _hitFlashTimer = 0f;
        _phasePulseTime = 0f;
        _facingRadians = 0f;
        _moving = false;
        _squashScale = Vector2.One;
        _flashMaterial?.SetShaderParameter("flash_amount", 0f);
        if (_sprite != null && IsInstanceValid(_sprite))
        {
            _sprite.Frame = 0;
            _sprite.FlipH = false;
            _sprite.Scale = new Vector2(BattlePixelScale.Sprite, BattlePixelScale.Sprite);
            _sprite.Modulate = TintColor;
        }
        if (_markStackLabel != null)
            _markStackLabel.Visible = false;
        if (IsInGroup("attackable"))
            RemoveFromGroup("attackable");
    }

    public override void _ExitTree()
    {
        if (IsInGroup("attackable"))
            RemoveFromGroup("attackable");
    }

    private void SyncAttackableGroup()
    {
        if (!IsInsideTree())
            return;

        if (Alive && CurrentHp > 0)
        {
            if (!IsInGroup("attackable"))
                AddToGroup("attackable");
        }
        else if (IsInGroup("attackable"))
        {
            RemoveFromGroup("attackable");
        }
    }

    public override void _EnterTree()
    {
        SyncAttackableGroup();
    }
}
