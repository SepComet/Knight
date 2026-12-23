#nullable enable
using System;
using System.IO;
using SepCore.Battle;
using SepCore.Definition;
using SepCore.Runtime.Network;
using SepCore.UI.Battle;
using SepCore.UI.Common;
using SepCore.UI.Rooms;
using Xunit;

namespace SepCore.Tests;

[Collection("GameCatalog")]
public sealed class C3CombatAndWeaponsTests
{
    private sealed class FakeNetworkClient : INetworkMessageClient
    {
        private readonly EventHandlerMap _handlers = new();

        public NetworkState State { get; set; } = NetworkState.Connected;
        public ulong Uid { get; set; } = 1001UL;
        public event Action<string>? Disconnected;

        public void Send<T>(T message) where T : Google.Protobuf.IMessage { }
        public NetworkTransportStats GetTransportStats() => default;

        public IDisposable Subscribe<T>(Action<T> handler) where T : Google.Protobuf.IMessage
            => _handlers.Add(handler);

        public void Inject<T>(T message) where T : Google.Protobuf.IMessage
            => _handlers.Invoke(message);

        public void Disconnect(string reason = "test")
        {
            State = NetworkState.Disconnected;
            Disconnected?.Invoke(reason);
        }

        private sealed class EventHandlerMap
        {
            private readonly System.Collections.Generic.Dictionary<Type, Delegate> _map = new();

            public IDisposable Add<T>(Action<T> handler) where T : Google.Protobuf.IMessage
            {
                _map[typeof(T)] = _map.TryGetValue(typeof(T), out var cur)
                    ? Delegate.Combine(cur, handler)
                    : handler;
                return new Cleanup(() =>
                {
                    if (_map.TryGetValue(typeof(T), out var existing))
                        _map[typeof(T)] = Delegate.Remove(existing, handler)!;
                });
            }

            public void Invoke<T>(T msg) where T : Google.Protobuf.IMessage
            {
                if (_map.TryGetValue(typeof(T), out var del) && del is Action<T> action)
                    action(msg);
            }
        }

        private sealed class Cleanup(Action onDispose) : IDisposable
        {
            public void Dispose() => onDispose();
        }
    }

    [Fact]
    public void GameCatalog_Has14Weapons_WithMeleeStylesAndBaseCritAndDefaultPistol()
    {
        LubanTestBootstrap.ReloadFromExportedTres();

        Assert.Equal(14, GameCatalog.Weapons.Count);
        Assert.Equal(8u, GameCatalog.DefaultWeaponId);

        Assert.Equal(0.05f, GameCatalog.GetCharacter(1).BaseCrit, precision: 3);
        Assert.Equal(0.20f, GameCatalog.GetCharacter(2).BaseCrit, precision: 3);
        Assert.Equal(0.10f, GameCatalog.GetCharacter(3).BaseCrit, precision: 3);
        Assert.Equal(0.05f, GameCatalog.GetCharacter(4).BaseCrit, precision: 3);

        for (var id = 1u; id <= 10u; id++)
        {
            var w = GameCatalog.GetWeapon(id);
            Assert.False(w.IsMelee);
            Assert.Equal(MeleeAttackStyle.MeleeStyleNone, w.AttackStyle);
        }

        var ironSword = GameCatalog.GetWeapon(11);
        Assert.True(ironSword.IsMelee);
        Assert.Equal(MeleeAttackStyle.MeleeStyleSlash, ironSword.AttackStyle);
        Assert.True(ironSword.CanDestroyBullets);
        Assert.Equal(0, ironSword.EnergyCost);
        Assert.Equal(1.45f, ironSword.Range, precision: 2);
        Assert.Equal(105f, ironSword.MeleeArcDeg, precision: 1);
        Assert.Contains("近战挥砍", ironSword.StatsSummary);

        var saber = GameCatalog.GetWeapon(12);
        Assert.True(saber.IsMelee);
        Assert.Equal(MeleeAttackStyle.MeleeStyleSlash, saber.AttackStyle);
        Assert.Equal(0, saber.EnergyCost);
        Assert.Equal(1.65f, saber.Range, precision: 2);
        Assert.Equal(150f, saber.MeleeArcDeg, precision: 1);

        var lance = GameCatalog.GetWeapon(13);
        Assert.True(lance.IsMelee);
        Assert.Equal(MeleeAttackStyle.MeleeStyleThrust, lance.AttackStyle);
        Assert.Equal(0, lance.EnergyCost);
        Assert.Equal(2.00f, lance.Range, precision: 2);
        Assert.Equal(0.65f, lance.LungeDistance, precision: 2);
        Assert.Contains("近战突刺", lance.StatsSummary);

        var thunder = GameCatalog.GetWeapon(14);
        Assert.True(thunder.IsMelee);
        Assert.Equal(MeleeAttackStyle.MeleeStyleThrust, thunder.AttackStyle);
        Assert.Equal(1, thunder.EnergyCost);
        Assert.Equal(2.20f, thunder.Range, precision: 2);
        Assert.Equal(0.75f, thunder.LungeDistance, precision: 2);
        Assert.True(thunder.ChainRadius > 0f);
        Assert.Contains("连锁", thunder.StatsSummary);
    }

