# The SSH agent of the session: gcr-ssh-agent, which the user's systemd
# starts on its socket ($XDG_RUNTIME_DIR/gcr/ssh, gcr-ssh-agent.socket,
# enabled for every user). It runs OpenSSH's ssh-agent and unlocks a key with
# the passphrase kept in the login keyring, so after the first time (the
# keyring's prompt offers to remember it) the login password is enough.
#
# Sourced by login shells (ly's session setup, greetd's /etc/profile for
# COSMIC, whose start-cosmic imports SSH_AUTH_SOCK into the user's systemd);
# sway's and i3's start-desktop and sengu-niri-session source it themselves,
# for the shells that skip this file. /usr/lib/environment.d/60-sengu-ssh-agent.conf
# gives the same value to the user's systemd services.
#
# A value already set wins: an agent forwarded over SSH, or the user's own
# agent from ~/.profile. Not over SSH (no forwarded agent means no agent, not
# the desktop's, whose prompt would open on a screen the remote user cannot
# see), and not for root.
if [ -z "${SSH_AUTH_SOCK:-}" ] && [ -z "${SSH_CONNECTION:-}" ] && [ -n "${XDG_RUNTIME_DIR:-}" ] \
    && [ "$(id -u)" != 0 ] && [ -e /usr/lib/systemd/user/gcr-ssh-agent.socket ]; then
    SSH_AUTH_SOCK="$XDG_RUNTIME_DIR/gcr/ssh"
    export SSH_AUTH_SOCK
fi
