package chat

// What clientd and its front ends share beside the model: the events
// clientd tells every front end of, and the view of one conversation. The
// methods themselves are chatapi.Chat, offered over goframework's
// application protocol (goframework.io/app-spec); docs/protocol.md says
// what clientd says to the server.
//
// Neither front end holds state of its own beyond what it is showing. Any
// change a front end makes is a call, and every front end hears about it
// through the same event, so two of them open at once agree.
//
// Events (clientd to every front end):
//
//	chat.message        {conv, peer?, msg}
//	chat.state          {conv, msg}       // a delivery state changed
//	chat.peers          {peer?}           // the roster changed
//	chat.typing         {conv, peer, typing}
//	chat.transfer       {conv, peer, transfer}
//	chat.notify         {conv, peer, title, body}
//	chat.status         {text}

// Event names: an event's name on the protocol and its Event.Kind are one.
const (
	EventMessage  = "chat.message"
	EventState    = "chat.state"
	EventPeers    = "chat.peers"
	EventTyping   = "chat.typing"
	EventTransfer = "chat.transfer"
	EventNotify   = "chat.notify"
	EventStatus   = "chat.status"
)

// Event is something clientd's clients should hear about: a message, a
// changed delivery state, a changed roster, a typing indicator, a
// transfer, a notification or a line for the status bar. One struct
// rather than seven: clientd publishes it under its Kind and the front
// ends switch on Kind.
type Event struct {
	Kind string `json:"kind"`
	// Conv is set for anything that belongs to a conversation.
	Conv ConversationID `json:"conv,omitempty"`
	Peer PeerID         `json:"peer,omitempty"`

	Msg      *Message  `json:"msg,omitempty"`
	Transfer *Transfer `json:"transfer,omitempty"`
	Typing   bool      `json:"typing,omitempty"`

	// Title and Body are set on EventNotify.
	Title string `json:"title,omitempty"`
	Body  string `json:"body,omitempty"`
	// Text is a plain line for the status bar and the log.
	Text string `json:"text,omitempty"`
}

// ConvView is one conversation with everything a front end needs to draw
// its header in a single round trip: the conversation, who is in it and
// who is typing right now.
type ConvView struct {
	Conv   Conversation `json:"conv"`
	Peers  []Peer       `json:"peers,omitempty"`
	Typing []PeerID     `json:"typing,omitempty"`
}
