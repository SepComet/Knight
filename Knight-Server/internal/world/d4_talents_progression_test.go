package world

import (
	"math"
	"math/rand/v2"
	"testing"
	"time"

	"knight-server/internal/event"
	"knight-server/internal/tick"
	knight "knight-server/protogen"
)

func TestD4ShouldOfferTalentWhitelist(t *testing.T) {
	wantTrue := map[[2]uint32]bool{
		{1, 1}: true,
		{1, 3}: true,
		{1, 5}: true,
		{2, 3}: true,
		{2, 5}: true,
		{3, 3}: true,
	}
	for major := uint32(1); major <= 3; major++ {
		for minor := uint32(1); minor <= 5; minor++ {
			got := ShouldOfferTalent(major, minor)
			want := wantTrue[[2]uint32{major, minor}]
			if got != want {
				t.Fatalf("ShouldOfferTalent(%d, %d) = %v, want %v", major, minor, got, want)
			}
		}
	}
}

func TestD4BossPoolNoDuplicatesAcross3MajorStages(t *testing.T) {
	validBoss := map[uint32]bool{
		BossConfigLord:           true,
		BossConfigVoidArchmage:   true,
		EnemyConfigBossTwinFlame: true,
		EnemyConfigBossColossus:  true,
		EnemyConfigBossVoidHive:  true,
	}
	for seed := uint64(1); seed <= 1000; seed++ {
		b1 := SelectBossConfigIDForStage(seed, 1)
		b2 := SelectBossConfigIDForStage(seed, 2)
		b3 := SelectBossConfigIDForStage(seed, 3)
		if !validBoss[b1] || !validBoss[b2] || !validBoss[b3] {
			t.Fatalf("seed=%d invalid bosses: %d, %d, %d", seed, b1, b2, b3)
		}
		if b1 != SelectBossConfigID(seed) {
			t.Fatalf("seed=%d stage 1 boss=%d != SelectBossConfigID=%d", seed, b1, SelectBossConfigID(seed))
		}
		if b1 == b2 || b1 == b3 || b2 == b3 {
			t.Fatalf("seed=%d duplicate bosses across 3 major stages: %d, %d, %d", seed, b1, b2, b3)
		}
		if b2 != SelectBossConfigIDForStage(seed, 2) || b3 != SelectBossConfigIDForStage(seed, 3) {
			t.Fatalf("seed=%d SelectBossConfigIDForStage is non-deterministic", seed)
		}
	}

	// 验证每大关第 5 小关 Boss 房模板与该大关 Boss 原型精确匹配（9 / 19 / 20）
	const sampleSeed uint64 = 20260417
	for major := uint32(1); major <= DefaultTotalMajorStages; major++ {
		wantBoss := SelectBossConfigIDForStage(sampleSeed, major)
		wantMap := BossMapIDForBoss(wantBoss)
		floor := GenerateFloorGraph(sampleSeed, major, DefaultTotalMinorStages, DefaultTotalMinorStages)
		var bossNode *FloorNodeState
		for _, n := range floor.Nodes {
			if n.Role == RoleBoss {
				bossNode = n
				break
			}
		}
		if bossNode == nil {
			t.Fatalf("stage %d-5 missing RoleBoss node", major)
		}
		if bossNode.MapID != wantMap {
			t.Fatalf("stage %d-5 boss=%d mapID=%d, want %d", major, wantBoss, bossNode.MapID, wantMap)
		}
	}
}

