package main

import (
	"context"
	"errors"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/paint"
	"gioui.org/widget"

	"github.com/kairos-io/sengu/pkg/cosmicconfig"
	"github.com/kairos-io/sengu/pkg/cosmiclayout"
	"github.com/kairos-io/sengu/pkg/guikit"
	"github.com/kairos-io/sengu/pkg/i18n"
)

func init() { pageMakers[PageLook] = func(u *UI) pageView { return &lookPage{u: u} } }

// cosmicSystemDir is where COSMIC keeps the system's defaults of its
// cosmic-config keys. A variable for the tests.
var cosmicSystemDir = "/usr/share/cosmic"

// dockContext is the dock's cosmic-config: the user's file under
// ~/.config/cosmic, else the system default.
func dockContext(home string) cosmicconfig.Context {
	return cosmicconfig.Context{Name: dockConfig, Version: "v1", Home: home,
		SystemDirs: []string{cosmicSystemDir}}
}

const dockConfig = "com.system76.CosmicPanel.Dock"

// styleIgnores are the dock keys this page sets on its own: tuning, not
// style, so they do not decide which style is in use.
var styleIgnores = map[string][]string{dockConfig: {"autohide", "size"}}

// lookOffCosmic is the page's body outside COSMIC: every setting on it is
// COSMIC's.
var lookOffCosmic = i18n.Mark("Look & feel settings are for the COSMIC desktop.")

// lookOption is one card of a dock setting: the RON value the page writes
// and its label.
type lookOption struct{ ID, Name string }

// dockHide are the dock's autohide values, dockSizes its sizes. COSMIC also
// knows XS, XL and a custom size: then no size card is picked.
var (
	dockHide = []lookOption{
		{"Never", i18n.Mark("Never")},
		{"OnOverlap", i18n.Mark("When a window covers it")},
		{"Always", i18n.Mark("Always")},
	}
	dockSizes = []lookOption{
		{"S", i18n.Mark("Small")},
		{"M", i18n.Mark("Medium")},
		{"L", i18n.Mark("Large")},
	}
)

const effectsConfig = "io.kairos.Sengu.Effects"

// effectsContext is the window effects' cosmic-config, which the patched
// cosmic-comp watches: the user's file under ~/.config/cosmic, else the
// system default.
func effectsContext(home string) cosmicconfig.Context {
	return cosmicconfig.Context{Name: effectsConfig, Version: "v1", Home: home,
		SystemDirs: []string{cosmicSystemDir}}
}

// effectsUserDir is where the user's effect keys are. The page never
// removes it: cosmic-comp watches it, and a watch on a removed directory
// sees no more changes.
func effectsUserDir(home string) string {
	return filepath.Join(home, ".config", "cosmic", effectsConfig, "v1")
}

// effectDefaults are the effect keys and the values the page shows when
// neither the user nor the system has the key: the image's defaults.
var effectDefaults = map[string]string{
	"enabled": "true", "speed": "Normal",
	"open": "ZoomFromIcon", "close": "ShrinkFade", "minimize": "Genie", "maximize": "Spring",
	"wobbly": "false", "wobbly_stiffness": "0.5",
	"magnify": "false", "magnify_size": "1.6",
	"launch_bounce": "true", "launch_cursor": "true",
}

// The cards of the effect settings. Stiffness and the magnified size are
// numbers in the config; the page offers three of each.
var (
	effSpeeds = []lookOption{
		{"Fast", i18n.Mark("Fast")},
		{"Normal", i18n.Mark("Normal")},
		{"Slow", i18n.Mark("Slow")},
	}
	effOpen = []lookOption{
		{"ZoomFromIcon", i18n.Mark("Grow from the app icon")},
		{"Fade", i18n.Mark("Fade")},
		{"None", i18n.Mark("None")},
	}
	effClose = []lookOption{
		{"ShrinkFade", i18n.Mark("Shrink and fade")},
		{"Fade", i18n.Mark("Fade")},
		{"Burn", i18n.Mark("Burn")},
		{"None", i18n.Mark("None")},
	}
	effMinimize = []lookOption{
		{"Genie", i18n.Mark("Genie")},
		{"Scale", i18n.Mark("Scale")},
		{"None", i18n.Mark("None")},
	}
	effMaximize = []lookOption{
		{"Spring", i18n.Mark("Spring")},
		{"Linear", i18n.Mark("Linear")},
	}
	effStiffness = []lookOption{
		{"0.25", i18n.Mark("Soft")},
		{"0.5", i18n.Mark("Medium")},
		{"0.75", i18n.Mark("Firm")},
	}
	effMagnify = []lookOption{
		{"1.3", i18n.Mark("Small")},
		{"1.6", i18n.Mark("Medium")},
		{"2.0", i18n.Mark("Large")},
	}
)

