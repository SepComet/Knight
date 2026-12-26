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

public sealed class D4TalentsAndStagesTests
{
    // ---------------------------------------------------------------- Proto v19 编解码与字段契约

    [Fact]
    public void ProtoV19_TalentMessagesAndStagePortal_RoundTrip()
    {
        Assert.Equal(21u, NetworkClient.ProtoVersion);
        Assert.Equal(81, (int)MsgId.MsgTalentOffer);
        Assert.Equal(82, (int)MsgId.MsgTalentSelect);
        Assert.Equal(83, (int)MsgId.MsgTalentProgress);
        Assert.Equal(7, (int)FieldKind.FieldStagePortal);

        Assert.Equal(MsgId.MsgTalentOffer, EnvelopeCodec.MsgIdFor<TalentOffer>());
        Assert.Equal(MsgId.MsgTalentSelect, EnvelopeCodec.MsgIdFor<TalentSelect>());
        Assert.Equal(MsgId.MsgTalentProgress, EnvelopeCodec.MsgIdFor<TalentProgress>());
        Assert.Equal(MsgId.MsgTalentOffer, EnvelopeCodec.ExpectedMsgId(Envelope.PayloadOneofCase.TalentOffer));
        Assert.Equal(MsgId.MsgTalentSelect, EnvelopeCodec.ExpectedMsgId(Envelope.PayloadOneofCase.TalentSelect));
        Assert.Equal(MsgId.MsgTalentProgress, EnvelopeCodec.ExpectedMsgId(Envelope.PayloadOneofCase.TalentProgress));

        var offer = new TalentOffer
        {
            StageMajor = 1,
            StageMinor = 5,
            NextMajor = 2,
            NextMinor = 1,
            OptionIds = { 1u, 8u, 11u },
            TimeoutSec = 15.0f,
            TotalVoters = 2,
            OfferSeq = 3,
        };
        var decodedOffer = Assert.IsType<TalentOffer>(
            EnvelopeCodec.Extract(EnvelopeCodec.Decode(EnvelopeCodec.Encode(MsgId.MsgTalentOffer, offer))));
        Assert.Equal(1u, decodedOffer.StageMajor);
        Assert.Equal(5u, decodedOffer.StageMinor);
        Assert.Equal(2u, decodedOffer.NextMajor);
        Assert.Equal(1u, decodedOffer.NextMinor);
        Assert.Equal(new[] { 1u, 8u, 11u }, decodedOffer.OptionIds);
        Assert.Equal(15.0f, decodedOffer.TimeoutSec, 3);
        Assert.Equal(2u, decodedOffer.TotalVoters);
        Assert.Equal(3u, decodedOffer.OfferSeq);

        var select = new TalentSelect
        {
            OfferSeq = 3,
            TalentId = 8,
        };
        var decodedSelect = Assert.IsType<TalentSelect>(
            EnvelopeCodec.Extract(EnvelopeCodec.Decode(EnvelopeCodec.Encode(MsgId.MsgTalentSelect, select))));
        Assert.Equal(3u, decodedSelect.OfferSeq);
        Assert.Equal(8u, decodedSelect.TalentId);

        var progress = new TalentProgress
        {
            OfferSeq = 3,
            SelectedCount = 1,
            TotalVoters = 2,
            RemainingSec = 9.5f,
            Choices =
            {
                new TalentChoiceSummary { Uid = 1001, TalentId = 8 },
                new TalentChoiceSummary { Uid = 1002, TalentId = 0 },
            },
        };
        var decodedProgress = Assert.IsType<TalentProgress>(
            EnvelopeCodec.Extract(EnvelopeCodec.Decode(EnvelopeCodec.Encode(MsgId.MsgTalentProgress, progress))));
        Assert.Equal(3u, decodedProgress.OfferSeq);
        Assert.Equal(1u, decodedProgress.SelectedCount);
        Assert.Equal(2u, decodedProgress.TotalVoters);
        Assert.Equal(9.5f, decodedProgress.RemainingSec, 3);
        Assert.Equal(2, decodedProgress.Choices.Count);
        Assert.Equal(8u, decodedProgress.Choices[0].TalentId);
        Assert.Equal(0u, decodedProgress.Choices[1].TalentId);

        var portalSnapshot = new Snapshot
        {
            Tick = 2048,
            Entities =
            {
                new EntityState
                {
                    EntityId = 9001,
                    Type = EntityType.EntityField,
                    FieldKind = FieldKind.FieldStagePortal,
                    FieldRadius = 1.8f,
                    PosX = 12f,
                    PosY = 10f,
                },
            },
        };
        var decodedSnapshot = Assert.IsType<Snapshot>(
            EnvelopeCodec.Extract(EnvelopeCodec.Decode(EnvelopeCodec.Encode(MsgId.MsgSnapshot, portalSnapshot))));
        var portalEntity = Assert.Single(decodedSnapshot.Entities);
        Assert.Equal(EntityType.EntityField, portalEntity.Type);
        Assert.Equal(FieldKind.FieldStagePortal, portalEntity.FieldKind);
        Assert.True(BattleFieldView.IsStagePortal(portalEntity.FieldKind));
        Assert.False(BattleFieldView.IsStagePortal(FieldKind.FieldHazardPool));
        Assert.False(BattleFieldView.IsStagePortal(FieldKind.FieldFlameBanner));
    }

