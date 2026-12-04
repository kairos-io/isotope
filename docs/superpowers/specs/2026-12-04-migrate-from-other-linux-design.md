# Move to Sengu from another Linux

Status: v1 built (2026-12-04): `sengu migrate`, the restore changes, app
data for the Flatpaks, the release archive, the user guide; then Wi-Fi and
Phase 2 (Welcome); then the live ISO's archive writer. Decided with the user: ride the restore path, and give a clean
desktop in v1. "As built" notes below say where the build differs from the
first design.

## Why

People who already run Linux are the easiest users to win, and the move is
what stops them. Today they must copy their files to a disk by hand, install
Sengu, copy the files back, fix owners, and find their apps again. Sengu
already has a restore that does most of this from a Sengu backup: it maps
users by name, fixes owners, merges each home and installs the Flatpak apps
again. A small tool on the old system that writes an archive in the format
of a Sengu backup lets the existing restore do the move.

## Sources

v1 supports these systems as the old system:

| Source | Detected by | Notes |
|---|---|---|
| Ubuntu (and flavours, Debian, Mint) | `/etc/os-release` `ID` or `ID_LIKE` has `ubuntu` or `debian` | GNOME, or KDE/XFCE in flavours |
| Fedora (and RHEL-likes) | `ID` or `ID_LIKE` has `fedora`, `rhel` or `centos` | GNOME or KDE; btrfs `/home` by default |
| openSUSE (Tumbleweed, Leap) | `ID` starts with `opensuse`, or `ID_LIKE` has `suse` | often KDE |
| Arch Linux (and EndeavourOS, CachyOS...) | `ID` or `ID_LIKE` has `arch` | any desktop, or none |
| Omarchy | Arch, and `~/.local/share/omarchy` exists in a user's home | Hyprland; see "Omarchy" |

An unknown system that has `/etc/passwd`, `/home` and a Linux kernel can
still run the tool with `--source generic`: homes and Flatpak apps only,
with the generic desktop rules.

## Goals

1. On the old system, one command (`sudo ./sengu migrate`) writes a migration
   archive to a USB disk, a restic server (REST, S3, SFTP) or a single file,
   encrypted with a password it shows once.
2. On the new Sengu system, after the installer made the user,
   `sengu restore --from <archive>` puts back the user's files and installs
   their Flatpak apps again. No extra flags are needed.
3. The new desktop is clean. Settings of the old desktop do not change how
   Sengu's desktop looks or behaves. They are kept, inert, in one folder of
   the home, so nothing is lost.
4. The user gets a short report in their home: what was carried, what was
   left out and why, and which of their old apps exist on Flathub.
5. The tool never writes to the old system's files.

## Non-goals (v1)

- VPNs, printers, SSH host keys and anything else under `/etc`, except the
  saved Wi-Fi networks (built after v1, see "Wi-Fi").
- Native packages (apt, dnf, zypper, pacman, AUR). They are listed in the
  report, with a Flathub suggestion when one is found. Nothing is installed
  from the list.
- Keeping the old desktop's look, layout or keybindings (Hyprland, KDE
  Plasma, GNOME extensions). Sengu offers Sway, i3 and niri, so a user of
  those can copy their old config back by hand from the kept folder.
- Docker and Podman images, containers and volumes.
- Moving between Sengu machines. That is `sengu backup` and the whole
  restore, and does not change.
- Other users' passwords. The installer makes the user; restore fills it.
- Graphical tool on the old system. A Welcome entry on the new system is
  phase 2.
- Sengu Server and the agent as the new system. Restore of homes works on
  the server with the CLI (it has no Flatpak, so `apps` is skipped), but v1
  is tested and documented for the desktops only.

## Anti-goals

- A write to the old system's homes, `/usr/local` or any other file while
  the archive is made. The user may cancel the move and keep the old system.
- An archive on the disk that the Sengu installer will erase.
- A guessed app installed without the user asking for it.
- A first login on Sengu that shows the old desktop's errors: an autostart
  of a missing program, a shell rc file that sources a missing file, a theme
  that does not exist.
- A whole restore that tries to boot a migration archive's missing `/oem`.

## Approaches

