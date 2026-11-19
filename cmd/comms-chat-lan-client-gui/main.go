// Command comms-chat-lan-client-gui is comms-chat-lan's desktop user
// interface. It connects to comms-chat-lan-clientd over a Unix socket and
// never touches the LAN itself: no socket of its own on the network, no
// connection to the server, no message store.
//
//	comms-chat-lan-client-gui    # starts comms-chat-lan-clientd when it is not running
//
//	COMMS_CHAT_LAN_SOCK=/tmp/chat.sock comms-chat-lan-client-gui
//	GOFRAMEWORK_DESKTOP_UI_THEME=win95 comms-chat-lan-client-gui   # any desktop-ui theme pack
//
// The theme is Breeze light (the owner's light default for every app,
// 2026-11-15), whatever look.json says, until Settings › Appearance keeps
// a theme for comms-chat-lan alone, or the shared one (look.json), in
// ~/.config/comms-chat-lan/comms-chat-lan-client-gui-theme.json.
//
// Built on goframework.io's desktop-ui.
package main

import (
	"context"
	"flag"
	"fmt"
	"log"
	"time"

	"github.com/codemodify/comms-chat-lan/chat"
	"github.com/codemodify/comms-chat-lan/chatclient"
	"github.com/codemodify/comms-chat-lan/chatclientd"
	"github.com/codemodify/comms-chat-lan/chatui"
	ui "goframework.io/desktop-ui"
	_ "goframework.io/desktop-ui-platform-all" // Wayland and X11 (with the tray and notifications), Win32 or AppKit
	_ "goframework.io/desktop-ui-themes-all"   // every look the person may have chosen
	"goframework.io/desktop-ui/appicon"
	"goframework.io/desktop-ui/platform"
	"goframework.io/desktop-ui/style"
	"goframework.io/graphics-fonts/goframeworkglyphs"
)

func main() {
	style.UseToolIcons() // its bars, menus and buttons draw the toolkit's tool icons
	var (
		profile  = flag.String("profile", "", "the profile: its clientd, socket and data (default: default; COMMS_CHAT_LAN_PROFILE)")
		sock     = flag.String("socket", "", "comms-chat-lan-clientd Unix socket (default: the profile's)")
		wait     = flag.Duration("wait", 3*time.Second, "how long to wait for the daemon at startup")
		light    = flag.Bool("light", false, "start with the light appearance")
		headless = flag.Bool("headless", false, "paint one frame offscreen, write chat.png and exit")
		sample   = flag.Bool("sample", false, "run against a private daemon seeded with sample data and no server")
		out      = flag.String("png", "chat.png", "where -headless writes its frame")
		version  = flag.Bool("version", false, "print the version and exit")
	)
	flag.Parse()
	// The profile before the socket and any clientd started: it passes
	// COMMS_CHAT_LAN_PROFILE on (chatclient.EnsureDaemon).
	if err := chat.SetProfile(*profile); err != nil {
		log.Fatalf("comms-chat-lan-client-%s: %v", "gui", err)
	}
	if *sock == "" {
		*sock = chat.DefaultSocket()
	}
	if *version {
		fmt.Println("comms-chat-lan-client-gui", chat.Version)
		return
	}

	socket := *sock
	if *sample {
		// A window with something in it, for a screenshot or a first
		// look, without touching the real daemon, the real history or
		// any server at all.
		ctx, cancel := context.WithCancel(context.Background())
		defer cancel()
		s, stop, err := chatclientd.StartSample(ctx)
		if err != nil {
			log.Fatalf("comms-chat-lan-client-gui: %v", err)
		}
		defer stop()
		socket = s
	}

	// The theme every desktop-ui app shares (look.json), or comms-chat-lan's
	// own from Settings › Appearance (goframework R218): the application's
	// level of the theme cascade, kept in a file of the program's own.
	look := style.PreferredLook()
	if *light {
		look = style.WithTheme(look, style.ThemeLight)
	}
	themeFile := chatui.ThemeFile()
	chatui.SetThemeFile(themeFile)
	chatui.SetPrefsFile(chatui.PrefsFile()) // the left pane hidden or not
	chatui.AskForServer(true)               // none set: Settings › Me asks for it
	// Breeze light until Settings › Appearance keeps a pick (or the
	// shared theme) in the file.
	own := chatui.StartTheme(themeFile)
	for _, name := range []string{style.LoadAppearance().Name, own.Pack} {
		if note := style.MissingThemeNote(name); note != "" {
			log.Print("comms-chat-lan-client-gui: " + note)
		}
	}
	a := ui.New(ui.Options{Look: look, Theme: own, Headless: *headless, WatchLook: true, AppID: "comms-chat-lan"})
	// the window icon: GoFramework Glyphs' speech bubble on a blue tile,
	// the framework's own drawing (no upstream icon set, no notice)
	a.SetIcon(appicon.GlyphRGB(goframeworkglyphs.Chat, 0x2f, 0x6f, 0xd0)...)

	win, err := a.NewWindow(platform.WindowOptions{
		Title: "Chat", Width: 1100, Height: 720, MinWidth: 320, MinHeight: 300, // the floor with the list hidden; chatui raises it while the list shows
		Headless: *headless,
	})
	if err != nil {
		log.Fatalf("comms-chat-lan-client-gui: %v", err)
	}
	// the window at once: "Connecting…", or "Starting
	// comms-chat-lan-clientd…" while it is started (goframework R115), then
	// the chat; on failure the reason, in the window, with Retry
	starting := chatui.Start(a, win, func(started func()) (*chatclient.Client, error) {
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		return chatclient.Open(ctx, chatclient.Options{Address: socket, Name: "gui"}, *wait, started)
	})
	defer func() {
		if cli := starting.Client(); cli != nil {
			_ = cli.Close()
		}
	}()

	if *headless {
		starting.Wait()
		a.PumpOnce()
		if err := win.WritePNG(*out); err != nil {
			log.Fatalf("comms-chat-lan-client-gui: %v", err)
		}
		fmt.Println("wrote " + *out)
		return
	}
	if err := a.Run(); err != nil {
		log.Fatalf("comms-chat-lan-client-gui: %v", err)
	}
}