    // ---------------------------------------------------------------- BattleSessionClient 天赋收发

    [Fact]
    public void BattleSessionClient_DispatchesTalentOfferAndProgress_AndSendsTalentSelect()
    {
        var net = new FakeNetworkClient { Uid = 1001 };
        using var session = new BattleSessionClient(net);
        session.Start(null, null);

        Assert.Equal(5u, session.TotalMinorStages);

        TalentOffer? receivedOffer = null;
        TalentProgress? receivedProgress = null;
        session.TalentOfferReceived += o => receivedOffer = o;
        session.TalentProgressReceived += p => receivedProgress = p;

        net.Push(new TalentOffer
        {
            StageMajor = 1,
            StageMinor = 1,
            NextMajor = 1,
            NextMinor = 2,
            OptionIds = { 2u, 6u, 9u },
            TimeoutSec = 15f,
            TotalVoters = 2,
            OfferSeq = 1,
        });

        Assert.NotNull(receivedOffer);
        Assert.Equal(1u, receivedOffer!.OfferSeq);
        Assert.Equal(new[] { 2u, 6u, 9u }, receivedOffer.OptionIds);

        Assert.False(session.SendTalentSelect(0u, 9u));
        Assert.False(session.SendTalentSelect(1u, 0u));
        Assert.True(session.SendTalentSelect(1u, 9u));

        var sent = Assert.IsType<TalentSelect>(Assert.Single(net.Sent));
        Assert.Equal(1u, sent.OfferSeq);
        Assert.Equal(9u, sent.TalentId);

        net.Push(new TalentProgress
        {
            OfferSeq = 1,
            SelectedCount = 1,
            TotalVoters = 2,
            RemainingSec = 11.2f,
            Choices = { new TalentChoiceSummary { Uid = 1001, TalentId = 9 } },
        });

        Assert.NotNull(receivedProgress);
        Assert.Equal(1u, receivedProgress!.SelectedCount);
        Assert.Equal(11.2f, receivedProgress.RemainingSec, 3);

        // 断线或对局结束后拒绝发送
        net.State = NetworkState.Disconnected;
        Assert.False(session.SendTalentSelect(1u, 2u));
    }

    // ---------------------------------------------------------------- 18 个局内天赋目录完整性

