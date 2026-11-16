package chattui

import (
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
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

// The notification choices, in the order Settings lists them.
var notifyChoices = []string{
	"Off",
	"Every new message",
	"One-to-one messages only",
	"One-to-one, and channel messages that name me",
}

func notifyChoice(p chat.NotifyPrefs) int {
	switch {
	case !p.Enabled:
		return 0
	case p.DirectOnly && p.Mentions:
		return 3
	case p.DirectOnly:
		return 2
	}
	return 1
}

func notifyFrom(choice int, p chat.NotifyPrefs) chat.NotifyPrefs {
	switch choice {
	case 0:
		p.Enabled = false
	case 1:
		p.Enabled, p.DirectOnly = true, false
	case 2:
		p.Enabled, p.DirectOnly, p.Mentions = true, true, false
	case 3:
		p.Enabled, p.DirectOnly, p.Mentions = true, true, true
	}
	return p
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
	nick := widgets.NewTextField("your name on this network")
	_ = nick.SetValue(self.Nick)
	form.AddField("nick", "Nickname", nick)
	notify := widgets.NewSelectField(notifyChoices...)
	_ = notify.SetValue(notifyChoices[notifyChoice(prefs)])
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
	form.AddText("The server is found by its address alone: host, or host:port (47772 unless it says otherwise). A nickname is the whole of your identity here: there is no account. The theme is this terminal program's alone and applies at once.")
	form.AddStartButton("Another name", func() { _ = nick.SetValue(chat.RandomNick()) }).SetIcon(ui.Glyph(string(goframeworkglyphs.Refresh)))
	form.SetButtons("Save", "Cancel")

	var dialog *widgets.Dialog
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
		if _, err := u.client.SetNotifyPrefs(notifyFrom(notify.Index(), prefs)); err != nil {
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
