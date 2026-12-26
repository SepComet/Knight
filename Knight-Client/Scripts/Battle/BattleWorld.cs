#nullable enable
using System;
using System.Collections.Generic;
using Godot;
using SepCore.Definition;
using SepCore.Gameplay.Player;
using SepCore.Runtime.Entity;
using SepCore.Runtime.Sound;
using SepCore.Runtime.UI;
using SepCore.UI.Battle;
using SepCore.UI.Common;

namespace SepCore.Battle;

/// <summary>
/// 战斗房间地图加载状态机（纯 C#，可脱离 Godot 单元测试）：
/// 按 (mapId, doorsMask, transitionSeq) 判断是否切房，支持回溯同 mapId 或多节点复用同模板；
/// 几何来自 <see cref="RoomLayoutCatalog"/>，碰撞世界按门掩码 + 门状态由 <see cref="BattleMapDefinition.GetCollisionWorld"/> 组合。
/// </summary>
public sealed class BattleMapLoader
{
    private BattleMapDefinition? _currentMap;

    public uint CurrentMapId { get; private set; }
    public uint CurrentDoorsMask { get; private set; }
    public uint CurrentTransitionSeq { get; private set; }

    /// <summary>当前房间定义；尚未切房时为回退房间（出生前厅）。</summary>
    public BattleMapDefinition CurrentMap => _currentMap ??= BattleMapCatalog.Get(BattleMapCatalog.FallbackMapId);

    /// <summary>当前门掩码 + 门状态下的碰撞世界（静态墙 + 生效挡板，契约 §4）。</summary>
    public BattleCollisionWorld GetCollisionWorld(bool doorOpen)
        => CurrentMap.GetCollisionWorld(CurrentDoorsMask, doorOpen);

    public bool TryLoad(uint mapId, uint doorsMask, uint transitionSeq)
    {
        if (mapId == 0)
            return false;

        var mask = doorsMask & RoomDoorDirection.All;
        if (CurrentMapId == mapId
            && CurrentDoorsMask == mask
            && CurrentTransitionSeq == transitionSeq)
            return false;

        CurrentMapId = mapId;
        CurrentDoorsMask = mask;
        CurrentTransitionSeq = transitionSeq;
        _currentMap = BattleMapCatalog.Get(mapId);
        return true;
    }

    /// <summary>清空当前已加载房间状态（退出战场 / 解绑会话时调用，防止下次进局跳过同参切房）。</summary>
    public void Reset()
    {
        CurrentMapId = 0;
        CurrentDoorsMask = 0;
        CurrentTransitionSeq = 0;
        _currentMap = null;
    }
}

/// <summary>实体能量连线视觉分类（纯 C#，可直接单元测试）。</summary>
public enum EntityLinkVisualKind
{
    TotemShieldLink = 1,
    TwinResonanceLink = 2,
}

/// <summary>解析后的单条实体能量连线条目（纯 C#）。</summary>
public readonly record struct EntityLinkVisualEntry(
    uint SourceEntityId,
    uint TargetEntityId,
    EntityLinkVisualKind Kind);

/// <summary>
/// 敌怪/Boss 实体能量连线解析器（纯 C#，可脱离 Godot 单元测试）：
/// - 护盾图腾师→受保护友军解析为翠绿护盾连线（TotemShieldLink）；
/// - 冰火双子互连解析为去重后的单条冰火双色共鸣线（TwinResonanceLink）；
/// - 任一方销毁、死亡或 linked_target_id 归零后自动剔除。
/// </summary>
public static class EntityLinkResolver
{
    public static List<EntityLinkVisualEntry> Resolve(IReadOnlyDictionary<uint, EntityState> entities)
    {
        var result = new List<EntityLinkVisualEntry>();
        if (entities == null || entities.Count == 0)
            return result;

        HashSet<(uint, uint)>? seenTwinPairs = null;
        foreach (var entity in entities.Values)
        {
            if (entity.LinkedTargetId == 0u || entity.LinkedTargetId == entity.EntityId)
                continue;
            if (entity.Type is not (EntityType.EntityEnemy or EntityType.EntityBoss))
                continue;
            if (!BattleWorld.IsEntityAlive(entity))
                continue;
            if (!entities.TryGetValue(entity.LinkedTargetId, out var target) || !BattleWorld.IsEntityAlive(target))
                continue;

            var isTwinLink = (entity.Type == EntityType.EntityBoss && target.Type == EntityType.EntityBoss)
                || IsTwinBossConfig(entity.ConfigId)
                || IsTwinBossConfig(target.ConfigId);

            if (isTwinLink)
            {
                var a = Math.Min(entity.EntityId, target.EntityId);
                var b = Math.Max(entity.EntityId, target.EntityId);
                seenTwinPairs ??= new HashSet<(uint, uint)>();
                if (!seenTwinPairs.Add((a, b)))
                    continue;
                result.Add(new EntityLinkVisualEntry(a, b, EntityLinkVisualKind.TwinResonanceLink));
            }
            else
            {
                result.Add(new EntityLinkVisualEntry(entity.EntityId, target.EntityId, EntityLinkVisualKind.TotemShieldLink));
            }
        }

        result.Sort((x, y) =>
        {
            var cmp = x.SourceEntityId.CompareTo(y.SourceEntityId);
            return cmp != 0 ? cmp : x.TargetEntityId.CompareTo(y.TargetEntityId);
        });
        return result;
    }

    private static bool IsTwinBossConfig(uint configId)
        => configId is GameCatalog.BossConfigTwinFlame or GameCatalog.BossConfigTwinFrost;
}

/// <summary>
/// 移动端自动瞄准候选实体过滤器（纯 C#，可脱离 Godot 单元测试）：
/// - 跳过已死亡/零血实体；
/// - 持有圣光医疗枪（ID=21 / FireModeMedic）时，纳入缺血或缺盾的存活站立远程队友（AutoAimTargetKind.Ally）；
/// - 跳过处于无敌状态（StatusFlagInvulnerable）的敌怪/Boss（如虚空母巢 10s 水晶阶段），使触屏自动瞄准转锁 3 枚虚空水晶（203）；
/// - 跳过重甲巨像掩体巨石（DestructibleConfigColossusBoulder = 204），防止触屏玩家误打己方掩体。
/// </summary>
public static class AutoAimCandidateFilter
{
    public static bool IsMedicAutoAimWeapon(uint weaponId)
    {
        if (weaponId == 21u)
            return true;
        return weaponId != 0u
            && GameCatalog.IsLoaded
            && GameCatalog.TryGetWeapon(weaponId, out var wp)
            && wp.FireMode == GameCatalog.FireModeMedic;
    }

    public static float ComputeAllyVitalRatio(EntityState entity)
    {
        ArgumentNullException.ThrowIfNull(entity);
        var maxTotal = Math.Max(1, Math.Max(0, entity.MaxHp) + Math.Max(0, entity.MaxShield));
        var curTotal = Math.Clamp(entity.Hp, 0, Math.Max(0, entity.MaxHp))
            + Math.Clamp(entity.Shield, 0, Math.Max(0, entity.MaxShield));
        return Math.Clamp((float)curTotal / maxTotal, 0f, 1f);
    }

    public static bool TryResolveTargetKind(
        EntityState? entity,
        out AutoAimTargetKind kind,
        uint localWeaponId = 0u,
        uint localPlayerEntityId = 0u)
    {
        kind = AutoAimTargetKind.None;
        if (entity == null)
            return false;

        var alive = entity.State != EntityAnimState.AnimDead && entity.Hp > 0;
        if (!alive)
            return false;

        if (entity.Type == EntityType.EntityPlayer)
        {
            if (!IsMedicAutoAimWeapon(localWeaponId)
                || localPlayerEntityId == 0u
                || entity.EntityId == localPlayerEntityId
                || entity.State == EntityAnimState.AnimDowned)
            {
                return false;
            }

            var needsHeal = (entity.MaxHp > 0 && entity.Hp < entity.MaxHp)
                || (entity.MaxShield > 0 && entity.Shield < entity.MaxShield);
            if (!needsHeal)
                return false;

            kind = AutoAimTargetKind.Ally;
            return true;
        }

        if (entity.Type is EntityType.EntityEnemy or EntityType.EntityBoss)
        {
            if ((entity.StatusFlags & GameCatalog.StatusFlagInvulnerable) != 0u)
                return false;
            kind = AutoAimTargetKind.Enemy;
            return true;
        }

        if (entity.Type == EntityType.EntityDestructible)
        {
            if (entity.ConfigId == GameCatalog.DestructibleConfigColossusBoulder)
                return false;
            kind = AutoAimTargetKind.Destructible;
            return true;
        }

        return false;
    }

    public static void Collect(
        IEnumerable<EntityState> entities,
        Func<EntityState, Vector2> positionResolver,
        List<AutoAimCandidate> destination,
        uint localWeaponId = 0u,
        uint localPlayerEntityId = 0u)
    {
        ArgumentNullException.ThrowIfNull(entities);
        ArgumentNullException.ThrowIfNull(positionResolver);
        ArgumentNullException.ThrowIfNull(destination);

        destination.Clear();
        foreach (var entity in entities)
        {
            if (!TryResolveTargetKind(entity, out var kind, localWeaponId, localPlayerEntityId))
                continue;
            var vitalRatio = kind == AutoAimTargetKind.Ally ? ComputeAllyVitalRatio(entity) : 1.0f;
            destination.Add(new AutoAimCandidate(entity.EntityId, kind, positionResolver(entity), Alive: true, HealthRatio: vitalRatio));
        }
    }
}

/// <summary>武器开火反馈（音效、枪口动画、镜头微震）与多弹丸合批决策器（纯 C#，可脱离 Godot 单元测试）。</summary>
public static class WeaponShotFeedbackResolver
{
    public const double DefaultBurstCoalesceWindowSec = 0.022;

    public static float ResolveBaseShotTrauma(uint weaponId) => weaponId switch
    {
        6u or 10u or 17u => 0.025f,
        9u or 15u or 18u or 21u => 0.04f,
        1u or 3u or 8u or 19u or 23u => 0.07f,
        7u or 16u or 22u => 0.10f,
        2u or 4u or 5u => 0.18f,
        _ => 0.04f,
    };

    public static (bool TriggerShooterVisualAndSfx, float LocalCameraTrauma) EvaluateDirectShot(
        uint weaponId,
        bool isLocalShooter,
        double clockSeconds,
        double lastShooterBurstClockSeconds,
        double burstCoalesceWindowSec = DefaultBurstCoalesceWindowSec)
    {
        if (double.IsFinite(clockSeconds)
            && double.IsFinite(lastShooterBurstClockSeconds)
            && lastShooterBurstClockSeconds >= 0.0
            && clockSeconds >= lastShooterBurstClockSeconds
            && (clockSeconds - lastShooterBurstClockSeconds) <= Math.Max(0.0, burstCoalesceWindowSec))
        {
            return (false, 0f);
        }

        var trauma = isLocalShooter ? ResolveBaseShotTrauma(weaponId) : 0f;
        return (true, trauma);
    }
}

/// <summary>
/// 联机战斗房间场景根（挂载于 res://Scenes/Main.tscn）。
/// 复用 Player.tscn / PlayerMotor / LocalPlayerInput / PlayerCamera / GameHudController，
/// 消费 BattleSessionClient 的房间切换、快照、伤害/技能/道具/出口事件并上报 30Hz 玩家输入，
/// 同时驱动本地玩家客户端预测校正（LocalPlayerPredictor）与远端实体快照插值（RemoteEntityInterpolator）。
/// </summary>
public partial class BattleWorld : Node2D
{
    private const string PlayerPrefabPath = "res://Prefabs/Entity/Player.tscn";
    private const float NetDebugRefreshIntervalSeconds = 0.1f;
    private const float NameTagWorldOffsetY = -32f;
    private static float PickupInteractRadiusTiles => GameCatalog.Global.PickupInteractRadius;

    private readonly record struct NameTagEntry(PlayerMotor Motor, Label Label);

    /// <summary>DevAgent / E2E 观测用化学反应与团队救援事件记录。</summary>
    public readonly record struct ComboEventRecord(
        string Kind,
        float PosX,
        float PosY,
        float Radius,
        uint ActorId,
        uint TargetId);

    private BattleRoomView _roomView = null!;
    private Node2D _entitiesRoot = null!;
    private PlayerCamera _camera = null!;
    private PackedScene? _playerScene;
    private BattleVfxAndAudio _vfx = null!;
    private BattleFloorDecalLayer _decalLayer = null!;
    private BattleAtmosphereDirector _atmosphere = null!;
    private CanvasLayer _nameTagLayer = null!;
    private AutoAimReticleOverlay? _reticleOverlay;
    private EntityLinkOverlay? _entityLinkOverlay;
    private readonly Dictionary<uint, NameTagEntry> _nameTags = new();

    private BattleSessionClient? _session;
    private GameHudController? _hud;
    private GameHudView? _hudView;
    private TouchControlsView? _touch;
    private IReadOnlyDictionary<ulong, string>? _memberNames;
    private ClientTelemetryReporter? _telemetryReporter;

    private readonly BattleMapLoader _mapLoader = new();
    private BattleMapDefinition CurrentMap => _mapLoader.CurrentMap;

    /// <summary>本地预测碰撞：静态墙 + 按 doors_mask / 门状态生效的挡板（与服务端 ActiveWalls 一致）。</summary>
    private IBattleCollisionWorld CurrentCollision => _mapLoader.GetCollisionWorld(DoorOpen);
    private readonly Dictionary<uint, IBattleEntityView> _entityViews = new();
    private readonly LocalPlayerPredictor _localPredictor = new();
    private readonly Dictionary<uint, RemoteEntityInterpolator> _remoteInterpolators = new();
    private readonly Dictionary<uint, ProjectileMotionTracker> _projectileTrackers = new();
    private readonly SyncMetricsTracker _syncMetrics = new();

    private uint _localPlayerEntityId;
    private uint _localCharacterId = GameCatalog.DefaultCharacterId;
    private uint _localWeaponId = GameCatalog.DefaultWeaponId;
    private uint _localSecondaryWeaponId;
    private uint _localGold;
    private BattleResourceState _localResources = BattleResourceState.Empty;
    private SkillHudModel _lastSkillModel = SkillHudModel.Default;
    private bool _insufficientEnergyHint;
    private float _insufficientEnergyHintTimer;
    private float _softHintTimer;
    private float _topBannerTimer;
    private double _lastFieldPassChimeClock = -1.0;
    private bool _localDowned;
    private float _localDownedRatio;
    private float _localReviveRatio;
    private float _localChargeRatio;
    private int _beamEventCount;
    private uint _lastBeamHitCount;
    private int _telegraphEventCount;
    private string _lastTelegraphKind = "";
    private int _waveWarningCount;
    private uint _lastWaveIndex;
    private uint _lastWaveTotalWaves;
    private readonly Dictionary<string, int> _comboEventCounts = new();
    private readonly List<ComboEventRecord> _recentComboEvents = new();
    private readonly Dictionary<uint, (Vector2 Pos, double Clock)> _recentEnemyDespawnPositions = new();
    private readonly Dictionary<uint, double> _lastShooterShotClock = new();
    private readonly Dictionary<uint, BattleVec2> _lastRemoteDownedPos = new();
    private readonly Dictionary<ulong, uint> _playerWeapons = new();
    private readonly List<AutoAimCandidate> _autoAimCandidates = new();
    private readonly GroundPromptTracker _groundPromptTracker = new();
    private readonly TalentSelectHudModel _talentModel = new();
    private LocalPlayerInput? _localInput;
    private bool _touchSuspendedByTalentOverlay;
    private bool _stagePortalBannerShown;
    private bool _interpolationEnabled = true;
    private double _syncClockSeconds;
    private float _netDebugRefreshAccumulator;
    private bool _clearingEntities;

    private const float InsufficientEnergyHintDurationSeconds = 0.8f;
    private const float SoftHintDurationSeconds = 1.5f;
    private const float TopBannerDurationSeconds = 2.2f;
    private const int MaxRecentComboEvents = 32;
    private const double RecentEnemyDespawnTtlSeconds = 1.0;

    private BattleRoomKind EffectiveRoomRole => _session != null && (_session.CurrentFloorLayout != null || _session.CurrentNodeId > 0)
        ? (BattleRoomKind)_session.CurrentRoomRole
        : CurrentMap.Kind;

