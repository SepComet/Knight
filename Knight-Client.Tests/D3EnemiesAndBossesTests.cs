#nullable enable
using System;
using System.Collections.Generic;
using System.IO;
using System.Linq;
using Godot;
using Google.Protobuf;
using SepCore.Battle;
using SepCore.Definition;
using SepCore.Gameplay.Player;
using SepCore.Runtime.Entity;
using SepCore.Runtime.Network;
using SepCore.Runtime.Sound;
using SepCore.UI.Battle;
using Xunit;

namespace SepCore.Tests;

[Collection("GameCatalog")]
public sealed class D3EnemiesAndBossesTests : IDisposable
{
    public D3EnemiesAndBossesTests()
    {
        GameCatalog.ResetRemoteOverrides();
    }

    public void Dispose()
    {
        GameCatalog.ResetRemoteOverrides();
    }

    // ---------------------------------------------------------------- Proto v18 编解码与会话派发

    [Fact]
    public void ProtoV18_TelegraphHazardPoolBossMechFlagsAndD3Combos_RoundTrip()
    {
        Assert.Equal(21u, NetworkClient.ProtoVersion);
        Assert.Equal(80, (int)MsgId.MsgTelegraphEvent);
        Assert.Equal(MsgId.MsgTelegraphEvent, EnvelopeCodec.MsgIdFor<TelegraphEvent>());
        Assert.Equal(MsgId.MsgTelegraphEvent, EnvelopeCodec.ExpectedMsgId(Envelope.PayloadOneofCase.TelegraphEvent));

        foreach (var kind in new[]
        {
            TelegraphKind.TelegraphSniperLine,
            TelegraphKind.TelegraphKamikazeCircle,
            TelegraphKind.TelegraphHazardDrop,
            TelegraphKind.TelegraphChargerLine,
            TelegraphKind.TelegraphColossusLaser,
        })
        {
            var telegraph = new TelegraphEvent
            {
                SourceEntityId = 404,
                Kind = kind,
                StartX = 5.5f,
                StartY = 6.25f,
                EndX = 18.0f,
                EndY = 12.75f,
                RadiusOrWidth = 2.4f,
                DurationSec = 0.85f,
            };
            var encoded = EnvelopeCodec.Encode(MsgId.MsgTelegraphEvent, telegraph);
            var envelope = EnvelopeCodec.Decode(encoded);
            Assert.Equal(MsgId.MsgTelegraphEvent, envelope.MsgId);
            var decoded = Assert.IsType<TelegraphEvent>(EnvelopeCodec.Extract(envelope));
            Assert.Equal(404u, decoded.SourceEntityId);
            Assert.Equal(kind, decoded.Kind);
            Assert.Equal(5.5f, decoded.StartX, 3);
            Assert.Equal(6.25f, decoded.StartY, 3);
            Assert.Equal(18.0f, decoded.EndX, 3);
            Assert.Equal(12.75f, decoded.EndY, 3);
            Assert.Equal(2.4f, decoded.RadiusOrWidth, 3);
            Assert.Equal(0.85f, decoded.DurationSec, 3);
        }

        Assert.Equal(6, (int)FieldKind.FieldHazardPool);
        Assert.Equal(1, (int)BossMechFlag.BossMechFrontShield);
        Assert.Equal(2, (int)BossMechFlag.BossMechBackWeakpoint);
        Assert.Equal(4, (int)BossMechFlag.BossMechTotemLinked);
        Assert.Equal(8, (int)BossMechFlag.BossMechVulnerable);
        Assert.Equal(16, (int)BossMechFlag.BossMechEnraged);

        var snapshot = new Snapshot
        {
            Tick = 1200,
            Entities =
            {
                new EntityState
                {
                    EntityId = 501,
                    Type = EntityType.EntityEnemy,
                    ConfigId = 9,
                    Hp = 75,
                    MaxHp = 75,
                    LinkedTargetId = 502,
                },
                new EntityState
                {
                    EntityId = 502,
                    Type = EntityType.EntityBoss,
                    ConfigId = 105,
                    Hp = 1350,
                    MaxHp = 1350,
                    BossMechFlags = (uint)(BossMechFlag.BossMechFrontShield
                        | BossMechFlag.BossMechBackWeakpoint
                        | BossMechFlag.BossMechTotemLinked),
                },
                new EntityState
                {
                    EntityId = 503,
                    Type = EntityType.EntityField,
                    FieldKind = FieldKind.FieldHazardPool,
                    FieldOwnerId = 501,
                    FieldRadius = 2.2f,
                },
            },
        };

        var decodedSnap = Assert.IsType<Snapshot>(
            EnvelopeCodec.Extract(EnvelopeCodec.Decode(EnvelopeCodec.Encode(MsgId.MsgSnapshot, snapshot))));
        Assert.Equal(3, decodedSnap.Entities.Count);
        Assert.Equal(502u, decodedSnap.Entities[0].LinkedTargetId);
        Assert.Equal(7u, decodedSnap.Entities[1].BossMechFlags);
        Assert.Equal(FieldKind.FieldHazardPool, decodedSnap.Entities[2].FieldKind);

        foreach (var comboKind in new[]
        {
            ComboEventKind.ComboChargerWallStun,
            ComboEventKind.ComboHiveCrystalsBroken,
            ComboEventKind.ComboTwinShieldBreak,
        })
        {
            var combo = new ComboEvent
            {
                Kind = comboKind,
                PosX = 12.0f,
                PosY = 9.0f,
                Radius = 3.0f,
                ActorId = 502,
                TargetId = 501,
            };
            var decodedCombo = Assert.IsType<ComboEvent>(
                EnvelopeCodec.Extract(EnvelopeCodec.Decode(EnvelopeCodec.Encode(MsgId.MsgComboEvent, combo))));
            Assert.Equal(comboKind, decodedCombo.Kind);
        }
    }

