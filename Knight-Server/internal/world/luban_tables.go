package world

import (
	_ "embed"
	"encoding/json"
	"fmt"
	"math"
	"sort"
	"time"
)

//go:embed data/tbglobalconfig.json
var globalTableJSON []byte

//go:embed data/tbcharacterstatsconfig.json
var characterStatsTableJSON []byte

//go:embed data/tbweaponconfig.json
var weaponTableJSON []byte

//go:embed data/tbprojectileconfig.json
var projectileTableJSON []byte

//go:embed data/tbskillconfig.json
var skillTableJSON []byte

//go:embed data/tbpassiveconfig.json
var passiveTableJSON []byte

//go:embed data/tbenemyconfig.json
var enemyTableJSON []byte

//go:embed data/tbitemconfig.json
var itemTableJSON []byte

//go:embed data/tbdestructibleconfig.json
var destructibleTableJSON []byte

// ItemEffectType 道具效果类型（对齐 Luban __enums__.xlsx ItemEffectType）。
type ItemEffectType uint8

const (
	ItemEffectNone            ItemEffectType = 0
	ItemEffectRestoreHealth   ItemEffectType = 1
	ItemEffectRestoreEnergy   ItemEffectType = 2
	ItemEffectAddGold         ItemEffectType = 3
	ItemEffectOpenRewardChest ItemEffectType = 4
	ItemEffectOpenWeaponChest ItemEffectType = 5
)

// ItemEffect 单条道具效果条目（对齐 Luban __beans__.xlsx ItemEffect）。
type ItemEffect struct {
	Type  ItemEffectType `json:"type"`
	Value int32          `json:"value"`
}

// GlobalConfig 权威全局数值配置（由 Luban tbglobalconfig.json 驱动）。
type GlobalConfig struct {
	DefaultCharacterID          uint32  `json:"defaultCharacterId"`
	DefaultWeaponID             uint32  `json:"defaultWeaponId"`
	DefaultSkillID              uint32  `json:"defaultSkillId"`
	DefaultPlayerMoveSpeed      float32 `json:"defaultPlayerMoveSpeed"`
	DefaultPlayerColliderRadius float32 `json:"defaultPlayerColliderRadius"`
	DefaultPlayerMaxHP          int32   `json:"defaultPlayerMaxHp"`
	MaxCharacterLevel           uint32  `json:"maxCharacterLevel"`
	HPPerCharacterLevel         int32   `json:"hpPerCharacterLevel"`
	DamageBonusPerLevel         float64 `json:"damageBonusPerLevel"`
	UpgradeCostPerLevel         uint64  `json:"upgradeCostPerLevel"`
	MinCharacterSpeed           float32 `json:"minCharacterSpeed"`
	MinShieldRegenInterval      float32 `json:"minShieldRegenInterval"`
	InitialAccountCoins         uint64  `json:"initialAccountCoins"`

	TileSizePixels          float32 `json:"tileSizePixels"`
	TickRateHz              int     `json:"tickRateHz"`
	SnapshotRateHz          int     `json:"snapshotRateHz"`
	MaxInputBatchSize       int     `json:"maxInputBatchSize"`
	MaxInputsPerTick        int     `json:"maxInputsPerTick"`
	CollisionMaxIterations  int     `json:"collisionMaxIterations"`
	PickupInteractRadius     float32 `json:"pickupInteractRadius"`
	ResourceMagnetRadius     float32 `json:"resourceMagnetRadius"`
	ResourceMagnetSpeed      float32 `json:"resourceMagnetSpeed"`
	ResourceMagnetStartSpeed float32 `json:"resourceMagnetStartSpeed"`
	ResourceMagnetAccel      float32 `json:"resourceMagnetAccel"`
	ResourceCollectRadius    float32 `json:"resourceCollectRadius"`
	PickupPlacementRadius    float32 `json:"pickupPlacementRadius"`
	AutoAimMaxRange          float32 `json:"autoAimMaxRange"`
	MoveInputDeadzoneSq      float32 `json:"moveInputDeadzoneSq"`
	ShieldDamageReduction    float32 `json:"shieldDamageReduction"`
	RoomTransitionInvulnSec  float32 `json:"roomTransitionInvulnSec"`
	PlayerHitFlashSec        float32 `json:"playerHitFlashSec"`
	EnemyHitFlashSec         float32 `json:"enemyHitFlashSec"`
	WeaponSlotCount          int     `json:"weaponSlotCount"`
	PickupWeaponConfigBase   uint32  `json:"pickupWeaponConfigBase"`

	MaxRoomEnemiesCap           int     `json:"maxRoomEnemiesCap"`
	EliteHPMultiplier           float64 `json:"eliteHpMultiplier"`
	EliteDamageMultiplier       float64 `json:"eliteDamageMultiplier"`
	EnemySpawnGraceSec          float32 `json:"enemySpawnGraceSec"`
	PickupWeightHealth          int     `json:"pickupWeightHealth"`
	PickupWeightEnergy          int     `json:"pickupWeightEnergy"`
	NormalEnemyEnergyOrbMin     int     `json:"normalEnemyEnergyOrbMin"`
	NormalEnemyEnergyOrbMax     int     `json:"normalEnemyEnergyOrbMax"`
	EliteEnemyEnergyOrbMin      int     `json:"eliteEnemyEnergyOrbMin"`
	EliteEnemyEnergyOrbMax      int     `json:"eliteEnemyEnergyOrbMax"`
	BossEnergyOrbCount          int     `json:"bossEnergyOrbCount"`
	BossLargeGoldCount          int     `json:"bossLargeGoldCount"`
	ShopRestorePotionChance     float64 `json:"shopRestorePotionChance"`
	BossRestorePotionChance     float64 `json:"bossRestorePotionChance"`
	EnemyDropScatterNormal      float32 `json:"enemyDropScatterNormal"`
	EnemyDropScatterElite       float32 `json:"enemyDropScatterElite"`
	NormalEnemyEnergyDropChance float64 `json:"normalEnemyEnergyDropChance"`
	NormalEnemyGoldDropChance   float64 `json:"normalEnemyGoldDropChance"`
	EliteEnemyEnergyDropChance  float64 `json:"eliteEnemyEnergyDropChance"`
	EliteEnemyGoldDropChance    float64 `json:"eliteEnemyGoldDropChance"`
	RewardChestWeightResource   int     `json:"rewardChestWeightResource"`
	RewardChestWeightPotion     int     `json:"rewardChestWeightPotion"`
	RewardChestWeightWeapon     int     `json:"rewardChestWeightWeapon"`
	RewardChestEnergyMin        int     `json:"rewardChestEnergyMin"`
	RewardChestEnergyMax        int     `json:"rewardChestEnergyMax"`
	RewardChestGoldMin          int     `json:"rewardChestGoldMin"`
	RewardChestGoldMax          int     `json:"rewardChestGoldMax"`
	ChestLootScatterRadius      float32 `json:"chestLootScatterRadius"`
	SharedGoldDropDefault       bool    `json:"sharedGoldDropDefault"`

	CoinsPerRoomCleared       uint32 `json:"coinsPerRoomCleared"`
	CoinsVictoryBonus         uint32 `json:"coinsVictoryBonus"`
	CoinsPerNormalKill        uint32 `json:"coinsPerNormalKill"`
	CoinsPerEliteKill         uint32 `json:"coinsPerEliteKill"`
	CoinsPerBossKill          uint32 `json:"coinsPerBossKill"`
	CoinsGoldConvertDivisor   uint32 `json:"coinsGoldConvertDivisor"`
	CoinsVictoryAliveBonus    uint32 `json:"coinsVictoryAliveBonus"`
	CoinsSpeedrunThresholdSec uint32 `json:"coinsSpeedrunThresholdSec"`
	CoinsSpeedrunBonus        uint32 `json:"coinsSpeedrunBonus"`
	LegacyVictoryBaseCoins    uint32 `json:"legacyVictoryBaseCoins"`
	LegacyVictoryPerKillCoins uint32 `json:"legacyVictoryPerKillCoins"`
	LegacyDefeatBaseCoins     uint32 `json:"legacyDefeatBaseCoins"`
	LegacyDefeatPerKillCoins  uint32 `json:"legacyDefeatPerKillCoins"`

	MinPlayerPartySize      int     `json:"minPlayerPartySize"`
	MaxPlayerPartySize      int     `json:"maxPlayerPartySize"`
	MaxRoomPasswordBytes    int     `json:"maxRoomPasswordBytes"`
	MaxRoomChatRunes        int     `json:"maxRoomChatRunes"`
	LeaderboardDefaultLimit int     `json:"leaderboardDefaultLimit"`
	LeaderboardMaxLimit     int     `json:"leaderboardMaxLimit"`
	RoomLoadedTimeoutSec    float32 `json:"roomLoadedTimeoutSec"`

	// 以下阶梯养成参数为进程启动基线配置（不走 runtime config_registry 热更覆盖）。
	UpgradeCostLv2        uint64  `json:"upgradeCostLv2"`
	UpgradeCostLv3        uint64  `json:"upgradeCostLv3"`
	UpgradeCostLv4        uint64  `json:"upgradeCostLv4"`
	UpgradeCostLv5        uint64  `json:"upgradeCostLv5"`
	UpgradeCostLv6        uint64  `json:"upgradeCostLv6"`
	UpgradeCostLv7        uint64  `json:"upgradeCostLv7"`
	Lv2HPBonus            int32   `json:"lv2HpBonus"`
	Lv3ShieldBonus        int32   `json:"lv3ShieldBonus"`
	Lv4EnergyBonus        int32   `json:"lv4EnergyBonus"`
	Lv5SkillCooldownScale float32 `json:"lv5SkillCooldownScale"`
	Lv7DamageBonus        float64 `json:"lv7DamageBonus"`
	Lv7CritBonus          float32 `json:"lv7CritBonus"`
}

