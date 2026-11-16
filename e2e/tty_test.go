package e2e

// A terminal UI driven as a person drives it, for the smoke tests: the
// program runs in a pseudo-terminal (goframework's terminal-pty), what it
// draws goes into a terminal in memory (terminal/terminaltest), keys and
// clicks are written back. The same helper sits in office-calculator's e2e;
// goframework R236 asks apptest for it (until then, a copy per app).

import (
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	pty "goframework.io/terminal-pty"
	"goframework.io/terminal/terminaltest"
)

// tty is a terminal UI in a pseudo-terminal.
type tty struct {
	name     string
	terminal *pty.PTY
	screen   *terminaltest.Terminal
	ended    chan struct{}
}

// startTTY runs program in a terminal of 120 by 36 cells, with env, and
// stops it at the test's end.
func startTTY(t testing.TB, name, program string, env []string, args ...string) *tty {
	t.Helper()
	command := exec.Command(program, args...)
	command.Env = append(env, "TERM=xterm-256color", "COLORTERM=truecolor")
	terminal, err := pty.Start(command, pty.Size{Columns: 120, Rows: 36})
	if err != nil {
		t.Fatalf("%s: %v", name, err)
	}
	made := &tty{name: name, terminal: terminal, screen: terminaltest.New(120, 36), ended: make(chan struct{})}
	made.screen.RawOutput(true) // the program is in raw mode: it writes CR LF itself
	go made.read()
	t.Cleanup(made.stop)
	return made
}

func (thisRef *tty) read() {
	defer close(thisRef.ended)
	buffer := make([]byte, 64<<10)
	for {
		read, err := thisRef.terminal.Read(buffer)
		if read > 0 {
			thisRef.screen.Write(buffer[:read])
			if answers := thisRef.screen.Answers(); answers != "" {
				thisRef.terminal.Write([]byte(answers)) // the cursor's place, the colours: what a terminal answers
			}
		}
		if err != nil {
			return
		}
	}
}

func (thisRef *tty) stop() {
	select {
	case <-thisRef.ended:
	default:
		thisRef.terminal.Kill()
	}
	thisRef.terminal.Close()
	select {
	case <-thisRef.ended:
	case <-time.After(5 * time.Second):
	}
}

// text is the screen, a line a row.
func (thisRef *tty) text() string { return strings.Join(thisRef.screen.Screen(), "\n") }

// send writes what a key or keys send.
func (thisRef *tty) send(t testing.TB, what string) {
	t.Helper()
	if _, err := thisRef.terminal.Write([]byte(what)); err != nil {
		t.Fatalf("%s: typing: %v", thisRef.name, err)
	}
	if what == keyEscape {
		time.Sleep(150 * time.Millisecond) // else Escape and the next key read as Alt and that key
	}
}

// typeText types text a key at a time, as a person does.
func (thisRef *tty) typeText(t testing.TB, text string) {
	t.Helper()
	for _, r := range text {
		thisRef.send(t, string(r))
		time.Sleep(15 * time.Millisecond)
	}
}

// The keys' sequences, as xterm sends them.
const (
	keyEnter     = "\r"
	keyEscape    = "\x1b"
	keyTab       = "\t"
	keyBackspace = "\x7f"
)

// ctrl is Ctrl and a letter.
func ctrl(letter byte) string { return string(rune(letter & 0x1f)) }

// waitFor waits until the screen holds every one of want, or fails the
// test after timeout with the screen as it is.
func (thisRef *tty) waitFor(t testing.TB, step string, timeout time.Duration, want ...string) {
	t.Helper()
	thisRef.waitUntil(t, step, timeout, func(screen string) bool {
		for _, each := range want {
			if !strings.Contains(screen, each) {
				return false
			}
		}
		return true
	})
}

// waitUntil waits until holds says yes of the screen.
func (thisRef *tty) waitUntil(t testing.TB, step string, timeout time.Duration, holds func(screen string) bool) {
	t.Helper()
	deadline := time.Now().Add(timeout)
	for {
		screen := thisRef.text()
		if holds(screen) {
			return
		}
		select {
		case <-thisRef.ended:
			thisRef.save("failed-" + step)
			t.Fatalf("%s: %s: the program ended; the screen:\n%s", thisRef.name, step, screen)
		default:
		}
		if time.Now().After(deadline) {
			thisRef.save("failed-" + step)
			t.Fatalf("%s: %s: not within %v; the screen:\n%s", thisRef.name, step, timeout, screen)
		}
		time.Sleep(25 * time.Millisecond)
	}
}

// where finds text on the screen: its first cell's column and row.
func (thisRef *tty) where(text string) (column, row int, found bool) {
	for y, line := range thisRef.screen.Screen() {
		if at := strings.Index(line, text); at >= 0 {
			return len([]rune(line[:at])), y, true
		}
	}
	return 0, 0, false
}

// click clicks the middle of text where the screen shows it (SGR mouse,
// which terminal-ui asks for).
func (thisRef *tty) click(t testing.TB, text string) {
	t.Helper()
	column, row, found := thisRef.where(text)
	if !found {
		t.Fatalf("%s: no %q on the screen:\n%s", thisRef.name, text, thisRef.text())
	}
	x, y := column+len([]rune(text))/2+1, row+1
	thisRef.send(t, fmt.Sprintf("\x1b[<0;%d;%dM", x, y))
	time.Sleep(20 * time.Millisecond)
	thisRef.send(t, fmt.Sprintf("\x1b[<0;%d;%dm", x, y))
}

// save writes the screen as HTML and text into SMOKE_OUT, when it is set
// (goframework's tools/pretry.py sets it; a plain go test keeps nothing).
func (thisRef *tty) save(step string) {
	folder := os.Getenv("SMOKE_OUT")
	if folder == "" {
		return
	}
	if err := os.MkdirAll(folder, 0o755); err != nil {
		return
	}
	base := filepath.Join(folder, thisRef.name+"-"+step)
	os.WriteFile(base+".html", []byte(thisRef.screen.HTML()), 0o644)
	os.WriteFile(base+".txt", []byte(thisRef.text()+"\n"), 0o644)
}

// quit ends the program with keys, and fails when it does not end.
func (thisRef *tty) quit(t testing.TB, keys string) {
	t.Helper()
	thisRef.send(t, keys)
	select {
	case <-thisRef.ended:
	case <-time.After(10 * time.Second):
		t.Fatalf("%s: did not end after %q; the screen:\n%s", thisRef.name, keys, thisRef.text())
	}
	if code, err := thisRef.terminal.Wait(); err != nil && !errors.Is(err, io.EOF) || code != 0 {
		t.Errorf("%s: ended with %d (%v)", thisRef.name, code, err)
	}
}
