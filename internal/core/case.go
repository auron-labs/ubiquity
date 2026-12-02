// SPDX-License-Identifier: GPL-3.0-or-later
// Normalization/composition adapted from Unison v2.53.8 src/unicode.ml.
// Copyright 1999-2020 Benjamin C. Pierce. See test/parity/LICENSE.upstream.
package core

import (
	"slices"
	"sort"
	"strings"
	"unicode/utf8"
)

// CaseMode is Case.mode (case.ml) without UnicodeSensitive, which only
// applies to Mac OS X hosts.
type CaseMode int

const (
	CaseSensitive CaseMode = iota
	// CaseInsensitive folds Latin-1 bytes (unicode=false).
	CaseInsensitive
	CaseUnicodeInsensitive
)

// NewCaseMode selects the mode from the ignorecase and unicode preferences.
func NewCaseMode(ignoreCase, unicode bool) CaseMode {
	switch {
	case !ignoreCase:
		return CaseSensitive
	case unicode:
		return CaseUnicodeInsensitive
	default:
		return CaseInsensitive
	}
}

// Fold returns the comparison form of a name under m, using the pinned
// Unicode tables rather than the host runtime's newer Unicode definitions.
func (m CaseMode) Fold(s string) string {
	switch m {
	case CaseInsensitive:
		b := []byte(s)
		for i, c := range b {
			if c >= 'A' && c <= 'Z' || c >= 0xc0 && c <= 0xd6 || c >= 0xd8 && c <= 0xde {
				b[i] = c + 32
			}
		}
		return string(b)
	case CaseUnicodeInsensitive:
		return unicodeFold(s)
	}
	return s
}

// Compose mirrors normalizeFilename for newly created names: Unicode mode
// composes each component; existing names retain their physical spelling.
func (m CaseMode) Compose(p string) string {
	if m != CaseUnicodeInsensitive {
		return p
	}
	parts := strings.Split(p, "/")
	for i := range parts {
		parts[i] = composeFilename(parts[i])
	}
	return strings.Join(parts, "/")
}

// BadEncoding mirrors badEncoding: Unicode mode rejects invalid UTF-8 names.
func (m CaseMode) BadEncoding(s string) bool {
	return m == CaseUnicodeInsensitive && !validUnicodeFilename(s)
}

func unicodeFold(s string) string {
	var out []byte
	for i := 0; i < len(s); {
		v, n, ok := unicodeScalar(s[i:])
		if !ok {
			return asciiLower(s)
		}
		switch n {
		case 1:
			out = append(out, unicodeNormASCII[v])
		case 4:
			out = append(out, s[i:i+n]...)
		default:
			index := int(s[i]) - 0xc0
			if n == 3 {
				index = int(s[i])<<6 + int(s[i+1]) - 0x3880
			}
			index = int(unicodeNormPrimary[index])<<6 + int(s[i+n-1]) - 0x80
			high := int(unicodeNormHigh[index])
			switch high {
			case 0:
				out = append(out, s[i:i+n]...)
			case 1:
				hangul := v - 0xac00
				if hangul < 0 || hangul >= 11172 {
					out = append(out, s[i:i+n]...)
				} else {
					out = utf8.AppendRune(out, hangul/588+0x1100)
					out = utf8.AppendRune(out, hangul%588/28+0x1161)
					if trailing := hangul % 28; trailing != 0 {
						out = utf8.AppendRune(out, trailing+0x11a7)
					}
				}
			default:
				offset := (high-2)<<8 + int(unicodeNormLow[index])
				length := int(unicodeNormReplacement[offset])
				out = append(out, unicodeNormReplacement[offset+1:offset+1+length]...)
			}
		}
		i += n
	}
	return orderUnicode(string(out))
}

func asciiLower(s string) string {
	b := []byte(s)
	for i, c := range b {
		if c >= 'A' && c <= 'Z' {
			b[i] = c + 32
		}
	}
	return string(b)
}

