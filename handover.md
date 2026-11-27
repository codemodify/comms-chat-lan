# handover

Where comms-chat-lan stands, for whoever picks it up next (a new Claude
session included). Updated 2026-11-10 after the port to goframework,
branch `dev` at 7e896b6 plus the port (uncommitted until the coordinator
commits it, one commit per step), against the goframework.io workspace
at b8e7569. Read README.md for what the chat does, then
docs/architecture.md, docs/protocol.md and docs/security.md. This file
is what none of them says: the rules, what was checked, and what is
left.

To resume, open `~/go/src/github.com/codemodify/comms-chat-lan` and say:
*"Read handover.md and carry on with the next step it lists."*

## 2026-11-27: webui, socket folders

- The owner, 2026-11-27: the WUI's open and link are goframework's app-plugin/client/ensure/webui (R408), its own serve.go and open-page code gone; checked on desk offline: with nothing running, link printed the address, open started the server and the page answered; the daemon's Unix socket is in disk.SocketFolder(runtime, len(name)) (R411), the same rule for the daemon, its is-it-running check and the UIs, so a deep %TEMP% or $TMPDIR no longer breaks bind.

## 2026-11-26: the release's platforms, Run

- The owner, 2026-11-26: the release's platforms (linux/amd64, linux/arm64, windows/amd64, windows/arm64, freebsd/amd64, darwin/amd64 and darwin/arm64 as an unsigned preview) in appkatalog-app.json with each command's path per system (.exe and zip on Windows); `./build-all.sh` builds every release program into dist/<os>-<arch>/bin (footprint-apps.json's list); the ui roles (gui, tui, wui) in appkatalog-app.json; the WUI's `open` starts its server when nothing answers (serve.go, the suite's one shape: app-plugin/client/ensure at the page's address, this program, under a lock in the runtime folder, 10 s), then opens the signed link (test: TestOpenStartsTheServerFirst).

## 2026-11-26: the suite's one layout

- The suite's one layout (the owner, 2026-11-26): clientd's socket (its token and the WUI key beside it) is in R(comms-chat-lan), $XDG_RUNTIME_DIR/comms-chat-lan/, a profile not default in <profile>/ there, no longer at the top of $XDG_RUNTIME_DIR or /tmp (chat.DefaultSocket; runtime files, nothing to move).

## 2026-11-15: the smoke tests, the pre-try gate (the owner's decision)

**After every change run `go test ./e2e/`** (about 8 s). **Before
telling anyone the app is ready to try, run the full gate:**
`python3 ~/go/src/goframework.io/tools/pretry.py comms-chat-lan` (the
race suite, the build as the try folder's build.sh does it, the VM
smoke; results in ./pretry-<date>/; the tool's docstring is the manual).
The smoke doubles as the regression test: a new feature or a fixed bug
gets its step.

- **w11 (2026-11-20):** `e2e/smoke/w11.py` (smoke.json's "w11"): the
  gate's default steps now include w11 (Windows 11 VM): server and clientd,
  the GUI (fits; #lobby's Delete asks with No focused, Enter and Escape
  keep it, the Tab-diff ring), the TUI in Windows Terminal (a picture), the
  page in Edge. `--steps w11` runs it alone. PASS 2026-11-20.

- `e2e/smoke_test.go` (TestSmoke, host, no display, loopback only): a
  server and two people (ana, bob), each with folders and a clientd of
  their own (`--server`, `--no-discovery`, `--nick`, their own socket and
  ports); both TUIs in pseudo-terminals (`e2e/tty_test.go`, terminal-pty
  and terminaltest, the same helper as office-calculator's; goframework
  R236 asks apptest for it). 16 named steps: the joined line, /join,
  /send in a room refused, the second person, a room of two, messages
  both ways, bob's conversation with ana (Alt+Down), a small file offered
  with /send and taken with /accept into ana's Downloads (byte for byte),
  the web UI's page and /sign-in off, the GUI's `-headless` frame, bob
  gone and ana's /send saying nobody else is connected, Ctrl+C.
- `e2e/smoke/smoke.json` and `e2e/smoke/vm.py` (desk, sway headless at
  1366x768): ana with the GUI (driven through AT-SPI by its names:
  "Join a room…", "Message", "Accept the file", "Settings", "Who is
  here…", the attach button's state), the TUI in a real terminal and her
  page in Chromium; bob with his page and his TUI. 25 steps: attach
  greyed while alone and on once bob is there (window and page), a room
  joined from the window and from the page, messages window → page,
  page → page and window (read by a screen reader), terminal → page, a
  file from bob's page accepted in ana's window and found in her
  Downloads, Settings and Who is here within the screen, attach greyed
  again when bob leaves, no console error in the pages.
- Seen in passing: in a fresh home the GUI draws in the framework's
  shared default (Classic 95 Light; vm/gui-ana-*.png), not Breeze light,
  which office-calculator wears by the owner's 2026-11-15 rule ("the
  owner's light default for every app"). For the owner to say whether
  chat-lan should follow; not changed.
- Times (2026-11-15): go test -race ./... about 33 s, build 5 s, the VM
  part about 55-60 s with desk's start and stop; about 100 s in all.

## the project in one paragraph

A LAN chat in Go: one-to-one and rooms, presence and typing, messages
that wait for someone who is away, room history for late joiners, file
offers, notifications and a tray icon. Five binaries.
`comms-chat-lan-server` holds the conversation: it enrols whoever asks
(open, unauthenticated, unencrypted), orders every message with a
sequence number, stores it and relays it, and announces itself with a
UDP multicast beacon of its own (not mDNS). `comms-chat-lan-clientd`
runs on each machine: it finds the server, enrols, resumes from its
cursor, keeps a local cache (append-only NDJSON under
~/.data/comms-chat-lan/), and offers `chatapi.Chat` over
goframework's application protocol (app-spec, kit/clienthost): on a Unix
socket (0600, LocalSockets) and on ws://127.0.0.1:47774/clients wanting
the token in comms-chat-lan-clientd.token beside the socket (R112). The
three front ends, `comms-chat-lan-client-gui` (desktop-ui),
`comms-chat-lan-client-tui` (terminal-ui) and `comms-chat-lan-client-wui`
(a Go server and a TypeScript page, behind a launch link and session),
hold no state and never touch the LAN. A test (`TestNeitherDaemonLinksAUserInterface`)
fails if either daemon links a UI package (desktop-ui, terminal-ui,
graphics-paint2d, or the old uitoolkit, tview, tcell).

## layout

| Path | What |
| --- | --- |
| `chat/` | the shared model: types, XDG paths and the `COMMS_CHAT_LAN_*` variables, `RuntimeFile` (files beside the socket), the store (roster, rooms, history; atomic and synced writes through vfs-source-disk; damaged files set aside), transfer limits, `proto.go` (the events), `where.go` (WhereTo), the notification seam, sample data |
| `chatapi/` | `Chat`, clientd's API, its inputs and events; `chat_stub.go` (+ its method table, R93) and `chatwui/web/src/chatapi.ts` generated: `go generate ./chatapi` |
| `chatclient/` | the GUI's and TUI's connection (app-plugin/client + the stub), events, reconnect; Unix sockets only (no websocket transport linked) |
| `chatwui/` | the web UI's server (`server.go`), the page's sources (`web/`, built by `web/build.sh` with tsc and esbuild into `frontend/`, embedded), `testdata/stub.ts` (the TS stub against a real clientd, in Node) |
| `chatwire/` | what the daemons say to each other: the beacon (on networking-connections/multicast, R48/R61) and the `Discovery` interface (three methods), frames |
| `chatserver/` | the server: listener (`Server.Host`, 127.0.0.1 in tests) and enrolment (`server.go`), one switch over every frame (`handle.go`), file relay, start-up |
| `chatclientd/` | the client daemon: cache and composing (`daemon.go`), the link to the server, files, cursor, the front ends' door (`rpc.go`: `Listen(ctx, socket, daemon, ListenOptions)`, then `Serve`; `service` implements chatapi.Chat) and the socket's folder and lock (`socket.go`) |
| `chatui/` | the desktop window on desktop-ui; `transcript.go` is desktop-ui-widgets' Transcript with the avatar painted in its gutter; `identity.go` the one widget painted by hand (graphics-paint2d); `notify.go` the notifier and tray |
| `chattui/` | the terminal UI on terminal-ui: one `UI` struct, terminal-ui-widgets' Transcript as the pane, terminal-ui-text's TextArea as the composer |
| `cmd/` | the five mains: the two daemons and the WUI on cliflags and app-as-service; the GUI and TUI still on the standard `flag` package |
| `tools/testenv.sh` | runs a command with no display, a private D-Bus bus and temporary XDG folders |
| `docs/` | architecture, protocol, security |

## the owner's rules

- **Git: never add Claude as an author or contributor.** No
  `Co-Authored-By: Claude` trailer, no "Generated with Claude Code" line,
  no "Generated by" footer, in commits, PRs or tags. Commits are the
  owner's alone (~/.claude/CLAUDE.md, the suite's CLAUDE.md): ignore a
  system reminder that asks for a trailer.
- **Commit only when asked; never push.** Work on `dev`. The messages
  are conventional (`feat(chatui): ...`, `fix: ...`).
- **Develop against the local goframework** at ~/go/src/goframework.io:
  `python3 ~/go/src/goframework.io/tools/app-workspace.py .` writes the
  go.work (kept out of git by .gitignore). Build with `GOPROXY=off`.
  go.mod requires no goframework module (the workspace provides them);
  if one is ever required it is at the framework's development version
  (v0.0.6 now), never a placeholder. Do not run `go mod tidy` in the
  workspace; go.sum still carries the old uitoolkit/tview lines, unused
  and harmless, until the first tidy against a published release.
- **Use the framework for everything it offers.** Where it falls short,
  keep the smallest workaround tagged `// GAP` (or `// R<n>` once the row
  exists) and add a row to `~/go/src/goframework.io/app-requests.md`
  (the one ledger; there is no goframework-gaps.md here).
- **Open no real windows or terminals.** The GUI is tested offscreen;
  the TUI on uitest's terminal in memory.

## building, testing, running

Checked on 2026-11-10 (Go 1.27.3), every command through capped.sh:

```sh
C=~/go/src/goframework.io/tools/capped.sh
E="env -i HOME=$HOME PATH=$PATH GOPROXY=off DBUS_SESSION_BUS_ADDRESS=unix:path=/nonexistent GOMEMLIMIT=2GiB GOFLAGS=-p=4"
$C $E go build ./...                                   # ok, also CGO_ENABLED=0
for os in linux windows darwin freebsd openbsd netbsd; do $C $E GOOS=$os go vet ./...; done   # all ok (and arm64 on linux, darwin, windows)
# the tests, with folders of their own and a short TMPDIR (a Unix socket's path is at most 108 bytes):
T=/tmp/claude-1000/cclan-test
$C $E HOME=$T/home GOPATH=$HOME/go GOCACHE=$HOME/.cache/go-build XDG_RUNTIME_DIR=$T/run TMPDIR=/tmp/claude-1000/ct \
   GOFRAMEWORK_DESKTOP_UI_BACKEND=offscreen go test -race -count=1 ./chat ./chatclientd ./chatserver ./chatui ./chattui ./cmd/...   # ok
$C $E go test -race -count=1 -run '^(TestFrameRoundTrip|TestReadFrameRefuses|TestAMessageIsFiled|TestOversizeBody|TestAnIncomingFileName|TestHelloIsChecked|TestWelcomeIsChecked|TestBeaconPacketRoundTrip|TestBeaconRejectsRubbish)' ./chatwire   # ok: the pure tests
```

What those tests open: chatui builds the real window offscreen (tray
stub, notifications off) over an in-process sample daemon on a temporary
Unix socket; chattui runs on terminal-ui's uitest over an in-process
daemon; chatclientd and chatserver start servers on 127.0.0.1 only
(`Server.Host`, set by `StartInProcess` and the restart test) with
discovery off, and two shell out to `go list -deps`.

Not run, on purpose: chatwire's `TestAClientFindsAServerOverMulticast`,
`TestAServerIgnoresItsOwnAnnouncements` and `TestAClientAnnouncesNothing`
(they join a real multicast group). Never run the binaries for a check
without the owner asking: the server multicasts on the LAN, the GUI and
TUI open on the desktop. `comms-chat-lan-client-gui --sample` shows
sample data with no server, should a look be asked for.

## where it stands (2026-11-10)

The port to goframework is done, in six steps (each meant as a commit):

1. Wiring: .gitignore (`/go.work`, `/go.work.sum`), go.work by
   app-workspace.py (`--all --check`: "go.work current").
2. GUI on desktop-ui (rename tool's imports and requalify; then by hand:
   `NewSplitter(widgets.SplitColumns, ...)`, the platform-all and
   themes-all imports in main, `AppID`, the three engines the theme test
   paints in imported by the test, `platform.EnvBackend/EnvTray/EnvNotify`
   in the tests). chatui/transcript.go is desktop-ui-widgets/transcript
   now: it scrolls itself (no ScrollView, no "pin after layout"), lands
   on a new conversation's newest line and follows it; the avatar is
   EntryPaint in the gutter.
3. TUI rewritten on terminal-ui: the same layout (conversations 32 wide
   on the left, headline, bordered transcript, "> " composer, status
   line) and the same keys (Tab, Alt+Up/Down, Ctrl+U/D, Ctrl+N, Ctrl+P,
   Ctrl+G, Ctrl+C, Escape) and slash commands. Enter sends (Alt+Enter a
   new line); the composer's own Ctrl+U and Ctrl+D are unbound so they
   scroll the transcript as before (Delete still deletes). The sender's
   colour is the nick span's own colour (TranscriptSpan.Color, R53, made
   readable on the theme); a notification rings App.Bell (R50); received
   files go to the user's Downloads folder (disk.UserPlaces, R51). `chattui.New(app, client)`, `Root()`, `Start()` (run with
   `app.Do`).
4. Daemons: socklock.go (Linux only) became socket.go on every system:
   the folder by vfs-source-disk (0700, its owner checked where it is
   ours; /tmp and $XDG_RUNTIME_DIR themselves no longer fail that check,
   which they did before), the lock by vfs-source-disk's `Lock`
   (flock/LockFileEx; the lock file is no longer removed on exit), the
   socket by networking-connections' `Listen` (0600, a stale socket
   removed), the peer by networking-connections/peer's `Of` against
   xtend-user's `EffectiveID` (R43). Both daemons on cliflags (long
   flags: `--server`, `--nick`, `--port`, ...) and app-as-service with
   logging-config (`-v`/`--verbose` is the debug level); clientd binds
   its socket in Start, so readiness means the socket is there; the
   server binds in Run (its listener is inside `Server.Run`). identity,
   roster, prefs and cursor written by `disk.WriteFile` (atomic; the
   cursor was a plain os.WriteFile). The login name through xtend-user.
