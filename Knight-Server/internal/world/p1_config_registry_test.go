package world

import (
	"context"
	"encoding/json"
	"math"
	"sync"
	"testing"
	"time"

	"knight-server/internal/event"
	"knight-server/internal/tick"

	knight "knight-server/protogen"
)

func TestConfigRegistryAllScopesAndValidation(t *testing.T) {
	t.Cleanup(ResetConfigRegistryForTest)
	ResetConfigRegistryForTest()

	reg := DefaultConfigRegistry()
	base := reg.Base()
	if base == nil || reg.Current() == nil {
		t.Fatal("DefaultConfigRegistry must be initialized")
	}
	if base.Version != 1 || base.MinPlayers != 2 || base.CoinMultiplier != 1.0 {
		t.Fatalf("unexpected base runtime defaults: ver=%d min=%d mult=%v", base.Version, base.MinPlayers, base.CoinMultiplier)
	}
	if len(base.Characters) != 6 || len(base.Weapons) != 23 || len(base.Enemies) != 18 || len(base.Items) != 10 {
		t.Fatalf("unexpected base counts: chars=%d weapons=%d enemies=%d items=%d",
			len(base.Characters), len(base.Weapons), len(base.Enemies), len(base.Items))
	}

	// ValidateAndMerge 不应修改 Current 快照或递增注册表版本
	entries := []ConfigOverrideEntry{
		{
			Scope:   ConfigScopeRuntime,
			ItemKey: ConfigKeyGlobal,
			Patch:   map[string]any{"min_players": 1, "coin_multiplier": 2.5},
		},
		{
			Scope:   ConfigScopeCharacter,
			ItemKey: "1",
			Patch: map[string]any{
				"base_hp":             180,
				"base_shield":         90,
				"base_energy":         240,
				"speed":               6.5,
				"unlock_cost":         250,
				"shield_regen_delay":  2.5,
				"shield_regen_amount": 15,
			},
		},
		{
			Scope:   ConfigScopeWeapon,
			ItemKey: "4",
			Patch: map[string]any{
				"damage":           55,
				"cooldown_sec":     0.65,
				"projectile_speed": 15.0,
				"range":            18.0,
				"energy_cost":      2,
				"shop_price":       95,
				"pellet_count":     2,
				"spread_deg":       10.0,
				"pierce_count":     2,
				"splash_radius":    3.5,
			},
		},
		{
			Scope:   ConfigScopeEnemy,
			ItemKey: "101",
			Patch: map[string]any{
				"max_hp":          800,
				"speed":           2.4,
				"damage":          30,
				"attack_range":    16.0,
				"attack_cooldown": 1.2,
			},
		},
		{
			Scope:   ConfigScopeItem,
			ItemKey: "5",
			Patch: map[string]any{
				"effect_value":           65,
				"secondary_effect_value": 120,
				"shop_price":             60,
			},
		},
	}

	cand, err := reg.ValidateAndMerge(entries)
	if err != nil {
		t.Fatalf("ValidateAndMerge valid entries failed: %v", err)
	}
	if reg.Current().Version != 1 {
		t.Fatalf("ValidateAndMerge must not mutate Current version, got %d", reg.Current().Version)
	}
	if cand.MinPlayers != 1 || cand.CoinMultiplier != 2.5 {
		t.Fatalf("candidate runtime = (%d, %v), want (1, 2.5)", cand.MinPlayers, cand.CoinMultiplier)
	}

	// ApplyOverrides 原子生效并递增版本
	snap, err := reg.ApplyOverrides(entries)
	if err != nil {
		t.Fatalf("ApplyOverrides failed: %v", err)
	}
	if snap.Version != 2 || reg.Current().Version != 2 {
		t.Fatalf("expected version=2, got snap=%d cur=%d", snap.Version, reg.Current().Version)
	}

	// 校验 Base() 依然不可变（含 ItemConfig.Effects 切片深拷贝隔离）
	if base.Characters[1].BaseHP == 180 || base.Weapons[4].Damage == 55 || base.Enemies[101].MaxHP == 800 ||
		base.Items[5].EffectValue == 65 || base.Items[5].SecondaryEffectValue == 120 ||
		base.itemSpecs[5].EffectValue(ItemEffectRestoreHealth) != 40 || base.itemSpecs[5].EffectValue(ItemEffectRestoreEnergy) != 80 {
		t.Fatal("Base() snapshot was mutated by ApplyOverrides!")
	}

	// 校验对外查询函数均读取 Current()
	c1, ok := GetCharacterConfig(1)
	if !ok || c1.BaseHP != 180 || c1.BaseShield != 90 || c1.BaseEnergy != 240 || c1.Speed != 6.5 || c1.UnlockCost != 250 || c1.ShieldRegenDelay != 2.5 || c1.ShieldRegenAmount != 15 {
		t.Fatalf("GetCharacterConfig(1) = %+v", c1)
	}
	if len(AllCharacterConfigs()) != 6 || AllCharacterConfigs()[0].BaseHP != 180 {
		t.Fatalf("AllCharacterConfigs did not reflect override: %+v", AllCharacterConfigs()[0])
	}

	w4 := GetWeaponConfig(4)
	if w4.Damage != 55 || w4.CooldownSec != 0.65 || w4.ProjSpeed != 15 || w4.Range != 18 || w4.EnergyCost != 2 || w4.ShopPrice != 95 || w4.PelletCount != 2 || w4.SpreadDeg != 10 || w4.PierceCount != 2 || w4.SplashRadius != 3.5 {
		t.Fatalf("GetWeaponConfig(4) = %+v", w4)
	}
	if len(AllWeaponConfigs()) != 23 || AllWeaponConfigs()[3].Damage != 55 {
		t.Fatalf("AllWeaponConfigs did not reflect override: %+v", AllWeaponConfigs()[3])
	}
	if ShopPriceForItem(PickupConfigWeaponBase+4) != 95 {
		t.Fatalf("ShopPriceForItem(weapon 4) = %d, want 95", ShopPriceForItem(PickupConfigWeaponBase+4))
	}

	e101, ok := GetEnemyConfig(101)
	if !ok || e101.MaxHP != 800 || e101.MoveSpeed != 2.4 || e101.Damage != 30 || e101.AttackRange != 16 || e101.AttackCD != 1.2 {
		t.Fatalf("GetEnemyConfig(101) = %+v", e101)
	}
	if snap.Enemies[101].MaxHP != 800 || !snap.Enemies[101].IsBoss || snap.Enemies[101].AttackCooldown != 1.2 {
		t.Fatalf("EnemyConfigItem(101) = %+v", snap.Enemies[101])
	}

	it5, ok := GetItemConfig(5)
	if !ok || it5.EffectValue(ItemEffectRestoreHealth) != 65 || it5.EffectValue(ItemEffectRestoreEnergy) != 120 || it5.ShopPrice != 60 {
		t.Fatalf("GetItemConfig(5) = %+v", it5)
	}
	if snap.Items[5].EffectValue != 65 || snap.Items[5].SecondaryEffectValue != 120 || snap.Items[5].ShopPrice != 60 {
		t.Fatalf("snap.Items[5] = %+v", snap.Items[5])
	}
	if ShopPriceForItem(5) != 60 {
		t.Fatalf("ShopPriceForItem(5) = %d, want 60", ShopPriceForItem(5))
	}

	// 传入空覆盖列表应还原基线并继续递增版本
	resetSnap, err := reg.ApplyOverrides(nil)
	if err != nil {
		t.Fatalf("ApplyOverrides(nil) failed: %v", err)
	}
	if resetSnap.Version != 3 {
		t.Fatalf("expected version=3 after reset, got %d", resetSnap.Version)
	}
	if GetWeaponConfig(4).Damage != base.Weapons[4].Damage {
		t.Fatalf("expected weapon 4 damage restored to %d, got %d", base.Weapons[4].Damage, GetWeaponConfig(4).Damage)
	}
}

