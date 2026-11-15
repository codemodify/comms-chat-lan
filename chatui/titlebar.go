package chatui

import (
	"strings"

	"github.com/codemodify/comms-chat-lan/chat"
	"goframework.io/desktop-ui-widgets"
	"goframework.io/desktop-ui/layout"
	"goframework.io/desktop-ui/style"
	"goframework.io/desktop-ui/widget"
)

// The window has no menu bar and no status bar (the owner, 2026-11-14).
// Its title bar holds the controls, as comms-mail's does: Join a room and
// Who is here at its start, the joined line in its middle ("wobbly-otter
// @ 192.168.1.20 · 3 here of 5 known"), and Settings at its end, just
// before the caption buttons. It is the caption of the frame desktop-ui
// draws (free space moves the window), or the first row under the
// desktop's own frame. What used to be a status bar's warning is a strip
// under it, there only while something is wrong.

func (s *session) buildTitleBar() {
	s.joinBtn = widgets.NewIconButton(style.IconPlus, "Join a room: type its name (Ctrl+N)", s.promptJoinRoom)
	s.whoBtn = widgets.NewIconButton(style.IconUser, "Who is here: everyone on this server, their presence, address and rooms", s.showPeers)
	s.settingsBtn = widgets.NewIconButton(style.IconSettings, "Settings", func() { s.showSettings(tabYou) })
	start := widgets.NewRow(s.joinBtn, s.whoBtn).WithGap(4).WithAlign(layout.AlignCenter)
	// The joined line is the window's title, which the header bar paints
	// in its free space as the look paints a caption's title (its ink on
	// Windows 95's blue band as on Adwaita's grey); the free space still
	// moves the window.
	s.head = widgets.NewHeaderBar([]widget.Component{start}, nil, []widget.Component{s.settingsBtn})
	s.head.ShowTitle = true
}

// drawTitle says who joined where, and how many are here: the window's
// title, painted in the title bar (and the task bar's entry: two of these
// side by side are told apart).
func (s *session) drawTitle(joined, people string) {
	text := joined + "  ·  " + people
	if s.joinedText != text {
		s.joinedText = text
		if s.win != nil {
			s.win.SetTitle(text)
			s.head.Invalidate()
		}
	}
	tip := "Who is here: everyone on this server, their presence, address and rooms (" + people + ")"
	if s.whoBtn.Tip != tip {
		s.whoBtn.Tip = tip
		s.whoBtn.SetAccessibleDescription(people)
	}
}

func (s *session) buildProblemBar() {
	s.problemText = widgets.NewLabel("")
	s.problemText.Tone = widgets.ToneWarning
	s.problemText.SetAccessibleName("Connection")
	s.problemBar = widgets.NewRow(s.problemText).WithGap(8).WithPadding(12, 6, 12, 6)
	s.problemBar.AddFlex(widgets.NewSpacer(), 1)
	s.problemBar.SetVisible(false)
}

// drawProblem shows text in the strip, or takes the strip away for "".
func (s *session) drawProblem(text string) {
	if text == "" {
		if s.problemBar.Visible() {
			s.problemBar.SetVisible(false)
			s.relayout()
		}
		return
	}
	if s.problemText.Text != text || !s.problemBar.Visible() {
		s.problemText.SetText(text)
		s.problemBar.SetVisible(true)
		s.relayout()
	}
}

// problemText is what is wrong, in a sentence, or "" when nothing is:
// clientd not answering (the window reconnects by itself), or the server
// unreachable (clientd tries again by itself), with clientd's reason when
// it gave one. A key change has a strip of its own (serverkey.go).
// Looking for a server at the start is not a problem: the joined line
// says it.
func problemText(daemonUp, connected bool, server, note string, keyChange bool) string {
	switch {
	case keyChange:
		return ""
	case !daemonUp:
		return "comms-chat-lan-clientd is not answering — reconnecting…"
	case connected || server == "" || server == "not found yet":
		return ""
	}
	text := "The server is unreachable — showing what this machine already has."
	if reason, ok := strings.CutPrefix(note, "server: "); ok && reason != "" {
		text += " (" + reason + ")"
	}
	return text
}

// drawConvTools shows the open conversation's own buttons: Leave for a
// room; Block, or Unblock, for a peer.
func (s *session) drawConvTools(conv chat.ConversationID) {
	room := conv.IsRoom()
	peer := convPeer(conv)
	s.mu.Lock()
	blocked := s.peers[peer].Blocked
	s.mu.Unlock()
	icon, name := style.IconLock, "Block this peer: drop their messages on this machine"
	if blocked {
		icon, name = style.IconLockOpen, "Unblock this peer"
	}
	if s.blockBtn.Icon != icon || s.blockBtn.Action != name {
		s.blockBtn.Icon, s.blockBtn.Action, s.blockBtn.Tip = icon, name, name
		s.blockBtn.SetAccessibleName(name)
		s.blockBtn.Invalidate()
	}
	if s.leaveBtn.Visible() != room || s.blockBtn.Visible() != (peer != "") {
		s.leaveBtn.SetVisible(room)
		s.blockBtn.SetVisible(peer != "")
		s.relayout()
	}
}
