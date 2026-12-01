package main

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/godbus/dbus/v5"
)

// The boot menu setting. On an installed system GRUB hides its menu and
// starts the system at once: grubmenu.cfg (/etc/kairos/branding, copied to
// COS_STATE as /grubmenu, which Kairos' /etc/cos/grub.cfg sources last)
// sets timeout_style=hidden. GRUB still shows the menu when Esc, F4 or
// Shift is pressed during its one-second wait, and grubmenu.cfg keeps it
// shown after a failed boot of an update (Kairos' boot assessment). This
// setting shows it at every start instead.
//
// The setting is a GRUB environment block on COS_STATE, the partition that
// holds the system images and that GRUB always reads (COS_OEM can be
// encrypted). grubmenu.cfg loads it with `load_env`. It survives upgrades
// and restarts; a reset, which makes COS_STATE again, brings back the
// default.
var (
	// bootStateDir is where the system mounts COS_STATE, read-only (Kairos'
	// 08_grub remounts it read-write the same way to write its sentinels).
	bootStateDir = "/run/initramfs/cos-state"
	// bootMenuFile is the environment block, relative to bootStateDir.
	bootMenuFile = "sengu/bootmenu.env"
	// bootCmdline is read for the Trusted Boot marker.
	bootCmdline = "/proc/cmdline"
	// bootRemount remounts bootStateDir read-write or read-only again.
	bootRemount = func(dir string, rw bool) error {
		mode := "ro"
		if rw {
			mode = "rw"
		}
		out, err := exec.Command("mount", "-o", mode+",remount", dir).CombinedOutput()
		if err != nil {
			return fmt.Errorf("mount -o %s,remount %s: %w: %s", mode, dir, err, strings.TrimSpace(string(out)))
		}
		return nil
	}
)

// bootMenuVar is the variable grubmenu.cfg reads; "show" shows the menu.
const bootMenuVar = "sengu_boot_menu"

// grubEnvSize is the size of a GRUB environment block, which GRUB's
// load_env and save_env read and write in place.
const grubEnvSize = 1024

const grubEnvHeader = "# GRUB Environment Block\n"

// BootMenu is the setting and whether this boot can change it.
type BootMenu struct {
	Show      bool
	Available bool
	Reason    string // why it is not available
}

// parseGrubEnv reads the name=value lines of an environment block.
func parseGrubEnv(b []byte) map[string]string {
	m := map[string]string{}
	for _, l := range strings.Split(string(b), "\n") {
		if l == "" || strings.HasPrefix(l, "#") {
			continue
		}
		if k, v, ok := strings.Cut(l, "="); ok {
			m[k] = v
		}
	}
	return m
}

// grubEnv writes an environment block: the header, the lines, then # up to
// its size. Names are sorted for a stable file.
func grubEnv(m map[string]string) ([]byte, error) {
	var b bytes.Buffer
	b.WriteString(grubEnvHeader)
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sortStrings(keys)
	for _, k := range keys {
		b.WriteString(k + "=" + m[k] + "\n")
	}
	if b.Len() > grubEnvSize {
		return nil, errors.New("the boot menu setting does not fit in a GRUB environment block")
	}
	b.Write(bytes.Repeat([]byte{'#'}, grubEnvSize-b.Len()))
	return b.Bytes(), nil
}

func sortStrings(s []string) {
	for i := 1; i < len(s); i++ {
		for j := i; j > 0 && s[j] < s[j-1]; j-- {
			s[j], s[j-1] = s[j-1], s[j]
		}
	}
}

// bootMenuStatus reads the setting. The menu cannot be set on a Trusted
// Boot system (systemd-boot, no GRUB), on the live or installer boot, or
// when COS_STATE is not mounted (the recovery system).
func bootMenuStatus() BootMenu {
	if b, err := os.ReadFile(bootCmdline); err == nil && strings.Contains(string(b), "rd.immucore.uki") {
		return BootMenu{Reason: "This computer starts with systemd-boot (Trusted Boot), which has no GRUB menu to show or hide."}
	}
	for _, m := range []string{"live_mode", "install_mode", "uki_install_mode"} {
		if _, err := os.Stat(filepath.Join(bootModeDir, m)); err == nil {
			return BootMenu{Reason: "The boot menu of the installed system cannot be set from the live system."}
		}
	}
	if _, err := os.Stat(filepath.Join(bootStateDir, "cOS")); err != nil {
		return BootMenu{Reason: "The system partition is not mounted on this boot (the recovery system), so the boot menu cannot be set here."}
	}
	st := BootMenu{Available: true}
	if b, err := os.ReadFile(filepath.Join(bootStateDir, bootMenuFile)); err == nil {
		st.Show = parseGrubEnv(b)[bootMenuVar] == "show"
	}
	return st
}

// setBootMenu writes the setting: COS_STATE read-write, a new block next to
// the old one, renamed over it, COS_STATE read-only again.
func setBootMenu(show bool) error {
	st := bootMenuStatus()
	if !st.Available {
		return errors.New(st.Reason)
	}
	if _, err := os.Stat(filepath.Join(bootModeDir, "write_protected")); err == nil {
		return errors.New("The system disk is write-protected on this boot.")
	}
	settingsMu.Lock()
	defer settingsMu.Unlock()
	path := filepath.Join(bootStateDir, bootMenuFile)
	m := map[string]string{}
	if b, err := os.ReadFile(path); err == nil {
		m = parseGrubEnv(b)
	}
	if show {
		m[bootMenuVar] = "show"
	} else {
		delete(m, bootMenuVar)
	}
	block, err := grubEnv(m)
	if err != nil {
		return err
	}
	if err := bootRemount(bootStateDir, true); err != nil {
		return err
	}
	werr := writeBlock(path, block)
	if err := bootRemount(bootStateDir, false); err != nil && werr == nil {
		werr = err
	}
	return werr
}

