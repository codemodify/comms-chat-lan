// Package chatclient is the Go front ends' side of comms-chat-lan-clientd:
// chatapi.Chat over goframework's application protocol
// (goframework.io/app-plugin/client), with the events clientd tells every
// front end, and a connection made again whenever clientd comes back. The
// GUI and the TUI use it, and neither has any other way to reach the
// network: if something is not a method here, no front end can do it.
//
// clientd restarted under a running UI is an ordinary event (an upgrade, a
// crash, a `systemctl --user restart`), so a Client dials again by itself
// and says so (AutoReconnect).
//
// It links Unix sockets alone: the GUI and the TUI reach clientd on this
// machine. A program reaching clientd's WebSocket (ws://) imports
// goframework.io/app-spec/protocol/transport/websocket too; without it,
// a ws:// address fails at once, naming the import. Leaving it out keeps
// net/http and TLS out of the terminal UI (9.5 MB with it, linux/amd64).
package chatclient

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/codemodify/comms-chat-lan/chat"
	"github.com/codemodify/comms-chat-lan/chatapi"
	client "goframework.io/app-plugin/client"
	"goframework.io/app-spec/protocol"
	"goframework.io/app-spec/protocol/transport"
)

// Options say how a front end reaches clientd.
type Options struct {
	// Address is clientd's: a socket's path, "unix://<path>", or, in a
	// program importing the websocket transport,
	// "ws://127.0.0.1:47774/clients"; DefaultSocket's when "".
	Address string
	// Token is presented to clientd: none on its socket, which only the
	// user reaches; for a ws:// or wss:// address, the one in the token
	// file beside the default socket when "" (Token).
	Token string
	// Name and Version say what the front end is: "gui", "tui".
	Name, Version string
}

// Address is a socket's path as an address of the protocol; an address
// given with its scheme as it is.
func Address(socket string) string {
	if socket == "" {
		socket = chat.DefaultSocket()
	}
	if strings.Contains(socket, "://") {
		return socket
	}
	return "unix://" + filepath.ToSlash(socket)
}

// Token is the token to present at address: given, when one is; none for a
// socket, which admits the user's programs without one; for a ws:// or
// wss:// address, the one in the token file beside the default socket,
// which clientd admits (made when missing: the front end may start first).
func Token(address, given string) (string, error) {
	if given != "" || !strings.HasPrefix(address, "ws://") && !strings.HasPrefix(address, "wss://") {
		return given, nil
	}
	return transport.TokenFile(chat.RuntimeFile("", chatapi.TokenName))
}

// Client is a front end's connection to clientd. Its methods are safe to
// call from any goroutine; they fail while clientd is away.
type Client struct {
	// Address is clientd's address.
	Address string

	connection *client.Connection
	api        chatapi.Chat

	mu      sync.Mutex
	onEvent func(chat.Event)
	onState func(bool)
	closed  atomic.Bool
	made    atomic.Int64 // connections made
}

// Dial connects to clientd's socket (DefaultSocket's when "") as a front
// end with no name of its own.
func Dial(socket string) (*Client, error) { return DialWait(socket, 2*time.Second) }

// DialWait connects to clientd's socket, waiting up to wait for it to
// appear: starting the daemon and a UI in the same breath works.
func DialWait(socket string, wait time.Duration) (*Client, error) {
	ctx, cancel := context.WithTimeout(context.Background(), wait)
	defer cancel()
	return Connect(ctx, Options{Address: socket})
}

