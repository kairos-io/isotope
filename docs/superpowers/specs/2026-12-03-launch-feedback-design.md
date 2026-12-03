# Launch feedback on COSMIC: dock bounce and a busy pointer

Status: design, approaches picked (2026-12-03): A with D option 1, busy pointer over every cursor. Not built.
Mock-ups of the five options considered: https://claude.ai/artifact/VGkmDod4MwTYAADEfMhpvM

## Why

When a user clicks an app in Sengu's COSMIC dock, nothing visible happens
until the app maps its first window; then the zoom-from-icon open effect
plays. A slow app (a cold Firefox, LibreOffice, a Flatpak) gives one to four
seconds of dead air, and users click again. Sengu's COSMIC already has
macOS-style motion (genie, spring, zoom from icon, dock magnification);
launch feedback is the missing piece of that polish.

## What the user picked

- **A, the bounce.** The dock icon of the app that is starting hops, like
  macOS, until the app's window appears.
- **D, the busy pointer, done with the cursor theme.** From the launch until
  the window appears, the pointer shows the theme's animated `progress`
  cursor (Bibata Modern Classic: the arrow with a spinning ring beside it).
  This covers launches from the dock, the app library and the launcher.

## Goals

1. A click on a dock icon that starts an app gets visible feedback at once
   and until the app's first window appears.
2. Launches from the app library and the launcher get the busy pointer.
3. Both are on by default on a fresh system; each can be turned off on the
   Look & feel page of Sengu System, live, with no logout.

## Non-goals

- The other mock-up options (ring and dot, ghost window, name toast).
- An amber spinner of Sengu's own drawing (option D2). The theme's
  `progress` cursor is used as it is.
- Feedback for launches from cosmic-files, notifications or the terminal.
  They can be added to the allowlist later (see "The compositor patch").
- sway, niri and i3.

## Anti-goals

- A busy pointer or a bouncing icon that keeps going after the window is on
  screen (an app that ignores the activation token must not leave the
  pointer busy for the full timeout).
- A busy pointer when nothing was launched (a privileged client asking for a
  token for some other reason).
- Windows moving, or the dock changing size, when a bounce starts or stops.
- Frames drawn on an idle desktop: the dock and the compositor redraw only
  while something animates.

## Approaches

For the busy pointer:

