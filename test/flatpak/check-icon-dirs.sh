#!/usr/bin/env bash
# The Flatpak export folders that COSMIC's icon lookup needs before a
# session starts, made for every user by the user manager at login
# (/usr/share/user-tmpfiles.d/sengu-flatpak.conf).
#
#   test/flatpak/check-icon-dirs.sh --repo    the tree: the file and the
#                                             Dockerfile check (CI)
#   test/flatpak/check-icon-dirs.sh IMAGE     a built image: systemd's user
#                                             tmpfiles service is wanted by
#                                             basic.target, and
#                                             `systemd-tmpfiles --user
#                                             --create` run as a new user
#                                             makes the folders with the
#                                             right owner and modes
set -euo pipefail
cd "$(dirname "$0")/../.."

fail=0
pass() { echo "PASS: $*"; }
bad()  { echo "FAIL: $*"; fail=1; }
check() { # check DESC CMD...
    local d="$1"; shift
    if "$@" >/dev/null 2>&1; then pass "$d"; else bad "$d"; fi
}

conf=usr/share/user-tmpfiles.d/sengu-flatpak.conf

repo_mode() {
    local f="rootfs/common/$conf"
    check "the user-tmpfiles file exists" test -f "$f"
    check "it makes the Flatpak folder, private" grep -qx 'd %h/.local/share/flatpak 0700 - - -' "$f"
    check "it makes the icon export folder" grep -qx 'd %h/.local/share/flatpak/exports/share/icons/hicolor 0755 - - -' "$f"
    check "it makes the desktop file export folder" grep -qx 'd %h/.local/share/flatpak/exports/share/applications 0755 - - -' "$f"
    check "desktop-default enables systemd's user tmpfiles service for every user" sh -c \
        "grep -q 'test -L /etc/systemd/user/basic.target.wants/systemd-tmpfiles-setup.service' Dockerfile"
}

image_mode() {
    local img="$1" out
    echo "image $img"
    if docker run --rm --entrypoint sh "$img" -c \
        "test -f /$conf && test -L /etc/systemd/user/basic.target.wants/systemd-tmpfiles-setup.service" >/dev/null 2>&1; then
        pass "the file is installed and the user manager runs tmpfiles at login"
    else
        bad "the file is installed and the user manager runs tmpfiles at login"
    fi
    # A new user, then the user manager's step by hand; then once more, with
    # the folders there, which must change nothing.
    if out=$(docker run --rm --entrypoint sh "$img" -c '
        set -eu
        useradd -m -u 1000 -s /bin/sh fixture
        mkdir -p -m 0700 /run/user/1000 && chown fixture: /run/user/1000
        for i in 1 2; do
            su fixture -c "HOME=/home/fixture XDG_RUNTIME_DIR=/run/user/1000 systemd-tmpfiles --user --create"
        done
        owner="$(id -u fixture):$(id -g fixture)"
        test "$(stat -c "%u:%g %a" /home/fixture/.local/share/flatpak)" = "$owner 700"
        for d in .local .local/share .local/share/flatpak/exports .local/share/flatpak/exports/share \
                 .local/share/flatpak/exports/share/icons .local/share/flatpak/exports/share/icons/hicolor \
                 .local/share/flatpak/exports/share/applications; do
            got=$(stat -c "%u:%g %a" "/home/fixture/$d")
            [ "$got" = "$owner 755" ] || { echo "$d: $got"; exit 1; }
        done' 2>&1); then
        pass "a new user's login makes the folders with the right owner and modes"
    else
        bad "a new user's login makes the folders with the right owner and modes"
        printf '%s\n' "$out" | sed 's/^/    /'
    fi
}

case "${1:-}" in
--repo) repo_mode ;;
"") echo "usage: $0 --repo | IMAGE" >&2; exit 2 ;;
*) image_mode "$1" ;;
esac
if [ "$fail" -eq 0 ]; then echo "all Flatpak folder checks passed"; fi
exit "$fail"
