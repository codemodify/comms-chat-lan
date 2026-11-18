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

	root                  ui.Widget
	channelList, userList *widgets.List
	nChannels             int // u.convs holds the channels, then the users
	left                  *ui.Flex
	paneBtn               *widgets.Button
	newBtn                *widgets.Button
	pane                  *transcript.Transcript
	composer              *text.TextArea
	attachBtn             *widgets.Button // the window's attach button, beside the composer
	// typingLine is who is typing, over the composer, while they do (no
	// header over the conversation: the owner, 2026-11-15).
	typingLine *widgets.Label
	// The selected conversation's own buttons, under the list: a
	// channel's Leave and Delete (none on #default), a peer's Block.
	leaveBtn, deleteBtn, blockBtn *widgets.Button
	actions                       *ui.Flex
	deleteDialog                  *widgets.Dialog
	blockShowsUnblock             bool
	// The top bar (no menu bar and no status bar, the owner 2026-11-14):
	// the joined line, the one key a new user is told about, and Settings
	// at its right end; the problem line under it, there only while
	// something is wrong.
	joined      *widgets.Label
	kitty       bool // the terminal speaks the kitty keyboard protocol: the window's keys alone (bindKeys)
	settingsBtn *widgets.Button
	problem     *widgets.Label
	// problemRow is the problem line and, while a server is refused for
	// its key, the window's Compare the keys (serverkey.go).
	problemRow *ui.Flex
	compareBtn *widgets.Button
	// The window's offer strip: a file waiting for an answer in the
	// conversation on screen, Accept and Decline (offers.go).
	offerBar             *ui.Flex
	offerText            *widgets.Label
	acceptBtn, declineBt *widgets.Button
	settings             *widgets.Dialog // Settings, while it is up
	settingsFormOf       *widgets.Form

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
	// askedServer: Settings was opened for a server, this run.
	askedServer bool
}

// The list's width.
const listWidth = 32

