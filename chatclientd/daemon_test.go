package chatclientd

import (
	"context"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/codemodify/comms-chat-lan/chat"
	"github.com/codemodify/comms-chat-lan/chatapi"
	"github.com/codemodify/comms-chat-lan/chatclient"
	"github.com/codemodify/comms-chat-lan/chatserver"
	"github.com/codemodify/comms-chat-lan/chatwire"
	appclient "goframework.io/app-plugin/client"
	"goframework.io/app-spec/protocol"
)

func tempHome(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	t.Setenv(chat.EnvHome, dir)
	t.Setenv("HOME", filepath.Join(dir, "home"))
	t.Setenv(chat.EnvServer, "")
	return dir
}

// startServer is a whole server on a free port with no discovery.
func startServer(t *testing.T) (addr string, stop func()) {
	t.Helper()
	ctx, cancel := context.WithCancel(context.Background())
	addr, _, stopSrv, err := chatserver.StartInProcess(ctx, chatwire.NoDiscovery())
	if err != nil {
		cancel()
		t.Fatal(err)
	}
	return addr, func() {
		stopSrv()
		cancel()
	}
}

// client is one whole client daemon with a front end attached to it, the
// way the application actually runs: the daemon holds the cache and the
// link, and everything the test asks it is asked over the socket.
type client struct {
	*Daemon
	cli    *chatclient.Client
	dir    string
	socket string
	stop   func()
}

func startClient(t *testing.T, addr, dir, nick string) *client {
	t.Helper()
	store, err := chat.NewStore(dir)
	if err != nil {
		t.Fatal(err)
	}
	self := store.Self()
	if nick != "" {
		self.Nick = nick
		if _, err := store.SetSelf(self); err != nil {
			t.Fatal(err)
		}
	}
	d := New(store, chatwire.NoDiscovery())
	d.Addr = addr

	socket := filepath.Join(t.TempDir(), "clientd.sock")
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { done <- ListenAndServe(ctx, socket, d) }()

	cli, err := chatclient.DialWait(socket, 5*time.Second)
	if err != nil {
		cancel()
		t.Fatal(err)
	}
	c := &client{Daemon: d, cli: cli, dir: dir, socket: socket}
	// Stopping twice is ordinary here: a test stops the client to show
	// what happens next, and the cleanup stops it again.
	var once sync.Once
	c.stop = func() {
		once.Do(func() {
			_ = cli.Close()
			cancel()
			select {
			case <-done:
			case <-time.After(5 * time.Second):
				t.Error("the client daemon did not stop")
			}
		})
	}
	t.Cleanup(c.stop)
	if addr != "" {
		waitUntil(t, "the client to enrol", c.Connected)
	}
	return c
}

func waitUntil(t *testing.T, what string, ok func() bool) {
	t.Helper()
	deadline := time.Now().Add(10 * time.Second)
	for time.Now().Before(deadline) {
		if ok() {
			return
		}
		time.Sleep(5 * time.Millisecond)
	}
	t.Fatalf("timed out waiting for %s", what)
}

func bodiesIn(t *testing.T, c *client, conv chat.ConversationID) []string {
	t.Helper()
	msgs, err := c.cli.Messages(conv, 0)
	if err != nil {
		t.Fatal(err)
	}
	var out []string
	for _, m := range msgs {
		out = append(out, m.Body)
	}
	return out
}

func hasBody(t *testing.T, c *client, conv chat.ConversationID, body string) bool {
	t.Helper()
	for _, b := range bodiesIn(t, c, conv) {
		if b == body {
			return true
		}
	}
	return false
}

// Two people, one server, one message: the whole application end to end,
// through both front-end sockets.
func TestTwoClientsExchangeAMessageThroughTheServer(t *testing.T) {
	home := tempHome(t)
	addr, stopServer := startServer(t)
	defer stopServer()

	alice := startClient(t, addr, filepath.Join(home, "alice"), "alice")
	bob := startClient(t, addr, filepath.Join(home, "bob"), "bob")
	waitUntil(t, "alice to see bob", func() bool {
		_, ok := alice.Store.Peer(bob.Store.Self().ID)
		return ok
	})

	sent, err := alice.cli.Send(chat.DirectConv(bob.Store.Self().ID), "hello over the LAN")
	if err != nil {
		t.Fatal(err)
	}
	convForBob := chat.DirectConv(alice.Store.Self().ID)
	waitUntil(t, "bob to receive it", func() bool {
		return hasBody(t, bob, convForBob, "hello over the LAN")
	})

	// Alice's own copy goes to delivered when the server says where it
	// landed. Nothing optimistically assumes delivery.
	waitUntil(t, "the sequence to come back", func() bool {
		m, ok := alice.Store.Message(sent.ID)
		return ok && m.State == chat.StateDelivered && m.Seq > 0
	})
	if n, _ := bob.cli.MarkRead(convForBob); n != 1 {
		t.Fatalf("bob's unread count was %d, want 1", n)
	}
}

