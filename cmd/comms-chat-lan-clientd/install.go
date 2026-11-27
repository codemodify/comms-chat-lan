package main

// Starting at login. `install` makes the user service comms-chat-lan-clientd,
// so the daemon starts at every login, restarted after a crash where the
// service manager can tell a failure from "another runs" (exit 3,
// ensure.ExitAnother); `uninstall` takes it away. Both go through
// goframework's system-service-all/manage in the user's scope, so whatever the
// system runs: a systemd user unit, a launchd agent, the Windows Run key's
// entry, a crontab's @reboot line (the BSDs, OpenRC, SysV).
//
// The UIs start comms-chat-lan-clientd when it does not answer (goframework's
// app-plugin/client/ensure, R115), the user's service first:
// userservice.Starter("comms-chat-lan-clientd"). The service serves the
// default profile, on the default socket.
//
//	comms-chat-lan-clientd install     # start at every login (and now)
//	comms-chat-lan-clientd uninstall   # stop starting at login

import (
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"path/filepath"
	"time"

	"github.com/codemodify/comms-chat-lan/chat"
	"goframework.io/app-plugin/client/ensure"
	"goframework.io/cliflags"
	"goframework.io/system-service-all/manage"
	spec "goframework.io/system-service-spec"
)

// DaemonName is the daemon's program, and its user service's name: the one the
// UIs' ensure starts (userservice.Starter).
const DaemonName = Name

// The service managers, what the system's does for a user's service, and
// whether a daemon answers; the tests stand in for them: they must never reach
// the user's own service manager.
var (
	newManager  = manage.New
	openManager = manage.Open
	supportsIn  = manage.SupportsIn
	running     = daemonAnswers
)

// userService is the user service that runs the program at exe at every login.
// supports is what the system's manager does for a user's service
// (manage.SupportsIn, goframework R173, R183): restarted 5 s after a failure,
// but not after ending because another comms-chat-lan-clientd runs
// (ensure.ExitAnother: restarting would only meet it again), where the manager
// can say both (systemd); not restarted at all where it restarts nothing for a
// user's service (the Windows Run key, cron's @reboot) or cannot tell exit 3
// from a failure (launchd's KeepAlive would restart into the clash).
func userService(exe string, supports func(spec.Scope, spec.Feature) bool) spec.Service {
	service := spec.Service{
		Name:          DaemonName,
		Description:   "comms-chat-lan's client daemon: the cache and the front ends' socket",
		Documentation: "https://github.com/codemodify/comms-chat-lan",
		Executable:    exe,
		Scope:         spec.ScopeUser,
		StartAtBoot:   true, // at login, for the user's scope
		Restart:       spec.RestartNever,
	}
	if supports(spec.ScopeUser, spec.FeatureRestartOnFailure) && supports(spec.ScopeUser, spec.FeatureRestartPreventExitStatus) {
		service.Restart, service.RestartDelaySec = spec.RestartOnFailure, 5
		service.RestartPreventExitStatus = []int{ensure.ExitAnother}
	}
	return service
}

// installService makes comms-chat-lan-clientd (the program at exe) start at
// every login, as the user's service, started now too unless a daemon already
// answers. It says what it did.
func installService(exe string) (string, error) {
	if !filepath.IsAbs(exe) {
		return "", fmt.Errorf("%q is not an absolute path", exe)
	}
	manager, err := newManager(userService(exe, supportsIn))
	if err != nil {
		return "", fmt.Errorf("a user service: %w", err)
	}
	answering := running()
	if err := manager.Install(); err != nil {
		return "", fmt.Errorf("installing the user service: %w", err)
	}
	msg := "Installed " + where(manager) + "; " + DaemonName + " starts at every login."
	if answering {
		return msg + " A " + DaemonName + " is running now, so the service was not started; it takes over at the next login, or when a UI starts after that one stopped.", nil
	}
	if err := manager.Start(); err != nil {
		return "", fmt.Errorf("installed %s, but starting it: %w", where(manager), err)
	}
	return msg + " Started it now.", nil
}

// uninstallService undoes installService: the service is stopped, disabled and
// removed (a daemon it ran stops with it; the next UI starts one of its own).
func uninstallService() (string, error) {
	manager, err := openManager(DaemonName, spec.ScopeUser)
	if errors.Is(err, spec.ErrNotInstalled) || errors.Is(err, spec.ErrUnsupported) {
		return DaemonName + " was not set to start at login.", nil
	}
	if err != nil {
		return "", fmt.Errorf("the user service: %w", err)
	}
	place := where(manager)
	if err := manager.Uninstall(); err != nil {
		return "", fmt.Errorf("removing the user service: %w", err)
	}
	return "Removed " + place + ". " + DaemonName + " no longer starts at login.", nil
}

// where names the service as installed: its file where the manager has one (a
// systemd unit, a launchd plist), else its name and the manager's.
func where(manager spec.Manager) string {
	if file, ok := manager.(interface{ Path() (string, error) }); ok {
		if path, err := file.Path(); err == nil && path != "" {
			return filepath.FromSlash(path)
		}
	}
	system, err := manage.System()
	if err != nil {
		system = "the system's"
	}
	return "the user service " + DaemonName + " (" + system + ")"
}

// daemonAnswers reports whether a comms-chat-lan-clientd answers on its
// default socket.
func daemonAnswers() bool {
	connection, err := net.DialTimeout("unix", chat.DefaultSocket(), 300*time.Millisecond)
	if err != nil {
		return false
	}
	connection.Close()
	return true
}

// executable is this program, its symlinks resolved: what the service runs.
func executable() (string, error) {
	exe, err := os.Executable()
	if err != nil {
		return "", err
	}
	return filepath.EvalSymlinks(exe)
}

// atLoginCommands are the install and uninstall commands, for the root's
// AddCommand.
func atLoginCommands() []*cliflags.Command {
	return []*cliflags.Command{
		{Name: "install", Description: "Start " + DaemonName + " at every login, as your user service (a systemd user unit, a launchd agent, the Windows Run key, a crontab @reboot line), and now", Handler: installAtLogin},
		{Name: "uninstall", Description: "Stop starting " + DaemonName + " at login", Handler: uninstallAtLogin},
	}
}

// commandOutput is where the commands write; the tests read it.
var commandOutput io.Writer = os.Stdout

func installAtLogin(*cliflags.Invocation) error {
	exe, err := executable()
	if err != nil {
		return err
	}
	msg, err := installService(exe)
	if err != nil {
		return err
	}
	fmt.Fprintln(commandOutput, msg)
	return nil
}

func uninstallAtLogin(*cliflags.Invocation) error {
	msg, err := uninstallService()
	if err != nil {
		return err
	}
	fmt.Fprintln(commandOutput, msg)
	return nil
}