func TestD4ThreeByFiveProgressionStagePortalAndVictory(t *testing.T) {
	bus := event.NewBus()
	sender := newFakeSender()
	rec := &fakeMatchRecorder{}
	runner, err := tick.NewRunner(tick.Config{Rate: 30})
	if err != nil {
		t.Fatalf("new runner: %v", err)
	}
	endedCh := make(chan event.GameEndedArgs, 1)
	event.Subscribe(bus, event.GameEnded, func(args event.GameEndedArgs) {
		endedCh <- args
	})

	// 使用生产默认 3×5 配置
	mgr := NewManager(Config{
		TickRate:     30,
		SnapshotRate: 15,
		Recorder:     rec,
	}, runner, sender, nil, bus)

	const seed uint64 = 884422
	event.Publish(bus, event.GameStarted, event.GameStartedArgs{
		RoomID:     9401,
		Seed:       seed,
		PlayerUIDs: []uint64{101, 102},
	})

	room := mgr.roomForUID(101)
	if room == nil {
		t.Fatal("expected room")
	}

	loadAll := func() {
		t.Helper()
		var mapID, seq uint32
		runner.Post(func() {
			mapID = room.mapDef.ID
			seq = room.transitionSeq
		})
		runner.Step(1)
		for _, uid := range []uint64{101, 102} {
			mgr.Route(uid, "p", "c", &knight.Envelope{
				MsgId:   knight.MsgId_MSG_ROOM_LOADED,
				Payload: &knight.Envelope_RoomLoaded{RoomLoaded: &knight.RoomLoaded{MapId: mapID, TransitionSeq: seq}},
			})
		}
		runner.Step(1)
	}

	walkToRole := func(targetRole RoomRole) {
		t.Helper()
		for hop := 0; hop < 20; hop++ {
			var curRole RoomRole
			var nextDir uint32
			runner.Post(func() {
				cur := room.floor.CurrentNode()
				curRole = cur.Role
				if curRole == targetRole {
					return
				}
				nextDir = findFirstStepDirToRole(room.floor, cur.NodeID, targetRole)
				clearAllRoomWaves(room, room.byUID[101])
			})
			runner.Step(2)
			if curRole == targetRole {
				return
			}
			if nextDir == 0 {
				t.Fatalf("stage %d-%d: no path to role %v", room.floor.MajorStage, room.floor.MinorStage, targetRole)
			}
			runner.Post(func() {
				zone, _ := room.mapDef.DoorTrigger(nextDir)
				pos := Vec2{X: (zone.MinX + zone.MaxX) / 2, Y: (zone.MinY + zone.MaxY) / 2}
				for _, p := range room.players {
					p.Pos = pos
				}
			})
			runner.Step(1)
			loadAll()
		}
		t.Fatalf("failed to reach role %v", targetRole)
	}

	// 验证初始默认 3×5
	runner.Post(func() {
		if room.totalMajorStages != DefaultTotalMajorStages || room.floor.TotalMinorStages != DefaultTotalMinorStages {
			t.Errorf("default stages = %dx%d, want 3x5", room.totalMajorStages, room.floor.TotalMinorStages)
		}
	})
	runner.Step(1)
	loadAll()

	bossesSeen := make([]uint32, 0, 3)

	for major := uint32(1); major <= 3; major++ {
		for minor := uint32(1); minor <= 5; minor++ {
			runner.Post(func() {
				if room.floor.MajorStage != major || room.floor.MinorStage != minor {
					t.Errorf("stage = %d-%d, want %d-%d", room.floor.MajorStage, room.floor.MinorStage, major, minor)
				}
			})
			runner.Step(1)

			if minor < 5 {
				walkToRole(RolePortal)
				sender.drain(101)
				sender.drain(102)
				runner.Post(func() {
					pz := *room.mapDef.PortalZone
					center := Vec2{X: (pz.MinX + pz.MaxX) / 2, Y: (pz.MinY + pz.MaxY) / 2}
					for _, p := range room.players {
						p.Pos = center
					}
				})
				runner.Step(1)

				msgs101 := sender.drain(101)
				msgs102 := sender.drain(102)
				var offer101, offer102 *knight.TalentOffer
				for _, m := range msgs101 {
					if o := m.GetTalentOffer(); o != nil {
						offer101 = o
					}
				}
				for _, m := range msgs102 {
					if o := m.GetTalentOffer(); o != nil {
						offer102 = o
					}
				}

				if ShouldOfferTalent(major, minor) {
					if offer101 == nil || offer102 == nil {
						t.Fatalf("stage %d-%d should trigger TalentOffer for both players, got p1=%v p2=%v", major, minor, offer101 != nil, offer102 != nil)
					}
					if offer101.StageMajor != major || offer101.StageMinor != minor || offer101.NextMajor != major || offer101.NextMinor != minor+1 {
						t.Fatalf("stage %d-%d unexpected TalentOffer stage fields: %+v", major, minor, offer101)
					}
					mgr.Route(101, "p1", "c1", &knight.Envelope{
						MsgId:   knight.MsgId_MSG_TALENT_SELECT,
						Payload: &knight.Envelope_TalentSelect{TalentSelect: &knight.TalentSelect{OfferSeq: offer101.OfferSeq, TalentId: offer101.OptionIds[0]}},
					})
					mgr.Route(102, "p2", "c2", &knight.Envelope{
						MsgId:   knight.MsgId_MSG_TALENT_SELECT,
						Payload: &knight.Envelope_TalentSelect{TalentSelect: &knight.TalentSelect{OfferSeq: offer102.OfferSeq, TalentId: offer102.OptionIds[0]}},
					})
					runner.Step(1)
				} else {
					if offer101 != nil || offer102 != nil {
						t.Fatalf("stage %d-%d must NOT trigger TalentOffer", major, minor)
					}
				}
				loadAll()
				continue
			}

			// minor == 5: Boss 房
			walkToRole(RoleBoss)
			var curBossID uint32
			runner.Post(func() {
				if !room.roomHadBoss || !room.hasAliveBoss() {
					t.Errorf("stage %d-5 missing live boss", major)
					return
				}
				curBossID = room.bossID
				p1 := room.byUID[101]
				for _, e := range append([]*EnemyEntity(nil), room.enemies...) {
					if e.Alive {
						room.damageEnemyWithOptions(p1.EntityID, p1.UID, e, e.HP*10+100, e.Pos, damageEnemyOptions{BypassReductions: true})
					}
				}
			})
			runner.Step(2)
			bossesSeen = append(bossesSeen, curBossID)

			if major < 3 {
				// 非终局 Boss 房（1-5 / 2-5）：不胜利，掉落战利品 + 解锁门 + 生成无限时长 FIELD_STAGE_PORTAL
				var portalPos Vec2
				runner.Post(func() {
					if room.phase != phaseActive {
						t.Errorf("stage %d-5 non-final boss kill must stay phaseActive, got %v", major, room.phase)
					}
					if !room.doorOpen {
						t.Errorf("stage %d-5 non-final boss kill must unlock doors", major)
					}
					if len(room.pickups) == 0 {
						t.Errorf("stage %d-5 boss kill must spawn boss loot", major)
					}
					portal := room.activeStagePortal()
					if portal == nil {
						t.Errorf("stage %d-5 boss kill must spawn FIELD_STAGE_PORTAL", major)
						return
					}
					if portal.Radius != stagePortalRadius {
						t.Errorf("stage portal radius = %v, want %v", portal.Radius, stagePortalRadius)
					}
					if portal.DelayedActionTimer <= 0 {
						t.Errorf("stage portal warmup timer should be > 0 initially, got %v", portal.DelayedActionTimer)
					}
					portalPos = portal.Pos
				})
				runner.Step(46) // 推进 >1.5s 完成激活预热并验证传送门不会衰减销毁

				// 仅 1 名玩家进入传送门不触发跨大关
				runner.Post(func() {
					if room.activeStagePortal() == nil {
						t.Errorf("stage %d-5 portal expired unexpectedly", major)
					}
					room.byUID[101].Pos = portalPos
					room.byUID[102].Pos = Vec2{X: portalPos.X + 4.0, Y: portalPos.Y}
				})
				runner.Step(1)
				runner.Post(func() {
					if room.phase != phaseActive {
						t.Errorf("only 1 of 2 players in stage portal must not advance, phase=%v", room.phase)
					}
				})
				runner.Step(1)

				// 全员进入 <= 2.2u 触发三选一天赋（1-5 -> 2-1，2-5 -> 3-1）
				sender.drain(101)
				sender.drain(102)
				runner.Post(func() {
					room.byUID[101].Pos = portalPos
					room.byUID[102].Pos = Vec2{X: portalPos.X + 1.8, Y: portalPos.Y}
				})
				runner.Step(1)

				var offer101, offer102 *knight.TalentOffer
				for _, m := range sender.drain(101) {
					if o := m.GetTalentOffer(); o != nil {
						offer101 = o
					}
				}
				for _, m := range sender.drain(102) {
					if o := m.GetTalentOffer(); o != nil {
						offer102 = o
					}
				}
				if offer101 == nil || offer102 == nil {
					t.Fatalf("stage %d-5 portal must trigger TalentOffer", major)
				}
				if offer101.NextMajor != major+1 || offer101.NextMinor != 1 {
					t.Fatalf("stage %d-5 offer next=%d-%d, want %d-1", major, offer101.NextMajor, offer101.NextMinor, major+1)
				}
				mgr.Route(101, "p1", "c1", &knight.Envelope{
					MsgId:   knight.MsgId_MSG_TALENT_SELECT,
					Payload: &knight.Envelope_TalentSelect{TalentSelect: &knight.TalentSelect{OfferSeq: offer101.OfferSeq, TalentId: offer101.OptionIds[0]}},
				})
				mgr.Route(102, "p2", "c2", &knight.Envelope{
					MsgId:   knight.MsgId_MSG_TALENT_SELECT,
					Payload: &knight.Envelope_TalentSelect{TalentSelect: &knight.TalentSelect{OfferSeq: offer102.OfferSeq, TalentId: offer102.OptionIds[0]}},
				})
				runner.Step(1)
				loadAll()
			} else {
				// 3-5 终局 Boss 房：立即触发 Victory
				select {
				case ended := <-endedCh:
					if ended.Reason != event.GameEndVictory {
						t.Fatalf("expected Victory after 3-5 boss kill, got %+v", ended)
					}
				case <-time.After(2 * time.Second):
					t.Fatal("timeout waiting for GameEnded Victory on 3-5")
				}
			}
		}
	}

	if len(bossesSeen) != 3 || bossesSeen[0] == bossesSeen[1] || bossesSeen[0] == bossesSeen[2] || bossesSeen[1] == bossesSeen[2] {
		t.Fatalf("3 major stages must have 3 distinct bosses, got %v", bossesSeen)
	}
	if len(room.byUID[101].OwnedTalents) != 6 || len(room.byUID[102].OwnedTalents) != 6 {
		t.Fatalf("players should own 6 talents after full 3x5 run: p1=%v p2=%v", room.byUID[101].OwnedTalents, room.byUID[102].OwnedTalents)
	}
}

