// Package chatapi is the contract between comms-chat-lan-clientd, which
// owns the chat on this machine (the cache of the roster, the rooms and the
// history, the link to the server, the transfers, the preferences), and
// its front ends (the desktop, terminal and web UIs), which show it and
// pass on what the person does. clientd offers Chat over goframework's
// application protocol (goframework.io/app-spec): on its Unix socket for
// the programs on this machine, which only the user reaches, and on a
// WebSocket on the loopback interface for comms-chat-lan-client-wui, with
// the token in the token file beside the socket.
//
// Every method is answered from clientd's cache, so a front end keeps
// working (reading history, scrolling, composing) while the server is
// unreachable; Status says whether it is. Every change a front end makes
// is a call, and every front end hears of it through the same event
// (Events), so two of them open at once agree.
//
// The stubs are generated, the Go one beside this file and the web UI's
// TypeScript one into chatwui/web/src:
//
//	go generate ./chatapi
package chatapi

import (
	"context"
	"strconv"

	"github.com/codemodify/comms-chat-lan/chat"
	"goframework.io/app-spec/protocol"
)

//go:generate go run goframework.io/app-plugin/stub Chat
//go:generate go run goframework.io/app-plugin/stub -typescript ../chatwui/web/src/chatapi.ts -client app-client-typescript -events Chat=ChatEvents Chat

// Version is the API's version.
const Version = "3.0.0"

// Chat is offered by comms-chat-lan-clientd to its front ends.
type Chat interface {
	// Status is everything a front end needs for its status bar: the
	// daemon's version, who we are, the server and whether it is reached.
	Status(ctx context.Context) (chat.DaemonStatus, error)
	// Identity is who we are on the LAN.
	Identity(ctx context.Context) (chat.Identity, error)
	// SetIdentity changes the nickname, colour or auto-accept
	// limit; the peer ID never changes and is ignored.
	SetIdentity(ctx context.Context, identity chat.Identity) (chat.Identity, error)
	// Peers is the roster.
	Peers(ctx context.Context) ([]chat.Peer, error)
	// Block sets or clears a peer's block flag.
	Block(ctx context.Context, block Block) error
	// Conversations is the whole sidebar.
	Conversations(ctx context.Context) ([]chat.Conversation, error)
	// Conversation is one conversation with its members and who is typing.
	Conversation(ctx context.Context, conv chat.ConversationID) (chat.ConvView, error)
	// Messages is the tail of a conversation, oldest first: Limit of them,
	// all when 0.
	Messages(ctx context.Context, query Messages) ([]chat.Message, error)
	// Send composes a message: it returns once clientd has kept it,
	// whether or not the server is reached; the server's acceptance comes
	// later as a chat.state event.
	Send(ctx context.Context, message Outgoing) (chat.Message, error)
	// MarkRead clears a conversation's unread count and says how many
	// messages it cleared.
	MarkRead(ctx context.Context, conv chat.ConversationID) (int, error)
	// SetTyping tells the other side we are composing, or stopped.
	SetTyping(ctx context.Context, typing Typing) error
	// Rooms is every room joined.
	Rooms(ctx context.Context) ([]chat.Conversation, error)
	// JoinRoom joins a room: Room is its canonical name, Changed false
	// when it was joined already.
	JoinRoom(ctx context.Context, room string) (Room, error)
	// LeaveRoom leaves a room, its history kept: Changed false when it was
	// not joined.
	LeaveRoom(ctx context.Context, room string) (Room, error)
	// DeleteRoom deletes a room for everybody: the server moves everyone
	// in it into #default (chatapi 2.1.0). #default cannot be deleted.
	DeleteRoom(ctx context.Context, room string) error
	// OfferFile offers a file to a conversation's peer, through the
	// server. Its path is read by clientd, which runs as the same user as
	// every front end that reaches it.
	OfferFile(ctx context.Context, offer Offer) (chat.Transfer, error)
	// AcceptFile accepts an incoming offer: the file goes to the user's
	// Downloads folder.
	AcceptFile(ctx context.Context, transfer chat.TransferID) error
	// DeclineFile refuses an offer, or cancels one of ours.
	DeclineFile(ctx context.Context, decline Decline) error
	// Transfers is every transfer clientd knows of.
	Transfers(ctx context.Context) ([]chat.Transfer, error)
	// NotifyPrefs is the notification setting every front end shares.
	NotifyPrefs(ctx context.Context) (chat.NotifyPrefs, error)
	// SetNotifyPrefs changes it, for every front end.
	SetNotifyPrefs(ctx context.Context, prefs chat.NotifyPrefs) (chat.NotifyPrefs, error)
	// AcceptServerKey accepts the key of the server Status' KeyChange
	// names, pinning it, so the next connection goes ahead: Key must be
	// the fingerprint the front end showed (KeyChange.Presented), so a
	// key changed again meanwhile is not accepted unseen.
	AcceptServerKey(ctx context.Context, accept AcceptKey) error
	// SetServer makes an address the server (chatapi 3.0.0: the server
	// is typed, there is no discovery): checked, kept in the profile and
	// dialled at once. It answers with what came of it, once the link is
	// up there or an attempt failed: connected, can't reach, or a key
	// refused (held as Status' KeyChange, for AcceptServerKey). A badly
	// formed address is an error, in a sentence for the person.
	SetServer(ctx context.Context, set SetServer) (chat.ServerResult, error)
}

