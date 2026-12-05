package main

import (
	"errors"
	"fmt"
	"image"
	"reflect"
	"strings"
	"sync"
	"testing"
	"time"

	"gioui.org/f32"
	"gioui.org/io/input"
	"gioui.org/io/key"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"

	"github.com/kairos-io/sengu/pkg/guikit"
	"github.com/kairos-io/sengu/pkg/launcher"
)

// fakeControls is a session with every switch and slider.
type fakeControls struct {
	mu      sync.Mutex
	list    []launcher.Control
	toggled []string
	levels  []string
}

func newFakeControls() *fakeControls {
	return &fakeControls{list: []launcher.Control{
		{ID: "wifi", Title: "Wi-Fi", On: true, Detail: "Home-5G"},
		{ID: "bluetooth", Title: "Bluetooth", On: true, Detail: "WH-1000XM5"},
		{ID: "dnd", Title: "Do not disturb"},
		{ID: "dark", Title: "Dark", On: true},
		{ID: "volume", Title: "Volume", Slider: true, Level: 0.62, On: true},
		{ID: "brightness", Title: "Brightness", Slider: true, Level: 0.8, On: true},
	}}
}

func (f *fakeControls) List() []launcher.Control {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]launcher.Control(nil), f.list...)
}

func (f *fakeControls) Toggle(id string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.toggled = append(f.toggled, id)
	for i := range f.list {
		if f.list[i].ID == id {
			f.list[i].On = !f.list[i].On
			return nil
		}
	}
	return errors.New("no such switch")
}

func (f *fakeControls) SetLevel(id string, v float64) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.levels = append(f.levels, fmt.Sprintf("%s %.2f", id, v))
	for i := range f.list {
		if f.list[i].ID == id {
			f.list[i].Level = v
		}
	}
	return nil
}

func (f *fakeControls) Detail(id string) launcher.Command {
	switch id {
	case "wifi":
		return launcher.Command{Argv: []string{"sengu", "system", "network"}}
	}
	return launcher.Command{}
}

// runner records what the UI started.
type runner struct{ ran [][]string }

func (r *runner) run(c launcher.Command) error {
	r.ran = append(r.ran, c.Argv)
	return nil
}

// menuEntries is `sengu-menu --list` on sway.
const menuEntries = "Install apps\nCapture\nEmoji\nNight light\nClipboard\nUpdate\nExtensions\nBackup\nWelcome\nHelp\nPower\n"

func testApp(id, title, detail string) launcher.Result {
	return launcher.Result{ID: "app:" + id + ".desktop", Kind: launcher.KindApp, Title: title, Detail: detail,
		Run: launcher.Command{Argv: []string{strings.ToLower(id)}}}
}

func testApps() []launcher.Result {
	ff := testApp("firefox", "Firefox", "Browse the web")
	ff.Secondary = []launcher.Result{{ID: "app:firefox.desktop#new-private-window", Kind: launcher.KindAction,
		Title: "New private window", Run: launcher.Command{Argv: []string{"firefox", "--private-window"}}}}
	return []launcher.Result{
		testApp("org.gnome.Calculator", "Calculator", "Perform calculations"),
		testApp("org.gnome.Nautilus", "Files", "Access and organize files"),
		ff,
		testApp("sengu-system", "Sengu System", "Updates, network and the system's settings"),
		testApp("foot", "Terminal", "A fast terminal"),
		testApp("org.example.Long", "Visual Studio Code with a deliberately long name that cannot fit on one row of the launcher",
			"An editor whose comment is also far too long to fit beside its title in the best match row of the panel"),
	}
}

// testData is a sway session with an update waiting.
func testData(live bool, ctl *fakeControls) Data {
	list := menuEntries
	if live {
		list = "Install Sengu\n" + list
	}
	d := Data{
		Apps:     testApps(),
		Actions:  launcher.Actions([]byte(list), live),
		Settings: launcher.SettingsFor(live, false),
		Live:     live,
	}
	if ctl != nil {
		d.Controls = ctl.List()
	}
	if !live {
		upd := launcher.Result{ID: "action:update", Kind: launcher.KindAction, Title: "Sengu 1.1 is ready to install",
			Detail: "Restart to finish", Run: launcher.Command{Argv: []string{"sengu", "system", "updates"}}}
		d.Update = &upd
	}
	return d
}

