package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// migrateSetup is an old Linux system in a temporary directory: an
// os-release, a passwd with one person, carla, and her home.
func migrateSetup(t *testing.T, osRelease string) (root, home string) {
	t.Helper()
	root = t.TempDir()
	vars := []*string{&migrateOSRelease, &migratePasswd, &migrateLoginDefs, &migrateHomeRoot, &migrateSenguRelease, &migrateSysBlock}
	old := make([]string, len(vars))
	for i, v := range vars {
		old[i] = *v
	}
	oldRoot, oldApps, oldFlathub, oldIsRoot := migrateMediaRoots, migrateAppDirs, flathubApps, migrateIsRoot
	oldNM, oldIwd, oldRestoreNM, oldCmd := migrateNMDirs, migrateIwdDir, restoreNMDir, sysCommand
	oldNetplan, oldRootDir, oldSysPaths, oldAppDirs := migrateNetplanDir, migrateRootDir, migrateSystemPaths, migrateAppDirs
	t.Cleanup(func() {
		migrateNetplanDir, migrateRootDir, migrateSystemPaths, migrateAppDirs = oldNetplan, oldRootDir, oldSysPaths, oldAppDirs
		for i, v := range vars {
			*v = old[i]
		}
		migrateMediaRoots, migrateAppDirs, flathubApps, migrateIsRoot = oldRoot, oldApps, oldFlathub, oldIsRoot
		migrateNMDirs, migrateIwdDir, restoreNMDir, sysCommand = oldNM, oldIwd, oldRestoreNM, oldCmd
	})
	migrateNMDirs = []string{filepath.Join(root, "nm"), filepath.Join(root, "run-nm")}
	migrateIwdDir = filepath.Join(root, "iwd")
	migrateNetplanDir = filepath.Join(root, "netplan")
	migrateRootDir = ""
	restoreNMDir = filepath.Join(root, "sengu-nm")
	nmcliCalls = nil
	sysCommand = func(name string, args ...string) *exec.Cmd {
		if name == "nmcli" {
			nmcliCalls = append(nmcliCalls, strings.Join(args, " "))
			return exec.Command("true")
		}
		return oldCmd(name, args...)
	}
	for name, content := range map[string]string{
		"nm/Home.nmconnection": "[connection]\nid=Home\nuuid=1\ntype=wifi\ninterface-name=wlp2s0\npermissions=user:carla;\n\n" +
			"[wifi]\nmac-address=AA:BB:CC:DD:EE:FF\nmode=infrastructure\nseen-bssids=11:22:33:44:55:66;\nssid=Home\n\n" +
			"[wifi-security]\nkey-mgmt=wpa-psk\npsk=secret-home\n\n[ipv4]\nmethod=auto\n",
		"nm/Wired.nmconnection": "[connection]\nid=Wired\ntype=ethernet\n",
		"nm/Work.nmconnection": "[connection]\nid=Work\ntype=wifi\n\n[wifi]\nssid=Work\n\n" +
			"[802-1x]\neap=tls;\nca-cert=/etc/ssl/work.pem\n",
		"run-nm/netplan-Cafe.nmconnection": "[connection]\nid=netplan-Cafe\ntype=wifi\n\n[wifi]\nssid=67;97;102;101;\n",
		"iwd/Home.psk":                     "[Security]\nPassphrase=older-home\n",
		"iwd/Library.psk":                  "[Security]\nPassphrase=books 4 all\n\n[Settings]\nHidden=true\n",
		"iwd/=c3a9.open":                   "",
		"iwd/Campus.8021x":                 "[Security]\nEAP-Method=PEAP\n",
	} {
		p := filepath.Join(root, name)
		os.MkdirAll(filepath.Dir(p), 0o700)
		write(t, p, content)
	}
	migrateOSRelease = filepath.Join(root, "os-release")
	migratePasswd = filepath.Join(root, "passwd")
	migrateLoginDefs = filepath.Join(root, "login.defs")
	migrateHomeRoot = filepath.Join(root, "home")
	migrateSenguRelease = filepath.Join(root, "no-sengu-release")
	migrateSysBlock = filepath.Join(root, "sys-dev-block")
	migrateMediaRoots = nil
	migrateAppDirs = []string{filepath.Join(root, "applications")}
	migrateIsRoot = func() bool { return true }
	flathubApps = func() map[string]bool {
		return map[string]bool{"org.mozilla.firefox": true, "org.gimp.GIMP": true}
	}

	home = filepath.Join(migrateHomeRoot, "carla")
	files := map[string]string{
		"Documents/thesis.txt":                    "chapter one\n",
		".cache/big/blob":                         "cache\n",
		".config/hypr/hyprland.conf":              "bind = SUPER, Return, exec, alacritty\n",
		".config/kwinrc":                          "[Windows]\n",
		".config/nvim/init.lua":                   "vim.o.number = true\n",
		".config/autostart/old.desktop":           "[Desktop Entry]\nExec=old\n",
		".local/share/omarchy/default/bash/rc":    "echo omarchy\n",
		".local/share/applications/chat.desktop":  "[Desktop Entry]\nName=Chat\nExec=chromium --new-window --app=\"https://chat.example.com\"\n",
		".local/share/applications/notes.desktop": "[Desktop Entry]\nName=Notes\nExec=notes %U\n",
		".bashrc":                                                     "source ~/.local/share/omarchy/default/bash/rc\n",
		".mozilla/firefox/profile/places.sqlite":                      "bookmarks",
		".thunderbird/profile/prefs.js":                               "mail",
		"snap/thunderbird/common/.thunderbird/x":                      "older snap profile",
		".config/google-chrome/Default/Bookmarks":                     "chrome",
		".var/app/com.google.Chrome/config/google-chrome/Local State": "already a Flatpak",
	}
	for rel, content := range files {
		p := filepath.Join(home, rel)
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		write(t, p, content)
	}
	os.MkdirAll(filepath.Join(root, "applications"), 0o755)
	write(t, filepath.Join(root, "applications", "firefox.desktop"), "[Desktop Entry]\nName=Firefox\nExec=firefox %u\n")
	write(t, filepath.Join(root, "applications", "gimp.desktop"), "[Desktop Entry]\nName=GIMP\nExec=gimp\n")
	write(t, filepath.Join(root, "applications", "htop.desktop"), "[Desktop Entry]\nName=htop\nExec=htop\nTerminal=true\n")
	write(t, filepath.Join(root, "applications", "frobnicator.desktop"), "[Desktop Entry]\nName=Frobnicator\nExec=frob\n")
	write(t, migrateOSRelease, osRelease)
	write(t, migratePasswd, "root:x:0:0:root:/root:/bin/bash\n"+
		"daemon:x:2:2::/:/usr/sbin/nologin\n"+
		"carla:x:1000:1000:Carla:"+home+":/bin/bash\n"+
		"svc:x:1001:1001::"+filepath.Join(migrateHomeRoot, "svc")+":/usr/sbin/nologin\n"+
		"ghost:x:1002:1002::"+filepath.Join(migrateHomeRoot, "ghost")+":/bin/bash\n"+
		"outside:x:1003:1003::/srv/outside:/bin/bash\n")
	os.MkdirAll(filepath.Join(migrateHomeRoot, "svc"), 0o755)
	return root, home
}

