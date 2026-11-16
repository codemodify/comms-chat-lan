package chatclientd

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/codemodify/comms-chat-lan/chat"
)

// The server is typed (TCP only, no discovery: the owner, 2026-11-16):
// none set, clientd dials nothing and says so; a typed one is checked,
// kept in the profile, dialled at once and answered with what came of
// it; another server typed by hand is the person's choice, not one in
// their server's place.
func TestTheServerIsTypedKeptAndChanged(t *testing.T) {
	home := tempHome(t)
	first, addrA, _ := runServerOn(t, filepath.Join(home, "a"), 0)
	second, addrB, _ := runServerOn(t, filepath.Join(home, "b"), 0)
	dir := filepath.Join(home, "alice")
	alice := startClient(t, "", dir, "alice")

	waitUntil(t, "the note that no server is set", func() bool {
		st, err := alice.cli.Status()
		return err == nil && st.ServerSet == "" && st.Note == chat.NoServerNote && !st.Connected
	})

	if _, err := alice.cli.SetServer("http://kestrel/"); err == nil {
		t.Fatal("a URL was taken as a server address")
	}
	r, err := alice.cli.SetServer("127.0.0.1:1")
	if err != nil || r.Connected || !strings.Contains(r.Problem, "can't reach 127.0.0.1:1") {
		t.Fatalf("an address nobody answers: %+v %v", r, err)
	}

	r, err = alice.cli.SetServer(addrA)
	if err != nil || !r.Connected || r.Server != addrA {
		t.Fatalf("the first server: %+v %v", r, err)
	}
	st, _ := alice.cli.Status()
	if st.ServerSet != addrA || st.ServerFrom != "settings" || st.ServerID != string(first.ID()) || st.Note != "" {
		t.Fatalf("the status after: %+v", st)
	}
	if got := loadServer(dir); got != addrA {
		t.Fatalf("kept %q, want %q", got, addrA)
	}

	r, err = alice.cli.SetServer(addrB)
	if err != nil || !r.Connected || r.KeyChange {
		t.Fatalf("another server, typed: %+v %v", r, err)
	}
	if alice.KeyChange() != nil {
		t.Fatalf("a server typed by hand was held: %+v", alice.KeyChange())
	}
	if st, _ := alice.cli.Status(); st.ServerID != string(second.ID()) {
		t.Fatalf("enrolled with %s, want the second server", st.ServerID)
	}
	if r, err := alice.cli.SetServer(addrB); err != nil || !r.Connected {
		t.Fatalf("the same server again: %+v %v", r, err)
	}

	// the next start dials the profile's, unless --server says otherwise
	store, err := chat.NewStore(dir)
	if err != nil {
		t.Fatal(err)
	}
	if addr, from := New(store).ServerFrom(); addr != addrB || from != "settings" {
		t.Fatalf("the next start: %s from %q", addr, from)
	}
	d := New(store)
	d.Addr = "kestrel"
	if addr, from := d.ServerFrom(); addr != "kestrel:47772" || from != "--server" {
		t.Fatalf("--server: %s from %q", addr, from)
	}
}
