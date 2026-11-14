package chatui

import (
	"goframework.io/desktop-ui-widgets"

	"github.com/codemodify/comms-chat-lan/chat"
)

// The keys: this machine's fingerprint and the server's, for the person
// to compare with the server's by other means (Help > Fingerprints), and
// the strip across the window when clientd refused a server for its key,
// which stays until the person accepts the new key or the server's own
// comes back.

func (s *session) buildKeyBar() {
	s.keyText = widgets.NewLabel("")
	compare := widgets.NewButton("Compare Keys…", s.showKeyChange)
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
	s.server, s.connected = st.Server, st.Connected
	s.ownKey, s.serverKey, s.keyChange = st.Fingerprint, st.ServerKey, st.KeyChange
	s.mu.Unlock()
	s.drawKeyBar()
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

// showFingerprints is Help > Fingerprints: what to compare.
func (s *session) showFingerprints() {
	s.reloadKeys()
	s.mu.Lock()
	own, server, change := s.ownKey, s.serverKey, s.keyChange
	s.mu.Unlock()
	s.showText("Fingerprints", chat.FingerprintsText(own, server, change))
}
