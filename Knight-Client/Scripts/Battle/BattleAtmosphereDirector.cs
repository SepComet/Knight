#nullable enable
using System;
using System.Collections.Generic;
using Godot;
using SepCore.Definition;
using SepCore.Gameplay.Player;
using SepCore.UI.Battle;

namespace SepCore.Battle;

/// <summary>大关生物群系环境与光影配色定义（纯 C#，可脱离 Godot 单元测试）。</summary>
public sealed record BattleBiomeTheme(
    uint MajorStage,
    string ClearColorHex,
    string AmbientColorHex,
    string FloorTintHex,
    string PlayerLightHex,
    string MotePrimaryHex,
    string MoteSecondaryHex,
    Vector2 MoteVelocity,
    float MoteHdrBoost,
    string VignetteHex,
    float VignetteIntensity)
{
    public Color ClearColor => new(ClearColorHex);
    public Color AmbientColor => new(AmbientColorHex);
    public Color FloorTint => new(FloorTintHex);
    public Color PlayerLightColor => new(PlayerLightHex);
    public Color MotePrimaryColor => new(MotePrimaryHex);
    public Color MoteSecondaryColor => new(MoteSecondaryHex);
    public Color VignetteColor => new(VignetteHex);
}

/// <summary>按大关与房间类型解析环境光照、地板染色、漂浮微粒与暗角主题（纯 C#）。</summary>
public static class BattleBiomeThemeResolver
{
    public static BattleBiomeTheme Resolve(uint majorStage, BattleRoomKind roomRole)
    {
        var clampedStage = majorStage <= 1u ? 1u : (majorStage == 2u ? 2u : 3u);
        var baseTheme = clampedStage switch
        {
            2u => new BattleBiomeTheme(
                MajorStage: 2u,
                ClearColorHex: "160a09",
                AmbientColorHex: "cca192",
                FloorTintHex: "ffe6d8",
                PlayerLightHex: "ffedd5",
                MotePrimaryHex: "fb923c",
                MoteSecondaryHex: "fde047",
                MoteVelocity: new Vector2(8f, -24f),
                MoteHdrBoost: 1.55f,
                VignetteHex: "160604",
                VignetteIntensity: 0.38f),
            3u => new BattleBiomeTheme(
                MajorStage: 3u,
                ClearColorHex: "0c0818",
                AmbientColorHex: "b2a2da",
                FloorTintHex: "eee5ff",
                PlayerLightHex: "e9d5ff",
                MotePrimaryHex: "c084fc",
                MoteSecondaryHex: "38bdf8",
                MoteVelocity: new Vector2(-4f, -14f),
                MoteHdrBoost: 1.60f,
                VignetteHex: "070312",
                VignetteIntensity: 0.40f),
            _ => new BattleBiomeTheme(
                MajorStage: 1u,
                ClearColorHex: "0b131c",
                AmbientColorHex: "aebfd6",
                FloorTintHex: "eef4ff",
                PlayerLightHex: "d8ecff",
                MotePrimaryHex: "cbd5e1",
                MoteSecondaryHex: "93c5fd",
                MoteVelocity: new Vector2(5f, -7f),
                MoteHdrBoost: 1.05f,
                VignetteHex: "050a12",
                VignetteIntensity: 0.34f),
        };

        var ambient = new Color(baseTheme.AmbientColorHex);
        var vignetteIntensity = baseTheme.VignetteIntensity;

        if (roomRole == BattleRoomKind.Boss)
        {
            ambient = new Color(ambient.R * 0.92f, ambient.G * 0.92f, ambient.B * 0.92f, 1f);
            vignetteIntensity = Math.Clamp(vignetteIntensity + 0.05f, 0f, 0.52f);
        }
        else if (roomRole is BattleRoomKind.Shop or BattleRoomKind.Supply)
        {
            var warmIvory = new Color(0.96f, 0.93f, 0.86f, 1f);
            ambient = ambient.Lerp(warmIvory, 0.10f);
        }

        return baseTheme with
        {
            AmbientColorHex = ambient.ToHtml(false),
            VignetteIntensity = vignetteIntensity,
        };
    }
}

/// <summary>动态点光源预算分类（严格禁止挂在普通子弹上）。</summary>
public enum BattleLightKind
{
    Player = 1,
    Field = 2,
    Boss = 3,
    RoomProp = 4,
    TransientFlash = 5,
}

/// <summary>单条动态点光源请求（纯 C#）。</summary>
public readonly record struct BattleLightRequest(
    BattleLightKind Kind,
    Vector2 Position,
    string ColorHex,
    float Energy,
    float TextureScale,
    int Priority);

/// <summary>战场场域点光源规格（纯 C#）。</summary>
public readonly record struct FieldLightSpec(
    string ColorHex,
    float BaseEnergy,
    float TextureScale);

/// <summary>
/// 固定预算（≤ 12 盏）PointLight2D 调度器（纯 C#，可脱离 Godot 单元测试）：
/// - 优先保证玩家/核心场域/Boss/火盆/瞬时爆闪的配额，且空余配额可互相弹性借用；
/// - 最终输出总数严格不超过 <see cref="MaxActivePointLights"/>。
/// </summary>
public static class BattleLightBudgetPlanner
{
    public const int MaxActivePointLights = 12;
    public const int SoftFlashQuota = 2;
    public const int SoftEntityQuota = 6;
    public const int SoftPropQuota = 4;

