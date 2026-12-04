package launcher

import (
	"bytes"
	"strings"
)

func menuRun(args ...string) Command {
	return Command{Argv: append([]string{"sengu-menu"}, args...)}
}

func action(entry, choice, title, confirm string, kw ...string) Result {
	id := "action:" + entry
	args := []string{entry}
	if choice != "" {
		id += "/" + choice
		args = append(args, choice)
	}
	return Result{ID: id, Kind: KindAction, Title: title, Icon: "", Keywords: kw,
		Run: menuRun(args...), Confirm: confirm}
}

// plain entries run as `sengu-menu ENTRY` and have one result each.
var plainActions = map[string]struct {
	title string
	kw    []string
}{
	"Install Sengu": {"Install Sengu", []string{"installer", "install"}},
	"Emoji":         {"Emoji", []string{"emoticon", "smiley"}},
	"Clipboard":     {"Clipboard history", []string{"clipboard", "paste", "copy"}},
	"Help":          {"Keyboard shortcuts", []string{"help", "keys", "shortcuts"}},
	"Welcome":       {"Welcome", []string{"welcome", "setup"}},
	"Install apps":  {"Install apps", []string{"flathub", "store", "software"}},
	"Extensions":    {"Extensions", []string{"sysext", "extension"}},
	"Backup":        {"Backup", []string{"backup", "restore"}},
	"Recovery key":  {"Recovery key", []string{"encryption", "disk key"}},
	"Night light":   {"Night light", []string{"warm", "blue light", "redshift"}},
	"Screen reader": {"Screen reader", []string{"orca", "accessibility"}},
}

// Actions parses `sengu-menu --list` (one "Entry<TAB>glyph" per line) into
// results. Entries that are apps or controls (Apps, Wi-Fi, Bluetooth, Audio,
// System) are not actions. live drops Lock, which the live session has no
// password for.
func Actions(list []byte, live bool) []Result {
	var out []Result
	for _, line := range bytes.Split(list, []byte("\n")) {
		name, _, _ := strings.Cut(string(line), "\t")
		name = strings.TrimSpace(name)
		switch name {
		case "":
		case "Capture":
			out = append(out,
				action("Capture", "whole", "Take a screenshot", "", "screenshot", "capture", "screen"),
				action("Capture", "area", "Screenshot of an area or window", "", "screenshot", "capture", "region", "window"))
		case "Power":
			if !live {
				out = append(out, action("Power", "lock", "Lock", "", "lock", "screen", "power"))
			}
			out = append(out,
				action("Power", "logout", "Log out", "Press ↵ again to log out", "logout", "sign out", "power"),
				action("Power", "suspend", "Suspend", "", "sleep", "power"),
				action("Power", "restart", "Restart", "Press ↵ again to restart", "reboot", "power"),
				action("Power", "poweroff", "Power off", "Press ↵ again to power off", "shutdown", "turn off"))
		case "Update":
			out = append(out, action("Update", "", "Check for updates", "", "update", "upgrade"))
		default:
			if p, ok := plainActions[name]; ok {
				out = append(out, action(name, "", p.title, "", p.kw...))
			}
		}
	}
	return out
}