func TestD4TalentSelectSyncValidationAndSpectatorNonBlocking(t *testing.T) {
	room, sender := newD3TestRoom(t, 5050, 12, []uint64{101, 102, 103})
	p1, p2, p3 := room.byUID[101], room.byUID[102], room.byUID[103]

	// p3 彻底阵亡观战，p2 濒死倒地（进入选天赋前应自动拉起），并制造残留子弹与敌方危险池
	p3.Alive = false
	p3.HP = 0
	p2.Downed = true
	p2.DownedTimer = 10.0
	p2.HP = 0
	room.createProjectile(999, 0, false, ProjConfigEnemy, Vec2{X: 10, Y: 10}, 0, 5, 10, 0.2, 10, 0)
	room.spawnField(&FieldEntity{
		Kind:        knight.FieldKind_FIELD_HAZARD_POOL,
		Pos:         Vec2{X: 12, Y: 10},
		Radius:      2.0,
		Duration:    4.0,
		MaxDuration: 4.0,
		StoredDamage: 10,
	})
	p1.PendingInputs = []*knight.InputCmd{{Seq: 1, MoveX: 1}}

	sender.drain(101)
	sender.drain(102)
	sender.drain(103)

	room.enterTalentSelect(1, 1, 1, 2)

	if room.phase != phaseTalentSelect {
		t.Fatalf("phase = %v, want phaseTalentSelect", room.phase)
	}
	if p2.Downed || !p2.Alive {
		t.Fatalf("downed teammate must be revived on enterTalentSelect: downed=%v alive=%v", p2.Downed, p2.Alive)
	}
	if len(room.projectiles) != 0 {
		t.Fatalf("residual projectiles must be cleared, got %d", len(room.projectiles))
	}
	for _, f := range room.fields {
		if f.Kind == knight.FieldKind_FIELD_HAZARD_POOL {
			t.Fatal("hazard pools must be cleared on enterTalentSelect")
		}
	}
	if len(p1.PendingInputs) != 0 {
		t.Fatal("pending inputs must be cleared on enterTalentSelect")
	}

	var o1, o2, o3 *knight.TalentOffer
	var progInit *knight.TalentProgress
	for _, m := range sender.drain(101) {
		if o := m.GetTalentOffer(); o != nil {
			o1 = o
		}
		if pr := m.GetTalentProgress(); pr != nil {
			progInit = pr
		}
	}
	for _, m := range sender.drain(102) {
		if o := m.GetTalentOffer(); o != nil {
			o2 = o
		}
	}
	for _, m := range sender.drain(103) {
		if o := m.GetTalentOffer(); o != nil {
			o3 = o
		}
	}
	if o1 == nil || o2 == nil || o3 == nil {
		t.Fatalf("all players must receive TalentOffer: o1=%v o2=%v o3=%v", o1 != nil, o2 != nil, o3 != nil)
	}
	if o1.TotalVoters != 2 || o2.TotalVoters != 2 || o3.TotalVoters != 2 {
		t.Fatalf("dead spectator must not count as voter: totalVoters=%d/%d/%d", o1.TotalVoters, o2.TotalVoters, o3.TotalVoters)
	}
	if len(o3.OptionIds) != 0 {
		t.Fatalf("dead spectator must receive empty option_ids, got %v", o3.OptionIds)
	}
	for name, opts := range map[string][]uint32{"p1": o1.OptionIds, "p2": o2.OptionIds} {
		if len(opts) != 3 {
			t.Fatalf("%s option count = %d, want 3", name, len(opts))
		}
		hasUni, hasCoop := false, false
		seen := map[uint32]bool{}
		for _, id := range opts {
			if seen[id] {
				t.Fatalf("%s duplicate option %d in %v", name, id, opts)
			}
			seen[id] = true
			if IsUniversalTalentID(id) {
				hasUni = true
			}
			if IsCoopTalentID(id) {
				hasCoop = true
			}
		}
		if !hasUni || !hasCoop {
			t.Fatalf("%s options %v should contain >=1 universal and >=1 coop", name, opts)
		}
	}
	if progInit == nil || progInit.SelectedCount != 0 || progInit.TotalVoters != 2 {
		t.Fatalf("unexpected initial TalentProgress: %+v", progInit)
	}

	// 找一个不在 p1 候选中的非法天赋 ID
	invalidForP1 := uint32(1)
	for id := uint32(1); id <= TalentCoopElementalAmmo; id++ {
		inOpts := false
		for _, o := range o1.OptionIds {
			if o == id {
				inOpts = true
				break
			}
		}
		if !inOpts {
			invalidForP1 = id
			break
		}
	}

	// 非法提交全部拒绝：错误 offerSeq、非法 talentID、观战者提交
	room.handleTalentSelect(101, o1.OfferSeq+99, o1.OptionIds[0])
	room.handleTalentSelect(101, o1.OfferSeq, invalidForP1)
	room.handleTalentSelect(103, o1.OfferSeq, 1)
	if room.talentSelectedCount() != 0 || len(p1.OwnedTalents) != 0 {
		t.Fatalf("invalid talent selects must be ignored: count=%d p1=%v", room.talentSelectedCount(), p1.OwnedTalents)
	}

	// p1 合法提交，随后重复提交另一个选项应被拒绝；仅 1/2 提交时不得推进
	room.handleTalentSelect(101, o1.OfferSeq, o1.OptionIds[0])
	room.handleTalentSelect(101, o1.OfferSeq, o1.OptionIds[1])
	if room.phase != phaseTalentSelect {
		t.Fatalf("room must stay in phaseTalentSelect until all voters choose, got %v", room.phase)
	}
	if len(p1.OwnedTalents) != 1 || p1.OwnedTalents[0] != o1.OptionIds[0] {
		t.Fatalf("duplicate submit must be ignored: p1.OwnedTalents=%v", p1.OwnedTalents)
	}

	// p2 合法提交 -> 立即推进到 1-2，不被阵亡观战者 p3 阻塞
	room.handleTalentSelect(102, o2.OfferSeq, o2.OptionIds[2])
	if room.phase != phaseLoading || room.floor.MajorStage != 1 || room.floor.MinorStage != 2 {
		t.Fatalf("expected immediate advance to 1-2 after all alive voters selected: phase=%v stage=%d-%d", room.phase, room.floor.MajorStage, room.floor.MinorStage)
	}
	if !p2.HasTalent(o2.OptionIds[2]) {
		t.Fatalf("p2 missing selected talent %d", o2.OptionIds[2])
	}
}

