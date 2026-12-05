//go:build !sengugio

package main

import (
	"image"

	"gioui.org/app"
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

// canHide reports whether w can be unmapped instead of closed: never with
// stock Gio, so each Show makes a new window.
func canHide(w *app.Window) bool { return false }

// setVisible does nothing: stock Gio cannot unmap a window.
func setVisible(w *app.Window, visible bool) {}
