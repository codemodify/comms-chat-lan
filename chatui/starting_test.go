package chatui

import (
	"context"
	"errors"
	"sync/atomic"
	"testing"
	"time"

	"github.com/codemodify/comms-chat-lan/chat"
	"github.com/codemodify/comms-chat-lan/chatclient"
	"github.com/codemodify/comms-chat-lan/chatclientd"
	ui "goframework.io/desktop-ui"
	"goframework.io/desktop-ui/platform"
)

// The window's first state (goframework R114): "Starting …" while clientd
// is started, the reason and Retry when that fails, the chat once Retry
// connects. Offscreen; connect stands in for chatclient.Open, so nothing
// is started.
func TestTheWindowSaysWhyClientdCannotStart(t *testing.T) {
	t.Setenv(chat.EnvHome, t.TempDir())
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	t.Setenv(platform.EnvBackend, "offscreen")
	t.Setenv(platform.EnvTray, "stub")
	t.Setenv(platform.EnvNotify, "off")

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	socket, stop, err := chatclientd.StartSample(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer stop()

	a := ui.New(ui.Options{Headless: true})
	w, err := a.NewWindow(platform.WindowOptions{Title: "Chat", Width: 1100, Height: 720, Headless: true})
	if err != nil {
		t.Fatal(err)
	}
	defer w.Close()

	var fail atomic.Bool
	fail.Store(true)
	started := make(chan struct{})
	s := Start(a, w, func(starting func()) (*chatclient.Client, error) {
		if fail.Load() {
			starting()
			a.DrainPosted() // the window says "Starting" before the answer
			close(started)
			return nil, errors.New("comms-chat-lan-clientd not found next to this program or on PATH")
		}
		return chatclient.DialWait(socket, 3*time.Second)
	})
	<-started
	if got := s.Status(); got != "Starting comms-chat-lan-clientd…" {
		t.Errorf("while starting: %q", got)
	}
	s.Wait()
	a.DrainPosted()
	a.PumpOnce()
	if s.Status() != "comms-chat-lan cannot reach comms-chat-lan-clientd" || s.Detail() != "comms-chat-lan-clientd not found next to this program or on PATH" || !s.Retrying() {
		t.Fatalf("failed: %q %q retry %v", s.Status(), s.Detail(), s.Retrying())
	}
	if s.Client() != nil {
		t.Fatal("a client from a failure")
	}

	fail.Store(false)
	s.retry.OnClick()
	if s.Retrying() {
		t.Fatal("Retry offered while trying again")
	}
	s.Wait()
	a.DrainPosted()
	a.PumpOnce()
	cli := s.Client()
	if cli == nil {
		t.Fatal("no client after Retry")
	}
	defer cli.Close()
	if w.Content() == s.root {
		t.Fatal("the window still shows the starting state")
	}
}
