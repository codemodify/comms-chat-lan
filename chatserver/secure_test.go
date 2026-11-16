package chatserver

import (
	"context"
	"crypto/tls"
	"net"
	"strings"
	"sync"
	"testing"
	"time"

	"goframework.io/networking-connections/pinned"

	"github.com/codemodify/comms-chat-lan/chat"
	"github.com/codemodify/comms-chat-lan/chatwire"
)

// keys are the test clients' keys, one for each id, so a client that
// enrols twice under an id (a restart, two machines sharing an identity)
// presents the same key, as a real one does.
var keys sync.Map // chat.PeerID -> *pinned.Identity

func keyOf(id chat.PeerID) *pinned.Identity {
	if k, ok := keys.Load(id); ok {
		return k.(*pinned.Identity)
	}
	k, err := pinned.NewIdentity(string(id))
	if err != nil {
		panic(err)
	}
	actual, _ := keys.LoadOrStore(id, k)
	return actual.(*pinned.Identity)
}

// dialAs connects to the server as a client daemon does: TLS 1.3, with the
// id's key, the server's taken as it comes.
func dialAs(addr string, id chat.PeerID) (net.Conn, error) {
	return dialWith(addr, keyOf(id))
}

func dialWith(addr string, key *pinned.Identity) (net.Conn, error) {
	dialer := &net.Dialer{Timeout: 3 * time.Second}
	conn, err := tls.DialWithDialer(dialer, "tcp", addr, chatwire.ClientTLS(key, nil))
	if err != nil {
		return nil, err
	}
	return conn, nil
}

// hello says hello as id on conn and returns the server's answer.
func hello(t *testing.T, srv *testServer, conn net.Conn, id chat.PeerID) (chatwire.Frame, error) {
	t.Helper()
	_ = conn.SetDeadline(time.Now().Add(5 * time.Second))
	self := chat.Identity{ID: id, Nick: "x"}
	if err := chatwire.WriteFrame(conn, chatwire.HelloFrame(self, "box", 0, srv.ID())); err != nil {
		return chatwire.Frame{}, err
	}
	return chatwire.ReadFrame(conn)
}

func TestAPlaintextClientIsRefused(t *testing.T) {
	tempHome(t)
	srv := startServer(t)
	conn, err := net.DialTimeout("tcp", srv.addr, 3*time.Second)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	if f, err := hello(t, srv, conn, id('p')); err == nil {
		t.Fatalf("a client in the clear was answered: %+v", f)
	}
	if srv.Clients() != 0 {
		t.Fatal("a client in the clear was enrolled")
	}
}

func TestAClientsKeyIsPinnedAtItsFirstEnrolment(t *testing.T) {
	tempHome(t)
	srv := startServer(t)
	enroll(t, srv, "alice", id('a'), 0).close()
	got, ok := srv.Pins.Lookup(string(id('a')))
	if !ok || got != keyOf(id('a')).Fingerprint {
		t.Fatalf("pinned %v, %v; want alice's key", got, ok)
	}
	// Again with the same key: let in.
	enroll(t, srv, "alice", id('a'), 0)
}

func TestAnotherKeyCannotSpeakAsAnEnrolledID(t *testing.T) {
	tempHome(t)
	srv := startServer(t)
	// alice speaks before she leaves: one who never interacted is a
	// stranger, forgotten with her key as she goes (forgetIfStranger), and
	// her id is then anyone's. The impostor comes once her leaving is
	// done, so the server has decided, whatever the timing.
	alice := enroll(t, srv, "alice", id('a'), 0, "default")
	alice.send(chatwire.Frame{Type: chatwire.FrameMsg, ID: "a0", Conv: chat.RoomConv("default"), Body: "hello"})
	alice.waitForBody("hello")
	alice.close()
	waitUntil(t, "alice gone", func() bool { return srv.Clients() == 0 })
	if p, ok := srv.Store.Peer(id('a')); !ok || !p.Spoke {
		t.Fatalf("alice after she spoke and left: %+v %v", p, ok)
	}

	impostor, err := pinned.NewIdentity(string(id('a')))
	if err != nil {
		t.Fatal(err)
	}
	conn, err := dialWith(srv.addr, impostor)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	f, err := hello(t, srv, conn, id('a'))
	if err != nil {
		t.Fatal(err)
	}
	if f.Type != chatwire.FrameError || f.Code != chatwire.ErrKeyRefused || !strings.Contains(f.Reason, "another key") {
		t.Fatalf("the impostor got %+v; want an error frame, ErrKeyRefused", f)
	}
	if got, _ := srv.Pins.Lookup(string(id('a'))); got != keyOf(id('a')).Fingerprint {
		t.Fatal("the impostor's key replaced alice's")
	}
}

func TestAHelloMustNameTheCertificatesID(t *testing.T) {
	tempHome(t)
	srv := startServer(t)
	conn, err := dialAs(srv.addr, id('c'))
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	f, err := hello(t, srv, conn, id('e'))
	if err != nil {
		t.Fatal(err)
	}
	if f.Type != chatwire.FrameError || f.Code != chatwire.ErrKeyRefused {
		t.Fatalf("a hello for another id than the certificate's got %+v", f)
	}
}

func TestTheServerSpeaksTLS13WithItsKey(t *testing.T) {
	tempHome(t)
	ctx, cancel := context.WithCancel(context.Background())
	addr, s, stop, err := StartInProcess(ctx)
	if err != nil {
		cancel()
		t.Fatal(err)
	}
	t.Cleanup(func() { stop(); cancel() })
	srv := &testServer{Server: s, addr: addr}
	if srv.Fingerprint().IsZero() {
		t.Fatal("no key")
	}
	conn, err := dialAs(srv.addr, id('k'))
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	state := conn.(*tls.Conn).ConnectionState()
	if state.Version != tls.VersionTLS13 {
		t.Fatalf("TLS version %x", state.Version)
	}
	peer, err := pinned.PeerOf(state)
	if err != nil || peer.Fingerprint != srv.Fingerprint() || peer.Name != string(srv.ID()) {
		t.Fatalf("the server presented %+v, %v", peer, err)
	}
}
