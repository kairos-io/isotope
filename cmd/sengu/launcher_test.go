package main

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/godbus/dbus/v5"
)

type fakeLauncher struct {
	mu    sync.Mutex
	calls []string
}

func (f *fakeLauncher) rec(m string) *dbus.Error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.calls = append(f.calls, m)
	return nil
}
func (f *fakeLauncher) Toggle() *dbus.Error { return f.rec("Toggle") }
func (f *fakeLauncher) Show() *dbus.Error   { return f.rec("Show") }
func (f *fakeLauncher) Hide() *dbus.Error   { return f.rec("Hide") }

func launcherEnv(t *testing.T) string {
	t.Helper()
	addr := privateBus(t)
	t.Setenv("DBUS_SESSION_BUS_ADDRESS", addr)
	t.Setenv("WAYLAND_DISPLAY", "wayland-test")
	t.Setenv("DISPLAY", "")
	return addr
}

func TestLauncherToggleCallsRunning(t *testing.T) {
	addr := launcherEnv(t)
	conn := busConn(t, addr)
	f := &fakeLauncher{}
	if err := conn.Export(f, launcherPath, launcherIface); err != nil {
		t.Fatal(err)
	}
	if _, err := conn.RequestName(launcherName, dbus.NameFlagDoNotQueue); err != nil {
		t.Fatal(err)
	}
	var errb bytes.Buffer
	if code := cmdLauncher([]string{"toggle"}, &errb); code != exitOK {
		t.Fatalf("exit %d, stderr %q", code, errb.String())
	}
	if code := cmdLauncher(nil, &errb); code != exitOK {
		t.Fatalf("no arg: exit %d", code)
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	if strings.Join(f.calls, ",") != "Toggle,Toggle" {
		t.Errorf("calls = %v", f.calls)
	}
}

func TestLauncherExecsWhenNotRunning(t *testing.T) {
	launcherEnv(t)
	dir := t.TempDir()
	out := filepath.Join(dir, "argv")
	script := "#!/bin/sh\nprintf '%s' \"$*\" > " + out + "\n"
	if err := os.WriteFile(filepath.Join(dir, "sengu-launcher"), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir+":/bin:/usr/bin")
	old := execLauncher
	t.Cleanup(func() { execLauncher = old })
	execLauncher = func(path string, argv []string, env []string) error {
		return exec.Command(path, argv[1:]...).Run()
	}
	var errb bytes.Buffer
	if code := cmdLauncher([]string{"show"}, &errb); code != exitOK {
		t.Fatalf("exit %d, stderr %q", code, errb.String())
	}
	got, err := os.ReadFile(out)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 0 {
		t.Errorf("sengu-launcher got args %q", got)
	}
}

func TestLauncherHideWithoutLauncher(t *testing.T) {
	launcherEnv(t)
	var errb bytes.Buffer
	if code := cmdLauncher([]string{"hide"}, &errb); code != exitOK {
		t.Fatalf("exit %d, stderr %q", code, errb.String())
	}
}

func TestLauncherMissingBinary(t *testing.T) {
	launcherEnv(t)
	t.Setenv("PATH", t.TempDir())
	var errb bytes.Buffer
	if code := cmdLauncher([]string{"toggle"}, &errb); code != 127 {
		t.Fatalf("exit %d, want 127", code)
	}
	if !strings.Contains(errb.String(), "sengu-launcher is not installed") {
		t.Errorf("stderr %q", errb.String())
	}
}

func TestLauncherNoGraphicalSession(t *testing.T) {
	t.Setenv("WAYLAND_DISPLAY", "")
	t.Setenv("DISPLAY", "")
	var errb bytes.Buffer
	if code := cmdLauncher([]string{"toggle"}, &errb); code != 3 {
		t.Fatalf("exit %d, want 3", code)
	}
}

func TestLauncherBadArg(t *testing.T) {
	var errb bytes.Buffer
	if code := cmdLauncher([]string{"nope"}, &errb); code != exitUsage {
		t.Fatalf("exit %d, want %d", code, exitUsage)
	}
}
