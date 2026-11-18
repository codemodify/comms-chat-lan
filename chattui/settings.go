package chattui

import (
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"github.com/codemodify/comms-chat-lan/chat"
	"goframework.io/graphics-fonts/goframeworkglyphs"
	ui "goframework.io/terminal-ui"
	widgets "goframework.io/terminal-ui-widgets"
	"goframework.io/vfs"
	disk "goframework.io/vfs-source-disk"
)

// Settings, on the terminal: the button at the right end of the top bar
// (no menu bar, the owner 2026-11-14). Who you are and the notifications
// are clientd's, as the window's are; the theme is this program's own,
// kept in ~/.config/comms-chat-lan/comms-chat-lan-client-tui.json. The
// panels the slash commands open are a button each here too.

// Prefs is what the terminal keeps of its own.
type Prefs struct {
	// Theme is one of Themes' names; "" is the terminal's own colours.
	Theme string `json:"theme,omitempty"`
	// PaneHidden: the channels and users are hidden (the top bar's first
	// button).
	PaneHidden bool `json:"paneHidden,omitempty"`
}

// Theme is a theme the terminal offers.
type Theme struct {
	Name, Title string
	Make        func() *ui.Theme
}

// Themes are the terminal's themes, as Settings lists them; the first is
// the default.
var Themes = []Theme{
	{"ansi", "The terminal's own colours", ui.ANSITheme},
	{"dark", "Dark", ui.DarkTheme},
	{"light", "Light", ui.LightTheme},
}

// ThemeNamed is the theme called name, the default for "" or a name it
// does not know.
func ThemeNamed(name string) *ui.Theme {
	for _, t := range Themes {
		if t.Name == name {
			return t.Make()
		}
	}
	return Themes[0].Make()
}

// prefsFile is where the terminal keeps its Prefs (SetPrefsFile); "" keeps
// them for the run only.
var prefsFile string

// SetPrefsFile says where the terminal keeps its own settings.
func SetPrefsFile(path string) { prefsFile = path }

// PrefsFile is the terminal's settings file:
// ~/.config/comms-chat-lan/comms-chat-lan-client-tui.json.
func PrefsFile() string { return chat.ConfigFile("comms-chat-lan-client-tui.json") }

// LoadPrefs reads path; a file that is not there is the defaults.
func LoadPrefs(path string) (Prefs, error) {
	var p Prefs
	b, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return p, nil
	}
	if err != nil {
		return p, err
	}
	err = json.Unmarshal(b, &p)
	return p, err
}

// SavePrefs writes p to path (atomically, 0600, its folder made).
func SavePrefs(path string, p Prefs) error {
	if path == "" {
		return nil
	}
	b, err := json.MarshalIndent(p, "", "  ")
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	return disk.WriteFile(path, append(b, '\n'), vfs.Mode(0o600))
}

// notifyLines are Settings' notification choices, the window's four
// checkboxes in its words and order.
var notifyLines = []string{
	"Tell me about new messages",
	"Put a notification on the desktop",
	"Only for one-to-one messages, not channels",
	"…but still when a channel message names me",
}

// notifyChecked is what notifyLines checks for p.
func notifyChecked(p chat.NotifyPrefs) []string {
	var on []string
	for i, set := range []bool{p.Enabled, p.Desktop, p.DirectOnly, p.Mentions} {
		if set {
			on = append(on, notifyLines[i])
		}
	}
	return on
}

// notifyFrom is the prefs the lines checked say.
func notifyFrom(checked []string) chat.NotifyPrefs {
	return chat.NotifyPrefs{Enabled: slices.Contains(checked, notifyLines[0]), Desktop: slices.Contains(checked, notifyLines[1]),
		DirectOnly: slices.Contains(checked, notifyLines[2]), Mentions: slices.Contains(checked, notifyLines[3])}
}

// serverTone is the tone of Me's line under the server, as the window's.
func serverTone(st chat.DaemonStatus) widgets.LabelTone {
	switch {
	case st.Connected && st.KeyChange == nil:
		return widgets.ToneSuccess
	case st.ServerSet == "":
		return widgets.ToneMuted
	}
	return widgets.ToneDanger
}

// iconButton is a button with an icon (GoFramework Glyphs, or its plain
// Unicode stand-in where the terminal's font has not got them) and a short
// word: a terminal shows no tooltip to name an icon alone.
func iconButton(icon rune, title string, press func()) *widgets.Button {
	b := widgets.NewButton(title, press)
	b.SetIcon(ui.Glyph(string(icon)))
	return b
}

