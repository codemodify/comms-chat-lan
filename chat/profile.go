package chat

import (
	"errors"
	"fmt"
	"hash/fnv"
	"io/fs"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	disk "goframework.io/vfs-source-disk"
)

// Profiles (the owner, 2026-11-15). A profile is a folder under the
// app's data folder, ~/.data/comms-chat-lan/<name>, holding everything a
// client keeps: identity.json, the history, the roster, prefs.json, the
// cursor, the key and the pins. The first start makes "default". One is
// chosen with --profile <name> (clientd and the three front ends) or
// COMMS_CHAT_LAN_PROFILE, which a front end passes on to the clientd it
// starts. Each profile has a clientd socket and web ports of its own, so
// two can run side by side. COMMS_CHAT_LAN_HOME still names a profile's
// folder directly. A front end's own settings (its theme, the web UI's
// sign-in) stay in ~/.config/comms-chat-lan, one for every profile: they
// are about the program on this machine, not about who is chatting.

const (
	// EnvProfile chooses the profile ("default" when unset).
	EnvProfile = "COMMS_CHAT_LAN_PROFILE"
	// DefaultProfile is the profile a first start makes and uses.
	DefaultProfile = "default"
	// migrating is the folder the old layout is moved into, renamed to
	// DefaultProfile once everything is in it.
	migrating = ".default-migrating"
)

// ValidProfile reports whether name may name a profile: 1-32 of
// [a-z0-9._-], not starting with a dot.
func ValidProfile(name string) bool {
	if name == "" || len(name) > 32 || name[0] == '.' {
		return false
	}
	for _, r := range name {
		if !(r >= 'a' && r <= 'z' || r >= '0' && r <= '9' || r == '.' || r == '_' || r == '-') {
			return false
		}
	}
	return true
}

// Profile is the profile in use: $COMMS_CHAT_LAN_PROFILE, else
// DefaultProfile (an invalid name too: SetProfile refuses one).
func Profile() string {
	if p := strings.TrimSpace(os.Getenv(EnvProfile)); ValidProfile(p) {
		return p
	}
	return DefaultProfile
}

// SetProfile chooses the profile for this process and every clientd it
// starts (--profile).
func SetProfile(name string) error {
	name = strings.TrimSpace(name)
	if name == "" {
		return nil
	}
	if !ValidProfile(name) {
		return fmt.Errorf("chat: %q is not a profile name (1-32 of a-z, 0-9, '.', '_', '-'; not starting with '.')", name)
	}
	return os.Setenv(EnvProfile, name)
}

// DataRoot is the folder the profiles are in: ~/.data/comms-chat-lan.
func DataRoot() string {
	if places, err := disk.UserPlaces("comms-chat-lan"); err == nil {
		return places.Data
	}
	return filepath.Join(os.TempDir(), "comms-chat-lan-"+strconv.Itoa(os.Getuid()))
}

// WebPorts are the ports of clientd's WebSocket and the web UI's page for
// profile: 47774 and 47775 for "default", as they always were; for another
// a pair of their own from 49152 up, from a hash of its name, so two
// profiles side by side do not meet (a clash is a refused listen, and
// --web, --wui and --listen choose others).
func WebPorts(profile string) (webSocket, page int) {
	if profile == DefaultProfile || profile == "" {
		return 47774, 47775
	}
	h := fnv.New32a()
	_, _ = h.Write([]byte(profile))
	base := 49152 + int(h.Sum32()%4096)*2
	return base, base + 1
}

// MigrateProfiles moves the layout before profiles, the files of one
// client at the top of root (~/.data/comms-chat-lan/identity.json and the
// rest), into root/default. It renames, never copies, so nothing is
// written twice and nothing is lost: each entry is renamed into
// root/.default-migrating, which is then renamed to root/default. A start
// cut short part way finishes the move at the next one. It does nothing
// where there is no old layout (no identity.json at the top, no
// .default-migrating), where root/default already exists without one, or
// where root is missing: it may run at every start. Entries that are
// profiles already (folders holding identity.json) stay where they are.
func MigrateProfiles(root string) error {
	old := filepath.Join(root, "identity.json")
	half := filepath.Join(root, migrating)
	target := filepath.Join(root, DefaultProfile)
	_, oldErr := os.Stat(old)
	_, halfErr := os.Stat(half)
	if errors.Is(oldErr, fs.ErrNotExist) && errors.Is(halfErr, fs.ErrNotExist) {
		return nil
	}
	if _, err := os.Stat(target); err == nil {
		if halfErr == nil || oldErr == nil {
			return fmt.Errorf("chat: %s holds a client's files at its top and a %s profile too: move them by hand", root, DefaultProfile)
		}
		return nil
	}
	if err := os.MkdirAll(half, 0o700); err != nil {
		return err
	}
	entries, err := os.ReadDir(root)
	if err != nil {
		return err
	}
	for _, e := range entries {
		name := e.Name()
		if name == migrating || name == DefaultProfile {
			continue
		}
		if e.IsDir() {
			if _, err := os.Stat(filepath.Join(root, name, "identity.json")); err == nil {
				continue // a profile of its own
			}
		}
		if err := os.Rename(filepath.Join(root, name), filepath.Join(half, name)); err != nil {
			return fmt.Errorf("chat: moving %s into the %s profile: %w (the move goes on at the next start)", name, DefaultProfile, err)
		}
	}
	return os.Rename(half, target)
}
