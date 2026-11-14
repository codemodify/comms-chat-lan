// Command comms-chat-lan-client-gui is comms-chat-lan's desktop user
// interface. It connects to comms-chat-lan-clientd over a Unix socket and
// never touches the LAN itself: no multicast, no connection to the
// server, no message store.
//
//	comms-chat-lan-client-gui    # starts comms-chat-lan-clientd when it is not running
//
//	COMMS_CHAT_LAN_SOCK=/tmp/chat.sock comms-chat-lan-client-gui
//	GOFRAMEWORK_DESKTOP_UI_THEME=win95 comms-chat-lan-client-gui   # any desktop-ui theme pack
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
	"goframework.io/desktop-ui/appicon"
	_ "goframework.io/desktop-ui-platform-all" // Wayland and X11 (with the tray and notifications), Win32 or AppKit
	_ "goframework.io/desktop-ui-themes-all"   // every look the person may have chosen
	"goframework.io/desktop-ui/platform"
	"goframework.io/desktop-ui/style"
	"goframework.io/graphics-fonts/goframeworkglyphs"
)

func main() {
	var (
		sock     = flag.String("socket", chat.DefaultSocket(), "comms-chat-lan-clientd Unix socket")
		wait     = flag.Duration("wait", 3*time.Second, "how long to wait for the daemon at startup")
		light    = flag.Bool("light", false, "start with the light appearance")
		headless = flag.Bool("headless", false, "paint one frame offscreen, write chat.png and exit")
		sample   = flag.Bool("sample", false, "run against a private daemon seeded with sample data and no server")
		out      = flag.String("png", "chat.png", "where -headless writes its frame")
		version  = flag.Bool("version", false, "print the version and exit")
	)
	flag.Parse()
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

	look := style.PreferredLook()
	if *light {
		look = style.WithTheme(look, style.ThemeLight)
	}
	a := ui.New(ui.Options{Look: look, Headless: *headless, WatchLook: true, AppID: "comms-chat-lan"})
	// the window icon: GoFramework Glyphs' speech bubble on a blue tile,
	// the framework's own drawing (no upstream icon set, no notice)
	a.SetIcon(appicon.GlyphRGB(goframeworkglyphs.Chat, 0x2f, 0x6f, 0xd0)...)

	win, err := a.NewWindow(platform.WindowOptions{
		Title: "Chat", Width: 1100, Height: 720, MinWidth: 720, MinHeight: 460,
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
