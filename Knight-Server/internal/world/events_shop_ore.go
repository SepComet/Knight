package world

import (
	"math"
	"math/rand/v2"

	knight "knight-server/protogen"
)

// 3.3 药水/商店与 3.4 矿石常量（与客户端 GameCatalog / GroundPromptFormatter 100% 对齐）。
const (
	PickupConfigEnergySmall uint32 = 4 // 小能量药水 +60 Energy
	PickupConfigHealthLarge uint32 = 5 // 大生命药水 +70 HP
	PickupConfigEnergyLarge uint32 = 6 // 大能量药水 +150 Energy

	PickupHealthLargeAmount int32 = 70
	PickupEnergySmallAmount int32 = 60
	PickupEnergyLargeAmount int32 = 150

	ShopPriceSmallPotion  uint32 = 15
	ShopPriceLargePotion  uint32 = 35
	ShopPriceBuffCore     uint32 = 30
	ShopPriceWeaponGreen  uint32 = 30
	ShopPriceWeaponBlue   uint32 = 50
	ShopPriceWeaponPurple uint32 = 80

	DestructibleConfigGoldOre   uint32  = 201 // 金币矿 80 HP
	DestructibleConfigEnergyOre uint32  = 202 // 能量矿 80 HP
	DefaultOreMaxHP             int32   = 80
	DefaultOreRadius            float32 = 0.65
)

