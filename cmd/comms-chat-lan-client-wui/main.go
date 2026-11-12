// Command comms-chat-lan-client-wui is comms-chat-lan's web UI: it serves
// the page, which shows the chat comms-chat-lan-clientd owns in a browser
// (the same one the desktop and terminal UIs show), on the loopback
// interface by default, and passes the page's connection on to clientd's
// WebSocket. It never touches the LAN itself, and holds no state.
//
//	comms-chat-lan-client-wui         # prints the page's link on a terminal; starts clientd when it is not running
//	comms-chat-lan-client-wui link    # a new link, while it runs
//	comms-chat-lan-client-wui open    # a new link, opened in the default browser
//
// The page is for the person given its link: a launch link, good once, for
// ten minutes, which the browser exchanges for a session
// (goframework.io/networking-http-server's Launch, goframework R112). The
// links are signed with the key in comms-chat-lan-client-wui.key beside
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
	"strings"
	"time"

	"github.com/codemodify/comms-chat-lan/chat"
	"github.com/codemodify/comms-chat-lan/chatapi"
	"github.com/codemodify/comms-chat-lan/chatclient"
	"github.com/codemodify/comms-chat-lan/chatwui"
	"github.com/codemodify/comms-chat-lan/chatwui/frontend"
	app "goframework.io/app-as-service"
	"goframework.io/app-spec/protocol/transport"
	"goframework.io/cliflags"
	logconfig "goframework.io/logging-config"
	httpserver "goframework.io/networking-http-server"
	open "goframework.io/system-open"
)

// Name names the program.
const Name = "comms-chat-lan-client-wui"

// KeyName is the file holding the key the launch links are signed with,
// beside clientd's socket (chat.RuntimeFile).
const KeyName = "comms-chat-lan-client-wui.key"

// Flags are the web UI's command line.
type Flags struct {
	Listen  string `flagName:"listen" flagDescription:"Where the page is served (default: 127.0.0.1:47775); give clientd the same with --wui"`
	Daemon  string `flagName:"daemon" flagDescription:"clientd's WebSocket (default: ws://127.0.0.1:47774/clients)"`
	Hosts   string `flagName:"hosts" flagDescription:"More names the page is reached by, comma-separated (chat.lan:47775); any other is refused; give clientd the same with --wui-hosts"`
	Socket  string `flagName:"socket" flagDescription:"clientd's socket, beside which its token and the links' key are (default: comms-chat-lan-clientd.sock in $XDG_RUNTIME_DIR)"`
	Token   string `flagName:"token" flagDescription:"The token clientd admits this server by, for a clientd whose token file is not beside the socket (default: that file's)"`
	Verbose bool   `flagName:"verbose" flagShortName:"v" flagDescription:"Log every problem passing a page's connection on"`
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
	hosts []string
}

func settingsOf(invocation *cliflags.Invocation) settings {
	flags, ok := invocation.Globals.(*Flags)
	if !ok || flags == nil {
		if flags, ok = invocation.Flags.(*Flags); !ok || flags == nil {
			flags = &Flags{}
		}
	}
	out := settings{Flags: *flags}
	if out.Listen == "" {
		out.Listen = chatapi.DefaultWUI
	}
	if out.Daemon == "" {
		out.Daemon = chatapi.DefaultWebSocket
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
	given := settingsOf(invocation)
	var (
		listener net.Listener
		web      *httpserver.Server
	)
	app.Run(app.App[struct{}]{
		Name:    Name,
		Version: chat.Version,
		Logging: logconfig.Config{Level: logconfig.Info},
		Start: func(ctx context.Context, a *app.Context[struct{}]) error {
			key, err := launchKey(given.Socket)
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
			if given.Daemon == chatapi.DefaultWebSocket {
				ensure = func(ctx context.Context, starting func()) error {
					err := chatclient.EnsureDaemon(ctx, given.Socket, starting)
					if err != nil {
						a.Log.Warningf("%v", err)
					}
					return err
				}
			}
			handler, err := chatwui.New(chatwui.Config{Daemon: given.Daemon, Page: frontend.Files, Log: logf,
				Listen: given.Listen, Hosts: given.hosts, Key: key, Token: given.token(), Ensure: ensure})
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
				link, err := handler.Link(pageAddress(listener.Addr().String()))
				if err != nil {
					return err
				}
				fmt.Printf("%s: open %s (good once, for ten minutes; %s link gives another)\n", Name, link, Name)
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

// launchKey is the key the links are signed with: the key file's, made
// when missing, only the user may read it.
func launchKey(socket string) ([]byte, error) {
	text, err := transport.TokenFile(chat.RuntimeFile(socket, KeyName))
	if err != nil {
		return nil, err
	}
	return []byte(text), nil
}

// giveLink prints a new launch link, or opens it in the default browser
// through a page beside the socket that sends the browser on, so that the
// link is never on a command line other users of the machine may read
// (xdg-open's, the browser's).
func giveLink(opening bool) func(*cliflags.Invocation) error {
	return func(invocation *cliflags.Invocation) error {
		given := settingsOf(invocation)
		key, err := launchKey(given.Socket)
		if err != nil {
			return err
		}
		link, err := httpserver.LaunchLink(key, pageAddress(given.Listen))
		if err != nil {
			return err
		}
		if !opening {
			fmt.Println(link)
			return nil
		}
		page, err := writeOpenPage(chat.RuntimeFile(given.Socket, Name+"-open.html"), link)
		if err != nil {
			return err
		}
		return open.File(page)
	}
}

// writeOpenPage writes page, only the user may read it, a page refreshing
// to link at once.
func writeOpenPage(page, link string) (string, error) {
	escaped := strings.NewReplacer("&", "&amp;", `"`, "&quot;", "<", "&lt;", ">", "&gt;").Replace(link)
	content := "<!doctype html><meta charset=utf-8><meta name=referrer content=no-referrer><meta http-equiv=refresh content=\"0;url=" + escaped + "\"><title>comms-chat-lan</title><a href=\"" + escaped + "\">comms-chat-lan</a>\n"
	os.Remove(page)
	file, err := os.OpenFile(page, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
	if err != nil {
		return "", err
	}
	if _, err := file.WriteString(content); err != nil {
		file.Close()
		return "", err
	}
	return page, file.Close()
}

// pageAddress is the page's address for a link, from where the server
// listens: an address of every interface (0.0.0.0, ::, none) is reached at
// 127.0.0.1.
func pageAddress(listen string) string {
	host, port, err := net.SplitHostPort(listen)
	if err != nil {
		return "http://" + listen + "/"
	}
	if ip := net.ParseIP(host); host == "" || ip != nil && ip.IsUnspecified() {
		host = "127.0.0.1"
	}
	return "http://" + net.JoinHostPort(host, port) + "/"
}