// sameValue tells whether two RON values are the same: the same text, or
// the same number (0.5 and 0.50).
func sameValue(a, b string) bool {
	a, b = strings.TrimSpace(a), strings.TrimSpace(b)
	if a == b {
		return true
	}
	x, ok1 := cosmicconfig.Float(a)
	y, ok2 := cosmicconfig.Float(b)
	return ok1 && ok2 && x == y
}

// effectChoices are the values cosmic-comp accepts for each effect key
// that is not a number: a value outside them does not parse there, and
// cosmic-comp uses the key's default.
var effectChoices = map[string][]string{
	"enabled": {"true", "false"}, "wobbly": {"true", "false"}, "magnify": {"true", "false"},
	"launch_bounce": {"true", "false"}, "launch_cursor": {"true", "false"},
	"speed":    {"Fast", "Normal", "Slow"},
	"open":     {"ZoomFromIcon", "Fade", "None"},
	"close":    {"ShrinkFade", "Fade", "Burn", "None"},
	"minimize": {"Genie", "Scale", "None"},
	"maximize": {"Spring", "Linear"},
}

// validEffect tells whether cosmic-comp can read v as key's value: one of
// its choices, or a number for the numeric keys.
func validEffect(key, v string) bool {
	if opts, ok := effectChoices[key]; ok {
		for _, o := range opts {
			if v == o {
				return true
			}
		}
		return false
	}
	_, ok := cosmicconfig.Float(v)
	return ok
}

// readEffects is every effect key's value: the user's, else the system's,
// else the page's default. A value cosmic-comp cannot read (enabled =
// yes) shows the default, which is what cosmic-comp then uses.
func readEffects(home string) map[string]string {
	c := effectsContext(home)
	out := make(map[string]string, len(effectDefaults))
	for k, def := range effectDefaults {
		out[k] = def
		if raw, _, err := c.Read(k); err == nil && validEffect(k, strings.TrimSpace(raw)) {
			out[k] = strings.TrimSpace(raw)
		}
	}
	return out
}

func ronBool(b bool) string {
	if b {
		return "true"
	}
	return "false"
}

// execRunner runs a command for cosmiclayout.ApplyLayout.
type execRunner struct{}

func (execRunner) Run(ctx context.Context, name string, args ...string) ([]byte, error) {
	return exec.CommandContext(ctx, name, args...).Output()
}

// lookPage: the dock and the panel of COSMIC (the style, which is one of
// the panel layouts Sengu Welcome offers, the dock's hiding and its
// size), written to the user's own cosmic-config files, which cosmic-panel
// follows live, and the window effects, Sengu's own cosmic-config, which
// the patched cosmic-comp follows live. Only on COSMIC.
type lookPage struct {
	u    *UI
	list widget.List

	change   widget.Clickable
	styles   []widget.Clickable // the picker's rows
	picked   int                // the picker's choice
	hide     [3]widget.Clickable
	size     [3]widget.Clickable
	settings widget.Clickable

	// WINDOW EFFECTS.
	effToggle  widget.Clickable
	effSpeed   [3]widget.Clickable
	effOpen    [3]widget.Clickable
	effClose   [4]widget.Clickable
	effMin     [3]widget.Clickable
	effMax     [2]widget.Clickable
	wobToggle  widget.Clickable
	stiff      [3]widget.Clickable
	magToggle  widget.Clickable
	magSize    [3]widget.Clickable
	effRestore widget.Clickable

	// The launch feedback: the dock icon's bounce and the busy pointer.
	bounceToggle widget.Clickable
	busyToggle   widget.Clickable

	// Under u.mu.
	loaded   bool
	layouts  []cosmiclayout.Layout
	current  string            // the layout the user's config matches, "" for Custom
	autohide string            // the dock's autohide value, "" when it cannot be read
	dockSize string            // the dock's size value, likewise
	hasDock  bool              // the style in use has a dock (hasDock)
	effects  map[string]string // every effect key's value (readEffects)
	readErr  string
	busy     bool
}

