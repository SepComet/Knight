package world

import (
	"encoding/json"
	"fmt"
	"math"
	"sort"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
)

const (
	ConfigScopeRuntime   = "runtime"
	ConfigScopeCharacter = "character"
	ConfigScopeWeapon    = "weapon"
	ConfigScopeEnemy     = "enemy"
	ConfigScopeItem      = "item"

	ConfigKeyGlobal = "global"

	defaultBaseMinPlayers     = 2
	defaultBaseCoinMultiplier = 1.0
	minPlayersLowerBound      = 1
	minPlayersUpperBound      = 4
	coinMultiplierLowerBound  = 0.1
	coinMultiplierUpperBound  = 10.0

	// 武器 C3 字段权威校验上下限（供 world.ConfigRegistry 与 admin.runtime_config 共享，保证双端对称一致）。
	WeaponInaccuracyDegMin     = 0.0
	WeaponInaccuracyDegMax     = 360.0
	WeaponCritRateMin          = 0.0
	WeaponCritRateMax          = 1.0
	WeaponBounceCountMin       = 0
	WeaponBounceCountMax       = 100000
	WeaponMeleeArcDegMin       = 0.0
	WeaponMeleeArcDegMax       = 360.0
	WeaponMeleeHalfWidthMin    = 0.0
	WeaponMeleeHalfWidthMax    = 100.0
	WeaponLungeDistanceMin     = 0.0
	WeaponLungeDistanceMax     = 100.0
	WeaponKnockbackForceMin    = 0.0
	WeaponKnockbackForceMax    = 100.0
	WeaponChainRadiusMin       = 0.0
	WeaponChainRadiusMax       = 100.0
	WeaponHomingTurnRateDegMin = 0.0
	WeaponHomingTurnRateDegMax = 1080.0
	WeaponChargeMaxSecMin      = 0.0
	WeaponChargeMaxSecMax      = 10.0
	WeaponElementMaskMax       = 31
	WeaponSpecialValueMin      = 0.0
	WeaponSpecialValueMax      = 100.0
)

// ConfigOverrideEntry 单条配置覆盖补丁（对应 MySQL runtime_config_overrides 一行）。
type ConfigOverrideEntry struct {
	Scope   string         `json:"scope"`
	ItemKey string         `json:"item_key"`
	Patch   map[string]any `json:"patch"`
}

// EnemyConfigItem 面向运营后台与配置热更 DTO 的怪物/Boss 数值视图。
type EnemyConfigItem struct {
	ID             uint32  `json:"id"`
	Name           string  `json:"name"`
	DisplayName    string  `json:"display_name"`
	MaxHP          int32   `json:"max_hp"`
	Speed          float32 `json:"speed"`
	Damage         int32   `json:"damage"`
	AttackRange    float32 `json:"attack_range"`
	AttackCooldown float32 `json:"attack_cooldown"`
	IsBoss         bool    `json:"is_boss"`
}

// ItemConfigItem 面向运营后台与配置热更 DTO 的道具/商店数值视图。
type ItemConfigItem struct {
	ID                   uint32 `json:"id"`
	Name                 string `json:"name"`
	DisplayName          string `json:"display_name"`
	EffectType           int32  `json:"effect_type"`
	EffectValue          int32  `json:"effect_value"`
	SecondaryEffectValue int32  `json:"secondary_effect_value"`
	AutoMagnet           bool   `json:"auto_magnet"`
	ShopPrice            uint32 `json:"shop_price"`
}

// GameConfigSnapshot 不可变的游戏数值权威快照（Luban 基线 + 覆盖层合并结果）。
// 构建完成后绝不原地修改；每个战斗 Room 在开局时捕获一份指针贯穿整局以保证对局内数值隔离。
type GameConfigSnapshot struct {
	Version        uint64
	MinPlayers     int
	CoinMultiplier float64

	Characters     map[uint32]CharacterConfig
	CharacterOrder []uint32

	Weapons     map[uint32]WeaponConfig
	WeaponOrder []uint32

	Enemies    map[uint32]EnemyConfigItem
	EnemyOrder []uint32

	Items     map[uint32]ItemConfigItem
	ItemOrder []uint32

	// 内部完整原表映射（含 AI/弹道/效果类型等非热更字段），供 Room 模拟无锁读取。
	enemySpecs map[uint32]EnemyConfig
	itemSpecs  map[uint32]ItemConfig
}

// AllCharacters 按 ID 升序返回快照内全部角色配置副本。
func (s *GameConfigSnapshot) AllCharacters() []CharacterConfig {
	if s == nil {
		return nil
	}
	out := make([]CharacterConfig, 0, len(s.CharacterOrder))
	for _, id := range s.CharacterOrder {
		out = append(out, s.Characters[id])
	}
	return out
}

// AllWeapons 按 ID 升序返回快照内全部武器配置副本。
func (s *GameConfigSnapshot) AllWeapons() []WeaponConfig {
	if s == nil {
		return nil
	}
	out := make([]WeaponConfig, 0, len(s.WeaponOrder))
	for _, id := range s.WeaponOrder {
		out = append(out, s.Weapons[id])
	}
	return out
}

