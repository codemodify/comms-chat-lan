package chatclientd

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/codemodify/comms-chat-lan/chat"
)

// Open builds the client daemon comms-chat-lan-clientd runs: the cache in
// dir (or memory, when dir is empty), the server its profile names, and
// addr (--server) over it for this run when given.
func Open(dir, addr string) (*Daemon, error) {
	store, err := chat.NewStore(dir)
	if err != nil && store == nil {
		return nil, err
	}
	d := New(store)
	d.Addr = strings.TrimSpace(addr)
	return d, err
}

// StartInProcess runs a whole client daemon — cache, link and RPC — on a
// private socket in a temporary directory, and returns the socket path
// and a stop function. It is what the tests, the screenshot tool and the
// single-process demo use; it is not how the application is normally run.
//
// It has no server set, and dials nothing until one is.
func StartInProcess(ctx context.Context) (socket string, stop func(), err error) {
	return startInProcess(ctx, "", nil)
}

// StartAgainst is StartInProcess pointed at one server address. It is how
// a test runs a whole client beside a whole server.
func StartAgainst(ctx context.Context, addr string) (socket string, stop func(), err error) {
	return startInProcess(ctx, addr, nil)
}

// StartSample runs a whole client daemon in this process over a cache
// seeded with sample data, on a private socket, with no server to talk to
// at all. The screenshot tool and the headless UI tests use it; nothing
// else should.
//
// It is also the honest demonstration of the cache: there is no server
// anywhere, and the window is still a working window over a real
// conversation.
func StartSample(ctx context.Context) (socket string, stop func(), err error) {
	return startInProcess(ctx, "", chat.SeedSample)
}

func startInProcess(ctx context.Context, addr string, seed func(*chat.Store)) (socket string, stop func(), err error) {
	dir, err := os.MkdirTemp("", "comms-chat-lan-clientd-")
	if err != nil {
		return "", nil, err
	}
	store, err := chat.NewStore(filepath.Join(dir, "data"))
	if err != nil && store == nil {
		_ = os.RemoveAll(dir)
		return "", nil, err
	}
	if seed != nil {
		seed(store)
	}
	d := New(store)
	d.Addr = addr

	socket = filepath.Join(dir, "clientd.sock")
	ctx, cancel := context.WithCancel(ctx)
	done := make(chan error, 1)
	go func() { done <- ListenAndServe(ctx, socket, d) }()

	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		if _, err := os.Stat(socket); err == nil {
			stop = func() {
				cancel()
				select {
				case <-done:
				case <-time.After(3 * time.Second):
				}
				_ = os.RemoveAll(dir)
			}
			return socket, stop, nil
		}
		select {
		case err := <-done:
			cancel()
			_ = os.RemoveAll(dir)
			if err == nil {
				err = fmt.Errorf("chat: comms-chat-lan-clientd exited before it listened")
			}
			return "", nil, err
		case <-time.After(10 * time.Millisecond):
		}
	}
	cancel()
	_ = os.RemoveAll(dir)
	return "", nil, fmt.Errorf("chat: the comms-chat-lan-clientd socket never appeared")
}
