#!/usr/bin/env python3
"""Build Sengu's website into a directory (default: _site).

    python3 site/build.py [--out DIR] [--offline] [--release-json FILE]

What it does:

- Writes the [night] roles of theme/palette.toml as CSS custom properties,
  so the page has the desktop's colours and cannot drift from them.
- Self-hosts the fonts the GUI tools use (pkg/guikit/fonts): Urbanist from the
  tree, Inter and JetBrains Mono as woff2 from the release zips the Dockerfile
  pins (same version and SHA-256). When that download fails, it uses the TTFs
  in pkg/guikit/fonts instead. The licences are copied next to them.
- Copies the GUI screenshot goldens it shows from cmd/*/testdata, and the
  pictures made for the site alone from site/img.
- Renders the user guide, site/guide/*.md, into guide/ (site/guide.py), and
  site/under-the-hood.md into under-the-hood.html with the same renderer.
- Copies the home page's script and styles (app.js, home.css) and its video
  clips (site/clips/*.webm and *.mp4, checked against the byte limits in
  CLIPS), and wires each data-clip="NAME" element to the files that exist
  (render_clips).
- Reads the latest GitHub release and its build manifests
  (scripts/release-manifest.sh) and renders one download button per ISO.
  The first one, Sengu Desktop (the COSMIC image) for PCs and laptops, is the
  page's recommended download. Without the API (--offline, no network, rate limit), every button
  links to the release page instead, and the build still succeeds.

Only the Python standard library. GITHUB_TOKEN (or GH_TOKEN), when set, is sent
to the GitHub API. GITHUB_REPOSITORY overrides the repository.
"""

import argparse
import datetime
import hashlib
import html
import io
import json
import os
import re
import shutil
import sys
import tomllib
import urllib.error
import urllib.request
import zipfile

import guide

SITE = os.path.dirname(os.path.abspath(__file__))
ROOT = os.path.dirname(SITE)
REPO = os.environ.get("GITHUB_REPOSITORY", "kairos-io/sengu")
REPO_URL = f"https://github.com/{REPO}"
LATEST_URL = f"{REPO_URL}/releases/latest"

# The download matrix: rows in the README's order.
# The first one is the product, Sengu Desktop. It is built on COSMIC, and its
# files and images keep that name; the page does not ask a visitor to learn it.
DESKTOPS = [
    ("cosmic", "Desktop"),
    ("niri", "niri"),
    ("sway", "Sway"),
    ("i3", "i3"),
]
ISO_NAME = re.compile(
    r"^sengu-(?P<flavor>sway|i3|niri|cosmic|server)(?P<vm>-vm)?(?P<uki>-uki)?-(?P<tag>v[^/]+)-amd64\.iso$"
)
# The Trusted Boot edition (docs/TRUSTED_BOOT_KEYS.md): one ISO per desktop on
# the full line and one for the server, published when the release has them.
TRUSTED = DESKTOPS + [("server", "Server")]

# Screenshots the page shows: (source in the tree, published name).
SCREENSHOTS = [
    ("cmd/sengu-system/testdata/look-effects.png", "img/look-effects.png"),
    ("cmd/sengu-system/testdata/apps-browse.png", "img/apps-browse.png"),
    ("cmd/sengu-welcome/testdata/live-cosmic-1440x900.png", "img/live-desktop.png"),
]

# The home page's video slots: name to the byte limit of each file (WebM or
# MP4). The tour is 45-60 s, which cannot fit 1.5 MiB; it loads only on a click
# and counts in the total.
MIB = 1024 * 1024
CLIPS = {
    "hero": 3 * MIB,
    "make-it-yours": MIB * 3 // 2,
    "styles-classic": MIB * 3 // 2,
    "styles-tiling": MIB * 3 // 2,
    "styles-scrolling": MIB * 3 // 2,
    "cant-break": MIB * 3 // 2,
    "one-menu": MIB * 3 // 2,
    "bento-apps": MIB * 3 // 2,
    "bento-live": MIB * 3 // 2,
    "bento-system": MIB * 3 // 2,
    "tour": 12 * MIB,
}
CLIPS_TOTAL = 25 * MIB