// AllEnemies 按 ID 升序返回快照内全部怪物/Boss DTO 副本。
func (s *GameConfigSnapshot) AllEnemies() []EnemyConfigItem {
	if s == nil {
		return nil
	}
	out := make([]EnemyConfigItem, 0, len(s.EnemyOrder))
	for _, id := range s.EnemyOrder {
		out = append(out, s.Enemies[id])
	}
	return out
}

// AllItems 按 ID 升序返回快照内全部道具 DTO 副本。
func (s *GameConfigSnapshot) AllItems() []ItemConfigItem {
	if s == nil {
		return nil
	}
	out := make([]ItemConfigItem, 0, len(s.ItemOrder))
	for _, id := range s.ItemOrder {
		out = append(out, s.Items[id])
	}
	return out
}

// Character 按 ID 查询快照内角色配置。
func (s *GameConfigSnapshot) Character(id uint32) (CharacterConfig, bool) {
	if s == nil {
		return CharacterConfig{}, false
	}
	c, ok := s.Characters[id]
	return c, ok
}

// HasCharacter 判断角色 ID 是否存在于快照。
func (s *GameConfigSnapshot) HasCharacter(id uint32) bool {
	_, ok := s.Character(id)
	return ok
}

// Weapon 按 ID 查询快照内武器配置。
func (s *GameConfigSnapshot) Weapon(id uint32) (WeaponConfig, bool) {
	if s == nil {
		return WeaponConfig{}, false
	}
	w, ok := s.Weapons[id]
	return w, ok
}

// WeaponOrDefault 按 ID 查询快照内武器配置，未命中时回退全局默认武器。
func (s *GameConfigSnapshot) WeaponOrDefault(id uint32) WeaponConfig {
	if s != nil {
		if w, ok := s.Weapons[id]; ok {
			return w
		}
		if w, ok := s.Weapons[globalCfg.DefaultWeaponID]; ok {
			return w
		}
	}
	return builtinWeapons[globalCfg.DefaultWeaponID]
}

// HasWeapon 判断武器 ID 是否存在于快照。
func (s *GameConfigSnapshot) HasWeapon(id uint32) bool {
	_, ok := s.Weapon(id)
	return ok
}

// EnemySpec 按 ID 查询快照内完整怪物/Boss 配置。
func (s *GameConfigSnapshot) EnemySpec(id uint32) (EnemyConfig, bool) {
	if s == nil {
		return EnemyConfig{}, false
	}
	e, ok := s.enemySpecs[id]
	return e, ok
}

func (s *GameConfigSnapshot) enemySpecOrDefault(id uint32, isBoss bool) EnemyConfig {
	if s != nil {
		if e, ok := s.enemySpecs[id]; ok {
			return e
		}
		if isBoss {
			if e, ok := s.enemySpecs[BossConfigLord]; ok {
				return e
			}
		}
		if e, ok := s.enemySpecs[EnemyConfigMelee]; ok {
			return e
		}
	}
	if isBoss {
		return enemyConfigs[BossConfigLord]
	}
	return enemyConfigs[EnemyConfigMelee]
}

// ItemSpec 按 ID 查询快照内完整道具配置。
func (s *GameConfigSnapshot) ItemSpec(id uint32) (ItemConfig, bool) {
	if s == nil {
		return ItemConfig{}, false
	}
	it, ok := s.itemSpecs[id]
	return it, ok
}

// ShopPriceForItem 基于本快照查询商品 config_id 的局内金币售价。
func (s *GameConfigSnapshot) ShopPriceForItem(itemConfigID uint32) uint32 {
	if itemConfigID > PickupConfigWeaponBase {
		wID := itemConfigID - PickupConfigWeaponBase
		if w, ok := s.Weapon(wID); ok && w.ShopPrice > 0 {
			return w.ShopPrice
		}
	}
	if it, ok := s.ItemSpec(itemConfigID); ok && it.ShopPrice > 0 {
		return it.ShopPrice
	}
	if it, ok := s.ItemSpec(PickupConfigSmallHealth); ok {
		return it.ShopPrice
	}
	return mustItem(PickupConfigSmallHealth).ShopPrice
}

// IsAutoMagnetPickup 判断道具是否为自动吸附资源。
func (s *GameConfigSnapshot) IsAutoMagnetPickup(configID uint32) bool {
	it, ok := s.ItemSpec(configID)
	return ok && it.AutoMagnet
}

// ConfigRegistry 管理不可变 GameConfigSnapshot 的无锁热切换注册表。
type ConfigRegistry struct {
	base           *GameConfigSnapshot
	current        atomic.Pointer[GameConfigSnapshot]
	mu             sync.Mutex
	version        atomic.Uint64
	runtimeCoinVer atomic.Uint64
}

var defaultConfigRegistry *ConfigRegistry

func initDefaultConfigRegistry() {
	base := buildBaselineSnapshot()
	reg := &ConfigRegistry{base: base}
	reg.version.Store(base.Version)
	reg.current.Store(base)
	defaultConfigRegistry = reg
}

