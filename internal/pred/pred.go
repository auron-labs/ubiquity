// Package pred implements Unison PATHSPEC patterns
// (src/pred.ml compile_pattern + src/rx.ml glob translation).
//
// Pattern forms (whitespace-separated keyword + spec):
//
//	Name <glob>      matches the basename at any depth
//	Path <glob>      matches the whole root-relative path
//	BelowPath <glob> matches the path and everything beneath it
//	Regex <regexp>   raw regex against the whole path
//
// Glob syntax: * ? [...] {a,b}; * and ? do not match a leading '.' of a
// component (Unison's notdot rule); '\' escapes the next char.
// A trailing '/' has no special meaning (match strings never end in '/').
// Value-carrying prefs (merge, preferpartial, ...) use "spec -> value".
package pred

import (
	"fmt"
	"regexp"
	"strings"
	"unicode/utf8"

	"github.com/aaronflorey/unison-rs/internal/core"
)

// Pattern is one compiled PATHSPEC.
type Pattern struct {
	Raw   string
	re    *regexp.Regexp
	value string // value after " -> " when present
}

// Matcher is a set of compiled patterns.
type Matcher struct {
	patterns []Pattern
	foldCase bool
	latin1   bool
}

// globToRegexp translates a Unison glob into a regex string.
// It operates on path components separated by '/': a '*' or '?' at the
// start of a component refuses to match a leading '.' (notdot rule),
// matching rx.ml's translation.
func globToRegexp(g string) (string, error) {
	var b strings.Builder
	b.WriteString("^")
	compStart := true
	for i := 0; i < len(g); i++ {
		c := g[i]
		switch c {
		case '/':
			b.WriteByte('/')
			compStart = true
		case '*':
			if compStart {
				b.WriteString(`(?:[^/.][^/]*)?`)
			} else {
				b.WriteString(`[^/]*`)
			}
			compStart = false
		case '?':
			if compStart {
				b.WriteString(`[^/.]`)
			} else {
				b.WriteString(`[^/]`)
			}
			compStart = false
		case '[':
			// character class: copy until ']' honoring '!' and '\'
			j := i + 1
			if j < len(g) && (g[j] == '!' || g[j] == '^') {
				j++
			}
			if j < len(g) && g[j] == ']' {
				j++ // literal ']' first
			}
			for j < len(g) && g[j] != ']' {
				j++
			}
			if j >= len(g) {
				return "", fmt.Errorf("unterminated [ in pattern %q", g)
			}
			cls := g[i : j+1]
			if cls[1] == '!' {
				cls = "[^" + cls[2:]
			}
			if compStart {
				// class may still match '.'; Unison keeps the notdot
				// guard only for * and ? — classes are literal.
			}
			b.WriteString(cls)
			i = j
			compStart = false
		case '{':
			// alternation {a,b,c} — find matching '}'
			depth := 0
			j := i
			for ; j < len(g); j++ {
				if g[j] == '{' {
					depth++
				} else if g[j] == '}' {
					depth--
					if depth == 0 {
						break
					}
				}
			}
			if j >= len(g) {
				return "", fmt.Errorf("unterminated { in pattern %q", g)
			}
			inner := g[i+1 : j]
			parts := splitAlternatives(inner)
			b.WriteString("(?:")
			for k, p := range parts {
				if k > 0 {
					b.WriteByte('|')
				}
				sub, err := globToRegexp(p)
				if err != nil {
					return "", err
				}
				b.WriteString(strings.TrimSuffix(strings.TrimPrefix(sub, "^"), "$"))
			}
			b.WriteString(")")
			i = j
			compStart = false
		case '\\':
			i++
			if i < len(g) {
				_, size := utf8.DecodeRuneInString(g[i:])
				b.WriteString(regexp.QuoteMeta(g[i : i+size]))
				i += size - 1
			} else {
				b.WriteString(`\\`)
			}
			compStart = false
		default:
			_, size := utf8.DecodeRuneInString(g[i:])
			b.WriteString(regexp.QuoteMeta(g[i : i+size]))
			i += size - 1
			compStart = false
		}
	}
	b.WriteString("$")
	return b.String(), nil
}

func splitAlternatives(s string) []string {
	var parts []string
	depth := 0
	start := 0
	for i := 0; i < len(s); i++ {
		switch s[i] {
		case '{':
			depth++
		case '}':
			depth--
		case ',':
			if depth == 0 {
				parts = append(parts, s[start:i])
				start = i + 1
			}
		}
	}
	return append(parts, s[start:])
}

