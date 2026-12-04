package main

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"syscall"

	"golang.org/x/sys/unix"
)

// The staging view of `sengu migrate`. restic stores each file at the path
// it read it from, and a restore looks for the homes at
// /usr/local/.state/home.bind/<user> and the manifest at
// /usr/local/sengu-backup/manifest. A helper process (`sengu migrate
// __stage SPEC`) runs in a mount namespace of its own: it mounts a tmpfs
// over /usr/local, writes the manifest there, mounts each home there as an
// overlay whose upper layer is in that tmpfs, binds the old desktop's
// settings into the moved folder, and then becomes restic. Nothing of it is
// visible to the old system, nothing on it is written, and the mounts go
// with the process, also when it is killed.

// stageSpec is what the helper does, written by the parent as JSON.
type stageSpec struct {
	Persist     string            // the tmpfs: /usr/local
	Scratch     string            // overlay layers, inside Persist, not backed up
	ManifestDir string            // the manifest, inside Persist
	Manifest    map[string]string // file name -> content
	Homes       []stageHome
	Restic      string
	Args        []string // restic's arguments
}

type stageHome struct {
	User     string
	UID, GID int
	Src      string // the home on the old system
	Dst      string // where it appears: Persist/.state/home.bind/<user>
	MovedDir string // Dst/Moved from <system>
	Report   string // MovedDir/README.txt
	Text     string // the report
	Moved    []stageMove
}

type stageMove struct {
	Src, Dst string
	Dir      bool
}

// buildStageSpec makes the helper's spec from the plan.
func buildStageSpec(src sourceInfo, plan []migrateHome, flatpaks map[string][]byte, apps []appMatch, checked bool, resticBin, host string) stageSpec {
	persist := migrateStagePersist
	p := backupPaths{Persist: persist, State: filepath.Join(persist, "sengu-backup")}
	spec := stageSpec{
		Persist:     persist,
		Scratch:     filepath.Join(persist, ".sengu-migrate"),
		ManifestDir: p.manifest(),
		Manifest:    map[string]string{},
		Restic:      resticBin,
	}
	var users strings.Builder
	for _, h := range plan {
		fmt.Fprintf(&users, "%s %d\n", h.Name, h.UID)
	}
	spec.Manifest[manifestUsers] = users.String()
	spec.Manifest[manifestHostname] = host + "\n"
	spec.Manifest[manifestSource] = src.format()
	for name, b := range flatpaks {
		spec.Manifest[name] = string(b)
	}

	args := []string{"backup", "--tag", "sengu", "--host", host, "--exclude-caches",
		"--exclude", spec.Scratch}
	for _, h := range plan {
		dst := filepath.Join(p.homeState(), h.Name)
		moved := filepath.Join(dst, src.Moved)
		sh := stageHome{User: h.Name, UID: h.UID, GID: h.GID, Src: h.Home, Dst: dst,
			MovedDir: moved, Report: filepath.Join(moved, "README.txt")}
		for _, pat := range h.Rules.LeaveOut {
			args = append(args, "--exclude", filepath.Join(dst, pat))
		}
		for _, rel := range h.Moved {
			from := filepath.Join(h.Home, rel)
			fi, err := os.Stat(from) // a link to a dotfiles folder is carried as what it names
			if err != nil {
				continue
			}
			sh.Moved = append(sh.Moved, stageMove{Src: from, Dst: filepath.Join(moved, rel), Dir: fi.IsDir()})
			args = append(args, "--exclude", filepath.Join(dst, globEscape(rel)))
		}
		for _, a := range h.Adopted {
			from := filepath.Join(h.Home, a.From)
			if fi, err := os.Stat(from); err == nil {
				sh.Moved = append(sh.Moved, stageMove{Src: from, Dst: filepath.Join(dst, a.To), Dir: fi.IsDir()})
				args = append(args, "--exclude", filepath.Join(dst, globEscape(a.From)))
			}
		}
		var fps []string
		for _, name := range []string{manifestFlatpakSys, manifestFlatpakUser + h.Name} {
			for _, line := range strings.Split(string(flatpaks[name]), "\n") {
				if f := strings.Fields(line); len(f) == 2 {
					fps = append(fps, f[0])
				}
			}
		}
		sort.Strings(fps)
		sh.Text = migrateReport(reportData{Source: src, Moved: h.Moved, LeftOut: h.Rules.LeaveOut,
			Flatpaks: fps, Apps: apps, Checked: checked, WebApps: h.WebApps, Adopted: h.Adopted})
		spec.Homes = append(spec.Homes, sh)
	}
	spec.Args = append(args, persist)
	return spec
}

