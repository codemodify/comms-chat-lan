# Architecture

comms-chat-lan is five binaries around a handful of packages. It is the reference
application for a family that all have this shape, so the shape matters as
much as the features.

```
                 ┌───────────────────────────────────────────────┐
                 │        comms-chat-lan-server                   │
                 │                                                │
                 │  chatserver.Server ◄──── chat.Store            │
 ─── TCP 47772 ─►│      enrol, order, store, relay                │
                 └───────────────────────────────────────────────┘
                              ▲                  ▲
                              │ one TCP connection each, to the
                              │ address typed in Settings › Me
              ┌───────────────┴──────┐    ┌──────┴───────────────┐
              │ comms-chat-lan-clientd│    │ …-clientd elsewhere  │
              │                       │    └──────────────────────┘
              │  chatclientd.Daemon   │
              │    link ─► chat.Store │  the cache
              │  chatapi.Chat over app-spec (clienthost)
              └───────────┬───────────┘
            Unix socket, mode 0600 │ ws://127.0.0.1:47774 + token
          ┌──────────────┬─────────┴──────────────┐
          ▼              ▼                        ▼
 ┌────────────────┐ ┌────────────────┐ ┌─────────────────────────┐
 │ …-client-gui   │ │ …-client-tui   │ │ …-client-wui ◄─ browser │
 │ desktop-ui     │ │ terminal-ui    │ │ page + launch session   │
 └────────────────┘ └────────────────┘ └─────────────────────────┘
```

## The rules

**One transport, and one place where messages are ordered.** Clients do
not talk to each other. Everything goes to the server, the server decides
the order, and that order is what every machine shows. A second path would
be a second ordering.

**The server is the authority; clientd is a cache.** The server's copy is
the complete one. A client daemon's copy is what it has been told, kept so
that a window opens instantly, a conversation scrolls while the network is
down, and a message typed into a disconnected client is not lost.

**The daemons own all state and all network. The front ends own nothing.**

Concretely:

* `go list -deps ./cmd/comms-chat-lan-server` and the same for
  `comms-chat-lan-clientd` name **no** desktop-ui, terminal-ui or
  graphics-paint2d package (nor uitoolkit, tview or tcell), and
  `TestNeitherDaemonLinksAUserInterface` fails the build if either stops
  being. Neither daemon links a toolkit, can open a window, or needs a
  display or a session bus.
* No front end opens a socket to the LAN. None dials the server, frames a
  message or touches the history files; the server's address a person
  types in Settings › Me goes to clientd (`SetServer`), which keeps it and
  dials it. If a front end can do something,
  there is a method for it in `chatapi.Chat`.
* All three front ends can be open at the same time and agree with each
  other, because all are looking at the same client daemon and all hear
  the same events. Change your nickname in the terminal and the window's
  title bar changes.

The one place a desktop is reachable from `chat` at all is
`chat.DesktopNotifier`, a `func(title, body string)` variable. The daemons
leave it nil and only broadcast the `chat.notify` event; each front end
decides what to do with it. It is a plain function value rather than an
interface into a toolkit precisely so that no import of a UI package can
sneak into a daemon's dependency graph.

## Why a client daemon as well as a server

The server answers "who keeps the conversation". The client daemon
answers three other questions, and they are the reason it did not
disappear when the server arrived:

* **Being here without a window.** A chat application has to be running
  to be connected. If the process that holds the connection is the window,
  then closing the window means going offline.
* **Responsiveness.** Every front-end call is answered from local disk.
  Opening a window does not wait for a round trip to the server, and a
  slow LAN never makes a frame drop.
* **The server being away.** History still reads, the conversation list
  still fills, and a message still composes. The front ends say the
  server is unreachable rather than showing an empty window.

It also means the desktop UI can be restarted, upgraded or crash without
dropping the connection or losing a message, and that the same state is
reachable over ssh through the terminal front end.

## The packages

### `chatapi` and `chatclient` — clientd's API and its Go client

`chatapi.Chat` is everything a front end may ask clientd, with its input
types and the events (`ChatEvents`); the Go stub and the web page's
TypeScript one are generated from it (`go generate ./chatapi`), the
method table with them (protocol.RegisterMethods, checked by
`chat_stub_test.go`). `chatclient.Client` is the GUI's and the TUI's
connection: the stub over goframework.io/app-plugin/client, the events,
and a connection made again whenever clientd comes back.

### `chat` — what everything agrees on

The model, the store, and the events clientd tells its front ends. It
imports neither daemon, and both daemons and every front end import it.

