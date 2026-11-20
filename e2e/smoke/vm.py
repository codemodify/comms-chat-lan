"""comms-chat-lan's smoke in the desktop VM, run by goframework's
tools/pretry.py (its docstring says what `s` gives): a server and two
people on the loopback interface, TCP only (no program opens a UDP
socket): ana types the server's address in the window's Settings › Me,
which opens by itself with none set; bob's clientd is given --server;
two profiles side by side in one home (--profile ana, --profile bob), each
with its clientd, socket and web ports. ana uses the desktop UI, the
terminal UI and the web page; bob his web page and his terminal UI. What
one person does is checked where the other reads it. Every GUI picture
checks the window fits the screen and keeps its first size.

    python3 ~/go/src/goframework.io/tools/pretry.py comms-chat-lan
"""

import json
import os
import time

SERVER = "127.0.0.1:47772"
ATTACH = "Send a file to the peer in this conversation (Ctrl+O)"


def ports(profile):
    """A profile's clientd WebSocket and page ports, as chat.WebPorts
    makes them: an FNV-1a hash of the name into pairs from 49152."""
    if profile == "default":
        return 47774, 47775
    h = 0x811C9DC5
    for byte in profile.encode():
        h = ((h ^ byte) * 0x01000193) & 0xFFFFFFFF
    base = 49152 + (h % 4096) * 2
    return base, base + 1


ANA_WS, ANA_WUI = ports("ana")
BOB_WS, BOB_WUI = ports("bob")
ANA_PAGE, BOB_PAGE = f"http://127.0.0.1:{ANA_WUI}/", f"http://127.0.0.1:{BOB_WUI}/"


def attach_enabled(gui):
    found = gui.find(ATTACH)
    return bool(found) and "sensitive" in found[0]["states"]


