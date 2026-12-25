package world

import (
	"math"
	"testing"
	"time"

	"knight-server/internal/event"
	knight "knight-server/protogen"
)

func newD1Room(t *testing.T, loadouts []event.PlayerLoadout, mapID uint32, majorStage, minorStage uint32) (*Room, *fakeSender) {
	t.Helper()
	sender := newFakeSender()
	uids := make([]uint64, len(loadouts))
	for i, lo := range loadouts {
		uids[i] = lo.UID
	}
	room, _ := newRoomOnMap(roomConfig{
		roomID:             600,
		seed:               20260420,
		totalMinorStages:   3,
		playerUIDs:         uids,
		playerLoadouts:     loadouts,
		loadedTimeoutTicks: 90,
		snapshotEveryTicks: 1,
		moveSpeed:          DefaultMoveSpeed,
		playerRadius:       DefaultPlayerRadius,
		playerHP:           DefaultPlayerHP,
		uidSender:          sender,
	}, mapID)
	if majorStage > 0 {
		room.floor.MajorStage = majorStage
	}
	if minorStage > 0 {
		room.floor.MinorStage = minorStage
	}
	for _, uid := range uids {
		room.handleRoomLoaded(uid, mapID)
	}
	for _, uid := range uids {
		sender.drain(uid)
	}
	return room, sender
}

func TestD1DynamicDifficultyScalingAndElitePromotion(t *testing.T) {
	// 1. 验证公式倍率：小怪与 Boss 按人数/小关/大关精确缩放
	normalCases := []struct {
		players int
		major   uint32
		minor   uint32
		want    float64
	}{
		{1, 1, 1, 1.00},
		{2, 1, 1, 1.15},
		{3, 1, 1, 1.30},
		{4, 1, 1, 1.50},
		{5, 1, 1, 1.50},
		{1, 1, 2, 1.15},
		{1, 1, 3, 1.30},
		{4, 1, 3, 1.50 * 1.30},
		{2, 2, 2, 1.15 * 1.15 * 1.25},
	}
	for _, tc := range normalCases {
		got := enemyDifficultyHPMult(tc.players, tc.major, tc.minor, false)
		if math.Abs(got-tc.want) > 1e-6 {
			t.Fatalf("normal mult(p=%d, %d-%d) = %v, want %v", tc.players, tc.major, tc.minor, got, tc.want)
		}
	}

	bossCases := []struct {
		players int
		major   uint32
		minor   uint32
		want    float64
	}{
		{1, 1, 3, 1.00},
		{2, 1, 3, 1.40},
		{3, 1, 3, 1.90},
		{4, 1, 3, 2.50},
		{4, 2, 3, 2.50 * 1.30},
	}
	for _, tc := range bossCases {
		got := enemyDifficultyHPMult(tc.players, tc.major, tc.minor, true)
		if math.Abs(got-tc.want) > 1e-6 {
			t.Fatalf("boss mult(p=%d, %d-%d) = %v, want %v", tc.players, tc.major, tc.minor, got, tc.want)
		}
	}

	// 2. 验证 4 人局 Boss 血量确为 1 人局 2.50x
	soloBossRoom, _ := newD1Room(t, []event.PlayerLoadout{{UID: 1, CharacterID: 1, WeaponID: 8, CharacterLevel: 1}}, BossMapID, 1, 3)
	quadBossRoom, _ := newD1Room(t, []event.PlayerLoadout{
		{UID: 1, CharacterID: 1, WeaponID: 8, CharacterLevel: 1},
		{UID: 2, CharacterID: 2, WeaponID: 8, CharacterLevel: 1},
		{UID: 3, CharacterID: 3, WeaponID: 8, CharacterLevel: 1},
		{UID: 4, CharacterID: 4, WeaponID: 8, CharacterLevel: 1},
	}, BossMapID, 1, 3)
	if len(soloBossRoom.enemies) != 1 || len(quadBossRoom.enemies) != 1 {
		t.Fatalf("expected 1 boss in each room: solo=%d quad=%d", len(soloBossRoom.enemies), len(quadBossRoom.enemies))
	}
	soloBossHP := soloBossRoom.enemies[0].MaxHP
	quadBossHP := quadBossRoom.enemies[0].MaxHP
	wantQuadBossHP := int32(math.Round(float64(soloBossHP) * 2.50))
	if quadBossHP != wantQuadBossHP {
		t.Fatalf("4P boss HP = %d, want %d (2.5x of 1P %d)", quadBossHP, wantQuadBossHP, soloBossHP)
	}

	// 3. 验证 3~4 人局与 1-2/1-3 精英占比提高，且刷怪数绝不超过模板刷怪点数量
	mapDef, _ := GetMap(13) // Normal 房，4 个刷怪点，模板全非精英
	solo11, _ := newD1Room(t, []event.PlayerLoadout{{UID: 1, CharacterID: 1, WeaponID: 8, CharacterLevel: 1}}, 13, 1, 1)
	quad13, _ := newD1Room(t, []event.PlayerLoadout{
		{UID: 1, CharacterID: 1, WeaponID: 8, CharacterLevel: 1},
		{UID: 2, CharacterID: 2, WeaponID: 8, CharacterLevel: 1},
		{UID: 3, CharacterID: 3, WeaponID: 8, CharacterLevel: 1},
		{UID: 4, CharacterID: 4, WeaponID: 8, CharacterLevel: 1},
	}, 13, 1, 3)
	countElites := func(enemies []*EnemyEntity) int {
		n := 0
		for _, e := range enemies {
			if e.IsElite {
				n++
			}
		}
		return n
	}
	if len(solo11.enemies) > len(mapDef.EnemySpawns) || len(quad13.enemies) > len(mapDef.EnemySpawns) {
		t.Fatalf("enemy count exceeded template spawns (%d): solo11=%d quad13=%d", len(mapDef.EnemySpawns), len(solo11.enemies), len(quad13.enemies))
	}
	if len(quad13.pendingWaves) != 1 || len(quad13.pendingWaves[0]) > len(mapDef.EnemySpawns) {
		t.Fatalf("wave 2 exceeded template spawns: pending=%v", quad13.pendingWaves)
	}
	if countElites(solo11.enemies) != 0 {
		t.Fatalf("1P 1-1 normal room should have 0 promoted elites, got %d", countElites(solo11.enemies))
	}
	if countElites(quad13.enemies) < 2 {
		t.Fatalf("4P 1-3 normal room should promote elites (>=2), got %d", countElites(quad13.enemies))
	}
	// 验证 4P 1-3 小怪血量显著高于 1P 1-1
	for _, e := range quad13.enemies {
		cfg := quad13.enemyConfig(e.ConfigID, false)
		expectedScale := enemyDifficultyHPMult(4, 1, 3, false)
		if e.IsElite {
			expectedScale *= globalCfg.EliteHPMultiplier
		}
		wantHP := int32(math.Round(float64(cfg.MaxHP) * expectedScale))
		if e.MaxHP != wantHP {
			t.Fatalf("4P 1-3 enemy cfg=%d elite=%v MaxHP=%d, want %d", e.ConfigID, e.IsElite, e.MaxHP, wantHP)
		}
	}
}

func TestD1MultiWaveCombatRoomWarningAndBacktrack(t *testing.T) {
	// 普通房（Map 2）与精英房（Map 8）均启用 2 波次；Boss/非战斗房为 1 波（或 0 怪）
	for _, mapID := range []uint32{2, 8} {
		room, sender := newD1Room(t, []event.PlayerLoadout{{UID: 101, CharacterID: 1, WeaponID: 8, CharacterLevel: 1}}, mapID, 1, 1)
		p := room.byUID[101]
		if room.waveIndex != 1 || room.waveTotal != 2 || len(room.pendingWaves) != 1 {
			t.Fatalf("map %d: expected 2-wave setup, idx=%d total=%d pending=%d", mapID, room.waveIndex, room.waveTotal, len(room.pendingWaves))
		}

		// 清完第 1 波：不开门、不标 cleared、不掉奖励宝箱，进入 1.2s 落雷预警期并广播 MSG_WAVE_WARNING
		for _, e := range append([]*EnemyEntity(nil), room.enemies...) {
			room.damageEnemy(p.EntityID, p.UID, e, e.HP, e.Pos)
		}
		sender.drain(101)
		room.Tick(time.Second / 30)

		if room.doorOpen || room.currentRoomCleared || !room.waveWarningActive {
			t.Fatalf("map %d: wave 1 clear must start warning without opening door (door=%v cleared=%v warning=%v)", mapID, room.doorOpen, room.currentRoomCleared, room.waveWarningActive)
		}
		for _, pk := range room.pickups {
			if pk.ConfigID == PickupConfigRewardChest {
				t.Fatalf("map %d: reward chest must not spawn after wave 1", mapID)
			}
		}

		var warning *knight.WaveWarning
		for _, env := range sender.drain(101) {
			if ww := env.GetWaveWarning(); ww != nil {
				warning = ww
			}
		}
		if warning == nil || warning.WaveIndex != 2 || warning.TotalWaves != 2 || math.Abs(float64(warning.DelaySec-1.2)) > 1e-4 || len(warning.Points) == 0 {
			t.Fatalf("map %d: unexpected WaveWarning: %+v", mapID, warning)
		}

		// 预警期前半段（30 ticks = 1.0s < 1.2s）：门保持锁定，第 2 波未刷出
		for i := 0; i < 30; i++ {
			room.Tick(time.Second / 30)
		}
		if !room.waveWarningActive || len(room.enemies) != 0 || room.doorOpen {
			t.Fatalf("map %d: wave 2 spawned too early at 1.0s: warn=%v enemies=%d door=%v", mapID, room.waveWarningActive, len(room.enemies), room.doorOpen)
		}

		// 推进至 1.2s 到期（再 7 ticks）：正式刷出第 2 波并广播 EntitySpawn，落点与预警点一一对应
		sender.drain(101)
		for i := 0; i < 7; i++ {
			room.Tick(time.Second / 30)
		}
		if room.waveWarningActive || room.waveIndex != 2 || len(room.enemies) != len(warning.Points) {
			t.Fatalf("map %d: wave 2 should have spawned after 1.2s: warn=%v idx=%d enemies=%d want=%d",
				mapID, room.waveWarningActive, room.waveIndex, len(room.enemies), len(warning.Points))
		}
		for i, pt := range warning.Points {
			e := room.enemies[i]
			if math.Abs(float64(e.Pos.X-pt.PosX)) > 0.1 || math.Abs(float64(e.Pos.Y-pt.PosY)) > 0.1 {
				t.Fatalf("map %d: wave 2 enemy[%d] pos=%+v != warning point (%v,%v)", mapID, i, e.Pos, pt.PosX, pt.PosY)
			}
		}
		var sawWave2Spawn bool
		for _, env := range sender.drain(101) {
			if es := env.GetEntitySpawn(); es != nil && len(es.Entities) == len(warning.Points) {
				sawWave2Spawn = true
			}
		}
		if !sawWave2Spawn {
			t.Fatalf("map %d: expected EntitySpawn for wave 2", mapID)
		}

		// 清完第 2 波（含 D3 分裂史莱姆/重盾卫兵/图腾师）：标 cleared、开门并掉落清房奖励宝箱
		killCurrentWaveEnemies(room, p)
		room.Tick(time.Second / 30)
		if !room.doorOpen || !room.currentRoomCleared {
			t.Fatalf("map %d: expected room cleared and door open after wave 2", mapID)
		}
		var hasChest bool
		for _, pk := range room.pickups {
			if pk.ConfigID == PickupConfigRewardChest {
				hasChest = true
			}
		}
		if !hasChest {
			t.Fatalf("map %d: expected reward chest after wave 2 clear", mapID)
		}
	}

	// Boss 房为 1 波，不进入 Wave 2 预警
	bossRoom, _ := newD1Room(t, []event.PlayerLoadout{{UID: 101, CharacterID: 1, WeaponID: 8, CharacterLevel: 1}}, BossMapID, 1, 3)
	if bossRoom.waveTotal != 1 || len(bossRoom.pendingWaves) != 0 {
		t.Fatalf("boss room should be single-wave, got total=%d pending=%d", bossRoom.waveTotal, len(bossRoom.pendingWaves))
	}

	// 切房清理待刷波次状态，且回溯已清房绝不重复刷波
	room, _ := newD1Room(t, []event.PlayerLoadout{{UID: 101, CharacterID: 1, WeaponID: 8, CharacterLevel: 1}}, 2, 1, 1)
	nb := linkNeighbor(room, DoorEast, 6)
	p := room.byUID[101]
	for _, e := range append([]*EnemyEntity(nil), room.enemies...) {
		room.damageEnemy(p.EntityID, p.UID, e, e.HP, e.Pos)
	}
	room.Tick(time.Second / 30) // 进入预警期
	if !room.waveWarningActive {
		t.Fatal("expected active wave warning before forced transition")
	}
	room.cleanupRoomEntities()
	if room.waveWarningActive || room.waveWarningTimer != 0 || len(room.pendingWaves) != 0 || len(room.waveWarningSpecs) != 0 {
		t.Fatalf("cleanupRoomEntities must clear wave state: warn=%v timer=%v pending=%d specs=%d",
			room.waveWarningActive, room.waveWarningTimer, len(room.pendingWaves), len(room.waveWarningSpecs))
	}

	// 回溯已清房不重复刷波
	clearedRoom, sender := newD1Room(t, []event.PlayerLoadout{{UID: 101, CharacterID: 1, WeaponID: 8, CharacterLevel: 1}}, 2, 1, 1)
	nb2 := linkNeighbor(clearedRoom, DoorEast, 6)
	startNodeID := clearedRoom.floor.CurrentNodeID
	clearAllRoomWaves(clearedRoom, clearedRoom.byUID[101])
	clearedRoom.transitionToGridNode(nb2.NodeID, DoorEast)
	clearedRoom.handleRoomLoadedWithSeq(101, 6, clearedRoom.transitionSeq)
	clearedRoom.transitionToGridNode(startNodeID, DoorWest)
	sender.drain(101)
	clearedRoom.handleRoomLoadedWithSeq(101, 2, clearedRoom.transitionSeq)
	clearedRoom.Tick(time.Second / 30)
	if len(clearedRoom.enemies) != 0 || len(clearedRoom.pendingWaves) != 0 || clearedRoom.waveWarningActive || !clearedRoom.doorOpen {
		t.Fatalf("backtracked cleared room must not respawn waves: enemies=%d pending=%d warn=%v door=%v",
			len(clearedRoom.enemies), len(clearedRoom.pendingWaves), clearedRoom.waveWarningActive, clearedRoom.doorOpen)
	}
	_ = nb
}

