package world

import (
	"errors"
	"fmt"
	"math"
	"strings"
	"time"

	"knight-server/internal/event"

	knight "knight-server/protogen"
)

// Spectator / GM 操作哨兵错误（供管理后台精准映射 HTTP 状态码）。
var (
	ErrRoomNotFound     = errors.New("room not found")
	ErrInvalidGMCommand = errors.New("invalid gm command")
	ErrPlayerNotInRoom  = errors.New("player not in room")
	ErrNoActiveBoss     = errors.New("no active boss in current room")
	ErrGMTimeout        = errors.New("gm command timed out")
)

// gmPostTimeout 为跨 goroutine 经 runner.Post 采样雷达或投递 GM 指令的默认超时上限。
var gmPostTimeout = 500 * time.Millisecond

// RadarFloorNode 5×5 网格地牢节点拓扑快照（供上帝视角小地图渲染）。
type RadarFloorNode struct {
	NodeID    uint32 `json:"node_id"`
	GridX     int32  `json:"grid_x"`
	GridY     int32  `json:"grid_y"`
	Role      uint32 `json:"role"`
	RoleName  string `json:"role_name"`
	Visited   bool   `json:"visited"`
	Cleared   bool   `json:"cleared"`
	DoorsMask uint32 `json:"doors_mask"`
	Current   bool   `json:"current"`
}

// RadarPlayer 战斗雷达中的玩家实时状态快照。
type RadarPlayer struct {
	UID         uint64  `json:"uid,string"`
	Name        string  `json:"name"`
	CharacterID uint32  `json:"character_id"`
	WeaponID    uint32  `json:"weapon_id"`
	X           float64 `json:"x"`
	Y           float64 `json:"y"`
	AimAngle    float64 `json:"aim_angle"`
	HP          int32   `json:"hp"`
	MaxHP       int32   `json:"max_hp"`
	Shield      int32   `json:"shield"`
	MaxShield   int32   `json:"max_shield"`
	Energy      int32   `json:"energy"`
	MaxEnergy   int32   `json:"max_energy"`
	Gold        uint32  `json:"gold"`
	Alive       bool    `json:"alive"`
}

// RadarEnemy 战斗雷达中的怪物/Boss 实时状态快照。
type RadarEnemy struct {
	ID       uint32  `json:"id"`
	ConfigID uint32  `json:"config_id"`
	Name     string  `json:"name"`
	X        float64 `json:"x"`
	Y        float64 `json:"y"`
	HP       int32   `json:"hp"`
	MaxHP    int32   `json:"max_hp"`
	Elite    bool    `json:"elite"`
	Boss     bool    `json:"boss"`
	AIState  string  `json:"ai_state"`
}

// RadarShopStand 战斗雷达中的商店商品展台快照。
type RadarShopStand struct {
	ID           uint32  `json:"id"`
	Slot         int     `json:"slot"`
	X            float64 `json:"x"`
	Y            float64 `json:"y"`
	ItemConfigID uint32  `json:"item_config_id"`
	Price        uint32  `json:"price"`
	Sold         bool    `json:"sold"`
}

// RadarOre 战斗雷达中的可破坏矿石快照。
type RadarOre struct {
	ID       uint32  `json:"id"`
	ConfigID uint32  `json:"config_id"`
	X        float64 `json:"x"`
	Y        float64 `json:"y"`
	HP       int32   `json:"hp"`
	MaxHP    int32   `json:"max_hp"`
}

// RadarPickup 战斗雷达中的地面拾取物快照。
type RadarPickup struct {
	ID       uint32  `json:"id"`
	ConfigID uint32  `json:"config_id"`
	X        float64 `json:"x"`
	Y        float64 `json:"y"`
}

// RadarProjectile 战斗雷达中的飞行弹道快照。
type RadarProjectile struct {
	ID         uint32  `json:"id"`
	X          float64 `json:"x"`
	Y          float64 `json:"y"`
	VX         float64 `json:"vx"`
	VY         float64 `json:"vy"`
	FromPlayer bool    `json:"from_player"`
}

// RadarField 战斗雷达中的部署型战场交互物快照。
type RadarField struct {
	ID          uint32  `json:"id"`
	Kind        int32   `json:"kind"`
	OwnerID     uint32  `json:"owner_id"`
	X           float64 `json:"x"`
	Y           float64 `json:"y"`
	Radius      float64 `json:"radius"`
	DirAngle    float64 `json:"dir_angle"`
	ChargeRatio float64 `json:"charge_ratio"`
	Tier        uint32  `json:"tier"`
}