type harness struct {
	t   *testing.T
	u   *UI
	ctl *fakeControls
	run *runner
	r   input.Router
	ops op.Ops
	now time.Time
}

// newHarness is a launcher over d with the recent launches ids (oldest
// first).
func newHarness(t *testing.T, d Data, ctl *fakeControls, ids ...string) *harness {
	t.Helper()
	rec := launcher.OpenRecent(t.TempDir())
	for _, id := range ids {
		if err := rec.Add(id); err != nil {
			t.Fatal(err)
		}
	}
	h := &harness{t: t, ctl: ctl, run: &runner{}, now: time.Date(2026, 12, 4, 14, 32, 0, 0, time.UTC)}
	idx := &Index{}
	idx.Update(func(x *Data) { *x = d })
	hooks := Hooks{Run: h.run.run, Recent: rec, Go: func(f func()) { f() }}
	if ctl != nil {
		hooks.Controls = ctl
	}
	h.u = newUI(testTheme(), guikit.SenguPalette(true), idx, hooks)
	return h
}

var (
	themeOnce sync.Once
	theme     *guikit.Theme
)

// testTheme shares one shaper: parsing the fonts is the slow part.
func testTheme() *guikit.Theme {
	themeOnce.Do(func() { theme = guikit.NewTheme() })
	return theme
}

func (h *harness) gtx() layout.Context {
	h.ops.Reset()
	return layout.Context{
		Ops:         &h.ops,
		Metric:      unit.Metric{PxPerDp: 1, PxPerSp: 1},
		Constraints: layout.Exact(image.Pt(windowW, windowH)),
		Now:         h.now,
		Source:      h.r.Source(),
	}
}

// frame draws one frame and hands its input handlers to the router.
func (h *harness) frame() {
	h.u.Layout(h.gtx())
	h.r.Frame(&h.ops)
}

func (h *harness) frames(n int) {
	for range n {
		h.frame()
	}
}

func (h *harness) press(name key.Name, mods key.Modifiers) {
	h.r.Queue(key.Event{Name: name, Modifiers: mods, State: key.Press}, key.Event{Name: name, Modifiers: mods, State: key.Release})
	h.frames(2)
}

// typeText types s at the end of the field.
func (h *harness) typeText(s string) {
	n := h.u.editor.Len()
	end := n + len([]rune(s))
	// The window moves the caret after the text, as Gio's EditorInsert.
	h.r.Queue(key.EditEvent{Range: key.Range{Start: n, End: n}, Text: s}, key.SelectionEvent{Start: end, End: end})
	h.frames(2)
}

// selectID moves the selection down to the row with id.
func (h *harness) selectID(id string) {
	h.t.Helper()
	for range len(h.u.items) + 1 {
		if it, ok := h.u.selected(); ok && it.res.ID == id {
			return
		}
		h.press(key.NameDownArrow, 0)
	}
	h.t.Fatalf("no row %s in %v", id, rowIDs(h.u.items))
}

func rowIDs(items []item) []string {
	var out []string
	for _, it := range items {
		out = append(out, itemKey(it))
	}
	return out
}

// rowText is what the row shows as its title: the confirmation while it
// waits for the second ↵.
func rowText(u *UI, i int) string {
	it := u.items[i]
	if u.confirm != "" && u.confirm == it.res.ID {
		return it.res.Confirm
	}
	return it.res.Title
}

