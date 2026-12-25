#nullable enable
using System;
using System.Collections.Generic;
using Google.Protobuf;
using SepCore.Battle;
using SepCore.Definition;
using SepCore.Runtime.Network;
using SepCore.UI.Battle;
using Xunit;

namespace SepCore.Tests;

[Collection("GameCatalog")]
public sealed class D1CoopDepthTests
{
    private static BattleMapDefinition Map1 => BattleMapCatalog.Get(1);

    // ---------------------------------------------------------------- Proto v16 序列化与路由

    [Fact]
    public void ProtoV16_WaveWarningComboEventMeleeAndDownedEntity_RoundTrip()
    {
        Assert.Equal(19u, NetworkClient.ProtoVersion);
        Assert.Equal(77, (int)MsgId.MsgWaveWarning);
        Assert.Equal(78, (int)MsgId.MsgComboEvent);
        Assert.Equal(MsgId.MsgWaveWarning, EnvelopeCodec.MsgIdFor<WaveWarning>());
        Assert.Equal(MsgId.MsgComboEvent, EnvelopeCodec.MsgIdFor<ComboEvent>());

        var warning = new WaveWarning
        {
            WaveIndex = 2,
            TotalWaves = 2,
            DelaySec = 1.2f,
            Points =
            {
                new WaveSpawnPoint { PosX = 8.5f, PosY = 10.0f, IsElite = false },
                new WaveSpawnPoint { PosX = 14.0f, PosY = 12.5f, IsElite = true },
            },
        };
        var decodedWarning = Assert.IsType<WaveWarning>(
            EnvelopeCodec.Extract(EnvelopeCodec.Decode(EnvelopeCodec.Encode(MsgId.MsgWaveWarning, warning))));
        Assert.Equal(2u, decodedWarning.WaveIndex);
        Assert.Equal(2u, decodedWarning.TotalWaves);
        Assert.Equal(1.2f, decodedWarning.DelaySec, 3);
        Assert.Equal(2, decodedWarning.Points.Count);
        Assert.False(decodedWarning.Points[0].IsElite);
        Assert.True(decodedWarning.Points[1].IsElite);
        Assert.Equal(14.0f, decodedWarning.Points[1].PosX, 3);

        var combo = new ComboEvent
        {
            Kind = ComboEventKind.ComboFlamePrismStorm,
            PosX = 11.2f,
            PosY = 9.4f,
            Radius = 3.5f,
            ActorId = 10,
            TargetId = 20,
        };
        var decodedCombo = Assert.IsType<ComboEvent>(
            EnvelopeCodec.Extract(EnvelopeCodec.Decode(EnvelopeCodec.Encode(MsgId.MsgComboEvent, combo))));
        Assert.Equal(ComboEventKind.ComboFlamePrismStorm, decodedCombo.Kind);
        Assert.Equal(11.2f, decodedCombo.PosX, 3);
        Assert.Equal(9.4f, decodedCombo.PosY, 3);
        Assert.Equal(3.5f, decodedCombo.Radius, 3);
        Assert.Equal(10u, decodedCombo.ActorId);
        Assert.Equal(20u, decodedCombo.TargetId);

        var melee = new MeleeEvent
        {
            AttackerId = 1,
            WeaponId = 11,
            AttackStyle = MeleeAttackStyle.MeleeStyleSlash,
            EnhanceFlags = (uint)(ProjectileEnhanceFlag.EnhanceFlagFlame | ProjectileEnhanceFlag.EnhanceFlagThunder),
        };
        var decodedMelee = Assert.IsType<MeleeEvent>(
            EnvelopeCodec.Extract(EnvelopeCodec.Decode(EnvelopeCodec.Encode(MsgId.MsgMeleeEvent, melee))));
        Assert.Equal(5u, decodedMelee.EnhanceFlags);

        var snapshot = new Snapshot
        {
            Tick = 777,
            Entities =
            {
                new EntityState
                {
                    EntityId = 2,
                    Type = EntityType.EntityPlayer,
                    PlayerUid = 1002,
                    Hp = 0,
                    MaxHp = 120,
                    State = EntityAnimState.AnimDowned,
                    DownedRatio = 0.65f,
                    ReviveRatio = 0.40f,
                },
                new EntityState
                {
                    EntityId = 99,
                    Type = EntityType.EntityProjectile,
                    ConfigId = 8,
                    ProjectileEnhance = ProjectileEnhanceKind.ProjEnhanceArcane,
                    EnhanceFlags = (uint)(ProjectileEnhanceFlag.EnhanceFlagFlame
                        | ProjectileEnhanceFlag.EnhanceFlagArcane
                        | ProjectileEnhanceFlag.EnhanceFlagFlameArcane),
                },
            },
        };
        var decodedSnap = Assert.IsType<Snapshot>(
            EnvelopeCodec.Extract(EnvelopeCodec.Decode(EnvelopeCodec.Encode(MsgId.MsgSnapshot, snapshot))));
        Assert.Equal(EntityAnimState.AnimDowned, decodedSnap.Entities[0].State);
        Assert.Equal(0, decodedSnap.Entities[0].Hp);
        Assert.Equal(0.65f, decodedSnap.Entities[0].DownedRatio, 3);
        Assert.Equal(0.40f, decodedSnap.Entities[0].ReviveRatio, 3);
        Assert.Equal(19u, decodedSnap.Entities[1].EnhanceFlags);
    }