// RadarFrame 单帧上帝视角实时地牢雷达快照（动态尺寸 width×height + 5×5 拓扑 + 全量实体）。
type RadarFrame struct {
	RoomID        uint32            `json:"room_id"`
	Stage         string            `json:"stage"`
	MajorStage    uint32            `json:"major_stage"`
	MinorStage    uint32            `json:"minor_stage"`
	Seed          uint64            `json:"seed,string"`
	ElapsedSec    uint32            `json:"elapsed_sec"`
	MapID         uint32            `json:"map_id"`
	RoomName      string            `json:"room_name"`
	Width         int               `json:"width"`
	Height        int               `json:"height"`
	Walls         [][4]float64      `json:"walls"`
	DoorsMask     uint32            `json:"doors_mask"`
	DoorOpen      bool              `json:"door_open"`
	CurrentNodeID uint32            `json:"current_node_id"`
	FloorNodes    []RadarFloorNode  `json:"floor_nodes"`
	Players       []RadarPlayer     `json:"players"`
	Enemies       []RadarEnemy      `json:"enemies"`
	ShopStands    []RadarShopStand  `json:"shop_stands"`
	Ores          []RadarOre        `json:"ores"`
	Pickups       []RadarPickup     `json:"pickups"`
	Projectiles   []RadarProjectile `json:"projectiles"`
	Fields        []RadarField      `json:"fields"`
}

// GMCommand 地牢导演实时干预指令（严格经 tick.Runner.Post 在模拟 goroutine 上执行）。
type GMCommand struct {
	Command  string `json:"command"`
	UID      uint64 `json:"uid,string,omitempty"`
	ConfigID uint32 `json:"config_id,omitempty"`
	Reason   string `json:"reason"`
}

// SpectateRoom 经 tick.Runner.Post 安全采样指定战斗房的一帧只读 RadarFrame。
// 零竞态：房间内部状态仅在模拟 goroutine 上读取；若房间不存在、已关闭或 Runner 未运行/已停止则超时返回 (zero, false)。
func (m *Manager) SpectateRoom(roomID uint32) (RadarFrame, bool) {
	m.mu.RLock()
	room, ok := m.rooms[roomID]
	m.mu.RUnlock()
	if !ok || room == nil || m.runner == nil {
		return RadarFrame{}, false
	}

	type result struct {
		frame RadarFrame
		ok    bool
	}
	ch := make(chan result, 1)
	m.runner.Post(func() {
		if room.phase == phaseClosed {
			ch <- result{ok: false}
			return
		}
		ch <- result{frame: room.buildRadarFrame(), ok: true}
	})

	timer := time.NewTimer(gmPostTimeout)
	defer timer.Stop()
	select {
	case res := <-ch:
		return res.frame, res.ok
	case <-timer.C:
		return RadarFrame{}, false
	}
}

// ExecuteGM 经 tick.Runner.Post 在模拟 goroutine 上安全执行战斗房 GM 导演指令。
// 支持指令："airdrop" | "clear_enemies" | "boss_phase2" | "kick"。
func (m *Manager) ExecuteGM(roomID uint32, cmd GMCommand) (string, error) {
	cmd.Command = strings.TrimSpace(cmd.Command)
	switch cmd.Command {
	case "airdrop":
		if !isValidAirdropConfigID(DefaultConfigRegistry().Current(), cmd.ConfigID) {
			return "", fmt.Errorf("%w: unsupported airdrop config_id=%d (allowed: potions 1..5 or valid weapon boxes 100+weapon_id)", ErrInvalidGMCommand, cmd.ConfigID)
		}
	case "clear_enemies", "boss_phase2":
		// no extra pre-check required
	case "kick":
		if cmd.UID == 0 {
			return "", fmt.Errorf("%w: kick requires non-zero uid", ErrInvalidGMCommand)
		}
	default:
		return "", fmt.Errorf("%w: unsupported command %q", ErrInvalidGMCommand, cmd.Command)
	}

	m.mu.RLock()
	room, ok := m.rooms[roomID]
	m.mu.RUnlock()
	if !ok || room == nil {
		return "", ErrRoomNotFound
	}
	if m.runner == nil {
		return "", ErrGMTimeout
	}

	type gmResult struct {
		detail string
		err    error
	}
	ch := make(chan gmResult, 1)
	m.runner.Post(func() {
		detail, err := room.executeGM(cmd, m)
		ch <- gmResult{detail: detail, err: err}
	})

	timer := time.NewTimer(gmPostTimeout)
	defer timer.Stop()
	select {
	case res := <-ch:
		return res.detail, res.err
	case <-timer.C:
		return "", ErrGMTimeout
	}
}

