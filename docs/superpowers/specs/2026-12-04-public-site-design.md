# The public site: one operating system, shown moving

Status: design, direction picked (2026-12-04): A "Cinematic" with B's grid,
"v3" of the mock-ups. Not built.
Mock-ups: `.superpowers/brainstorm/*/content/homepage-a-plus-b-v3.html`
(local; the three first directions are `homepage-directions-v2.html`).

## Why

Sengu goes public. The product is far more finished than the site shows:
Sengu Desktop has its own motion (genie, spring, a magnifying dock that
bounces while an app starts), its own login and lock screens, its own theme,
menu, quick settings, welcome flow and system app. The site today shows three
still screenshots, two of them dialogs, and its copy is in the user guide's
strict plain English ("the system you use", "the previous system"), which
explains the mechanism before anyone wants the product. It reads careful, not
desirable.

The user's words: "this needs to feel like a really polished product, also
the website, and how we present it", and "Sengu is Sengu".

## The story (decided)

**Sengu is one operating system with its own identity**, not a distribution
that bundles parts. It has its own design, its own apps (Sengu System,
Sengu Welcome, the installer, the launcher) and its own way of updating.
COSMIC, sway, i3, niri, Hadron and Kairos are how it is built, not what it
is: they are named in "Under the hood" and the footer credits, never in a
headline, a hero or a clip's opening frame. This keeps the site's existing
rule (the default is "Sengu Desktop"; COSMIC is credited in the footer).

Three ideas, in this order:

1. **Make it yours.** Light or dark, a dock or a panel, windows that spring,
   fade or fold away like a genie, changed live with no logout. At the far
   end of it: even the way windows work (classic, tiling, scrolling), the same
   Sengu underneath. Honesty (decided in review): the motion and the live
   Look & feel page are Sengu Desktop's, so that sentence says "On Sengu
   Desktop" (the product's own name, not an upstream's); the styles get a
   separate sentence that does not say "live": "Prefer tiling or scrolling?
   Switch styles any time; your files and apps stay." The old "Want a different feel?" section is folded in
   here; the other styles are the deep end of personalisation, not a second
   pitch.
2. **It can't break.** Every update is one signed image; the system you had
   before is always one restart away; a recovery system stays from the day
   you installed.
3. **It stays out of your way.** Updates install themselves, apps come from
   Flathub, and one menu (Super+Esc) reaches everything.

Headline kept: **"Linux for people who have other hobbies."**
New subtitle (draft): *"A calm, beautiful operating system. It updates in one
piece, and it can always go back."*

## Goals

1. A visitor understands in one screen that Sengu is a finished, beautiful
   operating system, and sees it move before reading a paragraph.
2. Each of the three ideas has its own screen and its own short clip.
3. The long tail of features is visible without a wall of text.
4. The page stays honest: every claim is something that ships (CLAUDE.md:
   "keep the page's claims to what this file says ships").
5. The page works, and looks finished, before any footage exists (posters
   in every clip slot), so lane 1 does not wait for lane 3 (the videos).

## Non-goals

- The user guide (`site/guide/*.md`) keeps its plain-English rule and its
  look. Only the home page gets the new voice.
- `under-the-hood.md` keeps its content; it gets the new page frame only.
- The user guide pages get the new nav and footer too (one product, one
  frame; decided in review), with their content styles unchanged. So
  `style.css` splits into a shared base (palette, fonts, nav, footer, type)
  and a home-only sheet; `page.html` and `guide.html` load only the base.
- The videos themselves (lane 3, its own design). This design fixes the
  slots, their sizes and their fallbacks.
- The new launcher (lane 2, `2026-12-04-sengu-launcher-design.md`). The
  "One menu" section shows whatever the launcher is when the clips are shot.
- A blog, a news page, analytics, cookies, a newsletter form.

## Anti-goals

- A page that names COSMIC (or any upstream) above the fold, or reads as
  "four desktops to choose from".
- Marketing claims the product does not back ("the most secure", "fastest",
  "zero maintenance").
- Autoplaying video that a visitor who asked for less motion still gets, or
  that burns a phone's data plan before the visitor scrolls to it.
- A heavy page: no framework, no tracking, no third-party requests (fonts and
  media stay self-hosted, as today).
- Breaking the Pages contract: `extensions.json` at `https://sengu.io/extensions.json`,
  deployed only by `.github/workflows/pages.yml`.

## Approaches

1. **Rework the existing site in place (picked).** `site/index.html` and
   `site/style.css` are rewritten; `site/build.py` keeps building them with the
   palette from `theme/palette.toml`, the self-hosted fonts, the release's
   download buttons and the guide. No new toolchain; `site/check.py` and
   `site/test_guide.py` keep guarding the links and the guide.
2. **A static-site framework (Astro, Next export).** Nicer components, but it
   adds Node to the build, a second way to deploy and a risk to the
   `extensions.json` contract, for a single page. Rejected.
3. **A motion library (GSAP, Lottie) on top of 1.** Not needed: CSS (with
   `animation-timeline: view()` where supported) and one small
   IntersectionObserver in the existing `app.js` cover it, and degrade to
   static. Rejected as a dependency.

## The page (direction A + B, top to bottom)

Dark (the `[night]` palette), centred, keynote pacing: one idea per screen.

1. **Nav.** Mark and wordmark, Tour, Updates, Guide, GitHub, an amber
   Download pill. Sticky, translucent over the hero.
