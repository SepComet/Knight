package world

import (
	"math"
	"testing"
	"time"

	"knight-server/internal/event"
	"knight-server/internal/tick"

	knight "knight-server/protogen"
)

func TestPlayerGoldAuthorityAndSnapshotSync(t *testing.T) {
	sender := newFakeSender()
	room, _ := newRoomOnMap(roomConfig{
		roomID:             401,
		seed:               1001,
		playerUIDs:         []uint64{101},
		playerLoadouts:     []event.PlayerLoadout{{UID: 101, CharacterID: CharacterConfigKnight, WeaponID: WeaponConfigRifle, CharacterLevel: 1}},
		loadedTimeoutTicks: 90,
		snapshotEveryTicks: 1,
		moveSpeed:          DefaultMoveSpeed,
		playerRadius:       DefaultPlayerRadius,
		playerHP:           DefaultPlayerHP,
		uidSender:          sender,
	}, 6)
	room.handleRoomLoaded(101, 6)
	p := room.byUID[101]

	// 初始金币与副武器为 0
	if p.Gold != 0 || p.SecondaryWeaponID != 0 {
		t.Fatalf("expected initial gold=0 secondary=0, got gold=%d secondary=%d", p.Gold, p.SecondaryWeaponID)
	}

	// 增减金币与下溢保护
	p.AddGold(0)
	p.AddGold(25)
	if p.Gold != 25 {
		t.Fatalf("Gold after +25 = %d, want 25", p.Gold)
	}
	if ok := p.SpendGold(30); ok || p.Gold != 25 {
		t.Fatalf("SpendGold(30) with 25 should fail without mutation: ok=%v gold=%d", ok, p.Gold)
	}
	if ok := p.SpendGold(10); !ok || p.Gold != 15 {
		t.Fatalf("SpendGold(10) failed: ok=%v gold=%d", ok, p.Gold)
	}
	if ok := p.SpendGold(15); !ok || p.Gold != 0 {
		t.Fatalf("SpendGold(15) exact zero failed: ok=%v gold=%d", ok, p.Gold)
	}

	// 溢出饱和保护
	p.Gold = math.MaxUint32 - 3
	p.AddGold(10)
	if p.Gold != math.MaxUint32 {
		t.Fatalf("AddGold overflow saturation failed: got %d, want MaxUint32", p.Gold)
	}

	// 重置为正常值并校验快照同步 Gold 与 SecondaryWeaponId
	p.Gold = 42
	p.SecondaryWeaponID = WeaponConfigShotgun
	sender.drain(101)
	room.Tick(time.Second / 30)

	snaps := sender.snapshots(101)
	if len(snaps) == 0 {
		t.Fatal("expected snapshot")
	}
	st := findEntityByUID(snaps[len(snaps)-1], 101)
	if st == nil {
		t.Fatal("snapshot missing player 101")
	}
	if st.Gold != 42 || st.SecondaryWeaponId != WeaponConfigShotgun {
		t.Fatalf("snapshot gold/secondary mismatch: gold=%d secondary=%d, want 42/%d",
			st.Gold, st.SecondaryWeaponId, WeaponConfigShotgun)
	}
}

