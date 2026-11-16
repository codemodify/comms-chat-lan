package chatui

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/codemodify/comms-chat-lan/chat"
	"github.com/codemodify/comms-chat-lan/chatclient"
	"github.com/codemodify/comms-chat-lan/chatclientd"
	ui "goframework.io/desktop-ui"
	_ "goframework.io/desktop-ui-themes-adwaita" // the three looks TestTheWindowPaintsInVeryDifferentThemes paints in
	_ "goframework.io/desktop-ui-themes-breeze"
	_ "goframework.io/desktop-ui-themes-win95"
	widgets "goframework.io/desktop-ui-widgets"
	"goframework.io/desktop-ui/a11y"
	"goframework.io/desktop-ui/platform"
	"goframework.io/desktop-ui/style"
	"goframework.io/desktop-ui/widget"
	"goframework.io/graphics-paint2d"
)

// These tests build the real window offscreen. They never open anything on
// the desktop they are running on: the application and the window are both
// headless, the daemon they talk to lives in this process on a private
// socket with discovery off, and tools/testenv.sh takes the display and
// the session bus away as well.

// openWindow is a whole application: a seeded daemon, a headless window
// and the real content.
func openWindow(t *testing.T, look style.LookAndFeel) (*ui.Application, *ui.Window, *chatclient.Client) {
	t.Helper()
	t.Setenv(chat.EnvHome, t.TempDir())
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	// Offscreen whatever the environment says, and no tray item, which
	// would keep the loop alive and reach for a session bus.
	t.Setenv(platform.EnvBackend, "offscreen")
	t.Setenv(platform.EnvTray, "stub")
	t.Setenv(platform.EnvNotify, "off")

	ctx, cancel := context.WithCancel(context.Background())
	socket, stop, err := chatclientd.StartSample(ctx)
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

	a := ui.New(ui.Options{Look: look, Headless: true})
	w, err := a.NewWindow(platform.WindowOptions{
		Title: "Chat", Width: 1100, Height: 720, Headless: true,
	})
	if err != nil {
		_ = cli.Close()
		stop()
		cancel()
		t.Fatal(err)
	}
	w.SetContent(Open(a, w, cli))
	a.PumpOnce()
	sessionOfWindow(w).DrainDaemonEvents()
	a.PumpOnce()

	t.Cleanup(func() {
		w.Close()
		_ = cli.Close()
		stop()
		cancel()
	})
	return a, w, cli
}

func TestTheWindowIsAccessible(t *testing.T) {
	a, w, _ := openWindow(t, style.DarkLook())
	a.PumpOnce()

	tree := w.AccessibleTree()
	var problems []string
	for _, p := range a11y.Check(tree) {
		problems = append(problems, p.String())
	}
	if len(problems) > 0 {
		t.Fatalf("%d accessibility problems:\n%s", len(problems), strings.Join(problems, "\n"))
	}

	// The three things a screen reader has to find in a chat window: the
	// conversation list, the transcript and the composer.
	var lists, fields, menus int
	var named []string
	tree.Walk(func(n *a11y.Node) bool {
		switch n.Role {
		case a11y.RoleList:
			lists++
			named = append(named, n.Name)
		case a11y.RoleTextField:
			fields++
			named = append(named, n.Name)
		case a11y.RoleMenuBar:
			menus++
		}
		return true
	})
	// No menu bar (the owner, 2026-11-14): the title bar's buttons and
	// Settings instead.
	if lists < 3 || fields < 1 || menus != 0 {
		t.Fatalf("lists %d, text fields %d, menu bars %d; named: %v", lists, fields, menus, named)
	}
	joined := strings.Join(named, "|")
	for _, want := range []string{"Channels", "Users", "Messages", "Message"} {
		if !strings.Contains(joined, want) {
			t.Errorf("nothing in the tree is named %q; names are %v", want, named)
		}
	}
}

