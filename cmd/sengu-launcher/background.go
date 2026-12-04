package main

import (
	"context"
	"sync/atomic"
	"time"

	"github.com/godbus/dbus/v5"

	"github.com/kairos-io/sengu/pkg/launcher"
)

// The session facts a Show needs but must never wait for: the portal's
// colour scheme and sengu-updated's status. Both are read in the
// background with a timeout; a Show draws the last value known.

// busTimeout bounds every background call: a stuck portal or daemon
// costs a stale value, never a frozen launcher.
const busTimeout = 2 * time.Second

const (
	portalName    = "org.freedesktop.portal.Desktop"
	portalPath    = dbus.ObjectPath("/org/freedesktop/portal/desktop")
	settingsIface = "org.freedesktop.portal.Settings"
)

// scheme is the portal's colour scheme: dark unless the portal says light.
type scheme struct {
	light atomic.Bool
}

// dark is the last scheme known; it never blocks.
func (s *scheme) dark() bool { return !s.light.Load() }

// follow reads color-scheme once in the background, then follows the
// portal's SettingChanged signal. changed runs after each new value.
func (s *scheme) follow(conn *dbus.Conn, changed func()) {
	if conn == nil {
		return
	}
	set := func(v dbus.Variant) {
		if x, ok := schemeValue(v); ok && s.light.Swap(x == 2) != (x == 2) && changed != nil {
			changed()
		}
	}
	if err := conn.AddMatchSignal(dbus.WithMatchInterface(settingsIface), dbus.WithMatchMember("SettingChanged")); err == nil {
		ch := make(chan *dbus.Signal, 8)
		conn.Signal(ch)
		go func() {
			for sig := range ch {
				if sig.Name != settingsIface+".SettingChanged" || len(sig.Body) < 3 {
					continue
				}
				ns, _ := sig.Body[0].(string)
				key, _ := sig.Body[1].(string)
				v, ok := sig.Body[2].(dbus.Variant)
				if ns == "org.freedesktop.appearance" && key == "color-scheme" && ok {
					set(v)
				}
			}
		}()
	}
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), busTimeout)
		defer cancel()
		var v dbus.Variant
		err := conn.Object(portalName, portalPath).CallWithContext(ctx, settingsIface+".ReadOne",
			dbus.FlagNoAutoStart, "org.freedesktop.appearance", "color-scheme").Store(&v)
		if err == nil {
			set(v)
		}
	}()
}

// schemeValue unwraps color-scheme: a uint32, in a variant (ReadOne) or in
// a variant in a variant (the older Read).
func schemeValue(v dbus.Variant) (uint32, bool) {
	for range 3 {
		switch x := v.Value().(type) {
		case uint32:
			return x, true
		case dbus.Variant:
			v = x
			continue
		}
		break
	}
	return 0, false
}

// updates reads sengu-updated's status for the update item, one call at a
// time.
type updates struct {
	sys  *dbus.Conn
	busy atomic.Bool
}

// refresh starts a Status call unless one is running, and hands its
// result to post. It never blocks.
func (u *updates) refresh(post func(*launcher.Result)) {
	if u.sys == nil || !u.busy.CompareAndSwap(false, true) {
		return
	}
	go func() {
		defer u.busy.Store(false)
		ctx, cancel := context.WithTimeout(context.Background(), busTimeout)
		defer cancel()
		var st map[string]dbus.Variant
		obj := u.sys.Object("io.kairos.SenguUpdate1", "/io/kairos/SenguUpdate1")
		// Not started for this: the launcher must not keep a root process
		// alive.
		if err := obj.CallWithContext(ctx, "io.kairos.SenguUpdate1.Status", dbus.FlagNoAutoStart).Store(&st); err != nil {
			return
		}
		if r, ok := launcher.UpdateItem(st); ok {
			post(&r)
			return
		}
		post(nil)
	}()
}
