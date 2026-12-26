#nullable enable
using System;
using System.Collections.Generic;
using System.IO;
using System.Net;
using System.Net.Http;
using System.Net.Http.Headers;
using System.Text;
using System.Threading;
using System.Threading.Tasks;
using Google.Protobuf;
using SepCore.Battle;
using SepCore.Definition;
using SepCore.Gameplay.Player;
using SepCore.Runtime.Network;
using SepCore.UI.Auth.Services;
using SepCore.UI.Battle;
using SepCore.UI.Common;
using Xunit;

namespace SepCore.Tests;

[Collection("GameCatalog")]
public sealed class D2WeaponsAndElementsTests : IDisposable
{
    public D2WeaponsAndElementsTests()
    {
        GameCatalog.ResetRemoteOverrides();
    }

    public void Dispose()
    {
        GameCatalog.ResetRemoteOverrides();
    }

    // ---------------------------------------------------------------- Proto v17 编解码与会话派发

    [Fact]
    public void ProtoV17_BeamEventElementStatusChargeRatioSlamAndNewCombos_RoundTrip()
    {
        Assert.Equal(21u, NetworkClient.ProtoVersion);
        Assert.Equal(79, (int)MsgId.MsgBeamEvent);
        Assert.Equal(MsgId.MsgBeamEvent, EnvelopeCodec.MsgIdFor<BeamEvent>());
        Assert.Equal(MsgId.MsgBeamEvent, EnvelopeCodec.ExpectedMsgId(Envelope.PayloadOneofCase.BeamEvent));

        var beam = new BeamEvent
        {
            AttackerId = 101,
            WeaponId = 16,
            StartX = 4.5f,
            StartY = 7.25f,
            EndX = 16.0f,
            EndY = 7.25f,
            EnhanceFlags = (uint)(ProjectileEnhanceFlag.EnhanceFlagFlame | ProjectileEnhanceFlag.EnhanceFlagThunder),
            HitCount = 3,
        };
        var decodedBeam = Assert.IsType<BeamEvent>(
            EnvelopeCodec.Extract(EnvelopeCodec.Decode(EnvelopeCodec.Encode(MsgId.MsgBeamEvent, beam))));
        Assert.Equal(101u, decodedBeam.AttackerId);
        Assert.Equal(16u, decodedBeam.WeaponId);
        Assert.Equal(4.5f, decodedBeam.StartX, 3);
        Assert.Equal(16.0f, decodedBeam.EndX, 3);
        Assert.Equal(5u, decodedBeam.EnhanceFlags);
        Assert.Equal(3u, decodedBeam.HitCount);

        var slam = new MeleeEvent
        {
            AttackerId = 102,
            WeaponId = 20,
            AttackStyle = MeleeAttackStyle.MeleeStyleSlam,
            PosX = 8.0f,
            PosY = 9.0f,
            Range = 2.4f,
            ArcOrWidth = 360f,
            DestroyedBullets = 5,
            EnhanceFlags = (uint)ProjectileEnhanceFlag.EnhanceFlagFlame,
        };
        var decodedSlam = Assert.IsType<MeleeEvent>(
            EnvelopeCodec.Extract(EnvelopeCodec.Decode(EnvelopeCodec.Encode(MsgId.MsgMeleeEvent, slam))));
        Assert.Equal(MeleeAttackStyle.MeleeStyleSlam, decodedSlam.AttackStyle);
        Assert.Equal(20u, decodedSlam.WeaponId);
        Assert.Equal(5u, decodedSlam.DestroyedBullets);

        foreach (var kind in new[]
        {
            ComboEventKind.ComboShockChain,
            ComboEventKind.ComboGravityPull,
            ComboEventKind.ComboAllyHeal,
        })
        {
            var combo = new ComboEvent
            {
                Kind = kind,
                PosX = 10.5f,
                PosY = 6.5f,
                Radius = 3.5f,
                ActorId = 1,
                TargetId = 2,
            };
            var decodedCombo = Assert.IsType<ComboEvent>(
                EnvelopeCodec.Extract(EnvelopeCodec.Decode(EnvelopeCodec.Encode(MsgId.MsgComboEvent, combo))));
            Assert.Equal(kind, decodedCombo.Kind);
        }

        var snapshot = new Snapshot
        {
            Tick = 999,
            Entities =
            {
                new EntityState
                {
                    EntityId = 1,
                    Type = EntityType.EntityPlayer,
                    PlayerUid = 1001,
                    WeaponId = 15,
                    ChargeRatio = 0.96f,
                },
                new EntityState
                {
                    EntityId = 20,
                    Type = EntityType.EntityEnemy,
                    ConfigId = 1,
                    Hp = 45,
                    MaxHp = 60,
                    ElementStatusMask = (uint)(ElementStatusFlag.ElementStatusBurn
                        | ElementStatusFlag.ElementStatusFreeze
                        | ElementStatusFlag.ElementStatusShock
                        | ElementStatusFlag.ElementStatusPoison
                        | ElementStatusFlag.ElementStatusStun),
                    MarkMask = GameCatalog.MarkFlagFlareCrit | GameCatalog.MarkFlagWeaknessBeacon,
                },
            },
        };
        var decodedSnap = Assert.IsType<Snapshot>(
            EnvelopeCodec.Extract(EnvelopeCodec.Decode(EnvelopeCodec.Encode(MsgId.MsgSnapshot, snapshot))));
        Assert.Equal(0.96f, decodedSnap.Entities[0].ChargeRatio, 3);
        Assert.Equal(31u, decodedSnap.Entities[1].ElementStatusMask);
        Assert.Equal(5u, decodedSnap.Entities[1].MarkMask);
    }

