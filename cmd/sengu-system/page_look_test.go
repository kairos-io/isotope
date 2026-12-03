package main

import (
	"context"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/kairos-io/sengu/pkg/guikit"
)

// lookRunner records the commands ApplyLayout runs (pkill -x cosmic-panel).
type lookRunner struct {
	mu    sync.Mutex
	calls [][]string
}

func (r *lookRunner) Run(_ context.Context, name string, args ...string) ([]byte, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.calls = append(r.calls, append([]string{name}, args...))
	return nil, nil
}

func (r *lookRunner) ran() [][]string {
	r.mu.Lock()
	defer r.mu.Unlock()
	return append([][]string(nil), r.calls...)
}

// writeFiles writes each path (relative to dir) with its content.
func writeFiles(t *testing.T, dir string, files map[string]string) {
	t.Helper()
	for p, s := range files {
		full := filepath.Join(dir, p)
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte(s), 0o644); err != nil {
			t.Fatal(err)
		}
	}
}

// lookLayouts makes a layouts directory like the image's: Sengu's (the
// system default, id -1) and COSMIC's two, Top Panel & Bottom Dock (a dock
// of size M that hides) and Bottom Panel (no dock).
func lookLayouts(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	writeFiles(t, dir, map[string]string{
		"sengu/layout.kdl": "id -1\nname en=\"Sengu\"\n",
		"sengu/icon.png":   "png",
		"sengu/com.system76.CosmicPanel.Dock/v1/autohide":                     "Never\n",
		"sengu/com.system76.CosmicPanel.Dock/v1/size":                         "L",
		"sengu/com.system76.CosmicPanel.Panel/v1/size":                        "XS",
		"sengu/com.system76.CosmicPanel/v1/entries":                           "[\"Panel\", \"Dock\"]",
		"top-panel-and-bottom-dock/layout.kdl":                                "id 0\nname en=\"Top Panel & Bottom Dock\"\n",
		"top-panel-and-bottom-dock/icon.png":                                  "png",
		"top-panel-and-bottom-dock/com.system76.CosmicPanel.Dock/v1/autohide": "OnOverlap",
		"top-panel-and-bottom-dock/com.system76.CosmicPanel.Dock/v1/size":     "M",
		"top-panel-and-bottom-dock/com.system76.CosmicPanel.Panel/v1/anchor":  "Top",
		"top-panel-and-bottom-dock/com.system76.CosmicPanel.Panel/v1/size":    "XS",
		"top-panel-and-bottom-dock/com.system76.CosmicPanel/v1/entries":       "[\"Panel\", \"Dock\"]",
		"bottom-panel/layout.kdl":                                             "id 1\nname en=\"Bottom Panel\"\n",
		"bottom-panel/icon.png":                                               "png",
		"bottom-panel/com.system76.CosmicPanel.Panel/v1/anchor":               "Bottom",
		"bottom-panel/com.system76.CosmicPanel/v1/entries":                    "[\"Panel\"]",
	})
	return dir
}

// lookUI is the window with the Look & feel page open, on COSMIC or not,
// over a fake home (user files given) and a fake /usr/share/cosmic with the
// dock's system defaults (Never, L). It waits for the page's first read.
func lookUI(t *testing.T, cosmic bool, user map[string]string) (*UI, *lookPage, string, *lookRunner, *[][]string) {
	t.Helper()
	home, sys := t.TempDir(), t.TempDir()
	writeFiles(t, sys, map[string]string{
		"com.system76.CosmicPanel.Dock/v1/autohide": "Never",
		"com.system76.CosmicPanel.Dock/v1/size":     "L",
	})
	writeFiles(t, sys, effectsSystemDefaults(t))
	writeFiles(t, home, user)
	old := cosmicSystemDir
	cosmicSystemDir = sys
	t.Cleanup(func() { cosmicSystemDir = old })
	r := &lookRunner{}
	var mu sync.Mutex
	var started [][]string
	u := newUI(testSystem(true), guikit.NewShaper(), Hooks{Daemon: newFakeDaemon(), Cosmic: cosmic, Home: home,
		LayoutsDir: lookLayouts(t), Runner: r, Start: func(argv ...string) error {
			mu.Lock()
			started = append(started, argv)
			mu.Unlock()
			return nil
		}}, PageUpdates)
	u.show(PageLook)
	p := u.view(PageLook).(*lookPage)
	if cosmic {
		eventually(t, "the page's read", func() bool { u.mu.Lock(); defer u.mu.Unlock(); return p.loaded })
	}
	u.Layout(gtxOf(1100, 720))
	return u, p, home, r, &started
}