1. **Ride restore with an archive in the Sengu backup format (picked).** The
   new tool writes a restic repository with one snapshot that looks like a
   Sengu backup with only homes and Flatpak lists in it. Restore needs only a
   small change (see "Changes to restore"). One format, one restore, one set
   of tests for the hard parts: owner fix, merge, Flatpak install, password.
2. **A new import command on Sengu that reads a plain tar.** Simple to write
   on the old system, but it duplicates restore's merge, owner fix, staging
   and app install, and has no encryption or resume.
3. **Restore straight from the old disk** (install Sengu on a second disk,
   mount the old one). Leaves out the common case, one laptop and one disk,
   and needs a filesystem driver for each source.

## The archive

A restic repository, or the single-file export that `sengu backup --export`
writes (`packTo` in `cmd/sengu/backup_export.go`), so restore's `--from`
reads both with no change.

One snapshot:

- tag `sengu`, host the old system's hostname (`resolveSnapshot` needs both);
- paths as Sengu has them, so `restoreHome` finds them:
  - `/usr/local/.state/home.bind/<user>/...`: each carried home;
  - `/usr/local/sengu-backup/manifest/`: the manifest.

The manifest (format of `writeManifest` in `cmd/sengu/backup.go`):

| File | Content | Written by migrate |
|---|---|---|
| `users` | `name uid` per line | yes, the carried users |
| `flatpak-system` | `app-id origin` per line | when Flatpak is there |
| `flatpak-user-<name>` | same, per user | when Flatpak is there |
| `hostname` | old hostname | yes |
| `source` | new: `id=`, `version=`, `name=`, `omarchy=` from the old system | yes |
| `release`, `layout`, `extensions` | Sengu only | no |

`source` is the marker of a migration archive. A Sengu backup never has it.

The writer (`sengu migrate`) and the reader (`sengu restore`) are in the
same binary, so they use the same Go constants for the file names and line
formats. Move them into one file (`cmd/sengu/manifest.go`) that both call.
Tests write a migration manifest and read it back with `readPlan`.

## The tool: sengu migrate

A subcommand of `sengu` (`cmd/sengu/migrate.go`), as CLAUDE.md asks for a
new user command. `sengu` is pure Go and static (`CGO_ENABLED=0`), so the
same binary runs on a glibc distribution. The release adds one asset,
`sengu-migrate-amd64.tar.gz`, with that `sengu` binary and the
static `restic` that the Dockerfile's `restic` stage already builds. The
tool runs that restic, never the old system's, so the repository format is
the same on every source. On a Sengu system `sengu migrate` refuses with a
sentence that points to `sengu backup`.

The subcommand must not start anything that only exists on Sengu (the
D-Bus daemon, polkit, `/etc/sengu`); its code path reads only the old
system. The README and the site give a one-line download.

```sh
sudo ./sengu migrate                         # asks where, shows a plan
sudo ./sengu migrate --to /run/media/me/USB  # a folder on a disk
sudo ./sengu migrate --to /run/media/me/USB/laptop.sengu   # one file
sudo ./sengu migrate --to sftp:me@nas:/backups/laptop
sudo ./sengu migrate --users me,kid --exclude '~/Games'
sudo ./sengu migrate --dry-run               # the plan and sizes only
```

### Steps

1. **Check.** Root (restic reads every home; owners are kept). Detect the
   source. Find the users: `/etc/passwd` entries with UID from `UID_MIN` to
   `UID_MAX` of `/etc/login.defs` (1000 to 60000 when it is missing), a shell
   that is not `nologin` or `false`, and a home under `/home` that exists. The
   user picks which to carry (default: all of them).
2. **Plan.** For each user: the size to carry, the ten largest folders, what
   is left out (caches, Trash, re-downloadable tool stores), what goes to the
   kept folder (see "Clean desktop"). The free space on the target. Ask to go
   on. `--dry-run` stops here.
3. **Target check.** Refuse a target on the same disk as `/`, `/home` or the
   EFI partition (compare the parent block device in `/sys/class/block`): the
   installer erases that disk. `--same-disk-i-know` overrides it, for a
   second disk the user will keep. A URL target is always allowed.
4. **Password.** Generate one in the recovery key format (`pkg/recoverykey`),
   show it once, ask the user to type the last group back (as
   `confirmBackupKey` does). Restore's `backupPassword` reads it.
