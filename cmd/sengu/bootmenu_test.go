package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/godbus/dbus/v5"
)

// bootEnv points the boot menu setting at a temporary COS_STATE, boot mode
// directory and command line, and records the remounts.
type bootFake struct {
	mu       sync.Mutex
	remounts []string
}

func (b *bootFake) log() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return strings.Join(b.remounts, ",")
}

func bootEnv(t *testing.T, cmdline string) (state string, fake *bootFake) {
	t.Helper()
	dir := t.TempDir()
	state = filepath.Join(dir, "cos-state")
	if err := os.MkdirAll(filepath.Join(state, "cOS"), 0o755); err != nil {
		t.Fatal(err)
	}
	modes := filepath.Join(dir, "run-cos")
	if err := os.MkdirAll(modes, 0o755); err != nil {
		t.Fatal(err)
	}
	cl := filepath.Join(dir, "cmdline")
	if err := os.WriteFile(cl, []byte(cmdline), 0o644); err != nil {
		t.Fatal(err)
	}
	fake = &bootFake{}
	os_, om, oc, or := bootStateDir, bootModeDir, bootCmdline, bootRemount
	bootStateDir, bootModeDir, bootCmdline = state, modes, cl
	bootRemount = func(d string, rw bool) error {
		if d != state {
			t.Errorf("remounted %s", d)
		}
		fake.mu.Lock()
		defer fake.mu.Unlock()
		fake.remounts = append(fake.remounts, map[bool]string{true: "rw", false: "ro"}[rw])
		return nil
	}
	t.Cleanup(func() { bootStateDir, bootModeDir, bootCmdline, bootRemount = os_, om, oc, or })
	return state, fake
}