    [Fact]
    public void BattleSessionClient_DispatchesBeamEventReceived()
    {
        var net = new StubNetwork();
        using var session = new BattleSessionClient(net);

        BeamEvent? received = null;
        session.BeamEventReceived += b => received = b;

        net.Push(new BeamEvent
        {
            AttackerId = 7,
            WeaponId = 16,
            StartX = 2f,
            StartY = 3f,
            EndX = 14f,
            EndY = 3f,
            EnhanceFlags = (uint)ProjectileEnhanceFlag.EnhanceFlagThunder,
            HitCount = 2,
        });

        Assert.NotNull(received);
        Assert.Equal(7u, received!.AttackerId);
        Assert.Equal(16u, received.WeaponId);
        Assert.Equal(14f, received.EndX, 3);
        Assert.Equal(4u, received.EnhanceFlags);
        Assert.Equal(2u, received.HitCount);
    }

    // ---------------------------------------------------------------- 23 把武器目录与 D2 新字段加载

    [Fact]
    public void GameCatalog_LoadsAll23WeaponsAndD2FieldsAndValidIcons()
    {
        LubanTestBootstrap.ReloadFromExportedTres();

        Assert.Equal(23, GameCatalog.Weapons.Count);
        Assert.Equal(24, GameCatalog.Projectiles.Count);

        var bow = GameCatalog.GetWeapon(15);
        Assert.Equal("复合长弓", bow.DisplayName);
        Assert.Equal(GameCatalog.FireModeCharge, bow.FireMode);
        Assert.True(bow.IsChargeWeapon);
        Assert.Equal(0.9f, bow.ChargeMaxSec, 3);
        Assert.Equal(2.2f, bow.SpecialValue, 3);
        Assert.Contains("蓄力", bow.StatsSummary);

        var laser = GameCatalog.GetWeapon(16);
        Assert.Equal("脉冲激光枪", laser.DisplayName);
        Assert.Equal(GameCatalog.FireModeBeam, laser.FireMode);
        Assert.Equal((int)ElementStatusFlag.ElementStatusShock, laser.ElementType);
        Assert.Equal(3.0f, laser.SpecialValue, 3);
        Assert.Contains("穿透光束", laser.StatsSummary);
        Assert.Contains("感电", laser.StatsSummary);

        var frost = GameCatalog.GetWeapon(17);
        Assert.Equal("凛冬喷射器", frost.DisplayName);
        Assert.Equal(GameCatalog.FireModeSpray, frost.FireMode);
        Assert.Equal((int)ElementStatusFlag.ElementStatusFreeze, frost.ElementType);
        Assert.Contains("冰冻", frost.StatsSummary);

        var boomerang = GameCatalog.GetWeapon(18);
        Assert.Equal("回旋飞刃", boomerang.DisplayName);
        Assert.Equal(GameCatalog.FireModeBoomerang, boomerang.FireMode);
        Assert.Equal(20u, boomerang.ProjectileConfigId);

        var mine = GameCatalog.GetWeapon(19);
        Assert.Equal("感应毒雷", mine.DisplayName);
        Assert.Equal(GameCatalog.FireModeMine, mine.FireMode);
        Assert.Equal((int)ElementStatusFlag.ElementStatusPoison, mine.ElementType);
        Assert.Equal(21u, mine.ProjectileConfigId);

        var hammer = GameCatalog.GetWeapon(20);
        Assert.Equal("震地重锤", hammer.DisplayName);
        Assert.True(hammer.IsMelee);
        Assert.Equal(GameCatalog.FireModeMeleeSlam, hammer.FireMode);
        Assert.Equal(MeleeAttackStyle.MeleeStyleSlam, hammer.AttackStyle);
        Assert.True(hammer.CanDestroyBullets);
        Assert.Equal(1.2f, hammer.SpecialValue, 3);
        Assert.Contains("近战震地", hammer.StatsSummary);
        Assert.Contains("眩晕", hammer.StatsSummary);

        var medic = GameCatalog.GetWeapon(21);
        Assert.Equal("圣光医疗枪", medic.DisplayName);
        Assert.Equal(GameCatalog.FireModeMedic, medic.FireMode);
        Assert.Equal(12f, medic.SpecialValue, 2);

        var gravity = GameCatalog.GetWeapon(22);
        Assert.Equal("引力牵引枪", gravity.DisplayName);
        Assert.Equal(GameCatalog.FireModeGravity, gravity.FireMode);
        Assert.Equal(3.5f, gravity.SpecialValue, 2);

        var flare = GameCatalog.GetWeapon(23);
        Assert.Equal("标记信号枪", flare.DisplayName);
        Assert.Equal(GameCatalog.FireModeFlare, flare.FireMode);
        Assert.Equal(0, flare.EnergyCost);
        Assert.Equal((int)ElementStatusFlag.ElementStatusBurn, flare.ElementType);
        Assert.Equal(5f, flare.SpecialValue, 2);
        Assert.True(BattleResourceState.CanFireWeapon(23u, 0));

        // 全部 23 把武器均有有效图标资源且可格式化为地面武器箱气泡
        var clientDir = Path.GetFullPath(Path.Combine(AppContext.BaseDirectory, "..", "..", "..", "..", "Knight-Client"));
        for (var weaponId = 1u; weaponId <= 23u; weaponId++)
        {
            Assert.True(GameCatalog.TryGetWeapon(weaponId, out var wp));
            Assert.False(string.IsNullOrWhiteSpace(wp.DisplayName));

            var rel = UiIcons.GetWeaponIconPath(weaponId)["res://".Length..].Replace('/', Path.DirectorySeparatorChar);
            Assert.True(File.Exists(Path.Combine(clientDir, rel)), $"Missing icon for weapon {weaponId}: {rel}");

            var pickupConfigId = GameCatalog.PickupConfigWeaponBase + weaponId;
            Assert.True(GameCatalog.IsWeaponPickup(pickupConfigId));
            Assert.True(GroundPromptFormatter.TryFormat(
                EntityType.EntityPickup, 500u + weaponId, pickupConfigId, 0u, 0u, alive: true, out var prompt));
            Assert.Contains(wp.DisplayName, prompt.Title);
        }
    }

