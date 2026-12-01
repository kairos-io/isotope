#!/usr/bin/env bash
# The cursor theme in the tree: Bibata Modern Classic on every desktop.
#
#   test/look/check-cursors.sh    (CI; test/look/check-look.sh checks the images)
set -euo pipefail
cd "$(dirname "$0")/../.."

fail=0
check() { # check DESC CMD...
    local d="$1"; shift
    if "$@" >/dev/null 2>&1; then echo "PASS: $d"; else echo "FAIL: $d"; fail=1; fi
}
T=Bibata-Modern-Classic

check "the bibata-cursors stage pins a version and a checksum" sh -c \
    "grep -q '^ARG BIBATA_CURSOR_VERSION=[0-9]' Dockerfile && grep -qE '^ARG BIBATA_CURSOR_SHA256=[0-9a-f]{64}$' Dockerfile && grep -q 'sha256sum -c' Dockerfile"
check "the version has a Renovate comment" sh -c \
    "grep -B1 '^ARG BIBATA_CURSOR_VERSION=' Dockerfile | grep -q '# renovate: datasource=github-releases depName=ful1e5/Bibata_Cursor'"
for stage in sway-rootfs i3-rootfs cosmic-rootfs niri-rootfs; do
    check "$stage copies the cursor theme" sh -c \
        "sed -n '/^FROM scratch AS $stage\$/,/^FROM /p' Dockerfile | grep -qx 'COPY --from=bibata-cursors /bibata-cursors /'"
done
check "no stage copies the Adwaita cursors" sh -c "! grep -q 'adwaita-cursors' Dockerfile"
check "sway sets it at 24 px" grep -qx "seat \* xcursor_theme $T 24" rootfs/sway/etc/sway/config
check "i3 sets it at 24 px" sh -c "grep -qx 'export XCURSOR_THEME=$T' rootfs/i3/etc/i3-desktop/env && grep -qx 'export XCURSOR_SIZE=24' rootfs/i3/etc/i3-desktop/env"
check "niri sets it at 24 px" sh -c "grep -qx '    xcursor-theme \"$T\"' rootfs/niri/etc/niri/config.kdl && grep -qx '    xcursor-size 24' rootfs/niri/etc/niri/config.kdl"
check "GTK's gsettings default is it, at 24 px" sh -c \
    "grep -qx \"cursor-theme='$T'\" rootfs/common/usr/share/glib-2.0/schemas/92_sengu-cursor.gschema.override && grep -qx 'cursor-size=24' rootfs/common/usr/share/glib-2.0/schemas/92_sengu-cursor.gschema.override"
check "the graphical installer defaults to it" grep -q "set(\"XCURSOR_THEME\", \"$T\")" cmd/sengu-install-ui/gui.go
if [ "$fail" -eq 0 ]; then echo "all cursor checks passed"; fi
exit "$fail"