const dockDir = ".config/cosmic/com.system76.CosmicPanel.Dock/v1"

// userFiles lists the files under ~/.config, relative to home.
func userFiles(t *testing.T, home string) []string {
	t.Helper()
	var out []string
	_ = filepath.WalkDir(filepath.Join(home, ".config"), func(p string, e os.DirEntry, err error) error {
		if err == nil && !e.IsDir() {
			rel, _ := filepath.Rel(home, p)
			out = append(out, rel)
		}
		return nil
	})
	return out
}

func readFile(t *testing.T, p string) string {
	t.Helper()
	b, err := os.ReadFile(p)
	if err != nil {
		return "<" + err.Error() + ">"
	}
	return string(b)
}

// clickLook clicks c and lets the page see it.
func clickLook(u *UI, c interface{ Click() }) {
	c.Click()
	u.Layout(gtxOf(1100, 720))
}

func TestLookPageHiddenOffCosmic(t *testing.T) {
	if p, ok := ParseArgs([]string{"look"}); !ok || p != PageLook {
		t.Fatalf("sengu system look: %q %v", p, ok)
	}
	if i := PageDesktop.index(); Pages[i+1] != PageLook {
		t.Fatalf("Look & feel is not after Desktop & image: %v", Pages)
	}
	names := func(u *UI) []string {
		var out []string
		for _, e := range u.nav.Items {
			out = append(out, e.Name)
		}
		return out
	}
	u, p, home, _, _ := lookUI(t, false, nil)
	for _, n := range names(u) {
		if n == "Look & feel" {
			t.Fatalf("the navigation lists Look & feel off COSMIC: %q", names(u))
		}
	}
	if len(u.nav.Items) != len(Pages)-1 {
		t.Fatalf("%d rows for %d pages", len(u.nav.Items), len(Pages))
	}
	if got, want := p.offCosmic(), "Look & feel settings are for the COSMIC desktop."; got != want {
		t.Fatalf("off COSMIC the page says %q, want %q", got, want)
	}
	if f := userFiles(t, home); len(f) != 0 {
		t.Fatalf("off COSMIC the page wrote %q", f)
	}
	// A click in the navigation still lands on the right page.
	u.nav.Row(PageDesktop.index()).Click()
	u.Layout(gtxOf(1100, 720))
	if u.page != PageDesktop {
		t.Fatalf("the Desktop row opened %s", u.page)
	}

	u, p, _, _, _ = lookUI(t, true, nil)
	n := names(u)
	if len(n) != len(Pages) || n[PageLook.index()] != "Look & feel" || n[PageLook.index()-1] != "Desktop & image" {
		t.Fatalf("on COSMIC the navigation is %q", n)
	}
	if u.nav.Current != PageLook.index() {
		t.Fatalf("current row %d, want %d", u.nav.Current, PageLook.index())
	}
	if p.offCosmic() != "" {
		t.Fatalf("on COSMIC the page says %q", p.offCosmic())
	}
}

