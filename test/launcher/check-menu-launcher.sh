#!/bin/sh
# The fakes are scripts written out in single quotes, on purpose.
# shellcheck disable=SC2016,SC2015
# Tests for sengu-menu: the launcher first, --list, sub-choices, Power.
#
#   test/launcher/check-menu-launcher.sh
#
# Runs itself in an alpine container (it writes /etc/sengu/session), with
# fakes on PATH that record their argv to $T/ran.
set -u

repo="$(cd "$(dirname "$0")/../.." && pwd)"

if [ "${1:-}" != --inside ]; then
    exec docker run --rm -v "$repo:/src:ro" alpine:3.22 sh /src/test/launcher/check-menu-launcher.sh --inside
fi

fail=0
ok()  { echo "ok: $*"; }
err() { echo "FAIL: $*"; fail=1; }
expect() {
    if [ "$2" = "$3" ]; then ok "$1"; else err "$1: got [$2], want [$3]"; fi
}

T=$(mktemp -d)
B="$T/bin"
mkdir -p "$B" /etc/sengu
export T
PATH="$B:$PATH"
MENU="$repo/rootfs/common/usr/bin/sengu-menu"
export SENGU_LIVE_MARKER="$T/live"
session() { printf 'DESKTOP_NAME=%s\n' "$1" > /etc/sengu/session; }
session Sway

fake() { printf '#!/bin/sh\n%s\n' "$2" > "$B/$1"; chmod +x "$B/$1"; }
rec() { fake "$1" 'echo "${0##*/}${1:+ $*}" >> "$T/ran"'; }
# sengu: launcher toggle exits $T/launcher-exit (default 0).
fake sengu 'echo "sengu $*" >> "$T/ran"
[ "$1 $2" = "launcher toggle" ] && exit "$(cat "$T/launcher-exit" 2>/dev/null || echo 0)"
exit 0'
fake sengu-pick 'echo "sengu-pick $*" >> "$T/ran"; cat > "$T/pick.in"; exit 1'
for c in swaymsg i3-msg niri loginctl systemctl grim cosmic-screenshot sengu-power-menu cosmic-osd; do rec "$c"; done
fake slurp 'echo "slurp" >> "$T/ran"; echo 0,0 1x1'
fake wl-copy 'cat >/dev/null'
cp "$repo/rootfs/common/usr/bin/sengu-not-live" "$B/"

run() {
    rm -f "$T/ran" "$T/pick.in"
    "$MENU" "$@" >"$T/out" 2>&1
    echo "rc=$?" >> "$T/rc"
    cat "$T/ran" 2>/dev/null
}

# launcher answers
echo 0 > "$T/launcher-exit"
expect "launcher answers" "$(run)" "sengu launcher toggle"
# fallback on 127 and on 3
for code in 127 3; do
    echo "$code" > "$T/launcher-exit"
    run >/dev/null
    if grep -q '^sengu-pick' "$T/ran" && grep -q '^Apps' "$T/pick.in"; then
        ok "fallback on exit $code shows the list"
    else err "fallback on exit $code: no list"; fi
done
# The launcher started by `sengu launcher toggle` is resident and detached:
# sengu-menu returns at once, and that launcher's later exit (a crash, the
# logout's SIGTERM) never brings up the list.
fake sengu 'echo "sengu $*" >> "$T/ran"
if [ "$1 $2" = "launcher toggle" ]; then
    (sleep 3; echo "launcher exited 1" >> "$T/ran"; exit 1) </dev/null >/dev/null 2>&1 &
    exit 0
fi
exit 0'
start=$(date +%s)
run >/dev/null
took=$(( $(date +%s) - start ))
# Whole seconds from date +%s: a prompt return can read 1, a wait for the
# child (3 s) reads 3 or more.
[ "$took" -le 1 ] && ok "sengu-menu does not wait for the resident launcher" || err "sengu-menu took ${took}s"
sleep 4
expect "a late launcher exit shows no list" "$(cat "$T/ran")" "sengu launcher toggle
launcher exited 1"
fake sengu 'echo "sengu $*" >> "$T/ran"
[ "$1 $2" = "launcher toggle" ] && exit "$(cat "$T/launcher-exit" 2>/dev/null || echo 0)"
exit 0'
# toggle twice
echo 0 > "$T/launcher-exit"
rm -f "$T/ran"; "$MENU"; "$MENU"
expect "toggle twice" "$(cat "$T/ran")" "sengu launcher toggle
sengu launcher toggle"
# SENGU_MENU_LIST forces the list
SENGU_MENU_LIST=1 run >/dev/null
grep -q '^sengu-pick Sengu' "$T/ran" && ok "SENGU_MENU_LIST=1 forces the list" || err "SENGU_MENU_LIST=1"

