package world

import (
	"math"
	"testing"

	"knight-server/internal/event"

	knight "knight-server/protogen"
)

func newMeleeTestRoom(t *testing.T, weaponID uint32) (*Room, *fakeSender, *PlayerEntity) {
	t.Helper()
	sender := newFakeSender()
	room, _ := newRoomOnMap(roomConfig{
		roomID:             950,
		seed:               12345,
		playerUIDs:         []uint64{1001},
		playerLoadouts:     []event.PlayerLoadout{{UID: 1001, CharacterID: CharacterConfigKnight, WeaponID: weaponID, CharacterLevel: 1}},
		loadedTimeoutTicks: 90,
		snapshotEveryTicks: 30,
		moveSpeed:          DefaultMoveSpeed,
		playerRadius:       DefaultPlayerRadius,
		playerHP:           DefaultPlayerHP,
		uidSender:          sender,
	}, 6) // Fountain Shrine: wide open interior
	room.handleRoomLoaded(1001, 6)
	p := room.byUID[1001]
	p.Pos = Vec2{X: room.mapDef.Width / 2, Y: room.mapDef.Height / 2}
	p.Facing = 0
	p.WeaponCD = 0
	sender.drain(1001)
	return room, sender, p
}

func TestMeleeSlash_SectorHitBackMissAndBulletClear(t *testing.T) {
	room, sender, p := newMeleeTestRoom(t, WeaponConfigIronSword)
	p.BaseCrit = 0
	w := GetWeaponConfig(WeaponConfigIronSword)

	// 前方扇形内敌怪（应命中并被击退）
	front := room.spawnEnemy(EnemySpawnSpec{Pos: Vec2{X: p.Pos.X + 1.4, Y: p.Pos.Y + 0.3}, ConfigID: EnemyConfigMelee})
	front.HP = 200
	front.MaxHP = 200
	frontStartX := front.Pos.X

	// 正后方敌怪（不应命中）
	back := room.spawnEnemy(EnemySpawnSpec{Pos: Vec2{X: p.Pos.X - 1.4, Y: p.Pos.Y}, ConfigID: EnemyConfigMelee})
	back.HP = 200
	back.MaxHP = 200

	// 扇形内敌方子弹（应被清除）+ 友方子弹（不得清除）+ 扇形外敌方子弹（保留）
	enemyBulletIn := room.createProjectile(999, 0, false, ProjConfigEnemy, Vec2{X: p.Pos.X + 1.0, Y: p.Pos.Y + 0.2}, 180, 0, 10, 0.2, 5, 0)
	enemyBulletOut := room.createProjectile(999, 0, false, ProjConfigEnemy, Vec2{X: p.Pos.X - 1.2, Y: p.Pos.Y}, 0, 0, 10, 0.2, 5, 0)
	friendlyBullet := room.createProjectile(p.EntityID, p.UID, true, ProjConfigPistol, Vec2{X: p.Pos.X + 1.0, Y: p.Pos.Y}, 0, 0, 10, 0.2, 10, 0)

	// 能量为 0 仍可挥砍（铁剑 0 耗蓝）
	p.Energy = 0
	room.tryFireWeapon(p)

	// 校验前中后背
	dealtFront := front.MaxHP - front.HP
	if dealtFront != w.Damage && dealtFront != w.Damage*2 {
		t.Fatalf("front enemy dealt=%d, want %d or %d (crit)", dealtFront, w.Damage, w.Damage*2)
	}
	if front.Pos.X <= frontStartX {
		t.Fatalf("expected front enemy knocked back right, startX=%v afterX=%v", frontStartX, front.Pos.X)
	}
	if back.HP != back.MaxHP {
		t.Fatalf("back enemy should not be hit by forward slash, HP=%d/%d", back.HP, back.MaxHP)
	}

	// 校验消弹结果
	hasIn, hasOut, hasFriendly := false, false, false
	for _, proj := range room.projectiles {
		switch proj.EntityID {
		case enemyBulletIn.EntityID:
			hasIn = true
		case enemyBulletOut.EntityID:
			hasOut = true
		case friendlyBullet.EntityID:
			hasFriendly = true
		}
	}
	if hasIn || !hasOut || !hasFriendly {
		t.Fatalf("bullet clear mismatch: in=%v(want false) out=%v(want true) friendly=%v(want true)", hasIn, hasOut, hasFriendly)
	}

	// 校验 MSG_MELEE_EVENT 与 DESPAWN_KILLED 广播
	var gotMelee *knight.MeleeEvent
	gotBulletDespawn := false
	for _, m := range sender.drain(1001) {
		if me := m.GetMeleeEvent(); me != nil {
			gotMelee = me
		}
		if ed := m.GetEntityDespawn(); ed != nil && ed.Reason == knight.DespawnReason_DESPAWN_KILLED {
			for _, id := range ed.EntityIds {
				if id == enemyBulletIn.EntityID {
					gotBulletDespawn = true
				}
			}
		}
	}
	if gotMelee == nil {
		t.Fatal("expected MSG_MELEE_EVENT broadcast")
	}
	if gotMelee.AttackStyle != knight.MeleeAttackStyle_MELEE_STYLE_SLASH ||
		gotMelee.WeaponId != WeaponConfigIronSword ||
		gotMelee.AttackerId != p.EntityID ||
		math.Abs(float64(gotMelee.Range-w.Range)) > 1e-4 ||
		math.Abs(float64(gotMelee.ArcOrWidth-w.MeleeArcDeg)) > 1e-4 ||
		gotMelee.DestroyedBullets != 1 {
		t.Fatalf("unexpected MeleeEvent: %+v", gotMelee)
	}
	if !gotBulletDespawn {
		t.Fatal("expected DESPAWN_KILLED for cleared enemy bullet")
	}
}

