package chatui

import (
	"goframework.io/desktop-ui-widgets"
	"goframework.io/desktop-ui/layout"
	"goframework.io/desktop-ui/platform"
	"goframework.io/desktop-ui/widget"
	"goframework.io/graphics-paint2d"
)

// shortcutRoot wraps the whole window so keys that belong to the
// application rather than to one widget are seen before they are lost.
//
// The window has no menu bar since 2026-11-14 (the owner), so the
// shortcuts its menus carried are this component's: the window offers
// every key to a component in its tree that takes accelerators
// (HandleAcceleratorKey) before the focused widget, as it did the menu
// bar's. The rest — Escape, Page Up and Down, Alt+Up and Down — come to
// KeyPress when the focused widget lets them go.
type shortcutRoot struct {
	widget.Base
	// session is the window's state. It hangs here so a headless test can
	// reach it from the component the package hands out, without this
	// package having to export its internals to do it.
	session *session
	onKey   func(widget.KeyEvent) bool
	onReady func(widget.Component)
	ready   bool
}

func newShortcutRoot(sess *session, child widget.Component, onKey func(widget.KeyEvent) bool, onReady func(widget.Component)) *shortcutRoot {
	s := &shortcutRoot{session: sess, onKey: onKey, onReady: onReady}
	s.Init(s)
	s.Add(child)
	return s
}

func (s *shortcutRoot) Measure(c layout.Constraints) paint2d.Point {
	return s.Children()[0].Measure(c)
}

func (s *shortcutRoot) Arrange(r paint2d.Rect) {
	s.SetBounds(r)
	s.Children()[0].Arrange(paint2d.XYWH(0, 0, r.Dx(), r.Dy()))
	if !s.ready && s.Host() != nil && s.onReady != nil {
		s.ready = true
		s.onReady(s)
	}
}

func (s *shortcutRoot) Paint(*paint2d.Context) {}

// HandleAcceleratorKey runs the window's shortcuts, the ones its menus
// had: Ctrl+N joins a room, Ctrl+O offers a file, Ctrl+R marks the
// conversation read, Ctrl+Q quits; and Ctrl+, opens Settings. The window does not offer it a key
// while a modal dialog is up.
func (s *shortcutRoot) HandleAcceleratorKey(e widget.KeyEvent) bool {
	if s.session == nil {
		return false
	}
	return s.session.accelerator(e)
}

func (s *shortcutRoot) KeyPress(e widget.KeyEvent) bool {
	return s.onKey != nil && s.onKey(e)
}

// accelerator is a shortcut with Ctrl in it, the menus' keys before
// 2026-11-14: they work wherever the focus is, the composer included.
func (s *session) accelerator(e widget.KeyEvent) bool {
	switch {
	case e.Matches("ctrl+n"):
		s.promptJoinRoom()
	case e.Matches("ctrl+o"):
		s.attach()
	case e.Matches("ctrl+r"):
		s.markRead(s.currentConv())
	case e.Matches("ctrl+q"):
		s.quit()
	case e.Matches("alt+w"):
		// the left pane hidden or shown, as its button (the owner,
		// 2026-11-16)
		s.togglePane()
	case e.Matches("ctrl+,"):
		// Settings (the owner, 2026-11-15)
		s.showSettings(tabMe)
	default:
		return false
	}
	return true
}

// handleKey is the window's own keyboard past the shortcuts above: the
// handful of keys that have to work while the cursor is in the composer,
// which is where it lives almost all the time.
func (s *session) handleKey(e widget.KeyEvent) bool {
	// Alt+Up / Alt+Down move between conversations from anywhere, so the
	// hands never leave the composer; a focused list would otherwise
	// take them.
	if e.Mods.Alt() {
		switch e.Key {
		case platform.KeyUp:
			s.moveSelection(-1)
			return true
		case platform.KeyDown:
			s.moveSelection(1)
			return true
		}
	}
	switch e.Key {
	case platform.KeyEscape:
		// Escape gets you back to typing, from wherever you are. In an
		// app whose point is the composer, that is the right default.
		if isTextFocus(s.win.Focus()) {
			return false
		}
		s.composer.RequestFocus()
		return true
	case platform.KeyPageUp:
		s.script.Scroll(-s.pageStep())
		return true
	case platform.KeyPageDown:
		s.script.Scroll(s.pageStep())
		return true
	}
	return false
}

func (s *session) pageStep() float32 {
	if h := s.script.Bounds().Dy(); h > 0 {
		return h * 0.8
	}
	return 200
}

// isTextFocus reports whether the keyboard is in something that is
// entitled to every key it is given.
func isTextFocus(c widget.Component) bool {
	switch t := c.(type) {
	case *widgets.TextField, *widgets.NumberField:
		return true
	case *widgets.TextArea:
		return !t.ReadOnly
	default:
		return false
	}
}
