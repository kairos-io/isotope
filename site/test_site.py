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


if __name__ == "__main__":
    unittest.main()
