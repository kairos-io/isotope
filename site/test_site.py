"""Tests for the home page's clip slots, hero lines and clip checks.

    python3 -m unittest discover -s site -p 'test_*.py'
"""

import os
import re
import subprocess
import sys
import tempfile
import unittest

sys.path.insert(0, os.path.dirname(os.path.abspath(__file__)))

import build  # noqa: E402
import check  # noqa: E402

MIB = 1024 * 1024
HERE = os.path.dirname(os.path.abspath(__file__))
# "signed" always says what is signed: updates, an image, or "by the project".
SIGNED_BARE = r"\bsigned\b(?! (updates|images?|by the project))"


def touch(d, name, size=10):
    with open(os.path.join(d, name), "wb") as f:
        f.write(b"\0" * size)


class Clips(unittest.TestCase):
    def setUp(self):
        self._tmp = tempfile.TemporaryDirectory()
        self.d = self._tmp.name
        self.addCleanup(self._tmp.cleanup)

    def test_render_clips_none(self):
        page = '<video data-clip="hero"></video>'
        self.assertEqual(build.render_clips(page, "/nonexistent"), page)

    def test_render_clips_both(self):
        touch(self.d, "hero.webm")
        touch(self.d, "hero.mp4")
        out = build.render_clips('<video data-clip="hero"></video>', self.d)
        self.assertIn('data-src-webm="clips/hero.webm"', out)
        self.assertIn('data-src-mp4="clips/hero.mp4"', out)

    def test_render_clips_webm_only(self):
        touch(self.d, "one-menu.webm")
        out = build.render_clips('<video data-clip="one-menu"></video>', self.d)
        self.assertIn('data-src-webm="clips/one-menu.webm"', out)
        self.assertNotIn("data-src-mp4", out)

    def test_render_clips_unknown_slot(self):
        with self.assertRaises(SystemExit):
            build.render_clips('<video data-clip="nope"></video>', self.d)

    def test_clip_budget_over(self):
        touch(self.d, "hero.webm", 3 * MIB + 1)
        problems = build.clip_budget_problems(self.d)
        self.assertEqual(len(problems), 1)
        self.assertIn("hero.webm", problems[0])

    def test_clip_budget_stray_file(self):
        touch(self.d, "extra.webm")
        self.assertIn("extra.webm", build.clip_budget_problems(self.d)[0])

    def test_clip_budget_ok(self):
        touch(self.d, "one-menu.webm", MIB)
        self.assertEqual(build.clip_budget_problems(self.d), [])

    def test_clip_files_skip_dotfiles_and_dirs(self):
        touch(self.d, "hero.webm")
        touch(self.d, "hero.mp4")
        touch(self.d, ".DS_Store")
        touch(self.d, "notes.txt")
        os.mkdir(os.path.join(self.d, "raw"))
        self.assertEqual(build.clip_files(self.d), ["hero.mp4", "hero.webm"])
        self.assertEqual(build.clip_budget_problems(self.d), [])

    def test_clip_budget_missing_dir(self):
        self.assertEqual(build.clip_budget_problems("/nonexistent"), [])

    def test_clip_budget_total(self):
        for name in ("hero", "tour"):
            touch(self.d, name + ".webm", 3 * MIB)
        for name in ("make-it-yours", "styles-classic", "styles-tiling", "styles-scrolling",
                     "cant-break", "one-menu", "bento-apps", "bento-live", "bento-system"):
            touch(self.d, name + ".webm", int(1.5 * MIB))
            touch(self.d, name + ".mp4", int(1.5 * MIB))
        touch(self.d, "tour.mp4", 12 * MIB)
        problems = build.clip_budget_problems(self.d)
        self.assertEqual(len(problems), 1)
        self.assertIn("release asset", problems[0])


class Hero(unittest.TestCase):
    def test_hero_lines_release(self):
        self.assertEqual(build.hero_lines({"tag_name": "v1.2.0"}),
                         ("Sengu v1.2.0 · free and open source", "v1.2.0 · amd64 · signed updates"))

    def test_hero_lines_offline(self):
        self.assertEqual(build.hero_lines(None), ("Free and open source", "amd64 · signed updates"))


class CheckClips(unittest.TestCase):
    def test_check_catches_missing_wired_clip(self):
        with tempfile.TemporaryDirectory() as d:
            with open(os.path.join(d, "index.html"), "w") as f:
                f.write('<video data-src-webm="clips/hero.webm"></video>')
            problems, _, _ = check.check(d, False, False)
            self.assertTrue(any("clips/hero.webm" in p for p in problems))


