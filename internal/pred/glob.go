package pred

import (
	"errors"
	"fmt"
	"regexp"
	"strings"
)

// rx.ml expands braces before parsing each whole pattern, so alternatives
// retain the following wildcard's component-start rules.
func globToRegexp(g string) (string, error) {
	for i := 0; i < len(g); i++ {
		if g[i] == '\\' {
			i++
			continue
		}
		if g[i] != '{' {
			continue
		}
		depth, start := 1, i+1
		var parts []string
		for j := start; j < len(g); j++ {
			if g[j] == '\\' {
				j++
				continue
			}
			switch g[j] {
			case '{':
				depth++
			case '}':
				depth--
			case ',':
				if depth == 1 {
					parts = append(parts, g[start:j])
					start = j + 1
				}
			}
			if depth == 0 {
				parts = append(parts, g[start:j])
				for k, part := range parts {
					re, err := globToRegexp(g[:i] + part + g[j+1:])
					if err != nil {
						return "", err
					}
					parts[k] = strings.TrimSuffix(strings.TrimPrefix(re, "^"), "$")
				}
				return "^(?:" + strings.Join(parts, "|") + ")$", nil
			}
		}
		return "", fmt.Errorf("unterminated { in pattern %q", g)
	}
	return plainGlob(g)
}

func globClass(s []rune, pos *int) ([256]bool, error) {
	accept := func(c rune) bool {
		if *pos < len(s) && s[*pos] == c {
			*pos++
			return true
		}
		return false
	}
	return parseClass(accept('!') || accept('^'), accept, func() (int, error) {
		accept('\\')
		if *pos >= len(s) {
			return 0, errors.New("unterminated character class")
		}
		c := int(s[*pos])
		*pos++
		if c > 255 {
			return 0, errors.New("non-byte character class")
		}
		return c, nil
	})
}

// parseClass reads a bracket expression after its negation marker, shared by
// globs and Regex: a leading ']' is a member, a '-' before the closing ']' is
// literal, and reversed ranges are swapped. item reads one member.
func parseClass(negate bool, accept func(rune) bool, item func() (int, error)) ([256]bool, error) {
	var set [256]bool
	for started := false; !started || !accept(']'); started = true {
		a, err := item()
		if err != nil {
			return set, err
		}
		if !accept('-') {
			set[a] = true
			continue
		}
		if accept(']') {
			set[a], set['-'] = true, true
			break
		}
		b, err := item()
		if err != nil {
			return set, err
		}
		if b < a {
			a, b = b, a
		}
		for c := a; c <= b; c++ {
			set[c] = true
		}
	}
	if negate {
		for c := range set {
			set[c] = !set[c]
		}
	}
	return set, nil
}

func classRegexp(set [256]bool) string {
	var b strings.Builder
	b.WriteByte('[')
	for i := 0; i < len(set); i++ {
		if !set[i] {
			continue
		}
		start := i
		for i+1 < len(set) && set[i+1] {
			i++
		}
		fmt.Fprintf(&b, `\x{%x}`, start)
		if i > start {
			fmt.Fprintf(&b, `-\x{%x}`, i)
		}
	}
	if b.Len() == 1 {
		return `(?:\b\B)`
	}
	b.WriteByte(']')
	return b.String()
}

func plainGlob(g string) (string, error) {
	const (
		begin = iota
		beginStar
		middle
	)
	const prefix = `(?:[^/.][^/]*)?`
	const nonemptyPrefix = `[^/.][^/]*`
	location := begin
	var b strings.Builder
	b.WriteByte('^')
	s := []rune(g)
	for i := 0; i < len(s); {
		c := s[i]
		i++
		switch c {
		case '*':
			if location == middle {
				b.WriteString(`[^/]*`)
			} else {
				location = beginStar
			}
		case '?':
			switch location {
			case begin:
				b.WriteString(`[^/.]`)
			case beginStar:
				b.WriteString(nonemptyPrefix)
			case middle:
				b.WriteString(`[^/]`)
			}
			location = middle
		case '[':
			set, err := globClass(s, &i)
			if err != nil {
				return "", err
			}
			dot := set['.']
			set['/'] = false
			if location != middle {
				set['.'] = false
			}
			piece := classRegexp(set)
			if location == beginStar {
				piece = prefix + piece
				if dot {
					piece = "(?:" + piece + "|" + nonemptyPrefix + `\.)`
				}
			}
			b.WriteString(piece)
			location = middle
		default:
			if c == '\\' {
				if i == len(s) {
					return "", fmt.Errorf("trailing escape in glob %q", g)
				}
				c = s[i]
				i++
			}
			if location == beginStar {
				if c == '.' {
					b.WriteString(nonemptyPrefix)
				} else {
					b.WriteString(prefix)
				}
			}
			b.WriteString(regexp.QuoteMeta(string(c)))
			location = middle
			if c == '/' {
				location = begin
			}
		}
	}
	if location == beginStar {
		b.WriteString(prefix)
	}
	b.WriteByte('$')
	return b.String(), nil
}
