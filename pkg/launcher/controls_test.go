package launcher

import (
	"bufio"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"sync"
	"testing"

	"github.com/godbus/dbus/v5"

	"github.com/kairos-io/sengu/pkg/appearance"
)

func ctlBus(t *testing.T) *dbus.Conn {
	t.Helper()
	bin, err := exec.LookPath("dbus-daemon")
	if err != nil {
		t.Skip("dbus-daemon not installed")
	}
	cmd := exec.Command(bin, "--session", "--nofork", "--print-address")
	out, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { cmd.Process.Kill(); cmd.Wait() })
	addr, err := bufio.NewReader(out).ReadString('\n')
	if err != nil {
		t.Fatal(err)
	}
	c, err := dbus.Connect(strings.TrimSpace(addr))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { c.Close() })
	return c
}

// fakeProps is org.freedesktop.DBus.Properties for one object.
type fakeProps struct {
	mu    sync.Mutex
	props map[string]map[string]dbus.Variant
}

func (f *fakeProps) Get(iface, prop string) (dbus.Variant, *dbus.Error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	v, ok := f.props[iface][prop]
	if !ok {
		return dbus.Variant{}, dbus.MakeFailedError(os.ErrNotExist)
	}
	return v, nil
}

func (f *fakeProps) Set(iface, prop string, v dbus.Variant) *dbus.Error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.props[iface][prop] = v
	return nil
}

type fakeNM struct{ devs []dbus.ObjectPath }

func (f fakeNM) GetDevices() ([]dbus.ObjectPath, *dbus.Error) { return f.devs, nil }

type fakeManager struct {
	objs map[dbus.ObjectPath]map[string]map[string]dbus.Variant
}

func (f fakeManager) GetManagedObjects() (map[dbus.ObjectPath]map[string]map[string]dbus.Variant, *dbus.Error) {
	return f.objs, nil
}

type fakeSession struct {
	mu   sync.Mutex
	args [][]any
}

func (f *fakeSession) SetBrightness(sub, name string, v uint32) *dbus.Error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.args = append(f.args, []any{sub, name, v})
	return nil
}

func exportOn(t *testing.T, c *dbus.Conn, path dbus.ObjectPath, iface string, v any, props *fakeProps) {
	t.Helper()
	if v != nil {
		if err := c.Export(v, path, iface); err != nil {
			t.Fatal(err)
		}
	}
	if props != nil {
		if err := c.Export(props, path, "org.freedesktop.DBus.Properties"); err != nil {
			t.Fatal(err)
		}
	}
}

type ctlEnv struct {
	sys      *dbus.Conn
	nm       *fakeProps
	bz       *fakeProps
	session  *fakeSession
	log      string
	sysfs    string
	ctl      *controls
	bzAdapt  dbus.ObjectPath
	wifiProp *fakeProps
}

type ctlOpts struct{ noNM, noBZ, noBacklight, noWpctl bool }