// Connect connects to clientd as options say, waiting until ctx ends for
// the first connection; after it, the connection is made again whenever
// it ends, until Close.
func Connect(ctx context.Context, options Options) (*Client, error) {
	address := Address(options.Address)
	token, err := Token(address, options.Token)
	if err != nil {
		return nil, err
	}
	if options.Name == "" {
		options.Name = "front-end"
	}
	if options.Version == "" {
		options.Version = chat.Version
	}
	c := &Client{Address: address}
	parts := make([]client.Part, 0, len(chatapi.EventNames))
	for _, name := range chatapi.EventNames {
		parts = append(parts, client.OnEvent(name, func(_ context.Context, ev chat.Event) {
			ev.Kind = name
			c.event(ev)
		}))
	}
	first := make(chan struct{})
	var once sync.Once
	var lastMu sync.Mutex
	var last error
	connection, err := client.New(client.Options{
		Address: address, Name: options.Name, Version: options.Version, Token: token, Reconnect: true,
		Status: func(status client.Status) {
			if status.Err != nil {
				lastMu.Lock()
				last = status.Err
				lastMu.Unlock()
			}
		},
		Connected: func(ctx context.Context, _ *client.Connection) {
			if c.made.Add(1) > 1 {
				c.state(true)
			}
			once.Do(func() { close(first) })
			<-ctx.Done()
			if !c.closed.Load() {
				c.state(false)
			}
		},
	}, parts...)
	if err != nil {
		return nil, err
	}
	c.connection = connection
	c.api = chatapi.NewChat(connection)
	connection.Start()
	select {
	case <-first:
		return c, nil
	case <-connection.Done():
		err := connection.Err()
		connection.Close()
		return nil, fmt.Errorf("chat: comms-chat-lan-clientd at %s: %w", address, err)
	case <-ctx.Done():
		c.closed.Store(true)
		connection.Close()
		lastMu.Lock()
		why := last
		lastMu.Unlock()
		if why == nil {
			why = ctx.Err()
		}
		return nil, fmt.Errorf("chat: dial %s: %w (is comms-chat-lan-clientd running?)", address, why)
	}
}

// Connected reports whether the connection is up right now.
func (c *Client) Connected() bool { return !c.closed.Load() && c.connection.Connected() }

// AutoReconnect tells onState of the connection's ends (false) and of
// each connection made again after one (true), so a front end says so in
// its status bar and reloads what it shows. The connection is made again
// whether or not it is called.
func (c *Client) AutoReconnect(onState func(up bool)) {
	c.mu.Lock()
	c.onState = onState
	c.mu.Unlock()
}

// OnEvent registers the handler for clientd's events. It is called from
// the connection's goroutine, so a GUI handler must hop to the UI thread.
func (c *Client) OnEvent(fn func(chat.Event)) {
	c.mu.Lock()
	c.onEvent = fn
	c.mu.Unlock()
}

// Close ends the connection and stops making it again.
func (c *Client) Close() error {
	c.closed.Store(true)
	return c.connection.Close()
}

// API is clientd's API itself, for a caller that wants a context of its
// own.
func (c *Client) API() chatapi.Chat { return c.api }

func (c *Client) event(ev chat.Event) {
	c.mu.Lock()
	fn := c.onEvent
	c.mu.Unlock()
	if fn != nil {
		fn(ev)
	}
}

func (c *Client) state(up bool) {
	c.mu.Lock()
	fn := c.onState
	c.mu.Unlock()
	if fn != nil {
		fn(up)
	}
}

// callTimeout is how long one call may take. clientd answers from its
// cache and never holds a reply for the server, so a slow call means
// something is wrong rather than busy; an offer hashes its file first,
// which takes as long as the file is large.
const (
	callTimeout  = 20 * time.Second
	offerTimeout = 5 * time.Minute
)

func (c *Client) ctx(timeout time.Duration) (context.Context, context.CancelFunc) {
	return context.WithTimeout(context.Background(), timeout)
}

// call runs one call with the usual timeout; an error of a closed client
// says so.
func call[T any](c *Client, timeout time.Duration, do func(ctx context.Context, api chatapi.Chat) (T, error)) (T, error) {
	var zero T
	if c.closed.Load() {
		return zero, errors.New("chat: the client is closed")
	}
	ctx, cancel := c.ctx(timeout)
	defer cancel()
	out, err := do(ctx, c.api)
	return out, plain(err)
}

// errNotConnected is a call while clientd is away.
var errNotConnected = errors.New("chat: not connected to comms-chat-lan-clientd")