// Every message in the transcript is an accessible item, so a screen
// reader can walk the conversation rather than being told "list".
func TestEveryMessageIsAnAccessibleItem(t *testing.T) {
	a, w, cli := openWindow(t, style.DarkLook())
	msgs, err := cli.Messages(chat.RoomConv("general"), 0)
	if err != nil {
		t.Fatal(err)
	}
	if len(msgs) == 0 {
		t.Fatal("the sample store has no messages")
	}
	sessionOf(t, w).selectConv(chat.RoomConv("general"))
	a.PumpOnce()

	var items []string
	w.AccessibleTree().Walk(func(n *a11y.Node) bool {
		if n.Role == a11y.RoleListItem && strings.Contains(n.Name, ":") {
			items = append(items, n.Name)
		}
		return true
	})
	found := false
	for _, it := range items {
		if strings.Contains(it, "build machine") {
			found = true
		}
	}
	if !found {
		t.Fatalf("no accessible item carries a message body; got %d items:\n%s",
			len(items), strings.Join(items, "\n"))
	}
}

// The window has to be right in wildly different theme packs, not just in
// the one the author happened to run. These three are about as far apart
// as the toolkit goes: a 1995 bevelled pack, a modern KDE one and a
// modern GNOME one.
func TestTheWindowPaintsInVeryDifferentThemes(t *testing.T) {
	for _, theme := range []string{"win95", "breeze", "adwaita"} {
		theme := theme
		t.Run(theme, func(t *testing.T) {
			t.Setenv(style.ThemeEnv, theme)
			a, w, _ := openWindow(t, nil)
			a.PumpOnce()

			if got := a.Look().Name(); got == "" {
				t.Fatalf("no look resolved for %s", theme)
			}
			// The accessibility audit is a layout audit too: an
			// interactive control with an empty box is one a theme's
			// metrics collapsed.
			if problems := a11y.Check(w.AccessibleTree()); len(problems) > 0 {
				var lines []string
				for _, p := range problems {
					lines = append(lines, p.String())
				}
				t.Fatalf("%s: %s", theme, strings.Join(lines, "\n"))
			}

			path := filepath.Join(t.TempDir(), theme+".png")
			if err := w.WritePNG(path); err != nil {
				t.Fatal(err)
			}
			st, err := os.Stat(path)
			if err != nil {
				t.Fatal(err)
			}
			if st.Size() < 2000 {
				t.Fatalf("%s: the frame is %d bytes; the window probably painted nothing", theme, st.Size())
			}
		})
	}
}

func TestTheWindowShowsTheConversationAndSends(t *testing.T) {
	a, w, cli := openWindow(t, style.DarkLook())
	s := sessionOf(t, w)

	// The sample store has a room and a direct conversation.
	if s.channelList.Count+s.userList.Count < 2 {
		t.Fatalf("%d conversations in the sidebar, want at least 2", s.channelList.Count+s.userList.Count)
	}
	s.selectConv(chat.RoomConv("general"))
	a.PumpOnce()
	if s.script.Len() == 0 {
		t.Fatal("the transcript is empty")
	}

	s.composer.SetText("on my way")
	s.send()
	s.DrainDaemonEvents()
	a.PumpOnce()

	msgs, err := cli.Messages(chat.RoomConv("general"), 0)
	if err != nil {
		t.Fatal(err)
	}
	last := msgs[len(msgs)-1]
	if last.Body != "on my way" {
		t.Fatalf("the daemon's last message is %q", last.Body)
	}
	if s.composer.Text != "" {
		t.Fatalf("the composer still holds %q after sending", s.composer.Text)
	}
}

// A file offer is never accepted silently: the strip with Accept and
// Decline on it is the only way one lands on disk.
func TestAFileOfferPutsUpAnAcceptStrip(t *testing.T) {
	a, w, _ := openWindow(t, style.DarkLook())
	s := sessionOf(t, w)

	conv := chat.DirectConv("11112222333344445555666677778888")
	s.selectConv(conv)
	a.PumpOnce()
	if s.offerBar.Visible() {
		t.Fatal("the accept strip is up with no offer waiting")
	}

	s.onEvent(chat.Event{
		Kind: chat.EventTransfer, Conv: conv,
		Transfer: &chat.Transfer{
			ID: "t1", Conv: conv, Peer: "11112222333344445555666677778888",
			Name: "rack-1.jpg", Size: 1 << 20, Incoming: true,
			State: chat.TransferIncoming, At: time.Now(),
		},
	})
	s.DrainDaemonEvents()
	a.PumpOnce()
	if !s.offerBar.Visible() {
		t.Fatal("an incoming offer did not put the accept strip up")
	}
	if !strings.Contains(s.offerText.Text, "rack-1.jpg") {
		t.Fatalf("the strip says %q", s.offerText.Text)
	}
}

