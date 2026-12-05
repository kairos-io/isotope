package main

import (
	"image"
	"image/color"
	"strings"
	"sync"
	"time"

	"gioui.org/f32"
	"gioui.org/font"
	"gioui.org/io/event"
	"gioui.org/io/key"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/unit"
	"gioui.org/widget"

	"github.com/kairos-io/sengu/pkg/guikit"
	"github.com/kairos-io/sengu/pkg/i18n"
	"github.com/kairos-io/sengu/pkg/launcher"
)

// The panel's measures, in dp, tuned against the mock-up
// (launcher-mix-v3.html).
const (
	panelW      = 640 // the panel's width, in every state
	shadowM     = 32  // the clear margin around the panel for its shadow
	panelRadius = 18

	fieldH   = 52 // the search field's row
	footerH  = 38 // the key hints, with the line above them
	headerH  = 26 // a section heading ("RECENT", "BEST MATCH")
	rowH     = 42 // a result row
	bestH    = 54 // the best match: title and detail
	resultsH = panelMaxH - fieldH - 1 - footerH

	// openTime is the opening motion: scale 0.96 to 1 and a fade.
	openTime = 180 * time.Millisecond
)

// The window's size: the panel's tallest state plus the shadow margin on
// each side. The tallest state is the empty one with four switches, both
// sliders, the pills and three recent rows (TestPanelFitsWindow measures
// every state against it): 640 x 437 dp, so the window is 704 x 501 dp.
// The results list scrolls within the same height.
const (
	panelMaxH = 437
	windowW   = panelW + 2*shadowM
	windowH   = panelMaxH + 2*shadowM
)

// Text styles: Urbanist for the field, Inter for the rest.
var (
	stField   = guikit.Style{Face: guikit.FaceTitle, Weight: font.SemiBold, Size: 19}
	stRow     = guikit.Style{Face: guikit.FaceBody, Weight: font.Normal, Size: 13.5}
	stRowBold = guikit.Style{Face: guikit.FaceBody, Weight: font.SemiBold, Size: 13.5}
	stTile    = guikit.Style{Face: guikit.FaceBody, Weight: font.SemiBold, Size: 12.5}
	stSmall   = guikit.Style{Face: guikit.FaceBody, Weight: font.Normal, Size: 11.5}
	stCaps    = guikit.Style{Face: guikit.FaceBody, Weight: font.SemiBold, Size: 10.5}
	stKey     = guikit.Style{Face: guikit.FaceBody, Weight: font.SemiBold, Size: 10.5}
	stPill    = guikit.Style{Face: guikit.FaceBody, Weight: font.Medium, Size: 12}
)

// Hooks are the UI's ways out: tests give fakes.
type Hooks struct {
	Controls Controls
	// Run starts a result's command, detached.
	Run func(launcher.Command) error
	// Recent is the recent launches; nil remembers nothing.
	Recent *launcher.Recent
	// Icons loads app icons; nil draws letter tiles.
	Icons *iconCache
	// Go runs blocking work (a switch, a slider); nil starts a goroutine.
	Go func(func())
	// Cosmic hides do not disturb's On/Off: COSMIC cannot report it.
	Cosmic bool
}

// UI is one window's launcher: the field, the state under it and the keys.
type UI struct {
	th    *guikit.Theme
	pal   guikit.Palette
	idx   *Index
	hooks Hooks

	data    Data
	version int

	// transparent draws the floating panel (rounded, shadowed) inside a
	// clear window; otherwise the window is the panel (i3).
	transparent bool
	// animate plays the opening motion.
	animate bool
	shownAt time.Time
	started bool

	editor    widget.Editor
	query     string
	items     []item
	sel       int
	navigated bool   // ↑↓ moved the focus off the field: Space and ←→ act on it
	confirm   string // the ID of the row waiting for a second ↵
	secondary *launcher.Result
	swallow   int // frames in which a typed space belongs to a switch
	status    string

	clicks  []widget.Clickable
	menus   []menuTag // a tile's right-click target, by item
	sliders map[string]*sliderState
	scroll  int // the results' scroll, in pixels
	wheel   int
	reveal  bool // scroll the selection into view at the next frame

	panel  image.Rectangle
	closed bool
}

// sliderState is a slider's drag: the level shown until the release sets
// it.
type sliderState struct {
	dragging bool
	level    float64
}

// newUI makes the launcher on idx with the palette pal.
func newUI(th *guikit.Theme, pal guikit.Palette, idx *Index, h Hooks) *UI {
	u := &UI{th: th, pal: pal, idx: idx, hooks: h, transparent: transparent,
		sliders: map[string]*sliderState{}}
	u.editor.SingleLine = true
	u.data, u.version = idx.Snapshot()
	u.rebuild(true)
	return u
}

// Closed says whether the window should close now (Esc, a launch).
func (u *UI) Closed() bool { return u.closed }

