package benchmark_test

import (
	"fmt"
	"net"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"knight-server/internal/event"
	"knight-server/internal/kcp2k"
	"knight-server/internal/protocol"
	"knight-server/internal/session"
	"knight-server/internal/tcp"

	knight "knight-server/protogen"
)

type benchValidator struct{}

func (benchValidator) Validate(token string) (uint64, string, bool) {
	if token == "bench-token" {
		return 1001, "BenchPlayer", true
	}
	return 0, "", false
}

type benchRouter struct {
	receivedInputs atomic.Int64
	uplinkBytes    atomic.Int64
	codec          protocol.Codec
}

func (r *benchRouter) Route(_ uint64, _ string, _ string, env *knight.Envelope) {
	if env.GetInputBatch() != nil {
		r.receivedInputs.Add(1)
	}
}

func makeSampleInputBatch(tick uint32) *knight.Envelope {
	return &knight.Envelope{
		Payload: &knight.Envelope_InputBatch{
			InputBatch: &knight.InputBatch{
				FirstSeq: tick*2 + 1,
				Inputs: []*knight.InputCmd{
					{Seq: tick*2 + 1, MoveX: 0.707, MoveY: -0.707, AimAngle: 45.5, Buttons: 1},
					{Seq: tick*2 + 2, MoveX: 0.800, MoveY: -0.600, AimAngle: 48.0, Buttons: 1},
				},
			},
		},
	}
}

func makeSampleSnapshot(tick uint32) *knight.Envelope {
	entities := make([]*knight.EntityState, 0, 20)
	// 4 players
	for i := uint32(0); i < 4; i++ {
		entities = append(entities, &knight.EntityState{
			EntityId:         100 + i,
			Type:             knight.EntityType_ENTITY_PLAYER,
			PosX:             12.5 + float32(i)*1.5,
			PosY:             8.25 + float32(tick%10)*0.1,
			Facing:           45.0 + float32(i)*15,
			State:            knight.EntityAnimState_ANIM_MOVING,
			Hp:               80,
			MaxHp:            100,
			PlayerUid:        1001 + uint64(i),
			ConfigId:         1,
			SkillCdRemaining: 2.5,
			SkillCdTotal:     5.0,
			StatusFlags:      1,
			WeaponId:         3,
		})
	}
	// 8 enemies
	for i := uint32(0); i < 8; i++ {
		entities = append(entities, &knight.EntityState{
			EntityId: 200 + i,
			Type:     knight.EntityType_ENTITY_ENEMY,
			PosX:     20.0 + float32(i)*0.8,
			PosY:     14.0 - float32(i)*0.4,
			Facing:   180.0,
			State:    knight.EntityAnimState_ANIM_ATTACKING,
			Hp:       45,
			MaxHp:    60,
			ConfigId: 12,
		})
	}
	// 6 projectiles
	for i := uint32(0); i < 6; i++ {
		entities = append(entities, &knight.EntityState{
			EntityId: 300 + i,
			Type:     knight.EntityType_ENTITY_PROJECTILE,
			PosX:     15.0 + float32(i)*0.9,
			PosY:     10.0 + float32(i)*0.3,
			Facing:   30.0,
			State:    knight.EntityAnimState_ANIM_MOVING,
			Hp:       1,
			MaxHp:    1,
			ConfigId: 5,
		})
	}
	// 2 pickups
	for i := uint32(0); i < 2; i++ {
		entities = append(entities, &knight.EntityState{
			EntityId: 400 + i,
			Type:     knight.EntityType_ENTITY_PICKUP,
			PosX:     9.0 + float32(i)*2.0,
			PosY:     7.0,
			State:    knight.EntityAnimState_ANIM_IDLE,
			ConfigId: 2,
		})
	}
	return &knight.Envelope{
		Payload: &knight.Envelope_Snapshot{
			Snapshot: &knight.Snapshot{
				Tick:          tick,
				LastInputSeq:  tick*2 + 2,
				BaselineSeq:   0,
				Entities:      entities,
			},
		},
	}
}

func makeSampleDamage(tick uint32) *knight.Envelope {
	return &knight.Envelope{
		Payload: &knight.Envelope_DamageEvent{
			DamageEvent: &knight.DamageEvent{
				AttackerId: 100,
				TargetId:   201,
				PosX:       20.8,
				PosY:       13.6,
				NewHp:      27,
				Damage:     18,
			},
		},
	}
}

