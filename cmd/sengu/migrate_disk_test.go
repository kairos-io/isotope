package main

import (
	"bufio"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

const ubuntuNetplan = `network:
  version: 2
  wifis:
    NM-1111:
      renderer: NetworkManager
      match:
        name: "wlp2s0"
      dhcp4: true
      access-points:
        "Home":
          auth:
            key-management: "psk"
            password: "secret-home"
          networkmanager:
            uuid: "1111"
            name: "Home"
    NM-2222:
      renderer: NetworkManager
      access-points:
        "Office":
          auth:
            key-management: "eap"
            method: "peap"
            identity: "carla"
    NM-3333:
      renderer: NetworkManager
      access-points:
        "Cafe": {}
        "Lab":
          hidden: true
          auth:
            key-management: "sae"
            password: "wpa3-pw"
`

func TestMigrateReadsNetplanWifi(t *testing.T) {
	nets, reasons := netplanWifi([]byte(ubuntuNetplan))
	got := map[string]string{}
	for i, w := range nets {
		got[w.SSID] = reasons[i]
	}
	if len(nets) != 4 || got["Home"] != "" || got["Cafe"] != "" || got["Lab"] != "" || !strings.Contains(got["Office"], "enterprise") {
		t.Fatalf("networks %q", got)
	}
	for _, w := range nets {
		switch w.SSID {
		case "Home":
			for _, s := range []string{"ssid=Home", "key-mgmt=wpa-psk", "psk=secret-home", "type=wifi"} {
				if !strings.Contains(w.Keyfile, s) {
					t.Errorf("Home lacks %q:\n%s", s, w.Keyfile)
				}
			}
		case "Cafe":
			if strings.Contains(w.Keyfile, "wifi-security") {
				t.Errorf("the open network has security:\n%s", w.Keyfile)
			}
		case "Lab":
			if !strings.Contains(w.Keyfile, "key-mgmt=sae") || !strings.Contains(w.Keyfile, "hidden=true") {
				t.Errorf("Lab:\n%s", w.Keyfile)
			}
		}
		if w.Keyfile != "" {
			if back, reason, ok := nmWifi(w.Keyfile); !ok || reason != "" || back.SSID != w.SSID {
				t.Errorf("%s reads back as %q %q %v", w.SSID, back.SSID, reason, ok)
			}
		}
	}
	if n, _ := netplanWifi([]byte("network: {version: 2, ethernets: {eth0: {dhcp4: true}}}")); len(n) != 0 {
		t.Errorf("an ethernet file: %v", n)
	}
}

// oldUbuntuRoot is an Ubuntu's /, as the live system sees it mounted: one
// user carla, a netplan Wi-Fi, a system Flatpak.
func oldUbuntuRoot(t *testing.T, dir string) {
	t.Helper()
	for rel, content := range map[string]string{
		"etc/os-release": "NAME=\"Ubuntu\"\nPRETTY_NAME=\"Ubuntu 24.04 LTS\"\nID=ubuntu\nID_LIKE=debian\nVERSION_ID=\"24.04\"\n",
		"etc/passwd": "root:x:0:0:root:/root:/bin/bash\n" +
			"carla:x:1000:1000:Carla:/home/carla:/bin/bash\n",
		"etc/hostname":                         "laptop\n",
		"etc/netplan/90-NM-1111.yaml":          ubuntuNetplan,
		"home/carla/Documents/thesis.txt":      "chapter one\n",
		"home/carla/.config/dconf/user":        "gnome\n",
		"home/carla/.mozilla/firefox/p/prefs":  "bookmarks",
		"usr/share/applications/gimp.desktop":  "[Desktop Entry]\nName=GIMP\nExec=gimp\n",
		"var/lib/flatpak/app/org.gimp.GIMP/.x": "",
	} {
		p := filepath.Join(dir, rel)
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		write(t, p, content)
	}
}

// resetOldRootPaths puts back the real paths that useOldRoot prefixes;
// migrateSetup pointed them at its own fixture.
func resetOldRootPaths() {
	migrateNMDirs = []string{"/etc/NetworkManager/system-connections", "/run/NetworkManager/system-connections"}
	migrateIwdDir = "/var/lib/iwd"
	migrateAppDirs = []string{"/usr/share/applications", "/var/lib/snapd/desktop/applications"}
}

func TestMigrateUseOldRoot(t *testing.T) {
	migrateSetup(t, archRelease)
	dir := t.TempDir()
	oldUbuntuRoot(t, dir)
	resetOldRootPaths()
	useOldRoot(dir)
	users, err := oldUsers()
	if err != nil || len(users) != 1 || users[0].Home != filepath.Join(dir, "home/carla") {
		t.Fatalf("users %+v %v", users, err)
	}
	if migrateHostname() != "laptop" {
		t.Errorf("hostname %q", migrateHostname())
	}
	for _, d := range migrateNMDirs {
		if !under(d, dir) || under(d, filepath.Join(dir, "run")) {
			t.Errorf("NetworkManager folder %s", d)
		}
	}
	nets, _ := oldWifi()
	if len(nets) != 3 {
		t.Errorf("Wi-Fi from netplan: %+v", nets)
	}
	lists := flatpakListsAt(dir, users)
	if !strings.Contains(string(lists[manifestFlatpakSys]), "org.gimp.GIMP") {
		t.Errorf("flatpaks %q", lists)
	}
	if !under(migrateSystemPaths[0], dir) {
		t.Errorf("system paths %v", migrateSystemPaths)
	}
	os.Remove(filepath.Join(dir, "etc/hostname"))
	if migrateHostname() != "old-ubuntu" {
		t.Errorf("hostname without etc/hostname: %q", migrateHostname())
	}
}

// TestMigrateFromARootWithRestic: --root reads an old Ubuntu mounted
// elsewhere (as --from-disk does on the live system), and the archive
// restores like any other.
func TestMigrateFromARootWithRestic(t *testing.T) {
	needRealRestic(t)
	p := backupSetup(t)
	migrateSetup(t, archRelease)
	resetOldRootPaths()
	dir := t.TempDir()
	oldUbuntuRoot(t, dir)
	oldPersist, oldRun := migrateStagePersist, migrateRunStage
	t.Cleanup(func() { migrateStagePersist, migrateRunStage = oldPersist, oldRun })
	migrateStagePersist = p.Persist
	migrateRunStage = func(specFile string, env []string, stdout, stderr io.Writer) error {
		var spec stageSpec
		if err := readStageSpecForTest(specFile, &spec); err != nil {
			return err
		}
		if err := setupStage(spec, copyMounter, stderr); err != nil {
			return err
		}
		cmd := exec.Command(spec.Restic, spec.Args...)
		cmd.Env, cmd.Stdout, cmd.Stderr = env, stdout, stderr
		return cmd.Run()
	}
	// No flatpak runs: the list comes from the folders, the install is
	// recorded.
	var installs []string
	inner := sysCommand
	sysCommand = func(name string, args ...string) *exec.Cmd {
		if name == "flatpak" {
			if len(args) > 0 && args[0] == "install" {
				installs = append(installs, strings.Join(args, " "))
				return exec.Command("true")
			}
			return exec.Command("false")
		}
		return inner(name, args...)
	}
	target := t.TempDir()
	code, out, errOut := runCLI("pw-123\n", "migrate", "--root", dir, "--to", target, "--password-stdin", "--yes")
	if code != exitOK {
		t.Fatalf("migrate: %d %s %s", code, out, errOut)
	}
	if !strings.Contains(out, "This is Ubuntu") || !strings.Contains(out, "Home") {
		t.Errorf("plan:\n%s", out)
	}
	repo := filepath.Join(target, "laptop-sengu")
	if !exists(filepath.Join(repo, "config")) {
		t.Fatalf("no laptop-sengu in %s", target)
	}

	os.RemoveAll(p.Persist)
	os.MkdirAll(p.homeState()+"/anna", 0o755)
	code, out, errOut = runCLI("pw-123\ny\ny\n", "restore", "--from", repo)
	if code != exitOK {
		t.Fatalf("restore: %d %s %s", code, out, errOut)
	}
	ah := p.homeState() + "/anna"
	for path, want := range map[string]string{
		"Documents/thesis.txt":                                  "chapter one\n",
		".var/app/org.mozilla.firefox/.mozilla/firefox/p/prefs": "bookmarks",
		"Moved from Ubuntu/.config/dconf/user":                  "gnome\n",
	} {
		if b, err := os.ReadFile(filepath.Join(ah, path)); err != nil || string(b) != want {
			t.Errorf("%s: %q %v", path, b, err)
		}
	}
	if !exists(filepath.Join(restoreNMDir, "migrated-01-Home.nmconnection")) {
		t.Errorf("no Wi-Fi from netplan: %s", out)
	}
	if len(installs) != 1 || !strings.Contains(installs[0], "flathub org.gimp.GIMP") {
		t.Errorf("flatpak installs %q", installs)
	}
	// --root refuses a folder that is not a system.
	if code, _, errOut := runCLI("", "migrate", "--root", t.TempDir(), "--dry-run"); code != exitError || !strings.Contains(errOut, "not a Linux system") {
		t.Errorf("--root of an empty folder: %d %s", code, errOut)
	}
}

// fakeDisks stands in for blkid, the mounts and udisks2: each device is a
// folder of files, mounted by copying it (a btrfs subvolume is its
// subfolder).
type fakeDisks struct {
	t       *testing.T
	blkid   string
	inside  map[string]string // cleartext device -> its blkid
	content map[string]string // device -> folder
	mounted map[string]bool   // mount points
	locked  []string
	pass    string
}

func (f *fakeDisks) install(t *testing.T) {
	oldBlkid, oldMount, oldUnmount, oldUnlock, oldMounted, oldDir := migrateBlkid, migrateMount, migrateUnmount, migrateUnlock, migrateMountedDevs, migrateMountDir
	t.Cleanup(func() {
		migrateBlkid, migrateMount, migrateUnmount, migrateUnlock, migrateMountedDevs, migrateMountDir = oldBlkid, oldMount, oldUnmount, oldUnlock, oldMounted, oldDir
	})
	f.mounted = map[string]bool{}
	migrateMountDir = filepath.Join(t.TempDir(), "mnt")
	migrateBlkid = func(devs ...string) ([]byte, error) {
		if len(devs) == 1 {
			return []byte(f.inside[devs[0]]), nil
		}
		return []byte(f.blkid), nil
	}
	migrateMountedDevs = func() map[string]bool { return map[string]bool{"/dev/sdb1": true} }
	migrateMount = func(src, target, fstype string, flags uintptr, data string) error {
		dir, ok := f.content[src]
		if !ok {
			return os.ErrNotExist
		}
		if !strings.Contains(data, roOptions(fstype)) {
			t.Errorf("mount %s %s without %q: %q", src, fstype, roOptions(fstype), data)
		}
		for _, o := range strings.Split(data, ",") {
			if sv, ok := strings.CutPrefix(o, "subvol="); ok {
				dir = filepath.Join(dir, sv)
			}
		}
		f.mounted[target] = true
		return exec.Command("cp", "-a", dir+"/.", target).Run()
	}
	migrateUnmount = func(dir string) error {
		delete(f.mounted, dir)
		entries, _ := os.ReadDir(dir)
		for _, e := range entries {
			os.RemoveAll(filepath.Join(dir, e.Name()))
		}
		return nil
	}
	migrateUnlock = func(dev, pass string) (string, func(), error) {
		if pass != f.pass {
			return "", nil, os.ErrPermission
		}
		clear := "/dev/mapper/luks-" + filepath.Base(dev)
		return clear, func() { f.locked = append(f.locked, clear) }, nil
	}
}

func mkTree(t *testing.T, files map[string]string) string {
	t.Helper()
	dir := t.TempDir()
	for rel, content := range files {
		p := filepath.Join(dir, rel)
		os.MkdirAll(filepath.Dir(p), 0o755)
		write(t, p, content)
	}
	return dir
}

func TestMigrateFindsTheOldSystemOnTheDisk(t *testing.T) {
	migrateSetup(t, archRelease)
	osr := "NAME=Fedora\nPRETTY_NAME=\"Fedora Linux 41\"\nID=fedora\n"
	// Fedora: btrfs with the subvolumes root and home, /home from fstab.
	fedora := mkTree(t, map[string]string{
		"root/etc/os-release":             osr,
		"root/etc/passwd":                 "carla:x:1000:1000::/home/carla:/bin/bash\n",
		"root/etc/fstab":                  "UUID=bbbb / btrfs subvol=root,compress=zstd:1 0 0\nUUID=bbbb /home btrfs subvol=home,compress=zstd:1 0 0\n",
		"home/carla/Documents/thesis.txt": "chapter one\n",
	})
	sengu := mkTree(t, map[string]string{"etc/os-release": "ID=sengu\n", "etc/passwd": "", "etc/sengu/release": "x"})
	f := &fakeDisks{t: t, content: map[string]string{"/dev/nvme0n1p2": fedora, "/dev/sda2": sengu, "/dev/sdb1": sengu}}
	f.blkid = "DEVNAME=/dev/nvme0n1p1\nTYPE=vfat\nUUID=AAAA\n\n" +
		"DEVNAME=/dev/nvme0n1p2\nTYPE=btrfs\nUUID=bbbb\n\n" +
		"DEVNAME=/dev/sda2\nTYPE=ext4\nLABEL=COS_PERSISTENT\n\n" +
		"DEVNAME=/dev/sdb1\nTYPE=iso9660\n\n" +
		"DEVNAME=/dev/nvme1n1p1\nTYPE=LVM2_member\n"
	f.install(t)
	var out strings.Builder
	s, release, err := findOldSystem("", true, bufio.NewReader(strings.NewReader("")), &out)
	if err != nil {
		t.Fatalf("%v\n%s", err, out.String())
	}
	if s.Name != "Fedora Linux 41" || s.Dev != "/dev/nvme0n1p2" {
		t.Fatalf("found %+v", s)
	}
	if b, _ := os.ReadFile(filepath.Join(s.Root, "home/carla/Documents/thesis.txt")); string(b) != "chapter one\n" {
		t.Errorf("/home is not mounted from the subvolume home: %q", b)
	}
	if !strings.Contains(out.String(), "LVM") {
		t.Errorf("the LVM volume is not named:\n%s", out.String())
	}
	release()
	if len(f.mounted) != 0 {
		t.Errorf("still mounted after release: %v", f.mounted)
	}
}

func TestMigrateUnlocksAnEncryptedDisk(t *testing.T) {
	migrateSetup(t, archRelease)
	// Omarchy: LUKS, btrfs inside with @ and @home, archinstall's fstab.
	omarchy := mkTree(t, map[string]string{
		"@/etc/os-release":                   "NAME=\"Arch Linux\"\nID=arch\n",
		"@/etc/passwd":                       "carla:x:1000:1000::/home/carla:/bin/bash\n",
		"@/etc/fstab":                        "UUID=cccc / btrfs rw,subvol=/@ 0 0\nUUID=cccc /home btrfs rw,subvol=/@home 0 0\n",
		"@home/carla/.local/share/omarchy/x": "",
	})
	f := &fakeDisks{t: t, pass: "luks-pw", content: map[string]string{"/dev/mapper/luks-nvme0n1p2": omarchy},
		inside: map[string]string{"/dev/mapper/luks-nvme0n1p2": "DEVNAME=/dev/mapper/luks-nvme0n1p2\nTYPE=btrfs\nUUID=cccc\n"}}
	f.blkid = "DEVNAME=/dev/nvme0n1p1\nTYPE=vfat\n\nDEVNAME=/dev/nvme0n1p2\nTYPE=crypto_LUKS\nUUID=dddd\n"
	f.install(t)
	var out strings.Builder
	// A wrong passphrase, then the right one.
	s, release, err := findOldSystem("", true, bufio.NewReader(strings.NewReader("wrong\nluks-pw\n")), &out)
	if err != nil {
		t.Fatalf("%v\n%s", err, out.String())
	}
	if !strings.Contains(out.String(), "did not open") || s.Name != "Arch Linux" {
		t.Fatalf("%+v\n%s", s, out.String())
	}
	if !isDir(filepath.Join(s.Root, "home/carla/.local/share/omarchy")) {
		t.Error("/home is not the subvolume @home")
	}
	release()
	if len(f.locked) != 1 {
		t.Errorf("locked %v", f.locked)
	}

	// Enter skips it: nothing is found, and the error says what to do.
	f.locked = nil
	out.Reset()
	if _, _, err := findOldSystem("", true, bufio.NewReader(strings.NewReader("\n")), &out); err == nil ||
		!strings.Contains(out.String(), "skipped") {
		t.Errorf("skipped: %v\n%s", err, out.String())
	}
	// With --yes there is no one to ask.
	out.Reset()
	if _, _, err := findOldSystem("", false, nil, &out); err == nil || !strings.Contains(out.String(), "without --yes") {
		t.Errorf("--yes: %v\n%s", err, out.String())
	}
}

func TestMigratePicksOneOfSeveralSystems(t *testing.T) {
	migrateSetup(t, archRelease)
	sys := func(name string) string {
		return mkTree(t, map[string]string{"etc/os-release": "PRETTY_NAME=\"" + name + "\"\n", "etc/passwd": "", "home/.keep": ""})
	}
	f := &fakeDisks{t: t, content: map[string]string{"/dev/sda1": sys("Debian 12"), "/dev/sda2": sys("Ubuntu 24.04")}}
	f.blkid = "DEVNAME=/dev/sda1\nTYPE=ext4\n\nDEVNAME=/dev/sda2\nTYPE=xfs\n"
	f.install(t)
	var out strings.Builder
	s, release, err := findOldSystem("", true, bufio.NewReader(strings.NewReader("7\n2\n")), &out)
	if err != nil || s.Name != "Ubuntu 24.04" {
		t.Fatalf("%+v %v\n%s", s, err, out.String())
	}
	if len(f.mounted) != 1 {
		t.Errorf("the system not chosen is still mounted: %v", f.mounted)
	}
	release()
	// --yes cannot choose; --disk can.
	if _, _, err := findOldSystem("", false, nil, io.Discard); err == nil || !strings.Contains(err.Error(), "--disk") {
		t.Errorf("--yes with two systems: %v", err)
	}
	s, release, err = findOldSystem("/dev/sda1", false, nil, io.Discard)
	if err != nil || s.Name != "Debian 12" || len(f.mounted) != 1 {
		t.Fatalf("--disk: %+v %v %v", s, err, f.mounted)
	}
	release()
}

func TestMigrateParsesFstabAndBlkid(t *testing.T) {
	devs := parseBlkid([]byte("DEVNAME=/dev/sda1\nUUID=1\nTYPE=ext4\nPARTUUID=p1\n\nDEVNAME=/dev/sda2\nLABEL=home\nTYPE=xfs\n"))
	if len(devs) != 2 || devs[0].UUID != "1" || devs[1].Label != "home" {
		t.Fatalf("%+v", devs)
	}
	for spec, want := range map[string]string{"UUID=1": "/dev/sda1", "LABEL=home": "/dev/sda2", "PARTUUID=p1": "/dev/sda1", "/dev/sda2": "/dev/sda2"} {
		if d, ok := resolveSpec(spec, devs); !ok || d.Dev != want {
			t.Errorf("%s: %v %v", spec, d, ok)
		}
	}
	e := parseFstab([]byte("# c\nUUID=1 / ext4 defaults 0 1\nLABEL=home /home\\040x xfs defaults 0 2\n"))
	if len(e) != 2 || e[1].Dir != "/home x" {
		t.Fatalf("%+v", e)
	}
	if subvolOpt("rw,subvol=/@home,compress=zstd") != "subvol=/@home" {
		t.Error("subvol")
	}
}