    [Fact]
    public void BattleSessionClient_DispatchesWaveWarningAndComboEvents()
    {
        var net = new StubNetwork();
        using var session = new BattleSessionClient(net);

        WaveWarning? receivedWarning = null;
        ComboEvent? receivedCombo = null;
        session.WaveWarningReceived += w => receivedWarning = w;
        session.ComboEventReceived += c => receivedCombo = c;

        net.Push(new WaveWarning
        {
            WaveIndex = 2,
            TotalWaves = 2,
            DelaySec = 1.2f,
            Points = { new WaveSpawnPoint { PosX = 6f, PosY = 8f, IsElite = true } },
        });
        net.Push(new ComboEvent
        {
            Kind = ComboEventKind.ComboTeamRevive,
            PosX = 5f,
            PosY = 7f,
            Radius = 2.0f,
            ActorId = 1,
            TargetId = 2,
        });

        Assert.NotNull(receivedWarning);
        Assert.Equal(2u, receivedWarning!.WaveIndex);
        Assert.Single(receivedWarning.Points);
        Assert.True(receivedWarning.Points[0].IsElite);

        Assert.NotNull(receivedCombo);
        Assert.Equal(ComboEventKind.ComboTeamRevive, receivedCombo!.Kind);
        Assert.Equal(2u, receivedCombo.TargetId);
    }

    // ---------------------------------------------------------------- LocalPlayerPredictor 倒地 0.35× 移速

    [Fact]
    public void Predictor_DownedMode_ScalesMoveSpeedBy035AndMatchesServerWithoutReconciliation()
    {
        Assert.Equal(0.35f, LocalPlayerPredictor.DownedMoveSpeedMultiplier, 4);

        var predictor = new LocalPlayerPredictor();
        var tracker = new InputBatchTracker();
        var spawn = new BattleVec2(5f, 12f);
        predictor.Reset(spawn, facingDegrees: 0f, alive: true, downed: true);

        Assert.True(predictor.Alive);
        Assert.True(predictor.Downed);
        Assert.Equal(predictor.MoveSpeedTiles * 0.35f, predictor.EffectiveMoveSpeedTiles, 4);

        var serverPos = spawn;
        for (var i = 0; i < 6; i++)
        {
            var cmd = tracker.Record(1f, 0f, 0f, 0u);
            predictor.ApplyLocalInput(cmd, Map1);
            if (i < 4)
            {
                serverPos = LocalPlayerPredictor.StepMove(
                    serverPos, cmd.MoveX, cmd.MoveY,
                    predictor.MoveSpeedTiles * 0.35f,
                    predictor.Config.StepSeconds,
                    predictor.Config.PlayerRadius,
                    Map1, out _);
            }
        }

        var expectedTotalDist = 6f * (predictor.MoveSpeedTiles * 0.35f) * predictor.Config.StepSeconds;
        Assert.Equal(spawn.X + expectedTotalDist, predictor.PredictedPosition.X, 4);

        // 服务端确认 seq=4，剩余 2 条输入按 0.35× 重放，误差应为 0 且不触发回滚校正
        tracker.Acknowledge(4u);
        var result = predictor.Reconcile(
            serverPos,
            authFacingDegrees: 0f,
            authMoving: true,
            authAlive: true,
            lastInputSeq: 4u,
            unackedInputs: tracker.PendingInputs,
            map: Map1,
            authDowned: true);

        Assert.False(result.Reconciled);
        Assert.True(result.PositionError < 1e-4f);
        Assert.True(predictor.Downed);
        Assert.Equal(spawn.X + expectedTotalDist, predictor.PredictedPosition.X, 4);
    }

