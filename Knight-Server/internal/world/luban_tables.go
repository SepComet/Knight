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

//go:embed data/tbenemyconfig.json
var enemyTableJSON []byte

//go:embed data/tbitemconfig.json
var itemTableJSON []byte

//go:embed data/tbdestructibleconfig.json
var destructibleTableJSON []byte

// ItemEffectType 道具效果类型（对应 TbItemConfig.effectType）。
const (
	ItemEffectHealth     int32 = 1
	ItemEffectEnergy     int32 = 2
	ItemEffectAtkBuff    int32 = 3
	ItemEffectShieldBuff int32 = 4
	ItemEffectGold       int32 = 5
)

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
	PickupInteractRadius    float32 `json:"pickupInteractRadius"`
	ResourceMagnetRadius    float32 `json:"resourceMagnetRadius"`
	ResourceMagnetSpeed     float32 `json:"resourceMagnetSpeed"`
	ResourceCollectRadius   float32 `json:"resourceCollectRadius"`
	PickupPlacementRadius   float32 `json:"pickupPlacementRadius"`
	AutoAimMaxRange         float32 `json:"autoAimMaxRange"`
	MoveInputDeadzoneSq     float32 `json:"moveInputDeadzoneSq"`
	AtkBuffDamageMultiplier float32 `json:"atkBuffDamageMultiplier"`
	ShieldDamageReduction   float32 `json:"shieldDamageReduction"`
	RoomTransitionInvulnSec float32 `json:"roomTransitionInvulnSec"`
	PlayerHitFlashSec       float32 `json:"playerHitFlashSec"`
	EnemyHitFlashSec        float32 `json:"enemyHitFlashSec"`
	WeaponSlotCount         int     `json:"weaponSlotCount"`
	PickupWeaponConfigBase  uint32  `json:"pickupWeaponConfigBase"`

	MaxRoomEnemiesCap         int     `json:"maxRoomEnemiesCap"`
	EliteHPMultiplier         float64 `json:"eliteHpMultiplier"`
	EliteDamageMultiplier     float64 `json:"eliteDamageMultiplier"`
	EnemySpawnGraceSec        float32 `json:"enemySpawnGraceSec"`
	NormalEnemyDropRate       float64 `json:"normalEnemyDropRate"`
	EliteEnemyDropRate        float64 `json:"eliteEnemyDropRate"`
	EliteWeaponDropChance     float64 `json:"eliteWeaponDropChance"`
	PickupWeightHealth        int     `json:"pickupWeightHealth"`
	PickupWeightShield        int     `json:"pickupWeightShield"`
	PickupWeightAtkBuff       int     `json:"pickupWeightAtkBuff"`
	NormalEnemyEnergyOrbCount int     `json:"normalEnemyEnergyOrbCount"`
	EliteEnemyEnergyOrbCount  int     `json:"eliteEnemyEnergyOrbCount"`
	EnemyDropScatterNormal    float32 `json:"enemyDropScatterNormal"`
	EnemyDropScatterElite     float32 `json:"enemyDropScatterElite"`
	SharedGoldDropDefault     bool    `json:"sharedGoldDropDefault"`
	BossChargeSpeedMult       float32 `json:"bossChargeSpeedMult"`
	BossChargeDurationSec     float32 `json:"bossChargeDurationSec"`
	BossLordRingShotCount     int     `json:"bossLordRingShotCount"`
	BossArchmageSpiralStepDeg float32 `json:"bossArchmageSpiralStepDeg"`
	BossArchmageSpiralP1Count int     `json:"bossArchmageSpiralP1Count"`
	BossArchmageSpiralP2Count int     `json:"bossArchmageSpiralP2Count"`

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
}

// ProjectileConfig 权威弹道碰撞配置（由 Luban tbprojectileconfig.json 驱动）。
type ProjectileConfig struct {
	ID             uint32  `json:"id"`
	CodeName       string  `json:"codeName"`
	ColliderRadius float32 `json:"colliderRadius"`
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
	ID          uint32  `json:"id"`
	CodeName    string  `json:"codeName"`
	DisplayName string  `json:"displayName"`
	EffectType  int32   `json:"effectType"`
	EffectValue int32   `json:"effectValue"`
	DurationSec float32 `json:"durationSec"`
	AutoMagnet  bool    `json:"autoMagnet"`
	ShopPrice   uint32  `json:"shopPrice"`
}