| file | what it holds |
|---|---|
| `types.go` | peers, messages, conversations, transfers, identity, conversation naming |
| `paths.go` | XDG paths, the environment variables, identity.json, the avatar palette |
| `store.go` | the roster, the rooms and the append-only history |
| `transfer.go` | transfer ids and limits, download paths, name sanitising |
| `proto.go` | the event names, the event struct, a conversation's view |
| `where.go` | `WhereTo`, the one line every front end shows for the server |
| `notify.go` | the desktop-notification seam |
| `sample.go` | sample data, for the screenshot and the headless tests |

`Store` is one type used two ways, which is worth saying out loud: on the
server it is the authority and it mints the sequence numbers; on a client
it is a cache and it never mints one.

### `chatwire` — what the daemons say to each other

The server's id, the frame format and the frame types. Specified in
[protocol.md](protocol.md). There is no discovery: comms-chat-lan is TCP
only, and no program opens a UDP socket.

### `chatserver` — the server

| file | what it holds |
|---|---|
| `server.go` | the listener, the connections, enrolment, the resume |
| `handle.go` | one switch over every frame a client may send |
| `relay.go` | file transfer passing through |
| `start.go` | opening a server from the environment; the in-process one |

### `chatclientd` — the client daemon

| file | what it holds |
|---|---|
| `daemon.go` | the cache, composing, rooms, typing, notification |
| `link.go` | dialling the server's address, enrolling, resuming, staying connected |
| `files.go` | the client's half of file transfer |
| `cursor.go` | how far through the server's sequence this machine has got |
| `rpc.go` | the front ends' door (`Listen`, then `Serve`): `chatapi.Chat` over app-spec's kit/clienthost, on the socket (LocalSockets) and the web UI's WebSocket (the token file's token, the web UI's origins) |
| `socket.go` | the socket's folder ours and 0700, and the lock (vfs-source-disk), on every system |
| `start.go` | opening a daemon from the environment; the in-process one |

### `chatui` and `chattui`

Unchanged in role. `chatui.Open(app, window, client)` returns a component
on goframework.io's desktop-ui; the `session` struct behind it is the
window's state and nothing more. The message pane is desktop-ui-widgets'
Transcript (`transcript.go` says what each entry is and paints the
avatar in its gutter); `identity.go`, the strip saying whose window it
is, is the one widget painted by hand, on graphics-paint2d. `chattui` is
one `UI` struct over the same client on terminal-ui, its message pane
terminal-ui-widgets' Transcript and its composer terminal-ui-text's
TextArea, with `App.Do` where the GUI uses `Application.Post`. Both reach
clientd through `chatclient.Client`.

### `chatwui` — the web UI

`comms-chat-lan-client-wui`'s server (`server.go`): the page and the
WebSocket passed on to clientd's, behind Hosts, SecurityHeaders, Origins
and a launch session (networking-http-server's Launch), presenting
clientd's token. The page is `web/` (TypeScript on app-client-typescript,
`web/build.sh` bundles it with tsc and esbuild into `frontend/`, which is
embedded); `web/src/chatapi.ts` is generated with the Go stub.

## Extending it

### The server's address

There is no discovery, and nothing is automatic: a client dials only the
address it is told. The person types it in any front end's Settings › Me
(host or host:port, the port defaulting to 47772,
`chat.DefaultServerPort`); `chat.ServerAddress` checks it, and clientd's
`SetServer` keeps it in the profile's data folder as `server.json`
(`{"server":"host:port"}`, mode 0600, beside `cursor.json`), closes the
link to the one before and dials at once. `--server`, then
`COMMS_CHAT_LAN_SERVER`, override it for a run, until the person sets
one in Settings during that run. With none set, clientd dials nothing
(`DaemonStatus.Server` is "not set", its note says to type the address in
Settings › Me) and the front ends open Settings › Me by themselves.
`chatserver.New(store)` and `chatclientd.New(store)` take nothing else.

### A new method