func (p *lookPage) Footer() (leading, trailing []guikit.Action) { return nil, nil }

func (p *lookPage) Shown() {
	if p.u.hooks.Cosmic {
		p.reload(nil)
	}
}

// offCosmic is the page's text outside COSMIC, "" on COSMIC.
func (p *lookPage) offCosmic() string {
	if p.u.hooks.Cosmic {
		return ""
	}
	return i18n.T(lookOffCosmic)
}

func (p *lookPage) home() string {
	if h := p.u.hooks.Home; h != "" {
		return h
	}
	h, _ := os.UserHomeDir()
	return h
}

func (p *lookPage) layoutsDir() string {
	if d := p.u.hooks.LayoutsDir; d != "" {
		return d
	}
	return cosmiclayout.Dir
}

func (p *lookPage) runner() cosmiclayout.Runner {
	if r := p.u.hooks.Runner; r != nil {
		return r
	}
	return execRunner{}
}

// dockValue is key's RON identifier, "" when it is not one or cannot be
// read. autohide also has a legacy form, which cosmic-initial-setup's
// layouts still ship: None, read by cosmic-panel as Never, and
// Some((wait_time: ...)), read as OnOverlap (cosmic-panel-config's
// AutoHide deserializer); the page shows the card cosmic-panel acts on.
func dockValue(c cosmicconfig.Context, key string) string {
	raw, _, err := c.Read(key)
	if err != nil {
		return ""
	}
	if key == "autohide" {
		if v := legacyAutohide(raw); v != "" {
			return v
		}
	}
	v, _ := cosmicconfig.Ident(raw)
	return v
}

// legacyAutohide is the autohide value cosmic-panel reads from the legacy
// Option form, "" when raw is not that form.
func legacyAutohide(raw string) string {
	s := strings.TrimSpace(raw)
	switch {
	case s == "None":
		return "Never"
	case strings.HasPrefix(s, "Some(") && strings.HasSuffix(s, ")"):
		return "OnOverlap"
	}
	return ""
}

// panelContext is the panels' cosmic-config, whose entries key lists
// the panels cosmic-panel starts.
func panelContext(home string) cosmicconfig.Context {
	return cosmicconfig.Context{Name: "com.system76.CosmicPanel", Version: "v1", Home: home,
		SystemDirs: []string{cosmicSystemDir}}
}

// hasDock tells whether the style in use has a dock: entries (the user's,
// else the system's) names "Dock". When entries cannot be read, it says
// yes, as cosmic-panel's default list has the dock.
func hasDock(home string) bool {
	raw, _, err := panelContext(home).Read("entries")
	if err != nil {
		return true
	}
	return strings.Contains(raw, `"Dock"`)
}

// reload reads the layouts and the dock's settings off the UI goroutine,
// after job (when not nil) ran there, and ends a busy state.
func (p *lookPage) reload(job func()) {
	u := p.u
	home, dir := p.home(), p.layoutsDir()
	u.async(func() {
		if job != nil {
			job()
		}
		ls, err := cosmiclayout.Layouts(dir)
		cur := cosmiclayout.CurrentLayoutIgnoring(home, ls, styleIgnores)
		c := dockContext(home)
		ah, sz := dockValue(c, "autohide"), dockValue(c, "size")
		dock := hasDock(home)
		eff := readEffects(home)
		u.mu.Lock()
		p.loaded, p.busy = true, false
		p.layouts, p.current, p.autohide, p.dockSize = ls, cur, ah, sz
		p.hasDock = dock
		p.effects = eff
		p.readErr = ""
		if err != nil && !errors.Is(err, fs.ErrNotExist) {
			p.readErr = i18n.Tf("Could not read the panel styles: %v", err)
		}
		u.mu.Unlock()
	})
}

func (p *lookPage) isBusy() bool {
	p.u.mu.Lock()
	defer p.u.mu.Unlock()
	return p.busy
}

func indexOf(opts []lookOption, id string) int {
	for i, o := range opts {
		if o.ID == id {
			return i
		}
	}
	return -1
}

