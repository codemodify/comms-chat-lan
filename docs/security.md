# Security and privacy

This document exists because the alternative is that you work it out
later.

**comms-chat-lan encrypts everything between a client and the server
(TLS 1.3), and each end pins the other's key the first time they meet.
It does not authenticate people: enrolment with the server is open,
whoever can reach it is in.** Treat it like a conversation in the office:
private from the network, not from whoever runs the server, and open to
anyone who walks in.

The peer-to-peer version of this application said what it did not do
about a different design. What changed is that there is now one place
that holds everybody's conversations, and one door into it that is not
locked. Both of those are worth being precise about.

## What it does not protect against

### Anyone who can watch the network: protected, after the first contact

Every connection between a client daemon and the server is TLS 1.3 (Go's
crypto/tls, nothing of our own), with both ends presenting a self-signed
certificate made from a long-term Ed25519 key:

* each daemon's key is in its data folder, `key.pem` (PKCS#8 PEM, 0600,
  made on the first run and never replaced): `~/.data/comms-chat-lan/` for
  a client, `~/.data/comms-chat-lan-server/` for the server;
* the certificate names its owner: the server by its server ID, a client
  by its id;
* a key's fingerprint is the SHA-256 of its public key, shown as 16 groups
  of four hexadecimal digits;
* the client pins the server's key under the server's ID the first time it
  meets it (`servers.pins` in its data folder), the server each client's
  under its id (`clients.pins`);
* goframework.io/networking-connections/pinned does the keys, the
  certificates, the pins and the TLS configuration.

A server presenting another key under a pinned ID, or another server
answering in place of the one the client was enrolled with, is refused in
the handshake, before the hello: nothing of the conversation, not even the
client's name, reaches it. Every front end then says so and keeps saying
so (the window's warning strip and its Compare Keys… dialog, the
terminal's line under its top bar with Compare the keys and its dialog, the transcript, the
web page's alert strip and dialog), showing the pinned key and the one
presented (and Settings › Me shows Compare keys beside the server's
connection state while a key is held). The person compares the presented
key with the server's own (comms-chat-lan-server prints it when it starts;
Settings › About and the terminal's `/about` show the client's side: your
key's fingerprint and the server's, each copyable), by phone or in person,
and accepts it or not. Nothing accepts a key unseen: the acceptance names
the key the front end showed, and a key changed again meanwhile is
refused.

Plaintext peers are refused: a client or server of an older build, or
anything else speaking in the clear, fails the handshake (protocol
version 6; versions 1 to 5 are gone). Anyone enrolled may delete a channel
(there are no owners); everyone in it is moved into #default.

What it does not protect: **the first contact.** Trust on first use
trusts the first key it meets. Someone already in the middle the first
time a client meets the server is pinned in its place; compare the
fingerprints once to know. A client that was already enrolled with a
server, and meets another one, is held as above rather than moved, with
one exception: when the person types a different address by hand in
Settings › Me, the server that answers there is the one they asked for,
so a server new to the client is pinned on first use there rather than
held as another server in place of theirs. A server the client has met
before must still present its pinned key, wherever it answers.

### Anyone who can reach the server

**Enrolment is open, by design.** There is no code, no passphrase and no
approval; the server records who joined and refuses nobody. Anyone who can
open a TCP connection to port 47772 can therefore:

* be on the LAN's roster, under any name and colour they like;
* join any room, and read everything said in it from that moment on —
  including the room's recent history, which is sent to whoever joins;
* send messages to anybody enrolled;
* offer files to anybody connected.

**This is exactly as much protection as the LAN itself.** If your network
is a flat office wifi with a guest password on a sticker, that is who can
join. The server is only as private as the segment it is on, and nothing
in this application changes that. Put it behind the boundary you actually
trust — a VLAN, a WireGuard link, a machine that is not on the guest
network — or accept that the boundary is the building.

### Anyone who claims to be someone else: an id, not a person

An id is 16 random bytes a client generated itself. Its nickname and
colour are whatever it says they are, and nothing stops a second client
using your colleague's nickname. **An id is its key's, though:** the
server pins the key a client presents under the id it enrols with, the
first time, and refuses another key under that id afterwards, saying why
in an error frame. A client must name, in its hello, the id its
certificate names.

