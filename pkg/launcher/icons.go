package launcher

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"image"
	"image/png"
	"io"
	"math"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"

	"github.com/srwiley/oksvg"
	"github.com/srwiley/rasterx"
	xdraw "golang.org/x/image/draw"
)

// maxSVGBytes caps the SVG files the launcher parses: a hostile or huge
// file must not hang the window.
const maxSVGBytes = 1 << 20

// maxIconPx caps the size an SVG is rendered at.
const maxIconPx = 1024

// svgRenderVersion is part of the render cache key: a change to how SVGs
// are drawn (normalizeSVG, renderSVG) bumps it, so icons drawn the old way
// are not reused.
const svgRenderVersion = "2"

// Icons finds app icons by name in the freedesktop icon themes and loads
// them as images. It is safe for concurrent use. A theme's directories are
// listed once per Icons, so a Load after the first is a map lookup.
type Icons struct {
	themes []string // the user's theme, then hicolor
	dirs   []string // base icon directories, searched in order
	cache  string   // PNG cache of rendered SVGs

	pixmaps []string

	mu     sync.Mutex
	loaded map[string]*iconTheme
}

type iconSubdir struct {
	size, min, max, scale int
	scalable              bool
}

type iconFile struct {
	path string
	dir  iconSubdir
	svg  bool
}

type iconTheme struct {
	inherits []string
	files    map[string][]iconFile
}

// NewIcons reads the icon theme name once from GLib's keyfile settings
// (the file the session's gsettings backend writes), falling back to
// Conflux, which Sengu ships. cosmic-config's icon theme is not read: no
// helper exists for it yet.
func NewIcons(getenv func(string) string) *Icons {
	home := getenv("HOME")
	dataHome := getenv("XDG_DATA_HOME")
	if dataHome == "" && home != "" {
		dataHome = filepath.Join(home, ".local", "share")
	}
	cfgHome := getenv("XDG_CONFIG_HOME")
	if cfgHome == "" && home != "" {
		cfgHome = filepath.Join(home, ".config")
	}
	cacheHome := getenv("XDG_CACHE_HOME")
	if cacheHome == "" && home != "" {
		cacheHome = filepath.Join(home, ".cache")
	}

	i := &Icons{loaded: map[string]*iconTheme{}}
	theme := "Conflux"
	if cfgHome != "" {
		if t := keyfileIconTheme(filepath.Join(cfgHome, "glib-2.0", "settings", "keyfile")); t != "" {
			theme = t
		}
	}
	i.themes = []string{theme}
	if theme != "hicolor" {
		i.themes = append(i.themes, "hicolor")
	}

	seen := map[string]bool{}
	add := func(d string) {
		if d != "" && !seen[d] {
			seen[d] = true
			i.dirs = append(i.dirs, d)
		}
	}
	if dataHome != "" {
		add(filepath.Join(dataHome, "icons"))
	}
	xdgDirs := getenv("XDG_DATA_DIRS")
	if xdgDirs == "" {
		xdgDirs = "/usr/local/share:/usr/share"
	}
	for _, d := range filepath.SplitList(xdgDirs) {
		if d != "" {
			add(filepath.Join(d, "icons"))
		}
	}
	if home != "" {
		add(filepath.Join(home, ".icons"))
	}
	// Flatpak exports are in XDG_DATA_DIRS on a login session, but not on
	// every launcher start.
	if dataHome != "" {
		add(filepath.Join(dataHome, "flatpak", "exports", "share", "icons"))
	}
	add("/var/lib/flatpak/exports/share/icons")
	i.pixmaps = []string{"/usr/share/pixmaps"}
	if cacheHome != "" {
		i.cache = filepath.Join(cacheHome, "sengu", "launcher-icons")
	}
	return i
}

// keyfileIconTheme returns icon-theme from GLib's keyfile backend, or "".
func keyfileIconTheme(path string) string {
	b, err := os.ReadFile(path)
	if err != nil {
		return ""
	}
	group := ""
	for _, line := range strings.Split(string(b), "\n") {
		line = strings.TrimSpace(line)
		if strings.HasPrefix(line, "[") && strings.HasSuffix(line, "]") {
			group = line[1 : len(line)-1]
			continue
		}
		if group != "org/gnome/desktop/interface" {
			continue
		}
		k, v, ok := strings.Cut(line, "=")
		if !ok || strings.TrimSpace(k) != "icon-theme" {
			continue
		}
		v = strings.TrimSpace(v)
		v = strings.Trim(v, `'"`)
		return v
	}
	return ""
}

// Load returns the icon for name (an absolute path or a theme icon name)
// at about px pixels, or nil when there is none or it cannot be drawn.
func (i *Icons) Load(name string, px int) image.Image {
	if name == "" || px <= 0 {
		return nil
	}
	if px > maxIconPx {
		px = maxIconPx
	}
	if filepath.IsAbs(name) {
		return i.loadFile(name, px)
	}
	name = strings.TrimSuffix(strings.TrimSuffix(name, ".png"), ".svg")
	if strings.ContainsAny(name, "/\x00") {
		return nil
	}
	if f, ok := i.find(name, px); ok {
		return i.loadFile(f, px)
	}
	for _, d := range i.pixmaps {
		for _, ext := range []string{".png", ".svg"} {
			p := filepath.Join(d, name+ext)
			if st, err := os.Stat(p); err == nil && st.Mode().IsRegular() {
				if img := i.loadFile(p, px); img != nil {
					return img
				}
			}
		}
	}
	return nil
}