// Nothing in this window may be reachable only with a mouse.
func TestTheWholeWindowIsReachableFromTheKeyboard(t *testing.T) {
	_, w, _ := openWindow(t, style.DarkLook())
	s := sessionOf(t, w)

	want := map[widget.Component]string{
		s.composer:    "the composer",
		s.channelList: "the channels' list",
		s.userList:    "the users' list",
		s.script:      "the transcript",
		s.sendBtn:     "the send button",
		s.attachBtn:   "the attach button",
		s.joinBtn:     "the title bar's Join a room",
		s.paneBtn:     "the title bar's pane toggle",
		s.settingsBtn: "the title bar's Settings",
	}
	for _, c := range widget.Focusables(w.Content()) {
		delete(want, c)
	}
	for _, c := range widget.Focusables(s.head) {
		delete(want, c)
	}
	for _, name := range want {
		t.Errorf("%s cannot take the keyboard focus", name)
	}
}

// The buttons are icons, each named for a tip and a screen reader.
func TestTheButtonsAreNamedIcons(t *testing.T) {
	_, w, _ := openWindow(t, style.DarkLook())
	s := sessionOf(t, w)
	for _, b := range []*widgets.IconButton{s.sendBtn, s.attachBtn, s.joinBtn, s.paneBtn, s.settingsBtn,
		s.acceptBtn, s.declineBt, s.leaveBtn, s.deleteBtn, s.blockBtn} {
		if b.Icon == style.IconNone || strings.TrimSpace(b.Action) == "" || strings.TrimSpace(b.Tip) == "" {
			t.Errorf("an icon button with icon %v, name %q, tip %q", b.Icon, b.Action, b.Tip)
		}
	}
}

// No menu: the shortcuts the menus carried still work from the composer.
func TestTheMenusShortcutsWorkWithoutAMenu(t *testing.T) {
	a, w, _ := openWindow(t, style.DarkLook())
	s := sessionOf(t, w)
	s.composer.RequestFocus()
	a.PumpOnce()
	w.Inject(platform.Event{Kind: platform.EventKeyDown, Key: platform.KeyN, Mods: platform.ModCtrl})
	w.Inject(platform.Event{Kind: platform.EventKeyUp, Key: platform.KeyN, Mods: platform.ModCtrl})
	a.PumpOnce()
	if w.Overlay() == nil {
		t.Fatal("Ctrl+N did not open Join a room")
	}
}