5. **Stage**, in a private mount namespace, so nothing is visible to the old
   system and nothing on it changes (see "The staging view").
6. **Back up** with restic from the staging view: `restic backup --tag sengu
   --host <hostname> --exclude-caches <excludes> /usr/local`. Exit 3 (some
   files could not be read) keeps the snapshot and lists the files in the
   report, as `backupOnce` does.
7. **Export**, when the target is a file: pack the repository with the same
   code as `sengu backup --export`.
8. **Done.** Print the password again, the archive's place, and the command
   to run on Sengu.

The tool can run while the user works. The plan asks them to close their
browser and mail client first, because their profiles change while open.

### The staging view

restic stores each file at the absolute path it read it from, and cannot
rename paths when it backs up. The homes must appear at
`/usr/local/.state/home.bind/<user>` without a write to the old system.
`/usr/local` exists and is used on every source system.

In a new mount namespace (`unshare(CLONE_NEWNS)`, then `/` made `rprivate`):

1. Mount a tmpfs on `/usr/local`. It hides the old system's `/usr/local`
   from restic only, inside the namespace.
2. Write the manifest into it.
3. For each user, mount an overlayfs at
   `/usr/local/.state/home.bind/<user>`, with the real home as the read-only
   lower layer and a tmpfs folder as the upper layer. In the merged view:
   - each folder or file that goes to the kept folder is bind-mounted from
     the real home onto a new mount point under `Moved from <source name>/`
     (made in the upper layer), and its old path is a restic `--exclude`;
   - the report is written as `Moved from <source name>/README.txt`.
   The real home is never written: changes go to the tmpfs upper layer.
4. Become restic (exec). The mounts go with the process, also when it is
   killed: nothing is unmounted by hand.

As built: binds plus excludes, not a rename in the overlay. A rename of a
lower folder needs `redirect_dir=on`, and a rename of a file copies it up
into memory; a bind does neither. The helper is `sengu migrate __stage
SPEC`, started with Go's `SysProcAttr.Unshareflags = CLONE_NEWNS` (which
also makes `/` private in the child). restic is copied into the temporary
folder first, because the tmpfs over `/usr/local` hides a sengu and restic
unpacked there. The overlay's upper and work folders are in the same tmpfs,
under `/usr/local/.sengu-migrate`, which the backup excludes.

If overlayfs cannot use a home as its lower layer (for example a home on
NFS or ecryptfs), stage that home as a plain read-only bind mount instead,
exclude the clean-desktop paths, and say in the report that the old desktop
settings were not carried. A home that is a mount of its own (a separate
partition, systemd-homed) is staged the same way as any other.

## Clean desktop

Three groups of paths, relative to each home. The lists are data in one Go
file, per source, with a comment on each line saying why.

**Left out**, not in the archive at all:

- `homeExcludes` of `cmd/sengu/backup.go` (`.cache`, Trash, Flatpak's app
  store, Flatpak app caches);
- container storage: `.local/share/containers`;
- re-downloadable tool stores: `.cargo/registry`, `.rustup/toolchains`,
  `go/pkg/mod`, `.npm/_cacache`, `.local/share/mise/installs`,
  `.local/share/omarchy` (Omarchy).

**Moved** into `Moved from <source name>/` (kept in the home, has no effect):

- desktop settings: `.config/dconf`, `.local/share/gnome-shell`,
  `.config/gnome-*`, KDE's `.config/k*rc`, `.config/plasma*`,
  `.local/share/plasma*`, `.config/xfce4`, `.config/hypr`, `.config/waybar`,
  `.config/sway`, `.config/i3`, `.config/niri`, `.config/mako`,
  `.config/walker`, `.config/swayosd`, `.config/uwsm`;
- look: `.config/gtk-3.0`, `.config/gtk-4.0`, `.config/Kvantum`,
  `.config/qt5ct`, `.config/qt6ct`, `.icons`, `.themes`;
- session: `.config/autostart`, `.config/environment.d`,
  `.config/mimeapps.list`, `.config/user-dirs.dirs`;
- launchers that call a program of the old system: the `.desktop` files in
  `.local/share/applications` (Omarchy's web apps are among them, see
  "Omarchy");