// TestAMessageComposedWhileTheServerIsDownIsSentLater is the case the
// cache exists for. The person types, the front end accepts it, and the
// daemon holds it until there is somewhere to send it.
func TestAMessageComposedWhileTheServerIsDownIsSentLater(t *testing.T) {
	home := tempHome(t)
	addr, stopServer := startServer(t)
	defer stopServer()

	alice := startClient(t, addr, filepath.Join(home, "alice"), "alice")
	bob := startClient(t, addr, filepath.Join(home, "bob"), "bob")
	bobID := bob.Store.Self().ID
	waitUntil(t, "alice to see bob", func() bool {
		_, ok := alice.Store.Peer(bobID)
		return ok
	})
	// Bob has to have been heard of before he can be written to, which he
	// now has been.
	stopServer()
	waitUntil(t, "alice to notice the server has gone", func() bool { return !alice.Connected() })

	m, err := alice.cli.Send(chat.DirectConv(bobID), "composed with nobody listening")
	if err != nil {
		t.Fatalf("a message could not even be composed offline: %v", err)
	}
	if got, _ := alice.Store.Message(m.ID); got.State != chat.StateQueued {
		t.Fatalf("state %q, want %q", got.State, chat.StateQueued)
	}
	// And it is readable: the front end shows what the person typed.
	if !hasBody(t, alice, chat.DirectConv(bobID), "composed with nobody listening") {
		t.Fatal("the message the person typed is not in their own conversation")
	}
}

// TestTheCacheIsReadableWhileTheServerIsUnreachable is the other half of
// it: history, the roster and the conversation list all still answer.
func TestTheCacheIsReadableWhileTheServerIsUnreachable(t *testing.T) {
	home := tempHome(t)
	addr, stopServer := startServer(t)
	defer stopServer()

	alice := startClient(t, addr, filepath.Join(home, "alice"), "alice")
	bob := startClient(t, addr, filepath.Join(home, "bob"), "bob")
	if _, err := alice.cli.JoinRoom("general"); err != nil {
		t.Fatal(err)
	}
	if _, err := bob.cli.JoinRoom("general"); err != nil {
		t.Fatal(err)
	}
	room := chat.RoomConv("general")
	if _, err := bob.cli.Send(room, "the build machine is back up"); err != nil {
		t.Fatal(err)
	}
	waitUntil(t, "alice to receive it", func() bool { return hasBody(t, alice, room, "the build machine is back up") })

	stopServer()
	waitUntil(t, "alice to notice", func() bool { return !alice.Connected() })

	if !hasBody(t, alice, room, "the build machine is back up") {
		t.Fatal("the conversation vanished when the server did")
	}
	if convs, err := alice.cli.Conversations(); err != nil || len(convs) == 0 {
		t.Fatalf("the conversation list is empty while offline: %v %v", convs, err)
	}
	st, err := alice.cli.Status()
	if err != nil {
		t.Fatal(err)
	}
	// And it says so, rather than letting the window imply otherwise.
	if st.Connected || st.ServerIP != "" {
		t.Fatalf("Status still claims the server is there (server IP %q)", st.ServerIP)
	}
}

