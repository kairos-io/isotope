package launcher

import (
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

const testSVG = `<svg xmlns="http://www.w3.org/2000/svg" width="32" height="32" viewBox="0 0 32 32"><rect x="0" y="0" width="32" height="32" fill="#ff0000"/></svg>`

func iconWrite(t *testing.T, path, data string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(data), 0o644); err != nil {
		t.Fatal(err)
	}
}

func iconPNG(t *testing.T, path string, c color.Color, size int) {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, size, size))
	for y := 0; y < size; y++ {
		for x := 0; x < size; x++ {
			img.Set(x, y, c)
		}
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	f, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if err := png.Encode(f, img); err != nil {
		t.Fatal(err)
	}
}

// iconEnv builds a data dir with a theme "Fix" inheriting hicolor.
func iconEnv(t *testing.T) (*Icons, string) {
	t.Helper()
	root := t.TempDir()
	data := filepath.Join(root, "data")
	iconWrite(t, filepath.Join(data, "icons", "Fix", "index.theme"),
		"[Icon Theme]\nName=Fix\nInherits=hicolor\nDirectories=32x32/apps,scalable/apps\n\n"+
			"[32x32/apps]\nSize=32\nType=Fixed\n\n"+
			"[scalable/apps]\nSize=64\nType=Scalable\nMinSize=16\nMaxSize=512\n")
	iconWrite(t, filepath.Join(data, "icons", "hicolor", "index.theme"),
		"[Icon Theme]\nName=hicolor\nDirectories=48x48/apps\n\n[48x48/apps]\nSize=48\nType=Fixed\n")
	iconWrite(t, filepath.Join(root, "config", "glib-2.0", "settings", "keyfile"),
		"[org/gnome/desktop/interface]\nicon-theme='Fix'\n")
	env := map[string]string{
		"HOME":            filepath.Join(root, "home"),
		"XDG_DATA_HOME":   filepath.Join(root, "none"),
		"XDG_DATA_DIRS":   data,
		"XDG_CONFIG_HOME": filepath.Join(root, "config"),
		"XDG_CACHE_HOME":  filepath.Join(root, "cache"),
	}
	return NewIcons(func(k string) string { return env[k] }), root
}

func centre(img image.Image) color.NRGBA {
	b := img.Bounds()
	return color.NRGBAModel.Convert(img.At(b.Min.X+b.Dx()/2, b.Min.Y+b.Dy()/2)).(color.NRGBA)
}

func TestIconsThemeOrder(t *testing.T) {
	i, root := iconEnv(t)
	if i.themes[0] != "Fix" || i.themes[len(i.themes)-1] != "hicolor" {
		t.Fatalf("themes = %v", i.themes)
	}
	data := filepath.Join(root, "data", "icons")
	green := color.NRGBA{0, 255, 0, 255}
	blue := color.NRGBA{0, 0, 255, 255}
	iconPNG(t, filepath.Join(data, "Fix", "32x32", "apps", "both.png"), green, 32)
	iconPNG(t, filepath.Join(data, "hicolor", "48x48", "apps", "both.png"), blue, 48)
	iconPNG(t, filepath.Join(data, "hicolor", "48x48", "apps", "onlyhi.png"), blue, 48)

	img := i.Load("both", 32)
	if img == nil || centre(img) != green {
		t.Fatalf("theme PNG should win, got %v", img)
	}
	img = i.Load("onlyhi", 32)
	if img == nil || centre(img) != blue {
		t.Fatalf("hicolor fallback failed, got %v", img)
	}
}

func TestIconsSizePicksNearestAtLeast(t *testing.T) {
	i, root := iconEnv(t)
	data := filepath.Join(root, "data", "icons", "hicolor")
	iconWrite(t, filepath.Join(data, "index.theme"),
		"[Icon Theme]\nName=hicolor\nDirectories=16x16/apps,32x32/apps,64x64/apps\n\n"+
			"[16x16/apps]\nSize=16\nType=Fixed\n\n[32x32/apps]\nSize=32\nType=Fixed\n\n[64x64/apps]\nSize=64\nType=Fixed\n")
	iconPNG(t, filepath.Join(data, "16x16", "apps", "x.png"), color.White, 16)
	iconPNG(t, filepath.Join(data, "32x32", "apps", "x.png"), color.White, 32)
	iconPNG(t, filepath.Join(data, "64x64", "apps", "x.png"), color.White, 64)
	if got := i.Load("x", 24).Bounds().Dx(); got != 32 {
		t.Fatalf("px 24 got %d, want 32", got)
	}
	if got := i.Load("x", 100).Bounds().Dx(); got != 64 {
		t.Fatalf("px 100 got %d, want 64", got)
	}
}

func TestIconsSVG(t *testing.T) {
	i, root := iconEnv(t)
	iconWrite(t, filepath.Join(root, "data", "icons", "Fix", "scalable", "apps", "vec.svg"), testSVG)
	img := i.Load("vec", 64)
	if img == nil {
		t.Fatal("nil image")
	}
	if b := img.Bounds(); b.Dx() != 64 || b.Dy() != 64 {
		t.Fatalf("bounds %v", b)
	}
	if c := centre(img); c.A == 0 || c.R < 200 {
		t.Fatalf("centre pixel %v", c)
	}
}

