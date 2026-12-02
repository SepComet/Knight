package tcp_test

import (
	"net"
	"testing"
	"time"

	"knight-server/internal/event"
	"knight-server/internal/kcp2k"
	"knight-server/internal/protocol"
	"knight-server/internal/session"
	"knight-server/internal/tcp"

	knight "knight-server/protogen"
)

type stubValidator struct{}

func (stubValidator) Validate(token string) (uint64, string, bool) {
	if token == "valid-token" {
		return 1001, "KnightTester", true
	}
	return 0, "", false
}

func TestTCPServerWithSessionManager_ProtobufAndJSON(t *testing.T) {
	for _, tc := range []struct {
		name  string
		codec protocol.Codec
	}{
		{name: "protobuf", codec: protocol.ProtobufCodec{}},
		{name: "json", codec: protocol.JSONCodec{}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var mgr *session.Manager
			srv, err := tcp.Listen("127.0.0.1:0", tcp.Callbacks{
				OnConnect:    func(id string) { mgr.OnKcpConnect(id) },
				OnData:       func(id string, data []byte, ch kcp2k.Channel) { mgr.OnKcpData(id, data, ch) },
				OnDisconnect: func(id string) { mgr.OnKcpDisconnect(id) },
			})
			if err != nil {
				t.Fatalf("listen: %v", err)
			}
			defer srv.Stop()

			bus := event.NewBus()
			mgr = session.NewManager(session.Config{
				ProtoVersion:     7,
				SessionLimit:     10,
				HeartbeatTimeout: 5 * time.Second,
				Codec:            tc.codec,
			}, stubValidator{}, srv, bus)
			defer mgr.Close()

			go srv.Run()

			conn, err := net.DialTimeout("tcp", srv.LocalAddr().String(), 2*time.Second)
			if err != nil {
				t.Fatalf("dial: %v", err)
			}
			defer conn.Close()
			_ = conn.SetDeadline(time.Now().Add(3 * time.Second))

			reqBytes, err := tc.codec.Encode(&knight.Envelope{
				Payload: &knight.Envelope_HandshakeReq{
					HandshakeReq: &knight.HandshakeReq{
						ProtoVersion: 7,
						Token:        "valid-token",
					},
				},
			})
			if err != nil {
				t.Fatalf("encode req: %v", err)
			}
			if err := tcp.WriteFrame(conn, reqBytes); err != nil {
				t.Fatalf("write frame: %v", err)
			}

			respBytes, err := tcp.ReadFrame(conn)
			if err != nil {
				t.Fatalf("read frame: %v", err)
			}
			env, err := tc.codec.Decode(respBytes)
			if err != nil {
				t.Fatalf("decode resp: %v", err)
			}
			ack := env.GetHandshakeAck()
			if ack == nil || ack.Uid != 1001 || ack.Name != "KnightTester" {
				t.Fatalf("unexpected ack: %+v", env)
			}
		})
	}
}
