<p align="center">
  <img src="docs/assets/banner.svg" alt="Sengu: Linux for people who have other hobbies. Install it once. The system updates as one signed image, with no package manager to look after." width="100%">
</p>

<p align="center">
  <a href="https://github.com/kairos-io/sengu/releases/latest"><img alt="Latest release" src="https://img.shields.io/github/v/release/kairos-io/sengu?style=flat-square&color=d9a35b&labelColor=14120f"></a>
  <a href="https://github.com/kairos-io/sengu/actions/workflows/ci.yml"><img alt="CI" src="https://img.shields.io/github/actions/workflow/status/kairos-io/sengu/ci.yml?branch=main&style=flat-square&label=CI&labelColor=14120f"></a>
  <img alt="musl" src="https://img.shields.io/badge/libc-musl-cfc6b4?style=flat-square&labelColor=14120f">
  <img alt="amd64" src="https://img.shields.io/badge/arch-amd64-cfc6b4?style=flat-square&labelColor=14120f">
</p>

<p align="center">
  <a href="#pick-a-desktop">Desktops</a> ·
  <a href="#what-you-get">Features</a> ·
  <a href="#install">Install</a> ·
  <a href="#updates-that-cannot-break-your-machine">Updates</a> ·
  <a href="docs/DEVELOPMENT.md">Build it yourself</a>
</p>

---

**Sengu** is Linux for people who have other hobbies. Install it once. The
system updates as one signed image, with no package manager to look after.
The previous version is always one reboot away. Your apps come from Flathub,
and your files stay in `/home`.

