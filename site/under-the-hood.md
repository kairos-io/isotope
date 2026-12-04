# Under the hood

This page is for people who do want to know how Sengu works. It uses the real names of the parts and says what each one does. To use Sengu you need none of it: the [user guide](guide/index.html) tells you how to do things.

The page describes the standard edition on the `main` branch. Where the Trusted Boot edition or Sengu Server is different, it says so.

## The three layers

| Layer | What it is | What it does in Sengu |
|---|---|---|
| **Sengu** | This project | The desktops, the server edition, the installer, Sengu System, Sengu Welcome, the `sengu` command, backups, the firewall, the look |
| **Hadron** | A minimal Linux distribution built from scratch, not based on any other distribution: musl (a small C library), systemd and vanilla upstream kernels, compiled from source | The base image: the kernel, systemd and the core tools |
| **Kairos** | The tools that turn a container image into an operating system that starts and updates as an image | The boot menu and the first part of the start, the installation, the updates, disk encryption, system extensions |

Sengu is built from one multi-stage `Dockerfile` against a pinned Hadron release. The result is a container image. The release job turns that image into an ISO to install from, and pushes the same image to a registry. An installed computer takes its updates from that registry.

Three Kairos programs do most of the work on an installed computer:

- `kairos-init` runs when the image is built. It adds the initramfs, the boot menu and the Kairos configuration.
- `immucore` runs in the initramfs at every start. It mounts the system image and the partitions.
- `kairos-agent` installs the system, installs an update, selects a boot entry and resets the computer. Sengu's own tools call it. You do not have to.

## The system is an image

The system is one file system image, and it is mounted read-only. No program installs packages into it, so it cannot be changed in part. An update replaces the whole image.

What changes on a computer is kept in other places:

- **Your files and apps.** `/home` and `/usr/local` are on a partition of their own, the persistent partition. Flatpak apps are installed for your user, so they are in your home folder too.
- **Settings of the machine.** Kairos builds `/etc` and `/var` again at every start. The settings that must stay are kept in two ways. Some folders are kept on the persistent partition: for example the saved networks, the paired Bluetooth devices and the printers. Other settings are small configuration files in `/oem`, which Kairos applies at every start: for example the users, the language and the firewall rules.

The disk has these partitions. The names are the Kairos labels.

| Label | Holds |
|---|---|
| `COS_GRUB` | The EFI system partition with the boot loader |
| `COS_OEM` | The configuration files that are applied at every start |
| `COS_STATE` | The system you use and the previous system, as two image files |
| `COS_RECOVERY` | The recovery system |
| `COS_PERSISTENT` | Your files, your apps and the kept settings |

## Two copies of the system, and a spare

Kairos has its own names for the copies of the system. This table gives the name Sengu uses and the name you find in Kairos and in the boot menu.

| Sengu says | Kairos says | What it is |
|---|---|---|
| The system you use | active (`active.img`) | The system that starts by default |
| The previous system | passive (`passive.img`), the **(fallback)** entry of the boot menu | The system you had before the last update. Right after an installation, it is a copy of the same system. |
| The recovery system | recovery, the **recovery** entry | A copy of the system made when Sengu was installed. A normal update does not change it, so it stays at the version of that day. A reset puts this version back in both of the other places. |

The **recovery** entry starts the recovery system and changes nothing by itself.

The boot menu has one more entry, **state reset (auto)**. It starts the recovery system and tells it to reset the computer, and it does not ask first. The reset writes the system again from the recovery system, so you get the version of the day you installed. It also formats the persistent partition. That deletes your files, your Flathub apps, and the settings kept there, such as the saved networks, the paired Bluetooth devices and the printers. It does not format `COS_OEM`, so the user accounts, the language, the firewall rules and the automatic update setting stay. Do not choose this entry unless you want that.

## What an update does

The update icon, Sengu System and the `sengu` command do not install anything themselves. They talk to `sengu-updated`, a service that runs as root. polkit decides who may ask: only a member of the `admin` group can install an update or go back.

1. `sengu-updated` reads the list of published releases from GitHub. The image of a release has the name `ghcr.io/kairos-io/sengu:<desktop>-<version>`.
2. It runs `kairos-agent upgrade` with that image.
3. `kairos-agent` downloads the image and writes it to a new image file on `COS_STATE`.
4. When the file is complete, `kairos-agent` gives the name of the previous system to the system you use, and gives the name of the system you use to the new one. The older previous system is replaced. Sengu keeps one previous system only. All this is part of the install, before any restart.
5. `kairos-agent` leaves two notes for the boot loader: start the new system at the next start, and an update is waiting for its first start.
6. The system you are running does not change. The new system starts at the next restart. Nothing restarts the computer for you.