func TestEmptyStateLayout(t *testing.T) {
	ctl := newFakeControls()
	h := newHarness(t, testData(false, ctl), ctl, "app:org.gnome.Nautilus.desktop", "app:sengu-system.desktop", "app:firefox.desktop")
	h.u.transparent = true
	h.frames(2)
	got := rowIDs(h.u.items)
	want := []string{
		"ctl:wifi", "ctl:bluetooth", "ctl:dnd", "ctl:dark",
		"ctl:volume", "ctl:brightness",
		"pill:action:Capture/whole", "pill:action:Clipboard", "pill:action:Emoji", "pill:action:Power/lock", "pill:power",
		"action:update", "app:firefox.desktop", "app:sengu-system.desktop",
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("empty state\n got %v\nwant %v", got, want)
	}
	if it, _ := h.u.selected(); it.res.ID != "action:update" {
		t.Fatalf("selected %q, want the first recent row", itemKey(it))
	}
	if p := h.u.Panel(); p.Dx() != panelW || p.Dy() > panelMaxH {
		t.Fatalf("panel %v, want %d wide and at most %d tall", p, panelW, panelMaxH)
	}
}

// Fewer switches reflow the grid to what the session has.
func TestEmptyStateReflows(t *testing.T) {
	ctl := newFakeControls()
	ctl.list = []launcher.Control{ctl.list[0], ctl.list[2], ctl.list[3]} // no Bluetooth, no sliders
	h := newHarness(t, testData(false, ctl), ctl)
	h.frames(2)
	got := rowIDs(h.u.items)
	want := []string{"ctl:wifi", "ctl:dnd", "ctl:dark",
		"pill:action:Capture/whole", "pill:action:Clipboard", "pill:action:Emoji", "pill:action:Power/lock", "pill:power",
		"action:update"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("empty state\n got %v\nwant %v", got, want)
	}
}

func TestTypingShowsSections(t *testing.T) {
	ctl := newFakeControls()
	h := newHarness(t, testData(false, ctl), ctl)
	h.frames(2)
	h.typeText("scr")
	if h.u.query != "scr" || len(h.u.items) == 0 {
		t.Fatalf("query %q, %d rows", h.u.query, len(h.u.items))
	}
	first := h.u.items[0]
	if first.section != "Best match" || first.res.Title != "Take a screenshot" {
		t.Fatalf("first row %q in %q, want Take a screenshot in Best match", first.res.Title, first.section)
	}
	if h.u.sel != 0 {
		t.Fatalf("selection %d, want the best match", h.u.sel)
	}
	var sections []string
	for _, it := range h.u.items {
		if len(sections) == 0 || sections[len(sections)-1] != it.section {
			sections = append(sections, it.section)
		}
	}
	if sections[0] != "Best match" || sections[1] != "Actions" {
		t.Fatalf("sections %v", sections)
	}
}

func TestConfirmPowerOff(t *testing.T) {
	ctl := newFakeControls()
	h := newHarness(t, testData(false, ctl), ctl)
	h.frames(2)
	h.typeText("power")
	h.selectID("action:Power/poweroff")
	h.press(key.NameReturn, 0)
	if got := rowText(h.u, h.u.sel); got != "Press ↵ again to power off" {
		t.Fatalf("after one ↵ the row says %q", got)
	}
	if len(h.run.ran) != 0 || h.u.Closed() {
		t.Fatalf("one ↵ ran %v (closed %v)", h.run.ran, h.u.Closed())
	}
	h.press(key.NameReturn, 0)
	if !reflect.DeepEqual(h.run.ran, [][]string{{"sengu-menu", "Power", "poweroff"}}) || !h.u.Closed() {
		t.Fatalf("two ↵ ran %v (closed %v)", h.run.ran, h.u.Closed())
	}

	// Moving away cancels.
	h = newHarness(t, testData(false, ctl), ctl)
	h.frames(2)
	h.typeText("power")
	h.selectID("action:Power/poweroff")
	h.press(key.NameReturn, 0)
	h.press(key.NameDownArrow, 0)
	if h.u.confirm != "" {
		t.Fatal("moving the selection did not cancel the confirmation")
	}
	h.press(key.NameUpArrow, 0)
	if got := rowText(h.u, h.u.sel); got != "Power off" {
		t.Fatalf("back on the row it says %q", got)
	}
	if len(h.run.ran) != 0 {
		t.Fatalf("ran %v", h.run.ran)
	}

	// Esc cancels too, and keeps the field.
	h.press(key.NameReturn, 0)
	h.press(key.NameEscape, 0)
	if h.u.confirm != "" || h.u.query != "power" || h.u.Closed() {
		t.Fatalf("Esc: confirm %q, query %q, closed %v", h.u.confirm, h.u.query, h.u.Closed())
	}
}