// Reset forgets the theme indexes, so the next Load lists the icon
// directories again: an app installed since (a Flatpak export) then finds
// its icon. Call it when the apps change; it does no I/O itself.
func (i *Icons) Reset() {
	i.mu.Lock()
	i.loaded = map[string]*iconTheme{}
	i.mu.Unlock()
}

func (i *Icons) find(name string, px int) (string, bool) {
	i.mu.Lock()
	defer i.mu.Unlock()
	visited := map[string]bool{}
	var walk func(theme string) (string, bool)
	walk = func(theme string) (string, bool) {
		if visited[theme] {
			return "", false
		}
		visited[theme] = true
		t := i.theme(theme)
		if best, ok := pickIcon(t.files[name], px); ok {
			return best, true
		}
		for _, p := range t.inherits {
			if f, ok := walk(p); ok {
				return f, true
			}
		}
		return "", false
	}
	for _, th := range i.themes {
		if f, ok := walk(th); ok {
			return f, true
		}
	}
	return "", false
}

// pickIcon chooses the file whose directory fits px best: an exact fit, else
// the nearest size at or above px, else the nearest below. SVG wins a tie.
func pickIcon(files []iconFile, px int) (string, bool) {
	best, bestScore := "", -1
	for _, f := range files {
		d := f.dir
		eff := d.size * d.scale
		var score int
		switch {
		case d.scalable && px >= d.min*d.scale && px <= d.max*d.scale:
			score = 0
		case d.scalable && px < d.min*d.scale:
			score = d.min*d.scale - px
		case d.scalable:
			score = 100000 + px - d.max*d.scale
		case eff == px:
			score = 0
		case eff > px:
			score = eff - px
		default:
			score = 100000 + px - eff
		}
		score *= 2
		if !f.svg {
			score++
		}
		if bestScore < 0 || score < bestScore {
			best, bestScore = f.path, score
		}
	}
	return best, bestScore >= 0
}

// theme indexes a theme once. The caller holds i.mu.
func (i *Icons) theme(name string) *iconTheme {
	if t, ok := i.loaded[name]; ok {
		return t
	}
	t := &iconTheme{files: map[string][]iconFile{}}
	i.loaded[name] = t
	if strings.ContainsAny(name, "/\x00") || name == "" || name == "." || name == ".." {
		return t
	}
	for _, base := range i.dirs {
		root := filepath.Join(base, name)
		b, err := os.ReadFile(filepath.Join(root, "index.theme"))
		if err != nil {
			// Flatpak's exported hicolor has no index.theme (it is built
			// with --ignore-theme-index): scan its standard app dirs.
			t.scanBare(root)
			continue
		}
		sections := parseIni(string(b))
		head := sections["Icon Theme"]
		if len(t.inherits) == 0 {
			for _, p := range strings.Split(head["Inherits"], ",") {
				if p = strings.TrimSpace(p); p != "" {
					t.inherits = append(t.inherits, p)
				}
			}
		}
		for _, d := range strings.Split(head["Directories"], ",") {
			d = strings.TrimSpace(d)
			if d == "" || strings.Contains(d, "..") {
				continue
			}
			sec, ok := sections[d]
			if !ok {
				continue
			}
			sd := iconSubdir{size: atoiOr(sec["Size"], 0), scale: atoiOr(sec["Scale"], 1)}
			if sd.size <= 0 || sd.scale <= 0 {
				continue
			}
			sd.min, sd.max = sd.size, sd.size
			switch sec["Type"] {
			case "Scalable":
				sd.scalable = true
				sd.min = atoiOr(sec["MinSize"], sd.size)
				sd.max = atoiOr(sec["MaxSize"], sd.size)
			case "Fixed":
			default: // Threshold
				th := atoiOr(sec["Threshold"], 2)
				sd.min, sd.max = sd.size-th, sd.size+th
				sd.scalable = true
			}
			t.scanDir(filepath.Join(root, d), sd)
		}
	}
	return t
}

// scanDir adds the PNG and SVG files of one icon directory. Files keep the
// order of the base dirs, so an earlier base wins a tie.
func (t *iconTheme) scanDir(dir string, sd iconSubdir) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return
	}
	for _, e := range entries {
		n := e.Name()
		ext := strings.ToLower(filepath.Ext(n))
		if ext != ".png" && ext != ".svg" {
			continue
		}
		icon := strings.TrimSuffix(n, filepath.Ext(n))
		t.files[icon] = append(t.files[icon], iconFile{
			path: filepath.Join(dir, n), dir: sd, svg: ext == ".svg",
		})
	}
}

