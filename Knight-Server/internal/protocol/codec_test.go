package protocol

import (
	"bytes"
	"testing"

	"google.golang.org/protobuf/proto"

	knight "knight-server/protogen"
)

func TestEncodeDecodeRoundTrip(t *testing.T) {
	data, err := Encode(&knight.Envelope{Payload: &knight.Envelope_Heartbeat{Heartbeat: &knight.Heartbeat{}}})
	if err != nil {
		t.Fatalf("encode: %v", err)
	}
	env, err := Decode(data)
	if err != nil {
		t.Fatalf("decode: %v", err)
	}
	if env.MsgId != knight.MsgId_MSG_HEARTBEAT {
		t.Fatalf("msg_id = %v", env.MsgId)
	}
	if env.GetHeartbeat() == nil {
		t.Fatal("payload not heartbeat")
	}
}

func TestEncodeFillsMsgID(t *testing.T) {
	data, err := Encode(&knight.Envelope{Payload: &knight.Envelope_JoinRoomReq{
		JoinRoomReq: &knight.JoinRoomReq{RoomId: 42},
	}})
	if err != nil {
		t.Fatalf("encode: %v", err)
	}
	env, err := Decode(data)
	if err != nil {
		t.Fatalf("decode: %v", err)
	}
	if env.MsgId != knight.MsgId_MSG_JOIN_ROOM_REQ || env.GetJoinRoomReq().RoomId != 42 {
		t.Fatalf("unexpected envelope: %v %+v", env.MsgId, env.GetJoinRoomReq())
	}
}

func TestDecodeRejectsMsgIDMismatch(t *testing.T) {
	// Heartbeat 载荷但 msg_id=MSG_ERROR：按协议违规拒绝
	raw, _ := proto.Marshal(&knight.Envelope{
		MsgId:   knight.MsgId_MSG_ERROR,
		Payload: &knight.Envelope_Heartbeat{Heartbeat: &knight.Heartbeat{}},
	})
	if _, err := Decode(raw); err == nil {
		t.Fatal("expected error for msg_id/payload mismatch")
	}
}

func TestDecodeRejectsEmptyPayload(t *testing.T) {
	raw, _ := proto.Marshal(&knight.Envelope{MsgId: knight.MsgId_MSG_HEARTBEAT})
	if _, err := Decode(raw); err == nil {
		t.Fatal("expected error for empty payload")
	}
}

func TestDecodeRejectsGarbage(t *testing.T) {
	if _, err := Decode(bytes.Repeat([]byte{0xFF}, 32)); err == nil {
		t.Fatal("expected error for garbage bytes")
	}
}

func TestEncodeError(t *testing.T) {
	data, err := EncodeError(knight.ErrorCode_ERR_KICKED_TIMEOUT, "heartbeat timeout")
	if err != nil {
		t.Fatalf("encode: %v", err)
	}
	env, err := Decode(data)
	if err != nil {
		t.Fatalf("decode: %v", err)
	}
	e := env.GetError()
	if e == nil || e.Code != knight.ErrorCode_ERR_KICKED_TIMEOUT || e.Message != "heartbeat timeout" {
		t.Fatalf("unexpected error envelope: %+v", e)
	}
}

func TestEncodeRejectsEmptyPayload(t *testing.T) {
	if _, err := Encode(&knight.Envelope{}); err == nil {
		t.Fatal("expected error for empty payload")
	}
}

func TestEncodeDecodeSkillEvent(t *testing.T) {
	data, err := Encode(&knight.Envelope{Payload: &knight.Envelope_SkillEvent{
		SkillEvent: &knight.SkillEvent{
			CasterId:    7,
			SkillId:     1,
			PosX:        12.5,
			PosY:        8.25,
			DirAngle:    45,
			CooldownSec: 5.0,
		},
	}})
	if err != nil {
		t.Fatalf("encode skill event: %v", err)
	}
	env, err := Decode(data)
	if err != nil {
		t.Fatalf("decode skill event: %v", err)
	}
	if env.MsgId != knight.MsgId_MSG_SKILL_EVENT {
		t.Fatalf("msg_id = %v, want MSG_SKILL_EVENT", env.MsgId)
	}
	se := env.GetSkillEvent()
	if se == nil || se.CasterId != 7 || se.SkillId != 1 || se.CooldownSec != 5.0 {
		t.Fatalf("unexpected skill event: %+v", se)
	}
}