// compile one PATHSPEC entry: "Kind spec" optionally "-> value".
func compile(spec string, foldCase bool, latin1 bool) (Pattern, error) {
	s := strings.TrimSpace(spec)
	p := Pattern{Raw: spec}
	// Split value: " spec -> value " — only the first -> counts.
	if i := strings.Index(s, "->"); i >= 0 {
		p.value = strings.TrimSpace(s[i+2:])
		s = strings.TrimSpace(s[:i])
	}
	sp := strings.IndexByte(s, ' ')
	var kind, body string
	if sp < 0 {
		// Unison requires a keyword; treat bare words as Name for
		// friendlier UX?  No — mirror the reference: error out.
		return p, fmt.Errorf("invalid pattern %q (expected 'Name|Path|BelowPath|Regex <spec>')", spec)
	}
	kind, body = s[:sp], strings.TrimSpace(s[sp+1:])
	if foldCase && !latin1 {
		body = core.FoldCase(body, false)
	}
	body = core.ByteString(body)
	var reSrc string
	var err error
	switch kind {
	case "Name":
		g, e := globToRegexp(body)
		if e != nil {
			return p, e
		}
		// basename at any depth
		reSrc = "^((?s:.*)/)?" + strings.TrimPrefix(g, "^")
	case "Path":
		if strings.HasPrefix(body, "/") {
			return p, fmt.Errorf("Path pattern %q must not start with '/'", body)
		}
		reSrc, err = globToRegexp(body)
	case "BelowPath":
		if strings.HasPrefix(body, "/") {
			return p, fmt.Errorf("BelowPath pattern %q must not start with '/'", body)
		}
		var g string
		g, err = globToRegexp(body)
		reSrc = strings.TrimSuffix(g, "$") + `(/.*)?$`
	case "Regex":
		reSrc = body // raw regex, Unison semantics (submatch allowed)
	default:
		return p, fmt.Errorf("unknown pattern kind %q in %q", kind, spec)
	}
	if err != nil {
		return p, err
	}
	if kind == "Regex" {
		reSrc = "^(" + reSrc + ")$"
	}
	if foldCase && latin1 {
		reSrc = "(?i)" + reSrc
	}
	p.re, err = regexp.Compile(reSrc)
	return p, err
}

// NewMatcher compiles a list of PATHSPEC entries.
// foldCase applies case-folding per Unison's case handling.
func NewMatcher(specs []string, foldCase bool, latin1 ...bool) (*Matcher, error) {
	latin := len(latin1) > 0 && latin1[0]
	m := &Matcher{foldCase: foldCase, latin1: latin}
	for _, s := range specs {
		p, err := compile(s, foldCase, latin)
		if err != nil {
			return nil, err
		}
		m.patterns = append(m.patterns, p)
	}
	return m, nil
}

// Test reports whether any pattern matches path.
func (m *Matcher) Test(path string) bool {
	if m == nil {
		return false
	}
	path = m.pathString(path)
	for _, p := range m.patterns {
		if p.re.MatchString(path) {
			return true
		}
	}
	return false
}

// Assoc returns the "-> value" of the first matching pattern
// (Pred.assoc semantics) or "" if none.
func (m *Matcher) Assoc(path string) (string, bool) {
	if m == nil {
		return "", false
	}
	path = m.pathString(path)
	for _, p := range m.patterns {
		if p.re.MatchString(path) {
			return p.value, true
		}
	}
	return "", false
}

func (m *Matcher) pathString(path string) string {
	if m.foldCase && !m.latin1 {
		path = core.FoldCase(path, false)
	}
	return core.ByteString(path)
}

// Ignored combines this matcher's patterns (the `ignore` set) with a
// re-inclusion set (the `ignorenot` set): match && !not.
func Ignored(ignore, ignorenot *Matcher, path string) bool {
	return ignore.Test(path) && !ignorenot.Test(path)
}

// Values returns every associated value, including patterns that do not
// match a path in the current run, so preference validation is eager.
func (m *Matcher) Values() []string {
	if m == nil {
		return nil
	}
	values := make([]string, len(m.patterns))
	for i, p := range m.patterns {
		values[i] = p.value
	}
	return values
}
