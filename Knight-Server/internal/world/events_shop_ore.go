package world

import (
	"math"
	"math/rand/v2"

	knight "knight-server/protogen"
)

// 3.4 可破坏物/矿石识别 ID 常量（数值与价格全部源自 TbItemConfig / TbWeaponConfig / TbDestructibleConfig）。
const (
	DestructibleConfigGoldOre         uint32 = 201 // 金币矿
	DestructibleConfigEnergyOre       uint32 = 202 // 能量矿
	DestructibleConfigVoidCrystal     uint32 = 203 // 虚空能量水晶
	DestructibleConfigColossusBoulder uint32 = 204 // 巨像掩体巨石
)

// ShopStandEntity 地牢商店商品展台实体（ENTITY_SHOP_STAND）。
type ShopStandEntity struct {
	EntityID     uint32
	SlotIndex    int
	ItemConfigID uint32
	Price        uint32
	Pos          Vec2
	Sold         bool
}

func (s *ShopStandEntity) toProto() *knight.EntityState {
	return &knight.EntityState{
		EntityId:         s.EntityID,
		Type:             knight.EntityType_ENTITY_SHOP_STAND,
		PosX:             s.Pos.X,
		PosY:             s.Pos.Y,
		Facing:           0,
		State:            knight.EntityAnimState_ANIM_IDLE,
		Hp:               1,
		MaxHp:            1,
		ConfigId:         s.ItemConfigID,
		ShopPrice:        s.Price,
		ShopItemConfigId: s.ItemConfigID,
	}
}

// DestructibleEntity 可破坏场景实体（金币矿 201 / 能量矿 202，ENTITY_DESTRUCTIBLE）。
type DestructibleEntity struct {
	EntityID       uint32
	ConfigID       uint32
	Pos            Vec2
	Radius         float32
	HP             int32
	MaxHP          int32
	Alive          bool
	DamagedTimer   float32
	TriggeredSteps int // 已触发的分段血量阈值次数
	DroppedCount   int // 已喷出的资源总数
}

func (d *DestructibleEntity) toProto() *knight.EntityState {
	state := knight.EntityAnimState_ANIM_IDLE
	if !d.Alive {
		state = knight.EntityAnimState_ANIM_DEAD
	} else if d.DamagedTimer > 0 {
		state = knight.EntityAnimState_ANIM_DAMAGED
	}
	return &knight.EntityState{
		EntityId: d.EntityID,
		Type:     knight.EntityType_ENTITY_DESTRUCTIBLE,
		PosX:     d.Pos.X,
		PosY:     d.Pos.Y,
		Facing:   0,
		State:    state,
		Hp:       d.HP,
		MaxHp:    d.MaxHP,
		ConfigId: d.ConfigID,
	}
}

// ShopPriceForItem 从当前生效配置快照查询商品 config_id 对应的局内金币售价。
func ShopPriceForItem(itemConfigID uint32) uint32 {
	if defaultConfigRegistry != nil {
		if snap := defaultConfigRegistry.Current(); snap != nil {
			return snap.ShopPriceForItem(itemConfigID)
		}
	}
	if itemConfigID > PickupConfigWeaponBase {
		wID := itemConfigID - PickupConfigWeaponBase
		if w, ok := builtinWeapons[wID]; ok && w.ShopPrice > 0 {
			return w.ShopPrice
		}
	}
	if item, ok := itemConfigs[itemConfigID]; ok && item.ShopPrice > 0 {
		return item.ShopPrice
	}
	return mustItem(PickupConfigSmallHealth).ShopPrice
}

