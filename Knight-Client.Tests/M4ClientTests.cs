#nullable enable
using System;
using System.Collections.Generic;
using System.Net;
using System.Net.Http;
using System.Text;
using System.Threading;
using System.Threading.Tasks;
using Google.Protobuf;
using SepCore.Battle;
using SepCore.Definition;
using SepCore.Runtime.Network;
using SepCore.UI.Auth.Services;
using SepCore.UI.Results;
using SepCore.UI.Rooms;
using Xunit;
using UiPlayerResult = SepCore.UI.Results.PlayerResult;

namespace SepCore.Tests;

[Collection("GameCatalog")]
public class M4ClientTests
{
    [Fact]
    public void ProtoVersion_Is13_AndM4FieldsRoundTrip()
    {
        Assert.Equal(19u, NetworkClient.ProtoVersion);

        var loadoutBytes = EnvelopeCodec.Encode(MsgId.MsgSetLoadout, new SetLoadout { CharacterId = 3, WeaponId = 7 });
        var loadoutEnv = EnvelopeCodec.Decode(loadoutBytes);
        var loadout = Assert.IsType<SetLoadout>(EnvelopeCodec.Extract(loadoutEnv));
        Assert.Equal(3u, loadout.CharacterId);
        Assert.Equal(7u, loadout.WeaponId);

        var chatReqBytes = EnvelopeCodec.Encode(MsgId.MsgRoomChatReq, new RoomChatReq { Content = "hello squad" });
        var chatReq = Assert.IsType<RoomChatReq>(EnvelopeCodec.Extract(EnvelopeCodec.Decode(chatReqBytes)));
        Assert.Equal("hello squad", chatReq.Content);

        var chatPushBytes = EnvelopeCodec.Encode(MsgId.MsgRoomChatPush, new RoomChatPush
        {
            SenderUid = 1001,
            SenderName = "Alice",
            Content = "ready!",
            TimestampMs = 1700000000000,
        });
        var chatPush = Assert.IsType<RoomChatPush>(EnvelopeCodec.Extract(EnvelopeCodec.Decode(chatPushBytes)));
        Assert.Equal(1001UL, chatPush.SenderUid);
        Assert.Equal("Alice", chatPush.SenderName);
        Assert.Equal("ready!", chatPush.Content);
    }

    [Fact]
    public void GameCatalog_AlignsCharactersWeaponsEnemiesBossesAndPickups()
    {
        Assert.Equal(6, GameCatalog.Characters.Count);
        Assert.Equal(23, GameCatalog.Weapons.Count);
        Assert.Equal(18, GameCatalog.Enemies.Count); // 12 normal + 6 bosses

        var knight = GameCatalog.GetCharacter(1);
        Assert.Equal("骑士", knight.DisplayName);
        Assert.Equal(120, knight.MaxHpAtLevel(1));
        Assert.Equal(135, knight.MaxHpAtLevel(2));
        Assert.Equal(135, knight.MaxHpAtLevel(7));
        Assert.Equal(0, knight.UnlockCost);
        Assert.Equal(50, GameCatalog.GetUpgradeCost(1));
        Assert.Equal(100, GameCatalog.GetUpgradeCost(2));
        Assert.Equal(150, GameCatalog.GetUpgradeCost(3));
        Assert.Equal(250, GameCatalog.GetUpgradeCost(4));
        Assert.Equal(400, GameCatalog.GetUpgradeCost(5));
        Assert.Equal(600, GameCatalog.GetUpgradeCost(6));
        Assert.Equal(0, GameCatalog.GetUpgradeCost(GameCatalog.MaxCharacterLevel));

        var ranger = GameCatalog.GetCharacter(2);
        Assert.Equal(120, ranger.UnlockCost);
        Assert.Equal("弱点信标", ranger.SkillName);

        var sniper = GameCatalog.GetWeapon(5);
        Assert.Equal("穿透狙击枪", sniper.DisplayName);
        Assert.Equal(3, sniper.PierceCount);

        var plasma = GameCatalog.GetWeapon(7);
        Assert.Equal("反弹等离子炮", plasma.DisplayName);
        Assert.Equal(1, plasma.PierceCount);
        Assert.Equal(2, plasma.BounceCount);

        Assert.Equal("地牢领主", GameCatalog.GetBossName(101));
        Assert.Equal("虚空大法师", GameCatalog.GetBossName(102));

        Assert.True(GameCatalog.TryGetWeaponIdFromPickup(105, out var weaponId));
        Assert.Equal(5u, weaponId);
        Assert.False(GameCatalog.TryGetWeaponIdFromPickup(1, out _));
        Assert.Equal(16u, GameCatalog.StatusFlagElite);
    }

