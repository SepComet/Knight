#nullable enable
using System;
using Godot;
using SepCore.Runtime.ObjectPool;

namespace SepCore.Battle;

/// <summary>可破坏实体视觉形态分类（纯 C#，可直接单元测试）。</summary>
public enum DestructibleVisualKind
{
    GoldOre = 0,
    EnergyOre = 1,
    VoidCrystal = 2,
    ColossusBoulder = 3,
}

/// <summary>可破坏物视觉与碎屑配色解析器（纯 C#，可脱离 Godot 单元测试）。</summary>
public static class DestructibleVisualResolver
{
    public static DestructibleVisualKind ResolveKind(uint configId) => configId switch
    {
        GameCatalog.DestructibleConfigEnergyOre => DestructibleVisualKind.EnergyOre,
        GameCatalog.DestructibleConfigVoidCrystal => DestructibleVisualKind.VoidCrystal,
        GameCatalog.DestructibleConfigColossusBoulder => DestructibleVisualKind.ColossusBoulder,
        _ => DestructibleVisualKind.GoldOre,
    };

    public static (string PrimaryHex, string BrightHex) ResolveDebrisColors(uint configId) => ResolveKind(configId) switch
    {
        DestructibleVisualKind.EnergyOre => ("38bdf8", "bae6fd"),
        DestructibleVisualKind.VoidCrystal => ("c084fc", "f5d0fe"),
        DestructibleVisualKind.ColossusBoulder => ("94a3b8", "cbd5e1"),
        _ => ("fbbf24", "fef08a"),
    };
}

/// <summary>
/// 可破坏场景实体视图（ENTITY_DESTRUCTIBLE：201 金币矿 / 202 能量矿 / 203 虚空能量水晶 / 204 巨像掩体巨石）。
/// </summary>
public partial class BattleDestructibleView : Node2D, IBattleEntityView, IPoolable
{
    public Node2D Node => this;
    public uint ConfigId { get; private set; }
    public int CurrentHp { get; private set; }
    public int MaxHp { get; private set; }
    public DestructibleVisualKind VisualKind => DestructibleVisualResolver.ResolveKind(ConfigId);
    public bool IsEnergyOre => ConfigId == GameCatalog.DestructibleConfigEnergyOre;
    public bool IsVoidCrystal => ConfigId == GameCatalog.DestructibleConfigVoidCrystal;
    public bool IsColossusBoulder => ConfigId == GameCatalog.DestructibleConfigColossusBoulder;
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
        ConfigId = 0;
        CurrentHp = 0;
        MaxHp = 1;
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
        _baseColor = !string.IsNullOrWhiteSpace(cfg.PrimaryColorHex) ? new Color(cfg.PrimaryColorHex) : new Color("fbbf24");
        _accentColor = !string.IsNullOrWhiteSpace(cfg.HighlightColorHex) ? new Color(cfg.HighlightColorHex) : new Color("fef08a");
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
        var dirty = Visible && IsVoidCrystal;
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
        var off = _shakeOffset;

        switch (VisualKind)
        {
            case DestructibleVisualKind.VoidCrystal:
                DrawVoidCrystal(off, flash);
                break;
            case DestructibleVisualKind.ColossusBoulder:
                DrawColossusBoulder(off, flash);
                break;
            default:
                DrawOreCluster(off, flash);
                break;
        }