    [Fact]
    public void Predictor_TransitionBetweenStandingDownedAndRevived_ReplaysAtAuthoritativeSpeed()
    {
        var predictor = new LocalPlayerPredictor();
        var tracker = new InputBatchTracker();
        var spawn = new BattleVec2(5f, 12f);
        predictor.Reset(spawn, facingDegrees: 0f, alive: true, downed: false);

        // 正常站立移动 2 步
        var c1 = tracker.Record(1f, 0f, 0f, 0u);
        predictor.ApplyLocalInput(c1, Map1);
        var c2 = tracker.Record(1f, 0f, 0f, 0u);
        predictor.ApplyLocalInput(c2, Map1);
        Assert.False(predictor.Downed);

        // 服务端在 seq=1 时判定倒地并回滚重放 seq=2：重放必须使用 0.35× 移速
        var authAfterC1 = new BattleVec2(spawn.X + predictor.MoveSpeedTiles * predictor.Config.StepSeconds, spawn.Y);
        tracker.Acknowledge(1u);
        // 触发回滚：人为给出小偏差（0.2u），验证重放 c2 用的是 0.35× 步长
        var authSlightlyShifted = new BattleVec2(authAfterC1.X - 0.2f, spawn.Y);
        var resDowned = predictor.Reconcile(
            authSlightlyShifted, 0f, true, authAlive: true, 1u, tracker.PendingInputs, Map1, authDowned: true);

        Assert.True(predictor.Downed);
        Assert.True(resDowned.Reconciled);
        Assert.Equal(1, resDowned.ReplayedInputs);
        var downedStep = predictor.MoveSpeedTiles * 0.35f * predictor.Config.StepSeconds;
        Assert.Equal(authSlightlyShifted.X + downedStep, predictor.PredictedPosition.X, 4);

        // 被队友拉起后（authDowned: false）恢复 1.0× 移速预测
        tracker.Acknowledge(2u);
        var revivePos = predictor.PredictedPosition;
        var resRevived = predictor.Reconcile(
            revivePos, 0f, false, authAlive: true, 2u, tracker.PendingInputs, Map1, authDowned: false);
        Assert.False(predictor.Downed);
        Assert.Equal(predictor.MoveSpeedTiles, predictor.EffectiveMoveSpeedTiles, 4);

        var c3 = tracker.Record(1f, 0f, 0f, 0u);
        predictor.ApplyLocalInput(c3, Map1);
        var standStep = predictor.MoveSpeedTiles * predictor.Config.StepSeconds;
        Assert.Equal(revivePos.X + standStep, predictor.PredictedPosition.X, 4);
    }

