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
	"goframework.io/desktop-ui/style"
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

	section := func(title string, rows *rowActions) *widgets.FlexBox {
		head := widgets.NewLabel(title)
		head.Tone = widgets.ToneMuted
		col := widgets.NewColumn(widgets.NewPad(6, head)).WithGap(0)
		col.AddFlex(rows, 1)
		return col
	}
	lists := widgets.NewSplitter(widgets.SplitRows, section("Channels", s.channelRows), section("Users", s.userRows))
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

func (s *session) userLabel(i int) string {
	s.mu.Lock()
	defer s.mu.Unlock()
	i += s.nChannels
	if i < s.nChannels || i >= len(s.convs) {
		return ""
	}
	c := s.convs[i]
	label := hereMark(c.Connected) + " " + c.Title
	if n := s.unreadOf[c.Peer]; n > 0 {
		label += fmt.Sprintf("   (%d)", n)
	}
	return label
}

// hereMark is a character, not a coloured dot: "•" for a person connected
// to the server now, nothing for one who is not. A painted dot would carry
// its meaning by colour alone in a monochrome theme pack.
func hereMark(connected bool) string {
	if connected {
		return "•"
	}
	return " "
}

// whereName is the open conversation for the title: a channel's name or
// a person's nickname; "" with none open.
func (s *session) whereName() string {
	conv := s.currentConv()
	if conv.IsRoom() {
		return conv.Room()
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
	name, icon := "Hide the channels and users", style.IconArrowLeft
	if hidden {
		name, icon = "Show the channels and users", style.IconArrowRight
	}
	s.paneBtn.Icon, s.paneBtn.Action, s.paneBtn.Tip = icon, name, name
	s.paneBtn.SetAccessibleName(name)
	s.paneBtn.Invalidate()
	if keep {
		p := loadGUIPrefs()
		p.PaneHidden = hidden
		saveGUIPrefs(p)
	}
	s.relayout()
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
