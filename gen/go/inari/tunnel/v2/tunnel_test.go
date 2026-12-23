package tunnelv2_test

import (
	"context"
	"errors"
	"io"
	"testing"
	"time"

	connect "connectrpc.com/connect/v2"
	"connectrpc.com/connect/v2/connectinprocess"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/timestamppb"

	tunnelv2 "github.com/7K-Inari/inari-api/gen/go/inari/tunnel/v2"
	"github.com/7K-Inari/inari-api/gen/go/inari/tunnel/v2/tunnelv2connect"
)

// TestTunnelMessagePayloads round-trips every oneof payload variant through
// proto marshal/unmarshal to pin the wire contract shape.
func TestTunnelMessagePayloads(t *testing.T) {
	msgs := []*tunnelv2.TunnelMessage{
		{ConnectionId: "conn-1", Payload: &tunnelv2.TunnelMessage_Open{Open: &tunnelv2.TunnelOpen{
			Method: "GET",
			Path:   "/api/v1/namespaces?limit=10",
			Headers: map[string]*tunnelv2.StringList{
				"Impersonate-User":  {Values: []string{"alice"}},
				"Impersonate-Group": {Values: []string{"/tenant-acme/devs", "/tenant-acme/ops"}},
			},
			UpgradeExpected: true,
		}}},
		{ConnectionId: "conn-1", Payload: &tunnelv2.TunnelMessage_OpenResult{OpenResult: &tunnelv2.TunnelOpenResult{
			Status:  101,
			Headers: map[string]*tunnelv2.StringList{"Upgrade": {Values: []string{"websocket"}}},
		}}},
		{ConnectionId: "conn-1", Payload: &tunnelv2.TunnelMessage_OpenResult{OpenResult: &tunnelv2.TunnelOpenResult{
			Error: "apiserver unreachable",
		}}},
		{ConnectionId: "conn-1", Payload: &tunnelv2.TunnelMessage_Frame{Frame: &tunnelv2.TunnelFrame{
			Data:      []byte("hello"),
			HalfClose: true,
		}}},
		{ConnectionId: "conn-1", Payload: &tunnelv2.TunnelMessage_Close{Close: &tunnelv2.TunnelClose{Reason: "done"}}},
		{ConnectionId: "conn-1", Payload: &tunnelv2.TunnelMessage_Ping{Ping: &tunnelv2.TunnelPing{
			Time: timestamppb.New(time.Unix(1000, 0).UTC()),
		}}},
	}
	for _, msg := range msgs {
		data, err := proto.Marshal(msg)
		if err != nil {
			t.Fatalf("marshal %T: %v", msg.GetPayload(), err)
		}
		var got tunnelv2.TunnelMessage
		if err := proto.Unmarshal(data, &got); err != nil {
			t.Fatalf("unmarshal %T: %v", msg.GetPayload(), err)
		}
		if !proto.Equal(msg, &got) {
			t.Fatalf("round-trip mismatch for %T: want %v, got %v", msg.GetPayload(), msg, &got)
		}
	}
}

// TestMultiValuedHeadersPreserved pins the v2 headline change: repeated
// header values (e.g. Set-Cookie) survive the wire un-joined.
func TestMultiValuedHeadersPreserved(t *testing.T) {
	msg := &tunnelv2.TunnelMessage{
		ConnectionId: "conn-1",
		Payload: &tunnelv2.TunnelMessage_OpenResult{OpenResult: &tunnelv2.TunnelOpenResult{
			Status: 200,
			Headers: map[string]*tunnelv2.StringList{
				"Set-Cookie": {Values: []string{"a=1; Path=/", "b=2; Path=/api"}},
			},
		}},
	}
	data, err := proto.Marshal(msg)
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	var got tunnelv2.TunnelMessage
	if err := proto.Unmarshal(data, &got); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	values := got.GetOpenResult().GetHeaders()["Set-Cookie"].GetValues()
	if len(values) != 2 || values[0] != "a=1; Path=/" || values[1] != "b=2; Path=/api" {
		t.Fatalf("multi-valued header not preserved: %v", values)
	}
}