// Panel is the panel's rectangle in the window, in pixels, after a frame.
func (u *UI) Panel() image.Rectangle { return u.panel }

func (u *UI) async(f func()) {
	if u.hooks.Go != nil {
		u.hooks.Go(f)
		return
	}
	go f()
}

// sync takes new data from the index and keeps the selection.
func (u *UI) sync() {
	if v := u.idx.Version(); v != u.version {
		u.data, u.version = u.idx.Snapshot()
		u.rebuild(false)
	}
}

// rebuild makes the items for the query. reset selects the default item;
// otherwise the selected result (or place) stays selected.
func (u *UI) rebuild(reset bool) {
	var keep string
	if !reset && u.sel < len(u.items) {
		keep = itemKey(u.items[u.sel])
	}
	switch {
	case u.secondary != nil:
		u.items = secondaryItems(u.data, *u.secondary, u.hooks.Controls)
	case strings.TrimSpace(u.query) == "":
		u.items = emptyItems(u.data, u.hooks.Recent)
	default:
		u.items = typedItems(u.data, u.query, u.hooks.Recent)
	}
	if len(u.clicks) < len(u.items) {
		u.clicks = make([]widget.Clickable, len(u.items)+8)
		u.menus = make([]menuTag, len(u.clicks))
	}
	u.sel = defaultSelection(u.items)
	if u.secondary != nil || strings.TrimSpace(u.query) != "" {
		u.sel = 0
	}
	if keep != "" {
		for i, it := range u.items {
			if itemKey(it) == keep {
				u.sel = i
				break
			}
		}
	}
	u.reveal = true
}

func itemKey(it item) string {
	switch it.kind {
	case itTile, itSlider:
		return "ctl:" + it.ctl.ID
	case itPill:
		return "pill:" + it.pill.id
	}
	return it.res.ID
}

// selected is the selected item, ok false when there is none.
func (u *UI) selected() (item, bool) {
	if u.sel < 0 || u.sel >= len(u.items) {
		return item{}, false
	}
	return u.items[u.sel], true
}

// setQuery is the field's new text.
func (u *UI) setQuery(q string) {
	u.query = q
	u.confirm = ""
	u.secondary = nil
	u.navigated = false
	u.status = ""
	u.scroll = 0
	u.rebuild(true)
}

// fill puts q in the field, as if typed.
func (u *UI) fill(q string) {
	u.editor.SetText(q)
	n := u.editor.Len()
	u.editor.SetCaret(n, n)
	u.setQuery(q)
}

// move moves the selection by d; moving cancels a confirmation.
func (u *UI) move(d int) {
	if len(u.items) == 0 {
		return
	}
	u.confirm = ""
	u.navigated = true
	u.sel = (u.sel + d + len(u.items)) % len(u.items)
	u.reveal = true
}

// enter runs the selected item's primary action.
func (u *UI) enter() {
	it, ok := u.selected()
	if !ok {
		return
	}
	switch it.kind {
	case itTile:
		u.flip(it.ctl.ID)
	case itSlider:
	case itPill:
		if it.pill.id == "power" {
			u.fill("power")
			return
		}
		if r, ok := u.data.find(it.pill.id); ok {
			u.activate(r)
		}
	case itRow:
		u.activate(it.res)
	}
}

// activate is ↵ on a result: a switch flips, a row with a confirmation
// asks first, everything else runs.
func (u *UI) activate(r launcher.Result) {
	if r.Kind == launcher.KindToggle {
		u.flip(strings.TrimPrefix(r.ID, "toggle:"))
		return
	}
	if r.Confirm != "" && u.confirm != r.ID {
		u.confirm = r.ID
		return
	}
	u.confirm = ""
	u.run(r)
}

// run starts r and closes the window.
func (u *UI) run(r launcher.Result) {
	if u.hooks.Run == nil {
		return
	}
	if err := u.hooks.Run(r.Run); err != nil {
		u.status = i18n.Tf("Could not open %[1]s: %[2]s", r.Title, err.Error())
		return
	}
	if !strings.Contains(r.ID, "#") && !strings.HasPrefix(r.ID, "detail:") {
		_ = u.hooks.Recent.Add(r.ID)
	}
	u.closed = true
}

// tab opens the selected row's (or switch's) secondary actions.
func (u *UI) tab() {
	it, ok := u.selected()
	if !ok {
		return
	}
	var r launcher.Result
	switch it.kind {
	case itRow:
		r = it.res
	case itTile:
		r = launcher.Result{ID: "toggle:" + it.ctl.ID, Kind: launcher.KindToggle, Title: it.ctl.Title}
	default:
		return
	}
	if len(secondaryItems(u.data, r, u.hooks.Controls)) == 0 {
		return
	}
	u.confirm = ""
	u.secondary = &r
	u.rebuild(true)
	u.navigated = true
}