There is one exception. If the computer runs the previous system when it installs an update, the previous system is left as it is, and the new system replaces the other one. A previous system that works is not replaced by one that may not.

Automatic updates are off by default. When you turn them on, a timer runs once a day and installs the newest release in the background. It does not run on a metered connection or when the battery is below 30%. It never restarts the computer.

## If the new system does not start

On the standard edition the boot loader is GRUB, and Kairos adds a check to it. The new system gets two tries:

1. **The first start after the update.** GRUB starts the new system, as the update told it to.
2. If the new system gets through the first part of its start, it clears the note that an update is waiting. The check is over.
3. **If it did not get that far,** the note is still there at the next start. GRUB adds a second note, "trying", and starts the new system one more time.
4. **If that start fails too,** GRUB finds both notes at the next start, and starts the previous system.

This check has limits, and it is better to know them:

- A system that hangs does not come back to GRUB by itself. Turn the computer off and on. This can be necessary two times, one for each try.
- After GRUB went back to the previous system, the notes stay. Every later start is the previous system again, until you install an update or choose the first entry of the boot menu yourself.
- The note is cleared early in the start. A system that starts but has a desktop, Wi-Fi or an app that does not work counts as good. In that case you go back yourself.
- When automatic updates are on, Sengu does not install again the release that the computer went back from. It installs the next one.

The Trusted Boot edition does not use GRUB. It starts with systemd-boot, which counts the tries of an entry in its own way. This page does not describe it.

## Go back yourself

`sengu rollback`, the menu of the update icon and the **Restart into the previous system** button of Sengu System do the same thing. `sengu-updated` runs `kairos-agent bootentry --select fallback` and restarts the computer. The boot loader uses that choice for one start and then forgets it, so the start after that is the new system again. There is one previous system, so you cannot go back two versions this way.

To stay on the older version, restart into the previous system first. Then install that version from the Updates page, which lists the other releases. Sengu then stays on that version until you install the latest release again.

## What is signed, and what is checked

At a release:

- Each update image is pushed to `ghcr.io/kairos-io/sengu` and signed with cosign. The signature is keyless, and it is made on the digest of the image, not on its tag.
- Each ISO comes with a SHA-256 checksum, an SPDX list of its software (an SBOM) and a build manifest.

On your computer:

- The updater knows a release by its name. An image is a Sengu release when it is in Sengu's repository and its tag is the tag of a published release of your edition. Other images are refused, except in advanced mode.
- On the standard edition, system extensions are installed without a signature check.
- On the Trusted Boot edition, the firmware checks every system image before it starts it. See the next section.

## Encryption

**The standard edition.** The installer asks if you want to encrypt your files. It is off unless you choose it.

- The persistent partition becomes a LUKS2 container, protected with your passphrase (argon2id). The system image is not secret, and it is not encrypted.
- The splash screen asks for the passphrase at every start, before the system can read your files.
- You can add a recovery key at the installation: 256 random bits, shown one time as eight groups of letters. It opens the disk when you forget the passphrase. Sengu keeps no copy of the passphrase or of the key.
- You can replace the recovery key later: the Security page of Sengu System, or `sengu recovery new-key`.
- A disk that was installed without encryption cannot be encrypted later. Back up the computer, install Sengu again with encryption, and restore the backup.

**The Trusted Boot edition.** It is a separate set of downloads for computers with UEFI Secure Boot and a TPM 2.0 chip.

- The system is a unified kernel image (UKI): the kernel, the initramfs and the kernel command line in one signed file. The files are signed with keys that the Sengu project holds.
- You put the firmware in setup mode once. The ISO then enrolls the project's keys, and from then on the firmware starts only files signed with them. Secure Boot must stay on.
- The configuration partition and the persistent partition are both encrypted. The key is kept in the TPM chip, bound to a policy that the project signs, so the computer does not ask for a passphrase.
- You can add a recovery key here too. The computer asks for it when the TPM chip does not give the key.
- Updates stay in this edition. To leave it, install Sengu again from a standard ISO.

## The desktop and what it is built on