    [Fact]
    public void TalentCatalog_DefinesAll18AlignedTalentsWithCategoriesAndMetadata()
    {
        Assert.Equal(18, TalentCatalog.TotalTalentCount);
        Assert.Equal(18, TalentCatalog.All.Count);

        var expectedNames = new Dictionary<uint, (string Name, TalentCategory Category)>
        {
            [1u] = ("子弹反弹+1", TalentCategory.General),
            [2u] = ("暴击回蓝", TalentCategory.General),
            [3u] = ("精准暴击", TalentCategory.General),
            [4u] = ("近战强化", TalentCategory.General),
            [5u] = ("破盾冲击波", TalentCategory.General),
            [6u] = ("生命护盾扩容", TalentCategory.General),
            [7u] = ("技能极速", TalentCategory.General),
            [8u] = ("并肩作战", TalentCategory.Coop),
            [9u] = ("场域共鸣回蓝", TalentCategory.Coop),
            [10u] = ("协战护盾", TalentCategory.Coop),
            [11u] = ("浴火救援", TalentCategory.Coop),
            [12u] = ("战术补给", TalentCategory.Coop),
            [13u] = ("多重火力", TalentCategory.General),
            [14u] = ("剑气纵横", TalentCategory.General),
            [15u] = ("元素剧变", TalentCategory.General),
            [16u] = ("雷霆脉动", TalentCategory.General),
            [17u] = ("巨化力场", TalentCategory.Coop),
            [18u] = ("元素共鸣弹", TalentCategory.Coop),
        };

        var seenIds = new HashSet<uint>();
        var generalCount = 0;
        var coopCount = 0;
        foreach (var entry in TalentCatalog.All)
        {
            Assert.True(seenIds.Add(entry.Id));
            Assert.True(expectedNames.TryGetValue(entry.Id, out var expected));
            Assert.Equal(expected.Name, entry.Name);
            Assert.Equal(expected.Category, entry.Category);
            Assert.Equal(expected.Category == TalentCategory.Coop, entry.IsCoop);
            Assert.False(string.IsNullOrWhiteSpace(entry.ShortName));
            Assert.False(string.IsNullOrWhiteSpace(entry.Description));
            Assert.False(string.IsNullOrWhiteSpace(entry.AccentColorHex));
            Assert.Equal(
                expected.Category == TalentCategory.Coop
                    ? TalentCatalog.CoopCategoryLabel
                    : TalentCatalog.GeneralCategoryLabel,
                entry.CategoryLabel);

            Assert.True(TalentCatalog.TryGet(entry.Id, out var lookedUp));
            Assert.Equal(entry, lookedUp);

            if (entry.Category == TalentCategory.General) generalCount++;
            else coopCount++;
        }

        Assert.Equal(11, generalCount);
        Assert.Equal(7, coopCount);
        Assert.False(TalentCatalog.TryGet(0u, out _));
        Assert.False(TalentCatalog.TryGet(99u, out _));
        Assert.Contains("99", TalentCatalog.Get(99u).Name);
    }

