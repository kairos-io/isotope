package main

import (
	"image"
	"os"
	"testing"
	"time"

	"github.com/kairos-io/isotope/pkg/cosmictheme"
	"github.com/kairos-io/isotope/pkg/guikit"
	"github.com/kairos-io/isotope/pkg/i18n"
)

// The Look & feel page on COSMIC, in COSMIC's dark theme with its header
// bar, at the window's opening size: testdata/look-dock.png (Isotope's
// style), look-style-picker.png (Change… opened), look-custom-confirm.png
// (a changed panel and a dock size of XL, then Isotope picked),
// look-effects.png (scrolled to WINDOW EFFECTS, some effects changed),
// look-effects-off.png (the effects off, at the page's end: their rows
// faded, the dock's not), look-no-dock.png (a style without a dock: one
// line instead of the dock's rows) and the first
// in Italian, i18n-it-look.png. Same harness as
// native_screenshot_test.go; `go test -tags nox11,novulkan -run
// TestLookScreenshots ./cmd/isotope-system/ -update` rewrites them.
func TestLookScreenshots(t *testing.T) {
	needGPU(t)
	shot := func(t *testing.T, user map[string]string) (*UI, *lookPage) {
		u, p, _, _, _ := lookUI(t, true, user)
		u.SetPalette(guikit.CosmicPalette(cosmictheme.Load([]string{cosmicTestDir}, os.ReadFile)))
		u.bar = &guikit.HeaderBar{Left: true, Title: PageLook.Title()}
		u.pageAt = time.Time{}
		return u, p
	}
	sz := image.Pt(defWindowW, defWindowH)
	t.Run("dock", func(t *testing.T) {
		u, _ := shot(t, nil)
		compare(t, "look-dock", render(t, u, sz))
	})
	t.Run("style-picker", func(t *testing.T) {
		u, p := shot(t, nil)
		clickLook(u, &p.change)
		waitQuestion(t, u, "Choose a style")
		compare(t, "look-style-picker", render(t, u, sz))
	})
	t.Run("custom-confirm", func(t *testing.T) {
		u, p := shot(t, map[string]string{
			".config/cosmic/com.system76.CosmicPanel.Panel/v1/size": "S",
			dockDir + "/size": "XL",
		})
		pickStyle(t, u, p, 0)
		waitQuestion(t, u, "Replace your panel settings?")
		compare(t, "look-custom-confirm", render(t, u, sz))
	})
	t.Run("no-dock", func(t *testing.T) {
		u, _ := shot(t, map[string]string{ // Bottom Panel's files
			".config/cosmic/com.system76.CosmicPanel/v1/entries":      "[\"Panel\"]",
			".config/cosmic/com.system76.CosmicPanel.Panel/v1/anchor": "Bottom",
		})
		compare(t, "look-no-dock", render(t, u, sz))
	})
	effects := func(t *testing.T, name string, scroll int, user map[string]string) {
		u, p := shot(t, user)
		render(t, u, sz) // lays the page out once, so the list can scroll
		p.list.Position.First, p.list.Position.Offset = 0, scroll
		compare(t, name, render(t, u, sz))
	}
	t.Run("effects", func(t *testing.T) {
		effects(t, "look-effects", lookEffectsScroll, map[string]string{
			effectsDir + "/close":  "Burn",
			effectsDir + "/wobbly": "true",
		})
	})
	t.Run("effects-off", func(t *testing.T) {
		effects(t, "look-effects-off", 100000, map[string]string{effectsDir + "/enabled": "false"})
	})
	t.Run("it", func(t *testing.T) {
		t.Cleanup(func() { i18n.SetLanguage() })
		if i18n.SetLanguage("it") != "it" {
			t.Fatal("no it catalog")
		}
		u, _ := shot(t, nil)
		compare(t, "i18n-it-look", render(t, u, sz))
	})
}

// lookEffectsScroll scrolls the page to the WINDOW EFFECTS heading.
const lookEffectsScroll = 496
