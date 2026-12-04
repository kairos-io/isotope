package launcher

import (
	"reflect"
	"testing"
)

func TestMatchWordPrefixBeatsSubstring(t *testing.T) {
	a, _ := Match("fire", "Firefox")
	b, _ := Match("fire", "Campfire")
	if a <= b || b == 0 {
		t.Fatalf("Firefox=%d Campfire=%d, want Firefox > Campfire > 0", a, b)
	}
}

func TestMatchAccents(t *testing.T) {
	sc, spans := Match("cafe", "Café")
	if sc == 0 || !reflect.DeepEqual(spans, [][2]int{{0, 4}}) {
		t.Fatalf("score=%d spans=%v", sc, spans)
	}
	if sc, _ := Match("café", "Cafe"); sc == 0 {
		t.Fatal("accented query must match plain text")
	}
}

func TestMatchSpansMapBackAfterLengthChange(t *testing.T) {
	// ß folds to "ss": span for "ss" covers the one original rune.
	_, spans := Match("ss", "Straße")
	if !reflect.DeepEqual(spans, [][2]int{{4, 5}}) {
		t.Fatalf("spans=%v", spans)
	}
	_, spans = Match("e", "Straße")
	if !reflect.DeepEqual(spans, [][2]int{{5, 6}}) {
		t.Fatalf("spans=%v", spans)
	}
	_, spans = Match("fe", "ßßfe")
	if !reflect.DeepEqual(spans, [][2]int{{2, 4}}) {
		t.Fatalf("spans=%v", spans)
	}
}

func TestMatchMultiWord(t *testing.T) {
	sc, spans := Match("  fox  fire ", "Firefox")
	if sc == 0 || !reflect.DeepEqual(spans, [][2]int{{0, 7}}) {
		t.Fatalf("score=%d spans=%v", sc, spans)
	}
	if sc, _ := Match("fire zzz", "Firefox"); sc != 0 {
		t.Fatal("a missing word must fail the match")
	}
	if sc, sp := Match("   ", "x"); sc != 0 || sp != nil {
		t.Fatal("blank query matches nothing")
	}
}

func fixtures() []Result {
	return []Result{
		{ID: "toggle:bluetooth", Kind: KindToggle, Title: "Bluetooth"},
		{ID: "action:bt-send", Kind: KindAction, Title: "Send a file over Bluetooth…"},
		{ID: "setting:bluetooth", Kind: KindSetting, Title: "Bluetooth settings", Detail: "Pair devices"},
		{ID: "app:blue.desktop", Kind: KindApp, Title: "Blue Recorder"},
		{ID: "flathub:org.blue", Kind: KindFlathub, Title: "Blueprint Designer"},
		{ID: "app:firefox.desktop", Kind: KindApp, Title: "Firefox"},
	}
}

func TestSearchSections(t *testing.T) {
	secs := Search("blu", fixtures(), nil)
	var names []string
	for _, s := range secs {
		names = append(names, s.Name)
	}
	if want := []string{"Best match", "Actions", "Settings", "Apps"}; !reflect.DeepEqual(names, want) {
		t.Fatalf("sections %v, want %v", names, want)
	}
	if secs[0].Results[0].ID != "toggle:bluetooth" || len(secs[0].Results) != 1 {
		t.Fatalf("best match %+v", secs[0].Results)
	}
	if len(secs[1].Results) != 1 || secs[1].Results[0].Title != "Send a file over Bluetooth…" {
		t.Fatalf("actions %+v", secs[1].Results)
	}
	apps := secs[3].Results
	if len(apps) != 2 || apps[0].Title != "Blue Recorder" || apps[1].Kind != KindFlathub {
		t.Fatalf("apps %+v", apps)
	}
}

func TestSearchEdges(t *testing.T) {
	if Search("  ", fixtures(), nil) != nil {
		t.Fatal("blank query must return nil")
	}
	if Search("zzzz", fixtures(), nil) != nil {
		t.Fatal("no hits must return nil")
	}
	secs := Search(" firefox ", fixtures(), nil)
	if len(secs) != 1 || secs[0].Name != "Best match" {
		t.Fatalf("got %+v", secs)
	}
}

func TestRecentBreaksTies(t *testing.T) {
	all := []Result{
		{ID: "app:a", Kind: KindApp, Title: "Term A"},
		{ID: "app:b", Kind: KindApp, Title: "Term B"},
	}
	secs := Search("term", all, nil)
	if secs[0].Results[0].ID != "app:a" {
		t.Fatalf("title tiebreak failed: %+v", secs)
	}
	r := OpenRecent(t.TempDir())
	if err := r.Add("app:b"); err != nil {
		t.Fatal(err)
	}
	secs = Search("term", all, r)
	if secs[0].Results[0].ID != "app:b" {
		t.Fatalf("recent tiebreak failed: %+v", secs)
	}
}