// esc is Escape: it cancels a confirmation, leaves the secondary actions,
// clears the field, and closes the window when there is nothing left.
func (u *UI) esc() {
	switch {
	case u.confirm != "":
		u.confirm = ""
	case u.secondary != nil:
		u.secondary = nil
		u.rebuild(true)
	case u.query != "":
		u.fill("")
	default:
		u.closed = true
	}
}

// onSwitch says whether Space flips the selection: a switch the focus
// moved to.
func (u *UI) onSwitch() bool {
	it, ok := u.selected()
	return ok && u.navigated && (it.kind == itTile || (it.kind == itRow && it.res.Kind == launcher.KindToggle))
}

// onSlider says whether ←→ change the selection.
func (u *UI) onSlider() bool {
	it, ok := u.selected()
	return ok && u.navigated && it.kind == itSlider
}

// space flips the focused switch.
func (u *UI) space() {
	it, _ := u.selected()
	if it.kind == itTile {
		u.flip(it.ctl.ID)
	} else {
		u.flip(strings.TrimPrefix(it.res.ID, "toggle:"))
	}
}

// step changes the focused slider by d (0..1).
func (u *UI) step(d float64) {
	it, _ := u.selected()
	c, ok := u.data.control(it.ctl.ID)
	if !ok {
		return
	}
	u.setLevel(c.ID, min(1, max(0, c.Level+d)))
}

// flip turns the switch id over, at once on screen, then for real.
func (u *UI) flip(id string) {
	if u.hooks.Controls == nil {
		return
	}
	u.idx.Update(func(d *Data) {
		cs := append([]launcher.Control(nil), d.Controls...)
		for i := range cs {
			if cs[i].ID == id {
				cs[i].On = !cs[i].On
			}
		}
		d.Controls = cs
	})
	ctl := u.hooks.Controls
	idx := u.idx
	u.async(func() {
		err := ctl.Toggle(id)
		list := ctl.List()
		idx.Update(func(d *Data) {
			d.Controls = list
			if err != nil {
				d.Status = err.Error()
			}
		})
	})
}

// setLevel sets the slider id to v, at once on screen, then for real.
func (u *UI) setLevel(id string, v float64) {
	if u.hooks.Controls == nil {
		return
	}
	u.idx.Update(func(d *Data) {
		cs := append([]launcher.Control(nil), d.Controls...)
		for i := range cs {
			if cs[i].ID == id {
				cs[i].Level = v
			}
		}
		d.Controls = cs
	})
	ctl := u.hooks.Controls
	idx := u.idx
	u.async(func() {
		if err := ctl.SetLevel(id, v); err != nil {
			idx.Update(func(d *Data) { d.Status = err.Error() })
		}
	})
}

// Layout draws the launcher in the window and handles its input.
func (u *UI) Layout(gtx layout.Context) layout.Dimensions {
	u.sync()
	if !u.started {
		u.started = true
		u.shownAt = gtx.Now
	}
	// Typing goes to the field from any focus: it keeps the focus.
	if !gtx.Focused(&u.editor) {
		gtx.Execute(key.FocusCmd{Tag: &u.editor})
	}
	u.handleKeys(gtx)
	u.handleEditor(gtx)
	u.handleClicks(gtx)

	win := gtx.Constraints.Max
	m := op.Record(gtx.Ops)
	cg := gtx
	cg.Constraints = layout.Exact(image.Pt(guikit.Dp(gtx, panelW), 0))
	cg.Constraints.Max.Y = guikit.Dp(gtx, panelMaxH)
	if !u.transparent {
		// The opaque window (i3) is as wide as the panel and as tall as
		// its content, up to the tallest panel: the window follows the
		// content's height (fitWindow), so measure against that limit,
		// not the window's height now.
		cg.Constraints = layout.Constraints{Min: image.Pt(win.X, 0), Max: image.Pt(win.X, guikit.Dp(gtx, windowH))}
	}
	dims := u.content(cg)
	call := m.Stop()

	if u.transparent {
		x := (win.X - dims.Size.X) / 2
		u.panel = image.Rectangle{Min: image.Pt(x, guikit.Dp(gtx, shadowM)), Max: image.Pt(x+dims.Size.X, guikit.Dp(gtx, shadowM)+dims.Size.Y)}
	} else {
		u.panel = image.Rectangle{Max: dims.Size}
	}

	// The opening motion.
	if u.animate && u.transparent {
		t := float32(gtx.Now.Sub(u.shownAt)) / float32(openTime)
		if t < 1 {
			t = max(t, 0)
			e := 1 - (1-t)*(1-t)*(1-t) // ease out
			s := 0.96 + 0.04*e
			c := layout.FPt(u.panel.Min.Add(u.panel.Max)).Mul(0.5)
			defer op.Affine(f32.Affine2D{}.Scale(c, f32.Pt(s, s))).Push(gtx.Ops).Pop()
			defer paint.PushOpacity(gtx.Ops, e).Pop()
			gtx.Execute(op.InvalidateCmd{})
		}
	}
	u.drawPanel(gtx)
	o := op.Offset(u.panel.Min).Push(gtx.Ops)
	call.Add(gtx.Ops)
	o.Pop()
	return layout.Dimensions{Size: win}
}