func TestD1DownedAndReviveFullLifecycle(t *testing.T) {
	// 1. 单人局归零直接团灭，不进倒地态
	var soloOutcome knight.GameOutcome
	soloRoom, _ := newRoomOnMap(roomConfig{
		roomID:             610,
		seed:               1001,
		playerUIDs:         []uint64{1},
		loadedTimeoutTicks: 90,
		snapshotEveryTicks: 1,
		moveSpeed:          DefaultMoveSpeed,
		playerRadius:       DefaultPlayerRadius,
		playerHP:           DefaultPlayerHP,
		uidSender:          newFakeSender(),
		onMatchFinish:      func(rep MatchFinishReport) { soloOutcome = rep.Outcome },
	}, 6)
	soloRoom.handleRoomLoaded(1, 6)
	sp := soloRoom.byUID[1]
	sp.Shield = 0
	soloRoom.damagePlayer(999, sp, sp.HP, sp.Pos)
	if sp.Downed || sp.Alive || soloOutcome != knight.GameOutcome_OUTCOME_DEFEAT {
		t.Fatalf("solo lethal damage must immediately defeat: downed=%v alive=%v outcome=%v", sp.Downed, sp.Alive, soloOutcome)
	}

	// 2. 双人局：倒地爬行、禁操作、免伤、不回盾、AI 跳过、救援进度/衰减/圣光阵翻倍/拉起
	var finishOutcome knight.GameOutcome
	sender := newFakeSender()
	room, _ := newRoomOnMap(roomConfig{
		roomID:             611,
		seed:               1002,
		playerUIDs:         []uint64{1, 2},
		playerLoadouts: []event.PlayerLoadout{
			{UID: 1, CharacterID: CharacterConfigPriest, WeaponID: WeaponConfigPistol, CharacterLevel: 1},
			{UID: 2, CharacterID: CharacterConfigKnight, WeaponID: WeaponConfigPistol, CharacterLevel: 1},
		},
		loadedTimeoutTicks: 90,
		snapshotEveryTicks: 1,
		moveSpeed:          DefaultMoveSpeed,
		playerRadius:       DefaultPlayerRadius,
		playerHP:           DefaultPlayerHP,
		uidSender:          sender,
		onMatchFinish:      func(rep MatchFinishReport) { finishOutcome = rep.Outcome },
	}, 6)
	room.handleRoomLoaded(1, 6)
	room.handleRoomLoaded(2, 6)
	p1, p2 := room.byUID[1], room.byUID[2]
	p1.Pos = Vec2{X: 5, Y: 10}
	p2.Pos = resolveCollisions(Vec2{X: 12, Y: 10}, room.playerRadius, room.geom)
	p2.SecondaryWeaponID = WeaponConfigShotgun
	p2.Shield = 0
	sender.drain(1)
	sender.drain(2)

	// P2 血量归零进入倒地态（不发 EntityDespawn）
	room.damagePlayer(999, p2, p2.HP, p2.Pos)
	if !p2.Downed || !p2.Alive || p2.HP != 0 || p2.Shield != 0 || p2.AnimState != knight.EntityAnimState_ANIM_DOWNED || math.Abs(float64(p2.DownedTimer-18.0)) > 1e-4 {
		t.Fatalf("unexpected downed state: %+v", p2)
	}
	if finishOutcome != knight.GameOutcome_OUTCOME_NONE {
		t.Fatalf("should not defeat while teammate stands: %v", finishOutcome)
	}
	for _, env := range sender.drain(1) {
		if ed := env.GetEntityDespawn(); ed != nil {
			t.Fatalf("downed player must not emit EntityDespawn: %+v", ed)
		}
	}

	// toProto 正确携带 ANIM_DOWNED、DownedRatio、ReviveRatio
	st := p2.toProto()
	if st.State != knight.EntityAnimState_ANIM_DOWNED || math.Abs(float64(st.DownedRatio-1.0)) > 1e-4 || st.ReviveRatio != 0 {
		t.Fatalf("unexpected downed proto: state=%v downedRatio=%v reviveRatio=%v", st.State, st.DownedRatio, st.ReviveRatio)
	}

	// 倒地可 0.35x 缓慢爬行，但忽略攻击/技能/交互/切枪，免疫伤害且不回盾
	startX := p2.Pos.X
	stepSec := float32((time.Second / 30).Seconds())
	p2.PendingInputs = append(p2.PendingInputs, &knight.InputCmd{
		Seq:      1,
		MoveX:    1,
		MoveY:    0,
		AimAngle: 0,
		Buttons:  uint32(knight.InputButtons_BTN_ATTACK | knight.InputButtons_BTN_SKILL | knight.InputButtons_BTN_INTERACT | knight.InputButtons_BTN_SWAP_WEAPON),
	})
	room.Tick(time.Second / 30)
	wantDX := p2.MoveSpeed * downedMoveSpeedMult * stepSec
	if math.Abs(float64((p2.Pos.X-startX)-wantDX)) > 1e-3 {
		t.Fatalf("downed crawl dx = %v, want %v", p2.Pos.X-startX, wantDX)
	}
	if len(room.projectiles) != 0 || p2.SkillCD != 0 || p2.WeaponID != WeaponConfigPistol {
		t.Fatalf("downed player must ignore attack/skill/swap: projs=%d skillCD=%v weapon=%d", len(room.projectiles), p2.SkillCD, p2.WeaponID)
	}
	// 免疫敌伤且不回盾
	takenBefore := p2.DamageTaken
	room.damagePlayer(999, p2, 50, p2.Pos)
	if p2.DamageTaken != takenBefore {
		t.Fatal("downed player must be immune to enemy damage")
	}
	p2.ShieldRegenDelayTimer = 0
	room.tickPlayerShieldRegen(p2, 5.0)
	if p2.Shield != 0 {
		t.Fatalf("downed player must not regenerate shield, got %d", p2.Shield)
	}

	// 怪物 AI 选目标跳过倒地玩家 P2（即便离 P2 更近，也必须锁定站立的 P1）
	enemy := room.spawnEnemy(EnemySpawnSpec{Pos: Vec2{X: p2.Pos.X + 0.5, Y: p2.Pos.Y}, ConfigID: EnemyConfigMelee})
	if target := room.nearestAlivePlayer(enemy.Pos); target != p1 {
		t.Fatalf("monster AI must skip downed player, got %+v", target)
	}
	enemy.Alive = false

	// P1 靠近至 <= 2.0u 开始救援：流血倒计时暂停，救援进度按 1.0/s 累计
	p1.Pos = Vec2{X: p2.Pos.X - 1.5, Y: p2.Pos.Y}
	downedBefore := p2.DownedTimer
	room.tickDownedPlayers(1.0)
	if math.Abs(float64(p2.DownedTimer-downedBefore)) > 1e-4 || math.Abs(float64(p2.ReviveProgress-1.0)) > 1e-4 {
		t.Fatalf("expected paused bleedout and +1.0 revive progress: timer=%v(want %v) prog=%v", p2.DownedTimer, downedBefore, p2.ReviveProgress)
	}

	// P1 离开 > 2.0u：救援进度按 0.5/s 衰减，流血恢复计时
	p1.Pos = Vec2{X: p2.Pos.X - 5.0, Y: p2.Pos.Y}
	room.tickDownedPlayers(1.0)
	if math.Abs(float64(p2.ReviveProgress-0.5)) > 1e-4 || math.Abs(float64(p2.DownedTimer-(downedBefore-1.0))) > 1e-4 {
		t.Fatalf("expected 0.5/s decay and resumed bleedout: timer=%v prog=%v", p2.DownedTimer, p2.ReviveProgress)
	}

	// 牧师 P1 在倒地队友旁开启共鸣圣光阵：救援速度翻倍为 2.0/s，剩余 2.0s 进度仅需 1.0s 即可拉起！
	p1.Pos = Vec2{X: p2.Pos.X - 1.0, Y: p2.Pos.Y}
	room.triggerPlayerSkill(p1, &knight.InputCmd{Seq: 1})
	sender.drain(1)
	room.tickDownedPlayers(1.0) // 0.5 + 2.0*1.0 = 2.5 -> 拉起！
	if p2.Downed || !p2.Alive {
		t.Fatalf("expected P2 revived in resonance aura: downed=%v alive=%v prog=%v", p2.Downed, p2.Alive, p2.ReviveProgress)
	}
	wantHP := int32(math.Ceil(float64(p2.MaxHP) * 0.30))
	if p2.HP != wantHP || p2.Shield != p2.MaxShield || math.Abs(float64(p2.InvulnTimer-2.0)) > 1e-4 {
		t.Fatalf("unexpected revived stats: hp=%d(want %d) shield=%d(want %d) invuln=%v", p2.HP, wantHP, p2.Shield, p2.MaxShield, p2.InvulnTimer)
	}
	var gotReviveCombo bool
	for _, env := range sender.drain(1) {
		if ce := env.GetComboEvent(); ce != nil && ce.Kind == knight.ComboEventKind_COMBO_TEAM_REVIVE && ce.ActorId == p1.EntityID && ce.TargetId == p2.EntityID {
			gotReviveCombo = true
		}
	}
	if !gotReviveCombo {
		t.Fatal("expected ComboEvent(COMBO_TEAM_REVIVE) broadcast on revive")
	}

	// 3. 清房自动拉起倒地队友
	combatRoom, combatSender := newD1Room(t, []event.PlayerLoadout{
		{UID: 1, CharacterID: 1, WeaponID: 8, CharacterLevel: 1},
		{UID: 2, CharacterID: 2, WeaponID: 8, CharacterLevel: 1},
	}, 2, 1, 1)
	cp1, cp2 := combatRoom.byUID[1], combatRoom.byUID[2]
	cp1.Pos = Vec2{X: 3, Y: 10}
	cp2.Pos = Vec2{X: 25, Y: 10}
	cp2.Shield = 0
	combatRoom.damagePlayer(999, cp2, cp2.HP, cp2.Pos)
	if !cp2.Downed {
		t.Fatal("expected cp2 downed")
	}
	combatSender.drain(1)
	clearAllRoomWaves(combatRoom, cp1)
	if cp2.Downed || !cp2.Alive || cp2.Shield != cp2.MaxShield || cp2.InvulnTimer < 1.5 {
		t.Fatalf("room clear must auto-revive downed teammate: downed=%v alive=%v shield=%d invuln=%v", cp2.Downed, cp2.Alive, cp2.Shield, cp2.InvulnTimer)
	}

	// 4. 全员倒地立即团灭 & removePlayer 移除最后站立队友立即团灭
	var wipeOutcome knight.GameOutcome
	wipeRoom, _ := newRoomOnMap(roomConfig{
		roomID:             612,
		seed:               1003,
		playerUIDs:         []uint64{1, 2},
		loadedTimeoutTicks: 90,
		snapshotEveryTicks: 1,
		moveSpeed:          DefaultMoveSpeed,
		playerRadius:       DefaultPlayerRadius,
		playerHP:           DefaultPlayerHP,
		uidSender:          newFakeSender(),
		onMatchFinish:      func(rep MatchFinishReport) { wipeOutcome = rep.Outcome },
	}, 6)
	wipeRoom.handleRoomLoaded(1, 6)
	wipeRoom.handleRoomLoaded(2, 6)
	wp1, wp2 := wipeRoom.byUID[1], wipeRoom.byUID[2]
	wp1.Shield, wp2.Shield = 0, 0
	wipeRoom.damagePlayer(999, wp2, wp2.HP, wp2.Pos) // P2 倒地
	if wipeOutcome != knight.GameOutcome_OUTCOME_NONE {
		t.Fatalf("unexpected early wipe when P1 still stands: %v", wipeOutcome)
	}
	wipeRoom.damagePlayer(999, wp1, wp1.HP, wp1.Pos) // P1 也倒 → 全员失能立即团灭
	if wipeOutcome != knight.GameOutcome_OUTCOME_DEFEAT {
		t.Fatalf("expected immediate defeat when last standing player falls, got %v", wipeOutcome)
	}

	var dcOutcome knight.GameOutcome
	dcRoom, _ := newRoomOnMap(roomConfig{
		roomID:             613,
		seed:               1004,
		playerUIDs:         []uint64{1, 2},
		loadedTimeoutTicks: 90,
		snapshotEveryTicks: 1,
		moveSpeed:          DefaultMoveSpeed,
		playerRadius:       DefaultPlayerRadius,
		playerHP:           DefaultPlayerHP,
		uidSender:          newFakeSender(),
		onMatchFinish:      func(rep MatchFinishReport) { dcOutcome = rep.Outcome },
	}, 6)
	dcRoom.handleRoomLoaded(1, 6)
	dcRoom.handleRoomLoaded(2, 6)
	dp1, dp2 := dcRoom.byUID[1], dcRoom.byUID[2]
	dp2.Shield = 0
	dcRoom.damagePlayer(999, dp2, dp2.HP, dp2.Pos) // P2 倒地
	dcRoom.removePlayer(dp1.UID, event.LeaveDisconnect)
	if dcOutcome != knight.GameOutcome_OUTCOME_DEFEAT {
		t.Fatalf("disconnecting last standing player with only downed remaining must trigger defeat, got %v", dcOutcome)
	}
}