// hideIndex and sizeIndex are the picked cards, -1 for none.
func (p *lookPage) hideIndex() int {
	p.u.mu.Lock()
	defer p.u.mu.Unlock()
	return indexOf(dockHide, p.autohide)
}

func (p *lookPage) sizeIndex() int {
	p.u.mu.Lock()
	defer p.u.mu.Unlock()
	return indexOf(dockSizes, p.dockSize)
}

// styleIndex is the layout in use, -1 for Custom (or none read yet).
func (p *lookPage) styleIndex() int {
	p.u.mu.Lock()
	defer p.u.mu.Unlock()
	for i, l := range p.layouts {
		if l.ID == p.current && p.current != "" {
			return i
		}
	}
	return -1
}

// styleName is the style in use: its layout's name, "Custom" when the
// user's panel matches none.
func (p *lookPage) styleName() string {
	p.u.mu.Lock()
	defer p.u.mu.Unlock()
	for _, l := range p.layouts {
		if p.current != "" && l.ID == p.current {
			return l.Name
		}
	}
	return i18n.T("Custom")
}

// styleNames are the picker's rows: every layout, Sengu first (its
// layout.kdl id is the lowest).
func (p *lookPage) styleNames() []string {
	p.u.mu.Lock()
	defer p.u.mu.Unlock()
	var out []string
	for _, l := range p.layouts {
		out = append(out, l.Name)
	}
	return out
}

// dockShown tells whether the style in use has a dock, so Hide the dock
// and Dock size have something to change.
func (p *lookPage) dockShown() bool {
	p.u.mu.Lock()
	defer p.u.mu.Unlock()
	return p.hasDock
}

// sizeNote is the line under Dock size when COSMIC Settings set a size
// the page does not offer (XS, XL, a number), else "".
func (p *lookPage) sizeNote() string {
	p.u.mu.Lock()
	defer p.u.mu.Unlock()
	if !p.loaded || indexOf(dockSizes, p.dockSize) >= 0 {
		return ""
	}
	return i18n.T("Set to another size in COSMIC Settings.")
}

func (p *lookPage) Update(gtx layout.Context) {
	u := p.u
	if !u.hooks.Cosmic {
		return
	}
	if p.change.Clicked(gtx) {
		p.openPicker()
	}
	dock := p.dockShown()
	for i, o := range dockHide {
		if p.hide[i].Clicked(gtx) && dock {
			p.setDock("autohide", o.ID)
		}
	}
	for i, o := range dockSizes {
		if p.size[i].Clicked(gtx) && dock {
			p.setDock("size", o.ID)
		}
	}
	if p.settings.Clicked(gtx) {
		if err := u.hooks.Start("cosmic-settings", "dock"); err != nil {
			u.tell(i18n.T("Cannot open COSMIC Settings"), err.Error())
		}
	}
	p.updateEffects(gtx)
}

// updateEffects handles WINDOW EFFECTS' clicks. With the effects off, the
// effect rows ignore theirs (each click is still taken, so it does not
// fire later); the busy pointer and the dock's rows do not depend on them.
func (p *lookPage) updateEffects(gtx layout.Context) {
	on := p.effectsOn()
	if p.effToggle.Clicked(gtx) {
		p.setEffect("enabled", ronBool(!on))
	}
	choose := func(clicks []widget.Clickable, key string, opts []lookOption, enabled bool) {
		for i, o := range opts {
			if clicks[i].Clicked(gtx) && enabled {
				p.setEffect(key, o.ID)
			}
		}
	}
	choose(p.effSpeed[:], "speed", effSpeeds, on)
	choose(p.effOpen[:], "open", effOpen, on)
	choose(p.effClose[:], "close", effClose, on)
	choose(p.effMin[:], "minimize", effMinimize, on)
	choose(p.effMax[:], "maximize", effMaximize, on)
	if p.wobToggle.Clicked(gtx) && on {
		p.setEffect("wobbly", ronBool(!p.effectBool("wobbly")))
	}
	choose(p.stiff[:], "wobbly_stiffness", effStiffness, on)
	if p.magToggle.Clicked(gtx) {
		p.setEffect("magnify", ronBool(!p.effectBool("magnify")))
	}
	choose(p.magSize[:], "magnify_size", effMagnify, true)
	if p.bounceToggle.Clicked(gtx) {
		p.setEffect("launch_bounce", ronBool(!p.effectBool("launch_bounce")))
	}
	if p.busyToggle.Clicked(gtx) {
		p.setEffect("launch_cursor", ronBool(!p.effectBool("launch_cursor")))
	}
	if p.effRestore.Clicked(gtx) {
		p.restoreEffects()
	}
}