func newCtlEnv(t *testing.T, o ctlOpts) *ctlEnv {
	t.Helper()
	t.Setenv("XDG_SESSION_ID", "")
	e := &ctlEnv{sys: ctlBus(t), sysfs: t.TempDir()}
	dir := t.TempDir()
	e.log = filepath.Join(dir, "calls.log")
	script := func(name, body string) {
		p := filepath.Join(dir, name)
		if err := os.WriteFile(p, []byte("#!/bin/sh\necho \""+name+" $*\" >> "+e.log+"\n"+body+"\n"), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	if !o.noWpctl {
		script("wpctl", `[ "$1" = get-volume ] && echo "Volume: 0.62"; exit 0`)
	}
	script("makoctl", `[ "$1" = mode ] && echo default; exit 0`)
	script("sengu-notify-key", "exit 0")
	// gsettings stays absent from the fakes: ReadColorScheme then says dark.
	t.Setenv("PATH", dir)

	if !o.noNM {
		wifi := dbus.ObjectPath("/org/freedesktop/NetworkManager/Devices/1")
		eth := dbus.ObjectPath("/org/freedesktop/NetworkManager/Devices/2")
		ac := dbus.ObjectPath("/org/freedesktop/NetworkManager/ActiveConnection/1")
		e.nm = &fakeProps{props: map[string]map[string]dbus.Variant{
			nmName: {"WirelessEnabled": dbus.MakeVariant(true), "WirelessHardwareEnabled": dbus.MakeVariant(true)},
		}}
		exportOn(t, e.sys, nmPath, nmName, fakeNM{devs: []dbus.ObjectPath{eth, wifi}}, e.nm)
		exportOn(t, e.sys, wifi, "", nil, &fakeProps{props: map[string]map[string]dbus.Variant{
			nmName + ".Device": {"DeviceType": dbus.MakeVariant(uint32(2)), "ActiveConnection": dbus.MakeVariant(ac)}}})
		exportOn(t, e.sys, eth, "", nil, &fakeProps{props: map[string]map[string]dbus.Variant{
			nmName + ".Device": {"DeviceType": dbus.MakeVariant(uint32(1))}}})
		exportOn(t, e.sys, ac, "", nil, &fakeProps{props: map[string]map[string]dbus.Variant{
			nmName + ".Connection.Active": {"Id": dbus.MakeVariant("Home-5G")}}})
		if _, err := e.sys.RequestName(nmName, 0); err != nil {
			t.Fatal(err)
		}
	}
	if !o.noBZ {
		e.bzAdapt = "/org/bluez/hci0"
		e.bz = &fakeProps{props: map[string]map[string]dbus.Variant{
			"org.bluez.Adapter1": {"Powered": dbus.MakeVariant(true)}}}
		exportOn(t, e.sys, e.bzAdapt, "", nil, e.bz)
		mgr := fakeManager{objs: map[dbus.ObjectPath]map[string]map[string]dbus.Variant{
			e.bzAdapt:            {"org.bluez.Adapter1": {"Powered": dbus.MakeVariant(true)}},
			e.bzAdapt + "/dev_A": {"org.bluez.Device1": {"Alias": dbus.MakeVariant("Mouse"), "Connected": dbus.MakeVariant(false)}},
			e.bzAdapt + "/dev_B": {"org.bluez.Device1": {"Alias": dbus.MakeVariant("WH-1000XM5"), "Connected": dbus.MakeVariant(true)}},
		}}
		exportOn(t, e.sys, "/", "org.freedesktop.DBus.ObjectManager", mgr, nil)
		if _, err := e.sys.RequestName(bzName, 0); err != nil {
			t.Fatal(err)
		}
	}
	e.session = &fakeSession{}
	exportOn(t, e.sys, "/org/freedesktop/login1/session/auto", "org.freedesktop.login1.Session", e.session, nil)
	if _, err := e.sys.RequestName("org.freedesktop.login1", 0); err != nil {
		t.Fatal(err)
	}
	if !o.noBacklight {
		bl := filepath.Join(e.sysfs, "class", "backlight", "intel_backlight")
		os.MkdirAll(bl, 0o755)
		os.WriteFile(filepath.Join(bl, "brightness"), []byte("204\n"), 0o644)
		os.WriteFile(filepath.Join(bl, "max_brightness"), []byte("255\n"), 0o644)
		os.WriteFile(filepath.Join(bl, "type"), []byte("raw\n"), 0o644)
	}
	e.ctl = NewControls(e.sys, nil, appearance.ExecRunner{}, "sway", t.TempDir()).(*controls)
	e.ctl.sysRoot = e.sysfs
	return e
}

func (e *ctlEnv) calls(t *testing.T) []string {
	b, _ := os.ReadFile(e.log)
	s := strings.TrimSpace(string(b))
	if s == "" {
		return nil
	}
	return strings.Split(s, "\n")
}

func TestControlsList(t *testing.T) {
	e := newCtlEnv(t, ctlOpts{})
	got := e.ctl.List()
	want := []Control{
		{ID: "wifi", Title: "Wi-Fi", On: true, Detail: "Home-5G"},
		{ID: "bluetooth", Title: "Bluetooth", On: true, Detail: "WH-1000XM5"},
		{ID: "dnd", Title: "Do not disturb"},
		{ID: "dark", Title: "Dark", On: true},
		{ID: "volume", Title: "Volume", Slider: true, Level: 0.62, On: true},
		{ID: "brightness", Title: "Brightness", Slider: true, Level: 0.80, On: true},
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got  %+v\nwant %+v", got, want)
	}
}

func TestControlsListMuted(t *testing.T) {
	e := newCtlEnv(t, ctlOpts{})
	os.WriteFile(filepath.Join(filepath.Dir(e.log), "wpctl"),
		[]byte("#!/bin/sh\necho 'Volume: 0.30 [MUTED]'\n"), 0o755)
	for _, c := range e.ctl.List() {
		if c.ID == "volume" && (c.On || c.Level != 0.30) {
			t.Fatalf("muted volume = %+v", c)
		}
	}
}

func TestControlsDndOn(t *testing.T) {
	e := newCtlEnv(t, ctlOpts{})
	os.WriteFile(filepath.Join(filepath.Dir(e.log), "makoctl"),
		[]byte("#!/bin/sh\necho do-not-disturb\n"), 0o755)
	for _, c := range e.ctl.List() {
		if c.ID == "dnd" && !c.On {
			t.Fatal("dnd should be on")
		}
	}
}

func TestControlsCosmicDnd(t *testing.T) {
	e := newCtlEnv(t, ctlOpts{})
	e.ctl.desktop = "cosmic"
	cfg := t.TempDir()
	e.ctl.getenv = func(k string) string {
		if k == "XDG_CONFIG_HOME" {
			return cfg
		}
		return ""
	}
	dndOn := func() bool {
		for _, c := range e.ctl.List() {
			if c.ID == "dnd" {
				return c.On
			}
		}
		t.Fatal("no dnd")
		return false
	}
	if dndOn() {
		t.Fatal("no file must be off")
	}
	f := filepath.Join(cfg, "cosmic/com.system76.CosmicNotifications/v1/do_not_disturb")
	os.MkdirAll(filepath.Dir(f), 0o755)
	os.WriteFile(f, []byte("true\n"), 0o644)
	if !dndOn() {
		t.Fatal("true must be on")
	}
	os.WriteFile(f, []byte("false"), 0o644)
	if dndOn() {
		t.Fatal("false must be off")
	}
	// without XDG_CONFIG_HOME the file is under home/.config
	e.ctl.getenv = func(string) string { return "" }
	e.ctl.home = t.TempDir()
	f = filepath.Join(e.ctl.home, ".config/cosmic/com.system76.CosmicNotifications/v1/do_not_disturb")
	os.MkdirAll(filepath.Dir(f), 0o755)
	os.WriteFile(f, []byte("true"), 0o644)
	if !dndOn() {
		t.Fatal("home fallback")
	}
	if err := e.ctl.Toggle("dnd"); err != nil {
		t.Fatal(err)
	}
	if got := e.calls(t); got[len(got)-1] != "sengu-notify-key dnd" {
		t.Fatalf("calls %v", got)
	}
}

func TestControlsDndFollowsDesktop(t *testing.T) {
	e := newCtlEnv(t, ctlOpts{})
	dir := filepath.Dir(e.log)
	w := func(name, out string) {
		os.WriteFile(filepath.Join(dir, name), []byte("#!/bin/sh\necho "+out+"\n"), 0o755)
	}
	w("makoctl", "do-not-disturb")
	w("dunstctl", "false")
	w("noctalia", "on")
	for desktop, want := range map[string]bool{"sway": true, "i3": false, "niri": true, "": true} {
		e.ctl.desktop = desktop
		for _, c := range e.ctl.List() {
			if c.ID == "dnd" && c.On != want {
				t.Errorf("%q: dnd = %v", desktop, c.On)
			}
		}
	}
	w("dunstctl", "true")
	w("noctalia", "off")
	for desktop, want := range map[string]bool{"sway": true, "i3": true, "niri": false} {
		e.ctl.desktop = desktop
		for _, c := range e.ctl.List() {
			if c.ID == "dnd" && c.On != want {
				t.Errorf("%q: dnd = %v", desktop, c.On)
			}
		}
	}
	// the exact subcommand, and no loose match
	w("noctalia", "not-true")
	e.ctl.desktop = "niri"
	for _, c := range e.ctl.List() {
		if c.ID == "dnd" && c.On {
			t.Error("noctalia output other than on must be off")
		}
	}
}

func TestControlsDndNoctaliaQuery(t *testing.T) {
	e := newCtlEnv(t, ctlOpts{})
	dir := filepath.Dir(e.log)
	os.WriteFile(filepath.Join(dir, "noctalia"),
		[]byte("#!/bin/sh\n[ \"$*\" = \"msg notification-dnd-status\" ] && echo on\n"), 0o755)
	e.ctl.desktop = "niri"
	for _, c := range e.ctl.List() {
		if c.ID == "dnd" && !c.On {
			t.Fatal("noctalia msg notification-dnd-status was not asked")
		}
	}
}

func TestToggleWifiHardwareOff(t *testing.T) {
	e := newCtlEnv(t, ctlOpts{})
	e.nm.props[nmName]["WirelessHardwareEnabled"] = dbus.MakeVariant(false)
	if err := e.ctl.Toggle("wifi"); err == nil || !strings.Contains(err.Error(), "hardware switch") {
		t.Fatalf("err = %v", err)
	}
}

func TestControlsHideMissing(t *testing.T) {
	e := newCtlEnv(t, ctlOpts{noNM: true, noBZ: true, noBacklight: true, noWpctl: true})
	var ids []string
	for _, c := range e.ctl.List() {
		ids = append(ids, c.ID)
	}
	if !reflect.DeepEqual(ids, []string{"dnd", "dark"}) {
		t.Fatalf("ids = %v", ids)
	}
	c := NewControls(nil, nil, appearance.ExecRunner{}, "sway", t.TempDir()).(*controls)
	c.sysRoot = e.sysfs
	if n := len(c.List()); n != 2 {
		t.Fatalf("no buses: %d controls", n)
	}
	if err := c.Toggle("wifi"); err == nil {
		t.Fatal("toggle without NM must fail")
	}
}

func TestToggleWifi(t *testing.T) {
	e := newCtlEnv(t, ctlOpts{})
	if err := e.ctl.Toggle("wifi"); err != nil {
		t.Fatal(err)
	}
	if v := e.nm.props[nmName]["WirelessEnabled"].Value(); v != false {
		t.Fatalf("WirelessEnabled = %v", v)
	}
	if err := e.ctl.Toggle("wifi"); err != nil {
		t.Fatal(err)
	}
	if v := e.nm.props[nmName]["WirelessEnabled"].Value(); v != true {
		t.Fatalf("WirelessEnabled = %v", v)
	}
}

func TestToggleBluetooth(t *testing.T) {
	e := newCtlEnv(t, ctlOpts{})
	if err := e.ctl.Toggle("bluetooth"); err != nil {
		t.Fatal(err)
	}
	if v := e.bz.props["org.bluez.Adapter1"]["Powered"].Value(); v != false {
		t.Fatalf("Powered = %v", v)
	}
}

func TestToggleDnd(t *testing.T) {
	e := newCtlEnv(t, ctlOpts{})
	if err := e.ctl.Toggle("dnd"); err != nil {
		t.Fatal(err)
	}
	if got := e.calls(t); got[len(got)-1] != "sengu-notify-key dnd" {
		t.Fatalf("calls %v", got)
	}
}

func TestToggleErrors(t *testing.T) {
	e := newCtlEnv(t, ctlOpts{})
	if err := e.ctl.Toggle("nope"); err == nil {
		t.Fatal("unknown id")
	}
	if err := e.ctl.SetLevel("wifi", 1); err == nil {
		t.Fatal("wifi is not a slider")
	}
}

func TestSetVolume(t *testing.T) {
	e := newCtlEnv(t, ctlOpts{})
	if err := e.ctl.SetLevel("volume", 0.4); err != nil {
		t.Fatal(err)
	}
	if got := e.calls(t); got[len(got)-1] != "wpctl set-volume @DEFAULT_AUDIO_SINK@ 40%" {
		t.Fatalf("calls %v", got)
	}
}

func TestSetBrightness(t *testing.T) {
	e := newCtlEnv(t, ctlOpts{})
	if err := e.ctl.SetLevel("brightness", 0.5); err != nil {
		t.Fatal(err)
	}
	want := [][]any{{"backlight", "intel_backlight", uint32(128)}} // 255*0.5 rounded
	if !reflect.DeepEqual(e.session.args, want) {
		t.Fatalf("SetBrightness %v", e.session.args)
	}
	e.session.args = nil
	if err := e.ctl.SetLevel("brightness", 0); err != nil {
		t.Fatal(err)
	}
	if e.session.args[0][2] != uint32(2) { // floor: max/100
		t.Fatalf("floor %v", e.session.args)
	}
}

func TestDetailCommands(t *testing.T) {
	e := newCtlEnv(t, ctlOpts{noNM: true, noBZ: true})
	if got := e.ctl.Detail("wifi").Argv; !reflect.DeepEqual(got, []string{"sengu", "system", "network"}) {
		t.Fatalf("wifi %v", got)
	}
	if got := e.ctl.Detail("bluetooth").Argv; !reflect.DeepEqual(got, []string{"sengu", "system", "bluetooth"}) {
		t.Fatalf("bluetooth %v", got)
	}
	if got := e.ctl.Detail("volume"); len(got.Argv) != 0 {
		t.Fatalf("volume %v", got)
	}
}
