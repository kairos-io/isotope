package main

import (
	"strings"

	"gioui.org/io/event"
	"gioui.org/io/key"
	"gioui.org/io/pointer"
	"gioui.org/layout"
)

// The keys (the spec's Keys section): Esc clears the field, then closes;
// ↑↓ and Ctrl+N/P move; ↵ runs; Tab opens the secondary actions; Space
// flips a focused switch; ←→ change a focused slider by 5%. Everything
// else is typing, which goes to the field: it keeps the keyboard focus, and
// these filters, read before the field's own, take only these keys.

// sliderStep is ←→ on a slider.
const sliderStep = 0.05

func (u *UI) handleKeys(gtx layout.Context) {
	filters := []event.Filter{
		key.Filter{Name: key.NameEscape},
		key.Filter{Name: key.NameUpArrow},
		key.Filter{Name: key.NameDownArrow},
		key.Filter{Name: key.NameReturn, Optional: key.ModShift},
		key.Filter{Name: key.NameEnter, Optional: key.ModShift},
		key.Filter{Name: key.NameTab, Optional: key.ModShift},
		key.Filter{Name: "N", Required: key.ModCtrl},
		key.Filter{Name: "P", Required: key.ModCtrl},
	}
	if u.onSlider() {
		filters = append(filters, key.Filter{Name: key.NameLeftArrow}, key.Filter{Name: key.NameRightArrow})
	}
	if u.onSwitch() {
		filters = append(filters, key.Filter{Name: key.NameSpace})
	}
	if u.swallow > 0 {
		u.swallow--
	}
	for {
		ev, ok := gtx.Event(filters...)
		if !ok {
			break
		}
		e, ok := ev.(key.Event)
		if !ok || e.State != key.Press {
			continue
		}
		switch e.Name {
		case key.NameEscape:
			u.esc()
		case key.NameUpArrow, "P":
			u.move(-1)
		case key.NameDownArrow, "N":
			u.move(1)
		case key.NameReturn, key.NameEnter:
			u.enter()
		case key.NameTab:
			u.tab()
		case key.NameSpace:
			if u.onSwitch() {
				u.space()
				// Gio's xkb backend delivers one press of Space twice: as
				// this key.Event and as an EditEvent that types " " into
				// the field. handleEditor drops that space in the next
				// two frames; TestToggleRowSpace and TestSpaceInFieldTypes
				// pin both sides.
				u.swallow = 2
			}
		case key.NameLeftArrow:
			if u.onSlider() {
				u.step(-sliderStep)
			}
		case key.NameRightArrow:
			if u.onSlider() {
				u.step(sliderStep)
			}
		}
	}
}

// handleEditor reads the field: new text is a new query.
func (u *UI) handleEditor(gtx layout.Context) {
	for {
		if _, ok := u.editor.Update(gtx); !ok {
			break
		}
	}
	txt := u.editor.Text()
	if txt == u.query {
		return
	}
	if u.swallow > 0 && droppedSpace(txt, u.query) {
		s, e := u.editor.Selection()
		u.editor.SetText(u.query)
		u.editor.SetCaret(max(0, s-1), max(0, e-1))
		return
	}
	u.setQuery(txt)
}

// droppedSpace says whether txt is old with one space added.
func droppedSpace(txt, old string) bool {
	if len(txt) != len(old)+1 {
		return false
	}
	i := strings.Index(txt, " ")
	for i >= 0 {
		if txt[:i]+txt[i+1:] == old {
			return true
		}
		j := strings.Index(txt[i+1:], " ")
		if j < 0 {
			break
		}
		i += j + 1
	}
	return false
}

// handleClicks runs what was clicked in the last frame: a row or pill
// as ↵, a switch flips.
// menuTag is a tile's right-click target. It has a size, so that each
// one has an address of its own.
type menuTag struct{ _ byte }

func (u *UI) handleClicks(gtx layout.Context) {
	for i, it := range u.items {
		if it.kind != itTile || i >= len(u.menus) {
			continue
		}
		for {
			ev, ok := gtx.Event(pointer.Filter{Target: &u.menus[i], Kinds: pointer.Press})
			if !ok {
				break
			}
			// A right-click on a switch opens its detail, as Tab does.
			if pe, ok := ev.(pointer.Event); ok && pe.Buttons.Contain(pointer.ButtonSecondary) {
				u.sel = i
				u.tab()
				return
			}
		}
	}
	for i := range u.items {
		if i >= len(u.clicks) || !u.clicks[i].Clicked(gtx) {
			continue
		}
		it := u.items[i]
		u.sel = i
		switch it.kind {
		case itTile:
			u.flip(it.ctl.ID)
		case itPill, itRow:
			u.enter()
		}
		return
	}
}
