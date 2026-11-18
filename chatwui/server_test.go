package chatwui

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"sync/atomic"
	"testing"
	"testing/fstest"
	"time"

	"github.com/codemodify/comms-chat-lan/chat"
	"github.com/codemodify/comms-chat-lan/chatapi"
	"github.com/codemodify/comms-chat-lan/chatclientd"
	"github.com/codemodify/comms-chat-lan/chatwui/frontend"
	"goframework.io/app-spec/protocol/transport"
	plugin "goframework.io/app-spec/protocol/transport/websocket"
	httpserver "goframework.io/networking-http-server"
)

var page = fstest.MapFS{"index.html": {Data: []byte("<!doctype html>")}, "app.js": {Data: []byte("export {}")}}

// signInTo follows a new launch link of web, reached at address, through
// its handler, and returns the session cookie.
func signInTo(t *testing.T, web *Server, address string) *http.Cookie {
	t.Helper()
	link, err := web.Link("http://" + address + "/")
	if err != nil {
		t.Fatal(err)
	}
	recorder := httptest.NewRecorder()
	web.ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, link, nil))
	for _, cookie := range recorder.Result().Cookies() {
		if strings.HasPrefix(cookie.Name, CookiePrefix) {
			return cookie
		}
	}
	t.Fatalf("signing in: %d, no session cookie", recorder.Code)
	return nil
}

// upgrade asks the server at address for its WebSocket at /clients as a
// browser would, with origin and the session cookie (nil none), a token
// subprotocol and an Authorization of its own guessing, and returns the
// status: 101 when it reached clientd and clientd took it.
func upgrade(t *testing.T, address, origin string, session *http.Cookie) int {
	t.Helper()
	request, err := http.NewRequest(http.MethodGet, "http://"+address+"/clients", nil)
	if err != nil {
		t.Fatal(err)
	}
	request.Header.Set("Connection", "Upgrade")
	request.Header.Set("Upgrade", "websocket")
	request.Header.Set("Sec-WebSocket-Version", "13")
	request.Header.Set("Sec-WebSocket-Key", "dGhlIHNhbXBsZSBub25jZQ==")
	request.Header.Set("Sec-WebSocket-Protocol", plugin.Subprotocol+", "+plugin.TokenSubprotocol("the-pages-guess"))
	request.Header.Set("Origin", origin)
	request.Header.Set("Authorization", "Bearer the-browsers-guess")
	if session != nil {
		request.AddCookie(session)
	}
	response, err := http.DefaultClient.Do(request)
	if err != nil {
		t.Fatal(err)
	}
	response.Body.Close()
	return response.StatusCode
}