func TestRecentBeatsTitleLength(t *testing.T) {
	all := []Result{
		{ID: "app:files", Kind: KindApp, Title: "Files"},
		{ID: "app:firefox", Kind: KindApp, Title: "Firefox"},
	}
	if secs := Search("fi", all, nil); secs[0].Results[0].ID != "app:files" {
		t.Fatalf("without recents the shorter title leads: %+v", secs)
	}
	r := OpenRecent(t.TempDir())
	if err := r.Add("app:firefox"); err != nil {
		t.Fatal(err)
	}
	if secs := Search("fi", all, r); secs[0].Results[0].ID != "app:firefox" {
		t.Fatalf("recent Firefox must lead: %+v", secs)
	}
}

func TestRecentNeverBeatsPrefixOverSubstring(t *testing.T) {
	all := []Result{
		{ID: "app:fire", Kind: KindApp, Title: "Firefox"},
		{ID: "app:camp", Kind: KindApp, Title: "Campfire"},
	}
	r := OpenRecent(t.TempDir())
	r.Add("app:camp")
	if secs := Search("fire", all, r); secs[0].Results[0].ID != "app:fire" {
		t.Fatalf("prefix must beat a recent substring: %+v", secs)
	}
}

func TestMatchPunctuation(t *testing.T) {
	sc, spans := Match("wifi", "Wi-Fi")
	if sc == 0 || !reflect.DeepEqual(spans, [][2]int{{0, 2}, {3, 5}}) {
		t.Fatalf("score=%d spans=%v", sc, spans)
	}
	if sc, _ := Match("wi-fi", "Wi-Fi"); sc == 0 {
		t.Fatal("punctuated query must still match")
	}
	res := []Result{{ID: "toggle:wifi", Kind: KindToggle, Title: "Wi-Fi"}}
	if Search("wifi", res, nil) == nil {
		t.Fatal("Search must find Wi-Fi by wifi")
	}
}

// A word that starts the text earns nothing over the same word later on:
// "scr" picks "Take a screenshot", which it covers more of, over
// "Screenshot of an area or window".
func TestStartOfTextIsNoBonus(t *testing.T) {
	all := Actions([]byte("Capture\n"), false)
	if got := Search("scr", all, nil)[0].Results[0].Title; got != "Take a screenshot" {
		t.Fatalf("best match %q", got)
	}
}

// "fi" over a realistic set: the titles where "fi" starts a word rank
// above the ones where it sits inside a word, in every section, and the
// order among them stays put.
func TestShortQueryWordStartsFirst(t *testing.T) {
	all := []Result{
		{ID: "app:org.gnome.Nautilus.desktop", Kind: KindApp, Title: "Files", Detail: "Access and organise files"},
		{ID: "app:firefox.desktop", Kind: KindApp, Title: "Firefox", Detail: "Web Browser"},
		{ID: "app:fish.desktop", Kind: KindApp, Title: "Fish shell", Detail: "Friendly interactive shell"},
		{ID: "app:profile-manager.desktop", Kind: KindApp, Title: "Profile Manager"},
		{ID: "app:amplifier.desktop", Kind: KindApp, Title: "Amplifier"},
		{ID: "toggle:wifi", Kind: KindToggle, Title: "Wi-Fi"},
		{ID: "setting:network", Kind: KindSetting, Title: "Wi-Fi", Keywords: []string{"network", "wireless"}},
		{ID: "setting:notifications", Kind: KindSetting, Title: "Notifications"},
	}
	var got []string
	for _, s := range Search("fi", all, nil) {
		for _, r := range s.Results {
			got = append(got, s.Name+": "+r.Title)
		}
	}
	want := []string{
		"Best match: Files",
		"Actions: Wi-Fi",
		"Settings: Wi-Fi",
		"Settings: Notifications",
		"Apps: Firefox",
		"Apps: Fish shell",
		"Apps: Amplifier",
		"Apps: Profile Manager",
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got\n%q\nwant\n%q", got, want)
	}
	for _, c := range []struct {
		title string
		want  bool
	}{{"Firefox", true}, {"Wi-Fi", true}, {"Profile Manager", false}, {"Amplifier", false}} {
		if StartsWords("fi", c.title) != c.want {
			t.Errorf("StartsWords(fi, %q) = %v", c.title, !c.want)
		}
	}
	if StartsWords("  ", "Firefox") {
		t.Error("a blank query starts no word")
	}
}