    [Fact]
    public void BattleSessionClient_DispatchesTelegraphEventAndStoresLinkAndBossMechFields()
    {
        var net = new FakeNetworkClient { Uid = 1001 };
        using var session = new BattleSessionClient(net);
        session.Start(null, new RoomTransition { MapId = 19, RoomIndex = 0, TotalRooms = 1, TransitionSeq = 1 });

        var receivedTelegraphs = new List<TelegraphEvent>();
        session.TelegraphEventReceived += receivedTelegraphs.Add;

        net.Push(new TelegraphEvent
        {
            SourceEntityId = 301,
            Kind = TelegraphKind.TelegraphColossusLaser,
            StartX = 16f,
            StartY = 11f,
            EndX = 2f,
            EndY = 11f,
            RadiusOrWidth = 1.2f,
            DurationSec = 1.2f,
        });

        Assert.Single(receivedTelegraphs);
        Assert.Equal(TelegraphKind.TelegraphColossusLaser, receivedTelegraphs[0].Kind);
        Assert.Equal(301u, receivedTelegraphs[0].SourceEntityId);

        net.Push(new Snapshot
        {
            Tick = 10,
            Entities =
            {
                new EntityState
                {
                    EntityId = 601,
                    Type = EntityType.EntityBoss,
                    ConfigId = 103,
                    Hp = 780,
                    MaxHp = 780,
                    State = EntityAnimState.AnimMoving,
                    LinkedTargetId = 602,
                    BossMechFlags = (uint)BossMechFlag.BossMechTotemLinked,
                },
                new EntityState
                {
                    EntityId = 602,
                    Type = EntityType.EntityBoss,
                    ConfigId = 104,
                    Hp = 780,
                    MaxHp = 780,
                    State = EntityAnimState.AnimMoving,
                    LinkedTargetId = 601,
                    BossMechFlags = (uint)BossMechFlag.BossMechTotemLinked,
                },
            },
        });

        Assert.True(session.Entities.TryGetValue(601, out var flame));
        Assert.Equal(602u, flame.LinkedTargetId);
        Assert.Equal((uint)BossMechFlag.BossMechTotemLinked, flame.BossMechFlags);
    }

    // ---------------------------------------------------------------- 20 套房间、18 种敌怪/Boss 与 4 种可破坏物

    [Fact]
    public void RoomLayoutCatalog_AndBattleMapCatalog_LoadAllTwentyRoomsIncludingD3BossArenas()
    {
        var catalog = RoomLayoutCatalog.Current;
        Assert.Equal(20, catalog.Rooms.Count);
        Assert.Equal(20, BattleMapCatalog.AllMaps.Count);

        var room19 = BattleMapCatalog.Get(19);
        Assert.Equal(19u, room19.MapId);
        Assert.Equal(BattleRoomKind.Boss, room19.Kind);
        Assert.Equal("双子竞技场", room19.Name);
        Assert.Contains(room19.Layout.Enemies, e => e.Boss);

        var room20 = BattleMapCatalog.Get(20);
        Assert.Equal(20u, room20.MapId);
        Assert.Equal(BattleRoomKind.Boss, room20.Kind);
        Assert.Equal("虚空巨像神殿", room20.Name);
        Assert.Contains(room20.Layout.Enemies, e => e.Boss);

        var clientRoot = Path.GetFullPath(Path.Combine(AppContext.BaseDirectory, "..", "..", "..", "..", "Knight-Client"));
        for (uint mapId = 1; mapId <= 20; mapId++)
        {
            Assert.True(BattleMapCatalog.Contains(mapId), $"BattleMapCatalog missing mapId={mapId}");
            var scenePath = Path.Combine(clientRoot, "Prefabs", "Map", "Rooms", $"Room_{mapId:D3}.tscn");
            Assert.True(File.Exists(scenePath), $"Missing room prefab: {scenePath}");
        }
    }

