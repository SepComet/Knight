package world

import (
	"encoding/json"
	"fmt"
	"math"
	"sort"

	knight "knight-server/protogen"
)

// 角色与武器逻辑识别 ID（对应 Luban 表主键；数值全部来自 Luban JSON，不在此硬编码）。
const (
	CharacterConfigKnight uint32 = 1 // 骑士
	CharacterConfigRanger uint32 = 2 // 游侠
	CharacterConfigMage   uint32 = 3 // 法师
	CharacterConfigPriest uint32 = 4 // 牧师

	// 武器 config_id（1..14）。
	WeaponConfigRifle          uint32 = 1  // 突击步枪
	WeaponConfigShotgun        uint32 = 2  // 战术霰弹枪
	WeaponConfigBurst          uint32 = 3  // 脉冲连发枪
	WeaponConfigGrenade        uint32 = 4  // 榴弹发射器
	WeaponConfigSniper         uint32 = 5  // 穿透狙击枪
	WeaponConfigSMG            uint32 = 6  // 高速冲锋枪
	WeaponConfigPlasma         uint32 = 7  // 反弹等离子炮
	WeaponConfigPistol         uint32 = 8  // 制式手枪（默认初始武器，0耗蓝）
	WeaponConfigElementStaff   uint32 = 9  // 元素法杖
	WeaponConfigGatling        uint32 = 10 // 加特林机枪
	WeaponConfigIronSword      uint32 = 11 // 铁剑
	WeaponConfigLightsaberBlue uint32 = 12 // 光剑·蓝
	WeaponConfigKnightLance    uint32 = 13 // 骑士长枪
	WeaponConfigThunderSpear   uint32 = 14 // 雷电长矛
)

// CharacterConfig 权威角色基础配置（由 Luban 数据表 tbcharacterstatsconfig.json 驱动，兼作 /api/v1/catalog JSON 契约）。
type CharacterConfig struct {
	ID                       uint32  `json:"id"`
	Name                     string  `json:"name"`
	DisplayName              string  `json:"display_name"`
	InitiallyOwned           bool    `json:"initially_owned"`
	DefaultWeaponID          uint32  `json:"default_weapon_id"`
	BaseHP                   int32   `json:"base_hp"`
	BaseShield               int32   `json:"base_shield"`
	BaseEnergy               int32   `json:"base_energy"`
	Speed                    float32 `json:"speed"`
	ColliderRadius           float32 `json:"collider_radius"`
	SkillID                  uint32  `json:"skill_id"`
	SkillName                string  `json:"skill_name"`
	UnlockCost               uint64  `json:"unlock_cost"`
	ShieldRegenDelay         float32 `json:"shield_regen_delay"`
	ShieldRegenInterval      float32 `json:"shield_regen_interval"`
	ShieldRegenAmount        int32   `json:"shield_regen_amount"`
	ShieldOverflowProtection bool    `json:"shield_overflow_protection"`
	BaseCrit                 float32 `json:"base_crit"`
	Description              string  `json:"description"`
}

type lubanCharacterStatsRow struct {
	ID                       uint32  `json:"id"`
	CodeName                 string  `json:"codeName"`
	DisplayName              string  `json:"displayName"`
	InitiallyOwned           bool    `json:"initiallyOwned"`
	DefaultWeaponID          uint32  `json:"defaultWeaponId"`
	BaseHP                   int32   `json:"baseHp"`
	BaseShield               int32   `json:"baseShield"`
	BaseEnergy               int32   `json:"baseEnergy"`
	Speed                    float32 `json:"speed"`
	ColliderRadius           float32 `json:"colliderRadius"`
	SkillID                  uint32  `json:"skillId"`
	SkillName                string  `json:"skillName"`
	UnlockCost               uint64  `json:"unlockCost"`
	ShieldRegenDelay         float32 `json:"shieldRegenDelay"`
	ShieldRegenInterval      float32 `json:"shieldRegenInterval"`
	ShieldRegenAmount        int32   `json:"shieldRegenAmount"`
	ShieldOverflowProtection bool    `json:"shieldOverflowProtection"`
	BaseCrit                 float32 `json:"baseCrit"`
	Description              string  `json:"description"`
}

var (
	characterOrder    []uint32
	builtinCharacters map[uint32]CharacterConfig
)