    [Fact]
    public async Task RemoteCatalogSync_ParsesAndAppliesD2WeaponFields()
    {
        const string payload = """
        {
          "config_version": 20,
          "runtime_params": { "min_players": 1, "coin_multiplier": 1.0 },
          "characters": [],
          "weapons": [
            {
              "id": 15,
              "damage": 30,
              "charge_max_sec": 0.75,
              "element_type": 1,
              "special_value": 2.6
            },
            {
              "id": 16,
              "damage": 26,
              "projectile_speed": 0,
              "element_type": 4,
              "special_value": 4.0
            }
          ]
        }
        """;

        var handler = new StubHttpHandler(_ =>
        {
            var resp = new HttpResponseMessage(HttpStatusCode.OK)
            {
                Content = new StringContent(payload, Encoding.UTF8, "application/json"),
            };
            resp.Headers.ETag = EntityTagHeaderValue.Parse("\"v20\"");
            return resp;
        });

        using var http = new HttpClient(handler);
        var api = new AccountHttpClient(http, new Uri("http://127.0.0.1:37780/"));
        var outcome = await api.SyncCatalogAsync();

        Assert.True(outcome.Updated);
        var bow = GameCatalog.GetWeapon(15);
        Assert.Equal(30, bow.Damage);
        Assert.Equal(0.75f, bow.ChargeMaxSec, 3);
        Assert.Equal(1, bow.ElementType);
        Assert.Equal(2.6f, bow.SpecialValue, 3);

        var laser = GameCatalog.GetWeapon(16);
        Assert.Equal(26, laser.Damage);
        Assert.Equal(0f, laser.ProjectileSpeed, 3);
        Assert.Equal(4, laser.ElementType);
        Assert.Equal(4.0f, laser.SpecialValue, 3);
    }

