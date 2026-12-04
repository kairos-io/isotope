package launcher

import (
	"sort"
	"strings"
	"unicode"
)

// Section is one group of results in the window.
type Section struct {
	Name    string
	Results []Result
}

const (
	scorePrefix    = 100 // query word starts a word in the text
	scoreSubstring = 40  // query word sits inside a word
	scoreCoverage  = 30  // bonus scaled by how much of the text the word covers

	weightTitle   = 3
	weightKeyword = 2
	weightDetail  = 1
)

// foldTable maps Latin-1 Supplement and Latin Extended-A letters to ASCII.
var foldTable = buildFoldTable()

func buildFoldTable() map[rune]string {
	m := map[rune]string{}
	add := func(base string, runes string) {
		for _, r := range runes {
			m[r] = base
		}
	}
	add("a", "àáâãäåāăąÀÁÂÃÄÅĀĂĄ")
	add("c", "çćĉċčÇĆĈĊČ")
	add("d", "ďđĎĐÐð")
	add("e", "èéêëēĕėęěÈÉÊËĒĔĖĘĚ")
	add("g", "ĝğġģĜĞĠĢ")
	add("h", "ĥħĤĦ")
	add("i", "ìíîïĩīĭįıÌÍÎÏĨĪĬĮİ")
	add("j", "ĵĴ")
	add("k", "ķĸĶ")
	add("l", "ĺļľŀłĹĻĽĿŁ")
	add("n", "ñńņňŉŋÑŃŅŇŊ")
	add("o", "òóôõöøōŏőÒÓÔÕÖØŌŎŐ")
	add("r", "ŕŗřŔŖŘ")
	add("s", "śŝşšŚŜŞŠ")
	add("t", "ţťŧŢŤŦ")
	add("u", "ùúûüũūŭůűųÙÚÛÜŨŪŬŮŰŲ")
	add("w", "ŵŴ")
	add("y", "ýÿŷÝŶŸ")
	add("z", "źżžŹŻŽ")
	m['ß'] = "ss"
	m['æ'], m['Æ'] = "ae", "ae"
	m['œ'], m['Œ'] = "oe", "oe"
	m['þ'], m['Þ'] = "th", "th"
	return m
}

// folded is lowercased, accent-free text. orig[i] is the index, in runes of
// the original string, of the rune that produced r[i], so a span in the
// folded text maps back to the original even when folding changes the length
// or drops punctuation.
type folded struct {
	r    []rune
	orig []int
}

func isPunct(r rune) bool {
	switch r {
	case '-', '.', '\'', '\u2019', '\u2010', '\u2011', '_':
		return true
	}
	return false
}

// fold lowercases s and strips accents; with strip set it also drops
// hyphens, dots, apostrophes and underscores.
func fold(s string, strip bool) folded {
	var f folded
	i := 0
	for _, r := range s {
		if strip && isPunct(r) {
			i++
			continue
		}
		if rep, ok := foldTable[r]; ok {
			for _, fr := range rep {
				f.r = append(f.r, fr)
				f.orig = append(f.orig, i)
			}
		} else {
			f.r = append(f.r, unicode.ToLower(r))
			f.orig = append(f.orig, i)
		}
		i++
	}
	return f
}

// spans maps the folded range [a,b) back to original rune ranges. Runs that
// are not adjacent in the original (a dropped hyphen between) stay separate.
func (f folded) spans(a, b int) [][2]int {
	var out [][2]int
	for k := a; k < b; k++ {
		o := f.orig[k]
		if n := len(out); n > 0 && o < out[n-1][1] {
			continue // second rune of a multi-rune fold such as ss
		} else if n > 0 && o == out[n-1][1] {
			out[n-1][1] = o + 1
			continue
		}
		out = append(out, [2]int{o, o + 1})
	}
	return out
}

// text holds the two views of one field: plain and punctuation-stripped.
type text struct{ plain, stripped folded }

func newText(s string) text { return text{fold(s, false), fold(s, true)} }

// word is a query word in both views.
type word struct{ plain, stripped []rune }

func isWordRune(r rune) bool { return unicode.IsLetter(r) || unicode.IsDigit(r) }

// matchWord looks for w in t. It returns the tier score (prefix or
// substring), a coverage bonus kept apart so the caller can rank recents
// above it, and the [start,end) range in t. The tier
// is 0 when w is absent. A match at the start of a word beats one inside a
// word; the earliest of the best kind wins.
func matchWord(w []rune, t []rune) (tier, cover, start, end int) {
	if len(w) == 0 || len(w) > len(t) {
		return
	}
	bestAt := -1
	for i := 0; i+len(w) <= len(t); i++ {
		if !runesEqual(t[i:i+len(w)], w) {
			continue
		}
		sc := scoreSubstring
		if i == 0 || !isWordRune(t[i-1]) {
			sc = scorePrefix
		}
		if sc > tier {
			tier, bestAt = sc, i
		}
	}
	if bestAt < 0 {
		return 0, 0, 0, 0
	}
	return tier, scoreCoverage * len(w) / len(t), bestAt, bestAt + len(w)
}

