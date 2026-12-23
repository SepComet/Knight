package world

import (
	"encoding/json"
	"testing"
	"time"

	"knight-server/internal/event"
	knight "knight-server/protogen"
)

func TestEmbeddedCharacterStatsTable(t *testing.T) {
	chars := AllCharacters()
	if len(chars) != 6 {
		t.Fatalf("AllCharacters len = %d, want 6", len(chars))
	}
	want := []struct {
		id         uint32
		name       string
		hp         int32
		shield     int32
		energy     int32
		regenDelay float32
		regenInt   float32
		regenAmt   int32
		overflow   bool
		passiveID  uint32
	}{
		{1, "Knight", 120, 60, 180, 4, 1, 10, true, 1},
		{2, "Ranger", 85, 40, 180, 4, 1, 10, true, 2},
		{3, "Mage", 80, 50, 260, 4, 1, 10, true, 3},
		{4, "Priest", 90, 50, 220, 4, 1, 10, true, 4},
		{5, "Paladin", 60, 100, 140, 4, 1, 10, true, 5},
		{6, "Assassin", 95, 50, 180, 4, 1, 10, true, 6},
	}
	for i, w := range want {
		c := chars[i]
		if c.ID != w.id || c.Name != w.name || c.BaseHP != w.hp || c.BaseShield != w.shield || c.BaseEnergy != w.energy || c.PassiveID != w.passiveID {
			t.Fatalf("char[%d] mismatch: got %+v, want %+v", i, c, w)
		}
		if c.ShieldRegenDelay != w.regenDelay || c.ShieldRegenInterval != w.regenInt || c.ShieldRegenAmount != w.regenAmt || c.ShieldOverflowProtection != w.overflow {
			t.Fatalf("char[%d] shield regen mismatch: got %+v, want %+v", i, c, w)
		}
		if c.SkillName == "" || c.PassiveName == "" || c.PassiveDescription == "" {
			t.Fatalf("char[%d] derived skill/passive display fields must not be empty: %+v", i, c)
		}
		if sk, ok := GetSkillConfig(c.SkillID); !ok || sk.DisplayName != c.SkillName {
			t.Fatalf("char[%d] SkillName=%q does not match skill %d", i, c.SkillName, c.SkillID)
		}
		if pv, ok := GetPassiveConfig(c.PassiveID); !ok || pv.DisplayName != c.PassiveName || pv.Description != c.PassiveDescription {
			t.Fatalf("char[%d] Passive fields mismatch for passive %d", i, c.PassiveID)
		}
	}

	// 验证 /api/v1/catalog JSON 字段名契约
	raw, err := json.Marshal(chars[0])
	if err != nil {
		t.Fatalf("marshal CharacterConfig: %v", err)
	}
	var m map[string]any
	if err := json.Unmarshal(raw, &m); err != nil {
		t.Fatalf("unmarshal CharacterConfig: %v", err)
	}
	for _, key := range []string{
		"base_shield", "base_energy",
		"shield_regen_delay", "shield_regen_interval", "shield_regen_amount", "shield_overflow_protection",
		"passive_id", "passive_name", "passive_description",
	} {
		if _, ok := m[key]; !ok {
			t.Fatalf("CharacterConfig JSON missing key %q: %s", key, string(raw))
		}
	}

	// 验证坏表解析报错（init 中遇到坏表将 panic）
	if _, _, err := parseCharacterStatsTable([]byte(`not-json`)); err == nil {
		t.Fatal("expected error for invalid JSON")
	}
	if _, _, err := parseCharacterStatsTable([]byte(`[]`)); err == nil {
		t.Fatal("expected error for empty table")
	}
	if _, _, err := parseCharacterStatsTable([]byte(`[{"id":1},{"id":1}]`)); err == nil {
		t.Fatal("expected error for duplicate character id")
	}
}