// Every path needs a session: without one, 401, and clientd hears
// nothing. A launch link is good once, for a cookie named after the port,
// HttpOnly and SameSite=Strict. The page's WebSocket goes on to clientd
// with clientd's token (Config.Token) in place of any the browser sent,
// without the session cookie or a token subprotocol; clientd here admits
// that token alone. POST /logout ends the session, and another site's page
// cannot.
func TestTheSession(t *testing.T) {
	server := httptest.NewUnstartedServer(nil)
	address := server.Listener.Addr().String()
	_, port, _ := net.SplitHostPort(address)
	var reached atomic.Int32
	seen := make(chan http.Header, 4)
	accept := plugin.Handler([]string{"http://" + address},
		func(_ *http.Request, token, _ string) bool { return token == "the-daemons-token" },
		func(connection net.Conn, _ *http.Request) { connection.Close() })
	daemon := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		reached.Add(1)
		seen <- r.Header.Clone()
		accept.ServeHTTP(w, r)
	}))
	defer daemon.Close()
	web, err := New(Config{
		SignIn: true,
		Daemon: "ws://" + daemon.Listener.Addr().String() + "/clients",
		Page:   page,
		Listen: address,
		Key:    []byte("0123456789abcdef0123456789abcdef"),
		Token:  func() (string, error) { return "the-daemons-token", nil },
	})
	if err != nil {
		t.Fatal(err)
	}
	server.Config.Handler = web
	server.Start()
	defer server.Close()

	for _, path := range []string{"/", "/app.js", "/favicon.ico", "/nothing"} {
		response, err := http.Get("http://" + address + path)
		if err != nil {
			t.Fatal(err)
		}
		body, _ := io.ReadAll(response.Body)
		response.Body.Close()
		if response.StatusCode != http.StatusUnauthorized || strings.Contains(string(body), "doctype") || strings.Contains(string(body), "export") {
			t.Errorf("%s without a session: %d", path, response.StatusCode)
		}
	}
	if got := upgrade(t, address, "http://"+address, nil); got != http.StatusUnauthorized || reached.Load() != 0 {
		t.Errorf("the WebSocket without a session: %d, clientd reached %d times", got, reached.Load())
	}

	link, err := web.Link("http://" + address + "/")
	if err != nil {
		t.Fatal(err)
	}
	response, err := http.Get(link)
	if err != nil {
		t.Fatal(err)
	}
	response.Body.Close()
	var session *http.Cookie
	for _, cookie := range response.Cookies() {
		session = cookie
	}
	if response.StatusCode != http.StatusOK || session == nil || session.Name != CookiePrefix+port || !session.HttpOnly || session.SameSite != http.SameSiteStrictMode {
		t.Fatalf("the link: %d %+v", response.StatusCode, session)
	}
	if again, err := http.Get(link); err != nil || again.StatusCode != http.StatusUnauthorized {
		t.Errorf("the link again: %v %v", again.StatusCode, err)
	}
	other, _ := New(Config{SignIn: true, Daemon: "ws://127.0.0.1:1/clients", Page: page, Listen: address})
	if foreign, _ := other.Link("http://" + address + "/"); foreign != "" {
		if response, err := http.Get(foreign); err != nil || response.StatusCode != http.StatusUnauthorized {
			t.Errorf("a link signed with another key: %v %v", response.StatusCode, err)
		}
	}
	request, _ := http.NewRequest(http.MethodGet, "http://"+address+"/", nil)
	request.AddCookie(session)
	if response, err := http.DefaultClient.Do(request); err != nil || response.StatusCode != http.StatusOK ||
		!strings.Contains(response.Header.Get("Content-Security-Policy"), "script-src") && !strings.Contains(response.Header.Get("Content-Security-Policy"), "default-src 'self'") ||
		response.Header.Get("X-Content-Type-Options") != "nosniff" {
		t.Errorf("the page with the session: %v %v %v", response.StatusCode, response.Header, err)
	}
	request, _ = http.NewRequest(http.MethodGet, "http://"+address+"/", nil)
	request.Host = "evil.example:" + port
	request.AddCookie(session)
	if response, err := http.DefaultClient.Do(request); err != nil || response.StatusCode != http.StatusMisdirectedRequest {
		t.Errorf("another name (DNS rebinding): %v %v", response.StatusCode, err)
	}

	if got := upgrade(t, address, "http://evil.example", session); got != http.StatusForbidden || reached.Load() != 0 {
		t.Errorf("another site's page with the session: %d, clientd reached %d times", got, reached.Load())
	}
	if got := upgrade(t, address, "http://"+address, session); got != http.StatusSwitchingProtocols {
		t.Fatalf("the WebSocket with the session: %d", got)
	}
	header := <-seen
	if header.Get("Authorization") != "Bearer the-daemons-token" || header.Get("Cookie") != "" || strings.Contains(header.Get("Sec-WebSocket-Protocol"), "bearer.") {
		t.Errorf("clientd saw Authorization %q, Cookie %q, Sec-WebSocket-Protocol %q", header.Get("Authorization"), header.Get("Cookie"), header.Get("Sec-WebSocket-Protocol"))
	}

	noFollow := &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	logout := func(origin string) int {
		request, _ := http.NewRequest(http.MethodPost, "http://"+address+"/logout", nil)
		request.Header.Set("Origin", origin)
		request.AddCookie(session)
		response, err := noFollow.Do(request)
		if err != nil {
			t.Fatal(err)
		}
		response.Body.Close()
		return response.StatusCode
	}
	if got := logout("http://evil.example"); got != http.StatusForbidden {
		t.Errorf("another site's logout: %d", got)
	}
	if got := upgrade(t, address, "http://"+address, session); got != http.StatusSwitchingProtocols {
		t.Errorf("the WebSocket after another site's logout: %d", got)
	}
	if got := logout("http://" + address); got != http.StatusSeeOther {
		t.Errorf("logout: %d", got)
	}
	if got := upgrade(t, address, "http://"+address, session); got != http.StatusUnauthorized {
		t.Errorf("the WebSocket after logout: %d", got)
	}
}

