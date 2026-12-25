#nullable enable
using System;
using System.Collections.Generic;
using SepCore.Definition;
using SepCore.Runtime.Network;

namespace SepCore.Battle;

/// <summary>
/// 战斗网络会话核心（纯 C#，可脱离 Godot 单元测试）。
/// 负责：
/// - 消费 RoomTransition (68) 并发送 RoomLoaded (69)；
/// - 30Hz 采样打包并发送 InputBatch (97)；
/// - 接收 Snapshot (96) / EntitySpawn (64) / EntityDespawn (65) / DamageEvent (66) /
///   DoorState (67) / ItemPicked (70) / PlayerLeft (71) / GameResult (72) / SkillEvent (73) /
///   MeleeEvent (74) / PickupRejected (76) / WaveWarning (77) / ComboEvent (78) / BeamEvent (79) /
///   TelegraphEvent (80) / TalentOffer (81) / TalentProgress (83)，并发送 TalentSelect (82)；
/// - 维护权威实体表、地牢房间进度、出口门状态与结算状态。
/// </summary>
public sealed class BattleSessionClient : IDisposable
{
    private readonly INetworkMessageClient _network;
    private readonly List<IDisposable> _subscriptions = new();
    private readonly Dictionary<uint, EntityState> _entities = new();
    private readonly Dictionary<ulong, SpawnAssignment> _spawns = new();
    private readonly InputBatchTracker _inputs = new();
    private bool _disposed;
    private bool _confirmedCurrentTransition;
    private uint _confirmedMapId;
    private uint _confirmedTransitionSeq;

    public ulong LocalUid => _network.Uid;
    public ulong DungeonSeed { get; private set; }
    public uint CurrentMapId { get; private set; }
    public uint CurrentRoomIndex { get; private set; }
    public uint TotalRooms { get; private set; }
    public uint MajorStage { get; private set; } = 1;
    public uint MinorStage { get; private set; } = 1;
    public uint TotalMinorStages { get; private set; } = 5;
    public uint CurrentNodeId { get; private set; }
    public uint CurrentDoorsMask { get; private set; }
    public uint CurrentEntryDir { get; private set; }
    public uint CurrentRoomRole { get; private set; }
    public uint CurrentTransitionSeq { get; private set; }
    public FloorLayout? CurrentFloorLayout { get; private set; }
    public bool IsTransitioningRoom { get; private set; }
    public bool DoorOpen { get; private set; }
    public IReadOnlyList<uint> MapSequence { get; private set; } = Array.Empty<uint>();
    public bool IsRoomLoaded => _confirmedCurrentTransition
        && CurrentMapId != 0
        && _confirmedMapId == CurrentMapId
        && _confirmedTransitionSeq == CurrentTransitionSeq;
    public uint LastSnapshotTick { get; private set; }
    public uint NextInputSeq => _inputs.NextSeq;
    public uint LastAckedInputSeq => _inputs.LastAckedSeq;
    public int PendingInputCount => _inputs.PendingCount;
    public IReadOnlyList<InputCmd> PendingInputs => _inputs.PendingInputs;
    public IReadOnlyDictionary<uint, EntityState> Entities => _entities;
    public IReadOnlyDictionary<ulong, SpawnAssignment> Spawns => _spawns;
    public GameResult? LastGameResult { get; private set; }
    public bool IsMatchFinished => LastGameResult != null;
    public NetworkTransportStats GetTransportStats() => _network.GetTransportStats();