# --list
fake sengu-system 'exit 0'; fake sengu-clipboard 'exit 0'; fake restic 'exit 0'
tab=$(printf '\t')
names() { cut -f1; }
want="Apps
Install apps
Wi-Fi
Bluetooth
Audio
Capture
Emoji
Night light
Clipboard
System
Update
Backup
Help
Power"
out=$("$MENU" --list)
expect "--list names on Sway" "$(printf '%s\n' "$out" | names)" "$want"
case "$(printf '%s\n' "$out" | sed -n 1p)" in "Apps${tab}"?*) ok "--list glyph after a tab" ;; *) err "--list glyph" ;; esac
run --list >/dev/null; [ ! -e "$T/ran" ] && ok "--list runs nothing" || err "--list ran $(cat "$T/ran")"
session COSMIC
case "$("$MENU" --list | names)" in *"Night light"*) err "COSMIC lists Night light" ;; *) ok "no Night light on COSMIC" ;; esac
session Sway
fake sengu-live-install 'exit 0'; touch "$T/live"
expect "live: Install Sengu first" "$("$MENU" --list | names | sed -n 1p)" "Install Sengu"
rm -f "$T/live" "$B/sengu-live-install"

# Capture
session Sway
run Capture area >/dev/null
expect "Capture area on Sway" "$(cat "$T/ran")" "slurp
grim -g 0,0 1x1 -"
session COSMIC
expect "Capture area on COSMIC" "$(run Capture area)" "cosmic-screenshot"
expect "Capture whole on COSMIC" "$(run Capture whole)" "cosmic-screenshot --interactive=false"
grep -q sengu-pick "$T/ran" && err "Capture picked" || ok "Capture skips the picker"

# Power
export XDG_SESSION_ID=7
session Sway;  expect "Power logout Sway" "$(run Power logout)" "swaymsg exit"
session i3;    expect "Power logout i3" "$(run Power logout)" "i3-msg exit"
session niri;  expect "Power logout niri" "$(run Power logout)" "niri msg action quit --skip-confirmation"
session COSMIC; expect "Power logout COSMIC" "$(run Power logout)" "loginctl terminate-session 7"
XDG_SESSION_ID= ; expect "Power logout COSMIC without a session ID" "$(run Power logout)" "cosmic-osd log-out"
unset XDG_SESSION_ID; expect "Power logout COSMIC with XDG_SESSION_ID unset" "$(run Power logout)" "cosmic-osd log-out"
export XDG_SESSION_ID=7
expect "Power poweroff" "$(run Power poweroff)" "systemctl poweroff"
expect "Power restart" "$(run Power restart)" "systemctl reboot"
expect "Power suspend" "$(run Power suspend)" "systemctl suspend"
expect "Power lock" "$(run Power lock)" "loginctl lock-session"
expect "Power lock rc" "$(tail -n1 "$T/rc")" "rc=0"
touch "$T/live"
expect "Power lock on live does nothing" "$(run Power lock)" ""
expect "Power lock on live rc" "$(tail -n1 "$T/rc")" "rc=0"
rm -f "$T/live"
session Sway
expect "Power with no choice on Sway" "$(run Power)" "sengu-power-menu"

# Update and Backup choices run once: no picker, no Sengu System page, one terminal
fake foot 'shift 3; printf "%s\n" "$1" >> "$T/term"'
tcase() { # entry choice want
    rm -f "$T/term"; run "$1" "$2" >/dev/null; sleep 0.5
    if grep -q '^sengu-pick' "$T/ran" 2>/dev/null; then err "$1 $2 picked"; return; fi
    if grep -q '^sengu system' "$T/ran" 2>/dev/null; then err "$1 $2 opened Sengu System"; return; fi
    n=$(wc -l < "$T/term" 2>/dev/null || echo 0)
    [ "$n" -eq 1 ] || { err "$1 $2: $n terminals, want 1"; return; }
    case "$(cat "$T/term")" in *"$3"*) ok "$1 $2" ;; *) err "$1 $2: term [$(cat "$T/term")]" ;; esac
}
for sys in present absent; do
    if [ "$sys" = present ]; then fake sengu-system 'exit 0'; else rm -f "$B/sengu-system"; fi
    echo "sengu-system $sys"
    tcase Update check "sengu status"
    tcase Update install "sengu upgrade"
    tcase Update rollback "sengu rollback"
    tcase Backup now "sengu backup ||"
    tcase Backup status "sengu backup status"
done

exit "$fail"
