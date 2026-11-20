"""comms-chat-lan on Windows 11, run by goframework's tools/pretry.py
--steps w11 (its docstring says what `s` gives): the server and ana's
clientd (given --server) on the loopback interface in fresh homes in the
desktop session; the desktop UI opens within the screen, joined; ana makes
#lobby (Ctrl+N); its row's Delete asks "Delete #lobby?" with No focused;
Enter keeps the channel; asked again, No's focus is shown (the Tab-diff:
No's pixels change when Tab takes the focus to Yes, and Yes's then) and
Escape keeps it; the terminal UI in Windows' default terminal (Windows
Terminal, started as a person starts it: its picture); the web page in
w11's Edge.

    python3 ~/go/src/goframework.io/tools/pretry.py comms-chat-lan --steps w11
"""

import time

SERVER = "127.0.0.1:47772"
PAGE = "http://127.0.0.1:47775/"   # the default profile's page (chat.WebPorts)


def terminal(s, program, home, args=()):
    """A terminal UI started as a person starts it (Start-Process: a console
    program gets Windows' default terminal, Windows Terminal on Windows 11),
    in the desktop session; its pid and its terminal's window, once drawn."""
    argument = f" -ArgumentList '{' '.join(args)}'" if args else ""
    code, out = s.call("powershell.exe", ["-NoProfile", "-Command",
                                          f"(Start-Process -FilePath '{s.bins}\\{program}.exe'{argument} -PassThru).Id"], home=home)
    s.check(code == 0 and out.strip().isdigit(), f"{program} started", out[-300:])
    pid = int(out.strip())

    def window():
        hosts = [int(p) for p in s.ps("(Get-Process WindowsTerminal, conhost -ErrorAction SilentlyContinue).Id").split()]
        found = [w for w in s.windows(hosts) if w["frame"][2] > 200]
        return found[-1] if found else None
    w = s.wait("its terminal's window", window, timeout=30)
    time.sleep(3)  # its first screen drawn
    alive = s.ps(f"if (Get-Process -Id {pid} -ErrorAction SilentlyContinue) {{ 'alive' }}")
    s.check("alive" in alive, f"{program} runs in its terminal")
    s.note(f"{program}: in {w['caption']!r} at {w['frame']}")
    return {"pid": pid, **w}


def smoke(s):
    server_home, ana = s.home("server"), s.home("ana")
    gui = None

    with s.step("server and ana's clientd start in fresh homes", critical=True):
        s.program("server", "comms-chat-lan-server", ["--name", "smoke"], home=server_home)
        s.wait_port(47772, timeout=30)
        s.program("clientd", "comms-chat-lan-clientd", ["--server", SERVER, "--nick", "ana"], home=ana)
        s.wait_port(47774, timeout=30)
    with s.step("GUI: the window opens, joined to the server", critical=True, timeout=90):
        gui = s.gui("gui", "comms-chat-lan-client-gui", home=ana)
        s.wait("joined", lambda: gui.window()["caption"].startswith("ana@127.0.0.1:47772"), timeout=30,
               seen=lambda: gui.window()["caption"])
        gui.dump("first")
    with s.step("GUI: its window fits the screen"):
        gui.shot("main")

    def lobby():
        return [n for n in gui.find("lobby", "listitem", exact=False) if n["path"][0] == 0]

    with s.step("GUI: ana makes #lobby (Ctrl+N, its name, Return)", critical=True, timeout=90):
        gui.key("n", mods=["ctrl"])
        s.wait("the channel name field", lambda: gui.find("Channel name"), timeout=10, seen=lambda: gui.texts()[:30])
        gui.type("lobby")
        s.wait("the name typed", lambda: any("lobby" in t for t in gui.texts()), timeout=10)
        gui.key("Return")
        s.wait("in #lobby", lambda: gui.window()["caption"].endswith("/#lobby") and lobby(), timeout=15,
               seen=lambda: gui.window()["caption"])

    def question():
        """The question's No and Yes, where the window draws them."""
        return ([n for n in gui.find("No", "button") if n["box"][2] > 0],
                [n for n in gui.find("Yes", "button") if n["box"][2] > 0])

    def ask():
        """#lobby's Delete (its row's button, the row selected), once the
        question shows with No focused; the question's window."""
        delete = s.wait("#lobby's Delete", lambda: gui.find("Delete #lobby", exact=False), timeout=10,
                        seen=lambda: [n["name"] for n in gui.tree() if n["role"] == "button"][:30])
        gui.act(delete[0])
        s.wait("the question", lambda: gui.find("Delete #lobby?") and all(question()), timeout=10, seen=lambda: gui.texts()[-12:])
        s.wait("No focused", lambda: question()[0] and "focused" in question()[0][0]["states"], timeout=10,
               seen=lambda: [(n["name"], n["states"]) for n in gui.find("No") + gui.find("Yes")])
        time.sleep(0.5)  # the frame drawn
        windows = gui.windows()
        index = question()[0][0]["path"][0]
        return windows[index] if index < len(windows) else gui.window()

    def kept(how):
        s.wait("the question gone", lambda: not gui.find("Delete #lobby?"), timeout=10, seen=lambda: gui.texts()[-8:])
        time.sleep(1)
        s.check(lobby(), f"{how}: #lobby still listed", gui.texts()[:30])

    with s.step("GUI: #lobby's Delete asks, No focused; Enter keeps the channel", timeout=90):
        w = ask()
        gui.shot("delete-asked", window="all")
        gui.key("Return", window=w)
        kept("Enter")
    with s.step("GUI: Delete again: No shows its focus as the question opens (the Tab-diff: its pixels change when "
                "Tab takes the focus to Yes, and Yes's then); Escape keeps the channel", timeout=90):
        w = ask()
        no, yes = question()
        gui.focus_ring(no[0], yes[0], window=w)
        gui.key("Escape", window=w)
        kept("Escape")

    with s.step("TUI: the terminal UI opens in Windows' terminal (Windows Terminal, the default)", timeout=90):
        tui = terminal(s, "comms-chat-lan-client-tui", ana)
        s.shot("tui-main", box=tui["frame"])

    with s.step("web: the page opens in Edge", timeout=180):
        s.program("wui", "comms-chat-lan-client-wui", home=ana)
        s.wait_port(47775, timeout=30)
        dom = s.page(PAGE, "wui-main")
        s.check('id="channels"' in dom, "the page's channels", dom[:600])