// plain is an error as a person reads it: clientd's own words, without the
// API's name the protocol puts before them; not connected, said so.
func plain(err error) error {
	var remote *protocol.RemoteError
	switch {
	case err == nil:
		return nil
	case errors.As(err, &remote):
		return errors.New(remote.Message)
	case errors.Is(err, client.ErrNotConnected):
		return errNotConnected
	}
	return err
}

// ------------------------------------------------------------- the methods

// Status is everything a front end needs for its status bar, including
// whether clientd is talking to a server right now.
func (c *Client) Status() (chat.DaemonStatus, error) {
	return call(c, callTimeout, func(ctx context.Context, api chatapi.Chat) (chat.DaemonStatus, error) { return api.Status(ctx) })
}

// Identity is who we are on the LAN.
func (c *Client) Identity() (chat.Identity, error) {
	return call(c, callTimeout, func(ctx context.Context, api chatapi.Chat) (chat.Identity, error) { return api.Identity(ctx) })
}

// SetIdentity changes the nickname, colour or auto-accept limit.
// The peer ID is not changeable and is ignored.
func (c *Client) SetIdentity(id chat.Identity) (chat.Identity, error) {
	return call(c, callTimeout, func(ctx context.Context, api chatapi.Chat) (chat.Identity, error) { return api.SetIdentity(ctx, id) })
}

// Peers is the roster.
func (c *Client) Peers() ([]chat.Peer, error) {
	return call(c, callTimeout, func(ctx context.Context, api chatapi.Chat) ([]chat.Peer, error) { return api.Peers(ctx) })
}

// Block sets or clears a peer's block flag.
func (c *Client) Block(id chat.PeerID, blocked bool) error {
	_, err := call(c, callTimeout, func(ctx context.Context, api chatapi.Chat) (struct{}, error) {
		return struct{}{}, api.Block(ctx, chatapi.Block{ID: id, Blocked: blocked})
	})
	return err
}

// Conversations is the whole sidebar in one call.
func (c *Client) Conversations() ([]chat.Conversation, error) {
	return call(c, callTimeout, func(ctx context.Context, api chatapi.Chat) ([]chat.Conversation, error) {
		return api.Conversations(ctx)
	})
}

// Conversation is one conversation with its members and who is typing.
func (c *Client) Conversation(id chat.ConversationID) (chat.ConvView, error) {
	return call(c, callTimeout, func(ctx context.Context, api chatapi.Chat) (chat.ConvView, error) { return api.Conversation(ctx, id) })
}

// Messages is the tail of a conversation, oldest first.
func (c *Client) Messages(conv chat.ConversationID, limit int) ([]chat.Message, error) {
	return call(c, callTimeout, func(ctx context.Context, api chatapi.Chat) ([]chat.Message, error) {
		return api.Messages(ctx, chatapi.Messages{Conv: conv, Limit: limit})
	})
}

// Send composes a message. It returns once clientd has stored it locally,
// whether or not the server is reachable; the server's acceptance arrives
// later as a chat.state event.
func (c *Client) Send(conv chat.ConversationID, body string) (chat.Message, error) {
	return call(c, callTimeout, func(ctx context.Context, api chatapi.Chat) (chat.Message, error) {
		return api.Send(ctx, chatapi.Outgoing{Conv: conv, Body: body})
	})
}

// MarkRead clears a conversation's unread count.
func (c *Client) MarkRead(conv chat.ConversationID) (int, error) {
	return call(c, callTimeout, func(ctx context.Context, api chatapi.Chat) (int, error) { return api.MarkRead(ctx, conv) })
}

// SetTyping tells the other side we are composing.
func (c *Client) SetTyping(conv chat.ConversationID, typing bool) error {
	_, err := call(c, callTimeout, func(ctx context.Context, api chatapi.Chat) (struct{}, error) {
		return struct{}{}, api.SetTyping(ctx, chatapi.Typing{Conv: conv, Typing: typing})
	})
	return err
}