Two clients enrolling under one identity is a supported case — a desktop
and a laptop sharing an `identity.json` — as long as they share its
`key.pem` too. A client that lost its key cannot take its id back: it
starts again with a new one (the server's `clients.pins` keeps the old
id's key; whoever runs the server may remove that line).

What the server also does is refuse to let a connected client speak as
anybody else: a message is filed under the identity that enrolled on that
connection, never the one in the frame, and a client may only name a room
it has joined or a conversation it is one half of.

### Whoever runs the server

Every message and every file passes through it. Every conversation is
stored on its disk, in plain text, and it can read all of them. If that is
not obvious from "there is a server", it is stated here.

The server does keep files only in flight: it relays the bytes and does
not spool them or keep a copy.

### Nothing on the LAN can redirect a client

There is no discovery: the server announces nothing and clients listen
for nothing, and no program opens a UDP socket. A client dials only the
address the person typed in Settings › Me (or `--server` or
`COMMS_CHAT_LAN_SERVER` for a run), so nothing on the segment can point it
at another machine; and whatever answers there must still pass the key
check above.

### Losing the server

It is a single point of failure and there is no second one. If the machine
running it is off, nobody can send anything new. What each person keeps is
their own cache: the history they have already been told about, readable
with the server switched off, which is most of what people actually want
when the server is down.

## What it does do

### Nothing leaves this machine until you send it

There is no account, no cloud and no telemetry. The application talks to
one server on your own network and to nothing else. No history is uploaded
anywhere; it is a directory of text files on your disk and another on the
server's.

### Nothing is written to disk from a file offer until you accept it

An offer is a message and a row in a list. Only after an explicit accept —
or an auto-accept threshold you set yourself, which is zero by default —
does the client daemon open a file at all.

When it does:

* the path is chosen by **the receiver**, inside its own download
  directory. Neither the sender nor the server has any say in it.
* an incoming name is reduced to a single path component with control
  characters removed: `../../../.bashrc` becomes `bashrc`, `/etc/passwd`
  becomes `passwd`, a name that is nothing but dots becomes `file`.
* an existing file is never overwritten — a clash becomes `photo-01.png` (the suite's numbered name, goframework vfs.AutoName).
* more bytes than the offer claimed are refused, by the server on the way
  through and by the receiver on arrival, so a "small" file cannot fill a
  disk. There is no largest file (since 2026-11-14): a transfer that fails
  on the way (a full disk) ends at both ends, its partial file removed.

There is a test for each of those sentences.

### The local socket is yours alone

The client daemon exposes the whole history, the roster and the send path
over its Unix socket with no authentication of its own, so the socket
**is** the authorisation boundary and is treated as one:

* the directory holding it is created 0700 and, where it is this
  application's own (not /tmp or `$XDG_RUNTIME_DIR` itself), its owner
  checked;
* the socket is made mode 0600 (goframework.io/app-spec's transport, for
  clienthost's `LocalSockets`: whoever reaches the socket is you; on
  Windows the access list it takes from its folder decides);
* a lock file (flock, LockFileEx) stops a second daemon stealing the path
  from a running one, rather than the older habit of removing the socket
  and hoping;
* the WebSocket for the web UI (`ws://127.0.0.1:47774/clients`, on the
  loopback interface, `--web off` for none) is reached by every user of
  the machine, so it wants a token: the one in
  `comms-chat-lan-clientd.token` beside the socket (0600, made when
  missing: app-spec's `transport.TokenFile`), which
  `comms-chat-lan-client-wui` presents; a browser's page comes in only
  from the web UI's origin (`--wui`, 127.0.0.1:47775 by default).

Up to 0.0.1's first cut, each connection to the socket was also checked
against the system's record of who made it (`SO_PEERCRED` and its
kin); the socket's mode and its folder's are what keep others out now,
as in the suite's other daemons.

Another user on the same machine cannot read your history or send
messages as you.

### The web page, and its sign-in (off by default)

`comms-chat-lan-client-wui` serves the page on the loopback interface,
which every account on the machine reaches. **Its sign-in is off by
default** (the owner, 2026-11-14): any user account on this machine that
opens `http://127.0.0.1:47775/` reaches the page, and through it your
chat, as you. The checks below against other sites (its own names, its
own page's WebSocket) stay on either way. Turn sign-in on where the
machine's other accounts are not trusted: `"signIn": true` in
`~/.config/comms-chat-lan/comms-chat-lan-client-wui.json`,
`COMMS_CHAT_LAN_CLIENT_WUI_SIGNIN=true`, or `--sign-in` (on the server,
and on `link`/`open` when the setting is not in the file).

With it on, the server treats every request as a stranger's until it
shows a session (goframework.io/networking-http-server's Launch): the
person opens a link
the program printed on their terminal (or opened through a 0600 page
beside the socket), good once, for ten minutes, signed with a key only
they may read; the browser exchanges it for a cookie (HttpOnly,
SameSite=Strict) good for 12 hours idle and 7 days at most, when it
ends, and the page's connection with it (the page has no Sign out since
2026-11-14, the owner's decision; the server's POST /logout stays,
unlinked); a page whose session is over (by expiry or a restart) finds it out when its
connection drops (GET / answers 401), stops reconnecting and says so,
rather than retrying for ever. The server answers only to its
own names (a site whose name was pointed at this machine is refused), only
its own page may open the WebSocket, and the page's policy loads nothing
from elsewhere. The page never holds the client daemon's token: the
server presents it, and drops whatever the browser sent in its place.

### File integrity, and what that is not

Every transfer carries a SHA-256, recomputed on arrival, and a file that
does not match is deleted. **This catches a truncated or corrupted
transfer, including a relay that lost its place. It is not a security
check.** Anyone who can change the bytes in flight can change the digest
with them, and the bytes go through the server. It is documented here
rather than allowed to look like protection.

### No invented cryptography

There is none. The transport is TLS 1.3 from Go's standard library, with
Ed25519 keys and self-signed X.509 certificates made by crypto/x509, pinned
by the SHA-256 of their public keys
(goframework.io/networking-connections/pinned, standard library only).
Besides that, `crypto/rand` makes identifiers and `crypto/sha256` the
transfer check. Nothing in this repository implements a cipher, a key
exchange or a protocol of its own devising.

## If you need more than this

You need a different tool, or this one over something that already
provides the guarantees you lack: people authenticated, the server's
operator kept out of the conversation, a first contact you can trust. A
WireGuard link or a VLAN you trust narrows "anyone who can reach the
server" to "anyone inside the boundary", which may be exactly what you
want.

## Reporting something

Open an issue at <https://github.com/codemodify/comms-chat-lan>. Given the
above, "anyone can enrol", "the server reads everything" and "a first
contact with an impostor is pinned" are not findings — they are the
design, stated here. A connection that goes ahead with a key other than
the pinned one, a key accepted unseen, a frame that escapes the
checks in [protocol.md](protocol.md), a client that can make the server
file a message as somebody else, a file that lands outside the download
directory, or a socket another user can reach, are.
