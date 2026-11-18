// Package e2e runs comms-chat-lan's programs as they ship, in folders of
// their own, and uses them as people do.
package e2e

// The smoke test's host part (the owner, 2026-11-15: the pre-try gate,
// which is also the app's regression test): a server and two people, each
// with their own clientd and home, on the loopback interface (TCP only:
// ana types the server's address in her terminal's Settings, bob's clientd
// is given --server; no program opens a UDP socket); both terminal UIs in
// pseudo-terminals,
// driven by their keys and slash commands; the web UI's server; the
// desktop UI's headless frame. Each step is small and named. The real
// windows, the real terminals and the browser are the VM part:
// e2e/smoke/vm.py, run by goframework's tools/pretry.py.
//
// After every change: go test ./e2e/. Before a hand-off:
// python3 ~/go/src/goframework.io/tools/pretry.py comms-chat-lan.

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/codemodify/comms-chat-lan/chat"
	"github.com/codemodify/comms-chat-lan/chatclient"
	"goframework.io/app-plugin/apptest"
	"goframework.io/graphics-fonts/goframeworkglyphs"
)

// step runs one named step as a subtest, so a failure names what broke;
// the steps after a failed one are skipped (they build on it).
func step(t *testing.T, name string, do func(t *testing.T)) {
	t.Helper()
	if t.Failed() {
		t.Run(name, func(t *testing.T) { t.Skip("an earlier step failed") })
		return
	}
	if !t.Run(name, do) {
		t.Fail()
	}
}

const smokeWait = 10 * time.Second

// listening waits until something answers at address.
func listening(t *testing.T, address string) {
	t.Helper()
	deadline := time.Now().Add(20 * time.Second)
	for {
		if connection, err := net.DialTimeout("tcp", address, time.Second); err == nil {
			connection.Close()
			return
		}
		if time.Now().After(deadline) {
			t.Fatalf("nothing listens at %s", address)
		}
		time.Sleep(25 * time.Millisecond)
	}
}

// person is one person: a profile of their own (--profile) in a home
// they may share with another, its clientd and socket.
type person struct {
	nick     string
	places   *apptest.Places
	socket   string
	web, wui string
	client   *chatclient.Client
	daemon   *apptest.Process
}

func newPerson(t *testing.T, nick string, places *apptest.Places) *person {
	made := &person{nick: nick, places: places, web: apptest.Address(t), wui: apptest.Address(t)}
	// the profile's own socket, where clientd and the UIs find it by --profile
	made.socket = filepath.Join(places.Runtime, "comms-chat-lan-"+nick, "comms-chat-lan-clientd.sock")
	os.MkdirAll(filepath.Join(places.Home, "Downloads"), 0o700)
	return made
}

