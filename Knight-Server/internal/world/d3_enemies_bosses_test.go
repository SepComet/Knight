package world

import (
	"math"
	"testing"
	"time"

	"knight-server/internal/event"
	knight "knight-server/protogen"
)

func newD3TestRoom(t *testing.T, seed uint64, mapID uint32, uids []uint64) (*Room, *fakeSender) {
	t.Helper()
	sender := newFakeSender()
	loadouts := make([]event.PlayerLoadout, len(uids))
	for i, uid := range uids {
		loadouts[i] = event.PlayerLoadout{
			UID:            uid,
			CharacterID:    CharacterConfigKnight,
			WeaponID:       WeaponConfigPistol,
			CharacterLevel: 1,
		}
	}
	room, _ := newRoomOnMap(roomConfig{
		roomID:             900,
		seed:               seed,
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
	for _, uid := range uids {
		room.handleRoomLoaded(uid, mapID)
	}
	for _, uid := range uids {
		sender.drain(uid)
	}
	return room, sender
}

func TestD3BossPoolAndBossRoomTemplateMatching(t *testing.T) {
	if got := len(AllMapIDs()); got != 20 {
		t.Fatalf("AllMapIDs len = %d, want 20", got)
	}
	bossMaps := MapIDsByRole(RoleBoss)
	if len(bossMaps) != 3 || bossMaps[0] != BossMapID || bossMaps[1] != BossTwinArenaMapID || bossMaps[2] != BossVoidSanctumMapID {
		t.Fatalf("boss room templates = %v, want [9 19 20]", bossMaps)
	}

	cases := []struct {
		seed      uint64
		wantBoss  uint32
		wantMapID uint32
	}{
		{100, BossConfigLord, BossMapID},
		{101, BossConfigVoidArchmage, BossMapID},
		{102, EnemyConfigBossTwinFlame, BossTwinArenaMapID},
		{103, EnemyConfigBossColossus, BossVoidSanctumMapID},
		{104, EnemyConfigBossVoidHive, BossVoidSanctumMapID},
	}
	for _, tc := range cases {
		if got := SelectBossConfigID(tc.seed); got != tc.wantBoss {
			t.Fatalf("SelectBossConfigID(%d) = %d, want %d", tc.seed, got, tc.wantBoss)
		}
		floor := GenerateFloorGraph(tc.seed, 1, 3, 3)
		var bossNode *FloorNodeState
		for _, n := range floor.Nodes {
			if n.Role == RoleBoss {
				bossNode = n
				break
			}
		}
		if bossNode == nil {
			t.Fatalf("seed %d: stage 1-3 missing boss node", tc.seed)
		}
		if bossNode.MapID != tc.wantMapID {
			t.Fatalf("seed %d (boss %d): boss room MapID = %d, want %d", tc.seed, tc.wantBoss, bossNode.MapID, tc.wantMapID)
		}
	}
}

func TestD3SniperAndKamikazeTelegraphs(t *testing.T) {
	room, sender := newD3TestRoom(t, 100, 6, []uint64{1})
	p := room.byUID[1]
	p.Shield = 0
	p.InvulnTimer = 0

	// 0. 墙体遮挡视线时（Map 6 在 x=14,y=10 有柱子），狙击手不起手预警
	p.Pos = Vec2{X: 8, Y: 10.5}
	blockedSniper := room.spawnEnemy(EnemySpawnSpec{Pos: Vec2{X: 17, Y: 10.5}, ConfigID: EnemyConfigSniper})
	blockedSniper.AttackTimer = 0
	room.Tick(time.Second / 30)
	if blockedSniper.TelegraphKind != knight.TelegraphKind_TELEGRAPH_NONE {
		t.Fatalf("sniper without line of sight must not start telegraph, got %v", blockedSniper.TelegraphKind)
	}
	room.enemies = nil

	// 1. 远程狙击手（4）：视线畅通（y=7 开阔走廊）0.8s 锁定瞄准线前摇（不移动、不提前开火），到期沿锁定方向发射高速狙击弹
	p.Pos = Vec2{X: 4, Y: 7}
	sniper := room.spawnEnemy(EnemySpawnSpec{Pos: Vec2{X: 16, Y: 7}, ConfigID: EnemyConfigSniper})
	sniper.AttackTimer = 0
	sender.drain(1)

	room.Tick(time.Second / 30)
	if sniper.TelegraphKind != knight.TelegraphKind_TELEGRAPH_SNIPER_LINE {
		t.Fatalf("expected sniper telegraph active, got %v", sniper.TelegraphKind)
	}
	var sniperTele *knight.TelegraphEvent
	for _, env := range sender.drain(1) {
		if te := env.GetTelegraphEvent(); te != nil && te.Kind == knight.TelegraphKind_TELEGRAPH_SNIPER_LINE {
			sniperTele = te
		}
	}
	if sniperTele == nil || sniperTele.SourceEntityId != sniper.EntityID ||
		math.Abs(float64(sniperTele.RadiusOrWidth-0.18)) > 1e-3 ||
		math.Abs(float64(sniperTele.DurationSec-0.8)) > 1e-3 {
		t.Fatalf("unexpected sniper TelegraphEvent: %+v", sniperTele)
	}
	lockedPos := sniper.Pos
	// 玩家横向移动，狙击手前摇期间不移动且不提前开火
	p.Pos = Vec2{X: 4, Y: 11}
	for i := 0; i < 20; i++ {
		room.Tick(time.Second / 30)
	}
	if sniper.Pos != lockedPos {
		t.Fatalf("sniper must not move during 0.8s telegraph: %+v -> %+v", lockedPos, sniper.Pos)
	}
	if len(room.projectiles) != 0 {
		t.Fatalf("sniper must not fire before 0.8s completes, got %d projs", len(room.projectiles))
	}
	// 推进至 0.8s 到期
	for i := 0; i < 6; i++ {
		room.Tick(time.Second / 30)
	}
	if len(room.projectiles) != 1 || room.projectiles[0].ConfigID != ProjConfigEnemySniper {
		t.Fatalf("expected 1 sniper projectile after 0.8s, got %+v", room.projectiles)
	}
	// 子弹沿初始锁定方向（约 180° 向左），不追踪已移走的 y=11 玩家
	if math.Abs(float64(normalizeAngleDeg(room.projectiles[0].Facing-180))) > 2.0 {
		t.Fatalf("sniper projectile must follow locked direction (~180°), got %.1f°", room.projectiles[0].Facing)
	}

	// 2. 自爆冲锋怪（6）：进入引爆距离后原地 0.6s 膨胀预警，到期爆炸；若预警期被硬晕则打断不爆
	room.enemies = nil
	room.projectiles = nil
	p.Pos = Vec2{X: 10, Y: 7}
	p.HP = p.MaxHP
	p.Shield = 0
	p.MaxShield = 0
	kami := room.spawnEnemy(EnemySpawnSpec{Pos: Vec2{X: 11.0, Y: 7}, ConfigID: EnemyConfigKamikaze})
	sender.drain(1)

	room.Tick(time.Second / 30)
	if !kami.Alive || kami.TelegraphKind != knight.TelegraphKind_TELEGRAPH_KAMIKAZE_CIRCLE {
		t.Fatalf("expected kamikaze 0.6s telegraph, alive=%v kind=%v", kami.Alive, kami.TelegraphKind)
	}
	var kamiTele *knight.TelegraphEvent
	for _, env := range sender.drain(1) {
		if te := env.GetTelegraphEvent(); te != nil && te.Kind == knight.TelegraphKind_TELEGRAPH_KAMIKAZE_CIRCLE {
			kamiTele = te
		}
	}
	if kamiTele == nil || math.Abs(float64(kamiTele.DurationSec-0.6)) > 1e-3 || kamiTele.RadiusOrWidth <= 0 {
		t.Fatalf("unexpected kamikaze TelegraphEvent: %+v", kamiTele)
	}
	if math.Abs(float64(kamiTele.StartX-kami.Pos.X)) > 1e-4 || math.Abs(float64(kamiTele.StartY-kami.Pos.Y)) > 1e-4 ||
		math.Abs(float64(kamiTele.EndX-kami.Pos.X)) > 1e-4 || math.Abs(float64(kamiTele.EndY-kami.Pos.Y)) > 1e-4 {
		t.Fatalf("P0-1 kamikaze telegraph must have start=end=pos (%.2f,%.2f), got start=(%.2f,%.2f) end=(%.2f,%.2f)",
			kami.Pos.X, kami.Pos.Y, kamiTele.StartX, kamiTele.StartY, kamiTele.EndX, kamiTele.EndY)
	}
	// 硬晕打断预警
	room.applyEnemyStun(kami, 1.0)
	if kami.TelegraphKind != knight.TelegraphKind_TELEGRAPH_NONE {
		t.Fatalf("hard stun must cancel kamikaze telegraph, got %v", kami.TelegraphKind)
	}
	hpBeforeStunWait := p.HP
	for i := 0; i < 20; i++ {
		room.Tick(time.Second / 30)
	}
	if !kami.Alive || p.HP != hpBeforeStunWait {
		t.Fatalf("stunned kamikaze must not explode: alive=%v hp=%d->%d", kami.Alive, hpBeforeStunWait, p.HP)
	}

	// 晕眩结束并重新完成 0.6s 预警后正常自爆伤玩家并销毁
	kami.StunTimer = 0
	kami.Pos = Vec2{X: p.Pos.X + 1.0, Y: p.Pos.Y}
	hpBefore := p.HP
	for i := 0; i < 22 && kami.Alive; i++ {
		room.Tick(time.Second / 30)
	}
	if kami.Alive || p.HP >= hpBefore {
		t.Fatalf("expected kamikaze to explode after 0.6s unstunned telegraph: alive=%v hp=%d->%d", kami.Alive, hpBefore, p.HP)
	}
}

func TestD3ShieldbearerFrontShieldAndBypass(t *testing.T) {
	room, _ := newD3TestRoom(t, 100, 1, []uint64{1})
	p := room.byUID[1]
	sb := room.spawnEnemy(EnemySpawnSpec{Pos: Vec2{X: 10, Y: 7}, ConfigID: EnemyConfigShieldbearer})
	sb.Facing = 0 // 朝右 (+X)
	sb.HP = 500
	sb.MaxHP = 500

	if sb.toProto().BossMechFlags&uint32(knight.BossMechFlag_BOSS_MECH_FRONT_SHIELD) == 0 {
		t.Fatalf("shieldbearer missing BOSS_MECH_FRONT_SHIELD flag: %d", sb.toProto().BossMechFlags)
	}

	// 1. 正面普通直射子弹：减伤 75% (100 -> 25) 且被挡掉销毁（不可穿透身后目标）
	behindEnemy := room.spawnEnemy(EnemySpawnSpec{Pos: Vec2{X: 9.4, Y: 7}, ConfigID: EnemyConfigMelee})
	behindHP := behindEnemy.HP
	frontProj := &ProjectileEntity{
		EntityID:      room.allocEntityID(),
		OwnerID:       p.EntityID,
		OwnerUID:      p.UID,
		FromPlayer:    true,
		ConfigID:      ProjConfigPistol,
		Pos:           Vec2{X: 11.0, Y: 7},
		Vel:           Vec2{X: -20, Y: 0},
		Speed:         20,
		Facing:        180,
		Damage:        100,
		Radius:        0.2,
		RemainingDist: 10,
		PierceLeft:    1,
	}
	room.projectiles = []*ProjectileEntity{frontProj}
	hpBefore := sb.HP
	room.tickProjectiles(1.0 / 30.0)
	if dmg := hpBefore - sb.HP; dmg != 25 {
		t.Fatalf("front normal shot damage = %d, want 25 (75%% reduction)", dmg)
	}
	if len(room.projectiles) != 0 {
		t.Fatalf("front normal shot must be blocked and consumed, remaining=%d", len(room.projectiles))
	}
	if behindEnemy.HP != behindHP {
		t.Fatalf("blocked shot must not pierce to behind enemy: %d -> %d", behindHP, behindEnemy.HP)
	}

	// 2. 背面绕背直射子弹：全额 100 伤害
	behindEnemy.Alive = false
	backProj := &ProjectileEntity{
		EntityID:      room.allocEntityID(),
		OwnerID:       p.EntityID,
		OwnerUID:      p.UID,
		FromPlayer:    true,
		ConfigID:      ProjConfigPistol,
		Pos:           Vec2{X: 9.0, Y: 7},
		Vel:           Vec2{X: 20, Y: 0},
		Speed:         20,
		Facing:        0,
		Damage:        100,
		Radius:        0.2,
		RemainingDist: 10,
		PierceLeft:    1,
	}
	room.projectiles = []*ProjectileEntity{backProj}
	hpBefore = sb.HP
	room.tickProjectiles(1.0 / 30.0)
	if dmg := hpBefore - sb.HP; dmg != 100 {
		t.Fatalf("back normal shot damage = %d, want 100", dmg)
	}

	// 3. 正面穿透雷电弹：破盾全额 100 伤害
	thunderProj := &ProjectileEntity{
		EntityID:      room.allocEntityID(),
		OwnerID:       p.EntityID,
		OwnerUID:      p.UID,
		FromPlayer:    true,
		ConfigID:      ProjConfigPistol,
		Pos:           Vec2{X: 11.0, Y: 7},
		Vel:           Vec2{X: -20, Y: 0},
		Speed:         20,
		Facing:        180,
		Damage:        100,
		Radius:        0.2,
		RemainingDist: 10,
		PierceLeft:    2,
		EnhanceFlags:  uint32(knight.ProjectileEnhanceFlag_ENHANCE_FLAG_THUNDER),
		HitEntities:   make(map[uint32]struct{}),
	}
	room.projectiles = []*ProjectileEntity{thunderProj}
	hpBefore = sb.HP
	room.tickProjectiles(1.0 / 30.0)
	if dmg := hpBefore - sb.HP; dmg != 100 {
		t.Fatalf("front thunder pierce shot damage = %d, want 100", dmg)
	}

	// 4. 正面脉冲激光枪与震地重锤：均破盾全伤
	p.Pos = Vec2{X: 14, Y: 7}
	p.Facing = 180
	p.BaseCrit = 0
	laserCfg := room.weaponConfig(WeaponConfigPulseLaser)
	laserCfg.CritRate = 0
	hpBefore = sb.HP
	room.performBeamAttack(p, laserCfg)
	if dmg := hpBefore - sb.HP; dmg != laserCfg.Damage {
		t.Fatalf("front laser damage = %d, want full %d", dmg, laserCfg.Damage)
	}

	p.Pos = Vec2{X: 11.5, Y: 7}
	hammerCfg := room.weaponConfig(WeaponConfigQuakeHammer)
	hammerCfg.CritRate = 0
	hpBefore = sb.HP
	room.performMeleeAttack(p, hammerCfg)
	if dmg := hpBefore - sb.HP; dmg != hammerCfg.Damage {
		t.Fatalf("front quake hammer slam damage = %d, want full %d", dmg, hammerCfg.Damage)
	}
}

func TestD3LinkTotemProtectionAndBreakOnDeathOrStun(t *testing.T) {
	room, _ := newD3TestRoom(t, 100, 6, []uint64{1})
	p := room.byUID[1]
	p.Pos = Vec2{X: 4, Y: 10}

	totem := room.spawnEnemy(EnemySpawnSpec{Pos: Vec2{X: 14, Y: 10}, ConfigID: EnemyConfigLinkTotem})
	normal := room.spawnEnemy(EnemySpawnSpec{Pos: Vec2{X: 13, Y: 10}, ConfigID: EnemyConfigMelee})
	elite := room.spawnEnemy(EnemySpawnSpec{Pos: Vec2{X: 16, Y: 10}, ConfigID: EnemyConfigMelee, IsElite: true})
	elite.HP = 500
	elite.MaxHP = 500

	room.refreshD3LinksAndMechFlags()
	// 优先连线精英友军
	if totem.LinkedTargetID != elite.EntityID {
		t.Fatalf("totem LinkedTargetID = %d, want elite %d (normal=%d)", totem.LinkedTargetID, elite.EntityID, normal.EntityID)
	}
	if elite.BossMechFlags&uint32(knight.BossMechFlag_BOSS_MECH_TOTEM_LINKED) == 0 {
		t.Fatalf("elite missing BOSS_MECH_TOTEM_LINKED")
	}

	// 受连线精英享 50% 减伤
	hpBefore := elite.HP
	room.damageEnemy(p.EntityID, p.UID, elite, 100, elite.Pos)
	if dmg := hpBefore - elite.HP; dmg != 50 {
		t.Fatalf("totem-linked damage = %d, want 50 (50%% reduction)", dmg)
	}

	// 图腾被硬晕后立即解除连线减伤
	room.applyEnemyStun(totem, 1.2)
	if totem.LinkedTargetID != 0 || elite.BossMechFlags&uint32(knight.BossMechFlag_BOSS_MECH_TOTEM_LINKED) != 0 {
		t.Fatalf("stunned totem must release link immediately: link=%d flags=%d", totem.LinkedTargetID, elite.BossMechFlags)
	}
	hpBefore = elite.HP
	room.damageEnemy(p.EntityID, p.UID, elite, 100, elite.Pos)
	if dmg := hpBefore - elite.HP; dmg != 100 {
		t.Fatalf("unlinked damage after totem stun = %d, want 100", dmg)
	}

	// 恢复后击杀图腾，同样立即解除减伤
	totem.StunTimer = 0
	room.refreshD3LinksAndMechFlags()
	if elite.BossMechFlags&uint32(knight.BossMechFlag_BOSS_MECH_TOTEM_LINKED) == 0 {
		t.Fatal("expected link restored after stun ended")
	}
	room.damageEnemy(p.EntityID, p.UID, totem, totem.HP+10, totem.Pos)
	if elite.BossMechFlags&uint32(knight.BossMechFlag_BOSS_MECH_TOTEM_LINKED) != 0 {
		t.Fatalf("killed totem must release link immediately: flags=%d", elite.BossMechFlags)
	}
}

func TestD3SplitterSlimeSplitAndWaveClear(t *testing.T) {
	room, sender := newD3TestRoom(t, 100, 2, []uint64{1})
	p := room.byUID[1]
	room.enemies = nil
	room.pendingWaves = nil
	room.setDoorOpen(false)

	parent := room.spawnEnemy(EnemySpawnSpec{Pos: Vec2{X: 12, Y: 10}, ConfigID: EnemyConfigSplitter})
	sender.drain(1)

	// 击杀本体分裂出 2 只小型史莱姆（MaxHP=scaled(30), Radius=0.34, IsSplitChild=true）
	room.damageEnemy(p.EntityID, p.UID, parent, parent.HP+10, parent.Pos)
	room.Tick(time.Second / 30)
	if room.doorOpen {
		t.Fatal("door must remain locked while split children are alive")
	}
	if len(room.enemies) != 2 {
		t.Fatalf("expected 2 split children, got %d", len(room.enemies))
	}
	wantHP := int32(math.Round(30.0 * room.enemyHPMultiplier(false)))
	for _, ch := range room.enemies {
		if ch.ConfigID != EnemyConfigSplitter || !ch.IsSplitChild || ch.MaxHP != wantHP || math.Abs(float64(ch.Radius-0.34)) > 1e-4 {
			t.Fatalf("unexpected split child: %+v (wantHP=%d)", ch, wantHP)
		}
	}
	var sawChildSpawn bool
	for _, env := range sender.drain(1) {
		if es := env.GetEntitySpawn(); es != nil && len(es.Entities) == 2 {
			sawChildSpawn = true
		}
	}
	if !sawChildSpawn {
		t.Fatal("expected EntitySpawn broadcast for 2 split children")
	}

	// 击杀 2 只子史莱姆不再二次分裂，且清完开房门
	for _, ch := range append([]*EnemyEntity(nil), room.enemies...) {
		room.damageEnemy(p.EntityID, p.UID, ch, ch.HP+10, ch.Pos)
	}
	room.Tick(time.Second / 30)
	if len(room.enemies) != 0 || !room.doorOpen {
		t.Fatalf("split children must not re-split and clearing them must open door: enemies=%d doorOpen=%v", len(room.enemies), room.doorOpen)
	}
}

func TestD3AreaDenialTelegraphAndHazardPoolLifecycle(t *testing.T) {
	room, sender := newD3TestRoom(t, 100, 6, []uint64{1})
	p := room.byUID[1]
	p.Pos = Vec2{X: 10, Y: 10}
	p.Shield = 0
	p.InvulnTimer = 0

	caster := room.spawnEnemy(EnemySpawnSpec{Pos: Vec2{X: 18, Y: 10}, ConfigID: EnemyConfigAreaDenial})
	caster.AttackTimer = 0
	sender.drain(1)

	// 1. 触发 0.7s 投掷落点预警
	room.Tick(time.Second / 30)
	var dropTele *knight.TelegraphEvent
	for _, env := range sender.drain(1) {
		if te := env.GetTelegraphEvent(); te != nil && te.Kind == knight.TelegraphKind_TELEGRAPH_HAZARD_DROP {
			dropTele = te
		}
	}
	if dropTele == nil || math.Abs(float64(dropTele.RadiusOrWidth-2.0)) > 1e-3 || math.Abs(float64(dropTele.DurationSec-0.7)) > 1e-3 {
		t.Fatalf("unexpected TELEGRAPH_HAZARD_DROP: %+v", dropTele)
	}
	if math.Abs(float64(dropTele.StartX-caster.Pos.X)) > 1e-3 || math.Abs(float64(dropTele.StartY-caster.Pos.Y)) > 1e-3 ||
		math.Abs(float64(dropTele.EndX-caster.TelegraphTargetPos.X)) > 1e-3 || math.Abs(float64(dropTele.EndY-caster.TelegraphTargetPos.Y)) > 1e-3 {
		t.Fatalf("P0-1 hazard drop telegraph must have start=casterPos (%.2f,%.2f) end=dropPos (%.2f,%.2f), got start=(%.2f,%.2f) end=(%.2f,%.2f)",
			caster.Pos.X, caster.Pos.Y, caster.TelegraphTargetPos.X, caster.TelegraphTargetPos.Y,
			dropTele.StartX, dropTele.StartY, dropTele.EndX, dropTele.EndY)
	}

	// 2. 推进 0.7s 生成 FIELD_HAZARD_POOL（Duration=4.0, Radius=2.0, Tier=1）
	for i := 0; i < 23 && len(room.fields) == 0; i++ {
		room.Tick(time.Second / 30)
	}
	if len(room.fields) != 1 || room.fields[0].Kind != knight.FieldKind_FIELD_HAZARD_POOL ||
		math.Abs(float64(room.fields[0].Radius-2.0)) > 1e-3 || room.fields[0].Tier != 1 {
		t.Fatalf("expected FIELD_HAZARD_POOL spawned, got %+v", room.fields)
	}
	caster.Alive = false // 仅测危险区本身周期伤害

	// 3. 玩家踩入每 0.6s 受 10 点伤，无敌帧免疫，4.0s 到期销毁
	hpStart := p.HP
	room.Tick(time.Second / 30) // 首跳
	if hpStart-p.HP != 10 {
		t.Fatalf("expected 10 damage on first hazard tick, got %d", hpStart-p.HP)
	}
	p.InvulnTimer = 0.7
	hpInvuln := p.HP
	for i := 0; i < 20; i++ {
		room.Tick(time.Second / 30)
	}
	if p.HP != hpInvuln {
		t.Fatalf("invulnerable player must not take hazard damage: %d -> %d", hpInvuln, p.HP)
	}
	// 无敌结束后再次受 10 伤
	p.InvulnTimer = 0
	hpAfterInvuln := p.HP
	for i := 0; i < 20; i++ {
		room.Tick(time.Second / 30)
	}
	if hpAfterInvuln-p.HP != 10 {
		t.Fatalf("expected 10 damage per 0.6s after invuln, got %d", hpAfterInvuln-p.HP)
	}

	// 4. 切房清理
	room.cleanupRoomEntities()
	if len(room.fields) != 0 {
		t.Fatalf("cleanupRoomEntities must clear hazard pools, remaining=%d", len(room.fields))
	}
}

func TestD3ChargerTelegraphDashKnockbackAndWallStun(t *testing.T) {
	room, sender := newD3TestRoom(t, 100, 1, []uint64{1})
	p := room.byUID[1]
	// 将冲锋怪与玩家放在靠左墙开阔处（y=7），确保冲锋向左撞到玩家并继续撞左墙触发 2.0s 眩晕+易伤
	p.Pos = Vec2{X: 4.5, Y: 7}
	p.Shield = 0
	p.MaxShield = 0
	p.InvulnTimer = 0
	charger := room.spawnEnemy(EnemySpawnSpec{Pos: Vec2{X: 8.5, Y: 7}, ConfigID: EnemyConfigCharger})
	charger.AttackTimer = 0
	charger.HP = 500
	charger.MaxHP = 500
	sender.drain(1)

	// 1. 发 0.8s 红线预警
	room.Tick(time.Second / 30)
	var lineTele *knight.TelegraphEvent
	for _, env := range sender.drain(1) {
		if te := env.GetTelegraphEvent(); te != nil && te.Kind == knight.TelegraphKind_TELEGRAPH_CHARGER_LINE {
			lineTele = te
		}
	}
	if lineTele == nil || math.Abs(float64(lineTele.RadiusOrWidth-0.55)) > 1e-3 || math.Abs(float64(lineTele.DurationSec-0.8)) > 1e-3 {
		t.Fatalf("unexpected TELEGRAPH_CHARGER_LINE: %+v", lineTele)
	}

	// 2. 推进 0.8s 后冲锋撞击玩家并撞左墙触发 2s 眩晕 + BOSS_MECH_VULNERABLE(×1.35) + COMBO_CHARGER_WALL_STUN
	hpBefore := p.HP
	startX := p.Pos.X
	var sawWallStunCombo bool
	for i := 0; i < 60; i++ {
		room.Tick(time.Second / 30)
		for _, env := range sender.drain(1) {
			if ce := env.GetComboEvent(); ce != nil && ce.Kind == knight.ComboEventKind_COMBO_CHARGER_WALL_STUN {
				sawWallStunCombo = true
			}
		}
		if sawWallStunCombo {
			break
		}
	}
	if p.HP >= hpBefore || p.Pos.X >= startX {
		t.Fatalf("charger dash must damage & knock back player left: hp=%d->%d x=%.2f->%.2f", hpBefore, p.HP, startX, p.Pos.X)
	}
	if !sawWallStunCombo {
		t.Fatal("expected COMBO_CHARGER_WALL_STUN when charger hits wall")
	}
	if !charger.IsHardStunned() || charger.StunTimer < 1.8 ||
		charger.BossMechFlags&uint32(knight.BossMechFlag_BOSS_MECH_VULNERABLE) == 0 {
		t.Fatalf("charger must be 2s stunned + vulnerable after hitting wall: stun=%.2f flags=%d", charger.StunTimer, charger.BossMechFlags)
	}
	// 易伤 ×1.35 验证
	cHP := charger.HP
	room.damageEnemy(p.EntityID, p.UID, charger, 100, charger.Pos)
	if dmg := cHP - charger.HP; dmg != 135 {
		t.Fatalf("vulnerable charger damage = %d, want 135 (1.35x)", dmg)
	}
}

func TestD3SpawnPoolMixingInWave2AndLaterStages(t *testing.T) {
	// 1-1 第 1 波保持模板原怪，第 2 波混入 8..12；1-2/1-3 第 1 波也混入 8..12
	room11, _ := newD3TestRoom(t, 20260420, 13, []uint64{1})
	map13, _ := GetMap(13)
	for i, e := range room11.enemies {
		if e.ConfigID != map13.EnemySpawns[i].ConfigID {
			t.Fatalf("1-1 wave 1 enemy[%d] cfg=%d, want template %d", i, e.ConfigID, map13.EnemySpawns[i].ConfigID)
		}
	}
	seenD3 := make(map[uint32]bool)
	for seed := uint64(1); seed <= 40; seed++ {
		r11, _ := newD3TestRoom(t, seed, 13, []uint64{1})
		if len(r11.pendingWaves) > 0 {
			for _, sp := range r11.pendingWaves[0] {
				if sp.ConfigID >= EnemyConfigShieldbearer && sp.ConfigID <= EnemyConfigCharger {
					seenD3[sp.ConfigID] = true
				}
			}
		}
	}
	for id := EnemyConfigShieldbearer; id <= EnemyConfigCharger; id++ {
		if !seenD3[id] {
			t.Fatalf("D3 enemy config %d never appeared in combat room wave 2 across 40 seeds", id)
		}
	}

	// 1-2 第 1 波也包含分工小怪
	has12D3 := false
	for seed := uint64(1); seed <= 20; seed++ {
		r12, _ := newD1Room(t, []event.PlayerLoadout{{UID: 1, CharacterID: 1, WeaponID: 8, CharacterLevel: 1}}, 13, 1, 2)
		_ = seed
		for _, e := range r12.enemies {
			if e.ConfigID >= EnemyConfigShieldbearer && e.ConfigID <= EnemyConfigCharger {
				has12D3 = true
			}
		}
		if has12D3 {
			break
		}
	}
	if !has12D3 {
		t.Fatal("expected 1-2 wave 1 to include D3 division enemies")
	}
}

func TestD3BossTwinFlameAndFrostCoopMechanics(t *testing.T) {
	var outcome knight.GameOutcome
	sender := newFakeSender()
	room, _ := newRoomOnMap(roomConfig{
		roomID:             910,
		seed:               102, // seed%5==2 -> 冰火双子 103+104
		totalMinorStages:   3,
		playerUIDs:         []uint64{1, 2},
		loadedTimeoutTicks: 90,
		snapshotEveryTicks: 1,
		moveSpeed:          DefaultMoveSpeed,
		playerRadius:       DefaultPlayerRadius,
		playerHP:           DefaultPlayerHP,
		uidSender:          sender,
		onMatchFinish: func(rep MatchFinishReport) {
			outcome = rep.Outcome
		},
	}, BossTwinArenaMapID)
	room.handleRoomLoaded(1, BossTwinArenaMapID)
	room.handleRoomLoaded(2, BossTwinArenaMapID)
	sender.drain(1)

	if len(room.enemies) != 2 {
		t.Fatalf("expected 2 twin bosses spawned in Map 19, got %d", len(room.enemies))
	}
	var flame, frost *EnemyEntity
	for _, e := range room.enemies {
		if e.ConfigID == EnemyConfigBossTwinFlame {
			flame = e
		} else if e.ConfigID == EnemyConfigBossTwinFrost {
			frost = e
		}
	}
	if flame == nil || frost == nil {
		t.Fatalf("expected Flame(103) + Frost(104), got %+v", room.enemies)
	}
	// 初始左右 ±3.5u 间距 7.0u > 5.0u：不激活共鸣盾
	if math.Abs(float64((frost.Pos.X-flame.Pos.X)-7.0)) > 0.5 {
		t.Fatalf("twins spawn spacing unexpected: flame=%+v frost=%+v", flame.Pos, frost.Pos)
	}

	p1 := room.byUID[1]
	p1.Pos = Vec2{X: 6, Y: 11}
	p2 := room.byUID[2]
	p2.Pos = Vec2{X: 26, Y: 11}

	// 1. 双子靠近 <= 5.0u：互相设置 LinkedTargetID 并享 60% 共鸣减伤（100 -> 40）
	flame.Pos = Vec2{X: 15, Y: 11}
	frost.Pos = Vec2{X: 18.5, Y: 11}
	room.refreshD3LinksAndMechFlags()
	if flame.LinkedTargetID != frost.EntityID || frost.LinkedTargetID != flame.EntityID ||
		flame.BossMechFlags&uint32(knight.BossMechFlag_BOSS_MECH_TOTEM_LINKED) == 0 {
		t.Fatalf("expected twins linked within 5u: flameLink=%d frostLink=%d flags=%d", flame.LinkedTargetID, frost.LinkedTargetID, flame.BossMechFlags)
	}
	hpBefore := flame.HP
	room.damageEnemy(p1.EntityID, p1.UID, flame, 100, flame.Pos)
	if dmg := hpBefore - flame.HP; dmg != 40 {
		t.Fatalf("twin resonance shield damage = %d, want 40 (60%% reduction)", dmg)
	}

	// 2. 拉开 > 5.0u：解除共鸣盾并广播 COMBO_TWIN_SHIELD_BREAK，恢复全额伤害
	flame.Pos = Vec2{X: 11, Y: 11}
	frost.Pos = Vec2{X: 21, Y: 11}
	sender.drain(1)
	room.refreshD3LinksAndMechFlags()
	if flame.LinkedTargetID != 0 || flame.BossMechFlags&uint32(knight.BossMechFlag_BOSS_MECH_TOTEM_LINKED) != 0 {
		t.Fatalf("twins > 5u must break resonance shield: link=%d flags=%d", flame.LinkedTargetID, flame.BossMechFlags)
	}
	var sawShieldBreak bool
	for _, env := range sender.drain(1) {
		if ce := env.GetComboEvent(); ce != nil && ce.Kind == knight.ComboEventKind_COMBO_TWIN_SHIELD_BREAK {
			sawShieldBreak = true
		}
	}
	if !sawShieldBreak {
		t.Fatal("expected COMBO_TWIN_SHIELD_BREAK when separating twins > 5u")
	}
	hpBefore = flame.HP
	room.damageEnemy(p1.EntityID, p1.UID, flame, 100, flame.Pos)
	if dmg := hpBefore - flame.HP; dmg != 100 {
		t.Fatalf("unlinked twin damage = %d, want 100", dmg)
	}

	// 3. 击杀烈焰双子：不提前胜利，寒霜双子立即进入 BOSS_MECH_ENRAGED 狂暴态并播 COMBO_TWIN_SHIELD_BREAK
	sender.drain(1)
	room.damageEnemy(p1.EntityID, p1.UID, flame, flame.HP+10, flame.Pos)
	room.Tick(time.Second / 30)
	if outcome == knight.GameOutcome_OUTCOME_VICTORY || room.phase == phaseClosed {
		t.Fatal("killing only 1 twin must NOT trigger victory")
	}
	if !frost.Enraged || frost.BossMechFlags&uint32(knight.BossMechFlag_BOSS_MECH_ENRAGED) == 0 {
		t.Fatalf("surviving twin must enter BOSS_MECH_ENRAGED: enraged=%v flags=%d", frost.Enraged, frost.BossMechFlags)
	}
	var sawEnrageCombo bool
	for _, env := range sender.drain(1) {
		if ce := env.GetComboEvent(); ce != nil && ce.Kind == knight.ComboEventKind_COMBO_TWIN_SHIELD_BREAK {
			sawEnrageCombo = true
		}
	}
	if !sawEnrageCombo {
		t.Fatal("expected COMBO_TWIN_SHIELD_BREAK when surviving twin enrages")
	}

	// 4. 击杀剩余寒霜双子才触发 OUTCOME_VICTORY
	room.damageEnemy(p1.EntityID, p1.UID, frost, frost.HP+10, frost.Pos)
	room.Tick(time.Second / 30)
	if outcome != knight.GameOutcome_OUTCOME_VICTORY {
		t.Fatalf("expected OUTCOME_VICTORY after both twins killed, got %v", outcome)
	}
}

func TestD3BossColossusShieldWeakpointBoulderAndPaladinLaserBlock(t *testing.T) {
	room, sender := newD3TestRoom(t, 103, BossVoidSanctumMapID, []uint64{1, 2}) // seed%5==3 -> 重甲巨像 105
	if len(room.enemies) != 1 || room.enemies[0].ConfigID != EnemyConfigBossColossus {
		t.Fatalf("expected BossColossus(105), got %+v", room.enemies)
	}
	boss := room.enemies[0]
	boss.Pos = Vec2{X: 16, Y: 11}
	boss.Facing = 0 // 朝右 (+X)

	wantFlags := uint32(knight.BossMechFlag_BOSS_MECH_FRONT_SHIELD | knight.BossMechFlag_BOSS_MECH_BACK_WEAKPOINT)
	if boss.toProto().BossMechFlags&wantFlags != wantFlags {
		t.Fatalf("colossus flags = %d, want FRONT_SHIELD|BACK_WEAKPOINT (%d)", boss.toProto().BossMechFlags, wantFlags)
	}

	pFront := room.byUID[1]
	pBack := room.byUID[2]
	pFront.Pos = Vec2{X: 22, Y: 11} // 正面 0°
	pBack.Pos = Vec2{X: 10, Y: 11}  // 背部 180°
	pFront.Shield, pBack.Shield = 0, 0
	pFront.InvulnTimer, pBack.InvulnTimer = 0, 0

	// 1. 正面 ±70° 减伤 70%（100 -> 30）；背部 ±60° 1.5x 弱点伤（100 -> 150）
	hpBefore := boss.HP
	room.damageEnemy(pFront.EntityID, pFront.UID, boss, 100, boss.Pos)
	if dmg := hpBefore - boss.HP; dmg != 30 {
		t.Fatalf("colossus front damage = %d, want 30 (70%% reduction)", dmg)
	}
	hpBefore = boss.HP
	room.damageEnemy(pBack.EntityID, pBack.UID, boss, 100, boss.Pos)
	if dmg := hpBefore - boss.HP; dmg != 150 {
		t.Fatalf("colossus back weakpoint damage = %d, want 150 (1.5x)", dmg)
	}

	// 2. 血量跌至 <= 50% 进入二阶段，在对称安全点生成 2 块巨石掩体（204）
	room.damageEnemy(pBack.EntityID, pBack.UID, boss, boss.MaxHP/2, boss.Pos)
	if !boss.Phase2 {
		t.Fatal("expected colossus Phase2 active")
	}
	var boulders []*DestructibleEntity
	for _, d := range room.destructibles {
		if d.Alive && d.ConfigID == DestructibleConfigColossusBoulder {
			boulders = append(boulders, d)
		}
	}
	if len(boulders) != 2 {
		t.Fatalf("expected 2 ColossusBoulder(204) spawned in Phase2, got %d", len(boulders))
	}

	// 3. 激光前摇 1.2s + 发射 MSG_BEAM_EVENT：巨石掩体截断保护躲在巨石后的玩家
	// 右侧巨石位于 (21, 11)，将 pFront 放在巨石后 (24, 11)
	var rightBoulder *DestructibleEntity
	for _, b := range boulders {
		if b.Pos.X > boss.Pos.X {
			rightBoulder = b
		}
	}
	if rightBoulder == nil {
		t.Fatalf("expected right-side boulder, got %+v", boulders)
	}
	pFront.Pos = Vec2{X: rightBoulder.Pos.X + 3.0, Y: rightBoulder.Pos.Y}
	pBack.Pos = Vec2{X: 16, Y: 18} // 不在线上
	boss.ColossusLaserCD = 0
	boss.AttackTimer = 99
	sender.drain(1)

	// 触发 1.2s 激光前摇（指向右侧 pFront，经过 rightBoulder）
	room.tickBossColossusAI(boss, pFront, 1.0/30.0)
	if boss.TelegraphKind != knight.TelegraphKind_TELEGRAPH_COLOSSUS_LASER {
		t.Fatalf("expected TELEGRAPH_COLOSSUS_LASER, got %v", boss.TelegraphKind)
	}
	var laserTele *knight.TelegraphEvent
	for _, env := range sender.drain(1) {
		if te := env.GetTelegraphEvent(); te != nil && te.Kind == knight.TelegraphKind_TELEGRAPH_COLOSSUS_LASER {
			laserTele = te
		}
	}
	if laserTele == nil || math.Abs(float64(laserTele.DurationSec-1.2)) > 1e-3 {
		t.Fatalf("unexpected colossus laser telegraph: %+v", laserTele)
	}

	boulderHPBefore := rightBoulder.HP
	pFrontHPBefore := pFront.HP
	for i := 0; i < 40 && boss.TelegraphKind == knight.TelegraphKind_TELEGRAPH_COLOSSUS_LASER; i++ {
		room.tickBossColossusAI(boss, pFront, 1.0/30.0)
	}
	var beamEvt *knight.BeamEvent
	for _, env := range sender.drain(1) {
		if be := env.GetBeamEvent(); be != nil {
			beamEvt = be
		}
	}
	if beamEvt == nil {
		t.Fatal("expected MSG_BEAM_EVENT after colossus 1.2s laser windup")
	}
	if beamEvt.EndX > rightBoulder.Pos.X {
		t.Fatalf("colossus laser must be truncated at boulder x=%.2f, got endX=%.2f", rightBoulder.Pos.X, beamEvt.EndX)
	}
	if pFront.HP != pFrontHPBefore {
		t.Fatalf("player behind boulder must take 0 laser damage: %d -> %d", pFrontHPBefore, pFront.HP)
	}
	if rightBoulder.HP >= boulderHPBefore {
		t.Fatalf("boulder blocking laser should absorb damage: %d -> %d", boulderHPBefore, rightBoulder.HP)
	}

	// 4. 拆掉右侧巨石，改由圣骑士单向转换光盾正面挡住激光截断
	rightBoulder.Alive = false
	shield := room.spawnField(&FieldEntity{
		Kind:        knight.FieldKind_FIELD_CONVERSION_SHIELD,
		OwnerID:     pFront.EntityID,
		OwnerUID:    pFront.UID,
		Pos:         Vec2{X: 20, Y: 11},
		DirAngle:    180, // 朝左正面迎向 Boss 激光
		Radius:      conversionShieldHalfWidth,
		Duration:    5.0,
		MaxDuration: 5.0,
		Tier:        1,
	})
	pFront.Pos = Vec2{X: 23, Y: 11}
	pFrontHPBefore = pFront.HP
	boss.TelegraphDir = 0
	sender.drain(1)
	room.fireColossusLaser(boss)
	var shieldBeam *knight.BeamEvent
	for _, env := range sender.drain(1) {
		if be := env.GetBeamEvent(); be != nil {
			shieldBeam = be
		}
	}
	if shieldBeam == nil || math.Abs(float64(shieldBeam.EndX-20.0)) > 0.25 {
		t.Fatalf("paladin shield must truncate colossus laser at x=20: %+v", shieldBeam)
	}
	if pFront.HP != pFrontHPBefore || shield.AbsorbedDamage <= 0 {
		t.Fatalf("paladin shield must protect player and gain absorb: hp=%d->%d absorb=%d", pFrontHPBefore, pFront.HP, shield.AbsorbedDamage)
	}
}

func TestD3BossVoidHiveCrystalsBrokenAndTimeoutMechanisms(t *testing.T) {
	// 分支 A：10s 内全破 3 枚水晶 -> 解除无敌，4s 瘫痪易伤（×1.50），播 COMBO_HIVE_CRYSTALS_BROKEN
	roomA, senderA := newD3TestRoom(t, 104, BossVoidSanctumMapID, []uint64{1}) // seed%5==4 -> 虚空母巢 106
	if len(roomA.enemies) != 1 || roomA.enemies[0].ConfigID != EnemyConfigBossVoidHive {
		t.Fatalf("expected BossVoidHive(106), got %+v", roomA.enemies)
	}
	bossA := roomA.enemies[0]
	pA := roomA.byUID[1]
	pA.Pos = Vec2{X: 10, Y: 11}

	roomA.damageEnemy(pA.EntityID, pA.UID, bossA, bossA.MaxHP/2+10, bossA.Pos)
	if !bossA.Phase2 || !bossA.HiveCrystalPhaseActive || !bossA.InvulnActive {
		t.Fatalf("expected VoidHive crystal phase + invuln active: p2=%v active=%v invuln=%v",
			bossA.Phase2, bossA.HiveCrystalPhaseActive, bossA.InvulnActive)
	}
	if bossA.statusFlags()&StatusFlagInvuln == 0 {
		t.Fatalf("expected StatusFlagInvuln set during crystal phase: flags=%d", bossA.statusFlags())
	}
	if len(bossA.HiveCrystalIDs) != 3 || roomA.countAliveHiveCrystals(bossA) != 3 {
		t.Fatalf("expected 3 VoidCrystal(203) spawned, got ids=%v alive=%d", bossA.HiveCrystalIDs, roomA.countAliveHiveCrystals(bossA))
	}

	// 无敌期间母巢免疫伤害
	hpWhileInvuln := bossA.HP
	roomA.damageEnemy(pA.EntityID, pA.UID, bossA, 200, bossA.Pos)
	if bossA.HP != hpWhileInvuln {
		t.Fatalf("invulnerable VoidHive took damage: %d -> %d", hpWhileInvuln, bossA.HP)
	}

	// 击碎全部 3 枚水晶
	senderA.drain(1)
	for _, d := range roomA.destructibles {
		if d.Alive && d.ConfigID == DestructibleConfigVoidCrystal {
			roomA.damageDestructible(pA.EntityID, d, d.HP+10, d.Pos)
		}
	}
	if bossA.InvulnActive || bossA.HiveCrystalPhaseActive {
		t.Fatalf("breaking all 3 crystals must end invuln phase: invuln=%v active=%v", bossA.InvulnActive, bossA.HiveCrystalPhaseActive)
	}
	if !bossA.IsHardStunned() || bossA.StunTimer < 3.9 ||
		bossA.BossMechFlags&uint32(knight.BossMechFlag_BOSS_MECH_VULNERABLE) == 0 {
		t.Fatalf("expected 4s hard paralysis + BOSS_MECH_VULNERABLE: stun=%.2f hard=%v flags=%d",
			bossA.StunTimer, bossA.IsHardStunned(), bossA.BossMechFlags)
	}
	var sawBrokenCombo bool
	for _, env := range senderA.drain(1) {
		if ce := env.GetComboEvent(); ce != nil && ce.Kind == knight.ComboEventKind_COMBO_HIVE_CRYSTALS_BROKEN {
			sawBrokenCombo = true
		}
	}
	if !sawBrokenCombo {
		t.Fatal("expected COMBO_HIVE_CRYSTALS_BROKEN when all 3 crystals shattered")
	}
	// 易伤 ×1.50 验证
	hpVuln := bossA.HP
	roomA.damageEnemy(pA.EntityID, pA.UID, bossA, 100, bossA.Pos)
	if dmg := hpVuln - bossA.HP; dmg != 150 {
		t.Fatalf("paralyzed VoidHive vulnerable damage = %d, want 150 (1.50x)", dmg)
	}

	// 分支 B：10s 超时仍有 2 枚残余水晶 -> 销毁残余、回复 16% MaxHP、发射 12 方向弹幕波、解除无敌并在 16s 后重开
	roomB, _ := newD3TestRoom(t, 104, BossVoidSanctumMapID, []uint64{1})
	bossB := roomB.enemies[0]
	pB := roomB.byUID[1]
	pB.Pos = Vec2{X: 10, Y: 11}
	pB.InvulnTimer = 99

	roomB.damageEnemy(pB.EntityID, pB.UID, bossB, bossB.MaxHP/2+10, bossB.Pos)
	// 先打碎 1 枚，留 2 枚超时
	for _, d := range roomB.destructibles {
		if d.Alive && d.ConfigID == DestructibleConfigVoidCrystal {
			roomB.damageDestructible(pB.EntityID, d, d.HP+10, d.Pos)
			break
		}
	}
	hpBeforeTimeout := bossB.HP
	roomB.projectiles = nil
	bossB.AttackTimer = 99
	bossB.HiveCrystalTimer = 0.02
	roomB.tickBossVoidHiveAI(bossB, pB, 1.0/30.0)

	if bossB.HiveCrystalPhaseActive || bossB.InvulnActive {
		t.Fatalf("timeout must end crystal phase & invuln: active=%v invuln=%v", bossB.HiveCrystalPhaseActive, bossB.InvulnActive)
	}
	wantHeal := int32(math.Round(float64(bossB.MaxHP) * 0.08 * 2.0))
	if gotHeal := bossB.HP - hpBeforeTimeout; gotHeal != wantHeal {
		t.Fatalf("timeout heal with 2 crystals = %d, want %d (16%% of %d)", gotHeal, wantHeal, bossB.MaxHP)
	}
	if len(roomB.projectiles) < 12 {
		t.Fatalf("timeout must fire 12-way void ring barrage, got %d projectiles", len(roomB.projectiles))
	}
	for _, d := range roomB.destructibles {
		if d.ConfigID == DestructibleConfigVoidCrystal && d.Alive {
			t.Fatal("timeout must destroy all remaining crystals")
		}
	}
	// 16s 冷却结束后可重开新一轮水晶阶段
	bossB.HiveCrystalCooldown = 0
	roomB.tickBossVoidHiveAI(bossB, pB, 1.0/30.0)
	if !bossB.HiveCrystalPhaseActive || !bossB.InvulnActive || roomB.countAliveHiveCrystals(bossB) != 3 {
		t.Fatalf("expected VoidHive to reopen crystal phase after 16s cooldown: active=%v invuln=%v alive=%d",
			bossB.HiveCrystalPhaseActive, bossB.InvulnActive, roomB.countAliveHiveCrystals(bossB))
	}
}

func TestD3P1ColossusBoulderBlocksEnemyProjAndIgnoresPlayerDamage(t *testing.T) {
	room, _ := newD3TestRoom(t, 103, BossVoidSanctumMapID, []uint64{1})
	boss := room.enemies[0]
	p := room.byUID[1]
	p.Shield = 0
	p.MaxShield = 0
	p.InvulnTimer = 0
	p.BaseCrit = 0

	// 触发重甲巨像二阶段生成 2 块巨石掩体（204）
	boss.Phase2 = true
	room.onBossEnterPhase2(boss)
	var boulder *DestructibleEntity
	for _, d := range room.destructibles {
		if d.Alive && d.ConfigID == DestructibleConfigColossusBoulder {
			boulder = d
			break
		}
	}
	if boulder == nil {
		t.Fatal("expected ColossusBoulder(204) spawned")
	}

	// 1. 敌方高速普通子弹穿过巨石掩体（线段防穿隧）：命中巨石扣血并销毁，掩体后玩家 0 伤
	p.Pos = Vec2{X: boulder.Pos.X + 2.5, Y: boulder.Pos.Y}
	pHPBefore := p.HP
	boulderHPBefore := boulder.HP
	enemyProj := &ProjectileEntity{
		EntityID:      room.allocEntityID(),
		OwnerID:       boss.EntityID,
		FromPlayer:    false,
		ConfigID:      ProjConfigBoss,
		Pos:           Vec2{X: boulder.Pos.X - 1.2, Y: boulder.Pos.Y},
		Vel:           Vec2{X: 90, Y: 0}, // 单 Tick 位移 3.0u，直接跨越巨石，验证线段碰撞防穿隧
		Speed:         90,
		Facing:        0,
		Damage:        35,
		Radius:        0.2,
		RemainingDist: 20,
		PierceLeft:    1,
	}
	room.projectiles = []*ProjectileEntity{enemyProj}
	room.tickProjectiles(1.0 / 30.0)
	if len(room.projectiles) != 0 {
		t.Fatalf("enemy projectile hitting boulder must be consumed, remaining=%d", len(room.projectiles))
	}
	if p.HP != pHPBefore {
		t.Fatalf("player behind boulder must take 0 damage from enemy projectile: %d -> %d", pHPBefore, p.HP)
	}
	if got := boulderHPBefore - boulder.HP; got != 35 {
		t.Fatalf("boulder damage from enemy projectile = %d, want 35", got)
	}

	// 2. 玩家子弹、光束、近战、AOE 均跳过巨石掩体（204），不误毁己方掩体，但仍正常伤害虚空水晶（203）
	crystalCfg := mustDestructible(DestructibleConfigVoidCrystal)
	crystal := &DestructibleEntity{
		EntityID: room.allocEntityID(),
		ConfigID: crystalCfg.ID,
		Pos:      Vec2{X: boulder.Pos.X + 0.2, Y: boulder.Pos.Y},
		Radius:   crystalCfg.ColliderRadius,
		HP:       crystalCfg.MaxHP,
		MaxHP:    crystalCfg.MaxHP,
		Alive:    true,
	}
	room.destructibles = append(room.destructibles, crystal)

	boulderHPBefore = boulder.HP
	// 2a. 玩家直射弹
	playerProj := &ProjectileEntity{
		EntityID:      room.allocEntityID(),
		OwnerID:       p.EntityID,
		OwnerUID:      p.UID,
		FromPlayer:    true,
		ConfigID:      ProjConfigPistol,
		Pos:           Vec2{X: boulder.Pos.X - 0.5, Y: boulder.Pos.Y},
		Vel:           Vec2{X: 15, Y: 0},
		Speed:         15,
		Facing:        0,
		Damage:        40,
		Radius:        0.2,
		RemainingDist: 10,
		PierceLeft:    1,
	}
	room.projectiles = []*ProjectileEntity{playerProj}
	room.tickProjectiles(1.0 / 30.0)
	if boulder.HP != boulderHPBefore {
		t.Fatalf("player projectile must not damage ColossusBoulder(204): %d -> %d", boulderHPBefore, boulder.HP)
	}

	// 2b. 玩家光束
	p.Pos = Vec2{X: boulder.Pos.X - 3.0, Y: boulder.Pos.Y}
	p.Facing = 0
	laserCfg := room.weaponConfig(WeaponConfigPulseLaser)
	laserCfg.CritRate = 0
	room.performBeamAttack(p, laserCfg)
	if boulder.HP != boulderHPBefore {
		t.Fatalf("player beam must not damage ColossusBoulder(204): %d -> %d", boulderHPBefore, boulder.HP)
	}

	// 2c. 玩家近战
	p.Pos = Vec2{X: boulder.Pos.X - 0.8, Y: boulder.Pos.Y}
	hammerCfg := room.weaponConfig(WeaponConfigQuakeHammer)
	hammerCfg.CritRate = 0
	room.performMeleeAttack(p, hammerCfg)
	if boulder.HP != boulderHPBefore {
		t.Fatalf("player melee must not damage ColossusBoulder(204): %d -> %d", boulderHPBefore, boulder.HP)
	}

	// 2d. 玩家 AOE（重置水晶血量验证 AOE 仅伤水晶而不伤巨石）
	crystal.HP = crystal.MaxHP
	crystal.Alive = true
	crystalHPBefore := crystal.HP
	room.triggerAOEWithCrit(p.EntityID, p.UID, true, boulder.Pos, 2.0, 25, false)
	if boulder.HP != boulderHPBefore {
		t.Fatalf("player AOE must not damage ColossusBoulder(204): %d -> %d", boulderHPBefore, boulder.HP)
	}
	if crystal.HP >= crystalHPBefore {
		t.Fatalf("player AOE should still damage VoidCrystal(203): %d -> %d", crystalHPBefore, crystal.HP)
	}

	// 3. phaseClosed 早退保护
	room.phase = phaseClosed
	room.damageDestructibleWithCrit(boss.EntityID, boulder, 50, boulder.Pos, false)
	if boulder.HP != boulderHPBefore {
		t.Fatalf("damageDestructibleWithCrit must early-return when phaseClosed: %d -> %d", boulderHPBefore, boulder.HP)
	}
}

func TestD3P1PlayerElementStatusMaskSync(t *testing.T) {
	room, _ := newD3TestRoom(t, 102, BossTwinArenaMapID, []uint64{1})
	p := room.byUID[1]
	p.Shield = 0
	p.MaxShield = 0
	p.InvulnTimer = 0
	p.Pos = Vec2{X: 10, Y: 11}

	if mask := p.toProto().ElementStatusMask; mask != 0 {
		t.Fatalf("initial player ElementStatusMask = %d, want 0", mask)
	}

	// 1. 烈焰双子灼烧弹命中玩家 -> ElementStatusMask 含 ELEMENT_STATUS_BURN
	burnProj := &ProjectileEntity{
		OwnerID:         999,
		FromPlayer:      false,
		ElementType:     uint32(knight.ElementStatusFlag_ELEMENT_STATUS_BURN),
		ElementDuration: twinPlayerBurnDuration,
	}
	room.applyEnemyProjectileStatusToPlayer(burnProj, p)
	wantBurn := uint32(knight.ElementStatusFlag_ELEMENT_STATUS_BURN)
	if got := p.toProto().ElementStatusMask; got != wantBurn {
		t.Fatalf("after burn hit ElementStatusMask = %d, want %d", got, wantBurn)
	}

	// 2. 寒霜双子冰冻弹命中玩家 -> ElementStatusMask 同时含 BURN | FREEZE
	freezeProj := &ProjectileEntity{
		OwnerID:         998,
		FromPlayer:      false,
		ElementType:     uint32(knight.ElementStatusFlag_ELEMENT_STATUS_FREEZE),
		ElementDuration: twinPlayerFreezeDuration,
	}
	room.applyEnemyProjectileStatusToPlayer(freezeProj, p)
	wantBoth := uint32(knight.ElementStatusFlag_ELEMENT_STATUS_BURN | knight.ElementStatusFlag_ELEMENT_STATUS_FREEZE)
	if got := p.toProto().ElementStatusMask; got != wantBoth {
		t.Fatalf("after burn+freeze hit ElementStatusMask = %d, want %d", got, wantBoth)
	}

	// 3. 倒地时清零 ElementStatusMask；状态到期后亦归零
	p.Downed = true
	if got := p.toProto().ElementStatusMask; got != 0 {
		t.Fatalf("downed player ElementStatusMask = %d, want 0", got)
	}
	p.Downed = false
	p.PlayerBurnTimer = 0
	p.PlayerFreezeTimer = 0
	if got := p.toProto().ElementStatusMask; got != 0 {
		t.Fatalf("cleared player ElementStatusMask = %d, want 0", got)
	}
}

func TestD3P1TwinsBossKillsDropDedupAndBossIDNormalization(t *testing.T) {
	var finishRep MatchFinishReport
	var finished bool
	sender := newFakeSender()
	room, _ := newRoomOnMap(roomConfig{
		roomID:             915,
		seed:               102, // 冰火双子 103 + 104
		totalMinorStages:   3,
		playerUIDs:         []uint64{1, 2},
		loadedTimeoutTicks: 90,
		snapshotEveryTicks: 1,
		moveSpeed:          DefaultMoveSpeed,
		playerRadius:       DefaultPlayerRadius,
		playerHP:           DefaultPlayerHP,
		uidSender:          sender,
		onMatchFinish: func(rep MatchFinishReport) {
			finishRep = rep
			finished = true
		},
	}, BossTwinArenaMapID)
	room.handleRoomLoaded(1, BossTwinArenaMapID)
	room.handleRoomLoaded(2, BossTwinArenaMapID)

	var flame, frost *EnemyEntity
	for _, e := range room.enemies {
		if e.ConfigID == EnemyConfigBossTwinFlame {
			flame = e
		} else if e.ConfigID == EnemyConfigBossTwinFrost {
			frost = e
		}
	}
	if flame == nil || frost == nil {
		t.Fatalf("expected Twin Flame + Frost, got %+v", room.enemies)
	}

	p1 := room.byUID[1]
	p2 := room.byUID[2]
	room.pickups = nil

	// 1. 回溯恢复双子房时（即使仅剩 104 或 104 排在后），r.bossID 统一归一化为 103
	room.bossID = 0
	curNode := room.floor.CurrentNode()
	room.saveCurrentNodeState()
	room.spawnGridNodeContents(curNode)
	if room.bossID != EnemyConfigBossTwinFlame {
		t.Fatalf("restored twin boss room bossID = %d, want %d (TwinFlame)", room.bossID, EnemyConfigBossTwinFlame)
	}

	// 重新定位恢复后的实体指针
	flame, frost = nil, nil
	for _, e := range room.enemies {
		if e.ConfigID == EnemyConfigBossTwinFlame {
			flame = e
		} else if e.ConfigID == EnemyConfigBossTwinFrost {
			frost = e
		}
	}

	// 2. 击杀第 1 只双子（烈焰）：不计 BossKills，不触发 Boss 武器箱/大药水全套掉落
	room.pickups = nil
	room.damageEnemyWithOptions(p1.EntityID, p1.UID, flame, flame.HP+10, flame.Pos, damageEnemyOptions{BypassReductions: true})
	if p1.BossKills != 0 || p2.BossKills != 0 {
		t.Fatalf("killing first twin must not increment BossKills: p1=%d p2=%d", p1.BossKills, p2.BossKills)
	}
	for _, pk := range room.pickups {
		if pk.ConfigID >= PickupConfigWeaponBase || pk.ConfigID == PickupConfigLargeHealth || pk.ConfigID == PickupConfigLargeEnergy || pk.ConfigID == PickupConfigRestorePotion {
			t.Fatalf("killing first twin must not trigger dropLootForBoss, got pickup config=%d", pk.ConfigID)
		}
	}

	// 仅剩 104 寒霜双子时再次模拟回溯恢复，bossID 仍须归一化为 103
	room.bossID = 0
	room.saveCurrentNodeState()
	room.spawnGridNodeContents(curNode)
	if room.bossID != EnemyConfigBossTwinFlame {
		t.Fatalf("restored twin room with only Frost(104) alive bossID = %d, want %d", room.bossID, EnemyConfigBossTwinFlame)
	}
	for _, e := range room.enemies {
		if e.Alive && e.ConfigID == EnemyConfigBossTwinFrost {
			frost = e
		}
	}

	// 3. 击杀第 2 只双子（寒霜）：全队 BossKills == 1，触发唯一一次 Boss 掉落与胜利结算（BossID == 103）
	room.pickups = nil
	room.damageEnemyWithOptions(p1.EntityID, p1.UID, frost, frost.HP+10, frost.Pos, damageEnemyOptions{BypassReductions: true})
	if p1.BossKills != 1 || p2.BossKills != 1 {
		t.Fatalf("killing both twins must yield BossKills == 1, got p1=%d p2=%d", p1.BossKills, p2.BossKills)
	}
	hasBossWeapon, hasBossPotion := false, false
	for _, pk := range room.pickups {
		if pk.ConfigID >= PickupConfigWeaponBase {
			hasBossWeapon = true
		}
		if pk.ConfigID == PickupConfigLargeHealth || pk.ConfigID == PickupConfigLargeEnergy || pk.ConfigID == PickupConfigRestorePotion {
			hasBossPotion = true
		}
	}
	if !hasBossWeapon || !hasBossPotion {
		t.Fatalf("expected dropLootForBoss weapon & potion on final twin kill, hasWeapon=%v hasPotion=%v pickups=%+v", hasBossWeapon, hasBossPotion, room.pickups)
	}

	room.Tick(time.Second / 30)
	if !finished || finishRep.Outcome != knight.GameOutcome_OUTCOME_VICTORY {
		t.Fatalf("expected VICTORY finish report, finished=%v outcome=%v", finished, finishRep.Outcome)
	}
	if finishRep.BossID != EnemyConfigBossTwinFlame {
		t.Fatalf("MatchFinishReport.BossID = %d, want %d", finishRep.BossID, EnemyConfigBossTwinFlame)
	}
	for _, ps := range finishRep.Players {
		if ps.BossKills != 1 {
			t.Fatalf("MatchFinishReport player uid=%d BossKills = %d, want 1", ps.UID, ps.BossKills)
		}
	}
}

func TestD3P2Wave2EntitySpawnIncludesInitialTotemLink(t *testing.T) {
	room, sender := newD3TestRoom(t, 100, 6, []uint64{1})
	room.enemies = nil
	room.waveWarningActive = true
	room.waveWarningTimer = 0.01
	room.waveWarningSpecs = []EnemySpawnSpec{
		{Pos: Vec2{X: 12, Y: 10}, ConfigID: EnemyConfigLinkTotem},
		{Pos: Vec2{X: 15, Y: 10}, ConfigID: EnemyConfigMelee},
	}
	sender.drain(1)

	room.tickWaveWarning(1.0 / 30.0)

	var spawnEvt *knight.EntitySpawn
	for _, env := range sender.drain(1) {
		if es := env.GetEntitySpawn(); es != nil && len(es.Entities) == 2 {
			spawnEvt = es
		}
	}
	if spawnEvt == nil {
		t.Fatal("expected wave 2 EntitySpawn with 2 entities")
	}
	var totemState, allyState *knight.EntityState
	for _, st := range spawnEvt.Entities {
		switch st.ConfigId {
		case EnemyConfigLinkTotem:
			totemState = st
		case EnemyConfigMelee:
			allyState = st
		}
	}
	if totemState == nil || allyState == nil {
		t.Fatalf("unexpected wave 2 spawn states: %+v", spawnEvt.Entities)
	}
	if totemState.LinkedTargetId != allyState.EntityId {
		t.Fatalf("P2-1 wave 2 EntitySpawn totem LinkedTargetId = %d, want %d", totemState.LinkedTargetId, allyState.EntityId)
	}
	if allyState.BossMechFlags&uint32(knight.BossMechFlag_BOSS_MECH_TOTEM_LINKED) == 0 {
		t.Fatalf("P2-1 wave 2 EntitySpawn ally missing BOSS_MECH_TOTEM_LINKED: flags=%d", allyState.BossMechFlags)
	}
}