func buildBaselineSnapshot() *GameConfigSnapshot {
	chars := make(map[uint32]CharacterConfig, len(builtinCharacters))
	for id, c := range builtinCharacters {
		chars[id] = c
	}
	charOrd := append([]uint32(nil), characterOrder...)

	weapons := make(map[uint32]WeaponConfig, len(builtinWeapons))
	for id, w := range builtinWeapons {
		weapons[id] = w
	}
	weaponOrd := append([]uint32(nil), weaponOrder...)

	eSpecs := make(map[uint32]EnemyConfig, len(enemyConfigs))
	eItems := make(map[uint32]EnemyConfigItem, len(enemyConfigs))
	for id, e := range enemyConfigs {
		eSpecs[id] = e
		eItems[id] = enemySpecToItem(e)
	}
	eOrd := append([]uint32(nil), enemyOrder...)

	iSpecs := make(map[uint32]ItemConfig, len(itemConfigs))
	iItems := make(map[uint32]ItemConfigItem, len(itemConfigs))
	for id, it := range itemConfigs {
		cloned := cloneItemConfig(it)
		iSpecs[id] = cloned
		iItems[id] = itemSpecToItem(cloned)
	}
	iOrd := append([]uint32(nil), itemOrder...)

	return &GameConfigSnapshot{
		Version:        1,
		MinPlayers:     defaultBaseMinPlayers,
		CoinMultiplier: defaultBaseCoinMultiplier,
		Characters:     chars,
		CharacterOrder: charOrd,
		Weapons:        weapons,
		WeaponOrder:    weaponOrd,
		Enemies:        eItems,
		EnemyOrder:     eOrd,
		Items:          iItems,
		ItemOrder:      iOrd,
		enemySpecs:     eSpecs,
		itemSpecs:      iSpecs,
	}
}

func enemySpecToItem(e EnemyConfig) EnemyConfigItem {
	return EnemyConfigItem{
		ID:             e.ConfigID,
		Name:           e.CodeName,
		DisplayName:    e.DisplayName,
		MaxHP:          e.MaxHP,
		Speed:          e.MoveSpeed,
		Damage:         e.Damage,
		AttackRange:    e.AttackRange,
		AttackCooldown: e.AttackCD,
		IsBoss:         e.IsBoss,
	}
}

func cloneItemConfig(it ItemConfig) ItemConfig {
	if len(it.Effects) > 0 {
		effects := make([]ItemEffect, len(it.Effects))
		copy(effects, it.Effects)
		it.Effects = effects
	}
	return it
}

func itemSpecToItem(it ItemConfig) ItemConfigItem {
	var effectType, effectValue, secondaryEffectValue int32
	if len(it.Effects) >= 1 {
		effectType = int32(it.Effects[0].Type)
		effectValue = it.Effects[0].Value
	}
	if len(it.Effects) >= 2 {
		secondaryEffectValue = it.Effects[1].Value
	}
	return ItemConfigItem{
		ID:                   it.ID,
		Name:                 it.CodeName,
		DisplayName:          it.DisplayName,
		EffectType:           effectType,
		EffectValue:          effectValue,
		SecondaryEffectValue: secondaryEffectValue,
		AutoMagnet:           it.AutoMagnet,
		ShopPrice:            it.ShopPrice,
	}
}

func cloneSnapshot(src *GameConfigSnapshot) *GameConfigSnapshot {
	chars := make(map[uint32]CharacterConfig, len(src.Characters))
	for id, c := range src.Characters {
		chars[id] = c
	}
	weapons := make(map[uint32]WeaponConfig, len(src.Weapons))
	for id, w := range src.Weapons {
		weapons[id] = w
	}
	eItems := make(map[uint32]EnemyConfigItem, len(src.Enemies))
	for id, e := range src.Enemies {
		eItems[id] = e
	}
	eSpecs := make(map[uint32]EnemyConfig, len(src.enemySpecs))
	for id, e := range src.enemySpecs {
		eSpecs[id] = e
	}
	iItems := make(map[uint32]ItemConfigItem, len(src.Items))
	for id, it := range src.Items {
		iItems[id] = it
	}
	iSpecs := make(map[uint32]ItemConfig, len(src.itemSpecs))
	for id, it := range src.itemSpecs {
		iSpecs[id] = cloneItemConfig(it)
	}
	return &GameConfigSnapshot{
		Version:        src.Version,
		MinPlayers:     src.MinPlayers,
		CoinMultiplier: src.CoinMultiplier,
		Characters:     chars,
		CharacterOrder: append([]uint32(nil), src.CharacterOrder...),
		Weapons:        weapons,
		WeaponOrder:    append([]uint32(nil), src.WeaponOrder...),
		Enemies:        eItems,
		EnemyOrder:     append([]uint32(nil), src.EnemyOrder...),
		Items:          iItems,
		ItemOrder:      append([]uint32(nil), src.ItemOrder...),
		enemySpecs:     eSpecs,
		itemSpecs:      iSpecs,
	}
}

// DefaultConfigRegistry 返回全局默认配置注册表单例（由 Luban 静态基线初始化）。
func DefaultConfigRegistry() *ConfigRegistry {
	return defaultConfigRegistry
}

