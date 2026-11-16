package chatui

import (
	"fmt"
	"sort"
	"strings"

	widgets "goframework.io/desktop-ui-widgets"
)

// colorName gives an avatar colour a word, because a combo box of hex
// codes is unreadable and a swatch alone carries meaning by colour only.
func colorName(hex string) string {
	switch hex {
	case "#2f6fd0":
		return "Blue"
	case "#0f8f6f":
		return "Green"
	case "#b5651d":
		return "Amber"
	case "#8b4fbf":
		return "Violet"
	case "#c0392b":
		return "Red"
	case "#1f8fa8":
		return "Teal"
	case "#7a8b1f":
		return "Olive"
	case "#d0507f":
		return "Pink"
	case "#4f5f8f":
		return "Slate"
	case "#a07000":
		return "Bronze"
	}
	return hex
}

func (s *session) showPeers() {
	peers, err := s.cli.Peers()
	if err != nil {
		s.warn("The roster could not be read", err.Error())
		return
	}
	if len(peers) == 0 {
		s.info("Nobody else is here yet",
			"Everyone enrolled with the same server appears a few seconds after they start.\n\n"+
				"If nobody ever appears, this machine may not have found the server. "+
				"Check the line in the title bar, and if there is no server on this segment, start the daemon with --server <host>. See docs/protocol.md.")
		return
	}
	sort.Slice(peers, func(i, j int) bool { return peers[i].DisplayName() < peers[j].DisplayName() })

	var b strings.Builder
	for _, p := range peers {
		fmt.Fprintf(&b, "%s — %s", p.DisplayName(), map[bool]string{true: "here", false: "not here"}[p.Connected])
		if p.Addr != "" {
			b.WriteString("  at " + p.Addr)
		}
		if len(p.Rooms) > 0 {
			b.WriteString("  in #" + strings.Join(p.Rooms, " #")) // channels
		}
		if p.Blocked {
			b.WriteString("\n    blocked")
		}
		b.WriteString("\n")
	}
	s.showText("Who is here", b.String())
}

// keysText is Settings › Keyboard. Settings is Ctrl+, (the owner,
// 2026-11-15; Ctrl+P went in the 2026-11-13 round) and the gear in the
// title bar; the window has no menu since 2026-11-14.
var keysText = strings.TrimSpace(`
Ctrl+N        a new channel, or join one
Ctrl+O        send a file to the peer in this conversation
Ctrl+R        mark this conversation read
Ctrl+Q        quit
Ctrl+,        Settings
Alt+W         hide or show the list (channels and users)
Alt+Up/Down   previous / next conversation
Page Up/Down  scroll the conversation
Escape        put the cursor back in the composer
Tab           move between the composer, the list, the transcript and the buttons
Return        send, or open the file on the selected line

Every action has a button as well (the title bar: the channels and users
shown or hidden, a new channel, Settings; a channel's row: leave, delete;
a user's row: block or unblock; the message box: attach, send): nothing in
this window can only be reached with a key.
`)

// showText is a read-only panel (Who is here). It is a text area
// rather than a message box because these are paragraphs, and a person
// should be able to select a line out of them and scroll.
func (s *session) showText(title, body string) {
	view := widgets.NewTextView(body, "")
	view.SetAccessibleName(title)
	view.SetPreferred(560, 360)

	var overlay *widgets.Overlay
	card := dialogCard(title, view, widgets.NewButton("Close", func() { s.closeOverlay(overlay) }))
	overlay = widgets.NewOverlay(card)
	overlay.Modal = true
	overlay.InitialFocus = view
	s.showOverlay(overlay)
}
