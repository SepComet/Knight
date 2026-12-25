package admin

import (
	"errors"
	"log/slog"
	"net/http"
	"strings"
)

const (
	minSeedBenchmarkCount = 1
	maxSeedBenchmarkCount = 5000

	seedBenchmarkModeSequential = "sequential"
	seedBenchmarkModeRandom     = "random"
)

type seedInspectRequest struct {
	Seed *FlexUint64 `json:"seed"`
}

type seedBenchmarkRequest struct {
	StartSeed *FlexUint64 `json:"start_seed"`
	Count     int         `json:"count"`
	Mode      string      `json:"mode"`
}

func (s *Server) handleSeedInspect(w http.ResponseWriter, r *http.Request) {
	if s.deps.SeedLab == nil {
		writeError(w, http.StatusServiceUnavailable, "seed lab provider not available")
		return
	}

	var req seedInspectRequest
	if !decodeJSON(w, r, &req, true) {
		return
	}
	if req.Seed == nil {
		writeError(w, http.StatusBadRequest, "seed is required")
		return
	}

	res := s.deps.SeedLab.InspectSeed(req.Seed.Uint64())
	normalizeSeedInspectResult(&res)
	writeJSON(w, http.StatusOK, res)
}

func (s *Server) handleSeedBenchmark(w http.ResponseWriter, r *http.Request) {
	if s.deps.SeedLab == nil {
		writeError(w, http.StatusServiceUnavailable, "seed lab provider not available")
		return
	}

	var req seedBenchmarkRequest
	if !decodeJSON(w, r, &req, true) {
		return
	}
	if req.Count < minSeedBenchmarkCount || req.Count > maxSeedBenchmarkCount {
		writeError(w, http.StatusBadRequest, "count must be between 1 and 5000")
		return
	}

	mode := strings.ToLower(strings.TrimSpace(req.Mode))
	if mode == "" {
		mode = seedBenchmarkModeSequential
	}
	if mode != seedBenchmarkModeSequential && mode != seedBenchmarkModeRandom {
		writeError(w, http.StatusBadRequest, `mode must be "random" or "sequential"`)
		return
	}

	var startSeed uint64 = 1
	if req.StartSeed != nil {
		startSeed = req.StartSeed.Uint64()
	}

	res, err := s.deps.SeedLab.BenchmarkSeeds(startSeed, req.Count, mode)
	if err != nil {
		if errors.Is(err, ErrInvalidArgument) {
			writeError(w, http.StatusBadRequest, err.Error())
			return
		}
		slog.Error("admin seed benchmark failed", "mode", mode, "start_seed", startSeed, "count", req.Count, "err", err)
		writeError(w, http.StatusInternalServerError, "internal error")
		return
	}

	if res.Mode == "" {
		res.Mode = mode
	}
	normalizeSeedBenchmarkResult(&res)
	writeJSON(w, http.StatusOK, res)
}

func normalizeSeedInspectResult(res *SeedInspectResult) {
	if res.BossName == "" && res.BossID != 0 {
		res.BossName = enemyDisplayName(res.BossID)
	}
	if res.StageBosses == nil {
		res.StageBosses = []uint32{}
	}
	if res.Floors == nil {
		res.Floors = []SeedFloorInspect{}
		return
	}
	for i := range res.Floors {
		if res.Floors[i].MainPathNodeIDs == nil {
			res.Floors[i].MainPathNodeIDs = []uint32{}
		}
		if res.Floors[i].Nodes == nil {
			res.Floors[i].Nodes = []SeedInspectNode{}
		}
	}
}

func normalizeSeedBenchmarkResult(res *SeedBenchmarkResult) {
	if res.RoomCountHistogram == nil {
		res.RoomCountHistogram = map[string]map[string]int{}
	}
	if res.RoleFrequency == nil {
		res.RoleFrequency = map[string]map[string]float64{}
	}
	if res.MainPathDistHistogram == nil {
		res.MainPathDistHistogram = map[string]int{}
	}
	if res.BossDistribution == nil {
		res.BossDistribution = []BossDistItem{}
		return
	}
	for i := range res.BossDistribution {
		if res.BossDistribution[i].Name == "" && res.BossDistribution[i].BossID != 0 {
			res.BossDistribution[i].Name = enemyDisplayName(res.BossDistribution[i].BossID)
		}
	}
}