// ResetConfigRegistryForTest 将全局默认配置注册表还原为 Luban 基线状态（测试清理用）。
func ResetConfigRegistryForTest() {
	if defaultConfigRegistry == nil {
		return
	}
	defaultConfigRegistry.mu.Lock()
	defer defaultConfigRegistry.mu.Unlock()
	base := buildBaselineSnapshot()
	defaultConfigRegistry.base = base
	defaultConfigRegistry.version.Store(base.Version)
	defaultConfigRegistry.runtimeCoinVer.Store(0)
	defaultConfigRegistry.current.Store(base)
}

// Base 返回只读的 Luban 基线配置快照。
func (r *ConfigRegistry) Base() *GameConfigSnapshot {
	return r.base
}

// Current 无锁返回当前生效的不可变配置快照。
func (r *ConfigRegistry) Current() *GameConfigSnapshot {
	return r.current.Load()
}

// ValidateAndMerge 严格校验并把覆盖层合并到 Luban 基线上，返回候选不可变快照（不修改注册表当前状态）。
func (r *ConfigRegistry) ValidateAndMerge(entries []ConfigOverrideEntry) (*GameConfigSnapshot, error) {
	next := cloneSnapshot(r.base)
	for idx, entry := range entries {
		scope := strings.TrimSpace(entry.Scope)
		key := strings.TrimSpace(entry.ItemKey)
		if len(entry.Patch) == 0 {
			return nil, fmt.Errorf("override[%d] (%s/%s): patch must not be empty", idx, scope, key)
		}
		if err := applyOverrideEntry(next, scope, key, entry.Patch); err != nil {
			return nil, fmt.Errorf("override[%d] (%s/%s): %w", idx, scope, key, err)
		}
	}
	next.Version = r.version.Load() + 1
	return next, nil
}

// ApplyOverrides 校验并将全部覆盖层合并到 Luban 基线，原子切换当前快照并递增 Version。
// 传入空切片或 nil 可将生效快照完整还原为 Luban 基线（同时递增 Version 通知客户端）。
func (r *ConfigRegistry) ApplyOverrides(entries []ConfigOverrideEntry) (*GameConfigSnapshot, error) {
	r.mu.Lock()
	defer r.mu.Unlock()

	prev := r.current.Load()
	next, err := r.ValidateAndMerge(entries)
	if err != nil {
		return nil, err
	}
	next.Version = r.version.Add(1)
	if prev == nil || prev.CoinMultiplier != next.CoinMultiplier {
		r.runtimeCoinVer.Add(1)
	}
	r.current.Store(next)
	return next, nil
}

// AllCharacterConfigs 返回当前生效快照的全部角色配置（AllCharacters 的语义别名）。
func AllCharacterConfigs() []CharacterConfig {
	return AllCharacters()
}

// AllWeaponConfigs 返回当前生效快照的全部武器配置（AllWeapons 的语义别名）。
func AllWeaponConfigs() []WeaponConfig {
	return AllWeapons()
}

func applyOverrideEntry(snap *GameConfigSnapshot, scope, key string, patch map[string]any) error {
	switch scope {
	case ConfigScopeRuntime:
		if key != ConfigKeyGlobal {
			return fmt.Errorf("unknown runtime key %q (must be %q)", key, ConfigKeyGlobal)
		}
		return applyRuntimePatch(snap, patch)
	case ConfigScopeCharacter:
		id, err := parseUint32Key(key)
		if err != nil {
			return fmt.Errorf("invalid character id %q: %w", key, err)
		}
		return applyCharacterPatch(snap, id, patch)
	case ConfigScopeWeapon:
		id, err := parseUint32Key(key)
		if err != nil {
			return fmt.Errorf("invalid weapon id %q: %w", key, err)
		}
		return applyWeaponPatch(snap, id, patch)
	case ConfigScopeEnemy:
		id, err := parseUint32Key(key)
		if err != nil {
			return fmt.Errorf("invalid enemy id %q: %w", key, err)
		}
		return applyEnemyPatch(snap, id, patch)
	case ConfigScopeItem:
		id, err := parseUint32Key(key)
		if err != nil {
			return fmt.Errorf("invalid item id %q: %w", key, err)
		}
		return applyItemPatch(snap, id, patch)
	default:
		return fmt.Errorf("unknown config scope %q", scope)
	}
}

func applyRuntimePatch(snap *GameConfigSnapshot, patch map[string]any) error {
	for _, field := range sortedMapKeys(patch) {
		val := patch[field]
		switch field {
		case "min_players":
			v, err := parseStrictInt(val)
			if err != nil {
				return fmt.Errorf("min_players: %w", err)
			}
			if v < minPlayersLowerBound || v > minPlayersUpperBound {
				return fmt.Errorf("min_players=%d out of range [%d, %d]", v, minPlayersLowerBound, minPlayersUpperBound)
			}
			snap.MinPlayers = v
		case "coin_multiplier":
			v, err := parseFiniteFloat64(val)
			if err != nil {
				return fmt.Errorf("coin_multiplier: %w", err)
			}
			if v < coinMultiplierLowerBound || v > coinMultiplierUpperBound {
				return fmt.Errorf("coin_multiplier=%v out of range [%.1f, %.1f]", v, coinMultiplierLowerBound, coinMultiplierUpperBound)
			}
			snap.CoinMultiplier = v
		default:
			return fmt.Errorf("unknown runtime field %q", field)
		}
	}
	return nil
}