// nmcliCalls are the nmcli commands a restore ran.
var nmcliCalls []string

const archRelease = "NAME=\"Arch Linux\"\nPRETTY_NAME=\"Arch Linux\"\nID=arch\n"

func TestMigrateFindsThePeople(t *testing.T) {
	_, home := migrateSetup(t, archRelease)
	users, err := oldUsers()
	if err != nil {
		t.Fatal(err)
	}
	// Not root (UID), not svc (nologin), not ghost (no home), not outside
	// (not under /home).
	if len(users) != 1 || users[0].Name != "carla" || users[0].UID != 1000 || users[0].Home != home {
		t.Fatalf("users: %+v", users)
	}
	write(t, migrateLoginDefs, "UID_MIN 2000\n")
	if users, _ := oldUsers(); len(users) != 0 {
		t.Errorf("UID_MIN 2000 still finds %+v", users)
	}
	if _, err := pickUsers([]oldUser{{Name: "carla"}}, []string{"dan"}); err == nil {
		t.Error("--users with a user that does not exist")
	}
}

func TestMigrateDetectsTheSource(t *testing.T) {
	omarchyHome := t.TempDir()
	os.MkdirAll(filepath.Join(omarchyHome, ".local/share/omarchy"), 0o755)
	for _, c := range []struct {
		osr, force string
		homes      []string
		family     string
		moved      string
	}{
		{"NAME=\"Ubuntu\"\nPRETTY_NAME=\"Ubuntu 24.04 LTS\"\nID=ubuntu\nID_LIKE=debian\n", "", nil, "ubuntu", "Moved from Ubuntu"},
		{"NAME=\"Linux Mint\"\nID=linuxmint\nID_LIKE=\"ubuntu debian\"\n", "", nil, "ubuntu", "Moved from Linux Mint"},
		{"NAME=\"Fedora Linux\"\nID=fedora\nVERSION_ID=41\n", "", nil, "fedora", "Moved from Fedora Linux"},
		{"NAME=\"openSUSE Tumbleweed\"\nID=\"opensuse-tumbleweed\"\nID_LIKE=\"opensuse suse\"\n", "", nil, "opensuse", "Moved from openSUSE Tumbleweed"},
		{archRelease, "", []string{t.TempDir()}, "arch", "Moved from Arch Linux"},
		{archRelease, "", []string{omarchyHome}, "omarchy", "Moved from Omarchy"},
		{"NAME=\"EndeavourOS\"\nID=endeavouros\nID_LIKE=arch\n", "", nil, "arch", "Moved from EndeavourOS"},
		{"NAME=\"Void\"\nID=void\n", "", nil, "generic", "Moved from Void"},
		{"NAME=\"Void\"\nID=void\n", "arch", nil, "arch", "Moved from Void"},
		{"", "", nil, "generic", "Moved from Linux"},
	} {
		f := filepath.Join(t.TempDir(), "os-release")
		write(t, f, c.osr)
		s, err := detectSource(readOSRelease(f), c.homes, c.force)
		if err != nil || s.Family != c.family || s.Moved != c.moved {
			t.Errorf("%q: %+v %v, want %s %q", c.osr, s, err, c.family, c.moved)
		}
	}
	if _, err := detectSource(nil, nil, "windows"); err == nil {
		t.Error("--source windows")
	}
}

