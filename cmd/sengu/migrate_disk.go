package main

// `sengu migrate --from-disk`: on Sengu's live desktop, before the
// installer erases the internal disk, the old system is read from that
// disk. The tool finds it (a file system with /etc/os-release and
// /etc/passwd that is not Sengu), mounts it read-only with its /home from
// the old fstab, and then runs as it does on the old system (useOldRoot).
// An encrypted partition is unlocked read-only through udisks2, with the
// passphrase the user types. Nothing on the old disk is written: every
// mount is read-only and skips the journal replay (noload, norecovery,
// rescue=nologreplay).

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"syscall"

	"github.com/godbus/dbus/v5"
	"golang.org/x/sys/unix"
)

// Variables for the tests.
var (
	// migrateBlkid lists the block devices, or probes the ones named:
	// blkid's export format, probed (no cache) so it works without udev.
	migrateBlkid = func(devs ...string) ([]byte, error) {
		return sysCommand("blkid", append([]string{"-o", "export", "-c", "/dev/null"}, devs...)...).Output()
	}
	migrateMountDir = "/run/sengu/migrate"
	migrateMount    = mounter(unix.Mount)
	migrateUnmount  = func(dir string) error {
		if err := unix.Unmount(dir, 0); err != nil {
			return unix.Unmount(dir, unix.MNT_DETACH)
		}
		return nil
	}
	// migrateUnlock opens an encrypted partition read-only: the cleartext
	// device, and how to lock it again.
	migrateUnlock = udisksUnlock
	// migrateMountedDevs are the devices mounted now (the live medium,
	// say), which are not the old system.
	migrateMountedDevs = mountedDevs
)

// blockDev is one block device as blkid reports it.
type blockDev struct {
	Dev, Type, UUID, Label, PartUUID, PartLabel string
}

func parseBlkid(b []byte) []blockDev {
	var out []blockDev
	var d blockDev
	flush := func() {
		if d.Dev != "" {
			out = append(out, d)
		}
		d = blockDev{}
	}
	for _, line := range strings.Split(string(b), "\n") {
		k, v, ok := strings.Cut(strings.TrimSpace(line), "=")
		if !ok {
			flush()
			continue
		}
		switch k {
		case "DEVNAME":
			if d.Dev != "" {
				flush()
			}
			d.Dev = v
		case "TYPE":
			d.Type = v
		case "UUID":
			d.UUID = v
		case "LABEL":
			d.Label = v
		case "PARTUUID":
			d.PartUUID = v
		case "PARTLABEL":
			d.PartLabel = v
		}
	}
	flush()
	return out
}

// rootFS are the file systems an old Linux system's / can be on.
var rootFS = map[string]bool{"ext4": true, "ext3": true, "ext2": true, "btrfs": true, "xfs": true, "f2fs": true}

// roOptions are the mount options that keep a file system from writing:
// ro alone still replays the journal of one that was not shut down
// cleanly.
func roOptions(fstype string) string {
	switch fstype {
	case "ext4", "ext3":
		return "noload"
	case "xfs":
		return "norecovery"
	case "btrfs":
		return "rescue=nologreplay"
	}
	return ""
}

func joinOpts(a ...string) string {
	var out []string
	for _, s := range a {
		if s != "" {
			out = append(out, s)
		}
	}
	return strings.Join(out, ",")
}

// mountRO mounts dev read-only on dir with the extra options.
func mountRO(dev, fstype, dir, extra string) error {
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	return migrateMount(dev, dir, fstype, unix.MS_RDONLY|unix.MS_NOSUID|unix.MS_NODEV|unix.MS_NOEXEC, joinOpts(roOptions(fstype), extra))
}

// isOldRoot: dir is a Linux system's / that sengu migrate can read, and
// not Sengu (or Kairos) itself.
func isOldRoot(dir string) bool {
	return (exists(filepath.Join(dir, "etc/os-release")) || exists(filepath.Join(dir, "usr/lib/os-release"))) &&
		exists(filepath.Join(dir, "etc/passwd")) && !exists(filepath.Join(dir, "etc/sengu/release")) &&
		!exists(filepath.Join(dir, "etc/kairos-release"))
}

