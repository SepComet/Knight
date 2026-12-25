package admin

import (
	"fmt"
	"net/http"
	"testing"
)

type fakeSeedLab struct {
	lastInspectSeed uint64
	lastStartSeed   uint64
	lastCount       int
	lastMode        string
	benchErr        error
}

func (f *fakeSeedLab) InspectSeed(seed uint64) SeedInspectResult {
	f.lastInspectSeed = seed
	return SeedInspectResult{
		Seed:        seed,
		BossID:      101,
		StageBosses: []uint32{101, 102, 105},
		// Leave BossName empty to verify enrichment via enemyDisplayName.
		Floors: []SeedFloorInspect{
			{
				Stage:           "1-1",
				MajorStage:      1,
				MinorStage:      1,
				RoomCount:       6,
				MainPathLen:     4,
				MainPathNodeIDs: []uint32{1, 2, 3, 4},
				Nodes: []SeedInspectNode{
					{NodeID: 1, GridX: 2, GridY: 2, MapID: 1, Role: "start", RoleName: "起点", DoorsMask: 4, DistFromStart: 0, OnMainPath: true},
					{NodeID: 4, GridX: 4, GridY: 3, MapID: 5, Role: "portal", RoleName: "传送门", DoorsMask: 8, DistFromStart: 3, OnMainPath: true},
				},
			},
			{
				Stage:      "1-2",
				MajorStage: 1,
				MinorStage: 2,
				RoomCount:  7,
				// Leave slices nil to test normalization to [].
			},
		},
	}
}

func (f *fakeSeedLab) BenchmarkSeeds(startSeed uint64, count int, mode string) (SeedBenchmarkResult, error) {
	f.lastStartSeed = startSeed
	f.lastCount = count
	f.lastMode = mode
	if f.benchErr != nil {
		return SeedBenchmarkResult{}, f.benchErr
	}
	outStart := startSeed
	if mode == seedBenchmarkModeRandom {
		outStart = 0
	}
	return SeedBenchmarkResult{
		Mode:                mode,
		StartSeed:           outStart,
		Count:               count,
		TotalDurationMs:     12.5,
		AvgMicrosPerRun:     125.0,
		ConstraintPassCount: count,
		ConstraintPassRate:  1.0,
		RoomCountHistogram: map[string]map[string]int{
			"1-1": {"6": count},
		},
		RoleFrequency: map[string]map[string]float64{
			"1-1": {"shop": 1.0, "ore": 0.8},
		},
		MainPathDistHistogram: map[string]int{
			"4": count,
		},
		BossDistribution: []BossDistItem{
			{BossID: 101, Count: count / 2, Ratio: 0.5},
			{BossID: 102, Count: count - count/2, Ratio: 0.5},
		},
	}, nil
}