// Lock and Suspend run at once.
func TestLockRunsAtOnce(t *testing.T) {
	ctl := newFakeControls()
	h := newHarness(t, testData(false, ctl), ctl)
	h.frames(2)
	h.typeText("power")
	h.selectID("action:Power/lock")
	h.press(key.NameReturn, 0)
	if !reflect.DeepEqual(h.run.ran, [][]string{{"sengu-menu", "Power", "lock"}}) {
		t.Fatalf("ran %v", h.run.ran)
	}
}

func TestEscClearsThenCloses(t *testing.T) {
	ctl := newFakeControls()
	h := newHarness(t, testData(false, ctl), ctl)
	h.frames(2)
	h.typeText("fire")
	h.press(key.NameEscape, 0)
	if h.u.query != "" || h.u.editor.Text() != "" || h.u.Closed() {
		t.Fatalf("first Esc: query %q, field %q, closed %v", h.u.query, h.u.editor.Text(), h.u.Closed())
	}
	if h.u.items[0].kind != itTile {
		t.Fatal("first Esc did not bring the empty state back")
	}
	h.press(key.NameEscape, 0)
	if !h.u.Closed() {
		t.Fatal("Esc on an empty field did not close")
	}
}

func TestPowerPillFillsField(t *testing.T) {
	ctl := newFakeControls()
	h := newHarness(t, testData(false, ctl), ctl)
	h.frames(2)
	for range 20 {
		if it, _ := h.u.selected(); it.kind == itPill && it.pill.id == "power" {
			break
		}
		h.press(key.NameUpArrow, 0)
	}
	h.press(key.NameReturn, 0)
	if h.u.editor.Text() != "power" || h.u.query != "power" {
		t.Fatalf("field %q after the Power pill", h.u.editor.Text())
	}
	n := 0
	for _, it := range h.u.items {
		if strings.HasPrefix(it.res.ID, "action:Power/") {
			n++
		}
	}
	if n != 5 || len(h.run.ran) != 0 {
		t.Fatalf("%d power rows, ran %v", n, h.run.ran)
	}
}

func TestLiveState(t *testing.T) {
	ctl := newFakeControls()
	h := newHarness(t, testData(true, ctl), ctl, "app:firefox.desktop")
	h.frames(2)
	var rows []string
	for _, it := range h.u.items {
		if it.kind == itPill && it.pill.id == "action:Power/lock" {
			t.Fatal("the live state has a Lock pill")
		}
		if it.kind == itRow {
			rows = append(rows, it.res.ID)
		}
	}
	if len(rows) == 0 || rows[0] != installSenguID {
		t.Fatalf("live recent rows %v, want Install Sengu first", rows)
	}
	h.typeText("install sengu")
	if h.u.items[0].res.ID != installSenguID {
		t.Fatalf("first result %q, want Install Sengu", h.u.items[0].res.ID)
	}
}

func TestToggleRowSpace(t *testing.T) {
	ctl := newFakeControls()
	h := newHarness(t, testData(false, ctl), ctl)
	h.frames(2)
	h.typeText("dark")
	// The focus moves off the field to the switch row.
	h.press(key.NameDownArrow, 0)
	h.press(key.NameUpArrow, 0)
	h.selectID("toggle:dark")
	h.r.Queue(key.Event{Name: key.NameSpace, State: key.Press}, key.EditEvent{Range: key.Range{Start: 4, End: 4}, Text: " "},
		key.Event{Name: key.NameSpace, State: key.Release})
	h.frames(3)
	if !reflect.DeepEqual(ctl.toggled, []string{"dark"}) {
		t.Fatalf("toggled %v", ctl.toggled)
	}
	if h.u.query != "dark" || h.u.editor.Text() != "dark" {
		t.Fatalf("the space reached the field: %q", h.u.editor.Text())
	}
	if c, _ := h.u.data.control("dark"); c.On {
		t.Fatal("the row still shows dark style on")
	}
}

