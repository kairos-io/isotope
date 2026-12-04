package main

import (
	"image"

	"gioui.org/io/event"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/widget"

	"github.com/kairos-io/sengu/pkg/guikit"
	"github.com/kairos-io/sengu/pkg/i18n"
	"github.com/kairos-io/sengu/pkg/launcher"
)

// The empty state, before anything is typed: the quick settings, the
// one-tap actions and the recent items, in that order.

// maxTiles is the switch grid: two rows of two.
const maxTiles = 4

// maxRecent is the recent rows the empty state shows.
const maxRecent = 3

// installSenguID is the live desktop's first recent item.
const installSenguID = "action:Install Sengu"

// pills are the one-tap actions, in order. A pill whose action the
// session does not have is not shown; Power is always there, since it only
// fills the field.
var pills = []pill{
	{label: i18n.Mark("Screenshot"), id: "action:Capture/whole", key: "Print", glyph: glyphScissors},
	{label: i18n.Mark("Clipboard"), id: "action:Clipboard", glyph: glyphClipboard},
	{label: i18n.Mark("Emoji"), id: "action:Emoji", glyph: glyphEmoji},
	{label: i18n.Mark("Lock"), id: "action:Power/lock", glyph: glyphLock},
	{label: i18n.Mark("Power"), id: "power", glyph: glyphPower},
}

// emptyItems are the empty state's focusable places.
func emptyItems(d Data, recent *launcher.Recent) []item {
	var out []item
	n := 0
	for _, c := range d.Controls {
		if !c.Slider && n < maxTiles {
			out = append(out, item{kind: itTile, ctl: c})
			n++
		}
	}
	for _, c := range d.Controls {
		if c.Slider {
			out = append(out, item{kind: itSlider, ctl: c})
		}
	}
	for _, p := range pills {
		if p.id == "power" {
			out = append(out, item{kind: itPill, pill: p})
			continue
		}
		if d.Live && p.id == "action:Power/lock" {
			continue
		}
		if _, ok := d.find(p.id); ok {
			out = append(out, item{kind: itPill, pill: p})
		}
	}
	for _, r := range recentResults(d, recent) {
		out = append(out, item{kind: itRow, res: r, section: "Recent"})
	}
	return out
}

// recentResults are up to three rows: on live "Install Sengu", then the
// update item, then the recent launches that still resolve.
func recentResults(d Data, recent *launcher.Recent) []launcher.Result {
	var out []launcher.Result
	seen := map[string]bool{}
	add := func(r launcher.Result) {
		if len(out) < maxRecent && !seen[r.ID] {
			seen[r.ID] = true
			out = append(out, r)
		}
	}
	if d.Live {
		if r, ok := d.find(installSenguID); ok {
			add(r)
		}
	}
	if d.Update != nil {
		add(*d.Update)
	}
	for _, id := range recent.IDs() {
		if r, ok := d.find(id); ok {
			add(r)
		}
	}
	return out
}

// defaultSelection is the item selected when the state appears: the first
// result row (the first recent item when nothing is typed), else the first
// item.
func defaultSelection(items []item) int {
	for i, it := range items {
		if it.kind == itRow {
			return i
		}
	}
	return 0
}

// Measures of the empty state, in dp.
const (
	tileH   = 46
	tileGap = 8
	sliderH = 20
	pillH   = 28
)

// emptyBody draws the empty state: switches, sliders, pills, recent rows.
func (u *UI) emptyBody(gtx layout.Context) layout.Dimensions {
	w := gtx.Constraints.Max.X
	var tiles, sliders, pills, rows []int
	for i, it := range u.items {
		switch it.kind {
		case itTile:
			tiles = append(tiles, i)
		case itSlider:
			sliders = append(sliders, i)
		case itPill:
			pills = append(pills, i)
		case itRow:
			rows = append(rows, i)
		}
	}
	var children []layout.FlexChild
	if len(tiles) > 0 {
		children = append(children, rigidMid(func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Top: 12, Left: 14, Right: 14, Bottom: 4}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return u.grid(gtx, tiles, tileH, tileGap, u.tile)
			})
		}))
	}
	if len(sliders) > 0 {
		children = append(children, rigidMid(func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Top: 8, Left: 16, Right: 16, Bottom: 6}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return u.grid(gtx, sliders, sliderH, 24, u.slider)
			})
		}))
	}
	if len(pills) > 0 {
		children = append(children, rigidMid(func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Top: 6, Left: 14, Right: 14, Bottom: 4}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				var fc []layout.FlexChild
				for k, i := range pills {
					if k > 0 {
						fc = append(fc, layout.Rigid(layout.Spacer{Width: 6}.Layout))
					}
					fc = append(fc, rigidMid(func(gtx layout.Context) layout.Dimensions { return u.pillView(gtx, i) }))
				}
				return layout.Flex{}.Layout(gtx, fc...)
			})
		}))
	}
	if len(rows) > 0 {
		children = append(children, rigidMid(func(gtx layout.Context) layout.Dimensions {
			return u.sectionHeading(gtx, sectionName("Recent"))
		}))
		for _, i := range rows {
			children = append(children, rigidMid(func(gtx layout.Context) layout.Dimensions {
				return u.row(gtx, i, u.items[i], false)
			}))
		}
	}
	children = append(children, layout.Rigid(layout.Spacer{Height: 6}.Layout))
	gtx.Constraints.Min = image.Pt(w, 0)
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
}

