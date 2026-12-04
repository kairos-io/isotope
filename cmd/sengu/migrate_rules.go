package main

import (
	"os"
	"path/filepath"
	"sort"
	"strings"
)

// The clean-desktop rules of `sengu migrate`: what it leaves out of each
// home, and what it moves into the home's "Moved from <system>" folder. A
// path is relative to the home and may be a filepath.Match pattern. See
// docs/superpowers/specs/2026-12-04-migrate-from-other-linux-design.md,
// "Clean desktop".

// migrateLeaveOut is not in the archive at all, on every source.
var migrateLeaveOut = append(append([]string{}, homeExcludes...), // caches, Trash, Flatpak's store
	homeContainers,               // Podman's images and containers
	".cargo/registry",            // crates, downloaded again by cargo
	".rustup/toolchains",         // downloaded again by rustup
	"go/pkg/mod",                 // Go modules, downloaded again
	".npm/_cacache",              // npm's cache
	".local/share/mise/installs", // tool versions, installed again by mise
)

// migrateLeaveOutBy adds paths for one source.
var migrateLeaveOutBy = map[string][]string{
	// Omarchy's own scripts and defaults: a git checkout that expects Arch,
	// pacman and Hyprland.
	"omarchy": {".local/share/omarchy"},
}

// migrateMove is kept in the moved folder, where it has no effect, on
// every source: each changes how a desktop looks or behaves, and Sengu's
// desktop must start clean.
var migrateMove = []string{
	// The settings of the old desktop.
	".config/dconf",            // GNOME's settings database
	".local/share/gnome-shell", // GNOME Shell extensions
	".config/gnome-*",          // gnome-session, gnome-initial-setup
	".config/k*rc",             // KDE: kwinrc, kdeglobals' siblings, kglobalshortcutsrc
	".config/kdeglobals",       // KDE's colours and fonts
	".config/plasma*",          // Plasma's panels and desktop
	".local/share/plasma*",     // Plasma's look and feel packages
	".config/xfce4",            // XFCE
	".config/hypr",             // Hyprland
	".config/waybar",           // a Wayland bar
	".config/sway",             // Sway (Sengu has its own)
	".config/i3",               // i3 (Sengu has its own)
	".config/niri",             // niri (Sengu has its own)
	".config/mako",             // a notification daemon
	".config/walker",           // a launcher (Omarchy)
	".config/swayosd",          // an on-screen display (Omarchy)
	".config/uwsm",             // a session manager (Omarchy)
	".config/cosmic",           // another COSMIC's settings
	// The look.
	".config/gtk-3.0",
	".config/gtk-4.0",
	".config/Kvantum",
	".config/qt5ct",
	".config/qt6ct",
	".icons",
	".themes",
	// The session.
	".config/autostart",      // programs of the old system, started at login
	".config/environment.d",  // session variables for the old desktop
	".config/mimeapps.list",  // default apps by the old system's launcher names
	".config/user-dirs.dirs", // folder names; Sengu makes its own
	// Launchers that start programs of the old system (Omarchy's web apps
	// among them). Flatpak keeps its own launchers elsewhere.
	".local/share/applications",
}

// migrateMoveBy adds paths for one source.
var migrateMoveBy = map[string][]string{
	// Omarchy's .bashrc sources a file in ~/.local/share/omarchy, which is
	// left out: kept, a Sengu terminal would open with an error.
	"omarchy": {".bashrc"},
}

// adoptRule moves an app's data from where the old system's package kept it
// to where the app's Flatpak keeps it, so the Flathub app finds the
// profile: on Sengu apps come from Flathub, and a Flatpak does not read
// ~/.thunderbird or ~/.config/google-chrome. To is under ~/.var/app/<App>.
type adoptRule struct{ From, App, To string }