// A space typed with the focus in the field is text.
func TestSpaceInFieldTypes(t *testing.T) {
	ctl := newFakeControls()
	h := newHarness(t, testData(false, ctl), ctl)
	h.frames(2)
	h.typeText("dark")
	h.r.Queue(key.Event{Name: key.NameSpace, State: key.Press}, key.EditEvent{Range: key.Range{Start: 4, End: 4}, Text: " "})
	h.frames(2)
	if h.u.query != "dark " || len(ctl.toggled) != 0 {
		t.Fatalf("query %q, toggled %v", h.u.query, ctl.toggled)
	}
}

func TestTileFlipsAndSliderSteps(t *testing.T) {
	ctl := newFakeControls()
	h := newHarness(t, testData(false, ctl), ctl)
	h.frames(2)
	for range 20 {
		if it, _ := h.u.selected(); it.kind == itTile && it.ctl.ID == "wifi" {
			break
		}
		h.press(key.NameDownArrow, 0)
	}
	h.press(key.NameSpace, 0)
	h.press(key.NameDownArrow, 0) // Bluetooth
	h.press(key.NameReturn, 0)
	if !reflect.DeepEqual(ctl.toggled, []string{"wifi", "bluetooth"}) {
		t.Fatalf("toggled %v", ctl.toggled)
	}
	for range 3 {
		h.press(key.NameDownArrow, 0)
	}
	if it, _ := h.u.selected(); it.kind != itSlider || it.ctl.ID != "volume" {
		t.Fatalf("selected %q, want the volume slider", itemKey(it))
	}
	h.press(key.NameRightArrow, 0)
	h.press(key.NameLeftArrow, 0)
	h.press(key.NameLeftArrow, 0)
	if !reflect.DeepEqual(ctl.levels, []string{"volume 0.67", "volume 0.62", "volume 0.57"}) {
		t.Fatalf("levels %v", ctl.levels)
	}
	if h.u.query != "" {
		t.Fatalf("the arrows reached the field: %q", h.u.query)
	}
}

func TestCtrlNPMove(t *testing.T) {
	ctl := newFakeControls()
	h := newHarness(t, testData(false, ctl), ctl)
	h.frames(2)
	h.typeText("s")
	h.press("N", key.ModCtrl)
	if h.u.sel != 1 {
		t.Fatalf("Ctrl+N: selection %d", h.u.sel)
	}
	h.press("P", key.ModCtrl)
	if h.u.sel != 0 || h.u.query != "s" {
		t.Fatalf("Ctrl+P: selection %d, query %q", h.u.sel, h.u.query)
	}
}

// Tab opens a row's desktop actions, and a switch's settings page.
func TestTabOpensSecondaryActions(t *testing.T) {
	ctl := newFakeControls()
	h := newHarness(t, testData(false, ctl), ctl)
	h.frames(2)
	h.typeText("firefox")
	h.press(key.NameTab, 0)
	if h.u.secondary == nil || len(h.u.items) != 1 || h.u.items[0].res.Title != "New private window" {
		t.Fatalf("Tab: %v", rowIDs(h.u.items))
	}
	h.press(key.NameEscape, 0)
	if h.u.secondary != nil || h.u.query != "firefox" {
		t.Fatal("Esc did not go back to the results")
	}
	h.press(key.NameTab, 0)
	h.press(key.NameReturn, 0)
	if !reflect.DeepEqual(h.run.ran, [][]string{{"firefox", "--private-window"}}) {
		t.Fatalf("ran %v", h.run.ran)
	}

	h = newHarness(t, testData(false, ctl), ctl)
	h.frames(2)
	for range 20 {
		if it, _ := h.u.selected(); it.kind == itTile && it.ctl.ID == "wifi" {
			break
		}
		h.press(key.NameDownArrow, 0)
	}
	h.press(key.NameTab, 0)
	h.press(key.NameReturn, 0)
	if !reflect.DeepEqual(h.run.ran, [][]string{{"sengu", "system", "network"}}) {
		t.Fatalf("Wi-Fi's Tab ran %v", h.run.ran)
	}
}