// The title bar says who joined where: the nickname at the server's
// address, and the window's title says it too.
func TestTheTitleBarSaysWhoJoinedWhere(t *testing.T) {
	a, w, _ := openWindow(t, style.DarkLook())
	s := sessionOf(t, w)
	s.mu.Lock()
	s.self.Nick = "wobbly-otter"
	s.server, s.connected, s.serverIP, s.serverAt = "jolly-lantern (192.168.1.20:47770)", true, "192.168.1.20", "192.168.1.20:47770"
	s.mu.Unlock()
	// nick@server:port/where: a channel, a user, nothing open
	s.selectConv(chat.RoomConv("general"))
	s.drawStatus()
	a.PumpOnce()
	if s.joinedText != "wobbly-otter@192.168.1.20:47770/#general" || w.Title() != s.joinedText {
		t.Fatalf("on #general the title is %q (window %q)", s.joinedText, w.Title())
	}
	s.selectConv(chat.DirectConv("11112222333344445555666677778888"))
	if s.joinedText != "wobbly-otter@192.168.1.20:47770/nadia" {
		t.Fatalf("with nadia the title is %q", s.joinedText)
	}
	s.mu.Lock()
	s.current = ""
	s.mu.Unlock()
	s.drawStatus()
	if s.joinedText != "wobbly-otter@192.168.1.20:47770" {
		t.Fatalf("with nothing open the title is %q", s.joinedText)
	}
	if s.problemBar.Visible() {
		t.Fatalf("a problem strip while connected: %q", s.problemText.Text)
	}

	// The server gone: the strip says so, with clientd's reason.
	s.mu.Lock()
	s.connected, s.serverIP, s.note = false, "", "server: connection refused"
	s.mu.Unlock()
	s.drawStatus()
	a.PumpOnce()
	if !s.problemBar.Visible() || !strings.Contains(s.problemText.Text, "unreachable") || !strings.Contains(s.problemText.Text, "connection refused") {
		t.Fatalf("the strip: visible %v, %q", s.problemBar.Visible(), s.problemText.Text)
	}
	// clientd gone.
	s.mu.Lock()
	s.daemonUp = false
	s.mu.Unlock()
	s.drawStatus()
	if !strings.Contains(s.problemText.Text, "not answering") {
		t.Fatalf("the strip with clientd gone: %q", s.problemText.Text)
	}
}

// Settings has every page the menus led to, and the theme picked there is
// the window's own.
func TestSettingsHasWhatTheMenusHad(t *testing.T) {
	a, w, _ := openWindow(t, style.DarkLook())
	s := sessionOf(t, w)
	SetThemeFile(filepath.Join(t.TempDir(), "theme.json"))
	t.Cleanup(func() { SetThemeFile("") })
	s.settingsBtn.OnClick()
	a.PumpOnce()
	if s.settings == nil || w.Overlay() == nil {
		t.Fatal("the Settings button opened nothing")
	}
	var titles []string
	titles = append(titles, s.settings.Bar().Titles...)
	if got := strings.Join(titles, ","); got != "Me,Notifications,Appearance,Keyboard,About" {
		t.Fatalf("Settings' pages: %s", got)
	}
	s.closeOverlay(nil)
	s.showSettings(tabAbout)
	a.PumpOnce()
	if s.settings.Selected() != tabAbout {
		t.Fatalf("Settings opened at page %d, want About", s.settings.Selected())
	}
}

// A message's entry says who and when over the words, says whether one of
// ours got there (in the danger tone when it did not), and the app's own
// lines have no header and no avatar.
func TestAMessageEntrySaysWhoWhenAndWhetherItGotThere(t *testing.T) {
	tr := newTranscript()
	sent := time.Date(2026, 11, 10, 9, 41, 0, 0, time.Local)
	mine := tr.entryOf(chat.Message{ID: "m1", FromNick: "sam", Body: "on my way", Sent: sent, Mine: true, State: chat.StateFailed})
	// my own: at the right (Mine), no name, the time and whether it got
	// there (the owner, 2026-11-16)
	if !mine.Mine || len(mine.Header) != 1 || strings.Contains(mine.Header[0].Text, "sam") {
		t.Fatalf("header %+v (mine %v)", mine.Header, mine.Mine)
	}
	if !strings.Contains(mine.Header[0].Text, "09:41") || !strings.Contains(mine.Header[0].Text, "not delivered") ||
		mine.Header[0].Tone != widgets.ToneDanger {
		t.Fatalf("meta %+v", mine.Header[0])
	}
	if len(mine.Body) != 1 || mine.Body[0].Spans[0].Text != "on my way" {
		t.Fatalf("body %+v", mine.Body)
	}
	theirs := tr.entryOf(chat.Message{ID: "m2", FromNick: "nadia", Body: "ok", Sent: sent, State: chat.StateDelivered})
	if theirs.Mine || theirs.Header[0].Text != "nadia" {
		t.Fatalf("somebody else's: %+v", theirs)
	}
	if strings.Contains(theirs.Header[1].Text, "delivered") {
		t.Fatalf("somebody else's message claims %q", theirs.Header[1].Text)
	}
	system := tr.entryOf(chat.Message{ID: "m3", Body: "nadia joined", System: true})
	if len(system.Header) != 0 || system.Body[0].Spans[0].Tone != widgets.ToneMuted {
		t.Fatalf("system line %+v", system)
	}
}