    public event Action<RoomTransition>? RoomTransitionReceived;
    public event Action<FloorLayout>? FloorLayoutUpdated;
    public event Action<EntityState>? EntitySpawned;
    public event Action<EntityState>? EntityUpdated;
    public event Action<uint, ulong, DespawnReason>? EntityDespawned;
    public event Action<DamageEvent>? DamageEventReceived;
    public event Action<DoorStateValue>? DoorStateChanged;
    public event Action<ItemPicked>? ItemPickedReceived;
    public event Action<PickupRejected>? PickupRejectedReceived;
    public event Action<SkillEvent>? SkillEventReceived;
    public event Action<MeleeEvent>? MeleeEventReceived;
    public event Action<WaveWarning>? WaveWarningReceived;
    public event Action<ComboEvent>? ComboEventReceived;
    public event Action<BeamEvent>? BeamEventReceived;
    public event Action<TelegraphEvent>? TelegraphEventReceived;
    public event Action<TalentOffer>? TalentOfferReceived;
    public event Action<TalentProgress>? TalentProgressReceived;
    public event Action<ulong, LeftReason>? PlayerLeftReceived;
    public event Action<Snapshot>? SnapshotReceived;
    public event Action<GameResult>? GameResultReceived;
    public event Action<string>? SessionEnded;

    public BattleSessionClient(INetworkMessageClient network)
    {
        _network = network ?? throw new ArgumentNullException(nameof(network));
        _subscriptions.Add(_network.Subscribe<RoomTransition>(OnRoomTransition));
        _subscriptions.Add(_network.Subscribe<FloorLayout>(OnFloorLayout));
        _subscriptions.Add(_network.Subscribe<Snapshot>(OnSnapshot));
        _subscriptions.Add(_network.Subscribe<EntitySpawn>(OnEntitySpawn));
        _subscriptions.Add(_network.Subscribe<EntityDespawn>(OnEntityDespawn));
        _subscriptions.Add(_network.Subscribe<DamageEvent>(OnDamageEvent));
        _subscriptions.Add(_network.Subscribe<DoorState>(OnDoorState));
        _subscriptions.Add(_network.Subscribe<ItemPicked>(OnItemPicked));
        _subscriptions.Add(_network.Subscribe<PickupRejected>(OnPickupRejected));
        _subscriptions.Add(_network.Subscribe<SkillEvent>(OnSkillEvent));
        _subscriptions.Add(_network.Subscribe<MeleeEvent>(OnMeleeEvent));
        _subscriptions.Add(_network.Subscribe<WaveWarning>(OnWaveWarning));
        _subscriptions.Add(_network.Subscribe<ComboEvent>(OnComboEvent));
        _subscriptions.Add(_network.Subscribe<BeamEvent>(OnBeamEvent));
        _subscriptions.Add(_network.Subscribe<TelegraphEvent>(OnTelegraphEvent));
        _subscriptions.Add(_network.Subscribe<TalentOffer>(OnTalentOffer));
        _subscriptions.Add(_network.Subscribe<TalentProgress>(OnTalentProgress));
        _subscriptions.Add(_network.Subscribe<PlayerLeft>(OnPlayerLeft));
        _subscriptions.Add(_network.Subscribe<GameResult>(OnGameResult));
        _subscriptions.Add(_network.Subscribe<RoomStatePush>(OnRoomStatePush));
        _network.Disconnected += OnDisconnected;
    }

    /// <summary>启动战斗会话，并立刻回放切场景期间缓存的 GameStart / FloorLayout / RoomTransition / DoorState。</summary>
    public void Start(
        GameStart? gameStart,
        RoomTransition? pendingTransition,
        FloorLayout? pendingFloorLayout = null,
        DoorState? pendingDoorState = null)
    {
        _inputs.Reset();
        LastGameResult = null;
        DoorOpen = false;
        MajorStage = 1;
        MinorStage = 1;
        TotalMinorStages = 5;
        CurrentNodeId = 0;
        CurrentDoorsMask = 0;
        CurrentEntryDir = 0;
        CurrentRoomRole = 0;
        CurrentTransitionSeq = 0;
        CurrentFloorLayout = null;
        MapSequence = Array.Empty<uint>();
        TotalRooms = 0;
        _confirmedCurrentTransition = false;
        _confirmedMapId = 0;
        _confirmedTransitionSeq = 0;

        if (gameStart != null)
        {
            DungeonSeed = gameStart.Seed;
            var seq = new uint[gameStart.MapIds.Count];
            for (var i = 0; i < gameStart.MapIds.Count; i++)
                seq[i] = gameStart.MapIds[i];
            MapSequence = Array.AsReadOnly(seq);
            TotalRooms = (uint)seq.Length;
        }

        if (pendingFloorLayout != null)
            OnFloorLayout(pendingFloorLayout);

        if (pendingTransition != null)
            OnRoomTransition(pendingTransition);

        if (pendingDoorState != null)
            OnDoorState(pendingDoorState);
    }

