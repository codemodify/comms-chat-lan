# comms-chat-lan

Chat with the people on your network. No accounts, no sign-up, no cloud —
run one server somewhere on the LAN and everyone else just starts the
client.

It is five programs: a server that holds the conversation, a client
daemon on each machine that talks to it and keeps a local copy, and three
front ends: a desktop window, a terminal one for the machines you only
reach over ssh, and a web page in your browser. All three talk to the same
client daemon, so you can have them open at once and they agree with each
other.

```
┌─ Conversations ──┬─────────────────────────────────────────────────┐
│ # general   3    │  #general                      3 here           │
│ • nadia     (2)  │ ─────────────────────────────────────────────── │
│ ◦ theo           │  NK  nadia          09:14  delivered            │
│                  │      Morning. The build machine is back up —    │
│                  │      it was the switch in the cupboard.         │
│                  │                                                 │
│                  │  S   sam            09:16  delivered            │
│                  │      That explains the two of us staring at     │
│                  │      logs yesterday.                            │
│                  │ ─────────────────────────────────────────────── │
│                  │  Write a message…             [Attach…] [Send]  │
├──────────────────┴─────────────────────────────────────────────────┤
│ sam — online   │  2 here of 3 known  │  encrypted (TLS 1.3), keys… │
└────────────────────────────────────────────────────────────────────┘
```

## What it needs that it used to not

**It needs a server running.** An earlier version of this application had
none: every copy found every other copy and they talked directly. That was
genuinely nicer to start — nothing to set up, nothing to keep running —
and it could not do two things people expect of a chat application:

* a message to somebody whose machine is asleep never arrived, because
  the only copy of it was on the sender's machine;
* somebody who joined a channel saw nothing that had been said in it before
  they arrived, because nobody was keeping it.

Both are the same missing thing: nowhere for a conversation to live except
in the machines that happened to be awake. So there is now one machine
that keeps it. What that costs is honest and worth saying plainly: one
machine has to be on, and if it is off, nobody can send anything new.
What each person keeps is their own cache, so history still reads with the
server switched off.

## Build and run

```sh
python3 ~/go/src/goframework.io/tools/app-workspace.py .   # once: go.work, until goframework v0.0.6 is published
GOPROXY=off go build -o . ./cmd/...

./comms-chat-lan-server &        # once, on a machine that stays on
./comms-chat-lan-client-gui      # the desktop window: starts comms-chat-lan-clientd if it is not running
./comms-chat-lan-client-tui      # or the terminal one, over ssh
./comms-chat-lan-client-wui      # or the web page: prints a link to open
```

Each front end starts the client daemon (`comms-chat-lan-clientd`, the
cache and the link, one per machine and user) when it is not running
(goframework's app-plugin/client/ensure, R115): through the user's
service when it is installed as one, else the `comms-chat-lan-clientd`
next to the front end's program, else on PATH, in a session of its own so
that it outlives the window, its output in `comms-chat-lan-clientd.log`
in the user's folder for comms-chat-lan (~/.data/comms-chat-lan, on
every system). Two front ends starting together start one. Meanwhile the
window and the terminal say "Starting comms-chat-lan-clientd…"; when it
cannot be started they stay open and say why ("comms-chat-lan-clientd
not found next to this program or on PATH", or its exit status and the
last line of its log), with Retry. The web page says the same in a strip
under its top bar, and the web UI tries again whenever the page asks. A front
end given another `-socket` starts clientd on that socket; the web UI
starts only the default clientd (no `--daemon`).

