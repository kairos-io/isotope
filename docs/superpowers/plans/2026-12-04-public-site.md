# The public site Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Rebuild sengu.io's home page as the "A + a bit of B" cinematic page (one OS, three ideas, clip slots with CSS-scene posters, a bento grid), and give the guide and Under the hood the same frame, without touching the build's contracts.

**Architecture:** Keep `site/build.py` (stdlib only) and `site/check.py`. Split `site/style.css` into `site/base.css` (palette, fonts, frame, guide) and `site/home.css` (home only). Rewrite `site/index.html`; add `site/app.js` (clip playback, tour dialog). Clip slots are plain HTML scenes with a `<video data-clip="NAME">` that `build.py` wires to `site/clips/NAME.webm|mp4` only when those files exist; today none do.

**Tech Stack:** HTML, CSS, vanilla JS (no dependencies), Python 3.11+ stdlib (`unittest`), headless Chromium (`zenika/alpine-chrome`) for the visual checks.

**Spec:** `docs/superpowers/specs/2026-12-04-public-site-design.md`

## Global Constraints

- `site/build.py` and `site/check.py`: Python standard library only.
- Pages deploy only through `.github/workflows/pages.yml`; `extensions.json` stays at the site root (`check.py --catalog`). Do not edit pages.yml.
- No framework, no tracking, no third-party request: fonts, images, clips self-hosted.
- Every claim is something CLAUDE.md says ships. No "most secure", "fastest", "zero maintenance".
- COSMIC (or any upstream) is never named above `#inside`; it stays in the footer credits.
- The motion and live Look & feel claim says "On Sengu Desktop"; the styles sentence does not say "live": "Prefer tiling or scrolling? Switch styles any time; your files and apps stay."
- The line under the hero buttons is `v<ver> · amd64 · signed updates` (never bare "signed").
- Headline: "Linux for people who have other hobbies." Subtitle: "A calm, beautiful operating system. It updates in one piece, and it can always go back."
- The user guide's prose and `site/guide/*.md` do not change; only its header and footer do.
- Clip budget: `hero` at most 3 MiB, every other loop at most 1.5 MiB, the click-only `tour` at most 12 MiB, all clips together at most 25 MiB in the repo.
- First-load budget (spec gap, resolved here): HTML + CSS + JS + eager images of the home page under 400 KB; the self-hosted fonts are excluded (about 360 KB of woff2, shared and cached across the whole site).
- Commits: plain imperative subject, signed off (`git commit -s`), ending with `Co-Authored-By: Claude Opus 5.5 <noreply@anthropic.com>`. Sengu pushes straight to `main` (rebase on `kairos-io/main` first) and watches the Pages run.

## Review Focus

1. A visitor with `prefers-reduced-motion: reduce` or Save-Data never gets a video source set and sees the scenes (Task 4 Step 4).
2. A phone at 390 px wide: no horizontal scroll, chapters stack text over scene, the hero tilt is off (Task 3 Step 6).
3. An offline build (no release): the eyebrow and the hero line read cleanly, with no empty "v · " pieces (Task 1 tests `test_hero_lines_offline`).
4. A clip that has a WebM but no MP4, or is over budget: the build wires only what exists, or fails with the file and the limit (Task 1 tests `test_render_clips_webm_only`, `test_clip_budget_*`).
5. A visitor with JavaScript off: every scene shows, "Watch the tour" goes to `#make-it-yours`, no blank slot (Task 3 test `test_home_without_js`).

---

### Task 1: Clip slots, hero lines and assets in the build

**Files:**
- Modify: `site/build.py` (constants near `SCREENSHOTS`; `render()`; `main()`)
- Modify: `site/check.py` (`Page.handle_starttag`, the docstring)
- Create: `site/test_site.py`