    public static FieldLightSpec ResolveFieldLightSpec(FieldKind kind, uint tier, float chargeRatio)
    {
        var charge = float.IsFinite(chargeRatio) ? Math.Clamp(chargeRatio, 0f, 1f) : 0f;
        return kind switch
        {
            FieldKind.FieldFlameBanner => new FieldLightSpec("fb923c", 0.92f + 0.18f * charge, 3.2f),
            FieldKind.FieldArcanePrism => tier >= 2u
                ? new FieldLightSpec("f97316", 1.02f, 3.1f)
                : new FieldLightSpec("c084fc", 0.84f + 0.16f * charge, 2.8f),
            FieldKind.FieldResonanceAura => new FieldLightSpec("facc15", 0.72f + 0.12f * Math.Min(tier, 3u), 3.6f),
            FieldKind.FieldConversionShield => tier >= 2u
                ? new FieldLightSpec("fde047", 0.88f, 2.9f)
                : new FieldLightSpec("38bdf8", 0.74f + 0.16f * charge, 2.7f),
            FieldKind.FieldShadowClone => new FieldLightSpec("f43f5e", 0.58f, 2.3f),
            FieldKind.FieldHazardPool => new FieldLightSpec("ef4444", 0.66f, 2.6f),
            FieldKind.FieldStagePortal => new FieldLightSpec("c084fc", 1.08f, 3.8f),
            _ => new FieldLightSpec("e2e8f0", 0.55f, 2.4f),
        };
    }

    public static List<BattleLightRequest> SelectLights(
        IReadOnlyList<BattleLightRequest> candidates,
        int maxLights = MaxActivePointLights)
    {
        var cap = Math.Clamp(maxLights, 0, MaxActivePointLights);
        var result = new List<BattleLightRequest>(cap);
        if (cap == 0 || candidates == null || candidates.Count == 0)
            return result;

        var flashes = new List<BattleLightRequest>();
        var entities = new List<BattleLightRequest>();
        var props = new List<BattleLightRequest>();

        for (var i = 0; i < candidates.Count; i++)
        {
            var req = candidates[i];
            if (!req.Position.IsFinite() || !float.IsFinite(req.Energy) || req.Energy <= 0.01f || req.TextureScale <= 0.05f)
                continue;

            switch (req.Kind)
            {
                case BattleLightKind.TransientFlash:
                    flashes.Add(req);
                    break;
                case BattleLightKind.RoomProp:
                    props.Add(req);
                    break;
                default:
                    entities.Add(req);
                    break;
            }
        }

        static int ComparePriorityDesc(BattleLightRequest a, BattleLightRequest b)
        {
            var cmp = b.Priority.CompareTo(a.Priority);
            return cmp != 0 ? cmp : b.Energy.CompareTo(a.Energy);
        }

        flashes.Sort(ComparePriorityDesc);
        entities.Sort(ComparePriorityDesc);
        props.Sort(ComparePriorityDesc);

        var overflow = new List<BattleLightRequest>();

        void TakeWithQuota(List<BattleLightRequest> bucket, int softQuota)
        {
            var take = Math.Min(bucket.Count, softQuota);
            for (var i = 0; i < take && result.Count < cap; i++)
                result.Add(bucket[i]);
            for (var i = take; i < bucket.Count; i++)
                overflow.Add(bucket[i]);
        }

        // 先按软配额保证三类照明均衡不互相挤灭
        TakeWithQuota(flashes, SoftFlashQuota);
        TakeWithQuota(entities, SoftEntityQuota);
        TakeWithQuota(props, SoftPropQuota);

        // 若有空余槽位，按优先级弹性补齐
        if (result.Count < cap && overflow.Count > 0)
        {
            overflow.Sort(ComparePriorityDesc);
            for (var i = 0; i < overflow.Count && result.Count < cap; i++)
                result.Add(overflow[i]);
        }

        return result;
    }
}

/// <summary>屏幕空间径向冲击波追踪器（最多 4 道并发，纯 C#，可脱离 Godot 单元测试）。</summary>
public sealed class BattleShockwaveTracker
{
    public const int MaxConcurrentWaves = 4;

    private struct WaveEntry
    {
        public Vector2 WorldGodotPos;
        public float MaxRadiusPx;
        public float DurationSec;
        public float Strength;
        public float HighlightGain;
        public float ElapsedSec;
    }

    private readonly List<WaveEntry> _waves = new(MaxConcurrentWaves);

    public int ActiveWaveCount => _waves.Count;