    [Fact]
    public void Predictor_StationaryDownedWithZeroAnchorError_ReplaysInFlightInputsAt035Speed()
    {
        var predictor = new LocalPlayerPredictor();
        var tracker = new InputBatchTracker();
        var spawn = new BattleVec2(5f, 12f);
        predictor.Reset(spawn, facingDegrees: 0f, alive: true, downed: false);

        // seq=1 静止（锚点位于 spawn），随后快照未到达前本地已有 2 条按 1.0× 预测的在途移动输入
        var c1 = tracker.Record(0f, 0f, 0f, 0u);
        predictor.ApplyLocalInput(c1, Map1);
        var c2 = tracker.Record(1f, 0f, 0f, 0u);
        predictor.ApplyLocalInput(c2, Map1);
        var c3 = tracker.Record(1f, 0f, 0f, 0u);
        predictor.ApplyLocalInput(c3, Map1);

        var standStep = predictor.MoveSpeedTiles * predictor.Config.StepSeconds;
        var preReconcileRenderX = predictor.RenderPosition.X;
        Assert.Equal(spawn.X + 2f * standStep, predictor.PredictedPosition.X, 4);

        // 服务端在 seq=1 处权威位置与预测完全一致（锚点零误差），但状态切换为倒地（0.35×）
        tracker.Acknowledge(1u);
        var res = predictor.Reconcile(
            spawn,
            authFacingDegrees: 0f,
            authMoving: false,
            authAlive: true,
            lastInputSeq: 1u,
            unackedInputs: tracker.PendingInputs,
            map: Map1,
            authDowned: true);

        var downedStep = predictor.MoveSpeedTiles * 0.35f * predictor.Config.StepSeconds;
        var expectedReplayedX = spawn.X + 2f * downedStep;

        Assert.True(predictor.Downed);
        Assert.True(res.PositionError < 1e-4f);
        Assert.True(res.Reconciled);
        Assert.False(res.HardSnapped);
        Assert.Equal(2, res.ReplayedInputs);
        Assert.Equal(expectedReplayedX, predictor.PredictedPosition.X, 4);
        // 视觉渲染位置保持连续无跳变，随后由 VisualErrorOffset 平滑收敛
        Assert.Equal(preReconcileRenderX, predictor.RenderPosition.X, 4);

        // 下一帧服务端确认 seq=3 且仍在倒地态：重放后的历史已精确对齐，零误差且不再回滚
        tracker.Acknowledge(3u);
        var followUp = predictor.Reconcile(
            new BattleVec2(expectedReplayedX, spawn.Y),
            authFacingDegrees: 0f,
            authMoving: true,
            authAlive: true,
            lastInputSeq: 3u,
            unackedInputs: tracker.PendingInputs,
            map: Map1,
            authDowned: true);

        Assert.False(followUp.Reconciled);
        Assert.True(followUp.PositionError < 1e-4f);
        Assert.Equal(expectedReplayedX, predictor.PredictedPosition.X, 4);
    }

