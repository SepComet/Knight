package world

import (
	"math"
	"testing"

	"knight-server/internal/event"
	knight "knight-server/protogen"
)

func TestPhase2_ElementStaffTriElementOrbsRotateAndSyncMask(t *testing.T) {
	room, sender := newD2Room(t, []event.PlayerLoadout{
		{UID: 1, CharacterID: CharacterConfigMage, WeaponID: WeaponConfigElementStaff, CharacterLevel: 1},
	}, 6)
	p := room.byUID[1]
	p.Pos = Vec2{X: 8, Y: 8}
	p.Facing = 0
	p.Energy = 100

	burn := uint32(knight.ElementStatusFlag_ELEMENT_STATUS_BURN)
	freeze := uint32(knight.ElementStatusFlag_ELEMENT_STATUS_FREEZE)
	shock := uint32(knight.ElementStatusFlag_ELEMENT_STATUS_SHOCK)

	// Volley 0 -> [Burn, Freeze, Shock]
	room.tryFireWeapon(p)
	if len(room.projectiles) != 3 {
		t.Fatalf("expected 3 orbs on volley 0, got %d", len(room.projectiles))
	}
	want0 := []uint32{burn, freeze, shock}
	for i, w := range want0 {
		if room.projectiles[i].ElementType != w || room.projectiles[i].toProto().ElementStatusMask != w {
			t.Fatalf("volley 0 orb[%d] elem=%d proto=%d, want %d", i, room.projectiles[i].ElementType, room.projectiles[i].toProto().ElementStatusMask, w)
		}
	}

	// Verify spawn broadcast carries element_status_mask
	var spawned []*knight.EntityState
	for _, env := range sender.drain(1) {
		if sp := env.GetEntitySpawn(); sp != nil {
			spawned = append(spawned, sp.Entities...)
		}
	}
	if len(spawned) != 3 {
		t.Fatalf("expected 3 spawned entities, got %d", len(spawned))
	}
	for i, w := range want0 {
		if spawned[i].ElementStatusMask != w {
			t.Fatalf("spawned[%d].ElementStatusMask = %d, want %d", i, spawned[i].ElementStatusMask, w)
		}
	}

	// Volley 1 -> [Freeze, Shock, Burn]
	room.projectiles = nil
	p.WeaponCD = 0
	room.tryFireWeapon(p)
	want1 := []uint32{freeze, shock, burn}
	for i, w := range want1 {
		if room.projectiles[i].ElementType != w {
			t.Fatalf("volley 1 orb[%d] elem=%d, want %d", i, room.projectiles[i].ElementType, w)
		}
	}

	// Volley 2 -> [Shock, Burn, Freeze]
	room.projectiles = nil
	p.WeaponCD = 0
	room.tryFireWeapon(p)
	want2 := []uint32{shock, burn, freeze}
	for i, w := range want2 {
		if room.projectiles[i].ElementType != w {
			t.Fatalf("volley 2 orb[%d] elem=%d, want %d", i, room.projectiles[i].ElementType, w)
		}
	}
}