func TestSeedLab_InspectAndBenchmark(t *testing.T) {
	lab := &fakeSeedLab{}
	cfg := DefaultConfig()
	srv := NewServer(cfg, Deps{SeedLab: lab})
	defer srv.Close()
	h := srv.Handler()
	tok := loginAdmin(t, h, cfg.Username, cfg.Password)

	// 1. Inspect with >2^53 JSON string seed.
	rec := doReq(t, h, http.MethodPost, "/api/admin/seed/inspect", tok, map[string]any{
		"seed": fmt.Sprintf("%d", testSeed1),
	})
	if rec.Code != http.StatusOK {
		t.Fatalf("inspect string seed: expected 200, got %d (%s)", rec.Code, rec.Body.String())
	}
	if lab.lastInspectSeed != testSeed1 {
		t.Fatalf("expected seed %d, got %d", testSeed1, lab.lastInspectSeed)
	}
	insp := decodeMap(t, rec)
	if insp["seed"] != fmt.Sprintf("%d", testSeed1) || insp["boss_id"] != float64(101) || insp["boss_name"] != "地牢领主" {
		t.Fatalf("unexpected inspect response: %v", insp)
	}
	stageBosses, ok := insp["stage_bosses"].([]any)
	if !ok || len(stageBosses) != 3 || stageBosses[0] != float64(101) || stageBosses[1] != float64(102) || stageBosses[2] != float64(105) {
		t.Fatalf("unexpected stage_bosses: %#v", insp["stage_bosses"])
	}
	floors := insp["floors"].([]any)
	if len(floors) != 2 {
		t.Fatalf("expected 2 floors, got %d", len(floors))
	}
	f1 := floors[1].(map[string]any)
	if _, ok := f1["nodes"].([]any); !ok {
		t.Fatalf("expected nil nodes normalized to [], got %#v", f1["nodes"])
	}
	if _, ok := f1["main_path_node_ids"].([]any); !ok {
		t.Fatalf("expected nil main_path_node_ids normalized to [], got %#v", f1["main_path_node_ids"])
	}

	// 2. Inspect with JSON integer number seed (including 0).
	rec = doReq(t, h, http.MethodPost, "/api/admin/seed/inspect", tok, `{"seed": 12345}`)
	if rec.Code != http.StatusOK || lab.lastInspectSeed != 12345 {
		t.Fatalf("inspect numeric seed: status=%d seed=%d", rec.Code, lab.lastInspectSeed)
	}
	rec = doReq(t, h, http.MethodPost, "/api/admin/seed/inspect", tok, `{"seed": 0}`)
	if rec.Code != http.StatusOK || lab.lastInspectSeed != 0 {
		t.Fatalf("inspect zero seed: status=%d seed=%d", rec.Code, lab.lastInspectSeed)
	}

	// 3. Invalid inspect payloads -> 400.
	badInspect := []string{
		`{}`,
		`{"seed": null}`,
		`{"seed": ""}`,
		`{"seed": -5}`,
		`{"seed": 12.5}`,
		`{"seed": "not-a-number"}`,
		`{"seed": true}`,
		`{"seed": "99999999999999999999999999"}`,
	}
	for _, raw := range badInspect {
		if rec := doReq(t, h, http.MethodPost, "/api/admin/seed/inspect", tok, raw); rec.Code != http.StatusBadRequest {
			t.Fatalf("bad inspect %s: expected 400, got %d (%s)", raw, rec.Code, rec.Body.String())
		}
	}

	// 4. Benchmark with string start_seed & valid count.
	rec = doReq(t, h, http.MethodPost, "/api/admin/seed/benchmark", tok, map[string]any{
		"start_seed": fmt.Sprintf("%d", testSeed1),
		"count":      1000,
	})
	if rec.Code != http.StatusOK {
		t.Fatalf("benchmark string start_seed: expected 200, got %d (%s)", rec.Code, rec.Body.String())
	}
	if lab.lastStartSeed != testSeed1 || lab.lastCount != 1000 || lab.lastMode != seedBenchmarkModeSequential {
		t.Fatalf("unexpected benchmark args: start=%d count=%d mode=%q", lab.lastStartSeed, lab.lastCount, lab.lastMode)
	}
	bench := decodeMap(t, rec)
	if bench["mode"] != seedBenchmarkModeSequential || bench["start_seed"] != fmt.Sprintf("%d", testSeed1) || bench["count"] != float64(1000) ||
		bench["constraint_pass_count"] != float64(1000) || bench["constraint_pass_rate"] != 1.0 {
		t.Fatalf("unexpected benchmark response: %v", bench)
	}
	bossDist := bench["boss_distribution"].([]any)
	if bossDist[0].(map[string]any)["name"] != "地牢领主" || bossDist[1].(map[string]any)["name"] != "虚空大法师" {
		t.Fatalf("expected enriched boss names, got %v", bossDist)
	}

	// 5. Benchmark with numeric start_seed and boundary counts 1 & 5000.
	if rec := doReq(t, h, http.MethodPost, "/api/admin/seed/benchmark", tok, `{"start_seed": 42, "count": 1}`); rec.Code != http.StatusOK || lab.lastStartSeed != 42 {
		t.Fatalf("benchmark count=1: status=%d start=%d", rec.Code, lab.lastStartSeed)
	}
	if rec := doReq(t, h, http.MethodPost, "/api/admin/seed/benchmark", tok, `{"start_seed": 42, "count": 5000}`); rec.Code != http.StatusOK {
		t.Fatalf("benchmark count=5000: expected 200, got %d", rec.Code)
	}

	// 5b. Benchmark with mode="random" (no start_seed required).
	rec = doReq(t, h, http.MethodPost, "/api/admin/seed/benchmark", tok, `{"mode": "random", "count": 100}`)
	if rec.Code != http.StatusOK || lab.lastMode != seedBenchmarkModeRandom || lab.lastCount != 100 {
		t.Fatalf("benchmark random mode: status=%d mode=%q count=%d", rec.Code, lab.lastMode, lab.lastCount)
	}
	if decodeMap(t, rec)["mode"] != seedBenchmarkModeRandom {
		t.Fatalf("expected mode=random in response")
	}

	// 6. Invalid benchmark counts / start_seed / mode -> 400.
	for _, raw := range []string{
		`{"start_seed": 1, "count": 0}`,
		`{"start_seed": 1, "count": -10}`,
		`{"start_seed": 1, "count": 5001}`,
		`{"start_seed": "abc", "count": 10}`,
		`{"start_seed": -1, "count": 10}`,
		`{"mode": "bogus", "count": 10}`,
	} {
		if rec := doReq(t, h, http.MethodPost, "/api/admin/seed/benchmark", tok, raw); rec.Code != http.StatusBadRequest {
			t.Fatalf("bad benchmark %s: expected 400, got %d (%s)", raw, rec.Code, rec.Body.String())
		}
	}

	// 7. Nil SeedLab -> 503.
	srvNil := NewServer(cfg, Deps{})
	defer srvNil.Close()
	tokNil := loginAdmin(t, srvNil.Handler(), cfg.Username, cfg.Password)
	if rec := doReq(t, srvNil.Handler(), http.MethodPost, "/api/admin/seed/inspect", tokNil, `{"seed": 1}`); rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("nil SeedLab inspect: expected 503, got %d", rec.Code)
	}
	if rec := doReq(t, srvNil.Handler(), http.MethodPost, "/api/admin/seed/benchmark", tokNil, `{"start_seed": 1, "count": 10}`); rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("nil SeedLab benchmark: expected 503, got %d", rec.Code)
	}
}