func TestD1ComboFlameBannerXArcanePrismSupernova(t *testing.T) {
	room, sender := newD1Room(t, []event.PlayerLoadout{
		{UID: 1, CharacterID: CharacterConfigKnight, WeaponID: WeaponConfigPistol, CharacterLevel: 1},
		{UID: 2, CharacterID: CharacterConfigMage, WeaponID: WeaponConfigPistol, CharacterLevel: 1},
	}, 6, 1, 1)
	k, m := room.byUID[1], room.byUID[2]
	k.Pos = Vec2{X: 8, Y: 10}
	k.Facing = 0
	m.Pos = Vec2{X: 11, Y: 10}
	m.Facing = 0

	room.triggerPlayerSkill(k, &knight.InputCmd{Seq: 1}) // 战旗在 (10.2, 10)
	room.triggerPlayerSkill(m, &knight.InputCmd{Seq: 1}) // 棱镜在 (14.0, 10)
	banner := room.fields[0]
	prism := room.fields[1]

	// 放置测试敌人：距棱镜 4.8u（普通新星半径 4.2u 够不到，火奥超新星 4.2*1.25 = 5.25u 可以命中！）
	farEnemy := room.spawnEnemy(EnemySpawnSpec{Pos: Vec2{X: prism.Pos.X + 4.8, Y: prism.Pos.Y}, ConfigID: EnemyConfigElite})
	farEnemy.HP, farEnemy.MaxHP = 1000, 1000
	sender.drain(1)

	// 1. 友弹穿过战旗获得 ENHANCE_FLAG_FLAME（同步至 EntityState.EnhanceFlags）
	proj := room.createProjectileFull(k.EntityID, k.UID, true, ProjConfigPistol, Vec2{X: banner.Pos.X - 0.5, Y: banner.Pos.Y}, 0, 20, 15, 0.15, 20, 0, 1, 0)
	room.onProjectilePassFields(proj, proj.Pos, Vec2{X: banner.Pos.X + 0.5, Y: banner.Pos.Y}, 0)
	if proj.EnhanceFlags&uint32(knight.ProjectileEnhanceFlag_ENHANCE_FLAG_FLAME) == 0 || proj.toProto().EnhanceFlags != proj.EnhanceFlags {
		t.Fatalf("expected ENHANCE_FLAG_FLAME synced to proto: flags=%d proto=%d", proj.EnhanceFlags, proj.toProto().EnhanceFlags)
	}
	dmgAfterBanner := proj.Damage // ScaleDamage(20, 1.35) = 27

	// 2. 含火焰强化的友弹命中棱镜 → 分裂 +2 发火焰追踪 AOE 弹、双倍充能、FlameInfused=true(Tier=2)、广播 COMBO_FLAME_PRISM_STORM
	_, splits := room.onProjectilePassFields(proj, Vec2{X: prism.Pos.X - 0.5, Y: prism.Pos.Y}, Vec2{X: prism.Pos.X + 0.5, Y: prism.Pos.Y}, 0)
	if len(splits) != 2 {
		t.Fatalf("flame x prism must split into 2 projectiles, got %d", len(splits))
	}
	wantFlags := uint32(knight.ProjectileEnhanceFlag_ENHANCE_FLAG_FLAME | knight.ProjectileEnhanceFlag_ENHANCE_FLAG_ARCANE | knight.ProjectileEnhanceFlag_ENHANCE_FLAG_FLAME_ARCANE)
	if proj.EnhanceFlags != wantFlags {
		t.Fatalf("main proj flags = %d, want %d", proj.EnhanceFlags, wantFlags)
	}
	for i, sp := range splits {
		if sp.EnhanceFlags != wantFlags || sp.AOERadius < flameBannerMinAOERadius || sp.HomingTurnRateDeg <= 0 {
			t.Fatalf("split[%d] unexpected state: flags=%d aoe=%v homing=%v", i, sp.EnhanceFlags, sp.AOERadius, sp.HomingTurnRateDeg)
		}
	}
	expectedRefractDmg := ScaleDamage(dmgAfterBanner, arcanePrismDamageMult)
	if prism.StoredDamage != expectedRefractDmg*2 || !prism.FlameInfused || prism.Tier != 2 {
		t.Fatalf("prism flame infusion mismatch: stored=%d(want %d) infused=%v tier=%d", prism.StoredDamage, expectedRefractDmg*2, prism.FlameInfused, prism.Tier)
	}
	var gotComboCount int
	for _, env := range sender.drain(1) {
		if ce := env.GetComboEvent(); ce != nil && ce.Kind == knight.ComboEventKind_COMBO_FLAME_PRISM_STORM {
			gotComboCount++
		}
	}
	if gotComboCount == 0 {
		t.Fatal("expected COMBO_FLAME_PRISM_STORM broadcast on flame-prism refraction")
	}

	// 3. 棱镜引爆升级为火奥超新星（范围 1.25x 命中 4.8u 处敌人、伤害 1.35x + 3.0s 持续灼烧 DoT）
	prism.StoredDamage = 200
	room.triggerPrismNova(prism)
	baseNova := mustSkillConfig(SkillConfigArcanePrism).BaseDamage + 200/4 // 35 + 50 = 85
	wantSupernovaDmg := ScaleDamage(baseNova, 1.35)
	if farEnemy.HP != 1000-wantSupernovaDmg {
		t.Fatalf("supernova hit farEnemy HP=%d, want %d (dmg=%d)", farEnemy.HP, 1000-wantSupernovaDmg, wantSupernovaDmg)
	}
	if math.Abs(float64(farEnemy.BurnTimer-3.0)) > 1e-4 {
		t.Fatalf("expected 3.0s burn DoT applied, got %v", farEnemy.BurnTimer)
	}
	var gotSupernovaCombo bool
	for _, env := range sender.drain(1) {
		if ce := env.GetComboEvent(); ce != nil && ce.Kind == knight.ComboEventKind_COMBO_FLAME_PRISM_STORM && ce.Radius > mustSkillConfig(SkillConfigArcanePrism).AOERadius {
			gotSupernovaCombo = true
		}
	}
	if !gotSupernovaCombo {
		t.Fatal("expected COMBO_FLAME_PRISM_STORM broadcast on fire-arcane supernova")
	}

	// 推进 3.1s 模拟，确认灼烧 DoT 走标准扣血流程持续生效并自动过期
	hpBeforeBurn := farEnemy.HP
	for i := 0; i < 95; i++ {
		room.tickEnemyBurn(farEnemy, float32((time.Second / 30).Seconds()))
	}
	if farEnemy.HP >= hpBeforeBurn || farEnemy.BurnTimer != 0 {
		t.Fatalf("expected burn DoT damage and expiry: before=%d after=%d timer=%v", hpBeforeBurn, farEnemy.HP, farEnemy.BurnTimer)
	}
}

