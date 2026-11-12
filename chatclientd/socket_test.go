package chatclientd

import (
	"context"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/codemodify/comms-chat-lan/chat"
	"github.com/codemodify/comms-chat-lan/chatclient"
	"github.com/codemodify/comms-chat-lan/chatwire"
)

func newDaemon(t *testing.T) *Daemon {
	t.Helper()
	store, err := chat.NewStore("")
	if err != nil && store == nil {
		t.Fatal(err)
	}
	return New(store, chatwire.NoDiscovery())
}

// The socket is the daemon's authorisation boundary: our own user gets
// in, a second daemon cannot take the path over, and the file is ours
// alone.
func TestTheSocketIsOursAlone(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	socket := filepath.Join(t.TempDir(), "private", "clientd.sock")

	l, err := Listen(ctx, socket, newDaemon(t), ListenOptions{})
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()

	if runtime.GOOS != "windows" {
		st, err := os.Stat(socket)
		if err != nil {
			t.Fatal(err)
		}
		if mode := st.Mode().Perm(); mode != 0o600 {
			t.Errorf("the socket is mode %o, want 600", mode)
		}
		dir, err := os.Stat(filepath.Dir(socket))
		if err != nil {
			t.Fatal(err)
		}
		if mode := dir.Mode().Perm(); mode != 0o700 {
			t.Errorf("the socket's folder is mode %o, want 700", mode)
		}
	}

	// A second daemon on the same path is refused, and the first keeps it.
	if _, err := Listen(ctx, socket, newDaemon(t), ListenOptions{}); err == nil || !strings.Contains(err.Error(), "already serving") {
		t.Fatalf("a second listener on the same socket: %v", err)
	}

	// Our own user comes in with no token.
	cli, err := chatclient.DialWait(socket, 3*time.Second)
	if err != nil {
		t.Fatalf("our own connection was refused: %v", err)
	}
	defer cli.Close()
	if _, err := cli.Identity(); err != nil {
		t.Fatal(err)
	}
}

// Released, the lock lets the next daemon in.
func TestTheSocketCanBeTakenAgainOnceReleased(t *testing.T) {
	ctx := context.Background()
	socket := filepath.Join(t.TempDir(), "clientd.sock")
	l, err := Listen(ctx, socket, newDaemon(t), ListenOptions{})
	if err != nil {
		t.Fatal(err)
	}
	l.Close()
	l, err = Listen(ctx, socket, newDaemon(t), ListenOptions{})
	if err != nil {
		t.Fatalf("after the first let go: %v", err)
	}
	l.Close()
}