# Fonts: (family, weight, woff2 path in the pinned zip, fallback TTF in the tree).
FONT_ZIPS = {
    "inter": ("INTER_VERSION", "INTER_SHA256",
              "https://github.com/rsms/inter/releases/download/v{v}/Inter-{v}.zip"),
    "jbm": ("JETBRAINS_MONO_VERSION", "JETBRAINS_MONO_SHA256",
            "https://github.com/JetBrains/JetBrainsMono/releases/download/v{v}/JetBrainsMono-{v}.zip"),
}
FONTS = [
    ("Inter", 400, "inter", "web/Inter-Regular.woff2", "Inter-Regular.ttf"),
    ("Inter", 600, "inter", "web/Inter-SemiBold.woff2", "Inter-SemiBold.ttf"),
    ("JetBrains Mono", 500, "jbm", "fonts/webfonts/JetBrainsMono-Medium.woff2", "JetBrainsMono-Medium.ttf"),
]
FONT_LICENCES = ["LICENSE-Inter.txt", "OFL-JetBrainsMono.txt", "OFL-Urbanist.txt"]


def log(msg):
    print(f"build-site: {msg}", file=sys.stderr)


def http_get(url, api=False, timeout=30):
    headers = {"User-Agent": "sengu-site-build"}
    token = os.environ.get("GITHUB_TOKEN") or os.environ.get("GH_TOKEN")
    if api:
        headers["Accept"] = "application/vnd.github+json"
        if token:
            headers["Authorization"] = f"Bearer {token}"
    req = urllib.request.Request(url, headers=headers)
    with urllib.request.urlopen(req, timeout=timeout) as resp:
        return resp.read()


# --- palette -------------------------------------------------------------

def palette_css():
    with open(os.path.join(ROOT, "theme/palette.toml"), "rb") as f:
        night = tomllib.load(f)["night"]
    lines = [f"  --{k.replace('_', '-')}: {v};" for k, v in night.items()]
    return ("/* Generated by site/build.py from theme/palette.toml [night]. */\n"
            ":root {\n" + "\n".join(lines) + "\n  color-scheme: dark;\n}\n")


# --- fonts ---------------------------------------------------------------

def dockerfile_arg(name):
    with open(os.path.join(ROOT, "Dockerfile")) as f:
        for line in f:
            m = re.match(rf"^ARG {name}=(\S+)", line)
            if m:
                return m.group(1)
    raise SystemExit(f"build-site: no ARG {name} in the Dockerfile")


def font_zip(key, offline):
    if offline:
        return None
    vname, sname, url = FONT_ZIPS[key]
    version, want = dockerfile_arg(vname), dockerfile_arg(sname)
    cache = os.path.join(os.environ.get("XDG_CACHE_HOME", os.path.expanduser("~/.cache")),
                         "sengu-site", f"{key}-{version}.zip")
    data = None
    if os.path.exists(cache):
        with open(cache, "rb") as f:
            data = f.read()
    if data is None or hashlib.sha256(data).hexdigest() != want:
        try:
            data = http_get(url.format(v=version), timeout=120)
        except (urllib.error.URLError, OSError) as e:
            log(f"could not download {key} {version} ({e}); using the TTF fallback")
            return None
        if hashlib.sha256(data).hexdigest() != want:
            log(f"{key} {version}: checksum mismatch; using the TTF fallback")
            return None
        try:
            os.makedirs(os.path.dirname(cache), exist_ok=True)
            with open(cache, "wb") as f:
                f.write(data)
        except OSError:
            pass
    return zipfile.ZipFile(io.BytesIO(data))


def build_fonts(out, offline):
    os.makedirs(os.path.join(out, "fonts"), exist_ok=True)
    guikit = os.path.join(ROOT, "pkg/guikit/fonts")
    zips = {k: font_zip(k, offline) for k in FONT_ZIPS}
    faces = []

    shutil.copy(os.path.join(guikit, "Urbanist-SemiBold.ttf"), os.path.join(out, "fonts"))
    faces.append(("Urbanist", 600, "fonts/Urbanist-SemiBold.ttf", "truetype"))

    for family, weight, key, member, ttf in FONTS:
        z = zips[key]
        if z is not None and member in z.namelist():
            name = os.path.basename(member)
            with open(os.path.join(out, "fonts", name), "wb") as f:
                f.write(z.read(member))
            faces.append((family, weight, f"fonts/{name}", "woff2"))
        else:
            shutil.copy(os.path.join(guikit, ttf), os.path.join(out, "fonts"))
            faces.append((family, weight, f"fonts/{ttf}", "truetype"))

    for lic in FONT_LICENCES:
        shutil.copy(os.path.join(guikit, lic), os.path.join(out, "fonts"))

    css = "/* Self-hosted, SIL Open Font Licence; see fonts/. */\n"
    for family, weight, path, fmt in faces:
        css += ("@font-face {\n"
                f"  font-family: \"{family}\";\n  font-style: normal;\n  font-weight: {weight};\n"
                f"  font-display: swap;\n  src: url(\"{path}\") format(\"{fmt}\");\n}}\n")
    preload = [p for fam, w, p, _ in faces if (fam, w) in (("Urbanist", 600), ("Inter", 400))]
    return css, preload