- shell rc files that source a file of the old desktop, per source (see
  "Omarchy"). The builder checks the default `.bashrc` and `.profile` of
  each source; a clean one stays.

**Carried**: everything else: documents, pictures, music, the browser
profiles (`.mozilla`, `.config/google-chrome`, `.config/chromium`), mail,
`.ssh`, `.gnupg`, `.gitconfig`, editor settings, app data. These are the
user's, and the matching apps read them when installed again.

restore's merge lets the archive's file win over a file of the same name in
the new home (`mergeMove`). This is why the moved paths are renamed in the
archive and not only listed: a carried `.config/gtk-4.0` would replace
Sengu's own.

### Omarchy

Omarchy is Arch with its own layout in the home. Check these facts on a
current Omarchy before building on them:

- Its scripts and defaults live in a git checkout at `~/.local/share/omarchy`.
  The configs in `~/.config` (Hyprland, Waybar, Walker, Mako) call them. The
  checkout is left out; the configs are moved.
- Its `.bashrc` sources a file in that checkout. Moved, so a Sengu terminal
  opens with no error.
- Its web apps are `.desktop` files that start Chromium with `--app=<url>`.
  Moved, and the report lists each name and URL, so the user can add them
  again on Sengu.
- Few or no Flatpak apps: most of its apps are pacman and AUR packages. The
  report's Flathub suggestions matter most here.

## The report

`Moved from <source name>/README.txt` in each carried home, plain text in
Simplified Technical English. English only: the `sengu` CLI is not
translated (CLAUDE.md, Translations), and this report is its output:

1. Where the old desktop settings are and why they are not in use.
2. The Flatpak apps restore installs again.
3. The old system's apps with a match on Flathub, with the Flathub ID and
   the command to install each (`flatpak install flathub <id>`).
4. The old system's apps with no match.
5. Omarchy web apps: name and URL.

As built: files that could not be read are not in the report, which is in
the archive before restic reads the files; restic names them on the
terminal, and `sengu migrate` says so at the end (restic's exit 3 keeps the
snapshot).

App list, as built: the launchers in `/usr/share/applications` and
`/var/lib/snapd/desktop/applications`, without `NoDisplay`, `Hidden`,
`Terminal` and `OnlyShowIn` (a part of one desktop) entries. One way for
the five package managers, it lists only apps with a launcher, and it sees
snaps and AUR packages too. The cost: an app the distribution installed by
default (a calculator) is listed as well.

## App data for the Flatpak apps

Added while building, from the user's question whether Thunderbird comes
along. A carried `~/.thunderbird` is useless on Sengu, where apps come from
Flathub and the Flatpak keeps its profile in
`~/.var/app/org.mozilla.Thunderbird/.thunderbird`. So `migrateAdopt` in
`cmd/sengu/migrate_rules.go` maps the data of common apps (Firefox,
Thunderbird (each also from its XDG folder, `~/.config/mozilla/firefox` and
`~/.config/.thunderbird`, when there is no legacy one), Chrome, Chromium, Brave, Vivaldi, VS Code, Signal, Discord,
Slack, Telegram, LibreOffice, GIMP, KeePassXC, OBS) from the package's and
the snap's folder to the Flatpak's, with the same bind-and-exclude as the
moved settings. The first source that exists wins (the package's before the
snap's); an app whose Flatpak folder already exists in the old home is left
alone. The plan and the report list each one. The Flatpak paths come from
each app's Flathub manifest (`--persist=.mozilla`, `config/...` under
XDG_CONFIG_HOME); check them when an app changes its manifest.

Flathub match, in order: the `.desktop` file ID is a Flathub app ID
(`org.gimp.GIMP`); a short table in the tool maps common IDs
(`firefox` → `org.mozilla.firefox`, `code` → `com.visualstudio.code`, about
fifty lines); else no match. The Flathub app list is read once from Flathub's
API; with no network the report says that suggestions were not checked.

## Wi-Fi

Added after v1, at the user's request. `cmd/sengu/migrate_wifi.go`.