func TestIconsCache(t *testing.T) {
	i, root := iconEnv(t)
	svg := filepath.Join(root, "data", "icons", "Fix", "scalable", "apps", "vec.svg")
	iconWrite(t, svg, testSVG)
	if i.Load("vec", 64) == nil {
		t.Fatal("nil")
	}
	files, _ := filepath.Glob(filepath.Join(i.cache, "*.png"))
	if len(files) != 1 {
		t.Fatalf("cache files = %v", files)
	}
	if st, _ := os.Stat(i.cache); st.Mode().Perm() != 0o700 {
		t.Fatalf("cache dir mode %v", st.Mode().Perm())
	}
	// A second load reads the cached PNG: swap its content for blue.
	blue := color.NRGBA{0, 0, 255, 255}
	iconPNG(t, files[0], blue, 64)
	if img := i.Load("vec", 64); img == nil || centre(img) != blue {
		t.Fatalf("second load did not read the cache: %v", img)
	}
	// Touching the SVG changes the key, so the stale PNG is not used.
	later := time.Now().Add(time.Hour)
	if err := os.Chtimes(svg, later, later); err != nil {
		t.Fatal(err)
	}
	if img := i.Load("vec", 64); img == nil || centre(img) == blue {
		t.Fatalf("touched SVG still served the stale cache: %v", img)
	}
	if files, _ = filepath.Glob(filepath.Join(i.cache, "*.png")); len(files) != 2 {
		t.Fatalf("cache files = %v", files)
	}
}

func TestIconsMissing(t *testing.T) {
	i, root := iconEnv(t)
	if i.Load("nope", 32) != nil {
		t.Fatal("missing theme icon should be nil")
	}
	if i.Load(filepath.Join(root, "absent.png"), 32) != nil {
		t.Fatal("missing path should be nil")
	}
	if i.Load("", 32) != nil || i.Load("x", 0) != nil {
		t.Fatal("empty name or size should be nil")
	}
}

func TestIconsAbsolutePathAndRefusals(t *testing.T) {
	i, root := iconEnv(t)
	p := filepath.Join(root, "abs.svg")
	iconWrite(t, p, testSVG)
	if i.Load(p, 48) == nil {
		t.Fatal("absolute SVG not loaded")
	}
	xpm := filepath.Join(root, "old.xpm")
	iconWrite(t, xpm, "/* XPM */")
	if i.Load(xpm, 48) != nil {
		t.Fatal("XPM must return nil")
	}
	big := filepath.Join(root, "big.svg")
	iconWrite(t, big, strings.Repeat(" ", maxSVGBytes+1)+testSVG)
	if i.Load(big, 48) != nil {
		t.Fatal("SVG over 1 MiB must return nil")
	}
	iconWrite(t, filepath.Join(root, "bad.svg"), "<svg><path d='M0 0 L'/")
	if i.Load(filepath.Join(root, "bad.svg"), 48) != nil {
		t.Fatal("broken SVG must return nil")
	}
}

func TestIconsConcurrent(t *testing.T) {
	i, root := iconEnv(t)
	iconWrite(t, filepath.Join(root, "data", "icons", "Fix", "scalable", "apps", "vec.svg"), testSVG)
	var wg sync.WaitGroup
	for n := 0; n < 16; n++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for _, px := range []int{24, 32, 48} {
				i.Load("vec", px)
				i.Load("missing", px)
			}
		}()
	}
	wg.Wait()
}

func TestIconsDefaultTheme(t *testing.T) {
	i := NewIcons(func(k string) string {
		if k == "HOME" {
			return t.TempDir()
		}
		return ""
	})
	if i.themes[0] != "Conflux" || i.themes[1] != "hicolor" {
		t.Fatalf("themes = %v", i.themes)
	}
}

func TestIconsThemeDirWithoutIndexTheme(t *testing.T) {
	i, root := iconEnv(t)
	// A second base, like Flatpak's exports: hicolor with no index.theme.
	flat := filepath.Join(root, "flat", "icons")
	i.dirs = append(i.dirs, flat)
	green := color.NRGBA{0, 255, 0, 255}
	iconPNG(t, filepath.Join(flat, "hicolor", "64x64", "apps", "org.fl.App.png"), green, 64)
	iconWrite(t, filepath.Join(flat, "hicolor", "scalable", "apps", "org.fl.Vec.svg"), testSVG)

	img := i.Load("org.fl.App", 64)
	if img == nil || centre(img) != green {
		t.Fatalf("PNG from an index.theme-less hicolor not found: %v", img)
	}
	img = i.Load("org.fl.Vec", 48)
	if img == nil || img.Bounds().Dx() != 48 || centre(img).R < 200 {
		t.Fatalf("SVG from an index.theme-less hicolor not found: %v", img)
	}
}

// An icon installed after the first lookup (an app installed from the
// launcher's own Flathub result) is found once Reset drops the indexes.
func TestIconsResetFindsNewIcon(t *testing.T) {
	i, root := iconEnv(t)
	if i.Load("org.new.App", 48) != nil {
		t.Fatal("icon found before it exists")
	}
	green := color.NRGBA{0, 255, 0, 255}
	iconPNG(t, filepath.Join(root, "data", "icons", "hicolor", "48x48", "apps", "org.new.App.png"), green, 48)
	if i.Load("org.new.App", 48) != nil {
		t.Fatal("the theme index was listed again without Reset")
	}
	i.Reset()
	img := i.Load("org.new.App", 48)
	if img == nil || centre(img) != green {
		t.Fatalf("new icon not found after Reset: %v", img)
	}
}
