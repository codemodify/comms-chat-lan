// Command comms-chat-lan-clientd is the daemon on your own machine. It
// finds the comms-chat-lan-server on your network, enrols with it, keeps
// a local copy of everything it is told, and exposes that copy to the
// front ends over a Unix socket as JSON-RPC 2.0 (NDJSON).
//
// It is the only thing in this application that talks to the server, and
// it has no user interface and no dependency on one — `go list -deps
// ./cmd/comms-chat-lan-clientd` names no desktop-ui or terminal-ui
// package, and there is a test that says so. Start it, then start
// comms-chat-lan-client-gui (the desktop window) or
// comms-chat-lan-client-tui (the terminal one), or both at once.
//
//	comms-chat-lan-clientd
//	comms-chat-lan-clientd --nick sam
//	comms-chat-lan-clientd --server kestrel        # where multicast does not reach
//	COMMS_CHAT_LAN_SERVER=10.0.0.5:47772 comms-chat-lan-clientd
//	comms-chat-lan-clientd help
//
// Because it caches, it is useful before it has found anything: the front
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
	"time"

	"github.com/codemodify/comms-chat-lan/chat"
	"github.com/codemodify/comms-chat-lan/chatclientd"
	app "goframework.io/app-as-service"
	"goframework.io/cliflags"
	logconfig "goframework.io/logging-config"
)

// Name names the program.
const Name = "comms-chat-lan-clientd"

// Flags are the daemon's command line.
type Flags struct {
	Socket      string `flagName:"socket" flagDescription:"Unix socket to listen on (default: comms-chat-lan-clientd.sock in $XDG_RUNTIME_DIR)"`
	Data        string `flagName:"data" flagDescription:"Data directory: history, roster, identity (default: comms-chat-lan in $XDG_DATA_HOME)"`
	Server      string `flagName:"server" flagDescription:"The server's address (host or host:port); empty listens for its beacon"`
	Nick        string `flagName:"nick" flagDescription:"Nickname to use, over identity.json, for this run"`
	NoDiscovery bool   `flagName:"no-discovery" flagDescription:"Do not listen on the multicast group"`
	Ephemeral   bool   `flagName:"ephemeral" flagDescription:"Keep everything in memory: nothing is written to disk"`
	Version     bool   `flagName:"version" flagDescription:"Print the version and exit"`
	Verbose     bool   `flagName:"verbose" flagShortName:"v" flagDescription:"Log the link, enrolment and queue activity"`
}

func main() {
	err := cliflags.Execute(func() (*cliflags.Command, error) {
		return &cliflags.Command{Name: Name, Description: "The comms-chat-lan client daemon: the cache and the front ends' socket",
			Flags: &Flags{}, Handler: serve}, nil
	})
	if err != nil {
		fmt.Fprintln(os.Stderr, Name+":", err)
		os.Exit(1)
	}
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
	if flags.Version {
		fmt.Println(Name, chat.Version)
		return nil
	}
	socket := flags.Socket
	if socket == "" {
		socket = chat.DefaultSocket()
	}
	if flags.Nick != "" {
		// Before the store opens, so the identity it loads already has it.
		_ = os.Setenv(chat.EnvNick, flags.Nick)
	}
	if flags.NoDiscovery {
		_ = os.Setenv(chat.EnvNoDiscovery, "1")
	}
	data := flags.Data
	if data == "" {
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
			// A lock clash means another clientd already owns the socket:
			// saying so beats silently taking it over.
			if listener, err = chatclientd.Listen(ctx, socket); err != nil {
				return err
			}
			self := d.Store.Self()
			a.Log.Infof("%s  nick=%q  id=%s", chatclientd.Version, self.Nick, self.ID)
			a.Log.Infof("socket    %s  (mode 0600, this user only)", socket)
			a.Log.Infof("storage   %s", storageName(d.Store.Dir()))
			a.Log.Infof("server    %s", serverName(flags.Server))
			a.Log.Infof("no encryption and no authentication on the LAN: see docs/security.md")
			return nil
		},
		Run: func(ctx context.Context, _ *app.Context[struct{}]) error {
			return listener.Serve(ctx, d)
		},
	})
	return nil
}

func serverName(addr string) string {
	if addr == "" {
		return "whichever one announces itself on the LAN"
	}
	return addr
}

func storageName(dir string) string {
	if dir == "" {
		return "memory (nothing is written to disk)"
	}
	return dir
}
