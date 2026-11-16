package chatui

import (
	"os"
	"runtime"
	"strconv"
	"strings"

	"github.com/codemodify/comms-chat-lan/chat"
	widgets "goframework.io/desktop-ui-widgets"
	"goframework.io/desktop-ui-widgets/owntheme"
	"goframework.io/desktop-ui/layout"
	"goframework.io/desktop-ui/style"
	"goframework.io/desktop-ui/widget"
	paint2d "goframework.io/graphics-paint2d"
)

// Settings is the one place a person changes what the LAN sees of them,
// what the app may interrupt them for and how the window looks, and reads
// the keys, the security notes and the versions: what the menus led to
// before 2026-11-14 (the owner: no menus; a Settings button in the title
// bar). Who you are and the notifications are stored by clientd, so the
// terminal and the web UI agree; the theme is this program's own.

// The pages, in their order.
const (
	tabMe = iota
	tabNotifications
	tabAppearance
	tabKeyboard
	tabAbout
)

// themeFile is where the window keeps a theme of its own (SetThemeFile);
// "" keeps none past the run.
var themeFile string

// SetThemeFile says where the window keeps the theme picked in Settings ›
// Appearance (style.SaveThemeOverride's file; ThemeFile is the program's).
func SetThemeFile(path string) { themeFile = path }

// ThemeFile is the GUI's theme file:
// ~/.config/comms-chat-lan/comms-chat-lan-client-gui-theme.json.
func ThemeFile() string { return chat.ConfigFile("comms-chat-lan-client-gui-theme.json") }

// StartTheme is the theme the window starts with: the one its file keeps
// (a pack of its own, or none: the shared theme, look.json), else Breeze
// light, the owner's light default for every app (2026-11-15), whatever
// look.json says.
func StartTheme(path string) style.ThemeOverride {
	if path != "" {
		if _, err := os.Stat(path); err == nil {
			if kept, err := style.LoadThemeOverride(path); err == nil {
				return kept
			}
		}
	}
	return style.ThemeOverride{Pack: lightPack()}
}

// lightPack is the default theme: Breeze light ("breeze6") wherever
// Breeze is linked (every system, through desktop-ui-themes-all), else the
// system's own light look, else any light pack; "" when there is none.
func lightPack() string {
	candidates := []string{"breeze6"}
	switch runtime.GOOS {
	case "windows":
		candidates = append(candidates, "fluent", "win10")
	case "darwin":
		candidates = append(candidates, "tahoe", "bigsur")
	default:
		candidates = append(candidates, "adwaita", "breeze")
	}
	for _, name := range candidates {
		if pack, ok := style.LoadTheme(name); ok && pack.Palette == style.ThemeLight {
			return pack.Name
		}
	}
	for _, pack := range style.ListThemes() {
		if pack.Palette == style.ThemeLight {
			return pack.Name
		}
	}
	return ""
}

