package launcher

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/godbus/dbus/v5"
	"github.com/kairos-io/sengu/pkg/flatpak"
)

const swayList = "Apps\t󰀻\nInstall apps\t󰏗\nWi-Fi\t󰖩\nBluetooth\t󰂯\nAudio\t󰕾\nCapture\t󰄀\nEmoji\t󰞅\nNight light\t󰖔\nClipboard\t󰅍\nSystem\t󰒓\nUpdate\t󰚰\nExtensions\t󰏓\nBackup\t󰁯\nWelcome\t󰋜\nHelp\t󰌌\nPower\t󰐥\n"

func resByID(rs []Result) map[string]Result {
	m := map[string]Result{}
	for _, r := range rs {
		m[r.ID] = r
	}
	return m
}

func TestActionsFromList(t *testing.T) {
	rs := Actions([]byte(swayList), false)
	m := resByID(rs)
	for _, id := range []string{"action:Capture/whole", "action:Capture/area", "action:Update", "action:Emoji",
		"action:Clipboard", "action:Help", "action:Welcome", "action:Install apps", "action:Extensions", "action:Backup", "action:Night light"} {
		if _, ok := m[id]; !ok {
			t.Errorf("missing %s", id)
		}
	}
	for _, id := range []string{"action:Apps", "action:Wi-Fi", "action:Bluetooth", "action:Audio", "action:System"} {
		if _, ok := m[id]; ok {
			t.Errorf("%s must not be an action", id)
		}
	}
	power := 0
	for _, r := range rs {
		if strings.HasPrefix(r.ID, "action:Power/") {
			power++
		}
	}
	if power != 5 {
		t.Errorf("Power children = %d, want 5", power)
	}
	want := map[string]string{"Power/restart": "Press ↵ again to restart", "Power/poweroff": "Press ↵ again to power off",
		"Power/logout": "Press ↵ again to log out", "Power/lock": "", "Power/suspend": ""}
	for k, c := range want {
		if got := m["action:"+k].Confirm; got != c {
			t.Errorf("%s Confirm = %q, want %q", k, got, c)
		}
	}
	if got := m["action:Capture/area"].Run.Argv; strings.Join(got, "|") != "sengu-menu|Capture|area" {
		t.Errorf("argv %v", got)
	}
	if m["action:Capture/whole"].Title != "Take a screenshot" || m["action:Clipboard"].Title != "Clipboard history" {
		t.Error("titles")
	}
}

func TestActionsLive(t *testing.T) {
	rs := Actions([]byte("Install Sengu\t󰋊\nApps\t󰀻\nPower\t󰐥\n"), true)
	if len(rs) == 0 || rs[0].Title != "Install Sengu" {
		t.Fatalf("first = %+v", rs)
	}
	if got := rs[0].Run.Argv; len(got) != 2 || got[1] != "Install Sengu" {
		t.Errorf("argv %q", got)
	}
	for _, r := range rs {
		if r.Title == "Lock" {
			t.Error("Lock on live")
		}
	}
}

func TestSettingsLive(t *testing.T) {
	all := resByID(SettingsFor(false, true))
	live := resByID(Settings(true))
	for _, p := range []string{"apps", "updates", "desktop", "extensions", "backup", "security", "users", "compatibility"} {
		if _, ok := all["setting:"+p]; !ok {
			t.Errorf("full list lacks %s", p)
		}
		if _, ok := live["setting:"+p]; ok {
			t.Errorf("live keeps %s", p)
		}
	}
	for _, p := range []string{"network", "bluetooth", "printers", "disks", "about"} {
		if _, ok := live["setting:"+p]; !ok {
			t.Errorf("live lacks %s", p)
		}
	}
	if _, ok := resByID(Settings(false))["setting:look"]; ok {
		t.Error("look without COSMIC")
	}
	if got := strings.Join(all["setting:network"].Run.Argv, " "); got != "sengu system network" {
		t.Errorf("run %q", got)
	}
}

func TestFlathubOnlyNotInstalled(t *testing.T) {
	cat, err := flatpak.LoadCatalog(filepath.Join("..", "flatpak", "testdata"))
	if err != nil {
		t.Fatal(err)
	}
	// "org" matches every app's ID, so there are more than three.
	if n := len(cat.Search("org")); n < 4 {
		t.Fatalf("fixture too small: %d", n)
	}
	rs := Flathub(cat, "org", nil)
	if len(rs) != 3 {
		t.Fatalf("got %d, want 3", len(rs))
	}
	skip := rs[0].ID[len("flathub:"):]
	rs2 := Flathub(cat, "org", map[string]bool{skip: true})
	for _, r := range rs2 {
		if r.ID == "flathub:"+skip {
			t.Error("installed app listed")
		}
	}
	gimp := Flathub(cat, "gimp", nil)
	if len(gimp) == 0 {
		t.Fatal("no gimp")
	}
	if got := strings.Join(gimp[0].Run.Argv, " "); got != "sengu system apps details "+gimp[0].ID[len("flathub:"):] {
		t.Errorf("run %q", got)
	}
	if gimp[0].Kind != KindFlathub {
		t.Error("kind")
	}
	if len(Flathub(cat, "", nil)) != 0 {
		t.Error("empty query")
	}
}

func TestUpdateItem(t *testing.T) {
	r, ok := UpdateItem(map[string]dbus.Variant{"staged": dbus.MakeVariant("v1.1")})
	if !ok || r.Title != "Sengu 1.1 is ready to install" {
		t.Errorf("%v %+v", ok, r)
	}
	if _, ok := UpdateItem(map[string]dbus.Variant{"staged": dbus.MakeVariant(""), "state": dbus.MakeVariant("idle")}); ok {
		t.Error("nothing staged")
	}
	if _, ok := UpdateItem(nil); ok {
		t.Error("nil")
	}
	r, ok = UpdateItem(map[string]dbus.Variant{"state": dbus.MakeVariant("update-available"), "latest": dbus.MakeVariant("v1.2")})
	if !ok || r.Title != "Sengu 1.2 is available" {
		t.Errorf("%v %+v", ok, r)
	}
}
