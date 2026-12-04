# The Sengu launcher: Spotlight with controls, on Super+Esc

Status: design, look picked (2026-12-04): "Spotlight + controls", v3 of the
mock-ups. Not built.
Mock-ups: `.superpowers/brainstorm/*/content/launcher-mix-v3.html` (local; the
three first styles are `launcher-styles.html`).

## Why

The Sengu menu on Super+Esc (`rootfs/common/usr/bin/sengu-menu`) is a
265-line shell script that lists its entries through `sengu-pick`: fuzzel
on Wayland, dmenu on i3, a plain text list in the Sengu palette with Nerd
Font glyphs. Sub-choices (Capture, Power, Update) open a second list. Its
"Apps" entry opens yet another launcher per desktop (fuzzel, Noctalia's,
cosmic-launcher, `sengu-apps`). It works, but it "really misses style and
isn't that great to see"; the user wants it to feel like "a really nice
polished, top tier product". It is also one of the clips the public site
and the launch videos show (`2026-12-04-public-site-design.md`), so it must
be done before lane 3 films it.

## What the user picked

**Spotlight with controls** (a mix of the "Spotlight" and "Command center"
mock-ups):

- A compact panel, centred near the top of the screen, opened by Super+Esc.
- **Nothing typed:** it is a small control center. Four toggles in a 2×2
  grid (Wi-Fi with the network's name, Bluetooth with the connected device,
  Do not disturb, dark style), volume and brightness sliders, a row of
  one-tap actions (Screenshot, Clipboard, Emoji, Lock, Power), then a few
  recent items (apps, and "Sengu 1.1 is ready to install" when an update is
  staged or available).
- **Typing:** the controls step aside and grouped results take over: Best
  match, Actions, Settings, Apps (installed first, then Flathub apps not yet
  installed). Every control is also a result ("wifi" finds the toggle; a
  toggle result shows a switch in its row).
- A footer with the keys: ↑↓ move, ↵ open, Tab actions, Esc close.
- Clicking a toggle flips it in place; Tab or a right-click on it opens its
  detail in Sengu System (`sengu system network`, `sengu system bluetooth`)
  on every desktop (decided in review: one place, Sengu's own, no fuzzel
  list; the launcher itself never lists networks or asks for a password).
  `sengu-menu Wi-Fi` and `Bluetooth` called from elsewhere keep today's
  targets.

## Goals

1. Super+Esc shows the launcher on all four desktops, the same window, the
   same keys, the same results (CLAUDE.md: every variant has the same
   feature set).
2. It feels instant: the panel is on screen within 100 ms of the key on a
   typical laptop, and the first keystroke is never lost.
3. Every entry of today's Sengu menu is reachable from it, by search or by a
   control, and does what it does today on each desktop.
4. Apps from every source launch from it: `.desktop` files (system, user,
   Flatpak exports) and Flathub results that open their page in Sengu
   System's Apps page to install.
5. It looks like Sengu: `pkg/guikit`, the Sengu palette (or the COSMIC
   theme's colours on COSMIC, as Sengu System does), Urbanist and Inter, the
   Conflux icons.

## Non-goals (first version)

- Calculator, unit conversion, file search, web search, inline emoji grid,
  window switching, plugins. The result model leaves room for them.
- Replacing COSMIC's own app library or Noctalia's launcher; they stay
  reachable as apps. Super+D on tiling styles keeps today's launcher.
- Replacing COSMIC's panel quick settings (`applets/sengu-quick`) or the
  tray. The launcher's controls are a second door to the same switches.
- Night light as a toggle on COSMIC (no gamma control there, as today); on
  sway, i3 and niri it is a result, not one of the four tiles.
- A screen recorder (no recorder ships).

## Anti-goals

- A launcher that differs per desktop in look or keys.
- A blank or half-drawn frame when it opens, or a visible delay that makes
  people type into the window behind it.
- Losing any of today's behaviour: the live desktop's "Install Sengu" first,
  no Lock on live, the agent image's terminal fallbacks, `sengu-menu ENTRY`
  as a command (Sengu Welcome runs `sengu-menu Help`).
- A launcher that runs privileged code or takes a password itself; actions
  go through the same tools, daemons and polkit as today.
- Background work while hidden (no polling Flathub, no redraws).

## Approaches

1. **A new graphical tool, `sengu-launcher`, on `pkg/guikit` (picked).**
   Built like Sengu System and Sengu Welcome (Gio, cgo, two builds: Wayland
   for sway, COSMIC and niri, X11 for i3), resident after login so it opens
   at once. It draws the UI and does the search; actions run through the
   existing `sengu-menu` entries, so the per-desktop logic and its tests stay
   where they are.
2. **Restyle fuzzel and dmenu.** Cheap, but they cannot show grouped
   sections, detail lines, toggles, sliders or a preview of state. Rejected:
   it cannot reach the picked look.
3. **Use and theme each desktop's own launcher** (cosmic-launcher, Noctalia,
   fuzzel, rofi). Four launchers with four behaviours; breaks "Sengu is
   Sengu" and the same-features rule. Rejected.
   Within it, the floating look needs a patched Gio (see "The window").