func TestD4TalentSelectTimeoutAutoPick(t *testing.T) {
	room, sender := newD3TestRoom(t, 6060, 12, []uint64{101, 102})
	room.totalMinorStages = DefaultTotalMinorStages
	room.floor.TotalMinorStages = DefaultTotalMinorStages
	p1, p2 := room.byUID[101], room.byUID[102]
	sender.drain(101)
	sender.drain(102)

	room.enterTalentSelect(1, 3, 1, 4)
	opts1 := append([]uint32(nil), room.talentOptionsByUID[101]...)
	opts2 := append([]uint32(nil), room.talentOptionsByUID[102]...)
	offerSeq := room.talentOfferSeq
	sender.drain(101)

	// 仅 p1 选择第 2 个选项，p2 不操作
	room.handleTalentSelect(101, offerSeq, opts1[1])

	// 推进 14.5s（435 ticks @30Hz）：仍未推进，且应收到节流倒计时广播
	for i := 0; i < 435; i++ {
		room.Tick(time.Second / 30)
	}
	if room.phase != phaseTalentSelect {
		t.Fatalf("should still be in phaseTalentSelect before 15s, phase=%v", room.phase)
	}
	progressCount := 0
	for _, m := range sender.drain(101) {
		if m.GetTalentProgress() != nil {
			progressCount++
		}
	}
	if progressCount < 10 {
		t.Fatalf("expected throttled TalentProgress updates (~1Hz), got %d", progressCount)
	}

	// 推进剩余 1s 超过 15s -> p2 自动选中 opts2[0] 并立刻推进到 1-4
	for i := 0; i < 30; i++ {
		room.Tick(time.Second / 30)
		if room.phase != phaseTalentSelect {
			break
		}
	}
	if room.phase != phaseLoading || room.floor.MajorStage != 1 || room.floor.MinorStage != 4 {
		t.Fatalf("expected advance to 1-4 after 15s timeout, phase=%v stage=%d-%d", room.phase, room.floor.MajorStage, room.floor.MinorStage)
	}
	if !p1.HasTalent(opts1[1]) || !p2.HasTalent(opts2[0]) {
		t.Fatalf("unexpected talents after timeout: p1=%v (want %d) p2=%v (want %d)", p1.OwnedTalents, opts1[1], p2.OwnedTalents, opts2[0])
	}
}

func TestD4TalentSelectDisconnectFallbackAndAllDeadDefeat(t *testing.T) {
	// 场景 A：p1 已选，p2 掉线 -> 立刻推进下一关
	roomA, senderA := newD3TestRoom(t, 7070, 12, []uint64{101, 102})
	roomA.enterTalentSelect(1, 1, 1, 2)
	opts1 := append([]uint32(nil), roomA.talentOptionsByUID[101]...)
	roomA.handleTalentSelect(101, roomA.talentOfferSeq, opts1[0])
	senderA.drain(101)

	empty := roomA.removePlayer(102, event.LeaveDisconnect)
	if empty {
		t.Fatal("roomA should not be empty with p1 remaining")
	}
	if roomA.phase != phaseLoading || roomA.floor.MinorStage != 2 {
		t.Fatalf("disconnecting last pending voter must immediately advance: phase=%v minor=%d", roomA.phase, roomA.floor.MinorStage)
	}
	var sawProg, sawRT bool
	for _, m := range senderA.drain(101) {
		if m.GetTalentProgress() != nil {
			sawProg = true
		}
		if m.GetRoomTransition() != nil {
			sawRT = true
		}
	}
	if !sawProg || !sawRT {
		t.Fatalf("expected updated TalentProgress and RoomTransition on disconnect advance: prog=%v rt=%v", sawProg, sawRT)
	}

	// 场景 B：唯一存活 voter 掉线、仅剩阵亡观战者 -> 立刻 DEFEAT
	var finishedOutcome knight.GameOutcome
	senderB := newFakeSender()
	roomB, _ := newRoomOnMap(roomConfig{
		roomID:             9402,
		seed:               7071,
		playerUIDs:         []uint64{201, 202},
		loadedTimeoutTicks: 90,
		snapshotEveryTicks: 1,
		moveSpeed:          DefaultMoveSpeed,
		playerRadius:       DefaultPlayerRadius,
		playerHP:           DefaultPlayerHP,
		uidSender:          senderB,
		onMatchFinish: func(rep MatchFinishReport) {
			finishedOutcome = rep.Outcome
		},
	}, 12)
	roomB.handleRoomLoaded(201, 12)
	roomB.handleRoomLoaded(202, 12)
	roomB.byUID[202].Alive = false
	roomB.enterTalentSelect(1, 1, 1, 2)

	roomB.removePlayer(201, event.LeaveDisconnect)
	if finishedOutcome != knight.GameOutcome_OUTCOME_DEFEAT || roomB.phase != phaseClosed {
		t.Fatalf("disconnecting last alive player during talent select must finish DEFEAT, outcome=%v phase=%v", finishedOutcome, roomB.phase)
	}
}

