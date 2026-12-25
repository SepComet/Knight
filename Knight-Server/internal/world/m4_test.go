package world

import (
	"math"
	"testing"
	"time"

	"knight-server/internal/event"
	"knight-server/internal/tick"

	knight "knight-server/protogen"
)

func TestM4CatalogCharactersAndLevelScaling(t *testing.T) {
	chars := AllCharacters()
	if len(chars) != 6 {
		t.Fatalf("expected 6 characters, got %d", len(chars))
	}
	weapons := AllWeapons()
	if len(weapons) != 23 {
		t.Fatalf("expected 23 weapons, got %d", len(weapons))
	}

	// 验证角色配置与 C5 Lv1~Lv7 阶梯养成公式
	ranger, ok := GetCharacterConfig(CharacterConfigRanger)
	if !ok || ranger.BaseHP != 85 || ranger.Speed != 5.8 || ranger.SkillID != SkillConfigWeaknessBeacon || ranger.UnlockCost != 120 {
		t.Fatalf("unexpected ranger config: %+v", ranger)
	}
	if got := CharacterMaxHP(ranger, 5); got != 85+15 {
		t.Fatalf("ranger lv5 MaxHP = %d, want 100", got)
	}
	if got := CharacterMaxShield(ranger, 5); got != 40+15 {
		t.Fatalf("ranger lv5 MaxShield = %d, want 55", got)
	}
	if got := CharacterMaxEnergy(ranger, 5); got != 180+40 {
		t.Fatalf("ranger lv5 MaxEnergy = %d, want 220", got)
	}
	if got := CharacterSkillCooldownScale(5); math.Abs(float64(got-0.8)) > 1e-6 {
		t.Fatalf("lv5 SkillCooldownScale = %v, want 0.8", got)
	}
	if got := CharacterDamageScale(5); math.Abs(got-1.0) > 1e-6 {
		t.Fatalf("lv5 DamageScale = %v, want 1.0", got)
	}
	if got := CharacterDamageScale(7); math.Abs(got-1.10) > 1e-6 {
		t.Fatalf("lv7 DamageScale = %v, want 1.10", got)
	}
	if got := CharacterUpgradeCost(3); got != 150 {
		t.Fatalf("lv3 UpgradeCost = %d, want 150", got)
	}

	// 验证 newRoom 使用 PlayerLoadout 正确初始化角色属性
	sender := newFakeSender()
	room, _ := newRoomOnMap(roomConfig{
		roomID:     10,
		seed:       42,
		playerUIDs: []uint64{101, 102},
		playerLoadouts: []event.PlayerLoadout{
			{UID: 101, CharacterID: CharacterConfigRanger, WeaponID: WeaponConfigSniper, CharacterLevel: 5},
			{UID: 102, CharacterID: CharacterConfigPriest, WeaponID: WeaponConfigPlasma, CharacterLevel: 3},
		},
		loadedTimeoutTicks: 90,
		snapshotEveryTicks: 2,
		moveSpeed:          DefaultMoveSpeed,
		playerRadius:       DefaultPlayerRadius,
		playerHP:           DefaultPlayerHP,
		uidSender:          sender,
	}, 6)
	p1 := room.byUID[101]
	if p1.ConfigID != CharacterConfigRanger || p1.WeaponID != WeaponConfigSniper || p1.MaxHP != 100 || p1.MaxShield != 55 || p1.MaxEnergy != 220 || p1.MoveSpeed != 5.8 || p1.SkillID != SkillConfigWeaknessBeacon {
		t.Fatalf("p1 loadout mismatch: %+v", p1)
	}
	if proto1 := p1.toProto(); proto1.WeaponId != WeaponConfigSniper {
		t.Fatalf("EntityState.WeaponId = %d, want %d", proto1.WeaponId, WeaponConfigSniper)
	}
	p2 := room.byUID[102]
	if p2.ConfigID != CharacterConfigPriest || p2.WeaponID != WeaponConfigPlasma || p2.MaxHP != 105 || p2.MaxShield != 65 || p2.MaxEnergy != 220 || p2.SkillID != SkillConfigResonanceAura {
		t.Fatalf("p2 loadout mismatch: %+v", p2)
	}
}