// pickStyle opens the style picker, picks layout i in it and answers
// Apply.
func pickStyle(t *testing.T, u *UI, p *lookPage, i int) {
	t.Helper()
	clickLook(u, &p.change)
	d := waitQuestion(t, u, "Choose a style")
	p.styles[i].Click()
	u.Layout(gtxOf(1100, 720)) // the dialog's form sees the click
	u.pick(d, 1)
}

// Picking "When a window covers it" writes OnOverlap to autohide, and no
// other file; the style stays Sengu's: the dock's hiding is not a style.
func TestLookDockHideWritesOnlyAutohide(t *testing.T) {
	u, p, home, r, _ := lookUI(t, true, nil)
	if got := p.hideIndex(); got != 0 {
		t.Fatalf("hide shows %d, want Never (0)", got)
	}
	if dockHide[1].Name != "When a window covers it" || dockHide[1].ID != "OnOverlap" {
		t.Fatalf("second hide choice %+v", dockHide[1])
	}
	clickLook(u, &p.hide[1])
	eventually(t, "the autohide file", func() bool {
		return readFile(t, filepath.Join(home, dockDir, "autohide")) == "OnOverlap"
	})
	eventually(t, "the page's read", func() bool { return p.hideIndex() == 1 && !p.isBusy() })
	if f := userFiles(t, home); !reflect.DeepEqual(f, []string{filepath.Join(dockDir, "autohide")}) {
		t.Fatalf("files written %q", f)
	}
	if c := r.ran(); len(c) != 0 {
		t.Fatalf("ran %q", c)
	}
	if got := p.styleIndex(); got != 0 {
		t.Fatalf("style %d after a hide change, want Sengu (0)", got)
	}
}

// Sengu's style, the dock set to hide and back to Never: the style is
// still Sengu's, the user's key is gone (Never is the default), and
// another style applies with no question.
func TestLookStyleStaysAfterHideRoundTrip(t *testing.T) {
	u, p, home, r, _ := lookUI(t, true, nil)
	clickLook(u, &p.hide[1])
	eventually(t, "OnOverlap", func() bool { return p.hideIndex() == 1 && !p.isBusy() })
	clickLook(u, &p.hide[0])
	eventually(t, "Never", func() bool { return p.hideIndex() == 0 && !p.isBusy() })
	if got := p.styleIndex(); got != 0 || p.styleName() != "Sengu" {
		t.Fatalf("style %d %q, want Sengu", got, p.styleName())
	}
	if f := userFiles(t, home); len(f) != 0 {
		t.Fatalf("Never, the default, left %q", f)
	}
	// The directory stays: cosmic-panel watches it from its start, and a
	// removed directory ends the watch, so the next change would not be
	// seen until the next login.
	if fi, err := os.Stat(filepath.Join(home, dockDir)); err != nil || !fi.IsDir() {
		t.Fatalf("the dock's config directory went: %v", err)
	}
	// Again and again: each change lands in the same directory.
	for i, idx := range []int{2, 0, 2} {
		clickLook(u, &p.hide[idx])
		eventually(t, dockHide[idx].ID, func() bool { return p.hideIndex() == idx && !p.isBusy() })
		if _, err := os.Stat(filepath.Join(home, dockDir)); err != nil {
			t.Fatalf("step %d: the dock's config directory went: %v", i, err)
		}
	}
	if got := readFile(t, filepath.Join(home, dockDir, "autohide")); got != "Always" {
		t.Fatalf("autohide %q after the round trips, want Always", got)
	}
	clickLook(u, &p.hide[0])
	eventually(t, "Never", func() bool { return p.hideIndex() == 0 && !p.isBusy() })
	pickStyle(t, u, p, 1)
	eventually(t, "COSMIC's style", func() bool { return p.styleIndex() == 1 && !p.isBusy() })
	if d := u.question(); d != nil {
		t.Fatalf("asked %q", d.title)
	}
	if len(r.ran()) != 1 {
		t.Fatalf("ran %q", r.ran())
	}
}