**Interfaces:**
- Produces (used by Tasks 3, 4 and lane 3):
  - `CLIPS: dict[str, int]` in build.py, slot name to byte limit (per file, WebM or MP4): `hero` 3 MiB; `make-it-yours`, `styles-classic`, `styles-tiling`, `styles-scrolling`, `cant-break`, `one-menu`, `bento-apps`, `bento-live`, `bento-system` 1.5 MiB each; `tour` 12 MiB (spec gap: 45-60 s cannot fit 1.5 MiB; it loads only on click and counts in the 25 MiB total).
  - `render_clips(page: str, clips_dir: str) -> str`: for each `data-clip="NAME"` in `page`, appends ` data-src-webm="clips/NAME.webm"` when `clips_dir/NAME.webm` exists and ` data-src-mp4="clips/NAME.mp4"` when the MP4 exists; leaves the attribute alone otherwise. A `data-clip` name not in `CLIPS` raises `SystemExit("build-site: unknown clip slot NAME")`.
  - `clip_budget_problems(clips_dir: str) -> list[str]`: one sentence per file over its slot's limit, per file in `clips_dir` whose stem is not a slot, and one if the total exceeds 25 MiB ("... move the clips to a release asset"). Missing `clips_dir` gives `[]`.
  - `hero_lines(release: dict | None) -> tuple[str, str]`: `("Sengu v1.2.0 · free and open source", "v1.2.0 · amd64 · signed updates")` with a release; `("Free and open source", "amd64 · signed updates")` without. Escaped for HTML.
  - New placeholders filled by `render()`: `{{eyebrow}}`, `{{hero_meta}}`.
  - `main()` copies `site/app.js` and `site/home.css` to the output root, `site/clips/*` to `out/clips/` (after `clip_budget_problems` returns nothing, else `SystemExit` with the list), and the poster screenshots (Task 3 adds them to `SCREENSHOTS`).
  - check.py: `Page` also records `data-src-webm` and `data-src-mp4` as refs, so a wired clip whose file is missing fails the check.

- [ ] **Step 1: Write the failing tests in `site/test_site.py`** (same header and `sys.path` setup as `test_guide.py`; temp dirs via `tempfile.TemporaryDirectory`)

```python
def test_render_clips_none(self):        # no clips dir: page unchanged
    page = '<video data-clip="hero"></video>'
    self.assertEqual(build.render_clips(page, "/nonexistent"), page)

def test_render_clips_both(self):        # hero.webm + hero.mp4 present
    out = build.render_clips('<video data-clip="hero"></video>', d)
    self.assertIn('data-src-webm="clips/hero.webm"', out)
    self.assertIn('data-src-mp4="clips/hero.mp4"', out)

def test_render_clips_webm_only(self):   # only one-menu.webm
    out = build.render_clips('<video data-clip="one-menu"></video>', d)
    self.assertIn('data-src-webm="clips/one-menu.webm"', out)
    self.assertNotIn("data-src-mp4", out)

def test_render_clips_unknown_slot(self):
    with self.assertRaises(SystemExit):
        build.render_clips('<video data-clip="nope"></video>', d)

def test_clip_budget_over(self):         # 3 MiB + 1 byte hero.webm
    self.assertEqual(len(build.clip_budget_problems(d)), 1)
    self.assertIn("hero.webm", build.clip_budget_problems(d)[0])

def test_clip_budget_stray_file(self):   # clips/extra.webm
    self.assertIn("extra.webm", build.clip_budget_problems(d)[0])

def test_clip_budget_ok(self):           # 1 MiB one-menu.webm
    self.assertEqual(build.clip_budget_problems(d), [])

def test_hero_lines_release(self):
    self.assertEqual(build.hero_lines({"tag_name": "v1.2.0"}),
                     ("Sengu v1.2.0 · free and open source", "v1.2.0 · amd64 · signed updates"))

def test_hero_lines_offline(self):
    self.assertEqual(build.hero_lines(None), ("Free and open source", "amd64 · signed updates"))

def test_check_catches_missing_wired_clip(self):
    # a built dir whose index.html has data-src-webm="clips/hero.webm" and no file
    problems, _, _ = check.check(d, False, False)
    self.assertTrue(any("clips/hero.webm" in p for p in problems))
```

- [ ] **Step 2: Run them and see them fail**

Run: `python3 -m unittest site/test_site.py -v` (from the repo root; or `discover -s site -p 'test_site.py'`)
Expected: errors, `module 'build' has no attribute 'render_clips'` and friends.

- [ ] **Step 3: Implement `CLIPS`, `render_clips`, `clip_budget_problems`, `hero_lines`, the two placeholders and the copies in `site/build.py`, and the `data-src-*` refs in `site/check.py`**

`render_clips` with one `re.sub` over `data-clip="([a-z-]+)"`. `render()` calls `render_clips(page, os.path.join(SITE, "clips"))` before the placeholder fill. Update both docstrings (build: app.js, home.css, clips; check: clip sources). Until Task 3 lands, `index.html` has no `{{eyebrow}}`; add the two values to `values` only, so the unfilled check still passes.

