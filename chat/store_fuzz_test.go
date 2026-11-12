package chat

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// historySeeds are history files as they are and as crashes, disks and
// other programs leave them.
var historySeeds = []string{
	"",
	`{"k":"m","m":{"id":"a","conv":"room:general","from":"p","body":"hi","sent":"2026-11-12T10:00:00Z","seq":1}}` + "\n",
	`{"k":"m","m":{"id":"a","conv":"room:general","from":"p","body":"hi","sent":"2026-11-12T10:00:00Z","seq":1}}` + "\n" + `{"k":"m","m":{"id":"b","conv":"ro`,
	`{"k":"s","id":"a","s":"delivered"}` + "\n" + `{"k":"q","id":"a","q":7,"s":"delivered"}` + "\n" + `{"k":"r"}` + "\n",
	`{"k":"m","m":null}` + "\n" + `{"k":"m","m":{"id":""}}` + "\n" + "\x00\x00\x00\n",
	`{"k":"m","m":{"id":"x","conv":"peer:beef","mine":true,"s":"sending","seq":18446744073709551615}}` + "\n",
	"not json\r\n\n\n{}\n[]\n\"m\"\n",
}

// FuzzHistoryLoader: a history file of any bytes never stops the store
// from opening, and a message appended after them is there, once, when the
// store opens again (a torn or damaged end costs only itself).
func FuzzHistoryLoader(f *testing.F) {
	for _, seed := range historySeeds {
		f.Add([]byte(seed))
	}
	f.Fuzz(func(t *testing.T, data []byte) {
		dir := t.TempDir()
		conv := RoomConv("general")
		history := filepath.Join(dir, "history")
		if err := os.MkdirAll(history, 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(history, "room_general.ndjson"), data, 0o600); err != nil {
			t.Fatal(err)
		}
		s, err := NewStore(dir)
		if s == nil {
			t.Fatalf("no store: %v", err)
		}
		_ = s.Conversations()
		_ = s.Messages(conv, 0)
		const id = MessageID("appended-after-the-fuzz")
		if _, err := s.Append(Message{ID: id, Conv: conv, Body: "after", Sent: time.Now(), Seq: 1}); err != nil {
			t.Fatal(err)
		}
		again, _ := NewStore(dir)
		if again == nil {
			t.Fatal("no store the second time")
		}
		n := 0
		for _, m := range again.Messages(conv, 0) {
			if m.ID == id {
				n++
			}
		}
		if n != 1 {
			t.Fatalf("the message appended after %q is there %d times", data, n)
		}
	})
}

// FuzzRosterAndPrefs: a roster or preferences file of any bytes never
// hides the history, and one that does not read is set aside, not lost.
func FuzzRosterAndPrefs(f *testing.F) {
	f.Add([]byte(`[{"id":"beef","nick":"sam","color":"#2f6fd0","blocked":true}]`), []byte(`{"enabled":true,"directOnly":true}`))
	f.Add([]byte(`[{"id":1}]`), []byte(`{"enabled":"yes"}`))
	f.Add([]byte("\x00"), []byte(""))
	f.Fuzz(func(t *testing.T, roster, prefs []byte) {
		dir := t.TempDir()
		conv := RoomConv("general")
		first, err := NewStore(dir)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := first.Append(Message{ID: "kept", Conv: conv, Body: "kept", Sent: time.Now(), Seq: 1}); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(first.rosterPath(), roster, 0o600); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(first.prefsPath(), prefs, 0o600); err != nil {
			t.Fatal(err)
		}
		s, err := NewStore(dir)
		if s == nil {
			t.Fatalf("no store: %v", err)
		}
		if msgs := s.Messages(conv, 0); len(msgs) != 1 || msgs[0].ID != "kept" {
			t.Fatalf("roster %q, prefs %q: the history is %v (%v)", roster, prefs, msgs, err)
		}
		for _, name := range []string{"roster.json", "prefs.json"} {
			if err != nil && strings.Contains(err.Error(), name) {
				if _, statErr := os.Stat(filepath.Join(dir, name+".damaged")); statErr != nil {
					t.Fatalf("%s did not read (%v) and was not set aside: %v", name, err, statErr)
				}
			}
		}
	})
}

// A line longer than any message (a run of zeros a crash left, say) is
// skipped like a line that does not read: the lines after it, and the
// history files after it, still load.
func TestAHugeHistoryLineCostsOnlyItself(t *testing.T) {
	dir := t.TempDir()
	history := filepath.Join(dir, "history")
	if err := os.MkdirAll(history, 0o700); err != nil {
		t.Fatal(err)
	}
	line := func(id, conv string) string {
		return fmt.Sprintf(`{"k":"m","m":{"id":%q,"conv":%q,"body":"x","sent":"2026-11-12T10:00:00Z","seq":1}}`+"\n", id, conv)
	}
	huge := line("before", "room:a") + string(bytes.Repeat([]byte{0}, maxLogLine+10)) + "\n" + line("after", "room:a")
	if err := os.WriteFile(filepath.Join(history, "room_a.ndjson"), []byte(huge), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(history, "room_b.ndjson"), []byte(line("other", "room:b")), 0o600); err != nil {
		t.Fatal(err)
	}
	s, err := NewStore(dir)
	if err != nil {
		t.Fatal(err)
	}
	if msgs := s.Messages(RoomConv("a"), 0); len(msgs) != 2 {
		t.Errorf("room a: %v", msgs)
	}
	if msgs := s.Messages(RoomConv("b"), 0); len(msgs) != 1 {
		t.Errorf("room b: %v", msgs)
	}
}
