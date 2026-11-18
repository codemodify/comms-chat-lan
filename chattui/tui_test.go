package chattui

import (
	"context"
	"fmt"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/codemodify/comms-chat-lan/chat"
	"github.com/codemodify/comms-chat-lan/chatclient"
	"github.com/codemodify/comms-chat-lan/chatclientd"
	colors "goframework.io/terminal-colors"
	widgets "goframework.io/terminal-ui-widgets"
	ui "goframework.io/terminal-ui"
	"goframework.io/terminal-ui/uitest"
	"goframework.io/terminal/terminaltest"
)

// TestANotificationRingsTheBell: a notification from the daemon puts its
// line in the transcript and rings the terminal's bell once, with the
// line on the screen as it rings (App.Bell).
func TestANotificationRingsTheBell(t *testing.T) {
	u, cli, driver := newTestUI(t)
	if _, err := cli.JoinRoom("standup"); err != nil {
		t.Fatal(err)
	}
	driver.Start(u.Root())
	driver.App.Do(u.Start)
	driver.Wait(shows(driver, "standup"))
	u.onEvent(chat.Event{Kind: chat.EventNotify, Title: "ana", Body: "are you there?"})
	driver.Wait(func() bool { return len(driver.Bells()) > 0 })
	driver.Settle()
	if bells := driver.Bells(); len(bells) != 1 || !strings.Contains(bells[0], "ana: are you there?") {
		t.Fatalf("the bells rung: %q, want one, the notification's line on the screen", bells)
	}
}

// TestAnAuthorIsDrawnInTheirColour: a message's nick is drawn in the
// colour the peer id gives them, the window's avatar's, the same on every
// machine; the daemon's own lines name no one, in no colour.
func TestAnAuthorIsDrawnInTheirColour(t *testing.T) {
	t.Setenv(chat.EnvNick, "ana")
	u, cli, driver := newTestUI(t)
	if _, err := cli.JoinRoom("standup"); err != nil {
		t.Fatal(err)
	}
	if _, err := cli.Send(chat.RoomConv("standup"), "morning"); err != nil {
		t.Fatal(err)
	}
	self, err := cli.Identity()
	if err != nil {
		t.Fatal(err)
	}
	want, err := colors.Hex(chat.ColorForID(self.ID))
	if err != nil {
		t.Fatal(err)
	}
	if e := messageEntry(chat.Message{ID: "m", From: self.ID, FromNick: "ana", Body: "x", Sent: time.Now()}, "other", nil); e.Header[1].Color != want {
		t.Errorf("the nick's span: %+v, want the colour %v", e.Header[1], want)
	}
	if e := messageEntry(chat.Message{ID: "s", System: true, Body: "x", Sent: time.Now()}, "other", nil); len(e.Header) != 1 || !e.Header[0].Color.IsDefault() {
		t.Errorf("a line of the daemon's: %+v", e.Header)
	}
	driver.Start(u.Root())
	driver.App.Do(u.Start)
	driver.Wait(shows(driver, " me  ", "morning"))
	for y, line := range driver.Lines() {
		// ana's own line reads "me", in the theme's accent, not in her
		// id's colour (round 8: mine are marked apart from the rest)
		if at := strings.Index(line, " me  morning"); at >= 0 {
			x := len([]rune(line[:at])) + 1
			red, green, blue, _ := want.RGB()
			if got := driver.Cell(x, y).Style.Foreground; got == terminaltest.Color(fmt.Sprintf("#%02x%02x%02x", red, green, blue)) {
				t.Errorf("my own line is drawn in my id's colour %q:\n%s", got, driver.Screen())
			}
			return
		}
	}
	t.Fatalf("no line of mine:\n%s", driver.Screen())
}