func isValidAirdropConfigID(snap *GameConfigSnapshot, configID uint32) bool {
	if configID >= PickupConfigSmallHealth && configID <= PickupConfigRestorePotion {
		return true
	}
	if configID > PickupConfigWeaponBase {
		wID := configID - PickupConfigWeaponBase
		if snap != nil {
			return snap.HasWeapon(wID)
		}
		return IsValidWeaponID(wID)
	}
	return false
}

func (r *Room) buildRadarFrame() RadarFrame {
	var (
		majorStage    uint32
		minorStage    uint32
		stage         string
		currentNodeID uint32
		doorsMask     uint32
		floorNodes    []RadarFloorNode
	)
	if r.floor != nil {
		majorStage = r.floor.MajorStage
		minorStage = r.floor.MinorStage
		stage = fmt.Sprintf("%d-%d", majorStage, minorStage)
		currentNodeID = r.floor.CurrentNodeID
		if cur := r.floor.CurrentNode(); cur != nil {
			doorsMask = cur.DoorsMask
		}
		floorNodes = make([]RadarFloorNode, 0, len(r.floor.Nodes))
		for _, n := range r.floor.Nodes {
			floorNodes = append(floorNodes, RadarFloorNode{
				NodeID:    n.NodeID,
				GridX:     n.GridX,
				GridY:     n.GridY,
				Role:      uint32(n.Role),
				RoleName:  n.Role.String(),
				Visited:   n.Visited,
				Cleared:   n.Cleared,
				DoorsMask: n.DoorsMask,
				Current:   n.NodeID == currentNodeID,
			})
		}
	} else {
		floorNodes = make([]RadarFloorNode, 0)
	}

	// 静态墙体 + 无邻居方向封死挡板，让 Canvas 雷达清晰呈现实际可通行边界与已连接门洞。
	walls := make([][4]float64, 0, len(r.mapDef.Walls)+4)
	for _, w := range r.mapDef.Walls {
		walls = append(walls, [4]float64{float64(w.MinX), float64(w.MinY), float64(w.MaxX), float64(w.MaxY)})
	}
	for _, dir := range AllDoorDirs {
		if doorsMask&dir == 0 {
			for _, b := range r.mapDef.Doors[dir].Blockers {
				walls = append(walls, [4]float64{float64(b.MinX), float64(b.MinY), float64(b.MaxX), float64(b.MaxY)})
			}
		}
	}

	players := make([]RadarPlayer, 0, len(r.players))
	for _, p := range r.players {
		if p == nil {
			continue
		}
		players = append(players, RadarPlayer{
			UID:         p.UID,
			Name:        "",
			CharacterID: p.ConfigID,
			WeaponID:    p.WeaponID,
			X:           float64(p.Pos.X),
			Y:           float64(p.Pos.Y),
			AimAngle:    float64(p.Facing),
			HP:          p.HP,
			MaxHP:       p.MaxHP,
			Shield:      p.Shield,
			MaxShield:   p.MaxShield,
			Energy:      p.Energy,
			MaxEnergy:   p.MaxEnergy,
			Gold:        p.Gold,
			Alive:       p.Alive,
		})
	}

	enemies := make([]RadarEnemy, 0, len(r.enemies))
	for _, e := range r.enemies {
		if e == nil || !e.Alive {
			continue
		}
		cfg := r.enemyConfig(e.ConfigID, e.IsBoss)
		name := cfg.DisplayName
		if name == "" {
			name = cfg.CodeName
		}
		enemies = append(enemies, RadarEnemy{
			ID:       e.EntityID,
			ConfigID: e.ConfigID,
			Name:     name,
			X:        float64(e.Pos.X),
			Y:        float64(e.Pos.Y),
			HP:       e.HP,
			MaxHP:    e.MaxHP,
			Elite:    e.IsElite,
			Boss:     e.IsBoss,
			AIState:  enemyAIStateLabel(e),
		})
	}

	shopStands := make([]RadarShopStand, 0, len(r.shopStands))
	for _, s := range r.shopStands {
		if s == nil {
			continue
		}
		shopStands = append(shopStands, RadarShopStand{
			ID:           s.EntityID,
			Slot:         s.SlotIndex,
			X:            float64(s.Pos.X),
			Y:            float64(s.Pos.Y),
			ItemConfigID: s.ItemConfigID,
			Price:        s.Price,
			Sold:         s.Sold,
		})
	}

	ores := make([]RadarOre, 0, len(r.destructibles))
	for _, d := range r.destructibles {
		if d == nil || !d.Alive {
			continue
		}
		ores = append(ores, RadarOre{
			ID:       d.EntityID,
			ConfigID: d.ConfigID,
			X:        float64(d.Pos.X),
			Y:        float64(d.Pos.Y),
			HP:       d.HP,
			MaxHP:    d.MaxHP,
		})
	}

	pickups := make([]RadarPickup, 0, len(r.pickups))
	for _, pk := range r.pickups {
		if pk == nil {
			continue
		}
		pickups = append(pickups, RadarPickup{
			ID:       pk.EntityID,
			ConfigID: pk.ConfigID,
			X:        float64(pk.Pos.X),
			Y:        float64(pk.Pos.Y),
		})
	}

	projectiles := make([]RadarProjectile, 0, len(r.projectiles))
	for _, proj := range r.projectiles {
		if proj == nil {
			continue
		}
		projectiles = append(projectiles, RadarProjectile{
			ID:         proj.EntityID,
			X:          float64(proj.Pos.X),
			Y:          float64(proj.Pos.Y),
			VX:         float64(proj.Vel.X),
			VY:         float64(proj.Vel.Y),
			FromPlayer: proj.FromPlayer,
		})
	}

	fields := make([]RadarField, 0, len(r.fields))
	for _, f := range r.fields {
		if f == nil || f.Duration <= 0 {
			continue
		}
		fields = append(fields, RadarField{
			ID:          f.EntityID,
			Kind:        int32(f.Kind),
			OwnerID:     f.OwnerID,
			X:           float64(f.Pos.X),
			Y:           float64(f.Pos.Y),
			Radius:      float64(f.Radius),
			DirAngle:    float64(f.DirAngle),
			ChargeRatio: float64(f.chargeRatio()),
			Tier:        f.Tier,
		})
	}

	var elapsed uint32
	if !r.startedAt.IsZero() {
		if sec := time.Since(r.startedAt).Seconds(); sec > 0 {
			elapsed = uint32(math.Round(sec))
		}
	}
	roomName := r.mapDef.DisplayName
	if roomName == "" {
		roomName = r.mapDef.Name
	}

	return RadarFrame{
		RoomID:        r.id,
		Stage:         stage,
		MajorStage:    majorStage,
		MinorStage:    minorStage,
		Seed:          r.seed,
		ElapsedSec:    elapsed,
		MapID:         r.mapDef.ID,
		RoomName:      roomName,
		Width:         int(math.Round(float64(r.mapDef.Width))),
		Height:        int(math.Round(float64(r.mapDef.Height))),
		Walls:         walls,
		DoorsMask:     doorsMask,
		DoorOpen:      r.doorOpen,
		CurrentNodeID: currentNodeID,
		FloorNodes:    floorNodes,
		Players:       players,
		Enemies:       enemies,
		ShopStands:    shopStands,
		Ores:          ores,
		Pickups:       pickups,
		Projectiles:   projectiles,
		Fields:        fields,
	}
}