    public bool Trigger(
        Vector2 worldGodotPos,
        float maxRadiusPx,
        float durationSec = 0.38f,
        float strength = 0.018f,
        float highlightGain = 0.18f)
    {
        if (!worldGodotPos.IsFinite() || !float.IsFinite(maxRadiusPx) || maxRadiusPx <= 8f)
            return false;

        var entry = new WaveEntry
        {
            WorldGodotPos = worldGodotPos,
            MaxRadiusPx = maxRadiusPx,
            DurationSec = float.IsFinite(durationSec) && durationSec >= 0.08f ? durationSec : 0.38f,
            Strength = float.IsFinite(strength) && strength > 0f ? strength : 0.018f,
            HighlightGain = float.IsFinite(highlightGain) && highlightGain >= 0f ? highlightGain : 0.18f,
            ElapsedSec = 0f,
        };

        if (_waves.Count >= MaxConcurrentWaves)
        {
            var evictIdx = 0;
            var highestProgress = -1f;
            for (var i = 0; i < _waves.Count; i++)
            {
                var p = _waves[i].ElapsedSec / _waves[i].DurationSec;
                if (p > highestProgress)
                {
                    highestProgress = p;
                    evictIdx = i;
                }
            }
            _waves[evictIdx] = entry;
            return true;
        }

        _waves.Add(entry);
        return true;
    }

    public void Advance(float dt)
    {
        if (_waves.Count == 0)
            return;
        var safeDt = float.IsFinite(dt) && dt > 0f ? Math.Clamp(dt, 0f, 0.1f) : 0f;
        for (var i = _waves.Count - 1; i >= 0; i--)
        {
            var w = _waves[i];
            w.ElapsedSec += safeDt;
            if (w.ElapsedSec >= w.DurationSec)
                _waves.RemoveAt(i);
            else
                _waves[i] = w;
        }
    }

    public int BuildShaderArrays(
        Transform2D canvasTransform,
        Vector2 viewportSize,
        Vector4[] geomOut,
        Vector4[] styleOut)
    {
        var count = Math.Min(_waves.Count, Math.Min(geomOut.Length, styleOut.Length));
        if (count == 0 || !viewportSize.IsFinite() || viewportSize.X <= 1f || viewportSize.Y <= 1f)
            return 0;

        var aspect = viewportSize.X / viewportSize.Y;
        var scale = MathF.Max(0.01f, canvasTransform.Scale.X);
        var maxDim = MathF.Max(viewportSize.X, viewportSize.Y);

        for (var i = 0; i < count; i++)
        {
            var w = _waves[i];
            var t = Math.Clamp(w.ElapsedSec / w.DurationSec, 0f, 1f);
            var inv = 1f - t;
            var eased = 1f - inv * inv * inv;
            var screenPos = canvasTransform * w.WorldGodotPos;
            var uvX = screenPos.X / viewportSize.X;
            var uvY = screenPos.Y / viewportSize.Y;
            var radiusUv = (w.MaxRadiusPx * eased * scale) / maxDim;
            var thicknessUv = MathF.Max(0.018f, (w.MaxRadiusPx * 0.24f * (1f - t * 0.35f) * scale) / maxDim);
            var strengthNow = w.Strength * inv;
            var highlightNow = w.HighlightGain * inv * inv;

            geomOut[i] = new Vector4(uvX, uvY, radiusUv, thicknessUv);
            styleOut[i] = new Vector4(strengthNow, aspect, highlightNow, 0f);
        }

        return count;
    }

    public void Clear() => _waves.Clear();
}

/// <summary>
/// 纯视觉微顿帧状态器（严格禁止修改 Engine.TimeScale，不影响网络 Tick 与预测重放）。
/// </summary>
public sealed class BattleHitstopState
{
    public const float MinIntervalSec = 0.18f;
    public const float MaxFreezeSec = 0.05f;

    private float _remainingSec;
    private float _cooldownSec;

    public bool IsVisualFrozen => _remainingSec > 0f;
    public float RemainingSec => _remainingSec;
    public float CooldownSec => _cooldownSec;

    public bool TryTrigger(float durationSec)
    {
        if (!float.IsFinite(durationSec) || durationSec <= 0f || _cooldownSec > 0f)
            return false;

        _remainingSec = Math.Clamp(durationSec, 0.01f, MaxFreezeSec);
        _cooldownSec = MinIntervalSec;
        return true;
    }

    public void Advance(float realDt)
    {
        var safeDt = float.IsFinite(realDt) && realDt > 0f ? Math.Clamp(realDt, 0f, 0.1f) : 0f;
        if (_remainingSec > 0f)
            _remainingSec = MathF.Max(0f, _remainingSec - safeDt);
        if (_cooldownSec > 0f)
            _cooldownSec = MathF.Max(0f, _cooldownSec - safeDt);
    }

    public void Reset()
    {
        _remainingSec = 0f;
        _cooldownSec = 0f;
    }
}

/// <summary>
/// 战斗场景氛围与后处理总控：
/// - 2D HDR 选择性泛光（WorldEnvironment, CanvasMaxLayer = 1, 隔离 UI 与名字层）
/// - 大关环境底光（CanvasModulate）与房间火盆/玩家/场域/Boss 固定预算 PointLight2D 池（≤ 12 盏）
/// - 相机视野循环漂浮微粒（BattleAmbientMotesNode）
/// - 屏幕空间热浪冲击波（CanvasLayer 1）与暗角/低血脉冲（CanvasLayer 2）
/// - 纯视觉微顿帧（BattleHitstopState）
/// </summary>
public partial class BattleAtmosphereDirector : Node
{
    private const string ShockwaveShaderPath = "res://Shaders/BattleShockwave.gdshader";
    private const string VignetteShaderPath = "res://Shaders/DungeonVignette.gdshader";
    private const int AmbientMoteCount = 28;
    private static readonly Color DefaultMenuClearColor = new("101b25");

