#!/usr/bin/env python3
"""Draw the Sengu brand backgrounds from theme/palette.toml.

"brand": the Sengu mark (docs/assets/sengu-mark.svg: two slots under a line,
one filled) in the middle of the brand ground, and nothing else. It is the
desktop wallpaper of a release until the release has artwork of its own (see
tools/wallpapers/README.md, "Release artwork"), and the ground a self-built
image stamps its commit on. The ground is the GRUB background's recipe: a
vertical base -> crust gradient with a faint amber warmth above the frame, a
light vignette, and triangular dithering, so the dark gradient does not band
on 8-bit panels. The "plain" variant is the same ground without the mark, for
the lock and login screens.

The image is a pure function of the palette, the variant and the size: the
dither noise comes from a fixed seed, and the PNG has no timestamp, so two
runs write the same bytes. The Dockerfile runs this at build time (stdlib
only, no network), so an edit to theme/palette.toml reaches the wallpapers
too.

    gen-wallpaper.py OUTDIR NAME...

NAME is sengu-{brand|plain}-{night|day}-WIDTHxHEIGHT; each is written to
OUTDIR/NAME.png. For example:

    python3 tools/gen-wallpaper.py /tmp/wp sengu-brand-night-1920x1080

    gen-wallpaper.py --blur SRC.png OUT.png

writes a soft copy of a wallpaper for the COSMIC login screen (the greeter
patch in patches/cosmic/cosmic-greeter shows it behind the clock and the
password field): a Gaussian blur of radius (sigma) BLUR_SIGMA pixels at
3840x2160, scaled with the picture, at a quarter of SRC's size. It is made
cheaply, still with the stdlib only: SRC is averaged down by BLUR_STEP, blurred
there with three box passes (a close match to a Gaussian), scaled up to the
output size bilinearly and dithered. SRC is an 8-bit RGB or RGBA PNG without
interlacing, which is what the committed wallpapers and the generators write.
"""
import math
import re
import struct
import sys
import tomllib
import zlib
from pathlib import Path

PALETTE = Path(__file__).resolve().parent.parent / "theme" / "palette.toml"
NAME = re.compile(r"sengu-(brand|plain)-(night|day)-([1-9][0-9]{2,4})x([1-9][0-9]{2,4})")
# The mark is brand, not theme: it takes the palette's brand roles and never
# the theme accent.


def rgb(h):
    return tuple(int(h[i:i + 2], 16) for i in (1, 3, 5))


def mix(a, b, t):
    return tuple(a[i] + (b[i] - a[i]) * t for i in range(3))


def write_png(path, w, h, rows):
    def chunk(t, d):
        c = struct.pack(">I", len(d)) + t + d
        return c + struct.pack(">I", zlib.crc32(t + d) & 0xFFFFFFFF)
    raw = bytearray()
    for r in rows:
        raw += b"\x00" + r
    with open(path, "wb") as f:
        f.write(b"\x89PNG\r\n\x1a\n")
        f.write(chunk(b"IHDR", struct.pack(">IIBBBBB", w, h, 8, 2, 0, 0, 0)))
        f.write(chunk(b"IDAT", zlib.compress(bytes(raw), 6)))
        f.write(chunk(b"IEND", b""))