// TestConnectStream wires a generated Connect client to a generated handler
// in process and echoes one TunnelOpen/TunnelFrame pair, proving the bidi
// stream contract compiles and round-trips end to end.
func TestConnectStream(t *testing.T) {
	server := connect.NewServer()
	tunnelv2connect.RegisterTunnelServiceHandler(server, echoTunnelHandler{})
	client := tunnelv2connect.NewTunnelServiceClient(connect.NewClient(connectinprocess.New(server)))

	stream, err := client.Connect(context.Background())
	if err != nil {
		t.Fatalf("connect: %v", err)
	}
	defer func() { _ = stream.Close() }()

	open := &tunnelv2.TunnelMessage{
		ConnectionId: "conn-1",
		Payload: &tunnelv2.TunnelMessage_Open{Open: &tunnelv2.TunnelOpen{
			Method: "GET",
			Path:   "/api/v1/pods",
		}},
	}
	if err := stream.Send(open); err != nil {
		t.Fatalf("send open: %v", err)
	}
	if err := stream.CloseSend(); err != nil {
		t.Fatalf("close send: %v", err)
	}

	got, err := stream.Receive()
	if err != nil {
		t.Fatalf("receive: %v", err)
	}
	if got.GetConnectionId() != "conn-1" || got.GetOpen().GetPath() != "/api/v1/pods" {
		t.Fatalf("unexpected echo: %v", got)
	}
	if _, err := stream.Receive(); !errors.Is(err, io.EOF) {
		t.Fatalf("expected EOF after echo, got %v", err)
	}
}

// TestTunnelMessageEmptyConnectionId verifies that an empty connection_id is
// valid for session-level messages such as Ping. The contract does not enforce
// UUID formatting at the wire level.
func TestTunnelMessageEmptyConnectionId(t *testing.T) {
	msg := &tunnelv2.TunnelMessage{
		Payload: &tunnelv2.TunnelMessage_Ping{Ping: &tunnelv2.TunnelPing{
			Time: timestamppb.New(time.Unix(1000, 0).UTC()),
		}},
	}
	data, err := proto.Marshal(msg)
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	var got tunnelv2.TunnelMessage
	if err := proto.Unmarshal(data, &got); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if got.GetConnectionId() != "" {
		t.Fatalf("expected empty connection_id, got %q", got.GetConnectionId())
	}
	if got.GetPing() == nil {
		t.Fatal("expected Ping payload")
	}
}

// TestTunnelMessageNoPayload verifies that a message with no oneof payload set
// round-trips cleanly. This is the default state on the wire.
func TestTunnelMessageNoPayload(t *testing.T) {
	msg := &tunnelv2.TunnelMessage{ConnectionId: "conn-empty"}
	data, err := proto.Marshal(msg)
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	var got tunnelv2.TunnelMessage
	if err := proto.Unmarshal(data, &got); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if got.GetConnectionId() != "conn-empty" {
		t.Fatalf("connection_id mismatch: got %q", got.GetConnectionId())
	}
	if got.GetPayload() != nil {
		t.Fatalf("expected nil payload, got %T", got.GetPayload())
	}
}

// TestTunnelMessageOneofLastWriteWins verifies proto3 oneof behavior when the
// payload is overwritten. The generated Go oneof exposes only the last field.
func TestTunnelMessageOneofLastWriteWins(t *testing.T) {
	msg := &tunnelv2.TunnelMessage{
		ConnectionId: "conn-1",
		Payload:      &tunnelv2.TunnelMessage_Open{Open: &tunnelv2.TunnelOpen{Method: "GET", Path: "/"}},
	}
	msg.Payload = &tunnelv2.TunnelMessage_Close{Close: &tunnelv2.TunnelClose{Reason: "overwritten"}}

	data, err := proto.Marshal(msg)
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	var got tunnelv2.TunnelMessage
	if err := proto.Unmarshal(data, &got); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if got.GetOpen() != nil {
		t.Fatalf("expected open to be cleared, got %v", got.GetOpen())
	}
	if got.GetClose().GetReason() != "overwritten" {
		t.Fatalf("close reason mismatch: got %q", got.GetClose().GetReason())
	}
}