func TestMeleeSlash_PointBlankAndOreHit(t *testing.T) {
	room, _, p := newMeleeTestRoom(t, WeaponConfigLightsaberBlue)
	w := GetWeaponConfig(WeaponConfigLightsaberBlue)

	// 贴脸稍微偏斜的敌怪（计入碰撞半径容差后不应漏判）
	closeEnemy := room.spawnEnemy(EnemySpawnSpec{Pos: Vec2{X: p.Pos.X + 0.05, Y: p.Pos.Y + 0.25}, ConfigID: EnemyConfigMelee})
	closeEnemy.HP = 200
	closeEnemy.MaxHP = 200

	// 扇形内的矿石
	ore := &DestructibleEntity{
		EntityID: room.allocEntityID(),
		ConfigID: DestructibleConfigGoldOre,
		Pos:      Vec2{X: p.Pos.X + 1.5, Y: p.Pos.Y},
		Radius:   0.5,
		HP:       100,
		MaxHP:    100,
		Alive:    true,
	}
	room.destructibles = append(room.destructibles, ore)

	p.Energy = 0
	room.tryFireWeapon(p)

	if closeEnemy.HP >= closeEnemy.MaxHP {
		t.Fatalf("point-blank enemy should be hit with radius tolerance, HP=%d/%d", closeEnemy.HP, closeEnemy.MaxHP)
	}
	if ore.HP >= ore.MaxHP {
		t.Fatalf("ore inside slash sector should take damage, HP=%d/%d", ore.HP, ore.MaxHP)
	}
	if p.WeaponCD != w.CooldownSec {
		t.Fatalf("WeaponCD = %v, want %v", p.WeaponCD, w.CooldownSec)
	}
}

