package lobby

import (
	"context"
	"strings"
	"testing"
	"time"

	"knight-server/internal/event"
	"knight-server/internal/kcp2k"
	"knight-server/internal/protocol"

	knight "knight-server/protogen"
)

type fakeGate struct {
	sent map[string][]*knight.Envelope
}

func newFakeGate() *fakeGate { return &fakeGate{sent: make(map[string][]*knight.Envelope)} }

func (g *fakeGate) Send(connID string, data []byte, _ kcp2k.Channel) {
	if env, err := protocol.Decode(data); err == nil {
		g.sent[connID] = append(g.sent[connID], env)
	}
}

type fakeUIDSender struct {
	sent map[uint64][]*knight.Envelope
}

func newFakeUIDSender() *fakeUIDSender { return &fakeUIDSender{sent: make(map[uint64][]*knight.Envelope)} }

func (u *fakeUIDSender) SendToUID(uid uint64, data []byte, _ kcp2k.Channel) bool {
	if env, err := protocol.Decode(data); err == nil {
		u.sent[uid] = append(u.sent[uid], env)
	}
	return true
}

func (u *fakeUIDSender) drain(uid uint64) []*knight.Envelope {
	out := u.sent[uid]
	u.sent[uid] = nil
	return out
}

type fakeCharChecker struct {
	owned map[uint64]map[uint32]uint32 // uid -> charID -> level
	calls int
}

func (c *fakeCharChecker) GetCharacterLevel(_ context.Context, uid uint64, characterID uint32) (uint32, bool, error) {
	c.calls++
	if m, ok := c.owned[uid]; ok {
		if lv, has := m[characterID]; has {
			return lv, true, nil
		}
	}
	return 0, false, nil
}

func TestSetLoadoutAndStartGamePropagatesLoadouts(t *testing.T) {
	bus := event.NewBus()
	gate := newFakeGate()
	uidSender := newFakeUIDSender()
	checker := &fakeCharChecker{
		owned: map[uint64]map[uint32]uint32{
			1: {1: 3, 2: 5},
		},
	}

	var started event.GameStartedArgs
	event.Subscribe(bus, event.GameStarted, func(args event.GameStartedArgs) {
		started = args
	})

	now := time.Date(2026, 11, 27, 12, 0, 0, 0, time.UTC)
	mgr := NewManager(Config{
		MaxPlayers:       4,
		MinPlayers:       1,
		MaxRooms:         8,
		CharacterChecker: checker,
		Now:              func() time.Time { return now },
	}, gate, uidSender, bus)

	// 创建房间：默认角色 1 带出数据库等级 3
	mgr.Route(1, "alice", "c1", &knight.Envelope{
		MsgId:   knight.MsgId_MSG_CREATE_ROOM_REQ,
		Payload: &knight.Envelope_CreateRoomReq{CreateRoomReq: &knight.CreateRoomReq{}},
	})
	msgs := uidSender.drain(1)
	if len(msgs) != 1 || msgs[0].GetRoomStatePush().Members[0].CharacterLevel != 3 {
		t.Fatalf("expected initial default char lv=3, got %+v", msgs)
	}

	// 切换至未持有角色 3 -> 拒绝
	mgr.Route(1, "alice", "c1", &knight.Envelope{
		MsgId:   knight.MsgId_MSG_SET_LOADOUT,
		Payload: &knight.Envelope_SetLoadout{SetLoadout: &knight.SetLoadout{CharacterId: 3, WeaponId: 1}},
	})
	if len(gate.sent["c1"]) != 1 || gate.sent["c1"][0].GetError().Code != knight.ErrorCode_ERR_INVALID_REQUEST {
		t.Fatalf("expected ERR_INVALID_REQUEST for unowned character, got %+v", gate.sent["c1"])
	}

	// 推进时钟越过 200ms 限频间隔后，切换至无效武器 9 -> 拒绝
	now = now.Add(250 * time.Millisecond)
	mgr.Route(1, "alice", "c1", &knight.Envelope{
		MsgId:   knight.MsgId_MSG_SET_LOADOUT,
		Payload: &knight.Envelope_SetLoadout{SetLoadout: &knight.SetLoadout{CharacterId: 2, WeaponId: 9}},
	})
	if len(gate.sent["c1"]) != 2 {
		t.Fatalf("expected error for invalid weapon_id")
	}

	// 再次推进时钟越过 200ms 限频间隔后，切换至已持有角色 2 (lv5) + 武器 5 -> 成功广播 RoomStatePush
	now = now.Add(250 * time.Millisecond)
	mgr.Route(1, "alice", "c1", &knight.Envelope{
		MsgId:   knight.MsgId_MSG_SET_LOADOUT,
		Payload: &knight.Envelope_SetLoadout{SetLoadout: &knight.SetLoadout{CharacterId: 2, WeaponId: 5}},
	})
	msgs = uidSender.drain(1)
	if len(msgs) != 1 {
		t.Fatalf("expected RoomStatePush, got %d", len(msgs))
	}
	mem := msgs[0].GetRoomStatePush().Members[0]
	if mem.CharacterId != 2 || mem.WeaponId != 5 || mem.CharacterLevel != 5 {
		t.Fatalf("unexpected member loadout: %+v", mem)
	}

	// 开局：GameStartedArgs 应携带 PlayerLoadouts
	mgr.Route(1, "alice", "c1", &knight.Envelope{
		MsgId:   knight.MsgId_MSG_START_GAME,
		Payload: &knight.Envelope_StartGame{StartGame: &knight.StartGame{}},
	})
	if len(started.PlayerLoadouts) != 1 || started.PlayerLoadouts[0].CharacterID != 2 || started.PlayerLoadouts[0].WeaponID != 5 || started.PlayerLoadouts[0].CharacterLevel != 5 {
		t.Fatalf("unexpected GameStartedArgs.PlayerLoadouts: %+v", started.PlayerLoadouts)
	}
}