// newTestUI starts a whole daemon in this process, with discovery off so
// the test never touches the real network, and points a terminal UI at it,
// in an app on a terminal in memory (uitest) that the test starts when it
// wants the loop.
func newTestUI(t *testing.T) (*UI, *chatclient.Client, *uitest.Driver) {
	t.Helper()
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
	t.Cleanup(func() {
		_ = cli.Close()
		stop()
		cancel()
	})
	driver := uitest.NewDriver(t, uitest.Size(120, 34))
	return New(driver.App, cli), cli, driver
}

// transcriptText is the pane's entries as lines of text.
func (u *UI) transcriptText() string {
	var lines []string
	for _, e := range u.entries {
		lines = append(lines, entryText(e))
	}
	return strings.Join(lines, "\n")
}

func TestTheTerminalUIShowsTheConversationItIsGiven(t *testing.T) {
	u, cli, _ := newTestUI(t)

	if _, err := cli.JoinRoom("general"); err != nil {
		t.Fatal(err)
	}
	if _, err := cli.Send(chat.RoomConv("general"), "good morning"); err != nil {
		t.Fatal(err)
	}
	u.reloadAll()

	if len(u.convs) != 2 { // #default and #general
		t.Fatalf("%d conversations in the list, want 2", len(u.convs))
	}
	u.selectConv(chat.RoomConv("general"))
	if u.currentConv() != chat.RoomConv("general") {
		t.Fatalf("the channel is not in the list: %v", u.convs)
	}
	if got := u.transcriptText(); !strings.Contains(got, "good morning") {
		t.Fatalf("the transcript does not hold the message:\n%s", got)
	}
}

// TestTheButtonsReachTheDaemon: what the slash commands did (gone: the
// owner, 2026-11-18) the window's buttons do, through clientd: a channel
// joined (the Channels header's +, Ctrl+N), a message sent, the channel
// left (its row's Leave).
func TestTheButtonsReachTheDaemon(t *testing.T) {
	u, cli, _ := newTestUI(t)

	u.joinChannel("general")
	rooms, err := cli.Rooms()
	if err != nil || len(rooms) != 2 || rooms[1].Room != "general" { // #default, then general
		t.Fatalf("joining did not join: %#v %v", rooms, err)
	}
	if u.currentConv() != chat.RoomConv("general") {
		t.Fatalf("the channel joined is not open: %v", u.currentConv())
	}
	u.submit("hello everyone")
	msgs, err := cli.Messages(chat.RoomConv("general"), 0)
	if err != nil || len(msgs) != 1 || msgs[0].Body != "hello everyone" {
		t.Fatalf("the message did not reach the daemon: %#v %v", msgs, err)
	}
	u.leaveSelected()
	if rooms, err := cli.Rooms(); err != nil || len(rooms) != 1 { // #default stays
		t.Fatalf("Leave did not leave: %#v %v", rooms, err)
	}
}

// TestASlashIsAMessage: no slash commands (the owner, 2026-11-18, strict
// parity with the window, whose composer has none): a line starting with
// / goes to the conversation as it is, as in the window.
func TestASlashIsAMessage(t *testing.T) {
	u, cli, _ := newTestUI(t)
	u.joinChannel("general")
	for _, line := range []string{"/join lobby", "/nick sam", "/quit"} {
		u.submit(line)
	}
	msgs, _ := cli.Messages(chat.RoomConv("general"), 0)
	if len(msgs) != 3 || msgs[0].Body != "/join lobby" || msgs[2].Body != "/quit" {
		t.Fatalf("the lines were not sent as messages: %#v", msgs)
	}
	if rooms, _ := cli.Rooms(); len(rooms) != 2 {
		t.Fatalf("/join acted: %#v", rooms)
	}
	if id, _ := cli.Identity(); id.Nick == "sam" {
		t.Fatal("/nick acted")
	}
	if strings.Contains(u.transcriptText(), "no such command") {
		t.Fatalf("the transcript speaks of commands:\n%s", u.transcriptText())
	}
}