func TestD1ComboConversionShieldXResonanceAuraSanctuaryBastion(t *testing.T) {
	room, sender := newD1Room(t, []event.PlayerLoadout{
		{UID: 1, CharacterID: CharacterConfigPaladin, WeaponID: WeaponConfigPistol, CharacterLevel: 1},
		{UID: 2, CharacterID: CharacterConfigPriest, WeaponID: WeaponConfigPistol, CharacterLevel: 1},
		{UID: 3, CharacterID: CharacterConfigRanger, WeaponID: WeaponConfigPistol, CharacterLevel: 1},
	}, 6, 1, 1)
	pa, pr, ra := room.byUID[1], room.byUID[2], room.byUID[3]
	pr.Pos = Vec2{X: 12, Y: 10}
	pa.Pos = Vec2{X: 11, Y: 10}
	pa.Facing = 0
	ra.Pos = Vec2{X: 13, Y: 10}

	// 牧师开圣光阵，圣骑士在阵内开转换光盾 → 光盾立即进入圣域堡垒协同态 (Tier=2)
	room.triggerPlayerSkill(pr, &knight.InputCmd{Seq: 1})
	room.triggerPlayerSkill(pa, &knight.InputCmd{Seq: 1})
	var shield *FieldEntity
	for _, f := range room.fields {
		if f.Kind == knight.FieldKind_FIELD_CONVERSION_SHIELD {
			shield = f
		}
	}
	if shield == nil || shield.Tier != 2 {
		t.Fatalf("expected conversion shield inside resonance aura to have Tier=2, got %+v", shield)
	}

	// 1. 0 蓄能状态下友弹穿盾立即获得雷电穿透强化（无需等待 50% 蓄能）
	friendly := &ProjectileEntity{EntityID: room.allocEntityID(), OwnerID: ra.EntityID, OwnerUID: ra.UID, FromPlayer: true, Damage: 20, Radius: 0.15, PierceLeft: 1}
	room.onProjectilePassFields(friendly, Vec2{X: shield.Pos.X - 0.5, Y: shield.Pos.Y}, Vec2{X: shield.Pos.X + 0.5, Y: shield.Pos.Y}, 0)
	if friendly.EnhanceFlags&uint32(knight.ProjectileEnhanceFlag_ENHANCE_FLAG_THUNDER) == 0 || friendly.Damage != 25 || friendly.PierceLeft != 2 {
		t.Fatalf("sanctuary shield must immediately thunder-enhance friendly shot: flags=%d dmg=%d pierce=%d", friendly.EnhanceFlags, friendly.Damage, friendly.PierceLeft)
	}

	// 2. 挡敌弹为阵内全体存活站立队友恢复 8 点护盾，并节流广播 COMBO_SANCTUARY_BASTION
	pa.Shield, pr.Shield, ra.Shield = 0, 0, 0
	sender.drain(1)
	eb1 := &ProjectileEntity{EntityID: room.allocEntityID(), FromPlayer: false, Vel: Vec2{X: -10, Y: 0}, Damage: 20, Radius: 0.15}
	consumed, _ := room.onProjectilePassFields(eb1, Vec2{X: shield.Pos.X + 0.5, Y: shield.Pos.Y}, Vec2{X: shield.Pos.X - 0.5, Y: shield.Pos.Y}, 0)
	if !consumed || pa.Shield != 8 || pr.Shield != 8 || ra.Shield != 8 {
		t.Fatalf("sanctuary bastion block should restore +8 shield to all allies inside aura: consumed=%v shields=(%d,%d,%d)", consumed, pa.Shield, pr.Shield, ra.Shield)
	}
	// 紧接着再挡一发：继续回 +8 护盾，但 ComboEvent 处于节流期内不刷屏
	eb2 := &ProjectileEntity{EntityID: room.allocEntityID(), FromPlayer: false, Vel: Vec2{X: -10, Y: 0}, Damage: 20, Radius: 0.15}
	room.onProjectilePassFields(eb2, Vec2{X: shield.Pos.X + 0.5, Y: shield.Pos.Y}, Vec2{X: shield.Pos.X - 0.5, Y: shield.Pos.Y}, 0)
	if pa.Shield != 16 || pr.Shield != 16 || ra.Shield != 16 {
		t.Fatalf("second sanctuary block should still restore +8 shield: shields=(%d,%d,%d)", pa.Shield, pr.Shield, ra.Shield)
	}
	comboEvents := 0
	for _, env := range sender.drain(1) {
		if ce := env.GetComboEvent(); ce != nil && ce.Kind == knight.ComboEventKind_COMBO_SANCTUARY_BASTION {
			comboEvents++
		}
	}
	if comboEvents != 1 {
		t.Fatalf("expected throttled COMBO_SANCTUARY_BASTION count=1, got %d", comboEvents)
	}
}

func TestD1ComboWeaknessBeaconXShadowRiftExecutionChain(t *testing.T) {
	room, sender := newD1Room(t, []event.PlayerLoadout{
		{UID: 1, CharacterID: CharacterConfigRanger, WeaponID: WeaponConfigPistol, CharacterLevel: 1},
		{UID: 2, CharacterID: CharacterConfigAssassin, WeaponID: WeaponConfigPistol, CharacterLevel: 1},
	}, 6, 1, 1)
	ra, as := room.byUID[1], room.byUID[2]
	ra.Pos = Vec2{X: 8, Y: 10}
	as.Pos = Vec2{X: 10, Y: 10}
	as.Facing = 0

	target := room.spawnEnemy(EnemySpawnSpec{Pos: Vec2{X: 12, Y: 10}, ConfigID: EnemyConfigElite, IsElite: true})
	target.HP, target.MaxHP = 1000, 1000

	// 刺客先疾跑挂暗影裂痕，游侠再挂弱点信标（避免刺客疾跑斩击先计入 1 层信标，确保从 0 层精确计数 4+1=5 击）
	room.triggerPlayerSkill(as, &knight.InputCmd{Seq: 1, MoveX: 1})
	room.triggerPlayerSkill(ra, &knight.InputCmd{Seq: 1, MoveX: 1})
	if target.BeaconTimer <= 0 || target.ShadowMarkTimer <= 0 || target.BeaconHits != 0 {
		t.Fatalf("expected both marks active with 0 beacon hits: beacon=%v shadow=%v hits=%d", target.BeaconTimer, target.ShadowMarkTimer, target.BeaconHits)
	}
	raCDBefore := ra.SkillCD
	asCDBefore := as.SkillCD

	// 前 4 击不引爆
	for i := 0; i < 4; i++ {
		room.damageEnemy(ra.EntityID, ra.UID, target, 10, target.Pos)
	}
	if target.BeaconHits != 4 || target.ShadowMarkTimer <= 0 {
		t.Fatalf("should not detonate before 5th hit: hits=%d shadow=%v", target.BeaconHits, target.ShadowMarkTimer)
	}

	// 第 5 击触发「处决连锁」：享 1.20x 破甲引爆 + 6 枚 360° 暗影飞镖 + 清空双标记 + 双返 CD + COMBO_EXECUTION_CHAIN
	room.projectiles = nil
	sender.drain(1)
	hpBefore5 := target.HP
	room.damageEnemy(ra.EntityID, ra.UID, target, 10, target.Pos)

	if target.BeaconTimer != 0 || target.BeaconHits != 0 || target.ShadowMarkTimer != 0 {
		t.Fatalf("both marks must clear after execution chain: beacon=%v hits=%d shadow=%v", target.BeaconTimer, target.BeaconHits, target.ShadowMarkTimer)
	}
	// 第 5 击本身 10*1.2=12 + 引爆 AOE 55*1.2=66 => 78
	if gotDmg := hpBefore5 - target.HP; gotDmg != 78 {
		t.Fatalf("execution chain 5th hit total dmg = %d, want 78 (12 + 66)", gotDmg)
	}
	if len(room.projectiles) != shadowMarkDeathDartCount {
		t.Fatalf("expected %d shadow darts spawned, got %d", shadowMarkDeathDartCount, len(room.projectiles))
	}
	for _, dart := range room.projectiles {
		if dart.EnhanceFlags&uint32(knight.ProjectileEnhanceFlag_ENHANCE_FLAG_DEFLECTED) == 0 {
			t.Fatalf("shadow dart missing ENHANCE_FLAG_DEFLECTED: %+v", dart)
		}
	}
	if ra.SkillCD > raCDBefore-0.5*ra.SkillCDTotal+1e-3 {
		t.Fatalf("expected ranger 50%% CD refund: before=%v after=%v", raCDBefore, ra.SkillCD)
	}
	if as.SkillCD > asCDBefore-shadowMarkCooldownRefund+1e-3 {
		t.Fatalf("expected assassin 2.0s CD refund: before=%v after=%v", asCDBefore, as.SkillCD)
	}
	var gotExecCombo bool
	for _, env := range sender.drain(1) {
		if ce := env.GetComboEvent(); ce != nil && ce.Kind == knight.ComboEventKind_COMBO_EXECUTION_CHAIN {
			gotExecCombo = true
		}
	}
	if !gotExecCombo {
		t.Fatal("expected COMBO_EXECUTION_CHAIN broadcast")
	}

	// 击杀该目标绝不重复炸出第二圈暗影飞镖
	room.projectiles = nil
	room.damageEnemy(ra.EntityID, ra.UID, target, target.HP, target.Pos)
	if len(room.projectiles) != 0 {
		t.Fatalf("cleared shadow mark must not re-fire darts on later death, got %d", len(room.projectiles))
	}
}

