package world

import (
	"math"
	"slices"
	"testing"

	"knight-server/internal/event"

	knight "knight-server/protogen"
)

func TestSweepCircleAgainstWalls_ExactContactAndNoTunneling(t *testing.T) {
	geom := CollisionGeom{
		Width:  30,
		Height: 20,
		Walls: []Rect{
			{MinX: 15, MinY: 8, MaxX: 20, MaxY: 9}, // 1-tile 水平薄墙（与 Room_001 一致）
		},
	}

	// 1. 步枪子弹以紧凑碰墙半径 (0.06) 垂直向上射向水平墙 [15,8,20,9]
	wallR := projectileWallRadius(0.25)
	if wallR != projectileWallRadiusMax {
		t.Fatalf("projectileWallRadius(0.25) = %v, want %v", wallR, projectileWallRadiusMax)
	}
	hitPos, hit := sweepCircleAgainstWalls(Vec2{X: 17.5, Y: 7.4}, Vec2{X: 17.5, Y: 8.2}, wallR, geom)
	if !hit {
		t.Fatal("expected swept collision against horizontal wall")
	}
	wantY := float32(8.0) - wallR
	if math.Abs(float64(hitPos.Y-wantY)) > 1e-4 || math.Abs(float64(hitPos.X-17.5)) > 1e-4 {
		t.Fatalf("hitPos = %+v, want (17.5, %.4f)", hitPos, wantY)
	}

	// 2. 高速狙击弹单步横穿整堵 1-tile 墙（从 y=7.6 直跳到 y=9.4）也必须被精确截停在墙面，不得穿墙
	sniperHitPos, sniperHit := sweepCircleAgainstWalls(Vec2{X: 17.5, Y: 7.6}, Vec2{X: 17.5, Y: 9.4}, wallR, geom)
	if !sniperHit {
		t.Fatal("high-speed sniper shot tunneled through 1-tile wall")
	}
	if math.Abs(float64(sniperHitPos.Y-wantY)) > 1e-4 {
		t.Fatalf("sniper hitPos = %+v, want Y=%.4f", sniperHitPos, wantY)
	}

	// 3. 擦墙平行射击：离墙 0.15 tile（约 5px 视觉间隙，小于旧 proj.Radius=0.25）不应被墙提前吞噬
	endPos, grazed := sweepCircleAgainstWalls(Vec2{X: 14.0, Y: 7.85}, Vec2{X: 21.0, Y: 7.85}, wallR, geom)
	if grazed {
		t.Fatalf("parallel grazing shot at 0.15 tiles from wall should not hit wall, got hit at %+v", endPos)
	}
}

func TestProjectileWallCollision_PointBlankDoesNotSpawnPastThinWall(t *testing.T) {
	sender := newFakeSender()
	room, _ := newRoomOnMap(roomConfig{
		roomID:             901,
		seed:               42,
		playerUIDs:         []uint64{1001},
		loadedTimeoutTicks: 90,
		snapshotEveryTicks: 2,
		moveSpeed:          DefaultMoveSpeed,
		playerRadius:       DefaultPlayerRadius,
		playerHP:           DefaultPlayerHP,
		uidSender:          sender,
	}, 1) // Room_001 含 1-tile 水平墙 [15,8,20,9]
	room.handleRoomLoaded(1001, 1)

	p := room.byUID[1001]
	// 贴着水平墙下沿站位并垂直朝墙内射击
	p.Pos = Vec2{X: 17.5, Y: 8.0 - DefaultPlayerRadius - 0.01}
	p.Facing = 90

	w := GetWeaponConfig(WeaponConfigRifle)
	proj := room.createProjectileWithPierce(p.EntityID, p.UID, true, w.ProjConfigID, p.Pos, p.Facing, w.ProjSpeed, w.Range, w.ProjRadius, w.Damage, 0, 1)
	if proj.Pos.Y > 8.0 {
		t.Fatalf("point-blank projectile spawned past wall face: pos=%+v", proj.Pos)
	}

	room.tickProjectiles(1.0 / 30.0)
	if slices.Contains(room.projectiles, proj) {
		t.Fatalf("point-blank shot into wall should despawn on first tick, pos=%+v", proj.Pos)
	}
	if proj.Pos.Y > 8.0 {
		t.Fatalf("despawn pos penetrated wall: %+v", proj.Pos)
	}
}