func makeSampleSkill(tick uint32) *knight.Envelope {
	return &knight.Envelope{
		Payload: &knight.Envelope_SkillEvent{
			SkillEvent: &knight.SkillEvent{
				CasterId:    100,
				SkillId:     1,
				PosX:        12.5,
				PosY:        8.25,
				DirAngle:    30.0,
				CooldownSec: 5.0,
			},
		},
	}
}

type bwResult struct {
	name             string
	durationSec      float64
	uplinkMsgs       int
	downlinkMsgs     int
	uplinkPayloadB   int64
	downlinkPayloadB int64
	uplinkFramedB    int64
	downlinkFramedB  int64
	avgInputB        float64
	avgSnapshotB     float64
}

func estimateKCPFramedBytes(payloadLen int) int64 {
	// kcp2k adds 1-byte Channel header, KCP MTU=1200 with 24-byte IKCP_OVERHEAD -> 1176B MSS
	const kcpOverhead = 24
	const kcpMSS = 1200 - kcpOverhead
	totalLen := 1 + payloadLen
	segs := (totalLen + kcpMSS - 1) / kcpMSS
	if segs < 1 {
		segs = 1
	}
	return int64(totalLen + segs*kcpOverhead)
}

func TestGameplayBandwidthComparison(t *testing.T) {
	const (
		ticks       = 90 // 3 seconds @ 30Hz
		durationSec = 3.0
	)

	configs := []struct {
		transport string
		codecName string
		codec     protocol.Codec
	}{
		{"kcp", "protobuf", protocol.ProtobufCodec{}},
		{"kcp", "json", protocol.JSONCodec{}},
		{"tcp", "protobuf", protocol.ProtobufCodec{}},
		{"tcp", "json", protocol.JSONCodec{}},
	}

	results := make([]bwResult, 0, len(configs))
	for _, cfg := range configs {
		res := runBandwidthScenario(t, cfg.transport, cfg.codecName, cfg.codec, ticks, durationSec)
		results = append(results, res)
	}

	t.Log("\n=== Gameplay Bandwidth Benchmark (3s @ 30Hz, 20 entities/snapshot, 2 inputs/batch) ===")
	t.Logf("%-14s | %10s | %10s | %10s | %10s | %9s | %10s",
		"Mode", "Up(KB/s)", "Down(KB/s)", "Total(KB/s)", "Framed(KB/s)", "Input(B)", "Snap(B)")
	t.Log("---------------+------------+------------+------------+--------------+-----------+-----------")
	for _, r := range results {
		upKBs := float64(r.uplinkPayloadB) / 1024.0 / r.durationSec
		downKBs := float64(r.downlinkPayloadB) / 1024.0 / r.durationSec
		totKBs := upKBs + downKBs
		framedKBs := float64(r.uplinkFramedB+r.downlinkFramedB) / 1024.0 / r.durationSec
		t.Logf("%-14s | %10.2f | %10.2f | %10.2f | %12.2f | %9.1f | %10.1f",
			r.name, upKBs, downKBs, totKBs, framedKBs, r.avgInputB, r.avgSnapshotB)
	}
}