func TestD1MeleeFieldCompatibility(t *testing.T) {
	room, sender := newD1Room(t, []event.PlayerLoadout{
		{UID: 1, CharacterID: CharacterConfigKnight, WeaponID: WeaponConfigIronSword, CharacterLevel: 1},
		{UID: 2, CharacterID: CharacterConfigPaladin, WeaponID: WeaponConfigKnightLance, CharacterLevel: 1},
	}, 6, 1, 1)
	k, pa := room.byUID[1], room.byUID[2]
	k.Pos = Vec2{X: 10, Y: 10}
	k.Facing = 0

	// 1. 仅靠近烈焰战旗（<=2.2u）：发射 5.5u 火焰剑气（含 AOE）、战旗 +1 充能、MeleeEvent.EnhanceFlags=FLAME
	room.triggerPlayerSkill(k, &knight.InputCmd{Seq: 1})
	banner := room.fields[0]
	k.Pos = Vec2{X: banner.Pos.X - 1.5, Y: banner.Pos.Y}
	room.projectiles = nil
	sender.drain(1)
	room.tryFireWeapon(k)
	if len(room.projectiles) != 1 {
		t.Fatalf("expected 1 flame sword wave, got %d", len(room.projectiles))
	}
	flameWave := room.projectiles[0]
	if flameWave.EnhanceFlags != uint32(knight.ProjectileEnhanceFlag_ENHANCE_FLAG_FLAME) ||
		math.Abs(float64(flameWave.RemainingDist-meleeFlameWaveRange)) > 1e-3 ||
		flameWave.AOERadius < flameBannerMinAOERadius || banner.ChargeCount != 1 {
		t.Fatalf("unexpected flame wave: flags=%d range=%v aoe=%v bannerCharge=%d", flameWave.EnhanceFlags, flameWave.RemainingDist, flameWave.AOERadius, banner.ChargeCount)
	}
	var meleeEvt *knight.MeleeEvent
	for _, env := range sender.drain(1) {
		if me := env.GetMeleeEvent(); me != nil {
			meleeEvt = me
		}
	}
	if meleeEvt == nil || meleeEvt.EnhanceFlags != uint32(knight.ProjectileEnhanceFlag_ENHANCE_FLAG_FLAME) {
		t.Fatalf("unexpected MeleeEvent for flame wave: %+v", meleeEvt)
	}

	// 2. 靠近未蓄能光盾不发射剑气；满能（>=50%）光盾发射 6.5u 穿透 2 雷电剑气
	room.fields = nil
	pa.Pos = Vec2{X: 10, Y: 10}
	pa.Facing = 0
	room.triggerPlayerSkill(pa, &knight.InputCmd{Seq: 1})
	shield := room.fields[0]
	pa.Pos = Vec2{X: shield.Pos.X - 1.5, Y: shield.Pos.Y}
	room.projectiles = nil
	room.tryFireWeapon(pa)
	if len(room.projectiles) != 0 {
		t.Fatalf("uncharged non-sanctuary shield must not emit melee wave, got %d", len(room.projectiles))
	}

	shield.AbsorbedDamage = conversionShieldFullAbsorb // 满能
	pa.WeaponCD = 0
	sender.drain(2)
	room.tryFireWeapon(pa)
	if len(room.projectiles) != 1 {
		t.Fatalf("charged shield must emit 1 thunder wave, got %d", len(room.projectiles))
	}
	thunderWave := room.projectiles[0]
	if thunderWave.EnhanceFlags != uint32(knight.ProjectileEnhanceFlag_ENHANCE_FLAG_THUNDER) ||
		math.Abs(float64(thunderWave.RemainingDist-meleeThunderWaveRange)) > 1e-3 ||
		thunderWave.PierceLeft != 2 {
		t.Fatalf("unexpected thunder wave: flags=%d range=%v pierce=%d", thunderWave.EnhanceFlags, thunderWave.RemainingDist, thunderWave.PierceLeft)
	}

	// 3. 双满足（同时靠近战旗与满能光盾）：发射 1 道融合火雷剑气（6.5u + AOE + 穿透 2 + 双位掩码）
	k.SkillCD = 0
	k.Pos = Vec2{X: shield.Pos.X - 1.5, Y: shield.Pos.Y}
	room.triggerPlayerSkill(k, &knight.InputCmd{Seq: 2})
	room.fields[len(room.fields)-1].Pos = Vec2{X: shield.Pos.X, Y: shield.Pos.Y + 0.5}
	k.WeaponCD = 0
	room.projectiles = nil
	sender.drain(1)
	room.tryFireWeapon(k)
	if len(room.projectiles) != 1 {
		t.Fatalf("dual field proximity must emit exactly 1 fused wave, got %d", len(room.projectiles))
	}
	fused := room.projectiles[0]
	wantDual := uint32(knight.ProjectileEnhanceFlag_ENHANCE_FLAG_FLAME | knight.ProjectileEnhanceFlag_ENHANCE_FLAG_THUNDER)
	if fused.EnhanceFlags != wantDual || fused.PierceLeft != 2 || fused.AOERadius < flameBannerMinAOERadius || math.Abs(float64(fused.RemainingDist-meleeThunderWaveRange)) > 1e-3 {
		t.Fatalf("unexpected fused wave: flags=%d pierce=%d aoe=%v range=%v", fused.EnhanceFlags, fused.PierceLeft, fused.AOERadius, fused.RemainingDist)
	}
	var fusedEvt *knight.MeleeEvent
	for _, env := range sender.drain(1) {
		if me := env.GetMeleeEvent(); me != nil {
			fusedEvt = me
		}
	}
	if fusedEvt == nil || fusedEvt.EnhanceFlags != wantDual {
		t.Fatalf("expected fused MeleeEvent.EnhanceFlags=%d, got %+v", wantDual, fusedEvt)
	}
}

func TestD1SameClassOverlapAntiInflation(t *testing.T) {
	// 1. 双烈焰战旗（<=3.0u）：单发子弹不重复乘算 1.35x，但两面战旗共享充能推进
	room, _ := newD1Room(t, []event.PlayerLoadout{
		{UID: 1, CharacterID: CharacterConfigKnight, WeaponID: WeaponConfigPistol, CharacterLevel: 1},
		{UID: 2, CharacterID: CharacterConfigKnight, WeaponID: WeaponConfigPistol, CharacterLevel: 1},
	}, 6, 1, 1)
	k1, k2 := room.byUID[1], room.byUID[2]
	k1.Pos, k1.Facing = Vec2{X: 10, Y: 10}, 0
	k2.Pos, k2.Facing = Vec2{X: 11.5, Y: 10}, 0
	room.triggerPlayerSkill(k1, &knight.InputCmd{Seq: 1})
	room.triggerPlayerSkill(k2, &knight.InputCmd{Seq: 1})
	b1, b2 := room.fields[0], room.fields[1]
	proj := &ProjectileEntity{EntityID: room.allocEntityID(), OwnerID: k1.EntityID, OwnerUID: k1.UID, FromPlayer: true, Damage: 20, Radius: 0.15, PierceLeft: 1}
	room.onProjectilePassFields(proj, Vec2{X: b1.Pos.X - 0.5, Y: 10}, Vec2{X: b2.Pos.X + 0.5, Y: 10}, 0)
	if proj.Damage != 27 { // 20 * 1.35 = 27，绝不是 20 * 1.35 * 1.35 = 36
		t.Fatalf("double flame banner must not multiply damage twice: got %d, want 27", proj.Damage)
	}
	if b1.ChargeCount != 1 || b2.ChargeCount != 1 {
		t.Fatalf("overlapping flame banners must share charge: b1=%d b2=%d", b1.ChargeCount, b2.ChargeCount)
	}

	// 2. 双奥术棱镜：单发子弹绝不二次增伤或二次分裂
	prismRoom, _ := newD1Room(t, []event.PlayerLoadout{
		{UID: 1, CharacterID: CharacterConfigMage, WeaponID: WeaponConfigPistol, CharacterLevel: 1},
		{UID: 2, CharacterID: CharacterConfigMage, WeaponID: WeaponConfigPistol, CharacterLevel: 1},
	}, 6, 1, 1)
	m1, m2 := prismRoom.byUID[1], prismRoom.byUID[2]
	m1.Pos, m1.Facing = Vec2{X: 8, Y: 10}, 0
	m2.Pos, m2.Facing = Vec2{X: 11, Y: 10}, 0
	prismRoom.triggerPlayerSkill(m1, &knight.InputCmd{Seq: 1})
	prismRoom.triggerPlayerSkill(m2, &knight.InputCmd{Seq: 1})
	p1Field, p2Field := prismRoom.fields[0], prismRoom.fields[1]
	pShot := &ProjectileEntity{EntityID: prismRoom.allocEntityID(), OwnerID: m1.EntityID, OwnerUID: m1.UID, FromPlayer: true, Damage: 20, Radius: 0.15, Speed: 20, Vel: Vec2{X: 20}, PierceLeft: 1}
	_, splits1 := prismRoom.onProjectilePassFields(pShot, Vec2{X: p1Field.Pos.X - 0.5, Y: 10}, Vec2{X: p1Field.Pos.X + 0.5, Y: 10}, 0)
	_, splits2 := prismRoom.onProjectilePassFields(pShot, Vec2{X: p2Field.Pos.X - 0.5, Y: 10}, Vec2{X: p2Field.Pos.X + 0.5, Y: 10}, len(splits1))
	if len(splits1) != 1 || len(splits2) != 0 || pShot.Damage != 23 {
		t.Fatalf("double arcane prism must not double-buff or re-split: splits=(%d,%d) dmg=%d", len(splits1), len(splits2), pShot.Damage)
	}

	// 3. 双转换光盾（<=3.0u）：挡弹共享充能（不重复产能量球），友弹穿双盾绝不重复增伤/叠穿透
	shieldRoom, _ := newD1Room(t, []event.PlayerLoadout{
		{UID: 1, CharacterID: CharacterConfigPaladin, WeaponID: WeaponConfigPistol, CharacterLevel: 1},
		{UID: 2, CharacterID: CharacterConfigPaladin, WeaponID: WeaponConfigPistol, CharacterLevel: 1},
	}, 6, 1, 1)
	pa1, pa2 := shieldRoom.byUID[1], shieldRoom.byUID[2]
	pa1.Pos, pa1.Facing = Vec2{X: 10, Y: 10}, 0
	pa2.Pos, pa2.Facing = Vec2{X: 11.5, Y: 10}, 0
	shieldRoom.triggerPlayerSkill(pa1, &knight.InputCmd{Seq: 1})
	shieldRoom.triggerPlayerSkill(pa2, &knight.InputCmd{Seq: 1})
	s1, s2 := shieldRoom.fields[0], shieldRoom.fields[1]
	shieldRoom.pickups = nil
	enemyShot := &ProjectileEntity{EntityID: shieldRoom.allocEntityID(), FromPlayer: false, Vel: Vec2{X: -12, Y: 0}, Damage: 40, Radius: 0.15}
	shieldRoom.onProjectilePassFields(enemyShot, Vec2{X: s1.Pos.X + 0.4, Y: 10}, Vec2{X: s1.Pos.X - 0.4, Y: 10}, 0)
	if s1.AbsorbedDamage != 40 || s2.AbsorbedDamage != 40 || len(shieldRoom.pickups) != 2 {
		t.Fatalf("overlapping shields must share charge without duplicating orbs: s1=%d s2=%d orbs=%d", s1.AbsorbedDamage, s2.AbsorbedDamage, len(shieldRoom.pickups))
	}
	allyShot := &ProjectileEntity{EntityID: shieldRoom.allocEntityID(), OwnerID: pa1.EntityID, OwnerUID: pa1.UID, FromPlayer: true, Damage: 20, Radius: 0.15, PierceLeft: 1}
	shieldRoom.onProjectilePassFields(allyShot, Vec2{X: s1.Pos.X - 0.5, Y: 10}, Vec2{X: s2.Pos.X + 0.5, Y: 10}, 0)
	if allyShot.Damage != 25 || allyShot.PierceLeft != 2 {
		t.Fatalf("double conversion shield must not stack thunder buff: dmg=%d pierce=%d", allyShot.Damage, allyShot.PierceLeft)
	}

	// 4. 双重叠共鸣圣光阵：每脉冲对同一玩家去重只奶/回蓝 1 次，且合并计算覆盖范围内的去重存活队友数作为共享 Tier
	auraRoom, _ := newD1Room(t, []event.PlayerLoadout{
		{UID: 1, CharacterID: CharacterConfigPriest, WeaponID: WeaponConfigPistol, CharacterLevel: 1},
		{UID: 2, CharacterID: CharacterConfigPriest, WeaponID: WeaponConfigPistol, CharacterLevel: 1},
		{UID: 3, CharacterID: CharacterConfigKnight, WeaponID: WeaponConfigPistol, CharacterLevel: 1},
	}, 6, 1, 1)
	pr1, pr2, kn := auraRoom.byUID[1], auraRoom.byUID[2], auraRoom.byUID[3]
	// 阵 1 中心 (10,10) 半径 3.4；阵 2 中心 (15,10) 半径 3.4（圆心距 5.0 <= 6.8 重叠）
	// pr1 在 (8,10) 仅在阵 1；kn 在 (12.5,10) 同时在两阵重叠区；pr2 在 (17,10) 仅在阵 2 → 去重总计 3 人 → 两阵共享 Tier=3！
	pr1.Pos = Vec2{X: 10, Y: 10}
	pr2.Pos = Vec2{X: 15, Y: 10}
	auraRoom.triggerPlayerSkill(pr1, &knight.InputCmd{Seq: 1})
	auraRoom.triggerPlayerSkill(pr2, &knight.InputCmd{Seq: 1})
	pr1.Pos = Vec2{X: 8, Y: 10}
	kn.Pos = Vec2{X: 12.5, Y: 10}
	pr2.Pos = Vec2{X: 17, Y: 10}

	kn.HP, kn.Shield, kn.Energy = 30, 0, 50
	auraRoom.tickFields(1.05)

	a1, a2 := auraRoom.fields[0], auraRoom.fields[1]
	if a1.Tier != 3 || a2.Tier != 3 {
		t.Fatalf("overlapping resonance auras must share deduplicated ally count Tier=3, got a1=%d a2=%d", a1.Tier, a2.Tier)
	}
	auraCfg := mustSkillConfig(SkillConfigResonanceAura)
	if kn.HP != 30+auraCfg.HealHP || kn.Shield != auraCfg.HealShield || kn.Energy != 50+resonanceAuraTier2Energy {
		t.Fatalf("player in overlapping auras must be healed/energized only ONCE per pulse: hp=%d(want %d) shield=%d(want %d) energy=%d(want %d)",
			kn.HP, 30+auraCfg.HealHP, kn.Shield, auraCfg.HealShield, kn.Energy, 50+resonanceAuraTier2Energy)
	}
}