func applyCharacterPatch(snap *GameConfigSnapshot, id uint32, patch map[string]any) error {
	c, ok := snap.Characters[id]
	if !ok {
		return fmt.Errorf("unknown character id=%d", id)
	}
	for _, field := range sortedMapKeys(patch) {
		val := patch[field]
		switch field {
		case "base_hp":
			v, err := parseStrictInt32(val)
			if err != nil {
				return fmt.Errorf("base_hp: %w", err)
			}
			if v <= 0 {
				return fmt.Errorf("base_hp=%d must be > 0", v)
			}
			c.BaseHP = v
		case "base_shield":
			v, err := parseStrictInt32(val)
			if err != nil {
				return fmt.Errorf("base_shield: %w", err)
			}
			if v < 0 {
				return fmt.Errorf("base_shield=%d must be >= 0", v)
			}
			c.BaseShield = v
		case "base_energy":
			v, err := parseStrictInt32(val)
			if err != nil {
				return fmt.Errorf("base_energy: %w", err)
			}
			if v < 0 {
				return fmt.Errorf("base_energy=%d must be >= 0", v)
			}
			c.BaseEnergy = v
		case "speed":
			v, err := parseFiniteFloat32(val)
			if err != nil {
				return fmt.Errorf("speed: %w", err)
			}
			if v <= 0 {
				return fmt.Errorf("speed=%v must be > 0", v)
			}
			c.Speed = v
		case "unlock_cost":
			v, err := parseStrictUint64(val)
			if err != nil {
				return fmt.Errorf("unlock_cost: %w", err)
			}
			c.UnlockCost = v
		case "shield_regen_delay":
			v, err := parseFiniteFloat32(val)
			if err != nil {
				return fmt.Errorf("shield_regen_delay: %w", err)
			}
			if v < 0 {
				return fmt.Errorf("shield_regen_delay=%v must be >= 0", v)
			}
			c.ShieldRegenDelay = v
		case "shield_regen_amount":
			v, err := parseStrictInt32(val)
			if err != nil {
				return fmt.Errorf("shield_regen_amount: %w", err)
			}
			if v < 0 {
				return fmt.Errorf("shield_regen_amount=%d must be >= 0", v)
			}
			c.ShieldRegenAmount = v
		case "base_crit":
			v, err := parseFiniteFloat32(val)
			if err != nil {
				return fmt.Errorf("base_crit: %w", err)
			}
			if v < 0 || v > 1 {
				return fmt.Errorf("base_crit=%v must be in [0, 1]", v)
			}
			c.BaseCrit = v
		default:
			return fmt.Errorf("unknown character field %q", field)
		}
	}
	snap.Characters[id] = c
	return nil
}

