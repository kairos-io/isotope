package main

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"syscall"

	"golang.org/x/sys/unix"
)

// `sengu migrate` runs on another Linux (Ubuntu, Fedora, openSUSE, Arch,
// Omarchy) and writes an archive in the format of a Sengu backup, with the
// homes and the Flatpak lists only, which `sengu restore --from` reads on
// the new Sengu system. See
// docs/superpowers/specs/2026-12-04-migrate-from-other-linux-design.md.

const migrateUsage = `Usage: sudo ./sengu migrate [flags]

Run this on your old Linux system (Ubuntu, Fedora, openSUSE, Arch Linux,
Omarchy, or another) to move to Sengu. It writes your files, the list of
your Flatpak apps and your saved Wi-Fi networks to an encrypted archive on a USB disk or a server. Then
install Sengu, make your user in the installer, and run
"sengu restore --from ARCHIVE" on Sengu.

Nothing on this system changes. The settings of your old desktop go into
a folder "Moved from <system>" in each home, so Sengu starts with a clean
desktop. Each such folder has a README.txt that lists your old apps and
where to get them on Sengu.

Flags:
  --to TARGET          where the archive goes: a folder on a USB disk (the
                       archive is a new folder in it), a file name ending
                       in .sengu on a USB disk, or a restic URL (sftp:...,
                       rest:..., s3:...). Without it, sengu migrate asks
  --users LIST         only these users (default: every user with a home
                       in /home)
  --exclude PATH       also leave out this path of each home, such as
                       ~/Games; may be given more than once
  --source NAME        the old system: ubuntu, fedora, opensuse, arch,
                       omarchy or generic (default: found by itself)
  --no-wifi            do not carry the saved Wi-Fi networks and their
                       passwords
  --from-disk          on Sengu's live desktop: read the old system from
                       this computer's disk instead of the running system,
                       mounted read-only (asks the passphrase of an
                       encrypted partition)
  --disk DEVICE        with --from-disk: the partition of the old system's
                       /, when there are several
  --root DIR           read the old system mounted at DIR
  --dry-run            show what would be carried, and stop
  --yes                do not ask for confirmation
  --password-stdin     read the archive's password from stdin instead of
                       making one
  --same-disk-i-know   allow a target on this system's own disk (only for
                       a second disk that the Sengu installer will not
                       erase)
`

// The old system's files. Variables for the tests.
var (
	migrateOSRelease    = "/etc/os-release"
	migratePasswd       = "/etc/passwd"
	migrateLoginDefs    = "/etc/login.defs"
	migrateHomeRoot     = "/home"
	migrateSenguRelease = "/etc/sengu/release"
	migrateSysBlock     = "/sys/dev/block"
	migrateMediaRoots   = []string{"/run/media", "/media"}
	// migrateStagePersist is where the archive's paths start: Sengu's
	// persistent partition.
	migrateStagePersist = "/usr/local"
	migrateIsRoot       = func() bool { return os.Geteuid() == 0 }
)

// The system paths whose disks the Sengu installer erases.
var migrateSystemPaths = []string{"/", "/home", "/boot", "/boot/efi", "/efi"}