    [Fact]
    public void GameCatalog_LoadsAll18EnemiesAndBosses_And4Destructibles()
    {
        Assert.Equal(18, GameCatalog.Enemies.Count);

        var expectedNormalIds = Enumerable.Range(1, 12).Select(i => (uint)i).ToArray();
        var expectedBossIds = new[] { 101u, 102u, 103u, 104u, 105u, 106u };

        foreach (var id in expectedNormalIds)
        {
            var e = GameCatalog.GetEnemy(id, isBoss: false);
            Assert.Equal(id, e.Id);
            Assert.False(e.IsBoss);
            Assert.False(string.IsNullOrWhiteSpace(e.DisplayName));
            Assert.False(string.IsNullOrWhiteSpace(e.EntityName));
        }

        foreach (var id in expectedBossIds)
        {
            var b = GameCatalog.GetEnemy(id, isBoss: true);
            Assert.Equal(id, b.Id);
            Assert.True(b.IsBoss);
            Assert.False(string.IsNullOrWhiteSpace(b.DisplayName));
            Assert.False(string.IsNullOrWhiteSpace(b.EntityName));
        }

        Assert.Equal("重盾卫兵", GameCatalog.GetEnemy(8, false).DisplayName);
        Assert.Equal(EntityAssetNames.EnemyShieldbearer, GameCatalog.GetEnemy(8, false).EntityName);
        Assert.Equal("护盾图腾师", GameCatalog.GetEnemy(9, false).DisplayName);
        Assert.Equal(EntityAssetNames.EnemyLinkTotem, GameCatalog.GetEnemy(9, false).EntityName);
        Assert.Equal("分裂史莱姆", GameCatalog.GetEnemy(10, false).DisplayName);
        Assert.Equal(EntityAssetNames.EnemySplitter, GameCatalog.GetEnemy(10, false).EntityName);
        Assert.Equal("熔岩投掷手", GameCatalog.GetEnemy(11, false).DisplayName);
        Assert.Equal(EntityAssetNames.EnemyAreaDenial, GameCatalog.GetEnemy(11, false).EntityName);
        Assert.Equal("冲锋红线怪", GameCatalog.GetEnemy(12, false).DisplayName);
        Assert.Equal(EntityAssetNames.EnemyCharger, GameCatalog.GetEnemy(12, false).EntityName);

        Assert.Equal("烈焰双子", GameCatalog.GetBossName(103));
        Assert.Equal("寒霜双子", GameCatalog.GetBossName(104));
        Assert.Equal("重甲巨像", GameCatalog.GetBossName(105));
        Assert.Equal("虚空母巢", GameCatalog.GetBossName(106));

        Assert.Equal(4, GameCatalog.Destructibles.Count);
        foreach (var dId in new[] { 201u, 202u, 203u, 204u })
        {
            Assert.True(GameCatalog.TryGetDestructible(dId, out var dest));
            Assert.Equal(dId, dest.Id);
            Assert.True(dest.MaxHp > 0);
        }

        Assert.Equal("虚空能量水晶", GameCatalog.GetDestructible(GameCatalog.DestructibleConfigVoidCrystal).DisplayName);
        Assert.Equal("巨像掩体巨石", GameCatalog.GetDestructible(GameCatalog.DestructibleConfigColossusBoulder).DisplayName);
        Assert.Equal(DestructibleVisualKind.VoidCrystal, DestructibleVisualResolver.ResolveKind(203));
        Assert.Equal(DestructibleVisualKind.ColossusBoulder, DestructibleVisualResolver.ResolveKind(204));
    }

    // ---------------------------------------------------------------- 双子 Boss 顶部血条聚合

    [Fact]
    public void BossHudAggregator_AggregatesTwinBosses_AndSmoothlyFallsBackToSurvivor()
    {
        var flame = new EntityState
        {
            EntityId = 701,
            Type = EntityType.EntityBoss,
            ConfigId = GameCatalog.BossConfigTwinFlame,
            Hp = 600,
            MaxHp = 780,
            State = EntityAnimState.AnimMoving,
        };
        var frost = new EntityState
        {
            EntityId = 702,
            Type = EntityType.EntityBoss,
            ConfigId = GameCatalog.BossConfigTwinFrost,
            Hp = 520,
            MaxHp = 780,
            State = EntityAnimState.AnimMoving,
        };

        // 1. 双子同场：聚合总血量与双子联合标题
        var bothModel = BossHudAggregator.Build(new[] { flame, frost });
        Assert.True(bothModel.Visible);
        Assert.Equal(BossHudAggregator.TwinBossCombinedName, bothModel.BossName);
        Assert.Equal(1120, bothModel.CurrentHp);
        Assert.Equal(1560, bothModel.MaxHp);
        Assert.False(bothModel.IsPhase2);

        // 2. 烈焰双子阵亡后，寒霜双子进入狂暴态：血条保持可见并平滑切至寒霜双子
        var deadFlame = flame.Clone();
        deadFlame.Hp = 0;
        deadFlame.State = EntityAnimState.AnimDead;
        var enragedFrost = frost.Clone();
        enragedFrost.Hp = 410;
        enragedFrost.BossMechFlags = (uint)BossMechFlag.BossMechEnraged;

        var survivorModel = BossHudAggregator.Build(new[] { deadFlame, enragedFrost });
        Assert.True(survivorModel.Visible);
        Assert.Equal("寒霜双子", survivorModel.BossName);
        Assert.Equal(410, survivorModel.CurrentHp);
        Assert.Equal(780, survivorModel.MaxHp);
        Assert.True(survivorModel.IsPhase2);
        Assert.Contains("狂暴二阶段", survivorModel.DisplayTitle);

        // 3. 全部 Boss 阵亡：隐藏血条
        var deadFrost = enragedFrost.Clone();
        deadFrost.Hp = 0;
        deadFrost.State = EntityAnimState.AnimDead;
        var noneModel = BossHudAggregator.Build(new[] { deadFlame, deadFrost });
        Assert.False(noneModel.Visible);
    }

