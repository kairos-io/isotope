#!/usr/bin/env bash
# The inner scripts are strings that the container's sh expands, on purpose.
# shellcheck disable=SC2016,SC2317
# `sengu migrate` end to end, with the real mount namespace and overlayfs
# (see docs/superpowers/specs/2026-12-04-migrate-from-other-linux-design.md):
#
#   test/migrate/check-migrate.sh [DISTRO...]
#
# For each old system (ubuntu, fedora, opensuse, arch, omarchy: an Arch with
# Omarchy's home layout), a privileged container with one user, carla,
# writes an archive with `sengu migrate`; the check proves the home and
# /usr/local did not change and the old desktop's settings went to the moved
# folder. Then a container laid out as a fresh Sengu, with one user anna,
# restores it with `sengu restore --from` and the check reads the files
# back. Needs Docker with --privileged (CI's runners have it) and the
# network for the images and restic.
set -euo pipefail
cd "$(dirname "$0")/../.."

fail=0
pass() { echo "PASS: $*"; }
bad()  { echo "FAIL: $*"; fail=1; }

declare -A IMAGES=(
    [ubuntu]=docker.io/library/ubuntu:24.04
    [fedora]=registry.fedoraproject.org/fedora:41
    [opensuse]=registry.opensuse.org/opensuse/tumbleweed:latest
    [arch]=docker.io/library/archlinux:latest
    [omarchy]=docker.io/library/archlinux:latest
)
distros=("$@")
[ ${#distros[@]} -gt 0 ] || distros=(ubuntu fedora opensuse arch omarchy live)

W=$(mktemp -d)
cleanup() {
    # The containers ran as root: their files are root's.
    docker run --rm -v "$W:/w" docker.io/library/alpine:3.22 rm -rf /w/out /w/bin >/dev/null 2>&1 || true
    rm -rf "$W"
}
trap cleanup EXIT
mkdir -p "$W/bin" "$W/out"

# The same sengu and restic as the release archive: a static sengu, and
# restic at the Dockerfile's pin.
CGO_ENABLED=0 go build -trimpath -o "$W/bin/sengu" ./cmd/sengu
v=$(sed -n 's/^ARG RESTIC_VERSION=//p' Dockerfile)
curl -fsSL "https://github.com/restic/restic/releases/download/v$v/restic_${v}_linux_amd64.bz2" | bunzip2 > "$W/bin/restic"
chmod +x "$W/bin/restic"

# The old home: files to carry, caches to leave out, desktop settings to
# move, a Thunderbird profile for its Flatpak.
old_home='
set -e
echo "carla:x:1000:1000:Carla:/home/carla:/bin/bash" >> /etc/passwd
echo "carla:x:1000:" >> /etc/group
h=/home/carla
mkdir -p $h/Documents $h/.cache/big $h/.config/nvim $h/.config/dconf $h/.config/autostart \
    $h/.thunderbird/p $h/.local/share/applications
echo "chapter one" > $h/Documents/thesis.txt
echo cache > $h/.cache/big/blob
echo "set number" > $h/.config/nvim/init.lua
echo gnome > $h/.config/dconf/user
printf "[Desktop Entry]\nExec=old\n" > $h/.config/autostart/old.desktop
echo mail > $h/.thunderbird/p/prefs.js
if [ "$OMARCHY" = 1 ]; then
    mkdir -p $h/.local/share/omarchy/default/bash $h/.config/hypr
    echo "echo omarchy" > $h/.local/share/omarchy/default/bash/rc
    echo "source ~/.local/share/omarchy/default/bash/rc" > $h/.bashrc
    echo "bind = SUPER, Return" > $h/.config/hypr/hyprland.conf
    printf "[Desktop Entry]\nName=Chat\nExec=chromium --app=https://chat.example.com\n" > $h/.local/share/applications/chat.desktop
fi
chown -R 1000:1000 $h
# A saved Wi-Fi network: iwd on Omarchy, NetworkManager elsewhere.
if [ "$OMARCHY" = 1 ]; then
    mkdir -p /var/lib/iwd
    printf "[Security]\nPassphrase=secret-home\n" > /var/lib/iwd/Home.psk
else
    mkdir -p /etc/NetworkManager/system-connections
    printf "[connection]\nid=Home\ntype=wifi\ninterface-name=wlan0\n\n[wifi]\nssid=Home\n\n[wifi-security]\nkey-mgmt=wpa-psk\npsk=secret-home\n" \
        > /etc/NetworkManager/system-connections/Home.nmconnection
fi
'
sums='find /home /usr/local -xdev -printf "%p %s %m %u\n" | sort; find /home /usr/local -xdev -type f -exec md5sum {} + | sort'

# live: Sengu's live desktop reads an old Ubuntu from the disk
# (--from-disk): its / and its /home are two ext4 file systems on loop
# devices, /home found through the old fstab. The check proves both are
# byte for byte the same afterwards (the read-only mounts skip the journal)
# and that nothing stays mounted.
live_case() {
    echo "== live (--from-disk)"
    local out
    if ! out=$(docker run --rm --privileged -v "$W/bin:/opt/sengu:ro" -v "$W/out:/out" docker.io/library/ubuntu:24.04 sh -c '
            set -e
            r=/tmp/oldroot h=/tmp/oldhome
            mkdir -p $r/etc/netplan $r/home $h/carla/Documents $h/carla/.config/dconf
            printf "NAME=\"Ubuntu\"\nPRETTY_NAME=\"Ubuntu 24.04 LTS\"\nID=ubuntu\n" > $r/etc/os-release
            printf "root:x:0:0::/root:/bin/bash\ncarla:x:1000:1000::/home/carla:/bin/bash\n" > $r/etc/passwd
            echo laptop > $r/etc/hostname
            printf "UUID=11111111-2222-3333-4444-555555555555 /home ext4 defaults 0 2\n" > $r/etc/fstab
            printf "network:\n  wifis:\n    NM-1:\n      access-points:\n        \"Home\":\n          auth:\n            key-management: psk\n            password: secret-home\n" > $r/etc/netplan/90-NM-1.yaml
            echo "chapter one" > $h/carla/Documents/thesis.txt
            echo gnome > $h/carla/.config/dconf/user
            chown -R 1000:1000 $h/carla
            mkfs.ext4 -q -d $r /tmp/root.img 64M
            mkfs.ext4 -q -d $h -U 11111111-2222-3333-4444-555555555555 /tmp/home.img 64M
            rdev=$(losetup -f --show /tmp/root.img); hdev=$(losetup -f --show /tmp/home.img)
            before=$(md5sum /tmp/root.img /tmp/home.img)
            rc=0
            printf "pw-123\n" | /opt/sengu/sengu migrate --from-disk --disk "$rdev" --to /out --password-stdin --yes || rc=$?
            after=$(md5sum /tmp/root.img /tmp/home.img)
            [ "$before" = "$after" ] && echo DISKS-UNCHANGED
            grep -q " /run/sengu/migrate" /proc/self/mountinfo || echo NOTHING-MOUNTED
            losetup -d "$rdev" "$hdev"
            [ $rc = 0 ] || exit $rc
            RESTIC_PASSWORD=pw-123 /opt/sengu/restic -r /out/laptop-sengu ls latest
        ' 2>&1); then
        bad "live: sengu migrate --from-disk failed"; echo "$out"; return
    fi
    local hb=/usr/local/.state/home.bind/carla
    for w in "Found Ubuntu 24.04 LTS on /dev/loop" DISKS-UNCHANGED NOTHING-MOUNTED "$hb/Documents/thesis.txt" \
             "$hb/Moved from Ubuntu/.config/dconf/user" /usr/local/sengu-backup/manifest/wifi/01-Home.nmconnection; do
        if grep -qF -- "$w" <<<"$out"; then pass "live: $w"; else bad "live: lacks $w"; echo "$out" | tail -20; fi
    done
}

for d in "${distros[@]}"; do
    if [ "$d" = live ]; then live_case; continue; fi
    img=${IMAGES[$d]:?unknown distro $d}
    omarchy=0; [ "$d" = omarchy ] && omarchy=1
    echo "== $d ($img)"
    if ! out=$(docker run --rm --privileged --hostname "old-$d" -e OMARCHY=$omarchy \
        -v "$W/bin:/opt/sengu:ro" -v "$W/out:/out" "$img" sh -c "
            $old_home
            ( $sums ) > /tmp/before
            printf 'pw-123\n' | /opt/sengu/sengu migrate --to /out --users carla --password-stdin --yes
            ( $sums ) > /tmp/after
            if [ \"\$(md5sum < /tmp/before)\" = \"\$(md5sum < /tmp/after)\" ]; then echo UNCHANGED; else cat /tmp/before /tmp/after; fi
            RESTIC_PASSWORD=pw-123 /opt/sengu/restic -r /out/old-$d-sengu ls latest
        " 2>&1); then
        bad "$d: sengu migrate failed"; echo "$out"; continue
    fi
    if grep -q '^UNCHANGED$' <<<"$out"; then pass "$d: the home and /usr/local did not change"; else bad "$d: the old system changed"; echo "$out"; fi
    hb=/usr/local/.state/home.bind/carla
    for p in /usr/local/sengu-backup/manifest/source /usr/local/sengu-backup/manifest/wifi/01-Home.nmconnection "$hb/Documents/thesis.txt" "$hb/.config/nvim/init.lua" \
             "$hb/Moved from */.config/dconf/user" "$hb/Moved from */README.txt" \
             "$hb/.var/app/org.mozilla.Thunderbird/.thunderbird/p/prefs.js"; do
        # shellcheck disable=SC2053
        if grep -qx -- "$p" <<<"$out" || grep -q -- "^${p//\*/.*}\$" <<<"$out"; then pass "$d: the archive has $p"; else bad "$d: the archive lacks $p"; fi
    done
    for p in "$hb/.cache/big/blob" "$hb/.config/dconf/user" "$hb/.thunderbird/p/prefs.js" "$hb/.local/share/omarchy/default/bash/rc"; do
        if grep -qx -- "$p" <<<"$out"; then bad "$d: the archive has $p"; else pass "$d: the archive leaves out $p"; fi
    done
    if [ "$omarchy" = 1 ]; then
        if grep -qx -- "$hb/Moved from Omarchy/.bashrc" <<<"$out" && ! grep -qx -- "$hb/.bashrc" <<<"$out"; then
            pass "$d: Omarchy's .bashrc is moved"; else bad "$d: Omarchy's .bashrc is not moved"; fi
    fi

    # A fresh Sengu: the persistent partition's layout, one user anna.
    if ! rout=$(docker run --rm -v "$W/bin:/opt/sengu:ro" -v "$W/out:/out" docker.io/library/ubuntu:24.04 sh -c "
            set -e
            cp /opt/sengu/restic /usr/bin/restic
            echo 'anna:x:1500:1500:Anna:/home/anna:/bin/bash' >> /etc/passwd
            echo 'anna:x:1500:' >> /etc/group
            mkdir -p /usr/local/.state/home.bind/anna
            echo sengu > /usr/local/.state/home.bind/anna/.bashrc
            printf 'pw-123\ny\ny\n' | /opt/sengu/sengu restore --from /out/old-$d-sengu
            cd /usr/local/.state/home.bind/anna
            cat Documents/thesis.txt .bashrc .var/app/org.mozilla.Thunderbird/.thunderbird/p/prefs.js
            ls 'Moved from '*/README.txt
            stat -c '%U %n' Documents/thesis.txt
            test ! -e .cache && test ! -e .config/dconf && echo CLEAN
            stat -c 'wifi %a %U' /etc/NetworkManager/system-connections/migrated-01-Home.nmconnection
            grep -q psk=secret-home /etc/NetworkManager/system-connections/migrated-01-Home.nmconnection && echo WIFI-PSK
        " 2>&1); then
        bad "$d: sengu restore failed"; echo "$rout"; continue
    fi
    for w in "made on" "into the home of anna" "1 saved Wi-Fi network" "Restored." "chapter one" "mail" \
             "anna Documents/thesis.txt" CLEAN "wifi 600 root" WIFI-PSK; do : "$rout"
        if grep -qF -- "$w" <<<"$rout"; then pass "$d: restore: $w"; else bad "$d: restore lacks: $w"; echo "$rout" | tail -8; fi
    done
    if grep -qx sengu <<<"$rout"; then pass "$d: Sengu's .bashrc stays"; else bad "$d: Sengu's .bashrc was replaced"; fi
done

[ "$fail" -eq 0 ] && echo "all migrate checks passed"
exit "$fail"
