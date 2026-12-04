package main

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

// The old system's launchers: its packages' (and on Ubuntu its snaps').
// Variables for the tests.
var migrateAppDirs = []string{"/usr/share/applications", "/var/lib/snapd/desktop/applications"}

// desktopEntry is the part of a .desktop file the report needs.
type desktopEntry struct {
	ID, Name, Exec string
	hidden         bool // NoDisplay, Hidden, OnlyShowIn (a part of one desktop) or Terminal
}

func readDesktopEntry(path string) (desktopEntry, error) {
	f, err := os.Open(path)
	if err != nil {
		return desktopEntry{}, err
	}
	defer f.Close()
	e := desktopEntry{ID: strings.TrimSuffix(filepath.Base(path), ".desktop")}
	in := false
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if strings.HasPrefix(line, "[") {
			in = line == "[Desktop Entry]"
			continue
		}
		k, v, ok := strings.Cut(line, "=")
		if !in || !ok {
			continue
		}
		switch strings.TrimSpace(k) {
		case "Name":
			e.Name = strings.TrimSpace(v)
		case "Exec":
			e.Exec = strings.TrimSpace(v)
		case "NoDisplay", "Hidden", "Terminal":
			if strings.TrimSpace(v) == "true" {
				e.hidden = true
			}
		case "OnlyShowIn":
			e.hidden = true
		}
	}
	return e, sc.Err()
}

// installedApps are the old system's apps with a launcher a user sees,
// sorted by name.
func installedApps() []desktopEntry {
	byID := map[string]desktopEntry{}
	for _, dir := range migrateAppDirs {
		files, _ := filepath.Glob(filepath.Join(dir, "*.desktop"))
		for _, f := range files {
			e, err := readDesktopEntry(f)
			if err != nil || e.hidden || e.Name == "" {
				continue
			}
			byID[e.ID] = e
		}
	}
	out := make([]desktopEntry, 0, len(byID))
	for _, e := range byID {
		out = append(out, e)
	}
	sort.Slice(out, func(i, j int) bool { return strings.ToLower(out[i].Name) < strings.ToLower(out[j].Name) })
	return out
}

// flathubKnown maps launcher IDs of common distribution packages and snaps
// to their Flathub app. A launcher that is already a Flathub ID
// (org.gimp.GIMP) needs no line. The list is checked against Flathub's own
// when that can be read.
var flathubKnown = map[string]string{
	"firefox":                           "org.mozilla.firefox",
	"firefox_firefox":                   "org.mozilla.firefox",
	"firefox-esr":                       "org.mozilla.firefox",
	"thunderbird":                       "org.mozilla.Thunderbird",
	"thunderbird_thunderbird":           "org.mozilla.Thunderbird",
	"chromium":                          "org.chromium.Chromium",
	"chromium-browser":                  "org.chromium.Chromium",
	"chromium_chromium":                 "org.chromium.Chromium",
	"google-chrome":                     "com.google.Chrome",
	"brave-browser":                     "com.brave.Browser",
	"vivaldi-stable":                    "com.vivaldi.Vivaldi",
	"code":                              "com.visualstudio.code",
	"code_code":                         "com.visualstudio.code",
	"visual-studio-code":                "com.visualstudio.code",
	"code-oss":                          "com.visualstudio.code-oss",
	"vlc":                               "org.videolan.VLC",
	"vlc_vlc":                           "org.videolan.VLC",
	"mpv":                               "io.mpv.Mpv",
	"gimp":                              "org.gimp.GIMP",
	"inkscape":                          "org.inkscape.Inkscape",
	"blender":                           "org.blender.Blender",
	"krita":                             "org.kde.krita",
	"kdenlive":                          "org.kde.kdenlive",
	"audacity":                          "org.audacityteam.Audacity",
	"obs":                               "com.obsproject.Studio",
	"darktable":                         "org.darktable.Darktable",
	"shotwell":                          "org.gnome.Shotwell",
	"rhythmbox":                         "org.gnome.Rhythmbox3",
	"calibre-gui":                       "com.calibre_ebook.calibre",
	"libreoffice-startcenter":           "org.libreoffice.LibreOffice",
	"libreoffice-writer":                "org.libreoffice.LibreOffice",
	"libreoffice-calc":                  "org.libreoffice.LibreOffice",
	"libreoffice-impress":               "org.libreoffice.LibreOffice",
	"spotify":                           "com.spotify.Client",
	"spotify_spotify":                   "com.spotify.Client",
	"discord":                           "com.discordapp.Discord",
	"discord_discord":                   "com.discordapp.Discord",
	"slack":                             "com.slack.Slack",
	"slack_slack":                       "com.slack.Slack",
	"steam":                             "com.valvesoftware.Steam",
	"signal-desktop":                    "org.signal.Signal",
	"telegram-desktop":                  "org.telegram.desktop",
	"telegram-desktop_telegram-desktop": "org.telegram.desktop",
	"zoom":                              "us.zoom.Zoom",
	"element-desktop":                   "im.riot.Riot",
	"bitwarden":                         "com.bitwarden.desktop",
	"keepassxc":                         "org.keepassxc.KeePassXC",
	"transmission-gtk":                  "com.transmissionbt.Transmission",
	"filezilla":                         "org.filezillaproject.Filezilla",
	"handbrake":                         "fr.handbrake.ghb",
	"lutris":                            "net.lutris.Lutris",
	"obsidian":                          "md.obsidian.Obsidian",
	"obsidian_obsidian":                 "md.obsidian.Obsidian",
	"postman_postman":                   "com.getpostman.Postman",
	"dbeaver":                           "io.dbeaver.DBeaverCommunity",
	"evince":                            "org.gnome.Evince",
	"eog":                               "org.gnome.eog",
	"gnome-calculator":                  "org.gnome.Calculator",
	"okular":                            "org.kde.okular",
	"gwenview":                          "org.kde.gwenview",
	"nextcloud":                         "com.nextcloud.desktopclient.nextcloud",
	"prismlauncher":                     "org.prismlauncher.PrismLauncher",
}