# --- the release ---------------------------------------------------------

def fetch_release(offline, release_json):
    """The latest release as the API returns it, or None."""
    if release_json:
        with open(release_json) as f:
            return json.load(f)
    if offline:
        return None
    try:
        return json.loads(http_get(f"https://api.github.com/repos/{REPO}/releases/latest", api=True))
    except (urllib.error.URLError, OSError, ValueError) as e:
        log(f"could not read the latest release ({e}); buttons link to the release page")
        return None


def release_isos(release, offline):
    """{(flavor, line): iso} for the ISOs the page offers."""
    if not release:
        return {}
    tag = release.get("tag_name", "")
    assets = {a["name"]: a for a in release.get("assets", [])}
    isos = {}

    def add(flavor, gpu, name, sha):
        asset = assets.get(name)
        if not asset or (flavor == "server" and gpu not in ("full", "uki")):
            return
        sums = assets.get(name + ".sha256")
        isos[(flavor, gpu)] = {
            "name": name,
            "url": asset["browser_download_url"],
            "size": asset.get("size", 0),
            "sha256": sha or "",
            "sha256_url": sums["browser_download_url"] if sums else "",
        }

    for name, asset in assets.items():
        if not name.endswith(".iso.build.json"):
            continue
        m = None
        if not offline:
            try:
                m = json.loads(http_get(asset["browser_download_url"]))
            except (urllib.error.URLError, OSError, ValueError) as e:
                log(f"could not read {name} ({e}); parsing the asset names")
        if not m:
            continue
        if m.get("desktop_flavor") not in {"sway", "i3", "niri", "cosmic", "server"}:
            continue
        if m.get("release_tag") != tag:
            continue
        line = "uki" if m.get("trusted_boot") else m.get("gpu")
        add(m["desktop_flavor"], line, m.get("iso", ""), m.get("iso_sha256", ""))

    # Any ISO the manifests did not cover: its name says what it is.
    for name in assets:
        n = ISO_NAME.match(name)
        if not n or n.group("tag") != tag:
            continue
        if n.group("vm") and n.group("uki"):
            continue
        key = (n.group("flavor"), "uki" if n.group("uki") else "vm" if n.group("vm") else "full")
        if key not in isos:
            add(key[0], key[1], name, "")
    return isos


def human_size(n):
    if n >= 1e9:
        return f"{n / 1e9:.1f} GB"
    return f"{round(n / 1e6)} MB"


def release_date(release):
    try:
        d = datetime.datetime.fromisoformat(release["published_at"].replace("Z", "+00:00"))
        return f"{d.day} {d:%B %Y}"
    except (KeyError, TypeError, ValueError):
        return ""


# --- rendering -----------------------------------------------------------

e = html.escape


def slug(flavor):
    """The name a flavor has in the page's ids. Sengu Desktop is "desktop":
    the page does not name what it is built on above the credits."""
    return "desktop" if flavor == "cosmic" else flavor


def download_item(flavor, line, label, iso):
    """One download: a button, and beside it the checksum."""
    if not iso:
        return (f'<div class="dl" data-flavor="{slug(flavor)}" data-line="{line}">'
                f'<a class="dl-button dl-button--fallback" href="{LATEST_URL}">'
                f'<span class="dl-what">{e(label)}</span>'
                f'<span class="dl-file">Get it from the release page</span></a></div>')
    sha = iso["sha256"]
    sum_html = ""
    if iso["sha256_url"]:
        short = f' <code class="dl-hash" title="{e(sha)}">{e(sha[:12])}…</code>' if sha else ""
        sum_html = (f'<p class="dl-sum"><a href="{e(iso["sha256_url"])}">SHA-256 checksum</a>'
                    f'{short}</p>')
    return (f'<div class="dl" data-flavor="{slug(flavor)}" data-line="{line}">'
            f'<a class="dl-button" href="{e(iso["url"])}" data-size="{e(human_size(iso["size"]))}">'
            f'<span class="dl-what">{e(label)}</span>'
            f'<span class="dl-file">{e(iso["name"])}</span>'
            f'<span class="dl-size">{e(human_size(iso["size"]))}</span></a>'
            f'{sum_html}</div>')