func enemyAIStateLabel(e *EnemyEntity) string {
	if e.IsBoss && e.Phase2 {
		if e.AIState == AIStateBossCharge {
			return "PHASE2_CHARGE"
		}
		return "PHASE2"
	}
	switch e.AIState {
	case AIStateIdle:
		return "IDLE"
	case AIStateChase:
		return "CHASE"
	case AIStateKeepDistance:
		return "KITE"
	case AIStateAttack:
		return "ATTACK"
	case AIStateBossCharge:
		return "CHARGE"
	default:
		return "UNKNOWN"
	}
}

func (r *Room) executeGM(cmd GMCommand, m *Manager) (string, error) {
	if r.phase == phaseClosed {
		return "", ErrRoomNotFound
	}
	switch cmd.Command {
	case "airdrop":
		if r.phase != phaseActive {
			return "", fmt.Errorf("%w: command %q requires active combat phase", ErrInvalidGMCommand, cmd.Command)
		}
		return r.gmAirdrop(cmd.UID, cmd.ConfigID)
	case "clear_enemies":
		if r.phase != phaseActive {
			return "", fmt.Errorf("%w: command %q requires active combat phase", ErrInvalidGMCommand, cmd.Command)
		}
		return r.gmClearEnemies()
	case "boss_phase2":
		if r.phase != phaseActive {
			return "", fmt.Errorf("%w: command %q requires active combat phase", ErrInvalidGMCommand, cmd.Command)
		}
		return r.gmBossPhase2()
	case "kick":
		return r.gmKickPlayer(cmd.UID, cmd.Reason, m)
	default:
		return "", fmt.Errorf("%w: unsupported command %q", ErrInvalidGMCommand, cmd.Command)
	}
}

