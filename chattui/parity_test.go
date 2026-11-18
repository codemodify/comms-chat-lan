package chattui

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/codemodify/comms-chat-lan/chat"
	"github.com/codemodify/comms-chat-lan/chatclient"
	"github.com/codemodify/comms-chat-lan/chatclientd"
	widgets "goframework.io/terminal-ui-widgets"
	"goframework.io/terminal-ui/uitest"
)

// TestSettingsHasTheWindowsMe: what the window's Settings › Me and
// Notifications hold (the owner signed the GUI off, 2026-11-16), in the
// terminal's Settings: the server with Connect and its line, the avatar
// colour, files accepted under a size, the window's four notification
// checkboxes (the desktop one among them); kept through clientd.
func TestSettingsHasTheWindowsMe(t *testing.T) {
	u, cli, driver := newTestUI(t)
	driver.Start(u.Root())
	driver.App.Do(u.Start)
	driver.Wait(shows(driver, "Channels"))
	driver.Wait(u.composer.Focused)
	driver.Press("ctrl+,")
	driver.Wait(shows(driver, "Settings — Escape cancels", "Server", "Connect", "No server set", "Avatar colour", "Accept files under (KiB)",
		"Tell me about new messages", "Put a notification on the desktop", "Only for one-to-one messages, not channels",
		"…but still when a channel message names me", "There is no account to sign in to."))
	if strings.Contains(driver.Screen(), "Compare keys…") {
		t.Error("Compare keys… shows with no key held")
	}
	t.Logf("Settings:\n%s", driver.Screen())

	set := make(chan struct{})
	driver.App.Do(func() {
		form := u.settingsForm()
		_ = form.Item("colour").Field().(*widgets.SelectField).SetValue("Teal")
		_ = form.Item("auto").Field().SetValue(512)
		_ = form.Item("notify").Field().SetValue([]string{notifyLines[0], notifyLines[1]})
		form.Submit()
		close(set)
	})
	driver.Wait(closed(set))
	driver.Wait(func() bool {
		id, err := cli.Identity()
		return err == nil && chat.ColorName(id.Color) == "Teal" && id.AutoAcceptFiles == 512*1024
	})
	driver.Wait(func() bool {
		p, err := cli.NotifyPrefs()
		return err == nil && p.Enabled && p.Desktop && !p.DirectOnly && !p.Mentions
	})
}

// TestTheWindowsKeys: the window's Ctrl+O (a file to the peer here), Ctrl+R
// (marked read) and Ctrl+Q (quit) in the terminal; the help lists them.
func TestTheWindowsKeys(t *testing.T) {
	u, _, driver := newTestUI(t)
	driver.Start(u.Root())
	driver.App.Do(u.Start)
	driver.Wait(shows(driver, "Channels"))
	driver.Wait(u.composer.Focused)
	driver.Press("ctrl+o")
	driver.Wait(shows(driver, "files go to one peer, not to a channel"))
	driver.Press("ctrl+r")
	for _, key := range []string{"Ctrl+O", "Ctrl+R", "Ctrl+Q"} {
		if !strings.Contains(helpText, key) {
			t.Errorf("the help does not list %s", key)
		}
	}
	if got := u.composer.Text(); got != "" {
		t.Fatalf("the keys typed %q into the composer", got)
	}
}

// TestOnlyTheWindowsKeys (the owner, 2026-11-18): the terminal has the
// window's keys and no others: Ctrl+G and Ctrl+U/Ctrl+D do nothing of
// their own (the help is Settings' Keys and commands), Shift+Enter starts
// a line, Enter sends; no Files panel or /files (the window has none). In
// an older terminal Alt+Enter starts a line and Alt+, opens Settings, and
// the help says so; under the kitty protocol it does not.
func TestOnlyTheWindowsKeys(t *testing.T) {
	u, _, driver := newTestUI(t)
	driver.Start(u.Root())
	driver.App.Do(u.Start)
	driver.Wait(shows(driver, "Channels"))
	driver.Wait(u.composer.Focused)
	driver.Press("ctrl+g")
	driver.Settle()
	if strings.Contains(driver.Screen(), "Keys and commands") {
		t.Fatal("Ctrl+G opened the help: the window has no such key")
	}
	driver.Type("one")
	driver.Press("shift+enter")
	driver.Type("two")
	driver.Settle()
	if got := u.composer.Text(); got != "one\ntwo" {
		t.Fatalf("Shift+Enter: the composer holds %q", got)
	}
	for _, gone := range []string{"/files", "Ctrl+G", "Ctrl+U", "Alt+Enter", "Alt+,"} {
		if strings.Contains(helpText, gone) {
			t.Errorf("the help still names %s", gone)
		}
	}
	driver.App.Do(u.showHelp)
	driver.Wait(shows(driver, "Keys and commands"))
	if strings.Contains(driver.Screen(), "Alt+,") {
		t.Error("the help names Alt+, under the kitty protocol")
	}
	driver.Press("escape")
	driver.App.Do(func() { u.submit("/files") })
	driver.Settle()
	if strings.Contains(driver.Screen(), "No files have been offered") {
		t.Error("/files still lists the transfers")
	}

	t.Run("older terminal", func(t *testing.T) {
		t.Setenv(chat.EnvHome, t.TempDir())
		ctx, cancel := context.WithCancel(context.Background())
		socket, stop, err := chatclientd.StartInProcess(ctx)
		if err != nil {
			cancel()
			t.Fatal(err)
		}
		cli, err := chatclient.DialWait(socket, 3*time.Second)
		if err != nil {
			stop()
			cancel()
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = cli.Close(); stop(); cancel() })
		driver := uitest.NewDriver(t, uitest.Size(120, 34), uitest.Legacy())
		u := New(driver.App, cli)
		driver.Start(u.Root())
		driver.App.Do(u.Start)
		driver.Wait(shows(driver, "Channels"))
		driver.Wait(u.composer.Focused)
		driver.Type("one")
		driver.Press("alt+enter")
		driver.Type("two")
		driver.Settle()
		if got := u.composer.Text(); got != "one\ntwo" {
			t.Fatalf("Alt+Enter: the composer holds %q", got)
		}
		driver.App.Do(u.showHelp)
		driver.Wait(shows(driver, "Alt+Enter", "Alt+,"))
		driver.Press("escape")
		driver.Wait(func() bool { return !strings.Contains(driver.Screen(), "Keys and commands") })
		driver.Press("alt+,")
		driver.Wait(shows(driver, "Settings — Escape cancels"))
	})
}
