package chatui

import (
	"strings"
	"testing"

	"goframework.io/desktop-ui/style"

	"github.com/codemodify/comms-chat-lan/chat"
)

// A server refused for its key puts a warning strip across the window,
// whose dialog shows both keys; Settings › About shows this machine's
// key.
func TestAChangedServerKeyPutsUpAWarningStrip(t *testing.T) {
	a, w, _ := openWindow(t, style.DarkLook())
	s := sessionOf(t, w)
	if s.keyBar.Visible() {
		t.Fatal("the warning strip is up with no key change")
	}
	s.mu.Lock()
	own := s.ownKey
	s.mu.Unlock()
	if len(own) != 79 {
		t.Fatalf("this machine's key, from Status: %q", own)
	}
	if text := chat.FingerprintsText(own, "", nil); !strings.Contains(text, own) || !strings.Contains(text, "no server met yet") {
		t.Fatalf("Fingerprints says %q", text)
	}

	change := &chat.KeyChange{Server: strings.Repeat("ab", 16), Address: "127.0.0.1:47772",
		Pinned: strings.Repeat("1111 ", 15) + "1111", Presented: strings.Repeat("2222 ", 15) + "2222"}
	s.mu.Lock()
	s.keyChange = change
	s.mu.Unlock()
	s.drawKeyBar()
	s.drawStatus()
	a.PumpOnce()
	if !s.keyBar.Visible() || !strings.Contains(s.keyText.Text, "the server's key changed") {
		t.Fatalf("the strip: visible %v, %q", s.keyBar.Visible(), s.keyText.Text)
	}
	body := chat.KeyChangeText(*change)
	for _, needed := range []string{change.Pinned, change.Presented, "127.0.0.1:47772", "Accept it only if they are the same"} {
		if !strings.Contains(body, needed) {
			t.Errorf("the dialog lacks %q", needed)
		}
	}
	// with Security gone, the strip's Compare and Me's are the ways to it
	s.showSettings(tabMe)
	a.PumpOnce()
	if s.settings == nil || s.settings.Selected() != tabMe {
		t.Fatal("Settings did not open at Me")
	}
	s.closeOverlay(nil)
	if s.problemBar.Visible() {
		t.Fatalf("the problem strip is up beside the key strip: %q", s.problemText.Text)
	}

	s.mu.Lock()
	s.keyChange = nil
	s.mu.Unlock()
	s.drawKeyBar()
	a.PumpOnce()
	if s.keyBar.Visible() {
		t.Fatal("the strip stayed up after the change went")
	}
}