func TestMeleeThrust_OBBPierceLungeWallSafeAndKnockbackWallSafe(t *testing.T) {
	room, sender, p := newMeleeTestRoom(t, WeaponConfigKnightLance)
	w := GetWeaponConfig(WeaponConfigKnightLance)

	// 1. 直线穿透 OBB 内多名敌怪，并忽略侧向矩形外敌怪
	e1 := room.spawnEnemy(EnemySpawnSpec{Pos: Vec2{X: p.Pos.X + 1.0, Y: p.Pos.Y}, ConfigID: EnemyConfigMelee})
	e2 := room.spawnEnemy(EnemySpawnSpec{Pos: Vec2{X: p.Pos.X + 2.4, Y: p.Pos.Y + 0.2}, ConfigID: EnemyConfigMelee})
	side := room.spawnEnemy(EnemySpawnSpec{Pos: Vec2{X: p.Pos.X + 1.2, Y: p.Pos.Y + 1.5}, ConfigID: EnemyConfigMelee})
	for _, e := range []*EnemyEntity{e1, e2, side} {
		e.HP = 200
		e.MaxHP = 200
	}

	startX := p.Pos.X
	p.Energy = 0
	room.tryFireWeapon(p)

	if p.Pos.X <= startX {
		t.Fatalf("expected forward lunge on KnightLance thrust, startX=%v afterX=%v", startX, p.Pos.X)
	}
	if e1.HP >= e1.MaxHP || e2.HP >= e2.MaxHP {
		t.Fatalf("OBB thrust should pierce both e1(%d/%d) and e2(%d/%d)", e1.HP, e1.MaxHP, e2.HP, e2.MaxHP)
	}
	if side.HP != side.MaxHP {
		t.Fatalf("side enemy outside OBB should not be hit, HP=%d/%d", side.HP, side.MaxHP)
	}

	var gotMelee *knight.MeleeEvent
	for _, m := range sender.drain(1001) {
		if me := m.GetMeleeEvent(); me != nil {
			gotMelee = me
		}
	}
	if gotMelee == nil || gotMelee.AttackStyle != knight.MeleeAttackStyle_MELEE_STYLE_THRUST ||
		math.Abs(float64(gotMelee.ArcOrWidth-w.MeleeHalfWidth*2)) > 1e-4 {
		t.Fatalf("unexpected thrust MeleeEvent: %+v", gotMelee)
	}

	// 2. 贴墙前冲不得穿出房间右边界；敌怪贴墙受击退不得穿墙
	p.WeaponCD = 0
	p.Facing = 0
	p.Pos = Vec2{X: room.geom.Width - room.playerRadius - 0.05, Y: room.geom.Height / 2}
	wallEnemy := room.spawnEnemy(EnemySpawnSpec{Pos: Vec2{X: room.geom.Width - 0.5, Y: room.geom.Height / 2}, ConfigID: EnemyConfigMelee})
	wallEnemy.HP = 200
	wallEnemy.MaxHP = 200
	wallEnemy.Pos = resolveCollisions(wallEnemy.Pos, wallEnemy.Radius, room.geom)

	room.tryFireWeapon(p)
	if p.Pos.X+room.playerRadius > room.geom.Width+1e-4 {
		t.Fatalf("lunge penetrated right wall: p.Pos=%+v width=%v", p.Pos, room.geom.Width)
	}
	if wallEnemy.Pos.X+wallEnemy.Radius > room.geom.Width+1e-4 {
		t.Fatalf("knockback pushed enemy through right wall: pos=%+v radius=%v width=%v", wallEnemy.Pos, wallEnemy.Radius, room.geom.Width)
	}
}