// TestAClientCatchesUpOnWhatItMissed is the resume: the daemon is
// restarted over the same data directory, says where it got to, and is
// told the rest.
func TestAClientCatchesUpOnWhatItMissed(t *testing.T) {
	home := tempHome(t)
	addr, stopServer := startServer(t)
	defer stopServer()

	aliceDir := filepath.Join(home, "alice")
	alice := startClient(t, addr, aliceDir, "alice")
	bob := startClient(t, addr, filepath.Join(home, "bob"), "bob")
	aliceID := alice.Store.Self().ID
	waitUntil(t, "bob to see alice", func() bool {
		_, ok := bob.Store.Peer(aliceID)
		return ok
	})
	convWithBob := chat.DirectConv(bob.Store.Self().ID)
	if _, err := bob.cli.Send(chat.DirectConv(aliceID), "before you left"); err != nil {
		t.Fatal(err)
	}
	waitUntil(t, "alice to receive the first message", func() bool {
		return hasBody(t, alice, convWithBob, "before you left")
	})
	waitUntil(t, "alice's cursor to move", func() bool { return alice.Cursor() > 0 })

	// Alice's machine goes away entirely.
	alice.stop()

	if _, err := bob.cli.Send(chat.DirectConv(aliceID), "while you were out"); err != nil {
		t.Fatal(err)
	}
	waitUntil(t, "the server to have it", func() bool {
		return len(bob.Store.Messages(chat.DirectConv(aliceID), 0)) == 2
	})

	// And comes back, with the same identity and the same cursor on disk.
	again := startClient(t, addr, aliceDir, "alice")
	waitUntil(t, "the missed message to arrive", func() bool {
		return hasBody(t, again, convWithBob, "while you were out")
	})
	// What she already had is still there, and was not sent twice.
	got := bodiesIn(t, again, convWithBob)
	if len(got) != 2 || got[0] != "before you left" || got[1] != "while you were out" {
		t.Fatalf("the conversation after resuming is %v", got)
	}
}

// TestARoomsHistoryArrivesWhenYouJoinIt is the late joiner, through the
// whole stack: a person who joins a room today reads what was said in it
// yesterday, because the server kept it.
func TestARoomsHistoryArrivesWhenYouJoinIt(t *testing.T) {
	home := tempHome(t)
	addr, stopServer := startServer(t)
	defer stopServer()

	alice := startClient(t, addr, filepath.Join(home, "alice"), "alice")
	if _, err := alice.cli.JoinRoom("general"); err != nil {
		t.Fatal(err)
	}
	for _, line := range []string{"it was the switch", "not the machine"} {
		if _, err := alice.cli.Send(chat.RoomConv("general"), line); err != nil {
			t.Fatal(err)
		}
	}

	// Bob starts up afterwards and joins.
	bob := startClient(t, addr, filepath.Join(home, "bob"), "bob")
	if _, err := bob.cli.JoinRoom("General"); err != nil {
		t.Fatal(err)
	}
	room := chat.RoomConv("general")
	waitUntil(t, "the room history to arrive", func() bool {
		return hasBody(t, bob, room, "it was the switch") && hasBody(t, bob, room, "not the machine")
	})
	// In the server's order, not in the order the frames happened to
	// arrive in.
	got := bodiesIn(t, bob, room)
	if got[0] != "it was the switch" {
		t.Fatalf("the history arrived as %v", got)
	}
}

// A front end can do everything over the socket, with no server anywhere.
// This is also the sample and screenshot path, so it is the one that has
// to keep working when nothing else does.
func TestAFrontEndCanDoEverythingOverTheSocket(t *testing.T) {
	home := tempHome(t)
	c := startClient(t, "", filepath.Join(home, "alice"), "")
	cli := c.cli

	st, err := cli.Status()
	if err != nil {
		t.Fatal(err)
	}
	if st.Self.ID == "" || st.Connected || st.Version == "" || st.Clients != 1 {
		t.Fatalf("status is wrong for a daemon with no server: %#v", st)
	}

	id, err := cli.Identity()
	if err != nil {
		t.Fatal(err)
	}
	id.Nick = "sam"
	id.Color = "#c0392b"
	out, err := cli.SetIdentity(id)
	if err != nil {
		t.Fatal(err)
	}
	if out.Nick != "sam" || out.Color != "#c0392b" {
		t.Fatalf("identity did not stick: %#v", out)
	}
	// The peer id is the one thing that cannot change: changing it would
	// orphan every conversation on the server and on every other machine.
	if out.ID != id.ID {
		t.Fatalf("the peer id changed from %s to %s", id.ID, out.ID)
	}

	room, err := cli.JoinRoom("  General ")
	if err != nil {
		t.Fatal(err)
	}
	if room != "general" {
		t.Fatalf("room %q, want general", room)
	}
	if rooms, err := cli.Rooms(); err != nil || len(rooms) != 2 { // #default and general
		t.Fatalf("rooms %#v: %v", rooms, err)
	}

	conv := chat.RoomConv(room)
	m, err := cli.Send(conv, "anyone about?")
	if err != nil {
		t.Fatal(err)
	}
	msgs, err := cli.Messages(conv, 0)
	if err != nil || len(msgs) != 1 || msgs[0].ID != m.ID {
		t.Fatalf("messages %#v: %v", msgs, err)
	}
	view, err := cli.Conversation(conv)
	if err != nil {
		t.Fatal(err)
	}
	if view.Conv.Title != "#general" {
		t.Fatalf("conversation title %q", view.Conv.Title)
	}

	prefs, err := cli.NotifyPrefs()
	if err != nil {
		t.Fatal(err)
	}
	prefs.DirectOnly = true
	if prefs, err = cli.SetNotifyPrefs(prefs); err != nil || !prefs.DirectOnly {
		t.Fatalf("notify prefs %#v: %v", prefs, err)
	}
	if err := cli.LeaveRoom("general"); err != nil {
		t.Fatal(err)
	}
	if rooms, err := cli.Rooms(); err != nil || len(rooms) != 1 {
		t.Fatalf("rooms after leaving %#v: %v", rooms, err)
	}
}

