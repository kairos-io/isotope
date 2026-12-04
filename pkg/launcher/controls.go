package launcher

import (
	"context"
	"fmt"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/godbus/dbus/v5"

	"github.com/kairos-io/sengu/pkg/appearance"
)

// Control is one switch or slider the empty launcher shows.
type Control struct {
	ID, Title, Detail string
	On                bool
	Level             float64 // sliders, 0..1
	Slider            bool
}

// Controls drives the quick settings the session can drive.
type Controls interface {
	// List returns the available controls in a stable order: wifi,
	// bluetooth, dnd, dark, volume, brightness.
	List() []Control
	// Toggle flips "wifi", "bluetooth", "dnd" or "dark".
	Toggle(id string) error
	// SetLevel sets "volume" or "brightness" to v (0..1).
	SetLevel(id string, v float64) error
	// Detail is the command that opens the control's page.
	Detail(id string) Command
}

const dbusTimeout = 2 * time.Second

type controls struct {
	sys     *dbus.Conn
	session *dbus.Conn // kept for session-bus backends; none needs it yet
	r       appearance.Runner
	desktop string
	home    string
	sysRoot string // "/sys", a temp dir in tests
}

// NewControls reads and drives NetworkManager, BlueZ and logind on sys,
// wpctl, the notification server's ctl and gsettings through r.
func NewControls(sys, session *dbus.Conn, r appearance.Runner, desktop string, home string) Controls {
	return &controls{sys: sys, session: session, r: r, desktop: desktop, home: home, sysRoot: "/sys"}
}

const (
	nmName  = "org.freedesktop.NetworkManager"
	nmPath  = dbus.ObjectPath("/org/freedesktop/NetworkManager")
	bzName  = "org.bluez"
	sinkArg = "@DEFAULT_AUDIO_SINK@"
)

func (c *controls) isCosmic() bool { return strings.EqualFold(c.desktop, "cosmic") }

func (c *controls) List() []Control {
	var out []Control
	if on, detail, ok := c.wifi(); ok {
		out = append(out, Control{ID: "wifi", Title: "Wi-Fi", On: on, Detail: detail})
	}
	if on, detail, ok := c.bluetooth(); ok {
		out = append(out, Control{ID: "bluetooth", Title: "Bluetooth", On: on, Detail: detail})
	}
	out = append(out, Control{ID: "dnd", Title: "Do not disturb", On: c.dnd()})
	out = append(out, Control{ID: "dark", Title: "Dark",
		On: appearance.ReadColorScheme(c.r, c.home, appearance.Desktop(strings.ToLower(c.desktop)))})
	if lvl, muted, ok := c.volume(); ok {
		d := ""
		if muted {
			d = "Muted"
		}
		out = append(out, Control{ID: "volume", Title: "Volume", Slider: true, Level: lvl, On: !muted, Detail: d})
	}
	if lvl, ok := c.brightness(); ok {
		out = append(out, Control{ID: "brightness", Title: "Brightness", Slider: true, Level: lvl, On: true})
	}
	return out
}

func (c *controls) Toggle(id string) error {
	switch id {
	case "wifi":
		on, _, ok := c.wifi()
		if !ok {
			return fmt.Errorf("Wi-Fi is not available")
		}
		return c.setProp(nmName, nmPath, nmName, "WirelessEnabled", !on)
	case "bluetooth":
		path, err := c.adapter()
		if err != nil {
			return err
		}
		on, _, _ := c.bluetooth()
		return c.setProp(bzName, path, "org.bluez.Adapter1", "Powered", !on)
	case "dnd":
		_, err := c.run("sengu-notify-key", "dnd")
		return err
	case "dark":
		d := appearance.Desktop(strings.ToLower(c.desktop))
		return appearance.SetColorScheme(c.r, c.home, d, !appearance.ReadColorScheme(c.r, c.home, d))
	}
	return fmt.Errorf("%q is not a switch", id)
}

func (c *controls) SetLevel(id string, v float64) error {
	v = math.Max(0, math.Min(1, v))
	switch id {
	case "volume":
		_, err := c.run("wpctl", "set-volume", sinkArg, fmt.Sprintf("%d%%", int(math.Round(v*100))))
		return err
	case "brightness":
		return c.setBrightness(v)
	}
	return fmt.Errorf("%q is not a slider", id)
}

