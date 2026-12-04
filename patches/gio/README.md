# Gio patches

Sengu's changes to Gio (`gioui.org`), for `cmd/sengu-launcher` only. They are
made against **gioui.org v0.10.3**, the version `go.mod` pins.

The repository's `go.mod` stays on stock Gio. The launcher's Docker build
stage copies `$(go env GOMODCACHE)/gioui.org@v0.10.3` to `/gio`, applies each
patch in name order with `patch -d /gio -p1`, runs
`go mod edit -replace gioui.org=/gio` inside the stage and builds with
`-tags sengugio,nox11,novulkan`. Everything else (Sengu System, Welcome, the
installer, CI, the launcher's tests and its X11 build for i3) uses stock Gio;
the launcher builds there through `cmd/sengu-launcher/surface_stock.go`.

- `0001-sengu-transparent-window.patch`: `app.Transparent()` and
  `(*app.Window).SetInputRegion` on Wayland (an alpha EGL config, a
  transparent clear, an empty opaque region, and a `wl_surface` input
  region), so the launcher's panel floats over the desktop and a click
  beside it reaches the window below. The input region is also the
  `xdg_surface` window geometry, so the compositor places, centres and
  frames the panel, not the transparent surface around it (no focus ring
  or shadow around the clear area); the configured size and the size
  limits then refer to that geometry.

Re-check on every Gio bump; Renovate PRs for gioui.org must rebuild the
launcher stage.