func TestParseCharacterStatsTableValidation(t *testing.T) {
	validRow := func() lubanCharacterStatsRow {
		return lubanCharacterStatsRow{
			ID:                       1,
			CodeName:                 "Knight",
			DisplayName:              "骑士",
			InitiallyOwned:           true,
			DefaultWeaponID:          1,
			BaseHP:                   120,
			BaseShield:               60,
			BaseEnergy:               180,
			Speed:                    5.0,
			ColliderRadius:           0.15625,
			SkillID:                  1,
			UnlockCost:               0,
			ShieldRegenDelay:         4.0,
			ShieldRegenInterval:      1.0,
			ShieldRegenAmount:        10,
			ShieldOverflowProtection: true,
			PassiveID:                1,
		}
	}
	marshalRows := func(rows ...lubanCharacterStatsRow) []byte {
		t.Helper()
		b, err := json.Marshal(rows)
		if err != nil {
			t.Fatalf("marshal test rows: %v", err)
		}
		return b
	}

	// 合法基线与合法边界（0 护盾/0 能量/0 延迟/0 回复量配合 0 间隔/恰好 0.05 间隔）
	if _, _, err := parseCharacterStatsTable(marshalRows(validRow())); err != nil {
		t.Fatalf("expected valid row to succeed, got %v", err)
	}
	zeroRegen := validRow()
	zeroRegen.BaseShield = 0
	zeroRegen.BaseEnergy = 0
	zeroRegen.ShieldRegenDelay = 0
	zeroRegen.ShieldRegenAmount = 0
	zeroRegen.ShieldRegenInterval = 0
	if _, _, err := parseCharacterStatsTable(marshalRows(zeroRegen)); err != nil {
		t.Fatalf("expected zero-regen boundary row to succeed, got %v", err)
	}
	minInterval := validRow()
	minInterval.ShieldRegenInterval = 0.05
	if _, _, err := parseCharacterStatsTable(marshalRows(minInterval)); err != nil {
		t.Fatalf("expected min interval 0.05 row to succeed, got %v", err)
	}

	// 非法数值边界与重复 ID 均必须 fail-fast 返回 error
	cases := []struct {
		name  string
		build func() []lubanCharacterStatsRow
	}{
		{
			name: "id_zero",
			build: func() []lubanCharacterStatsRow {
				r := validRow()
				r.ID = 0
				return []lubanCharacterStatsRow{r}
			},
		},
		{
			name: "duplicate_id",
			build: func() []lubanCharacterStatsRow {
				r1 := validRow()
				r2 := validRow()
				return []lubanCharacterStatsRow{r1, r2}
			},
		},
		{
			name: "base_hp_zero",
			build: func() []lubanCharacterStatsRow {
				r := validRow()
				r.BaseHP = 0
				return []lubanCharacterStatsRow{r}
			},
		},
		{
			name: "base_hp_negative",
			build: func() []lubanCharacterStatsRow {
				r := validRow()
				r.BaseHP = -10
				return []lubanCharacterStatsRow{r}
			},
		},
		{
			name: "base_shield_negative",
			build: func() []lubanCharacterStatsRow {
				r := validRow()
				r.BaseShield = -1
				return []lubanCharacterStatsRow{r}
			},
		},
		{
			name: "base_energy_negative",
			build: func() []lubanCharacterStatsRow {
				r := validRow()
				r.BaseEnergy = -1
				return []lubanCharacterStatsRow{r}
			},
		},
		{
			name: "speed_zero",
			build: func() []lubanCharacterStatsRow {
				r := validRow()
				r.Speed = 0
				return []lubanCharacterStatsRow{r}
			},
		},
		{
			name: "speed_negative",
			build: func() []lubanCharacterStatsRow {
				r := validRow()
				r.Speed = -2.5
				return []lubanCharacterStatsRow{r}
			},
		},
		{
			name: "shield_regen_delay_negative",
			build: func() []lubanCharacterStatsRow {
				r := validRow()
				r.ShieldRegenDelay = -0.1
				return []lubanCharacterStatsRow{r}
			},
		},
		{
			name: "shield_regen_amount_negative",
			build: func() []lubanCharacterStatsRow {
				r := validRow()
				r.ShieldRegenAmount = -5
				return []lubanCharacterStatsRow{r}
			},
		},
		{
			name: "shield_regen_interval_zero_when_amount_positive",
			build: func() []lubanCharacterStatsRow {
				r := validRow()
				r.ShieldRegenAmount = 10
				r.ShieldRegenInterval = 0
				return []lubanCharacterStatsRow{r}
			},
		},
		{
			name: "shield_regen_interval_too_small_when_amount_positive",
			build: func() []lubanCharacterStatsRow {
				r := validRow()
				r.ShieldRegenAmount = 10
				r.ShieldRegenInterval = 0.049
				return []lubanCharacterStatsRow{r}
			},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if _, _, err := parseCharacterStatsTable(marshalRows(tc.build()...)); err == nil {
				t.Fatalf("case %s: expected validation error, got nil", tc.name)
			}
		})
	}
}