    public BattleSessionClient? ActiveSession => _session;
    public uint LocalPlayerEntityId => _localPlayerEntityId;
    public uint LocalCharacterId => _localCharacterId;
    public uint LocalWeaponId => _localWeaponId;
    public uint LocalSecondaryWeaponId => _localSecondaryWeaponId;
    public uint LocalGold => _localGold;
    public BattleResourceState LocalResources => _localResources;
    public bool LocalPlayerDowned => _localDowned;
    public float LocalDownedRatio => _localDownedRatio;
    public float LocalReviveRatio => _localReviveRatio;
    public float LocalChargeRatio => _localChargeRatio;
    public int BeamEventCount => _beamEventCount;
    public uint LastBeamHitCount => _lastBeamHitCount;
    public int TelegraphEventCount => _telegraphEventCount;
    public string LastTelegraphKind => _lastTelegraphKind;
    public int WaveWarningCount => _waveWarningCount;
    public uint LastWaveIndex => _lastWaveIndex;
    public uint LastWaveTotalWaves => _lastWaveTotalWaves;
    public bool TalentSelectActive => _talentModel.Active;
    public uint TalentOfferSeq => _talentModel.OfferSeq;
    public IReadOnlyList<uint> TalentOptions => _talentModel.OptionIds;
    public uint TalentSelectedCount => _talentModel.SelectedCount;
    public uint TalentTotalVoters => _talentModel.TotalVoters;
    public float TalentRemainingSec => _talentModel.RemainingSec;
    public IReadOnlyList<uint> OwnedTalents => _talentModel.OwnedTalents;
    public IReadOnlyDictionary<string, int> ComboEventCounts => _comboEventCounts;
    public IReadOnlyList<ComboEventRecord> RecentComboEvents => _recentComboEvents;
    public bool InsufficientEnergyHint => _insufficientEnergyHint;
    public uint GetPlayerWeaponId(ulong uid) => _playerWeapons.TryGetValue(uid, out var wp) && wp > 0 ? wp : GameCatalog.DefaultWeaponId;
    public LocalPlayerInput? LocalInput => _localInput;
    public BattleMapDefinition ActiveMap => CurrentMap;
    public BattleAtmosphereDirector Atmosphere => _atmosphere;
    public BattleFloorDecalLayer FloorDecals => _decalLayer;
    public IReadOnlyDictionary<uint, IBattleEntityView> EntityViews => _entityViews;
    public bool DoorOpen => _session?.DoorOpen ?? false;

    public bool TouchUiVisible => _touch != null && IsInstanceValid(_touch) && !_touch.IsQueuedForDeletion() && _touch.Visible;

    public string PrimaryButtonMode
    {
        get
        {
            var kind = _touch != null && IsInstanceValid(_touch) && !_touch.IsQueuedForDeletion()
                ? _touch.PrimaryMode
                : (_localInput?.EffectiveInteractKind ?? PrimaryInteractKind.None);
            return kind switch
            {
                PrimaryInteractKind.Pickup => "pickup",
                PrimaryInteractKind.Buy => "buy",
                _ => "attack",
            };
        }
    }

    public bool GroundBubbleVisible => _groundPromptTracker.ActivePrompt is { } prompt
        && _entityViews.TryGetValue(prompt.EntityId, out var view)
        && view is BattlePickupView pickup
        && IsInstanceValid(pickup)
        && pickup.IsGroundBubbleVisible;
    public string GroundBubbleText => GroundBubbleVisible
        ? _groundPromptTracker.ActivePrompt?.CombinedText ?? ""
        : "";
    public uint AutoAimTargetId => _localInput?.LastAutoAimResult.TargetEntityId ?? 0u;
    public string AutoAimTargetKindName => _localInput?.LastAutoAimResult.TargetKindName ?? "none";

    public PickupRejectReason LastPickupRejectReason { get; private set; }
    public string LastPickupRejectMessage { get; private set; } = "";
    public uint LastPickupRejectItemConfigId { get; private set; }
    public uint LastPickupRejectTargetEntityId { get; private set; }
    public uint LastPickupRejectSeq { get; private set; }

    public bool PredictionEnabled
    {
        get => _localPredictor.Enabled;
        set => SetPredictionEnabled(value);
    }

    public bool InterpolationEnabled
    {
        get => _interpolationEnabled;
        set => SetInterpolationEnabled(value);
    }

    public bool TelemetryEnabled
    {
        get => _telemetryReporter?.Enabled ?? false;
        set => SetTelemetryEnabled(value);
    }

    public bool HudDebugExpanded => _hud?.NetDebugModel.Expanded ?? false;

    public override void _Ready()
    {
        RenderingServer.SetDefaultClearColor(new Color("0b131c"));
        _roomView = GetNode<BattleRoomView>("%RoomView");
        _entitiesRoot = GetNode<Node2D>("%EntitiesRoot");
        _camera = GetNode<PlayerCamera>("%PlayerCamera");
        _camera.ManualUpdate = true;
        _decalLayer = new BattleFloorDecalLayer { Name = "BattleFloorDecalLayer" };
        AddChild(_decalLayer);
        _vfx = new BattleVfxAndAudio { Name = "BattleVfxAndAudio" };
        AddChild(_vfx);
        _atmosphere = new BattleAtmosphereDirector { Name = "BattleAtmosphereDirector" };
        AddChild(_atmosphere);
        _nameTagLayer = new CanvasLayer { Name = "NameTagLayer", Layer = 5 };
        AddChild(_nameTagLayer);
        _reticleOverlay = new AutoAimReticleOverlay { Name = "AutoAimReticleOverlay" };
        AddChild(_reticleOverlay);
        _entityLinkOverlay = new EntityLinkOverlay
        {
            Name = "EntityLinkOverlay",
            SelfModulate = new Color(1.45f, 1.45f, 1.45f, 1f),
        };
        AddChild(_entityLinkOverlay);

        if (EntityComponent.Instance != null)
        {
            EntityComponent.Instance.PreloadEntity(EntityAssetNames.BattleProjectile, 24, 160);
            EntityComponent.Instance.PreloadEntity(EntityAssetNames.EnemyMelee, 8, 32);
            EntityComponent.Instance.PreloadEntity(EntityAssetNames.EnemyRanged, 6, 24);
            EntityComponent.Instance.PreloadEntity(EntityAssetNames.ItemSmallGold, 12, 64);
            EntityComponent.Instance.PreloadEntity(EntityAssetNames.ItemEnergyOrb, 12, 64);
        }
    }

    private const double MaxSyncDeltaSeconds = 0.05;

    public override void _Process(double delta)
    {
        var clampedDelta = double.IsFinite(delta) && delta > 0.0
            ? Math.Min(delta, MaxSyncDeltaSeconds)
            : 0.0;
        if (clampedDelta > 0.0)
            _syncClockSeconds += clampedDelta;

        if (_localPlayerEntityId != 0
            && _localPredictor.HasState
            && _entityViews.TryGetValue(_localPlayerEntityId, out var localView)
            && IsInstanceValid(localView.Node))
        {
            _localPredictor.DecayVisualError((float)clampedDelta);
            var renderWorldPos = _localPredictor.GetInterpolatedRenderPosition(GetLocalStepAlpha(localView));
            var facingDegrees = _localPredictor.FacingDegrees;
            if (!TouchUiVisible
                && _localPredictor.Alive
                && localView is PlayerMotor localMotor
                && _localInput != null
                && IsInstanceValid(_localInput)
                && _localInput.IsEnabled
                && _localInput.IsFocused
                && !_localInput.HasSyntheticInput)
            {
                var godotPos = CurrentMap.WorldToGodot(renderWorldPos.X, renderWorldPos.Y);
                var mouseOffset = localMotor.GetGlobalMousePosition() - (godotPos + PlayerPresentation.WeaponPivotOffset);
                if (!mouseOffset.IsZeroApprox())
                    facingDegrees = BattleMapDefinition.GodotAimRadiansToWorldDegrees(mouseOffset.Angle());
            }

            ApplyWorldStateToView(
                localView,
                renderWorldPos,
                facingDegrees,
                _localPredictor.IsMoving,
                _localPredictor.Alive);

            if (_localPredictor.Alive && !_localPredictor.Downed)
                UpdateLocalInteractionHint(renderWorldPos);
            else
                ClearLocalInteractionHint();
        }

        UpdateAutoAimReticle((float)clampedDelta);

        if (_interpolationEnabled && _remoteInterpolators.Count > 0)
        {
            foreach (var (entityId, interpolator) in _remoteInterpolators)
            {
                if (_entityViews.TryGetValue(entityId, out var remoteView)
                    && IsInstanceValid(remoteView.Node)
                    && interpolator.TrySample(_syncClockSeconds, out var sampled))
                {
                    ApplyWorldStateToView(
                        remoteView,
                        sampled.Position,
                        sampled.FacingDegrees,
                        sampled.Moving,
                        sampled.Alive);
                }
            }
        }

        if (_projectileTrackers.Count > 0)
        {
            var collision = CurrentCollision;
            foreach (var (entityId, tracker) in _projectileTrackers)
            {
                var prevBounces = tracker.LocalBounceCount;
                tracker.Advance((float)clampedDelta, collision);
                if (_entityViews.TryGetValue(entityId, out var projView)
                    && IsInstanceValid(projView.Node))
                {
                    var renderWorld = tracker.GetRenderWorldPosition(collision);
                    ApplyWorldStateToView(
                        projView,
                        renderWorld,
                        tracker.FacingDegrees,
                        moving: true,
                        tracker.Alive);

                    if (tracker.LocalBounceCount > prevBounces && projView is BattleProjectileView bpv)
                    {
                        var bounceGodotPos = CurrentMap.WorldToGodot(renderWorld.X, renderWorld.Y);
                        _vfx.SpawnBounceSpark(bounceGodotPos, bpv.CoreColor);
                    }
                }
            }
        }

        if (IsInstanceValid(_camera))
        {
            _camera.UseMouseLookAhead = !(TouchUiVisible || _touchSuspendedByTalentOverlay);
            _camera.StepFollow((float)clampedDelta);
        }

        UpdateEntityLinks((float)clampedDelta);
        if (_atmosphere != null && IsInstanceValid(_atmosphere))
        {
            _atmosphere.StepFrame((float)clampedDelta, _camera, _entityViews, _localPlayerEntityId, _localResources, _localDowned);
            if (_vfx != null && IsInstanceValid(_vfx))
                _vfx.VisualFrozen = _atmosphere.IsVisualFrozen;
        }
        UpdateNameTags();

        if (_hud != null)
        {
            if (_insufficientEnergyHintTimer > 0f)
            {
                _insufficientEnergyHintTimer = Math.Max(0f, _insufficientEnergyHintTimer - (float)clampedDelta);
                if (_insufficientEnergyHintTimer <= 0f && _insufficientEnergyHint)
                {
                    _insufficientEnergyHint = false;
                    UpdateHud(_localResources);
                }
            }

            if (_softHintTimer > 0f)
            {
                _softHintTimer = Math.Max(0f, _softHintTimer - (float)clampedDelta);
                if (_softHintTimer <= 0f)
                    _hud.ClearSoftHint();
            }

            if (_topBannerTimer > 0f)
            {
                _topBannerTimer = Math.Max(0f, _topBannerTimer - (float)clampedDelta);
                if (_topBannerTimer <= 0f)
                    _hud.ClearTopBanner();
            }

            if (_talentModel.Active && _talentModel.Tick((float)clampedDelta))
                _hud.SetTalentSelectModel(_talentModel, _memberNames);

            _netDebugRefreshAccumulator += (float)delta;
            if (_netDebugRefreshAccumulator >= NetDebugRefreshIntervalSeconds)
            {
                _netDebugRefreshAccumulator = 0f;
                PushNetDebugToHud();
            }
        }

        if (_session != null && _telemetryReporter is { Enabled: true })
            FeedTelemetryReporter();
    }

    public void BindSession(
        BattleSessionClient session,
        IReadOnlyDictionary<ulong, string> memberNames,
        GameHudController? hud,
        TouchControlsView? touch)
    {
        UnbindSession();
        _session = session;
        _memberNames = memberNames;
        _hud = hud;
        _touch = touch;

        _session.RoomTransitionReceived += OnRoomTransition;
        _session.FloorLayoutUpdated += OnFloorLayoutUpdated;
        _session.EntitySpawned += OnEntitySpawned;
        _session.EntityUpdated += OnEntityUpdated;
        _session.EntityDespawned += OnEntityDespawned;
        _session.DamageEventReceived += OnDamageEvent;
        _session.DoorStateChanged += OnDoorStateChanged;
        _session.ItemPickedReceived += OnItemPicked;
        _session.PickupRejectedReceived += OnPickupRejected;
        _session.SkillEventReceived += OnSkillEvent;
        _session.MeleeEventReceived += OnMeleeEvent;
        _session.WaveWarningReceived += OnWaveWarning;
        _session.ComboEventReceived += OnComboEvent;
        _session.BeamEventReceived += OnBeamEvent;
        _session.TelegraphEventReceived += OnTelegraphEvent;
        _session.TalentOfferReceived += OnTalentOfferReceived;
        _session.TalentProgressReceived += OnTalentProgressReceived;
        _session.PlayerLeftReceived += OnPlayerLeft;

        if (_hud != null)
        {
            _hud.PredictionToggled += OnHudPredictionToggled;
            _hud.InterpolationToggled += OnHudInterpolationToggled;
            _hud.TalentSelected += OnHudTalentSelected;
            EnsureTelemetryReporter();
            _telemetryReporter?.ResetThrottle();
            AttachHudViewTelemetry();
            var touchVisible = TouchUiVisible;
            _hud.SetTouchControlsVisible(touchVisible);
            _hud.SetTalentSelectModel(_talentModel, _memberNames);
            if (OS.HasFeature("mobile") || touchVisible)
                _hud.SetNetDebugExpanded(false);
            PushNetDebugToHud();
        }
        else
        {
            EnsureTelemetryReporter();
            _telemetryReporter?.ResetThrottle();
        }
        if (_touch != null && IsInstanceValid(_touch) && !_touch.IsQueuedForDeletion())
        {
            _touch.SetWeaponInfo(_localWeaponId, _localSecondaryWeaponId);
            _touch.SetSkillCooldown(_lastSkillModel);
        }
    }

    public void UnbindSession()
    {
        if (_session != null)
        {
            _session.RoomTransitionReceived -= OnRoomTransition;
            _session.FloorLayoutUpdated -= OnFloorLayoutUpdated;
            _session.EntitySpawned -= OnEntitySpawned;
            _session.EntityUpdated -= OnEntityUpdated;
            _session.EntityDespawned -= OnEntityDespawned;
            _session.DamageEventReceived -= OnDamageEvent;
            _session.DoorStateChanged -= OnDoorStateChanged;
            _session.ItemPickedReceived -= OnItemPicked;
            _session.PickupRejectedReceived -= OnPickupRejected;
            _session.SkillEventReceived -= OnSkillEvent;
            _session.MeleeEventReceived -= OnMeleeEvent;
            _session.WaveWarningReceived -= OnWaveWarning;
            _session.ComboEventReceived -= OnComboEvent;
            _session.BeamEventReceived -= OnBeamEvent;
            _session.TelegraphEventReceived -= OnTelegraphEvent;
            _session.TalentOfferReceived -= OnTalentOfferReceived;
            _session.TalentProgressReceived -= OnTalentProgressReceived;
            _session.PlayerLeftReceived -= OnPlayerLeft;
            _session = null;
        }

        if (_hud != null)
        {
            _hud.PredictionToggled -= OnHudPredictionToggled;
            _hud.InterpolationToggled -= OnHudInterpolationToggled;
            _hud.TalentSelected -= OnHudTalentSelected;
            _hud.SetTouchControlsVisible(false);
            _hud.ClearSoftHint();
            _hud.ClearTopBanner();
            _hud.ClearDownedModel();
            _hud.ClearTalentState();
        }
        _talentModel.ResetMatch();
        _touchSuspendedByTalentOverlay = false;
        _stagePortalBannerShown = false;
        DetachHudViewTelemetry();
        _telemetryReporter?.ResetThrottle();

        ClearEntities();
        _mapLoader.Reset();
        if (_roomView != null && IsInstanceValid(_roomView))
            _roomView.ClearRoom();
        _decalLayer?.ClearDecals();
        _atmosphere?.ClearTransientState();
        _atmosphere?.BindRoomProps(null);
        _localResources = BattleResourceState.Empty;
        _localGold = 0;
        _localSecondaryWeaponId = 0;
        _lastSkillModel = SkillHudModel.Default;
        _softHintTimer = 0f;
        _topBannerTimer = 0f;
        _lastFieldPassChimeClock = -1.0;
        _localChargeRatio = 0f;
        _beamEventCount = 0;
        _lastBeamHitCount = 0;
        _telegraphEventCount = 0;
        _lastTelegraphKind = "";
        _waveWarningCount = 0;
        _lastWaveIndex = 0;
        _lastWaveTotalWaves = 0;
        _comboEventCounts.Clear();
        _recentComboEvents.Clear();
        LastPickupRejectReason = PickupRejectReason.PickupRejectNone;
        LastPickupRejectMessage = "";
        LastPickupRejectItemConfigId = 0;
        LastPickupRejectTargetEntityId = 0;
        LastPickupRejectSeq = 0;
        _syncMetrics.Reset();
        _hud = null;
        _touch = null;
        _memberNames = null;
    }

