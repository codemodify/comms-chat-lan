package chat

import (
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"

	userx "goframework.io/xtend-user"
)

func TestTheNicknameWordsAreClean(t *testing.T) {
	word := regexp.MustCompile(`^[a-z]+$`)
	for name, list := range map[string][]string{"adjectives": nickAdjectives, "nouns": nickNouns} {
		if len(list) < 64 {
			t.Errorf("%s: %d words, want at least 64", name, len(list))
		}
		seen := map[string]bool{}
		for _, w := range list {
			if !word.MatchString(w) {
				t.Errorf("%s: %q is not lower case ASCII letters", name, w)
			}
			if seen[w] {
				t.Errorf("%s: %q twice", name, w)
			}
			seen[w] = true
		}
	}
	nick := regexp.MustCompile(`^[a-z]+-[a-z]+$`)
	for range 200 {
		if n := RandomNick(); !nick.MatchString(n) || len(n) > 32 {
			t.Fatalf("RandomNick() = %q", n)
		}
	}
}

func readIdentityFile(t *testing.T, dir string) Identity {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(dir, "identity.json"))
	if err != nil {
		t.Fatal(err)
	}
	var id Identity
	if err := json.Unmarshal(b, &id); err != nil {
		t.Fatal(err)
	}
	return id
}

func TestANewIdentityGetsARandomNicknameAndKeepsIt(t *testing.T) {
	t.Setenv(EnvNick, "")
	dir := t.TempDir()
	s, err := NewStore(dir)
	if err != nil {
		t.Fatal(err)
	}
	first := s.Self().Nick
	if !regexp.MustCompile(`^[a-z]+-[a-z]+$`).MatchString(first) {
		t.Fatalf("a new identity's nickname is %q", first)
	}
	if got := readIdentityFile(t, dir).Nick; got != first {
		t.Fatalf("identity.json keeps %q, the store says %q", got, first)
	}
	again, err := NewStore(dir)
	if err != nil {
		t.Fatal(err)
	}
	if got := again.Self().Nick; got != first {
		t.Fatalf("the second start picked again: %q, was %q", got, first)
	}
}

func TestAnOldIdentityKeepsItsNickname(t *testing.T) {
	t.Setenv(EnvNick, "")
	dir := t.TempDir()
	old := `{"id":"00112233445566778899aabbccddeeff","nick":"sam@box","color":"#2f6fd0"}`
	if err := os.WriteFile(filepath.Join(dir, "identity.json"), []byte(old), 0o600); err != nil {
		t.Fatal(err)
	}
	s, err := NewStore(dir)
	if err != nil {
		t.Fatal(err)
	}
	if got := s.Self().Nick; got != "sam@box" {
		t.Fatalf("an identity made before the random names became %q", got)
	}
}

func TestTheRunsNicknameIsNeverWritten(t *testing.T) {
	dir := t.TempDir()
	t.Setenv(EnvNick, "")
	s, err := NewStore(dir)
	if err != nil {
		t.Fatal(err)
	}
	kept := s.Self().Nick

	t.Setenv(EnvNick, "ana")
	s, err = NewStore(dir)
	if err != nil {
		t.Fatal(err)
	}
	if got := s.Self().Nick; got != "ana" {
		t.Fatalf("--nick ana gives %q", got)
	}
	// Another change (a colour, a room joined) saves the identity: the
	// file keeps the nickname it had.
	id := s.Self()
	id.Color = "#c0392b"
	if _, err := s.SetSelf(id); err != nil {
		t.Fatal(err)
	}
	if got := readIdentityFile(t, dir); got.Nick != kept || got.Color != "#c0392b" {
		t.Fatalf("identity.json has %q %s, want %q #c0392b", got.Nick, got.Color, kept)
	}
	if got := s.Self().Nick; got != "ana" {
		t.Fatalf("the run's nickname became %q", got)
	}
	// A nickname set in Settings while --nick is in force is kept.
	id = s.Self()
	id.Nick = "jolly-teapot"
	if _, err := s.SetSelf(id); err != nil {
		t.Fatal(err)
	}
	if got := readIdentityFile(t, dir).Nick; got != "jolly-teapot" {
		t.Fatalf("the nickname set in Settings was not kept: %q", got)
	}
	id = s.Self()
	id.Color = "#2f6fd0"
	if _, err := s.SetSelf(id); err != nil {
		t.Fatal(err)
	}
	if got := readIdentityFile(t, dir).Nick; got != "jolly-teapot" {
		t.Fatalf("after Settings' nickname, a later save wrote %q", got)
	}
}

func TestJoinedAsIsTheNicknameAtTheServersAddress(t *testing.T) {
	up := DaemonStatus{Server: "jolly-lantern (192.168.1.20:47770)", ServerIP: "192.168.1.20", Connected: true}
	if got := JoinedAs("wobbly-otter", up, true); got != "wobbly-otter @ 192.168.1.20" {
		t.Fatalf("connected: %q", got)
	}
	if got := JoinedAs("wobbly-otter", DaemonStatus{}, true); got != "wobbly-otter · looking for a server…" {
		t.Fatalf("no server: %q", got)
	}
	if got := JoinedAs("wobbly-otter", up, false); got != "wobbly-otter · clientd is not answering" {
		t.Fatalf("clientd down: %q", got)
	}
}

// The nickname the old code made by itself, <login>@<host>, is replaced by
// a random one at the next start; one the person typed is kept.
func TestTheOldAutomaticNicknameIsReplaced(t *testing.T) {
	t.Setenv(EnvNick, "")
	host, err := os.Hostname()
	if err != nil || host == "" {
		t.Skip("no host name")
	}
	u, err := userx.Current()
	if err != nil {
		t.Skip("no login name")
	}
	login := u.Name[strings.LastIndex(u.Name, "\\")+1:]
	old := login + "@" + strings.TrimSuffix(host, ".local")
	for nick, replaced := range map[string]bool{old: true, "someone": true, "sam@box": false, login: false, "Sam the builder": false} {
		dir := t.TempDir()
		raw := `{"id":"00112233445566778899aabbccddeeff","nick":` + strconv.Quote(nick) + `,"color":"#2f6fd0"}`
		if err := os.WriteFile(filepath.Join(dir, "identity.json"), []byte(raw), 0o600); err != nil {
			t.Fatal(err)
		}
		s, err := NewStore(dir)
		if err != nil {
			t.Fatal(err)
		}
		got := s.Self().Nick
		if replaced && (got == nick || !regexp.MustCompile(`^[a-z]+-[a-z]+$`).MatchString(got) || readIdentityFile(t, dir).Nick != got) {
			t.Errorf("%q: became %q (kept %q)", nick, got, readIdentityFile(t, dir).Nick)
		}
		if !replaced && got != nick {
			t.Errorf("a nickname the person chose, %q, became %q", nick, got)
		}
	}
}

func TestTitleIsNickAtServerSlashWhere(t *testing.T) {
	up := DaemonStatus{ServerIP: "192.168.1.20", ServerAddr: "192.168.1.20:47772", Connected: true}
	for where, want := range map[string]string{
		"lobby": "wobbly-otter@192.168.1.20:47772/lobby",
		"bob":   "wobbly-otter@192.168.1.20:47772/bob",
		"":      "wobbly-otter@192.168.1.20:47772",
	} {
		if got := Title("wobbly-otter", up, true, where); got != want {
			t.Errorf("%q: %q, want %q", where, got, want)
		}
	}
	if got := Title("wobbly-otter", DaemonStatus{Server: "x:1"}, true, "lobby"); got != "wobbly-otter · offline — cached" {
		t.Errorf("offline: %q", got)
	}
}