func TestShieldDamageAbsorptionAndOverflowProtection(t *testing.T) {
	sender := newFakeSender()
	room, _ := newRoomOnMap(roomConfig{
		roomID:             301,
		seed:               42,
		playerUIDs:         []uint64{101},
		playerLoadouts:     []event.PlayerLoadout{{UID: 101, CharacterID: CharacterConfigKnight, WeaponID: WeaponConfigRifle, CharacterLevel: 1}},
		loadedTimeoutTicks: 90,
		snapshotEveryTicks: 2,
		moveSpeed:          DefaultMoveSpeed,
		playerRadius:       DefaultPlayerRadius,
		playerHP:           DefaultPlayerHP,
		uidSender:          sender,
	}, 6)
	room.handleRoomLoaded(101, 6)
	sender.drain(101)

	p := room.byUID[101]
	if p.HP != 120 || p.Shield != 60 || p.MaxShield != 60 || !p.ShieldOverflowProtection {
		t.Fatalf("unexpected initial knight stats: hp=%d shield=%d/%d overflow=%v", p.HP, p.Shield, p.MaxShield, p.ShieldOverflowProtection)
	}

	// 1. 护盾优先吸收伤害（25 伤完全由护盾吸收，HP 不掉）
	room.damagePlayer(999, p, 25, p.Pos)
	if p.Shield != 35 || p.HP != 120 {
		t.Fatalf("after 25 dmg: shield=%d hp=%d, want shield=35 hp=120", p.Shield, p.HP)
	}
	ev := lastDamageEvent(t, sender.drain(101))
	if ev.Damage != 0 || ev.ShieldAbsorbed != 25 || ev.NewHp != 120 || ev.IsCrit {
		t.Fatalf("unexpected DamageEvent: %+v", ev)
	}

	// 2. ShieldTimer > 0 先 50% 减伤再扣护盾（20 -> 10）
	p.ShieldTimer = 3.0
	room.damagePlayer(999, p, 20, p.Pos)
	p.ShieldTimer = 0
	if p.Shield != 25 || p.HP != 120 {
		t.Fatalf("after shielded 20 dmg: shield=%d hp=%d, want shield=25 hp=120", p.Shield, p.HP)
	}
	ev = lastDamageEvent(t, sender.drain(101))
	if ev.Damage != 0 || ev.ShieldAbsorbed != 10 {
		t.Fatalf("unexpected halved DamageEvent: %+v", ev)
	}

	// 3. 破盾防溢出保护开启：剩余 25 盾承受 50 伤 -> 护盾归 0，溢出 25 不穿透到 HP
	room.damagePlayer(999, p, 50, p.Pos)
	if p.Shield != 0 || p.HP != 120 {
		t.Fatalf("overflow protection failed: shield=%d hp=%d, want shield=0 hp=120", p.Shield, p.HP)
	}
	ev = lastDamageEvent(t, sender.drain(101))
	if ev.Damage != 0 || ev.ShieldAbsorbed != 25 || ev.NewHp != 120 {
		t.Fatalf("unexpected break-shield DamageEvent: %+v", ev)
	}

	// 4. 护盾耗尽后再受击 -> 直接扣 HP
	room.damagePlayer(999, p, 30, p.Pos)
	if p.Shield != 0 || p.HP != 90 {
		t.Fatalf("after shield depleted 30 dmg: shield=%d hp=%d, want shield=0 hp=90", p.Shield, p.HP)
	}
	ev = lastDamageEvent(t, sender.drain(101))
	if ev.Damage != 30 || ev.ShieldAbsorbed != 0 || ev.NewHp != 90 {
		t.Fatalf("unexpected HP-only DamageEvent: %+v", ev)
	}

	// 5. 关闭防溢出保护：剩余 15 盾承受 40 伤 -> 吸收 15 盾 + 穿透 25 HP
	p.Shield = 15
	p.ShieldOverflowProtection = false
	room.damagePlayer(999, p, 40, p.Pos)
	if p.Shield != 0 || p.HP != 65 {
		t.Fatalf("without overflow protection: shield=%d hp=%d, want shield=0 hp=65", p.Shield, p.HP)
	}
	ev = lastDamageEvent(t, sender.drain(101))
	if ev.Damage != 25 || ev.ShieldAbsorbed != 15 || ev.NewHp != 65 {
		t.Fatalf("unexpected overflow DamageEvent: %+v", ev)
	}
}

