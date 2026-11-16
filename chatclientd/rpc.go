package chatclientd

import (
	"context"
	"errors"
	"path/filepath"

	"github.com/codemodify/comms-chat-lan/chat"
	"github.com/codemodify/comms-chat-lan/chatapi"
	"goframework.io/app-spec/kit/clienthost"
	"goframework.io/app-spec/protocol"
	"goframework.io/app-spec/protocol/transport"
	logspec "goframework.io/logging-spec"
	"goframework.io/networking-connections/pinned"
)

// clientd's front door: one [Daemon], many front ends, over goframework's
// application protocol (goframework.io/app-spec's kit/clienthost), which
// offers them chatapi.Chat and publishes the daemon's events to all of
// them. It holds no state of its own beyond the connections, so a front
// end that connects again sees exactly what one that never left sees.
//
// Every method is answered from the daemon's cache. Nothing here waits on
// the server, which is what lets a window open and a conversation scroll
// while the LAN is having a bad afternoon.
//
// Who comes in: through the socket, the user's own programs (the socket
// is 0600 in a folder only the user may enter: see socket.go;
// LocalSockets); over the WebSocket, which every user of the machine
// reaches, those presenting the token in the token file beside the socket
// (only the user may read it: comms-chat-lan-client-wui presents it), or
// one of ListenOptions.Tokens; a browser only from ListenOptions.Origins.

// ListenOptions are where else the front ends come in.
type ListenOptions struct {
	// WebSocket is the WebSocket comms-chat-lan-client-wui passes its
	// pages' connections on to: "ws://127.0.0.1:47774/clients"; none when
	// "".
	WebSocket string
	// Origins are the web UI's pages' origins, which may open the
	// WebSocket (httpserver.OriginsOf of where the web UI is reached).
	Origins []string
	// Tokens are more tokens a WebSocket's client may present, each with
	// the name it comes in as, beside the token file's.
	Tokens map[string]string
	// Log takes what goes wrong with the front ends; nil discards it.
	Log logspec.Logger
}

// Listener is the front ends' socket (and WebSocket), bound and locked,
// its calls answered from the cache; Serve starts the daemon.
type Listener struct {
	clients *clienthost.Clients
	service *service
	lock    *socketLock
	socket  string
}

// ListenAndServe binds the Unix socket, starts the client daemon and
// serves until ctx is cancelled: Listen, then Serve.
func ListenAndServe(ctx context.Context, socket string, d *Daemon) error {
	l, err := Listen(ctx, socket, d, ListenOptions{})
	if err != nil {
		return err
	}
	return l.Serve(ctx)
}

// Listen binds the Unix socket (see socket.go), and the WebSocket when
// options give one: a second daemon on the same socket is refused. A
// daemon binds them before it says it is ready, so a front end started
// after it finds them there.
func Listen(ctx context.Context, socket string, d *Daemon, options ListenOptions) (*Listener, error) {
	if socket == "" {
		socket = chat.DefaultSocket()
	}
	folder, err := prepareSocketDir(ctx, socket)
	if err != nil {
		return nil, err
	}
	defer folder.Close() // the lock outlives it: it holds its own file
	lock, err := lockSocket(ctx, folder, socket)
	if err != nil {
		return nil, err
	}
	listen := []string{"unix://" + filepath.ToSlash(socket)}
	var tokens map[string]string
	if options.WebSocket != "" {
		listen = append(listen, options.WebSocket)
		token, err := transport.TokenFile(chat.RuntimeFile(socket, chatapi.TokenName))
		if err != nil {
			lock.release()
			return nil, err
		}
		tokens = map[string]string{token: "owner"}
		for each, name := range options.Tokens {
			tokens[each] = name
		}
	}
	s := &service{daemon: d, socket: socket}
	clients := clienthost.NewClients(clienthost.ClientsConfig{
		Listen:  listen,
		Origins: options.Origins,
		// comms-chat-lan-client-wui, on this machine, says where each
		// browser is
		Proxies:      clienthost.Proxies{Trusted: []string{clienthost.Loopback}},
		LocalSockets: true,
		Tokens:       tokens,
		// a front end in or out: the link follows them (frontends.go)
		Connected:    func(*clienthost.Client) { d.frontEndCame() },
		Disconnected: func(*clienthost.Client, error) { d.frontEndWent() },
	}, protocol.Implement[chatapi.Chat](s, chatapi.Version))
	s.clients = clients
	if err := clients.Start(ctx, protocol.Info{Name: "comms-chat-lan-clientd", Version: Version}, options.Log); err != nil {
		lock.release()
		return nil, err
	}
	return &Listener{clients: clients, service: s, lock: lock, socket: socket}, nil
}