- [ ] **Step 4: Run all site tests**

Run: `python3 -m unittest discover -s site -p 'test_*.py' -v`
Expected: all pass (the guide tests too).

- [ ] **Step 5: Commit**

```bash
git add site/build.py site/check.py site/test_site.py
git commit -s -m "Wire clip slots and the hero lines into the site build"
```

---

### Task 2: One frame for every page: base.css, home.css, header and footer

**Files:**
- Create: `site/base.css` (from `site/style.css`: the sections `header`, `buttons`, `bands` heading rule, `footer`, `narrower screens` parts that apply to them, `the user guide`, and the top of the file: reset, type, `.skip`, `.wrap`)
- Create: `site/home.css` (empty but for a header comment; Task 3 fills it)
- Delete: `site/style.css` (its home-only rules `hero`, `updates` animation, `the desktop`, `what comes with it`, `download`, `under the hood` move to `home.css` in Task 3, rewritten; do not carry dead rules)
- Modify: `site/build.py` (`main()`: `site.css` = palette + fonts + `base.css`)
- Modify: `site/index.html`, `site/page.html`, `site/guide.html` (header and footer markup only in this task)
- Test: `site/test_site.py`

**Interfaces:**
- Produces: the header markup every page uses (Task 3 keeps it in `index.html`):
  `<header class="top">` with the brand lockup and `<ul class="nav">` items, in this order: Tour, Updates, User guide, GitHub, Download (`nav-cta`). Targets from the home page: `#make-it-yours`, `#updates`, `guide/`, `{{repo_url}}`, `#download`; from `page.html`: `index.html#make-it-yours`, `index.html#updates`, `guide/`, `{{repo_url}}`, `index.html#download`; from `guide.html`: the same with `../`. Tour and GitHub carry `nav-wide`.
  The footer markup: today's `index.html` footer (brand, links, licence with the COSMIC credit), on all three pages, with paths made relative per page.
- Produces: `out/home.css` linked only by `index.html` (`<link rel="stylesheet" href="home.css">` after `site.css`).

- [ ] **Step 1: Write the failing tests**

```python
def test_every_page_has_the_same_nav(self):
    # build to a temp dir with --offline semantics (call build.main via subprocess
    # `python3 site/build.py --offline --out DIR`), then parse index.html,
    # under-the-hood.html and guide/index.html with check.Page
    labels = lambda html: re.findall(r'<ul class="nav">(.*?)</ul>', html, re.S)[0]
    texts = [re.findall(r">([^<]+)</a>", labels(p)) for p in (home, page, guide_index)]
    self.assertEqual(texts[0], ["Tour", "Updates", "User guide", "GitHub", "Download"])
    self.assertEqual(texts[0], texts[1]); self.assertEqual(texts[0], texts[2])

def test_footer_credits_on_every_page(self):
    for html in (home, page, guide_index):
        self.assertIn('href="https://system76.com/cosmic"', html.split('<footer')[1])

def test_guide_rules_kept(self):
    css = open(os.path.join(DIR, "site.css")).read()
    for sel in (".guide-nav", ".prose", ".guide-pn", ".guide-toc"):
        self.assertIn(sel, css)
    self.assertNotIn(".hero", css)          # home-only rules left site.css

def test_home_css_only_on_home(self):
    self.assertIn('href="home.css"', home)
    self.assertNotIn("home.css", page); self.assertNotIn("home.css", guide_index)
```

Build once in `setUpClass` into a temp dir; share `home`, `page`, `guide_index`, `DIR`.

- [ ] **Step 2: Run and see them fail**

Run: `python3 -m unittest discover -s site -p 'test_site.py' -v`
Expected: the four new tests fail (nav labels differ, no `home.css`).

- [ ] **Step 3: Split the stylesheet, point `build.py` at `base.css`, copy `home.css`, and put the shared header and footer in the three templates**

On the home page, until Task 3, keep today's sections and move their rules into `home.css` unchanged, so this commit is a no-visual-change refactor plus the new nav and footer. Give the current desktop section `id="make-it-yours"` temporarily so the Tour link resolves.

- [ ] **Step 4: Run the tests and the site check**

Run: `python3 -m unittest discover -s site -p 'test_*.py' -v && python3 site/build.py --offline --out _site && python3 site/check.py _site`
Expected: all pass; `check-site: N page(s), ... all local links resolve`.

- [ ] **Step 5: Look at a guide page**