    // ---------------------------------------------------------------- 预警、光束、机制、连线与 D3 Combo 纯视觉解析器

    [Fact]
    public void TelegraphVfxResolver_ResolvesAllFiveKinds_AndRejectsNone()
    {
        Assert.False(TelegraphVfxResolver.TryResolve(TelegraphKind.TelegraphNone, out _));

        Assert.True(TelegraphVfxResolver.TryResolve(TelegraphKind.TelegraphSniperLine, out var sniper));
        Assert.Equal(TelegraphShapeKind.Line, sniper.Shape);
        Assert.Equal(0.8f, sniper.DefaultDurationSec, 3);
        Assert.NotEqual(SoundId.None, sniper.CueSound);

        Assert.True(TelegraphVfxResolver.TryResolve(TelegraphKind.TelegraphKamikazeCircle, out var kamikaze));
        Assert.Equal(TelegraphShapeKind.Circle, kamikaze.Shape);
        Assert.Equal(0.6f, kamikaze.DefaultDurationSec, 3);
        Assert.True(kamikaze.HasCountdownRing);

        Assert.True(TelegraphVfxResolver.TryResolve(TelegraphKind.TelegraphHazardDrop, out var hazard));
        Assert.Equal(TelegraphShapeKind.Circle, hazard.Shape);
        Assert.Equal(0.7f, hazard.DefaultDurationSec, 3);
        Assert.True(hazard.HasCountdownRing);

        Assert.True(TelegraphVfxResolver.TryResolve(TelegraphKind.TelegraphChargerLine, out var charger));
        Assert.Equal(TelegraphShapeKind.WideBand, charger.Shape);
        Assert.Equal(0.8f, charger.DefaultDurationSec, 3);
        Assert.True(charger.HasDirectionArrows);

        Assert.True(TelegraphVfxResolver.TryResolve(TelegraphKind.TelegraphColossusLaser, out var colossus));
        Assert.Equal(TelegraphShapeKind.LaserBeam, colossus.Shape);
        Assert.Equal(1.2f, colossus.DefaultDurationSec, 3);

        Assert.Equal(1.2f, TelegraphVfxResolver.ResolveDurationSec(colossus, 0f), 3);
        Assert.Equal(0.95f, TelegraphVfxResolver.ResolveDurationSec(colossus, 0.95f), 3);
    }

    [Fact]
    public void BeamVfxResolver_SupportsEnemyCrimsonAndBossColossusGoldRed()
    {
        var playerDefault = BeamVfxResolver.Resolve(0u);
        Assert.Equal(BeamColorScheme.DefaultPulse, playerDefault.Scheme);
        Assert.Equal(1.0f, playerDefault.WidthMultiplier, 3);

        var enemyBeam = BeamVfxResolver.Resolve(0u, isEnemyBeam: true, isBossBeam: false);
        Assert.Equal(BeamColorScheme.EnemyCrimson, enemyBeam.Scheme);

        var bossBeam = BeamVfxResolver.Resolve(0u, isEnemyBeam: true, isBossBeam: true);
        Assert.Equal(BeamColorScheme.BossColossusGoldRed, bossBeam.Scheme);
        Assert.True(bossBeam.DualTone);
        Assert.True(bossBeam.WidthMultiplier > 1.3f);
    }

    [Fact]
    public void BossMechVisualResolver_AndHostileField_ResolveAllFlags()
    {
        var none = BossMechVisualResolver.Resolve(0u);
        Assert.False(none.HasAnyMech);
        Assert.Equal(0, none.ActiveMechCount);

        var colossusFlags = (uint)(BossMechFlag.BossMechFrontShield | BossMechFlag.BossMechBackWeakpoint);
        var colossus = BossMechVisualResolver.Resolve(colossusFlags);
        Assert.True(colossus.FrontShield);
        Assert.True(colossus.BackWeakpoint);
        Assert.False(colossus.TotemLinked);
        Assert.Equal(2, colossus.ActiveMechCount);

        var allFlags = (uint)(BossMechFlag.BossMechFrontShield
            | BossMechFlag.BossMechBackWeakpoint
            | BossMechFlag.BossMechTotemLinked
            | BossMechFlag.BossMechVulnerable
            | BossMechFlag.BossMechEnraged);
        var all = BossMechVisualResolver.Resolve(allFlags);
        Assert.True(all.HasAnyMech);
        Assert.Equal(5, all.ActiveMechCount);

        Assert.True(BattleFieldView.IsHostileField(FieldKind.FieldHazardPool));
        Assert.False(BattleFieldView.IsHostileField(FieldKind.FieldFlameBanner));
        Assert.False(BattleFieldView.IsHostileField(FieldKind.FieldResonanceAura));
    }

