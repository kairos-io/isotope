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
	scoreStart     = 20  // bonus: match at the very start of the text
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

// fold lowercases s and strips accents. orig[i] is the index, in runes of s,
// of the original rune that produced folded[i], so a span in the folded text
// maps back to the original even when folding changes the length.
func fold(s string) (folded []rune, orig []int) {
	i := 0
	for _, r := range s {
		if rep, ok := foldTable[r]; ok {
			for _, fr := range rep {
				folded = append(folded, fr)
				orig = append(orig, i)
			}
		} else {
			folded = append(folded, unicode.ToLower(r))
			orig = append(orig, i)
		}
		i++
	}
	return folded, orig
}

func isWordRune(r rune) bool { return unicode.IsLetter(r) || unicode.IsDigit(r) }

// matchWord looks for the folded word w in the folded text t. It returns the
// score and the [start,end) range in t, or 0 when w is absent. A match at the
// start of a word beats one inside a word; the earliest of the best kind wins.
func matchWord(w, t []rune) (score, start, end int) {
	if len(w) == 0 || len(w) > len(t) {
		return 0, 0, 0
	}
	best, bestAt := 0, -1
	for i := 0; i+len(w) <= len(t); i++ {
		if !runesEqual(t[i:i+len(w)], w) {
			continue
		}
		sc := scoreSubstring
		if i == 0 || !isWordRune(t[i-1]) {
			sc = scorePrefix
		}
		if i == 0 {
			sc += scoreStart
		}
		if sc > best {
			best, bestAt = sc, i
		}
	}
	if bestAt < 0 {
		return 0, 0, 0
	}
	best += scoreCoverage * len(w) / len(t)
	return best, bestAt, bestAt + len(w)
}

func runesEqual(a, b []rune) bool {
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

func queryWords(q string) [][]rune {
	f, _ := fold(q)
	var words [][]rune
	for _, w := range strings.Fields(string(f)) {
		words = append(words, []rune(w))
	}
	return words
}

// Match scores q against s, ignoring case and accents. Every word of q must
// match somewhere in s, or the score is 0. The spans are rune index ranges
// [start, end) into s itself (not into the folded text), sorted and merged,
// for highlighting. Search passes the Title.
func Match(q, s string) (score int, spans [][2]int) {
	words := queryWords(q)
	if len(words) == 0 {
		return 0, nil
	}
	t, orig := fold(s)
	for _, w := range words {
		sc, a, b := matchWord(w, t)
		if sc == 0 {
			return 0, nil
		}
		score += sc
		spans = append(spans, [2]int{orig[a], orig[b-1] + 1})
	}
	return score, mergeSpans(spans)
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
// It returns 0 when any word matches no field.
func scoreResult(words [][]rune, res Result) int {
	title, _ := fold(res.Title)
	detail, _ := fold(res.Detail)
	keys := make([][]rune, len(res.Keywords))
	for i, k := range res.Keywords {
		keys[i], _ = fold(k)
	}
	total := 0
	for _, w := range words {
		best := 0
		if sc, _, _ := matchWord(w, title); sc*weightTitle > best {
			best = sc * weightTitle
		}
		for _, k := range keys {
			if sc, _, _ := matchWord(w, k); sc*weightKeyword > best {
				best = sc * weightKeyword
			}
		}
		if sc, _, _ := matchWord(w, detail); sc*weightDetail > best {
			best = sc * weightDetail
		}
		if best == 0 {
			return 0
		}
		total += best
	}
	return total
}

// Search ranks all against q and groups the hits into sections, in the order
// Best match, Actions, Settings, Apps; empty sections are omitted. The best
// match is the single top result and is removed from its own group. Leading
// and trailing space in q is ignored, and an empty q returns nil. Ties break
// by Recent rank, then title. r may be nil.
func Search(q string, all []Result, r *Recent) []Section {
	words := queryWords(q)
	if len(words) == 0 {
		return nil
	}
	type hit struct {
		res   Result
		score int
		rank  int
		title string
	}
	var hits []hit
	for _, res := range all {
		if sc := scoreResult(words, res); sc > 0 {
			t, _ := fold(res.Title)
			hits = append(hits, hit{res, sc, r.Rank(res.ID), string(t)})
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