func (r *Room) gmAirdrop(uid uint64, configID uint32) (string, error) {
	if !isValidAirdropConfigID(r.cfgSnap, configID) {
		return "", fmt.Errorf("%w: unsupported airdrop config_id=%d", ErrInvalidGMCommand, configID)
	}
	var target *PlayerEntity
	if uid != 0 {
		p, ok := r.byUID[uid]
		if !ok {
			return "", fmt.Errorf("%w: uid=%d", ErrPlayerNotInRoom, uid)
		}
		target = p
	} else {
		for _, p := range r.players {
			if p.Alive {
				target = p
				break
			}
		}
		if target == nil && len(r.players) > 0 {
			target = r.players[0]
		}
	}
	if target == nil {
		return "", ErrPlayerNotInRoom
	}

	pos := safeAirdropPos(target.Pos, r.geom)
	pk := &PickupEntity{
		EntityID: r.allocEntityID(),
		ConfigID: configID,
		Pos:      pos,
	}
	r.pickups = append(r.pickups, pk)
	r.broadcastEntitySpawn([]*knight.EntityState{pk.toProto()})
	r.refreshSummary()
	return fmt.Sprintf("airdropped config_id=%d near uid=%d at (%.2f,%.2f)", configID, target.UID, pos.X, pos.Y), nil
}

func safeAirdropPos(origin Vec2, geom CollisionGeom) Vec2 {
	placeR := globalCfg.PickupPlacementRadius
	offsets := []Vec2{
		{X: 0.9, Y: 0},
		{X: -0.9, Y: 0},
		{X: 0, Y: 0.9},
		{X: 0, Y: -0.9},
		{X: 0, Y: 0},
	}
	for _, off := range offsets {
		cand := Vec2{X: origin.X + off.X, Y: origin.Y + off.Y}
		if !circleHitsAnyWall(cand, placeR, geom) {
			return resolveCollisions(cand, placeR, geom)
		}
	}
	return resolveCollisions(origin, placeR, geom)
}