    [Fact]
    public void EntityLinkResolver_DistinguishesTotemAndTwinLinks_DeduplicatesTwins_AndDropsDeadTargets()
    {
        var entities = new Dictionary<uint, EntityState>
        {
            [10] = new EntityState { EntityId = 10, Type = EntityType.EntityEnemy, ConfigId = 9, Hp = 75, MaxHp = 75, State = EntityAnimState.AnimIdle, LinkedTargetId = 11 },
            [11] = new EntityState { EntityId = 11, Type = EntityType.EntityEnemy, ConfigId = 3, Hp = 110, MaxHp = 110, State = EntityAnimState.AnimMoving, BossMechFlags = (uint)BossMechFlag.BossMechTotemLinked },
            [20] = new EntityState { EntityId = 20, Type = EntityType.EntityBoss, ConfigId = 103, Hp = 700, MaxHp = 780, State = EntityAnimState.AnimMoving, LinkedTargetId = 21 },
            [21] = new EntityState { EntityId = 21, Type = EntityType.EntityBoss, ConfigId = 104, Hp = 700, MaxHp = 780, State = EntityAnimState.AnimMoving, LinkedTargetId = 20 },
        };

        var links = EntityLinkResolver.Resolve(entities);
        Assert.Equal(2, links.Count);

        Assert.Contains(links, l => l.SourceEntityId == 10 && l.TargetEntityId == 11 && l.Kind == EntityLinkVisualKind.TotemShieldLink);
        Assert.Contains(links, l => l.SourceEntityId == 20 && l.TargetEntityId == 21 && l.Kind == EntityLinkVisualKind.TwinResonanceLink);

        // 任一方死亡或解除连线立刻消失
        entities[10].Hp = 0;
        entities[10].State = EntityAnimState.AnimDead;
        entities[20].LinkedTargetId = 0;
        entities[21].LinkedTargetId = 0;
        Assert.Empty(EntityLinkResolver.Resolve(entities));
    }

    [Fact]
    public void ComboEventVfxResolver_ResolvesThreeD3Combos_WithNonNumericTacticalBanners()
    {
        Assert.True(ComboEventVfxResolver.TryResolve(ComboEventKind.ComboChargerWallStun, out var wallStun));
        Assert.Equal("撞墙破防！", wallStun.BannerText);
        Assert.True(wallStun.ShowTopBanner);

        Assert.True(ComboEventVfxResolver.TryResolve(ComboEventKind.ComboHiveCrystalsBroken, out var hiveBroken));
        Assert.Equal("核心瘫痪！全队集火！", hiveBroken.BannerText);
        Assert.True(hiveBroken.ShowTopBanner);

        Assert.True(ComboEventVfxResolver.TryResolve(ComboEventKind.ComboTwinShieldBreak, out var twinBreak));
        Assert.Equal("双子共鸣变动！", twinBreak.BannerText);
        Assert.True(twinBreak.ShowTopBanner);

        // 严格遵守 §2.1：战术提示不含任何数字
        foreach (var text in new[] { wallStun.BannerText, hiveBroken.BannerText, twinBreak.BannerText })
            Assert.DoesNotContain(text, char.IsDigit);
    }

    // ---------------------------------------------------------------- P0-1 / P1-3 / P1-4 / P1-5 回归单测

