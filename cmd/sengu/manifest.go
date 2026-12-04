package main

import (
	"fmt"
	"sort"
	"strings"
)

// The files of a backup's manifest (/usr/local/sengu-backup/manifest). A
// Sengu backup writes them in writeManifest, `sengu migrate` in
// migrateManifest, and a restore reads them in readPlan: one list, so the
// writers and the reader cannot drift.
const (
	manifestUsers       = "users"          // name uid, one user per line
	manifestHostname    = "hostname"       // the backed-up machine's name
	manifestRelease     = "release"        // /etc/sengu/release (Sengu only)
	manifestLayout      = "layout"         // diskLayout (Sengu only)
	manifestExtensions  = "extensions"     // file source enabled (Sengu only)
	manifestFlatpakSys  = "flatpak-system" // app-id origin
	manifestFlatpakUser = "flatpak-user-"  // + user name: app-id origin
	// manifestSource marks a migration archive: written only by `sengu
	// migrate`, never by a Sengu backup. key=value lines (sourceInfo).
	manifestSource = "source"
)

// sourceInfo is the manifest's source file: the system a migration archive
// was made on.
type sourceInfo struct {
	Family  string // ubuntu, fedora, opensuse, arch, omarchy or generic
	ID      string // os-release ID
	Version string // os-release VERSION_ID
	Name    string // os-release PRETTY_NAME, or NAME, or "Omarchy"
	Moved   string // the folder in each home that holds the old desktop's settings
}

func (s sourceInfo) format() string {
	kv := map[string]string{"family": s.Family, "id": s.ID, "version": s.Version, "name": s.Name, "moved": s.Moved}
	keys := make([]string, 0, len(kv))
	for k := range kv {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	var b strings.Builder
	for _, k := range keys {
		fmt.Fprintf(&b, "%s=%s\n", k, oneLine(kv[k]))
	}
	return b.String()
}

func parseSourceInfo(s string) sourceInfo {
	var out sourceInfo
	for _, line := range strings.Split(s, "\n") {
		k, v, ok := strings.Cut(strings.TrimSpace(line), "=")
		if !ok {
			continue
		}
		switch k {
		case "family":
			out.Family = v
		case "id":
			out.ID = v
		case "version":
			out.Version = v
		case "name":
			out.Name = v
		case "moved":
			out.Moved = v
		}
	}
	return out
}