    [Fact]
    public void BattleResourceState_ZeroCostAndThunderSpearEnergyChecks()
    {
        LubanTestBootstrap.ReloadFromExportedTres();

        foreach (var id in new[] { 8u, 11u, 12u, 13u })
        {
            Assert.True(BattleResourceState.CanFireWeapon(id, 0));
            Assert.False(BattleResourceState.IsInsufficientEnergy(id, 0));
        }

        Assert.False(BattleResourceState.CanFireWeapon(14u, 0));
        Assert.True(BattleResourceState.IsInsufficientEnergy(14u, 0));
        Assert.True(BattleResourceState.CanFireWeapon(14u, 1));
        Assert.False(BattleResourceState.IsInsufficientEnergy(14u, 1));
    }

    [Fact]
    public void BattleSessionClient_DispatchesMeleeEvent_AndRoundTripsProto()
    {
        var net = new FakeNetworkClient();
        using var session = new BattleSessionClient(net);
        MeleeEvent? received = null;
        session.MeleeEventReceived += e => received = e;

        var original = new MeleeEvent
        {
            AttackerId = 77,
            WeaponId = 12,
            AttackStyle = MeleeAttackStyle.MeleeStyleSlash,
            PosX = 10.5f,
            PosY = 8.25f,
            DirAngle = 30f,
            Range = 2.3f,
            ArcOrWidth = 150f,
            DestroyedBullets = 3,
        };

        var bytes = EnvelopeCodec.Encode(MsgId.MsgMeleeEvent, original);
        var decoded = Assert.IsType<MeleeEvent>(EnvelopeCodec.Extract(EnvelopeCodec.Decode(bytes)));
        Assert.Equal(74, (int)MsgId.MsgMeleeEvent);
        net.Inject(decoded);

        Assert.NotNull(received);
        Assert.Equal(77u, received!.AttackerId);
        Assert.Equal(12u, received.WeaponId);
        Assert.Equal(MeleeAttackStyle.MeleeStyleSlash, received.AttackStyle);
        Assert.Equal(3u, received.DestroyedBullets);
    }

    [Fact]
    public void WaitingRoomModel_DefaultsToPistol8_AndAll14WeaponIconsExist()
    {
        LubanTestBootstrap.ReloadFromExportedTres();

        var model = new WaitingRoomModel();
        Assert.Equal(8u, model.LocalWeaponId);

        var clientDir = Path.GetFullPath(Path.Combine(AppContext.BaseDirectory, "..", "..", "..", "..", "Knight-Client"));
        for (var weaponId = 1u; weaponId <= 14u; weaponId++)
        {
            var rel = UiIcons.GetWeaponIconPath(weaponId)["res://".Length..].Replace('/', Path.DirectorySeparatorChar);
            var fullPath = Path.Combine(clientDir, rel);
            Assert.True(File.Exists(fullPath), $"Missing weapon icon for id={weaponId}: {fullPath}");
        }
    }