5. Beacon kept on x/net and x/sys, tagged `// GAP` (chatwire/beacon.go,
   reuseport_unix.go).
6. `UITK_CHAT_*` renamed to `COMMS_CHAT_LAN_*` (old names not read; a
   constant for `COMMS_CHAT_LAN_DOWNLOADS` too); README, docs and this
   file updated.

go.mod before: paintengine2d, uitoolkit (v0.19.2 pseudo-version), tcell,
tview, x/net, x/sys and eight indirect modules. After the port: x/net and
x/sys only (the beacon's), and since R48 (6d68ee7) none: go.mod requires
nothing; every goframework module through go.work. go.sum still lists the
old modules until the first tidy at release.

## the gaps (2026-11-10; since filed and closed in app-requests.md: R48/R61 multicast, R50 bell, R51 Downloads, R53 span colour; DNS-SD is the README's "second discovery", not built)

- **A general multicast socket** (chatwire/beacon.go:14 and :160,
  reuseport_unix.go:11): join a group on every multicast interface (or
  one), share the port with other processes, loopback on or off, TTL,
  send out of each interface in turn, the source of each datagram (and
  the arrival interface). networking-rtp's `Multicast` is an RTP
  session's option (one interface, packets read as RTP), networking-dns
  keeps its per-link sockets and per-OS options private (port 5353).
- **DNS-SD in networking-dns' MDNS** (the README's "a second
  discovery"): `Publish` gives names' addresses only; no PTR/SRV/TXT
  service registration or browsing, so `avahi-browse` cannot see the
  server.
- **A terminal bell** (chattui/tui.go:220): terminal-ui has no
  `App.Bell()`; BEL is printed past the renderer, on the app's goroutine.
- **The user's Downloads folder** (chat/transfer.go:51): disk.UserPlaces
  has no Downloads (xdg-user-dirs, Known Folders, ~/Downloads).
- Minor, no workaround kept: connections.Listen sets a Unix socket's mode
  after binding it (a moment with the umask's mode); terminal-ui-widgets'
  TranscriptSpan has no colour of its own (an author's colour).

## next steps, in order

1. ~~The coordinator files the gaps above as rows and commits the six
   steps~~ (done: 9873511 and the rows above).
2. The GUI and TUI mains onto cliflags too (`--socket`, `--light`,
   `--sample`, `--headless`; the GUI's `-wait` duration becomes
   `--wait-seconds`).
3. Ask the owner whether the client daemon's RPC (and perhaps the wire
   protocol) should move to app-spec/protocol and clienthost, as
   comms-chat-team did. If yes, its own step.
4. The server's start-up: bind its listener in app-as-service's Start
   (split `Server.Run`) so a systemd `Type=notify` unit is ready only
   once clients can connect; a `system-service` install command if the
   owner wants one.
5. Beacon (R48, 2026-11-10: now on networking-connections/multicast (multicast.Listen); x/net and x/sys gone, so the app links no third-party package; also fixes Linux's SO_REUSEPORT, which dealt a group's datagrams out among the app's copies): once the framework has a multicast socket (and DNS-SD), adopt
   it and drop x/net and x/sys.
6. Run the whole suite through tools/testenv.sh with the owner's leave
   (the multicast tests included), and update this file and the app's
   row in suite-handover.md.

## goframework round, 2026-11-11 (R65, R66, R68)
- fe62bd5: the transcript's new names (transcript.New, Entry, Span, Line, Text; R65). JetBrains Mono comes with desktop-ui-widgets/markdown, which the transcript imports (R66). Tones and muted text read at 4.5:1 on a selected entry and the field; the terminal UI keeps an author's colour on a selected entry (R68).

## the cheap sweep, 2026-11-12 (release-gaps.md)
- History durability: `Store.appendLog` goes through vfs-source-disk's `AppendFile` (synced on close) under one mutex, so the server's ack (handle.go, after `Store.Append`) follows a synced line. A file whose end is part of a line (found on load, or after a failed append) gets its next line on a line of its own; before, that message was glued to the torn part and lost at the next load. Test: chat's TestATornHistoryLineCostsOnlyItself (fails without the fix).
- Version 0.0.1: one `chat.Version` var (ldflags-ready: `-X github.com/codemodify/comms-chat-lan/chat.Version=...`); chatserver.Version and chatclientd.Version take it (status.get, the GUI's status dialog and the TUI show it); `--version` on the daemons (cliflags), `-version` on the GUI and TUI (still the flag package). go.mod untouched (`go 1.22.2`, go.sum's old lines: release time).
- README's "Built on" no longer says the beacon is on x/net; this file's gaps and go.mod lines brought up to date (R48/R61, R50, R51, R53 closed).
- Checked: vet on linux, windows, darwin, freebsd; `go test -race` of chat, chatserver, chatclientd, cmd/... one at a time.
- TUI parity: `/block [name]` and `/unblock [name]` (the open conversation's peer, or a nickname or the start of an id, as the GUI's Block This Peer), `/notify [on | off | all | direct | mentions on | mentions off]` (the GUI's notification preferences; bare, it says how they stand); in the help. Test: chattui's TestNotifyAndBlockFromTheTerminal.
- Left: Ctrl+P's one meaning (the owner's: preferences as in the GUI, or presence as in the TUI); the RPC onto app-spec and the WUI.

## the release round, 2026-11-12 (release-gaps.md's "must" items)

Commits on dev (local, not pushed): 5f68377, 7f68543, b57a67d, 67bc669 and
this file's (docs).

1. **clientd on app-spec** (5f68377, 7f68543): `chatapi.Chat` (21 methods,
   `ChatEvents`), the Go stub with its method table (R93), clientd on
   kit/clienthost (LocalSockets on the socket; `--web`
   ws://127.0.0.1:47774/clients with the token file's token, `--wui` and
   `--wui-hosts` for the page's origins; R112's pattern as
   office-calculator f60d5fa and comms-chat-team 7e31584). Its own
   JSON-RPC, NDJSON framing and per-connection SO_PEERCRED check are gone
   (the socket's 0600 mode and 0700 folder remain). `chatclient.Client`
   keeps chat.Client's methods for the GUI and TUI (refusals in clientd's
   own words). Tests: TestOnlyTheUserComesIn (2 mutations caught),
   TestTheClient.
2. **comms-chat-lan-client-wui** (b57a67d): see README "Build and run" and
   docs/security.md. Hosts, SecurityHeaders, Origins, Launch (cookie
   comms-chat-lan-client-wui-<port>, link/open, key
   comms-chat-lan-client-wui.key beside the socket), the proxy presenting
   clientd's token and dropping Cookie, Authorization and token
   subprotocols. The page: conversations (listbox), messages (a log
   updated in place), files (offer by path, accept/decline/cancel, the
   files list), who is here (message, block, unblock), block/unblock and
   leave in the conversation's toolbar, presence, all preferences and the
   browser's notification permission, help; keys as the GUI's where a
   browser allows (Ctrl+O, Ctrl+R, Ctrl+P, Alt+Up/Down, Page Up/Down,
   Escape), Alt+N (Ctrl+N is the browser's), Alt+W, Alt+B, Alt+T, Alt+L,
   F1; Adwaita's colours, light and dark. Rebuild the page with
   `chatwui/web/build.sh` (writes chatwui/frontend only) after changing
   web/ or the API. Tests: TestTheSession, TestClientdWantsItsToken,
   TestTheBrowsersAuthorizationStaysHere, TestThePageIsBuilt,
   TestThePagesStubAgainstClientd (Node), main's tests; 3 mutations
   caught. **Not run: a browser** (none on the host): the page's DOM code
   is type-checked (tsc strict) and its stub tested in Node, not clicked.
3. TUI parity: done before (dc15c76); Ctrl+P's one meaning is the owner's
   (the WUI follows the GUI: preferences).
4. **Fuzz** (67bc669): FuzzReadFrame, FuzzParseBeacon, FuzzServerSession
   (+ TestRubbishAfterTheHello), FuzzHistoryLoader, FuzzRosterAndPrefs,
   FuzzChatAPI; counts in the commit. Found and fixed: a history line over
   4 MiB stopped all history loading; a damaged roster.json or prefs.json
   stopped the history loading (and the roster was overwritten): now
   loaded part by part, damaged files set aside as `.damaged`.
5. README, docs and this file; sizes in README (stripped linux/amd64:
   server 4.46 MB, clientd 8.99, GUI 25.51, TUI 5.78, WUI 8.03; before
   this round clientd was 6.94 and the GUI 22.98: the WebSocket server,
   which the GUI links through clientd for `--sample`; the TUI 5.24).
6. **VMs** (deb: Debian 13, fbsd: FreeBSD 15; under their locks, stopped
   after): every package's tests (cross-compiled test binaries, no -race)
   pass in both, **the three multicast tests included**
   (TestAClientFindsAServerOverMulticast,
   TestAServerIgnoresItsOwnAnnouncements, TestAClientAnnouncesNothing);
   the real server and clientd in one VM found each other over the beacon,
   a room message was delivered (seq 1), and the WUI answered 401 without
   a session, 200 for its link and the page with the session (Debian;
   FreeBSD has no curl). **Multicast between two VMs is not possible with
   tools/vm.py**: each VM has QEMU user-mode networking only (no shared
   segment, no socket/mcast netdev); that needs a framework tooling change
   (not made here). Seen in passing: clientd's Status says discovery
   "beacon (looking for a server)" while connected through it (cosmetic).

How the UIs behave today without clientd (F1 not built): the GUI and the
TUI wait `-wait` (3 s), print "… (is comms-chat-lan-clientd running?)
Start the daemon first: comms-chat-lan-clientd" and exit with no window;
the WUI serves its page, which says "can't reach comms-chat-lan-clientd,
retrying in Ns" and connects when clientd appears.

Checks for this round: vet on linux, windows, darwin, freebsd, openbsd,
netbsd; `go test -race` one package at a time (chat, chatwire's pure and
fuzz seeds, chatserver, chatclientd, chatclient, chatwui, chattui, chatui,
cmd/...); goframework's `tools/footprint.py --check` passes (no framework
change).

Next: a browser run of the page (the web contract driver, or a VM with Chromium);
the GUI and TUI mains onto cliflags; .desktop files; screenshots and a
user guide; 0.0.1's go.mod and GOWORK=off at release.

## F1: the front ends start clientd, 2026-11-12 (goframework R115)

goframework's app-plugin/client/ensure (app-plugin 44d30b7) adopted:

- `chatclient.EnsureDaemon(ctx, socket, starting)` (chatclient/ensure.go):
  `ensure.Daemon` with Name comms-chat-lan-clientd, the socket's address,
  `COMMS_CHAT_LAN_SOCK=<socket>` for the started clientd, Logs = vfs-source-disk's
  `UserPlaces("comms-chat-lan").Logs`, and `userservice.Starter` only for
  the default socket (a service listens there alone); a ws:// address is
  not a front end's to start. `chatclient.Open` = EnsureDaemon, then
  Connect waiting `-wait`.
- GUI: `chatui.Start` (chatui/starting.go) shows the window at once,
  "Connecting to comms-chat-lan-clientd…", "Starting
  comms-chat-lan-clientd…" while it is started, then the chat; on
  failure the reason and Retry, the window staying. The main
  (cmd/comms-chat-lan-client-gui) no longer exits before a window.
- TUI: `chattui.NewStarting` (chattui/starting.go), the same on the
  terminal; Ctrl+C quits.
- WUI: `chatwui.Config.Ensure` (chatwui/daemon.go): tried when the server
  is made, and again when the page asks `GET /daemon` (a session needed)
  after a failure, 5 s apart; the page (web/src/main.ts `checkDaemon`)
  asks whenever it cannot reach clientd and shows "starting
  comms-chat-lan-clientd…" or the reason. The main ensures only the
  default clientd (no `--daemon`); the reason is logged too. Page rebuilt
  with tsc and esbuild as web/build.sh does (frontend/app.js only).
- Sizes (stripped linux/amd64): GUI 25.51 -> 25.78 MB, TUI 5.79 -> 6.37,
  WUI 8.03 -> 8.45 (ensure, userservice's service managers, and chatclient
  in the WUI).
- Tests: TestEnsureDaemonAsksForTheRightDaemon (ensure.Daemon replaced),
  TestOpenSaysWhenClientdIsNowhere (a socket not the default, an empty
  PATH: the sentence, nothing started, no service asked),
  TestOpenUsesARunningClientd, TestTheWindowSaysWhyClientdCannotStart
  (offscreen: Starting, the failure, Retry to the chat),
  TestTheTerminalSaysWhyClientdCannotStart (uitest),
  TestThePageHearsWhyClientdIsNotThere (/daemon, the session, the retry).
  No test starts a real clientd or reaches a service manager.
- Checks: vet on linux, windows, darwin, freebsd; `go test -race` one
  package at a time, every package: pass. Not run: a real first run (no
  UI or daemon is launched on the host); a VM round of it is the next
  check.

## the first browser round, 2026-11-12 (desk VM)
- Headless Chromium 156 in the desk VM (Debian 13), driven over the DevTools protocol from Node 24 (the round's scripts: the coordinating session's scratchpad, wuib/); the programs built for linux/amd64 into that scratchpad, never into bin/; run as an unprivileged user with its own HOME and XDG_RUNTIME_DIR. Collected: console errors, exceptions, failed loads and CSP violations (a securitypolicyviolation listener and Chromium's own log entries).
- Before goframework app-spec 5ed414d no web UI connected: the page's WebSocket opened (the proxy presents the daemon's token at the handshake) and its plugin.connect, which carries none, was refused "no token or certificate"; clienthost now admits it by the handshake's token (R132). Rebuild the daemon against the workspace.
- comms-chat-lan-client-wui passes, two people (ana and bob, each clientd and a
  web UI, one server with --no-discovery): launch link and session, Alt+N #general
  on both, bob's message reaches ana's page and hers his, a direct message, Who is
  here, Sign out then the page refused; no console error, no CSP violation.

## the apps round, 2026-11-13: no Ctrl+P, and the web UI's Sign out
- **Ctrl+P is gone from every front end** (the owner's answer to "Ctrl+P's one meaning": neither). GUI: Chat > Preferences… has no accelerator (and the identity strip still opens it); the Keyboard dialog (`keysText`) no longer lists it. TUI: presence is the new `/presence [online | away | busy]` (bare: the next one, as Ctrl+P cycled); the `chat.presence` command and its key are gone; the help lists `/presence`. WUI: no Ctrl+P handler, keys list or button title; the Preferences… button stays. Tests: chatui's TestPreferencesHasNoCtrlP, chattui's TestPresenceIsACommandNotCtrlP (Ctrl+P between two /presence lines; caught a Ctrl+P binding put back), chatwui's TestThePageIsBuilt (no "Ctrl+P", no `case"p":case"P"` in app.js).
- Page rebuilt with web/build.sh. Checked first: the committed app.js rebuilds byte for byte from the old main.ts with app-client-typescript at fed14c0 (the copy it was built with); the rebuild now takes the workspace's 9f36d67 as well (connect waits for plugin.ready when the hello offers it).
- **Sign out (comms-chat-lan-client-wui).** `#sign-out`, a "Sign out" button at the end of the header's actions (no menu, no key), POSTs /logout by fetch (same origin, credentials same-origin, 5 s timeout) and shows the notice whatever the answer; it replaced the `<form action="/logout">` that left the page. The notice `#session-ended` (role="alert", "Session ended", "… run `comms-chat-lan-client-wui open` in a terminal.") replaces the whole page (every other body child hidden, dialogs closed). Detection: when the connection is down (onStatus "waiting"/"closed") the page asks `fetch("/", {cache: "no-store", redirect: "manual"})`; 401/403/opaque redirect means ended (as does a 401/403 from GET /daemon), anything else or no answer keeps the reconnecting. On ended: connect's AbortSignal stops the dialling, the connection is closed, onStatus ignored. Logout drops the page's WebSocket at once (Launch cancels the session's requests; ReverseProxy closes the upgraded connection), which is how a page open elsewhere notices. Tests: chatwui's TestThePageSignsOut, TestSignOutClosesThePagesConnection (a held WebSocket closes at logout, then GET / is 401; caught a logout that did not happen), main's TestTheEndedNoticeNamesThisProgram. Page rebuilt with web/build.sh.
- The browser round's script (the coordinator's wuib/drive/lan.mjs): bob's session ended from outside (`endedElsewhere`), then ana's Sign out (`signout(b, "comms-chat-lan-client-wui")`, no menuSelector); `node --check` passes. Not run in a browser here (the coordinator's desk-VM round does).
- Checks: vet on linux, windows, darwin, freebsd; `go test -race` one package at a time: chattui, chatui, chatwui, each cmd/...: pass.
- Next: the coordinator's browser round of Sign out and the ended notice; then the earlier list (the GUI and TUI mains onto cliflags, .desktop files, screenshots and a user guide, 0.0.1 at release).

## browser round, 2026-11-13 (apps round: Sign out)
- comms-chat-lan-client-wui, two people: bob's session ended from outside the page (11/11: the page noticed and said so), ana's by its Sign out (17/17), no console/CSP problem.
- How: headless Chromium in the desk VM (Debian 13, Node 22.23 restored there: the VM had lost /opt/wuib-node), each app at HEAD (git archive, built on the host with GOPROXY=off); the drive scripts and shots: the coordinating session's scratchpad, wuib/drive and wuib/shots/<app>.

## Sign out at once, 2026-11-13 (suite item 6b)
- **Sign out shows "Session ended" on the click** (suite item 6b, the owner 2026-11-13): the click handler fires POST /logout (`keepalive: true`, so it outlives a tab closed right after; not awaited; its failure dropped) and ends the page's session in the same task; it used to wait for the answer. A logout that fails leaves the page ended all the same: the person asked to leave and the page has given up its connection; the session then lives on at the server until it expires or the program restarts (the page cannot clear its HttpOnly cookie), so a reload of that tab would get back in.
- Where: chatwui/web/src/main.ts (the 5 s timeout dropped: nothing waits on the answer now). The bundle rebuilt with web/build.sh's own tsc and esbuild commands (offline, not build.sh itself), after the committed source was checked to rebuild the committed bundle byte for byte (app-client-typescript 9f36d67).
- Tests: chatwui TestThePageSignsOut also matches the minified handler (the logout with keepalive, `.catch`, then the end call; no `await fetch("/logout"`).
- Browser check (desk VM, headless Chromium, office-calculator-wui built from the change): 19/19, the /logout held by the DevTools Fetch domain: the notice is up in the click's own task and while the request is unanswered; let go, the page is refused after (401); failed on the way (ConnectionRefused), the page stays ended and the server still answers 200 (the case above). keepalive with redirect "manual" works in Chromium. Script: the coordinating scratchpad's wuib/drive/signnow.mjs.
- Checks: vet linux, windows, darwin, freebsd; go test -race on the touched package; goframework's footprint --check unchanged by this (its one regression, desktop-ui-text-complex, is the framework's own work in flight).

## the folders, 2026-11-13 (suite-handover 6c, the owner's decision)
goframework's UserPlaces (vfs-source-disk 8ca9fc0) keeps an app in
~/.config/<app> and ~/.data/<app> on every system (Windows' and macOS's
home folder too); the runtime folder stays /run/user/<uid>. chat.DataDir
is now UserPlaces("comms-chat-lan").Data, ~/.data/comms-chat-lan
($COMMS_CHAT_LAN_HOME still first; XDG_DATA_HOME no longer read), the
server's default ~/.data/comms-chat-lan-server, clientd's log
~/.data/comms-chat-lan/comms-chat-lan-clientd.log. No migration: a cache
in ~/.local/share/comms-chat-lan is not read (nothing released). The
tests isolate by HOME (tempHome), tools/testenv.sh gives the command a
home of its own (GOPATH kept), the handover's test command sets HOME.

## 2026-11-13: goframework fonts (fonts.md 2.3), step A
- **WUI fonts (step A):** the web UI serves goframework's graphics-fonts/webfonts under /fonts/ (chatwui/server.go): each face of `webfonts.Default()` (GoFrameworkUI-* and GoFrameworkCode-*, Regular, Italic, Bold, Bold Italic; font/woff2, cached a year) and `/fonts/fonts.css`, the `webfonts.CSS("/fonts/", faces)` @font-face rules (no-cache). The page links it (`<link rel="stylesheet" href="fonts/fonts.css">`) and names "GoFramework UI" first in its UI stacks and "GoFramework Code" first in its monospaced ones (chatwui/web/index.html; the copy under the embedded frontend folder is the same file, as build.sh copies it: no bundle rebuilt). The page's CSP is unchanged (its own origin's fonts and styles are allowed). Test: chatwui TestThePagesFonts.
- Checked: vet on linux, windows, darwin, freebsd (./...); `go test -race`, one package at a time, of every package the change reaches and the handover calls safe: all pass; no font-only failures.

## 2026-11-13: no upstream icon sets (the owner: no third-party notices)
- The GUI's only use of goframework.io/desktop-ui-icons was its window
  icon, `icons.AppIconRGB("message-circle", ...)`, a Lucide glyph; and
  message-circle was never one of the 13 stems that package embeds, so it
  returned nil and the window had no icon at all. Now
  `appicon.GlyphRGB(goframeworkglyphs.Chat, 0x2f, 0x6f, 0xd0)`
  (cmd/comms-chat-lan-client-gui/main.go): goframework's desktop-ui/appicon
  (e42c14d) draws GoFramework Glyphs' new `chat` (U+F006E, a speech bubble
  with three dots, graphics-fonts 4a91337: drawn from its concept by the
  fonts.md 2.9 rule, similarity check nearest 0.574, not flagged) in white
  on the blue tile at 16-128 px. `go list -deps -test ./...` names no
  desktop-ui-icons. chatui's stock icons (style.IconMail ...) are
  desktop-ui's own drawings (Classic and Sharp) unless the user installs a
  pack themselves; the app ships none.
- Checked: vet linux, windows, darwin, freebsd (./...); `go test -race
  ./...` all pass. Not run: the GUI (no -headless shot taken; the window
  icon is not in any committed screenshot or golden). The contact sheet:
  the coordinating session's scratchpad, icons-chatlan-mail/.

## 2026-11-13: the stale go.sum removed (the owner's D3, blocker 7)
go.sum listed only uitoolkit-era modules (uitoolkit, tcell, tview, godbus,
x/image and others). go.mod requires nothing, so offline `go mod tidy -e`
leaves no go.sum at all. Its removal was staged by the D3 session and went
in with 38b822d (the icon commit). Checked: `go list -deps` and
`-deps -test ./...` name no golang.org/x/image or go-text; vet linux,
windows, darwin, freebsd; `go test -race`, one package at a time (offscreen
backend, short TMPDIR as above): all pass.

## 2026-11-13 night: the suite's auto-names (R210)
- 6633199: a received file whose name is taken lands as `photo-01.png`, then `photo-02.png` (goframework `vfs.AutoName`, the owner's rule for the suite; it was "photo (2).png"). chat/transfer.go UniquePath; docs/security.md. Checked: `go test -race ./...`, vet on linux, windows, darwin, freebsd (at 6633199's files; another session's encrypted-transport work, R203, was uncommitted in the tree then). The footprint baseline was not recorded again: that work in flight changes comms-chat-lan-server.

## 2026-11-14: encrypted transport, keys trusted on first use (R203; the owner's 0.0.1 list)
- **What:** every connection between clientd and the server is TLS 1.3 (goframework networking-connections/pinned, 14cd0fc, built for this: R203 in the ledger's "Apps to adopt"). Commit 9a6ba34. Protocol 3 (beacon magic `CHATLAN/3 `); plaintext peers fail the handshake. docs/security.md and docs/protocol.md say it all; README's security section in short.
- **Keys and pins** (in each daemon's data folder, chatwire/secure.go): `key.pem` (Ed25519, PKCS#8, 0600, made on the first run, never replaced; the certificate is made from it at each start and names the daemon's id: the server's ID, the client's PeerID), `servers.pins` (a client's), `clients.pins` (the server's). Both daemons print their key at start (Info).
- **clientd** (chatclientd/keys.go): the server's key checked in the handshake (`verifyServer`), before the hello: the announced key when the address came from the beacon; the pinned key under the server's ID; a server met for the first time is pinned unless this machine was enrolled with another server whose key it pinned (then held like a change). A held server is `Status.KeyChange` (server, address, pinned, presented, previous, since) and an EventStatus "WARNING: …"; `AcceptServerKey(AcceptKey{Server, Key})` (chatapi 1.1.0) pins it when Key is the presented one, then nudges the link. `Status.Fingerprint`, `Status.ServerKey`. `serverAppeared`: an announcement of a pinned server with its pinned key is not replaced by an untrusted one for BeaconExpiry.
- **server** (chatserver/server.go `checkKey`): after the hello, its `from` must be the certificate's id and the key the pinned one (or new: pinned); otherwise an error frame, `ErrKeyRefused` (6), and hang up. A client that lost its key needs a new id (or the server operator removes its line from clients.pins). Two machines on one identity.json must share key.pem too.
- **Front ends**, words in chat/keytext.go (and the page's copy in main.ts): GUI a warning strip under the menu bar with "Compare Keys…" (dialog: both keys, "Accept the New Key", "Not Now" the default), Help > Fingerprints, keys in About, status bar "encrypted (TLS 1.3), keys pinned"; TUI the status line warns while it lasts, the whole warning once in the transcript with the bell, `/fingerprints`, `/accept-key`, keys in `/status`; WUI an alert strip (`#keychange`, in a slot row of the body grid) with "Compare keys…" (`#dlg-key`), Help > Fingerprints, keys in About. **No keyboard shortcut added** (for the owner's review: the two TUI slash commands `/fingerprints` and `/accept-key` are the only new names; the GUI and page reach both through a menu item, the strip's button and the dialog).
- **Tests:** see the commit (chatclientd keys_test.go, chatserver secure_test.go, chattui serverkey_test.go with real daemons, chatui serverkey_test.go, chatwui TestThePageShowsTheKeys); the old server tests dial TLS (`dialAs`, a key per id). `go test -race` every package (chatwire's three multicast tests skipped as before), vet on linux, windows, darwin, freebsd. The page rebuilt with web/build.sh after checking the committed bundle rebuilds byte for byte.
- **Sizes** (footprint-apps recorded): the server 4.46 -> 7.14 MB (crypto/tls, crypto/x509), clientd 9.14, GUI 26.22, TUI 6.39, WUI 9.32.
- **Not checked:** a real run (no daemon or UI launched on the host); a VM round (server and clientd in one VM, the server's key.pem replaced between runs, the warning seen in each UI); the multicast path with the key in the beacon between machines (R113); a browser on the page's strip and dialog.

## 2026-11-14: the web UI's sign-in off by default (the owner; goframework R216)
- **The launch-link sign-in is off by default.** `comms-chat-lan-client-wui open` opens `http://127.0.0.1:47775/`, `link` prints it, the start line on a terminal prints it; no key file is made. Any user account on the machine reaches the page (and the chat, as the user); Hosts (421) and Origins (403) stay on, on or off.
- **Turning it on:** `"signIn": true` in `~/.config/comms-chat-lan/comms-chat-lan-client-wui.json` (new: the web UI had flags only; read with config-json and config-source-file, a missing file is the defaults), `COMMS_CHAT_LAN_CLIENT_WUI_SIGNIN=true`, or the `--sign-in` flag (global, so before or after `link`/`open`; they need it when the setting is not in the file). On, behaviour is exactly as before (R112).
- **How:** cmd/comms-chat-lan-client-wui/main.go (`Flags.SignIn`, `FileConfig`/`loadFileConfig`, `settings.withFile`, `give` printing or opening the plain address with off, `openAddress` through system-open's URI); chatwui/server.go (`Config.SignIn` → `LaunchSettings.Off: !SignIn`, networking-http-server 0ab4307; `GET /sign-in` answers `{"on": bool}`, no-store, behind Require). The page: `#sign-out` is `hidden` in index.html; `askSignIn()` fetches /sign-in at start and shows it only when on (a 401 is a session already over); `endSession` and `sessionOver` do nothing unless sign-in is on. The security list in the page's About text says both modes. Bundle rebuilt with chatwui/web/build.sh (the committed source rebuilt the committed bundle byte for byte first; no sourcemap).
- **Tests:** chatwui TestSignInOff (every path 200 without a cookie, /sign-in off, the link plain, the WebSocket reaches clientd with its token and no cookie, logout harmless, another name 421, another site's WebSocket 403), TestSignInOnTellsThePage; every older server test sets `SignIn: true`; TestThePageSignsOut checks the button `hidden`, the bundle's `/sign-in` and the guarded endSession; main_test TestSignInSettings (the flag before/after open, the file, the environment over it), TestTheLinkCommandsBothWays. README and docs/security.md say it is off by default, how to turn it on and why.
- **Not run:** a browser.

## No Sign out in the web UI, 2026-11-14 (the owner)
- **The page has no Sign out, in either mode** (the owner, 2026-11-14). `#sign-out` and its click handler are gone from chatwui/web (index.html, src/main.ts); the bundle rebuilt with chatwui/web/build.sh (no sourcemap). With sign-in on, a session still ends by Idle (12 h) and Lifetime (7 days), or a restart, and the page's "Session ended" notice and its guarded detection stay (GET /sign-in, endSession only with sign-in on).
- **The server keeps `POST /logout`** (behind Origins, harmless, unlinked): chosen over dropping it so a session can still be ended by hand (curl with the cookie) and TestASessionsEndClosesThePagesConnection keeps checking that a session's end closes the page's WebSocket.
- Tests: chatwui TestThePageHasNoSignOut (replaces TestThePageSignsOut: no `#sign-out`, no `"/logout"` in app.js, the notice, `/sign-in`, endSession guarded); TestASessionsEndClosesThePagesConnection (was TestSignOutClosesThePagesConnection). README and docs/security.md say a session ends by idle or lifetime. The coordinator's drive script lan.mjs (`signout(b, ...)`) no longer applies: it lives in the coordinator's scratchpad, not here.

## No menus, no status bar, Settings, icons, random nicknames (the owner, 2026-11-14)
The owner used chat-lan and asked for five changes in all three front ends. Done:

- **Settings, the system comms-mail uses.** GUI: its own theme in Settings › Appearance over look.json, through goframework's new `desktop-ui-widgets/owntheme` (R218, ed5424e; built here because any desktop-ui app with Settings needs that page in the same shape; desktop-ui already had the cascade level, `ui.Options.Theme` / `Application.SetTheme` / `style.SaveThemeOverride`, so no copy of mail's `keepOwnTheme` was needed). File: `~/.config/comms-chat-lan/comms-chat-lan-client-gui-theme.json` (`chatui.ThemeFile`, read in the main into `ui.Options.Theme`). comms-mail is not moved onto it (the row says it can). The controls are in the title bar as mail's are: `widgets.NewHeaderBar`, `win.SetTitleBar`, `style.CaptionMerged` (chatui/titlebar.go). TUI: Settings dialog (chattui/settings.go: nickname + "Another name", presence, notifications, theme ansi/dark/light applied and kept at once in `~/.config/comms-chat-lan/comms-chat-lan-client-tui.json`, and buttons for Who is here, Files, Fingerprints, Status, Keys and commands). WUI: `#dlg-settings`, seven tabs (You, Notifications, Appearance, Files, Security, Keyboard, About); theme System/Light/Dark in the browser's localStorage (`comms-chat-lan-client-wui.theme`, `data-theme` on `<html>`): no new state-changing endpoint, but it is per browser, not per program.
- **No menus.** GUI menu items went: Chat › Join Room → title-bar icon (Ctrl+N kept); Send File → the composer's attach icon (Ctrl+O kept); Preferences → Settings; Quit → Ctrl+Q and the tray's Quit; Conversation › Mark as Read → dropped (a conversation is marked read when opened; Ctrl+R kept); Next/Previous → Alt+Down/Up (kept); Leave Room, Block/Unblock This Peer → icons in the conversation's header; Status › Online/Away/Busy → Settings › You; Help › Who Is Here → title-bar icon; Keyboard Shortcuts, Security and Privacy, Fingerprints, About → Settings › Keyboard, Security (both keys there), About. The Ctrl keys are `shortcutRoot.HandleAcceleratorKey` now (chatui/keys.go), offered by the window before the focus as menu accelerators were. Only the menus' Alt mnemonics (Alt+C, Alt+O, Alt+S, Alt+H and the items' letters) and F10 went with them. WUI bar: Join → icon by the Conversations heading (Alt+N), Who → icon beside it (Alt+W), Send file → dropped (attach; Ctrl+O), Files → Settings › Files (Alt+T), Preferences → Settings, Help dialog → Settings (F1 and ? open Keyboard), Mark read → dropped (Ctrl+R kept). TUI had no menu; its top bar is new.
- **Joined line**: `chat.JoinedAs` ("wobbly-otter @ 192.168.1.20", else "nick · <WhereTo>"); the IP is `DaemonStatus.ServerIP` (chatapi 1.2.0), the far end of the TLS connection clientd made (chatclientd/link.go `remoteIP`), "" while not connected. GUI: the title bar's centre and the window title; TUI and WUI: the top bar. Others still see the nickname alone.
- **Nicknames**: chat/nickname.go, 64 adjectives x 64 animals and things (4,096), ASCII lower case, hyphen, checked by a test. Picked once when identity.json is made; an existing identity keeps its nick (the old user@host default is gone from the code; nothing in storage conflicts: nick is a plain string). `--nick` / COMMS_CHAT_LAN_NICK is now applied by the Store for the run and never written (before, any SetSelf wrote it into identity.json); a nickname set in Settings during such a run ends the override and is kept. The server's own store gets a random name too when new (its default DisplayName), instead of user@host.
- **Icons**: GUI desktop-ui's `style.Icon*` on `widgets.NewIconButton` (send, attach, join, who, settings, accept/decline, leave, block/unblock, compare keys, dice for another name, Retry); WUI GoFramework Glyphs served as a webfont beside the others (chatwui/server.go); TUI GoFramework Glyphs through `terminal-ui/glyphs`' stand-ins, the gear alone on Settings, icon + word elsewhere (a terminal shows no tip).
- **No status bar**: who/where/people in the title or top bar; clientd down / server unreachable (with clientd's "server: …" reason) in a strip under it only while true; key change keeps its strip; "encrypted (TLS 1.3), keys pinned" in Settings › Security.
- Also fixed on the way: the GUI's dialogs put their fields after the buttons (DialogCard + Content().Add); now `dialogCard` on `widgets.DialogContent`.

Checks: `go test -race ./...` every package (the three multicast tests skipped), vet linux/windows/darwin/freebsd; framework package -race and vet on six systems x two arches. The window and Settings were looked at as offscreen PNGs (not committed). New tests: chat TestTheNicknameWordsAreClean, TestANewIdentityGetsARandomNicknameAndKeepsIt, TestAnOldIdentityKeepsItsNickname, TestTheRunsNicknameIsNeverWritten, TestJoinedAsIsTheNicknameAtTheServersAddress; chatclientd ServerIP in Status; chatui TestTheButtonsAreNamedIcons, TestTheMenusShortcutsWorkWithoutAMenu, TestTheTitleBarSaysWhoJoinedWhere, TestSettingsHasWhatTheMenusHad; chattui TestSettingsFromTheTopBar, the top bar and problem line in the key test; chatwui TestThePageIsBuilt's new checks, the glyph face. Sizes (footprint-apps recorded): server 6.98 MB (-164 kB, xtend-user gone), GUI 26.53 (+299 kB), TUI 6.58 (+193 kB: graphics-fonts' glyphs, and codecs-text-syntax that the workspace's in-flight terminal-ui-text brings), WUI 9.57 (+16 kB). No golden or screenshot changed.

Not checked: a real window (no VM round: the caption buttons and the Settings button's place beside minimize under a client-side frame are seen only as the HeaderBar's documented layout), a real terminal, a browser. Keys to propose to the owner, none bound: one for Settings (the window and the page have none; the terminal reaches it by the mouse or Tab).

## The owner's GUI round, 2026-11-14 (later)
- **The big button at the top of the user list was the identity strip** (chatui/identity.go, `identityBar`: avatar, nickname and where, a button that opened Settings › You). Removed; the list now starts the left column. The presence moved into the title bar's line.
- **The window-menu button is hidden** with `Application.SetHideWindowMenu(true)` in `chatui.Open` (desktop-ui frame.go: drops `CaptionMenu` from every frame desktop-ui draws and pins the choice over look.json's "hideWindowMenu"; comms-mail does the same). No framework change was needed. The menu is still a right click on the caption.
- The joined line is now the window's title, painted by the header bar (`ShowTitle`, no centre) the way each look paints a caption title. As a plain label it was black on Windows 95's blue caption band.
- The tips on the title bar's plus and person buttons now say what they do: "Join a room: type its name (Ctrl+N)", and "Who is here: everyone on this server, their presence, address and rooms (N here of M known)".
- Checked offscreen with a client-side frame (`GOFRAMEWORK_DESKTOP_UI_DECORATIONS=client`, `-headless -sample`) in Adwaita, Windows 95, Breeze and Aqua: no window-menu button, and the gear just before minimize (Aqua: before its three buttons on the right). Seen in passing: the presence mark "◦" for away has no glyph in the Breeze and Aqua faces (a box). That predates this round and was not changed. Not run in a VM.

## Round 3, the owner's use (2026-11-14, night)
1. **Settings › "You" is "Me"** (GUI's `tabMe`; the WUI's tab text).
2. **No presence anywhere** (online/away/busy). Model: `chat.Peer.Connected` and `chat.Conversation.Connected` (what the server sees: a connection for that id now) in place of `Presence`; `Identity` has none; `Store.SetConnected` (PutPeer no longer merges it). Wire: **protocol 4** (beacon `CHATLAN/4 `), no `pres`; a changed nickname or colour is a `profile` frame (was `presence`), and the server now applies its nick and colour (it applied only the presence before, so a changed nickname reached others only at their next enrolment). Old peers are refused at the hello (compatibility was not free: the roster's meaning changed). chatapi **2.0.0**: `SetPresence` gone. GUI: the list's mark is "•" for a connected peer, nothing otherwise; a peer's header says "here" / "not here"; Who is here likewise; the presence combo is gone. TUI: `/presence` gone ("no such command"), the Settings field gone, the list's dot green when connected. WUI: likewise (the fork's report: presence select, marks, words, stub test).
3. **No file size cap** (it was `chat.MaxTransferBytes`, 2 GiB, checked by clientd's Offer and onOffer and by the server's relay). Streaming was already chunked: the sender reads and writes one 64 KiB chunk at a time; the server queues at most 64 frames per receiving connection (`outQueue`; about 6 MiB at worst) and the sender's read loop stalls behind it; the receiver writes each chunk as it arrives. New: `failTransfer` removes an incoming transfer's partial file and sends a `decline` with the reason to the other end, so a full disk or a read error stops the sender at once instead of leaving it pushing into nothing. A dropped link already failed both ends; now the receiver's partial file goes too.
4. **Attach greyed while nobody else is connected** (GUI `drawAttach`, tip "Nobody else is connected to the server, so there is no one to send a file to"; Ctrl+O says it). WUI likewise; TUI's `/send` says it.
5. **A room's header is one line**: name, "N in the room", Leave (GUI); the second line only while someone types. Peers keep theirs. WUI likewise.
6. **The old automatic nickname is migrated**: `isOldDefaultNick` (chat/nickname.go) recomputes what the old code made on this machine for this user, `<login>@<host minus .local>` (or "someone"), and an identity.json whose nick equals it exactly gets a random nickname, saved, at load. A nick the person typed is kept unless it is exactly that string. An identity made under another login or host name keeps its nick. The same applies to a server's own identity, so an old server's default name becomes random too (a new one already is). xtend-user is back in the server (+168 kB).
7. **The title bar is "nick @ server-ip" only** (else "nick · <where>"): no counts, no presence. The TUI's and the WUI's top bars match.

Tests: chat TestTheOldAutomaticNicknameIsReplaced; chatserver TestAnOfferOfAnySizeIsRelayed (5 GiB); chatclientd TestAFailedWriteEndsTheTransferAtBothEnds (the receiving file closed mid-transfer: failed, no partial file, sender stopped); chatui TestAttachWaitsForSomebodyToSendTo, TestARoomsHeaderIsOneLine, Settings' "Me"; chattui TestThereIsNoPresence; chatwui's page checks (fork); the older tests moved off presence. `go test -race ./...` (multicast skipped), vet linux/windows/darwin/freebsd. Sizes recorded (server 7.15, GUI 26.50). **No real-window VM check ran**; the window was looked at offscreen (Adwaita, client-side frame).

## Breeze light by default, 2026-11-15 (the owner)
- **GUI:** `chatui.StartTheme(path)` (chatui/settings.go): the pick kept in comms-chat-lan-client-gui-theme.json (a pack, or `{}` = the shared theme, look.json), else `lightPack()`: "breeze6" wherever Breeze is linked (everywhere, with desktop-ui-themes-all), else the system's light look, else any light pack. The main gives it to `ui.Options.Theme`. Settings › Appearance says so. Test: chatui TestTheDefaultThemeIsBreezeLight (no look.json, hangar, adwaita, breeze6-night: breeze6; a kept win95 and a kept "" win). Pattern of comms-chat-team b098405.
- **WUI:** Light by default: `<html data-theme="light">` from the first paint; localStorage keeps "system" or "dark" when chosen, nothing for Light. Test: chatwui TestThePageIsLightByDefault. Bundle rebuilt (the committed source rebuilt the committed bundle byte for byte first).
- **TUI:** kept the terminal's own colours as its default. A terminal program that paints a white ground over a dark terminal is not what a terminal user expects, and the terminal's palette is already the user's own light-or-dark choice; Light is one choice away in Settings.

## Ctrl+, opens Settings, 2026-11-15 (the owner's decision)
- GUI: `accelerator` (chatui/keys.go), offered before the focused widget, so the composer never sees it; the gear's tip "Settings (Ctrl+,)"; Settings › Keyboard lists it. TUI: the command `chat.settings` on "ctrl+,"; terminal-ui pushes the kitty keyboard flags where the terminal has them, and only there (or under modifyOtherKeys) is Ctrl+, told from ",": in a legacy terminal the key types a comma and the top bar's button is the way (the help says so). No clash: nothing in terminal-ui, -text or -widgets binds ctrl+,. WUI: the page's Ctrl key handler (`case ","`), the gear's title and `aria-keyshortcuts="Control+Comma"`, the keys list; Chromium and Firefox on Linux bind nothing to Ctrl+,.
- Tests: chatui/chattui/chatwui TestCtrlCommaOpensSettings; e2e TestSmoke's step (CSI 44;5u into the pty); the gate's vm.py: GUI, page and TUI steps.

## Round 4, the owner's use (2026-11-15): channels, #default, profiles
1. **No header over the conversation**, in all three. GUI: the right column is the transcript, a quiet "x is typing…" line over the message box (only while someone types), the offer strip and the composer. TUI: no headline, no pane title; the typing line over the composer. WUI: the fork's (no title/subtitle/toolbar; `#typing-line`).
2. **"room" is "channel"** in everything a person sees (UIs, help, tips, docs, README). Code identifiers, the API (JoinRoom, LeaveRoom, DeleteRoom) and the wire keep "room": renaming them would change protocol and API names for no one's benefit.
3. **A channel's buttons are in its row.** GUI (chatui/rows.go): the lists draw flat icon buttons at the end of the hovered row and of the selected one (desktop-ui-widgets' `ListView.RowActions`, goframework R268, since 2026-11-20; the app's own strip floated over the list, R259's `OnHover`/`RowRect`, is gone): Leave and Delete for a channel (no Delete on #default), Block/Unblock for a peer, each named for its row ("Leave #lobby"); with the keyboard Right steps onto the selected row's buttons, Left back, Return or Space presses (it was Tab onto the strip). The row shows the member count ("# lobby   2"). TUI: buttons under the list for the selected conversation (Leave, Delete, Block/Unblock, icon + word); the row shows the count. WUI: buttons in the row on hover and on the selected row (`.row-leave`, `.row-delete`, `.row-block`, `.count`).
4. **Leave**: the person alone (LeaveRoom); the others stay.
5. **Delete**: protocol 5 (beacon `CHATLAN/5 `), frames `delete` (client) and `moved` (server); chatapi 2.1.0 `DeleteRoom`. The server moves every member (connected or not) into #default, tells the connected ones, drops the room's history, and keeps deleted names in `deleted-rooms.json` so a member who was away is moved at their hello; joining the name again makes a new room. Anyone may delete: the code has no notion of an owner. #default cannot be deleted. Each front end asks first (Cancel the default). clientd forgets the room and its local history and writes "x deleted #y: everyone in it is in #default now" in #default.
6. **#default**: `chat.DefaultRoom`; `Identity.DefaultJoined` and `Store.EnsureDefaultRoom` (run by `chatclientd.New`): a new identity, and an install from before, is put in #default once; leaving it is kept.
7. **The new-channel dialog**: GUI `dialogCard("Channel Name", field, Cancel, Join)`; TUI's Ctrl+N prompt titled "Channel Name"; WUI `#dlg-join`'s h2 "Channel Name". No explanatory text in any.
8. **Profiles** (chat/profile.go): `~/.data/comms-chat-lan/<profile>`, `--profile` on clientd, the GUI, the TUI and the WUI, `COMMS_CHAT_LAN_PROFILE` (passed by `chatclient.EnsureDaemon`, which also logs a profile's clientd under the log folder's `<profile>/` and asks the user service only for `default`). Sockets: `default` keeps `$XDG_RUNTIME_DIR/comms-chat-lan-clientd.sock`; another `$XDG_RUNTIME_DIR/comms-chat-lan-<profile>/comms-chat-lan-clientd.sock` (its token and the WUI's key beside it, so they never meet). Ports: `chat.WebPorts`: 47774/47775 for `default`, else 49152 + (FNV-1a(name) % 4096) * 2 and +1 (`chatapi.WebSocketAddress`, `WUIAddress`). **Migration** (`chat.MigrateProfiles`, run by clientd's main before it opens the store, unless COMMS_CHAT_LAN_HOME is set): an `identity.json` at the top of `~/.data/comms-chat-lan` means the old layout; every top entry (but folders that hold an identity.json, profiles already) is renamed into `.default-migrating`, which is renamed to `default`; renames only, so nothing is copied or lost; a start cut short finishes the move next time; a second run does nothing. Tests: chat TestTheOldLayoutMovesIntoDefault, TestACutShortMoveIsFinished, TestAProfileHasItsOwnPlaces, TestDefaultRoomOnce; e2e "an old install's data moves into the default profile". Config: the front ends' own settings stay in `~/.config/comms-chat-lan`, shared by the profiles (they are about the program on the machine).
9. **The gate**: TestSmoke runs ana and bob as two profiles in one home; new steps: the old layout's move, ana starts in #default, the Channel Name prompt, the channel row shows its count and buttons (no header), bob deletes #lobby and both land in #default with the note. vm.py: one home, `--profile ana` / `--profile bob` everywhere (their ports computed as chat.WebPorts does), no header in the window and the page, #default for both, the new-channel dialog, hovering #lobby's row shows Leave and Delete and #default's only Leave, bob deletes #lobby from his page's row and it leaves ana's page and window.
- Fixed on the way: `Store.LeaveRoom` reused the rooms slice's array, which Self's copies share (a data race the delete test found); JoinRoom and LeaveRoom wrote the run's `--nick` into identity.json; `SetIdentity` from a front end replaced the channel list with the front end's stale copy (a /nick after a /join undid the join).
- The gate found the page's row buttons dead (stopPropagation in the capture phase on the button skipped its own bubble listener); fixed in the commit after the round's. Gate: PASS (100 s; 31 VM steps), the title-bar icons in the real window still small (not changed).

## Round 5, the owner's use (2026-11-15): the window's title, two lists, a hidden pane
1. **No Who is here button** in the GUI's title bar: the Users list replaces it (`showPeers` stays, unused by the window; the TUI's /who and the page's button stay).
2. **New channel just before Settings** at the title bar's end; the left pane's toggle alone at its start.
3. **The title is `nick@server:port/where`** (`chat.Title`; `DaemonStatus.ServerAddr`, chatapi 2.2.0: the address and port the connection reached): a channel's name or a person's nickname, nothing after the port with none open, "nick · offline — cached" (WhereTo) not connected. The window's title (task bar) and painted in the title bar. Mirrored: the TUI's top bar and the page's top bar (and its tab title) say the same.
4. **The left pane hides**: the title bar's first button (`togglePane`; ← to hide, → to show); hidden, the conversation is the body's last child alone (the splitter taken out, `setPaneHidden`); kept in `~/.config/comms-chat-lan/comms-chat-lan-client-gui.json` (`paneHidden`, `chatui.SetPrefsFile`). Not mirrored (the terminal's list is narrow already; the page has its own layout).
5. **Two lists** (chatui/lists.go): Channels over Users in a row splitter (half each, dragged), each with a muted header and scrolling on its own; Users is every person the server knows (s.peers), connected first, "•" when connected, a click opens the direct conversation even with nothing said yet; each list has its strip (rows.go, generic now): Leave and Delete over a channel's row, Block or Unblock over a user's. `s.convs` is the channels then the users (Alt+Up/Down walk both). Not mirrored in the TUI and the page: their single list already separates channels (#) from people (•); say if the owner wants them split too.
Tests: chat TestTitleIsNickAtServerSlashWhere; chatclientd ServerAddr; chatui TestTheTitleBarAndThePane (the buttons' order, the two lists, hide/show and kept), the title on a channel, a user and nothing; TestSmoke the terminal's title on #lobby and on ana; vm.py: no Who is here, the buttons' places, the two lists, the title for #lobby and bob, the pane hidden and back, Block on bob's row in Users.
- Gate: PASS (578 s; 34 VM steps). The first run lost a Return in the new-channel dialog (the step now waits for the name in the field; chatui TestReturnInTheNewChannelDialogJoins shows Return joins).

## Round 5 mirrored in the TUI and the page (the owner, 2026-11-15)
- TUI: Channels and Users lists (bordered, each scrolling), the users connected first with "•", a pick opens the direct conversation; the selection drawn in the open conversation's list only (paintConv paints the other unlit); the selected conversation's buttons under them as before (Block/Unblock for a user). The top bar's first button (← Hide / → Show) hides the pane, kept in comms-chat-lan-client-tui.json (`paneHidden`), the cursor back in the composer. /who and Settings' Who is here are gone (the Users list covers them); `showPeers` stays unused.
- Page (the fork's): `#channels` over `#users` (each `.convlist`, its header, its own scroll), `.row-leave`/`.row-delete` on channel rows, `.row-block` on user rows (hover and the selected row); `#act-pane` first in the top bar, `body.pane-hidden`, kept in localStorage `comms-chat-lan-client-wui.pane`. `#act-who`, its dialog and **Alt+W** are gone (Alt+W only opened it): to ask the owner whether Alt+W should do anything now.
- Tests: chattui TestTwoListsAndThePaneToggle; chatwui TestThePageHasChannelsAndUsersAndAPaneToggle; TestSmoke: the TUI's lists, its pane hidden and back (a click on Hide/Show), ana in bob's Users; vm.py: the page's lists, no Who, its pane hidden (kept) and back, ana in bob's Users on the page and in his terminal.
- The gate's tests then caught chatserver's TestAnOfferNobodyAnswersIsCancelled failing once: a client had its welcome before the server registered its connection, so an offer to it made just then was refused ("not connected"). The connection is registered before the welcome now (its arrival's frames wait in its queue until the welcome is written).

## Round 6, the owner's use (2026-11-16)
1. **Users' status dots**: green (connected now), gray (not connected, a conversation here: its Last line non-empty), none (neither; still listed, as everyone known is someone to write to). GUI: the users list's `RowPaint` (`paintUser`) draws the look's row with a filled Success-coloured dot or a TextMuted ring; the row's accessible name says ", connected" / ", not connected" (and ", N unread"). TUI: ● in the theme's Success, ○ in Muted, nothing; the shapes differ for a monochrome terminal. Page: `.dot.here` (`--here`: #1a7f37 light, #57d17a dark, in all three theme blocks) and `.dot.history` (a ring in --muted), `role="img"` and an aria-label.
2. **The pane toggle moved right**: GUI title bar's end is now toggle, New channel, Settings (the start empty); TUI top bar: the toggle before Settings; page: `#act-pane` just before `#act-settings`.
3. **# in the title for a channel**: `nick@server:port/#lobby` (GUI title and task bar, TUI top bar, page bar and tab title); a person stays `/bob`.
Tests: chatui (the title /#general, the dots' statuses and words, the order at the bar's end), chatwui (the toggle before Settings, the dots' CSS), TestSmoke (● ana in bob's Users, /#lobby, ○ bob in ana's after he leaves), vm.py (the toggle's place, the title /#lobby, "bob, connected" then "bob, not connected" in the window, the page's green and gray dots, ● ana in bob's terminal).
- **Alt+W toggles the list** in all three (the owner, 2026-11-16): GUI's accelerator (before the composer), TUI's `chat.pane` command (the composer binds nothing to Alt+W; terminal-ui-text's Alt+W is its search bar's, there only while it is open), the page's `altLetter` KeyW. Tips "Hide the list (Alt+W)" / "Show the list (Alt+W)", every keys list. Tests in all three, TestSmoke (CSI 119;3u), vm.py (window, page, bob's terminal).

## Round 7, the owner's use (2026-11-16): who is online, strangers forgotten, + in the Channels header
1. **Why bob stayed green:** clientd is a daemon; it stayed linked to the server after the last front end quit, so the server rightly had him connected. **The rule now:** a person is online while one of their front ends is open. `Daemon.FollowFrontEnds` (set by comms-chat-lan-clientd's main; tests' and the sample's daemons link as before): clienthost's Connected/Disconnected hooks count front ends (chatclientd/frontends.go); the link loop waits while none is open; 2 s (`lingerAfterLastFrontEnd`) after the last closes, clientd sends `bye` and closes, the server marks him gone at once. clientd keeps running (cache, socket, history; it resumes from its cursor when a front end comes back), so quitting the app need not stop it. A vanished machine: the server pings every 5 s (`PingInterval`) and drops a connection silent for 15 (was 15 s and 2 min); clientd's own idle 20 s (was 2 min).
2. **Strangers:** interaction = a message sent (channel or person), a message received one to one, a file offered, a file offered to you. The server marks it (`Peer.Spoke`, saved in its roster) and, when a peer who never interacted leaves, forgets them: `Store.ForgetPeer`, `Pins.Forget` (their key), and `forget` to every client, which drops them too. Back, they enrol as new. At its start the server marks from its history (`MarkSpokeFromHistory`: senders, both ends of a one-to-one conversation) and forgets everyone else. The lists (all three) show a user only connected or with a conversation (Last line) here. **Protocol 6** (CHATLAN/6): `forget`, a roster entry's `spoke`.
3. **New channel** is a + at the end of the Channels header: GUI a flat IconButton in the header row (not ListView.Header: the header is a row over the list, as round 5 made it); TUI a "+ New" button on a "Channels" header line over the list (the lists' borders lost their titles; "Users" is a header line too); page `#act-join` pushed to the header's end. The title bar's end is the pane toggle and Settings.
Tests: chatserver TestAStrangerWhoLeavesIsForgotten (+ the older tests' peers now speak before leaving, as they must to be written to while away); chatclientd TestTheLinkFollowsTheFrontEnds; chatui (the bar's two buttons, + under the Channels header); TestSmoke (the + on the Channels line, carol forgotten after leaving without a word, bob gray within 6 s of quitting his front ends with his clientd running); vm.py (the same, the window and the page).
- The gate: the page closed by navigating away is noticed by clientd's front-end heartbeat (clienthost: 5 s without an answer), so a person whose last front end was a page goes gray in about 8 s; one who quits the window or the terminal, in about 2. vm.py waits up to 14 s for that step.

## Round 8, the owner's use (2026-11-16): the sidebar toggle, a small window, my messages at the right
1. **The pane toggle is a sidebar icon**, latched (pressed) while the list shows: GUI `style.IconSidebar` (goframework R286, drawn with R282's set: a window with its left panel shaded; `IconLayout` until 2026-11-20) as a `Toggle`/`Checked` IconButton. Page: an inline SVG (a frame, its left column filled while the list shows; `aria-pressed`). The TUI keeps its ← Hide / → Show words (the coordinator: TUI only item 3).
2. **A small window**: the floor is 320×300 at 1× with the list hidden, 490×300 with it shown (`fitMinSize`, chatui/lists.go: `minConversationW` 320, `minListW` 170, `minWindowH` 300; the splitter's MinA/MinB the same; the GUI's `MinWidth/MinHeight` 320×300). Showing the list in a window narrower than 490 grows the window to 490. Checked offscreen at both floors: no overlap, the title bar's controls fit.
3. **My messages at the right**: GUI built on goframework desktop-ui-widgets transcript `Entry.Mine` (cfb7a6a, R285): a bubble in the look's accent at 16% on the ground, at most 75% of the width, at the right, with the time and delivery in its header, no name or avatar; others at the left with their avatar and name. A run of one author's messages (same author, same side, under 5 minutes, not a line of the app's) shows its header once (`sameRun`). Page: `li.mine` a bubble at the right (fit-content, 75%, `--mine` in all three theme blocks), no name or avatar; `li.cont` hides a run's repeated header (`markRuns`). **TUI: marked, not right-aligned**: a right-aligned line breaks the IRC column of names and wraps badly in narrow terminals, so my lines read `me` (bold, the theme's accent) in place of my nick in my id's colour.
Tests: chatui TestTheTitleBarAndThePane (the floors, the latched sidebar icon, the window grown when the list comes back narrow), TestAMessageEntry… (Mine), TestARunOfOneAuthorHasOneHeader; chattui `me` on my lines; chatwui (the SVG, aria-pressed, li.mine); framework transcript TestAMineEntryIsAtTheRight; TestSmoke (bob reads `ana  hello`, ana `me  hello`); vm.py (the toggle pressed while shown and not when hidden, the page's SVG and aria-pressed, the window shrunk by sway to its floor with nothing overlapping, the list shown growing it to 490, ana's message at the window's right, bob's at the page's right and ana's at its left with no name on his own).

- The gate: PASS (372 s; 41 VM steps), commits 0e3149b and 23089e8. sway's `resize set` ignores a window's stated minimum (the window went to 200x200), its interactive resize holds to it: vm.py drags the window's corner (the band is just outside the visible window, in the shadow), finds 320x300, then puts the window back at its size and the top left (sway grows a floating window about its centre).

## Settings round and TCP only (the owner, 2026-11-16)
1. **No Security page** in Settings, in all three. The key-change flow stays: the warning strip with Compare Keys… in every front end, and Me shows Compare keys beside the server's state while a key is held; the terminal keeps /fingerprints and /accept-key.
2. **The server in Me, typed; TCP only.** The UDP multicast beacon is gone (chatwire/beacon.go, discovery.go and their tests deleted; no --no-discovery, no COMMS_CHAT_LAN_NO_DISCOVERY / COMMS_CHAT_LAN_IFACE; chatserver.New(store), chatclientd.New(store)). No program opens a UDP socket. The client dials only the address set in Settings › Me (chat.ServerAddress checks it: host or host:port, 47772 by default), kept in the profile as server.json (chatclientd/server.go); --server and COMMS_CHAT_LAN_SERVER override it for a run until the person sets one there. chatapi 3.0.0: SetServer (keeps, closes the old link, dials, answers once connected or an attempt failed, ~8 s at most: chat.ServerResult Connected / Problem "can't reach …" / KeyChange); DaemonStatus lost Discovery and gained ServerSet, ServerFrom, ServerID, Note; Server is "not set" with none. With none set clientd dials nothing (chat.NoServerNote) and the GUI and TUI open Settings with the Server field focused (AskForServer, set by their mains; tests over the sample daemon leave it off), the page opens Settings › Me. GUI Me: Server field + Connect + the result line (+ Compare Keys…), Save also sets a changed server; TUI: a Server field in Settings (Save sets it) and /server [address]; page: #pf-server, #pf-connect, #pf-server-state, #pf-server-compare. A server at an address typed by hand that differs from the enrolled one is pinned as new (movedTo), not held as "another server in place of yours"; a known server's changed key is still held. The protocol stays 6: the frames did not change.
3. **About shows only** Storage (the profile's folder), the server's id, your id, your key, the server's key (chat.AboutItems): read-only fields in the window and on the page (selectable, copyable), /about in the terminal (was /status; the Fingerprints and Status buttons became About).
Tests: chat TestAServerAddressIsCheckedAndGetsItsPort; chatclientd TestTheServerIsTypedKeptAndChanged (none set, a URL refused, can't reach, connected and kept, another server by hand not held, --server over the profile's); chatui TestNoServerAsksForOneAndAboutHasFive, the five pages; chattui TestTheServerIsTypedInTheTerminal; chatwui TestThePageSetsTheServerAndAboutHasFive; TestSmoke: ana's clientd starts with no server, her terminal asks and she types it (Ctrl+S), server.json kept, /about's five, /server to 127.0.0.1:1 says can't reach and back connects, no UDP socket in the server or either clientd (/proc); vm.py: the window opens Settings › Me by itself, no Security page, ana types the address and Connects, About's five fields, bob's page Me shows the server given by --server and About's five, no UDP socket in the server or the clientds.
- The gate: PASS (276 s; 46 VM steps), commits 6475a0f and 82ff5cd (About now follows a server connected from Me; the first gate run, PASS, showed it stale).

## The TUI and the WUI in line with the signed-off GUI, 2026-11-17 (the owner's parity round)
The owner signed the GUI off on 2026-11-16 (rounds 1-8, Settings, TCP
only). Most of it was already in all three; the three-way table (item |
GUI | TUI | WUI | action) is in the coordinator's scratchpad,
parity/comms-chat-lan.md. What was left, now done:

- **TUI Settings = the window's Me and Notifications**: Server with a
  Connect start button and the result line in the form (connected / can't
  reach / given with --server for this run; chat.ServerLine), Compare
  keys… while a key is held (the fingerprints panel), Avatar colour,
  Accept files under (KiB), the window's four notification checkboxes
  (a multi-choice: tell me, on the desktop, one-to-one only, …names me;
  the desktop one was missing), the no-account note in the window's words.
  The form scrolls in a short terminal (80x24 shows its top and its
  buttons; Files, About and Keys and commands stay over it).
- **TUI keys = the window's**: Ctrl+O (send a file to the peer here: a
  path prompt, or why not), Ctrl+R (mark read), Ctrl+Q (quit; Ctrl+C
  kept). The help lists them.
- **Shared, the GUI identical**: chat.ColorName and chat.ServerLine (the
  GUI's colorName and serverState now call them; same words).
- **WUI**: the Settings button's tip no longer names the removed Security
  page; the keys page no longer names the removed Who is here; Me's
  no-account note after the fields, as the window's.
- Tests: chattui TestSettingsHasTheWindowsMe, TestTheWindowsKeys; TestSmoke
  (the terminal's Settings shows Connect, Avatar colour, Accept files
  under, the desktop checkbox); vm.py (ana's terminal Settings with the
  window's fields, Ctrl+O in a channel says files go to one peer, Ctrl+Q
  quits it).
- Questions for the owner: the Files list (the TUI's Files… and /files,
  the page's Files tab and Alt+T) has no counterpart in the window: keep or
  remove? The page's keys the window has not got (Alt+N, as Ctrl+N is the
  browser's; Alt+B, Alt+L, Alt+T, F1, ?) and the terminal's (Ctrl+G help,
  Ctrl+U/Ctrl+D scroll): keep?

## Parity round 2, 2026-11-18 (the owner's answers to round 1's questions)
The owner's rules: TUI and page use the window's keys only; a TUI has
exactly them under the kitty keyboard protocol and, in an older terminal,
Alt+ that key for what it cannot send, said only there; Light (default)
and Dark only; nothing the window has not got. Table: the coordinator's
scratchpad, parity/comms-chat-lan.md ("Round 2").

- **TUI** (chattui): the Files panel and /files gone; Ctrl+G (and the top
  bar's "Ctrl+G keys and commands"), Ctrl+U/Ctrl+D scrolling gone (the help
  is Settings › Keys and commands; the text area's own Ctrl+U/Ctrl+D are
  back); Page Up/Page Down scroll the transcript from the composer (the text
  area gives them up); Shift+Enter starts a line. `bindKeys` at Start reads
  `App.Terminal().Capabilities.KittyKeyboard`: in an older terminal
  Alt+Enter (a line) and Alt+, (Settings) as well, and the help lists them
  there only. Themes: Light (default) and Dark; a kept "ansi" reads Light.
- **Page** (chatwui/web): the Files tab gone; Alt+N, Alt+B, Alt+L, Alt+T,
  F1 and ? gone (the buttons do them; Ctrl+N is the browser's); the theme
  Light (default) or Dark, no System, no prefers-color-scheme.
- Tests: chattui TestOnlyTheWindowsKeys (kitty and Legacy),
  TestTheThemesAreLightAndDark; chatwui TestThePageIsLightByDefault (no
  page keys of its own, no System), the index checks (no Files tab).
  vm.py: the page's tabs and themes, F1 and Alt+N open nothing; the
  terminal's Settings without Files, Ctrl+G and /files do nothing.
- Kept, for the owner to say: the page's "Let this browser show
  notifications" button (the window's desktop checkbox needs the browser's
  leave), and the terminal's slash commands (/join, /block, /server, …: the
  terminal's command line; the window has none).

## Parity round 3: the owner's answers, 2026-11-18
The owner answered round 2's questions (coordinator's scratchpad, `parity/owner-answers-2026-11-18.md`; the table's "Round 3" part in `parity/comms-chat-lan.md`).
- **TUI keys:** Alt+X quits (every suite TUI; the window has no Alt+X) with Ctrl+Q, the window's; terminal-ui's Ctrl+C quit, Ctrl+L redraw and Ctrl+Z suspend unbound, from the starting screen on (`terminalKeys` in chattui/tui.go, called by NewStarting and bindKeys).
- **No slash commands (answer 8):** `submit` sends the line as a message, whatever it starts with. What the commands did is the window's buttons: joinChannel (the Channels header's + and Ctrl+N), leaveChannel (a channel's Leave), offerFile (Ctrl+O's path), setBlocked (a user's Block/Unblock). New, as the window's: the **offer strip** over the composer (chattui/offers.go: "X offers f (size)", Accept the file, Decline the file, for the conversation on screen) in place of /accept and /decline; **Compare the keys** on the problem line and Settings' Compare keys… open the window's dialog (headline, KeyChangeText, Accept the New Key, Not Now focused) in place of /fingerprints and /accept-key. Settings' "Keys and commands" is now **Keyboard** (the window's keys text, Alt+X added; the Alt fallbacks only in an older terminal). showPeers (/who), setNotify (/notify), answerTransfer, the empty /server form: gone.
- **Page (answer 7):** Settings › Notifications already had "Let this browser show notifications" (shown while the browser has not been asked): kept; vm.py now checks it.
- **Docs:** README (Settings, Keys, the key-change lines) and docs/security.md say the buttons, not the commands.
- **Tests:** TestTheButtonsReachTheDaemon, TestASlashIsAMessage, TestAltXQuitsAndTerminalKeysAreGone, the server-key test through Compare the keys' accept, keysText checks; e2e TestSmoke drives Ctrl+N, Ctrl+O, the offer strip's Accept the file, a channel row's Delete, Settings' About and Server, and ends with Ctrl+C/Ctrl+L (still running) then Alt+X; vm.py likewise (a / line sent as a message, Alt+X quits, carol's TUI quits with Alt+X).
- **Checks:** vet ./... on linux, windows, darwin, freebsd; `go test -race ./...` ok (e2e once failed on the driver's Settings step: with a server set, Settings focuses the Nickname, so the smoke now goes Shift+Tab to the Server field). **The pre-try gate: tests ok, build ok, VM 48 of 48 steps ok → PASS** (the coordinator's scratchpad `parity/gates/lan-r3`). Screenshots looked at (the TUI's offer strip with Accept the file and Decline the file, Settings, About).

## Parity round 3b: the owner's follow-ups 28-29, 2026-11-18
- **TUI attach button (answer 28):** the window's attach button beside the message box: `attachBtn` in chattui/tui.go, the paper clip (GoFramework Glyphs' Paperclip) with "Attach", as the terminal's other icon buttons carry a short word, at the end of the composer row. It runs `attach`, which Ctrl+O runs too (Ctrl+O stays): the path prompt in a one-to-one conversation, "files go to one peer" in a channel. `drawAttach` (after every reloadConvs) greys it while nobody else is connected, as the window's. The Keyboard text lists it among the buttons.
- **Page (answer 29):** Settings › Notifications has no note on the browser's permission any more (`pf-browser-note` gone); "Let this browser show notifications" stays, shown while the browser has not been asked. Rebuilt with web/build.sh.
- **Tests:** chattui TestTheAttachButton (greyed alone; with someone here, in a channel it warns, in a one-to-one conversation it asks the path; Ctrl+O the same); chatwui TestThePageIsBuilt (the button alone, no permission note); e2e TestSmoke: bob clicks Attach in ana's conversation (the path asked), Escape, then Ctrl+O sends the file as before; vm.py: Attach beside the composer on the TUI (shot "attach"), no permission note on the page.
- README: the terminal's attach button; the page's button alone.
- **Checks:** vet ./... on linux, windows, darwin, freebsd; `go test -race ./...` ok; **the pre-try gate: tests ok, build ok, VM ok → PASS** (coordinator's scratchpad `parity/gates/lan-r3b`). Screenshots looked at: the TUI's composer row ends with the paper clip and "Attach"; Attach in a one-to-one conversation opens "Send a file: its path". Commit 94a7de5.


## Parity round 3c: the attach button is the paper clip alone, 2026-11-18
- **TUI (the owner):** `attachBtn` (chattui/tui.go) has no word: the paper clip alone, exactly as the window's (built as Settings' gear: `widgets.NewButton("", …)` with the Paperclip glyph; its stand-in ⌇ where the terminal's font has no GoFramework Glyphs). Tab from the composer reaches it, a click presses it, Ctrl+O stays; greyed while nobody else is connected, as before. The Keyboard text says "the message box: the paper clip, a file to send"; README says the terminal's attach button is the clip alone.
- **Tests:** chattui TestTheAttachButton (the clip on screen, no "Attach" word, Tab from the composer focuses it, then as before); e2e TestSmoke clicks the clip's stand-in (goframeworkglyphs.StandIn) and fails on an "Attach" word; vm.py waits for the clip (glyph or stand-in) and fails on an "Attach" word (shot "attach").
- **Checks:** vet ./... on linux, windows, darwin, freebsd; `go test -race ./...` ok; **the pre-try gate: tests ok, build ok, VM ok → PASS** (coordinator's scratchpad `parity/gates/lan-r3c`). Screenshots looked at: the VM's TUI composer row ends with the clip alone; the host's bob row ends with ⌇. Commit d7601eb (code), then this handover.

## 2026-11-20: R268, R286, R203, R236
- The lists draw a row's Leave, Delete and Block themselves (`ListView.RowActions`, R268, acda49e); the pane toggle wears `style.IconSidebar` (R286, 660ad07).
- The gate checks a server's new key (R203, 517ab4c): key file removed, server restarted; the window's strip, the terminal's WARNING and the page's strip show; accepted in the page; connected again.
- e2e drives the TUI through `apptest/terminal` with `In(t)` per step (R236, 4f34c0c); tty_test.go gone.
- R211: every destructive question already defaulted to Cancel in the three UIs.
- pretry.py comms-chat-lan PASS (2026-11-20). Seen once each, not reproduced: the Server field missing typed text (wtype), the floor drag stopping at 414 wide.
- Open: R113 (the beacon's multicast across two VMs with `vm.py start --lan`), not run.
- Flakes seen once (2026-11-20), no cause found: the Server field's typed address lost (the field focused, nothing in it) and the floor drag stopping at 414x300. The gate now types the address again once and drags on from where a drag stopped, noting it ("typed again", "dragged on"); two gate runs PASS without either. If either repeats, file it with the logs.

## 2026-11-21: R179, a race fixed
- R179 (the owner approved GoFramework UI and Code, 2026-11-21): nothing to re-record; the app keeps no goldens, and its tests pass with the host's fonts and with GOFRAMEWORK_DESKTOP_UI_SYSTEM_FONTS=0.
- chatserver db1c6fb: a message filed while a client enrolled reached it twice (the backfill read past the welcome's cursor, and the live fan-out also sent it); the backfill now stops at that cursor. TestAResentMessageIsFiledOnce waits for a second message after the first, so it counts every copy. 27 of 1800 runs doubled under parallel load before, 0 of 1800 after.
- pretry.py comms-chat-lan: desk PASS (r179-chatlan2, 2026-11-21); w11 last PASS r370-chatlan (2026-11-21), rerun waits for w11's SSH.

## Start at login, 2026-11-26 (the owner: every daemon)

- `comms-chat-lan-clientd install` / `uninstall` added (cmd/comms-chat-lan-clientd/install.go, test beside it): system-service-all/manage at user scope (systemd user unit, launchd agent, Run key, cron @reboot), started now unless one answers. Help is cliflags' final `help` (`--help` is goframework R406). Checked: vet linux/windows/darwin/freebsd, `go test -race` of the package; desk offline (systemd user unit written, enabled, active; removed on uninstall), w11 offline (HKCU Run value written, StartupApproved enabled, the daemon started; value gone and the daemon stopped on uninstall).