    [Fact]
    public void Predictor_SpeedChangeOrReviveWithZeroAnchorError_ReplaysInFlightInputsAndKeepsDisabledConsistent()
    {
        var predictor = new LocalPlayerPredictor();
        var tracker = new InputBatchTracker();
        var spawn = new BattleVec2(5f, 12f);
        predictor.Reset(spawn, facingDegrees: 0f, alive: true, downed: false);

        var baseSpeed = predictor.MoveSpeedTiles;
        var stepSec = predictor.Config.StepSeconds;

        // 1) 移速动态变化（如 ShadowBoost 1.20×）且锚点零误差：必须按新移速重放在途 2 条输入
        var c1 = tracker.Record(1f, 0f, 0f, 0u);
        predictor.ApplyLocalInput(c1, Map1);
        var authAtC1 = new BattleVec2(spawn.X + baseSpeed * stepSec, spawn.Y);
        var c2 = tracker.Record(1f, 0f, 0f, 0u);
        predictor.ApplyLocalInput(c2, Map1);
        var c3 = tracker.Record(1f, 0f, 0f, 0u);
        predictor.ApplyLocalInput(c3, Map1);

        var boostedSpeed = baseSpeed * GameCatalog.ShadowBoostMoveMultiplier;
        predictor.SetMoveSpeed(boostedSpeed);
        tracker.Acknowledge(1u);
        var boostRes = predictor.Reconcile(
            authAtC1, 0f, true, authAlive: true, 1u, tracker.PendingInputs, Map1, authDowned: false);

        var expectedBoostedX = authAtC1.X + 2f * boostedSpeed * stepSec;
        Assert.True(boostRes.PositionError < 1e-4f);
        Assert.True(boostRes.Reconciled);
        Assert.Equal(2, boostRes.ReplayedInputs);
        Assert.Equal(expectedBoostedX, predictor.PredictedPosition.X, 4);

        // 2) 倒地→站立拉起且锚点零误差：按 1.0× 重放在途 2 条爬行预测输入
        var revivePredictor = new LocalPlayerPredictor();
        var reviveTracker = new InputBatchTracker();
        revivePredictor.Reset(spawn, facingDegrees: 0f, alive: true, downed: true);
        var r1 = reviveTracker.Record(0f, 0f, 0f, 0u);
        revivePredictor.ApplyLocalInput(r1, Map1);
        var r2 = reviveTracker.Record(1f, 0f, 0f, 0u);
        revivePredictor.ApplyLocalInput(r2, Map1);
        var r3 = reviveTracker.Record(1f, 0f, 0f, 0u);
        revivePredictor.ApplyLocalInput(r3, Map1);

        reviveTracker.Acknowledge(1u);
        var reviveRes = revivePredictor.Reconcile(
            spawn, 0f, false, authAlive: true, 1u, reviveTracker.PendingInputs, Map1, authDowned: false);

        Assert.False(revivePredictor.Downed);
        Assert.True(reviveRes.PositionError < 1e-4f);
        Assert.True(reviveRes.Reconciled);
        Assert.Equal(2, reviveRes.ReplayedInputs);
        Assert.Equal(spawn.X + 2f * revivePredictor.MoveSpeedTiles * stepSec, revivePredictor.PredictedPosition.X, 4);

        // 3) 预测关闭分支：无需外部 SetDowned，Reconcile 仍原子同步 Downed 与 EffectiveMoveSpeedTiles
        var disabledPredictor = new LocalPlayerPredictor { Enabled = false };
        disabledPredictor.Reset(spawn, facingDegrees: 0f, alive: true, downed: false);
        var disDowned = disabledPredictor.Reconcile(
            new BattleVec2(6f, 12f), 0f, true, authAlive: true, 1u, Array.Empty<InputCmd>(), Map1, authDowned: true);
        Assert.False(disDowned.Reconciled);
        Assert.True(disabledPredictor.Downed);
        Assert.Equal(disabledPredictor.MoveSpeedTiles * 0.35f, disabledPredictor.EffectiveMoveSpeedTiles, 4);
        Assert.Equal(6f, disabledPredictor.PredictedPosition.X, 4);

        var disRevived = disabledPredictor.Reconcile(
            new BattleVec2(7f, 12f), 0f, true, authAlive: true, 2u, Array.Empty<InputCmd>(), Map1, authDowned: false);
        Assert.False(disRevived.Reconciled);
        Assert.False(disabledPredictor.Downed);
        Assert.Equal(disabledPredictor.MoveSpeedTiles, disabledPredictor.EffectiveMoveSpeedTiles, 4);
    }

    // ---------------------------------------------------------------- P1-7 玩家枪口直发子弹 vs 衍生弹道过滤