    // ---------------------------------------------------------------- 元素状态、光束配色、蓄力态与 Combo 纯逻辑解析

    [Fact]
    public void ElementStatusVisualResolver_SupportsSingleAndCoexistingStatusesAndFlareMark()
    {
        var none = ElementStatusVisualResolver.Resolve(0u, 0u);
        Assert.False(none.HasAnyStatus);
        Assert.False(none.FlareMarked);
        Assert.Equal(0, none.ActiveStatusCount);
        Assert.Equal("ffffff", none.PrimaryTintHex);

        var burnOnly = ElementStatusVisualResolver.Resolve((uint)ElementStatusFlag.ElementStatusBurn, 0u);
        Assert.True(burnOnly.Burn);
        Assert.False(burnOnly.Freeze);
        Assert.Equal(1, burnOnly.ActiveStatusCount);
        Assert.Equal("fdba74", burnOnly.PrimaryTintHex);

        var allMask = (uint)(ElementStatusFlag.ElementStatusBurn
            | ElementStatusFlag.ElementStatusFreeze
            | ElementStatusFlag.ElementStatusShock
            | ElementStatusFlag.ElementStatusPoison
            | ElementStatusFlag.ElementStatusStun);
        var combined = ElementStatusVisualResolver.Resolve(allMask, GameCatalog.MarkFlagFlareCrit);
        Assert.True(combined.Burn);
        Assert.True(combined.Freeze);
        Assert.True(combined.Shock);
        Assert.True(combined.Poison);
        Assert.True(combined.Stun);
        Assert.True(combined.FlareMarked);
        Assert.Equal(5, combined.ActiveStatusCount);
        Assert.Equal("93c5fd", combined.PrimaryTintHex); // Freeze highest priority tint
    }

    [Theory]
    [InlineData(0u, BeamColorScheme.DefaultPulse, false)]
    [InlineData((uint)ProjectileEnhanceFlag.EnhanceFlagFlame, BeamColorScheme.Flame, false)]
    [InlineData((uint)ProjectileEnhanceFlag.EnhanceFlagThunder, BeamColorScheme.Thunder, false)]
    [InlineData((uint)ProjectileEnhanceFlag.EnhanceFlagArcane, BeamColorScheme.Arcane, false)]
    [InlineData((uint)(ProjectileEnhanceFlag.EnhanceFlagFlame | ProjectileEnhanceFlag.EnhanceFlagThunder), BeamColorScheme.FlameThunder, true)]
    [InlineData((uint)(ProjectileEnhanceFlag.EnhanceFlagFlame | ProjectileEnhanceFlag.EnhanceFlagArcane), BeamColorScheme.FlameArcane, true)]
    [InlineData((uint)ProjectileEnhanceFlag.EnhanceFlagFlameArcane, BeamColorScheme.FlameArcane, true)]
    public void BeamVfxResolver_ResolvesEnhancePalettes(uint flags, BeamColorScheme expectedScheme, bool expectedDualTone)
    {
        var palette = BeamVfxResolver.Resolve(flags);
        Assert.Equal(expectedScheme, palette.Scheme);
        Assert.Equal(expectedDualTone, palette.DualTone);
        Assert.False(string.IsNullOrWhiteSpace(palette.OuterColorHex));
        Assert.False(string.IsNullOrWhiteSpace(palette.CoreColorHex));
    }

