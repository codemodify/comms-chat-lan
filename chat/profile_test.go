package chat

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	disk "goframework.io/vfs-source-disk"
)

func write(t *testing.T, path, body string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
}

func read(t *testing.T, path string) string {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

// The layout before profiles moves into default/, renamed not copied,
// everything kept; again it does nothing; a profile of its own stays.
func TestTheOldLayoutMovesIntoDefault(t *testing.T) {
	root := t.TempDir()
	write(t, filepath.Join(root, "identity.json"), `{"id":"x"}`)
	write(t, filepath.Join(root, "roster.json"), "[]")
	write(t, filepath.Join(root, "history", "room_general.ndjson"), "line\n")
	write(t, filepath.Join(root, "key.pem"), "key")
	write(t, filepath.Join(root, "work", "identity.json"), `{"id":"w"}`) // a profile already

	if err := MigrateProfiles(root); err != nil {
		t.Fatal(err)
	}
	for name, want := range map[string]string{
		"default/identity.json": `{"id":"x"}`, "default/roster.json": "[]",
		"default/history/room_general.ndjson": "line\n", "default/key.pem": "key",
		"work/identity.json": `{"id":"w"}`,
	} {
		if got := read(t, filepath.Join(root, name)); got != want {
			t.Errorf("%s: %q, want %q", name, got, want)
		}
	}
	entries, _ := os.ReadDir(root)
	var names []string
	for _, e := range entries {
		names = append(names, e.Name())
	}
	if strings.Join(names, ",") != "default,work" {
		t.Fatalf("left at the top: %v", names)
	}
	// Again: nothing changes.
	if err := MigrateProfiles(root); err != nil {
		t.Fatal(err)
	}
	if read(t, filepath.Join(root, "default", "identity.json")) != `{"id":"x"}` {
		t.Fatal("a second run changed default/")
	}
	// A root with nothing in it, or none at all, is no work.
	if err := MigrateProfiles(t.TempDir()); err != nil {
		t.Fatal(err)
	}
	if err := MigrateProfiles(filepath.Join(t.TempDir(), "absent")); err != nil {
		t.Fatal(err)
	}
}

// A move cut short (some entries already in .default-migrating) is
// finished at the next start, nothing lost.
func TestACutShortMoveIsFinished(t *testing.T) {
	root := t.TempDir()
	write(t, filepath.Join(root, migrating, "identity.json"), `{"id":"x"}`)
	write(t, filepath.Join(root, "roster.json"), "[]")
	if err := MigrateProfiles(root); err != nil {
		t.Fatal(err)
	}
	if read(t, filepath.Join(root, "default", "identity.json")) != `{"id":"x"}` || read(t, filepath.Join(root, "default", "roster.json")) != "[]" {
		t.Fatal("the cut-short move was not finished")
	}
	if _, err := os.Stat(filepath.Join(root, migrating)); !os.IsNotExist(err) {
		t.Fatal(".default-migrating is still there")
	}
}

// A profile has its own folder, socket and ports, the socket in the
// app's own runtime folder (bob's in a folder of his in it); default
// keeps the old ports; COMMS_CHAT_LAN_HOME names a profile's folder directly.
func TestAProfileHasItsOwnPlaces(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("XDG_RUNTIME_DIR", filepath.Join(home, "run"))
	t.Setenv(EnvHome, "")
	t.Setenv(EnvSock, "")
	t.Setenv(EnvProfile, "")
	if Profile() != DefaultProfile || filepath.Base(DataDir()) != DefaultProfile {
		t.Fatalf("default: %q %s", Profile(), DataDir())
	}
	defSock := DefaultSocket()
	// the runtime folder, or the short one it takes where the socket's
	// path would not fit (disk.SocketFolder, R411: a deep TMPDIR)
	sockets := func(folder string) string {
		short, err := disk.SocketFolder(folder, len("comms-chat-lan-clientd.sock"))
		if err != nil {
			t.Fatal(err)
		}
		return short
	}
	if defSock != filepath.Join(sockets(filepath.Join(home, "run", "comms-chat-lan")), "comms-chat-lan-clientd.sock") {
		t.Fatalf("default socket %s", defSock)
	}
	if ws, page := WebPorts(DefaultProfile); ws != 47774 || page != 47775 {
		t.Fatalf("default ports %d %d", ws, page)
	}
	if err := SetProfile("Bad Name"); err == nil {
		t.Fatal("a bad profile name was taken")
	}
	if err := SetProfile("bob"); err != nil {
		t.Fatal(err)
	}
	if DataDir() != filepath.Join(DataRoot(), "bob") {
		t.Fatalf("bob's data %s", DataDir())
	}
	if s := DefaultSocket(); s == defSock || filepath.Dir(s) != sockets(filepath.Join(home, "run", "comms-chat-lan", "bob")) {
		t.Fatalf("bob's socket %s", s)
	}
	ws, page := WebPorts("bob")
	if ws == 47774 || page != ws+1 || ws < 49152 {
		t.Fatalf("bob's ports %d %d", ws, page)
	}
	t.Setenv(EnvHome, filepath.Join(home, "elsewhere"))
	if DataDir() != filepath.Join(home, "elsewhere") {
		t.Fatalf("COMMS_CHAT_LAN_HOME: %s", DataDir())
	}
}

// #default once: a new identity is in it; one that left it stays out.
func TestDefaultRoomOnce(t *testing.T) {
	t.Setenv(EnvNick, "")
	dir := t.TempDir()
	s, err := NewStore(dir)
	if err != nil {
		t.Fatal(err)
	}
	if joined, err := s.EnsureDefaultRoom(); err != nil || !joined || !hasString(s.Self().Rooms, DefaultRoom) {
		t.Fatalf("not put in #default: %v %v %v", joined, err, s.Self().Rooms)
	}
	if _, err := s.LeaveRoom(DefaultRoom); err != nil {
		t.Fatal(err)
	}
	again, _ := NewStore(dir)
	if joined, _ := again.EnsureDefaultRoom(); joined || hasString(again.Self().Rooms, DefaultRoom) {
		t.Fatal("leaving #default was not kept")
	}
}