func TestInitialsAreOneOrTwoLetters(t *testing.T) {
	cases := map[string]string{
		"sam":          "S",
		"nadia kovacs": "NK",
		"":             "?",
		"éa":           "É",
	}
	for in, want := range cases {
		if got := initials(in); got != want {
			t.Errorf("initials(%q) = %q, want %q", in, got, want)
		}
	}
}

// sessionOf digs the session out of the window. The package exports a
// component, not a struct, so the tests reach the state through the tree
// the way the toolkit does.
func sessionOf(t *testing.T, w *ui.Window) *session {
	t.Helper()
	s := sessionOfWindow(w)
	if s == nil {
		t.Fatalf("the window's content is %T, not the shortcut root", w.Content())
	}
	return s
}

func sessionOfWindow(w *ui.Window) *session {
	root, ok := w.Content().(*shortcutRoot)
	if !ok {
		return nil
	}
	return root.session
}

// Ctrl+P is no key of the window's (the 2026-11-13 round): the Keyboard
// page does not list it.
func TestPreferencesHasNoCtrlP(t *testing.T) {
	if strings.Contains(keysText, "Ctrl+P") {
		t.Error("the Keyboard page still lists Ctrl+P")
	}
}

// Ctrl+, opens Settings (the owner, 2026-11-15), from the composer too;
// the Keyboard page and the gear's tip say so.
func TestCtrlCommaOpensSettings(t *testing.T) {
	a, w, _ := openWindow(t, style.DarkLook())
	s := sessionOf(t, w)
	s.composer.RequestFocus()
	a.PumpOnce()
	w.Inject(platform.Event{Kind: platform.EventKeyDown, Key: platform.KeyComma, Mods: platform.ModCtrl})
	w.Inject(platform.Event{Kind: platform.EventKeyUp, Key: platform.KeyComma, Mods: platform.ModCtrl})
	a.PumpOnce()
	if w.Overlay() == nil || s.settings == nil || s.settings.Selected() != tabMe {
		t.Fatal("Ctrl+, did not open Settings at Me")
	}
	if s.composer.Text != "" {
		t.Fatalf("Ctrl+, typed into the composer: %q", s.composer.Text)
	}
	if !strings.Contains(keysText, "Ctrl+,        Settings") || !strings.Contains(s.settingsBtn.Tip, "(Ctrl+,)") {
		t.Fatalf("Keyboard page or tip lacks Ctrl+,: tip %q", s.settingsBtn.Tip)
	}
}

// With nobody else connected the attach button is greyed, its tip saying
// why, and Ctrl+O says it too; and the title bar is the joined line alone.
func TestAttachWaitsForSomebodyToSendTo(t *testing.T) {
	a, w, _ := openWindow(t, style.DarkLook())
	s := sessionOf(t, w)
	if !s.attachBtn.Enabled() {
		t.Fatal("attach is greyed with people connected (the sample's two)")
	}
	s.mu.Lock()
	for id, p := range s.peers {
		p.Connected = false
		s.peers[id] = p
	}
	s.mu.Unlock()
	s.drawStatus()
	a.PumpOnce()
	if s.attachBtn.Enabled() || s.attachBtn.Tip != noOneToSendTo {
		t.Fatalf("attach with nobody here: enabled %v, tip %q", s.attachBtn.Enabled(), s.attachBtn.Tip)
	}
	s.attach()
	a.PumpOnce()
	if w.Overlay() == nil {
		t.Fatal("Ctrl+O's attach said nothing")
	}
	if strings.Contains(s.joinedText, "here") || strings.Contains(s.joinedText, "known") {
		t.Fatalf("the title bar counts people: %q", s.joinedText)
	}
}

