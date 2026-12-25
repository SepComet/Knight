package world

import (
	"fmt"
	"math"
	"testing"
	"time"

	"knight-server/internal/event"
	knight "knight-server/protogen"
)

func newD2Room(t *testing.T, loadouts []event.PlayerLoadout, mapID uint32) (*Room, *fakeSender) {
	t.Helper()
	return newD1Room(t, loadouts, mapID, 1, 1)
}

func spawnTestDummyEnemy(r *Room, pos Vec2, hp int32, isBoss bool) *EnemyEntity {
	cfgID := EnemyConfigMelee
	if isBoss {
		cfgID = BossConfigLord
	}
	e := r.spawnEnemy(EnemySpawnSpec{Pos: pos, ConfigID: cfgID, IsBoss: isBoss})
	e.HP = hp
	e.MaxHP = hp
	e.AttackTimer = 1.0
	return e
}

func TestD2Luban23WeaponsAndProjectilesCatalog(t *testing.T) {
	all := AllWeapons()
	if len(all) != 23 {
		t.Fatalf("AllWeapons() len = %d, want 23", len(all))
	}

	wantModes := map[uint32]FireMode{
		WeaponConfigCompositeBow:   FireCharge,
		WeaponConfigPulseLaser:     FireBeam,
		WeaponConfigFrostFlamer:    FireSpray,
		WeaponConfigBoomerangBlade: FireBoomerang,
		WeaponConfigVenomMine:      FireMine,
		WeaponConfigQuakeHammer:    FireMeleeSlam,
		WeaponConfigHolyMedicGun:   FireHealBolt,
		WeaponConfigGravityGun:     FireGravityPull,
		WeaponConfigFlareGun:       FireFlareMark,
	}
	for id, wantMode := range wantModes {
		if !IsValidWeaponID(id) {
			t.Fatalf("weapon id=%d should be valid", id)
		}
		w := GetWeaponConfig(id)
		if w.ID != id || w.Mode != wantMode {
			t.Fatalf("weapon id=%d got id=%d mode=%d, want mode=%d", id, w.ID, w.Mode, wantMode)
		}
	}

	for projID := ProjConfigCompositeArrow; projID <= ProjConfigFlareShot; projID++ {
		if _, ok := GetProjectileConfig(projID); !ok {
			t.Fatalf("projectile config id=%d missing", projID)
		}
	}

	bow := GetWeaponConfig(WeaponConfigCompositeBow)
	if math.Abs(float64(bow.ChargeMaxSec-0.9)) > 1e-4 || math.Abs(float64(bow.SpecialValue-2.2)) > 1e-4 {
		t.Fatalf("bow config mismatch: chargeMax=%v special=%v", bow.ChargeMaxSec, bow.SpecialValue)
	}
	laser := GetWeaponConfig(WeaponConfigPulseLaser)
	if laser.ElementType != uint32(knight.ElementStatusFlag_ELEMENT_STATUS_SHOCK) || laser.ProjSpeed != 0 {
		t.Fatalf("pulse laser config mismatch: elem=%d speed=%v", laser.ElementType, laser.ProjSpeed)
	}
}

func TestD2ElementStatusBurnFreezeShockPoisonStunAndFlareMark(t *testing.T) {
	dt := float32((time.Second / 30).Seconds())
	room, sender := newD2Room(t, []event.PlayerLoadout{
		{UID: 1, CharacterID: CharacterConfigKnight, WeaponID: WeaponConfigPistol, CharacterLevel: 1},
		{UID: 2, CharacterID: CharacterConfigRanger, WeaponID: WeaponConfigPistol, CharacterLevel: 1},
	}, 6)
	p1 := room.byUID[1]
	p1.Pos = Vec2{X: 4, Y: 6}

	// 1. Burn: 3.0s, 0.5s ticks, TriggerHitMarks=false (does not stack beacon), syncs bit0 in ElementStatusMask
	eBurn := spawnTestDummyEnemy(room, Vec2{X: 10, Y: 6}, 300, false)
	eBurn.BeaconTimer = 6.0
	eBurn.BeaconOwnerID = p1.EntityID
	eBurn.BeaconOwnerUID = p1.UID
	room.applyEnemyBurn(eBurn, p1.EntityID, p1.UID, 3.0, 10)
	if mask := eBurn.toProto().ElementStatusMask; mask&uint32(knight.ElementStatusFlag_ELEMENT_STATUS_BURN) == 0 {
		t.Fatalf("expected BURN flag in proto mask, got %d", mask)
	}
	for i := 0; i < 95; i++ {
		room.tickEnemyStatusEffects(eBurn, dt)
	}
	if eBurn.HP >= 300 || eBurn.BurnTimer != 0 {
		t.Fatalf("burn should deal damage and expire: hp=%d timer=%v", eBurn.HP, eBurn.BurnTimer)
	}
	if eBurn.BeaconHits != 0 {
		t.Fatalf("burn DoT must NOT increment beacon hits, got %d", eBurn.BeaconHits)
	}

	// 2. Freeze: 2.5s, 50% move speed, 65% attack CD rate, syncs bit1
	midY := room.mapDef.Height / 2
	eNormal := spawnTestDummyEnemy(room, Vec2{X: 6, Y: midY}, 200, false)
	eFrozen := spawnTestDummyEnemy(room, Vec2{X: 6, Y: midY - 1.5}, 200, false)
	eNormal.AttackTimer = 1.0
	eFrozen.AttackTimer = 1.0
	room.applyEnemyFreeze(eFrozen, 2.5)
	if mask := eFrozen.toProto().ElementStatusMask; mask&uint32(knight.ElementStatusFlag_ELEMENT_STATUS_FREEZE) == 0 {
		t.Fatalf("expected FREEZE flag in proto mask, got %d", mask)
	}
	startNormalX := eNormal.Pos.X
	startFrozenX := eFrozen.Pos.X
	room.moveEnemyToward(eNormal, Vec2{X: 1, Y: 0}, 4.0, 0.5)
	room.moveEnemyToward(eFrozen, Vec2{X: 1, Y: 0}, 4.0, 0.5)
	normalDist := eNormal.Pos.X - startNormalX
	frozenDist := eFrozen.Pos.X - startFrozenX
	if math.Abs(float64(frozenDist-normalDist*0.5)) > 1e-3 {
		t.Fatalf("freeze speed scale mismatch: normal=%v frozen=%v", normalDist, frozenDist)
	}
	if math.Abs(float64(eFrozen.AttackCooldownRate()-0.65)) > 1e-4 {
		t.Fatalf("freeze attack CD rate = %v, want 0.65", eFrozen.AttackCooldownRate())
	}

	// 3. Shock: 3.0s, direct hit chains to at most 2 nearest alive enemies within 3.2u with max(6, round(raw*0.30)), 0.35s throttle, no recursion, COMBO_SHOCK_CHAIN
	room.enemies = nil
	ePrimary := spawnTestDummyEnemy(room, Vec2{X: 10, Y: 6}, 300, false)
	eNear1 := spawnTestDummyEnemy(room, Vec2{X: 11.5, Y: 6}, 200, false)  // 1.5u
	eNear2 := spawnTestDummyEnemy(room, Vec2{X: 12.2, Y: 6}, 200, false)  // 2.2u
	eNear3 := spawnTestDummyEnemy(room, Vec2{X: 13.0, Y: 6}, 200, false)  // 3.0u (3rd enemy -> excluded by max 2)
	eFar := spawnTestDummyEnemy(room, Vec2{X: 14.0, Y: 6}, 200, false)    // 4.0u (out of 3.2u)
	room.applyEnemyShock(ePrimary, p1.EntityID, p1.UID, 3.0)
	room.applyEnemyShock(eNear1, p1.EntityID, p1.UID, 3.0) // Also shocked: must NOT recursively chain!
	if mask := ePrimary.toProto().ElementStatusMask; mask&uint32(knight.ElementStatusFlag_ELEMENT_STATUS_SHOCK) == 0 {
		t.Fatalf("expected SHOCK flag in proto mask, got %d", mask)
	}
	sender.drain(1)
	room.damageEnemy(p1.EntityID, p1.UID, ePrimary, 40, ePrimary.Pos) // 40 * 0.30 = 12
	if eNear1.HP != 188 || eNear2.HP != 188 {
		t.Fatalf("expected 12 shock chain dmg to 2 nearest enemies: near1=%d near2=%d", eNear1.HP, eNear2.HP)
	}
	if eNear3.HP != 200 || eFar.HP != 200 {
		t.Fatalf("expected 3rd/far enemies untouched by max-2/3.2u shock chain: near3=%d far=%d", eNear3.HP, eFar.HP)
	}
	shockComboCount := 0
	shockTargets := make(map[uint32]bool)
	for _, env := range sender.drain(1) {
		if ce := env.GetComboEvent(); ce != nil && ce.Kind == knight.ComboEventKind_COMBO_SHOCK_CHAIN {
			shockComboCount++
			if ce.ActorId != ePrimary.EntityID {
				t.Fatalf("COMBO_SHOCK_CHAIN ActorId = %d, want source enemy %d", ce.ActorId, ePrimary.EntityID)
			}
			shockTargets[ce.TargetId] = true
		}
	}
	if shockComboCount != 2 {
		t.Fatalf("expected exactly 2 COMBO_SHOCK_CHAIN (2 chained victims, no recursion), got %d", shockComboCount)
	}
	if !shockTargets[eNear1.EntityID] || !shockTargets[eNear2.EntityID] {
		t.Fatalf("expected COMBO_SHOCK_CHAIN targets {%d, %d}, got %v", eNear1.EntityID, eNear2.EntityID, shockTargets)
	}
	// Immediate second hit within 0.35s throttle must NOT trigger chain again
	room.damageEnemy(p1.EntityID, p1.UID, ePrimary, 10, ePrimary.Pos)
	if eNear1.HP != 188 {
		t.Fatalf("shock throttle 0.35s failed: near1 HP dropped to %d", eNear1.HP)
	}
	// After throttle expires, small raw dmg=10 triggers min chain damage 6
	room.tickEnemyStatusEffects(ePrimary, 0.40)
	room.damageEnemy(p1.EntityID, p1.UID, ePrimary, 10, ePrimary.Pos)
	if eNear1.HP != 182 {
		t.Fatalf("expected min chain damage 6 after throttle, near1 HP=%d want 182", eNear1.HP)
	}

	// 4. Poison: 4.0s, 0.5s ticks (TriggerHitMarks=false), +15% vulnerability on all damage, syncs bit3
	ePoison := spawnTestDummyEnemy(room, Vec2{X: 10, Y: 8}, 300, false)
	ePoison.BeaconTimer = 6.0
	ePoison.BeaconOwnerID = p1.EntityID
	ePoison.BeaconOwnerUID = p1.UID
	room.applyEnemyPoison(ePoison, p1.EntityID, p1.UID, 4.0, 7)
	if mask := ePoison.toProto().ElementStatusMask; mask&uint32(knight.ElementStatusFlag_ELEMENT_STATUS_POISON) == 0 {
		t.Fatalf("expected POISON flag in proto mask, got %d", mask)
	}
	room.damageEnemyWithOptions(p1.EntityID, p1.UID, ePoison, 20, ePoison.Pos, damageEnemyOptions{TriggerHitMarks: false})
	// 20 * 1.15 = 23
	if ePoison.HP != 277 {
		t.Fatalf("expected +15%% poison vulnerability (23 dmg), got hp=%d (dmg=%d)", ePoison.HP, 300-ePoison.HP)
	}
	hpBeforePoisonTicks := ePoison.HP
	for i := 0; i < 125; i++ {
		room.tickEnemyStatusEffects(ePoison, dt)
	}
	if ePoison.HP >= hpBeforePoisonTicks || ePoison.PoisonTimer != 0 {
		t.Fatalf("poison DoT failed: before=%d after=%d timer=%v", hpBeforePoisonTicks, ePoison.HP, ePoison.PoisonTimer)
	}
	if ePoison.BeaconHits != 0 {
		t.Fatalf("poison DoT must NOT stack beacon hits, got %d", ePoison.BeaconHits)
	}

	// 5. Stun: normal stops moving & attacking; Boss gets 30% duration mild slow only, syncs bit4
	room.enemies = nil
	eStun := spawnTestDummyEnemy(room, Vec2{X: 8, Y: 6}, 200, false)
	eStun.AttackTimer = 0
	room.applyEnemyStun(eStun, 1.2)
	if mask := eStun.toProto().ElementStatusMask; mask&uint32(knight.ElementStatusFlag_ELEMENT_STATUS_STUN) == 0 {
		t.Fatalf("expected STUN flag in proto mask, got %d", mask)
	}
	posBefore := eStun.Pos
	room.tickEnemies(dt)
	if eStun.Pos != posBefore || eStun.AnimState != knight.EntityAnimState_ANIM_IDLE {
		t.Fatalf("stunned normal enemy must not move or attack: before=%+v after=%+v state=%v", posBefore, eStun.Pos, eStun.AnimState)
	}

	eBoss := spawnTestDummyEnemy(room, Vec2{X: 12, Y: 6}, 1000, true)
	room.applyEnemyStun(eBoss, 1.2)
	if math.Abs(float64(eBoss.StunTimer-1.2*0.30)) > 1e-4 {
		t.Fatalf("boss stun duration should be 30%% (0.36s), got %v", eBoss.StunTimer)
	}
	if eBoss.IsHardStunned() {
		t.Fatal("boss must NOT be hard-stunned")
	}
	if eBoss.MoveSpeedScale() >= 1.0 {
		t.Fatalf("stunned boss should have mild slow, got %v", eBoss.MoveSpeedScale())
	}

	// 6. FlareMark: MarkMask bit2 (4) & +20% crit bonus
	room.applyEnemyFlareMark(eStun, 5.0)
	if eStun.toProto().MarkMask&MarkMaskFlareTarget == 0 {
		t.Fatalf("expected MarkMaskFlareTarget(4) in proto MarkMask, got %d", eStun.toProto().MarkMask)
	}
	if math.Abs(float64(enemyBonusCritRate(eStun)-0.20)) > 1e-4 {
		t.Fatalf("expected +0.20 flare crit bonus, got %v", enemyBonusCritRate(eStun))
	}
}

