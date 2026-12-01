#!/usr/bin/env bash
# The time zone kept across restarts: sengu-timezone.path runs
# /usr/libexec/sengu-timezone-persist when /etc/localtime changes, which
# writes /oem/99_sengu_timezone.yaml.
#
#   test/timezone/check-timezone.sh --repo    the tree: the script against a
#                                             fake root in each case, the
#                                             units and the Dockerfile wiring
#                                             (CI)
#   test/timezone/check-timezone.sh IMAGE     a built image: the units, the
#                                             path unit enabled, the script on
#                                             a fake root with the image's
#                                             zoneinfo
set -euo pipefail
cd "$(dirname "$0")/../.."

fail=0
pass() { echo "PASS: $*"; }
bad()  { echo "FAIL: $*"; fail=1; }
check() { # check DESC CMD...
    local d="$1"; shift
    if "$@" >/dev/null 2>&1; then pass "$d"; else bad "$d"; fi
}

script=usr/libexec/sengu-timezone-persist
pathu=usr/lib/systemd/system/sengu-timezone.path
svc=usr/lib/systemd/system/sengu-timezone.service
link=etc/systemd/system/multi-user.target.wants/sengu-timezone.path
out=oem/99_sengu_timezone.yaml

# fakeroot DIR LINK: a root with a zoneinfo of two zones and /etc/localtime
# pointing at LINK.
fakeroot() {
    mkdir -p "$1/etc" "$1/oem" "$1/usr/share/zoneinfo/Europe" "$1/usr/share/zoneinfo/America/Argentina"
    : > "$1/usr/share/zoneinfo/Europe/Rome"
    : > "$1/usr/share/zoneinfo/America/Argentina/Buenos_Aires"
    : > "$1/usr/share/zoneinfo/UTC"
    ln -s "$2" "$1/etc/localtime"
}
run() { SENGU_ROOT="$1" sh "rootfs/common/$script"; }

repo_mode() {
    local C=rootfs/common d
    d=$(mktemp -d); trap 'rm -rf "$d"' RETURN

    fakeroot "$d/a" ../usr/share/zoneinfo/Europe/Rome
    run "$d/a" >/dev/null
    check "a zone timedated linked is written to /oem" \
        grep -qx '        - "ln -sfn /usr/share/zoneinfo/Europe/Rome /etc/localtime"' "$d/a/$out"
    check "it is an initramfs stage" grep -qx '  initramfs:' "$d/a/$out"
    check "the /oem file is 0644" test "$(stat -c %a "$d/a/$out")" = 644
    local before; before=$(stat -c %i "$d/a/$out")
    run "$d/a" >/dev/null
    check "the same zone again leaves the file as it is" test "$(stat -c %i "$d/a/$out")" = "$before"
    ln -sfn ../usr/share/zoneinfo/America/Argentina/Buenos_Aires "$d/a/etc/localtime"
    run "$d/a" >/dev/null
    check "a new zone replaces the old one, three levels deep" sh -c \
        "grep -q 'zoneinfo/America/Argentina/Buenos_Aires /etc/localtime' '$d/a/$out' && ! grep -q Europe/Rome '$d/a/$out'"

    fakeroot "$d/b" /usr/share/zoneinfo/UTC
    run "$d/b" >/dev/null
    check "the installer's absolute link is read too" grep -q 'zoneinfo/UTC /etc/localtime' "$d/b/$out"

    fakeroot "$d/c" ../usr/share/zoneinfo/Mars/Olympus
    run "$d/c" >/dev/null 2>&1
    check "a zone with no file writes nothing" test ! -e "$d/c/$out"

    fakeroot "$d/e" '../usr/share/zoneinfo/../../etc/passwd'
    run "$d/e" >/dev/null 2>&1
    check "a link out of zoneinfo writes nothing" test ! -e "$d/e/$out"

    fakeroot "$d/f" '/usr/share/zoneinfo/Europe/Rome;reboot'
    run "$d/f" >/dev/null 2>&1
    check "a name that is no zone writes nothing" test ! -e "$d/f/$out"

    fakeroot "$d/g" /etc/somewhere
    run "$d/g" >/dev/null 2>&1
    check "a link elsewhere writes nothing" test ! -e "$d/g/$out"

    mkdir -p "$d/h/etc" "$d/h/oem"; : > "$d/h/etc/localtime"
    run "$d/h" >/dev/null 2>&1
    check "a copied file, not a link, writes nothing" test ! -e "$d/h/$out"

    check "the script passes sh -n" sh -n "$C/$script"
    check "the path unit watches /etc/localtime" grep -qx 'PathChanged=/etc/localtime' "$C/$pathu"
    check "the path unit starts the service" grep -qx 'Unit=sengu-timezone.service' "$C/$pathu"
    check "the path unit is wanted by multi-user.target" grep -qx 'WantedBy=multi-user.target' "$C/$pathu"
    check "the service runs the script" grep -qx "ExecStart=/$script" "$C/$svc"
    for f in "$pathu" "$svc"; do
        for c in '!/run/cos/live_mode' '!/run/cos/install_mode' '!/run/cos/uki_install_mode' '!/run/sengu/live-desktop'; do
            check "$(basename "$f") does not start when $c" grep -qx "ConditionPathExists=$c" "$C/$f"
        done
    done
    check "the /oem file sorts after the installer's files" sh -c \
        "printf '%s\n' 90_custom.yaml 99_sengu-user.yaml 99_sengu_timezone.yaml | LC_ALL=C sort -c"
    check "no other file uses /oem/99_sengu_timezone.yaml" sh -c \
        "[ \"\$(grep -rl '99_sengu_timezone.yaml' rootfs cmd pkg | grep -v '$script')\" = '' ]"
    check "both image stages enable the path unit" sh -c \
        "[ \$(grep -c '^RUN systemctl enable sengu-timezone.path' Dockerfile) = 2 ]"
    check "the server-config stage copies the units and the script" sh -c "
        sed -n '/^FROM scratch AS server-config/,/^FROM /p' Dockerfile | grep -q 'sengu-timezone.path' &&
        sed -n '/^FROM scratch AS server-config/,/^FROM /p' Dockerfile | grep -q '$script'"
}

image_mode() {
    local img="$1" out_
    echo "image $img"
    in_image() { # in_image DESC CMD
        if docker run --rm --entrypoint sh "$img" -c "$2" >/dev/null 2>&1; then pass "$1"; else bad "$1"; fi
    }
    in_image "the path unit is enabled" "test \"\$(readlink /$link)\" = /$pathu && test -f /$svc"
    in_image "the script is installed" "test -x /$script"
    if out_=$(docker run --rm --entrypoint sh "$img" -c "
        set -e
        r=\$(mktemp -d); mkdir -p \$r/etc \$r/oem \$r/usr/share
        ln -s /usr/share/zoneinfo \$r/usr/share/zoneinfo
        ln -s ../usr/share/zoneinfo/Europe/Rome \$r/etc/localtime
        SENGU_ROOT=\$r /$script
        grep -qx '        - \"ln -sfn /usr/share/zoneinfo/Europe/Rome /etc/localtime\"' \$r/$out
    " 2>&1); then
        pass "the script keeps a zone from the image's zoneinfo"
    else
        bad "the script keeps a zone from the image's zoneinfo"
        printf '%s\n' "$out_" | sed 's/^/    /'
    fi
}

case "${1:-}" in
--repo) repo_mode ;;
"") echo "usage: $0 --repo | IMAGE" >&2; exit 2 ;;
*) image_mode "$1" ;;
esac
if [ "$fail" -eq 0 ]; then echo "all time zone checks passed"; fi
exit "$fail"
