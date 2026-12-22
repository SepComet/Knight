package admin

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"runtime"
	"strconv"
	"time"

	"knight-server/internal/event"
	"knight-server/internal/kcp2k"
)

const sseClientBufSize = 64

// handleStreamEvents streams 1Hz server pulse telemetry (`event: pulse`) and
// real-time game server events (`event: event`) over Server-Sent Events.
func (s *Server) handleStreamEvents(w http.ResponseWriter, r *http.Request) {
	flusher, ok := w.(http.Flusher)
	if !ok {
		writeError(w, http.StatusInternalServerError, "streaming unsupported")
		return
	}

	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("X-Accel-Buffering", "no")
	w.Header().Set("Connection", "keep-alive")
	w.WriteHeader(http.StatusOK)

	select {
	case <-s.done:
		return
	case <-r.Context().Done():
		return
	default:
	}

	ch := s.registerSSEClient()
	defer s.unregisterSSEClient(ch)

	// Send initial pulse immediately so the HUD top bar populates without delay.
	if err := writeSSEFrame(w, flusher, "pulse", s.buildPulse(r.Context())); err != nil {
		return
	}

	ticker := time.NewTicker(s.cfg.PulseInterval)
	defer ticker.Stop()

	for {
		select {
		case <-r.Context().Done():
			return
		case <-s.done:
			return
		case <-ticker.C:
			if err := writeSSEFrame(w, flusher, "pulse", s.buildPulse(r.Context())); err != nil {
				return
			}
		case ev := <-ch:
			if err := writeSSEFrame(w, flusher, "event", ev); err != nil {
				return
			}
		}
	}
}

func (s *Server) registerSSEClient() chan LiveEvent {
	ch := make(chan LiveEvent, sseClientBufSize)
	s.sseMu.Lock()
	s.sseClients[ch] = struct{}{}
	s.sseMu.Unlock()
	return ch
}

func (s *Server) unregisterSSEClient(ch chan LiveEvent) {
	s.sseMu.Lock()
	delete(s.sseClients, ch)
	s.sseMu.Unlock()
}

// ActiveSSEClients returns the current count of active SSE subscribers (diagnostic/test helper).
func (s *Server) ActiveSSEClients() int {
	s.sseMu.Lock()
	defer s.sseMu.Unlock()
	return len(s.sseClients)
}

func (s *Server) broadcastEvent(ev LiveEvent) {
	if ev.Ts.IsZero() {
		ev.Ts = time.Now().UTC()
	}
	if ev.Payload == nil {
		ev.Payload = map[string]any{}
	}
	s.sseMu.Lock()
	for ch := range s.sseClients {
		select {
		case ch <- ev:
		default:
			// Drop oldest-unread / skip slow client so event.Bus is never blocked.
		}
	}
	s.sseMu.Unlock()
}

func (s *Server) buildPulse(ctx context.Context) PulseEvent {
	pulse := PulseEvent{
		Ts:         time.Now().UTC(),
		Goroutines: runtime.NumGoroutine(),
		NetEm: PulseNetEm{
			Direction: kcp2k.NetEmDirectionBoth,
		},
	}

	if s.deps.Runtime != nil {
		ts := s.deps.Runtime.TickStats()
		if ts.RecentMs == nil {
			ts.RecentMs = []float64{}
		}
		pulse.Tick = ts
		pulse.OnlineCount = len(s.deps.Runtime.OnlineSessions())
	} else {
		pulse.Tick.RecentMs = []float64{}
	}

	if s.deps.Rooms != nil {
		pulse.WaitingRooms = len(s.deps.Rooms.WaitingRooms())
		pulse.RunningRooms = len(s.deps.Rooms.RunningRooms())
	}

	if s.deps.Store != nil {
		pingCtx, cancel := context.WithTimeout(ctx, 500*time.Millisecond)
		pulse.DBUp = s.deps.Store.Ping(pingCtx) == nil
		cancel()
	}

	if s.deps.NetEm != nil {
		snap := s.deps.NetEm.Snapshot()
		pulse.NetEm = toPulseNetEm(snap)
	}

	return pulse
}

func toPulseNetEm(snap kcp2k.NetEmSnapshot) PulseNetEm {
	dir := snap.Direction
	if dir == "" {
		dir = kcp2k.NetEmDirectionBoth
	}
	return PulseNetEm{
		Enabled:         snap.Enabled,
		DelayMs:         snap.DelayMs,
		JitterMs:        snap.JitterMs,
		LossPercent:     snap.LossPercent,
		Direction:       dir,
		TotalPackets:    snap.Stats.TotalPackets,
		DroppedLoss:     snap.Stats.DroppedPackets,
		DroppedOverflow: snap.Stats.OverflowDroppedPackets,
		QueueDepth:      snap.Stats.QueuedPackets,
	}
}

func writeSSEFrame(w http.ResponseWriter, flusher http.Flusher, eventName string, payload any) error {
	data, err := json.Marshal(payload)
	if err != nil {
		return err
	}
	if _, err := fmt.Fprintf(w, "event: %s\ndata: %s\n\n", eventName, data); err != nil {
		return err
	}
	flusher.Flush()
	return nil
}

// ---------------------------------------------------------------- event.Bus Bridge

// BusEventSubscriber adapts *event.Bus to the EventSubscriber interface,
// subscribing to all session, lobby, and world events.
type BusEventSubscriber struct {
	bus *event.Bus
}