    [Fact]
    public void TalentCatalog_DescriptionsAlignWithServerAuthoritativeMechanics()
    {
        // P1-1：重点核查 ID 4 / 5 / 11 / 12 描述与服务端 talents.go 权威机制 100% 对齐，杜绝误导文案
        var melee = TalentCatalog.Get(4u);
        Assert.Contains("+25%", melee.Description);
        Assert.Contains("+3", melee.Description);
        Assert.Contains("+9", melee.Description);
        Assert.DoesNotContain("近战伤害", melee.Description);

        var shockwave = TalentCatalog.Get(5u);
        Assert.Contains("3.5u", shockwave.Description);
        Assert.Contains("30", shockwave.Description);
        Assert.Contains("5 秒", shockwave.Description);
        Assert.Contains("清除", shockwave.Description);
        Assert.DoesNotContain("震退", shockwave.Description);

        var reviveFury = TalentCatalog.Get(11u);
        Assert.Contains("5 秒", reviveFury.Description);
        Assert.Contains("狂暴", reviveFury.Description);
        Assert.Contains("双方", reviveFury.Description);
        Assert.DoesNotContain("加快救援", reviveFury.Description);

        var teamSupply = TalentCatalog.Get(12u);
        Assert.Contains("新小关", teamSupply.Description);
        Assert.Contains("战斗房", teamSupply.Description);
        Assert.Contains("+15", teamSupply.Description);
        Assert.Contains("+20", teamSupply.Description);
        Assert.DoesNotContain("药水", teamSupply.Description);
        Assert.DoesNotContain("能量球", teamSupply.Description);

        // 其余天赋关键数值同样精确对齐服务端常量
        Assert.Contains("+4", TalentCatalog.Get(2u).Description);
        Assert.Contains("+12%", TalentCatalog.Get(3u).Description);
        Assert.Contains("35%", TalentCatalog.Get(3u).Description);
        Assert.Contains("+20", TalentCatalog.Get(6u).Description);
        Assert.Contains("+15", TalentCatalog.Get(6u).Description);
        Assert.Contains("20%", TalentCatalog.Get(7u).Description);
        Assert.Contains("4.5u", TalentCatalog.Get(8u).Description);
        Assert.Contains("+15%", TalentCatalog.Get(8u).Description);
        Assert.Contains("+5", TalentCatalog.Get(9u).Description);
        Assert.Contains("+6", TalentCatalog.Get(10u).Description);
    }

    // ---------------------------------------------------------------- TalentSelectHudModel 状态流转

    [Fact]
    public void TalentSelectHudModel_OptimisticSelectionOverriddenByServerTimeoutAutoPick_NoGhostTalent()
    {
        var model = new TalentSelectHudModel();

        // 第 1 轮：候选 [1, 4, 8]，客户端在临界点乐观选中 B=8
        Assert.True(model.ApplyOffer(new TalentOffer
        {
            StageMajor = 1,
            StageMinor = 1,
            NextMajor = 1,
            NextMinor = 2,
            OptionIds = { 1u, 4u, 8u },
            TimeoutSec = 15.0f,
            TotalVoters = 2,
            OfferSeq = 1,
        }));
        Assert.True(model.TrySelectLocalByTalentId(8u, out var seq1));
        Assert.Equal(1u, seq1);
        Assert.Equal(8u, model.LocalSelectedTalentId);
        Assert.Equal(new[] { 8u }, model.OwnedTalents);

        // 在途心跳广播尚未记录本机选择（TalentId=0），乐观状态暂保留
        Assert.True(model.ApplyProgress(new TalentProgress
        {
            OfferSeq = 1,
            SelectedCount = 0,
            TotalVoters = 2,
            RemainingSec = 0.2f,
            Choices =
            {
                new TalentChoiceSummary { Uid = 1001, TalentId = 0 },
                new TalentChoiceSummary { Uid = 1002, TalentId = 0 },
            },
        }, localUid: 1001));
        Assert.Equal(8u, model.LocalSelectedTalentId);
        Assert.Equal(new[] { 8u }, model.OwnedTalents);

        // 服务端 15s 超时先一步自动兜底选中 A=1 并广播终态 Progress：必须清除幽灵天赋 8，严格收敛为 [1]
        Assert.True(model.ApplyProgress(new TalentProgress
        {
            OfferSeq = 1,
            SelectedCount = 2,
            TotalVoters = 2,
            RemainingSec = 0f,
            Choices =
            {
                new TalentChoiceSummary { Uid = 1001, TalentId = 1 },
                new TalentChoiceSummary { Uid = 1002, TalentId = 5 },
            },
        }, localUid: 1001));
        Assert.Equal(1u, model.LocalSelectedTalentId);
        Assert.Equal(new[] { 1u }, model.OwnedTalents);
        Assert.DoesNotContain(8u, model.OwnedTalents);

        // 切房保留权威 [1]；第 2 轮正常选中并被服务端确认
        Assert.True(model.OnRoomTransition());
        Assert.Equal(new[] { 1u }, model.OwnedTalents);

        Assert.True(model.ApplyOffer(new TalentOffer
        {
            StageMajor = 1,
            StageMinor = 3,
            NextMajor = 1,
            NextMinor = 4,
            OptionIds = { 2u, 6u, 11u },
            TimeoutSec = 15.0f,
            TotalVoters = 1,
            OfferSeq = 2,
        }));
        Assert.True(model.TrySelectLocalByTalentId(11u, out _));
        Assert.True(model.ApplyProgress(new TalentProgress
        {
            OfferSeq = 2,
            SelectedCount = 1,
            TotalVoters = 1,
            RemainingSec = 10f,
            Choices = { new TalentChoiceSummary { Uid = 1001, TalentId = 11 } },
        }, localUid: 1001));
        Assert.Equal(new[] { 1u, 11u }, model.OwnedTalents);

        // 第 3 轮再次发生乐观选择 12 与服务端超时自动选 3 竞态：既有 [1, 11] 完整保留，幽灵 12 被剔除
        Assert.True(model.OnRoomTransition());
        Assert.True(model.ApplyOffer(new TalentOffer
        {
            StageMajor = 1,
            StageMinor = 5,
            NextMajor = 2,
            NextMinor = 1,
            OptionIds = { 3u, 7u, 12u },
            TimeoutSec = 15.0f,
            TotalVoters = 1,
            OfferSeq = 3,
        }));
        Assert.True(model.TrySelectLocalByTalentId(12u, out _));
        Assert.Equal(new[] { 1u, 11u, 12u }, model.OwnedTalents);

        Assert.True(model.ApplyProgress(new TalentProgress
        {
            OfferSeq = 3,
            SelectedCount = 1,
            TotalVoters = 1,
            RemainingSec = 0f,
            Choices = { new TalentChoiceSummary { Uid = 1001, TalentId = 3 } },
        }, localUid: 1001));
        Assert.Equal(3u, model.LocalSelectedTalentId);
        Assert.Equal(new[] { 1u, 11u, 3u }, model.OwnedTalents);
        Assert.DoesNotContain(12u, model.OwnedTalents);
    }

