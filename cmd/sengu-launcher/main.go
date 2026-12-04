// Command sengu-launcher is the Sengu menu on Super+Esc: a Spotlight-style
// panel with the quick settings, one-tap actions and recent items, and a
// search over apps, Sengu System's pages, actions and switches. The session
// starts it resident (`sengu-launcher --daemon`); `sengu launcher toggle`
// shows and hides it over the session bus. See
// docs/superpowers/specs/2026-12-04-sengu-launcher-design.md.
package main

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"gioui.org/app"
	"gioui.org/io/system"
	"gioui.org/op"
	"gioui.org/unit"
	"github.com/godbus/dbus/v5"
	"golang.org/x/sys/unix"

	"github.com/kairos-io/sengu/pkg/appearance"
	"github.com/kairos-io/sengu/pkg/cosmicconfig"
	"github.com/kairos-io/sengu/pkg/cosmictheme"
	"github.com/kairos-io/sengu/pkg/flatpak"
	"github.com/kairos-io/sengu/pkg/guikit"
	"github.com/kairos-io/sengu/pkg/launcher"
)

// appID is the window's Wayland app_id and X11 class: the window rules of
// sway, i3 and niri float, centre and keep it above by this name.
const appID = "sengu-launcher"

func init() { app.ID = appID }

const usage = "usage: sengu-launcher [--daemon]"

// parseArgs reads the command line: --daemon or nothing.
func parseArgs(args []string) (daemonMode, ok bool) {
	switch {
	case len(args) == 0:
		return false, true
	case len(args) == 1 && args[0] == "--daemon":
		return true, true
	}
	return false, false
}

func main() {
	daemonMode, ok := parseArgs(os.Args[1:])
	if !ok {
		fmt.Fprintln(os.Stderr, usage)
		os.Exit(2)
	}
	session, err := dbus.ConnectSessionBus()
	if err != nil {
		fmt.Fprintf(os.Stderr, "sengu-launcher: no session bus: %v\n", err)
		os.Exit(1)
	}
	d := newDaemon(nil)
	if err := export(session, d); err != nil {
		fmt.Fprintf(os.Stderr, "sengu-launcher: %v\n", err)
		os.Exit(1)
	}
	owned, err := claim(session)
	if err != nil {
		fmt.Fprintf(os.Stderr, "sengu-launcher: %v\n", err)
		os.Exit(1)
	}
	if !owned {
		// Another launcher runs: --daemon has nothing to do, a plain
		// start toggles that one.
		if daemonMode {
			os.Exit(0)
		}
		if err := toggleOwner(session); err != nil {
			fmt.Fprintf(os.Stderr, "sengu-launcher: %v\n", err)
			os.Exit(1)
		}
		os.Exit(0)
	}
	d.host = newGioHost(session)
	go d.run()
	if !daemonMode {
		d.post(msg{kind: msgShow})
	}
	app.Main()
}

// gioHost opens Gio windows over one index, kept for the life of the
// process.
type gioHost struct {
	session *dbus.Conn
	th      *guikit.Theme
	idx     *Index
	hooks   Hooks
	cosmic  bool
	home    string
	refresh func()
	drawMu  sync.Mutex
	current atomic.Pointer[gioWindow]
}

