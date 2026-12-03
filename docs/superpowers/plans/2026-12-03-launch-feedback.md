# Launch feedback (dock bounce, busy pointer) Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** On COSMIC, a launched app's dock icon bounces and the pointer shows the theme's busy cursor until the app's window appears.

**Architecture:** Two new COSMIC patches on top of Sengu's series: `cosmic-applets/0002` (bounce, in cosmic-app-list next to magnify) and `cosmic-comp/0007` (pending launches keyed by xdg-activation tokens, `Progress` cursor while any is pending). Two new keys in `io.kairos.Sengu.Effects` v1, two rows on Sengu System's Look & feel page.

**Tech Stack:** Rust (cosmic-comp on Smithay, cosmic-app-list on libcosmic/iced), Go + Gio (Sengu System), shell checks.

**Spec:** `docs/superpowers/specs/2026-12-03-launch-feedback-design.md`

## Global Constraints

- Upstream: COSMIC epoch-1.11.0; patches made as commits on top of the existing Sengu series, exported with `git format-patch -1 --no-signature`, header in the style of the existing patches (What / Why / "Made against ... epoch-1.11.0", `Co-Authored-By`, `Signed-off-by: Ettore Di Giacinto <mudler@kairos.io>`).
- Keys (RON, one file each): `launch_bounce` = `true`, `launch_cursor` = `true`.
- Timeout for both: 10 s. Hop period about 650 ms, height about half an icon.
- Launcher allowlist: `com.system76.CosmicAppList`, `com.system76.CosmicAppLibrary`, `com.system76.CosmicLauncher`.
- Busy pointer replaces every cursor (named or client surface) except a compositor grab's shape (`CursorState::current_cursor` set to a non-`Default` shape) and a hidden cursor.
- Neither key depends on `enabled`.
- Strings through `i18n.T` with Italian and Spanish; `go run ./tools/i18n update` then `check`.
- Dev loop: the `cosmic-dev:1.93` image with volumes `cosmic-dev-cargo` (CARGO_HOME `/cargo`) and `cosmic-dev-target-<repo>`; sources rebuilt in `$W=/tmp/claude-1000/-home-mudler--git/721e38ed-e61b-45d0-8168-0e7c48d1617d/scratchpad/work/<repo>` (upstream + Sengu patches as commits). Disk is tight (about 7 GB free): check `df -h /` before each build.

## Review Focus

1. A Flatpak or sandboxed app asks for a token with an allowlisted app_id: it reaches the non-privileged branch and must not add a launch (test: `token_from_sandboxed_client_is_ignored` is not unit-testable; covered by placing the add only inside the privileged branch, checked in review).
2. Pending set non-empty when `launch_cursor` is turned off mid-launch: pointer returns to normal at once (test `config_off_clears` in Task 2).
3. The dock item is removed (unpinned, app quit) while bouncing: no panic, bounce dropped (test `remove_key_drops_bounce` in Task 3).
4. Two launches pending, one window maps: compositor clears both (accepted), dock stops neither unless matched (test `two_bouncing_need_a_match` in Task 3).
5. Busy pointer over a client cursor surface on output scale 2: hotspot and size come from the theme cursor, not the surface (`cursor_geometry` uses the same mapping; test `effective_shape_*` in Task 2).

---

### Task 1: Default keys and the repo check

**Files:**
- Create: `rootfs/cosmic/usr/share/cosmic/io.kairos.Sengu.Effects/v1/launch_bounce`, `.../launch_cursor` (content `true\n`)
- Modify: `test/cosmic/check-effects.sh` (defaults list; image checks: `grep -qa launch_cursor /usr/bin/cosmic-comp`, `grep -qa launch_bounce /usr/bin/cosmic-app-list`)

- [ ] Step 1: Add the two keys to `defaults` in check-effects.sh and the two `in_image` lines; run `test/cosmic/check-effects.sh --repo` → FAIL (files missing).
- [ ] Step 2: Create the two files.
- [ ] Step 3: Run `test/cosmic/check-effects.sh --repo` → `all window effect checks passed`.
- [ ] Step 4: Commit `Ship the launch feedback defaults for COSMIC`.

### Task 2: cosmic-comp 0007, the busy pointer

**Files (in `$W/cosmic-comp`):**
- Modify: `src/config/effects.rs` (field `launch_cursor: bool`, default `true`, loaded with `get(ctx, "launch_cursor", d.launch_cursor)`; extend its tests)
- Create: `src/shell/launches.rs`
- Modify: `src/shell/mod.rs` (`pub mod launches;`, field `pub launches: launches::PendingLaunches` on `Shell`, `animations_going` also true while busy)
- Modify: `src/backend/render/cursor.rs` (`CursorState { busy: bool }`, `effective_named(&self, status) -> Option<CursorIcon>`)
- Modify: `src/shell/seats.rs` (`cursor_geometry` uses the same mapping)
- Modify: `src/wayland/handlers/xdg_activation.rs` (add in `token_created` privileged branch, remove in `request_activation`)
- Modify: `src/wayland/handlers/compositor.rs:405`, `src/xwayland.rs:860` (clear after `map_window`)
- Modify: `src/config/mod.rs` effects reload (clear when `launch_cursor` turns off)

