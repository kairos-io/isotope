package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"syscall"
	"time"

	"github.com/godbus/dbus/v5"
)

const (
	launcherName  = "io.kairos.SenguLauncher1"
	launcherPath  = dbus.ObjectPath("/io/kairos/SenguLauncher1")
	launcherIface = "io.kairos.SenguLauncher1"

	// exitNoSession is `sengu launcher` without a session bus or a
	// graphical session: callers fall back to something else.
	exitNoSession = 3
	// exitNotInstalled is the shell's "command not found".
	exitNotInstalled = 127
)

// Tests shorten these.
var (
	// launcherCallTimeout bounds one call to the launcher, so a wedged
	// launcher gives the fallback list at once instead of after the bus's
	// 25 s.
	launcherCallTimeout = 2 * time.Second
	// launcherStartWait is how long a launcher started here has to take
	// its bus name.
	launcherStartWait = 2 * time.Second
)

// callLauncher calls Toggle, Show or Hide on a running Sengu Launcher.
// It never starts the launcher through the bus: the error is a
// ServiceUnknown one when nobody owns the name.
func callLauncher(conn *dbus.Conn, method string) error {
	ctx, cancel := context.WithTimeout(context.Background(), launcherCallTimeout)
	defer cancel()
	obj := conn.Object(launcherName, launcherPath)
	return obj.CallWithContext(ctx, launcherIface+"."+method, dbus.FlagNoAutoStart).Err
}

// startLauncherDaemon starts `sengu-launcher --daemon` in its own session
// with its standard streams on /dev/null and does not wait for it: the
// launcher stays resident for the session, and the caller (sengu-menu)
// must not wait on it, nor see its later exit. The channel gets the
// child's end if it comes while this process still runs.
func startLauncherDaemon(path string) (<-chan error, error) {
	null, err := os.OpenFile(os.DevNull, os.O_RDWR, 0)
	if err != nil {
		return nil, err
	}
	defer null.Close()
	cmd := exec.Command(path, "--daemon")
	cmd.Stdin, cmd.Stdout, cmd.Stderr = null, null, null
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	if err := cmd.Start(); err != nil {
		return nil, err
	}
	exited := make(chan error, 1)
	go func() { exited <- cmd.Wait() }()
	return exited, nil
}

// launcherOwned says whether someone owns the launcher's bus name.
func launcherOwned(conn *dbus.Conn) bool {
	var has bool
	err := conn.BusObject().Call("org.freedesktop.DBus.NameHasOwner", 0, launcherName).Store(&has)
	return err == nil && has
}

// waitLauncher waits up to launcherStartWait for the bus name to get an
// owner. It gives up early when the child ends without one (a crash at
// start).
func waitLauncher(conn *dbus.Conn, exited <-chan error) error {
	deadline := time.After(launcherStartWait)
	tick := time.NewTicker(20 * time.Millisecond)
	defer tick.Stop()
	for {
		if launcherOwned(conn) {
			return nil
		}
		select {
		case err := <-exited:
			// A --daemon that found the name taken exits 0: check once
			// more before calling it a failure.
			if launcherOwned(conn) {
				return nil
			}
			if err == nil {
				return errors.New("sengu-launcher exited without taking its bus name")
			}
			return fmt.Errorf("sengu-launcher exited: %w", err)
		case <-deadline:
			return fmt.Errorf("sengu-launcher did not take its bus name in %s", launcherStartWait)
		case <-tick.C:
		}
	}
}

// launcherNotRunning says whether err means no launcher owns the name.
func launcherNotRunning(err error) bool {
	var derr dbus.Error
	if errors.As(err, &derr) {
		return derr.Name == "org.freedesktop.DBus.Error.ServiceUnknown" ||
			derr.Name == "org.freedesktop.DBus.Error.NameHasNoOwner"
	}
	return false
}

// cmdLauncher is `sengu launcher [toggle|show|hide]`: it asks the running
// Sengu Launcher over the session bus. When none runs (not for hide) it
// starts `sengu-launcher --daemon` detached, waits for its bus name, then
// asks it; it fails, so that sengu-menu shows its list, only when the
// binary is missing or the name never appears.
func cmdLauncher(args []string, stderr io.Writer) int {
	method := "Toggle"
	if len(args) > 1 {
		fmt.Fprintln(stderr, "usage: sengu launcher [toggle|show|hide]")
		return exitUsage
	}
	if len(args) == 1 {
		switch args[0] {
		case "toggle":
		case "show":
			method = "Show"
		case "hide":
			method = "Hide"
		default:
			fmt.Fprintln(stderr, "usage: sengu launcher [toggle|show|hide]")
			return exitUsage
		}
	}
	if os.Getenv("WAYLAND_DISPLAY") == "" && os.Getenv("DISPLAY") == "" {
		fmt.Fprintln(stderr, "sengu: no graphical session")
		return exitNoSession
	}
	conn, err := dbus.ConnectSessionBus()
	if err != nil {
		fmt.Fprintf(stderr, "sengu: no session bus: %v\n", err)
		return exitNoSession
	}
	defer conn.Close()

	err = callLauncher(conn, method)
	if err == nil {
		return exitOK
	}
	if !launcherNotRunning(err) {
		fmt.Fprintf(stderr, "sengu: launcher: %v\n", err)
		return exitError
	}
	if method == "Hide" {
		return exitOK
	}
	path, err := exec.LookPath("sengu-launcher")
	if err != nil {
		fmt.Fprintln(stderr, "sengu: sengu-launcher is not installed")
		return exitNotInstalled
	}
	exited, err := startLauncherDaemon(path)
	if err != nil {
		fmt.Fprintf(stderr, "sengu: cannot run %s: %v\n", path, err)
		return exitError
	}
	if err := waitLauncher(conn, exited); err != nil {
		fmt.Fprintf(stderr, "sengu: %v\n", err)
		return exitError
	}
	if err := callLauncher(conn, method); err != nil {
		fmt.Fprintf(stderr, "sengu: launcher: %v\n", err)
		return exitError
	}
	return exitOK
}
