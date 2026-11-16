package chatui

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sort"

	"github.com/codemodify/comms-chat-lan/chat"
	"goframework.io/desktop-ui-widgets"
	"goframework.io/desktop-ui/layout"
	"goframework.io/desktop-ui/style"
	"goframework.io/desktop-ui/widget"
	"goframework.io/graphics-paint2d"
	"goframework.io/vfs"
	disk "goframework.io/vfs-source-disk"
)

// The left pane (the owner, 2026-11-15): the Channels list over the Users
// list, each with a small header and scrolling on its own, the split
// between them dragged. Users is everyone the server knows, "•" for those
// connected now; a click opens the direct conversation. The pane is hidden
// and shown by the title bar's first button, and remembered.

// buildLists makes the two lists and the pane that holds them.
func (s *session) buildLists() {
	s.channelList = widgets.NewListView(0, s.channelLabel, func(i int) { s.selectIndex(i) })
	s.userList = widgets.NewListView(0, s.userLabel, func(i int) { s.selectIndex(s.nChannels + i) })
	s.userList.RowPaint = s.paintUser
	for list, name := range map[*widgets.ListView]string{s.channelList: "Channels", s.userList: "Users"} {
		list.Sidebar = true
		// The letters in this window are shortcuts and text, never a
		// type-ahead search through a list.
		list.DisableTypeAhead = true
		list.SetAccessibleName(name)
	}
	s.channelRows = s.newRowActions(s.channelList, func(i int) int { return i })
	s.userRows = s.newRowActions(s.userList, func(i int) int { return s.nChannels + i })
	s.leaveBtn = s.channelRows.add(style.IconQuit, "Leave the channel", "leave")
	s.deleteBtn = s.channelRows.add(style.IconTrash, "Delete the channel", "delete")
	s.blockBtn = s.userRows.add(style.IconLock, "Block", "block")

	// The Channels header carries New channel, a + at its end (the owner,
	// 2026-11-16: it left the title bar).
	s.joinBtn = widgets.NewIconButton(style.IconPlus, "New channel, or join one (Ctrl+N)", s.promptJoinRoom)
	s.joinBtn.Flat = true
	section := func(title string, rows *rowActions, end widget.Component) *widgets.FlexBox {
		head := widgets.NewLabel(title)
		head.Tone = widgets.ToneMuted
		row := widgets.NewRow(head).WithAlign(layout.AlignCenter).WithPadding(6, 2, 4, 2)
		row.AddFlex(widgets.NewSpacer(), 1)
		if end != nil {
			row.Add(end)
		}
		col := widgets.NewColumn(row).WithGap(0)
		col.AddFlex(rows, 1)
		return col
	}
	lists := widgets.NewSplitter(widgets.SplitRows, section("Channels", s.channelRows, s.joinBtn), section("Users", s.userRows, nil))
	lists.Ratio = 0.5
	s.left = widgets.NewColumn().WithGap(0)
	s.left.AddFlex(lists, 1)
}

// setConvs takes the conversations clientd lists: its channels for the
// first list, and every person known (s.peers) for the second, with the
// unread counts of their conversations.
func (s *session) setConvs(convs []chat.Conversation) {
	var channels []chat.Conversation
	unread := map[chat.PeerID]int{}
	last := map[chat.PeerID]chat.Conversation{}
	for _, c := range convs {
		if c.Room != "" {
			channels = append(channels, c)
		} else {
			unread[c.Peer] = c.Unread
			last[c.Peer] = c
		}
	}
	s.mu.Lock()
	var users []chat.Conversation
	for id, p := range s.peers {
		if id == s.self.ID {
			continue
		}
		c := last[id]
		c.ID, c.Peer, c.Title, c.Connected, c.Color = chat.DirectConv(id), id, p.DisplayName(), p.Connected, p.Color
		if !c.Connected && c.Last == "" {
			continue // a stranger: neither here nor a conversation (2026-11-16)
		}
		users = append(users, c)
	}
	// Those here first, then by name: the list is who is around.
	sort.Slice(users, func(i, j int) bool {
		if users[i].Connected != users[j].Connected {
			return users[i].Connected
		}
		return users[i].Title < users[j].Title
	})
	s.nChannels = len(channels)
	s.convs = append(channels, users...)
	s.unreadOf = unread
	current := s.current
	s.mu.Unlock()

	s.channelList.Count, s.userList.Count = len(channels), len(users)
	if current == "" && len(channels) > 0 {
		s.selectIndex(0)
	}
	s.markSelected()
	s.channelList.Invalidate()
	s.userList.Invalidate()
	s.relayout()
	s.drawRowActions()
}