// The three sizes write S, M and L; a size the page does not offer
// (XL) shows no card picked and points to COSMIC Settings.
func TestLookDockSizeWritesSize(t *testing.T) {
	u, p, home, _, _ := lookUI(t, true, map[string]string{dockDir + "/size": "XL"})
	if got := p.sizeIndex(); got != -1 {
		t.Fatalf("XL shows card %d, want none", got)
	}
	if got := p.sizeNote(); got != "Set to another size in COSMIC Settings." {
		t.Fatalf("XL note %q", got)
	}
	want := []string{"Small", "Medium", "Large"}
	for i, s := range []string{"S", "M", "L"} {
		if dockSizes[i].ID != s || dockSizes[i].Name != want[i] {
			t.Fatalf("size %d is %+v", i, dockSizes[i])
		}
		clickLook(u, &p.size[i])
		eventually(t, "size "+s, func() bool { return p.sizeIndex() == i && !p.isBusy() })
		if s == "L" {
			// L is the system default: the user's key goes.
			if f := userFiles(t, home); len(f) != 0 {
				t.Fatalf("L left %q", f)
			}
			continue
		}
		if got := readFile(t, filepath.Join(home, dockDir, "size")); got != s {
			t.Fatalf("size file %q, want %q", got, s)
		}
		if f := userFiles(t, home); !reflect.DeepEqual(f, []string{filepath.Join(dockDir, "size")}) {
			t.Fatalf("files written %q", f)
		}
	}
	if p.sizeNote() != "" {
		t.Fatalf("note %q with a size the page offers", p.sizeNote())
	}
}

// When the user's panel matches no style, the style shows Custom, and
// picking one asks first; nothing changes until Replace.
func TestLookStyleCustomAsksFirst(t *testing.T) {
	panel := ".config/cosmic/com.system76.CosmicPanel.Panel/v1/size"
	u, p, home, r, _ := lookUI(t, true, map[string]string{panel: "S"})
	if got := p.styleIndex(); got != -1 || p.styleName() != "Custom" {
		t.Fatalf("style %d %q, want Custom", got, p.styleName())
	}
	if got, want := p.styleNames(), []string{"Sengu", "Top Panel & Bottom Dock", "Bottom Panel"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("the picker lists %q, want %q", got, want)
	}
	pickStyle(t, u, p, 0)
	d := waitQuestion(t, u, "Replace your panel settings?")
	if !strings.Contains(d.body, "Sengu") || !strings.Contains(d.body, "replaced") {
		t.Fatalf("body %q", d.body)
	}
	var labels []string
	for _, c := range d.choices {
		labels = append(labels, c.Label)
	}
	if !reflect.DeepEqual(labels, []string{"Cancel", "Replace"}) {
		t.Fatalf("buttons %q", labels)
	}
	if got := readFile(t, filepath.Join(home, panel)); got != "S" || len(r.ran()) != 0 {
		t.Fatalf("asked but changed: size %q, ran %q", got, r.ran())
	}
	u.pick(d, 0) // Cancel
	if got := readFile(t, filepath.Join(home, panel)); got != "S" || len(r.ran()) != 0 {
		t.Fatalf("cancelled but changed: size %q, ran %q", got, r.ran())
	}
	pickStyle(t, u, p, 0)
	d = waitQuestion(t, u, "Replace your panel settings?")
	u.pick(d, 1) // Replace
	eventually(t, "Sengu's style", func() bool { return p.styleIndex() == 0 && !p.isBusy() })
	if f := userFiles(t, home); len(f) != 0 {
		t.Fatalf("Sengu's style left %q", f)
	}
	if c := r.ran(); !reflect.DeepEqual(c, [][]string{{"pkill", "-x", "cosmic-panel"}}) {
		t.Fatalf("ran %q", c)
	}
	if p.hideIndex() != 0 || p.sizeIndex() != 2 {
		t.Fatalf("after Sengu: hide %d size %d", p.hideIndex(), p.sizeIndex())
	}
}

