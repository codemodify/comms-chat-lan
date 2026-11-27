// Command comms-chat-lan-client-wui is comms-chat-lan's web UI: it serves
// the page, which shows the chat comms-chat-lan-clientd owns in a browser
// (the same one the desktop and terminal UIs show), on the loopback
// interface by default, and passes the page's connection on to clientd's
// WebSocket. It never touches the LAN itself, and holds no state.
//
//	comms-chat-lan-client-wui         # prints the page's address on a terminal; starts clientd when it is not running
//	comms-chat-lan-client-wui link    # prints the page's address (a new link with sign-in on)
//	comms-chat-lan-client-wui open    # opens it in the default browser
//
// Sign-in is off by default (the owner, 2026-11-14): the page is at
// http://127.0.0.1:47775/ for every user account on the machine, while
// the Hosts and Origins checks keep other sites' pages out. With
// "signIn": true in comms-chat-lan-client-wui.json in the user's config
// folder for "comms-chat-lan" (COMMS_CHAT_LAN_CLIENT_WUI_SIGNIN=true), or
// --sign-in, the page is for the person given its link: a launch link,
// good once, for ten minutes, which the browser exchanges for a session
// (goframework.io/networking-http-server's Launch, goframework R112),
// ended after 12 hours unused or 7 days at most (the page has no Sign out,
// the owner 2026-11-14); link and open give a new one (give them
// --sign-in too when the server was given it). The links are signed with the key in comms-chat-lan-client-wui.key beside
// clientd's socket, which only the user may read; the page reaches clientd
// with the token in comms-chat-lan-clientd.token beside it, which this
// server presents and the page never sees.
//
// It runs as a user service too (goframework.io's app-as-service).
package main

import (
	"context"
	"fmt"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/codemodify/comms-chat-lan/chat"
	"github.com/codemodify/comms-chat-lan/chatapi"
	"github.com/codemodify/comms-chat-lan/chatclient"
	"github.com/codemodify/comms-chat-lan/chatwui"
	"github.com/codemodify/comms-chat-lan/chatwui/frontend"
	app "goframework.io/app-as-service"
	"goframework.io/app-plugin/client/ensure"
	"goframework.io/app-plugin/client/ensure/webui"
	"goframework.io/app-spec/protocol/transport"
	"goframework.io/cliflags"
	config "goframework.io/config-json"
	source "goframework.io/config-source-file"
	logconfig "goframework.io/logging-config"
	httpserver "goframework.io/networking-http-server"
	disk "goframework.io/vfs-source-disk"
)

// Name names the program.
const Name = "comms-chat-lan-client-wui"

// KeyName is the file holding the key the launch links are signed with,
// beside clientd's socket (chat.RuntimeFile).
const KeyName = "comms-chat-lan-client-wui.key"

// Flags are the web UI's command line.
type Flags struct {
	Profile string `flagName:"profile" flagDescription:"The profile whose clientd this page reaches, and the ports of its own (default: default; COMMS_CHAT_LAN_PROFILE)"`
	Listen  string `flagName:"listen" flagDescription:"Where the page is served (default: 127.0.0.1:47775 for the default profile, a port of its own for another); give clientd the same with --wui"`
	Daemon  string `flagName:"daemon" flagDescription:"clientd's WebSocket (default: ws://127.0.0.1:47774/clients for the default profile, a port of its own for another)"`
	Hosts   string `flagName:"hosts" flagDescription:"More names the page is reached by, comma-separated (chat.lan:47775); any other is refused; give clientd the same with --wui-hosts"`
	Socket  string `flagName:"socket" flagDescription:"clientd's socket, beside which its token and the links' key are (default: comms-chat-lan-clientd.sock in $XDG_RUNTIME_DIR/comms-chat-lan)"`
	Token   string `flagName:"token" flagDescription:"The token clientd admits this server by, for a clientd whose token file is not beside the socket (default: that file's)"`
	Verbose bool   `flagName:"verbose" flagShortName:"v" flagDescription:"Log every problem passing a page's connection on"`
	SignIn  bool   `flagName:"sign-in" flagDescription:"Turn on the launch link's sign-in: off by default, any user account on this machine reaches the page (\"signIn\": true in comms-chat-lan-client-wui.json turns it on too)"`
}