func runBandwidthScenario(
	t *testing.T,
	transport string,
	codecName string,
	codec protocol.Codec,
	ticks int,
	durationSec float64,
) bwResult {
	t.Helper()

	var (
		mgr    *session.Manager
		router = &benchRouter{codec: codec}
		bus    = event.NewBus()
	)

	var (
		uplinkPayloadB   atomic.Int64
		downlinkPayloadB atomic.Int64
		uplinkFramedB    atomic.Int64
		downlinkFramedB  atomic.Int64
		downlinkCount    atomic.Int64
		handshakeDone    = make(chan struct{})
		allDownlinkDone  = make(chan struct{})
		expectedDownlink = int64(ticks + ticks/5 + ticks/30)
		closeDownOnce    sync.Once
	)

	if transport == "kcp" {
		gate, err := kcp2k.Listen("127.0.0.1:0", kcp2k.DefaultConfig(), kcp2k.ServerCallbacks{
			OnConnect: func(id string) { mgr.OnKcpConnect(id) },
			OnData: func(id string, data []byte, ch kcp2k.Channel) {
				if env, err := codec.Decode(data); err == nil && env.GetInputBatch() != nil {
					uplinkPayloadB.Add(int64(len(data)))
					uplinkFramedB.Add(estimateKCPFramedBytes(len(data)))
				}
				mgr.OnKcpData(id, data, ch)
			},
			OnDisconnect: func(id string) { mgr.OnKcpDisconnect(id) },
		})
		if err != nil {
			t.Fatalf("kcp listen: %v", err)
		}
		defer gate.Stop()

		mgr = session.NewManager(session.Config{
			ProtoVersion:     9,
			SessionLimit:     10,
			HeartbeatTimeout: 10 * time.Second,
			Codec:            codec,
		}, benchValidator{}, gate, bus)
		mgr.SetRouter(router)
		defer mgr.Close()

		go gate.Run()

		cli, err := kcp2k.Dial(kcp2k.DefaultConfig(), gate.LocalAddr().String(), kcp2k.ClientCallbacks{
			OnConnected: func() { close(handshakeDone) },
			OnData: func(data []byte, _ kcp2k.Channel) {
				env, err := codec.Decode(data)
				if err != nil {
					return
				}
				if env.GetHandshakeAck() != nil {
					return
				}
				downlinkPayloadB.Add(int64(len(data)))
				downlinkFramedB.Add(estimateKCPFramedBytes(len(data)))
				if downlinkCount.Add(1) >= expectedDownlink {
					closeDownOnce.Do(func() { close(allDownlinkDone) })
				}
			},
		})
		if err != nil {
			t.Fatalf("kcp dial: %v", err)
		}
		var cliMu sync.Mutex
		defer func() {
			cliMu.Lock()
			cli.Disconnect()
			cliMu.Unlock()
		}()

		stopClient := make(chan struct{})
		tickDone := make(chan struct{})
		start := time.Now()
		go func() {
			defer close(tickDone)
			tk := time.NewTicker(2 * time.Millisecond)
			defer tk.Stop()
			for {
				select {
				case <-stopClient:
					return
				case <-tk.C:
					now := uint32(time.Since(start).Milliseconds())
					cliMu.Lock()
					cli.TickIncoming(now)
					cli.TickOutgoing(now)
					cliMu.Unlock()
				}
			}
		}()
		defer func() {
			close(stopClient)
			<-tickDone
		}()

		sessionReady := make(chan struct{})
		var readyOnce sync.Once
		event.Subscribe(bus, event.SessionReady, func(_ event.SessionReadyArgs) {
			readyOnce.Do(func() { close(sessionReady) })
		})

		<-handshakeDone
		reqBytes, _ := codec.Encode(&knight.Envelope{
			Payload: &knight.Envelope_HandshakeReq{
				HandshakeReq: &knight.HandshakeReq{ProtoVersion: 9, Token: "bench-token"},
			},
		})
		cliMu.Lock()
		cli.Send(reqBytes, kcp2k.ChannelReliable)
		cliMu.Unlock()

		select {
		case <-sessionReady:
		case <-time.After(3 * time.Second):
			t.Fatalf("session not ready")
		}

		runTrafficLoop(t, ticks, codec,
			func(b []byte) {
				cliMu.Lock()
				cli.Send(b, kcp2k.ChannelReliable)
				cliMu.Unlock()
			},
			func(b []byte) { mgr.SendToUID(1001, b, kcp2k.ChannelReliable) },
		)

		waitDone(t, allDownlinkDone, router, ticks)
	} else {
		gate, err := tcp.Listen("127.0.0.1:0", tcp.Callbacks{
			OnConnect: func(id string) { mgr.OnKcpConnect(id) },
			OnData: func(id string, data []byte, ch kcp2k.Channel) {
				if env, err := codec.Decode(data); err == nil && env.GetInputBatch() != nil {
					uplinkPayloadB.Add(int64(len(data)))
					uplinkFramedB.Add(int64(4 + len(data)))
				}
				mgr.OnKcpData(id, data, ch)
			},
			OnDisconnect: func(id string) { mgr.OnKcpDisconnect(id) },
		})
		if err != nil {
			t.Fatalf("tcp listen: %v", err)
		}
		defer gate.Stop()

		mgr = session.NewManager(session.Config{
			ProtoVersion:     9,
			SessionLimit:     10,
			HeartbeatTimeout: 10 * time.Second,
			Codec:            codec,
		}, benchValidator{}, gate, bus)
		mgr.SetRouter(router)
		defer mgr.Close()

		go gate.Run()

		conn, err := net.DialTimeout("tcp", gate.LocalAddr().String(), 2*time.Second)
		if err != nil {
			t.Fatalf("tcp dial: %v", err)
		}
		defer conn.Close()
		if tc, ok := conn.(*net.TCPConn); ok {
			_ = tc.SetNoDelay(true)
		}

		reqBytes, _ := codec.Encode(&knight.Envelope{
			Payload: &knight.Envelope_HandshakeReq{
				HandshakeReq: &knight.HandshakeReq{ProtoVersion: 9, Token: "bench-token"},
			},
		})
		if err := tcp.WriteFrame(conn, reqBytes); err != nil {
			t.Fatalf("write handshake: %v", err)
		}
		ackBytes, err := tcp.ReadFrame(conn)
		if err != nil {
			t.Fatalf("read ack: %v", err)
		}
		if env, err := codec.Decode(ackBytes); err != nil || env.GetHandshakeAck() == nil {
			t.Fatalf("unexpected ack: %v", err)
		}

		go func() {
			for {
				data, err := tcp.ReadFrame(conn)
				if err != nil {
					return
				}
				if _, err := codec.Decode(data); err != nil {
					continue
				}
				downlinkPayloadB.Add(int64(len(data)))
				downlinkFramedB.Add(int64(4 + len(data)))
				if downlinkCount.Add(1) >= expectedDownlink {
					closeDownOnce.Do(func() { close(allDownlinkDone) })
				}
			}
		}()

		var writeMu sync.Mutex
		runTrafficLoop(t, ticks, codec,
			func(b []byte) {
				writeMu.Lock()
				_ = tcp.WriteFrame(conn, b)
				writeMu.Unlock()
			},
			func(b []byte) { mgr.SendToUID(1001, b, kcp2k.ChannelReliable) },
		)

		waitDone(t, allDownlinkDone, router, ticks)
	}

	inputSample, _ := codec.Encode(makeSampleInputBatch(1))
	snapSample, _ := codec.Encode(makeSampleSnapshot(1))

	return bwResult{
		name:             fmt.Sprintf("%s+%s", transport, codecName),
		durationSec:      durationSec,
		uplinkMsgs:       ticks,
		downlinkMsgs:     int(expectedDownlink),
		uplinkPayloadB:   uplinkPayloadB.Load(),
		downlinkPayloadB: downlinkPayloadB.Load(),
		uplinkFramedB:    uplinkFramedB.Load(),
		downlinkFramedB:  downlinkFramedB.Load(),
		avgInputB:        float64(len(inputSample)),
		avgSnapshotB:     float64(len(snapSample)),
	}
}

