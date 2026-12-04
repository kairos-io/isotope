package main

import (
	"flag"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"gioui.org/f32"
	"gioui.org/gpu/headless"
	"gioui.org/io/key"
	"gioui.org/op/clip"
	"gioui.org/op/paint"

	"github.com/kairos-io/sengu/pkg/flatpak"
)

// The screenshot tests draw the launcher at the window's size and compare
// it with the PNGs in testdata/, within a small tolerance: llvmpipe's
// anti-aliasing moves a little between Mesa releases. `go test -tags
// nox11,novulkan -run TestLauncherScreenshots ./cmd/sengu-launcher/ -update`
// rewrites them. The floating states are drawn over a plain stand-in for
// the desktop, so the shadow shows; launcher-i3.png is the square window.
//
// They need an EGL with a surfaceless platform (Mesa), and skip without one
// or with SENGU_GUI_SKIP_SCREENSHOTS=1; CI sets
// SENGU_GUI_REQUIRE_SCREENSHOTS=1 so that a runner without Mesa fails. The
// same helpers as cmd/sengu-system/screenshot_test.go.
var update = flag.Bool("update", false, "rewrite the golden screenshots in testdata/")

const (
	pixelTol = 24
	pageTol  = 0.004
)

func TestMain(m *testing.M) {
	if os.Getenv("EGL_PLATFORM") == "" {
		os.Setenv("EGL_PLATFORM", "surfaceless")
	}
	os.Exit(m.Run())
}

func needGPU(t *testing.T) {
	t.Helper()
	if os.Getenv("SENGU_GUI_SKIP_SCREENSHOTS") == "1" {
		t.Skip("SENGU_GUI_SKIP_SCREENSHOTS=1")
	}
	probe, err := headless.NewWindow(8, 8)
	if err != nil {
		if os.Getenv("SENGU_GUI_REQUIRE_SCREENSHOTS") == "1" {
			t.Fatalf("no headless GPU context: %v", err)
		}
		t.Skipf("no headless GPU context (EGL with Mesa's surfaceless platform): %v", err)
	}
	probe.Release()
}

// testCatalog is a Flathub catalog with Scribus.
func testCatalog(t *testing.T) *flatpak.Catalog {
	t.Helper()
	const xml = `<components>
<component type="desktop-application"><id>net.scribus.Scribus</id><name>Scribus</name>
<summary>Desktop publishing</summary><bundle type="flatpak">app/net.scribus.Scribus/x86_64/stable</bundle></component>
</components>`
	c, err := flatpak.ParseCatalog(strings.NewReader(xml), t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	return c
}

// shot draws the harness's UI (after its frames) over the desktop
// stand-in, when floating.
func (h *harness) shot(t *testing.T) *image.RGBA {
	t.Helper()
	sz := image.Pt(windowW, windowH)
	win, err := headless.NewWindow(sz.X, sz.Y)
	if err != nil {
		t.Fatal(err)
	}
	defer win.Release()
	gtx := h.gtx()
	if h.u.transparent {
		// A warm dark desktop, as the mock-up's.
		st := clip.Rect{Max: sz}.Push(gtx.Ops)
		paint.LinearGradientOp{
			Stop1: f32.Pt(float32(sz.X), 0), Color1: color.NRGBA{R: 0x4a, G: 0x34, B: 0x18, A: 0xff},
			Stop2: f32.Pt(0, float32(sz.Y)), Color2: color.NRGBA{R: 0x0f, G: 0x0d, B: 0x0a, A: 0xff},
		}.Add(gtx.Ops)
		paint.PaintOp{}.Add(gtx.Ops)
		st.Pop()
	}
	h.u.Layout(gtx)
	h.r.Frame(&h.ops)
	if err := win.Frame(&h.ops); err != nil {
		t.Fatal(err)
	}
	img := image.NewRGBA(image.Rectangle{Max: sz})
	if err := win.Screenshot(img); err != nil {
		t.Fatal(err)
	}
	return img
}

func TestLauncherScreenshots(t *testing.T) {
	needGPU(t)
	recent := []string{"app:sengu-system.desktop", "app:firefox.desktop"}
	floating := func(live bool) *harness {
		ctl := newFakeControls()
		d := testData(live, ctl)
		d.Catalog = testCatalog(t)
		h := newHarness(t, d, ctl, recent...)
		h.u.transparent = true
		h.frames(2)
		return h
	}
	cases := []struct {
		name string
		make func() *harness
	}{
		{"launcher-empty", func() *harness { return floating(false) }},
		{"launcher-typed", func() *harness {
			h := floating(false)
			h.typeText("scr")
			return h
		}},
		{"launcher-toggle-result", func() *harness {
			h := floating(false)
			h.typeText("bluetooth")
			return h
		}},
		{"launcher-live", func() *harness { return floating(true) }},
		{"launcher-confirm", func() *harness {
			h := floating(false)
			h.typeText("power")
			h.selectID("action:Power/poweroff")
			h.press(key.NameReturn, 0)
			return h
		}},
		{"launcher-i3", func() *harness {
			h := floating(false)
			h.u.transparent = false
			h.frames(2)
			return h
		}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			h := c.make()
			compare(t, c.name, h.shot(t))
		})
	}
}

func compare(t *testing.T, name string, got *image.RGBA) {
	t.Helper()
	path := filepath.Join("testdata", name+".png")
	if *update {
		if err := writePNG(path, got); err != nil {
			t.Fatal(err)
		}
		return
	}
	f, err := os.Open(path)
	if err != nil {
		t.Fatalf("%v (run go test -update to make it)", err)
	}
	defer f.Close()
	want, err := png.Decode(f)
	if err != nil {
		t.Fatal(err)
	}
	if want.Bounds() != got.Bounds() {
		t.Fatalf("size %v, golden %v", got.Bounds(), want.Bounds())
	}
	diff := 0
	b := got.Bounds()
	for y := b.Min.Y; y < b.Max.Y; y++ {
		for x := b.Min.X; x < b.Max.X; x++ {
			r1, g1, b1, _ := got.At(x, y).RGBA()
			r2, g2, b2, _ := want.At(x, y).RGBA()
			if far(r1, r2) || far(g1, g2) || far(b1, b2) {
				diff++
			}
		}
	}
	if frac := float64(diff) / float64(b.Dx()*b.Dy()); frac > pageTol {
		out := filepath.Join(t.TempDir(), name+".png")
		_ = writePNG(out, got)
		t.Errorf("%.2f%% of the pixels differ from %s (limit %.2f%%); this run's image: %s", frac*100, path, pageTol*100, out)
	}
}

func far(a, b uint32) bool {
	a, b = a>>8, b>>8
	if a > b {
		return a-b > pixelTol
	}
	return b-a > pixelTol
}

func writePNG(path string, img image.Image) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	f, err := os.Create(path)
	if err != nil {
		return err
	}
	if err := (&png.Encoder{CompressionLevel: png.BestCompression}).Encode(f, img); err != nil {
		f.Close()
		return err
	}
	return f.Close()
}
