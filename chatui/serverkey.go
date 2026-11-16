package chatui

import (
	"goframework.io/desktop-ui-widgets"
	"goframework.io/desktop-ui/style"

	"github.com/codemodify/comms-chat-lan/chat"
)

// The keys: this machine's fingerprint and the server's, for the person
// to compare with the server's by other means (Settings › About), and
// the strip across the window when clientd refused a server for its key,
// which stays until the person accepts the new key or the server's own
// comes back.

func (s *session) buildKeyBar() {
	s.keyText = widgets.NewLabel("")
	compare := widgets.NewIconButton(style.IconKey, "Compare the keys", s.showKeyChange)
	compare.Primary = true
	s.keyBar = widgets.NewRow(s.keyText).WithGap(8).WithPadding(12, 6, 12, 6)
	s.keyBar.AddFlex(widgets.NewSpacer(), 1)
	s.keyBar.Add(compare)
	s.keyBar.SetVisible(false)
}

// reloadKeys reads Status: where the messages go, the fingerprints, and
// any server refused for its key.
func (s *session) reloadKeys() {
	st, err := s.cli.Status()
	if err != nil {
		return
	}
	s.mu.Lock()
	s.server, s.connected, s.serverIP, s.serverAt = st.Server, st.Connected, st.ServerIP, st.ServerAddr
	s.ownKey, s.serverKey, s.keyChange = st.Fingerprint, st.ServerKey, st.KeyChange
	ask := askServer && st.ServerSet == "" && !s.askedServer && s.settings == nil
	if ask {
		s.askedServer = true
	}
	s.mu.Unlock()
	s.drawKeyBar()
	if ask {
		// no server set: Settings › Me asks for it, once a run
		s.post(func() { s.showSettings(tabMe) })
	}
}

func (s *session) keyChangeShown() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.keyChange != nil
}

func (s *session) drawKeyBar() {
	s.mu.Lock()
	change := s.keyChange
	s.mu.Unlock()
	if change == nil {
		if s.keyBar.Visible() {
			s.keyBar.SetVisible(false)
			s.relayout()
		}
		return
	}
	s.keyText.SetText(chat.KeyChangeHeadline(*change) + " Nothing is sent to it until you accept its key.")
	s.keyBar.SetVisible(true)
	s.relayout()
}

func (s *session) relayout() {
	if s.win != nil {
		s.win.RequestLayout()
	}
}

// showKeyChange is the dialog behind the strip: both keys, and Accept.
func (s *session) showKeyChange() {
	s.mu.Lock()
	change := s.keyChange
	s.mu.Unlock()
	if change == nil {
		return
	}
	held := *change
	var overlay *widgets.Overlay
	accept := widgets.NewButton("Accept the New Key", func() {
		s.closeOverlay(overlay)
		if err := s.cli.AcceptServerKey(held.Server, held.Presented); err != nil {
			s.warn("The key was not accepted", err.Error())
		}
		s.reloadKeys()
		s.drawStatus()
	})
	later := widgets.NewButton("Not Now", func() { s.closeOverlay(overlay) })
	later.Primary = true
	card := widgets.DialogCard(chat.KeyChangeHeadline(held), chat.KeyChangeText(held), accept, later)
	overlay = widgets.NewOverlay(card)
	overlay.Modal = true
	overlay.InitialFocus = later
	s.showOverlay(overlay)
}

// askServer opens Settings › Me when clientd has no server set
// (AskForServer).
var askServer bool

// AskForServer says whether the window opens Settings › Me by itself
// when no server is set: the program's start does (nothing is automatic,
// the server is typed: the owner, 2026-11-16); tests over a sample
// daemon, which has none, do not.
func AskForServer(on bool) { askServer = on }
