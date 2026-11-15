// Package chattui is comms-chat-lan's terminal front end, on
// goframework.io's terminal-ui. It is a client of comms-chat-lan-clientd
// over the same socket and the same API (chatapi.Chat) as the desktop UI, and
// it holds no business logic: everything it shows came from a method
// call, and everything it changes is a method call.
//
// It is meant to be used over ssh for a whole working day, so it is
// entirely keyboard-driven, it redraws only what changed, and it survives
// the daemon being restarted underneath it.
package chattui

import (
	"fmt"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/codemodify/comms-chat-lan/chat"
	"github.com/codemodify/comms-chat-lan/chatclient"
	"goframework.io/graphics-fonts/goframeworkglyphs"
	colors "goframework.io/terminal-colors"
	ui "goframework.io/terminal-ui"
	text "goframework.io/terminal-ui-text"
	widgets "goframework.io/terminal-ui-widgets"
	"goframework.io/terminal-ui-widgets/transcript"
	_ "goframework.io/terminal-ui/glyphs" // the icons' stand-ins where the terminal's font has not got them
	"goframework.io/terminal/cells"
)

// UI is the whole terminal front end. Its widgets belong to the app's
// goroutine: what arrives from the daemon is handed to it with App.Do.
type UI struct {
	app    *ui.App
	client *chatclient.Client

	root     ui.Widget
	list     *widgets.List
	pane     *transcript.Transcript
	composer *text.TextArea
	headline *widgets.Label
	// The top bar (no menu bar and no status bar, the owner 2026-11-14):
	// the joined line, the one key a new user is told about, and Settings
	// at its right end; the problem line under it, there only while
	// something is wrong.
	joined         *widgets.Label
	hint           *widgets.Label
	settingsBtn    *widgets.Button
	problem        *widgets.Label
	settings       *widgets.Dialog // Settings, while it is up
	settingsFormOf *widgets.Form

	// entries is what the pane shows: the conversation, then the lines
	// this UI wrote itself (note), which the next reload drops.
	entries []transcript.Entry

	mu      sync.Mutex
	convs   []chat.Conversation
	current chat.ConversationID
	self    chat.Identity
	// where is the shared "on <server>" / "offline — cached" line, so the
	// terminal and the window say the same thing about one daemon.
	where    string
	status   chat.DaemonStatus // clientd's Status, last read
	reason   string            // clientd's last word on the server ("server: …")
	online   int               // peers online, of len(peerName) known
	typing   map[chat.ConversationID][]chat.PeerID
	peerName map[chat.PeerID]string
	up       bool
	// lastTyping throttles the typing.set calls: one keystroke is not one
	// round trip, and over ssh that matters.
	lastTyping time.Time
	notes      int // the lines note wrote, for their keys
	// ownKey, serverKey and keyChange are Status' (serverkey.go).
	ownKey    string
	serverKey string
	keyChange *chat.KeyChange
}

// The keys this UI's commands are bound to; Ctrl+G lists them.
const (
	listWidth  = 32
	scrollStep = 10 // Ctrl+U, Ctrl+D
)

// New builds the terminal UI over a connected client, in app.
func New(app *ui.App, cli *chatclient.Client) *UI {
	u := &UI{
		app:      app,
		client:   cli,
		typing:   map[chat.ConversationID][]chat.PeerID{},
		peerName: map[chat.PeerID]string{},
		up:       true,
	}
	u.build()
	return u
}

