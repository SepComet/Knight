#nullable enable
using System;
using Godot;

namespace SepCore.Battle;

/// <summary>
/// 小怪与 Boss 实体视图（实现 <see cref="IBattleEntityView"/>）。
/// - 存活时加入 "attackable" 组供触屏自动瞄准（<see cref="SepCore.Gameplay.Player.PlayerAim"/>）；
/// - 按 <see cref="GameCatalog"/> 区分 7 种普通怪、精英词条（StatusFlagElite=16）光环与 2 种 Boss（101 地牢领主 / 102 虚空大法师）。
/// </summary>
public partial class BattleEnemyView : Node2D, IBattleEntityView
{
    public const uint StatusBossPhase2 = GameCatalog.StatusFlagBossPhase2;
    public const uint StatusElite = GameCatalog.StatusFlagElite;

    public Node2D Node => this;
    public bool IsBoss { get; private set; }
    public uint ConfigId { get; private set; }
    public int CurrentHp { get; private set; }
    public int MaxHp { get; private set; } = 1;
    public bool IsPhase2 { get; private set; }
    public bool IsElite { get; private set; }
    public bool Alive { get; private set; } = true;

    private Sprite2D? _sprite;
    private ShaderMaterial? _flashMaterial;
    private Label? _badgeLabel;
    private float _hitFlashTimer;
    private float _phasePulseTime;
    private float _facingRadians;
    private bool _moving;
    private float _radiusPixels = 14f;
    private float _baseSpriteScale = BattlePixelScale.Sprite;
    private Vector2 _squashScale = Vector2.One;
    private Color _baseColor = new("e05a47");
    private Color _tintColor = Colors.White;
    private Color _hpBarColor = new("e84545");
    private Color _phase2AuraColor = new("ff3b5c");

