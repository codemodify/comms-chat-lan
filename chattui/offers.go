package chattui

import (
	"fmt"

	"github.com/codemodify/comms-chat-lan/chat"
	"goframework.io/graphics-fonts/goframeworkglyphs"
	ui "goframework.io/terminal-ui"
	widgets "goframework.io/terminal-ui-widgets"
)

// The window's offer strip (chatui's drawOfferBar): a file waiting for an
// answer in the conversation on screen, with Accept the file and Decline
// the file. A file nobody agreed to is never written to disk, so this
// strip is the only way one lands (the /accept and /decline commands went
// with the rest: the owner, 2026-11-18).

func (u *UI) buildOfferBar() {
	u.offerText = widgets.NewLabel("")
	u.offerText.SetTone(widgets.ToneWarning)
	u.offerText.SetTruncate(widgets.TruncateEnd)
	u.offerText.SetWidth(ui.Fill(1))
	u.acceptBtn = iconButton(goframeworkglyphs.Check, "Accept the file", u.acceptOffer)
	u.declineBt = iconButton(goframeworkglyphs.Close, "Decline the file", u.declineOffer)
	u.offerBar = ui.Row(u.offerText, u.acceptBtn, u.declineBt)
	u.offerBar.SetGap(1)
	u.offerBar.SetHidden(true)
}

// pendingOffer is the oldest file offered in conv still waiting for an
// answer.
func (u *UI) pendingOffer(conv chat.ConversationID) (chat.Transfer, bool) {
	var best chat.Transfer
	found := false
	if conv == "" {
		return best, false
	}
	list, err := u.client.Transfers()
	if err != nil {
		return best, false
	}
	for _, tr := range list {
		if tr.State != chat.TransferIncoming || tr.Conv != conv {
			continue
		}
		if !found || tr.At.Before(best.At) {
			best, found = tr, true
		}
	}
	return best, found
}

// drawOfferBar shows the strip while a file waits in the conversation on
// screen, in the window's words.
func (u *UI) drawOfferBar() {
	tr, ok := u.pendingOffer(u.currentConv())
	if !ok {
		u.offerBar.SetHidden(true)
		return
	}
	u.mu.Lock()
	who := u.peerName[tr.Peer]
	u.mu.Unlock()
	if who == "" {
		who = chat.ShortID(tr.Peer)
	}
	u.offerText.SetText(fmt.Sprintf(" %s offers %s (%s)", who, tr.Name, humanSize(tr.Size)))
	u.offerBar.SetHidden(false)
}

func (u *UI) acceptOffer() { u.answerOffer(true) }

func (u *UI) declineOffer() { u.answerOffer(false) }

func (u *UI) answerOffer(accept bool) {
	tr, ok := u.pendingOffer(u.currentConv())
	if !ok {
		u.drawOfferBar()
		return
	}
	var err error
	if accept {
		err = u.client.AcceptFile(tr.ID)
	} else {
		err = u.client.DeclineFile(tr.ID, "declined")
	}
	if err != nil {
		u.fail(err)
	}
	u.drawOfferBar()
}
