package chatclientd

import (
	"context"
	"errors"
	"fmt"
	"net"
	"os"
	"path/filepath"

	connections "goframework.io/networking-connections"
	"goframework.io/networking-connections/peer"
	"goframework.io/vfs"
	disk "goframework.io/vfs-source-disk"
	userx "goframework.io/xtend-user"
)

// Socket hardening for comms-chat-lan-clientd.
//
// The daemon exposes the whole message history, the roster and the send
// path over this socket with no authentication of its own, so the socket
// itself is the authorisation boundary:
//
//   - the parent directory is created 0700 and, where it is ours alone,
//     checked to be ours on every start
//   - a lock file stops a second daemon stealing the path from a running
//     one, instead of the older habit of removing the socket and hoping
//     (vfs-source-disk's Lock: flock, LockFileEx)
//   - the socket is made mode 0600, a socket left by a daemon that is gone
//     removed (networking-connections' Listen)
//   - every accepted connection must come from our own user, as the
//     system records it (networking-connections/peer's Of: SO_PEERCRED,
//     LOCAL_PEERCRED, LOCAL_PEEREID, the peer process's token on Windows)
//
// None of it protects against anything on the network; see docs/security.md.

// socketLock is the lock held for the lifetime of a listener. The lock
// file stays when it is released: removing it would let two daemons lock
// two files.
type socketLock struct {
	lock *disk.Lock
}

func (l *socketLock) release() {
	if l == nil || l.lock == nil {
		return
	}
	_ = l.lock.Unlock()
	l.lock = nil
}

// lockSocket takes the per-socket lock file in folder. An error means
// another comms-chat-lan-clientd is already serving that path.
func lockSocket(ctx context.Context, folder *disk.FS, socket string) (*socketLock, error) {
	held, err := folder.Lock(ctx, filepath.Base(socket)+".lock")
	if errors.Is(err, vfs.ErrLocked) {
		return nil, fmt.Errorf("chat: another comms-chat-lan-clientd is already serving %s (%w)", socket, err)
	}
	if err != nil {
		return nil, err
	}
	return &socketLock{lock: held.(*disk.Lock)}, nil
}

// prepareSocketDir makes sure the directory holding the socket exists and,
// where it is this package's own, is ours and owner-only. A directory
// another user owns would let them replace the socket with one of theirs.
func prepareSocketDir(ctx context.Context, socket string) (*disk.FS, error) {
	dir := filepath.Dir(socket)
	folder, err := disk.Create(dir, 0o700)
	if err != nil {
		return nil, err
	}
	if !isPrivateSocketDir(dir) {
		// A shared root (/tmp, $XDG_RUNTIME_DIR itself) is the system's or
		// the session's; tightening it would break every other program
		// using it, and it is not ours to own.
		return folder, nil
	}
	if folder.Caps().Owner == vfs.Native {
		entry, err := folder.Stat(ctx, ".")
		if err != nil {
			folder.Close()
			return nil, err
		}
		me, err := userx.Current()
		if err != nil {
			folder.Close()
			return nil, err
		}
		if entry.Owner != me.Name && entry.Owner != me.EffectiveID {
			folder.Close()
			return nil, fmt.Errorf("chat: socket directory %s is owned by %s, not %s", dir, entry.Owner, me.Name)
		}
		if entry.Mode.Perm()&0o077 != 0 {
			_ = os.Chmod(dir, 0o700)
		}
	}
	return folder, nil
}

// isPrivateSocketDir is true for a directory this package owns exclusively.
// Shared roots (/tmp, $XDG_RUNTIME_DIR itself) are never re-chmodded:
// tightening them would break every other program using them.
func isPrivateSocketDir(dir string) bool {
	clean := filepath.Clean(dir)
	for _, shared := range []string{filepath.Clean(os.TempDir()), "/", "/run", "/var/run"} {
		if clean == shared {
			return false
		}
	}
	if rt := os.Getenv("XDG_RUNTIME_DIR"); rt != "" && clean == filepath.Clean(rt) {
		return false
	}
	return true
}

func listenSocket(ctx context.Context, socket string) (net.Listener, *socketLock, error) {
	folder, err := prepareSocketDir(ctx, socket)
	if err != nil {
		return nil, nil, err
	}
	defer folder.Close() // the lock outlives it: it holds its own file
	lock, err := lockSocket(ctx, folder, socket)
	if err != nil {
		return nil, nil, err
	}
	address, err := connections.Parse("unix://" + filepath.ToSlash(socket))
	if err != nil {
		lock.release()
		return nil, nil, err
	}
	// The lock is ours, so any socket file left behind is stale, and
	// Listen removes it; the socket is this user's alone (0600).
	ln, err := connections.Listen(ctx, address, connections.SocketMode(0o600))
	if err != nil {
		lock.release()
		return nil, nil, err
	}
	return ln, lock, nil
}

// me is this process's user, in the form peer.Of gives the other side's.
var me = func() string {
	current, err := userx.Current()
	if err != nil {
		return ""
	}
	return current.EffectiveID
}()

// peerAllowed reports whether conn's peer is our own user. Root is
// allowed too: it can read the history files directly anyway. A
// connection that is not a Unix socket (a test may use a pipe) has nobody
// to check; a Unix socket whose peer the system does not name is refused.
func peerAllowed(conn net.Conn) (bool, error) {
	if _, ok := conn.(*net.UnixConn); !ok {
		return true, nil
	}
	who, err := peer.Of(conn)
	if err != nil {
		return false, err
	}
	return who.UID != "" && (who.UID == me || who.UID == "0"), nil
}