// btrfsRoots are the subvolumes where distributions put /, when the
// default subvolume is not it: Ubuntu's and Arch's (archinstall, Omarchy)
// @, Fedora's root.
var btrfsRoots = []string{"@", "root", "@root", "@rootfs"}

// fstabEntry is one line of the old /etc/fstab.
type fstabEntry struct {
	Spec, Dir, Type, Opts string
}

func parseFstab(b []byte) []fstabEntry {
	var out []fstabEntry
	for _, line := range strings.Split(string(b), "\n") {
		f := strings.Fields(line)
		if len(f) < 3 || strings.HasPrefix(f[0], "#") {
			continue
		}
		e := fstabEntry{Spec: f[0], Dir: unoctal(f[1]), Type: f[2]}
		if len(f) > 3 {
			e.Opts = f[3]
		}
		out = append(out, e)
	}
	return out
}

// unoctal undoes fstab's \040 escapes.
func unoctal(s string) string {
	if !strings.Contains(s, `\`) {
		return s
	}
	var b strings.Builder
	for i := 0; i < len(s); i++ {
		if s[i] == '\\' && i+3 < len(s) {
			if n, err := strconv.ParseUint(s[i+1:i+4], 8, 8); err == nil {
				b.WriteByte(byte(n))
				i += 3
				continue
			}
		}
		b.WriteByte(s[i])
	}
	return b.String()
}

// subvolOpt is the subvol= or subvolid= of fstab options, which say which
// btrfs subvolume is mounted there.
func subvolOpt(opts string) string {
	var out []string
	for _, o := range strings.Split(opts, ",") {
		if strings.HasPrefix(o, "subvol=") || strings.HasPrefix(o, "subvolid=") {
			out = append(out, o)
		}
	}
	return strings.Join(out, ",")
}

// resolveSpec is the device of an fstab spec: UUID=, LABEL=, PARTUUID=,
// PARTLABEL= or a /dev path, among devs.
func resolveSpec(spec string, devs []blockDev) (blockDev, bool) {
	k, v, ok := strings.Cut(spec, "=")
	for _, d := range devs {
		switch {
		case !ok && (d.Dev == spec || filepath.Base(d.Dev) == filepath.Base(spec) && strings.HasPrefix(spec, "/dev/")):
			return d, true
		case ok && k == "UUID" && d.UUID == strings.Trim(v, `"`):
			return d, true
		case ok && k == "LABEL" && d.Label == strings.Trim(v, `"`):
			return d, true
		case ok && k == "PARTUUID" && d.PartUUID == strings.Trim(v, `"`):
			return d, true
		case ok && k == "PARTLABEL" && d.PartLabel == strings.Trim(v, `"`):
			return d, true
		}
	}
	return blockDev{}, false
}

// oldSystem is a Linux system found on a disk, mounted read-only at Root.
type oldSystem struct {
	Dev, Name, Root string
	mounts          []string // to unmount, the last first
	locks           []func() // to lock again, after the unmounts
}

// release unmounts what found the system and locks what it unlocked.
func (s *oldSystem) release() {
	for i := len(s.mounts) - 1; i >= 0; i-- {
		_ = migrateUnmount(s.mounts[i])
		_ = os.Remove(s.mounts[i])
	}
	s.mounts = nil
	for _, l := range s.locks {
		l()
	}
	s.locks = nil
}

// diskFinder looks for old systems on this computer's disks.
type diskFinder struct {
	in     *bufio.Reader
	out    io.Writer
	ask    bool   // ask the passphrases of encrypted partitions
	only   string // --disk: the one partition tried as / (the others can still hold /home)
	devs   []blockDev
	n      int
	locks  []func()
	failed []string // what was not read, and why
}