// generateShopStands 基于 (seed, majorStage, minorStage, nodeID) 确定性生成 3 个商店展台。
func (r *Room) generateShopStands(majorStage, minorStage, nodeID uint32) []*ShopStandEntity {
	s1, s2 := mixFloorSeed(r.seed^0x53484f50, majorStage, minorStage, nodeID)
	rng := rand.New(rand.NewPCG(s1, s2))

	slot1Pool := []uint32{
		PickupConfigSmallHealth,
		PickupConfigLargeHealth,
		PickupConfigSmallEnergy,
		PickupConfigLargeEnergy,
	}
	slot1Item := slot1Pool[rng.IntN(len(slot1Pool))]

	var slot2Item uint32
	if rng.Float64() < globalCfg.ShopRestorePotionChance {
		slot2Item = PickupConfigRestorePotion
	} else {
		var slot2Pool []uint32
		if slot1Item == PickupConfigSmallHealth || slot1Item == PickupConfigLargeHealth {
			slot2Pool = []uint32{PickupConfigSmallEnergy, PickupConfigLargeEnergy}
		} else {
			slot2Pool = []uint32{PickupConfigSmallHealth, PickupConfigLargeHealth}
		}
		slot2Item = slot2Pool[rng.IntN(len(slot2Pool))]
	}

	// 槽位 3：按 TbWeaponConfig.Rarity 优先挑选全队未持有的中高阶武器（保持商店确定性种子逻辑不变）。
	slot3Weapon := r.pickUnownedWeaponID(rng, true)
	slot3Item := PickupConfigWeaponBase + slot3Weapon

	items := []uint32{slot1Item, slot2Item, slot3Item}
	stands := make([]*ShopStandEntity, 0, len(items))
	placeR := globalCfg.PickupPlacementRadius
	for i, cfgID := range items {
		if i >= len(r.mapDef.ShopStands) {
			break
		}
		pos := r.mapDef.ShopStands[i]
		stands = append(stands, &ShopStandEntity{
			EntityID:     r.allocEntityID(),
			SlotIndex:    i,
			ItemConfigID: cfgID,
			Price:        r.shopPriceForItem(cfgID),
			Pos:          resolveCollisions(pos, placeR, r.geom),
		})
	}
	return stands
}

func (r *Room) heldWeaponSet() map[uint32]bool {
	held := make(map[uint32]bool, len(r.players)*2)
	for _, p := range r.players {
		if p.WeaponID != 0 {
			held[p.WeaponID] = true
		}
		if p.SecondaryWeaponID != 0 {
			held[p.SecondaryWeaponID] = true
		}
	}
	return held
}

// pickRandomUnownedWeaponID 按全队当前主/副槽过滤未持有武器并随机抽取；全持有时从 weaponOrder 兜底。
func (r *Room) pickRandomUnownedWeaponID(rng *rand.Rand) uint32 {
	return r.pickUnownedWeaponID(rng, false)
}

func (r *Room) pickUnownedWeaponID(rng *rand.Rand, preferHighTier bool) uint32 {
	wOrder := weaponOrder
	wMap := builtinWeapons
	if r != nil && r.cfgSnap != nil && len(r.cfgSnap.WeaponOrder) > 0 {
		wOrder = r.cfgSnap.WeaponOrder
		wMap = r.cfgSnap.Weapons
	}
	if len(wOrder) == 0 {
		return globalCfg.DefaultWeaponID
	}
	held := r.heldWeaponSet()
	var candidates []uint32
	if preferHighTier {
		var highTier, lowTier []uint32
		for _, wID := range wOrder {
			if wMap[wID].Rarity >= 3 {
				highTier = append(highTier, wID)
			} else {
				lowTier = append(lowTier, wID)
			}
		}
		for _, wID := range highTier {
			if !held[wID] {
				candidates = append(candidates, wID)
			}
		}
		if len(candidates) == 0 {
			for _, wID := range lowTier {
				if !held[wID] {
					candidates = append(candidates, wID)
				}
			}
		}
		if len(candidates) == 0 && len(highTier) > 0 {
			candidates = highTier
		}
	} else {
		for _, wID := range wOrder {
			if !held[wID] {
				candidates = append(candidates, wID)
			}
		}
	}
	if len(candidates) == 0 {
		candidates = wOrder
	}
	if rng == nil {
		return candidates[0]
	}
	return candidates[rng.IntN(len(candidates))]
}

// generateOreEntities 在矿石房（RoleOre）依据 TbDestructibleConfig 生成金币矿与能量矿。
func (r *Room) generateOreEntities() []*DestructibleEntity {
	ores := make([]*DestructibleEntity, 0, len(r.mapDef.OreSpawns))
	for _, spec := range r.mapDef.OreSpawns {
		cfg := mustDestructible(spec.ConfigID)
		ores = append(ores, &DestructibleEntity{
			EntityID: r.allocEntityID(),
			ConfigID: cfg.ID,
			Pos:      resolveCollisions(spec.Pos, cfg.ColliderRadius, r.geom),
			Radius:   cfg.ColliderRadius,
			HP:       cfg.MaxHP,
			MaxHP:    cfg.MaxHP,
			Alive:    true,
		})
	}
	return ores
}