func TestSmoke(t *testing.T) {
	top := t // what is started lives for the whole smoke, not for the step that starts it
	serverBinary := apptest.Build(t, "../cmd/comms-chat-lan-server")
	clientdBinary := apptest.Build(t, "../cmd/comms-chat-lan-clientd")
	tuiBinary := apptest.Build(t, "../cmd/comms-chat-lan-client-tui")
	wuiBinary := apptest.Build(t, "../cmd/comms-chat-lan-client-wui")
	guiBinary := apptest.Build(t, "../cmd/comms-chat-lan-client-gui")
	server := apptest.Address(t)
	serverPlaces := apptest.NewPlaces(t)
	// ana and bob are two profiles side by side in one home (the owner,
	// 2026-11-15): ~/.data/comms-chat-lan/ana and .../bob
	home := apptest.NewPlaces(t)
	ana, bob := newPerson(t, "ana", home), newPerson(t, "bob", home)
	var anaTUI, bobTUI *tty
	var serverProcess *apptest.Process

	// startClientd starts p's clientd; given, the server's address on its
	// command line (--server), else none: the person types it.
	startClientd := func(p *person, given bool) {
		args := []string{"--profile", p.nick, "--nick", p.nick, "--web", "ws://" + p.web + "/clients", "--wui", p.wui}
		if given {
			args = append(args, "--server", server)
		}
		p.daemon = apptest.Start(top, clientdBinary, apptest.Options{Env: p.places.Environ(), Args: args})
		client, err := chatclient.DialWait(p.socket, 10*time.Second)
		if err != nil {
			top.Fatalf("%s's clientd: %v", p.nick, err)
		}
		top.Cleanup(func() { client.Close() })
		p.client = client
	}
	connected := func(t *testing.T, p *person) {
		deadline := time.Now().Add(smokeWait)
		for {
			status, err := p.client.Status()
			if err == nil && status.Connected && status.ServerIP == "127.0.0.1" {
				return
			}
			if time.Now().After(deadline) {
				t.Fatalf("%s is not connected to the server: %+v %v", p.nick, status, err)
			}
			time.Sleep(25 * time.Millisecond)
		}
	}

	step(t, "server starts in an empty home", func(t *testing.T) {
		_, port, _ := net.SplitHostPort(server)
		serverProcess = apptest.Start(top, serverBinary, apptest.Options{Env: serverPlaces.Environ(), Args: []string{"--port", port, "--name", "smoke"}})
		listening(t, server)
	})
	step(t, "ana's clientd starts with no server set: it dials nothing, nothing is automatic", func(t *testing.T) {
		startClientd(ana, false)
		status, err := ana.client.Status()
		if err != nil || status.ServerSet != "" || status.Connected {
			t.Fatalf("ana's clientd with no server: %+v %v", status, err)
		}
	})
	step(t, "an old install's data moves into the default profile", func(t *testing.T) {
		old := apptest.NewPlaces(t)
		root := filepath.Join(old.Home, ".data", "comms-chat-lan")
		os.MkdirAll(filepath.Join(root, "history"), 0o700)
		os.WriteFile(filepath.Join(root, "identity.json"), []byte(`{"id":"0123456789abcdef0123456789abcdef","nick":"carol"}`), 0o600)
		os.WriteFile(filepath.Join(root, "history", "room_x.ndjson"), []byte("{}\n"), 0o600)
		carol := apptest.Start(t, clientdBinary, apptest.Options{Env: old.Environ(), Args: []string{"--server", server, "--web", "off"}})
		client, err := chatclient.DialWait(filepath.Join(old.Runtime, "comms-chat-lan-clientd.sock"), 10*time.Second)
		if err != nil {
			t.Fatal(err)
		}
		defer client.Close()
		if id, err := client.Identity(); err != nil || id.Nick != "carol" {
			t.Fatalf("the identity after the move: %+v %v", id, err)
		}
		for _, moved := range []string{"default/identity.json", "default/history/room_x.ndjson"} {
			if _, err := os.Stat(filepath.Join(root, moved)); err != nil {
				t.Fatalf("%s: %v", moved, err)
			}
		}
		if _, err := os.Stat(filepath.Join(root, "identity.json")); !os.IsNotExist(err) {
			t.Fatalf("identity.json is still at the top: %v", err)
		}
		carol.Stop()
	})
	step(t, "ana starts in #default (every new user does)", func(t *testing.T) {
		rooms, err := ana.client.Rooms()
		if err != nil || len(rooms) == 0 || rooms[0].Room != "default" {
			t.Fatalf("ana's channels: %v %v", rooms, err)
		}
		if _, err := os.Stat(filepath.Join(home.Home, ".data", "comms-chat-lan", "ana", "identity.json")); err != nil {
			t.Fatalf("ana's profile folder: %v", err)
		}
	})
	step(t, "ana's terminal UI asks for the server; she types it and saves: connected (TLS, key pinned), kept in her profile", func(t *testing.T) {
		anaTUI = startTTY(top, "tui-ana", tuiBinary, ana.places.Environ(), "--profile", "ana")
		anaTUI.waitFor(t, "Settings, asking for the server", smokeWait, "Settings — Escape cancels", "Server")
		anaTUI.save("ask-server")
		anaTUI.typeText(t, server)
		anaTUI.send(t, "\x13") // Ctrl+S: the form's Save
		connected(t, ana)
		anaTUI.waitFor(t, "joined line", smokeWait, "ana@"+server)
		anaTUI.waitFor(t, "the result", smokeWait, "Connected to "+server)
		kept, err := os.ReadFile(filepath.Join(home.Home, ".data", "comms-chat-lan", "ana", "server.json"))
		if err != nil || !strings.Contains(string(kept), server) {
			t.Fatalf("ana's profile keeps %q %v", kept, err)
		}
		if status, _ := ana.client.Status(); status.ServerFrom != "settings" {
			t.Fatalf("the server comes from %q", status.ServerFrom)
		}
		anaTUI.save("main")
	})
	step(t, "ana's terminal UI: Ctrl+, opens Settings, Escape closes it", func(t *testing.T) {
		// Ctrl+, as a terminal with the kitty keyboard protocol sends it
		// (CSI 44;5u): a legacy one cannot tell it from ","
		anaTUI.send(t, "\x1b[44;5u")
		anaTUI.waitFor(t, "Settings", smokeWait, "Settings — Escape cancels", "Server", "Nickname", "About",
			// the window's Me and Notifications (the owner signed the GUI off, 2026-11-16)
			"Connect", "Avatar colour", "Accept files under (KiB)", "Put a notification on the desktop")
		if strings.Contains(anaTUI.text(), "Fingerprints") {
			t.Fatal("Settings still has Fingerprints (Security is gone)")
		}
		anaTUI.save("settings")
		anaTUI.send(t, keyEscape)
		anaTUI.waitUntil(t, "Settings closed", smokeWait, func(screen string) bool { return !strings.Contains(screen, "Settings — Escape cancels") })
	})
	step(t, "ana's terminal UI: Channels over Users; the pane hides and comes back", func(t *testing.T) {
		anaTUI.waitFor(t, "the two lists", smokeWait, "Channels", "Users", "# default")
		anaTUI.click(t, "Hide")
		anaTUI.waitUntil(t, "the pane hidden", smokeWait, func(screen string) bool { return !strings.Contains(screen, "Users") })
		anaTUI.save("pane-hidden")
		anaTUI.click(t, "Show")
		anaTUI.waitFor(t, "the pane back", smokeWait, "Channels", "Users")
		// Alt+W does the same (the owner, 2026-11-16), from the composer;
		// sent as a terminal with the kitty keyboard protocol sends it
		anaTUI.send(t, "\x1b[119;3u")
		anaTUI.waitUntil(t, "Alt+W hid it", smokeWait, func(screen string) bool { return !strings.Contains(screen, "Users") })
		anaTUI.send(t, "\x1b[119;3u")
		anaTUI.waitFor(t, "Alt+W showed it", smokeWait, "Channels", "Users")
	})
	step(t, "ana's terminal UI: New channel's + is in the Channels header", func(t *testing.T) {
		found := false
		for _, line := range anaTUI.screen.Screen() {
			found = found || (strings.Contains(line, "Channels") && strings.Contains(line, "New"))
		}
		if !found {
			t.Fatalf("no + New on the Channels header line:\n%s", anaTUI.text())
		}
	})
	step(t, "ana's terminal UI: Ctrl+N asks for the Channel Name and nothing else", func(t *testing.T) {
		anaTUI.send(t, ctrl('n'))
		anaTUI.waitFor(t, "the prompt", smokeWait, "Channel Name")
		if strings.Contains(anaTUI.text(), "Anyone on this network") {
			t.Fatal("explanations in the new-channel prompt")
		}
		anaTUI.save("new-channel")
		anaTUI.send(t, keyEscape)
		anaTUI.waitUntil(t, "the prompt closed", smokeWait, func(screen string) bool { return !strings.Contains(screen, "Channel Name") })
	})
	step(t, "ana's terminal UI: Ctrl+N joins a room (no slash commands: the window has none)", func(t *testing.T) {
		anaTUI.send(t, ctrl('n'))
		anaTUI.waitFor(t, "the prompt", smokeWait, "Channel Name")
		anaTUI.typeText(t, "lobby")
		anaTUI.send(t, keyEnter)
		anaTUI.waitFor(t, "the room", smokeWait, "lobby")
		deadline := time.Now().Add(smokeWait)
		for {
			rooms, err := ana.client.Rooms()
			if err == nil && len(rooms) > 0 {
				break
			}
			if time.Now().After(deadline) {
				t.Fatalf("no room: %v %v", rooms, err)
			}
			time.Sleep(25 * time.Millisecond)
		}
	})
	step(t, "ana's terminal UI: Ctrl+O in a room says files go to one peer", func(t *testing.T) {
		anaTUI.send(t, ctrl('o'))
		anaTUI.waitFor(t, "the warning", smokeWait, "files go to one peer")
	})
	step(t, "bob's clientd connects", func(t *testing.T) {
		startClientd(bob, true)
		connected(t, bob)
	})
	step(t, "bob's terminal UI shows its main screen", func(t *testing.T) {
		bobTUI = startTTY(top, "tui-bob", tuiBinary, bob.places.Environ(), "--profile", "bob")
		bobTUI.waitFor(t, "joined line", smokeWait, "bob@"+server)
	})
	step(t, "bob's terminal UI: ana in his Users list, connected", func(t *testing.T) {
		bobTUI.waitFor(t, "ana in Users, a filled (green) dot", smokeWait, "● ana")
	})
	step(t, "bob's terminal UI: Ctrl+N joins the same room", func(t *testing.T) {
		bobTUI.send(t, ctrl('n'))
		bobTUI.waitFor(t, "the prompt", smokeWait, "Channel Name")
		bobTUI.typeText(t, "lobby")
		bobTUI.send(t, keyEnter)
		bobTUI.waitFor(t, "the channel with two people, its buttons", smokeWait, "# lobby  2", "Leave", "Delete")
		if strings.Contains(bobTUI.text(), "2 here") {
			t.Fatal("a header line over the conversation")
		}
		bobTUI.save("room")
	})
	step(t, "ana writes in the room, bob reads it", func(t *testing.T) {
		anaTUI.typeText(t, "hello from ana")
		anaTUI.send(t, keyEnter)
		bobTUI.waitFor(t, "ana's message", smokeWait, "ana  hello from ana")
		// her own line is marked "me" in her terminal, not by her nick
		// (round 8: marked, not right-aligned, in a terminal)
		anaTUI.waitFor(t, "ana's own line, marked", smokeWait, "me  hello from ana")
	})
	step(t, "bob answers, ana reads it", func(t *testing.T) {
		bobTUI.typeText(t, "hi ana, bob here")
		bobTUI.send(t, keyEnter)
		anaTUI.waitFor(t, "bob's answer", smokeWait, "hi ana, bob here")
		anaTUI.save("room")
	})
	step(t, "the terminal's top bar names the open channel: nick@server:port/channel", func(t *testing.T) {
		bobTUI.waitFor(t, "the title", smokeWait, "bob@"+server+"/#lobby")
	})
	step(t, "bob opens the conversation with ana", func(t *testing.T) {
		for range 12 {
			if onPeer(bobTUI, "ana") {
				break
			}
			bobTUI.send(t, "\x1b[1;3B") // Alt+Down: the next conversation
			time.Sleep(150 * time.Millisecond)
		}
		bobTUI.waitUntil(t, "ana's conversation", smokeWait, func(string) bool { return onPeer(bobTUI, "ana") })
		bobTUI.waitFor(t, "the title names her", smokeWait, "bob@"+server+"/ana")
	})
	var sent []byte
	step(t, "bob sends ana a small file (Ctrl+O), ana accepts it on the offer strip, it lands in her Downloads", func(t *testing.T) {
		sent = []byte("a small file from bob, " + time.Now().Format(time.RFC3339Nano) + "\n")
		path := filepath.Join(bob.places.Home, "note.txt")
		if err := os.WriteFile(path, sent, 0o600); err != nil {
			t.Fatal(err)
		}
		// the window's attach button beside the message box (the owner,
		// 2026-11-18), the paper clip alone as the window's (its stand-in
		// here, the terminal's font not having GoFramework Glyphs), asks
		// for the path, as Ctrl+O, which stays
		clip := goframeworkglyphs.StandIn(goframeworkglyphs.Paperclip)
		bobTUI.waitFor(t, "the paper clip beside the message box", smokeWait, clip)
		if strings.Contains(bobTUI.text(), "Attach") {
			t.Errorf("the attach button has a word; the window's is the paper clip alone:\n%s", bobTUI.text())
		}
		bobTUI.click(t, clip)
		bobTUI.waitFor(t, "the path asked by the attach button", smokeWait, "Send a file: its path")
		bobTUI.save("attach")
		bobTUI.send(t, keyEscape)
		bobTUI.waitUntil(t, "the prompt closed", smokeWait, func(screen string) bool { return !strings.Contains(screen, "Send a file: its path") })
		bobTUI.send(t, ctrl('o'))
		bobTUI.waitFor(t, "the path asked", smokeWait, "Send a file: its path")
		bobTUI.typeText(t, path)
		bobTUI.send(t, keyEnter)
		for range 12 {
			if onPeer(anaTUI, "bob") {
				break
			}
			anaTUI.send(t, "\x1b[1;3B") // Alt+Down: the next conversation
			time.Sleep(150 * time.Millisecond)
		}
		anaTUI.waitFor(t, "the offer strip, as the window's", smokeWait, "bob offers note.txt", "Accept the file", "Decline the file")
		anaTUI.save("offer")
		anaTUI.click(t, "Accept the file")
		landed := filepath.Join(ana.places.Home, "Downloads", "note.txt")
		deadline := time.Now().Add(smokeWait)
		for {
			got, err := os.ReadFile(landed)
			if err == nil && bytes.Equal(got, sent) {
				break
			}
			if time.Now().After(deadline) {
				t.Fatalf("%s: %q %v", landed, got, err)
			}
			time.Sleep(50 * time.Millisecond)
		}
	})
	step(t, "bob deletes #lobby (its row's Delete): both are moved into #default", func(t *testing.T) {
		bobTUI.click(t, "# lobby")
		bobTUI.waitFor(t, "lobby open", smokeWait, "bob@"+server+"/#lobby")
		bobTUI.click(t, "Delete")
		bobTUI.waitFor(t, "the question", smokeWait, "Delete #lobby?", "Everyone in it moves to #default.")
		bobTUI.save("delete")
		bobTUI.send(t, keyTab) // from Cancel, the default, to Delete
		bobTUI.send(t, keyEnter)
		for _, p := range []*person{ana, bob} {
			deadline := time.Now().Add(smokeWait)
			for {
				rooms, err := p.client.Rooms()
				names := []string{}
				for _, r := range rooms {
					names = append(names, r.Room)
				}
				if err == nil && strings.Join(names, ",") == "default" {
					break
				}
				if time.Now().After(deadline) {
					t.Fatalf("%s's channels after the delete: %v %v", p.nick, names, err)
				}
				time.Sleep(50 * time.Millisecond)
			}
		}
		deadline := time.Now().Add(smokeWait)
		for {
			msgs, err := ana.client.Messages(chat.RoomConv("default"), 0)
			said := false
			for _, m := range msgs {
				said = said || strings.Contains(m.Body, "deleted #lobby")
			}
			if said {
				break
			}
			if time.Now().After(deadline) {
				t.Fatalf("no note in ana's #default: %v %v", msgs, err)
			}
			time.Sleep(50 * time.Millisecond)
		}
	})
	step(t, "ana's web UI serves its page, sign-in off", func(t *testing.T) {
		apptest.Start(top, wuiBinary, apptest.Options{Env: ana.places.Environ(), Args: []string{
			"--profile", "ana", "--listen", ana.wui, "--daemon", "ws://" + ana.web + "/clients"}})
		listening(t, ana.wui)
		response, err := http.Get("http://" + ana.wui + "/")
		if err != nil {
			t.Fatal(err)
		}
		body, _ := io.ReadAll(response.Body)
		response.Body.Close()
		if response.StatusCode != http.StatusOK || !strings.Contains(string(body), `id="composer"`) {
			t.Fatalf("GET /: %d\n%.300s", response.StatusCode, body)
		}
		response, err = http.Get("http://" + ana.wui + "/sign-in")
		if err != nil {
			t.Fatal(err)
		}
		var signIn struct{ On bool }
		json.NewDecoder(response.Body).Decode(&signIn)
		response.Body.Close()
		if response.StatusCode != http.StatusOK || signIn.On {
			t.Fatalf("GET /sign-in: %d, on %v", response.StatusCode, signIn.On)
		}
	})
	step(t, "ana's desktop UI paints a frame offscreen", func(t *testing.T) {
		folder := t.TempDir()
		picture := filepath.Join(folder, "gui.png")
		ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
		defer cancel()
		command := exec.CommandContext(ctx, guiBinary, "-headless", "-profile", "ana", "-png", picture)
		command.Env = ana.places.Environ()
		if output, err := command.CombinedOutput(); err != nil {
			t.Fatalf("%v\n%s", err, output)
		}
		data, err := os.ReadFile(picture)
		if err != nil || len(data) < 1000 {
			t.Fatalf("the frame: %d bytes, %v", len(data), err)
		}
		if out := os.Getenv("SMOKE_OUT"); out != "" {
			os.MkdirAll(out, 0o755)
			os.WriteFile(filepath.Join(out, "gui-ana-headless.png"), data, 0o644)
		}
	})
	step(t, "a stranger comes and goes: carol is listed while here, and forgotten once she leaves without a word", func(t *testing.T) {
		carol := newPerson(t, "carol", home)
		startClientd(carol, true)
		connected(t, carol)
		anaTUI.waitFor(t, "carol in ana's Users", smokeWait, "● carol")
		carol.client.Close() // her only front end: clientd leaves the server
		anaTUI.waitUntil(t, "carol gone from ana's Users", smokeWait, func(screen string) bool { return !strings.Contains(screen, "carol") })
		deadline := time.Now().Add(smokeWait)
		for {
			peers, err := ana.client.Peers()
			forgotten := err == nil
			for _, p := range peers {
				forgotten = forgotten && p.Nick != "carol"
			}
			if forgotten {
				break
			}
			if time.Now().After(deadline) {
				t.Fatalf("carol is still in ana's roster: %v %v", peers, err)
			}
			time.Sleep(50 * time.Millisecond)
		}
	})
	step(t, "ana's terminal UI: Settings' About shows where the data lives, both ids and both keys, and nothing else", func(t *testing.T) {
		anaTUI.send(t, "\x1b[44;5u") // Ctrl+,
		anaTUI.waitFor(t, "Settings", smokeWait, "Settings — Escape cancels", "Keyboard")
		anaTUI.click(t, "About")
		status, _ := ana.client.Status()
		anaTUI.waitFor(t, "the five", smokeWait, "Storage", "Server's id", "Your id", "Your key", "Server's key",
			status.ServerID, string(status.Self.ID))
		for _, gone := range []string{"TLS", "discovery", "cursor", "socket"} {
			if strings.Contains(anaTUI.text(), gone) {
				t.Fatalf("About says %q:\n%s", gone, anaTUI.text())
			}
		}
		anaTUI.save("about")
		anaTUI.send(t, keyEscape)
		anaTUI.waitUntil(t, "About closed", smokeWait, func(screen string) bool { return !strings.Contains(screen, "Server's id") })
	})
	step(t, "ana's terminal UI: Settings' Server to an address nobody answers says so, and back connects again", func(t *testing.T) {
		setServer := func(address string) {
			anaTUI.send(t, "\x1b[44;5u") // Ctrl+,: Settings, the Nickname focused (a server is set)
			anaTUI.waitFor(t, "Settings", smokeWait, "Settings — Escape cancels", "Server")
			anaTUI.send(t, "\x1b[Z") // Shift+Tab: the Server field, before it
			anaTUI.send(t, strings.Repeat(keyBackspace, 40))
			anaTUI.typeText(t, address)
			anaTUI.send(t, "\x13") // Ctrl+S: the form's Save
		}
		setServer("127.0.0.1:1")
		anaTUI.waitFor(t, "can't reach", smokeWait, "can't reach 127.0.0.1:1")
		setServer(server)
		connected(t, ana)
		anaTUI.waitFor(t, "connected again", smokeWait, "Connected to "+server)
	})
	step(t, "no program opened a UDP socket (TCP only): the server, ana's and bob's clientd", func(t *testing.T) {
		if runtime.GOOS != "linux" {
			t.Skip("read from /proc")
		}
		for name, pid := range map[string]int{"server": serverProcess.Pid(), "ana's clientd": ana.daemon.Pid(), "bob's clientd": bob.daemon.Pid()} {
			if n := udpSockets(t, pid); n != 0 {
				t.Errorf("%s holds %d UDP sockets", name, n)
			}
		}
	})
	step(t, "bob quits his front ends, his clientd running: gray in ana's Users within seconds", func(t *testing.T) {
		bobTUI.quit(t, ctrl('q')) // the window's Ctrl+Q
		start := time.Now()
		bob.client.Close()
		anaTUI.waitFor(t, "bob gray", smokeWait, "○ bob")
		if took := time.Since(start); took > 6*time.Second {
			t.Fatalf("bob went gray after %v", took)
		}
	})
	step(t, "bob's clientd stops; ana's /send says nobody else is connected", func(t *testing.T) {
		if err := bob.daemon.Stop(); err != nil {
			t.Fatalf("bob's clientd: %v", err)
		}
		anaPeer := func() bool { return onPeer(anaTUI, "bob") }
		for range 12 {
			if anaPeer() {
				break
			}
			anaTUI.send(t, "\x1b[1;3B")
			time.Sleep(150 * time.Millisecond)
		}
		anaTUI.waitUntil(t, "bob's conversation", smokeWait, func(string) bool { return anaPeer() })
		anaTUI.send(t, ctrl('o'))
		anaTUI.waitFor(t, "nobody to send to", smokeWait, "nobody else is connected")
		anaTUI.waitFor(t, "bob gone, with a conversation: a hollow (gray) dot", smokeWait, "○ bob")
		anaTUI.save("nobody")
	})
	step(t, "ana's terminal UI: Ctrl+C and Ctrl+L are not the terminal's quit and redraw; Alt+X quits, as every suite TUI", func(t *testing.T) {
		anaTUI.send(t, ctrl('c')+ctrl('l'))
		time.Sleep(time.Second)
		select {
		case <-anaTUI.ended:
			t.Fatal("Ctrl+C or Ctrl+L ended the terminal UI")
		default:
		}
		anaTUI.quit(t, "\x1b[120;3u") // Alt+X, as the kitty keyboard protocol sends it
	})
}