// grid lays the items idx out two to a row, each h dp tall, gap dp apart.
func (u *UI) grid(gtx layout.Context, idx []int, h, gap float32, cell func(layout.Context, int) layout.Dimensions) layout.Dimensions {
	w := gtx.Constraints.Max.X
	g := guikit.Dp(gtx, gap)
	cw := (w - g) / 2
	ch := guikit.Dp(gtx, h)
	y := 0
	for k, i := range idx {
		col, rowN := k%2, k/2
		y = rowN * (ch + g)
		o := op.Offset(image.Pt(col*(cw+g), y)).Push(gtx.Ops)
		cg := gtx
		cg.Constraints = layout.Exact(image.Pt(cw, ch))
		cell(cg, i)
		o.Pop()
	}
	return layout.Dimensions{Size: image.Pt(w, y+ch)}
}

// focusRing outlines the selected switch, slider or pill once the focus
// left the field.
func (u *UI) focusRing(gtx layout.Context, r image.Rectangle, rad int, i int) {
	if i != u.sel || !u.navigated {
		return
	}
	g := guikit.Dp(gtx, 2)
	guikit.StrokeRRect(gtx, r.Inset(-g), rad+g, float32(g), guikit.Alpha(u.pal.Focus, 0.8))
}

// tile is one quick-settings switch: its icon, name and state.
func (u *UI) tile(gtx layout.Context, i int) layout.Dimensions {
	it := u.items[i]
	c, _ := u.data.control(it.ctl.ID)
	size := gtx.Constraints.Max
	// The right-click target, around the Clickable that takes the left
	// button: a press reaches both.
	defer clip.Rect(image.Rectangle{Max: size}).Push(gtx.Ops).Pop()
	event.Op(gtx.Ops, &u.menus[i])
	return u.clicks[i].Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		r := image.Rectangle{Max: size}
		rad := guikit.Dp(gtx, 12)
		bg, fg, sub := u.pal.Field, u.pal.Text, u.pal.Dim
		if c.On {
			bg, fg, sub = u.pal.Accent, u.pal.OnAccent, guikit.Over(u.pal.Accent, u.pal.OnAccent, 0.68)
		} else if u.clicks[i].Hovered() {
			bg = guikit.Over(bg, u.pal.Text, 0.05)
		}
		guikit.FillRRect(gtx, r, rad, bg)
		u.focusRing(gtx, r, rad, i)
		look := toggleLooks[c.ID]
		if !c.On {
			look.color = tileGraphite
		}
		detail := c.Detail
		if detail == "" && !(c.ID == "dnd" && u.hooks.Cosmic) {
			detail = i18n.T("Off")
			if c.On {
				detail = i18n.T("On")
			}
		}
		title := c.Title
		if c.ID == "dark" {
			title = darkStyle()
		}
		return layout.Inset{Left: 10, Right: 10}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints.Min.Y = gtx.Constraints.Max.Y
			return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
				rigidMid(func(gtx layout.Context) layout.Dimensions {
					px := guikit.Dp(gtx, 26)
					u.drawTile(gtx, look, px, title)
					return layout.Dimensions{Size: image.Pt(px, px)}
				}),
				layout.Rigid(layout.Spacer{Width: 10}.Layout),
				flexMid(func(gtx layout.Context) layout.Dimensions {
					gtx.Constraints.Min.X = 0
					return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
						rigidMid(func(gtx layout.Context) layout.Dimensions { return u.oneLine(gtx, stTile, fg, title) }),
						rigidMid(func(gtx layout.Context) layout.Dimensions {
							if detail == "" {
								return layout.Dimensions{}
							}
							return u.oneLine(gtx, stSmall, sub, detail)
						}),
					)
				}),
			)
		})
	})
}