    private struct FlashLightEntry
    {
        public Vector2 Position;
        public Color Color;
        public float BaseEnergy;
        public float Scale;
        public float DurationSec;
        public float ElapsedSec;
    }

    private sealed class RoomPropAnchor
    {
        public Node2D Node = null!;
        public bool IsCampfire;
        public float Phase;
    }

    private WorldEnvironment _worldEnv = null!;
    private CanvasModulate _canvasModulate = null!;
    private Node2D _lightPoolRoot = null!;
    private readonly PointLight2D[] _lightPool = new PointLight2D[BattleLightBudgetPlanner.MaxActivePointLights];
    private BattleAmbientMotesNode _motesNode = null!;
    private CanvasLayer _shockwaveLayer = null!;
    private ColorRect _shockwaveRect = null!;
    private ShaderMaterial? _shockwaveMaterial;
    private CanvasLayer _vignetteLayer = null!;
    private ColorRect _vignetteRect = null!;
    private ShaderMaterial? _vignetteMaterial;

    private readonly List<RoomPropAnchor> _propAnchors = new();
    private readonly List<FlashLightEntry> _flashes = new(6);
    private readonly List<BattleLightRequest> _lightCandidates = new(32);
    private readonly BattleShockwaveTracker _shockwaves = new();
    private readonly BattleHitstopState _hitstop = new();
    private readonly Vector4[] _waveGeomBuffer = new Vector4[BattleShockwaveTracker.MaxConcurrentWaves];
    private readonly Vector4[] _waveStyleBuffer = new Vector4[BattleShockwaveTracker.MaxConcurrentWaves];
    private readonly Godot.Collections.Array<Vector4> _waveGeomVariant = new();
    private readonly Godot.Collections.Array<Vector4> _waveStyleVariant = new();

    private ImageTexture? _radialLightTexture;
    private BattleBiomeTheme _currentTheme = BattleBiomeThemeResolver.Resolve(1u, BattleRoomKind.Normal);
    private Color _currentAmbient;
    private float _ambientLift;
    private float _time;
    private float _dangerPulse;
    private bool _hasAppliedTheme;

    public BattleBiomeTheme CurrentTheme => _currentTheme;
    public bool IsVisualFrozen => _hitstop.IsVisualFrozen;
    public int ActivePointLightCount { get; private set; }
    public int ActiveShockwaveCount => _shockwaves.ActiveWaveCount;

    public override void _Ready()
    {
        _currentAmbient = _currentTheme.AmbientColor;
        _radialLightTexture = CreateRadialLightTexture(128);

        for (var i = 0; i < BattleShockwaveTracker.MaxConcurrentWaves; i++)
        {
            _waveGeomVariant.Add(Vector4.Zero);
            _waveStyleVariant.Add(Vector4.Zero);
        }

        // 1. 仅作用于世界层（Layer <= 1）的选择性 2D HDR Glow
        var env = new Godot.Environment
        {
            BackgroundMode = Godot.Environment.BGMode.Canvas,
            BackgroundCanvasMaxLayer = 1,
            GlowEnabled = true,
            GlowBloom = 0.0f,
            GlowHdrThreshold = 1.02f,
            GlowHdrScale = 1.55f,
            GlowIntensity = 0.62f,
            GlowStrength = 0.95f,
            GlowBlendMode = Godot.Environment.GlowBlendModeEnum.Additive,
        };
        env.SetGlowLevel(0, 1.0f);
        env.SetGlowLevel(1, 0.85f);
        env.SetGlowLevel(2, 0.55f);
        env.SetGlowLevel(3, 0.25f);
        env.SetGlowLevel(4, 0.0f);
        env.SetGlowLevel(5, 0.0f);
        env.SetGlowLevel(6, 0.0f);

        _worldEnv = new WorldEnvironment
        {
            Name = "BattleWorldEnvironment",
            Environment = env,
        };
        AddChild(_worldEnv);

        // 2. 地牢环境底光（CanvasModulate）
        _canvasModulate = new CanvasModulate
        {
            Name = "BattleCanvasModulate",
            Color = _currentAmbient,
        };
        AddChild(_canvasModulate);

        // 3. 固定预算 12 盏 PointLight2D 对象池
        _lightPoolRoot = new Node2D { Name = "PointLightPool" };
        AddChild(_lightPoolRoot);
        for (var i = 0; i < _lightPool.Length; i++)
        {
            var light = new PointLight2D
            {
                Name = $"BattleLight_{i}",
                Texture = _radialLightTexture,
                ShadowEnabled = false,
                BlendMode = Light2D.BlendModeEnum.Add,
                Enabled = false,
                Visible = false,
            };
            _lightPoolRoot.AddChild(light);
            _lightPool[i] = light;
        }

        // 4. 相机视野循环漂浮微粒层
        _motesNode = new BattleAmbientMotesNode(AmbientMoteCount)
        {
            Name = "BattleAmbientMotes",
            ZAsRelative = false,
            ZIndex = 43,
            TextureFilter = CanvasItem.TextureFilterEnum.Nearest,
        };
        _motesNode.ApplyTheme(_currentTheme);
        AddChild(_motesNode);

        // 5. 径向热浪冲击波（CanvasLayer 1，无波时 Visible=false 零开销）
        _shockwaveLayer = new CanvasLayer { Name = "ShockwaveLayer", Layer = 1 };
        _shockwaveRect = new ColorRect
        {
            Name = "ShockwaveRect",
            MouseFilter = Control.MouseFilterEnum.Ignore,
            Visible = false,
        };
        _shockwaveRect.SetAnchorsPreset(Control.LayoutPreset.FullRect);
        if (ResourceLoader.Exists(ShockwaveShaderPath))
        {
            var shockShader = GD.Load<Shader>(ShockwaveShaderPath);
            if (shockShader != null)
            {
                _shockwaveMaterial = new ShaderMaterial { Shader = shockShader };
                _shockwaveRect.Material = _shockwaveMaterial;
            }
        }
        _shockwaveLayer.AddChild(_shockwaveRect);
        AddChild(_shockwaveLayer);

        // 6. 柔和暗角与低血脉冲（CanvasLayer 2，严格低于 NameTagLayer=5 与 GameHUD=20）
        _vignetteLayer = new CanvasLayer { Name = "VignetteLayer", Layer = 2 };
        _vignetteRect = new ColorRect
        {
            Name = "VignetteRect",
            MouseFilter = Control.MouseFilterEnum.Ignore,
        };
        _vignetteRect.SetAnchorsPreset(Control.LayoutPreset.FullRect);
        if (ResourceLoader.Exists(VignetteShaderPath))
        {
            var vigShader = GD.Load<Shader>(VignetteShaderPath);
            if (vigShader != null)
            {
                _vignetteMaterial = new ShaderMaterial { Shader = vigShader };
                _vignetteRect.Material = _vignetteMaterial;
            }
        }
        _vignetteLayer.AddChild(_vignetteRect);
        AddChild(_vignetteLayer);

        ApplyTheme(1u, BattleRoomKind.Normal, snapImmediate: true);
    }