// flathubApps is the set of Flathub app IDs, or nil when it cannot be
// read: from the old system's Flathub remote, else from Flathub's API. A
// variable for the tests.
var flathubApps = func() map[string]bool {
	if flatpakPresent() {
		if out, err := sysCommand("flatpak", "remote-ls", "--system", "--app", "--columns=application", "flathub").Output(); err == nil {
			set := map[string]bool{}
			for _, l := range strings.Fields(string(out)) {
				set[l] = true
			}
			if len(set) > 0 {
				return set
			}
		}
	}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, "https://flathub.org/api/v2/appstream", nil)
	if err != nil {
		return nil
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return nil
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil
	}
	var ids []string
	if err := json.NewDecoder(resp.Body).Decode(&ids); err != nil || len(ids) == 0 {
		return nil
	}
	set := make(map[string]bool, len(ids))
	for _, id := range ids {
		set[id] = true
	}
	return set
}

// appMatch is one app of the old system and its Flathub app, if any.
type appMatch struct {
	Name, ID, Flathub string
	Checked           bool // Flathub's list confirmed it
}

// matchApps finds each app's Flathub app. known nil: Flathub's list could
// not be read; the table's guesses stay, marked not checked.
func matchApps(apps []desktopEntry, known map[string]bool) []appMatch {
	var out []appMatch
	seen := map[string]bool{}
	for _, a := range apps {
		m := appMatch{Name: a.Name, ID: a.ID}
		cands := []string{a.ID}
		if id, ok := flathubKnown[a.ID]; ok {
			cands = []string{id, a.ID}
		}
		for _, c := range cands {
			if known != nil && known[c] {
				m.Flathub, m.Checked = c, true
				break
			}
			if known == nil && c != a.ID {
				m.Flathub = c
				break
			}
		}
		// One line per Flathub app: LibreOffice has five launchers.
		if m.Flathub != "" {
			if seen[m.Flathub] {
				continue
			}
			seen[m.Flathub] = true
		}
		out = append(out, m)
	}
	return out
}

// webApp is a launcher that opens a site in a browser's app mode, as
// Omarchy makes them.
type webApp struct{ Name, URL string }