4. **A COSMIC applet or libcosmic app (Rust, iced).** Native on COSMIC, but
   i3 is X11 and sway and niri would get a second toolkit; GPL. Rejected for
   the launcher; the panel applets stay Rust.

## How it fits

### Program and process

- `cmd/sengu-launcher/` (a new binary, like `cmd/sengu-system`), reached
  through `sengu launcher` (a subcommand of `cmd/sengu`, as `sengu system`
  runs `sengu-system`).
- **Resident.** The session starts `sengu-launcher --daemon` hidden (the
  same four wirings as Sengu Welcome's login hook: `exec` in sway and i3,
  `spawn-at-startup` on niri, `/etc/xdg/autostart` on COSMIC). It owns
  `io.kairos.SenguLauncher1` on the session bus (the pattern of
  `io.kairos.SenguSystem1` in `cmd/sengu-system/main.go`) with `Show()`,
  `Toggle()` and `Hide()`.
- **The key.** Super+Esc keeps running `sengu-menu` with no argument (the
  COSMIC shortcut sed in the Dockerfile, the sway, i3 and niri configs and
  the `sengu-mark` applet all spawn it). With no argument, `sengu-menu`
  first calls `Toggle()` on the bus (through `busctl --user` or a tiny
  `sengu launcher toggle`); when nothing answers, it starts
  `sengu-launcher` once in the foreground; when the binary is missing or the
  session is not graphical (the agent image keeps its own menu), it falls
  back to today's `sengu-pick` list. So no binding changes, and the applet
  keeps working.
- **Window.** A borderless window (`app.Decorated(false)`), app ID and X11
  class `sengu-launcher`, floated, centred and kept above by window rules
  on sway, i3 and niri, as the other Sengu windows are; closed (hidden, not
  exited) on Esc, on a launch and on focus loss. Gio has no layer-shell, so
  on COSMIC the builder must confirm that cosmic-comp centres a new
  undecorated window and gives it focus; if it does not, see "Open
  questions".
- **Hidden means idle:** no timers, no inotify on app folders while hidden
  beyond one watch per folder; the app index is rebuilt on a change.

### Results

One model: a result has a kind (app, action, setting, toggle, Flathub app),
a title, an optional detail line, an icon, a primary action and optional
secondary actions (Tab).

- **Apps:** the `.desktop` files of `XDG_DATA_DIRS` and
  `XDG_DATA_HOME` (Flatpak exports included), honouring `NoDisplay`,
  `Hidden`, `OnlyShowIn`/`NotShowIn` for the current desktop and
  `TryExec`; launched as the desktop entry says (with the activation token
  where the compositor offers xdg-activation, so the busy pointer and dock
  bounce of `2026-12-03-launch-feedback-design.md` fire), detached.
  Icons from the icon theme (Conflux), as Sengu System's Apps page loads
  them.
- **Flathub apps:** from the appstream catalog Sengu System already reads
  (`pkg/flatpak`), only when no installed app matches well, at most three;
  the primary action opens `sengu system apps` on that app.