// A style picked over another style applies at once, and the hide and size
// cards follow it.
func TestLookStyleAppliesLayout(t *testing.T) {
	u, p, home, r, _ := lookUI(t, true, nil)
	if got := p.styleIndex(); got != 0 {
		t.Fatalf("style %d, want Sengu (0)", got)
	}
	pickStyle(t, u, p, 1)
	eventually(t, "COSMIC's style", func() bool { return p.styleIndex() == 1 && !p.isBusy() })
	if d := u.question(); d != nil {
		t.Fatalf("asked %q", d.title)
	}
	if got := readFile(t, filepath.Join(home, dockDir, "size")); got != "M" {
		t.Fatalf("dock size %q, want M", got)
	}
	if c := r.ran(); !reflect.DeepEqual(c, [][]string{{"pkill", "-x", "cosmic-panel"}}) {
		t.Fatalf("ran %q", c)
	}
	if p.hideIndex() != 1 || p.sizeIndex() != 1 || p.styleName() != "Top Panel & Bottom Dock" {
		t.Fatalf("after COSMIC's style: hide %d size %d style %q", p.hideIndex(), p.sizeIndex(), p.styleName())
	}
}

func TestLookOpensCosmicSettings(t *testing.T) {
	u, p, _, _, started := lookUI(t, true, nil)
	clickLook(u, &p.settings)
	if !reflect.DeepEqual(*started, [][]string{{"cosmic-settings", "dock"}}) {
		t.Fatalf("started %q", *started)
	}
}

// effectsSystemDefaults are the effect defaults the image ships
// (rootfs/cosmic), as files under a /usr/share/cosmic.
func effectsSystemDefaults(t *testing.T) map[string]string {
	t.Helper()
	src := filepath.Join("..", "..", "rootfs", "cosmic", "usr", "share", "cosmic", effectsConfig, "v1")
	es, err := os.ReadDir(src)
	if err != nil || len(es) == 0 {
		t.Fatalf("the shipped effect defaults: %v", err)
	}
	out := map[string]string{}
	for _, e := range es {
		out[effectsConfig+"/v1/"+e.Name()] = readFile(t, filepath.Join(src, e.Name()))
	}
	return out
}

const effectsDir = ".config/cosmic/io.kairos.Sengu.Effects/v1"

// effectFiles is the user's effect keys and their values.
func effectFiles(t *testing.T, home string) map[string]string {
	t.Helper()
	out := map[string]string{}
	for _, f := range userFiles(t, home) {
		if filepath.Dir(f) == effectsDir {
			out[filepath.Base(f)] = readFile(t, filepath.Join(home, f))
		}
	}
	return out
}

// clickEffect clicks c and waits for the page to read the result back.
func clickEffect(t *testing.T, u *UI, p *lookPage, c interface{ Click() }, what string, done func() bool) {
	t.Helper()
	clickLook(u, c)
	eventually(t, what, func() bool { return done() && !p.isBusy() })
	u.Layout(gtxOf(1100, 720))
}

