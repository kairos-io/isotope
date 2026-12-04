package launcher

import (
	"strings"

	"github.com/godbus/dbus/v5"
)

// UpdateItem reads io.kairos.SenguUpdate1's Status dict, as the tray does:
// "staged" (a version installed and waiting for its restart) first, then
// state "update-available" with "latest".
func UpdateItem(st map[string]dbus.Variant) (Result, bool) {
	get := func(k string) string {
		s, _ := st[k].Value().(string)
		return s
	}
	run := Command{Argv: []string{"sengu", "system", "updates"}}
	if v := get("staged"); v != "" {
		return Result{ID: "action:update", Kind: KindAction,
			Title:  "Sengu " + strings.TrimPrefix(v, "v") + " is ready to install",
			Detail: "Restart to finish", Keywords: []string{"update", "restart"}, Run: run}, true
	}
	if get("state") == "update-available" {
		if v := get("latest"); v != "" {
			return Result{ID: "action:update", Kind: KindAction,
				Title:  "Sengu " + strings.TrimPrefix(v, "v") + " is available",
				Detail: "Open Sengu System", Keywords: []string{"update", "upgrade"}, Run: run}, true
		}
	}
	return Result{}, false
}
