package chattui

import (
	"context"
	"errors"
	"sync/atomic"
	"testing"
	"time"

	"github.com/codemodify/comms-chat-lan/chat"
	"github.com/codemodify/comms-chat-lan/chatclient"
	"github.com/codemodify/comms-chat-lan/chatclientd"
	"github.com/codemodify/comms-chat-lan/chatwire"
	"goframework.io/terminal-ui/uitest"
)

// The terminal's first state (goframework R114): the reason on the screen
// and Retry when clientd cannot be started, the chat once Retry connects.
// On uitest's terminal in memory; connect stands in for chatclient.Open,
// so nothing is started.
func TestTheTerminalSaysWhyClientdCannotStart(t *testing.T) {
	t.Setenv(chat.EnvHome, t.TempDir())
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	socket, stop, err := chatclientd.StartInProcess(ctx, chatwire.NoDiscovery())
	if err != nil {
		t.Fatal(err)
	}
	defer stop()

	driver := uitest.NewDriver(t, uitest.Size(120, 34))
	var fail atomic.Bool
	fail.Store(true)
	s := NewStarting(driver.App, func(starting func()) (*chatclient.Client, error) {
		if fail.Load() {
			starting()
			return nil, errors.New("comms-chat-lan-clientd not found next to this program or on PATH")
		}
		return chatclient.DialWait(socket, 3*time.Second)
	})
	driver.Start(s.Root())
	driver.App.Do(s.Start)
	driver.Wait(shows(driver, "comms-chat-lan cannot reach comms-chat-lan-clientd", "not found next to this program or on PATH", "Retry"))
	t.Logf("the failure:\n%s", driver.Screen())

	fail.Store(false)
	driver.App.Do(s.Start) // what Retry does
	driver.Wait(shows(driver, "Conversations", "Ctrl+G keys and commands"))
	if cli := s.Client(); cli == nil {
		t.Fatal("no client after Retry")
	} else {
		defer cli.Close()
	}
}