        // 受损时显示紧凑血条（绝不显示具体伤害数字）
        if (CurrentHp > 0 && CurrentHp < MaxHp)
        {
            var barY = IsColossusBoulder ? -30f : (IsVoidCrystal ? -32f : -24f);
            var barW = IsColossusBoulder ? 40f : 32f;
            var ratio = Math.Clamp(CurrentHp / (float)MaxHp, 0f, 1f);
            var barColor = IsVoidCrystal ? new Color("f0abfc") : (IsColossusBoulder ? new Color("cbd5e1") : _accentColor);
            DrawRect(new Rect2(-barW * 0.5f, barY, barW, 4f), new Color(0.06f, 0.09f, 0.14f, 0.88f));
            DrawRect(new Rect2(-barW * 0.5f, barY, barW * ratio, 4f), barColor);
        }
    }

    private void DrawOreCluster(Vector2 off, bool flash)
    {
        var rockColor = flash ? Colors.White : new Color("475569");
        var crystalColor = flash ? Colors.White : _baseColor;
        var highlightColor = flash ? Colors.White : _accentColor;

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
    }

    private void DrawVoidCrystal(Vector2 off, bool flash)
    {
        var pulse = 0.5f + 0.5f * MathF.Sin(_pulseTime * 2.2f);
        var bob = MathF.Sin(_pulseTime * 1.5f) * 2.5f;
        var voidDeep = flash ? Colors.White : new Color("581c87");
        var prismMain = flash ? Colors.White : new Color("a855f7");
        var prismPink = flash ? Colors.White : new Color("e879f9");
        var prismCore = new Color("fdf4ff");

        // 脉动紫粉虚空光环 + 地面符文圈
        var ringR = 20f + 3.5f * pulse;
        DrawCircle(off + new Vector2(0, 4), ringR, new Color(prismMain.R, prismMain.G, prismMain.B, 0.16f + 0.12f * pulse));
        DrawArc(off + new Vector2(0, 4), ringR, 0f, Mathf.Tau, 28, new Color(prismPink.R, prismPink.G, prismPink.B, 0.85f), 2.2f);
        DrawArc(off + new Vector2(0, 4), ringR * 0.68f, _pulseTime * 0.9f, _pulseTime * 0.9f + MathF.PI * 1.35f, 18,
            new Color(prismCore.R, prismCore.G, prismCore.B, 0.72f), 1.6f);

        // 暗紫基座
        var pedestal = new[]
        {
            off + new Vector2(-12, 10),
            off + new Vector2(-14, 3),
            off + new Vector2(-6, -2),
            off + new Vector2(6, -2),
            off + new Vector2(14, 3),
            off + new Vector2(12, 10),
        };
        DrawColoredPolygon(pedestal, voidDeep);

        // 高耸紫粉发光棱晶主体（左暗面 + 右亮面 + 核心高光棱）
        var c = off + new Vector2(0, -6f + bob);
        var leftFace = new[]
        {
            c + new Vector2(0, -18),
            c + new Vector2(-11, -3),
            c + new Vector2(-7, 11),
            c + new Vector2(0, 14),
        };
        var rightFace = new[]
        {
            c + new Vector2(0, -18),
            c + new Vector2(11, -3),
            c + new Vector2(7, 11),
            c + new Vector2(0, 14),
        };
        var coreFacet = new[]
        {
            c + new Vector2(0, -13),
            c + new Vector2(4.5f, -2),
            c + new Vector2(0, 8),
            c + new Vector2(-4.5f, -2),
        };
        DrawColoredPolygon(leftFace, prismMain);
        DrawColoredPolygon(rightFace, prismPink);
        DrawColoredPolygon(coreFacet, prismCore with { A = 0.82f + 0.18f * pulse });

        // 轮廓锐边与环绕虚空微粒
        for (var i = 0; i < leftFace.Length; i++)
            DrawLine(leftFace[i], leftFace[(i + 1) % leftFace.Length], prismCore with { A = 0.75f }, 1.4f);
        for (var i = 0; i < rightFace.Length; i++)
            DrawLine(rightFace[i], rightFace[(i + 1) % rightFace.Length], prismCore with { A = 0.85f }, 1.4f);

        for (var i = 0; i < 3; i++)
        {
            var a = _pulseTime * 1.8f + i * (Mathf.Tau / 3f);
            var mote = c + new Vector2(MathF.Cos(a) * 17f, MathF.Sin(a) * 9f);
            DrawRect(new Rect2(mote - new Vector2(2f, 2f), new Vector2(4f, 4f)), prismCore);
        }
    }

    private void DrawColossusBoulder(Vector2 off, bool flash)
    {
        var darkSlate = flash ? Colors.White : new Color("334155");
        var midStone = flash ? Colors.White : new Color("64748b");
        var topBevel = flash ? Colors.White : new Color("94a3b8");
        var rimDark = new Color("0f172a", 0.92f);

        // 厚重落地阴影（强化掩体体量感）
        DrawCircle(off + new Vector2(0, 10), 23f, new Color(0f, 0f, 0f, 0.36f));

        // 厚重灰岩巨石主体轮廓
        var body = new[]
        {
            off + new Vector2(-21, 14),
            off + new Vector2(-24, 1),
            off + new Vector2(-17, -15),
            off + new Vector2(-3, -21),
            off + new Vector2(14, -18),
            off + new Vector2(24, -4),
            off + new Vector2(21, 13),
            off + new Vector2(6, 17),
            off + new Vector2(-10, 17),
        };
        DrawColoredPolygon(body, darkSlate);

        // 中层岩面与顶部受光切面
        var midFace = new[]
        {
            off + new Vector2(-18, 8),
            off + new Vector2(-20, -2),
            off + new Vector2(-13, -13),
            off + new Vector2(-2, -18),
            off + new Vector2(12, -15),
            off + new Vector2(19, -4),
            off + new Vector2(15, 8),
        };
        DrawColoredPolygon(midFace, midStone);

        var topFace = new[]
        {
            off + new Vector2(-12, -10),
            off + new Vector2(-2, -17),
            off + new Vector2(11, -14),
            off + new Vector2(14, -6),
            off + new Vector2(-1, -4),
        };
        DrawColoredPolygon(topFace, topBevel);

        // 粗暗边勾勒
        for (var i = 0; i < body.Length; i++)
            DrawLine(body[i], body[(i + 1) % body.Length], rimDark, 2.2f);

        // 随血量递进的岩体裂纹（暗示可被激光/火力削弱）
        var hpRatio = MaxHp > 0 ? CurrentHp / (float)MaxHp : 1f;
        if (hpRatio < 0.75f)
        {
            DrawLine(off + new Vector2(-8, -12), off + new Vector2(-2, -2), rimDark, 2.0f);
            DrawLine(off + new Vector2(-2, -2), off + new Vector2(6, 3), rimDark, 1.8f);
        }
        if (hpRatio < 0.45f)
        {
            DrawLine(off + new Vector2(10, -11), off + new Vector2(3, -1), rimDark, 2.0f);
            DrawLine(off + new Vector2(3, -1), off + new Vector2(-9, 9), rimDark, 1.8f);
        }
    }
}