// evaluateItemApply 校验玩家当前是否允许消费指定道具/商品 config_id，
// 拒绝时返回对应的防误拾轻提示原因（自动吸附资源或无效 ID 返回 PICKUP_REJECT_NONE）。
func evaluateItemApply(p *PlayerEntity, configID uint32) (bool, knight.PickupRejectReason) {
	return evaluateItemApplyWithSnap(p, configID, DefaultConfigRegistry().Current())
}

func evaluateItemApplyWithSnap(p *PlayerEntity, configID uint32, snap *GameConfigSnapshot) (bool, knight.PickupRejectReason) {
	if p == nil || !p.Alive || p.Downed || configID == 0 {
		return false, knight.PickupRejectReason_PICKUP_REJECT_NONE
	}
	if snap != nil {
		if snap.IsAutoMagnetPickup(configID) {
			return false, knight.PickupRejectReason_PICKUP_REJECT_NONE
		}
	} else if IsAutoMagnetPickup(configID) {
		return false, knight.PickupRejectReason_PICKUP_REJECT_NONE
	}
	if configID > PickupConfigWeaponBase {
		newWeaponID := configID - PickupConfigWeaponBase
		validWeapon := IsValidWeaponID(newWeaponID)
		if snap != nil {
			validWeapon = snap.HasWeapon(newWeaponID)
		}
		if !validWeapon {
			return false, knight.PickupRejectReason_PICKUP_REJECT_NONE
		}
		if newWeaponID == p.WeaponID || newWeaponID == p.SecondaryWeaponID {
			return false, knight.PickupRejectReason_PICKUP_REJECT_ALREADY_OWNED_WEAPON
		}
		return true, knight.PickupRejectReason_PICKUP_REJECT_NONE
	}
	var (
		item ItemConfig
		ok   bool
	)
	if snap != nil {
		item, ok = snap.ItemSpec(configID)
	} else {
		item, ok = itemConfigs[configID]
	}
	if !ok {
		return false, knight.PickupRejectReason_PICKUP_REJECT_NONE
	}
	var hasHealth, hasEnergy bool
	for _, ef := range item.Effects {
		switch ef.Type {
		case ItemEffectRestoreHealth:
			hasHealth = true
		case ItemEffectRestoreEnergy:
			hasEnergy = true
		case ItemEffectOpenRewardChest, ItemEffectOpenWeaponChest:
			return true, knight.PickupRejectReason_PICKUP_REJECT_NONE
		}
	}
	switch {
	case hasHealth && hasEnergy:
		if p.HP >= p.MaxHP && p.Energy >= p.MaxEnergy {
			return false, knight.PickupRejectReason_PICKUP_REJECT_BOTH_FULL
		}
		return true, knight.PickupRejectReason_PICKUP_REJECT_NONE
	case hasHealth:
		if p.HP >= p.MaxHP {
			return false, knight.PickupRejectReason_PICKUP_REJECT_HP_FULL
		}
		return true, knight.PickupRejectReason_PICKUP_REJECT_NONE
	case hasEnergy:
		if p.Energy >= p.MaxEnergy {
			return false, knight.PickupRejectReason_PICKUP_REJECT_ENERGY_FULL
		}
		return true, knight.PickupRejectReason_PICKUP_REJECT_NONE
	default:
		return true, knight.PickupRejectReason_PICKUP_REJECT_NONE
	}
}

// canPlayerApplyItem 判断玩家当前是否允许消费指定道具/商品 config_id（含满血/满蓝防误扣校验）。
func canPlayerApplyItem(p *PlayerEntity, configID uint32) bool {
	ok, _ := evaluateItemApply(p, configID)
	return ok
}

// evaluateShopBuy 校验玩家是否可以购买指定商店展台，拒绝时返回原因。
func evaluateShopBuy(p *PlayerEntity, stand *ShopStandEntity) (bool, knight.PickupRejectReason) {
	return evaluateShopBuyWithSnap(p, stand, DefaultConfigRegistry().Current())
}

func evaluateShopBuyWithSnap(p *PlayerEntity, stand *ShopStandEntity, snap *GameConfigSnapshot) (bool, knight.PickupRejectReason) {
	if p == nil || !p.Alive || p.Downed || stand == nil || stand.Sold || stand.ItemConfigID == 0 {
		return false, knight.PickupRejectReason_PICKUP_REJECT_NONE
	}
	if p.Gold < stand.Price {
		return false, knight.PickupRejectReason_PICKUP_REJECT_INSUFFICIENT_GOLD
	}
	return evaluateItemApplyWithSnap(p, stand.ItemConfigID, snap)
}

