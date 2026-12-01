#!/bin/sh
# The fakes are scripts written out in single quotes, on purpose.
# shellcheck disable=SC2016
# Tests for the Extensions entry of sengu-menu and the sengu-ext rows of
# sengu-help.
#
#   test/extensions/check-extensions-menu.sh
#
# Runs itself in an alpine container (it writes /etc/sengu/session),
# with fakes for sengu-ext, sengu-pick and the terminal (foot). It checks:
#   1. a catalog entry without ✓ runs `sengu ext install NAME` in a terminal,
#      one with ✓ runs `sengu ext remove NAME`, and "Install from a URL…"
#      runs `sengu ext install -`;
#   2. a cancelled pick runs nothing, and a picked line whose name is not a
#      plain extension name never reaches the shell;
#   3. when sengu-ext cannot list the catalogs, a terminal shows why;
#   4. sengu-help lists sengu-ext only when it is installed;
#   5. the wiring: the sengu-ext link and the signature config in the
#      Dockerfile, and their removal in Dockerfile.agent.
set -u

repo="$(cd "$(dirname "$0")/../.." && pwd)"

if [ "${1:-}" != --inside ]; then
    exec docker run --rm -v "$repo:/src:ro" alpine:3.22 sh /src/test/extensions/check-extensions-menu.sh --inside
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
printf 'DESKTOP_NAME=Sway\n' > /etc/sengu/session

fake() { printf '#!/bin/sh\n%s\n' "$2" > "$B/$1"; chmod +x "$B/$1"; }
# sengu ext browse --menu prints $T/list, or fails without it. The menu
# and sengu-help show the entry only when the sengu-ext link exists.
fake sengu 'echo "sengu $*" >> "$T/ext.log"
[ "$1 $2 $3" = "ext browse --menu" ] || exit 0
[ -f "$T/list" ] || exit 1
cat "$T/list"'
fake sengu-ext 'exec sengu ext "$@"'
# sengu-pick: prints line $T/choice of its input, or cancels.
fake sengu-pick 'cat > "$T/pick.in"
[ -f "$T/choice" ] || exit 1
sed -n "$(cat "$T/choice")p" "$T/pick.in"'
# foot --app-id=floatterm sh -c CMD: records CMD.
fake foot 'shift 3; printf "%s\n" "$1" > "$T/term"'

menu() {
    rm -f "$T/term" "$T/pick.in"
    "$repo/rootfs/common/usr/bin/sengu-menu" Extensions
    # term runs in the background.
    i=0; while [ ! -s "$T/term" ] && [ $i -lt 20 ]; do sleep 0.05; i=$((i + 1)); done
    sed 's/; printf.*//' "$T/term" 2>/dev/null
}

printf '  tailscale — VPN\n✓ gpg — GnuPG\n  bad;rm — x\nInstall from a URL…\n' > "$T/list"
echo 1 > "$T/choice"
expect "a new extension is installed in a terminal" "$(menu)" "sengu ext install tailscale"
expect "the picker gets the catalog lines" "$(head -n 2 "$T/pick.in")" "  tailscale — VPN
✓ gpg — GnuPG"
echo 2 > "$T/choice"
expect "an installed extension is removed in a terminal" "$(menu)" "sengu ext remove gpg"
echo 4 > "$T/choice"
expect "Install from a URL asks in a terminal" "$(menu)" "sengu ext install -"
echo 3 > "$T/choice"
expect "a name with shell characters runs nothing" "$(menu)" ""
rm "$T/choice"
expect "a cancelled pick runs nothing" "$(menu)" ""
rm "$T/list"
expect "no catalog: a terminal shows why" "$(menu)" "sengu ext browse"

# --- sengu-help ------------------------------------------------------------
printf '# x\nBasics\tSuper + F1\tThis help\n' > "$T/sheet"
expect "sengu-help lists sengu ext" "$(SENGU_SHORTCUTS="$T/sheet" "$repo/rootfs/common/usr/bin/sengu-help" --text | grep -c 'sengu ext')" 2
rm "$B/sengu-ext"
expect "sengu-help hides sengu ext without it (agent)" "$(SENGU_SHORTCUTS="$T/sheet" "$repo/rootfs/common/usr/bin/sengu-help" --text | grep -c 'sengu ext')" 0
expect "sengu-help names the user guide under its title" "$(SENGU_SHORTCUTS="$T/sheet" "$repo/rootfs/common/usr/bin/sengu-help" --text | sed -n 2p)" "User guide: https://sengu.io/guide/"
expect "the About page opens the guide the sheet names" "$(sed -n 's/^const userGuideURL = "\(.*\)"$/\1/p' "$repo/cmd/sengu-system/page_other.go")" "https://sengu.io/guide/"
expect "sengu-help still ends with the update rows" "$(SENGU_SHORTCUTS="$T/sheet" "$repo/rootfs/common/usr/bin/sengu-help" --text | tail -n 1 | grep -c 'sengu upgrade')" 1

# --- wiring -----------------------------------------------------------------
# Every stage that installs sengu (the desktop and the server) links
# sengu-ext to it.
expect "the image links sengu-ext to sengu" "$(grep -c '^RUN ln -sf sengu /usr/bin/sengu-ext$' /src/Dockerfile)" "$(grep -c '^COPY --from=update-build /out/sengu /usr/bin/sengu$' /src/Dockerfile)"
expect "the polkit file declares the extensions action" "$(grep -c '<action id="io.kairos.sengu-update.extensions">' /src/rootfs/common/usr/share/polkit-1/actions/io.kairos.sengu-update.policy)" 1
expect "the Kairos config ignores extension signatures" "$(grep -c '^  ignore_signatures: true$' /src/rootfs/common/etc/kairos/90_sengu_extensions.yaml)" 1
expect "the default catalog list names Sengu's catalog, then hadron-layers" \
    "$(grep '^catalog=' /src/rootfs/common/etc/sengu/extensions.conf | tr '\n' ' ')" \
    "catalog=https://sengu.io/extensions.json catalog=https://kairos-io.github.io/hadron-layers/releases.json "
expect "the agent image removes sengu-ext and the extension config" \
    "$(grep -c 'rm -f /usr/bin/sengu-ext /etc/sengu/extensions.conf /etc/kairos/90_sengu_extensions.yaml /system/oem/93_sengu_extensions.yaml' /src/Dockerfile.agent)" 1

rm -rf "$T"
[ "$fail" -eq 0 ] && echo "all extensions menu tests passed"
exit "$fail"
