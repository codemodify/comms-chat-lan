package chattui

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/codemodify/comms-chat-lan/chat"
	"github.com/codemodify/comms-chat-lan/chatclient"
	"github.com/codemodify/comms-chat-lan/chatclientd"
	"goframework.io/graphics-fonts/goframeworkglyphs"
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
		if !strings.Contains(keysText, key) {
			t.Errorf("the help does not list %s", key)
		}
	}
	if got := u.composer.Text(); got != "" {
		t.Fatalf("the keys typed %q into the composer", got)
	}
}

// TestAltXQuitsAndTerminalKeysAreGone (the owner, 2026-11-18): Alt+X
// quits, as every suite TUI, and Ctrl+Q, the window's; terminal-ui's
// Ctrl+C quit, Ctrl+L redraw and Ctrl+Z suspend are no keys here.
func TestAltXQuitsAndTerminalKeysAreGone(t *testing.T) {
	for _, key := range []string{"alt+x", "ctrl+q"} {
		u, _, driver := newTestUI(t)
		driver.Start(u.Root())
		driver.App.Do(u.Start)
		driver.Wait(shows(driver, "Channels"))
		driver.Wait(u.composer.Focused)
		if key == "alt+x" {
			driver.Press("ctrl+c", "ctrl+l", "ctrl+z")
			driver.Settle()
			select {
			case <-driver.App.Done():
				t.Fatal("a terminal-only key quit")
			default:
			}
			for _, name := range []string{"app.redraw", "app.suspend"} {
				if c, ok := driver.App.Command(name); ok && len(c.Keys) > 0 {
					t.Fatalf("%s still on %v", name, c.Keys)
				}
			}
		}
		driver.Press(key)
		select {
		case <-driver.App.Done():
		case <-time.After(5 * time.Second):
			t.Fatalf("%s did not quit:\n%s", key, driver.Screen())
		}
	}
}

// TestOnlyTheWindowsKeys (the owner, 2026-11-18): the terminal has the
// window's keys and no others: Ctrl+G and Ctrl+U/Ctrl+D do nothing of
// their own (the keys are Settings' Keyboard), Shift+Enter starts
// a line, Enter sends; no Files panel, no slash commands (the window has
// none). In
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
	if strings.Contains(driver.Screen(), "Keyboard — Escape closes") {
		t.Fatal("Ctrl+G opened the keys: the window has no such key")
	}
	driver.Type("one")
	driver.Press("shift+enter")
	driver.Type("two")
	driver.Settle()
	if got := u.composer.Text(); got != "one\ntwo" {
		t.Fatalf("Shift+Enter: the composer holds %q", got)
	}
	for _, gone := range []string{"/files", "/join", "Ctrl+G", "Ctrl+U", "Ctrl+C", "Ctrl+L", "Alt+Enter", "Alt+,"} {
		if strings.Contains(keysText, gone) {
			t.Errorf("the keys list still names %s", gone)
		}
	}
	driver.App.Do(u.showHelp)
	driver.Wait(shows(driver, "Keyboard — Escape closes"))
	if strings.Contains(driver.Screen(), "Alt+,") {
		t.Error("the help names Alt+, under the kitty protocol")
	}
	driver.Press("escape")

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
		driver.Wait(func() bool { return !strings.Contains(driver.Screen(), "Keyboard — Escape closes") })
		driver.Press("alt+,")
		driver.Wait(shows(driver, "Settings — Escape cancels"))
	})
}

// TestTheAttachButton: the window's attach button beside the message box
// (the owner, 2026-11-18), in the terminal: the paper clip alone, no word,
// exactly as the window's, on screen next to the composer, greyed while
// nobody else is connected to the server, as the window's; Tab reaches it
// from the composer once someone is here; pressed with someone here in a
// one-to-one conversation it asks for the path, as Ctrl+O (which stays);
// in a channel it says files go to one peer.
func TestTheAttachButton(t *testing.T) {
	u, _, driver := newTestUI(t)
	driver.Start(u.Root())
	driver.App.Do(u.Start)
	clip := driver.App.GlyphText(string(goframeworkglyphs.Paperclip)) // the clip, or its stand-in
	driver.Wait(shows(driver, "Channels", clip))
	driver.Wait(u.composer.Focused)
	if u.attachBtn.Icon().Word != string(goframeworkglyphs.Paperclip) {
		t.Error("the attach button is not the paper clip")
	}
	if strings.Contains(driver.Screen(), "Attach") {
		t.Errorf("the screen says Attach; the window's button is the clip alone:\n%s", driver.Screen())
	}
	// (driver.Wait runs the app's loop, so a Do is waited for with it)
	greyed, read := false, make(chan struct{})
	driver.App.Do(func() { greyed = !u.attachBtn.Focusable(); close(read) })
	driver.Wait(closed(read))
	if !greyed {
		t.Fatal("the attach button is on with nobody else here")
	}

	// someone here: Tab from the composer reaches the clip
	focused := make(chan struct{})
	driver.App.Do(func() {
		u.mu.Lock()
		u.online = 1
		u.mu.Unlock()
		u.drawAttach()
		u.composer.Focus()
		close(focused)
	})
	driver.Wait(closed(focused))
	driver.Press("tab")
	driver.Wait(u.attachBtn.Focused)

	// a channel open: what Ctrl+O says
	driver.App.Do(func() {
		u.mu.Lock()
		u.online = 1
		u.mu.Unlock()
		u.drawAttach()
		u.attachBtn.Press()
	})
	driver.Wait(shows(driver, "files go to one peer"))

	// a one-to-one conversation: the path asked, as Ctrl+O
	driver.App.Do(func() {
		u.mu.Lock()
		u.current = chat.DirectConv(chat.PeerID("bob"))
		u.online = 1 // set again: a reload in between counts the real peers
		u.mu.Unlock()
		u.drawAttach()
		u.attachBtn.Press()
	})
	driver.Wait(shows(driver, "Send a file: its path"))
	t.Logf("the path asked from the attach button:\n%s", driver.Screen())
	driver.Press("escape")
	driver.Wait(func() bool { return !strings.Contains(driver.Screen(), "Send a file: its path") })

	// Ctrl+O stays, and asks the same
	driver.App.Do(func() {
		u.mu.Lock()
		u.online = 1
		u.mu.Unlock()
		u.composer.Focus()
	})
	driver.Press("ctrl+o")
	driver.Wait(shows(driver, "Send a file: its path"))
}
