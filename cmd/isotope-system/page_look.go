package main

import (
	"context"
	"errors"
	"io/fs"
	"os"
	"os/exec"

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
	return cosmicconfig.Context{Name: "com.system76.CosmicPanel.Dock", Version: "v1", Home: home,
		SystemDirs: []string{cosmicSystemDir}}
}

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

	styles   []widget.Clickable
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
		cur := cosmiclayout.CurrentLayout(home, ls)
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

// styleCard is one card of the Style row.
type styleCard struct {
	title, sub string
	on         bool
}

// styleCards are the layouts, Isotope first (its layout.kdl id is the
// lowest), then a picked Custom card when the user's config matches none.
func (p *lookPage) styleCards() []styleCard {
	p.u.mu.Lock()
	defer p.u.mu.Unlock()
	var out []styleCard
	for _, l := range p.layouts {
		sub := i18n.T("From COSMIC")
		if l.IsSystem() {
			sub = i18n.T("Isotope's own")
		}
		out = append(out, styleCard{title: l.Name, sub: sub, on: p.current != "" && l.ID == p.current})
	}
	if p.loaded && p.current == "" && len(p.layouts) > 0 {
		out = append(out, styleCard{title: i18n.T("Custom"), sub: i18n.T("Your own settings"), on: true})
	}
	return out
}

func (p *lookPage) Update(gtx layout.Context) {
	u := p.u
	if !u.hooks.Cosmic {
		return
	}
	u.mu.Lock()
	n := len(p.layouts)
	u.mu.Unlock()
	for len(p.styles) < n {
		p.styles = append(p.styles, widget.Clickable{})
	}
	for i := range p.styles {
		if p.styles[i].Clicked(gtx) {
			p.chooseStyle(i)
		}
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

// setDock writes value to the dock's key, and only that file, unless it
// is the value already.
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
		if err := dockContext(home).Write(key, value); err != nil {
			u.tell(i18n.T("Cannot change the dock"), err.Error())
		}
	})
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
	if styles := p.styleCards(); len(styles) > 0 || readErr != "" {
		c.gap(14)
		c.add(p.label(i18n.T("Style")))
		c.gap(8)
		if readErr != "" {
			c.add(u.errorBox(readErr))
		} else {
			var titles, subs []string
			on := -1
			for i, s := range styles {
				titles, subs = append(titles, s.title), append(subs, s.sub)
				if s.on {
					on = i
				}
			}
			c.add(p.cards(p.styles, titles, subs, on, busy))
		}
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
	c.gap(20)
	c.add(u.dim(i18n.T("The apps in the dock and the top panel's options are in COSMIC Settings.")))
	c.gap(10)
	c.add(u.buttons(guikit.Action{Click: &p.settings, Kind: guikit.ButtonSecondary, Label: i18n.T("COSMIC Settings…")}))
}

// effectsSection is WINDOW EFFECTS, which the effects work adds.
func (p *lookPage) effectsSection(c *col) {}