func applyWeaponPatch(snap *GameConfigSnapshot, id uint32, patch map[string]any) error {
	w, ok := snap.Weapons[id]
	if !ok {
		return fmt.Errorf("unknown weapon id=%d", id)
	}
	for _, field := range sortedMapKeys(patch) {
		val := patch[field]
		switch field {
		case "damage":
			v, err := parseStrictInt32(val)
			if err != nil {
				return fmt.Errorf("damage: %w", err)
			}
			if v <= 0 {
				return fmt.Errorf("damage=%d must be > 0", v)
			}
			w.Damage = v
		case "cooldown_sec":
			v, err := parseFiniteFloat32(val)
			if err != nil {
				return fmt.Errorf("cooldown_sec: %w", err)
			}
			if v <= 0 {
				return fmt.Errorf("cooldown_sec=%v must be > 0", v)
			}
			w.CooldownSec = v
		case "projectile_speed":
			v, err := parseFiniteFloat32(val)
			if err != nil {
				return fmt.Errorf("projectile_speed: %w", err)
			}
			if w.Category == WeaponCategoryMelee || w.Mode == FireBeam {
				if v < 0 {
					return fmt.Errorf("projectile_speed=%v must be >= 0", v)
				}
			} else if v <= 0 {
				return fmt.Errorf("projectile_speed=%v must be > 0", v)
			}
			w.ProjSpeed = v
		case "range":
			v, err := parseFiniteFloat32(val)
			if err != nil {
				return fmt.Errorf("range: %w", err)
			}
			if v <= 0 {
				return fmt.Errorf("range=%v must be > 0", v)
			}
			w.Range = v
		case "energy_cost":
			v, err := parseStrictInt32(val)
			if err != nil {
				return fmt.Errorf("energy_cost: %w", err)
			}
			if v < 0 {
				return fmt.Errorf("energy_cost=%d must be >= 0", v)
			}
			w.EnergyCost = v
		case "shop_price":
			v, err := parseStrictUint32(val)
			if err != nil {
				return fmt.Errorf("shop_price: %w", err)
			}
			w.ShopPrice = v
		case "pellet_count":
			v, err := parseStrictInt(val)
			if err != nil {
				return fmt.Errorf("pellet_count: %w", err)
			}
			if w.Category == WeaponCategoryMelee {
				if v < 0 {
					return fmt.Errorf("pellet_count=%d must be >= 0", v)
				}
			} else if v < 1 {
				return fmt.Errorf("pellet_count=%d must be >= 1", v)
			}
			w.PelletCount = v
			if w.Mode == FireBurst {
				w.BurstCount = v
			}
		case "spread_deg":
			v, err := parseFiniteFloat32(val)
			if err != nil {
				return fmt.Errorf("spread_deg: %w", err)
			}
			if v < 0 || v > 360 {
				return fmt.Errorf("spread_deg=%v must be in [0, 360]", v)
			}
			w.SpreadDeg = v
		case "pierce_count":
			v, err := parseStrictInt(val)
			if err != nil {
				return fmt.Errorf("pierce_count: %w", err)
			}
			if v < 1 {
				return fmt.Errorf("pierce_count=%d must be >= 1", v)
			}
			w.PierceCount = v
		case "splash_radius":
			v, err := parseFiniteFloat32(val)
			if err != nil {
				return fmt.Errorf("splash_radius: %w", err)
			}
			if v < 0 {
				return fmt.Errorf("splash_radius=%v must be >= 0", v)
			}
			w.SplashRadius = v
		case "inaccuracy_deg":
			v, err := parseFiniteFloat32(val)
			if err != nil {
				return fmt.Errorf("inaccuracy_deg: %w", err)
			}
			if v < WeaponInaccuracyDegMin || v > WeaponInaccuracyDegMax {
				return fmt.Errorf("inaccuracy_deg=%v must be in [%.0f, %.0f]", v, WeaponInaccuracyDegMin, WeaponInaccuracyDegMax)
			}
			w.InaccuracyDeg = v
		case "crit_rate":
			v, err := parseFiniteFloat32(val)
			if err != nil {
				return fmt.Errorf("crit_rate: %w", err)
			}
			if v < WeaponCritRateMin || v > WeaponCritRateMax {
				return fmt.Errorf("crit_rate=%v must be in [%.0f, %.0f]", v, WeaponCritRateMin, WeaponCritRateMax)
			}
			w.CritRate = v
		case "bounce_count":
			v, err := parseStrictInt(val)
			if err != nil {
				return fmt.Errorf("bounce_count: %w", err)
			}
			if v < WeaponBounceCountMin || v > WeaponBounceCountMax {
				return fmt.Errorf("bounce_count=%d must be in [%d, %d]", v, WeaponBounceCountMin, WeaponBounceCountMax)
			}
			w.BounceCount = v
		case "can_destroy_bullets":
			v, err := parseStrictBool(val)
			if err != nil {
				return fmt.Errorf("can_destroy_bullets: %w", err)
			}
			w.CanDestroyBullets = v
		case "melee_arc_deg":
			v, err := parseFiniteFloat32(val)
			if err != nil {
				return fmt.Errorf("melee_arc_deg: %w", err)
			}
			if v < WeaponMeleeArcDegMin || v > WeaponMeleeArcDegMax {
				return fmt.Errorf("melee_arc_deg=%v must be in [%.0f, %.0f]", v, WeaponMeleeArcDegMin, WeaponMeleeArcDegMax)
			}
			w.MeleeArcDeg = v
		case "melee_half_width":
			v, err := parseFiniteFloat32(val)
			if err != nil {
				return fmt.Errorf("melee_half_width: %w", err)
			}
			if v < WeaponMeleeHalfWidthMin || v > WeaponMeleeHalfWidthMax {
				return fmt.Errorf("melee_half_width=%v must be in [%.0f, %.0f]", v, WeaponMeleeHalfWidthMin, WeaponMeleeHalfWidthMax)
			}
			w.MeleeHalfWidth = v
		case "lunge_distance":
			v, err := parseFiniteFloat32(val)
			if err != nil {
				return fmt.Errorf("lunge_distance: %w", err)
			}
			if v < WeaponLungeDistanceMin || v > WeaponLungeDistanceMax {
				return fmt.Errorf("lunge_distance=%v must be in [%.0f, %.0f]", v, WeaponLungeDistanceMin, WeaponLungeDistanceMax)
			}
			w.LungeDistance = v
		case "knockback_force":
			v, err := parseFiniteFloat32(val)
			if err != nil {
				return fmt.Errorf("knockback_force: %w", err)
			}
			if v < WeaponKnockbackForceMin || v > WeaponKnockbackForceMax {
				return fmt.Errorf("knockback_force=%v must be in [%.0f, %.0f]", v, WeaponKnockbackForceMin, WeaponKnockbackForceMax)
			}
			w.KnockbackForce = v
		case "chain_radius":
			v, err := parseFiniteFloat32(val)
			if err != nil {
				return fmt.Errorf("chain_radius: %w", err)
			}
			if v < WeaponChainRadiusMin || v > WeaponChainRadiusMax {
				return fmt.Errorf("chain_radius=%v must be in [%.0f, %.0f]", v, WeaponChainRadiusMin, WeaponChainRadiusMax)
			}
			w.ChainRadius = v
		case "homing_turn_rate_deg":
			v, err := parseFiniteFloat32(val)
			if err != nil {
				return fmt.Errorf("homing_turn_rate_deg: %w", err)
			}
			if v < WeaponHomingTurnRateDegMin || v > WeaponHomingTurnRateDegMax {
				return fmt.Errorf("homing_turn_rate_deg=%v must be in [%.0f, %.0f]", v, WeaponHomingTurnRateDegMin, WeaponHomingTurnRateDegMax)
			}
			w.HomingTurnRateDeg = v
		case "charge_max_sec":
			v, err := parseFiniteFloat32(val)
			if err != nil {
				return fmt.Errorf("charge_max_sec: %w", err)
			}
			if v < WeaponChargeMaxSecMin || v > WeaponChargeMaxSecMax || (w.Mode == FireCharge && v <= 0) {
				return fmt.Errorf("charge_max_sec=%v must be in [%.0f, %.0f]", v, WeaponChargeMaxSecMin, WeaponChargeMaxSecMax)
			}
			w.ChargeMaxSec = v
		case "element_type":
			v, err := parseStrictUint32(val)
			if err != nil {
				return fmt.Errorf("element_type: %w", err)
			}
			if v > WeaponElementMaskMax {
				return fmt.Errorf("element_type=%d must be in [0, %d]", v, WeaponElementMaskMax)
			}
			w.ElementType = v
		case "special_value":
			v, err := parseFiniteFloat32(val)
			if err != nil {
				return fmt.Errorf("special_value: %w", err)
			}
			if v < WeaponSpecialValueMin || v > WeaponSpecialValueMax {
				return fmt.Errorf("special_value=%v must be in [%.0f, %.0f]", v, WeaponSpecialValueMin, WeaponSpecialValueMax)
			}
			w.SpecialValue = v
		default:
			return fmt.Errorf("unknown weapon field %q", field)
		}
	}
	snap.Weapons[id] = w
	return nil
}