    /// <summary>动态开关触屏操作层与移动端自动瞄准模式（用于移动端默认启用及桌面调试/E2E 联调）。</summary>
    public bool SetTouchUiEnabled(bool enabled)
    {
        if (enabled)
        {
            if (_touch == null || !IsInstanceValid(_touch) || _touch.IsQueuedForDeletion())
            {
                var ui = UIComponent.Instance;
                if (ui != null)
                {
                    ui.Open(UIFormType.JoystickForm);
                    _touch = ui.FindView(UIFormType.JoystickForm) as TouchControlsView;
                }
            }
            if (_touch != null && IsInstanceValid(_touch) && !_touch.IsQueuedForDeletion())
            {
                if (_talentModel.Active)
                {
                    _touchSuspendedByTalentOverlay = true;
                    _touch.OnPause();
                    _touch.Visible = false;
                }
                else
                {
                    _touch.Visible = true;
                    _touch.OnResume();
                }
                _touch.SetWeaponInfo(_localWeaponId, _localSecondaryWeaponId);
                _touch.SetSkillCooldown(_lastSkillModel);
                if (_localInput != null && IsInstanceValid(_localInput))
                {
                    _localInput.BindTouch(_touch);
                    _localInput.TouchMode = true;
                }
            }
        }
        else
        {
            _touchSuspendedByTalentOverlay = false;
            if (_localInput != null && IsInstanceValid(_localInput))
            {
                _localInput.TouchMode = false;
                _localInput.UnbindTouch();
            }
            if (_touch != null && IsInstanceValid(_touch) && !_touch.IsQueuedForDeletion())
            {
                _touch.ResetInput();
                _touch.Visible = false;
            }
        }

        var visibleNow = TouchUiVisible;
        _hud?.SetTouchControlsVisible(visibleNow);
        if (visibleNow)
        {
            // 开启触屏 UI 时默认收起右上角网络调试面板，避免与右上角切枪/技能键重叠
            _hud?.SetNetDebugExpanded(false);
            PushNetDebugToHud();
        }
        else
        {
            _reticleOverlay?.ClearTarget();
        }
        return visibleNow;
    }

    /// <summary>对局结算或离场时显式解绑触屏控制层引用，防止 UI 释放后继续推送更新。</summary>
    public void DetachTouchUi()
    {
        if (_localInput != null && IsInstanceValid(_localInput))
        {
            _localInput.TouchMode = false;
            _localInput.UnbindTouch();
        }
        if (_touch != null && IsInstanceValid(_touch) && !_touch.IsQueuedForDeletion())
        {
            _touch.ResetInput();
        }
        _touch = null;
        _touchSuspendedByTalentOverlay = false;
        _hud?.SetTouchControlsVisible(false);
        _reticleOverlay?.ClearTarget();
    }

    public void SetInputEnabled(bool enabled)
    {
        _localInput?.SetEnabled(enabled);
    }

    /// <summary>清空当前 HUD 轻提示并归零倒计时（用于切房、结算弹窗与离场清理）。</summary>
    public void ClearSoftHint()
    {
        _softHintTimer = 0f;
        _hud?.ClearSoftHint();
    }

    /// <summary>清空顶部战术横幅提示并归零倒计时。</summary>
    public void ClearTopBanner()
    {
        _topBannerTimer = 0f;
        _hud?.ClearTopBanner();
    }

    /// <summary>提交本地三选一局内天赋选择（同时服务于卡片点击、快捷键 1/2/3 与 DevAgent select_talent）。</summary>
    public bool TrySubmitTalentSelection(
        uint? talentId,
        int? index,
        out uint selectedTalentId,
        out uint offerSeq,
        out string error)
    {
        selectedTalentId = 0u;
        offerSeq = 0u;
        error = "";

        if (_session == null)
        {
            error = "No active BattleSessionClient";
            return false;
        }
        if (_session.IsMatchFinished)
        {
            error = "Match is already finished";
            return false;
        }
        if (!_talentModel.Active)
        {
            error = "Talent selection overlay is not active";
            return false;
        }
        if (_talentModel.IsSpectator)
        {
            error = "Spectating player has no talent options to select";
            return false;
        }
        if (_talentModel.HasLocalSelected)
        {
            error = "Local player has already submitted a talent choice for this offer";
            return false;
        }
        if (!_talentModel.TryResolveSelection(talentId, index, out var resolved))
        {
            error = $"Invalid talent choice (talent_id={talentId}, index={index})";
            return false;
        }

        var seq = _talentModel.OfferSeq;
        if (!_session.SendTalentSelect(seq, resolved))
        {
            error = "Failed to send TalentSelect message";
            return false;
        }

        _talentModel.TrySelectLocalByTalentId(resolved, out offerSeq);
        selectedTalentId = resolved;
        _hud?.SetTalentSelectModel(_talentModel, _memberNames);
        return true;
    }

    /// <summary>重置本局天赋状态并恢复被天赋弹窗临时挂起的触控输入。</summary>
    public void ResetTalentState()
    {
        var hadSuspend = _touchSuspendedByTalentOverlay;
        _talentModel.ResetMatch();
        if (hadSuspend)
            ApplyTalentInputBlock(false);
        _hud?.SetTalentSelectModel(_talentModel, _memberNames);
    }

    private void ApplyTalentInputBlock(bool blocked)
    {
        if (blocked)
        {
            _localInput?.SetEnabled(false);
            if (_touch != null && IsInstanceValid(_touch) && !_touch.IsQueuedForDeletion() && _touch.Visible)
            {
                _touchSuspendedByTalentOverlay = true;
                _touch.OnPause();
                _touch.Visible = false;
            }
        }
        else
        {
            if (_touchSuspendedByTalentOverlay)
            {
                _touchSuspendedByTalentOverlay = false;
                if (_touch != null && IsInstanceValid(_touch) && !_touch.IsQueuedForDeletion())
                {
                    _touch.Visible = true;
                    _touch.OnResume();
                }
            }
            if (_localInput != null && IsInstanceValid(_localInput) && _session != null && !_session.IsMatchFinished)
                _localInput.SetEnabled(_localPredictor.Alive);
        }
    }

    private void OnTalentOfferReceived(TalentOffer offer)
    {
        if (!_talentModel.ApplyOffer(offer))
            return;

        ApplyTalentInputBlock(true);
        _hud?.SetTalentSelectModel(_talentModel, _memberNames);
    }

    private void OnTalentProgressReceived(TalentProgress progress)
    {
        if (!_talentModel.ApplyProgress(progress, _session?.LocalUid ?? 0UL))
            return;

        _hud?.SetTalentSelectModel(_talentModel, _memberNames);
    }

    private void OnHudTalentSelected(uint talentId)
    {
        TrySubmitTalentSelection(talentId, null, out _, out _, out _);
    }

    public void PlayResultSfx(bool victory)
    {
        _vfx?.PlayResultSfx(victory);
    }

    public void SetPredictionEnabled(bool enabled)
    {
        _localPredictor.Enabled = enabled;
        if (enabled && _localPredictor.HasState && _session != null)
            _localPredictor.RebuildFromUnacked(_session.PendingInputs, CurrentCollision);

        if (_localPlayerEntityId != 0
            && _localPredictor.HasState
            && _entityViews.TryGetValue(_localPlayerEntityId, out var localView)
            && IsInstanceValid(localView.Node))
        {
            ApplyWorldStateToView(
                localView,
                _localPredictor.GetInterpolatedRenderPosition(GetLocalStepAlpha(localView)),
                _localPredictor.FacingDegrees,
                _localPredictor.IsMoving,
                _localPredictor.Alive);
        }

        PushNetDebugToHud();
    }

    /// <summary>
    /// 仅用于调试/E2E 验证：偏移本地预测位置（不改变服务端权威位置），
    /// 以便真实联机链路触发回滚重放与平滑收敛。
    /// </summary>
    public bool InjectPredictionOffset(float dx, float dy)
    {
        if (!_localPredictor.InjectPredictionOffset(dx, dy))
            return false;

        if (_localPlayerEntityId != 0
            && _entityViews.TryGetValue(_localPlayerEntityId, out var localView)
            && IsInstanceValid(localView.Node))
        {
            ApplyWorldStateToView(
                localView,
                _localPredictor.GetInterpolatedRenderPosition(GetLocalStepAlpha(localView)),
                _localPredictor.FacingDegrees,
                _localPredictor.IsMoving,
                _localPredictor.Alive);
        }

        return true;
    }

    public void SetInterpolationEnabled(bool enabled)
    {
        _interpolationEnabled = enabled;
        foreach (var (entityId, interpolator) in _remoteInterpolators)
        {
            interpolator.Enabled = enabled;
            if (!enabled
                && _entityViews.TryGetValue(entityId, out var remoteView)
                && IsInstanceValid(remoteView.Node)
                && interpolator.TrySample(_syncClockSeconds, out var latest))
            {
                ApplyWorldStateToView(
                    remoteView,
                    latest.Position,
                    latest.FacingDegrees,
                    latest.Moving,
                    latest.Alive);
            }
        }

        foreach (var (entityId, tracker) in _projectileTrackers)
        {
            tracker.SmoothEnabled = enabled;
            if (!enabled
                && _entityViews.TryGetValue(entityId, out var projView)
                && IsInstanceValid(projView.Node))
            {
                ApplyWorldStateToView(
                    projView,
                    tracker.GetRenderWorldPosition(CurrentCollision),
                    tracker.FacingDegrees,
                    moving: true,
                    tracker.Alive);
            }
        }

        PushNetDebugToHud();
    }

    public void SetTelemetryEnabled(bool enabled)
    {
        EnsureTelemetryReporter();
        if (_telemetryReporter != null)
            _telemetryReporter.Enabled = enabled;
        PushNetDebugToHud();
    }

    public void SetHudDebugExpanded(bool expanded)
    {
        _hud?.SetNetDebugExpanded(expanded);
        PushNetDebugToHud();
    }

    public bool ToggleHudDebugExpanded()
    {
        var expanded = _hud?.ToggleNetDebugExpanded() ?? false;
        PushNetDebugToHud();
        return expanded;
    }

    public NetSyncDebugModel GetNetSyncSnapshot()
    {
        _syncMetrics.Prune(_syncClockSeconds);
        var transport = _session?.GetTransportStats() ?? default;
        var fps = (float)Engine.GetFramesPerSecond();
        return new NetSyncDebugModel(
            Fps: fps,
            RttMs: transport.RttMs,
            LossRate: transport.LossRate,
            ReconciliationsPerSecond: _syncMetrics.ReconciliationsPerSecond,
            AveragePositionError: _syncMetrics.AveragePositionError,
            PredictionEnabled: PredictionEnabled,
            InterpolationEnabled: InterpolationEnabled,
            Expanded: HudDebugExpanded,
            TelemetryEnabled: TelemetryEnabled);
    }

    private void PushNetDebugToHud()
    {
        AttachHudViewTelemetry();
        _hud?.SetNetDebugModel(GetNetSyncSnapshot());
    }

    private void OnHudPredictionToggled(bool enabled) => SetPredictionEnabled(enabled);
    private void OnHudInterpolationToggled(bool enabled) => SetInterpolationEnabled(enabled);
    private void OnHudTelemetryToggled(bool enabled) => SetTelemetryEnabled(enabled);

    private void EnsureTelemetryReporter()
    {
        if (_telemetryReporter != null)
            return;

        const string defaultBaseUrl = "http://127.0.0.1:37780/";
        var rawUrl = ProjectSettings.GetSetting("network/http_base_url", defaultBaseUrl).AsString();
        if (!Uri.TryCreate(rawUrl, UriKind.Absolute, out var baseUri)
            || (baseUri.Scheme != "http" && baseUri.Scheme != "https"))
        {
            baseUri = new Uri(defaultBaseUrl);
        }
        _telemetryReporter = new ClientTelemetryReporter(baseUri);
    }

    private void AttachHudViewTelemetry()
    {
        var view = _hud?.UI?.FindView(UIFormType.RoundHUDForm) as GameHudView;
        if (ReferenceEquals(_hudView, view))
            return;

        DetachHudViewTelemetry();
        if (view != null && IsInstanceValid(view))
        {
            _hudView = view;
            _hudView.TelemetryToggled += OnHudTelemetryToggled;
        }
    }

    private void DetachHudViewTelemetry()
    {
        if (_hudView != null)
        {
            _hudView.TelemetryToggled -= OnHudTelemetryToggled;
            _hudView = null;
        }
    }

    private void FeedTelemetryReporter()
    {
        if (_session == null || _telemetryReporter == null || !_telemetryReporter.CanAttempt(_syncClockSeconds))
            return;

        var snapshot = GetNetSyncSnapshot();
        var roomId = UIComponent.Instance?.GetNodeOrNull<SepCore.UI.UiApplication>("UiApplication")?.CurrentRoom?.RoomId ?? 0u;
        var payload = new ClientTelemetryPayload(
            SessionId: _telemetryReporter.SessionId,
            Uid: _session.LocalUid,
            RoomId: roomId,
            Fps: snapshot.Fps,
            RttMs: snapshot.RttMs,
            AvgPosError: snapshot.AveragePositionError,
            ReconciliationsPerSec: snapshot.ReconciliationsPerSecond,
            PredictionEnabled: snapshot.PredictionEnabled,
            InterpolationEnabled: snapshot.InterpolationEnabled);
        _telemetryReporter.TryReport(_syncClockSeconds, payload);
    }

    private void LoadMap(uint mapId, uint doorsMask, uint transitionSeq)
    {
        if (_mapLoader.TryLoad(mapId, doorsMask, transitionSeq))
        {
            _roomView.ShowRoom(CurrentMap);
            _camera.SetRoomBounds(CurrentMap.RoomBoundsGodot);
        }
        _roomView.ApplyDoors(_mapLoader.CurrentDoorsMask, DoorOpen);
        RefreshBiomeAtmosphere();
    }

    private void RefreshBiomeAtmosphere()
    {
        if (_atmosphere == null || !IsInstanceValid(_atmosphere))
            return;

        var majorStage = _session?.MajorStage ?? 1u;
        var role = EffectiveRoomRole;
        _atmosphere.ApplyTheme(majorStage, role);
        _roomView?.ApplyFloorTint(_atmosphere.CurrentTheme.FloorTint);
        _atmosphere.BindRoomProps(_roomView?.RoomInstance);
    }

    private void OnRoomTransition(RoomTransition transition)
    {
        _stagePortalBannerShown = false;
        var hadTalentOverlay = _talentModel.OnRoomTransition();
        if (hadTalentOverlay || _touchSuspendedByTalentOverlay)
            ApplyTalentInputBlock(false);
        _hud?.SetTalentSelectModel(_talentModel, _memberNames);

        ClearEntities();
        _syncMetrics.Reset();
        LoadMap(transition.MapId, transition.DoorsMask, transition.TransitionSeq);

        var isBossRoom = (BattleRoomKind)transition.RoomRole == BattleRoomKind.Boss
            || EffectiveRoomRole == BattleRoomKind.Boss;
        SoundComponent.Instance?.PlayMusic(isBossRoom ? MusicId.Boss : MusicId.Dungeon);

        // 镜头先对准本地玩家出生点，避免首帧快照到达前视野停在原点
        if (_session != null && _session.Spawns.TryGetValue(_session.LocalUid, out var localSpawn))
            _camera.SnapToPosition(CurrentMap.WorldToGodot(localSpawn.PosX, localSpawn.PosY));

        var transitionResources = _localResources.ResolveForRoomTransition(
            transition.RoomIndex,
            GameCatalog.GetCharacter(_localCharacterId));
        _insufficientEnergyHint = false;
        _insufficientEnergyHintTimer = 0f;
        ClearSoftHint();
        ClearTopBanner();
        UpdateHud(transitionResources);
        _hud?.SetBossModel(BossHudModel.Hidden);
        PushDungeonProgressToHud();

        if (_session != null)
        {
            _session.ConfirmRoomLoaded(transition.MapId, transition.TransitionSeq);
            GD.Print($"[BattleWorld] 房间 map={transition.MapId} node={transition.NodeId} seq={transition.TransitionSeq} ({_session.MajorStage}-{_session.MinorStage}) doors=0x{transition.DoorsMask:X} 加载完成，已发送 RoomLoaded");
        }
    }

    private void OnFloorLayoutUpdated(FloorLayout layout)
    {
        RefreshBiomeAtmosphere();
        UpdateHud(_localResources);
        PushDungeonProgressToHud();
    }