1. **The theme's `progress` cursor (picked).** cosmic-comp shows the cursor
   theme's `progress` shape instead of `default` while a launch is pending.
   Small patch, native look, consistent with the Bibata theme Sengu ships.
   Trade-off: the spinner has Bibata's colours, not amber, and while it shows
   it replaces every cursor shape (a text field's I-beam too) except a
   window move or resize.
2. **An amber spinner that Sengu draws beside the pointer.** On-brand and
   shown over every cursor shape, but a bigger compositor patch: its own
   render element, per-frame redraws, HiDPI tuning. Rejected for now.

For the bounce there is one sensible approach: the dock applet
(cosmic-app-list) animates the icon, next to the magnification code, in the
transparent strip that magnification already reserves. Doing it in the
compositor would need it to know dock icon positions per app, which only
the dock knows.

## Depends on

- The Bibata Modern Classic cursor theme (#24, on main since 2026-12-01):
  COSMIC's cursor theme, whose `progress` is a link to its animated
  `left_ptr_watch` (2.0.7). Without a theme COSMIC draws its built-in arrow,
  and a theme without `progress` gives its default arrow (`Cursor::load`'s
  fallback).
- The magnification patches `cosmic-applets/0001-sengu-dock-magnify.patch`
  and `cosmic-panel/0001-sengu-applet-overflow.patch`, already on main.

## The settings

Two new keys in the cosmic-config context `io.kairos.Sengu.Effects`
(version 1), shipped in `rootfs/cosmic/usr/share/cosmic/io.kairos.Sengu.Effects/v1/`:

| Key | RON values | Default | Read by |
|---|---|---|---|
| `launch_bounce` | `true`, `false` | `true` | cosmic-app-list |
| `launch_cursor` | `true`, `false` | `true` | cosmic-comp |

Like `magnify`, neither depends on the global `enabled` key: they are
feedback, not decoration. A missing or bad value means the default.

## The dock patch

`patches/cosmic/cosmic-applets/0002-sengu-launch-bounce.patch`, applied
after 0001, against cosmic-applets epoch-1.11.0.

- **Start.** `Message::Exec` (`cosmic-app-list/src/app.rs`, the token request
  before `spawn_desktop_exec`) marks the dock item as launching, with the
  start time. Only when `launch_bounce` is on. `Message::Exec(String,
  Option<usize>, bool)` (app.rs:401) does not say which item was clicked, so
  the patch adds the item id to it; it is sent from a left click with no
  windows, a middle click, and the "New window", "Run on GPU" and desktop
  action menu entries (app.rs:293-308, 2113-2160, 2524), and all of them
  bounce.
- **Motion.** The icon moves away from the screen edge (up for a bottom
  dock; away from the edge for a side or top dock), in repeated hops of
  about 650 ms each, to about half an icon high, with an ease-out rise and
  an ease-in fall. It combines with magnification (the bounce offset is
  added to the magnified drawing). Exact curve and height are tuned by eye.
  The running dot under the icon appears only when the window does.
- **Room to move.** The icon hops into the strip one icon thick that 0001
  adds for magnification. 0001 adds the strip only when `magnify` is on;
  with this patch the strip is there when `magnify` or `launch_bounce` is
  on. The strip is transparent, takes no input and is not in the exclusive
  zone (cosmic-panel patch 0001), so windows and the bar do not move. The
  desktop entry keeps `X-SenguOverflow=true`.
- **Stop.** The bounce ends, finishing the hop in progress, when the dock
  sees a new toplevel for that item (the same matching that draws the
  running dot), counted against the toplevels the item had at the click, so
  a "New window" of an app that already runs also stops it. That matching
  can miss: an app whose window's app_id does not lead back to its desktop
  entry, or a window that `filter_top_levels` hides (another workspace or
  output, app.rs:646-660). So, as a fallback (builder's call, made in
  review): when exactly one item is bouncing, any new toplevel the applet
  sees in the unfiltered list stops it; with two or more bouncing, only a
  match stops one. It also ends after 10 s, and at once when
  `launch_bounce` is turned off.
- **Clicks while bouncing.** Another click on the same icon does not start a
  second launch timer; it behaves as upstream does.
- **Frames.** The applet redraws only while an icon bounces.
- **The strip is now there by default.** `magnify` ships `false` and
  `launch_bounce` `true`, so every fresh system gets the transparent strip,
  a path that until now ran only with magnification on. Test the dock with
  magnification off (the Sengu dock does not autohide).

## The compositor patch

`patches/cosmic/cosmic-comp/0007-sengu-launch-cursor.patch`, applied after
0006, against cosmic-comp epoch-1.11.0.

- **Pending launches.** A small `PendingLaunches` set of (token, deadline)
  in `state.common`.
- **Start.** In `XdgActivationHandler::token_created`
  (`src/wayland/handlers/xdg_activation.rs`), in the privileged-client
  branch, add the token when `launch_cursor` is on and the token's
  `app_id` is in an allowlist: `com.system76.CosmicAppList`
  (cosmic-app-list-config/src/lib.rs:9, sent at app.rs:1504-1511),
  `com.system76.CosmicAppLibrary` (cosmic-applibrary/src/app.rs:698, only
  from `activate_app`), `com.system76.CosmicLauncher`
  (cosmic-launcher/src/app.rs:588, only for a desktop entry). Each asks a
  token only to launch. `not_sandboxed()` is true for every non-Flatpak
  client (state.rs:167-173), so the allowlist is the real filter; an app
  that claims one of these ids can only make the pointer busy for 10 s,
  which is harmless.
- **Stop.** A token leaves the set when:
  - `request_activation` is called with it (Wayland apps, including a
    single-instance app that raises its existing window with the token), or
    the X11 path in `src/xwayland.rs` uses it;
  - any new toplevel maps, for apps that ignore the token; this clears the
    whole set, as the pointer cannot tell which launch a window belongs to.
    X11 needs no path of its own: `map_window_notify` calls
    `Shell::map_window` (xwayland.rs:837-868). `Shell::map_window` cannot
    reach `state.common`, so the clear goes in its callers;
  - its deadline passes: 10 s after it was created. A launch that opens no
    window (a tray app, a failed exec) keeps the pointer busy that long,
    as a macOS bounce runs out; accepted (builder's call, made in review);
  - `launch_cursor` is turned off (clear the set).
- **Drawing.** In `draw_cursor` (`src/backend/render/cursor.rs`), while the
  set is not empty, draw the theme's `CursorIcon::Progress` in place of
  whatever cursor would be drawn: a named shape, `Default`, or a client's own
  cursor surface (XWayland apps, GTK3 and older Qt or Electron apps draw
  their own). The one exception is a compositor grab that sets its own
  shape (a window move or resize): its shape wins. So a text field shows
  the busy pointer, not the I-beam, for the second or two of a launch; the
  user picked this in review, as KDE does, because many app windows draw
  their own cursor and the busy pointer would otherwise often not show.
  A hidden cursor (`state.hidden`) stays hidden. `Seat::cursor_geometry`
  (src/shell/seats.rs:432-478) resolves the named cursor on its own and
  needs the same mapping, so the hotspot and size match.
- **Redraws.** `draw_cursor` picks the animation frame from the draw time
  only (cursor.rs:800-803), and outputs redraw only on damage or while
  `animations_going()` (src/backend/kms/surface/mod.rs:883,910). So while
  the set is not empty, `animations_going()` (or an equivalent) is true and
  the busy cursor keeps spinning; a calloop timer at the next deadline makes
  sure the pointer goes back to the arrow when nothing else redraws.

## Sengu System

On the Look & feel page (`cmd/sengu-system/page_look.go`), COSMIC only, like
the other effect rows:

- In the Dock group, under "Magnify icons": **Bounce while an app starts**,
  on/off, key `launch_bounce`.
- In the Window effects group: **Busy pointer while an app starts**, on/off,
  key `launch_cursor`. Not greyed out when "Window effects" is off.

Both write only the user's key, as the existing rows do; "Restore the
defaults" covers them. Strings go through `i18n.T`, with Italian and
Spanish in `pkg/i18n/po/sengu-system/` (`go run ./tools/i18n update`). The
user guide page that describes the Look & feel page gets two sentences.

`CLAUDE.md`'s Sengu System row (Look & feel) lists the effect keys and the
patches: add `launch_bounce`, `launch_cursor`, `cosmic-comp/0007` and
`cosmic-applets/0002` there, in "The Sengu look" section's patch list, and in
`patches/cosmic/README.md`.

## Tests

- Rust, dock patch: the bounce offset is 0 at the start and the end of each
  hop and never negative; it stops at the first new toplevel and at 10 s;
  the strip is on when either key is on and off when both are off.
- Rust, compositor patch: `PendingLaunches` adds only allowlisted tokens,
  removes on activation, clears on a map and on the setting, expires at the
  deadline; while the set is not empty every shape and a client cursor
  surface become `Progress`, except a move or resize grab's shape and a
  hidden cursor; with the set empty nothing changes.
- `test/cosmic/check-effects.sh`: the two new default files, and the image
  checks that cosmic-comp and cosmic-app-list contain the key names.
- Go: the two rows write their keys in RON, hidden off COSMIC; screenshot
  tests updated.
- Manual, on a VM image (record it): click a slow app in the dock, in the
  app library and in the launcher; launch an app that does not use the
  token; launch two apps at once; turn each switch off mid-launch.

## Left to the builder

- The hop curve, height and period, tuned by eye against the mock-up.
- How to wire the bounce offset into the magnify drawing code.
- The exact allowlist strings.
- The patch commit messages, in the style of the existing patches
  (`git format-patch -1 --no-signature`), and the `patches/cosmic/README.md`
  entries.
