package chattui

import (
	"sync"

	"github.com/codemodify/comms-chat-lan/chatclient"
	"goframework.io/graphics-fonts/goframeworkglyphs"
	ui "goframework.io/terminal-ui"
	widgets "goframework.io/terminal-ui-widgets"
)

// Starting is the terminal's first state, while clientd is started when it
// is not running and the first connection is made (goframework R115): it
// says "Connecting…", or "Starting comms-chat-lan-clientd…" when it starts
// it, then gives the screen to the chat (New). When that fails the screen
// stays, saying why in the daemon's own words, with Retry (Ctrl+Q or Alt+X quits).
type Starting struct {
	app     *ui.App
	connect func(starting func()) (*chatclient.Client, error)

	root           *ui.Flex
	page           *ui.Flex
	status, detail *widgets.Label
	retry          *widgets.Button

	mu      sync.Mutex
	cli     *chatclient.Client
	running sync.WaitGroup
}

// NewStarting builds the starting state in app; Start (on the app's
// goroutine) makes the connection with connect in the background, which
// tells starting when it starts clientd.
func NewStarting(app *ui.App, connect func(starting func()) (*chatclient.Client, error)) *Starting {
	s := &Starting{app: app, connect: connect}
	terminalKeys(app)
	s.status = widgets.NewLabel("Connecting to comms-chat-lan-clientd…")
	s.detail = widgets.NewLabel("")
	s.detail.SetWrap(true)
	s.retry = iconButton(goframeworkglyphs.Refresh, "Retry", s.Start)
	s.retry.SetHidden(true)
	s.page = ui.Column(s.status, s.detail, s.retry)
	s.page.SetGap(1)
	s.root = ui.Column(s.page)
	s.root.SetWidth(ui.Fill(1))
	s.root.SetHeight(ui.Fill(1))
	return s
}

// Root is the widget to run in the app.
func (s *Starting) Root() ui.Widget { return s.root }

// Start makes the connection once, in the background.
func (s *Starting) Start() {
	s.retry.SetHidden(true)
	s.status.SetText("Connecting to comms-chat-lan-clientd…")
	s.detail.SetText("")
	s.running.Add(1)
	go func() {
		defer s.running.Done()
		cli, err := s.connect(func() {
			s.app.Do(func() { s.status.SetText("Starting " + chatclient.DaemonName + "…") })
		})
		s.app.Do(func() {
			if err != nil {
				s.status.SetText("comms-chat-lan cannot reach " + chatclient.DaemonName)
				s.detail.SetText(err.Error())
				s.retry.SetHidden(false)
				s.retry.Focus()
				return
			}
			s.mu.Lock()
			s.cli = cli
			s.mu.Unlock()
			view := New(s.app, cli)
			s.root.Remove(s.page)
			s.root.Add(view.Root())
			view.Start()
		})
	}()
}

// Wait waits for the attempt under way; what it found is handed to the
// app with Do.
func (s *Starting) Wait() { s.running.Wait() }

// Client is the connection once made, else nil.
func (s *Starting) Client() *chatclient.Client {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.cli
}

// Status and Detail are what the starting state says now; Retrying tells
// whether Retry is offered.
func (s *Starting) Status() string { return s.status.Text() }
func (s *Starting) Detail() string { return s.detail.Text() }
func (s *Starting) Retrying() bool { return !s.retry.Hidden() }
