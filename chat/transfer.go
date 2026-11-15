package chat

import (
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"mime"
	"os"
	"path/filepath"
	"strings"
	"time"

	"goframework.io/vfs"
	disk "goframework.io/vfs-source-disk"
)

// File transfers: the parts both daemons agree on — the identifier, the
// limit on open transfers, where an accepted file may land and what an incoming name is
// allowed to become.
//
// A transfer is a live thing, so the record of one lives in memory and
// dies with the daemon that holds it; what persists is the chat message
// that announced it and, if it was accepted, the file on disk. A transfer
// interrupted by a restart, of either daemon or of the server, is not
// resumed — it is shown as failed and the sender is asked again.
// Resumption would need the receiver to persist partial state, the sender
// to keep the file unchanged and the server to remember both, and none of
// it is worth it for the sizes this app is for.

// NewTransferID mints an identifier for one transfer.
func NewTransferID() TransferID {
	var b [12]byte
	if _, err := rand.Read(b[:]); err != nil {
		panic("chat: crypto/rand: " + err.Error())
	}
	return TransferID(hex.EncodeToString(b[:]))
}

// MaxOpenTransfers is how many transfers one person may have open at
// once. Anyone enrolled can send offers; without a cap, one of them can
// fill a conversation and a transfer list with them.
const MaxOpenTransfers = 8

// There is no largest file (the owner, 2026-11-14: the 2 GiB cap went).
// A file is never held whole: the sender reads it a chunk at a time
// (chatwire.ChunkSize, 64 KiB) and writes each to the socket before the
// next; the server holds at most outQueue frames per receiver; the
// receiver writes each chunk to the file as it arrives. A sender still
// cannot exceed the size it offered: the server and the receiver count.
// A disk that fills, or a link that drops, fails the transfer at once at
// both ends, and the receiver's partial file is removed.

// DownloadDir is where accepted files land: $COMMS_CHAT_LAN_DOWNLOADS, else
// the user's Downloads folder if it exists (vfs-source-disk's UserPlaces:
// xdg-user-dirs' user-dirs.dirs, in the user's language, Windows' Known
// Folder, macOS's ~/Downloads), else the data directory. It is created if
// it does not exist.
func DownloadDir() string {
	if d := strings.TrimSpace(os.Getenv(EnvDownloads)); d != "" {
		return d
	}
	if places, err := disk.UserPlaces("comms-chat-lan"); err == nil && places.Downloads != "" {
		if st, err := os.Stat(places.Downloads); err == nil && st.IsDir() {
			return places.Downloads
		}
	}
	return filepath.Join(DataDir(), "files")
}

// SafeBaseName reduces a file name from the network to something that can
// only ever name a file directly inside the download directory. A peer
// supplies this string, so "../../.bashrc", an absolute path, a name that
// is all dots and a name with a newline in it all have to come out the
// other side as an ordinary file name.
func SafeBaseName(name string) string {
	name = strings.ReplaceAll(name, "\\", "/")
	name = filepath.Base(filepath.Clean("/" + name))
	if name == "/" || name == "." {
		// An empty name, or one that was nothing but separators.
		return "file"
	}
	var b strings.Builder
	for _, r := range name {
		switch {
		case r < 0x20 || r == 0x7f:
			// control characters, including the newline that would let a
			// name forge a second line in a log
		case r == '/' || r == '\\' || r == ':':
			b.WriteByte('_')
		default:
			b.WriteRune(r)
		}
	}
	out := strings.TrimSpace(b.String())
	out = strings.TrimLeft(out, ".")
	if out == "" {
		out = "file"
	}
	return ClipRunes(out, 120)
}

// UniquePath is dir/name, or its numbered name (goframework vfs.AutoName,
// the suite's: photo-01.png, photo-02.png…) when that is taken, the first
// that names no file. An incoming file never overwrites something already
// on disk.
func UniquePath(dir, name string) (string, error) {
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return "", err
	}
	for i := 0; i <= vfs.MaxAutoNumber; i++ {
		candidate := filepath.Join(dir, name)
		if i > 0 {
			candidate = filepath.Join(dir, vfs.AutoName(name, false, i))
		}
		f, err := os.OpenFile(candidate, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
		if err == nil {
			_ = f.Close()
			return candidate, nil
		}
		if !os.IsExist(err) {
			return "", err
		}
	}
	return "", fmt.Errorf("chat: cannot find a free name for %q in %s", name, dir)
}

// guessMIME is a content type from the extension alone. Nothing sniffs
// the bytes and nothing acts on the type; it is shown to the user so they
// can decide; nothing branches on it.
func guessMIME(name string) string {
	if t := mime.TypeByExtension(strings.ToLower(filepath.Ext(name))); t != "" {
		return strings.SplitN(t, ";", 2)[0]
	}
	return "application/octet-stream"
}

// NewTransfer is a fresh record with the timestamp and the guessed
// content type filled in.
func NewTransfer(id TransferID, conv ConversationID, peer PeerID, name string, size int64, incoming bool, state TransferState) Transfer {
	return Transfer{
		ID: id, Conv: conv, Peer: peer, Name: name, Size: size,
		MIME: guessMIME(name), Incoming: incoming, State: state, At: time.Now(),
	}
}
