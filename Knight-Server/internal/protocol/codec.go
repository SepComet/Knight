// Package protocol 封装 Envelope 的编解码与契约校验，
// 与客户端 Knight-Client/Scripts/Runtime/Network/EnvelopeCodec.cs 语义对称：
// msg_id 必须与 oneof payload 分支一致，不一致按协议违规处理。
package protocol

import (
	"errors"
	"fmt"

	"google.golang.org/protobuf/encoding/protojson"
	"google.golang.org/protobuf/proto"

	knight "knight-server/protogen"
)

// Codec 抽象 Envelope 编解码格式，用于 Protobuf 二进制与 JSON 对照实验。
type Codec interface {
	FormatName() string
	Encode(env *knight.Envelope) ([]byte, error)
	Decode(data []byte) (*knight.Envelope, error)
}

// ProtobufCodec 默认 Protobuf 二进制编解码器。
type ProtobufCodec struct{}

func (ProtobufCodec) FormatName() string                           { return "protobuf" }
func (ProtobufCodec) Encode(env *knight.Envelope) ([]byte, error)  { return Encode(env) }
func (ProtobufCodec) Decode(data []byte) (*knight.Envelope, error) { return Decode(data) }

// JSONCodec Protobuf JSON 编解码器（与客户端 JsonEnvelopeCodec 对齐）。
type JSONCodec struct{}

func (JSONCodec) FormatName() string { return "json" }

func (JSONCodec) Encode(env *knight.Envelope) ([]byte, error) {
	if err := prepareEncode(env); err != nil {
		return nil, err
	}
	return protojson.Marshal(env)
}

func (JSONCodec) Decode(data []byte) (*knight.Envelope, error) {
	env := &knight.Envelope{}
	if err := protojson.Unmarshal(data, env); err != nil {
		return nil, fmt.Errorf("json envelope 解析失败: %w", err)
	}
	if err := validateDecoded(env); err != nil {
		return nil, err
	}
	return env, nil
}

// Decode 解析单个传输包载荷（Envelope 字节）并校验 msg_id / payload 一致性。
func Decode(data []byte) (*knight.Envelope, error) {
	env := &knight.Envelope{}
	if err := proto.Unmarshal(data, env); err != nil {
		return nil, fmt.Errorf("envelope 解析失败: %w", err)
	}
	if err := validateDecoded(env); err != nil {
		return nil, err
	}
	return env, nil
}

func validateDecoded(env *knight.Envelope) error {
	if env.GetPayload() == nil {
		return errors.New("envelope 缺少 payload")
	}
	expected, ok := expectedMsgID(env)
	if !ok {
		return fmt.Errorf("envelope 未知 payload 分支: %T", env.Payload)
	}
	if env.MsgId != expected {
		return fmt.Errorf("msg_id 与 payload 不一致: msg_id=%v payload=%T 期望 msg_id=%v",
			env.MsgId, env.Payload, expected)
	}
	return nil
}

func prepareEncode(env *knight.Envelope) error {
	if env.GetPayload() == nil {
		return errors.New("envelope 缺少 payload")
	}
	expected, ok := expectedMsgID(env)
	if !ok {
		return fmt.Errorf("未定义的 payload 分支: %T", env.Payload)
	}
	env.MsgId = expected
	return nil
}

// Encode 填充 msg_id（按 payload 分支推导）并序列化。payload 为空返回错误。
func Encode(env *knight.Envelope) ([]byte, error) {
	if err := prepareEncode(env); err != nil {
		return nil, err
	}
	return proto.Marshal(env)
}

// EncodeError 构造 S→C 错误消息字节。
func EncodeError(code knight.ErrorCode, message string) ([]byte, error) {
	return Encode(&knight.Envelope{Payload: &knight.Envelope_Error{
		Error: &knight.Error{Code: code, Message: message},
	}})
}

// EncodeAck 构造握手应答字节。
func EncodeAck(ack *knight.HandshakeAck) ([]byte, error) {
	return Encode(&knight.Envelope{Payload: &knight.Envelope_HandshakeAck{HandshakeAck: ack}})
}

