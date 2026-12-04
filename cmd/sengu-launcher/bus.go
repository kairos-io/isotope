package main

import (
	"sync"
	"time"

	"github.com/godbus/dbus/v5"
	"github.com/godbus/dbus/v5/introspect"
)

// The session-bus name the resident launcher owns. `sengu launcher
// toggle` (Super+Esc through sengu-menu) calls Toggle on it.
const (
	busName  = "io.kairos.SenguLauncher1"
	busPath  = dbus.ObjectPath("/io/kairos/SenguLauncher1")
	busIface = "io.kairos.SenguLauncher1"
)

const introspectXML = `<node>
  <interface name="` + busIface + `">
    <method name="Show"/>
    <method name="Hide"/>
    <method name="Toggle"/>
  </interface>` + introspect.IntrospectDataString + `</node>`

// window is one open launcher window, as the daemon sees it.
type window interface {
	// close asks the window to close; it reports closed itself when it is
	// gone. It never blocks and may be called from any goroutine.
	close()
}

// host opens windows: Gio's in the program, a fake in the tests.
type host interface {
	// open shows a new window. It must call d.closed(w) once the window is
	// gone, whoever closed it.
	open(d *daemon) window
}

type msgKind int

const (
	msgShow msgKind = iota
	msgHide
	msgToggle
	msgClosed
)

type msg struct {
	kind msgKind
	w    window
	// focusLost marks a msgClosed sent because the window lost the
	// keyboard focus.
	focusLost bool
}

// toggleGrace is how long after a focus-loss close a Toggle is taken as
// the close it already was. On COSMIC a click on the Sengu mark first
// moves the focus to the panel, which closes the window, and only then
// runs sengu-menu, whose Toggle would open it again.
const toggleGrace = 300 * time.Millisecond

// daemon is the resident launcher: it owns the bus name and opens and
// closes the window. Its state changes on one goroutine (run); the bus
// methods only post to it, so no handler touches a window.
type daemon struct {
	host host
	msgs chan msg

	// now is the clock; a test replaces it.
	now func() time.Time
	// focusClosed is when the last focus-loss close happened; set and
	// read only by run.
	focusClosed time.Time

	mu  sync.Mutex
	win window // nil while hidden; set only by run
}

func newDaemon(h host) *daemon {
	return &daemon{host: h, msgs: make(chan msg, 16), now: time.Now}
}

func (d *daemon) post(m msg) { d.msgs <- m }

// closed reports that w is gone (Esc, a launch, focus loss, a Hide).
func (d *daemon) closed(w window) { d.post(msg{kind: msgClosed, w: w}) }

// lostFocus reports that w closed because it lost the keyboard focus.
func (d *daemon) lostFocus(w window) { d.post(msg{kind: msgClosed, w: w, focusLost: true}) }

// visible says whether a window is open.
func (d *daemon) visible() bool {
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.win != nil
}

// run handles the messages until msgs is closed.
func (d *daemon) run() {
	for m := range d.msgs {
		d.mu.Lock()
		win := d.win
		d.mu.Unlock()
		switch m.kind {
		case msgToggle:
			if win != nil {
				win.close()
				win = nil
			} else if !d.focusClosed.IsZero() && d.now().Sub(d.focusClosed) < toggleGrace {
				// The click that sent this Toggle already closed the
				// window by taking its focus.
				d.focusClosed = time.Time{}
			} else {
				win = d.host.open(d)
			}
		case msgShow:
			d.focusClosed = time.Time{}
			if win == nil {
				win = d.host.open(d)
			}
		case msgHide:
			if win != nil {
				win.close()
				win = nil
			}
		case msgClosed:
			if win == m.w {
				win = nil
				if m.focusLost {
					d.focusClosed = d.now()
				}
			}
		}
		d.mu.Lock()
		d.win = win
		d.mu.Unlock()
	}
}

// busObject is the exported object: each method posts and returns.
type busObject struct{ d *daemon }

func (b busObject) Show() *dbus.Error   { b.d.post(msg{kind: msgShow}); return nil }
func (b busObject) Hide() *dbus.Error   { b.d.post(msg{kind: msgHide}); return nil }
func (b busObject) Toggle() *dbus.Error { b.d.post(msg{kind: msgToggle}); return nil }

// export puts the object on conn.
func export(conn *dbus.Conn, d *daemon) error {
	if err := conn.Export(busObject{d}, busPath, busIface); err != nil {
		return err
	}
	return conn.Export(introspect.Introspectable(introspectXML), busPath, "org.freedesktop.DBus.Introspectable")
}

// claim asks for the bus name: owned is false when another launcher has
// it.
func claim(conn *dbus.Conn) (owned bool, err error) {
	reply, err := conn.RequestName(busName, dbus.NameFlagDoNotQueue)
	if err != nil {
		return false, err
	}
	return reply == dbus.RequestNameReplyPrimaryOwner || reply == dbus.RequestNameReplyAlreadyOwner, nil
}

// toggleOwner calls Toggle on the launcher that owns the name.
func toggleOwner(conn *dbus.Conn) error {
	return conn.Object(busName, busPath).Call(busIface+".Toggle", dbus.FlagNoAutoStart).Err
}
