package launcher

import (
	"strings"

	"github.com/godbus/dbus/v5"

	"github.com/kairos-io/sengu/pkg/i18n"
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
			Title:  i18n.Tf("Sengu %s is ready to install", strings.TrimPrefix(v, "v")),
			Detail: i18n.T("Restart to finish"), Keywords: []string{"update", "restart"}, Run: run}, true
	}
	if get("state") == "update-available" {
		if v := get("latest"); v != "" {
			return Result{ID: "action:update", Kind: KindAction,
				Title:  i18n.Tf("Sengu %s is available", strings.TrimPrefix(v, "v")),
				Detail: i18n.T("Open Sengu System"), Keywords: []string{"update", "upgrade"}, Run: run}, true
		}
	}
	return Result{}, false
}