    [Fact]
    public void RoomSessionClient_SendsLoadoutAndChat_AndReceivesChatPush()
    {
        var conn = new FakeNetworkClient();
        using var client = new RoomSessionClient(conn);

        RoomChatPush? receivedChat = null;
        client.RoomChatReceived += push => receivedChat = push;

        client.Request(new RoomIntent(RoomPasswordMode.Create, null, ""));
        conn.Push(new RoomStatePush
        {
            RoomId = 55,
            OwnerUid = 42,
            State = RoomSessionState.RoomWaiting,
            Members =
            {
                new RoomMember { Uid = 42, Name = "Host", Ready = false, CharacterId = 1, WeaponId = 1, CharacterLevel = 2 },
            },
        });
        conn.Sent.Clear();

        client.SetLoadout(2, 5);
        var sentLoadout = Assert.IsType<SetLoadout>(conn.Sent[0]);
        Assert.Equal(2u, sentLoadout.CharacterId);
        Assert.Equal(5u, sentLoadout.WeaponId);

        client.SendRoomChat("  glhf!  ");
        var sentChat = Assert.IsType<RoomChatReq>(conn.Sent[1]);
        Assert.Equal("glhf!", sentChat.Content);

        conn.Push(new RoomChatPush { SenderUid = 42, SenderName = "Host", Content = "glhf!", TimestampMs = 12345 });
        Assert.NotNull(receivedChat);
        Assert.Equal("glhf!", receivedChat!.Content);
    }

    [Fact]
    public void WaitingRoomModel_TracksOwnedCharactersLoadoutAndChatCap()
    {
        var model = new WaitingRoomModel();
        model.SetOwnedCharacters(new[]
        {
            new OwnedCharacterData(1, 3, 0, ""),
            new OwnedCharacterData(2, 1, 0, ""),
        });

        Assert.True(model.IsCharacterOwned(1));
        Assert.True(model.IsCharacterOwned(2));
        Assert.False(model.IsCharacterOwned(3));
        Assert.Equal(3, model.GetOwnedCharacterLevel(1));

        model.SetPlayers("100", "42", true, new[]
        {
            new WaitingPlayer("42", "Host", CharacterId: 2, WeaponId: 5, CharacterLevel: 1),
        });
        Assert.Equal(2u, model.LocalCharacterId);
        Assert.Equal(5u, model.LocalWeaponId);

        for (var i = 0; i < WaitingRoomModel.MaxChatMessages + 5; i++)
            model.AddChatMessage(new RoomChatMessage(42, "Host", $"msg-{i}", i));

        Assert.Equal(WaitingRoomModel.MaxChatMessages, model.ChatMessages.Count);
        Assert.Equal("msg-5", model.ChatMessages[0].Content);
    }

    [Fact]
    public void GameResultModel_DisplaysLocalCoinsEarnedInSummary()
    {
        var model = new GameResultModel();
        model.SetMatchSummary(matchId: 88, isVictory: true, durationSec: 125, localCoinsEarned: 75);
        model.SetResults(new[]
        {
            new UiPlayerResult("42", "Host", "穿透狙击枪", 1200, Kills: 12, DamageTaken: 80, Alive: true, CoinsEarned: 75),
        });

        Assert.Contains("+75 蓝币", model.SummaryText);
        Assert.Equal(75u, model.Players[0].CoinsEarned);
    }