// slider is volume or brightness: a glyph and a bar; a press or a drag on
// the bar sets it.
func (u *UI) slider(gtx layout.Context, i int) layout.Dimensions {
	it := u.items[i]
	c, _ := u.data.control(it.ctl.ID)
	st := u.sliders[c.ID]
	if st == nil {
		st = &sliderState{}
		u.sliders[c.ID] = st
	}
	size := gtx.Constraints.Max
	gl := guikit.Dp(gtx, 16)
	gap := guikit.Dp(gtx, 10)
	trackX := gl + gap
	tw := max(1, size.X-trackX)
	for {
		ev, ok := gtx.Event(pointer.Filter{Target: st, Kinds: pointer.Press | pointer.Drag | pointer.Release | pointer.Cancel})
		if !ok {
			break
		}
		pe, ok := ev.(pointer.Event)
		if !ok {
			continue
		}
		v := min(1, max(0, float64(pe.Position.X)/float64(tw)))
		switch pe.Kind {
		case pointer.Press:
			st.dragging, st.level = true, v
		case pointer.Drag:
			st.level = v
		case pointer.Release:
			if st.dragging {
				st.dragging = false
				u.setLevel(c.ID, v)
			}
		case pointer.Cancel:
			st.dragging = false
		}
	}
	level := c.Level
	if st.dragging {
		level = st.level
	}
	g := glyphVolume
	if c.ID == "brightness" {
		g = glyphSun
	}
	ink := u.pal.Dim
	if c.ID == "volume" && !c.On {
		ink = u.pal.Ring
	}
	o := op.Offset(image.Pt(0, (size.Y-gl)/2)).Push(gtx.Ops)
	drawGlyph(gtx.Ops, g, float32(gl), ink)
	o.Pop()
	th := guikit.Dp(gtx, 6)
	track := image.Rect(trackX, (size.Y-th)/2, size.X, (size.Y+th)/2)
	guikit.FillRRect(gtx, track, th/2, u.pal.Field)
	fill := track
	fill.Max.X = track.Min.X + int(float64(tw)*level+0.5)
	if fill.Dx() > 0 {
		guikit.FillRRect(gtx, fill, th/2, u.pal.Text)
	}
	u.focusRing(gtx, track.Inset(-guikit.Dp(gtx, 3)), th, i)
	// The bar takes the pointer over the whole cell height.
	area := image.Rect(trackX, 0, size.X, size.Y)
	ao := op.Offset(area.Min).Push(gtx.Ops)
	ac := clip.Rect{Max: area.Size()}.Push(gtx.Ops)
	event.Op(gtx.Ops, st)
	pointer.CursorPointer.Add(gtx.Ops)
	ac.Pop()
	ao.Pop()
	return layout.Dimensions{Size: size}
}

// pillView is one one-tap action.
func (u *UI) pillView(gtx layout.Context, i int) layout.Dimensions {
	p := u.items[i].pill
	gtx.Constraints.Min = image.Point{}
	cl := &u.clicks[i]
	return cl.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		m := op.Record(gtx.Ops)
		d := layout.Inset{Left: 11, Right: 11}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints.Min.Y = guikit.Dp(gtx, pillH)
			gtx.Constraints.Max.Y = gtx.Constraints.Min.Y
			return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
				rigidMid(func(gtx layout.Context) layout.Dimensions {
					px := guikit.Dp(gtx, 14)
					drawGlyph(gtx.Ops, p.glyph, float32(px), u.pal.Text2)
					return layout.Dimensions{Size: image.Pt(px, px)}
				}),
				layout.Rigid(layout.Spacer{Width: 7}.Layout),
				rigidMid(func(gtx layout.Context) layout.Dimensions {
					return widget.Label{MaxLines: 1}.Layout(gtx, u.th.Shaper, stPill.Font(), stPill.Size, i18n.T(p.label), guikit.Material(gtx, u.pal.Text2))
				}),
				rigidMid(func(gtx layout.Context) layout.Dimensions {
					if p.key == "" {
						return layout.Dimensions{}
					}
					return layout.Inset{Left: 7}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
						return u.keyCap(gtx, p.key)
					})
				}),
			)
		})
		call := m.Stop()
		r := image.Rectangle{Max: d.Size}
		bg := guikit.Over(u.pal.Group, u.pal.Text, 0.035)
		if cl.Hovered() {
			bg = guikit.Over(u.pal.Group, u.pal.Text, 0.08)
		}
		guikit.FillRRect(gtx, r, r.Dy()/2, bg)
		guikit.StrokeRRect(gtx, r, r.Dy()/2, 1, guikit.Over(u.pal.Group, u.pal.Text, 0.14))
		u.focusRing(gtx, r, r.Dy()/2, i)
		call.Add(gtx.Ops)
		return d
	})
}