func (u *UI) build() {
	u.headline = widgets.NewLabel("")
	u.headline.SetTruncate(widgets.TruncateEnd)

	u.list = widgets.NewList(0, u.paintConv)
	u.list.SetBorder(true, "Conversations")
	u.list.SetWidth(ui.Cells(listWidth))
	u.list.OnSelect(func(i int) { u.selectIndex(i) })
	u.list.OnActivate(func(i int) {
		u.selectIndex(i)
		u.composer.Focus()
	})

	u.pane = transcript.New()
	u.pane.SetBorder(true, "")
	u.pane.SetEmpty("Nothing selected yet.")

	u.composer = text.NewTextArea("")
	u.composer.SetRows(1, 4)
	u.composer.SetWidth(ui.Fill(1))
	u.composer.OnSubmit(func(typed string) {
		typed = strings.TrimSpace(typed)
		u.composer.SetText("")
		if typed != "" {
			u.submit(typed)
		}
	})
	u.composer.OnChange(func(typed string) { u.noteTyping(typed != "") })
	prompt := widgets.NewLabel("> ")
	input := ui.Row(prompt, u.composer)

	u.joined = widgets.NewLabel("")
	u.joined.SetTruncate(widgets.TruncateEnd)
	u.joined.SetWidth(ui.Fill(1))
	u.hint = widgets.NewLabel("Ctrl+G keys and commands ")
	u.hint.SetTone(widgets.ToneMuted)
	u.settingsBtn = widgets.NewButton("", u.showSettings)
	u.settingsBtn.SetIcon(ui.Glyph(string(goframeworkglyphs.Gear)))
	u.settingsBtn.SetFlat(true)
	top := ui.Row(u.joined, u.hint, u.settingsBtn)
	u.problem = widgets.NewLabel("")
	u.problem.SetTone(widgets.ToneWarning)
	u.problem.SetTruncate(widgets.TruncateEnd)
	u.problem.SetHidden(true)

	right := ui.Column(u.headline, u.pane, input)
	right.SetWidth(ui.Fill(1))
	body := ui.Row(u.list, right)
	body.SetHeight(ui.Fill(1))
	u.root = ui.Column(top, u.problem, body)

	// Enter sends, as the single-line composer always did; Alt+Enter
	// starts a line (Shift+Enter where the terminal tells it apart).
	u.app.Bind("textarea.submit", "enter")
	u.app.Retitle("textarea.submit", "Send")
	u.app.Bind("edit.newline", "alt+enter", "shift+enter")
	// Ctrl+U and Ctrl+D page the transcript without leaving the composer,
	// where the cursor spends its life: the text area's own commands on
	// them (delete to the line's start, delete forward) give them up;
	// Delete still deletes forward.
	u.app.Bind("edit.deleteToLineStart")
	u.app.Bind("edit.deleteForward", "delete")
	for _, command := range []ui.Command{
		{Name: "chat.join", Title: "Join a room", Keys: []string{"ctrl+n"}, Run: func() {
			u.prompt("Join room", "", func(s string) { u.submit("/join " + s) })
		}},
		{Name: "chat.help", Title: "Keys and commands", Keys: []string{"ctrl+g"}, Run: u.showHelp},
		{Name: "chat.scrollUp", Title: "Scroll up", Keys: []string{"ctrl+u"}, Hidden: true, Run: func() { u.pane.Scroll(-scrollStep) }},
		{Name: "chat.scrollDown", Title: "Scroll down", Keys: []string{"ctrl+d"}, Hidden: true, Run: func() { u.pane.Scroll(scrollStep) }},
		// Alt+Up / Alt+Down move between conversations from anywhere, so
		// the hands never leave the composer.
		{Name: "chat.previous", Title: "Previous", Keys: []string{"alt+up"}, Hidden: true, Run: func() { u.moveSelection(-1) }},
		{Name: "chat.next", Title: "Next", Keys: []string{"alt+down"}, Hidden: true, Run: func() { u.moveSelection(1) }},
	} {
		u.app.AddCommand(command)
	}
}

// Root is the UI's widget, to run in the app.
func (u *UI) Root() ui.Widget { return u.root }

// Start connects the event stream, shows what the daemon has and puts
// the cursor in the composer. It runs on the app's goroutine (App.Do).
func (u *UI) Start() {
	u.client.OnEvent(u.onEvent)
	u.client.AutoReconnect(func(up bool) {
		u.mu.Lock()
		u.up = up
		u.mu.Unlock()
		u.post(func() {
			if up {
				u.reloadAll()
			}
			u.drawStatus()
		})
	})
	u.composer.Focus()
	u.reloadAll()
}

// post runs fn on the app's goroutine. Everything that arrives from the
// daemon arrives on the client's reader goroutine, and the widgets are
// not safe to touch from there.
func (u *UI) post(fn func()) { u.app.Do(fn) }

// ------------------------------------------------------------------ events

func (u *UI) onEvent(ev chat.Event) {
	switch ev.Kind {
	case chat.EventMessage, chat.EventState:
		u.post(func() {
			u.reloadConvs()
			if ev.Conv == u.currentConv() {
				u.reloadMessages()
			}
		})
	case chat.EventPeers:
		u.post(func() {
			u.reloadConvs()
			u.drawStatus()
			u.drawHeadline()
		})
	case chat.EventTyping:
		u.mu.Lock()
		who := u.typing[ev.Conv]
		who = removePeer(who, ev.Peer)
		if ev.Typing {
			who = append(who, ev.Peer)
		}
		u.typing[ev.Conv] = who
		u.mu.Unlock()
		u.post(u.drawHeadline)
	case chat.EventTransfer:
		u.post(func() {
			u.reloadMessages()
			if ev.Transfer != nil {
				u.note(transferTone(*ev.Transfer), transferLine(*ev.Transfer))
			}
		})
	case chat.EventStatus:
		u.post(func() {
			u.mu.Lock()
			u.reason = ev.Text
			u.mu.Unlock()
			u.reloadKeys()
			u.drawStatus()
		})
	case chat.EventNotify:
		// The terminal's own notification: a bell, once, and a line in
		// the transcript. Anything more elaborate belongs to a terminal
		// emulator, not to us. The bell rings once the line is drawn.
		u.post(func() {
			u.note(widgets.ToneWarning, ev.Title+": "+ev.Body)
			u.app.Bell()
		})
	}
}