func TestEnemyDeathDropsAndAutoMagnetCollection(t *testing.T) {
	sender := newFakeSender()
	room, _ := newRoomOnMap(roomConfig{
		roomID:             402,
		seed:               2026,
		playerUIDs:         []uint64{101, 102},
		playerLoadouts:     []event.PlayerLoadout{{UID: 101, CharacterID: CharacterConfigKnight, WeaponID: WeaponConfigRifle, CharacterLevel: 1}},
		loadedTimeoutTicks: 90,
		snapshotEveryTicks: 30,
		moveSpeed:          DefaultMoveSpeed,
		playerRadius:       DefaultPlayerRadius,
		playerHP:           DefaultPlayerHP,
		uidSender:          sender,
	}, 6)
	room.handleRoomLoaded(101, 6)
	room.handleRoomLoaded(102, 6)
	room.pickups = nil
	sender.drain(101)

	p1 := room.byUID[101]
	p2 := room.byUID[102]
	p1.Pos = Vec2{X: 3, Y: room.mapDef.Height / 2}
	p2.Pos = Vec2{X: 4, Y: room.mapDef.Height / 2}
	centerPos := Vec2{X: room.mapDef.Width / 2, Y: room.mapDef.Height / 2}

	countResourcePickups := func() (smallGold, largeGold, energyOrb int) {
		for _, pk := range room.pickups {
			if circleHitsAnyWall(pk.Pos, 0.35, room.geom) {
				t.Errorf("dropped pickup %d stuck in wall at %+v", pk.ConfigID, pk.Pos)
			}
			switch pk.ConfigID {
			case PickupConfigSmallGold:
				smallGold++
			case PickupConfigLargeGold:
				largeGold++
			case PickupConfigEnergyOrb:
				energyOrb++
			}
		}
		return
	}

	// 1. 普通怪死亡：独立低概率掉落（仅能量球 13 / 小金币 11，绝不直掉药水或武器），首次击杀校验击杀统计
	g := Global()
	normal := room.spawnEnemy(EnemySpawnSpec{Pos: centerPos, ConfigID: EnemyConfigMelee})
	room.damageEnemy(p1.EntityID, p1.UID, normal, normal.HP, normal.Pos)
	if p1.NormalKills != 1 || p1.EliteKills != 0 || p1.BossKills != 0 {
		t.Fatalf("normal kill count wrong: %+v", p1)
	}
	var normalSawZero, normalSawGold, normalSawOrb bool
	for i := 0; i < 120; i++ {
		room.pickups = nil
		e := room.spawnEnemy(EnemySpawnSpec{Pos: centerPos, ConfigID: EnemyConfigMelee})
		room.damageEnemy(p1.EntityID, p1.UID, e, e.HP, e.Pos)
		sg, lg, eo := countResourcePickups()
		if lg != 0 || sg > 1 || (eo != 0 && (eo < g.NormalEnemyEnergyOrbMin || eo > g.NormalEnemyEnergyOrbMax)) || len(room.pickups) != sg+eo {
			t.Fatalf("normal enemy invalid drops: sg=%d lg=%d eo=%d total=%d", sg, lg, eo, len(room.pickups))
		}
		if len(room.pickups) == 0 {
			normalSawZero = true
		}
		if sg == 1 {
			normalSawGold = true
		}
		if eo > 0 {
			normalSawOrb = true
		}
	}
	if !normalSawZero || !normalSawGold || !normalSawOrb {
		t.Fatalf("normal enemy probabilistic drops incomplete: zero=%v gold=%v orb=%v", normalSawZero, normalSawGold, normalSawOrb)
	}

	// 2. 精英怪死亡：独立概率掉落（仅能量球 13 / 大金币 12，绝不直掉药水或武器）
	room.pickups = nil
	elite := room.spawnEnemy(EnemySpawnSpec{Pos: centerPos, ConfigID: EnemyConfigRanged, IsElite: true})
	room.damageEnemy(p1.EntityID, p1.UID, elite, elite.HP, elite.Pos)
	if p1.EliteKills != 1 {
		t.Fatalf("elite kill count = %d, want 1", p1.EliteKills)
	}
	var eliteSawZero, eliteSawGold, eliteSawOrb bool
	for i := 0; i < 120; i++ {
		room.pickups = nil
		e := room.spawnEnemy(EnemySpawnSpec{Pos: centerPos, ConfigID: EnemyConfigRanged, IsElite: true})
		room.damageEnemy(p1.EntityID, p1.UID, e, e.HP, e.Pos)
		sg, lg, eo := countResourcePickups()
		if sg != 0 || lg > 1 || (eo != 0 && (eo < g.EliteEnemyEnergyOrbMin || eo > g.EliteEnemyEnergyOrbMax)) || len(room.pickups) != lg+eo {
			t.Fatalf("elite enemy invalid drops: sg=%d lg=%d eo=%d total=%d", sg, lg, eo, len(room.pickups))
		}
		if len(room.pickups) == 0 {
			eliteSawZero = true
		}
		if lg == 1 {
			eliteSawGold = true
		}
		if eo > 0 {
			eliteSawOrb = true
		}
	}
	if !eliteSawZero || !eliteSawGold || !eliteSawOrb {
		t.Fatalf("elite enemy probabilistic drops incomplete: zero=%v gold=%v orb=%v", eliteSawZero, eliteSawGold, eliteSawOrb)
	}

	// 3. Boss 死亡：必掉 bossLargeGoldCount 枚大金币 + bossEnergyOrbCount 颗能量球 + 1 瓶大药水/复原药水 + 1 个武器箱，且在场存活玩家全员 BossKills++
	prevP1Kills := p1.Kills
	room.pickups = nil
	sender.drain(101)
	boss := room.spawnEnemy(EnemySpawnSpec{Pos: Vec2{X: room.mapDef.Width/2 + 2, Y: room.mapDef.Height / 2}, ConfigID: BossConfigLord, IsBoss: true})
	sender.drain(101)
	room.damageEnemy(p1.EntityID, p1.UID, boss, boss.HP, boss.Pos)
	sg, lg, eo := countResourcePickups()
	var bossPotions, bossWeapons int
	for _, pk := range room.pickups {
		switch pk.ConfigID {
		case PickupConfigLargeHealth, PickupConfigLargeEnergy, PickupConfigRestorePotion:
			bossPotions++
		default:
			if pk.ConfigID > PickupConfigWeaponBase && IsValidWeaponID(pk.ConfigID-PickupConfigWeaponBase) {
				bossWeapons++
			}
		}
	}
	if sg != 0 || lg != g.BossLargeGoldCount || eo != g.BossEnergyOrbCount || bossPotions != 1 || bossWeapons != 1 {
		t.Fatalf("boss drops = (sg=%d lg=%d eo=%d potions=%d weapons=%d), want (0,%d,%d,1,1)",
			sg, lg, eo, bossPotions, bossWeapons, g.BossLargeGoldCount, g.BossEnergyOrbCount)
	}
	var gotBossSpawn bool
	for _, env := range sender.drain(101) {
		if sp := env.GetEntitySpawn(); sp != nil && len(sp.Entities) == len(room.pickups) {
			gotBossSpawn = true
		}
	}
	if !gotBossSpawn {
		t.Fatal("boss death should broadcast EntitySpawn for boss loot")
	}
	if p1.BossKills != 1 || p2.BossKills != 1 || p1.Kills != prevP1Kills+1 || p2.Kills != 0 {
		t.Fatalf("boss kill credit wrong: p1=(kills=%d boss=%d) p2=(kills=%d boss=%d)", p1.Kills, p1.BossKills, p2.Kills, p2.BossKills)
	}

	// 4. 自动吸附：范围外(4.5u)不动且 ANIM_IDLE，范围内(3.0u)以 StartSpeed 起步按 Accel 加速飞行（ANIM_MOVING）并收集入账
	room.pickups = nil
	p1.Pos = Vec2{X: 10, Y: 10}
	p2.Pos = Vec2{X: 11, Y: 10}
	p2.Alive = false // 阵亡玩家不应吸引掉落物
	p1.Gold = 0
	p1.Energy = 100

	farGold := &PickupEntity{EntityID: room.allocEntityID(), ConfigID: PickupConfigSmallGold, Pos: Vec2{X: 14.5, Y: 10}}
	nearSmallGold := &PickupEntity{EntityID: room.allocEntityID(), ConfigID: PickupConfigSmallGold, Pos: Vec2{X: 13.0, Y: 10}}
	nearLargeGold := &PickupEntity{EntityID: room.allocEntityID(), ConfigID: PickupConfigLargeGold, Pos: Vec2{X: 12.5, Y: 10}}
	nearEnergy := &PickupEntity{EntityID: room.allocEntityID(), ConfigID: PickupConfigEnergyOrb, Pos: Vec2{X: 12.0, Y: 10}}
	room.pickups = []*PickupEntity{farGold, nearSmallGold, nearLargeGold, nearEnergy}
	sender.drain(101)

	// 推进 1 tick：nearSmallGold 起步速度为 ResourceMagnetStartSpeed (4.0 * 1/30 ≈ 0.133u)，farGold 保持不动
	dt := time.Second / 30
	dtSec := float32(dt.Seconds())
	room.stepPickups(dtSec)
	if farGold.Pos.X != 14.5 || farGold.Magnetizing || farGold.toProto().State != knight.EntityAnimState_ANIM_IDLE {
		t.Fatalf("far resource outside 3.5u should stay idle: x=%v mag=%v state=%v", farGold.Pos.X, farGold.Magnetizing, farGold.toProto().State)
	}
	wantX1 := 13.0 - ResourceMagnetStartSpeed*dtSec
	if math.Abs(float64(nearSmallGold.Pos.X-wantX1)) > 0.02 || !nearSmallGold.Magnetizing || nearSmallGold.toProto().State != knight.EntityAnimState_ANIM_MOVING {
		t.Fatalf("tick1 nearSmallGold pos=%v want=%v mag=%v state=%v", nearSmallGold.Pos.X, wantX1, nearSmallGold.Magnetizing, nearSmallGold.toProto().State)
	}
	step1 := 13.0 - nearSmallGold.Pos.X
	prevX := nearSmallGold.Pos.X
	room.stepPickups(dtSec)
	step2 := prevX - nearSmallGold.Pos.X
	if step2 <= step1 {
		t.Fatalf("expected magnet acceleration: step1=%v step2=%v", step1, step2)
	}

	// 继续推进若干 tick，三个范围内资源应全部被 p1 收集
	for i := 0; i < 20; i++ {
		room.stepPickups(dtSec)
	}
	if len(room.pickups) != 1 || room.pickups[0] != farGold {
		t.Fatalf("expected only farGold remaining, got %d pickups", len(room.pickups))
	}
	if p1.Gold != PickupSmallGoldAmount+PickupLargeGoldAmount {
		t.Fatalf("p1.Gold = %d, want %d", p1.Gold, PickupSmallGoldAmount+PickupLargeGoldAmount)
	}
	if p1.Energy != 100+PickupEnergyOrbAmount {
		t.Fatalf("p1.Energy = %d, want %d", p1.Energy, 100+PickupEnergyOrbAmount)
	}

	var goldEvents, energyEvents, despawnCount int
	for _, env := range sender.drain(101) {
		if ip := env.GetItemPicked(); ip != nil {
			if ip.Uid != p1.UID {
				t.Fatalf("ItemPicked uid=%d, want %d", ip.Uid, p1.UID)
			}
			switch ip.ItemConfigId {
			case PickupConfigSmallGold:
				if ip.GoldGained != PickupSmallGoldAmount {
					t.Fatalf("small gold ItemPicked.GoldGained = %d, want %d", ip.GoldGained, PickupSmallGoldAmount)
				}
				goldEvents++
			case PickupConfigLargeGold:
				if ip.GoldGained != PickupLargeGoldAmount {
					t.Fatalf("large gold ItemPicked.GoldGained = %d, want %d", ip.GoldGained, PickupLargeGoldAmount)
				}
				goldEvents++
			case PickupConfigEnergyOrb:
				if ip.RestoredEnergy != PickupEnergyOrbAmount {
					t.Fatalf("energy orb ItemPicked.RestoredEnergy = %d, want %d", ip.RestoredEnergy, PickupEnergyOrbAmount)
				}
				energyEvents++
			}
		}
		if dp := env.GetEntityDespawn(); dp != nil && dp.Reason == knight.DespawnReason_DESPAWN_CONSUMED {
			despawnCount += len(dp.EntityIds)
		}
	}
	if goldEvents != 2 || energyEvents != 1 || despawnCount != 3 {
		t.Fatalf("unexpected events: gold=%d energy=%d despawn=%d, want 2/1/3", goldEvents, energyEvents, despawnCount)
	}
}

