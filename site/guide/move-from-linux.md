# Move to Sengu from another Linux

If you use Ubuntu, Fedora, openSUSE, Arch Linux, Omarchy or another Linux system now, `sengu migrate` takes your files to Sengu. It writes your files, the list of your Flatpak apps and your saved Wi-Fi networks to an encrypted archive. On Sengu, `sengu restore` puts them back.

Sengu starts with a clean desktop. The settings of your old desktop (its panels, themes, keys and autostart programs) come with you, but they go into a folder that has no effect. Nothing on your old system changes: if you stop, you keep your old system as it was.

## What comes with you

- Every file in your home folder: documents, pictures, music, mail, SSH and GPG keys, and the settings of your apps.
- The profiles of Firefox, Thunderbird, Chrome, Chromium and other common apps. They go where the Flathub app reads them, so the app opens with your bookmarks, mail and settings when you install it.
- Your Flatpak apps. The restore installs them again from Flathub.
- Your saved Wi-Fi networks and their passwords. If you do not want this, add `--no-wifi`.
- A report with your old apps, and where to get each one on Sengu.

These do not come with you:

- Caches, the Trash, and folders that programs download again, such as `~/.cargo/registry` and `~/go/pkg/mod`.
- Apps that you installed from your system's packages (apt, dnf, zypper, pacman, the AUR, snap). The report tells you which of them are on Flathub.
- Wired network settings, VPNs, Wi-Fi that uses certificates (at work or at a university), printers and other system settings. Set them up again on Sengu.
- Docker and Podman images, containers and volumes.

## What you need

- A USB disk with enough space for your home folder, or a backup server (REST, S3 or SFTP).
- A computer for Sengu. It can be the same computer: the archive is on the USB disk, and the Sengu installer erases only the internal disk.

> Do not put the archive on the disk where Sengu will be installed. The installer erases that disk. `sengu migrate` refuses such a place.

## Write the archive on your old system

1. Plug in the USB disk and open it in your file manager.
2. Download the tool and open its folder in a terminal:

   ```
   curl -LO https://github.com/kairos-io/sengu/releases/latest/download/sengu-migrate-amd64.tar.gz
   tar -xzf sengu-migrate-amd64.tar.gz
   cd sengu-migrate
   ```

3. Close your browser and your mail app. Their files change while they are open.
4. Run the tool:

   ```
   sudo ./sengu migrate
   ```

5. Read the plan. It shows each user, the size to copy, the largest folders, and the settings that go into the moved folder.
6. Choose the USB disk from the list, or type a path.
7. `sengu migrate` shows the password of the archive. Write it down and keep it away from the computer. Type the group of letters that it asks for.
8. Wait until it says **The archive is written**. The archive is a folder `<computer name>-sengu` on the USB disk.

To leave out a big folder, such as your games, add `--exclude ~/Games`. To see the plan without writing anything, add `--dry-run`. To write one file instead of a folder, give a file name: `--to /run/media/me/USB/laptop.sengu`. Type `./sengu migrate help` for all the choices.

## Or write the archive from the Sengu USB stick

If Sengu goes on the same computer, you do not have to download anything on your old system. The Sengu USB stick can read your old system from the computer's disk, before you install.

1. Shut down your old system normally, so that its disk is in a clean state.
2. Start the computer from the Sengu USB stick, and choose **Sengu** in the menu.
3. Plug in a second USB disk for the archive, and open it in the file manager.
4. In the window **Welcome to Sengu**, click **Save files from another Linux**. A terminal opens.
5. If the old system's disk is encrypted, type its passphrase. If there are several Linux systems on the computer, choose yours.
6. Then do the same steps as on your old system: read the plan, choose the USB disk, write down the password, and wait until it says **The archive is written**.
7. Close the terminal, and click **Install Sengu**.

The old disk is only read: it is mounted read-only, and nothing on it changes until you install Sengu. Saved Wi-Fi networks come from the disk too, also on Ubuntu, which keeps them in `/etc/netplan`.

The Sengu USB stick cannot read an old system that is on LVM, which is the default of an encrypted Ubuntu install. For such a system, write the archive on the old system itself.

![The live welcome: Save files from another Linux.](../../cmd/sengu-welcome/testdata/live-save-1440x900.png)

## Restore on Sengu

1. Install Sengu, and make your user in the installer. See [Install Sengu](install.md). The user name can be different from your old one.
2. Plug in the USB disk, and log in.
3. In Sengu Welcome, choose **Move from another Linux**, then click **Continue**.
4. Choose the USB disk, and type the name of the archive's folder, for example `laptop-sengu`. If the archive is on a server, choose **A remote server** and type its address.
5. Type the password of the archive, and click **Open the archive**.
6. Click **Move my files**.
7. When Welcome says **Your files are here**, click **Continue setup** to do the other steps of Welcome.

Your files go into your home, even if your old user name is different.

![Sengu Welcome: Move from another Linux.](../../cmd/sengu-welcome/testdata/move-welcome-1440x900.png)

The restore installs your Flatpak apps again and adds your Wi-Fi networks. If Sengu already knows a network, for example the one that you joined in the installer, the restore keeps the Sengu settings for it. You do not have to restart.

Sengu Welcome offers **Move from another Linux** only to an administrator, and only on a new computer: before the first setup is done, with one user, and before any backup or restore. After the move, Welcome does not offer it again.

### Restore in a terminal

Use the terminal for an archive that is one file (`.sengu`), on a computer that is not new, or when the archive has more than one user.

1. Plug in the USB disk.
2. Open a terminal and run `sengu restore --from` with the path of the archive, for example:

   ```
   sengu restore --from /run/media/anna/USB/laptop-sengu
   ```

3. Type the password of the archive.
4. If your old user name is not on Sengu, `sengu restore` asks if it can put your files into your new home. Type `y`.
5. Read the plan, and type `y` to restore.

To put the files of an old user into a home with another name, add `--user old=new`.

> **Restore from a backup** in Sengu Welcome is for backups of a Sengu computer. Use **Move from another Linux** for an archive of `sengu migrate`.

## After the restore

Open the folder **Moved from \<your old system\>** in your home, and read `README.txt`. It lists:

- The settings of your old desktop that are in that folder. To use one again, copy it back to your home.
- The apps that the restore installed.
- Your old apps that are on Flathub, with the command to install each one. You can also find them on the **Apps** page of Sengu System. See [Apps](apps.md).
- Your old apps that are not on Flathub.
- On Omarchy, your web apps and their addresses.

If you used Sway, i3 or niri before, Sengu has these desktops too. See [Desktop and image](desktop-and-image.md). Your old configuration is in the moved folder, for example `Moved from Arch Linux/.config/sway`.