    /// <summary>
    /// 客户端本地加载完指定 mapId（与 transitionSeq）后调用，发送 RoomLoaded (69)。
    /// 支持回溯到同 map_id 房间或不同节点复用同模板：按 (mapId, transitionSeq) 精确去重。
    /// </summary>
    public bool ConfirmRoomLoaded(uint mapId, uint transitionSeq = 0)
    {
        if (_disposed || mapId == 0 || mapId != CurrentMapId)
            return false;

        var effectiveSeq = transitionSeq > 0 ? transitionSeq : CurrentTransitionSeq;
        if (effectiveSeq != CurrentTransitionSeq)
            return false;
        if (_confirmedCurrentTransition && _confirmedMapId == mapId && _confirmedTransitionSeq == effectiveSeq)
            return false;
        if (_network.State != NetworkState.Connected)
            return false;

        _confirmedCurrentTransition = true;
        _confirmedMapId = mapId;
        _confirmedTransitionSeq = effectiveSeq;
        _network.Send(new RoomLoaded { MapId = mapId, TransitionSeq = effectiveSeq });
        return true;
    }

    /// <summary>在 30Hz 固定步长上记录一条输入并发送包含全部未确认输入的 InputBatch (97)。</summary>
    public InputCmd? SampleAndSendInput(float worldMoveX, float worldMoveY, float worldAimDeg, uint buttons)
    {
        if (_disposed || !IsRoomLoaded || IsMatchFinished || _network.State != NetworkState.Connected)
            return null;

        var cmd = _inputs.Record(worldMoveX, worldMoveY, worldAimDeg, buttons);
        var batch = _inputs.BuildBatch();
        if (batch != null)
            _network.Send(batch);
        return cmd;
    }

    /// <summary>向服务端提交三选一局内天赋选择（MSG_TALENT_SELECT = 82）。</summary>
    public bool SendTalentSelect(uint offerSeq, uint talentId)
    {
        if (_disposed || offerSeq == 0u || talentId == 0u || IsMatchFinished || _network.State != NetworkState.Connected)
            return false;

        _network.Send(new TalentSelect
        {
            OfferSeq = offerSeq,
            TalentId = talentId,
        });
        return true;
    }

    private void OnRoomTransition(RoomTransition transition)
    {
        if (_disposed) return;

        // 清理旧房间实体
        if (_entities.Count > 0)
        {
            IsTransitioningRoom = true;
            try
            {
                var oldIds = new List<(uint Id, ulong Uid)>(_entities.Count);
                foreach (var kv in _entities)
                    oldIds.Add((kv.Key, kv.Value.PlayerUid));
                _entities.Clear();
                foreach (var (id, uid) in oldIds)
                    EntityDespawned?.Invoke(id, uid, DespawnReason.DespawnRoomCleanup);
            }
            finally
            {
                IsTransitioningRoom = false;
            }
        }

        CurrentMapId = transition.MapId;
        CurrentRoomIndex = transition.RoomIndex;
        if (transition.TotalRooms > 0)
            TotalRooms = transition.TotalRooms;
        else if (TotalRooms == 0 && MapSequence.Count > 0)
            TotalRooms = (uint)MapSequence.Count;

        if (transition.MajorStage > 0)
            MajorStage = transition.MajorStage;
        if (transition.MinorStage > 0)
            MinorStage = transition.MinorStage;

        CurrentNodeId = transition.NodeId;
        CurrentDoorsMask = transition.DoorsMask;
        CurrentEntryDir = transition.EntryDir;
        CurrentRoomRole = transition.RoomRole;
        CurrentTransitionSeq = transition.TransitionSeq;

        if (CurrentFloorLayout != null && transition.NodeId > 0)
        {
            CurrentFloorLayout.CurrentNodeId = transition.NodeId;
            foreach (var node in CurrentFloorLayout.Nodes)
            {
                if (node.NodeId == transition.NodeId)
                {
                    node.Visited = true;
                    break;
                }
            }
        }

        DoorOpen = false;
        _confirmedCurrentTransition = false;
        _confirmedMapId = 0;
        _confirmedTransitionSeq = 0;
        LastSnapshotTick = 0;
        _inputs.ClearPending();
        _spawns.Clear();
        foreach (var spawn in transition.Spawns)
            _spawns[spawn.Uid] = spawn.Clone();

        RoomTransitionReceived?.Invoke(transition.Clone());
    }