// markSelected shows the open conversation in its list, and none in the
// other. The order changes whenever somebody speaks, so the selection is
// put back by conversation, never by index.
func (s *session) markSelected() {
	s.mu.Lock()
	at := -1
	for i, c := range s.convs {
		if c.ID == s.current {
			at = i
		}
	}
	n := s.nChannels
	s.mu.Unlock()
	s.channelList.Selected, s.userList.Selected = -1, -1
	switch {
	case at >= 0 && at < n:
		s.channelList.Selected = at
		s.channelList.EnsureVisible(at)
	case at >= n:
		s.userList.Selected = at - n
		s.userList.EnsureVisible(at - n)
	}
	s.channelList.Invalidate()
	s.userList.Invalidate()
	s.drawRowActions()
}

func (s *session) channelLabel(i int) string {
	s.mu.Lock()
	defer s.mu.Unlock()
	if i < 0 || i >= s.nChannels {
		return ""
	}
	c := s.convs[i]
	label := "# " + c.Room
	if c.Members > 0 {
		label += fmt.Sprintf("   %d", c.Members)
	}
	if c.Unread > 0 {
		label += fmt.Sprintf("   (%d)", c.Unread)
	}
	return label
}

// A user's status (the owner, 2026-11-16): connected to the server now
// (a green dot), not connected but with a conversation here (a gray one),
// or neither: listed all the same, with no dot (everyone the server knows
// is someone to write to). The words say it too, for a screen reader and a
// monochrome pack: the row's accessible name ends ", connected" or ", not
// connected"; the dots differ in shape as well (filled, hollow).
type userStatus int

const (
	userUnknown   userStatus = iota // neither
	userHistory                     // not connected, a conversation here
	userConnected                   // connected now
)

func (s *session) userAt(i int) (chat.Conversation, userStatus, int, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	i += s.nChannels
	if i < s.nChannels || i >= len(s.convs) {
		return chat.Conversation{}, userUnknown, 0, false
	}
	c := s.convs[i]
	st := userUnknown
	switch {
	case c.Connected:
		st = userConnected
	case c.Last != "":
		st = userHistory
	}
	return c, st, s.unreadOf[c.Peer], true
}

// userLabel is a user's row in words: the name, the status, the unread.
func (s *session) userLabel(i int) string {
	c, st, unread, ok := s.userAt(i)
	if !ok {
		return ""
	}
	label := c.Title
	switch st {
	case userConnected:
		label += ", connected"
	case userHistory:
		label += ", not connected"
	}
	if unread > 0 {
		label += fmt.Sprintf(", %d unread", unread)
	}
	return label
}

// paintUser draws a user's row: the look's row with the status dot before
// the name (green filled when connected, a gray ring with history, none
// otherwise), the unread count after it.
func (s *session) paintUser(ctx *paint2d.Context, b paint2d.Rect, i int, st style.ControlState) bool {
	c, status, unread, ok := s.userAt(i)
	lk := s.userList.Look()
	if !ok || lk == nil {
		return false
	}
	text := "    " + c.Title
	if unread > 0 {
		text += fmt.Sprintf("   (%d)", unread)
	}
	lk.DrawListRow(ctx, b, st, text)
	pal := lk.Palette()
	d := style.Dip(lk, 8)
	dot := paint2d.XYWH(b.Min.X+style.Dip(lk, 8), b.Min.Y+(b.Dy()-d)/2, d, d)
	switch status {
	case userConnected:
		ctx.DrawOval(dot, paint2d.Fill(pal.Success))
	case userHistory:
		ctx.DrawOval(dot.Inset(style.Dip(lk, 0.75)), paint2d.StrokePaint(pal.TextMuted, style.Dip(lk, 1.5)))
	}
	return true
}