// TestTunnelFrameLargeData verifies that the frame payload does not impose an
// arbitrary size limit at the protobuf layer. The 32 KiB comment is an
// application-level convention, not a wire constraint.
func TestTunnelFrameLargeData(t *testing.T) {
	large := make([]byte, 1<<20) // 1 MiB
	for i := range large {
		large[i] = byte(i % 256)
	}
	msg := &tunnelv2.TunnelMessage{
		ConnectionId: "conn-large",
		Payload:      &tunnelv2.TunnelMessage_Frame{Frame: &tunnelv2.TunnelFrame{Data: large}},
	}
	data, err := proto.Marshal(msg)
	if err != nil {
		t.Fatalf("marshal 1 MiB frame: %v", err)
	}
	var got tunnelv2.TunnelMessage
	if err := proto.Unmarshal(data, &got); err != nil {
		t.Fatalf("unmarshal 1 MiB frame: %v", err)
	}
	gotFrame := got.GetFrame()
	if gotFrame == nil {
		t.Fatal("expected Frame payload")
	}
	if len(gotFrame.GetData()) != len(large) {
		t.Fatalf("frame data length mismatch: got %d, want %d", len(gotFrame.GetData()), len(large))
	}
	for i := range large {
		if gotFrame.GetData()[i] != large[i] {
			t.Fatalf("frame data mismatch at index %d", i)
		}
	}
}

// TestTunnelOpenResultErrorOnly verifies that an OpenResult carrying only an
// error (no status) round-trips and is distinguishable from a success result.
func TestTunnelOpenResultErrorOnly(t *testing.T) {
	msg := &tunnelv2.TunnelMessage{
		ConnectionId: "conn-1",
		Payload: &tunnelv2.TunnelMessage_OpenResult{OpenResult: &tunnelv2.TunnelOpenResult{
			Error: "apiserver unreachable",
		}},
	}
	data, err := proto.Marshal(msg)
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	var got tunnelv2.TunnelMessage
	if err := proto.Unmarshal(data, &got); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if got.GetOpenResult().GetStatus() != 0 {
		t.Fatalf("expected zero status, got %d", got.GetOpenResult().GetStatus())
	}
	if got.GetOpenResult().GetError() != "apiserver unreachable" {
		t.Fatalf("error mismatch: got %q", got.GetOpenResult().GetError())
	}
}

// TestTunnelCloseEmptyReason verifies that a close message with an empty reason
// round-trips. Empty reason is valid for normal EOF.
func TestTunnelCloseEmptyReason(t *testing.T) {
	msg := &tunnelv2.TunnelMessage{
		ConnectionId: "conn-1",
		Payload:      &tunnelv2.TunnelMessage_Close{Close: &tunnelv2.TunnelClose{}},
	}
	data, err := proto.Marshal(msg)
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	var got tunnelv2.TunnelMessage
	if err := proto.Unmarshal(data, &got); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if got.GetClose().GetReason() != "" {
		t.Fatalf("expected empty reason, got %q", got.GetClose().GetReason())
	}
}

type echoTunnelHandler struct{}

func (echoTunnelHandler) Connect(
	_ context.Context,
	stream tunnelv2connect.TunnelServiceConnectServerStream,
) error {
	for {
		msg, err := stream.Receive()
		if errors.Is(err, io.EOF) {
			return nil
		}
		if err != nil {
			return err
		}
		if err := stream.Send(msg); err != nil {
			return err
		}
	}
}