def render_downloads(isos):
    rows = []
    for flavor, title in DESKTOPS:
        # One ISO per desktop since v0.3.4: the vm ISOs of older releases
        # are not offered.
        head = "Sengu Desktop" if flavor == "cosmic" else title
        label = head if flavor == "cosmic" else f"Sengu {head}"
        cell = download_item(flavor, "full", label, isos.get((flavor, "full")))
        rows.append(f'<div class="dl-row"><h3 class="dl-row-title" id="dl-{slug(flavor)}">{e(head)}</h3>'
                    f'<div class="dl-cells">{cell}'
                    '<p class="dl-note">For PCs, laptops and virtual machines.</p></div></div>')
    server = download_item("server", "full", "Sengu Server", isos.get(("server", "full")))
    rows.append('<div class="dl-row dl-row--server"><h3 class="dl-row-title" id="dl-server">Server</h3>'
                f'<div class="dl-cells">{server}'
                '<p class="dl-note">No desktop. One ISO for real machines and VMs.</p></div></div>')
    return "\n".join(rows)


def render_recommended(isos):
    """The one download for a visitor who does not want to choose: Sengu
    Desktop for PCs and laptops. The other ISOs are in the list under it."""
    iso = isos.get(("cosmic", "full"))
    if iso:
        button = (f'<a class="button button--primary pick-button" href="{e(iso["url"])}">'
                  f'Download, {e(human_size(iso["size"]))}</a>')
        note = f'<p class="rec-file">{e(iso["name"])}'
        if iso["sha256_url"]:
            note += f' · <a href="{e(iso["sha256_url"])}">SHA-256 checksum</a>'
        note += '</p>'
    else:
        button = (f'<a class="button button--primary pick-button" href="{LATEST_URL}">'
                  'Open the release page</a>')
        note = ('<p class="rec-file">The <a href="guide/install.html#download-the-iso">user guide</a> '
                'says which file to take: the one without <code>-vm</code> or <code>-uki</code> in its name.</p>')
    return ('    <div class="rec">\n'
            '      <div class="rec-text">\n'
            '        <p class="rec-kicker">Not sure? Take this one.</p>\n'
            '        <h3>Sengu Desktop</h3>\n'
            '        <p>For PCs, laptops and virtual machines.</p>\n'
            '      </div>\n'
            f'      <div class="rec-get">{button}{note}</div>\n'
            '    </div>')


def render_trusted(isos):
    """The Trusted Boot downloads, or nothing when the release has none."""
    items = [(flavor, title, isos.get((flavor, "uki"))) for flavor, title in TRUSTED]
    if not any(iso for _, _, iso in items):
        return ""
    cells = "".join(
        download_item(flavor, "uki", f"Sengu {title}, Trusted Boot" if flavor != "server"
                      else "Sengu Server, Trusted Boot", iso)
        for flavor, title, iso in items if iso)
    return (
        '<div class="trusted" id="trusted-boot">'
        '<h3 class="trusted-title">Trusted Boot edition</h3>'
        '<p class="trusted-lede">For PCs with UEFI Secure Boot and a TPM 2.0 chip. The computer '
        'starts only Sengu images signed by the project, and the disk is encrypted with a key '
        'kept in the TPM chip. <a href="under-the-hood.html#encryption">How it works</a>.</p>'
        '<ul class="trusted-notes">'
        '<li>Start the ISO with Secure Boot in setup mode. On the first boot it enrolls the '
        "project's keys and restarts. Most laptops need the keys cleared in the firmware setup "
        'first.</li>'
        '<li>Secure Boot must stay on afterwards. It needs 4 GB of RAM, 8 GB for Sengu Desktop.</li>'
        '<li>Upgrades stay in the Trusted Boot edition. To leave it, reinstall from a normal ISO.</li>'
        '</ul>'
        f'<div class="dl-cells trusted-cells">{cells}</div>'
        '</div>')