func cmdMigrate(args []string, stdin io.Reader, stdout, stderr io.Writer) int {
	if len(args) > 0 && (args[0] == "help" || args[0] == "-h" || args[0] == "--help") {
		fmt.Fprint(stdout, migrateUsage)
		return exitOK
	}
	if len(args) == 2 && args[0] == "__stage" {
		return stageMain(args[1], stderr)
	}
	fs := newFlags("migrate", stderr)
	fs.Usage = func() { fmt.Fprint(stderr, migrateUsage) }
	to := fs.String("to", "", "")
	only := fs.String("users", "", "")
	source := fs.String("source", "", "")
	dry := fs.Bool("dry-run", false, "")
	yes := fs.Bool("yes", false, "")
	passStdin := fs.Bool("password-stdin", false, "")
	sameDisk := fs.Bool("same-disk-i-know", false, "")
	noWifi := fs.Bool("no-wifi", false, "")
	fromDisk := fs.Bool("from-disk", false, "")
	disk := fs.String("disk", "", "")
	root := fs.String("root", "", "")
	var excludes stringList
	fs.Var(&excludes, "exclude", "")
	rest, err := parseInterspersed(fs, args)
	if err != nil || len(rest) != 0 {
		return exitUsage
	}
	m := migration{
		to: *to, source: *source, dry: *dry, yes: *yes, passStdin: *passStdin, sameDisk: *sameDisk, noWifi: *noWifi,
		in: bufio.NewReader(stdin), stdout: stdout, stderr: stderr,
	}
	if *only != "" {
		m.only = strings.Split(*only, ",")
	}
	for _, x := range excludes {
		x = strings.TrimPrefix(strings.TrimPrefix(x, "~"), "/")
		if x == "" || strings.HasPrefix(x, "..") {
			fmt.Fprintf(stderr, "sengu migrate: --exclude %q is not a path in the home\n", x)
			return exitUsage
		}
		m.excludes = append(m.excludes, filepath.Clean(x))
	}
	switch {
	case *root != "" && (*fromDisk || *disk != ""):
		fmt.Fprintln(stderr, "sengu migrate: --root and --from-disk do not go together")
		return exitUsage
	case *root != "":
		if !isOldRoot(*root) {
			fmt.Fprintf(stderr, "sengu migrate: %s is not a Linux system's / (no etc/os-release and etc/passwd, or it is Sengu)\n", *root)
			return exitError
		}
		useOldRoot(filepath.Clean(*root))
	case *fromDisk || *disk != "":
		if !migrateIsRoot() {
			fmt.Fprintln(stderr, "sengu migrate: run it as root, with sudo: it mounts the old system's disk")
			return exitError
		}
		fmt.Fprintln(stdout, "Looking for your old system on this computer's disks...")
		s, release, err := findOldSystem(*disk, !*yes && !*passStdin, m.in, stdout)
		if err != nil {
			fmt.Fprintln(stderr, "sengu migrate:", err)
			return exitError
		}
		// Unmounted and locked again at the end, and on Ctrl-C: the
		// installer cannot partition a disk that is in use.
		m.release = release
		defer release()
		useOldRoot(s.Root)
	}
	if err := m.run(); err != nil {
		if errors.Is(err, errPartial) {
			fmt.Fprintf(stderr, "sengu migrate: the archive is written, but %v (restic named them above).\n", err)
			return exitOK
		}
		fmt.Fprintln(stderr, "sengu migrate:", err)
		return exitError
	}
	return exitOK
}

// stringList is a flag that may be given more than once.
type stringList []string

func (l *stringList) String() string     { return strings.Join(*l, ",") }
func (l *stringList) Set(s string) error { *l = append(*l, s); return nil }

type migration struct {
	to, source                    string
	only, excludes                []string
	dry, yes, passStdin, sameDisk bool
	noWifi                        bool
	release                       func() // --from-disk: unmount the old system
	in                            *bufio.Reader
	stdout, stderr                io.Writer
}

// oldUser is a person's account on the old system.
type oldUser struct {
	Name     string
	UID, GID int
	Home     string
}

// migrateHome is one home's plan.
type migrateHome struct {
	oldUser
	Rules   migrateRules
	Moved   []string         // relative paths that go to the moved folder
	Adopted []adoption       // app data that goes to its Flatpak's folder
	Size    int64            // bytes to carry, moved paths included
	Top     map[string]int64 // the size of each first-level entry
	WebApps []webApp
}

func (m *migration) say(format string, a ...any) { fmt.Fprintf(m.stdout, format, a...) }

func (m *migration) ask(q string) bool {
	if m.yes {
		return true
	}
	m.say("%s [y/N] ", q)
	line, _ := m.in.ReadString('\n')
	a := strings.ToLower(strings.TrimSpace(line))
	return a == "y" || a == "yes"
}