// DestructibleConfig 权威可破坏物/矿石配置（由 Luban tbdestructibleconfig.json 驱动）。
type DestructibleConfig struct {
	ID                   uint32  `json:"id"`
	CodeName             string  `json:"codeName"`
	DisplayName          string  `json:"displayName"`
	MaxHP                int32   `json:"maxHp"`
	ColliderRadius       float32 `json:"colliderRadius"`
	DropItemID           uint32  `json:"dropItemId"`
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
}

type lubanEnemyRow struct {
	ID                      uint32  `json:"id"`
	CodeName                string  `json:"codeName"`
	DisplayName             string  `json:"displayName"`
	IsBoss                  bool    `json:"isBoss"`
	MaxHP                   int32   `json:"maxHp"`
	ColliderRadius          float32 `json:"colliderRadius"`
	Speed                   float32 `json:"speed"`
	Damage                  int32   `json:"damage"`
	AttackCooldownSec       float32 `json:"attackCooldownSec"`
	AttackRange             float32 `json:"attackRange"`
	ProjectileSpeed         float32 `json:"projectileSpeed"`
	ProjectileRange         float32 `json:"projectileRange"`
	ProjectileConfigID      uint32  `json:"projectileConfigId"`
	PreferredMinDist        float32 `json:"preferredMinDist"`
	PreferredMaxDist        float32 `json:"preferredMaxDist"`
	KiteSpeedMult           float32 `json:"kiteSpeedMult"`
	BurstCount              int     `json:"burstCount"`
	BurstSpreadDeg          float32 `json:"burstSpreadDeg"`
	EliteBurstCount         int     `json:"eliteBurstCount"`
	EliteBurstSpreadDeg     float32 `json:"eliteBurstSpreadDeg"`
	SpecialRadius           float32 `json:"specialRadius"`
	SpecialValue            int32   `json:"specialValue"`
	SummonMaxCount          int     `json:"summonMaxCount"`
	Phase2HPRatio           float32 `json:"phase2HpRatio"`
	Phase2SpeedMult         float32 `json:"phase2SpeedMult"`
	Phase2CooldownScale     float32 `json:"phase2CooldownScale"`
	Phase2ShieldDurationSec float32 `json:"phase2ShieldDurationSec"`
}

