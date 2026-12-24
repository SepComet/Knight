package world

import (
	"encoding/json"
	"math"
	"testing"
	"time"

	"knight-server/internal/event"
	knight "knight-server/protogen"
)

func TestCombatRoomClearSpawnsRewardChestAtSafePosAndNoDuplicateOnBacktrack(t *testing.T) {
	// 1. 校验全部战斗房（Map 2..5 Normal, Map 8 Elite）清怪后均刷 1 个 RewardChest(31) 且坐标绝不碰墙
	for _, mapID := range []uint32{2, 3, 4, 5, 8} {
		sender := newFakeSender()
		room, _ := newRoomOnMap(roomConfig{
			roomID:             1200 + mapID,
			seed:               20260 + uint64(mapID),
			playerUIDs:         []uint64{101},
			loadedTimeoutTicks: 90,
			snapshotEveryTicks: 30,
			moveSpeed:          DefaultMoveSpeed,
			playerRadius:       DefaultPlayerRadius,
			playerHP:           DefaultPlayerHP,
			uidSender:          sender,
		}, mapID)
		room.handleRoomLoaded(101, mapID)
		p := room.byUID[101]
		p.Pos = Vec2{X: 3, Y: 10}

		for _, e := range room.enemies {
			room.damageEnemy(p.EntityID, p.UID, e, e.HP, e.Pos)
		}
		// 推进第 1 波清完 → 1.2s 预警 → 刷出第 2 波 → 清完第 2 波前先清空旧消息，再推进最后 1 tick 触发清怪开门与宝箱广播
		room.Tick(time.Second / 30)
		for i := 0; i < 40 && room.waveWarningActive; i++ {
			room.Tick(time.Second / 30)
		}
		for _, e := range room.enemies {
			room.damageEnemy(p.EntityID, p.UID, e, e.HP, e.Pos)
		}
		sender.drain(101)

		// 推进 1 tick 触发清怪开门 + 刷奖励宝箱
		room.Tick(time.Second / 30)
		if !room.doorOpen || !room.currentRoomCleared {
			t.Fatalf("map %d: expected door open and room cleared", mapID)
		}

		var chests []*PickupEntity
		for _, pk := range room.pickups {
			if pk.ConfigID == PickupConfigRewardChest {
				chests = append(chests, pk)
			}
		}
		if len(chests) != 1 {
			t.Fatalf("map %d: expected exactly 1 RewardChest(31), got %d", mapID, len(chests))
		}
		chest := chests[0]
		if circleHitsAnyWall(chest.Pos, globalCfg.PickupPlacementRadius, room.geom) {
			t.Fatalf("map %d: RewardChest spawned inside/touching wall at %+v", mapID, chest.Pos)
		}
		// Map 4 横墙 [12..18, 9..10] 与 Map 8 中心柱 [14..16, 9..11] 必须避开 (15, 10)
		if (mapID == 4 || mapID == 8) && chest.Pos == (Vec2{X: 15, Y: 10}) {
			t.Fatalf("map %d: RewardChest must avoid center obstacle (15, 10), got %+v", mapID, chest.Pos)
		}

		var sawChestSpawn bool
		for _, env := range sender.drain(101) {
			if es := env.GetEntitySpawn(); es != nil {
				for _, ent := range es.Entities {
					if ent.EntityId == chest.EntityID && ent.ConfigId == PickupConfigRewardChest {
						sawChestSpawn = true
					}
				}
			}
		}
		if !sawChestSpawn {
			t.Fatalf("map %d: expected EntitySpawn broadcast for RewardChest(31)", mapID)
		}

		// 再推进多个 tick 绝不重复刷箱
		room.Tick(time.Second / 30)
		room.Tick(time.Second / 30)
		count := 0
		for _, pk := range room.pickups {
			if pk.ConfigID == PickupConfigRewardChest {
				count++
			}
		}
		if count != 1 {
			t.Fatalf("map %d: RewardChest duplicated across ticks: got %d", mapID, count)
		}
	}

	// 2. 非战斗房（Start=1, Supply=6/7, Shop=10, Ore=11, Portal=12, Boss=9）绝不刷清房奖励宝箱
	for _, mapID := range []uint32{1, 6, 7, 9, 10, 11, 12} {
		sender := newFakeSender()
		room, _ := newRoomOnMap(roomConfig{
			roomID:             1300 + mapID,
			seed:               30360 + uint64(mapID),
			playerUIDs:         []uint64{101},
			loadedTimeoutTicks: 90,
			snapshotEveryTicks: 30,
			moveSpeed:          DefaultMoveSpeed,
			playerRadius:       DefaultPlayerRadius,
			playerHP:           DefaultPlayerHP,
			uidSender:          sender,
		}, mapID)
		room.handleRoomLoaded(101, mapID)
		p := room.byUID[101]
		for _, e := range room.enemies {
			room.damageEnemy(p.EntityID, p.UID, e, e.HP, e.Pos)
		}
		room.Tick(time.Second / 30)
		for _, pk := range room.pickups {
			if pk.ConfigID == PickupConfigRewardChest {
				t.Fatalf("non-combat map %d (role=%d) must never spawn RewardChest(31)", mapID, room.mapDef.Role)
			}
		}
	}
}