func TestD1P1_1_EarlyExitOnPhaseClosedSameTick(t *testing.T) {
	// 1. 敌方子弹在 tickProjectiles 内击杀最后一名站立玩家触发团灭后，同 Tick 立即早退：
	//    后续子弹、即将到期引爆的火奥棱镜以及 tickEnemies 均不再继续执行，且 finishMatch 后零残余事件广播。
	var finishedA bool
	var postFinishCountA int
	senderA := newFakeSender()
	roomA, _ := newRoomOnMap(roomConfig{
		roomID:             701,
		seed:               20260421,
		playerUIDs:         []uint64{1},
		playerLoadouts:     []event.PlayerLoadout{{UID: 1, CharacterID: CharacterConfigMage, WeaponID: WeaponConfigPistol, CharacterLevel: 1}},
		loadedTimeoutTicks: 90,
		snapshotEveryTicks: 1,
		moveSpeed:          DefaultMoveSpeed,
		playerRadius:       DefaultPlayerRadius,
		playerHP:           DefaultPlayerHP,
		uidSender:          senderA,
		onMatchFinish: func(rep MatchFinishReport) {
			finishedA = true
			// 清空结算瞬间及之前已发出的包，后续若仍有任何广播则必定是违例残余包。
			senderA.drain(1)
		},
	}, 6)
	roomA.handleRoomLoaded(1, 6)
	pA := roomA.byUID[1]
	pA.Pos = Vec2{X: 10, Y: 10}
	pA.Shield = 0
	pA.HP = 10
	pA.InvulnTimer = 0

	// 放置一具即将到期引爆的火奥棱镜（若 tickFields 未早退会触发 triggerPrismNova + COMBO_FLAME_PRISM_STORM + EntityDespawn）
	prism := roomA.spawnField(&FieldEntity{
		Kind:         knight.FieldKind_FIELD_ARCANE_PRISM,
		OwnerID:      pA.EntityID,
		OwnerUID:     pA.UID,
		Pos:          Vec2{X: 16, Y: 10},
		Radius:       arcanePrismRadius,
		Duration:     0.01,
		MaxDuration:  8.0,
		FlameInfused: true,
		StoredDamage: 100,
	})
	// 放置一个敌怪与一颗排在致死敌弹之后的友方子弹（若 tickProjectiles 未早退会命中该敌怪）
	bystanderEnemy := roomA.spawnEnemy(EnemySpawnSpec{Pos: Vec2{X: 20, Y: 10}, ConfigID: EnemyConfigElite})
	bystanderEnemy.HP, bystanderEnemy.MaxHP = 500, 500
	bystanderEnemy.AttackTimer = 10

	// 子弹 1：敌弹本 Tick 必杀玩家；子弹 2：射程到期敌弹；子弹 3：本 Tick 命中 bystanderEnemy 的友弹
	lethalProj := &ProjectileEntity{
		EntityID:      roomA.allocEntityID(),
		OwnerID:       bystanderEnemy.EntityID,
		FromPlayer:    false,
		ConfigID:      ProjConfigEnemy,
		Pos:           Vec2{X: pA.Pos.X + 0.1, Y: pA.Pos.Y},
		Vel:           Vec2{X: -3, Y: 0},
		Damage:        25,
		Radius:        0.3,
		RemainingDist: 5,
		PierceLeft:    1,
	}
	expiringProj := &ProjectileEntity{
		EntityID:      roomA.allocEntityID(),
		OwnerID:       bystanderEnemy.EntityID,
		FromPlayer:    false,
		ConfigID:      ProjConfigEnemy,
		Pos:           Vec2{X: 14, Y: 14},
		Vel:           Vec2{X: 10, Y: 0},
		Damage:        5,
		Radius:        0.2,
		RemainingDist: 0.05,
		PierceLeft:    1,
	}
	trailingFriendly := &ProjectileEntity{
		EntityID:      roomA.allocEntityID(),
		OwnerID:       pA.EntityID,
		OwnerUID:      pA.UID,
		FromPlayer:    true,
		ConfigID:      ProjConfigPistol,
		Pos:           Vec2{X: bystanderEnemy.Pos.X - 0.1, Y: bystanderEnemy.Pos.Y},
		Vel:           Vec2{X: 3, Y: 0},
		Damage:        40,
		Radius:        0.3,
		RemainingDist: 5,
		PierceLeft:    1,
	}
	roomA.projectiles = []*ProjectileEntity{lethalProj, expiringProj, trailingFriendly}
	senderA.drain(1)

	roomA.Tick(time.Second / 30)
	if !finishedA || roomA.phase != phaseClosed {
		t.Fatalf("expected defeat finish and phaseClosed: finished=%v phase=%v", finishedA, roomA.phase)
	}
	postEnvsA := senderA.drain(1)
	postFinishCountA = len(postEnvsA)
	if postFinishCountA != 0 {
		t.Fatalf("expected 0 residual events after defeat in tickProjectiles, got %d", postFinishCountA)
	}
	if bystanderEnemy.HP != 500 {
		t.Fatalf("trailing projectile after defeat must not damage enemy: hp=%d want 500", bystanderEnemy.HP)
	}
	if prism.DelayedActionDone {
		t.Fatal("tickFields must not run after defeat to detonate expiring prism")
	}

	// 2. 敌怪在 tickEnemies 内击杀最后一名站立玩家后，后续敌怪不再继续攻击/发弹或广播残余事件
	var finishedB bool
	senderB := newFakeSender()
	roomB, _ := newRoomOnMap(roomConfig{
		roomID:             702,
		seed:               20260422,
		playerUIDs:         []uint64{1},
		loadedTimeoutTicks: 90,
		snapshotEveryTicks: 1,
		moveSpeed:          DefaultMoveSpeed,
		playerRadius:       DefaultPlayerRadius,
		playerHP:           DefaultPlayerHP,
		uidSender:          senderB,
		onMatchFinish: func(rep MatchFinishReport) {
			finishedB = true
			senderB.drain(1)
		},
	}, 6)
	roomB.handleRoomLoaded(1, 6)
	pB := roomB.byUID[1]
	pB.Pos = Vec2{X: 10, Y: 10}
	pB.Shield = 0
	pB.HP = 5
	pB.InvulnTimer = 0

	// 敌怪 1：自爆怪已完成 0.6s 膨胀前摇、本 tick 立即自爆致死；敌怪 2：炮台处于攻击就绪态，若未早退会发射扇形弹幕
	kami := roomB.spawnEnemy(EnemySpawnSpec{Pos: Vec2{X: pB.Pos.X + 0.3, Y: pB.Pos.Y}, ConfigID: EnemyConfigKamikaze})
	kami.AttackTimer = 0
	kami.TelegraphKind = knight.TelegraphKind_TELEGRAPH_KAMIKAZE_CIRCLE
	kami.TelegraphTimer = 0.01
	turret := roomB.spawnEnemy(EnemySpawnSpec{Pos: Vec2{X: pB.Pos.X + 4.0, Y: pB.Pos.Y}, ConfigID: EnemyConfigTurret})
	turret.AttackTimer = 0
	senderB.drain(1)

	roomB.Tick(time.Second / 30)
	if !finishedB || roomB.phase != phaseClosed {
		t.Fatalf("expected defeat finish in tickEnemies: finished=%v phase=%v", finishedB, roomB.phase)
	}
	if residual := senderB.drain(1); len(residual) != 0 {
		t.Fatalf("expected 0 residual events after defeat in tickEnemies, got %d", len(residual))
	}
	if len(roomB.projectiles) != 0 {
		t.Fatalf("subsequent turret enemy must not fire after defeat, got %d projectiles", len(roomB.projectiles))
	}
}