// pageStep is Page Up's and Page Down's: most of the transcript's rows, as
// the window's (0.8 of its height).
func (u *UI) pageStep() int {
	return max(ui.NodeOf(u.pane).Bounds().Height*4/5, 1)
}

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
	u.typingLine = widgets.NewLabel("")
	u.typingLine.SetTone(widgets.ToneMuted)
	u.typingLine.SetHidden(true)
	u.leaveBtn = iconButton(goframeworkglyphs.ArrowLeft, "Leave", func() { u.leaveSelected() })
	u.deleteBtn = iconButton(goframeworkglyphs.Trash, "Delete", func() { u.deleteSelected() })
	u.blockBtn = iconButton(goframeworkglyphs.Lock, "Block", func() { u.blockSelected() })
	u.actions = ui.Row(u.leaveBtn, u.deleteBtn, u.blockBtn)
	u.actions.SetGap(1)

	// Channels over Users (the owner, 2026-11-15, as the window's): each
	// list bordered with its name and scrolling on its own; the selected
	// conversation's buttons under them.
	u.channelList = widgets.NewList(0, func(p *ui.Painter, i int, st ui.Style) { u.paintConv(p, i, st) })
	u.channelList.SetBorder(true, "Channels")
	u.userList = widgets.NewList(0, func(p *ui.Painter, i int, st ui.Style) { u.paintConv(p, u.nChannels+i, st) })
	u.userList.SetBorder(true, "Users")
	u.channelList.OnSelect(func(i int) { u.selectIndex(i) })
	u.userList.OnSelect(func(i int) { u.selectIndex(u.nChannels + i) })
	u.channelList.OnActivate(func(i int) { u.selectIndex(i); u.composer.Focus() })
	u.userList.OnActivate(func(i int) { u.selectIndex(u.nChannels + i); u.composer.Focus() })
	u.paneBtn = iconButton(goframeworkglyphs.ArrowLeft, "Hide", func() { u.togglePane() })
	u.paneBtn.SetFlat(true)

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
	// The window's attach button beside the message box (the owner,
	// 2026-11-18): the paper clip alone, no word, exactly as the window's
	// (as Settings' gear here); Tab reaches it and a click presses it. It
	// does what Ctrl+O does, and is greyed while nobody else is connected
	// to the server (drawAttach).
	u.attachBtn = widgets.NewButton("", u.attach)
	u.attachBtn.SetIcon(ui.Glyph(string(goframeworkglyphs.Paperclip)))
	u.attachBtn.SetFlat(true)
	u.attachBtn.SetDisabled(true)
	input := ui.Row(prompt, u.composer, u.attachBtn)

	u.joined = widgets.NewLabel("")
	u.joined.SetTruncate(widgets.TruncateEnd)
	u.joined.SetWidth(ui.Fill(1))
	u.settingsBtn = widgets.NewButton("", u.showSettings)
	u.settingsBtn.SetIcon(ui.Glyph(string(goframeworkglyphs.Gear)))
	u.settingsBtn.SetFlat(true)
	top := ui.Row(u.joined, u.paneBtn, u.settingsBtn) // the toggle before Settings (2026-11-16)
	u.problem = widgets.NewLabel("")
	u.problem.SetTone(widgets.ToneWarning)
	u.problem.SetTruncate(widgets.TruncateEnd)
	u.problem.SetWidth(ui.Fill(1))
	u.compareBtn = iconButton(goframeworkglyphs.Key, "Compare the keys", u.showKeyChange)
	u.compareBtn.SetFlat(true)
	u.problemRow = ui.Row(u.problem, u.compareBtn)
	u.problemRow.SetHidden(true)
	u.buildOfferBar()

	right := ui.Column(u.pane, u.offerBar, u.typingLine, input)
	right.SetWidth(ui.Fill(1))
	u.channelList.SetHeight(ui.Fill(1))
	u.userList.SetHeight(ui.Fill(1))
	// The Channels header carries New channel (the owner, 2026-11-16): a
	// row over the list, its name and a + button at its end.
	u.newBtn = iconButton(goframeworkglyphs.Plus, "New", func() {
		u.prompt("Channel Name", "", u.joinChannel)
	})
	u.newBtn.SetFlat(true)
	channelsHead := widgets.NewLabel(" Channels")
	channelsHead.SetTone(widgets.ToneMuted)
	channelsHead.SetWidth(ui.Fill(1))
	usersHead := widgets.NewLabel(" Users")
	usersHead.SetTone(widgets.ToneMuted)
	u.channelList.SetBorder(true, "")
	u.userList.SetBorder(true, "")
	left := ui.Column(ui.Row(channelsHead, u.newBtn), u.channelList, usersHead, u.userList, u.actions)
	left.SetWidth(ui.Cells(listWidth))
	u.left = left
	if p, _ := LoadPrefs(prefsFile); p.PaneHidden {
		u.setPaneHidden(true, false)
	}
	body := ui.Row(left, right)
	body.SetHeight(ui.Fill(1))
	u.root = ui.Column(top, u.problemRow, body)

	// The window's keys, exactly (the owner, 2026-11-18): Enter sends,
	// Shift+Enter starts a line (Alt+Enter in an older terminal, which
	// cannot tell Shift+Enter: bindKeys, at Start); Page Up and Page Down
	// scroll the transcript from the composer, as the window's, so the text
	// area gives them up.
	u.app.Bind("textarea.submit", "enter")
	u.app.Retitle("textarea.submit", "Send")
	u.app.Bind("edit.newline", "shift+enter")
	u.app.Bind("cursor.pageUp")
	u.app.Bind("cursor.pageDown")
	for _, command := range []ui.Command{
		{Name: "chat.join", Title: "A new channel, or join one", Keys: []string{"ctrl+n"}, Run: func() {
			u.prompt("Channel Name", "", u.joinChannel)
		}},
		// the window's keys (its menus' before 2026-11-14): a file to the
		// peer in this conversation, this conversation marked read, quit
		{Name: "chat.sendFile", Title: "Send a file", Keys: []string{"ctrl+o"}, Run: u.attach},
		{Name: "chat.markRead", Title: "Mark read", Keys: []string{"ctrl+r"}, Hidden: true, Run: func() {
			if conv := u.currentConv(); conv != "" {
				go func() {
					if _, err := u.client.MarkRead(conv); err == nil {
						u.post(u.reloadConvs)
					}
				}()
			}
		}},
		// Ctrl+Q, the window's, and Alt+X, every suite TUI's quit (the
		// owner, 2026-11-18): terminalKeys

		// the list hidden or shown, as the top bar's button (the owner,
		// 2026-11-16); the composer binds nothing to it
		{Name: "chat.pane", Title: "Hide or show the list", Keys: []string{"alt+w"}, Run: func() { u.togglePane() }},
		// Settings (the owner, 2026-11-15). A terminal sends Ctrl+, apart
		// from "," only under the kitty keyboard protocol (or
		// modifyOtherKeys): in an older one Alt+, as well (bindKeys).
		{Name: "chat.settings", Title: "Settings", Keys: []string{"ctrl+,"}, Run: u.showSettings},
		{Name: "chat.pageUp", Title: "Page up", Keys: []string{"pageup"}, Hidden: true, Run: func() { u.pane.Scroll(-u.pageStep()) }},
		{Name: "chat.pageDown", Title: "Page down", Keys: []string{"pagedown"}, Hidden: true, Run: func() { u.pane.Scroll(u.pageStep()) }},
		// Alt+Up / Alt+Down move between conversations from anywhere, so
		// the hands never leave the composer.
		{Name: "chat.previous", Title: "Previous", Keys: []string{"alt+up"}, Hidden: true, Run: func() { u.moveSelection(-1) }},
		{Name: "chat.next", Title: "Next", Keys: []string{"alt+down"}, Hidden: true, Run: func() { u.moveSelection(1) }},
	} {
		u.app.AddCommand(command)
	}
}