// FileConfig is comms-chat-lan-client-wui.json, in the user's config
// folder for "comms-chat-lan"; the environment's
// COMMS_CHAT_LAN_CLIENT_WUI_* override it.
type FileConfig struct {
	// SignIn turns on the launch link's sign-in (--sign-in does too): off
	// by default, any user account on this machine reaches the page; on,
	// only the person given a link. Turn it on where
	// the machine's other accounts are not trusted.
	SignIn bool `json:"signIn,omitempty"`
}

// loadFileConfig reads FileConfig from folder (none there: the defaults).
func loadFileConfig(folder string) (FileConfig, error) {
	var settings FileConfig
	_, err := config.Load(&settings,
		source.Open(filepath.Join(folder, Name+".json")),
		source.Environment("COMMS_CHAT_LAN_CLIENT_WUI"),
	)
	return settings, err
}

func main() {
	err := cliflags.Execute(func() (*cliflags.Command, error) {
		root := &cliflags.Command{Name: Name, Version: chat.Version,
			Description: "The comms-chat-lan web UI: the page, and its connection to comms-chat-lan-clientd",
			Examples:    []string{Name, Name + " link", Name + " open", Name + " --listen 127.0.0.1:47775"},
			Flags:       &Flags{}, Handler: serve}
		if err := root.AddCommand(
			&cliflags.Command{Name: "link", Description: "Print a new link to the page, good once, for ten minutes", Handler: giveLink(false)},
			&cliflags.Command{Name: "open", Description: "Open a new link to the page in the default browser", Handler: giveLink(true)},
		); err != nil {
			return nil, err
		}
		return root, nil
	})
	if err != nil {
		fmt.Fprintln(os.Stderr, Name+":", err)
		os.Exit(1)
	}
}

// settings are the flags with their defaults filled in.
type settings struct {
	Flags
	hosts      []string
	profileErr error
}

// withFile turns sign-in on when the config file (or the environment)
// does.
func (thisRef settings) withFile() (settings, error) {
	places, err := disk.UserPlaces("comms-chat-lan")
	if err != nil {
		return thisRef, err
	}
	file, err := loadFileConfig(places.Config)
	if err != nil {
		return thisRef, err
	}
	thisRef.SignIn = thisRef.SignIn || file.SignIn
	return thisRef, nil
}

func settingsOf(invocation *cliflags.Invocation) settings {
	flags, ok := invocation.Globals.(*Flags)
	if !ok || flags == nil {
		if flags, ok = invocation.Flags.(*Flags); !ok || flags == nil {
			flags = &Flags{}
		}
	}
	out := settings{Flags: *flags}
	out.profileErr = chat.SetProfile(out.Profile)
	if out.Listen == "" {
		out.Listen = chatapi.WUIAddress()
	}
	if out.Daemon == "" {
		out.Daemon = chatapi.WebSocketAddress()
	}
	if out.Socket == "" {
		out.Socket = chat.DefaultSocket()
	}
	for _, host := range strings.Split(out.Hosts, ",") {
		if host = strings.TrimSpace(host); host != "" {
			out.hosts = append(out.hosts, host)
		}
	}
	return out
}

// token is how the server reads clientd's token: the file's, at each
// connection passed on (clientd may make it after this started), or the
// one given.
func (thisRef settings) token() func() (string, error) {
	if thisRef.Token != "" {
		given := thisRef.Token
		return func() (string, error) { return given, nil }
	}
	file := chat.RuntimeFile(thisRef.Socket, chatapi.TokenName)
	return func() (string, error) { return transport.TokenFile(file) }
}