// effectValue is key's value as read, the default before the first read.
func (p *lookPage) effectValue(key string) string {
	p.u.mu.Lock()
	defer p.u.mu.Unlock()
	if v, ok := p.effects[key]; ok {
		return v
	}
	return effectDefaults[key]
}

// effectBool is a bool key; a value that is not a bool is false.
func (p *lookPage) effectBool(key string) bool {
	v, _ := cosmicconfig.Bool(p.effectValue(key))
	return v
}

// effectsOn tells whether the window effects are on.
func (p *lookPage) effectsOn() bool { return p.effectBool("enabled") }

// effectIndex is key's picked card among opts, -1 for none (a value the
// page does not offer).
func (p *lookPage) effectIndex(key string, opts []lookOption) int {
	v := p.effectValue(key)
	for i, o := range opts {
		if sameValue(v, o.ID) {
			return i
		}
	}
	return -1
}

// setEffect sets key to value, unless it is the value already: it writes
// only that file, or removes the user's key when value is the system
// default.
func (p *lookPage) setEffect(key, value string) {
	u := p.u
	u.mu.Lock()
	if p.busy || !p.loaded || sameValue(p.effects[key], value) {
		u.mu.Unlock()
		return
	}
	p.busy = true
	u.mu.Unlock()
	home := p.home()
	p.reload(func() {
		if err := writeKey(effectsContext(home), key, value); err != nil {
			u.tell(i18n.T("Cannot change the window effects"), err.Error())
		}
	})
}

// restoreEffects removes every user file of the effects, so the system's
// defaults show again. It keeps the directory (see effectsUserDir).
func (p *lookPage) restoreEffects() {
	u := p.u
	u.mu.Lock()
	if p.busy || !p.loaded {
		u.mu.Unlock()
		return
	}
	p.busy = true
	u.mu.Unlock()
	dir := effectsUserDir(p.home())
	p.reload(func() {
		es, err := os.ReadDir(dir)
		if err != nil && !errors.Is(err, fs.ErrNotExist) {
			u.tell(i18n.T("Cannot restore the defaults"), err.Error())
			return
		}
		for _, e := range es {
			if e.IsDir() {
				continue
			}
			if err := os.Remove(filepath.Join(dir, e.Name())); err != nil && !errors.Is(err, fs.ErrNotExist) {
				u.tell(i18n.T("Cannot restore the defaults"), err.Error())
				return
			}
		}
	})
}

// openPicker lists the styles in a dialog, the one in use picked (the
// first when Custom); Apply chooses the row picked.
func (p *lookPage) openPicker() {
	u := p.u
	u.mu.Lock()
	n, busy := len(p.layouts), p.busy
	p.picked = 0
	for i, l := range p.layouts {
		if p.current != "" && l.ID == p.current {
			p.picked = i
		}
	}
	u.mu.Unlock()
	if n == 0 || busy {
		return
	}
	p.styles = make([]widget.Clickable, n)
	u.askForm(i18n.T("Choose a style"), i18n.T("The style sets where the dock and the panel are and how they look."), p.pickerForm, 1,
		choice{Label: i18n.T("Cancel"), Kind: guikit.ButtonSecondary},
		choice{Label: i18n.T("Apply"), Kind: guikit.ButtonPrimary, Do: func() { p.chooseStyle(p.picked) }})
}

// pickerForm is the picker's rows: a radio and the style's name.
func (p *lookPage) pickerForm(gtx layout.Context) layout.Dimensions {
	u := p.u
	names := p.styleNames()
	for i := range p.styles {
		if p.styles[i].Clicked(gtx) {
			p.picked = i
		}
	}
	var c col
	for i, n := range names {
		if i >= len(p.styles) {
			break
		}
		if i > 0 {
			c.gap(6)
		}
		c.add(func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints.Min.X = gtx.Constraints.Max.X
			return u.Card(gtx, &p.styles[i], p.picked == i, layout.Inset{Top: 10, Bottom: 10, Left: 12, Right: 12}, func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
					layout.Rigid(func(gtx layout.Context) layout.Dimensions { return u.Radio(gtx, p.picked == i) }),
					layout.Rigid(layout.Spacer{Width: 10}.Layout),
					layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
						return u.Label(gtx, guikit.StBody, u.Colors().Text, n)
					}),
				)
			})
		})
	}
	return c.layout(gtx)
}