func TestD2Weapon15CompositeBowChargeReleaseAndReset(t *testing.T) {
	dt := float32((time.Second / 30).Seconds())
	room, _ := newD2Room(t, []event.PlayerLoadout{
		{UID: 1, CharacterID: CharacterConfigKnight, WeaponID: WeaponConfigCompositeBow, CharacterLevel: 1},
		{UID: 2, CharacterID: CharacterConfigRanger, WeaponID: WeaponConfigPistol, CharacterLevel: 1},
	}, 6)
	p := room.byUID[1]
	p.Pos = Vec2{X: 4, Y: 6}
	p.SecondaryWeaponID = WeaponConfigPistol

	// 1. Hold attack for 0.45s (half charge): no projectile spawned yet, ChargeRatio ~ 0.5
	var seq uint32 = 1
	for i := 0; i < 14; i++ {
		room.applyInput(p, &knight.InputCmd{Seq: seq, AimAngle: 0, Buttons: uint32(knight.InputButtons_BTN_ATTACK)}, dt)
		seq++
	}
	if len(room.projectiles) != 0 {
		t.Fatalf("bow must not fire while holding button, got %d projectiles", len(room.projectiles))
	}
	halfRatio := p.toProto().ChargeRatio
	if halfRatio < 0.45 || halfRatio > 0.60 {
		t.Fatalf("expected ChargeRatio near 0.5, got %v", halfRatio)
	}

	// Release edge -> fires partial-charge arrow
	room.applyInput(p, &knight.InputCmd{Seq: seq, AimAngle: 0, Buttons: 0}, dt)
	seq++
	if len(room.projectiles) != 1 || p.toProto().ChargeRatio != 0 {
		t.Fatalf("expected 1 arrow and cleared ChargeRatio on release, projs=%d ratio=%v", len(room.projectiles), p.toProto().ChargeRatio)
	}
	partialArrow := room.projectiles[0]
	partialSpeed := partialArrow.Speed
	room.projectiles = nil
	p.WeaponCD = 0

	// 2. Hold to full charge (>= 0.9s): ChargeRatio = 1.0, release -> guaranteed crit + pierce 3 + max damage/speed
	for i := 0; i < 30; i++ {
		room.applyInput(p, &knight.InputCmd{Seq: seq, AimAngle: 0, Buttons: uint32(knight.InputButtons_BTN_ATTACK)}, dt)
		seq++
	}
	if math.Abs(float64(p.toProto().ChargeRatio-1.0)) > 1e-4 {
		t.Fatalf("expected full ChargeRatio=1.0, got %v", p.toProto().ChargeRatio)
	}
	room.applyInput(p, &knight.InputCmd{Seq: seq, AimAngle: 0, Buttons: 0}, dt)
	seq++
	if len(room.projectiles) != 1 {
		t.Fatalf("expected 1 full-charge arrow, got %d", len(room.projectiles))
	}
	fullArrow := room.projectiles[0]
	if !fullArrow.IsCrit {
		t.Fatal("full-charge bow shot (t>=0.95) must be guaranteed crit")
	}
	if fullArrow.PierceLeft != 3 {
		t.Fatalf("full-charge bow pierce = %d, want 3 (1 + 2)", fullArrow.PierceLeft)
	}
	if fullArrow.Speed <= partialSpeed {
		t.Fatalf("full-charge speed (%v) must exceed partial speed (%v)", fullArrow.Speed, partialSpeed)
	}
	bowCfg := room.weaponConfig(WeaponConfigCompositeBow)
	wantFullDmg := ScaleDamage(room.calcPlayerDamage(p, ScaleDamage(bowCfg.Damage, float64(bowCfg.SpecialValue))), 2.0)
	if fullArrow.Damage != wantFullDmg {
		t.Fatalf("full-charge damage = %d, want %d", fullArrow.Damage, wantFullDmg)
	}

	// 3. ChargeTime resets on weapon swap, downed, and room transition
	p.WeaponCD = 0
	room.applyInput(p, &knight.InputCmd{Seq: seq, AimAngle: 0, Buttons: uint32(knight.InputButtons_BTN_ATTACK)}, 0.5)
	seq++
	if p.ChargeTime <= 0 {
		t.Fatal("expected ChargeTime > 0 before swap")
	}
	room.trySwapWeapon(p)
	if p.ChargeTime != 0 {
		t.Fatalf("swap weapon must clear ChargeTime, got %v", p.ChargeTime)
	}
	room.trySwapWeapon(p) // back to bow
	p.ChargeTime = 0.6
	p.ChargeMaxSec = 0.9
	p.Shield = 0
	room.damagePlayer(999, p, p.HP+50, p.Pos) // downed since p2 stands
	if !p.Downed || p.ChargeTime != 0 || p.toProto().ChargeRatio != 0 {
		t.Fatalf("downed must clear ChargeTime: downed=%v charge=%v", p.Downed, p.ChargeTime)
	}
	room.revivePlayer(p, 0)
	p.ChargeTime = 0.5
	p.ChargeMaxSec = 0.9
	room.resetPlayersForTransition(room.mapDef.EntrySpawnsFor(DoorNone))
	if p.ChargeTime != 0 {
		t.Fatalf("room transition must clear ChargeTime, got %v", p.ChargeTime)
	}
}