// Close lets go of a socket that was never served.
func (l *Listener) Close() {
	l.clients.Stop(context.Background())
	l.lock.release()
}

// Serve starts the client daemon and serves the front ends until ctx is
// cancelled; the sockets are let go when it returns.
func (l *Listener) Serve(ctx context.Context) error {
	defer l.lock.release()
	d := l.service.daemon
	d.OnEvent(l.service.publish)
	err := d.Run(ctx)
	// The front ends connected are dropped too: left attached to a daemon
	// that is stopping, each would wait out its call timeout instead of
	// noticing at once and dialling again.
	l.clients.Stop(context.Background())
	if errors.Is(err, context.Canceled) {
		err = nil
	}
	return err
}

// Addresses are where the front ends come in: the socket, then the
// WebSocket (with its port, when one was chosen for it).
func (l *Listener) Addresses() []string {
	var out []string
	for _, address := range l.clients.Addresses() {
		out = append(out, address.String())
	}
	return out
}

// service is chatapi.Chat over the daemon.
type service struct {
	daemon  *Daemon
	socket  string
	clients *clienthost.Clients
}

// publish tells every front end of an event: the daemon's [Daemon.OnEvent]
// sink, called from its goroutines. A front end that stops reading has its
// events dropped (clienthost's queue), never the others'.
func (s *service) publish(ev chat.Event) {
	_ = s.clients.Publish(ev.Kind, ev)
}

func (s *service) Status(context.Context) (chat.DaemonStatus, error) {
	d, store := s.daemon, s.daemon.Store
	self := store.Self()
	peers := store.Peers()
	online := 0
	for _, p := range peers {
		if p.Connected {
			online++
		}
	}
	server := d.ServerAddr()
	set, from := d.ServerFrom()
	if server == "" {
		server = chat.ServerNotSet
	} else if name := d.ServerName(); name != "" {
		server = name + " (" + server + ")"
	}
	return chat.DaemonStatus{
		Version: Version, Socket: s.socket, Self: self.Peer(),
		Server: server, ServerIP: d.ServerIP(), ServerAddr: d.ServerAt(), Connected: d.Connected(),
		ServerSet: set, ServerFrom: from, ServerID: d.ServerID(), Note: d.Note(),
		Cursor: d.Cursor(), Peers: len(peers), Online: online,
		Started: d.Started(), DataDir: store.Dir(), Clients: len(s.clients.Clients()),
		Fingerprint: grouped(d.Fingerprint()), ServerKey: grouped(d.ServerKey()),
		KeyChange: d.KeyChange(),
	}, nil
}

func grouped(key pinned.Fingerprint) string {
	if key.IsZero() {
		return ""
	}
	return key.Grouped()
}

func (s *service) SetServer(_ context.Context, set chatapi.SetServer) (chat.ServerResult, error) {
	return s.daemon.SetServer(set.Server)
}

func (s *service) AcceptServerKey(_ context.Context, accept chatapi.AcceptKey) error {
	return s.daemon.AcceptServerKey(accept.Server, accept.Key)
}

func (s *service) Identity(context.Context) (chat.Identity, error) {
	return s.daemon.Store.Self(), nil
}

func (s *service) SetIdentity(_ context.Context, id chat.Identity) (chat.Identity, error) {
	// The channels are JoinRoom's, LeaveRoom's and DeleteRoom's: a front
	// end's copy of the identity, read before a join, must not undo it.
	cur := s.daemon.Store.Self()
	id.Rooms, id.DefaultJoined = cur.Rooms, cur.DefaultJoined
	out, err := s.daemon.Store.SetSelf(id)
	if err != nil {
		return out, err
	}
	s.daemon.Readvertise()
	s.publish(chat.Event{Kind: chat.EventPeers})
	return out, nil
}