    [Fact]
    public void TalentSelectHudModel_FullLifecycle_OfferSelectProgressTickRoomTransitionAndReset()
    {
        var model = new TalentSelectHudModel();
        Assert.False(model.Active);
        Assert.False(model.CanSubmitLocalSelection);
        Assert.Empty(model.OwnedTalents);

        // 1. 开窗（1-1 通关）
        var applied = model.ApplyOffer(new TalentOffer
        {
            StageMajor = 1,
            StageMinor = 1,
            NextMajor = 1,
            NextMinor = 2,
            OptionIds = { 1u, 8u, 10u },
            TimeoutSec = 15.0f,
            TotalVoters = 2,
            OfferSeq = 1,
        });
        Assert.True(applied);
        Assert.True(model.Active);
        Assert.False(model.IsSpectator);
        Assert.True(model.CanSubmitLocalSelection);
        Assert.Equal("1-1 通关 · 选择一项局内强化", model.HeaderTitle);
        Assert.Equal("即将进入 1-2", model.NextStageSubtitle);
        Assert.Equal(1.0f, model.CountdownRatio, 3);
        Assert.Equal("15s", model.CountdownText);

        // 2. 倒计时推进
        Assert.True(model.Tick(3.5f));
        Assert.Equal(11.5f, model.RemainingSec, 3);
        Assert.Equal("12s", model.CountdownText);
        Assert.InRange(model.CountdownRatio, 0.76f, 0.77f);

        // 3. DevAgent / UI 候选解析校验
        Assert.False(model.TryResolveSelection(99u, null, out _));
        Assert.False(model.TryResolveSelection(null, 3, out _));
        Assert.True(model.TryResolveSelection(null, 1, out var byIdx));
        Assert.Equal(8u, byIdx);
        Assert.True(model.TryResolveSelection(10u, null, out var byId));
        Assert.Equal(10u, byId);

        // 4. 本地选定第 2 张（index=1 -> talentId=8）后锁定并阻止重复提交
        Assert.True(model.TrySelectLocalByIndex(1, out var seq, out var chosenId));
        Assert.Equal(1u, seq);
        Assert.Equal(8u, chosenId);
        Assert.True(model.HasLocalSelected);
        Assert.False(model.CanSubmitLocalSelection);
        Assert.Equal(8u, model.LocalSelectedTalentId);
        Assert.Equal(new[] { 8u }, model.OwnedTalents);
        Assert.Contains("已选择 · 等待队友 (1/2)", model.ProgressSummaryText);
        Assert.False(model.TrySelectLocalByTalentId(1u, out _));

        // 5. 收到队友进度广播
        Assert.True(model.ApplyProgress(new TalentProgress
        {
            OfferSeq = 1,
            SelectedCount = 2,
            TotalVoters = 2,
            RemainingSec = 8.0f,
            Choices =
            {
                new TalentChoiceSummary { Uid = 1001, TalentId = 8 },
                new TalentChoiceSummary { Uid = 1002, TalentId = 4 },
            },
        }, localUid: 1001));
        Assert.Equal(2u, model.SelectedCount);
        Assert.Equal(8.0f, model.RemainingSec, 3);
        Assert.Contains("已选择 · 等待队友 (2/2)", model.ProgressSummaryText);
        // 去重：OwnedTalents 仍只含 1 条 8u
        Assert.Equal(new[] { 8u }, model.OwnedTalents);

        // 6. 切房自动关闭弹窗，但保留已获得天赋
        Assert.True(model.OnRoomTransition());
        Assert.False(model.Active);
        Assert.Empty(model.OptionIds);
        Assert.Equal(0u, model.LocalSelectedTalentId);
        Assert.Equal(new[] { 8u }, model.OwnedTalents);

        // 过期轮次 offer 被拒绝
        Assert.False(model.ApplyOffer(new TalentOffer { OfferSeq = 0 }));

        // 7. 第二轮（1-3 通关）：模拟服务端超时兜底自动为本地玩家分配天赋
        Assert.True(model.ApplyOffer(new TalentOffer
        {
            StageMajor = 1,
            StageMinor = 3,
            NextMajor = 1,
            NextMinor = 4,
            OptionIds = { 2u, 5u, 12u },
            TimeoutSec = 15.0f,
            TotalVoters = 2,
            OfferSeq = 2,
        }));
        Assert.True(model.ApplyProgress(new TalentProgress
        {
            OfferSeq = 2,
            SelectedCount = 2,
            TotalVoters = 2,
            RemainingSec = 0f,
            Choices = { new TalentChoiceSummary { Uid = 1001, TalentId = 12 } },
        }, localUid: 1001));
        Assert.Equal(12u, model.LocalSelectedTalentId);
        Assert.Equal(new[] { 8u, 12u }, model.OwnedTalents);

        // 8. 结算/重开清空全部状态与已选天赋
        model.ResetMatch();
        Assert.False(model.Active);
        Assert.Equal(0u, model.OfferSeq);
        Assert.Empty(model.OwnedTalents);
    }