func TestD4All12TalentsCombatEffects(t *testing.T) {
	t.Run("T1_BulletBounce", func(t *testing.T) {
		room, _ := newD3TestRoom(t, 1001, 6, []uint64{101})
		p := room.byUID[101]
		p.WeaponID = WeaponConfigPistol // BounceCount = 0
		p.Pos = Vec2{X: room.mapDef.Width - 2.0, Y: room.mapDef.Height / 2}
		p.Facing = 0
		room.grantTalent(p, TalentBulletBounce)

		room.tryFireWeapon(p)
		if len(room.projectiles) != 1 || room.projectiles[0].BounceLeft != 1 {
			t.Fatalf("expected BounceLeft=1, got projs=%+v", room.projectiles)
		}
		// 推进撞东墙：应反弹存活且 Vel.X < 0、BounceLeft 归 0
		for i := 0; i < 20; i++ {
			room.tickProjectiles(1.0 / 30.0)
			if len(room.projectiles) == 1 && room.projectiles[0].BounceLeft == 0 {
				break
			}
		}
		if len(room.projectiles) != 1 || room.projectiles[0].BounceLeft != 0 || room.projectiles[0].Vel.X >= 0 {
			t.Fatalf("bullet should bounce off east wall: projs=%+v", room.projectiles)
		}
	})

	t.Run("T2_CritEnergy", func(t *testing.T) {
		room, _ := newD3TestRoom(t, 1002, 6, []uint64{101})
		p := room.byUID[101]
		p.Energy = 20
		room.grantTalent(p, TalentCritEnergy)
		e := room.spawnEnemy(EnemySpawnSpec{Pos: Vec2{X: 12, Y: 10}, ConfigID: EnemyConfigElite})
		e.HP = 500
		e.MaxHP = 500

		// 首次暴击回 +4 能量
		room.damageEnemyWithCrit(p.EntityID, p.UID, e, 20, e.Pos, true)
		if p.Energy != 24 {
			t.Fatalf("Energy after 1st crit = %d, want 24", p.Energy)
		}
		// 0.25s 节流期内再次暴击不回蓝
		room.damageEnemyWithCrit(p.EntityID, p.UID, e, 20, e.Pos, true)
		if p.Energy != 24 {
			t.Fatalf("Energy during 0.25s throttle = %d, want 24", p.Energy)
		}
		// 非暴击不回蓝
		p.TalentCritEnergyCD = 0
		room.damageEnemyWithCrit(p.EntityID, p.UID, e, 20, e.Pos, false)
		if p.Energy != 24 {
			t.Fatalf("non-crit must not restore energy, got %d", p.Energy)
		}
		// 节流结束后再次暴击回 +4
		room.damageEnemyWithCrit(p.EntityID, p.UID, e, 20, e.Pos, true)
		if p.Energy != 28 {
			t.Fatalf("Energy after throttle reset = %d, want 28", p.Energy)
		}
	})

	t.Run("T3_PrecisionCrit", func(t *testing.T) {
		room, _ := newD3TestRoom(t, 1003, 6, []uint64{101})
		p := room.byUID[101]
		baseBefore := p.BaseCrit
		room.rng = rand.New(rand.NewPCG(1234, 5678))
		devBefore := room.applyPlayerInaccuracy(p, 0, 20.0)

		room.grantTalent(p, TalentPrecisionCrit)
		if math.Abs(float64(p.BaseCrit-(baseBefore+0.12))) > 1e-5 {
			t.Fatalf("BaseCrit = %v, want %v", p.BaseCrit, baseBefore+0.12)
		}
		room.rng = rand.New(rand.NewPCG(1234, 5678))
		devAfter := room.applyPlayerInaccuracy(p, 0, 20.0)
		if math.Abs(float64(devAfter-devBefore*0.65)) > 1e-4 {
			t.Fatalf("inaccuracy deviation = %v, want %v (0.65x)", devAfter, devBefore*0.65)
		}
	})

	t.Run("T4_MeleeMastery", func(t *testing.T) {
		room, sender := newD3TestRoom(t, 1004, 6, []uint64{101})
		p := room.byUID[101]
		p.WeaponID = WeaponConfigIronSword // 近战挥砍 + 可消弹
		w := room.weaponConfig(p.WeaponID)
		p.Pos = Vec2{X: 10, Y: 10}
		p.Facing = 0
		p.Energy = 10
		room.grantTalent(p, TalentMeleeMastery)

		// 放置一只在原始射程外、但在 1.25x 射程内的敌怪，以及 5 发敌弹测试单次上限 +9
		e := room.spawnEnemy(EnemySpawnSpec{Pos: Vec2{X: p.Pos.X + w.Range*1.15, Y: p.Pos.Y}, ConfigID: EnemyConfigMelee})
		eHPBefore := e.HP
		for i := 0; i < 5; i++ {
			proj := room.createProjectile(999, 0, false, ProjConfigEnemy, Vec2{X: p.Pos.X + 1.0, Y: p.Pos.Y + float32(i-2)*0.15}, 180, 1, 5, 0.2, 5, 0)
			proj.Pos = Vec2{X: p.Pos.X + 1.0, Y: p.Pos.Y + float32(i-2)*0.15}
		}
		sender.drain(101)

		room.tryFireWeapon(p)
		if e.HP >= eHPBefore {
			t.Fatalf("melee 1.25x range should hit enemy at 1.15*w.Range: hp=%d/%d", e.HP, eHPBefore)
		}
		// 5 发消弹，上限 +9 能量（10 -> 19）
		if p.Energy != 19 {
			t.Fatalf("Energy after clearing 5 bullets = %d, want 19 (+9 cap)", p.Energy)
		}
		var meleeEv *knight.MeleeEvent
		for _, m := range sender.drain(101) {
			if me := m.GetMeleeEvent(); me != nil {
				meleeEv = me
			}
		}
		if meleeEv == nil || math.Abs(float64(meleeEv.Range-w.Range*1.25)) > 1e-4 {
			t.Fatalf("MeleeEvent.Range mismatch: %+v (want %v)", meleeEv, w.Range*1.25)
		}
	})

	t.Run("T5_ShieldShockwave_And_ProjectileReentrancy", func(t *testing.T) {
		room, _ := newD3TestRoom(t, 1005, 6, []uint64{101})
		p := room.byUID[101]
		p.Pos = Vec2{X: 10, Y: 10}
		p.Shield = 10
		p.MaxShield = 50
		p.HP = 100
		p.InvulnTimer = 0
		room.grantTalent(p, TalentShieldShockwave)

		nearEnemy := room.spawnEnemy(EnemySpawnSpec{Pos: Vec2{X: 12.5, Y: 10}, ConfigID: EnemyConfigElite})
		nearEnemy.HP = 200
		nearEnemy.MaxHP = 200
		farEnemy := room.spawnEnemy(EnemySpawnSpec{Pos: Vec2{X: 16.0, Y: 10}, ConfigID: EnemyConfigElite})
		farEnemy.HP = 200
		farEnemy.MaxHP = 200

		// 构造 3 颗敌弹：前导近弹(先入 kept)、命中破盾弹、后续近弹 + 远弹，通过真实 tickProjectiles 验重入安全
		bBefore := room.createProjectile(999, 0, false, ProjConfigEnemy, Vec2{X: 8.5, Y: 10}, 180, 1, 10, 0.2, 5, 0)
		bBefore.Pos = Vec2{X: 8.5, Y: 10}
		bHit := room.createProjectile(999, 0, false, ProjConfigEnemy, Vec2{X: 10.1, Y: 10}, 180, 6, 10, 0.25, 15, 0)
		bHit.Pos = Vec2{X: 10.1, Y: 10}
		bAfter := room.createProjectile(999, 0, false, ProjConfigEnemy, Vec2{X: 11.5, Y: 10}, 180, 1, 10, 0.2, 5, 0)
		bAfter.Pos = Vec2{X: 11.5, Y: 10}
		bFar := room.createProjectile(999, 0, false, ProjConfigEnemy, Vec2{X: 18.0, Y: 10}, 0, 1, 10, 0.2, 5, 0)
		bFar.Pos = Vec2{X: 18.0, Y: 10}

		room.tickProjectiles(1.0 / 30.0)

		if p.Shield != 0 {
			t.Fatalf("expected shield broken to 0, got %d", p.Shield)
		}
		if nearEnemy.HP != 170 {
			t.Fatalf("nearEnemy HP = %d, want 170 (-30 shockwave)", nearEnemy.HP)
		}
		if farEnemy.HP != 200 {
			t.Fatalf("farEnemy outside 3.5u must not take shockwave damage, got %d", farEnemy.HP)
		}
		if len(room.projectiles) != 1 || room.projectiles[0].EntityID != bFar.EntityID {
			t.Fatalf("expected only far enemy bullet to remain, got %+v", room.projectiles)
		}

		// 5.0s 冷却内再次破盾不触发
		p.Shield = 5
		p.InvulnTimer = 0
		room.damagePlayer(999, p, 10, p.Pos)
		if nearEnemy.HP != 170 {
			t.Fatalf("shockwave during 5s CD must not trigger, nearEnemy HP=%d", nearEnemy.HP)
		}

		// 冷却结束后再次破盾可触发
		p.TalentShieldShockwaveCD = 0
		p.Shield = 5
		p.InvulnTimer = 0
		room.damagePlayer(999, p, 10, p.Pos)
		if nearEnemy.HP != 140 {
			t.Fatalf("shockwave after CD reset should deal 30, nearEnemy HP=%d", nearEnemy.HP)
		}
	})

	t.Run("T6_MaxVitality", func(t *testing.T) {
		room, _ := newD3TestRoom(t, 1006, 6, []uint64{101})
		p := room.byUID[101]
		p.HP = p.MaxHP - 30
		p.Shield = p.MaxShield - 20
		hpBefore, maxHPBefore := p.HP, p.MaxHP
		shBefore, maxShBefore := p.Shield, p.MaxShield

		room.grantTalent(p, TalentMaxVitality)
		if p.MaxHP != maxHPBefore+20 || p.HP != hpBefore+20 {
			t.Fatalf("HP/MaxHP = %d/%d, want %d/%d", p.HP, p.MaxHP, hpBefore+20, maxHPBefore+20)
		}
		if p.MaxShield != maxShBefore+15 || p.Shield != shBefore+15 {
			t.Fatalf("Shield/MaxShield = %d/%d, want %d/%d", p.Shield, p.MaxShield, shBefore+15, maxShBefore+15)
		}
	})

	t.Run("T7_SkillHaste", func(t *testing.T) {
		room, sender := newD3TestRoom(t, 1007, 6, []uint64{101})
		p := room.byUID[101]
		baseCD := skillCooldownForLevel(p.SkillID, p.Level)
		room.grantTalent(p, TalentSkillHaste)
		sender.drain(101)

		room.triggerPlayerSkill(p, nil)
		wantCD := baseCD * 0.80
		if math.Abs(float64(p.SkillCD-wantCD)) > 1e-4 {
			t.Fatalf("SkillCD = %v, want %v", p.SkillCD, wantCD)
		}
		var ev *knight.SkillEvent
		for _, m := range sender.drain(101) {
			if se := m.GetSkillEvent(); se != nil {
				ev = se
			}
		}
		if ev == nil || math.Abs(float64(ev.CooldownSec-wantCD)) > 1e-4 {
			t.Fatalf("SkillEvent.CooldownSec = %+v, want %v", ev, wantCD)
		}
	})

	t.Run("T8_CoopAuraHaste", func(t *testing.T) {
		room, _ := newD3TestRoom(t, 1008, 6, []uint64{101, 102})
		p1, p2 := room.byUID[101], room.byUID[102]
		p1.WeaponID = WeaponConfigPistol
		w := room.weaponConfig(p1.WeaponID)
		room.grantTalent(p1, TalentCoopAuraHaste)

		// 队友距离 <= 4.5u：攻速 +15%（WeaponCD * 0.87）
		p1.Pos = Vec2{X: 10, Y: 10}
		p2.Pos = Vec2{X: 14.0, Y: 10}
		room.tryFireWeapon(p1)
		if math.Abs(float64(p1.WeaponCD-w.CooldownSec*0.87)) > 1e-4 {
			t.Fatalf("WeaponCD with nearby ally = %v, want %v", p1.WeaponCD, w.CooldownSec*0.87)
		}

		// 队友远离 > 4.5u：恢复原始 CD
		p1.WeaponCD = 0
		p2.Pos = Vec2{X: 16.0, Y: 10}
		room.tryFireWeapon(p1)
		if math.Abs(float64(p1.WeaponCD-w.CooldownSec)) > 1e-4 {
			t.Fatalf("WeaponCD with distant ally = %v, want %v", p1.WeaponCD, w.CooldownSec)
		}

		// 队友倒地即使贴脸也不生效
		p1.WeaponCD = 0
		p2.Pos = Vec2{X: 10.5, Y: 10}
		p2.Downed = true
		room.tryFireWeapon(p1)
		if math.Abs(float64(p1.WeaponCD-w.CooldownSec)) > 1e-4 {
			t.Fatalf("WeaponCD with downed ally = %v, want %v", p1.WeaponCD, w.CooldownSec)
		}
	})

	t.Run("T9_FieldSynergyMana", func(t *testing.T) {
		room, _ := newD3TestRoom(t, 1009, 6, []uint64{101, 102})
		p1, p2 := room.byUID[101], room.byUID[102]
		p1.Pos = Vec2{X: 8, Y: 10}
		p1.Facing = 0
		p1.Energy = 30
		room.grantTalent(p1, TalentFieldSynergyMana)

		// p1 自己的战旗不触发
		room.spawnField(&FieldEntity{
			Kind:        knight.FieldKind_FIELD_FLAME_BANNER,
			OwnerID:     p1.EntityID,
			OwnerUID:    p1.UID,
			Pos:         Vec2{X: 9.5, Y: 10},
			DirAngle:    0,
			Radius:      1.6,
			Duration:    8.0,
			MaxDuration: 8.0,
		})
		// p2 队友的圣光阵应触发 +5 能量（0.30s 节流）
		room.spawnField(&FieldEntity{
			Kind:        knight.FieldKind_FIELD_RESONANCE_AURA,
			OwnerID:     p2.EntityID,
			OwnerUID:    p2.UID,
			Pos:         Vec2{X: 12.0, Y: 10},
			DirAngle:    0,
			Radius:      2.0,
			Duration:    8.0,
			MaxDuration: 8.0,
		})

		p1.WeaponID = WeaponConfigPistol
		room.tryFireWeapon(p1)
		for i := 0; i < 20; i++ {
			room.tickProjectiles(1.0 / 30.0)
		}
		if p1.Energy != 35 {
			t.Fatalf("Energy after passing ally field = %d, want 35 (+5)", p1.Energy)
		}

		// 0.30s 节流期内再次穿过不回蓝
		p1.WeaponCD = 0
		room.tryFireWeapon(p1)
		for i := 0; i < 15; i++ {
			room.tickProjectiles(1.0 / 30.0)
		}
		if p1.Energy != 35 {
			t.Fatalf("Energy during 0.30s throttle = %d, want 35", p1.Energy)
		}

		// 节流结束后再次穿过回 +5
		p1.TalentFieldSynergyCD = 0
		p1.WeaponCD = 0
		room.tryFireWeapon(p1)
		for i := 0; i < 20; i++ {
			room.tickProjectiles(1.0 / 30.0)
		}
		if p1.Energy != 40 {
			t.Fatalf("Energy after throttle reset = %d, want 40", p1.Energy)
		}
	})

	t.Run("T10_AssistShield", func(t *testing.T) {
		room, _ := newD3TestRoom(t, 1010, 6, []uint64{101, 102})
		p1, p2 := room.byUID[101], room.byUID[102]
		p1.Shield = 10
		p1.MaxShield = 50
		room.grantTalent(p1, TalentAssistShield)

		e1 := room.spawnEnemy(EnemySpawnSpec{Pos: Vec2{X: 14, Y: 10}, ConfigID: EnemyConfigMelee})
		e2 := room.spawnEnemy(EnemySpawnSpec{Pos: Vec2{X: 15, Y: 10}, ConfigID: EnemyConfigMelee})
		e3 := room.spawnEnemy(EnemySpawnSpec{Pos: Vec2{X: 16, Y: 10}, ConfigID: EnemyConfigMelee})

		// 队友 p2 击杀 -> p1 回 +6 护盾
		room.damageEnemy(p2.EntityID, p2.UID, e1, e1.HP+50, e1.Pos)
		if p1.Shield != 16 {
			t.Fatalf("Shield after ally kill = %d, want 16", p1.Shield)
		}
		// 1.0s 节流期内再杀不回盾
		room.damageEnemy(p2.EntityID, p2.UID, e2, e2.HP+50, e2.Pos)
		if p1.Shield != 16 {
			t.Fatalf("Shield during 1.0s throttle = %d, want 16", p1.Shield)
		}
		// 冷却结束后自己击杀同样回 +6 护盾
		p1.TalentAssistShieldCD = 0
		room.damageEnemy(p1.EntityID, p1.UID, e3, e3.HP+50, e3.Pos)
		if p1.Shield != 22 {
			t.Fatalf("Shield after self kill post-throttle = %d, want 22", p1.Shield)
		}
	})

	t.Run("T11_ReviveFury", func(t *testing.T) {
		room, _ := newD3TestRoom(t, 1011, 6, []uint64{101, 102})
		p1, p2 := room.byUID[101], room.byUID[102]
		room.grantTalent(p1, TalentReviveFury)

		p2.Downed = true
		p2.DownedTimer = 15.0
		p2.HP = 0
		p1.HasteBuffTimer = 0
		p1.ShadowBoostTimer = 0
		p2.HasteBuffTimer = 0
		p2.ShadowBoostTimer = 0

		room.revivePlayer(p2, p1.EntityID)
		if p1.HasteBuffTimer < 5.0 || p1.ShadowBoostTimer < 5.0 || p2.HasteBuffTimer < 5.0 || p2.ShadowBoostTimer < 5.0 {
			t.Fatalf("both rescuer and revived must gain >=5.0s fury: p1=(%.2f,%.2f) p2=(%.2f,%.2f)",
				p1.HasteBuffTimer, p1.ShadowBoostTimer, p2.HasteBuffTimer, p2.ShadowBoostTimer)
		}
	})

	t.Run("T12_TeamVitalAura", func(t *testing.T) {
		room, _ := newD3TestRoom(t, 1012, 2, []uint64{101, 102})
		p1, p2 := room.byUID[101], room.byUID[102]
		room.grantTalent(p1, TalentTeamVitalAura)

		p1.Shield, p1.Energy = 10, 20
		p2.Shield, p2.Energy = 5, 15

		// 1. 清完普通战斗房：全队存活玩家 +15 护盾 & +20 能量
		clearAllRoomWaves(room, p1)
		if p1.Shield < 25 || p1.Energy < 40 || p2.Shield < 20 || p2.Energy < 35 {
			t.Fatalf("after combat room clear: p1=(sh=%d,en=%d) p2=(sh=%d,en=%d)", p1.Shield, p1.Energy, p2.Shield, p2.Energy)
		}

		// 2. 进入新小关：全队存活玩家再次 +15 护盾 & +20 能量
		p1.Shield, p1.Energy = 10, 20
		p2.Shield, p2.Energy = 10, 20
		room.advanceToStage(1, 2)
		if p1.Shield != 25 || p1.Energy != 40 || p2.Shield != 25 || p2.Energy != 40 {
			t.Fatalf("after advancing stage: p1=(sh=%d,en=%d) p2=(sh=%d,en=%d)", p1.Shield, p1.Energy, p2.Shield, p2.Energy)
		}
	})
}