// The real thing behind it: comms-chat-lan-clientd's own listener, its
// token in the token file beside its socket and the page's origin its
// only one. With the file's token the page's WebSocket goes through; with
// none or a wrong one, clientd refuses it, whatever the browser presented.
func TestClientdWantsItsToken(t *testing.T) {
	server := httptest.NewUnstartedServer(nil)
	address := server.Listener.Addr().String()
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	store, err := chat.NewStore("")
	if err != nil && store == nil {
		t.Fatal(err)
	}
	socket := filepath.Join(t.TempDir(), "clientd.sock")
	listener, err := chatclientd.Listen(ctx, socket, chatclientd.New(store), chatclientd.ListenOptions{
		WebSocket: "ws://127.0.0.1:0/clients", Origins: httpserver.OriginsOf(address),
	})
	if err != nil {
		t.Fatal(err)
	}
	defer listener.Close()
	daemon := "ws://" + listener.Addresses()[1] + "/clients"
	file := chat.RuntimeFile(socket, chatapi.TokenName)
	for name, c := range map[string]struct {
		token func() (string, error)
		want  int
	}{
		"the file's token": {func() (string, error) { return transport.TokenFile(file) }, http.StatusSwitchingProtocols},
		"no token":         {nil, http.StatusUnauthorized},
		"a wrong token":    {func() (string, error) { return "guessed-guessed-guessed-guessed-guessed", nil }, http.StatusUnauthorized},
	} {
		web, err := New(Config{SignIn: true, Daemon: daemon, Page: frontend.Files, Listen: address, Token: c.token})
		if err != nil {
			t.Fatal(err)
		}
		server.Config.Handler = web
		if server.URL == "" {
			server.Start()
			defer server.Close()
		}
		if got := upgrade(t, address, "http://"+address, signInTo(t, web, address)); got != c.want {
			t.Errorf("%s: %d, want %d", name, got, c.want)
		}
	}
}

// The page embedded is the one built from web/: its script is its own
// file, never inline, which the page's policy would refuse.
func TestThePageIsBuilt(t *testing.T) {
	index, err := frontend.Files.ReadFile("index.html")
	if err != nil {
		t.Fatal(err)
	}
	script, err := frontend.Files.ReadFile("app.js")
	if err != nil || len(script) < 1000 {
		t.Fatalf("app.js: %d bytes, %v", len(script), err)
	}
	text := string(index)
	if !strings.Contains(text, `<script type="module" src="app.js"></script>`) || strings.Count(text, "<script") != 1 {
		t.Error("index.html does not load app.js alone")
	}
	for _, needed := range []string{`role="listbox"`, `role="log"`, `aria-live`, `<dialog`, `lang="en"`} {
		if !strings.Contains(text, needed) {
			t.Errorf("index.html lacks %s", needed)
		}
	}
	for _, needed := range []string{"chatapi.Chat", "/clients", "chat.message"} {
		if !strings.Contains(string(script), needed) {
			t.Errorf("app.js lacks %q", needed)
		}
	}
	// Ctrl+P is no key of the page's (the 2026-11-13 round): Preferences…
	// is its button, and neither the keys list, the button's title nor
	// the key handler names it.
	if strings.Contains(text, "Ctrl+P") || strings.Contains(string(script), "Ctrl+P") || strings.Contains(string(script), `case"p":case"P"`) {
		t.Error("the page still has Ctrl+P")
	}
	// No menus (the owner, 2026-11-14): no action bar, no Help dialog, no
	// status bar; Settings is one dialog, opened by the one button at the
	// right end of the bar on top, a gear of GoFramework Glyphs.
	for _, gone := range []string{`<nav`, `class="actions"`, `<footer`, `class="status"`, `id="dlg-help"`, `id="dlg-prefs"`,
		`id="dlg-files"`, `id="act-prefs"`, `id="act-help"`, `id="act-files"`, `id="act-file"`, `id="act-read"`, `id="presence"`,
		// the Files tab (the window has none) and System, the theme the
		// window has not got (the owner, 2026-11-18)
		`id="pane-files"`, `id="tab-files"`, `id="theme-system"`, `prefers-color-scheme`} {
		if strings.Contains(text, gone) {
			t.Errorf("index.html still has %s", gone)
		}
	}
	bar := text[strings.Index(text, `<header class="bar">`):]
	bar = bar[:strings.Index(bar, "</header>")]
	settings := `<button type="button" class="quiet icon-btn" id="act-settings"`
	if i := strings.Index(bar, settings); i < 0 || strings.Contains(bar[i+len(settings):], "<button") ||
		strings.TrimSpace(bar[strings.LastIndex(bar, "</button>")+len("</button>"):]) != "" {
		t.Errorf("the bar on top does not end with the Settings button:\n%s", bar)
	}
	for _, needed := range []string{`id="dlg-settings"`, `role="tablist"`, `id="pane-you"`, `id="pane-notify"`, `id="pane-look"`,
		`id="pane-keys"`, `id="pane-about"`, `id="pf-random"`,
		`aria-label="Settings"`, `&#xF0013;</span>`, `id="problem" hidden`} {
		if !strings.Contains(text, needed) {
			t.Errorf("index.html lacks %s", needed)
		}
	}
	// every button that is an icon alone has a name a reader says
	for _, line := range strings.Split(text, "\n") {
		if strings.Contains(line, "icon-btn") && strings.Contains(line, "<button") && !strings.Contains(line, "aria-label=") {
			t.Errorf("an icon button with no aria-label: %s", strings.TrimSpace(line))
		}
	}
	// the page's own theme, kept in this browser; the random names from
	// chat/nickname.go's words; the joined line's address
	for _, needed := range []string{`"comms-chat-lan-client-wui.theme"`, `data-theme`, `"wobbly"`, `"otter"`, `serverAddr`, `"@"+`} {
		if !strings.Contains(string(script)+text, needed) {
			t.Errorf("the page lacks %s", needed)
		}
	}
	// Round 3 (the owner, 2026-11-14): no presence anywhere on the page;
	// Settings' first page is "Me"; Attach is disabled, saying why, while
	// nobody else is connected; the bar on top carries the joined line
	// alone, no counts.
	for _, gone := range []string{"presence", "Presence", "SetPresence", `id="pf-presence"`, `id="my-where"`, "here of", "nobody else here yet", ">You<"} {
		if strings.Contains(string(script)+text, gone) {
			t.Errorf("the page still has %q", gone)
		}
	}
	if !strings.Contains(text, `aria-selected="true">Me</button>`) {
		t.Error("Settings' first tab is not Me")
	}
	if !strings.Contains(string(script), "Nobody else is connected to the server, so there is no one to send a file to") ||
		!strings.Contains(string(script), "aria-description") {
		t.Error("Attach is not disabled, with its reason, while nobody else is connected")
	}
	if strings.Contains(bar, "here") || strings.Contains(bar, "known") {
		t.Errorf("the bar on top counts people:\n%s", bar)
	}
	// Settings › Notifications: the button "Let this browser show
	// notifications" alone, no note on the browser's permission (the
	// owner, 2026-11-18)
	if !strings.Contains(text, `<button type="button" id="pf-browser" hidden>Let this browser show notifications</button>`) {
		t.Error("Notifications lacks Let this browser show notifications")
	}
	for _, gone := range []string{"pf-browser-note", "This browser asks before it shows them", "This browser shows them while",
		"This browser was told not to show them", "This browser shows no notifications"} {
		if strings.Contains(string(script)+text, gone) {
			t.Errorf("the page still has the browser's permission note (%q)", gone)
		}
	}
}

