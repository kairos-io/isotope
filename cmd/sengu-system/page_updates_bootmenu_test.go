package main

import (
	"fmt"
	"image"
	"os"
	"strings"
	"testing"
	"time"

	"gioui.org/gpu/headless"
)

func TestBootMenuViewStates(t *testing.T) {
	for _, c := range []struct {
		name    string
		in      bootMenuInput
		hidden  bool
		want    []string
		toggle  string
		enabled bool
	}{
		{"loading", bootMenuInput{Admin: true}, true, nil, "", false},
		{"an old daemon says nothing", bootMenuInput{Admin: true, Loaded: true}, true, nil, "", false},
		{"error", bootMenuInput{Admin: true, Loaded: true, Err: "Could not read the boot menu setting: no"}, false, []string{"Could not read"}, "", false},
		{"hidden", bootMenuInput{Admin: true, Loaded: true, Menu: BootMenu{Available: true}}, false,
			[]string{"Hidden.", "hold Shift or press Esc", "shows by itself"}, "Show", true},
		{"shown", bootMenuInput{Admin: true, Loaded: true, Menu: BootMenu{Available: true, Show: true}}, false,
			[]string{"Shown.", "every start"}, "Hide", true},
		{"trusted boot", bootMenuInput{Admin: true, Loaded: true, Menu: BootMenu{Reason: "This computer starts with systemd-boot (Trusted Boot), which has no GRUB menu to show or hide."}}, false,
			[]string{"systemd-boot"}, "", false},
		{"not an admin", bootMenuInput{Loaded: true, Menu: BootMenu{Available: true}}, false,
			[]string{"Hidden.", "Only an administrator"}, "Show", false},
	} {
		v := bootMenuViewOf(c.in)
		if v.Hidden != c.hidden {
			t.Errorf("%s: hidden %v, want %v", c.name, v.Hidden, c.hidden)
		}
		text := v.Sub + "|" + v.Hint
		for _, w := range c.want {
			if !strings.Contains(text, w) {
				t.Errorf("%s: %q is not in %q", c.name, w, text)
			}
		}
		if v.Toggle != c.toggle || v.Enabled != c.enabled {
			t.Errorf("%s: toggle %q enabled %v, want %q %v", c.name, v.Toggle, v.Enabled, c.toggle, c.enabled)
		}
	}
}

func TestUpdatesPageShowsAndHidesTheBootMenu(t *testing.T) {
	u, d, _ := testUI(t, true)
	d.mu.Lock()
	d.bootMenu = BootMenu{Available: true}
	d.mu.Unlock()
	u.show(PageUpdates)
	p := u.view(PageUpdates).(*updatesPage)
	eventually(t, "the setting", func() bool { u.mu.Lock(); defer u.mu.Unlock(); return p.boot.Loaded })
	for _, sz := range []image.Point{{1100, 720}, {700, 500}} {
		if dims := u.Layout(gtxOf(sz.X, sz.Y)); dims.Size != sz {
			t.Errorf("at %v: %v", sz, dims.Size)
		}
	}
	p.bootToggle.Click()
	p.Update(gtxOf(1100, 720))
	eventually(t, "SetBootMenu true", func() bool { return contains(d.called(), "SetBootMenu true") })
	eventually(t, "shown", func() bool { u.mu.Lock(); defer u.mu.Unlock(); return p.boot.Menu.Show })
	p.bootToggle.Click()
	p.Update(gtxOf(1100, 720))
	eventually(t, "SetBootMenu false", func() bool { return contains(d.called(), "SetBootMenu false") })
	eventually(t, "hidden", func() bool { u.mu.Lock(); defer u.mu.Unlock(); return !p.boot.Menu.Show })
}

func TestUpdatesPageBootMenuNeedsAnAdmin(t *testing.T) {
	u, d, _ := testUI(t, false)
	d.mu.Lock()
	d.bootMenu = BootMenu{Available: true}
	d.mu.Unlock()
	u.show(PageUpdates)
	p := u.view(PageUpdates).(*updatesPage)
	eventually(t, "the setting", func() bool { u.mu.Lock(); defer u.mu.Unlock(); return p.boot.Loaded })
	p.bootToggle.Click()
	p.Update(gtxOf(1100, 720))
	time.Sleep(20 * time.Millisecond)
	if contains(d.called(), "SetBootMenu true") {
		t.Fatal("a non-admin's click reached the daemon")
	}
}

// The section in its two states, at the bottom of a page tall enough to
// show it. The harness is page_updates_screenshot_test.go's.
var updatesBootMenuSize = image.Pt(1100, 1100)

func TestUpdatesBootMenuScreenshots(t *testing.T) {
	if os.Getenv("SENGU_GUI_SKIP_SCREENSHOTS") == "1" {
		t.Skip("SENGU_GUI_SKIP_SCREENSHOTS=1")
	}
	if os.Getenv("EGL_PLATFORM") == "" {
		t.Setenv("EGL_PLATFORM", "surfaceless")
	}
	probe, err := headless.NewWindow(8, 8)
	if err != nil {
		if os.Getenv("SENGU_GUI_REQUIRE_SCREENSHOTS") == "1" {
			t.Fatalf("no headless GPU context: %v", err)
		}
		t.Skipf("no headless GPU context (EGL with Mesa's surfaceless platform): %v", err)
	}
	probe.Release()
	for _, c := range []struct {
		name string
		menu BootMenu
	}{
		{"updates-bootmenu-hidden", BootMenu{Available: true}},
		{"updates-bootmenu-shown", BootMenu{Available: true, Show: true}},
	} {
		t.Run(c.name, func(t *testing.T) {
			u, d, _ := testUI(t, true)
			u.now = func() time.Time { return updatesAutoClock }
			st := Status{State: StateUpToDate, Installed: "v1.0.0", Latest: "v1.0.0"}
			d.mu.Lock()
			d.st, d.bootMenu = st, c.menu
			d.mu.Unlock()
			u.setStatus(st)
			u.show(PageUpdates)
			p := u.view(PageUpdates).(*updatesPage)
			eventually(t, "the page's reads", func() bool {
				u.mu.Lock()
				defer u.mu.Unlock()
				return p.auto.Loaded && p.boot.Loaded && !p.checking && len(p.tags) > 0
			})
			eventually(t, "the history read", func() bool { return contains(d.called(), "UpdateHistory") })
			u.pageAt = time.Time{}
			updatesAutoCompare(t, fmt.Sprintf("%s-%dx%d", c.name, updatesBootMenuSize.X, updatesBootMenuSize.Y), updatesAutoRender(t, u, updatesBootMenuSize))
		})
	}
}
