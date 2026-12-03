#!/usr/bin/env bash
# The checks are strings that the inner sh expands, on purpose.
# shellcheck disable=SC2016
# COSMIC window effects: the defaults in the cosmic-config context
# io.kairos.Sengu.Effects (version dir v1, one file per key, one RON value
# and a newline in each), and the two programs that read them.
#
#   test/cosmic/check-effects.sh --repo   the tree: each default file has
#                                         exactly its value, and no other file
#                                         is in the directory (CI)
#   test/cosmic/check-effects.sh IMAGE    a built image: on COSMIC the same
#                                         files, cosmic-comp that names the
#                                         context and the dock applet that
#                                         has magnify_size, cosmic-comp and
#                                         the dock that read launch_cursor
#                                         and launch_bounce; on any other
#                                         image, no such directory
set -euo pipefail
cd "$(dirname "$0")/../.."

fail=0
pass() { echo "PASS: $*"; }
bad()  { echo "FAIL: $*"; fail=1; }
finish() {
    if [ "$fail" -eq 0 ]; then echo "all window effect checks passed"; fi
    exit "$fail"
}

ctx=io.kairos.Sengu.Effects
rel=usr/share/cosmic/$ctx/v1
# key=value, one per line.
defaults='enabled=true
speed=Normal
open=ZoomFromIcon
close=ShrinkFade
minimize=Genie
maximize=Spring
wobbly=false
wobbly_stiffness=0.5
magnify=false
magnify_size=1.6
launch_bounce=true
launch_cursor=true'

# ---------------------------------------------------------------------------
repo_mode() {
    local d=rootfs/cosmic/$rel k v f
    while IFS='=' read -r k v; do
        f=$d/$k
        if [ -f "$f" ] && [ "$(cat "$f"; echo x)" = "$v"$'\n'x ]; then
            pass "$k is $v"
        else
            bad "$k is not exactly '$v' and a newline in $f"
        fi
    done <<<"$defaults"
    if [ -d "$d" ]; then
        local want got
        want=$(printf '%s\n' "$defaults" | cut -d= -f1 | LC_ALL=C sort)
        got=$(find "$d" -mindepth 1 | sed "s|^$d/||" | LC_ALL=C sort)
        if [ "$want" = "$got" ]; then pass "$d holds only the defaults"; else bad "$d holds other files: $(comm -13 <(echo "$want") <(echo "$got") | tr '\n' ' ')"; fi
    else
        bad "$d is missing"
    fi
    finish
}

# ---------------------------------------------------------------------------
image_mode() {
    local img="$1" flavor k v
    flavor=$(docker run --rm --entrypoint sh "$img" -c 'sed -n "s/^FLAVOR=//p" /etc/sengu/release' || true)
    in_image() { # in_image DESC CMD
        if docker run --rm --entrypoint sh "$img" -c "$2" >/dev/null 2>&1; then pass "$1"; else bad "$1"; fi
    }
    if [ "$flavor" != cosmic ]; then
        in_image "the $flavor image has no window effect defaults" "! test -e /usr/share/cosmic/$ctx"
        finish
    fi
    while IFS='=' read -r k v; do
        in_image "$k is $v" "[ \"\$(cat /$rel/$k; echo x)\" = '$v
x' ]"
    done <<<"$defaults"
    in_image "no other default file" "[ \"\$(ls /$rel | wc -l)\" = $(printf '%s\n' "$defaults" | wc -l) ]"
    in_image "cosmic-comp reads the $ctx context" "grep -qa '$ctx' /usr/bin/cosmic-comp"
    # cosmic-applets installs one binary, /usr/bin/cosmic-applets, and links
    # each applet (cosmic-app-list, the dock) to it; grep follows the link.
    in_image "the dock applet reads magnify_size" "grep -qa magnify_size /usr/bin/cosmic-app-list"
    in_image "cosmic-comp reads launch_cursor" "grep -qa launch_cursor /usr/bin/cosmic-comp"
    in_image "the dock applet reads launch_bounce" "grep -qa launch_bounce /usr/bin/cosmic-app-list"
    finish
}

case "${1:-}" in
--repo) repo_mode ;;
"" | -h | --help) sed -n '5,17p' "$0"; exit 2 ;;
*) image_mode "$1" ;;
esac
