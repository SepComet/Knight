#nullable enable
using System;
using Godot;
using SepCore.Runtime.ObjectPool;

namespace SepCore.Battle;

/// <summary>
/// 可破坏场景矿石实体视图（ENTITY_DESTRUCTIBLE：201 金币矿 / 202 能量矿）。
/// </summary>
public partial class BattleDestructibleView : Node2D, IBattleEntityView, IPoolable
{
    public Node2D Node => this;
    public uint ConfigId { get; private set; }
    public int CurrentHp { get; private set; }
    public int MaxHp { get; private set; }
    public bool IsEnergyOre => ConfigId == GameCatalog.DestructibleConfigEnergyOre;
    public Vector2 ShakeOffset => _shakeOffset;

    private Color _baseColor = new("fbbf24");
    private Color _accentColor = new("fef08a");
    private float _hitFlashTimer;
    private float _shakeTimer;
    private Vector2 _shakeOffset;
    private float _pulseTime;
    private const float HitShakeDuration = 0.16f;
    private const float HitShakeMaxAmplitude = 4.5f;

    public void OnSpawn()
    {
        Visible = true;
        _hitFlashTimer = 0f;
        _shakeTimer = 0f;
        _shakeOffset = Vector2.Zero;
        _pulseTime = 0f;
    }

    public void OnDespawn()
    {
        _hitFlashTimer = 0f;
        _shakeTimer = 0f;
        _shakeOffset = Vector2.Zero;
        _pulseTime = 0f;
        Visible = false;
    }

    public void Configure(uint configId, int hp, int maxHp)
    {
        ConfigId = configId;
        var cfg = GameCatalog.GetDestructible(configId);
        MaxHp = Math.Max(1, maxHp > 0 ? maxHp : cfg.MaxHp);
        CurrentHp = Math.Clamp(hp, 0, MaxHp);
        _baseColor = new Color(cfg.PrimaryColorHex);
        _accentColor = new Color(cfg.HighlightColorHex);
        QueueRedraw();
    }

    public void UpdateHp(int hp, int maxHp)
    {
        MaxHp = Math.Max(1, maxHp > 0 ? maxHp : MaxHp);
        CurrentHp = Math.Clamp(hp, 0, MaxHp);
        QueueRedraw();
    }

    public void TriggerHitFlash()
    {
        _hitFlashTimer = 0.14f;
        _shakeTimer = HitShakeDuration;
        var angle = (float)GD.RandRange(0.0, Math.Tau);
        _shakeOffset = Vector2.FromAngle(angle) * HitShakeMaxAmplitude;
        QueueRedraw();
    }

    public void ApplyWorldState(Vector2 godotPosition, float facingRadians, bool moving, bool alive)
    {
        if (godotPosition.IsFinite())
            GlobalPosition = godotPosition;
        Visible = alive;
    }

    public override void _Process(double delta)
    {
        var dt = (float)Math.Clamp(delta, 0.0, 0.1);
        _pulseTime += dt * 3.0f;
        var dirty = false;
        if (_hitFlashTimer > 0f)
        {
            _hitFlashTimer = Math.Max(0f, _hitFlashTimer - dt);
            dirty = true;
        }
        if (_shakeTimer > 0f)
        {
            _shakeTimer = Math.Max(0f, _shakeTimer - dt);
            if (_shakeTimer > 0f)
            {
                var ratio = _shakeTimer / HitShakeDuration;
                var amp = HitShakeMaxAmplitude * ratio;
                _shakeOffset = new Vector2(
                    MathF.Sin(_pulseTime * 22f) * amp,
                    MathF.Cos(_pulseTime * 19f) * amp * 0.65f);
            }
            else
            {
                _shakeOffset = Vector2.Zero;
            }
            dirty = true;
        }
        if (dirty)
            QueueRedraw();
    }

    public override void _Draw()
    {
        var flash = _hitFlashTimer > 0f;
        var rockColor = flash ? Colors.White : new Color("475569");
        var crystalColor = flash ? Colors.White : _baseColor;
        var highlightColor = flash ? Colors.White : _accentColor;
        var off = _shakeOffset;

        // 地面晶簇微光
        var glowAlpha = 0.16f + 0.06f * MathF.Sin(_pulseTime);
        DrawCircle(off + new Vector2(0, 4), 19f, new Color(_accentColor.R, _accentColor.G, _accentColor.B, glowAlpha));

        // 底座岩石多边形
        var basePoly = new[]
        {
            off + new Vector2(-14, 10),
            off + new Vector2(-16, -2),
            off + new Vector2(-8, -12),
            off + new Vector2(8, -12),
            off + new Vector2(16, -1),
            off + new Vector2(13, 10),
        };
        DrawColoredPolygon(basePoly, rockColor);

        // 晶簇
        var c1 = new[] { off + new Vector2(-10, 4), off + new Vector2(-12, -14), off + new Vector2(-3, -6) };
        var c2 = new[] { off + new Vector2(-3, 5), off + new Vector2(1, -18), off + new Vector2(8, -4) };
        var c3 = new[] { off + new Vector2(5, 6), off + new Vector2(13, -11), off + new Vector2(14, 4) };
        DrawColoredPolygon(c1, crystalColor);
        DrawColoredPolygon(c2, highlightColor);
        DrawColoredPolygon(c3, crystalColor);

        // 受损时显示紧凑血条
        if (CurrentHp > 0 && CurrentHp < MaxHp)
        {
            var ratio = Math.Clamp(CurrentHp / (float)MaxHp, 0f, 1f);
            DrawRect(new Rect2(-16, -24, 32, 4), new Color(0.06f, 0.09f, 0.14f, 0.85f));
            DrawRect(new Rect2(-16, -24, 32f * ratio, 4), _accentColor);
        }
    }
}
