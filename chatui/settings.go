package chatui

import (
	"os"
	"runtime"
	"strconv"
	"strings"

	"github.com/codemodify/comms-chat-lan/chat"
	"goframework.io/desktop-ui-widgets"
	"goframework.io/desktop-ui-widgets/owntheme"
	"goframework.io/desktop-ui/layout"
	"goframework.io/desktop-ui/style"
	"goframework.io/desktop-ui/widget"
	"goframework.io/graphics-paint2d"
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
	tabSecurity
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
	self, own, server, change := s.self, s.ownKey, s.serverKey, s.keyChange
	s.mu.Unlock()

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

	you := widgets.NewForm()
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

	// Security: the keys to compare, then what the chat does and does not do.
	security := widgets.NewColumn().WithGap(8)
	if change != nil {
		compare := widgets.NewButton("Compare Keys…", s.showKeyChange)
		compare.Icon = style.IconKey
		compare.Primary = true
		security.Add(compare)
	}
	securityView := textPage("Security", "Encrypted (TLS 1.3), keys pinned.\n\n"+
		chat.FingerprintsText(own, server, change)+"\n\n"+securityText)
	security.AddFlex(securityView, 1)

	tabs := widgets.NewTabView(
		widgets.Tab{Title: "Me", Content: widgets.NewPad(10, you)},
		widgets.Tab{Title: "Notifications", Content: widgets.NewPad(10, notices)},
		widgets.Tab{Title: "Appearance", Content: widgets.NewPad(10, appearance)},
		widgets.Tab{Title: "Security", Content: widgets.NewPad(10, security)},
		widgets.Tab{Title: "Keyboard", Content: widgets.NewPad(10, textPage("Keyboard", keysText))},
		widgets.Tab{Title: "About", Content: widgets.NewPad(10, textPage("About", s.aboutText()))},
	)
	tabs.Select(tab)

	var overlay *widgets.Overlay
	save := func() {
		s.closeOverlay(overlay)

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
	if tab == tabMe {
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
