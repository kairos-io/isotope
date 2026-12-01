#!/usr/bin/env bash
# Sengu's bash defaults: /etc/bash/sengu.sh (prompt, history, colours,
# aliases), /etc/inputrc, the ~/.bashrc that /etc/skel and the user
# tmpfiles line give every user, and bash-completion.
#
#   test/bash/check-bash-defaults.sh --repo   the tree: the prompt in each
#                                             state, run by this bash; a
#                                             folder named $(...) runs
#                                             nothing; the wiring (CI)
#   test/bash/check-bash-defaults.sh IMAGE    a built image (a desktop or
#                                             the server): a new user's
#                                             ~/.bashrc, a terminal's bash
#                                             loads the defaults and the
#                                             completion
set -euo pipefail
cd "$(dirname "$0")/../.."

fail=0
pass() { echo "PASS: $*"; }
bad()  { echo "FAIL: $*"; fail=1; }
check() { # check DESC CMD...
    local d="$1"; shift
    if "$@" >/dev/null 2>&1; then pass "$d"; else bad "$d"; fi
}

rc=rootfs/common/etc/bash/sengu.sh

# prompt_text TERM SCRIPT: the expanded PS1 lines after SCRIPT, colours and
# bash's \[ \] markers removed.
prompt_text() {
    local term="$1" script="$2" home
    home=$(mktemp -d)
    HOME=$home TERM=$term bash --norc --noprofile -i -c ". '$PWD/$rc'; $script; _sengu_prompt; printf '%s' \"\${PS1@P}\"" 2>/dev/null |
        sed -e 's/\x1b\[[0-9;]*m//g' -e 's/[\x01\x02\r]//g'
    rm -rf "$home"
}

repo_mode() {
    local t out
    t=$(mktemp -d)
    check "sengu.sh passes bash -n" bash -n "$rc"
    check "it does nothing in a script (not interactive)" bash -c ". '$rc'; [ -z \"\${_SENGU_BASH:-}\" ]"
    mkdir -p "$t/proj/.git" "$t/x/a/b/c/d"
    echo 'ref: refs/heads/feature/x' > "$t/proj/.git/HEAD"
    out=$(prompt_text xterm-256color "cd '$t/proj'; true")
    check "the first line has the folder and the branch" grep -q "proj feature/x$" <<<"$(head -1 <<<"$out")"
    check "the second line is the arrow" test "$(tail -1 <<<"$out")" = "❯ "
    out=$(prompt_text xterm-256color "cd '$t/proj'; (exit 3)")
    check "a failed command shows its status" grep -q '✗ 3' <<<"$out"
    out=$(prompt_text xterm-256color "cd '$t/x/a/b/c/d'")
    check "a deep folder shows its last three parts" grep -q '^…/b/c/d$' <<<"$(head -1 <<<"$out")"
    out=$(prompt_text linux "cd '$t/proj'; false")
    check "the Linux console gets ASCII marks" sh -c "printf '%s' '$out' | grep -q 'x 1' && [ \"\$(printf '%s' '$out' | tail -1)\" = '> ' ]"
    out=$(prompt_text xterm "_sengu_t0=\$((EPOCHSECONDS - 75))")
    check "a long command shows how long it took" grep -q 'took 1m15s' <<<"$out"
    out=$(prompt_text xterm "x=\${PS0@P}; [ -n \"\$_sengu_t0\" ] && [ -z \"\$x\" ] && echo T0OK >&2")
    check "PS0 records the start and prints nothing" sh -c \
        "HOME=$t TERM=xterm bash --norc -i -c '. $PWD/$rc; unset _sengu_t0; x=\${PS0@P}; [ -n \"\$_sengu_t0\" ] && [ -z \"\$x\" ]' 2>/dev/null"
    # No slash in the name, so the shortened folder keeps it whole; the
    # command would run in that folder.
    mkdir -p "$t/\$(touch pwned)"
    prompt_text xterm "cd '$t/\$(touch pwned)'" >/dev/null
    check "a folder named \$(...) runs nothing" test ! -e "$t/\$(touch pwned)/pwned"
    check "user@host only over SSH" sh -c \
        "! printf '%s' '$(prompt_text xterm true)' | grep -q '@' && printf '%s' '$(SSH_CONNECTION='1 2 3 4' prompt_text xterm true)' | grep -q '@'"
    check "SENGU_PROMPT=0 keeps bash's prompt" sh -c \
        "HOME=$t TERM=xterm SENGU_PROMPT=0 bash --norc -i -c '. $PWD/$rc; [ \"\$(type -t _sengu_prompt)\" != function ] && type ll' 2>/dev/null"
    check "an unknown command still exits 127" sh -c \
        "HOME=$t TERM=xterm bash --norc -i -c '. $PWD/$rc; nosuchcommand-sengu; [ \$? = 127 ]' 2>/dev/null"
    check "the skel ~/.bashrc sources /etc/bash.bashrc" grep -qx '\[ -r /etc/bash.bashrc \] && . /etc/bash.bashrc' rootfs/common/etc/skel/.bashrc
    check "the user tmpfiles line writes it only when missing, as the user" sh -c \
        "grep -q '^f %h/.bashrc 0644 - - - .*\\\\n\\[ -r /etc/bash.bashrc \\] && \\. /etc/bash.bashrc\\\\n\$' rootfs/common/usr/share/user-tmpfiles.d/sengu-bash.conf && ! grep -q '^C ' rootfs/common/usr/share/user-tmpfiles.d/sengu-bash.conf"
    check "inputrc does not bind Ctrl+H (Backspace in some terminals)" sh -c "! grep -q 'C-h' rootfs/common/etc/inputrc"
    check "both image stages copy bash-completion" sh -c "[ \$(grep -c '^COPY --from=bash-completion /bash-completion /' Dockerfile) = 2 ]"
    check "server-config copies the bash files" sh -c "
        sed -n '/^FROM scratch AS server-config/,/^FROM /p' Dockerfile > $t/sc &&
        grep -q 'etc/bash/sengu.sh' $t/sc && grep -q 'etc/inputrc' $t/sc &&
        grep -q 'etc/skel/.bashrc' $t/sc && grep -q 'sengu-bash.conf' $t/sc"
    rm -rf "$t"
}