// probe lists the block devices, then unlocks the encrypted ones whose
// passphrase the user types and adds what is inside.
func (f *diskFinder) probe() error {
	b, err := migrateBlkid()
	if err != nil && len(b) == 0 {
		return fmt.Errorf("blkid: %w", err)
	}
	f.devs = parseBlkid(b)
	mounted := migrateMountedDevs()
	var out []blockDev
	for _, d := range f.devs {
		if mounted[d.Dev] {
			continue
		}
		out = append(out, d)
	}
	f.devs = out
	for _, d := range append([]blockDev(nil), f.devs...) {
		if d.Type != "crypto_LUKS" {
			continue
		}
		if !f.ask {
			f.failed = append(f.failed, d.Dev+" is encrypted; run without --yes to type its passphrase")
			continue
		}
		for {
			fmt.Fprintf(f.out, "%s (%s) is encrypted. Type its passphrase to look for your old system on it, or press Enter to skip it: ", d.Dev, humanBytes(devSize(d.Dev)))
			pass, err := readSecretLine(f.in)
			if err != nil || pass == "" {
				f.failed = append(f.failed, d.Dev+" is encrypted and was skipped")
				break
			}
			clear, lock, err := migrateUnlock(d.Dev, pass)
			if err != nil {
				fmt.Fprintf(f.out, "It did not open: %v\n", err)
				continue
			}
			f.locks = append(f.locks, lock)
			cb, _ := migrateBlkid(clear)
			inside := parseBlkid(cb)
			if len(inside) == 0 {
				inside = []blockDev{{Dev: clear}}
			}
			f.devs = append(f.devs, inside...)
			break
		}
	}
	return nil
}

// devSize is the size of a block device in bytes, from sysfs.
func devSize(dev string) int64 {
	b, err := os.ReadFile(filepath.Join("/sys/class/block", filepath.Base(dev), "size"))
	if err != nil {
		return 0
	}
	n, _ := strconv.ParseInt(strings.TrimSpace(string(b)), 10, 64)
	return n * 512
}

// systems mounts each candidate and keeps those that are an old Linux
// system, with their /home mounted.
func (f *diskFinder) systems() []*oldSystem {
	var out []*oldSystem
	for _, d := range f.devs {
		switch {
		case d.Type == "LVM2_member":
			f.failed = append(f.failed, d.Dev+" is an LVM volume, which sengu migrate cannot read; run it on the old system instead")
			continue
		case !rootFS[d.Type] || strings.HasPrefix(strings.ToUpper(d.Label), "COS_"):
			continue
		case f.only != "" && d.Dev != f.only:
			continue
		}
		s, err := f.mountSystem(d)
		if err != nil {
			f.failed = append(f.failed, fmt.Sprintf("%s: %v", d.Dev, err))
			continue
		}
		if s != nil {
			out = append(out, s)
		}
	}
	return out
}

// mountSystem mounts d and, when it is an old system's /, its /home. nil
// with no error: not a system.
func (f *diskFinder) mountSystem(d blockDev) (*oldSystem, error) {
	f.n++
	s := &oldSystem{Dev: d.Dev, Root: filepath.Join(migrateMountDir, fmt.Sprint(f.n))}
	if err := mountRO(d.Dev, d.Type, s.Root, ""); err != nil {
		return nil, nil // not mountable: not a system we can read
	}
	s.mounts = append(s.mounts, s.Root)
	if !isOldRoot(s.Root) && d.Type == "btrfs" {
		// Not the default subvolume: try where distributions put /.
		found := false
		for _, sv := range btrfsRoots {
			if !isDir(filepath.Join(s.Root, sv)) || !isOldRoot(filepath.Join(s.Root, sv)) {
				continue
			}
			s.release()
			s.mounts = nil
			if err := mountRO(d.Dev, d.Type, s.Root, "subvol="+sv); err != nil {
				return nil, err
			}
			s.mounts = append(s.mounts, s.Root)
			found = true
			break
		}
		if !found {
			s.release()
			return nil, nil
		}
	}
	if !isOldRoot(s.Root) {
		s.release()
		return nil, nil
	}
	osr := readOSRelease(filepath.Join(s.Root, "etc/os-release"))
	if len(osr) == 0 {
		osr = readOSRelease(filepath.Join(s.Root, "usr/lib/os-release"))
	}
	s.Name = osr["PRETTY_NAME"]
	if s.Name == "" {
		s.Name = osr["NAME"]
	}
	if s.Name == "" {
		s.Name = "Linux"
	}
	// /home, when the old system mounted it from elsewhere: another
	// partition, or a btrfs subvolume of the same one.
	fstab, _ := os.ReadFile(filepath.Join(s.Root, "etc/fstab"))
	for _, e := range parseFstab(fstab) {
		if filepath.Clean(e.Dir) != "/home" {
			continue
		}
		hd, ok := resolveSpec(e.Spec, f.devs)
		if !ok {
			s.release()
			return nil, fmt.Errorf("%s has its /home on %s, which is not here or is encrypted and was skipped", s.Name, e.Spec)
		}
		fstype := hd.Type
		if fstype == "" {
			fstype = e.Type
		}
		dir := filepath.Join(s.Root, "home")
		if err := mountRO(hd.Dev, fstype, dir, subvolOpt(e.Opts)); err != nil {
			s.release()
			return nil, fmt.Errorf("%s: mounting its /home (%s): %w", s.Name, e.Spec, err)
		}
		s.mounts = append(s.mounts, dir)
		break
	}
	return s, nil
}