func TestPhase2_CrossElementReactions(t *testing.T) {
	t.Run("Shatter_ConsumesFreeze_AppliesVulnerable", func(t *testing.T) {
		room, sender := newD2Room(t, []event.PlayerLoadout{
			{UID: 1, CharacterID: CharacterConfigKnight, WeaponID: WeaponConfigPistol, CharacterLevel: 1},
		}, 6)
		p := room.byUID[1]
		e1 := spawnTestDummyEnemy(room, Vec2{X: 10, Y: 10}, 500, false)
		e2 := spawnTestDummyEnemy(room, Vec2{X: 11.5, Y: 10}, 500, false)

		// Apply Freeze first, then Burn -> SHATTER
		room.applyEnemyFreezeBy(e1, p.EntityID, p.UID, 2.5)
		sender.drain(1)
		room.applyEnemyBurn(e1, p.EntityID, p.UID, 3.0, 10)

		if e1.FreezeTimer != 0 {
			t.Fatalf("SHATTER must consume FreezeTimer, got %v", e1.FreezeTimer)
		}
		if e1.VulnerableTimer < shatterVulnerableSec-0.01 || e1.VulnerableMult < shatterVulnerableMult {
			t.Fatalf("expected shatter vulnerability on primary target: timer=%v mult=%v", e1.VulnerableTimer, e1.VulnerableMult)
		}
		if e2.HP >= 500 || e2.VulnerableTimer <= 0 {
			t.Fatalf("expected shatter AOE & vulnerability on neighbor: hp=%d vuln=%v", e2.HP, e2.VulnerableTimer)
		}
		var sawShatter bool
		for _, env := range sender.drain(1) {
			if ce := env.GetComboEvent(); ce != nil && ce.Kind == knight.ComboEventKind_COMBO_ELEMENT_SHATTER {
				sawShatter = true
			}
		}
		if !sawShatter {
			t.Fatal("expected COMBO_ELEMENT_SHATTER broadcast")
		}

		// Reverse order: Burn first, then incoming Freeze -> consumes incoming Freeze (stays 0)
		e3 := spawnTestDummyEnemy(room, Vec2{X: 18, Y: 10}, 500, false)
		room.applyEnemyBurn(e3, p.EntityID, p.UID, 3.0, 10)
		room.applyEnemyFreezeBy(e3, p.EntityID, p.UID, 2.5)
		if e3.FreezeTimer != 0 {
			t.Fatalf("reverse SHATTER must not leave FreezeTimer active, got %v", e3.FreezeTimer)
		}
	})

	t.Run("VenomBlast_SpreadsPoisonAndBurn_NoLoop", func(t *testing.T) {
		room, sender := newD2Room(t, []event.PlayerLoadout{
			{UID: 1, CharacterID: CharacterConfigKnight, WeaponID: WeaponConfigPistol, CharacterLevel: 1},
		}, 6)
		p := room.byUID[1]
		e1 := spawnTestDummyEnemy(room, Vec2{X: 10, Y: 10}, 500, false)
		e2 := spawnTestDummyEnemy(room, Vec2{X: 12.0, Y: 10}, 500, false)

		room.applyEnemyPoison(e1, p.EntityID, p.UID, 4.0, 7)
		sender.drain(1)
		room.applyEnemyBurn(e1, p.EntityID, p.UID, 3.0, 8)

		if e2.PoisonTimer <= 0 || e2.BurnTimer <= 0 || e2.HP >= 500 {
			t.Fatalf("VENOM_BLAST should damage and spread poison+burn to neighbor: hp=%d poison=%v burn=%v", e2.HP, e2.PoisonTimer, e2.BurnTimer)
		}
		if e1.PoisonTimer <= 0 || e1.BurnTimer <= 0 {
			t.Fatalf("VENOM_BLAST should preserve Poison & Burn timers on primary: poison=%v burn=%v", e1.PoisonTimer, e1.BurnTimer)
		}
		var count int
		for _, env := range sender.drain(1) {
			if ce := env.GetComboEvent(); ce != nil && ce.Kind == knight.ComboEventKind_COMBO_ELEMENT_VENOM_BLAST {
				count++
			}
		}
		if count != 1 {
			t.Fatalf("expected exactly 1 COMBO_ELEMENT_VENOM_BLAST (no loop), got %d", count)
		}
	})

	t.Run("Overload_KnockbackStunAndThrottle", func(t *testing.T) {
		room, sender := newD2Room(t, []event.PlayerLoadout{
			{UID: 1, CharacterID: CharacterConfigKnight, WeaponID: WeaponConfigPistol, CharacterLevel: 1},
		}, 6)
		p := room.byUID[1]
		e1 := spawnTestDummyEnemy(room, Vec2{X: 10, Y: 10}, 500, false)
		e2 := spawnTestDummyEnemy(room, Vec2{X: 11.2, Y: 10}, 500, false)
		e2StartX := e2.Pos.X

		room.applyEnemyBurn(e1, p.EntityID, p.UID, 3.0, 8)
		sender.drain(1)
		room.applyEnemyShock(e1, p.EntityID, p.UID, 3.0)

		if e1.StunTimer <= 0 || e2.StunTimer <= 0 {
			t.Fatalf("OVERLOAD must stun targets: e1=%v e2=%v", e1.StunTimer, e2.StunTimer)
		}
		if e2.Pos.X <= e2StartX+0.2 {
			t.Fatalf("OVERLOAD must knock neighbor away: startX=%v afterX=%v", e2StartX, e2.Pos.X)
		}
		if e1.BurnTimer <= 0 || e1.ShockTimer <= 0 {
			t.Fatalf("OVERLOAD must preserve Burn & Shock timers: burn=%v shock=%v", e1.BurnTimer, e1.ShockTimer)
		}

		// Immediate re-application within 0.65s must NOT re-trigger
		var firstCount int
		for _, env := range sender.drain(1) {
			if ce := env.GetComboEvent(); ce != nil && ce.Kind == knight.ComboEventKind_COMBO_ELEMENT_OVERLOAD {
				firstCount++
			}
		}
		if firstCount != 1 {
			t.Fatalf("expected 1 COMBO_ELEMENT_OVERLOAD, got %d", firstCount)
		}
		room.applyEnemyShock(e1, p.EntityID, p.UID, 3.0)
		for _, env := range sender.drain(1) {
			if ce := env.GetComboEvent(); ce != nil && ce.Kind == knight.ComboEventKind_COMBO_ELEMENT_OVERLOAD {
				t.Fatal("OVERLOAD must be throttled by ElementReactionCD")
			}
		}
	})
}