func writeBlock(path string, block []byte) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(filepath.Dir(path), ".bootmenu-*")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	if _, err := tmp.Write(block); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Chmod(0o644); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Sync(); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	return os.Rename(tmp.Name(), path)
}

func bootMenuDict(st BootMenu) map[string]dbus.Variant {
	return map[string]dbus.Variant{
		"show":      dbus.MakeVariant(st.Show),
		"available": dbus.MakeVariant(st.Available),
		"reason":    dbus.MakeVariant(st.Reason),
	}
}

// BootMenuStatus says whether the boot menu shows at every start. Anyone
// may read it.
func (a busAPI) BootMenuStatus() (map[string]dbus.Variant, *dbus.Error) {
	done, derr := a.s.enter()
	if derr != nil {
		return nil, derr
	}
	defer done()
	return bootMenuDict(bootMenuStatus()), nil
}

// SetBootMenu shows the boot menu at every start, or hides it again: the
// settings action (administrators, never a Flatpak app).
func (a busAPI) SetBootMenu(sender dbus.Sender, show bool) *dbus.Error {
	done, derr := a.s.enter()
	if derr != nil {
		return derr
	}
	defer done()
	if err := a.s.authorize(sender, actionSettings); err != nil {
		return err
	}
	if derr := a.s.notRestoring(); derr != nil {
		return derr
	}
	if err := setBootMenu(show); err != nil {
		fmt.Fprintf(os.Stderr, "sengu: SetBootMenu %t: %v\n", show, err)
		return busError(err)
	}
	return nil
}

// --- The CLI: sengu boot-menu -----------------------------------------------

const bootMenuUsage = `Usage: sengu boot-menu [command]

The boot menu lets you start the previous system or the recovery system.
It is hidden by default: the computer starts at once. To see it once, hold
Shift or press Esc while the computer starts. After an update that does not
start, it shows by itself.

Commands:
  status   whether the menu shows at every start (default)
  show     show the menu at every start
  hide     hide it again

Only members of the admin group can change it.
`

type bootMenuClient interface {
	BootMenuStatus() (BootMenu, error)
	SetBootMenu(show bool) error
	Close()
}

var dialBootMenu = func() (bootMenuClient, error) { return dial() }

func (c *client) BootMenuStatus() (BootMenu, error) {
	var m map[string]dbus.Variant
	if err := c.call("BootMenuStatus", []any{&m}); err != nil {
		return BootMenu{}, err
	}
	return BootMenu{Show: boolean(m, "show"), Available: boolean(m, "available"), Reason: str(m, "reason")}, nil
}

func (c *client) SetBootMenu(show bool) error { return c.call("SetBootMenu", nil, show) }

func describeBootMenuError(err error) string {
	err = wrapBusErr(err)
	if daemonErrName(err) == "NotAuthorized" {
		return "Only members of the admin group can change the boot menu."
	}
	return describeDaemonError(err)
}

// cmdBootMenu is `sengu boot-menu`.
func cmdBootMenu(args []string, stdout, stderr io.Writer) int {
	sub := "status"
	if len(args) > 0 {
		sub, args = args[0], args[1:]
	}
	switch sub {
	case "help", "-h", "--help":
		fmt.Fprint(stdout, bootMenuUsage)
		return exitOK
	case "status", "show", "hide":
		if len(args) != 0 {
			fmt.Fprintf(stderr, "sengu boot-menu: %s takes no arguments\n\n%s", sub, bootMenuUsage)
			return exitUsage
		}
	default:
		fmt.Fprintf(stderr, "sengu boot-menu: unknown command %q\n\n%s", sub, bootMenuUsage)
		return exitUsage
	}
	c, err := dialBootMenu()
	if err != nil {
		fmt.Fprintln(stderr, "sengu: The update service is not available (sengu-updated).")
		return exitError
	}
	defer c.Close()
	if sub != "status" {
		if err := c.SetBootMenu(sub == "show"); err != nil {
			fmt.Fprintf(stderr, "sengu: %s\n", describeBootMenuError(err))
			return exitError
		}
		if sub == "show" {
			fmt.Fprintln(stdout, "The boot menu shows at every start.")
		} else {
			fmt.Fprintln(stdout, "The boot menu is hidden. Hold Shift or press Esc while the computer starts to see it.")
		}
		return exitOK
	}
	st, err := c.BootMenuStatus()
	if err != nil {
		fmt.Fprintf(stderr, "sengu: %s\n", describeBootMenuError(err))
		return exitError
	}
	switch {
	case !st.Available:
		fmt.Fprintf(stdout, "Boot menu: %s\n", st.Reason)
	case st.Show:
		fmt.Fprintln(stdout, "Boot menu: shown at every start.")
	default:
		fmt.Fprintln(stdout, "Boot menu: hidden. Hold Shift or press Esc while the computer starts to see it.")
	}
	return exitOK
}
