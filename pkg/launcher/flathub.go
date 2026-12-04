package launcher

import "github.com/kairos-io/sengu/pkg/flatpak"

const flathubCap = 3

// Flathub is up to three catalog matches for q that are not installed. It
// reuses the catalog's own Search. An ID Sengu System would refuse is not
// offered.
func Flathub(cat *flatpak.Catalog, q string, installed map[string]bool) []Result {
	var out []Result
	for _, a := range cat.Search(q) {
		if installed[a.ID] || !flatpak.ValidAppID(a.ID) {
			continue
		}
		out = append(out, Result{
			ID: "flathub:" + a.ID, Kind: KindFlathub, Title: a.Name, Detail: a.Summary, Icon: a.Icon,
			Run: Command{Argv: []string{"sengu", "system", "apps", "details", a.ID}},
		})
		if len(out) == flathubCap {
			break
		}
	}
	return out
}
