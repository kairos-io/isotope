#!/usr/bin/env bash
# The hidden boot menu: grubmenu.cfg hides GRUB's menu (timeout_style=hidden,
# one second for Esc, F4 or Shift) unless sengu_boot_menu=show is in
# (COS_STATE)/sengu/bootmenu.env or the last update did not start (Kairos'
# boot assessment); `sengu boot-menu` and Sengu System change it through
# sengu-updated (cmd/sengu/bootmenu.go).
#
#   test/boot/check-boot-menu.sh --repo    the tree: the GRUB block, its
#                                          names and paths held equal to the
#                                          daemon's, the order of the checks
#                                          (CI)
#   test/boot/check-boot-menu.sh IMAGE     a built image (any flavor): the
#                                          installed grubmenu.cfg has the
#                                          block and parses, and the CLI
#                                          knows `boot-menu`
set -euo pipefail
cd "$(dirname "$0")/../.."

fail=0
pass() { echo "PASS: $*"; }
bad()  { echo "FAIL: $*"; fail=1; }
check() { # check DESC CMD...
    local d="$1"; shift
    if "$@" >/dev/null 2>&1; then pass "$d"; else bad "$d"; fi
}

menu=rootfs/common/etc/kairos/branding/grubmenu.cfg
go=cmd/sengu/bootmenu.go

repo_mode() {
    check "grubmenu.cfg hides the menu" grep -qx '        set timeout_style=hidden' "$menu"
    check "with one second to press Esc, F4 or Shift" grep -qx '        set timeout=1' "$menu"
    check "it reads only sengu_boot_menu from the setting block" grep -qF 'load_env -f (${menu_blk})/sengu/bootmenu.env sengu_boot_menu' "$menu"
    check "the block's path is the daemon's" grep -qE '^[[:space:]]+bootMenuFile = "sengu/bootmenu.env"$' "$go"
    check "the variable is the daemon's" grep -qF 'const bootMenuVar = "sengu_boot_menu"' "$go"
    check "show keeps the menu" grep -qF 'if [ "${sengu_boot_menu}" != "show" ]; then' "$menu"
    check "a failed update keeps the menu (both boot assessment sentinels)" sh -c "
        grep -qF 'load_env -f (\${menu_blk})/boot_assessment enable_boot_assessment boot_assessment_tentative' $menu &&
        grep -qF 'if [ \"\${enable_boot_assessment}\" = \"yes\" ]; then' $menu &&
        grep -qF 'if [ \"\${boot_assessment_tentative}\" = \"yes\" ]; then' $menu &&
        grep -qF 'if [ -z \"\${sengu_boot_failed}\" ]; then' $menu"
    check "the hidden block is the file's last part (after the theme and the boot details entry)" sh -c \
        "[ \$(grep -n 'set timeout_style=hidden' $menu | cut -d: -f1) -gt \$(grep -n 'menuentry' $menu | tail -1 | cut -d: -f1) ]"
    check "the live ISO menus are not touched" sh -c "! grep -l 'timeout_style=hidden' auroraboot/*.tmpl"
    check "the daemon's methods are in its introspection" sh -c \
        "grep -q '<method name=\"BootMenuStatus\">' cmd/sengu/dbus.go && grep -q '<method name=\"SetBootMenu\">' cmd/sengu/dbus.go"
    check "SetBootMenu asks the settings action" grep -qF 'a.s.authorize(sender, actionSettings)' "$go"
    check "the kairos stage installs grubmenu.cfg (every flavor)" grep -qF 'COPY rootfs/common/etc/kairos/branding/grubmenu.cfg /etc/kairos/branding/grubmenu.cfg' Dockerfile
}

image_mode() {
    local img="$1" out
    echo "image $img"
    run_in() { docker run --rm --entrypoint sh "$img" -c "$1"; }
    if run_in "grep -qx '        set timeout_style=hidden' /etc/kairos/branding/grubmenu.cfg" >/dev/null 2>&1; then
        pass "the installed grubmenu.cfg hides the menu"
    else
        bad "the installed grubmenu.cfg hides the menu"
    fi
    # GRUB's own parser, where the image has it.
    if out=$(run_in 'c=$(command -v grub2-script-check || command -v grub-script-check || true); [ -z "$c" ] && { echo "no grub-script-check"; exit 0; }; "$c" /etc/kairos/branding/grubmenu.cfg && echo parsed' 2>&1); then
        pass "grubmenu.cfg: $out"
    else
        bad "grubmenu.cfg does not parse"
        printf '%s\n' "$out" | sed 's/^/    /'
    fi
    if run_in 'sengu boot-menu help | grep -q "hold\|Shift"' >/dev/null 2>&1; then
        pass "sengu knows boot-menu"
    else
        bad "sengu knows boot-menu"
    fi
}

case "${1:-}" in
--repo) repo_mode ;;
"") echo "usage: $0 --repo | IMAGE" >&2; exit 2 ;;
*) image_mode "$1" ;;
esac
if [ "$fail" -eq 0 ]; then echo "all boot menu checks passed"; fi
exit "$fail"
