package chatserver

import (
	"encoding/json"
	"os"
	"path/filepath"
	"sort"

	"github.com/codemodify/comms-chat-lan/chat"
	"github.com/codemodify/comms-chat-lan/chatwire"
	"goframework.io/vfs"
	disk "goframework.io/vfs-source-disk"
)

// Deleted rooms. A room deleted while some of its members were away
// would come back when they enrol, because a client's own room list wins
// at its hello. So the server keeps the names it deleted (in
// deleted-rooms.json in its data folder) until somebody joins one again:
// a hello naming one is given #default in its place and told (FrameMoved).

func (s *Server) deletedPath() string {
	if s.Store.Dir() == "" {
		return ""
	}
	return filepath.Join(s.Store.Dir(), "deleted-rooms.json")
}

// loadDeleted reads the deleted names once.
func (s *Server) loadDeletedLocked() {
	if s.deleted != nil {
		return
	}
	s.deleted = map[string]bool{}
	if path := s.deletedPath(); path != "" {
		if b, err := os.ReadFile(path); err == nil {
			var names []string
			if json.Unmarshal(b, &names) == nil {
				for _, n := range names {
					s.deleted[chat.CanonRoom(n)] = true
				}
			}
		}
	}
}

func (s *Server) saveDeletedLocked() {
	path := s.deletedPath()
	if path == "" {
		return
	}
	names := make([]string, 0, len(s.deleted))
	for n := range s.deleted {
		names = append(names, n)
	}
	sort.Strings(names)
	b, _ := json.Marshal(names)
	if err := disk.WriteFile(path, append(b, '\n'), vfs.Mode(0o600)); err != nil {
		s.logf("keeping the deleted rooms: %v", err)
	}
}

func (s *Server) markDeleted(room string) {
	s.delMu.Lock()
	defer s.delMu.Unlock()
	s.loadDeletedLocked()
	s.deleted[room] = true
	s.saveDeletedLocked()
}

// undelete forgets that room was deleted: somebody made it again.
func (s *Server) undelete(room string) {
	s.delMu.Lock()
	defer s.delMu.Unlock()
	s.loadDeletedLocked()
	if s.deleted[room] {
		delete(s.deleted, room)
		s.saveDeletedLocked()
	}
}

// helloRooms is a hello's rooms with the deleted ones replaced by
// #default, and the deleted ones it named.
func (s *Server) helloRooms(rooms []string) (kept, gone []string) {
	s.delMu.Lock()
	s.loadDeletedLocked()
	for _, r := range rooms {
		if s.deleted[r] {
			gone = append(gone, r)
		} else {
			kept = append(kept, r)
		}
	}
	s.delMu.Unlock()
	if len(gone) > 0 && !hasRoom(kept, chat.DefaultRoom) {
		kept = append(kept, chat.DefaultRoom)
	}
	return kept, gone
}

// tellMoved sends c a FrameMoved for each room of its hello that was
// deleted while it was away.
func (s *Server) tellMoved(c *clientConn, gone []string) {
	for _, r := range gone {
		c.send(chatwire.Frame{Type: chatwire.FrameMoved, Room: r})
	}
}
