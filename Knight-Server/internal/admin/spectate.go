package admin

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"strconv"
	"strings"
	"time"

	"knight-server/internal/world"
)

type radarClosedEvent struct {
	RoomID uint32 `json:"room_id"`
	Reason string `json:"reason"`
}

type roomGMRequest struct {
	Command  string            `json:"command"`
	UID      *OptionalFlexUint64 `json:"uid"`
	ConfigID uint32            `json:"config_id"`
	Reason   string            `json:"reason"`
}

type roomGMResponse struct {
	OK      bool   `json:"ok"`
	RoomID  uint32 `json:"room_id"`
	Command string `json:"command"`
	Detail  string `json:"detail"`
}

// ActiveSpectatorStreams returns the number of currently active room spectator SSE streams.
func (s *Server) ActiveSpectatorStreams() int {
	return int(s.spectatorStreams.Load())
}

// handleStreamRoom streams ~6Hz authoritative battle room radar snapshots (`event: radar`)
// over SSE and emits `event: closed` cleanly when the battle room disappears or ends.
func (s *Server) handleStreamRoom(w http.ResponseWriter, r *http.Request) {
	if s.deps.Spectator == nil {
		writeError(w, http.StatusServiceUnavailable, "spectator controller not available")
		return
	}
	roomID, ok := parsePathUint32(r, "roomId")
	if !ok {
		writeError(w, http.StatusBadRequest, "invalid room_id")
		return
	}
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

	s.spectatorStreams.Add(1)
	defer s.spectatorStreams.Add(-1)

	// Emit the initial frame immediately (or closed event if room no longer exists).
	frame, exists := s.deps.Spectator.SpectateRoom(roomID)
	if !exists {
		_ = writeSSEFrame(w, flusher, "closed", radarClosedEvent{
			RoomID: roomID,
			Reason: "room_closed",
		})
		return
	}
	normalizeRadarFrame(&frame)
	if err := writeSSEFrame(w, flusher, "radar", frame); err != nil {
		return
	}

	ticker := time.NewTicker(s.cfg.SpectateInterval)
	defer ticker.Stop()

	for {
		select {
		case <-r.Context().Done():
			return
		case <-s.done:
			return
		case <-ticker.C:
			frame, exists := s.deps.Spectator.SpectateRoom(roomID)
			if !exists {
				_ = writeSSEFrame(w, flusher, "closed", radarClosedEvent{
					RoomID: roomID,
					Reason: "room_closed",
				})
				return
			}
			normalizeRadarFrame(&frame)
			if err := writeSSEFrame(w, flusher, "radar", frame); err != nil {
				return
			}
		}
	}
}

func (s *Server) handleRoomGM(w http.ResponseWriter, r *http.Request) {
	if s.deps.Spectator == nil {
		writeError(w, http.StatusServiceUnavailable, "spectator controller not available")
		return
	}
	roomID, ok := parsePathUint32(r, "roomId")
	if !ok {
		writeError(w, http.StatusBadRequest, "invalid room_id")
		return
	}

	var req roomGMRequest
	if !decodeJSON(w, r, &req, true) {
		return
	}
	reason, valid := validateReason(req.Reason)
	if !valid {
		writeError(w, http.StatusBadRequest, "reason is required and must be at most 255 characters")
		return
	}

	cmdName := strings.TrimSpace(strings.ToLower(req.Command))
	var uid uint64
	if req.UID != nil {
		uid = req.UID.Uint64()
	}

	switch cmdName {
	case "airdrop":
		if !isValidAirdropConfigID(req.ConfigID) {
			writeError(w, http.StatusBadRequest, "airdrop requires valid config_id (potions 1..5 or valid weapon boxes 100+weapon_id)")
			return
		}
	case "clear_enemies", "boss_phase2":
		// No extra mandatory parameters.
	case "kick":
		if uid == 0 {
			writeError(w, http.StatusBadRequest, "kick requires a valid uid")
			return
		}
	default:
		writeError(w, http.StatusBadRequest, "unsupported command: must be airdrop, clear_enemies, boss_phase2, or kick")
		return
	}

	detail, err := s.deps.Spectator.ExecuteGM(roomID, GMCommand{
		Command:  cmdName,
		UID:      uid,
		ConfigID: req.ConfigID,
		Reason:   reason,
	})
	if err != nil {
		switch {
		case errors.Is(err, ErrNotFound):
			writeError(w, http.StatusNotFound, "room not found")
		case errors.Is(err, ErrInvalidArgument):
			writeError(w, http.StatusBadRequest, err.Error())
		case errors.Is(err, context.DeadlineExceeded):
			writeError(w, http.StatusGatewayTimeout, "gm command timed out")
		default:
			writeError(w, http.StatusBadRequest, err.Error())
		}
		return
	}

	if cmdName == "kick" && s.deps.Players != nil {
		s.deps.Players.KickPlayer(uid, "gm_kick")
	}

	if s.deps.Store != nil {
		afterPayload := map[string]any{
			"room_id": roomID,
			"command": cmdName,
			"detail":  detail,
		}
		if uid > 0 {
			afterPayload["uid"] = strconv.FormatUint(uid, 10)
		}
		if req.ConfigID > 0 {
			afterPayload["config_id"] = req.ConfigID
		}
		if auditErr := s.deps.Store.InsertAuditLog(r.Context(), AuditLogInput{
			Operator:   operatorFromContext(r.Context()),
			Action:     "gm_" + cmdName,
			TargetType: "room",
			TargetID:   strconv.FormatUint(uint64(roomID), 10),
			BeforeJSON: nil,
			AfterJSON:  mustMarshalRaw(afterPayload),
			Reason:     reason,
			RemoteIP:   clientIP(r),
		}); auditErr != nil {
			slog.Error("admin gm audit log failed", "room_id", roomID, "command", cmdName, "err", auditErr)
		}
	}

	writeJSON(w, http.StatusOK, roomGMResponse{
		OK:      true,
		RoomID:  roomID,
		Command: cmdName,
		Detail:  detail,
	})
}

func isValidAirdropConfigID(id uint32) bool {
	if id >= world.PickupConfigSmallHealth && id <= world.PickupConfigRestorePotion {
		return true
	}
	return id > world.PickupConfigWeaponBase && world.IsValidWeaponID(id-world.PickupConfigWeaponBase)
}

func normalizeRadarFrame(f *RadarFrame) {
	if f.Walls == nil {
		f.Walls = [][4]float64{}
	}
	if f.FloorNodes == nil {
		f.FloorNodes = []RadarFloorNode{}
	}
	if f.Players == nil {
		f.Players = []RadarPlayer{}
	}
	if f.Enemies == nil {
		f.Enemies = []RadarEnemy{}
	}
	if f.ShopStands == nil {
		f.ShopStands = []RadarShopStand{}
	}
	if f.Ores == nil {
		f.Ores = []RadarOre{}
	}
	if f.Pickups == nil {
		f.Pickups = []RadarPickup{}
	}
	if f.Projectiles == nil {
		f.Projectiles = []RadarProjectile{}
	}
}
