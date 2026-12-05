package world

import (
	"math"
	"math/rand/v2"

	knight "knight-server/protogen"
)

// 3.3 药水/商店与 3.4 矿石识别 ID 常量（数值与价格全部源自 TbItemConfig / TbWeaponConfig / TbDestructibleConfig）。
const (
	PickupConfigEnergySmall uint32 = 4 // 小能量药水
	PickupConfigHealthLarge uint32 = 5 // 大生命药水
	PickupConfigEnergyLarge uint32 = 6 // 大能量药水

	DestructibleConfigGoldOre   uint32 = 201 // 金币矿
	DestructibleConfigEnergyOre uint32 = 202 // 能量矿
)

var (
	// 商店房（Map 10）3 个展台标准坐标（P2 地图布局数据）。
	defaultShopStandPositions = []Vec2{
		{X: 11.0, Y: 10.0},
		{X: 15.0, Y: 10.0},
		{X: 19.0, Y: 10.0},
	}

	// 矿石房（Map 11）金币矿与能量矿标准坐标（P2 地图布局数据）。
	defaultOreSpawns = []struct {
		Pos      Vec2
		ConfigID uint32
	}{
		{Pos: Vec2{X: 12.0, Y: 10.5}, ConfigID: DestructibleConfigGoldOre},
		{Pos: Vec2{X: 18.0, Y: 9.5}, ConfigID: DestructibleConfigEnergyOre},
	}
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

// ShopPriceForItem 从 TbItemConfig / TbWeaponConfig 查询商品 config_id 对应的局内金币售价。
func ShopPriceForItem(itemConfigID uint32) uint32 {
	if itemConfigID > PickupConfigWeaponBase {
		wID := itemConfigID - PickupConfigWeaponBase
		if w, ok := builtinWeapons[wID]; ok && w.ShopPrice > 0 {
			return w.ShopPrice
		}
	}
	if item, ok := itemConfigs[itemConfigID]; ok && item.ShopPrice > 0 {
		return item.ShopPrice
	}
	return mustItem(PickupConfigAtkBuff).ShopPrice
}

// generateShopStands 基于 (seed, majorStage, minorStage, nodeID) 确定性生成 3 个商店展台。
func (r *Room) generateShopStands(majorStage, minorStage, nodeID uint32) []*ShopStandEntity {
	s1, s2 := mixFloorSeed(r.seed^0x53484f50, majorStage, minorStage, nodeID)
	rng := rand.New(rand.NewPCG(s1, s2))

	slot1Pool := []uint32{
		PickupConfigHealth,
		PickupConfigHealthLarge,
		PickupConfigEnergySmall,
		PickupConfigEnergyLarge,
	}
	slot1Item := slot1Pool[rng.IntN(len(slot1Pool))]

	var slot2Pool []uint32
	if slot1Item == PickupConfigHealth || slot1Item == PickupConfigHealthLarge {
		slot2Pool = []uint32{PickupConfigEnergySmall, PickupConfigEnergyLarge, PickupConfigAtkBuff, PickupConfigShield}
	} else {
		slot2Pool = []uint32{PickupConfigHealth, PickupConfigHealthLarge, PickupConfigAtkBuff, PickupConfigShield}
	}
	slot2Item := slot2Pool[rng.IntN(len(slot2Pool))]

	// 槽位 3：按 TbWeaponConfig.Rarity 划分为中高阶（Rarity >= 3）与兜底（Rarity < 3）池。
	held := make(map[uint32]bool, len(r.players)*2)
	for _, p := range r.players {
		if p.WeaponID != 0 {
			held[p.WeaponID] = true
		}
		if p.SecondaryWeaponID != 0 {
			held[p.SecondaryWeaponID] = true
		}
	}
	var highTier, lowTier []uint32
	for _, wID := range weaponOrder {
		w := builtinWeapons[wID]
		if w.Rarity >= 3 {
			highTier = append(highTier, wID)
		} else {
			lowTier = append(lowTier, wID)
		}
	}
	var weaponCandidates []uint32
	for _, wID := range highTier {
		if !held[wID] {
			weaponCandidates = append(weaponCandidates, wID)
		}
	}
	if len(weaponCandidates) == 0 {
		for _, wID := range lowTier {
			if !held[wID] {
				weaponCandidates = append(weaponCandidates, wID)
			}
		}
	}
	if len(weaponCandidates) == 0 {
		if len(highTier) > 0 {
			weaponCandidates = highTier
		} else {
			weaponCandidates = weaponOrder
		}
	}
	slot3Weapon := weaponCandidates[rng.IntN(len(weaponCandidates))]
	slot3Item := PickupConfigWeaponBase + slot3Weapon

	items := []uint32{slot1Item, slot2Item, slot3Item}
	stands := make([]*ShopStandEntity, 0, len(items))
	placeR := globalCfg.PickupPlacementRadius
	for i, cfgID := range items {
		pos := defaultShopStandPositions[i]
		stands = append(stands, &ShopStandEntity{
			EntityID:     r.allocEntityID(),
			SlotIndex:    i,
			ItemConfigID: cfgID,
			Price:        ShopPriceForItem(cfgID),
			Pos:          resolveCollisions(pos, placeR, r.mapDef),
		})
	}
	return stands
}

// generateOreEntities 在矿石房（RoleOre）依据 TbDestructibleConfig 生成金币矿与能量矿。
func (r *Room) generateOreEntities() []*DestructibleEntity {
	ores := make([]*DestructibleEntity, 0, len(defaultOreSpawns))
	for _, spec := range defaultOreSpawns {
		cfg := mustDestructible(spec.ConfigID)
		ores = append(ores, &DestructibleEntity{
			EntityID: r.allocEntityID(),
			ConfigID: cfg.ID,
			Pos:      resolveCollisions(spec.Pos, cfg.ColliderRadius, r.mapDef),
			Radius:   cfg.ColliderRadius,
			HP:       cfg.MaxHP,
			MaxHP:    cfg.MaxHP,
			Alive:    true,
		})
	}
	return ores
}

// canPlayerApplyItem 判断玩家当前是否允许消费指定道具/商品 config_id（含满血/满蓝防误扣校验）。
func canPlayerApplyItem(p *PlayerEntity, configID uint32) bool {
	if p == nil || !p.Alive || configID == 0 {
		return false
	}
	if IsAutoMagnetPickup(configID) {
		return false
	}
	if configID > PickupConfigWeaponBase {
		newWeaponID := configID - PickupConfigWeaponBase
		return IsValidWeaponID(newWeaponID) && newWeaponID != p.WeaponID && newWeaponID != p.SecondaryWeaponID
	}
	item, ok := itemConfigs[configID]
	if !ok {
		return true
	}
	switch item.EffectType {
	case ItemEffectHealth:
		return p.HP < p.MaxHP
	case ItemEffectEnergy:
		return p.Energy < p.MaxEnergy
	default:
		return true
	}
}

// canPlayerBuyShopStand 校验玩家是否可以购买指定商店展台。
func canPlayerBuyShopStand(p *PlayerEntity, stand *ShopStandEntity) bool {
	if p == nil || !p.Alive || stand == nil || stand.Sold || stand.ItemConfigID == 0 {
		return false
	}
	if p.Gold < stand.Price {
		return false
	}
	return canPlayerApplyItem(p, stand.ItemConfigID)
}

// applyItemEffect 依据 TbItemConfig 权威生效道具/商品效果（药水/增益/双武器槽装备）。
func applyItemEffect(p *PlayerEntity, configID uint32) (healedHP, restoredEnergy int32, newWeaponID, droppedWeaponID uint32) {
	if configID > PickupConfigWeaponBase && IsValidWeaponID(configID-PickupConfigWeaponBase) {
		newWeaponID = configID - PickupConfigWeaponBase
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
		return 0, 0, newWeaponID, droppedWeaponID
	}

	item, ok := itemConfigs[configID]
	if !ok {
		return 0, 0, 0, 0
	}
	switch item.EffectType {
	case ItemEffectHealth:
		healedHP = p.RestoreHP(item.EffectValue)
	case ItemEffectEnergy:
		restoredEnergy = p.RestoreEnergy(item.EffectValue)
	case ItemEffectAtkBuff:
		p.AtkBuffTimer = item.DurationSec
	case ItemEffectShieldBuff:
		p.RestoreShield(p.MaxShield)
		p.ShieldTimer = item.DurationSec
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

// damageDestructible 依据 TbDestructibleConfig 结算对矿石的伤害与分段/破碎掉落。
func (r *Room) damageDestructible(attackerID uint32, d *DestructibleEntity, rawDamage int32, hitPos Vec2) {
	if d == nil || !d.Alive || rawDamage <= 0 {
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
		},
	}})

	dropCfg := cfg.DropItemID
	thresholds := cfg.HitDropThresholds
	if thresholds < 0 {
		thresholds = 0
	}
	denom := int32(thresholds + 1)

	var dropCount int
	lostHP := d.MaxHP - d.HP
	for d.TriggeredSteps < thresholds && lostHP*denom >= d.MaxHP*(int32(d.TriggeredSteps)+1) {
		d.TriggeredSteps++
		n := cfg.HitDropMin
		if span := cfg.HitDropMax - cfg.HitDropMin + 1; r.rng != nil && span > 1 {
			n += r.rng.IntN(span)
		}
		dropCount += n
		d.DroppedCount += n
	}

	shattered := false
	if d.HP <= 0 {
		d.HP = 0
		d.Alive = false
		shattered = true
		burst := cfg.ShatterDropMin
		if span := cfg.ShatterDropMax - cfg.ShatterDropMin + 1; r.rng != nil && span > 1 {
			burst += r.rng.IntN(span)
		}
		if maxRem := cfg.TotalDropMax - d.DroppedCount; burst > maxRem {
			burst = maxRem
		}
		if minRem := cfg.TotalDropMin - d.DroppedCount; burst < minRem {
			burst = minRem
		}
		if burst < cfg.ShatterDropMin {
			burst = cfg.ShatterDropMin
		}
		dropCount += burst
		d.DroppedCount += burst
	}

	if dropCount > 0 {
		r.spawnOreDrops(d.Pos, dropCfg, dropCount, shattered, cfg)
	}
	if shattered {
		r.broadcastEntityDespawn([]uint32{d.EntityID}, knight.DespawnReason_DESPAWN_KILLED)
	}
}

func (r *Room) spawnOreDrops(origin Vec2, configID uint32, count int, shattered bool, cfg DestructibleConfig) {
	if count <= 0 {
		return
	}
	baseAngle := 0.0
	if r.rng != nil {
		baseAngle = r.rng.Float64() * 2 * math.Pi
	}
	baseRadius := cfg.HitScatterRadius
	if shattered {
		baseRadius = cfg.ShatterScatterRadius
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
			Pos:      resolveCollisions(pos, placeR, r.mapDef),
		}
		r.pickups = append(r.pickups, pk)
		spawned = append(spawned, pk.toProto())
	}
	r.broadcastEntitySpawn(spawned)
}