func TestRoomChatBroadcastAndValidation(t *testing.T) {
	bus := event.NewBus()
	gate := newFakeGate()
	uidSender := newFakeUIDSender()
	mgr := NewManager(Config{MaxPlayers: 4, MinPlayers: 1, MaxRooms: 8}, gate, uidSender, bus)

	// 未在房间内发言 -> ERR_INVALID_REQUEST
	mgr.Route(1, "alice", "c1", &knight.Envelope{
		MsgId:   knight.MsgId_MSG_ROOM_CHAT_REQ,
		Payload: &knight.Envelope_RoomChatReq{RoomChatReq: &knight.RoomChatReq{Content: "hi"}},
	})
	if len(gate.sent["c1"]) != 1 || gate.sent["c1"][0].GetError().Code != knight.ErrorCode_ERR_INVALID_REQUEST {
		t.Fatalf("expected error when chatting outside room")
	}

	// 建房 + 加入
	mgr.Route(1, "alice", "c1", &knight.Envelope{
		MsgId:   knight.MsgId_MSG_CREATE_ROOM_REQ,
		Payload: &knight.Envelope_CreateRoomReq{CreateRoomReq: &knight.CreateRoomReq{}},
	})
	roomID := uidSender.drain(1)[0].GetRoomStatePush().RoomId
	mgr.Route(2, "bob", "c2", &knight.Envelope{
		MsgId:   knight.MsgId_MSG_JOIN_ROOM_REQ,
		Payload: &knight.Envelope_JoinRoomReq{JoinRoomReq: &knight.JoinRoomReq{RoomId: roomID}},
	})
	uidSender.drain(1)
	uidSender.drain(2)

	// 空白/超长消息被拒绝
	mgr.Route(1, "alice", "c1", &knight.Envelope{
		MsgId:   knight.MsgId_MSG_ROOM_CHAT_REQ,
		Payload: &knight.Envelope_RoomChatReq{RoomChatReq: &knight.RoomChatReq{Content: "   "}},
	})
	mgr.Route(1, "alice", "c1", &knight.Envelope{
		MsgId:   knight.MsgId_MSG_ROOM_CHAT_REQ,
		Payload: &knight.Envelope_RoomChatReq{RoomChatReq: &knight.RoomChatReq{Content: strings.Repeat("你", 201)}},
	})
	if len(gate.sent["c1"]) != 3 {
		t.Fatalf("expected 2 validation errors, total errors=%d", len(gate.sent["c1"]))
	}

	// 合法消息 trim 后广播给房间内全体成员
	mgr.Route(1, "alice", "c1", &knight.Envelope{
		MsgId:   knight.MsgId_MSG_ROOM_CHAT_REQ,
		Payload: &knight.Envelope_RoomChatReq{RoomChatReq: &knight.RoomChatReq{Content: "  出发打Boss！ "}},
	})
	for _, uid := range []uint64{1, 2} {
		got := uidSender.drain(uid)
		if len(got) != 1 {
			t.Fatalf("uid=%d expected 1 chat push, got %d", uid, len(got))
		}
		push := got[0].GetRoomChatPush()
		if push == nil || push.SenderUid != 1 || push.SenderName != "alice" || push.Content != "出发打Boss！" || push.TimestampMs <= 0 {
			t.Fatalf("uid=%d unexpected chat push: %+v", uid, push)
		}
	}
}