def click_node(gui, name, exact=True, role=None):
    """A click in the middle of the object named name, where the window draws it."""
    found = gui.find(name, role, exact)
    if not found:
        raise AssertionError(f"no {name!r} in the window")
    x, y, w, h = found[0]["box"]
    gui.click(x + w // 2, y + h // 2)


def select_item(s, gui, name):
    """Picks the conversation list's item named name as a person does: its
    action (a screen reader's way), else the keyboard (Alt+Up and Alt+Down,
    the next and previous conversation), else a click where it is drawn."""
    def selected():
        found = gui.find(name, "list item", exact=False)
        return bool(found) and "selected" in found[0]["states"]

    # the list as it stands for half a second: an item picked while the
    # list is drawn again (a new message, an offer) can be lost
    seen = []

    def steady():
        seen.append([(n["name"], n["box"]) for n in gui.tree() if n["role"] == "list item"])
        return len(seen) >= 3 and seen[-1] == seen[-2] == seen[-3]
    s.wait("the list steady", steady, timeout=8, every=0.25)

    def attempt(how, do):
        try:
            do()
            s.wait(f"{name!r} selected", selected, timeout=2)
            return True
        except AssertionError as error:
            s.note(f"{gui.name}: {name!r} {how}: {error}")
            return False
    if attempt("by a click", lambda: click_node(gui, name, exact=False, role="list item")):
        return
    if attempt("by its action", lambda: gui.press(name, "list item", exact=False)):
        return
    for key in ["Up"] * 4 + ["Down"] * 8:
        gui.key(key, mods=["alt"])
        if s.wait("a moment", lambda: True) and selected():
            return
    raise AssertionError(f"{name!r} not selected: {[(n['name'], n['states']) for n in gui.tree() if n['role'] == 'list item'][:6]}")


def udp_sockets(pid):
    """How many UDP sockets process pid holds: its descriptors' socket
    inodes found in /proc/net/udp and udp6."""
    inodes = set()
    for table in ("/proc/net/udp", "/proc/net/udp6"):
        try:
            with open(table) as f:
                for line in f.read().splitlines()[1:]:
                    fields = line.split()
                    if len(fields) > 9:
                        inodes.add(fields[9])
        except OSError:
            pass
    n = 0
    for fd in os.listdir(f"/proc/{pid}/fd"):
        try:
            link = os.readlink(f"/proc/{pid}/fd/{fd}")
        except OSError:
            continue
        if link.startswith("socket:[") and link[8:-1] in inodes:
            n += 1
    return n


def page_join(page, room):
    page.click("#act-join")
    page.wait("the join dialog", "document.querySelector('#dlg-join')?.open === true")
    page.eval(f"document.querySelector('#join-name').value = {json.dumps(room)}; document.querySelector('#join-form').requestSubmit(); true")


def row_js(title):
    return f"[...document.querySelectorAll('#channels li, #users li')].find(li => li.querySelector('.title')?.textContent.includes({json.dumps(title)}))"


def page_select(page, title):
    page.wait(f"{title!r} in the list", f"!!{row_js(title)}")
    page.eval(f"{row_js(title)}.click(); true")
    page.wait(f"{title!r} open", f"{row_js(title)}?.getAttribute('aria-selected') === 'true'")


def page_write(page, text):
    page.eval("document.querySelector('#composer').focus(); true")
    page.type(text)
    page.key("Enter")


def smoke(s):
    server_home, people = s.home("server", runtime=True), s.home("people")
    ana = bob = people
    gui = tui = bob_tui = ana_page = bob_page = None
    bob_clientd = None
    client = ["--server", SERVER]
    server = ana_clientd = None

    with s.step("server starts in an empty home", critical=True):
        server = s.program("server", "comms-chat-lan-server", ["--name", "smoke"], home=server_home)
        s.wait_port(47772)
    with s.step("ana's clientd starts with no server set (nothing is automatic)", critical=True):
        ana_clientd = s.program("clientd-ana", "comms-chat-lan-clientd", ["--profile", "ana", "--nick", "ana"], home=ana)
        s.wait_port(ANA_WS)
    with s.step("GUI: ana's window opens; with no server set, Settings › Me opens by itself, the Server field first", critical=True):
        gui = s.gui("gui-ana", "comms-chat-lan-client-gui", ["-profile", "ana"], home=ana)
        s.wait("Settings › Me, asking", lambda: gui.find("Server", "entry") and gui.find("Connect"), timeout=15,
               seen=lambda: [(n["role"], n["name"]) for n in gui.tree()][:40])
        field = gui.find("Server", "entry")[0]
        if "focused" not in field["states"]:
            s.note(f"the Server field is not focused: {field['states']}")
        if gui.find("Security", "page tab"):
            raise AssertionError("Settings still has a Security page")
        tabs = [n["name"] for n in gui.tree() if n["role"] == "page tab"]
        if tabs != ["Me", "Notifications", "Appearance", "Keyboard", "About"]:
            raise AssertionError(f"Settings' pages: {tabs}")
        gui.shot("ask-server", window="all")
    with s.step("GUI: ana types the server's address and Connects: connected, kept in her profile", critical=True):
        # the keys go to the field only once it has the focus: typed before
        # (a busy machine, the click still on its way), they were lost
        # once (2026-11-20); the click again until the field says so
        def server_focused():
            found = gui.find("Server", "entry")
            return bool(found) and "focused" in found[0]["states"]
        for _ in range(3):
            click_node(gui, "Server", role="entry")
            try:
                s.wait("the Server field focused", server_focused, timeout=3)
                break
            except Exception:
                continue
        s.check(server_focused(), "the Server field focused", [n["states"] for n in gui.find("Server", "entry")])
        gui.type(SERVER)
        typed = lambda: any(SERVER in t for t in gui.texts())
        try:
            s.wait("the address typed", typed, timeout=5)
        except Exception:
            # the keys lost on their way once (2026-11-20, the field focused,
            # nothing in it): the window clicked and the address typed over
            # whatever came through, once
            s.note("the address did not come through: typed again")
            click_node(gui, "Server", role="entry")
            gui.key("a", mods=["ctrl"])
            gui.type(SERVER)
            s.wait("the address typed", typed, timeout=8)
        gui.press("Connect")
        s.wait("Connected to the server", lambda: any("Connected to 127.0.0.1:47772" in t for t in gui.texts()), timeout=15,
               seen=lambda: [t for t in gui.texts() if "onnect" in t or "reach" in t])
        gui.shot("server-connected", window="all")
        kept = ana.folder / ".data" / "comms-chat-lan" / "ana" / "server.json"
        if not kept.exists() or SERVER not in kept.read_text():
            raise AssertionError(f"ana's profile does not keep the server: {kept}")
    with s.step("GUI: Settings › About shows the five things, each copyable, and nothing else"):
        gui.press("About", "page tab")
        names = ["Storage", "Server's id", "Your id", "Your key", "Server's key"]
        s.wait("the five fields", lambda: all(gui.find(n, "entry") for n in names), timeout=8,
               seen=lambda: [(n["role"], n["name"]) for n in gui.tree() if n["role"] == "entry"])
        # connected from Me a moment ago: the server's id and key are there
        for name in ("Server's id", "Server's key"):
            s.wait(f"{name} known", lambda name=name: (gui.find(name, "entry")[0].get("text") or "").strip() not in ("", "no server met yet"),
                   timeout=8, seen=lambda name=name: gui.find(name, "entry"))
        texts = " ".join(gui.texts())
        for gone in ("TLS 1.3", "discovery", "daemon ", "beacon"):
            if gone in texts:
                raise AssertionError(f"About says {gone!r}")
        gui.shot("about", window="all")
        gui.key("Escape")
        s.wait("Settings closed", lambda: not gui.find("Connect"), timeout=8)
    with s.step("GUI: the title says who joined where", critical=True):
        s.wait("the title", lambda: "ana@127.0.0.1:47772" in gui.window()["caption"], seen=lambda: gui.window()["caption"])
        gui.dump("main")
        gui.shot("main")
    with s.step("GUI: the title bar's end: the pane toggle and Settings; New channel's + in the Channels header"):
        if gui.find("Who is here", exact=False):
            raise AssertionError("a Who is here button")
        found = gui.find("Hide the list (Alt+W)")
        # the sidebar icon, latched while the list shows (round 8): a
        # toggle button, pressed
        if not {"pressed", "checked"} & set(found[0]["states"]):
            raise AssertionError(f"the pane's toggle is not a pressed toggle: {found[0]['role']} {found[0]['states']}")
        toggle = found[0]["box"]
        new = gui.find("New channel, or join one (Ctrl+N)")[0]["box"]
        settings = gui.find("Settings (Ctrl+,)")[0]["box"]
        channels = gui.find("Channels", "list")[0]["box"]
        width = gui.window()["client"][2]
        if not (width // 2 < toggle[0] < settings[0] and settings[0] - (toggle[0] + toggle[2]) < 24):
            raise AssertionError(f"the title bar: toggle {toggle}, settings {settings}, width {width}")
        if not (new[0] + new[2] <= channels[0] + channels[2] + 2 and new[0] > channels[0] + channels[2] // 2 and 0 <= channels[1] - (new[1] + new[3]) < 24):
            raise AssertionError(f"New channel is not at the Channels header's end: new {new}, the channels' list {channels}")
    with s.step("GUI: two lists, Channels over Users"):
        channels, users = gui.find("Channels", "list"), gui.find("Users", "list")
        if not channels or not users or not channels[0]["box"][1] < users[0]["box"][1]:
            raise AssertionError(f"the lists: {channels} {users}")
    with s.step("GUI: no header over the conversation; ana starts in #default"):
        s.wait("#default in the list", lambda: gui.find("# default", "list item", exact=False), timeout=8)
        if gui.find("in the room", exact=False) or gui.find("Pick somebody", exact=False):
            raise AssertionError("a header over the conversation")
    with s.step("TUI: ana's terminal UI opens, its top bar says who joined where"):
        tui = s.terminal("tui-ana", ["comms-chat-lan-client-tui", "--profile", "ana"], home=ana)
        s.wait("the title", lambda: "ana@127.0.0.1:47772" in tui.screen_text(), timeout=15, seen=lambda: tui.screen_text()[:300])
        tui.shot("main")
    with s.step("web: ana's page opens, sign-in off, its top bar says who joined where"):
        s.program("wui-ana", "comms-chat-lan-client-wui", ["--profile", "ana"], home=ana)
        s.wait_port(ANA_WUI)
        ana_page = s.browser().open(ANA_PAGE, 1200, 800, name="wui-ana")
        ana_page.wait("the joined line", "document.querySelector('#my-joined')?.textContent.includes('ana@127.0.0.1:47772')", timeout=15)
        ana_page.shot("main")
    with s.step("web: Channels over Users, no Who is here; the pane hides and comes back (kept by the browser)"):
        ana_page.wait("the two lists", "!!document.querySelector('#channels') && !!document.querySelector('#users') && !document.querySelector('#act-who')")
        ana_page.wait("the toggle's sidebar icon, pressed while the list shows", "!!document.querySelector('#act-pane svg rect.col') && document.querySelector('#act-pane').getAttribute('aria-pressed') === 'true'")
        ana_page.click("#act-pane")
        ana_page.wait("the pane hidden", "document.body.classList.contains('pane-hidden') && localStorage.getItem('comms-chat-lan-client-wui.pane') === 'hidden' && document.querySelector('#act-pane').getAttribute('aria-pressed') === 'false'")
        ana_page.shot("pane-hidden")
        ana_page.click("#act-pane")
        ana_page.wait("the pane back", "!document.body.classList.contains('pane-hidden')")
        ana_page.eval("document.querySelector('#composer').focus(); true")
        ana_page.key("w", modifiers=1, code="KeyW")
        ana_page.wait("Alt+W hid it", "document.body.classList.contains('pane-hidden') && document.querySelector('#composer').value === ''")
        ana_page.key("w", modifiers=1, code="KeyW")
        ana_page.wait("Alt+W showed it", "!document.body.classList.contains('pane-hidden')")
    with s.step("alone on the server: attach is greyed (window and page)"):
        s.wait("the window's attach greyed", lambda: gui.find(ATTACH) and not attach_enabled(gui), timeout=8)
        ana_page.wait("the page's attach disabled", "document.querySelector('#attach')?.disabled === true")
        gui.shot("alone")

    with s.step("bob's clientd connects", critical=True):
        bob_clientd = s.program("clientd-bob", "comms-chat-lan-clientd", client + ["--profile", "bob", "--nick", "bob"], home=bob)
        s.wait_port(BOB_WS)
    with s.step("web: bob's page opens (his profile beside ana's), he starts in #default"):
        s.program("wui-bob", "comms-chat-lan-client-wui", ["--profile", "bob"], home=bob)
        s.wait_port(BOB_WUI)
        bob_page = s.browser().open(BOB_PAGE, 1200, 800, name="wui-bob")
        bob_page.wait("the joined line", "document.querySelector('#my-joined')?.textContent.includes('bob@127.0.0.1:47772')", timeout=15)
        bob_page.wait("#default in his list", f"!!{row_js('default')}")
        bob_page.wait("ana in his Users, a green dot", "[...document.querySelectorAll('#users li .title')].some(t => t.textContent.includes('ana') && t.querySelector('.dot.here'))")
        bob_page.wait("the page's title has the toggle just before Settings", "document.querySelector('#act-pane').nextElementSibling?.id === 'act-settings'")
        bob_page.wait("no header over the conversation", "!document.querySelector('.conv h1, .conv header, #title, #subtitle')")
    with s.step("web: bob's Settings: no Security; Me shows the server given on his clientd's command line; About has five"):
        bob_page.click("#act-settings")
        bob_page.wait("Settings open", "document.querySelector('#dlg-settings')?.open === true")
        bob_page.wait("no Security, the server in Me", f"!document.querySelector('#tab-security') && document.querySelector('#pf-server').value === {json.dumps(SERVER)} && document.querySelector('#pf-server-state').textContent.includes('Connected to')")
        bob_page.click("#tab-about")
        bob_page.wait("the five, read-only", "[...document.querySelectorAll('#about-list input')].map(i => i.readOnly && i.labels[0].textContent).join() === \"Storage,Server's id,Your id,Your key,Server's key\"")
        bob_page.shot("about")
        bob_page.key("Escape")
        bob_page.wait("Settings closed", "document.querySelector('#dlg-settings')?.open !== true")
    with s.step("TUI: bob's terminal UI opens on his clientd"):
        bob_tui = s.terminal("tui-bob", ["comms-chat-lan-client-tui", "--profile", "bob"], home=bob)
        s.wait("the title", lambda: "bob@127.0.0.1:47772" in bob_tui.screen_text(), timeout=15, seen=lambda: bob_tui.screen_text()[:300])
        s.wait("Channels over Users, ana in them", lambda: all(w in bob_tui.screen_text() for w in ("Channels", "Users", "● ana")), timeout=10, seen=lambda: bob_tui.screen_text()[:400])
        bob_tui.key("w", mods=["alt"])
        s.wait("Alt+W hid his list", lambda: "Users" not in bob_tui.screen_text(), timeout=8)
        bob_tui.key("w", mods=["alt"])
        s.wait("Alt+W showed it", lambda: "Users" in bob_tui.screen_text(), timeout=8)
    with s.step("someone else on the server: attach is on (window and page)"):
        s.wait("the window's attach on", lambda: attach_enabled(gui), timeout=8)
        ana_page.wait("the page's attach on", "document.querySelector('#attach')?.disabled === false")

    with s.step("GUI: ana makes a channel (Ctrl+N: Channel Name, nothing else; its name, Return)"):
        gui.key("n", mods=["ctrl"])
        s.wait("the channel name field", lambda: gui.find("Channel name"), timeout=8)
        gui.shot("new-channel", window="all")
        if gui.find("Anyone on this network", exact=False):
            raise AssertionError("explanations in the new-channel dialog")
        gui.type("lobby")
        # Return once the name is in the field (a Return sent ahead of the
        # text was lost once in the VM)
        s.wait("the name typed", lambda: any("lobby" in t for t in gui.texts()), timeout=8)
        gui.key("Return")
        ana_page.wait("the room in ana's page", "[...document.querySelectorAll('#channels li, #users li')].some(li => li.textContent.includes('lobby'))")
        s.wait("the title names the channel", lambda: gui.window()["caption"].endswith("ana@127.0.0.1:47772/#lobby"), timeout=8, seen=lambda: gui.window()["caption"])
        gui.shot("joined")
    with s.step("GUI: the pane hides (the conversation takes the width) and comes back"):
        gui.press("Hide the list (Alt+W)")
        s.wait("the lists gone", lambda: not gui.find("Channels", "list") and gui.find("Show the list (Alt+W)"), timeout=8)
        shown = gui.find("Show the list (Alt+W)")[0]["states"]
        if "pressed" in shown or "checked" in shown:
            raise AssertionError(f"the toggle still pressed with the list hidden: {shown}")
        gui.shot("pane-hidden")
        gui.press("Show the list (Alt+W)")
        s.wait("the lists back", lambda: gui.find("Channels", "list") and gui.find("Users", "list"), timeout=8)
        gui.key("w", mods=["alt"])
        s.wait("Alt+W hid them", lambda: not gui.find("Channels", "list"), timeout=8)
        gui.key("w", mods=["alt"])
        s.wait("Alt+W showed them", lambda: gui.find("Channels", "list") and gui.find("Users", "list"), timeout=8)
    with s.step("GUI: the window shrinks to its floor (320x300, the list hidden) with nothing overlapping; showing the list grows it"):
        before = gui.size()

        def boxes(*names):
            out = {}
            for name in names:
                found = gui.find(name)
                if not found:
                    raise AssertionError(f"no {name!r} in the small window")
                out[name] = found[0]["box"]
            return out

        def apart(a, b):
            return a[0] + a[2] <= b[0] + 1 or b[0] + b[2] <= a[0] + 1 or a[1] + a[3] <= b[1] + 1 or b[1] + b[3] <= a[1] + 1

        def check(where, found, width, height):
            for name, box in found.items():
                if box[0] < 0 or box[1] < 0 or box[0] + box[2] > width + 1 or box[1] + box[3] > height + 1:
                    raise AssertionError(f"{where}: {name!r} at {box} outside the {width}x{height} window")
            names = list(found)
            for i, one in enumerate(names):
                for other in names[i + 1:]:
                    if not apart(found[one], found[other]):
                        raise AssertionError(f"{where}: {one!r} {found[one]} overlaps {other!r} {found[other]}")

        def settled_size():
            seen = []

            def steady():
                seen.append(gui.size())
                return len(seen) >= 4 and len(set(seen[-4:])) == 1
            s.wait("the window's size settled", steady, timeout=8, every=0.2)
            return seen[-1]
        gui.key("w", mods=["alt"])
        s.wait("the list hidden", lambda: gui.find("Show the list (Alt+W)"), timeout=8)
        # a person's way: the window's bottom-right corner dragged up and
        # left past its floor (sway's interactive resize holds a window to
        # the minimum it states; its `resize set` command does not)
        # the band is outside the visible window where a shadow is drawn,
        # else just inside its edge: tried in that order
        pointer = s.pointer()
        for inset in (-3, 2):
            cx, cy, cw, ch = gui.window()["client"]
            x0, y0 = cx + cw - inset, cy + ch - inset
            pointer.move(x0, y0)
            time.sleep(0.3)
            pointer.button(True)
            for i in range(1, 11):
                pointer.move(x0 - (cw - 120) * i // 10, y0 - (ch - 120) * i // 10)
                time.sleep(0.05)
            pointer.button(False)
            width, height = settled_size()
            if (width, height) != tuple(before):
                break
            s.note(f"a drag from {inset} px inside the corner resized nothing")
        # a drag the compositor took only part of (seen once on a busy
        # machine, 2026-11-20: 414x300) is dragged on from where it stopped,
        # as a person would; a floor really wider stays wider and fails below
        for _ in range(2):
            if width <= 340:
                break
            cx, cy, cw, ch = gui.window()["client"]
            x0, y0 = cx + cw - 2, cy + ch - 2
            pointer.move(x0, y0)
            time.sleep(0.3)
            pointer.button(True)
            for i in range(1, 11):
                pointer.move(x0 - (cw - 120) * i // 10, y0 - (ch - 120) * i // 10)
                time.sleep(0.05)
            pointer.button(False)
            width, height = settled_size()
            s.note(f"dragged on: {width}x{height}")
        s.note(f"dragged to about 120x120, the window is {width}x{height}")
        if not (320 <= width <= 340 and 300 <= height <= 320):
            raise AssertionError(f"the floor with the list hidden: {width}x{height}, want about 320x300")
        check("the floor, the list hidden", boxes("Message", ATTACH, "Send the message (Return)", "Show the list (Alt+W)", "Settings (Ctrl+,)", "Maximize", "Close"), width, height)
        gui.shot("small", may_grow=True)
        gui.key("w", mods=["alt"])
        s.wait("the list shown", lambda: gui.find("Channels", "list"), timeout=8)
        width, height = settled_size()
        if width < 490:
            raise AssertionError(f"the list shown in a {width}x{height} window, under its 490 floor")
        found = boxes("Message", ATTACH, "Send the message (Return)", "Hide the list (Alt+W)", "Settings (Ctrl+,)", "Maximize", "Close")
        found["Channels"] = gui.find("Channels", "list")[0]["box"]
        check("the floor, the list shown", found, width, height)
        gui.shot("small-list", may_grow=True)
    with s.step("GUI: back to its first size, the list shown"):
        if not gui.find("Channels", "list"):
            gui.key("w", mods=["alt"])
            s.wait("the list shown", lambda: gui.find("Channels", "list"), timeout=8)
        s.session.msg(f"[con_id={gui.window()['id']}] resize set {before[0]} {before[1]}")
        s.wait("back to its size", lambda: gui.size() == tuple(before), timeout=8, seen=lambda: gui.size())
        # sway grows a floating window about its centre: back to the top left
        s.session.msg(f"[con_id={gui.window()['id']}] move position 0 0")
        s.wait("at the top left", lambda: gui.window()["frame"][:2] == [0, 0], timeout=8, seen=lambda: gui.window()["frame"])
    with s.step("web: bob joins the same channel; its row says two"):
        page_join(bob_page, "lobby")
        bob_page.wait("the channel open", f"{row_js('lobby')}?.getAttribute('aria-selected') === 'true'")
        bob_page.wait("two in the channel", f"{row_js('lobby')}?.querySelector('.count')?.textContent.includes('2')")
        bob_page.shot("room")
    with s.step("GUI: ana writes in the room, bob's page shows it"):
        click_node(gui, "Message")
        gui.type("hello from ana's window")
        gui.key("Return")
        bob_page.wait("ana's message", "document.querySelector('#messages')?.textContent.includes(\"hello from ana's window\")")
        gui.shot("sent")
    with s.step("GUI: ana's own message is at the conversation's right"):
        def mine_right():
            found = gui.find("hello from ana's window", exact=False)
            if not found:
                return False
            box, width = found[0]["box"], gui.window()["client"][2]
            return box[0] > width // 3 and box[0] + box[2] > width * 3 // 4
        s.wait("the bubble at the right", mine_right, timeout=8, seen=lambda: gui.find("hello from ana's window", exact=False))
    with s.step("web: bob answers, ana's page shows it"):
        page_write(bob_page, "hi ana, bob here")
        page_select(ana_page, "lobby")
        ana_page.wait("bob's answer", "document.querySelector('#messages')?.textContent.includes('hi ana, bob here')")
        bob_page.shot("answered")
    with s.step("web: own messages at the right, others' at the left, names for others only"):
        side = ("(() => { const l = document.querySelector('#messages').getBoundingClientRect();"
                " const at = (t) => [...document.querySelectorAll('#messages li')].find(li => li.textContent.includes(t))?.getBoundingClientRect();"
                " const mine = at('hi ana, bob here'), theirs = at(\"hello from ana's window\");"
                " return !!mine && !!theirs && mine.right > l.right - 40 && mine.left > l.left + l.width / 5 && theirs.left < l.left + 40; })()")
        bob_page.wait("bob's own at the right, ana's at the left", side)
        bob_page.wait("no name on his own", "[...document.querySelectorAll('#messages li.mine .name')].every(n => getComputedStyle(n).display === 'none')")
    with s.step("GUI: the window shows bob's answer (a screen reader reads it)"):
        s.wait("bob's answer in the window", lambda: any("hi ana, bob here" in t for t in gui.texts()), timeout=8)
        gui.shot("answered")
    with s.step("TUI: ana's terminal joins the room (Ctrl+N, no slash commands), reads it, writes in it"):
        tui.key("n", mods=["ctrl"])
        s.wait("the prompt", lambda: "Channel Name" in tui.screen_text(), timeout=8)
        tui.type("lobby")
        tui.key("Return")
        s.wait("the room's messages", lambda: "hi ana, bob here" in tui.screen_text(), timeout=10, seen=lambda: tui.screen_text()[-400:])
        tui.type("and from ana's terminal")
        tui.key("Return")
        bob_page.wait("the terminal's message", "document.querySelector('#messages')?.textContent.includes(\"and from ana's terminal\")")
        tui.shot("room")
    with s.step("TUI: bob's terminal reads the room"):
        bob_tui.key("n", mods=["ctrl"])
        s.wait("the prompt", lambda: "Channel Name" in bob_tui.screen_text(), timeout=8)
        bob_tui.type("lobby")
        bob_tui.key("Return")
        s.wait("the room's messages", lambda: "and from ana's terminal" in bob_tui.screen_text(), timeout=10)
        bob_tui.shot("room")

    with s.step("web: bob offers ana a small file from his conversation with her"):
        note = bob.folder / "note.txt"
        note.write_text("a small file from bob\n")
        page_select(bob_page, "ana")
        bob_page.wait("attach on", "document.querySelector('#attach')?.disabled === false")
        bob_page.click("#attach")
        bob_page.wait("the file dialog", "document.querySelector('#dlg-file')?.open === true")
        bob_page.eval(f"document.querySelector('#file-path').value = {json.dumps(str(note))}; document.querySelector('#file-form').requestSubmit(); true")
        bob_page.shot("offered")
    with s.step("GUI: ana opens bob's conversation and accepts the file; it lands in her Downloads"):
        s.wait("the offer in bob's line of the list", lambda: gui.find(" unread", "list item", exact=False), timeout=10)
        select_item(s, gui, "bob")
        s.wait("the title names bob", lambda: gui.window()["caption"].endswith("ana@127.0.0.1:47772/bob"), timeout=8, seen=lambda: gui.window()["caption"])
        s.wait("the offer", lambda: gui.find("Accept the file") and "showing" in gui.find("Accept the file")[0]["states"], timeout=10)
        gui.shot("offer")
        gui.press("Accept the file")
        landed = ana.folder / "Downloads" / "note.txt"
        s.wait("the file in ana's Downloads", lambda: landed.exists() and landed.read_text() == "a small file from bob\n", timeout=10)
    with s.step("GUI: hovering #lobby's row shows its Leave and Delete; #default has no Delete"):
        click_node(gui, "lobby", exact=False, role="list item")
        x, y, w, h = gui.find("lobby", "list item", exact=False)[0]["box"]
        s.pointer().move(gui.window()["client"][0] + x + 10, gui.window()["client"][1] + y + h // 2)
        s.wait("Leave and Delete", lambda: gui.find("Leave #lobby") and gui.find("Delete #lobby", exact=False), timeout=8)
        gui.shot("hover")
        dx, dy, dw, dh = gui.find("default", "list item", exact=False)[0]["box"]
        s.pointer().move(gui.window()["client"][0] + dx + 10, gui.window()["client"][1] + dy + dh // 2)
        s.wait("Leave #default alone", lambda: gui.find("Leave #default") and not gui.find("Delete #default", exact=False), timeout=8)
    with s.step("web: bob deletes #lobby from its row; both are moved into #default"):
        bob_page.eval(f"{row_js('lobby')}.querySelector('.row-delete').click(); true")
        bob_page.wait("the question", "document.querySelector('#dlg-delete')?.open === true")
        bob_page.shot("delete")
        bob_page.click("#delete-confirm")
        bob_page.wait("lobby gone from bob's list", f"!{row_js('lobby')}")
        ana_page.wait("lobby gone from ana's page", f"!{row_js('lobby')}", timeout=10)
        s.wait("lobby gone from ana's window", lambda: not gui.find("lobby", "list item", exact=False), timeout=10)
        s.wait("#default in ana's window", lambda: gui.find("default", "list item", exact=False), timeout=8)
        gui.shot("deleted")
    with s.step("GUI: Ctrl+, opens Settings, Escape closes it"):
        gui.key("comma", mods=["ctrl"])
        s.wait("Settings shown", lambda: len(gui.windows()) > 1 or gui.find("Nickname"), timeout=8)
        gui.key("Escape")
        s.wait("Settings closed", lambda: len(gui.windows()) == 1 and not gui.find("Nickname"), timeout=8)
    with s.step("web: Ctrl+, opens ana's Settings: no Files tab, Appearance Light (the default) or Dark only; the page's own keys gone (Alt+N, F1)"):
        ana_page.eval("document.querySelector('#composer').focus(); true")
        ana_page.key(",", modifiers=2, code="Comma")
        ana_page.wait("Settings open", "document.querySelector('#dlg-settings')?.open === true")
        ana_page.wait("the window's tabs: Me, Notifications, Appearance, Keyboard, About",
                      "[...document.querySelectorAll('#dlg-settings [role=tab]')].map(t => t.textContent).join('|') === 'Me|Notifications|Appearance|Keyboard|About'")
        ana_page.wait("Light and Dark only, Light the default", "[...document.querySelectorAll('input[name=theme]')].map(r => r.value).join('|') === 'light|dark' && "
                      "document.documentElement.dataset.theme === 'light'")
        ana_page.wait("Notifications has Let this browser show notifications (the owner, 2026-11-18), there while the browser has not been asked",
                      "(() => { const b = document.querySelector('#pf-browser'); return !!b && b.textContent === 'Let this browser show notifications' && "
                      "b.hidden === (!('Notification' in window) || Notification.permission !== 'default'); })()")
        ana_page.wait("no note on the browser's permission, the button alone (the owner, 2026-11-18)",
                      "document.querySelector('#pf-browser-note') === null && "
                      "!document.querySelector('#pane-notify').textContent.includes('This browser')")
        ana_page.key("Escape")
        ana_page.wait("Settings closed", "document.querySelector('#dlg-settings')?.open !== true")
        ana_page.key("F1")
        ana_page.key("n", modifiers=1, code="KeyN")
        time.sleep(0.5)
        ana_page.wait("F1 and Alt+N open nothing", "document.querySelector('dialog[open]') === null")
        ana_page.eval("document.querySelector('#composer').focus(); true")
        ana_page.key(",", modifiers=2, code="Comma")
        ana_page.wait("Settings open", "document.querySelector('#dlg-settings')?.open === true")
        ana_page.key("Escape")
        ana_page.wait("Settings closed", "document.querySelector('#dlg-settings')?.open !== true")
    with s.step("TUI: Ctrl+, opens Settings with the window's Me and Notifications (Connect, avatar colour, files under, the four checkboxes), Escape closes it"):
        tui.key("comma", mods=["ctrl"])
        s.wait("Settings shown", lambda: "Settings" in tui.screen_text() and "Nickname" in tui.screen_text(), timeout=8, seen=lambda: tui.screen_text()[:300])
        wanted = ("Connect", "Connected to", "Avatar colour", "Accept files under (KiB)", "Tell me about new messages", "Put a notification on the desktop")  # (the form scrolls for the rest)
        s.wait("the window's fields", lambda: all(w in tui.screen_text() for w in wanted), timeout=8,
               seen=lambda: [w for w in wanted if w not in tui.screen_text()])
        tui.shot("settings")
        s.check("Files" not in tui.screen_text(), "Settings still has a Files button (the window has none)", tui.screen_text()[-400:])
        tui.key("Escape")
        s.wait("Settings closed", lambda: "Nickname" not in tui.screen_text(), timeout=8)
    with s.step("TUI: only the window's keys: Ctrl+G opens nothing; a slash line is a message (no commands), Ctrl+L and Ctrl+C do nothing"):
        tui.key("g", mods=["ctrl"])
        time.sleep(0.5)
        s.check("Keyboard — Escape" not in tui.screen_text(), "Ctrl+G opened the keys", tui.screen_text()[-400:])
        tui.type("/files")
        tui.key("Return")
        s.wait("the slash line sent as ana's message", lambda: "me  /files" in tui.screen_text(), timeout=8, seen=lambda: tui.screen_text()[-400:])
        s.check("no such command" not in tui.screen_text(), "the terminal speaks of commands", tui.screen_text()[-400:])
        tui.key("l", mods=["ctrl"])
        tui.key("c", mods=["ctrl"])
        time.sleep(1)
        s.check(tui.alive() and bool(tui.windows()), "Ctrl+L or Ctrl+C ended the terminal UI")
    with s.step("TUI: the window's attach button beside the message box, the paper clip alone as the window's (the owner, 2026-11-18); Ctrl+O in a channel says files go to one peer"):
        clip = ("\U000f006a", "\u2307")  # GoFramework Glyphs' Paperclip, or its stand-in where the font has not got it
        s.wait("the paper clip beside the composer", lambda: any(c in tui.screen_text() for c in clip), timeout=8, seen=lambda: tui.screen_text()[-400:])
        s.check("Attach" not in tui.screen_text(), "the attach button has a word (the window's is the clip alone)", tui.screen_text()[-400:])
        tui.shot("attach")
        tui.key("o", mods=["ctrl"])
        s.wait("said", lambda: "files go to one peer" in tui.screen_text(), timeout=8, seen=lambda: tui.screen_text()[-400:])
    with s.step("GUI: Settings opens within the screen"):
        gui.press("Settings", exact=False)
        s.wait("Settings shown", lambda: len(gui.windows()) > 1 or gui.find("Nickname"), timeout=8)
        gui.dump("settings")
        gui.shot("settings", window="all")
        gui.key("Escape")
        s.wait("Settings closed", lambda: len(gui.windows()) == 1 and not gui.find("Nickname"), timeout=8)
    with s.step("GUI: the Users list has bob, connected, and his row's Block on hover"):
        s.wait("bob connected in Users (a green dot)", lambda: gui.find("bob, connected", "list item", exact=False), timeout=8)
        x, y, w, h = gui.find("bob", "list item", exact=False)[0]["box"]
        s.pointer().move(gui.window()["client"][0] + x + 10, gui.window()["client"][1] + y + h // 2)
        s.wait("Block bob", lambda: gui.find("Block bob", exact=False), timeout=8)
        gui.shot("users")

    with s.step("a stranger comes and goes: carol shows while here, and vanishes once she leaves without a word"):
        s.program("clientd-carol", "comms-chat-lan-clientd", client + ["--profile", "carol", "--nick", "carol"], home=people)
        carol_tui = s.terminal("tui-carol", ["comms-chat-lan-client-tui", "--profile", "carol"], home=people)
        s.wait("carol in ana's Users", lambda: gui.find("carol, connected", "list item", exact=False), timeout=15)
        carol_tui.key("x", mods=["alt"])  # Alt+X, every suite TUI's quit
        s.wait("carol gone from ana's Users", lambda: not gui.find("carol", "list item", exact=False), timeout=10)
        ana_page.wait("carol gone from ana's page", "![...document.querySelectorAll('#users li .title')].some(t => t.textContent.includes('carol'))", timeout=10)
    with s.step("no program opened a UDP socket (TCP only): the server, ana's and bob's clientd"):
        for name, program in (("the server", server), ("ana's clientd", ana_clientd), ("bob's clientd", bob_clientd)):
            n = udp_sockets(program.proc.pid)
            if n:
                raise AssertionError(f"{name} holds {n} UDP sockets")
    with s.step("bob quits his front ends, his clientd running: gray in ana's Users within seconds"):
        bob_page.check_errors("bob's page, before he leaves")
        bob_tui.key("q", mods=["ctrl"])  # the window's Ctrl+Q
        bob_page.eval("location.href = 'about:blank'; true")
        # a page gone without a goodbye is noticed by clientd's heartbeat
        # (5 s), then 2 s more: gray within about 8 s
        s.wait("bob gray in ana's window", lambda: gui.find("bob, not connected", "list item", exact=False), timeout=14)
        if not bob_clientd.alive():
            raise AssertionError("bob's clientd stopped: the step is about it running on")
    with s.step("bob leaves: in his conversation, ana's attach is greyed again"):
        bob_clientd.stop()
        s.wait("the window's attach greyed", lambda: not attach_enabled(gui), timeout=15)
        ana_page.wait("the page's attach disabled", "document.querySelector('#attach')?.disabled === true", timeout=15)
        s.wait("bob gray in ana's Users (not connected, a conversation)", lambda: gui.find("bob, not connected", "list item", exact=False), timeout=10)
        ana_page.wait("bob's gray dot on ana's page", "[...document.querySelectorAll('#users li .title')].some(t => t.textContent.includes('bob') && t.querySelector('.dot.history'))", timeout=10)
        gui.shot("bob-gone")
    with s.step("the server comes back with a new key: refused, the warning in the window, the terminal and the page; accepted in the page, connected again (goframework R203)"):
        keys = list(server_home.folder.rglob("key.pem"))
        s.check(len(keys) == 1, "the server's one key file", [str(k) for k in keys])
        server.stop()
        keys[0].unlink()
        server = s.program("server-new-key", "comms-chat-lan-server", ["--name", "smoke"], home=server_home)
        s.wait_port(47772)
        s.check(keys[0].exists(), "a new key made", str(keys[0]))
        s.wait("the window's strip", lambda: any("the server's key changed" in t for t in gui.texts()), timeout=20,
               seen=lambda: [t for t in gui.texts() if "key" in t.lower()])
        s.check(not any("Connected to 127.0.0.1:47772" in t for t in gui.texts()), "the window not connected while refused", None)
        s.wait("the terminal's warning", lambda: "WARNING: the server's key changed" in tui.screen_text(), timeout=15,
               seen=lambda: tui.screen_text()[:400])
        ana_page.wait("the page's strip", "!document.querySelector('#keychange').hidden && document.querySelector('#keychange-text').textContent.includes(\"the server's key changed\")", timeout=15)
        gui.shot("key-changed")
        ana_page.shot("key-changed")
        ana_page.click("#keychange-compare")
        ana_page.wait("the comparison, Not now focused", "document.querySelector('#dlg-key').open && document.activeElement?.id === 'key-later'")
        ana_page.click("#key-accept")
        ana_page.wait("the page's strip gone", "document.querySelector('#keychange').hidden", timeout=15)
        s.wait("the window's strip gone", lambda: not any("the server's key changed" in t for t in gui.texts()), timeout=15)
        s.wait("the terminal's warning gone", lambda: "WARNING: the server's key changed" not in tui.screen_text(), timeout=15)
        ana_page.wait("connected again: the joined line", "document.querySelector('#my-joined')?.textContent.includes('ana@127.0.0.1:47772')", timeout=20)
    with s.step("TUI: Alt+X (every suite TUI's quit) quits ana's terminal UI"):
        tui.key("x", mods=["alt"])
        s.wait("ended", lambda: not tui.alive() or not tui.windows(), timeout=10)
    with s.step("GUI: closing the window ends it, clientd serves on"):
        s.session.msg(f"[pid={gui.pid}] kill")
        s.wait("the GUI ended", lambda: not gui.alive(), timeout=10)
        ana_page.wait("the page still has the room", "[...document.querySelectorAll('#channels li, #users li')].some(li => li.textContent.includes('lobby'))")
    with s.step("web: no console error or uncaught exception in ana's page all along"):
        ana_page.check_errors("ana's page")