Four desktops, a [server](#server-edition) and an
[agent appliance](#agent-edition) are all built from the same tree. Every package
is compiled from source on [Hadron](https://github.com/kairos-io/hadron), a
minimal musl-based Linux, and booted by [Kairos](https://kairos.io). There is
no package manager to break, and no partial upgrade.

> [!NOTE]
> Sengu was called **Hadron Desktop** until the rename. A machine installed
> before it keeps updating: its updater finds the new releases under the old
> image name, and the first boot of a Sengu release moves its settings to
> the new names. The command is now `sengu`; `sengu-update`,
> `sengu-ext` and `sengu-recovery` still work.

## Pick a desktop

<p align="center">
  <img src="docs/assets/desktops.svg" alt="COSMIC, niri, Sway and i3 side by side" width="100%">
</p>

All four have the same Sengu features, reached with the same keys. They differ
only in how they arrange your windows.

| | Desktop | For |
|---|---|---|
| 🪟 | **[COSMIC](https://system76.com/cosmic)** | People new to Linux. A modern desktop with a dock, a graphical login, a settings app and an app store. |
| 📜 | **[niri](https://github.com/YaLTeR/niri) + [Noctalia](https://github.com/noctalia-dev/noctalia)** | A scrolling desktop: new windows open to the right, and you scroll through them. Noctalia adds a polished bar, dock, launcher and control center. |
| 🧩 | **[Sway](https://swaywm.org/)** | Keyboard users who like tiling, on Wayland. |
| 🖥️ | **[i3](https://i3wm.org/)** | The classic tiling window manager, on the [XLibre](https://www.xlibre.net/) X server. |

You can change your mind later: `sengu switch <desktop>` moves an
installed machine to another desktop and keeps your files.

## What you get

- **One menu for everything.** <kbd>Super</kbd>+<kbd>Esc</kbd> opens the Sengu
  menu: apps, Wi-Fi, Bluetooth, audio, screenshots, emoji, clipboard history,
  night light, updates, help and power.
- **Better Bluetooth.** Headphones get the AAC, aptX, LDAC and LC3 codecs, with
  a "Sound quality" choice in Sengu System. You can also send and receive
  files.
- **VPN in Sengu System.** Import a WireGuard file, or add a company VPN
  (OpenConnect) with a password and a typed second factor.
- **Video decoding on Intel graphics.** The standard images include the Intel
  VA-API driver. The `-vm` images include the QEMU guest agent.
- **Apps on the first login.** A short checklist installs a browser (Firefox,
  Chromium, Brave or LibreWolf) and other essential apps from Flathub. File
  dialogs and dark mode work in Flatpak apps.
- **Your keys, on every desktop.** <kbd>Super</kbd>+<kbd>F1</kbd> shows all
  the shortcuts. Volume, brightness and media keys work, with an on-screen
  level.
- **Saved passwords.** The GNOME keyring unlocks with your login password, so
  browsers and Electron apps keep their secrets encrypted.
- **Small comforts.** Clipboard history on <kbd>Super</kbd>+<kbd>Ctrl</kbd>+<kbd>V</kbd>,
  an emoji picker on <kbd>Super</kbd>+<kbd>;</kbd>, a night light, notification
  keys and do not disturb. Night light is not on COSMIC yet.
- **For developers too.** Docker and [Distrobox](https://distrobox.it/) are
  included. Distrobox gives you a normal, changeable Linux inside a container.
- **Programs built for other Linux systems.** Sengu uses musl, not glibc. A
  downloaded program or AppImage built for glibc still starts the usual way:
  `sengu glibc` runs it in an Ubuntu LTS container for you. See
  [Programs built for glibc](docs/glibc-programs.md).
- **A coherent look.** The boot menu, the boot animation, the login, the
  installer and the desktop all use the same Sengu mark and colors.

<p align="center">
  <img src="docs/assets/boot-splash.webp" alt="The Sengu boot animation: the line of the mark is drawn, the two slots come up under it, and the first slot fills with amber, over the sengu wordmark" width="80%">
</p>

## Install

1. **Download an ISO** from the [latest release](https://github.com/kairos-io/sengu/releases/latest).

   Each desktop has one ISO, `sengu-<desktop>-<version>-amd64.iso`, for
   laptops, desktops and virtual machines. It includes the Intel, AMD and
   NVIDIA (nouveau) graphics drivers, the Wi-Fi, Bluetooth, GPU and audio
   firmware, CPU microcode, and the QEMU guest agent.

   Each ISO comes with a `.sha256` checksum, an SPDX SBOM and a build manifest
   that names every source it was built from.

2. **Write it to a USB stick**, for example with
   [Fedora Media Writer](https://github.com/FedoraQt/MediaWriter), or:

   ```sh
   sha256sum --check sengu-*.iso.sha256
   sudo dd if=sengu-cosmic-v0.0.9-amd64.iso of=/dev/sdX bs=4M status=progress oflag=sync
   ```

3. **Boot it.** The desktop ISOs start the live desktop first (see "Try it
   first" below). Choose "Install Sengu" in the boot menu, or the
   "Install Sengu" button of the live desktop, to start the graphical
   installer. It asks for your keyboard layout and time zone, a computer name, your user name and
   password, and the disk to use, and offers to encrypt your files. It shows
   what is on each disk now and names what installing would erase, and it
   shows a summary before it erases anything. The server ISO, the
   "Install Sengu (text)" entry of the desktop ISOs and machines where the
   graphics do not start get the text installer, which asks the same
   questions.

   <p>
     <img src="cmd/sengu-install-gui/testdata/2-keyboard-1440x900.png" alt="The graphical installer: keyboard layout and time zone" width="49%">
     <img src="cmd/sengu-install-gui/testdata/4-disk-1440x900.png" alt="The graphical installer: the disk page" width="49%">
   </p>

**Try it first.** The first entry of the desktop ISOs' boot menu, "Sengu",
starts the live desktop. You log in as `live` (no password) and use the
desktop from the USB stick. Nothing is written to your disks. A welcome
window lets you choose your language and keyboard, and has an "Install
Sengu" button. The installer opens as a window, and the language and
keyboard you chose are the first-boot settings of the installed system. The
live desktop does not lock the screen, does not update and does not back up.
If the ISO carries an install config (AuroraBoot `--cloud-config`), the
unattended install runs instead of the live desktop.

> [!TIP]
> To try it in a VM first, use the `-vm` ISO. Give the VM UEFI firmware,
> 4 GB of RAM and a disk of 20 GB or more. Choose a virtio GPU if your hypervisor has one.

## Updates that cannot break your machine

A tray icon tells you when a new release is out. Click it to install the
update, then reboot when it suits you.

Updates are **A/B**. The new system is written next to the running one, and
nothing changes until you reboot. If the new version does not suit you, the
previous one is still in the boot menu.

```sh
sengu                        # installed version and latest release
sengu upgrade                # install the latest release
sengu rollback               # boot the previous system
sengu switch niri            # change to another desktop
```

Only members of the `admin` group can install updates. Release images are
signed with [cosign](https://github.com/sigstore/cosign).

## Backups

An update cannot break the system, but a disk can die and a laptop can get
lost. `sengu backup` saves everything that survives a reboot: every
user's files, the users and their passwords, the hostname, SSH keys,
system extensions and settings. Flatpak apps are not copied; the backup
keeps their list and a restore installs them again. The backup is
encrypted, and after the first one only the changes are copied. It uses
[restic](https://restic.net).

```sh
sengu backup init /run/media/$USER/MyDisk/sengu   # shows the password once
sengu backup                       # back up now
sengu backup schedule daily        # or weekly; an unplugged disk is skipped
sengu backup list                  # the backups you can restore
sengu backup --export ~/laptop.sengu   # or: the whole backup in one file
```

Write the password down and keep it away from the computer: without it the
backup cannot be restored. On a new machine, install Sengu with the same
disk encryption choice, then run
`sengu restore --from /run/media/$USER/MyDisk/sengu` (or `--from` the
exported file). The machine comes back as it was and restarts. To restore
only your files into a different user, use
`sengu restore --only homes --user old=new`. Caches, logs, and Docker and
Podman storage are not in the backup unless you add `--with-containers`.

Coming from another Linux system (Ubuntu, Fedora, openSUSE, Arch Linux,
Omarchy)? Download `sengu-migrate-amd64.tar.gz` from the release, unpack it
and run `sudo ./sengu migrate` there: it writes your homes, the list of
your Flatpak apps and your saved Wi-Fi networks to an archive on a USB disk, without changing the old
system, and `sengu restore --from` reads it on Sengu. The old desktop's
settings go into a folder of their own, so Sengu starts clean. See
[Move to Sengu from another Linux](https://sengu.io/guide/move-from-linux.html).

## Server edition

There is also a **server** ISO, `sengu-server-<version>-amd64.iso`,
with no desktop at all: no display server, login screen, audio or Flatpak. It
has the same installer (with disk encryption), the same A/B updates and system
extensions, NetworkManager, an SSH server, Docker and firmware for common
server network cards. Log in on the console or over SSH:

```sh
sengu                        # installed version and latest release
sengu upgrade                # install the latest server release
sengu ext list               # system extensions
sengu backup                 # back up the whole machine
sudo nmcli device status      # the network (or sudo nmtui, a text UI)
docker run --rm hello-world   # containers, kept on the persistent partition
```

A server upgrades only to server releases; it cannot switch to a desktop.

## Agent edition

There is also an **agent** ISO: an i3 appliance for virtual machines that an
AI agent drives through [Cua](https://github.com/trycua/cua). It is released
only after its compatibility, install, recovery and UI tests pass. See
[docs/DEVELOPMENT.md](docs/DEVELOPMENT.md) to set it up.

## Build it yourself

Everything is built from one multi-stage `Dockerfile`, against a pinned Hadron
release, with no other source checkout:

```sh
make DESKTOP=cosmic iso      # sway, i3, cosmic or niri; server for the server edition
make vm-install              # boot the ISO in QEMU
```

[docs/DEVELOPMENT.md](docs/DEVELOPMENT.md) explains the build, the variants,
the test harness and the release pipeline. Contributors and coding agents
should also read [AGENTS.md](AGENTS.md): every desktop gets every feature.

## Built on

[Hadron](https://github.com/kairos-io/hadron) ·
[Kairos](https://kairos.io) ·
[COSMIC](https://github.com/pop-os/cosmic-epoch) ·
[niri](https://github.com/YaLTeR/niri) ·
[Noctalia](https://github.com/noctalia-dev/noctalia) ·
[Sway](https://swaywm.org/) ·
[i3](https://i3wm.org/) ·
[XLibre](https://www.xlibre.net/) ·
[Flathub](https://flathub.org/)

## License

Sengu is licensed under the [Apache License 2.0](LICENSE).