func TestD2Weapon16PulseLaserBeamWallTruncateFieldsShockAndBeacon(t *testing.T) {
	room, sender := newD2Room(t, []event.PlayerLoadout{
		{UID: 1, CharacterID: CharacterConfigKnight, WeaponID: WeaponConfigPulseLaser, CharacterLevel: 1},
		{UID: 2, CharacterID: CharacterConfigPaladin, WeaponID: WeaponConfigPistol, CharacterLevel: 1},
	}, 2) // map 2 has interior pillar walls
	room.enemies = nil
	p1 := room.byUID[1]
	p2 := room.byUID[2]

	// Place player on open central corridor (no pillars on midY)
	midY := room.mapDef.Height / 2
	p1.Pos = Vec2{X: 3.0, Y: midY}
	p1.Facing = 0

	// Deploy Flame Banner & full Conversion Shield along beam path
	banner := room.spawnField(&FieldEntity{
		Kind:            knight.FieldKind_FIELD_FLAME_BANNER,
		OwnerID:         p1.EntityID,
		OwnerUID:        p1.UID,
		Pos:             Vec2{X: 5.0, Y: midY},
		DirAngle:        0,
		Radius:          flameBannerHalfWidth,
		Duration:        8.0,
		MaxDuration:     8.0,
		ChargeThreshold: flameBannerChargeGoal,
		Tier:            1,
	})
	room.spawnField(&FieldEntity{
		Kind:           knight.FieldKind_FIELD_CONVERSION_SHIELD,
		OwnerID:        p2.EntityID,
		OwnerUID:       p2.UID,
		Pos:            Vec2{X: 6.5, Y: midY},
		DirAngle:       0,
		Radius:         conversionShieldHalfWidth,
		Duration:       8.0,
		MaxDuration:    8.0,
		AbsorbedDamage: conversionShieldFullAbsorb, // 100% charged -> enhanced
		Tier:           1,
	})

	// Two enemies in line before wall + one destructible ore
	e1 := spawnTestDummyEnemy(room, Vec2{X: 8.5, Y: midY}, 300, false)
	e1.BeaconTimer = 6.0
	e1.BeaconOwnerID = p1.EntityID
	e1.BeaconOwnerUID = p1.UID
	e2 := spawnTestDummyEnemy(room, Vec2{X: 11.0, Y: midY}, 300, false)
	ore := &DestructibleEntity{
		EntityID: room.allocEntityID(),
		ConfigID: DestructibleConfigGoldOre,
		Pos:      Vec2{X: 9.5, Y: midY},
		Radius:   0.6,
		HP:       200,
		MaxHP:    200,
		Alive:    true,
	}
	room.destructibles = []*DestructibleEntity{ore}
	sender.drain(1)

	room.tryFireWeapon(p1)

	// Verify BeamEvent broadcast with both FLAME and THUNDER flags, HitCount=2, and wall-bounded endPos
	var beamEv *knight.BeamEvent
	for _, env := range sender.drain(1) {
		if be := env.GetBeamEvent(); be != nil {
			beamEv = be
		}
	}
	if beamEv == nil {
		t.Fatal("expected MSG_BEAM_EVENT broadcast")
	}
	wantFlags := uint32(knight.ProjectileEnhanceFlag_ENHANCE_FLAG_FLAME | knight.ProjectileEnhanceFlag_ENHANCE_FLAG_THUNDER)
	if beamEv.EnhanceFlags != wantFlags {
		t.Fatalf("BeamEvent.EnhanceFlags = %d, want %d", beamEv.EnhanceFlags, wantFlags)
	}
	if beamEv.HitCount != 2 {
		t.Fatalf("BeamEvent.HitCount = %d, want 2", beamEv.HitCount)
	}
	if beamEv.EndX <= beamEv.StartX || beamEv.EndX > room.geom.Width {
		t.Fatalf("BeamEvent end out of bounds: start=%v end=%v width=%v", beamEv.StartX, beamEv.EndX, room.geom.Width)
	}
	if banner.ChargeCount != 1 {
		t.Fatalf("expected flame banner shared charge = 1, got %d", banner.ChargeCount)
	}
	if e1.ShockTimer <= 0 || e1.BurnTimer <= 0 || e2.ShockTimer <= 0 || e2.BurnTimer <= 0 {
		t.Fatalf("expected both Shock and Burn on laser targets: e1=(%v,%v) e2=(%v,%v)", e1.ShockTimer, e1.BurnTimer, e2.ShockTimer, e2.BurnTimer)
	}
	if e1.BeaconHits != 1 {
		t.Fatalf("expected laser hit to advance weakness beacon to 1, got %d", e1.BeaconHits)
	}
	if ore.HP >= 200 {
		t.Fatalf("expected laser beam to damage ore along path, hp=%d", ore.HP)
	}

	// Verify wall blocks beam: place an enemy behind a solid wall
	if len(room.geom.Walls) > 0 {
		// Pick an interior wall (non-boundary) if present
		for _, w := range room.geom.Walls {
			if w.MinX > 2 && w.MaxX < room.geom.Width-2 && w.MinY > 2 && w.MaxY < room.geom.Height-2 {
				p1.WeaponCD = 0
				p1.Pos = Vec2{X: w.MinX - 1.5, Y: (w.MinY + w.MaxY) / 2}
				p1.Facing = 0
				eBehind := spawnTestDummyEnemy(room, Vec2{X: w.MaxX + 1.5, Y: (w.MinY + w.MaxY) / 2}, 200, false)
				sender.drain(1)
				room.tryFireWeapon(p1)
				if eBehind.HP != 200 {
					t.Fatalf("beam must stop at interior wall and not hit enemy behind wall (hp=%d)", eBehind.HP)
				}
				for _, env := range sender.drain(1) {
					if be := env.GetBeamEvent(); be != nil && be.EndX > w.MinX+0.1 {
						t.Fatalf("beam endX=%v penetrated wall minX=%v", be.EndX, w.MinX)
					}
				}
				break
			}
		}
	}
}

func TestD2Weapon17FrostFlamerFreezePierceAndBeacon(t *testing.T) {
	dt := float32((time.Second / 30).Seconds())
	room, _ := newD2Room(t, []event.PlayerLoadout{
		{UID: 1, CharacterID: CharacterConfigRanger, WeaponID: WeaponConfigFrostFlamer, CharacterLevel: 1},
	}, 6)
	p := room.byUID[1]
	p.Pos = Vec2{X: 4, Y: 6}
	p.Facing = 0
	e1 := spawnTestDummyEnemy(room, Vec2{X: 6.2, Y: 6}, 300, false)
	e2 := spawnTestDummyEnemy(room, Vec2{X: 7.4, Y: 6}, 300, false)
	e1.BeaconTimer = 6.0
	e1.BeaconOwnerID = p.EntityID
	e1.BeaconOwnerUID = p.UID

	// Fire 3 bursts to verify rapid freeze & beacon stacking (force zero spread/inaccuracy on spawned spray for deterministic test)
	for shot := 0; shot < 3; shot++ {
		p.WeaponCD = 0
		room.tryFireWeapon(p)
		for _, proj := range room.projectiles {
			proj.Facing = 0
			proj.Vel = Vec2{X: proj.Speed, Y: 0}
		}
		for step := 0; step < 15; step++ {
			room.tickProjectiles(dt)
		}
	}
	if e1.FreezeTimer <= 0 || e2.FreezeTimer <= 0 {
		t.Fatalf("expected frost flamer pierce to freeze both enemies: e1=%v e2=%v", e1.FreezeTimer, e2.FreezeTimer)
	}
	if e1.BeaconHits < 3 {
		t.Fatalf("expected rapid beacon stacking >= 3, got %d", e1.BeaconHits)
	}
}

func TestD2Weapon18BoomerangDoublePassBannerAndPrism(t *testing.T) {
	dt := float32((time.Second / 30).Seconds())
	room, _ := newD2Room(t, []event.PlayerLoadout{
		{UID: 1, CharacterID: CharacterConfigKnight, WeaponID: WeaponConfigBoomerangBlade, CharacterLevel: 1},
		{UID: 2, CharacterID: CharacterConfigMage, WeaponID: WeaponConfigPistol, CharacterLevel: 1},
	}, 6)
	p1 := room.byUID[1]
	p2 := room.byUID[2]
	p1.Pos = Vec2{X: 3.0, Y: 6.0}
	p1.Facing = 0

	// Place Flame Banner at x=5.5, Arcane Prism at x=7.5, and target enemy at x=9.5
	banner := room.spawnField(&FieldEntity{
		Kind:            knight.FieldKind_FIELD_FLAME_BANNER,
		OwnerID:         p1.EntityID,
		OwnerUID:        p1.UID,
		Pos:             Vec2{X: 5.5, Y: 6.0},
		DirAngle:        0,
		Radius:          flameBannerHalfWidth,
		Duration:        10.0,
		MaxDuration:     10.0,
		ChargeThreshold: 10, // high threshold so we can observe count=2 directly
		Tier:            1,
	})
	prism := room.spawnField(&FieldEntity{
		Kind:        knight.FieldKind_FIELD_ARCANE_PRISM,
		OwnerID:     p2.EntityID,
		OwnerUID:    p2.UID,
		Pos:         Vec2{X: 7.5, Y: 6.0},
		DirAngle:    0,
		Radius:      arcanePrismRadius,
		Duration:    10.0,
		MaxDuration: 10.0,
		Tier:        1,
	})
	enemy := spawnTestDummyEnemy(room, Vec2{X: 9.5, Y: 6.0}, 500, false)

	room.tryFireWeapon(p1)
	if len(room.projectiles) != 1 || !room.projectiles[0].IsBoomerang {
		t.Fatalf("expected 1 boomerang projectile, got %d", len(room.projectiles))
	}
	boom := room.projectiles[0]
	// Force straight horizontal outbound flight for deterministic double-pass test
	boom.Facing = 0
	boom.Vel = Vec2{X: boom.Speed, Y: 0}

	sawOutboundHit := false
	sawReturning := false
	hpAfterOutbound := int32(500)
	prismChargeAfterOutbound := int32(0)

	for step := 0; step < 90; step++ {
		room.tickProjectiles(dt)
		if !sawOutboundHit && enemy.HP < 500 {
			sawOutboundHit = true
			hpAfterOutbound = enemy.HP
			prismChargeAfterOutbound = prism.StoredDamage
		}
		if boom.BoomerangReturning {
			sawReturning = true
		}
		// Check if boomerang has been caught & removed
		boomAlive := false
		for _, pr := range room.projectiles {
			if pr.EntityID == boom.EntityID {
				boomAlive = true
				break
			}
		}
		if !boomAlive {
			break
		}
	}

	if !sawOutboundHit || !sawReturning {
		t.Fatalf("expected outbound hit (%v) and boomerang return (%v)", sawOutboundHit, sawReturning)
	}
	if enemy.HP >= hpAfterOutbound {
		t.Fatalf("expected return pass to hit enemy a second time: afterOutbound=%d final=%d", hpAfterOutbound, enemy.HP)
	}
	if banner.ChargeCount < 2 {
		t.Fatalf("expected boomerang double-pass through flame banner (charge >= 2), got %d", banner.ChargeCount)
	}
	if prism.StoredDamage <= prismChargeAfterOutbound {
		t.Fatalf("expected boomerang return pass to charge arcane prism a second time: outbound=%d final=%d", prismChargeAfterOutbound, prism.StoredDamage)
	}
	if enemy.BurnTimer <= 0 || enemy.ShockTimer <= 0 {
		t.Fatalf("expected boomerang enhanced by flame+prism to apply Burn & Shock: burn=%v shock=%v", enemy.BurnTimer, enemy.ShockTimer)
	}
}

