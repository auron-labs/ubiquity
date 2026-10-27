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