func TestM4SniperPiercePlasmaSplashAndWeaponPickup(t *testing.T) {
	sender := newFakeSender()
	room, _ := newRoomOnMap(roomConfig{
		roomID:     11,
		seed:       7,
		playerUIDs: []uint64{201},
		playerLoadouts: []event.PlayerLoadout{
			{UID: 201, CharacterID: CharacterConfigKnight, WeaponID: WeaponConfigSniper, CharacterLevel: 1},
		},
		loadedTimeoutTicks: 90,
		snapshotEveryTicks: 2,
		moveSpeed:          DefaultMoveSpeed,
		playerRadius:       DefaultPlayerRadius,
		playerHP:           DefaultPlayerHP,
		uidSender:          sender,
	}, 6)
	room.handleRoomLoaded(201, 6)
	p := room.byUID[201]
	midY := room.mapDef.Height / 2
	p.Pos = Vec2{X: 6, Y: midY}
	p.Facing = 0

	// 排成一列的 3 名敌人，验证狙击枪 PierceCount=3 单发贯穿全部 3 名目标
	e1 := room.spawnEnemy(EnemySpawnSpec{Pos: Vec2{X: 10, Y: midY}, ConfigID: EnemyConfigMelee})
	e2 := room.spawnEnemy(EnemySpawnSpec{Pos: Vec2{X: 12, Y: midY}, ConfigID: EnemyConfigMelee})
	e3 := room.spawnEnemy(EnemySpawnSpec{Pos: Vec2{X: 14, Y: midY}, ConfigID: EnemyConfigMelee})

	room.tryFireWeapon(p)
	for i := 0; i < 20; i++ {
		room.tickProjectiles(1.0 / 30.0)
	}
	for idx, e := range []*EnemyEntity{e1, e2, e3} {
		dealt := e.MaxHP - e.HP
		if dealt != 52 && dealt != 104 {
			t.Fatalf("enemy[%d] dealt = %d (HP=%d/%d), want 52 or 104 (crit) (sniper pierce failed)", idx, dealt, e.HP, e.MaxHP)
		}
	}

	// 验证武器掉落箱（100 + weapon_id）拾取换枪并同步 ItemPicked.NewWeaponId
	sender.drain(201)
	crate := &PickupEntity{
		EntityID: room.allocEntityID(),
		ConfigID: PickupConfigWeaponBase + WeaponConfigPlasma,
		Pos:      Vec2{X: p.Pos.X + 0.5, Y: p.Pos.Y},
	}
	room.pickups = append(room.pickups, crate)
	room.tryPickupInteract(p)

	if p.WeaponID != WeaponConfigPlasma {
		t.Fatalf("WeaponID after crate pickup = %d, want %d", p.WeaponID, WeaponConfigPlasma)
	}
	foundPicked := false
	for _, m := range sender.drain(201) {
		if ip := m.GetItemPicked(); ip != nil && ip.NewWeaponId == WeaponConfigPlasma && ip.ItemConfigId == PickupConfigWeaponBase+WeaponConfigPlasma {
			foundPicked = true
		}
	}
	if !foundPicked {
		t.Fatal("expected ItemPicked with NewWeaponId=WeaponConfigPlasma")
	}

	// 验证等离子激光炮穿透 + 溅射
	p.WeaponCD = 0
	e4 := room.spawnEnemy(EnemySpawnSpec{Pos: Vec2{X: 10, Y: midY}, ConfigID: EnemyConfigElite})
	e5 := room.spawnEnemy(EnemySpawnSpec{Pos: Vec2{X: 10.2, Y: midY + 1.1}, ConfigID: EnemyConfigMelee})
	room.tryFireWeapon(p)
	for i := 0; i < 15; i++ {
		room.tickProjectiles(1.0 / 30.0)
	}
	if e4.HP >= e4.MaxHP || e5.HP >= e5.MaxHP {
		t.Fatalf("plasma splash failed: e4=%d/%d e5=%d/%d", e4.HP, e4.MaxHP, e5.HP, e5.MaxHP)
	}
}

