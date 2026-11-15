package chatui

import (
	"sync"

	"github.com/codemodify/comms-chat-lan/chatclient"
	"goframework.io/desktop-ui"
	"goframework.io/desktop-ui-widgets"
	"goframework.io/desktop-ui/style"
	"goframework.io/desktop-ui/widget"
)

// Starting is the window's first state, while clientd is started when it
// is not running and the first connection is made (goframework R115): it
// says "Connecting…", or "Starting comms-chat-lan-clientd…" when it starts
// it, then gives the window to the chat (Open). When that fails the window
// stays, saying why in the daemon's own words ("comms-chat-lan-clientd not
// found next to this program or on PATH"), with Retry.
type Starting struct {
	app     *ui.Application
	win     *ui.Window
	connect func(starting func()) (*chatclient.Client, error)

	status, detail *widgets.Label
	retry          *widgets.IconButton
	root           widget.Component

	mu      sync.Mutex
	cli     *chatclient.Client
	running sync.WaitGroup
}

// Start shows the starting state in win and makes the connection with
// connect in the background, which tells starting when it starts clientd.
func Start(a *ui.Application, win *ui.Window, connect func(starting func()) (*chatclient.Client, error)) *Starting {
	s := &Starting{app: a, win: win, connect: connect}
	s.status = widgets.NewTitle("Connecting to comms-chat-lan-clientd…")
	s.detail = widgets.NewLabel("")
	s.retry = widgets.NewIconButton(style.IconSync, "Retry", s.attempt)
	s.retry.SetVisible(false)
	buttons := widgets.NewRow(s.retry).WithGap(8)
	buttons.AddFlex(widgets.NewSpacer(), 1)
	s.root = widgets.NewColumn(s.status, s.detail, buttons).WithGap(12).WithPadding(32, 32, 32, 32)
	win.SetContent(s.root)
	s.attempt()
	return s
}

// attempt makes the connection once, in the background.
func (s *Starting) attempt() {
	s.retry.SetVisible(false)
	s.status.SetText("Connecting to comms-chat-lan-clientd…")
	s.detail.SetText("")
	s.running.Add(1)
	go func() {
		defer s.running.Done()
		cli, err := s.connect(func() {
			s.app.Post(func() { s.status.SetText("Starting " + chatclient.DaemonName + "…") })
		})
		s.app.Post(func() {
			if err != nil {
				s.status.SetText("comms-chat-lan cannot reach " + chatclient.DaemonName)
				s.detail.SetText(err.Error())
				s.retry.SetVisible(true)
				return
			}
			s.mu.Lock()
			s.cli = cli
			s.mu.Unlock()
			s.win.SetContent(Open(s.app, s.win, cli))
		})
	}()
}

// Wait waits for the attempt under way; what it found is posted to the
// application (a headless frame drains it with PumpOnce).
func (s *Starting) Wait() { s.running.Wait() }

// Client is the connection once made, else nil.
func (s *Starting) Client() *chatclient.Client {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.cli
}

// Status and Detail are what the starting state says now.
func (s *Starting) Status() string { return s.status.Text }
func (s *Starting) Detail() string { return s.detail.Text }

// Retrying tells whether Retry is offered.
func (s *Starting) Retrying() bool { return s.retry.Visible() }