    public void Configure(bool isBoss, uint configId, int hp, int maxHp)
    {
        IsBoss = isBoss;
        ConfigId = configId;
        var spec = GameCatalog.GetEnemy(configId, isBoss);
        MaxHp = Math.Max(1, maxHp > 0 ? maxHp : Math.Max(1, hp > 0 ? hp : spec.MaxHp));
        CurrentHp = Math.Clamp(hp, 0, MaxHp);
        Alive = CurrentHp > 0;

        _radiusPixels = spec.RadiusPixels;
        _baseColor = new Color(spec.FallbackColorHex);
        _tintColor = new Color(spec.TintHex);
        _hpBarColor = new Color(spec.HpBarColorHex);
        _phase2AuraColor = new Color(spec.Phase2AuraColorHex);

        if (_sprite == null)
        {
            _sprite = new Sprite2D { TextureFilter = TextureFilterEnum.Nearest };
            if (ResourceLoader.Exists("res://Shaders/HitFlash.gdshader"))
            {
                var shader = GD.Load<Shader>("res://Shaders/HitFlash.gdshader");
                if (shader != null)
                {
                    _flashMaterial = new ShaderMaterial { Shader = shader };
                    _sprite.Material = _flashMaterial;
                }
            }
            AddChild(_sprite);
        }

        _baseSpriteScale = BattlePixelScale.Sprite; // 全局 2× 像素规则，忽略表内非整数 SpriteScale
        var tex = !string.IsNullOrEmpty(spec.TexturePath) && ResourceLoader.Exists(spec.TexturePath)
            ? GD.Load<Texture2D>(spec.TexturePath)
            : null;
        if (tex != null)
        {
            _sprite.Texture = tex;
            _sprite.Hframes = spec.HFrames;
            _sprite.Vframes = spec.VFrames;
            _sprite.Frame = 0;
            _sprite.Scale = new Vector2(_baseSpriteScale, _baseSpriteScale);
            _sprite.Visible = true;
        }
        else
        {
            _sprite.Texture = null;
            _sprite.Visible = false;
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

        UpdateEliteBadge();
        SyncAttackableGroup();
        QueueRedraw();
    }

    private void UpdateEliteBadge()
    {
        if (IsElite && Alive)
        {
            if (_badgeLabel == null)
            {
                _badgeLabel = new Label
                {
                    Text = "★精英",
                    Position = new Vector2(-28, -_radiusPixels - 24f),
                    Size = new Vector2(56, 14),
                    HorizontalAlignment = HorizontalAlignment.Center,
                    MouseFilter = Control.MouseFilterEnum.Ignore,
                };
                _badgeLabel.AddThemeFontSizeOverride("font_size", 9);
                _badgeLabel.Modulate = new Color("fde047");
                AddChild(_badgeLabel);
            }
            _badgeLabel.Visible = true;
        }
        else if (_badgeLabel != null)
        {
            _badgeLabel.Visible = false;
        }
    }

    public void TriggerHitFlash()
    {
        _hitFlashTimer = 0.12f;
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
        UpdateEliteBadge();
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
            _flashMaterial?.SetShaderParameter("flash_amount", _hitFlashTimer / 0.12f);
            needsRedraw = true;
        }

        if ((IsPhase2 || IsElite) && Alive)
        {
            _phasePulseTime += dt * 4.5f;
            needsRedraw = true;
        }

        if (_sprite != null && _sprite.Visible)
        {
            var facingX = MathF.Cos(_facingRadians);
            if (MathF.Abs(facingX) > 0.1f)
                _sprite.FlipH = facingX < 0f;

            _sprite.Scale = new Vector2(_baseSpriteScale * _squashScale.X, _baseSpriteScale * _squashScale.Y);

            if (IsPhase2)
                _sprite.Modulate = _phase2AuraColor.Lightened(0.2f);
            else if (IsElite)
                _sprite.Modulate = new Color(1.25f, 1.05f, 0.55f, 1f);
            else
                _sprite.Modulate = _tintColor;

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
        DrawCircle(new Vector2(0, _radiusPixels * 0.55f), _radiusPixels * 0.75f, new Color(0f, 0f, 0f, 0.35f));

        // 精英怪金色脉冲光环
        if (IsElite)
        {
            var pulse = 1.0f + 0.12f * MathF.Sin(_phasePulseTime);
            DrawArc(Vector2.Zero, _radiusPixels * 1.28f * pulse, 0f, Mathf.Tau, 24, new Color("facc15", 0.9f), 2.2f);
        }

        // Boss 二阶段脉冲光环（颜色由 TbEnemyConfig.phase2AuraColorHex 驱动）
        if (IsPhase2)
        {
            var pulse = 1.0f + 0.14f * MathF.Sin(_phasePulseTime);
            var ringColor = new Color(_phase2AuraColor.R, _phase2AuraColor.G, _phase2AuraColor.B, 0.88f);
            DrawArc(Vector2.Zero, _radiusPixels * 1.35f * pulse, 0f, Mathf.Tau, 28, ringColor, 2.5f);
        }

        // 无贴图兜底绘制
        if (_sprite == null || !_sprite.Visible)
        {
            var bodyColor = _hitFlashTimer > 0f ? Colors.White : (IsPhase2 ? _phase2AuraColor : _baseColor);
            DrawCircle(Vector2.Zero, _radiusPixels, bodyColor);
            DrawArc(Vector2.Zero, _radiusPixels, 0f, Mathf.Tau, 20, new Color("1b1b22"), 1.5f);
        }

        // 头顶小血条
        var barWidth = IsBoss ? 56f : (IsElite ? 38f : 30f);
        var barHeight = IsBoss ? 5f : 4f;
        var barTop = -_radiusPixels - (IsBoss ? 18f : 10f);
        var bgRect = new Rect2(-barWidth * 0.5f, barTop, barWidth, barHeight);
        var ratio = Math.Clamp((float)CurrentHp / Math.Max(1, MaxHp), 0f, 1f);
        var fillColor = IsBoss
            ? (IsPhase2 ? _phase2AuraColor : _hpBarColor)
            : (IsElite ? new Color("facc15") : _hpBarColor);

        DrawRect(bgRect, new Color(0.08f, 0.09f, 0.12f, 0.85f));
        DrawRect(new Rect2(bgRect.Position, new Vector2(barWidth * ratio, barHeight)), fillColor);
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