var (
	// 商店房（Map 10）3 个展台标准坐标（间距 4u > 2.2u 交互半径，互不遮挡）。
	defaultShopStandPositions = []Vec2{
		{X: 11.0, Y: 10.0},
		{X: 15.0, Y: 10.0},
		{X: 19.0, Y: 10.0},
	}

	// 矿石房（Map 11）金币矿与能量矿标准坐标。
	defaultOreSpawns = []struct {
		Pos      Vec2
		ConfigID uint32
	}{
		{Pos: Vec2{X: 12.0, Y: 10.5}, ConfigID: DestructibleConfigGoldOre},
		{Pos: Vec2{X: 18.0, Y: 9.5}, ConfigID: DestructibleConfigEnergyOre},
	}

	// 商店武器槽位优先池（中高阶蓝/紫品质武器）。
	shopHighTierWeapons = []uint32{
		WeaponConfigBurst,
		WeaponConfigGrenade,
		WeaponConfigSniper,
		WeaponConfigPlasma,
	}

	// 商店武器槽位兜底池（绿色品质武器）。
	shopFallbackWeapons = []uint32{
		WeaponConfigShotgun,
		WeaponConfigSMG,
		WeaponConfigRifle,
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
	TriggeredSteps int // 已触发的 25% 血量阈值段数（0..3）
	DroppedCount   int // 已喷出的小金币/能量球总数（确保击碎总计落在 [6, 10]）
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

// ShopPriceForItem 返回商品 config_id 对应的局内金币售价（对齐设计文档 §3.3）。
func ShopPriceForItem(itemConfigID uint32) uint32 {
	switch itemConfigID {
	case PickupConfigHealth, PickupConfigEnergySmall:
		return ShopPriceSmallPotion
	case PickupConfigHealthLarge, PickupConfigEnergyLarge:
		return ShopPriceLargePotion
	case PickupConfigAtkBuff, PickupConfigShield:
		return ShopPriceBuffCore
	default:
		if itemConfigID > PickupConfigWeaponBase {
			wID := itemConfigID - PickupConfigWeaponBase
			switch wID {
			case WeaponConfigRifle, WeaponConfigShotgun, WeaponConfigSMG:
				return ShopPriceWeaponGreen
			case WeaponConfigBurst:
				return ShopPriceWeaponBlue
			case WeaponConfigGrenade, WeaponConfigSniper, WeaponConfigPlasma:
				return ShopPriceWeaponPurple
			}
		}
		return ShopPriceBuffCore
	}
}

// generateShopStands 基于 (seed, majorStage, minorStage, nodeID) 确定性生成 3 个商店展台：
//   - 槽位 1：恢复类（小/大生命药水或小/大能量药水）
//   - 槽位 2：另一类药水或攻增/护盾核心
//   - 槽位 3：随机一把当前在场玩家未持有的中高阶武器
func (r *Room) generateShopStands(majorStage, minorStage, nodeID uint32) []*ShopStandEntity {
	s1, s2 := mixFloorSeed(r.seed^0x53484f50, majorStage, minorStage, nodeID)
	rng := rand.New(rand.NewPCG(s1, s2))

	// 槽位 1：4 种药水随机 1 种
	slot1Pool := []uint32{
		PickupConfigHealth,
		PickupConfigHealthLarge,
		PickupConfigEnergySmall,
		PickupConfigEnergyLarge,
	}
	slot1Item := slot1Pool[rng.IntN(len(slot1Pool))]

	// 槽位 2：另一类药水或攻增/护盾核心
	var slot2Pool []uint32
	if slot1Item == PickupConfigHealth || slot1Item == PickupConfigHealthLarge {
		slot2Pool = []uint32{PickupConfigEnergySmall, PickupConfigEnergyLarge, PickupConfigAtkBuff, PickupConfigShield}
	} else {
		slot2Pool = []uint32{PickupConfigHealth, PickupConfigHealthLarge, PickupConfigAtkBuff, PickupConfigShield}
	}
	slot2Item := slot2Pool[rng.IntN(len(slot2Pool))]

	// 槽位 3：优先从在场玩家未持有的中高阶武器中随机选取
	held := make(map[uint32]bool, len(r.players)*2)
	for _, p := range r.players {
		if p.WeaponID != 0 {
			held[p.WeaponID] = true
		}
		if p.SecondaryWeaponID != 0 {
			held[p.SecondaryWeaponID] = true
		}
	}
	var weaponCandidates []uint32
	for _, wID := range shopHighTierWeapons {
		if !held[wID] {
			weaponCandidates = append(weaponCandidates, wID)
		}
	}
	if len(weaponCandidates) == 0 {
		for _, wID := range shopFallbackWeapons {
			if !held[wID] {
				weaponCandidates = append(weaponCandidates, wID)
			}
		}
	}
	if len(weaponCandidates) == 0 {
		weaponCandidates = shopHighTierWeapons
	}
	slot3Weapon := weaponCandidates[rng.IntN(len(weaponCandidates))]
	slot3Item := PickupConfigWeaponBase + slot3Weapon

	items := []uint32{slot1Item, slot2Item, slot3Item}
	stands := make([]*ShopStandEntity, 0, len(items))
	for i, cfgID := range items {
		pos := defaultShopStandPositions[i]
		stands = append(stands, &ShopStandEntity{
			EntityID:     r.allocEntityID(),
			SlotIndex:    i,
			ItemConfigID: cfgID,
			Price:        ShopPriceForItem(cfgID),
			Pos:          resolveCollisions(pos, 0.35, r.mapDef),
		})
	}
	return stands
}

// generateOreEntities 在矿石房（RoleOre）生成金币矿与能量矿。
func (r *Room) generateOreEntities() []*DestructibleEntity {
	ores := make([]*DestructibleEntity, 0, len(defaultOreSpawns))
	for _, spec := range defaultOreSpawns {
		ores = append(ores, &DestructibleEntity{
			EntityID: r.allocEntityID(),
			ConfigID: spec.ConfigID,
			Pos:      resolveCollisions(spec.Pos, DefaultOreRadius, r.mapDef),
			Radius:   DefaultOreRadius,
			HP:       DefaultOreMaxHP,
			MaxHP:    DefaultOreMaxHP,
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
	switch {
	case configID == PickupConfigHealth || configID == PickupConfigHealthLarge:
		return p.HP < p.MaxHP
	case configID == PickupConfigEnergySmall || configID == PickupConfigEnergyLarge:
		return p.Energy < p.MaxEnergy
	case configID > PickupConfigWeaponBase:
		newWeaponID := configID - PickupConfigWeaponBase
		return IsValidWeaponID(newWeaponID) && newWeaponID != p.WeaponID && newWeaponID != p.SecondaryWeaponID
	default:
		return true
	}
}

// canPlayerBuyShopStand 校验玩家是否可以购买指定商店展台（未售罄、金币充足、非满血/满蓝浪费）。
func canPlayerBuyShopStand(p *PlayerEntity, stand *ShopStandEntity) bool {
	if p == nil || !p.Alive || stand == nil || stand.Sold || stand.ItemConfigID == 0 {
		return false
	}
	if p.Gold < stand.Price {
		return false
	}
	return canPlayerApplyItem(p, stand.ItemConfigID)
}

// applyItemEffect 权威生效道具/商品效果（药水/增益/双武器槽装备），返回恢复量、新武器 ID 及需掉落的旧武器 ID。
func applyItemEffect(p *PlayerEntity, configID uint32) (healedHP, restoredEnergy int32, newWeaponID, droppedWeaponID uint32) {
	switch {
	case configID == PickupConfigHealth:
		healedHP = p.RestoreHP(PickupHealthAmount)
	case configID == PickupConfigHealthLarge:
		healedHP = p.RestoreHP(PickupHealthLargeAmount)
	case configID == PickupConfigEnergySmall:
		restoredEnergy = p.RestoreEnergy(PickupEnergySmallAmount)
	case configID == PickupConfigEnergyLarge:
		restoredEnergy = p.RestoreEnergy(PickupEnergyLargeAmount)
	case configID == PickupConfigAtkBuff:
		p.AtkBuffTimer = PickupAtkBuffSec
	case configID == PickupConfigShield:
		p.RestoreShield(p.MaxShield)
		p.ShieldTimer = PickupShieldSec
	case configID > PickupConfigWeaponBase && IsValidWeaponID(configID-PickupConfigWeaponBase):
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

// damageDestructible 结算玩家子弹或技能对矿石的伤害：
//   - 广播 DamageEvent
//   - 每损失 25% HP 喷出 1~2 枚小金币（201）或能量球（202）
//   - 完全击碎时额外爆出 3~5 枚（总计严格落在 6~10 枚：30~50 Gold / 72~120 Energy）并广播 EntityDespawn
func (r *Room) damageDestructible(attackerID uint32, d *DestructibleEntity, rawDamage int32, hitPos Vec2) {
	if d == nil || !d.Alive || rawDamage <= 0 {
		return
	}
	actual := rawDamage
	if actual > d.HP {
		actual = d.HP
	}
	d.HP -= actual
	d.DamagedTimer = 0.15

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

	dropCfg := PickupConfigSmallGold
	if d.ConfigID == DestructibleConfigEnergyOre {
		dropCfg = PickupConfigEnergyOrb
	}

	var dropCount int
	lostHP := d.MaxHP - d.HP
	for d.TriggeredSteps < 3 && lostHP*4 >= d.MaxHP*(int32(d.TriggeredSteps)+1) {
		d.TriggeredSteps++
		n := 1
		if r.rng != nil {
			n += r.rng.IntN(2) // 1..2
		}
		dropCount += n
		d.DroppedCount += n
	}

	shattered := false
	if d.HP <= 0 {
		d.HP = 0
		d.Alive = false
		shattered = true
		burst := 3
		if r.rng != nil {
			burst += r.rng.IntN(3) // 3..5
		}
		// 保证整颗矿石总掉落数落在 [6, 10]（金币矿 30~50 Gold，能量矿 72~120 Energy）
		if maxRem := 10 - d.DroppedCount; burst > maxRem {
			burst = maxRem
		}
		if burst < 3 {
			burst = 3
		}
		dropCount += burst
		d.DroppedCount += burst
	}

	if dropCount > 0 {
		r.spawnOreDrops(d.Pos, dropCfg, dropCount, shattered)
	}
	if shattered {
		r.broadcastEntityDespawn([]uint32{d.EntityID}, knight.DespawnReason_DESPAWN_KILLED)
	}
}

func (r *Room) spawnOreDrops(origin Vec2, configID uint32, count int, shattered bool) {
	if count <= 0 {
		return
	}
	baseAngle := 0.0
	if r.rng != nil {
		baseAngle = r.rng.Float64() * 2 * math.Pi
	}
	baseRadius := float32(0.85)
	if shattered {
		baseRadius = 1.15
	}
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
			Pos:      resolveCollisions(pos, 0.35, r.mapDef),
		}
		r.pickups = append(r.pickups, pk)
		spawned = append(spawned, pk.toProto())
	}
	r.broadcastEntitySpawn(spawned)
}
