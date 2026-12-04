package flatpak

import (
	"strings"
	"testing"
)

func TestValidAppID(t *testing.T) {
	for _, id := range []string{"org.gimp.GIMP", "com.github.tchx84.Flatseal", "org.a_b.C-d", "a.b.c", "io.github.foo_bar.App2"} {
		if !ValidAppID(id) {
			t.Errorf("%q rejected", id)
		}
	}
	for _, id := range []string{"", "org.gimp", "nodots", "org..GIMP", ".org.gimp.GIMP", "org.gimp.GIMP.", "1org.gimp.GIMP",
		"org.1gimp.GIMP", "org.gimp.1GIMP", "org.gi-mp.GIMP", "org.gimp.GI MP", "org.gimp.GIMP/../x", "org.gimp.GIMP\n",
		"org.gimp." + strings.Repeat("a", 250)} {
		if ValidAppID(id) {
			t.Errorf("%q accepted", id)
		}
	}
}