// scanBare indexes a theme directory that has no index.theme from its
// <size>x<size>/apps and scalable/apps subdirectories.
func (t *iconTheme) scanBare(root string) {
	entries, err := os.ReadDir(root)
	if err != nil {
		return
	}
	for _, e := range entries {
		n := e.Name()
		if n == "scalable" {
			t.scanDir(filepath.Join(root, n, "apps"),
				iconSubdir{size: 64, min: 1, max: maxIconPx, scale: 1, scalable: true})
			continue
		}
		w, h, ok := strings.Cut(n, "x")
		size, err1 := strconv.Atoi(w)
		if !ok || err1 != nil || w != h || size <= 0 {
			continue
		}
		t.scanDir(filepath.Join(root, n, "apps"), iconSubdir{size: size, min: size, max: size, scale: 1})
	}
}

func atoiOr(s string, def int) int {
	if n, err := strconv.Atoi(strings.TrimSpace(s)); err == nil {
		return n
	}
	return def
}

func parseIni(s string) map[string]map[string]string {
	out := map[string]map[string]string{}
	var cur map[string]string
	for _, line := range strings.Split(s, "\n") {
		line = strings.TrimSpace(line)
		if line == "" || line[0] == '#' {
			continue
		}
		if line[0] == '[' && line[len(line)-1] == ']' {
			cur = map[string]string{}
			out[line[1:len(line)-1]] = cur
			continue
		}
		if k, v, ok := strings.Cut(line, "="); ok && cur != nil {
			cur[strings.TrimSpace(k)] = strings.TrimSpace(v)
		}
	}
	return out
}

func (i *Icons) loadFile(path string, px int) image.Image {
	st, err := os.Stat(path)
	if err != nil || !st.Mode().IsRegular() {
		return nil
	}
	switch strings.ToLower(filepath.Ext(path)) {
	case ".png":
		f, err := os.Open(path)
		if err != nil {
			return nil
		}
		defer f.Close()
		img, err := png.Decode(io.LimitReader(f, 32<<20))
		if err != nil {
			return nil
		}
		return img
	case ".svg":
		return i.loadSVG(path, st, px)
	}
	return nil // XPM and anything else
}

func (i *Icons) loadSVG(path string, st os.FileInfo, px int) image.Image {
	if st.Size() > maxSVGBytes {
		return nil
	}
	var cached string
	if i.cache != "" {
		h := sha256.New()
		h.Write([]byte(svgRenderVersion + "\x00" + path + "\x00" + strconv.FormatInt(st.ModTime().UnixNano(), 10) +
			"\x00" + strconv.FormatInt(st.Size(), 10) + "\x00" + strconv.Itoa(px)))
		cached = filepath.Join(i.cache, hex.EncodeToString(h.Sum(nil))+".png")
		if f, err := os.Open(cached); err == nil {
			img, err := png.Decode(io.LimitReader(f, 32<<20))
			f.Close()
			if err == nil {
				return img
			}
		}
	}
	b, err := os.ReadFile(path)
	if err != nil || len(b) > maxSVGBytes {
		return nil
	}
	img := renderSVG(b, px)
	if img == nil {
		return nil
	}
	if cached != "" {
		writePNGAtomic(cached, img)
	}
	return img
}

// renderSVG draws b into a px by px image, keeping the aspect ratio. A
// parser panic gives nil.
func renderSVG(b []byte, px int) (out image.Image) {
	defer func() {
		if recover() != nil {
			out = nil
		}
	}()
	icon, err := oksvg.ReadIconStream(bytes.NewReader(normalizeSVG(b)), oksvg.WarnErrorMode)
	if err != nil || icon == nil {
		return nil
	}
	vw, vh := icon.ViewBox.W, icon.ViewBox.H
	if vw <= 0 || vh <= 0 {
		return nil
	}
	// oksvg places a userSpaceOnUse gradient right only when it draws at
	// the icon's own size (it leaves out the scale to the target). So an
	// icon whose own size is at least px, up to maxIconPx, is drawn at
	// that size and scaled down.
	n := px
	if m := int(math.Ceil(max(vw, vh))); m > px && m <= maxIconPx {
		n = m
	}
	scale := min(float64(n)/vw, float64(n)/vh)
	w, h := vw*scale, vh*scale
	icon.SetTarget((float64(n)-w)/2, (float64(n)-h)/2, w, h)
	rgba := image.NewRGBA(image.Rect(0, 0, n, n))
	sc := rasterx.NewScannerGV(n, n, rgba, rgba.Bounds())
	icon.Draw(rasterx.NewDasher(n, n, sc), 1)
	if n == px {
		return rgba
	}
	small := image.NewRGBA(image.Rect(0, 0, px, px))
	xdraw.CatmullRom.Scale(small, small.Bounds(), rgba, rgba.Bounds(), xdraw.Src, nil)
	return small
}

func writePNGAtomic(path string, img image.Image) {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return
	}
	tmp, err := os.CreateTemp(dir, ".tmp-*")
	if err != nil {
		return
	}
	name := tmp.Name()
	if err := png.Encode(tmp, img); err != nil {
		tmp.Close()
		os.Remove(name)
		return
	}
	if err := tmp.Close(); err != nil {
		os.Remove(name)
		return
	}
	if err := os.Rename(name, path); err != nil {
		os.Remove(name)
	}
}
