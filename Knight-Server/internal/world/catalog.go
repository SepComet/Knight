package world

import (
	"math"

	knight "knight-server/protogen"
)

// M4 角色养成与经济常量（与 HTTP /api/v1/catalog 及客户端 GameCatalog 对齐）。
const (
	MaxCharacterLevel   uint32  = 10
	HPPerCharacterLevel int32   = 10
	DamageBonusPerLevel float64 = 0.05
	UpgradeCostPerLevel uint64  = 50

	CharacterConfigKnight uint32 = 1 // 骑士
	CharacterConfigRanger uint32 = 2 // 游侠
	CharacterConfigMage   uint32 = 3 // 法师
	CharacterConfigPriest uint32 = 4 // 牧师

	// 武器 config_id（1..7）。
	WeaponConfigRifle   uint32 = 1 // 突击步枪
	WeaponConfigShotgun uint32 = 2 // 战术霰弹枪
	WeaponConfigBurst   uint32 = 3 // 脉冲连发枪
	WeaponConfigGrenade uint32 = 4 // 榴弹发射器
	WeaponConfigSniper  uint32 = 5 // 穿透狙击枪
	WeaponConfigSMG     uint32 = 6 // 高速冲锋枪
	WeaponConfigPlasma  uint32 = 7 // 等离子激光炮

	// 局内武器掉落箱 config_id 基址：100 + weapon_id（101..107）。
	PickupConfigWeaponBase uint32 = 100
)

// CharacterConfig 权威角色基础配置。
type CharacterConfig struct {
	ID          uint32  `json:"id"`
	Name        string  `json:"name"`
	DisplayName string  `json:"display_name"`
	BaseHP      int32   `json:"base_hp"`
	Speed       float32 `json:"speed"`
	SkillID     uint32  `json:"skill_id"`
	SkillName   string  `json:"skill_name"`
	UnlockCost  uint64  `json:"unlock_cost"`
	Description string  `json:"description"`
}

var characterOrder = []uint32{
	CharacterConfigKnight,
	CharacterConfigRanger,
	CharacterConfigMage,
	CharacterConfigPriest,
}

var builtinCharacters = map[uint32]CharacterConfig{
	CharacterConfigKnight: {
		ID:          CharacterConfigKnight,
		Name:        "Knight",
		DisplayName: "骑士",
		BaseHP:      120,
		Speed:       5.0,
		SkillID:     SkillConfigDashSlash,
		SkillName:   "冲刺闪避斩",
		UnlockCost:  0,
		Description: "均衡的近战突击骑士，冲刺期间短暂无敌并对落点造成范围斩击。",
	},
	CharacterConfigRanger: {
		ID:          CharacterConfigRanger,
		Name:        "Ranger",
		DisplayName: "游侠",
		BaseHP:      95,
		Speed:       5.8,
		SkillID:     SkillConfigShield,
		SkillName:   "圣盾守护",
		UnlockCost:  100,
		Description: "高机动远程游侠，开启护盾大幅减免所受伤害。",
	},
	CharacterConfigMage: {
		ID:          CharacterConfigMage,
		Name:        "Mage",
		DisplayName: "法师",
		BaseHP:      90,
		Speed:       4.8,
		SkillID:     SkillConfigNovaBurst,
		SkillName:   "奥术新星",
		UnlockCost:  150,
		Description: "高爆发奥术法师，释放大范围奥术新星清场。",
	},
	CharacterConfigPriest: {
		ID:          CharacterConfigPriest,
		Name:        "Priest",
		DisplayName: "牧师",
		BaseHP:      110,
		Speed:       4.8,
		SkillID:     SkillConfigHealAura,
		SkillName:   "群体治疗光环",
		UnlockCost:  150,
		Description: "团队辅助牧师，释放治疗光环为附近所有队友恢复生命值。",
	},
}

// GetCharacterConfig 按 character_id 查找角色配置。
func GetCharacterConfig(id uint32) (CharacterConfig, bool) {
	c, ok := builtinCharacters[id]
	return c, ok
}

// IsValidCharacterID 判断角色 ID 是否有效。
func IsValidCharacterID(id uint32) bool {
	_, ok := builtinCharacters[id]
	return ok
}

// AllCharacters 按 ID 升序返回全部可选角色配置。
func AllCharacters() []CharacterConfig {
	out := make([]CharacterConfig, 0, len(characterOrder))
	for _, id := range characterOrder {
		out = append(out, builtinCharacters[id])
	}
	return out
}

// ClampCharacterLevel 将角色等级钳制在 [1, MaxCharacterLevel]。
func ClampCharacterLevel(level uint32) uint32 {
	if level < 1 {
		return 1
	}
	if level > MaxCharacterLevel {
		return MaxCharacterLevel
	}
	return level
}

// CharacterMaxHP 计算指定角色在 level 级时的最大生命值：BaseHP + 10*(level-1)。
func CharacterMaxHP(cfg CharacterConfig, level uint32) int32 {
	lv := ClampCharacterLevel(level)
	return cfg.BaseHP + int32(lv-1)*HPPerCharacterLevel
}

// CharacterDamageScale 计算指定等级的伤害倍率：1.0 + 0.05*(level-1)。
func CharacterDamageScale(level uint32) float64 {
	lv := ClampCharacterLevel(level)
	return 1.0 + DamageBonusPerLevel*float64(lv-1)
}

// CharacterUpgradeCost 计算从 currentLevel 升到下一级所需的蓝币：currentLevel * 50。
func CharacterUpgradeCost(currentLevel uint32) uint64 {
	if currentLevel < 1 {
		currentLevel = 1
	}
	return uint64(currentLevel) * UpgradeCostPerLevel
}

// ScaleDamage 按伤害倍率缩放基础伤害（四舍五入，至少为 1）。
func ScaleDamage(base int32, scale float64) int32 {
	if base <= 0 {
		return 0
	}
	if scale <= 0 {
		scale = 1.0
	}
	scaled := int32(math.Round(float64(base) * scale))
	if scaled < 1 {
		scaled = 1
	}
	return scaled
}

// CalcMatchCoins 按局末胜负与击杀数计算蓝币奖励：
// Victory: 80 + kills*5；Defeat: 20 + kills*3。
func CalcMatchCoins(outcome knight.GameOutcome, kills uint32) uint32 {
	if outcome == knight.GameOutcome_OUTCOME_VICTORY {
		return 80 + kills*5
	}
	return 20 + kills*3
}
