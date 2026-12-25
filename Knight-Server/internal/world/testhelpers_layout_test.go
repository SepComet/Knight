package world

import (
	"testing"
	"time"

	knight "knight-server/protogen"
)

// newRoomOnMap 构造网格地牢房间，并把起始节点强制替换为指定预制房模板（含其 RoomRole），
// 供针对单张地图的单元测试使用（替代已删除的线性模式 mapIDs 配置）。
// 节点门掩码保持真实网格拓扑不变；玩家重置到该模板 start 组出生点。
func newRoomOnMap(cfg roomConfig, mapID uint32) (*Room, []*knight.SpawnAssignment) {
	room, _ := newRoom(cfg)
	spawns := forceRoomMap(room, mapID)
	return room, spawns
}

// forceRoomMap 将房间当前节点替换为 mapID 模板（仅限加载阶段调用），返回新的出生点分配。
func forceRoomMap(room *Room, mapID uint32) []*knight.SpawnAssignment {
	m, ok := GetMap(mapID)
	if !ok {
		panic("forceRoomMap: unknown map id")
	}
	cur := room.floor.CurrentNode()
	cur.MapID = mapID
	cur.Role = m.Role
	cur.Cleared = false
	cur.Initialized = false
	if m.Role == RoleBoss {
		room.totalMajorStages = room.floor.MajorStage
	}
	room.mapDef = m
	room.refreshGeom()
	return room.resetPlayersForTransitionKeepLoaded(m.EntrySpawnsFor(DoorNone))
}

// resetPlayersForTransitionKeepLoaded 同 resetPlayersForTransition，但保留玩家 Loaded 标记（测试构造用）。
func (r *Room) resetPlayersForTransitionKeepLoaded(spawnPoints []Vec2) []*knight.SpawnAssignment {
	loaded := make([]bool, len(r.players))
	inv := make([]float32, len(r.players))
	for i, p := range r.players {
		loaded[i] = p.Loaded
		inv[i] = p.InvulnTimer
	}
	spawns := r.resetPlayersForTransition(spawnPoints)
	for i, p := range r.players {
		p.Loaded = loaded[i]
		p.InvulnTimer = inv[i]
	}
	return spawns
}

// openDoorsTo 把当前节点的门掩码强制设为 mask（并为每个方向挂一个已存在的邻居节点），然后重算碰撞几何。
func openDoorsTo(room *Room, mask uint32) {
	cur := room.floor.CurrentNode()
	cur.DoorsMask = mask
	if cur.Neighbors == nil {
		cur.Neighbors = map[uint32]uint32{}
	}
	for _, dir := range AllDoorDirs {
		if mask&dir == 0 {
			delete(cur.Neighbors, dir)
			continue
		}
		if _, ok := cur.Neighbors[dir]; ok {
			continue
		}
		for _, n := range room.floor.Nodes {
			if n.NodeID != cur.NodeID {
				cur.Neighbors[dir] = n.NodeID
				break
			}
		}
	}
	room.refreshGeom()
}

// forceManagerRoomMap 在开局后（加载阶段）把 uid 所在对局的当前节点替换为 mapID 模板。
func forceManagerRoomMap(t *testing.T, mgr *Manager, uid uint64, mapID uint32) *Room {
	t.Helper()
	room := mgr.roomForUID(uid)
	if room == nil {
		t.Fatalf("no room for uid %d", uid)
	}
	forceRoomMap(room, mapID)
	return room
}

// linkNeighbor 为当前节点 dir 方向挂一个指向 mapID 模板的未初始化邻居（保留其他门），返回邻居节点。
func linkNeighbor(room *Room, dir uint32, mapID uint32) *FloorNodeState {
	m, ok := GetMap(mapID)
	if !ok {
		panic("linkNeighbor: unknown map id")
	}
	cur := room.floor.CurrentNode()
	var nb *FloorNodeState
	for _, n := range room.floor.Nodes {
		if n.NodeID != cur.NodeID {
			nb = n
			break
		}
	}
	nb.MapID, nb.Role, nb.Initialized, nb.Cleared = mapID, m.Role, false, false
	nb.Enemies, nb.Pickups, nb.ShopStands, nb.Destructibles = nil, nil, nil, nil
	if m.Role == RoleBoss {
		room.totalMajorStages = room.floor.MajorStage
	}
	cur.DoorsMask |= dir
	if cur.Neighbors == nil {
		cur.Neighbors = map[uint32]uint32{}
	}
	cur.Neighbors[dir] = nb.NodeID
	room.refreshGeom()
	return nb
}

// killCurrentWaveEnemies 彻底击杀当前波次所有存活怪（兼容 D3 重盾卫兵正面减伤、护盾图腾师连线减伤与分裂史莱姆二段分裂）。
func killCurrentWaveEnemies(room *Room, killer *PlayerEntity) {
	var attackerID uint32
	var attackerUID uint64
	if killer != nil {
		attackerID = killer.EntityID
		attackerUID = killer.UID
	}
	for pass := 0; pass < 8 && room.aliveEnemyCount() > 0 && room.phase != phaseClosed; pass++ {
		for _, e := range append([]*EnemyEntity(nil), room.enemies...) {
			if e.Alive {
				room.damageEnemyWithOptions(attackerID, attackerUID, e, e.HP*10+100, e.Pos, damageEnemyOptions{
					TriggerHitMarks:   true,
					BypassFrontShield: true,
				})
			}
		}
	}
}

// clearAllRoomWaves 清理当前房间所有剩余波次的怪物（含推进 1.2s 波次预警期）直至房间清完开门或结束。
func clearAllRoomWaves(room *Room, killer *PlayerEntity) {
	for round := 0; round < 6; round++ {
		killCurrentWaveEnemies(room, killer)
		room.Tick(time.Second / 30)
		if room.doorOpen || room.phase == phaseClosed {
			return
		}
		for i := 0; i < 45 && room.waveWarningActive; i++ {
			room.Tick(time.Second / 30)
		}
	}
}