    private void OnEntitySpawned(EntityState entity)
    {
        if (_entityViews.ContainsKey(entity.EntityId))
        {
            OnEntityUpdated(entity);
            return;
        }

        var view = CreateEntityView(entity, out var isLocal);
        if (view == null)
            return;

        if (entity.Type == EntityType.EntityProjectile)
        {
            var isPlayerWeapon = GameCatalog.TryGetWeaponByProjectileConfigId(entity.ConfigId, out var matchedWeapon);
            var isDirectPlayerShot = IsDirectPlayerWeaponShot(isPlayerWeapon, entity.EnhanceFlags, entity.ProjectileEnhance);
            var godotFacing = BattleMapDefinition.WorldDegreesToGodotRadians(entity.Facing);
            var projColliderRadius = GameCatalog.TryGetProjectile(entity.ConfigId, out var projCfg)
                ? projCfg.ColliderRadius
                : 0.25f;
            var wallRadius = BattleCollision.GetProjectileWallRadius(projColliderRadius);
            var collision = CurrentCollision;

            uint shooterEntityId = 0u;
            PlayerPresentation? shooterPres = null;
            var initialVisualOffsetTiles = new BattleVec2(0f, 0f);
            if (isDirectPlayerShot)
            {
                var (foundShooterId, shooterMotor, pres) = FindProjectileShooter(entity, matchedWeapon, projColliderRadius, godotFacing);
                shooterEntityId = foundShooterId;
                shooterPres = pres;
                if (shooterMotor != null && pres != null)
                {
                    var muzzleGodot = pres.GetMuzzleGlobalPosition(godotFacing);
                    var pivotGodot = shooterMotor.GlobalPosition + PlayerPresentation.WeaponPivotOffset;
                    var (pivotWx, pivotWy) = CurrentMap.GodotToWorld(pivotGodot);
                    var (muzzleWx, muzzleWy) = CurrentMap.GodotToWorld(muzzleGodot);
                    var (clampedMuzzle, _) = BattleCollision.SweepCircleAgainstWalls(
                        new BattleVec2(pivotWx, pivotWy),
                        new BattleVec2(muzzleWx, muzzleWy),
                        wallRadius,
                        collision);
                    initialVisualOffsetTiles = new BattleVec2(
                        clampedMuzzle.X - entity.PosX,
                        clampedMuzzle.Y - entity.PosY);
                }
            }

            var (initialSpeed, fixedSpeed) = ProjectileMotionTracker.ResolveInitialSpeed(entity.ConfigId);
            var tracker = new ProjectileMotionTracker(
                entity.ConfigId,
                new BattleVec2(entity.PosX, entity.PosY),
                entity.Facing,
                _syncClockSeconds,
                initialSpeed,
                wallRadius,
                initialVisualOffsetTiles,
                fixedSpeed: fixedSpeed,
                smoothEnabled: _interpolationEnabled,
                bounceable: ProjectileMotionTracker.IsBounceableProjectile(entity.ConfigId),
                homing: ProjectileMotionTracker.IsHomingProjectile(entity.ConfigId));
            _projectileTrackers[entity.EntityId] = tracker;

            ApplyWorldStateToView(
                view,
                tracker.GetRenderWorldPosition(collision),
                tracker.FacingDegrees,
                moving: true,
                alive: tracker.Alive);
            view.Node.ResetPhysicsInterpolation();
            _entityViews[entity.EntityId] = view;

            if (isDirectPlayerShot)
            {
                var isLocalShooter = shooterEntityId != 0u && shooterEntityId == _localPlayerEntityId;
                var lastClock = shooterEntityId != 0u && _lastShooterShotClock.TryGetValue(shooterEntityId, out var recorded)
                    ? recorded
                    : -1.0;
                var (triggerFeedback, trauma) = WeaponShotFeedbackResolver.EvaluateDirectShot(
                    matchedWeapon.Id,
                    isLocalShooter,
                    _syncClockSeconds,
                    lastClock);
                if (triggerFeedback)
                {
                    if (shooterEntityId != 0u)
                        _lastShooterShotClock[shooterEntityId] = _syncClockSeconds;
                    _vfx.PlayShootSfx();
                    if (trauma > 0f)
                        _camera.AddTrauma(trauma);
                    shooterPres?.TriggerAttackVisual();
                }
            }
            return;
        }

        if (ShouldInterpolateEntity(entity.Type, isLocal))
        {
            var interpolator = new RemoteEntityInterpolator { Enabled = _interpolationEnabled };
            interpolator.PushSample(ToSnapshotSample(entity, _syncClockSeconds));
            _remoteInterpolators[entity.EntityId] = interpolator;
        }

        ApplyStateToView(view, entity);
        view.Node.ResetPhysicsInterpolation();

        _entityViews[entity.EntityId] = view;
        if (entity.Type == EntityType.EntityPlayer && entity.PlayerUid != 0)
        {
            var wpId = entity.WeaponId > 0 ? entity.WeaponId : GameCatalog.DefaultWeaponId;
            _playerWeapons[entity.PlayerUid] = wpId;
            if (view is PlayerMotor pm)
            {
                var wp = GameCatalog.GetWeapon(wpId);
                pm.GetNodeOrNull<PlayerPresentation>("Presentation")
                    ?.SetWeaponStyle(new Color(wp.CoreColorHex), new Color(wp.GlowColorHex), wp.VisualBarrelLengthPx, wpId);
            }
        }
        if (isLocal)
        {
            _localCharacterId = entity.ConfigId > 0 ? entity.ConfigId : GameCatalog.DefaultCharacterId;
            _localWeaponId = entity.WeaponId > 0 ? entity.WeaponId : GameCatalog.DefaultWeaponId;
            _localSecondaryWeaponId = entity.SecondaryWeaponId;
            _localGold = entity.Gold;
            UpdateHudFromEntity(entity);
            UpdateSkillHud(entity);
        }
        else if (entity.Type == EntityType.EntityBoss)
        {
            RefreshBossHud();
        }
        else if (entity.Type == EntityType.EntityField
            && entity.FieldKind == FieldKind.FieldStagePortal
            && !_stagePortalBannerShown)
        {
            _stagePortalBannerShown = true;
            ShowTopBanner("跨大关次元传送门已开启！", "c084fc", 3.2f);
            _vfx?.PlayDoorOpenSfx();
        }
    }

    private IBattleEntityView? CreateEntityView(EntityState entity, out bool isLocal)
    {
        isLocal = false;
        return entity.Type switch
        {
            EntityType.EntityPlayer => CreatePlayerEntityView(entity, out isLocal),
            EntityType.EntityEnemy => CreateEnemyEntityView(entity, isBoss: false),
            EntityType.EntityBoss => CreateEnemyEntityView(entity, isBoss: true),
            EntityType.EntityProjectile => CreateProjectileEntityView(entity),
            EntityType.EntityPickup => CreatePickupEntityView(entity),
            EntityType.EntityDestructible => CreateDestructibleEntityView(entity),
            EntityType.EntityShopStand => CreateShopStandEntityView(entity),
            EntityType.EntityField => CreateFieldEntityView(entity),
            _ => null,
        };
    }

    private T SpawnEntityView<T>(string assetName, Func<T> fallbackFactory, bool usePool = true) where T : Node
    {
        if (EntityComponent.Instance?.ShowEntity<T>(assetName, _entitiesRoot, usePool) is { } managed)
            return managed;

        var fallback = fallbackFactory();
        _entitiesRoot.AddChild(fallback);
        return fallback;
    }

    private static void ReleaseEntityView(Node? node)
    {
        if (node == null || !IsInstanceValid(node))
            return;

        if (EntityComponent.Instance != null && EntityComponent.Instance.HideEntity(node))
            return;

        node.QueueFree();
    }

    private IBattleEntityView CreatePlayerEntityView(EntityState entity, out bool isLocal)
    {
        isLocal = _session != null && entity.PlayerUid != 0 && entity.PlayerUid == _session.LocalUid;
        var characterId = entity.ConfigId > 0 ? entity.ConfigId : GameCatalog.DefaultCharacterId;
        var charCfg = GameCatalog.GetCharacter(characterId);
        var downed = entity.State == EntityAnimState.AnimDowned;
        var inPlay = IsEntityAlive(entity);
        var moveSpeedTiles = LocalPlayerPredictor.ResolveMoveSpeedTiles(
            charCfg.Speed,
            downed,
            entity.StatusFlags,
            entity.ElementStatusMask);
        var motor = SpawnEntityView(
            charCfg.EntityName,
            () =>
            {
                _playerScene ??= GD.Load<PackedScene>(PlayerPrefabPath);
                return _playerScene.Instantiate<PlayerMotor>();
            },
            usePool: false);
        motor.Name = $"Player_{entity.EntityId}";
        motor.AuthoritativeDrive = true;
        motor.MoveSpeed = moveSpeedTiles * CurrentMap.TileSizePixels;

        var godotPos = CurrentMap.WorldToGodot(entity.PosX, entity.PosY);
        motor.GlobalPosition = godotPos;
        motor.GetNodeOrNull<PlayerPresentation>("Presentation")?.SetCharacterAppearance(characterId);

        motor.IsLocalPlayer = isLocal;
        motor.ReviveRadiusPixels = GameCatalog.ReviveRadiusTiles * CurrentMap.TileSizePixels;
        motor.ApplyDownedState(downed, entity.DownedRatio, entity.ReviveRatio);
        motor.ApplyChargeRatio(entity.ChargeRatio);
        motor.ApplyElementStatus(entity.ElementStatusMask);
        motor.HighlightRescueZone = !isLocal && downed && _localPredictor.Alive && !_localDowned;

        var localInput = motor.GetNode<LocalPlayerInput>("%LocalInput");
        if (isLocal)
        {
            _localPlayerEntityId = entity.EntityId;
            _localCharacterId = characterId;
            _localInput = localInput;
            _localDowned = downed;
            _localDownedRatio = downed ? Math.Clamp(entity.DownedRatio, 0f, 1f) : 0f;
            _localReviveRatio = downed ? Math.Clamp(entity.ReviveRatio, 0f, 1f) : 0f;
            _localChargeRatio = inPlay && !downed && float.IsFinite(entity.ChargeRatio) ? Math.Clamp(entity.ChargeRatio, 0f, 1f) : 0f;
            _localPredictor.SetMoveSpeed(moveSpeedTiles);
            _localPredictor.Reset(new BattleVec2(entity.PosX, entity.PosY), entity.Facing, alive: inPlay, downed: downed);
            localInput.AutoAimMaxRange = AutoAimSelector.DefaultMaxRangeWorldTiles * CurrentMap.TileSizePixels;
            localInput.AutoAimCandidatesProvider = CollectAutoAimCandidates;
            var touchVisible = TouchUiVisible;
            localInput.TouchMode = touchVisible;
            if (touchVisible && _touch != null)
                localInput.BindTouch(_touch);
            localInput.SetEnabled(inPlay && !_talentModel.Active);
            localInput.ActionsBlocked = downed;
            localInput.CommandSampled += OnLocalCommandSampled;
            _hud?.SetDownedModel(inPlay && downed
                ? new DownedHudModel(true, _localDownedRatio, _localReviveRatio)
                : DownedHudModel.Hidden);
            _camera.Target = motor;
            _camera.UseMouseLookAhead = !(touchVisible || _touchSuspendedByTalentOverlay);
            _camera.SnapToTarget();
        }
        else
        {
            // 远端玩家不采集本机输入，也不运行本地 30Hz 模拟
            localInput.SetEnabled(false);
            localInput.SetProcess(false);
            localInput.SetProcessUnhandledInput(false);
            motor.InputSource = null;
            motor.SetPhysicsProcess(false);
            motor.Modulate = downed ? Colors.White : new Color("b8e3ff");
        }

        AttachNameTag(entity.EntityId, motor, entity.PlayerUid, isLocal);
        UpdateNameTags();
        return motor;
    }

    private IBattleEntityView CreateEnemyEntityView(EntityState entity, bool isBoss)
    {
        var enemyCfg = GameCatalog.GetEnemy(entity.ConfigId, isBoss);
        var view = SpawnEntityView(enemyCfg.EntityName, () => new BattleEnemyView());
        view.Name = $"{(isBoss ? "Boss" : "Enemy")}_{entity.EntityId}";
        view.GlobalPosition = CurrentMap.WorldToGodot(entity.PosX, entity.PosY);
        view.Configure(isBoss, entity.ConfigId, entity.Hp, entity.MaxHp);
        view.UpdateCombatState(entity.Hp, entity.MaxHp, entity.StatusFlags);
        view.UpdateMarks(entity.MarkMask, entity.MarkStacks);
        view.UpdateElementStatus(entity.ElementStatusMask);
        view.UpdateBossMech(entity.LinkedTargetId, entity.BossMechFlags);
        return view;
    }

    private (uint EntityId, PlayerMotor? Motor, PlayerPresentation? Presentation) FindProjectileShooter(
        EntityState projectile,
        WeaponCatalogEntry matchedWeapon,
        float projColliderRadius,
        float godotFacing)
    {
        var projPos = CurrentMap.WorldToGodot(projectile.PosX, projectile.PosY);
        var expectedServerOffsetPx = (projColliderRadius + 0.25f) * CurrentMap.TileSizePixels;
        var expectedOrigin = projPos - Vector2.FromAngle(godotFacing) * expectedServerOffsetPx;

        uint bestEntityId = 0u;
        PlayerMotor? bestMotor = null;
        var bestScore = float.MaxValue;
        const float maxSearchRadiusSq = 96f * 96f;

        foreach (var (entityId, view) in _entityViews)
        {
            if (view is not PlayerMotor pm || !IsInstanceValid(pm) || !pm.Alive || pm.IsDowned)
                continue;

            var distSq = pm.GlobalPosition.DistanceSquaredTo(expectedOrigin);
            if (distSq > maxSearchRadiusSq)
                continue;

            // 同武器类型优先，避免两名玩家紧贴站位时错配枪口
            var score = MathF.Sqrt(distSq);
            if (_session != null
                && _session.Entities.TryGetValue(entityId, out var playerEnt)
                && playerEnt.WeaponId != 0
                && playerEnt.WeaponId != matchedWeapon.Id)
            {
                score += 48f;
            }

            if (score < bestScore)
            {
                bestScore = score;
                bestEntityId = entityId;
                bestMotor = pm;
            }
        }

        return (bestEntityId, bestMotor, bestMotor?.GetNodeOrNull<PlayerPresentation>("Presentation"));
    }

    private IBattleEntityView CreateProjectileEntityView(EntityState entity)
    {
        var view = SpawnEntityView(EntityAssetNames.BattleProjectile, () => new BattleProjectileView());
        view.Name = $"Proj_{entity.EntityId}";
        view.GlobalPosition = CurrentMap.WorldToGodot(entity.PosX, entity.PosY);
        view.Configure(entity.ConfigId);
        view.UpdateEnhancement(entity.ProjectileEnhance, entity.EnhanceFlags);
        view.UpdateElementMask(entity.ElementStatusMask);
        return view;
    }

    private IBattleEntityView CreatePickupEntityView(EntityState entity)
    {
        var assetName = GameCatalog.ResolvePickupEntityName(entity.ConfigId);
        var view = SpawnEntityView(assetName, () => new BattlePickupView());
        view.Name = $"Pickup_{entity.EntityId}";
        view.GlobalPosition = CurrentMap.WorldToGodot(entity.PosX, entity.PosY);
        view.Configure(entity.ConfigId);
        return view;
    }

    private IBattleEntityView CreateDestructibleEntityView(EntityState entity)
    {
        var view = SpawnEntityView(EntityAssetNames.BattleDestructible, () => new BattleDestructibleView());
        view.Name = $"Ore_{entity.EntityId}";
        view.GlobalPosition = CurrentMap.WorldToGodot(entity.PosX, entity.PosY);
        view.Configure(entity.ConfigId, entity.Hp, entity.MaxHp);
        return view;
    }

    private IBattleEntityView CreateShopStandEntityView(EntityState entity)
    {
        var assetName = entity.ShopItemConfigId == 0
            ? EntityAssetNames.BattlePickup
            : GameCatalog.ResolvePickupEntityName(entity.ShopItemConfigId);
        var view = SpawnEntityView(assetName, () => new BattlePickupView());
        view.Name = $"ShopStand_{entity.EntityId}";
        view.GlobalPosition = CurrentMap.WorldToGodot(entity.PosX, entity.PosY);
        view.ConfigureShopStand(entity.ShopItemConfigId, entity.ShopPrice);
        return view;
    }

    private IBattleEntityView CreateFieldEntityView(EntityState entity)
    {
        var view = SpawnEntityView(EntityAssetNames.BattleField, () => new BattleFieldView());
        view.Name = $"Field_{entity.EntityId}";
        view.GlobalPosition = CurrentMap.WorldToGodot(entity.PosX, entity.PosY);
        view.Configure(
            entity.FieldKind,
            entity.FieldOwnerId,
            entity.FieldRadius,
            entity.FieldChargeRatio,
            entity.FieldTier,
            CurrentMap.TileSizePixels);
        return view;
    }

    private static bool ShouldInterpolateEntity(EntityType entityType, bool isLocal)
    {
        if (isLocal)
            return false;

        return entityType switch
        {
            EntityType.EntityPlayer => true,
            EntityType.EntityEnemy => true,
            EntityType.EntityBoss => true,
            EntityType.EntityPickup => true,
            _ => false,
        };
    }