    [Fact]
    public void TelegraphVfxResolver_WorldToGodotEndpoints_AllFiveKinds_NeverFlipCircleToBottomLeft()
    {
        var mapH20 = BattleMapCatalog.AllMaps.First(m => MathF.Abs(m.HeightTiles - 20f) < 0.01f);
        var mapH22 = BattleMapCatalog.Get(19);
        Assert.Equal(20f, mapH20.HeightTiles, 3);
        Assert.Equal(22f, mapH22.HeightTiles, 3);

        foreach (var map in new[] { mapH20, mapH22 })
        {
            var tilePx = map.TileSizePixels;
            var bottomLeftTrap = map.WorldToGodot(0f, 0f);
            Assert.Equal(0f, bottomLeftTrap.X, 3);
            Assert.Equal(map.HeightTiles * tilePx, bottomLeftTrap.Y, 3);

            // 1. 自爆预警圈：服务端 end=(0,0)（甚至非零杂值）时，世界坐标圆心恒锁定在 start，绝不偏移到左下角 (0, H*32)
            var kamikaze = TelegraphVfxResolver.ResolveWorldEndpoints(
                TelegraphKind.TelegraphKamikazeCircle, 14.5f, 9.25f, 0f, 0f);
            Assert.Equal(14.5f, kamikaze.Start.X, 3);
            Assert.Equal(9.25f, kamikaze.Start.Y, 3);
            Assert.Equal(14.5f, kamikaze.End.X, 3);
            Assert.Equal(9.25f, kamikaze.End.Y, 3);
            var kamikazeStartPx = map.WorldToGodot(kamikaze.Start.X, kamikaze.Start.Y);
            var kamikazeEndPx = map.WorldToGodot(kamikaze.End.X, kamikaze.End.Y);
            Assert.Equal(kamikazeStartPx, kamikazeEndPx);
            Assert.NotEqual(bottomLeftTrap, kamikazeEndPx);
            Assert.Equal(14.5f * tilePx, kamikazeStartPx.X, 3);
            Assert.Equal((map.HeightTiles - 9.25f) * tilePx, kamikazeStartPx.Y, 3);

            // 2a. 投掷危险区落点（正常双端契约）：start 为投掷手发射点，end 为真实落点
            var hazard = TelegraphVfxResolver.ResolveWorldEndpoints(
                TelegraphKind.TelegraphHazardDrop, 9.0f, 7.0f, 17.5f, 11.5f);
            var hazardStartPx = map.WorldToGodot(hazard.Start.X, hazard.Start.Y);
            var hazardEndPx = map.WorldToGodot(hazard.End.X, hazard.End.Y);
            Assert.Equal(9.0f * tilePx, hazardStartPx.X, 3);
            Assert.Equal((map.HeightTiles - 7.0f) * tilePx, hazardStartPx.Y, 3);
            Assert.Equal(17.5f * tilePx, hazardEndPx.X, 3);
            Assert.Equal((map.HeightTiles - 11.5f) * tilePx, hazardEndPx.Y, 3);

            // 2b. 投掷危险区落点（兼容 end=(0,0) 回退）：必须在世界坐标系回退至 start，绝不画到左下角
            var hazardFallback = TelegraphVfxResolver.ResolveWorldEndpoints(
                TelegraphKind.TelegraphHazardDrop, 15.0f, 10.0f, 0f, 0f);
            var hazardFallbackStartPx = map.WorldToGodot(hazardFallback.Start.X, hazardFallback.Start.Y);
            var hazardFallbackEndPx = map.WorldToGodot(hazardFallback.End.X, hazardFallback.End.Y);
            Assert.Equal(hazardFallbackStartPx, hazardFallbackEndPx);
            Assert.NotEqual(bottomLeftTrap, hazardFallbackEndPx);

            // 3/4/5. 射线/激光类（狙击红线 / 冲锋宽带 / 巨像蓄力激光）：严格保留 start -> end 映射
            foreach (var lineKind in new[]
            {
                TelegraphKind.TelegraphSniperLine,
                TelegraphKind.TelegraphChargerLine,
                TelegraphKind.TelegraphColossusLaser,
            })
            {
                var line = TelegraphVfxResolver.ResolveWorldEndpoints(lineKind, 5.25f, 6.5f, 22.75f, 13.5f);
                var startPx = map.WorldToGodot(line.Start.X, line.Start.Y);
                var endPx = map.WorldToGodot(line.End.X, line.End.Y);
                Assert.Equal(5.25f * tilePx, startPx.X, 3);
                Assert.Equal((map.HeightTiles - 6.5f) * tilePx, startPx.Y, 3);
                Assert.Equal(22.75f * tilePx, endPx.X, 3);
                Assert.Equal((map.HeightTiles - 13.5f) * tilePx, endPx.Y, 3);
            }
        }
    }

    [Fact]
    public void LocalPlayerPredictor_PlayerFreezeSlow075x_MatchesAuthoritativeSpeedWithoutReconcileDrift()
    {
        Assert.Equal(0.75f, GameCatalog.PlayerFreezeMoveSpeedMultiplier, 4);

        const float baseSpeed = 6.0f;
        const uint freezeMask = (uint)ElementStatusFlag.ElementStatusFreeze;
        const uint burnAndFreezeMask = (uint)(ElementStatusFlag.ElementStatusBurn | ElementStatusFlag.ElementStatusFreeze);

        // 1. 基础移速换算与状态叠乘对齐服务端 applyInput
        Assert.Equal(baseSpeed * 0.75f, LocalPlayerPredictor.ResolveMoveSpeedTiles(baseSpeed, false, 0u, freezeMask), 4);
        Assert.Equal(baseSpeed * 0.75f, LocalPlayerPredictor.ResolveMoveSpeedTiles(baseSpeed, false, 0u, burnAndFreezeMask), 4);
        Assert.Equal(
            baseSpeed * GameCatalog.ShadowBoostMoveMultiplier * GameCatalog.PlayerFreezeMoveSpeedMultiplier,
            LocalPlayerPredictor.ResolveMoveSpeedTiles(baseSpeed, false, GameCatalog.StatusFlagShadowBoost, freezeMask),
            4);
        // 倒地态不受暗影增益或寒霜减速叠加（由 EffectiveMoveSpeedTiles 统一 0.35x）
        Assert.Equal(baseSpeed, LocalPlayerPredictor.ResolveMoveSpeedTiles(baseSpeed, true, GameCatalog.StatusFlagShadowBoost, freezeMask), 4);

        // 2. 在寒霜减速期间连续 18 步（0.6s）输入与权威 0.75x 模拟完全同构，0 次回滚重放
        var map = BattleMapCatalog.Get(19);
        var collision = map.GetCollisionWorld(0u, doorOpen: false);
        var startPos = new BattleVec2(10f, 11f);
        var predictor = new LocalPlayerPredictor(new PredictionConfig { MoveSpeedTiles = baseSpeed });
        predictor.Reset(startPos, facingDegrees: 0f, alive: true, downed: false);

        var frozenSpeed = LocalPlayerPredictor.ResolveMoveSpeedTiles(baseSpeed, downed: false, statusFlags: 0u, elementStatusMask: freezeMask);
        predictor.SetMoveSpeed(frozenSpeed);

        var authPos = startPos;
        var pending = new List<InputCmd>();
        for (uint seq = 1; seq <= 18; seq++)
        {
            var cmd = new InputCmd { Seq = seq, MoveX = 1f, MoveY = 0f, AimAngle = 0f };
            predictor.ApplyLocalInput(cmd, collision);
            pending.Add(cmd);

            authPos = LocalPlayerPredictor.StepMove(
                authPos,
                cmd.MoveX,
                cmd.MoveY,
                baseSpeed * 0.75f,
                predictor.Config.StepSeconds,
                predictor.Config.PlayerRadius,
                collision,
                out _);

            if (seq % 2 == 0)
            {
                pending.RemoveAll(c => c.Seq <= seq);
                var rec = predictor.Reconcile(
                    authPos,
                    authFacingDegrees: 0f,
                    authMoving: true,
                    authAlive: true,
                    lastInputSeq: seq,
                    unackedInputs: pending,
                    map: collision,
                    authDowned: false);
                Assert.False(rec.Reconciled);
                Assert.True(rec.PositionError < 1e-4f, $"Expected zero drift under 0.75x freeze, got {rec.PositionError}");
            }
        }

        Assert.Equal(authPos.X, predictor.PredictedPosition.X, 4);
        Assert.Equal(authPos.Y, predictor.PredictedPosition.Y, 4);

        // 3. 玩家元素异常解析：灼烧/寒霜可同时识别且零数字
        var elemVisual = ElementStatusVisualResolver.Resolve(burnAndFreezeMask, 0u);
        Assert.True(elemVisual.Burn);
        Assert.True(elemVisual.Freeze);
    }