    public override void _ExitTree()
    {
        RenderingServer.SetDefaultClearColor(DefaultMenuClearColor);
    }

    public void ApplyTheme(uint majorStage, BattleRoomKind roomRole, bool snapImmediate = false)
    {
        var next = BattleBiomeThemeResolver.Resolve(majorStage, roomRole);
        var stageChanged = !_hasAppliedTheme || next.MajorStage != _currentTheme.MajorStage;
        _currentTheme = next;
        _hasAppliedTheme = true;

        RenderingServer.SetDefaultClearColor(next.ClearColor);
        if (snapImmediate || stageChanged)
        {
            _currentAmbient = next.AmbientColor;
            if (_canvasModulate != null && IsInstanceValid(_canvasModulate))
                _canvasModulate.Color = _currentAmbient;
        }

        _motesNode?.ApplyTheme(next);
        if (_vignetteMaterial != null)
        {
            _vignetteMaterial.SetShaderParameter("vignette_color", next.VignetteColor);
            _vignetteMaterial.SetShaderParameter("intensity", next.VignetteIntensity);
        }
    }

    public void BindRoomProps(Node2D? roomInstance)
    {
        _propAnchors.Clear();
        if (roomInstance == null || !IsInstanceValid(roomInstance))
            return;

        var props = roomInstance.GetNodeOrNull<Node2D>("%Props");
        if (props == null || !IsInstanceValid(props))
            return;

        var idx = 0;
        foreach (var child in props.GetChildren())
        {
            if (child is not Node2D propNode)
                continue;
            var name = propNode.Name.ToString();
            var isCampfire = name.Contains("Campfire", StringComparison.OrdinalIgnoreCase);
            var isBrazier = name.Contains("Brazier", StringComparison.OrdinalIgnoreCase);
            if (!isCampfire && !isBrazier)
                continue;

            _propAnchors.Add(new RoomPropAnchor
            {
                Node = propNode,
                IsCampfire = isCampfire,
                Phase = idx * 1.73f,
            });
            idx++;
        }
    }

    public void TriggerFlashLight(Vector2 godotPos, Color color, float energy = 1.15f, float scale = 3.4f, float durationSec = 0.16f)
    {
        if (!godotPos.IsFinite() || !float.IsFinite(energy) || energy <= 0.05f)
            return;

        var entry = new FlashLightEntry
        {
            Position = godotPos,
            Color = color,
            BaseEnergy = energy,
            Scale = float.IsFinite(scale) && scale > 0.3f ? scale : 3.0f,
            DurationSec = float.IsFinite(durationSec) && durationSec > 0.04f ? durationSec : 0.16f,
            ElapsedSec = 0f,
        };

        if (_flashes.Count >= 6)
            _flashes.RemoveAt(0);
        _flashes.Add(entry);

        if (energy >= 1.2f)
            _ambientLift = MathF.Max(_ambientLift, Math.Clamp((energy - 1.0f) * 0.18f, 0f, 0.18f));
    }