    private void OnEntityUpdated(EntityState entity)
    {
        if (!_entityViews.TryGetValue(entity.EntityId, out var view))
            return;

        if (view is BattleEnemyView enemyView)
        {
            var prevAlive = enemyView.Alive;
            var prevElementMask = enemyView.ElementStatusMask;
            enemyView.UpdateCombatState(entity.Hp, entity.MaxHp, entity.StatusFlags);
            enemyView.UpdateMarks(entity.MarkMask, entity.MarkStacks);
            enemyView.UpdateElementStatus(entity.ElementStatusMask);
            enemyView.UpdateBossMech(entity.LinkedTargetId, entity.BossMechFlags);

            if ((prevAlive && !enemyView.Alive)
                || TelegraphVfxResolver.ShouldCancelTelegraphOnStunTransition(prevElementMask, entity.ElementStatusMask))
            {
                _vfx.CancelTelegraphsBySource(entity.EntityId);
            }
        }
        else if (view is BattleDestructibleView oreView)
            oreView.UpdateHp(entity.Hp, entity.MaxHp);
        else if (view is BattleFieldView fieldView)
        {
            fieldView.GlobalPosition = CurrentMap.WorldToGodot(entity.PosX, entity.PosY);
            fieldView.UpdateFieldState(
                entity.FieldRadius,
                entity.FieldChargeRatio,
                entity.FieldTier,
                BattleMapDefinition.WorldDegreesToGodotRadians(entity.Facing));
            return;
        }
        else if (view is BattleProjectileView projEnhanceView)
        {
            var prevFlags = projEnhanceView.EnhanceFlags;
            projEnhanceView.UpdateEnhancement(entity.ProjectileEnhance, entity.EnhanceFlags);
            projEnhanceView.UpdateElementMask(entity.ElementStatusMask);
            var addedFlags = entity.EnhanceFlags & ~prevFlags
                & ((uint)ProjectileEnhanceFlag.EnhanceFlagFlame
                   | (uint)ProjectileEnhanceFlag.EnhanceFlagArcane
                   | (uint)ProjectileEnhanceFlag.EnhanceFlagThunder);
            if (addedFlags != 0u)
            {
                var playChime = _lastFieldPassChimeClock < 0.0 || (_syncClockSeconds - _lastFieldPassChimeClock) >= 0.07;
                if (playChime)
                    _lastFieldPassChimeClock = _syncClockSeconds;
                _vfx.SpawnFieldPassSpark(projEnhanceView.GlobalPosition, addedFlags, playChime);
            }
        }
        else if (view is BattlePickupView shopView && entity.Type == EntityType.EntityShopStand)
        {
            if (shopView.ConfigId != entity.ShopItemConfigId || shopView.ShopPrice != entity.ShopPrice)
                shopView.ConfigureShopStand(entity.ShopItemConfigId, entity.ShopPrice);
        }

        if (entity.Type == EntityType.EntityBoss)
        {
            RefreshBossHud();
        }

        if (entity.Type == EntityType.EntityPlayer && entity.PlayerUid != 0 && entity.WeaponId > 0)
        {
            var prevWp = _playerWeapons.TryGetValue(entity.PlayerUid, out var oldWp) ? oldWp : 0u;
            _playerWeapons[entity.PlayerUid] = entity.WeaponId;
            if (prevWp != entity.WeaponId && view is PlayerMotor weaponPm)
            {
                var wp = GameCatalog.GetWeapon(entity.WeaponId);
                weaponPm.GetNodeOrNull<PlayerPresentation>("Presentation")
                    ?.SetWeaponStyle(new Color(wp.CoreColorHex), new Color(wp.GlowColorHex), wp.VisualBarrelLengthPx, entity.WeaponId);
            }
        }

        if (entity.EntityId == _localPlayerEntityId)
        {
            if (entity.ConfigId > 0) _localCharacterId = entity.ConfigId;
            if (entity.WeaponId > 0) _localWeaponId = entity.WeaponId;
            _localSecondaryWeaponId = entity.SecondaryWeaponId;
            _localGold = entity.Gold;

            var downed = entity.State == EntityAnimState.AnimDowned;
            var inPlay = IsEntityAlive(entity);
            var baseMoveSpeedTiles = GameCatalog.GetCharacter(_localCharacterId).Speed;
            var hasShadowBoost = (entity.StatusFlags & GameCatalog.StatusFlagShadowBoost) != 0;
            var moveSpeedTiles = LocalPlayerPredictor.ResolveMoveSpeedTiles(
                baseMoveSpeedTiles,
                downed,
                entity.StatusFlags,
                entity.ElementStatusMask);
            _localPredictor.SetMoveSpeed(moveSpeedTiles);

            var prevAuth = _localPredictor.LastAuthoritativePosition;
            var authDx = entity.PosX - prevAuth.X;
            var authDy = entity.PosY - prevAuth.Y;
            var authCrawling = downed && (authDx * authDx + authDy * authDy > 1e-5f);
            var moving = entity.State == EntityAnimState.AnimMoving || authCrawling;
            var result = _localPredictor.Reconcile(
                new BattleVec2(entity.PosX, entity.PosY),
                entity.Facing,
                moving,
                inPlay,
                _session?.LastAckedInputSeq ?? 0u,
                _session?.PendingInputs ?? Array.Empty<InputCmd>(),
                CurrentCollision,
                authDowned: downed);

            var prevLocalDowned = _localDowned;
            _localDowned = inPlay && downed;
            _localDownedRatio = _localDowned && float.IsFinite(entity.DownedRatio) ? Math.Clamp(entity.DownedRatio, 0f, 1f) : 0f;
            _localReviveRatio = _localDowned && float.IsFinite(entity.ReviveRatio) ? Math.Clamp(entity.ReviveRatio, 0f, 1f) : 0f;
            _localChargeRatio = inPlay && !_localDowned && float.IsFinite(entity.ChargeRatio) ? Math.Clamp(entity.ChargeRatio, 0f, 1f) : 0f;

            if (!inPlay || downed)
                ClearLocalInteractionHint();

            if (_localInput != null && IsInstanceValid(_localInput) && (_session == null || !_session.IsMatchFinished))
            {
                var allowInput = inPlay && !_talentModel.Active;
                if (_localInput.IsEnabled != allowInput)
                    _localInput.SetEnabled(allowInput);
                _localInput.ActionsBlocked = downed;
            }

            _syncMetrics.RecordSample(_syncClockSeconds, result.PositionError, result.Reconciled);

            ApplyWorldStateToView(
                view,
                _localPredictor.GetInterpolatedRenderPosition(GetLocalStepAlpha(view)),
                _localPredictor.FacingDegrees,
                _localPredictor.IsMoving,
                _localPredictor.Alive);

            if (view.Node is PlayerMotor localMotor)
            {
                localMotor.MoveSpeed = _localPredictor.EffectiveMoveSpeedTiles * CurrentMap.TileSizePixels;
                localMotor.ReviveRadiusPixels = GameCatalog.ReviveRadiusTiles * CurrentMap.TileSizePixels;
                localMotor.ApplyDownedState(_localDowned, _localDownedRatio, _localReviveRatio);
                localMotor.ApplyChargeRatio(_localChargeRatio);
                localMotor.ApplyElementStatus(entity.ElementStatusMask);
                localMotor.HighlightRescueZone = false;
                localMotor.Modulate = _localDowned
                    ? Colors.White
                    : ((entity.StatusFlags & GameCatalog.StatusFlagInvulnerable) != 0
                        ? new Color("7dd3fc")
                        : (hasShadowBoost
                            ? new Color("fda4af")
                            : ((entity.StatusFlags & GameCatalog.StatusFlagHasteBuff) != 0 ? new Color("fde047") : Colors.White)));
            }

            if (prevLocalDowned != _localDowned)
                RefreshTeammateRescueHighlights();

            _hud?.SetDownedModel(_localDowned
                ? new DownedHudModel(true, _localDownedRatio, _localReviveRatio)
                : DownedHudModel.Hidden);

            UpdateHudFromEntity(entity);
            UpdateSkillHud(entity);
            return;
        }

        if (entity.Type == EntityType.EntityPlayer && view is PlayerMotor remoteMotor)
        {
            var remoteDowned = entity.State == EntityAnimState.AnimDowned;
            remoteMotor.ReviveRadiusPixels = GameCatalog.ReviveRadiusTiles * CurrentMap.TileSizePixels;
            remoteMotor.ApplyDownedState(remoteDowned, entity.DownedRatio, entity.ReviveRatio);
            remoteMotor.ApplyChargeRatio(entity.ChargeRatio);
            remoteMotor.ApplyElementStatus(entity.ElementStatusMask);
            remoteMotor.HighlightRescueZone = remoteDowned && _localPredictor.Alive && !_localDowned;
            remoteMotor.Modulate = remoteDowned ? Colors.White : new Color("b8e3ff");
        }

        if (entity.Type == EntityType.EntityProjectile)
        {
            var alive = entity.State != EntityAnimState.AnimDead;
            if (!_projectileTrackers.TryGetValue(entity.EntityId, out var tracker))
            {
                var projColliderRadius = GameCatalog.TryGetProjectile(entity.ConfigId, out var projCfg)
                    ? projCfg.ColliderRadius
                    : 0.25f;
                var (initialSpeed, fixedSpeed) = ProjectileMotionTracker.ResolveInitialSpeed(entity.ConfigId);
                tracker = new ProjectileMotionTracker(
                    entity.ConfigId,
                    new BattleVec2(entity.PosX, entity.PosY),
                    entity.Facing,
                    _syncClockSeconds,
                    initialSpeed,
                    BattleCollision.GetProjectileWallRadius(projColliderRadius),
                    fixedSpeed: fixedSpeed,
                    smoothEnabled: _interpolationEnabled,
                    bounceable: ProjectileMotionTracker.IsBounceableProjectile(entity.ConfigId),
                    homing: ProjectileMotionTracker.IsHomingProjectile(entity.ConfigId));
                _projectileTrackers[entity.EntityId] = tracker;
            }
            else
            {
                tracker.PushSnapshot(
                    new BattleVec2(entity.PosX, entity.PosY),
                    entity.Facing,
                    alive,
                    _syncClockSeconds,
                    CurrentCollision);
            }

            if (!_interpolationEnabled)
            {
                ApplyWorldStateToView(
                    view,
                    tracker.GetRenderWorldPosition(CurrentCollision),
                    tracker.FacingDegrees,
                    moving: true,
                    alive: tracker.Alive);
            }
            return;
        }

        if (!ShouldInterpolateEntity(entity.Type, isLocal: false))
        {
            ApplyStateToView(view, entity);
            return;
        }

        if (!_remoteInterpolators.TryGetValue(entity.EntityId, out var interpolator))
        {
            interpolator = new RemoteEntityInterpolator { Enabled = _interpolationEnabled };
            _remoteInterpolators[entity.EntityId] = interpolator;
        }

        interpolator.PushSample(ToSnapshotSample(entity, _syncClockSeconds));
        if (!_interpolationEnabled)
            ApplyStateToView(view, entity);
    }

    public static bool ShouldSpawnProjectileImpactVfx(bool clearingEntities, DespawnReason reason)
        => !clearingEntities && reason != DespawnReason.DespawnRoomCleanup;

    public static bool ShouldSpawnShopPurchaseVfx(bool clearingEntities, DespawnReason reason)
        => !clearingEntities && reason == DespawnReason.DespawnConsumed;

    public static bool ShouldSpawnEnemyDeathVfx(bool clearingEntities, DespawnReason reason)
        => !clearingEntities && reason == DespawnReason.DespawnKilled;

    private void OnEntityDespawned(uint entityId, ulong playerUid, DespawnReason reason)
    {
        _remoteInterpolators.Remove(entityId);
        _lastRemoteDownedPos.Remove(entityId);
        var hadProjectileTracker = _projectileTrackers.Remove(entityId, out var projectileTracker);
        RemoveNameTag(entityId);

        if (_groundPromptTracker.NotifyEntityDespawned(entityId))
        {
            if (_localInput != null && IsInstanceValid(_localInput))
                _localInput.InteractionAvailable = false;
            if (_touch != null && IsInstanceValid(_touch) && !_touch.IsQueuedForDeletion())
                _touch.SetPrimaryInteractKind(PrimaryInteractKind.None);
        }

        if (!_entityViews.Remove(entityId, out var view))
            return;

        if (!_clearingEntities && view is BattleEnemyView { IsBoss: true })
            RefreshBossHud();

        if (!_clearingEntities && view is BattleEnemyView despawnedEnemy)
        {
            _vfx.CancelTelegraphsBySource(entityId);
            if (IsInstanceValid(despawnedEnemy))
            {
                if (_recentEnemyDespawnPositions.Count >= 16)
                    PruneExpiredEnemyDespawnPositions();
                _recentEnemyDespawnPositions[entityId] = (despawnedEnemy.GlobalPosition, _syncClockSeconds);

                if (ShouldSpawnEnemyDeathVfx(_clearingEntities, reason))
                {
                    var attackerPos = FindNearestAlivePlayerGodotPos(despawnedEnemy.GlobalPosition);
                    EnemyCorpseSpriteSnapshot? spriteSnapshot = null;
                    var enemySprite = despawnedEnemy.GetNodeOrNull<Sprite2D>("%Sprite");
                    if (enemySprite != null && IsInstanceValid(enemySprite) && enemySprite.Visible && enemySprite.Texture != null)
                    {
                        spriteSnapshot = new EnemyCorpseSpriteSnapshot(
                            enemySprite.Texture,
                            enemySprite.Hframes,
                            enemySprite.Vframes,
                            enemySprite.Frame,
                            enemySprite.FlipH,
                            despawnedEnemy.TintColor);
                    }

                    _vfx.SpawnEnemyDeathEffect(
                        despawnedEnemy.GlobalPosition,
                        despawnedEnemy.IsBoss,
                        despawnedEnemy.IsElite,
                        spriteSnapshot,
                        attackerPos);

                    if (despawnedEnemy.IsBoss)
                    {
                        _camera.AddTrauma(0.32f);
                        _camera.AddZoomPunch(0.13f, 2.4f);
                        _decalLayer?.SpawnDecal(BattleDecalKind.ScorchCrater, despawnedEnemy.GlobalPosition, scaleMultiplier: 1.45f, bypassThrottle: true);
                        _atmosphere?.TriggerShockwave(despawnedEnemy.GlobalPosition, 260f, 0.52f, 0.026f, 0.28f);
                        _atmosphere?.TriggerFlashLight(despawnedEnemy.GlobalPosition, new Color("fb923c"), 1.65f, 4.8f, 0.32f);
                        _atmosphere?.TriggerHitstop(0.048f);
                    }
                }
            }
        }
        else if (view is PlayerMotor despawnedPlayer && IsInstanceValid(despawnedPlayer))
        {
            despawnedPlayer.OnDespawn();
        }
        else if (!_clearingEntities
            && reason != DespawnReason.DespawnRoomCleanup
            && view is BattleFieldView { FieldKind: FieldKind.FieldHazardPool } hazardField
            && IsInstanceValid(hazardField))
        {
            _decalLayer?.SpawnDecal(BattleDecalKind.VenomStain, hazardField.GlobalPosition, scaleMultiplier: 1.15f);
        }

        if (ShouldSpawnProjectileImpactVfx(_clearingEntities, reason)
            && view is BattleProjectileView projView && IsInstanceValid(projView))
        {
            var isExplosive = GameCatalog.TryGetProjectile(projView.ConfigId, out var projCfg) && projCfg.IsExplosiveVfx;
            Vector2 impactGodotPos;
            if (hadProjectileTracker && projectileTracker != null)
            {
                var impactWorldPos = projectileTracker.ResolveDespawnImpactWorldPosition(reason, CurrentCollision);
                impactGodotPos = CurrentMap.WorldToGodot(impactWorldPos.X, impactWorldPos.Y);
                var remainingDistPx = projView.GlobalPosition.DistanceTo(impactGodotPos);
                if (reason == DespawnReason.DespawnLifetimeEnd && remainingDistPx is > 4f and <= 96f)
                {
                    _vfx.SpawnProjectileTerminalImpact(
                        projView.GlobalPosition,
                        impactGodotPos,
                        projView.Rotation,
                        projView.ConfigId,
                        projView.CoreColor,
                        isExplosive,
                        projectileTracker.SpeedTilesPerSec * CurrentMap.TileSizePixels);
                }
                else
                {
                    _vfx.SpawnImpactEffect(impactGodotPos, projView.CoreColor, isExplosive);
                }
            }
            else
            {
                impactGodotPos = projView.GlobalPosition;
                _vfx.SpawnImpactEffect(impactGodotPos, projView.CoreColor, isExplosive);
            }

            if (isExplosive || projView.ConfigId is 4u or 7u or 21u)
            {
                var isVenom = projView.ConfigId == 21u;
                _decalLayer?.SpawnDecal(
                    isVenom ? BattleDecalKind.VenomStain : BattleDecalKind.ScorchCrater,
                    impactGodotPos,
                    scaleMultiplier: projView.ConfigId == 4u ? 1.18f : 0.92f);
                _atmosphere?.TriggerFlashLight(
                    impactGodotPos,
                    isVenom ? new Color("a3e635") : projView.CoreColor,
                    energy: 1.05f,
                    scale: 2.8f,
                    durationSec: 0.16f);
                _atmosphere?.TriggerShockwave(impactGodotPos, 110f, 0.30f, 0.012f, 0.14f);
            }
            else if (projView.ConfigId == 19u)
            {
                _decalLayer?.SpawnDecal(BattleDecalKind.FrostPatch, impactGodotPos, scaleMultiplier: 0.85f);
            }
        }
        else if (ShouldSpawnShopPurchaseVfx(_clearingEntities, reason)
            && view is BattlePickupView shopView && shopView.IsShopStand && IsInstanceValid(shopView))
            _vfx.SpawnShopPurchaseEffect(shopView.GlobalPosition, shopView.ShopPrice);

        if (entityId == _localPlayerEntityId)
        {
            ClearLocalInteractionHint();
            if (_localInput != null)
            {
                _localInput.CommandSampled -= OnLocalCommandSampled;
                _localInput = null;
            }
            _localPlayerEntityId = 0;
            _localDowned = false;
            _localDownedRatio = 0f;
            _localReviveRatio = 0f;
            _localChargeRatio = 0f;
            _hud?.ClearDownedModel();
            _localPredictor.Clear();
            RefreshTeammateRescueHighlights();
            if (IsInstanceValid(_camera) && _camera.Target == view.Node)
                _camera.Target = null;
        }

        ReleaseEntityView(view.Node);
    }

