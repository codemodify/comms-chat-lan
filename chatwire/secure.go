package chatwire

import (
	"crypto/tls"
	"path/filepath"

	"goframework.io/networking-connections/pinned"
)

// The transport: TLS 1.3, both ends presenting a self-signed certificate
// made from a long-term key and naming its owner (the server by its
// ServerID, a client by its PeerID), and each end pinning the other's key
// the first time it meets it (goframework.io/networking-connections/pinned).
// Nothing is spoken in the clear: a plaintext peer fails the handshake.
// See docs/security.md.

// KeyFile is the long-term key's name in a daemon's data folder.
const KeyFile = "key.pem"

// The pins files' names in a daemon's data folder: a client keeps the
// servers it met, the server the clients.
const (
	ServerPinsFile = "servers.pins"
	ClientPinsFile = "clients.pins"
)

// LoadIdentity is the daemon's key in its data folder, made there on the
// first run, under name (the ServerID or PeerID its certificate gives).
// An empty dir (a store in memory: tests) makes a key that is not kept.
func LoadIdentity(dir, name string) (*pinned.Identity, error) {
	if dir == "" {
		return pinned.NewIdentity(name)
	}
	identity, _, err := pinned.LoadOrCreateIdentity(filepath.Join(dir, KeyFile), name)
	return identity, err
}

// OpenPins is a pins file in a daemon's data folder; in memory when dir is
// empty.
func OpenPins(dir, file string) (*pinned.Pins, error) {
	if dir == "" {
		return pinned.OpenPins("")
	}
	return pinned.OpenPins(filepath.Join(dir, file))
}

// ServerTLS is the server's listener: any client with a pinnable
// certificate completes the handshake, and the server checks its pin once
// the hello names it, so a refused client is told why in a frame rather
// than by a TLS alert.
func ServerTLS(identity *pinned.Identity) *tls.Config {
	return pinned.ServerConfig(identity, nil)
}

// ClientTLS is a client's dialler: verify decides on the server's key
// before a byte of the protocol is sent.
func ClientTLS(identity *pinned.Identity, verify func(pinned.Peer) error) *tls.Config {
	return pinned.ClientConfig(identity, verify)
}