func TestD1P1_2_FlamePrismComboThrottleAndNoDoubleBroadcastOnNova(t *testing.T) {
	room, sender := newD1Room(t, []event.PlayerLoadout{
		{UID: 1, CharacterID: CharacterConfigKnight, WeaponID: WeaponConfigShotgun, CharacterLevel: 1},
		{UID: 2, CharacterID: CharacterConfigMage, WeaponID: WeaponConfigPistol, CharacterLevel: 1},
	}, 6, 1, 1)
	k, m := room.byUID[1], room.byUID[2]
	k.Pos, k.Facing = Vec2{X: 8, Y: 10}, 0
	m.Pos, m.Facing = Vec2{X: 11, Y: 10}, 0
	room.triggerPlayerSkill(k, &knight.InputCmd{Seq: 1})
	room.triggerPlayerSkill(m, &knight.InputCmd{Seq: 1})
	prism := room.fields[1]

	countFlamePrismCombos := func(envs []*knight.Envelope) (refractCount, novaCount int) {
		cfg := mustSkillConfig(SkillConfigArcanePrism)
		for _, env := range envs {
			if ce := env.GetComboEvent(); ce != nil && ce.Kind == knight.ComboEventKind_COMBO_FLAME_PRISM_STORM {
				if ce.Radius > cfg.AOERadius {
					novaCount++
				} else {
					refractCount++
				}
			}
		}
		return
	}

	// 1. 霰弹 5 弹同 Tick 穿棱镜（总充能 < 200）：仅首次点燃发 1 次折射 ComboEvent，其余 4 发被 0.5s 节流
	sender.drain(1)
	for i := 0; i < 5; i++ {
		p := &ProjectileEntity{
			EntityID:     room.allocEntityID(),
			OwnerID:      k.EntityID,
			OwnerUID:     k.UID,
			FromPlayer:   true,
			ConfigID:     ProjConfigShotgun,
			Pos:          Vec2{X: prism.Pos.X - 0.5, Y: prism.Pos.Y},
			Vel:          Vec2{X: 20, Y: 0},
			Speed:        20,
			Damage:       10,
			Radius:       0.15,
			RemainingDist: 10,
			PierceLeft:   1,
			EnhanceFlags: uint32(knight.ProjectileEnhanceFlag_ENHANCE_FLAG_FLAME),
		}
		room.onProjectilePassFields(p, Vec2{X: prism.Pos.X - 0.5, Y: prism.Pos.Y}, Vec2{X: prism.Pos.X + 0.5, Y: prism.Pos.Y}, 0)
	}
	refract1, nova1 := countFlamePrismCombos(sender.drain(1))
	if refract1 != 1 || nova1 != 0 {
		t.Fatalf("5 flame pellets in same tick must emit exactly 1 refraction ComboEvent, got refract=%d nova=%d", refract1, nova1)
	}
	if prism.ComboThrottleTimer <= 0 {
		t.Fatalf("expected ComboThrottleTimer set after refraction broadcast, got %v", prism.ComboThrottleTimer)
	}

	// 推进 0.3s（未满 0.5s 节流窗）：再射 1 发火焰弹仍被节流
	room.tickFields(0.3)
	sender.drain(1)
	pThrottled := &ProjectileEntity{
		EntityID: room.allocEntityID(), OwnerID: k.EntityID, OwnerUID: k.UID, FromPlayer: true,
		ConfigID: ProjConfigPistol, Speed: 20, Vel: Vec2{X: 20}, Damage: 10, Radius: 0.15, RemainingDist: 10, PierceLeft: 1,
		EnhanceFlags: uint32(knight.ProjectileEnhanceFlag_ENHANCE_FLAG_FLAME),
	}
	room.onProjectilePassFields(pThrottled, Vec2{X: prism.Pos.X - 0.5, Y: prism.Pos.Y}, Vec2{X: prism.Pos.X + 0.5, Y: prism.Pos.Y}, 0)
	if r2, n2 := countFlamePrismCombos(sender.drain(1)); r2 != 0 || n2 != 0 {
		t.Fatalf("expected 0 ComboEvent within 0.5s throttle window, got refract=%d nova=%d", r2, n2)
	}

	// 再推进 0.25s（累计 0.55s > 0.5s）：节流解除，再次折射广播 1 次
	room.tickFields(0.25)
	sender.drain(1)
	pAfterThrottle := &ProjectileEntity{
		EntityID: room.allocEntityID(), OwnerID: k.EntityID, OwnerUID: k.UID, FromPlayer: true,
		ConfigID: ProjConfigPistol, Speed: 20, Vel: Vec2{X: 20}, Damage: 10, Radius: 0.15, RemainingDist: 10, PierceLeft: 1,
		EnhanceFlags: uint32(knight.ProjectileEnhanceFlag_ENHANCE_FLAG_FLAME),
	}
	room.onProjectilePassFields(pAfterThrottle, Vec2{X: prism.Pos.X - 0.5, Y: prism.Pos.Y}, Vec2{X: prism.Pos.X + 0.5, Y: prism.Pos.Y}, 0)
	if r3, n3 := countFlamePrismCombos(sender.drain(1)); r3 != 1 || n3 != 0 {
		t.Fatalf("expected 1 ComboEvent after 0.5s throttle window expires, got refract=%d nova=%d", r3, n3)
	}

	// 2. 满能触发火奥超新星的同一发火焰弹（即使处于未点燃或节流已归零状态），跳过折射广播，统一由 triggerPrismNova 发 1 次超新星事件
	m.SkillCD = 0
	room.triggerPlayerSkill(m, &knight.InputCmd{Seq: 2})
	var freshPrism *FieldEntity
	for _, f := range room.fields {
		if f.Kind == knight.FieldKind_FIELD_ARCANE_PRISM {
			freshPrism = f
		}
	}
	freshPrism.StoredDamage = arcanePrismNovaChargeGoal - 20
	freshPrism.FlameInfused = false
	freshPrism.ComboThrottleTimer = 0
	sender.drain(1)

	novaShot := &ProjectileEntity{
		EntityID: room.allocEntityID(), OwnerID: k.EntityID, OwnerUID: k.UID, FromPlayer: true,
		ConfigID: ProjConfigPistol, Speed: 20, Vel: Vec2{X: 20}, Damage: 20, Radius: 0.15, RemainingDist: 10, PierceLeft: 1,
		EnhanceFlags: uint32(knight.ProjectileEnhanceFlag_ENHANCE_FLAG_FLAME),
	}
	room.onProjectilePassFields(novaShot, Vec2{X: freshPrism.Pos.X - 0.5, Y: freshPrism.Pos.Y}, Vec2{X: freshPrism.Pos.X + 0.5, Y: freshPrism.Pos.Y}, 0)
	refractNova, novaOnly := countFlamePrismCombos(sender.drain(1))
	if refractNova != 0 || novaOnly != 1 || !freshPrism.DelayedActionDone {
		t.Fatalf("nova-triggering flame shot must emit ONLY 1 supernova ComboEvent (no refraction duplicate): refract=%d nova=%d done=%v",
			refractNova, novaOnly, freshPrism.DelayedActionDone)
	}
}

func TestD1P1_3_BurnDoTDoesNotStackBeaconAndExecutionChainNoDoubleShadowMult(t *testing.T) {
	room, _ := newD1Room(t, []event.PlayerLoadout{
		{UID: 1, CharacterID: CharacterConfigRanger, WeaponID: WeaponConfigPistol, CharacterLevel: 1},
		{UID: 2, CharacterID: CharacterConfigMage, WeaponID: WeaponConfigPistol, CharacterLevel: 1},
		{UID: 3, CharacterID: CharacterConfigAssassin, WeaponID: WeaponConfigPistol, CharacterLevel: 1},
	}, 6, 1, 1)
	ra, ma, as := room.byUID[1], room.byUID[2], room.byUID[3]

	// 1. 灼烧 DoT 不叠加游侠弱点信标层数，但正常累计伤害、击杀归属并触发暗影裂痕死亡爆发
	dummy := room.spawnEnemy(EnemySpawnSpec{Pos: Vec2{X: 12, Y: 10}, ConfigID: EnemyConfigElite})
	dummy.HP, dummy.MaxHP = 1000, 1000
	dummy.BeaconTimer = 6.0
	dummy.BeaconOwnerID = ra.EntityID
	dummy.BeaconOwnerUID = ra.UID
	dummy.BeaconHits = 0
	room.applyEnemyBurn(dummy, ma.EntityID, ma.UID, 3.0, 12)

	for i := 0; i < 80; i++ { // ~2.67s -> 5 跳灼烧（共 60 伤）
		room.tickEnemyBurn(dummy, float32((time.Second / 30).Seconds()))
	}
	if dummy.BeaconHits != 0 {
		t.Fatalf("burn DoT must NOT increment BeaconHits, got %d", dummy.BeaconHits)
	}
	if ma.DamageDealt != 60 || dummy.HP != 940 {
		t.Fatalf("burn DoT must still deal damage & credit mage: dmgDealt=%d enemyHP=%d", ma.DamageDealt, dummy.HP)
	}

	// 灼烧 DoT 击杀带弱点信标(4层)+暗影裂痕的残血怪：不触发信标引爆，但击杀归属法师且触发暗影裂痕 6 飞镖+刺客减 CD
	victim := room.spawnEnemy(EnemySpawnSpec{Pos: Vec2{X: 16, Y: 10}, ConfigID: EnemyConfigMelee})
	victim.HP, victim.MaxHP = 20, 20
	victim.BeaconTimer = 5.0
	victim.BeaconOwnerID = ra.EntityID
	victim.BeaconOwnerUID = ra.UID
	victim.BeaconHits = 4
	victim.ShadowMarkTimer = 4.0
	victim.ShadowMarkOwnerID = as.EntityID
	victim.ShadowMarkOwnerUID = as.UID
	as.SkillCD = 5.0
	ra.SkillCD = 5.0
	room.projectiles = nil
	room.applyEnemyBurn(victim, ma.EntityID, ma.UID, 3.0, 12)
	for i := 0; i < 40 && victim.Alive; i++ {
		room.tickEnemyBurn(victim, float32((time.Second / 30).Seconds()))
	}
	if victim.Alive {
		t.Fatal("expected burn DoT to kill low-HP victim")
	}
	if ma.Kills != 1 {
		t.Fatalf("expected burn kill credited to mage, got kills=%d", ma.Kills)
	}
	if victim.BeaconHits != 4 || ra.SkillCD != 5.0 {
		t.Fatalf("burn kill must NOT trigger weakness beacon detonation: hits=%d raCD=%v", victim.BeaconHits, ra.SkillCD)
	}
	if len(room.projectiles) != shadowMarkDeathDartCount || math.Abs(float64(as.SkillCD-3.0)) > 1e-4 {
		t.Fatalf("burn kill must still trigger shadow mark death darts & CD refund: darts=%d asCD=%v", len(room.projectiles), as.SkillCD)
	}

	// 2. 处决连锁 AOE 破甲 1.20x 仅补算给主目标；波及到的其他带暗影裂痕敌人自然只吃 1 次 1.20x（绝不 1.44x），无标记怪吃 1.0x
	room.enemies = nil
	room.projectiles = nil
	primary := room.spawnEnemy(EnemySpawnSpec{Pos: Vec2{X: 12, Y: 10}, ConfigID: EnemyConfigElite})
	nearbyShadow := room.spawnEnemy(EnemySpawnSpec{Pos: Vec2{X: 13.5, Y: 10}, ConfigID: EnemyConfigElite})
	nearbyPlain := room.spawnEnemy(EnemySpawnSpec{Pos: Vec2{X: 10.5, Y: 10}, ConfigID: EnemyConfigElite})
	for _, e := range []*EnemyEntity{primary, nearbyShadow, nearbyPlain} {
		e.HP, e.MaxHP = 1000, 1000
	}
	primary.BeaconTimer = 6.0
	primary.BeaconOwnerID = ra.EntityID
	primary.BeaconOwnerUID = ra.UID
	primary.BeaconHits = 4
	primary.ShadowMarkTimer = 4.0
	primary.ShadowMarkOwnerID = as.EntityID
	primary.ShadowMarkOwnerUID = as.UID
	nearbyShadow.ShadowMarkTimer = 4.0
	nearbyShadow.ShadowMarkOwnerID = as.EntityID
	nearbyShadow.ShadowMarkOwnerUID = as.UID

	beaconBaseDmg := mustSkillConfig(SkillConfigWeaknessBeacon).BaseDamage // 55
	wantShadowAOE := ScaleDamage(beaconBaseDmg, shadowMarkDamageMult)      // 66 (1.20x, NOT 79 = 1.44x)

	room.damageEnemy(ra.EntityID, ra.UID, primary, 10, primary.Pos)
	if gotPrimary := 1000 - primary.HP; gotPrimary != ScaleDamage(10, shadowMarkDamageMult)+wantShadowAOE {
		t.Fatalf("primary dmg = %d, want %d", gotPrimary, ScaleDamage(10, shadowMarkDamageMult)+wantShadowAOE)
	}
	if gotNearbyShadow := 1000 - nearbyShadow.HP; gotNearbyShadow != wantShadowAOE {
		t.Fatalf("nearby shadow-marked enemy must take 1.20x (%d), NOT 1.44x: got %d", wantShadowAOE, gotNearbyShadow)
	}
	if gotNearbyPlain := 1000 - nearbyPlain.HP; gotNearbyPlain != beaconBaseDmg {
		t.Fatalf("nearby unmarked enemy must take 1.0x (%d): got %d", beaconBaseDmg, gotNearbyPlain)
	}
}