func (r *Room) gmClearEnemies() (string, error) {
	// GM 一键清怪同时清空尚未刷出的后续波次与预警，保证立即解锁房间。
	r.resetWaveState()

	// 清理残余 D3 机制可破坏物（虚空水晶 203 / 巨像巨石掩体 204）。
	var despawnDestIDs []uint32
	for _, d := range r.destructibles {
		if d != nil && d.Alive && (d.ConfigID == DestructibleConfigVoidCrystal || d.ConfigID == DestructibleConfigColossusBoulder) {
			d.HP = 0
			d.Alive = false
			despawnDestIDs = append(despawnDestIDs, d.EntityID)
		}
	}
	if len(despawnDestIDs) > 0 && r.phase != phaseClosed {
		r.broadcastEntityDespawn(despawnDestIDs, knight.DespawnReason_DESPAWN_LIFETIME_END)
	}

	// 清理残余熔岩/毒液危险池（FIELD_HAZARD_POOL）。
	if len(r.fields) > 0 {
		var despawnFieldIDs []uint32
		kept := r.fields[:0]
		for _, f := range r.fields {
			if f != nil && f.Kind == knight.FieldKind_FIELD_HAZARD_POOL {
				despawnFieldIDs = append(despawnFieldIDs, f.EntityID)
				continue
			}
			kept = append(kept, f)
		}
		clear(r.fields[len(kept):])
		r.fields = kept
		if len(despawnFieldIDs) > 0 && r.phase != phaseClosed {
			r.broadcastEntityDespawn(despawnFieldIDs, knight.DespawnReason_DESPAWN_LIFETIME_END)
		}
	}

	snapshot := append([]*EnemyEntity(nil), r.enemies...)
	// 预清理全部待清敌怪/Boss 的无敌、护盾、机制位、连线与分裂标记，防止 GM 清怪触发二次分裂或减伤残留。
	for _, e := range snapshot {
		if e == nil || !e.Alive {
			continue
		}
		e.InvulnActive = false
		e.ShieldTimer = 0
		e.BossMechFlags = 0
		e.LinkedTargetID = 0
		e.HiveCrystalPhaseActive = false
		e.HiveCrystalIDs = nil
		e.HiveCrystalTimer = 0
		e.clearTelegraph()
		if e.ConfigID == EnemyConfigSplitter {
			e.IsSplitChild = true
		}
	}

	killed := 0
	for _, e := range snapshot {
		if e == nil || !e.Alive {
			continue
		}
		e.InvulnActive = false
		e.ShieldTimer = 0
		e.BossMechFlags = 0
		e.LinkedTargetID = 0
		dmg := e.HP
		if dmg <= 0 {
			dmg = 1
		}
		// 绕过全部减伤/无敌并走标准 damageEnemyWithOptions 死亡路径，确保 DamageEvent / Despawn / 掉落 / BossKills 全部正常触发。
		r.damageEnemyWithOptions(0, 0, e, dmg, e.Pos, damageEnemyOptions{
			TriggerHitMarks:  false,
			BypassReductions: true,
		})
		killed++
	}

	// 非 Boss 房全部清空后立即触发房间解锁门与奖励宝箱。
	if !r.doorOpen && !r.roomHadBoss && r.aliveEnemyCount() == 0 && r.phase == phaseActive {
		r.unlockClearedRoom()
	}

	r.refreshSummary()
	return fmt.Sprintf("cleared %d enemies in room %d", killed, r.id), nil
}

func (r *Room) gmBossPhase2() (string, error) {
	var bosses []*EnemyEntity
	for _, e := range r.enemies {
		if e != nil && e.Alive && e.IsBoss {
			bosses = append(bosses, e)
		}
	}
	if len(bosses) == 0 {
		return "", ErrNoActiveBoss
	}
	forcedCount := 0
	for _, boss := range bosses {
		cfg := r.enemyConfig(boss.ConfigID, true)
		wasPhase2 := boss.Phase2
		boss.Phase2 = true
		if shieldDur := cfg.StatFixed(EnemyStatPhase2ShieldDurationMs, 0); shieldDur > 0 && boss.ShieldTimer < shieldDur {
			boss.ShieldTimer = shieldDur
		}
		boss.AttackTimer = 0
		if !wasPhase2 {
			r.onBossEnterPhase2(boss)
			forcedCount++
		}
	}
	r.broadcastSnapshots()
	r.refreshSummary()
	if len(bosses) == 1 {
		cfg := r.enemyConfig(bosses[0].ConfigID, true)
		if forcedCount == 0 {
			return fmt.Sprintf("boss %d (%s) already in phase 2", bosses[0].ConfigID, cfg.DisplayName), nil
		}
		return fmt.Sprintf("boss %d (%s) forced into phase 2", bosses[0].ConfigID, cfg.DisplayName), nil
	}
	if forcedCount == 0 {
		return fmt.Sprintf("all %d bosses already in phase 2", len(bosses)), nil
	}
	return fmt.Sprintf("forced %d/%d bosses into phase 2", forcedCount, len(bosses)), nil
}

func (r *Room) gmKickPlayer(uid uint64, reason string, m *Manager) (string, error) {
	if _, ok := r.byUID[uid]; !ok {
		return "", fmt.Errorf("%w: uid=%d", ErrPlayerNotInRoom, uid)
	}
	if reason == "" {
		reason = "gm_kick"
	}

	roomID := r.id
	m.mu.Lock()
	if m.roomOf[uid] == r {
		delete(m.roomOf, uid)
	}
	m.mu.Unlock()

	if empty := r.removePlayer(uid, reason); empty {
		m.runner.RemoveNow(r)
		var removed bool
		m.mu.Lock()
		if m.rooms[roomID] == r {
			delete(m.rooms, roomID)
			removed = true
		}
		m.mu.Unlock()
		if removed {
			event.Publish(m.bus, event.GameEnded, event.GameEndedArgs{
				RoomID: roomID,
				Reason: event.GameEndEmpty,
			})
		}
	}
	return fmt.Sprintf("kicked uid=%d from room %d", uid, roomID), nil
}