func TestRewardChestOpenFullStatsAndThreeTierDistribution(t *testing.T) {
	// 同时验证普通房（小药水、无额外大金币）与精英房（大药水、资源档额外 +1 大金币）
	for _, tc := range []struct {
		name    string
		mapID   uint32
		isElite bool
	}{
		{"normal_room", 2, false},
		{"elite_room", 8, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			sender := newFakeSender()
			room, _ := newRoomOnMap(roomConfig{
				roomID:             1400 + tc.mapID,
				seed:               778899 + uint64(tc.mapID),
				playerUIDs:         []uint64{101},
				playerLoadouts:     []event.PlayerLoadout{{UID: 101, CharacterID: CharacterConfigKnight, WeaponID: WeaponConfigRifle, CharacterLevel: 1}},
				loadedTimeoutTicks: 90,
				snapshotEveryTicks: 30,
				moveSpeed:          DefaultMoveSpeed,
				playerRadius:       DefaultPlayerRadius,
				playerHP:           DefaultPlayerHP,
				uidSender:          sender,
			}, tc.mapID)
			room.handleRoomLoaded(101, tc.mapID)
			p := room.byUID[101]
			p.SecondaryWeaponID = WeaponConfigShotgun
			p.HP = p.MaxHP
			p.Energy = p.MaxEnergy
			p.Pos = safeChestSpawnPos(room.geom)

			// 满血满蓝可开启宝箱，不拒收
			if ok, reason := evaluateItemApply(p, PickupConfigRewardChest); !ok || reason != knight.PickupRejectReason_PICKUP_REJECT_NONE {
				t.Fatalf("RewardChest rejected for full-stats player: ok=%v reason=%v", ok, reason)
			}

			g := Global()
			var resourceHits, potionHits, weaponHits int
			var seenHP, seenEN bool
			const trials = 600
			for i := 0; i < trials; i++ {
				room.pickups = []*PickupEntity{{
					EntityID: room.allocEntityID(),
					ConfigID: PickupConfigRewardChest,
					Pos:      p.Pos,
				}}
				chestID := room.pickups[0].EntityID
				prevPrimary, prevSecondary := p.WeaponID, p.SecondaryWeaponID
				sender.drain(101)

				room.tryPickupInteract(p)

				// 绝不修改玩家武器（单次按键只开箱，不自动拾取/装备刚掉出的战利品）
				if p.WeaponID != prevPrimary || p.SecondaryWeaponID != prevSecondary {
					t.Fatalf("opening chest auto-equipped weapon on same interact")
				}

				// 验证无 PickupRejected、有 1 次 ItemPicked(31)、有 1 次 DESPAWN_CONSUMED 且地面无旧箱残留
				var gotPicked, gotDespawn bool
				for _, env := range sender.drain(101) {
					if pr := env.GetPickupRejected(); pr != nil {
						t.Fatalf("unexpected PickupRejected opening RewardChest: %+v", pr)
					}
					if ip := env.GetItemPicked(); ip != nil && ip.ItemEntityId == chestID && ip.ItemConfigId == PickupConfigRewardChest {
						gotPicked = true
					}
					if ed := env.GetEntityDespawn(); ed != nil && ed.Reason == knight.DespawnReason_DESPAWN_CONSUMED {
						for _, id := range ed.EntityIds {
							if id == chestID {
								gotDespawn = true
							}
						}
					}
				}
				if !gotPicked || !gotDespawn {
					t.Fatalf("missing ItemPicked(%v) or DESPAWN_CONSUMED(%v) for chest %d", gotPicked, gotDespawn, chestID)
				}

				var orbs, smallGold, largeGold, smallHP, smallEN, largeHP, largeEN, weapons int
				for _, pk := range room.pickups {
					if pk.EntityID == chestID || pk.ConfigID == PickupConfigRewardChest {
						t.Fatalf("RewardChest remained on ground after opening: %+v", pk)
					}
					switch pk.ConfigID {
					case PickupConfigEnergyOrb:
						orbs++
					case PickupConfigSmallGold:
						smallGold++
					case PickupConfigLargeGold:
						largeGold++
					case PickupConfigSmallHealth:
						smallHP++
					case PickupConfigSmallEnergy:
						smallEN++
					case PickupConfigLargeHealth:
						largeHP++
					case PickupConfigLargeEnergy:
						largeEN++
					default:
						if pk.ConfigID > PickupConfigWeaponBase && IsValidWeaponID(pk.ConfigID-PickupConfigWeaponBase) {
							wID := pk.ConfigID - PickupConfigWeaponBase
							if wID == p.WeaponID || wID == p.SecondaryWeaponID {
								t.Fatalf("RewardChest weapon tier dropped already-owned weapon %d", wID)
							}
							weapons++
						} else {
							t.Fatalf("RewardChest dropped unexpected item config_id=%d", pk.ConfigID)
						}
					}
				}

				totalPotions := smallHP + smallEN + largeHP + largeEN
				switch {
				case weapons == 1:
					weaponHits++
					if orbs != 2 || smallGold != 0 || largeGold != 0 || totalPotions != 0 {
						t.Fatalf("weapon tier unexpected bundle: orbs=%d sg=%d lg=%d potions=%d", orbs, smallGold, largeGold, totalPotions)
					}
				case totalPotions == 1:
					potionHits++
					if tc.isElite {
						if smallHP != 0 || smallEN != 0 || (largeHP+largeEN) != 1 {
							t.Fatalf("elite potion tier must upgrade to LargeHealth/LargeEnergy: sHP=%d sEN=%d lHP=%d lEN=%d", smallHP, smallEN, largeHP, largeEN)
						}
						if largeHP == 1 {
							seenHP = true
						}
						if largeEN == 1 {
							seenEN = true
						}
					} else {
						if largeHP != 0 || largeEN != 0 || (smallHP+smallEN) != 1 {
							t.Fatalf("normal potion tier must drop SmallHealth/SmallEnergy: sHP=%d sEN=%d lHP=%d lEN=%d", smallHP, smallEN, largeHP, largeEN)
						}
						if smallHP == 1 {
							seenHP = true
						}
						if smallEN == 1 {
							seenEN = true
						}
					}
					if orbs != 2 || smallGold != 1 || largeGold != 0 {
						t.Fatalf("potion tier unexpected extras: orbs=%d sg=%d lg=%d", orbs, smallGold, largeGold)
					}
				default:
					resourceHits++
					wantLargeGold := 0
					if tc.isElite {
						wantLargeGold = 1
					}
					if orbs < g.RewardChestEnergyMin || orbs > g.RewardChestEnergyMax ||
						smallGold < g.RewardChestGoldMin || smallGold > g.RewardChestGoldMax ||
						largeGold != wantLargeGold || weapons != 0 || totalPotions != 0 {
						t.Fatalf("resource tier unexpected bundle: orbs=%d sg=%d lg=%d (want %d)", orbs, smallGold, largeGold, wantLargeGold)
					}
				}
			}

			// 70% : 20% : 10% over 600 trials → 期望 420 / 120 / 60
			if resourceHits < 350 || resourceHits > 490 ||
				potionHits < 70 || potionHits > 175 ||
				weaponHits < 25 || weaponHits > 105 ||
				!seenHP || !seenEN {
				t.Fatalf("RewardChest 3-tier distribution out of bounds (N=%d): resource=%d potion=%d weapon=%d seenHP=%v seenEN=%v",
					trials, resourceHits, potionHits, weaponHits, seenHP, seenEN)
			}
		})
	}
}