var (
	globalCfg             GlobalConfig
	weaponOrder           []uint32
	builtinWeapons        map[uint32]WeaponConfig
	projectileConfigs     map[uint32]ProjectileConfig
	skillConfigs          map[uint32]SkillConfig
	skillOrder            []uint32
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
	PickupConfigWeaponBase   uint32
	PickupInteractRadius     float32
	PickupHealthAmount       int32
	PickupHealthLargeAmount  int32
	PickupEnergySmallAmount  int32
	PickupEnergyLargeAmount  int32
	PickupAtkBuffSec         float32
	PickupShieldSec          float32
	PickupSmallGoldAmount    uint32
	PickupLargeGoldAmount    uint32
	PickupEnergyOrbAmount    int32
	ResourceMagnetRadius     float32
	ResourceMagnetSpeed      float32
	ResourceCollectRadius    float32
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

	skills, sOrder, err := parseSkillTable(skillTableJSON)
	if err != nil {
		panic(fmt.Sprintf("world: failed to load embedded tbskillconfig.json: %v", err))
	}
	skillConfigs = skills
	skillOrder = sOrder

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

	// 同步对外只读业务变量（全部源自 Luban 表）。
	MaxCharacterLevel = g.MaxCharacterLevel
	HPPerCharacterLevel = g.HPPerCharacterLevel
	DamageBonusPerLevel = g.DamageBonusPerLevel
	UpgradeCostPerLevel = g.UpgradeCostPerLevel
	PickupConfigWeaponBase = g.PickupWeaponConfigBase
	PickupInteractRadius = g.PickupInteractRadius
	ResourceMagnetRadius = g.ResourceMagnetRadius
	ResourceMagnetSpeed = g.ResourceMagnetSpeed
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

	PickupHealthAmount = mustItem(PickupConfigHealth).EffectValue
	PickupHealthLargeAmount = mustItem(PickupConfigHealthLarge).EffectValue
	PickupEnergySmallAmount = mustItem(PickupConfigEnergySmall).EffectValue
	PickupEnergyLargeAmount = mustItem(PickupConfigEnergyLarge).EffectValue
	PickupAtkBuffSec = mustItem(PickupConfigAtkBuff).DurationSec
	PickupShieldSec = mustItem(PickupConfigShield).DurationSec
	PickupSmallGoldAmount = uint32(mustItem(PickupConfigSmallGold).EffectValue)
	PickupLargeGoldAmount = uint32(mustItem(PickupConfigLargeGold).EffectValue)
	PickupEnergyOrbAmount = mustItem(PickupConfigEnergyOrb).EffectValue

	goldOre := mustDestructible(DestructibleConfigGoldOre)
	DefaultOreMaxHP = goldOre.MaxHP
	DefaultOreRadius = goldOre.ColliderRadius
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

// GetEnemyConfig 按 ID 查询敌人/Boss 配置。
func GetEnemyConfig(id uint32) (EnemyConfig, bool) {
	c, ok := enemyConfigs[id]
	return c, ok
}

// AllEnemies 按 ID 升序返回全部敌人与 Boss 配置。
func AllEnemies() []EnemyConfig {
	out := make([]EnemyConfig, 0, len(enemyOrder))
	for _, id := range enemyOrder {
		out = append(out, enemyConfigs[id])
	}
	return out
}

// GetItemConfig 按 ID 查询拾取物/消耗品配置。
func GetItemConfig(id uint32) (ItemConfig, bool) {
	c, ok := itemConfigs[id]
	return c, ok
}

// AllItems 按 ID 升序返回全部拾取物配置。
func AllItems() []ItemConfig {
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
	if !isValidPositiveFloat32(g.PickupInteractRadius) || !isValidPositiveFloat32(g.ResourceMagnetRadius) || !isValidPositiveFloat32(g.ResourceMagnetSpeed) {
		return GlobalConfig{}, fmt.Errorf("invalid global pickup/magnet radii")
	}
	if g.CoinsGoldConvertDivisor == 0 {
		return GlobalConfig{}, fmt.Errorf("coinsGoldConvertDivisor must be > 0")
	}
	if g.MaxPlayerPartySize <= 0 || g.LeaderboardDefaultLimit <= 0 || g.LeaderboardMaxLimit < g.LeaderboardDefaultLimit {
		return GlobalConfig{}, fmt.Errorf("invalid party/leaderboard limits")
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
		if r.Damage <= 0 || !isValidPositiveFloat32(r.CooldownSec) || !isValidPositiveFloat32(r.ProjectileSpeed) || !isValidPositiveFloat32(r.Range) {
			return nil, nil, fmt.Errorf("weapon id=%d: invalid combat stats", r.ID)
		}
		if r.EnergyCost < 0 || r.PelletCount < 1 || r.PierceCount < 1 {
			return nil, nil, fmt.Errorf("weapon id=%d: invalid energy/pellet/pierce", r.ID)
		}
		out[r.ID] = WeaponConfig{
			ID:                r.ID,
			Name:              r.CodeName,
			DisplayName:       r.DisplayName,
			Description:       r.Description,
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
			BurstCount:        r.BurstCount,
			BurstInterval:     r.BurstIntervalSec,
			PierceCount:       r.PierceCount,
			SplashRadius:      r.SplashRadius,
			EnergyCost:        r.EnergyCost,
			MuzzleOffsetTiles: r.MuzzleOffsetTiles,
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
		out[r.ID] = EnemyConfig{
			ConfigID:                r.ID,
			CodeName:                r.CodeName,
			DisplayName:             r.DisplayName,
			IsBoss:                  r.IsBoss,
			MaxHP:                   r.MaxHP,
			Radius:                  r.ColliderRadius,
			MoveSpeed:               r.Speed,
			Damage:                  r.Damage,
			AttackCD:                r.AttackCooldownSec,
			AttackRange:             r.AttackRange,
			ProjSpeed:               r.ProjectileSpeed,
			ProjRange:               r.ProjectileRange,
			ProjConfigID:            r.ProjectileConfigID,
			PreferredMinDist:        r.PreferredMinDist,
			PreferredMaxDist:        r.PreferredMaxDist,
			KiteSpeedMult:           r.KiteSpeedMult,
			BurstCount:              r.BurstCount,
			BurstSpreadDeg:          r.BurstSpreadDeg,
			EliteBurstCount:         r.EliteBurstCount,
			EliteBurstSpreadDeg:     r.EliteBurstSpreadDeg,
			SpecialRadius:           r.SpecialRadius,
			SpecialValue:            r.SpecialValue,
			SummonMaxCount:          r.SummonMaxCount,
			Phase2HPRatio:           r.Phase2HPRatio,
			Phase2SpeedMult:         r.Phase2SpeedMult,
			Phase2CooldownScale:     r.Phase2CooldownScale,
			Phase2ShieldDurationSec: r.Phase2ShieldDurationSec,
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
		out[r.ID] = r
		order = append(order, r.ID)
	}
	sort.Slice(order, func(i, j int) bool { return order[i] < order[j] })
	return out, order, nil
}