// unicodeScalar follows unicode.ml's decoder, preserving its invalid-string
// fallback independently of Go's replacement-rune decoding.
func unicodeScalar(s string) (rune, int, bool) {
	if len(s) == 0 {
		return 0, 0, false
	}
	c := s[0]
	if c > 0xf4 {
		return 0, 0, false
	}
	if c < 0x80 {
		return rune(c), 1, true
	}
	n, value, minimum := 2, rune(c&0x1f), rune(0x80)
	if c < 0xc2 {
		return 0, 0, false
	}
	if c >= 0xe0 {
		n, value, minimum = 3, rune(c&0x0f), 0x800
	}
	if c >= 0xf0 {
		n, value, minimum = 4, rune(c&0x07), 0x10000
	}
	if len(s) < n {
		return 0, 0, false
	}
	for i := 1; i < n; i++ {
		if s[i]&0xc0 != 0x80 {
			return 0, 0, false
		}
		value = value<<6 | rune(s[i]&0x3f)
	}
	return value, n, value >= minimum && value <= 0x10ffff
}

func combiningClass(r rune) int {
	if r > 0xffff {
		return 0
	}
	page := int(unicodeCombiningClasses[r>>8])
	if page == 0 {
		return 0
	}
	return int(unicodeCombiningClasses[page<<8+int(r&0xff)])
}

type unicodeCharacter struct {
	value rune
	text  string
	class int
}

func unicodeCharacters(s string) ([]unicodeCharacter, bool) {
	chars := []unicodeCharacter{}
	for i := 0; i < len(s); {
		r, n, ok := unicodeScalar(s[i:])
		if !ok {
			return nil, false
		}
		chars = append(chars, unicodeCharacter{r, s[i : i+n], combiningClass(r)})
		i += n
	}
	return chars, true
}

func joinUnicode(chars []unicodeCharacter) string {
	var b strings.Builder
	for _, char := range chars {
		b.WriteString(char.text)
	}
	return b.String()
}

func orderUnicode(s string) string {
	chars, ok := unicodeCharacters(s)
	if !ok {
		return s
	}
	// Canonical ordering stably sorts each run of combining marks by class.
	for i := 0; i < len(chars); {
		j := i
		for j < len(chars) && chars[j].class != 0 {
			j++
		}
		slices.SortStableFunc(chars[i:j], func(a, b unicodeCharacter) int { return a.class - b.class })
		i = j + 1
	}
	return joinUnicode(chars)
}

func unicodeCombinable(r rune) bool {
	if r < 0x300 || r >= 0x10000 {
		return false
	}
	page := int(unicodeCombinableBitmap[r>>8])
	return page == 0xff || page != 0 && unicodeCombinableBitmap[(page-1)*32+256+int(r&0xff)/8]&(1<<uint(r&7)) != 0
}

func compositionLookup(table []uint32, start, count int, value rune) uint32 {
	i := start + sort.Search(count, func(i int) bool { return table[(start+i)*2] >= uint32(value) })
	if i < start+count && table[i*2] == uint32(value) {
		return table[i*2+1]
	}
	return 0
}

func combineUnicode(base, mark rune) rune {
	if mark >= 0x1161 && mark < 0x11a7+28 {
		if mark < 0x1161+21 && base >= 0x1100 && base < 0x1100+19 {
			return 0xac00 + (base-0x1100)*588 + (mark-0x1161)*28
		}
		if mark > 0x11a7 && base >= 0xac00 && base < 0xac00+11172 && (base-0xac00)%28 == 0 {
			return base + mark - 0x11a7
		}
		return 0
	}
	position := compositionLookup(unicodeCompositionSources[:], 0, len(unicodeCompositionSources)/2, mark)
	if position == 0 {
		return 0
	}
	return rune(compositionLookup(unicodeCompositionDestinations[:], int(position&0xffff), int(position>>16), base))
}

// composeFilename matches Unicode.compose.
func composeFilename(s string) string {
	chars, ok := unicodeCharacters(s)
	if !ok {
		return s
	}
	out := make([]unicodeCharacter, 0, len(chars))
	for _, char := range chars {
		if unicodeCombinable(char.value) {
			if len(out) == 0 {
				return s
			}
			if combined := combineUnicode(out[len(out)-1].value, char.value); combined != 0 {
				out[len(out)-1] = unicodeCharacter{combined, string(combined), combiningClass(combined)}
				continue
			}
		}
		out = append(out, char)
	}
	return joinUnicode(out)
}

func validUnicodeFilename(s string) bool {
	for len(s) > 0 {
		r, n, ok := unicodeScalar(s)
		if !ok || r == 0 || r >= 0xd800 && r <= 0xdfff || r == 0xfffe || r == 0xffff {
			return false
		}
		s = s[n:]
	}
	return true
}