func parseCharacterStatsTable(raw []byte) (map[uint32]CharacterConfig, []uint32, error) {
	var rows []lubanCharacterStatsRow
	if err := json.Unmarshal(raw, &rows); err != nil {
		return nil, nil, err
	}
	if len(rows) == 0 {
		return nil, nil, fmt.Errorf("character stats table is empty")
	}
	minInterval := globalCfg.MinShieldRegenInterval
	if minInterval <= 0 {
		minInterval = 0.05
	}
	chars := make(map[uint32]CharacterConfig, len(rows))
	order := make([]uint32, 0, len(rows))
	for _, row := range rows {
		if row.ID == 0 {
			return nil, nil, fmt.Errorf("invalid character id=0")
		}
		if _, dup := chars[row.ID]; dup {
			return nil, nil, fmt.Errorf("duplicate character id=%d", row.ID)
		}
		if row.BaseHP <= 0 {
			return nil, nil, fmt.Errorf("character id=%d: invalid baseHp=%d (must be > 0)", row.ID, row.BaseHP)
		}
		if row.BaseShield < 0 {
			return nil, nil, fmt.Errorf("character id=%d: invalid baseShield=%d (must be >= 0)", row.ID, row.BaseShield)
		}
		if row.BaseEnergy < 0 {
			return nil, nil, fmt.Errorf("character id=%d: invalid baseEnergy=%d (must be >= 0)", row.ID, row.BaseEnergy)
		}
		if row.Speed <= 0 || math.IsNaN(float64(row.Speed)) || math.IsInf(float64(row.Speed), 0) {
			return nil, nil, fmt.Errorf("character id=%d: invalid speed=%v (must be > 0)", row.ID, row.Speed)
		}
		if row.ColliderRadius <= 0 || math.IsNaN(float64(row.ColliderRadius)) || math.IsInf(float64(row.ColliderRadius), 0) {
			return nil, nil, fmt.Errorf("character id=%d: invalid colliderRadius=%v (must be > 0)", row.ID, row.ColliderRadius)
		}
		if row.ShieldRegenDelay < 0 || math.IsNaN(float64(row.ShieldRegenDelay)) || math.IsInf(float64(row.ShieldRegenDelay), 0) {
			return nil, nil, fmt.Errorf("character id=%d: invalid shieldRegenDelay=%v (must be >= 0)", row.ID, row.ShieldRegenDelay)
		}
		if row.ShieldRegenAmount < 0 {
			return nil, nil, fmt.Errorf("character id=%d: invalid shieldRegenAmount=%d (must be >= 0)", row.ID, row.ShieldRegenAmount)
		}
		if row.ShieldRegenAmount > 0 && (row.ShieldRegenInterval < minInterval || math.IsNaN(float64(row.ShieldRegenInterval)) || math.IsInf(float64(row.ShieldRegenInterval), 0)) {
			return nil, nil, fmt.Errorf("character id=%d: invalid shieldRegenInterval=%v (must be >= %.2f when shieldRegenAmount > 0)", row.ID, row.ShieldRegenInterval, minInterval)
		}
		if row.BaseCrit < 0 || row.BaseCrit > 1 || math.IsNaN(float64(row.BaseCrit)) || math.IsInf(float64(row.BaseCrit), 0) {
			return nil, nil, fmt.Errorf("character id=%d: invalid baseCrit=%v (must be in [0, 1])", row.ID, row.BaseCrit)
		}
		chars[row.ID] = CharacterConfig{
			ID:                       row.ID,
			Name:                     row.CodeName,
			DisplayName:              row.DisplayName,
			InitiallyOwned:           row.InitiallyOwned,
			DefaultWeaponID:          row.DefaultWeaponID,
			BaseHP:                   row.BaseHP,
			BaseShield:               row.BaseShield,
			BaseEnergy:               row.BaseEnergy,
			Speed:                    row.Speed,
			ColliderRadius:           row.ColliderRadius,
			SkillID:                  row.SkillID,
			SkillName:                row.SkillName,
			UnlockCost:               row.UnlockCost,
			ShieldRegenDelay:         row.ShieldRegenDelay,
			ShieldRegenInterval:      row.ShieldRegenInterval,
			ShieldRegenAmount:        row.ShieldRegenAmount,
			ShieldOverflowProtection: row.ShieldOverflowProtection,
			BaseCrit:                 row.BaseCrit,
			Description:              row.Description,
		}
		order = append(order, row.ID)
	}
	sort.Slice(order, func(i, j int) bool { return order[i] < order[j] })
	return chars, order, nil
}

