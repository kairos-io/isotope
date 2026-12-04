package main

import (
	"bufio"
	"os"
	"os/exec"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/godbus/dbus/v5"
)

// The test binary runs as sengu-launcher itself when this is set: the
// second process of TestToggleTwiceHides.
const asMainEnv = "SENGU_LAUNCHER_TEST_AS_MAIN"

func init() {
	if os.Getenv(asMainEnv) == "1" {
		os.Args = append([]string{"sengu-launcher"}, strings.Fields(os.Getenv("SENGU_LAUNCHER_TEST_ARGS"))...)
		main()
		os.Exit(0)
	}
}

// fakeHost opens windows that are only a flag.
type fakeHost struct {
	mu     sync.Mutex
	opened int
}

type fakeWindow struct{ d *daemon }

func (w *fakeWindow) close() { go w.d.closed(w) }

func (h *fakeHost) open(d *daemon) window {
	h.mu.Lock()
	h.opened++
	h.mu.Unlock()
	return &fakeWindow{d: d}
}

// privateBus starts a dbus-daemon of its own and returns its address.
func privateBus(t *testing.T) string {
	t.Helper()
	bin, err := exec.LookPath("dbus-daemon")
	if err != nil {
		t.Skip("dbus-daemon not installed")
	}
	cmd := exec.Command(bin, "--session", "--nofork", "--print-address")
	out, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { cmd.Process.Kill(); cmd.Wait() })
	addr, err := bufio.NewReader(out).ReadString('\n')
	if err != nil {
		t.Fatal(err)
	}
	return strings.TrimSpace(addr)
}

func dial(t *testing.T, addr string) *dbus.Conn {
	t.Helper()
	c, err := dbus.Connect(addr)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { c.Close() })
	return c
}

func waitFor(t *testing.T, what string, cond func() bool) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for !cond() {
		if time.Now().After(deadline) {
			t.Fatalf("timed out waiting for %s", what)
		}
		time.Sleep(5 * time.Millisecond)
	}
}

func TestToggleTwiceHides(t *testing.T) {
	addr := privateBus(t)
	owner := dial(t, addr)
	h := &fakeHost{}
	d := newDaemon(h)
	if err := export(owner, d); err != nil {
		t.Fatal(err)
	}
	if owned, err := claim(owner); err != nil || !owned {
		t.Fatalf("claim: %v %v", owned, err)
	}
	go d.run()

	caller := dial(t, addr)
	if err := toggleOwner(caller); err != nil {
		t.Fatal(err)
	}
	waitFor(t, "the first Toggle to show", d.visible)
	if err := toggleOwner(caller); err != nil {
		t.Fatal(err)
	}
	waitFor(t, "the second Toggle to hide", func() bool { return !d.visible() })

	// A second sengu-launcher calls Toggle on the owner and exits 0.
	cmd := exec.Command(os.Args[0], "-test.run=^$")
	cmd.Env = append(os.Environ(), asMainEnv+"=1", "DBUS_SESSION_BUS_ADDRESS="+addr)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("second launcher: %v\n%s", err, out)
	}
	waitFor(t, "the second process's Toggle to show", d.visible)

	// --daemon exits 0 silently when the name is taken.
	cmd = exec.Command(os.Args[0], "-test.run=^$")
	cmd.Env = append(os.Environ(), asMainEnv+"=1", "DBUS_SESSION_BUS_ADDRESS="+addr)
	cmd.Env = append(cmd.Env, "SENGU_LAUNCHER_TEST_ARGS=--daemon")
	if out, err := cmd.CombinedOutput(); err != nil || len(out) != 0 {
		t.Fatalf("second --daemon: %v %q", err, out)
	}
	if !d.visible() {
		t.Fatal("a second --daemon toggled the window")
	}

	// Show on a shown window and Hide on a hidden one change nothing.
	_ = caller.Object(busName, busPath).Call(busIface+".Show", 0).Err
	time.Sleep(50 * time.Millisecond)
	h.mu.Lock()
	opened := h.opened
	h.mu.Unlock()
	if opened != 2 {
		t.Fatalf("opened %d windows, want 2", opened)
	}
	_ = caller.Object(busName, busPath).Call(busIface+".Hide", 0).Err
	waitFor(t, "Hide", func() bool { return !d.visible() })
}

// A window that closes itself (Esc, a launch) leaves the daemon hidden, so
// the next Toggle shows again.
func TestSelfClosedWindowToggleShows(t *testing.T) {
	h := &fakeHost{}
	d := newDaemon(h)
	go d.run()
	d.post(msg{kind: msgToggle})
	waitFor(t, "show", d.visible)
	d.mu.Lock()
	w := d.win
	d.mu.Unlock()
	d.closed(w)
	waitFor(t, "closed", func() bool { return !d.visible() })
	d.post(msg{kind: msgToggle})
	waitFor(t, "show again", d.visible)
}
