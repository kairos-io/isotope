package launcher

import (
	"regexp"
	"strings"
)

// normalizeSVG rewrites the constructs that oksvg (pinned at its 2022
// revision) draws wrong into ones it draws right. Icon themes use all of
// them: Sengu's own app icon, COSMIC's Conflux theme and hicolor icons
// exported from Inkscape and Figma.
//
//   - scale(s) with one argument: oksvg reads it as scale(s, 0), so the
//     shape has no height. It becomes scale(s s).
//   - Path data that repeats a command without its letter (an arc after
//     an arc): oksvg misreads some of it, and a path can cover the whole
//     icon. Every segment gets its letter.
//   - stop-color and stop-opacity in a stop's style attribute: oksvg reads
//     them only as attributes. They are copied into attributes.
//   - Gradients: oksvg resolves url(#id) when it reads the element that
//     uses it, so a gradient defined later is black, and it does not
//     follow xlink:href, so a gradient that takes its stops from another
//     has none. Every gradient moves to a <defs> at the top of the
//     document, with the stops, gradientUnits, gradientTransform and
//     spreadMethod of the one it links to where it has none of its own.
//
// It works on the text with regular expressions, not an XML parser: the
// input is an icon file, and anything it cannot read is left as it was.
func normalizeSVG(b []byte) []byte {
	s := reScale1.ReplaceAllString(string(b), "scale($1 $1)")
	s = explicitPaths(s)
	s = reStop.ReplaceAllStringFunc(s, stopStyleToAttrs)
	return []byte(hoistGradients(s))
}

var (
	reScale1   = regexp.MustCompile(`scale\(\s*([-+]?[0-9.]+(?:[eE][-+]?[0-9]+)?)\s*\)`)
	reStop     = regexp.MustCompile(`<stop\b[^>]*>`)
	reStyle    = regexp.MustCompile(`\bstyle\s*=\s*(?:"([^"]*)"|'([^']*)')`)
	reGradFull = regexp.MustCompile(`(?s)<(linearGradient|radialGradient)\b([^>]*?)>(.*?)</(?:linearGradient|radialGradient)\s*>`)
	reGradSelf = regexp.MustCompile(`<(linearGradient|radialGradient)\b([^>]*?)/>`)
	reID       = regexp.MustCompile(`(?:^|\s)id\s*=\s*["']([^"']+)["']`)
	reHref     = regexp.MustCompile(`(?:^|\s)(?:xlink:)?href\s*=\s*["']#([^"']+)["']`)
	reSvgOpen  = regexp.MustCompile(`<svg\b[^>]*>`)
	rePathData = regexp.MustCompile(`(\sd\s*=\s*)(?:"([^"]*)"|'([^']*)')`)
	inherited  = map[string]*regexp.Regexp{}
)

func init() {
	for _, a := range []string{"gradientUnits", "gradientTransform", "spreadMethod"} {
		inherited[a] = regexp.MustCompile(`(?:^|\s)` + a + `\s*=\s*(?:"[^"]*"|'[^']*')`)
	}
}

// hasAttr says whether the attribute list or tag text sets name.
func hasAttr(attrs, name string) bool {
	return regexp.MustCompile(`(?:^|\s)` + regexp.QuoteMeta(name) + `\s*=`).MatchString(attrs)
}

func stopStyleToAttrs(tag string) string {
	m := reStyle.FindStringSubmatch(tag)
	if m == nil {
		return tag
	}
	var add strings.Builder
	for _, decl := range strings.Split(m[1]+m[2], ";") {
		k, v, ok := strings.Cut(decl, ":")
		k, v = strings.TrimSpace(k), strings.TrimSpace(v)
		if ok && (k == "stop-color" || k == "stop-opacity") && !hasAttr(tag, k) && !strings.ContainsAny(v, `"'<>`) {
			add.WriteString(" " + k + `="` + v + `"`)
		}
	}
	if add.Len() == 0 {
		return tag
	}
	end := len(tag) - 1
	if strings.HasSuffix(tag, "/>") {
		end--
	}
	return tag[:end] + add.String() + tag[end:]
}

type svgGradient struct{ kind, attrs, body string }