    private Vector2? FindNearestAlivePlayerGodotPos(Vector2 enemyGodotPos)
    {
        if (!enemyGodotPos.IsFinite())
            return null;

        Vector2? nearestPos = null;
        var nearestDistSq = float.MaxValue;
        foreach (var candidate in _entityViews.Values)
        {
            if (candidate is not PlayerMotor pm || !IsInstanceValid(pm) || !pm.Alive || !pm.GlobalPosition.IsFinite())
                continue;

            var distSq = enemyGodotPos.DistanceSquaredTo(pm.GlobalPosition);
            if (float.IsFinite(distSq) && distSq < nearestDistSq)
            {
                nearestDistSq = distSq;
                nearestPos = pm.GlobalPosition;
            }
        }

        return nearestPos;
    }

    private void OnDamageEvent(DamageEvent damage)
    {
        var godotPos = CurrentMap.WorldToGodot(damage.PosX, damage.PosY);
        var isLocalTarget = damage.TargetId == _localPlayerEntityId;
        var totalHit = Math.Max(0, damage.Damage) + Math.Max(0, damage.ShieldAbsorbed);
        var feedback = DamageFeedbackResolver.Resolve(damage.DamageFlags, damage.IsCrit, isLocalTarget);
        if (totalHit > 0 || damage.Damage > 0)
            _vfx.SpawnDamagePopup(godotPos, damage.Damage, isLocalTarget, damage.IsCrit, damage.ShieldAbsorbed, damage.DamageFlags);

        if (isLocalTarget && totalHit > 0 && feedback.TriggerCameraTrauma)
        {
            var isHeavyHit = totalHit >= GameCatalog.Global.HeavyHitTraumaDamageThreshold;
            _camera.AddTrauma(isHeavyHit ? 0.65f : 0.42f);
            if (isHeavyHit)
            {
                _atmosphere?.TriggerHitstop(0.035f);
                _camera.AddZoomPunch(0.05f, 6.0f);
            }
        }
        else if (damage.IsCrit && damage.Damage > 0 && feedback.TriggerFullHitFlash)
        {
            _atmosphere?.TriggerFlashLight(godotPos, new Color("fbbf24"), 0.75f, 2.0f, 0.10f);
        }

        if (isLocalTarget && damage.NewHp <= 0 && damage.Damage > 0)
        {
            var zeroHpResources = _localResources with { Hp = 0, Shield = 0 };
            UpdateHud(zeroHpResources);
            ClearLocalInteractionHint();
            // 多人倒地时仍允许缓慢爬行，仅先屏蔽战斗动作；若真正团灭/流血致死，由快照/结算彻底关闭输入
            if (_localInput != null && IsInstanceValid(_localInput))
                _localInput.ActionsBlocked = true;
        }

        if (totalHit > 0 && _entityViews.TryGetValue(damage.TargetId, out var targetView))
        {
            if (targetView is BattleEnemyView enemyView)
            {
                if (feedback.TriggerFullHitFlash)
                    enemyView.TriggerHitFlash();
                if (feedback.TriggerCameraTrauma)
                    _camera.AddTrauma(0.14f);
            }
            else if (targetView is BattleDestructibleView oreView)
            {
                oreView.TriggerHitFlash();
                _vfx.SpawnDestructibleDebrisEffect(godotPos, oreView.ConfigId, damage.NewHp <= 0);
                _camera.AddTrauma(damage.NewHp <= 0 ? 0.24f : 0.10f);
            }
            else if (targetView is PlayerMotor playerMotor)
            {
                var pres = playerMotor.GetNodeOrNull<PlayerPresentation>("Presentation");
                pres?.TriggerHitFlash(0.12f);
                pres?.TriggerSquash(new Vector2(1.32f, 0.72f));
            }
        }
    }

    private void OnDoorStateChanged(DoorStateValue state)
    {
        PushDungeonProgressToHud();
        _roomView.ApplyDoors(_mapLoader.CurrentDoorsMask, DoorOpen);
        if (state == DoorStateValue.DoorOpen)
            _vfx.PlayDoorOpenSfx();
    }

    private void OnItemPicked(ItemPicked picked)
    {
        Vector2 pos = _camera.GlobalPosition;
        if (picked.ItemEntityId != 0
            && GameCatalog.IsChestPickup(picked.ItemConfigId)
            && _entityViews.TryGetValue(picked.ItemEntityId, out var chestView)
            && IsInstanceValid(chestView.Node))
        {
            pos = chestView.Node.GlobalPosition;
        }
        else if (_session != null)
        {
            foreach (var entity in _session.Entities.Values)
            {
                if (entity.Type == EntityType.EntityPlayer && entity.PlayerUid == picked.Uid)
                {
                    pos = CurrentMap.WorldToGodot(entity.PosX, entity.PosY);
                    break;
                }
            }
        }
        if (picked.NewWeaponId > 0)
        {
            _playerWeapons[picked.Uid] = picked.NewWeaponId;
            if (_session != null && picked.Uid == _session.LocalUid)
            {
                _localWeaponId = picked.NewWeaponId;
                if (BattleResourceState.CanFireWeapon(_localWeaponId, _localResources.Energy))
                {
                    _insufficientEnergyHint = false;
                    _insufficientEnergyHintTimer = 0f;
                }
                if (_session.Entities.TryGetValue(_localPlayerEntityId, out var localEnt))
                {
                    UpdateHudFromEntity(localEnt);
                }
                else
                {
                    UpdateHud(_localResources);
                }
                var synergyHint = GameCatalog.FormatElementSynergyHint(GameCatalog.GetWeapon(picked.NewWeaponId).ElementType);
                if (!string.IsNullOrEmpty(synergyHint))
                {
                    _softHintTimer = 3.0f;
                    _hud?.SetSoftHint(new SoftHintHudModel(true, synergyHint, "bae6fd"));
                }
            }
            if (_session != null)
            {
                var wp = GameCatalog.GetWeapon(picked.NewWeaponId);
                foreach (var ent in _session.Entities.Values)
                {
                    if (ent.Type == EntityType.EntityPlayer && ent.PlayerUid == picked.Uid
                        && _entityViews.TryGetValue(ent.EntityId, out var pv) && pv is PlayerMotor pm)
                    {
                        pm.GetNodeOrNull<PlayerPresentation>("Presentation")
                            ?.SetWeaponStyle(new Color(wp.CoreColorHex), new Color(wp.GlowColorHex), wp.VisualBarrelLengthPx, picked.NewWeaponId);
                    }
                }
            }
        }
        _vfx.SpawnHealOrBuffPopup(pos, picked.HealedHp, picked.ItemConfigId, picked.NewWeaponId, picked.RestoredEnergy, picked.GoldGained);
    }

    private void OnPickupRejected(PickupRejected rejected)
    {
        if (!PickupRejectFormatter.TryFormat(rejected.Reason, out var hint))
            return;

        LastPickupRejectSeq++;
        LastPickupRejectReason = rejected.Reason;
        LastPickupRejectMessage = hint.Message;
        LastPickupRejectItemConfigId = rejected.ItemConfigId;
        LastPickupRejectTargetEntityId = rejected.TargetEntityId;

        // 统一由 HUD 底部居中 %SoftHintPanel 展示拒绝文案，避免与角色头顶飘字同屏重复叠层
        _softHintTimer = SoftHintDurationSeconds;
        _hud?.SetSoftHint(new SoftHintHudModel(true, hint.Message, hint.ColorHex));
    }

    private void OnSkillEvent(SkillEvent skill)
    {
        // 本地玩家位移型主动技能（2=游侠翻滚、6=刺客暗影突袭）：立即平移预测锚点并平滑收敛
        if (skill.CasterId == _localPlayerEntityId && skill.SkillId is 2u or 6u)
            _localPredictor.ApplyAuthoritativeImpulse(new BattleVec2(skill.PosX, skill.PosY));

        var pos = CurrentMap.WorldToGodot(skill.PosX, skill.PosY);
        var rad = BattleMapDefinition.WorldDegreesToGodotRadians(skill.DirAngle);
        var skillCfgForFx = GameCatalog.GetSkill(skill.SkillId);
        _vfx.SpawnSkillEffect(pos, rad, skill.SkillId);
        _atmosphere?.TriggerFlashLight(pos, new Color(skillCfgForFx.VfxColorHex), 1.05f, 3.0f, 0.20f);
        if (skill.SkillId == 1u)
            _decalLayer?.SpawnDecal(BattleDecalKind.ScorchCrater, pos, scaleMultiplier: 0.78f, bypassThrottle: true);
        else if (skill.SkillId == 3u)
            _decalLayer?.SpawnDecal(BattleDecalKind.ArcaneScorch, pos, scaleMultiplier: 0.78f, bypassThrottle: true);
        _camera.AddTrauma(0.45f);
        if (_entityViews.TryGetValue(skill.CasterId, out var casterView) && casterView is PlayerMotor casterMotor)
        {
            var pres = casterMotor.GetNodeOrNull<PlayerPresentation>("Presentation");
            pres?.TriggerSquash(new Vector2(0.75f, 1.32f));
            var skillCfg = GameCatalog.GetSkill(skill.SkillId);
            if (skillCfg.DashTrailDurationSec > 0f)
                pres?.TriggerDashTrail(skillCfg.DashTrailDurationSec);
        }
    }

    private void OnMeleeEvent(MeleeEvent melee)
    {
        var authGodotPos = CurrentMap.WorldToGodot(melee.PosX, melee.PosY);
        var rad = BattleMapDefinition.WorldDegreesToGodotRadians(melee.DirAngle);
        var rangePx = melee.Range * CurrentMap.TileSizePixels;
        var arcOrWidth = melee.AttackStyle == MeleeAttackStyle.MeleeStyleThrust
            ? melee.ArcOrWidth * CurrentMap.TileSizePixels
            : melee.ArcOrWidth;

        // 本地玩家前戳突进：立即平移预测锚点并以爆发衰减平滑滑步到位
        if (melee.AttackerId == _localPlayerEntityId && melee.AttackStyle == MeleeAttackStyle.MeleeStyleThrust)
            _localPredictor.ApplyAuthoritativeImpulse(new BattleVec2(melee.PosX, melee.PosY));

        PlayerPresentation? pres = null;
        var vfxPos = melee.AttackStyle == MeleeAttackStyle.MeleeStyleSlam
            ? authGodotPos
            : authGodotPos + PlayerPresentation.WeaponPivotOffset;
        if (_entityViews.TryGetValue(melee.AttackerId, out var attackerView) && attackerView is PlayerMotor attackerMotor)
        {
            pres = attackerMotor.GetNodeOrNull<PlayerPresentation>("Presentation");
            if (melee.AttackStyle == MeleeAttackStyle.MeleeStyleSlash && pres != null)
                vfxPos = pres.GlobalPosition + PlayerPresentation.WeaponPivotOffset;
            else if (melee.AttackStyle == MeleeAttackStyle.MeleeStyleSlam)
                vfxPos = attackerMotor.GlobalPosition;
        }

        var swingSign = pres?.TriggerMeleeAttackVisual(
            melee.AttackStyle,
            melee.WeaponId,
            melee.AttackStyle == MeleeAttackStyle.MeleeStyleSlash ? melee.ArcOrWidth : 135f) ?? 1;

        _vfx.SpawnMeleeEffect(
            vfxPos,
            rad,
            melee.WeaponId,
            melee.AttackStyle,
            rangePx,
            arcOrWidth,
            (int)melee.DestroyedBullets,
            swingSign,
            melee.EnhanceFlags);
        if (melee.AttackStyle == MeleeAttackStyle.MeleeStyleSlam)
        {
            _camera.AddTrauma(0.32f);
            _camera.AddZoomPunch(0.065f, 5.5f);
            _decalLayer?.SpawnDecal(BattleDecalKind.QuakeCracks, vfxPos, scaleMultiplier: 1.15f, bypassThrottle: true);
            _atmosphere?.TriggerShockwave(vfxPos, MathF.Max(96f, rangePx * 1.25f), 0.34f, 0.016f, 0.18f);
            _atmosphere?.TriggerFlashLight(vfxPos, new Color("f59e0b"), 1.15f, 3.0f, 0.18f);
            _atmosphere?.TriggerHitstop(0.038f);
        }
        if (melee.DestroyedBullets > 0)
            _camera.AddTrauma(0.14f);
    }

    private void OnBeamEvent(BeamEvent beam)
    {
        _beamEventCount++;
        _lastBeamHitCount = beam.HitCount;

        var startGodot = CurrentMap.WorldToGodot(beam.StartX, beam.StartY);
        var endGodot = CurrentMap.WorldToGodot(beam.EndX, beam.EndY);

        var isBossBeam = false;
        var isEnemyBeam = beam.WeaponId == 0u;
        if (_session != null && _session.Entities.TryGetValue(beam.AttackerId, out var attackerEnt))
        {
            if (attackerEnt.Type == EntityType.EntityBoss)
            {
                isBossBeam = true;
                isEnemyBeam = true;
            }
            else if (attackerEnt.Type == EntityType.EntityEnemy)
            {
                isEnemyBeam = true;
            }
        }
        else if (_entityViews.TryGetValue(beam.AttackerId, out var beamAttackerView) && beamAttackerView is BattleEnemyView enemyAttacker)
        {
            isEnemyBeam = true;
            isBossBeam = enemyAttacker.IsBoss;
        }

        _vfx.SpawnBeamEffect(startGodot, endGodot, beam.EnhanceFlags, isEnemyBeam, isBossBeam);
        var beamPalette = BeamVfxResolver.Resolve(beam.EnhanceFlags, isEnemyBeam, isBossBeam);
        var beamLightColor = new Color(beamPalette.MidColorHex);
        _atmosphere?.TriggerFlashLight(startGodot, beamLightColor, isBossBeam ? 1.35f : 0.85f, isBossBeam ? 3.4f : 2.3f, 0.14f);
        _atmosphere?.TriggerFlashLight(endGodot, new Color(beamPalette.SparkColorHex), isBossBeam ? 1.45f : 0.95f, isBossBeam ? 3.8f : 2.6f, 0.16f);

        if (_entityViews.TryGetValue(beam.AttackerId, out var attackerView) && attackerView is PlayerMotor attackerMotor)
        {
            attackerMotor.GetNodeOrNull<PlayerPresentation>("Presentation")?.TriggerAttackVisual();
        }

        if (isBossBeam)
        {
            _camera.AddTrauma(0.38f);
            _camera.AddZoomPunch(0.05f, 4.8f);
        }
        else if (!isEnemyBeam && beam.AttackerId == _localPlayerEntityId)
            _camera.AddTrauma(beam.HitCount > 0 ? 0.22f : WeaponShotFeedbackResolver.ResolveBaseShotTrauma(beam.WeaponId));
        else if (isEnemyBeam && beam.HitCount > 0)
            _camera.AddTrauma(0.14f);
    }

    private void OnTelegraphEvent(TelegraphEvent telegraph)
    {
        _telegraphEventCount++;
        _lastTelegraphKind = telegraph.Kind.ToString();

        var endpoints = TelegraphVfxResolver.ResolveWorldEndpoints(
            telegraph.Kind,
            telegraph.StartX,
            telegraph.StartY,
            telegraph.EndX,
            telegraph.EndY);
        var startGodot = CurrentMap.WorldToGodot(endpoints.Start.X, endpoints.Start.Y);
        var endGodot = CurrentMap.WorldToGodot(endpoints.End.X, endpoints.End.Y);
        var sizePx = telegraph.RadiusOrWidth * CurrentMap.TileSizePixels;
        _vfx.SpawnTelegraphEffect(
            telegraph.Kind,
            startGodot,
            endGodot,
            sizePx,
            telegraph.DurationSec,
            telegraph.SourceEntityId);
    }

    private void OnWaveWarning(WaveWarning warning)
    {
        _waveWarningCount++;
        _lastWaveIndex = warning.WaveIndex;
        _lastWaveTotalWaves = warning.TotalWaves;

        var points = new List<(Vector2 Position, bool IsElite)>(warning.Points.Count);
        for (var i = 0; i < warning.Points.Count; i++)
        {
            var pt = warning.Points[i];
            points.Add((CurrentMap.WorldToGodot(pt.PosX, pt.PosY), pt.IsElite));
        }

        _vfx.SpawnWaveWarningEffects(points, warning.DelaySec);
        var bannerText = ComboEventVfxResolver.FormatWaveWarningBanner(warning.WaveIndex, warning.TotalWaves);
        ShowTopBanner(bannerText, "fb923c", MathF.Max(1.8f, warning.DelaySec + 0.6f));
    }