// NewBusEventSubscriber wraps an *event.Bus for admin SSE event streaming.
func NewBusEventSubscriber(bus *event.Bus) *BusEventSubscriber {
	return &BusEventSubscriber{bus: bus}
}

// Subscribe attaches handlers to all known game server events on bus and
// returns a single idempotent unsubscribe closure.
func (b *BusEventSubscriber) Subscribe(fn func(LiveEvent)) func() {
	if b == nil || b.bus == nil || fn == nil {
		return func() {}
	}
	unsubs := []func(){
		event.Subscribe(b.bus, event.SessionReady, func(e event.SessionReadyArgs) {
			uidStr := strconv.FormatUint(e.UID, 10)
			fn(LiveEvent{
				Ts:      time.Now().UTC(),
				Type:    event.SessionReady.Name(),
				Summary: fmt.Sprintf("玩家 %s (%s) 登录上线", e.Name, uidStr),
				Payload: map[string]any{
					"uid":     uidStr,
					"name":    e.Name,
					"conn_id": e.ConnID,
				},
			})
		}),
		event.Subscribe(b.bus, event.SessionEnd, func(e event.SessionEndArgs) {
			uidStr := strconv.FormatUint(e.UID, 10)
			fn(LiveEvent{
				Ts:      time.Now().UTC(),
				Type:    event.SessionEnd.Name(),
				Summary: fmt.Sprintf("玩家 %s 离线 (%s)", uidStr, e.Reason),
				Payload: map[string]any{
					"uid":     uidStr,
					"conn_id": e.ConnID,
					"reason":  e.Reason,
				},
			})
		}),
		event.Subscribe(b.bus, event.RoomCreated, func(e event.RoomCreatedArgs) {
			ownerStr := strconv.FormatUint(e.OwnerUID, 10)
			fn(LiveEvent{
				Ts:      time.Now().UTC(),
				Type:    event.RoomCreated.Name(),
				Summary: fmt.Sprintf("房间 #%d 创建 (房主 %s)", e.RoomID, ownerStr),
				Payload: map[string]any{
					"room_id":   e.RoomID,
					"owner_uid": ownerStr,
				},
			})
		}),
		event.Subscribe(b.bus, event.RoomDestroyed, func(e event.RoomDestroyedArgs) {
			fn(LiveEvent{
				Ts:      time.Now().UTC(),
				Type:    event.RoomDestroyed.Name(),
				Summary: fmt.Sprintf("房间 #%d 解散", e.RoomID),
				Payload: map[string]any{
					"room_id": e.RoomID,
				},
			})
		}),
		event.Subscribe(b.bus, event.MemberJoined, func(e event.MemberJoinedArgs) {
			uidStr := strconv.FormatUint(e.UID, 10)
			fn(LiveEvent{
				Ts:      time.Now().UTC(),
				Type:    event.MemberJoined.Name(),
				Summary: fmt.Sprintf("玩家 %s 加入房间 #%d", e.Name, e.RoomID),
				Payload: map[string]any{
					"room_id": e.RoomID,
					"uid":     uidStr,
					"name":    e.Name,
				},
			})
		}),
		event.Subscribe(b.bus, event.MemberLeft, func(e event.MemberLeftArgs) {
			uidStr := strconv.FormatUint(e.UID, 10)
			fn(LiveEvent{
				Ts:      time.Now().UTC(),
				Type:    event.MemberLeft.Name(),
				Summary: fmt.Sprintf("玩家 %s 离开房间 #%d (%s)", uidStr, e.RoomID, e.Reason),
				Payload: map[string]any{
					"room_id": e.RoomID,
					"uid":     uidStr,
					"reason":  e.Reason,
				},
			})
		}),
		event.Subscribe(b.bus, event.OwnerChanged, func(e event.OwnerChangedArgs) {
			fromStr := strconv.FormatUint(e.FromUID, 10)
			toStr := strconv.FormatUint(e.ToUID, 10)
			fn(LiveEvent{
				Ts:      time.Now().UTC(),
				Type:    event.OwnerChanged.Name(),
				Summary: fmt.Sprintf("房间 #%d 房主变更 (%s -> %s)", e.RoomID, fromStr, toStr),
				Payload: map[string]any{
					"room_id":  e.RoomID,
					"from_uid": fromStr,
					"to_uid":   toStr,
				},
			})
		}),
		event.Subscribe(b.bus, event.GameStarted, func(e event.GameStartedArgs) {
			seedStr := strconv.FormatUint(e.Seed, 10)
			uids := make([]string, len(e.PlayerUIDs))
			for i, uid := range e.PlayerUIDs {
				uids[i] = strconv.FormatUint(uid, 10)
			}
			fn(LiveEvent{
				Ts:      time.Now().UTC(),
				Type:    event.GameStarted.Name(),
				Summary: fmt.Sprintf("房间 #%d 开局 (%d 人, Seed %s)", e.RoomID, len(e.PlayerUIDs), seedStr),
				Payload: map[string]any{
					"room_id":     e.RoomID,
					"seed":        seedStr,
					"player_uids": uids,
				},
			})
		}),
		event.Subscribe(b.bus, event.GameEnded, func(e event.GameEndedArgs) {
			fn(LiveEvent{
				Ts:      time.Now().UTC(),
				Type:    event.GameEnded.Name(),
				Summary: fmt.Sprintf("房间 #%d 对局结束 (%s)", e.RoomID, e.Reason),
				Payload: map[string]any{
					"room_id": e.RoomID,
					"reason":  e.Reason,
				},
			})
		}),
	}
	return func() {
		for _, u := range unsubs {
			u()
		}
	}
}
