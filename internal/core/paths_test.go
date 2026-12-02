package core

import (
	"slices"
	"strings"
	"testing"
)

// componentCompare is Path.compare spelled out: split, fold and compare one
// component at a time, then shorter paths first.
func componentCompare(a, b string, m CaseMode) int {
	as, bs := strings.Split(a, "/"), strings.Split(b, "/")
	for i := 0; i < len(as) && i < len(bs); i++ {
		if c := strings.Compare(m.Fold(as[i]), m.Fold(bs[i])); c != 0 {
			return c
		}
	}
	return len(as) - len(bs)
}

func TestComparePrecomputedKeysMatchComponentOrder(t *testing.T) {
	paths := []string{
		"", "a", "A", "a/b", "a/B", "a b", "a-b", "a.b", "a0", "a/b/c", "ab",
		"a!", "a\x01", "\x01", "a/\x01", "é", "é", "É", "É/x", "Straße",
		"STRASSE", "ß/a", "각", "각", "\xffA", "\xffa/b", "Ä/\xff",
		"\xc0", "\xe0", "\xc0/x", "z", "Z/a", "z/A", "\U00010400", "\U00010428",
	}
	for _, m := range []CaseMode{CaseSensitive, CaseInsensitive, CaseUnicodeInsensitive} {
		for _, a := range paths {
			for _, b := range paths {
				want, got := componentCompare(a, b, m), Compare(a, b, m)
				if (want < 0) != (got < 0) || (want == 0) != (got == 0) {
					t.Errorf("mode %d: Compare(%q, %q) = %d, want sign of %d", m, a, b, got, want)
				}
			}
		}
		sorted := slices.Clone(paths)
		SortPaths(sorted, m)
		for i := 1; i < len(sorted); i++ {
			if componentCompare(sorted[i-1], sorted[i], m) > 0 {
				t.Errorf("mode %d: SortPaths put %q before %q", m, sorted[i-1], sorted[i])
			}
		}
	}
}