class Frame(unittest.TestCase):
    """The header and footer every page shares, and where the CSS lives."""

    @classmethod
    def setUpClass(cls):
        cls._tmp = tempfile.TemporaryDirectory()
        cls.DIR = cls._tmp.name
        subprocess.run(
            [sys.executable, os.path.join(os.path.dirname(os.path.abspath(__file__)), "build.py"),
             "--offline", "--out", cls.DIR],
            check=True, capture_output=True)

        def read(*p):
            with open(os.path.join(cls.DIR, *p)) as f:
                return f.read()
        cls.home = read("index.html")
        cls.page = read("under-the-hood.html")
        cls.guide_index = read("guide", "index.html")

    @classmethod
    def tearDownClass(cls):
        cls._tmp.cleanup()

    def test_every_page_has_the_same_nav(self):
        def labels(html):
            nav = re.findall(r'<ul class="nav">(.*?)</ul>', html, re.S)[0]
            return re.findall(r">([^<]+)</a>", nav)
        texts = [labels(p) for p in (self.home, self.page, self.guide_index)]
        self.assertEqual(texts[0], ["Tour", "Updates", "User guide", "GitHub", "Download"])
        self.assertEqual(texts[0], texts[1])
        self.assertEqual(texts[0], texts[2])

    def test_footer_credits_on_every_page(self):
        for html in (self.home, self.page, self.guide_index):
            self.assertIn('href="https://system76.com/cosmic"', html.split("<footer")[1])

    def test_guide_rules_kept(self):
        with open(os.path.join(self.DIR, "site.css")) as f:
            css = f.read()
        for sel in (".guide-nav", ".prose", ".guide-pn", ".guide-toc"):
            self.assertIn(sel, css)
        self.assertNotIn(".hero", css)  # home-only rules left site.css

    def test_home_css_only_on_home(self):
        self.assertIn('href="home.css"', self.home)
        self.assertNotIn("home.css", self.page)
        self.assertNotIn("home.css", self.guide_index)

    def test_term_mobile_override_follows_base_rule(self):
        # Equal specificity: the later rule wins, so the 520px override
        # must come after the base .term rule or it never applies.
        with open(os.path.join(os.path.dirname(os.path.abspath(__file__)), "base.css")) as f:
            css = re.sub(r"/\*.*?\*/", "", f.read(), flags=re.S)
        base = re.search(r"(?m)^\.term\s*\{", css)
        over = re.search(r"(?m)^[ \t]+\.term\s*\{[^}]*font-size", css)
        self.assertIsNotNone(base)
        self.assertIsNotNone(over)
        self.assertGreater(over.start(), base.start())


    # --- the home page (Task 3) ---

    def test_home_sections(self):
        for i in ("top", "make-it-yours", "updates", "one-menu", "built-in", "download", "inside"):
            self.assertIn(f'id="{i}"', self.home)

    def test_no_upstream_above_inside(self):
        above = self.home.split('id="inside"')[0]
        for name in ("COSMIC", "cosmic", "Hadron", "Kairos"):
            self.assertNotIn(name, above)

    def test_signed_is_qualified(self):
        text = re.sub(r"<[^>]+>", " ", self.home)
        self.assertNotRegex(text, SIGNED_BARE)

    def test_every_slot_is_complete(self):
        slots = re.findall(r'<figure class="clip[^"]*" data-slot="([a-z-]+)">(.*?)</figure>', self.home, re.S)
        self.assertEqual({s for s, _ in slots}, set(build.CLIPS) - {"tour"})
        for name, body in slots:
            self.assertIn('class="scene"', body)
            self.assertIn("figcaption", body)
            self.assertIn(f'data-clip="{name}"', body)

    def test_home_without_js(self):
        self.assertRegex(self.home, r'href="#make-it-yours"[^>]*data-tour')
        # A clip loads only through app.js: without it no video has a src,
        # nothing downloads and each slot keeps its drawn scene.
        self.assertNotRegex(self.home, r'<video[^>]*\ssrc=')
        self.assertNotIn("<source", self.home)

    def test_first_load_budget(self):
        eager = [m for m in re.findall(r'<img [^>]*>', self.home) if 'loading="lazy"' not in m]
        size = sum(os.path.getsize(os.path.join(self.DIR, f)) for f in ("index.html", "site.css", "home.css", "app.js"))
        size += sum(os.path.getsize(os.path.join(self.DIR, re.search(r'src="([^"]+)"', m)[1])) for m in eager)
        self.assertLess(size, 400_000)

    def test_hero_placeholders_filled(self):
        eyebrow = re.search(r'<p class="eyebrow">(.*?)</p>', self.home, re.S)[1]
        meta = re.search(r'<p class="hero-meta">(.*?)</p>', self.home, re.S)[1]
        for text in (eyebrow, meta):
            self.assertNotIn("{{", text)
            self.assertNotIn("}}", text)
            self.assertNotRegex(text, r"(^|\s)v\s*·|·\s*·|^\s*·|·\s*$")
            self.assertTrue(text.strip())
        self.assertEqual(meta, "amd64 · signed updates")
        self.assertNotRegex(self.home, r"\{\{[a-z_]+\}\}")


