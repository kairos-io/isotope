package main

import (
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/godbus/dbus/v5"

	"github.com/kairos-io/sengu/pkg/guikit"
	"github.com/kairos-io/sengu/pkg/launcher"
)

// stuck is a portal and a sengu-updated that take every call and never
// answer, the way a hung xdg-desktop-portal backend does.
type stuck struct {
	calls   atomic.Int32
	release chan struct{}
}

func (s *stuck) ReadOne(ns, key string) (dbus.Variant, *dbus.Error) {
	s.calls.Add(1)
	<-s.release
	return dbus.MakeVariant(uint32(2)), nil
}

func (s *stuck) Status() (map[string]dbus.Variant, *dbus.Error) {
	s.calls.Add(1)
	<-s.release
	return nil, nil
}

// serveStuck owns name on the bus at addr with a stuck object at path.
func serveStuck(t *testing.T, addr, name string, path dbus.ObjectPath, iface string) *stuck {
	t.Helper()
	c := dial(t, addr)
	s := &stuck{release: make(chan struct{})}
	var once sync.Once
	t.Cleanup(func() { once.Do(func() { close(s.release) }) })
	if err := c.Export(s, path, iface); err != nil {
		t.Fatal(err)
	}
	if r, err := c.RequestName(name, dbus.NameFlagDoNotQueue); err != nil || r != dbus.RequestNameReplyPrimaryOwner {
		t.Fatalf("request %s: %v %v", name, r, err)
	}
	return s
}

// showHost opens fake windows through the real Show preparation of a
// gioHost.
type showHost struct {
	h      *gioHost
	mu     sync.Mutex
	slow   time.Duration
	opened int
}

func (s *showHost) open(d *daemon) window {
	start := time.Now()
	_ = s.h.prepare()
	took := time.Since(start)
	s.mu.Lock()
	s.opened++
	s.slow = max(s.slow, took)
	s.mu.Unlock()
	return &fakeWindow{d: d}
}

// A portal and a sengu-updated that never answer must not hold a Show:
// every Show returns at once with the default scheme, Toggle keeps
// working, and only one Status call is ever in flight.
func TestStuckPortalDoesNotBlockShow(t *testing.T) {
	addr := privateBus(t)
	portal := serveStuck(t, addr, portalName, portalPath, settingsIface)
	updated := serveStuck(t, addr, "io.kairos.SenguUpdate1", "/io/kairos/SenguUpdate1", "io.kairos.SenguUpdate1")

	session := dial(t, addr)
	h := &gioHost{session: session, th: guikit.NewTheme(), idx: &Index{}}
	h.upd.sys = session
	h.scheme.follow(session, nil)
	waitFor(t, "the portal to be asked", func() bool { return portal.calls.Load() == 1 })

	sh := &showHost{h: h}
	d := newDaemon(sh)
	go d.run()
	for i := range 5 {
		d.post(msg{kind: msgToggle})
		waitFor(t, "Toggle to show", d.visible)
		d.post(msg{kind: msgToggle})
		waitFor(t, "Toggle to hide", func() bool { return !d.visible() })
		if i == 0 {
			waitFor(t, "the Status call", func() bool { return updated.calls.Load() == 1 })
		}
	}
	sh.mu.Lock()
	defer sh.mu.Unlock()
	if sh.opened != 5 {
		t.Errorf("opened %d windows, want 5", sh.opened)
	}
	if sh.slow > 50*time.Millisecond {
		t.Errorf("the slowest Show took %v with a stuck portal", sh.slow)
	}
	if !h.scheme.dark() {
		t.Error("an unanswered portal must leave the dark default")
	}
	if n := updated.calls.Load(); n != 1 {
		t.Errorf("%d Status calls in flight, want 1", n)
	}
	if n := portal.calls.Load(); n != 1 {
		t.Errorf("the portal was asked %d times, want once at start", n)
	}
}

// A Status call that times out frees the slot for the next Show.
func TestStatusTimeoutFreesTheSlot(t *testing.T) {
	addr := privateBus(t)
	updated := serveStuck(t, addr, "io.kairos.SenguUpdate1", "/io/kairos/SenguUpdate1", "io.kairos.SenguUpdate1")
	u := &updates{sys: dial(t, addr)}
	posted := make(chan struct{}, 1)
	u.refresh(func(*launcher.Result) { posted <- struct{}{} })
	waitFor(t, "the first call", func() bool { return updated.calls.Load() == 1 })
	u.refresh(nil)
	waitFor(t, "the slot to free after the timeout", func() bool { return !u.busy.Load() })
	select {
	case <-posted:
		t.Error("a timed-out call must post nothing")
	default:
	}
	u.refresh(nil)
	waitFor(t, "the second call", func() bool { return updated.calls.Load() == 2 })
}

// The scheme follows the portal's SettingChanged signal.
func TestSchemeFollowsSettingChanged(t *testing.T) {
	addr := privateBus(t)
	session := dial(t, addr)
	var s scheme
	changed := make(chan struct{}, 4)
	s.follow(session, func() { changed <- struct{}{} })

	emitter := dial(t, addr)
	emit := func(v uint32) {
		if err := emitter.Emit(portalPath, settingsIface+".SettingChanged",
			"org.freedesktop.appearance", "color-scheme", dbus.MakeVariant(v)); err != nil {
			t.Fatal(err)
		}
	}
	emit(2)
	waitFor(t, "light", func() bool { return !s.dark() })
	<-changed
	emit(1)
	waitFor(t, "dark", s.dark)
	<-changed
}

// An open window takes the new palette once after the colour scheme
// changes, as when Dark style is switched from the launcher itself.
func TestOpenWindowTakesTheNewPalette(t *testing.T) {
	h := &gioHost{}
	seen := h.themeGen.Load()
	if _, ok := h.freshPalette(&seen); ok {
		t.Fatal("a palette before any change")
	}
	h.scheme.light.Store(true)
	h.themeChanged()
	p, ok := h.freshPalette(&seen)
	if !ok {
		t.Fatal("no palette after the scheme changed")
	}
	if p != guikit.SenguPalette(false) {
		t.Fatal("the palette is not the light one")
	}
	if _, ok := h.freshPalette(&seen); ok {
		t.Fatal("the same change taken twice")
	}
}