// TestTheTerminalUIDrawsOnASimulatedTerminal runs the real event loop on
// uitest's terminal in memory, so the layout and the keys are exercised
// without a terminal and without touching the one the tests run in.
func TestTheTerminalUIDrawsOnASimulatedTerminal(t *testing.T) {
	u, cli, driver := newTestUI(t)
	if _, err := cli.JoinRoom("standup"); err != nil {
		t.Fatal(err)
	}
	if _, err := cli.Send(chat.RoomConv("standup"), "morning"); err != nil {
		t.Fatal(err)
	}

	driver.Start(u.Root())
	driver.App.Do(u.Start)
	driver.Wait(shows(driver, "standup", "Channels", "morning"))
	driver.Wait(u.composer.Focused)
	t.Logf("the first screen:\n%s", driver.Screen())

	// Typing in the composer and Enter sends.
	driver.Type("on my way")
	driver.Press("enter")
	driver.Wait(func() bool {
		msgs, _ := cli.Messages(chat.RoomConv("standup"), 0)
		return len(msgs) == 2 && msgs[1].Body == "on my way"
	})
	driver.Wait(shows(driver, "on my way"))

	// Settings › Keyboard puts the keys up (the window's Keyboard page;
	// no key of its own, as in the window).
	driver.App.Do(u.showHelp)
	driver.Wait(shows(driver, "Keyboard — Escape closes", "Ctrl+Q        quit (Alt+X too)"))
	// And Escape had better take it away again.
	driver.Press("escape")
	driver.Wait(func() bool { return !strings.Contains(driver.Screen(), "Keyboard — Escape closes") })
}

func shows(driver *uitest.Driver, texts ...string) func() bool {
	return func() bool {
		screen := driver.Screen()
		for _, text := range texts {
			if !strings.Contains(screen, text) {
				return false
			}
		}
		return true
	}
}

func TestHumanSizeReadsLikeASize(t *testing.T) {
	cases := map[int64]string{
		0:       "0 B",
		512:     "512 B",
		2048:    "2.0 KiB",
		5 << 20: "5.0 MiB",
		3 << 30: "3.0 GiB",
	}
	for in, want := range cases {
		if got := humanSize(in); got != want {
			t.Errorf("humanSize(%d) = %q, want %q", in, got, want)
		}
	}
}

func TestAMessageLineShowsWhetherItGotThere(t *testing.T) {
	self := chat.PeerID("aaaa")
	base := chat.Message{
		ID: "m", From: self, Mine: true, FromNick: "sam",
		Body: "hello", Sent: time.Now(),
	}
	for state, want := range map[chat.MessageState]string{
		chat.StateQueued:    "waiting",
		chat.StateSending:   "sending",
		chat.StateFailed:    "not delivered",
		chat.StateDelivered: "✓",
	} {
		m := base
		m.State = state
		if got := entryText(messageEntry(m, self, nil)); !strings.Contains(got, want) {
			t.Errorf("state %q renders as %q, want it to mention %q", state, got, want)
		}
	}
	// A message from somebody else carries no delivery mark: we cannot
	// know, and pretending would be a lie in the one place it matters.
	// Mine read "me", not my nick (round 8: marked, not right-aligned).
	if got := entryText(messageEntry(base, self, nil)); !strings.Contains(got, "me  hello") || strings.Contains(got, "sam") {
		t.Errorf("my own message is not marked as mine: %q", got)
	}
	theirs := base
	theirs.From, theirs.Mine, theirs.State = "bbbb", false, chat.StateDelivered
	if got := entryText(messageEntry(theirs, self, nil)); strings.Contains(got, "✓") {
		t.Errorf("an incoming message claims delivery: %q", got)
	}
}

// No presence (the owner, 2026-11-14): nothing in the keys list; and
// Ctrl+P is no key of the terminal's (the 2026-11-13 round).
func TestThereIsNoPresence(t *testing.T) {
	if strings.Contains(keysText, "Ctrl+P") || strings.Contains(keysText, "presence") {
		t.Error("the keys list still has Ctrl+P or presence")
	}
}

