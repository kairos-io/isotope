#!/bin/bash
# Sengu: ask for the disk passphrase in the initramfs when COS_PERSISTENT
# was encrypted with a passphrase (kcrypt method passphrase). See sengu-unlock.sh.

check() {
    require_binaries cryptsetup blkid systemd-ask-password || return 1
    return 0
}

depends() {
    # systemd-ask-password-console.path/.service come with dracut's systemd
    # module; immucore brings cryptsetup and blkid.
    echo systemd
    return 0
}

install() {
    declare systemdsystemunitdir=${systemdsystemunitdir}
    declare moddir=${moddir}
    declare initdir=${initdir}

    inst_multiple cryptsetup blkid systemd-ask-password systemd-tty-ask-password-agent sed
    inst_script "${moddir}/sengu-unlock.sh" /usr/bin/sengu-unlock
    inst_simple "${moddir}/sengu-unlock.service" "${systemdsystemunitdir}/sengu-unlock.service"
    mkdir -p "${initdir}/${systemdsystemunitdir}/initrd.target.wants"
    ln_r "${systemdsystemunitdir}/sengu-unlock.service" "${systemdsystemunitdir}/initrd.target.wants/sengu-unlock.service"

    # Who answers the question (the splash or the console agent) is
    # 51sengu-askpass's job.
    inst_multiple -o "${systemdsystemunitdir}/systemd-ask-password-console.path" \
        "${systemdsystemunitdir}/systemd-ask-password-console.service"
}
