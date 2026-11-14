package chatwui

import (
	"encoding/json"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/fstest"

	plugin "goframework.io/app-spec/protocol/transport/websocket"
)

// signInState is what GET /sign-in tells the page.
func signInState(t *testing.T, web http.Handler, address string, session *http.Cookie) (int, bool) {
	t.Helper()
	request := httptest.NewRequest(http.MethodGet, "http://"+address+"/sign-in", nil)
	if session != nil {
		request.AddCookie(session)
	}
	recorder := httptest.NewRecorder()
	web.ServeHTTP(recorder, request)
	var state struct {
		On bool `json:"on"`
	}
	if recorder.Code == http.StatusOK {
		if err := json.Unmarshal(recorder.Body.Bytes(), &state); err != nil || recorder.Header().Get("Cache-Control") != "no-store" {
			t.Fatalf("GET /sign-in: %q %v, Cache-Control %q", recorder.Body, err, recorder.Header().Get("Cache-Control"))
		}
	}
	return recorder.Code, state.On
}

// Sign-in off, the default (the owner, 2026-11-14): every path is served
// without a session and no cookie is set; GET /sign-in says off (so the
// page never ends itself); a link is the plain address; the page's WebSocket
// reaches clientd with clientd's token, never a cookie; POST /logout
// answers and the page stays reachable. Hosts and Origins still hold:
// another name is 421, another site's WebSocket 403, clientd unreached.
func TestSignInOff(t *testing.T) {
	page := httptest.NewUnstartedServer(nil)
	address := page.Listener.Addr().String()
	seen := make(chan http.Header, 4)
	accept := plugin.Handler([]string{"http://" + address},
		func(_ *http.Request, token, _ string) bool { return token == "the-daemons-token" },
		func(connection net.Conn, _ *http.Request) { connection.Close() })
	daemon := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		seen <- r.Header.Clone()
		accept.ServeHTTP(w, r)
	}))
	defer daemon.Close()
	web, err := New(Config{
		Daemon: "ws://" + daemon.Listener.Addr().String() + "/clients",
		Page:   fstest.MapFS{"index.html": {Data: []byte("<!doctype html>")}, "app.js": {Data: []byte("export {}")}},
		Listen: address,
		Token:  func() (string, error) { return "the-daemons-token", nil },
	})
	if err != nil {
		t.Fatal(err)
	}
	page.Config.Handler = web
	page.Start()
	defer page.Close()

	for path, want := range map[string]string{"/": "doctype", "/app.js": "export", "/favicon.ico": "<svg", "/daemon": "{"} {
		response, err := http.Get("http://" + address + path)
		if err != nil {
			t.Fatal(err)
		}
		body, _ := io.ReadAll(response.Body)
		response.Body.Close()
		if response.StatusCode != http.StatusOK || !strings.Contains(string(body), want) || len(response.Cookies()) != 0 {
			t.Errorf("%s with sign-in off: %d, cookies %v", path, response.StatusCode, response.Cookies())
		}
	}
	if code, on := signInState(t, web, address, nil); code != http.StatusOK || on {
		t.Errorf("GET /sign-in with sign-in off: %d, on %v", code, on)
	}
	if link, err := web.Link("http://" + address + "/"); err != nil || link != "http://"+address+"/" {
		t.Errorf("the link with sign-in off: %q %v, want the plain address", link, err)
	}

	if got := upgrade(t, address, "http://evil.example", nil); got != http.StatusForbidden || len(seen) != 0 {
		t.Errorf("another site's page with sign-in off: %d, clientd reached %d times", got, len(seen))
	}
	request := httptest.NewRequest(http.MethodGet, "http://rebound.example/", nil)
	recorder := httptest.NewRecorder()
	web.ServeHTTP(recorder, request)
	if recorder.Code != http.StatusMisdirectedRequest {
		t.Errorf("a rebound name with sign-in off: %d, want 421", recorder.Code)
	}
	if got := upgrade(t, address, "http://"+address, nil); got != http.StatusSwitchingProtocols {
		t.Fatalf("the WebSocket with sign-in off: %d", got)
	}
	header := <-seen
	if header.Get("Authorization") != "Bearer the-daemons-token" || header.Get("Cookie") != "" {
		t.Errorf("clientd saw Authorization %q, Cookie %q", header.Get("Authorization"), header.Get("Cookie"))
	}

	noFollow := &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	logout, _ := http.NewRequest(http.MethodPost, "http://"+address+"/logout", nil)
	logout.Header.Set("Origin", "http://"+address)
	if response, err := noFollow.Do(logout); err != nil || response.StatusCode != http.StatusSeeOther {
		t.Errorf("logout with sign-in off: %v %v", response, err)
	}
	if got := upgrade(t, address, "http://"+address, nil); got != http.StatusSwitchingProtocols {
		t.Errorf("the WebSocket after a logout with sign-in off: %d", got)
	}
}

// Sign-in on: GET /sign-in says on to a page with a session (so it offers
// its end), and is 401 without one, as every path is.
func TestSignInOnTellsThePage(t *testing.T) {
	web, err := New(Config{SignIn: true, Daemon: "ws://127.0.0.1:1/clients", Page: fstest.MapFS{"index.html": {}},
		Listen: "127.0.0.1:50111"})
	if err != nil {
		t.Fatal(err)
	}
	if code, _ := signInState(t, web, "127.0.0.1:50111", nil); code != http.StatusUnauthorized {
		t.Errorf("GET /sign-in without a session: %d, want 401", code)
	}
	if code, on := signInState(t, web, "127.0.0.1:50111", signInTo(t, web, "127.0.0.1:50111")); code != http.StatusOK || !on {
		t.Errorf("GET /sign-in with a session: %d, on %v", code, on)
	}
}
