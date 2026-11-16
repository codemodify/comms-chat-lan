package chatclient

import (
	"context"
	"path/filepath"
	"strings"
	"time"

	"github.com/codemodify/comms-chat-lan/chat"
	"goframework.io/app-plugin/client/ensure"
	"goframework.io/app-plugin/client/ensure/userservice"
	disk "goframework.io/vfs-source-disk"
)

// DaemonName is clientd's program, which a front end starts when it is
// not running.
const DaemonName = "comms-chat-lan-clientd"

// ensureDaemon is ensure.Daemon; the tests replace it.
var ensureDaemon = ensure.Daemon

// EnsureDaemon makes sure clientd answers on socket (DefaultSocket's when
// ""), starting it when it does not (goframework R115,
// app-plugin/client/ensure): through the user's service when it is
// installed as one and socket is the default, else comms-chat-lan-clientd
// next to this program or on PATH, detached, listening on socket
// ($COMMS_CHAT_LAN_SOCK), its output in comms-chat-lan-clientd.log in the
// user's log folder for comms-chat-lan. starting, when given, is told when
// it starts one (not when clientd answered at once). An address that is
// not a socket (a ws:// clientd) is not this program's to start: nil.
// Its error is a sentence to show as it is.
func EnsureDaemon(ctx context.Context, socket string, starting func()) error {
	address := Address(socket)
	if !strings.HasPrefix(address, "unix://") {
		return nil
	}
	path := filepath.FromSlash(strings.TrimPrefix(address, "unix://"))
	options := ensure.Options{
		Name:    DaemonName,
		Address: address,
		Env:     []string{chat.EnvSock + "=" + path, chat.EnvProfile + "=" + chat.Profile()},
	}
	if places, err := disk.UserPlaces("comms-chat-lan"); err == nil {
		options.Logs = places.Logs
		if profile := chat.Profile(); profile != chat.DefaultProfile {
			options.Logs = filepath.Join(places.Logs, profile)
		}
	}
	if chat.Profile() == chat.DefaultProfile && filepath.Clean(path) == filepath.Clean(chat.DefaultSocket()) {
		// a user service listens on the default socket alone
		options.Service = userservice.Starter(DaemonName)
	}
	if starting != nil {
		options.Starting = func(ensure.How) { starting() }
	}
	_, err := ensureDaemon(ctx, options)
	return err
}

// Open is what a front end does at its start: EnsureDaemon, then Connect
// as options say, waiting up to wait for the first connection once clientd
// answers.
func Open(ctx context.Context, options Options, wait time.Duration, starting func()) (*Client, error) {
	if err := EnsureDaemon(ctx, options.Address, starting); err != nil {
		return nil, err
	}
	dial, cancel := context.WithTimeout(ctx, wait)
	defer cancel()
	return Connect(dial, options)
}
