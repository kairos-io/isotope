#!/usr/bin/env bash
# The `locale` command on every desktop. musl has none, and Sengu Welcome's
# Language page and sengu-updated's locale list both run `locale -a`; without
# the command the page shows "executable file not found in $PATH".
#
#   test/welcome/check-locale.sh --repo     every desktop rootfs stage of the
#                                           Dockerfile copies musl-locales
#   test/welcome/check-locale.sh IMAGE      `locale -a` in a built desktop image
set -euo pipefail

cd "$(dirname "$0")/../.."
fail=0
ok()  { echo "PASS: $*"; }
bad() { echo "FAIL: $*"; fail=1; }

case "${1:-}" in
--repo)
    for v in sway i3 cosmic niri; do
        stage="$(awk -v s="FROM scratch AS ${v}-rootfs" \
            '$0 == s { p = 1; next } p && /^FROM / { exit } p' Dockerfile)"
        if [ -z "$stage" ]; then
            bad "${v}-rootfs stage not found in the Dockerfile"
        elif grep -qx 'COPY --from=musl-locales /musl-locales /' <<<"$stage"; then
            ok "${v}-rootfs copies musl-locales"
        else
            bad "${v}-rootfs does not copy musl-locales: no \`locale\` command for the Language page"
        fi
    done
    ;;
"" | -*)
    echo "usage: $0 --repo | IMAGE" >&2; exit 2 ;;
*)
    if docker run --rm --entrypoint sh "$1" -c 'locale -a | grep -qx de_DE.UTF-8' >/dev/null 2>&1; then
        ok "$1: locale -a lists de_DE.UTF-8"
    else
        bad "$1: locale -a does not list de_DE.UTF-8"
    fi
    ;;
esac
exit "$fail"
