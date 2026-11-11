//go:build !windows && !darwin

package chat

import (
	"os"
	"path/filepath"
	"testing"
)

// TestDownloadDirIsTheUsersDownloads: accepted files land in the folder
// the desktop names for downloads, in the user's language (xdg-user-dirs,
// through vfs-source-disk's UserPlaces), once it exists; in ~/Downloads
// where nothing names one; in the data directory where neither exists;
// $COMMS_CHAT_LAN_DOWNLOADS first.
func TestDownloadDirIsTheUsersDownloads(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("XDG_CONFIG_HOME", "")
	t.Setenv(EnvDownloads, "")
	t.Setenv(EnvHome, filepath.Join(home, "data"))
	if got := DownloadDir(); got != filepath.Join(home, "data", "files") {
		t.Errorf("with no Downloads folder: %q", got)
	}
	if err := os.Mkdir(filepath.Join(home, "Downloads"), 0o700); err != nil {
		t.Fatal(err)
	}
	if got := DownloadDir(); got != filepath.Join(home, "Downloads") {
		t.Errorf("with ~/Downloads: %q", got)
	}
	if err := os.MkdirAll(filepath.Join(home, ".config"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(home, ".config", "user-dirs.dirs"), []byte("XDG_DOWNLOAD_DIR=\"$HOME/Téléchargements\"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if got := DownloadDir(); got != filepath.Join(home, "data", "files") {
		t.Errorf("with the named folder not made yet: %q", got)
	}
	if err := os.Mkdir(filepath.Join(home, "Téléchargements"), 0o700); err != nil {
		t.Fatal(err)
	}
	if got := DownloadDir(); got != filepath.Join(home, "Téléchargements") {
		t.Errorf("with user-dirs.dirs naming it: %q", got)
	}
	t.Setenv(EnvDownloads, filepath.Join(home, "elsewhere"))
	if got := DownloadDir(); got != filepath.Join(home, "elsewhere") {
		t.Errorf("with %s: %q", EnvDownloads, got)
	}
}
