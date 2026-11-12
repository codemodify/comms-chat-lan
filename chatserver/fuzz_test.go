package chatserver

import (
	"bytes"
	"context"
	"net"
	"strings"
	"testing"
	"time"

	"github.com/codemodify/comms-chat-lan/chat"
	"github.com/codemodify/comms-chat-lan/chatwire"
)

func wire(frames ...chatwire.Frame) []byte {
	var out bytes.Buffer
	for _, f := range frames {
		if err := chatwire.WriteFrame(&out, f); err != nil {
			panic(err)
		}
	}
	return out.Bytes()
}

// FuzzServerSession: whatever an enrolled client sends after its hello
// (frames of every kind, in any order, with any fields, or bytes that are
// no frame at all), the server stays up: the next client still enrols and
// is welcomed. The server here listens on 127.0.0.1 only, with no
// discovery.
func FuzzServerSession(f *testing.F) {
	other := chat.PeerID(strings.Repeat("be", 16))
	room := chat.RoomConv("general")
	f.Add(wire(chatwire.Frame{Type: chatwire.FrameJoin, Room: "general"}, chatwire.Frame{Type: chatwire.FrameMsg, ID: "m1", Conv: room, Body: "hi"}))
	f.Add(wire(chatwire.Frame{Type: chatwire.FrameMsg, ID: "m2", Conv: chat.DirectConv(other), Body: "psst"}, chatwire.Frame{Type: chatwire.FrameTyping, Conv: room, Typing: true}))
	f.Add(wire(chatwire.Frame{Type: chatwire.FrameOffer, Transfer: "t1", To: other, Name: "../../etc/passwd", Size: 1 << 40},
		chatwire.Frame{Type: chatwire.FrameChunk, Transfer: "t1", Offset: -5, Data: []byte("abc")}, chatwire.Frame{Type: chatwire.FrameDone, Transfer: "t1"}))
	f.Add(wire(chatwire.Frame{Type: chatwire.FrameAccept, Transfer: "nope"}, chatwire.Frame{Type: chatwire.FrameDecline, Transfer: "nope"},
		chatwire.Frame{Type: chatwire.FramePresence, Presence: "nonsense"}, chatwire.Frame{Type: chatwire.FrameLeave, Room: ""}))
	f.Add(wire(chatwire.Frame{Type: chatwire.FrameHello, Version: 2, From: other}, chatwire.Frame{Type: chatwire.FramePing}, chatwire.Frame{Type: chatwire.FrameBye}))
	f.Add(wire(chatwire.Frame{Type: chatwire.FrameRoster, Peers: []chat.Peer{{ID: other}}}, chatwire.Frame{Type: chatwire.FrameSeq, ID: "m1", Seq: 99}))
	f.Add([]byte{0, 0, 0, 3, 'n', 'o', '!'})
	f.Add([]byte{0, 0x10, 0, 1, '{'})

	session := sessionHarness(f)
	f.Fuzz(func(t *testing.T, data []byte) { session(t, data) })
}

// sessionHarness starts the server and its receiving client for
// FuzzServerSession and returns one input's run: a client enrols, sends
// the input, leaves, and another client must still enrol.
func sessionHarness(tb testing.TB) func(tb testing.TB, data []byte) {
	other := chat.PeerID(strings.Repeat("be", 16))
	tb.Setenv(chat.EnvHome, tb.TempDir())
	ctx, cancel := context.WithCancel(context.Background())
	addr, srv, stop, err := StartInProcess(ctx, chatwire.NoDiscovery())
	if err != nil {
		cancel()
		tb.Fatal(err)
	}
	tb.Cleanup(func() { stop(); cancel() })

	enrol := func(id chat.PeerID) (net.Conn, error) {
		conn, err := net.DialTimeout("tcp", addr, 3*time.Second)
		if err != nil {
			return nil, err
		}
		_ = conn.SetDeadline(time.Now().Add(5 * time.Second))
		self := chat.Identity{ID: id, Nick: "fuzz", Presence: chat.PresenceOnline}
		if err := chatwire.WriteFrame(conn, chatwire.HelloFrame(self, "box", 0, srv.ID())); err != nil {
			conn.Close()
			return nil, err
		}
		for {
			frame, err := chatwire.ReadFrame(conn)
			if err != nil {
				conn.Close()
				return nil, err
			}
			if frame.Type == chatwire.FrameWelcome {
				return conn, nil
			}
		}
	}
	// the receiving side, so that relays have somewhere to go
	receiver, err := enrol(other)
	if err != nil {
		tb.Fatal(err)
	}
	tb.Cleanup(func() { receiver.Close() })
	go func() {
		for {
			_ = receiver.SetDeadline(time.Now().Add(time.Hour))
			if _, err := chatwire.ReadFrame(receiver); err != nil {
				return
			}
		}
	}()

	sender := chat.PeerID(strings.Repeat("5e", 16))
	probe := chat.PeerID(strings.Repeat("c0", 16))
	return func(tb testing.TB, data []byte) {
		conn, err := enrol(sender)
		if err != nil {
			tb.Fatalf("enrolling before the input: %v", err)
		}
		_, _ = conn.Write(data)
		// read what comes back for a moment, so the server is not held on a
		// full socket, then leave
		_ = conn.SetReadDeadline(time.Now().Add(5 * time.Millisecond))
		buffer := make([]byte, 64<<10)
		for {
			if _, err := conn.Read(buffer); err != nil {
				break
			}
		}
		conn.Close()
		check, err := enrol(probe)
		if err != nil {
			tb.Fatalf("after %q the server no longer enrols: %v", data, err)
		}
		check.Close()
	}
}

// TestRubbishAfterTheHello runs FuzzServerSession's check over inputs
// made by flipping bytes of whole frames, without the fuzzer.
func TestRubbishAfterTheHello(t *testing.T) {
	session := sessionHarness(t)
	frames := wire(chatwire.Frame{Type: chatwire.FrameJoin, Room: "general"},
		chatwire.Frame{Type: chatwire.FrameMsg, ID: "m1", Conv: chat.RoomConv("general"), Body: "hi"},
		chatwire.Frame{Type: chatwire.FrameTyping, Conv: chat.RoomConv("general"), Typing: true})
	state := uint64(1)
	for i := 0; i < 60; i++ {
		data := append([]byte(nil), frames...)
		for j := 0; j < 1+i%5; j++ {
			state = state*6364136223846793005 + 1442695040888963407
			data[int(state>>33)%len(data)] = byte(state >> 13)
		}
		session(t, data)
	}
}
