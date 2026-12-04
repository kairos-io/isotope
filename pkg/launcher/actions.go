package launcher

import (
	"bytes"
	"strings"

	"github.com/kairos-io/sengu/pkg/i18n"
)

func menuRun(args ...string) Command {
	return Command{Argv: append([]string{"sengu-menu"}, args...)}
}

// withTitle is kw plus the English msgid when the shown title is translated,
// so a search matches the shown title and the English words too.
func withTitle(msgid, shown string, kw []string) []string {
	if shown == msgid {
		return kw
	}
	return append(append([]string(nil), kw...), msgid)
}

// action is one `sengu-menu ENTRY [CHOICE]` result. title and confirm are
// marked msgids (i18n.Mark), translated here; entry and choice are
// sengu-menu's identifiers and are never translated.
func action(entry, choice, title, confirm string, kw ...string) Result {
	id := "action:" + entry
	args := []string{entry}
	if choice != "" {
		id += "/" + choice
		args = append(args, choice)
	}
	shown := i18n.T(title)
	if confirm != "" {
		confirm = i18n.T(confirm)
	}
	return Result{ID: id, Kind: KindAction, Title: shown, Icon: "", Keywords: withTitle(title, shown, kw),
		Run: menuRun(args...), Confirm: confirm}
}

// plain entries run as `sengu-menu ENTRY` and have one result each.
var plainActions = map[string]struct {
	title string // a msgid
	kw    []string
}{
	"Install Sengu": {i18n.Mark("Install Sengu"), []string{"installer", "install"}},
	"Emoji":         {i18n.Mark("Emoji"), []string{"emoticon", "smiley"}},
	"Clipboard":     {i18n.Mark("Clipboard history"), []string{"clipboard", "paste", "copy"}},
	"Help":          {i18n.Mark("Keyboard shortcuts"), []string{"help", "keys", "shortcuts"}},
	"Welcome":       {i18n.Mark("Welcome"), []string{"welcome", "setup"}},
	"Install apps":  {i18n.Mark("Install apps"), []string{"flathub", "store", "software"}},
	"Extensions":    {i18n.Mark("Extensions"), []string{"sysext", "extension"}},
	"Backup":        {i18n.Mark("Backup"), []string{"backup", "restore"}},
	"Recovery key":  {i18n.Mark("Recovery key"), []string{"encryption", "disk key"}},
	"Night light":   {i18n.Mark("Night light"), []string{"warm", "blue light", "redshift"}},
	"Screen reader": {i18n.Mark("Screen reader"), []string{"orca", "accessibility"}},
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
				action("Capture", "whole", i18n.Mark("Take a screenshot"), "", "screenshot", "capture", "screen"),
				action("Capture", "area", i18n.Mark("Screenshot of an area or window"), "", "screenshot", "capture", "region", "window"))
		case "Power":
			if !live {
				out = append(out, action("Power", "lock", i18n.Mark("Lock"), "", "lock", "screen", "power"))
			}
			out = append(out,
				action("Power", "logout", i18n.Mark("Log out"), i18n.Mark("Press ↵ again to log out"), "logout", "sign out", "power"),
				action("Power", "suspend", i18n.Mark("Suspend"), "", "sleep", "power"),
				action("Power", "restart", i18n.Mark("Restart"), i18n.Mark("Press ↵ again to restart"), "reboot", "power"),
				action("Power", "poweroff", i18n.Mark("Power off"), i18n.Mark("Press ↵ again to power off"), "shutdown", "turn off"))
		case "Update":
			out = append(out, action("Update", "", i18n.Mark("Check for updates"), "", "update", "upgrade"))
		default:
			if p, ok := plainActions[name]; ok {
				out = append(out, action(name, "", p.title, "", p.kw...))
			}
		}
	}
	return out
}