func runTrafficLoop(
	t *testing.T,
	ticks int,
	codec protocol.Codec,
	sendUp func([]byte),
	sendDown func([]byte),
) {
	t.Helper()
	for tick := uint32(1); tick <= uint32(ticks); tick++ {
		inBytes, err := codec.Encode(makeSampleInputBatch(tick))
		if err != nil {
			t.Fatalf("encode input: %v", err)
		}
		sendUp(inBytes)

		snapBytes, err := codec.Encode(makeSampleSnapshot(tick))
		if err != nil {
			t.Fatalf("encode snapshot: %v", err)
		}
		sendDown(snapBytes)

		if tick%5 == 0 {
			dmgBytes, _ := codec.Encode(makeSampleDamage(tick))
			sendDown(dmgBytes)
		}
		if tick%30 == 0 {
			skillBytes, _ := codec.Encode(makeSampleSkill(tick))
			sendDown(skillBytes)
		}
		// 适当让出调度，模拟真实分包发送节奏（3ms/tick，总计约 0.3s 完成 90 tick 采样，等价按 3s@30Hz 折算带宽）
		time.Sleep(2 * time.Millisecond)
	}
}

func waitDone(t *testing.T, allDownlinkDone <-chan struct{}, router *benchRouter, wantInputs int) {
	t.Helper()
	select {
	case <-allDownlinkDone:
	case <-time.After(5 * time.Second):
		t.Fatalf("timeout waiting downlink messages")
	}
	deadline := time.Now().Add(2 * time.Second)
	for router.receivedInputs.Load() < int64(wantInputs) && time.Now().Before(deadline) {
		time.Sleep(5 * time.Millisecond)
	}
	if router.receivedInputs.Load() < int64(wantInputs) {
		t.Fatalf("inputs received = %d, want %d", router.receivedInputs.Load(), wantInputs)
	}
}