func TestConfigRegistryRejectsInvalidOverrides(t *testing.T) {
	t.Cleanup(ResetConfigRegistryForTest)
	ResetConfigRegistryForTest()

	reg := DefaultConfigRegistry()
	cases := []struct {
		name  string
		entry ConfigOverrideEntry
	}{
		{"empty patch", ConfigOverrideEntry{Scope: "runtime", ItemKey: "global", Patch: map[string]any{}}},
		{"unknown scope", ConfigOverrideEntry{Scope: "skill", ItemKey: "1", Patch: map[string]any{"cooldown": 1}}},
		{"runtime wrong key", ConfigOverrideEntry{Scope: "runtime", ItemKey: "other", Patch: map[string]any{"min_players": 1}}},
		{"runtime min_players low", ConfigOverrideEntry{Scope: "runtime", ItemKey: "global", Patch: map[string]any{"min_players": 0}}},
		{"runtime min_players high", ConfigOverrideEntry{Scope: "runtime", ItemKey: "global", Patch: map[string]any{"min_players": 5}}},
		{"runtime min_players float", ConfigOverrideEntry{Scope: "runtime", ItemKey: "global", Patch: map[string]any{"min_players": 1.5}}},
		{"runtime coin_mult low", ConfigOverrideEntry{Scope: "runtime", ItemKey: "global", Patch: map[string]any{"coin_multiplier": 0.05}}},
		{"runtime coin_mult high", ConfigOverrideEntry{Scope: "runtime", ItemKey: "global", Patch: map[string]any{"coin_multiplier": 10.5}}},
		{"runtime coin_mult NaN", ConfigOverrideEntry{Scope: "runtime", ItemKey: "global", Patch: map[string]any{"coin_multiplier": math.NaN()}}},
		{"runtime coin_mult Inf", ConfigOverrideEntry{Scope: "runtime", ItemKey: "global", Patch: map[string]any{"coin_multiplier": math.Inf(1)}}},
		{"runtime unknown field", ConfigOverrideEntry{Scope: "runtime", ItemKey: "global", Patch: map[string]any{"unknown": 1}}},

		{"char unknown id", ConfigOverrideEntry{Scope: "character", ItemKey: "99", Patch: map[string]any{"base_hp": 100}}},
		{"char zero hp", ConfigOverrideEntry{Scope: "character", ItemKey: "1", Patch: map[string]any{"base_hp": 0}}},
		{"char neg shield", ConfigOverrideEntry{Scope: "character", ItemKey: "1", Patch: map[string]any{"base_shield": -1}}},
		{"char zero speed", ConfigOverrideEntry{Scope: "character", ItemKey: "1", Patch: map[string]any{"speed": 0}}},
		{"char NaN speed", ConfigOverrideEntry{Scope: "character", ItemKey: "1", Patch: map[string]any{"speed": math.NaN()}}},
		{"char neg unlock_cost", ConfigOverrideEntry{Scope: "character", ItemKey: "1", Patch: map[string]any{"unlock_cost": -10}}},
		{"char unknown field", ConfigOverrideEntry{Scope: "character", ItemKey: "1", Patch: map[string]any{"skill_id": 2}}},

		{"weapon unknown id", ConfigOverrideEntry{Scope: "weapon", ItemKey: "99", Patch: map[string]any{"damage": 10}}},
		{"weapon zero damage", ConfigOverrideEntry{Scope: "weapon", ItemKey: "1", Patch: map[string]any{"damage": 0}}},
		{"weapon zero cooldown", ConfigOverrideEntry{Scope: "weapon", ItemKey: "1", Patch: map[string]any{"cooldown_sec": 0}}},
		{"weapon inf range", ConfigOverrideEntry{Scope: "weapon", ItemKey: "1", Patch: map[string]any{"range": math.Inf(-1)}}},
		{"weapon zero proj speed", ConfigOverrideEntry{Scope: "weapon", ItemKey: "1", Patch: map[string]any{"projectile_speed": 0}}},
		{"weapon zero pellet", ConfigOverrideEntry{Scope: "weapon", ItemKey: "2", Patch: map[string]any{"pellet_count": 0}}},
		{"weapon zero pierce", ConfigOverrideEntry{Scope: "weapon", ItemKey: "5", Patch: map[string]any{"pierce_count": 0}}},
		{"weapon neg energy", ConfigOverrideEntry{Scope: "weapon", ItemKey: "1", Patch: map[string]any{"energy_cost": -1}}},
		{"weapon neg splash", ConfigOverrideEntry{Scope: "weapon", ItemKey: "4", Patch: map[string]any{"splash_radius": -0.5}}},
		{"weapon bounce_count low", ConfigOverrideEntry{Scope: "weapon", ItemKey: "7", Patch: map[string]any{"bounce_count": -1}}},
		{"weapon bounce_count high", ConfigOverrideEntry{Scope: "weapon", ItemKey: "7", Patch: map[string]any{"bounce_count": WeaponBounceCountMax + 1}}},
		{"weapon homing_turn_rate_deg low", ConfigOverrideEntry{Scope: "weapon", ItemKey: "9", Patch: map[string]any{"homing_turn_rate_deg": -0.1}}},
		{"weapon homing_turn_rate_deg high", ConfigOverrideEntry{Scope: "weapon", ItemKey: "9", Patch: map[string]any{"homing_turn_rate_deg": WeaponHomingTurnRateDegMax + 0.1}}},
		{"weapon knockback_force low", ConfigOverrideEntry{Scope: "weapon", ItemKey: "11", Patch: map[string]any{"knockback_force": -0.1}}},
		{"weapon knockback_force high", ConfigOverrideEntry{Scope: "weapon", ItemKey: "11", Patch: map[string]any{"knockback_force": WeaponKnockbackForceMax + 0.1}}},
		{"weapon lunge_distance low", ConfigOverrideEntry{Scope: "weapon", ItemKey: "13", Patch: map[string]any{"lunge_distance": -0.1}}},
		{"weapon lunge_distance high", ConfigOverrideEntry{Scope: "weapon", ItemKey: "13", Patch: map[string]any{"lunge_distance": WeaponLungeDistanceMax + 0.1}}},
		{"weapon melee_arc_deg low", ConfigOverrideEntry{Scope: "weapon", ItemKey: "11", Patch: map[string]any{"melee_arc_deg": -0.1}}},
		{"weapon melee_arc_deg high", ConfigOverrideEntry{Scope: "weapon", ItemKey: "11", Patch: map[string]any{"melee_arc_deg": WeaponMeleeArcDegMax + 0.1}}},
		{"weapon melee_half_width low", ConfigOverrideEntry{Scope: "weapon", ItemKey: "13", Patch: map[string]any{"melee_half_width": -0.1}}},
		{"weapon melee_half_width high", ConfigOverrideEntry{Scope: "weapon", ItemKey: "13", Patch: map[string]any{"melee_half_width": WeaponMeleeHalfWidthMax + 0.1}}},
		{"weapon chain_radius low", ConfigOverrideEntry{Scope: "weapon", ItemKey: "14", Patch: map[string]any{"chain_radius": -0.1}}},
		{"weapon chain_radius high", ConfigOverrideEntry{Scope: "weapon", ItemKey: "14", Patch: map[string]any{"chain_radius": WeaponChainRadiusMax + 0.1}}},
		{"weapon inaccuracy_deg low", ConfigOverrideEntry{Scope: "weapon", ItemKey: "1", Patch: map[string]any{"inaccuracy_deg": -0.1}}},
		{"weapon inaccuracy_deg high", ConfigOverrideEntry{Scope: "weapon", ItemKey: "1", Patch: map[string]any{"inaccuracy_deg": WeaponInaccuracyDegMax + 0.1}}},
		{"weapon crit_rate low", ConfigOverrideEntry{Scope: "weapon", ItemKey: "1", Patch: map[string]any{"crit_rate": -0.01}}},
		{"weapon crit_rate high", ConfigOverrideEntry{Scope: "weapon", ItemKey: "1", Patch: map[string]any{"crit_rate": WeaponCritRateMax + 0.01}}},
		{"weapon unknown field", ConfigOverrideEntry{Scope: "weapon", ItemKey: "1", Patch: map[string]any{"foo": 1}}},

		{"enemy unknown id", ConfigOverrideEntry{Scope: "enemy", ItemKey: "88", Patch: map[string]any{"max_hp": 100}}},
		{"enemy zero hp", ConfigOverrideEntry{Scope: "enemy", ItemKey: "1", Patch: map[string]any{"max_hp": 0}}},
		{"enemy zero speed", ConfigOverrideEntry{Scope: "enemy", ItemKey: "1", Patch: map[string]any{"speed": 0}}},
		{"enemy zero damage", ConfigOverrideEntry{Scope: "enemy", ItemKey: "1", Patch: map[string]any{"damage": 0}}},
		{"enemy zero range", ConfigOverrideEntry{Scope: "enemy", ItemKey: "1", Patch: map[string]any{"attack_range": 0}}},
		{"enemy zero cd", ConfigOverrideEntry{Scope: "enemy", ItemKey: "101", Patch: map[string]any{"attack_cooldown": 0}}},
		{"enemy unknown field", ConfigOverrideEntry{Scope: "enemy", ItemKey: "1", Patch: map[string]any{"boss": true}}},

		{"item unknown id", ConfigOverrideEntry{Scope: "item", ItemKey: "999", Patch: map[string]any{"shop_price": 10}}},
		{"item zero effect", ConfigOverrideEntry{Scope: "item", ItemKey: "1", Patch: map[string]any{"effect_value": 0}}},
		{"item restore zero secondary", ConfigOverrideEntry{Scope: "item", ItemKey: "5", Patch: map[string]any{"secondary_effect_value": 0}}},
		{"item single positive secondary", ConfigOverrideEntry{Scope: "item", ItemKey: "1", Patch: map[string]any{"secondary_effect_value": 10}}},
		{"item neg price", ConfigOverrideEntry{Scope: "item", ItemKey: "1", Patch: map[string]any{"shop_price": -5}}},
		{"item string val", ConfigOverrideEntry{Scope: "item", ItemKey: "1", Patch: map[string]any{"shop_price": "20"}}},
		{"item unknown field", ConfigOverrideEntry{Scope: "item", ItemKey: "1", Patch: map[string]any{"duration_sec": 5}}},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if _, err := reg.ApplyOverrides([]ConfigOverrideEntry{tc.entry}); err == nil {
				t.Fatalf("expected error for invalid case %q, got nil", tc.name)
			}
		})
	}
	// 所有失败不应递增版本
	if reg.Current().Version != 1 {
		t.Fatalf("failed overrides must not bump version, got %d", reg.Current().Version)
	}
}