func TestMigrateCleanDesktopRules(t *testing.T) {
	_, home := migrateSetup(t, archRelease)
	got := movedPaths(home, rulesFor("omarchy"))
	want := []string{".bashrc", ".config/autostart", ".config/hypr", ".config/kwinrc", ".local/share/applications"}
	if strings.Join(got, " ") != strings.Join(want, " ") {
		t.Errorf("omarchy moves %q, want %q", got, want)
	}
	// Elsewhere .bashrc is the user's own.
	if got := movedPaths(home, rulesFor("ubuntu")); contains(got, ".bashrc") {
		t.Errorf("ubuntu moves .bashrc: %q", got)
	}
	r := rulesFor("omarchy")
	for rel, want := range map[string]bool{
		".cache":                     true,
		".cache/big/blob":            true,
		".local/share/omarchy/x":     true,
		".var/app/org.x.Y/cache/z":   true,
		".config/nvim/init.lua":      false,
		".local/share/omarchyfoo":    false,
		"Documents/.cache-notes.txt": false,
	} {
		if matchPath(r.LeaveOut, rel) != want {
			t.Errorf("left out %s: %v, want %v", rel, !want, want)
		}
	}
	if matchPath(rulesFor("arch").LeaveOut, ".local/share/omarchy") {
		t.Error("plain Arch leaves out ~/.local/share/omarchy")
	}
}

func TestMigrateAdoptsAppDataForFlatpaks(t *testing.T) {
	_, home := migrateSetup(t, archRelease)
	r := rulesFor("arch")
	got := adoptions(home, r, movedPaths(home, r))
	var s []string
	for _, a := range got {
		s = append(s, a.From+">"+a.To)
	}
	// Thunderbird's package profile wins over its snap's, and Chrome has
	// its Flatpak folder already.
	want := ".mozilla>.var/app/org.mozilla.firefox/.mozilla .thunderbird>.var/app/org.mozilla.Thunderbird/.thunderbird"
	if strings.Join(s, " ") != want {
		t.Errorf("adoptions %q, want %q", strings.Join(s, " "), want)
	}

	// A profile in the XDG folders, with no legacy one: into the Flatpak's
	// XDG_CONFIG_HOME.
	os.RemoveAll(filepath.Join(home, ".mozilla"))
	os.RemoveAll(filepath.Join(home, ".thunderbird"))
	os.RemoveAll(filepath.Join(home, "snap"))
	for _, d := range []string{".config/mozilla/firefox/p", ".config/.thunderbird/p"} {
		os.MkdirAll(filepath.Join(home, d), 0o755)
	}
	s = nil
	for _, a := range adoptions(home, r, movedPaths(home, r)) {
		s = append(s, a.From+">"+a.To)
	}
	want = ".config/mozilla/firefox>.var/app/org.mozilla.firefox/config/mozilla/firefox " +
		".config/.thunderbird>.var/app/org.mozilla.Thunderbird/config/.thunderbird"
	if strings.Join(s, " ") != want {
		t.Errorf("XDG adoptions %q, want %q", strings.Join(s, " "), want)
	}
}

func TestMigrateHomeSizeSkipsWhatIsLeftOut(t *testing.T) {
	_, home := migrateSetup(t, archRelease)
	size, top := homeSize(home, rulesFor("omarchy").LeaveOut)
	if top[".cache"] != 0 || top["Documents"] != int64(len("chapter one\n")) {
		t.Errorf("top: %v", top)
	}
	if size == 0 || size > 1000 {
		t.Errorf("size %d", size)
	}
}

// fakeSysfs makes /sys/dev/block entries: sda2 and sda3 (a LUKS dm-0 on
// it) on the internal disk sda, and sdb1 on a USB disk.
func fakeSysfs(t *testing.T) {
	t.Helper()
	dev := filepath.Join(filepath.Dir(migrateSysBlock), "devices")
	for _, d := range []string{"pci/block/sda/sda2", "pci/block/sda/sda3", "usb/block/sdb/sdb1"} {
		os.MkdirAll(filepath.Join(dev, d), 0o755)
		write(t, filepath.Join(dev, d, "partition"), "1\n")
	}
	os.MkdirAll(filepath.Join(dev, "virtual/block/dm-0/slaves"), 0o755)
	os.Symlink(filepath.Join(dev, "pci/block/sda/sda3"), filepath.Join(dev, "virtual/block/dm-0/slaves/sda3"))
	os.MkdirAll(migrateSysBlock, 0o755)
	for majmin, d := range map[string]string{"8:2": "pci/block/sda/sda2", "253:0": "virtual/block/dm-0", "8:17": "usb/block/sdb/sdb1"} {
		os.Symlink(filepath.Join(dev, d), filepath.Join(migrateSysBlock, majmin))
	}
}