def font_preload_html(fonts_preload):
    return "\n".join(
        f'<link rel="preload" href="{p}" as="font" type="font/{"woff2" if p.endswith("woff2") else "ttf"}" crossorigin>'
        for p in fonts_preload)


def render_clips(page, clips_dir):
    """Add data-src-webm and data-src-mp4 to each data-clip element whose
    file exists in clips_dir. An unknown slot name fails the build."""
    def wire(m):
        name = m.group(1)
        if name not in CLIPS:
            raise SystemExit(f"build-site: unknown clip slot {name}")
        out = m.group(0)
        for ext in ("webm", "mp4"):
            if os.path.isfile(os.path.join(clips_dir, f"{name}.{ext}")):
                out += f' data-src-{ext}="clips/{name}.{ext}"'
        return out
    return re.sub(r'data-clip="([a-z-]+)"', wire, page)


def clip_files(clips_dir):
    """The video files in clips_dir (.webm and .mp4), sorted. Dotfiles,
    folders and other files are not clips and are not published."""
    if not os.path.isdir(clips_dir):
        return []
    return sorted(n for n in os.listdir(clips_dir)
                  if not n.startswith(".") and n.endswith((".webm", ".mp4"))
                  and os.path.isfile(os.path.join(clips_dir, n)))


def clip_budget_problems(clips_dir):
    """One sentence per clip over its slot's limit, per file that is no slot,
    and one when the total is over CLIPS_TOTAL."""
    problems, total = [], 0
    for name in clip_files(clips_dir):
        size = os.path.getsize(os.path.join(clips_dir, name))
        total += size
        stem = os.path.splitext(name)[0]
        if stem not in CLIPS:
            problems.append(f"clips/{name} is not a clip slot; remove it or add the slot to CLIPS")
        elif size > CLIPS[stem]:
            problems.append(f"clips/{name} is {size} bytes, over the {CLIPS[stem]} byte limit of its slot")
    if total > CLIPS_TOTAL:
        problems.append(f"the clips total {total} bytes, over {CLIPS_TOTAL}; "
                        "move the clips to a release asset")
    return problems


def hero_lines(release):
    """(eyebrow, meta) of the hero, escaped for HTML."""
    if release and release.get("tag_name"):
        tag = release["tag_name"]
        return (e(f"Sengu {tag} · free and open source"), e(f"{tag} · amd64 · signed updates"))
    return ("Free and open source", "amd64 · signed updates")


def render(release, isos, fonts_preload):
    with open(os.path.join(SITE, "index.html")) as f:
        page = f.read()
    page = render_clips(page, os.path.join(SITE, "clips"))
    eyebrow, hero_meta = hero_lines(release)
    if release and isos:
        tag = release["tag_name"]
        date = release_date(release)
        when = f", released {date}" if date else ""
        version = (f'<a href="{e(release["html_url"])}">Sengu {e(tag)}</a>{e(when)}. '
                   "Free, for 64-bit Intel and AMD PCs.")
        state = "release"
    else:
        version = (f'The ISOs are on the <a href="{LATEST_URL}">latest release page</a>. '
                   "Free, for 64-bit Intel and AMD PCs.")
        state = "fallback"
    values = {
        "repo_url": REPO_URL,
        "latest_url": LATEST_URL,
        "version_line": version,
        "downloads": render_downloads(isos),
        "trusted": render_trusted(isos),
        "recommended": render_recommended(isos),
        "downloads_state": state,
        "font_preload": font_preload_html(fonts_preload),
        "eyebrow": eyebrow,
        "hero_meta": hero_meta,
        "year": str(datetime.date.today().year),
    }
    for k, v in values.items():
        page = page.replace("{{" + k + "}}", v)
    left = re.findall(r"\{\{[a-z_]+\}\}", page)
    if left:
        raise SystemExit(f"build-site: unfilled placeholders in index.html: {left}")
    return page


PAGE_SOURCE = "under-the-hood.md"
PAGE_DESCRIPTION = ("How Sengu works: the system image and its two copies, what an update does, "
                    "going back, encryption and Trusted Boot, Hadron and Kairos, the desktops, "
                    "system extensions and Sengu Server.")


