# Look & feel page: dock and panel

Status: design (2026-11-30). First of two projects on one page; the second
is window effects, `2026-11-30-cosmic-effects-design.md`.

## Why

On COSMIC, people want the bottom dock to behave like the macOS one
(automatic hiding and so on), to switch between styles (Isotope's, stock
COSMIC's, others), and to change all of it from Isotope's own settings,
not only from COSMIC Settings.

## What exists (COSMIC epoch-1.11.0)

- cosmic-panel already supports hiding: the dock's `autohide` key is
  `Never`, `OnOverlap` (hide when a window covers it) or `Always`, with
  `autohide_behavior` (`wait_time`, `transition_time`, `handle_size`,
  `unhide_delay`). Size is `size` (`XS` to `XL`). cosmic-panel follows its
  config files live.
- Isotope's layout (`rootfs/cosmic/usr/share/cosmic-layouts/isotope`) has a
  floating dock: bottom, `anchor_gap`, `border_radius: 160`, opacity 0.8,
  size `L`, `autohide: Never`.
- `/usr/share/cosmic-layouts` holds COSMIC's own layouts (from
  cosmic-initial-setup) and Isotope's. Isotope Welcome's Layout page lists
  and applies them (`Layouts`, `ApplyLayout`, `CurrentLayout` in
  `cmd/isotope-welcome/cosmic.go`).
- No icon magnification and no launch bounce in COSMIC's dock.

## Goals

1. A new Isotope System page, "Look & feel" (`isotope system look`), shown
   only on COSMIC, with a DOCK AND PANEL section.
2. Style: pick one of the layouts in `/usr/share/cosmic-layouts` (Isotope
   first, then COSMIC's), applied at once, the same way Isotope Welcome does.
3. Hide the dock: Never, When a window covers it, Always.
4. Dock size: Small, Medium, Large (`S`, `M`, `L`).
5. The page's later WINDOW EFFECTS section is the effects project.

## Non-goals

- Magnification and launch bounce (a later step of the effects project:
  a cosmic-applets patch).
- The top panel's options, and a dock editor (which apps, order). COSMIC
  Settings has them; the page links to it.
- sway, i3 and niri: they have no dock. The PR says so (CLAUDE.md, "Every
  desktop variant has the same feature set").

## Anti-goals

- Losing a user's own panel changes without warning: changing the style
  replaces the panel config, so the page asks first when the user's
  config differs from every layout.
- Writing outside `~/.config/cosmic`. No root, no daemon, no polkit.

## Approaches

- **Isotope System page that writes cosmic-config files (picked).** Same
  as the effects project's approach A.
- A COSMIC Settings patch: rejected for the same reasons as approach B of
  the effects project.

## Design

- Move the layout code from `cmd/isotope-welcome/cosmic.go` to a new
  package `pkg/cosmiclayout` (pure Go, no cgo), used by both programs.
  Isotope Welcome's behavior stays the same.
- The page reads and writes `~/.config/cosmic/com.system76.CosmicPanel.Dock/v1/`
  `autohide` and `size` as RON (one value per file, as cosmic-config writes),
  with the system default from `/usr/share/cosmic/...` when the user has no
  file. Applying a style writes the layout's files, so after a style change
  the hide and size controls show the new style's values.
- When the current config matches no layout, the style shows "Custom", and
  picking a style asks "Replace your panel settings?".
- A "COSMIC Settings…" link opens `cosmic-settings dock`.
- Defaults do not change: Isotope keeps `autohide: Never` (as macOS does by
  default) and size `L`.
- All strings through `i18n.T`, Italian and Spanish; the user guide's COSMIC
  page gets a "Dock and panel" section; the Isotope System row in CLAUDE.md
  lists the page.

```
Look & feel
────────────────────────────────────────────────
DOCK AND PANEL
Style            [ Isotope            ▾ ]
Hide the dock    ● Never  ○ When a window covers it  ○ Always
Dock size        ○ Small  ○ Medium  ● Large
                 COSMIC Settings…
```

## Tests

- `pkg/cosmiclayout`: the tests moved from Isotope Welcome, plus reading
  and writing `autohide` and `size`, and "Custom".
- Isotope System: the page writes exactly the changed file; hidden off
  COSMIC; screenshot goldens `testdata/look-*.png` and an Italian one.
- `test/system/check-system-menu.sh` knows the new page name.
- Manual on a COSMIC VM: each style, each hide mode, each size, live.

## Left to the builder

- Where the page sits in the sidebar (my call: after Desktop & image).
- The exact wording of labels and the guide section.