- Read: NetworkManager keyfiles in `/etc/NetworkManager/system-connections`
  and `/run/NetworkManager/system-connections` (Ubuntu's desktop keeps its
  connections in netplan, which renders them under `/run`), then iwd's
  `/var/lib/iwd/*.psk` and `*.open` (Omarchy; a name `=<hex>` is an SSID in
  hex). One network per SSID; NetworkManager's comes first.
- Only `type=wifi`. Wired profiles are bound to the old machine's cards.
  Enterprise Wi-Fi that names certificate files, and iwd's `.8021x`, are
  listed in the plan as not carried.
- A NetworkManager keyfile loses `interface-name`, `permissions`,
  `timestamp`, `mac-address` and `seen-bssids`. An iwd network becomes a
  keyfile with `key-mgmt=wpa-psk` and its passphrase, `hidden` and
  `autoconnect=false` as iwd had them.
- The archive keeps them in the manifest folder `wifi/` as 0600 files. The
  plan lists them, carried by default; `--no-wifi` leaves them out.
- Restore part `network`, in the default parts of a migration archive. It
  writes each to `/etc/NetworkManager/system-connections/migrated-<file>`
  (persistent on Sengu, 94_sengu_state.yaml) as root's 0600 file, skips an
  SSID that Sengu already knows (joined in the installer), and runs
  `nmcli connection reload`. A whole restore does not read it: it brings
  `/usr/local` back with its own connections.

## Changes to restore

Small, in `cmd/sengu/restore.go`:

1. `readPlan` reads `source`. When it is there, `sengu restore` with no
   `--only` runs as `--only homes,apps` and does not offer the whole
   restore. A given `--only` that names `extensions` is an error: a migration
   archive has none.
2. The whole restore refuses a migration archive with a clear message,
   before the layout check, so the user never sees the layout error.
3. `showPlan` says "This archive was made on <name> <version>" from
   `source`, and where the old desktop settings will be.
4. A carried user with no local user: today it is skipped with a line in the
   plan. For a migration archive, the plan says how to fix it in one line:
   `--user <old>=<new>`. The common case is one user on each side with
   different names; then restore asks "Put <old>'s files into <new>'s
   home?" instead of skipping.

`sengu restore --only homes,apps --from ...` already works on such an
archive with no change. The changes above are for a clear first run.

## Phase 2: Welcome

Built. Sengu Welcome offers "Move from another Linux" next to "Restore from
a backup", on every variant, under the same rule (an admin, the full flow,
BackupStatus's `can_restore`).