func TestM4NewEnemiesEliteAndVoidArchmageBoss(t *testing.T) {
	sender := newFakeSender()
	room, _ := newRoomOnMap(roomConfig{
		roomID:             12,
		seed:               101, // 奇数种子 -> Boss 102 虚空大法师
		playerUIDs:         []uint64{301},
		loadedTimeoutTicks: 90,
		snapshotEveryTicks: 2,
		moveSpeed:          DefaultMoveSpeed,
		playerRadius:       DefaultPlayerRadius,
		playerHP:           DefaultPlayerHP,
		uidSender:          sender,
	}, 9)
	room.handleRoomLoaded(301, 9)

	// 验证 seed % 2 == 1 生成 102 虚空大法师
	if len(room.enemies) != 1 || !room.enemies[0].IsBoss || room.enemies[0].ConfigID != BossConfigVoidArchmage {
		t.Fatalf("expected Boss 102 VoidArchmage for odd seed, got %+v", room.enemies)
	}
	boss := room.enemies[0]
	p := room.byUID[301]
	p.Pos = Vec2{X: 10, Y: 10}

	// 推进 Boss 102 三种模式：瞬移十字弹幕 -> 螺旋弹幕 -> 召唤小怪护卫
	initPos := boss.Pos
	boss.AttackTimer = 0
	room.tickBossAI(boss, p, 1.0/30.0)
	if boss.Pos == initPos {
		t.Fatal("expected VoidArchmage pattern 0 to teleport")
	}
	if len(room.projectiles) < 4 {
		t.Fatalf("expected cross barrage projectiles, got %d", len(room.projectiles))
	}

	room.projectiles = nil
	boss.AttackTimer = 0
	room.tickBossAI(boss, p, 1.0/30.0)
	if len(room.projectiles) != 6 {
		t.Fatalf("expected 6 spiral projectiles in phase 1, got %d", len(room.projectiles))
	}

	boss.AttackTimer = 0
	room.tickBossAI(boss, p, 1.0/30.0)
	if len(room.enemies) < 2 {
		t.Fatalf("expected VoidArchmage pattern 2 to summon minions, enemies=%d", len(room.enemies))
	}

	// 半血进入二阶段：触发护盾减伤 + StatusFlagBossPhase2 + 双螺旋 10 发
	room.damageEnemy(p.EntityID, p.UID, boss, boss.MaxHP/2+1, boss.Pos)
	if !boss.Phase2 || boss.ShieldTimer <= 0 {
		t.Fatalf("expected VoidArchmage phase2 + shield, phase2=%v shield=%.2f", boss.Phase2, boss.ShieldTimer)
	}
	if flags := boss.statusFlags(); flags&(StatusFlagBossPhase2|StatusFlagShield) != (StatusFlagBossPhase2 | StatusFlagShield) {
		t.Fatalf("unexpected boss phase2 flags: %d", flags)
	}
	room.projectiles = nil
	boss.PatternIndex = 1
	boss.AttackTimer = 0
	room.tickBossAI(boss, p, 1.0/30.0)
	if len(room.projectiles) != 10 {
		t.Fatalf("expected 10 double-spiral projectiles in phase 2, got %d", len(room.projectiles))
	}

	// 验证精英词条与新普通怪（狙击手 4、炮台 5、自爆怪 6、祭司 7）
	elite := room.spawnEnemy(EnemySpawnSpec{Pos: Vec2{X: 18, Y: 10}, ConfigID: EnemyConfigRanged, IsElite: true})
	if elite.statusFlags()&StatusFlagElite == 0 || elite.MaxHP <= enemyConfigs[EnemyConfigRanged].MaxHP {
		t.Fatalf("elite modifier not applied: %+v", elite)
	}

	turret := room.spawnEnemy(EnemySpawnSpec{Pos: Vec2{X: 16, Y: 10}, ConfigID: EnemyConfigTurret})
	room.projectiles = nil
	turret.AttackTimer = 0
	room.tickTurretAI(turret, p, 1.0/30.0)
	if len(room.projectiles) != 5 {
		t.Fatalf("expected turret 5-way spread, got %d", len(room.projectiles))
	}

	kamikaze := room.spawnEnemy(EnemySpawnSpec{Pos: Vec2{X: p.Pos.X + 1.0, Y: p.Pos.Y}, ConfigID: EnemyConfigKamikaze})
	p.Shield = 0
	hpBefore := p.HP
	// 首帧进入 0.6s 膨胀预警态，不瞬爆；推进 0.6s 后触发 AOE 自爆
	room.tickKamikazeAI(kamikaze, p, 1.0/30.0)
	if !kamikaze.Alive || p.HP != hpBefore || kamikaze.TelegraphKind != knight.TelegraphKind_TELEGRAPH_KAMIKAZE_CIRCLE {
		t.Fatalf("expected kamikaze 0.6s telegraph before exploding, alive=%v hp=%d->%d kind=%v", kamikaze.Alive, hpBefore, p.HP, kamikaze.TelegraphKind)
	}
	for i := 0; i < 20 && kamikaze.Alive; i++ {
		room.tickKamikazeAI(kamikaze, p, 1.0/30.0)
	}
	if kamikaze.Alive || p.HP >= hpBefore {
		t.Fatalf("expected kamikaze self-destruct AOE after 0.6s telegraph, alive=%v hp=%d->%d", kamikaze.Alive, hpBefore, p.HP)
	}

	wounded := room.spawnEnemy(EnemySpawnSpec{Pos: Vec2{X: 20, Y: 12}, ConfigID: EnemyConfigMelee})
	wounded.HP = 20
	priest := room.spawnEnemy(EnemySpawnSpec{Pos: Vec2{X: 21, Y: 12}, ConfigID: EnemyConfigPriest})
	priest.AttackTimer = 0
	room.tickPriestAI(priest, p, 1.0/30.0)
	if wounded.HP != 45 {
		t.Fatalf("expected priest to heal wounded ally to 45, got %d", wounded.HP)
	}

	// 验证狙击怪（4）先进入 0.8s 瞄准前摇，到期后发射子弹 config_id == ProjConfigEnemySniper (13)
	sniper := room.spawnEnemy(EnemySpawnSpec{Pos: Vec2{X: 22, Y: 10}, ConfigID: EnemyConfigSniper})
	room.projectiles = nil
	sniper.AttackTimer = 0
	room.tickSniperAI(sniper, p, 1.0/30.0)
	if len(room.projectiles) != 0 || sniper.TelegraphKind != knight.TelegraphKind_TELEGRAPH_SNIPER_LINE {
		t.Fatalf("expected sniper 0.8s telegraph before firing, projs=%d kind=%v", len(room.projectiles), sniper.TelegraphKind)
	}
	for i := 0; i < 26 && len(room.projectiles) == 0; i++ {
		room.tickSniperAI(sniper, p, 1.0/30.0)
	}
	if len(room.projectiles) != 1 || room.projectiles[0].ConfigID != ProjConfigEnemySniper {
		t.Fatalf("expected sniper projectile config_id=%d (ProjConfigEnemySniper), got %+v", ProjConfigEnemySniper, room.projectiles)
	}
	if ProjConfigEnemySniper != 13 {
		t.Fatalf("ProjConfigEnemySniper = %d, want 13", ProjConfigEnemySniper)
	}
}

