package chat

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"

	"goframework.io/vfs"
	disk "goframework.io/vfs-source-disk"
)

// Environment variables. Everything the app needs can be overridden, which
// is what lets a test run a whole second instance beside the real one.
const (
	// EnvHome overrides the data directory (history, roster, identity).
	EnvHome = "COMMS_CHAT_LAN_HOME"
	// EnvSock overrides clientd's Unix socket path.
	EnvSock = "COMMS_CHAT_LAN_SOCK"
	// EnvServer tells a client where the server is ("host" or
	// "host:port"), for a network where the beacon does not cross the
	// segment. It overrides discovery.
	EnvServer = "COMMS_CHAT_LAN_SERVER"
	// EnvPort pins the port the server listens on (default:
	// chatwire.DefaultServerPort).
	EnvPort = "COMMS_CHAT_LAN_PORT"
	// EnvNick overrides the advertised nickname for this run.
	EnvNick = "COMMS_CHAT_LAN_NICK"
	// EnvNoDiscovery=1 starts either daemon without the beacon: the server
	// announces nothing, a client listens for nothing and has to be told
	// where the server is. Tests use it, and so does anyone on a network
	// where multicast is unwelcome.
	EnvNoDiscovery = "COMMS_CHAT_LAN_NO_DISCOVERY"
	// EnvIface pins the multicast interface by name.
	EnvIface = "COMMS_CHAT_LAN_IFACE"
	// EnvNoNotify suppresses desktop notifications.
	EnvNoNotify = "COMMS_CHAT_LAN_NO_NOTIFY"
	// EnvDownloads overrides where accepted files are saved.
	EnvDownloads = "COMMS_CHAT_LAN_DOWNLOADS"
)

// DataDir is where history, the roster and identity.json live: the
// profile's folder, $COMMS_CHAT_LAN_HOME, else
// ~/.data/comms-chat-lan/<profile> (DataRoot, Profile; profile.go).
func DataDir() string {
	if p := strings.TrimSpace(os.Getenv(EnvHome)); p != "" {
		return p
	}
	return filepath.Join(DataRoot(), Profile())
}

// DefaultSocket is where comms-chat-lan-clientd listens for front ends:
// $COMMS_CHAT_LAN_SOCK, else $XDG_RUNTIME_DIR/comms-chat-lan-clientd.sock,
// else a per-uid path under the temp directory. Another profile than
// "default" has a folder of its own there, comms-chat-lan-<profile>
// (-<uid> under the temp directory), so its socket, token and web UI key
// never meet another profile's.
func DefaultSocket() string {
	if p := strings.TrimSpace(os.Getenv(EnvSock)); p != "" {
		return p
	}
	profile := Profile()
	if dir := strings.TrimSpace(os.Getenv("XDG_RUNTIME_DIR")); dir != "" {
		if profile != DefaultProfile {
			return filepath.Join(dir, "comms-chat-lan-"+profile, "comms-chat-lan-clientd.sock")
		}
		return filepath.Join(dir, "comms-chat-lan-clientd.sock")
	}
	uid := strconv.Itoa(os.Getuid())
	if profile != DefaultProfile {
		return filepath.Join(os.TempDir(), "comms-chat-lan-"+profile+"-"+uid, "comms-chat-lan-clientd.sock")
	}
	return filepath.Join(os.TempDir(), "comms-chat-lan-clientd-"+uid+".sock")
}

// RuntimeFile is the file name beside socket (DefaultSocket's, when it is
// ""): clientd's token file and the web UI's key live next to the socket
// they go with. Beside a socket in the shared temp folder (no
// $XDG_RUNTIME_DIR), the name carries the user's id, as the socket's does,
// so two users' files never meet.
func RuntimeFile(socket, name string) string {
	if socket == "" {
		socket = DefaultSocket()
	}
	dir := filepath.Dir(socket)
	if filepath.Clean(dir) == filepath.Clean(os.TempDir()) {
		ext := filepath.Ext(name)
		name = strings.TrimSuffix(name, ext) + "-" + strconv.Itoa(os.Getuid()) + ext
	}
	return filepath.Join(dir, name)
}

var identityMu sync.Mutex

// ConfigFile is name in the app's settings folder,
// ~/.config/comms-chat-lan on every system (vfs-source-disk's
// UserPlaces): where a front end keeps a setting of its own (the GUI's and
// the terminal's theme).
func ConfigFile(name string) string {
	if places, err := disk.UserPlaces("comms-chat-lan"); err == nil && places.Config != "" {
		return filepath.Join(places.Config, name)
	}
	if dir, err := os.UserConfigDir(); err == nil {
		return filepath.Join(dir, "comms-chat-lan", name)
	}
	return name
}

// identityPath is <dir>/identity.json. It is a function of the store's
// directory rather than of [DataDir], so a second instance pointed at a
// directory of its own — a test, the screenshot tool, a daemon started
// with -data — has an identity of its own too, and cannot overwrite the
// one belonging to the copy the user actually runs.
func identityPath(dir string) string { return filepath.Join(dir, "identity.json") }

// LoadIdentity reads the identity in [DataDir].
func LoadIdentity() (Identity, error) { return LoadIdentityFrom(DataDir()) }

// SaveIdentity writes the identity in [DataDir].
func SaveIdentity(id Identity) error { return SaveIdentityTo(DataDir(), id) }