// showSettings puts Settings over the chat: Escape cancels, Ctrl+S or Save
// keeps (the form's own keys).
func (u *UI) showSettings() {
	u.mu.Lock()
	self := u.self
	u.mu.Unlock()
	prefs, err := u.client.NotifyPrefs()
	if err != nil {
		prefs = chat.DefaultNotifyPrefs()
	}
	own, _ := LoadPrefs(prefsFile)

	st, _ := u.client.Status()
	form := widgets.NewForm()
	// the server, typed (TCP only, no discovery: the owner, 2026-11-16)
	server := widgets.NewTextField("host:port, like 192.168.1.20:47772")
	_ = server.SetValue(st.ServerSet)
	form.AddField("server", "Server", server)
	// Connect (a start button) makes it the server at once and says here
	// what came of it, as the window's Me does.
	result := form.AddText(chat.ServerLine(st))
	result.SetTone(serverTone(st))
	nick := widgets.NewTextField("your name on this network")
	_ = nick.SetValue(self.Nick)
	form.AddField("nick", "Nickname", nick)
	colors := chat.AvatarColors()
	colorNames := make([]string, len(colors))
	colorAt := 0
	for i, c := range colors {
		colorNames[i] = chat.ColorName(c)
		if c == self.Color {
			colorAt = i
		}
	}
	colour := widgets.NewSelectField(colorNames...)
	_ = colour.SetValue(colorNames[colorAt])
	form.AddField("colour", "Avatar colour", colour)
	auto := widgets.NewIntegerField(0, 1<<40)
	_ = auto.SetValue(self.AutoAcceptFiles / 1024)
	form.AddField("auto", "Accept files under (KiB)", auto)
	notify := widgets.NewMultiChoiceField(notifyLines...)
	_ = notify.SetValue(notifyChecked(prefs))
	form.AddField("notify", "Notifications", notify)
	titles := make([]string, len(Themes))
	at := 0
	for i, t := range Themes {
		titles[i] = t.Title
		if t.Name == own.Theme {
			at = i
		}
	}
	theme := widgets.NewSelectField(titles...)
	_ = theme.SetValue(titles[at])
	// The theme applies as it is chosen, and is kept at once.
	theme.OnChange(func(any) { u.applyTheme(theme.Index()) })
	form.AddField("theme", "Theme", theme)
	form.AddText("There is no account to sign in to. A nickname and a colour are the whole of your identity here, and anyone on the network can claim any of both. The theme is this terminal program's alone and applies at once.")
	var dialog *widgets.Dialog
	var compare *widgets.Button
	connect := func() {
		addr, err := chat.ServerAddress(server.Text())
		if err != nil {
			result.SetText(err.Error())
			result.SetTone(widgets.ToneDanger)
			return
		}
		_ = server.SetValue(addr)
		result.SetText("Connecting to " + addr + "…")
		result.SetTone(widgets.ToneMuted)
		// up to a dial's time: off the loop, the answer back on it
		go func() {
			r, err := u.client.SetServer(addr)
			u.post(func() {
				switch {
				case err != nil:
					result.SetText(err.Error())
					result.SetTone(widgets.ToneDanger)
				case r.Connected:
					result.SetText("Connected to " + r.Server + ".")
					result.SetTone(widgets.ToneSuccess)
				default:
					st, _ := u.client.Status()
					result.SetText(chat.ServerLine(st))
					result.SetTone(widgets.ToneDanger)
				}
				u.reloadKeys()
				compare.SetHidden(!r.KeyChange && !u.keyChangeShown())
				u.drawStatus()
			})
		}()
	}
	form.AddStartButton("Connect", connect)
	form.AddStartButton("Another name", func() { _ = nick.SetValue(chat.RandomNick()) }).SetIcon(ui.Glyph(string(goframeworkglyphs.Refresh)))
	// a key held for the server: compared here, as in the window's Me
	compare = form.AddStartButton("Compare keys…", func() { dialog.Close(); u.showFingerprints() })
	compare.SetIcon(ui.Glyph(string(goframeworkglyphs.Key)))
	compare.SetHidden(st.KeyChange == nil)
	form.SetButtons("Save", "Cancel")

	open := func(show func()) func() {
		return func() {
			dialog.Close()
			show()
		}
	}
	panels := ui.Row(
		iconButton(goframeworkglyphs.Download, "Files", open(u.showTransfers)),
		iconButton(goframeworkglyphs.Info, "About", open(u.showAbout)),
		iconButton(goframeworkglyphs.Help, "Keys and commands", open(u.showHelp)),
	)
	panels.SetGap(1)

	form.OnCancel(func() { dialog.Close() })
	form.OnSubmit(func(map[string]any) {
		dialog.Close()
		if typed := strings.TrimSpace(server.Text()); typed != "" && typed != st.ServerSet {
			u.setServer(typed)
		}
		next := self
		next.Nick = strings.TrimSpace(nick.Text())
		if i := colour.Index(); i >= 0 && i < len(colors) {
			next.Color = colors[i]
		}
		if kib, err := strconv.ParseInt(strings.TrimSpace(auto.Text()), 10, 64); err == nil && kib >= 0 {
			next.AutoAcceptFiles = kib * 1024
		}
		checked, _ := notify.Value().([]string)
		if _, err := u.client.SetNotifyPrefs(notifyFrom(checked)); err != nil {
			u.fail(err)
			return
		}
		out, err := u.client.SetIdentity(next)
		if err != nil {
			u.fail(err)
			return
		}
		u.mu.Lock()
		u.self = out
		u.mu.Unlock()
		u.drawStatus()
	})
	// The form scrolls in a short terminal (80x24 holds its top), the
	// panels' buttons stay over it.
	form.SetHeight(ui.Fill(1))
	content := ui.Column(panels, form)
	content.SetGap(1)
	content.SetWidth(ui.Cells(min(max(u.app.Size().Width-8, 40), 96)))
	dialog = widgets.ShowDialog(u.app, "Settings — Escape cancels", content)
	nick.Focus()
	if st.ServerSet == "" {
		// no server yet: the first thing to type (nothing is automatic)
		server.Focus()
	}
	u.settings, u.settingsFormOf = dialog, form
}

// settingsForm is Settings' form while it is up.
func (u *UI) settingsForm() *widgets.Form { return u.settingsFormOf }

// applyTheme puts Themes[i] on the terminal and keeps it in the file.
func (u *UI) applyTheme(i int) {
	if i < 0 || i >= len(Themes) {
		return
	}
	u.app.SetTheme(Themes[i].Make())
	own, _ := LoadPrefs(prefsFile)
	own.Theme = Themes[i].Name
	if err := SavePrefs(prefsFile, own); err != nil {
		u.fail(err)
	}
}