func serve(invocation *cliflags.Invocation) error {
	given, err := settingsOf(invocation).withFile()
	if err == nil {
		err = given.profileErr
	}
	if err != nil {
		return err
	}
	var (
		listener net.Listener
		web      *httpserver.Server
	)
	app.Run(app.App[struct{}]{
		Name:    Name,
		Version: chat.Version,
		Logging: logconfig.Config{Level: logconfig.Info},
		Start: func(ctx context.Context, a *app.Context[struct{}]) error {
			key, err := page(given, disk.Places{}).LaunchKey()
			if err != nil {
				return err
			}
			logf := func(string, ...any) {}
			if given.Verbose {
				logf = a.Log.Warningf
			}
			// clientd started when it is not running (goframework R115), the
			// default one alone: another --daemon is not this program's to
			// start; the page shows why when it could not be
			var ensure func(ctx context.Context, starting func()) error
			if given.Daemon == chatapi.WebSocketAddress() {
				ensure = func(ctx context.Context, starting func()) error {
					err := chatclient.EnsureDaemon(ctx, given.Socket, starting)
					if err != nil {
						a.Log.Warningf("%v", err)
					}
					return err
				}
			}
			handler, err := chatwui.New(chatwui.Config{Daemon: given.Daemon, Page: frontend.Files, Log: logf,
				Listen: given.Listen, Hosts: given.hosts, Key: key, Token: given.token(), Ensure: ensure, SignIn: given.SignIn})
			if err != nil {
				return err
			}
			if listener, err = net.Listen("tcp", given.Listen); err != nil {
				return err
			}
			web = &httpserver.Server{HTTP: &http.Server{Handler: handler, ReadHeaderTimeout: 10 * time.Second}}
			a.Log.Infof("serving the page at http://%s/, comms-chat-lan-clientd at %s", listener.Addr(), given.Daemon)
			// the link is printed where only the person sees it: a terminal,
			// not a log or a service's journal
			if info, err := os.Stdout.Stat(); err == nil && info.Mode()&os.ModeCharDevice != 0 {
				link, err := handler.Link((webui.Page{Listen: listener.Addr().String()}).Address())
				if err != nil {
					return err
				}
				if given.SignIn {
					fmt.Printf("%s: open %s (good once, for ten minutes; %s link gives another)\n", Name, link, Name)
				} else {
					fmt.Printf("%s: open %s\n", Name, link)
				}
			} else {
				a.Log.Infof("for the page's link, run %s link (or %s open)", Name, Name)
			}
			return nil
		},
		Run: func(ctx context.Context, a *app.Context[struct{}]) error {
			return web.Serve(listener) // nil once Stop began
		},
		Stop: func(ctx context.Context, a *app.Context[struct{}]) error {
			return web.Shutdown(ctx)
		},
	})
	return nil
}

// giveLink prints a new link to the page ("link"), or opens it in the
// default browser ("open"): with sign-in on, a launch link, through a page
// beside the socket that sends the browser on, so that it is never on a
// command line other users of the machine may read; with sign-in off, the
// page's plain address. "open" first starts the server when none answers,
// with the flags it was given, so that App Katalog's Run reaches the page
// whether it runs or not (goframework's app-plugin/client/ensure/webui,
// R408).
func giveLink(opening bool) func(*cliflags.Invocation) error {
	return func(invocation *cliflags.Invocation) error {
		given, err := settingsOf(invocation).withFile()
		if err != nil {
			return err
		}
		places, err := disk.UserPlaces("comms-chat-lan")
		if err != nil {
			return err
		}
		return give(opening, given, places)
	}
}

// give opens ("open") or prints the page's link for given.
func give(opening bool, given settings, places disk.Places) error {
	if opening {
		return page(given, places).Open(context.Background())
	}
	link, err := page(given, places).Link()
	if err != nil {
		return err
	}
	fmt.Println(link)
	return nil
}

// serverArgs are the flags "open" was given, for the server it starts:
// its command line without "open".
func serverArgs(args []string) []string {
	for i, arg := range args {
		if arg == "open" {
			return append(append([]string(nil), args[:i]...), args[i+1:]...)
		}
	}
	return args
}

// The tests' hooks: nil, ensure.Daemon and the user's browser.
var (
	startServing func(context.Context, ensure.Options) (ensure.Result, error)
	openBrowser  func(target string) error
)

// page is the web UI's page for given: its key and open page beside the
// socket (chat.RuntimeFile), its locks in places' runtime folder, the server's
// output in its logs folder.
func page(given settings, places disk.Places) webui.Page {
	return webui.Page{Name: Name, Title: "comms-chat-lan", Listen: given.Listen, SignIn: given.SignIn,
		Runtime: places.Runtime, Logs: places.Logs,
		Key: chat.RuntimeFile(given.Socket, KeyName), OpenPage: chat.RuntimeFile(given.Socket, Name+"-open.html"),
		Args: serverArgs(os.Args[1:]), Start: startServing, Browser: openBrowser}
}