    [Fact]
    public void ActiveTelegraphTracker_CancelsBySourceEntityId_AndDetectsStunRisingEdge()
    {
        var tracker = new ActiveTelegraphTracker<string>();
        var sniperLine = "sniper-301-line";
        var sniperSecond = "sniper-301-extra";
        var colossusLaser = "colossus-401-laser";

        // sourceEntityId == 0 不建立索引
        tracker.Register(0u, "anonymous");
        Assert.Equal(0, tracker.ActiveTelegraphCount);

        tracker.Register(301u, sniperLine);
        tracker.Register(301u, sniperSecond);
        tracker.Register(401u, colossusLaser);
        Assert.Equal(2, tracker.ActiveSourceCount);
        Assert.Equal(3, tracker.ActiveTelegraphCount);
        Assert.Equal(2, tracker.GetCountForSource(301u));

        // 节点自然到期自动摘除单条
        Assert.True(tracker.Unregister(301u, sniperLine));
        Assert.Equal(1, tracker.GetCountForSource(301u));
        Assert.False(tracker.Unregister(301u, sniperLine));

        // 源实体 301 死亡或被眩晕：即时撤销其剩余预警，不影响 401
        var cancelled = tracker.CancelBySource(301u);
        Assert.Single(cancelled);
        Assert.Equal(sniperSecond, cancelled[0]);
        Assert.Equal(0, tracker.GetCountForSource(301u));
        Assert.Equal(1, tracker.GetCountForSource(401u));
        // 幂等二次撤销安全无副作用
        Assert.Empty(tracker.CancelBySource(301u));

        // 切房清场整体清空
        tracker.Clear();
        Assert.Equal(0, tracker.ActiveSourceCount);
        Assert.Equal(0, tracker.ActiveTelegraphCount);

        // 眩晕上升沿检测：仅首次出现 ElementStatusStun 位时返回 true
        const uint stun = (uint)ElementStatusFlag.ElementStatusStun;
        const uint burn = (uint)ElementStatusFlag.ElementStatusBurn;
        Assert.True(TelegraphVfxResolver.ShouldCancelTelegraphOnStunTransition(0u, stun));
        Assert.True(TelegraphVfxResolver.ShouldCancelTelegraphOnStunTransition(burn, burn | stun));
        Assert.False(TelegraphVfxResolver.ShouldCancelTelegraphOnStunTransition(stun, stun));
        Assert.False(TelegraphVfxResolver.ShouldCancelTelegraphOnStunTransition(burn | stun, stun));
        Assert.False(TelegraphVfxResolver.ShouldCancelTelegraphOnStunTransition(stun, 0u));
        Assert.False(TelegraphVfxResolver.ShouldCancelTelegraphOnStunTransition(0u, burn));
    }