func removePeer(list []chat.PeerID, id chat.PeerID) []chat.PeerID {
	out := make([]chat.PeerID, 0, len(list))
	for _, p := range list {
		if p != id {
			out = append(out, p)
		}
	}
	return out
}

// ------------------------------------------------------------------ keys

func (u *UI) moveSelection(delta int) {
	u.mu.Lock()
	n := len(u.convs)
	u.mu.Unlock()
	if n == 0 {
		return
	}
	i := (u.list.Selected() + delta + n) % n
	u.list.SetSelected(i)
	u.selectIndex(i)
}

// setPresence is /presence: the one named (online, away or busy), or with
// no name the next one in that order. It has no key of its own (Ctrl+P
// went in the 2026-11-13 round): the command is the way to it.
func (u *UI) setPresence(arg string) {
	order := []chat.Presence{chat.PresenceOnline, chat.PresenceAway, chat.PresenceBusy}
	u.mu.Lock()
	cur := u.self.Presence
	u.mu.Unlock()
	next := order[0]
	for i, p := range order {
		if p == cur {
			next = order[(i+1)%len(order)]
		}
	}
	if arg != "" {
		next = ""
		for _, p := range order {
			if string(p) == strings.ToLower(arg) {
				next = p
			}
		}
		if next == "" {
			u.warn("usage: /presence [online | away | busy]")
			return
		}
	}
	if id, err := u.client.SetPresence(next); err == nil {
		u.mu.Lock()
		u.self = id
		u.mu.Unlock()
		u.drawStatus()
	} else {
		u.fail(err)
	}
}

// ------------------------------------------------------------- the commands

// submit handles one line from the composer: a slash command, or a
// message. The commands are the ones a terminal user expects to exist,
// and each is a single RPC.
func (u *UI) submit(text string) {
	if !strings.HasPrefix(text, "/") {
		conv := u.currentConv()
		if conv == "" {
			u.warn("pick a conversation first (Tab, then the arrows)")
			return
		}
		if _, err := u.client.Send(conv, text); err != nil {
			u.fail(err)
		}
		u.noteTyping(false)
		return
	}

	cmd, arg := text, ""
	if i := strings.IndexByte(text, ' '); i > 0 {
		cmd, arg = text[:i], strings.TrimSpace(text[i+1:])
	}
	switch cmd {
	case "/help", "/?":
		u.showHelp()
	case "/join":
		if arg == "" {
			u.warn("usage: /join <room>")
			return
		}
		room, err := u.client.JoinRoom(arg)
		if err != nil {
			u.fail(err)
			return
		}
		u.reloadConvs()
		u.selectConv(chat.RoomConv(room))
	case "/leave":
		conv := u.currentConv()
		if arg == "" && conv.IsRoom() {
			arg = conv.Room()
		}
		if arg == "" {
			u.warn("usage: /leave <room>")
			return
		}
		if err := u.client.LeaveRoom(arg); err != nil {
			u.fail(err)
			return
		}
		u.reloadConvs()
	case "/nick":
		if arg == "" {
			u.warn("usage: /nick <name>")
			return
		}
		u.mu.Lock()
		id := u.self
		u.mu.Unlock()
		id.Nick = arg
		out, err := u.client.SetIdentity(id)
		if err != nil {
			u.fail(err)
			return
		}
		u.mu.Lock()
		u.self = out
		u.mu.Unlock()
		u.drawStatus()
	case "/presence":
		u.setPresence(arg)
	case "/who":
		u.showPeers()
	case "/send":
		if arg == "" {
			u.warn("usage: /send <path to a file>")
			return
		}
		conv := u.currentConv()
		if conv == "" || conv.IsRoom() {
			u.warn("files go to one peer, not to a room")
			return
		}
		go func() {
			if _, err := u.client.OfferFile(conv, arg); err != nil {
				u.post(func() { u.fail(err) })
			}
		}()
	case "/accept", "/decline":
		u.answerTransfer(cmd == "/accept", arg)
	case "/files":
		u.showTransfers()
	case "/block", "/unblock":
		u.setBlocked(cmd == "/block", arg)
	case "/notify":
		u.setNotify(arg)
	case "/status":
		u.showStatus()
	case "/fingerprints":
		u.showFingerprints()
	case "/accept-key":
		u.acceptKey()
	case "/quit":
		u.app.Quit()
	default:
		u.warn("no such command: " + cmd + "  (/help)")
	}
}