// findTile hovers down the window until the tile with id is under the
// pointer, and returns that point.
func (h *harness) findTile(id string) f32.Point {
	h.t.Helper()
	i := -1
	for j, it := range h.u.items {
		if it.kind == itTile && it.ctl.ID == id {
			i = j
		}
	}
	if i < 0 {
		h.t.Fatalf("no %s tile", id)
	}
	for x := float32(windowW) / 4; x < windowW; x += windowW / 2 {
		for y := float32(0); y < windowH; y += 8 {
			p := f32.Pt(x, y)
			h.r.Queue(pointer.Event{Kind: pointer.Move, Source: pointer.Mouse, Position: p})
			h.frame()
			if h.u.clicks[i].Hovered() {
				return p
			}
		}
	}
	h.t.Fatalf("the %s tile is nowhere", id)
	return f32.Point{}
}

func (h *harness) click(p f32.Point, b pointer.Buttons) {
	h.r.Queue(
		pointer.Event{Kind: pointer.Press, Source: pointer.Mouse, Position: p, Buttons: b},
		pointer.Event{Kind: pointer.Release, Source: pointer.Mouse, Position: p},
	)
	h.frames(2)
}

// A right-click on a switch tile opens its detail, as Tab does; it does
// not flip the switch. A left-click flips it.
func TestRightClickTileOpensDetail(t *testing.T) {
	ctl := newFakeControls()
	h := newHarness(t, testData(false, ctl), ctl)
	h.frames(2)
	p := h.findTile("wifi")
	h.click(p, pointer.ButtonSecondary)
	if h.u.secondary == nil || h.u.secondary.ID != "toggle:wifi" {
		t.Fatalf("right-click: secondary %+v, items %v", h.u.secondary, rowIDs(h.u.items))
	}
	if len(ctl.toggled) != 0 {
		t.Fatalf("right-click toggled %v", ctl.toggled)
	}
	h.press(key.NameReturn, 0)
	if !reflect.DeepEqual(h.run.ran, [][]string{{"sengu", "system", "network"}}) {
		t.Fatalf("ran %v", h.run.ran)
	}

	h = newHarness(t, testData(false, ctl), ctl)
	h.frames(2)
	h.click(h.findTile("wifi"), pointer.ButtonPrimary)
	if h.u.secondary != nil || !reflect.DeepEqual(ctl.toggled, []string{"wifi"}) {
		t.Fatalf("left-click: secondary %v, toggled %v", h.u.secondary, ctl.toggled)
	}
}

// A launch remembers the result and closes the window.
func TestLaunchAddsRecent(t *testing.T) {
	ctl := newFakeControls()
	h := newHarness(t, testData(false, ctl), ctl)
	h.frames(2)
	h.typeText("files")
	h.press(key.NameReturn, 0)
	if !reflect.DeepEqual(h.run.ran, [][]string{{"org.gnome.nautilus"}}) || !h.u.Closed() {
		t.Fatalf("ran %v, closed %v", h.run.ran, h.u.Closed())
	}
	if ids := h.u.hooks.Recent.IDs(); len(ids) == 0 || ids[0] != "app:org.gnome.Nautilus.desktop" {
		t.Fatalf("recent %v", ids)
	}
}

// A failed start keeps the window open and says why.
func TestLaunchFailureShows(t *testing.T) {
	ctl := newFakeControls()
	h := newHarness(t, testData(false, ctl), ctl)
	h.u.hooks.Run = func(launcher.Command) error { return errors.New("no such file") }
	h.frames(2)
	h.typeText("files")
	h.press(key.NameReturn, 0)
	if h.u.Closed() || !strings.Contains(h.u.status, "no such file") {
		t.Fatalf("closed %v, status %q", h.u.Closed(), h.u.status)
	}
}

