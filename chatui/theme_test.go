package chatui

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"goframework.io/desktop-ui/style"

	// every engine, as the program links them (cmd/comms-chat-lan-client-gui)
	_ "goframework.io/desktop-ui-themes-all"
)

// lookIn moves look.json into the test's own folders and writes it naming
// shared; "" writes none.
func lookIn(t *testing.T, config, shared string) {
	t.Helper()
	t.Setenv("XDG_CONFIG_HOME", config)
	t.Setenv("HOME", filepath.Dir(config))
	if !strings.HasPrefix(style.AppearancePath(), config) || !strings.HasPrefix(style.UitoolkitAppearancePath(), config) {
		t.Fatalf("look.json is not in the test's folder: %s", style.AppearancePath())
	}
	os.Remove(style.AppearancePath())
	if shared == "" {
		return
	}
	if err := style.SaveAppearance(style.Appearance{Name: shared}); err != nil {
		t.Fatal(err)
	}
}

// With no theme file of its own the window is Breeze light (the owner's
// light default for every app, 2026-11-15), whatever look.json says or
// with none; a kept pick wins, and so does a kept "" (the shared theme).
func TestTheDefaultThemeIsBreezeLight(t *testing.T) {
	config := filepath.Join(t.TempDir(), "config")
	own := filepath.Join(t.TempDir(), "comms-chat-lan-client-gui-theme.json")
	for _, shared := range []string{"", "hangar", "adwaita", "breeze6-night"} {
		lookIn(t, config, shared)
		if got := StartTheme(own).Pack; got != "breeze6" {
			t.Errorf("look.json %q: %q, want breeze6", shared, got)
		}
		if got := StartTheme("").Pack; got != "breeze6" {
			t.Errorf("look.json %q, no file named: %q, want breeze6", shared, got)
		}
	}
	for _, kept := range []string{"win95", ""} {
		if err := style.SaveThemeOverride(own, style.ThemeOverride{Pack: kept}); err != nil {
			t.Fatal(err)
		}
		if got := StartTheme(own).Pack; got != kept {
			t.Errorf("kept %q, started in %q", kept, got)
		}
	}
}