// The page has no Sign out (the owner, 2026-11-14: in either mode; a
// session ends by idle and lifetime), and the notice it shows once its
// session is over says how to get a new one, in place of "connecting…".
func TestThePageHasNoSignOut(t *testing.T) {
	index, _ := frontend.Files.ReadFile("index.html")
	script, _ := frontend.Files.ReadFile("app.js")
	text := string(index)
	for _, needed := range []string{
		`<section id="session-ended" role="alert" aria-labelledby="ended-title" hidden>`,
		`<h1 id="ended-title">Session ended</h1>`,
		"<p>This page's session has ended. To open a new one, run <code>comms-chat-lan-client-wui open</code> in a terminal.</p>",
	} {
		if !strings.Contains(text, needed) {
			t.Errorf("index.html lacks %s", needed)
		}
	}
	for _, gone := range []string{`id="sign-out"`, ">Sign out<", `action="/logout"`} {
		if strings.Contains(text, gone) {
			t.Errorf("index.html still has %s", gone)
		}
	}
	for _, gone := range []string{`"/logout"`, `"sign-out"`} {
		if strings.Contains(string(script), gone) {
			t.Errorf("app.js still has %s", gone)
		}
	}
	for _, needed := range []string{`"session-ended"`, `"opaqueredirect"`, `"/sign-in"`, `.on===!0`} {
		if !strings.Contains(string(script), needed) {
			t.Errorf("app.js lacks %s", needed)
		}
	}
	// with sign-in off (the default) nothing ends the page: endSession does
	// nothing unless sign-in is on
	if !endsOnlySignedIn.MatchString(string(script)) {
		t.Errorf("app.js's endSession is not held back with sign-in off")
	}
}

// endsOnlySignedIn is endSession's start in the minified app.js: nothing
// done when the page has ended already or sign-in is off.
// The minifier's names may hold a "$".
var endsOnlySignedIn = regexp.MustCompile(`function [\w$]+\(\)\{if\(!\([\w$]+\|\|![\w$]+\)\)\{[\w$]+=!0,`)

