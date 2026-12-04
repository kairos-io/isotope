# Sengu Launcher Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Replace the fuzzel/dmenu list on Super+Esc with `sengu-launcher`, a Spotlight-style panel with built-in controls (Wi-Fi, Bluetooth, Do not disturb, dark style, volume, brightness, quick actions), the same on all four desktops.

**Architecture:** A pure-Go core in `pkg/launcher` (results, desktop-entry index, ranking, recent store, providers, controls, icon lookup) that tests run without cgo. A Gio front end in `cmd/sengu-launcher` (resident, owns `io.kairos.SenguLauncher1`). Every action still runs through `sengu-menu ENTRY [CHOICE]`, so per-desktop dispatch stays in the shell. The floating look comes from a Sengu patch to Gio's Wayland backend, compiled only into the launcher's Wayland build behind the `sengugio` build tag.

**Tech Stack:** Go 1.25, Gio v0.10.3 (cgo), godbus/dbus v5, POSIX sh, Docker multi-stage build, `pkg/guikit`, `pkg/i18n`, `pkg/flatpak`.

**Spec:** `docs/superpowers/specs/2026-12-04-sengu-launcher-design.md`

## Global Constraints

- Same window, keys and results on sway, i3, niri and COSMIC (CLAUDE.md "Every desktop variant has the same feature set"); the agent image removes it; not on the server.
- No `sengu-menu` caller changes: COSMIC's shortcut sed (Dockerfile ~7320), sway/i3/niri `Mod+Escape` lines and `applets/sengu-mark` keep spawning `sengu-menu` with no argument.
- `sengu-menu ENTRY` stays a command (Sengu Welcome runs `sengu-menu Help`); all existing `sengu-menu` tests stay green (`test/system/check-system-menu.sh`, `test/emoji/`, `test/clipboard/`, `test/live/`, `test/accessibility/check-screen-reader.sh`, `test/extensions/check-extensions-menu.sh`, `test/apps/`, `test/look/`).
- App ID and X11 class: `sengu-launcher`. Bus name, path, interface: `io.kairos.SenguLauncher1`, `/io/kairos/SenguLauncher1`, `io.kairos.SenguLauncher1` with `Show()`, `Toggle()`, `Hide()`.
- Open within 100 ms of the key; first keystroke never lost; hidden means idle (no timers, no redraws, one inotify watch per app folder).
- Resident RSS target under 40 MB hidden.
- No privileged code, no password prompts in the launcher. Wi-Fi/Bluetooth detail opens `sengu system network` / `sengu system bluetooth`.
- Power off, Restart, Log out confirm with "Press ↵ again to power off" (resp. restart, log out); Lock and Suspend run at once. Power pill fills the field with `power`.
- Recent store: `$XDG_STATE_HOME/sengu/launcher-recent`, last 50 launches, local only.
- Flathub results: at most 3, only when no installed app matches well; open `sengu system apps details APP_ID`.
- Look: `guikit.CosmicPalette` on COSMIC, else `guikit.SenguPalette` from the portal's `color-scheme`; panel radius 18 px; Urbanist for the field, Inter for rows; open motion 150-200 ms scale-and-fade, off when `io.kairos.Sengu.Effects` `enabled` is false or reduced motion.
- Wayland (sway, niri, COSMIC): transparent window, panel drawn rounded with shadow; input region = panel rect. i3 (X11): square, 1 px border, opaque. No dimmed backdrop.
- Every user-visible string through `pkg/i18n` in new domain `sengu-launcher`, `it` and `es` complete.
- Live desktop: "Install Sengu" first recent item and first result; no Lock; install-only Sengu System pages not offered.

## Review Focus

1. **Two Super+Esc presses in quick succession** (or the mark clicked while open) must toggle, never open two windows: covered by Task 2 (`TestToggleTwiceHides`) and Task 9 (bus `Toggle` test).
2. **A `.desktop` file with odd Exec** (`%U`, quoted args, `env FOO=1 app`, `%%`) must launch the right argv, never through a shell: Task 3 `TestExecFieldCodes`.
3. **Launcher binary missing or crashing at login** must leave Super+Esc working through today's `sengu-pick` list: Task 2 `fallback` cases.
4. **No Bluetooth adapter / no NetworkManager / no backlight** must hide that control, never show a dead tile: Task 6 `TestControlsHideMissing`.
5. **Typing before the window has focus** (fast typist right after Super+Esc) must land in the field: Task 9 `TestFirstKeyNotLost` (the window queues key events from creation and the field is focused on the first frame).

---

### Task 1: `sengu launcher` subcommand

**Files:**
- Create: `cmd/sengu/launcher.go`, `cmd/sengu/launcher_test.go`
- Modify: `cmd/sengu/main.go` (dispatch `case "launcher"` next to `case "system"`, usage line)

**Interfaces:**
- Produces: `sengu launcher [toggle|show|hide]` (no arg = `toggle`). Exit 0 when a running launcher answered; otherwise for `toggle`/`show` execs `sengu-launcher` (exit 127 with "sengu-launcher is not installed" on stderr when missing); `hide` with no launcher exits 0. Exit 3 when there is no session bus or graphical session (`WAYLAND_DISPLAY` and `DISPLAY` both empty): callers fall back.
- Produces: `func callLauncher(conn *dbus.Conn, method string) error` (method one of `Toggle`, `Show`, `Hide`; `dbus.FlagNoAutoStart`).