// canPlayerBuyShopStand 校验玩家是否可以购买指定商店展台。
func canPlayerBuyShopStand(p *PlayerEntity, stand *ShopStandEntity) bool {
	ok, _ := evaluateShopBuy(p, stand)
	return ok
}

// applyItemEffect 依据当前生效配置快照权威生效道具/商品效果（5 种药水与双武器槽装备）。
func applyItemEffect(p *PlayerEntity, configID uint32) (healedHP, restoredEnergy int32, newWeaponID, droppedWeaponID uint32) {
	return applyItemEffectWithSnap(p, configID, DefaultConfigRegistry().Current())
}

func applyItemEffectWithSnap(p *PlayerEntity, configID uint32, snap *GameConfigSnapshot) (healedHP, restoredEnergy int32, newWeaponID, droppedWeaponID uint32) {
	if configID > PickupConfigWeaponBase {
		wID := configID - PickupConfigWeaponBase
		valid := IsValidWeaponID(wID)
		if snap != nil {
			valid = snap.HasWeapon(wID)
		}
		if valid {
			newWeaponID = wID
			if p.SecondaryWeaponID == 0 && newWeaponID != p.WeaponID {
				p.SecondaryWeaponID = p.WeaponID
				p.WeaponID = newWeaponID
			} else if newWeaponID == p.SecondaryWeaponID {
				p.WeaponID, p.SecondaryWeaponID = p.SecondaryWeaponID, p.WeaponID
			} else if newWeaponID != p.WeaponID {
				droppedWeaponID = p.WeaponID
				p.WeaponID = newWeaponID
			}
			p.BurstRemaining = 0
			p.BurstTimer = 0
			p.clearCharge()
			return 0, 0, newWeaponID, droppedWeaponID
		}
	}

	var (
		item ItemConfig
		ok   bool
	)
	if snap != nil {
		item, ok = snap.ItemSpec(configID)
	} else {
		item, ok = itemConfigs[configID]
	}
	if !ok {
		return 0, 0, 0, 0
	}
	potionMult := float64(1.0)
	if p.PassiveUnlocked && p.PassiveID == PassivePriestPotionMastery {
		potionMult = float64(passiveStatFixed(p.PassiveID, PassiveStatPotionMult, 1.0))
	}
	scalePotion := func(v int32) int32 {
		if potionMult == 1.0 || v <= 0 {
			return v
		}
		return int32(math.Round(float64(v) * potionMult))
	}
	for _, ef := range item.Effects {
		switch ef.Type {
		case ItemEffectRestoreHealth:
			healedHP += p.RestoreHP(scalePotion(ef.Value))
		case ItemEffectRestoreEnergy:
			restoredEnergy += p.RestoreEnergy(scalePotion(ef.Value))
		}
	}
	return healedHP, restoredEnergy, newWeaponID, droppedWeaponID
}

// tickDestructibles 推进矿石受击闪烁计时器。
func (r *Room) tickDestructibles(dtSec float32) {
	for _, d := range r.destructibles {
		if d.Alive {
			tickTimer(&d.DamagedTimer, dtSec)
		}
	}
}

// isPlayerDamageableDestructible 判断可破坏物是否可被玩家火力击伤（重甲巨像巨石掩体 204 免疫玩家火力，仅受敌方激光与敌弹消耗）。
func isPlayerDamageableDestructible(d *DestructibleEntity) bool {
	return d != nil && d.Alive && d.ConfigID != DestructibleConfigColossusBoulder
}

// damageDestructible 依据 TbDestructibleConfig 结算对矿石的伤害与分段/破碎掉落。
func (r *Room) damageDestructible(attackerID uint32, d *DestructibleEntity, rawDamage int32, hitPos Vec2) {
	r.damageDestructibleWithCrit(attackerID, d, rawDamage, hitPos, false)
}

