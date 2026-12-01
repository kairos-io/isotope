# Sengu wallpapers

Two pictures can be on the desktop of a Sengu image, and which one depends on
how the image was built:

- **A release** shows the release's picture.
- **A self-built image** shows a picture with the commit it was built from, so
  its maintainer sees at a glance that it is not a release, and which build
  it is.

Every variant points at `/usr/share/backgrounds/sengu/sengu-desktop-night.png`
(and `-day` for the shells with a light mode). That name is a link, and the
image build decides where it points. Nothing else changes between the two
kinds of image.

## The brand background

Until a release has artwork of its own, its picture is the brand background:
the Sengu mark in the middle of the brand ground.

    python3 tools/gen-wallpaper.py OUTDIR sengu-brand-night-3840x2160 sengu-brand-day-3840x2160

`tools/gen-wallpaper.py` (stdlib only) draws it from `theme/palette.toml` at
build time, with the plain ground the lock screen uses
(`sengu-plain-night-1920x1080`). It writes the same bytes on every run.

## Release artwork

A release series with drawn artwork puts its pictures in `theme/release/`:

| File | What it is |
|---|---|
| `night.png`, `day.png` | The release's picture for dark and light shells. |
| `build-night.png`, `build-day.png` | Optional: the ground of a self-built image, when the series has one. |

Each is a 3840x2160, 8-bit RGB PNG without interlacing. The image build picks
up whatever is there (the Dockerfile's `sengu-wallpapers` stages):

- with `night.png`, `sengu-desktop-night.png` points at it, and the same for
  `day.png`; without it, the link points at the brand background;
- a self-built image writes its commit on `build-<mode>.png` when that file is
  there, at the lower right, and on the brand background otherwise, under the
  mark.

So a new series changes the files in `theme/release/` and nothing else. Draw
the artwork with a script kept in this directory, so the pictures can be made
again, and keep the left and the top of the picture calm: the first tiled
window and the desktop icons are there.

`theme/release/` holds no artwork yet.

## The self-built picture

    python3 tools/wallpapers/build_wallpaper.py --sha "$(git rev-parse HEAD)" \
        --mode night --ground OUTDIR/sengu-brand-night-3840x2160.png --out OUTDIR

writes `sengu-build-<sha12>-night-3840x2160.png`: the ground with "SELF-BUILT"
and the first twelve digits of the commit on it. `make image
WALLPAPER_COMMIT=$(git rev-parse HEAD)` passes the commit to the image build,
whose `build-wallpaper` stage runs this and points the links at the result. A
release build passes no commit.

    pip install -r tools/wallpapers/requirements.txt

## Files

- `build_wallpaper.py`: the stamp.
- `fonts/`: JetBrains Mono and Inter for the stamp, with their licences (SIL
  Open Font License 1.1).
- `requirements.txt`: Pillow, pinned.
