package chatclientd

import (
	"context"
	"net"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

// The socket is the daemon's authorisation boundary: our own user gets
// in, a second daemon cannot take the path over, and the file is ours
// alone.
func TestTheSocketIsOursAlone(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	socket := filepath.Join(t.TempDir(), "private", "clientd.sock")

	ln, lock, err := listenSocket(ctx, socket)
	if err != nil {
		t.Fatal(err)
	}
	defer lock.release()
	defer ln.Close()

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
	if _, _, err := listenSocket(ctx, socket); err == nil || !strings.Contains(err.Error(), "already serving") {
		t.Fatalf("a second listener on the same socket: %v", err)
	}

	accepted := make(chan net.Conn, 1)
	go func() {
		c, err := ln.Accept()
		if err == nil {
			accepted <- c
		}
	}()
	dialled, err := net.DialTimeout("unix", socket, 3*time.Second)
	if err != nil {
		t.Fatal(err)
	}
	defer dialled.Close()
	select {
	case c := <-accepted:
		defer c.Close()
		ok, err := peerAllowed(c)
		if err != nil || !ok {
			t.Fatalf("our own connection was refused: %v %v", ok, err)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("the connection was never accepted")
	}

	// A pipe in memory has nobody to check, as a test's.
	one, other := net.Pipe()
	defer one.Close()
	defer other.Close()
	if ok, err := peerAllowed(one); err != nil || !ok {
		t.Fatalf("a pipe: %v %v", ok, err)
	}
}

// Released, the lock lets the next daemon in.
func TestTheSocketCanBeTakenAgainOnceReleased(t *testing.T) {
	ctx := context.Background()
	socket := filepath.Join(t.TempDir(), "clientd.sock")
	ln, lock, err := listenSocket(ctx, socket)
	if err != nil {
		t.Fatal(err)
	}
	ln.Close()
	lock.release()
	ln, lock, err = listenSocket(ctx, socket)
	if err != nil {
		t.Fatalf("after the first let go: %v", err)
	}
	ln.Close()
	lock.release()
}