func TestConfigRegistryPerRoomSnapshotIsolation(t *testing.T) {
	t.Cleanup(ResetConfigRegistryForTest)
	ResetConfigRegistryForTest()

	bus := event.NewBus()
	sender := newFakeSender()
	runner, err := tick.NewRunner(tick.Config{Rate: 30})
	if err != nil {
		t.Fatalf("new runner: %v", err)
	}
	rec := &metaMatchRecorder{}
	mgr := NewManager(Config{TickRate: 30, Recorder: rec}, runner, sender, nil, bus)

	baseChar1, _ := GetCharacterConfig(1)
	baseWeapon1 := GetWeaponConfig(1)
	baseEnemy1, _ := GetEnemyConfig(EnemyConfigMelee)
	baseItem1, _ := GetItemConfig(PickupConfigSmallHealth)

	// 开局 Room 101（捕获基线配置快照）
	event.Publish(bus, event.GameStarted, event.GameStartedArgs{
		RoomID:     101,
		Seed:       100,
		PlayerUIDs: []uint64{1001},
		PlayerLoadouts: []event.PlayerLoadout{
			{UID: 1001, CharacterID: 1, WeaponID: 1, CharacterLevel: 1},
		},
	})
	runner.Step(1)

	// 热更新全部 5 个域配置
	_, err = DefaultConfigRegistry().ApplyOverrides([]ConfigOverrideEntry{
		{Scope: ConfigScopeRuntime, ItemKey: ConfigKeyGlobal, Patch: map[string]any{"coin_multiplier": 3.0}},
		{Scope: ConfigScopeCharacter, ItemKey: "1", Patch: map[string]any{"base_hp": 250, "speed": 7.5}},
		{Scope: ConfigScopeWeapon, ItemKey: "1", Patch: map[string]any{"damage": 99}},
		{Scope: ConfigScopeEnemy, ItemKey: "1", Patch: map[string]any{"max_hp": 333, "damage": 44}},
		{Scope: ConfigScopeItem, ItemKey: "1", Patch: map[string]any{"effect_value": 85, "shop_price": 77}},
	})
	if err != nil {
		t.Fatalf("ApplyOverrides: %v", err)
	}

	// 开局 Room 102（应立即捕获热更后的快照）
	event.Publish(bus, event.GameStarted, event.GameStartedArgs{
		RoomID:     102,
		Seed:       200,
		PlayerUIDs: []uint64{2001},
		PlayerLoadouts: []event.PlayerLoadout{
			{UID: 2001, CharacterID: 1, WeaponID: 1, CharacterLevel: 1},
		},
	})
	runner.Step(1)

	mgr.mu.RLock()
	room1 := mgr.rooms[101]
	room2 := mgr.rooms[102]
	mgr.mu.RUnlock()
	if room1 == nil || room2 == nil {
		t.Fatalf("expected both rooms alive, got room1=%v room2=%v", room1 != nil, room2 != nil)
	}

	// 验证 Room 101（进行中）保持旧值，Room 102（新开局）使用新值
	if room1.players[0].MaxHP != baseChar1.BaseHP || room1.players[0].MoveSpeed != baseChar1.Speed {
		t.Fatalf("room1 player mutated: hp=%d speed=%v, want (%d, %v)",
			room1.players[0].MaxHP, room1.players[0].MoveSpeed, baseChar1.BaseHP, baseChar1.Speed)
	}
	if room2.players[0].MaxHP != 250 || room2.players[0].MoveSpeed != 7.5 {
		t.Fatalf("room2 player did not pick override: hp=%d speed=%v, want (250, 7.5)",
			room2.players[0].MaxHP, room2.players[0].MoveSpeed)
	}
	if room1.weaponConfig(1).Damage != baseWeapon1.Damage || room2.weaponConfig(1).Damage != 99 {
		t.Fatalf("weapon isolation failed: room1=%d room2=%d", room1.weaponConfig(1).Damage, room2.weaponConfig(1).Damage)
	}
	if room1.coinMultiplier != 1.0 || room2.coinMultiplier != 3.0 {
		t.Fatalf("coinMultiplier isolation failed: room1=%v room2=%v", room1.coinMultiplier, room2.coinMultiplier)
	}
	if room1.shopPriceForItem(PickupConfigSmallHealth) != baseItem1.ShopPrice || room2.shopPriceForItem(PickupConfigSmallHealth) != 77 {
		t.Fatalf("shopPrice isolation failed: room1=%d room2=%d",
			room1.shopPriceForItem(PickupConfigSmallHealth), room2.shopPriceForItem(PickupConfigSmallHealth))
	}

	// 验证房间内刷怪与喝药均严格遵循各自捕获的 cfgSnap
	runner.Post(func() {
		e1 := room1.spawnEnemy(EnemySpawnSpec{Pos: Vec2{X: 8, Y: 6}, ConfigID: EnemyConfigMelee})
		e2 := room2.spawnEnemy(EnemySpawnSpec{Pos: Vec2{X: 8, Y: 6}, ConfigID: EnemyConfigMelee})
		if e1.MaxHP != baseEnemy1.MaxHP || e1.Damage != baseEnemy1.Damage {
			t.Errorf("room1 enemy mutated: hp=%d dmg=%d, want (%d, %d)", e1.MaxHP, e1.Damage, baseEnemy1.MaxHP, baseEnemy1.Damage)
		}
		if e2.MaxHP != 333 || e2.Damage != 44 {
			t.Errorf("room2 enemy did not pick override: hp=%d dmg=%d, want (333, 44)", e2.MaxHP, e2.Damage)
		}

		room1.players[0].HP = 10
		healed1, _, _, _ := applyItemEffectWithSnap(room1.players[0], PickupConfigSmallHealth, room1.cfgSnap)
		room2.players[0].HP = 10
		healed2, _, _, _ := applyItemEffectWithSnap(room2.players[0], PickupConfigSmallHealth, room2.cfgSnap)
		if healed1 != baseItem1.EffectValue(ItemEffectRestoreHealth) || healed2 != 85 {
			t.Errorf("item heal isolation failed: room1=%d (want %d) room2=%d (want 85)", healed1, baseItem1.EffectValue(ItemEffectRestoreHealth), healed2)
		}

		// 验证 Room 102 结算应用 3.0 蓝币倍率
		room2.roomsCleared = 2
		room2.players[0].NormalKills = 4
		room2.finishMatch(knight.GameOutcome_OUTCOME_VICTORY)
	})
	runner.Step(1)

	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	if err := mgr.WaitPersist(ctx); err != nil {
		t.Fatalf("WaitPersist: %v", err)
	}
	rec.mu.Lock()
	defer rec.mu.Unlock()
	baseBD := CalcMatchCoinsBreakdown(knight.GameOutcome_OUTCOME_VICTORY, 2, 4, 0, 0, 0, true, 1)
	wantBD := applyCoinMultiplier(baseBD, 3.0)
	if len(rec.lastPlayers) != 1 || rec.lastPlayers[0].CoinsEarned != wantBD.Total {
		t.Fatalf("room2 CoinsEarned = %d, want %d (3x of %d)", rec.lastPlayers[0].CoinsEarned, wantBD.Total, baseBD.Total)
	}
}