func TestSweepCircleAgainstWallsWithNormal_FacesAndCorner(t *testing.T) {
	geom := CollisionGeom{
		Width:  20,
		Height: 16,
		Walls: []Rect{
			{MinX: 10, MinY: 6, MaxX: 12, MaxY: 8},
		},
	}
	const r float32 = 0.06

	// 1. 房间左边界 -> (+1, 0)
	_, nLeft, ok := sweepCircleAgainstWallsWithNormal(Vec2{X: 1, Y: 8}, Vec2{X: -1, Y: 8}, r, geom)
	if !ok || math.Abs(float64(nLeft.X-1)) > 1e-4 || math.Abs(float64(nLeft.Y)) > 1e-4 {
		t.Fatalf("left bound normal = %+v (ok=%v), want (1,0)", nLeft, ok)
	}
	// 2. 房间上边界 -> (0, -1)
	_, nTop, ok := sweepCircleAgainstWallsWithNormal(Vec2{X: 5, Y: 15}, Vec2{X: 5, Y: 17}, r, geom)
	if !ok || math.Abs(float64(nTop.X)) > 1e-4 || math.Abs(float64(nTop.Y+1)) > 1e-4 {
		t.Fatalf("top bound normal = %+v (ok=%v), want (0,-1)", nTop, ok)
	}
	// 3. AABB 底边 -> (0, -1)
	_, nBox, ok := sweepCircleAgainstWallsWithNormal(Vec2{X: 11, Y: 5}, Vec2{X: 11, Y: 7}, r, geom)
	if !ok || math.Abs(float64(nBox.X)) > 1e-4 || math.Abs(float64(nBox.Y+1)) > 1e-4 {
		t.Fatalf("AABB bottom normal = %+v (ok=%v), want (0,-1)", nBox, ok)
	}
	// 4. 贴角双轴命中房间左下角 (r, r) -> 归一化 (-1)? 不，指向房间内 (+√2/2, +√2/2)
	_, nCorner, ok := sweepCircleAgainstWallsWithNormal(Vec2{X: 2, Y: 2}, Vec2{X: -2 + 2*r, Y: -2 + 2*r}, r, geom)
	invSqrt2 := float32(1.0 / math.Sqrt2)
	if !ok || math.Abs(float64(nCorner.X-invSqrt2)) > 1e-3 || math.Abs(float64(nCorner.Y-invSqrt2)) > 1e-3 {
		t.Fatalf("corner normal = %+v (ok=%v), want (%.3f, %.3f)", nCorner, ok, invSqrt2, invSqrt2)
	}
}

