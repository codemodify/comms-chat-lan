package main

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/codemodify/comms-chat-lan/chat"
	"github.com/codemodify/comms-chat-lan/chatwui/frontend"
	"goframework.io/cliflags"
	httpserver "goframework.io/networking-http-server"
)

// pageAddress: where a link points for each listen address.
func TestPageAddress(t *testing.T) {
	for listen, want := range map[string]string{
		"127.0.0.1:47775":  "http://127.0.0.1:47775/",
		"0.0.0.0:47775":    "http://127.0.0.1:47775/",
		":47775":           "http://127.0.0.1:47775/",
		"[::]:47775":       "http://127.0.0.1:47775/",
		"[::1]:47775":      "http://[::1]:47775/",
		"localhost:47775":  "http://localhost:47775/",
		"192.0.2.10:47775": "http://192.0.2.10:47775/",
	} {
		if got := pageAddress(listen); got != want {
			t.Errorf("%s: %s, want %s", listen, got, want)
		}
	}
}

// The key beside the socket is made once, only the user may read it, and
// a link another process makes with it (comms-chat-lan-client-wui link)
// signs a browser in to the server's Launch, once.
func TestTheLinkCommandsKey(t *testing.T) {
	socket := filepath.Join(t.TempDir(), "run", "comms-chat-lan-clientd.sock")
	if err := os.MkdirAll(filepath.Dir(socket), 0o700); err != nil {
		t.Fatal(err)
	}
	server, err := launchKey(socket)
	if err != nil {
		t.Fatal(err)
	}
	command, err := launchKey(socket)
	if err != nil || string(command) != string(server) {
		t.Fatalf("the key read again: %v", err)
	}
	if info, err := os.Stat(chat.RuntimeFile(socket, KeyName)); err != nil || runtime.GOOS != "windows" && info.Mode().Perm() != 0o600 {
		t.Fatalf("the key file: %v %v", info, err)
	}
	launch, err := httpserver.NewLaunch(httpserver.LaunchSettings{Cookie: "comms-chat-lan-client-wui-47775", Key: server})
	if err != nil {
		t.Fatal(err)
	}
	link, err := httpserver.LaunchLink(command, pageAddress("127.0.0.1:47775"))
	if err != nil {
		t.Fatal(err)
	}
	for i, want := range []int{http.StatusOK, http.StatusUnauthorized} {
		recorder := httptest.NewRecorder()
		launch.Require(http.NotFoundHandler()).ServeHTTP(recorder, httptest.NewRequest("GET", link, nil))
		if recorder.Code != want || want == http.StatusOK && len(recorder.Result().Cookies()) != 1 {
			t.Errorf("the link, time %d: %d", i+1, recorder.Code)
		}
	}
}

// The page that opens a link holds it where only the user reads it, and
// writes it escaped.
func TestTheOpenPage(t *testing.T) {
	page, err := writeOpenPage(filepath.Join(t.TempDir(), "open.html"), `http://127.0.0.1:47775/?launch=a"b<c>&d`)
	if err != nil {
		t.Fatal(err)
	}
	info, err := os.Stat(page)
	if err != nil || runtime.GOOS != "windows" && info.Mode().Perm() != 0o600 {
		t.Fatalf("the page: %v %v", info, err)
	}
	content, _ := os.ReadFile(page)
	if strings.Contains(string(content), `a"b<c>`) || !strings.Contains(string(content), "a&quot;b&lt;c&gt;&amp;d") {
		t.Errorf("the page: %s", content)
	}
}

// The page's session-ended notice names this program's open subcommand,
// spelled as the command line has it.
func TestTheEndedNoticeNamesThisProgram(t *testing.T) {
	index, err := frontend.Files.ReadFile("index.html")
	if err != nil {
		t.Fatal(err)
	}
	if want := "<code>" + Name + " open</code>"; !strings.Contains(string(index), want) {
		t.Errorf("the page's notice lacks %s", want)
	}
}

// The flags, with their defaults, for the server and for link and open.
func TestTheFlags(t *testing.T) {
	build := func() (*cliflags.Command, error) {
		root := &cliflags.Command{Name: Name, Flags: &Flags{}, Handler: func(*cliflags.Invocation) error { return nil }}
		err := root.AddCommand(&cliflags.Command{Name: "link", Handler: func(*cliflags.Invocation) error { return nil }})
		return root, err
	}
	invocation, err := cliflags.Parse(build, []string{"--listen", "127.0.0.1:9", "--hosts", "chat.lan:9, other.lan:9", "--socket", "/run/x.sock", "link"})
	if err != nil {
		t.Fatal(err)
	}
	got := settingsOf(invocation)
	if got.Listen != "127.0.0.1:9" || got.Socket != "/run/x.sock" || len(got.hosts) != 2 || got.hosts[1] != "other.lan:9" || got.Daemon != "ws://127.0.0.1:47774/clients" {
		t.Errorf("settings %+v", got)
	}
	invocation, err = cliflags.Parse(build, nil)
	if err != nil {
		t.Fatal(err)
	}
	if got := settingsOf(invocation); got.Listen != "127.0.0.1:47775" || got.Socket == "" || len(got.hosts) != 0 {
		t.Errorf("the defaults %+v", got)
	}
}