func TestShieldRegenAndHitReset(t *testing.T) {
	sender := newFakeSender()
	room, _ := newRoomOnMap(roomConfig{
		roomID:             302,
		seed:               43,
		playerUIDs:         []uint64{101},
		playerLoadouts:     []event.PlayerLoadout{{UID: 101, CharacterID: CharacterConfigKnight, WeaponID: WeaponConfigRifle, CharacterLevel: 1}},
		loadedTimeoutTicks: 90,
		snapshotEveryTicks: 30,
		moveSpeed:          DefaultMoveSpeed,
		playerRadius:       DefaultPlayerRadius,
		playerHP:           DefaultPlayerHP,
		uidSender:          sender,
	}, 6)
	room.handleRoomLoaded(101, 6)
	p := room.byUID[101]
	dt := time.Second / 30

	// 受击掉 30 盾（60 -> 30），重置脱战延迟为 4.0s
	room.damagePlayer(999, p, 30, p.Pos)
	if p.Shield != 30 || p.ShieldRegenDelayTimer != 4.0 {
		t.Fatalf("after hit: shield=%d delay=%v", p.Shield, p.ShieldRegenDelayTimer)
	}

	// 推进 3.9s（117 ticks）不应回盾
	for i := 0; i < 117; i++ {
		room.Tick(dt)
	}
	if p.Shield != 30 {
		t.Fatalf("shield regened too early at 3.9s: shield=%d", p.Shield)
	}

	// 再次受击（30 -> 20），重置计时器
	room.damagePlayer(999, p, 10, p.Pos)
	if p.Shield != 20 || p.ShieldRegenDelayTimer != 4.0 || p.ShieldRegenTickTimer != 0 {
		t.Fatalf("second hit did not reset regen timers: shield=%d delay=%v tick=%v", p.Shield, p.ShieldRegenDelayTimer, p.ShieldRegenTickTimer)
	}

	// 再推进 3.9s 仍不应回盾
	for i := 0; i < 117; i++ {
		room.Tick(dt)
	}
	if p.Shield != 20 {
		t.Fatalf("shield regened too early after reset: shield=%d", p.Shield)
	}

	// 再推进 34 ticks（累计 151 ticks ≈ 5.03s，因 time.Second/30 整除截断为 33333333ns）应回复 +10 盾至 30
	for i := 0; i < 34; i++ {
		room.Tick(dt)
	}
	if p.Shield != 30 {
		t.Fatalf("expected +10 shield at 5.0s, got %d", p.Shield)
	}

	// 再推进 1.0s（30 ticks）应回复至 40
	for i := 0; i < 30; i++ {
		room.Tick(dt)
	}
	if p.Shield != 40 {
		t.Fatalf("expected +10 shield at 6.0s, got %d", p.Shield)
	}

	// 推进 5.0s 确认钳制在 MaxShield (60)
	for i := 0; i < 150; i++ {
		room.Tick(dt)
	}
	if p.Shield != p.MaxShield {
		t.Fatalf("shield should cap at MaxShield=%d, got %d", p.MaxShield, p.Shield)
	}
}