// GetCharacterConfig 按 character_id 查找角色配置（读取当前生效配置快照）。
func GetCharacterConfig(id uint32) (CharacterConfig, bool) {
	if defaultConfigRegistry != nil {
		if snap := defaultConfigRegistry.Current(); snap != nil {
			return snap.Character(id)
		}
	}
	c, ok := builtinCharacters[id]
	return c, ok
}

// IsValidCharacterID 判断角色 ID 是否有效。
func IsValidCharacterID(id uint32) bool {
	if defaultConfigRegistry != nil {
		if snap := defaultConfigRegistry.Current(); snap != nil {
			return snap.HasCharacter(id)
		}
	}
	_, ok := builtinCharacters[id]
	return ok
}

// AllCharacters 按 ID 升序返回全部可选角色配置（读取当前生效配置快照）。
func AllCharacters() []CharacterConfig {
	if defaultConfigRegistry != nil {
		if snap := defaultConfigRegistry.Current(); snap != nil {
			return snap.AllCharacters()
		}
	}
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
	if level > globalCfg.MaxCharacterLevel {
		return globalCfg.MaxCharacterLevel
	}
	return level
}

// CharacterMaxHP 计算指定角色在 level 级时的最大生命值：BaseHP + HPPerCharacterLevel*(level-1)。
func CharacterMaxHP(cfg CharacterConfig, level uint32) int32 {
	lv := ClampCharacterLevel(level)
	return cfg.BaseHP + int32(lv-1)*globalCfg.HPPerCharacterLevel
}

// CharacterDamageScale 计算指定等级的伤害倍率：1.0 + DamageBonusPerLevel*(level-1)。
func CharacterDamageScale(level uint32) float64 {
	lv := ClampCharacterLevel(level)
	return 1.0 + globalCfg.DamageBonusPerLevel*float64(lv-1)
}

// CharacterUpgradeCost 计算从 currentLevel 升到下一级所需的蓝币：currentLevel * UpgradeCostPerLevel。
func CharacterUpgradeCost(currentLevel uint32) uint64 {
	if currentLevel < 1 {
		currentLevel = 1
	}
	return uint64(currentLevel) * globalCfg.UpgradeCostPerLevel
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

// MatchCoinsBreakdown 单局蓝币（Gems）分项结算明细（数值全部由 TbGlobalConfig 驱动）。
type MatchCoinsBreakdown struct {
	Progress    uint32
	Kills       uint32
	GoldConvert uint32
	Bonus       uint32
	Total       uint32
}

// CalcMatchCoinsBreakdown 按 TbGlobalConfig 多维结算公式计算本局蓝币分项与总计。
func CalcMatchCoinsBreakdown(
	outcome knight.GameOutcome,
	roomsCleared uint32,
	normalKills uint32,
	eliteKills uint32,
	bossKills uint32,
	goldRemaining uint32,
	alive bool,
	durationSec uint32,
) MatchCoinsBreakdown {
	g := globalCfg
	victory := outcome == knight.GameOutcome_OUTCOME_VICTORY
	progress := roomsCleared * g.CoinsPerRoomCleared
	if victory {
		progress += g.CoinsVictoryBonus
	}
	kills := normalKills*g.CoinsPerNormalKill + eliteKills*g.CoinsPerEliteKill + bossKills*g.CoinsPerBossKill
	goldConvert := goldRemaining / g.CoinsGoldConvertDivisor
	var bonus uint32
	if victory {
		if alive {
			bonus += g.CoinsVictoryAliveBonus
		}
		if durationSec < g.CoinsSpeedrunThresholdSec {
			bonus += g.CoinsSpeedrunBonus
		}
	}
	return MatchCoinsBreakdown{
		Progress:    progress,
		Kills:       kills,
		GoldConvert: goldConvert,
		Bonus:       bonus,
		Total:       progress + kills + goldConvert + bonus,
	}
}

// CalcMatchCoins 按局末胜负与击杀数计算蓝币奖励（兼容旧调用方，数值源自 TbGlobalConfig）。
func CalcMatchCoins(outcome knight.GameOutcome, kills uint32) uint32 {
	g := globalCfg
	if outcome == knight.GameOutcome_OUTCOME_VICTORY {
		return g.LegacyVictoryBaseCoins + kills*g.LegacyVictoryPerKillCoins
	}
	return g.LegacyDefeatBaseCoins + kills*g.LegacyDefeatPerKillCoins
}