func TestAnUnknownMethodIsAnErrorAndNotAHangUp(t *testing.T) {
	home := tempHome(t)
	c := startClient(t, "", filepath.Join(home, "alice"), "")

	// The typed client has no way to call a method that does not exist,
	// which is the point of it, so this calls by name.
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	connection, err := appclient.Connect(ctx, appclient.Options{Address: chatclient.Address(c.socket), Name: "test"})
	if err != nil {
		t.Fatal(err)
	}
	defer connection.Close()
	var out json.RawMessage
	if err := connection.Invoke(ctx, protocol.APIName[chatapi.Chat]()+".Nonsense", nil, &out); err == nil {
		t.Fatal("a method that does not exist answered")
	}
	// Nor does a call whose input is not the method's.
	if err := connection.Invoke(ctx, protocol.APIName[chatapi.Chat]()+".Send", "not an object", &out); err == nil {
		t.Fatal("Send took a string")
	}
	// The connection survives them: one bad call from one front end must
	// not take the socket down.
	var status chat.DaemonStatus
	if err := connection.Invoke(ctx, protocol.APIName[chatapi.Chat]()+".Status", nil, &status); err != nil || status.Self.ID == "" {
		t.Fatalf("the connection did not survive: %v %+v", err, status)
	}
}

func TestEveryFrontEndHearsAboutEveryChange(t *testing.T) {
	home := tempHome(t)
	c := startClient(t, "", filepath.Join(home, "alice"), "")

	// Two front ends at once, as when the GUI and the TUI are both open.
	a, err := chatclient.DialWait(c.socket, 3*time.Second)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = a.Close() }()
	b, err := chatclient.DialWait(c.socket, 3*time.Second)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = b.Close() }()

	var mu sync.Mutex
	seen := map[string]int{}
	watch := func(who string) func(chat.Event) {
		return func(ev chat.Event) {
			mu.Lock()
			seen[who+":"+ev.Kind]++
			mu.Unlock()
		}
	}
	a.OnEvent(watch("a"))
	b.OnEvent(watch("b"))

	if _, err := a.JoinRoom("general"); err != nil {
		t.Fatal(err)
	}
	if _, err := a.Send(chat.RoomConv("general"), "hello"); err != nil {
		t.Fatal(err)
	}
	waitUntil(t, "the second front end to hear the message", func() bool {
		mu.Lock()
		defer mu.Unlock()
		return seen["a:"+chat.EventMessage] > 0 && seen["b:"+chat.EventMessage] > 0
	})
}

func TestTheSocketIsOwnerOnly(t *testing.T) {
	home := tempHome(t)
	c := startClient(t, "", filepath.Join(home, "alice"), "")
	st, err := os.Stat(c.socket)
	if err != nil {
		t.Fatal(err)
	}
	// The socket is the only authorisation boundary the daemon has.
	if perm := st.Mode().Perm(); perm&0o077 != 0 {
		t.Fatalf("socket mode is %o; another local user can reach the history", perm)
	}
}