func TestMigrateRefusesATargetOnTheSystemDisk(t *testing.T) {
	root, _ := migrateSetup(t, archRelease)
	p := backupSetup(t) // onTmpfs off, mountinfoPath into root
	_ = p
	fakeSysfs(t)
	internal := filepath.Join(root, "data")
	usb := filepath.Join(root, "usb")
	luks := filepath.Join(root, "home") // /home on LUKS on sda3
	os.MkdirAll(internal, 0o755)
	os.MkdirAll(usb, 0o755)
	mountinfoPath = filepath.Join(root, "mountinfo")
	write(t, mountinfoPath, ""+
		"1 0 8:2 / / rw - ext4 /dev/sda2 rw\n"+
		"2 1 253:0 / "+luks+" rw - ext4 /dev/mapper/home rw\n"+
		"3 1 8:17 / "+usb+" rw - vfat /dev/sdb1 rw\n"+
		"4 1 0:50 / "+filepath.Join(root, "nas")+" rw - nfs4 nas:/x rw\n")
	old := migrateSystemPaths
	migrateSystemPaths = []string{luks}
	t.Cleanup(func() { migrateSystemPaths = old })
	m := migration{stdout: io.Discard}
	if _, err := m.checkTarget(internal, nil); err == nil || !strings.Contains(err.Error(), "sda") {
		t.Errorf("a target on sda, where /home's LUKS lives: %v", err)
	}
	if kind, err := m.checkTarget(usb, nil); err != nil || kind != targetDir {
		t.Errorf("a USB disk: %q %v", kind, err)
	}
	if kind, err := m.checkTarget(filepath.Join(usb, "laptop.sengu"), nil); err != nil || kind != targetFile {
		t.Errorf("a file on a USB disk: %q %v", kind, err)
	}
	if _, err := m.checkTarget(filepath.Join(usb, "nope"), nil); err == nil {
		t.Error("a folder that does not exist, not a .sengu file")
	}
	if kind, err := m.checkTarget("sftp:me@nas:/x", nil); err != nil || kind != targetURL {
		t.Errorf("a URL: %q %v", kind, err)
	}
	m.sameDisk = true
	if _, err := m.checkTarget(internal, nil); err != nil {
		t.Errorf("--same-disk-i-know: %v", err)
	}
}

func TestMigrateMatchesAppsOnFlathub(t *testing.T) {
	apps := []desktopEntry{
		{ID: "firefox", Name: "Firefox"}, {ID: "org.gimp.GIMP", Name: "GIMP"},
		{ID: "libreoffice-writer", Name: "LibreOffice Writer"}, {ID: "libreoffice-calc", Name: "LibreOffice Calc"},
		{ID: "frob", Name: "Frobnicator"},
	}
	known := map[string]bool{"org.mozilla.firefox": true, "org.gimp.GIMP": true, "org.libreoffice.LibreOffice": true}
	got := matchApps(apps, known)
	if len(got) != 4 {
		t.Fatalf("LibreOffice twice, or an app lost: %+v", got)
	}
	want := map[string]string{"Firefox": "org.mozilla.firefox", "GIMP": "org.gimp.GIMP", "LibreOffice Writer": "org.libreoffice.LibreOffice", "Frobnicator": ""}
	for _, m := range got {
		if want[m.Name] != m.Flathub || (m.Flathub != "") != m.Checked {
			t.Errorf("%+v", m)
		}
	}
	// Offline: the table's guesses, not checked; a reverse-DNS name alone
	// is not a guess.
	for _, m := range matchApps(apps, nil) {
		if m.Checked || (m.Name == "Firefox") != (m.Flathub == "org.mozilla.firefox") && m.Name != "LibreOffice Writer" {
			t.Errorf("offline: %+v", m)
		}
	}
}

func TestMigrateReadsAppsAndWebApps(t *testing.T) {
	_, home := migrateSetup(t, archRelease)
	var names []string
	for _, a := range installedApps() {
		names = append(names, a.Name)
	}
	if strings.Join(names, ",") != "Firefox,Frobnicator,GIMP" {
		t.Errorf("apps (a terminal app is not one): %q", names)
	}
	w := webApps(filepath.Join(home, ".local/share/applications"))
	if len(w) != 1 || w[0].Name != "Chat" || w[0].URL != "https://chat.example.com" {
		t.Errorf("web apps: %+v", w)
	}
}