// LoadIdentityFrom reads dir/identity.json, creating one on first run: a
// fresh random ID, a random nickname ([RandomNick], "wobbly-otter") and a
// colour derived from the ID so the same peer is the same colour on every
// machine. An identity.json made before the random nicknames keeps the
// nickname it has, unless that is the one the old code made by itself
// (isOldDefaultNick), which is replaced by a random one. [EnvNick] is not
// applied here: the store applies it for the run (NewStore), and never
// writes it.
func LoadIdentityFrom(dir string) (Identity, error) {
	identityMu.Lock()
	defer identityMu.Unlock()

	path := identityPath(dir)
	b, err := os.ReadFile(path)
	if err == nil {
		var id Identity
		if err := json.Unmarshal(b, &id); err != nil {
			return Identity{}, fmt.Errorf("chat: %s: %w", path, err)
		}
		if id.ID != "" {
			if isOldDefaultNick(id.Nick) {
				// Made automatically before 2026-11-14 from the login and
				// host names: a random one instead, kept (nickname.go).
				id.Nick = RandomNick()
				id = normalizeIdentity(id)
				if err := saveIdentityLocked(dir, id); err != nil {
					return id, fmt.Errorf("chat: the new nickname is not persisted: %w", err)
				}
				return id, nil
			}
			return normalizeIdentity(id), nil
		}
	} else if !os.IsNotExist(err) {
		return Identity{}, err
	}

	fresh := normalizeIdentity(Identity{ID: NewPeerID(), Nick: RandomNick()})
	if err := saveIdentityLocked(dir, fresh); err != nil {
		// A read-only home should not stop the app: run with an identity
		// that lives only for this process and say so.
		return fresh, fmt.Errorf("chat: identity is not persisted: %w", err)
	}
	return fresh, nil
}

// SaveIdentityTo writes dir/identity.json.
func SaveIdentityTo(dir string, id Identity) error {
	identityMu.Lock()
	defer identityMu.Unlock()
	return saveIdentityLocked(dir, normalizeIdentity(id))
}

func saveIdentityLocked(dir string, id Identity) error {
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	b, err := json.MarshalIndent(id, "", "  ")
	if err != nil {
		return err
	}
	return writeFileAtomic(identityPath(dir), append(b, '\n'), 0o600)
}

func normalizeIdentity(id Identity) Identity {
	if id.ID == "" {
		id.ID = NewPeerID()
	}
	if strings.TrimSpace(id.Nick) == "" {
		id.Nick = RandomNick()
	}
	id.Nick = ClipRunes(strings.TrimSpace(id.Nick), 32)
	if !ValidColor(id.Color) {
		id.Color = ColorForID(id.ID)
	}
	id.Rooms = CanonRooms(id.Rooms)
	return id
}

// CanonRooms folds a room list to canonical, deduplicated names.
func CanonRooms(in []string) []string {
	seen := map[string]bool{}
	out := make([]string, 0, len(in))
	for _, r := range in {
		r = CanonRoom(r)
		if r == "" || seen[r] || len(r) > 48 {
			continue
		}
		seen[r] = true
		out = append(out, r)
	}
	if len(out) == 0 {
		return nil
	}
	return out
}

// NewPeerID mints a fresh random peer ID.
func NewPeerID() PeerID {
	var b [16]byte
	if _, err := rand.Read(b[:]); err != nil {
		// crypto/rand does not fail on Linux; if it ever does, a
		// predictable ID is worse than stopping, so panic loudly.
		panic("chat: crypto/rand: " + err.Error())
	}
	return PeerID(hex.EncodeToString(b[:]))
}

// avatarPalette is the set of avatar colours. They are picked to stay
// legible as a filled circle with white text on both a light and a dark
// window background.
var avatarPalette = []string{
	"#2f6fd0", "#0f8f6f", "#b5651d", "#8b4fbf", "#c0392b",
	"#1f8fa8", "#7a8b1f", "#d0507f", "#4f5f8f", "#a07000",
}

// ColorForID is the avatar colour of a peer: a function of the ID alone, so
// every machine on the LAN draws the same peer in the same colour without
// anyone having to agree on it.
func ColorForID(id PeerID) string {
	var sum uint32
	for i := 0; i < len(id); i++ {
		sum = sum*31 + uint32(id[i])
	}
	return avatarPalette[int(sum%uint32(len(avatarPalette)))]
}

// ValidColor reports whether s is a "#rrggbb" colour.
func ValidColor(s string) bool {
	if len(s) != 7 || s[0] != '#' {
		return false
	}
	_, err := hex.DecodeString(s[1:])
	return err == nil
}

// ClipRunes truncates s to at most n runes (never mid-rune).
func ClipRunes(s string, n int) string {
	r := []rune(s)
	if len(r) <= n {
		return s
	}
	return string(r[:n])
}

// writeFileAtomic writes the file whole or not at all: vfs-source-disk's
// WriteFile, a temporary file beside it, synced, renamed over it, the
// folder synced, so a crash mid-write leaves the old file rather than half
// the new one.
func writeFileAtomic(path string, b []byte, mode os.FileMode) error {
	return disk.WriteFile(path, b, vfs.Mode(mode))
}

// AvatarColors is the palette a person may pick from in Preferences. It
// is the same list every peer's colour is derived from, so a chosen
// colour and a derived one are drawn the same way.
func AvatarColors() []string {
	return append([]string(nil), avatarPalette...)
}