func TestPhase2_NewTalents13To18(t *testing.T) {
	t.Run("T13_MultiShot_SpreadSingleChargeBeam", func(t *testing.T) {
		room, sender := newD3TestRoom(t, 2013, 6, []uint64{101})
		p := room.byUID[101]
		p.Energy = 200
		room.grantTalent(p, TalentMultiShot)

		// Spread (ElementStaff: base 3 -> 5)
		p.WeaponID = WeaponConfigElementStaff
		p.WeaponCD = 0
		room.projectiles = nil
		room.tryFireWeapon(p)
		if len(room.projectiles) != 5 {
			t.Fatalf("MultiShot spread expected 5 projectiles, got %d", len(room.projectiles))
		}

		// Single (Pistol: 1 -> 2 twin projectiles with 65% dmg on twin)
		p.WeaponID = WeaponConfigPistol
		p.WeaponCD = 0
		room.projectiles = nil
		room.tryFireWeapon(p)
		if len(room.projectiles) != 2 {
			t.Fatalf("MultiShot single expected 2 projectiles, got %d", len(room.projectiles))
		}
		wantTwin := ScaleDamage(room.projectiles[0].Damage, talentMultiShotTwinDmgMult)
		if room.projectiles[1].Damage != wantTwin {
			t.Fatalf("MultiShot twin dmg=%d, want %d", room.projectiles[1].Damage, wantTwin)
		}

		// Charge (CompositeBow: 1 -> 2)
		p.WeaponID = WeaponConfigCompositeBow
		p.WeaponCD = 0
		p.ChargeTime = 0.9
		p.ChargeMaxSec = 0.9
		room.projectiles = nil
		room.releaseChargeWeapon(p, room.weaponConfig(p.WeaponID))
		if len(room.projectiles) != 2 {
			t.Fatalf("MultiShot charge expected 2 arrows, got %d", len(room.projectiles))
		}

		// Beam (PulseLaser: fires 2 BeamEvents)
		p.WeaponID = WeaponConfigPulseLaser
		p.WeaponCD = 0
		sender.drain(101)
		room.tryFireWeapon(p)
		beamCount := 0
		for _, env := range sender.drain(101) {
			if env.GetBeamEvent() != nil {
				beamCount++
			}
		}
		if beamCount != 2 {
			t.Fatalf("MultiShot beam expected 2 BeamEvents, got %d", beamCount)
		}
	})

	t.Run("T14_SwordWave_SoloAndFieldFan", func(t *testing.T) {
		room, sender := newD3TestRoom(t, 2014, 6, []uint64{101})
		p := room.byUID[101]
		p.WeaponID = WeaponConfigIronSword
		p.Pos = Vec2{X: 8, Y: 8}
		p.Facing = 0
		room.grantTalent(p, TalentSwordWave)

		// Solo melee -> 1 piercing arcane wave, MeleeEvent.EnhanceFlags == 0
		sender.drain(101)
		room.tryFireWeapon(p)
		if len(room.projectiles) != 1 || room.projectiles[0].PierceLeft != talentSwordWavePierce {
			t.Fatalf("SwordWave solo expected 1 wave with pierce=%d, got %+v", talentSwordWavePierce, room.projectiles)
		}
		for _, env := range sender.drain(101) {
			if me := env.GetMeleeEvent(); me != nil && me.EnhanceFlags != 0 {
				t.Fatalf("solo SwordWave MeleeEvent.EnhanceFlags=%d, want 0", me.EnhanceFlags)
			}
		}

		// Near FlameBanner -> 3 fan waves
		room.spawnField(&FieldEntity{
			Kind:            knight.FieldKind_FIELD_FLAME_BANNER,
			OwnerID:         p.EntityID,
			OwnerUID:        p.UID,
			Pos:             Vec2{X: 9.0, Y: 8},
			DirAngle:        0,
			Radius:          flameBannerHalfWidth,
			Duration:        8.0,
			MaxDuration:     8.0,
			ChargeThreshold: flameBannerChargeGoal,
			Tier:            1,
		})
		room.projectiles = nil
		p.WeaponCD = 0
		room.tryFireWeapon(p)
		if len(room.projectiles) != 3 {
			t.Fatalf("SwordWave near FlameBanner expected 3 fan waves, got %d", len(room.projectiles))
		}
	})

	t.Run("T15_ElementalCatalyst_DeathContagionAndBoost", func(t *testing.T) {
		room, _ := newD3TestRoom(t, 2015, 6, []uint64{101})
		p := room.byUID[101]
		room.grantTalent(p, TalentElementalCatalyst)

		eDead := spawnTestDummyEnemy(room, Vec2{X: 10, Y: 10}, 50, false)
		eNear := spawnTestDummyEnemy(room, Vec2{X: 12.0, Y: 10}, 300, false)
		room.applyEnemyBurn(eDead, p.EntityID, p.UID, 3.0, 8)
		room.damageEnemy(p.EntityID, p.UID, eDead, 100, eDead.Pos)

		if eNear.HP >= 300 || eNear.BurnTimer <= 0 {
			t.Fatalf("ElementalCatalyst death nova should damage and spread Burn: hp=%d burn=%v", eNear.HP, eNear.BurnTimer)
		}
	})

	t.Run("T16_ThunderPulse_OnSkillCast", func(t *testing.T) {
		room, sender := newD3TestRoom(t, 2016, 6, []uint64{101})
		p := room.byUID[101]
		p.Pos = Vec2{X: 10, Y: 10}
		p.SkillID = SkillConfigFlameBanner
		p.SkillCD = 0
		room.grantTalent(p, TalentThunderPulse)

		e1 := spawnTestDummyEnemy(room, Vec2{X: 11.5, Y: 10}, 200, false)
		e2 := spawnTestDummyEnemy(room, Vec2{X: 12.5, Y: 10}, 200, false)
		e3 := spawnTestDummyEnemy(room, Vec2{X: 13.5, Y: 10}, 200, false)
		e4 := spawnTestDummyEnemy(room, Vec2{X: 14.0, Y: 10}, 200, false)
		sender.drain(101)

		room.triggerPlayerSkill(p, &knight.InputCmd{Seq: 1})

		hitCount := 0
		for _, e := range []*EnemyEntity{e1, e2, e3, e4} {
			if e.HP < 200 && e.ShockTimer > 0 {
				hitCount++
			}
		}
		if hitCount != 3 || e4.HP != 200 {
			t.Fatalf("ThunderPulse should strike 3 nearest enemies: hitCount=%d e4.HP=%d", hitCount, e4.HP)
		}
		comboCount := 0
		for _, env := range sender.drain(101) {
			if ce := env.GetComboEvent(); ce != nil && ce.Kind == knight.ComboEventKind_COMBO_SHOCK_CHAIN {
				comboCount++
			}
		}
		if comboCount != 3 {
			t.Fatalf("expected 3 COMBO_SHOCK_CHAIN broadcasts, got %d", comboCount)
		}
	})

	t.Run("T17_GiantFields_ExpandsRadiusAndDuration", func(t *testing.T) {
		room, _ := newD3TestRoom(t, 2017, 6, []uint64{101})
		p := room.byUID[101]
		room.grantTalent(p, TalentGiantFields)

		cfg := mustSkillConfig(SkillConfigFlameBanner)
		f := room.spawnField(&FieldEntity{
			Kind:            knight.FieldKind_FIELD_FLAME_BANNER,
			OwnerID:         p.EntityID,
			OwnerUID:        p.UID,
			Pos:             Vec2{X: 10, Y: 10},
			Radius:          flameBannerHalfWidth,
			Duration:        cfg.DurationSec,
			MaxDuration:     cfg.DurationSec,
			ChargeThreshold: flameBannerChargeGoal,
			Tier:            1,
		})
		if math.Abs(float64(f.Radius-flameBannerHalfWidth*talentGiantFieldsRadiusMult)) > 1e-4 {
			t.Fatalf("GiantFields radius=%v, want %v", f.Radius, flameBannerHalfWidth*talentGiantFieldsRadiusMult)
		}
		if math.Abs(float64(f.Duration-(cfg.DurationSec+talentGiantFieldsDurationBonus))) > 1e-4 {
			t.Fatalf("GiantFields duration=%v, want %v", f.Duration, cfg.DurationSec+talentGiantFieldsDurationBonus)
		}
	})

	t.Run("T18_CoopElementalAmmo_NearAllyAndThroughField", func(t *testing.T) {
		room, _ := newD3TestRoom(t, 2018, 6, []uint64{101, 102})
		p1, p2 := room.byUID[101], room.byUID[102]
		p1.Pos = Vec2{X: 10, Y: 10}
		p2.Pos = Vec2{X: 13, Y: 10} // 3.0u <= 5.0u
		p1.WeaponID = WeaponConfigPistol
		room.grantTalent(p1, TalentCoopElementalAmmo)

		// Near ally -> cycles Burn -> Freeze -> Shock
		want := []uint32{
			uint32(knight.ElementStatusFlag_ELEMENT_STATUS_BURN),
			uint32(knight.ElementStatusFlag_ELEMENT_STATUS_FREEZE),
			uint32(knight.ElementStatusFlag_ELEMENT_STATUS_SHOCK),
		}
		for i, w := range want {
			room.projectiles = nil
			p1.WeaponCD = 0
			room.tryFireWeapon(p1)
			if len(room.projectiles) != 1 || room.projectiles[0].ElementType != w {
				t.Fatalf("shot %d elem=%v, want %d", i, room.projectiles, w)
			}
		}

		// Far from ally, shooting through ally field -> imbues element
		p2.Pos = Vec2{X: 22, Y: 18}
		field := room.spawnField(&FieldEntity{
			Kind:            knight.FieldKind_FIELD_FLAME_BANNER,
			OwnerID:         p2.EntityID,
			OwnerUID:        p2.UID,
			Pos:             Vec2{X: 12, Y: 10},
			DirAngle:        0,
			Radius:          flameBannerHalfWidth,
			Duration:        8.0,
			MaxDuration:     8.0,
			ChargeThreshold: flameBannerChargeGoal,
			Tier:            1,
		})
		proj := room.createProjectileFull(p1.EntityID, p1.UID, true, ProjConfigPistol, Vec2{X: 11, Y: 10}, 0, 20, 10, 0.15, 10, 0, 1, 0)
		room.onProjectilePassFields(proj, proj.Pos, Vec2{X: field.Pos.X + 1.0, Y: 10}, 0)
		if proj.ElementType == 0 {
			t.Fatal("expected CoopElementalAmmo to imbue projectile crossing ally field")
		}
	})
}