// ProjectileConfig 权威弹道碰撞与运动配置（由 Luban tbprojectileconfig.json 驱动）。
type ProjectileConfig struct {
	ID             uint32  `json:"id"`
	CodeName       string  `json:"codeName"`
	ColliderRadius float32 `json:"colliderRadius"`
	Speed          float32 `json:"speed"`
	Range          float32 `json:"range"`
}

// EnemyStatType 敌人特殊属性键（对齐 Luban __enums__.xlsx EnemyStatType，整型定点：计数/治疗量×1，连续量×1000）。
type EnemyStatType uint8

const (
	EnemyStatFixedScale float32 = 1000.0

	EnemyStatNone                   EnemyStatType = 0
	EnemyStatPreferredMinDist       EnemyStatType = 1
	EnemyStatPreferredMaxDist       EnemyStatType = 2
	EnemyStatKiteSpeedMult          EnemyStatType = 3
	EnemyStatBurstCount             EnemyStatType = 10
	EnemyStatBurstSpreadDeg         EnemyStatType = 11
	EnemyStatEliteBurstCount        EnemyStatType = 12
	EnemyStatEliteBurstSpreadDeg    EnemyStatType = 13
	EnemyStatSelfDestructRadius     EnemyStatType = 20
	EnemyStatHealRadius             EnemyStatType = 21
	EnemyStatHealAmount             EnemyStatType = 22
	EnemyStatSummonMaxCount         EnemyStatType = 23
	EnemyStatPhase2HpRatio          EnemyStatType = 30
	EnemyStatPhase2SpeedMult        EnemyStatType = 31
	EnemyStatPhase2CooldownScale    EnemyStatType = 32
	EnemyStatPhase2ShieldDurationMs EnemyStatType = 33
	EnemyStatPhase2BurstCount       EnemyStatType = 34
	EnemyStatPhase2BurstSpreadDeg   EnemyStatType = 35
	EnemyStatBossChargeSpeedMult    EnemyStatType = 36
	EnemyStatBossChargeDurationMs   EnemyStatType = 37
	EnemyStatBossRingShotCount      EnemyStatType = 38
	EnemyStatBossSpiralStepDeg      EnemyStatType = 39
	EnemyStatBossSpiralP1Count      EnemyStatType = 40
	EnemyStatBossSpiralP2Count      EnemyStatType = 41
)

// lubanEnemyStatMap 兼容 Luban JSON 导出的二维数组 [[key, val], ...] 与对象 {"key": val} 以及 null/空集合。
type lubanEnemyStatMap map[EnemyStatType]int32

func (m *lubanEnemyStatMap) UnmarshalJSON(data []byte) error {
	out := make(map[EnemyStatType]int32)
	trimmed := string(data)
	if len(trimmed) == 0 || trimmed == "null" {
		*m = out
		return nil
	}
	// 优先按 Luban 默认二维数组格式 [[k, v], ...] 解析
	var pairs [][]int32
	if err := json.Unmarshal(data, &pairs); err == nil {
		for _, pair := range pairs {
			if len(pair) != 2 {
				return fmt.Errorf("invalid specialStats pair length %d", len(pair))
			}
			if pair[0] < 0 || pair[0] > math.MaxUint8 {
				return fmt.Errorf("invalid EnemyStatType key %d", pair[0])
			}
			out[EnemyStatType(pair[0])] = pair[1]
		}
		*m = out
		return nil
	}
	// 回退按对象格式 {"k": v} 解析
	var obj map[string]int32
	if err := json.Unmarshal(data, &obj); err != nil {
		return fmt.Errorf("invalid specialStats json: %w", err)
	}
	for kStr, v := range obj {
		var k int32
		if _, err := fmt.Sscanf(kStr, "%d", &k); err != nil || k < 0 || k > math.MaxUint8 {
			return fmt.Errorf("invalid EnemyStatType key %q", kStr)
		}
		out[EnemyStatType(k)] = v
	}
	*m = out
	return nil
}

// PassiveStatType 被动天赋参数键（对齐 Luban __enums__.xlsx PassiveStatType，整型定点：计数/能量×1，时长/倍率×1000）。
type PassiveStatType uint8

const (
	PassiveStatFixedScale float32 = 1000.0

	PassiveStatNone                PassiveStatType = 0
	PassiveStatShieldBreakInvulnMs PassiveStatType = 1
	PassiveStatCritPierceBonus     PassiveStatType = 2
	PassiveStatEnergyRestore       PassiveStatType = 3
	PassiveStatPotionMult          PassiveStatType = 4
	PassiveStatShieldRegenDelayMs  PassiveStatType = 5
	PassiveStatMeleeRangeMult      PassiveStatType = 6
)

// lubanPassiveStatMap 兼容 Luban JSON 导出的二维数组 [[key, val], ...] 与对象 {"key": val} 以及 null/空集合。
type lubanPassiveStatMap map[PassiveStatType]int32

func (m *lubanPassiveStatMap) UnmarshalJSON(data []byte) error {
	out := make(map[PassiveStatType]int32)
	trimmed := string(data)
	if len(trimmed) == 0 || trimmed == "null" {
		*m = out
		return nil
	}
	var pairs [][]int32
	if err := json.Unmarshal(data, &pairs); err == nil {
		for _, pair := range pairs {
			if len(pair) != 2 {
				return fmt.Errorf("invalid passive stats pair length %d", len(pair))
			}
			if pair[0] < 0 || pair[0] > math.MaxUint8 {
				return fmt.Errorf("invalid PassiveStatType key %d", pair[0])
			}
			out[PassiveStatType(pair[0])] = pair[1]
		}
		*m = out
		return nil
	}
	var obj map[string]int32
	if err := json.Unmarshal(data, &obj); err != nil {
		return fmt.Errorf("invalid passive stats json: %w", err)
	}
	for kStr, v := range obj {
		var k int32
		if _, err := fmt.Sscanf(kStr, "%d", &k); err != nil || k < 0 || k > math.MaxUint8 {
			return fmt.Errorf("invalid PassiveStatType key %q", kStr)
		}
		out[PassiveStatType(k)] = v
	}
	*m = out
	return nil
}