func TestManualInteractSkipsAutoMagnetResources(t *testing.T) {
	sender := newFakeSender()
	room, _ := newRoomOnMap(roomConfig{
		roomID:             403,
		seed:               2027,
		playerUIDs:         []uint64{101},
		loadedTimeoutTicks: 90,
		snapshotEveryTicks: 30,
		moveSpeed:          DefaultMoveSpeed,
		playerRadius:       DefaultPlayerRadius,
		playerHP:           DefaultPlayerHP,
		uidSender:          sender,
	}, 6)
	room.handleRoomLoaded(101, 6)
	p := room.byUID[101]
	p.Pos = Vec2{X: 10, Y: 10}
	p.HP = 50
	p.Gold = 0

	// 脚下放 3 个自动吸附资源，稍远处（1.5u <= 2.2u）放 1 个手动回血药水
	room.pickups = []*PickupEntity{
		{EntityID: room.allocEntityID(), ConfigID: PickupConfigSmallGold, Pos: Vec2{X: 10.0, Y: 10.0}},
		{EntityID: room.allocEntityID(), ConfigID: PickupConfigLargeGold, Pos: Vec2{X: 10.1, Y: 10.0}},
		{EntityID: room.allocEntityID(), ConfigID: PickupConfigEnergyOrb, Pos: Vec2{X: 10.0, Y: 10.1}},
		{EntityID: room.allocEntityID(), ConfigID: PickupConfigHealth, Pos: Vec2{X: 11.5, Y: 10.0}},
	}
	sender.drain(101)

	// 手动交互应跳过 11/12/13，精确拾取稍远的回血药水
	room.applyInput(p, &knight.InputCmd{Seq: 1, Buttons: uint32(knight.InputButtons_BTN_INTERACT)}, 1.0/30.0)
	if p.HP != 50+PickupHealthAmount {
		t.Fatalf("expected manual health pickup healed to %d, got %d", 50+PickupHealthAmount, p.HP)
	}
	if p.Gold != 0 {
		t.Fatalf("manual interact must not consume gold resources, gold=%d", p.Gold)
	}
	if len(room.pickups) != 3 {
		t.Fatalf("expected 3 auto-magnet pickups still untouched, got %d", len(room.pickups))
	}

	// 仅剩自动吸附资源时再按 BTN_INTERACT，不得误吃
	room.applyInput(p, &knight.InputCmd{Seq: 2, Buttons: 0}, 1.0/30.0)
	room.applyInput(p, &knight.InputCmd{Seq: 3, Buttons: uint32(knight.InputButtons_BTN_INTERACT)}, 1.0/30.0)
	if len(room.pickups) != 3 || p.Gold != 0 {
		t.Fatalf("BTN_INTERACT consumed auto-magnet pickup: len=%d gold=%d", len(room.pickups), p.Gold)
	}
}