// setBlocked blocks or unblocks a peer, as the GUI's Block This Peer does:
// the one named (a nickname, or the start of an id), or the peer of the
// conversation open.
func (u *UI) setBlocked(blocked bool, name string) {
	verb := "block"
	if !blocked {
		verb = "unblock"
	}
	var peer chat.Peer
	if name == "" {
		id := chat.ConvPeer(u.currentConv())
		if id == "" {
			u.warn("/" + verb + " applies to one peer: open a conversation with them, or /" + verb + " <name>")
			return
		}
		peer.ID = id
	} else {
		peers, err := u.client.Peers()
		if err != nil {
			u.fail(err)
			return
		}
		var found []chat.Peer
		for _, p := range peers {
			if strings.EqualFold(p.DisplayName(), name) || strings.HasPrefix(string(p.ID), name) {
				found = append(found, p)
			}
		}
		switch len(found) {
		case 0:
			u.warn("nobody here is called " + name + "  (/who)")
			return
		case 1:
			peer = found[0]
		default:
			u.warn(fmt.Sprintf("%d peers match %s: give the start of an id  (/who)", len(found), name))
			return
		}
	}
	if err := u.client.Block(peer.ID, blocked); err != nil {
		u.fail(err)
		return
	}
	who := peer.DisplayName()
	if blocked {
		u.note(widgets.ToneMuted, who+" is blocked here: the server still relays them, this machine drops them")
	} else {
		u.note(widgets.ToneMuted, who+" is unblocked")
	}
	u.reloadConvs()
}

// setNotify shows or changes when new messages ring, the preferences the
// GUI's dialog shows: on or off, every message or one-to-one ones only, and
// a room message naming you all the same.
func (u *UI) setNotify(arg string) {
	prefs, err := u.client.NotifyPrefs()
	if err != nil {
		u.fail(err)
		return
	}
	switch strings.Join(strings.Fields(strings.ToLower(arg)), " ") {
	case "":
		u.note(widgets.ToneMuted, notifyLine(prefs))
		return
	case "on":
		prefs.Enabled = true
	case "off":
		prefs.Enabled = false
	case "all":
		prefs.Enabled, prefs.DirectOnly = true, false
	case "direct":
		prefs.Enabled, prefs.DirectOnly = true, true
	case "mentions on":
		prefs.Mentions = true
	case "mentions off":
		prefs.Mentions = false
	default:
		u.warn("usage: /notify [on | off | all | direct | mentions on | mentions off]")
		return
	}
	out, err := u.client.SetNotifyPrefs(prefs)
	if err != nil {
		u.fail(err)
		return
	}
	u.note(widgets.ToneMuted, notifyLine(out))
}

// notifyLine says when new messages ring.
func notifyLine(p chat.NotifyPrefs) string {
	switch {
	case !p.Enabled:
		return "notifications: off"
	case p.DirectOnly && p.Mentions:
		return "notifications: one-to-one messages, and room messages that name you"
	case p.DirectOnly:
		return "notifications: one-to-one messages only"
	default:
		return "notifications: every new message"
	}
}

// answerTransfer accepts or declines an offer. With no argument it acts on
// the oldest offer still waiting, which is what a person means nine times
// out of ten.
func (u *UI) answerTransfer(accept bool, id string) {
	list, err := u.client.Transfers()
	if err != nil {
		u.fail(err)
		return
	}
	var pick chat.Transfer
	found := false
	for i := len(list) - 1; i >= 0; i-- {
		tr := list[i]
		if tr.State != chat.TransferIncoming {
			continue
		}
		if id != "" && !strings.HasPrefix(string(tr.ID), id) && tr.Name != id {
			continue
		}
		pick, found = tr, true
		break
	}
	if !found {
		u.warn("no file offer is waiting")
		return
	}
	if accept {
		err = u.client.AcceptFile(pick.ID)
	} else {
		err = u.client.DeclineFile(pick.ID, "declined")
	}
	if err != nil {
		u.fail(err)
	}
}

// ------------------------------------------------------------- the panels