class ReleaseBuild(unittest.TestCase):
    """The same guards on a page built from a release (--release-json), which
    adds the download buttons and the Trusted Boot text the offline page lacks."""

    @classmethod
    def setUpClass(cls):
        cls._tmp = tempfile.TemporaryDirectory()
        subprocess.run(
            [sys.executable, os.path.join(HERE, "build.py"), "--offline",
             "--release-json", os.path.join(HERE, "testdata", "release.json"), "--out", cls._tmp.name],
            check=True, capture_output=True)
        with open(os.path.join(cls._tmp.name, "index.html")) as f:
            cls.home = f.read()

    @classmethod
    def tearDownClass(cls):
        cls._tmp.cleanup()

    def test_built_from_the_release(self):
        self.assertIn("sengu-cosmic-v1.2.0-amd64.iso", self.home)
        self.assertIn("Trusted Boot edition", self.home)
        self.assertNotRegex(self.home, r"\{\{[a-z_]+\}\}")

    def test_no_upstream_above_inside(self):
        above = self.home.split('id="inside"')[0]
        # An ISO's file name is the release's own and says what it is.
        above = re.sub(r"sengu-[a-z0-9.-]+-amd64\.iso(\.sha256)?", "", above)
        above = re.sub(r"(href|src|data-[a-z-]+|title)=\"[^\"]*\"", "", above)
        for name in ("COSMIC", "cosmic", "Hadron", "Kairos"):
            self.assertNotIn(name, above)
        self.assertNotIn("Sengu Sengu", above)

    def test_signed_is_qualified(self):
        text = re.sub(r"<[^>]+>", " ", self.home)
        self.assertNotRegex(text, SIGNED_BARE)


class MotionControl(unittest.TestCase):
    """The page-level pause (WCAG 2.2.2) and the MP4-only clip."""

    @classmethod
    def setUpClass(cls):
        with open(os.path.join(HERE, "index.html")) as f:
            cls.html = f.read()
        with open(os.path.join(HERE, "app.js")) as f:
            cls.js = f.read()

    def test_toggle_is_hidden_until_js(self):
        tag = re.search(r'<button class="motion-toggle"[^>]*>', self.html)[0]
        self.assertRegex(tag, r"\bhidden\b")
        self.assertIn('aria-pressed="false"', tag)
        self.assertIn('type="button"', tag)

    def test_state_spans_use_hidden_not_css(self):
        self.assertRegex(self.html, r'<span class="when-paused" hidden>')
        self.assertRegex(self.html, r'<span class="mt-play" hidden>')

    def test_js_remembers_pause_and_stops_new_clips(self):
        self.assertIn("localStorage", self.js)
        self.assertIn("aria-pressed", self.js)
        self.assertIn("if (!paused) play(v)", self.js)
        self.assertIn("toggle.hidden = false", self.js)

    def test_js_takes_either_source(self):
        self.assertIn("hasSource", self.js)
        self.assertIn('[["webm", "video/webm"], ["mp4", "video/mp4"]]', self.js)
        self.assertNotIn('clip-video[data-src-webm]', self.js)
        self.assertNotIn('hasAttribute("data-src-webm")', self.js)

    def test_mp4_only_slot_is_wired(self):
        with tempfile.TemporaryDirectory() as d:
            touch(d, "hero.mp4")
            out = build.render_clips('<video data-clip="hero"></video>', d)
        self.assertIn('data-src-mp4="clips/hero.mp4"', out)
        self.assertNotIn("data-src-webm", out)

    def test_network_picture_hides_the_firewall(self):
        src = os.path.join(HERE, "img", "system-network.png")
        self.assertTrue(os.path.isfile(src))
        self.assertNotIn("system-network", " ".join(dst for _, dst in build.SCREENSHOTS))
        with open(src, "rb") as f:
            head = f.read(24)
        h = int.from_bytes(head[20:24], "big")
        self.assertLess(h, 440)  # ends above the Firewall heading (y 438 in the golden)

    def test_nav_is_sticky(self):
        with open(os.path.join(HERE, "base.css")) as f:
            css = re.sub(r"/\*.*?\*/", "", f.read(), flags=re.S)
        self.assertRegex(re.search(r"(?m)^\.top\s*\{[^}]*\}", css)[0], r"position:\s*sticky")

    def test_band_rule_is_home_only(self):
        with open(os.path.join(HERE, "base.css")) as f:
            self.assertNotIn(".band h2::before", f.read())
        with open(os.path.join(HERE, "home.css")) as f:
            self.assertIn(".band h2::before", f.read())


if __name__ == "__main__":
    unittest.main()