// expectedMsgID 按 payload 分支反查应有的 MsgId（对应客户端 ExpectedMsgId）。
// 参数用 *knight.Envelope：oneof 持有接口类型未导出，通过对字段值做类型开关判别。
func expectedMsgID(env *knight.Envelope) (knight.MsgId, bool) {
	switch env.Payload.(type) {
	// 1~31 连接与会话
	case *knight.Envelope_HandshakeReq:
		return knight.MsgId_MSG_HANDSHAKE_REQ, true
	case *knight.Envelope_HandshakeAck:
		return knight.MsgId_MSG_HANDSHAKE_ACK, true
	case *knight.Envelope_Heartbeat:
		return knight.MsgId_MSG_HEARTBEAT, true
	case *knight.Envelope_Error:
		return knight.MsgId_MSG_ERROR, true
	// 32~63 大厅与房间
	case *knight.Envelope_CreateRoomReq:
		return knight.MsgId_MSG_CREATE_ROOM_REQ, true
	case *knight.Envelope_JoinRoomReq:
		return knight.MsgId_MSG_JOIN_ROOM_REQ, true
	case *knight.Envelope_LeaveRoom:
		return knight.MsgId_MSG_LEAVE_ROOM, true
	case *knight.Envelope_SetReady:
		return knight.MsgId_MSG_SET_READY, true
	case *knight.Envelope_StartGame:
		return knight.MsgId_MSG_START_GAME, true
	case *knight.Envelope_RoomStatePush:
		return knight.MsgId_MSG_ROOM_STATE_PUSH, true
	case *knight.Envelope_GameStart:
		return knight.MsgId_MSG_GAME_START, true
	case *knight.Envelope_GetRoomListReq:
		return knight.MsgId_MSG_GET_ROOM_LIST_REQ, true
	case *knight.Envelope_GetRoomListResp:
		return knight.MsgId_MSG_GET_ROOM_LIST_RESP, true
	case *knight.Envelope_SetLoadout:
		return knight.MsgId_MSG_SET_LOADOUT, true
	case *knight.Envelope_RoomChatReq:
		return knight.MsgId_MSG_ROOM_CHAT_REQ, true
	case *knight.Envelope_RoomChatPush:
		return knight.MsgId_MSG_ROOM_CHAT_PUSH, true
	// 64~95 游戏内可靠事件
	case *knight.Envelope_EntitySpawn:
		return knight.MsgId_MSG_ENTITY_SPAWN, true
	case *knight.Envelope_EntityDespawn:
		return knight.MsgId_MSG_ENTITY_DESPAWN, true
	case *knight.Envelope_DamageEvent:
		return knight.MsgId_MSG_DAMAGE_EVENT, true
	case *knight.Envelope_DoorState:
		return knight.MsgId_MSG_DOOR_STATE, true
	case *knight.Envelope_RoomTransition:
		return knight.MsgId_MSG_ROOM_TRANSITION, true
	case *knight.Envelope_RoomLoaded:
		return knight.MsgId_MSG_ROOM_LOADED, true
	case *knight.Envelope_ItemPicked:
		return knight.MsgId_MSG_ITEM_PICKED, true
	case *knight.Envelope_PlayerLeft:
		return knight.MsgId_MSG_PLAYER_LEFT, true
	case *knight.Envelope_GameResult:
		return knight.MsgId_MSG_GAME_RESULT, true
	case *knight.Envelope_SkillEvent:
		return knight.MsgId_MSG_SKILL_EVENT, true
	case *knight.Envelope_MeleeEvent:
		return knight.MsgId_MSG_MELEE_EVENT, true
	case *knight.Envelope_FloorLayout:
		return knight.MsgId_MSG_FLOOR_LAYOUT, true
	case *knight.Envelope_PickupRejected:
		return knight.MsgId_MSG_PICKUP_REJECTED, true
	case *knight.Envelope_WaveWarning:
		return knight.MsgId_MSG_WAVE_WARNING, true
	case *knight.Envelope_ComboEvent:
		return knight.MsgId_MSG_COMBO_EVENT, true
	case *knight.Envelope_BeamEvent:
		return knight.MsgId_MSG_BEAM_EVENT, true
	case *knight.Envelope_TelegraphEvent:
		return knight.MsgId_MSG_TELEGRAPH_EVENT, true
	case *knight.Envelope_TalentOffer:
		return knight.MsgId_MSG_TALENT_OFFER, true
	case *knight.Envelope_TalentSelect:
		return knight.MsgId_MSG_TALENT_SELECT, true
	case *knight.Envelope_TalentProgress:
		return knight.MsgId_MSG_TALENT_PROGRESS, true
	// 96~127 高频通道
	case *knight.Envelope_Snapshot:
		return knight.MsgId_MSG_SNAPSHOT, true
	case *knight.Envelope_InputBatch:
		return knight.MsgId_MSG_INPUT_BATCH, true
	default:
		return knight.MsgId_MSG_NONE, false
	}
}