The web page's sign-in is **off by default**: `comms-chat-lan-client-wui
open` opens `http://127.0.0.1:47775/` (`link` prints it), and every user
account on this machine can reach the page, and through it your chat. No
other site's page can reach it either way. Turn sign-in on where the
machine's other accounts are not trusted (a shared machine): `"signIn":
true` in `~/.config/comms-chat-lan/comms-chat-lan-client-wui.json` (or
`COMMS_CHAT_LAN_CLIENT_WUI_SIGNIN=true`, or `--sign-in`). The page is
then yours alone: `comms-chat-lan-client-wui` prints a link when started
on a terminal, good once, for ten minutes; the browser that opens it gets
a session of its own, which ends after 12 hours idle or 7 days at most
(the page has no Sign out). A page whose session is over (expired, or the
program restarted) stops reconnecting and says so, with the command for
a new one. While it runs, `comms-chat-lan-client-wui link` prints
another, `comms-chat-lan-client-wui open` opens one in your browser (give
them `--sign-in` too when the setting is not in the file). It serves 127.0.0.1:47775 and reaches the client daemon's
WebSocket at 127.0.0.1:47774 (`--listen`, `--daemon`; give the daemon
the same address with `--wui`).

One thing to configure: **the server's address.** comms-chat-lan speaks
TCP only and finds nothing by itself (the owner, 2026-11-16: no UDP, no
discovery). On first run each front end opens Settings › Me and asks for
the server: type `host` or `host:port` (47772 unless the server was told
another port) and Connect; it says whether it connected, could not reach
it, or met a key other than the one this machine knows. The address is
kept in the profile (`server.json` in its data folder); `--server` or
`COMMS_CHAT_LAN_SERVER` override it for one run. On first run a client
also mints an identity — 16 random bytes, a random light-hearted nickname
(an adjective and an animal or a thing: `wobbly-otter`, one of 64 x 64),
an avatar colour derived from the id — and enrols with the server, and
that is the whole of setting up. Each front end shows where you joined as your nickname at the
address the connection reached: `wobbly-otter @ 192.168.1.20` (the window's
title bar, the terminal's and the page's top bar); others see the
nickname. Change it in Settings (or `/nick`); `--nick` overrides it for one
run without writing it. An identity made before 2026-11-14 keeps a
nickname you chose; the one the old code made by itself (`<login>@<host>`)
is replaced by a random one at the next start: it is recognised by being
exactly what that code would make on this machine for this user now.

**Profiles.** Everything a client keeps (identity, history, roster,
preferences, the key and the pins, the cursor) is in a profile folder,
`~/.data/comms-chat-lan/<profile>`; the first start makes `default`. Choose
one with `--profile <name>` (clientd and the three front ends) or
`COMMS_CHAT_LAN_PROFILE`, which a front end passes to the clientd it
starts. Each profile has its own clientd socket (in the app's runtime
folder, `$XDG_RUNTIME_DIR/comms-chat-lan/`, and in `<profile>/` there for
one not `default`) and its own web ports
(47774 and 47775 for `default`, a pair from 49152 up for another), so two
run side by side:

```sh
comms-chat-lan-clientd --profile work --server 192.168.1.20
comms-chat-lan-client-gui -profile work
```

An install from before profiles (files at the top of
`~/.data/comms-chat-lan`) is moved into `default/` at the first start of
this version, by renames (nothing copied, nothing lost; a start cut short
finishes it the next time). `COMMS_CHAT_LAN_HOME` still names a profile's
folder directly. The front ends' own settings (the themes, the web UI's
sign-in) stay in `~/.config/comms-chat-lan`, one for every profile: they
are about the program on this machine, not about who is chatting.

**Channels.** Everybody is in **#default** from their first start (an
install from before it too, once; leaving it is kept). A conversation
has no header: a channel's buttons are in its row of the list (hover it in
the window; the selected row's always), Leave (you go; the others stay)
and Delete (everyone in it is moved into #default by the server and the
channel is gone, history and all; anyone may delete one, as there are no
owners on a LAN chat; #default cannot be deleted). The new-channel
dialog (Ctrl+N) asks for the Channel Name and nothing else.

## The front ends, 2026-11-14

No menus and no status bar, in all three (the owner, 2026-11-14):

* **Settings** is the one way to what the menus held: a button with a
  gear at the end of the window's title bar, just before its minimize
  button, and at the right end of the terminal's and the page's top bar.
  Its pages: me (nickname, with a button for another random one; avatar
  colour; files accepted without asking), notifications, the
  appearance, security (the encryption, both keys, Compare keys when a
  server's key changed), the keys, about. The terminal's Settings opens
  About and Keyboard as buttons (no Files list in any front end since
  2026-11-18).
* **The appearance is each front end's own.** The window is Breeze light
  (the owner's light default for every app, 2026-11-15), whatever
  look.json says, until Settings › Appearance picks one for comms-chat-lan
  alone, or "Use the shared theme" (look.json) (goframework's
  desktop-ui-widgets/owntheme, the same system as comms-mail's), kept in
  `~/.config/comms-chat-lan/comms-chat-lan-client-gui-theme.json`; the
  terminal offers the terminal's own colours (its default), Dark and Light
  (`~/.config/comms-chat-lan/comms-chat-lan-client-tui.json`); the page
  Light (its default), System and Dark, kept by the browser.
* **The window (2026-11-15):** its title, in the title bar and the task
  bar, is `nick@server:port/channel` or `nick@server:port/user` for the
  open conversation (`wobbly-otter@192.168.1.20:47772/#lobby` for a
  channel, `.../bob` for a person), the
  address being the one the connection reached; `nick@server:port` with
  none open; the nickname and "offline — cached" when not connected (the
  terminal's and the page's top bars say the same). The left pane holds
  a Channels list over a Users list (everyone the server knows: a green
  dot for those connected now, a gray ring for those who are not but with
  whom there is a conversation here, no dot for the rest; ● and ○ in the
  terminal, the same shapes without colour; a click opens the conversation; Block on a user's row
  as Leave and Delete are on a channel's), and a title-bar button just before New channel,
  or Alt+W in all three, hides it (a sidebar icon, pressed while the list shows; the conversation then has the whole width; kept in
  `~/.config/comms-chat-lan/comms-chat-lan-client-gui.json`). New channel
  is a + at the end of the Channels header; there is no Who is here button. The terminal
  and the page have the same: Channels over Users, the selected row's
  buttons under the terminal's lists, a row's on hover on the page, and a
  toggle that hides the pane (the terminal's top bar, kept in its settings
  file; the page's top bar, kept by the browser); the terminal's /who and
  the page's Who is here (and its Alt+W) went with the Users list.
* **A small window, my messages at the right (2026-11-16):** the window
  may be made as small as 320×300 with the list hidden (490 wide with it
  shown; showing it grows a narrower window). My own messages sit at the
  right in a tinted bubble, without my name; others' at the left with
  theirs; a run of one person's messages shows the name and time once.
  The page does the same; the terminal keeps one column and marks my
  lines `me` in the theme's accent.
* **Buttons are icons** with a tip and a name for screen readers: a new
  channel and who is here (title bar; the page's conversation list),
  leave, delete, block and unblock (a row of the list), attach and send, accept
  and decline a file, compare keys, retry. The window's are desktop-ui's
  own drawings, the page's GoFramework Glyphs (served by the web UI). The
  terminal's Settings button is the gear alone and its attach button the
  paper clip alone, as the window's (Tab reaches both, a click presses
  them); its other buttons carry the icon and a short word, as a terminal shows no tip (the icons are
  GoFramework Glyphs where the terminal's font has them, else their plain
  Unicode stand-ins).
* **What the status bar said:** who and where, and how many are here, in
  the title bar / top bar; a problem (clientd not answering, the server
  unreachable, with clientd's reason) in a strip under it, only while it
  lasts; a server's changed key in its own strip (and Compare keys in
  Settings › Me).
* **Settings (2026-11-16):** Me has the server's address first (with
  Connect and what came of it), then the nickname, colour and files;
  there is no Security page; About shows only where the data lives
  (the profile's folder), the server's id, your id, your key and the
  server's key, each copyable. The terminal's Settings has the Server
  field and an About button.
* **Keys** are the window's in all three (the owner, 2026-11-18): Ctrl+N,
  Ctrl+O, Ctrl+R, Ctrl+Q, Alt+W, Alt+Up/Down, Page Up/Down, Escape, and
  Ctrl+, for Settings. The terminal also quits on Alt+X, as every suite
  TUI, and has none of a terminal's own keys (no Ctrl+C quit, Ctrl+L
  redraw or Ctrl+Z suspend) and no slash commands: a line starting with /
  is a message, and every action is a button, as in the window (the
  paper clip beside the message box, as Ctrl+O; the offer strip's
  Accept the file and Decline the file, the key strip's Compare the
  keys). A terminal without the kitty keyboard protocol has
  Alt+Enter and Alt+, for Shift+Enter and Ctrl+,. The page has no Quit (a
  tab cannot close itself) and leaves Ctrl+N to the browser (the + by
  Channels does it); Settings › Notifications has Let this browser show
  notifications while the browser has not been asked (the button alone,
  no note on the browser's permission).

```sh
comms-chat-lan-server --name "the office"      # what it calls itself
comms-chat-lan-server --port 47772             # the default
comms-chat-lan-clientd --server kestrel        # kestrel:47772 for this run, over Settings › Me's
comms-chat-lan-clientd --nick sam              # a different name for this run
comms-chat-lan-clientd --web off               # no WebSocket: no web page
comms-chat-lan-clientd help                    # every flag
comms-chat-lan-clientd install                 # start at every login, as your user service (and now)
comms-chat-lan-clientd uninstall               # stop starting it at login
comms-chat-lan-client-wui --listen 127.0.0.1:8080   # with clientd --wui 127.0.0.1:8080
comms-chat-lan-client-gui --light              # the light appearance
GOFRAMEWORK_DESKTOP_UI_THEME=win95 comms-chat-lan-client-gui   # any desktop-ui theme pack
comms-chat-lan-client-gui --sample             # a window with sample data, no server at all
```

The daemons' and the web UI's flags are long, with two dashes
(goframework.io's cliflags); `help` lists them. Both daemons run by hand or as a service
(systemd, the Windows service manager: goframework.io's app-as-service),
and stop on Ctrl+C or SIGTERM.

The application's own environment variables are `COMMS_CHAT_LAN_*`
(`COMMS_CHAT_LAN_SERVER`, `COMMS_CHAT_LAN_SOCK`, ...; they were
`UITK_CHAT_*` until 2026-11-10, and the old names are no longer read).
Full list: [docs/architecture.md](docs/architecture.md).

## What it does

* **One-to-one and channels.** A channel is a name. Anyone who joins a
  channel of the same name is in it with you; there is nobody to ask.
* **Who is here.** Who is connected to the server now, and who is typing.
  You are online while one of your front ends is open: quit the window,
  the terminal and the page, and your clientd leaves the server within
  two seconds (it keeps running, offline, and catches up when a front end
  comes back). Someone who came and went without a word (no message, no
  file, either way) is forgotten by the server and every client; the
  Users list shows those connected and those you have a conversation
  with.
  There is no presence (online / away / busy: gone on 2026-11-14).
* **Messages wait.** A message to somebody who is asleep is on the server
  when they wake up, and arrives without anybody resending anything.
* **Channels have history.** Join `#general` today and read what was said in
  it yesterday.
* **History, locally too.** Every conversation is an append-only NDJSON
  file under `~/.data/comms-chat-lan/<profile>/`, on your own machine as
  well as the server's. Grep it with the tools you already have — and
  read it when the server is off.
* **Files and images** of any size, offered and accepted or declined,
  relayed through the server a chunk at a time (nothing holds a whole
  file). Nothing is written to your disk until you say yes; a transfer
  that fails (a full disk, a dropped link) ends at both ends and leaves no
  partial file. The attach button is greyed while nobody else is
  connected.
* **Notifications**, a tray icon, and a window that is keyboard-reachable
  throughout and correct in every desktop-ui theme pack.
* **The same in a browser**: channels and people, messages, files, block and
  unblock, notification preferences; the keyboard throughout
  (F1 lists the keys), a screen reader told what arrives, light and dark
  as your system says.

## Architecture, in a paragraph

`comms-chat-lan-server` is the authority: it enrols whoever asks, gives
every message a sequence number that is the order of the conversation
everywhere, stores it, and relays it to everyone entitled to see it.
`comms-chat-lan-clientd` is the only thing that talks to it: it finds the
server, enrols, says what it last saw and is told what it missed, and
keeps a local copy so the front ends stay responsive and can read history
while the server is unreachable. It offers that copy over goframework's
application protocol (`chatapi.Chat`): on a Unix socket only you reach,
and on a WebSocket on the loopback interface that wants a token only you
may read. `comms-chat-lan-client-gui` (desktop-ui) and
`comms-chat-lan-client-tui` (terminal-ui) are clients of that socket and
nothing more; `comms-chat-lan-client-wui` serves the page and passes the
page's connection on to the WebSocket. None of them opens a socket to the
LAN, parses its protocol or holds state beyond what it is showing. Neither daemon
links a user interface at all: `go list -deps` on either names no
desktop-ui, terminal-ui or graphics-paint2d package, and a test fails the
build if that stops being true. See [docs/architecture.md](docs/architecture.md).

## Finding the server: you tell it

There is no discovery: no beacon, no mDNS, no UDP socket in any program.
A client connects to the address it was given, over TCP (TLS 1.3), and
nothing on the network can point it anywhere else. Give it once in
Settings › Me (kept in the profile), or for a run:

```sh
comms-chat-lan-clientd --server kestrel
COMMS_CHAT_LAN_SERVER=10.0.0.5:47772 comms-chat-lan-clientd
```

## Security: read this

**Everything between a client and the server is encrypted, and each end
pins the other's key the first time they meet; enrolment is still open:
whoever can reach the server is in.**

* **Encrypted transport.** TLS 1.3 alone (Go's crypto/tls), both ends
  presenting a self-signed certificate made from a long-term Ed25519 key
  kept in their data folder (`~/.data/comms-chat-lan/key.pem` on a
  client, `~/.data/comms-chat-lan-server/key.pem` on the server, 0600).
  A peer speaking in the clear is refused at the handshake: there is no
  plaintext mode.
* **Trust on first use.** A client pins the server's key under the
  server's ID the first time it meets it (`servers.pins` in its data
  folder). Later, a server presenting another key under that ID, or
  another server answering in place of the one it was with, is refused
  before a byte of the conversation goes to it, and all three front ends
  say so: a warning strip with Compare Keys… in the window, a warning on
  the line under the top bar (with Compare the keys and Accept the New
  Key, as the window's) and in the transcript in the terminal, an alert strip with Compare keys… on the
  web page. It stays refused until the person compares the fingerprints
  with the server's (comms-chat-lan-server prints its key when it starts)
  by phone or in person and accepts the new key.
* **Fingerprints to compare.** Each front end shows this machine's key
  and the server's (Settings › About in the window and on the page,
  Settings › About and Compare the keys in the terminal), as 16 groups of four
  hexadecimal digits: the SHA-256 of the key.
* **A client's id is its key's.** The server pins each client's key
  under its id at its first enrolment (`clients.pins`); another key cannot
  speak as that id. Two machines sharing one identity share its key too
  (copy `key.pem` with `identity.json`); a client that lost its key starts
  again with a new id.

What it does **not** do: authenticate people (a name and a colour are
whatever a client says; anyone who can reach the server can enrol, join
any channel and read what is said there from then on); hide anything from
whoever runs the server, which relays and stores every message in plain
text; protect a first contact that is already an impostor's (trust on
first use trusts the first key it meets: compare the fingerprints once).

What it *also* does: nothing leaves your machine until you send it;
nothing is written to your disk from a file offer until you accept it,
and then only under a fresh name inside your download directory; the
client daemon's socket is mode 0600 in a folder only you may enter, and
its WebSocket wants the token in a file only you may read, so another
user on the machine cannot read your history or send as you through
clientd; no other site's page can reach the web page, and with sign-in on
(off by default) it is behind a link good once and a session of the
browser that opened it; off, the machine's other accounts can open it.

The full position, including what the SHA-256 on a file transfer is and
what it is not, is in [docs/security.md](docs/security.md). It is short
and worth the two minutes.

## Documentation

| | |
|---|---|
| [guide.md](guide.md) | first steps: starting it, the first things to do, the keys |
| [docs/protocol.md](docs/protocol.md) | the server's address, the session, enrolment, resuming, ordering, file transfer |
| [docs/architecture.md](docs/architecture.md) | the five programs, the packages, how to extend it, testing |
| [docs/security.md](docs/security.md) | what it protects against and what it does not |

## Built on

[goframework.io](https://goframework.io), the owner's Go framework
(standard library only), built against the local workspace (`go.work`,
written by `goframework.io/tools/app-workspace.py`):

* the window: desktop-ui, desktop-ui-widgets (its transcript package is
  the chat pane), desktop-ui-platform-all (Wayland, X11, the tray and
  notifications, Win32, AppKit), desktop-ui-themes-all, desktop-ui's
  appicon with GoFramework Glyphs (the window icon, our own drawing),
  graphics-paint2d;
* the terminal front end: terminal-ui, terminal-ui-widgets (its
  transcript package), terminal-ui-text (the composer);
* the daemons: cliflags, app-as-service, logging-config, app-spec (the
  front ends' API: its protocol, kit/clienthost, the token file),
  networking-connections (its pinned package: the keys, the certificates, the pins and TLS 1.3), vfs-source-disk
  (the socket's lock, atomic and synced writes, the user's folders),
  xtend-user;
* the front ends' connection: app-plugin's client and stub generator;
* the web UI: networking-http-server (the page, Hosts, Origins, security
  headers, the launch link and session, the proxy's Forwarded header),
  system-open, and, in the page, app-client-typescript (bundled with tsc
  and esbuild by `chatwui/web/build.sh`).

The app links no third-party package.

## Testing

The tests open no window and no terminal: the desktop window is built
offscreen (`GOFRAMEWORK_DESKTOP_UI_BACKEND=offscreen`, no tray, no
notifications), the terminal UI runs on terminal-ui's terminal in memory
(`uitest`), and every server a test starts listens on 127.0.0.1,
TCP only. `tools/testenv.sh` also takes the display and the session
bus away. The smoke (TestSmoke and the VM's) checks that no program holds
a UDP socket.

```sh
GOPROXY=off tools/testenv.sh go test ./...
```

What comes from outside is fuzzed: the session's frames and the server
behind them, the history files, the roster and preferences,
and every input of the daemon's API (docs/architecture.md, "Testing").

## Sizes

Stripped (`-trimpath -ldflags="-s -w"`, `CGO_ENABLED=0`), linux/amd64,
2026-11-14, after the menus went (goframework's `tools/footprint-apps.py`
keeps them as a baseline and fails on growth):

| program | size |
|---|---|
| comms-chat-lan-server | 7.15 MB (4.46 before TLS: crypto/tls and crypto/x509 are 2.68 MB of it) |
| comms-chat-lan-clientd | 9.14 MB |
| comms-chat-lan-client-gui | 26.50 MB |
| comms-chat-lan-client-tui | 6.58 MB |
| comms-chat-lan-client-wui | 9.57 MB (the page: 69 kB of script) |

Start time and memory: in progress (goframework's F6 measures them).

## Licence

The Free License — see [LICENSE](LICENSE). Use it. No restrictions.