func TestEncodeDecodeM4Messages(t *testing.T) {
	cases := []*knight.Envelope{
		{Payload: &knight.Envelope_SetLoadout{SetLoadout: &knight.SetLoadout{CharacterId: 2, WeaponId: 5}}},
		{Payload: &knight.Envelope_RoomChatReq{RoomChatReq: &knight.RoomChatReq{Content: "hello"}}},
		{Payload: &knight.Envelope_RoomChatPush{RoomChatPush: &knight.RoomChatPush{SenderUid: 1, SenderName: "a", Content: "hi", TimestampMs: 123}}},
		{Payload: &knight.Envelope_FloorLayout{FloorLayout: &knight.FloorLayout{
			MajorStage:       1,
			MinorStage:       2,
			TotalMinorStages: 3,
			CurrentNodeId:    1,
			Nodes: []*knight.FloorNodeMeta{
				{NodeId: 1, GridX: 2, GridY: 2, MapId: 1, Role: 0, DoorsMask: 5, Cleared: true, Visited: true},
				{NodeId: 2, GridX: 3, GridY: 2, MapId: 2, Role: 1, DoorsMask: 8, Cleared: false, Visited: false},
			},
		}}},
		{Payload: &knight.Envelope_RoomTransition{RoomTransition: &knight.RoomTransition{
			MapId: 10, RoomIndex: 1, TotalRooms: 6, NodeId: 3, DoorsMask: 8, EntryDir: 8,
			MajorStage: 1, MinorStage: 3, RoomRole: 5, TransitionSeq: 4,
		}}},
		{Payload: &knight.Envelope_RoomLoaded{RoomLoaded: &knight.RoomLoaded{MapId: 10, TransitionSeq: 4}}},
		{Payload: &knight.Envelope_PickupRejected{PickupRejected: &knight.PickupRejected{
			TargetEntityId: 42,
			ItemConfigId:   5,
			Reason:         knight.PickupRejectReason_PICKUP_REJECT_BOTH_FULL,
		}}},
		{Payload: &knight.Envelope_MeleeEvent{MeleeEvent: &knight.MeleeEvent{
			AttackerId:   1,
			WeaponId:     11,
			AttackStyle:  knight.MeleeAttackStyle_MELEE_STYLE_SLASH,
			PosX:         5,
			PosY:         6,
			DirAngle:     90,
			Range:        2.2,
			ArcOrWidth:   120,
			EnhanceFlags: uint32(knight.ProjectileEnhanceFlag_ENHANCE_FLAG_FLAME | knight.ProjectileEnhanceFlag_ENHANCE_FLAG_THUNDER),
		}}},
		{Payload: &knight.Envelope_WaveWarning{WaveWarning: &knight.WaveWarning{
			WaveIndex:  2,
			TotalWaves: 2,
			DelaySec:   1.2,
			Points: []*knight.WaveSpawnPoint{
				{PosX: 10.5, PosY: 8.5, IsElite: true},
				{PosX: 18.0, PosY: 12.0, IsElite: false},
			},
		}}},
		{Payload: &knight.Envelope_ComboEvent{ComboEvent: &knight.ComboEvent{
			Kind:     knight.ComboEventKind_COMBO_FLAME_PRISM_STORM,
			PosX:     12.0,
			PosY:     9.0,
			Radius:   5.25,
			ActorId:  1,
			TargetId: 20,
		}}},
		{Payload: &knight.Envelope_ComboEvent{ComboEvent: &knight.ComboEvent{
			Kind:     knight.ComboEventKind_COMBO_SHOCK_CHAIN,
			PosX:     6.5,
			PosY:     7.5,
			Radius:   3.2,
			ActorId:  2,
			TargetId: 30,
		}}},
		{Payload: &knight.Envelope_ComboEvent{ComboEvent: &knight.ComboEvent{
			Kind:     knight.ComboEventKind_COMBO_GRAVITY_PULL,
			PosX:     10.0,
			PosY:     8.0,
			Radius:   3.5,
			ActorId:  3,
			TargetId: 0,
		}}},
		{Payload: &knight.Envelope_ComboEvent{ComboEvent: &knight.ComboEvent{
			Kind:     knight.ComboEventKind_COMBO_ALLY_HEAL,
			PosX:     4.0,
			PosY:     5.0,
			Radius:   1.2,
			ActorId:  1,
			TargetId: 2,
		}}},
		{Payload: &knight.Envelope_BeamEvent{BeamEvent: &knight.BeamEvent{
			AttackerId:   1,
			WeaponId:     16,
			StartX:       3.0,
			StartY:       4.0,
			EndX:         18.5,
			EndY:         4.0,
			EnhanceFlags: uint32(knight.ProjectileEnhanceFlag_ENHANCE_FLAG_FLAME | knight.ProjectileEnhanceFlag_ENHANCE_FLAG_THUNDER),
			HitCount:     3,
		}}},
		{Payload: &knight.Envelope_MeleeEvent{MeleeEvent: &knight.MeleeEvent{
			AttackerId:       1,
			WeaponId:         20,
			AttackStyle:      knight.MeleeAttackStyle_MELEE_STYLE_SLAM,
			PosX:             8.0,
			PosY:             8.0,
			DirAngle:         0,
			Range:            2.4,
			ArcOrWidth:       360,
			DestroyedBullets: 4,
			EnhanceFlags:     uint32(knight.ProjectileEnhanceFlag_ENHANCE_FLAG_FLAME),
		}}},
		{Payload: &knight.Envelope_TelegraphEvent{TelegraphEvent: &knight.TelegraphEvent{
			SourceEntityId: 42,
			Kind:           knight.TelegraphKind_TELEGRAPH_COLOSSUS_LASER,
			StartX:         16.0,
			StartY:         11.0,
			EndX:           28.5,
			EndY:           11.0,
			RadiusOrWidth:  0.55,
			DurationSec:    1.2,
		}}},
		{Payload: &knight.Envelope_ComboEvent{ComboEvent: &knight.ComboEvent{
			Kind:     knight.ComboEventKind_COMBO_CHARGER_WALL_STUN,
			PosX:     10.0,
			PosY:     8.0,
			Radius:   1.5,
			ActorId:  12,
			TargetId: 12,
		}}},
		{Payload: &knight.Envelope_ComboEvent{ComboEvent: &knight.ComboEvent{
			Kind:     knight.ComboEventKind_COMBO_HIVE_CRYSTALS_BROKEN,
			PosX:     16.0,
			PosY:     11.0,
			Radius:   4.0,
			ActorId:  106,
			TargetId: 106,
		}}},
		{Payload: &knight.Envelope_ComboEvent{ComboEvent: &knight.ComboEvent{
			Kind:     knight.ComboEventKind_COMBO_TWIN_SHIELD_BREAK,
			PosX:     16.0,
			PosY:     11.0,
			Radius:   5.0,
			ActorId:  103,
			TargetId: 104,
		}}},
		{Payload: &knight.Envelope_Snapshot{Snapshot: &knight.Snapshot{
			Tick: 100,
			Entities: []*knight.EntityState{
				{
					EntityId:       50,
					Type:           knight.EntityType_ENTITY_BOSS,
					ConfigId:       105,
					LinkedTargetId: 51,
					BossMechFlags:  uint32(knight.BossMechFlag_BOSS_MECH_FRONT_SHIELD | knight.BossMechFlag_BOSS_MECH_BACK_WEAKPOINT),
				},
				{
					EntityId:    52,
					Type:        knight.EntityType_ENTITY_FIELD,
					FieldKind:   knight.FieldKind_FIELD_HAZARD_POOL,
					FieldRadius: 2.0,
					FieldTier:   1,
				},
				{
					EntityId:    53,
					Type:        knight.EntityType_ENTITY_FIELD,
					FieldKind:   knight.FieldKind_FIELD_STAGE_PORTAL,
					FieldRadius: 2.0,
					FieldTier:   1,
				},
			},
		}}},
		{Payload: &knight.Envelope_TalentOffer{TalentOffer: &knight.TalentOffer{
			StageMajor:  1,
			StageMinor:  1,
			NextMajor:   1,
			NextMinor:   2,
			OptionIds:   []uint32{1, 6, 8},
			TimeoutSec:  15.0,
			TotalVoters: 2,
			OfferSeq:    1,
		}}},
		{Payload: &knight.Envelope_TalentSelect{TalentSelect: &knight.TalentSelect{
			OfferSeq: 1,
			TalentId: 8,
		}}},
		{Payload: &knight.Envelope_TalentProgress{TalentProgress: &knight.TalentProgress{
			OfferSeq:      1,
			SelectedCount: 1,
			TotalVoters:   2,
			RemainingSec:  12.5,
			Choices: []*knight.TalentChoiceSummary{
				{Uid: 101, TalentId: 8},
				{Uid: 102, TalentId: 0},
			},
		}}},
	}
	for _, c := range cases {
		data, err := Encode(c)
		if err != nil {
			t.Fatalf("encode %T: %v", c.Payload, err)
		}
		got, err := Decode(data)
		if err != nil {
			t.Fatalf("decode %T: %v", c.Payload, err)
		}
		if got.MsgId != c.MsgId {
			t.Fatalf("msg_id = %v, want %v", got.MsgId, c.MsgId)
		}
	}
}