func TestMigrateReport(t *testing.T) {
	text := migrateReport(reportData{
		Source:   sourceInfo{Name: "Omarchy", Moved: "Moved from Omarchy"},
		Moved:    []string{".config/hypr"},
		LeftOut:  []string{".cache"},
		Flatpaks: []string{"org.signal.Signal"},
		Apps:     []appMatch{{Name: "Firefox", Flathub: "org.mozilla.firefox", Checked: true}, {Name: "Frobnicator"}},
		Checked:  true,
		WebApps:  []webApp{{Name: "Chat", URL: "https://chat.example.com"}},
	})
	for _, w := range []string{"Moved from Omarchy\n==================\n", "~/.config/hypr", "org.signal.Signal",
		"flatpak install flathub org.mozilla.firefox", "  Frobnicator\n", "https://chat.example.com", "~/.cache"} {
		if !strings.Contains(text, w) {
			t.Errorf("report lacks %q:\n%s", w, text)
		}
	}
	if offline := migrateReport(reportData{Source: sourceInfo{Name: "X"}}); !strings.Contains(offline, "could not be read") {
		t.Errorf("an offline report does not say so:\n%s", offline)
	}
}

func TestMigrateStageSpec(t *testing.T) {
	_, home := migrateSetup(t, archRelease)
	src, _ := detectSource(readOSRelease(migrateOSRelease), []string{home}, "")
	h := migrateHome{oldUser: oldUser{Name: "carla", UID: 1000, GID: 1000, Home: home}, Rules: rulesFor(src.Family)}
	h.Moved = movedPaths(home, h.Rules)
	flatpaks := map[string][]byte{manifestFlatpakUser + "carla": []byte("org.signal.Signal\tflathub\n")}
	spec := buildStageSpec(src, []migrateHome{h}, flatpaks, nil, true, "/tmp/x/restic", "laptop")

	hs := "/usr/local/.state/home.bind/carla"
	if spec.Persist != "/usr/local" || spec.ManifestDir != "/usr/local/sengu-backup/manifest" {
		t.Errorf("paths: %+v", spec)
	}
	if spec.Manifest[manifestUsers] != "carla 1000\n" || spec.Manifest[manifestHostname] != "laptop\n" ||
		parseSourceInfo(spec.Manifest[manifestSource]).Family != "omarchy" ||
		spec.Manifest[manifestFlatpakUser+"carla"] == "" {
		t.Errorf("manifest: %q", spec.Manifest)
	}
	for _, x := range []string{manifestRelease, manifestLayout, manifestExtensions} {
		if _, ok := spec.Manifest[x]; ok {
			t.Errorf("a migration manifest has %s", x)
		}
	}
	args := strings.Join(spec.Args, " ")
	for _, w := range []string{"backup --tag sengu --host laptop --exclude-caches", "--exclude /usr/local/.sengu-migrate",
		"--exclude " + hs + "/.cache", "--exclude " + hs + "/.local/share/omarchy",
		"--exclude " + hs + "/.config/hypr", "--exclude " + hs + "/.bashrc"} {
		if !strings.Contains(args, w) {
			t.Errorf("restic args lack %q: %s", w, args)
		}
	}
	if !strings.HasSuffix(args, " /usr/local") {
		t.Errorf("restic does not back up /usr/local: %s", args)
	}
	if len(spec.Homes) != 1 {
		t.Fatal(spec.Homes)
	}
	sh := spec.Homes[0]
	if sh.Dst != hs || sh.MovedDir != hs+"/Moved from Omarchy" || !strings.Contains(sh.Text, "org.signal.Signal") {
		t.Errorf("home: %+v", sh)
	}
	moved := map[string]stageMove{}
	for _, mv := range sh.Moved {
		moved[strings.TrimPrefix(mv.Src, home+"/")] = mv
	}
	if mv := moved[".config/hypr"]; !mv.Dir || mv.Dst != hs+"/Moved from Omarchy/.config/hypr" {
		t.Errorf("hypr: %+v", mv)
	}
	if mv := moved[".bashrc"]; mv.Dir || mv.Dst != hs+"/Moved from Omarchy/.bashrc" {
		t.Errorf(".bashrc: %+v", mv)
	}
	if globEscape("a*b[c]") != `a\*b\[c]` {
		t.Error(globEscape("a*b[c]"))
	}
}

type mountCall struct{ src, target, fstype, data string }