func (r *Room) damageDestructibleWithCrit(attackerID uint32, d *DestructibleEntity, rawDamage int32, hitPos Vec2, isCrit bool) {
	if r.phase == phaseClosed || d == nil || !d.Alive || rawDamage <= 0 {
		return
	}
	cfg := mustDestructible(d.ConfigID)
	actual := rawDamage
	if actual > d.HP {
		actual = d.HP
	}
	d.HP -= actual
	d.DamagedTimer = globalCfg.EnemyHitFlashSec

	r.broadcastReliable(&knight.Envelope{Payload: &knight.Envelope_DamageEvent{
		DamageEvent: &knight.DamageEvent{
			AttackerId: attackerID,
			TargetId:   d.EntityID,
			PosX:       hitPos.X,
			PosY:       hitPos.Y,
			NewHp:      d.HP,
			Damage:     actual,
			IsCrit:     isCrit,
		},
	}})

	thresholds := cfg.HitDropThresholds
	if thresholds < 0 {
		thresholds = 0
	}
	denom := int32(thresholds + 1)

	var hitDropCount int
	lostHP := d.MaxHP - d.HP
	for d.TriggeredSteps < thresholds && lostHP*denom >= d.MaxHP*(int32(d.TriggeredSteps)+1) {
		d.TriggeredSteps++
		n := cfg.HitDropMin
		if span := cfg.HitDropMax - cfg.HitDropMin + 1; r.rng != nil && span > 1 {
			n += r.rng.IntN(span)
		}
		if maxRem := cfg.TotalDropMax - d.DroppedCount; n > maxRem {
			n = maxRem
		}
		if n < 0 {
			n = 0
		}
		hitDropCount += n
		d.DroppedCount += n
	}

	shattered := false
	var shatterDropCount int
	if d.HP <= 0 {
		d.HP = 0
		d.Alive = false
		shattered = true
		burst := cfg.ShatterDropMin
		if span := cfg.ShatterDropMax - cfg.ShatterDropMin + 1; r.rng != nil && span > 1 {
			burst += r.rng.IntN(span)
		}
		// 先应用 TotalDropMin / ShatterDropMin 保底，最后再受 TotalDropMax 与 >= 0 严格约束。
		if minRem := cfg.TotalDropMin - d.DroppedCount; burst < minRem {
			burst = minRem
		}
		if burst < cfg.ShatterDropMin {
			burst = cfg.ShatterDropMin
		}
		if maxRem := cfg.TotalDropMax - d.DroppedCount; burst > maxRem {
			burst = maxRem
		}
		if burst < 0 {
			burst = 0
		}
		shatterDropCount = burst
		d.DroppedCount += burst
	}

	if hitDropCount > 0 || shatterDropCount > 0 {
		spawned := make([]*knight.EntityState, 0, hitDropCount+shatterDropCount)
		if hitDropCount > 0 {
			spawned = append(spawned, r.appendOreDrops(d.Pos, cfg.DropItemID, hitDropCount, cfg.HitScatterRadius)...)
		}
		if shatterDropCount > 0 {
			spawned = append(spawned, r.appendOreDrops(d.Pos, cfg.ShatterDropItemID, shatterDropCount, cfg.ShatterScatterRadius)...)
		}
		if len(spawned) > 0 {
			r.broadcastEntitySpawn(spawned)
		}
	}
	if shattered {
		r.broadcastEntityDespawn([]uint32{d.EntityID}, knight.DespawnReason_DESPAWN_KILLED)
		r.onDestructibleShattered(d)
	}
}

func (r *Room) appendOreDrops(origin Vec2, configID uint32, count int, baseRadius float32) []*knight.EntityState {
	if count <= 0 {
		return nil
	}
	baseAngle := 0.0
	if r.rng != nil {
		baseAngle = r.rng.Float64() * 2 * math.Pi
	}
	placeR := globalCfg.PickupPlacementRadius
	spawned := make([]*knight.EntityState, 0, count)
	for i := 0; i < count; i++ {
		angle := baseAngle + 2*math.Pi*float64(i)/float64(count)
		dist := baseRadius
		if r.rng != nil {
			dist *= 0.75 + 0.5*r.rng.Float32()
		}
		pos := Vec2{
			X: origin.X + float32(math.Cos(angle))*dist,
			Y: origin.Y + float32(math.Sin(angle))*dist,
		}
		pk := &PickupEntity{
			EntityID: r.allocEntityID(),
			ConfigID: configID,
			Pos:      resolveCollisions(pos, placeR, r.geom),
		}
		r.pickups = append(r.pickups, pk)
		spawned = append(spawned, pk.toProto())
	}
	return spawned
}