// panelColor is the panel's surface: a little translucent when it floats.
func (u *UI) panelColor() color.NRGBA {
	c := u.pal.Group
	if u.transparent {
		c = guikit.Alpha(c, 0.97)
	}
	return c
}

// drawPanel draws the panel's shadow, surface and outline at u.panel.
func (u *UI) drawPanel(gtx layout.Context) {
	r := u.panel
	if !u.transparent {
		// The whole window, also the part below the panel until the
		// window takes the panel's height.
		guikit.FillRect(gtx, image.Rectangle{Max: gtx.Constraints.Max}, u.pal.Group)
		guikit.StrokeRRect(gtx, r, 0, float32(max(1, guikit.Dp(gtx, 1))), u.pal.Divider)
		return
	}
	rad := guikit.Dp(gtx, panelRadius)
	// A soft shadow: rings growing out from the panel, a little lower,
	// each fainter. The pile reads as a 30 dp blur.
	const rings = 14
	off := guikit.Dp(gtx, 10)
	for i := rings; i >= 1; i-- {
		g := guikit.Dp(gtx, float32(i)*1.6)
		sr := r.Add(image.Pt(0, off)).Inset(-g)
		a := 0.05 * float32(rings-i+1) / rings
		guikit.FillRRect(gtx, sr, rad+g, color.NRGBA{A: uint8(a * 255)})
	}
	guikit.FillRRect(gtx, r.Inset(-1), rad+1, color.NRGBA{A: 0x30})
	guikit.FillRRect(gtx, r, rad, u.panelColor())
	guikit.StrokeRRect(gtx, r, rad, 1, guikit.Over(u.pal.Group, u.pal.Text, 0.12))
}

// content is the panel's inside: the field, the state, the key hints.
func (u *UI) content(gtx layout.Context) layout.Dimensions {
	body := u.emptyBody
	if u.secondary != nil || strings.TrimSpace(u.query) != "" {
		body = u.typedBody
	}
	children := []layout.FlexChild{
		layout.Rigid(u.field),
		layout.Rigid(u.divider),
		layout.Rigid(body),
		layout.Rigid(u.footer),
	}
	gtx.Constraints.Min.Y = 0
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
}

func (u *UI) divider(gtx layout.Context) layout.Dimensions {
	h := max(1, guikit.Dp(gtx, 1))
	guikit.FillRect(gtx, image.Rect(0, 0, gtx.Constraints.Max.X, h), guikit.Over(u.pal.Group, u.pal.Text, 0.08))
	return layout.Dimensions{Size: image.Pt(gtx.Constraints.Max.X, h)}
}

// field is the search row: the mark, the text, the key caps.
func (u *UI) field(gtx layout.Context) layout.Dimensions {
	h := guikit.Dp(gtx, fieldH)
	w := gtx.Constraints.Max.X
	gtx.Constraints = layout.Exact(image.Pt(w, h))
	return layout.Inset{Left: 18, Right: 16}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
			rigidMid(func(gtx layout.Context) layout.Dimensions {
				return guikit.MarkInk(gtx, 21, u.pal.Text, guikit.ColAccent)
			}),
			layout.Rigid(layout.Spacer{Width: 12}.Layout),
			flexMid(func(gtx layout.Context) layout.Dimensions {
				gtx.Constraints.Min.X = gtx.Constraints.Max.X
				gtx.Constraints.Min.Y = 0
				return layout.Stack{Alignment: layout.W}.Layout(gtx,
					layout.Stacked(func(gtx layout.Context) layout.Dimensions {
						if u.editor.Len() > 0 {
							return layout.Dimensions{}
						}
						lb := widget.Label{MaxLines: 1, Truncator: "…"}
						return lb.Layout(gtx, u.th.Shaper, stField.Font(), stField.Size, i18n.T(placeholder), guikit.Material(gtx, u.pal.Ring))
					}),
					layout.Stacked(func(gtx layout.Context) layout.Dimensions {
						return u.editor.Layout(gtx, u.th.Shaper, stField.Font(), stField.Size,
							guikit.Material(gtx, u.pal.Text), guikit.Material(gtx, guikit.Alpha(guikit.ColAccent, 0.35)))
					}),
				)
			}),
			layout.Rigid(layout.Spacer{Width: 12}.Layout),
			rigidMid(func(gtx layout.Context) layout.Dimensions {
				if u.editor.Len() > 0 || u.secondary != nil {
					return u.keyCap(gtx, "Esc")
				}
				return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
					rigidMid(func(gtx layout.Context) layout.Dimensions { return u.keyCap(gtx, "Super") }),
					layout.Rigid(layout.Spacer{Width: 4}.Layout),
					rigidMid(func(gtx layout.Context) layout.Dimensions { return u.keyCap(gtx, "Esc") }),
				)
			}),
		)
	})
}

