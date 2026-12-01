# Window effects for COSMIC, with a settings page

Status: design, approved approach A (2026-11-30). Not built.

## Why

Isotope's COSMIC desktop should feel polished, with window animations like
macOS out of the box. People also want to pick the effects they like: the
classic desktop-effect set (wobbly windows, burning windows) on top of the
macOS-style defaults. COSMIC has no such setting today.

## What COSMIC does today (cosmic-comp epoch-1.11.0)

- Minimize and restore: the window scales and fades toward the rectangle that
  the dock or panel reports for the app (`minimize_rectangle`,
  `MINIMIZE_ANIMATION_DURATION` = 320 ms, `src/shell/layout/floating/mod.rs`).
  Straight scale, no genie.
- Maximize, snap and tiled moves: geometry interpolation, 200 ms
  (`Animation::Tiled`; tiling has its own tree blending).
- Shake, workspace switch, stack tabs, zoom.
- No animation when a window opens (`Shell::map_window`) or closes
  (`Shell::unmap_surface`, `toplevel_destroyed`). The window just appears or
  disappears.
- Custom GLES shaders exist already (`init_shaders` in
  `src/backend/render/mod.rs`: outline, rectangle, shadow, postprocess,
  clipping). Smithay's custom texture shaders are fragment shaders only:
  a shader can recolor and resample, not move vertices.
- cosmic-comp watches several cosmic-config contexts with
  `cosmic_config::calloop::ConfigWatchSource` (its own config, the toolkit,
  shortcuts, window rules), so a change applies live.

## Goals

1. Effects for open, close, minimize/restore and maximize/restore, and wobbly
   windows while a window moves.
2. macOS-style defaults on a fresh system: open grows from the app's icon,
   close shrinks and fades, minimize is a genie into the dock icon, maximize
   and restore move smoothly with a slight spring.
3. A user can change each effect, and the global speed, in Isotope System.
   A change applies at once, with no logout.