// setDock sets the dock's key to value, unless it is the value already:
// it writes only that file, or removes the user's key when value is the
// system default.
func (p *lookPage) setDock(key, value string) {
	u := p.u
	u.mu.Lock()
	cur := p.autohide
	if key == "size" {
		cur = p.dockSize
	}
	if p.busy || !p.loaded || cur == value {
		u.mu.Unlock()
		return
	}
	p.busy = true
	u.mu.Unlock()
	home := p.home()
	p.reload(func() {
		if err := writeDock(home, key, value); err != nil {
			u.tell(i18n.T("Cannot change the dock"), err.Error())
		}
	})
}

// writeDock writes the dock's key, or removes the user's key when value is
// the system default.
func writeDock(home, key, value string) error {
	return writeKey(dockContext(home), key, value)
}

// writeKey writes c's key, or removes the user's key when value is the
// system default. It never removes a directory: cosmic-panel and
// cosmic-comp watch the user's directory of their config from the start,
// and a watch on a removed directory sees no more changes until the next
// login.
func writeKey(c cosmicconfig.Context, key, value string) error {
	def, err := os.ReadFile(filepath.Join(cosmicSystemDir, c.Name, c.Version, key))
	if err != nil || !sameValue(string(def), value) {
		return c.Write(key, value)
	}
	return c.Remove(key)
}

// chooseStyle applies layout i. When the user's config matches no layout
// (Custom), it asks first: the layout replaces the dock's and the panel's
// settings.
func (p *lookPage) chooseStyle(i int) {
	u := p.u
	u.mu.Lock()
	if p.busy || i >= len(p.layouts) {
		u.mu.Unlock()
		return
	}
	l, cur := p.layouts[i], p.current
	u.mu.Unlock()
	if l.ID == cur {
		return
	}
	if cur != "" {
		p.apply(l)
		return
	}
	u.ask(i18n.T("Replace your panel settings?"),
		i18n.Tf("The dock and the top panel go back to the %s style. Their current settings are replaced.", l.Name),
		choice{Label: i18n.T("Cancel"), Kind: guikit.ButtonSecondary},
		choice{Label: i18n.T("Replace"), Kind: guikit.ButtonPrimary, Do: func() { p.apply(l) }})
}

func (p *lookPage) apply(l cosmiclayout.Layout) {
	u := p.u
	u.mu.Lock()
	if p.busy {
		u.mu.Unlock()
		return
	}
	p.busy = true
	u.mu.Unlock()
	home, r := p.home(), p.runner()
	p.reload(func() {
		if err := cosmiclayout.ApplyLayout(r, home, l); err != nil {
			u.tell(i18n.T("Cannot change the style"), err.Error())
		}
	})
}

func (p *lookPage) Body(gtx layout.Context) layout.Dimensions {
	u := p.u
	return u.scrolled(gtx, &p.list, func(gtx layout.Context) layout.Dimensions {
		var c col
		c.add(u.Heading(i18n.T("Look & feel"), i18n.T("How the dock, the panel and windows look and move.")))
		c.gap(24)
		if t := p.offCosmic(); t != "" {
			c.add(u.para(t))
			return c.layout(gtx)
		}
		p.dockSection(&c)
		p.effectsSection(&c)
		return c.layout(gtx)
	})
}