    [Theory]
    [InlineData(0f, ChargeVisualStage.None)]
    [InlineData(0.01f, ChargeVisualStage.None)]
    [InlineData(float.NaN, ChargeVisualStage.None)]
    [InlineData(0.05f, ChargeVisualStage.Charging)]
    [InlineData(0.94f, ChargeVisualStage.Charging)]
    [InlineData(0.95f, ChargeVisualStage.Full)]
    [InlineData(1.25f, ChargeVisualStage.Full)]
    public void ChargeVisualResolver_ResolvesStagesAndClampsRatio(float ratio, ChargeVisualStage expectedStage)
    {
        var info = ChargeVisualResolver.Resolve(ratio);
        Assert.Equal(expectedStage, info.Stage);
        Assert.InRange(info.Ratio, 0f, 1f);
    }

    [Fact]
    public void ComboEventVfxResolver_HandlesD2WeaponCombosWithoutTopBannerSpam()
    {
        Assert.True(ComboEventVfxResolver.TryResolve(ComboEventKind.ComboShockChain, out var shock));
        Assert.False(shock.ShowTopBanner);
        Assert.Equal("", shock.BannerText);

        Assert.True(ComboEventVfxResolver.TryResolve(ComboEventKind.ComboGravityPull, out var gravity));
        Assert.False(gravity.ShowTopBanner);

        Assert.True(ComboEventVfxResolver.TryResolve(ComboEventKind.ComboAllyHeal, out var heal));
        Assert.False(heal.ShowTopBanner);

        // D1 核心协作反应仍保留顶部战术横幅
        Assert.True(ComboEventVfxResolver.TryResolve(ComboEventKind.ComboFlamePrismStorm, out var storm));
        Assert.True(storm.ShowTopBanner);
        Assert.False(string.IsNullOrWhiteSpace(storm.BannerText));
    }

    [Fact]
    public void ProjectileMotionTracker_HandlesDynamicSpeedForBoomerangAndArmedVenomMine()
    {
        LubanTestBootstrap.ReloadFromExportedTres();

        var (_, boomerangFixed) = ProjectileMotionTracker.ResolveInitialSpeed(20u);
        Assert.False(boomerangFixed);

        var (mineSpeed, mineFixed) = ProjectileMotionTracker.ResolveInitialSpeed(21u);
        Assert.False(mineFixed);
        Assert.True(mineSpeed > 0f);

        var tracker = new ProjectileMotionTracker(
            configId: 21u,
            spawnPos: new BattleVec2(5f, 5f),
            facingDegrees: 0f,
            spawnTimeSeconds: 0.0,
            initialSpeedTilesPerSec: mineSpeed,
            wallCollisionRadius: 0.3f,
            fixedSpeed: false);

        // 落地静止后连续两次同坐标快照 -> 速度自动降为 0，不再抖动外推
        tracker.PushSnapshot(new BattleVec2(7f, 5f), 0f, alive: true, timestampSeconds: 0.25);
        tracker.PushSnapshot(new BattleVec2(7f, 5f), 0f, alive: true, timestampSeconds: 0.35);
        Assert.Equal(0f, tracker.SpeedTilesPerSec, 3);
    }