// terminalKeys leaves the terminal only the window's keys (the owner,
// 2026-11-18): Ctrl+Q quits, as the window's, and Alt+X, every suite
// TUI's quit; terminal-ui's Ctrl+C quit, Ctrl+L redraw and Ctrl+Z suspend
// have no meaning in the window, so they go. The starting screen has them
// too.
func terminalKeys(app *ui.App) {
	app.Bind("app.quit", "ctrl+q", "alt+x")
	app.Bind("app.suspend")
	app.Bind("app.redraw")
}

// Root is the UI's widget, to run in the app.
func (u *UI) Root() ui.Widget { return u.root }

// Start connects the event stream, shows what the daemon has and puts
// the cursor in the composer. It runs on the app's goroutine (App.Do).
func (u *UI) Start() {
	u.bindKeys()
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

// othersHere is how many other people are connected to the server now.
func (u *UI) othersHere() int {
	u.mu.Lock()
	defer u.mu.Unlock()
	return u.online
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
	at := -1
	for i, c := range u.convs {
		if c.ID == u.current {
			at = i
		}
	}
	u.mu.Unlock()
	if n == 0 {
		return
	}
	i := 0
	if at >= 0 {
		i = (at + delta + n) % n
	}
	u.selectIndex(i)
}

// ------------------------------------------------------------- the commands

// submit sends one line from the composer as a message to the
// conversation open. The window's composer has no commands, and neither
// has this one (the owner, 2026-11-18): a line starting with / is a
// message like any other; what the commands did are the buttons, as the
// window's.
func (u *UI) submit(text string) {
	conv := u.currentConv()
	if conv == "" {
		u.warn("pick a conversation first (Tab, then the arrows)")
		return
	}
	if _, err := u.client.Send(conv, text); err != nil {
		u.fail(err)
	}
	u.noteTyping(false)
}

// joinChannel is the Channels header's + and Ctrl+N: joins the channel
// named (a new one if nobody uses the name) and opens it.
func (u *UI) joinChannel(name string) {
	name = strings.TrimSpace(name)
	if name == "" {
		return
	}
	room, err := u.client.JoinRoom(name)
	if err != nil {
		u.fail(err)
		return
	}
	u.reloadConvs()
	u.selectConv(chat.RoomConv(room))
}

// leaveChannel is a channel's Leave: the others stay.
func (u *UI) leaveChannel(room string) {
	if err := u.client.LeaveRoom(room); err != nil {
		u.fail(err)
		return
	}
	u.reloadConvs()
}

// attach is Ctrl+O and the attach button, as the window's: a path to
// offer to the peer in this conversation.
func (u *UI) attach() {
	conv := u.currentConv()
	switch {
	case conv == "" || conv.IsRoom():
		u.warn("files go to one peer, not to a channel")
	case u.othersHere() == 0:
		u.warn(noOneToSendTo)
	default:
		u.prompt("Send a file: its path", "", u.offerFile)
	}
}

// noOneToSendTo is why the attach button is greyed, as the window's.
const noOneToSendTo = "nobody else is connected to the server, so there is no one to send a file to"

// drawAttach greys the attach button while nobody else is connected to the
// server, as the window's (the owner, 2026-11-14).
func (u *UI) drawAttach() { u.attachBtn.SetDisabled(u.othersHere() == 0) }

// offerFile is Ctrl+O's path: offers the file to the peer in this
// conversation.
func (u *UI) offerFile(path string) {
	path = strings.TrimSpace(path)
	if path == "" {
		return
	}
	conv := u.currentConv()
	if conv == "" || conv.IsRoom() {
		u.warn("files go to one peer, not to a channel")
		return
	}
	if u.othersHere() == 0 {
		u.warn(noOneToSendTo)
		return
	}
	go func() {
		if _, err := u.client.OfferFile(conv, path); err != nil {
			u.post(func() { u.fail(err) })
		}
	}()
}

// setBlocked blocks or unblocks a peer, as the window's Block and Unblock
// on a user's row.
func (u *UI) setBlocked(blocked bool, id chat.PeerID) {
	if err := u.client.Block(id, blocked); err != nil {
		u.fail(err)
		return
	}
	u.mu.Lock()
	who := u.peerName[id]
	u.mu.Unlock()
	if who == "" {
		who = chat.ShortID(id)
	}
	if blocked {
		u.note(widgets.ToneMuted, who+" is blocked here: the server still relays them, this machine drops them")
	} else {
		u.note(widgets.ToneMuted, who+" is unblocked")
	}
	u.reloadConvs()
}

// ------------------------------------------------------------- the panels

// keysText is Settings' Keyboard: the window's (chatui's Settings ›
// Keyboard), and Alt+X, every suite TUI's quit.
const keysText = `Ctrl+N        a new channel, or join one
Ctrl+O        send a file to the peer in this conversation
Ctrl+R        mark this conversation read
Ctrl+Q        quit (Alt+X too)
Ctrl+,        Settings
Alt+W         hide or show the list (channels and users)
Alt+Up/Down   previous / next conversation
Page Up/Down  scroll the conversation
Escape        close a panel
Tab           move between the list, the transcript, the composer and the buttons
Return        send

Every action has a button as well (the top bar: the channels and users
shown or hidden, Settings; the Channels header: a new channel; a
channel's row: leave, delete; a user's row: block or unblock; the message
box: the paper clip, a file to send; a file offered: accept, decline; a server's new key: compare
and accept).`

func (u *UI) showHelp() {
	text := keysText
	if !u.kitty {
		// an older terminal: the window's keys it cannot send, on Alt+
		// (the owner, 2026-11-18: said only where the terminal needs it)
		text += "\n\nThis terminal cannot send Shift+Enter or Ctrl+,: they are on Alt+ that key here\n  Alt+Enter     a new line in the message\n  Alt+,         Settings"
	}
	u.showText("Keyboard", text)
}

// bindKeys puts the window's keys an older terminal cannot send (Shift+Enter,
// Ctrl+,) on Alt+ that key as well, once the terminal has told whether it
// speaks the kitty keyboard protocol (Start); under it, the window's alone.
func (u *UI) bindKeys() {
	terminalKeys(u.app)
	u.kitty = u.app.Terminal().Capabilities.KittyKeyboard
	if u.kitty {
		return
	}
	u.app.Bind("edit.newline", "alt+enter", "shift+enter")
	u.app.Bind("chat.settings", "alt+,", "ctrl+,")
}

// showAbout is Settings' About: the five things chat.AboutItems names
// and nothing else (the owner, 2026-11-16), a line each to select and
// copy.
func (u *UI) showAbout() {
	st, err := u.client.Status()
	if err != nil {
		u.fail(err)
		return
	}
	var b strings.Builder
	for _, item := range chat.AboutItems(st) {
		fmt.Fprintf(&b, "%-13s %s\n", item[0], item[1])
	}
	u.showText("About", strings.TrimRight(b.String(), "\n"))
}

// setServer is Settings' Server: that server, connected at once (TCP
// only, typed: the owner, 2026-11-16), and what came of it in the
// transcript.
func (u *UI) setServer(typed string) {
	addr, err := chat.ServerAddress(typed)
	if err != nil {
		u.warn(err.Error())
		return
	}
	u.note(widgets.ToneMuted, "Connecting to "+addr+"…")
	// up to a dial's time: off the loop, the answer back on it
	go func() {
		r, err := u.client.SetServer(addr)
		u.post(func() {
			switch {
			case err != nil:
				u.fail(err)
			case r.Connected:
				u.note(widgets.ToneSuccess, "Connected to "+r.Server+".")
			case r.KeyChange:
				// the warning and Compare the keys come with reloadKeys
			default:
				u.warn(r.Problem + ".")
			}
			u.reloadKeys()
			u.drawStatus()
		})
	}()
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
		if p.Connected {
			online++
		}
	}

	// Channels from clientd's conversations; Users every person known,
	// connected first, then by name, with their conversation's unread
	// count and last line.
	var channels, users []chat.Conversation
	byPeer := map[chat.PeerID]chat.Conversation{}
	for _, c := range convs {
		if c.Room != "" {
			channels = append(channels, c)
		} else {
			byPeer[c.Peer] = c
		}
	}
	for _, p := range peers {
		c := byPeer[p.ID]
		c.ID, c.Peer, c.Title, c.Connected = chat.DirectConv(p.ID), p.ID, p.DisplayName(), p.Connected
		if !c.Connected && c.Last == "" {
			continue // a stranger: neither here nor a conversation (2026-11-16)
		}
		users = append(users, c)
	}
	sort.SliceStable(users, func(i, j int) bool {
		if users[i].Connected != users[j].Connected {
			return users[i].Connected
		}
		return users[i].Title < users[j].Title
	})

	u.mu.Lock()
	u.convs = append(channels, users...)
	u.nChannels = len(channels)
	u.peerName = names
	u.online = online
	current := u.current
	u.mu.Unlock()

	u.channelList.SetCount(len(channels))
	u.userList.SetCount(len(users))
	u.drawAttach()
	if current == "" && len(channels) > 0 {
		u.selectIndex(0)
	}
	u.markSelected()
}