**Interfaces (produces):**
- `pub const LAUNCH_TIMEOUT: Duration = Duration::from_secs(10);`
- `pub const LAUNCHER_APP_IDS: [&str; 3]`; `pub fn is_launcher(app_id: Option<&str>) -> bool`
- `pub struct PendingLaunches<K = String>`: `add(&mut self, key: K, now: Instant)`, `remove(&mut self, key: &K) -> bool`, `clear(&mut self) -> bool` (true if it had any), `expire(&mut self, now: Instant) -> bool` (true if it removed any), `is_busy(&self) -> bool`, `next_deadline(&self) -> Option<Instant>`
- `impl Shell { pub fn sync_launch_cursor(&self) }`: sets `busy = self.launches.is_busy()` in every seat's `CursorState`.
- `CursorState::effective_named(&self, status: &CursorImageStatus) -> Option<CursorIcon>`: `None` = draw as upstream; `Some(Progress)` when busy and no grab shape and not hidden.

- [ ] Step 1: Write tests in `launches.rs`: `add_then_busy`, `remove_ends_it`, `clear_reports_any`, `expire_at_deadline` (busy at now+9.9 s, not at now+10 s), `next_deadline_is_earliest`, `is_launcher_allowlist` (the three ids true; `None`, `"org.mozilla.firefox"` false). In `cursor.rs` tests: `effective_shape_progress_when_busy` (Named(Text) → Progress; Surface → Progress), `effective_shape_grab_wins` (current_cursor = Some(NResize) → None), `effective_shape_hidden_stays` (Hidden → None), `effective_shape_idle` (busy false → None). In `effects.rs`: default `launch_cursor == true`, `false` read back.
- [ ] Step 2: Run in the dev container `cargo test --lib launches cursor effects` → compile FAIL.
- [ ] Step 3: Implement `launches.rs` and `effective_named`; use `effective_named` in `draw_cursor` (named branch takes it before `current_cursor`/status; surface branch is skipped when it is `Some`) and in `cursor_geometry`.
- [ ] Step 4: Wire hooks: in `token_created` privileged branch, `if self.common.config.effects.launch_cursor && is_launcher(data.app_id.as_deref())` then `shell.launches.add(token.to_string(), now)`, `sync_launch_cursor`, and insert a calloop `Timer::from_deadline(deadline)` whose callback runs `expire` + `sync_launch_cursor` (one timer per add is fine). `request_activation`: `remove(&token)` + sync. After both `map_window` calls: `clear()` + sync if it had any. Effects reload: clear if `!launch_cursor`. `animations_going`: `|| self.launches.is_busy()`.
- [ ] Step 5: `cargo test --lib` → PASS; `cargo build --release` is not needed, `cargo check` with the default features → no errors, no new warnings.
- [ ] Step 6: Commit in `$W/cosmic-comp` (`Sengu: a busy pointer while an app starts`), `git format-patch -1 --no-signature` to `patches/cosmic/cosmic-comp/0007-sengu-launch-cursor.patch`; verify the whole series applies with `git am` on a fresh upstream copy. Commit in the repo.

### Task 3: cosmic-applets 0002, the bounce

**Files (in `$W/cosmic-applets/cosmic-app-list/src`):**
- Modify: `magnify.rs` (`EffectsConfig.launch_bounce: bool`, default `true`)
- Create: `bounce.rs`; `lib.rs` (`mod bounce;`)
- Modify: `app.rs` (Exec carries the item id; start/stop; strip; draw; tick subscription)

**Interfaces (produces):**
- `pub const HOP: Duration` (650 ms), `pub const HEIGHT: f32 = 0.5`, `pub const TIMEOUT: Duration` (10 s)
- `pub fn hop(t: f32) -> f32`: `t` in hops; 0 at whole numbers, peak 1.0 at `n + 0.5`, ease-out rise, ease-in fall, never negative.
- `pub struct Bouncer<K: Copy + PartialEq>`: `start(&mut self, key: K, now: Instant, toplevels: usize)` (no restart if already bouncing), `toplevels(&mut self, key: K, count: usize, now: Instant)` (stops `key` when `count` > its count at start), `new_toplevel(&mut self, now: Instant)` (stops the only one when exactly one bounces), `remove(&mut self, key: K)`, `clear(&mut self)`, `tick(&mut self, now: Instant) -> bool` (drops finished and timed-out; true while any), `lift(&self, key: K, now: Instant) -> f32` (0..=1 × HEIGHT), `animating(&self) -> bool`. A stop lets the hop in progress finish.
- `Message::Exec(String, Option<usize>, bool, Option<u32>)`: last field = the clicked `DockItem.id`.
- Magnify param of `DockItem::as_icon` becomes `Option<(f32, f32, f32)>` = (scale, shift, lift in icons); `Magnified` translates the icon away from the anchor edge by `lift × icon size`.
- `AppList::strip_on(&self) -> bool` = `magnifier.enabled() || launch_bounce`; every `self.magnifier.enabled()` guarding the strip (around app.rs:800, 814, 2038, 2210) uses it.