    [Fact]
    public void ProjectileMotionTracker_CalibratesDynamicSpeedForChargedCompoundBowArrow()
    {
        LubanTestBootstrap.ReloadFromExportedTres();

        // 复合长弓箭矢（ConfigId=17u）支持蓄力变速（24 ~ 34.8 u/s），必须标记为非定速弹道
        var (bowBaseSpeed, bowFixed) = ProjectileMotionTracker.ResolveInitialSpeed(17u);
        Assert.False(bowFixed);
        Assert.Equal(24f, bowBaseSpeed, 3);

        const float fullChargeSpeed = 34.8f;
        const double tickDt = 0.066;
        var tracker = new ProjectileMotionTracker(
            configId: 17u,
            spawnPos: new BattleVec2(4f, 6f),
            facingDegrees: 0f,
            spawnTimeSeconds: 0.0,
            initialSpeedTilesPerSec: bowBaseSpeed,
            wallCollisionRadius: 0.2f,
            fixedSpeed: bowFixed);

        // 连续 2 帧服务端权威快照以满蓄速度 34.8 u/s 推进，预测速度应精确收敛至 34.8 u/s
        tracker.Advance((float)tickDt, collision: null);
        tracker.PushSnapshot(
            new BattleVec2(4f + fullChargeSpeed * (float)tickDt, 6f),
            facingDegrees: 0f,
            alive: true,
            timestampSeconds: tickDt);
        tracker.Advance((float)tickDt, collision: null);
        tracker.PushSnapshot(
            new BattleVec2(4f + fullChargeSpeed * (float)(tickDt * 2.0), 6f),
            facingDegrees: 0f,
            alive: true,
            timestampSeconds: tickDt * 2.0);

        Assert.Equal(fullChargeSpeed, tracker.SpeedTilesPerSec, 2);

        // 校准后下一帧预测位移与服务端满蓄速度保持一致，消除 45% 滞后
        var beforeX = tracker.LogicalPosition.X;
        tracker.Advance(0.1f, collision: null);
        Assert.Equal(fullChargeSpeed * 0.1f, tracker.LogicalPosition.X - beforeX, 2);
    }