// rigidMid is a Rigid child that is not stretched to the row's height, so
// a Middle-aligned Flex centres it.
func rigidMid(w layout.Widget) layout.FlexChild {
	return layout.Rigid(func(gtx layout.Context) layout.Dimensions {
		gtx.Constraints.Min.Y = 0
		return w(gtx)
	})
}

// flexMid is a Flexed child that takes the rest of the row (whatever its
// content's width, so what follows sits at the end) and is centred like
// rigidMid.
func flexMid(w layout.Widget) layout.FlexChild {
	return layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
		gtx.Constraints.Min = image.Point{}
		d := w(gtx)
		d.Size.X = gtx.Constraints.Max.X
		return d
	})
}

// placeholder is the empty field's hint.
var placeholder = i18n.Mark("Search apps, settings and actions…")

// keyCap draws a key as the mock-up's kbd: a small raised box.
func (u *UI) keyCap(gtx layout.Context, k string) layout.Dimensions {
	gtx.Constraints.Min = image.Point{}
	m := op.Record(gtx.Ops)
	d := layout.Inset{Top: 2, Bottom: 3, Left: 6, Right: 6}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return widget.Label{MaxLines: 1}.Layout(gtx, u.th.Shaper, stKey.Font(), stKey.Size, k, guikit.Material(gtx, u.pal.Text2))
	})
	call := m.Stop()
	r := image.Rectangle{Max: d.Size}
	rad := guikit.Dp(gtx, 5)
	border := guikit.Over(u.pal.Group, u.pal.Text, 0.16)
	guikit.FillRRect(gtx, r, rad, border)
	inner := r
	inner.Min = inner.Min.Add(image.Pt(1, 1))
	inner.Max = inner.Max.Sub(image.Pt(1, max(2, guikit.Dp(gtx, 2))))
	guikit.FillRRect(gtx, inner, max(0, rad-1), guikit.Over(u.pal.Group, u.pal.Text, 0.07))
	call.Add(gtx.Ops)
	return d
}

// footer is the key hints under the panel.
func (u *UI) footer(gtx layout.Context) layout.Dimensions {
	w := gtx.Constraints.Max.X
	h := guikit.Dp(gtx, footerH)
	gtx.Constraints = layout.Exact(image.Pt(w, h))
	r := image.Rectangle{Max: image.Pt(w, h)}
	bg := guikit.Over(u.pal.Group, u.pal.Window, 0.6)
	if u.transparent {
		rad := guikit.Dp(gtx, panelRadius)
		// Only the bottom corners are round.
		st := clip.UniformRRect(r, rad).Push(gtx.Ops)
		guikit.FillRect(gtx, r, bg)
		st.Pop()
		guikit.FillRect(gtx, image.Rect(0, 0, w, h/2), bg)
	} else {
		guikit.FillRect(gtx, r, bg)
	}
	u.divider(gtx)
	status := u.status
	if status == "" {
		status = u.data.Status
	}
	return layout.Inset{Left: 16, Right: 16, Top: 1}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		hint := func(k, label string) layout.FlexChild {
			return rigidMid(func(gtx layout.Context) layout.Dimensions {
				return layout.Inset{Left: 14}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
						rigidMid(func(gtx layout.Context) layout.Dimensions { return u.keyCap(gtx, k) }),
						layout.Rigid(layout.Spacer{Width: 6}.Layout),
						rigidMid(func(gtx layout.Context) layout.Dimensions {
							return u.th.Label(gtx, stSmall, u.pal.Dim, label)
						}),
					)
				})
			})
		}
		return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
			flexMid(func(gtx layout.Context) layout.Dimensions {
				gtx.Constraints.Min.X = 0
				if status != "" {
					lb := widget.Label{MaxLines: 1, Truncator: "…"}
					return lb.Layout(gtx, u.th.Shaper, stSmall.Font(), stSmall.Size, status, guikit.Material(gtx, u.pal.ErrorText))
				}
				return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
					rigidMid(func(gtx layout.Context) layout.Dimensions {
						return guikit.MarkInk(gtx, 13, u.pal.Dim, guikit.ColAccent)
					}),
					layout.Rigid(layout.Spacer{Width: 7}.Layout),
					rigidMid(func(gtx layout.Context) layout.Dimensions {
						return u.th.Label(gtx, stSmall, u.pal.Dim, "Sengu")
					}),
				)
			}),
			hint("↑↓", i18n.T("move")),
			hint("↵", i18n.T("open")),
			hint("Tab", i18n.T("actions")),
			hint("Esc", i18n.T("close")),
		)
	})
}

// sectionHeading is a section's small capitals.
func (u *UI) sectionHeading(gtx layout.Context, name string) layout.Dimensions {
	h := guikit.Dp(gtx, headerH)
	gtx.Constraints = layout.Exact(image.Pt(gtx.Constraints.Max.X, h))
	return layout.Inset{Left: 18, Top: 10}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return u.th.Label(gtx, stCaps, u.pal.Ring, strings.ToUpper(name))
	})
}