- **Actions:** today's `sengu-menu` entries, split where they had a
  sub-list: "Take a screenshot" and "Screenshot of an area or window",
  "Lock", "Log out", "Suspend", "Restart", "Power off", "Check for updates",
  "Install Sengu" (live), "Emoji", "Clipboard history", "Keyboard
  shortcuts", "Welcome", "Install apps", "Extensions", "Backup",
  "Recovery key" (where the menu shows it today). Each runs
  `sengu-menu ENTRY [CHOICE]`, so the shell keeps the per-desktop
  dispatch: `sengu-menu` gains a second argument for the sub-choice
  (`sengu-menu Capture area`, `sengu-menu Power restart`) and skips its
  `sengu-pick` list when it is given. The same `command -v` and live-marker
  conditions decide which actions exist (the launcher asks
  `sengu-menu --list`, which prints the entries the current session has, so
  the conditions are in one place).
- **Settings:** Sengu System's pages (`sengu system PAGE`), with keywords
  ("wifi", "vpn", "printer", "firewall", "users", "disk", "backup",
  "update", "look"), and the desktop's own settings app as an app result.
- **Toggles and sliders:** Wi-Fi and Bluetooth through NetworkManager and
  BlueZ over D-Bus as the user (what Sengu System's Network and Bluetooth
  pages do), Do not disturb through `sengu-notify-key dnd` and a status
  read where the desktop has one, dark style through the portal setting
  Sengu already follows (`color-scheme`; on COSMIC the theme `Mode`), volume
  through `wpctl` (or PipeWire's D-Bus where simpler), brightness through
  logind `SetBrightness` (as `sengu-media-key`). A control the session
  cannot drive is not shown (no Bluetooth adapter: no tile).
- **Search:** case- and accent-insensitive; prefix of a word beats a
  substring; name beats keyword beats detail; recent use breaks ties
  (`$XDG_STATE_HOME/sengu/launcher-recent`, the last 50 launches, local
  only). Matches drawn in amber, as in the mock-up.

### The window: a transparent Gio surface (user's choice, 2026-12-04)

Gio v0.10.3 gives a normal window no transparent background (only an
embedded Gio clears to transparent black: `app/window.go`), so the floating
panel cannot be drawn as the mock-up shows on stock Gio. Options weighed:
(1) patch Gio for a transparent window on Wayland, (2) a plain rectangular
window, (3) another toolkit (GTK with layer-shell, or Rust). **The user
picked 1.**

- A Sengu patch to Gio's Wayland backend asks for an alpha-capable EGL
  config and surface, clears to transparent, and sets the surface's opaque
  and **input region** to the panel's rectangle, so clicks on the clear area
  reach the desktop below (then the click counts as focus loss and closes the
  launcher). It is carried like the COSMIC patches: a `patches/gio/` file
  applied in the Go build stages of the launcher only (a `replace` to a
  patched copy, or a vendored module), with a README line, and re-checked on
  every Gio bump. Sengu System, Welcome and the installer keep stock Gio.
- The window is a fixed size (the panel's widest and tallest state plus the
  shadow's margin); the panel inside grows and shrinks with its content, so
  the window manager never resizes it while typing.
- On sway, niri and COSMIC (compositing) the panel is rounded, shadowed and
  translucent as in the mock-up. **On i3** (no compositor, X11) the window is
  the panel itself: square corners, a 1 px border, opaque, the same layout.
- No dimmed backdrop in the first version: it needs a full-screen transparent
  window and complicates input and focus. A later step, if wanted.
- If the patch proves unworkable on one compositor, that compositor gets the
  i3 look, and the PR says so.

### Look

- `pkg/guikit` widgets and palette; on COSMIC the running theme
  (`guikit.CosmicPalette`), elsewhere `guikit.SenguPalette` day or night
  from the portal, as Sengu System.
- Panel: rounded 18 px, translucent surface over a soft shadow, drawn by
  the launcher inside its transparent window (no compositor blur is
  assumed; i3 gets the square variant above), the Sengu mark at the left of the
  search field, Urbanist for the field, Inter for rows.
- Opening motion: a 150-200 ms scale-and-fade, off when the user's effects
  are off (`io.kairos.Sengu.Effects` `enabled` on COSMIC) or reduced motion
  is asked.
- The panel's height follows its content; the empty state and the results
  state keep the same width so nothing jumps when typing starts.

### Power actions (decided in review)

Power off, Restart and Log out ask once, the same way on every desktop: the
row turns into "Press ↵ again to power off" (Esc or moving away cancels),
then the launcher runs it. Lock and Suspend run at once. The Power pill in
the empty state does not run anything: it fills the field with "power" so
the five power results show. The launcher then calls the action directly,
not a desktop's power menu: `loginctl lock-session` (through
`sengu-not-live`), `systemctl suspend|reboot|poweroff` (logind and polkit
decide, as `sengu-power-menu` does today), and log out per desktop
(`swaymsg exit`, `i3-msg exit`, `niri msg action quit --skip-confirmation`,
`cosmic-osd log-out` replaced by the COSMIC session's own logout call); these
go into `sengu-menu Power <choice>` so the dispatch stays in the shell.

### Keys

Esc closes (clears the field first if it has text), ↑↓ and Ctrl+N/P move,
↵ runs the primary action, Tab opens the secondary actions of the selected
row (or of a focused toggle), Space flips a focused toggle, ←→ on a focused
slider change it by 5%. Super+Esc again closes. Typing goes to the field
from any focus.

## Constraints

- Every variant gets it in the same change, or the PR says which and why
  (CLAUDE.md). The agent image does not: Dockerfile.agent removes the
  binary, its autostart lines and the bus name, and keeps its menu.
- Not on the server (no desktop).
- On the live desktop it runs, with "Install Sengu" as the first recent item
  and the first result, no Lock, and the install-only Sengu System pages
  not offered.
- Translations: every string through `pkg/i18n` (a new domain
  `sengu-launcher`), Italian and Spanish in the same change.
- The user guide: `site/guide/help.md` (and the pages that name "the Sengu
  menu") updated in the same change; the shortcut sheets keep "Super+Esc:
  Sengu menu" or the new name.
- Tests follow the repo's pattern: Go unit tests for the index, ranking and
  each provider against fakes (a private `dbus-daemon` for NetworkManager,
  BlueZ and the bus name), screenshot goldens `cmd/sengu-launcher/testdata/`
  for the empty state, a typed state, a toggle result and the live state,
  `test/system/check-system-menu.sh` and the other `sengu-menu` checks kept
  green (the shell stays), and an `IMAGE` check (binary, autostart wiring,
  window rules, NEEDED libraries) in desktop-images.yml and release.yml.

## Open questions for the builder (decide and record in the PR)

- COSMIC placement and focus of an undecorated Gio window. If cosmic-comp
  does not centre or focus it, options in order: a window rule in
  cosmic-comp's config if one exists at epoch-1.11.0; a small cosmic-comp
  patch next to 0001-0007; positioning by `cosmic-randr` output size as
  `guikit.FitWindowSize` already does.
- Resident memory budget (target under 40 MB RSS hidden); if Gio's idle
  window costs more, hide by destroying the window and keep only the index.
- Whether the empty state's recent list is apps only or apps and actions.

## Settled in review (builder's calls, recorded)

- Gio cannot hide a window; "resident" means the process and its index stay,
  and the window is closed and made again on each Show. Measure against the
  100 ms target; if it misses, record the number and the fix.
- The Flathub result opens a new Sengu System target, `sengu system apps
  details APP_ID` (a small addition to its page argument and the
  `io.kairos.SenguSystem1` hand-off).
- The update recent item comes from `io.kairos.SenguUpdate1`'s `Status`
  (staged, or a newer release), as the tray reads it.
- Dark style toggles through `SetColorScheme` (`cmd/sengu-welcome/appearance.go`),
  moved to `pkg/` if both programs need it.
- Do not disturb shows its state where the desktop reports it (mako, dunst,
  Noctalia); on COSMIC, which has no command interface, the tile is a
  one-shot toggle with no "On/Off" detail line.

## Left to the builder

- Exact sizes, spacing, icon tiles and motion curves, tuned by eye against
  the mock-up.
- The keyword lists for settings results.
- Which four toggles show on a desktop that lacks one (e.g. no Bluetooth
  adapter: the grid reflows to the ones that exist).