    private void OnFloorLayout(FloorLayout layout)
    {
        if (_disposed) return;

        var clone = layout.Clone();
        CurrentFloorLayout = clone;
        if (clone.MajorStage > 0)
            MajorStage = clone.MajorStage;
        if (clone.MinorStage > 0)
            MinorStage = clone.MinorStage;
        if (clone.TotalMinorStages > 0)
            TotalMinorStages = clone.TotalMinorStages;
        if (clone.CurrentNodeId > 0)
            CurrentNodeId = clone.CurrentNodeId;
        if (clone.Nodes.Count > 0)
        {
            var seq = new uint[clone.Nodes.Count];
            for (var i = 0; i < clone.Nodes.Count; i++)
                seq[i] = clone.Nodes[i].MapId;
            MapSequence = Array.AsReadOnly(seq);
            TotalRooms = (uint)clone.Nodes.Count;
        }

        FloorLayoutUpdated?.Invoke(clone.Clone());
    }

    private void OnSnapshot(Snapshot snapshot)
    {
        if (_disposed) return;

        // 忽略乱序旧快照（仅当已收到过当前房间的快照时校验）
        if (LastSnapshotTick > 0 && snapshot.Tick < LastSnapshotTick)
            return;

        LastSnapshotTick = snapshot.Tick;
        _inputs.Acknowledge(snapshot.LastInputSeq);

        var seen = new HashSet<uint>(snapshot.Entities.Count);
        foreach (var entity in snapshot.Entities)
        {
            if (entity.EntityId == 0)
                continue;

            seen.Add(entity.EntityId);
            var clone = entity.Clone();
            if (_entities.ContainsKey(entity.EntityId))
            {
                _entities[entity.EntityId] = clone;
                EntityUpdated?.Invoke(clone);
            }
            else
            {
                // 兜底生成（Docs/protocol.md §7.3）
                _entities[entity.EntityId] = clone;
                EntitySpawned?.Invoke(clone);
            }
        }

        // 快照中消失的实体一律移除
        List<(uint Id, ulong Uid)>? removed = null;
        foreach (var kv in _entities)
        {
            if (!seen.Contains(kv.Key))
            {
                removed ??= new List<(uint, ulong)>();
                removed.Add((kv.Key, kv.Value.PlayerUid));
            }
        }

        if (removed != null)
        {
            foreach (var (id, uid) in removed)
            {
                _entities.Remove(id);
                EntityDespawned?.Invoke(id, uid, DespawnReason.DespawnKilled);
            }
        }

        SnapshotReceived?.Invoke(snapshot);
    }

    private void OnEntitySpawn(EntitySpawn spawn)
    {
        if (_disposed) return;

        foreach (var entity in spawn.Entities)
        {
            if (entity.EntityId == 0)
                continue;

            var clone = entity.Clone();
            if (_entities.ContainsKey(entity.EntityId))
            {
                _entities[entity.EntityId] = clone;
                EntityUpdated?.Invoke(clone);
            }
            else
            {
                _entities[entity.EntityId] = clone;
                EntitySpawned?.Invoke(clone);
            }
        }
    }