// whereName is the open conversation for the title: a channel's name or
// a person's nickname; "" with none open.
func (s *session) whereName() string {
	conv := s.currentConv()
	if conv.IsRoom() {
		return "#" + conv.Room()
	}
	if peer := convPeer(conv); peer != "" {
		return s.peerName(peer)
	}
	return ""
}

// togglePane hides the left pane, or shows it again, and remembers it.
func (s *session) togglePane() { s.setPaneHidden(!s.paneHidden, true) }

// setPaneHidden takes the left pane out (the conversation then has the
// whole width) or puts it back.
func (s *session) setPaneHidden(hidden, keep bool) {
	if hidden == s.paneHidden || s.body == nil {
		return
	}
	s.paneHidden = hidden
	if hidden {
		s.body.Remove(s.split)
		s.split.Remove(s.right)
		s.body.AddFlex(s.right, 1)
	} else {
		s.body.Remove(s.right)
		s.split.Add(s.right)
		s.body.AddFlex(s.split, 1)
	}
	name := "Hide the list (Alt+W)"
	if hidden {
		name = "Show the list (Alt+W)"
	}
	// the sidebar icon, latched while the list shows (goframework R286
	// asks for a sidebar icon of its own)
	s.paneBtn.Checked = !hidden
	s.paneBtn.Action, s.paneBtn.Tip = name, name
	s.paneBtn.SetAccessibleName(name)
	s.paneBtn.Invalidate()
	if keep {
		p := loadGUIPrefs()
		p.PaneHidden = hidden
		saveGUIPrefs(p)
	}
	s.fitMinSize()
	s.relayout()
}

// The window's floor (the owner, 2026-11-16: a small window): the
// conversation and its message box alone with the list hidden; a narrow
// list beside them with it shown. 1x design pixels.
const (
	minConversationW = 320
	minWindowH       = 300
	minListW         = 170
)

// fitMinSize sets the window's minimum for the list shown or hidden.
func (s *session) fitMinSize() {
	if s.win == nil {
		return
	}
	w := float32(minConversationW)
	if !s.paneHidden {
		w += minListW
	}
	s.win.SetMinSize(w, minWindowH)
	// the list shown in a window narrowed while it was hidden: the window
	// grows to take it, the conversation keeping its floor
	if cw, ch := s.win.Size(); cw > 0 && cw < int(w) {
		s.win.SetSize(int(w), max(ch, minWindowH))
	}
}

// guiPrefs is what the window keeps of its own besides its theme:
// ~/.config/comms-chat-lan/comms-chat-lan-client-gui.json.
type guiPrefs struct {
	PaneHidden bool `json:"paneHidden,omitempty"`
}

// prefsFile is where (SetPrefsFile); "" keeps nothing past the run.
var prefsFile string

// SetPrefsFile says where the window keeps its own settings.
func SetPrefsFile(path string) { prefsFile = path }

// PrefsFile is the window's settings file.
func PrefsFile() string { return chat.ConfigFile("comms-chat-lan-client-gui.json") }

func loadGUIPrefs() guiPrefs {
	var p guiPrefs
	if prefsFile == "" {
		return p
	}
	b, err := os.ReadFile(prefsFile)
	if errors.Is(err, fs.ErrNotExist) || err != nil {
		return p
	}
	_ = json.Unmarshal(b, &p)
	return p
}

func saveGUIPrefs(p guiPrefs) {
	if prefsFile == "" {
		return
	}
	b, _ := json.MarshalIndent(p, "", "  ")
	_ = os.MkdirAll(filepath.Dir(prefsFile), 0o700)
	_ = disk.WriteFile(prefsFile, append(b, '\n'), vfs.Mode(0o600))
}