const helpText = `Keys
  Tab / Shift+Tab   move between the list, the transcript and the composer
  Alt+Up / Alt+Down previous / next conversation, without leaving the composer
  Ctrl+U / Ctrl+D   scroll the transcript up / down
  Ctrl+N            join a room
  Ctrl+G            this help
  Ctrl+C            quit
  Escape            close a panel

Commands
  /join <room>      join a room and open it
  /leave [room]     leave a room (the current one by default)
  /nick <name>      change the name the LAN sees
  /presence [p]     online, away or busy (the next one, bare)
  /who              the roster: who is here, and how
  /send <path>      offer a file to the peer in this conversation
  /accept [name]    accept the waiting file offer
  /decline [name]   refuse it
  /files            every transfer this daemon knows about
  /block [name]     drop a peer's messages on this machine (this conversation's peer by default)
  /unblock [name]   take them back
  /notify [...]     when new messages ring: on, off, all, direct, mentions on|off
  /status           what the daemon is doing
  /fingerprints     this machine's key and the server's, to compare
  /accept-key       accept the server's new key, once compared
  /quit             quit

What this is
  A LAN chat with one server on your own network and no accounts.
  Enrolment is open: anyone who can reach the server can join in. What
  goes between this machine and the server is encrypted (TLS 1.3), and
  each end pins the other's key the first time they meet: a server with
  another key is refused until you compare and accept it (/fingerprints).
  See docs/security.md.`

func (u *UI) showHelp() { u.showText("Keys and commands", helpText) }

func (u *UI) showPeers() {
	peers, err := u.client.Peers()
	if err != nil {
		u.fail(err)
		return
	}
	var b strings.Builder
	if len(peers) == 0 {
		b.WriteString("Nobody else is here yet.\n\nEveryone enrolled with the same server appears a few seconds after\nthey start. If nobody ever appears, this machine may not have found\nthe server: see /status, and docs/protocol.md.")
	}
	for _, p := range peers {
		mark := " "
		if p.Blocked {
			mark = "x"
		}
		fmt.Fprintf(&b, "%s %-24s  %-8s %-21s %s\n",
			mark, p.DisplayName(), p.Presence.Valid(), p.Addr, strings.Join(p.Rooms, " "))
	}
	b.WriteString("\nx = blocked here: the server still relays them, this machine drops them.")
	u.showText("Who is here", b.String())
}

func (u *UI) showTransfers() {
	list, err := u.client.Transfers()
	if err != nil {
		u.fail(err)
		return
	}
	var b strings.Builder
	if len(list) == 0 {
		b.WriteString("No files have been offered in either direction.")
	}
	for _, tr := range list {
		b.WriteString(transferLine(tr) + "\n")
		if tr.Path != "" {
			b.WriteString("    " + tr.Path + "\n")
		}
	}
	u.showText("Files", strings.TrimRight(b.String(), "\n"))
}

func (u *UI) showStatus() {
	st, err := u.client.Status()
	if err != nil {
		u.fail(err)
		return
	}
	link := "connected"
	if !st.Connected {
		link = "not connected — showing what this machine already has"
	}
	u.showText("Daemon", fmt.Sprintf(
		"version    %s\nsocket     %s\nserver     %s\nlink       %s\ndiscovery  %s\ncursor     %d\nstorage    %s\npeople     %d (%d here now)\nfront ends %d\nup since   %s\nyour key   %s\nserver key %s",
		st.Version, st.Socket, st.Server, link, st.Discovery, st.Cursor, storage(st.DataDir),
		st.Peers, st.Online, st.Clients, st.Started.Format(time.RFC1123),
		chat.OrNone(st.Fingerprint, "not loaded yet"), chat.OrNone(st.ServerKey, "no server met yet")))
}

func storage(dir string) string {
	if dir == "" {
		return "memory (nothing is written to disk)"
	}
	return dir
}

// showText puts a scrollable panel over the chat until Escape, which
// gives the focus back to where it was.
func (u *UI) showText(title, body string) {
	view := widgets.NewScrollView(widgets.NewLabel(body))
	rows := strings.Count(body, "\n") + 1
	if most := u.app.Size().Height - 6; most > 0 && rows > most {
		rows = most
	}
	view.SetHeight(ui.Cells(rows))
	widgets.ShowDialog(u.app, title+" — Escape closes", view)
}

// prompt asks for one line.
func (u *UI) prompt(title, value string, done func(string)) {
	field := widgets.NewInput("")
	field.SetWidth(ui.Cells(40))
	field.SetText(value)
	var dialog *widgets.Dialog
	field.OnSubmit(func(string) {
		typed := strings.TrimSpace(field.Text())
		dialog.Close()
		if typed != "" {
			done(typed)
		}
	})
	dialog = widgets.ShowDialog(u.app, title+" — Escape cancels", field)
	field.Focus()
}