- [ ] Step 1: Tests in `bounce.rs`: `hop_zero_at_ends_and_peak_mid` (hop(0)=0, hop(1)=0, hop(0.5)=1, all samples ≥ 0), `stops_on_match` (start(k,count 0), toplevels(k,1) → finishes hop then `tick` false), `new_toplevel_stops_only_one` (one bouncing → stops; `two_bouncing_need_a_match`: two → neither), `times_out` (tick at start+10 s → false), `restart_ignored` (start twice keeps the first start time), `remove_key_drops_bounce`. In `magnify.rs`: default `launch_bounce == true`.
- [ ] Step 2: `cargo test -p cosmic-app-list` → compile FAIL.
- [ ] Step 3: Implement `bounce.rs`.
- [ ] Step 4: Wire `app.rs`: every `Message::Exec(` site passes `Some(dock_item.id)` (launch_on_preferred_gpu takes the id); on `Exec` with `launch_bounce`, `bouncer.start(id, now, item.toplevels.len())`; on `ToplevelUpdate::Add` after the item list is updated, call `toplevels` for each bouncing item with its count, then `new_toplevel`; when an item disappears, `remove`; on `MagnifyConfig` with `launch_bounce` false, `clear()`; subscription ticks every 16 ms while `bouncer.animating()` (merged with the magnify tick); `as_icon` gets lift = `bouncer.lift(id, now)`; when magnify is off and lift > 0 pass `Some((1.0, 0.0, lift))`.
- [ ] Step 5: `cargo test -p cosmic-app-list` → PASS; `cargo check -p cosmic-app-list` → no errors, no new warnings.
- [ ] Step 6: Commit (`Sengu: bounce the dock icon while its app starts`), format-patch to `patches/cosmic/cosmic-applets/0002-sengu-launch-bounce.patch`, check the series applies on fresh upstream. Commit in the repo.

### Task 4: Sengu System rows

**Files:**
- Modify: `cmd/sengu-system/page_look.go` (`effectDefaults` + `effectChoices`: `launch_bounce`, `launch_cursor` → `true`; toggles `bounceToggle`, `busyToggle`; row "Bounce while an app starts" (id `look-bounce`) after "Magnified size" in Dock; row "Busy pointer while an app starts" (id `look-busy`) after Stiffness in Window effects, never dimmed)
- Modify: `cmd/sengu-system/page_look_test.go`, goldens `testdata/look-effects.png`, `look-effects-off.png`, `i18n-it-look.png`
- Modify: `pkg/i18n/po/sengu-system/{sengu-system.pot,it.po,es.po}`

- [ ] Step 1: Tests: `TestLookBounceToggleWritesOnlyItsKey` (click → user file `launch_bounce` = `false`, no other file), `TestLookBusyPointerIgnoresEffectsOff` (with `enabled` false the busy row still writes `launch_cursor`). Run → FAIL.
- [ ] Step 2: Implement; `go run ./tools/i18n update`; Italian "Fai rimbalzare l'icona mentre un'app si avvia" / "Puntatore occupato mentre un'app si avvia"; Spanish "Hacer rebotar el icono mientras se inicia una aplicación" / "Puntero ocupado mientras se inicia una aplicación".
- [ ] Step 3: Run the page tests and `-update` the goldens in the `isotope-guitest` container the way CI does; `go run ./tools/i18n check` → clean; `go vet ./cmd/sengu-system/`.
- [ ] Step 4: Commit `Add the launch feedback switches to Look & feel`.

### Task 5: Docs

**Files:** `patches/cosmic/README.md`, `CLAUDE.md` (Sengu System row keys and patches; "The Sengu look" patch list), the user guide page that documents Look & feel (`grep -l "Magnify icons" site/guide/*.md`).

- [ ] Step 1: Add the entries; run `python3 -m unittest discover -s site -p 'test_*.py'` and `python3 site/check.py` if the build is local-runnable → PASS.
- [ ] Step 2: Commit `Document the launch feedback`.

### Task 6: Land

- [ ] Step 1: Whole-branch review (fresh reviewer).
- [ ] Step 2: Rebase on `kairos-io/main`; push to `main` (user's standing rule); watch Desktop Images / CI; fix reds with follow-up pushes.
- [ ] Step 3: After the COSMIC image builds, the manual list from the spec on a VM (KVM is on this host).