    [Theory]
    [InlineData(true, 0u, ProjectileEnhanceKind.ProjEnhanceNone, true)]
    [InlineData(false, 0u, ProjectileEnhanceKind.ProjEnhanceNone, false)]
    [InlineData(true, (uint)ProjectileEnhanceFlag.EnhanceFlagArcane, ProjectileEnhanceKind.ProjEnhanceArcane, false)]
    [InlineData(true, (uint)(ProjectileEnhanceFlag.EnhanceFlagFlame | ProjectileEnhanceFlag.EnhanceFlagArcane | ProjectileEnhanceFlag.EnhanceFlagFlameArcane), ProjectileEnhanceKind.ProjEnhanceArcane, false)]
    [InlineData(true, (uint)ProjectileEnhanceFlag.EnhanceFlagDeflected, ProjectileEnhanceKind.ProjEnhanceDeflected, false)]
    [InlineData(true, (uint)ProjectileEnhanceFlag.EnhanceFlagFlame, ProjectileEnhanceKind.ProjEnhanceFlame, false)]
    [InlineData(true, (uint)ProjectileEnhanceFlag.EnhanceFlagThunder, ProjectileEnhanceKind.ProjEnhanceThunder, false)]
    [InlineData(true, (uint)(ProjectileEnhanceFlag.EnhanceFlagFlame | ProjectileEnhanceFlag.EnhanceFlagThunder), ProjectileEnhanceKind.ProjEnhanceThunder, false)]
    [InlineData(true, (uint)ProjectileEnhanceFlag.EnhanceFlagFlame, ProjectileEnhanceKind.ProjEnhanceNone, false)]
    [InlineData(true, 0u, ProjectileEnhanceKind.ProjEnhanceDeflected, false)]
    public void IsDirectPlayerWeaponShot_AllowsPlainPlayerShotsAndFiltersDerivedProjectiles(
        bool isPlayerWeapon,
        uint enhanceFlags,
        ProjectileEnhanceKind enhanceKind,
        bool expected)
    {
        Assert.Equal(expected, BattleWorld.IsDirectPlayerWeaponShot(isPlayerWeapon, enhanceFlags, enhanceKind));
    }

    // ---------------------------------------------------------------- 倒地态存活/在场判定

    [Fact]
    public void IsEntityAlive_TreatsDownedPlayerWithZeroHpAsInPlay_AndDeadOrZeroHpEnemyAsDead()
    {
        var downedPlayer = new EntityState
        {
            EntityId = 1,
            Type = EntityType.EntityPlayer,
            Hp = 0,
            MaxHp = 120,
            State = EntityAnimState.AnimDowned,
            DownedRatio = 0.8f,
        };
        Assert.True(BattleWorld.IsEntityAlive(downedPlayer));

        var deadPlayer = new EntityState
        {
            EntityId = 2,
            Type = EntityType.EntityPlayer,
            Hp = 0,
            MaxHp = 120,
            State = EntityAnimState.AnimDead,
        };
        Assert.False(BattleWorld.IsEntityAlive(deadPlayer));

        var standingZeroHpPlayer = new EntityState
        {
            EntityId = 3,
            Type = EntityType.EntityPlayer,
            Hp = 0,
            MaxHp = 120,
            State = EntityAnimState.AnimIdle,
        };
        Assert.False(BattleWorld.IsEntityAlive(standingZeroHpPlayer));

        var deadEnemy = new EntityState
        {
            EntityId = 4,
            Type = EntityType.EntityEnemy,
            Hp = 0,
            MaxHp = 60,
            State = EntityAnimState.AnimIdle,
        };
        Assert.False(BattleWorld.IsEntityAlive(deadEnemy));
    }

    [Fact]
    public void GroundPromptTracker_ClearsPromptsWhenLocalPlayerIsDowned()
    {
        LubanTestBootstrap.ReloadFromExportedTres();
        var tracker = new GroundPromptTracker();
        var entities = new[]
        {
            new EntityState
            {
                EntityId = 50,
                Type = EntityType.EntityPickup,
                ConfigId = GameCatalog.PickupConfigSmallHealth,
                PosX = 5.2f,
                PosY = 5.0f,
                State = EntityAnimState.AnimIdle,
            },
        };

        var standing = tracker.Update(entities, new BattleVec2(5.0f, 5.0f), maxRadiusTiles: 1.5f, localAlive: true);
        Assert.True(standing.Changed);
        Assert.Equal(50u, tracker.ActiveEntityId);

        // 倒地后传入 localAlive=false，立即隐藏交互气泡
        var downed = tracker.Update(entities, new BattleVec2(5.0f, 5.0f), maxRadiusTiles: 1.5f, localAlive: false);
        Assert.True(downed.Changed);
        Assert.Equal(50u, downed.HideEntityId);
        Assert.Null(downed.ShowPrompt);
        Assert.Equal(0u, tracker.ActiveEntityId);
    }

    // ---------------------------------------------------------------- 位掩码视觉分类与协同场域判定