    private void OnComboEvent(ComboEvent combo)
    {
        var kindName = combo.Kind.ToString();
        _comboEventCounts[kindName] = _comboEventCounts.TryGetValue(kindName, out var prev) ? prev + 1 : 1;
        _recentComboEvents.Add(new ComboEventRecord(
            kindName,
            combo.PosX,
            combo.PosY,
            combo.Radius,
            combo.ActorId,
            combo.TargetId));
        if (_recentComboEvents.Count > MaxRecentComboEvents)
            _recentComboEvents.RemoveAt(0);

        var godotPos = CurrentMap.WorldToGodot(combo.PosX, combo.PosY);
        var radiusPx = MathF.Max(28f, (combo.Radius > 0.1f ? combo.Radius : 2.2f) * CurrentMap.TileSizePixels);
        Vector2? secondaryPos = null;
        if (combo.Kind == ComboEventKind.ComboShockChain)
        {
            var arc = ComboEventVfxResolver.ResolveShockChainArc(
                combo,
                new BattleVec2(godotPos.X, godotPos.Y),
                ResolveShockChainTargetGodotPos);
            if (arc.HasDistinctTarget && arc.TargetGodotPos.HasValue)
                secondaryPos = new Vector2(arc.TargetGodotPos.Value.X, arc.TargetGodotPos.Value.Y);
        }

        _vfx.SpawnComboEffect(godotPos, radiusPx, combo.Kind, secondaryPos);
        TriggerComboAtmosphereAndTether(combo, godotPos, radiusPx);
        if (combo.Kind is ComboEventKind.ComboFlamePrismStorm or ComboEventKind.ComboHiveCrystalsBroken)
            _camera.AddTrauma(0.38f);
        else if (combo.Kind is ComboEventKind.ComboSanctuaryBastion
            or ComboEventKind.ComboExecutionChain
            or ComboEventKind.ComboTeamRevive
            or ComboEventKind.ComboTwinShieldBreak
            or ComboEventKind.ComboChargerWallStun)
            _camera.AddTrauma(0.24f);
        else if (combo.Kind is ComboEventKind.ComboElementShatter
            or ComboEventKind.ComboElementVenomBlast
            or ComboEventKind.ComboElementOverload)
            _camera.AddTrauma(0.20f);
        else if (combo.Kind == ComboEventKind.ComboGravityPull)
            _camera.AddTrauma(0.14f);

        if (ComboEventVfxResolver.TryResolve(combo.Kind, out var info) && info.ShowTopBanner)
            ShowTopBanner(info.BannerText, info.PrimaryColorHex, TopBannerDurationSeconds);
    }

    private BattleVec2? ResolveShockChainTargetGodotPos(uint targetEntityId)
    {
        if (_entityViews.TryGetValue(targetEntityId, out var chainTargetView)
            && IsInstanceValid(chainTargetView.Node))
        {
            var pos = chainTargetView.Node.GlobalPosition;
            return new BattleVec2(pos.X, pos.Y);
        }

        if (_recentEnemyDespawnPositions.TryGetValue(targetEntityId, out var recent))
        {
            if (_syncClockSeconds - recent.Clock <= RecentEnemyDespawnTtlSeconds)
                return new BattleVec2(recent.Pos.X, recent.Pos.Y);
            _recentEnemyDespawnPositions.Remove(targetEntityId);
        }

        return null;
    }

    private void PruneExpiredEnemyDespawnPositions()
    {
        List<uint>? expired = null;
        foreach (var (id, entry) in _recentEnemyDespawnPositions)
        {
            if (_syncClockSeconds - entry.Clock > RecentEnemyDespawnTtlSeconds)
                (expired ??= new List<uint>()).Add(id);
        }

        if (expired == null)
            return;
        for (var i = 0; i < expired.Count; i++)
            _recentEnemyDespawnPositions.Remove(expired[i]);
    }

    private void TriggerComboAtmosphereAndTether(ComboEvent combo, Vector2 godotPos, float radiusPx)
    {
        if (!ComboEventVfxResolver.TryResolve(combo.Kind, out var info))
            return;

        var primary = new Color(info.PrimaryColorHex);
        var secondary = new Color(info.SecondaryColorHex);

        switch (combo.Kind)
        {
            case ComboEventKind.ComboFlamePrismStorm:
                _decalLayer?.SpawnDecal(BattleDecalKind.ScorchCrater, godotPos, scaleMultiplier: 1.30f, bypassThrottle: true);
                _atmosphere?.TriggerShockwave(godotPos, MathF.Max(140f, radiusPx * 1.35f), 0.44f, 0.022f, 0.24f);
                _atmosphere?.TriggerFlashLight(godotPos, primary, 1.50f, 4.4f, 0.26f);
                _atmosphere?.TriggerHitstop(0.042f);
                _camera.AddZoomPunch(0.085f, 4.5f);
                break;

            case ComboEventKind.ComboExecutionChain:
            case ComboEventKind.ComboHiveCrystalsBroken:
                _decalLayer?.SpawnDecal(BattleDecalKind.ArcaneScorch, godotPos, scaleMultiplier: 1.25f, bypassThrottle: true);
                _atmosphere?.TriggerShockwave(godotPos, MathF.Max(130f, radiusPx * 1.28f), 0.42f, 0.020f, 0.22f);
                _atmosphere?.TriggerFlashLight(godotPos, primary, 1.42f, 4.2f, 0.24f);
                _atmosphere?.TriggerHitstop(0.040f);
                _camera.AddZoomPunch(0.075f, 4.8f);
                break;

            case ComboEventKind.ComboSanctuaryBastion:
            case ComboEventKind.ComboTwinShieldBreak:
            case ComboEventKind.ComboTeamRevive:
                _atmosphere?.TriggerShockwave(godotPos, MathF.Max(110f, radiusPx * 1.15f), 0.36f, 0.014f, 0.18f);
                _atmosphere?.TriggerFlashLight(godotPos, primary, 1.22f, 3.6f, 0.22f);
                break;

            case ComboEventKind.ComboChargerWallStun:
                _decalLayer?.SpawnDecal(BattleDecalKind.QuakeCracks, godotPos, scaleMultiplier: 1.10f, bypassThrottle: true);
                _atmosphere?.TriggerShockwave(godotPos, 115f, 0.32f, 0.015f, 0.16f);
                _atmosphere?.TriggerFlashLight(godotPos, primary, 1.10f, 3.0f, 0.18f);
                break;

            case ComboEventKind.ComboElementShatter:
                _decalLayer?.SpawnDecal(BattleDecalKind.FrostPatch, godotPos, scaleMultiplier: 1.20f);
                _atmosphere?.TriggerShockwave(godotPos, MathF.Max(105f, radiusPx * 1.15f), 0.30f, 0.015f, 0.18f);
                _atmosphere?.TriggerFlashLight(godotPos, primary, 1.25f, 3.4f, 0.18f);
                break;

            case ComboEventKind.ComboElementVenomBlast:
                _decalLayer?.SpawnDecal(BattleDecalKind.VenomStain, godotPos, scaleMultiplier: 1.25f);
                _atmosphere?.TriggerShockwave(godotPos, MathF.Max(115f, radiusPx * 1.20f), 0.34f, 0.017f, 0.20f);
                _atmosphere?.TriggerFlashLight(godotPos, primary, 1.30f, 3.6f, 0.20f);
                break;

            case ComboEventKind.ComboElementOverload:
                _decalLayer?.SpawnDecal(BattleDecalKind.ScorchCrater, godotPos, scaleMultiplier: 1.15f);
                _atmosphere?.TriggerShockwave(godotPos, MathF.Max(112f, radiusPx * 1.18f), 0.32f, 0.018f, 0.19f);
                _atmosphere?.TriggerFlashLight(godotPos, primary, 1.35f, 3.6f, 0.20f);
                break;
        }

        if (combo.Kind is ComboEventKind.ComboFlamePrismStorm
            or ComboEventKind.ComboSanctuaryBastion
            or ComboEventKind.ComboExecutionChain
            or ComboEventKind.ComboTeamRevive)
        {
            var actorPos = ResolveEntityVisualGodotPos(combo.ActorId);
            Vector2? partnerPos = null;
            if (combo.TargetId != 0u && combo.TargetId != combo.ActorId)
            {
                if (_entityViews.TryGetValue(combo.TargetId, out var targetView)
                    && targetView is BattleFieldView fieldView
                    && fieldView.OwnerId != 0u
                    && fieldView.OwnerId != combo.ActorId)
                {
                    partnerPos = ResolveEntityVisualGodotPos(fieldView.OwnerId);
                }
                else if (combo.Kind == ComboEventKind.ComboTeamRevive)
                {
                    partnerPos = ResolveEntityVisualGodotPos(combo.TargetId);
                }
            }

            if (actorPos.HasValue)
                _vfx?.SpawnCoopResonanceTether(actorPos.Value, godotPos, primary, secondary, partnerPos);
        }
    }

    private void ShowTopBanner(string message, string colorHex, float durationSec)
    {
        _topBannerTimer = MathF.Max(0.8f, durationSec);
        _hud?.SetTopBanner(new TopBannerHudModel(true, message, colorHex));
    }

    private void RefreshTeammateRescueHighlights()
    {
        var canRescue = _localPredictor.Alive && !_localDowned;
        foreach (var (id, view) in _entityViews)
        {
            if (id != _localPlayerEntityId && view is PlayerMotor pm && IsInstanceValid(pm))
                pm.HighlightRescueZone = pm.IsDowned && canRescue;
        }
    }

    private void OnPlayerLeft(ulong uid, LeftReason reason)
    {
        GD.Print($"[BattleWorld] 玩家 {uid} 离开对局 ({reason})");
    }

    private void OnLocalCommandSampled(PlayerCommand command)
    {
        if (_session == null || !_session.IsRoomLoaded || _session.IsMatchFinished || _talentModel.Active)
            return;

        var (moveX, moveY) = BattleMapDefinition.GodotMoveToWorld(command.Movement);
        var aimDeg = BattleMapDefinition.GodotAimRadiansToWorldDegrees(command.AimRadians);
        uint buttons = 0;
        if (!_localDowned)
        {
            if (command.AttackHeld)
            {
                buttons |= (uint)InputButtons.BtnAttack;
                if (BattleResourceState.IsInsufficientEnergy(_localWeaponId, _localResources.Energy))
                {
                    var changed = !_insufficientEnergyHint;
                    _insufficientEnergyHint = true;
                    _insufficientEnergyHintTimer = InsufficientEnergyHintDurationSeconds;
                    if (changed)
                        UpdateHud(_localResources);
                }
            }
            if (command.InteractPressed)
                buttons |= (uint)InputButtons.BtnInteract;
            if (command.SkillPressed)
                buttons |= (uint)InputButtons.BtnSkill;
            if (command.SwitchWeaponPressed)
                buttons |= (uint)InputButtons.BtnSwapWeapon;
        }

        var cmd = _session.SampleAndSendInput(moveX, moveY, aimDeg, buttons);
        if (cmd != null && _localPlayerEntityId != 0 && _localPredictor.HasState)
        {
            _localPredictor.ApplyLocalInput(cmd, CurrentCollision);
            if (_localPredictor.Enabled
                && _entityViews.TryGetValue(_localPlayerEntityId, out var localView)
                && IsInstanceValid(localView.Node))
            {
                // 30Hz 物理步进瞬间锚定在步长起点 (alpha=0)，由 _Process 按子帧插值平滑展开到 60/120Hz
                ApplyWorldStateToView(
                    localView,
                    _localPredictor.GetInterpolatedRenderPosition(0f),
                    _localPredictor.FacingDegrees,
                    _localPredictor.IsMoving,
                    _localPredictor.Alive);
            }
        }
    }

    private void UpdateLocalInteractionHint(BattleVec2 localWorldPos)
    {
        if (_localInput == null || _session == null)
            return;

        var update = _groundPromptTracker.Update(
            _session.Entities.Values,
            localWorldPos,
            PickupInteractRadiusTiles,
            localAlive: _localPredictor.Alive && !_localPredictor.Downed);

        _localInput.InteractionKind = update.InteractKind;
        if (!update.Changed)
            return;

        if (update.HideEntityId != 0
            && _entityViews.TryGetValue(update.HideEntityId, out var prevView)
            && prevView is BattlePickupView prevPickup
            && IsInstanceValid(prevPickup))
        {
            prevPickup.SetGroundPrompt(null);
        }

        if (update.ShowPrompt.HasValue
            && _entityViews.TryGetValue(update.ShowPrompt.Value.EntityId, out var curView)
            && curView is BattlePickupView curPickup
            && IsInstanceValid(curPickup))
        {
            curPickup.SetGroundPrompt(update.ShowPrompt.Value);
        }
    }

    private void ClearLocalInteractionHint()
    {
        var clear = _groundPromptTracker.Clear();
        if (clear.HideEntityId != 0
            && _entityViews.TryGetValue(clear.HideEntityId, out var prevView)
            && prevView is BattlePickupView prevPickup
            && IsInstanceValid(prevPickup))
        {
            prevPickup.SetGroundPrompt(null);
        }

        if (_localInput != null && IsInstanceValid(_localInput))
            _localInput.InteractionAvailable = false;

        if (_touch != null && IsInstanceValid(_touch) && !_touch.IsQueuedForDeletion())
            _touch.SetPrimaryInteractKind(PrimaryInteractKind.None);
    }

    private IReadOnlyList<AutoAimCandidate> CollectAutoAimCandidates()
    {
        _autoAimCandidates.Clear();
        if (_session == null)
            return _autoAimCandidates;

        foreach (var entity in _session.Entities.Values)
        {
            if (!AutoAimCandidateFilter.TryResolveTargetKind(entity, out var kind, _localWeaponId, _localPlayerEntityId))
                continue;

            Vector2 godotPos;
            if (_entityViews.TryGetValue(entity.EntityId, out var view) && IsInstanceValid(view.Node))
                godotPos = view.Node.GlobalPosition;
            else
                godotPos = CurrentMap.WorldToGodot(entity.PosX, entity.PosY);

            var vitalRatio = kind == AutoAimTargetKind.Ally
                ? AutoAimCandidateFilter.ComputeAllyVitalRatio(entity)
                : 1.0f;
            _autoAimCandidates.Add(new AutoAimCandidate(entity.EntityId, kind, godotPos, Alive: true, HealthRatio: vitalRatio));
        }

        return _autoAimCandidates;
    }

    private void UpdateAutoAimReticle(float dt)
    {
        if (_reticleOverlay == null || !IsInstanceValid(_reticleOverlay))
            return;

        if (!TouchUiVisible || _localInput == null || !IsInstanceValid(_localInput))
        {
            _reticleOverlay.ClearTarget();
            return;
        }

        var aim = _localInput.LastAutoAimResult;
        if (!aim.HasTarget)
        {
            _reticleOverlay.ClearTarget();
            return;
        }

        Vector2 pos = aim.TargetPosition;
        if (_entityViews.TryGetValue(aim.TargetEntityId, out var view) && IsInstanceValid(view.Node))
            pos = view.Node.GlobalPosition;

        _reticleOverlay.SetTarget(pos, aim.TargetKind, dt);
    }

    /// <summary>判定实体是否仍在场（玩家处于 ANIM_DOWNED 濒死爬行态时 Hp==0 但仍在场，绝不可误判死亡隐藏或销毁）。</summary>
    public static bool IsEntityAlive(EntityState entity)
        => entity.State != EntityAnimState.AnimDead
           && (entity.Type is EntityType.EntityProjectile
               or EntityType.EntityPickup
               or EntityType.EntityShopStand
               or EntityType.EntityField
               || (entity.Type == EntityType.EntityPlayer && entity.State == EntityAnimState.AnimDowned)
               || entity.Hp > 0);

    /// <summary>
    /// 判定新出生弹道是否为玩家枪口直发子弹：仅当命中玩家武器配置且出生时未携带任何场域/技能增幅标记时返回 true；
    /// 棱镜分裂弹、处决暗影飞镖、近战剑气、弹反子弹等衍生弹道直接从服务端坐标起飞，不触发枪口吸附与开火反馈。
    /// </summary>
    public static bool IsDirectPlayerWeaponShot(
        bool isPlayerWeapon,
        uint enhanceFlags,
        ProjectileEnhanceKind enhanceKind)
        => isPlayerWeapon
           && enhanceFlags == 0u
           && enhanceKind == ProjectileEnhanceKind.ProjEnhanceNone;

    private void ApplyStateToView(IBattleEntityView view, EntityState entity)
    {
        var alive = IsEntityAlive(entity);
        var moving = entity.State == EntityAnimState.AnimMoving;
        ApplyWorldStateToView(view, new BattleVec2(entity.PosX, entity.PosY), entity.Facing, moving, alive);
    }

    private void ApplyWorldStateToView(
        IBattleEntityView view,
        BattleVec2 worldPos,
        float facingDegrees,
        bool moving,
        bool alive)
    {
        var godotPos = CurrentMap.WorldToGodot(worldPos.X, worldPos.Y);
        var godotFacing = BattleMapDefinition.WorldDegreesToGodotRadians(facingDegrees);
        view.ApplyWorldState(godotPos, godotFacing, moving, alive);
    }

