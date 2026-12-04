package main

import (
	"strings"
	"sync"

	"github.com/kairos-io/sengu/pkg/flatpak"
	"github.com/kairos-io/sengu/pkg/i18n"
	"github.com/kairos-io/sengu/pkg/launcher"
)

// Data is what the launcher shows and searches. The index keeps it while
// the window is closed, so a Show draws at once.
type Data struct {
	Apps, Actions, Settings []launcher.Result
	// Controls are the quick settings of Controls.List, in its order.
	Controls []launcher.Control
	// Update is the update item (UpdateItem), nil when there is none.
	Update *launcher.Result
	// Catalog is Flathub's catalog, nil until it is read (or without one).
	Catalog *flatpak.Catalog
	// Live is the live desktop: "Install Sengu" first, no Lock.
	Live bool
	// Status is the last background failure (a switch that did not
	// flip), shown in the footer; cleared at each Show.
	Status string
}

// Index holds the Data between windows. Background loads replace parts of
// it and call Changed, which redraws the open window.
type Index struct {
	mu      sync.Mutex
	data    Data
	version int
	// Changed is called after every change, on any goroutine; nil is fine.
	Changed func()
}

// Snapshot is the data now and its version.
func (x *Index) Snapshot() (Data, int) {
	x.mu.Lock()
	defer x.mu.Unlock()
	return x.data, x.version
}

// Version is the number of changes so far.
func (x *Index) Version() int {
	x.mu.Lock()
	defer x.mu.Unlock()
	return x.version
}

// Update changes the data with f and calls Changed.
func (x *Index) Update(f func(d *Data)) {
	x.mu.Lock()
	f(&x.data)
	x.version++
	changed := x.Changed
	x.mu.Unlock()
	if changed != nil {
		changed()
	}
}

// toggleResults are the switches as search results ("toggle:wifi").
func toggleResults(cs []launcher.Control) []launcher.Result {
	var out []launcher.Result
	for _, c := range cs {
		if c.Slider {
			continue
		}
		r := launcher.Result{ID: "toggle:" + c.ID, Kind: launcher.KindToggle, Title: c.Title, Detail: c.Detail}
		switch c.ID {
		case "wifi":
			r.Keywords = []string{"wireless", "network", "wlan"}
		case "bluetooth":
			r.Keywords = []string{"headphones", "wireless"}
		case "dnd":
			r.Keywords = []string{"do not disturb", "notifications", "focus", "quiet", "silence"}
		case "dark":
			r.Title = darkStyle()
			r.Keywords = []string{"dark style", "dark mode", "theme", "night", "light"}
		}
		out = append(out, r)
	}
	return out
}

// darkStyle is the dark switch's title.
func darkStyle() string { return i18n.T("Dark style") }

// sectionName is a section's heading as shown. The names come from
// launcher.Search and stay English as identifiers; a secondary list's
// heading is a row title, already translated, and passes through.
func sectionName(name string) string {
	switch name {
	case "Best match":
		return i18n.T("Best match")
	case "Actions":
		return i18n.T("Actions")
	case "Settings":
		return i18n.T("Settings")
	case "Apps":
		return i18n.T("Apps")
	case "Recent":
		return i18n.T("Recent")
	}
	return name
}

// all is every searchable result.
func (d Data) all() []launcher.Result {
	n := len(d.Apps) + len(d.Actions) + len(d.Settings) + len(d.Controls)
	out := make([]launcher.Result, 0, n+1)
	out = append(out, d.Actions...)
	out = append(out, toggleResults(d.Controls)...)
	out = append(out, d.Settings...)
	out = append(out, d.Apps...)
	return out
}

// find is the result with id, among every result and the update item.
func (d Data) find(id string) (launcher.Result, bool) {
	if d.Update != nil && d.Update.ID == id {
		return *d.Update, true
	}
	for _, list := range [][]launcher.Result{d.Actions, d.Settings, d.Apps, toggleResults(d.Controls)} {
		for _, r := range list {
			if r.ID == id {
				return r, true
			}
		}
	}
	return launcher.Result{}, false
}

