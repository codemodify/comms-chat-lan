// Command comms-chat-lan-clientd is the daemon on your own machine. It
// connects to the comms-chat-lan-server at the address you gave it
// (Settings › Me in any front end, kept in the profile; --server or
// COMMS_CHAT_LAN_SERVER for a run), over TCP alone, enrols with it, keeps
// a local copy of everything it is told, and offers that copy to the
// front ends over goframework's application protocol (chatapi.Chat): on a
// Unix socket only the user reaches, and on a WebSocket on the loopback
// interface for comms-chat-lan-client-wui, which wants the token in
// comms-chat-lan-clientd.token beside the socket.
//
// It is the only thing in this application that talks to the server, and
// it has no user interface and no dependency on one — `go list -deps
// ./cmd/comms-chat-lan-clientd` names no desktop-ui or terminal-ui
// package, and there is a test that says so. Start it, then start
// comms-chat-lan-client-gui (the desktop window) or
// comms-chat-lan-client-tui (the terminal one) or comms-chat-lan-client-wui
// (the browser one), or all of them at once.
//
//	comms-chat-lan-clientd
//	comms-chat-lan-clientd --nick sam
//	comms-chat-lan-clientd --server kestrel        # kestrel:47772, for this run
//	COMMS_CHAT_LAN_SERVER=10.0.0.5:47772 comms-chat-lan-clientd
//	comms-chat-lan-clientd help
//	comms-chat-lan-clientd install     # start at every login, as the user's service (and now)
//	comms-chat-lan-clientd uninstall   # stop starting at login
//
// Because it caches, it is useful before it has reached the server: the front
// ends open, the history is there, and a message composed while the
// server is unreachable is kept and sent when it is not.
//
// It runs as a user service as well as by hand (goframework.io's
// app-as-service: systemd's readiness, Windows' service manager), and
// stops on Ctrl+C or SIGTERM.
//
// See docs/architecture.md and docs/protocol.md.
package main

import (
	"context"
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/codemodify/comms-chat-lan/chat"
	"github.com/codemodify/comms-chat-lan/chatapi"
	"github.com/codemodify/comms-chat-lan/chatclientd"
	app "goframework.io/app-as-service"
	"goframework.io/cliflags"
	logconfig "goframework.io/logging-config"
	httpserver "goframework.io/networking-http-server"
	"goframework.io/terminal/console"
)

// Name names the program.
const Name = "comms-chat-lan-clientd"

// Flags are the daemon's command line.
type Flags struct {
	Profile   string `flagName:"profile" flagDescription:"The profile: ~/.data/comms-chat-lan/<profile>, with a socket and web ports of its own (default: default; COMMS_CHAT_LAN_PROFILE)"`
	Socket    string `flagName:"socket" flagDescription:"Unix socket to listen on (default: comms-chat-lan-clientd.sock in $XDG_RUNTIME_DIR/comms-chat-lan, in <profile>/ there for a profile not default)"`
	Data      string `flagName:"data" flagDescription:"Data directory: history, roster, identity (default: ~/.data/comms-chat-lan/<profile>)"`
	Server    string `flagName:"server" flagDescription:"The server's address (host or host:port), over the one set in Settings › Me, for this run"`
	Nick      string `flagName:"nick" flagDescription:"Nickname to use, over identity.json, for this run"`
	Ephemeral bool   `flagName:"ephemeral" flagDescription:"Keep everything in memory: nothing is written to disk"`
	Verbose   bool   `flagName:"verbose" flagShortName:"v" flagDescription:"Log the link, enrolment and queue activity"`
	Web       string `flagName:"web" flagDescription:"The WebSocket comms-chat-lan-client-wui reaches (default: ws://127.0.0.1:47774/clients for the default profile, a port of its own for another; off: none); it wants the token in comms-chat-lan-clientd.token beside the socket"`
	WUI       string `flagName:"wui" flagDescription:"Where comms-chat-lan-client-wui serves its page (default: 127.0.0.1:47775 for the default profile, a port of its own for another), whose pages alone may open the WebSocket"`
	WUIHosts  string `flagName:"wui-hosts" flagDescription:"More names comms-chat-lan-client-wui is reached by, comma-separated, as its --hosts"`
}

func main() {
	console.AttachParent() // Windows: no console window at logon, a prompt's when run from one
	if err := cliflags.Execute(commands); err != nil {
		fmt.Fprintln(os.Stderr, Name+":", err)
		os.Exit(1)
	}
}

// commands is the daemon's command line: serve, and install and uninstall
// (install.go).
func commands() (*cliflags.Command, error) {
	root := &cliflags.Command{Name: Name, Version: chat.Version, Description: "The comms-chat-lan client daemon: the cache and the front ends' socket",
		Examples: []string{Name, Name + " --nick sam", Name + " install"},
		Flags:    &Flags{}, Handler: serve}
	if err := root.AddCommand(atLoginCommands()...); err != nil {
		return nil, err
	}
	return root, nil
}

