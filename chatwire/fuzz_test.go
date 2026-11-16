package chatwire

import (
	"bytes"
	"encoding/binary"
	"strings"
	"testing"

	"github.com/codemodify/comms-chat-lan/chat"
)

// frameBytes is f as it goes on the wire.
func frameBytes(f Frame) []byte {
	var out bytes.Buffer
	if err := WriteFrame(&out, f); err != nil {
		panic(err)
	}
	return out.Bytes()
}

// FuzzReadFrame: any bytes from the network are a frame, an error, or the
// end; never a panic, never more than MaxFrame held. A frame read writes
// and reads back as itself, and every check the daemons make of one
// (hello, welcome, a message, the roster entry it implies) takes it.
func FuzzReadFrame(f *testing.F) {
	id := chat.PeerID(strings.Repeat("ab", 16))
	f.Add(frameBytes(HelloFrame(chat.Identity{ID: id, Nick: "sam", Rooms: []string{"General"}}, "box", 7, ServerID(strings.Repeat("cd", 16)))))
	f.Add(frameBytes(MsgFrame(chat.Message{ID: "m1", Conv: chat.RoomConv("general"), From: id, Body: "hi"})))
	f.Add(frameBytes(ErrorFrame(400, "no")))
	f.Add(frameBytes(Frame{Type: FrameWelcome, Version: ProtocolVersion, Server: ServerID(strings.Repeat("0", 32))}))
	f.Add([]byte{0, 0, 0, 0})
	f.Add([]byte{0xff, 0xff, 0xff, 0xff, '{'})
	f.Add([]byte{0, 0, 0, 2, '{', '}'})
	f.Add([]byte{0, 0, 0, 5, '[', '1', ']', ' ', ' '})
	f.Fuzz(func(t *testing.T, data []byte) {
		if len(data) >= 4 && binary.BigEndian.Uint32(data) > MaxFrame {
			if _, err := ReadFrame(bytes.NewReader(data)); err == nil {
				t.Fatal("a frame over MaxFrame was read")
			}
			return
		}
		frame, err := ReadFrame(bytes.NewReader(data))
		if err != nil {
			return
		}
		_ = ValidHello(frame)
		_ = ValidWelcome(frame)
		if ValidHello(frame) == nil {
			p := PeerFromHello(frame, "127.0.0.1:1")
			if len([]rune(p.Nick)) > 32 || p.Addr != "127.0.0.1:1" {
				t.Fatalf("the roster entry %+v", p)
			}
		}
		if m, ok := MessageFromFrame(frame, id); ok && m.From != id {
			t.Fatalf("a message from %s, not the connection's %s", m.From, id)
		}
		var again bytes.Buffer
		if err := WriteFrame(&again, frame); err != nil {
			return // more than MaxFrame once written again (escapes): refused, not sent
		}
		back, err := ReadFrame(&again)
		if err != nil {
			t.Fatalf("a frame read does not read back: %v", err)
		}
		if !bytes.Equal(frameBytes(back), frameBytes(frame)) {
			t.Fatalf("read back as another frame:\n%+v\n%+v", frame, back)
		}
	})
}
