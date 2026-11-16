// Command comms-chat-lan-client-tui is comms-chat-lan's terminal front
// end. It talks to comms-chat-lan-clientd over the same Unix socket and
// the same API (chatapi.Chat) as the desktop UI, so the two can be open at once and
// agree with each other.
//
// It is meant for a machine you are on over ssh, where the desktop UI is
// not an option:
//
//	comms-chat-lan-client-tui    # starts comms-chat-lan-clientd when it is not running
//
//	COMMS_CHAT_LAN_SOCK=/tmp/chat.sock comms-chat-lan-client-tui
//
// Ctrl+G lists every key and every command; the button at the right end
// of the top bar opens Settings. Built on goframework.io's terminal-ui.
package main

import (
	"context"
	"flag"
	"fmt"
	"log"
	"time"

	"github.com/codemodify/comms-chat-lan/chat"
	"github.com/codemodify/comms-chat-lan/chatclient"
	"github.com/codemodify/comms-chat-lan/chattui"
	ui "goframework.io/terminal-ui"
)

func main() {
	profile := flag.String("profile", "", "the profile: its clientd, socket and data (default: default; COMMS_CHAT_LAN_PROFILE)")
	sock := flag.String("socket", "", "comms-chat-lan-clientd Unix socket (default: the profile's)")
	wait := flag.Duration("wait", 3*time.Second, "how long to wait for the daemon at startup")
	version := flag.Bool("version", false, "print the version and exit")
	flag.Parse()
	// The profile before the socket and any clientd started: it passes
	// COMMS_CHAT_LAN_PROFILE on (chatclient.EnsureDaemon).
	if err := chat.SetProfile(*profile); err != nil {
		log.Fatalf("comms-chat-lan-client-%s: %v", "tui", err)
	}
	if *sock == "" {
		*sock = chat.DefaultSocket()
	}
	if *version {
		fmt.Println("comms-chat-lan-client-tui", chat.Version)
		return
	}

	// The theme picked in Settings, the terminal program's own
	// (~/.config/comms-chat-lan/comms-chat-lan-client-tui.json).
	prefsFile := chattui.PrefsFile()
	chattui.SetPrefsFile(prefsFile)
	chattui.AskForServer(true) // none set: Settings asks for it
	prefs, err := chattui.LoadPrefs(prefsFile)
	if err != nil {
		log.Printf("comms-chat-lan-client-tui: %s: %v (the default theme is used)", prefsFile, err)
	}
	app := ui.New(ui.Options{Mouse: ui.MouseClicks, Title: "comms-chat-lan", Theme: chattui.ThemeNamed(prefs.Theme)})
	// the screen at once: "Connecting…", or "Starting
	// comms-chat-lan-clientd…" while it is started (goframework R115), then
	// the chat; on failure the reason, on the screen, with Retry
	starting := chattui.NewStarting(app, func(started func()) (*chatclient.Client, error) {
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		return chatclient.Open(ctx, chatclient.Options{Address: *sock, Name: "tui"}, *wait, started)
	})
	defer func() {
		if cli := starting.Client(); cli != nil {
			_ = cli.Close()
		}
	}()
	app.Do(starting.Start)
	if err := app.Run(starting.Root()); err != nil {
		log.Fatalf("comms-chat-lan-client-tui: %v", err)
	}
}