    public void TriggerShockwave(
        Vector2 godotPos,
        float maxRadiusPx,
        float durationSec = 0.38f,
        float strength = 0.018f,
        float highlightGain = 0.18f)
    {
        _shockwaves.Trigger(godotPos, maxRadiusPx, durationSec, strength, highlightGain);
    }

    public void TriggerHitstop(float durationSec)
    {
        _hitstop.TryTrigger(durationSec);
    }

    public void ClearTransientState()
    {
        _flashes.Clear();
        _shockwaves.Clear();
        _hitstop.Reset();
        _ambientLift = 0f;
        _dangerPulse = 0f;

        if (_shockwaveRect != null && IsInstanceValid(_shockwaveRect))
            _shockwaveRect.Visible = false;
        if (_vignetteMaterial != null)
            _vignetteMaterial.SetShaderParameter("danger_pulse", 0f);
        for (var i = 0; i < _lightPool.Length; i++)
        {
            var light = _lightPool[i];
            if (light != null && IsInstanceValid(light))
            {
                light.Enabled = false;
                light.Visible = false;
            }
        }
        ActivePointLightCount = 0;
    }

    public void StepFrame(
        float realDt,
        PlayerCamera? camera,
        IReadOnlyDictionary<uint, IBattleEntityView> entityViews,
        uint localPlayerEntityId,
        BattleResourceState localResources,
        bool localDowned)
    {
        var dt = float.IsFinite(realDt) && realDt > 0f ? Math.Clamp(realDt, 0f, 0.1f) : 0f;
        _time += dt;
        _hitstop.Advance(dt);

        // 1. 环境底光平滑插值与爆发提亮衰减
        _ambientLift = MathF.Max(0f, _ambientLift - dt * 1.1f);
        var targetAmbient = _currentTheme.AmbientColor;
        var alpha = dt > 0f ? 1f - MathF.Exp(-4.5f * dt) : 1f;
        _currentAmbient = _currentAmbient.Lerp(targetAmbient, alpha);
        var lifted = new Color(
            Math.Clamp(_currentAmbient.R + _ambientLift, 0f, 1f),
            Math.Clamp(_currentAmbient.G + _ambientLift, 0f, 1f),
            Math.Clamp(_currentAmbient.B + _ambientLift, 0f, 1f),
            1f);
        if (_canvasModulate != null && IsInstanceValid(_canvasModulate))
            _canvasModulate.Color = lifted;

        // 2. 更新瞬时爆闪灯光
        for (var i = _flashes.Count - 1; i >= 0; i--)
        {
            var f = _flashes[i];
            f.ElapsedSec += dt;
            if (f.ElapsedSec >= f.DurationSec)
                _flashes.RemoveAt(i);
            else
                _flashes[i] = f;
        }

        // 3. 按固定预算更新 12 盏 PointLight2D（严格排除子弹）
        UpdatePointLightPool(entityViews, localPlayerEntityId);

        // 4. 更新相机视野漂浮微粒
        if (camera != null && IsInstanceValid(camera) && _motesNode != null && IsInstanceValid(_motesNode))
        {
            var vp = GetViewport();
            var viewSize = vp != null ? vp.GetVisibleRect().Size / new Vector2(MathF.Max(0.1f, camera.Zoom.X), MathF.Max(0.1f, camera.Zoom.Y)) : new Vector2(854f, 480f);
            _motesNode.StepMotes(dt, camera.GlobalPosition, viewSize);
        }

        // 5. 更新屏幕空间冲击波
        _shockwaves.Advance(dt);
        UpdateShockwaveShader();

        // 6. 更新暗角低血脉冲
        var hpRatio = localResources.MaxHp > 0 ? (float)localResources.Hp / localResources.MaxHp : 1f;
        var lowHp = localDowned || (localResources.MaxHp > 0 && hpRatio <= 0.30f);
        var targetDanger = lowHp
            ? (localDowned ? 0.85f : 0.45f + 0.35f * (0.5f + 0.5f * MathF.Sin(_time * 6.5f)))
            : 0f;
        var dangerAlpha = dt > 0f ? 1f - MathF.Exp(-6.0f * dt) : 1f;
        _dangerPulse = Mathf.Lerp(_dangerPulse, targetDanger, dangerAlpha);
        if (_vignetteMaterial != null)
            _vignetteMaterial.SetShaderParameter("danger_pulse", _dangerPulse);
    }