**Sengu Desktop** is built on COSMIC, the desktop environment that System76 writes in Rust. Sengu builds it from source against Hadron's musl libraries and adds to it: its own look, its own panel applets (the Sengu menu and the quick settings), a login and lock screen in the same look, and patches for window effects and the window buttons. The patches are in `patches/cosmic` in the repository. The login runs on greetd with COSMIC's greeter.

In file names and commands, Sengu Desktop still has the name `cosmic`: `sengu-cosmic-<version>-amd64.iso`, `sengu switch cosmic`.

The other three desktops are built the same way, from source:

| Desktop | What it is built on |
|---|---|
| niri | The niri compositor, where windows are columns on a strip that scrolls, with the Noctalia shell for the bar, the dock and the launcher |
| Sway | The Sway tiling compositor on Wayland, with waybar |
| i3 | The i3 window manager on the XLibre X server |

These three log in through `ly`, a login screen in the terminal. Every desktop has the same Sengu features, reached the same way: the Sengu menu, Sengu System, the update icon, backups and the rest. The project's rule is that a feature goes to all four or says why not.

Each desktop is released as one image, for PCs, laptops and virtual machines. It has the graphics drivers for Intel, AMD and NVIDIA cards, the firmware for Wi-Fi, Bluetooth and sound, and the QEMU guest agent. When no graphics driver works, the desktop falls back to drawing in software and tells you.

## Apps, and programs from other Linux systems

- **Flatpak.** Apps come from Flathub and are installed for your user. They update apart from the system.
- **Programs built for glibc.** Most Linux programs that you download are built for glibc, the C library of Ubuntu, Fedora and Debian. They cannot run on musl directly. Sengu puts a small stand-in at the place where such a program looks for glibc's loader. The stand-in hands the program to `sengu glibc`, which runs it in an Ubuntu LTS container of your user, made with Distrobox. An AppImage goes the same way. The first start downloads the Ubuntu image.
- **Distrobox and Docker** are in the image, for a full environment of another distribution or for containers.

Sengu Server has Docker, and none of the others.

## System extensions

A system extension adds software to the system without a new image. It is a small image of files that systemd-sysext lays over `/usr`. `sengu ext` and the Extensions page of Sengu System find, install, turn on, turn off and remove them, through `sengu-updated` and `kairos-agent`.

Sengu reads two catalogs: its own, at `https://sengu.io/extensions.json`, and then the one of hadron-layers. Sengu's own extensions today are fingerprint sign-in, input methods for Chinese, Japanese and Korean, mobile broadband, smart cards and security keys, remote desktop, a screen reader, and htop. Remote desktop works on Sway and niri, and the screen reader on Sengu Desktop and niri.

Sengu refuses an extension whose files are different from files of the running system, unless you force it.

## Other parts

- **The firewall** is one nftables table, `inet sengu`. It drops new incoming connections, except the ports on its allowed list (SSH by default) and what a network needs. It does not touch other tables, so Docker's own rules keep working.
- **Backups** are made with restic: encrypted, and after the first one only the changes are copied.
- **Firmware updates** come through fwupd from the Linux Vendor Firmware Service.

## The commands

Everything in Sengu System can also be done in a terminal.

```
sengu                      the installed version and the latest release
sengu upgrade              install the latest release
sengu update auto on       turn automatic updates on
sengu rollback             restart into the previous system, one time
sengu switch sway          install another desktop: sway, i3, cosmic or niri
sengu ext list             system extensions
sengu backup               back up this computer
sengu firewall status      the firewall
sengu users list           the user accounts
sengu recovery status      the recovery key of an encrypted disk
sengu glibc status         the container for programs built for glibc
sengu system               open Sengu System
sengu help                 all the commands
```

## Sengu Server

Sengu Server is the same base with no desktop: no display server, no login screen, no sound and no Flatpak. It has the installer with disk encryption, the same updates and system extensions, backups, the firewall, NetworkManager, an OpenSSH server and Docker. You log in on the console or over SSH, and the `sengu` command does there what Sengu System does on a desktop.

A server installs only server releases, and it cannot switch to a desktop. There is one ISO, for real machines and for virtual machines. It is in the [download list](index.html#download).

## Read more

- [The source on GitHub](https://github.com/kairos-io/sengu)
- [How to build it](https://github.com/kairos-io/sengu/blob/main/docs/DEVELOPMENT.md)
- [Hadron](https://github.com/kairos-io/hadron) and [Kairos](https://kairos.io)
- [The user guide](guide/index.html)
