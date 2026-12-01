# Look & feel (dock, panel and window effects) Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** One PR that adds Isotope System's "Look & feel" page on COSMIC (dock style, hiding and size; window effects with macOS-style defaults) and the cosmic-comp and cosmic-applets patches that draw the effects and the dock magnification.

**Architecture:** Isotope System (Go, Gio) writes cosmic-config files: the dock's own keys in `com.system76.CosmicPanel.Dock` and a new context `io.kairos.Isotope.Effects`. A cosmic-comp patch series watches that context and draws each effect by rendering the window once to an offscreen texture and drawing the texture through an effect shader (`EffectElement`), so every effect, the close snapshot and the later file-loaded shaders (approach C) share one path. A cosmic-applets patch adds magnification to the dock's app list. PR CI builds the COSMIC prebuilt halves when a patch changes their key, so the COSMIC image is really built and checked.

**Tech Stack:** Go 1.x with Gio (`pkg/guikit`), Rust 1.93 (cosmic-comp and cosmic-applets at `epoch-1.11.0`, smithay GLES renderer, custom texture shaders in GLSL ES), cosmic-config RON files, GitHub Actions.

**Spec:** `docs/superpowers/specs/2026-11-30-look-and-feel-dock-design.md` and `docs/superpowers/specs/2026-11-30-cosmic-effects-design.md`

## Global Constraints

- COSMIC sources are `epoch-1.11.0` (`ARG COSMIC_VERSION=1.11.0`); patches go in `patches/cosmic/<repo>/NNNN-isotope-*.patch` and `tools/cosmic-build.sh` applies them.
- Effects context: `io.kairos.Isotope.Effects`, version `v1`, keys and defaults exactly: `enabled` `true`; `speed` `Normal` (`Fast` 0.6, `Normal` 1.0, `Slow` 1.6); `open` `ZoomFromIcon` (`ZoomFromIcon`, `Fade`, `None`); `close` `ShrinkFade` (`ShrinkFade`, `Fade`, `Burn`, `None`); `minimize` `Genie` (`Genie`, `Scale`, `None`); `maximize` `Spring` (`Spring`, `Linear`); `wobbly` `false`; `wobbly_stiffness` `0.5` (0.0 to 1.0). Add `magnify` `false` and `magnify_size` `1.6` (1.0 to 2.0) for the dock.
- Normal durations: open 250 ms, close 200 ms, genie 450 ms, maximize spring about 300 ms.
- `Scale`, `Linear`, `None` and `enabled: false` must draw exactly what upstream draws.
- Dock keys: `com.system76.CosmicPanel.Dock/v1/autohide` (`Never`, `OnOverlap`, `Always`) and `size` (`S`, `M`, `L`); Isotope's defaults stay `Never` and `L`.
- The page is `PageLook` = `"look"`, after Desktop & image in `Pages`, shown only when `isCosmic`; on other desktops `isotope system look` shows "Look & feel settings are for the COSMIC desktop."
- Every user-visible string through `i18n.T`/`Tf`; run `go run ./tools/i18n update`, translate `it.po` and `es.po`; `go run ./tools/i18n check` passes.
- User guide: a "Look & feel" section in the COSMIC part of `site/guide/` (labels exactly as the code), linked from `index.md` if a new page.
- CLAUDE.md: the Isotope System row lists the Look & feel page; the PR says sway, i3 and niri do not get it and why.
- Commits: conventional prefix (`feat(look):`, `feat(cosmic-comp):`, `ci:`), body in plain English, `Signed-off-by` and the Claude co-author line.

## Review Focus

- A window closed while its open effect runs: no stuck image, no crash. Test in Task 6.
- Many windows mapped in one frame (session restore): every effect starts, the frame time does not grow with idle windows. Test in Task 5 (effects map is empty after all finish).
- A window that has no dock icon (no `minimize_rectangle` entry, X11 window, dialog): open and minimize use the window's center as the icon point. Test in Task 7.
- The config changed to `enabled: false` mid-effect: running effects finish instantly, nothing stays drawn. Test in Task 4.
- Popups, menus, tooltips, layer-shell surfaces and X11 override-redirect windows never get an effect (only toplevels in `map_window`/`unmap_surface`). Test in Task 5.

