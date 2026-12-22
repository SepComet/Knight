package lobby

import (
	"sync"
	"testing"

	"knight-server/internal/event"

	knight "knight-server/protogen"
)

func TestRoomsSnapshotForceCloseAndMinPlayers(t *testing.T) {
	bus := event.NewBus()
	gate := newFakeGate()
	uidSender := newFakeUIDSender()

	var destroyed []uint32
	event.Subscribe(bus, event.RoomDestroyed, func(a event.RoomDestroyedArgs) {
		destroyed = append(destroyed, a.RoomID)
	})

	mgr := NewManager(Config{
		MaxPlayers: 4,
		MinPlayers: 2,
		MaxRooms:   8,
	}, gate, uidSender, bus)

	if got := mgr.MinPlayers(); got != 2 {
		t.Fatalf("initial MinPlayers = %d, want 2", got)
	}
	if snap := mgr.RoomsSnapshot(); len(snap) != 0 {
		t.Fatalf("initial RoomsSnapshot = %+v, want empty", snap)
	}

	// 创建加密房 1（仅 1 人，MinPlayers=2 时无法开局）
	mgr.Route(101, "alice", "c1", &knight.Envelope{
		MsgId:   knight.MsgId_MSG_CREATE_ROOM_REQ,
		Payload: &knight.Envelope_CreateRoomReq{CreateRoomReq: &knight.CreateRoomReq{Password: "1234"}},
	})
	uidSender.drain(101)

	snap := mgr.RoomsSnapshot()
	if len(snap) != 1 {
		t.Fatalf("RoomsSnapshot len = %d, want 1", len(snap))
	}
	if snap[0].RoomID != 1 || snap[0].State != "WAITING" || !snap[0].HasPassword ||
		snap[0].OwnerUID != 101 || snap[0].PlayerCount != 1 || snap[0].MaxPlayers != 4 || len(snap[0].Members) != 1 {
		t.Fatalf("unexpected room snapshot: %+v", snap[0])
	}

	// MinPlayers=2 时 1 人开局失败
	mgr.Route(101, "alice", "c1", &knight.Envelope{
		MsgId:   knight.MsgId_MSG_START_GAME,
		Payload: &knight.Envelope_StartGame{StartGame: &knight.StartGame{}},
	})
	if len(gate.sent["c1"]) != 1 || gate.sent["c1"][0].GetError().Code != knight.ErrorCode_ERR_INVALID_REQUEST {
		t.Fatalf("expected not enough players error, got %+v", gate.sent["c1"])
	}

	// 运行时热更 MinPlayers=1（含越界钳制验证）
	mgr.SetMinPlayers(0)
	if mgr.MinPlayers() != 1 {
		t.Fatalf("MinPlayers clamped low = %d, want 1", mgr.MinPlayers())
	}
	mgr.SetMinPlayers(99)
	if mgr.MinPlayers() != 4 {
		t.Fatalf("MinPlayers clamped high = %d, want 4", mgr.MinPlayers())
	}
	mgr.SetMinPlayers(1)

	// 强制解散等待房 1
	if mgr.ForceCloseRoom(999) {
		t.Fatal("ForceCloseRoom on unknown room should return false")
	}
	if !mgr.ForceCloseRoom(1) {
		t.Fatal("ForceCloseRoom on WAITING room 1 should return true")
	}
	if mgr.RoomCount() != 0 || len(mgr.RoomsSnapshot()) != 0 {
		t.Fatalf("room 1 should be removed after ForceCloseRoom, count=%d", mgr.RoomCount())
	}
	if len(destroyed) != 1 || destroyed[0] != 1 {
		t.Fatalf("destroyed events = %+v, want [1]", destroyed)
	}
	msgs := uidSender.drain(101)
	if len(msgs) != 1 || msgs[0].GetRoomStatePush().GetState() != knight.RoomSessionState_ROOM_CLOSED {
		t.Fatalf("expected ROOM_CLOSED push, got %+v", msgs)
	}

	// 新建房 2 并在 MinPlayers=1 下直接开局 -> RUNNING 房间不由 lobby.ForceCloseRoom 直接解散
	mgr.Route(101, "alice", "c1", &knight.Envelope{
		MsgId:   knight.MsgId_MSG_CREATE_ROOM_REQ,
		Payload: &knight.Envelope_CreateRoomReq{CreateRoomReq: &knight.CreateRoomReq{}},
	})
	mgr.Route(101, "alice", "c1", &knight.Envelope{
		MsgId:   knight.MsgId_MSG_START_GAME,
		Payload: &knight.Envelope_StartGame{StartGame: &knight.StartGame{}},
	})
	if snap := mgr.RoomsSnapshot(); len(snap) != 1 || snap[0].State != "RUNNING" {
		t.Fatalf("expected room 2 RUNNING, got %+v", snap)
	}
	if mgr.ForceCloseRoom(2) {
		t.Fatal("ForceCloseRoom should return false for RUNNING room (handled by world)")
	}

	// 并发读写 MinPlayers 与 RoomsSnapshot 无竞态
	var wg sync.WaitGroup
	for i := 0; i < 4; i++ {
		wg.Add(1)
		go func(id int) {
			defer wg.Done()
			for j := 0; j < 50; j++ {
				mgr.SetMinPlayers((id+j)%4 + 1)
				_ = mgr.MinPlayers()
				_ = mgr.RoomsSnapshot()
			}
		}(i)
	}
	wg.Wait()
}