2. **Hero.** Eyebrow `Sengu <version> · free and open source` (version from
   the release, as `{{version_line}}` today). Headline, subtitle, two buttons:
   **Download Sengu** (amber, to `#download`) and **Watch the tour** (opens
   the tour clip in a dialog, or scrolls to section 1 when there is no tour
   clip yet). Under them, from B, one mono line:
   `v<ver> · amd64 · signed updates` (the ISO itself is checked with
   SHA-256, not signed, so "signed" alone under the button would overclaim;
   decided in review).
   Then the **hero clip**: a large 16:10 desktop video, tilted back a few
   degrees in perspective, with a soft amber glow behind it.
3. **01 · Make it yours.** Text left, clip right: the look changed live
   (light and dark, dock style, an effect). Then "Even the way windows work":
   three cards (Classic tiling, Tiling, Scrolling) each with a small diagram
   or a 3-second loop, and one line each. Named by what they do; the engines
   (i3, sway, niri) appear only in a small caption.
4. **02 · It can't break.** Clip or animation left, text right. Reuses the
   existing three-slot update animation, shortened, restyled to the new frame.
   Links to `guide/rollback.html`.
5. **03 · It stays out of your way.** Text left, clip right: Super+Esc,
   type, done; an app installing from Flathub.
6. **Built in, already working** (from B). A bento grid of six to eight
   cells, two or three with small clips, the rest with an icon or a key cap:
   Apps from Flathub, headphone codecs (AAC, aptX, LDAC, LC3), encryption with
   a recovery key, driverless printers, backups, try before you install, VPN,
   Bluetooth and Wi-Fi in Sengu System. Each cell links to its guide page.
   Only features in CLAUDE.md's feature table.
7. **Download.** Kept from today's page (the recommended Sengu Desktop button,
   the other styles, the server and agent editions, Trusted Boot), restyled.
   `{{downloads_state}}` and the build's offline fallback stay.
8. **Closing band** (from B): "Install it once." / "Then get back to your
   other hobbies." and the Download button.
9. **Under the hood** teaser and **footer** with the credits (COSMIC, Hadron,
   Kairos, the licences), as today.

## Clip slots

Every clip slot is one component:

```html
<figure class="clip clip--16x10">
  <video muted loop playsinline preload="none" data-src-webm="clips/NAME.webm" data-src-mp4="clips/NAME.mp4"></video>
  <figcaption class="visually-hidden">What the clip shows, in one sentence.</figcaption>
</figure>
```

- `app.js` (new: the page has no script today; `build.py` copies it and
  `check.py` checks it) sets the sources and plays a clip when it scrolls into view
  (IntersectionObserver), pauses it when it leaves, and never loads one when
  `prefers-reduced-motion: reduce` or `navigator.connection.saveData` is set:
  the poster stays.
- A clip whose files do not exist yet ships with only its poster (the build
  leaves out the `data-src-*` attributes when `site/clips/NAME.webm` is
  missing), so the page is complete before lane 3.
- Posters (decided in review): no `poster` attribute. Each slot is a CSS
  desktop scene (bar, wallpaper glow, dock) with the golden screenshot
  (`cmd/*/testdata/*.png`, copied by the build as today) as an
  `<img loading="lazy">` inside it, as in the mock-up; the `<video>` sits
  over the scene and fades in once it plays. Below-the-fold images are lazy
  and do not count toward the 400 KB first-load budget; the hero's do.
- Slots and shapes (lane 3 films to these): `hero` 16:10, about 10 s;
  `make-it-yours` 16:10, 8-12 s; `styles-{classic,tiling,scrolling}` 4:3,
  3-4 s; `cant-break` 16:10, 8 s or the CSS animation; `one-menu` 16:10,
  6-8 s; two or three bento cells 16:10, 4-6 s; `tour` 16:9, 45-60 s, in the
  dialog only.
- Budget: hero at most 3 MB WebM (VP9) plus an MP4 (H.264) fallback; others
  at most 1.5 MB; posters JPEG at most 150 KB. Clips live in `site/clips/` in
  the repository only if the total stays under 25 MB; otherwise they are
  attached to a GitHub release and fetched by `build.py` like the fonts.
  (Builder's call once the footage exists; see "Left to the builder".)

## Voice

The home page gets its own register: short, warm, confident sentences;
second person; concrete nouns ("your files", "one restart"); no jargon above
the fold ("image", "musl", "sysext" stay in Under the hood). Still no claim
the product does not back, and still no em-dash heavy marketing prose.
The user guide keeps ASD-STE100.

## Constraints

- `site/build.py`: pure Python stdlib; it fills `{{placeholders}}` in
  `index.html` and fails on unfilled ones; it writes the palette as CSS
  custom properties. New placeholders (clip sources) are filled there.
- `site/check.py`: every local link and fragment resolves; the home page links
  `guide/`. Clip and poster paths must be added to what it checks.
- Pages deploy only through `pages.yml`.
- Fonts: Urbanist SemiBold (headings, wordmark), Inter, JetBrains Mono, all
  self-hosted, as today.
- Accessibility: every clip has a text equivalent; the page reads in order
  without CSS; contrast passes the palette's floors; focus is visible; the
  tour dialog traps focus and closes on Escape.
- Performance: no layout shift (clip slots have fixed aspect ratios); videos
  `preload="none"`; the page without clips under 400 KB transferred.

## Left to the builder

- Exact copy beyond the headline, subtitle and section titles above, within
  the voice rules; the user reviews it in the PR.
- The perspective tilt, glow and scroll motion, tuned by eye.
- Whether clips are in the repo or fetched from a release (by total size).
- The responsive layout below 900 px (chapters stack text over clip; the grid
  goes to two columns, then one).