// onPeer reports whether the terminal UI has a peer's conversation open:
// its button under the list is Block (a channel's are Leave and Delete;
// there is no header naming it). Each smoke person has one peer.
func onPeer(screen *tty, peer string) bool {
	text := screen.text()
	return (strings.Contains(text, "Block") || strings.Contains(text, "Unblock")) && !strings.Contains(text, "Delete") && strings.Contains(text, peer)
}

// udpSockets is how many UDP sockets process pid holds: its descriptors'
// socket inodes found in /proc/net/udp and udp6.
func udpSockets(t *testing.T, pid int) int {
	t.Helper()
	inodes := map[string]bool{}
	for _, table := range []string{"/proc/net/udp", "/proc/net/udp6"} {
		b, err := os.ReadFile(table)
		if err != nil {
			continue
		}
		for _, line := range strings.Split(string(b), "\n")[1:] {
			if fields := strings.Fields(line); len(fields) > 9 {
				inodes[fields[9]] = true
			}
		}
	}
	fds, err := os.ReadDir(filepath.Join("/proc", strconv.Itoa(pid), "fd"))
	if err != nil {
		t.Fatalf("the descriptors of %d: %v", pid, err)
	}
	n := 0
	for _, fd := range fds {
		link, err := os.Readlink(filepath.Join("/proc", strconv.Itoa(pid), "fd", fd.Name()))
		if err != nil {
			continue
		}
		if inode, ok := strings.CutPrefix(link, "socket:["); ok && inodes[strings.TrimSuffix(inode, "]")] {
			n++
		}
	}
	return n
}