Run: `docker run --rm -v "$PWD/_site:/s:ro" -v /tmp/shots:/out zenika/alpine-chrome --no-sandbox --hide-scrollbars --screenshot=/out/guide.png --window-size=1280,1400 file:///s/guide/install.html`
Expected: the guide's sidebar, prose and prev/next look as before; only the header and footer differ. (Read the PNG.)

- [ ] **Step 6: Commit**

```bash
git add site/base.css site/home.css site/build.py site/index.html site/page.html site/guide.html site/test_site.py
git rm site/style.css
git commit -s -m "Give every page of the site one frame"
```

---

### Task 3: The new home page

**Files:**
- Modify: `site/index.html` (everything between `<main id="main">` and `</main>`, the `<head>` description and og tags)
- Modify: `site/home.css` (replace Task 2's carried rules)
- Modify: `site/build.py` (`SCREENSHOTS`)
- Test: `site/test_site.py`

**Interfaces:**
- Consumes: Task 1's `data-clip` slot names and `{{eyebrow}}`, `{{hero_meta}}`; Task 2's header, footer and `home.css` link.
- Produces: the clip slot markup Task 4's `app.js` drives, one per slot:

```html
<figure class="clip clip--16x10" data-slot="hero">
  <div class="scene" aria-hidden="true">…bar, wallpaper glow, windows with <img loading="lazy" alt="">, dock…</div>
  <video class="clip-video" data-clip="hero" muted loop playsinline preload="none" tabindex="-1"></video>
  <figcaption class="visually-hidden">One sentence: what the clip shows.</figcaption>
</figure>
```

  Shapes: `clip--16x10` (hero, make-it-yours, cant-break, one-menu, bento), `clip--4x3` (styles-*). The hero's scene images are not lazy (they count toward the first-load budget).
- `SCREENSHOTS` gains: `cmd/sengu-system/testdata/look-effects.png` → `img/look-effects.png`, `cmd/sengu-system/testdata/apps-browse.png` → `img/apps-browse.png`, `cmd/sengu-welcome/testdata/live-cosmic-1440x900.png` → `img/live-desktop.png`, `cmd/sengu-system/testdata/native-network-dark.png` → `img/system-network.png`. Keep the three existing ones only if the page still uses them; remove unused entries.

Page order and copy (sections and ids are fixed; body copy beyond these lines is the builder's, in the spec's voice):

1. Hero `#top`: eyebrow `{{eyebrow}}`, h1, subtitle, buttons "Download Sengu" (`#download`) and "Watch the tour" (`href="#make-it-yours"`, `data-tour`), `<p class="hero-meta">{{hero_meta}}</p>`, the `hero` slot (perspective tilt, amber glow).
2. `#make-it-yours` "01 · Make it yours": h2 "Make it yours."; "On Sengu Desktop, …light or dark, a dock or a panel, windows that spring, fade or fold away like a genie. Change any of it, live, with no logout."; the `make-it-yours` slot. Then h3 "Even the way windows work" with the sentence from Global Constraints and three cards, each a `clip--4x3` slot whose scene reuses today's SVG diagrams: "Tiling" (`styles-tiling`, caption "Sway"), "Scrolling" (`styles-scrolling`, caption "niri"), "Classic tiling" (`styles-classic`, caption "i3, on X11"). Link to `guide/desktops.html`.
3. `#updates` "02 · It can't break": h2 "Updates that can't ruin your day."; "Every update is one signed image. The system you had before is always one restart away, and a recovery system stays from the day you installed."; today's three-slot `.upd` animation inside the `cant-break` slot's scene (keep its pause control and reduced-motion stills); link `guide/rollback.html`.
4. `#one-menu` "03 · It stays out of your way": h2 "One menu. Everything."; "Press Super+Esc: apps, Wi-Fi, Bluetooth, screenshots, emoji, clipboard history, updates and power. Apps come from Flathub and update themselves."; the `one-menu` slot, whose scene is today's menu as it ships (a list headed "Sengu" with: Apps, Install apps, Wi-Fi, Bluetooth, Audio, Capture, Emoji, Clipboard, System, Update, Help, Power) until lane 2's launcher replaces it.
5. `#built-in` "Built in, already working" (bento, 6 columns): Apps from Flathub (`bento-apps` slot, apps-browse) → `guide/apps.html`; Headphones that sound right: AAC, aptX, LDAC and LC3 → `guide/bluetooth.html`; Encrypted if you want, with a recovery key → `guide/security.html`; Printers without drivers → `guide/printers.html`; Backups to a USB disk or a server, daily or weekly → `guide/backup.html`; Try it before you install (`bento-live` slot, live-desktop) → `guide/install.html`; Wi-Fi, VPN and Bluetooth in Sengu System (`bento-system` slot, system-network) → `guide/network.html`.
6. `#download`: today's section, restyled; keep `{{version_line}}`, `{{recommended}}`, `{{downloads}}`, `{{trusted}}`, `data-state="{{downloads_state}}"`, the steps, the needs line and the sha256 line word for word.
7. Closing band: h2 "Install it once." / "Then get back to your other hobbies." / a "Download Sengu" button to `#download`.
8. `#inside`: today's Under the hood teaser.

- [ ] **Step 1: Write the failing tests**

```python
def test_home_sections(self):
    for i in ("top", "make-it-yours", "updates", "one-menu", "built-in", "download", "inside"):
        self.assertIn(f'id="{i}"', home)

def test_no_upstream_above_inside(self):
    above = home.split('id="inside"')[0]
    for name in ("COSMIC", "cosmic", "Hadron", "Kairos"):
        self.assertNotIn(name, above)

def test_signed_is_qualified(self):
    text = re.sub(r"<[^>]+>", " ", home)
    self.assertNotRegex(text, r"\bsigned\b(?! (updates|image))")

def test_every_slot_is_complete(self):
    slots = re.findall(r'<figure class="clip[^"]*" data-slot="([a-z-]+)">(.*?)</figure>', home, re.S)
    self.assertEqual({s for s, _ in slots} - set(build.CLIPS), set())
    for name, body in slots:
        self.assertIn('class="scene"', body); self.assertIn("figcaption", body)
        self.assertIn(f'data-clip="{name}"', body)

def test_home_without_js(self):
    self.assertRegex(home, r'href="#make-it-yours"[^>]*data-tour')
    self.assertNotIn("data-src-webm", home)        # no clips in the tree yet

def test_first_load_budget(self):
    eager = [m for m in re.findall(r'<img [^>]*>', home) if 'loading="lazy"' not in m]
    size = sum(os.path.getsize(os.path.join(DIR, f)) for f in ("index.html", "site.css", "home.css", "app.js"))
    size += sum(os.path.getsize(os.path.join(DIR, re.search(r'src="([^"]+)"', m)[1])) for m in eager)
    self.assertLess(size, 400_000)
```

(`app.js` exists from Task 4; until then create an empty `site/app.js` in this task so the test and the build have it. `site.css` includes the inlined `@font-face` rules but not the font files.)

- [ ] **Step 2: Run and see them fail**

Run: `python3 -m unittest discover -s site -p 'test_site.py' -v`
Expected: the new tests fail (sections missing).

- [ ] **Step 3: Write the page and `home.css`** against the mock-up `.superpowers/brainstorm/3108-1796397110/content/homepage-a-plus-b-v3b.html` in the main worktree (`/home/mudler/_git/sengu-wt-launch/`). Below 900 px: chapters stack text over scene, the bento goes to 2 columns, then 1 under 560 px; the hero tilt is `none` below 900 px and under reduced motion. Slots have `aspect-ratio` set, so nothing shifts.

- [ ] **Step 4: Run tests and the site check**

Run: `python3 -m unittest discover -s site -p 'test_*.py' -v && python3 site/build.py --offline --out _site && python3 site/check.py _site`
Expected: all pass.

- [ ] **Step 5: Screenshot at desktop width**

Run: `docker run --rm -v "$PWD/_site:/s:ro" -v /tmp/shots:/out zenika/alpine-chrome --no-sandbox --hide-scrollbars --screenshot=/out/home-1280.png --window-size=1280,6000 file:///s/index.html`
Expected: the page matches the mock-up's structure; no text overflow; every scene shows its screenshot. (Read the PNG; fix and repeat.)

- [ ] **Step 6: Screenshot at phone width**

Run: the same with `--window-size=390,9000` to `home-390.png`.
Expected: no element wider than the viewport, chapters stacked, the hero desktop flat.

- [ ] **Step 7: Commit**

```bash
git add site/index.html site/home.css site/build.py site/app.js site/test_site.py
git commit -s -m "Rebuild the home page around one operating system"
```

---

### Task 4: app.js: clips that play in view, and the tour dialog

**Files:**
- Modify: `site/app.js`
- Modify: `site/index.html` (`<script src="app.js" defer></script>` before `</body>`; the tour `<dialog id="tour">` with a `<video data-clip="tour" controls preload="none">` and a Close button)
- Modify: `site/home.css` (the fade of `.clip-video` over `.scene`, `.clip.is-playing`)

**Interfaces:**
- Consumes: Task 3's slot markup and Task 1's `data-src-webm` / `data-src-mp4`.
- Produces: classes `is-playing` on a `.clip` while its video plays; the tour dialog opens only when `#tour video` has a `data-src-webm`, otherwise the "Watch the tour" link keeps its `#make-it-yours` jump.

Behaviour (one file, no dependencies, an IIFE):
- If `matchMedia("(prefers-reduced-motion: reduce)").matches` or `navigator.connection?.saveData`: return before touching any video.
- For each `video.clip-video[data-src-webm]`: an `IntersectionObserver` (threshold 0.35) adds `<source>` elements (WebM first, MP4 if present) on first entry, calls `play()`, sets `is-playing` on `playing`; pauses on exit. A `play()` rejection leaves the scene.
- Tour: a click on `[data-tour]` when the tour has a source: `preventDefault`, set sources, `dialog.showModal()`, focus the Close button; Escape and Close call `close()` and pause; focus returns to the link (the native `<dialog>` keeps focus inside).

- [ ] **Step 1: Make a test fixture clip**

Run: `mkdir -p /tmp/sitetest/clips && ffmpeg -y -f lavfi -i testsrc=size=640x400:rate=24 -t 2 -c:v libvpx-vp9 -b:v 200k /tmp/sitetest/clips/hero.webm`
Expected: a ~50 KB WebM. Copy it to `site/clips/hero.webm` for Steps 3-4 only; never commit it.

- [ ] **Step 2: Write `app.js` and the dialog**

- [ ] **Step 3: Check that the clip plays**

Run: `python3 site/build.py --offline --out _site && docker run --rm -v "$PWD/_site:/s:ro" zenika/alpine-chrome --no-sandbox --autoplay-policy=no-user-gesture-required --virtual-time-budget=4000 --dump-dom file:///s/index.html | grep -o 'clip clip--16x10 is-playing" data-slot="hero"'`
Expected: one match.

- [ ] **Step 4: Check reduced motion**

Run: the same command with `--force-prefers-reduced-motion`, piped to `grep -c '<source'`
Expected: `0` (no source added, the scene stays).

- [ ] **Step 5: Remove the fixture and run everything**

Run: `rm site/clips/hero.webm && rmdir site/clips; python3 -m unittest discover -s site -p 'test_*.py' -v && python3 site/build.py --offline --out _site && python3 site/check.py _site`
Expected: all pass; `git status` shows no `site/clips`.

- [ ] **Step 6: Commit**

```bash
git add site/app.js site/index.html site/home.css
git commit -s -m "Play the site's clips in view and open the tour in a dialog"
```

---

### Task 5: Document it and ship

**Files:**
- Modify: `CLAUDE.md` (the `site/` bullet: `base.css` for every page, `home.css` and `app.js` for the home page, `site/clips/NAME.webm|mp4` with the slot list in `build.py`'s `CLIPS` and its budgets, and that a slot without files shows its scene)
- Modify: `README.md` only if it links or describes the site's sections (check with `grep -n "sengu.io\|site/" README.md`)

- [ ] **Step 1: Update `CLAUDE.md` and, if needed, `README.md`**

- [ ] **Step 2: Full local run, as pages.yml runs it**

Run: `python3 -m unittest discover -s site -p 'test_*.py' -v && python3 site/build.py --out _site && python3 site/check.py _site`
Expected: all pass (online build: real release, real download buttons).

- [ ] **Step 3: Commit and push to main**

```bash
git add CLAUDE.md README.md
git commit -s -m "Document the site's frame, clip slots and budgets"
git fetch kairos-io main && git rebase kairos-io/main && git push kairos-io HEAD:main
```

- [ ] **Step 4: Watch the Pages run**

Run: `gh run list -R kairos-io/sengu --workflow pages.yml -L 1` then `gh run watch -R kairos-io/sengu <id> --exit-status`
Expected: success. Open https://sengu.io/ and https://sengu.io/guide/ and check the header, the hero and a guide page. A red run gets a follow-up push at once.
