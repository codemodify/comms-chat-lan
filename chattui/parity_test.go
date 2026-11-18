package chattui

import (
	"strings"
	"testing"

	"github.com/codemodify/comms-chat-lan/chat"
	widgets "goframework.io/terminal-ui-widgets"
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
	driver.Wait(shows(driver, "Ctrl+G keys and commands"))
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
	driver.Wait(shows(driver, "Ctrl+G keys and commands"))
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