// findOldSystem finds the old system on this computer's disks: the one
// there is, or the one dev names, or the one the user picks.
func findOldSystem(dev string, ask bool, in *bufio.Reader, out io.Writer) (*oldSystem, func(), error) {
	f := &diskFinder{in: in, out: out, ask: ask, only: dev}
	lockAll := func() {
		for _, l := range f.locks {
			l()
		}
	}
	if err := f.probe(); err != nil {
		lockAll()
		return nil, nil, err
	}
	found := f.systems()
	releaseAll := func(keep *oldSystem) {
		for _, s := range found {
			if s != keep {
				s.release()
			}
		}
	}
	for _, msg := range f.failed {
		fmt.Fprintln(out, "  Not read:", msg)
	}
	switch len(found) {
	case 0:
		lockAll()
		if dev != "" {
			return nil, nil, fmt.Errorf("there is no Linux system on %s that sengu migrate can read", dev)
		}
		return nil, nil, errors.New("found no Linux system on this computer's disks. If it is on an LVM volume or a disk that is not plugged in, run sengu migrate on the old system instead")
	case 1:
		fmt.Fprintf(out, "Found %s on %s.\n\n", found[0].Name, found[0].Dev)
		s := found[0]
		return s, func() { s.release(); lockAll() }, nil
	}
	if !ask {
		releaseAll(nil)
		lockAll()
		var names []string
		for _, s := range found {
			names = append(names, s.Name+" on "+s.Dev)
		}
		return nil, nil, fmt.Errorf("found several Linux systems (%s); choose one with --disk DEVICE", strings.Join(names, ", "))
	}
	sort.Slice(found, func(i, j int) bool { return found[i].Dev < found[j].Dev })
	fmt.Fprintln(out, "Found these Linux systems:")
	for i, s := range found {
		fmt.Fprintf(out, "  %d. %s on %s\n", i+1, s.Name, s.Dev)
	}
	for {
		fmt.Fprint(out, "Which one do you move to Sengu? ")
		line, err := in.ReadString('\n')
		if n, perr := strconv.Atoi(strings.TrimSpace(line)); perr == nil && n >= 1 && n <= len(found) {
			s := found[n-1]
			releaseAll(s)
			return s, func() { s.release(); lockAll() }, nil
		}
		if err != nil {
			releaseAll(nil)
			lockAll()
			return nil, nil, errors.New("no system chosen")
		}
	}
}

// mountedDevs are the devices in this mount namespace's mounts, by path,
// and the paths of every other name of the same device numbers.
func mountedDevs() map[string]bool {
	out := map[string]bool{}
	b, err := os.ReadFile("/proc/self/mountinfo")
	if err != nil {
		return out
	}
	nums := map[uint64]bool{}
	for _, line := range strings.Split(string(b), "\n") {
		f := strings.Fields(line)
		if len(f) < 3 {
			continue
		}
		maj, min, ok := strings.Cut(f[2], ":")
		if !ok {
			continue
		}
		a, _ := strconv.ParseUint(maj, 10, 32)
		c, _ := strconv.ParseUint(min, 10, 32)
		nums[unix.Mkdev(uint32(a), uint32(c))] = true
		if i := indexOf(f, "-"); i > 0 && i+2 < len(f) && strings.HasPrefix(f[i+2], "/dev/") {
			out[f[i+2]] = true
		}
	}
	devs, _ := filepath.Glob("/dev/*")
	more, _ := filepath.Glob("/dev/mapper/*")
	for _, d := range append(devs, more...) {
		var st syscall.Stat_t
		if syscall.Stat(d, &st) == nil && st.Mode&syscall.S_IFMT == syscall.S_IFBLK && nums[st.Rdev] {
			out[d] = true
		}
	}
	return out
}