// migrateAdopt is in order: of two sources for one app (the package's and
// the snap's), the first that exists is adopted, and the other stays where
// it was. An app whose Flatpak folder already exists in the old home is
// left alone: the user had the Flatpak already.
var migrateAdopt = []adoptRule{
	{".mozilla", "org.mozilla.firefox", ".mozilla"},
	{"snap/firefox/common/.mozilla", "org.mozilla.firefox", ".mozilla"},
	// A new Firefox or Thunderbird keeps its profile in XDG_CONFIG_HOME when
	// there is no ~/.mozilla (~/.thunderbird); in the Flatpak that is
	// ~/.var/app/<id>/config. Thunderbird adds the dot itself.
	{".config/mozilla/firefox", "org.mozilla.firefox", "config/mozilla/firefox"},
	{".thunderbird", "org.mozilla.Thunderbird", ".thunderbird"},
	{"snap/thunderbird/common/.thunderbird", "org.mozilla.Thunderbird", ".thunderbird"},
	{".config/.thunderbird", "org.mozilla.Thunderbird", "config/.thunderbird"},
	{".config/google-chrome", "com.google.Chrome", "config/google-chrome"},
	{".config/chromium", "org.chromium.Chromium", "config/chromium"},
	{"snap/chromium/common/chromium", "org.chromium.Chromium", "config/chromium"},
	{".config/BraveSoftware", "com.brave.Browser", "config/BraveSoftware"},
	{".config/vivaldi", "com.vivaldi.Vivaldi", "config/vivaldi"},
	{".config/Code", "com.visualstudio.code", "config/Code"},
	{".config/Signal", "org.signal.Signal", "config/Signal"},
	{".config/discord", "com.discordapp.Discord", "config/discord"},
	{".config/Slack", "com.slack.Slack", "config/Slack"},
	{".local/share/TelegramDesktop", "org.telegram.desktop", "data/TelegramDesktop"},
	{".config/libreoffice", "org.libreoffice.LibreOffice", "config/libreoffice"},
	{".config/GIMP", "org.gimp.GIMP", "config/GIMP"},
	{".config/keepassxc", "org.keepassxc.KeePassXC", "config/keepassxc"},
	{".config/obs-studio", "com.obsproject.Studio", "config/obs-studio"},
}

// adoption is one adoptRule that applies to a home.
type adoption struct{ From, App, To string } // To relative to the home

// adoptions are the rules that apply to home: the source exists and is not
// left out or moved, and the app's Flatpak folder does not exist yet.
func adoptions(home string, r migrateRules, moved []string) []adoption {
	var out []adoption
	taken := map[string]bool{}
	for _, a := range migrateAdopt {
		if taken[a.App] || matchPath(r.LeaveOut, a.From) || matchPath(moved, a.From) {
			continue
		}
		if !exists(filepath.Join(home, a.From)) {
			continue
		}
		taken[a.App] = true
		to := filepath.Join(".var/app", a.App, a.To)
		if exists(filepath.Join(home, to)) {
			continue
		}
		out = append(out, adoption{From: a.From, App: a.App, To: to})
	}
	return out
}

// migrateRules are the rules of one source.
type migrateRules struct {
	LeaveOut []string // patterns
	Move     []string // patterns
}

func rulesFor(family string) migrateRules {
	r := migrateRules{
		LeaveOut: append(append([]string{}, migrateLeaveOut...), migrateLeaveOutBy[family]...),
		Move:     append(append([]string{}, migrateMove...), migrateMoveBy[family]...),
	}
	return r
}

// matchPath says whether rel (a path relative to the home, with slashes)
// is a pattern of the list or under one: ".cache" matches ".cache/x/y".
func matchPath(patterns []string, rel string) bool {
	parts := strings.Split(rel, "/")
	for n := 1; n <= len(parts); n++ {
		prefix := strings.Join(parts[:n], "/")
		for _, p := range patterns {
			if strings.Count(p, "/") != n-1 {
				continue
			}
			if ok, _ := filepath.Match(p, prefix); ok {
				return true
			}
		}
	}
	return false
}

// movedPaths are the paths of home that the move patterns name and that
// exist: the patterns expanded, without a path under another and without
// a left-out one. Sorted.
func movedPaths(home string, r migrateRules) []string {
	seen := map[string]bool{}
	for _, p := range r.Move {
		matches, _ := filepath.Glob(filepath.Join(home, p))
		for _, m := range matches {
			rel, err := filepath.Rel(home, m)
			if err != nil || matchPath(r.LeaveOut, rel) {
				continue
			}
			seen[rel] = true
		}
	}
	var out []string
	for rel := range seen {
		out = append(out, rel)
	}
	sort.Strings(out)
	// Drop a path whose parent is moved too.
	var kept []string
	for _, rel := range out {
		under := false
		for _, k := range kept {
			if strings.HasPrefix(rel, k+"/") {
				under = true
				break
			}
		}
		if !under {
			kept = append(kept, rel)
		}
	}
	return kept
}

// isDir says whether path is a directory, not following a link.
func isDir(path string) bool {
	fi, err := os.Lstat(path)
	return err == nil && fi.IsDir()
}
