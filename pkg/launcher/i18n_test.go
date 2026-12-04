package launcher

import (
	"testing"

	"github.com/kairos-io/sengu/pkg/i18n"
)

// A search matches the shown (translated) title and the English words.
func TestSearchTranslatedTitles(t *testing.T) {
	i18n.SetLanguage("it")
	t.Cleanup(func() { i18n.SetLanguage("C") })
	all := append(Actions([]byte("Power\t\n"), false), Settings(false)...)
	first := func(q string) string {
		for _, s := range Search(q, all, nil) {
			return s.Results[0].ID
		}
		return ""
	}
	for q, want := range map[string]string{
		"spegni":    "action:Power/poweroff",
		"power off": "action:Power/poweroff",
		"stampanti": "setting:printers",
		"printers":  "setting:printers",
	} {
		if got := first(q); got != want {
			t.Errorf("Search(%q) best = %q, want %q", q, got, want)
		}
	}
	if got := Actions([]byte("Power\t\n"), false)[4]; got.Title != "Spegni" || got.Confirm != "Premi ↵ di nuovo per spegnere" || got.Run.Argv[1] != "Power" || got.Run.Argv[2] != "poweroff" {
		t.Errorf("poweroff = %+v", got)
	}
}