// No header over the conversation (the owner, 2026-11-15): a channel's
// Leave and Delete, a peer's Block, are in its row of the list, on the
// hovered row, else the selected; #default has no Delete; the new-channel
// dialog is its title, the field and the buttons.
func TestNoHeaderAndTheRowsActions(t *testing.T) {
	a, w, _ := openWindow(t, style.DarkLook())
	s := sessionOf(t, w)
	var texts []string
	widget.Walk(w.Content(), func(c widget.Component) {
		if l, ok := c.(*widgets.Label); ok && l.Visible() && l != s.typingLine {
			texts = append(texts, l.Text)
		}
	})
	for _, t2 := range texts {
		if strings.Contains(t2, "in the room") || strings.Contains(t2, "Pick somebody") {
			t.Fatalf("a header line is still there: %q", t2)
		}
	}
	rowOf := func(conv chat.ConversationID) int {
		s.mu.Lock()
		defer s.mu.Unlock()
		for i, c := range s.convs {
			if c.ID == conv {
				return i
			}
		}
		return -1
	}
	s.selectConv(chat.RoomConv("general"))
	a.PumpOnce()
	s.drawRowActions()
	if s.channelRows.target != rowOf(chat.RoomConv("general")) || !s.deleteBtn.Visible() || s.userRows.target != -1 {
		t.Fatalf("on #general: target %d, delete %v, users' strip on %d", s.channelRows.target, s.deleteBtn.Visible(), s.userRows.target)
	}
	if s.leaveBtn.Action != "Leave #general" || !strings.HasPrefix(s.deleteBtn.Action, "Delete #general") {
		t.Fatalf("named %q, %q", s.leaveBtn.Action, s.deleteBtn.Action)
	}
	// Hovering another row moves the strip there: #default has no Delete.
	def := rowOf(chat.RoomConv(chat.DefaultRoom))
	if def < 0 {
		t.Fatal("no #default in the list")
	}
	r := s.channelList.RowRect(def)
	s.channelList.MouseMove(widget.MouseEvent{Pos: paint2d.Pt(r.Min.X+4, r.Min.Y+r.Dy()/2)})
	if s.channelRows.target != def || s.deleteBtn.Visible() {
		t.Fatalf("on #default: target %d, delete %v", s.channelRows.target, s.deleteBtn.Visible())
	}
	s.channelList.MouseExit()
	if s.channelRows.target != rowOf(chat.RoomConv("general")) {
		t.Fatalf("the pointer gone: the strip is on %d, want the selected row", s.channelRows.target)
	}
	// A peer's row: Block.
	s.selectConv(chat.DirectConv("11112222333344445555666677778888"))
	s.drawRowActions()
	if s.userRows.target < 0 || s.channelRows.target != -1 || !strings.HasPrefix(s.blockBtn.Action, "Block nadia") {
		t.Fatalf("on nadia: users' strip on %d, channels' on %d, %q", s.userRows.target, s.channelRows.target, s.blockBtn.Action)
	}
	// The new-channel dialog: "Channel Name", the field, Cancel and Join.
	s.promptJoinRoom()
	a.PumpOnce()
	var shown []string
	widget.Walk(w.Overlay(), func(c widget.Component) {
		if l, ok := c.(*widgets.Label); ok && l.Visible() && strings.TrimSpace(l.Text) != "" {
			shown = append(shown, l.Text)
		}
	})
	if strings.Join(shown, "|") != "" {
		t.Fatalf("words in the dialog besides its title and buttons: %q", shown)
	}
}

