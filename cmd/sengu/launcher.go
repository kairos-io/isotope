package main

import (
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"syscall"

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

// execLauncher replaces this process; a test replaces it.
var execLauncher = syscall.Exec

// callLauncher calls Toggle, Show or Hide on a running Sengu Launcher.
// It never starts the launcher through the bus: the error is a
// ServiceUnknown one when nobody owns the name.
func callLauncher(conn *dbus.Conn, method string) error {
	obj := conn.Object(launcherName, launcherPath)
	return obj.Call(launcherIface+"."+method, dbus.FlagNoAutoStart).Err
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
// Sengu Launcher over the session bus, and starts it when it is not
// running (not for hide).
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
	conn.Close()
	if err := execLauncher(path, []string{"sengu-launcher"}, os.Environ()); err != nil {
		fmt.Fprintf(stderr, "sengu: cannot run %s: %v\n", path, err)
		return exitError
	}
	return exitOK
}