func (m *migration) run() error {
	if exists(migrateSenguRelease) {
		return errors.New("this is a Sengu system already. To move it to another machine, use `sengu backup --export FILE` and `sengu restore --from FILE`")
	}
	if !migrateIsRoot() {
		return errors.New("run it as root, with sudo: it reads every user's home")
	}
	users, err := oldUsers()
	if err != nil {
		return err
	}
	if users, err = pickUsers(users, m.only); err != nil {
		return err
	}
	if len(users) == 0 {
		return fmt.Errorf("there is no user with a home in %s", migrateHomeRoot)
	}
	var homes []string
	for _, u := range users {
		homes = append(homes, u.Home)
	}
	src, err := detectSource(readOSRelease(migrateOSRelease), homes, m.source)
	if err != nil {
		return err
	}
	resticBin := ""
	if !m.dry {
		if resticBin, err = migrateRestic(); err != nil {
			return err
		}
	}

	// The plan.
	plan := make([]migrateHome, 0, len(users))
	for _, u := range users {
		h := migrateHome{oldUser: u, Rules: rulesFor(src.Family)}
		h.Rules.LeaveOut = append(h.Rules.LeaveOut, m.excludes...)
		h.Moved = movedPaths(u.Home, h.Rules)
		h.Adopted = adoptions(u.Home, h.Rules, h.Moved)
		h.Size, h.Top = homeSize(u.Home, h.Rules.LeaveOut)
		h.WebApps = webApps(filepath.Join(u.Home, ".local/share/applications"))
		plan = append(plan, h)
	}
	var wifi []wifiNet
	var wifiSkipped []string
	if !m.noWifi {
		wifi, wifiSkipped = oldWifi()
	}
	m.showPlan(src, plan)
	m.showWifi(wifi, wifiSkipped)
	if m.dry {
		return nil
	}

	target, err := m.pickTarget()
	if err != nil {
		return err
	}
	kind, err := m.checkTarget(target, plan)
	if err != nil {
		return err
	}
	if !m.ask("Write the archive?") {
		m.say("Nothing written.\n")
		return nil
	}

	m.say("\nLooking up your apps on Flathub...\n")
	userNames := make([]string, 0, len(users))
	for _, u := range users {
		userNames = append(userNames, u.Name)
	}
	var lists map[string][]byte
	if migrateRootDir != "" {
		lists = flatpakListsAt(migrateRootDir, users)
	} else {
		lists = flatpakLists(userNames)
	}
	known := flathubApps()
	apps := matchApps(installedApps(), known)

	pw, err := newPassword(m.passStdin, m.in, m.stdout)
	if err != nil {
		return err
	}
	pw = backupPassword(pw)

	tmp, err := os.MkdirTemp("", "sengu-migrate-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(tmp)
	if under(tmp, migrateStagePersist) {
		return fmt.Errorf("the temporary folder %s is under %s; set TMPDIR to another folder", tmp, migrateStagePersist)
	}
	stop := onInterrupt(func() {
		os.RemoveAll(tmp)
		if m.release != nil {
			m.release()
		}
	})
	defer stop()
	// restic is copied out of the way: the archive's paths are staged over
	// /usr/local, which may hold this sengu and its restic.
	r := filepath.Join(tmp, "restic")
	if err := copyFile(resticBin, r, 0o700); err != nil {
		return fmt.Errorf("copying restic: %w", err)
	}
	passFile := filepath.Join(tmp, "password")
	if err := writeSecret(passFile, pw); err != nil {
		return err
	}

	repo, finish, err := m.repository(target, kind)
	if err != nil {
		return err
	}
	env := append(os.Environ(),
		"RESTIC_REPOSITORY="+repo,
		"RESTIC_PASSWORD_FILE="+passFile,
		"RESTIC_CACHE_DIR="+filepath.Join(tmp, "cache"))
	init := exec.Command(r, "init")
	init.Env, init.Stdout, init.Stderr = env, io.Discard, m.stderr
	if err := init.Run(); err != nil {
		finish(false)
		return fmt.Errorf("restic init: %w", err)
	}

	spec := buildStageSpec(src, plan, lists, apps, known != nil, r, migrateHostname())
	for i, w := range wifi {
		spec.Manifest[manifestWifiDir+"/"+wifiFileName(i, w.SSID)] = w.Keyfile
	}
	specFile := filepath.Join(tmp, "spec.json")
	if err := writeStageSpec(specFile, spec); err != nil {
		finish(false)
		return err
	}
	m.say("Writing the archive. This takes a while for a big home.\n")
	stageErr := migrateRunStage(specFile, env, m.stdout, m.stderr)
	var partial error
	if stageErr != nil {
		var ee *exec.ExitError
		if errors.As(stageErr, &ee) && ee.ExitCode() == 3 {
			partial = errPartial
		} else {
			finish(false)
			return fmt.Errorf("restic backup: %w", stageErr)
		}
	}
	if err := finish(true); err != nil {
		return err
	}
	m.done(src, target, kind, repo)
	return partial
}

func (m *migration) showPlan(src sourceInfo, plan []migrateHome) {
	m.say("This is %s.\n\n", src.Name)
	for _, h := range plan {
		m.say("%s (%s): %s to carry\n", h.Name, h.Home, humanBytes(h.Size))
		type entry struct {
			name string
			size int64
		}
		var top []entry
		for n, s := range h.Top {
			top = append(top, entry{n, s})
		}
		sort.Slice(top, func(i, j int) bool {
			return top[i].size > top[j].size || top[i].size == top[j].size && top[i].name < top[j].name
		})
		if len(top) > 10 {
			top = top[:10]
		}
		for _, e := range top {
			m.say("    %8s  ~/%s\n", humanBytes(e.size), e.name)
		}
		if len(h.Adopted) > 0 {
			m.say("  App data, moved to where the Flathub app reads it:\n")
			for _, a := range h.Adopted {
				m.say("    ~/%s -> ~/%s\n", a.From, a.To)
			}
		}
		if len(h.Moved) > 0 {
			m.say("  Old desktop settings, kept in ~/%s:\n", src.Moved)
			for _, rel := range h.Moved {
				m.say("    ~/%s\n", rel)
			}
		}
		m.say("\n")
	}
	m.say("Left out of every home, because it can be downloaded again:\n  ")
	m.say("%s\n", strings.Join(plan[0].Rules.LeaveOut, ", "))
	m.say("Leave out more with --exclude PATH.\n\n")
	if migrateRootDir == "" {
		m.say("Close your browser and your mail app before you go on: their files\n")
		m.say("change while they are open.\n\n")
	}
}

// showWifi tells which saved Wi-Fi networks go with the archive.
func (m *migration) showWifi(nets []wifiNet, skipped []string) {
	if m.noWifi {
		m.say("The saved Wi-Fi networks stay here (--no-wifi).\n\n")
		return
	}
	if len(nets) == 0 && len(skipped) == 0 {
		return
	}
	if len(nets) > 0 {
		m.say("Saved Wi-Fi networks, with their passwords:\n")
		for _, w := range nets {
			m.say("    %s\n", w.SSID)
		}
	}
	for _, s := range skipped {
		m.say("  Not the Wi-Fi network %s\n", s)
	}
	m.say("Leave them here with --no-wifi.\n\n")
}

// pickTarget is --to, or a folder the user picks from the mounted disks.
func (m *migration) pickTarget() (string, error) {
	if m.to != "" {
		return m.to, nil
	}
	var cands []string
	for _, root := range migrateMediaRoots {
		for _, pat := range []string{"*/*", "*"} {
			found, _ := filepath.Glob(filepath.Join(root, pat))
			for _, f := range found {
				if isDir(f) && isMountPoint(f) {
					cands = append(cands, f)
				}
			}
		}
	}
	if m.yes {
		return "", errors.New("give the target with --to")
	}
	m.say("Where should the archive go?\n")
	for i, c := range cands {
		m.say("  %d. %s\n", i+1, c)
	}
	if len(cands) == 0 {
		m.say("  (no USB disk is mounted: plug one in and open it in your file manager, or type a path or URL)\n")
	}
	m.say("Number, path or URL: ")
	line, _ := m.in.ReadString('\n')
	line = strings.TrimSpace(line)
	if n, err := strconv.Atoi(line); err == nil && n >= 1 && n <= len(cands) {
		return cands[n-1], nil
	}
	if line == "" {
		return "", errors.New("no target; give one with --to")
	}
	return line, nil
}

// isMountPoint says whether dir is the root of a mount.
func isMountPoint(dir string) bool {
	for _, e := range readMounts() {
		if e.point == dir {
			return true
		}
	}
	return false
}

// The kinds of target.
const (
	targetURL  = "url"
	targetDir  = "dir"  // a new repository folder inside it
	targetFile = "file" // a .sengu file
)

// checkTarget says what kind the target is, and refuses one the Sengu
// installer would erase or that is not on a disk.
func (m *migration) checkTarget(t string, plan []migrateHome) (string, error) {
	if isURLTarget(t) {
		return targetURL, nil
	}
	if !filepath.IsAbs(t) {
		return "", fmt.Errorf("%q is not an absolute path or a restic URL (%s...)", t, strings.Join(urlSchemes, ", "))
	}
	t = filepath.Clean(t)
	kind, dir := targetDir, t
	if !isDir(t) {
		if exists(t) {
			return "", fmt.Errorf("%s already exists", t)
		}
		if !strings.HasSuffix(t, ".sengu") {
			return "", fmt.Errorf("%s does not exist: give a folder that exists, or a new file name ending in .sengu", t)
		}
		kind, dir = targetFile, filepath.Dir(t)
		if !isDir(dir) {
			return "", fmt.Errorf("%s does not exist. Is the disk plugged in?", dir)
		}
	}
	if onTmpfs(dir) {
		return "", fmt.Errorf("%s is in memory, not on a disk. Is the disk plugged in?", dir)
	}
	if !m.sameDisk {
		sys := map[string]bool{}
		for _, p := range migrateSystemPaths {
			for d := range disksOf(p) {
				sys[d] = true
			}
		}
		for d := range disksOf(dir) {
			if sys[d] {
				return "", fmt.Errorf("%s is on %s, this system's own disk, which the Sengu installer erases. Use a USB disk or a server (or --same-disk-i-know for a second disk you keep)", dir, d)
			}
		}
	}
	var need int64
	for _, h := range plan {
		need += h.Size
	}
	if kind == targetFile {
		need *= 2 // the repository first, then the file made of it
	}
	var st unix.Statfs_t
	if unix.Statfs(dir, &st) == nil {
		if free := int64(st.Bavail) * st.Bsize; free < need {
			m.say("%s has %s free, and the archive may need up to %s (restic compresses, so it is often less).\n",
				dir, humanBytes(free), humanBytes(need))
		}
	}
	return kind, nil
}

// repository makes the place restic writes to. finish(ok) ends it: for a
// file target it packs the repository into the file when ok, and removes
// the repository either way; for a folder it removes a failed one.
func (m *migration) repository(t, kind string) (repo string, finish func(ok bool) error, err error) {
	switch kind {
	case targetURL:
		return t, func(bool) error { return nil }, nil
	case targetDir:
		repo = filepath.Join(t, migrateHostname()+"-sengu")
		if exists(repo) {
			return "", nil, fmt.Errorf("%s already exists; move it away or give another --to", repo)
		}
		return repo, func(ok bool) error {
			if !ok {
				_ = os.RemoveAll(repo)
			}
			return nil
		}, nil
	}
	file := filepath.Clean(t)
	work, err := os.MkdirTemp(filepath.Dir(file), ".sengu-migrate-work-")
	if err != nil {
		return "", nil, err
	}
	repo = filepath.Join(work, "repo")
	return repo, func(ok bool) error {
		defer os.RemoveAll(work)
		if !ok {
			return nil
		}
		m.say("Packing the archive into %s...\n", file)
		partial := file + ".partial"
		f, err := os.OpenFile(partial, os.O_WRONLY|os.O_CREATE|os.O_EXCL|unix.O_NOFOLLOW, 0o600)
		if err != nil {
			return err
		}
		err = packTo(repo, f)
		if cerr := f.Close(); err == nil {
			err = cerr
		}
		if err == nil {
			err = os.Link(partial, file) // fails if the name was taken meanwhile
		}
		_ = os.Remove(partial)
		return err
	}, nil
}

func (m *migration) done(src sourceInfo, target, kind, repo string) {
	from := repo
	switch kind {
	case targetFile:
		from = target
	case targetDir:
		from = "/run/media/<you>/<disk>/.../" + filepath.Base(repo)
	}
	m.say("\nThe archive is written: %s\n\n", from)
	if kind != targetURL {
		from = filepath.Base(from)
		m.say("On Sengu the disk is under /run/media/<you>/. ")
	}
	m.say("Next:\n")
	m.say("  1. Install Sengu, and make your user in the installer.\n")
	m.say("  2. On Sengu, plug in the disk, open a terminal and run\n\n")
	m.say("       sengu restore --from <the path of %s>\n\n", from)
	m.say("     with the archive's password.\n")
	m.say("  3. Read ~/%s/README.txt: your old apps and where to get them.\n", src.Moved)
}

// readOSRelease reads an os-release file into its keys, unquoted.
func readOSRelease(path string) map[string]string {
	out := map[string]string{}
	b, err := os.ReadFile(path)
	if err != nil {
		return out
	}
	for _, line := range strings.Split(string(b), "\n") {
		k, v, ok := strings.Cut(strings.TrimSpace(line), "=")
		if !ok || strings.HasPrefix(k, "#") {
			continue
		}
		if uq, err := strconv.Unquote(v); err == nil {
			v = uq
		} else {
			v = strings.Trim(v, `"'`)
		}
		out[k] = v
	}
	return out
}

// The families `sengu migrate` knows.
var migrateFamilies = []string{"ubuntu", "fedora", "opensuse", "arch", "omarchy", "generic"}

// detectSource finds the old system's family from its os-release and its
// homes (Omarchy is Arch with ~/.local/share/omarchy). force is --source.
func detectSource(osr map[string]string, homes []string, force string) (sourceInfo, error) {
	id := osr["ID"]
	like := " " + osr["ID_LIKE"] + " "
	has := func(names ...string) bool {
		for _, n := range names {
			if id == n || strings.Contains(like, " "+n+" ") {
				return true
			}
		}
		return false
	}
	s := sourceInfo{ID: id, Version: osr["VERSION_ID"], Name: osr["PRETTY_NAME"]}
	switch {
	case has("ubuntu", "debian"):
		s.Family = "ubuntu"
	case has("fedora", "rhel", "centos"):
		s.Family = "fedora"
	case strings.HasPrefix(id, "opensuse") || has("suse", "opensuse"):
		s.Family = "opensuse"
	case has("arch"):
		s.Family = "arch"
		for _, h := range homes {
			if isDir(filepath.Join(h, ".local/share/omarchy")) {
				s.Family = "omarchy"
				break
			}
		}
	default:
		s.Family = "generic"
	}
	if force != "" {
		if !contains(migrateFamilies, force) {
			return s, fmt.Errorf("--source %q is not one of %s", force, strings.Join(migrateFamilies, ", "))
		}
		s.Family = force
	}
	short := osr["NAME"]
	if s.Family == "omarchy" {
		s.Name, short = "Omarchy", "Omarchy"
	}
	if short == "" {
		short = id
	}
	if short == "" {
		short = "Linux"
	}
	if s.Name == "" {
		s.Name = short
	}
	s.Name = oneLine(s.Name)
	s.Moved = "Moved from " + strings.ReplaceAll(oneLine(short), "/", "-")
	return s, nil
}

// oldUsers are the people's accounts: a UID in login.defs' range, a login
// shell, and a home under /home that exists.
func oldUsers() ([]oldUser, error) {
	min, max := 1000, 60000
	if b, err := os.ReadFile(migrateLoginDefs); err == nil {
		for _, line := range strings.Split(string(b), "\n") {
			f := strings.Fields(line)
			if len(f) != 2 {
				continue
			}
			if n, err := strconv.Atoi(f[1]); err == nil {
				switch f[0] {
				case "UID_MIN":
					min = n
				case "UID_MAX":
					max = n
				}
			}
		}
	}
	b, err := os.ReadFile(migratePasswd)
	if err != nil {
		return nil, err
	}
	var out []oldUser
	for _, line := range strings.Split(string(b), "\n") {
		f := strings.Split(line, ":")
		if len(f) < 7 {
			continue
		}
		uid, err1 := strconv.Atoi(f[2])
		gid, err2 := strconv.Atoi(f[3])
		if err1 != nil || err2 != nil || uid < min || uid > max {
			continue
		}
		shell := filepath.Base(f[6])
		if shell == "nologin" || shell == "false" {
			continue
		}
		home := filepath.Clean(f[5])
		if migrateRootDir != "" {
			home = filepath.Join(migrateRootDir, home)
		}
		if !under(home, migrateHomeRoot) || home == migrateHomeRoot || !isDir(home) {
			continue
		}
		out = append(out, oldUser{Name: f[0], UID: uid, GID: gid, Home: home})
	}
	return out, nil
}

// pickUsers keeps the users --users names; every one must exist.
func pickUsers(all []oldUser, only []string) ([]oldUser, error) {
	if len(only) == 0 {
		return all, nil
	}
	var out []oldUser
	for _, n := range only {
		found := false
		for _, u := range all {
			if u.Name == n {
				out = append(out, u)
				found = true
			}
		}
		if !found {
			return nil, fmt.Errorf("--users: %s is not a user with a home in %s", n, migrateHomeRoot)
		}
	}
	return out, nil
}

// migrateRestic is the restic that comes with this sengu, next to it in the
// release archive. SENGU_RESTIC replaces it. Never the old system's, so
// the archive's format is the same on every system.
func migrateRestic() (string, error) {
	if p := os.Getenv("SENGU_RESTIC"); p != "" {
		return p, nil
	}
	self, err := os.Executable()
	if err == nil {
		if p := filepath.Join(filepath.Dir(self), "restic"); exists(p) {
			return p, nil
		}
	}
	return "", errors.New("restic is not next to sengu: unpack the whole sengu-migrate archive and run ./sengu from its folder")
}

// migrateHostname is the old computer's name: its /etc/hostname under
// --root (the running system is the live one), else this one's.
func migrateHostname() string {
	if migrateRootDir != "" {
		b, _ := os.ReadFile(filepath.Join(migrateRootDir, "etc/hostname"))
		if f := strings.Fields(string(b)); len(f) > 0 && !strings.ContainsAny(f[0], "/\\") {
			return f[0]
		}
		if id := readOSRelease(migrateOSRelease)["ID"]; id != "" && !strings.ContainsAny(id, "/\\") {
			return "old-" + id
		}
		return "old-linux"
	}
	if h, err := os.Hostname(); err == nil && h != "" {
		return h
	}
	return "linux"
}

// migrateRootDir is --root (or the system --from-disk mounted): the old
// system's / when it is not the running one. "" is the running system.
var migrateRootDir string

// useOldRoot reads the old system from dir instead of /: its users, its
// release, its homes, its launchers, its Wi-Fi and its Flatpaks. A target
// on the disks behind dir is refused, as one on the running system's disks
// is.
func useOldRoot(dir string) {
	at := func(p string) string { return filepath.Join(dir, p) }
	migrateRootDir = dir
	migrateOSRelease = at("/etc/os-release")
	if !exists(migrateOSRelease) {
		migrateOSRelease = at("/usr/lib/os-release")
	}
	migratePasswd = at("/etc/passwd")
	migrateLoginDefs = at("/etc/login.defs")
	migrateHomeRoot = at("/home")
	migrateSenguRelease = at("/etc/sengu/release")
	// /run is the live system's: the old one's is gone. Netplan's source
	// is in /etc/netplan, which NetworkManager rendered from; without the
	// render, those networks are read from there.
	var nm []string
	for _, d := range migrateNMDirs {
		if !under(d, "/run") {
			nm = append(nm, at(d))
		}
	}
	migrateNMDirs = nm
	migrateNetplanDir = at("/etc/netplan")
	migrateIwdDir = at(migrateIwdDir)
	apps := make([]string, 0, len(migrateAppDirs))
	for _, d := range migrateAppDirs {
		apps = append(apps, at(d))
	}
	migrateAppDirs = apps
	migrateSystemPaths = []string{dir, at("/home"), at("/boot"), at("/boot/efi"), at("/efi")}
}

// homeSize is the size of what is carried from home: every file not left
// out, on the home's own file system. top has the size of each first-level
// entry.
func homeSize(home string, leaveOut []string) (int64, map[string]int64) {
	top := map[string]int64{}
	var total int64
	var dev uint64
	if st, err := os.Lstat(home); err == nil {
		if s, ok := st.Sys().(*syscall.Stat_t); ok {
			dev = s.Dev
		}
	}
	_ = filepath.WalkDir(home, func(path string, d fs.DirEntry, err error) error {
		if err != nil || path == home {
			return nil
		}
		rel, _ := filepath.Rel(home, path)
		if matchPath(leaveOut, rel) {
			if d.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}
		info, err := d.Info()
		if err != nil {
			return nil
		}
		if s, ok := info.Sys().(*syscall.Stat_t); ok && d.IsDir() && s.Dev != dev {
			return filepath.SkipDir // another file system mounted in the home
		}
		if info.Mode().IsRegular() {
			total += info.Size()
			first, _, _ := strings.Cut(rel, "/")
			top[first] += info.Size()
		}
		return nil
	})
	return total, top
}

// disksOf are the whole disks (sda, nvme0n1) that hold the file system of
// path, through partitions, LUKS and LVM. Empty when it is not on a local
// disk (a network share) or cannot be told.
func disksOf(path string) map[string]bool {
	out := map[string]bool{}
	path, err := filepath.EvalSymlinks(path)
	if err != nil {
		return out
	}
	var best *mountEntry
	mounts := readMounts()
	for i, e := range mounts {
		if under(path, e.point) && (best == nil || len(e.point) > len(best.point)) {
			best = &mounts[i]
		}
	}
	if best == nil {
		return out
	}
	dev := filepath.Join(migrateSysBlock, best.dev)
	if !exists(dev) && strings.HasPrefix(best.src, "/dev/") {
		// btrfs gives its mounts an anonymous device: the source has the
		// block device.
		var st unix.Stat_t
		if unix.Stat(best.src, &st) == nil {
			dev = filepath.Join(migrateSysBlock, fmt.Sprintf("%d:%d", unix.Major(st.Rdev), unix.Minor(st.Rdev)))
		}
	}
	real, err := filepath.EvalSymlinks(dev)
	if err != nil {
		return out
	}
	topDisks(real, out, 0)
	return out
}

func topDisks(devDir string, out map[string]bool, depth int) {
	if depth > 8 {
		return
	}
	slaves, _ := os.ReadDir(filepath.Join(devDir, "slaves"))
	if len(slaves) > 0 {
		for _, s := range slaves {
			if real, err := filepath.EvalSymlinks(filepath.Join(devDir, "slaves", s.Name())); err == nil {
				topDisks(real, out, depth+1)
			}
		}
		return
	}
	if exists(filepath.Join(devDir, "partition")) {
		out[filepath.Base(filepath.Dir(devDir))] = true
		return
	}
	out[filepath.Base(devDir)] = true
}

func copyFile(src, dst string, mode os.FileMode) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := os.OpenFile(dst, os.O_WRONLY|os.O_CREATE|os.O_EXCL, mode)
	if err != nil {
		return err
	}
	if _, err := io.Copy(out, in); err != nil {
		out.Close()
		return err
	}
	return out.Close()
}

func humanBytes(n int64) string {
	const unit = 1000
	if n < unit {
		return fmt.Sprintf("%d B", n)
	}
	div, exp := int64(unit), 0
	for x := n / unit; x >= unit; x /= unit {
		div *= unit
		exp++
	}
	return fmt.Sprintf("%.1f %cB", float64(n)/float64(div), "kMGTPE"[exp])
}