func TestM4MatchCoinsEarnedInGameResult(t *testing.T) {
	bus := event.NewBus()
	sender := newFakeSender()
	recorder := &fakeMatchRecorder{}
	runner, err := tick.NewRunner(tick.Config{Rate: 30})
	if err != nil {
		t.Fatalf("new runner: %v", err)
	}
	mgr := NewManager(Config{
		TickRate: 30,
		Recorder: recorder,
	}, runner, sender, nil, bus)

	event.Publish(bus, event.GameStarted, event.GameStartedArgs{
		RoomID:     99,
		Seed:       10, // seed%5==0 -> Boss 101
		PlayerUIDs: []uint64{401},
		PlayerLoadouts: []event.PlayerLoadout{
			{UID: 401, CharacterID: CharacterConfigKnight, WeaponID: WeaponConfigRifle, CharacterLevel: 1},
		},
	})
	forceManagerRoomMap(t, mgr, 401, 9)
	mgr.Route(401, "hero", "c1", &knight.Envelope{
		MsgId:   knight.MsgId_MSG_ROOM_LOADED,
		Payload: &knight.Envelope_RoomLoaded{RoomLoaded: &knight.RoomLoaded{MapId: 9}},
	})
	runner.Step(1)

	// 击杀 Boss 触发胜利结算
	room := mgr.roomForUID(401)
	if room == nil {
		t.Fatal("room missing")
	}
	runner.Post(func() {
		boss := room.enemies[0]
		room.damageEnemy(room.byUID[401].EntityID, 401, boss, boss.HP+10, boss.Pos)
	})
	runner.Step(2)

	if err := mgr.WaitPersist(t.Context()); err != nil {
		t.Fatalf("wait persist: %v", err)
	}
	// 等待 GameResult 送达
	var gr *knight.GameResult
	deadline := time.Now().Add(time.Second)
	for time.Now().Before(deadline) {
		for _, m := range sender.drain(401) {
			if r := m.GetGameResult(); r != nil {
				gr = r
			}
		}
		if gr != nil {
			break
		}
		time.Sleep(5 * time.Millisecond)
	}
	if gr == nil {
		t.Fatal("expected GameResult")
	}
	// 多维蓝币结算：1 房(Boss 房) + Victory(+60) = 80 进度 + 1 Boss(40) 击杀 + 0 金币折算 + 存活(+20) + 速通<300s(+30) = 170 蓝币
	if len(gr.Results) != 1 || gr.Results[0].CoinsEarned != 170 ||
		gr.Results[0].CoinsProgress != 80 || gr.Results[0].CoinsKills != 40 ||
		gr.Results[0].CoinsGoldConvert != 0 || gr.Results[0].CoinsBonus != 50 ||
		gr.Results[0].GoldRemaining != 0 {
		t.Fatalf("unexpected GameResult.Results: %+v", gr.Results)
	}
	if recorder.count() != 1 || recorder.first().players[0].CoinsEarned != 170 {
		t.Fatalf("recorder coins mismatch: %+v", recorder.first())
	}
}

