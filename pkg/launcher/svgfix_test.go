package launcher

import (
	"image"
	"strings"
	"testing"
)

// rgba is the 8-bit colour of img at x,y.
func rgba(img image.Image, x, y int) [4]uint8 {
	r, g, b, a := img.At(x, y).RGBA()
	return [4]uint8{uint8(r >> 8), uint8(g >> 8), uint8(b >> 8), uint8(a >> 8)}
}

func near(got, want [4]uint8, tol int) bool {
	for i := range got {
		d := int(got[i]) - int(want[i])
		if d < -tol || d > tol {
			return false
		}
	}
	return true
}

var (
	red  = [4]uint8{255, 0, 0, 255}
	none = [4]uint8{0, 0, 0, 0}
)

const svgOpen = `<svg xmlns="http://www.w3.org/2000/svg" xmlns:xlink="http://www.w3.org/1999/xlink" viewBox="0 0 10 10">`

// Each case is a construct real icon themes use (Sengu's own app icon,
// COSMIC's Conflux and hicolor icons) that oksvg draws wrong as it is.
func TestRenderSVGQuirks(t *testing.T) {
	cases := []struct {
		name string
		svg  string
		at   [][2]int // pixels of a 20 px render
		want [][4]uint8
	}{
		{"one-argument scale is uniform",
			`<g transform="translate(1 1) scale(0.5)"><path fill="#ff0000" d="M0 0H16V16H0Z"/></g>`,
			[][2]int{{3, 3}, {16, 16}, {19, 19}}, [][4]uint8{red, red, none}},
		{"gradient defined after its use",
			`<path fill="url(#g)" d="M0 0H10V10H0Z"/><defs><linearGradient id="g"><stop offset="0" stop-color="#ff0000"/><stop offset="1" stop-color="#ff0000"/></linearGradient></defs>`,
			[][2]int{{10, 10}}, [][4]uint8{red}},
		{"stop colour in a style attribute",
			`<defs><linearGradient id="g"><stop offset="0" style="stop-color:#ff0000;stop-opacity:1"/><stop offset="1" style="stop-color:#ff0000"/></linearGradient></defs><path fill="url(#g)" d="M0 0H10V10H0Z"/>`,
			[][2]int{{10, 10}}, [][4]uint8{red}},
		{"stops inherited through xlink:href",
			`<defs><linearGradient id="a"><stop offset="0" stop-color="#ff0000"/><stop offset="1" stop-color="#ff0000"/></linearGradient><linearGradient xlink:href="#a" id="b" x1="0" x2="10" y1="0" y2="0" gradientUnits="userSpaceOnUse"/></defs><path style="fill:url(#b)" d="M0 0H10V10H0Z"/>`,
			[][2]int{{10, 10}}, [][4]uint8{red}},
		{"arcs repeated without the command letter",
			`<path fill="#ff0000" d="M5 1a4 4 0 0 0-1 .1 4.1 4 20 0 0-.1.01A4 4 0 0 0 1 5 4 4 0 0 0 5 9a4 4 0 0 0 4-4 4 4 0 0 0-4-4Z"/>`,
			[][2]int{{10, 10}, {0, 0}, {19, 0}}, [][4]uint8{red, none, none}},
	}
	for _, c := range cases {
		img := renderSVG([]byte(svgOpen+c.svg+`</svg>`), 20)
		if img == nil {
			t.Errorf("%s: no image", c.name)
			continue
		}
		for i, p := range c.at {
			if got := rgba(img, p[0], p[1]); !near(got, c.want[i], 8) {
				t.Errorf("%s: pixel %v = %v, want %v", c.name, p, got, c.want[i])
			}
		}
	}
}

// A userSpaceOnUse gradient keeps its place in the icon at every size.
func TestRenderSVGUserSpaceGradientScales(t *testing.T) {
	svg := `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 64 64"><defs><linearGradient id="g" x1="0" y1="0" x2="64" y2="0" gradientUnits="userSpaceOnUse"><stop offset="0" stop-color="#ff0000"/><stop offset="1" stop-color="#0000ff"/></linearGradient></defs><path fill="url(#g)" d="M0 0H64V64H0Z"/></svg>`
	for _, px := range []int{16, 32, 48, 64} {
		img := renderSVG([]byte(svg), px)
		left, mid, right := rgba(img, 0, px/2), rgba(img, px/2, px/2), rgba(img, px-1, px/2)
		if left[0] < 200 || right[2] < 200 || mid[0] < 90 || mid[2] < 90 {
			t.Errorf("%d px: left %v mid %v right %v, want red to blue across the icon", px, left, mid, right)
		}
	}
}

func TestExplicitPath(t *testing.T) {
	for in, want := range map[string]string{
		"M1 2 3 4":                          "M1 2L3 4",
		"m1 2 3 4z":                         "m1 2l3 4z",
		"a1 1 0 0 0-2.483.178 1 1 0 01 5 5": "a1 1 0 0 0 -2.483 .178a1 1 0 0 1 5 5",
		"M0,0H10V10H0Z":                     "M0 0H10V10H0Z",
		"M1e2-1E-1L.5.5":                    "M1e2 -1E-1L.5 .5",
		"C1 2 3 4 5 6 7 8 9 10 11 12":       "C1 2 3 4 5 6C7 8 9 10 11 12",
	} {
		if got, ok := explicitPath(in); !ok || got != want {
			t.Errorf("explicitPath(%q) = %q, %v; want %q", in, got, ok, want)
		}
	}
	for _, bad := range []string{"1 2", "M1", "M1 2 L", "Mx y", "A1 1 0 2 0 3 3"} {
		if _, ok := explicitPath(bad); ok {
			t.Errorf("explicitPath(%q) ok, want refused", bad)
		}
	}
}

// Data the fixes cannot read comes through as it was.
func TestNormalizeSVGLeavesOtherSVGAlone(t *testing.T) {
	in := `<svg viewBox="0 0 4 4"><path d="M0 0 X 3 3" transform="scale(2 2)"/></svg>`
	if got := string(normalizeSVG([]byte(in))); got != in {
		t.Errorf("normalizeSVG changed %q to %q", in, got)
	}
	if got := string(normalizeSVG([]byte("not svg"))); !strings.Contains(got, "not svg") {
		t.Errorf("normalizeSVG(not svg) = %q", got)
	}
}
