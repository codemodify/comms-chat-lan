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

// AboutItems are Settings › About, in every front end: where the data
// lives, the server's id, this machine's id, its key and the server's
// key, as label and value (the owner, 2026-11-16: these five and nothing
// else). A value not known yet says so.
func AboutItems(st DaemonStatus) [][2]string {
	storage := st.DataDir
	if storage == "" {
		storage = "memory (nothing is written to disk)"
	}
	return [][2]string{
		{"Storage", storage},
		{"Server's id", OrNone(st.ServerID, "no server met yet")},
		{"Your id", OrNone(string(st.Self.ID), "not known yet")},
		{"Your key", OrNone(st.Fingerprint, "not loaded yet")},
		{"Server's key", OrNone(st.ServerKey, "no server met yet")},
	}
}

// ColorName is an avatar colour's name, as Settings › Me lists it in
// every front end; a colour not in AvatarColors is its hex.
func ColorName(hex string) string {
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

// ServerLine is Settings › Me's line under the server, in every front
// end: connected to it, or why not.
func ServerLine(st DaemonStatus) string {
	switch {
	case st.KeyChange != nil:
		return KeyChangeHeadline(*st.KeyChange) + " Compare the keys before accepting."
	case st.Connected:
		return "Connected to " + OrNone(st.ServerAddr, st.ServerSet) + "."
	case st.ServerSet == "":
		return "No server set: type its address (host, or host:port; the port is 47772 unless the server says otherwise) and Connect."
	case st.ServerFrom != "" && st.ServerFrom != "settings":
		return "Given with " + st.ServerFrom + " for this run. " + capitalized(OrNone(st.Note, "not connected")) + "."
	}
	return capitalized(OrNone(st.Note, "not connected")) + "."
}

func capitalized(s string) string {
	if s == "" {
		return s
	}
	return strings.ToUpper(s[:1]) + s[1:]
}
