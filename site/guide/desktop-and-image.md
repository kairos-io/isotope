# Desktop and image

You can change an installed computer to another desktop. Your files and your apps stay. Only an administrator can do this.

Open the page: press [[Super+Escape]], choose **System**, then choose **Desktop & image**.

## Change to another desktop

Sengu has four desktops: COSMIC, niri, Sway and i3. See [Desktops, the Sengu menu and keys](desktops.md).

1. Under **Desktop**, find the desktop that you want.
2. Click **Switch…**, then confirm.
3. Wait until the installation is done.
4. Restart the computer.

The new desktop starts at the next restart. Sengu installs the newest release of that desktop, the same as an update. Later updates follow the new desktop.

In a terminal, use `sengu switch niri`. Use `cosmic`, `niri`, `sway` or `i3`.

If you do not like the new desktop, you can [go back to the previous version](rollback.md), or switch again.

## The image

Each desktop has one image. It has the graphics drivers for Intel, AMD and NVIDIA cards, the firmware for Wi-Fi, Bluetooth and sound, and the drivers for virtual machines.

Releases up to v0.3.3 also had a virtual machine image, without hardware drivers. A computer installed from it changes to the standard image at its next update. Until then, on a real computer the screen is drawn in software and can be slow.

## The Trusted Boot edition

A computer with the Trusted Boot edition has one image. You can change its desktop, but not its image.