    private void UpdatePointLightPool(
        IReadOnlyDictionary<uint, IBattleEntityView> entityViews,
        uint localPlayerEntityId)
    {
        _lightCandidates.Clear();

        // 瞬时爆闪（优先级最高）
        for (var i = 0; i < _flashes.Count; i++)
        {
            var f = _flashes[i];
            var t = Math.Clamp(f.ElapsedSec / f.DurationSec, 0f, 1f);
            var energy = f.BaseEnergy * (1f - t * t);
            _lightCandidates.Add(new BattleLightRequest(
                BattleLightKind.TransientFlash,
                f.Position,
                f.Color.ToHtml(false),
                energy,
                f.Scale * (0.9f + 0.25f * t),
                Priority: 100));
        }

        // 玩家 / 场域 / Boss（严格跳过子弹/拾取/普通小怪）
        foreach (var (id, view) in entityViews)
        {
            if (view == null || !IsInstanceValid(view.Node) || !view.Node.Visible)
                continue;

            switch (view)
            {
                case PlayerMotor pm when pm.Alive:
                {
                    var isLocal = id == localPlayerEntityId;
                    var pulse = 1f + 0.03f * MathF.Sin(_time * 3.2f + id * 0.7f);
                    _lightCandidates.Add(new BattleLightRequest(
                        BattleLightKind.Player,
                        pm.GlobalPosition + new Vector2(0f, -6f),
                        _currentTheme.PlayerLightHex,
                        (isLocal ? 0.68f : 0.44f) * pulse,
                        isLocal ? 3.5f : 2.5f,
                        Priority: isLocal ? 95 : 70));
                    break;
                }
                case BattleFieldView fv when fv.Alive:
                {
                    var spec = BattleLightBudgetPlanner.ResolveFieldLightSpec(fv.FieldKind, fv.Tier, fv.ChargeRatio);
                    var flicker = 1f + 0.06f * MathF.Sin(_time * 8.5f + id);
                    var prio = fv.FieldKind == FieldKind.FieldStagePortal ? 92 : (fv.Tier >= 2u ? 86 : 80);
                    _lightCandidates.Add(new BattleLightRequest(
                        BattleLightKind.Field,
                        fv.GlobalPosition,
                        spec.ColorHex,
                        spec.BaseEnergy * flicker,
                        spec.TextureScale,
                        Priority: prio));
                    break;
                }
                case BattleEnemyView ev when ev.IsBoss && ev.Alive:
                {
                    var hex = ev.IsPhase2 ? "ef4444" : (_currentTheme.MajorStage >= 3u ? "a855f7" : "fb923c");
                    var pulse = 1f + 0.08f * MathF.Sin(_time * (ev.IsPhase2 ? 9.0f : 4.5f));
                    _lightCandidates.Add(new BattleLightRequest(
                        BattleLightKind.Boss,
                        ev.GlobalPosition + new Vector2(0f, -8f),
                        hex,
                        (ev.IsPhase2 ? 0.85f : 0.62f) * pulse,
                        ev.IsPhase2 ? 3.6f : 3.0f,
                        Priority: 78));
                    break;
                }
            }
        }

        // 房间火盆 / 篝火（%Props）
        for (var i = 0; i < _propAnchors.Count; i++)
        {
            var anchor = _propAnchors[i];
            if (!IsInstanceValid(anchor.Node))
                continue;
            var flicker = 0.92f + 0.08f * MathF.Sin(_time * 7.2f + anchor.Phase)
                + 0.04f * MathF.Sin(_time * 13.9f + anchor.Phase * 1.7f);
            _lightCandidates.Add(new BattleLightRequest(
                BattleLightKind.RoomProp,
                anchor.Node.GlobalPosition + new Vector2(0f, anchor.IsCampfire ? -10f : -12f),
                anchor.IsCampfire ? "ff9b42" : "ff8a34",
                (anchor.IsCampfire ? 0.95f : 0.78f) * flicker,
                anchor.IsCampfire ? 3.8f : 2.9f,
                Priority: anchor.IsCampfire ? 65 : 58));
        }

        var selected = BattleLightBudgetPlanner.SelectLights(_lightCandidates);
        ActivePointLightCount = selected.Count;

        for (var i = 0; i < _lightPool.Length; i++)
        {
            var light = _lightPool[i];
            if (i < selected.Count)
            {
                var req = selected[i];
                light.GlobalPosition = req.Position;
                light.Color = new Color(req.ColorHex);
                light.Energy = req.Energy;
                light.TextureScale = req.TextureScale;
                light.Enabled = true;
                light.Visible = true;
            }
            else if (light.Enabled || light.Visible)
            {
                light.Enabled = false;
                light.Visible = false;
            }
        }
    }

    private void UpdateShockwaveShader()
    {
        if (_shockwaveRect == null || !IsInstanceValid(_shockwaveRect))
            return;

        if (_shockwaves.ActiveWaveCount == 0 || _shockwaveMaterial == null)
        {
            if (_shockwaveRect.Visible)
                _shockwaveRect.Visible = false;
            return;
        }

        var vp = GetViewport();
        if (vp == null)
            return;

        var count = _shockwaves.BuildShaderArrays(
            vp.GetCanvasTransform(),
            vp.GetVisibleRect().Size,
            _waveGeomBuffer,
            _waveStyleBuffer);

        if (count <= 0)
        {
            _shockwaveRect.Visible = false;
            return;
        }

        for (var i = 0; i < BattleShockwaveTracker.MaxConcurrentWaves; i++)
        {
            _waveGeomVariant[i] = i < count ? _waveGeomBuffer[i] : Vector4.Zero;
            _waveStyleVariant[i] = i < count ? _waveStyleBuffer[i] : Vector4.Zero;
        }

        _shockwaveMaterial.SetShaderParameter("wave_count", count);
        _shockwaveMaterial.SetShaderParameter("wave_geom", _waveGeomVariant);
        _shockwaveMaterial.SetShaderParameter("wave_style", _waveStyleVariant);
        _shockwaveRect.Visible = true;
    }

