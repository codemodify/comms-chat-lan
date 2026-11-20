package chatui

import (
	"github.com/codemodify/comms-chat-lan/chat"
	"goframework.io/desktop-ui-widgets"
	"goframework.io/desktop-ui/style"
)

// A conversation's controls are in its row (the owner, 2026-11-15: no
// header over the conversation): a channel's Leave and Delete (none on
// #default), a user's Block or Unblock. The lists draw them at the end of
// the row under the pointer and of the selected row (desktop-ui-widgets'
// ListView.RowActions, goframework R268, in place of the app's own strip
// floated over the list, R259); with the keyboard, Right steps onto the
// selected row's buttons, Left back, Return or Space presses.

// rowActions gives the lists their rows' buttons.
func (s *session) rowActions() {
	s.channelList.RowActions = func(row int) []widgets.RowAction {
		conv := s.convAt(row, false)
		if !conv.IsRoom() {
			return nil
		}
		room := conv.Room()
		acts := []widgets.RowAction{{Icon: style.IconQuit, Tip: "Leave #" + room, OnClick: func() { s.leaveRoom(room) }}}
		if room != chat.DefaultRoom {
			acts = append(acts, widgets.RowAction{Icon: style.IconTrash, Tip: "Delete #" + room + ": everyone in it moves to #default",
				OnClick: func() { s.deleteRoom(room) }})
		}
		return acts
	}
	s.userList.RowActions = func(row int) []widgets.RowAction {
		peer := convPeer(s.convAt(row, true))
		if peer == "" {
			return nil
		}
		who := s.peerName(peer)
		s.mu.Lock()
		blocked := s.peers[peer].Blocked
		s.mu.Unlock()
		toggle := func() { s.setPeerBlocked(peer, !blocked) }
		if blocked {
			return []widgets.RowAction{{Icon: style.IconLockOpen, Tip: "Unblock " + who, OnClick: toggle}}
		}
		return []widgets.RowAction{{Icon: style.IconLock, Tip: "Block " + who + ": drop their messages on this machine", OnClick: toggle}}
	}
}

// convAt is the conversation of row i of the channels' list, or of the
// users' with users, "" for none.
func (s *session) convAt(i int, users bool) chat.ConversationID {
	s.mu.Lock()
	defer s.mu.Unlock()
	if users {
		i += s.nChannels
	} else if i >= s.nChannels {
		return ""
	}
	if i < 0 || i >= len(s.convs) {
		return ""
	}
	return s.convs[i].ID
}

// drawRowActions draws the lists again, so their buttons follow what
// changed (a peer blocked, a channel renamed).
func (s *session) drawRowActions() {
	for _, l := range []*widgets.ListView{s.channelList, s.userList} {
		if l != nil {
			l.Invalidate()
		}
	}
}