// rowLabel is the small text at a row's right.
func rowLabel(r launcher.Result) string {
	switch r.Kind {
	case launcher.KindApp:
		return i18n.X("row label", "App")
	case launcher.KindFlathub:
		return i18n.T("Flathub · install")
	case launcher.KindSetting:
		return i18n.X("row label", "Settings")
	case launcher.KindAction:
		switch r.ID {
		case "action:update":
			return i18n.X("row label", "Update")
		case "action:Help":
			return i18n.X("row label", "Help")
		}
	}
	return ""
}

// row draws result row i. best draws the title with its detail under it.
func (u *UI) row(gtx layout.Context, i int, it item, best bool) layout.Dimensions {
	h := guikit.Dp(gtx, rowH)
	if best {
		h = guikit.Dp(gtx, bestH)
	}
	w := gtx.Constraints.Max.X
	gtx.Constraints = layout.Exact(image.Pt(w, h))
	cl := &u.clicks[i]
	return cl.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		mx := guikit.Dp(gtx, 7)
		box := image.Rect(mx, 1, w-mx, h-1)
		rad := guikit.Dp(gtx, 10)
		sel := i == u.sel
		switch {
		case sel:
			guikit.FillRRect(gtx, box, rad, guikit.Over(u.pal.Group, u.pal.Text, 0.08))
			guikit.StrokeRRect(gtx, box, rad, 1, guikit.Over(u.pal.Group, u.pal.Text, 0.12))
		case cl.Hovered():
			guikit.FillRRect(gtx, box, rad, guikit.Over(u.pal.Group, u.pal.Text, 0.04))
		}
		r := it.res
		confirming := u.confirm != "" && u.confirm == r.ID
		return layout.Inset{Left: 17, Right: 17}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
				rigidMid(func(gtx layout.Context) layout.Dimensions {
					sz := float32(28)
					if best {
						sz = 32
					}
					return u.resultTile(gtx, r, sz)
				}),
				layout.Rigid(layout.Spacer{Width: 12}.Layout),
				flexMid(func(gtx layout.Context) layout.Dimensions {
					gtx.Constraints.Min.X = 0
					if confirming {
						return u.oneLine(gtx, stRowBold, guikit.ColAccent, r.Confirm)
					}
					title := func(gtx layout.Context) layout.Dimensions {
						st := stRow
						if best {
							st = stRowBold
						}
						return u.highlighted(gtx, st, r.Title, it.spans)
					}
					detail := r.Detail
					if detail == "" {
						detail = rowLabel(r)
					}
					if !best || detail == "" {
						return title(gtx)
					}
					return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
						layout.Rigid(title),
						layout.Rigid(layout.Spacer{Height: 2}.Layout),
						rigidMid(func(gtx layout.Context) layout.Dimensions {
							return u.oneLine(gtx, stSmall, u.pal.Dim, detail)
						}),
					)
				}),
				layout.Rigid(layout.Spacer{Width: 12}.Layout),
				rigidMid(func(gtx layout.Context) layout.Dimensions {
					gtx.Constraints.Min = image.Point{}
					switch {
					case r.Kind == launcher.KindToggle:
						c, _ := u.data.control(strings.TrimPrefix(r.ID, "toggle:"))
						return u.switchMark(gtx, c.On)
					case confirming || (best && sel):
						return u.keyCap(gtx, "↵")
					}
					if best {
						return layout.Dimensions{}
					}
					return u.th.Label(gtx, stSmall, u.pal.Dim, rowLabel(r))
				}),
			)
		})
	})
}

// oneLine is text cut to one line with an ellipsis.
func (u *UI) oneLine(gtx layout.Context, st guikit.Style, c color.NRGBA, s string) layout.Dimensions {
	lb := widget.Label{MaxLines: 1, Truncator: "…"}
	return lb.Layout(gtx, u.th.Shaper, st.Font(), st.Size, s, guikit.Material(gtx, c))
}

