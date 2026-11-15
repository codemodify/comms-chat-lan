// Package chatwui is comms-chat-lan-client-wui's HTTP side: it serves the
// page (chatwui/frontend, built from chatwui/web) and passes the page's
// WebSocket on to comms-chat-lan-clientd's (one port for the browser to
// reach, clientd's own staying on the loopback interface), as
// office-calculator-wui's and comms-chat-team-wui's do.
//
// It answers only to its own names (Config.Listen's and Config.Hosts): a
// page of another site whose name was pointed at this machine (DNS
// rebinding) is refused, 421 (httpserver.Hosts); and it passes on only its
// own page's WebSocket: one opened by a page of any other origin is
// refused, 403 (httpserver.Origins, given httpserver.OriginsOf of the same
// names). The page's Origin goes on to clientd, which checks it again
// against the origins it was given (--wui); each browser's address goes in
// Forwarded (httpserver.Forward), which clientd takes from this machine
// alone.
//
// Sign-in (httpserver.Launch, goframework R112) is off by default (the
// owner, 2026-11-14; goframework R216): every request goes on, and any
// user account on the machine reaches the page; Hosts and Origins stay on,
// keeping out other sites' pages either way. With Config.SignIn every
// request needs a session: the person opens a link carrying a launch
// token (Link), good once, for ten minutes, which the browser exchanges
// for a session cookie (HttpOnly, SameSite=Strict, named after the port);
// it ends after Idle or Lifetime, and the page's WebSocket with it.
// POST /logout ends it too (kept, though the page has no Sign out since
// 2026-11-14, the owner). GET /sign-in tells the page which
// ({"on": bool}), so that it notices a session's end only with sign-in. The page's WebSocket goes on to clientd with
// the token clientd admits WebSocket clients by (Config.Token), never the
// session cookie, the browser's Authorization or a token subprotocol of its
// own: the page holds no token.
//
// It starts clientd when it is not running (Config.Ensure), and GET
// /daemon tells the page how that went (DaemonState).
package chatwui

import (
	"context"
	"fmt"
	"io/fs"
	"net"
	"net/http"
	"net/http/httputil"
	"net/url"
	"strings"

	"goframework.io/graphics-fonts"
	"goframework.io/graphics-fonts/goframeworkglyphs"
	"goframework.io/graphics-fonts/webfonts"
	httpserver "goframework.io/networking-http-server"
)

// Config is what the server needs.
type Config struct {
	// Daemon is clientd's WebSocket: "ws://127.0.0.1:47774/clients".
	Daemon string
	// Page is the page's files (frontend.Files).
	Page fs.FS
	// Log hears what goes wrong.
	Log func(format string, v ...any)
	// Listen is where the server is reached, "127.0.0.1:47775": on the
	// loopback interface, its names are localhost, 127.0.0.1 and [::1] at
	// that port (httpserver.LoopbackNames).
	Listen string
	// Hosts are more names it answers to ("chat.example.lan:47775"), for a
	// server reached through a proxy or by another name.
	Hosts []string
	// Key signs the launch links (32 bytes or more), so that another
	// program holding it (comms-chat-lan-client-wui link) makes them too;
	// empty: a key of the server's own.
	Key []byte
	// Token is the token clientd admits WebSocket clients by
	// (comms-chat-lan-clientd.token), read at each connection passed on;
	// nil: none presented.
	Token func() (string, error)
	// Ensure, when given, makes sure clientd runs, starting it when it
	// does not (chatclient.EnsureDaemon, goframework R115): when the
	// server is made, and again when the page asks after a failure. The
	// page asks GET /daemon whenever it cannot reach clientd, and shows
	// why.
	Ensure func(ctx context.Context, starting func()) error
	// SignIn turns the launch link's sign-in on: off by default, every
	// request goes on without a session (Hosts and Origins still checked).
	SignIn bool
}

// Server is the web UI's handler.
type Server struct {
	handler http.Handler
	launch  *httpserver.Launch
	daemon  *daemon
}

// ServeHTTP serves a request.
func (thisRef *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	thisRef.handler.ServeHTTP(w, r)
}

// Link returns the page's address base ("http://127.0.0.1:47775/") with a
// new launch token, good once, for ten minutes; base itself with sign-in
// off.
func (thisRef *Server) Link(base string) (string, error) { return thisRef.launch.Link(base) }

// CookiePrefix begins the session cookie's name; the port follows.
const CookiePrefix = "comms-chat-lan-client-wui-"