    private static ImageTexture CreateRadialLightTexture(int size)
    {
        var img = Image.CreateEmpty(size, size, false, Image.Format.Rgba8);
        var center = (size - 1) * 0.5f;
        var invRadius = 1f / center;
        for (var y = 0; y < size; y++)
        {
            var dy = (y - center) * invRadius;
            for (var x = 0; x < size; x++)
            {
                var dx = (x - center) * invRadius;
                var d = MathF.Sqrt(dx * dx + dy * dy);
                if (d >= 1f)
                {
                    img.SetPixel(x, y, new Color(1f, 1f, 1f, 0f));
                    continue;
                }
                var k = 1f - d;
                var falloff = k * k * (0.65f + 0.35f * k);
                img.SetPixel(x, y, new Color(1f, 1f, 1f, falloff));
            }
        }
        return ImageTexture.CreateFromImage(img);
    }

    /// <summary>相机视野循环漂浮微粒（2px 网格对齐像素点，按三大关自动切换灰尘 / 火星 / 虚空星尘）。</summary>
    private sealed partial class BattleAmbientMotesNode : Node2D
    {
        private struct Mote
        {
            public float U;
            public float V;
            public float SpeedScale;
            public float Phase;
            public float Size;
            public bool AltColor;
        }

        private readonly Mote[] _motes;
        private BattleBiomeTheme _theme = BattleBiomeThemeResolver.Resolve(1u, BattleRoomKind.Normal);
        private Vector2 _cameraCenter;
        private Vector2 _viewSize = new(854f, 480f);
        private float _time;

        public BattleAmbientMotesNode(int count)
        {
            _motes = new Mote[Math.Max(1, count)];
            uint seed = 0x51F15EEDu;
            for (var i = 0; i < _motes.Length; i++)
            {
                seed = seed * 1664525u + 1013904223u;
                var u = (seed & 0xFFFFu) / 65535f;
                seed = seed * 1664525u + 1013904223u;
                var v = (seed & 0xFFFFu) / 65535f;
                seed = seed * 1664525u + 1013904223u;
                var speed = 0.65f + ((seed & 0xFFu) / 255f) * 0.85f;
                seed = seed * 1664525u + 1013904223u;
                var phase = ((seed & 0xFFu) / 255f) * MathF.Tau;

                _motes[i] = new Mote
                {
                    U = u,
                    V = v,
                    SpeedScale = speed,
                    Phase = phase,
                    Size = (i % 4 == 0) ? 4f : 2f,
                    AltColor = (i & 1) == 1,
                };
            }
        }

        public void ApplyTheme(BattleBiomeTheme theme)
        {
            _theme = theme;
            var boost = theme.MoteHdrBoost;
            SelfModulate = new Color(boost, boost, boost, 1f);
        }

        public void StepMotes(float dt, Vector2 cameraCenter, Vector2 viewSize)
        {
            _time += dt;
            _cameraCenter = cameraCenter;
            _viewSize = new Vector2(MathF.Max(160f, viewSize.X), MathF.Max(120f, viewSize.Y));
            var vx = _theme.MoteVelocity.X / _viewSize.X;
            var vy = _theme.MoteVelocity.Y / _viewSize.Y;

            for (var i = 0; i < _motes.Length; i++)
            {
                var m = _motes[i];
                m.U = Wrap01(m.U + vx * m.SpeedScale * dt);
                m.V = Wrap01(m.V + vy * m.SpeedScale * dt);
                _motes[i] = m;
            }
            QueueRedraw();
        }

        public override void _Draw()
        {
            var padX = _viewSize.X * 1.12f;
            var padY = _viewSize.Y * 1.12f;
            var originX = _cameraCenter.X - padX * 0.5f;
            var originY = _cameraCenter.Y - padY * 0.5f;
            var primary = _theme.MotePrimaryColor;
            var secondary = _theme.MoteSecondaryColor;

            for (var i = 0; i < _motes.Length; i++)
            {
                var m = _motes[i];
                var swayX = MathF.Sin(_time * 1.4f + m.Phase) * 8f;
                var px = MathF.Round((originX + m.U * padX + swayX) * 0.5f) * 2f;
                var py = MathF.Round((originY + m.V * padY) * 0.5f) * 2f;
                var twinkle = 0.42f + 0.58f * (0.5f + 0.5f * MathF.Sin(_time * 2.6f + m.Phase));
                var baseCol = m.AltColor ? secondary : primary;
                var alpha = (_theme.MajorStage == 1u ? 0.34f : 0.62f) * twinkle;
                DrawRect(new Rect2(px - m.Size * 0.5f, py - m.Size * 0.5f, m.Size, m.Size),
                    new Color(baseCol.R, baseCol.G, baseCol.B, alpha));
            }
        }

        private static float Wrap01(float v)
        {
            var r = v - MathF.Floor(v);
            return r < 0f ? r + 1f : r;
        }
    }
}