func TestSetLoadoutRateLimit(t *testing.T) {
	bus := event.NewBus()
	gate := newFakeGate()
	uidSender := newFakeUIDSender()
	checker := &fakeCharChecker{
		owned: map[uint64]map[uint32]uint32{
			1: {1: 1, 2: 3},
		},
	}

	now := time.Date(2026, 11, 27, 12, 0, 0, 0, time.UTC)
	mgr := NewManager(Config{
		MaxPlayers:       4,
		MinPlayers:       1,
		MaxRooms:         8,
		CharacterChecker: checker,
		Now:              func() time.Time { return now },
	}, gate, uidSender, bus)

	mgr.Route(1, "alice", "c1", &knight.Envelope{
		MsgId:   knight.MsgId_MSG_CREATE_ROOM_REQ,
		Payload: &knight.Envelope_CreateRoomReq{CreateRoomReq: &knight.CreateRoomReq{}},
	})
	uidSender.drain(1)
	callsAfterCreate := checker.calls

	// 首次 SetLoadout 成功
	mgr.Route(1, "alice", "c1", &knight.Envelope{
		MsgId:   knight.MsgId_MSG_SET_LOADOUT,
		Payload: &knight.Envelope_SetLoadout{SetLoadout: &knight.SetLoadout{CharacterId: 2, WeaponId: 2}},
	})
	if len(uidSender.drain(1)) != 1 {
		t.Fatal("expected first SetLoadout to succeed")
	}
	if checker.calls != callsAfterCreate+1 {
		t.Fatalf("expected checker called once, got %d", checker.calls-callsAfterCreate)
	}

	// 100ms 内再次 SetLoadout -> 触发 200ms 限频，返回 ERR_INVALID_REQUEST 且不触达 CharacterChecker
	now = now.Add(100 * time.Millisecond)
	mgr.Route(1, "alice", "c1", &knight.Envelope{
		MsgId:   knight.MsgId_MSG_SET_LOADOUT,
		Payload: &knight.Envelope_SetLoadout{SetLoadout: &knight.SetLoadout{CharacterId: 1, WeaponId: 3}},
	})
	if len(gate.sent["c1"]) != 1 || gate.sent["c1"][0].GetError().Code != knight.ErrorCode_ERR_INVALID_REQUEST {
		t.Fatalf("expected ERR_INVALID_REQUEST on rapid SetLoadout, got %+v", gate.sent["c1"])
	}
	if checker.calls != callsAfterCreate+1 {
		t.Fatalf("rate-limited SetLoadout should not query CharacterChecker, calls=%d", checker.calls)
	}

	// 间隔达到 200ms 后允许再次切换
	now = now.Add(100 * time.Millisecond)
	mgr.Route(1, "alice", "c1", &knight.Envelope{
		MsgId:   knight.MsgId_MSG_SET_LOADOUT,
		Payload: &knight.Envelope_SetLoadout{SetLoadout: &knight.SetLoadout{CharacterId: 1, WeaponId: 3}},
	})
	got := uidSender.drain(1)
	if len(got) != 1 || got[0].GetRoomStatePush().Members[0].WeaponId != 3 {
		t.Fatalf("expected SetLoadout to succeed after 200ms, got %+v", got)
	}
}