// TestNeitherDaemonLinksAUserInterface is the architectural rule of this
// family of applications, asserted rather than hoped for: the daemons own
// the state and the network and know nothing about a display. Breaking it
// is easy to do by accident — one import of a helper that happens to live
// in a UI package — and impossible to notice without this.
func TestNeitherDaemonLinksAUserInterface(t *testing.T) {
	if _, err := exec.LookPath("go"); err != nil {
		t.Skip("no go toolchain on PATH")
	}
	for _, pkg := range []string{
		"../cmd/comms-chat-lan-clientd",
		"../cmd/comms-chat-lan-server",
	} {
		out, err := exec.Command("go", "list", "-deps", pkg).CombinedOutput()
		if err != nil {
			t.Skipf("go list: %v: %s", err, out)
		}
		var offenders []string
		for _, line := range strings.Split(strings.TrimSpace(string(out)), "\n") {
			if isUIPackage(line) {
				offenders = append(offenders, line)
			}
		}
		if len(offenders) > 0 {
			t.Errorf("%s links %d user-interface packages:\n%s",
				pkg, len(offenders), strings.Join(offenders, "\n"))
		}
	}
}

func TestMentionsMatchesWholeWordsOnly(t *testing.T) {
	cases := []struct {
		body, nick string
		want       bool
	}{
		{"sam, are you there?", "sam", true},
		{"the same thing", "sam", false},
		{"SAM!", "sam", true},
		{"ping sam@box please", "sam@box", true},
		{"hello sam", "sam@box", true}, // the part before the @ is what people type
		{"nothing here", "sam", false},
		{"anything", "", false},
	}
	for _, c := range cases {
		if got := mentions(c.body, c.nick); got != c.want {
			t.Errorf("mentions(%q, %q) = %v, want %v", c.body, c.nick, got, c.want)
		}
	}
}

// A file, offered by one person and accepted by another, arrives
// byte-identical — through the server, which is now the only path there
// is between two clients.
func TestAFileIsOfferedAcceptedAndArrivesIntact(t *testing.T) {
	home := tempHome(t)
	downloads := filepath.Join(home, "downloads")
	t.Setenv(chat.EnvDownloads, downloads)

	addr, stopServer := startServer(t)
	defer stopServer()
	alice := startClient(t, addr, filepath.Join(home, "alice"), "alice")
	bob := startClient(t, addr, filepath.Join(home, "bob"), "bob")
	bobID := bob.Store.Self().ID
	waitUntil(t, "alice to see bob", func() bool {
		_, ok := alice.Store.Peer(bobID)
		return ok
	})

	// Big enough to be several chunks, so the relay's offset checks are
	// exercised rather than skipped.
	payload := strings.Repeat("the quick brown fox\n", 20000)
	src := filepath.Join(home, "notes.txt")
	if err := os.WriteFile(src, []byte(payload), 0o600); err != nil {
		t.Fatal(err)
	}

	tr, err := alice.cli.OfferFile(chat.DirectConv(bobID), src)
	if err != nil {
		t.Fatal(err)
	}
	waitUntil(t, "bob to see the offer", func() bool {
		got, ok := bob.Transfer(tr.ID)
		return ok && got.State == chat.TransferIncoming
	})
	if err := bob.cli.AcceptFile(tr.ID); err != nil {
		t.Fatal(err)
	}
	waitUntil(t, "the transfer to finish", func() bool {
		got, ok := bob.Transfer(tr.ID)
		return ok && got.State == chat.TransferDone
	})

	got, _ := bob.Transfer(tr.ID)
	if filepath.Dir(got.Path) != downloads {
		t.Fatalf("the file landed at %s, outside the download directory", got.Path)
	}
	b, err := os.ReadFile(got.Path)
	if err != nil {
		t.Fatal(err)
	}
	if string(b) != payload {
		t.Fatalf("the file arrived changed: %d bytes, want %d", len(b), len(payload))
	}
	// The offer is in the conversation on both sides, in the server's
	// order, like anything else that was said.
	waitUntil(t, "the offer to be in bob's conversation", func() bool {
		return hasBody(t, bob, chat.DirectConv(alice.Store.Self().ID), "sent a file: notes.txt")
	})
}

