//go:build sengugio

package main

import (
	"image"

	"gioui.org/app"
	"gioui.org/unit"
)

// The sengugio build links Gio patched with
// patches/gio/0001-sengu-transparent-window.patch (the launcher's Docker
// stage on the Wayland desktops). Its window is transparent, so the panel
// is drawn rounded with a shadow, and only the panel takes input.

// transparent reports whether the window is transparent, so the panel is
// drawn rounded and shadowed over the desktop instead of square.
const transparent = true

// surfaceOptions are the window options of the transparent surface.
func surfaceOptions() []app.Option {
	return []app.Option{app.Transparent()}
}

// setInputRegion limits the window's input to r, the panel, in window
// pixels, so a click beside the panel reaches the window below.
func setInputRegion(w *app.Window, r image.Rectangle) {
	w.SetInputRegion(r)
}

// persistentWindow says one window is kept for the session and made
// before the first Show (prewarm).
const persistentWindow = true

// canHide reports whether w can be unmapped and mapped again instead of
// closed: the patched Wayland driver can, once it exists.
func canHide(w *app.Window) bool { return w.CanSetVisible() }

// setVisible unmaps (false) or maps again (true) the window.
func setVisible(w *app.Window, visible bool) { w.SetVisible(visible) }

// fitWindow does nothing: the transparent window keeps its size, and the
// panel inside it is already as tall as its content.
func fitWindow(w *app.Window, m unit.Metric, size image.Point, last *image.Point) {}