// cards is a row of choice cards, one per title, card i picked when
// on == i, all as tall as the tallest (a title that wraps): a first pass,
// disabled and thrown away, measures them. A card with no sub line has
// only its title.
func (p *lookPage) cards(clicks []widget.Clickable, titles, subs []string, on int, disabled bool) layout.Widget {
	u := p.u
	pal := u.Colors()
	row := func(gtx layout.Context, minH int, tallest *int) layout.Dimensions {
		var kids []layout.FlexChild
		for i := range titles {
			if i > 0 {
				kids = append(kids, layout.Rigid(layout.Spacer{Width: 10}.Layout))
			}
			kids = append(kids, layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
				c := &widget.Clickable{}
				if i < len(clicks) && minH >= 0 {
					c = &clicks[i]
				}
				gtx.Constraints.Min.X = gtx.Constraints.Max.X
				return u.Card(gtx, c, i == on, layout.Inset{Top: 14, Bottom: 14, Left: 16, Right: 16}, func(gtx layout.Context) layout.Dimensions {
					d := layout.Flex{}.Layout(gtx,
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							return layout.Inset{Top: 1}.Layout(gtx, func(gtx layout.Context) layout.Dimensions { return u.Radio(gtx, i == on) })
						}),
						layout.Rigid(layout.Spacer{Width: 12}.Layout),
						layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
							var c col
							c.add(func(gtx layout.Context) layout.Dimensions { return u.Label(gtx, guikit.StCard, pal.Text, titles[i]) })
							if subs[i] != "" {
								c.gap(4)
								c.add(func(gtx layout.Context) layout.Dimensions { return u.Label(gtx, guikit.StSmall, pal.Dim, subs[i]) })
							}
							return c.layout(gtx)
						}),
					)
					d.Size.Y = max(d.Size.Y, minH)
					*tallest = max(*tallest, d.Size.Y)
					return d
				})
			}))
		}
		return layout.Flex{}.Layout(gtx, kids...)
	}
	return func(gtx layout.Context) layout.Dimensions {
		tallest := 0
		m := op.Record(gtx.Ops)
		row(gtx.Disabled(), -1, &tallest)
		m.Stop()
		if disabled {
			gtx = gtx.Disabled()
		}
		return row(gtx, tallest, &tallest)
	}
}

// label is a setting's name above its cards.
func (p *lookPage) label(txt string) layout.Widget {
	u := p.u
	return func(gtx layout.Context) layout.Dimensions {
		return u.Label(gtx, guikit.StSmall600, u.Colors().Dim, txt)
	}
}

// dockSection is DOCK AND PANEL: Style, Hide the dock, Dock size and the
// link to COSMIC Settings.
func (p *lookPage) dockSection(c *col) {
	u := p.u
	u.mu.Lock()
	loaded, busy, readErr := p.loaded, p.busy, p.readErr
	u.mu.Unlock()
	c.add(u.caps(i18n.T("Dock and panel")))
	if !loaded {
		c.gap(10)
		c.add(u.spinnerLine(i18n.T("Reading the dock settings…")))
		return
	}
	switch {
	case readErr != "":
		c.gap(14)
		c.add(u.errorBox(readErr))
	case len(p.styleNames()) > 0:
		c.gap(14)
		c.add(u.group(u.actionRow("look-style", i18n.T("Style"), p.styleName(), nil,
			guikit.Action{Click: &p.change, Kind: guikit.ButtonSecondary, Label: i18n.T("Change…"), Disabled: busy})))
	}
	opts := func(list []lookOption) (titles, subs []string) {
		for _, o := range list {
			titles, subs = append(titles, i18n.T(o.Name)), append(subs, "")
		}
		return titles, subs
	}
	if p.dockShown() {
		c.gap(20)
		c.add(p.label(i18n.T("Hide the dock")))
		c.gap(8)
		t, s := opts(dockHide)
		c.add(p.cards(p.hide[:], t, s, p.hideIndex(), busy))
		c.gap(20)
		c.add(p.label(i18n.T("Dock size")))
		c.gap(8)
		t, s = opts(dockSizes)
		c.add(p.cards(p.size[:], t, s, p.sizeIndex(), busy))
		if n := p.sizeNote(); n != "" {
			c.gap(8)
			c.add(u.dim(n))
		}
	} else {
		c.gap(20)
		c.add(u.dim(i18n.T("This style has no dock.")))
	}
	c.gap(20)
	c.add(u.dim(i18n.T("The apps in the dock and the top panel's options are in COSMIC Settings.")))
	c.gap(10)
	c.add(u.buttons(guikit.Action{Click: &p.settings, Kind: guikit.ButtonSecondary, Label: i18n.T("COSMIC Settings…")}))
}