func TestMeleeThrust_ThunderSpearEnergyCostAndCritChainLightning(t *testing.T) {
	t.Cleanup(ResetConfigRegistryForTest)
	ResetConfigRegistryForTest()

	// 强制雷电长矛 100% 暴击以确定性验证连锁电击与非递归行为
	snap, err := DefaultConfigRegistry().ApplyOverrides([]ConfigOverrideEntry{
		{
			Scope:   ConfigScopeWeapon,
			ItemKey: "14",
			Patch:   map[string]any{"crit_rate": 1.0},
		},
	})
	if err != nil {
		t.Fatalf("override ThunderSpear crit_rate: %v", err)
	}

	room, sender, p := newMeleeTestRoom(t, WeaponConfigThunderSpear)
	room.cfgSnap = snap
	w := room.weaponConfig(WeaponConfigThunderSpear)

	// 1. 0 能量禁止雷电长矛攻击（EnergyCost=1）
	p.Energy = 0
	room.tryFireWeapon(p)
	if p.WeaponCD != 0 || p.Energy != 0 {
		t.Fatalf("ThunderSpear must require 1 energy: cd=%v energy=%d", p.WeaponCD, p.Energy)
	}

	// 2. 主目标在 OBB 内；次目标在 OBB 外但在主目标 ChainRadius(2.0) 内；
	//    第三目标在次目标附近但超出主目标 ChainRadius（严禁递归连锁）
	primary := room.spawnEnemy(EnemySpawnSpec{Pos: Vec2{X: p.Pos.X + 1.8, Y: p.Pos.Y}, ConfigID: EnemyConfigMelee})
	neighbor := room.spawnEnemy(EnemySpawnSpec{Pos: Vec2{X: p.Pos.X + 1.8, Y: p.Pos.Y + 1.6}, ConfigID: EnemyConfigMelee})
	far := room.spawnEnemy(EnemySpawnSpec{Pos: Vec2{X: p.Pos.X + 1.8, Y: p.Pos.Y + 3.2 + 0.6}, ConfigID: EnemyConfigMelee})
	for _, e := range []*EnemyEntity{primary, neighbor, far} {
		e.HP = 500
		e.MaxHP = 500
	}

	p.Energy = 5
	room.tryFireWeapon(p)
	if p.Energy != 4 {
		t.Fatalf("ThunderSpear should consume 1 energy, got %d", p.Energy)
	}

	wantCritDmg := ScaleDamage(w.Damage, 2.0)
	wantChainDmg := ScaleDamage(wantCritDmg, 0.5)
	if primary.MaxHP-primary.HP != wantCritDmg {
		t.Fatalf("primary dealt=%d, want crit=%d", primary.MaxHP-primary.HP, wantCritDmg)
	}
	if neighbor.MaxHP-neighbor.HP != wantChainDmg {
		t.Fatalf("neighbor chain dealt=%d, want %d", neighbor.MaxHP-neighbor.HP, wantChainDmg)
	}
	if far.HP != far.MaxHP {
		t.Fatalf("far enemy must NOT take recursive chain lightning, HP=%d/%d", far.HP, far.MaxHP)
	}

	var primaryEvent, neighborEvent *knight.DamageEvent
	for _, m := range sender.drain(1001) {
		if de := m.GetDamageEvent(); de != nil {
			if de.TargetId == primary.EntityID {
				primaryEvent = de
			} else if de.TargetId == neighbor.EntityID {
				neighborEvent = de
			}
		}
	}
	if primaryEvent == nil || !primaryEvent.IsCrit {
		t.Fatalf("expected primary DamageEvent.IsCrit=true, got %+v", primaryEvent)
	}
	if neighborEvent == nil || neighborEvent.IsCrit || neighborEvent.Damage != wantChainDmg {
		t.Fatalf("expected neighbor DamageEvent{Damage:%d, IsCrit:false}, got %+v", wantChainDmg, neighborEvent)
	}
}

func TestMeleeKnockback_BossReduced(t *testing.T) {
	room, _, p := newMeleeTestRoom(t, WeaponConfigIronSword)
	w := GetWeaponConfig(WeaponConfigIronSword)

	boss := room.spawnEnemy(EnemySpawnSpec{Pos: Vec2{X: p.Pos.X + 1.5, Y: p.Pos.Y}, ConfigID: BossConfigLord, IsBoss: true})
	boss.HP = 1000
	boss.MaxHP = 1000
	startX := boss.Pos.X

	room.tryFireWeapon(p)
	moved := boss.Pos.X - startX
	want := w.KnockbackForce * 0.25
	if math.Abs(float64(moved-want)) > 1e-3 {
		t.Fatalf("boss knockback moved=%v, want %v (0.25x)", moved, want)
	}
}

