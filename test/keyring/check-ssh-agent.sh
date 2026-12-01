#!/usr/bin/env bash
# The session's SSH agent: gcr-ssh-agent on its user socket
# ($XDG_RUNTIME_DIR/gcr/ssh), which wraps OpenSSH's ssh-agent and unlocks
# keys with passphrases kept in the login keyring, asked for once by
# gcr-prompter.
#
#   test/keyring/check-ssh-agent.sh --repo    the tree: the hooks, the
#                                             sessions that source them, the
#                                             Dockerfile wiring and the agent
#                                             removal (CI)
#   test/keyring/check-ssh-agent.sh IMAGE     a built image: the socket is
#                                             enabled, the programs and their
#                                             libraries are there, the hooks
#                                             set SSH_AUTH_SOCK, and keys go
#                                             through gcr-ssh-agent to
#                                             OpenSSH's agent; nothing on the
#                                             agent image
set -euo pipefail
cd "$(dirname "$0")/../.."

fail=0
pass() { echo "PASS: $*"; }
bad()  { echo "FAIL: $*"; fail=1; }
check() { # check DESC CMD...
    local d="$1"; shift
    if "$@" >/dev/null 2>&1; then pass "$d"; else bad "$d"; fi
}

hook=etc/profile.d/sengu-ssh-agent.sh
envd=usr/lib/environment.d/60-sengu-ssh-agent.conf
sock=usr/lib/systemd/user/gcr-ssh-agent.socket
link=etc/systemd/user/sockets.target.wants/gcr-ssh-agent.socket

# hook_value UID [VAR=VALUE...]: what the hook leaves in SSH_AUTH_SOCK, run by
# sh with a clean environment, the socket unit's path pointed at a file that
# exists, and id answering UID.
hook_value() {
    local uid="$1"; shift
    local d; d=$(mktemp -d)
    : > "$d/gcr-ssh-agent.socket"
    printf '#!/bin/sh\necho %s\n' "$uid" > "$d/id"; chmod +x "$d/id"
    sed "s|/usr/lib/systemd/user/gcr-ssh-agent.socket|$d/gcr-ssh-agent.socket|" "rootfs/common/$hook" > "$d/hook.sh"
    env -i PATH="$d:/usr/bin:/bin" "$@" sh -c ". '$d/hook.sh'; printf '%s' \"\${SSH_AUTH_SOCK:-}\""
    rm -rf "$d"
}

repo_mode() {
    local C=rootfs/common
    check "the profile.d hook exists" test -f "$C/$hook"
    check "the environment.d file points at the gcr socket" grep -qx 'SSH_AUTH_SOCK=${XDG_RUNTIME_DIR}/gcr/ssh' "$C/$envd"
    check "a desktop session gets the gcr socket" \
        test "$(hook_value 1000 XDG_RUNTIME_DIR=/run/user/1000)" = /run/user/1000/gcr/ssh
    check "an agent already set wins" \
        test "$(hook_value 1000 XDG_RUNTIME_DIR=/run/user/1000 SSH_AUTH_SOCK=/tmp/mine)" = /tmp/mine
    check "an SSH login without a forwarded agent gets none" \
        test -z "$(hook_value 1000 XDG_RUNTIME_DIR=/run/user/1000 SSH_CONNECTION='10.0.0.2 5000 10.0.0.1 22')"
    check "root gets none" test -z "$(hook_value 0 XDG_RUNTIME_DIR=/run/user/0)"
    check "no XDG_RUNTIME_DIR, no agent" test -z "$(hook_value 1000)"
    check "the hook passes sh -n" sh -n "$C/$hook"
    check "sway's start-desktop sources the hook" grep -qx '\[ -f /etc/profile.d/sengu-ssh-agent.sh \] && . /etc/profile.d/sengu-ssh-agent.sh' rootfs/sway/usr/bin/start-desktop
    check "i3's start-desktop sources the hook" grep -qx '\[ -f /etc/profile.d/sengu-ssh-agent.sh \] && . /etc/profile.d/sengu-ssh-agent.sh' rootfs/i3/usr/bin/start-desktop
    check "sengu-niri-session sources the hook" grep -qx '\[ -r /etc/profile.d/sengu-ssh-agent.sh \] && . /etc/profile.d/sengu-ssh-agent.sh' rootfs/niri/usr/bin/sengu-niri-session
    check "COSMIC's start-cosmic imports SSH_AUTH_SOCK when it is set" \
        grep -qF 'DCONF_PROFILE ${SSH_AUTH_SOCK:+SSH_AUTH_SOCK}' Dockerfile
    check "gcr is built with its SSH agent and the GTK prompter" sh -c \
        "grep -q -- '-Dgtk=true' Dockerfile && grep -q -- '-Dssh_agent=true -Dsystemd=enabled' Dockerfile"
    check "gcr compiles in Hadron's OpenSSH paths" sh -c \
        "grep -qF 'SSH_AGENT_EXECUTABLE \"/usr/bin/ssh-agent\"' Dockerfile && grep -qF 'SSH_ADD_EXECUTABLE \"/usr/bin/ssh-add\"' Dockerfile"
    check "desktop-default enables the socket for every user" sh -c \
        "grep -q 'systemctl --global enable gcr-ssh-agent.socket' Dockerfile && grep -q 'test -L /$link' Dockerfile"
    check "the server takes neither hook" sh -c \
        "! sed -n '/^FROM scratch AS server-config/,/^FROM /p' Dockerfile | grep -q -e sengu-ssh-agent -e environment.d"
    check "the agent removes the socket, its link, the units, the hooks and the prompter" sh -c "
        grep -q '/$sock' Dockerfile.agent && grep -q '/$link' Dockerfile.agent &&
        grep -q '/usr/lib/systemd/user/gcr-ssh-agent.service' Dockerfile.agent &&
        grep -q '/$hook' Dockerfile.agent && grep -q '/$envd' Dockerfile.agent &&
        grep -q 'org.gnome.keyring.SystemPrompter.service' Dockerfile.agent"
}