// PassiveConfig 权威角色被动天赋配置（由 Luban tbpassiveconfig.json 驱动）。
type PassiveConfig struct {
	ID          uint32
	CodeName    string
	DisplayName string
	Description string
	Stats       map[PassiveStatType]int32
}

// StatInt32 读取整型计数/能量类被动参数（原值 ×1）。
func (c PassiveConfig) StatInt32(key PassiveStatType, defaultVal int32) int32 {
	if c.Stats == nil {
		return defaultVal
	}
	if v, ok := c.Stats[key]; ok {
		return v
	}
	return defaultVal
}

// StatInt 读取整型计数类被动参数（原值 ×1）。
func (c PassiveConfig) StatInt(key PassiveStatType, defaultVal int) int {
	return int(c.StatInt32(key, int32(defaultVal)))
}

// StatFixed 读取定点连续量被动参数（存储值 / 1000.0）。
func (c PassiveConfig) StatFixed(key PassiveStatType, defaultVal float32) float32 {
	if c.Stats == nil {
		return defaultVal
	}
	if v, ok := c.Stats[key]; ok {
		return float32(v) / PassiveStatFixedScale
	}
	return defaultVal
}

type lubanPassiveRow struct {
	ID          uint32              `json:"id"`
	CodeName    string              `json:"codeName"`
	DisplayName string              `json:"displayName"`
	Description string              `json:"description"`
	Stats       lubanPassiveStatMap `json:"stats"`
}

// SkillConfig 权威主动技能数值配置（由 Luban tbskillconfig.json 驱动）。
type SkillConfig struct {
	ID              uint32  `json:"id"`
	CodeName        string  `json:"codeName"`
	DisplayName     string  `json:"displayName"`
	CooldownSec     float32 `json:"cooldownSec"`
	EnergyCost      int32   `json:"energyCost"`
	DurationSec     float32 `json:"durationSec"`
	InvulnSec       float32 `json:"invulnSec"`
	DashDistance    float32 `json:"dashDistance"`
	DashSteps       int     `json:"dashSteps"`
	AOERadius       float32 `json:"aoeRadius"`
	BaseDamage      int32   `json:"baseDamage"`
	HealHP          int32   `json:"healHp"`
	HealShield      int32   `json:"healShield"`
	DamageReduction float32 `json:"damageReduction"`
}

// ItemConfig 权威拾取物/消耗品/资源球配置（由 Luban tbitemconfig.json 驱动）。
type ItemConfig struct {
	ID          uint32       `json:"id"`
	CodeName    string       `json:"codeName"`
	DisplayName string       `json:"displayName"`
	AutoMagnet  bool         `json:"autoMagnet"`
	ShopPrice   uint32       `json:"shopPrice"`
	Effects     []ItemEffect `json:"effects"`
}

// HasEffect 判断道具是否包含指定类型的效果。
func (c ItemConfig) HasEffect(t ItemEffectType) bool {
	for _, ef := range c.Effects {
		if ef.Type == t {
			return true
		}
	}
	return false
}

// EffectValue 返回道具中指定类型效果的累计数值，不含该效果时返回 0。
func (c ItemConfig) EffectValue(t ItemEffectType) int32 {
	var total int32
	for _, ef := range c.Effects {
		if ef.Type == t {
			total += ef.Value
		}
	}
	return total
}

// IsChest 判断道具是否为宝箱交互物。
func (c ItemConfig) IsChest() bool {
	return c.ChestEffectType() != ItemEffectNone
}

// ChestEffectType 返回道具对应的宝箱开启效果类型，非宝箱返回 ItemEffectNone。
func (c ItemConfig) ChestEffectType() ItemEffectType {
	for _, ef := range c.Effects {
		if ef.Type == ItemEffectOpenRewardChest || ef.Type == ItemEffectOpenWeaponChest {
			return ef.Type
		}
	}
	return ItemEffectNone
}

// DestructibleConfig 权威可破坏物/矿石配置（由 Luban tbdestructibleconfig.json 驱动）。
type DestructibleConfig struct {
	ID                   uint32  `json:"id"`
	CodeName             string  `json:"codeName"`
	DisplayName          string  `json:"displayName"`
	MaxHP                int32   `json:"maxHp"`
	ColliderRadius       float32 `json:"colliderRadius"`
	DropItemID           uint32  `json:"dropItemId"`
	ShatterDropItemID    uint32  `json:"shatterDropItemId"`
	HitDropThresholds    int     `json:"hitDropThresholds"`
	HitDropMin           int     `json:"hitDropMin"`
	HitDropMax           int     `json:"hitDropMax"`
	ShatterDropMin       int     `json:"shatterDropMin"`
	ShatterDropMax       int     `json:"shatterDropMax"`
	TotalDropMin         int     `json:"totalDropMin"`
	TotalDropMax         int     `json:"totalDropMax"`
	HitScatterRadius     float32 `json:"hitScatterRadius"`
	ShatterScatterRadius float32 `json:"shatterScatterRadius"`
}

type lubanWeaponRow struct {
	ID                 uint32  `json:"id"`
	CodeName           string  `json:"codeName"`
	DisplayName        string  `json:"displayName"`
	FireMode           uint8   `json:"fireMode"`
	Rarity             int32   `json:"rarity"`
	ShopPrice          uint32  `json:"shopPrice"`
	CooldownSec        float32 `json:"cooldownSec"`
	Damage             int32   `json:"damage"`
	ProjectileSpeed    float32 `json:"projectileSpeed"`
	Range              float32 `json:"range"`
	ProjectileRadius   float32 `json:"projectileRadius"`
	ProjectileConfigID uint32  `json:"projectileConfigId"`
	PelletCount        int     `json:"pelletCount"`
	SpreadDeg          float32 `json:"spreadDeg"`
	BurstCount         int     `json:"burstCount"`
	BurstIntervalSec   float32 `json:"burstIntervalSec"`
	PierceCount        int     `json:"pierceCount"`
	SplashRadius       float32 `json:"splashRadius"`
	EnergyCost         int32   `json:"energyCost"`
	MuzzleOffsetTiles  float32 `json:"muzzleOffsetTiles"`
	Description        string  `json:"description"`
	Category           uint8   `json:"category"`
	InaccuracyDeg      float32 `json:"inaccuracyDeg"`
	CritRate           float32 `json:"critRate"`
	BounceCount        int     `json:"bounceCount"`
	CanDestroyBullets  bool    `json:"canDestroyBullets"`
	MeleeArcDeg        float32 `json:"meleeArcDeg"`
	MeleeHalfWidth     float32 `json:"meleeHalfWidth"`
	LungeDistance      float32 `json:"lungeDistance"`
	KnockbackForce     float32 `json:"knockbackForce"`
	ChainRadius        float32 `json:"chainRadius"`
	HomingTurnRateDeg  float32 `json:"homingTurnRateDeg"`
	ChargeMaxSec       float32 `json:"chargeMaxSec"`
	ElementType        uint32  `json:"elementType"`
	SpecialValue       float32 `json:"specialValue"`
}

type lubanEnemyRow struct {
	ID                uint32            `json:"id"`
	CodeName          string            `json:"codeName"`
	DisplayName       string            `json:"displayName"`
	IsBoss            bool              `json:"isBoss"`
	MaxHP             int32             `json:"maxHp"`
	ColliderRadius    float32           `json:"colliderRadius"`
	Speed             float32           `json:"speed"`
	Damage            int32             `json:"damage"`
	AttackCooldownSec float32           `json:"attackCooldownSec"`
	AttackRange       float32           `json:"attackRange"`
	ProjectileID      uint32            `json:"projectileId"`
	SpecialStats      lubanEnemyStatMap `json:"specialStats"`
}