func TestPhase2_DamageEventFeedbackFlagsDistinguishDoTReactionAndVulnerability(t *testing.T) {
	room, sender := newD2Room(t, []event.PlayerLoadout{
		{UID: 1, CharacterID: CharacterConfigKnight, WeaponID: WeaponConfigPistol, CharacterLevel: 1},
	}, 6)
	p := room.byUID[1]
	e := spawnTestDummyEnemy(room, Vec2{X: 10, Y: 10}, 500, false)

	// 1. Burn DoT tick -> DAMAGE_FEEDBACK_DOT_BURN, no DamagedTimer hit-flash
	room.applyEnemyBurn(e, p.EntityID, p.UID, 3.0, 10)
	e.DamagedTimer = 0
	sender.drain(1)
	room.tickEnemyBurn(e, 0.5)
	var sawBurnDoT bool
	for _, env := range sender.drain(1) {
		if de := env.GetDamageEvent(); de != nil {
			if de.DamageFlags&uint32(knight.DamageFeedbackFlag_DAMAGE_FEEDBACK_DOT_BURN) != 0 {
				sawBurnDoT = true
			}
		}
	}
	if !sawBurnDoT {
		t.Fatal("expected Burn DoT tick to set DAMAGE_FEEDBACK_DOT_BURN")
	}
	if e.DamagedTimer != 0 {
		t.Fatalf("Burn DoT tick must not trigger DamagedTimer hit-flash, got %v", e.DamagedTimer)
	}

	// 2. Poison DoT tick -> DAMAGE_FEEDBACK_DOT_POISON without VULNERABLE_AMP
	e.PoisonTimer = 4.0
	e.PoisonTickTimer = 0.5
	e.PoisonDamageTick = 7
	e.PoisonOwnerID = p.EntityID
	e.PoisonOwnerUID = p.UID
	e.DamagedTimer = 0
	sender.drain(1)
	room.tickEnemyPoison(e, 0.5)
	var sawPoisonDoT bool
	for _, env := range sender.drain(1) {
		if de := env.GetDamageEvent(); de != nil {
			if de.DamageFlags&uint32(knight.DamageFeedbackFlag_DAMAGE_FEEDBACK_DOT_POISON) != 0 {
				sawPoisonDoT = true
				if de.DamageFlags&uint32(knight.DamageFeedbackFlag_DAMAGE_FEEDBACK_VULNERABLE_AMP) != 0 {
					t.Fatalf("Poison DoT tick must not carry VULNERABLE_AMP, flags=%d", de.DamageFlags)
				}
			}
		}
	}
	if !sawPoisonDoT {
		t.Fatal("expected Poison DoT tick to set DAMAGE_FEEDBACK_DOT_POISON")
	}

	// 3. Direct hit on poisoned enemy -> DAMAGE_FEEDBACK_VULNERABLE_AMP
	sender.drain(1)
	room.damageEnemy(p.EntityID, p.UID, e, 20, e.Pos)
	var sawVulnAmp bool
	for _, env := range sender.drain(1) {
		if de := env.GetDamageEvent(); de != nil &&
			de.DamageFlags&uint32(knight.DamageFeedbackFlag_DAMAGE_FEEDBACK_VULNERABLE_AMP) != 0 {
			sawVulnAmp = true
		}
	}
	if !sawVulnAmp {
		t.Fatal("expected direct hit on poisoned enemy to set DAMAGE_FEEDBACK_VULNERABLE_AMP")
	}

	// 4. Cross-element reaction blast -> DAMAGE_FEEDBACK_REACTION_BLAST
	e2 := spawnTestDummyEnemy(room, Vec2{X: 16, Y: 10}, 500, false)
	room.applyEnemyFreezeBy(e2, p.EntityID, p.UID, 2.5)
	sender.drain(1)
	room.applyEnemyBurn(e2, p.EntityID, p.UID, 3.0, 10)
	var sawReactionBlast bool
	for _, env := range sender.drain(1) {
		if de := env.GetDamageEvent(); de != nil &&
			de.DamageFlags&uint32(knight.DamageFeedbackFlag_DAMAGE_FEEDBACK_REACTION_BLAST) != 0 {
			sawReactionBlast = true
		}
	}
	if !sawReactionBlast {
		t.Fatal("expected cross-element shatter blast to set DAMAGE_FEEDBACK_REACTION_BLAST")
	}
}