func TestADeclinedFileLeavesNothingOnDisk(t *testing.T) {
	home := tempHome(t)
	downloads := filepath.Join(home, "downloads")
	t.Setenv(chat.EnvDownloads, downloads)

	addr, stopServer := startServer(t)
	defer stopServer()
	alice := startClient(t, addr, filepath.Join(home, "alice"), "alice")
	bob := startClient(t, addr, filepath.Join(home, "bob"), "bob")
	bobID := bob.Store.Self().ID
	waitUntil(t, "alice to see bob", func() bool {
		_, ok := alice.Store.Peer(bobID)
		return ok
	})

	src := filepath.Join(home, "unwanted.bin")
	if err := os.WriteFile(src, []byte("no thank you"), 0o600); err != nil {
		t.Fatal(err)
	}
	tr, err := alice.cli.OfferFile(chat.DirectConv(bobID), src)
	if err != nil {
		t.Fatal(err)
	}
	waitUntil(t, "bob to see the offer", func() bool {
		got, ok := bob.Transfer(tr.ID)
		return ok && got.State == chat.TransferIncoming
	})
	if err := bob.cli.DeclineFile(tr.ID, "not now"); err != nil {
		t.Fatal(err)
	}
	waitUntil(t, "alice to hear the decline", func() bool {
		got, ok := alice.Transfer(tr.ID)
		return ok && got.State == chat.TransferDeclined
	})
	// Nothing was agreed to, so nothing is on disk.
	if entries, err := os.ReadDir(downloads); err == nil && len(entries) != 0 {
		t.Fatalf("declining left %d files in the download directory", len(entries))
	}
}

func TestAFileCannotBeSentToARoom(t *testing.T) {
	home := tempHome(t)
	addr, stopServer := startServer(t)
	defer stopServer()
	alice := startClient(t, addr, filepath.Join(home, "alice"), "alice")
	if _, err := alice.cli.OfferFile(chat.RoomConv("general"), os.Args[0]); err == nil {
		t.Fatal("a room file offer was accepted")
	}
}

// uiModules are the module paths of every user-interface toolkit this
// application has been built on: goframework.io's desktop and terminal
// toolkits and the painter, and the libraries before them.
var uiModules = []string{
	"goframework.io/desktop-ui", "goframework.io/terminal-ui", "goframework.io/graphics-paint2d",
	"github.com/codemodify/uitoolkit", "github.com/codemodify/paintengine2d",
	"github.com/rivo/tview", "github.com/gdamore/tcell",
}

// isUIPackage reports whether a package path belongs to one of them
// (desktop-ui-widgets and terminal-ui-text among them).
func isUIPackage(pkg string) bool {
	for _, module := range uiModules {
		if strings.HasPrefix(pkg, module) {
			return true
		}
	}
	return false
}

// A transfer that fails on the receiving side mid-way (a disk that fills:
// the write fails) removes the partial file and tells the sender, who
// stops: nothing waits, nothing is left half-written.
func TestAFailedWriteEndsTheTransferAtBothEnds(t *testing.T) {
	home := tempHome(t)
	downloads := filepath.Join(home, "downloads")
	t.Setenv(chat.EnvDownloads, downloads)
	addr, stopServer := startServer(t)
	defer stopServer()
	alice := startClient(t, addr, filepath.Join(home, "alice"), "alice")
	bob := startClient(t, addr, filepath.Join(home, "bob"), "bob")
	bobID := bob.Store.Self().ID
	waitUntil(t, "alice to see bob", func() bool { _, ok := alice.Store.Peer(bobID); return ok })

	// Many chunks, so the transfer is still running when the file fails.
	src := filepath.Join(home, "big.bin")
	if err := os.WriteFile(src, make([]byte, 64<<20), 0o600); err != nil {
		t.Fatal(err)
	}
	tr, err := alice.cli.OfferFile(chat.DirectConv(bobID), src)
	if err != nil {
		t.Fatal(err)
	}
	waitUntil(t, "bob to see the offer", func() bool {
		got, ok := bob.Transfer(tr.ID)
		return ok && got.State == chat.TransferIncoming
	})
	if err := bob.cli.AcceptFile(tr.ID); err != nil {
		t.Fatal(err)
	}
	// The receiving file closed under the transfer: its next write fails,
	// as a full disk's does.
	waitUntil(t, "bob's file to open", func() bool { return bob.xfers.file(tr.ID) != nil })
	_ = bob.xfers.file(tr.ID).Close()

	waitUntil(t, "bob to fail it", func() bool {
		got, _ := bob.Transfer(tr.ID)
		return got.State == chat.TransferFailed || got.State == chat.TransferDone
	})
	got, _ := bob.Transfer(tr.ID)
	if got.State != chat.TransferFailed {
		t.Skipf("the transfer finished before the file could be closed (%s)", got.State)
	}
	if entries, _ := os.ReadDir(downloads); len(entries) != 0 {
		t.Fatalf("a failed transfer left %d files in the download directory", len(entries))
	}
	waitUntil(t, "alice to stop", func() bool {
		got, _ := alice.Transfer(tr.ID)
		return got.State != chat.TransferRunning && got.State != chat.TransferOffered
	})
}