func TestProjectileBounce_ReflectsTwiceThenDespawns(t *testing.T) {
	sender := newFakeSender()
	room, _ := newRoomOnMap(roomConfig{
		roomID:             902,
		seed:               99,
		playerUIDs:         []uint64{1001},
		playerLoadouts:     []event.PlayerLoadout{{UID: 1001, CharacterID: CharacterConfigKnight, WeaponID: WeaponConfigPlasma, CharacterLevel: 1}},
		loadedTimeoutTicks: 90,
		snapshotEveryTicks: 30,
		moveSpeed:          DefaultMoveSpeed,
		playerRadius:       DefaultPlayerRadius,
		playerHP:           DefaultPlayerHP,
		uidSender:          sender,
	}, 6)
	room.handleRoomLoaded(1001, 6)
	p := room.byUID[1001]

	// 发射向右撞墙反弹的等离子弹（BounceCount=2），Map 6 内部通道为 X∈[1,19]，从 X=18.2 向右撞向 X=19 墙面
	proj := room.createProjectileWithPierce(p.EntityID, p.UID, true, ProjConfigPlasma, Vec2{X: 18.2, Y: 8}, 0, 20, 60, 0.2, 26, 0, 1)
	proj.BounceLeft = 2
	proj.HitEntities = make(map[uint32]struct{})
	proj.HitEntities[777] = struct{}{} // 模拟反弹前已命中某实体

	room.tickProjectiles(1.0 / 30.0)
	if len(room.projectiles) != 1 || proj.BounceLeft != 1 {
		t.Fatalf("expected projectile alive after 1st bounce: count=%d bounceLeft=%d", len(room.projectiles), proj.BounceLeft)
	}
	if proj.Vel.X >= 0 {
		t.Fatalf("expected X velocity reflected negative after right wall bounce, got %+v", proj.Vel)
	}
	if len(proj.HitEntities) != 0 {
		t.Fatalf("expected HitEntities cleared on bounce, got %v", proj.HitEntities)
	}

	// 将弹道移到左墙 X=1 附近触发第 2 次反弹
	proj.Pos = Vec2{X: 1.4, Y: 8}
	room.tickProjectiles(1.0 / 30.0)
	if len(room.projectiles) != 1 || proj.BounceLeft != 0 {
		t.Fatalf("expected projectile alive after 2nd bounce: count=%d bounceLeft=%d", len(room.projectiles), proj.BounceLeft)
	}
	if proj.Vel.X <= 0 {
		t.Fatalf("expected X velocity reflected positive after left wall bounce, got %+v", proj.Vel)
	}

	// 再次碰右墙 X=19（BounceLeft==0）必须触发销毁（DESPAWN_LIFETIME_END）
	sender.drain(1001)
	proj.Pos = Vec2{X: 18.6, Y: 8}
	room.tickProjectiles(1.0 / 30.0)
	if len(room.projectiles) != 0 {
		t.Fatalf("expected projectile despawned after bounces exhausted, remaining=%d", len(room.projectiles))
	}
	gotLifetime := false
	for _, m := range sender.drain(1001) {
		if ed := m.GetEntityDespawn(); ed != nil && ed.Reason == knight.DespawnReason_DESPAWN_LIFETIME_END {
			if slices.Contains(ed.EntityIds, proj.EntityID) {
				gotLifetime = true
			}
		}
	}
	if !gotLifetime {
		t.Fatal("expected DESPAWN_LIFETIME_END when bounce exhausted")
	}
}