func TestD2Weapon19VenomMineArmCapProximityPoisonAndRoomCleanup(t *testing.T) {
	dt := float32((time.Second / 30).Seconds())
	room, _ := newD2Room(t, []event.PlayerLoadout{
		{UID: 1, CharacterID: CharacterConfigKnight, WeaponID: WeaponConfigVenomMine, CharacterLevel: 1},
	}, 6)
	p := room.byUID[1]
	p.Pos = Vec2{X: 4, Y: 6}
	p.Facing = 0

	// 1. Cap at 4 mines per player
	var firstMineID uint32
	for i := 0; i < 5; i++ {
		p.WeaponCD = 0
		p.Energy = p.MaxEnergy
		room.tryFireWeapon(p)
		if i == 0 {
			firstMineID = room.projectiles[0].EntityID
		}
	}
	mineCount := 0
	for _, pr := range room.projectiles {
		if pr.IsMine {
			mineCount++
			if pr.EntityID == firstMineID {
				t.Fatal("oldest mine should have been evicted when throwing 5th mine")
			}
		}
	}
	if mineCount != 4 {
		t.Fatalf("expected cap of 4 mines per player, got %d", mineCount)
	}

	// 2. Single mine slides 0.35s then arms (ANIM_IDLE), enemy entering <=2.2u detonates 2.6u poison AOE
	room.projectiles = nil
	p.WeaponCD = 0
	room.tryFireWeapon(p)
	mine := room.projectiles[0]
	mine.Vel = Vec2{X: mine.Speed, Y: 0}
	for i := 0; i < 12; i++ { // 0.4s > 0.35s
		room.tickProjectiles(dt)
	}
	if !mine.MineArmed || mine.toProto().State != knight.EntityAnimState_ANIM_IDLE {
		t.Fatalf("mine should be armed and ANIM_IDLE after 0.35s slide: armed=%v state=%v", mine.MineArmed, mine.toProto().State)
	}
	// Enemy at 2.4u (>2.2u) does NOT trigger yet
	eTrigger := spawnTestDummyEnemy(room, Vec2{X: mine.Pos.X + 2.4, Y: mine.Pos.Y}, 200, false)
	room.tickProjectiles(dt)
	if len(room.projectiles) != 1 || eTrigger.HP != 200 {
		t.Fatalf("enemy at 2.4u should not trigger 2.2u mine: projs=%d hp=%d", len(room.projectiles), eTrigger.HP)
	}
	// Enemy steps to 1.8u (<=2.2u) -> detonates 2.6u poison AOE
	eTrigger.Pos = Vec2{X: mine.Pos.X + 1.8, Y: mine.Pos.Y}
	room.tickProjectiles(dt)
	if len(room.projectiles) != 0 {
		t.Fatalf("mine should despawn after detonation, left=%d", len(room.projectiles))
	}
	if eTrigger.HP >= 200 || eTrigger.PoisonTimer <= 0 {
		t.Fatalf("mine detonation should damage & poison enemy: hp=%d poison=%v", eTrigger.HP, eTrigger.PoisonTimer)
	}

	// 3. Room cleanup clears remaining mines
	p.WeaponCD = 0
	room.tryFireWeapon(p)
	if len(room.projectiles) != 1 {
		t.Fatalf("expected 1 mine before cleanup, got %d", len(room.projectiles))
	}
	room.cleanupRoomEntities()
	if len(room.projectiles) != 0 {
		t.Fatalf("room cleanup must clear all mines, left=%d", len(room.projectiles))
	}
}

func TestD2Weapon20QuakeHammer360SlamKnockbackStunBulletClearAndFieldWave(t *testing.T) {
	room, sender := newD2Room(t, []event.PlayerLoadout{
		{UID: 1, CharacterID: CharacterConfigKnight, WeaponID: WeaponConfigQuakeHammer, CharacterLevel: 1},
	}, 6)
	p := room.byUID[1]
	p.Pos = Vec2{X: 10, Y: 6}
	p.Facing = 0

	// Deploy Flame Banner nearby (<=2.2u) to test field wave synergy
	room.spawnField(&FieldEntity{
		Kind:            knight.FieldKind_FIELD_FLAME_BANNER,
		OwnerID:         p.EntityID,
		OwnerUID:        p.UID,
		Pos:             Vec2{X: 11.2, Y: 6},
		DirAngle:        0,
		Radius:          flameBannerHalfWidth,
		Duration:        8.0,
		MaxDuration:     8.0,
		ChargeThreshold: flameBannerChargeGoal,
		Tier:            1,
	})

	// Enemies on opposite sides (east & west) within 2.4u + boss to verify 30% stun scaling
	eEast := spawnTestDummyEnemy(room, Vec2{X: 11.5, Y: 6}, 300, false)
	eWest := spawnTestDummyEnemy(room, Vec2{X: 8.5, Y: 6}, 300, false)
	eBoss := spawnTestDummyEnemy(room, Vec2{X: 10, Y: 7.6}, 1000, true)

	// Enemy bullets on all 4 sides within 2.4u
	for _, bPos := range []Vec2{{X: 11.5, Y: 6}, {X: 8.5, Y: 6}, {X: 10, Y: 7.5}, {X: 10, Y: 4.5}} {
		room.projectiles = append(room.projectiles, &ProjectileEntity{
			EntityID:   room.allocEntityID(),
			FromPlayer: false,
			ConfigID:   ProjConfigEnemy,
			Pos:        bPos,
			Radius:     0.25,
			Damage:     10,
		})
	}
	sender.drain(1)

	room.tryFireWeapon(p)

	// Both east & west enemies hit, pushed radially outward, and stunned 1.2s
	if eEast.HP >= 300 || eWest.HP >= 300 {
		t.Fatalf("360 slam must hit enemies on all sides: east=%d west=%d", eEast.HP, eWest.HP)
	}
	if eEast.Pos.X <= 11.5 || eWest.Pos.X >= 8.5 {
		t.Fatalf("expected radial knockback outward: eastX=%v westX=%v", eEast.Pos.X, eWest.Pos.X)
	}
	if math.Abs(float64(eEast.StunTimer-1.2)) > 1e-4 || math.Abs(float64(eWest.StunTimer-1.2)) > 1e-4 {
		t.Fatalf("expected 1.2s stun on normal enemies: east=%v west=%v", eEast.StunTimer, eWest.StunTimer)
	}
	if math.Abs(float64(eBoss.StunTimer-1.2*0.30)) > 1e-4 {
		t.Fatalf("expected 30%% stun (0.36s) on boss, got %v", eBoss.StunTimer)
	}

	var meleeEv *knight.MeleeEvent
	for _, env := range sender.drain(1) {
		if me := env.GetMeleeEvent(); me != nil {
			meleeEv = me
		}
	}
	if meleeEv == nil {
		t.Fatal("expected MeleeEvent broadcast")
	}
	if meleeEv.AttackStyle != knight.MeleeAttackStyle_MELEE_STYLE_SLAM {
		t.Fatalf("MeleeEvent.AttackStyle = %v, want MELEE_STYLE_SLAM", meleeEv.AttackStyle)
	}
	if meleeEv.DestroyedBullets != 4 {
		t.Fatalf("expected 4 enemy bullets cleared in 360°, got %d", meleeEv.DestroyedBullets)
	}
	if meleeEv.EnhanceFlags&uint32(knight.ProjectileEnhanceFlag_ENHANCE_FLAG_FLAME) == 0 {
		t.Fatalf("expected ENHANCE_FLAG_FLAME on MeleeEvent near Flame Banner, got %d", meleeEv.EnhanceFlags)
	}
}