func (c *controls) Detail(id string) Command {
	switch id {
	case "wifi":
		return Command{Argv: []string{"sengu", "system", "network"}}
	case "bluetooth":
		return Command{Argv: []string{"sengu", "system", "bluetooth"}}
	}
	return Command{}
}

func (c *controls) run(name string, args ...string) ([]byte, error) {
	ctx, cancel := context.WithTimeout(context.Background(), dbusTimeout)
	defer cancel()
	return c.r.Run(ctx, name, args...)
}

// --- D-Bus helpers

func (c *controls) obj(name string, path dbus.ObjectPath) dbus.BusObject {
	return c.sys.Object(name, path)
}

func (c *controls) call(o dbus.BusObject, method string, ret []any, args ...any) error {
	ctx, cancel := context.WithTimeout(context.Background(), dbusTimeout)
	defer cancel()
	return o.CallWithContext(ctx, method, 0, args...).Store(ret...)
}

func (c *controls) getProp(name string, path dbus.ObjectPath, iface, prop string) (dbus.Variant, error) {
	var v dbus.Variant
	err := c.call(c.obj(name, path), "org.freedesktop.DBus.Properties.Get", []any{&v}, iface, prop)
	return v, err
}

func (c *controls) setProp(name string, path dbus.ObjectPath, iface, prop string, val any) error {
	if c.sys == nil {
		return fmt.Errorf("no system bus")
	}
	return c.call(c.obj(name, path), "org.freedesktop.DBus.Properties.Set", nil, iface, prop, dbus.MakeVariant(val))
}

// --- Wi-Fi

func (c *controls) wifi() (on bool, detail string, ok bool) {
	if c.sys == nil {
		return
	}
	var devs []dbus.ObjectPath
	if err := c.call(c.obj(nmName, nmPath), nmName+".GetDevices", []any{&devs}); err != nil {
		return
	}
	var wifi dbus.ObjectPath
	for _, d := range devs {
		t, err := c.getProp(nmName, d, nmName+".Device", "DeviceType")
		if err != nil {
			continue
		}
		if n, _ := t.Value().(uint32); n == 2 { // NM_DEVICE_TYPE_WIFI
			wifi = d
			break
		}
	}
	if wifi == "" {
		return
	}
	v, err := c.getProp(nmName, nmPath, nmName, "WirelessEnabled")
	if err != nil {
		return
	}
	on, _ = v.Value().(bool)
	ok = true
	if !on {
		return
	}
	if ac, err := c.getProp(nmName, wifi, nmName+".Device", "ActiveConnection"); err == nil {
		if p, _ := ac.Value().(dbus.ObjectPath); p != "" && p != "/" {
			if id, err := c.getProp(nmName, p, nmName+".Connection.Active", "Id"); err == nil {
				detail, _ = id.Value().(string)
			}
		}
	}
	return
}

// --- Bluetooth

func (c *controls) managed() (map[dbus.ObjectPath]map[string]map[string]dbus.Variant, error) {
	var m map[dbus.ObjectPath]map[string]map[string]dbus.Variant
	err := c.call(c.obj(bzName, "/"), "org.freedesktop.DBus.ObjectManager.GetManagedObjects", []any{&m})
	return m, err
}

func sortedPaths(m map[dbus.ObjectPath]map[string]map[string]dbus.Variant) []dbus.ObjectPath {
	var ps []dbus.ObjectPath
	for p := range m {
		ps = append(ps, p)
	}
	sort.Slice(ps, func(i, j int) bool { return ps[i] < ps[j] })
	return ps
}

func (c *controls) adapter() (dbus.ObjectPath, error) {
	if c.sys == nil {
		return "", fmt.Errorf("no system bus")
	}
	m, err := c.managed()
	if err != nil {
		return "", err
	}
	for _, p := range sortedPaths(m) {
		if _, ok := m[p]["org.bluez.Adapter1"]; ok {
			return p, nil
		}
	}
	return "", fmt.Errorf("no Bluetooth adapter")
}

func (c *controls) bluetooth() (on bool, detail string, ok bool) {
	if c.sys == nil {
		return
	}
	m, err := c.managed()
	if err != nil {
		return
	}
	found := false
	for _, p := range sortedPaths(m) {
		if a, has := m[p]["org.bluez.Adapter1"]; has && !found {
			found = true
			on, _ = a["Powered"].Value().(bool)
		}
	}
	if !found {
		return
	}
	ok = true
	if !on {
		return
	}
	for _, p := range sortedPaths(m) {
		d, has := m[p]["org.bluez.Device1"]
		if !has {
			continue
		}
		if conn, _ := d["Connected"].Value().(bool); conn {
			detail, _ = d["Alias"].Value().(string)
			break
		}
	}
	return
}

