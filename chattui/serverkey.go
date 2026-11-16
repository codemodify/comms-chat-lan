package chattui

import (
	"strings"

	"goframework.io/terminal-ui-widgets"

	"github.com/codemodify/comms-chat-lan/chat"
)

// The keys, on the terminal: /fingerprints shows this machine's key and
// the server's; when clientd refused a server for its key the line under
// the top bar says so for as long as it lasts, the transcript gets the whole warning
// once (with the bell), and /accept-key accepts the key it showed.

// reloadKeys reads Status: where the messages go, the fingerprints, and
// any server refused for its key.
func (u *UI) reloadKeys() {
	st, err := u.client.Status()
	if err != nil {
		return
	}
	u.mu.Lock()
	before := u.keyChange
	u.where = chat.WhereTo(st, true)
	u.status = st
	u.ownKey, u.serverKey, u.keyChange = st.Fingerprint, st.ServerKey, st.KeyChange
	ask := askServer && st.ServerSet == "" && !u.askedServer && u.settings == nil
	if ask {
		u.askedServer = true
	}
	u.mu.Unlock()
	if ask {
		// no server set: Settings asks for it, once a run
		u.post(u.showSettings)
	}
	change := st.KeyChange
	if change != nil && (before == nil || before.Server != change.Server || before.Presented != change.Presented) {
		u.note(widgets.ToneDanger, wrap(chat.KeyChangeHeadline(*change)+"\n\n"+chat.KeyChangeText(*change)+
			"\n\n/fingerprints shows both keys again; /accept-key accepts the one that answered.", 76))
		u.app.Bell()
	}
}

func (u *UI) keyChangeShown() bool {
	u.mu.Lock()
	defer u.mu.Unlock()
	return u.keyChange != nil
}

func (u *UI) showFingerprints() {
	u.reloadKeys()
	u.mu.Lock()
	own, server, change := u.ownKey, u.serverKey, u.keyChange
	u.mu.Unlock()
	u.showText("Fingerprints", wrap(chat.FingerprintsText(own, server, change), 76))
}

// acceptKey accepts the key of the server held for its key: the one the
// warning and /fingerprints showed.
func (u *UI) acceptKey() {
	u.reloadKeys()
	u.mu.Lock()
	change := u.keyChange
	u.mu.Unlock()
	if change == nil {
		u.warn("No server's key is waiting to be accepted.")
		return
	}
	if err := u.client.AcceptServerKey(change.Server, change.Presented); err != nil {
		u.fail(err)
		return
	}
	u.note(widgets.ToneSuccess, "Accepted the server's key "+change.Presented+".")
	u.reloadKeys()
	u.drawStatus()
}

// wrap folds each paragraph's lines at width columns, keeping lines that
// start with spaces (the keys) as they are.
func wrap(text string, width int) string {
	var out []string
	for _, line := range strings.Split(text, "\n") {
		if strings.HasPrefix(line, " ") || len(line) <= width {
			out = append(out, line)
			continue
		}
		current := ""
		for _, word := range strings.Fields(line) {
			if current != "" && len(current)+1+len(word) > width {
				out = append(out, current)
				current = word
				continue
			}
			if current != "" {
				current += " "
			}
			current += word
		}
		out = append(out, current)
	}
	return strings.Join(out, "\n")
}

// askServer opens Settings when clientd has no server set (AskForServer).
var askServer bool

// AskForServer says whether the terminal opens Settings by itself, its
// Server field first, when no server is set: the program's start does
// (nothing is automatic, the server is typed: the owner, 2026-11-16);
// tests over a sample daemon, which has none, do not.
func AskForServer(on bool) { askServer = on }
