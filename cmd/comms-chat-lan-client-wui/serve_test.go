package main

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"goframework.io/app-plugin/client/ensure"
	disk "goframework.io/vfs-source-disk"
)

// The package's tests start no server: "open" finds one answering.
func init() { startServing = noServer }

// noServer stands in for ensure.Daemon: a server answers already.
func noServer(context.Context, ensure.Options) (ensure.Result, error) { return ensure.Result{}, nil }

// "open" starts the page's server when nothing answers (the suite's WUI
// standard): ensure at the page's address, this program, the flags "open"
// was given without "open"; then the page opened.
func TestOpenStartsTheServerFirst(t *testing.T) {
	if got := strings.Join(serverArgs([]string{"--listen", "127.0.0.1:1", "open", "--sign-in"}), " "); got != "--listen 127.0.0.1:1 --sign-in" {
		t.Fatalf("server args %q", got)
	}
	dir := t.TempDir()
	places := disk.Places{Logs: filepath.Join(dir, "logs"), Runtime: filepath.Join(dir, "run")}
	var started []ensure.Options
	startServing = func(_ context.Context, options ensure.Options) (ensure.Result, error) {
		started = append(started, options)
		return ensure.Result{}, nil
	}
	defer func() { startServing = noServer }()
	var opened []string
	openBrowser = func(target string) error { opened = append(opened, target); return nil }
	defer func() { openBrowser = nil }()
	if err := give(true, settings{Flags: Flags{Listen: "0.0.0.0:47775"}}, places); err != nil || len(opened) != 1 {
		t.Fatalf("open: %v, opened %q", err, opened)
	}
	self, _ := os.Executable()
	if len(started) != 1 || started[0].Name != Name || started[0].Address != "tcp://127.0.0.1:47775" || started[0].Program != self ||
		strings.Join(started[0].Args, " ") != strings.Join(serverArgs(os.Args[1:]), " ") || started[0].Logs != places.Logs || filepath.Dir(started[0].Lock) != places.Runtime {
		t.Fatalf("started %+v", started)
	}
}
