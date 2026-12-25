package world

import (
	"encoding/json"
	"math"
	"testing"
)

func TestInspectSeedDeterminismAndJSONContract(t *testing.T) {
	seed := uint64(9007199254740993) // > 2^53 to verify JSON string encoding
	r1 := InspectSeed(seed)
	r2 := InspectSeed(seed)

	b1, err := json.Marshal(r1)
	if err != nil {
		t.Fatalf("marshal r1: %v", err)
	}
	b2, err := json.Marshal(r2)
	if err != nil {
		t.Fatalf("marshal r2: %v", err)
	}
	if string(b1) != string(b2) {
		t.Fatalf("InspectSeed is not deterministic!\nr1=%s\nr2=%s", b1, b2)
	}

	if r1.Seed != seed || r1.BossID != SelectBossConfigID(seed) || r1.BossID != EnemyConfigBossColossus || r1.BossName == "" {
		t.Fatalf("unexpected boss info for seed=%d: %+v", seed, r1)
	}
	if len(r1.StageBosses) != int(DefaultTotalMajorStages) {
		t.Fatalf("expected %d stage_bosses, got %v", DefaultTotalMajorStages, r1.StageBosses)
	}
	if r1.StageBosses[0] != r1.BossID {
		t.Fatalf("stage_bosses[0]=%d != boss_id=%d", r1.StageBosses[0], r1.BossID)
	}
	if r1.StageBosses[0] == r1.StageBosses[1] || r1.StageBosses[0] == r1.StageBosses[2] || r1.StageBosses[1] == r1.StageBosses[2] {
		t.Fatalf("stage_bosses must not repeat across 3 major stages: %v", r1.StageBosses)
	}
	if len(r1.Floors) != 5 {
		t.Fatalf("expected 5 floors (1-1..1-5), got %d", len(r1.Floors))
	}

	wantStages := []string{"1-1", "1-2", "1-3", "1-4", "1-5"}
	for i, fl := range r1.Floors {
		if fl.Stage != wantStages[i] || fl.MajorStage != 1 || fl.MinorStage != uint32(i+1) {
			t.Fatalf("floor[%d] stage mismatch: %+v", i, fl)
		}
		if fl.RoomCount != len(fl.Nodes) || fl.RoomCount < 5 || fl.RoomCount > 8 {
			t.Fatalf("floor %s invalid room count: %d", fl.Stage, fl.RoomCount)
		}
		if fl.MainPathLen < 3 || len(fl.MainPathNodeIDs) != fl.MainPathLen+1 {
			t.Fatalf("floor %s invalid main path: len=%d ids=%v", fl.Stage, fl.MainPathLen, fl.MainPathNodeIDs)
		}

		onMainCount := 0
		for _, n := range fl.Nodes {
			if n.OnMainPath {
				onMainCount++
			}
			if n.RoleName == "" || n.RoleName == "unknown" {
				t.Fatalf("floor %s node %d invalid role_name=%q", fl.Stage, n.NodeID, n.RoleName)
			}
		}
		if onMainCount != len(fl.MainPathNodeIDs) {
			t.Fatalf("floor %s on_main_path count=%d, want %d", fl.Stage, onMainCount, len(fl.MainPathNodeIDs))
		}
	}

	// 校验 JSON 契约字段与 seed 字符串序列化
	var raw map[string]any
	if err := json.Unmarshal(b1, &raw); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if raw["seed"] != "9007199254740993" {
		t.Fatalf("seed JSON = %#v, want string \"9007199254740993\"", raw["seed"])
	}
	for _, k := range []string{"seed", "boss_id", "boss_name", "stage_bosses", "floors"} {
		if _, ok := raw[k]; !ok {
			t.Fatalf("SeedInspectResult JSON missing %q", k)
		}
	}
}

func TestInspectSeedStageBossesNoDuplicatesAcrossSeeds(t *testing.T) {
	validBoss := map[uint32]bool{
		BossConfigLord:           true,
		BossConfigVoidArchmage:   true,
		EnemyConfigBossTwinFlame: true,
		EnemyConfigBossColossus:  true,
		EnemyConfigBossVoidHive:  true,
	}
	for seed := uint64(1); seed <= 100; seed++ {
		res := InspectSeed(seed)
		if len(res.StageBosses) != 3 {
			t.Fatalf("seed=%d expected 3 stage_bosses, got %v", seed, res.StageBosses)
		}
		if res.StageBosses[0] != res.BossID {
			t.Fatalf("seed=%d StageBosses[0]=%d != BossID=%d", seed, res.StageBosses[0], res.BossID)
		}
		seen := make(map[uint32]bool, 3)
		for i, bid := range res.StageBosses {
			if !validBoss[bid] {
				t.Fatalf("seed=%d invalid boss id %d at stage %d", seed, bid, i+1)
			}
			want := SelectBossConfigIDForStage(seed, uint32(i+1))
			if bid != want {
				t.Fatalf("seed=%d stage %d boss=%d, want %d", seed, i+1, bid, want)
			}
			if seen[bid] {
				t.Fatalf("seed=%d duplicate boss %d in StageBosses=%v", seed, bid, res.StageBosses)
			}
			seen[bid] = true
		}
	}
}