    [Fact]
    public void TalentSelectHudModel_SpectatorMode_DisablesSelectionAndShowsWaitBanner()
    {
        var model = new TalentSelectHudModel();
        Assert.True(model.ApplyOffer(new TalentOffer
        {
            StageMajor = 2,
            StageMinor = 3,
            NextMajor = 2,
            NextMinor = 4,
            TimeoutSec = 15.0f,
            TotalVoters = 2,
            OfferSeq = 4,
        }));

        Assert.True(model.Active);
        Assert.True(model.IsSpectator);
        Assert.False(model.CanSubmitLocalSelection);
        Assert.Equal("2-3 通关 · 选择一项局内强化", model.HeaderTitle);
        Assert.Equal("等待存活队友选择局内强化 (0/2)", model.ProgressSummaryText);
        Assert.False(model.TrySelectLocalByIndex(0, out _, out _));

        Assert.True(model.ApplyProgress(new TalentProgress
        {
            OfferSeq = 4,
            SelectedCount = 1,
            TotalVoters = 2,
            RemainingSec = 6.5f,
        }));
        Assert.Equal("等待存活队友选择局内强化 (1/2)", model.ProgressSummaryText);

        // 切房关闭观战提示
        Assert.True(model.OnRoomTransition());
        Assert.False(model.Active);
    }

