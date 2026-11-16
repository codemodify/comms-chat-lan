package chatclientd

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/codemodify/comms-chat-lan/chat"
	"goframework.io/vfs"
	disk "goframework.io/vfs-source-disk"
)

// The server to dial. comms-chat-lan speaks TCP only and discovers
// nothing (the owner, 2026-11-16): the server is the address the person
// typed in Settings › Me, kept in the profile (server.json, beside the
// history), unless --server or COMMS_CHAT_LAN_SERVER override it for the
// run; once the person sets one in this run, theirs wins.

type serverFile struct {
	Server string `json:"server"`
}

func serverPath(dir string) string { return filepath.Join(dir, "server.json") }

// loadServer is the profile's server, "" with none (or none readable).
func loadServer(dir string) string {
	if dir == "" {
		return ""
	}
	b, err := os.ReadFile(serverPath(dir))
	if err != nil {
		return ""
	}
	var f serverFile
	if json.Unmarshal(b, &f) != nil {
		return ""
	}
	addr, err := chat.ServerAddress(f.Server)
	if err != nil {
		return ""
	}
	return addr
}

func saveServer(dir, addr string) error {
	if dir == "" {
		return nil
	}
	b, err := json.Marshal(serverFile{Server: addr})
	if err != nil {
		return err
	}
	return disk.WriteFile(serverPath(dir), append(b, '\n'), vfs.Mode(0o600))
}

// targetLocked is the address to dial and where it comes from: "--server"
// (Addr), "COMMS_CHAT_LAN_SERVER", "settings"; "" and "" with none. d.mu
// is held.
func (d *Daemon) targetLocked() (addr, from string) {
	if !d.setByHand {
		if a, err := chat.ServerAddress(d.Addr); err == nil {
			return a, "--server"
		}
		if a, err := chat.ServerAddress(os.Getenv(chat.EnvServer)); err == nil {
			return a, chat.EnvServer
		}
	}
	if d.saved != "" {
		return d.saved, "settings"
	}
	return "", ""
}

// ServerFrom is where the address dialled comes from (targetLocked).
func (d *Daemon) ServerFrom() (addr, from string) {
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.targetLocked()
}

// setServerWait is how long SetServer waits for the link to come up at
// the new address or fail there: one dial and its handshake, and a little.
const setServerWait = dialTimeout + 3*time.Second

// SetServer makes typed the server: checked (chat.ServerAddress), kept in
// the profile, and dialled at once, the link to the one before closed. It
// answers once the link is up there or an attempt failed (or after
// setServerWait, still trying), so the person sees what came of it. A
// key refused there is held as Status' KeyChange, as on any connection.
func (d *Daemon) SetServer(typed string) (chat.ServerResult, error) {
	addr, err := chat.ServerAddress(typed)
	if err != nil {
		return chat.ServerResult{}, err
	}
	if err := saveServer(d.Store.Dir(), addr); err != nil {
		return chat.ServerResult{}, errors.New("the server was not kept: " + err.Error())
	}
	d.mu.Lock()
	before, _ := d.targetLocked()
	d.saved, d.setByHand = addr, true
	same := before == addr && d.connected && d.server == addr
	var old *serverConn
	if !same {
		old = d.conn
		if d.server != addr {
			d.movedTo = addr
		}
		d.server = ""
	}
	tries := d.tries
	d.mu.Unlock()
	d.logf("the server is %s now (set by hand)", addr)
	if same {
		return chat.ServerResult{Server: addr, Connected: true}, nil
	}
	if old != nil {
		old.close()
	}
	d.nudge()
	d.emit(chat.Event{Kind: chat.EventStatus, Text: "connecting to " + addr})

	deadline := time.Now().Add(setServerWait)
	for time.Now().Before(deadline) {
		d.mu.Lock()
		up := d.connected && d.server == addr
		failed := d.tries > tries && d.triedAddr == addr
		problem, held := "", false
		if failed {
			held = errors.Is(d.triedErr, errKeyHeld)
			problem = chat.LinkProblem(addr, strings.TrimSpace(d.triedErr.Error()), held)
		}
		d.mu.Unlock()
		if up {
			return chat.ServerResult{Server: addr, Connected: true}, nil
		}
		if failed {
			return chat.ServerResult{Server: addr, Problem: problem, KeyChange: held}, nil
		}
		time.Sleep(50 * time.Millisecond)
	}
	return chat.ServerResult{Server: addr, Problem: "still trying to reach " + addr}, nil
}