// The title bar (the owner, 2026-11-15): the pane toggle first, New channel
// and Settings last, no Who is here; the toggle hides the left pane (the
// conversation then has the whole width) and it is remembered; two lists,
// channels over users, everyone known in Users.
func TestTheTitleBarAndThePane(t *testing.T) {
	a, w, _ := openWindow(t, style.DarkLook())
	s := sessionOf(t, w)
	prefs := filepath.Join(t.TempDir(), "gui.json")
	SetPrefsFile(prefs)
	t.Cleanup(func() { SetPrefsFile("") })
	var order []string
	widget.Walk(s.head, func(c widget.Component) {
		if b, ok := c.(*widgets.IconButton); ok {
			order = append(order, b.Action)
		}
	})
	// all three at the end, the toggle just before New channel (2026-11-16)
	// the toggle and Settings at the end; New channel is in the Channels
	// header (2026-11-16)
	if len(order) != 2 || order[0] != s.paneBtn.Action || order[1] != s.settingsBtn.Action || s.joinBtn.Parent() == nil || s.joinBtn.Parent().Parent() != s.channelRows.Parent() {
		t.Fatalf("the title bar's buttons: %q", order)
	}
	if s.channelList.Count < 2 || s.userList.Count != 2 { // #default, #general; nadia and theo
		t.Fatalf("channels %d, users %d", s.channelList.Count, s.userList.Count)
	}
	if got := s.userLabel(0); !strings.HasSuffix(got, ", connected") && !strings.Contains(got, ", connected,") {
		t.Fatalf("a connected user's row: %q", got)
	}
	// a user with history and not connected: gray; one with neither: no dot
	s.mu.Lock()
	for i := s.nChannels; i < len(s.convs); i++ {
		s.convs[i].Connected = false
	}
	s.convs[s.nChannels].Last = "earlier"
	s.convs[s.nChannels+1].Last = ""
	s.mu.Unlock()
	if _, st, _, _ := s.userAt(0); st != userHistory || !strings.Contains(s.userLabel(0), ", not connected") {
		t.Fatalf("a user with history: %v %q", st, s.userLabel(0))
	}
	if _, st, _, _ := s.userAt(1); st != userUnknown || strings.Contains(s.userLabel(1), "connected") {
		t.Fatalf("a user with neither: %v %q", st, s.userLabel(1))
	}
	s.reloadConvs()
	s.togglePane()
	a.PumpOnce()
	if !s.paneHidden || s.split.Parent() != nil || s.right.Parent() != s.body || !strings.HasPrefix(s.paneBtn.Action, "Show") {
		t.Fatalf("hidden: %v, split in the tree %v, button %q", s.paneHidden, s.split.Parent() != nil, s.paneBtn.Action)
	}
	if !loadGUIPrefs().PaneHidden {
		t.Fatal("hiding the pane was not kept")
	}
	// the floor: the conversation alone, a small window (2026-11-16)
	if mw, mh := w.MinSize(); mw != minConversationW || mh != minWindowH {
		t.Fatalf("the minimum with the list hidden: %vx%v", mw, mh)
	}
	if s.right.Bounds().Dx() < w.Content().Bounds().Dx()-2 {
		t.Fatalf("the conversation is %v wide in a %v window", s.right.Bounds().Dx(), w.Content().Bounds().Dx())
	}
	s.togglePane()
	a.PumpOnce()
	if s.paneHidden || s.split.Parent() != s.body || s.right.Parent() != s.split || loadGUIPrefs().PaneHidden {
		t.Fatal("the pane did not come back")
	}
	if mw, _ := w.MinSize(); mw != minConversationW+minListW {
		t.Fatalf("the minimum with the list shown: %v", mw)
	}
	if !s.paneBtn.Checked || s.paneBtn.Icon != style.IconLayout {
		t.Fatal("the toggle is not the sidebar icon, latched while the list shows")
	}
	// shown in a window narrowed to the floor while hidden: the window
	// grows to the list's floor, nothing squeezed under it
	s.togglePane()
	a.PumpOnce()
	w.SetSize(minConversationW, minWindowH)
	a.PumpOnce()
	s.togglePane()
	a.PumpOnce()
	a.PumpOnce()
	if gw, gh := w.Size(); gw < minConversationW+minListW || gh < minWindowH {
		t.Fatalf("the list shown in a %vx%v window", gw, gh)
	}
}