    [Fact]
    public void ProjectileMotionTracker_IsBounceableProjectile_IdentifiesPlasma7()
    {
        LubanTestBootstrap.ReloadFromExportedTres();

        Assert.True(ProjectileMotionTracker.IsBounceableProjectile(7u));
        Assert.False(ProjectileMotionTracker.IsBounceableProjectile(1u));
        Assert.False(ProjectileMotionTracker.IsBounceableProjectile(8u));
        Assert.False(ProjectileMotionTracker.IsBounceableProjectile(9u));
        Assert.False(ProjectileMotionTracker.IsBounceableProjectile(10u));
    }

    [Fact]
    public void ProjectileMotionTracker_IsHomingProjectile_IdentifiesElementStaff9()
    {
        LubanTestBootstrap.ReloadFromExportedTres();

        Assert.True(ProjectileMotionTracker.IsHomingProjectile(9u));
        Assert.False(ProjectileMotionTracker.IsHomingProjectile(1u));
        Assert.False(ProjectileMotionTracker.IsHomingProjectile(7u));
        Assert.False(ProjectileMotionTracker.IsHomingProjectile(8u));
        Assert.False(ProjectileMotionTracker.IsHomingProjectile(10u));
    }

    private sealed class OpenRectCollisionWorld(float width, float height) : IBattleCollisionWorld
    {
        public float WidthTiles => width;
        public float HeightTiles => height;
        public System.Collections.Generic.IReadOnlyList<BattleWallAabb> CollisionWalls { get; } = [];
    }

    [Fact]
    public void LocalPlayerPredictor_ApplyAuthoritativeImpulse_ShiftsHistoryWithoutFakeRollback()
    {
        var world = new OpenRectCollisionWorld(20f, 20f);
        var cfg = new PredictionConfig { MoveSpeedTiles = 5f };
        var predictor = new LocalPlayerPredictor(cfg);
        predictor.Reset(new BattleVec2(5f, 5f), facingDegrees: 0f, alive: true);

        // 先采样两帧向右移动
        var cmd1 = new InputCmd { Seq = 1, MoveX = 1f, MoveY = 0f, AimAngle = 0f };
        var cmd2 = new InputCmd { Seq = 2, MoveX = 1f, MoveY = 0f, AimAngle = 0f };
        predictor.ApplyLocalInput(cmd1, world);
        predictor.ApplyLocalInput(cmd2, world);
        var beforeX = predictor.PredictedPosition.X;

        // 权威前戳突进 +0.75u
        var lungeTarget = new BattleVec2(beforeX + 0.75f, 5f);
        predictor.ApplyAuthoritativeImpulse(lungeTarget);

        Assert.Equal(lungeTarget.X, predictor.PredictedPosition.X, precision: 3);
        // 视觉偏移从旧点（-0.75）快速滑步向前
        Assert.Equal(-0.75f, predictor.VisualErrorOffset.X, precision: 3);

        // 0.05s 后爆发高衰减应已走完大半位移
        predictor.DecayVisualError(0.05f);
        Assert.True(MathF.Abs(predictor.VisualErrorOffset.X) < 0.25f);

        // 收到包含突进后的权威快照时不应误触发回滚或把玩家拉回
        var authAfterLunge = new BattleVec2(5f + 5f * cfg.StepSeconds + 0.75f, 5f);
        var result = predictor.Reconcile(authAfterLunge, 0f, true, true, 1, [cmd2], world);
        Assert.False(result.Reconciled);
        Assert.Equal(lungeTarget.X, predictor.PredictedPosition.X, precision: 3);
    }
}