func TestDualWeaponSlotPickupAndSwapEdgeTrigger(t *testing.T) {
	sender := newFakeSender()
	room, _ := newRoomOnMap(roomConfig{
		roomID:             404,
		seed:               2028,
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
	p.Pos = Vec2{X: 10, Y: 10}
	room.pickups = nil

	// 1. 副槽为空时切枪无效果
	room.applyInput(p, &knight.InputCmd{Seq: 1, Buttons: uint32(knight.InputButtons_BTN_SWAP_WEAPON)}, 1.0/30.0)
	if p.WeaponID != WeaponConfigRifle || p.SecondaryWeaponID != 0 {
		t.Fatalf("swap with empty secondary changed slots: primary=%d secondary=%d", p.WeaponID, p.SecondaryWeaponID)
	}
	room.applyInput(p, &knight.InputCmd{Seq: 2, Buttons: 0}, 1.0/30.0)

	// 2. 拾取霰弹枪箱：旧主武器(步枪)移入副槽，主槽装备霰弹枪
	room.pickups = []*PickupEntity{{EntityID: room.allocEntityID(), ConfigID: PickupConfigWeaponBase + WeaponConfigShotgun, Pos: p.Pos}}
	room.tryPickupInteract(p)
	if p.WeaponID != WeaponConfigShotgun || p.SecondaryWeaponID != WeaponConfigRifle {
		t.Fatalf("after 1st crate: primary=%d secondary=%d, want %d/%d", p.WeaponID, p.SecondaryWeaponID, WeaponConfigShotgun, WeaponConfigRifle)
	}

	// 3. 拾取与副槽相同的步枪箱（P1-2）：拒收，不销毁地面箱子且不互换主副槽
	room.pickups = []*PickupEntity{{EntityID: room.allocEntityID(), ConfigID: PickupConfigWeaponBase + WeaponConfigRifle, Pos: p.Pos}}
	room.tryPickupInteract(p)
	if p.WeaponID != WeaponConfigShotgun || p.SecondaryWeaponID != WeaponConfigRifle || len(room.pickups) != 1 {
		t.Fatalf("duplicate secondary crate must be rejected: primary=%d secondary=%d pickups=%d", p.WeaponID, p.SecondaryWeaponID, len(room.pickups))
	}

	// 4. 双槽已满时拾取第三把武器(脉冲连发枪)：替换主槽，保留副槽(步枪)，并将原主武器(霰弹枪)掉落脚下
	room.pickups = []*PickupEntity{{EntityID: room.allocEntityID(), ConfigID: PickupConfigWeaponBase + WeaponConfigBurst, Pos: p.Pos}}
	room.tryPickupInteract(p)
	if p.WeaponID != WeaponConfigBurst || p.SecondaryWeaponID != WeaponConfigRifle {
		t.Fatalf("after 3rd crate: primary=%d secondary=%d, want %d/%d", p.WeaponID, p.SecondaryWeaponID, WeaponConfigBurst, WeaponConfigRifle)
	}
	if len(room.pickups) != 1 || room.pickups[0].ConfigID != PickupConfigWeaponBase+WeaponConfigShotgun {
		t.Fatalf("expected old primary weapon(Shotgun) dropped on ground, got %+v", room.pickups)
	}

	// 5. BTN_SWAP_WEAPON 上升沿切枪并清空连发状态，按住两帧仅触发一次
	p.BurstRemaining = 2
	p.BurstTimer = 0.05
	room.applyInput(p, &knight.InputCmd{Seq: 3, Buttons: uint32(knight.InputButtons_BTN_SWAP_WEAPON)}, 1.0/30.0)
	if p.WeaponID != WeaponConfigRifle || p.SecondaryWeaponID != WeaponConfigBurst || p.BurstRemaining != 0 || p.BurstTimer != 0 {
		t.Fatalf("swap rising edge failed: primary=%d secondary=%d burst=%d timer=%v", p.WeaponID, p.SecondaryWeaponID, p.BurstRemaining, p.BurstTimer)
	}
	// 持续按住不重复切换
	room.applyInput(p, &knight.InputCmd{Seq: 4, Buttons: uint32(knight.InputButtons_BTN_SWAP_WEAPON)}, 1.0/30.0)
	if p.WeaponID != WeaponConfigRifle || p.SecondaryWeaponID != WeaponConfigBurst {
		t.Fatalf("holding BTN_SWAP_WEAPON should not re-trigger swap: primary=%d secondary=%d", p.WeaponID, p.SecondaryWeaponID)
	}
	// 松开后再次按下切换回脉冲连发枪
	room.applyInput(p, &knight.InputCmd{Seq: 5, Buttons: 0}, 1.0/30.0)
	room.applyInput(p, &knight.InputCmd{Seq: 6, Buttons: uint32(knight.InputButtons_BTN_SWAP_WEAPON)}, 1.0/30.0)
	if p.WeaponID != WeaponConfigBurst || p.SecondaryWeaponID != WeaponConfigRifle {
		t.Fatalf("second swap rising edge failed: primary=%d secondary=%d", p.WeaponID, p.SecondaryWeaponID)
	}
}

func TestCalcMatchCoinsBreakdownFormulas(t *testing.T) {
	// 1. 标准通关 + 存活 + 速通(<300s) + 奇数金币向下取整
	bd := CalcMatchCoinsBreakdown(knight.GameOutcome_OUTCOME_VICTORY, 5, 20, 2, 1, 41, true, 240)
	// Progress = 5*20 + 60 = 160
	// Kills = 20*3 + 2*10 + 1*40 = 120
	// GoldConvert = 41/2 = 20
	// Bonus = 20(alive) + 30(speedrun) = 50
	// Total = 350
	if bd.Progress != 160 || bd.Kills != 120 || bd.GoldConvert != 20 || bd.Bonus != 50 || bd.Total != 350 {
		t.Fatalf("victory fast alive breakdown = %+v, want {160 120 20 50 350}", bd)
	}

	// 2. 通关但耗时 == 300s（不触发速通加成），仅拿存活加成 20
	bdSlow := CalcMatchCoinsBreakdown(knight.GameOutcome_OUTCOME_VICTORY, 4, 5, 1, 1, 40, true, 300)
	if bdSlow.Progress != 140 || bdSlow.Kills != 65 || bdSlow.GoldConvert != 20 || bdSlow.Bonus != 20 || bdSlow.Total != 245 {
		t.Fatalf("victory slow breakdown = %+v, want {140 65 20 20 245}", bdSlow)
	}

	// 3. 通关但阵亡/断线 + 速通：仅拿速通加成 30，无存活加成
	bdDeadWin := CalcMatchCoinsBreakdown(knight.GameOutcome_OUTCOME_VICTORY, 3, 2, 0, 0, 10, false, 180)
	if bdDeadWin.Progress != 120 || bdDeadWin.Kills != 6 || bdDeadWin.GoldConvert != 5 || bdDeadWin.Bonus != 30 || bdDeadWin.Total != 161 {
		t.Fatalf("victory dead fast breakdown = %+v, want {120 6 5 30 161}", bdDeadWin)
	}

	// 4. 失败局：无通关进度奖(+60)、无表现加成
	bdDefeat := CalcMatchCoinsBreakdown(knight.GameOutcome_OUTCOME_DEFEAT, 2, 8, 0, 0, 20, false, 90)
	if bdDefeat.Progress != 40 || bdDefeat.Kills != 24 || bdDefeat.GoldConvert != 10 || bdDefeat.Bonus != 0 || bdDefeat.Total != 74 {
		t.Fatalf("defeat breakdown = %+v, want {40 24 10 0 74}", bdDefeat)
	}
}

func TestMultiRoomCoinsBreakdownAndDisconnectedPlayer(t *testing.T) {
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

	// 3 人局：Map 2(普通战斗房，裁为 2 普通+1 精英) -> Map 6(0怪补给房) -> Map 9(Boss房，seed%5==0 -> Boss 101)
	event.Publish(bus, event.GameStarted, event.GameStartedArgs{
		RoomID:     501,
		Seed:       40,
		PlayerUIDs: []uint64{101, 102, 103},
	})
	// 起始节点换为 Map 2（普通战斗房），东门依次挂 Map 6 / Map 9
	forceManagerRoomMap(t, mgr, 101, 2)
	linkNeighbor(mgr.roomForUID(101), DoorEast, 6)
	for _, uid := range []uint64{101, 102, 103} {
		mgr.Route(uid, "p", "c", &knight.Envelope{
			MsgId:   knight.MsgId_MSG_ROOM_LOADED,
			Payload: &knight.Envelope_RoomLoaded{RoomLoaded: &knight.RoomLoaded{MapId: 2}},
		})
	}
	runner.Step(1)

	room := mgr.roomForUID(101)
	if room == nil {
		t.Fatal("room missing")
	}

	// Map 2：保留 2 只普通怪由 101 击杀，102 击杀额外刷出的 1 只精英怪，且各自获得金币；清怪后开门计 roomsCleared=1
	runner.Post(func() {
		p1 := room.byUID[101]
		p2 := room.byUID[102]
		p3 := room.byUID[103]
		room.pendingWaves = nil
		if len(room.enemies) > 2 {
			room.enemies = room.enemies[:2]
		}
		for _, e := range room.enemies {
			e.IsElite = false
		}
		elite := room.spawnEnemy(EnemySpawnSpec{Pos: Vec2{X: 20, Y: 10}, ConfigID: EnemyConfigElite, IsElite: true})
		for _, e := range room.enemies {
			if e == elite {
				room.damageEnemy(p2.EntityID, p2.UID, e, e.HP, e.Pos)
			} else {
				room.damageEnemy(p1.EntityID, p1.UID, e, e.HP, e.Pos)
			}
		}
		p1.AddGold(25)
		p2.AddGold(19)
		p3.AddGold(10)
	})
	runner.Step(3) // 多推进几 tick 确认同一房间不重复计 roomsCleared

	// 全员进东门洞切换到 Map 6（补给房）
	runner.Post(func() {
		if room.roomsCleared != 1 {
			t.Errorf("after clearing map 2: roomsCleared = %d, want 1", room.roomsCleared)
		}
		eastTrig, _ := room.mapDef.DoorTrigger(DoorEast)
		eastCenter := Vec2{X: (eastTrig.MinX + eastTrig.MaxX) / 2, Y: (eastTrig.MinY + eastTrig.MaxY) / 2}
		for _, p := range room.players {
			p.Pos = eastCenter
		}
	})
	runner.Step(1)

	for _, uid := range []uint64{101, 102, 103} {
		mgr.Route(uid, "p", "c", &knight.Envelope{
			MsgId:   knight.MsgId_MSG_ROOM_LOADED,
			Payload: &knight.Envelope_RoomLoaded{RoomLoaded: &knight.RoomLoaded{MapId: 6}},
		})
	}
	runner.Step(2)

	// 102 在补给房中途断线，验证 leftPlayers 保留 Gold / EliteKills
	event.Publish(bus, event.MemberLeft, event.MemberLeftArgs{RoomID: 501, UID: 102, Reason: event.LeaveDisconnect})
	runner.Step(1)

	// 存活在场的 101、103 进入东门洞切换到 Map 9（Boss 房）
	runner.Post(func() {
		if room.roomsCleared != 2 {
			t.Errorf("after map 6 supply room: roomsCleared = %d, want 2", room.roomsCleared)
		}
		linkNeighbor(room, DoorEast, BossMapID)
		eastTrig, _ := room.mapDef.DoorTrigger(DoorEast)
		eastCenter := Vec2{X: (eastTrig.MinX + eastTrig.MaxX) / 2, Y: (eastTrig.MinY + eastTrig.MaxY) / 2}
		for _, p := range room.players {
			p.Pos = eastCenter
		}
	})
	runner.Step(1)

	for _, uid := range []uint64{101, 103} {
		mgr.Route(uid, "p", "c", &knight.Envelope{
			MsgId:   knight.MsgId_MSG_ROOM_LOADED,
			Payload: &knight.Envelope_RoomLoaded{RoomLoaded: &knight.RoomLoaded{MapId: 9}},
		})
	}
	runner.Step(1)

	// 101 击杀 Boss：101 与 103 均计 BossKills++，roomsCleared=3，触发胜利结算
	runner.Post(func() {
		boss := room.enemies[0]
		p1 := room.byUID[101]
		room.damageEnemy(p1.EntityID, p1.UID, boss, boss.HP+10, boss.Pos)
	})
	runner.Step(2)

	if err := mgr.WaitPersist(t.Context()); err != nil {
		t.Fatalf("WaitPersist: %v", err)
	}

	var gr *knight.GameResult
	deadline := time.Now().Add(time.Second)
	for time.Now().Before(deadline) {
		for _, env := range sender.drain(101) {
			if r := env.GetGameResult(); r != nil {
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

	byUID := make(map[uint64]*knight.PlayerResult, len(gr.Results))
	for _, r := range gr.Results {
		byUID[r.Uid] = r
	}

	// 校验 101：3 房通关 Progress=120，2 普通+1 Boss Kills=46，Gold=25 -> Convert=12，Alive+Fast Bonus=50 -> Total=228
	r101 := byUID[101]
	if r101 == nil || r101.CoinsProgress != 120 || r101.CoinsKills != 46 ||
		r101.CoinsGoldConvert != 12 || r101.CoinsBonus != 50 ||
		r101.GoldRemaining != 25 || r101.CoinsEarned != 228 {
		t.Fatalf("unexpected r101: %+v", r101)
	}

	// 校验 103（在场存活助攻 Boss）：3 房 Progress=120，0 普通+1 Boss Kills=40，Gold=10 -> Convert=5，Alive+Fast Bonus=50 -> Total=215
	r103 := byUID[103]
	if r103 == nil || r103.CoinsProgress != 120 || r103.CoinsKills != 40 ||
		r103.CoinsGoldConvert != 5 || r103.CoinsBonus != 50 ||
		r103.GoldRemaining != 10 || r103.CoinsEarned != 215 || r103.Kills != 0 {
		t.Fatalf("unexpected r103: %+v", r103)
	}

	// 校验 102（中途断线）：3 房 Progress=120，1 精英 Kills=10，Gold=19 -> Convert=9，Dead+Fast Bonus=30 -> Total=169
	r102 := byUID[102]
	if r102 == nil || r102.Alive || r102.CoinsProgress != 120 || r102.CoinsKills != 10 ||
		r102.CoinsGoldConvert != 9 || r102.CoinsBonus != 30 ||
		r102.GoldRemaining != 19 || r102.CoinsEarned != 169 {
		t.Fatalf("unexpected r102: %+v", r102)
	}

	// 校验持久化器收到一致的 CoinsEarned
	if recorder.count() != 1 || len(recorder.first().players) != 3 {
		t.Fatalf("unexpected recorder state: %+v", recorder.first())
	}
	recCoins := make(map[uint64]uint32, 3)
	for _, ps := range recorder.first().players {
		recCoins[ps.UID] = ps.CoinsEarned
	}
	if recCoins[101] != 228 || recCoins[102] != 169 || recCoins[103] != 215 {
		t.Fatalf("recorder coins mismatch: %+v", recCoins)
	}
}

func TestFullEnergySkipsOrbMagnetAndTeammateCollects(t *testing.T) {
	sender := newFakeSender()
	room, _ := newRoomOnMap(roomConfig{
		roomID:             405,
		seed:               2030,
		playerUIDs:         []uint64{101, 102},
		loadedTimeoutTicks: 90,
		snapshotEveryTicks: 30,
		moveSpeed:          DefaultMoveSpeed,
		playerRadius:       DefaultPlayerRadius,
		playerHP:           DefaultPlayerHP,
		uidSender:          sender,
	}, 6)
	room.handleRoomLoaded(101, 6)
	room.handleRoomLoaded(102, 6)
	room.pickups = nil

	p1 := room.byUID[101]
	p2 := room.byUID[102]
	p1.Pos = Vec2{X: 10.0, Y: 10.0}
	p2.Pos = Vec2{X: 12.5, Y: 10.0}
	p1.Energy = p1.MaxEnergy // 满蓝玩家离能量球更近
	p2.Energy = p2.MaxEnergy // 初始两人均满蓝

	orb := &PickupEntity{EntityID: room.allocEntityID(), ConfigID: PickupConfigEnergyOrb, Pos: Vec2{X: 10.3, Y: 10.0}}
	gold := &PickupEntity{EntityID: room.allocEntityID(), ConfigID: PickupConfigSmallGold, Pos: Vec2{X: 10.3, Y: 10.0}}
	room.pickups = []*PickupEntity{orb, gold}
	sender.drain(101)
	sender.drain(102)

	dt := float32((time.Second / 30).Seconds())
	// 两人都满蓝时：金币仍被更近的 p1 吸走，能量球原地不动且不被消耗
	for i := 0; i < 5; i++ {
		room.stepPickups(dt)
	}
	if p1.Gold != PickupSmallGoldAmount {
		t.Fatalf("full-energy player should still collect gold: got %d, want %d", p1.Gold, PickupSmallGoldAmount)
	}
	if len(room.pickups) != 1 || room.pickups[0] != orb {
		t.Fatalf("energy orb should remain untouched when all players are full energy, got %d pickups", len(room.pickups))
	}
	if orb.Pos != (Vec2{X: 10.3, Y: 10.0}) {
		t.Fatalf("energy orb moved despite full-energy players: pos=%+v", orb.Pos)
	}

	// 队友 p2 缺蓝（距离 2.2u <= 3.5u），即使满蓝 p1 紧贴能量球(0.3u)，能量球也应飞向 p2 并被 p2 吸收
	p2.Energy = p2.MaxEnergy - 10
	// 再放第二颗能量球紧贴 p2，验证同 Tick 第一颗回满后第二颗不会被 p2 浪费
	orb2 := &PickupEntity{EntityID: room.allocEntityID(), ConfigID: PickupConfigEnergyOrb, Pos: p2.Pos}
	room.pickups = []*PickupEntity{orb, orb2}
	sender.drain(102)

	for i := 0; i < 15; i++ {
		room.stepPickups(dt)
	}
	if p2.Energy != p2.MaxEnergy {
		t.Fatalf("p2 should be topped up to MaxEnergy=%d, got %d", p2.MaxEnergy, p2.Energy)
	}
	if len(room.pickups) != 1 {
		t.Fatalf("expected 1 spare energy orb remaining after p2 reached MaxEnergy, got %d", len(room.pickups))
	}
	var p2OrbPicked int
	for _, env := range sender.drain(102) {
		if ip := env.GetItemPicked(); ip != nil && ip.ItemConfigId == PickupConfigEnergyOrb {
			if ip.Uid != p2.UID || ip.RestoredEnergy != 10 {
				t.Fatalf("unexpected energy orb ItemPicked: %+v", ip)
			}
			p2OrbPicked++
		}
	}
	if p2OrbPicked != 1 {
		t.Fatalf("expected exactly 1 energy orb collected by p2, got %d", p2OrbPicked)
	}
}

func TestFullHPSkipsHealthPotionAndDoesNotBlockAdjacentCrate(t *testing.T) {
	sender := newFakeSender()
	room, _ := newRoomOnMap(roomConfig{
		roomID:             406,
		seed:               2031,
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
	p.Pos = Vec2{X: 10.0, Y: 10.0}
	p.HP = p.MaxHP

	// 1. 满血站在回血药水上按 BTN_INTERACT：不消耗药水、不发 ItemPicked/EntityDespawn
	potion := &PickupEntity{EntityID: room.allocEntityID(), ConfigID: PickupConfigHealth, Pos: p.Pos}
	room.pickups = []*PickupEntity{potion}
	sender.drain(101)

	room.applyInput(p, &knight.InputCmd{Seq: 1, Buttons: uint32(knight.InputButtons_BTN_INTERACT)}, 1.0/30.0)
	if len(room.pickups) != 1 || room.pickups[0] != potion {
		t.Fatalf("full HP player must not consume health potion: len=%d", len(room.pickups))
	}
	for _, env := range sender.drain(101) {
		if env.GetItemPicked() != nil || env.GetEntityDespawn() != nil {
			t.Fatalf("unexpected pickup/despawn event for full HP player: %+v", env)
		}
	}

	// 2. 满血同时站在回血药水(0u)与稍远武器箱(1.2u)旁：跳过药水拾取武器箱
	crate := &PickupEntity{EntityID: room.allocEntityID(), ConfigID: PickupConfigWeaponBase + WeaponConfigSniper, Pos: Vec2{X: 11.2, Y: 10.0}}
	room.pickups = []*PickupEntity{potion, crate}
	room.applyInput(p, &knight.InputCmd{Seq: 2, Buttons: 0}, 1.0/30.0)
	room.applyInput(p, &knight.InputCmd{Seq: 3, Buttons: uint32(knight.InputButtons_BTN_INTERACT)}, 1.0/30.0)

	if p.WeaponID != WeaponConfigSniper || p.SecondaryWeaponID != WeaponConfigRifle {
		t.Fatalf("expected crate picked up while skipping potion: primary=%d secondary=%d", p.WeaponID, p.SecondaryWeaponID)
	}
	if len(room.pickups) != 1 || room.pickups[0] != potion {
		t.Fatalf("expected health potion still on ground after picking adjacent crate, got %+v", room.pickups)
	}

	// 3. 扣血后按 BTN_INTERACT 正常消耗该药水回血
	p.HP = p.MaxHP - 20
	room.applyInput(p, &knight.InputCmd{Seq: 4, Buttons: 0}, 1.0/30.0)
	room.applyInput(p, &knight.InputCmd{Seq: 5, Buttons: uint32(knight.InputButtons_BTN_INTERACT)}, 1.0/30.0)
	if p.HP != p.MaxHP || len(room.pickups) != 0 {
		t.Fatalf("injured player should consume health potion: hp=%d/%d pickups=%d", p.HP, p.MaxHP, len(room.pickups))
	}
}

func TestRoomTransitionResetsPrevButtonsAndBurstTimer(t *testing.T) {
	sender := newFakeSender()
	room, _ := newRoomOnMap(roomConfig{
		roomID:             407,
		seed:               2032,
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
	// 东门挂一个同为 Map 6 的未初始化邻居节点
	openDoorsTo(room, DoorEast)
	nb := room.floor.ByID[room.floor.CurrentNode().Neighbors[DoorEast]]
	nb.MapID, nb.Role, nb.Initialized, nb.Cleared = 6, RoleSupply, false, false
	p := room.byUID[101]
	p.SecondaryWeaponID = WeaponConfigShotgun
	p.HP = p.MaxHP - 20
	p.BurstRemaining = 2
	p.BurstTimer = 0.06
	// 切房瞬间按住切枪键与交互键，使 PrevButtons 置位
	p.PrevButtons = uint32(knight.InputButtons_BTN_SWAP_WEAPON) | uint32(knight.InputButtons_BTN_INTERACT)
	eastTrig, _ := room.mapDef.DoorTrigger(DoorEast)
	p.Pos = Vec2{X: (eastTrig.MinX + eastTrig.MaxX) / 2, Y: (eastTrig.MinY + eastTrig.MaxY) / 2} // 东门洞触发区中心

	// 补给房默认 doorOpen=true，推进 1 tick 触发东门切房
	room.Tick(time.Second / 30)
	if room.phase != phaseLoading || room.transitionSeq != 2 {
		t.Fatalf("expected door transition to loading seq=2, got phase=%d seq=%d", room.phase, room.transitionSeq)
	}
	if p.PrevButtons != 0 || p.BurstRemaining != 0 || p.BurstTimer != 0 {
		t.Fatalf("door transition must reset PrevButtons/BurstRemaining/BurstTimer, got prev=%d burst=%d timer=%v",
			p.PrevButtons, p.BurstRemaining, p.BurstTimer)
	}

	// 加载进入新房，在首帧立即按 BTN_SWAP_WEAPON 和 BTN_INTERACT，验证上升沿不被吞
	room.handleRoomLoadedWithSeq(101, 6, room.transitionSeq)
	if len(room.pickups) != 1 || room.pickups[0].ConfigID != PickupConfigWeaponChest {
		t.Fatalf("expected Map 6 to spawn 1 WeaponChest(32), got %+v", room.pickups)
	}
	chestID := room.pickups[0].EntityID
	p.Pos = room.pickups[0].Pos // 宝箱房中心武器宝箱
	room.applyInput(p, &knight.InputCmd{
		Seq:     10,
		Buttons: uint32(knight.InputButtons_BTN_SWAP_WEAPON) | uint32(knight.InputButtons_BTN_INTERACT),
	}, 1.0/30.0)

	if p.WeaponID != WeaponConfigShotgun || p.SecondaryWeaponID != WeaponConfigRifle {
		t.Fatalf("first-frame BTN_SWAP_WEAPON after transition was swallowed: primary=%d secondary=%d", p.WeaponID, p.SecondaryWeaponID)
	}
	if len(room.pickups) != 1 || room.pickups[0].EntityID == chestID || room.pickups[0].ConfigID <= PickupConfigWeaponBase {
		t.Fatalf("first-frame BTN_INTERACT after transition was swallowed: pickups=%+v", room.pickups)
	}
}

func TestBossKillSpawnsNoInvalidDropsAndTriggersVictory(t *testing.T) {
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
		RoomID:     408,
		Seed:       2033,
		PlayerUIDs: []uint64{101},
	})
	forceManagerRoomMap(t, mgr, 101, 9)
	mgr.Route(101, "p", "c", &knight.Envelope{
		MsgId:   knight.MsgId_MSG_ROOM_LOADED,
		Payload: &knight.Envelope_RoomLoaded{RoomLoaded: &knight.RoomLoaded{MapId: 9}},
	})
	runner.Step(1)

	room := mgr.roomForUID(101)
	if room == nil {
		t.Fatal("boss room missing")
	}

	// 玩家贴脸击杀 Boss：掉落 Boss 全矩阵战利品（2 大金币 + 3 能量球 + 1 大药水/复原药水 + 1 武器箱）并正常触发 Victory 结算
	g := Global()
	wantBossLootCount := g.BossLargeGoldCount + g.BossEnergyOrbCount + 2
	runner.Post(func() {
		sender.drain(101)
		boss := room.enemies[0]
		p := room.byUID[101]
		p.Pos = boss.Pos
		room.damageEnemy(p.EntityID, p.UID, boss, boss.HP+100, boss.Pos)
		if len(room.pickups) != wantBossLootCount {
			t.Errorf("boss kill spawned %d pickups, want %d", len(room.pickups), wantBossLootCount)
		}
	})
	runner.Step(2)

	if err := mgr.WaitPersist(t.Context()); err != nil {
		t.Fatalf("WaitPersist: %v", err)
	}

	var gr *knight.GameResult
	var gotBossSpawn bool
	deadline := time.Now().Add(time.Second)
	for time.Now().Before(deadline) {
		for _, env := range sender.drain(101) {
			if sp := env.GetEntitySpawn(); sp != nil && len(sp.Entities) == wantBossLootCount {
				gotBossSpawn = true
			}
			if r := env.GetGameResult(); r != nil {
				gr = r
			}
		}
		if gr != nil {
			break
		}
		time.Sleep(5 * time.Millisecond)
	}
	if !gotBossSpawn {
		t.Fatalf("expected EntitySpawn with %d boss loot pickups", wantBossLootCount)
	}
	if gr == nil {
		t.Fatal("expected GameResult on boss kill")
	}
	if gr.Outcome != knight.GameOutcome_OUTCOME_VICTORY {
		t.Fatalf("Outcome = %v, want OUTCOME_VICTORY", gr.Outcome)
	}
	if len(gr.Results) != 1 || gr.Results[0].CoinsKills != 40 {
		t.Fatalf("unexpected boss victory player result: %+v", gr.Results)
	}
}

func TestFullWeaponSlotsDropOldPrimaryAndSkipDuplicatePrimary(t *testing.T) {
	sender := newFakeSender()
	room, _ := newRoomOnMap(roomConfig{
		roomID:             409,
		seed:               2034,
		playerUIDs:         []uint64{101, 102},
		playerLoadouts: []event.PlayerLoadout{
			{UID: 101, CharacterID: CharacterConfigKnight, WeaponID: WeaponConfigShotgun, CharacterLevel: 1},
			{UID: 102, CharacterID: CharacterConfigMage, WeaponID: WeaponConfigRifle, CharacterLevel: 1},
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
	p1.Pos = Vec2{X: 10.0, Y: 10.0}
	p2.Pos = Vec2{X: 10.5, Y: 10.0}
	p1.SecondaryWeaponID = WeaponConfigRifle // p1 满双槽：主=Shotgun, 副=Rifle

	// 1. 拾取与主槽相同的武器箱(Shotgun)：不可消耗，不发事件
	dupCrate := &PickupEntity{EntityID: room.allocEntityID(), ConfigID: PickupConfigWeaponBase + WeaponConfigShotgun, Pos: p1.Pos}
	room.pickups = []*PickupEntity{dupCrate}
	sender.drain(101)

	room.applyInput(p1, &knight.InputCmd{Seq: 1, Buttons: uint32(knight.InputButtons_BTN_INTERACT)}, 1.0/30.0)
	if len(room.pickups) != 1 || room.pickups[0] != dupCrate || p1.WeaponID != WeaponConfigShotgun {
		t.Fatalf("duplicate primary crate must not be consumed: len=%d primary=%d", len(room.pickups), p1.WeaponID)
	}
	for _, env := range sender.drain(101) {
		if env.GetItemPicked() != nil || env.GetEntityDespawn() != nil {
			t.Fatalf("unexpected event for duplicate primary crate: %+v", env)
		}
	}

	// 2. 同款主武器箱(0u) + 第三把武器箱(Sniper, 1.0u)：跳过同款箱，拾取 Sniper，并将原主武器(Shotgun)掉落脚下
	sniperCrate := &PickupEntity{EntityID: room.allocEntityID(), ConfigID: PickupConfigWeaponBase + WeaponConfigSniper, Pos: Vec2{X: 11.0, Y: 10.0}}
	room.pickups = []*PickupEntity{dupCrate, sniperCrate}
	sender.drain(101)

	room.applyInput(p1, &knight.InputCmd{Seq: 2, Buttons: 0}, 1.0/30.0)
	room.applyInput(p1, &knight.InputCmd{Seq: 3, Buttons: uint32(knight.InputButtons_BTN_INTERACT)}, 1.0/30.0)

	if p1.WeaponID != WeaponConfigSniper || p1.SecondaryWeaponID != WeaponConfigRifle {
		t.Fatalf("expected p1 equipped Sniper/Rifle, got %d/%d", p1.WeaponID, p1.SecondaryWeaponID)
	}
	if len(room.pickups) != 2 {
		t.Fatalf("expected dupCrate + dropped Shotgun crate on ground, got %d pickups", len(room.pickups))
	}
	dropped := room.pickups[1]
	if dropped.ConfigID != PickupConfigWeaponBase+WeaponConfigShotgun {
		t.Fatalf("dropped crate config=%d, want %d", dropped.ConfigID, PickupConfigWeaponBase+WeaponConfigShotgun)
	}
	if circleHitsAnyWall(dropped.Pos, 0.35, room.geom) {
		t.Fatalf("dropped weapon crate stuck in wall at %+v", dropped.Pos)
	}

	var spawnedDropped bool
	var despawnedSniper bool
	for _, env := range sender.drain(101) {
		if sp := env.GetEntitySpawn(); sp != nil {
			for _, ent := range sp.Entities {
				if ent.EntityId == dropped.EntityID && ent.ConfigId == PickupConfigWeaponBase+WeaponConfigShotgun {
					spawnedDropped = true
				}
			}
		}
		if dp := env.GetEntityDespawn(); dp != nil && dp.Reason == knight.DespawnReason_DESPAWN_CONSUMED {
			for _, id := range dp.EntityIds {
				if id == sniperCrate.EntityID {
					despawnedSniper = true
				}
			}
		}
	}
	if !spawnedDropped || !despawnedSniper {
		t.Fatalf("expected EntitySpawn(dropped=%v) and EntityDespawn(sniper=%v)", spawnedDropped, despawnedSniper)
	}

	// 3. 仅留掉落的 Shotgun 箱在地上，验证队友 p2 可拾取（主=Shotgun, 副=Rifle）
	room.pickups = []*PickupEntity{dropped}
	room.applyInput(p2, &knight.InputCmd{Seq: 1, Buttons: uint32(knight.InputButtons_BTN_INTERACT)}, 1.0/30.0)
	if p2.WeaponID != WeaponConfigShotgun || p2.SecondaryWeaponID != WeaponConfigRifle || len(room.pickups) != 0 {
		t.Fatalf("teammate failed to pick dropped weapon: p2=%d/%d pickups=%d", p2.WeaponID, p2.SecondaryWeaponID, len(room.pickups))
	}

	// 4. 玩家本人重新拾取自己掉落的武器箱（换回旧枪并再次掉落当前主枪）
	droppedAgain := &PickupEntity{EntityID: room.allocEntityID(), ConfigID: PickupConfigWeaponBase + WeaponConfigShotgun, Pos: p1.Pos}
	room.pickups = []*PickupEntity{droppedAgain}
	room.applyInput(p1, &knight.InputCmd{Seq: 4, Buttons: 0}, 1.0/30.0)
	room.applyInput(p1, &knight.InputCmd{Seq: 5, Buttons: uint32(knight.InputButtons_BTN_INTERACT)}, 1.0/30.0)
	if p1.WeaponID != WeaponConfigShotgun || p1.SecondaryWeaponID != WeaponConfigRifle {
		t.Fatalf("p1 failed to re-equip dropped Shotgun: %d/%d", p1.WeaponID, p1.SecondaryWeaponID)
	}
	if len(room.pickups) != 1 || room.pickups[0].ConfigID != PickupConfigWeaponBase+WeaponConfigSniper {
		t.Fatalf("expected Sniper dropped when p1 re-equipped Shotgun, got %+v", room.pickups)
	}
}