func TestMeleeKnockback_ThinInteriorWallNoTunnelingAndDistanceCap(t *testing.T) {
	t.Cleanup(ResetConfigRegistryForTest)
	ResetConfigRegistryForTest()

	room, _, p := newMeleeTestRoom(t, WeaponConfigIronSword)
	// 在宽敞室内中央放置一堵 1 格厚垂直薄隔墙 [12, 4, 13, 12]
	thinWall := Rect{MinX: 12, MinY: 4, MaxX: 13, MaxY: 12}
	room.geom.Walls = append(room.geom.Walls, thinWall)

	// 1. 直接验证低/高/极端击退均不得穿透 1 格薄墙（子步 <= 0.25u）
	for _, force := range []float32{1.2, 6.0, 50.0, 100.0} {
		e := room.spawnEnemy(EnemySpawnSpec{Pos: Vec2{X: 11.4, Y: 8.0}, ConfigID: EnemyConfigMelee})
		e.HP = 500
		e.MaxHP = 500
		e.Pos = resolveCollisions(e.Pos, e.Radius, room.geom)

		room.applyKnockback(e, Vec2{X: 1, Y: 0}, force)
		if e.Pos.X+e.Radius > thinWall.MinX+1e-4 {
			t.Fatalf("force=%v tunneled enemy through 1-tile thin wall: pos=%+v radius=%v wallMinX=%v",
				force, e.Pos, e.Radius, thinWall.MinX)
		}
	}

	// 2. 通过实战近战路径验证热更极高 knockback_force 也不会把贴墙敌怪打到墙另一侧
	snap, err := DefaultConfigRegistry().ApplyOverrides([]ConfigOverrideEntry{
		{Scope: ConfigScopeWeapon, ItemKey: "11", Patch: map[string]any{"knockback_force": 100.0}},
	})
	if err != nil {
		t.Fatalf("override IronSword knockback_force: %v", err)
	}
	room.cfgSnap = snap
	p.Pos = Vec2{X: 10.2, Y: 8.0}
	p.Facing = 0
	p.WeaponCD = 0
	meleeTarget := room.spawnEnemy(EnemySpawnSpec{Pos: Vec2{X: 11.5, Y: 8.0}, ConfigID: EnemyConfigMelee})
	meleeTarget.HP = 500
	meleeTarget.MaxHP = 500
	meleeTarget.Pos = resolveCollisions(meleeTarget.Pos, meleeTarget.Radius, room.geom)

	room.tryFireWeapon(p)
	if meleeTarget.Pos.X+meleeTarget.Radius > thinWall.MinX+1e-4 {
		t.Fatalf("melee hit with knockback_force=100 tunneled enemy through thin wall: pos=%+v radius=%v wallMinX=%v",
			meleeTarget.Pos, meleeTarget.Radius, thinWall.MinX)
	}

	// 3. 空旷区域击退距离被钳制在 <= 8.0u
	room.geom.Walls = room.geom.Walls[:len(room.geom.Walls)-1]
	openEnemy := room.spawnEnemy(EnemySpawnSpec{Pos: Vec2{X: 3.0, Y: 8.0}, ConfigID: EnemyConfigMelee})
	openEnemy.HP = 500
	openEnemy.MaxHP = 500
	startX := openEnemy.Pos.X
	room.applyKnockback(openEnemy, Vec2{X: 1, Y: 0}, 50.0)
	moved := openEnemy.Pos.X - startX
	if moved > knockbackMaxDistance+1e-3 {
		t.Fatalf("knockback distance not capped: moved=%v, max=%v", moved, knockbackMaxDistance)
	}
	if math.Abs(float64(moved-knockbackMaxDistance)) > 1e-3 {
		t.Fatalf("expected capped knockback moved=%v, want %v", moved, knockbackMaxDistance)
	}
}