image_mode() {
    local img="$1" out
    echo "image $img"
    if out=$(docker run --rm --entrypoint sh "$img" -c '
        set -eu
        test -f /etc/bash/sengu.sh && test -f /etc/inputrc && test -f /etc/skel/.bashrc
        test -L /etc/systemd/user/basic.target.wants/systemd-tmpfiles-setup.service
        test -f /usr/share/bash-completion/bash_completion
        useradd -m -u 1000 -s /bin/bash fixture
        mkdir -p -m 0700 /run/user/1000 && chown fixture: /run/user/1000
        rm -f /home/fixture/.bashrc
        su fixture -c "HOME=/home/fixture XDG_RUNTIME_DIR=/run/user/1000 systemd-tmpfiles --user --create"
        test "$(stat -c %U /home/fixture/.bashrc)" = fixture
        grep -qx "\[ -r /etc/bash.bashrc \] && . /etc/bash.bashrc" /home/fixture/.bashrc
        echo "# mine" > /home/fixture/.bashrc
        su fixture -c "HOME=/home/fixture XDG_RUNTIME_DIR=/run/user/1000 systemd-tmpfiles --user --create"
        test "$(cat /home/fixture/.bashrc)" = "# mine"
        rm /home/fixture/.bashrc
        su fixture -c "HOME=/home/fixture XDG_RUNTIME_DIR=/run/user/1000 systemd-tmpfiles --user --create"
        su fixture -c "cd /home/fixture && env -i HOME=/home/fixture TERM=xterm-256color PATH=/usr/bin:/bin bash -i -c \"[ \\\"\\\$_SENGU_BASH\\\" = 1 ] && type -t _sengu_prompt && complete -p -D | grep -q _comp_complete_load && test -f /usr/share/bash-completion/completions-core/ssh.bash && [ \\\$HISTSIZE = 50000 ]\"" 2>&1
    ' 2>&1); then
        pass "a new user gets ~/.bashrc (kept when theirs), and a terminal loads the defaults and completion"
    else
        bad "a new user gets ~/.bashrc (kept when theirs), and a terminal loads the defaults and completion"
        printf '%s\n' "$out" | sed 's/^/    /'
    fi
}

case "${1:-}" in
--repo) repo_mode ;;
"") echo "usage: $0 --repo | IMAGE" >&2; exit 2 ;;
*) image_mode "$1" ;;
esac
if [ "$fail" -eq 0 ]; then echo "all bash default checks passed"; fi
exit "$fail"