// matchText tries both views of the field and keeps the better match.
func matchText(w word, t text) (tier, cover int, spans [][2]int) {
	tier, cover, a, b := matchWord(w.plain, t.plain.r)
	if tier > 0 {
		spans = t.plain.spans(a, b)
	}
	if len(w.stripped) > 0 && len(t.stripped.r) != len(t.plain.r) {
		st, sc, sa, sb := matchWord(w.stripped, t.stripped.r)
		if st+sc > tier+cover {
			tier, cover, spans = st, sc, t.stripped.spans(sa, sb)
		}
	}
	return tier, cover, spans
}

func runesEqual(a, b []rune) bool {
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

func queryWords(q string) []word {
	var words []word
	for _, w := range strings.Fields(string(fold(q, false).r)) {
		words = append(words, word{[]rune(w), fold(w, true).r})
	}
	return words
}

// Match scores q against s, ignoring case, accents and punctuation such as
// the hyphen in "Wi-Fi". Every word of q must match somewhere in s, or the
// score is 0. The spans are rune index ranges [start, end) into s itself
// (not into the folded text), sorted and merged, for highlighting. Search
// passes the Title.
func Match(q, s string) (score int, spans [][2]int) {
	words := queryWords(q)
	if len(words) == 0 {
		return 0, nil
	}
	t := newText(s)
	for _, w := range words {
		tier, cover, sp := matchText(w, t)
		if tier == 0 {
			return 0, nil
		}
		score += tier + cover
		spans = append(spans, sp...)
	}
	return score, mergeSpans(spans)
}

// StartsWords says whether every word of q starts a word in s: "fi"
// against "Firefox" or "Wi-Fi", not "Profile". The launcher asks Flathub
// only when no installed app passes this.
func StartsWords(q, s string) bool {
	words := queryWords(q)
	if len(words) == 0 {
		return false
	}
	t := newText(s)
	for _, w := range words {
		if tier, _, _ := matchText(w, t); tier != scorePrefix {
			return false
		}
	}
	return true
}

func mergeSpans(spans [][2]int) [][2]int {
	sort.Slice(spans, func(i, j int) bool { return spans[i][0] < spans[j][0] })
	out := spans[:0]
	for _, sp := range spans {
		if n := len(out); n > 0 && sp[0] <= out[n-1][1] {
			if sp[1] > out[n-1][1] {
				out[n-1][1] = sp[1]
			}
			continue
		}
		out = append(out, sp)
	}
	return out
}

// scoreResult sums, over the query words, the best weighted field score.
// tier is the match quality, cover the finer coverage bonus; both are 0 when
// any word matches no field. The one-rune query skips Detail, where it would
// match almost everything.
func scoreResult(words []word, res Result) (tier, cover int) {
	title := newText(res.Title)
	detail := newText(res.Detail)
	keys := make([]text, len(res.Keywords))
	for i, k := range res.Keywords {
		keys[i] = newText(k)
	}
	for _, w := range words {
		bt, bc := 0, 0
		try := func(t text, weight int) {
			tr, cv, _ := matchText(w, t)
			if tr*weight > bt || (tr*weight == bt && cv*weight > bc) {
				bt, bc = tr*weight, cv*weight
			}
		}
		try(title, weightTitle)
		for _, k := range keys {
			try(k, weightKeyword)
		}
		if len(w.plain) > 1 {
			try(detail, weightDetail)
		}
		if bt == 0 {
			return 0, 0
		}
		tier += bt
		cover += bc
	}
	return tier, cover
}

// Search ranks all against q and groups the hits into sections, in the order
// Best match, Actions, Settings, Apps; empty sections are omitted. The best
// match is the single top result and is removed from its own group. Leading
// and trailing space in q is ignored, and an empty q returns nil. Ties break
// by Recent rank, then how much of the title the query covers, then title. r may be nil.
func Search(q string, all []Result, r *Recent) []Section {
	words := queryWords(q)
	if len(words) == 0 {
		return nil
	}
	type hit struct {
		res   Result
		score int // match tier; recency outranks the coverage bonus
		cover int
		rank  int
		title string
	}
	var hits []hit
	for _, res := range all {
		if sc, cv := scoreResult(words, res); sc > 0 {
			hits = append(hits, hit{res, sc, cv, r.Rank(res.ID), string(fold(res.Title, false).r)})
		}
	}
	if len(hits) == 0 {
		return nil
	}
	sort.SliceStable(hits, func(i, j int) bool {
		a, b := hits[i], hits[j]
		if a.score != b.score {
			return a.score > b.score
		}
		if a.rank != b.rank {
			if a.rank < 0 {
				return false
			}
			if b.rank < 0 {
				return true
			}
			return a.rank < b.rank
		}
		if a.cover != b.cover {
			return a.cover > b.cover
		}
		return a.title < b.title
	})

	groups := map[string][]Result{}
	for _, h := range hits[1:] {
		name := "Apps"
		switch h.res.Kind {
		case KindToggle, KindAction:
			name = "Actions"
		case KindSetting:
			name = "Settings"
		}
		groups[name] = append(groups[name], h.res)
	}
	// Installed apps come before Flathub suggestions; order within each kind stays.
	sort.SliceStable(groups["Apps"], func(i, j int) bool {
		return groups["Apps"][i].Kind == KindApp && groups["Apps"][j].Kind != KindApp
	})
	sections := []Section{{Name: "Best match", Results: []Result{hits[0].res}}}
	for _, name := range []string{"Actions", "Settings", "Apps"} {
		if len(groups[name]) > 0 {
			sections = append(sections, Section{Name: name, Results: groups[name]})
		}
	}
	return sections
}