// Each control writes its own key, and only it; a value back at the
// system default removes the user's file.
func TestLookEffectsWritesChangedKeyOnly(t *testing.T) {
	u, p, home, _, _ := lookUI(t, true, nil)
	if got := effectFiles(t, home); len(got) != 0 {
		t.Fatalf("the page wrote %q on its own", got)
	}
	if !p.effectsOn() || p.effectIndex("open", effOpen) != 0 || p.effectIndex("speed", effSpeeds) != 1 {
		t.Fatalf("defaults not shown: on %v open %d speed %d", p.effectsOn(), p.effectIndex("open", effOpen), p.effectIndex("speed", effSpeeds))
	}
	want := map[string]string{}
	step := func(c interface{ Click() }, key, value string, done func() bool) {
		t.Helper()
		clickEffect(t, u, p, c, key+" "+value, done)
		if value == "" {
			delete(want, key)
		} else {
			want[key] = value
		}
		if got := effectFiles(t, home); !reflect.DeepEqual(got, want) {
			t.Fatalf("after %s=%s the user's effect files are %q, want %q", key, value, got, want)
		}
	}
	step(&p.effOpen[1], "open", "Fade", func() bool { return p.effectIndex("open", effOpen) == 1 })
	step(&p.effSpeed[2], "speed", "Slow", func() bool { return p.effectIndex("speed", effSpeeds) == 2 })
	step(&p.effClose[2], "close", "Burn", func() bool { return p.effectIndex("close", effClose) == 2 })
	step(&p.effMin[1], "minimize", "Scale", func() bool { return p.effectIndex("minimize", effMinimize) == 1 })
	step(&p.effMax[1], "maximize", "Linear", func() bool { return p.effectIndex("maximize", effMaximize) == 1 })
	step(&p.wobToggle, "wobbly", "true", func() bool { return p.effectBool("wobbly") })
	step(&p.stiff[2], "wobbly_stiffness", "0.75", func() bool { return p.effectIndex("wobbly_stiffness", effStiffness) == 2 })
	step(&p.magToggle, "magnify", "true", func() bool { return p.effectBool("magnify") })
	step(&p.magSize[2], "magnify_size", "2.0", func() bool { return p.effectIndex("magnify_size", effMagnify) == 2 })
	// Back to the defaults, one by one: the files go.
	step(&p.effOpen[0], "open", "", func() bool { return p.effectIndex("open", effOpen) == 0 })
	step(&p.stiff[1], "wobbly_stiffness", "", func() bool { return p.effectIndex("wobbly_stiffness", effStiffness) == 1 })
	step(&p.magSize[1], "magnify_size", "", func() bool { return p.effectIndex("magnify_size", effMagnify) == 1 })
	step(&p.effToggle, "enabled", "false", func() bool { return !p.effectsOn() })
	step(&p.effToggle, "enabled", "", func() bool { return p.effectsOn() })
	// The user's effect directory stays: the compositor watches it.
	if _, err := os.Stat(filepath.Join(home, effectsDir)); err != nil {
		t.Fatalf("the effect directory went: %v", err)
	}
	for _, f := range userFiles(t, home) {
		if filepath.Dir(f) != effectsDir {
			t.Fatalf("the effects wrote %q", f)
		}
	}
}

// Restore the defaults removes every user file of the effects, asks
// nothing, and leaves the dock's settings alone.
func TestLookEffectsRestoreDefaultsRemovesUserFiles(t *testing.T) {
	u, p, home, _, _ := lookUI(t, true, map[string]string{
		effectsDir + "/open":         "Fade",
		effectsDir + "/enabled":      "false",
		effectsDir + "/wobbly":       "true",
		effectsDir + "/magnify_size": "2.0",
		dockDir + "/autohide":        "OnOverlap",
	})
	if p.effectsOn() || p.effectIndex("open", effOpen) != 1 || p.effectIndex("magnify_size", effMagnify) != 2 {
		t.Fatalf("the user's values are not shown")
	}
	clickEffect(t, u, p, &p.effRestore, "the defaults", func() bool { return p.effectsOn() })
	if d := u.question(); d != nil {
		t.Fatalf("asked %q", d.title)
	}
	if got := effectFiles(t, home); len(got) != 0 {
		t.Fatalf("left %q", got)
	}
	if got := readFile(t, filepath.Join(home, dockDir, "autohide")); got != "OnOverlap" {
		t.Fatalf("the dock's autohide is %q", got)
	}
	if _, err := os.Stat(filepath.Join(home, effectsDir)); err != nil {
		t.Fatalf("the effect directory went: %v", err)
	}
	if p.effectIndex("open", effOpen) != 0 || p.effectBool("wobbly") || p.effectIndex("magnify_size", effMagnify) != 1 {
		t.Fatalf("the defaults are not shown")
	}
}

