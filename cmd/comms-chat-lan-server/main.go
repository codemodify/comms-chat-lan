// Command comms-chat-lan-server is the machine everybody's client daemon
// connects to. It enrols whoever asks, decides the order of every
// message, stores every conversation, relays what it stores, and keeps
// what an absent client missed until it comes back and asks for it.
//
// Run one of these somewhere on the LAN — a desktop that is always on, a
// small server, a systemd unit or a Windows service (goframework.io's
// app-as-service) — and start comms-chat-lan-clientd on every machine
// that wants to talk.
//
//	comms-chat-lan-server
//	comms-chat-lan-server --port 47772 --name "the office"
//	COMMS_CHAT_LAN_NO_DISCOVERY=1 comms-chat-lan-server   # announce nothing
//	comms-chat-lan-server help
//
// It has no user interface and no dependency on one — `go list -deps
// ./cmd/comms-chat-lan-server` names no desktop-ui or terminal-ui
// package, and there is a test that says so.
//
// See docs/architecture.md and docs/protocol.md.
package main

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"github.com/codemodify/comms-chat-lan/chat"
	"github.com/codemodify/comms-chat-lan/chatserver"
	app "goframework.io/app-as-service"
	"goframework.io/cliflags"
	logconfig "goframework.io/logging-config"
	disk "goframework.io/vfs-source-disk"
)

// Name names the program.
const Name = "comms-chat-lan-server"

// Flags are the server's command line.
type Flags struct {
	Data        string `flagName:"data" flagDescription:"Data directory: history, roster, identity (default: comms-chat-lan-server in $XDG_DATA_HOME)"`
	Name        string `flagName:"name" flagDescription:"What this server calls itself when it announces"`
	Port        int    `flagName:"port" flagDescription:"TCP port clients connect to (0: the default, 47772)"`
	NoDiscovery bool   `flagName:"no-discovery" flagDescription:"Do not announce on the multicast group"`
	Ephemeral   bool   `flagName:"ephemeral" flagDescription:"Keep everything in memory: nothing is written to disk"`
	Version     bool   `flagName:"version" flagDescription:"Print the version and exit"`
	Verbose     bool   `flagName:"verbose" flagShortName:"v" flagDescription:"Log enrolments, connections and relays"`
}

func main() {
	err := cliflags.Execute(func() (*cliflags.Command, error) {
		return &cliflags.Command{Name: Name, Description: "The comms-chat-lan server: enrols, orders, stores and relays",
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
	if flags.NoDiscovery {
		_ = os.Setenv(chat.EnvNoDiscovery, "1")
	}
	data := flags.Data
	if data == "" {
		data = defaultDir()
	}
	if flags.Ephemeral {
		data = ""
	}
	level := logconfig.Info
	if flags.Verbose {
		level = logconfig.Debug
	}
	var srv *chatserver.Server
	app.Run(app.App[struct{}]{
		Name:        Name,
		Version:     chatserver.Version,
		Logging:     logconfig.Config{Level: level},
		StopTimeout: 10 * time.Second,
		Start: func(_ context.Context, a *app.Context[struct{}]) error {
			var err error
			srv, err = chatserver.Open(data)
			if err != nil && srv == nil {
				return err
			}
			if err != nil {
				// A read-only home should not stop the server; it should say so.
				a.Log.Warningf("%v (serving anyway)", err)
			}
			srv.Port = flags.Port
			srv.Name = flags.Name
			srv.Log = func(s string) { a.Log.Debugf("%s", s) }
			a.Log.Infof("%s  name=%q  id=%s", chatserver.Version, srv.DisplayName(), srv.ID())
			a.Log.Infof("storage   %s", storageName(data))
			a.Log.Infof("discovery %s", srv.Disc.Name())
			a.Log.Infof("enrolment is open: anyone who can reach this port is in")
			a.Log.Infof("nothing is encrypted and nobody is authenticated: see docs/security.md")
			return nil
		},
		Run: func(ctx context.Context, _ *app.Context[struct{}]) error { return srv.Run(ctx) },
	})
	return nil
}

// defaultDir is $COMMS_CHAT_LAN_HOME, else comms-chat-lan-server in the user's
// data folder ($XDG_DATA_HOME, ~/.local/share; the system's elsewhere).
func defaultDir() string {
	if d := os.Getenv(chat.EnvHome); d != "" {
		return d
	}
	if places, err := disk.UserPlaces("comms-chat-lan-server"); err == nil && places.Data != "" {
		return places.Data
	}
	return filepath.Join(os.TempDir(), "comms-chat-lan-server")
}

func storageName(dir string) string {
	if dir == "" {
		return "memory (nothing is written to disk)"
	}
	return dir
}