// No status bar and no menu: the top bar ends in a Settings button, whose
// dialog changes the nickname through clientd and keeps
// the terminal's own theme in its file, applied at once.
func TestSettingsFromTheTopBar(t *testing.T) {
	u, cli, driver := newTestUI(t)
	path := filepath.Join(t.TempDir(), "tui.json")
	SetPrefsFile(path)
	t.Cleanup(func() { SetPrefsFile("") })
	driver.Start(u.Root())
	driver.App.Do(u.Start)
	driver.Wait(shows(driver, "Channels"))
	if u.settingsBtn.Icon().IsZero() {
		t.Fatal("the Settings button has no icon")
	}

	done := make(chan struct{})
	driver.App.Do(func() {
		u.settingsBtn.Press()
		close(done)
	})
	driver.Wait(closed(done))
	driver.Wait(shows(driver, "Settings", "Server", "Nickname", "Theme", "About"))
	t.Logf("Settings:\n%s", driver.Screen())

	set := make(chan struct{})
	driver.App.Do(func() {
		form := u.settingsForm()
		_ = form.Item("nick").Field().SetValue("jolly-teapot")
		theme := form.Item("theme").Field().(*widgets.SelectField)
		_ = theme.SetValue("Dark")
		u.applyTheme(theme.Index())
		form.Submit()
		close(set)
	})
	driver.Wait(closed(set))
	driver.Wait(func() bool { id, err := cli.Identity(); return err == nil && id.Nick == "jolly-teapot" })
	if p, err := LoadPrefs(path); err != nil || p.Theme != "dark" {
		t.Fatalf("the theme kept: %+v %v", p, err)
	}
	driver.Wait(shows(driver, "jolly-teapot"))
}

// TestTheThemesAreLightAndDark: Light (the default) and Dark, nothing else
// (the owner, 2026-11-18); a theme no longer offered ("ansi") is Light.
func TestTheThemesAreLightAndDark(t *testing.T) {
	if len(Themes) != 2 || Themes[0].Title != "Light" || Themes[1].Title != "Dark" {
		t.Fatalf("the themes: %+v", Themes)
	}
	light := ui.LightTheme()
	for _, name := range []string{"", "ansi", "no such"} {
		if got := ThemeNamed(name); got == nil || got.Name != light.Name {
			t.Errorf("ThemeNamed(%q) is not Light", name)
		}
	}
	if ThemeNamed("dark") == nil {
		t.Fatal("no Dark")
	}
}

// closed is a condition: ch is closed.
func closed(ch chan struct{}) func() bool {
	return func() bool {
		select {
		case <-ch:
			return true
		default:
			return false
		}
	}
}

// Ctrl+, opens Settings (the owner, 2026-11-15), from the composer, and
// types nothing there; Escape closes it. The help lists it.
func TestCtrlCommaOpensSettings(t *testing.T) {
	u, _, driver := newTestUI(t)
	driver.Start(u.Root())
	driver.App.Do(u.Start)
	driver.Wait(shows(driver, "Channels"))
	driver.Wait(u.composer.Focused)
	driver.Press("ctrl+,")
	driver.Wait(shows(driver, "Settings — Escape cancels", "Nickname"))
	driver.Press("escape")
	driver.Wait(func() bool { return !strings.Contains(driver.Screen(), "Settings — Escape cancels") })
	if got := u.composer.Text(); got != "" {
		t.Fatalf("Ctrl+, typed %q into the composer", got)
	}
	if !strings.Contains(keysText, "Ctrl+,") {
		t.Error("the help does not list Ctrl+,")
	}
}