def read_png(path):
    """Width, height and rows of RGB bytes of an 8-bit, non-interlaced RGB or
    RGBA PNG (alpha is dropped)."""
    data = Path(path).read_bytes()
    if data[:8] != b"\x89PNG\r\n\x1a\n":
        raise ValueError(f"{path}: not a PNG")
    pos, idat, hdr = 8, [], None
    while pos < len(data):
        n, = struct.unpack(">I", data[pos:pos + 4])
        t, c = data[pos + 4:pos + 8], data[pos + 8:pos + 8 + n]
        pos += 12 + n
        if t == b"IHDR":
            hdr = struct.unpack(">IIBBBBB", c)
        elif t == b"IDAT":
            idat.append(c)
        elif t == b"IEND":
            break
    if hdr is None:
        raise ValueError(f"{path}: no IHDR")
    w, h, depth, ctype, _, _, interlace = hdr
    if depth != 8 or ctype not in (2, 6) or interlace:
        raise ValueError(f"{path}: only 8-bit RGB/RGBA PNGs without interlacing are read")
    bpp = 3 if ctype == 2 else 4
    raw = zlib.decompress(b"".join(idat))
    stride = w * bpp
    prev = bytearray(stride)
    rows = []
    for y in range(h):
        f = raw[y * (stride + 1)]
        cur = bytearray(raw[y * (stride + 1) + 1:(y + 1) * (stride + 1)])
        if f == 1:
            for i in range(bpp, stride):
                cur[i] = (cur[i] + cur[i - bpp]) & 0xFF
        elif f == 2:
            cur = bytearray((a + b) & 0xFF for a, b in zip(cur, prev))
        elif f == 3:
            for i in range(bpp):
                cur[i] = (cur[i] + (prev[i] >> 1)) & 0xFF
            for i in range(bpp, stride):
                cur[i] = (cur[i] + ((cur[i - bpp] + prev[i]) >> 1)) & 0xFF
        elif f == 4:
            for i in range(bpp):
                cur[i] = (cur[i] + prev[i]) & 0xFF
            for i in range(bpp, stride):
                a, b, c = cur[i - bpp], prev[i], prev[i - bpp]
                p = a + b - c
                pa, pb, pc = abs(p - a), abs(p - b), abs(p - c)
                cur[i] = (cur[i] + (a if pa <= pb and pa <= pc else (b if pb <= pc else c))) & 0xFF
        elif f != 0:
            raise ValueError(f"{path}: bad filter {f} on row {y}")
        rows.append(bytes(cur) if bpp == 3 else bytes(b for i, b in enumerate(cur) if i % 4 != 3))
        prev = cur
    return w, h, rows


# The login screen's blur: sigma in pixels at 3840x2160 (scaled with the
# picture's height), the averaging step before the blur, and the output scale.
BLUR_SIGMA = 40.0
BLUR_STEP = 8
BLUR_OUT = 4


def box_blur(plane, w, h, r):
    """One box pass of radius r over a w x h plane of floats, rows then
    columns, the edges clamped."""
    n = 2 * r + 1
    out = [0.0] * (w * h)
    for y in range(h):
        o = y * w
        acc = sum(plane[o + min(max(x, 0), w - 1)] for x in range(-r, r + 1))
        for x in range(w):
            out[o + x] = acc / n
            acc += plane[o + min(x + r + 1, w - 1)] - plane[o + max(x - r, 0)]
    res = [0.0] * (w * h)
    for x in range(w):
        acc = sum(out[min(max(y, 0), h - 1) * w + x] for y in range(-r, r + 1))
        for y in range(h):
            res[y * w + x] = acc / n
            acc += out[min(y + r + 1, h - 1) * w + x] - out[max(y - r, 0) * w + x]
    return res