// dimmed is w, disabled and faded when off.
func dimmed(w layout.Widget, off bool) layout.Widget {
	if !off {
		return w
	}
	return func(gtx layout.Context) layout.Dimensions {
		defer paint.PushOpacity(gtx.Ops, 0.45).Pop()
		return w(gtx.Disabled())
	}
}

// effectsSection is WINDOW EFFECTS: the switch, the speed, the effect of
// each window event, wobbly windows, the busy pointer, the dock's
// magnified icons and bounce, and Restore the defaults. With the effects
// off, the effect rows are disabled; the busy pointer and the dock's rows
// are not (they are feedback, and the dock draws its own).
func (p *lookPage) effectsSection(c *col) {
	u := p.u
	u.mu.Lock()
	loaded, busy := p.loaded, p.busy
	u.mu.Unlock()
	if !loaded {
		return
	}
	on := p.effectsOn()
	onOff := func(v bool) (sub, toggle string) {
		if v {
			return i18n.T("On"), i18n.T("Turn off")
		}
		return i18n.T("Off"), i18n.T("Turn on")
	}
	opts := func(list []lookOption) (titles, subs []string) {
		for _, o := range list {
			titles, subs = append(titles, i18n.T(o.Name)), append(subs, "")
		}
		return titles, subs
	}
	choice := func(name, key string, clicks []widget.Clickable, list []lookOption, off bool) {
		t, s := opts(list)
		c.gap(20)
		c.add(dimmed(p.label(name), off))
		c.gap(8)
		c.add(dimmed(p.cards(clicks, t, s, p.effectIndex(key, list), busy), off))
	}
	c.gap(32)
	c.add(u.caps(i18n.T("Window effects")))
	c.gap(14)
	sub, toggle := onOff(on)
	c.add(u.group(u.actionRow("look-effects", i18n.T("Window effects"), sub, nil,
		guikit.Action{Click: &p.effToggle, Kind: guikit.ButtonSecondary, Label: toggle, Disabled: busy})))
	choice(i18n.T("Speed"), "speed", p.effSpeed[:], effSpeeds, !on)
	choice(i18n.T("Open a window"), "open", p.effOpen[:], effOpen, !on)
	choice(i18n.T("Close a window"), "close", p.effClose[:], effClose, !on)
	choice(i18n.T("Minimize"), "minimize", p.effMin[:], effMinimize, !on)
	choice(i18n.T("Maximize"), "maximize", p.effMax[:], effMaximize, !on)
	c.gap(20)
	sub, toggle = onOff(p.effectBool("wobbly"))
	c.add(dimmed(u.group(u.actionRow("look-wobbly", i18n.T("Wobbly windows"), sub, nil,
		guikit.Action{Click: &p.wobToggle, Kind: guikit.ButtonSecondary, Label: toggle, Disabled: busy || !on})), !on))
	choice(i18n.T("Stiffness"), "wobbly_stiffness", p.stiff[:], effStiffness, !on)
	// Feedback, not decoration: not dimmed with the effects off.
	c.gap(20)
	sub, toggle = onOff(p.effectBool("launch_cursor"))
	c.add(u.group(u.actionRow("look-busy", i18n.T("Busy pointer while an app starts"), sub, nil,
		guikit.Action{Click: &p.busyToggle, Kind: guikit.ButtonSecondary, Label: toggle, Disabled: busy})))

	c.gap(32)
	c.add(u.caps(i18n.T("Dock")))
	c.gap(14)
	sub, toggle = onOff(p.effectBool("magnify"))
	c.add(u.group(u.actionRow("look-magnify", i18n.T("Magnify icons"), sub, nil,
		guikit.Action{Click: &p.magToggle, Kind: guikit.ButtonSecondary, Label: toggle, Disabled: busy})))
	choice(i18n.T("Magnified size"), "magnify_size", p.magSize[:], effMagnify, false)
	c.gap(20)
	sub, toggle = onOff(p.effectBool("launch_bounce"))
	c.add(u.group(u.actionRow("look-bounce", i18n.T("Bounce while an app starts"), sub, nil,
		guikit.Action{Click: &p.bounceToggle, Kind: guikit.ButtonSecondary, Label: toggle, Disabled: busy})))

	c.gap(24)
	c.add(u.buttons(guikit.Action{Click: &p.effRestore, Kind: guikit.ButtonSecondary, Label: i18n.T("Restore the defaults"), Disabled: busy}))
}