func applyEnemyPatch(snap *GameConfigSnapshot, id uint32, patch map[string]any) error {
	e, ok := snap.enemySpecs[id]
	if !ok {
		return fmt.Errorf("unknown enemy id=%d", id)
	}
	for _, field := range sortedMapKeys(patch) {
		val := patch[field]
		switch field {
		case "max_hp":
			v, err := parseStrictInt32(val)
			if err != nil {
				return fmt.Errorf("max_hp: %w", err)
			}
			if v <= 0 {
				return fmt.Errorf("max_hp=%d must be > 0", v)
			}
			e.MaxHP = v
		case "speed":
			v, err := parseFiniteFloat32(val)
			if err != nil {
				return fmt.Errorf("speed: %w", err)
			}
			if v <= 0 {
				return fmt.Errorf("speed=%v must be > 0", v)
			}
			e.MoveSpeed = v
		case "damage":
			v, err := parseStrictInt32(val)
			if err != nil {
				return fmt.Errorf("damage: %w", err)
			}
			if v <= 0 {
				return fmt.Errorf("damage=%d must be > 0", v)
			}
			e.Damage = v
		case "attack_range":
			v, err := parseFiniteFloat32(val)
			if err != nil {
				return fmt.Errorf("attack_range: %w", err)
			}
			if v <= 0 {
				return fmt.Errorf("attack_range=%v must be > 0", v)
			}
			e.AttackRange = v
		case "attack_cooldown":
			v, err := parseFiniteFloat32(val)
			if err != nil {
				return fmt.Errorf("attack_cooldown: %w", err)
			}
			if v <= 0 {
				return fmt.Errorf("attack_cooldown=%v must be > 0", v)
			}
			e.AttackCD = v
		default:
			return fmt.Errorf("unknown enemy field %q", field)
		}
	}
	snap.enemySpecs[id] = e
	snap.Enemies[id] = enemySpecToItem(e)
	return nil
}

func applyItemPatch(snap *GameConfigSnapshot, id uint32, patch map[string]any) error {
	raw, ok := snap.itemSpecs[id]
	if !ok {
		return fmt.Errorf("unknown item id=%d", id)
	}
	// 深拷贝 Effects 切片，确保绝不原地修改基线或其他快照的底层数组。
	it := cloneItemConfig(raw)
	isChest := it.IsChest()
	for _, field := range sortedMapKeys(patch) {
		val := patch[field]
		switch field {
		case "effect_value":
			v, err := parseStrictInt32(val)
			if err != nil {
				return fmt.Errorf("effect_value: %w", err)
			}
			if isChest {
				if v < 0 {
					return fmt.Errorf("effect_value=%d must be >= 0", v)
				}
			} else if v <= 0 {
				return fmt.Errorf("effect_value=%d must be > 0", v)
			}
			if len(it.Effects) < 1 {
				return fmt.Errorf("item id=%d has no primary effect", id)
			}
			it.Effects[0].Value = v
		case "secondary_effect_value":
			v, err := parseStrictInt32(val)
			if err != nil {
				return fmt.Errorf("secondary_effect_value: %w", err)
			}
			if len(it.Effects) >= 2 {
				if v <= 0 {
					return fmt.Errorf("secondary_effect_value=%d must be > 0 for multi-effect item", v)
				}
				it.Effects[1].Value = v
			} else {
				if v < 0 {
					return fmt.Errorf("secondary_effect_value=%d must be >= 0", v)
				}
				if v > 0 {
					return fmt.Errorf("item id=%d does not have a secondary effect", id)
				}
			}
		case "shop_price":
			v, err := parseStrictUint32(val)
			if err != nil {
				return fmt.Errorf("shop_price: %w", err)
			}
			it.ShopPrice = v
		default:
			return fmt.Errorf("unknown item field %q", field)
		}
	}
	snap.itemSpecs[id] = it
	snap.Items[id] = itemSpecToItem(it)
	return nil
}