// A session's end closes the page's WebSocket at once (the session's
// requests end with it), which is how the page hears of it: its
// connection drops, it asks for the page, and the 401 tells it the
// session is over. POST /logout (kept on the server, though the page no
// longer links it) ends one here.
func TestASessionsEndClosesThePagesConnection(t *testing.T) {
	server := httptest.NewUnstartedServer(nil)
	address := server.Listener.Addr().String()
	held := make(chan struct{}, 1)
	accept := plugin.Handler([]string{"http://" + address},
		func(*http.Request, string, string) bool { return true },
		func(connection net.Conn, _ *http.Request) {
			held <- struct{}{}
			io.Copy(io.Discard, connection) // held open until the proxy lets go
			connection.Close()
		})
	daemon := httptest.NewServer(accept)
	defer daemon.Close()
	web, err := New(Config{
		SignIn: true,
		Daemon: "ws://" + daemon.Listener.Addr().String() + "/clients",
		Page:   page,
		Listen: address,
		Key:    []byte("0123456789abcdef0123456789abcdef"),
	})
	if err != nil {
		t.Fatal(err)
	}
	server.Config.Handler = web
	server.Start()
	defer server.Close()
	session := signInTo(t, web, address)

	connection, err := net.Dial("tcp", address)
	if err != nil {
		t.Fatal(err)
	}
	defer connection.Close()
	handshake := "GET /clients HTTP/1.1\r\nHost: " + address + "\r\nConnection: Upgrade\r\nUpgrade: websocket\r\n" +
		"Sec-WebSocket-Version: 13\r\nSec-WebSocket-Key: dGhlIHNhbXBsZSBub25jZQ==\r\nSec-WebSocket-Protocol: " + plugin.Subprotocol + "\r\n" +
		"Origin: http://" + address + "\r\nCookie: " + session.Name + "=" + session.Value + "\r\n\r\n"
	if _, err := io.WriteString(connection, handshake); err != nil {
		t.Fatal(err)
	}
	reader := bufio.NewReader(connection)
	response, err := http.ReadResponse(reader, nil)
	if err != nil || response.StatusCode != http.StatusSwitchingProtocols {
		t.Fatalf("the WebSocket: %v %v", response, err)
	}
	select {
	case <-held:
	case <-time.After(5 * time.Second):
		t.Fatal("clientd never got the connection")
	}

	request, _ := http.NewRequest(http.MethodPost, "http://"+address+"/logout", nil)
	request.Header.Set("Origin", "http://"+address)
	request.AddCookie(session)
	noFollow := &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	answer, err := noFollow.Do(request)
	if err != nil {
		t.Fatal(err)
	}
	answer.Body.Close()
	if answer.StatusCode != http.StatusSeeOther {
		t.Fatalf("logout: %d", answer.StatusCode)
	}
	connection.SetReadDeadline(time.Now().Add(5 * time.Second))
	if _, err := reader.ReadByte(); err == nil || errors.Is(err, os.ErrDeadlineExceeded) {
		t.Errorf("the page's WebSocket after logout: %v (still open)", err)
	}
	probe, _ := http.NewRequest(http.MethodGet, "http://"+address+"/", nil)
	probe.AddCookie(session)
	if response, err := noFollow.Do(probe); err != nil || response.StatusCode != http.StatusUnauthorized {
		t.Errorf("the page's probe after logout: %v %v", response.StatusCode, err)
	}
}

// With no token for clientd (none in Config.Token), what the browser
// presented itself never goes on in its place: its Authorization stays
// here.
func TestTheBrowsersAuthorizationStaysHere(t *testing.T) {
	server := httptest.NewUnstartedServer(nil)
	address := server.Listener.Addr().String()
	seen := make(chan string, 1)
	daemon := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		seen <- r.Header.Get("Authorization")
		http.Error(w, "no", http.StatusUnauthorized)
	}))
	defer daemon.Close()
	web, err := New(Config{SignIn: true, Daemon: "ws://" + daemon.Listener.Addr().String() + "/clients", Page: page, Listen: address})
	if err != nil {
		t.Fatal(err)
	}
	server.Config.Handler = web
	server.Start()
	defer server.Close()
	upgrade(t, address, "http://"+address, signInTo(t, web, address))
	if got := <-seen; got != "" {
		t.Errorf("clientd saw Authorization %q", got)
	}
}