func TestWeaponEnergyCostAndBurstSingleDeduct(t *testing.T) {
	wantCosts := map[uint32]int32{
		WeaponConfigRifle:          1,
		WeaponConfigShotgun:        3,
		WeaponConfigBurst:          2,
		WeaponConfigGrenade:        4,
		WeaponConfigSniper:         4,
		WeaponConfigSMG:            1,
		WeaponConfigPlasma:         3,
		WeaponConfigPistol:         0,
		WeaponConfigElementStaff:   3,
		WeaponConfigGatling:        2,
		WeaponConfigIronSword:      0,
		WeaponConfigLightsaberBlue: 0,
		WeaponConfigKnightLance:    0,
		WeaponConfigThunderSpear:   1,
	}
	for id, wantCost := range wantCosts {
		w := GetWeaponConfig(id)
		if w.EnergyCost != wantCost {
			t.Fatalf("weapon %d EnergyCost = %d, want %d", id, w.EnergyCost, wantCost)
		}
	}

	sender := newFakeSender()
	room, _ := newRoomOnMap(roomConfig{
		roomID:             303,
		seed:               44,
		playerUIDs:         []uint64{101},
		playerLoadouts:     []event.PlayerLoadout{{UID: 101, CharacterID: CharacterConfigKnight, WeaponID: WeaponConfigPistol, CharacterLevel: 1}},
		loadedTimeoutTicks: 90,
		snapshotEveryTicks: 30,
		moveSpeed:          DefaultMoveSpeed,
		playerRadius:       DefaultPlayerRadius,
		playerHP:           DefaultPlayerHP,
		uidSender:          sender,
	}, 6)
	room.handleRoomLoaded(101, 6)
	p := room.byUID[101]

	// 1. 0 耗蓝武器（制式手枪 8）在 0 能量时仍可开火
	p.Energy = 0
	p.WeaponID = WeaponConfigPistol
	room.tryFireWeapon(p)
	if len(room.projectiles) != 1 || p.Energy != 0 {
		t.Fatalf("0-cost pistol should fire at 0 energy: projs=%d energy=%d", len(room.projectiles), p.Energy)
	}

	// 2. 缺蓝禁止开火：能量 2，霰弹枪耗蓝 3 -> 不进冷却、不扣蓝、不生成弹道
	room.projectiles = nil
	p.WeaponCD = 0
	p.AnimState = knight.EntityAnimState_ANIM_IDLE
	p.WeaponID = WeaponConfigShotgun
	p.Energy = 2
	room.tryFireWeapon(p)
	if len(room.projectiles) != 0 || p.WeaponCD != 0 || p.Energy != 2 || p.AnimState != knight.EntityAnimState_ANIM_IDLE {
		t.Fatalf("insufficient energy should reject fire: projs=%d cd=%v energy=%d state=%v", len(room.projectiles), p.WeaponCD, p.Energy, p.AnimState)
	}

	// 3. 足够能量开火：霰弹枪扣 3 能量并发射 5 发弹丸
	p.Energy = 10
	room.tryFireWeapon(p)
	if len(room.projectiles) != 5 || p.Energy != 7 || p.WeaponCD <= 0 {
		t.Fatalf("shotgun fire failed: projs=%d energy=%d cd=%v", len(room.projectiles), p.Energy, p.WeaponCD)
	}

	// 4. FireBurst（脉冲连发枪耗蓝 2，3 连发）：仅扣扳机时扣一次 2 蓝，后续连发不重复扣蓝
	room.projectiles = nil
	p.WeaponCD = 0
	p.BurstRemaining = 0
	p.WeaponID = WeaponConfigBurst
	p.Energy = 20
	room.tryFireWeapon(p)
	if p.Energy != 18 || len(room.projectiles) != 1 || p.BurstRemaining != 2 {
		t.Fatalf("burst trigger unexpected: energy=%d projs=%d rem=%d", p.Energy, len(room.projectiles), p.BurstRemaining)
	}
	for i := 0; i < 10; i++ {
		room.tickPlayerBurst(p, 1.0/30.0)
	}
	if len(room.projectiles) != 3 || p.BurstRemaining != 0 || p.Energy != 18 {
		t.Fatalf("burst follow-up should not deduct extra energy: projs=%d rem=%d energy=%d", len(room.projectiles), p.BurstRemaining, p.Energy)
	}
}