// markSelected puts each list's selection on the open conversation; the
// other list's selection is not drawn (paintConv).
func (u *UI) markSelected() {
	u.mu.Lock()
	at, n := -1, u.nChannels
	for i, c := range u.convs {
		if c.ID == u.current {
			at = i
		}
	}
	u.mu.Unlock()
	switch {
	case at >= 0 && at < n:
		u.channelList.SetSelected(at)
	case at >= n:
		u.userList.SetSelected(at - n)
	}
	u.channelList.Invalidate()
	u.userList.Invalidate()
}

// togglePane hides the left pane, or shows it again, and keeps it in the
// terminal's settings file (the owner, 2026-11-15).
// The cursor goes back to the composer, where it lives.
func (u *UI) togglePane() {
	u.setPaneHidden(!u.left.Hidden(), true)
	u.composer.Focus()
}

func (u *UI) setPaneHidden(hidden, keep bool) {
	u.left.SetHidden(hidden)
	if hidden {
		u.paneBtn.SetTitle("Show")
		u.paneBtn.SetIcon(ui.Glyph(string(goframeworkglyphs.ArrowRight)))
	} else {
		u.paneBtn.SetTitle("Hide")
		u.paneBtn.SetIcon(ui.Glyph(string(goframeworkglyphs.ArrowLeft)))
	}
	if keep {
		p, _ := LoadPrefs(prefsFile)
		p.PaneHidden = hidden
		if err := SavePrefs(prefsFile, p); err != nil {
			u.fail(err)
		}
	}
}