    [Fact]
    public void ComboEventVfxResolver_ResolvesShockChainTargetAndSafeFallbacks()
    {
        var map = BattleMapCatalog.Get(BattleMapCatalog.FallbackMapId);
        var sourceGodot = map.WorldToGodot(8.0f, 6.0f);
        var victimGodot = map.WorldToGodot(10.5f, 6.5f);
        var originVec = new BattleVec2(sourceGodot.X, sourceGodot.Y);
        var victimVec = new BattleVec2(victimGodot.X, victimGodot.Y);

        var entityPositions = new Dictionary<uint, BattleVec2>
        {
            [201u] = new(sourceGodot.X + 12f, sourceGodot.Y), // 源怪帧间轻微位移，用于验证自指拦截
            [202u] = victimVec,
            [203u] = new(sourceGodot.X + 2f, sourceGodot.Y + 1f), // 与源点重合（<= 4px）
            [204u] = new(float.NaN, sourceGodot.Y),
        };
        BattleVec2? Lookup(uint id) => entityPositions.TryGetValue(id, out var pos) ? pos : null;

        // 1. 服务端 P1-2 修复后的标准感电连锁事件：ActorId = sourceEnemyID, TargetId = victimEnemyID
        var validShock = new ComboEvent
        {
            Kind = ComboEventKind.ComboShockChain,
            PosX = 8.0f,
            PosY = 6.0f,
            Radius = 3.2f,
            ActorId = 201u,
            TargetId = 202u,
        };
        var resolved = ComboEventVfxResolver.ResolveShockChainArc(validShock, originVec, Lookup);
        Assert.True(resolved.HasDistinctTarget);
        Assert.Equal(originVec, resolved.OriginGodotPos);
        Assert.Equal(victimVec, resolved.TargetGodotPos);

        // 2. 自指事件（TargetId == ActorId）禁止连向自己，安全降级为无目标放射兜底
        var selfShock = new ComboEvent
        {
            Kind = ComboEventKind.ComboShockChain,
            PosX = 8.0f,
            PosY = 6.0f,
            Radius = 3.2f,
            ActorId = 201u,
            TargetId = 201u,
        };
        var selfResolved = ComboEventVfxResolver.ResolveShockChainArc(selfShock, originVec, Lookup);
        Assert.False(selfResolved.HasDistinctTarget);
        Assert.Null(selfResolved.TargetGodotPos);

        // 3. 目标缺失或已销毁（TargetId == 0 或查无实体）安全降级
        var missingTargetShock = new ComboEvent
        {
            Kind = ComboEventKind.ComboShockChain,
            PosX = 8.0f,
            PosY = 6.0f,
            Radius = 3.2f,
            ActorId = 201u,
            TargetId = 999u,
        };
        var missingResolved = ComboEventVfxResolver.ResolveShockChainArc(missingTargetShock, originVec, Lookup);
        Assert.False(missingResolved.HasDistinctTarget);
        Assert.Null(missingResolved.TargetGodotPos);

        var zeroTargetShock = new ComboEvent
        {
            Kind = ComboEventKind.ComboShockChain,
            PosX = 8.0f,
            PosY = 6.0f,
            Radius = 3.2f,
            ActorId = 201u,
            TargetId = 0u,
        };
        var zeroResolved = ComboEventVfxResolver.ResolveShockChainArc(zeroTargetShock, originVec, Lookup);
        Assert.False(zeroResolved.HasDistinctTarget);
        Assert.Null(zeroResolved.TargetGodotPos);

        // 4. 目标与源点重合（<= 4px）或坐标非法（NaN）安全降级，不产生零长电弧或 NaN 火花
        var overlapShock = new ComboEvent
        {
            Kind = ComboEventKind.ComboShockChain,
            PosX = 8.0f,
            PosY = 6.0f,
            Radius = 3.2f,
            ActorId = 201u,
            TargetId = 203u,
        };
        Assert.False(ComboEventVfxResolver.ResolveShockChainArc(overlapShock, originVec, Lookup).HasDistinctTarget);

        var nanShock = new ComboEvent
        {
            Kind = ComboEventKind.ComboShockChain,
            PosX = 8.0f,
            PosY = 6.0f,
            Radius = 3.2f,
            ActorId = 201u,
            TargetId = 204u,
        };
        Assert.False(ComboEventVfxResolver.ResolveShockChainArc(nanShock, originVec, Lookup).HasDistinctTarget);

        // 5. 非感电事件不触发闪电弧目标解析
        var nonShock = new ComboEvent
        {
            Kind = ComboEventKind.ComboGravityPull,
            PosX = 8.0f,
            PosY = 6.0f,
            Radius = 3.5f,
            ActorId = 201u,
            TargetId = 202u,
        };
        Assert.False(ComboEventVfxResolver.ResolveShockChainArc(nonShock, originVec, Lookup).HasDistinctTarget);
    }

    private sealed class StubNetwork : INetworkMessageClient
    {
        private readonly Dictionary<Type, List<Delegate>> _handlers = new();

        public NetworkState State => NetworkState.Connected;
        public ulong Uid => 1001UL;
        public event Action<string>? Disconnected;

        public void Send<T>(T message) where T : IMessage { }
        public NetworkTransportStats GetTransportStats() => default;
        public void Disconnect(string reason = "") => Disconnected?.Invoke(reason);

        public IDisposable Subscribe<T>(Action<T> handler) where T : IMessage
        {
            if (!_handlers.TryGetValue(typeof(T), out var list))
                _handlers[typeof(T)] = list = new List<Delegate>();
            list.Add(handler);
            return new Sub(() => list.Remove(handler));
        }

        public void Push<T>(T message) where T : IMessage
        {
            if (!_handlers.TryGetValue(typeof(T), out var list))
                return;
            foreach (var h in list.ToArray())
                ((Action<T>)h)(message);
        }

        private sealed class Sub(Action onDispose) : IDisposable
        {
            public void Dispose() => onDispose();
        }
    }

    private sealed class StubHttpHandler(Func<HttpRequestMessage, HttpResponseMessage> responder) : HttpMessageHandler
    {
        protected override Task<HttpResponseMessage> SendAsync(HttpRequestMessage request, CancellationToken cancellationToken)
            => Task.FromResult(responder(request));
    }
}
