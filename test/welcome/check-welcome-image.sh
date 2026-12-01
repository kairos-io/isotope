#!/usr/bin/env bash
# The checks are strings that the image's sh runs, on purpose.
# shellcheck disable=SC2016
# Sengu Welcome in a built image: the binary of the variant's build, the app
# list, the session line that starts it at first login and the window rule that
# floats it; on COSMIC, no cosmic-initial-setup but its layouts. For the agent
# image, the opposite: no sengu-welcome and nothing that starts it.
#
#   test/welcome/check-welcome-image.sh IMAGE FLAVOR
#
# FLAVOR is sway, i3, cosmic, niri or agent. sway, cosmic and niri get the
# Wayland-only build (no libX11); i3 the build with X11, whose libraries the
# image has.
set -euo pipefail

usage() { echo "usage: $0 IMAGE FLAVOR" >&2; exit 2; }
[ $# -eq 2 ] || usage
IMAGE="$1"
FLAVOR="$2"
case "$FLAVOR" in sway|i3|cosmic|niri|agent) ;; *) usage ;; esac

fail=0
run() { docker run --rm --entrypoint sh "$IMAGE" -c "$1"; }
check() {
    local desc="$1"; shift
    if run "$*" >/dev/null 2>&1; then
        echo "PASS: $desc"
    else
        echo "FAIL: $desc"; fail=1
    fi
}

# Session configuration lines, without comments.
active='grep -rhsv "^[[:space:]]*\(#\|//\)"'
# Every file a variant's session reads its start-up lines from.
case "$FLAVOR" in
    sway)        conf="/etc/sway" ;;
    i3|agent)    conf="/etc/i3" ;;
    niri)        conf="/etc/niri" ;;
    cosmic)      conf="/etc/xdg/autostart" ;;
esac

if [ "$FLAVOR" = agent ]; then
    check "agent: no /usr/bin/sengu-welcome" '! test -e /usr/bin/sengu-welcome'
    check "agent: no app list" '! test -e /usr/share/sengu/first-run-apps.list'
    check "agent: no sengu-first-run-apps" '! test -e /usr/bin/sengu-first-run-apps'
    check "agent: the session starts neither sengu-welcome nor sengu-first-run-apps" \
        "! $active /etc/i3 /etc/xdg/autostart | grep -q -e 'sengu-welcome' -e 'sengu-first-run-apps'"
    exit "$fail"
fi

# A program, not the notification script of the same name it replaces: ldd
# lists its libraries (libwayland-client, which both builds link).
check "/usr/bin/sengu-welcome is the Gio program" \
    'test -x /usr/bin/sengu-welcome && ldd /usr/bin/sengu-welcome 2>&1 | grep -q libwayland-client'
check "sengu-welcome: its libraries resolve" \
    'test -x /usr/bin/sengu-welcome && ! ldd /usr/bin/sengu-welcome 2>&1 | grep -q "not found"'
if [ "$FLAVOR" = i3 ]; then
    check "i3: the X11 build (links libX11)" 'ldd /usr/bin/sengu-welcome 2>&1 | grep -q libX11'
else
    check "$FLAVOR: the Wayland build (no libX11)" \
        'ldd /usr/bin/sengu-welcome 2>&1 | grep -q libwayland-client && ! ldd /usr/bin/sengu-welcome 2>&1 | grep -q libX11'
fi
check "the app list /usr/share/sengu/first-run-apps.list is installed" \
    'test -s /usr/share/sengu/first-run-apps.list'
# sengu-welcome's own usage, not sengu's "unknown command" (also 2).
check "'sengu welcome --nonsense' exits 2 with sengu-welcome's usage" \
    'out=$(sengu welcome --nonsense 2>&1); [ $? -eq 2 ] && echo "$out" | grep -q "usage: sengu-welcome"'
check "sengu-first-run-apps opens the Apps page" \
    'test -x /usr/bin/sengu-first-run-apps && grep -qx "exec sengu welcome apps" /usr/bin/sengu-first-run-apps'

case "$FLAVOR" in
    sway)
        check "sway: the session starts 'sengu-welcome --login'" \
            "$active $conf | grep -qx 'exec sengu-welcome --login'"
        check "sway: sengu-welcome floats" \
            "$active $conf | grep -qx 'for_window \[app_id=\"sengu-welcome\"\] floating enable'"
        ;;
    i3)
        check "i3: the session starts 'sengu-welcome --login'" \
            "$active $conf | grep -qx 'exec --no-startup-id sengu-welcome --login'"
        check "i3: sengu-welcome floats" \
            "$active $conf | grep -qx 'for_window \[class=\"sengu-welcome\"\] floating enable'"
        ;;
    niri)
        check "niri: the session starts 'sengu-welcome --login'" \
            "$active $conf | grep -qx 'spawn-at-startup \"sengu-welcome\" \"--login\"'"
        check "niri: sengu-welcome floats" \
            "$active $conf | tr -d '\n' | grep -q 'window-rule {[^}]*match app-id=\"[\\^]sengu-welcome[\$]\"[^}]*open-floating true[^}]*}'"
        ;;
    cosmic)
        check "COSMIC: the session starts 'sengu-welcome --login'" \
            "grep -qx 'Exec=sengu-welcome --login' /etc/xdg/autostart/sengu-welcome.desktop"
        check "COSMIC: no cosmic-initial-setup autostart" \
            '! test -e /etc/xdg/autostart/com.system76.CosmicInitialSetup.desktop'
        check "COSMIC: no /usr/bin/cosmic-initial-setup" '! test -e /usr/bin/cosmic-initial-setup'
        check "COSMIC: the layouts the Layout page reads are installed" \
            'test -e /usr/share/cosmic-layouts/bottom-panel'
        ;;
esac
check "$FLAVOR: the session no longer starts sengu-first-run-apps --login" \
    "! $active $conf | grep -q 'sengu-first-run-apps'"
# Every other line that names it must pass the exact token --login (bare,
# or quoted as niri's spawn-at-startup does); the float rules are exempt.
login_token='(^|[[:space:]"])--login("|[[:space:]]|$)'
check "$FLAVOR: the session starts sengu-welcome only with --login" \
    "! $active $conf | grep 'sengu-welcome' | grep -v -e 'for_window' -e 'match app-id' | grep -vE '$login_token' | grep -q ."

exit "$fail"
