#!/usr/bin/env python3
"""Stamp a self-built image's commit on its wallpaper.

An image that is not a release shows the commit it was built from on the
desktop, so its maintainer sees at a glance which build is running:

    build_wallpaper.py --sha "$(git rev-parse HEAD)" --mode night \\
        --ground GROUND.png --out OUTDIR [--stamp under-mark|corner]

writes OUTDIR/sengu-build-<sha12>-<mode>-<W>x<H>.png: GROUND with two lines of
text on it, "SELF-BUILT" in Inter and the first twelve digits of the commit in
JetBrains Mono, in the palette's dim and secondary text colours.

GROUND is the picture to write on. It is the brand background
(tools/gen-wallpaper.py, sengu-brand-<mode>-<W>x<H>) unless the release
artwork brings its own ground for self-built images; see README.md, "Release
artwork". --stamp says where the text goes: "under-mark" centres it under the
mark of the brand background, "corner" puts it at the lower right, for a
ground that has no mark in the middle.

The picture is a pure function of the ground, the arguments, the fonts in
fonts/ and the pinned Pillow: the same input writes the same bytes.
"""
import argparse
import importlib.util
import re
import sys
import tomllib
from pathlib import Path

from PIL import Image, ImageDraw, ImageFont

HERE = Path(__file__).resolve().parent
FONTS = HERE / "fonts"

# Sizes as shares of the picture's height.
SHA_SIZE, LABEL_SIZE, GAP, LINE_GAP = 0.0185, 0.0105, 0.045, 0.012
LABEL, LABEL_TRACKING = "SELF-BUILT", 0.14
CORNER_MARGIN = 0.045


def load_gen():
    """tools/gen-wallpaper.py, for the place of the mark on the brand ground.
    The Dockerfile copies it next to this file."""
    for path in (HERE / "gen-wallpaper.py", HERE.parent / "gen-wallpaper.py"):
        if path.exists():
            spec = importlib.util.spec_from_file_location("gen_wallpaper", path)
            mod = importlib.util.module_from_spec(spec)
            spec.loader.exec_module(mod)
            return mod
    sys.exit("build_wallpaper: tools/gen-wallpaper.py not found")


def palette(mode):
    for path in (HERE / "palette.toml", HERE.parent.parent / "theme" / "palette.toml"):
        if path.exists():
            with open(path, "rb") as f:
                return tomllib.load(f)[mode]
    sys.exit("build_wallpaper: theme/palette.toml not found")


def tracked(draw, xy, text, font, fill, tracking):
    """Draw text with letter spacing (a share of the font size); returns nothing."""
    x, y = xy
    for ch in text:
        draw.text((x, y), ch, font=font, fill=fill, anchor="ls")
        x += font.getlength(ch) + tracking * font.size


def tracked_width(text, font, tracking):
    return sum(font.getlength(ch) for ch in text) + tracking * font.size * (len(text) - 1)


def stamp(im, sha, mode, where):
    W, H = im.size
    P = palette(mode)
    sha12 = sha[:12]
    shown = " ".join(sha12[i:i + 4] for i in range(0, len(sha12), 4))
    mono = ImageFont.truetype(str(FONTS / "JetBrainsMono-Regular.ttf"), round(H * SHA_SIZE))
    caps = ImageFont.truetype(str(FONTS / "Inter-Medium.otf"), round(H * LABEL_SIZE))
    d = ImageDraw.Draw(im)
    sw, lw = mono.getlength(shown), tracked_width(LABEL, caps, LABEL_TRACKING)
    cap_h = -caps.getbbox("H", anchor="ls")[1]
    dig_h = -mono.getbbox("0", anchor="ls")[1]
    if where == "under-mark":
        gen = load_gen()
        k = H * gen.MARK_SHARE / gen.MARK_H
        bottom = H * gen.MARK_AT[1] + (gen.MARK_OPEN[3] + gen.MARK_STROKE / 2 - gen.MARK_C[1]) * k
        cx = W * gen.MARK_AT[0]
        label_y = round(bottom + H * GAP + cap_h)
        sha_y = round(label_y + H * LINE_GAP + dig_h)
        tracked(d, (round(cx - lw / 2), label_y), LABEL, caps, P["dim"], LABEL_TRACKING)
        d.text((round(cx - sw / 2), sha_y), shown, font=mono, fill=P["subtext"], anchor="ls")
    else:
        right, base = W - round(H * CORNER_MARGIN), H - round(H * CORNER_MARGIN)
        d.text((right - round(sw), base), shown, font=mono, fill=P["subtext"], anchor="ls")
        tracked(d, (right - round(lw), base - dig_h - round(H * LINE_GAP)), LABEL, caps, P["dim"], LABEL_TRACKING)
    return im


def main():
    ap = argparse.ArgumentParser(description=__doc__.split("\n")[0])
    ap.add_argument("--sha", required=True, help="the commit the image is built from")
    ap.add_argument("--mode", choices=("night", "day"), default="night")
    ap.add_argument("--ground", required=True, help="the picture to stamp, an 8-bit RGB PNG")
    ap.add_argument("--stamp", choices=("under-mark", "corner"), default="under-mark")
    ap.add_argument("--out", required=True, help="the directory to write into")
    a = ap.parse_args()
    if not re.fullmatch(r"[0-9a-f]{7,40}", a.sha):
        sys.exit("build_wallpaper: --sha is 7 to 40 lowercase hex digits")
    im = stamp(Image.open(a.ground).convert("RGB"), a.sha, a.mode, a.stamp)
    out = Path(a.out)
    out.mkdir(parents=True, exist_ok=True)
    path = out / f"sengu-build-{a.sha[:12]}-{a.mode}-{im.width}x{im.height}.png"
    im.save(path, format="PNG", optimize=False, compress_level=6)
    print(f"wrote {path} ({path.stat().st_size} bytes)")


if __name__ == "__main__":
    main()
