package chatui

import (
	"fmt"
	"strings"
	"time"

	"github.com/codemodify/comms-chat-lan/chat"
	widgets "goframework.io/desktop-ui-widgets"
	wtranscript "goframework.io/desktop-ui-widgets/transcript"
	"goframework.io/desktop-ui/style"
	paint2d "goframework.io/graphics-paint2d"
)

// transcript is the message view: desktop-ui-widgets' Transcript, an
// entry a message, with the sender's avatar painted in the gutter beside
// it. The Transcript wraps each message to the width, scrolls itself,
// follows the newest message until the user scrolls back, and gives every
// message to a screen reader as a list item; this type only says what
// each entry is (who, when, whether it got there, the words) and draws
// the avatar.
type transcript struct {
	*wtranscript.Transcript

	// nameOf and colorOf resolve a sender. They are supplied by the
	// session, which is the only thing that knows the roster.
	nameOf  func(chat.PeerID) string
	colorOf func(chat.PeerID) string
	// transferOf resolves the live state of a file a message announced.
	transferOf func(chat.TransferID) (chat.Transfer, bool)
	// onActivate is called when a row is opened with Return or a double
	// click.
	onActivate func(chat.Message)

	msgs    []chat.Message
	entries []wtranscript.Entry // as set, for a test
	byKey   map[string]chat.Message
	// conv is the conversation shown: a new one lands on its newest line.
	conv chat.ConversationID
}

// Design lengths, at 1x. style.Dip scales them for the window.
const (
	avatarSize = 28
	avatarGap  = 10
	rowGap     = 8
)

func newTranscript() *transcript {
	t := &transcript{Transcript: wtranscript.New(), byKey: map[string]chat.Message{}}
	t.HeaderAbove = true // the name and time over the message, as a chat reads
	t.Gutter = avatarSize + avatarGap
	t.Empty = "No messages yet."
	t.EntryPaint = t.paintEntry
	t.OnActivate = func(key string) {
		if m, ok := t.byKey[key]; ok && t.onActivate != nil {
			t.onActivate(m)
		}
	}
	t.SetAccessibleName("Messages")
	return t
}

// SetMessages replaces the conversation being shown. A conversation
// other than the one shown opens on its newest line; the same one keeps
// where the reader is (or goes on following the newest).
func (t *transcript) SetMessages(conv chat.ConversationID, msgs []chat.Message) {
	t.msgs = msgs
	clear(t.byKey)
	entries := make([]wtranscript.Entry, 0, len(msgs))
	for i, m := range msgs {
		e := t.entryOf(m)
		if i > 0 && sameRun(msgs[i-1], m) {
			// a run of one author's messages: the name and the picture
			// once, at its first (the owner, 2026-11-16)
			e.Header, e.Space = nil, 2
		}
		if i == 0 {
			e.Space = 0
		}
		entries = append(entries, e)
		if e.Key != "" {
			t.byKey[e.Key] = m
		}
	}
	t.entries = entries
	t.SetEntries(entries)
	if conv != t.conv {
		t.conv = conv
		t.End()
	}
}

// entryOf is a message as the Transcript shows it: the sender, the time
// and, for our own, whether it got there over the message's words; a file
// offer's line in the accent; the app's own lines muted, with no header.
func (t *transcript) entryOf(m chat.Message) wtranscript.Entry {
	e := wtranscript.Entry{Key: string(m.ID), Space: rowGap}
	if m.System {
		e.Body = wtranscript.Text(displayBody(m, t.transferOf), widgets.ToneMuted)
		return e
	}
	meta := "  " + m.Sent.Format("15:04")
	if s := deliveryNote(m); s != "" {
		meta += "  " + s
	}
	metaTone := widgets.ToneMuted
	if m.Mine && m.State == chat.StateFailed {
		metaTone = widgets.ToneDanger
	}
	e.Header = []wtranscript.Span{
		{Text: t.senderName(m), Bold: true},
		{Text: meta, Tone: metaTone},
	}
	if m.Mine {
		// my own: at the right, in a bubble, no name (the owner,
		// 2026-11-16; desktop-ui-widgets transcript Entry.Mine, R285)
		e.Mine = true
		e.Header = []wtranscript.Span{{Text: strings.TrimSpace(meta), Tone: metaTone}}
	}
	tone := widgets.ToneNormal
	if m.Transfer != nil {
		tone = widgets.ToneAccent
	}
	e.Body = wtranscript.Text(displayBody(m, t.transferOf), tone)
	return e
}