    // ---------------------------------------------------------------- 小地图多章节号（3×5）格式化

    [Theory]
    [InlineData(1u, 1u, "1-1")]
    [InlineData(1u, 5u, "1-5")]
    [InlineData(2u, 3u, "2-3")]
    [InlineData(2u, 5u, "2-5")]
    [InlineData(3u, 5u, "3-5")]
    [InlineData(9u, 9u, "3-5")]
    public void MinimapAndHud_FormatThreeByFiveStageLabelsAccurately(uint major, uint minor, string expected)
    {
        var layout = new FloorLayout
        {
            MajorStage = major,
            MinorStage = minor,
            TotalMinorStages = 5,
            CurrentNodeId = 1,
            Nodes =
            {
                new FloorNodeMeta
                {
                    NodeId = 1,
                    GridX = 2,
                    GridY = 2,
                    MapId = 1,
                    Role = (uint)DungeonRoomRole.Start,
                    DoorsMask = DungeonDoorMask.East,
                    Visited = true,
                    Cleared = true,
                },
            },
        };

        var minimap = DungeonMinimapModel.FromFloorLayout(layout);
        Assert.Equal(5u, minimap.TotalMinorStages);
        Assert.Equal(expected, minimap.StageText);

        var hud = new GameHudModel(
            Health: new(100, 100),
            Mana: new(200, 200),
            Shield: new(50, 50),
            MajorStage: (int)major,
            MinorStage: (int)minor,
            StageRoomName: "地牢大厅");
        Assert.Equal(expected, hud.StageText);
        Assert.Equal($"{expected} · 地牢大厅", hud.StageDisplayText);
    }

    private sealed class FakeNetworkClient : INetworkMessageClient
    {
        private readonly Dictionary<MsgId, List<Action<IMessage>>> _handlers = new();

        public NetworkState State { get; set; } = NetworkState.Connected;
        public ulong Uid { get; set; } = 1;
        public string Name { get; set; } = "tester";
        public List<IMessage> Sent { get; } = new();

        public event Action? Connected;
        public event Action<string>? Disconnected;

        public void Send<T>(T message) where T : IMessage => Sent.Add(message);

        public IDisposable Subscribe<T>(Action<T> handler) where T : IMessage
        {
            var id = EnvelopeCodec.MsgIdFor<T>();
            if (!_handlers.TryGetValue(id, out var list))
                _handlers[id] = list = new List<Action<IMessage>>();
            Action<IMessage> wrap = msg => handler((T)msg);
            list.Add(wrap);
            return new Sub(() => list.Remove(wrap));
        }

        public NetworkTransportStats GetTransportStats() => default;

        public void Disconnect(string reason = "")
        {
            State = NetworkState.Disconnected;
            Disconnected?.Invoke(reason);
        }

        public void Push<T>(T message) where T : IMessage
        {
            var id = EnvelopeCodec.MsgIdFor<T>();
            if (!_handlers.TryGetValue(id, out var list)) return;
            foreach (var h in list.ToArray()) h(message);
        }

        public void TriggerConnected() => Connected?.Invoke();
        public void TriggerDisconnected(string reason) => Disconnected?.Invoke(reason);

        private sealed class Sub(Action remove) : IDisposable
        {
            private Action? _remove = remove;
            public void Dispose() { _remove?.Invoke(); _remove = null; }
        }
    }
}