// With the effects off, the effect rows take no clicks; the dock's
// magnify rows still do.
func TestLookEffectsOffDisablesRows(t *testing.T) {
	u, p, home, _, _ := lookUI(t, true, map[string]string{effectsDir + "/enabled": "false"})
	if p.effectsOn() {
		t.Fatal("enabled=false shows on")
	}
	for _, c := range []interface{ Click() }{&p.effOpen[1], &p.effSpeed[0], &p.effClose[1], &p.effMin[2], &p.effMax[1], &p.wobToggle, &p.stiff[0]} {
		clickLook(u, c)
	}
	time.Sleep(50 * time.Millisecond)
	if p.isBusy() {
		t.Fatal("a disabled row started a write")
	}
	if got := effectFiles(t, home); !reflect.DeepEqual(got, map[string]string{"enabled": "false"}) {
		t.Fatalf("disabled rows wrote %q", got)
	}
	clickEffect(t, u, p, &p.magToggle, "magnify", func() bool { return p.effectBool("magnify") })
	clickEffect(t, u, p, &p.magSize[0], "magnify size", func() bool { return p.effectIndex("magnify_size", effMagnify) == 0 })
	if got := effectFiles(t, home); !reflect.DeepEqual(got, map[string]string{"enabled": "false", "magnify": "true", "magnify_size": "1.3"}) {
		t.Fatalf("the dock rows wrote %q", got)
	}
	clickEffect(t, u, p, &p.effToggle, "on", func() bool { return p.effectsOn() })
	clickEffect(t, u, p, &p.effOpen[1], "open Fade", func() bool { return p.effectIndex("open", effOpen) == 1 })
	if got := readFile(t, filepath.Join(home, effectsDir, "open")); got != "Fade" {
		t.Fatalf("open is %q once on", got)
	}
}

// The launch feedback switches: each is on by default (the image's
// defaults), and a click writes only its own key.
func TestLookLaunchSwitchesWriteOnlyTheirKey(t *testing.T) {
	u, p, home, _, _ := lookUI(t, true, nil)
	if !p.effectBool("launch_bounce") || !p.effectBool("launch_cursor") {
		t.Fatalf("defaults not shown: bounce %v busy %v", p.effectBool("launch_bounce"), p.effectBool("launch_cursor"))
	}
	clickEffect(t, u, p, &p.bounceToggle, "bounce off", func() bool { return !p.effectBool("launch_bounce") })
	if got := effectFiles(t, home); !reflect.DeepEqual(got, map[string]string{"launch_bounce": "false"}) {
		t.Fatalf("the bounce switch wrote %q", got)
	}
	clickEffect(t, u, p, &p.busyToggle, "busy pointer off", func() bool { return !p.effectBool("launch_cursor") })
	if got := effectFiles(t, home); !reflect.DeepEqual(got, map[string]string{"launch_bounce": "false", "launch_cursor": "false"}) {
		t.Fatalf("the busy pointer switch wrote %q", got)
	}
	clickEffect(t, u, p, &p.bounceToggle, "bounce on", func() bool { return p.effectBool("launch_bounce") })
	if got := effectFiles(t, home); !reflect.DeepEqual(got, map[string]string{"launch_cursor": "false"}) {
		t.Fatalf("back to the default, the user's effect files are %q", got)
	}
}

// The busy pointer is feedback, not an effect: with the window effects
// off, its switch still works, as the dock's do.
func TestLookBusyPointerIgnoresEffectsOff(t *testing.T) {
	u, p, home, _, _ := lookUI(t, true, map[string]string{effectsDir + "/enabled": "false"})
	clickEffect(t, u, p, &p.busyToggle, "busy pointer off", func() bool { return !p.effectBool("launch_cursor") })
	if got := effectFiles(t, home); !reflect.DeepEqual(got, map[string]string{"enabled": "false", "launch_cursor": "false"}) {
		t.Fatalf("the busy pointer switch wrote %q", got)
	}
}

