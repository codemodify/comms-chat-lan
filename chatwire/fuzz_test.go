package chatwire

import (
	"bytes"
	"encoding/binary"
	"net"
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

// FuzzParseBeacon: any datagram on the group is an announcement or
// nothing; one taken is valid, points at the packet's source alone, and
// goes out and back as itself.
func FuzzParseBeacon(f *testing.F) {
	good, err := encodeBeacon(Announcement{Version: ProtocolVersion, ID: ServerID(strings.Repeat("a1", 16)), Port: 47772, Name: "the office", Host: "box", Key: strings.Repeat("0f", 32)})
	if err != nil {
		f.Fatal(err)
	}
	f.Add(good)
	f.Add([]byte(BeaconMagic + `{"v":2,"id":"` + strings.Repeat("f", 32) + `","port":1,"bye":true}`))
	f.Add([]byte(BeaconMagic + `{"v":2,"id":"zz","port":0}`))
	f.Add([]byte(BeaconMagic + `{"v":2,"id":"` + strings.Repeat("f", 32) + `","port":47772,"addr":"192.0.2.66:1"}`))
	f.Add([]byte("CHATLAN/1 {}"))
	f.Add([]byte(BeaconMagic))
	source := &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1), Port: 47771}
	f.Fuzz(func(t *testing.T, packet []byte) {
		a, ok := parseBeacon(packet, source)
		if !ok {
			return
		}
		if !a.valid() || len([]rune(a.Name)) > 48 || len([]rune(a.Host)) > 48 {
			t.Fatalf("taken: %+v", a)
		}
		if a.Addr != net.JoinHostPort("127.0.0.1", itoa(a.Port)) {
			t.Fatalf("the address %q is not the packet's source", a.Addr)
		}
		out, err := encodeBeacon(Announcement{Version: a.Version, ID: a.ID, Port: a.Port, Name: a.Name, Host: a.Host, Key: a.Key, Bye: a.Bye})
		if err != nil {
			return // a cleaned announcement too long to send again is refused, not sent
		}
		back, ok := parseBeacon(out, source)
		if !ok || back.ID != a.ID || back.Port != a.Port || back.Name != a.Name || back.Host != a.Host || back.Bye != a.Bye {
			t.Fatalf("out and back: %+v, %+v", a, back)
		}
	})
}

func itoa(n int) string {
	var b [20]byte
	i := len(b)
	for {
		i--
		b[i] = byte('0' + n%10)
		n /= 10
		if n == 0 {
			return string(b[i:])
		}
	}
}