// The window can only be given keys once its first frame is drawn (the
// compositor focuses a surface once it is mapped), and the field must
// already have the focus then: the first key typed after the first frame,
// before the second, lands in the field.
func TestFirstKeyNotLost(t *testing.T) {
	ctl := newFakeControls()
	h := newHarness(t, testData(false, ctl), ctl)
	h.frame()
	h.r.Queue(key.EditEvent{Range: key.Range{}, Text: "f"})
	h.frame()
	if h.u.editor.Text() != "f" || h.u.query != "f" {
		t.Fatalf("field %q, query %q after the first key", h.u.editor.Text(), h.u.query)
	}
	// New data from the index (a background refresh) keeps the text.
	h.u.idx.Update(func(d *Data) { d.Update = nil })
	h.frames(2)
	if h.u.editor.Text() != "f" {
		t.Fatalf("a refresh cleared the field: %q", h.u.editor.Text())
	}
}

// Every state fits the window: the empty states and the longest result
// list, floating and square; a square panel is only as tall as its content.
func TestPanelFitsWindow(t *testing.T) {
	ctl := newFakeControls()
	for _, tr := range []bool{true, false} {
		for _, q := range []string{"", "s", "e", "power"} {
			for _, live := range []bool{false, true} {
				h := newHarness(t, testData(live, ctl), ctl, "app:firefox.desktop", "app:sengu-system.desktop", "app:foot.desktop")
				h.u.transparent = tr
				h.frames(2)
				if q != "" {
					h.typeText(q)
				}
				p := h.u.Panel()
				t.Logf("transparent %v live %v query %q: panel %dx%d", tr, live, q, p.Dx(), p.Dy())
				if tr && (p.Dx() != panelW || p.Dy() > panelMaxH || p.Min.Y != shadowM) {
					t.Errorf("transparent, query %q: panel %v does not fit %dx%d", q, p, panelW, panelMaxH)
				}
				// Square (i3): the window's width, from its top-left
				// corner, as tall as the content and never taller than
				// the window, which then takes that height (fitWindow).
				if !tr && (p.Min != (image.Point{}) || p.Dx() != windowW || p.Dy() <= 0 || p.Dy() > windowH) {
					t.Errorf("square, query %q: panel %v, want the window's width from 0,0, at most %d tall", q, p, windowH)
				}
			}
		}
	}
	// The tallest state is the measure of the window.
	h := newHarness(t, testData(false, ctl), ctl, "app:firefox.desktop", "app:sengu-system.desktop")
	h.u.transparent = true
	h.frames(2)
	if p := h.u.Panel(); p.Dy() != panelMaxH {
		t.Errorf("the full empty state is %d tall; panelMaxH says %d", p.Dy(), panelMaxH)
	}
}

// The first frame of a Show, over 300 apps, is quick to build; so is a
// typed query.
func TestShowLatency(t *testing.T) {
	ctl := newFakeControls()
	d := testData(false, ctl)
	for i := range 300 {
		d.Apps = append(d.Apps, testApp(fmt.Sprintf("app%03d", i), fmt.Sprintf("Application %03d", i), "A test app with a comment"))
	}
	testTheme() // the fonts are parsed once per process, before any Show
	// The fastest of a few runs: a shared CI runner under -race can stall
	// any one of them.
	first, typed := time.Hour, time.Hour
	for range 5 {
		var r input.Router
		start := time.Now()
		h := &harness{t: t, run: &runner{}, now: time.Now()}
		idx := &Index{}
		idx.Update(func(x *Data) { *x = d })
		h.u = newUI(testTheme(), guikit.SenguPalette(true), idx, Hooks{Controls: ctl, Run: h.run.run, Go: func(f func()) { f() }})
		h.u.Layout(h.gtx())
		r.Frame(&h.ops)
		first = min(first, time.Since(start))
		start = time.Now()
		h.u.fill("app")
		h.u.Layout(h.gtx())
		typed = min(typed, time.Since(start))
	}
	t.Logf("first frame %v, typed frame %v (fastest of 5)", first, typed)
	if first > 30*time.Millisecond {
		t.Errorf("the first frame took %v, want under 30ms", first)
	}
	if typed > 30*time.Millisecond {
		t.Errorf("a typed frame took %v, want under 30ms", typed)
	}
}