    [Fact]
    public async Task AccountHttpClient_ParsesProfileUnlockUpgradeLeaderboardAndCatalog()
    {
        var handler = new StubHttpHandler(req =>
        {
            var path = req.RequestUri!.PathAndQuery;
            if (path == "/api/v1/users/42/profile")
            {
                return JsonResponse("""{"uid":"42","name":"Alice","coins":320,"characters":[{"character_id":1,"level":2,"exp":0,"acquired_at":"2026-01-01T00:00:00Z"}]}""");
            }
            if (path == "/api/v1/users/42/characters/unlock")
            {
                return JsonResponse("""{"coins":220,"character":{"character_id":2,"level":1,"exp":0,"acquired_at":"2026-01-01T00:01:00Z"}}""");
            }
            if (path == "/api/v1/users/42/characters/upgrade")
            {
                return JsonResponse("""{"coins":120,"character_id":1,"level":3}""");
            }
            if (path.StartsWith("/api/v1/leaderboard?type=speedrun", StringComparison.Ordinal))
            {
                return JsonResponse("""{"type":"speedrun","entries":[{"rank":1,"match_id":"99","duration_sec":84,"seed":"777","players":["Alice","Bob"],"finished_at":"2026-01-01T00:05:00Z"}]}""");
            }
            if (path.StartsWith("/api/v1/leaderboard?type=kills", StringComparison.Ordinal))
            {
                return JsonResponse("""{"type":"kills","entries":[{"rank":1,"uid":"42","name":"Alice","total_kills":48,"matches":3}]}""");
            }
            if (path == "/api/v1/catalog")
            {
                return JsonResponse("""{"max_character_level":5,"hp_per_level":10,"damage_bonus_per_level":0.05,"upgrade_cost_per_level":50,"characters":[{},{},{},{}],"weapons":[{},{},{},{},{},{},{}]}""");
            }
            return new HttpResponseMessage(HttpStatusCode.NotFound);
        });

        using var http = new HttpClient(handler);
        var api = new AccountHttpClient(http, new Uri("http://127.0.0.1:37780/"));

        var profile = await api.GetProfileAsync(42, "tok");
        Assert.Equal(42UL, profile.Uid);
        Assert.Equal(320, profile.Coins);
        Assert.Single(profile.Characters);
        Assert.Equal(2, profile.Characters[0].Level);

        var unlocked = await api.UnlockCharacterAsync(42, "tok", 2);
        Assert.Equal(220, unlocked.Coins);
        Assert.Equal(2u, unlocked.Character.CharacterId);

        var upgraded = await api.UpgradeCharacterAsync(42, "tok", 1);
        Assert.Equal(120, upgraded.Coins);
        Assert.Equal(3, upgraded.Level);

        var speedrun = await api.GetLeaderboardAsync("speedrun", 10);
        Assert.Equal("speedrun", speedrun.Type);
        Assert.Single(speedrun.Entries);
        Assert.Equal("01:24", speedrun.Entries[0].FormattedDuration);
        Assert.Equal(2, speedrun.Entries[0].Players.Count);

        var kills = await api.GetLeaderboardAsync("kills", 10);
        Assert.Equal("kills", kills.Type);
        Assert.Equal(48, kills.Entries[0].TotalKills);

        var catalog = await api.GetCatalogAsync();
        Assert.Equal(4, catalog.CharacterCount);
        Assert.Equal(7, catalog.WeaponCount);
    }

    [Fact]
    public void BattleMapCatalog_AndGameCatalog_AlignServerDefaultsAndWeaponStats()
    {
        Assert.Equal(5.0f, BattleMapCatalog.DefaultPlayerMoveSpeedTiles);
        Assert.Equal(120, BattleMapCatalog.DefaultPlayerMaxHp);

        Assert.Equal(1, GameCatalog.GetWeapon(1).PierceCount);
        Assert.Equal(1, GameCatalog.GetWeapon(2).PierceCount);
        Assert.Equal(1, GameCatalog.GetWeapon(3).PierceCount);
        Assert.Equal(1, GameCatalog.GetWeapon(4).PierceCount);
        Assert.Equal(2.6f, GameCatalog.GetWeapon(4).SplashRadius, precision: 3);
        Assert.Equal(3, GameCatalog.GetWeapon(5).PierceCount);
        Assert.Equal(0f, GameCatalog.GetWeapon(5).SplashRadius);
        Assert.Equal(1, GameCatalog.GetWeapon(6).PierceCount);
        Assert.Equal(1, GameCatalog.GetWeapon(7).PierceCount);
        Assert.Equal(1.2f, GameCatalog.GetWeapon(7).SplashRadius, precision: 3);
        Assert.Equal(2, GameCatalog.GetWeapon(7).BounceCount);
    }

