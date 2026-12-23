package world

import (
	"encoding/json"
	"math"
	"testing"
	"time"

	"knight-server/internal/event"
	knight "knight-server/protogen"
)

func TestLubanItemsAndGlobalConfigContractV12(t *testing.T) {
	items := AllItems()
	if len(items) != 10 {
		t.Fatalf("AllItems() len = %d, want 10 (5 potions + 3 auto-magnet resources + 2 chests)", len(items))
	}
	wantIDs := []uint32{
		PickupConfigSmallHealth,
		PickupConfigLargeHealth,
		PickupConfigSmallEnergy,
		PickupConfigLargeEnergy,
		PickupConfigRestorePotion,
		PickupConfigSmallGold,
		PickupConfigLargeGold,
		PickupConfigEnergyOrb,
		PickupConfigRewardChest,
		PickupConfigWeaponChest,
	}
	for i, wantID := range wantIDs {
		if items[i].ID != wantID {
			t.Fatalf("items[%d].ID = %d, want %d", i, items[i].ID, wantID)
		}
	}

	smallHP, ok := GetItemConfig(PickupConfigSmallHealth)
	if !ok || !smallHP.HasEffect(ItemEffectRestoreHealth) || smallHP.EffectValue(ItemEffectRestoreHealth) != 30 || smallHP.ShopPrice != 15 {
		t.Fatalf("unexpected SmallHealth config: %+v", smallHP)
	}
	restore, ok := GetItemConfig(PickupConfigRestorePotion)
	if !ok || len(restore.Effects) != 2 ||
		!restore.HasEffect(ItemEffectRestoreHealth) || restore.EffectValue(ItemEffectRestoreHealth) != 40 ||
		!restore.HasEffect(ItemEffectRestoreEnergy) || restore.EffectValue(ItemEffectRestoreEnergy) != 80 ||
		restore.ShopPrice != 45 {
		t.Fatalf("unexpected RestorePotion config: %+v", restore)
	}
	rewardChest, ok := GetItemConfig(PickupConfigRewardChest)
	if !ok || !rewardChest.IsChest() || rewardChest.ChestEffectType() != ItemEffectOpenRewardChest || rewardChest.AutoMagnet {
		t.Fatalf("unexpected RewardChest config: %+v", rewardChest)
	}
	weaponChest, ok := GetItemConfig(PickupConfigWeaponChest)
	if !ok || !weaponChest.IsChest() || weaponChest.ChestEffectType() != ItemEffectOpenWeaponChest || weaponChest.AutoMagnet {
		t.Fatalf("unexpected WeaponChest config: %+v", weaponChest)
	}
	if PickupHealthAmount != 30 || PickupHealthLargeAmount != 70 ||
		PickupEnergySmallAmount != 60 || PickupEnergyLargeAmount != 150 ||
		PickupRestoreHealthAmount != 40 || PickupRestoreEnergyAmount != 80 {
		t.Fatalf("unexpected exported potion amounts: %d/%d/%d/%d/%d/%d",
			PickupHealthAmount, PickupHealthLargeAmount, PickupEnergySmallAmount,
			PickupEnergyLargeAmount, PickupRestoreHealthAmount, PickupRestoreEnergyAmount)
	}

	g := Global()
	if g.PickupWeightHealth != 50 || g.PickupWeightEnergy != 50 ||
		g.NormalEnemyEnergyOrbMin != 1 || g.NormalEnemyEnergyOrbMax != 2 ||
		g.EliteEnemyEnergyOrbMin != 1 || g.EliteEnemyEnergyOrbMax != 2 ||
		g.NormalEnemyEnergyDropChance != 0.3 || g.NormalEnemyGoldDropChance != 0.2 ||
		g.EliteEnemyEnergyDropChance != 0.6 || g.EliteEnemyGoldDropChance != 0.5 ||
		g.RewardChestWeightResource != 70 || g.RewardChestWeightPotion != 20 || g.RewardChestWeightWeapon != 10 ||
		g.RewardChestEnergyMin != 3 || g.RewardChestEnergyMax != 5 ||
		g.RewardChestGoldMin != 2 || g.RewardChestGoldMax != 4 ||
		math.Abs(float64(g.ChestLootScatterRadius-0.95)) > 1e-5 ||
		g.BossEnergyOrbCount != 3 || g.BossLargeGoldCount != 2 ||
		g.ShopRestorePotionChance != 0.2 || g.BossRestorePotionChance != 0.5 ||
		g.ResourceMagnetStartSpeed != 4.0 || g.ResourceMagnetAccel != 32.0 {
		t.Fatalf("unexpected GlobalConfig v12 fields: %+v", g)
	}

	goldOre, ok := GetDestructibleConfig(DestructibleConfigGoldOre)
	if !ok || goldOre.DropItemID != PickupConfigSmallGold || goldOre.ShatterDropItemID != PickupConfigLargeGold {
		t.Fatalf("unexpected GoldOre config: %+v", goldOre)
	}
	energyOre, ok := GetDestructibleConfig(DestructibleConfigEnergyOre)
	if !ok || energyOre.DropItemID != PickupConfigEnergyOrb || energyOre.ShatterDropItemID != PickupConfigEnergyOrb {
		t.Fatalf("unexpected EnergyOre config: %+v", energyOre)
	}

	// 兜底售价不引用已移除的核心道具
	if got := ShopPriceForItem(9999); got != smallHP.ShopPrice {
		t.Fatalf("ShopPriceForItem(unknown) = %d, want %d", got, smallHP.ShopPrice)
	}
}