// paintEntry draws the avatar beside a message with a header: a filled
// circle in the peer's colour with their initials. The colour is a
// function of the peer id, so it is the same on every machine without
// anyone agreeing on it.
func (t *transcript) paintEntry(ctx *paint2d.Context, shown wtranscript.Entry, box paint2d.Rect, _ bool) {
	m, ok := t.byKey[shown.Key]
	if !ok || len(shown.Header) == 0 || m.Mine {
		return // no picture for my own, nor inside a run
	}
	lk := t.Look()
	pal := lk.Palette()
	av := style.Dip(lk, avatarSize)
	circle := paint2d.XYWH(box.Min.X, box.Min.Y+style.Dip(lk, 2), av, av)
	ctx.DrawOval(circle, paint2d.Fill(parseColor(t.senderColor(m), pal.Accent)))
	bold := lk.BoldFont()
	mark := initials(t.senderName(m))
	bold.Draw(ctx, mark,
		paint2d.Pt(circle.Min.X+(av-bold.Advance(mark))/2, circle.Min.Y+(av-bold.Height())/2),
		pal.TextOnAccent)
}

// sameRun reports whether next continues prev's run: the same author,
// neither the app's own line, within five minutes.
func sameRun(prev, next chat.Message) bool {
	return !prev.System && !next.System && prev.From == next.From && prev.Mine == next.Mine &&
		next.Sent.Sub(prev.Sent) < 5*time.Minute
}

// displayBody is what a row's text is: the message, or a description of
// the file it announced with whatever the transfer is doing right now.
func displayBody(m chat.Message, lookup func(chat.TransferID) (chat.Transfer, bool)) string {
	if m.Transfer == nil {
		return m.Body
	}
	line := fmt.Sprintf("%s  (%s)", m.Transfer.Name, humanSize(m.Transfer.Size))
	if lookup == nil {
		return line
	}
	tr, ok := lookup(m.Transfer.ID)
	if !ok {
		return line
	}
	switch tr.State {
	case chat.TransferIncoming:
		return line + "  — offered, waiting for you"
	case chat.TransferOffered:
		return line + "  — offered, waiting for them"
	case chat.TransferRunning:
		pct := 0
		if tr.Size > 0 {
			pct = int(tr.Done * 100 / tr.Size)
		}
		return fmt.Sprintf("%s  — %d%%", line, pct)
	case chat.TransferDone:
		if tr.Incoming && tr.Path != "" {
			return line + "  — saved to " + tr.Path
		}
		return line + "  — sent"
	case chat.TransferDeclined:
		return line + "  — declined"
	case chat.TransferCancelled:
		return line + "  — cancelled"
	case chat.TransferFailed:
		return line + "  — failed: " + tr.Error
	}
	return line
}

func (t *transcript) senderName(m chat.Message) string {
	if m.FromNick != "" {
		return m.FromNick
	}
	if t.nameOf != nil {
		if n := t.nameOf(m.From); n != "" {
			return n
		}
	}
	return chat.ShortID(m.From)
}

func (t *transcript) senderColor(m chat.Message) string {
	if t.colorOf != nil {
		if c := t.colorOf(m.From); c != "" {
			return c
		}
	}
	return chat.ColorForID(m.From)
}

// deliveryNote is what a message we sent says about itself. A message
// somebody else sent says nothing: we cannot know, and claiming to would
// be a lie in the one place it matters.
func deliveryNote(m chat.Message) string {
	if !m.Mine {
		return ""
	}
	switch m.State {
	case chat.StateQueued:
		return "waiting for them"
	case chat.StateSending:
		return "sending"
	case chat.StateDelivered:
		return "delivered"
	case chat.StateFailed:
		return "not delivered"
	}
	return ""
}

// initials is the one or two letters drawn in the avatar.
func initials(name string) string {
	fields := strings.Fields(name)
	if len(fields) == 0 {
		return "?"
	}
	first := []rune(fields[0])
	out := strings.ToUpper(string(first[0]))
	if len(fields) > 1 {
		rest := []rune(fields[1])
		out += strings.ToUpper(string(rest[0]))
	}
	return out
}

// parseColor turns "#rrggbb" into a paint colour, falling back when a
// peer sends something that is not one.
func parseColor(hex string, fallback paint2d.Color) paint2d.Color {
	if len(hex) != 7 || hex[0] != '#' {
		return fallback
	}
	var r, g, b int
	if _, err := fmt.Sscanf(hex[1:], "%02x%02x%02x", &r, &g, &b); err != nil {
		return fallback
	}
	return paint2d.RGB(float32(r)/255, float32(g)/255, float32(b)/255)
}

// humanSize is a byte count a person can read.
func humanSize(n int64) string {
	switch {
	case n >= 1<<30:
		return fmt.Sprintf("%.1f GiB", float64(n)/(1<<30))
	case n >= 1<<20:
		return fmt.Sprintf("%.1f MiB", float64(n)/(1<<20))
	case n >= 1<<10:
		return fmt.Sprintf("%.1f KiB", float64(n)/(1<<10))
	default:
		return fmt.Sprintf("%d B", n)
	}
}

// entryOfKey is the entry set for a message's key (tests).
func (t *transcript) entryOfKey(key string) wtranscript.Entry {
	for _, e := range t.entries {
		if e.Key == key {
			return e
		}
	}
	return wtranscript.Entry{}
}
