#!/bin/sh
# sengu-first-run-apps is the old name of the first-run app picker, kept so
# habits, menus and old configs keep working. By hand it opens Sengu
# Welcome's Apps page (`sengu welcome apps`); as the login hook of a config
# from before Sengu Welcome (`--login`) it is `sengu-welcome --login`,
# which opens nothing once the user went through it or skipped it. The login
# gate and its stamps are Sengu Welcome's (cmd/sengu-welcome/, its Go tests).
# Runs in an Alpine container, with fake sengu and sengu-welcome that log
# their arguments.
#
#   test/first-run/check-first-run-apps.sh            run in alpine (docker)
#   test/first-run/check-first-run-apps.sh --inner    run here
set -eu

if [ "${1:-}" != --inner ]; then
    repo=$(cd "$(dirname "$0")/../.." && pwd)
    exec docker run --rm -v "$repo:/src:ro" "${ALPINE_IMAGE:-alpine:3.22}" \
        sh /src/test/first-run/check-first-run-apps.sh --inner
fi

src=${SRC:-/src}
work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT
mkdir -p "$work/bin"
printf '#!/bin/sh\necho "sengu $*" > "%s/log"\n' "$work" > "$work/bin/sengu"
printf '#!/bin/sh\necho "sengu-welcome $*" > "%s/log"\n' "$work" > "$work/bin/sengu-welcome"
chmod +x "$work/bin/sengu" "$work/bin/sengu-welcome"
PATH="$work/bin:$PATH"

fail=0
# ARGS|WANT
for c in "|sengu welcome apps" "--login|sengu-welcome --login"; do
    args=${c%%|*} want=${c#*|}
    : > "$work/log"
    # shellcheck disable=SC2086
    sh "$src/rootfs/common/usr/bin/sengu-first-run-apps" $args
    got=$(cat "$work/log")
    if [ "$got" = "$want" ]; then
        echo "PASS: sengu-first-run-apps $args runs '$want'"
    else
        echo "FAIL: sengu-first-run-apps $args ran [$got], want [$want]" >&2; fail=1
    fi
done
exit "$fail"