def blur_rows(w, h, rows):
    """The login screen's soft copy of a picture: (width, height, rows)."""
    step = BLUR_STEP
    sw, sh = max(1, w // step), max(1, h // step)
    planes = [[0.0] * (sw * sh) for _ in range(3)]
    k = 1.0 / (step * step)
    for sy in range(sh):
        sums = [[0] * sw for _ in range(3)]
        for y in range(sy * step, sy * step + step):
            row = rows[min(y, h - 1)]
            for c in range(3):
                ch = row[c::3]
                s = sums[c]
                for sx in range(sw):
                    s[sx] += sum(ch[sx * step:sx * step + step])
        for c in range(3):
            o = sy * sw
            pl, s = planes[c], sums[c]
            for sx in range(sw):
                pl[o + sx] = s[sx] * k
    # Three box passes of radius r approximate a Gaussian of sigma
    # sqrt(r * (r + 1)) (the variance of one pass is ((2r+1)^2 - 1) / 12).
    sigma = BLUR_SIGMA * h / 2160.0 / step
    r = max(1, round((math.sqrt(4 * sigma * sigma + 1) - 1) / 2))
    for c in range(3):
        for _ in range(3):
            planes[c] = box_blur(planes[c], sw, sh, r)
    ow, oh = max(1, w // BLUR_OUT), max(1, h // BLUR_OUT)
    fx, fy = sw / ow, sh / oh
    xs = []
    for x in range(ow):
        u = min(max((x + 0.5) * fx - 0.5, 0.0), sw - 1.0)
        x0 = min(int(u), sw - 2) if sw > 1 else 0
        xs.append((x0, min(x0 + 1, sw - 1), u - x0))
    seed = 0x9E3779B9
    out = []
    for y in range(oh):
        v = min(max((y + 0.5) * fy - 0.5, 0.0), sh - 1.0)
        y0 = min(int(v), sh - 2) if sh > 1 else 0
        y1, ty = min(y0 + 1, sh - 1), v - y0
        row = bytearray(ow * 3)
        for c in range(3):
            pl = planes[c]
            a, b = y0 * sw, y1 * sw
            for x, (x0, x1, tx) in enumerate(xs):
                top = pl[a + x0] + (pl[a + x1] - pl[a + x0]) * tx
                bot = pl[b + x0] + (pl[b + x1] - pl[b + x0]) * tx
                seed = (seed * 1103515245 + 12345) & 0x7FFFFFFF
                n = ((seed >> 8) & 0xFF) / 255.0 - ((seed >> 16) & 0xFF) / 255.0
                row[x * 3 + c] = max(0, min(255, int(top + (bot - top) * ty + n * 0.75 + 0.5)))
        out.append(bytes(row))
    return ow, oh, out


# The Sengu mark in docs/assets/sengu-mark.svg's 100 box: the line, the filled
# slot, and the open slot, whose outline is MARK_STROKE wide and centred on
# its rectangle. The shapes are centred on MARK_C and MARK_H high.
MARK_LINE = (8, 18, 92, 22)
MARK_FILLED = (8, 30, 46, 68)
MARK_OPEN = (54, 30, 92, 68)
MARK_STROKE = 4
MARK_C, MARK_H = (51, 44), 52
# The mark's height as a share of the picture's, and where its centre is.
MARK_SHARE, MARK_AT = 0.10, (0.5, 0.47)


def mark_rects(W, H):
    """The mark as pixel rectangles (x0, y0, x1, y1, tone), edges on whole
    pixels so it is sharp at any size. Tone 0 is the ink (the line and the
    open slot), 1 the filled slot."""
    k = H * MARK_SHARE / MARK_H
    ox, oy = W * MARK_AT[0] - MARK_C[0] * k, H * MARK_AT[1] - MARK_C[1] * k
    X = lambda v: int(math.floor(ox + v * k + 0.5))
    Y = lambda v: int(math.floor(oy + v * k + 0.5))
    th = max(1, int(math.floor(MARK_STROKE * k + 0.5)))
    ly = Y(20) - th // 2
    rects = [(X(MARK_LINE[0]), ly, X(MARK_LINE[2]), ly + th, 0),
             (X(MARK_FILLED[0]), Y(MARK_FILLED[1]), X(MARK_FILLED[2]), Y(MARK_FILLED[3]), 1)]
    x0, x1 = X(MARK_OPEN[0]) - th // 2, X(MARK_OPEN[2]) - th // 2 + th
    y0, y1 = Y(MARK_OPEN[1]) - th // 2, Y(MARK_OPEN[3]) - th // 2 + th
    rects += [(x0, y0, x1, y0 + th, 0), (x0, y1 - th, x1, y1, 0),
              (x0, y0 + th, x0 + th, y1 - th, 0), (x1 - th, y0 + th, x1, y1 - th, 0)]
    return rects


def mark_tones(P, mode):
    """(ink, fill) of the mark for a mode's palette: cream and amber at night;
    on day, ink for the line and the open slot, and the same amber."""
    return (rgb(P["brand_glow"]), rgb(P["brand"] if mode == "night" else P["brand_deep"]))


def draw(P, mode, W, H, plain):
    """Rows of RGB bytes."""
    night = mode == "night"
    top, bot = rgb(P["base"]), rgb(P["crust"])
    acc = rgb(P["brand"])
    glow_k = 0.05 if night else 0.03
    vig = 0.10 if night else 0.02
    gcx, gcy, grad = W * 0.5, -H * 0.15, H * 0.95
    tones = mark_tones(P, mode)
    by_row = {}
    if not plain:
        for x0, y0, x1, y1, tone in mark_rects(W, H):
            for y in range(max(0, y0), min(H, y1)):
                by_row.setdefault(y, []).append((max(0, x0), min(W, x1), bytes(tones[tone])))
    seed = 0x9E3779B9
    rows = []
    for y in range(H):
        ty = y / (H - 1)
        r0, g0, b0 = mix(top, bot, ty)
        row = bytearray(W * 3)
        dy2 = (y - gcy) ** 2
        vy = (ty - 0.5) * 2
        for x in range(W):
            r, g, b = r0, g0, b0
            dx = x - gcx
            k = 1.0 - math.sqrt(dx * dx + dy2) / grad
            if k > 0:
                k = k * k * glow_k
                r += (acc[0] - r) * k; g += (acc[1] - g) * k; b += (acc[2] - b) * k
            vx = (x / W - 0.5) * 2
            v = 1 - (vx * vx + vy * vy) * vig
            # dither: +/- 0.75 LSB triangular noise from a fixed-seed LCG
            seed = (seed * 1103515245 + 12345) & 0x7FFFFFFF
            n = (((seed >> 8) & 0xFF) - ((seed >> 16) & 0xFF)) / 255.0 * 0.75 + 0.5
            i = x * 3
            row[i] = max(0, min(255, int(r * v + n)))
            row[i + 1] = max(0, min(255, int(g * v + n)))
            row[i + 2] = max(0, min(255, int(b * v + n)))
        for x0, x1, col in by_row.get(y, ()):
            row[x0 * 3:x1 * 3] = col * (x1 - x0)
        rows.append(bytes(row))
    return rows


def main():
    if len(sys.argv) >= 2 and sys.argv[1] == "--blur":
        if len(sys.argv) != 4:
            sys.exit("usage: gen-wallpaper.py --blur SRC.png OUT.png")
        w, h, rows = blur_rows(*read_png(sys.argv[2]))
        out = Path(sys.argv[3])
        out.parent.mkdir(parents=True, exist_ok=True)
        write_png(out, w, h, rows)
        print(f"wrote {out} ({w}x{h}, {out.stat().st_size} bytes)")
        return
    if len(sys.argv) < 3:
        sys.exit("usage: gen-wallpaper.py OUTDIR sengu-{brand|plain}-{night|day}-WIDTHxHEIGHT...")
    out = Path(sys.argv[1])
    with open(PALETTE, "rb") as f:
        pal = tomllib.load(f)
    jobs = []
    for name in sys.argv[2:]:
        m = NAME.fullmatch(name)
        if not m:
            sys.exit(f"gen-wallpaper: {name!r} is not sengu-{{brand|plain}}-{{night|day}}-WIDTHxHEIGHT")
        jobs.append((name, m.group(1) == "plain", m.group(2), int(m.group(3)), int(m.group(4))))
    out.mkdir(parents=True, exist_ok=True)
    for name, plain, mode, w, h in jobs:
        path = out / f"{name}.png"
        write_png(path, w, h, draw(pal[mode], mode, w, h, plain))
        print(f"wrote {path} ({path.stat().st_size} bytes)")


if __name__ == "__main__":
    main()