// globEscape quotes the characters restic's patterns (filepath.Match) treat
// as special.
func globEscape(s string) string {
	var b strings.Builder
	for _, r := range s {
		if strings.ContainsRune(`*?[\`, r) {
			b.WriteRune('\\')
		}
		b.WriteRune(r)
	}
	return b.String()
}

func writeStageSpec(path string, spec stageSpec) error {
	b, err := json.Marshal(spec)
	if err != nil {
		return err
	}
	return os.WriteFile(path, b, 0o600)
}

// migrateRunStage runs the helper in a new mount namespace (Go makes the
// child's mounts private when it unshares one). A variable for the tests.
var migrateRunStage = func(specFile string, env []string, stdout, stderr io.Writer) error {
	self, err := os.Executable()
	if err != nil {
		return err
	}
	cmd := exec.Command(self, "migrate", "__stage", specFile)
	cmd.SysProcAttr = &syscall.SysProcAttr{Unshareflags: syscall.CLONE_NEWNS}
	cmd.Env, cmd.Stdout, cmd.Stderr = env, stdout, stderr
	return cmd.Run()
}

// mounter is mount(2). The tests record the calls.
type mounter func(source, target, fstype string, flags uintptr, data string) error

// stageExec becomes restic. A variable for the tests.
var stageExec = func(path string, args, env []string) error { return syscall.Exec(path, args, env) }

// stageMain is the helper: set up the view, then exec restic.
func stageMain(specFile string, stderr io.Writer) int {
	b, err := os.ReadFile(specFile)
	if err != nil {
		fmt.Fprintln(stderr, "sengu migrate:", err)
		return exitError
	}
	var spec stageSpec
	if err := json.Unmarshal(b, &spec); err != nil {
		fmt.Fprintln(stderr, "sengu migrate:", err)
		return exitError
	}
	if err := setupStage(spec, unix.Mount, stderr); err != nil {
		fmt.Fprintln(stderr, "sengu migrate:", err)
		return exitError
	}
	err = stageExec(spec.Restic, append([]string{"restic"}, spec.Args...), os.Environ())
	fmt.Fprintln(stderr, "sengu migrate: running restic:", err)
	return exitError
}

// setupStage builds the view. A home whose overlay cannot be mounted (a
// home on NFS or ecryptfs) is bound read-only instead: its files are
// carried, its old desktop settings and its report are not.
func setupStage(spec stageSpec, mount mounter, stderr io.Writer) error {
	if err := mount("tmpfs", spec.Persist, "tmpfs", unix.MS_NOSUID|unix.MS_NODEV, "mode=0755"); err != nil {
		return fmt.Errorf("mounting a tmpfs on %s: %w", spec.Persist, err)
	}
	if err := os.MkdirAll(spec.ManifestDir, 0o755); err != nil {
		return err
	}
	for name, content := range spec.Manifest {
		// The Wi-Fi networks hold their passwords: root's only, in the
		// archive too.
		mode := os.FileMode(0o644)
		if dir := filepath.Dir(name); dir != "." {
			if err := os.MkdirAll(filepath.Join(spec.ManifestDir, dir), 0o700); err != nil {
				return err
			}
			mode = 0o600
		}
		if err := os.WriteFile(filepath.Join(spec.ManifestDir, name), []byte(content), mode); err != nil {
			return err
		}
	}
	for i, h := range spec.Homes {
		if err := os.MkdirAll(h.Dst, 0o755); err != nil {
			return err
		}
		layer := filepath.Join(spec.Scratch, fmt.Sprint(i))
		upper, work := filepath.Join(layer, "upper"), filepath.Join(layer, "work")
		if err := os.MkdirAll(upper, 0o755); err != nil {
			return err
		}
		if err := os.MkdirAll(work, 0o700); err != nil {
			return err
		}
		var oerr error
		if strings.ContainsAny(h.Src, `,:\`) {
			oerr = fmt.Errorf("its path has a character overlayfs cannot take")
		} else {
			oerr = mount("overlay", h.Dst, "overlay", 0,
				"lowerdir="+h.Src+",upperdir="+upper+",workdir="+work)
		}
		if oerr != nil {
			fmt.Fprintf(stderr, "sengu migrate: %s: no overlay (%v); its files are carried, its old desktop settings are not.\n", h.Src, oerr)
			if err := mount(h.Src, h.Dst, "", unix.MS_BIND|unix.MS_REC, ""); err != nil {
				return fmt.Errorf("binding %s: %w", h.Src, err)
			}
			if err := mount("", h.Dst, "", unix.MS_REMOUNT|unix.MS_BIND|unix.MS_RDONLY, ""); err != nil {
				return fmt.Errorf("making %s read-only: %w", h.Dst, err)
			}
			continue
		}
		if err := os.MkdirAll(h.MovedDir, 0o700); err != nil {
			return err
		}
		_ = os.Lchown(h.MovedDir, h.UID, h.GID)
		for _, mv := range h.Moved {
			if err := stageTarget(mv); err != nil {
				fmt.Fprintf(stderr, "sengu migrate: %s: %v; left out.\n", mv.Src, err)
				continue
			}
			if err := mount(mv.Src, mv.Dst, "", unix.MS_BIND|unix.MS_REC, ""); err != nil {
				fmt.Fprintf(stderr, "sengu migrate: %s: %v; left out.\n", mv.Src, err)
			}
		}
		if err := os.WriteFile(h.Report, []byte(h.Text), 0o644); err != nil {
			return err
		}
		_ = os.Lchown(h.Report, h.UID, h.GID)
	}
	return nil
}

// stageTarget makes the mount point of a moved path in the overlay: a
// folder, or an empty file for a file.
func stageTarget(mv stageMove) error {
	if mv.Dir {
		return os.MkdirAll(mv.Dst, 0o755)
	}
	if err := os.MkdirAll(filepath.Dir(mv.Dst), 0o755); err != nil {
		return err
	}
	f, err := os.OpenFile(mv.Dst, os.O_WRONLY|os.O_CREATE, 0o644)
	if err != nil {
		return err
	}
	return f.Close()
}
