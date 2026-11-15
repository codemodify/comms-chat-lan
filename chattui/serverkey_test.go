package chattui

import (
	"context"
	"net"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/codemodify/comms-chat-lan/chat"
	"github.com/codemodify/comms-chat-lan/chatclient"
	"github.com/codemodify/comms-chat-lan/chatclientd"
	"github.com/codemodify/comms-chat-lan/chatserver"
	"github.com/codemodify/comms-chat-lan/chatwire"
	"goframework.io/terminal-ui/uitest"
)

// runServerOn runs a whole server over the store in dir on the loopback
// interface, on port (any free one when 0), until the test ends or stop.
func runServerOn(t *testing.T, dir string, port int) (*chatserver.Server, string, func()) {
	t.Helper()
	store, err := chat.NewStore(dir)
	if err != nil {
		t.Fatal(err)
	}
	srv := chatserver.New(store, chatwire.NoDiscovery())
	srv.Host, srv.Port = "127.0.0.1", port
	if port == 0 {
		srv.Port = -1
	}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { done <- srv.Run(ctx) }()
	waitFor(t, "the server to listen", func() bool { return srv.Listen() != "" })
	_, p, _ := net.SplitHostPort(srv.Listen())
	stopped := false
	stop := func() {
		if !stopped {
			stopped = true
			cancel()
			<-done
		}
	}
	t.Cleanup(stop)
	return srv, "127.0.0.1:" + p, stop
}

func waitFor(t *testing.T, what string, ok func() bool) {
	t.Helper()
	for deadline := time.Now().Add(10 * time.Second); time.Now().Before(deadline); time.Sleep(10 * time.Millisecond) {
		if ok() {
			return
		}
	}
	t.Fatalf("timed out waiting for %s", what)
}

// The whole of it on the terminal, against real daemons: the server comes
// back with its ID and another key; the problem line and the transcript
// warn, /fingerprints shows both keys, /accept-key accepts the one shown,
// and the link comes back.
func TestTheTerminalWarnsOfAChangedServerKeyAndAccepts(t *testing.T) {
	home := t.TempDir()
	t.Setenv(chat.EnvHome, filepath.Join(home, "client"))
	t.Setenv(chat.EnvServer, "")
	serverDir := filepath.Join(home, "server")
	srv, addr, stop := runServerOn(t, serverDir, 0)

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	socket, stopClientd, err := chatclientd.StartAgainst(ctx, addr)
	if err != nil {
		t.Fatal(err)
	}
	defer stopClientd()
	cli, err := chatclient.DialWait(socket, 3*time.Second)
	if err != nil {
		t.Fatal(err)
	}
	defer cli.Close()
	connected := func() bool { st, err := cli.Status(); return err == nil && st.Connected }
	waitFor(t, "the client to enrol", connected)

	driver := uitest.NewDriver(t, uitest.Size(120, 34))
	u := New(driver.App, cli)
	// The top bar says who joined where: the nickname at the address the
	// connection reached.
	u.reloadAll()
	if got := u.joined.Text(); !strings.Contains(got, " @ 127.0.0.1") {
		t.Fatalf("the top bar says %q", got)
	}
	if !u.problem.Hidden() {
		t.Fatalf("a problem line while connected: %q", u.problem.Text())
	}
	u.submit("/fingerprints")
	st, _ := cli.Status()
	if st.ServerKey != srv.Fingerprint().Grouped() || st.Fingerprint == "" {
		t.Fatalf("Status: %q, %q", st.ServerKey, st.Fingerprint)
	}

	stop()
	waitFor(t, "the client to notice", func() bool { return !connected() })
	u.reloadKeys()
	u.drawStatus()
	if u.problem.Hidden() || !strings.Contains(u.problem.Text(), "unreachable") || strings.Contains(u.joined.Text(), "@ 127.0.0.1") {
		t.Fatalf("the server gone: top bar %q, problem line %q (hidden %v)", u.joined.Text(), u.problem.Text(), u.problem.Hidden())
	}
	if err := os.Remove(filepath.Join(serverDir, chatwire.KeyFile)); err != nil {
		t.Fatal(err)
	}
	_, p, _ := net.SplitHostPort(addr)
	port, _ := strconv.Atoi(p)
	srv2, _, _ := runServerOn(t, serverDir, port)
	waitFor(t, "the key change", func() bool { st, err := cli.Status(); return err == nil && st.KeyChange != nil })

	u.reloadKeys()
	u.drawStatus()
	if got := u.transcriptText(); !strings.Contains(got, "Warning: the server's key changed.") || !strings.Contains(got, srv2.Fingerprint().Grouped()[:14]) {
		t.Fatalf("the transcript:\n%s", got)
	}
	if !u.keyChangeShown() || !strings.Contains(u.problem.Text(), "key changed") || u.problem.Hidden() {
		t.Fatalf("the problem line does not warn: %q", u.problem.Text())
	}
	if connected() {
		t.Fatal("connected to a server with a changed key")
	}
	u.submit("/accept-key")
	waitFor(t, "the link to come back", connected)
	if got := u.transcriptText(); !strings.Contains(got, "Accepted the server's key") {
		t.Fatalf("the transcript after /accept-key:\n%s", got)
	}
	u.reloadKeys()
	if u.keyChangeShown() {
		t.Fatal("still warning after the key was accepted")
	}
	u.submit("/accept-key")
	if got := u.transcriptText(); !strings.Contains(got, "No server's key is waiting") {
		t.Fatalf("a second /accept-key said:\n%s", got)
	}
}
