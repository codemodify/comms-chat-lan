package chat

import (
	"fmt"
	"strings"
)

// The words every front end uses for the keys (the web UI's page has the
// same in TypeScript): the warning when clientd refused a server for its
// key, and the panel that shows both fingerprints.

// KeyChangeHeadline is the warning, in one sentence.
func KeyChangeHeadline(change KeyChange) string {
	if change.Previous != "" {
		return "Warning: another server answered in place of yours."
	}
	return "Warning: the server's key changed."
}

// KeyChangeText is the whole of it, for the dialog and the terminal.
func KeyChangeText(change KeyChange) string {
	var b strings.Builder
	if change.Previous != "" {
		fmt.Fprintf(&b, "A server this machine has never met (%s) answered at %s, in place of the one it was with (%s).\n\n",
			ShortID(PeerID(change.Server)), change.Address, ShortID(PeerID(change.Previous)))
		fmt.Fprintf(&b, "Your server's key:\n  %s\nThe key that answered:\n  %s\n\n", change.Pinned, change.Presented)
	} else {
		fmt.Fprintf(&b, "The server %s answered at %s with another key than the one this machine pinned the first time it met it.\n\n",
			ShortID(PeerID(change.Server)), change.Address)
		fmt.Fprintf(&b, "Pinned key:\n  %s\nKey it presented now:\n  %s\n\n", change.Pinned, change.Presented)
	}
	b.WriteString("This is someone else pretending to be the server, or the server's key really changed (it was reinstalled, or moved to another machine). ")
	b.WriteString("Ask whoever runs the server for its key (comms-chat-lan-server prints it when it starts) and compare it with the key that answered, by phone or in person, not through this chat. ")
	b.WriteString("Accept it only if they are the same. Until then nothing is sent to it.")
	return b.String()
}

// FingerprintsText says both keys, for the GUI's and the terminal's
// panels.
func FingerprintsText(own, server string, change *KeyChange) string {
	var b strings.Builder
	b.WriteString("Everything between this machine and the server is encrypted (TLS 1.3). Each end has a key of its own, kept in its data folder, and each pinned the other's the first time they met.\n\n")
	fmt.Fprintf(&b, "This machine's key:\n  %s\n\n", OrNone(own, "not loaded yet"))
	fmt.Fprintf(&b, "The server's key:\n  %s\n\n", OrNone(server, "no server met yet"))
	b.WriteString("Compare them with what the server says (comms-chat-lan-server prints its key when it starts), by phone or in person, not through this chat.")
	if change != nil {
		b.WriteString("\n\n" + KeyChangeHeadline(*change) + "\n\n" + KeyChangeText(*change))
	}
	return b.String()
}

// OrNone is s, or none when s is empty.
func OrNone(s, none string) string {
	if s == "" {
		return none
	}
	return s
}