// Alt+W hides and shows the list, from the composer (the owner, 2026-11-16).
func TestAltWTogglesTheList(t *testing.T) {
	a, w, _ := openWindow(t, style.DarkLook())
	s := sessionOf(t, w)
	s.composer.RequestFocus()
	a.PumpOnce()
	press := func() {
		w.Inject(platform.Event{Kind: platform.EventKeyDown, Key: platform.KeyW, Mods: platform.ModAlt})
		w.Inject(platform.Event{Kind: platform.EventKeyUp, Key: platform.KeyW, Mods: platform.ModAlt})
		a.PumpOnce()
	}
	press()
	if !s.paneHidden || s.composer.Text != "" {
		t.Fatalf("Alt+W: hidden %v, the composer %q", s.paneHidden, s.composer.Text)
	}
	press()
	if s.paneHidden {
		t.Fatal("a second Alt+W did not show the list")
	}
	if !strings.Contains(s.paneBtn.Tip, "(Alt+W)") || !strings.Contains(keysText, "Alt+W") {
		t.Fatalf("tip %q; the keys list lacks Alt+W", s.paneBtn.Tip)
	}
}

// A run of one author's messages shows the name and the picture once.
func TestARunOfOneAuthorHasOneHeader(t *testing.T) {
	tr := newTranscript()
	at := time.Date(2026, 11, 16, 9, 0, 0, 0, time.Local)
	tr.SetMessages("room:x", []chat.Message{
		{ID: "a", From: "n", FromNick: "nadia", Body: "one", Sent: at},
		{ID: "b", From: "n", FromNick: "nadia", Body: "two", Sent: at.Add(time.Minute)},
		{ID: "c", From: "t", FromNick: "theo", Body: "three", Sent: at.Add(2 * time.Minute)},
		{ID: "d", From: "n", FromNick: "nadia", Body: "four", Sent: at.Add(20 * time.Minute)},
	})
	var headers []int
	for _, m := range []string{"a", "b", "c", "d"} {
		headers = append(headers, len(tr.entryOfKey(m).Header))
	}
	if headers[0] == 0 || headers[1] != 0 || headers[2] == 0 || headers[3] == 0 {
		t.Fatalf("headers %v, want a header on the first of each run", headers)
	}
}

// No server set (TCP only, nothing automatic: the owner, 2026-11-16):
// the window says so and, when the program asks (AskForServer), opens
// Settings › Me by itself, its Server field first; About has the five
// things and nothing else.
func TestNoServerAsksForOneAndAboutHasFive(t *testing.T) {
	AskForServer(true)
	t.Cleanup(func() { AskForServer(false) })
	a, w, _ := openWindow(t, style.DarkLook())
	s := sessionOf(t, w)
	s.reloadKeys()
	a.PumpOnce()
	a.PumpOnce()
	if s.settings == nil || s.settings.Selected() != tabMe || w.Overlay() == nil {
		t.Fatal("no server set, and Settings › Me did not open")
	}
	if got := problemText(true, false, chat.ServerNotSet, "", false); !strings.Contains(got, "Settings › Me") {
		t.Fatalf("the strip with no server: %q", got)
	}
	st := chat.DaemonStatus{DataDir: "/data", ServerID: "ab", Self: chat.Peer{ID: "cd"}, Fingerprint: "1111", ServerKey: "2222"}
	var got []string
	for _, item := range chat.AboutItems(st) {
		got = append(got, item[0]+"="+item[1])
	}
	if strings.Join(got, ",") != "Storage=/data,Server's id=ab,Your id=cd,Your key=1111,Server's key=2222" {
		t.Fatalf("About: %v", got)
	}
	for st, want := range map[*chat.DaemonStatus]string{
		{}: "No server set",
		{ServerSet: "h:1", Connected: true, ServerAddr: "10.0.0.2:1"}: "Connected to 10.0.0.2:1.",
		{ServerSet: "h:1", Note: "can't reach h:1: refused"}:          "Can't reach h:1: refused.",
		{ServerSet: "h:1", ServerFrom: "--server"}:                    "Given with --server",
	} {
		if got := serverState(*st); !strings.Contains(got, want) {
			t.Errorf("serverState(%+v) = %q, want %q", *st, got, want)
		}
	}
}
