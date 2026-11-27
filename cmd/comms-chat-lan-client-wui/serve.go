package main

import (
	"context"
	"net"
	"os"
	"path/filepath"
	"time"

	"goframework.io/app-plugin/client/ensure"
	disk "goframework.io/vfs-source-disk"
)

// The suite's WUI standard (appkatalog's spec 2.3, the owner, 2026-11-26):
// "open" starts the page's server when nothing answers at its address,
// then opens a new signed link; App Katalog's Run starts "<wui> open".

// startServing is ensure.Daemon; tests stand in for it.
var startServing = ensure.Daemon

// serving starts this program as the page's server, detached, when
// nothing answers at listen, through goframework's
// app-plugin/client/ensure (one start at a time, under a lock in the
// app's runtime folder; the server's output in name.log in the logs
// folder), and waits for it, 10 s at most. args are the server's own
// (what "open" was given that the server needs: --sign-in, --config).
func serving(name, listen string, args []string, places disk.Places) error {
	self, err := os.Executable()
	if err != nil {
		return err
	}
	_, err = startServing(context.Background(), ensure.Options{
		Name: name, Address: "tcp://" + dialable(listen), Program: self, Args: args,
		Logs:     places.Logs,
		Lock:     filepath.Join(places.Runtime, name+".start.lock"),
		Instance: filepath.Join(places.Runtime, name+".lock"),
		Timeout:  10 * time.Second,
	})
	return err
}

// dialable is listen as a client reaches it: an address of every
// interface (0.0.0.0, ::, none) at 127.0.0.1.
func dialable(listen string) string {
	host, port, err := net.SplitHostPort(listen)
	if err != nil {
		return listen
	}
	if ip := net.ParseIP(host); host == "" || ip != nil && ip.IsUnspecified() {
		host = "127.0.0.1"
	}
	return net.JoinHostPort(host, port)
}
