package main

import (
	"bufio"
	"errors"
	"os"
	"os/exec"
	"strings"
	"syscall"

	"github.com/kairos-io/sengu/pkg/launcher"
)

// terminalPrefix is the terminal a Terminal=true entry runs in: the one
// the variant's Super+Enter (Super+T on COSMIC) opens. Keep it in step
// with the terminals the variants ship. /etc/sengu/session's TERMINAL_EXEC
// is not used here: it starts the floating variant of the terminal. foot
// ignores -e, which it accepts only for compatibility.
func terminalPrefix(desktop string) []string {
	switch strings.ToLower(desktop) {
	case "i3":
		return []string{"st", "-e"}
	case "cosmic":
		return []string{"cosmic-term", "-e"}
	}
	return []string{"foot", "-e"}
}

// commandArgv is the argv that runs c on desktop.
func commandArgv(c launcher.Command, desktop string) []string {
	if c.Terminal {
		return append(terminalPrefix(desktop), c.Argv...)
	}
	return c.Argv
}

// startDetached starts argv in a session of its own with its standard
// streams on /dev/null, and does not wait for it: the launched app outlives
// the window. A goroutine reaps it when it ends, so the resident launcher
// collects no zombies.
func startDetached(argv []string, dir string) error {
	if len(argv) == 0 || argv[0] == "" {
		return errors.New("nothing to run")
	}
	cmd := exec.Command(argv[0], argv[1:]...)
	cmd.Dir = dir
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	// nil streams are /dev/null (os/exec).
	cmd.Stdin, cmd.Stdout, cmd.Stderr = nil, nil, nil
	if err := cmd.Start(); err != nil {
		return err
	}
	go func() { _ = cmd.Wait() }()
	return nil
}

// sessionDesktop is the desktop's name, lowercased (sway, i3, niri,
// cosmic): DESKTOP_NAME, else SESSION, in /etc/sengu/session, else the
// first name of XDG_CURRENT_DESKTOP.
func sessionDesktop(read func(string) ([]byte, error), getenv func(string) string) string {
	if b, err := read("/etc/sengu/session"); err == nil {
		vals := map[string]string{}
		sc := bufio.NewScanner(strings.NewReader(string(b)))
		for sc.Scan() {
			line := strings.TrimSpace(sc.Text())
			if line == "" || strings.HasPrefix(line, "#") {
				continue
			}
			k, v, ok := strings.Cut(line, "=")
			if ok {
				vals[strings.TrimSpace(k)] = strings.Trim(strings.TrimSpace(v), `"'`)
			}
		}
		for _, k := range []string{"DESKTOP_NAME", "SESSION"} {
			if v := vals[k]; v != "" {
				return strings.ToLower(v)
			}
		}
	}
	d, _, _ := strings.Cut(getenv("XDG_CURRENT_DESKTOP"), ":")
	return strings.ToLower(d)
}

// liveMarker is the live desktop's marker (sengu-live-boot).
const liveMarker = "/run/sengu/live-desktop"

func isLive() bool {
	_, err := os.Stat(liveMarker)
	return err == nil
}
