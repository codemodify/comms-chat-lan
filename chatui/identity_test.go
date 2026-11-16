package chatui

import (
	"strings"
	"testing"

	"github.com/codemodify/comms-chat-lan/chat"
	"goframework.io/desktop-ui/style"
)

// Who you are is the title bar's line and the window's title; nothing
// big and button-like sits above the conversations (the identity strip
// went on 2026-11-14, the owner), and the caption has no window-menu
// button.
func TestTheWindowSaysWhoYouAre(t *testing.T) {
	a, w, cli := openWindow(t, style.DarkLook())
	id, err := cli.Identity()
	if err != nil {
		t.Fatal(err)
	}
	s := sessionOf(t, w)
	if !strings.HasPrefix(s.joinedText, id.Nick) {
		t.Errorf("the title bar says %q, the daemon says %q", s.joinedText, id.Nick)
	}
	if title := w.Title(); !strings.Contains(title, id.Nick) {
		t.Errorf("window title %q does not name %q", title, id.Nick)
	}
	// The conversation list is the first thing in its column.
	left := s.rows.Parent()
	if s.list.Parent() != s.rows || left == nil || len(left.Children()) == 0 || left.Children()[0] != s.rows {
		t.Error("something sits above the conversation list")
	}
	if !a.Appearance().HideWindowMenu {
		t.Error("the caption keeps its window-menu button")
	}
}

func TestWhereToIsShortAndNeverEmpty(t *testing.T) {
	cases := []chat.DaemonStatus{
		{},
		{Server: "abox:47772"},
		{Server: "abox:47772", Connected: true},
		{Connected: true},
	}
	for _, st := range cases {
		for _, up := range []bool{true, false} {
			got := chat.WhereTo(st, up)
			if got == "" {
				t.Fatalf("%#v up=%v: no answer at all", st, up)
			}
			// It sits in the title bar, which a narrow window cuts short.
			if len([]rune(got)) > 32 {
				t.Errorf("%q is too long for the title bar", got)
			}
		}
	}
}
