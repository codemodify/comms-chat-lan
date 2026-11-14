package chatclientd

import (
	"errors"
	"fmt"
	"time"

	"goframework.io/networking-connections/pinned"

	"github.com/codemodify/comms-chat-lan/chat"
	"github.com/codemodify/comms-chat-lan/chatwire"
)

// The server's key, trusted on first use.
//
// clientd pins the key of each server it meets under the server's ID, the
// first time it meets it. Later, a server presenting another key under
// that ID, or another server answering in place of the one this machine
// was with, is refused before a byte of the protocol goes to it, and held
// as a KeyChange that every front end shows, until the person accepts the
// new key (AcceptServerKey) having compared it with the server's own.

// errKeyHeld is a connection refused for the server's key, waiting for
// the person.
var errKeyHeld = errors.New("the server's key is not the one this machine knows: refused until you accept it (compare the fingerprints with the server's first)")

// LoadKeys loads this machine's key (made on the first run) and the
// servers' pins, unless they were given; Run does it too.
func (d *Daemon) LoadKeys() error { return d.secure() }

// secure loads this machine's key and the servers' pins, unless they were
// given.
func (d *Daemon) secure() error {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.Identity == nil {
		identity, err := chatwire.LoadIdentity(d.Store.Dir(), string(d.Store.Self().ID))
		if err != nil {
			return fmt.Errorf("chat: this machine's key: %w", err)
		}
		d.Identity = identity
	}
	if d.Pins == nil {
		pins, err := chatwire.OpenPins(d.Store.Dir(), chatwire.ServerPinsFile)
		if err != nil {
			return fmt.Errorf("chat: the servers' keys: %w", err)
		}
		d.Pins = pins
	}
	return nil
}

// Fingerprint is this machine's key's, once Run has loaded it.
func (d *Daemon) Fingerprint() pinned.Fingerprint {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.Identity == nil {
		return pinned.Fingerprint{}
	}
	return d.Identity.Fingerprint
}

// ServerKey is the connected server's key, or else the one pinned for the
// server this machine was last with; zero before any.
func (d *Daemon) ServerKey() pinned.Fingerprint {
	d.mu.Lock()
	key, id, pins := d.serverKey, d.serverID, d.Pins
	d.mu.Unlock()
	if !key.IsZero() || pins == nil || id == "" {
		return key
	}
	key, _ = pins.Lookup(string(id))
	return key
}

// KeyChange is the server refused for its key, waiting for the person;
// nil when none.
func (d *Daemon) KeyChange() *chat.KeyChange {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.keyChange == nil {
		return nil
	}
	held := *d.keyChange
	return &held
}

// verifyServer is the dial's check of the server's key, made in the
// handshake: announced is the key the beacon said is at that address
// (empty when the address was given).
func (d *Daemon) verifyServer(addr, announced string) func(pinned.Peer) error {
	return func(peer pinned.Peer) error {
		if len(peer.Name) != 32 || !isHexID(peer.Name) {
			return fmt.Errorf("the server's certificate names no server ID")
		}
		if announced != "" && announced != peer.Fingerprint.String() {
			// What answered is not what was announced: a spoofed
			// announcement, or something else at that address.
			return fmt.Errorf("the server at %s presented another key than it announced: refused", addr)
		}
		d.mu.Lock()
		pins, enrolled := d.Pins, d.serverID
		d.mu.Unlock()
		pinnedKey, known := pins.Lookup(peer.Name)
		switch {
		case known && pinnedKey == peer.Fingerprint:
			d.clearKeyChange()
			return nil
		case known:
			d.holdKeyChange(chat.KeyChange{Server: peer.Name, Address: addr,
				Presented: peer.Fingerprint.Grouped(), Pinned: pinnedKey.Grouped()})
			return errKeyHeld
		}
		if enrolled != "" && string(enrolled) != peer.Name {
			if previous, ok := pins.Lookup(string(enrolled)); ok {
				d.holdKeyChange(chat.KeyChange{Server: peer.Name, Address: addr, Previous: string(enrolled),
					Presented: peer.Fingerprint.Grouped(), Pinned: previous.Grouped()})
				return errKeyHeld
			}
		}
		if err := pins.Pin(peer.Name, peer.Fingerprint); err != nil {
			return err
		}
		d.clearKeyChange()
		d.logf("first contact with server %s: pinned its key %s", chat.ShortID(chat.PeerID(peer.Name)), peer.Fingerprint.Grouped())
		return nil
	}
}

func (d *Daemon) holdKeyChange(change chat.KeyChange) {
	d.mu.Lock()
	same := d.keyChange != nil && d.keyChange.Server == change.Server && d.keyChange.Presented == change.Presented
	if same {
		change.Since = d.keyChange.Since
	} else {
		change.Since = time.Now()
	}
	d.keyChange = &change
	d.mu.Unlock()
	if same {
		return
	}
	text := "WARNING: the server's key changed: refused until you accept the new key"
	if change.Previous != "" {
		text = "WARNING: another server answered in place of yours: refused until you accept its key"
	}
	d.logf("%s (server %s at %s, pinned %s, presented %s)", text, chat.ShortID(chat.PeerID(change.Server)), change.Address, change.Pinned, change.Presented)
	d.emit(chat.Event{Kind: chat.EventStatus, Text: text})
}

func (d *Daemon) clearKeyChange() {
	d.mu.Lock()
	had := d.keyChange != nil
	d.keyChange = nil
	d.mu.Unlock()
	if had {
		d.emit(chat.Event{Kind: chat.EventStatus, Text: "the server's key is the one this machine knows"})
	}
}

// AcceptServerKey pins the key of the server held in KeyChange, if key is
// the one it presented, and tries the server again at once.
func (d *Daemon) AcceptServerKey(server, key string) error {
	presented, err := pinned.ParseFingerprint(key)
	if err != nil {
		return err
	}
	d.mu.Lock()
	held, pins := d.keyChange, d.Pins
	d.mu.Unlock()
	if held == nil {
		return errors.New("no server's key is waiting to be accepted")
	}
	want, _ := pinned.ParseFingerprint(held.Presented)
	if held.Server != server || want != presented {
		return errors.New("that is not the key waiting to be accepted: it changed meanwhile; look again")
	}
	if err := pins.Pin(server, presented); err != nil {
		return err
	}
	d.logf("the person accepted the key %s of server %s", presented.Grouped(), chat.ShortID(chat.PeerID(server)))
	d.mu.Lock()
	if d.keyChange == held {
		d.keyChange = nil
	}
	d.mu.Unlock()
	d.emit(chat.Event{Kind: chat.EventStatus, Text: "accepted the server's new key"})
	d.nudge()
	return nil
}

func isHexID(s string) bool {
	for i := 0; i < len(s); i++ {
		c := s[i]
		if (c < '0' || c > '9') && (c < 'a' || c > 'f') && (c < 'A' || c > 'F') {
			return false
		}
	}
	return len(s) > 0
}