// showSettings opens Settings at page tab.
func (s *session) showSettings(tab int) {
	s.reloadKeys()
	s.mu.Lock()
	self := s.self
	s.mu.Unlock()
	st, _ := s.cli.Status()

	prefs, err := s.cli.NotifyPrefs()
	if err != nil {
		prefs = chat.DefaultNotifyPrefs()
	}

	// You.
	nick := widgets.NewTextField(self.Nick, "your name on this network", nil)
	nick.SetAccessibleName("Nickname")
	another := widgets.NewIconButton(style.IconDice, "Pick another random name", func() { nick.SetText(chat.RandomNick()) })
	nickRow := widgets.NewRow(nick, another).WithGap(6).WithAlign(layout.AlignCenter)
	nickRow.AddFlex(nick, 1)

	colors := chat.AvatarColors()
	colorNames := make([]string, len(colors))
	selected := 0
	for i, c := range colors {
		colorNames[i] = colorName(c)
		if c == self.Color {
			selected = i
		}
	}
	colorBox := widgets.NewComboBox(colorNames, selected, nil)
	colorBox.SetAccessibleName("Avatar colour")

	auto := widgets.NewTextField(strconv.FormatInt(self.AutoAcceptFiles/1024, 10), "0", nil)
	auto.SetAccessibleName("Accept files smaller than, in KiB")

	// The server, typed (TCP only, no discovery: the owner, 2026-11-16):
	// Connect makes it the server at once and says what came of it.
	server := widgets.NewTextField(chat.OrNone(st.ServerSet, ""), "host:port, like 192.168.1.20:47772", nil)
	server.SetAccessibleName("Server")
	result := widgets.NewLabel(serverState(st))
	result.Wrap = true
	result.Tone = serverTone(st)
	compare := widgets.NewButton("Compare Keys…", nil)
	compare.Icon = style.IconKey
	compare.SetVisible(st.KeyChange != nil)
	var overlay *widgets.Overlay
	about, refreshAbout := aboutPage(st)
	compare.OnClick = func() {
		s.closeOverlay(overlay)
		s.showKeyChange()
	}
	setServer := func(done func()) {
		addr, err := chat.ServerAddress(server.Text)
		if err != nil {
			result.SetText(err.Error())
			result.Tone = widgets.ToneDanger
			return
		}
		server.SetText(addr)
		result.SetText("Connecting to " + addr + "…")
		result.Tone = widgets.ToneMuted
		s.async(func() (any, error) { return s.cli.SetServer(addr) }, func(v any, err error) {
			r, _ := v.(chat.ServerResult)
			switch {
			case err != nil:
				result.SetText(err.Error())
				result.Tone = widgets.ToneDanger
			case r.Connected:
				result.SetText("Connected to " + r.Server + ".")
				result.Tone = widgets.ToneSuccess
			default:
				result.SetText(capital(r.Problem) + ".")
				result.Tone = widgets.ToneDanger
			}
			s.reloadKeys()
			if now, err := s.cli.Status(); err == nil {
				refreshAbout(now)
			}
			compare.SetVisible(r.KeyChange || s.keyChangeShown())
			s.drawStatus()
			if done != nil {
				done()
			}
		})
	}
	connect := widgets.NewButton("Connect", func() { setServer(nil) })
	serverRow := widgets.NewRow(server, connect).WithGap(6).WithAlign(layout.AlignCenter)
	serverRow.AddFlex(server, 1)

	you := widgets.NewForm()
	you.AddRow("Server", serverRow)
	you.AddWide(widgets.NewRow(result, compare).WithGap(8).WithAlign(layout.AlignCenter))
	you.AddRow("Nickname", nickRow)
	you.AddRow("Avatar colour", colorBox)
	you.AddRow("Accept files under (KiB)", auto)
	noAccount := widgets.NewLabel("There is no account to sign in to. A nickname and a colour are the whole of your identity here, and anyone on the network can claim any of both.")
	noAccount.Wrap = true
	noAccount.Tone = widgets.ToneMuted
	you.AddWide(noAccount)

	// Notifications.
	notify := widgets.NewCheckbox("Tell me about new messages", prefs.Enabled, nil)
	desktop := widgets.NewCheckbox("Put a notification on the desktop", prefs.Desktop, nil)
	direct := widgets.NewCheckbox("Only for one-to-one messages, not channels", prefs.DirectOnly, nil)
	mention := widgets.NewCheckbox("…but still when a channel message names me", prefs.Mentions, nil)
	notices := widgets.NewColumn(notify, desktop, direct, mention).WithGap(8)

	// Appearance: the program's own theme over the shared one (goframework
	// R218, desktop-ui-widgets/owntheme). It applies at once.
	look := owntheme.New(s.app, themeFile, "comms-chat-lan")
	lookNote := widgets.NewLabel("A theme picked here is this window's alone and applies at once; Save is not needed for it. Until one is picked, comms-chat-lan is in Breeze light.")
	lookNote.Tone = widgets.ToneMuted
	lookNote.Wrap = true
	appearance := widgets.NewColumn(lookNote, look.Component()).WithGap(8)
	appearance.AddFlex(look.Component(), 1)

	tabs := widgets.NewTabView(
		widgets.Tab{Title: "Me", Content: widgets.NewPad(10, you)},
		widgets.Tab{Title: "Notifications", Content: widgets.NewPad(10, notices)},
		widgets.Tab{Title: "Appearance", Content: widgets.NewPad(10, appearance)},
		widgets.Tab{Title: "Keyboard", Content: widgets.NewPad(10, textPage("Keyboard", keysText))},
		widgets.Tab{Title: "About", Content: widgets.NewPad(10, about)},
	)
	tabs.Select(tab)

	save := func() {
		s.closeOverlay(overlay)
		// a server typed and not connected yet: Save sets it too
		if addr, err := chat.ServerAddress(server.Text); err == nil && addr != st.ServerSet {
			setServer(func() {
				if s.keyChangeShown() {
					s.showKeyChange()
				}
			})
		}

		next := self
		next.Nick = strings.TrimSpace(nick.Text)
		if i := colorBox.Selected; i >= 0 && i < len(colors) {
			next.Color = colors[i]
		}
		if kib, err := strconv.ParseInt(strings.TrimSpace(auto.Text), 10, 64); err == nil && kib >= 0 {
			next.AutoAcceptFiles = kib * 1024
		}
		nextPrefs := chat.NotifyPrefs{
			Enabled: notify.Checked, Desktop: desktop.Checked,
			DirectOnly: direct.Checked, Mentions: mention.Checked,
		}
		s.async(func() (any, error) {
			if _, err := s.cli.SetNotifyPrefs(nextPrefs); err != nil {
				return nil, err
			}
			return s.cli.SetIdentity(next)
		}, func(v any, err error) {
			if err != nil {
				s.warn("Settings were not saved", err.Error())
				return
			}
			if id, ok := v.(chat.Identity); ok {
				s.mu.Lock()
				s.self = id
				s.mu.Unlock()
			}
			s.drawStatus()
			s.reloadMessages()
		})
	}

	card := dialogCard("Settings", newSized(640, 440, tabs),
		widgets.NewButton("Cancel", func() { s.closeOverlay(overlay) }),
		widgets.NewButton("Save", save))
	overlay = widgets.NewOverlay(card)
	overlay.Modal = true
	if tab == tabMe && st.ServerSet == "" {
		// no server yet: the first thing to type (nothing is automatic)
		overlay.InitialFocus = server
	} else if tab == tabMe {
		overlay.InitialFocus = nick
	} else {
		overlay.InitialFocus = tabs.Bar()
	}
	s.showOverlay(overlay)
	s.settings = tabs
}