    [Fact]
    public void LocalPlayerPredictor_SetMoveSpeed_AlignsAllFourCharactersWithZeroReconciliation()
    {
        var map = BattleMapCatalog.Get(1);
        var start = new BattleVec2(4.0f, 10.0f);

        foreach (var character in GameCatalog.Characters)
        {
            var predictor = new LocalPlayerPredictor();
            predictor.SetMoveSpeed(character.Speed);
            Assert.Equal(character.Speed, predictor.MoveSpeedTiles);

            // 非法移速应被忽略，保持原移速
            predictor.SetMoveSpeed(0f);
            predictor.SetMoveSpeed(-3f);
            predictor.SetMoveSpeed(float.NaN);
            predictor.SetMoveSpeed(float.PositiveInfinity);
            Assert.Equal(character.Speed, predictor.MoveSpeedTiles);

            predictor.Reset(start);
            var tracker = new InputBatchTracker();
            var serverPos = start;
            var stepSec = predictor.Config.StepSeconds;
            var radius = predictor.Config.PlayerRadius;

            for (var i = 0; i < 12; i++)
            {
                var cmd = tracker.Record(1f, 0.25f, 0f, 0u);
                predictor.ApplyLocalInput(cmd, map);
                serverPos = LocalPlayerPredictor.StepMove(
                    serverPos, cmd.MoveX, cmd.MoveY, character.Speed, stepSec, radius, map, out _);
            }

            // 前 8 帧被服务端确认，剩余 4 帧在途
            var ackSeq = 8u;
            var ackPos = start;
            for (var i = 0; i < 8; i++)
            {
                var cmd = tracker.PendingInputs[i];
                ackPos = LocalPlayerPredictor.StepMove(
                    ackPos, cmd.MoveX, cmd.MoveY, character.Speed, stepSec, radius, map, out _);
            }
            tracker.Acknowledge(ackSeq);

            var reconcile = predictor.Reconcile(ackPos, 0f, true, true, ackSeq, tracker.PendingInputs, map);
            Assert.False(reconcile.Reconciled);
            Assert.False(reconcile.HardSnapped);
            Assert.True(reconcile.PositionError < 1e-4f, $"char={character.CodeName} err={reconcile.PositionError}");
            Assert.InRange(MathF.Abs(predictor.PredictedPosition.X - serverPos.X), 0f, 1e-4f);
            Assert.InRange(MathF.Abs(predictor.PredictedPosition.Y - serverPos.Y), 0f, 1e-4f);

            // 验证 RebuildFromUnacked 同样使用动态移速
            predictor.Enabled = false;
            predictor.Enabled = true;
            predictor.RebuildFromUnacked(tracker.PendingInputs, map);
            Assert.InRange(MathF.Abs(predictor.PredictedPosition.X - serverPos.X), 0f, 1e-4f);
            Assert.InRange(MathF.Abs(predictor.PredictedPosition.Y - serverPos.Y), 0f, 1e-4f);
        }
    }

    private static HttpResponseMessage JsonResponse(string json) => new(HttpStatusCode.OK)
    {
        Content = new StringContent(json, Encoding.UTF8, "application/json"),
    };

    private sealed class StubHttpHandler(Func<HttpRequestMessage, HttpResponseMessage> responder) : HttpMessageHandler
    {
        protected override Task<HttpResponseMessage> SendAsync(HttpRequestMessage request, CancellationToken cancellationToken)
            => Task.FromResult(responder(request));
    }

    private sealed class FakeNetworkClient : INetworkMessageClient
    {
        public NetworkState State { get; set; } = NetworkState.Connected;
        public ulong Uid => 42;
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
        private sealed class Cleanup(Action cleanup) : IDisposable { public void Dispose() => cleanup(); }
    }
}