func TestRangedInaccuracyCritAndHoming(t *testing.T) {
	t.Cleanup(ResetConfigRegistryForTest)
	ResetConfigRegistryForTest()

	// 1. 加特林双发叠加 spread=8 和 inaccuracy=18：多次射击角度应当出现偏离对称面的散布
	sender := newFakeSender()
	room, _ := newRoomOnMap(roomConfig{
		roomID:             903,
		seed:               2026,
		playerUIDs:         []uint64{1001},
		playerLoadouts:     []event.PlayerLoadout{{UID: 1001, CharacterID: CharacterConfigRanger, WeaponID: WeaponConfigGatling, CharacterLevel: 1}},
		loadedTimeoutTicks: 90,
		snapshotEveryTicks: 30,
		moveSpeed:          DefaultMoveSpeed,
		playerRadius:       DefaultPlayerRadius,
		playerHP:           DefaultPlayerHP,
		uidSender:          sender,
	}, 6)
	room.handleRoomLoaded(1001, 6)
	p := room.byUID[1001]
	if math.Abs(float64(p.BaseCrit-0.20)) > 1e-4 {
		t.Fatalf("Ranger BaseCrit = %v, want 0.20", p.BaseCrit)
	}
	p.Pos = Vec2{X: 10, Y: 10}
	p.Facing = 0
	p.Energy = 100
	sawJitter := false
	for i := 0; i < 10; i++ {
		p.WeaponCD = 0
		room.projectiles = nil
		room.tryFireWeapon(p)
		if len(room.projectiles) != 2 {
			t.Fatalf("Gatling expected 2 pellets, got %d", len(room.projectiles))
		}
		if math.Abs(float64(room.projectiles[0].Facing+4)) > 1e-3 || math.Abs(float64(room.projectiles[1].Facing-4)) > 1e-3 {
			sawJitter = true
		}
	}
	if !sawJitter {
		t.Fatal("expected inaccuracy jitter on Gatling shots")
	}

	// 2. 暴击 2x 伤害与 DamageEvent.IsCrit 透传（含 triggerAOE）
	snap, err := DefaultConfigRegistry().ApplyOverrides([]ConfigOverrideEntry{
		{Scope: ConfigScopeWeapon, ItemKey: "4", Patch: map[string]any{"crit_rate": 1.0, "inaccuracy_deg": 0.0}},
	})
	if err != nil {
		t.Fatalf("override Grenade: %v", err)
	}
	room.cfgSnap = snap
	p.WeaponID = WeaponConfigGrenade
	p.WeaponCD = 0
	room.projectiles = nil
	sender.drain(1001)

	e := room.spawnEnemy(EnemySpawnSpec{Pos: Vec2{X: 12, Y: 10}, ConfigID: EnemyConfigMelee})
	e.HP = 500
	e.MaxHP = 500
	room.tryFireWeapon(p)
	if len(room.projectiles) != 1 || !room.projectiles[0].IsCrit {
		t.Fatalf("expected crit grenade projectile, got %+v", room.projectiles)
	}
	wantCrit := ScaleDamage(room.weaponConfig(WeaponConfigGrenade).Damage, 2.0)
	if room.projectiles[0].Damage != wantCrit {
		t.Fatalf("crit grenade damage=%d, want %d", room.projectiles[0].Damage, wantCrit)
	}
	for i := 0; i < 15; i++ {
		room.tickProjectiles(1.0 / 30.0)
	}
	gotCritAOE := false
	for _, m := range sender.drain(1001) {
		if de := m.GetDamageEvent(); de != nil && de.TargetId == e.EntityID && de.IsCrit && de.Damage == wantCrit {
			gotCritAOE = true
		}
	}
	if !gotCritAOE {
		t.Fatal("expected triggerAOE to propagate IsCrit=true and 2x damage")
	}

	// 3. 元素法杖追踪转向（角速度受限于 HomingTurnRateDeg * dtSec）
	p.WeaponID = WeaponConfigElementStaff
	p.WeaponCD = 0
	p.Facing = 0
	room.projectiles = nil
	e.Alive = true
	e.HP = 500
	e.Pos = Vec2{X: 14, Y: 14} // 位于 +45° 方向
	room.tryFireWeapon(p)
	if len(room.projectiles) != 3 {
		t.Fatalf("ElementStaff expected 3 orbs, got %d", len(room.projectiles))
	}
	orb := room.projectiles[1]
	beforeFacing := orb.Facing
	dt := float32(1.0 / 30.0)
	room.tickProjectiles(dt)
	delta := orb.Facing - beforeFacing
	if delta <= 0 || delta > orb.HomingTurnRateDeg*dt+1e-3 {
		t.Fatalf("expected bounded positive homing turn, before=%v after=%v max=%v", beforeFacing, orb.Facing, orb.HomingTurnRateDeg*dt)
	}
}

func TestConfigRegistry_All14WeaponsAndC3HotReloadFields(t *testing.T) {
	t.Cleanup(ResetConfigRegistryForTest)
	ResetConfigRegistryForTest()

	all := AllWeapons()
	if len(all) != 23 {
		t.Fatalf("expected 23 weapons, got %d", len(all))
	}

	reg := DefaultConfigRegistry()
	snap, err := reg.ApplyOverrides([]ConfigOverrideEntry{
		{
			Scope:   ConfigScopeWeapon,
			ItemKey: "14",
			Patch: map[string]any{
				"projectile_speed":     0.0,
				"pellet_count":         0,
				"inaccuracy_deg":       2.5,
				"crit_rate":            0.5,
				"bounce_count":         1,
				"can_destroy_bullets":  false,
				"melee_arc_deg":        120.0,
				"melee_half_width":     0.75,
				"lunge_distance":       0.6,
				"knockback_force":      1.5,
				"chain_radius":         3.0,
				"homing_turn_rate_deg": 45.0,
			},
		},
	})
	if err != nil {
		t.Fatalf("ApplyOverrides C3 weapon fields failed: %v", err)
	}
	w14 := snap.Weapons[WeaponConfigThunderSpear]
	if w14.ProjSpeed != 0 || w14.PelletCount != 0 || w14.InaccuracyDeg != 2.5 || w14.CritRate != 0.5 ||
		w14.BounceCount != 1 || w14.CanDestroyBullets || w14.MeleeArcDeg != 120 || w14.MeleeHalfWidth != 0.75 ||
		w14.LungeDistance != 0.6 || w14.KnockbackForce != 1.5 || w14.ChainRadius != 3.0 || w14.HomingTurnRateDeg != 45 {
		t.Fatalf("C3 fields not preserved after hot reload: %+v", w14)
	}
}

