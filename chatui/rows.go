package chatui

import (
	"github.com/codemodify/comms-chat-lan/chat"
	"goframework.io/desktop-ui-widgets"
	"goframework.io/desktop-ui/layout"
	"goframework.io/desktop-ui/style"
	"goframework.io/desktop-ui/widget"
	"goframework.io/graphics-paint2d"
)

// A conversation's controls are in its row (the owner, 2026-11-15: no
// header over the conversation): a channel's Leave and Delete (none on
// #default), a user's Block or Unblock. They float at the end of the row
// under the pointer (desktop-ui-widgets' ListView.OnHover and RowRect,
// goframework R259), else of the selected row, so the keyboard reaches
// them with Tab too.

// rowActions is a list with a strip of buttons over one of its rows.
type rowActions struct {
	widget.Base
	s       *session
	list    *widgets.ListView
	strip   *widgets.FlexBox
	buttons []*widgets.IconButton
	index   func(row int) int // the row's place in s.convs
	target  int               // the row the strip is on, -1 none
}

func (s *session) newRowActions(list *widgets.ListView, index func(int) int) *rowActions {
	r := &rowActions{s: s, list: list, index: index, target: -1}
	r.strip = widgets.NewRow().WithGap(2).WithAlign(layout.AlignCenter)
	r.Init(r)
	r.Add(list)
	r.Add(r.strip)
	list.OnHover = func(row int) {
		if row < 0 && r.stripHovered() {
			return // the pointer went onto the strip itself
		}
		s.drawRowActions()
	}
	return r
}

// add puts a button on the strip, doing what to the row it is on.
func (r *rowActions) add(icon style.ToolIcon, name, what string) *widgets.IconButton {
	b := widgets.NewIconButton(icon, name, func() { r.s.rowAction(r, what) })
	b.Flat = true
	r.strip.Add(b)
	r.buttons = append(r.buttons, b)
	return b
}

// stripHovered reports whether the pointer is on one of the strip's
// buttons.
func (r *rowActions) stripHovered() bool {
	for _, b := range r.buttons {
		if b.Visible() && b.Hovered() {
			return true
		}
	}
	return false
}

// conv is the conversation of row i of this list, "" for none.
func (r *rowActions) conv(row int) chat.ConversationID {
	if row < 0 {
		return ""
	}
	r.s.mu.Lock()
	defer r.s.mu.Unlock()
	i := r.index(row)
	if i < 0 || i >= len(r.s.convs) {
		return ""
	}
	return r.s.convs[i].ID
}

// drawRowActions puts each list's strip over its hovered row, else its
// selected one, with that conversation's buttons named for it.
func (s *session) drawRowActions() {
	for _, r := range []*rowActions{s.channelRows, s.userRows} {
		if r != nil {
			r.draw()
		}
	}
}

func (r *rowActions) draw() {
	s := r.s
	target := r.list.HoverIndex()
	if target < 0 {
		target = r.list.Selected
	}
	conv := r.conv(target)
	name := func(b *widgets.IconButton, text string) {
		if b.Action != text {
			b.Action, b.Tip = text, text
			b.SetAccessibleName(text)
			b.Invalidate()
		}
	}
	if r == s.channelRows && conv.IsRoom() {
		room := conv.Room()
		s.deleteBtn.SetVisible(room != chat.DefaultRoom)
		name(s.leaveBtn, "Leave #"+room)
		name(s.deleteBtn, "Delete #"+room+": everyone in it moves to #default")
	}
	if r == s.userRows {
		if peer := convPeer(conv); peer != "" {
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
	}
	if conv == "" {
		target = -1
	}
	r.target = target
	r.Arrange(r.Bounds())
	r.Invalidate()
}

// rowAction runs what a strip's button does to the row it is on.
func (s *session) rowAction(r *rowActions, what string) {
	conv := r.conv(r.target)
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