func TestWeaponChestSupplyRoomGuaranteedUnownedWeaponAndAllOwnedFallback(t *testing.T) {
	for _, mapID := range []uint32{6, 7} {
		sender := newFakeSender()
		room, _ := newRoomOnMap(roomConfig{
			roomID:             1500 + mapID,
			seed:               88800 + uint64(mapID),
			playerUIDs:         []uint64{101, 102},
			playerLoadouts: []event.PlayerLoadout{
				{UID: 101, CharacterID: CharacterConfigKnight, WeaponID: WeaponConfigRifle, CharacterLevel: 1},
				{UID: 102, CharacterID: CharacterConfigRanger, WeaponID: WeaponConfigShotgun, CharacterLevel: 1},
			},
			loadedTimeoutTicks: 90,
			snapshotEveryTicks: 30,
			moveSpeed:          DefaultMoveSpeed,
			playerRadius:       DefaultPlayerRadius,
			playerHP:           DefaultPlayerHP,
			uidSender:          sender,
		}, mapID)
		room.handleRoomLoaded(101, mapID)
		room.handleRoomLoaded(102, mapID)

		if len(room.pickups) != 1 || room.pickups[0].ConfigID != PickupConfigWeaponChest {
			t.Fatalf("map %d: expected 1 WeaponChest(32), got %+v", mapID, room.pickups)
		}
		wantPos := Vec2{X: room.mapDef.Width / 2, Y: room.mapDef.Height / 2}
		if room.pickups[0].Pos != wantPos {
			t.Fatalf("map %d: WeaponChest pos = %+v, want %+v", mapID, room.pickups[0].Pos, wantPos)
		}

		p1 := room.byUID[101]
		p2 := room.byUID[102]
		p1.SecondaryWeaponID = WeaponConfigBurst
		p2.SecondaryWeaponID = WeaponConfigGrenade
		p1.Pos = room.pickups[0].Pos

		// 100 轮开启验证 100% 出随机武器箱，且过滤全队已持有的 4 把武器
		for i := 0; i < 100; i++ {
			room.pickups = []*PickupEntity{{
				EntityID: room.allocEntityID(),
				ConfigID: PickupConfigWeaponChest,
				Pos:      wantPos,
			}}
			room.tryPickupInteract(p1)
			if len(room.pickups) != 1 {
				t.Fatalf("WeaponChest must drop exactly 1 weapon crate, got %d", len(room.pickups))
			}
			cfgID := room.pickups[0].ConfigID
			if cfgID <= PickupConfigWeaponBase || !IsValidWeaponID(cfgID-PickupConfigWeaponBase) {
				t.Fatalf("WeaponChest dropped non-weapon config_id=%d", cfgID)
			}
			wID := cfgID - PickupConfigWeaponBase
			if wID == p1.WeaponID || wID == p1.SecondaryWeaponID || wID == p2.WeaponID || wID == p2.SecondaryWeaponID {
				t.Fatalf("WeaponChest dropped already-owned party weapon %d", wID)
			}
		}

		// 全队持有全部 7 把武器时兜底返回有效武器，绝不 panic
		allW := AllWeapons()
		if len(allW) <= 8 {
			extraRoom, _ := newRoomOnMap(roomConfig{
				roomID:             1550 + mapID,
				seed:               99900 + uint64(mapID),
				playerUIDs:         []uint64{1, 2, 3, 4},
				loadedTimeoutTicks: 90,
				snapshotEveryTicks: 30,
				moveSpeed:          DefaultMoveSpeed,
				playerRadius:       DefaultPlayerRadius,
				playerHP:           DefaultPlayerHP,
				uidSender:          sender,
			}, mapID)
			for idx, w := range allW {
				pl := extraRoom.players[idx/2]
				if idx%2 == 0 {
					pl.WeaponID = w.ID
				} else {
					pl.SecondaryWeaponID = w.ID
				}
			}
			for i := 0; i < 20; i++ {
				wID := extraRoom.pickRandomUnownedWeaponID(extraRoom.rng)
				if !IsValidWeaponID(wID) {
					t.Fatalf("all-owned fallback returned invalid weapon id=%d", wID)
				}
			}
		}
	}
}

