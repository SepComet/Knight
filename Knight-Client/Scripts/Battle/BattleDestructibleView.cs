#nullable enable
using System;
using Godot;

namespace SepCore.Battle;

/// <summary>
/// 可破坏场景矿石实体视图（ENTITY_DESTRUCTIBLE：201 金币矿 / 202 能量矿）。
/// </summary>
public partial class BattleDestructibleView : Node2D, IBattleEntityView
{
    public Node2D Node => this;
    public uint ConfigId { get; private set; }
    public int CurrentHp { get; private set; }
    public int MaxHp { get; private set; } = 80;

    private Color _baseColor = new("fbbf24");
    private Color _accentColor = new("fef08a");
    private float _hitFlashTimer;
    private float _pulseTime;

    public void Configure(uint configId, int hp, int maxHp)
    {
        ConfigId = configId;
        MaxHp = Math.Max(1, maxHp > 0 ? maxHp : 80);
        CurrentHp = Math.Clamp(hp, 0, MaxHp);

        if (configId == GameCatalog.DestructibleConfigEnergyOre)
        {
            _baseColor = new Color("0ea5e9");
            _accentColor = new Color("bae6fd");
        }
        else
        {
            _baseColor = new Color("d97706");
            _accentColor = new Color("fde047");
        }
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
        if (_hitFlashTimer > 0f)
        {
            _hitFlashTimer = Math.Max(0f, _hitFlashTimer - dt);
            QueueRedraw();
        }
    }

    public override void _Draw()
    {
        var flash = _hitFlashTimer > 0f;
        var rockColor = flash ? Colors.White : new Color("475569");
        var crystalColor = flash ? Colors.White : _baseColor;
        var highlightColor = flash ? Colors.White : _accentColor;

        // 底座岩石多边形
        var basePoly = new[]
        {
            new Vector2(-14, 10),
            new Vector2(-16, -2),
            new Vector2(-8, -12),
            new Vector2(8, -12),
            new Vector2(16, -1),
            new Vector2(13, 10),
        };
        DrawColoredPolygon(basePoly, rockColor);

        // 晶簇
        var c1 = new[] { new Vector2(-10, 4), new Vector2(-12, -14), new Vector2(-3, -6) };
        var c2 = new[] { new Vector2(-3, 5), new Vector2(1, -18), new Vector2(8, -4) };
        var c3 = new[] { new Vector2(5, 6), new Vector2(13, -11), new Vector2(14, 4) };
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