// highlighted draws s on one line with the runes in spans in amber.
func (u *UI) highlighted(gtx layout.Context, st guikit.Style, s string, spans [][2]int) layout.Dimensions {
	if len(spans) == 0 {
		return u.oneLine(gtx, st, u.pal.Text, s)
	}
	rs := []rune(s)
	type seg struct {
		txt string
		hit bool
	}
	var segs []seg
	at := 0
	for _, sp := range spans {
		a, b := min(max(sp[0], at), len(rs)), min(sp[1], len(rs))
		if a > at {
			segs = append(segs, seg{string(rs[at:a]), false})
		}
		if b > a {
			segs = append(segs, seg{string(rs[a:b]), true})
		}
		at = max(at, b)
	}
	if at < len(rs) {
		segs = append(segs, seg{string(rs[at:]), false})
	}
	hit := guikit.ColAccent
	if !u.pal.Dark {
		hit = guikit.ColCheck
	}
	x, hmax, left := 0, 0, gtx.Constraints.Max.X
	for _, sg := range segs {
		if left <= 0 {
			break
		}
		g := gtx
		g.Constraints = layout.Constraints{Max: image.Pt(left, gtx.Constraints.Max.Y)}
		sty := st
		c := u.pal.Text
		if sg.hit {
			sty.Weight = font.SemiBold
			c = hit
		}
		o := op.Offset(image.Pt(x, 0)).Push(gtx.Ops)
		d := (widget.Label{MaxLines: 1, Truncator: "…"}).Layout(g, u.th.Shaper, sty.Font(), sty.Size, sg.txt, guikit.Material(gtx, c))
		o.Pop()
		x += d.Size.X
		left -= d.Size.X
		hmax = max(hmax, d.Size.Y)
	}
	return layout.Dimensions{Size: image.Pt(x, hmax)}
}

// switchMark is a row's on/off switch.
func (u *UI) switchMark(gtx layout.Context, on bool) layout.Dimensions {
	sz := guikit.Pt(gtx, 30, 17)
	r := image.Rectangle{Max: sz}
	knob := guikit.Dp(gtx, 13)
	pad := guikit.Dp(gtx, 2)
	if on {
		guikit.FillRRect(gtx, r, sz.Y/2, u.pal.Accent)
		k := image.Rect(sz.X-pad-knob, pad, sz.X-pad, pad+knob)
		guikit.FillRRect(gtx, k, knob/2, u.pal.OnAccent)
	} else {
		guikit.FillRRect(gtx, r, sz.Y/2, u.pal.Field)
		guikit.StrokeRRect(gtx, r, sz.Y/2, 1, u.pal.Divider)
		k := image.Rect(pad, pad, pad+knob, pad+knob)
		guikit.FillRRect(gtx, k, knob/2, u.pal.Dim)
	}
	return layout.Dimensions{Size: sz}
}

// resultTile is a row's icon: the app's own icon, else a drawn tile.
func (u *UI) resultTile(gtx layout.Context, r launcher.Result, size float32) layout.Dimensions {
	px := guikit.Dp(gtx, size)
	d := layout.Dimensions{Size: image.Pt(px, px)}
	if r.Icon != "" && u.hooks.Icons != nil {
		if img, ok := u.hooks.Icons.get(r.Icon, px); ok {
			sz := img.Size()
			s := float32(px) / float32(max(sz.X, sz.Y))
			off := image.Pt((px-int(float32(sz.X)*s))/2, (px-int(float32(sz.Y)*s))/2)
			defer op.Offset(off).Push(gtx.Ops).Pop()
			defer op.Affine(f32.Affine2D{}.Scale(f32.Point{}, f32.Pt(s, s))).Push(gtx.Ops).Pop()
			img.Add(gtx.Ops)
			paint.PaintOp{}.Add(gtx.Ops)
			return d
		}
	}
	l := lookOf(r)
	u.drawTile(gtx, l, px, r.Title)
	return d
}

// drawTile draws a gradient tile px wide with l's glyph, icon or mark, or
// the first letter of name.
func (u *UI) drawTile(gtx layout.Context, l tileLook, px int, name string) {
	rect := image.Rectangle{Max: image.Pt(px, px)}
	gradientTile(gtx.Ops, rect, px*2/7, l.color)
	ink := tileInk(l.color)
	if l.glyph == glyphNone && l.icon == "" && !l.mark {
		letter := "?"
		for _, r := range name {
			letter = strings.ToUpper(string(r))
			break
		}
		lg := gtx
		lg.Constraints = layout.Exact(rect.Max)
		st := guikit.Style{Face: guikit.FaceTitle, Weight: font.SemiBold, Size: unit.Sp(float32(px) * 0.5 / gtx.Metric.PxPerSp)}
		layout.Center.Layout(lg, func(gtx layout.Context) layout.Dimensions {
			return widget.Label{MaxLines: 1}.Layout(gtx, u.th.Shaper, st.Font(), st.Size, letter, guikit.Material(gtx, ink))
		})
		return
	}
	g := px * 9 / 16
	defer op.Offset(image.Pt((px-g)/2, (px-g)/2)).Push(gtx.Ops).Pop()
	// The icons take their size in pixels here.
	gg := gtx
	gg.Metric = unit.Metric{PxPerDp: 1, PxPerSp: 1}
	switch {
	case l.glyph != glyphNone:
		drawGlyph(gtx.Ops, l.glyph, float32(g), ink)
	case l.icon != "":
		guikit.Icon(gg, l.icon, float32(g), ink)
	default:
		defer op.Offset(image.Pt(0, g/6)).Push(gtx.Ops).Pop()
		guikit.MarkInk(gg, float32(g), ink, guikit.ColAccent)
	}
}