func TestRoomChatRateLimitAndRunningStateRejected(t *testing.T) {
	bus := event.NewBus()
	gate := newFakeGate()
	uidSender := newFakeUIDSender()
	now := time.Date(2026, 11, 27, 12, 0, 0, 0, time.UTC)

	mgr := NewManager(Config{
		MaxPlayers: 4,
		MinPlayers: 1,
		MaxRooms:   8,
		Now:        func() time.Time { return now },
	}, gate, uidSender, bus)

	mgr.Route(1, "alice", "c1", &knight.Envelope{
		MsgId:   knight.MsgId_MSG_CREATE_ROOM_REQ,
		Payload: &knight.Envelope_CreateRoomReq{CreateRoomReq: &knight.CreateRoomReq{}},
	})
	uidSender.drain(1)

	// 第 1 条聊天成功
	mgr.Route(1, "alice", "c1", &knight.Envelope{
		MsgId:   knight.MsgId_MSG_ROOM_CHAT_REQ,
		Payload: &knight.Envelope_RoomChatReq{RoomChatReq: &knight.RoomChatReq{Content: "first"}},
	})
	if len(uidSender.drain(1)) != 1 {
		t.Fatal("expected first chat push")
	}

	// 500ms 后发送第 2 条 -> 触发 1s 限频，返回 ERR_INVALID_REQUEST 且不广播
	now = now.Add(500 * time.Millisecond)
	mgr.Route(1, "alice", "c1", &knight.Envelope{
		MsgId:   knight.MsgId_MSG_ROOM_CHAT_REQ,
		Payload: &knight.Envelope_RoomChatReq{RoomChatReq: &knight.RoomChatReq{Content: "too fast"}},
	})
	if len(gate.sent["c1"]) != 1 || gate.sent["c1"][0].GetError().Code != knight.ErrorCode_ERR_INVALID_REQUEST {
		t.Fatalf("expected ERR_INVALID_REQUEST on rapid chat, got %+v", gate.sent["c1"])
	}
	if len(uidSender.drain(1)) != 0 {
		t.Fatal("rate-limited chat must not broadcast")
	}

	// 满 1s 后发送成功
	now = now.Add(500 * time.Millisecond)
	mgr.Route(1, "alice", "c1", &knight.Envelope{
		MsgId:   knight.MsgId_MSG_ROOM_CHAT_REQ,
		Payload: &knight.Envelope_RoomChatReq{RoomChatReq: &knight.RoomChatReq{Content: "second"}},
	})
	if got := uidSender.drain(1); len(got) != 1 || got[0].GetRoomChatPush().GetContent() != "second" {
		t.Fatalf("expected second chat push after 1s, got %+v", got)
	}

	// 开局进入 ROOM_RUNNING 后禁止聊天
	mgr.Route(1, "alice", "c1", &knight.Envelope{
		MsgId:   knight.MsgId_MSG_START_GAME,
		Payload: &knight.Envelope_StartGame{StartGame: &knight.StartGame{}},
	})
	uidSender.drain(1)

	now = now.Add(2 * time.Second)
	mgr.Route(1, "alice", "c1", &knight.Envelope{
		MsgId:   knight.MsgId_MSG_ROOM_CHAT_REQ,
		Payload: &knight.Envelope_RoomChatReq{RoomChatReq: &knight.RoomChatReq{Content: "in running room"}},
	})
	if len(gate.sent["c1"]) != 2 || gate.sent["c1"][1].GetError().Code != knight.ErrorCode_ERR_INVALID_REQUEST {
		t.Fatalf("expected ERR_INVALID_REQUEST when chatting in ROOM_RUNNING, got %+v", gate.sent["c1"])
	}
	if len(uidSender.drain(1)) != 0 {
		t.Fatal("chat in ROOM_RUNNING must not broadcast")
	}
}

func TestStartGameGridDungeonConfigPropagation(t *testing.T) {
	const fixedSeed uint64 = 20261205
	wantMaps := []uint32{1, 3, 4, 10, 11, 12}

	bus := event.NewBus()
	gate := newFakeGate()
	uidSender := newFakeUIDSender()

	var started event.GameStartedArgs
	event.Subscribe(bus, event.GameStarted, func(args event.GameStartedArgs) {
		started = args
	})

	mgr := NewManager(Config{
		MaxPlayers:     4,
		MinPlayers:     1,
		MaxRooms:       8,
		UseGridDungeon: true,
		SeedGenerator:  func() uint64 { return fixedSeed },
		DungeonGenerator: func(seed uint64) []uint32 {
			if seed != fixedSeed {
				t.Errorf("DungeonGenerator got seed=%d, want %d", seed, fixedSeed)
			}
			return append([]uint32(nil), wantMaps...)
		},
	}, gate, uidSender, bus)

	mgr.Route(1, "alice", "c1", &knight.Envelope{
		MsgId:   knight.MsgId_MSG_CREATE_ROOM_REQ,
		Payload: &knight.Envelope_CreateRoomReq{CreateRoomReq: &knight.CreateRoomReq{}},
	})
	uidSender.drain(1)

	mgr.Route(1, "alice", "c1", &knight.Envelope{
		MsgId:   knight.MsgId_MSG_START_GAME,
		Payload: &knight.Envelope_StartGame{StartGame: &knight.StartGame{}},
	})

	var gs *knight.GameStart
	for _, env := range uidSender.drain(1) {
		if m := env.GetGameStart(); m != nil {
			gs = m
		}
	}
	if gs == nil || gs.Seed != fixedSeed {
		t.Fatalf("expected GameStart with seed=%d, got %+v", fixedSeed, gs)
	}
	if len(gs.MapIds) != len(wantMaps) {
		t.Fatalf("GameStart.MapIds=%v, want %v", gs.MapIds, wantMaps)
	}
	for i := range wantMaps {
		if gs.MapIds[i] != wantMaps[i] {
			t.Fatalf("GameStart.MapIds[%d]=%d, want %d", i, gs.MapIds[i], wantMaps[i])
		}
	}
	if !started.UseGridDungeon {
		t.Fatal("expected GameStartedArgs.UseGridDungeon=true when configured")
	}
	if len(started.MapIDs) != len(wantMaps) {
		t.Fatalf("GameStartedArgs.MapIDs=%v, want %v", started.MapIDs, wantMaps)
	}
}