func parseUint32Key(key string) (uint32, error) {
	u, err := strconv.ParseUint(key, 10, 32)
	if err != nil || u == 0 {
		return 0, fmt.Errorf("must be a positive uint32")
	}
	return uint32(u), nil
}

func sortedMapKeys(m map[string]any) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}

func parseFiniteFloat64(v any) (float64, error) {
	var f float64
	switch x := v.(type) {
	case float64:
		f = x
	case float32:
		f = float64(x)
	case int:
		f = float64(x)
	case int32:
		f = float64(x)
	case int64:
		f = float64(x)
	case uint:
		f = float64(x)
	case uint32:
		f = float64(x)
	case uint64:
		f = float64(x)
	case json.Number:
		parsed, err := x.Float64()
		if err != nil {
			return 0, fmt.Errorf("invalid number: %w", err)
		}
		f = parsed
	default:
		return 0, fmt.Errorf("expected numeric value, got %T", v)
	}
	if math.IsNaN(f) || math.IsInf(f, 0) {
		return 0, fmt.Errorf("must be a finite number")
	}
	return f, nil
}

func parseFiniteFloat32(v any) (float32, error) {
	f, err := parseFiniteFloat64(v)
	if err != nil {
		return 0, err
	}
	if math.Abs(f) > math.MaxFloat32 {
		return 0, fmt.Errorf("value %v overflows float32", f)
	}
	f32 := float32(f)
	if math.IsNaN(float64(f32)) || math.IsInf(float64(f32), 0) {
		return 0, fmt.Errorf("must be a finite float32")
	}
	return f32, nil
}

func parseStrictInt64(v any) (int64, error) {
	switch x := v.(type) {
	case int:
		return int64(x), nil
	case int32:
		return int64(x), nil
	case int64:
		return x, nil
	case uint:
		if uint64(x) > math.MaxInt64 {
			return 0, fmt.Errorf("integer overflow")
		}
		return int64(x), nil
	case uint32:
		return int64(x), nil
	case uint64:
		if x > math.MaxInt64 {
			return 0, fmt.Errorf("integer overflow")
		}
		return int64(x), nil
	case json.Number:
		if i, err := x.Int64(); err == nil {
			return i, nil
		}
		f, err := x.Float64()
		if err != nil || math.IsNaN(f) || math.IsInf(f, 0) || math.Trunc(f) != f {
			return 0, fmt.Errorf("must be a finite integer")
		}
		if f < math.MinInt64 || f >= float64(math.MaxInt64) {
			return 0, fmt.Errorf("integer overflow")
		}
		return int64(f), nil
	case float64:
		if math.IsNaN(x) || math.IsInf(x, 0) || math.Trunc(x) != x {
			return 0, fmt.Errorf("must be a finite integer")
		}
		if x < math.MinInt64 || x >= float64(math.MaxInt64) {
			return 0, fmt.Errorf("integer overflow")
		}
		return int64(x), nil
	case float32:
		f := float64(x)
		if math.IsNaN(f) || math.IsInf(f, 0) || math.Trunc(f) != f {
			return 0, fmt.Errorf("must be a finite integer")
		}
		if f < math.MinInt64 || f >= float64(math.MaxInt64) {
			return 0, fmt.Errorf("integer overflow")
		}
		return int64(f), nil
	default:
		return 0, fmt.Errorf("expected integer, got %T", v)
	}
}

func parseStrictInt(v any) (int, error) {
	n, err := parseStrictInt64(v)
	if err != nil {
		return 0, err
	}
	if n < math.MinInt || n > math.MaxInt {
		return 0, fmt.Errorf("integer out of range")
	}
	return int(n), nil
}

func parseStrictInt32(v any) (int32, error) {
	n, err := parseStrictInt64(v)
	if err != nil {
		return 0, err
	}
	if n < math.MinInt32 || n > math.MaxInt32 {
		return 0, fmt.Errorf("int32 out of range")
	}
	return int32(n), nil
}

func parseStrictUint32(v any) (uint32, error) {
	n, err := parseStrictInt64(v)
	if err != nil {
		return 0, err
	}
	if n < 0 || n > math.MaxUint32 {
		return 0, fmt.Errorf("must be a non-negative uint32")
	}
	return uint32(n), nil
}

func parseStrictUint64(v any) (uint64, error) {
	switch x := v.(type) {
	case uint64:
		return x, nil
	case uint:
		return uint64(x), nil
	case uint32:
		return uint64(x), nil
	}
	n, err := parseStrictInt64(v)
	if err != nil {
		return 0, err
	}
	if n < 0 {
		return 0, fmt.Errorf("must be >= 0")
	}
	return uint64(n), nil
}

func parseStrictBool(v any) (bool, error) {
	b, ok := v.(bool)
	if !ok {
		return false, fmt.Errorf("expected bool, got %T", v)
	}
	return b, nil
}