    private EntitySnapshotSample ToSnapshotSample(EntityState entity, double timestampSeconds)
    {
        var alive = IsEntityAlive(entity);
        var moving = entity.State == EntityAnimState.AnimMoving;
        if (entity.Type == EntityType.EntityPlayer && entity.State == EntityAnimState.AnimDowned)
        {
            var curPos = new BattleVec2(entity.PosX, entity.PosY);
            if (_lastRemoteDownedPos.TryGetValue(entity.EntityId, out var prevPos))
            {
                var dx = curPos.X - prevPos.X;
                var dy = curPos.Y - prevPos.Y;
                moving = (dx * dx + dy * dy) > 1e-5f;
            }
            _lastRemoteDownedPos[entity.EntityId] = curPos;
        }
        else
        {
            _lastRemoteDownedPos.Remove(entity.EntityId);
        }

        return new EntitySnapshotSample(
            timestampSeconds,
            new BattleVec2(entity.PosX, entity.PosY),
            entity.Facing,
            moving,
            alive);
    }

    private static float GetLocalStepAlpha(IBattleEntityView view)
        => view is PlayerMotor motor ? motor.StepInterpolationAlpha : 1f;

    private void AttachNameTag(uint entityId, PlayerMotor motor, ulong uid, bool isLocal)
    {
        RemoveNameTag(entityId);
        if (_nameTagLayer == null || !IsInstanceValid(_nameTagLayer))
            return;

        var displayName = _memberNames != null && _memberNames.TryGetValue(uid, out var name) && !string.IsNullOrWhiteSpace(name)
            ? name
            : (isLocal ? "我" : $"P{uid % 1000}");
        var label = new Label
        {
            Name = $"NameTag_{entityId}",
            Text = isLocal ? $"{displayName} (你)" : displayName,
            HorizontalAlignment = HorizontalAlignment.Center,
            VerticalAlignment = VerticalAlignment.Center,
            MouseFilter = Control.MouseFilterEnum.Ignore,
            TextureFilter = CanvasItem.TextureFilterEnum.Nearest,
        };
        label.AddThemeFontSizeOverride("font_size", UiPalette.FontCaption);
        label.AddThemeConstantOverride("outline_size", 4);
        label.AddThemeColorOverride("font_outline_color", new Color(0.03f, 0.04f, 0.07f, 0.94f));
        label.AddThemeColorOverride("font_color", isLocal ? new Color("9bf5c6") : new Color("d6e9f7"));
        _nameTagLayer.AddChild(label);
        _nameTags[entityId] = new NameTagEntry(motor, label);
    }

    private void RemoveNameTag(uint entityId)
    {
        if (!_nameTags.Remove(entityId, out var entry))
            return;

        if (IsInstanceValid(entry.Label))
            entry.Label.QueueFree();
    }

    private void ClearNameTags()
    {
        foreach (var entry in _nameTags.Values)
        {
            if (IsInstanceValid(entry.Label))
                entry.Label.QueueFree();
        }
        _nameTags.Clear();
    }

    private void UpdateNameTags()
    {
        if (_nameTags.Count == 0)
            return;

        var viewport = GetViewport();
        if (viewport == null)
            return;

        var canvasTransform = viewport.GetCanvasTransform();
        List<uint>? stale = null;
        foreach (var (entityId, entry) in _nameTags)
        {
            if (!IsInstanceValid(entry.Motor) || !IsInstanceValid(entry.Label))
            {
                stale ??= new List<uint>();
                stale.Add(entityId);
                continue;
            }

            var anchorWorld = entry.Motor.GlobalPosition + new Vector2(0f, NameTagWorldOffsetY);
            var screenPos = canvasTransform * anchorWorld;
            var labelSize = entry.Label.GetCombinedMinimumSize();
            entry.Label.Size = labelSize;
            entry.Label.Position = new Vector2(
                MathF.Round(screenPos.X - labelSize.X * 0.5f),
                MathF.Round(screenPos.Y - labelSize.Y));
            if (!entry.Motor.Alive)
                entry.Label.Modulate = new Color(1f, 1f, 1f, 0.55f);
            else if (entry.Motor.IsDowned)
                entry.Label.Modulate = entry.Motor.ReviveRatio > 0.01f ? new Color("86efac") : new Color("fca5a5");
            else
                entry.Label.Modulate = Colors.White;
        }

        if (stale != null)
        {
            foreach (var id in stale)
                RemoveNameTag(id);
        }
    }

    private void UpdateHudFromEntity(EntityState entity)
    {
        var character = GameCatalog.GetCharacter(_localCharacterId);
        var resources = BattleResourceState.FromEntityState(entity, character);
        _localGold = entity.Gold;
        _localSecondaryWeaponId = entity.SecondaryWeaponId;
        if (BattleResourceState.CanFireWeapon(_localWeaponId, resources.Energy))
        {
            _insufficientEnergyHint = false;
            _insufficientEnergyHintTimer = 0f;
        }
        UpdateHud(resources);
        if (_touch != null && IsInstanceValid(_touch) && !_touch.IsQueuedForDeletion())
            _touch.SetWeaponInfo(_localWeaponId, _localSecondaryWeaponId);
    }

    private void UpdateHud(BattleResourceState resources)
    {
        _localResources = resources;
        if (_hud == null)
            return;

        var majorStage = (int)(_session?.MajorStage ?? 1u);
        var minorStage = _session != null && (_session.CurrentFloorLayout != null || _session.MinorStage > 0)
            ? (int)_session.MinorStage
            : (int)(_session?.CurrentRoomIndex ?? 0u) + 1;
        var wp = GameCatalog.GetWeapon(_localWeaponId);
        var wpLabel = wp.IsMelee ? $"{wp.DisplayName} [近战]" : wp.DisplayName;
        var loadoutText = $"{GameCatalog.GetCharacterName(_localCharacterId)} · {wpLabel}";
        _hud.SetModel(new GameHudModel(
            Health: resources.HealthResource,
            Mana: resources.EnergyResource,
            Shield: resources.ShieldResource,
            MajorStage: majorStage,
            MinorStage: Math.Clamp(minorStage, 1, 5),
            LoadoutText: loadoutText,
            InsufficientEnergyHint: _insufficientEnergyHint,
            Gold: _localGold,
            StageRoomName: CurrentMap.Name));
    }

    private void UpdateSkillHud(EntityState localPlayer)
    {
        var charInfo = GameCatalog.GetCharacter(localPlayer.ConfigId > 0 ? localPlayer.ConfigId : _localCharacterId);
        var defaultCd = GameCatalog.GetSkill(charInfo.SkillId).CooldownSec;
        var total = localPlayer.SkillCdTotal > 0f ? localPlayer.SkillCdTotal : defaultCd;
        var skillModel = new SkillHudModel(
            SkillName: $"{charInfo.SkillName} [Space]",
            CooldownRemaining: localPlayer.SkillCdRemaining,
            CooldownTotal: total,
            StatusFlags: localPlayer.StatusFlags);
        _lastSkillModel = skillModel;
        _hud?.SetSkillModel(skillModel);
        if (_touch != null && IsInstanceValid(_touch) && !_touch.IsQueuedForDeletion())
            _touch.SetSkillCooldown(skillModel);
    }

    private void RefreshBossHud()
    {
        if (_hud == null)
            return;

        if (_session == null)
        {
            _hud.SetBossModel(BossHudModel.Hidden);
            return;
        }

        _hud.SetBossModel(BossHudAggregator.Build(_session.Entities.Values));
    }

    private void UpdateEntityLinks(float dt)
    {
        if (_entityLinkOverlay == null || !IsInstanceValid(_entityLinkOverlay))
            return;

        if (_session == null || _session.Entities.Count == 0)
        {
            _entityLinkOverlay.ClearLinks();
            return;
        }

        var entries = EntityLinkResolver.Resolve(_session.Entities);
        if (entries.Count == 0)
        {
            _entityLinkOverlay.ClearLinks();
            return;
        }

        var segments = new List<(Vector2 Start, Vector2 End, EntityLinkVisualKind Kind)>(entries.Count);
        for (var i = 0; i < entries.Count; i++)
        {
            var entry = entries[i];
            var startPos = ResolveEntityVisualGodotPos(entry.SourceEntityId);
            var endPos = ResolveEntityVisualGodotPos(entry.TargetEntityId);
            if (startPos.HasValue && endPos.HasValue)
                segments.Add((startPos.Value, endPos.Value, entry.Kind));
        }

        _entityLinkOverlay.SetLinks(segments, dt);
    }

    private Vector2? ResolveEntityVisualGodotPos(uint entityId)
    {
        if (_entityViews.TryGetValue(entityId, out var view) && IsInstanceValid(view.Node))
            return view.Node.GlobalPosition;
        if (_session != null && _session.Entities.TryGetValue(entityId, out var ent))
            return CurrentMap.WorldToGodot(ent.PosX, ent.PosY);
        return null;
    }

    private void PushDungeonProgressToHud()
    {
        if (_hud == null || _session == null)
            return;

        var minimap = DungeonMinimapModel.FromFloorLayout(_session.CurrentFloorLayout);
        _hud.SetDungeonProgress(new DungeonProgressModel(
            RoomIndex: (int)_session.CurrentRoomIndex,
            TotalRooms: (int)_session.TotalRooms,
            CurrentMapId: _session.CurrentMapId,
            RoomName: CurrentMap.Name,
            DoorOpen: _session.DoorOpen,
            MapSequence: _session.MapSequence,
            Minimap: minimap.HasLayout ? minimap : null,
            RoomRole: (DungeonRoomRole)EffectiveRoomRole,
            DoorsMask: _session.CurrentDoorsMask));
    }

    private void ClearEntities()
    {
        _clearingEntities = true;
        try
        {
            ClearLocalInteractionHint();
            if (_localInput != null)
            {
                _localInput.CommandSampled -= OnLocalCommandSampled;
                _localInput.AutoAimCandidatesProvider = null;
                _localInput = null;
            }
            _localPlayerEntityId = 0;
            _localDowned = false;
            _localDownedRatio = 0f;
            _localReviveRatio = 0f;
            _localChargeRatio = 0f;
            _hud?.ClearDownedModel();
            _insufficientEnergyHint = false;
            _insufficientEnergyHintTimer = 0f;
            _reticleOverlay?.ClearTarget();
            _entityLinkOverlay?.ClearLinks();
            _localPredictor.Clear();
            _remoteInterpolators.Clear();
            _lastRemoteDownedPos.Clear();
            _recentEnemyDespawnPositions.Clear();
            _lastShooterShotClock.Clear();
            _projectileTrackers.Clear();

            if (IsInstanceValid(_camera))
                _camera.Target = null;

            foreach (var view in _entityViews.Values)
                ReleaseEntityView(view.Node);
            _entityViews.Clear();
            ClearNameTags();

            if (_vfx != null && IsInstanceValid(_vfx))
                _vfx.ClearTransientEffects();
            _decalLayer?.ClearDecals();
            _atmosphere?.ClearTransientState();
        }
        finally
        {
            _clearingEntities = false;
        }
    }

    public override void _ExitTree()
    {
        UnbindSession();
        _telemetryReporter?.Dispose();
        _telemetryReporter = null;
    }

    /// <summary>移动端自动瞄准锁定指示环（绘制于实体上方 Z=42）。</summary>
    private sealed partial class AutoAimReticleOverlay : Node2D
    {
        private bool _hasTarget;
        private Vector2 _targetPos;
        private AutoAimTargetKind _targetKind;
        private float _pulse;

        public override void _Ready()
        {
            ZIndex = 42;
            Visible = false;
        }

        public void SetTarget(Vector2 godotPos, AutoAimTargetKind kind, float dt)
        {
            _hasTarget = true;
            _targetPos = godotPos;
            _targetKind = kind;
            _pulse += dt * 6.0f;
            Visible = true;
            QueueRedraw();
        }

        public void ClearTarget()
        {
            if (!_hasTarget && !Visible)
                return;
            _hasTarget = false;
            Visible = false;
            QueueRedraw();
        }

        public override void _Draw()
        {
            if (!_hasTarget)
                return;

            var color = _targetKind switch
            {
                AutoAimTargetKind.Ally => new Color("4ade80"),
                AutoAimTargetKind.Destructible => new Color("fbbf24"),
                _ => new Color("f87171"),
            };
            var radius = 20f + 2.5f * MathF.Sin(_pulse);
            DrawArc(_targetPos, radius, 0f, Mathf.Tau, 28, new Color(color.R, color.G, color.B, 0.9f), 2.2f);
            for (var i = 0; i < 4; i++)
            {
                var angle = i * Mathf.Pi * 0.5f + _pulse * 0.25f;
                var dir = Vector2.FromAngle(angle);
                DrawLine(_targetPos + dir * (radius - 4f), _targetPos + dir * (radius + 5f), color, 2.2f);
            }
            if (_targetKind == AutoAimTargetKind.Ally)
            {
                var crossCenter = _targetPos + new Vector2(0f, -radius - 9f);
                var crossColor = new Color("dcfce7");
                DrawLine(crossCenter + new Vector2(-4f, 0f), crossCenter + new Vector2(4f, 0f), crossColor, 2.2f);
                DrawLine(crossCenter + new Vector2(0f, -4f), crossCenter + new Vector2(0f, 4f), crossColor, 2.2f);
            }
        }
    }

    /// <summary>
    /// 实体能量连线层（绘制于地面之上、实体层近旁 Z=14）：
    /// - 护盾图腾师→友军：翠绿流动能量线；
    /// - 冰火双子互连：红蓝双色交织共鸣线。
    /// 任一方销毁或解除连线立刻消失。
    /// </summary>
    private sealed partial class EntityLinkOverlay : Node2D
    {
        private readonly List<(Vector2 Start, Vector2 End, EntityLinkVisualKind Kind)> _links = new();
        private float _time;

        public override void _Ready()
        {
            ZIndex = 14;
            Visible = false;
        }

        public void SetLinks(List<(Vector2 Start, Vector2 End, EntityLinkVisualKind Kind)> segments, float dt)
        {
            _links.Clear();
            _links.AddRange(segments);
            _time += Math.Clamp(dt, 0f, 0.1f);
            Visible = _links.Count > 0;
            if (Visible)
                QueueRedraw();
        }

        public void ClearLinks()
        {
            if (_links.Count == 0 && !Visible)
                return;
            _links.Clear();
            Visible = false;
            QueueRedraw();
        }

        public override void _Draw()
        {
            if (_links.Count == 0)
                return;

            for (var i = 0; i < _links.Count; i++)
            {
                var (start, end, kind) = _links[i];
                if (!start.IsFinite() || !end.IsFinite() || start.DistanceSquaredTo(end) < 4f)
                    continue;

                if (kind == EntityLinkVisualKind.TwinResonanceLink)
                    DrawTwinResonanceLink(start, end);
                else
                    DrawTotemShieldLink(start, end);
            }
        }

        private void DrawTotemShieldLink(Vector2 start, Vector2 end)
        {
            var outer = new Color("10b981", 0.38f);
            var mid = new Color("34d399", 0.88f);
            var core = new Color("a7f3d0", 0.96f);

            DrawLine(start, end, outer, 8.0f);
            DrawLine(start, end, mid, 3.6f);
            DrawLine(start, end, core, 1.5f);

            // 从图腾师流向受保护友军的翠绿能量脉冲点
            for (var p = 0; p < 3; p++)
            {
                var frac = (_time * 1.15f + p / 3f) % 1f;
                var pt = start.Lerp(end, frac);
                DrawCircle(pt, 4.2f, mid);
                DrawCircle(pt, 2.0f, Colors.White);
            }

            DrawArc(start, 9f, 0f, Mathf.Tau, 16, mid, 1.8f);
            DrawArc(end, 11f, 0f, Mathf.Tau, 16, core, 2.0f);
        }

        private void DrawTwinResonanceLink(Vector2 start, Vector2 end)
        {
            var diff = end - start;
            var len = diff.Length();
            if (len < 4f)
                return;

            var dir = diff / len;
            var perp = new Vector2(-dir.Y, dir.X);
            var flame = new Color("fb923c");
            var frost = new Color("38bdf8");
            var pulse = 0.78f + 0.22f * MathF.Sin(_time * 8f);

            // 中央柔和双色光桥底带
            var midPt = start.Lerp(end, 0.5f);
            DrawLine(start, midPt, flame with { A = 0.42f * pulse }, 9.0f);
            DrawLine(midPt, end, frost with { A = 0.42f * pulse }, 9.0f);

            // 红蓝双色交织正弦共鸣波
            const int segs = 14;
            var prevFlame = start;
            var prevFrost = start;
            for (var s = 1; s <= segs; s++)
            {
                var frac = (float)s / segs;
                var env = MathF.Sin(frac * MathF.PI);
                var wave = MathF.Sin(frac * MathF.PI * 3.0f - _time * 7.5f) * 7.5f * env;
                var basePt = start.Lerp(end, frac);
                var ptFlame = basePt + perp * wave;
                var ptFrost = basePt - perp * wave;

                DrawLine(prevFlame, ptFlame, flame with { A = 0.94f }, 2.6f);
                DrawLine(prevFrost, ptFrost, frost with { A = 0.94f }, 2.6f);
                prevFlame = ptFlame;
                prevFrost = ptFrost;
            }

            // 中心冰火交汇共鸣星芒
            DrawCircle(midPt, 6.5f * pulse, flame with { A = 0.65f });
            DrawArc(midPt, 9.5f * pulse, 0f, Mathf.Tau, 18, frost with { A = 0.92f }, 2.0f);
            DrawCircle(midPt, 3.0f, Colors.White);
        }
    }
}
