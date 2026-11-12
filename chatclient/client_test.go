package chatclient_test

import (
	"context"
	"path/filepath"
	"testing"
	"time"

	"github.com/codemodify/comms-chat-lan/chat"
	"github.com/codemodify/comms-chat-lan/chatclient"
	"github.com/codemodify/comms-chat-lan/chatclientd"
	"github.com/codemodify/comms-chat-lan/chatwire"
)

// serve runs a client daemon on socket until the returned stop.
func serve(t *testing.T, socket string) (stop func()) {
	t.Helper()
	store, err := chat.NewStore("")
	if err != nil && store == nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	listener, err := chatclientd.Listen(ctx, socket, chatclientd.New(store, chatwire.NoDiscovery()), chatclientd.ListenOptions{})
	if err != nil {
		cancel()
		t.Fatal(err)
	}
	done := make(chan struct{})
	go func() { listener.Serve(ctx); close(done) }()
	return func() { cancel(); <-done }
}

// clientd's refusals read as clientd words them, without the API's name;
// a closed client says so; and clientd restarted under a front end is
// noticed both ways (AutoReconnect), the calls working again after.
func TestTheClient(t *testing.T) {
	socket := filepath.Join(t.TempDir(), "clientd.sock")
	stop := serve(t, socket)
	cli, err := chatclient.DialWait(socket, 3*time.Second)
	if err != nil {
		t.Fatal(err)
	}
	if err := cli.Block("nobody", true); err == nil || err.Error() != "no such peer" {
		t.Errorf("blocking nobody: %v", err)
	}
	states := make(chan bool, 4)
	cli.AutoReconnect(func(up bool) { states <- up })

	stop()
	select {
	case up := <-states:
		if up {
			t.Fatal("told up when clientd stopped")
		}
	case <-time.After(5 * time.Second):
		t.Fatal("never told clientd stopped")
	}
	if _, err := cli.Identity(); err == nil || err.Error() != "chat: not connected to comms-chat-lan-clientd" {
		t.Errorf("a call while clientd is away: %v", err)
	}
	stop = serve(t, socket)
	defer stop()
	select {
	case up := <-states:
		if !up {
			t.Fatal("told down when clientd came back")
		}
	case <-time.After(10 * time.Second):
		t.Fatal("never told clientd came back")
	}
	if _, err := cli.Identity(); err != nil {
		t.Errorf("after clientd came back: %v", err)
	}

	cli.Close()
	if _, err := cli.Identity(); err == nil || err.Error() != "chat: the client is closed" {
		t.Errorf("a closed client: %v", err)
	}
	if _, err := chatclient.DialWait(filepath.Join(t.TempDir(), "none.sock"), 300*time.Millisecond); err == nil {
		t.Error("dialled a socket nobody serves")
	}
}

// clientd answering: Open connects, starting nothing and telling nothing
// (goframework R114).
func TestOpenUsesARunningClientd(t *testing.T) {
	socket := filepath.Join(t.TempDir(), "clientd.sock")
	defer serve(t, socket)()
	told := false
	cli, err := chatclient.Open(context.Background(), chatclient.Options{Address: socket, Name: "gui"}, 3*time.Second, func() { told = true })
	if err != nil {
		t.Fatal(err)
	}
	defer cli.Close()
	if told {
		t.Fatal("told of a start with clientd running")
	}
	if _, err := cli.Identity(); err != nil {
		t.Fatal(err)
	}
}