// The page's generated stub, through goframework's TypeScript client, in
// Node (testdata/stub.ts), against a real clientd's WebSocket with the
// token file's token: every call the page makes answers. Skipped where
// Node (22 or later: it runs TypeScript) is not installed.
func TestThePagesStubAgainstClientd(t *testing.T) {
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("no node on PATH")
	}
	client, err := filepath.Abs("../../../../goframework.io/app-client-typescript/src/index.ts")
	if err == nil {
		_, err = os.Stat(client)
	}
	if err != nil {
		t.Skipf("no app-client-typescript beside the app: %v", err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	store, err := chat.NewStore("")
	if err != nil && store == nil {
		t.Fatal(err)
	}
	socket := filepath.Join(t.TempDir(), "clientd.sock")
	listener, err := chatclientd.Listen(ctx, socket, chatclientd.New(store), chatclientd.ListenOptions{WebSocket: "ws://127.0.0.1:0/clients"})
	if err != nil {
		t.Fatal(err)
	}
	defer listener.Close()
	served := make(chan error, 1)
	go func() { served <- listener.Serve(ctx) }()
	defer func() { cancel(); <-served }()
	token, err := transport.TokenFile(chat.RuntimeFile(socket, chatapi.TokenName))
	if err != nil {
		t.Fatal(err)
	}
	run := exec.CommandContext(ctx, node, "--no-warnings", "testdata/stub.ts")
	run.Env = append(os.Environ(), "CHAT_URL=ws://"+listener.Addresses()[1]+"/clients", "CHAT_TOKEN="+token, "CHAT_CLIENT="+client)
	out, err := run.CombinedOutput()
	if err != nil || !strings.HasSuffix(strings.TrimSpace(string(out)), "ok") {
		if strings.Contains(string(out), "ERR_UNKNOWN_FILE_EXTENSION") {
			t.Skipf("this node runs no TypeScript: %s", out)
		}
		t.Fatalf("%v\n%s", err, out)
	}
}

// GET /daemon (goframework R115): how starting clientd went, the reason
// in its own words when it could not be, a session needed; asked after a
// failure, the server tries again (retryAfter apart); without Ensure, not
// this server's to start. Ensure stands in for chatclient.EnsureDaemon:
// nothing is started.
func TestThePageHearsWhyClientdIsNotThere(t *testing.T) {
	address := "127.0.0.1:47775"
	var tries atomic.Int32
	failing := errors.New("comms-chat-lan-clientd not found next to this program or on PATH")
	web, err := New(Config{SignIn: true, Daemon: "ws://127.0.0.1:1/clients", Page: page, Listen: address,
		Ensure: func(_ context.Context, starting func()) error {
			starting()
			if tries.Add(1) == 1 {
				return failing
			}
			return nil
		}})
	if err != nil {
		t.Fatal(err)
	}
	session := signInTo(t, web, address)
	ask := func(session *http.Cookie) (int, DaemonState) {
		request := httptest.NewRequest(http.MethodGet, "http://"+address+"/daemon", nil)
		if session != nil {
			request.AddCookie(session)
		}
		recorder := httptest.NewRecorder()
		web.ServeHTTP(recorder, request)
		var state DaemonState
		if recorder.Code == http.StatusOK {
			if err := json.Unmarshal(recorder.Body.Bytes(), &state); err != nil {
				t.Fatal(err)
			}
		}
		return recorder.Code, state
	}
	if code, _ := ask(nil); code != http.StatusUnauthorized {
		t.Fatalf("without a session: %d", code)
	}
	var state DaemonState
	for deadline := time.Now().Add(5 * time.Second); state.State != "failed"; time.Sleep(10 * time.Millisecond) {
		if time.Now().After(deadline) {
			t.Fatalf("never failed: %+v", state)
		}
		_, state = ask(session)
	}
	if state.Error != failing.Error() {
		t.Fatalf("%+v", state)
	}
	web.daemon.mu.Lock()
	web.daemon.tried = time.Now().Add(-retryAfter) // as if the page asked a while later
	web.daemon.mu.Unlock()
	for deadline := time.Now().Add(5 * time.Second); state.State != "running"; time.Sleep(10 * time.Millisecond) {
		if time.Now().After(deadline) {
			t.Fatalf("never tried again: %+v", state)
		}
		_, state = ask(session)
	}
	if tries.Load() != 2 {
		t.Fatalf("tried %d times", tries.Load())
	}

	none, err := New(Config{SignIn: true, Daemon: "ws://127.0.0.1:1/clients", Page: page, Listen: address})
	if err != nil {
		t.Fatal(err)
	}
	web = none
	if _, state := ask(signInTo(t, none, address)); state.State != "" {
		t.Fatalf("without Ensure: %+v", state)
	}
}

// The page shows the keys: a warning strip (an alert) when clientd refused
// the server for its key, a dialog with both keys whose Accept calls
// AcceptServerKey with the key it showed, Me's Compare keys beside the
// server's state, and no claim that nothing is encrypted. Security is gone
// (the owner, 2026-11-16).
func TestThePageShowsTheKeys(t *testing.T) {
	index, _ := frontend.Files.ReadFile("index.html")
	script, _ := frontend.Files.ReadFile("app.js")
	text, code := string(index), string(script)
	for _, needed := range []string{`id="keychange" role="alert" hidden`, `id="keychange-compare"`, `id="dlg-key"`,
		`id="key-accept"`, `id="key-later"`, `id="pf-server-compare"`} {
		if !strings.Contains(text, needed) {
			t.Errorf("index.html lacks %s", needed)
		}
	}
	for _, needed := range []string{".AcceptServerKey", "keyChange", "serverKey", "fingerprint",
		"Warning: the server's key changed.", "Warning: another server answered in place of yours."} {
		if !strings.Contains(code, needed) {
			t.Errorf("app.js lacks %q", needed)
		}
	}
	if strings.Contains(code, "not encrypted") || strings.Contains(code, "does not encrypt") {
		t.Error("the page still says nothing is encrypted")
	}
	if strings.Contains(text, "pane-security") || strings.Contains(code, "TLS 1.3") {
		t.Error("Settings still has a Security page")
	}
}

// Settings › Me has the server, typed (TCP only, no discovery: the owner,
// 2026-11-16), Connect and what came of it; About has the five things
// and nothing else.
func TestThePageSetsTheServerAndAboutHasFive(t *testing.T) {
	index, _ := frontend.Files.ReadFile("index.html")
	script, _ := frontend.Files.ReadFile("app.js")
	text, code := string(index), string(script)
	for _, needed := range []string{`id="pf-server"`, `id="pf-connect"`, `id="pf-server-state" role="status"`, `id="about-list"`} {
		if !strings.Contains(text, needed) {
			t.Errorf("index.html lacks %s", needed)
		}
	}
	if strings.Index(text, `id="pf-server"`) > strings.Index(text, `id="pf-nick"`) {
		t.Error("the server is not Me's first field")
	}
	for _, needed := range []string{".SetServer", "Storage", "Server's id", "Your id", "Your key", "Server's key", "No server set"} {
		if !strings.Contains(code, needed) {
			t.Errorf("app.js lacks %q", needed)
		}
	}
	for _, gone := range []string{"discovery", "UIs open", "daemon      "} {
		if strings.Contains(code, gone) {
			t.Errorf("app.js still has %q", gone)
		}
	}
}

// The page is light by default (the owner's light default for every app,
// 2026-11-15): <html> starts light, and the bundle reads light where this
// browser keeps nothing; Dark is kept when chosen, and nothing else is
// offered (the owner, 2026-11-18).
func TestThePageIsLightByDefault(t *testing.T) {
	index, err := frontend.Files.ReadFile("index.html")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(index), `<html lang="en" data-theme="light">`) {
		t.Error("<html> does not start light")
	}
	script, err := frontend.Files.ReadFile("app.js")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(script), `==="dark"?`) || !strings.Contains(string(script), `:"light"`) || strings.Contains(string(script), `"system"||`) {
		t.Error("the bundle's theme does not default to light, or offers System")
	}
	// the page's keys are the window's (the owner, 2026-11-18): none of its
	// own (Alt+N, Alt+B, Alt+L, Alt+T, F1, ?)
	for _, gone := range []string{`case"KeyN"`, `case"KeyB"`, `case"KeyL"`, `case"KeyT"`, `case"F1"`, `case"?"`, "Alt+N", "Alt+B", "Alt+L", "Alt+T", "F1 or ?"} {
		if strings.Contains(string(script)+string(index), gone) {
			t.Errorf("the page still has %s", gone)
		}
	}
}