- [ ] **Step 1: Write the failing tests** in `cmd/sengu/launcher_test.go`, using the private `dbus-daemon` helper pattern of `cmd/sengu-system/avahi_test.go` (skip without `dbus-daemon`):
  - `TestLauncherToggleCallsRunning`: a fake object owning `io.kairos.SenguLauncher1` records calls; `cmdLauncher([]string{"toggle"}, ...)` returns 0 and the fake saw `Toggle`.
  - `TestLauncherExecsWhenNotRunning`: no owner; a fake `sengu-launcher` script on a temp `PATH` writes its argv to a file; exit 0, file contains no args.
  - `TestLauncherMissingBinary`: no owner, empty `PATH`; exit 127, stderr contains `sengu-launcher is not installed`.
  - `TestLauncherNoGraphicalSession`: `WAYLAND_DISPLAY=""`, `DISPLAY=""`; exit 3.
  - `TestLauncherBadArg`: `[]string{"nope"}`; exit 2 (`exitUsage`).
- [ ] **Step 2: Run** `go test ./cmd/sengu/ -run TestLauncher -v`. Expected: FAIL, `cmdLauncher` undefined. (Pure Go: runs on this box.)
- [ ] **Step 3: Implement** `func cmdLauncher(args []string, stderr io.Writer) int` in `cmd/sengu/launcher.go` and the dispatch line; exec with `syscall.Exec` after `exec.LookPath("sengu-launcher")`, as `cmdSystem` does for `sengu-system`.
- [ ] **Step 4: Run** `go test ./cmd/sengu/ -run TestLauncher -v` and `go vet ./cmd/sengu/`. Expected: PASS.
- [ ] **Step 5: Commit** `git commit -s -m "Add sengu launcher to show and hide the launcher"` (DCO sign-off and the `Co-Authored-By` trailer on every commit of this plan).

### Task 2: `sengu-menu`: launcher first, `--list`, sub-choices, Power dispatch

**Files:**
- Modify: `rootfs/common/usr/bin/sengu-menu`
- Create: `test/launcher/check-menu-launcher.sh` (alpine container, same harness as `test/system/check-system-menu.sh`: fakes on `PATH`, `/etc/sengu/session` per desktop)
- Modify: `.github/workflows/ci.yml` (run it next to `check-system-menu.sh`)

**Interfaces:**
- Produces: `sengu-menu` (no arg): if `SENGU_MENU_LIST` is unset and `sengu launcher toggle` exits 0, exit 0; on any other exit, today's `sengu-pick` list. (`SENGU_MENU_LIST=1 sengu-menu` forces the list, for tests and debugging.)
- Produces: `sengu-menu --list`: prints the session's entries, one per line, `Label<TAB>glyph`, exactly the `entries` the script builds today (same conditions), then exits 0. Task 5 parses this.
- Produces: `sengu-menu ENTRY CHOICE` skips the sub-list. Choices: `Capture whole|area`; `Power lock|logout|suspend|restart|poweroff`; `Update check|install|rollback`; `Backup now|status`.
- Produces: `Power CHOICE` per desktop, no confirm dialog (the launcher confirmed): `lock` → `sengu-not-live loginctl lock-session`; `suspend|restart|poweroff` → `systemctl suspend|reboot|poweroff`; `logout` → Sway `swaymsg exit`, i3 `i3-msg exit`, niri `niri msg action quit --skip-confirmation`, COSMIC `loginctl terminate-session "$XDG_SESSION_ID"`. `Power` with no choice keeps today's behaviour (Noctalia panel, COSMIC list, `sengu-power-menu`). On live, `Power lock` exits 0 and does nothing.

- [ ] **Step 1: Write the failing checks** in `test/launcher/check-menu-launcher.sh` (fakes `sengu`, `sengu-pick`, `swaymsg`, `i3-msg`, `niri`, `loginctl`, `systemctl`, `sengu-not-live`, `grim`, `cosmic-screenshot`, each recording argv to `$T/ran`):
  - `launcher answers`: fake `sengu` exits 0 for `launcher toggle`; `sengu-menu` → `$T/ran` = `sengu launcher toggle`, `sengu-pick` never ran.
  - `fallback`: fake `sengu` exits 127 (and, second case, 3) for `launcher toggle`; `sengu-pick` received the entry list.
  - `TestToggleTwiceHides` (shell level): two `sengu-menu` calls → two `sengu launcher toggle` calls, no list.
  - `--list`: on Sway with `sengu-system`, `sengu-clipboard`, `restic` faked present, output lines equal today's entries (`Apps`, `Install apps`, `Wi-Fi`, `Bluetooth`, `Audio`, `Capture`, `Emoji`, `Night light`, `Clipboard`, `System`, `Update`, `Extensions`, `Backup`, `Welcome`?, `Help`, `Power`) with the glyph after a tab; on COSMIC no `Night light`; with the live marker `Install Sengu` first.
  - `Capture area` on Sway runs `slurp` then `grim`; on COSMIC `cosmic-screenshot`; no `sengu-pick`.
  - `Power logout` per desktop records the command above; `Power poweroff` → `systemctl poweroff`; `Power lock` on live records nothing.
  - `Power` with no choice on Sway still execs `sengu-power-menu`.