// webApps are the launchers in dir (a home's .local/share/applications)
// whose command has --app=URL.
func webApps(dir string) []webApp {
	files, _ := filepath.Glob(filepath.Join(dir, "*.desktop"))
	var out []webApp
	for _, f := range files {
		e, err := readDesktopEntry(f)
		if err != nil {
			continue
		}
		for _, w := range strings.Fields(e.Exec) {
			if u, ok := strings.CutPrefix(strings.Trim(w, `"'`), "--app="); ok && strings.Trim(u, `"'`) != "" {
				u = strings.Trim(u, `"'`)
				out = append(out, webApp{Name: e.Name, URL: u})
				break
			}
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out
}

// reportData is what one home's report says.
type reportData struct {
	Source   sourceInfo
	Moved    []string // relative paths moved into the folder
	LeftOut  []string // the patterns left out
	Flatpaks []string // app IDs restore installs again (system and the user's)
	Apps     []appMatch
	Checked  bool // Flathub's list was read
	WebApps  []webApp
	Adopted  []adoption
}

// migrateReport is the README.txt of a home's moved folder.
func migrateReport(d reportData) string {
	var b strings.Builder
	p := func(format string, a ...any) { fmt.Fprintf(&b, format, a...) }
	p("Moved from %s\n", d.Source.Name)
	p("%s\n\n", strings.Repeat("=", len("Moved from ")+len(d.Source.Name)))
	p("These files came from %s with `sengu migrate`.\n\n", d.Source.Name)

	p("1. The settings of your old desktop\n\n")
	p("Sengu starts with a clean desktop. The settings of your old desktop\n")
	p("are in this folder, at the same paths as in your old home. They have\n")
	p("no effect here. To use one again, copy it back to your home.\n")
	if len(d.Moved) == 0 {
		p("\nThere were none.\n")
	} else {
		p("\n")
		for _, m := range d.Moved {
			p("  ~/%s\n", m)
		}
	}

	if len(d.Adopted) > 0 {
		p("\nYour data of these apps is already where their Flathub app reads it.\n")
		p("Install the app, and it opens with your profile, mail or settings:\n\n")
		for _, a := range d.Adopted {
			p("  %-32s ~/%s (was ~/%s)\n", a.App, a.To, a.From)
		}
	}

	p("\n2. Apps that come back by themselves\n\n")
	if len(d.Flatpaks) == 0 {
		p("You had no Flatpak apps. Install apps from the Apps page of Sengu System.\n")
	} else {
		p("The restore installs these Flatpak apps again from Flathub:\n\n")
		for _, f := range d.Flatpaks {
			p("  %s\n", f)
		}
	}

	var found, missing []appMatch
	for _, a := range d.Apps {
		if a.Flathub != "" {
			found = append(found, a)
		} else {
			missing = append(missing, a)
		}
	}
	p("\n3. Your old apps that are on Flathub\n\n")
	if !d.Checked {
		p("Flathub's list of apps could not be read when the archive was made,\n")
		p("so these are guesses. Search for each on the Apps page of Sengu System.\n\n")
	} else if len(found) > 0 {
		p("Install each from the Apps page of Sengu System, or in a terminal\n")
		p("with the command shown.\n\n")
	}
	if len(found) == 0 {
		p("None found.\n")
	}
	for _, a := range found {
		p("  %-32s flatpak install flathub %s\n", a.Name, a.Flathub)
	}

	p("\n4. Your old apps with no match on Flathub\n\n")
	if len(missing) == 0 {
		p("None.\n")
	} else {
		p("Search for these, or for another app that does the same job, on the\n")
		p("Apps page of Sengu System.\n\n")
		for _, a := range missing {
			p("  %s\n", a.Name)
		}
	}

	if len(d.WebApps) > 0 {
		p("\n5. Web apps\n\n")
		p("Your old system opened these sites as apps. Open them in your browser\n")
		p("here, or install them again from your browser's menu.\n\n")
		for _, w := range d.WebApps {
			p("  %-32s %s\n", w.Name, w.URL)
		}
	}

	p("\nLeft out, because they can be downloaded again:\n\n")
	for _, l := range d.LeftOut {
		p("  ~/%s\n", l)
	}
	return b.String()
}
