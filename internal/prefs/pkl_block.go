package prefs

import (
	"errors"
	"strings"
)

// Skip literals and comments before locating our own top-level block. Marker
// examples inside a user-written Pkl string must never become edit locations.
func pklLiteral(s string, i int) (int, bool, error) {
	if strings.HasPrefix(s[i:], "//") {
		if n := strings.IndexByte(s[i:], '\n'); n >= 0 {
			return i + n + 1, true, nil
		}
		return len(s), true, nil
	}
	if strings.HasPrefix(s[i:], "/*") {
		depth := 1
		for j := i + 2; j < len(s); {
			switch {
			case strings.HasPrefix(s[j:], "/*"):
				depth++
				j += 2
			case strings.HasPrefix(s[j:], "*/"):
				depth--
				j += 2
				if depth == 0 {
					return j, true, nil
				}
			default:
				j++
			}
		}
		return 0, true, errors.New("unterminated Pkl comment")
	}
	if s[i] == '`' {
		if n := strings.IndexByte(s[i+1:], '`'); n >= 0 {
			return i + n + 2, true, nil
		}
		return 0, true, errors.New("unterminated Pkl identifier")
	}
	j := i
	for j < len(s) && s[j] == '#' {
		j++
	}
	if j == len(s) || s[j] != '"' {
		return i, false, nil
	}
	hashes := s[i:j]
	quotes := `"`
	if strings.HasPrefix(s[j:], `"""`) {
		quotes = `"""`
	}
	end, escape := quotes+hashes, `\`+hashes
	for j += len(quotes); j < len(s); {
		if strings.HasPrefix(s[j:], end) {
			return j + len(end), true, nil
		}
		if strings.HasPrefix(s[j:], escape) {
			j += len(escape)
			if j < len(s) && s[j] == '(' {
				depth := 1
				for j++; j < len(s) && depth > 0; {
					next, skipped, err := pklLiteral(s, j)
					if err != nil {
						return 0, true, err
					}
					if skipped {
						j = next
						continue
					}
					switch s[j] {
					case '(':
						depth++
					case ')':
						depth--
					}
					j++
				}
				if depth != 0 {
					return 0, true, errors.New("unterminated Pkl interpolation")
				}
			} else {
				j++
			}
		} else {
			j++
		}
	}
	return 0, true, errors.New("unterminated Pkl string")
}

func ignoreBlockEnd(s string) (int, bool, error) {
	const begin = "// unison-rs interactive ignores: begin"
	const end = "// unison-rs interactive ignores: end"
	depth, found, position := 0, false, -1
	for i := 0; i < len(s); {
		if depth == 0 && strings.HasPrefix(s[i:], begin) {
			line := len(s)
			if n := strings.IndexByte(s[i:], '\n'); n >= 0 {
				line = i + n
			}
			if strings.TrimSpace(s[i:line]) == begin {
				if found {
					return 0, false, errors.New("multiple interactive ignore blocks")
				}
				found = true
				i = line
				i += len(s[i:]) - len(strings.TrimLeft(s[i:], " \t\r\n"))
				if !strings.HasPrefix(s[i:], "interactiveIgnore") {
					return 0, false, errors.New("interactive ignore block declaration changed")
				}
				i += len("interactiveIgnore")
				i += len(s[i:]) - len(strings.TrimLeft(s[i:], " \t\r\n"))
				if i == len(s) || s[i] != '{' {
					return 0, false, errors.New("interactive ignore block declaration changed")
				}
				depth, i = 1, i+1
				continue
			}
		}
		next, skipped, err := pklLiteral(s, i)
		if err != nil {
			return 0, false, err
		}
		if skipped {
			i = next
			continue
		}
		switch s[i] {
		case '{', '[', '(':
			depth++
		case '}', ']', ')':
			if found && position < 0 && depth == 1 {
				if s[i] != '}' || !strings.HasPrefix(strings.TrimLeft(s[i+1:], " \t\r\n"), end) {
					return 0, false, errors.New("interactive ignore block is missing its end marker")
				}
				position = i
			}
			depth--
		}
		i++
	}
	if found && position < 0 {
		return 0, false, errors.New("interactive ignore block is missing its end marker")
	}
	return position, found, nil
}