    [Theory]
    [InlineData(ProjectileEnhanceKind.ProjEnhanceNone, 0u, ProjectileVisualStyle.None)]
    [InlineData(ProjectileEnhanceKind.ProjEnhanceFlame, 0u, ProjectileVisualStyle.Flame)]
    [InlineData(ProjectileEnhanceKind.ProjEnhanceArcane, 0u, ProjectileVisualStyle.Arcane)]
    [InlineData(ProjectileEnhanceKind.ProjEnhanceThunder, 0u, ProjectileVisualStyle.Thunder)]
    [InlineData(ProjectileEnhanceKind.ProjEnhanceDeflected, 0u, ProjectileVisualStyle.Deflected)]
    [InlineData(ProjectileEnhanceKind.ProjEnhanceNone, (uint)ProjectileEnhanceFlag.EnhanceFlagFlame, ProjectileVisualStyle.Flame)]
    [InlineData(ProjectileEnhanceKind.ProjEnhanceNone, (uint)ProjectileEnhanceFlag.EnhanceFlagFlameArcane, ProjectileVisualStyle.FlameArcane)]
    [InlineData(ProjectileEnhanceKind.ProjEnhanceArcane, (uint)(ProjectileEnhanceFlag.EnhanceFlagFlame | ProjectileEnhanceFlag.EnhanceFlagArcane), ProjectileVisualStyle.FlameArcane)]
    [InlineData(ProjectileEnhanceKind.ProjEnhanceThunder, (uint)(ProjectileEnhanceFlag.EnhanceFlagFlame | ProjectileEnhanceFlag.EnhanceFlagThunder), ProjectileVisualStyle.FlameThunder)]
    [InlineData(ProjectileEnhanceKind.ProjEnhanceThunder, (uint)(ProjectileEnhanceFlag.EnhanceFlagArcane | ProjectileEnhanceFlag.EnhanceFlagThunder), ProjectileVisualStyle.ArcaneThunder)]
    [InlineData(ProjectileEnhanceKind.ProjEnhanceThunder, (uint)(ProjectileEnhanceFlag.EnhanceFlagFlameArcane | ProjectileEnhanceFlag.EnhanceFlagThunder), ProjectileVisualStyle.TriElement)]
    public void ProjectileVisualStyle_ResolvesBitmaskAndLegacyCompatibility(
        ProjectileEnhanceKind legacy,
        uint flags,
        ProjectileVisualStyle expected)
    {
        Assert.Equal(expected, BattleProjectileView.ResolveVisualStyle(legacy, flags));
    }

    [Theory]
    [InlineData(0u, MeleeEnhanceVisualKind.None)]
    [InlineData((uint)ProjectileEnhanceFlag.EnhanceFlagFlame, MeleeEnhanceVisualKind.Flame)]
    [InlineData((uint)ProjectileEnhanceFlag.EnhanceFlagFlameArcane, MeleeEnhanceVisualKind.Flame)]
    [InlineData((uint)ProjectileEnhanceFlag.EnhanceFlagThunder, MeleeEnhanceVisualKind.Thunder)]
    [InlineData((uint)(ProjectileEnhanceFlag.EnhanceFlagFlame | ProjectileEnhanceFlag.EnhanceFlagThunder), MeleeEnhanceVisualKind.FlameThunder)]
    public void MeleeEnhanceVisual_ClassifiesBitmaskCleanly(uint flags, MeleeEnhanceVisualKind expected)
    {
        Assert.Equal(expected, ComboEventVfxResolver.ResolveMeleeEnhanceVisual(flags));
    }