func TestD4StagePortalWarmupPreventsSameTickAndMidArenaIntake(t *testing.T) {
	bus := event.NewBus()
	sender := newFakeSender()
	runner, err := tick.NewRunner(tick.Config{Rate: 30})
	if err != nil {
		t.Fatalf("new runner: %v", err)
	}
	mgr := NewManager(Config{TickRate: 30, SnapshotRate: 15}, runner, sender, nil, bus)

	event.Publish(bus, event.GameStarted, event.GameStartedArgs{
		RoomID:     9411,
		Seed:       424242,
		PlayerUIDs: []uint64{101},
	})
	room := mgr.roomForUID(101)
	if room == nil {
		t.Fatal("expected room")
	}

	// 直接进入 1-5 Boss 房并加载激活
	runner.Post(func() {
		room.advanceToStage(1, 5)
	})
	runner.Step(1)
	runner.Post(func() {
		for _, n := range room.floor.Nodes {
			if n.Role == RoleBoss {
				room.floor.CurrentNodeID = n.NodeID
				n.Visited = true
				n.Cleared = false
				n.Initialized = false
				room.mapDef = mapOrStart(n.MapID)
				room.refreshGeom()
				break
			}
		}
		room.phase = phaseLoading
		room.activate()
	})
	runner.Step(1)

	// 玩家直接站在房间中心（传送门刷点）贴脸击杀 1-5 非终局 Boss
	var centerPos Vec2
	runner.Post(func() {
		centerPos = safeStagePortalPos(room.geom)
		p1 := room.byUID[101]
		p1.Pos = centerPos
		if !room.roomHadBoss || !room.hasAliveBoss() {
			t.Errorf("expected live 1-5 boss")
			return
		}
		for _, e := range append([]*EnemyEntity(nil), room.enemies...) {
			if e.Alive {
				room.damageEnemyWithOptions(p1.EntityID, p1.UID, e, e.HP*10+100, e.Pos, damageEnemyOptions{BypassReductions: true})
			}
		}
	})
	// 击杀当帧：步骤 5 生成传送门并跳过当帧步骤 7a-bis，同时预热计时器为 1.5s
	runner.Step(1)

	var ratioInitial float32
	runner.Post(func() {
		if room.phase != phaseActive {
			t.Errorf("same-tick mid-arena boss kill must NOT trigger portal/talent select, phase=%v", room.phase)
		}
		if len(room.pickups) == 0 {
			t.Errorf("boss loot pickups must remain available on kill tick")
		}
		portal := room.activeStagePortal()
		if portal == nil {
			t.Errorf("expected FIELD_STAGE_PORTAL spawned")
			return
		}
		if portal.DelayedActionTimer <= 0 || portal.DelayedActionTimer > stagePortalWarmupSec {
			t.Errorf("portal DelayedActionTimer=%v, want in (0, %v]", portal.DelayedActionTimer, stagePortalWarmupSec)
		}
		ratioInitial = portal.chargeRatio()
		if ratioInitial > 0.05 {
			t.Errorf("initial portal chargeRatio=%v, want ~0", ratioInitial)
		}
	})
	runner.Step(1)

	// 推进 1.0s（30 tick，仍在 1.5s 预热期内）：玩家全程站在传送门中心，仍不得误触
	runner.Step(29)
	runner.Post(func() {
		if room.phase != phaseActive {
			t.Errorf("during 1.5s warmup player at center must NOT trigger portal, phase=%v", room.phase)
		}
		portal := room.activeStagePortal()
		if portal == nil {
			t.Errorf("portal disappeared during warmup")
			return
		}
		if portal.DelayedActionTimer <= 0 {
			t.Errorf("after ~1.0s warmup timer should still be > 0, got %v", portal.DelayedActionTimer)
		}
		midRatio := portal.chargeRatio()
		if midRatio <= ratioInitial || midRatio >= 1.0 {
			t.Errorf("mid-warmup chargeRatio=%v should be strictly in (%v, 1.0)", midRatio, ratioInitial)
		}
		// 保持站在传送门中心，等待预热结束
		room.byUID[101].Pos = portal.Pos
	})
	runner.Step(1)

	// 再推进 0.6s（18 tick，总计 > 1.5s）：预热归零后步入/驻留正常触发三选一
	sender.drain(101)
	runner.Step(18)

	var offer *knight.TalentOffer
	for _, m := range sender.drain(101) {
		if o := m.GetTalentOffer(); o != nil {
			offer = o
		}
	}
	runner.Post(func() {
		if room.phase != phaseTalentSelect {
			t.Errorf("after 1.5s warmup standing in portal must enter phaseTalentSelect, got phase=%v", room.phase)
		}
	})
	runner.Step(1)
	if offer == nil || offer.StageMajor != 1 || offer.StageMinor != 5 || offer.NextMajor != 2 || offer.NextMinor != 1 {
		t.Fatalf("expected 1-5 -> 2-1 TalentOffer after warmup, got %+v", offer)
	}
}