- [ ] **Step 2: Run** `sh test/launcher/check-menu-launcher.sh`. Expected: FAIL on every new case.
- [ ] **Step 3: Implement** in `sengu-menu`: factor the entry building into `build_entries`, add `--list`, the launcher-first block before the `pick Sengu` call, `$2` handling in `capture`, `power`, `update`, `backup`. Keep POSIX sh and shellcheck clean.
- [ ] **Step 4: Run** `sh test/launcher/check-menu-launcher.sh`, `sh test/system/check-system-menu.sh`, `sh test/emoji/check-emoji.sh`, `sh test/live/check-live.sh --repo`, `sh test/accessibility/check-screen-reader.sh --repo`, `sh test/extensions/check-extensions-menu.sh`, `shellcheck rootfs/common/usr/bin/sengu-menu`. Expected: all `ok`, no `FAIL`. The existing checks call `sengu-menu ENTRY`, which no longer reaches the launcher block; any check that calls bare `sengu-menu` sets `SENGU_MENU_LIST=1`.
- [ ] **Step 5: Commit** `Show the launcher from sengu-menu, with sub-choices for it`.

### Task 3: `pkg/launcher`: result model and desktop-entry index

**Files:**
- Create: `pkg/launcher/result.go`, `pkg/launcher/desktop.go`, `pkg/launcher/desktop_test.go`, `pkg/launcher/testdata/apps/*.desktop`
- Modify: `.github/workflows/ci.yml` (add `./pkg/launcher/...` to the `sengu tests` `go test` line, which runs without cgo)

**Interfaces:**
- Produces:
  ```go
  type Kind int
  const (KindApp Kind = iota; KindAction; KindSetting; KindToggle; KindFlathub)
  type Command struct { Argv []string; Dir string } // exec'd detached, never via a shell
  type Result struct {
      ID       string   // "app:firefox.desktop", "action:Power/restart", "setting:network", "toggle:wifi", "flathub:org.gimp.GIMP"
      Kind     Kind
      Title    string
      Detail   string
      Icon     string   // icon name or absolute path
      Keywords []string
      Run      Command
      Confirm  string   // non-empty: the "Press ↵ again to …" text
      Secondary []Result
  }
  func LoadApps(dataDirs []string, desktop string) ([]Result, error) // desktop: XDG_CURRENT_DESKTOP value
  func ExecArgv(exec string) ([]string, error)
  func AppDirs(getenv func(string) string) []string // $XDG_DATA_HOME/applications, each $XDG_DATA_DIRS/applications, incl. flatpak exports
  ```
- Rules: user dirs shadow system dirs by desktop-file ID; skip `NoDisplay=true`, `Hidden=true`, `Type`≠`Application`, `OnlyShowIn`/`NotShowIn` against `desktop` (colon-separated), `TryExec` not on `PATH`; `Name` with the `LANG` locale key when present; `Keywords` and `GenericName` into `Keywords`; desktop actions (`[Desktop Action x]`) into `Secondary`.