    [Fact]
    public void FieldSynergy_ActivatesAtTier2ForPrismShieldAndAura()
    {
        Assert.False(BattleFieldView.IsSynergyActive(FieldKind.FieldArcanePrism, 1u));
        Assert.True(BattleFieldView.IsSynergyActive(FieldKind.FieldArcanePrism, 2u));

        Assert.False(BattleFieldView.IsSynergyActive(FieldKind.FieldConversionShield, 1u));
        Assert.True(BattleFieldView.IsSynergyActive(FieldKind.FieldConversionShield, 2u));

        Assert.False(BattleFieldView.IsSynergyActive(FieldKind.FieldResonanceAura, 1u));
        Assert.True(BattleFieldView.IsSynergyActive(FieldKind.FieldResonanceAura, 2u));
        Assert.True(BattleFieldView.IsSynergyActive(FieldKind.FieldResonanceAura, 3u));

        Assert.False(BattleFieldView.IsSynergyActive(FieldKind.FieldFlameBanner, 2u));
        Assert.False(BattleFieldView.IsSynergyActive(FieldKind.FieldShadowClone, 2u));
    }

    // ---------------------------------------------------------------- 高光提示与 HUD 模型（零伤害数字）

    [Theory]
    [InlineData(ComboEventKind.ComboFlamePrismStorm, "烈焰折射风暴！")]
    [InlineData(ComboEventKind.ComboSanctuaryBastion, "圣域堡垒共鸣！")]
    [InlineData(ComboEventKind.ComboExecutionChain, "处决连锁！")]
    [InlineData(ComboEventKind.ComboTeamRevive, "救援成功！")]
    public void ComboEventVfxResolver_ReturnsNonNumericTacticalPrompts(ComboEventKind kind, string expectedText)
    {
        Assert.True(ComboEventVfxResolver.TryResolve(kind, out var info));
        Assert.Equal(expectedText, info.BannerText);
        // 严格遵守文档 §2.1：战斗提示中绝不包含任何数字
        Assert.DoesNotMatch(@"\d", info.BannerText);
        Assert.False(string.IsNullOrWhiteSpace(info.PrimaryColorHex));
        Assert.False(string.IsNullOrWhiteSpace(info.SecondaryColorHex));
    }

    [Fact]
    public void WaveWarningAndDownedHudModels_FormatAndResetCleanly()
    {
        Assert.Equal("第 2/2 波敌军来袭！", ComboEventVfxResolver.FormatWaveWarningBanner(2u, 2u));

        var waiting = new DownedHudModel(true, 0.72f, 0f);
        Assert.False(waiting.IsBeingRevived);
        Assert.Contains("濒死倒地", waiting.StatusText);

        var reviving = new DownedHudModel(true, 0.60f, 0.45f);
        Assert.True(reviving.IsBeingRevived);
        Assert.Contains("救援", reviving.StatusText);
        Assert.Contains("45%", reviving.StatusText);

        var controller = new GameHudController();
        controller.SetTopBanner(new TopBannerHudModel(true, "第 2/2 波敌军来袭！", "fb923c"));
        controller.SetDownedModel(reviving);
        Assert.True(controller.TopBannerModel.Visible);
        Assert.True(controller.DownedModel.IsDowned);

        controller.ClearTopBanner();
        controller.ClearDownedModel();
        Assert.Equal(TopBannerHudModel.Hidden, controller.TopBannerModel);
        Assert.Equal(DownedHudModel.Hidden, controller.DownedModel);
    }

    private sealed class StubNetwork : INetworkMessageClient
    {
        public NetworkState State { get; set; } = NetworkState.Connected;
        public ulong Uid { get; set; } = 1001;
        public event Action<string>? Disconnected;
        private readonly Dictionary<Type, List<Delegate>> _handlers = new();

        public void Send<T>(T message) where T : IMessage { }

        public IDisposable Subscribe<T>(Action<T> handler) where T : IMessage
        {
            var type = typeof(T);
            if (!_handlers.TryGetValue(type, out var list))
                _handlers[type] = list = new List<Delegate>();
            list.Add(handler);
            return new Cleanup(() => list.Remove(handler));
        }

        public void Push<T>(T message) where T : IMessage
        {
            if (!_handlers.TryGetValue(typeof(T), out var list)) return;
            foreach (var d in list.ToArray())
                ((Action<T>)d)(message);
        }

        public void Disconnect(string reason = "test")
        {
            State = NetworkState.Disconnected;
            Disconnected?.Invoke(reason);
        }

        private sealed class Cleanup(Action action) : IDisposable
        {
            public void Dispose() => action();
        }
    }
}