func TestChestBacktrackPersistenceAndSameTickDualContest(t *testing.T) {
	// 1. 网格地牢切房回溯：未开奖励箱保留、已开奖励箱绝不重生，且战斗房回溯绝不重刷奖励箱
	sender := newFakeSender()
	room, _ := newRoom(roomConfig{
		roomID:             1601,
		seed:               202612,
		totalMinorStages:   3,
		playerUIDs:         []uint64{101},
		loadedTimeoutTicks: 90,
		snapshotEveryTicks: 30,
		moveSpeed:          DefaultMoveSpeed,
		playerRadius:       DefaultPlayerRadius,
		playerHP:           DefaultPlayerHP,
		uidSender:          sender,
	})
	room.floor = GenerateFloorGraph(202612, 1, 1, 3)

	originNode := room.floor.CurrentNode()
	room.handleRoomLoadedWithSeq(101, originNode.MapID, room.transitionSeq)

	// 找一个与起点直接相连的普通战斗房
	var combatDir uint32
	var combatNode *FloorNodeState
	for _, dir := range AllDoorDirs {
		if nbID, ok := originNode.Neighbors[dir]; ok {
			nb := room.floor.ByID[nbID]
			if nb != nil && (nb.Role == RoleNormal || nb.Role == RoleElite) {
				combatDir = dir
				combatNode = nb
				break
			}
		}
	}
	if combatNode == nil {
		t.Fatal("expected a combat room adjacent to start node")
	}

	room.transitionToGridNode(combatNode.NodeID, combatDir)
	room.handleRoomLoadedWithSeq(101, combatNode.MapID, room.transitionSeq)
	p := room.byUID[101]
	clearAllRoomWaves(room, p)

	var chest *PickupEntity
	for _, pk := range room.pickups {
		if pk.ConfigID == PickupConfigRewardChest {
			chest = pk
		}
	}
	if chest == nil {
		t.Fatal("combat room clear must spawn RewardChest(31)")
	}
	chestID := chest.EntityID

	// 未开宝箱切回起点再回溯 → 原宝箱保留且数量仍为 1
	room.transitionToGridNode(originNode.NodeID, OppositeDoor(combatDir))
	room.handleRoomLoadedWithSeq(101, originNode.MapID, room.transitionSeq)
	room.transitionToGridNode(combatNode.NodeID, combatDir)
	room.handleRoomLoadedWithSeq(101, combatNode.MapID, room.transitionSeq)

	var preserved int
	var restoredChest *PickupEntity
	for _, pk := range room.pickups {
		if pk.ConfigID == PickupConfigRewardChest {
			preserved++
			restoredChest = pk
		}
	}
	if preserved != 1 || restoredChest == nil || restoredChest.EntityID != chestID {
		t.Fatalf("unopened RewardChest should persist across backtrack: count=%d got=%+v wantID=%d", preserved, restoredChest, chestID)
	}

	// 开启该宝箱后再次切房回溯 → 绝不重生，且保留在地的战利品 SpawnTick 复位为 0
	p.Pos = restoredChest.Pos
	room.tryPickupInteract(p)
	room.transitionToGridNode(originNode.NodeID, OppositeDoor(combatDir))
	room.handleRoomLoadedWithSeq(101, originNode.MapID, room.transitionSeq)
	room.transitionToGridNode(combatNode.NodeID, combatDir)
	room.handleRoomLoadedWithSeq(101, combatNode.MapID, room.transitionSeq)
	for _, pk := range room.pickups {
		if pk.SpawnTick != 0 {
			t.Fatalf("restored pickup %d expected SpawnTick=0 after backtrack, got %d", pk.EntityID, pk.SpawnTick)
		}
	}
	room.Tick(time.Second / 30)
	for _, pk := range room.pickups {
		if pk.ConfigID == PickupConfigRewardChest {
			t.Fatalf("opened RewardChest must not respawn on backtrack: %+v", pk)
		}
	}

	// 2. 双人同 Tick 抢开同一宝箱（RewardChest 31 & WeaponChest 32）：
	//    玩家 1 成功开箱，玩家 2 绝不在同 Tick 盲拾/盲换刚爆出的武器或药水、不收到误发 PickupRejected；
	//    推进到下一 Tick 后，玩家 2 再按 BTN_INTERACT 可正常拾取地面战利品。
	for _, chestCfg := range []uint32{PickupConfigRewardChest, PickupConfigWeaponChest} {
		sender2 := newFakeSender()
		room2, _ := newRoomOnMap(roomConfig{
			roomID:             1610 + chestCfg,
			seed:               99000 + uint64(chestCfg),
			playerUIDs:         []uint64{101, 102},
			playerLoadouts: []event.PlayerLoadout{
				{UID: 101, CharacterID: CharacterConfigKnight, WeaponID: WeaponConfigRifle, CharacterLevel: 1},
				{UID: 102, CharacterID: CharacterConfigKnight, WeaponID: WeaponConfigRifle, CharacterLevel: 1},
			},
			loadedTimeoutTicks: 90,
			snapshotEveryTicks: 30,
			moveSpeed:          DefaultMoveSpeed,
			playerRadius:       DefaultPlayerRadius,
			playerHP:           DefaultPlayerHP,
			uidSender:          sender2,
		}, 6)
		room2.handleRoomLoaded(101, 6)
		room2.handleRoomLoaded(102, 6)

		p1 := room2.byUID[101]
		p2 := room2.byUID[102]
		p2.SecondaryWeaponID = WeaponConfigShotgun // 满双槽：防止同 Tick 盲换顶掉主武器
		p2.HP = p2.MaxHP - 40
		p2.Energy = p2.MaxEnergy - 60
		p2InitPrimary, p2InitSecondary := p2.WeaponID, p2.SecondaryWeaponID
		p2InitHP, p2InitEnergy := p2.HP, p2.Energy

		pos := Vec2{X: 15, Y: 10}
		p1.Pos, p2.Pos = pos, pos

		cID := room2.allocEntityID()
		room2.pickups = []*PickupEntity{{EntityID: cID, ConfigID: chestCfg, Pos: pos}}
		// 先空转 1 tick 积累正常游玩时的输入额度，确保同 Tick 抢箱发生在 tickNum=2，且紧邻的下一 Tick(tickNum=3)即可验证松开+再按交互
		room2.Tick(time.Second / 30)
		sender2.drain(101)
		sender2.drain(102)

		room2.enqueueInputBatch(101, &knight.InputBatch{
			FirstSeq: 1,
			Inputs:   []*knight.InputCmd{{Seq: 1, Buttons: uint32(knight.InputButtons_BTN_INTERACT)}},
		})
		room2.enqueueInputBatch(102, &knight.InputBatch{
			FirstSeq: 1,
			Inputs:   []*knight.InputCmd{{Seq: 1, Buttons: uint32(knight.InputButtons_BTN_INTERACT)}},
		})
		room2.Tick(time.Second / 30)

		for _, uid := range []uint64{101, 102} {
			var chestPicked, chestDespawn int
			for _, env := range sender2.drain(uid) {
				if pr := env.GetPickupRejected(); pr != nil {
					t.Fatalf("chest=%d uid=%d unexpected PickupRejected on same-tick contest: %+v", chestCfg, uid, pr)
				}
				if ip := env.GetItemPicked(); ip != nil {
					if ip.ItemEntityId == cID && ip.ItemConfigId == chestCfg {
						if ip.Uid != 101 {
							t.Fatalf("chest=%d expected p1(101) to open chest, got uid=%d", chestCfg, ip.Uid)
						}
						chestPicked++
					} else if !IsAutoMagnetPickup(ip.ItemConfigId) {
						t.Fatalf("chest=%d uid=%d unexpected same-tick manual ItemPicked: %+v", chestCfg, uid, ip)
					}
				}
				if ed := env.GetEntityDespawn(); ed != nil && ed.Reason == knight.DespawnReason_DESPAWN_CONSUMED {
					for _, id := range ed.EntityIds {
						if id == cID {
							chestDespawn++
						}
					}
				}
			}
			if chestPicked != 1 || chestDespawn != 1 {
				t.Fatalf("chest=%d uid=%d expected exactly 1 open & 1 despawn, got picked=%d despawn=%d",
					chestCfg, uid, chestPicked, chestDespawn)
			}
		}
		if p2.WeaponID != p2InitPrimary || p2.SecondaryWeaponID != p2InitSecondary {
			t.Fatalf("chest=%d p2 weapon slots mutated on same-tick contest: got %d/%d want %d/%d",
				chestCfg, p2.WeaponID, p2.SecondaryWeaponID, p2InitPrimary, p2InitSecondary)
		}
		if p2.HP != p2InitHP || p2.Energy != p2InitEnergy {
			t.Fatalf("chest=%d p2 HP/Energy mutated on same-tick contest: got %d/%d want %d/%d",
				chestCfg, p2.HP, p2.Energy, p2InitHP, p2InitEnergy)
		}
		for _, pk := range room2.pickups {
			if pk.EntityID == cID {
				t.Fatalf("chest=%d still present after dual contest", chestCfg)
			}
			if pk.SpawnTick != room2.tickNum {
				t.Fatalf("chest=%d newly spawned loot %d expected SpawnTick=%d, got %d",
					chestCfg, pk.EntityID, room2.tickNum, pk.SpawnTick)
			}
		}

		// 武器宝箱：验证刚爆出的武器箱完整留在地面，且下一 Tick 玩家 2 再按 BTN_INTERACT 可正常拾取
		if chestCfg == PickupConfigWeaponChest {
			if len(room2.pickups) != 1 || room2.pickups[0].ConfigID <= PickupConfigWeaponBase {
				t.Fatalf("WeaponChest loot must remain intact on ground after same-tick contest, got %+v", room2.pickups)
			}
			weaponCrate := room2.pickups[0]
			wantWeaponID := weaponCrate.ConfigID - PickupConfigWeaponBase

			// 推进到下一 Tick（tickNum 递增）：玩家 2 松开并再次按下 BTN_INTERACT 应正常拾取该武器箱
			room2.enqueueInputBatch(102, &knight.InputBatch{
				FirstSeq: 2,
				Inputs: []*knight.InputCmd{
					{Seq: 2, Buttons: 0},
					{Seq: 3, Buttons: uint32(knight.InputButtons_BTN_INTERACT)},
				},
			})
			room2.Tick(time.Second / 30)

			if p2.WeaponID != wantWeaponID || p2.SecondaryWeaponID != p2InitSecondary {
				t.Fatalf("next-tick WeaponChest loot pickup failed: p2=%d/%d want %d/%d",
					p2.WeaponID, p2.SecondaryWeaponID, wantWeaponID, p2InitSecondary)
			}
			var gotLootPicked bool
			for _, env := range sender2.drain(102) {
				if ip := env.GetItemPicked(); ip != nil && ip.Uid == 102 && ip.ItemEntityId == weaponCrate.EntityID && ip.NewWeaponId == wantWeaponID {
					gotLootPicked = true
				}
			}
			if !gotLootPicked {
				t.Fatalf("next-tick WeaponChest loot pickup missing ItemPicked for p2(102) entity=%d", weaponCrate.EntityID)
			}
		}
	}
}