4. "Off" (or the desktop's reduce-motion setting, if COSMIC exposes one)
   turns every Isotope effect off and keeps COSMIC's own behavior.

## Non-goals

- Effects on sway, niri or i3. The page shows only on COSMIC; sway and i3
  have no compositor animations, and niri has its own configurable ones,
  which a later step may expose on the same page. The PR says so.
- Loading effects from files at run time (approach C). That comes after this
  works; see "Later: C".
- Dock icon magnification and launch bounce. They live in the dock, not the
  compositor; a separate project.
- Copying Apple artwork, sounds or code. The effects imitate the motion only.

## Anti-goals

- A dropped frame on an idle desktop, or a stall when many windows open at
  once (a session restore). Effects run only while they animate.
- A window that stays invisible or stuck on screen when an effect is cut
  short (a window closed during its open animation, an output unplugged,
  the config changed mid-effect).
- Input going to a window's animated image. Hit testing uses the real
  geometry; an effect is drawing only.
- An Isotope patch that breaks COSMIC's own animations when it is off.

## Approaches

- **A. Effects page in Isotope System (picked).** cosmic-comp patches draw the
  effects and read their settings from a new cosmic-config context. The page
  is Go code in `cmd/isotope-system`, built with the rest of Isotope. Only the
  compositor carries COSMIC patches.
- **B. Section in COSMIC Settings' Window management page.** Native place,
  but a second Rust patch set against code that changes every COSMIC release,
  and every UI change costs a COSMIC apps rebuild. Can follow A later: it would
  write the same keys.
- **C. Effects engine with GLSL files loaded from a directory.** Most
  flexible, biggest patch, and a broken shader hurts every frame. Picked for
  later, once A has settled and works.

## The settings

A new cosmic-config context `io.kairos.Isotope.Effects`, version 1, one file
per key in the usual places (`~/.config/cosmic/io.kairos.Isotope.Effects/v1/`,
system defaults in `/usr/share/cosmic/io.kairos.Isotope.Effects/v1/`, shipped
in `rootfs/cosmic`). A separate context keeps the patch clear of upstream's
`CosmicCompConfig` struct.

| Key | RON values | Default |
|---|---|---|
| `enabled` | `true`, `false` | `true` |
| `speed` | `Fast`, `Normal`, `Slow` | `Normal` |
| `open` | `ZoomFromIcon`, `Fade`, `None` | `ZoomFromIcon` |
| `close` | `ShrinkFade`, `Fade`, `Burn`, `None` | `ShrinkFade` |
| `minimize` | `Genie`, `Scale`, `None` | `Genie` |
| `maximize` | `Spring`, `Linear` | `Spring` |
| `wobbly` | `false`, `true` | `false` |
| `wobbly_stiffness` | float 0.0 to 1.0 | `0.5` |

`Scale` and `Linear` are COSMIC's own behavior. A missing or unreadable key
means its default; a bad value is logged once and treated as the default.

Speed multiplies every duration: Fast 0.6, Normal 1.0, Slow 1.6. Normal
durations: open 250 ms, close 200 ms, genie 450 ms, maximize spring about
300 ms.

## The compositor patch

One patch series in `patches/cosmic/cosmic-comp/`, applied the way the
existing `patches/cosmic/*` are.

1. **Config.** Watch `io.kairos.Isotope.Effects` with `ConfigWatchSource`,
   keep an `EffectsConfig` in `state.common.config`, and update it per key.
2. **One effect interface.** A small internal trait (call it `WindowEffect`)
   with: start time, duration, whether it is done, and how to turn the
   window's render elements into the animated ones for a given progress. Open,
   close, genie, spring and wobbly implement it. This is the seam approach C
   plugs into later.
3. **Open.** In `map_window`, start the open effect for the new window. Zoom
   from icon starts at the rectangle the dock reports for the app (the same
   `minimize_rectangle` source), or at the center of the window when there is
   none. A dialog (a window with a parent) gets no open effect, as it gets
   no close effect.
4. **Close.** Before the surface goes, render the window once to an
   offscreen texture (the postprocess path already renders to textures) and
   keep it as a "closing" element that the effect draws until it is done, then
   drop it. Popups and child dialogs of the window close with it, without an
   effect of their own.
5. **Genie.** Replace the minimize/unminimize drawing with a fragment shader
   that, for each pixel of the bounding box from the window to the icon,
   computes the source pixel of the funnel shape (inverse mapping), or
   transparent. Restore runs it backwards.
6. **Maximize spring.** Use the spring code in
   `src/backend/render/animations/spring.rs` for the `Tiled` geometry
   transition in floating layout instead of the linear ease.
7. **Burn.** A fragment shader on the closing texture: a noise-driven edge
   that eats the window from the bottom up, with a hot-colored rim (an ember,
   white-hot at the edge, then yellow and orange, over about 4 logical px,
   and a darker scorch as wide above it). The noise hash has no `sin`, which
   bands on fp32 and mobile GPUs.
8. **Wobbly.** While a window is moved by the pointer, keep a small grid of
   springs (for example 4x4) driven by the grab point. Draw it with a fragment
   shader on an enlarged quad that inverse-maps each pixel through the grid.
   When the window stops, the springs settle and the effect ends.

Every effect ends early and cleanly when its window is unmapped, moved to
another output, or the config turns it off.

## The Effects section

The WINDOW EFFECTS section of the "Look & feel" page in `cmd/isotope-system`
(see `2026-11-30-look-and-feel-dock-design.md`, built first), shown only
when the session is COSMIC (`isCosmic`). It reads the system defaults and
the user's keys and writes only the user's keys, one file per key, in the
RON form cosmic-config writes. It needs a small RON writer next to the reader
in `pkg/cosmictheme` (or a new package for this context).

```
Effects
────────────────────────────────────────────────────
Window effects          [■] On
Speed                   ○ Fast  ● Normal  ○ Slow
Open a window           [ Grow from the app icon  ▾ ]
Close a window          [ Shrink and fade         ▾ ]
Minimize                [ Genie                   ▾ ]
Maximize                [ Spring                  ▾ ]
Wobbly windows          [□] While moving   Stiffness ──●──
                        [Restore the defaults]
```

All strings go through `i18n.T` with Italian and Spanish translations, and
the user guide gets a short page about the effects.

## Tests

- Go: the page writes exactly the keys that changed, in valid RON; reading
  defaults plus user overrides; the page is hidden off COSMIC; screenshot
  test like the other pages.
- Rust (in the patch): parsing every key and bad values; each effect's
  progress, end and cancel; the genie and wobbly inverse mappings at
  progress 0 and 1 are the identity (the window is drawn unchanged).
- Image check: the COSMIC image ships the default files and the patched
  compositor reads them (a test in the style of `test/cosmic/`).
- Manual, on a VM image and real hardware: every effect, the speed setting,
  and the anti-goals above (close during open, many windows at once).

## Later: C

The `WindowEffect` trait gets a second implementation that runs a GLSL
fragment shader from a file with declared parameters. The page lists the
effects it finds. Nothing in A needs to change for that.

## Left to the builder

- Exact durations, curves and the spring constants, tuned by eye.
- The genie and burn shader math.
- Icon magnification and launch bounce in the dock (a cosmic-applets patch),
  after the effects above.
- How to split the patch series.