// SetServer is SetServer's input.
type SetServer struct {
	// Server is the address as typed: "host" or "host:port".
	Server string `json:"server"`
}

// AcceptKey is AcceptServerKey's input.
type AcceptKey struct {
	Server string `json:"server"`
	Key    string `json:"key"`
}

// Block is Block's input.
type Block struct {
	ID      chat.PeerID `json:"id"`
	Blocked bool        `json:"blocked"`
}

// Messages is Messages' input.
type Messages struct {
	Conv  chat.ConversationID `json:"conv"`
	Limit int                 `json:"limit,omitempty"`
}

// Outgoing is Send's input.
type Outgoing struct {
	Conv chat.ConversationID `json:"conv"`
	Body string              `json:"body"`
}

// Typing is SetTyping's input.
type Typing struct {
	Conv   chat.ConversationID `json:"conv"`
	Typing bool                `json:"typing"`
}

// Room is JoinRoom's and LeaveRoom's answer.
type Room struct {
	// Room is the room's canonical name: "general".
	Room string `json:"room"`
	// Changed says the call joined or left it.
	Changed bool `json:"changed"`
}

// Offer is OfferFile's input.
type Offer struct {
	Conv chat.ConversationID `json:"conv"`
	// Path is the file's path, as clientd's user reads it.
	Path string `json:"path"`
}

// Decline is DeclineFile's input.
type Decline struct {
	Transfer chat.TransferID `json:"transfer"`
	Reason   string          `json:"reason,omitempty"`
}

// The events clientd publishes to every front end, each a chat.Event
// whose Kind is its name.
var EventNames = []string{
	chat.EventMessage, chat.EventState, chat.EventPeers, chat.EventTyping,
	chat.EventTransfer, chat.EventNotify, chat.EventStatus,
}

// ChatEvents are Chat's side's events, for the generated TypeScript (the
// stub's -events).
var ChatEvents = protocol.Events{
	chat.EventMessage:  chat.Event{},
	chat.EventState:    chat.Event{},
	chat.EventPeers:    chat.Event{},
	chat.EventTyping:   chat.Event{},
	chat.EventTransfer: chat.Event{},
	chat.EventNotify:   chat.Event{},
	chat.EventStatus:   chat.Event{},
}

// TokenName is the token file's name beside clientd's socket
// (chat.RuntimeFile): the token the user's programs present when they reach
// clientd over its WebSocket, which every user of the machine reaches
// (goframework.io/app-spec's transport.TokenFile: made when missing, only
// the user may read it). The socket's clients need none.
const TokenName = "comms-chat-lan-clientd.token"

// The default addresses: clientd's WebSocket for the web UI, and where
// comms-chat-lan-client-wui serves its page.
const (
	DefaultWebSocket = "ws://127.0.0.1:47774/clients"
	DefaultWUI       = "127.0.0.1:47775"
)

// WebSocketAddress is clientd's WebSocket for the profile in use
// (chat.Profile, chat.WebPorts): DefaultWebSocket for "default".
func WebSocketAddress() string {
	port, _ := chat.WebPorts(chat.Profile())
	return "ws://127.0.0.1:" + strconv.Itoa(port) + "/clients"
}

// WUIAddress is where the web UI serves its page for the profile in use:
// DefaultWUI for "default".
func WUIAddress() string {
	_, port := chat.WebPorts(chat.Profile())
	return "127.0.0.1:" + strconv.Itoa(port)
}