// newGioHost reads the session and builds the index.
func newGioHost(session *dbus.Conn) *gioHost {
	home, _ := os.UserHomeDir()
	desktop := sessionDesktop(os.ReadFile, os.Getenv)
	cosmic := desktop == "cosmic"
	live := isLive()
	h := &gioHost{session: session, th: guikit.NewTheme(), idx: &Index{}, cosmic: cosmic, home: home}
	h.idx.Changed = h.invalidate

	var ctl launcher.Controls
	sys, err := dbus.ConnectSystemBus()
	if err != nil {
		fmt.Fprintf(os.Stderr, "sengu-launcher: the system bus: %v\n", err)
	} else {
		ctl = launcher.NewControls(sys, session, appearance.ExecRunner{}, desktop, home)
	}
	icons := launcher.NewIcons(os.Getenv)
	h.hooks = Hooks{
		Controls: ctl,
		Run: func(c launcher.Command) error {
			return startDetached(commandArgv(c, desktop), c.Dir)
		},
		Recent: launcher.OpenRecent(""),
		Icons:  newIconCache(icons.Load, h.invalidate),
		Cosmic: cosmic,
	}

	dirs := launcher.AppDirs(os.Getenv)
	apps, _ := launcher.LoadApps(dirs, os.Getenv("XDG_CURRENT_DESKTOP"))
	var cs []launcher.Control
	if ctl != nil {
		cs = ctl.List()
	}
	h.idx.Update(func(d *Data) {
		d.Apps = apps
		d.Actions = launcher.Actions(menuList(), live)
		d.Settings = launcher.SettingsFor(live, cosmic)
		d.Controls = cs
		d.Live = live
	})
	go func() {
		if cat, err := flatpak.New().LoadCatalog(); err == nil {
			h.idx.Update(func(d *Data) { d.Catalog = cat })
		}
	}()
	h.refresh = func() {
		go func() {
			if ctl != nil {
				list := ctl.List()
				h.idx.Update(func(d *Data) { d.Controls = list })
			}
			if sys != nil {
				u := updateItem(sys)
				h.idx.Update(func(d *Data) { d.Update = u })
			}
		}()
	}
	if sys != nil {
		go func() {
			u := updateItem(sys)
			h.idx.Update(func(d *Data) { d.Update = u })
		}()
	}
	go watchApps(dirs, func() {
		apps, _ := launcher.LoadApps(dirs, os.Getenv("XDG_CURRENT_DESKTOP"))
		h.idx.Update(func(d *Data) { d.Apps = apps })
	})
	return h
}

// invalidate redraws the open window, if any.
func (h *gioHost) invalidate() {
	if w := h.current.Load(); w != nil {
		w.w.Invalidate()
	}
}

// open makes a new window with a fresh launcher in it.
func (h *gioHost) open(d *daemon) window {
	h.idx.Update(func(d *Data) { d.Status = "" })
	h.refresh()
	u := newUI(h.th, h.palette(), h.idx, h.hooks)
	u.animate = h.animate()
	gw := &gioWindow{w: new(app.Window), hide: make(chan struct{}, 1)}
	h.current.Store(gw)
	go gw.run(h, d, u)
	return gw
}

// palette is the running theme's: COSMIC's on COSMIC, else Sengu's day
// or night palette from the portal, as Sengu System.
func (h *gioHost) palette() guikit.Palette {
	if h.cosmic {
		return guikit.CosmicPalette(cosmictheme.Load(cosmictheme.Dirs(os.Getenv, h.home), os.ReadFile))
	}
	return guikit.SenguPalette(portalDark(h.session))
}

// animate says whether the opening motion plays: not with
// SENGU_REDUCED_MOTION=1, nor on COSMIC with the window effects off.
func (h *gioHost) animate() bool {
	if os.Getenv("SENGU_REDUCED_MOTION") == "1" {
		return false
	}
	if !h.cosmic {
		return true
	}
	c := cosmicconfig.Context{Name: "io.kairos.Sengu.Effects", Version: "v1", Home: h.home,
		SystemDirs: []string{"/usr/share/cosmic"}}
	raw, _, err := c.Read("enabled")
	if err != nil {
		return true
	}
	on, ok := cosmicconfig.Bool(strings.TrimSpace(raw))
	return !ok || on
}

// gioWindow is one open window and its event loop.
type gioWindow struct {
	w    *app.Window
	hide chan struct{}
}

// close asks the event loop to close the window.
func (gw *gioWindow) close() {
	select {
	case gw.hide <- struct{}{}:
	default:
	}
	gw.w.Invalidate()
}