    private void OnEntityDespawn(EntityDespawn despawn)
    {
        if (_disposed) return;

        foreach (var id in despawn.EntityIds)
        {
            if (_entities.Remove(id, out var existing))
                EntityDespawned?.Invoke(id, existing.PlayerUid, despawn.Reason);
        }
    }

    private void OnDamageEvent(DamageEvent damage)
    {
        if (_disposed) return;
        DamageEventReceived?.Invoke(damage.Clone());
    }

    private void OnDoorState(DoorState door)
    {
        if (_disposed) return;
        DoorOpen = door.State == DoorStateValue.DoorOpen;
        DoorStateChanged?.Invoke(door.State);
    }

    private void OnItemPicked(ItemPicked picked)
    {
        if (_disposed) return;
        ItemPickedReceived?.Invoke(picked.Clone());
    }

    private void OnPickupRejected(PickupRejected rejected)
    {
        if (_disposed) return;
        PickupRejectedReceived?.Invoke(rejected.Clone());
    }

    private void OnSkillEvent(SkillEvent skill)
    {
        if (_disposed) return;
        SkillEventReceived?.Invoke(skill.Clone());
    }

    private void OnMeleeEvent(MeleeEvent melee)
    {
        if (_disposed) return;
        MeleeEventReceived?.Invoke(melee.Clone());
    }

    private void OnWaveWarning(WaveWarning warning)
    {
        if (_disposed) return;
        WaveWarningReceived?.Invoke(warning.Clone());
    }

    private void OnComboEvent(ComboEvent combo)
    {
        if (_disposed) return;
        ComboEventReceived?.Invoke(combo.Clone());
    }

    private void OnBeamEvent(BeamEvent beam)
    {
        if (_disposed) return;
        BeamEventReceived?.Invoke(beam.Clone());
    }

    private void OnTelegraphEvent(TelegraphEvent telegraph)
    {
        if (_disposed) return;
        TelegraphEventReceived?.Invoke(telegraph.Clone());
    }

    private void OnTalentOffer(TalentOffer offer)
    {
        if (_disposed) return;
        TalentOfferReceived?.Invoke(offer.Clone());
    }

    private void OnTalentProgress(TalentProgress progress)
    {
        if (_disposed) return;
        TalentProgressReceived?.Invoke(progress.Clone());
    }

    private void OnPlayerLeft(PlayerLeft left)
    {
        if (_disposed) return;

        _spawns.Remove(left.Uid);

        List<uint>? toRemove = null;
        foreach (var kv in _entities)
        {
            if (kv.Value.Type == EntityType.EntityPlayer && kv.Value.PlayerUid == left.Uid)
            {
                toRemove ??= new List<uint>();
                toRemove.Add(kv.Key);
            }
        }

        if (toRemove != null)
        {
            foreach (var id in toRemove)
            {
                _entities.Remove(id);
                EntityDespawned?.Invoke(id, left.Uid, DespawnReason.DespawnRoomCleanup);
            }
        }

        PlayerLeftReceived?.Invoke(left.Uid, left.Reason);
    }

    private void OnGameResult(GameResult result)
    {
        if (_disposed) return;
        var clone = result.Clone();
        LastGameResult = clone;
        GameResultReceived?.Invoke(clone);
    }

    private void OnRoomStatePush(RoomStatePush push)
    {
        if (_disposed) return;
        if (push.State == RoomSessionState.RoomClosed && !IsMatchFinished)
            SessionEnded?.Invoke("房间已关闭");
    }

    private void OnDisconnected(string reason)
    {
        if (_disposed) return;
        SessionEnded?.Invoke("连接已断开：" + reason);
    }

    public void Dispose()
    {
        if (_disposed) return;
        _disposed = true;
        foreach (var sub in _subscriptions)
            sub.Dispose();
        _subscriptions.Clear();
        _network.Disconnected -= OnDisconnected;
    }
}
