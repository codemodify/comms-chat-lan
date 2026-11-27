# comms-chat-lan: first steps

Chat with the people on your network: channels and one-to-one
conversations, files and pictures, with no accounts and no cloud. One
machine on the network runs the server; everyone else starts the client.
Messages to someone whose machine is asleep wait on the server, and a
channel keeps its history.

## starting it

- **The server, once,** on a machine that stays on:
  `comms-chat-lan-server &`. It listens on port 47772 and prints its key
  when it starts.
- **In a window:** pick **Chat (LAN)** in your desktop's menu, or run
  `comms-chat-lan-client-gui`.
- **In a terminal** (or over SSH): pick **Chat (LAN, terminal)**, or run
  `comms-chat-lan-client-tui`.
- **In a browser:** run `comms-chat-lan-client-wui &`, then
  `comms-chat-lan-client-wui open`, which opens `http://127.0.0.1:47775/`.

Behind them runs `comms-chat-lan-clientd`, the client daemon: it talks to
the server and keeps your copy of the conversations, and a window starts
it when it is not running.
To have it start at every login: `comms-chat-lan-clientd install`
(`comms-chat-lan-clientd uninstall` undoes it).

## first things to do

1. **Connect to the server.** On the first start, Settings › Me asks for
   the server: type its address (`host`, or `host:port`) and press
   Connect. It says whether it connected.
2. **Pick your name.** You get a random nickname such as `wobbly-otter`;
   change it in Settings › Me, with your avatar colour.
3. **Talk.** Everybody starts in **#default**. Type in the message box
   and press `Enter` to send it (`Shift+Enter` starts a new line). Click
   someone in the Users list to talk to them alone.
4. **Make a channel.** `Ctrl+N`, or the + at the end of the Channels
   header, asks for its name. Anyone who joins a channel of the same name
   is in it with you.
5. **Send a file.** `Ctrl+O`, or the paper clip beside the message box.
   The other person accepts or declines it; nothing is written to their
   disk until they accept.

The first time you meet the server, its key is remembered. If it ever
changes, the app warns you and refuses to talk until you compare the keys
(Settings › About shows them) with the server's and accept the new one.

## where your data lives

Your identity, history and settings are kept in
`~/.data/comms-chat-lan/default/`, and the look of each front end in
`~/.config/comms-chat-lan/`.

## keys

The same keys in the window, the terminal and the browser, unless noted.

| Key | Does |
| --- | --- |
| `Enter` | send the message |
| `Shift+Enter` | a new line in the message |
| `Ctrl+N` | a new channel, or join one (not in a browser: use the +) |
| `Ctrl+O` | send a file |
| `Ctrl+R` | mark the conversation read |
| `Alt+W` | hide or show the list of channels and users |
| `Alt+Up` `Alt+Down` | the conversation before, the next one |
| `Page Up` `Page Down` | scroll the conversation |
| `Escape` | back to the message box |
| `Ctrl+,` | Settings |
| `Ctrl+Q` | quit (window and terminal) |
| `Alt+X` | quit (terminal) |

In a terminal without the kitty keyboard protocol, `Alt+Enter` starts a
new line and `Alt+,` opens Settings.

## help

- `comms-chat-lan-clientd help` and `comms-chat-lan-server help` list
  every option.
- [`README.md`](README.md) explains it in full, and
  [`docs/security.md`](docs/security.md) what it protects and what not.
- The source: https://github.com/codemodify/comms-chat-lan