func TestMeleeThrust_LungePathNoGapHit(t *testing.T) {
	room, sender, p := newMeleeTestRoom(t, WeaponConfigKnightLance)
	p.BaseCrit = 0
	w := GetWeaponConfig(WeaponConfigKnightLance)
	startX := p.Pos.X

	// 敌怪与敌方子弹紧贴在突进前正前方 0.3u（突进 0.65u 后会落在玩家背后）
	closeEnemy := room.spawnEnemy(EnemySpawnSpec{Pos: Vec2{X: startX + 0.3, Y: p.Pos.Y}, ConfigID: EnemyConfigMelee})
	closeEnemy.HP = 200
	closeEnemy.MaxHP = 200
	closeBullet := room.createProjectile(999, 0, false, ProjConfigEnemy, Vec2{X: startX + 0.25, Y: p.Pos.Y}, 180, 0, 10, 0.15, 5, 0)

	// 超出突进后枪尖最远点（startX + 0.65 + 2.00 = startX + 2.65）的敌怪不得命中
	beyondEnemy := room.spawnEnemy(EnemySpawnSpec{Pos: Vec2{X: startX + w.LungeDistance + w.Range + 0.8, Y: p.Pos.Y}, ConfigID: EnemyConfigMelee})
	beyondEnemy.HP = 200
	beyondEnemy.MaxHP = 200

	p.Energy = 0
	room.tryFireWeapon(p)

	if math.Abs(float64((p.Pos.X-startX)-w.LungeDistance)) > 1e-3 {
		t.Fatalf("lunge distance=%v, want %v", p.Pos.X-startX, w.LungeDistance)
	}
	if closeEnemy.HP >= closeEnemy.MaxHP {
		t.Fatalf("enemy along lunge path (behind post-lunge pos) must still be hit: HP=%d/%d", closeEnemy.HP, closeEnemy.MaxHP)
	}
	if beyondEnemy.HP != beyondEnemy.MaxHP {
		t.Fatalf("enemy beyond post-lunge reach must NOT be hit: HP=%d/%d", beyondEnemy.HP, beyondEnemy.MaxHP)
	}
	for _, proj := range room.projectiles {
		if proj.EntityID == closeBullet.EntityID {
			t.Fatal("enemy bullet along lunge path must be destroyed")
		}
	}
	var gotMelee *knight.MeleeEvent
	for _, m := range sender.drain(1001) {
		if me := m.GetMeleeEvent(); me != nil {
			gotMelee = me
		}
	}
	if gotMelee == nil || gotMelee.DestroyedBullets != 1 || math.Abs(float64(gotMelee.PosX-p.Pos.X)) > 1e-4 {
		t.Fatalf("unexpected MeleeEvent after lunge: %+v (p.Pos=%+v)", gotMelee, p.Pos)
	}
}

func TestMeleeSlash_ArcDiffIronSwordVsLightsaber(t *testing.T) {
	// 在 60° 偏角、距离 1.1u 处放置极小碰撞半径目标：
	// 105° 铁剑半角 52.5° 不应命中；150° 光剑·蓝半角 75° 必须命中。
	rad60 := 60.0 * math.Pi / 180.0
	offset := Vec2{X: float32(math.Cos(rad60) * 1.1), Y: float32(math.Sin(rad60) * 1.1)}

	roomSword, _, pSword := newMeleeTestRoom(t, WeaponConfigIronSword)
	eSword := roomSword.spawnEnemy(EnemySpawnSpec{Pos: Vec2{X: pSword.Pos.X + offset.X, Y: pSword.Pos.Y + offset.Y}, ConfigID: EnemyConfigMelee})
	eSword.Radius = 0.05
	eSword.HP = 200
	eSword.MaxHP = 200
	roomSword.tryFireWeapon(pSword)
	if eSword.HP != eSword.MaxHP {
		t.Fatalf("105-deg IronSword should miss tiny target at 60-deg offset, HP=%d/%d", eSword.HP, eSword.MaxHP)
	}

	roomSaber, _, pSaber := newMeleeTestRoom(t, WeaponConfigLightsaberBlue)
	eSaber := roomSaber.spawnEnemy(EnemySpawnSpec{Pos: Vec2{X: pSaber.Pos.X + offset.X, Y: pSaber.Pos.Y + offset.Y}, ConfigID: EnemyConfigMelee})
	eSaber.Radius = 0.05
	eSaber.HP = 200
	eSaber.MaxHP = 200
	roomSaber.tryFireWeapon(pSaber)
	if eSaber.HP >= eSaber.MaxHP {
		t.Fatalf("150-deg LightsaberBlue should hit target at 60-deg offset, HP=%d/%d", eSaber.HP, eSaber.MaxHP)
	}
}