// ------------------------------------------------------------- the drawing

func (u *UI) reloadAll() {
	if id, err := u.client.Identity(); err == nil {
		u.mu.Lock()
		u.self = id
		u.mu.Unlock()
	}
	u.reloadConvs()
	u.reloadMessages()
	u.reloadKeys() // after the messages, whose reload drops the notes
	u.drawStatus()
	u.drawHeadline()
}

func (u *UI) reloadConvs() {
	convs, err := u.client.Conversations()
	if err != nil {
		u.fail(err)
		return
	}
	peers, _ := u.client.Peers()
	names := map[chat.PeerID]string{}
	online := 0
	for _, p := range peers {
		names[p.ID] = p.DisplayName()
		if p.Presence.Valid() != chat.PresenceOffline {
			online++
		}
	}

	u.mu.Lock()
	u.convs = convs
	u.peerName = names
	u.online = online
	current := u.current
	u.mu.Unlock()

	// The selection is put back by conversation id rather than by index:
	// the order changes whenever somebody speaks.
	u.list.SetCount(len(convs))
	selected := -1
	for i, c := range convs {
		if c.ID == current {
			selected = i
		}
	}
	if selected >= 0 {
		u.list.SetSelected(selected)
	} else if len(convs) > 0 && current == "" {
		u.list.SetSelected(0)
		u.selectIndex(0)
	}
	u.list.Invalidate()
}

// paintConv draws a row of the conversation list: the presence or the
// room's mark, the name, the unread count, and the last line said, muted,
// in what room is left.
func (u *UI) paintConv(painter *ui.Painter, i int, style ui.Style) {
	u.mu.Lock()
	if i < 0 || i >= len(u.convs) {
		u.mu.Unlock()
		return
	}
	c := u.convs[i]
	u.mu.Unlock()
	theme := painter.Theme()
	x := 1
	mark, markStyle := "#", withGround(theme.Accent, style)
	if c.Room == "" {
		mark = "•"
		switch c.Presence.Valid() {
		case chat.PresenceOnline:
			markStyle = withGround(theme.Success, style)
		case chat.PresenceAway:
			markStyle = withGround(theme.Warning, style)
		case chat.PresenceBusy:
			markStyle = withGround(theme.Error, style)
		default:
			markStyle = withGround(theme.Muted, style)
		}
	}
	x += painter.Text(x, 0, mark+" ", markStyle)
	x += painter.Text(x, 0, convTitle(c), style)
	if c.Unread > 0 {
		bold := style
		bold.Attributes |= colors.Bold
		x += painter.Text(x, 0, fmt.Sprintf("  (%d)", c.Unread), bold)
	}
	painter.Text(x, 0, "  "+convSubtitle(c), withGround(theme.Muted, style))
}

// withGround is role's colours on the row's ground, so a selected row
// stays one band.
func withGround(role, row ui.Style) ui.Style {
	role.Background = row.Background
	return role
}

func convTitle(c chat.Conversation) string {
	if c.Room != "" {
		return c.Room
	}
	return c.Title
}

func convSubtitle(c chat.Conversation) string {
	line := strings.TrimSpace(strings.ReplaceAll(c.Last, "\n", " "))
	if line == "" && c.Members > 0 {
		return fmt.Sprintf("%d here", c.Members)
	}
	return line
}

func (u *UI) selectIndex(i int) {
	u.mu.Lock()
	if i < 0 || i >= len(u.convs) {
		u.mu.Unlock()
		return
	}
	conv := u.convs[i].ID
	if conv == u.current {
		u.mu.Unlock()
		return
	}
	u.current = conv
	u.mu.Unlock()

	u.reloadMessages()
	u.pane.SetSelected("")
	u.pane.End()
	u.drawHeadline()
	go func() {
		if _, err := u.client.MarkRead(conv); err == nil {
			u.post(u.reloadConvs)
		}
	}()
}

func (u *UI) selectConv(id chat.ConversationID) {
	u.mu.Lock()
	for i, c := range u.convs {
		if c.ID == id {
			u.mu.Unlock()
			u.list.SetSelected(i)
			u.selectIndex(i)
			return
		}
	}
	u.mu.Unlock()
}

func (u *UI) currentConv() chat.ConversationID {
	u.mu.Lock()
	defer u.mu.Unlock()
	return u.current
}