// No header over the conversation (the owner, 2026-11-15): the selected
// channel's Leave and Delete under the list (no Delete on #default), the
// new-channel prompt titled "Channel Name", Delete asks, then moves
// everyone to #default.
func TestTheChannelsButtonsAndDelete(t *testing.T) {
	u, cli, driver := newTestUI(t)
	driver.Start(u.Root())
	driver.App.Do(u.Start)
	driver.Wait(shows(driver, "Channels"))
	driver.Wait(u.composer.Focused)
	driver.Press("ctrl+n")
	driver.Wait(shows(driver, "Channel Name"))
	driver.Type("lobby")
	driver.Press("enter")
	driver.Wait(func() bool { return u.currentConv() == chat.RoomConv("lobby") })
	done := make(chan struct{})
	driver.App.Do(func() {
		if u.leaveBtn.Hidden() || u.deleteBtn.Hidden() || !u.blockBtn.Hidden() {
			t.Errorf("on #lobby: leave hidden %v, delete hidden %v, block hidden %v", u.leaveBtn.Hidden(), u.deleteBtn.Hidden(), u.blockBtn.Hidden())
		}
		u.selectConv(chat.RoomConv(chat.DefaultRoom))
		if u.leaveBtn.Hidden() || !u.deleteBtn.Hidden() {
			t.Errorf("on #default: leave hidden %v, delete hidden %v", u.leaveBtn.Hidden(), u.deleteBtn.Hidden())
		}
		u.confirmDelete(chat.DefaultRoom)
		close(done)
	})
	driver.Wait(closed(done))
	driver.Wait(shows(driver, "#default cannot be deleted"))
	if strings.Contains(driver.Screen(), " here ") && strings.Contains(driver.Screen(), "lobby   1") {
		t.Error("a header line over the conversation")
	}
	if _, err := cli.Rooms(); err != nil {
		t.Fatal(err)
	}
}

// Channels over Users (the owner, 2026-11-15, as the window's); the top
// bar's first button hides the pane and it is kept; no /who.
func TestTwoListsAndThePaneToggle(t *testing.T) {
	u, cli, driver := newTestUI(t)
	path := filepath.Join(t.TempDir(), "tui.json")
	SetPrefsFile(path)
	t.Cleanup(func() { SetPrefsFile("") })
	driver.Start(u.Root())
	driver.App.Do(u.Start)
	driver.Wait(shows(driver, "Channels", "Users", "# default"))
	done := make(chan struct{})
	driver.App.Do(func() { u.paneBtn.Press(); close(done) })
	driver.Wait(closed(done))
	driver.Wait(func() bool { return !strings.Contains(driver.Screen(), "Users") })
	if p, err := LoadPrefs(path); err != nil || !p.PaneHidden {
		t.Fatalf("hiding the pane was not kept: %+v %v", p, err)
	}
	again := make(chan struct{})
	driver.App.Do(func() { u.paneBtn.Press(); close(again) })
	driver.Wait(closed(again))
	driver.Wait(shows(driver, "Channels", "Users"))
	_ = cli
}

// Alt+W hides and shows the list, from the composer (the owner, 2026-11-16).
func TestAltWTogglesTheList(t *testing.T) {
	u, _, driver := newTestUI(t)
	driver.Start(u.Root())
	driver.App.Do(u.Start)
	driver.Wait(shows(driver, "Channels", "Users"))
	driver.Wait(u.composer.Focused)
	driver.Press("alt+w")
	driver.Wait(func() bool { return !strings.Contains(driver.Screen(), "Users") })
	driver.Press("alt+w")
	driver.Wait(shows(driver, "Channels", "Users"))
	if got := u.composer.Text(); got != "" {
		t.Fatalf("Alt+W typed %q", got)
	}
	if !strings.Contains(keysText, "Alt+W") {
		t.Error("the help lacks Alt+W")
	}
}

// The server is typed (TCP only, no discovery: the owner, 2026-11-16):
// Settings' Server refuses what is not an address.
func TestTheServerIsTypedInTheTerminal(t *testing.T) {
	u, _, _ := newTestUI(t)
	u.setServer("http://kestrel/")
	if got := u.transcriptText(); !strings.Contains(got, "only host or host:port") {
		t.Fatalf("a URL for the server:\n%s", got)
	}
	if strings.Contains(keysText, "/") && strings.Contains(keysText, "/fingerprints") {
		t.Fatal("the keys list still names a command")
	}
}