// typedBody is the results of the query (or a row's secondary actions):
// section headings and rows, scrolled to keep the selection in view.
func (u *UI) typedBody(gtx layout.Context) layout.Dimensions {
	w := gtx.Constraints.Max.X
	if len(u.items) == 0 {
		h := guikit.Dp(gtx, 64)
		gtx.Constraints = layout.Exact(image.Pt(w, h))
		return layout.Center.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			return u.th.Label(gtx, stRow, u.pal.Dim, i18n.Tf("No results for “%s”", strings.TrimSpace(u.query)))
		})
	}
	// Each element's place.
	type el struct {
		heading string
		item    int
		y, h    int
	}
	var els []el
	y := 0
	prev := ""
	for i, it := range u.items {
		if it.section != prev {
			prev = it.section
			hh := guikit.Dp(gtx, headerH)
			els = append(els, el{heading: sectionName(it.section), item: -1, y: y, h: hh})
			y += hh
		}
		rh := guikit.Dp(gtx, rowH)
		if it.section == "Best match" {
			rh = guikit.Dp(gtx, bestH)
		}
		els = append(els, el{item: i, y: y, h: rh})
		y += rh
	}
	pad := guikit.Dp(gtx, 6)
	total := y + pad
	maxH := guikit.Dp(gtx, resultsH)
	if !u.transparent {
		maxH = gtx.Constraints.Max.Y
	}
	viewH := min(total, maxH)
	// Keep the selection in view; the wheel scrolls too.
	for {
		ev, ok := gtx.Event(pointer.Filter{Target: &u.wheel, Kinds: pointer.Scroll, ScrollY: pointer.ScrollRange{Min: -1 << 20, Max: 1 << 20}})
		if !ok {
			break
		}
		if pe, ok := ev.(pointer.Event); ok {
			u.scroll += int(pe.Scroll.Y)
		}
	}
	if u.reveal {
		u.reveal = false
		for k, e := range els {
			if e.item != u.sel {
				continue
			}
			top := e.y
			if k > 0 && els[k-1].item < 0 {
				top = els[k-1].y // its heading too
			}
			if top < u.scroll {
				u.scroll = top
			}
			if e.y+e.h > u.scroll+viewH-pad {
				u.scroll = e.y + e.h - viewH + pad
			}
		}
	}
	u.scroll = max(0, min(u.scroll, total-viewH))

	size := image.Pt(w, viewH)
	defer clip.Rect{Max: size}.Push(gtx.Ops).Pop()
	event.Op(gtx.Ops, &u.wheel)
	for _, e := range els {
		top := e.y - u.scroll
		if top+e.h <= 0 || top >= viewH {
			continue
		}
		o := op.Offset(image.Pt(0, top)).Push(gtx.Ops)
		g := gtx
		g.Constraints = layout.Exact(image.Pt(w, e.h))
		if e.item < 0 {
			u.sectionHeading(g, e.heading)
		} else {
			u.row(g, e.item, u.items[e.item], u.items[e.item].section == "Best match")
		}
		o.Pop()
	}
	return layout.Dimensions{Size: size}
}

// iconCache keeps the app icons, made into images once, for every window.
type iconCache struct {
	mu      sync.Mutex
	m       map[iconKey]*iconEntry
	load    func(name string, px int) image.Image
	changed func()
	sem     chan struct{}
}

type iconKey struct {
	name string
	px   int
}

type iconEntry struct {
	done bool
	ok   bool
	img  paint.ImageOp
}

func newIconCache(load func(string, int) image.Image, changed func()) *iconCache {
	return &iconCache{m: map[iconKey]*iconEntry{}, load: load, changed: changed, sem: make(chan struct{}, 2)}
}

// forgetMisses drops the names that had no icon, so the next get looks
// for them again (after the apps changed). Found icons and loads in
// flight stay.
func (c *iconCache) forgetMisses() {
	c.mu.Lock()
	defer c.mu.Unlock()
	for k, e := range c.m {
		if e.done && !e.ok {
			delete(c.m, k)
		}
	}
}

// get is the icon for name at px pixels, or false while it loads (in the
// background) or when there is none.
func (c *iconCache) get(name string, px int) (paint.ImageOp, bool) {
	k := iconKey{name, px}
	c.mu.Lock()
	e, have := c.m[k]
	if !have {
		e = &iconEntry{}
		c.m[k] = e
	}
	c.mu.Unlock()
	if have {
		c.mu.Lock()
		defer c.mu.Unlock()
		return e.img, e.done && e.ok
	}
	go func() {
		c.sem <- struct{}{}
		img := c.load(name, px)
		<-c.sem
		c.mu.Lock()
		e.done = true
		if img != nil {
			e.ok = true
			e.img = paint.NewImageOp(img)
		}
		c.mu.Unlock()
		if img != nil && c.changed != nil {
			c.changed()
		}
	}()
	return paint.ImageOp{}, false
}