// Rooms is every room we have joined.
func (c *Client) Rooms() ([]chat.Conversation, error) {
	return call(c, callTimeout, func(ctx context.Context, api chatapi.Chat) ([]chat.Conversation, error) { return api.Rooms(ctx) })
}

// JoinRoom joins a room and returns its canonical name.
func (c *Client) JoinRoom(name string) (string, error) {
	room, err := call(c, callTimeout, func(ctx context.Context, api chatapi.Chat) (chatapi.Room, error) { return api.JoinRoom(ctx, name) })
	return room.Room, err
}

// LeaveRoom leaves a room. Its history stays on disk.
func (c *Client) LeaveRoom(name string) error {
	_, err := call(c, callTimeout, func(ctx context.Context, api chatapi.Chat) (chatapi.Room, error) { return api.LeaveRoom(ctx, name) })
	return err
}

// DeleteRoom deletes a room for everybody; its members go to #default.
func (c *Client) DeleteRoom(name string) error {
	_, err := call(c, callTimeout, func(ctx context.Context, api chatapi.Chat) (struct{}, error) {
		return struct{}{}, api.DeleteRoom(ctx, name)
	})
	return err
}

// OfferFile offers a local file to a peer, through the server. The path
// is opened by clientd, which runs as the same user as the front end, so
// this is not a way to read somebody else's files.
func (c *Client) OfferFile(conv chat.ConversationID, path string) (chat.Transfer, error) {
	return call(c, offerTimeout, func(ctx context.Context, api chatapi.Chat) (chat.Transfer, error) {
		return api.OfferFile(ctx, chatapi.Offer{Conv: conv, Path: path})
	})
}

// AcceptFile accepts an incoming offer.
func (c *Client) AcceptFile(id chat.TransferID) error {
	_, err := call(c, callTimeout, func(ctx context.Context, api chatapi.Chat) (struct{}, error) {
		return struct{}{}, api.AcceptFile(ctx, id)
	})
	return err
}

// DeclineFile refuses an offer or cancels one of ours.
func (c *Client) DeclineFile(id chat.TransferID, reason string) error {
	_, err := call(c, callTimeout, func(ctx context.Context, api chatapi.Chat) (struct{}, error) {
		return struct{}{}, api.DeclineFile(ctx, chatapi.Decline{Transfer: id, Reason: reason})
	})
	return err
}

// Transfers is every transfer the daemon knows about.
func (c *Client) Transfers() ([]chat.Transfer, error) {
	return call(c, callTimeout, func(ctx context.Context, api chatapi.Chat) ([]chat.Transfer, error) { return api.Transfers(ctx) })
}

// NotifyPrefs is the shared notification setting.
func (c *Client) NotifyPrefs() (chat.NotifyPrefs, error) {
	return call(c, callTimeout, func(ctx context.Context, api chatapi.Chat) (chat.NotifyPrefs, error) { return api.NotifyPrefs(ctx) })
}

// SetNotifyPrefs stores the notification setting for every front end.
func (c *Client) SetNotifyPrefs(p chat.NotifyPrefs) (chat.NotifyPrefs, error) {
	return call(c, callTimeout, func(ctx context.Context, api chatapi.Chat) (chat.NotifyPrefs, error) {
		return api.SetNotifyPrefs(ctx, p)
	})
}

// AcceptServerKey accepts the key of the server Status' KeyChange names:
// key is the fingerprint the front end showed (KeyChange.Presented).
// SetServer makes typed the server (chatapi SetServer): kept in the
// profile, dialled at once; the answer says what came of it.
func (c *Client) SetServer(typed string) (chat.ServerResult, error) {
	return call(c, callTimeout, func(ctx context.Context, api chatapi.Chat) (chat.ServerResult, error) {
		return api.SetServer(ctx, chatapi.SetServer{Server: typed})
	})
}

func (c *Client) AcceptServerKey(server, key string) error {
	_, err := call(c, callTimeout, func(ctx context.Context, api chatapi.Chat) (struct{}, error) {
		return struct{}{}, api.AcceptServerKey(ctx, chatapi.AcceptKey{Server: server, Key: key})
	})
	return err
}
