package chatui

import (
	"strings"

	"github.com/codemodify/comms-chat-lan/chat"
	widgets "goframework.io/desktop-ui-widgets"
	"goframework.io/desktop-ui/layout"
	"goframework.io/desktop-ui/style"
	"goframework.io/desktop-ui/widget"
)

// The window has no menu bar and no status bar (the owner, 2026-11-14).
// Its title bar holds the controls, as comms-mail's does: the left pane's
// toggle and Settings at its end, just before the caption buttons (the
// owner, 2026-11-16: New channel moved to the Channels header), the title in
// its middle ("wobbly-otter@192.168.1.20:47772/#lobby") (the owner, 2026-11-15; the Users list
// took Who is here's place). It is the caption of the frame desktop-ui
// draws (free space moves the window), or the first row under the
// desktop's own frame. What used to be a status bar's warning is a strip
// under it, there only while something is wrong.

func (s *session) buildTitleBar() {
	s.paneBtn = widgets.NewIconButton(style.IconSidebar, "Hide the list (Alt+W)", s.togglePane)
	s.paneBtn.Toggle, s.paneBtn.Checked = true, true // latched while the list shows
	s.settingsBtn = widgets.NewIconButton(style.IconSettings, "Settings (Ctrl+,)", func() { s.showSettings(tabMe) })
	end := widgets.NewRow(s.paneBtn, s.settingsBtn).WithGap(4).WithAlign(layout.AlignCenter)
	// The joined line is the window's title, which the header bar paints
	// in its free space as the look paints a caption's title (its ink on
	// Windows 95's blue band as on Adwaita's grey); the free space still
	// moves the window.
	s.head = widgets.NewHeaderBar(nil, nil, []widget.Component{end})
	s.head.ShowTitle = true
}

// drawTitle says who joined where, "wobbly-otter @ 192.168.1.20", and
// nothing more (no counts: the owner, 2026-11-14): the window's title,
// painted in the title bar (and the task bar's entry: two of these side
// by side are told apart).
func (s *session) drawTitle(joined string) {
	text := joined
	if s.joinedText != text {
		s.joinedText = text
		if s.win != nil {
			s.win.SetTitle(text)
			s.head.Invalidate()
		}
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
// No server set is: the person has to type one.
func problemText(daemonUp, connected bool, server, note string, keyChange bool) string {
	switch {
	case keyChange:
		return ""
	case !daemonUp:
		return "comms-chat-lan-clientd is not answering — reconnecting…"
	case server == chat.ServerNotSet:
		// nothing is automatic: the server is typed (the owner, 2026-11-16)
		return "No server set: type its address in Settings › Me (Ctrl+,)."
	case connected || server == "":
		return ""
	}
	text := "The server is unreachable — showing what this machine already has."
	if reason, ok := strings.CutPrefix(note, "server: "); ok && reason != "" {
		text += " (" + reason + ")"
	}
	return text
}