var (
	globalCfg             GlobalConfig
	weaponOrder           []uint32
	builtinWeapons        map[uint32]WeaponConfig
	projectileConfigs     map[uint32]ProjectileConfig
	skillConfigs          map[uint32]SkillConfig
	skillOrder            []uint32
	passiveConfigs        map[uint32]PassiveConfig
	passiveOrder          []uint32
	enemyConfigs          map[uint32]EnemyConfig
	enemyOrder            []uint32
	itemConfigs           map[uint32]ItemConfig
	itemOrder             []uint32
	destructibleConfigs   map[uint32]DestructibleConfig
	destructibleOrder     []uint32
	initiallyOwnedCharIDs []uint32

	// 由 Luban 表在 init() 中填充的对外只读业务变量（零硬编码默认值）。
	MaxCharacterLevel        uint32
	HPPerCharacterLevel      int32
	DamageBonusPerLevel      float64
	UpgradeCostPerLevel      uint64
	PickupConfigWeaponBase    uint32
	PickupInteractRadius      float32
	PickupHealthAmount        int32
	PickupHealthLargeAmount   int32
	PickupEnergySmallAmount   int32
	PickupEnergyLargeAmount   int32
	PickupRestoreHealthAmount int32
	PickupRestoreEnergyAmount int32
	PickupSmallGoldAmount     uint32
	PickupLargeGoldAmount     uint32
	PickupEnergyOrbAmount     int32
	ResourceMagnetRadius      float32
	ResourceMagnetSpeed       float32
	ResourceMagnetStartSpeed  float32
	ResourceMagnetAccel       float32
	ResourceCollectRadius     float32
	DefaultOreMaxHP          int32
	DefaultOreRadius         float32
	MaxInputBatchSize        int
	DefaultTickRate          int
	DefaultSnapshotRate      int
	DefaultRoomLoadedTimeout time.Duration
	DefaultMoveSpeed         float32
	DefaultPlayerRadius      float32
	DefaultPlayerHP          int32
	DefaultPlayerConfigID    uint32
	DefaultPlayerWeaponID    uint32
	DefaultPlayerSkillID     uint32
	maxInputsPerTick         int
	maxInputBudget           int
	maxRoomEnemiesCap        int
)

func init() {
	g, err := parseGlobalTable(globalTableJSON)
	if err != nil {
		panic(fmt.Sprintf("world: failed to load embedded tbglobalconfig.json: %v", err))
	}
	globalCfg = g

	skills, sOrder, err := parseSkillTable(skillTableJSON)
	if err != nil {
		panic(fmt.Sprintf("world: failed to load embedded tbskillconfig.json: %v", err))
	}
	skillConfigs = skills
	skillOrder = sOrder

	passives, pOrder, err := parsePassiveTable(passiveTableJSON)
	if err != nil {
		panic(fmt.Sprintf("world: failed to load embedded tbpassiveconfig.json: %v", err))
	}
	passiveConfigs = passives
	passiveOrder = pOrder

	chars, charOrder, err := parseCharacterStatsTable(characterStatsTableJSON)
	if err != nil {
		panic(fmt.Sprintf("world: failed to load embedded tbcharacterstatsconfig.json: %v", err))
	}
	builtinCharacters = chars
	characterOrder = charOrder
	for _, id := range charOrder {
		if chars[id].InitiallyOwned {
			initiallyOwnedCharIDs = append(initiallyOwnedCharIDs, id)
		}
	}
	if len(initiallyOwnedCharIDs) == 0 {
		panic("world: tbcharacterstatsconfig.json must have at least one initiallyOwned character")
	}

	projs, err := parseProjectileTable(projectileTableJSON)
	if err != nil {
		panic(fmt.Sprintf("world: failed to load embedded tbprojectileconfig.json: %v", err))
	}
	projectileConfigs = projs

	weapons, wOrder, err := parseWeaponTable(weaponTableJSON)
	if err != nil {
		panic(fmt.Sprintf("world: failed to load embedded tbweaponconfig.json: %v", err))
	}
	builtinWeapons = weapons
	weaponOrder = wOrder

	enemies, eOrder, err := parseEnemyTable(enemyTableJSON)
	if err != nil {
		panic(fmt.Sprintf("world: failed to load embedded tbenemyconfig.json: %v", err))
	}
	enemyConfigs = enemies
	enemyOrder = eOrder

	items, iOrder, err := parseItemTable(itemTableJSON)
	if err != nil {
		panic(fmt.Sprintf("world: failed to load embedded tbitemconfig.json: %v", err))
	}
	itemConfigs = items
	itemOrder = iOrder

	dests, dOrder, err := parseDestructibleTable(destructibleTableJSON)
	if err != nil {
		panic(fmt.Sprintf("world: failed to load embedded tbdestructibleconfig.json: %v", err))
	}
	destructibleConfigs = dests
	destructibleOrder = dOrder

	// 校验关键跨表外键存在性（失败即 panic，杜绝运行期隐式回退）。
	if _, ok := builtinCharacters[g.DefaultCharacterID]; !ok {
		panic(fmt.Sprintf("world: defaultCharacterId=%d not found in tbcharacterstatsconfig.json", g.DefaultCharacterID))
	}
	if _, ok := builtinWeapons[g.DefaultWeaponID]; !ok {
		panic(fmt.Sprintf("world: defaultWeaponId=%d not found in tbweaponconfig.json", g.DefaultWeaponID))
	}
	if _, ok := skillConfigs[g.DefaultSkillID]; !ok {
		panic(fmt.Sprintf("world: defaultSkillId=%d not found in tbskillconfig.json", g.DefaultSkillID))
	}
	for _, id := range dOrder {
		d := dests[id]
		if _, ok := itemConfigs[d.DropItemID]; !ok {
			panic(fmt.Sprintf("world: destructible id=%d dropItemId=%d not found in tbitemconfig.json", d.ID, d.DropItemID))
		}
		if _, ok := itemConfigs[d.ShatterDropItemID]; !ok {
			panic(fmt.Sprintf("world: destructible id=%d shatterDropItemId=%d not found in tbitemconfig.json", d.ID, d.ShatterDropItemID))
		}
	}

	// 同步对外只读业务变量（全部源自 Luban 表）。
	MaxCharacterLevel = g.MaxCharacterLevel
	HPPerCharacterLevel = g.HPPerCharacterLevel
	DamageBonusPerLevel = g.DamageBonusPerLevel
	UpgradeCostPerLevel = g.UpgradeCostPerLevel
	PickupConfigWeaponBase = g.PickupWeaponConfigBase
	PickupInteractRadius = g.PickupInteractRadius
	ResourceMagnetRadius = g.ResourceMagnetRadius
	ResourceMagnetSpeed = g.ResourceMagnetSpeed
	ResourceMagnetStartSpeed = g.ResourceMagnetStartSpeed
	ResourceMagnetAccel = g.ResourceMagnetAccel
	ResourceCollectRadius = g.ResourceCollectRadius
	MaxInputBatchSize = g.MaxInputBatchSize
	DefaultTickRate = g.TickRateHz
	DefaultSnapshotRate = g.SnapshotRateHz
	DefaultRoomLoadedTimeout = time.Duration(math.Round(float64(g.RoomLoadedTimeoutSec) * float64(time.Second)))
	DefaultMoveSpeed = g.DefaultPlayerMoveSpeed
	DefaultPlayerRadius = g.DefaultPlayerColliderRadius
	DefaultPlayerHP = g.DefaultPlayerMaxHP
	DefaultPlayerConfigID = g.DefaultCharacterID
	DefaultPlayerWeaponID = g.DefaultWeaponID
	DefaultPlayerSkillID = g.DefaultSkillID
	maxInputsPerTick = g.MaxInputsPerTick
	maxInputBudget = g.MaxInputsPerTick
	maxRoomEnemiesCap = g.MaxRoomEnemiesCap

	PickupHealthAmount = mustItem(PickupConfigSmallHealth).EffectValue(ItemEffectRestoreHealth)
	PickupHealthLargeAmount = mustItem(PickupConfigLargeHealth).EffectValue(ItemEffectRestoreHealth)
	PickupEnergySmallAmount = mustItem(PickupConfigSmallEnergy).EffectValue(ItemEffectRestoreEnergy)
	PickupEnergyLargeAmount = mustItem(PickupConfigLargeEnergy).EffectValue(ItemEffectRestoreEnergy)
	PickupRestoreHealthAmount = mustItem(PickupConfigRestorePotion).EffectValue(ItemEffectRestoreHealth)
	PickupRestoreEnergyAmount = mustItem(PickupConfigRestorePotion).EffectValue(ItemEffectRestoreEnergy)
	PickupSmallGoldAmount = uint32(mustItem(PickupConfigSmallGold).EffectValue(ItemEffectAddGold))
	PickupLargeGoldAmount = uint32(mustItem(PickupConfigLargeGold).EffectValue(ItemEffectAddGold))
	PickupEnergyOrbAmount = mustItem(PickupConfigEnergyOrb).EffectValue(ItemEffectRestoreEnergy)
	if rc := mustItem(PickupConfigRewardChest); !rc.HasEffect(ItemEffectOpenRewardChest) {
		panic(fmt.Sprintf("world: item id=%d missing effect %d (effects=%+v)", rc.ID, ItemEffectOpenRewardChest, rc.Effects))
	}
	if wc := mustItem(PickupConfigWeaponChest); !wc.HasEffect(ItemEffectOpenWeaponChest) {
		panic(fmt.Sprintf("world: item id=%d missing effect %d (effects=%+v)", wc.ID, ItemEffectOpenWeaponChest, wc.Effects))
	}

	goldOre := mustDestructible(DestructibleConfigGoldOre)
	DefaultOreMaxHP = goldOre.MaxHP
	DefaultOreRadius = goldOre.ColliderRadius

	// 初始化不可变配置注册表基线（必须在 Luban 表全部装载后、initBuiltinMaps 之前）。
	initDefaultConfigRegistry()

	// 在 Luban 全局变量（尤其是 PickupConfigWeaponBase）装载完成后构建内置地图表。
	initBuiltinMaps()
}

