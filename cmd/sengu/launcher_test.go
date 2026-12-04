package main

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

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

// The test binary doubles as a fake sengu-launcher: with this variable
// set it owns the launcher's name on DBUS_SESSION_BUS_ADDRESS, appends
// each call to the named file, and stays until the bus goes. The script
// on PATH (fakeLauncherBin) writes the argv first.
const fakeLauncherEnv = "SENGU_LAUNCHER_FAKE_OUT"

// fakeLauncherStuckEnv makes the fake's methods never answer.
const fakeLauncherStuckEnv = "SENGU_LAUNCHER_FAKE_STUCK"

type fileLauncher struct {
	out   string
	stuck bool
}

func (f fileLauncher) rec(m string) *dbus.Error {
	if f.stuck {
		select {}
	}
	fh, err := os.OpenFile(f.out, os.O_APPEND|os.O_WRONLY|os.O_CREATE, 0o644)
	if err == nil {
		fmt.Fprintln(fh, m)
		fh.Close()
	}
	return nil
}
func (f fileLauncher) Toggle() *dbus.Error { return f.rec("Toggle") }
func (f fileLauncher) Show() *dbus.Error   { return f.rec("Show") }
func (f fileLauncher) Hide() *dbus.Error   { return f.rec("Hide") }

func init() {
	out := os.Getenv(fakeLauncherEnv)
	if out == "" {
		return
	}
	f := fileLauncher{out: out, stuck: os.Getenv(fakeLauncherStuckEnv) == "1"}
	conn, err := dbus.ConnectSessionBus()
	if err != nil {
		os.Exit(1)
	}
	if err := conn.Export(f, launcherPath, launcherIface); err != nil {
		os.Exit(1)
	}
	if _, err := conn.RequestName(launcherName, dbus.NameFlagDoNotQueue); err != nil {
		os.Exit(1)
	}
	<-conn.Context().Done()
	os.Exit(0)
}

// fakeLauncherBin puts a sengu-launcher on PATH that runs script, and
// returns the file the fake writes to.
func fakeLauncherBin(t *testing.T, script string) string {
	t.Helper()
	dir := t.TempDir()
	out := filepath.Join(dir, "calls")
	body := "#!/bin/sh\nprintf '%s\\n' \"$*\" > \"$" + fakeLauncherEnv + "\"\n" +
		strings.ReplaceAll(script, "$BIN", os.Args[0]) + "\n"
	if err := os.WriteFile(filepath.Join(dir, "sengu-launcher"), []byte(body), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir+":/bin:/usr/bin")
	t.Setenv(fakeLauncherEnv, out)
	return out
}

func readCalls(t *testing.T, path string) string {
	t.Helper()
	b, _ := os.ReadFile(path)
	return strings.TrimSpace(string(b))
}

// With no launcher running, `sengu launcher show` starts
// `sengu-launcher --daemon`, waits for its name, calls Show on it and
// returns while the launcher stays resident.
func TestLauncherStartsDaemonWhenNotRunning(t *testing.T) {
	addr := launcherEnv(t)
	out := fakeLauncherBin(t, `exec "$BIN" -test.run='^$'`)
	var errb bytes.Buffer
	start := time.Now()
	if code := cmdLauncher([]string{"show"}, &errb); code != exitOK {
		t.Fatalf("exit %d, stderr %q", code, errb.String())
	}
	if d := time.Since(start); d > 3*time.Second {
		t.Errorf("took %s", d)
	}
	if got := readCalls(t, out); got != "--daemon\nShow" {
		t.Errorf("fake launcher got %q, want --daemon then Show", got)
	}
	// It is still there: the next toggle goes to it, nothing new starts.
	conn := busConn(t, addr)
	if !launcherOwned(conn) {
		t.Fatal("the started launcher did not stay")
	}
	if code := cmdLauncher([]string{"toggle"}, &errb); code != exitOK {
		t.Fatalf("toggle: exit %d, stderr %q", code, errb.String())
	}
	if got := readCalls(t, out); got != "--daemon\nShow\nToggle" {
		t.Errorf("fake launcher got %q", got)
	}
}

// A launcher that dies at start fails fast, so sengu-menu shows its list.
func TestLauncherCrashAtStart(t *testing.T) {
	launcherEnv(t)
	fakeLauncherBin(t, `exit 1`)
	old := launcherStartWait
	t.Cleanup(func() { launcherStartWait = old })
	launcherStartWait = 10 * time.Second
	var errb bytes.Buffer
	start := time.Now()
	if code := cmdLauncher([]string{"toggle"}, &errb); code != exitError {
		t.Fatalf("exit %d, want %d; stderr %q", code, exitError, errb.String())
	}
	if d := time.Since(start); d > 2*time.Second {
		t.Errorf("a crash at start took %s to notice", d)
	}
	if !strings.Contains(errb.String(), "exited") {
		t.Errorf("stderr %q", errb.String())
	}
}

// A launcher that never takes its name gives up after the wait.
func TestLauncherNameNeverAppears(t *testing.T) {
	launcherEnv(t)
	fakeLauncherBin(t, `exec sleep 5`)
	old := launcherStartWait
	t.Cleanup(func() { launcherStartWait = old })
	launcherStartWait = 200 * time.Millisecond
	var errb bytes.Buffer
	if code := cmdLauncher([]string{"toggle"}, &errb); code != exitError {
		t.Fatalf("exit %d, want %d; stderr %q", code, exitError, errb.String())
	}
	if !strings.Contains(errb.String(), "did not take its bus name") {
		t.Errorf("stderr %q", errb.String())
	}
}

// A launcher that owns the name but never answers falls back within the
// call timeout, not dbus-daemon's 25 s.
func TestLauncherStuckOwnerFallsBack(t *testing.T) {
	launcherEnv(t)
	out := fakeLauncherBin(t, `exec "$BIN" -test.run='^$'`)
	t.Setenv(fakeLauncherStuckEnv, "1")
	old := launcherCallTimeout
	t.Cleanup(func() { launcherCallTimeout = old })
	launcherCallTimeout = 200 * time.Millisecond
	var errb bytes.Buffer
	// The first call starts the fake; its Toggle hangs.
	start := time.Now()
	if code := cmdLauncher([]string{"toggle"}, &errb); code != exitError {
		t.Fatalf("exit %d, want %d; stderr %q", code, exitError, errb.String())
	}
	// The second call finds the stuck owner running.
	errb.Reset()
	if code := cmdLauncher([]string{"toggle"}, &errb); code != exitError {
		t.Fatalf("second: exit %d, want %d; stderr %q", code, exitError, errb.String())
	}
	if d := time.Since(start); d > 4*time.Second {
		t.Errorf("a stuck launcher took %s", d)
	}
	if got := readCalls(t, out); got != "--daemon" {
		t.Errorf("fake launcher got %q", got)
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