func TestFivePotionsAndRestorePotionDualRecovery(t *testing.T) {
	sender := newFakeSender()
	room, _ := newRoomOnMap(roomConfig{
		roomID:             901,
		seed:               1001,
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

	// 1. 小生命药水 +30 HP
	p.HP = 40
	p.Energy = p.MaxEnergy
	room.pickups = []*PickupEntity{{EntityID: room.allocEntityID(), ConfigID: PickupConfigSmallHealth, Pos: p.Pos}}
	sender.drain(101)
	room.tryPickupInteract(p)
	if p.HP != 70 || len(room.pickups) != 0 {
		t.Fatalf("SmallHealth failed: hp=%d pickups=%d", p.HP, len(room.pickups))
	}

	// 2. 大生命药水 +70 HP（钳制到 MaxHP=120）
	p.HP = 40
	room.pickups = []*PickupEntity{{EntityID: room.allocEntityID(), ConfigID: PickupConfigLargeHealth, Pos: p.Pos}}
	room.tryPickupInteract(p)
	if p.HP != 110 || len(room.pickups) != 0 {
		t.Fatalf("LargeHealth failed: hp=%d pickups=%d", p.HP, len(room.pickups))
	}

	// 3. 小能量药水 +60 Energy
	p.Energy = 20
	room.pickups = []*PickupEntity{{EntityID: room.allocEntityID(), ConfigID: PickupConfigSmallEnergy, Pos: p.Pos}}
	room.tryPickupInteract(p)
	if p.Energy != 80 || len(room.pickups) != 0 {
		t.Fatalf("SmallEnergy failed: energy=%d pickups=%d", p.Energy, len(room.pickups))
	}

	// 4. 大能量药水 +150 Energy（钳制到 MaxEnergy=180）
	p.Energy = 20
	room.pickups = []*PickupEntity{{EntityID: room.allocEntityID(), ConfigID: PickupConfigLargeEnergy, Pos: p.Pos}}
	room.tryPickupInteract(p)
	if p.Energy != 170 || len(room.pickups) != 0 {
		t.Fatalf("LargeEnergy failed: energy=%d pickups=%d", p.Energy, len(room.pickups))
	}

	// 5. 复原药水双恢复（+40 HP & +80 Energy），ItemPicked 同时携带 HealedHp 与 RestoredEnergy
	p.HP = 50
	p.Energy = 60
	sender.drain(101)
	restoreID := room.allocEntityID()
	room.pickups = []*PickupEntity{{EntityID: restoreID, ConfigID: PickupConfigRestorePotion, Pos: p.Pos}}
	room.tryPickupInteract(p)
	if p.HP != 90 || p.Energy != 140 || len(room.pickups) != 0 {
		t.Fatalf("RestorePotion dual recovery failed: hp=%d energy=%d pickups=%d", p.HP, p.Energy, len(room.pickups))
	}
	var gotDualPicked bool
	for _, env := range sender.drain(101) {
		if ip := env.GetItemPicked(); ip != nil && ip.ItemEntityId == restoreID &&
			ip.ItemConfigId == PickupConfigRestorePotion && ip.HealedHp == 40 && ip.RestoredEnergy == 80 {
			gotDualPicked = true
		}
	}
	if !gotDualPicked {
		t.Fatal("expected ItemPicked with HealedHp=40 and RestoredEnergy=80 for RestorePotion")
	}

	// 6. 复原药水仅一项不满也允许拾取（满血缺蓝 / 满蓝缺血）
	p.HP = p.MaxHP
	p.Energy = 100
	room.pickups = []*PickupEntity{{EntityID: room.allocEntityID(), ConfigID: PickupConfigRestorePotion, Pos: p.Pos}}
	room.tryPickupInteract(p)
	if p.Energy != 180 || len(room.pickups) != 0 {
		t.Fatalf("RestorePotion should allow pickup when HP full & Energy missing: energy=%d pickups=%d", p.Energy, len(room.pickups))
	}

	p.HP = 80
	p.Energy = p.MaxEnergy
	room.pickups = []*PickupEntity{{EntityID: room.allocEntityID(), ConfigID: PickupConfigRestorePotion, Pos: p.Pos}}
	room.tryPickupInteract(p)
	if p.HP != 120 || len(room.pickups) != 0 {
		t.Fatalf("RestorePotion should allow pickup when Energy full & HP missing: hp=%d pickups=%d", p.HP, len(room.pickups))
	}
}

func TestPickupRejectedUnicastAndValidTargetPriority(t *testing.T) {
	sender := newFakeSender()
	room, _ := newRoomOnMap(roomConfig{
		roomID:             902,
		seed:               1002,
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
	p1 := room.byUID[101]
	p1.Pos = Vec2{X: 10, Y: 10}
	p1.SecondaryWeaponID = WeaponConfigShotgun
	room.pickups = nil
	room.shopStands = nil

	expectRejectUnicast := func(name string, wantEntityID, wantConfigID uint32, wantReason knight.PickupRejectReason) {
		t.Helper()
		sender.drain(101)
		sender.drain(102)
		room.tryPickupInteract(p1)

		var got *knight.PickupRejected
		for _, env := range sender.drain(101) {
			if pr := env.GetPickupRejected(); pr != nil {
				if got != nil {
					t.Fatalf("%s: received multiple PickupRejected envelopes", name)
				}
				got = pr
			}
		}
		if got == nil {
			t.Fatalf("%s: expected PickupRejected unicast to uid=101, got none", name)
		}
		if got.TargetEntityId != wantEntityID || got.ItemConfigId != wantConfigID || got.Reason != wantReason {
			t.Fatalf("%s: got (%d,%d,%v), want (%d,%d,%v)",
				name, got.TargetEntityId, got.ItemConfigId, got.Reason, wantEntityID, wantConfigID, wantReason)
		}
		for _, env := range sender.drain(102) {
			if env.GetPickupRejected() != nil {
				t.Fatalf("%s: PickupRejected must be unicast only, but teammate uid=102 received it", name)
			}
		}
	}

	// 1. 满血 → PICKUP_REJECT_HP_FULL
	p1.HP = p1.MaxHP
	p1.Energy = p1.MaxEnergy
	hpID := room.allocEntityID()
	room.pickups = []*PickupEntity{{EntityID: hpID, ConfigID: PickupConfigSmallHealth, Pos: p1.Pos}}
	expectRejectUnicast("hp_full", hpID, PickupConfigSmallHealth, knight.PickupRejectReason_PICKUP_REJECT_HP_FULL)

	// 2. 满蓝 → PICKUP_REJECT_ENERGY_FULL
	enID := room.allocEntityID()
	room.pickups = []*PickupEntity{{EntityID: enID, ConfigID: PickupConfigLargeEnergy, Pos: p1.Pos}}
	expectRejectUnicast("energy_full", enID, PickupConfigLargeEnergy, knight.PickupRejectReason_PICKUP_REJECT_ENERGY_FULL)

	// 3. 满血且满蓝 + 复原药水 → PICKUP_REJECT_BOTH_FULL
	reID := room.allocEntityID()
	room.pickups = []*PickupEntity{{EntityID: reID, ConfigID: PickupConfigRestorePotion, Pos: p1.Pos}}
	expectRejectUnicast("both_full", reID, PickupConfigRestorePotion, knight.PickupRejectReason_PICKUP_REJECT_BOTH_FULL)

	// 4. 重复武器（主槽 & 副槽）→ PICKUP_REJECT_ALREADY_OWNED_WEAPON
	w1ID := room.allocEntityID()
	room.pickups = []*PickupEntity{{EntityID: w1ID, ConfigID: PickupConfigWeaponBase + WeaponConfigRifle, Pos: p1.Pos}}
	expectRejectUnicast("owned_primary", w1ID, PickupConfigWeaponBase+WeaponConfigRifle, knight.PickupRejectReason_PICKUP_REJECT_ALREADY_OWNED_WEAPON)

	w2ID := room.allocEntityID()
	room.pickups = []*PickupEntity{{EntityID: w2ID, ConfigID: PickupConfigWeaponBase + WeaponConfigShotgun, Pos: p1.Pos}}
	expectRejectUnicast("owned_secondary", w2ID, PickupConfigWeaponBase+WeaponConfigShotgun, knight.PickupRejectReason_PICKUP_REJECT_ALREADY_OWNED_WEAPON)

	// 5. 商店金币不足 → PICKUP_REJECT_INSUFFICIENT_GOLD
	room.pickups = nil
	p1.Gold = 10
	p1.HP = 50
	standID := room.allocEntityID()
	room.shopStands = []*ShopStandEntity{{
		EntityID:     standID,
		SlotIndex:    0,
		ItemConfigID: PickupConfigLargeHealth,
		Price:        35,
		Pos:          p1.Pos,
	}}
	expectRejectUnicast("insufficient_gold", standID, PickupConfigLargeHealth, knight.PickupRejectReason_PICKUP_REJECT_INSUFFICIENT_GOLD)

	// 6. 自动吸附资源（金币/能量球）绝不触发 PickupRejected
	room.shopStands = nil
	room.pickups = []*PickupEntity{
		{EntityID: room.allocEntityID(), ConfigID: PickupConfigSmallGold, Pos: p1.Pos},
		{EntityID: room.allocEntityID(), ConfigID: PickupConfigEnergyOrb, Pos: p1.Pos},
	}
	sender.drain(101)
	room.tryPickupInteract(p1)
	for _, env := range sender.drain(101) {
		if env.GetPickupRejected() != nil {
			t.Fatalf("auto-magnet resources must never emit PickupRejected: %+v", env.GetPickupRejected())
		}
	}

	// 7. 同半径内同时存在“更近的被拒目标”与“稍远的合法目标”时，优先消费合法目标且绝不误发 PickupRejected
	p1.HP = p1.MaxHP
	p1.Energy = 40
	rejectedHP := &PickupEntity{EntityID: room.allocEntityID(), ConfigID: PickupConfigSmallHealth, Pos: p1.Pos}
	validEnergy := &PickupEntity{EntityID: room.allocEntityID(), ConfigID: PickupConfigSmallEnergy, Pos: Vec2{X: p1.Pos.X + 1.5, Y: p1.Pos.Y}}
	room.pickups = []*PickupEntity{rejectedHP, validEnergy}
	sender.drain(101)
	room.tryPickupInteract(p1)
	if p1.Energy != 100 || len(room.pickups) != 1 || room.pickups[0].EntityID != rejectedHP.EntityID {
		t.Fatalf("should consume farther valid target instead of rejecting: energy=%d pickups=%d", p1.Energy, len(room.pickups))
	}
	for _, env := range sender.drain(101) {
		if env.GetPickupRejected() != nil {
			t.Fatalf("must not emit PickupRejected when a valid target was consumed: %+v", env.GetPickupRejected())
		}
	}
}

func TestAutoMagnetAccelerationClampAndReset(t *testing.T) {
	sender := newFakeSender()
	room, _ := newRoomOnMap(roomConfig{
		roomID:             903,
		seed:               1003,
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
	p.Energy = 50

	orb := &PickupEntity{EntityID: room.allocEntityID(), ConfigID: PickupConfigEnergyOrb, Pos: Vec2{X: 13.4, Y: 10}}
	room.pickups = []*PickupEntity{orb}

	dt := float32(1.0 / 30.0)
	// Tick 1: 起步速度 = ResourceMagnetStartSpeed (4.0)
	room.stepPickups(dt)
	if !orb.Magnetizing || math.Abs(float64(orb.MagnetSpeed-ResourceMagnetStartSpeed)) > 1e-4 {
		t.Fatalf("tick1 magnet state wrong: mag=%v speed=%v want=%v", orb.Magnetizing, orb.MagnetSpeed, ResourceMagnetStartSpeed)
	}
	if orb.toProto().State != knight.EntityAnimState_ANIM_MOVING {
		t.Fatalf("magnetizing pickup state = %v, want ANIM_MOVING", orb.toProto().State)
	}

	// Tick 2: 速度增加 ResourceMagnetAccel * dt
	room.stepPickups(dt)
	wantSpeed2 := ResourceMagnetStartSpeed + ResourceMagnetAccel*dt
	if math.Abs(float64(orb.MagnetSpeed-wantSpeed2)) > 1e-3 {
		t.Fatalf("tick2 magnet speed = %v, want %v", orb.MagnetSpeed, wantSpeed2)
	}

	// 推进若干 tick 验证速度钳制不超过 ResourceMagnetSpeed（同时让玩家保持在吸附圈内但未撞到收集半径）
	for i := 0; i < 12; i++ {
		p.Pos.X = orb.Pos.X - 3.0
		room.stepPickups(dt)
	}
	if math.Abs(float64(orb.MagnetSpeed-ResourceMagnetSpeed)) > 1e-3 {
		t.Fatalf("magnet speed did not clamp at max %v: got %v", ResourceMagnetSpeed, orb.MagnetSpeed)
	}

	// 玩家满蓝后能量球失去合法目标 → 重置 Magnetizing=false, MagnetSpeed=0, State=ANIM_IDLE
	p.Energy = p.MaxEnergy
	room.stepPickups(dt)
	if orb.Magnetizing || orb.MagnetSpeed != 0 || orb.toProto().State != knight.EntityAnimState_ANIM_IDLE {
		t.Fatalf("expected magnet reset when no valid player: mag=%v speed=%v state=%v",
			orb.Magnetizing, orb.MagnetSpeed, orb.toProto().State)
	}
}

func TestDropMatrixSupplyRoomsShopAndOreShatterNoCores(t *testing.T) {
	// 1. 宝箱房 Map 6 & Map 7 道具校验：中心仅放置 1 个武器宝箱(32)
	m6, ok := GetMap(6)
	if !ok || len(m6.PickupSpawns) != 1 ||
		m6.PickupSpawns[0].ConfigID != PickupConfigWeaponChest ||
		m6.PickupSpawns[0].Pos != (Vec2{X: m6.Width / 2, Y: m6.Height / 2}) {
		t.Fatalf("unexpected Map 6 supply pickups: %+v", m6.PickupSpawns)
	}
	m7, ok := GetMap(7)
	if !ok || len(m7.PickupSpawns) != 1 ||
		m7.PickupSpawns[0].ConfigID != PickupConfigWeaponChest ||
		m7.PickupSpawns[0].Pos != (Vec2{X: m7.Width / 2, Y: m7.Height / 2}) {
		t.Fatalf("unexpected Map 7 supply pickups: %+v", m7.PickupSpawns)
	}

	sender := newFakeSender()
	room, _ := newRoomOnMap(roomConfig{
		roomID:             904,
		seed:               424242,
		playerUIDs:         []uint64{101},
		loadedTimeoutTicks: 90,
		snapshotEveryTicks: 30,
		moveSpeed:          DefaultMoveSpeed,
		playerRadius:       DefaultPlayerRadius,
		playerHP:           DefaultPlayerHP,
		uidSender:          sender,
	}, 2)
	room.handleRoomLoaded(101, 2)
	p := room.byUID[101]
	p.Pos = Vec2{X: 3, Y: 3}
	g := Global()

	// 2. 普通怪掉落统计：30% 掉 [1,2] 能量球、20% 掉 1 小金币；绝不直掉药水/武器；双未命中时不广播空 EntitySpawn
	var normalZero, normalGoldHits, normalOrbHits int
	var seenOrb1, seenOrb2 bool
	const normalTrials = 500
	for i := 0; i < normalTrials; i++ {
		room.pickups = nil
		sender.drain(101)
		e := room.spawnEnemy(EnemySpawnSpec{Pos: Vec2{X: 15, Y: 10}, ConfigID: EnemyConfigMelee})
		sender.drain(101)
		room.damageEnemy(p.EntityID, p.UID, e, e.HP, e.Pos)
		var sg, orbs int
		for _, pk := range room.pickups {
			switch pk.ConfigID {
			case PickupConfigSmallGold:
				sg++
			case PickupConfigEnergyOrb:
				orbs++
			default:
				t.Fatalf("normal enemy dropped unexpected item config_id=%d", pk.ConfigID)
			}
		}
		if sg > 1 || (orbs != 0 && (orbs < g.NormalEnemyEnergyOrbMin || orbs > g.NormalEnemyEnergyOrbMax)) {
			t.Fatalf("normal drop count invalid: sg=%d orbs=%d", sg, orbs)
		}
		var spawnMsgs int
		for _, env := range sender.drain(101) {
			if sp := env.GetEntitySpawn(); sp != nil {
				spawnMsgs++
				if len(sp.Entities) == 0 {
					t.Fatal("broadcasted empty EntitySpawn on normal enemy death")
				}
			}
		}
		if len(room.pickups) == 0 {
			normalZero++
			if spawnMsgs != 0 {
				t.Fatalf("expected 0 EntitySpawn when normal enemy dropped nothing, got %d", spawnMsgs)
			}
		} else if spawnMsgs != 1 {
			t.Fatalf("expected 1 EntitySpawn when normal enemy dropped %d items, got %d", len(room.pickups), spawnMsgs)
		}
		if sg == 1 {
			normalGoldHits++
		}
		if orbs > 0 {
			normalOrbHits++
		}
		if orbs == 1 {
			seenOrb1 = true
		}
		if orbs == 2 {
			seenOrb2 = true
		}
	}
	if normalZero == 0 || !seenOrb1 || !seenOrb2 ||
		normalOrbHits < 90 || normalOrbHits > 220 ||
		normalGoldHits < 55 || normalGoldHits > 160 {
		t.Fatalf("normal drop distribution out of bounds (N=%d): zero=%d orbHits=%d goldHits=%d orb1=%v orb2=%v",
			normalTrials, normalZero, normalOrbHits, normalGoldHits, seenOrb1, seenOrb2)
	}

	// 3. 精英怪掉落统计：60% 掉 [1,2] 能量球、50% 掉 1 大金币；绝不直掉药水/武器
	var eliteZero, eliteGoldHits, eliteOrbHits int
	var seenEOrb1, seenEOrb2 bool
	const eliteTrials = 500
	for i := 0; i < eliteTrials; i++ {
		room.pickups = nil
		sender.drain(101)
		e := room.spawnEnemy(EnemySpawnSpec{Pos: Vec2{X: 15, Y: 10}, ConfigID: EnemyConfigElite, IsElite: true})
		sender.drain(101)
		room.damageEnemy(p.EntityID, p.UID, e, e.HP, e.Pos)
		var lg, orbs int
		for _, pk := range room.pickups {
			switch pk.ConfigID {
			case PickupConfigLargeGold:
				lg++
			case PickupConfigEnergyOrb:
				orbs++
			default:
				t.Fatalf("elite enemy dropped unexpected item config_id=%d", pk.ConfigID)
			}
		}
		if lg > 1 || (orbs != 0 && (orbs < g.EliteEnemyEnergyOrbMin || orbs > g.EliteEnemyEnergyOrbMax)) {
			t.Fatalf("elite drop count invalid: lg=%d orbs=%d", lg, orbs)
		}
		var spawnMsgs int
		for _, env := range sender.drain(101) {
			if sp := env.GetEntitySpawn(); sp != nil {
				spawnMsgs++
				if len(sp.Entities) == 0 {
					t.Fatal("broadcasted empty EntitySpawn on elite enemy death")
				}
			}
		}
		if len(room.pickups) == 0 {
			eliteZero++
			if spawnMsgs != 0 {
				t.Fatalf("expected 0 EntitySpawn when elite enemy dropped nothing, got %d", spawnMsgs)
			}
		} else if spawnMsgs != 1 {
			t.Fatalf("expected 1 EntitySpawn when elite enemy dropped %d items, got %d", len(room.pickups), spawnMsgs)
		}
		if lg == 1 {
			eliteGoldHits++
		}
		if orbs > 0 {
			eliteOrbHits++
		}
		if orbs == 1 {
			seenEOrb1 = true
		}
		if orbs == 2 {
			seenEOrb2 = true
		}
	}
	if eliteZero == 0 || !seenEOrb1 || !seenEOrb2 ||
		eliteOrbHits < 230 || eliteOrbHits > 370 ||
		eliteGoldHits < 180 || eliteGoldHits > 320 {
		t.Fatalf("elite drop distribution out of bounds (N=%d): zero=%d orbHits=%d goldHits=%d orb1=%v orb2=%v",
			eliteTrials, eliteZero, eliteOrbHits, eliteGoldHits, seenEOrb1, seenEOrb2)
	}

	// 4. Boss 掉落统计：2 大金币 + 3 能量球 + 1 瓶大药水/复原药水 + 1 武器箱
	var seenBossRestore, seenBossLargeHP, seenBossLargeEN bool
	for i := 0; i < 120; i++ {
		room.pickups = nil
		boss := room.spawnEnemy(EnemySpawnSpec{Pos: Vec2{X: 20, Y: 10}, ConfigID: BossConfigLord, IsBoss: true})
		room.damageEnemy(p.EntityID, p.UID, boss, boss.HP, boss.Pos)
		var lg, orbs, potions, weapons int
		for _, pk := range room.pickups {
			switch pk.ConfigID {
			case PickupConfigLargeGold:
				lg++
			case PickupConfigEnergyOrb:
				orbs++
			case PickupConfigRestorePotion:
				seenBossRestore = true
				potions++
			case PickupConfigLargeHealth:
				seenBossLargeHP = true
				potions++
			case PickupConfigLargeEnergy:
				seenBossLargeEN = true
				potions++
			default:
				if pk.ConfigID > PickupConfigWeaponBase && IsValidWeaponID(pk.ConfigID-PickupConfigWeaponBase) {
					weapons++
				} else {
					t.Fatalf("boss dropped unexpected item config_id=%d", pk.ConfigID)
				}
			}
		}
		if lg != g.BossLargeGoldCount || orbs != g.BossEnergyOrbCount || potions != 1 || weapons != 1 {
			t.Fatalf("boss drop count invalid: lg=%d orbs=%d potions=%d weapons=%d", lg, orbs, potions, weapons)
		}
	}
	if !seenBossRestore || !seenBossLargeHP || !seenBossLargeEN {
		t.Fatalf("boss potion distribution incomplete: restore=%v largeHP=%v largeEN=%v",
			seenBossRestore, seenBossLargeHP, seenBossLargeEN)
	}

	// 5. 地牢商店多轮刷新：槽位 1∈{1..4}，槽位 2 为复原药水(5)或互补药水池，绝不刷已删除的核心道具
	var seenShopRestore bool
	savedMap := room.mapDef
	room.mapDef, _ = GetMap(ShopMapID) // 展台坐标来自商店房布局 shop_stands
	defer func() { room.mapDef = savedMap }()
	for seedIdx := uint32(1); seedIdx <= 200; seedIdx++ {
		stands := room.generateShopStands(1, 3, seedIdx)
		if len(stands) != 3 {
			t.Fatalf("expected 3 stands, got %d", len(stands))
		}
		s0, s1, s2 := stands[0].ItemConfigID, stands[1].ItemConfigID, stands[2].ItemConfigID
		isHealth := func(id uint32) bool { return id == PickupConfigSmallHealth || id == PickupConfigLargeHealth }
		isEnergy := func(id uint32) bool { return id == PickupConfigSmallEnergy || id == PickupConfigLargeEnergy }
		if !isHealth(s0) && !isEnergy(s0) {
			t.Fatalf("shop slot 0 invalid item=%d", s0)
		}
		if s1 == PickupConfigRestorePotion {
			seenShopRestore = true
		} else if isHealth(s0) && !isEnergy(s1) {
			t.Fatalf("shop slot 1 should complement health slot 0 (%d), got %d", s0, s1)
		} else if isEnergy(s0) && !isHealth(s1) {
			t.Fatalf("shop slot 1 should complement energy slot 0 (%d), got %d", s0, s1)
		}
		if s2 <= PickupConfigWeaponBase || !IsValidWeaponID(s2-PickupConfigWeaponBase) {
			t.Fatalf("shop slot 2 invalid weapon=%d", s2)
		}
	}
	if !seenShopRestore {
		t.Fatal("expected RestorePotion(5) to appear in shop slot 1 across 200 seeds")
	}

	// 6. 金币矿一击秒杀时：分段掉落为小金币(11)，击碎爆出为大金币(12)
	room.pickups = nil
	oreCfg := mustDestructible(DestructibleConfigGoldOre)
	ore := &DestructibleEntity{
		EntityID: room.allocEntityID(),
		ConfigID: oreCfg.ID,
		Pos:      Vec2{X: 15, Y: 10},
		Radius:   oreCfg.ColliderRadius,
		HP:       oreCfg.MaxHP,
		MaxHP:    oreCfg.MaxHP,
		Alive:    true,
	}
	room.damageDestructible(p.EntityID, ore, 500, ore.Pos)
	var oreSmallGold, oreLargeGold int
	for _, pk := range room.pickups {
		switch pk.ConfigID {
		case PickupConfigSmallGold:
			oreSmallGold++
		case PickupConfigLargeGold:
			oreLargeGold++
		default:
			t.Fatalf("gold ore dropped unexpected item config_id=%d", pk.ConfigID)
		}
	}
	if oreSmallGold < 3 || oreLargeGold < oreCfg.ShatterDropMin || oreLargeGold > oreCfg.ShatterDropMax {
		t.Fatalf("gold ore one-shot drops unexpected: smallGold=%d largeGold=%d total=%d",
			oreSmallGold, oreLargeGold, ore.DroppedCount)
	}
}

func TestSameTickDualGroundPotionContest(t *testing.T) {
	cases := []struct {
		name           string
		configID       uint32
		initHP         int32
		initEnergy     int32
		wantHP         int32
		wantEnergy     int32
		wantHealed     int32
		wantRestoredEn int32
	}{
		{
			name:           "restore_potion",
			configID:       PickupConfigRestorePotion,
			initHP:         50,
			initEnergy:     60,
			wantHP:         90,
			wantEnergy:     140,
			wantHealed:     40,
			wantRestoredEn: 80,
		},
		{
			name:           "small_health_potion",
			configID:       PickupConfigSmallHealth,
			initHP:         50,
			initEnergy:     60,
			wantHP:         80,
			wantEnergy:     60,
			wantHealed:     30,
			wantRestoredEn: 0,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			sender := newFakeSender()
			room, _ := newRoomOnMap(roomConfig{
				roomID:             905,
				seed:               1005,
				playerUIDs:         []uint64{101, 102},
				playerLoadouts: []event.PlayerLoadout{
					{UID: 101, CharacterID: CharacterConfigKnight, WeaponID: WeaponConfigRifle, CharacterLevel: 1},
					{UID: 102, CharacterID: CharacterConfigKnight, WeaponID: WeaponConfigRifle, CharacterLevel: 1},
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
			pos := Vec2{X: 12, Y: 10}
			p1.Pos, p2.Pos = pos, pos
			p1.HP, p2.HP = tc.initHP, tc.initHP
			p1.Energy, p2.Energy = tc.initEnergy, tc.initEnergy

			potionID := room.allocEntityID()
			room.pickups = []*PickupEntity{{EntityID: potionID, ConfigID: tc.configID, Pos: pos}}
			sender.drain(101)
			sender.drain(102)

			room.enqueueInputBatch(101, &knight.InputBatch{
				FirstSeq: 1,
				Inputs:   []*knight.InputCmd{{Seq: 1, Buttons: uint32(knight.InputButtons_BTN_INTERACT)}},
			})
			room.enqueueInputBatch(102, &knight.InputBatch{
				FirstSeq: 1,
				Inputs:   []*knight.InputCmd{{Seq: 1, Buttons: uint32(knight.InputButtons_BTN_INTERACT)}},
			})
			room.Tick(time.Second / 30)

			if len(room.pickups) != 0 {
				t.Fatalf("expected potion consumed, remaining pickups=%d", len(room.pickups))
			}

			winners := 0
			var winnerUID uint64
			for _, p := range []*PlayerEntity{p1, p2} {
				if p.HP == tc.wantHP && p.Energy == tc.wantEnergy {
					winners++
					winnerUID = p.UID
				} else if p.HP != tc.initHP || p.Energy != tc.initEnergy {
					t.Fatalf("non-winning player uid=%d state mutated unexpectedly: hp=%d energy=%d", p.UID, p.HP, p.Energy)
				}
			}
			if winners != 1 {
				t.Fatalf("expected exactly 1 winner, got %d (p1=%d/%d, p2=%d/%d)", winners, p1.HP, p1.Energy, p2.HP, p2.Energy)
			}

			for _, uid := range []uint64{101, 102} {
				pickedCount := 0
				despawnCount := 0
				for _, env := range sender.drain(uid) {
					if pr := env.GetPickupRejected(); pr != nil {
						t.Fatalf("uid=%d must not receive PickupRejected on contested ground potion: %+v", uid, pr)
					}
					if ip := env.GetItemPicked(); ip != nil && ip.ItemEntityId == potionID {
						pickedCount++
						if ip.Uid != winnerUID || ip.HealedHp != tc.wantHealed || ip.RestoredEnergy != tc.wantRestoredEn {
							t.Fatalf("uid=%d received unexpected ItemPicked: %+v", uid, ip)
						}
					}
					if ed := env.GetEntityDespawn(); ed != nil && ed.Reason == knight.DespawnReason_DESPAWN_CONSUMED {
						for _, id := range ed.EntityIds {
							if id == potionID {
								despawnCount++
							}
						}
					}
				}
				if pickedCount != 1 || despawnCount != 1 {
					t.Fatalf("uid=%d expected exactly 1 ItemPicked and 1 DESPAWN_CONSUMED, got picked=%d despawn=%d", uid, pickedCount, despawnCount)
				}
			}
		})
	}
}

func TestMagnetizingPickupResetAndNoNilPollutionOnRoomBacktrack(t *testing.T) {
	sender := newFakeSender()
	room, _ := newRoom(roomConfig{
		roomID:             906,
		seed:               1006,
		totalMinorStages:   3,
		playerUIDs:         []uint64{101},
		loadedTimeoutTicks: 90,
		snapshotEveryTicks: 30,
		moveSpeed:          DefaultMoveSpeed,
		playerRadius:       DefaultPlayerRadius,
		playerHP:           DefaultPlayerHP,
		uidSender:          sender,
	})
	room.floor = GenerateFloorGraph(1006, 1, 1, 3)

	originNode := room.floor.CurrentNode()
	var exitDir uint32
	var neighborNodeID uint32
	for _, dir := range AllDoorDirs {
		if nb, ok := originNode.Neighbors[dir]; ok {
			exitDir = dir
			neighborNodeID = nb
			break
		}
	}
	if neighborNodeID == 0 {
		t.Fatal("start node must have at least one neighbor")
	}

	room.handleRoomLoadedWithSeq(101, originNode.MapID, room.transitionSeq)
	p := room.byUID[101]
	p.Pos = Vec2{X: 10, Y: 10}
	p.Energy = 40

	orb := &PickupEntity{EntityID: room.allocEntityID(), ConfigID: PickupConfigEnergyOrb, Pos: Vec2{X: 13.0, Y: 10}}
	gold := &PickupEntity{EntityID: room.allocEntityID(), ConfigID: PickupConfigSmallGold, Pos: Vec2{X: 18.0, Y: 10}}
	room.pickups = []*PickupEntity{orb, gold}

	dt := float32(1.0 / 30.0)
	room.stepPickups(dt)
	room.stepPickups(dt)
	if !orb.Magnetizing || orb.MagnetSpeed <= 0 || orb.toProto().State != knight.EntityAnimState_ANIM_MOVING {
		t.Fatalf("expected orb to be actively magnetizing before room transition: mag=%v speed=%v state=%v",
			orb.Magnetizing, orb.MagnetSpeed, orb.toProto().State)
	}

	// 1. 吸附飞行中切房：保存节点时必须复位 Magnetizing/MagnetSpeed，且无 nil 元素
	room.transitionToGridNode(neighborNodeID, exitDir)
	room.handleRoomLoadedWithSeq(101, room.mapDef.ID, room.transitionSeq)
	if len(originNode.Pickups) != 2 {
		t.Fatalf("expected 2 saved pickups on originNode, got %d", len(originNode.Pickups))
	}
	for i, pk := range originNode.Pickups {
		if pk == nil {
			t.Fatalf("originNode.Pickups[%d] is nil after save", i)
		}
		if pk.Magnetizing || pk.MagnetSpeed != 0 {
			t.Fatalf("saved pickup[%d] magnet state not reset: mag=%v speed=%v", i, pk.Magnetizing, pk.MagnetSpeed)
		}
	}

	// 2. 回溯回原房：恢复后节点切片已清空所有权，且能量球广播状态为 ANIM_IDLE、MagnetSpeed == 0
	sender.drain(101)
	room.transitionToGridNode(originNode.NodeID, OppositeDoor(exitDir))
	room.handleRoomLoadedWithSeq(101, room.mapDef.ID, room.transitionSeq)

	if originNode.Pickups != nil {
		t.Fatalf("originNode.Pickups must be cleared on restore to avoid slice aliasing, got len=%d", len(originNode.Pickups))
	}
	if len(room.pickups) != 2 {
		t.Fatalf("expected 2 restored pickups, got %d", len(room.pickups))
	}
	var restoredOrb *PickupEntity
	for _, pk := range room.pickups {
		if pk.EntityID == orb.EntityID {
			restoredOrb = pk
		}
	}
	if restoredOrb == nil || restoredOrb.Magnetizing || restoredOrb.MagnetSpeed != 0 ||
		restoredOrb.toProto().State != knight.EntityAnimState_ANIM_IDLE {
		t.Fatalf("restored orb state invalid: %+v", restoredOrb)
	}
	var sawIdleSpawn bool
	for _, env := range sender.drain(101) {
		if es := env.GetEntitySpawn(); es != nil {
			for _, ent := range es.Entities {
				if ent.EntityId == orb.EntityID {
					if ent.State != knight.EntityAnimState_ANIM_IDLE {
						t.Fatalf("EntitySpawn for restored orb state = %v, want ANIM_IDLE", ent.State)
					}
					sawIdleSpawn = true
				}
			}
		}
	}
	if !sawIdleSpawn {
		t.Fatal("expected EntitySpawn with ANIM_IDLE for restored orb on backtrack")
	}

	// 3. 在原房消费其中 1 个资源（触发 clear 写尾部 nil），再切房保存，断言 originNode.Pickups 绝无 nil 尾部元素
	p.Pos = restoredOrb.Pos
	room.stepPickups(dt)
	if len(room.pickups) != 1 {
		t.Fatalf("expected 1 remaining pickup after consuming orb, got %d", len(room.pickups))
	}
	room.transitionToGridNode(neighborNodeID, exitDir)
	if len(originNode.Pickups) != 1 || originNode.Pickups[0] == nil || originNode.Pickups[0].EntityID != gold.EntityID {
		t.Fatalf("originNode.Pickups corrupted after consume + save: %+v", originNode.Pickups)
	}
}

func TestShopStandOverlapPreventsCrossPurchase(t *testing.T) {
	sender := newFakeSender()
	room, _ := newRoomOnMap(roomConfig{
		roomID:             907,
		seed:               1007,
		playerUIDs:         []uint64{101, 102},
		loadedTimeoutTicks: 90,
		snapshotEveryTicks: 30,
		moveSpeed:          DefaultMoveSpeed,
		playerRadius:       DefaultPlayerRadius,
		playerHP:           DefaultPlayerHP,
		uidSender:          sender,
	}, 10)
	room.handleRoomLoaded(101, 10)
	room.handleRoomLoaded(102, 10)
	p1 := room.byUID[101]

	// 展台 A (X=11.0) 与展台 B (X=15.0) 间距 4.0u，玩家站于 X=12.9：
	// 距 A = 1.9u（更近，客户端气泡指向 A），距 B = 2.1u（同样 <= PickupInteractRadius=2.2u）
	standA := &ShopStandEntity{
		EntityID:     room.allocEntityID(),
		SlotIndex:    0,
		ItemConfigID: PickupConfigLargeHealth,
		Price:        35,
		Pos:          Vec2{X: 11.0, Y: 10.0},
	}
	standB := &ShopStandEntity{
		EntityID:     room.allocEntityID(),
		SlotIndex:    1,
		ItemConfigID: PickupConfigSmallEnergy,
		Price:        15,
		Pos:          Vec2{X: 15.0, Y: 10.0},
	}
	room.pickups = nil
	room.shopStands = []*ShopStandEntity{standA, standB}
	p1.Pos = Vec2{X: 12.9, Y: 10.0}

	assertRejectedAWithoutBuyingB := func(caseName string, wantReason knight.PickupRejectReason, wantGold uint32, wantEnergy int32) {
		t.Helper()
		sender.drain(101)
		sender.drain(102)
		room.tryPickupInteract(p1)

		var gotRej *knight.PickupRejected
		for _, env := range sender.drain(101) {
			if ip := env.GetItemPicked(); ip != nil {
				t.Fatalf("%s: must not cross-purchase stand B: got ItemPicked %+v", caseName, ip)
			}
			if pr := env.GetPickupRejected(); pr != nil {
				gotRej = pr
			}
		}
		if gotRej == nil || gotRej.TargetEntityId != standA.EntityID ||
			gotRej.ItemConfigId != standA.ItemConfigID || gotRej.Reason != wantReason {
			t.Fatalf("%s: expected PickupRejected for stand A (%d,%d,%v), got %+v",
				caseName, standA.EntityID, standA.ItemConfigID, wantReason, gotRej)
		}
		for _, env := range sender.drain(102) {
			if env.GetPickupRejected() != nil {
				t.Fatalf("%s: PickupRejected must be unicast only", caseName)
			}
		}
		if standB.Sold || len(room.shopStands) != 2 || p1.Gold != wantGold || p1.Energy != wantEnergy {
			t.Fatalf("%s: stand B was mutated or gold spent: soldB=%v stands=%d gold=%d energy=%d",
				caseName, standB.Sold, len(room.shopStands), p1.Gold, p1.Energy)
		}
	}

	// 1. A 金币不足（20 < 35），B 可买（20 >= 15 且缺蓝）：必须拒 A 且绝不误购 B
	p1.Gold = 20
	p1.HP = 50
	p1.Energy = 50
	assertRejectedAWithoutBuyingB("insufficient_gold_on_nearer_stand",
		knight.PickupRejectReason_PICKUP_REJECT_INSUFFICIENT_GOLD, 20, 50)

	// 2. A 满血被拒（HP==MaxHP），B 金币充足且缺蓝：同样必须拒 A 且绝不误购 B
	p1.Gold = 100
	p1.HP = p1.MaxHP
	p1.Energy = 50
	assertRejectedAWithoutBuyingB("hp_full_on_nearer_stand",
		knight.PickupRejectReason_PICKUP_REJECT_HP_FULL, 100, 50)

	// 3. 若玩家脚下存在比展台 A 更近的合法地面免费道具（0.6u < 1.9u），仍优先免费消费地面道具且不扣金币
	freeEnergy := &PickupEntity{
		EntityID: room.allocEntityID(),
		ConfigID: PickupConfigSmallEnergy,
		Pos:      Vec2{X: 13.5, Y: 10.0},
	}
	room.pickups = []*PickupEntity{freeEnergy}
	sender.drain(101)
	room.tryPickupInteract(p1)
	if p1.Gold != 100 || p1.Energy != 110 || len(room.pickups) != 0 || len(room.shopStands) != 2 {
		t.Fatalf("closer valid ground pickup should be consumed without spending gold: gold=%d energy=%d pickups=%d stands=%d",
			p1.Gold, p1.Energy, len(room.pickups), len(room.shopStands))
	}
	for _, env := range sender.drain(101) {
		if env.GetPickupRejected() != nil {
			t.Fatalf("unexpected PickupRejected after consuming closer ground pickup: %+v", env.GetPickupRejected())
		}
	}
}

func TestParseDestructibleTableBoundsAndDamageTotalDropMaxClamp(t *testing.T) {
	validRow := DestructibleConfig{
		ID:                   299,
		CodeName:             "TestOre",
		DisplayName:          "测试矿簇",
		MaxHP:                80,
		ColliderRadius:       0.65,
		DropItemID:           PickupConfigSmallGold,
		ShatterDropItemID:    PickupConfigLargeGold,
		HitDropThresholds:    3,
		HitDropMin:           1,
		HitDropMax:           2,
		ShatterDropMin:       1,
		ShatterDropMax:       2,
		TotalDropMin:         4,
		TotalDropMax:         8,
		HitScatterRadius:     0.85,
		ShatterScatterRadius: 1.15,
	}
	if raw, err := json.Marshal([]DestructibleConfig{validRow}); err != nil {
		t.Fatalf("marshal validRow: %v", err)
	} else if _, _, err := parseDestructibleTable(raw); err != nil {
		t.Fatalf("parseDestructibleTable rejected valid row: %v", err)
	}

	invalidCases := []struct {
		name   string
		mutate func(*DestructibleConfig)
	}{
		{"neg_thresholds", func(c *DestructibleConfig) { c.HitDropThresholds = -1 }},
		{"neg_hit_min", func(c *DestructibleConfig) { c.HitDropMin = -1 }},
		{"hit_min_gt_max", func(c *DestructibleConfig) { c.HitDropMin = 3; c.HitDropMax = 2 }},
		{"neg_shatter_min", func(c *DestructibleConfig) { c.ShatterDropMin = -1 }},
		{"shatter_min_gt_max", func(c *DestructibleConfig) { c.ShatterDropMin = 3; c.ShatterDropMax = 2 }},
		{"neg_total_min", func(c *DestructibleConfig) { c.TotalDropMin = -1 }},
		{"total_min_gt_max", func(c *DestructibleConfig) { c.TotalDropMin = 9; c.TotalDropMax = 8 }},
		{"shatter_min_gt_total_max", func(c *DestructibleConfig) { c.ShatterDropMin = 5; c.ShatterDropMax = 5; c.TotalDropMax = 4 }},
		{"neg_hit_scatter", func(c *DestructibleConfig) { c.HitScatterRadius = -0.1 }},
		{"neg_shatter_scatter", func(c *DestructibleConfig) { c.ShatterScatterRadius = -0.5 }},
	}
	for _, tc := range invalidCases {
		t.Run(tc.name, func(t *testing.T) {
			row := validRow
			tc.mutate(&row)
			raw, err := json.Marshal([]DestructibleConfig{row})
			if err != nil {
				t.Fatalf("marshal %s: %v", tc.name, err)
			}
			if _, _, err := parseDestructibleTable(raw); err == nil {
				t.Fatalf("parseDestructibleTable(%s) unexpectedly succeeded for %+v", tc.name, row)
			}
		})
	}

	// 验证 damageDestructible 破碎掉落绝不突破 TotalDropMax 且绝不为负
	sender := newFakeSender()
	room, _ := newRoomOnMap(roomConfig{
		roomID:             908,
		seed:               1008,
		playerUIDs:         []uint64{101},
		loadedTimeoutTicks: 90,
		snapshotEveryTicks: 30,
		moveSpeed:          DefaultMoveSpeed,
		playerRadius:       DefaultPlayerRadius,
		playerHP:           DefaultPlayerHP,
		uidSender:          sender,
	}, 11)
	room.handleRoomLoaded(101, 11)
	p := room.byUID[101]
	goldCfg := mustDestructible(DestructibleConfigGoldOre)

	// 边界 1：已达 TotalDropMax (8) 后击碎 → 破碎掉落必须钳制为 0，绝不突破 8
	room.pickups = nil
	oreAtMax := &DestructibleEntity{
		EntityID:       room.allocEntityID(),
		ConfigID:       goldCfg.ID,
		Pos:            Vec2{X: 15, Y: 10},
		Radius:         goldCfg.ColliderRadius,
		HP:             10,
		MaxHP:          goldCfg.MaxHP,
		Alive:          true,
		TriggeredSteps: goldCfg.HitDropThresholds,
		DroppedCount:   goldCfg.TotalDropMax,
	}
	room.damageDestructible(p.EntityID, oreAtMax, 50, oreAtMax.Pos)
	if oreAtMax.DroppedCount != goldCfg.TotalDropMax || len(room.pickups) != 0 {
		t.Fatalf("ore at TotalDropMax must not drop more: dropped=%d pickups=%d max=%d",
			oreAtMax.DroppedCount, len(room.pickups), goldCfg.TotalDropMax)
	}

	// 边界 2：仅剩 1 枚配额（TotalDropMax-1）时击碎 → 至多爆 1 枚，绝不超过 TotalDropMax
	room.pickups = nil
	oreNearMax := &DestructibleEntity{
		EntityID:       room.allocEntityID(),
		ConfigID:       goldCfg.ID,
		Pos:            Vec2{X: 15, Y: 10},
		Radius:         goldCfg.ColliderRadius,
		HP:             10,
		MaxHP:          goldCfg.MaxHP,
		Alive:          true,
		TriggeredSteps: goldCfg.HitDropThresholds,
		DroppedCount:   goldCfg.TotalDropMax - 1,
	}
	room.damageDestructible(p.EntityID, oreNearMax, 50, oreNearMax.Pos)
	if oreNearMax.DroppedCount > goldCfg.TotalDropMax || len(room.pickups) != 1 {
		t.Fatalf("ore near TotalDropMax exceeded cap: dropped=%d pickups=%d max=%d",
			oreNearMax.DroppedCount, len(room.pickups), goldCfg.TotalDropMax)
	}

	// 边界 3：防御性校验（即使 DroppedCount > TotalDropMax）也不产生负掉落或修改计数为更小值
	room.pickups = nil
	oreOverMax := &DestructibleEntity{
		EntityID:       room.allocEntityID(),
		ConfigID:       goldCfg.ID,
		Pos:            Vec2{X: 15, Y: 10},
		Radius:         goldCfg.ColliderRadius,
		HP:             10,
		MaxHP:          goldCfg.MaxHP,
		Alive:          true,
		TriggeredSteps: goldCfg.HitDropThresholds,
		DroppedCount:   goldCfg.TotalDropMax + 2,
	}
	room.damageDestructible(p.EntityID, oreOverMax, 50, oreOverMax.Pos)
	if oreOverMax.DroppedCount != goldCfg.TotalDropMax+2 || len(room.pickups) != 0 {
		t.Fatalf("ore over TotalDropMax produced invalid drops: dropped=%d pickups=%d",
			oreOverMax.DroppedCount, len(room.pickups))
	}

	// 边界 4：100 轮分段击碎金币矿 & 能量矿，全量满足 TotalDropMin <= DroppedCount <= TotalDropMax
	for _, oreID := range []uint32{DestructibleConfigGoldOre, DestructibleConfigEnergyOre} {
		cfg := mustDestructible(oreID)
		for i := 0; i < 100; i++ {
			room.pickups = nil
			ore := &DestructibleEntity{
				EntityID: room.allocEntityID(),
				ConfigID: cfg.ID,
				Pos:      Vec2{X: 15, Y: 10},
				Radius:   cfg.ColliderRadius,
				HP:       cfg.MaxHP,
				MaxHP:    cfg.MaxHP,
				Alive:    true,
			}
			for ore.Alive {
				room.damageDestructible(p.EntityID, ore, 20, ore.Pos)
			}
			if ore.DroppedCount < cfg.TotalDropMin || ore.DroppedCount > cfg.TotalDropMax || len(room.pickups) != ore.DroppedCount {
				t.Fatalf("ore=%d iter=%d total drops out of [%d,%d]: dropped=%d pickups=%d",
					oreID, i, cfg.TotalDropMin, cfg.TotalDropMax, ore.DroppedCount, len(room.pickups))
			}
		}
	}
}