// Ctrl+, opens Settings (the owner, 2026-11-15): the bundle's key handler
// has it, the keys list says it, the gear's title and aria-keyshortcuts too.
func TestCtrlCommaOpensSettings(t *testing.T) {
	index, _ := frontend.Files.ReadFile("index.html")
	script, _ := frontend.Files.ReadFile("app.js")
	if !strings.Contains(string(index), `title="Settings (Ctrl+,)`) || !strings.Contains(string(index), `aria-keyshortcuts="Control+Comma"`) {
		t.Error("the gear does not name Ctrl+,")
	}
	for _, needed := range []string{`case",":`, "Ctrl+,        Settings"} {
		if !strings.Contains(string(script), needed) {
			t.Errorf("app.js lacks %q", needed)
		}
	}
}

// Round 4 (the owner, 2026-11-15): no header over the conversation (its
// controls are its row's: Leave and Delete for a channel, none Delete on
// #default, Block for a peer; a channel's member count); "channel" where
// the page said "room"; the join dialog is its title, its field and its
// buttons; deleting asks first; who is typing is a line over the box.
func TestThePageHasNoHeaderAndRowButtons(t *testing.T) {
	index, err := frontend.Files.ReadFile("index.html")
	if err != nil {
		t.Fatal(err)
	}
	script, err := frontend.Files.ReadFile("app.js")
	if err != nil {
		t.Fatal(err)
	}
	text, code := string(index), string(script)
	for _, gone := range []string{`id="title"`, `id="subtitle"`, `class="title-row"`, `id="room-count"`, `id="act-leave"`, `id="act-block"`,
		`role="toolbar"`, `<h1 id="title"`} {
		if strings.Contains(text, gone) {
			t.Errorf("index.html still has %s", gone)
		}
	}
	conv := text[strings.Index(text, `<section class="conv"`):]
	conv = conv[:strings.Index(conv, "</section>")]
	if strings.Contains(conv, "<header") || strings.Contains(conv, "<h1") {
		t.Errorf("the conversation still has a header:\n%s", conv)
	}
	if !strings.Contains(conv, `<p id="typing-line" aria-live="polite" hidden></p>`) {
		t.Error("no typing line over the message box")
	}
	// the words a person sees say "channel", never "room"
	visible := regexp.MustCompile(`(?i)>[^<]*\broom|title="[^"]*\broom|aria-label="[^"]*\broom|placeholder="[^"]*\broom`)
	if found := visible.FindAllString(text, -1); len(found) > 0 {
		t.Errorf("index.html shows \"room\": %q", found)
	}
	for _, said := range []string{"join a room", "this room", "a room", `"Rooms",""`, "room message", "The room was"} {
		if strings.Contains(code, said) {
			t.Errorf("app.js still says %q", said)
		}
	}
	join := text[strings.Index(text, `<dialog id="dlg-join"`):]
	join = join[:strings.Index(join, "</dialog>")]
	if !strings.Contains(join, `<h2 id="join-title">Channel Name</h2>`) || strings.Contains(join, `class="lead"`) || strings.Contains(join, "placeholder") {
		t.Errorf("the join dialog is not its title, its field and its buttons:\n%s", join)
	}
	for _, needed := range []string{`id="dlg-delete"`, `id="delete-confirm"`, `id="delete-cancel"`, "Everyone in it moves to #default."} {
		if !strings.Contains(text, needed) {
			t.Errorf("index.html lacks %s", needed)
		}
	}
	for _, needed := range []string{`"row-leave"`, `"row-delete"`, `"row-block"`, `"row-actions"`, `"count"`, ".DeleteRoom(", `"typing-line"`,
		"Delete #", "Leave #"} {
		if !strings.Contains(code, needed) {
			t.Errorf("app.js lacks %s", needed)
		}
	}
	// no Delete on #default
	if !regexp.MustCompile(`!=="default"&&\w+\("row-delete"`).MatchString(code) {
		t.Error("#default's row offers Delete")
	}
	if !strings.Contains(text, `.convlist li:hover .row-actions, .convlist li[aria-selected=true] .row-actions`) {
		t.Error("the row's buttons are not shown on hover and on the selected row")
	}
}