func readBlock(t *testing.T, state string) []byte {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(state, bootMenuFile))
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func TestBootMenuShowWritesAGrubEnvBlockAndHideTakesItOut(t *testing.T) {
	state, fake := bootEnv(t, "BOOT_IMAGE=/cOS/active.img root=LABEL=COS_STATE")
	if st := bootMenuStatus(); !st.Available || st.Show {
		t.Fatalf("default %+v, want available and hidden", st)
	}
	if err := setBootMenu(true); err != nil {
		t.Fatal(err)
	}
	b := readBlock(t, state)
	if len(b) != grubEnvSize || !strings.HasPrefix(string(b), grubEnvHeader+"sengu_boot_menu=show\n#") {
		t.Fatalf("block %d bytes %q", len(b), b[:60])
	}
	if !bootMenuStatus().Show {
		t.Fatal("not shown after show")
	}
	if fake.log() != "rw,ro" {
		t.Fatalf("remounts %s, want rw then ro", fake.log())
	}
	// Another variable in the block stays.
	m := parseGrubEnv(b)
	m["other"] = "1"
	keep, _ := grubEnv(m)
	if err := os.WriteFile(filepath.Join(state, bootMenuFile), keep, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := setBootMenu(false); err != nil {
		t.Fatal(err)
	}
	b = readBlock(t, state)
	if bootMenuStatus().Show || strings.Contains(string(b), bootMenuVar) || !strings.Contains(string(b), "other=1\n") || len(b) != grubEnvSize {
		t.Fatalf("after hide %q", b[:60])
	}
	if entries, _ := os.ReadDir(filepath.Dir(filepath.Join(state, bootMenuFile))); len(entries) != 1 {
		t.Fatalf("left files behind: %v", entries)
	}
}

func TestBootMenuIsNotAvailableOnTrustedBootLiveOrRecovery(t *testing.T) {
	for _, c := range []struct {
		name, cmdline, marker string
		noState               bool
		want                  string
	}{
		{"trusted boot", "rd.immucore.uki console=tty1", "", false, "systemd-boot"},
		{"live", "BOOT_IMAGE=/boot/kernel", "live_mode", false, "live system"},
		{"recovery", "BOOT_IMAGE=/cOS/recovery.squashfs", "", true, "recovery system"},
	} {
		t.Run(c.name, func(t *testing.T) {
			state, fake := bootEnv(t, c.cmdline)
			if c.marker != "" {
				os.WriteFile(filepath.Join(bootModeDir, c.marker), nil, 0o644)
			}
			if c.noState {
				os.RemoveAll(filepath.Join(state, "cOS"))
			}
			st := bootMenuStatus()
			if st.Available || !strings.Contains(st.Reason, c.want) {
				t.Fatalf("status %+v, want unavailable with %q", st, c.want)
			}
			if err := setBootMenu(true); err == nil || !strings.Contains(err.Error(), c.want) {
				t.Fatalf("set: %v", err)
			}
			if fake.log() != "" {
				t.Fatalf("remounted: %s", fake.log())
			}
		})
	}
}

func TestBootMenuRefusesAWriteProtectedDisk(t *testing.T) {
	_, fake := bootEnv(t, "BOOT_IMAGE=/cOS/active.img")
	os.WriteFile(filepath.Join(bootModeDir, "write_protected"), nil, 0o644)
	if err := setBootMenu(true); err == nil || !strings.Contains(err.Error(), "write-protected") {
		t.Fatalf("got %v", err)
	}
	if fake.log() != "" {
		t.Fatalf("remounted: %s", fake.log())
	}
}

func TestGrubEnvBlockMatchesGrubEditenv(t *testing.T) {
	// What `grub2-editenv FILE create` then `set sengu_boot_menu=show`
	// writes: the header, the line, then # to 1024 bytes.
	want := grubEnvHeader + "sengu_boot_menu=show\n" + strings.Repeat("#", grubEnvSize-len(grubEnvHeader)-len("sengu_boot_menu=show\n"))
	got, err := grubEnv(map[string]string{"sengu_boot_menu": "show"})
	if err != nil || string(got) != want {
		t.Fatalf("got %q %v", got, err)
	}
	if _, err := grubEnv(map[string]string{"x": strings.Repeat("y", grubEnvSize)}); err == nil {
		t.Fatal("an oversized block was written")
	}
}

func TestBusBootMenuNeedsTheSettingsAction(t *testing.T) {
	bootEnv(t, "BOOT_IMAGE=/cOS/active.img")
	auth := &fakeAuth{allow: false}
	f := startService(t, localeDaemon(t), auth)
	if c := f.call("SetBootMenu", true); errName(c.Err) != busInterface+".Error.NotAuthorized" {
		t.Fatalf("got %v, want NotAuthorized", c.Err)
	}
	if bootMenuStatus().Show {
		t.Fatal("shown without the action")
	}
	if q := auth.questions(); len(q) != 1 || !strings.HasSuffix(q[0], " "+actionSettings) {
		t.Fatalf("asked %q, want the settings action", q)
	}
	auth.mu.Lock()
	auth.allow = true
	auth.mu.Unlock()
	if c := f.call("SetBootMenu", true); c.Err != nil {
		t.Fatal(c.Err)
	}
	var m map[string]dbus.Variant
	if err := f.call("BootMenuStatus").Store(&m); err != nil {
		t.Fatal(err)
	}
	if !boolean(m, "show") || !boolean(m, "available") || str(m, "reason") != "" {
		t.Fatalf("status %v", m)
	}
}

type fakeBootMenuClient struct {
	st     BootMenu
	setErr error
	calls  []string
}

func (f *fakeBootMenuClient) BootMenuStatus() (BootMenu, error) {
	f.calls = append(f.calls, "status")
	return f.st, nil
}
func (f *fakeBootMenuClient) SetBootMenu(show bool) error {
	f.calls = append(f.calls, map[bool]string{true: "show", false: "hide"}[show])
	return f.setErr
}
func (f *fakeBootMenuClient) Close() {}

func TestCLIBootMenu(t *testing.T) {
	f := &fakeBootMenuClient{st: BootMenu{Available: true}}
	old := dialBootMenu
	dialBootMenu = func() (bootMenuClient, error) { return f, nil }
	t.Cleanup(func() { dialBootMenu = old })
	var out, errb bytes.Buffer
	if code := run([]string{"boot-menu"}, nil, &out, &errb); code != exitOK || !strings.Contains(out.String(), "hidden. Hold Shift or press Esc") {
		t.Fatalf("status: %d %q %q", code, out.String(), errb.String())
	}
	out.Reset()
	if code := run([]string{"boot-menu", "show"}, nil, &out, &errb); code != exitOK || !strings.Contains(out.String(), "every start") {
		t.Fatalf("show: %d %q", code, out.String())
	}
	out.Reset()
	if code := run([]string{"boot-menu", "hide"}, nil, &out, &errb); code != exitOK || !strings.Contains(out.String(), "hidden") {
		t.Fatalf("hide: %d %q", code, out.String())
	}
	f.st = BootMenu{Reason: "This computer starts with systemd-boot (Trusted Boot), which has no GRUB menu to show or hide."}
	out.Reset()
	if code := run([]string{"boot-menu", "status"}, nil, &out, &errb); code != exitOK || !strings.Contains(out.String(), "systemd-boot") {
		t.Fatalf("unavailable: %d %q", code, out.String())
	}
	if got := strings.Join(f.calls, ","); got != "status,show,hide,status" {
		t.Fatalf("calls %s", got)
	}
	if code := run([]string{"boot-menu", "maybe"}, nil, &out, &errb); code != exitUsage {
		t.Fatalf("bad subcommand: %d", code)
	}
	f.setErr = &daemonError{Name: "NotAuthorized", Msg: "no"}
	errb.Reset()
	if code := run([]string{"boot-menu", "show"}, nil, &out, &errb); code != exitError || !strings.Contains(errb.String(), "admin group") {
		t.Fatalf("refused: %d %q", code, errb.String())
	}
}