func (s *service) Peers(context.Context) ([]chat.Peer, error) {
	return s.daemon.Store.Peers(), nil
}

func (s *service) Block(_ context.Context, block chatapi.Block) error {
	if !s.daemon.Store.BlockPeer(block.ID, block.Blocked) {
		return errors.New("no such peer")
	}
	s.publish(chat.Event{Kind: chat.EventPeers, Peer: block.ID})
	return nil
}

func (s *service) Conversations(context.Context) ([]chat.Conversation, error) {
	return s.daemon.Store.Conversations(), nil
}

func (s *service) Conversation(_ context.Context, id chat.ConversationID) (chat.ConvView, error) {
	store := s.daemon.Store
	conv, ok := store.Conversation(id)
	if !ok {
		return chat.ConvView{}, errors.New("no such conversation")
	}
	view := chat.ConvView{Conv: conv, Typing: s.daemon.Typing(id)}
	if conv.Room != "" {
		view.Peers = store.RoomMembers(conv.Room)
	} else if peer, ok := store.Peer(conv.Peer); ok {
		view.Peers = []chat.Peer{peer}
	}
	return view, nil
}

func (s *service) Messages(_ context.Context, query chatapi.Messages) ([]chat.Message, error) {
	return s.daemon.Store.Messages(query.Conv, query.Limit), nil
}

func (s *service) Send(_ context.Context, message chatapi.Outgoing) (chat.Message, error) {
	return s.daemon.Send(message.Conv, message.Body)
}

func (s *service) MarkRead(_ context.Context, conv chat.ConversationID) (int, error) {
	cleared := s.daemon.Store.MarkRead(conv)
	if cleared > 0 {
		// Every front end updates its unread badge, not just the one
		// whose window the messages were read in.
		s.publish(chat.Event{Kind: chat.EventPeers, Conv: conv})
	}
	return cleared, nil
}

func (s *service) SetTyping(_ context.Context, typing chatapi.Typing) error {
	s.daemon.SetTyping(typing.Conv, typing.Typing)
	return nil
}

func (s *service) Rooms(context.Context) ([]chat.Conversation, error) {
	return s.daemon.Store.Rooms(), nil
}

func (s *service) JoinRoom(_ context.Context, name string) (chatapi.Room, error) {
	room, changed, err := s.daemon.JoinRoom(name)
	if err != nil {
		return chatapi.Room{}, err
	}
	if changed {
		s.publish(chat.Event{Kind: chat.EventPeers, Conv: chat.RoomConv(room)})
	}
	return chatapi.Room{Room: room, Changed: changed}, nil
}

func (s *service) LeaveRoom(_ context.Context, name string) (chatapi.Room, error) {
	left, err := s.daemon.LeaveRoom(name)
	if err != nil {
		return chatapi.Room{}, err
	}
	if left {
		s.publish(chat.Event{Kind: chat.EventPeers, Conv: chat.RoomConv(name)})
	}
	return chatapi.Room{Room: chat.CanonRoom(name), Changed: left}, nil
}

func (s *service) DeleteRoom(_ context.Context, name string) error {
	return s.daemon.DeleteRoom(name)
}

func (s *service) OfferFile(_ context.Context, offer chatapi.Offer) (chat.Transfer, error) {
	return s.daemon.Offer(offer.Conv, offer.Path)
}

func (s *service) AcceptFile(_ context.Context, id chat.TransferID) error {
	return s.daemon.Accept(id)
}

func (s *service) DeclineFile(_ context.Context, decline chatapi.Decline) error {
	return s.daemon.Decline(decline.Transfer, decline.Reason)
}

func (s *service) Transfers(context.Context) ([]chat.Transfer, error) {
	return s.daemon.Transfers(), nil
}

func (s *service) NotifyPrefs(context.Context) (chat.NotifyPrefs, error) {
	return s.daemon.Store.NotifyPrefs(), nil
}

func (s *service) SetNotifyPrefs(_ context.Context, prefs chat.NotifyPrefs) (chat.NotifyPrefs, error) {
	return s.daemon.Store.SetNotifyPrefs(prefs)
}