func TestEnemyProjectile_IgnoresMeleeWeaponMuzzleOffset(t *testing.T) {
	sender := newFakeSender()
	room, _ := newRoomOnMap(roomConfig{
		roomID:             904,
		seed:               77,
		playerUIDs:         []uint64{1001},
		playerLoadouts:     []event.PlayerLoadout{{UID: 1001, CharacterID: CharacterConfigKnight, WeaponID: WeaponConfigRifle, CharacterLevel: 1}},
		loadedTimeoutTicks: 90,
		snapshotEveryTicks: 30,
		moveSpeed:          DefaultMoveSpeed,
		playerRadius:       DefaultPlayerRadius,
		playerHP:           DefaultPlayerHP,
		uidSender:          sender,
	}, 6)
	room.handleRoomLoaded(1001, 6)

	// 污染快照中与敌方弹道 ID 11..13 重合的近战武器 MuzzleOffsetTiles
	snap := cloneSnapshot(room.cfgSnap)
	for _, meleeID := range []uint32{WeaponConfigIronSword, WeaponConfigLightsaberBlue, WeaponConfigKnightLance} {
		w := snap.Weapons[meleeID]
		w.MuzzleOffsetTiles = 3.5
		snap.Weapons[meleeID] = w
	}
	// 同时验证玩家武器使用显式 w.MuzzleOffsetTiles，及为 0 时回退默认武器偏移
	wRifle := snap.Weapons[WeaponConfigRifle]
	wRifle.MuzzleOffsetTiles = 0.65
	snap.Weapons[WeaponConfigRifle] = wRifle
	wSniper := snap.Weapons[WeaponConfigSniper]
	wSniper.MuzzleOffsetTiles = 0
	snap.Weapons[WeaponConfigSniper] = wSniper
	room.cfgSnap = snap

	origin := Vec2{X: 8.0, Y: 8.0}
	const radius float32 = 0.2
	for _, enemyProjID := range []uint32{ProjConfigEnemy, ProjConfigBoss, ProjConfigEnemySniper} {
		proj := room.createProjectile(999, 0, false, enemyProjID, origin, 0, 10, 20, radius, 5, 0)
		wantX := origin.X + radius // muzzleExtra 必须为 0，不受武器 11..13 污染
		if math.Abs(float64(proj.Pos.X-wantX)) > 1e-4 || math.Abs(float64(proj.Pos.Y-origin.Y)) > 1e-4 {
			t.Fatalf("enemy proj cfgID=%d spawned at %+v, want (%v, %v) (muzzleExtra must be 0)",
				enemyProjID, proj.Pos, wantX, origin.Y)
		}
	}

	p := room.byUID[1001]
	p.Pos = origin
	pProj := room.createPlayerProjectile(p, snap.Weapons[WeaponConfigRifle], 0, 20, false, 1)
	wantPlayerX := origin.X + snap.Weapons[WeaponConfigRifle].ProjRadius + 0.65
	if math.Abs(float64(pProj.Pos.X-wantPlayerX)) > 1e-4 {
		t.Fatalf("player rifle proj spawned X=%v, want %v (explicit muzzle offset)", pProj.Pos.X, wantPlayerX)
	}

	defaultMuzzle := snap.Weapons[globalCfg.DefaultWeaponID].MuzzleOffsetTiles
	fallbackProj := room.createPlayerProjectile(p, snap.Weapons[WeaponConfigSniper], 0, 20, false, 1)
	wantFallbackX := origin.X + snap.Weapons[WeaponConfigSniper].ProjRadius + defaultMuzzle
	if math.Abs(float64(fallbackProj.Pos.X-wantFallbackX)) > 1e-4 {
		t.Fatalf("player sniper fallback proj spawned X=%v, want %v (default muzzle offset)", fallbackProj.Pos.X, wantFallbackX)
	}
}
