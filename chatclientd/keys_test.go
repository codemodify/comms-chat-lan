package chatclientd

import (
	"context"
	"crypto/tls"
	"net"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"goframework.io/networking-connections/pinned"

	"github.com/codemodify/comms-chat-lan/chat"
	"github.com/codemodify/comms-chat-lan/chatserver"
	"github.com/codemodify/comms-chat-lan/chatwire"
)

// runServerOn runs a whole server over the store in dir, on port (any
// free one when 0), on the loopback interface, until stop.
func runServerOn(t *testing.T, dir string, port int) (srv *chatserver.Server, addr string, stop func()) {
	t.Helper()
	store, err := chat.NewStore(dir)
	if err != nil {
		t.Fatal(err)
	}
	srv = chatserver.New(store, chatwire.NoDiscovery())
	srv.Host, srv.Port = "127.0.0.1", port
	if port == 0 {
		srv.Port = -1
	}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { done <- srv.Run(ctx) }()
	waitUntil(t, "the server to listen", func() bool { return srv.Listen() != "" })
	_, p, _ := net.SplitHostPort(srv.Listen())
	stopped := false
	stop = func() {
		if stopped {
			return
		}
		stopped = true
		cancel()
		select {
		case <-done:
		case <-time.After(5 * time.Second):
			t.Error("the server did not stop")
		}
	}
	t.Cleanup(stop)
	return srv, "127.0.0.1:" + p, stop
}

func portOf(addr string) int {
	_, p, _ := net.SplitHostPort(addr)
	n, _ := strconv.Atoi(p)
	return n
}

func TestTheFirstServerMetIsPinnedAndItsKeyShown(t *testing.T) {
	home := tempHome(t)
	srv, addr, _ := runServerOn(t, filepath.Join(home, "server"), 0)
	alice := startClient(t, addr, filepath.Join(home, "alice"), "alice")

	got, ok := alice.Pins.Lookup(string(srv.ID()))
	if !ok || got != srv.Fingerprint() {
		t.Fatalf("pinned %v, %v; want the server's key", got, ok)
	}
	st, err := alice.cli.Status()
	if err != nil {
		t.Fatal(err)
	}
	if st.ServerKey != srv.Fingerprint().Grouped() || st.Fingerprint != alice.Fingerprint().Grouped() || st.Fingerprint == "" {
		t.Fatalf("Status: server key %q, this machine %q", st.ServerKey, st.Fingerprint)
	}
	if st.KeyChange != nil {
		t.Fatalf("a key change on a first contact: %+v", st.KeyChange)
	}
	// The address the connection reached, for "nick @ 127.0.0.1".
	if st.ServerAddr != addr {
		t.Fatalf("Status: server address %q, want %q", st.ServerAddr, addr)
	}
	if st.ServerIP != "127.0.0.1" || !st.Connected {
		t.Fatalf("Status: server IP %q (connected %v), want 127.0.0.1", st.ServerIP, st.Connected)
	}
	// Kept: the key and the pins are in the data folder, the key 0600.
	if info, err := os.Stat(filepath.Join(alice.dir, chatwire.KeyFile)); err != nil || (info.Mode().Perm()&0o077 != 0 && !isWindows()) {
		t.Fatalf("the key file: %v %v", info, err)
	}
	pins, err := pinned.OpenPins(filepath.Join(alice.dir, chatwire.ServerPinsFile))
	if err != nil || pins.Check(string(srv.ID()), srv.Fingerprint()) != pinned.Known {
		t.Fatalf("the pins file: %v", err)
	}
}

// The server comes back with the same ID and another key (a reinstall,
// or someone else in its place): the client refuses it, says so, and goes
// ahead only once the person accepts exactly the key it showed.
func TestAChangedServerKeyIsRefusedUntilAccepted(t *testing.T) {
	home := tempHome(t)
	serverDir := filepath.Join(home, "server")
	srv, addr, stop := runServerOn(t, serverDir, 0)
	oldKey := srv.Fingerprint()
	alice := startClient(t, addr, filepath.Join(home, "alice"), "alice")
	stop()
	waitUntil(t, "alice to notice the server went", func() bool { return !alice.Connected() })

	if err := os.Remove(filepath.Join(serverDir, chatwire.KeyFile)); err != nil {
		t.Fatal(err)
	}
	srv2, _, _ := runServerOn(t, serverDir, portOf(addr))
	if srv2.ID() != srv.ID() || srv2.Fingerprint() == oldKey {
		t.Fatal("the test's server did not come back with its ID and a new key")
	}
	alice.nudge()
	var change *chat.KeyChange
	waitUntil(t, "the key change to be held", func() bool {
		st, err := alice.cli.Status()
		change = st.KeyChange
		return err == nil && change != nil
	})
	if change.Server != string(srv.ID()) || change.Pinned != oldKey.Grouped() || change.Presented != srv2.Fingerprint().Grouped() || change.Previous != "" {
		t.Fatalf("the change: %+v", change)
	}
	time.Sleep(300 * time.Millisecond)
	if alice.Connected() || srv2.Clients() != 0 {
		t.Fatal("a server with a changed key was talked to")
	}

	// Another key than the one shown is not accepted.
	if err := alice.cli.AcceptServerKey(change.Server, oldKey.String()); err == nil {
		t.Fatal("a key other than the one shown was accepted")
	}
	if err := alice.cli.AcceptServerKey(change.Server, change.Presented); err != nil {
		t.Fatal(err)
	}
	waitUntil(t, "alice to enrol after accepting", alice.Connected)
	if got, _ := alice.Pins.Lookup(string(srv.ID())); got != srv2.Fingerprint() {
		t.Fatal("the accepted key was not pinned")
	}
	if st, _ := alice.cli.Status(); st.KeyChange != nil {
		t.Fatalf("the change is still shown: %+v", st.KeyChange)
	}
}