- [ ] **Step 1: Write the failing tests:** `TestLoadAppsFilters` (fixtures: a NoDisplay, a Hidden, `OnlyShowIn=GNOME;` with desktop `sway`, a missing TryExec, a user file shadowing a system file: only the expected IDs remain, user's title wins); `TestLoadAppsLocale` (`LANG=it_IT.UTF-8` picks `Name[it]`); `TestExecFieldCodes` (table: `firefox %u` → `[firefox]`; `"/opt/My App/app" --x %F` → `[/opt/My App/app --x]`; `env FOO=1 app %f` → `[env FOO=1 app]`; `app 100%%` → `[app 100%]`; unterminated quote → error); `TestDesktopActions` (Firefox-style `new-private-window` → one `Secondary` with its own argv).
- [ ] **Step 2: Run** `go test ./pkg/launcher/ -v`. Expected: FAIL, package missing.
- [ ] **Step 3: Implement** in the two files (Desktop Entry spec quoting rules for `ExecArgv`).
- [ ] **Step 4: Run** `go test ./pkg/launcher/ -v && go vet ./pkg/launcher/`. Expected: PASS.
- [ ] **Step 5: Commit** `Index desktop entries for the launcher`.

### Task 4: Ranking and the recent store

**Files:**
- Create: `pkg/launcher/rank.go`, `pkg/launcher/recent.go`, `pkg/launcher/rank_test.go`, `pkg/launcher/recent_test.go`

**Interfaces:**
- Produces:
  ```go
  type Recent struct { path string; ids []string } // newest first, at most 50
  func OpenRecent(stateHome string) *Recent   // $XDG_STATE_HOME/sengu/launcher-recent, one ID per line
  func (r *Recent) Add(id string) error        // move to front, cap 50, write by rename, dir 0700 file 0600
  func (r *Recent) Rank(id string) int         // index, or -1
  func Search(q string, all []Result, r *Recent) []Section
  type Section struct { Name string; Results []Result } // "Best match", "Actions", "Settings", "Apps"
  func Match(q, s string) (score int, spans [][2]int)   // spans for amber highlighting
  ```
- Scoring: fold case and accents (`golang.org/x/text` is not a dependency: use `unicode` + a small fold table for Latin-1/Latin Extended-A); word-prefix > substring; field weight Title 3, Keywords 2, Detail 1; ties by `Recent.Rank`, then title. Best match = the single top result; the rest grouped by Kind (Toggle and Action under "Actions", Setting under "Settings", App then Flathub under "Apps"). Empty `q` returns nil (the empty state is Task 9's).

- [ ] **Step 1: Write the failing tests:** `TestMatchWordPrefixBeatsSubstring` ("fire" scores Firefox above "Campfire"); `TestMatchAccents` ("cafe" matches "Café", span covers 4 runes); `TestSearchSections` ("blu" over a fixture set yields Best match Bluetooth toggle, Actions with "Send a file over Bluetooth…", Apps with "Blue Recorder"); `TestRecentBreaksTies`; `TestRecentCapAndOrder` (51 adds keep 50, re-add moves to front, file mode 0600); `TestRecentMissingFile` (no file = empty, no error).
- [ ] **Step 2: Run** `go test ./pkg/launcher/ -run 'Match|Search|Recent' -v`. Expected: FAIL.
- [ ] **Step 3: Implement.**
- [ ] **Step 4: Run** the same. Expected: PASS.
- [ ] **Step 5: Commit** `Rank launcher results and keep recent launches`.

### Task 5: Providers: actions, settings, Flathub, update

**Files:**
- Create: `pkg/launcher/actions.go`, `pkg/launcher/settings.go`, `pkg/launcher/flathub.go`, `pkg/launcher/update.go`, tests for each
- Modify: `cmd/sengu-system/args.go`, `cmd/sengu-system/args_test.go`, `cmd/sengu-system/main.go` (new target `apps details APP_ID`; the bus `ShowPage` string `"apps details ID"` calls `p.openDetail(ID)`)

**Interfaces:**
- Consumes: `sengu-menu --list` output (Task 2), `Result` (Task 3).
- Produces:
  ```go
  func Actions(list []byte, live bool) []Result // parses --list; splits Capture, Power, Update, Backup into choice results
  func Settings(live bool) []Result             // Sengu System pages with keywords; live drops apps, updates, desktop, extensions, backup, security, users, compatibility
  func Flathub(cat *flatpak.Catalog, q string, installed map[string]bool) []Result // ≤3, not installed
  func UpdateItem(st map[string]dbus.Variant) (Result, bool) // from io.kairos.SenguUpdate1 Status: staged or newer release
  ```
- Action results and their `Run.Argv` (titles exact, translated in Task 11): "Take a screenshot" `sengu-menu Capture whole`; "Screenshot of an area or window" `sengu-menu Capture area`; "Lock" `Power lock` (dropped on live); "Log out", "Suspend", "Restart", "Power off" with `Confirm` "Press ↵ again to log out" / – / "Press ↵ again to restart" / "Press ↵ again to power off"; "Check for updates" `sengu-menu Update`; "Install Sengu" `sengu-menu "Install Sengu"`; "Emoji", "Clipboard history" (`Clipboard`), "Keyboard shortcuts" (`Help`), "Welcome", "Install apps", "Extensions", "Backup", "Recovery key", "Night light", "Screen reader": each `sengu-menu <Entry>`, present only when `--list` printed the entry. "Apps", "Wi-Fi", "Bluetooth", "Audio", "System" from `--list` are not actions (apps are indexed; the others are controls or settings).
- Settings keywords (builder may extend): network: wifi, wi-fi, vpn, firewall, ethernet, remote; bluetooth: headphones, pair; printers: printer, print; users: user, password, account, fingerprint; disks: disk, usb, mount, share; backup: backup, restore; updates: update, upgrade, firmware, rollback; look: look, theme, dock, effects, dark (COSMIC only); apps: apps, flathub, install; security: encryption, recovery key; extensions: extension, sysext; compatibility: glibc, appimage; about: about, version. `Run` = `sengu system PAGE`.

- [ ] **Step 1: Write the failing tests:** `TestActionsFromList` (Sway list → expected titles; Power has 5 children, Restart/Power off/Log out carry their `Confirm`, Lock/Suspend none); `TestActionsLive` (live list: "Install Sengu" first, no "Lock"); `TestSettingsLive` (live drops the 8 pages); `TestFlathubOnlyNotInstalled` (catalog fixture from `pkg/flatpak/testdata`, cap 3, installed IDs excluded, `Run` = `sengu system apps details ID`); `TestUpdateItem` (staged `v1.1` → "Sengu 1.1 is ready to install"; nothing → false). In `cmd/sengu-system`: `TestParseTargetAppsDetails` (`apps details org.gimp.GIMP` ok; `apps details` and `apps details a b` not ok).
- [ ] **Step 2: Run** `go test ./pkg/launcher/ -v` (and the args test in CI: `cmd/sengu-system` needs cgo). Expected: FAIL.
- [ ] **Step 3: Implement.** `ParseTarget` returns the ID as the tab string `details:ID`; `ShowTab` on `PageApps` with that prefix calls `openDetail`.
- [ ] **Step 4: Run** the same. Expected: PASS.
- [ ] **Step 5: Commit** `Add the launcher's actions, settings, Flathub and update results` and `Open one app's details in Sengu System`.

### Task 6: Controls

**Files:**
- Create: `pkg/launcher/controls.go`, `pkg/launcher/controls_test.go`
- Create: `pkg/appearance/appearance.go` (moved `SetColorScheme`, `ReadColorScheme`, `Runner`, `Desktop` from `cmd/sengu-welcome/appearance.go`, `runner.go`, `session.go`); modify `cmd/sengu-welcome` to call it (behaviour unchanged, its tests stay green)

**Interfaces:**
- Produces:
  ```go
  type Control struct { ID, Title, Detail string; On bool; Level float64 /* sliders 0..1 */; Slider bool }
  type Controls interface {
      List() []Control                       // only what the session can drive
      Toggle(id string) error                // "wifi", "bluetooth", "dnd", "dark"
      SetLevel(id string, v float64) error   // "volume", "brightness"
      Detail(id string) Command              // wifi → sengu system network, bluetooth → sengu system bluetooth
  }
  func NewControls(sys, session *dbus.Conn, r appearance.Runner, desktop string, home string) Controls
  ```
- Backends: Wi-Fi: NetworkManager `WirelessEnabled` / `WirelessHardwareEnabled`, detail = active Wi-Fi connection's `Id`; hidden without NM or without a Wi-Fi device. Bluetooth: first BlueZ `org.bluez.Adapter1` `Powered`, detail = first connected `Device1` `Alias`; hidden without an adapter. DND: `sengu-notify-key dnd`; state from `makoctl mode` (contains `do-not-disturb`), `dunstctl is-paused`, `noctalia msg dnd-status` where present; COSMIC: state unknown, `Detail` empty, `On` false. Dark: `appearance.ReadColorScheme`/`SetColorScheme`. Volume: `wpctl get-volume @DEFAULT_AUDIO_SINK@` / `set-volume … N%` (hidden without `wpctl`). Brightness: first `/sys/class/backlight/*` (`brightness`/`max_brightness`), write through logind `org.freedesktop.login1.Session.SetBrightness("backlight", name, value)` on the session object, as `sengu-media-key`; hidden without a backlight.

- [ ] **Step 1: Write the failing tests** (private system and session `dbus-daemon`s with fake NM, BlueZ and logind objects; fake `wpctl`, `makoctl`, `sengu-notify-key` on `PATH`; temp sysfs root via an unexported `sysRoot` field):
  - `TestControlsList` (all present → wifi On "Home-5G", bluetooth On "WH-1000XM5", dnd Off, dark On, volume 0.62, brightness 0.80).
  - `TestControlsHideMissing` (no BlueZ adapter, no NM, no backlight, no `wpctl` → only dnd and dark).
  - `TestToggleWifi` sets `WirelessEnabled` false; `TestToggleBluetooth` sets `Powered`; `TestToggleDnd` runs `sengu-notify-key dnd`; `TestSetVolume` runs `wpctl set-volume @DEFAULT_AUDIO_SINK@ 40%`; `TestSetBrightness` calls `SetBrightness` with `max*0.5` rounded.
  - `TestDetailCommands` (wifi → `[sengu system network]`).
- [ ] **Step 2: Run** `go test ./pkg/launcher/ ./pkg/appearance/ -v`. Expected: FAIL.
- [ ] **Step 3: Implement**; move the appearance code with `git mv`-style history (copy, then delete from `cmd/sengu-welcome`).
- [ ] **Step 4: Run** `go test ./pkg/launcher/ ./pkg/appearance/ -v`; CI runs `cmd/sengu-welcome` tests. Expected: PASS.
- [ ] **Step 5: Commit** `Drive Wi-Fi, Bluetooth, sound, brightness, focus and dark style from the launcher`.

### Task 7: Icon lookup and SVG rendering

**Files:**
- Create: `pkg/launcher/icons.go`, `pkg/launcher/icons_test.go`, `pkg/launcher/testdata/icons/…`
- Modify: `go.mod`, `go.sum` (add `github.com/srwiki/oksvg` and `github.com/srwiki/rasterx`, pure Go, BSD-3; record the licences in the PR)

**Interfaces:**
- Produces:
  ```go
  type Icons struct { themes []string; dirs []string; cache string }
  func NewIcons(getenv func(string) string) *Icons // themes: gsettings icon-theme or "Conflux", then "hicolor"; cache: $XDG_CACHE_HOME/sengu/launcher-icons
  func (i *Icons) Load(name string, px int) image.Image // absolute path or theme name; nil when none
  ```
- Lookup: Icon Theme spec order (theme, `Inherits`, hicolor, `/usr/share/pixmaps`), sizes nearest ≥ `px`, `scalable` SVG rendered with oksvg at `px`, cached as PNG keyed by path+mtime+px. A render error or a missing icon returns nil; Task 9 draws a letter tile then.

- [ ] **Step 1: Write the failing tests:** `TestIconsThemeOrder` (fixture theme inheriting hicolor: theme PNG wins, else hicolor), `TestIconsSVG` (fixture SVG → 64×64 image with a non-transparent centre pixel), `TestIconsCache` (second load reads the cached PNG; touching the SVG invalidates), `TestIconsMissing` (nil).
- [ ] **Step 2: Run** `go test ./pkg/launcher/ -run Icons -v`. Expected: FAIL.
- [ ] **Step 3: Implement.**
- [ ] **Step 4: Run** the same. Expected: PASS.
- [ ] **Step 5: Commit** `Load app icons for the launcher, SVG included`.

### Task 8: Gio transparency patch and the build-tag seam

**Files:**
- Create: `patches/gio/0001-sengu-transparent-window.patch`, `patches/gio/README.md`
- Create: `cmd/sengu-launcher/surface_sengugio.go` (`//go:build sengugio`), `cmd/sengu-launcher/surface_stock.go` (`//go:build !sengugio`)

**Decision (patch application):** applied in the launcher's Docker build stage only: copy `$(go env GOMODCACHE)/gioui.org@v0.10.3` to `/gio`, `patch -d /gio -p1 < patches/gio/0001-…`, `go mod edit -replace gioui.org=/gio` inside the stage, build with `-tags sengugio,nox11,novulkan`. Why: the repo's `go.mod` stays stock, so Sengu System, Welcome, the installer and every CI job keep upstream Gio; no vendored module copy in the tree; the seam file keeps the launcher compiling (and its tests and goldens running in CI) against stock Gio. The X11 build never takes the tag.

**Interfaces:**
- The patch adds to package `app`: `func Transparent() Option` (sets `Config.Transparent bool`) and `func (w *Window) SetInputRegion(r image.Rectangle)`. Effects: `egl.createContext` always requests `_EGL_ALPHA_SIZE 8` when the window is transparent (today only with sRGB on Linux, `internal/egl/egl.go:178-183`); `Window.frame` clears to `color.NRGBA{}` instead of opaque white when `Transparent` (`app/window.go:210-216`); `os_wayland.go` `updateOpaqueRegion` sets an empty opaque region when transparent (`:1922-1927`), and `SetInputRegion` makes a `wl_region` with that rectangle (scaled by `w.scale`) and calls `wl_surface_set_input_region` before the next commit. Non-Wayland drivers: `SetInputRegion` is a no-op, `Transparent` ignored.
- Seam: `func surfaceOptions() []app.Option` and `func setInputRegion(w *app.Window, r image.Rectangle)`; `transparent const bool` true only in the `sengugio` file.

- [ ] **Step 1: Write the patch** against a pristine copy (`cp -r $(go env GOMODCACHE)/gioui.org@v0.10.3 /tmp/gio-a /tmp/gio-b`, edit b, `diff -ruN`), with a header naming the upstream version, what it changes and why (the repo's patch-header rule).
- [ ] **Step 2: Verify** it applies and builds in a throwaway container: `docker run --rm -v $PWD:/src -w /src golang:1.25 sh -c 'apt-get update -qq && apt-get install -y -qq libwayland-dev libxkbcommon-dev libegl-dev libgles-dev >/dev/null && cp -r $(go env GOMODCACHE 2>/dev/null || echo /go/pkg/mod)/gioui.org@v0.10.3 /gio 2>/dev/null || (go mod download gioui.org && cp -r /go/pkg/mod/gioui.org@v0.10.3 /gio); chmod -R u+w /gio && patch -d /gio -p1 < patches/gio/0001-sengu-transparent-window.patch && go mod edit -replace gioui.org=/gio && go vet -tags sengugio,nox11,novulkan ./cmd/sengu-launcher/'`. Expected: exit 0. (Run after Task 9 exists; until then vet a one-file main that calls both new APIs.)
- [ ] **Step 3: Write `patches/gio/README.md`**: one line per patch, the Gio version, "re-check on every Gio bump; Renovate PRs for gioui.org must rebuild the launcher stage".
- [ ] **Step 4: Commit** `Patch Gio for a transparent launcher window on Wayland`.

### Task 9: `cmd/sengu-launcher`: the window

**Files:**
- Create: `cmd/sengu-launcher/main.go`, `ui.go`, `empty.go` (empty state), `results.go` (typed state), `keys.go`, `bus.go`, `launch.go`, `ui_test.go`, `bus_test.go`, `screenshot_test.go`, `testdata/launcher-*.png`
- Modify: `.github/workflows/ci.yml` (job step "launcher tests" like "system tests": `CGO_ENABLED=1 EGL_PLATFORM=surfaceless SENGU_GUI_REQUIRE_SCREENSHOTS=1`, `gofmt`, `go vet -tags nox11,novulkan`, `go test -race -tags nox11,novulkan ./cmd/sengu-launcher/...`)

**Interfaces:**
- Consumes: Tasks 3-8 (`LoadApps`, `Search`, `Recent`, `Actions`, `Settings`, `Flathub`, `UpdateItem`, `Controls`, `Icons`, `surfaceOptions`, `setInputRegion`).
- Produces: binary `sengu-launcher [--daemon]`. `--daemon`: own `io.kairos.SenguLauncher1` (exit 0 silently if taken), build the index, wait; `Show` creates the window, `Hide` closes it, `Toggle` either. No flag: own the name and `Show` at once (or call `Toggle` on the owner and exit). Exit 2 on unknown args (the Dockerfile smoke test, as `sengu-system --nonsense`).
- Window: `app.ID = "sengu-launcher"`, `app.Decorated(false)`, `app.Title("Sengu")`, fixed `app.Size` = widest/tallest panel state + 32 dp shadow margin each side (builder measures; record values in the code), plus `surfaceOptions()`. After each frame, `setInputRegion(win, panelRect)`. Close on: Esc with empty field, a launch, `app.ConfigEvent` with `Focused` false, `Hide`/`Toggle`.
- Empty state (exact order): field placeholder "Search apps, settings and actions…" with `Super` `Esc` key caps; 2×2 toggles (Wi-Fi, Bluetooth, Do not disturb, Dark style; reflow to what `Controls.List` returns); volume and brightness sliders; pills "Screenshot", "Clipboard", "Emoji", "Lock", "Power" (Lock hidden on live; Power fills the field with `power`); "Recent" with up to 3: the update item first when present, then `Recent` IDs that still resolve; on live "Install Sengu" first. Footer: `↑↓ move`, `↵ open`, `Tab actions`, `Esc close`.
- Typed state: `Search` sections; a toggle row shows a switch; a row with `Confirm` turns into the confirm text on the first ↵ and runs on the second; Esc or moving the selection cancels.
- Keys exactly as the spec's Keys section (Esc clears then closes, ↑↓ and Ctrl+N/P, ↵, Tab, Space on a toggle, ←→ 5% on a slider, typing goes to the field from any focus).
- Launch: `Command.Argv` via `exec.Command`, `SysProcAttr{Setsid: true}`, stdin/out/err to `/dev/null`, no wait; `Recent.Add(result.ID)` after a successful start.
- Look: palette as Sengu System (`followTheme`-style: COSMIC theme or portal scheme); panel radius 18 dp, shadow drawn when `transparent`, else a 1 dp border and no radius; open animation 180 ms scale 0.96→1 and fade, skipped when effects are off (`io.kairos.Sengu.Effects` `enabled` read via `pkg/cosmicconfig` on COSMIC) or `SENGU_REDUCED_MOTION=1`.

- [ ] **Step 1: Write the failing tests** (`ui_test.go`, driving the UI model without a window as `cmd/sengu-system` tests do):
  - `TestEmptyStateLayout` (fake Controls with 4 toggles, 2 sliders; recent with an update → rows in the order above).
  - `TestTypingShowsSections` ("scr" over fakes → Best match "Take a screenshot").
  - `TestConfirmPowerOff` (select "Power off", ↵ → row text "Press ↵ again to power off", nothing ran; ↵ → fake runner got `sengu-menu Power poweroff`; a second case: ↵ then ↓ cancels).
  - `TestEscClearsThenCloses`, `TestPowerPillFillsField`, `TestLiveState` (live: "Install Sengu" first, no Lock pill), `TestToggleRowSpace` (Space flips via fake Controls).
  - `TestFirstKeyNotLost` (a key event delivered before the first frame ends up in the field after it).
  - `bus_test.go`: `TestToggleTwiceHides` (private session bus: `Toggle` → visible; `Toggle` → hidden; second `sengu-launcher` process calls `Toggle` on the owner and exits 0).
  - `screenshot_test.go` (pattern of `cmd/sengu-system/apps_screenshot_test.go`, headless, skip/require env): goldens `launcher-empty.png`, `launcher-typed.png`, `launcher-toggle-result.png`, `launcher-live.png`, `launcher-confirm.png`, `launcher-i3.png` (opaque square variant).
- [ ] **Step 2: Run** in CI or the Task 8 container command with `go test -tags nox11,novulkan ./cmd/sengu-launcher/ -v`. Expected: FAIL.
- [ ] **Step 3: Implement**, then generate goldens with `go test -tags nox11,novulkan -run TestLauncherScreenshots ./cmd/sengu-launcher/ -update` in the container; compare each PNG to `launcher-mix-v3.html` by eye (Read the PNGs).
- [ ] **Step 4: Run** the full package tests in the container. Expected: PASS, goldens stable.
- [ ] **Step 5: Measure** open latency on a booted image later (Task 12); record now: `go test -run TestShowLatency` asserting the model builds the first frame's ops in < 30 ms with 300 fake apps.
- [ ] **Step 6: Commit** `Add sengu-launcher, the Spotlight-style Sengu menu`.

### Task 10: Image wiring

**Files:**
- Modify: `Dockerfile` (new `launcher-build` stage after `system-build`: `FROM welcome-build AS launcher-build`, copy `pkg/launcher`, `pkg/appearance`, `pkg/flatpak`, `patches/gio`, `cmd/sengu-launcher`; `SENGU_GUI_SKIP_SCREENSHOTS=1 go test -tags nox11,novulkan ./cmd/sengu-launcher ./pkg/launcher`; Wayland build with the Task 8 patch steps and `-tags sengugio,nox11,novulkan` → `/out/wayland/sengu-launcher`; X11 build `-tags novulkan` on stock Gio → `/out/x11/sengu-launcher`; `--nonsense` exit-2 smoke tests; `launcher-{sway,cosmic,niri,i3,server}` scratch stages and `FROM launcher-${DESKTOP} AS launcher`; `COPY --from=launcher / /` in `desktop-default` next to `COPY --from=system / /`)
- Modify: `rootfs/sway/etc/sway/config` (`exec sengu-launcher --daemon` next to `exec sengu-welcome --login`; `for_window [app_id="sengu-launcher"] floating enable, border none, sticky enable`), `rootfs/i3/etc/i3/config` (`exec --no-startup-id sengu-launcher --daemon`; `for_window [class="sengu-launcher"] floating enable, border pixel 0, sticky enable`), `rootfs/niri/etc/niri/config.kdl` (`spawn-at-startup "sengu-launcher" "--daemon"`; a `window-rule` matching `^sengu-launcher$` with `open-floating true`, `open-focused true`, `default-floating-position x=0 y=96 relative-to="top"`, `geometry-corner-radius 0`, `clip-to-geometry false`, `shadow { off; }`, `draw-border-with-background false`), `rootfs/cosmic/etc/xdg/autostart/sengu-launcher.desktop` (`Exec=sengu-launcher --daemon`, `X-COSMIC-Autostart` like `sengu-welcome.desktop`)
- Modify: `Dockerfile.agent` (remove `/usr/bin/sengu-launcher`, the sway/i3 lines (`sed -i '/sengu-launcher/d' /etc/i3/config`), the autostart file; `! grep … sengu-launcher` guard, as the sengu-system block at lines 256-259)
- Create: `test/launcher/check-launcher.sh` (`--repo`: the stages, the copy line, four autostart wirings, three window rules, agent removal block, the patch file and README; `IMAGE`: binary present and `ldd` resolves, `--nonsense` exits 2, autostart/config lines present, on the agent image absent)
- Modify: `.github/workflows/ci.yml` (`--repo`), `.github/workflows/desktop-images.yml` and `release.yml` (`IMAGE`, every desktop flavor and the agent)

- [ ] **Step 1: Write the failing checks** in `test/launcher/check-launcher.sh --repo` (each item above as one `check` line).
- [ ] **Step 2: Run** `sh test/launcher/check-launcher.sh --repo`. Expected: FAIL.
- [ ] **Step 3: Implement** the wiring. COSMIC centring/focus: if a booted image (Task 12) shows cosmic-comp does not centre or focus the window, apply the spec's fallbacks in order and record which in the PR.
- [ ] **Step 4: Run** `sh test/launcher/check-launcher.sh --repo` and `python3 tools/stage-key.py` (the COSMIC prebuilt keys must not move: the new stage is reached by no `cosmic-build` input). Expected: PASS, keys unchanged.
- [ ] **Step 5: Commit** `Ship sengu-launcher on every desktop`.

### Task 11: Translations, user guide, CLAUDE.md

**Files:**
- Modify: `tools/i18n/main.go` (domain `{"sengu-launcher", []string{"cmd/sengu-launcher", "pkg/launcher"}}`), create `pkg/i18n/po/sengu-launcher/{sengu-launcher.pot,it.po,es.po}` via the tool
- Modify: `site/guide/desktops.md` ("The Sengu menu" section: the launcher, the controls, search, Tab, the confirm on power actions; the entry table becomes "What you can find"), `site/guide/first-login.md:62` and `site/guide/network.md:22` (Wi-Fi from the launcher's tile), `tools/shortcuts-cosmic.txt` description if wording changes
- Modify: `CLAUDE.md` ("Sengu menu on Super+Escape" row: `sengu-launcher`, the bus name, the fallback, the Gio patch, tests; "Repository layout": `cmd/sengu-launcher`, `pkg/launcher`, `pkg/appearance`, `patches/gio`)

- [ ] **Step 1: Run** `go run ./tools/i18n update`, translate every new `msgstr` in `it.po` (register "tu") and `es.po` (infinitive buttons, "usted"), glossary from `docs/superpowers/specs/2026-11-24-translations-design.md`.
- [ ] **Step 2: Run** `go run ./tools/i18n check` and `go test ./tools/i18n/...`. Expected: PASS, no missing or fuzzy entries.
- [ ] **Step 3: Write** the guide changes in ASD-STE100 style with the UI's exact labels; run `python3 site/build.py --offline --out /tmp/site && python3 site/check.py /tmp/site && python3 -m unittest discover -s site -p 'test_*.py'`. Expected: PASS.
- [ ] **Step 4: Commit** `Translate and document the launcher`.

### Task 12: Booted verification

- [ ] **Step 1:** Build one Wayland image (`make image DESKTOP=sway`) and the COSMIC and i3 images through CI (`desktop-images.yml` on the branch); boot each in QEMU (skill `driving-qemu-vms`), press Super+Esc, take screendumps of the empty and typed states, toggle Wi-Fi off/on, run "Take a screenshot", confirm "Restart" cancel path, check the panel is centred and focused, clicks outside close it, and on i3 the square variant.
- [ ] **Step 2:** Measure open latency (screendump timestamps or `WAYLAND_DEBUG` first `wl_surface.commit` after the key) and resident RSS (`ps -o rss`); record both in the PR. Over budget: record the number and the fix taken.
- [ ] **Step 3:** Run `sh test/launcher/check-launcher.sh IMAGE` for each built image and the agent image. Expected: PASS.
- [ ] **Step 4:** Push to `main` (sengu pushes straight to main) and watch Desktop Images, CI and Pages; fix any red with a follow-up push.

---

## Self-review notes

- **Spec gap, guide page:** the spec names `site/guide/help.md`; the Sengu menu is documented in `site/guide/desktops.md` ("Desktops, the Sengu menu and keys"). Task 11 edits `desktops.md` (and the two pages that mention the menu).
- **Spec gap, SVG icons:** Conflux is SVG and the tree has no SVG renderer (Sengu System decodes PNG only). Resolved with oksvg/rasterx (pure Go) and a PNG cache, Task 7; failure falls back to a letter tile.
- **Spec gap, activation token:** Gio exposes no xdg-activation token request, so launches carry no token and COSMIC's busy pointer and dock bounce (allowlisted to COSMIC's own clients) will not fire from the launcher. Left as a follow-up; noted in the PR.
- **Spec gap, COSMIC log out:** `cosmic-osd log-out` shows its own confirm; the launcher already confirmed, so `Power logout` on COSMIC uses `loginctl terminate-session "$XDG_SESSION_ID"`.
- **Spec gap, no C compiler on the dev box:** cgo packages (`cmd/sengu-launcher`, `cmd/sengu-system`, `cmd/sengu-welcome`) are tested in CI and in the `golang:1.25` container command of Task 8; `pkg/launcher`, `pkg/appearance` and `cmd/sengu` tests run natively.