func TestD2Weapon21HolyMedicGunAllyPriorityPierceFullAndDamageEnemy(t *testing.T) {
	dt := float32((time.Second / 30).Seconds())
	room, sender := newD2Room(t, []event.PlayerLoadout{
		{UID: 1, CharacterID: CharacterConfigPriest, WeaponID: WeaponConfigHolyMedicGun, CharacterLevel: 1},
		{UID: 2, CharacterID: CharacterConfigKnight, WeaponID: WeaponConfigPistol, CharacterLevel: 1},
	}, 6)
	healer := room.byUID[1]
	ally := room.byUID[2]
	healer.Pos = Vec2{X: 4, Y: 6}
	healer.Facing = 0
	ally.Pos = Vec2{X: 7, Y: 6}
	enemy := spawnTestDummyEnemy(room, Vec2{X: 10, Y: 6}, 200, false)

	// Case 1: Injured ally (missing HP & Shield) intercepts bolt -> heals +12 HP, +15 Shield, COMBO_ALLY_HEAL, destroys bolt before enemy
	ally.HP = ally.MaxHP - 30
	ally.Shield = ally.MaxShield - 25
	hpBefore, shBefore := ally.HP, ally.Shield
	sender.drain(1)
	room.tryFireWeapon(healer)
	room.projectiles[0].Vel = Vec2{X: room.projectiles[0].Speed, Y: 0}
	for i := 0; i < 20; i++ {
		room.tickProjectiles(dt)
	}
	if ally.HP != hpBefore+12 || ally.Shield != shBefore+15 {
		t.Fatalf("expected +12 HP / +15 Shield heal, got HP %d->%d Shield %d->%d", hpBefore, ally.HP, shBefore, ally.Shield)
	}
	if enemy.HP != 200 {
		t.Fatalf("bolt should despawn after healing ally and not hit enemy behind, enemy HP=%d", enemy.HP)
	}
	foundHealCombo := false
	for _, env := range sender.drain(1) {
		if ce := env.GetComboEvent(); ce != nil && ce.Kind == knight.ComboEventKind_COMBO_ALLY_HEAL && ce.ActorId == healer.EntityID && ce.TargetId == ally.EntityID {
			foundHealCombo = true
		}
	}
	if !foundHealCombo {
		t.Fatal("expected ComboEvent(COMBO_ALLY_HEAL) broadcast")
	}

	// Case 2: Full-HP & Full-Shield ally -> bolt automatically pierces through and damages enemy behind
	ally.HP = ally.MaxHP
	ally.Shield = ally.MaxShield
	healer.WeaponCD = 0
	room.tryFireWeapon(healer)
	room.projectiles[0].Vel = Vec2{X: room.projectiles[0].Speed, Y: 0}
	for i := 0; i < 25; i++ {
		room.tickProjectiles(dt)
	}
	if enemy.HP >= 200 {
		t.Fatalf("bolt must pierce full-status ally and damage enemy behind, enemy HP=%d", enemy.HP)
	}
}

func TestD2Weapon22GravityGunPullNormalBossAndComboEvent(t *testing.T) {
	dt := float32((time.Second / 30).Seconds())
	room, sender := newD2Room(t, []event.PlayerLoadout{
		{UID: 1, CharacterID: CharacterConfigMage, WeaponID: WeaponConfigGravityGun, CharacterLevel: 1},
	}, 6)
	p := room.byUID[1]
	p.Pos = Vec2{X: 4, Y: 6}
	p.Facing = 0

	// Direct-hit target at x=8, normal enemy at x=10.8 (2.8u away), boss at y=8.5 (2.5u away)
	eCenter := spawnTestDummyEnemy(room, Vec2{X: 8.0, Y: 6.0}, 300, false)
	eSide := spawnTestDummyEnemy(room, Vec2{X: 10.8, Y: 6.0}, 300, false)
	eBoss := spawnTestDummyEnemy(room, Vec2{X: 8.0, Y: 8.5}, 1000, true)
	sideStartX := eSide.Pos.X
	bossStartY := eBoss.Pos.Y

	sender.drain(1)
	room.tryFireWeapon(p)
	room.projectiles[0].Vel = Vec2{X: room.projectiles[0].Speed, Y: 0}
	for i := 0; i < 20; i++ {
		room.tickProjectiles(dt)
		if len(room.projectiles) == 0 {
			break
		}
	}

	sidePulled := sideStartX - eSide.Pos.X
	bossPulled := bossStartY - eBoss.Pos.Y
	if sidePulled < 1.5 || sidePulled > gravityPullMaxNormal+0.1 {
		t.Fatalf("expected normal enemy pulled toward center (<=2.2u), pulled=%v", sidePulled)
	}
	if bossPulled < 0.3 || bossPulled > gravityPullMaxBoss+0.05 {
		t.Fatalf("expected boss pulled ~0.5u, pulled=%v", bossPulled)
	}
	if eCenter.HP >= 300 {
		t.Fatalf("expected low gravity damage on target, hp=%d", eCenter.HP)
	}
	foundGravityCombo := false
	for _, env := range sender.drain(1) {
		if ce := env.GetComboEvent(); ce != nil && ce.Kind == knight.ComboEventKind_COMBO_GRAVITY_PULL {
			foundGravityCombo = true
		}
	}
	if !foundGravityCombo {
		t.Fatal("expected ComboEvent(COMBO_GRAVITY_PULL) broadcast")
	}
}

func TestD2Weapon23FlareGunZeroEnergyMarkAndBurn(t *testing.T) {
	dt := float32((time.Second / 30).Seconds())
	room, _ := newD2Room(t, []event.PlayerLoadout{
		{UID: 1, CharacterID: CharacterConfigRanger, WeaponID: WeaponConfigFlareGun, CharacterLevel: 1},
	}, 6)
	p := room.byUID[1]
	p.Pos = Vec2{X: 4, Y: 6}
	p.Facing = 0
	p.Energy = 0 // 0 energy must still fire!
	enemy := spawnTestDummyEnemy(room, Vec2{X: 8, Y: 6}, 300, false)

	room.tryFireWeapon(p)
	if len(room.projectiles) != 1 || p.Energy != 0 {
		t.Fatalf("flare gun must fire with 0 energy: projs=%d energy=%d", len(room.projectiles), p.Energy)
	}
	room.projectiles[0].Vel = Vec2{X: room.projectiles[0].Speed, Y: 0}
	for i := 0; i < 15; i++ {
		room.tickProjectiles(dt)
	}
	if math.Abs(float64(enemy.FlareMarkTimer-5.0)) > 0.2 {
		t.Fatalf("expected ~5.0s FlareMarkTimer, got %v", enemy.FlareMarkTimer)
	}
	if enemy.toProto().MarkMask&MarkMaskFlareTarget == 0 {
		t.Fatalf("expected MarkMaskFlareTarget in proto, got %d", enemy.toProto().MarkMask)
	}
	if enemy.BurnTimer <= 2.0 || enemy.toProto().ElementStatusMask&uint32(knight.ElementStatusFlag_ELEMENT_STATUS_BURN) == 0 {
		t.Fatalf("expected ~2.5s Burn on flare hit: timer=%v mask=%d", enemy.BurnTimer, enemy.toProto().ElementStatusMask)
	}
}

func TestD2SkillElementLinkagesAndPhaseClosedGuard(t *testing.T) {
	dt := float32((time.Second / 30).Seconds())
	room, sender := newD2Room(t, []event.PlayerLoadout{
		{UID: 1, CharacterID: CharacterConfigKnight, WeaponID: WeaponConfigPistol, CharacterLevel: 1},
		{UID: 2, CharacterID: CharacterConfigPaladin, WeaponID: WeaponConfigThunderSpear, CharacterLevel: 1},
	}, 6)
	p1 := room.byUID[1]
	p2 := room.byUID[2]
	p1.Pos = Vec2{X: 4, Y: 6}
	p1.Facing = 0

	// 1. Flame Banner enhanced shot applies Burn
	room.spawnField(&FieldEntity{
		Kind:            knight.FieldKind_FIELD_FLAME_BANNER,
		OwnerID:         p1.EntityID,
		OwnerUID:        p1.UID,
		Pos:             Vec2{X: 6, Y: 6},
		DirAngle:        0,
		Radius:          flameBannerHalfWidth,
		Duration:        8.0,
		MaxDuration:     8.0,
		ChargeThreshold: flameBannerChargeGoal,
	})
	eFlame := spawnTestDummyEnemy(room, Vec2{X: 8.5, Y: 6}, 300, false)
	room.tryFireWeapon(p1)
	room.projectiles[0].Vel = Vec2{X: room.projectiles[0].Speed, Y: 0}
	for i := 0; i < 20; i++ {
		room.tickProjectiles(dt)
	}
	if eFlame.BurnTimer <= 0 {
		t.Fatal("expected Flame Banner enhanced shot to apply Burn")
	}

	// 2. Conversion Shield enhanced shot & Arcane Prism refracted shot apply Shock
	room.fields = nil
	room.enemies = nil
	room.projectiles = nil
	room.spawnField(&FieldEntity{
		Kind:           knight.FieldKind_FIELD_CONVERSION_SHIELD,
		OwnerID:        p2.EntityID,
		OwnerUID:       p2.UID,
		Pos:            Vec2{X: 6, Y: 6},
		DirAngle:       0,
		Radius:         conversionShieldHalfWidth,
		Duration:       8.0,
		MaxDuration:    8.0,
		AbsorbedDamage: conversionShieldFullAbsorb,
	})
	eShield := spawnTestDummyEnemy(room, Vec2{X: 8.5, Y: 6}, 300, false)
	p1.WeaponCD = 0
	room.tryFireWeapon(p1)
	room.projectiles[0].Vel = Vec2{X: room.projectiles[0].Speed, Y: 0}
	for i := 0; i < 20; i++ {
		room.tickProjectiles(dt)
	}
	if eShield.ShockTimer <= 0 {
		t.Fatal("expected Conversion Shield thunder shot to apply Shock")
	}

	// 2b. Arcane Prism refracted shot applies Shock
	room.fields = nil
	room.enemies = nil
	room.projectiles = nil
	room.spawnField(&FieldEntity{
		Kind:        knight.FieldKind_FIELD_ARCANE_PRISM,
		OwnerID:     p2.EntityID,
		OwnerUID:    p2.UID,
		Pos:         Vec2{X: 6, Y: 6},
		DirAngle:    0,
		Radius:      arcanePrismRadius,
		Duration:    8.0,
		MaxDuration: 8.0,
		Tier:        1,
	})
	ePrism := spawnTestDummyEnemy(room, Vec2{X: 8.5, Y: 6}, 300, false)
	p1.WeaponCD = 0
	room.tryFireWeapon(p1)
	room.projectiles[0].Vel = Vec2{X: room.projectiles[0].Speed, Y: 0}
	for i := 0; i < 20; i++ {
		room.tickProjectiles(dt)
	}
	if ePrism.ShockTimer <= 0 {
		t.Fatal("expected Arcane Prism refracted shot to apply Shock")
	}

	// 3. Thunder Spear crit applies Shock
	room.fields = nil
	room.enemies = nil
	p2.Pos = Vec2{X: 6, Y: 6}
	p2.Facing = 0
	p2.BaseCrit = 1.0 // guarantee crit
	eSpear := spawnTestDummyEnemy(room, Vec2{X: 7.5, Y: 6}, 300, false)
	eSpearChain := spawnTestDummyEnemy(room, Vec2{X: 8.5, Y: 6}, 300, false)
	room.tryFireWeapon(p2)
	if eSpear.ShockTimer <= 0 || eSpearChain.ShockTimer <= 0 {
		t.Fatalf("expected Thunder Spear crit to apply Shock to primary & chain targets: primary=%v chain=%v", eSpear.ShockTimer, eSpearChain.ShockTimer)
	}

	// 4. phaseClosed early-return safety: no DoT ticks, no shock chain, no gravity pull, no broadcasts
	room.phase = phaseClosed
	sender.drain(1)
	hpSnapshot := eSpear.HP
	room.applyEnemyBurn(eSpear, p1.EntityID, p1.UID, 3.0, 20)
	room.applyEnemyPoison(eSpear, p1.EntityID, p1.UID, 4.0, 20)
	room.tickEnemyStatusEffects(eSpear, 1.0)
	room.triggerShockChain(p1.EntityID, p1.UID, eSpear.EntityID, eSpear.Pos, 50)
	room.triggerGravityPull(p1.EntityID, eSpear.Pos, 3.5)
	if eSpear.HP != hpSnapshot {
		t.Fatalf("phaseClosed must guard all status ticks/chains from mutating HP: before=%d after=%d", hpSnapshot, eSpear.HP)
	}
	if msgs := sender.drain(1); len(msgs) != 0 {
		t.Fatalf("phaseClosed must emit 0 broadcasts, got %d", len(msgs))
	}
}