---

### Task 0: A local build loop for cosmic-comp and cosmic-applets (scratch, not committed)

**Files:**
- Create (scratchpad only): `cosmic-dev/Dockerfile`, `cosmic-dev/run.sh`

- [ ] **Step 1:** Build a `debian:trixie` image with rustup 1.93 and the cosmic-comp build deps (`libinput-dev libgbm-dev libseat-dev libxkbcommon-dev libudev-dev libpixman-1-dev libwayland-dev libdisplay-info-dev libegl-dev libfontconfig-dev libfreetype-dev libpipewire-0.3-dev clang pkg-config just`). `run.sh REPO PATCHDIR CMD` copies the upstream checkout at `epoch-1.11.0`, applies `PATCHDIR/*.patch` with `git apply`, and runs CMD (`cargo check`, `cargo test --lib`), with a named volume for `~/.cargo` and `target`.
- [ ] **Step 2:** Run: `run.sh cosmic-comp patches/cosmic/cosmic-comp "cargo check"` on the unpatched tree. Expected: finishes without errors. Same for `cosmic-applets -p cosmic-app-list`.

### Task 1: `pkg/cosmicconfig` and `pkg/cosmiclayout`

**Files:**
- Create: `pkg/cosmicconfig/config.go`, `pkg/cosmicconfig/config_test.go`
- Create: `pkg/cosmiclayout/layout.go`, `pkg/cosmiclayout/layout_test.go` (moved from `cmd/isotope-welcome/cosmic.go` and `cosmic_test.go`)
- Modify: `cmd/isotope-welcome/cosmic.go`, `cmd/isotope-welcome/*` callers; every Dockerfile Go build stage that builds isotope-welcome or isotope-system copies `pkg/cosmicconfig/` and `pkg/cosmiclayout/`

