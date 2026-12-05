//go:build !sengugio

package main

import (
	"image"

	"gioui.org/app"
	"gioui.org/unit"
)

// The stock build links upstream Gio (go.mod): CI, the tests and goldens,
// and the X11 build for i3. Its window is opaque, so the panel is square
// with a 1 dp border and fills the window.

// transparent reports whether the window is transparent, so the panel is
// drawn rounded and shadowed over the desktop instead of square.
const transparent = false

// surfaceOptions are the window options of the opaque surface: none.
func surfaceOptions() []app.Option {
	return nil
}

// setInputRegion does nothing: stock Gio has no input region, and an
// opaque window that is all panel takes input everywhere.
func setInputRegion(w *app.Window, r image.Rectangle) {}

// persistentWindow says one window is kept for the session and made
// before the first Show (prewarm).
const persistentWindow = false

// canHide reports whether w can be unmapped instead of closed: never with
// stock Gio, so each Show makes a new window.
func canHide(w *app.Window) bool { return false }

// setVisible does nothing: stock Gio cannot unmap a window.
func setVisible(w *app.Window, visible bool) {}

// fitWindow makes the opaque window as tall as the panel (size, in
// pixels), so a short panel leaves no empty space below it. It sets the
// size and both limits, which the window manager reads as one fixed size;
// only when the size changed.
func fitWindow(w *app.Window, m unit.Metric, size image.Point, last *image.Point) {
	if size.Y <= 0 || size == *last {
		return
	}
	*last = size
	h := unit.Dp(m.PxToDp(size.Y))
	w.Option(app.Size(unit.Dp(windowW), h), app.MinSize(unit.Dp(windowW), h), app.MaxSize(unit.Dp(windowW), h))
}
