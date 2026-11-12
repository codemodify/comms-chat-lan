package chatclientd

import (
	"context"
	"encoding/json"
	"path/filepath"
	"testing"
	"time"

	"github.com/codemodify/comms-chat-lan/chat"
	"github.com/codemodify/comms-chat-lan/chatapi"
	"github.com/codemodify/comms-chat-lan/chatclient"
	"github.com/codemodify/comms-chat-lan/chatwire"
	appclient "goframework.io/app-plugin/client"
	"goframework.io/app-spec/protocol"
)

// fuzzedMethods are the API's methods a front end may call with any input.
// OfferFile is left out: its input is a path clientd opens and reads to the
// end, and a fuzzer naming /dev/zero would hold it for ever (what it opens is
// the user's own business: only the user reaches clientd).
var fuzzedMethods = []string{
	"Status", "Identity", "SetIdentity", "SetPresence", "Peers", "Block", "Conversations", "Conversation",
	"Messages", "Send", "MarkRead", "SetTyping", "Rooms", "JoinRoom", "LeaveRoom", "AcceptFile",
	"DeclineFile", "Transfers", "NotifyPrefs", "SetNotifyPrefs",
}

// FuzzChatAPI: any input to any of clientd's methods, decoded by the
// protocol into the method's type and handled over the daemon's cache, is
// an answer or an error; never a panic, and the front end's connection
// goes on (the next call answers). The daemon has no server and no
// discovery, and keeps everything in memory.
func FuzzChatAPI(f *testing.F) {
	for i, input := range []string{
		``, `null`, `{}`, `"general"`, `{"nick":"sam","color":"#2f6fd0","presence":"busy","autoAcceptFiles":-1}`, `"away"`,
		`{"id":"nobody","blocked":true}`, `"room:general"`, `{"conv":"room:general","limit":-5}`, `{"conv":"room:general","body":"hi"}`,
		`"room:general"`, `{"conv":"peer:x","typing":true}`, `null`, `"  General "`, `"../../x"`, `"t1"`,
		`{"transfer":"t1","reason":"no"}`, `null`, `null`, `{"enabled":false,"directOnly":true}`,
		`{"conv":"room:general","limit":9223372036854775807}`, `[1,2,3]`, `1e999`, `"\u0000"`,
	} {
		f.Add(uint8(i), []byte(input))
	}
	ctx, cancel := context.WithCancel(context.Background())
	f.Cleanup(cancel)
	store, err := chat.NewStore("")
	if err != nil && store == nil {
		f.Fatal(err)
	}
	socket := filepath.Join(f.TempDir(), "clientd.sock")
	listener, err := Listen(ctx, socket, New(store, chatwire.NoDiscovery()), ListenOptions{})
	if err != nil {
		f.Fatal(err)
	}
	served := make(chan error, 1)
	go func() { served <- listener.Serve(ctx) }()
	f.Cleanup(func() { cancel(); <-served })
	dial, stop := context.WithTimeout(ctx, 5*time.Second)
	defer stop()
	connection, err := appclient.Connect(dial, appclient.Options{Address: chatclient.Address(socket), Name: "fuzz"})
	if err != nil {
		f.Fatal(err)
	}
	f.Cleanup(func() { connection.Close() })
	api := protocol.APIName[chatapi.Chat]()

	f.Fuzz(func(t *testing.T, method uint8, input []byte) {
		name := fuzzedMethods[int(method)%len(fuzzedMethods)]
		var in any
		if len(input) > 0 {
			if json.Valid(input) {
				in = json.RawMessage(input)
			} else {
				in = string(input) // not JSON: sent as a string, which most methods refuse
			}
		}
		call, cancel := context.WithTimeout(ctx, 5*time.Second)
		defer cancel()
		var out json.RawMessage
		_ = connection.Invoke(call, api+"."+name, in, &out)
		var status chat.DaemonStatus
		if err := connection.Invoke(call, api+".Status", nil, &status); err != nil || status.Self.ID == "" {
			t.Fatalf("after %s(%q) clientd no longer answers: %v", name, input, err)
		}
	})
}
