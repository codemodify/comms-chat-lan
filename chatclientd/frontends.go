package chatclientd

import (
	"time"

	"github.com/codemodify/comms-chat-lan/chatwire"
)

// A person is online while one of their front ends is open (the owner,
// 2026-11-16: quitting the window must not leave them green). With
// FollowFrontEnds (comms-chat-lan-clientd sets it), clientd links to the
// server only while a front end (the window, the terminal, a page) is
// connected to it, and leaves the server, saying goodbye, a moment after
// the last one closes. It keeps running in between: the cache, the
// socket, the history to show when a front end comes back, which resumes
// from the cursor and is told what it missed. A daemon made in a test or
// for the sample runs linked whatever its front ends, as before.

// lingerAfterLastFrontEnd is how long the link stays after the last front
// end closed: a window restarted, or a page reloaded, is not a departure.
const lingerAfterLastFrontEnd = 2 * time.Second

// frontEndCame and frontEndWent count the front ends connected.
func (d *Daemon) frontEndCame() {
	d.mu.Lock()
	d.frontEnds++
	d.mu.Unlock()
	d.nudge()
}

func (d *Daemon) frontEndWent() {
	d.mu.Lock()
	if d.frontEnds > 0 {
		d.frontEnds--
	}
	left := d.frontEnds
	d.mu.Unlock()
	if left == 0 && d.FollowFrontEnds {
		time.AfterFunc(lingerAfterLastFrontEnd, d.leaveIfNoFrontEnd)
	}
}

// wantsLink reports whether the daemon should be linked to the server now.
func (d *Daemon) wantsLink() bool {
	d.mu.Lock()
	defer d.mu.Unlock()
	return !d.FollowFrontEnds || d.frontEnds > 0
}

// leaveIfNoFrontEnd says goodbye to the server when still no front end is
// open: the server marks this person gone (and forgets one who never
// interacted).
func (d *Daemon) leaveIfNoFrontEnd() {
	if d.wantsLink() {
		return
	}
	d.mu.Lock()
	c := d.conn
	d.mu.Unlock()
	if c == nil {
		return
	}
	_ = c.send(chatwire.Frame{Type: chatwire.FrameBye, Reason: "no front end is open"})
	c.close()
	d.logf("left the server: no front end is open")
}