func (u *UI) reloadMessages() {
	conv := u.currentConv()
	if conv == "" {
		u.pane.SetEmpty("Nothing selected yet. Peers appear on the left a few seconds after they start; Ctrl+N joins a room; Ctrl+G lists every key and command.")
		u.setEntries(nil)
		return
	}
	msgs, err := u.client.Messages(conv, 500)
	if err != nil {
		u.fail(err)
		return
	}
	u.mu.Lock()
	selfID := u.self.ID
	names := u.peerName
	u.mu.Unlock()

	entries := make([]transcript.Entry, 0, len(msgs)+4)
	lastDay := ""
	for _, m := range msgs {
		if day := m.Sent.Format("Monday 2 January 2006"); day != lastDay {
			lastDay = day
			entries = append(entries, transcript.Entry{
				Body: transcript.Text("──── "+day+" ────", widgets.ToneMuted),
			})
		}
		entries = append(entries, messageEntry(m, selfID, names))
	}
	u.pane.SetEmpty("No messages yet.")
	u.setEntries(entries)
}

func (u *UI) setEntries(entries []transcript.Entry) {
	u.entries = entries
	u.pane.SetEntries(entries)
}

// messageEntry is a message as the pane's entry, IRC-like: "15:04 nick "
// its header, the nick in the colour the peer id gives them (the same on
// every machine, as the window's avatar is), the words beside it and
// under it, and for one of ours whether it got there.
func messageEntry(m chat.Message, self chat.PeerID, names map[chat.PeerID]string) transcript.Entry {
	stamp := m.Sent.Format("15:04") + " "
	e := transcript.Entry{Key: string(m.ID)}
	if m.System {
		e.Header = []transcript.Span{{Text: stamp, Tone: widgets.ToneMuted}}
		e.Body = transcript.Text("· "+m.Body, widgets.ToneMuted)
		e.Indent = cells.Width(stamp)
		return e
	}
	who := m.FromNick
	if who == "" {
		if n, ok := names[m.From]; ok {
			who = n
		} else {
			who = chat.ShortID(m.From)
		}
	}
	nick := transcript.Span{Text: who + "  ", Tone: widgets.ToneAccent, Bold: true}
	if c, err := colors.Hex(chat.ColorForID(m.From)); err == nil {
		nick.Color = c
	}
	e.Header = []transcript.Span{{Text: stamp, Tone: widgets.ToneMuted}, nick}
	e.Indent = cells.Width(stamp) + cells.Width(who+"  ")
	if m.Transfer != nil {
		e.Body = []transcript.Line{{Spans: []transcript.Span{
			{Text: m.Transfer.Name, Bold: true},
			{Text: "  " + humanSize(m.Transfer.Size)},
		}}}
	} else {
		e.Body = transcript.Text(m.Body, widgets.ToneNormal)
	}
	if m.From == self || m.Mine {
		var mark transcript.Span
		switch m.State {
		case chat.StateQueued:
			mark = transcript.Span{Text: " (waiting)", Tone: widgets.ToneWarning}
		case chat.StateSending:
			mark = transcript.Span{Text: " (sending)", Tone: widgets.ToneMuted}
		case chat.StateFailed:
			mark = transcript.Span{Text: " (not delivered)", Tone: widgets.ToneDanger}
		case chat.StateDelivered:
			mark = transcript.Span{Text: " ✓", Tone: widgets.ToneSuccess}
		}
		if mark.Text != "" && len(e.Body) > 0 {
			last := &e.Body[len(e.Body)-1]
			last.Spans = append(last.Spans, mark)
		}
	}
	return e
}

func (u *UI) drawHeadline() {
	conv := u.currentConv()
	if conv == "" {
		u.headline.SetText("")
		u.pane.SetBorder(true, "")
		return
	}
	view, err := u.client.Conversation(conv)
	if err != nil {
		u.headline.SetText("")
		return
	}
	line := " " + view.Conv.Title
	if conv.IsRoom() {
		line += fmt.Sprintf("   %d here", view.Conv.Members)
	} else if len(view.Peers) == 1 {
		p := view.Peers[0]
		line += "   " + string(p.Presence.Valid())
		if p.Addr != "" {
			line += "   " + p.Addr
		}
	}
	u.mu.Lock()
	who := u.typing[conv]
	names := u.peerName
	u.mu.Unlock()
	if len(who) > 0 {
		var list []string
		for _, id := range who {
			if n, ok := names[id]; ok {
				list = append(list, n)
			} else {
				list = append(list, chat.ShortID(id))
			}
		}
		sort.Strings(list)
		line += "   " + strings.Join(list, ", ") + " is typing…"
	}
	u.headline.SetText(line)
	u.pane.SetBorder(true, view.Conv.Title)
}