func TestSameTickDualContestRewardChestPotionNoBlindPickupOrSpuriousReject(t *testing.T) {
	isPotionConfig := func(cfgID uint32) bool {
		return cfgID == PickupConfigSmallHealth || cfgID == PickupConfigLargeHealth ||
			cfgID == PickupConfigSmallEnergy || cfgID == PickupConfigLargeEnergy ||
			cfgID == PickupConfigRestorePotion
	}

	// 找到一个在 Map 2（普通房）必出药水档的确定性种子，确保测试稳定覆盖药水盲拾与误拒收两条路径
	var potionSeed uint64
	for seed := uint64(1); seed <= 500; seed++ {
		probeRoom, _ := newRoomOnMap(roomConfig{
			roomID:             1700,
			seed:               seed,
			playerUIDs:         []uint64{101, 102},
			loadedTimeoutTicks: 90,
			snapshotEveryTicks: 30,
			moveSpeed:          DefaultMoveSpeed,
			playerRadius:       DefaultPlayerRadius,
			playerHP:           DefaultPlayerHP,
			uidSender:          newFakeSender(),
		}, 2)
		probeRoom.handleRoomLoaded(101, 2)
		probeRoom.handleRoomLoaded(102, 2)
		probeRoom.pickups = nil
		probeRoom.spawnChestLoot(Vec2{X: 15, Y: 10}, ItemEffectOpenRewardChest)
		for _, pk := range probeRoom.pickups {
			if isPotionConfig(pk.ConfigID) {
				potionSeed = seed
				break
			}
		}
		if potionSeed != 0 {
			break
		}
	}
	if potionSeed == 0 {
		t.Fatal("failed to find deterministic seed producing potion tier from RewardChest(31)")
	}

	for _, tc := range []struct {
		name      string
		fullStats bool
	}{
		{"injured_p2_blocks_same_tick_and_picks_next_tick", false},
		{"full_stats_p2_no_spurious_reject_same_tick_then_rejects_next_tick", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			sender := newFakeSender()
			room, _ := newRoomOnMap(roomConfig{
				roomID:             1710,
				seed:               potionSeed,
				playerUIDs:         []uint64{101, 102},
				loadedTimeoutTicks: 90,
				snapshotEveryTicks: 30,
				moveSpeed:          DefaultMoveSpeed,
				playerRadius:       DefaultPlayerRadius,
				playerHP:           DefaultPlayerHP,
				uidSender:          sender,
			}, 2)
			room.handleRoomLoaded(101, 2)
			room.handleRoomLoaded(102, 2)
			// 标记房间已清怪，避免空转 Tick 触发清房刷第二个 RewardChest 或怪物干扰血量/能量断言
			room.enemies = nil
			room.doorOpen = true
			room.currentRoomCleared = true

			p1 := room.byUID[101]
			p2 := room.byUID[102]
			pos := Vec2{X: 15, Y: 10}
			p1.Pos, p2.Pos = pos, pos
			if tc.fullStats {
				p2.HP = p2.MaxHP
				p2.Energy = p2.MaxEnergy
			} else {
				p2.HP = p2.MaxHP - 50
				p2.Energy = p2.MaxEnergy - 80
			}
			initHP, initEnergy := p2.HP, p2.Energy

			chestID := room.allocEntityID()
			room.pickups = []*PickupEntity{{EntityID: chestID, ConfigID: PickupConfigRewardChest, Pos: pos}}
			// 空转 1 tick 积累输入额度，确保同 Tick 抢箱发生在 tickNum=2，紧邻下一 Tick(tickNum=3)即可完成松开+再按交互
			room.Tick(time.Second / 30)
			sender.drain(101)
			sender.drain(102)

			room.enqueueInputBatch(101, &knight.InputBatch{
				FirstSeq: 1,
				Inputs:   []*knight.InputCmd{{Seq: 1, Buttons: uint32(knight.InputButtons_BTN_INTERACT)}},
			})
			room.enqueueInputBatch(102, &knight.InputBatch{
				FirstSeq: 1,
				Inputs:   []*knight.InputCmd{{Seq: 1, Buttons: uint32(knight.InputButtons_BTN_INTERACT)}},
			})
			room.Tick(time.Second / 30)

			var chestPicked int
			for _, env := range sender.drain(102) {
				if pr := env.GetPickupRejected(); pr != nil {
					t.Fatalf("p2 received spurious PickupRejected on same-tick chest open: %+v", pr)
				}
				if ip := env.GetItemPicked(); ip != nil {
					if ip.ItemEntityId == chestID && ip.ItemConfigId == PickupConfigRewardChest && ip.Uid == 101 {
						chestPicked++
					} else if isPotionConfig(ip.ItemConfigId) || ip.Uid == 102 {
						t.Fatalf("p2 unexpectedly consumed loot on same tick as p1 chest open: %+v", ip)
					}
				}
			}
			if chestPicked != 1 {
				t.Fatalf("expected 1 chest open by p1(101), got %d", chestPicked)
			}
			if p2.HP != initHP || p2.Energy != initEnergy {
				t.Fatalf("p2 HP/Energy changed on same-tick chest contest: got %d/%d want %d/%d",
					p2.HP, p2.Energy, initHP, initEnergy)
			}

			var potion *PickupEntity
			var magnetizingAutoCount int
			for _, pk := range room.pickups {
				if isPotionConfig(pk.ConfigID) {
					potion = pk
				}
				if IsAutoMagnetPickup(pk.ConfigID) && pk.Magnetizing {
					magnetizingAutoCount++
				}
			}
			if potion == nil {
				t.Fatalf("expected potion to remain on ground after same-tick contest, pickups=%+v", room.pickups)
			}
			if potion.SpawnTick != room.tickNum {
				t.Fatalf("expected potion SpawnTick=%d, got %d", room.tickNum, potion.SpawnTick)
			}
			if magnetizingAutoCount == 0 {
				t.Fatal("expected auto-magnet resources (11/13) spawned from chest to remain unaffected and start magnetizing")
			}

			// 推进到下一 Tick：玩家 2 再按 BTN_INTERACT，应正常拾取药水（缺血/蓝）或正常收到满血/蓝拒收（满状态）
			room.enqueueInputBatch(102, &knight.InputBatch{
				FirstSeq: 2,
				Inputs: []*knight.InputCmd{
					{Seq: 2, Buttons: 0},
					{Seq: 3, Buttons: uint32(knight.InputButtons_BTN_INTERACT)},
				},
			})
			room.Tick(time.Second / 30)

			var gotPotionPicked, gotPotionRejected bool
			for _, env := range sender.drain(102) {
				if ip := env.GetItemPicked(); ip != nil && ip.Uid == 102 && ip.ItemEntityId == potion.EntityID && ip.ItemConfigId == potion.ConfigID {
					gotPotionPicked = true
				}
				if pr := env.GetPickupRejected(); pr != nil && pr.TargetEntityId == potion.EntityID && pr.ItemConfigId == potion.ConfigID {
					gotPotionRejected = true
				}
			}
			if tc.fullStats {
				if gotPotionPicked || !gotPotionRejected {
					t.Fatalf("next-tick full-stats p2 expected PickupRejected (no pick), got picked=%v rejected=%v",
						gotPotionPicked, gotPotionRejected)
				}
			} else {
				if !gotPotionPicked || gotPotionRejected {
					t.Fatalf("next-tick injured p2 expected potion pickup, got picked=%v rejected=%v",
						gotPotionPicked, gotPotionRejected)
				}
				if p2.HP <= initHP && p2.Energy <= initEnergy {
					t.Fatalf("next-tick injured p2 expected HP or Energy restored: HP %d->%d Energy %d->%d",
						initHP, p2.HP, initEnergy, p2.Energy)
				}
			}
		})
	}
}

