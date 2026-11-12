package chatclient

import (
	"context"
	"errors"
	"path/filepath"
	"slices"
	"testing"

	"github.com/codemodify/comms-chat-lan/chat"
	"goframework.io/app-plugin/client/ensure"
)

// The user's service is asked only for the default socket, where it
// listens; clientd is told its socket either way; a ws:// clientd is not
// a front end's to start. ensure.Daemon is replaced: nothing is started,
// no service manager reached.
func TestEnsureDaemonAsksForTheRightDaemon(t *testing.T) {
	defer func() { ensureDaemon = ensure.Daemon }()
	var asked []ensure.Options
	ensureDaemon = func(_ context.Context, options ensure.Options) (ensure.Result, error) {
		asked = append(asked, options)
		return ensure.Result{}, nil
	}
	t.Setenv(chat.EnvSock, filepath.Join(t.TempDir(), "default.sock"))
	if err := EnsureDaemon(context.Background(), "", nil); err != nil {
		t.Fatal(err)
	}
	custom := filepath.Join(t.TempDir(), "custom.sock")
	if err := EnsureDaemon(context.Background(), custom, nil); err != nil {
		t.Fatal(err)
	}
	if err := EnsureDaemon(context.Background(), "ws://127.0.0.1:47774/clients", nil); err != nil {
		t.Fatal(err)
	}
	if len(asked) != 2 {
		t.Fatalf("asked %d times", len(asked))
	}
	if asked[0].Name != DaemonName || asked[0].Service == nil || !slices.Contains(asked[0].Env, chat.EnvSock+"="+chat.DefaultSocket()) {
		t.Fatalf("the default: %+v", asked[0])
	}
	if asked[1].Service != nil || !slices.Contains(asked[1].Env, chat.EnvSock+"="+custom) || asked[1].Address != Address(custom) {
		t.Fatalf("another socket: %+v", asked[1])
	}
}

// Nowhere to be found: the sentence a window shows, and starting not told.
// The socket is not the default, so no service is asked; nothing is on
// PATH or next to the test program.
func TestOpenSaysWhenClientdIsNowhere(t *testing.T) {
	t.Setenv("PATH", t.TempDir())
	socket := filepath.Join(t.TempDir(), "c.sock")
	told := false
	_, err := Open(context.Background(), Options{Address: socket}, 0, func() { told = true })
	if !errors.Is(err, ensure.ErrNotFound) || err.Error() != "comms-chat-lan-clientd not found next to this program or on PATH" {
		t.Fatalf("%v", err)
	}
	if told {
		t.Fatal("told of a start that never was")
	}
}