func TestRestoreMethodsHealAuraAndShieldPickup(t *testing.T) {
	sender := newFakeSender()
	room, _ := newRoomOnMap(roomConfig{
		roomID:             304,
		seed:               45,
		playerUIDs:         []uint64{101, 102},
		playerLoadouts: []event.PlayerLoadout{
			{UID: 101, CharacterID: CharacterConfigKnight, WeaponID: WeaponConfigRifle, CharacterLevel: 1},
			{UID: 102, CharacterID: CharacterConfigPriest, WeaponID: WeaponConfigRifle, CharacterLevel: 1},
		},
		loadedTimeoutTicks: 90,
		snapshotEveryTicks: 30,
		moveSpeed:          DefaultMoveSpeed,
		playerRadius:       DefaultPlayerRadius,
		playerHP:           DefaultPlayerHP,
		uidSender:          sender,
	}, 6)
	room.handleRoomLoaded(101, 6)
	room.handleRoomLoaded(102, 6)

	p1 := room.byUID[101]
	p2 := room.byUID[102]

	// 1. RestoreHP / RestoreShield / RestoreEnergy 钳制与返回值校验
	p1.HP = 100
	if got := p1.RestoreHP(50); got != 20 || p1.HP != 120 {
		t.Fatalf("RestoreHP(50) = %d, hp=%d, want 20/120", got, p1.HP)
	}
	if got := p1.RestoreHP(10); got != 0 {
		t.Fatalf("RestoreHP at max = %d, want 0", got)
	}
	if got := p1.RestoreHP(-5); got != 0 {
		t.Fatalf("RestoreHP(-5) = %d, want 0", got)
	}

	p1.Shield = 45
	if got := p1.RestoreShield(30); got != 15 || p1.Shield != 60 {
		t.Fatalf("RestoreShield(30) = %d, shield=%d, want 15/60", got, p1.Shield)
	}

	p1.Energy = 150
	if got := p1.RestoreEnergy(50); got != 30 || p1.Energy != 180 {
		t.Fatalf("RestoreEnergy(50) = %d, energy=%d, want 30/180", got, p1.Energy)
	}

	// 2. 牧师共鸣圣光阵每 1.0s 脉冲同步恢复 12 HP 与 10 Shield（2人时额外+15蓝+HasteBuff）
	p1.Pos = Vec2{X: 10, Y: 10}
	p2.Pos = Vec2{X: 12, Y: 10}
	p1.HP, p1.Shield = 50, 10
	p2.HP, p2.Shield = 60, 15
	room.triggerPlayerSkill(p2, &knight.InputCmd{Seq: 1})
	room.tickFields(1.05)
	if p1.HP != 62 || p1.Shield != 20 {
		t.Fatalf("resonance aura on p1: hp=%d shield=%d, want 62/20", p1.HP, p1.Shield)
	}
	if p2.HP != 72 || p2.Shield != 25 {
		t.Fatalf("resonance aura on p2: hp=%d shield=%d, want 72/25", p2.HP, p2.Shield)
	}

	// 3. 复原药水（5）同时恢复 HP(+40) 与 Energy(+80)，且 ShieldTimer 正确映射 StatusFlagShield
	p1.HP = 50
	p1.Energy = 40
	room.pickups = []*PickupEntity{{
		EntityID: room.allocEntityID(),
		ConfigID: PickupConfigRestorePotion,
		Pos:      p1.Pos,
	}}
	room.tryPickupInteract(p1)
	if p1.HP != 50+PickupRestoreHealthAmount || p1.Energy != 40+PickupRestoreEnergyAmount {
		t.Fatalf("restore potion failed: hp=%d energy=%d, want %d/%d", p1.HP, p1.Energy, 50+PickupRestoreHealthAmount, 40+PickupRestoreEnergyAmount)
	}
	p1.ShieldTimer = 2.0
	if p1.ShieldTimer <= 0 || p1.statusFlags()&StatusFlagShield == 0 {
		t.Fatalf("StatusFlagShield failed: timer=%v flags=%d", p1.ShieldTimer, p1.statusFlags())
	}
}

func TestPlayerEntitySnapshotTriStats(t *testing.T) {
	sender := newFakeSender()
	room, _ := newRoomOnMap(roomConfig{
		roomID:             305,
		seed:               46,
		playerUIDs:         []uint64{101},
		playerLoadouts:     []event.PlayerLoadout{{UID: 101, CharacterID: CharacterConfigMage, WeaponID: WeaponConfigPlasma, CharacterLevel: 1}},
		loadedTimeoutTicks: 90,
		snapshotEveryTicks: 1,
		moveSpeed:          DefaultMoveSpeed,
		playerRadius:       DefaultPlayerRadius,
		playerHP:           DefaultPlayerHP,
		uidSender:          sender,
	}, 6)
	room.handleRoomLoaded(101, 6)

	snaps := sender.snapshots(101)
	if len(snaps) == 0 {
		t.Fatal("expected initial snapshot on activate")
	}
	st := findEntityByUID(snaps[len(snaps)-1], 101)
	if st == nil {
		t.Fatal("snapshot missing player 101")
	}
	if st.Hp != 80 || st.MaxHp != 80 || st.Shield != 50 || st.MaxShield != 50 || st.Energy != 260 || st.MaxEnergy != 260 {
		t.Fatalf("unexpected Mage EntityState tri-stats: hp=%d/%d shield=%d/%d energy=%d/%d",
			st.Hp, st.MaxHp, st.Shield, st.MaxShield, st.Energy, st.MaxEnergy)
	}
}

func lastDamageEvent(t *testing.T, msgs []*knight.Envelope) *knight.DamageEvent {
	t.Helper()
	var last *knight.DamageEvent
	for _, m := range msgs {
		if ev := m.GetDamageEvent(); ev != nil {
			last = ev
		}
	}
	if last == nil {
		t.Fatal("expected DamageEvent broadcast")
	}
	return last
}