**Interfaces:**
- Produces: `cosmicconfig.Context{Name string; Version string; Home string; SystemDirs []string}`; `func (c Context) Read(key string) (raw string, fromUser bool, err error)` (user file first, then each system dir; `fs.ErrNotExist` when none); `func (c Context) Write(key, raw string) error` (writes `~/.config/cosmic/<Name>/<Version>/<key>` through a temp file and rename, 0644, dirs 0755); `func (c Context) Remove(key string) error`; `func Ident(raw string) (string, bool)`, `func Bool(raw string) (bool, bool)`, `func Float(raw string) (float64, bool)` (trimmed RON scalars).
- Produces: `cosmiclayout.Layout`, `Layouts(dir string) ([]Layout, error)`, `ApplyLayout(r Runner, home string, l Layout) error`, `CurrentLayout(home string, ls []Layout) string` (same behavior as today's Welcome code; `""` means Custom), `const Dir = "/usr/share/cosmic-layouts"`.

- [ ] **Step 1: Write failing tests** `TestReadPrefersUserFile`, `TestReadFallsBackToSystem`, `TestWriteIsAtomicAndCreatesDirs`, `TestScalars` (`Ident("Never\n")=="Never"`, `Bool(" true ")`, `Float("0.5")==0.5`, `Ident("(1,2)")` false); move Welcome's layout tests unchanged.
- [ ] **Step 2:** `go test ./pkg/cosmicconfig ./pkg/cosmiclayout` fails (no package).
- [ ] **Step 3:** Implement; switch Isotope Welcome to `pkg/cosmiclayout`.
- [ ] **Step 4:** `go test ./pkg/... ./cmd/isotope-welcome/...` passes; `go vet` clean.
- [ ] **Step 5:** Commit `refactor: share the COSMIC layout and config code`.

### Task 2: The Look & feel page, DOCK AND PANEL section

**Files:**
- Create: `cmd/isotope-system/page_look.go`, `page_look_test.go`, `look_screenshot_test.go`, goldens `testdata/look-*.png`
- Modify: `cmd/isotope-system/args.go` (`PageLook`, `Pages`, the title), `ui.go` (icon: reuse `guikit.IconDesktop` unless a better one exists), `live.go` (works on live: no), `test/system/check-system-menu.sh`

**Interfaces:**
- Consumes: `cosmicconfig`, `cosmiclayout` (Task 1).
- Produces: `type lookPage struct{...}`; `func dockContext(home string) cosmicconfig.Context` (`com.system76.CosmicPanel.Dock`, `v1`, system dir `/usr/share/cosmic`); `func (p *lookPage) effectsSection(c *col)` stub that Task 4 fills.

- [ ] **Step 1: Failing tests:** `TestLookPageHiddenOffCosmic` (not in the nav, the page body says "Look & feel settings are for the COSMIC desktop."), `TestLookDockHideWritesOnlyAutohide` (picking "When a window covers it" writes `OnOverlap` to `autohide` and no other file), `TestLookDockSizeWritesSize` (`S`/`M`/`L`), `TestLookStyleCustomAsksFirst` (current config matches no layout: style shows "Custom", picking Isotope opens "Replace your panel settings?" and writes nothing until confirmed), `TestLookStyleAppliesLayout`.
- [ ] **Step 2:** Run `go test -tags nox11,novulkan -run 'TestLook' ./cmd/isotope-system/` and see them fail.
- [ ] **Step 3:** Implement the section: Style (`pick` over `cosmiclayout.Layouts(cosmiclayout.Dir)`, Isotope first), Hide the dock (three `ChoiceCard`s: Never, When a window covers it, Always), Dock size (Small, Medium, Large), a "COSMIC Settings…" button that runs `cosmic-settings dock` detached.
- [ ] **Step 4:** Tests pass; `go test -tags nox11,novulkan -run TestLookScreenshots ./cmd/isotope-system/ -update` writes `look-dock.png`, `look-custom-confirm.png`, `i18n-it-look.png`; review them by eye.
- [ ] **Step 5:** Commit `feat(look): dock and panel settings in Isotope System`.

### Task 3: Effects defaults in the image

**Files:**
- Create: `rootfs/cosmic/usr/share/cosmic/io.kairos.Isotope.Effects/v1/<key>` for every key of the Global Constraints, each one RON value with a newline
- Modify: Dockerfile COSMIC rootfs copy if `rootfs/cosmic/usr/share/cosmic` is not copied whole (check), `test/cosmic/check-effects.sh` (new)

- [ ] **Step 1:** `test/cosmic/check-effects.sh --repo` asserts each default file exists with exactly the value above; `IMAGE` mode asserts the same in a built image, and that `/usr/bin/cosmic-comp` contains the string `io.kairos.Isotope.Effects` (Task 4) and `/usr/libexec/cosmic-app-list` or the applet binary contains `magnify_size` (Task 10). Wire `--repo` into ci.yml and `IMAGE` into desktop-images.yml and release.yml for cosmic.
- [ ] **Step 2:** Run `test/cosmic/check-effects.sh --repo`: fails, then add the files, then passes.
- [ ] **Step 3:** Commit `feat(look): ship the window effect defaults`.

### Task 4: WINDOW EFFECTS section and the compositor's config

**Files:**
- Modify: `cmd/isotope-system/page_look.go`, tests and goldens
- Create: `patches/cosmic/cosmic-comp/0001-isotope-effects-config.patch` (new `src/config/effects.rs`, `src/config/mod.rs` watch)

**Interfaces:**
- Produces (Rust): `pub struct EffectsConfig { enabled: bool, speed: f32, open: OpenEffect, close: CloseEffect, minimize: MinimizeEffect, maximize: MaximizeEffect, wobbly: bool, wobbly_stiffness: f32, magnify: bool, magnify_size: f32 }` with `Default` = the Global Constraints, `fn load(ctx: &cosmic_config::Config) -> EffectsConfig` (a bad value logs once with `warn!` and keeps that key's default), `fn duration(&self, base: Duration) -> Duration` (base × speed; `Duration::ZERO` when `!enabled`); stored at `state.common.config.effects`, updated by a `ConfigWatchSource` on `io.kairos.Isotope.Effects`.
- Produces (Go): `effectsContext(home string) cosmicconfig.Context`.

- [ ] **Step 1: Failing Rust tests** in `effects.rs`: `defaults_match_isotope`, `bad_value_keeps_default`, `speed_scales_duration` (Normal 250 ms → Slow 400 ms), `disabled_is_zero`. Failing Go tests: `TestLookEffectsWritesChangedKeyOnly`, `TestLookEffectsRestoreDefaultsRemovesUserFiles`, `TestLookEffectsOffDisablesRows`.
- [ ] **Step 2:** Run them (Rust via Task 0's `run.sh ... "cargo test --lib config::effects"`) and see them fail.
- [ ] **Step 3:** Implement both; the section's controls are the spec sketch: Window effects On/Off, Speed, Open a window (Grow from the app icon, Fade, None), Close a window (Shrink and fade, Fade, Burn, None), Minimize (Genie, Scale, None), Maximize (Spring, Linear), Wobbly windows (switch, Stiffness slider), Dock: Magnify icons (switch, size slider), Restore the defaults.
- [ ] **Step 4:** Tests pass; regenerate the look goldens.
- [ ] **Step 5:** Commit `feat(look): window effect settings` and `feat(cosmic-comp): read Isotope's effect settings`.

### Task 5: Effect framework and the open effect

**Files:**
- Create: `patches/cosmic/cosmic-comp/0002-isotope-effect-framework.patch`: `src/backend/render/effects/mod.rs` (`WindowEffect`, `EffectElement`, `Effects` registry), `src/backend/render/shaders/effect.frag`, hooks in `src/shell/mod.rs` (`map_window`), in the workspace render path (`src/backend/render/mod.rs` `workspace_elements`) for both floating and tiled windows

**Interfaces:**
- Produces: `pub trait WindowEffect: Send { fn progress(&self, now: Instant) -> f32; fn done(&self, now: Instant) -> bool; fn uniforms(&self, p: f32, geo: Rectangle<f64, Physical>) -> EffectUniforms; fn bounds(&self, p: f32, geo: Rectangle<i32, Physical>) -> Rectangle<i32, Physical>; }`; `pub struct EffectUniforms { kind: i32, progress: f32, from: [f32;4], to: [f32;4], extra: [f32;16] }` (one shader, `kind` picks the branch: 0 zoom/fade, 1 genie, 2 burn, 3 wobbly); `pub struct Effects { by_window: HashMap<WindowKey, Box<dyn WindowEffect>>, closing: Vec<ClosingWindow> }` with `start(key, effect)`, `cancel(key)`, `active(now) -> bool`, `retain_running(now)`; `EffectElement` renders the window's elements to an offscreen `GlesTexture` (smithay `Offscreen` + `render_elements`), then draws it with the effect shader over `bounds`. `ZoomFromIcon`: scale from the icon rect (`minimize_rectangle` of the window's app, else a 1×1 rect at the window center) to the window, alpha 0 → 1, ease-out cubic; `Fade`: alpha only.
- Consumes: `state.common.config.effects` (Task 4).

- [ ] **Step 1: Failing tests:** `open_effect_identity_at_end` (progress 1 → uniforms draw the window unchanged: from == to == geo, alpha 1), `open_starts_at_icon`, `no_icon_uses_center`, `effects_empty_when_done` (start 50 effects, advance past the duration, `retain_running` leaves the map empty), `popups_not_animated` (only `CosmicMapped` toplevels from `map_window` start an effect).
- [ ] **Step 2:** Run them; see them fail.
- [ ] **Step 3:** Implement; request a redraw (`schedule_render`) every frame while `active`.
- [ ] **Step 4:** Tests pass; `cargo build --release` succeeds in Task 0's loop.
- [ ] **Step 5:** Commit `feat(cosmic-comp): window effects, and an open effect`.

### Task 6: Close effects (shrink and fade, fade, burn)

**Files:**
- Create: `patches/cosmic/cosmic-comp/0003-isotope-close-effects.patch` (hooks in `unmap_surface` and `toplevel_destroyed`; burn branch in `effect.frag`)

**Interfaces:**
- Consumes: `Effects`, `EffectElement`, `WindowEffect` (Task 5).
- Produces: `ClosingWindow { texture: GlesTexture, geo, output, effect: Box<dyn WindowEffect> }`, captured before the surface is gone, drawn by the workspace render path until done, dropped on output removal.

- [ ] **Step 1: Failing tests:** `close_during_open_cancels_open` (start open, unmap: the open effect is gone, one closing entry, which ends), `closing_dropped_on_output_removed`, `close_none_captures_nothing`, `burn_alpha_zero_at_end`.
- [ ] **Step 2–4:** fail, implement (burn: 2D value noise of the texture coordinate, threshold rising with progress from the bottom, an orange-to-yellow rim 4 px wide), pass.
- [ ] **Step 5:** Commit `feat(cosmic-comp): close effects, with a burning window`.

### Task 7: Genie minimize and restore

**Files:**
- Create: `patches/cosmic/cosmic-comp/0004-isotope-genie.patch` (floating `Animation::Minimize/Unminimize` and the tiled minimize path draw through `EffectElement` when `minimize == Genie`; genie branch in `effect.frag`)

- [ ] **Step 1: Failing tests:** `genie_identity_at_start` (progress 0: every pixel maps to itself), `genie_ends_in_icon` (progress 1: the drawn bounds are inside the icon rect), `genie_without_icon_uses_center`, `scale_mode_is_upstream` (`minimize == Scale` keeps the upstream `Animation` path untouched).
- [ ] **Step 2–4:** fail, implement, pass. The genie inverse map: for an output pixel at height `y`, the funnel's horizontal span is the window's span lerped to the icon's span by `s(y, p)` (a smoothstep along the path from the window's bottom edge to the icon), and the vertical position is squeezed toward the icon by `p`; pixels outside the span are transparent.
- [ ] **Step 5:** Commit `feat(cosmic-comp): genie minimize`.

### Task 8: Spring maximize

**Files:**
- Create: `patches/cosmic/cosmic-comp/0005-isotope-spring-maximize.patch` (floating `Animation::Tiled` and maximize/restore use `src/backend/render/animations/spring.rs` when `maximize == Spring`)

- [ ] **Step 1: Failing tests:** `spring_settles_at_target` (after 3× duration the geometry equals the target), `spring_overshoots_slightly` (peak overshoot between 1% and 6% of the size change), `linear_is_upstream`.
- [ ] **Step 2–4:** fail, implement, pass.
- [ ] **Step 5:** Commit `feat(cosmic-comp): spring maximize and restore`.

### Task 9: Wobbly windows

**Files:**
- Create: `patches/cosmic/cosmic-comp/0006-isotope-wobbly.patch` (a 4×4 spring grid in `src/backend/render/effects/wobbly.rs`, driven from the move grab in `src/shell/grabs/moving.rs`; wobbly branch in `effect.frag`)

- [ ] **Step 1: Failing tests:** `grid_at_rest_is_identity`, `grab_point_leads` (after a step move the grabbed node is at the pointer and far nodes lag), `settles_after_release` (within 1 s at stiffness 0.5 every node is within 0.5 px of rest and the effect ends), `stiffness_one_is_rigid`.
- [ ] **Step 2–4:** fail, implement (inverse map by bilinear interpolation of the displaced grid; the quad is the grid's bounding box plus 8 px), pass.
- [ ] **Step 5:** Commit `feat(cosmic-comp): wobbly windows while moving`.

### Task 10: Dock magnification

**Files:**
- Create: `patches/cosmic/cosmic-applets/0001-isotope-dock-magnify.patch` (cosmic-app-list reads `magnify` and `magnify_size` from `io.kairos.Isotope.Effects`; while the pointer is over the dock, each icon's size is `base × (1 + (magnify_size − 1) × exp(−d²/2σ²))`, d the distance from the pointer in icon widths, σ 1.0; the applet asks the panel for the extra space with its existing size hints, so icons grow upward without clipping)

- [ ] **Step 1: Failing tests:** `no_magnify_when_off`, `peak_under_pointer` (the icon under the pointer is `magnify_size` × base), `neighbors_fall_off` (one icon away ≈ 1.36× at size 1.6), `pointer_leave_restores`.
- [ ] **Step 2–4:** fail, implement, pass; build `cosmic-app-list` in Task 0's loop.
- [ ] **Step 5:** If the panel cannot give the applet more than its row height without a cosmic-panel change, add `patches/cosmic/cosmic-panel/0001-isotope-applet-overflow.patch` with the smallest change that lets the dock's surface grow upward while magnified, with its own test.
- [ ] **Step 6:** Commit `feat(cosmic-applets): magnify the dock's icons`.

### Task 11: PR CI builds the COSMIC prebuilt halves it needs

**Files:**
- Modify: `.github/workflows/desktop-images.yml`

- [ ] **Step 1:** Add a job `cosmic-prebuild` (matrix `shell`, `apps`; `runs-on` the same `ISOTOPE_BIG_RUNNER` expression as `image`; `timeout-minutes: 330`; `packages: write`; only when the plan includes cosmic and the run can push: main or a pull request from this repository) that does what release.yml's `cosmic` job does: look for `${IMAGE_REPO}:$(make -s DESKTOP=cosmic GPU=full STAGE=cosmic-<part> print-stage-key)`, and if missing `make DESKTOP=cosmic GPU=full stage-image` and push it. The `image` job gets `needs: [plan, cosmic-prebuild]` with `if: ${{ !cancelled() && needs.plan.result == 'success' }}`, so a fork's run (no prebuild job) still skips as before.
- [ ] **Step 2:** `actionlint` (or `python3 -c yaml.safe_load`) passes; the job summary text for a skip still matches.
- [ ] **Step 3:** Commit `ci: build missing COSMIC prebuilt images for pull requests`.

### Task 12: Docs, translations, PR, green, merge

**Files:**
- Modify: `site/guide/` (a "Look & feel" section with the labels as in the code), `CLAUDE.md` (Isotope System row), `pkg/i18n/po/*` via the tool, `patches/cosmic/README.md` (the new patches)

- [ ] **Step 1:** `go run ./tools/i18n update`; translate the new `it.po`/`es.po` entries; `go run ./tools/i18n check` passes; `python3 -I -m unittest discover -s site -p 'test_*.py'` and `python3 site/build.py` pass.
- [ ] **Step 2:** `go test ./...` for the packages this box can build, `go vet` on the GUI packages through the cgo-free tags where possible, every new `test/**/check-*.sh --repo` passes.
- [ ] **Step 3:** Push `feat/look-and-feel` to kairos-io/isotope and open one PR. Body: what each part does, the variants without it (sway and i3: no compositor animations; niri: its own animation settings, a later step), the manual checks still to do on hardware.
- [ ] **Step 4:** Watch every check until green, including the COSMIC image (built and its checks run, not skipped). Fix each red on the branch.
- [ ] **Step 5:** Merge with `gh pr merge --squash --admin` (the user's instruction), then confirm main's Desktop Images run is green.