// drawStatus says who joined where in the top bar, and what is wrong, if
// anything, in the line under it (the status line's job before
// 2026-11-14).
func (u *UI) drawStatus() {
	u.mu.Lock()
	self, up, st, reason := u.self, u.up, u.status, u.reason
	names, online := len(u.peerName), u.online
	u.mu.Unlock()
	line := " " + chat.JoinedAs(self.Nick, st, up)
	if up && st.Connected {
		line += "  ·  " + string(self.Presence.Valid())
	}
	if names > 0 {
		line += fmt.Sprintf("  ·  %d here of %d known", online, names)
	}
	u.joined.SetText(line)
	text := ""
	switch {
	case !up:
		text = "comms-chat-lan-clientd is not answering — reconnecting…"
	case u.keyChangeShown():
		text = "WARNING: the server's key changed — refused until accepted.   /fingerprints compares   /accept-key accepts"
	case !st.Connected && st.Server != "" && st.Server != "not found yet":
		text = "The server is unreachable — showing what this machine already has."
		if why, ok := strings.CutPrefix(reason, "server: "); ok && why != "" {
			text += " (" + why + ")"
		}
	}
	u.problem.SetText(" " + text)
	u.problem.SetHidden(text == "")
}

// note puts one line in the transcript that came from us rather than from
// the LAN. It is not stored anywhere, and the next reload drops it.
func (u *UI) note(tone widgets.LabelTone, text string) {
	u.notes++
	stamp := time.Now().Format("15:04") + " "
	e := transcript.Entry{
		Key:    fmt.Sprintf("note:%d", u.notes),
		Header: []transcript.Span{{Text: stamp, Tone: widgets.ToneMuted}},
		Body:   transcript.Text(text, tone),
		Indent: cells.Width(stamp),
	}
	u.entries = append(u.entries, e)
	u.pane.Append(e)
	u.pane.End()
}

func (u *UI) warn(text string) { u.note(widgets.ToneWarning, text) }
func (u *UI) fail(err error)   { u.note(widgets.ToneDanger, err.Error()) }

// noteTyping tells the daemon we are composing, at most twice a second.
// One keystroke is not one round trip, which over ssh matters.
func (u *UI) noteTyping(on bool) {
	conv := u.currentConv()
	if conv == "" {
		return
	}
	u.mu.Lock()
	recent := time.Since(u.lastTyping) < 500*time.Millisecond
	if on && recent {
		u.mu.Unlock()
		return
	}
	u.lastTyping = time.Now()
	u.mu.Unlock()
	go func() { _ = u.client.SetTyping(conv, on) }()
}

// ------------------------------------------------------------------ helpers

// entryText is an entry's words as a line, as a reader of the pane sees
// them: its header, its body, its notes.
func entryText(e transcript.Entry) string {
	var b strings.Builder
	for _, s := range e.Header {
		b.WriteString(s.Text)
	}
	for _, lines := range [][]transcript.Line{e.Body, e.Notes} {
		for _, line := range lines {
			for _, s := range line.Spans {
				b.WriteString(s.Text)
			}
		}
	}
	return b.String()
}

func transferTone(tr chat.Transfer) widgets.LabelTone {
	switch {
	case tr.Error != "":
		return widgets.ToneDanger
	case tr.State == chat.TransferIncoming:
		return widgets.ToneWarning
	}
	return widgets.ToneNormal
}

func transferLine(tr chat.Transfer) string {
	dir := "→"
	if tr.Incoming {
		dir = "←"
	}
	state := string(tr.State)
	if tr.State == chat.TransferRunning && tr.Size > 0 {
		state = fmt.Sprintf("%d%%", tr.Done*100/tr.Size)
	}
	line := fmt.Sprintf("%s %-32s %9s  %s", dir, tr.Name, humanSize(tr.Size), state)
	if tr.Error != "" {
		line += "  " + tr.Error
	}
	if tr.State == chat.TransferIncoming {
		line += "   /accept or /decline"
	}
	return line
}

func humanSize(n int64) string {
	switch {
	case n >= 1<<30:
		return fmt.Sprintf("%.1f GiB", float64(n)/(1<<30))
	case n >= 1<<20:
		return fmt.Sprintf("%.1f MiB", float64(n)/(1<<20))
	case n >= 1<<10:
		return fmt.Sprintf("%.1f KiB", float64(n)/(1<<10))
	default:
		return fmt.Sprintf("%d B", n)
	}
}
