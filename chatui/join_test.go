package chatui

import (
	"testing"

	"github.com/codemodify/comms-chat-lan/chat"
	"goframework.io/desktop-ui/platform"
	"goframework.io/desktop-ui/style"
)

// Ctrl+N, a name, Return: the channel is made and opened.
func TestReturnInTheNewChannelDialogJoins(t *testing.T) {
	a, w, cli := openWindow(t, style.DarkLook())
	s := sessionOf(t, w)
	w.Inject(platform.Event{Kind: platform.EventKeyDown, Key: platform.KeyN, Mods: platform.ModCtrl})
	w.Inject(platform.Event{Kind: platform.EventKeyUp, Key: platform.KeyN, Mods: platform.ModCtrl})
	a.PumpOnce()
	for _, r := range "lobby" {
		w.Inject(platform.Event{Kind: platform.EventText, Rune: r})
	}
	w.Inject(platform.Event{Kind: platform.EventKeyDown, Key: platform.KeyReturn})
	w.Inject(platform.Event{Kind: platform.EventKeyUp, Key: platform.KeyReturn})
	a.PumpOnce()
	s.DrainDaemonEvents()
	rooms, _ := cli.Rooms()
	t.Logf("rooms %v overlay %v current %v", rooms, w.Overlay() != nil, s.currentConv())
	found := false
	for _, r := range rooms {
		found = found || r.ID == chat.RoomConv("lobby")
	}
	if !found {
		t.Fatal("Return did not join")
	}
}