- Steps (`MigratePages`): Welcome, Where, Password, Move. They are the
  restore's pages with `restoreState.migrate` set: other words, an empty
  folder field (the archive's folder is `<old hostname>-sengu`), no choice
  of a backup (the archive has one), and the confirmation over the Password
  step once `BackupList` has answered.
- The daemon call is `RestoreMigration(source, options, secrets)`, not the
  `RestoreParts` planned here: it takes no parts and no user, only an
  archive of `sengu migrate` (a Sengu backup is refused). Same polkit action
  (`io.kairos.sengu-update.restore`), the same machine-is-new rule and
  argument checks as `Restore` (shared `restoreArgs`), the same job slot
  and `StateRestore`, but no restart. It runs `restorer` with
  `migrationOnly` and `adoptInto` (the machine's one user): the archive's
  user goes into that home whatever the names. An archive with several
  users and none of that name is refused (use the terminal with `--user`).
- When files arrived (success, or some parts left out), the daemon writes
  `restore-result`, so the machine is no longer new: neither a whole restore,
  which would replace the files, nor a second move is offered or allowed.
- After the move, "Continue setup" goes on with the setup flow from the page
  after Welcome; the stamp is written as for any setup. A refused move goes
  back to Where; a failed one goes on too (files may have arrived).
- Welcome cannot read a `.sengu` file on a USB disk (the daemon's
  `uuid:` sources are folders); the guide sends that case to the terminal.

## Live ISO

Built, at the user's request: the live desktop writes an archive from the
old system's disk to a USB drive, before the installer erases it, so
nothing has to be downloaded on the old system.

- `sengu migrate --from-disk` (`cmd/sengu/migrate_disk.go`) finds the old
  system: every file system blkid probes (no udev needed) that is ext4,
  btrfs, xfs or f2fs, not mounted, not a `COS_*` label, mounted read-only
  under `/run/sengu/migrate/N` with the journal replay off (`noload`,
  `norecovery`, `rescue=nologreplay`: a plain `ro` still writes the journal
  of a system that was not shut down cleanly). A system is a root with
  `etc/os-release` and `etc/passwd` that is not Sengu or Kairos. A btrfs
  whose default subvolume is not / is tried at `@`, `root`, `@root`,
  `@rootfs`. `/home` comes from the old fstab (UUID=, LABEL=, PARTUUID=,
  PARTLABEL=, a /dev path; `subvol=` kept). Several systems: the user picks
  one, or `--disk DEV`.
- Encryption: a LUKS partition asks its passphrase (Enter skips it) and is
  unlocked read-only through udisks2's D-Bus (`Encrypted.Unlock` with
  `read-only`): Sengu has libcryptsetup inside udisks2's crypto plugin but
  no cryptsetup binary. LVM has no tools in the image: an LVM volume is
  named as not readable, and the guide sends that case (Ubuntu's encrypted
  default) to the old system.
- `useOldRoot` points every old-system path under the mount: passwd,
  login.defs, os-release, homes, launchers, Wi-Fi (NetworkManager's `/etc`
  folder and netplan's YAML, as `/run` is the live system's; Ubuntu's
  desktop Wi-Fi lives in `/etc/netplan/90-NM-*.yaml`), the Flatpaks
  (`flatpak list` with `FLATPAK_SYSTEM_DIR`/`FLATPAK_USER_DIR`, else the
  app folders' names from Flathub), the disks the target must not be on,
  and the archive's name (the old `/etc/hostname`). `--root DIR` does the
  same for a system already mounted.
- Everything is unmounted and locked again at the end and on Ctrl-C: the
  installer cannot partition a disk that is in use.
- The live welcome shows "Save files from another Linux" under its two
  cards when the image has `sengu-live-migrate` (not the agent): a terminal
  of the session's (`TERMINAL_EXEC`) running `sudo -n sengu migrate
  --from-disk`, which waits for Enter at the end. The archive goes to a
  second USB disk: the live stick is an ISO, read-only.

## Later

- Install the matched Flathub apps after restore, from a checklist in
  Welcome.
- Printers (`/etc/cups/printers.conf`) and Bluetooth pairings.
- Container volumes.

## User guide

A new page, `site/guide/move-from-linux.md`, linked from `index.md`, in
the same change as the feature: download, run `sudo ./sengu migrate`, write
the password down, install Sengu with a user, run `sengu restore --from`,
find the old settings and the report. The Backup page of the guide links to
it. The Backup and restore row of CLAUDE.md names `sengu migrate`.

## Tests

- The manifest: write with the migrate side, read with `readPlan`, and the
  reverse; unknown files are ignored.
- `cmd/sengu/migrate_test.go` on fixture homes, one per source:
  the user selection from `/etc/passwd` and `login.defs`; which paths are
  left out, moved and carried; the same-disk refusal from a fake
  `/sys/class/block`; the report's app list and Flathub match from fixture
  package lists and `.desktop` files.
- Staging: a test in a privileged container that runs the tool on a fixture
  home and checks, after the run, that the home and `/usr/local` are byte for
  byte unchanged and that the snapshot has the expected paths.
- Restore: the existing tests in `cmd/sengu` with a migration manifest: the
  default to parts, the refusal of the whole restore, the user prompt.
- End to end, in `test/`: make an archive in Ubuntu, Fedora, openSUSE, Arch
  and Omarchy-like containers (Omarchy: Arch plus a fixture of its home
  layout), restore each into a booted Sengu test VM, and check a file, its
  owner, a Flatpak app and the moved folder. A first login on COSMIC must
  show no error from the moved settings.

## Left to the builder

- Check the Omarchy facts above on a current release. The test uses a
  stand-in of its home layout, not a real Omarchy.
- As built: the release asset is `sengu-migrate-amd64.tar.gz` (no tag, so
  `releases/latest/download/` is a stable link) with its `.sha256`, built by
  release.yml's `migrate-tool` job; the release job's ISO count now globs
  `*.iso.sha256`. The Flathub table has about sixty lines.