// textPage is a page of paragraphs a person can select a line of and
// scroll.
func textPage(name, body string) widget.Component {
	view := widgets.NewTextView(body, "")
	view.SetAccessibleName(name)
	return view
}

// sized lays its child out in a box of its own size (1x design lengths,
// within what the window allows): Settings' pages differ in height, and
// the dialog should not jump as the tabs change.
type sized struct {
	widget.Base
	w, h float32
}

func newSized(w, h float32, child widget.Component) *sized {
	b := &sized{w: w, h: h}
	b.Init(b)
	b.Add(child)
	return b
}

func (b *sized) Measure(c layout.Constraints) paint2d.Point {
	lk := b.Look()
	w, h := style.Dip(lk, b.w), style.Dip(lk, b.h)
	if c.HasMaxW() && w > c.MaxW {
		w = c.MaxW
	}
	if c.HasMaxH() && h > c.MaxH {
		h = c.MaxH
	}
	b.Children()[0].Measure(layout.Tight(w, h))
	return paint2d.Pt(w, h)
}

func (b *sized) Arrange(r paint2d.Rect) {
	b.SetBounds(r)
	b.Children()[0].Arrange(paint2d.XYWH(0, 0, r.Dx(), r.Dy()))
}

func (b *sized) Paint(*paint2d.Context) {}

// serverState is Me's line under the server: connected to it, or why not.
func serverState(st chat.DaemonStatus) string {
	switch {
	case st.KeyChange != nil:
		return chat.KeyChangeHeadline(*st.KeyChange) + " Compare the keys before accepting."
	case st.Connected:
		return "Connected to " + chat.OrNone(st.ServerAddr, st.ServerSet) + "."
	case st.ServerSet == "":
		return "No server set: type its address (host, or host:port; the port is 47772 unless the server says otherwise) and Connect."
	case st.ServerFrom != "" && st.ServerFrom != "settings":
		return "Given with " + st.ServerFrom + " for this run. " + capital(chat.OrNone(st.Note, "not connected")) + "."
	}
	return capital(chat.OrNone(st.Note, "not connected")) + "."
}

func serverTone(st chat.DaemonStatus) widgets.LabelTone {
	switch {
	case st.Connected && st.KeyChange == nil:
		return widgets.ToneSuccess
	case st.ServerSet == "":
		return widgets.ToneMuted
	}
	return widgets.ToneDanger
}

// capital is s with its first letter a capital.
func capital(s string) string {
	if s == "" {
		return s
	}
	return strings.ToUpper(s[:1]) + s[1:]
}

// aboutPage is Settings › About: the five things chat.AboutItems names,
// each in a field a person can select and copy, and nothing else (the
// owner, 2026-11-16).
// The fields follow a later status (refresh): a server connected from Me
// meanwhile has its id and key there at once.
func aboutPage(st chat.DaemonStatus) (page widget.Component, refresh func(chat.DaemonStatus)) {
	form := widgets.NewForm()
	var fields []*widgets.TextField
	for _, item := range chat.AboutItems(st) {
		field := widgets.NewTextField(item[1], "", nil)
		field.ReadOnly = true
		field.SetAccessibleName(item[0])
		form.AddRow(item[0], field)
		fields = append(fields, field)
	}
	return form, func(st chat.DaemonStatus) {
		for i, item := range chat.AboutItems(st) {
			fields[i].SetText(item[1])
		}
	}
}