func TestBenchmarkSeedsValidationAndStats(t *testing.T) {
	if _, err := BenchmarkSeeds(1, 0); err == nil {
		t.Fatal("expected error for count=0")
	}
	if _, err := BenchmarkSeeds(1, -5); err == nil {
		t.Fatal("expected error for negative count")
	}
	if _, err := BenchmarkSeeds(1, 5001); err == nil {
		t.Fatal("expected error for count=5001")
	}

	res, err := BenchmarkSeeds(1000, 500)
	if err != nil {
		t.Fatalf("BenchmarkSeeds(1000, 500) failed: %v", err)
	}
	if res.Mode != SeedBenchmarkModeSequential {
		t.Fatalf("unexpected mode=%q, want %q", res.Mode, SeedBenchmarkModeSequential)
	}
	if res.StartSeed != 1000 || res.Count != 500 {
		t.Fatalf("unexpected header: start=%d count=%d", res.StartSeed, res.Count)
	}
	if res.ConstraintPassCount != 500 || res.ConstraintPassRate != 1.0 {
		t.Fatalf("hard constraint pass = %d/%d (rate=%v), want 100%%", res.ConstraintPassCount, res.Count, res.ConstraintPassRate)
	}
	if res.TotalDurationMs < 0 || res.AvgMicrosPerRun < 0 {
		t.Fatalf("unexpected negative timing: totalMs=%v avgMicros=%v", res.TotalDurationMs, res.AvgMicrosPerRun)
	}

	// 1-5 必有 shop & elite & boss（频率 == 1.0）
	if res.RoleFrequency["1-5"]["shop"] != 1.0 || res.RoleFrequency["1-5"]["elite"] != 1.0 || res.RoleFrequency["1-5"]["boss"] != 1.0 {
		t.Fatalf("stage 1-5 hard role frequencies invalid: %+v", res.RoleFrequency["1-5"])
	}
	// 1-1..1-4 必有 portal（频率 == 1.0）
	for _, st := range []string{"1-1", "1-2", "1-3", "1-4"} {
		if res.RoleFrequency[st]["portal"] != 1.0 {
			t.Fatalf("stage %s portal frequency invalid: %v", st, res.RoleFrequency[st]["portal"])
		}
	}

	// 连续 500 个种子 5 组 Boss 轮换分布必为各 100（ratio 0.2）
	if len(res.BossDistribution) != 5 {
		t.Fatalf("expected 5 boss entries, got %d", len(res.BossDistribution))
	}
	totalBoss := 0
	totalRatio := 0.0
	for _, b := range res.BossDistribution {
		if b.Name == "" || b.Count != 100 || math.Abs(b.Ratio-0.2) > 1e-6 {
			t.Fatalf("unexpected boss dist item: %+v", b)
		}
		totalBoss += b.Count
		totalRatio += b.Ratio
	}
	if totalBoss != 500 || math.Abs(totalRatio-1.0) > 1e-6 {
		t.Fatalf("boss totals mismatch: count=%d ratio=%v", totalBoss, totalRatio)
	}

	// 主干距离直方图总样本数 == 500 * 5
	mainPathSamples := 0
	for _, c := range res.MainPathDistHistogram {
		mainPathSamples += c
	}
	if mainPathSamples != 2500 {
		t.Fatalf("main_path_dist_histogram total=%d, want 2500", mainPathSamples)
	}

	// 校验 JSON 序列化字段
	raw, err := json.Marshal(res)
	if err != nil {
		t.Fatalf("marshal SeedBenchmarkResult: %v", err)
	}
	var m map[string]any
	if err := json.Unmarshal(raw, &m); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if m["start_seed"] != "1000" {
		t.Fatalf("start_seed JSON = %#v, want string \"1000\"", m["start_seed"])
	}
	for _, k := range []string{
		"mode", "start_seed", "count", "total_duration_ms", "avg_micros_per_run",
		"constraint_pass_count", "constraint_pass_rate",
		"room_count_histogram", "role_frequency",
		"main_path_dist_histogram", "boss_distribution",
	} {
		if _, ok := m[k]; !ok {
			t.Fatalf("SeedBenchmarkResult JSON missing %q", k)
		}
	}
}

func TestBenchmarkSeedsRandomMode(t *testing.T) {
	if _, err := BenchmarkSeedsWithMode(1000, 10, "invalid"); err == nil {
		t.Fatal("expected error for invalid mode")
	}

	res, err := BenchmarkSeedsWithMode(1000, 100, SeedBenchmarkModeRandom)
	if err != nil {
		t.Fatalf("BenchmarkSeedsWithMode random failed: %v", err)
	}
	if res.Mode != SeedBenchmarkModeRandom || res.StartSeed != 0 || res.Count != 100 {
		t.Fatalf("unexpected random header: mode=%q start=%d count=%d", res.Mode, res.StartSeed, res.Count)
	}
	if res.ConstraintPassCount != 100 || res.ConstraintPassRate != 1.0 {
		t.Fatalf("hard constraint pass = %d/%d, want 100%%", res.ConstraintPassCount, res.Count)
	}
	totalBoss := 0
	for _, b := range res.BossDistribution {
		totalBoss += b.Count
	}
	if totalBoss != 100 {
		t.Fatalf("boss total=%d, want 100", totalBoss)
	}
}