func TestD2P1_ShockChainComboActorAndTargetSemantics(t *testing.T) {
	room, sender := newD2Room(t, []event.PlayerLoadout{
		{UID: 1, CharacterID: CharacterConfigKnight, WeaponID: WeaponConfigPistol, CharacterLevel: 1},
	}, 6)
	p1 := room.byUID[1]
	p1.Pos = Vec2{X: 4, Y: 6}

	eSource := spawnTestDummyEnemy(room, Vec2{X: 10, Y: 6}, 300, false)
	// Victim 1 has low HP so chain damage kills it; broadcast must still report its EntityID before/with death
	eVictim1 := spawnTestDummyEnemy(room, Vec2{X: 11.2, Y: 6}, 6, false)
	eVictim2 := spawnTestDummyEnemy(room, Vec2{X: 12.0, Y: 6}, 200, false)
	room.applyEnemyShock(eSource, p1.EntityID, p1.UID, 3.0)
	sender.drain(1)

	room.damageEnemy(p1.EntityID, p1.UID, eSource, 40, eSource.Pos)

	var combos []*knight.ComboEvent
	for _, env := range sender.drain(1) {
		if ce := env.GetComboEvent(); ce != nil && ce.Kind == knight.ComboEventKind_COMBO_SHOCK_CHAIN {
			combos = append(combos, ce)
		}
	}
	if len(combos) != 2 {
		t.Fatalf("expected 2 COMBO_SHOCK_CHAIN events, got %d", len(combos))
	}
	seenTargets := make(map[uint32]bool)
	for _, ce := range combos {
		if ce.ActorId != eSource.EntityID {
			t.Fatalf("COMBO_SHOCK_CHAIN ActorId = %d, want sourceEnemyID %d", ce.ActorId, eSource.EntityID)
		}
		if ce.TargetId == eSource.EntityID || ce.TargetId == p1.EntityID {
			t.Fatalf("COMBO_SHOCK_CHAIN TargetId must be victim enemy, got %d", ce.TargetId)
		}
		seenTargets[ce.TargetId] = true
	}
	if !seenTargets[eVictim1.EntityID] || !seenTargets[eVictim2.EntityID] {
		t.Fatalf("expected targets {%d, %d}, got %v", eVictim1.EntityID, eVictim2.EntityID, seenTargets)
	}
}

func TestD2P1_CompositeBowCooldownAndEnergyGating(t *testing.T) {
	dt := float32((time.Second / 30).Seconds())
	room, _ := newD2Room(t, []event.PlayerLoadout{
		{UID: 1, CharacterID: CharacterConfigKnight, WeaponID: WeaponConfigCompositeBow, CharacterLevel: 1},
	}, 6)
	p := room.byUID[1]
	p.Pos = Vec2{X: 4, Y: 6}
	bowCfg := room.weaponConfig(WeaponConfigCompositeBow)
	if bowCfg.EnergyCost <= 0 {
		t.Fatalf("expected composite bow EnergyCost > 0, got %d", bowCfg.EnergyCost)
	}

	var seq uint32 = 1
	// 1. Holding attack while WeaponCD > 0 must NOT accumulate ChargeTime or swallow an arrow on release
	p.WeaponCD = 0.35
	p.Energy = p.MaxEnergy
	for i := 0; i < 6; i++ {
		room.applyInput(p, &knight.InputCmd{Seq: seq, AimAngle: 0, Buttons: uint32(knight.InputButtons_BTN_ATTACK)}, dt)
		seq++
	}
	if p.ChargeTime != 0 || p.toProto().ChargeRatio != 0 {
		t.Fatalf("bow must not accumulate charge while WeaponCD > 0: charge=%v ratio=%v", p.ChargeTime, p.toProto().ChargeRatio)
	}
	room.applyInput(p, &knight.InputCmd{Seq: seq, AimAngle: 0, Buttons: 0}, dt)
	seq++
	if len(room.projectiles) != 0 {
		t.Fatalf("releasing during cooldown must not fire, got %d projectiles", len(room.projectiles))
	}

	// Once WeaponCD expires while holding, charge starts cleanly from 0 and releasing fires without swallowing
	p.WeaponCD = 0
	for i := 0; i < 6; i++ {
		room.applyInput(p, &knight.InputCmd{Seq: seq, AimAngle: 0, Buttons: uint32(knight.InputButtons_BTN_ATTACK)}, dt)
		seq++
	}
	if p.ChargeTime <= 0 {
		t.Fatal("expected ChargeTime > 0 after cooldown expires")
	}
	room.applyInput(p, &knight.InputCmd{Seq: seq, AimAngle: 0, Buttons: 0}, dt)
	seq++
	if len(room.projectiles) != 1 {
		t.Fatalf("expected 1 arrow fired after clean charge, got %d", len(room.projectiles))
	}
	room.projectiles = nil

	// 2. Holding attack with insufficient energy must NOT accumulate ChargeTime
	p.WeaponCD = 0
	p.Energy = bowCfg.EnergyCost - 1
	for i := 0; i < 10; i++ {
		room.applyInput(p, &knight.InputCmd{Seq: seq, AimAngle: 0, Buttons: uint32(knight.InputButtons_BTN_ATTACK)}, dt)
		seq++
	}
	if p.ChargeTime != 0 || p.toProto().ChargeRatio != 0 {
		t.Fatalf("bow must not charge when Energy < EnergyCost: charge=%v ratio=%v", p.ChargeTime, p.toProto().ChargeRatio)
	}
	room.applyInput(p, &knight.InputCmd{Seq: seq, AimAngle: 0, Buttons: 0}, dt)
	seq++
	if len(room.projectiles) != 0 {
		t.Fatalf("low-energy release must not spawn arrow, got %d", len(room.projectiles))
	}

	// 3. Losing energy mid-charge immediately clears ChargeTime
	p.Energy = p.MaxEnergy
	for i := 0; i < 6; i++ {
		room.applyInput(p, &knight.InputCmd{Seq: seq, AimAngle: 0, Buttons: uint32(knight.InputButtons_BTN_ATTACK)}, dt)
		seq++
	}
	if p.ChargeTime <= 0 {
		t.Fatal("expected active ChargeTime before energy drain")
	}
	p.Energy = 0
	room.applyInput(p, &knight.InputCmd{Seq: seq, AimAngle: 0, Buttons: uint32(knight.InputButtons_BTN_ATTACK)}, dt)
	seq++
	if p.ChargeTime != 0 || p.toProto().ChargeRatio != 0 {
		t.Fatalf("losing energy mid-charge must immediately clear charge: charge=%v ratio=%v", p.ChargeTime, p.toProto().ChargeRatio)
	}
}

func TestD2P1_PiercingBoomerangFlameBannerNoQuadraticSplash(t *testing.T) {
	dt := float32((time.Second / 30).Seconds())
	room, sender := newD2Room(t, []event.PlayerLoadout{
		{UID: 1, CharacterID: CharacterConfigKnight, WeaponID: WeaponConfigBoomerangBlade, CharacterLevel: 1},
	}, 6)
	p := room.byUID[1]
	p.Pos = Vec2{X: 3.0, Y: 6.0}
	p.Facing = 0
	p.BaseCrit = 0 // deterministic non-crit damage

	room.spawnField(&FieldEntity{
		Kind:            knight.FieldKind_FIELD_FLAME_BANNER,
		OwnerID:         p.EntityID,
		OwnerUID:        p.UID,
		Pos:             Vec2{X: 5.5, Y: 6.0},
		DirAngle:        0,
		Radius:          flameBannerHalfWidth,
		Duration:        10.0,
		MaxDuration:     10.0,
		ChargeThreshold: 10,
		Tier:            1,
	})

	// 5 tightly clustered enemies within 0.6u (all inside flameBannerMinAOERadius = 1.2u)
	cluster := make([]*EnemyEntity, 5)
	for i := range cluster {
		cluster[i] = spawnTestDummyEnemy(room, Vec2{X: 8.5 + float32(i)*0.12, Y: 6.0}, 1000, false)
	}

	sender.drain(1)
	room.tryFireWeapon(p)
	boom := room.projectiles[0]
	boom.Facing = 0
	boom.Vel = Vec2{X: boom.Speed, Y: 0}
	boom.IsCrit = false

	// Run outbound pass until boomerang flips to returning
	for step := 0; step < 60 && !boom.BoomerangReturning; step++ {
		room.tickProjectiles(dt)
	}
	if !boom.BoomerangReturning {
		t.Fatal("expected boomerang to enter returning state")
	}

	outboundHits := make(map[uint32]int)
	for _, env := range sender.drain(1) {
		if de := env.GetDamageEvent(); de != nil {
			outboundHits[de.TargetId]++
		}
	}
	for i, e := range cluster {
		if outboundHits[e.EntityID] != 1 {
			t.Fatalf("enemy[%d] (id=%d) took %d flame AOE hits on outbound pass, want 1 (O(N), not O(N^2))",
				i, e.EntityID, outboundHits[e.EntityID])
		}
	}

	// Continue return pass until boomerang returns to caster: SplashHitEntities was cleared, so each enemy gets hit at most 1 more time
	for step := 0; step < 60 && len(room.projectiles) > 0; step++ {
		room.tickProjectiles(dt)
	}
	returnHits := make(map[uint32]int)
	for _, env := range sender.drain(1) {
		if de := env.GetDamageEvent(); de != nil {
			returnHits[de.TargetId]++
		}
	}
	for i, e := range cluster {
		if returnHits[e.EntityID] != 1 {
			t.Fatalf("enemy[%d] (id=%d) took %d flame AOE hits on return pass, want 1", i, e.EntityID, returnHits[e.EntityID])
		}
	}

	// Sanity check: single-shot explosive weapon (Grenade Launcher, Pierce=1) behavior is unchanged
	room.fields = nil
	room.enemies = nil
	p.WeaponID = WeaponConfigGrenade
	p.WeaponCD = 0
	p.Energy = p.MaxEnergy
	g1 := spawnTestDummyEnemy(room, Vec2{X: 8.0, Y: 6.0}, 500, false)
	g2 := spawnTestDummyEnemy(room, Vec2{X: 8.8, Y: 6.0}, 500, false)
	room.tryFireWeapon(p)
	room.projectiles[0].Vel = Vec2{X: room.projectiles[0].Speed, Y: 0}
	for step := 0; step < 30 && len(room.projectiles) > 0; step++ {
		room.tickProjectiles(dt)
	}
	if g1.HP >= 500 || g2.HP >= 500 {
		t.Fatalf("grenade launcher AOE splash should hit both nearby enemies: g1=%d g2=%d", g1.HP, g2.HP)
	}
}