func mustItem(id uint32) ItemConfig {
	it, ok := itemConfigs[id]
	if !ok {
		panic(fmt.Sprintf("world: required item id=%d missing from tbitemconfig.json", id))
	}
	return it
}

func mustDestructible(id uint32) DestructibleConfig {
	d, ok := destructibleConfigs[id]
	if !ok {
		panic(fmt.Sprintf("world: required destructible id=%d missing from tbdestructibleconfig.json", id))
	}
	return d
}

// Global 返回已加载的权威全局配置。
func Global() GlobalConfig { return globalCfg }

// InitiallyOwnedCharacterIDs 返回新账号初始自动拥有的角色 ID 列表（升序）。
func InitiallyOwnedCharacterIDs() []uint32 {
	return append([]uint32(nil), initiallyOwnedCharIDs...)
}

// GetProjectileConfig 按弹道 ID 查询配置。
func GetProjectileConfig(id uint32) (ProjectileConfig, bool) {
	c, ok := projectileConfigs[id]
	return c, ok
}

// GetSkillConfig 按技能 ID 查询配置。
func GetSkillConfig(id uint32) (SkillConfig, bool) {
	c, ok := skillConfigs[id]
	return c, ok
}

// AllSkills 按 ID 升序返回全部技能配置。
func AllSkills() []SkillConfig {
	out := make([]SkillConfig, 0, len(skillOrder))
	for _, id := range skillOrder {
		out = append(out, skillConfigs[id])
	}
	return out
}

// GetPassiveConfig 按被动天赋 ID 查询配置。
func GetPassiveConfig(id uint32) (PassiveConfig, bool) {
	c, ok := passiveConfigs[id]
	return c, ok
}

// AllPassives 按 ID 升序返回全部被动天赋配置。
func AllPassives() []PassiveConfig {
	out := make([]PassiveConfig, 0, len(passiveOrder))
	for _, id := range passiveOrder {
		out = append(out, passiveConfigs[id])
	}
	return out
}

func passiveStatInt32(passiveID uint32, key PassiveStatType, defaultVal int32) int32 {
	if p, ok := passiveConfigs[passiveID]; ok {
		return p.StatInt32(key, defaultVal)
	}
	return defaultVal
}

func passiveStatInt(passiveID uint32, key PassiveStatType, defaultVal int) int {
	return int(passiveStatInt32(passiveID, key, int32(defaultVal)))
}

func passiveStatFixed(passiveID uint32, key PassiveStatType, defaultVal float32) float32 {
	if p, ok := passiveConfigs[passiveID]; ok {
		return p.StatFixed(key, defaultVal)
	}
	return defaultVal
}

// GetEnemyConfig 按 ID 查询敌人/Boss 配置（优先读取当前生效配置快照）。
func GetEnemyConfig(id uint32) (EnemyConfig, bool) {
	if defaultConfigRegistry != nil {
		if snap := defaultConfigRegistry.Current(); snap != nil {
			return snap.EnemySpec(id)
		}
	}
	c, ok := enemyConfigs[id]
	return c, ok
}

// AllEnemies 按 ID 升序返回全部敌人与 Boss 配置（优先读取当前生效配置快照）。
func AllEnemies() []EnemyConfig {
	if defaultConfigRegistry != nil {
		if snap := defaultConfigRegistry.Current(); snap != nil {
			out := make([]EnemyConfig, 0, len(snap.EnemyOrder))
			for _, id := range snap.EnemyOrder {
				if e, ok := snap.EnemySpec(id); ok {
					out = append(out, e)
				}
			}
			return out
		}
	}
	out := make([]EnemyConfig, 0, len(enemyOrder))
	for _, id := range enemyOrder {
		out = append(out, enemyConfigs[id])
	}
	return out
}

// GetItemConfig 按 ID 查询拾取物/消耗品配置（优先读取当前生效配置快照）。
func GetItemConfig(id uint32) (ItemConfig, bool) {
	if defaultConfigRegistry != nil {
		if snap := defaultConfigRegistry.Current(); snap != nil {
			return snap.ItemSpec(id)
		}
	}
	c, ok := itemConfigs[id]
	return c, ok
}

// AllItems 按 ID 升序返回全部拾取物配置（优先读取当前生效配置快照）。
func AllItems() []ItemConfig {
	if defaultConfigRegistry != nil {
		if snap := defaultConfigRegistry.Current(); snap != nil {
			out := make([]ItemConfig, 0, len(snap.ItemOrder))
			for _, id := range snap.ItemOrder {
				if it, ok := snap.ItemSpec(id); ok {
					out = append(out, it)
				}
			}
			return out
		}
	}
	out := make([]ItemConfig, 0, len(itemOrder))
	for _, id := range itemOrder {
		out = append(out, itemConfigs[id])
	}
	return out
}

// GetDestructibleConfig 按 ID 查询可破坏物/矿石配置。
func GetDestructibleConfig(id uint32) (DestructibleConfig, bool) {
	c, ok := destructibleConfigs[id]
	return c, ok
}

// AllDestructibles 按 ID 升序返回全部可破坏物配置。
func AllDestructibles() []DestructibleConfig {
	out := make([]DestructibleConfig, 0, len(destructibleOrder))
	for _, id := range destructibleOrder {
		out = append(out, destructibleConfigs[id])
	}
	return out
}

func isValidPositiveFloat32(v float32) bool {
	return v > 0 && !math.IsNaN(float64(v)) && !math.IsInf(float64(v), 0)
}