func TestTerminalEntriesRunInATerminal(t *testing.T) {
	c := launcher.Command{Argv: []string{"htop"}, Terminal: true}
	for desktop, want := range map[string][]string{
		"sway":   {"foot", "-e", "htop"},
		"niri":   {"foot", "-e", "htop"},
		"i3":     {"st", "-e", "htop"},
		"cosmic": {"cosmic-term", "-e", "htop"},
	} {
		if got := commandArgv(c, desktop); !reflect.DeepEqual(got, want) {
			t.Errorf("%s: %v, want %v", desktop, got, want)
		}
	}
	if got := commandArgv(launcher.Command{Argv: []string{"firefox"}}, "sway"); !reflect.DeepEqual(got, []string{"firefox"}) {
		t.Errorf("a GUI app got %v", got)
	}
}

func TestSessionDesktop(t *testing.T) {
	read := func(body string) func(string) ([]byte, error) {
		return func(string) ([]byte, error) {
			if body == "" {
				return nil, errors.New("missing")
			}
			return []byte(body), nil
		}
	}
	env := func(v string) func(string) string { return func(string) string { return v } }
	cases := []struct {
		file, xdg, want string
	}{
		{"SESSION=cosmic\nDESKTOP_NAME=COSMIC\nDISPLAY_NAME=Wayland\n", "", "cosmic"},
		{"# comment\nSESSION=sway\nDESKTOP_NAME=Sway\n", "", "sway"},
		{"SESSION=niri\n", "", "niri"},
		{"", "COSMIC:GNOME", "cosmic"},
		{"", "", ""},
	}
	for _, c := range cases {
		if got := sessionDesktop(read(c.file), env(c.xdg)); got != c.want {
			t.Errorf("%q / %q: %q, want %q", c.file, c.xdg, got, c.want)
		}
	}
}

func TestParseArgs(t *testing.T) {
	for _, c := range []struct {
		args       []string
		daemon, ok bool
	}{
		{nil, false, true},
		{[]string{"--daemon"}, true, true},
		{[]string{"--nonsense"}, false, false},
		{[]string{"--daemon", "x"}, false, false},
	} {
		if d, ok := parseArgs(c.args); d != c.daemon || ok != c.ok {
			t.Errorf("%v: %v %v", c.args, d, ok)
		}
	}
}

// A name with no icon is not looked up again until forgetMisses (the apps
// changed); then the icon installed since shows.
func TestIconCacheForgetsMisses(t *testing.T) {
	var mu sync.Mutex
	loads, have := 0, false
	load := func(name string, px int) image.Image {
		mu.Lock()
		defer mu.Unlock()
		loads++
		if !have {
			return nil
		}
		return image.NewNRGBA(image.Rect(0, 0, px, px))
	}
	nloads := func() int { mu.Lock(); defer mu.Unlock(); return loads }
	c := newIconCache(load, nil)
	done := func() bool {
		c.mu.Lock()
		defer c.mu.Unlock()
		e := c.m[iconKey{"org.new.App", 32}]
		return e != nil && e.done
	}
	if _, ok := c.get("org.new.App", 32); ok {
		t.Fatal("icon before load")
	}
	waitFor(t, "first load", done)
	if _, ok := c.get("org.new.App", 32); ok || nloads() != 1 {
		t.Fatalf("miss: ok %v, loads %d", ok, nloads())
	}
	mu.Lock()
	have = true
	mu.Unlock()
	c.forgetMisses()
	c.get("org.new.App", 32)
	waitFor(t, "second load", done)
	if _, ok := c.get("org.new.App", 32); !ok || nloads() != 2 {
		t.Fatalf("after forgetMisses: ok %v, loads %d", ok, nloads())
	}
	// A found icon stays.
	c.forgetMisses()
	if _, ok := c.get("org.new.App", 32); !ok || nloads() != 2 {
		t.Fatalf("hit dropped: ok %v, loads %d", ok, nloads())
	}
}