// impostor is a TLS listener presenting a certificate that names the
// server's ID with a key of its own, and records whether a byte of the
// protocol reached it.
func impostor(t *testing.T, name string, port int) (addr string, heard <-chan []byte) {
	t.Helper()
	identity, err := pinned.NewIdentity(name)
	if err != nil {
		t.Fatal(err)
	}
	listener, err := tls.Listen("tcp", "127.0.0.1:"+strconv.Itoa(port), chatwire.ServerTLS(identity))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { listener.Close() })
	got := make(chan []byte, 16)
	go func() {
		for {
			conn, err := listener.Accept()
			if err != nil {
				return
			}
			go func() {
				defer conn.Close()
				conn.SetDeadline(time.Now().Add(5 * time.Second))
				buffer := make([]byte, 4096)
				if n, err := conn.Read(buffer); n > 0 {
					got <- buffer[:n]
				} else {
					_ = err
				}
			}()
		}
	}()
	return listener.Addr().String(), got
}

func TestAManInTheMiddleWithAnotherKeyIsRefused(t *testing.T) {
	home := tempHome(t)
	srv, addr, stop := runServerOn(t, filepath.Join(home, "server"), 0)
	alice := startClient(t, addr, filepath.Join(home, "alice"), "alice")
	stop()
	waitUntil(t, "alice to notice the server went", func() bool { return !alice.Connected() })

	// In the server's place, at its address, under its name.
	_, heard := impostor(t, string(srv.ID()), portOf(addr))
	alice.nudge()
	waitUntil(t, "the refusal", func() bool { return alice.KeyChange() != nil })
	select {
	case b := <-heard:
		t.Fatalf("the impostor heard %q", b)
	case <-time.After(300 * time.Millisecond):
	}
	if got, _ := alice.Pins.Lookup(string(srv.ID())); got != srv.Fingerprint() {
		t.Fatal("the impostor's key replaced the server's")
	}
}

// Another server than the one this machine is with, answering where it
// was: held too, never enrolled with silently.
func TestAnotherServerInPlaceOfOursIsHeld(t *testing.T) {
	home := tempHome(t)
	srv, addr, stop := runServerOn(t, filepath.Join(home, "server"), 0)
	alice := startClient(t, addr, filepath.Join(home, "alice"), "alice")
	stop()
	waitUntil(t, "alice to notice the server went", func() bool { return !alice.Connected() })

	other, _, _ := runServerOn(t, filepath.Join(home, "other"), portOf(addr))
	alice.nudge()
	waitUntil(t, "the refusal", func() bool { return alice.KeyChange() != nil })
	change := alice.KeyChange()
	if change.Server != string(other.ID()) || change.Previous != string(srv.ID()) || change.Pinned != srv.Fingerprint().Grouped() {
		t.Fatalf("the change: %+v", change)
	}
	if other.Clients() != 0 {
		t.Fatal("the other server was enrolled with")
	}
}

func TestADialRefusesAKeyOtherThanTheAnnouncedOne(t *testing.T) {
	home := tempHome(t)
	_, addr, _ := runServerOn(t, filepath.Join(home, "server"), 0)
	store, err := chat.NewStore(filepath.Join(home, "alice"))
	if err != nil {
		t.Fatal(err)
	}
	d := New(store, nil)
	if err := d.secure(); err != nil {
		t.Fatal(err)
	}
	err = d.session(context.Background(), addr, strings.Repeat("0f", 32))
	if err == nil || !strings.Contains(err.Error(), "another key than it announced") {
		t.Fatalf("session: %v", err)
	}
	if len(d.Pins.Names()) != 0 {
		t.Fatal("a server whose key is not the announced one was pinned")
	}
}

// A spoofed announcement of the server's ID with another key does not move
// this machine off the server's own while that one is heard.
func TestASpoofedAnnouncementCannotRedirectAKnownServer(t *testing.T) {
	store, err := chat.NewStore("")
	if err != nil && store == nil {
		t.Fatal(err)
	}
	d := New(store, nil)
	if err := d.secure(); err != nil {
		t.Fatal(err)
	}
	id := chatwire.ServerID(strings.Repeat("ab", 16))
	real, _ := pinned.NewIdentity(string(id))
	fake, _ := pinned.NewIdentity(string(id))
	d.Pins.Pin(string(id), real.Fingerprint)

	d.serverAppeared(chatwire.Announcement{ID: id, Addr: "192.0.2.1:47772", Key: real.Fingerprint.String()})
	d.serverAppeared(chatwire.Announcement{ID: id, Addr: "192.0.2.66:47772", Key: fake.Fingerprint.String()})
	d.serverAppeared(chatwire.Announcement{ID: chatwire.ServerID(strings.Repeat("cd", 16)), Addr: "192.0.2.67:47772", Key: fake.Fingerprint.String()})
	if addr, key := d.serverTarget(); addr != "192.0.2.1:47772" || key != real.Fingerprint.String() {
		t.Fatalf("redirected to %s (%s)", addr, key)
	}
	// Once the server's own goes quiet, another announcement is tried (and
	// the dial then checks its key).
	d.mu.Lock()
	d.heardAt = time.Now().Add(-2 * chatwire.BeaconExpiry)
	d.mu.Unlock()
	d.serverAppeared(chatwire.Announcement{ID: id, Addr: "192.0.2.66:47772", Key: fake.Fingerprint.String()})
	if addr, _ := d.serverTarget(); addr != "192.0.2.66:47772" {
		t.Fatalf("a stale announcement was kept: %s", addr)
	}
}

func isWindows() bool { return os.PathSeparator == '\\' }
