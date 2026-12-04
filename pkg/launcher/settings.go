package launcher

type settingsPage struct {
	page, title string
	keywords    []string
	needsSystem bool // dropped on the live desktop
	cosmicOnly  bool
}

var settingsPages = []settingsPage{
	{"network", "Network", []string{"wifi", "wi-fi", "vpn", "firewall", "ethernet", "remote"}, false, false},
	{"bluetooth", "Bluetooth", []string{"headphones", "pair"}, false, false},
	{"printers", "Printers", []string{"printer", "print"}, false, false},
	{"users", "Users", []string{"user", "password", "account", "fingerprint"}, true, false},
	{"disks", "Disks", []string{"disk", "usb", "mount", "share"}, false, false},
	{"backup", "Backup", []string{"backup", "restore"}, true, false},
	{"updates", "Updates", []string{"update", "upgrade", "firmware", "rollback"}, true, false},
	{"look", "Look & feel", []string{"look", "theme", "dock", "effects", "dark"}, false, true},
	{"apps", "Apps", []string{"apps", "flathub", "install"}, true, false},
	{"security", "Security", []string{"encryption", "recovery key"}, true, false},
	{"extensions", "Extensions", []string{"extension", "sysext"}, true, false},
	{"compatibility", "Compatibility", []string{"glibc", "appimage"}, true, false},
	{"desktop", "Desktop & image", []string{"desktop", "image", "switch"}, true, false},
	{"about", "About", []string{"about", "version"}, false, false},
}

// Settings is the Sengu System pages, without Look & feel (COSMIC only).
// live drops the pages that need an installed system.
func Settings(live bool) []Result { return SettingsFor(live, false) }

// SettingsFor is Settings, with Look & feel when cosmic is true.
func SettingsFor(live, cosmic bool) []Result {
	var out []Result
	for _, p := range settingsPages {
		if (live && p.needsSystem) || (p.cosmicOnly && !cosmic) {
			continue
		}
		out = append(out, Result{
			ID: "setting:" + p.page, Kind: KindSetting, Title: p.title, Detail: "Sengu System",
			Keywords: p.keywords, Run: Command{Argv: []string{"sengu", "system", p.page}},
		})
	}
	return out
}