1. A method on `chatapi.Chat`, then `go generate ./chatapi` (the Go stub,
   its method table and the page's TypeScript stub).
2. The method on `service` in `chatclientd/rpc.go`.
3. A method on `chatclient.Client`.
4. Every front end, or none: the GUI, the TUI and the page
   (`chatwui/web/build.sh` after).

If it also needs the server, it needs a frame in `chatwire/wire.go`, a
case in `chatserver/handle.go` and a line in
[protocol.md](protocol.md) — and if it does not fit that shape, it is
probably business logic trying to move into a front end.

### Another front end

Nothing in `chatclientd` knows how many front ends there are. A
command-line one-shot (`chat-send "room" "text"`), a bot — all of them are
`chatclient.Dial(socket)` (or app-spec's client and the generated stub,
in any language app-spec has a client for) and method calls.

## Environment

| variable | effect |
|---|---|
| `COMMS_CHAT_LAN_HOME` | a profile's folder directly (history, roster, identity), over `COMMS_CHAT_LAN_PROFILE` |
| `COMMS_CHAT_LAN_SOCK` | the client daemon's socket path |
| `COMMS_CHAT_LAN_SERVER` | the server's address for one run, over the one in Settings › Me (`--server` is over this) |
| `COMMS_CHAT_LAN_PORT` | the port the server listens on |
| `COMMS_CHAT_LAN_PROFILE` | the profile: `~/.data/comms-chat-lan/<profile>`, its socket and web ports (`--profile`; a front end passes it to the clientd it starts) |
| `COMMS_CHAT_LAN_NICK` | override the nickname for one run |
| `COMMS_CHAT_LAN_NO_NOTIFY` | never raise a desktop notification |
| `COMMS_CHAT_LAN_DOWNLOADS` | where accepted files land |
| `GOFRAMEWORK_DESKTOP_UI_THEME` | any desktop-ui theme pack, for the GUI (desktop-ui's own; the other `GOFRAMEWORK_DESKTOP_UI_*` too) |

The application's own variables were `UITK_CHAT_*` until 2026-11-10; the
old names are not read.

## Testing

The tests open no window and no terminal. The window is built offscreen
(`platform.EnvBackend` set to `offscreen`, `platform.EnvTray` to `stub`,
`platform.EnvNotify` to `off`), the terminal UI runs on terminal-ui's
terminal in memory (`terminal-ui/uitest`), and every server a test starts
listens on 127.0.0.1 (`Server.Host`). `tools/testenv.sh`
takes the display and the session bus away as well, and points the XDG
directories at a temporary one. Build against the local goframework
workspace (go.work) with `GOPROXY=off`.

```sh
GOPROXY=off tools/testenv.sh go test ./...
GOPROXY=off tools/testenv.sh go test -race ./...
```

The parsers of what comes from outside are fuzzed (`-parallel=2`, under
goframework's tools/capped.sh): `FuzzReadFrame` (chatwire), `FuzzServerSession` (chatserver: any bytes after a hello, the
server still enrols the next client), `FuzzHistoryLoader` and
`FuzzRosterAndPrefs` (chat: any file, and a message appended after it is
there once on the next start; a broken roster never hides the history),
`FuzzChatAPI` (chatclientd: any input to any method, the connection goes
on).

```sh
go test -run '^$' -fuzz '^FuzzReadFrame$' -fuzztime=60s -parallel=2 ./chatwire
```

`FuzzServerSession` makes a connection and an enrolment per input (about
70 a second): give it `-fuzzminimizetime=3s`, or minimising an input
takes the whole run. The store's targets write and sync files: a TMPDIR on
tmpfs makes them about 500 times faster.

The tests that matter most are the ones that hold the design in place
rather than the ones that cover a line:

* `TestNeitherDaemonLinksAUserInterface` — the architectural rule,
  asserted for both daemons.
* `TestEnrolmentIsOpen` and `TestTheServerOrdersAndRelaysAMessage` — the
  two decisions the rewrite was for.
* `TestAMessageWaitsForSomebodyWhoIsAway` and
  `TestALateJoinerReadsWhatWasSaidBeforeTheyArrived` — the two things the
  peer-to-peer version could not do.
* `TestAStaleCursorIsRefusedRatherThanBelieved`,
  `TestTwoClientsOnOneIdentityBothGetEverything`,
  `TestAServerRestartKeepsTheConversation`,
  `TestAResentMessageIsFiledOnce`, `TestAnOfferNobodyAnswersIsCancelled`
  — the awkward cases, each one a test rather than a paragraph.
* `TestTheCacheIsReadableWhileTheServerIsUnreachable` and
  `TestAMessageComposedWhileTheServerIsDownIsSentLater` — why there is a
  client daemon at all.
* `TestTheWindowIsAccessible` and
  `TestTheWindowPaintsInVeryDifferentThemes` — the real window,
  offscreen, audited and painted in three theme packs.
* `TestTheTerminalUIDrawsOnASimulatedTerminal` — the real terminal-ui
  loop on uitest's terminal in memory: typing, Enter, Ctrl+G, Escape.
* `TestTheSocketIsOursAlone` — mode 0600, a second daemon refused, our own
  user let in by the system's record of the peer.