// paintConv draws a row of the conversation list: whether the peer is
// connected (a green dot, else a muted one), or the
// channel's mark, the name, the unread count, and the last line said,
// muted, in what room is left.
func (u *UI) paintConv(painter *ui.Painter, i int, style ui.Style) {
	u.mu.Lock()
	if i < 0 || i >= len(u.convs) {
		u.mu.Unlock()
		return
	}
	c := u.convs[i]
	open := c.ID == u.current
	u.mu.Unlock()
	theme := painter.Theme()
	if !open {
		// a list's selection is drawn on the open conversation alone: the
		// other list's stays where it was, unlit
		style = theme.Text
	}
	x := 1
	mark, markStyle := "#", withGround(theme.Accent, style)
	if c.Room == "" {
		// a user (the owner, 2026-11-16): ● green when connected now, ○
		// gray when not but with a conversation here, nothing otherwise;
		// the shapes differ too, for a terminal without colours
		switch {
		case c.Connected:
			mark, markStyle = "●", withGround(theme.Success, style)
		case c.Last != "":
			mark, markStyle = "○", withGround(theme.Muted, style)
		default:
			mark = " "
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
	if c.Room != "" && c.Members > 0 {
		return fmt.Sprintf("%d", c.Members) + map[bool]string{true: "  " + line, false: ""}[line != ""]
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

	u.markSelected()
	u.reloadMessages()
	u.pane.SetSelected("")
	u.pane.End()
	u.drawHeadline()
	u.drawStatus()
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
	u.drawOfferBar()
	conv := u.currentConv()
	if conv == "" {
		u.pane.SetEmpty("Nothing selected yet. Peers appear on the left a few seconds after they start; Ctrl+N joins a channel; Settings › Keyboard lists every key.")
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
	mine := m.From == self || m.Mine
	nick := transcript.Span{Text: who + "  ", Tone: widgets.ToneAccent, Bold: true}
	if mine {
		// Mine are marked, not moved right: a right-aligned line breaks
		// the column of names and wraps badly in a narrow terminal (the
		// owner's round 8, 2026-11-16). "me" in the theme's accent, not
		// my nick in the colour my id gives, stands apart from the rest.
		who = "me"
		nick = transcript.Span{Text: who + "  ", Tone: widgets.ToneAccent, Bold: true}
	} else if c, err := colors.Hex(chat.ColorForID(m.From)); err == nil {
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
	if mine {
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

// drawHeadline is what stands in for a header now (none over the
// conversation, the owner 2026-11-15): who is typing, over the composer,
// and the selected conversation's buttons under the list.
func (u *UI) drawHeadline() {
	conv := u.currentConv()
	u.drawActions(conv)
	u.mu.Lock()
	who := u.typing[conv]
	names := u.peerName
	u.mu.Unlock()
	line := ""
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
		line = " " + strings.Join(list, ", ") + " is typing…"
	}
	u.typingLine.SetText(line)
	u.typingLine.SetHidden(line == "")
}

// drawActions shows the selected conversation's buttons.
func (u *UI) drawActions(conv chat.ConversationID) {
	room, peer := "", chat.ConvPeer(conv)
	if conv.IsRoom() {
		room = conv.Room()
	}
	u.leaveBtn.SetHidden(room == "")
	u.deleteBtn.SetHidden(room == "" || room == chat.DefaultRoom)
	u.blockBtn.SetHidden(peer == "")
	if peer != "" {
		blocked := false
		if peers, err := u.client.Peers(); err == nil {
			for _, p := range peers {
				if p.ID == peer {
					blocked = p.Blocked
				}
			}
		}
		u.blockShowsUnblock = blocked
		if blocked {
			u.blockBtn.SetTitle("Unblock")
			u.blockBtn.SetIcon(ui.Glyph(string(goframeworkglyphs.Unlock)))
		} else {
			u.blockBtn.SetTitle("Block")
			u.blockBtn.SetIcon(ui.Glyph(string(goframeworkglyphs.Lock)))
		}
	}
}

func (u *UI) leaveSelected() {
	if conv := u.currentConv(); conv.IsRoom() {
		u.leaveChannel(conv.Room())
	}
}

func (u *UI) deleteSelected() {
	if conv := u.currentConv(); conv.IsRoom() && conv.Room() != chat.DefaultRoom {
		u.confirmDelete(conv.Room())
	}
}

func (u *UI) blockSelected() {
	peer := chat.ConvPeer(u.currentConv())
	if peer == "" {
		return
	}
	u.setBlocked(!u.blockShowsUnblock, peer)
	u.drawHeadline()
}

// confirmDelete asks, then deletes room for everybody; Cancel is the
// default (it is everybody's channel).
func (u *UI) confirmDelete(room string) {
	if room == chat.DefaultRoom {
		u.warn("#default cannot be deleted")
		return
	}
	var dialog *widgets.Dialog
	cancel := widgets.NewButton("Cancel", func() { dialog.Close() })
	del := widgets.NewButton("Delete", func() {
		dialog.Close()
		if err := u.client.DeleteRoom(room); err != nil {
			u.fail(err)
			return
		}
		u.selectConv(chat.RoomConv(chat.DefaultRoom))
	})
	text := widgets.NewLabel("Everyone in it moves to #default.")
	dialog = widgets.ShowDialog(u.app, "Delete #"+room+"? — Escape cancels", text, cancel, del)
	cancel.Focus()
	u.deleteDialog = dialog
}

// drawStatus says who joined where in the top bar, and what is wrong, if
// anything, in the line under it (the status line's job before
// 2026-11-14).
func (u *UI) drawStatus() {
	u.mu.Lock()
	self, up, st, reason := u.self, u.up, u.status, u.reason
	u.mu.Unlock()
	// "nick @ server-ip" and nothing else, as the window's title bar.
	// nick@server:port/where, as the window's title (the owner, 2026-11-15)
	where := ""
	if conv := u.currentConv(); conv.IsRoom() {
		where = "#" + conv.Room()
	} else if peer := chat.ConvPeer(conv); peer != "" {
		u.mu.Lock()
		where = u.peerName[peer]
		u.mu.Unlock()
		if where == "" {
			where = chat.ShortID(peer)
		}
	}
	u.joined.SetText(" " + chat.Title(self.Nick, st, up, where))
	text := ""
	switch {
	case !up:
		text = "comms-chat-lan-clientd is not answering — reconnecting…"
	case u.keyChangeShown():
		text = "WARNING: the server's key changed — refused until accepted."
	case !st.Connected && st.Server != "" && st.Server != chat.ServerNotSet:
		text = "The server is unreachable — showing what this machine already has."
		if why, ok := strings.CutPrefix(reason, "server: "); ok && why != "" {
			text += " (" + why + ")"
		}
	}
	u.problem.SetText(" " + text)
	u.compareBtn.SetHidden(!u.keyChangeShown())
	u.problemRow.SetHidden(text == "")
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