def render_page(fonts_preload):
    """under-the-hood.html: one long page in the guide's Markdown subset."""
    def link(target):
        if re.match(r"^https://", target) or target.startswith("#"):
            return target
        path = target.partition("#")[0]
        if path in ("index.html", "guide/index.html") or re.match(r"^guide/[a-z-]+\.html$", path):
            return target  # site/check.py checks that it exists
        raise guide.GuideError(f"unexpected link: {target}")

    def image(src):
        raise guide.GuideError(f"this page has no images: {src}")

    with open(os.path.join(SITE, PAGE_SOURCE), encoding="utf-8") as f:
        page = guide.render("under-the-hood", f.read(), link, image)
    toc = ('<nav class="guide-toc" aria-label="On this page"><p>On this page</p><ul>'
           + "".join(f'<li><a href="#{hid}">{guide.inline(words, lambda t: t)}</a></li>'
                     for level, hid, words in page.headings if level == 2)
           + "</ul></nav>")
    with open(os.path.join(SITE, "page.html"), encoding="utf-8") as f:
        out = f.read()
    values = {
        "title": e(f"{page.title} · Sengu"),
        "description": e(PAGE_DESCRIPTION),
        "font_preload": font_preload_html(fonts_preload),
        "content": page.html.replace("</h1>", "</h1>\n" + toc, 1),
        "repo_url": REPO_URL,
        "source": f"{REPO_URL}/blob/main/site/{PAGE_SOURCE}",
    }
    for k, v in values.items():
        out = out.replace("{{" + k + "}}", v)
    left = re.findall(r"\{\{[a-z_]+\}\}", out)
    if left:
        raise SystemExit(f"build-site: unfilled placeholders in page.html: {left}")
    return out


def main():
    ap = argparse.ArgumentParser(description=__doc__, formatter_class=argparse.RawDescriptionHelpFormatter)
    ap.add_argument("--out", default=os.path.join(ROOT, "_site"))
    ap.add_argument("--offline", action="store_true", help="no network: TTF fonts, release-page links")
    ap.add_argument("--release-json", help="use this release JSON (the API's format) instead of the API")
    args = ap.parse_args()

    out = os.path.abspath(args.out)
    if os.path.exists(out):
        shutil.rmtree(out)
    os.makedirs(os.path.join(out, "img"))

    shutil.copy(os.path.join(SITE, "favicon.svg"), out)
    # site/img holds pictures made for the site alone: system-network.png is
    # the golden native-network-dark.png cropped above its Firewall section
    # (every network golden shows the firewall off, which a page about safety
    # must not show).
    site_img = os.path.join(SITE, "img")
    for name in os.listdir(site_img) if os.path.isdir(site_img) else ():
        shutil.copy(os.path.join(site_img, name), os.path.join(out, "img"))
    for src, dst in SCREENSHOTS:
        shutil.copy(os.path.join(ROOT, src), os.path.join(out, dst))
    shutil.copy(os.path.join(ROOT, "LICENSE"), os.path.join(out, "LICENSE.txt"))
    for name in ("app.js", "home.css"):
        shutil.copy(os.path.join(SITE, name), out)
    clips_dir = os.path.join(SITE, "clips")
    problems = clip_budget_problems(clips_dir)
    if problems:
        raise SystemExit("build-site: clips:\n  " + "\n  ".join(problems))
    names = clip_files(clips_dir)
    if names:
        os.makedirs(os.path.join(out, "clips"))
        for name in names:
            shutil.copy(os.path.join(clips_dir, name), os.path.join(out, "clips"))

    fonts_css, preload = build_fonts(out, args.offline)
    with open(os.path.join(SITE, "base.css")) as f:
        base = f.read()
    with open(os.path.join(out, "site.css"), "w") as f:
        f.write(palette_css() + fonts_css + base)

    release = fetch_release(args.offline, args.release_json)
    isos = release_isos(release, args.offline or bool(args.release_json))
    with open(os.path.join(out, "index.html"), "w") as f:
        f.write(render(release, isos, preload))
    try:
        with open(os.path.join(out, "under-the-hood.html"), "w") as f:
            f.write(render_page(preload))
        pages = guide.build(out, REPO_URL)
    except guide.GuideError as err:
        raise SystemExit(f"build-site: user guide: {err}")
    log(f"user guide: {len(pages)} page(s)")
    # GitHub Pages: serve the files as they are.
    open(os.path.join(out, ".nojekyll"), "w").close()

    tag = release.get("tag_name") if release else None
    log(f"wrote {out}: release {tag or 'none (release page links)'}, {len(isos)} ISO button(s)")


if __name__ == "__main__":
    main()