func TestVoidArchmageAnchorsDynamicSize(t *testing.T) {
	for _, sz := range [][2]float32{{30, 20}, {32, 22}, {18, 14}, {14, 12}} {
		w, h := sz[0], sz[1]
		m := MapDef{
			Width:  w,
			Height: h,
			Walls: []Rect{
				{MinX: 0, MinY: 0, MaxX: w, MaxY: 1},
				{MinX: 0, MinY: h - 1, MaxX: w, MaxY: h},
				{MinX: 0, MinY: 0, MaxX: 1, MaxY: h},
				{MinX: w - 1, MinY: 0, MaxX: w, MaxY: h},
			},
		}
		geom := m.ClosedGeom()
		anchors := voidArchmageAnchorsFor(m)
		// 校验严格关于房间中心对称且落于外墙内侧
		cx, cy := w/2, h/2
		if math.Abs(float64((anchors[0].X-cx)-(cx-anchors[3].X))) > 1e-4 ||
			math.Abs(float64((anchors[1].Y-cy)-(cy-anchors[2].Y))) > 1e-4 {
			t.Fatalf("size %.0fx%.0f anchors not symmetric around (%.1f,%.1f): %+v", w, h, cx, cy, anchors)
		}
		for i, a := range anchors {
			if a.X <= 1.5 || a.X >= w-1.5 || a.Y <= 1.5 || a.Y >= h-1.5 {
				t.Fatalf("size %.0fx%.0f anchor[%d]=%+v too close to perimeter", w, h, i, a)
			}
			resolved := resolveCollisions(a, 0.95, geom)
			if circleHitsAnyWall(resolved, 0.95, geom) {
				t.Fatalf("size %.0fx%.0f anchor[%d] resolved=%+v hits wall", w, h, i, resolved)
			}
		}
	}
}
