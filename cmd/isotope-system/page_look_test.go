package main

import (
	"context"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"sync"
	"testing"

	"github.com/kairos-io/isotope/pkg/guikit"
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

// lookLayouts makes a layouts directory like the image's: Isotope's (the
// system default, id -1) and COSMIC's two, Top Panel & Bottom Dock (a dock
// of size M that hides) and Bottom Panel (no dock).
func lookLayouts(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	writeFiles(t, dir, map[string]string{
		"isotope/layout.kdl": "id -1\nname en=\"Isotope\"\n",
		"isotope/icon.png":   "png",
		"isotope/com.system76.CosmicPanel.Dock/v1/autohide":                   "Never\n",
		"isotope/com.system76.CosmicPanel.Dock/v1/size":                       "L",
		"isotope/com.system76.CosmicPanel.Panel/v1/size":                      "XS",
		"isotope/com.system76.CosmicPanel/v1/entries":                         "[\"Panel\", \"Dock\"]",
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
		t.Fatalf("isotope system look: %q %v", p, ok)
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
// other file; the style stays Isotope's: the dock's hiding is not a style.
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
		t.Fatalf("style %d after a hide change, want Isotope (0)", got)
	}
}

// Isotope's style, the dock set to hide and back to Never: the style is
// still Isotope's, the user's key is gone (Never is the default), and
// another style applies with no question.
func TestLookStyleStaysAfterHideRoundTrip(t *testing.T) {
	u, p, home, r, _ := lookUI(t, true, nil)
	clickLook(u, &p.hide[1])
	eventually(t, "OnOverlap", func() bool { return p.hideIndex() == 1 && !p.isBusy() })
	clickLook(u, &p.hide[0])
	eventually(t, "Never", func() bool { return p.hideIndex() == 0 && !p.isBusy() })
	if got := p.styleIndex(); got != 0 || p.styleName() != "Isotope" {
		t.Fatalf("style %d %q, want Isotope", got, p.styleName())
	}
	if f := userFiles(t, home); len(f) != 0 {
		t.Fatalf("Never, the default, left %q", f)
	}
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
	if got, want := p.styleNames(), []string{"Isotope", "Top Panel & Bottom Dock", "Bottom Panel"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("the picker lists %q, want %q", got, want)
	}
	pickStyle(t, u, p, 0)
	d := waitQuestion(t, u, "Replace your panel settings?")
	if !strings.Contains(d.body, "Isotope") || !strings.Contains(d.body, "replaced") {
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
	eventually(t, "Isotope's style", func() bool { return p.styleIndex() == 0 && !p.isBusy() })
	if f := userFiles(t, home); len(f) != 0 {
		t.Fatalf("Isotope's style left %q", f)
	}
	if c := r.ran(); !reflect.DeepEqual(c, [][]string{{"pkill", "-x", "cosmic-panel"}}) {
		t.Fatalf("ran %q", c)
	}
	if p.hideIndex() != 0 || p.sizeIndex() != 2 {
		t.Fatalf("after Isotope: hide %d size %d", p.hideIndex(), p.sizeIndex())
	}
}

// A style picked over another style applies at once, and the hide and size
// cards follow it.
func TestLookStyleAppliesLayout(t *testing.T) {
	u, p, home, r, _ := lookUI(t, true, nil)
	if got := p.styleIndex(); got != 0 {
		t.Fatalf("style %d, want Isotope (0)", got)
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
