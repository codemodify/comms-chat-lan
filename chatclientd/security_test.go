package chatclientd

import (
	"context"
	"net/http"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/codemodify/comms-chat-lan/chat"
	"github.com/codemodify/comms-chat-lan/chatapi"
	"github.com/codemodify/comms-chat-lan/chatclient"
	appclient "goframework.io/app-plugin/client"
	"goframework.io/app-spec/protocol/transport"

	_ "goframework.io/app-spec/protocol/transport/websocket" // ws://
)

// TestOnlyTheUserComesIn: the socket admits the user's programs with no
// token; the WebSocket, which every user of the machine reaches, only
// those presenting the token file's token or a configured one, and a
// browser only from the web UI's origins.
func TestOnlyTheUserComesIn(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	socket := filepath.Join(t.TempDir(), "clientd.sock")
	l, err := Listen(ctx, socket, newDaemon(t), ListenOptions{
		WebSocket: "ws://127.0.0.1:0/clients",
		Origins:   []string{"http://127.0.0.1:47775"},
		Tokens:    map[string]string{"a-configured-token-of-thirty-two-bytes": "laptop"},
	})
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	addresses := l.Addresses()
	if len(addresses) != 2 {
		t.Fatalf("listening at %v", addresses)
	}
	ws := "ws://" + strings.TrimPrefix(addresses[1], "tcp://") + "/clients"
	token, err := transport.TokenFile(chat.RuntimeFile(socket, chatapi.TokenName))
	if err != nil {
		t.Fatal(err)
	}

	dial := func(address, token string) error {
		ctx, cancel := context.WithTimeout(ctx, 3*time.Second)
		defer cancel()
		connection, err := appclient.Connect(ctx, appclient.Options{Address: address, Name: "test", Token: token})
		if err != nil {
			return err
		}
		defer connection.Close()
		_, err = chatapi.NewChat(connection).Identity(ctx)
		return err
	}
	for _, c := range []struct {
		what, address, token string
		in                   bool
	}{
		{"the socket, no token", chatclient.Address(socket), "", true},
		{"the socket, a wrong token", chatclient.Address(socket), "wrong", false},
		{"the WebSocket, no token", ws, "", false},
		{"the WebSocket, a wrong token", ws, "wrong-token-wrong-token-wrong-token", false},
		{"the WebSocket, the file's token", ws, token, true},
		{"the WebSocket, a configured token", ws, "a-configured-token-of-thirty-two-bytes", true},
	} {
		if err := dial(c.address, c.token); (err == nil) != c.in {
			t.Errorf("%s: %v, want admitted %v", c.what, err, c.in)
		}
	}

	// A page of another site, with the right token even, is refused
	// before the upgrade.
	request, _ := http.NewRequest("GET", "http://"+strings.TrimPrefix(addresses[1], "tcp://")+"/clients", nil)
	request.Header.Set("Connection", "Upgrade")
	request.Header.Set("Upgrade", "websocket")
	request.Header.Set("Sec-WebSocket-Version", "13")
	request.Header.Set("Sec-WebSocket-Key", "dGhlIHNhbXBsZSBub25jZQ==")
	request.Header.Set("Authorization", "Bearer "+token)
	request.Header.Set("Origin", "http://evil.example")
	response, err := http.DefaultClient.Do(request)
	if err != nil {
		t.Fatal(err)
	}
	response.Body.Close()
	if response.StatusCode != http.StatusForbidden {
		t.Errorf("another site's page: %s, want 403", response.Status)
	}
}