    [Fact]
    public void AutoAimCandidateFilter_SkipsInvulnerableVoidHiveAndColossusBoulder_LocksVoidCrystals()
    {
        var map = BattleMapCatalog.Get(20);
        var playerPos = map.WorldToGodot(16f, 11f);
        var maxRangePx = AutoAimSelector.DefaultMaxRangeWorldTiles * map.TileSizePixels;

        var invulnHive = new EntityState
        {
            EntityId = 901,
            Type = EntityType.EntityBoss,
            ConfigId = GameCatalog.BossConfigVoidHive,
            PosX = 18f,
            PosY = 11f,
            Hp = 900,
            MaxHp = 1500,
            State = EntityAnimState.AnimIdle,
            StatusFlags = GameCatalog.StatusFlagInvulnerable | GameCatalog.StatusFlagBossPhase2,
        };
        var crystalNear = new EntityState
        {
            EntityId = 902,
            Type = EntityType.EntityDestructible,
            ConfigId = GameCatalog.DestructibleConfigVoidCrystal,
            PosX = 21f,
            PosY = 11f,
            Hp = 180,
            MaxHp = 180,
            State = EntityAnimState.AnimIdle,
        };
        var crystalFar = new EntityState
        {
            EntityId = 903,
            Type = EntityType.EntityDestructible,
            ConfigId = GameCatalog.DestructibleConfigVoidCrystal,
            PosX = 24f,
            PosY = 14f,
            Hp = 180,
            MaxHp = 180,
            State = EntityAnimState.AnimIdle,
        };
        var colossusBoulder = new EntityState
        {
            EntityId = 904,
            Type = EntityType.EntityDestructible,
            ConfigId = GameCatalog.DestructibleConfigColossusBoulder,
            PosX = 17f,
            PosY = 11f,
            Hp = 220,
            MaxHp = 220,
            State = EntityAnimState.AnimIdle,
        };

        var candidates = new List<AutoAimCandidate>();

        // 1. 虚空母巢 10s 无敌水晶期：跳过近处无敌母巢（901）与极近的巨石掩体（904），自动锁定最近的虚空水晶（902）
        AutoAimCandidateFilter.Collect(
            new[] { invulnHive, crystalNear, crystalFar, colossusBoulder },
            e => map.WorldToGodot(e.PosX, e.PosY),
            candidates);
        Assert.Equal(2, candidates.Count);
        Assert.DoesNotContain(candidates, c => c.EntityId == invulnHive.EntityId);
        Assert.DoesNotContain(candidates, c => c.EntityId == colossusBoulder.EntityId);

        var resultDuringInvuln = AutoAimSelector.Select(playerPos, candidates, Vector2.Zero, 0f, maxRangePx);
        Assert.True(resultDuringInvuln.HasTarget);
        Assert.Equal(crystalNear.EntityId, resultDuringInvuln.TargetEntityId);
        Assert.Equal(AutoAimTargetKind.Destructible, resultDuringInvuln.TargetKind);

        // 2. 水晶全破解除无敌后：自动瞄准重新优先锁定母巢本体（901），仍跳过巨石掩体（904）
        var vulnerableHive = invulnHive.Clone();
        vulnerableHive.StatusFlags = GameCatalog.StatusFlagBossPhase2;
        AutoAimCandidateFilter.Collect(
            new[] { vulnerableHive, crystalNear, colossusBoulder },
            e => map.WorldToGodot(e.PosX, e.PosY),
            candidates);
        Assert.DoesNotContain(candidates, c => c.EntityId == colossusBoulder.EntityId);
        var resultAfterBreak = AutoAimSelector.Select(playerPos, candidates, Vector2.Zero, 0f, maxRangePx);
        Assert.True(resultAfterBreak.HasTarget);
        Assert.Equal(vulnerableHive.EntityId, resultAfterBreak.TargetEntityId);
        Assert.Equal(AutoAimTargetKind.Enemy, resultAfterBreak.TargetKind);

        // 3. 仅有巨石掩体 204 时绝不锁打己方掩体；但普通矿石 201 仍可正常锁定
        AutoAimCandidateFilter.Collect(
            new[] { colossusBoulder },
            e => map.WorldToGodot(e.PosX, e.PosY),
            candidates);
        Assert.Empty(candidates);
        var boulderOnly = AutoAimSelector.Select(playerPos, candidates, Vector2.Zero, 0.5f, maxRangePx);
        Assert.False(boulderOnly.HasTarget);

        var goldOre = new EntityState
        {
            EntityId = 905,
            Type = EntityType.EntityDestructible,
            ConfigId = GameCatalog.DestructibleConfigGoldOre,
            PosX = 18.5f,
            PosY = 11f,
            Hp = 60,
            MaxHp = 60,
            State = EntityAnimState.AnimIdle,
        };
        AutoAimCandidateFilter.Collect(
            new[] { colossusBoulder, goldOre },
            e => map.WorldToGodot(e.PosX, e.PosY),
            candidates);
        var oreResult = AutoAimSelector.Select(playerPos, candidates, Vector2.Zero, 0f, maxRangePx);
        Assert.True(oreResult.HasTarget);
        Assert.Equal(goldOre.EntityId, oreResult.TargetEntityId);
    }

    private sealed class FakeNetworkClient : INetworkMessageClient
    {
        public NetworkState State { get; set; } = NetworkState.Connected;
        public ulong Uid { get; set; } = 1001;
        public event Action<string>? Disconnected;
        public readonly List<IMessage> Sent = new();
        private readonly Dictionary<Type, Delegate> _handlers = new();

        public void Send<T>(T message) where T : IMessage => Sent.Add(message);

        public IDisposable Subscribe<T>(Action<T> handler) where T : IMessage
        {
            _handlers[typeof(T)] = handler;
            return new Cleanup(() => _handlers.Remove(typeof(T)));
        }

        public void Push<T>(T message) where T : IMessage
        {
            if (_handlers.TryGetValue(typeof(T), out var handler))
                ((Action<T>)handler)(message);
        }

        public void Disconnect(string reason = "test")
        {
            State = NetworkState.Disconnected;
            Disconnected?.Invoke(reason);
        }

        private sealed class Cleanup(Action cleanup) : IDisposable
        {
            public void Dispose() => cleanup();
        }
    }
}