// cosmic-initial-setup's layouts ship autohide in its legacy form: None,
// which cosmic-panel reads as Never, and Some((...)), which it reads as
// OnOverlap. The page picks those cards.
func TestLookDockLegacyAutohide(t *testing.T) {
	fixture := readFile(t, filepath.Join("..", "..", "pkg", "cosmiclayout", "testdata", "cosmic-layouts",
		"top-panel-and-bottom-dock", "com.system76.CosmicPanel.Dock", "v1", "autohide"))
	if strings.TrimSpace(fixture) != "None" {
		t.Fatalf("the fixture's autohide is %q", fixture)
	}
	for _, c := range []struct {
		raw  string
		want int
	}{
		{fixture, 0},
		{"Some((wait_time: 1000, transition_time: 200, handle_size: 4))", 1},
		{"Some((\n    wait_time: 1000,\n    transition_time: 200,\n    handle_size: 4,\n))\n", 1},
		{"Always", 2},
	} {
		_, p, _, _, _ := lookUI(t, true, map[string]string{dockDir + "/autohide": c.raw})
		if got := p.hideIndex(); got != c.want {
			t.Fatalf("autohide %q shows card %d, want %d", c.raw, got, c.want)
		}
	}
}

// A style without a dock (Bottom Panel: entries has no "Dock") shows one
// line instead of Hide the dock and Dock size, and their clicks write
// nothing.
func TestLookNoDockStyle(t *testing.T) {
	u, p, home, _, _ := lookUI(t, true, nil)
	if !p.dockShown() {
		t.Fatal("Sengu's style shows no dock")
	}
	pickStyle(t, u, p, 2)
	eventually(t, "Bottom Panel", func() bool { return p.styleIndex() == 2 && !p.isBusy() })
	if p.dockShown() {
		t.Fatal("Bottom Panel shows the dock's rows")
	}
	u.Layout(gtxOf(1100, 720))
	before := userFiles(t, home)
	for _, c := range []interface{ Click() }{&p.hide[1], &p.size[0]} {
		clickLook(u, c)
	}
	time.Sleep(50 * time.Millisecond)
	if p.isBusy() || !reflect.DeepEqual(userFiles(t, home), before) {
		t.Fatalf("the hidden dock rows wrote: %q, was %q", userFiles(t, home), before)
	}
	// The user's own list wins over the system's.
	_, p, _, _, _ = lookUI(t, true, map[string]string{".config/cosmic/com.system76.CosmicPanel/v1/entries": "[\n    \"Panel\",\n    \"Dock\",\n]"})
	if !p.dockShown() {
		t.Fatal("entries with Dock shows no dock")
	}
}

// A value cosmic-comp cannot read shows the default, which is what
// cosmic-comp then uses: the section is not greyed by enabled = yes.
func TestLookEffectsUnreadableValueShowsDefault(t *testing.T) {
	_, p, _, _, _ := lookUI(t, true, map[string]string{
		effectsDir + "/enabled":          "yes",
		effectsDir + "/open":             "Zoom",
		effectsDir + "/wobbly_stiffness": "stiff",
		effectsDir + "/close":            "Burn",
	})
	if !p.effectsOn() {
		t.Fatal("enabled = yes shows the effects off")
	}
	if got := p.effectIndex("open", effOpen); got != 0 {
		t.Fatalf("open = Zoom shows card %d, want the default (0)", got)
	}
	if got := p.effectIndex("wobbly_stiffness", effStiffness); got != 1 {
		t.Fatalf("stiffness = stiff shows card %d, want the default (1)", got)
	}
	if got := p.effectIndex("close", effClose); got != 2 {
		t.Fatalf("close = Burn shows card %d, want Burn (2)", got)
	}
}