func TestD4StagePortalBacktrackAndReenterAdvancesToStage2(t *testing.T) {
	bus := event.NewBus()
	sender := newFakeSender()
	runner, err := tick.NewRunner(tick.Config{Rate: 30})
	if err != nil {
		t.Fatalf("new runner: %v", err)
	}
	mgr := NewManager(Config{TickRate: 30, SnapshotRate: 15}, runner, sender, nil, bus)

	event.Publish(bus, event.GameStarted, event.GameStartedArgs{
		RoomID:     9412,
		Seed:       515151,
		PlayerUIDs: []uint64{101},
	})
	room := mgr.roomForUID(101)
	if room == nil {
		t.Fatal("expected room")
	}

	loadPlayer := func() {
		var mapID, seq uint32
		runner.Post(func() {
			mapID = room.mapDef.ID
			seq = room.transitionSeq
		})
		runner.Step(1)
		mgr.Route(101, "p1", "c1", &knight.Envelope{
			MsgId:   knight.MsgId_MSG_ROOM_LOADED,
			Payload: &knight.Envelope_RoomLoaded{RoomLoaded: &knight.RoomLoaded{MapId: mapID, TransitionSeq: seq}},
		})
		runner.Step(1)
	}

	// 进入 1-5 Boss 房并激活
	runner.Post(func() { room.advanceToStage(1, 5) })
	runner.Step(1)
	var bossNodeID, neighborNodeID uint32
	var exitDirToNeighbor uint32
	runner.Post(func() {
		for _, n := range room.floor.Nodes {
			if n.Role == RoleBoss {
				bossNodeID = n.NodeID
				for dir, nbID := range n.Neighbors {
					exitDirToNeighbor = dir
					neighborNodeID = nbID
					break
				}
				room.floor.CurrentNodeID = n.NodeID
				n.Visited = true
				n.Cleared = false
				n.Initialized = false
				room.mapDef = mapOrStart(n.MapID)
				room.refreshGeom()
				break
			}
		}
		room.phase = phaseLoading
		room.activate()
	})
	runner.Step(1)
	if bossNodeID == 0 || neighborNodeID == 0 {
		t.Fatalf("failed to locate 1-5 boss node and neighbor")
	}

	// 击杀 1-5 非终局 Boss，验证门解锁且生成传送门
	runner.Post(func() {
		p1 := room.byUID[101]
		for _, e := range append([]*EnemyEntity(nil), room.enemies...) {
			if e.Alive {
				room.damageEnemyWithOptions(p1.EntityID, p1.UID, e, e.HP*10+100, e.Pos, damageEnemyOptions{BypassReductions: true})
			}
		}
	})
	runner.Step(2)
	runner.Post(func() {
		if !room.doorOpen || room.activeStagePortal() == nil {
			t.Errorf("after 1-5 boss kill expected doorOpen=true and active stage portal")
		}
		// 离开 Boss 房回溯至邻接房间
		room.transitionToGridNode(neighborNodeID, exitDirToNeighbor)
	})
	runner.Step(1)
	loadPlayer()

	// 验证离房后传送门已被清理
	runner.Post(func() {
		if room.floor.CurrentNodeID != neighborNodeID {
			t.Errorf("expected current node=%d after backtrack, got %d", neighborNodeID, room.floor.CurrentNodeID)
		}
		if room.activeStagePortal() != nil {
			t.Errorf("neighbor room must not have FIELD_STAGE_PORTAL")
		}
		// 重新返回已清的 1-5 Boss 房
		room.transitionToGridNode(bossNodeID, OppositeDoor(exitDirToNeighbor))
	})
	runner.Step(1)
	loadPlayer()

	// 验证返房后 FIELD_STAGE_PORTAL 被完整重建（含 1.5s 预热）
	var portalPos Vec2
	runner.Post(func() {
		if room.floor.CurrentNodeID != bossNodeID || !room.doorOpen {
			t.Errorf("expected cleared boss room %d with open doors, got node=%d doorOpen=%v", bossNodeID, room.floor.CurrentNodeID, room.doorOpen)
		}
		portal := room.activeStagePortal()
		if portal == nil {
			t.Errorf("re-entering cleared 1-5 boss room must reconstruct FIELD_STAGE_PORTAL")
			return
		}
		if portal.DelayedActionTimer <= 0 {
			t.Errorf("reconstructed portal must have warmup timer > 0, got %v", portal.DelayedActionTimer)
		}
		portalPos = portal.Pos
		// 玩家先远离传送门，等预热结束
		room.byUID[101].Pos = Vec2{X: portalPos.X + 4.0, Y: portalPos.Y}
	})
	runner.Step(46) // 完成 1.5s 预热

	// 预热完成后步入传送门，触发 1-5 -> 2-1 三选一并推进到 2-1
	sender.drain(101)
	runner.Post(func() {
		portal := room.activeStagePortal()
		if portal == nil || portal.DelayedActionTimer > 0 || portal.chargeRatio() != 1.0 {
			t.Errorf("portal should be warmed up and chargeRatio=1.0, got %+v", portal)
			return
		}
		room.byUID[101].Pos = portalPos
	})
	runner.Step(1)

	var offer *knight.TalentOffer
	for _, m := range sender.drain(101) {
		if o := m.GetTalentOffer(); o != nil {
			offer = o
		}
	}
	if offer == nil || offer.NextMajor != 2 || offer.NextMinor != 1 {
		t.Fatalf("expected 1-5 -> 2-1 TalentOffer after re-entering boss room, got %+v", offer)
	}
	mgr.Route(101, "p1", "c1", &knight.Envelope{
		MsgId:   knight.MsgId_MSG_TALENT_SELECT,
		Payload: &knight.Envelope_TalentSelect{TalentSelect: &knight.TalentSelect{OfferSeq: offer.OfferSeq, TalentId: offer.OptionIds[0]}},
	})
	runner.Step(1)
	loadPlayer()

	runner.Post(func() {
		if room.floor.MajorStage != 2 || room.floor.MinorStage != 1 || room.phase != phaseActive {
			t.Errorf("expected active stage 2-1 after backtrack+reenter+talent select, got %d-%d phase=%v",
				room.floor.MajorStage, room.floor.MinorStage, room.phase)
		}
	})
	runner.Step(1)
}