// Channels over Users, two lists of their own, and the left pane's toggle
// (the owner, 2026-11-15, mirroring the window); no Who is here any more.
func TestThePageHasChannelsAndUsersAndAPaneToggle(t *testing.T) {
	index, _ := frontend.Files.ReadFile("index.html")
	script, _ := frontend.Files.ReadFile("app.js")
	text, code := string(index), string(script)
	for _, needed := range []string{`id="channels" class="convlist" role="listbox" aria-label="Channels"`,
		`id="users" class="convlist" role="listbox" aria-label="Users"`, `id="act-pane"`, `aria-pressed="true"`, `<rect class="col"`, `#messages li.mine {`,
		`<h2 id="channels-title">Channels</h2>`, `<h2 id="users-title">Users</h2>`, `body.pane-hidden .side { display: none; }`} {
		if !strings.Contains(text, needed) {
			t.Errorf("index.html lacks %s", needed)
		}
	}
	if strings.Index(text, `id="channels"`) > strings.Index(text, `id="users"`) {
		t.Error("Users above Channels")
	}
	// at the top bar's right, just before Settings (the owner, 2026-11-16)
	if pane, settings := strings.Index(text, `id="act-pane"`), strings.Index(text, `id="act-settings"`); pane < strings.Index(text, `id="me"`) || pane > settings {
		t.Error("the pane's toggle is not just before Settings")
	}
	// a user's status dots, colours for light and dark
	if !strings.Contains(text, `.dot.here { background: var(--here); }`) || strings.Count(text, "--here:") != 2 || !strings.Contains(code, `"dot "+`) {
		t.Error("no status dots, or no --here for every theme")
	}
	for _, gone := range []string{`id="convs"`, `id="act-who"`, `id="dlg-who"`} {
		if strings.Contains(text, gone) || strings.Contains(code, gone) {
			t.Errorf("%s is still there", gone)
		}
	}
	for _, needed := range []string{`"comms-chat-lan-client-wui.pane"`, `"pane-hidden"`, `"Hide the list (Alt+W)"`, `"Show the list (Alt+W)"`,
		`"row-leave"`, `"row-delete"`, `"row-block"`, `"peer:"+`} {
		if !strings.Contains(code, needed) {
			t.Errorf("app.js lacks %s", needed)
		}
	}
	// Alt+W toggles the list (the owner, 2026-11-16)
	if !strings.Contains(code, `"KeyW"`) || !strings.Contains(code, "Alt+W         hide or show the list") {
		t.Error("Alt+W does not toggle the list, or the keys do not say it")
	}
}