// A deleted channel: both members are moved into #default, the room and
// its history gone from both daemons; and every client starts in #default.
func TestADeletedRoomMovesBothIntoDefault(t *testing.T) {
	home := tempHome(t)
	addr, stopServer := startServer(t)
	defer stopServer()
	alice := startClient(t, addr, filepath.Join(home, "alice"), "alice")
	bob := startClient(t, addr, filepath.Join(home, "bob"), "bob")
	for _, c := range []*client{alice, bob} {
		if !hasString(c.Store.Self().Rooms, chat.DefaultRoom) {
			t.Fatalf("%s did not start in #default: %v", c.Store.Self().Nick, c.Store.Self().Rooms)
		}
		if _, _, err := c.JoinRoom("lobby"); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := alice.cli.Send(chat.RoomConv("lobby"), "soon gone"); err != nil {
		t.Fatal(err)
	}
	waitUntil(t, "bob to read it", func() bool { return hasBody(t, bob, chat.RoomConv("lobby"), "soon gone") })
	if err := bob.cli.DeleteRoom(chat.DefaultRoom); err == nil {
		t.Fatal("#default was deleted")
	}
	if err := bob.cli.DeleteRoom("lobby"); err != nil {
		t.Fatal(err)
	}
	for _, c := range []*client{alice, bob} {
		c := c
		waitUntil(t, c.Store.Self().Nick+" to leave lobby", func() bool { return !hasString(c.Store.Self().Rooms, "lobby") })
		if len(c.Store.Messages(chat.RoomConv("lobby"), 0)) != 0 {
			t.Fatalf("%s kept lobby's history", c.Store.Self().Nick)
		}
		waitUntil(t, "the note in #default", func() bool {
			for _, b := range bodiesIn(t, c, chat.RoomConv(chat.DefaultRoom)) {
				if strings.Contains(b, "deleted #lobby") {
					return true
				}
			}
			return false
		})
	}
}

func hasString(list []string, s string) bool {
	for _, x := range list {
		if x == s {
			return true
		}
	}
	return false
}

// Online while a front end is open (the owner, 2026-11-16): with
// FollowFrontEnds, clientd links to the server only while a front end is
// connected, and leaves it, saying goodbye, a moment after the last one
// closes; the server then has the person as gone at once.
func TestTheLinkFollowsTheFrontEnds(t *testing.T) {
	home := tempHome(t)
	addr, stopServer := startServer(t)
	defer stopServer()
	watcher := startClient(t, addr, filepath.Join(home, "watcher"), "watcher")

	store, err := chat.NewStore(filepath.Join(home, "quitter"))
	if err != nil {
		t.Fatal(err)
	}
	d := New(store, chatwire.NoDiscovery())
	d.Addr = addr
	d.FollowFrontEnds = true
	socket := filepath.Join(t.TempDir(), "clientd.sock")
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go func() { _ = ListenAndServe(ctx, socket, d) }()
	me := store.Self().ID
	here := func() bool { p, ok := watcher.Store.Peer(me); return ok && p.Connected }

	time.Sleep(500 * time.Millisecond)
	if d.Connected() {
		t.Fatal("linked with no front end open")
	}
	ui, err := chatclient.DialWait(socket, 5*time.Second)
	if err != nil {
		t.Fatal(err)
	}
	waitUntil(t, "linked once a front end is open", d.Connected)
	waitUntil(t, "the watcher to see it here", here)
	// say something, so the server keeps it when it goes
	if _, err := ui.Send(chat.RoomConv(chat.DefaultRoom), "hello"); err != nil {
		t.Fatal(err)
	}
	waitUntil(t, "the watcher to read it", func() bool { return hasBody(t, watcher, chat.RoomConv(chat.DefaultRoom), "hello") })
	_ = ui.Close()
	start := time.Now()
	waitUntil(t, "the watcher to see it gone", func() bool { p, ok := watcher.Store.Peer(me); return ok && !p.Connected })
	if took := time.Since(start); took > lingerAfterLastFrontEnd+3*time.Second {
		t.Fatalf("gone after %v", took)
	}
	if d.Connected() {
		t.Fatal("still linked with no front end")
	}
}