func TestConfigRegistryConcurrentReadsAndSwaps(t *testing.T) {
	t.Cleanup(ResetConfigRegistryForTest)
	ResetConfigRegistryForTest()

	reg := DefaultConfigRegistry()
	var wg sync.WaitGroup
	for i := 0; i < 4; i++ {
		wg.Add(1)
		go func(id int) {
			defer wg.Done()
			for j := 0; j < 40; j++ {
				dmg := 20 + (id*7+j)%30
				_, err := reg.ApplyOverrides([]ConfigOverrideEntry{
					{Scope: ConfigScopeWeapon, ItemKey: "1", Patch: map[string]any{"damage": json.Number(intToStr(dmg))}},
				})
				if err != nil {
					t.Errorf("ApplyOverrides failed: %v", err)
				}
			}
		}(i)
	}
	for i := 0; i < 4; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for j := 0; j < 100; j++ {
				snap := reg.Current()
				_ = snap.AllCharacters()
				_ = snap.AllWeapons()
				_ = snap.AllEnemies()
				_ = snap.AllItems()
				_ = AllCharacterConfigs()
				_ = AllWeaponConfigs()
				_, _ = GetCharacterConfig(1)
				_ = GetWeaponConfig(1)
			}
		}()
	}
	wg.Wait()
}

func intToStr(v int) string {
	b, _ := json.Marshal(v)
	return string(b)
}
