package world

import (
	"math"
	"testing"
	"time"

	"knight-server/internal/event"
	knight "knight-server/protogen"
)

func newC5Room(t *testing.T, loadouts []event.PlayerLoadout, mapID uint32) (*Room, *fakeSender) {
	t.Helper()
	sender := newFakeSender()
	uids := make([]uint64, len(loadouts))
	for i, lo := range loadouts {
		uids[i] = lo.UID
	}
	room, _ := newRoomOnMap(roomConfig{
		roomID:             500,
		seed:               2026,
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

func TestC5ProgressionTiersAndUpgradeCosts(t *testing.T) {
	knightCfg, ok := GetCharacterConfig(CharacterConfigKnight)
	if !ok {
		t.Fatal("knight config missing")
	}
	if MaxCharacterLevel != 7 {
		t.Fatalf("MaxCharacterLevel = %d, want 7", MaxCharacterLevel)
	}

	wantCosts := []uint64{50, 100, 150, 250, 400, 600}
	gotCosts := CharacterUpgradeCosts()
	if len(gotCosts) != len(wantCosts) {
		t.Fatalf("CharacterUpgradeCosts len = %d, want %d", len(gotCosts), len(wantCosts))
	}
	for lv := uint32(1); lv <= 6; lv++ {
		if c := CharacterUpgradeCost(lv); c != wantCosts[lv-1] {
			t.Fatalf("CharacterUpgradeCost(%d) = %d, want %d", lv, c, wantCosts[lv-1])
		}
		if gotCosts[lv-1] != wantCosts[lv-1] {
			t.Fatalf("CharacterUpgradeCosts[%d] = %d, want %d", lv-1, gotCosts[lv-1], wantCosts[lv-1])
		}
	}
	if CharacterUpgradeCost(0) != 0 || CharacterUpgradeCost(7) != 0 || CharacterUpgradeCost(99) != 0 {
		t.Fatalf("out-of-bounds CharacterUpgradeCost should return 0: lv0=%d lv7=%d lv99=%d",
			CharacterUpgradeCost(0), CharacterUpgradeCost(7), CharacterUpgradeCost(99))
	}

	// Verify exact tier thresholds Lv1 -> Lv7
	if CharacterMaxHP(knightCfg, 1) != knightCfg.BaseHP || CharacterMaxHP(knightCfg, 2) != knightCfg.BaseHP+15 {
		t.Fatalf("Lv2 HP tier mismatch: lv1=%d lv2=%d", CharacterMaxHP(knightCfg, 1), CharacterMaxHP(knightCfg, 2))
	}
	if CharacterMaxShield(knightCfg, 2) != knightCfg.BaseShield || CharacterMaxShield(knightCfg, 3) != knightCfg.BaseShield+15 {
		t.Fatalf("Lv3 Shield tier mismatch: lv2=%d lv3=%d", CharacterMaxShield(knightCfg, 2), CharacterMaxShield(knightCfg, 3))
	}
	if CharacterMaxEnergy(knightCfg, 3) != knightCfg.BaseEnergy || CharacterMaxEnergy(knightCfg, 4) != knightCfg.BaseEnergy+40 {
		t.Fatalf("Lv4 Energy tier mismatch: lv3=%d lv4=%d", CharacterMaxEnergy(knightCfg, 3), CharacterMaxEnergy(knightCfg, 4))
	}
	if CharacterSkillCooldownScale(4) != 1.0 || math.Abs(float64(CharacterSkillCooldownScale(5)-0.8)) > 1e-6 {
		t.Fatalf("Lv5 CD scale mismatch: lv4=%v lv5=%v", CharacterSkillCooldownScale(4), CharacterSkillCooldownScale(5))
	}
	if CharacterPassiveUnlocked(5) || !CharacterPassiveUnlocked(6) {
		t.Fatalf("Lv6 passive unlock mismatch: lv5=%v lv6=%v", CharacterPassiveUnlocked(5), CharacterPassiveUnlocked(6))
	}
	if CharacterDamageScale(6) != 1.0 || math.Abs(CharacterDamageScale(7)-1.10) > 1e-6 {
		t.Fatalf("Lv7 damage scale mismatch: lv6=%v lv7=%v", CharacterDamageScale(6), CharacterDamageScale(7))
	}
	if CharacterBaseCrit(knightCfg, 6) != knightCfg.BaseCrit || math.Abs(float64(CharacterBaseCrit(knightCfg, 7)-(knightCfg.BaseCrit+0.05))) > 1e-6 {
		t.Fatalf("Lv7 crit mismatch: lv6=%v lv7=%v", CharacterBaseCrit(knightCfg, 6), CharacterBaseCrit(knightCfg, 7))
	}
}

func TestC5AllSixPassivesLv5VsLv6(t *testing.T) {
	// 1. 骑士「破盾庇护」
	room, _ := newC5Room(t, []event.PlayerLoadout{
		{UID: 1, CharacterID: CharacterConfigKnight, WeaponID: WeaponConfigPistol, CharacterLevel: 5},
		{UID: 2, CharacterID: CharacterConfigKnight, WeaponID: WeaponConfigPistol, CharacterLevel: 6},
	}, 6)
	k5, k6 := room.byUID[1], room.byUID[2]
	k5.Shield, k6.Shield = 10, 10
	room.damagePlayer(999, k5, 50, k5.Pos)
	room.damagePlayer(999, k6, 50, k6.Pos)
	if k5.InvulnTimer != 0 {
		t.Fatalf("Lv5 knight should not get break-shield invuln, got %v", k5.InvulnTimer)
	}
	if math.Abs(float64(k6.InvulnTimer-0.5)) > 1e-4 {
		t.Fatalf("Lv6 knight break-shield invuln = %v, want 0.5", k6.InvulnTimer)
	}

	// 2. 游侠「致命穿透」
	room, _ = newC5Room(t, []event.PlayerLoadout{
		{UID: 1, CharacterID: CharacterConfigRanger, WeaponID: WeaponConfigPistol, CharacterLevel: 5},
		{UID: 2, CharacterID: CharacterConfigRanger, WeaponID: WeaponConfigPistol, CharacterLevel: 6},
	}, 6)
	r5, r6 := room.byUID[1], room.byUID[2]
	w := GetWeaponConfig(WeaponConfigPistol)
	p5 := room.createPlayerProjectile(r5, w, 0, 20, true, 1)
	p6 := room.createPlayerProjectile(r6, w, 0, 20, true, 1)
	p6NonCrit := room.createPlayerProjectile(r6, w, 0, 20, false, 1)
	if p5.PierceLeft != 1 || p6.PierceLeft != 2 || p6.HitEntities == nil || p6NonCrit.PierceLeft != 1 {
		t.Fatalf("ranger crit pierce mismatch: lv5=%d lv6Crit=%d(hitSet=%v) lv6NoCrit=%d",
			p5.PierceLeft, p6.PierceLeft, p6.HitEntities != nil, p6NonCrit.PierceLeft)
	}

	// 3. 法师「奥术虹吸」
	room, _ = newC5Room(t, []event.PlayerLoadout{
		{UID: 1, CharacterID: CharacterConfigMage, WeaponID: WeaponConfigPistol, CharacterLevel: 5},
		{UID: 2, CharacterID: CharacterConfigMage, WeaponID: WeaponConfigPistol, CharacterLevel: 6},
	}, 6)
	m5, m6 := room.byUID[1], room.byUID[2]
	m5.Energy, m6.Energy = 100, 100
	room.triggerPlayerSkill(m5, &knight.InputCmd{Seq: 1})
	room.triggerPlayerSkill(m6, &knight.InputCmd{Seq: 1})
	if m5.Energy != 100 || m6.Energy != 120 {
		t.Fatalf("mage cast energy restore mismatch: lv5=%d lv6=%d", m5.Energy, m6.Energy)
	}
	e := room.spawnEnemy(EnemySpawnSpec{Pos: Vec2{X: 10, Y: 10}, ConfigID: EnemyConfigMelee})
	room.damageEnemyWithCrit(m6.EntityID, m6.UID, e, e.HP, e.Pos, true)
	if m6.Energy != 140 {
		t.Fatalf("mage crit kill should restore +20 energy, got %d", m6.Energy)
	}

	// 4. 牧师「药水精通」
	room, _ = newC5Room(t, []event.PlayerLoadout{
		{UID: 1, CharacterID: CharacterConfigPriest, WeaponID: WeaponConfigPistol, CharacterLevel: 5},
		{UID: 2, CharacterID: CharacterConfigPriest, WeaponID: WeaponConfigPistol, CharacterLevel: 6},
	}, 6)
	pr5, pr6 := room.byUID[1], room.byUID[2]
	pr5.HP, pr6.HP = 10, 10
	h5, _, _, _ := applyItemEffectWithSnap(pr5, PickupConfigSmallHealth, room.cfgSnap)
	h6, _, _, _ := applyItemEffectWithSnap(pr6, PickupConfigSmallHealth, room.cfgSnap)
	if h5 != PickupHealthAmount || h6 != int32(math.Round(float64(PickupHealthAmount)*1.5)) {
		t.Fatalf("priest health potion mismatch: lv5=%d lv6=%d", h5, h6)
	}
	pr6.HP, pr6.Energy = 10, 10
	rh, re, _, _ := applyItemEffectWithSnap(pr6, PickupConfigRestorePotion, room.cfgSnap)
	if rh != int32(math.Round(float64(PickupRestoreHealthAmount)*1.5)) || re != int32(math.Round(float64(PickupRestoreEnergyAmount)*1.5)) {
		t.Fatalf("priest restore potion mismatch: hp=%d en=%d", rh, re)
	}

	// 5. 圣骑士「坚壁再生」
	room, _ = newC5Room(t, []event.PlayerLoadout{
		{UID: 1, CharacterID: CharacterConfigPaladin, WeaponID: WeaponConfigPistol, CharacterLevel: 5},
		{UID: 2, CharacterID: CharacterConfigPaladin, WeaponID: WeaponConfigPistol, CharacterLevel: 6},
	}, 6)
	pa5, pa6 := room.byUID[1], room.byUID[2]
	if pa5.ShieldRegenDelay != 4.0 || pa6.ShieldRegenDelay != 2.5 {
		t.Fatalf("paladin regen delay mismatch: lv5=%v lv6=%v", pa5.ShieldRegenDelay, pa6.ShieldRegenDelay)
	}

	// 6. 刺客「弹反大师」
	room, sender := newC5Room(t, []event.PlayerLoadout{
		{UID: 1, CharacterID: CharacterConfigAssassin, WeaponID: WeaponConfigIronSword, CharacterLevel: 6},
	}, 6)
	a6 := room.byUID[1]
	a6.Pos = Vec2{X: 10, Y: 10}
	a6.Facing = 0
	eb := room.createProjectileFull(999, 0, false, ProjConfigEnemy, Vec2{X: 11.2, Y: 10}, 180, 10, 10, 0.2, 8, 0, 1, 0)
	room.tryFireWeapon(a6)
	if !eb.FromPlayer || eb.OwnerUID != a6.UID || eb.EnhanceKind != knight.ProjectileEnhanceKind_PROJ_ENHANCE_DEFLECTED {
		t.Fatalf("assassin deflect failed: fromPlayer=%v owner=%d enhance=%v", eb.FromPlayer, eb.OwnerUID, eb.EnhanceKind)
	}
	if eb.Vel.X <= 0 || eb.Damage < 20 {
		t.Fatalf("assassin deflect velocity/damage mismatch: vel=%+v dmg=%d", eb.Vel, eb.Damage)
	}
	sword := GetWeaponConfig(WeaponConfigIronSword)
	var gotMelee *knight.MeleeEvent
	for _, m := range sender.drain(1) {
		if me := m.GetMeleeEvent(); me != nil {
			gotMelee = me
		}
	}
	if gotMelee == nil || math.Abs(float64(gotMelee.Range-sword.Range*1.2)) > 1e-4 {
		t.Fatalf("assassin melee range not boosted 1.2x: %+v", gotMelee)
	}
}

func TestC5FlameBannerAndReplacement(t *testing.T) {
	room, sender := newC5Room(t, []event.PlayerLoadout{
		{UID: 1, CharacterID: CharacterConfigKnight, WeaponID: WeaponConfigPistol, CharacterLevel: 1},
		{UID: 2, CharacterID: CharacterConfigRanger, WeaponID: WeaponConfigPistol, CharacterLevel: 1},
	}, 6)
	k, r := room.byUID[1], room.byUID[2]
	k.Pos = Vec2{X: 10, Y: 10}
	k.Facing = 0

	// 连续释放两次应顶替旧战旗
	room.triggerPlayerSkill(k, &knight.InputCmd{Seq: 1})
	oldID := room.fields[0].EntityID
	k.SkillCD = 0
	room.triggerPlayerSkill(k, &knight.InputCmd{Seq: 2})
	if len(room.fields) != 1 || room.fields[0].EntityID == oldID {
		t.Fatalf("expected flame banner replacement, fields=%+v", room.fields)
	}
	banner := room.fields[0]
	enemy := room.spawnEnemy(EnemySpawnSpec{Pos: Vec2{X: banner.Pos.X + 1.5, Y: banner.Pos.Y}, ConfigID: EnemyConfigElite})
	enemy.HP, enemy.MaxHP = 500, 500

	// 5 发友方子弹穿过战旗：第 1 发验证强化与防重复触发，第 5 发验证触发冲击波并重置计数
	for i := 0; i < 5; i++ {
		owner := k
		if i%2 == 1 {
			owner = r
		}
		proj := room.createProjectileFull(owner.EntityID, owner.UID, true, ProjConfigPistol, Vec2{X: banner.Pos.X - 0.5, Y: banner.Pos.Y}, 0, 20, 10, 0.15, 10, 0, 1, 0)
		room.projectiles = []*ProjectileEntity{proj}
		prev := proj.Pos
		next := Vec2{X: banner.Pos.X + 0.5, Y: banner.Pos.Y}
		room.onProjectilePassFields(proj, prev, next, 0)
		if proj.EnhanceKind != knight.ProjectileEnhanceKind_PROJ_ENHANCE_FLAME || proj.AOERadius < 1.2 || proj.Damage != 14 {
			t.Fatalf("shot %d flame enhance mismatch: enhance=%v aoe=%v dmg=%d", i, proj.EnhanceKind, proj.AOERadius, proj.Damage)
		}
		// 再次穿过不应重复增伤或重复计数
		room.onProjectilePassFields(proj, prev, next, 0)
		if proj.Damage != 14 {
			t.Fatalf("shot %d double-enhanced by same banner: dmg=%d", i, proj.Damage)
		}
	}
	if banner.ChargeCount != 0 {
		t.Fatalf("banner charge should reset after 5 hits, got %d", banner.ChargeCount)
	}
	if enemy.HP >= 500 {
		t.Fatalf("expected flame banner shockwave damage to enemy, hp=%d/500", enemy.HP)
	}
	_ = sender
}

func TestC5WeaknessBeaconPriorityAndDetonation(t *testing.T) {
	room, _ := newC5Room(t, []event.PlayerLoadout{
		{UID: 1, CharacterID: CharacterConfigRanger, WeaponID: WeaponConfigPistol, CharacterLevel: 1},
		{UID: 2, CharacterID: CharacterConfigKnight, WeaponID: WeaponConfigPistol, CharacterLevel: 1},
	}, 6)
	ranger, knightP := room.byUID[1], room.byUID[2]
	ranger.Pos = Vec2{X: 10, Y: 10}
	ranger.Facing = 0

	normal := room.spawnEnemy(EnemySpawnSpec{Pos: Vec2{X: 11, Y: 10}, ConfigID: EnemyConfigMelee})
	elite := room.spawnEnemy(EnemySpawnSpec{Pos: Vec2{X: 18, Y: 10}, ConfigID: EnemyConfigMelee, IsElite: true})
	elite.HP, elite.MaxHP = 500, 500

	room.triggerPlayerSkill(ranger, &knight.InputCmd{Seq: 1, MoveX: 1})
	if ranger.InvulnTimer <= 0 || elite.BeaconTimer <= 0 || normal.BeaconTimer != 0 {
		t.Fatalf("beacon should prioritize elite: eliteTimer=%v normalTimer=%v invuln=%v", elite.BeaconTimer, normal.BeaconTimer, ranger.InvulnTimer)
	}
	if st := elite.toProto(); st.MarkMask&MarkMaskWeaknessBeacon == 0 {
		t.Fatalf("expected MarkMaskWeaknessBeacon in proto, got %d", st.MarkMask)
	}

	// 队友命中 7 次累计层数，第 8 次引爆 AOE、清空信标并返还游侠 50% SkillCDTotal
	cdBefore := ranger.SkillCD
	for i := 0; i < 7; i++ {
		room.damageEnemy(knightP.EntityID, knightP.UID, elite, 5, elite.Pos)
	}
	if elite.BeaconHits != 7 || elite.toProto().MarkStacks != 7 {
		t.Fatalf("expected 7 beacon stacks, got %d", elite.BeaconHits)
	}
	hpBeforeBurst := elite.HP
	room.damageEnemy(knightP.EntityID, knightP.UID, elite, 5, elite.Pos)
	if elite.BeaconTimer != 0 || elite.BeaconHits != 0 {
		t.Fatalf("expected beacon cleared after detonation: timer=%v hits=%d", elite.BeaconTimer, elite.BeaconHits)
	}
	if hpBeforeBurst-elite.HP < 60 {
		t.Fatalf("expected 5 hit + 55 detonation damage, got %d", hpBeforeBurst-elite.HP)
	}
	if ranger.SkillCD > cdBefore-0.5*ranger.SkillCDTotal+1e-3 {
		t.Fatalf("expected 50%% CD refund: before=%v after=%v total=%v", cdBefore, ranger.SkillCD, ranger.SkillCDTotal)
	}
}

func TestC5ArcanePrismSplitNoRecursionAndCap(t *testing.T) {
	room, _ := newC5Room(t, []event.PlayerLoadout{
		{UID: 1, CharacterID: CharacterConfigMage, WeaponID: WeaponConfigPistol, CharacterLevel: 1},
	}, 6)
	mage := room.byUID[1]
	mage.Pos = Vec2{X: 10, Y: 10}
	mage.Facing = 0
	room.triggerPlayerSkill(mage, &knight.InputCmd{Seq: 1})
	if len(room.fields) != 1 || room.fields[0].Kind != knight.FieldKind_FIELD_ARCANE_PRISM {
		t.Fatalf("expected arcane prism field, got %+v", room.fields)
	}
	prism := room.fields[0]
	target := room.spawnEnemy(EnemySpawnSpec{Pos: Vec2{X: prism.Pos.X + 4, Y: prism.Pos.Y + 1}, ConfigID: EnemyConfigElite})
	target.HP, target.MaxHP = 1000, 1000

	proj := room.createProjectileFull(mage.EntityID, mage.UID, true, ProjConfigPistol, Vec2{X: prism.Pos.X - 0.5, Y: prism.Pos.Y}, 0, 20, 12, 0.15, 20, 0, 1, 0)
	room.projectiles = []*ProjectileEntity{proj}
	_, splits := room.onProjectilePassFields(proj, proj.Pos, Vec2{X: prism.Pos.X + 0.5, Y: prism.Pos.Y}, 0)
	if len(splits) != 1 || proj.EnhanceKind != knight.ProjectileEnhanceKind_PROJ_ENHANCE_ARCANE || proj.Damage != 23 {
		t.Fatalf("prism refract/split failed: splits=%d enhance=%v dmg=%d", len(splits), proj.EnhanceKind, proj.Damage)
	}
	if splits[0].Damage != 12 || !hasProjectilePassedField(splits[0], prism.EntityID) {
		t.Fatalf("split projectile should be 60%% dmg and pre-marked: dmg=%d passed=%v", splits[0].Damage, hasProjectilePassedField(splits[0], prism.EntityID))
	}
	// 分裂弹再次经过同一棱镜不应递归分裂
	_, recursive := room.onProjectilePassFields(splits[0], prism.Pos, Vec2{X: prism.Pos.X + 0.5, Y: prism.Pos.Y}, 1)
	if len(recursive) != 0 {
		t.Fatalf("prism split should not recurse, got %d", len(recursive))
	}

	// 房间子弹达到上限 120 时不再分裂
	for len(room.projectiles) < maxRoomProjectiles {
		room.projectiles = append(room.projectiles, &ProjectileEntity{EntityID: room.allocEntityID()})
	}
	fresh := &ProjectileEntity{EntityID: room.allocEntityID(), OwnerID: mage.EntityID, OwnerUID: mage.UID, FromPlayer: true, Damage: 20, Radius: 0.15, Speed: 20, Vel: Vec2{X: 20}}
	_, capped := room.onProjectilePassFields(fresh, Vec2{X: prism.Pos.X - 0.5, Y: prism.Pos.Y}, Vec2{X: prism.Pos.X + 0.5, Y: prism.Pos.Y}, 0)
	if len(capped) != 0 {
		t.Fatalf("expected split blocked at 120 projectile cap, got %d", len(capped))
	}

	// 灌注满 200 伤害触发新星并销毁棱镜
	prism.StoredDamage = 190
	room.projectiles = nil
	novap := &ProjectileEntity{EntityID: room.allocEntityID(), OwnerID: mage.EntityID, OwnerUID: mage.UID, FromPlayer: true, Damage: 20, Radius: 0.15, Speed: 20, Vel: Vec2{X: 20}}
	room.onProjectilePassFields(novap, Vec2{X: prism.Pos.X - 0.5, Y: prism.Pos.Y}, Vec2{X: prism.Pos.X + 0.5, Y: prism.Pos.Y}, 0)
	if prism.Duration != 0 || target.HP >= 1000 {
		t.Fatalf("expected prism nova at 200 charge: dur=%v targetHP=%d", prism.Duration, target.HP)
	}
}

func TestC5ResonanceAuraTiersAndHasteBuff(t *testing.T) {
	room, _ := newC5Room(t, []event.PlayerLoadout{
		{UID: 1, CharacterID: CharacterConfigPriest, WeaponID: WeaponConfigPistol, CharacterLevel: 1},
		{UID: 2, CharacterID: CharacterConfigKnight, WeaponID: WeaponConfigPistol, CharacterLevel: 1},
		{UID: 3, CharacterID: CharacterConfigRanger, WeaponID: WeaponConfigPistol, CharacterLevel: 1},
	}, 6)
	pr, k, r := room.byUID[1], room.byUID[2], room.byUID[3]
	pr.Pos = Vec2{X: 10, Y: 10}
	k.Pos = Vec2{X: 10.5, Y: 10}
	r.Pos = Vec2{X: 11, Y: 10}
	k.Energy = 50
	r.HP, r.Shield = r.MaxHP, r.MaxShield // 满血满盾

	room.triggerPlayerSkill(pr, &knight.InputCmd{Seq: 1})
	if len(room.fields) != 1 || room.fields[0].Tier != 3 {
		t.Fatalf("expected Tier 3 resonance aura with 3 allies inside, got %+v", room.fields)
	}
	// 圈内放一颗敌弹，Tier 3 脉冲应清除它
	room.createProjectileFull(999, 0, false, ProjConfigEnemy, Vec2{X: 11.5, Y: 10}, 180, 5, 10, 0.2, 10, 0, 1, 0)
	room.tickFields(1.05)
	if k.Energy != 65 || k.HasteBuffTimer <= 0 || r.HasteBuffTimer <= 0 {
		t.Fatalf("tier 3 pulse failed: kEnergy=%d kHaste=%v rHaste=%v", k.Energy, k.HasteBuffTimer, r.HasteBuffTimer)
	}
	if len(room.projectiles) != 0 {
		t.Fatalf("tier 3 pulse should clear enemy bullets inside radius, left=%d", len(room.projectiles))
	}
	if k.statusFlags()&StatusFlagHasteBuff == 0 {
		t.Fatal("expected StatusFlagHasteBuff set")
	}
	baseDmg := ScaleDamage(20, k.DamageScale)
	if got := room.calcPlayerDamage(k, 20); got <= baseDmg {
		t.Fatalf("HasteBuff should boost damage +15%%: base=%d got=%d", baseDmg, got)
	}
	k.WeaponCD = 1.0
	room.Tick(time.Second / 30)
	if k.WeaponCD >= 1.0-float32((time.Second/30).Seconds())*1.05 {
		t.Fatalf("HasteBuff should accelerate WeaponCD decay by 1.2x, cd=%v", k.WeaponCD)
	}
}

func TestC5ConversionShieldOneWayAndEnhance(t *testing.T) {
	room, _ := newC5Room(t, []event.PlayerLoadout{
		{UID: 1, CharacterID: CharacterConfigPaladin, WeaponID: WeaponConfigPistol, CharacterLevel: 1},
		{UID: 2, CharacterID: CharacterConfigKnight, WeaponID: WeaponConfigPistol, CharacterLevel: 1},
	}, 6)
	pa, k := room.byUID[1], room.byUID[2]
	pa.Pos = Vec2{X: 10, Y: 10}
	pa.Facing = 0
	pa.Energy = 50
	room.triggerPlayerSkill(pa, &knight.InputCmd{Seq: 1})
	shield := room.fields[0]

	// 敌弹从正面撞击：销毁 +8 蓝 + 累计 30 伤生成 1 颗能量球（>=20 阈值）
	room.pickups = nil
	frontBullet := &ProjectileEntity{EntityID: room.allocEntityID(), FromPlayer: false, Pos: Vec2{X: shield.Pos.X + 0.4, Y: shield.Pos.Y}, Vel: Vec2{X: -12, Y: 0}, Damage: 30, Radius: 0.15}
	consumed, _ := room.onProjectilePassFields(frontBullet, frontBullet.Pos, Vec2{X: shield.Pos.X - 0.4, Y: shield.Pos.Y}, 0)
	if !consumed || pa.Energy != 58 || shield.AbsorbedDamage != 30 || len(room.pickups) != 1 || room.pickups[0].ConfigID != PickupConfigEnergyOrb {
		t.Fatalf("front enemy bullet absorb failed: consumed=%v energy=%d absorbed=%d pickups=%d", consumed, pa.Energy, shield.AbsorbedDamage, len(room.pickups))
	}

	// 敌弹从背面穿过：不阻挡（单向）
	backBullet := &ProjectileEntity{EntityID: room.allocEntityID(), FromPlayer: false, Pos: Vec2{X: shield.Pos.X - 0.4, Y: shield.Pos.Y}, Vel: Vec2{X: 12, Y: 0}, Damage: 20, Radius: 0.15}
	if consumedBack, _ := room.onProjectilePassFields(backBullet, backBullet.Pos, Vec2{X: shield.Pos.X + 0.4, Y: shield.Pos.Y}, 0); consumedBack {
		t.Fatal("rear enemy bullet should not be blocked by one-way shield")
	}

	// 蓄能 >= 30/60 (50%) 后友方子弹穿过：+25% 伤害、+1 穿透、雷电增强
	allyBullet := &ProjectileEntity{EntityID: room.allocEntityID(), OwnerID: k.EntityID, OwnerUID: k.UID, FromPlayer: true, Pos: Vec2{X: shield.Pos.X - 0.4, Y: shield.Pos.Y}, Vel: Vec2{X: 15, Y: 0}, Damage: 20, PierceLeft: 1, Radius: 0.15}
	room.onProjectilePassFields(allyBullet, allyBullet.Pos, Vec2{X: shield.Pos.X + 0.4, Y: shield.Pos.Y}, 0)
	if allyBullet.Damage != 25 || allyBullet.PierceLeft != 2 || allyBullet.HitEntities == nil || allyBullet.EnhanceKind != knight.ProjectileEnhanceKind_PROJ_ENHANCE_THUNDER {
		t.Fatalf("thunder shield enhance failed: dmg=%d pierce=%d enhance=%v", allyBullet.Damage, allyBullet.PierceLeft, allyBullet.EnhanceKind)
	}
}

func TestC5ShadowRiftCloneAndMarkDeathBurst(t *testing.T) {
	room, _ := newC5Room(t, []event.PlayerLoadout{
		{UID: 1, CharacterID: CharacterConfigAssassin, WeaponID: WeaponConfigIronSword, CharacterLevel: 6},
		{UID: 2, CharacterID: CharacterConfigKnight, WeaponID: WeaponConfigPistol, CharacterLevel: 1},
	}, 6)
	assassin, knightP := room.byUID[1], room.byUID[2]
	assassin.Pos = Vec2{X: 10, Y: 10}
	assassin.Facing = 0
	knightP.Pos = Vec2{X: 10.5, Y: 10}

	e := room.spawnEnemy(EnemySpawnSpec{Pos: Vec2{X: 12, Y: 10}, ConfigID: EnemyConfigMelee})
	e.HP, e.MaxHP = 200, 200
	room.triggerPlayerSkill(assassin, &knight.InputCmd{Seq: 1, MoveX: 1})
	if len(room.fields) != 1 || room.fields[0].Kind != knight.FieldKind_FIELD_SHADOW_CLONE {
		t.Fatalf("expected shadow clone spawned, got %+v", room.fields)
	}
	if e.HP != 168 || e.ShadowMarkTimer <= 0 || e.toProto().MarkMask&MarkMaskShadowMark == 0 {
		t.Fatalf("shadow rift hit/mark failed: hp=%d markTimer=%v mask=%d", e.HP, e.ShadowMarkTimer, e.toProto().MarkMask)
	}

	// 队友伤害享受 +20% 增伤，且在 0.8s 残像复刻前验证 ShadowBoost 生效
	room.damageEnemy(knightP.EntityID, knightP.UID, e, 10, e.Pos)
	if e.HP != 156 {
		t.Fatalf("shadow mark should amplify teammate 10 dmg to 12: hp=%d (want 156)", e.HP)
	}
	eb := room.createProjectileFull(999, 0, false, ProjConfigEnemy, Vec2{X: 10.8, Y: 10}, 180, 10, 10, 0.2, 8, 0, 1, 0)
	room.tickFields(0.85)
	if knightP.ShadowBoostTimer <= 0 || knightP.statusFlags()&StatusFlagShadowBoost == 0 {
		t.Fatal("expected ShadowBoost active near clone")
	}
	if !eb.FromPlayer || eb.EnhanceKind != knight.ProjectileEnhanceKind_PROJ_ENHANCE_DEFLECTED {
		t.Fatalf("Lv6 assassin shadow clone replay should deflect enemy bullet, got fromPlayer=%v enhance=%v", eb.FromPlayer, eb.EnhanceKind)
	}

	// 队友击杀带裂痕敌人 -> 向外发射 6 枚暗影飞镖并减少刺客 2.0s CD
	cdBefore := assassin.SkillCD
	room.projectiles = nil
	room.damageEnemy(knightP.EntityID, knightP.UID, e, e.HP, e.Pos)
	if len(room.projectiles) != 6 {
		t.Fatalf("expected 6 shadow darts on marked enemy death, got %d", len(room.projectiles))
	}
	if assassin.SkillCD > cdBefore-2.0+1e-3 {
		t.Fatalf("expected 2.0s cooldown refund for assassin: before=%v after=%v", cdBefore, assassin.SkillCD)
	}
}

func TestC5FieldCleanupOnRoomTransitionAndRadar(t *testing.T) {
	room, sender := newC5Room(t, []event.PlayerLoadout{
		{UID: 1, CharacterID: CharacterConfigKnight, WeaponID: WeaponConfigPistol, CharacterLevel: 1},
	}, 6)
	k := room.byUID[1]
	room.triggerPlayerSkill(k, &knight.InputCmd{Seq: 1})
	if len(room.fields) != 1 {
		t.Fatalf("expected 1 field before cleanup, got %d", len(room.fields))
	}
	fieldID := room.fields[0].EntityID

	// 快照包含 ENTITY_FIELD
	room.broadcastSnapshots()
	snaps := sender.snapshots(1)
	if len(snaps) == 0 {
		t.Fatal("expected snapshot")
	}
	var foundField bool
	for _, es := range snaps[len(snaps)-1].Entities {
		if es.EntityId == fieldID && es.Type == knight.EntityType_ENTITY_FIELD && es.FieldKind == knight.FieldKind_FIELD_FLAME_BANNER {
			foundField = true
		}
	}
	if !foundField {
		t.Fatal("snapshot missing ENTITY_FIELD")
	}

	// RadarFrame 透出 Fields
	rf := room.buildRadarFrame()
	if len(rf.Fields) != 1 || rf.Fields[0].ID != fieldID {
		t.Fatalf("RadarFrame.Fields mismatch: %+v", rf.Fields)
	}

	// 切房清理下发 Despawn 并清空 fields
	sender.drain(1)
	room.cleanupRoomEntities()
	if len(room.fields) != 0 {
		t.Fatalf("expected fields cleared, got %d", len(room.fields))
	}
	var despawned bool
	for _, m := range sender.drain(1) {
		if d := m.GetEntityDespawn(); d != nil {
			for _, id := range d.EntityIds {
				if id == fieldID {
					despawned = true
				}
			}
		}
	}
	if !despawned {
		t.Fatal("expected field EntityDespawn on cleanupRoomEntities")
	}
}

func TestC5ShadowMarkKilledByProjectileInTick(t *testing.T) {
	room, _ := newC5Room(t, []event.PlayerLoadout{
		{UID: 1, CharacterID: CharacterConfigAssassin, WeaponID: WeaponConfigIronSword, CharacterLevel: 6},
		{UID: 2, CharacterID: CharacterConfigKnight, WeaponID: WeaponConfigPistol, CharacterLevel: 1},
	}, 6)
	assassin, knightP := room.byUID[1], room.byUID[2]
	assassin.SkillCD = 5.0
	target := room.spawnEnemy(EnemySpawnSpec{Pos: Vec2{X: 12, Y: 10}, ConfigID: EnemyConfigMelee})
	target.HP, target.MaxHP = 10, 100
	target.ShadowMarkTimer = 4.0
	target.ShadowMarkOwnerID = assassin.EntityID
	target.ShadowMarkOwnerUID = assassin.UID

	bystander := room.spawnEnemy(EnemySpawnSpec{Pos: Vec2{X: 14, Y: 10}, ConfigID: EnemyConfigMelee})
	bystander.HP, bystander.MaxHP = 200, 200

	// 发射子弹在 tickProjectiles 循环内直接击杀带暗影裂痕敌怪
	room.createProjectileFull(knightP.EntityID, knightP.UID, true, ProjConfigPistol, Vec2{X: 11.7, Y: 10}, 0, 20, 10, 0.25, 20, 0, 1, 0)
	room.tickProjectiles(1.0 / 30.0)

	if target.Alive {
		t.Fatal("expected target killed by projectile")
	}
	if len(room.projectiles) != 6 {
		t.Fatalf("expected all 6 shadow darts preserved after tickProjectiles, got %d", len(room.projectiles))
	}
	for i, d := range room.projectiles {
		if !d.FromPlayer || d.OwnerUID != assassin.UID || d.EnhanceKind != knight.ProjectileEnhanceKind_PROJ_ENHANCE_DEFLECTED {
			t.Fatalf("dart[%d] metadata mismatch: %+v", i, d)
		}
	}
	if assassin.SkillCD > 3.0+1e-3 {
		t.Fatalf("expected assassin CD refunded by 2.0s, got %v", assassin.SkillCD)
	}

	// 推进飞镖飞行，确认右侧 0° 飞镖命中 bystander 造成真实伤害
	for i := 0; i < 15; i++ {
		room.tickProjectiles(1.0 / 30.0)
	}
	if bystander.HP >= 200 {
		t.Fatalf("expected shadow dart to hit bystander, hp=%d/200", bystander.HP)
	}
}

func TestC5AngledWallBannerAndShield(t *testing.T) {
	angles := []float32{45, 90, 180}
	for _, ang := range angles {
		room, _ := newC5Room(t, []event.PlayerLoadout{
			{UID: 1, CharacterID: CharacterConfigKnight, WeaponID: WeaponConfigPistol, CharacterLevel: 1},
			{UID: 2, CharacterID: CharacterConfigPaladin, WeaponID: WeaponConfigPistol, CharacterLevel: 1},
		}, 6)
		k, pa := room.byUID[1], room.byUID[2]
		k.Pos = Vec2{X: 10, Y: 10}
		k.Facing = ang
		room.triggerPlayerSkill(k, &knight.InputCmd{Seq: 1})
		banner := room.fields[0]
		dir := degToDir(ang)
		prev := Vec2{X: banner.Pos.X - dir.X*0.5, Y: banner.Pos.Y - dir.Y*0.5}
		next := Vec2{X: banner.Pos.X + dir.X*0.5, Y: banner.Pos.Y + dir.Y*0.5}
		proj := &ProjectileEntity{EntityID: room.allocEntityID(), OwnerID: k.EntityID, OwnerUID: k.UID, FromPlayer: true, Damage: 10, Radius: 0.15, Vel: Vec2{X: dir.X * 15, Y: dir.Y * 15}}
		room.onProjectilePassFields(proj, prev, next, 0)
		if proj.EnhanceKind != knight.ProjectileEnhanceKind_PROJ_ENHANCE_FLAME {
			t.Fatalf("angle=%.0f flame banner failed to enhance projectile", ang)
		}

		room.fields = nil
		pa.Pos = Vec2{X: 10, Y: 10}
		pa.Facing = ang
		pa.Energy = 50
		room.triggerPlayerSkill(pa, &knight.InputCmd{Seq: 1})
		shield := room.fields[0]
		sdir := degToDir(ang)
		// 正面敌弹：从 shield + sdir*0.5 飞向 shield - sdir*0.5
		frontPrev := Vec2{X: shield.Pos.X + sdir.X*0.5, Y: shield.Pos.Y + sdir.Y*0.5}
		frontNext := Vec2{X: shield.Pos.X - sdir.X*0.5, Y: shield.Pos.Y - sdir.Y*0.5}
		frontEnemy := &ProjectileEntity{EntityID: room.allocEntityID(), FromPlayer: false, Damage: 20, Radius: 0.15, Vel: Vec2{X: -sdir.X * 12, Y: -sdir.Y * 12}}
		if consumed, _ := room.onProjectilePassFields(frontEnemy, frontPrev, frontNext, 0); !consumed {
			t.Fatalf("angle=%.0f conversion shield failed to block front enemy bullet", ang)
		}
		// 背面敌弹：从 shield - sdir*0.5 飞向 shield + sdir*0.5（单向放行）
		rearEnemy := &ProjectileEntity{EntityID: room.allocEntityID(), FromPlayer: false, Damage: 20, Radius: 0.15, Vel: Vec2{X: sdir.X * 12, Y: sdir.Y * 12}}
		if consumed, _ := room.onProjectilePassFields(rearEnemy, frontNext, frontPrev, 0); consumed {
			t.Fatalf("angle=%.0f conversion shield should not block rear enemy bullet", ang)
		}
	}
}

func TestC5WeaknessBeaconLethalEighthHitAndSkillEventPos(t *testing.T) {
	room, sender := newC5Room(t, []event.PlayerLoadout{
		{UID: 1, CharacterID: CharacterConfigRanger, WeaponID: WeaponConfigPistol, CharacterLevel: 6},
		{UID: 2, CharacterID: CharacterConfigKnight, WeaponID: WeaponConfigPistol, CharacterLevel: 1},
	}, 6)
	ranger, knightP := room.byUID[1], room.byUID[2]
	ranger.Pos = Vec2{X: 10, Y: 10}
	ranger.Facing = 0

	elite := room.spawnEnemy(EnemySpawnSpec{Pos: Vec2{X: 18, Y: 10}, ConfigID: EnemyConfigMelee, IsElite: true})
	elite.HP, elite.MaxHP = 50, 500
	bystander := room.spawnEnemy(EnemySpawnSpec{Pos: Vec2{X: 19.5, Y: 10}, ConfigID: EnemyConfigMelee})
	bystander.HP, bystander.MaxHP = 200, 200

	room.triggerPlayerSkill(ranger, &knight.InputCmd{Seq: 1, MoveX: 1})
	// 验证 SkillEvent.PosX/PosY 返回的是玩家翻滚终点，而非目标敌怪坐标
	var gotSkill *knight.SkillEvent
	for _, m := range sender.drain(1) {
		if se := m.GetSkillEvent(); se != nil {
			gotSkill = se
		}
	}
	if gotSkill == nil || math.Abs(float64(gotSkill.PosX-ranger.Pos.X)) > 1e-3 || math.Abs(float64(gotSkill.PosY-ranger.Pos.Y)) > 1e-3 {
		t.Fatalf("ranger SkillEvent pos mismatch: event=%+v player=%+v elite=%+v", gotSkill, ranger.Pos, elite.Pos)
	}

	// 前 7 次命中不致死
	cdBefore := ranger.SkillCD
	for i := 0; i < 7; i++ {
		room.damageEnemy(knightP.EntityID, knightP.UID, elite, 5, elite.Pos)
	}
	// 第 8 击直接致死：仍必须引爆 3.0u AOE 伤害 bystander 并返还游侠 50% SkillCDTotal
	room.damageEnemy(knightP.EntityID, knightP.UID, elite, 100, elite.Pos)
	if elite.Alive {
		t.Fatal("expected elite dead on 8th hit")
	}
	if bystander.HP >= 200 {
		t.Fatalf("expected lethal 8th hit to detonate beacon AOE onto bystander, hp=%d/200", bystander.HP)
	}
	if ranger.SkillCD > cdBefore-0.5*ranger.SkillCDTotal+1e-3 {
		t.Fatalf("expected 50%% CD refund on lethal 8th hit: before=%v after=%v total=%v", cdBefore, ranger.SkillCD, ranger.SkillCDTotal)
	}
}