image_mode() {
    local img="$1" flavor
    flavor=$(docker run --rm --entrypoint sh "$img" -c 'sed -n "s/^FLAVOR=//p" /etc/sengu/release')
    echo "image $img, flavor ${flavor:-unknown}"
    in_image() { # in_image DESC CMD [docker run options...]
        local d="$1" c="$2"; shift 2
        if docker run --rm "$@" --entrypoint sh "$img" -c "$c" >/dev/null 2>&1; then pass "$d"; else bad "$d"; fi
    }
    if [ "$flavor" = agent ]; then
        in_image "the agent has no SSH agent socket, link, units or hooks" \
            "! test -e /$sock && ! test -e /$link && ! test -e /usr/lib/systemd/user/gcr-ssh-agent.service && ! test -e /$hook && ! test -e /$envd"
        in_image "the agent has no prompter D-Bus service" \
            "! test -e /usr/share/dbus-1/services/org.gnome.keyring.SystemPrompter.service"
        return
    fi
    in_image "the socket is enabled for every user" "test -L /$link && test -f /$sock"
    in_image "the socket listens at \$XDG_RUNTIME_DIR/gcr/ssh" "grep -qx 'ListenStream=%t/gcr/ssh' /$sock"
    in_image "OpenSSH's ssh-agent and ssh-add are there" "test -x /usr/bin/ssh-agent && test -x /usr/bin/ssh-add"
    in_image "gcr-ssh-agent is the unit's program and its libraries resolve" \
        "a=\$(sed -n 's/^ExecStart=\([^ ]*\) .*/\1/p' /usr/lib/systemd/user/gcr-ssh-agent.service) && test -x \"\$a\" && ! ldd \"\$a\" | grep -q 'not found' && grep -q /usr/bin/ssh-agent \"\$a\""
    in_image "gcr-prompter is the D-Bus service's program and its libraries resolve" \
        "p=\$(sed -n 's/^Exec=//p' /usr/share/dbus-1/services/org.gnome.keyring.SystemPrompter.service) && test -x \"\$p\" && ! ldd \"\$p\" | grep -q 'not found'"
    in_image "a desktop login shell gets SSH_AUTH_SOCK" \
        "XDG_RUNTIME_DIR=/run/user/1000; export XDG_RUNTIME_DIR; . /$hook; test \"\$SSH_AUTH_SOCK\" = /run/user/1000/gcr/ssh" --user 1000
    in_image "the user's systemd services get SSH_AUTH_SOCK" \
        "g=\$(ls /usr/lib/systemd/user-environment-generators/*environment-d-generator* | head -1) && XDG_RUNTIME_DIR=/run/user/1000 \"\$g\" | grep -qx 'SSH_AUTH_SOCK=/run/user/1000/gcr/ssh'" --user 1000
    # gcr-ssh-agent on a private session bus, a key without a passphrase
    # added through it and listed back: it reached OpenSSH's agent.
    local out
    if out=$(docker run --rm --entrypoint sh "$img" -c '
        set -e
        a=$(sed -n "s/^ExecStart=\([^ ]*\) .*/\1/p" /usr/lib/systemd/user/gcr-ssh-agent.service)
        d=$(mktemp -d); mkdir "$d/gcr"
        ssh-keygen -q -t ed25519 -N "" -C sengu-check -f "$d/key"
        dbus-run-session -- sh -c "
            \"$a\" \"$d/gcr\" & sleep 2
            export SSH_AUTH_SOCK=\"$d/gcr/ssh\"
            test -S \"\$SSH_AUTH_SOCK\"
            ssh-add \"$d/key\"
            ssh-add -l | grep -q sengu-check
        "' 2>&1); then
        pass "a key added through gcr-ssh-agent is listed by its ssh-agent"
    else
        bad "a key added through gcr-ssh-agent is listed by its ssh-agent"
        printf '%s\n' "$out" | sed 's/^/    /'
    fi
}

case "${1:-}" in
--repo) repo_mode ;;
"") echo "usage: $0 --repo | IMAGE" >&2; exit 2 ;;
*) image_mode "$1" ;;
esac
if [ "$fail" -eq 0 ]; then echo "all SSH agent checks passed"; fi
exit "$fail"