func TestD1P1_4_TransitionRevivesDownedAndResonanceAuraExcludesDowned(t *testing.T) {
	// 1. 门开后残留敌弹击倒 P2，切入 0 怪安全房与跨小关均自动拉起倒地态（已彻底阵亡者不复活）
	room, _ := newD1Room(t, []event.PlayerLoadout{
		{UID: 1, CharacterID: CharacterConfigKnight, WeaponID: WeaponConfigPistol, CharacterLevel: 1},
		{UID: 2, CharacterID: CharacterConfigMage, WeaponID: WeaponConfigPistol, CharacterLevel: 1},
		{UID: 3, CharacterID: CharacterConfigRanger, WeaponID: WeaponConfigPistol, CharacterLevel: 1},
	}, 2, 1, 1)
	safeNode := linkNeighbor(room, DoorEast, 6)
	p1, p2, p3 := room.byUID[1], room.byUID[2], room.byUID[3]
	clearAllRoomWaves(room, p1)
	if !room.doorOpen {
		t.Fatal("expected door open after clearing waves")
	}

	// 模拟门开后残留弹击倒 P2，同时 P3 已经流血彻底阵亡 (!Alive)
	p2.Shield = 0
	room.damagePlayer(999, p2, p2.HP, p2.Pos)
	p3.Alive = false
	p3.Downed = false
	p3.HP = 0
	if !p2.Downed || !p2.Alive {
		t.Fatalf("expected p2 downed before transition: %+v", p2)
	}

	// 切入 0 怪安全房：P2 必须被兜底拉起，P3 维持阵亡
	room.transitionToGridNode(safeNode.NodeID, DoorEast)
	room.handleRoomLoadedWithSeq(1, 6, room.transitionSeq)
	room.handleRoomLoadedWithSeq(2, 6, room.transitionSeq)
	room.handleRoomLoadedWithSeq(3, 6, room.transitionSeq)
	if p2.Downed || !p2.Alive || p2.HP <= 0 || p2.Shield != p2.MaxShield {
		t.Fatalf("transitionToGridNode must revive downed player: downed=%v alive=%v hp=%d shield=%d", p2.Downed, p2.Alive, p2.HP, p2.Shield)
	}
	if p3.Alive || p3.Downed {
		t.Fatalf("already-dead player must stay dead after transition: alive=%v downed=%v", p3.Alive, p3.Downed)
	}
	// 在 0 怪安全房推进 20 秒，确认 P2 不会继续流血致死
	for i := 0; i < 600; i++ {
		room.Tick(time.Second / 30)
	}
	if !p2.Alive || p2.Downed {
		t.Fatalf("revived player must stay healthy in safe room: alive=%v downed=%v", p2.Alive, p2.Downed)
	}

	// 跨小关（advanceToNextMinorStage）同样兜底拉起倒地玩家
	p2.InvulnTimer = 0
	p2.Shield = 0
	room.damagePlayer(999, p2, p2.HP, p2.Pos)
	if !p2.Downed {
		t.Fatal("expected p2 downed before minor stage advance")
	}
	room.advanceToNextMinorStage()
	if p2.Downed || !p2.Alive || p2.HP <= 0 || p2.Shield != p2.MaxShield {
		t.Fatalf("advanceToNextMinorStage must revive downed player: downed=%v alive=%v hp=%d shield=%d", p2.Downed, p2.Alive, p2.HP, p2.Shield)
	}

	// 2. 共鸣圣光阵人数口径统一排除倒地玩家（countAliveAlliesInRadius 与 refreshResonanceAuraTiers）
	auraRoom, _ := newD1Room(t, []event.PlayerLoadout{
		{UID: 1, CharacterID: CharacterConfigPriest, WeaponID: WeaponConfigPistol, CharacterLevel: 1},
		{UID: 2, CharacterID: CharacterConfigKnight, WeaponID: WeaponConfigPistol, CharacterLevel: 1},
		{UID: 3, CharacterID: CharacterConfigRanger, WeaponID: WeaponConfigPistol, CharacterLevel: 1},
	}, 6, 1, 1)
	pr, kn, ra := auraRoom.byUID[1], auraRoom.byUID[2], auraRoom.byUID[3]
	pr.Pos = Vec2{X: 12, Y: 10}
	kn.Pos = Vec2{X: 12.5, Y: 10}
	ra.Pos = Vec2{X: 13.0, Y: 10}
	auraRoom.triggerPlayerSkill(pr, &knight.InputCmd{Seq: 1})
	aura := auraRoom.fields[0]
	if got := auraRoom.countAliveAlliesInRadius(aura.Pos, aura.Radius); got != 3 || aura.Tier != 3 {
		t.Fatalf("all 3 standing allies should yield count=3 tier=3, got count=%d tier=%d", got, aura.Tier)
	}

	kn.Shield = 0
	auraRoom.damagePlayer(999, kn, kn.HP, kn.Pos)
	auraRoom.refreshResonanceAuraTiers()
	if got := auraRoom.countAliveAlliesInRadius(aura.Pos, aura.Radius); got != 2 || aura.Tier != 2 {
		t.Fatalf("downed ally must be excluded from aura count & tier: got count=%d tier=%d, want 2/2", got, aura.Tier)
	}

	ra.Shield = 0
	auraRoom.damagePlayer(999, ra, ra.HP, ra.Pos)
	auraRoom.refreshResonanceAuraTiers()
	if got := auraRoom.countAliveAlliesInRadius(aura.Pos, aura.Radius); got != 1 || aura.Tier != 1 {
		t.Fatalf("two downed allies must leave only standing priest: got count=%d tier=%d, want 1/1", got, aura.Tier)
	}
}

func TestD1P1_5_OverlappingFlameBannersSingleShockwaveAntiInflation(t *testing.T) {
	room, sender := newD1Room(t, []event.PlayerLoadout{
		{UID: 1, CharacterID: CharacterConfigKnight, WeaponID: WeaponConfigPistol, CharacterLevel: 1},
		{UID: 2, CharacterID: CharacterConfigKnight, WeaponID: WeaponConfigPistol, CharacterLevel: 1},
	}, 6, 1, 1)
	k1, k2 := room.byUID[1], room.byUID[2]
	k1.Pos, k1.Facing = Vec2{X: 10, Y: 10}, 0
	k2.Pos, k2.Facing = Vec2{X: 11.5, Y: 10}, 0
	room.triggerPlayerSkill(k1, &knight.InputCmd{Seq: 1})
	room.triggerPlayerSkill(k2, &knight.InputCmd{Seq: 1})
	b1, b2 := room.fields[0], room.fields[1]
	cfg := mustSkillConfig(SkillConfigFlameBanner)

	// 敌人 1 在单旗冲击波半径内；敌人 2 在 (1.0x, 1.15x) 扩圈区间内
	innerEnemy := room.spawnEnemy(EnemySpawnSpec{Pos: Vec2{X: b1.Pos.X + 1.0, Y: b1.Pos.Y}, ConfigID: EnemyConfigElite})
	outerEnemy := room.spawnEnemy(EnemySpawnSpec{Pos: Vec2{X: b1.Pos.X + cfg.AOERadius*1.08 + 0.5, Y: b1.Pos.Y}, ConfigID: EnemyConfigElite})
	// 精确将 outerEnemy 放到距 b1 为 cfg.AOERadius*1.08 处（考虑半径后超出 1.0x 但落在 1.15x 内）
	outerEnemy.Pos = Vec2{X: b1.Pos.X + cfg.AOERadius + outerEnemy.Radius + cfg.AOERadius*0.08, Y: b1.Pos.Y}
	innerEnemy.HP, innerEnemy.MaxHP = 1000, 1000
	outerEnemy.HP, outerEnemy.MaxHP = 1000, 1000

	// 前 4 发推进两面重叠战旗共享充能，不触发冲击波
	for i := 0; i < int(flameBannerChargeGoal)-1; i++ {
		room.addFlameBannerCharge(b1, 1)
	}
	if b1.ChargeCount != 4 || b2.ChargeCount != 4 || innerEnemy.HP != 1000 {
		t.Fatalf("expected shared charge 4/4 without shockwave yet: b1=%d b2=%d hp=%d", b1.ChargeCount, b2.ChargeCount, innerEnemy.HP)
	}

	// 第 5 发：仅触发 1 次冲击波（绝不是 2 次），组内全部战旗 ChargeCount 统一清零，且范围小幅扩至 1.15x
	sender.drain(1)
	room.addFlameBannerCharge(b1, 1)
	if b1.ChargeCount != 0 || b2.ChargeCount != 0 {
		t.Fatalf("both overlapping banners must reset ChargeCount to 0: b1=%d b2=%d", b1.ChargeCount, b2.ChargeCount)
	}
	wantShockDmg := room.calcFieldDamage(k1.UID, cfg.BaseDamage)
	if got := 1000 - innerEnemy.HP; got != wantShockDmg {
		t.Fatalf("overlapping banners must trigger ONLY 1 shockwave (%d dmg), got %d", wantShockDmg, got)
	}
	if gotOuter := 1000 - outerEnemy.HP; gotOuter != wantShockDmg {
		t.Fatalf("overlapping banners 1.15x radius boost should hit outerEnemy once (%d dmg), got %d", wantShockDmg, gotOuter)
	}
	innerDmgEvents := 0
	for _, env := range sender.drain(1) {
		if de := env.GetDamageEvent(); de != nil && de.TargetId == innerEnemy.EntityID {
			innerDmgEvents++
		}
	}
	if innerDmgEvents != 1 {
		t.Fatalf("expected exactly 1 DamageEvent for innerEnemy, got %d", innerDmgEvents)
	}

	// 非对称预充能（b1=1, b2=4）：从 b1 充能 +1 使 b2 达 5，依然只触发 1 次冲击波并同时清零 b1 与 b2
	b1.ChargeCount = 1
	b2.ChargeCount = 4
	hpBefore := innerEnemy.HP
	room.addFlameBannerCharge(b1, 1)
	if b1.ChargeCount != 0 || b2.ChargeCount != 0 || hpBefore-innerEnemy.HP != wantShockDmg {
		t.Fatalf("asymmetric overlap charge must fire once & clear all: b1=%d b2=%d dmg=%d", b1.ChargeCount, b2.ChargeCount, hpBefore-innerEnemy.HP)
	}
}

func TestD1DownedNaturalBleedoutKillsPlayer(t *testing.T) {
	room, sender := newD1Room(t, []event.PlayerLoadout{
		{UID: 1, CharacterID: CharacterConfigKnight, WeaponID: WeaponConfigPistol, CharacterLevel: 1},
		{UID: 2, CharacterID: CharacterConfigMage, WeaponID: WeaponConfigPistol, CharacterLevel: 1},
	}, 6, 1, 1)
	p1, p2 := room.byUID[1], room.byUID[2]
	p1.Pos = Vec2{X: 4, Y: 10}
	p2.Pos = Vec2{X: 20, Y: 10} // 远离 P1 (> 2.0u)，无人救援
	p2.Shield = 0
	room.damagePlayer(999, p2, p2.HP, p2.Pos)
	if !p2.Downed || !p2.Alive {
		t.Fatalf("expected p2 downed: %+v", p2)
	}
	sender.drain(1)

	// 推进 17.5s：仍处于倒地存活态，未发 EntityDespawn
	for i := 0; i < 35; i++ {
		room.tickDownedPlayers(0.5)
	}
	if !p2.Alive || !p2.Downed || p2.DownedTimer <= 0 {
		t.Fatalf("at 17.5s p2 should still be downed: alive=%v downed=%v timer=%v", p2.Alive, p2.Downed, p2.DownedTimer)
	}
	for _, env := range sender.drain(1) {
		if ed := env.GetEntityDespawn(); ed != nil {
			t.Fatalf("must not despawn before 18s bleedout completes: %+v", ed)
		}
	}

	// 再推进 0.6s（累计 18.1s >= 18.0s）：流血归零死亡，转为 ANIM_DEAD 并广播 DESPAWN_KILLED；因 P1 仍站立对局不结束
	room.tickDownedPlayers(0.6)
	if p2.Alive || p2.Downed || p2.HP != 0 || p2.AnimState != knight.EntityAnimState_ANIM_DEAD {
		t.Fatalf("expected p2 dead after 18s bleedout: alive=%v downed=%v hp=%d anim=%v", p2.Alive, p2.Downed, p2.HP, p2.AnimState)
	}
	if p2.toProto().State != knight.EntityAnimState_ANIM_DEAD {
		t.Fatalf("expected toProto().State == ANIM_DEAD, got %v", p2.toProto().State)
	}
	if room.phase != phaseActive {
		t.Fatalf("room should stay active while teammate p1 stands, got phase=%v", room.phase)
	}
	var gotKilledDespawn bool
	for _, env := range sender.drain(1) {
		if ed := env.GetEntityDespawn(); ed != nil && ed.Reason == knight.DespawnReason_DESPAWN_KILLED {
			for _, id := range ed.EntityIds {
				if id == p2.EntityID {
					gotKilledDespawn = true
				}
			}
		}
	}
	if !gotKilledDespawn {
		t.Fatal("expected EntityDespawn(DESPAWN_KILLED) on 18s natural bleedout")
	}
}