// run is the window's event loop. Only this goroutine touches the window:
// setInputRegion uses the Wayland connection directly.
func (gw *gioWindow) run(h *gioHost, d *daemon, u *UI) {
	w := gw.w
	// The transparent surface is chosen when the EGL context is made, so
	// its options come in the first Option call.
	opts := append(surfaceOptions(),
		app.Title("Sengu"),
		app.Size(unit.Dp(windowW), unit.Dp(windowH)),
		app.MinSize(unit.Dp(windowW), unit.Dp(windowH)),
		app.MaxSize(unit.Dp(windowW), unit.Dp(windowH)),
		app.Decorated(false))
	w.Option(opts...)
	var ops op.Ops
	focused, closing := false, false
	shut := func() {
		if !closing {
			closing = true
			w.Perform(system.ActionClose)
		}
	}
	for {
		e := w.Event()
		select {
		case <-gw.hide:
			shut()
		default:
		}
		switch e := e.(type) {
		case app.DestroyEvent:
			h.current.CompareAndSwap(gw, nil)
			if e.Err != nil {
				fmt.Fprintf(os.Stderr, "sengu-launcher: %v\n", e.Err)
			}
			d.closed(gw)
			return
		case app.ConfigEvent:
			// A click beside the panel, or another window, takes the
			// focus: close. Only after the window had it.
			if e.Config.Focused {
				focused = true
			} else if focused {
				shut()
			}
		case app.FrameEvent:
			gtx := app.NewContext(&ops, e)
			if !closing {
				h.drawMu.Lock()
				u.Layout(gtx)
				h.drawMu.Unlock()
			}
			e.Frame(gtx.Ops)
			if closing {
				continue
			}
			setInputRegion(w, u.Panel())
			if u.Closed() {
				shut()
			}
		}
	}
}

// menuList is `sengu-menu --list`: the entries this session has.
func menuList() []byte {
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	out, err := exec.CommandContext(ctx, "sengu-menu", "--list").Output()
	if err != nil {
		fmt.Fprintf(os.Stderr, "sengu-launcher: sengu-menu --list: %v\n", err)
	}
	return out
}

// updateItem is the update row from sengu-updated's Status, nil without
// one (or without the daemon: it is not started for this).
func updateItem(sys *dbus.Conn) *launcher.Result {
	var st map[string]dbus.Variant
	obj := sys.Object("io.kairos.SenguUpdate1", "/io/kairos/SenguUpdate1")
	if err := obj.Call("io.kairos.SenguUpdate1.Status", dbus.FlagNoAutoStart).Store(&st); err != nil {
		return nil
	}
	if r, ok := launcher.UpdateItem(st); ok {
		return &r
	}
	return nil
}

// portalDark asks the desktop portal for color-scheme: light only when
// it says light (2); dark, Sengu's default, otherwise.
func portalDark(conn *dbus.Conn) bool {
	if conn == nil {
		return true
	}
	var v dbus.Variant
	err := conn.Object("org.freedesktop.portal.Desktop", "/org/freedesktop/portal/desktop").
		Call("org.freedesktop.portal.Settings.ReadOne", dbus.FlagNoAutoStart, "org.freedesktop.appearance", "color-scheme").Store(&v)
	if err != nil {
		return true
	}
	for range 3 {
		switch x := v.Value().(type) {
		case uint32:
			return x != 2
		case dbus.Variant:
			v = x
			continue
		}
		break
	}
	return true
}

// watchApps calls changed once a burst of changes in the applications
// directories settles: one inotify watch per directory that exists, and no
// timer until something changes.
func watchApps(dirs []string, changed func()) {
	fd, err := unix.InotifyInit1(unix.IN_CLOEXEC)
	if err != nil {
		return
	}
	defer unix.Close(fd)
	const mask = unix.IN_CLOSE_WRITE | unix.IN_MOVED_TO | unix.IN_MOVED_FROM | unix.IN_CREATE | unix.IN_DELETE
	n := 0
	for _, d := range dirs {
		if real, err := filepath.EvalSymlinks(d); err == nil {
			if _, err := unix.InotifyAddWatch(fd, real, mask); err == nil {
				n++
			}
		}
	}
	if n == 0 {
		return
	}
	buf := make([]byte, 8192)
	var pending atomic.Bool
	for {
		if _, err := unix.Read(fd, buf); err != nil {
			if err == unix.EINTR {
				continue
			}
			return
		}
		if pending.CompareAndSwap(false, true) {
			time.AfterFunc(500*time.Millisecond, func() {
				pending.Store(false)
				changed()
			})
		}
	}
}