// --- do not disturb

// dnd reads the state from the variant's notification server. COSMIC has
// no command interface: the state is unknown and shown as off.
func (c *controls) dnd() bool {
	if c.isCosmic() {
		return false
	}
	has := func(n string) bool { _, err := exec.LookPath(n); return err == nil }
	switch {
	case has("makoctl"):
		out, err := c.run("makoctl", "mode")
		return err == nil && strings.Contains(string(out), "do-not-disturb")
	case has("dunstctl"):
		out, err := c.run("dunstctl", "is-paused")
		return err == nil && strings.TrimSpace(string(out)) == "true"
	case has("noctalia"):
		out, err := c.run("noctalia", "msg", "dnd-status")
		s := strings.ToLower(strings.TrimSpace(string(out)))
		return err == nil && (s == "true" || s == "on" || s == "enabled" || strings.Contains(s, "true"))
	}
	return false
}

// --- volume

func (c *controls) volume() (level float64, muted, ok bool) {
	if _, err := exec.LookPath("wpctl"); err != nil {
		return
	}
	out, err := c.run("wpctl", "get-volume", sinkArg)
	if err != nil {
		return
	}
	f := strings.Fields(string(out)) // "Volume: 0.62 [MUTED]"
	if len(f) < 2 || f[0] != "Volume:" {
		return
	}
	v, err := strconv.ParseFloat(f[1], 64)
	if err != nil {
		return
	}
	return math.Max(0, math.Min(1, v)), strings.Contains(string(out), "[MUTED]"), true
}

// --- brightness

// backlight picks the device the way sengu-media-key does: firmware, then
// platform, then raw; any other device only when none has a known type.
func (c *controls) backlight() (name string, cur, max int, ok bool) {
	dirs, _ := filepath.Glob(filepath.Join(c.sysRoot, "class", "backlight", "*"))
	sort.Strings(dirs)
	if len(dirs) == 0 {
		return
	}
	pick := dirs[0]
loop:
	for _, want := range []string{"firmware", "platform", "raw"} {
		for _, d := range dirs {
			if b, err := os.ReadFile(filepath.Join(d, "type")); err == nil && strings.TrimSpace(string(b)) == want {
				pick = d
				break loop
			}
		}
	}
	rd := func(f string) (int, bool) {
		b, err := os.ReadFile(filepath.Join(pick, f))
		if err != nil {
			return 0, false
		}
		n, err := strconv.Atoi(strings.TrimSpace(string(b)))
		return n, err == nil
	}
	cur, ok1 := rd("brightness")
	max, ok2 := rd("max_brightness")
	if !ok1 || !ok2 || max <= 0 {
		return
	}
	return filepath.Base(pick), cur, max, true
}

func (c *controls) brightness() (float64, bool) {
	_, cur, max, ok := c.backlight()
	if !ok {
		return 0, false
	}
	return math.Min(1, float64(cur)/float64(max)), true
}

func (c *controls) setBrightness(v float64) error {
	if c.sys == nil {
		return fmt.Errorf("no system bus")
	}
	name, _, max, ok := c.backlight()
	if !ok {
		return fmt.Errorf("no backlight")
	}
	// Never fully dark: on many panels 0 turns the backlight off.
	floor := max / 100
	if floor < 1 {
		floor = 1
	}
	n := int(math.Round(float64(max) * v))
	if n < floor {
		n = floor
	}
	// As sengu-media-key: the caller's own session, then "auto", then "self".
	var ids []string
	if id := os.Getenv("XDG_SESSION_ID"); id != "" {
		ids = append(ids, id)
	}
	ids = append(ids, "auto", "self")
	var err error
	for _, id := range ids {
		o := c.obj("org.freedesktop.login1", dbus.ObjectPath("/org/freedesktop/login1/session/"+id))
		if err = c.call(o, "org.freedesktop.login1.Session.SetBrightness", nil, "backlight", name, uint32(n)); err == nil {
			return nil
		}
	}
	return fmt.Errorf("set brightness: %w", err)
}