func TestMigrateSetupStageMounts(t *testing.T) {
	root := t.TempDir()
	persist := filepath.Join(root, "usr-local")
	dst := filepath.Join(persist, ".state/home.bind/carla")
	spec := stageSpec{
		Persist: persist, Scratch: filepath.Join(persist, ".sengu-migrate"),
		ManifestDir: filepath.Join(persist, "sengu-backup/manifest"),
		Manifest:    map[string]string{"users": "carla 1000\n"},
		Homes: []stageHome{{User: "carla", UID: os.Getuid(), GID: os.Getgid(), Src: "/home/carla", Dst: dst,
			MovedDir: dst + "/Moved from X", Report: dst + "/Moved from X/README.txt", Text: "report\n",
			Moved: []stageMove{{Src: "/home/carla/.config/hypr", Dst: dst + "/Moved from X/.config/hypr", Dir: true},
				{Src: "/home/carla/.bashrc", Dst: dst + "/Moved from X/.bashrc"}}}},
	}
	var calls []mountCall
	rec := func(fail string) mounter {
		return func(src, target, fstype string, flags uintptr, data string) error {
			calls = append(calls, mountCall{src, target, fstype, data})
			if fstype == fail {
				return errors.New("not supported")
			}
			return nil
		}
	}
	var stderr bytes.Buffer
	if err := setupStage(spec, rec(""), &stderr); err != nil {
		t.Fatal(err)
	}
	if len(calls) != 4 || calls[0].fstype != "tmpfs" || calls[0].target != persist ||
		calls[1].fstype != "overlay" || !strings.HasPrefix(calls[1].data, "lowerdir=/home/carla,upperdir="+spec.Scratch+"/0/upper,") ||
		calls[2].src != "/home/carla/.config/hypr" || calls[3].src != "/home/carla/.bashrc" {
		t.Fatalf("mounts: %+v", calls)
	}
	if b, _ := os.ReadFile(spec.ManifestDir + "/users"); string(b) != "carla 1000\n" {
		t.Errorf("manifest: %q", b)
	}
	if b, _ := os.ReadFile(dst + "/Moved from X/README.txt"); string(b) != "report\n" {
		t.Errorf("report: %q", b)
	}
	if !isDir(dst+"/Moved from X/.config/hypr") || isDir(dst+"/Moved from X/.bashrc") || !exists(dst+"/Moved from X/.bashrc") {
		t.Error("the mount points of the moved paths")
	}

	// No overlay: the home is bound read-only, nothing is moved.
	os.RemoveAll(persist)
	calls = nil
	stderr.Reset()
	if err := setupStage(spec, rec("overlay"), &stderr); err != nil {
		t.Fatal(err)
	}
	if len(calls) != 4 || calls[2].src != "/home/carla" || calls[2].target != dst || calls[3].target != dst {
		t.Errorf("fallback mounts: %+v", calls)
	}
	if exists(dst+"/Moved from X") || !strings.Contains(stderr.String(), "no overlay") {
		t.Errorf("fallback: moved folder made, or no warning: %s", stderr.String())
	}
}

func TestMigrateRefusals(t *testing.T) {
	root, _ := migrateSetup(t, archRelease)
	migrateIsRoot = func() bool { return false }
	if code, _, errOut := runCLI("", "migrate", "--dry-run"); code != exitError || !strings.Contains(errOut, "sudo") {
		t.Errorf("not root: %d %s", code, errOut)
	}
	migrateIsRoot = func() bool { return true }
	write(t, filepath.Join(root, "sengu-release"), "FLAVOR=sway\n")
	migrateSenguRelease = filepath.Join(root, "sengu-release")
	if code, _, errOut := runCLI("", "migrate", "--dry-run"); code != exitError || !strings.Contains(errOut, "Sengu system already") {
		t.Errorf("on Sengu: %d %s", code, errOut)
	}
	if code, _, _ := runCLI("", "migrate", "--exclude", "../etc"); code != exitUsage {
		t.Error("--exclude out of the home")
	}
}

func TestMigrateDryRunShowsThePlan(t *testing.T) {
	backupSetup(t)
	migrateSetup(t, archRelease)
	code, out, errOut := runCLI("", "migrate", "--dry-run", "--exclude", "~/Documents")
	if code != exitOK {
		t.Fatalf("%d %s", code, errOut)
	}
	for _, w := range []string{"This is Omarchy.", "carla (", "~/Moved from Omarchy", "~/.config/hypr", "Documents", ".local/share/omarchy"} {
		if !strings.Contains(out, w) {
			t.Errorf("plan lacks %q:\n%s", w, out)
		}
	}
	if strings.Contains(out, "B  ~/Documents") {
		t.Errorf("an --exclude path is still carried:\n%s", out)
	}
}

// copyMounter stands in for the kernel in the end-to-end test: an overlay
// or a bind copies the source, a tmpfs empties its folder. The copies are
// what restic reads, so the source is never written.
func copyMounter(src, target, fstype string, flags uintptr, data string) error {
	switch {
	case fstype == "tmpfs":
		os.RemoveAll(target)
		return os.MkdirAll(target, 0o755)
	case fstype == "overlay":
		lower := strings.TrimPrefix(strings.Split(data, ",")[0], "lowerdir=")
		return exec.Command("cp", "-a", lower+"/.", target).Run()
	case src == "":
		return nil // a remount
	}
	if isDir(src) {
		return exec.Command("cp", "-a", src+"/.", target).Run()
	}
	return exec.Command("cp", "-a", src, target).Run()
}