func indexOf(l []string, s string) int {
	for i, x := range l {
		if x == s {
			return i
		}
	}
	return -1
}

const udisksBus = "org.freedesktop.UDisks2"

// udisksUnlock opens an encrypted partition read-only through udisks2
// (Sengu has no cryptsetup binary; udisks2's crypto plugin has
// libcryptsetup). The caller is root, which polkit lets through.
func udisksUnlock(dev, pass string) (string, func(), error) {
	conn, err := dbus.ConnectSystemBus()
	if err != nil {
		return "", nil, err
	}
	mgr := conn.Object(udisksBus, dbus.ObjectPath("/org/freedesktop/UDisks2/Manager"))
	var objs []dbus.ObjectPath
	if err := mgr.Call("org.freedesktop.UDisks2.Manager.ResolveDevice", 0,
		map[string]dbus.Variant{"path": dbus.MakeVariant(dev)}, map[string]dbus.Variant{}).Store(&objs); err != nil || len(objs) == 0 {
		conn.Close()
		if err == nil {
			err = errors.New("udisks2 does not know it")
		}
		return "", nil, err
	}
	enc := conn.Object(udisksBus, objs[0])
	var clearPath dbus.ObjectPath
	if err := enc.Call("org.freedesktop.UDisks2.Encrypted.Unlock", 0, pass,
		map[string]dbus.Variant{"read-only": dbus.MakeVariant(true)}).Store(&clearPath); err != nil {
		conn.Close()
		return "", nil, err
	}
	v, err := conn.Object(udisksBus, clearPath).GetProperty("org.freedesktop.UDisks2.Block.Device")
	if err != nil {
		_ = enc.Call("org.freedesktop.UDisks2.Encrypted.Lock", 0, map[string]dbus.Variant{}).Err
		conn.Close()
		return "", nil, err
	}
	b, _ := v.Value().([]byte)
	lock := func() {
		_ = enc.Call("org.freedesktop.UDisks2.Encrypted.Lock", 0, map[string]dbus.Variant{}).Err
		conn.Close()
	}
	return strings.TrimRight(string(b), "\x00"), lock, nil
}

// flatpakListsAt is flatpakLists for an old system mounted at root: the
// Flatpaks of its installation and of each user's, read with this
// system's flatpak pointed at their folders. Without flatpak, or when it
// cannot read them, the apps' folder names, from Flathub.
func flatpakListsAt(root string, users []oldUser) map[string][]byte {
	out := map[string][]byte{}
	list := func(env []string, args ...string) []byte {
		if !flatpakPresent() {
			return nil
		}
		cmd := sysCommand("flatpak", args...)
		cmd.Env = append(os.Environ(), env...)
		b, err := cmd.Output()
		if err != nil {
			return nil
		}
		return b
	}
	fromDirs := func(dir string) []byte {
		entries, _ := os.ReadDir(filepath.Join(dir, "app"))
		var b strings.Builder
		for _, e := range entries {
			if e.IsDir() && strings.Count(e.Name(), ".") >= 2 {
				fmt.Fprintf(&b, "%s\tflathub\n", e.Name())
			}
		}
		return []byte(b.String())
	}
	sysDir := filepath.Join(root, "var/lib/flatpak")
	if isDir(sysDir) {
		b := list([]string{"FLATPAK_SYSTEM_DIR=" + sysDir}, "list", "--system", "--app", "--columns=application,origin")
		if len(strings.TrimSpace(string(b))) == 0 {
			b = fromDirs(sysDir)
		}
		if len(strings.TrimSpace(string(b))) > 0 {
			out[manifestFlatpakSys] = b
		}
	}
	for _, u := range users {
		dir := filepath.Join(u.Home, ".local/share/flatpak")
		if !isDir(dir) {
			continue
		}
		b := list([]string{"FLATPAK_USER_DIR=" + dir}, "list", "--user", "--app", "--columns=application,origin")
		if len(strings.TrimSpace(string(b))) == 0 {
			b = fromDirs(dir)
		}
		if len(strings.TrimSpace(string(b))) > 0 {
			out[manifestFlatpakUser+u.Name] = b
		}
	}
	return out
}
