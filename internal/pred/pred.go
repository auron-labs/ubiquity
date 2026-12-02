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
	"sync"

	"github.com/aaronflorey/unison-rs/internal/core"
)

// Pattern is one compiled PATHSPEC.
type Pattern struct {
	Raw    string
	re     *regexp.Regexp
	value  *string // nil when no associated value was supplied
	source *regexProgram
}

// Matcher is a set of compiled patterns.
type Matcher struct {
	patterns []Pattern
	mode     core.CaseMode
	ready    sync.Once
}

// compile one PATHSPEC entry: "Kind spec" optionally "-> value".
func compile(spec string, mode core.CaseMode) (Pattern, error) {
	s := " " + spec + " "
	p := Pattern{Raw: spec}
	if i := strings.LastIndex(s, " -> "); i >= 0 {
		value := strings.Trim(s[i+4:], " \t\n\r")
		p.value = &value
		s = s[:i]
	}
	if s == "" {
		return p, fmt.Errorf("empty pattern %q", spec)
	}
	s = s[1:]
	sp := strings.IndexByte(s, ' ')
	var kind, body string
	if sp < 0 {
		// Unison requires a keyword; treat bare words as Name for
		// friendlier UX?  No — mirror the reference: error out.
		return p, fmt.Errorf("invalid pattern %q (expected 'Name|Path|BelowPath|Regex <spec>')", spec)
	}
	kind, body = s[:sp], strings.Trim(s[sp+1:], " \t\n\r")
	// Unicode mode normalizes patterns and paths; Latin-1 mode matches
	// case-insensitively instead (case.ml normalizePattern/caseInsensitiveMatch).
	if mode == core.CaseUnicodeInsensitive {
		body = mode.Fold(body)
	}
	body = byteString(body)
	var reSrc string
	var source *regexProgram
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
		reSrc = strings.TrimSuffix(g, "$") + `(?s:/.*)?$`
	case "Regex":
		source, err = parseRegex(body)
		if err == nil {
			if mode == core.CaseInsensitive {
				source.foldLatin()
			}
			if source.root.hasAnchor() {
				p.source = source
				return p, nil
			}
			reSrc = source.root.render()
		}
	default:
		return p, fmt.Errorf("unknown pattern kind %q in %q", kind, spec)
	}
	if err != nil {
		return p, err
	}
	if kind == "Regex" {
		reSrc = "^(" + reSrc + ")$"
	}
	if mode == core.CaseInsensitive {
		reSrc = "(?i)" + reSrc
	}
	p.re, err = regexp.Compile(reSrc)
	if err != nil && source != nil {
		p.source = source
		return p, nil
	}
	return p, err
}

func (p Pattern) matches(path string) bool {
	if p.source != nil {
		return p.source.match(path)
	}
	return p.re.MatchString(path)
}

func (m *Matcher) prepare() {
	m.ready.Do(func() {
		regexRuntime.Lock()
		defer regexRuntime.Unlock()
		for _, p := range m.patterns {
			if p.source != nil {
				p.source.initialize()
			}
		}
	})
}

// NewMatcher compiles a list of PATHSPEC entries matched under mode.
func NewMatcher(specs []string, mode core.CaseMode) (*Matcher, error) {
	m := &Matcher{mode: mode}
	for _, s := range specs {
		p, err := compile(s, mode)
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
	m.prepare()
	path = m.pathString(path)
	for _, p := range m.patterns {
		if p.matches(path) {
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
	m.prepare()
	path = m.pathString(path)
	for _, p := range m.patterns {
		if p.value != nil && p.matches(path) {
			return *p.value, true
		}
	}
	return "", false
}

// AssocAll returns all mapped values; cancellation preferences combine them.
func (m *Matcher) AssocAll(path string) []string {
	if m == nil {
		return nil
	}
	m.prepare()
	path = m.pathString(path)
	var values []string
	for _, p := range m.patterns {
		if p.value != nil && p.matches(path) {
			values = append(values, *p.value)
		}
	}
	return values
}

func (m *Matcher) pathString(path string) string {
	if m.mode == core.CaseUnicodeInsensitive {
		path = m.mode.Fold(path)
	}
	return byteString(path)
}

// byteString gives the byte-oriented upstream pattern engine a one-rune-per-byte
// representation when executing patterns with Go's rune-oriented regexp package.
func byteString(s string) string {
	var b strings.Builder
	for i := range len(s) {
		b.WriteRune(rune(s[i]))
	}
	return b.String()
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
	var values []string
	for _, p := range m.patterns {
		if p.value != nil {
			values = append(values, *p.value)
		}
	}
	return values
}