// TestMigrateAndRestoreWithRestic runs the real restic: an Omarchy home goes
// into an archive, and a fresh Sengu restores it into its one user.
func TestMigrateAndRestoreWithRestic(t *testing.T) {
	needRealRestic(t)
	p := backupSetup(t)
	_, home := migrateSetup(t, archRelease)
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
	before := treeSnapshot(t, home)

	target := t.TempDir()
	code, out, errOut := runCLI("pw-123\n", "migrate", "--to", target, "--password-stdin", "--yes")
	if code != exitOK {
		t.Fatalf("migrate: %d %s %s", code, out, errOut)
	}
	if after := treeSnapshot(t, home); after != before {
		t.Errorf("the old home changed:\nbefore %s\nafter  %s", before, after)
	}
	repo := filepath.Join(target, migrateHostname()+"-sengu")
	if !exists(filepath.Join(repo, "config")) {
		t.Fatalf("no repository in %s: %s", repo, out)
	}

	// A fresh Sengu whose installer made anna, and joined the cafe's Wi-Fi.
	os.RemoveAll(p.Persist)
	os.MkdirAll(restoreNMDir, 0o700)
	write(t, filepath.Join(restoreNMDir, "Cafe.nmconnection"), "[connection]\nid=Cafe\ntype=wifi\n\n[wifi]\nssid=Cafe\n")
	os.MkdirAll(p.homeState()+"/anna", 0o755)
	write(t, p.homeState()+"/anna/.bashrc", "sengu's bashrc\n")
	code, out, errOut = runCLI("pw-123\ny\ny\n", "restore", "--from", repo)
	if code != exitOK {
		t.Fatalf("restore: %d %s %s", code, out, errOut)
	}
	for _, w := range []string{"made on Omarchy with sengu migrate", "Put the files of carla into the home of anna?",
		"the files of carla, into the home of anna", "~/Moved from Omarchy", "4 saved Wi-Fi networks",
		"The Wi-Fi network Cafe is already set up here", "Restored."} {
		if !strings.Contains(out, w) {
			t.Errorf("restore output lacks %q:\n%s", w, out)
		}
	}
	ah := p.homeState() + "/anna"
	for path, want := range map[string]string{
		"Documents/thesis.txt":  "chapter one\n",
		".config/nvim/init.lua": "vim.o.number = true\n",
		".var/app/org.mozilla.firefox/.mozilla/firefox/profile/places.sqlite": "bookmarks",
		".var/app/org.mozilla.Thunderbird/.thunderbird/profile/prefs.js":      "mail",
		"snap/thunderbird/common/.thunderbird/x":                              "older snap profile",
		".config/google-chrome/Default/Bookmarks":                             "chrome",
		".bashrc":                    "sengu's bashrc\n",
		"Moved from Omarchy/.bashrc": "source ~/.local/share/omarchy/default/bash/rc\n",
		"Moved from Omarchy/.config/hypr/hyprland.conf": "bind = SUPER, Return, exec, alacritty\n",
	} {
		if b, err := os.ReadFile(filepath.Join(ah, path)); err != nil || string(b) != want {
			t.Errorf("%s: %q %v, want %q", path, b, err, want)
		}
	}
	for _, gone := range []string{".mozilla", ".thunderbird", ".cache", ".config/hypr", ".config/autostart", ".local/share/omarchy", ".local/share/applications"} {
		if exists(filepath.Join(ah, gone)) {
			t.Errorf("~/%s came back", gone)
		}
	}
	for _, f := range []string{"migrated-01-Home.nmconnection", "migrated-03-_.nmconnection", "migrated-04-Library.nmconnection"} {
		info, err := os.Stat(filepath.Join(restoreNMDir, f))
		if err != nil || info.Mode().Perm() != 0o600 {
			t.Errorf("%s: %v %v", f, info, err)
		}
	}
	if b, _ := os.ReadFile(filepath.Join(restoreNMDir, "migrated-01-Home.nmconnection")); !strings.Contains(string(b), "psk=secret-home") {
		t.Errorf("Home: %s", b)
	}
	if exists(filepath.Join(restoreNMDir, "migrated-02-Cafe.nmconnection")) {
		t.Error("Cafe was written twice")
	}
	if strings.Join(nmcliCalls, ";") != "connection reload" {
		t.Errorf("nmcli: %q", nmcliCalls)
	}
	report, _ := os.ReadFile(filepath.Join(ah, "Moved from Omarchy/README.txt"))
	for _, w := range []string{"flatpak install flathub org.mozilla.firefox", "Frobnicator", "https://chat.example.com",
		"org.mozilla.Thunderbird", "(was ~/.thunderbird)"} {
		if !strings.Contains(string(report), w) {
			t.Errorf("README.txt lacks %q:\n%s", w, report)
		}
	}

	// Welcome's RestoreMigration: into the machine's one user, with no
	// question, whatever the name.
	os.RemoveAll(ah)
	os.MkdirAll(ah, 0o755)
	os.RemoveAll(restoreNMDir)
	usersFixture(t)
	writeLines(t, passwdFile, []string{"root:x:0:0:root:/root:/bin/bash", "anna:x:1000:1000:Anna:/home/anna:/bin/bash"})
	if ok, why := machineIsNew(p); !ok {
		t.Fatalf("before the daemon's restore the machine is not new: %s", why)
	}
	var lines []string
	msg, err := daemonRestoreMigration(context.Background(), func(l string) { lines = append(lines, l) },
		restoreRequest{Source: repo, Password: "pw-123"})
	if err != nil || msg != "Moved your files from Omarchy." {
		t.Fatalf("daemonRestoreMigration: %q %v\n%s", msg, err, strings.Join(lines, "\n"))
	}
	if b, _ := os.ReadFile(filepath.Join(ah, "Documents/thesis.txt")); string(b) != "chapter one\n" {
		t.Errorf("the daemon's restore: thesis.txt %q", b)
	}
	if !exists(filepath.Join(restoreNMDir, "migrated-01-Home.nmconnection")) {
		t.Error("the daemon's restore: no Wi-Fi")
	}
	if ok, _ := machineIsNew(p); ok {
		t.Error("the machine is still new after a move: a whole restore would replace the files")
	}

	// The daemon's Restore is a whole restore: it refuses the archive.
	if err := saveBackupConfig(p, backupConfig{Target: repo}); err != nil {
		t.Fatal(err)
	}
	if err := writeSecret(p.password(), "pw-123"); err != nil {
		t.Fatal(err)
	}
	r := restorer{p: p, snap: "latest", users: userMap{}, stdout: io.Discard, stderr: io.Discard}
	if err := r.run("", true); err == nil || !strings.Contains(err.Error(), "sengu migrate") {
		t.Errorf("a whole restore of a migration archive: %v", err)
	}
	// And --only extensions has nothing to restore.
	if code, _, errOut := runCLI("pw-123\n", "restore", "--from", repo, "--only", "extensions", "--yes"); code != exitError || !strings.Contains(errOut, "no system extensions") {
		t.Errorf("--only extensions: %d %s", code, errOut)
	}
}