func flagsOf(invocation *cliflags.Invocation) *Flags {
	if flags, ok := invocation.Flags.(*Flags); ok {
		return flags
	}
	if flags, ok := invocation.Globals.(*Flags); ok {
		return flags
	}
	return &Flags{}
}

func serve(invocation *cliflags.Invocation) error {
	flags := flagsOf(invocation)
	if err := chat.SetProfile(flags.Profile); err != nil {
		return err
	}
	socket := flags.Socket
	if socket == "" {
		socket = chat.DefaultSocket()
	}
	if flags.Nick != "" {
		// Before the store opens, so the identity it loads already has it.
		_ = os.Setenv(chat.EnvNick, flags.Nick)
	}
	data := flags.Data
	if data == "" {
		if os.Getenv(chat.EnvHome) == "" {
			// The layout before profiles moves into default/ (profile.go).
			if err := chat.MigrateProfiles(chat.DataRoot()); err != nil {
				return err
			}
		}
		data = chat.DataDir()
	}
	if flags.Ephemeral {
		data = ""
	}
	level := logconfig.Info
	if flags.Verbose {
		level = logconfig.Debug
	}
	var (
		d        *chatclientd.Daemon
		listener *chatclientd.Listener
	)
	app.Run(app.App[struct{}]{
		Name:        Name,
		Version:     chatclientd.Version,
		Logging:     logconfig.Config{Level: level},
		StopTimeout: 10 * time.Second,
		// Start binds the socket, so the daemon is ready (systemd's
		// READY=1) once a front end can connect.
		Start: func(ctx context.Context, a *app.Context[struct{}]) error {
			var err error
			d, err = chatclientd.Open(data, flags.Server)
			if err != nil && d == nil {
				return err
			}
			if err != nil {
				// A read-only home should not stop the app; it should say so.
				a.Log.Warningf("%v (serving anyway)", err)
			}
			d.Log = func(s string) { a.Log.Debugf("%s", s) }
			// online while a front end is open (the owner, 2026-11-16)
			d.FollowFrontEnds = true
			// A lock clash means another clientd already owns the socket:
			// saying so beats silently taking it over.
			web, wui := flags.Web, flags.WUI
			if web == "" {
				web = chatapi.WebSocketAddress()
			}
			if web == "off" {
				web = ""
			}
			if wui == "" {
				wui = chatapi.WUIAddress()
			}
			origins, err := originsOf(wui, flags.WUIHosts)
			if err != nil {
				return err
			}
			if listener, err = chatclientd.Listen(ctx, socket, d, chatclientd.ListenOptions{WebSocket: web, Origins: origins, Log: a.LogPipe()}); err != nil {
				return err
			}
			self := d.Store.Self()
			a.Log.Infof("%s  nick=%q  id=%s", chatclientd.Version, self.Nick, self.ID)
			a.Log.Infof("socket    %s  (mode 0600, this user only)", socket)
			if web != "" {
				a.Log.Infof("web       %s  (the token in %s; pages of %s)", web, chat.RuntimeFile(socket, chatapi.TokenName), wui)
			}
			a.Log.Infof("profile   %s", chat.Profile())
			a.Log.Infof("storage   %s", storageName(d.Store.Dir()))
			a.Log.Infof("server    %s", serverName(flags.Server))
			if err := d.LoadKeys(); err != nil {
				return err
			}
			a.Log.Infof("key       %s", d.Fingerprint().Grouped())
			a.Log.Infof("TLS 1.3 to the server, its key pinned on first use: see docs/security.md")
			return nil
		},
		Run: func(ctx context.Context, _ *app.Context[struct{}]) error {
			return listener.Serve(ctx)
		},
	})
	return nil
}

// originsOf are the origins of the web UI's pages, given where it is
// reached (its address, and more names comma-separated): an error for a
// name that is not a Host value (host[:port]).
func originsOf(wui, hosts string) (list []string, err error) {
	var names []string
	for _, host := range strings.Split(hosts, ",") {
		if host = strings.TrimSpace(host); host != "" {
			names = append(names, host)
		}
	}
	defer func() { // OriginsOf panics on such a name
		if problem := recover(); problem != nil {
			list, err = nil, fmt.Errorf("the web UI's names (%q, hosts %q): %v", wui, hosts, problem)
		}
	}()
	return httpserver.OriginsOf(wui, names...), nil
}

func serverName(addr string) string {
	if addr == "" {
		return "the one set in Settings › Me (none: the front ends ask for it)"
	}
	return addr
}

func storageName(dir string) string {
	if dir == "" {
		return "memory (nothing is written to disk)"
	}
	return dir
}