func TestD2P1_BoomerangWallTurnaroundOwnerLeaveDownedAndTimeout(t *testing.T) {
	dt := float32((time.Second / 30).Seconds())

	// 1. Wall collision triggers immediate turnaround (before MaxRange expires)
	room, sender := newD2Room(t, []event.PlayerLoadout{
		{UID: 1, CharacterID: CharacterConfigKnight, WeaponID: WeaponConfigBoomerangBlade, CharacterLevel: 1},
		{UID: 2, CharacterID: CharacterConfigRanger, WeaponID: WeaponConfigPistol, CharacterLevel: 1},
	}, 6)
	p1 := room.byUID[1]
	p2 := room.byUID[2]
	p1.Pos = Vec2{X: room.geom.Width - 2.5, Y: 6.0}
	p1.Facing = 0 // facing east boundary wall (<= 2.5u away, well within MaxRange 9.5u)
	p2.Pos = Vec2{X: 4.0, Y: 6.0}

	room.tryFireWeapon(p1)
	boom := room.projectiles[0]
	boom.Facing = 0
	boom.Vel = Vec2{X: boom.Speed, Y: 0}
	for step := 0; step < 15 && !boom.BoomerangReturning; step++ {
		room.tickProjectiles(dt)
	}
	if !boom.BoomerangReturning {
		t.Fatal("boomerang hitting wall must turn around immediately")
	}
	if boom.BoomerangReturnTimer <= 2.0 || boom.BoomerangReturnTimer > boomerangReturnTimeout {
		t.Fatalf("unexpected return timer after wall turnaround: %v", boom.BoomerangReturnTimer)
	}

	// 2. Owner downed while boomerang is returning -> boomerang immediately despawns
	room.projectiles = nil
	p1.Pos = Vec2{X: 4.0, Y: 6.0}
	p1.WeaponCD = 0
	room.tryFireWeapon(p1)
	boomDown := room.projectiles[0]
	boomDown.Pos = Vec2{X: 12.0, Y: 6.0}
	boomDown.BoomerangReturning = true
	boomDown.BoomerangReturnTimer = boomerangReturnTimeout
	p1.Shield = 0
	room.damagePlayer(999, p1, p1.HP+50, p1.Pos) // downed because p2 is standing
	if !p1.Downed || !p1.Alive {
		t.Fatalf("expected p1 Downed=true Alive=true, got downed=%v alive=%v", p1.Downed, p1.Alive)
	}
	sender.drain(2)
	room.tickProjectiles(dt)
	if len(room.projectiles) != 0 {
		t.Fatalf("boomerang must despawn when owner is downed, left=%d", len(room.projectiles))
	}
	foundDespawn := false
	for _, env := range sender.drain(2) {
		if ds := env.GetEntityDespawn(); ds != nil && ds.Reason == knight.DespawnReason_DESPAWN_LIFETIME_END {
			for _, id := range ds.EntityIds {
				if id == boomDown.EntityID {
					foundDespawn = true
				}
			}
		}
	}
	if !foundDespawn {
		t.Fatal("expected DESPAWN_LIFETIME_END broadcast when owner downed")
	}

	// 3. Owner offline (removePlayer) while boomerang is returning -> boomerang immediately despawns
	room.revivePlayer(p1, 0)
	p1.WeaponCD = 0
	room.tryFireWeapon(p1)
	boomLeave := room.projectiles[0]
	boomLeave.Pos = Vec2{X: 12.0, Y: 6.0}
	boomLeave.BoomerangReturning = true
	boomLeave.BoomerangReturnTimer = boomerangReturnTimeout
	room.removePlayer(p1.UID, "disconnect")
	sender.drain(2)
	room.tickProjectiles(dt)
	if len(room.projectiles) != 0 {
		t.Fatalf("boomerang must despawn when owner leaves room, left=%d", len(room.projectiles))
	}

	// 4. 2.5s return timeout destroys boomerang even if owner keeps moving away
	room2, sender2 := newD2Room(t, []event.PlayerLoadout{
		{UID: 1, CharacterID: CharacterConfigKnight, WeaponID: WeaponConfigBoomerangBlade, CharacterLevel: 1},
	}, 6)
	owner := room2.byUID[1]
	owner.Pos = Vec2{X: 4.0, Y: 6.0}
	room2.tryFireWeapon(owner)
	boomTimeout := room2.projectiles[0]
	boomTimeout.Pos = Vec2{X: 14.0, Y: 6.0}
	boomTimeout.BoomerangReturning = true
	boomTimeout.BoomerangReturnTimer = boomerangReturnTimeout
	boomTimeout.Speed = 1.0 // slow enough to never reach owner within 2.5s
	sender2.drain(1)
	for step := 0; step < 80 && len(room2.projectiles) > 0; step++ {
		room2.tickProjectiles(dt)
	}
	if len(room2.projectiles) != 0 {
		t.Fatalf("boomerang must despawn after 2.5s return timeout, left=%d timer=%v", len(room2.projectiles), boomTimeout.BoomerangReturnTimer)
	}
	foundTimeoutDespawn := false
	for _, env := range sender2.drain(1) {
		if ds := env.GetEntityDespawn(); ds != nil && ds.Reason == knight.DespawnReason_DESPAWN_LIFETIME_END {
			for _, id := range ds.EntityIds {
				if id == boomTimeout.EntityID {
					foundTimeoutDespawn = true
				}
			}
		}
	}
	if !foundTimeoutDespawn {
		t.Fatal("expected DESPAWN_LIFETIME_END on 2.5s boomerang return timeout")
	}
}

func TestD2P1_VenomMineLifetimeWallArmAndCapEvictionDespawn(t *testing.T) {
	dt := float32((time.Second / 30).Seconds())
	room, sender := newD2Room(t, []event.PlayerLoadout{
		{UID: 1, CharacterID: CharacterConfigKnight, WeaponID: WeaponConfigVenomMine, CharacterLevel: 1},
	}, 6)
	p := room.byUID[1]

	// 1. Flight wall collision arms mine immediately without despawning
	p.Pos = Vec2{X: room.geom.Width - 1.8, Y: 6.0}
	p.Facing = 0
	room.tryFireWeapon(p)
	wallMine := room.projectiles[0]
	wallMine.Vel = Vec2{X: wallMine.Speed, Y: 0}
	for i := 0; i < 5 && !wallMine.MineArmed; i++ {
		room.tickProjectiles(dt)
	}
	if len(room.projectiles) != 1 || !wallMine.MineArmed || wallMine.Vel != (Vec2{}) {
		t.Fatalf("mine hitting wall must arm in place: projs=%d armed=%v vel=%+v", len(room.projectiles), wallMine.MineArmed, wallMine.Vel)
	}

	// 2. Armed mine expires after 12s lifetime with DESPAWN_LIFETIME_END
	sender.drain(1)
	for i := 0; i < 370 && len(room.projectiles) > 0; i++ { // ~12.3s at 30Hz
		room.tickProjectiles(dt)
	}
	if len(room.projectiles) != 0 {
		t.Fatalf("mine must despawn after 12s lifetime, left=%d remaining=%v", len(room.projectiles), wallMine.MineLifetime)
	}
	foundLifetimeDespawn := false
	for _, env := range sender.drain(1) {
		if ds := env.GetEntityDespawn(); ds != nil && ds.Reason == knight.DespawnReason_DESPAWN_LIFETIME_END {
			for _, id := range ds.EntityIds {
				if id == wallMine.EntityID {
					foundLifetimeDespawn = true
				}
			}
		}
	}
	if !foundLifetimeDespawn {
		t.Fatal("expected DESPAWN_LIFETIME_END broadcast when 12s mine lifetime expires")
	}

	// 3. Exceeding per-player cap (4) evicts oldest mine and emits EntityDespawn(DESPAWN_LIFETIME_END)
	p.Pos = Vec2{X: 6.0, Y: 6.0}
	var oldestID uint32
	for i := 0; i < 4; i++ {
		p.WeaponCD = 0
		p.Energy = p.MaxEnergy
		room.tryFireWeapon(p)
		if i == 0 {
			oldestID = room.projectiles[0].EntityID
		}
	}
	sender.drain(1)
	p.WeaponCD = 0
	p.Energy = p.MaxEnergy
	room.tryFireWeapon(p)

	foundEvictDespawn := false
	for _, env := range sender.drain(1) {
		if ds := env.GetEntityDespawn(); ds != nil && ds.Reason == knight.DespawnReason_DESPAWN_LIFETIME_END {
			for _, id := range ds.EntityIds {
				if id == oldestID {
					foundEvictDespawn = true
				}
			}
		}
	}
	if !foundEvictDespawn {
		t.Fatalf("expected EntityDespawn(DESPAWN_LIFETIME_END) for evicted oldest mine id=%d", oldestID)
	}
}