func readStageSpecForTest(path string, spec *stageSpec) error {
	b, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	return json.Unmarshal(b, spec)
}

// treeSnapshot lists every path of a tree with its size and mode.
func treeSnapshot(t *testing.T, root string) string {
	t.Helper()
	out, err := exec.Command("sh", "-c", "cd '"+root+"' && find . -printf '%p %s %m\\n' | sort && find . -type f -exec md5sum {} + | sort").Output()
	if err != nil {
		t.Fatal(err)
	}
	return string(out)
}

func TestMigrateReadsTheWifiNetworks(t *testing.T) {
	migrateSetup(t, archRelease)
	nets, skipped := oldWifi()
	var ssids []string
	for _, w := range nets {
		ssids = append(ssids, w.SSID)
	}
	if got := strings.Join(ssids, ","); got != "Home,Cafe,é,Library" {
		t.Errorf("networks: %s", got)
	}
	if got := strings.Join(skipped, "\n"); !strings.Contains(got, "Work: it needs certificate files") ||
		!strings.Contains(got, "Campus: it is enterprise Wi-Fi") || len(skipped) != 2 {
		t.Errorf("skipped: %q", skipped)
	}
	home := nets[0].Keyfile
	for _, gone := range []string{"interface-name", "permissions", "mac-address", "seen-bssids"} {
		if strings.Contains(home, gone) {
			t.Errorf("Home keeps %s:\n%s", gone, home)
		}
	}
	if !strings.Contains(home, "psk=secret-home") || !strings.Contains(home, "[wifi-security]") {
		t.Errorf("Home lost its password (NetworkManager's comes first):\n%s", home)
	}
	lib := nets[3].Keyfile
	for _, w := range []string{"type=wifi", "ssid=Library", "hidden=true", "key-mgmt=wpa-psk", "psk=books 4 all", "method=auto"} {
		if !strings.Contains(lib, w) {
			t.Errorf("the iwd network lacks %q:\n%s", w, lib)
		}
	}
	open := nets[2].Keyfile
	if !strings.Contains(open, "ssid=195;169;") || strings.Contains(open, "wifi-security") {
		t.Errorf("the open iwd network:\n%s", open)
	}
	// What a keyfile reads back as is what was written.
	for _, w := range nets {
		if back, reason, ok := nmWifi(w.Keyfile); !ok || reason != "" || back.SSID != w.SSID {
			t.Errorf("%s reads back as %q %q %v", w.SSID, back.SSID, reason, ok)
		}
	}
	if got := wifiFileName(2, "é"); got != "03-_.nmconnection" {
		t.Errorf("file name: %s", got)
	}
}