// control is the control with id.
func (d Data) control(id string) (launcher.Control, bool) {
	for _, c := range d.Controls {
		if c.ID == id {
			return c, true
		}
	}
	return launcher.Control{}, false
}

// itemKind is what one focusable place of the panel is.
type itemKind int

const (
	itTile   itemKind = iota // a quick-settings switch of the empty state
	itSlider                 // volume or brightness
	itPill                   // a one-tap action of the empty state
	itRow                    // a result row
)

// pill is one of the empty state's one-tap actions.
type pill struct {
	label string
	// id is the action's result ID, or "power", which fills the field.
	id string
	// key is a key cap shown after the label ("Print"), or "".
	key   string
	glyph glyph
}

// item is one focusable place: ↑↓ move through the items in order.
type item struct {
	kind itemKind
	ctl  launcher.Control
	pill pill
	res  launcher.Result
	// section is drawn as a heading above the row when it differs from
	// the row before's.
	section string
	// spans are the title's matched runes, drawn in amber.
	spans [][2]int
}

// flathubCatalogMin is the shortest query that asks Flathub's catalog.
const flathubCatalogMin = 2

// typedItems are the rows for q: Search's sections, with Flathub apps
// when no installed app's name starts with the query.
func typedItems(d Data, q string, recent *launcher.Recent) []item {
	sections := launcher.Search(q, d.all(), recent)
	// Flathub's apps are suggestions: never the best match, always after
	// the installed apps.
	if d.Catalog != nil && len([]rune(strings.TrimSpace(q))) >= flathubCatalogMin && !goodAppMatch(sections, q) {
		installed := map[string]bool{}
		for _, a := range d.Apps {
			installed[strings.TrimSuffix(strings.TrimPrefix(a.ID, "app:"), ".desktop")] = true
		}
		if fh := launcher.Flathub(d.Catalog, strings.TrimSpace(q), installed); len(fh) > 0 {
			if n := len(sections); n > 0 && sections[n-1].Name == "Apps" {
				sections[n-1].Results = append(sections[n-1].Results, fh...)
			} else {
				sections = append(sections, launcher.Section{Name: "Apps", Results: fh})
			}
		}
	}
	var out []item
	for _, s := range sections {
		for _, r := range s.Results {
			_, spans := launcher.Match(q, r.Title)
			out = append(out, item{kind: itRow, res: r, section: s.Name, spans: spans})
		}
	}
	return out
}

// goodAppMatch says whether an installed app's name starts a word with
// the query: then Flathub is not asked.
func goodAppMatch(sections []launcher.Section, q string) bool {
	for _, s := range sections {
		for _, r := range s.Results {
			if r.Kind != launcher.KindApp {
				continue
			}
			if launcher.StartsWords(q, r.Title) {
				return true
			}
		}
	}
	return false
}

// secondaryItems are the rows Tab opens for r: its desktop actions, or
// for a switch the page that has its details.
func secondaryItems(d Data, r launcher.Result, ctl Controls) []item {
	var out []item
	for _, s := range r.Secondary {
		out = append(out, item{kind: itRow, res: s, section: r.Title})
	}
	if id, ok := strings.CutPrefix(r.ID, "toggle:"); ok && ctl != nil {
		if cmd := ctl.Detail(id); len(cmd.Argv) > 0 {
			out = append(out, item{kind: itRow, section: r.Title, res: launcher.Result{
				ID: "detail:" + id, Kind: launcher.KindSetting, Title: i18n.Tf("%s settings", r.Title),
				Detail: "Sengu System", Run: cmd}})
		}
	}
	return out
}

// Controls is launcher.Controls; tests give a fake.
type Controls = launcher.Controls