func isValidNonNegFloat32(v float32) bool {
	return v >= 0 && !math.IsNaN(float64(v)) && !math.IsInf(float64(v), 0)
}

func isValidProbFloat64(v float64) bool {
	return v >= 0 && v <= 1 && !math.IsNaN(v) && !math.IsInf(v, 0)
}

func parseGlobalTable(raw []byte) (GlobalConfig, error) {
	var rows []GlobalConfig
	if err := json.Unmarshal(raw, &rows); err != nil {
		return GlobalConfig{}, err
	}
	if len(rows) != 1 {
		return GlobalConfig{}, fmt.Errorf("expected exactly 1 global config row, got %d", len(rows))
	}
	g := rows[0]
	if g.MaxCharacterLevel == 0 || g.TickRateHz <= 0 || g.SnapshotRateHz <= 0 || g.CollisionMaxIterations <= 0 {
		return GlobalConfig{}, fmt.Errorf("invalid global config core bounds")
	}
	if !isValidPositiveFloat32(g.DefaultPlayerMoveSpeed) || !isValidPositiveFloat32(g.DefaultPlayerColliderRadius) {
		return GlobalConfig{}, fmt.Errorf("invalid global player speed/radius")
	}
	if !isValidPositiveFloat32(g.PickupInteractRadius) || !isValidPositiveFloat32(g.ResourceMagnetRadius) ||
		!isValidPositiveFloat32(g.ResourceMagnetSpeed) || !isValidPositiveFloat32(g.ResourceMagnetStartSpeed) ||
		g.ResourceMagnetStartSpeed > g.ResourceMagnetSpeed || !isValidPositiveFloat32(g.ResourceMagnetAccel) ||
		!isValidPositiveFloat32(g.ResourceCollectRadius) || g.ResourceCollectRadius > g.ResourceMagnetRadius {
		return GlobalConfig{}, fmt.Errorf("invalid global pickup/magnet bounds")
	}
	if g.PickupWeightHealth < 0 || g.PickupWeightEnergy < 0 || g.PickupWeightHealth+g.PickupWeightEnergy <= 0 {
		return GlobalConfig{}, fmt.Errorf("invalid pickup weights: health=%d energy=%d", g.PickupWeightHealth, g.PickupWeightEnergy)
	}
	if g.NormalEnemyEnergyOrbMin < 0 || g.NormalEnemyEnergyOrbMax < g.NormalEnemyEnergyOrbMin ||
		g.EliteEnemyEnergyOrbMin < 0 || g.EliteEnemyEnergyOrbMax < g.EliteEnemyEnergyOrbMin ||
		g.BossEnergyOrbCount < 0 || g.BossLargeGoldCount < 0 {
		return GlobalConfig{}, fmt.Errorf("invalid enemy/boss drop count bounds")
	}
	if !isValidProbFloat64(g.NormalEnemyEnergyDropChance) || !isValidProbFloat64(g.NormalEnemyGoldDropChance) ||
		!isValidProbFloat64(g.EliteEnemyEnergyDropChance) || !isValidProbFloat64(g.EliteEnemyGoldDropChance) ||
		!isValidProbFloat64(g.ShopRestorePotionChance) || !isValidProbFloat64(g.BossRestorePotionChance) {
		return GlobalConfig{}, fmt.Errorf("invalid drop/shop chance bounds")
	}
	if g.RewardChestWeightResource < 0 || g.RewardChestWeightPotion < 0 || g.RewardChestWeightWeapon < 0 ||
		g.RewardChestWeightResource+g.RewardChestWeightPotion+g.RewardChestWeightWeapon <= 0 {
		return GlobalConfig{}, fmt.Errorf("invalid reward chest weights: resource=%d potion=%d weapon=%d",
			g.RewardChestWeightResource, g.RewardChestWeightPotion, g.RewardChestWeightWeapon)
	}
	if g.RewardChestEnergyMin < 0 || g.RewardChestEnergyMax < g.RewardChestEnergyMin ||
		g.RewardChestGoldMin < 0 || g.RewardChestGoldMax < g.RewardChestGoldMin {
		return GlobalConfig{}, fmt.Errorf("invalid reward chest drop count bounds: energy=[%d,%d] gold=[%d,%d]",
			g.RewardChestEnergyMin, g.RewardChestEnergyMax, g.RewardChestGoldMin, g.RewardChestGoldMax)
	}
	if !isValidNonNegFloat32(g.ChestLootScatterRadius) {
		return GlobalConfig{}, fmt.Errorf("invalid chestLootScatterRadius=%v", g.ChestLootScatterRadius)
	}
	if g.CoinsGoldConvertDivisor == 0 {
		return GlobalConfig{}, fmt.Errorf("coinsGoldConvertDivisor must be > 0")
	}
	if g.MaxPlayerPartySize <= 0 || g.LeaderboardDefaultLimit <= 0 || g.LeaderboardMaxLimit < g.LeaderboardDefaultLimit {
		return GlobalConfig{}, fmt.Errorf("invalid party/leaderboard limits")
	}
	if g.UpgradeCostLv2 == 0 || g.UpgradeCostLv3 == 0 || g.UpgradeCostLv4 == 0 ||
		g.UpgradeCostLv5 == 0 || g.UpgradeCostLv6 == 0 || g.UpgradeCostLv7 == 0 {
		return GlobalConfig{}, fmt.Errorf("invalid upgrade cost table: upgradeCostLv2..Lv7 must be > 0")
	}
	if g.Lv2HPBonus < 0 || g.Lv3ShieldBonus < 0 || g.Lv4EnergyBonus < 0 {
		return GlobalConfig{}, fmt.Errorf("invalid lv2..lv4 stat bonuses")
	}
	if !isValidPositiveFloat32(g.Lv5SkillCooldownScale) || g.Lv5SkillCooldownScale > 1.0 {
		return GlobalConfig{}, fmt.Errorf("invalid lv5SkillCooldownScale=%v (must be in (0, 1])", g.Lv5SkillCooldownScale)
	}
	if g.Lv7DamageBonus < 0 || math.IsNaN(g.Lv7DamageBonus) || math.IsInf(g.Lv7DamageBonus, 0) {
		return GlobalConfig{}, fmt.Errorf("invalid lv7DamageBonus=%v", g.Lv7DamageBonus)
	}
	if !isValidNonNegFloat32(g.Lv7CritBonus) || g.Lv7CritBonus > 1.0 {
		return GlobalConfig{}, fmt.Errorf("invalid lv7CritBonus=%v (must be in [0, 1])", g.Lv7CritBonus)
	}
	return g, nil
}

func parseProjectileTable(raw []byte) (map[uint32]ProjectileConfig, error) {
	var rows []ProjectileConfig
	if err := json.Unmarshal(raw, &rows); err != nil {
		return nil, err
	}
	if len(rows) == 0 {
		return nil, fmt.Errorf("projectile table is empty")
	}
	out := make(map[uint32]ProjectileConfig, len(rows))
	for _, r := range rows {
		if r.ID == 0 {
			return nil, fmt.Errorf("invalid projectile id=0")
		}
		if _, dup := out[r.ID]; dup {
			return nil, fmt.Errorf("duplicate projectile id=%d", r.ID)
		}
		if !isValidPositiveFloat32(r.ColliderRadius) {
			return nil, fmt.Errorf("projectile id=%d: invalid colliderRadius=%v", r.ID, r.ColliderRadius)
		}
		if !isValidPositiveFloat32(r.Speed) || !isValidPositiveFloat32(r.Range) {
			return nil, fmt.Errorf("projectile id=%d: invalid speed=%v range=%v", r.ID, r.Speed, r.Range)
		}
		out[r.ID] = r
	}
	return out, nil
}