func hoistGradients(s string) string {
	open := reSvgOpen.FindStringIndex(s)
	if open == nil {
		return s
	}
	var grads []svgGradient
	take := func(re *regexp.Regexp) func(string) string {
		return func(m string) string {
			p := re.FindStringSubmatch(m)
			g := svgGradient{kind: p[1], attrs: p[2]}
			if len(p) > 3 {
				g.body = p[3]
			}
			grads = append(grads, g)
			return ""
		}
	}
	head, rest := s[:open[1]], s[open[1]:]
	rest = reGradFull.ReplaceAllStringFunc(rest, take(reGradFull))
	rest = reGradSelf.ReplaceAllStringFunc(rest, take(reGradSelf))
	if len(grads) == 0 {
		return s
	}
	byID := map[string]*svgGradient{}
	for i := range grads {
		if m := reID.FindStringSubmatch(grads[i].attrs); m != nil {
			byID[m[1]] = &grads[i]
		}
	}
	// A link can point at a gradient that links on; four rounds follow a
	// chain of four, more than any icon has.
	for range 4 {
		for i := range grads {
			g := &grads[i]
			h := reHref.FindStringSubmatch(g.attrs)
			if h == nil {
				continue
			}
			src := byID[h[1]]
			if src == nil || src == g {
				continue
			}
			if strings.TrimSpace(g.body) == "" {
				g.body = src.body
			}
			for name, re := range inherited {
				if !hasAttr(g.attrs, name) {
					if a := re.FindString(src.attrs); a != "" {
						g.attrs += " " + strings.TrimSpace(a)
					}
				}
			}
		}
	}
	var defs strings.Builder
	defs.WriteString("<defs>")
	for _, g := range grads {
		defs.WriteString("<" + g.kind + g.attrs + ">" + g.body + "</" + g.kind + ">")
	}
	defs.WriteString("</defs>")
	return head + defs.String() + rest
}

func explicitPaths(s string) string {
	return rePathData.ReplaceAllStringFunc(s, func(m string) string {
		p := rePathData.FindStringSubmatch(m)
		if e, ok := explicitPath(p[2] + p[3]); ok {
			return p[1] + `"` + e + `"`
		}
		return m
	})
}

// pathArgs is how many numbers one segment of each path command takes.
var pathArgs = map[byte]int{'M': 2, 'L': 2, 'T': 2, 'H': 1, 'V': 1, 'C': 6, 'S': 4, 'Q': 4, 'A': 7, 'Z': 0}

// explicitPath writes SVG path data with the command letter before every
// segment and one space between numbers. ok is false for data that does
// not parse; the caller then keeps the original.
func explicitPath(d string) (string, bool) {
	var out strings.Builder
	var cmd byte
	i, n := 0, len(d)
	skip := func() {
		for i < n && strings.IndexByte(" ,\t\n\r", d[i]) >= 0 {
			i++
		}
	}
	// number reads one number; an arc's two flags are one digit each and
	// need no separator ("01").
	number := func(flag bool) (string, bool) {
		skip()
		start := i
		if flag {
			if i < n && (d[i] == '0' || d[i] == '1') {
				i++
				return d[start:i], true
			}
			return "", false
		}
		if i < n && (d[i] == '+' || d[i] == '-') {
			i++
		}
		digits, dot := 0, false
		for ; i < n; i++ {
			if c := d[i]; c >= '0' && c <= '9' {
				digits++
			} else if c == '.' && !dot {
				dot = true
			} else {
				break
			}
		}
		if digits == 0 {
			return "", false
		}
		if i < n && (d[i] == 'e' || d[i] == 'E') {
			j := i + 1
			if j < n && (d[j] == '+' || d[j] == '-') {
				j++
			}
			k := j
			for k < n && d[k] >= '0' && d[k] <= '9' {
				k++
			}
			if k > j {
				i = k
			}
		}
		return d[start:i], true
	}
	for {
		skip()
		if i >= n {
			break
		}
		c := d[i]
		if _, isCmd := pathArgs[c&^0x20]; isCmd && c >= 'A' {
			cmd = c
			i++
			if c&^0x20 == 'Z' {
				out.WriteByte(c)
				continue
			}
		} else if cmd == 0 || cmd&^0x20 == 'Z' {
			return "", false
		}
		upper := cmd &^ 0x20
		out.WriteByte(cmd)
		for a := range pathArgs[upper] {
			v, ok := number(upper == 'A' && (a == 3 || a == 4))
			if !ok {
				return "", false
			}
			if a > 0 {
				out.WriteByte(' ')
			}
			out.WriteString(v)
		}
		// The pairs after a moveto's first are linetos.
		switch cmd {
		case 'M':
			cmd = 'L'
		case 'm':
			cmd = 'l'
		}
	}
	return out.String(), true
}
