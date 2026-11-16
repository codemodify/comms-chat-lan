package chatui

import (
	"github.com/codemodify/comms-chat-lan/chat"
	"goframework.io/desktop-ui-widgets"
	"goframework.io/desktop-ui/layout"
	"goframework.io/desktop-ui/style"
	"goframework.io/desktop-ui/widget"
	"goframework.io/graphics-paint2d"
)

// A conversation's controls are in its row of the list (the owner,
// 2026-11-15: no header over the conversation): a channel's Leave and
// Delete (none on #default), a peer's Block or Unblock. They float at the
// end of the row under the pointer (desktop-ui-widgets' ListView.OnHover
// and RowRect, goframework R259), else of the selected row, so the
// keyboard reaches them with Tab too.

// rowActions is the list with the strip of buttons over one of its rows.
type rowActions struct {
	widget.Base
	list   *widgets.ListView
	strip  *widgets.FlexBox
	target int // the row the strip is on, -1 none
}

func (s *session) buildRowActions() widget.Component {
	s.leaveBtn = widgets.NewIconButton(style.IconQuit, "Leave the channel", func() { s.rowAction("leave") })
	s.deleteBtn = widgets.NewIconButton(style.IconTrash, "Delete the channel", func() { s.rowAction("delete") })
	s.blockBtn = widgets.NewIconButton(style.IconLock, "Block", func() { s.rowAction("block") })
	for _, b := range []*widgets.IconButton{s.leaveBtn, s.deleteBtn, s.blockBtn} {
		b.Flat = true
	}
	r := &rowActions{list: s.list, target: -1}
	r.strip = widgets.NewRow(s.leaveBtn, s.deleteBtn, s.blockBtn).WithGap(2).WithAlign(layout.AlignCenter)
	r.Init(r)
	r.Add(s.list)
	r.Add(r.strip)
	s.rows = r
	s.list.OnHover = func(row int) {
		if row < 0 && s.stripHovered() {
			return // the pointer went onto the strip itself
		}
		s.drawRowActions()
	}
	return r
}

// stripHovered reports whether the pointer is on one of the strip's
// buttons.
func (s *session) stripHovered() bool {
	for _, b := range []*widgets.IconButton{s.leaveBtn, s.deleteBtn, s.blockBtn} {
		if b.Visible() && b.Hovered() {
			return true
		}
	}
	return false
}

// rowConv is the conversation of row i, "" for none.
func (s *session) rowConv(i int) chat.ConversationID {
	s.mu.Lock()
	defer s.mu.Unlock()
	if i < 0 || i >= len(s.convs) {
		return ""
	}
	return s.convs[i].ID
}

// drawRowActions puts the strip over the hovered row, else the selected
// one, with that conversation's buttons named for it.
func (s *session) drawRowActions() {
	r := s.rows
	if r == nil {
		return
	}
	target := s.list.HoverIndex()
	if target < 0 {
		target = s.list.Selected
	}
	conv := s.rowConv(target)
	room, peer := "", convPeer(conv)
	if conv.IsRoom() {
		room = conv.Room()
	}
	s.leaveBtn.SetVisible(room != "")
	s.deleteBtn.SetVisible(room != "" && room != chat.DefaultRoom)
	s.blockBtn.SetVisible(peer != "")
	name := func(b *widgets.IconButton, text string) {
		if b.Action != text {
			b.Action, b.Tip = text, text
			b.SetAccessibleName(text)
			b.Invalidate()
		}
	}
	if room != "" {
		name(s.leaveBtn, "Leave #"+room)
		name(s.deleteBtn, "Delete #"+room+": everyone in it moves to #default")
	}
	if peer != "" {
		who := s.peerName(peer)
		s.mu.Lock()
		blocked := s.peers[peer].Blocked
		s.mu.Unlock()
		if blocked {
			s.blockBtn.Icon = style.IconLockOpen
			name(s.blockBtn, "Unblock "+who)
		} else {
			s.blockBtn.Icon = style.IconLock
			name(s.blockBtn, "Block "+who+": drop their messages on this machine")
		}
	}
	if conv == "" {
		target = -1
	}
	if r.target != target || conv != "" {
		r.target = target
		r.Arrange(r.Bounds())
		r.Invalidate()
	}
}

// rowAction runs what the strip's button does to the row it is on.
func (s *session) rowAction(what string) {
	conv := s.rowConv(s.rows.target)
	switch {
	case what == "leave" && conv.IsRoom():
		s.leaveRoom(conv.Room())
	case what == "delete" && conv.IsRoom() && conv.Room() != chat.DefaultRoom:
		s.deleteRoom(conv.Room())
	case what == "block" && convPeer(conv) != "":
		peer := convPeer(conv)
		s.mu.Lock()
		blocked := s.peers[peer].Blocked
		s.mu.Unlock()
		s.setPeerBlocked(peer, !blocked)
	}
}

func (r *rowActions) Measure(c layout.Constraints) paint2d.Point { return r.list.Measure(c) }

func (r *rowActions) Arrange(b paint2d.Rect) {
	r.SetBounds(b)
	r.list.Arrange(paint2d.XYWH(0, 0, b.Dx(), b.Dy()))
	row := r.list.RowRect(r.target)
	if row.Empty() {
		r.strip.SetVisible(false)
		r.strip.Arrange(paint2d.Rect{})
		return
	}
	size := r.strip.Measure(layout.Loose(row.Dx(), row.Dy()))
	h := min(size.Y, row.Dy())
	r.strip.SetVisible(true)
	r.strip.Arrange(paint2d.XYWH(row.Max.X-size.X-style.Dip(r.Look(), 4), row.Min.Y+(row.Dy()-h)/2, size.X, h))
}

func (r *rowActions) Paint(*paint2d.Context) {}