func TestD2P1_GravityGunWallAntiClipAndHolyMedicSkipSelfAndDowned(t *testing.T) {
	dt := float32((time.Second / 30).Seconds())

	// 1. Gravity gun pull across a solid interior wall must NOT clip enemy through the wall
	room, _ := newD2Room(t, []event.PlayerLoadout{
		{UID: 1, CharacterID: CharacterConfigMage, WeaponID: WeaponConfigGravityGun, CharacterLevel: 1},
	}, 2) // map 2 has interior solid walls
	wallIdx := -1
	for i, w := range room.geom.Walls {
		if w.MinX > 2 && w.MaxX < room.geom.Width-2 && w.MinY > 2 && w.MaxY < room.geom.Height-2 {
			wallIdx = i
			break
		}
	}
	if wallIdx < 0 {
		t.Fatal("expected interior wall in map 2 for gravity anti-clip test")
	}
	wall := room.geom.Walls[wallIdx]
	wallMidY := (wall.MinY + wall.MaxY) / 2
	impactCenter := Vec2{X: wall.MinX - 0.5, Y: wallMidY}
	enemyBehindWall := spawnTestDummyEnemy(room, Vec2{X: wall.MaxX + 0.8, Y: wallMidY}, 300, false)
	// Confirm enemy is within gravityPullDefaultRad (3.5u) of impactCenter so pull is actually attempted
	if !circlesOverlap(impactCenter, gravityPullDefaultRad, enemyBehindWall.Pos, enemyBehindWall.Radius) {
		// Place wall/enemy closer if wall is thick; adjust impactCenter just on left edge
		enemyBehindWall.Pos = Vec2{X: wall.MaxX + enemyBehindWall.Radius + 0.05, Y: wallMidY}
	}
	room.triggerGravityPull(room.byUID[1].EntityID, impactCenter, 6.0)
	if enemyBehindWall.Pos.X < wall.MaxX+enemyBehindWall.Radius-0.02 {
		t.Fatalf("gravity pull clipped enemy across wall [%.2f..%.2f]: enemyX=%.2f radius=%.2f",
			wall.MinX, wall.MaxX, enemyBehindWall.Pos.X, enemyBehindWall.Radius)
	}
	if circleHitsAnyWall(enemyBehindWall.Pos, enemyBehindWall.Radius-0.01, room.geom) {
		t.Fatalf("enemy left embedded inside wall after gravity pull: pos=%+v", enemyBehindWall.Pos)
	}

	// 2. Holy Medic Gun skips injured caster self AND skips injured Downed ally, damaging enemy behind
	roomMedic, senderMedic := newD2Room(t, []event.PlayerLoadout{
		{UID: 1, CharacterID: CharacterConfigPriest, WeaponID: WeaponConfigHolyMedicGun, CharacterLevel: 1},
		{UID: 2, CharacterID: CharacterConfigKnight, WeaponID: WeaponConfigPistol, CharacterLevel: 1},
	}, 6)
	healer := roomMedic.byUID[1]
	ally := roomMedic.byUID[2]
	healer.Pos = Vec2{X: 4.0, Y: 6.0}
	healer.Facing = 0
	healer.HP = healer.MaxHP - 30
	healer.Shield = 0
	ally.Pos = Vec2{X: 6.5, Y: 6.0}
	ally.Downed = true
	ally.HP = 0
	ally.Shield = 0
	enemy := spawnTestDummyEnemy(roomMedic, Vec2{X: 9.5, Y: 6.0}, 200, false)

	healerHPBefore := healer.HP
	healerShieldBefore := healer.Shield
	senderMedic.drain(1)
	roomMedic.tryFireWeapon(healer)
	bolt := roomMedic.projectiles[0]
	// Even if bolt starts right on caster's position, it must skip caster self
	bolt.Pos = healer.Pos
	bolt.Vel = Vec2{X: bolt.Speed, Y: 0}
	for i := 0; i < 25 && len(roomMedic.projectiles) > 0; i++ {
		roomMedic.tickProjectiles(dt)
	}
	if healer.HP != healerHPBefore || healer.Shield != healerShieldBefore {
		t.Fatalf("holy medic gun must NOT heal caster self: HP %d->%d Shield %d->%d", healerHPBefore, healer.HP, healerShieldBefore, healer.Shield)
	}
	if ally.HP != 0 || ally.Shield != 0 || !ally.Downed {
		t.Fatalf("holy medic gun must NOT heal Downed ally: hp=%d shield=%d downed=%v", ally.HP, ally.Shield, ally.Downed)
	}
	if enemy.HP >= 200 {
		t.Fatalf("holy medic bolt should pierce past self & downed ally to damage enemy behind, enemy HP=%d", enemy.HP)
	}
	for _, env := range senderMedic.drain(1) {
		if ce := env.GetComboEvent(); ce != nil && ce.Kind == knight.ComboEventKind_COMBO_ALLY_HEAL {
			t.Fatalf("unexpected COMBO_ALLY_HEAL emitted for self/downed ally: %+v", ce)
		}
	}
}

func TestD2P1_LubanAndConfigRegistryBoundsValidation(t *testing.T) {
	t.Cleanup(ResetConfigRegistryForTest)
	ResetConfigRegistryForTest()

	reg := DefaultConfigRegistry()

	// Valid D2 bounds pass in ConfigRegistry
	validEntries := []ConfigOverrideEntry{
		{
			Scope:   ConfigScopeWeapon,
			ItemKey: "15",
			Patch: map[string]any{
				"charge_max_sec": 10.0,
				"element_type":   31,
				"special_value":  100.0,
			},
		},
		{
			Scope:   ConfigScopeWeapon,
			ItemKey: "1",
			Patch: map[string]any{
				"charge_max_sec": 0.0,
				"element_type":   0,
				"special_value":  0.0,
			},
		},
	}
	if _, err := reg.ValidateAndMerge(validEntries); err != nil {
		t.Fatalf("valid D2 weapon override bounds should pass: %v", err)
	}

	// Out-of-bounds D2 values rejected in ConfigRegistry
	invalidEntries := []struct {
		name  string
		entry ConfigOverrideEntry
	}{
		{"charge_max_sec > 10", ConfigOverrideEntry{Scope: ConfigScopeWeapon, ItemKey: "15", Patch: map[string]any{"charge_max_sec": 10.1}}},
		{"charge_max_sec == 0 on bow", ConfigOverrideEntry{Scope: ConfigScopeWeapon, ItemKey: "15", Patch: map[string]any{"charge_max_sec": 0.0}}},
		{"charge_max_sec < 0", ConfigOverrideEntry{Scope: ConfigScopeWeapon, ItemKey: "1", Patch: map[string]any{"charge_max_sec": -0.1}}},
		{"element_type > 31", ConfigOverrideEntry{Scope: ConfigScopeWeapon, ItemKey: "16", Patch: map[string]any{"element_type": 32}}},
		{"special_value > 100", ConfigOverrideEntry{Scope: ConfigScopeWeapon, ItemKey: "15", Patch: map[string]any{"special_value": 100.1}}},
		{"special_value < 0", ConfigOverrideEntry{Scope: ConfigScopeWeapon, ItemKey: "15", Patch: map[string]any{"special_value": -1.0}}},
	}
	for _, tc := range invalidEntries {
		if _, err := reg.ValidateAndMerge([]ConfigOverrideEntry{tc.entry}); err == nil {
			t.Fatalf("ConfigRegistry should reject %s", tc.name)
		}
	}

	// parseWeaponTable bounds validation: fireMode, elementType, chargeMaxSec, specialValue
	baseRow := `[{"id":1,"codeName":"pistol","displayName":"P","category":0,"fireMode":%d,"rarity":0,"shopPrice":0,"cooldownSec":0.2,"damage":10,"projectileSpeed":18,"range":12,"projectileRadius":0.2,"projectileConfigId":1,"pelletCount":1,"spreadDeg":0,"inaccuracyDeg":0,"critRate":0,"burstCount":1,"burstIntervalSec":0,"pierceCount":1,"splashRadius":0,"energyCost":0,"muzzleOffsetTiles":0.3,"bounceCount":0,"canDestroyBullets":false,"meleeArcDeg":0,"meleeHalfWidth":0,"lungeDistance":0,"knockbackForce":0,"chainRadius":0,"homingTurnRateDeg":0,"chargeMaxSec":%v,"elementType":%d,"specialValue":%v}]`
	if _, _, err := parseWeaponTable([]byte(fmt.Sprintf(baseRow, uint8(FireFlareMark), 10.0, 31, 100.0))); err != nil {
		t.Fatalf("parseWeaponTable valid boundary row failed: %v", err)
	}
	badTables := []struct {
		name string
		raw  string
	}{
		{"fireMode > FireFlareMark", fmt.Sprintf(baseRow, uint8(FireFlareMark)+1, 0, 0, 0)},
		{"chargeMaxSec > 10", fmt.Sprintf(baseRow, 0, 10.1, 0, 0)},
		{"elementType > 31", fmt.Sprintf(baseRow, 0, 0, 32, 0)},
		{"specialValue > 100", fmt.Sprintf(baseRow, 0, 0, 0, 100.1)},
	}
	for _, tc := range badTables {
		if _, _, err := parseWeaponTable([]byte(tc.raw)); err == nil {
			t.Fatalf("parseWeaponTable should reject %s", tc.name)
		}
	}
}
