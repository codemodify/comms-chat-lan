// Package e2e runs comms-chat-lan's programs as they ship, in folders of
// their own, and uses them as people do.
package e2e

// The smoke test's host part (the owner, 2026-11-15: the pre-try gate,
// which is also the app's regression test): a server and two people, each
// with their own clientd and home, on the loopback interface (no beacon:
// --server and --no-discovery); both terminal UIs in pseudo-terminals,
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
	"strings"
	"testing"
	"time"

	"github.com/codemodify/comms-chat-lan/chatclient"
	"goframework.io/app-plugin/apptest"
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

// person is one person's machine: their folders, clientd and its socket.
type person struct {
	nick     string
	places   *apptest.Places
	socket   string
	web, wui string
	client   *chatclient.Client
	daemon   *apptest.Process
}

func newPerson(t *testing.T, nick string) *person {
	made := &person{nick: nick, places: apptest.NewPlaces(t), web: apptest.Address(t), wui: apptest.Address(t)}
	made.socket = filepath.Join(made.places.Runtime, "comms-chat-lan-clientd.sock")
	os.MkdirAll(filepath.Join(made.places.Home, "Downloads"), 0o700)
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
	ana, bob := newPerson(t, "ana"), newPerson(t, "bob")
	var anaTUI, bobTUI *tty

	startClientd := func(p *person) {
		p.daemon = apptest.Start(top, clientdBinary, apptest.Options{Env: p.places.Environ(), Args: []string{
			"--server", server, "--no-discovery", "--nick", p.nick, "--socket", p.socket, "--web", "ws://" + p.web + "/clients", "--wui", p.wui}})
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
		apptest.Start(top, serverBinary, apptest.Options{Env: serverPlaces.Environ(), Args: []string{"--no-discovery", "--port", port, "--name", "smoke"}})
		listening(t, server)
	})
	step(t, "ana's clientd connects to the server (TLS, key pinned)", func(t *testing.T) {
		startClientd(ana)
		connected(t, ana)
	})
	step(t, "ana's terminal UI shows its main screen", func(t *testing.T) {
		anaTUI = startTTY(top, "tui-ana", tuiBinary, ana.places.Environ(), "--socket", ana.socket)
		anaTUI.waitFor(t, "joined line", smokeWait, "ana @ 127.0.0.1")
		anaTUI.save("main")
	})
	step(t, "ana's terminal UI: Ctrl+, opens Settings, Escape closes it", func(t *testing.T) {
		// Ctrl+, as a terminal with the kitty keyboard protocol sends it
		// (CSI 44;5u): a legacy one cannot tell it from ","
		anaTUI.send(t, "\x1b[44;5u")
		anaTUI.waitFor(t, "Settings", smokeWait, "Settings — Escape cancels", "Nickname")
		anaTUI.save("settings")
		anaTUI.send(t, keyEscape)
		anaTUI.waitUntil(t, "Settings closed", smokeWait, func(screen string) bool { return !strings.Contains(screen, "Settings — Escape cancels") })
	})
	step(t, "ana's terminal UI: /join a room", func(t *testing.T) {
		anaTUI.typeText(t, "/join lobby")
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
	step(t, "ana's terminal UI: /send in a room says files go to one peer", func(t *testing.T) {
		anaTUI.typeText(t, "/send /etc/hostname")
		anaTUI.send(t, keyEnter)
		anaTUI.waitFor(t, "the warning", smokeWait, "files go to one peer")
	})
	step(t, "bob's clientd connects", func(t *testing.T) {
		startClientd(bob)
		connected(t, bob)
	})
	step(t, "bob's terminal UI shows its main screen", func(t *testing.T) {
		bobTUI = startTTY(top, "tui-bob", tuiBinary, bob.places.Environ(), "--socket", bob.socket)
		bobTUI.waitFor(t, "joined line", smokeWait, "bob @ 127.0.0.1")
	})
	step(t, "bob's terminal UI: /join the same room", func(t *testing.T) {
		bobTUI.typeText(t, "/join lobby")
		bobTUI.send(t, keyEnter)
		bobTUI.waitFor(t, "the room with two people", smokeWait, "#lobby", "2 here")
		bobTUI.save("room")
	})
	step(t, "ana writes in the room, bob reads it", func(t *testing.T) {
		anaTUI.typeText(t, "hello from ana")
		anaTUI.send(t, keyEnter)
		bobTUI.waitFor(t, "ana's message", smokeWait, "hello from ana")
	})
	step(t, "bob answers, ana reads it", func(t *testing.T) {
		bobTUI.typeText(t, "hi ana, bob here")
		bobTUI.send(t, keyEnter)
		anaTUI.waitFor(t, "bob's answer", smokeWait, "hi ana, bob here")
		anaTUI.save("room")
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
	})
	var sent []byte
	step(t, "bob sends ana a small file, ana accepts it, it lands in her Downloads", func(t *testing.T) {
		sent = []byte("a small file from bob, " + time.Now().Format(time.RFC3339Nano) + "\n")
		path := filepath.Join(bob.places.Home, "note.txt")
		if err := os.WriteFile(path, sent, 0o600); err != nil {
			t.Fatal(err)
		}
		bobTUI.typeText(t, "/send "+path)
		bobTUI.send(t, keyEnter)
		anaTUI.waitFor(t, "the offer", smokeWait, "note.txt")
		anaTUI.typeText(t, "/accept")
		anaTUI.send(t, keyEnter)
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
	step(t, "ana's web UI serves its page, sign-in off", func(t *testing.T) {
		apptest.Start(top, wuiBinary, apptest.Options{Env: ana.places.Environ(), Args: []string{
			"--listen", ana.wui, "--daemon", "ws://" + ana.web + "/clients", "--socket", ana.socket}})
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
		command := exec.CommandContext(ctx, guiBinary, "-headless", "-socket", ana.socket, "-png", picture)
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
	step(t, "bob quits; ana's /send says nobody else is connected", func(t *testing.T) {
		bobTUI.quit(t, ctrl('c'))
		bob.client.Close()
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
		anaTUI.typeText(t, "/send /etc/hostname")
		anaTUI.send(t, keyEnter)
		anaTUI.waitFor(t, "nobody to send to", smokeWait, "nobody else is connected")
		anaTUI.save("nobody")
	})
	step(t, "ana's terminal UI: Ctrl+C quits", func(t *testing.T) {
		anaTUI.quit(t, ctrl('c'))
	})
}

// onPeer reports whether the terminal UI's conversation header names peer.
func onPeer(screen *tty, peer string) bool {
	for _, line := range screen.screen.Screen() {
		if strings.Contains(line, "─ "+peer+" ") || strings.Contains(line, "┤ "+peer+" ") {
			return true
		}
	}
	return false
}