func TestParseGlobalAndItemTableChestBoundsValidation(t *testing.T) {
	base := Global()
	if raw, err := json.Marshal([]GlobalConfig{base}); err != nil {
		t.Fatalf("marshal base global: %v", err)
	} else if _, err := parseGlobalTable(raw); err != nil {
		t.Fatalf("parseGlobalTable rejected valid base config: %v", err)
	}

	invalidGlobalCases := []struct {
		name   string
		mutate func(*GlobalConfig)
	}{
		{"neg_normal_energy_chance", func(g *GlobalConfig) { g.NormalEnemyEnergyDropChance = -0.01 }},
		{"gt1_normal_energy_chance", func(g *GlobalConfig) { g.NormalEnemyEnergyDropChance = 1.01 }},
		{"neg_normal_gold_chance", func(g *GlobalConfig) { g.NormalEnemyGoldDropChance = -0.1 }},
		{"gt1_normal_gold_chance", func(g *GlobalConfig) { g.NormalEnemyGoldDropChance = 1.5 }},
		{"neg_elite_energy_chance", func(g *GlobalConfig) { g.EliteEnemyEnergyDropChance = -0.1 }},
		{"gt1_elite_energy_chance", func(g *GlobalConfig) { g.EliteEnemyEnergyDropChance = 1.2 }},
		{"neg_elite_gold_chance", func(g *GlobalConfig) { g.EliteEnemyGoldDropChance = -0.2 }},
		{"gt1_elite_gold_chance", func(g *GlobalConfig) { g.EliteEnemyGoldDropChance = 1.1 }},
		{"neg_weight_resource", func(g *GlobalConfig) { g.RewardChestWeightResource = -1 }},
		{"neg_weight_potion", func(g *GlobalConfig) { g.RewardChestWeightPotion = -1 }},
		{"neg_weight_weapon", func(g *GlobalConfig) { g.RewardChestWeightWeapon = -1 }},
		{"all_zero_chest_weights", func(g *GlobalConfig) {
			g.RewardChestWeightResource = 0
			g.RewardChestWeightPotion = 0
			g.RewardChestWeightWeapon = 0
		}},
		{"neg_chest_energy_min", func(g *GlobalConfig) { g.RewardChestEnergyMin = -1 }},
		{"chest_energy_min_gt_max", func(g *GlobalConfig) { g.RewardChestEnergyMin = 6; g.RewardChestEnergyMax = 5 }},
		{"neg_chest_gold_min", func(g *GlobalConfig) { g.RewardChestGoldMin = -1 }},
		{"chest_gold_min_gt_max", func(g *GlobalConfig) { g.RewardChestGoldMin = 5; g.RewardChestGoldMax = 4 }},
		{"neg_chest_scatter", func(g *GlobalConfig) { g.ChestLootScatterRadius = -0.01 }},
	}

	for _, tc := range invalidGlobalCases {
		t.Run(tc.name, func(t *testing.T) {
			cfg := base
			tc.mutate(&cfg)
			raw, err := json.Marshal([]GlobalConfig{cfg})
			if err != nil {
				t.Fatalf("marshal %s: %v", tc.name, err)
			}
			if _, err := parseGlobalTable(raw); err == nil {
				t.Fatalf("parseGlobalTable(%s) unexpectedly succeeded", tc.name)
			}
		})
	}

	// NaN / Inf 概率与半径校验（直接验证辅助函数）
	if isValidProbFloat64(math.NaN()) || isValidProbFloat64(math.Inf(1)) || isValidProbFloat64(math.Inf(-1)) {
		t.Fatal("isValidProbFloat64 must reject NaN/Inf")
	}
	if isValidNonNegFloat32(float32(math.NaN())) || isValidNonNegFloat32(float32(math.Inf(1))) {
		t.Fatal("isValidNonNegFloat32 must reject NaN/Inf")
	}

	// ItemTable 宝箱项与效果列表校验：autoMagnet=true、负值、空效果或未知类型必须被拒
	badChestMagnet, _ := json.Marshal([]ItemConfig{{
		ID: 31, CodeName: "RewardChest", AutoMagnet: true,
		Effects: []ItemEffect{{Type: ItemEffectOpenRewardChest, Value: 0}},
	}})
	if _, _, err := parseItemTable(badChestMagnet); err == nil {
		t.Fatal("parseItemTable must reject chest with autoMagnet=true")
	}
	badChestVal, _ := json.Marshal([]ItemConfig{{
		ID: 32, CodeName: "WeaponChest",
		Effects: []ItemEffect{{Type: ItemEffectOpenWeaponChest, Value: -1}},
	}})
	if _, _, err := parseItemTable(badChestVal); err == nil {
		t.Fatal("parseItemTable must reject chest with negative effect value")
	}
	badEmptyEffects, _ := json.Marshal([]ItemConfig{{
		ID: 1, CodeName: "Empty",
	}})
	if _, _, err := parseItemTable(badEmptyEffects); err == nil {
		t.Fatal("parseItemTable must reject item with empty effects")
	}
	badNoneEffect, _ := json.Marshal([]ItemConfig{{
		ID: 1, CodeName: "NoneEffect",
		Effects: []ItemEffect{{Type: ItemEffectNone, Value: 10}},
	}})
	if _, _, err := parseItemTable(badNoneEffect); err == nil {
		t.Fatal("parseItemTable must reject item with ItemEffectNone")
	}
	badNonPosHeal, _ := json.Marshal([]ItemConfig{{
		ID: 1, CodeName: "ZeroHeal",
		Effects: []ItemEffect{{Type: ItemEffectRestoreHealth, Value: 0}},
	}})
	if _, _, err := parseItemTable(badNonPosHeal); err == nil {
		t.Fatal("parseItemTable must reject restore/gold item with non-positive value")
	}
	badMixedChest, _ := json.Marshal([]ItemConfig{{
		ID: 31, CodeName: "MixedChest",
		Effects: []ItemEffect{
			{Type: ItemEffectOpenRewardChest, Value: 0},
			{Type: ItemEffectAddGold, Value: 10},
		},
	}})
	if _, _, err := parseItemTable(badMixedChest); err == nil {
		t.Fatal("parseItemTable must reject chest item mixed with extra effects")
	}
}