// New returns the server. A name in Hosts that is not a Host value
// (host[:port]) is an error, and so is a server with no names: one
// listening off the loopback interface with no Hosts.
func New(config Config) (server *Server, err error) {
	target, err := url.Parse(config.Daemon)
	if err != nil || (target.Scheme != "ws" && target.Scheme != "wss") {
		return nil, fmt.Errorf("clientd's address %q is not a ws:// or wss:// URL", config.Daemon)
	}
	if _, err := fs.Stat(config.Page, "index.html"); err != nil {
		return nil, err
	}
	page, err := httpserver.Page(config.Page, httpserver.PageSettings{}) // app.js keeps its name: none is hashed
	if err != nil {
		return nil, err
	}
	defer func() { // Hosts and OriginsOf panic on a name that is not a Host value
		if problem := recover(); problem != nil {
			server, err = nil, fmt.Errorf("the server's names (listen %q, hosts %q): %v", config.Listen, config.Hosts, problem)
		}
	}()
	names := append(httpserver.LoopbackNames(config.Listen), config.Hosts...)
	if len(names) == 0 { // Hosts would refuse every request
		return nil, fmt.Errorf("the server's address %q is not on the loopback interface: give the names it is reached by in --hosts", config.Listen)
	}
	if config.Token == nil {
		config.Token = func() (string, error) { return "", nil }
	}
	if config.Log == nil {
		config.Log = func(string, ...any) {}
	}
	// the cookie named after the port: cookies are not kept to a port, so
	// two of these (two users') on one machine keep apart
	_, port, _ := net.SplitHostPort(config.Listen)
	launch, err := httpserver.NewLaunch(httpserver.LaunchSettings{Off: !config.SignIn, Cookie: CookiePrefix + port, Key: config.Key})
	if err != nil {
		return nil, err
	}
	origins := httpserver.Origins(httpserver.OriginsOf(config.Listen, config.Hosts...)...)
	mux := httpserver.NewMux(httpserver.Hosts(names...), httpserver.SecurityHeaders(""), httpserver.Recover(nil), launch.Require)
	mux.Handle("GET /", page)
	// the page's typefaces, GoFramework UI and Code (goframework's
	// graphics-fonts/webfonts): each face's WOFF2 under /fonts/, and
	// /fonts/fonts.css, their @font-face rules, which the page links; and
	// GoFramework Glyphs, the suite's icons as a font, which the page's
	// icon buttons draw (graphics-fonts/goframeworkglyphs, about 14 kB)
	faces := append(webfonts.Default(), fonts.Face{
		Family: goframeworkglyphs.Family, Weight: 400,
		File: "GoFrameworkGlyphs.woff2", Data: goframeworkglyphs.WOFF2(),
	})
	mux.Handle("GET /fonts/", http.StripPrefix("/fonts/", webfonts.Handler(faces)))
	mux.Handle("GET /fonts/fonts.css", webfonts.Stylesheet("/fonts/", faces))
	mux.HandleFunc("GET /favicon.ico", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "image/svg+xml")
		w.Write([]byte(favicon))
	})
	mux.Handle("GET /clients", origins(proxy(target, config.Token, config.Log)))
	mux.HandleFunc("GET /sign-in", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("Cache-Control", "no-store")
		fmt.Fprintf(w, "{\"on\":%t}\n", !launch.Off())
	})
	mux.Handle("POST /logout", origins(launch.Logout()))
	state := &daemon{ensure: config.Ensure}
	mux.Handle("GET /daemon", state)
	if config.Ensure != nil {
		state.attempt()
	}
	return &Server{handler: mux, launch: launch, daemon: state}, nil
}

// proxy passes the page's WebSocket on to clientd with the page's Origin
// as the browser sent it, so that clientd's own check refuses what Origins
// let through by mistake (403, which comes back to the browser as it is);
// with the browser's address in Forwarded; and with clientd's token in
// Authorization, in place of anything the browser sent there or in a token
// subprotocol, the session cookie staying here.
func proxy(target *url.URL, token func() (string, error), log func(string, ...any)) http.Handler {
	upstream := *target
	upstream.Scheme = map[string]string{"ws": "http", "wss": "https"}[target.Scheme]
	forward := httpserver.Forward(httpserver.Proxies{})
	return &httputil.ReverseProxy{
		Rewrite: func(request *httputil.ProxyRequest) {
			request.Out.URL.Scheme, request.Out.URL.Host, request.Out.URL.Path = upstream.Scheme, upstream.Host, upstream.Path
			request.Out.URL.RawPath = ""
			request.Out.URL.RawQuery = ""
			request.Out.Host = upstream.Host
			forward(request.Out, request.In)
			request.Out.Header.Del("Cookie")
			request.Out.Header.Del("Authorization")
			withoutTokens(request.Out.Header)
			if token, err := token(); err != nil {
				log("clientd's token: %v", err)
			} else if token != "" {
				request.Out.Header.Set("Authorization", "Bearer "+token)
			}
		},
		FlushInterval: -1,
		ErrorHandler: func(w http.ResponseWriter, _ *http.Request, err error) {
			log("passing a page's connection on to comms-chat-lan-clientd: %v", err)
			http.Error(w, "comms-chat-lan-clientd cannot be reached", http.StatusBadGateway)
		},
	}
}

// tokenSubprotocol begins a token subprotocol (app-spec's
// websocket.TokenSubprotocol), named here so that the web UI does not link
// the protocol's WebSocket transport for one constant.
const tokenSubprotocol = "bearer."

// withoutTokens takes token subprotocols out of a handshake's
// Sec-WebSocket-Protocol: a page's own guess at clientd's token never
// reaches clientd.
func withoutTokens(header http.Header) {
	var kept []string
	for _, value := range header.Values("Sec-WebSocket-Protocol") {
		for _, item := range strings.Split(value, ",") {
			if item = strings.TrimSpace(item); item != "" && !strings.HasPrefix(item, tokenSubprotocol) {
				kept = append(kept, item)
			}
		}
	}
	header.Del("Sec-WebSocket-Protocol")
	if len(kept) > 0 {
		header.Set("Sec-WebSocket-Protocol", strings.Join(kept, ", "))
	}
}

// favicon is a speech bubble, in the GUI's icon colour.
const favicon = `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 32 32"><path d="M16 3C8.3 3 2 8.4 2 15c0 3.3 1.6 6.3 4.2 8.5L5 29l6.3-3.2c1.5.4 3 .6 4.7.6 7.7 0 14-5.4 14-12S23.7 3 16 3z" fill="#2f6fd0"/><circle cx="10" cy="15" r="2" fill="#fff"/><circle cx="16" cy="15" r="2" fill="#fff"/><circle cx="22" cy="15" r="2" fill="#fff"/></svg>`