func parseWeaponTable(raw []byte) (map[uint32]WeaponConfig, []uint32, error) {
	var rows []lubanWeaponRow
	if err := json.Unmarshal(raw, &rows); err != nil {
		return nil, nil, err
	}
	if len(rows) == 0 {
		return nil, nil, fmt.Errorf("weapon table is empty")
	}
	out := make(map[uint32]WeaponConfig, len(rows))
	order := make([]uint32, 0, len(rows))
	for _, r := range rows {
		if r.ID == 0 {
			return nil, nil, fmt.Errorf("invalid weapon id=0")
		}
		if _, dup := out[r.ID]; dup {
			return nil, nil, fmt.Errorf("duplicate weapon id=%d", r.ID)
		}
		if r.Category != uint8(WeaponCategoryRanged) && r.Category != uint8(WeaponCategoryMelee) {
			return nil, nil, fmt.Errorf("weapon id=%d: invalid category=%d", r.ID, r.Category)
		}
		if r.FireMode > uint8(FireFlareMark) {
			return nil, nil, fmt.Errorf("weapon id=%d: invalid fireMode=%d", r.ID, r.FireMode)
		}
		isMelee := WeaponCategory(r.Category) == WeaponCategoryMelee
		if r.Damage <= 0 || !isValidPositiveFloat32(r.CooldownSec) || !isValidPositiveFloat32(r.Range) {
			return nil, nil, fmt.Errorf("weapon id=%d: invalid combat stats", r.ID)
		}
		if isMelee {
			if !isValidNonNegFloat32(r.ProjectileSpeed) || r.ProjectileSpeed != 0 || r.ProjectileConfigID != 0 {
				return nil, nil, fmt.Errorf("weapon id=%d: melee weapon requires projectileSpeed=0 and projectileConfigId=0", r.ID)
			}
			if r.EnergyCost < 0 || r.PelletCount < 0 || r.PierceCount < 1 {
				return nil, nil, fmt.Errorf("weapon id=%d: invalid melee energy/pellet/pierce", r.ID)
			}
		} else {
			isBeam := FireMode(r.FireMode) == FireBeam
			if isBeam {
				if !isValidNonNegFloat32(r.ProjectileSpeed) || r.ProjectileConfigID == 0 {
					return nil, nil, fmt.Errorf("weapon id=%d: invalid beam projectile stats", r.ID)
				}
			} else if !isValidPositiveFloat32(r.ProjectileSpeed) || r.ProjectileConfigID == 0 {
				return nil, nil, fmt.Errorf("weapon id=%d: invalid ranged projectile stats", r.ID)
			}
			if r.EnergyCost < 0 || r.PelletCount < 1 || r.PierceCount < 1 {
				return nil, nil, fmt.Errorf("weapon id=%d: invalid energy/pellet/pierce", r.ID)
			}
		}
		if !isValidNonNegFloat32(r.InaccuracyDeg) || r.InaccuracyDeg > 360 {
			return nil, nil, fmt.Errorf("weapon id=%d: invalid inaccuracyDeg=%v", r.ID, r.InaccuracyDeg)
		}
		if !isValidNonNegFloat32(r.CritRate) || r.CritRate > 1 {
			return nil, nil, fmt.Errorf("weapon id=%d: invalid critRate=%v", r.ID, r.CritRate)
		}
		if r.BounceCount < 0 ||
			!isValidNonNegFloat32(r.MeleeArcDeg) || r.MeleeArcDeg > 360 ||
			!isValidNonNegFloat32(r.MeleeHalfWidth) ||
			!isValidNonNegFloat32(r.LungeDistance) ||
			!isValidNonNegFloat32(r.KnockbackForce) ||
			!isValidNonNegFloat32(r.ChainRadius) ||
			!isValidNonNegFloat32(r.HomingTurnRateDeg) ||
			!isValidNonNegFloat32(r.ChargeMaxSec) || r.ChargeMaxSec > WeaponChargeMaxSecMax ||
			r.ElementType > WeaponElementMaskMax ||
			!isValidNonNegFloat32(r.SpecialValue) || r.SpecialValue > WeaponSpecialValueMax {
			return nil, nil, fmt.Errorf("weapon id=%d: invalid extended combat stats", r.ID)
		}
		if FireMode(r.FireMode) == FireCharge && !isValidPositiveFloat32(r.ChargeMaxSec) {
			return nil, nil, fmt.Errorf("weapon id=%d: charge weapon requires chargeMaxSec > 0", r.ID)
		}
		out[r.ID] = WeaponConfig{
			ID:                r.ID,
			Name:              r.CodeName,
			DisplayName:       r.DisplayName,
			Description:       r.Description,
			Category:          WeaponCategory(r.Category),
			Mode:              FireMode(r.FireMode),
			Rarity:            r.Rarity,
			ShopPrice:         r.ShopPrice,
			CooldownSec:       r.CooldownSec,
			Damage:            r.Damage,
			ProjSpeed:         r.ProjectileSpeed,
			Range:             r.Range,
			ProjRadius:        r.ProjectileRadius,
			ProjConfigID:      r.ProjectileConfigID,
			PelletCount:       r.PelletCount,
			SpreadDeg:         r.SpreadDeg,
			InaccuracyDeg:     r.InaccuracyDeg,
			CritRate:          r.CritRate,
			BurstCount:        r.BurstCount,
			BurstInterval:     r.BurstIntervalSec,
			PierceCount:       r.PierceCount,
			SplashRadius:      r.SplashRadius,
			EnergyCost:        r.EnergyCost,
			MuzzleOffsetTiles: r.MuzzleOffsetTiles,
			BounceCount:       r.BounceCount,
			CanDestroyBullets: r.CanDestroyBullets,
			MeleeArcDeg:       r.MeleeArcDeg,
			MeleeHalfWidth:    r.MeleeHalfWidth,
			LungeDistance:     r.LungeDistance,
			KnockbackForce:    r.KnockbackForce,
			ChainRadius:       r.ChainRadius,
			HomingTurnRateDeg: r.HomingTurnRateDeg,
			ChargeMaxSec:      r.ChargeMaxSec,
			ElementType:       r.ElementType,
			SpecialValue:      r.SpecialValue,
		}
		order = append(order, r.ID)
	}
	sort.Slice(order, func(i, j int) bool { return order[i] < order[j] })
	return out, order, nil
}

func parseSkillTable(raw []byte) (map[uint32]SkillConfig, []uint32, error) {
	var rows []SkillConfig
	if err := json.Unmarshal(raw, &rows); err != nil {
		return nil, nil, err
	}
	if len(rows) == 0 {
		return nil, nil, fmt.Errorf("skill table is empty")
	}
	out := make(map[uint32]SkillConfig, len(rows))
	order := make([]uint32, 0, len(rows))
	for _, r := range rows {
		if r.ID == 0 {
			return nil, nil, fmt.Errorf("invalid skill id=0")
		}
		if _, dup := out[r.ID]; dup {
			return nil, nil, fmt.Errorf("duplicate skill id=%d", r.ID)
		}
		if !isValidPositiveFloat32(r.CooldownSec) || r.EnergyCost < 0 {
			return nil, nil, fmt.Errorf("skill id=%d: invalid cooldown/energyCost", r.ID)
		}
		out[r.ID] = r
		order = append(order, r.ID)
	}
	sort.Slice(order, func(i, j int) bool { return order[i] < order[j] })
	return out, order, nil
}

