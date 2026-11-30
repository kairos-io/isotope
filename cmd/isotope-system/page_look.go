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
	"gioui.org/widget"

	"github.com/kairos-io/isotope/pkg/cosmicconfig"
	"github.com/kairos-io/isotope/pkg/cosmiclayout"
	"github.com/kairos-io/isotope/pkg/guikit"
	"github.com/kairos-io/isotope/pkg/i18n"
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

// execRunner runs a command for cosmiclayout.ApplyLayout.
type execRunner struct{}

func (execRunner) Run(ctx context.Context, name string, args ...string) ([]byte, error) {
	return exec.CommandContext(ctx, name, args...).Output()
}

// lookPage: the dock and the panel of COSMIC (the style, which is one of
// the panel layouts Isotope Welcome offers, the dock's hiding and its
// size), written to the user's own cosmic-config files, which cosmic-panel
// follows live. Only on COSMIC; a later section adds the window effects.
type lookPage struct {
	u    *UI
	list widget.List

	change   widget.Clickable
	styles   []widget.Clickable // the picker's rows
	picked   int                // the picker's choice
	hide     [3]widget.Clickable
	size     [3]widget.Clickable
	settings widget.Clickable

	// Under u.mu.
	loaded   bool
	layouts  []cosmiclayout.Layout
	current  string // the layout the user's config matches, "" for Custom
	autohide string // the dock's autohide value, "" when it cannot be read
	dockSize string // the dock's size value, likewise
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
// read.
func dockValue(c cosmicconfig.Context, key string) string {
	raw, _, err := c.Read(key)
	if err != nil {
		return ""
	}
	v, _ := cosmicconfig.Ident(raw)
	return v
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
		u.mu.Lock()
		p.loaded, p.busy = true, false
		p.layouts, p.current, p.autohide, p.dockSize = ls, cur, ah, sz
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

// styleNames are the picker's rows: every layout, Isotope first (its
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
	for i, o := range dockHide {
		if p.hide[i].Clicked(gtx) {
			p.setDock("autohide", o.ID)
		}
	}
	for i, o := range dockSizes {
		if p.size[i].Clicked(gtx) {
			p.setDock("size", o.ID)
		}
	}
	if p.settings.Clicked(gtx) {
		if err := u.hooks.Start("cosmic-settings", "dock"); err != nil {
			u.tell(i18n.T("Cannot open COSMIC Settings"), err.Error())
		}
	}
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

// writeDock writes the dock's key, or removes the user's key (and the
// directories it leaves empty) when value is the system default.
func writeDock(home, key, value string) error {
	c := dockContext(home)
	def, err := os.ReadFile(filepath.Join(cosmicSystemDir, c.Name, c.Version, key))
	if err != nil || strings.TrimSpace(string(def)) != value {
		return c.Write(key, value)
	}
	if err := c.Remove(key); err != nil {
		return err
	}
	dir := filepath.Join(home, ".config", "cosmic", c.Name)
	_ = os.Remove(filepath.Join(dir, c.Version))
	_ = os.Remove(dir)
	return nil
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
	c.gap(20)
	c.add(u.dim(i18n.T("The apps in the dock and the top panel's options are in COSMIC Settings.")))
	c.gap(10)
	c.add(u.buttons(guikit.Action{Click: &p.settings, Kind: guikit.ButtonSecondary, Label: i18n.T("COSMIC Settings…")}))
}

// effectsSection is WINDOW EFFECTS, which the effects work adds.
func (p *lookPage) effectsSection(c *col) {}