func parsePassiveTable(raw []byte) (map[uint32]PassiveConfig, []uint32, error) {
	var rows []lubanPassiveRow
	if err := json.Unmarshal(raw, &rows); err != nil {
		return nil, nil, err
	}
	if len(rows) == 0 {
		return nil, nil, fmt.Errorf("passive table is empty")
	}
	out := make(map[uint32]PassiveConfig, len(rows))
	order := make([]uint32, 0, len(rows))
	for _, r := range rows {
		if r.ID == 0 {
			return nil, nil, fmt.Errorf("invalid passive id=0")
		}
		if _, dup := out[r.ID]; dup {
			return nil, nil, fmt.Errorf("duplicate passive id=%d", r.ID)
		}
		statsCopy := make(map[PassiveStatType]int32, len(r.Stats))
		for k, v := range r.Stats {
			statsCopy[k] = v
		}
		out[r.ID] = PassiveConfig{
			ID:          r.ID,
			CodeName:    r.CodeName,
			DisplayName: r.DisplayName,
			Description: r.Description,
			Stats:       statsCopy,
		}
		order = append(order, r.ID)
	}
	sort.Slice(order, func(i, j int) bool { return order[i] < order[j] })
	return out, order, nil
}

func parseEnemyTable(raw []byte) (map[uint32]EnemyConfig, []uint32, error) {
	var rows []lubanEnemyRow
	if err := json.Unmarshal(raw, &rows); err != nil {
		return nil, nil, err
	}
	if len(rows) == 0 {
		return nil, nil, fmt.Errorf("enemy table is empty")
	}
	out := make(map[uint32]EnemyConfig, len(rows))
	order := make([]uint32, 0, len(rows))
	for _, r := range rows {
		if r.ID == 0 {
			return nil, nil, fmt.Errorf("invalid enemy id=0")
		}
		if _, dup := out[r.ID]; dup {
			return nil, nil, fmt.Errorf("duplicate enemy id=%d", r.ID)
		}
		if r.MaxHP <= 0 || !isValidPositiveFloat32(r.ColliderRadius) || !isValidNonNegFloat32(r.Speed) || !isValidPositiveFloat32(r.AttackCooldownSec) {
			return nil, nil, fmt.Errorf("enemy id=%d: invalid stats", r.ID)
		}
		if r.ProjectileID != 0 {
			if _, ok := projectileConfigs[r.ProjectileID]; !ok {
				return nil, nil, fmt.Errorf("enemy id=%d: projectileId=%d not found in tbprojectileconfig.json", r.ID, r.ProjectileID)
			}
		}
		statsCopy := make(map[EnemyStatType]int32, len(r.SpecialStats))
		for k, v := range r.SpecialStats {
			statsCopy[k] = v
		}
		out[r.ID] = EnemyConfig{
			ConfigID:     r.ID,
			CodeName:     r.CodeName,
			DisplayName:  r.DisplayName,
			IsBoss:       r.IsBoss,
			MaxHP:        r.MaxHP,
			Radius:       r.ColliderRadius,
			MoveSpeed:    r.Speed,
			Damage:       r.Damage,
			AttackCD:     r.AttackCooldownSec,
			AttackRange:  r.AttackRange,
			ProjConfigID: r.ProjectileID,
			SpecialStats: statsCopy,
		}
		order = append(order, r.ID)
	}
	sort.Slice(order, func(i, j int) bool { return order[i] < order[j] })
	return out, order, nil
}

func parseItemTable(raw []byte) (map[uint32]ItemConfig, []uint32, error) {
	var rows []ItemConfig
	if err := json.Unmarshal(raw, &rows); err != nil {
		return nil, nil, err
	}
	if len(rows) == 0 {
		return nil, nil, fmt.Errorf("item table is empty")
	}
	out := make(map[uint32]ItemConfig, len(rows))
	order := make([]uint32, 0, len(rows))
	for _, r := range rows {
		if r.ID == 0 {
			return nil, nil, fmt.Errorf("invalid item id=0")
		}
		if _, dup := out[r.ID]; dup {
			return nil, nil, fmt.Errorf("duplicate item id=%d", r.ID)
		}
		if len(r.Effects) == 0 {
			return nil, nil, fmt.Errorf("item id=%d: effects must not be empty", r.ID)
		}
		var hasChest bool
		for idx, ef := range r.Effects {
			switch ef.Type {
			case ItemEffectRestoreHealth, ItemEffectRestoreEnergy, ItemEffectAddGold:
				if ef.Value <= 0 {
					return nil, nil, fmt.Errorf("item id=%d: effect[%d] type=%d requires positive value, got %d", r.ID, idx, ef.Type, ef.Value)
				}
			case ItemEffectOpenRewardChest, ItemEffectOpenWeaponChest:
				hasChest = true
				if r.AutoMagnet {
					return nil, nil, fmt.Errorf("item id=%d: chest item must not have autoMagnet=true", r.ID)
				}
				if ef.Value < 0 {
					return nil, nil, fmt.Errorf("item id=%d: invalid chest effect[%d] value=%d", r.ID, idx, ef.Value)
				}
			default:
				return nil, nil, fmt.Errorf("item id=%d: unsupported effect[%d] type=%d", r.ID, idx, ef.Type)
			}
		}
		if hasChest && len(r.Effects) != 1 {
			return nil, nil, fmt.Errorf("item id=%d: chest item must have exactly 1 effect, got %d", r.ID, len(r.Effects))
		}
		r.Effects = append([]ItemEffect(nil), r.Effects...)
		out[r.ID] = r
		order = append(order, r.ID)
	}
	sort.Slice(order, func(i, j int) bool { return order[i] < order[j] })
	return out, order, nil
}

func parseDestructibleTable(raw []byte) (map[uint32]DestructibleConfig, []uint32, error) {
	var rows []DestructibleConfig
	if err := json.Unmarshal(raw, &rows); err != nil {
		return nil, nil, err
	}
	if len(rows) == 0 {
		return nil, nil, fmt.Errorf("destructible table is empty")
	}
	out := make(map[uint32]DestructibleConfig, len(rows))
	order := make([]uint32, 0, len(rows))
	for _, r := range rows {
		if r.ID == 0 {
			return nil, nil, fmt.Errorf("invalid destructible id=0")
		}
		if _, dup := out[r.ID]; dup {
			return nil, nil, fmt.Errorf("duplicate destructible id=%d", r.ID)
		}
		if r.MaxHP <= 0 || !isValidPositiveFloat32(r.ColliderRadius) {
			return nil, nil, fmt.Errorf("destructible id=%d: invalid maxHp/radius", r.ID)
		}
		if r.DropItemID == 0 || r.ShatterDropItemID == 0 {
			return nil, nil, fmt.Errorf("destructible id=%d: dropItemId and shatterDropItemId must be non-zero", r.ID)
		}
		if r.HitDropThresholds < 0 {
			return nil, nil, fmt.Errorf("destructible id=%d: invalid hitDropThresholds=%d", r.ID, r.HitDropThresholds)
		}
		if r.HitDropMin < 0 || r.HitDropMax < r.HitDropMin {
			return nil, nil, fmt.Errorf("destructible id=%d: invalid hit drop range [%d, %d]", r.ID, r.HitDropMin, r.HitDropMax)
		}
		if r.ShatterDropMin < 0 || r.ShatterDropMax < r.ShatterDropMin {
			return nil, nil, fmt.Errorf("destructible id=%d: invalid shatter drop range [%d, %d]", r.ID, r.ShatterDropMin, r.ShatterDropMax)
		}
		if r.TotalDropMin < 0 || r.TotalDropMax < r.TotalDropMin || r.TotalDropMax < r.ShatterDropMin {
			return nil, nil, fmt.Errorf("destructible id=%d: invalid total drop bounds [%d, %d] (shatterMin=%d)", r.ID, r.TotalDropMin, r.TotalDropMax, r.ShatterDropMin)
		}
		if !isValidNonNegFloat32(r.HitScatterRadius) || !isValidNonNegFloat32(r.ShatterScatterRadius) {
			return nil, nil, fmt.Errorf("destructible id=%d: invalid scatter radii (%v, %v)", r.ID, r.HitScatterRadius, r.ShatterScatterRadius)
		}
		out[r.ID] = r
		order = append(order, r.ID)
	}
	sort.Slice(order, func(i, j int) bool { return order[i] < order[j] })
	return out, order, nil
}
