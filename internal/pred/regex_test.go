package pred

import (
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/aaronflorey/unison-rs/internal/core"
)

func TestSourceRegexGrammar(t *testing.T) {
	for _, tc := range []struct{ spec, yes, no string }{
		{"Regex a.b", "a\nb", "ab"},
		// Initial-state evaluation caches ^ as empty-matching for the whole
		// process, so it also matches mid-line (Unison 2.53 ignores "ab").
		{"Regex .*^b.*", "ab", "ac"},
		{"Regex .*b$.*", "a\nb\nc", "abc"},
		{"Regex |f", "|f", "f"},
		{"Regex )f", ")f", "f"},
		{`Regex [\n]`, "n", "\n"},
		{"Regex [[.f.]]", "f", "g"},
		{"Regex [z-a]", "f", "#"},
		{"Regex [^f]", "\n", "f"},
		{"Regex f{1001}", strings.Repeat("f", 1001), "f"},
		{"Regex f{1000000000}", "", "f"},
		{"Regex (f?){1000000000}", "fff", "g"},
		{"Regex (^|a){2}", "a", "f"},
		{"Regex (f{20}){51}", strings.Repeat("f", 1020), strings.Repeat("f", 1000)},
		{"Regex f{2,4}", "fff", "fffff"},
		{"Regex f{2,}", "ffff", "f"},
		{`Regex \[`, "[", "f"},
		{"BelowPath dir", "dir/a\nb", "other/a\nb"},
		{"Path \u00a0f", "\u00a0f", "f"},
	} {
		t.Run(tc.spec, func(t *testing.T) {
			m := matcher(t, tc.spec)
			if tc.yes != "" && !m.Test(tc.yes) || m.Test(tc.no) {
				t.Fatalf("incorrect matching of %q and %q", tc.yes, tc.no)
			}
		})
	}
}

// The first evaluation of ^ in any pattern fixes it for the process.
func TestRegexBOLIsProcessWide(t *testing.T) {
	if !matcher(t, "Regex ^b").Test("b") {
		t.Fatal("fresh ^b did not match b")
	}
	midLine := matcher(t, "Regex a^b")
	later, err := NewMatcher([]string{"Regex ^b"}, core.CaseSensitive)
	if err != nil {
		t.Fatal(err)
	}
	if midLine.Test("ab") || later.Test("b") {
		t.Fatal("a mid-line ^ evaluation did not fix ^ as non-matching")
	}
}

func TestSourceRegexValidation(t *testing.T) {
	for _, spec := range []string{`Regex \d`, `Regex \bf\b`, `Regex \]`, "Regex (?:f)", "Regex (?i)f", "Regex ()", "Regex f|", "Regex [[:alpha:]]", "Regex f??", "Regex f{x}", "Regex f{,2}", "Regex f{4,2}", "Regex f{4611686018427387904}", "Regex \\", "Regex [f", " Path f", "-> root"} {
		if _, err := NewMatcher([]string{spec}, core.CaseSensitive); err == nil {
			t.Errorf("accepted invalid Source pattern %q", spec)
		}
	}
}

func TestPatternValueSeparators(t *testing.T) {
	m := matcher(t, "Path a->b", "Path a -> b -> root", "Path empty ->")
	if !m.Test("a->b") || m.Test("a") {
		t.Fatal("bare arrow was treated as a value separator")
	}
	if _, ok := m.Assoc("a->b"); ok {
		t.Fatal("plain pattern acquired an associated value")
	}
	if value, ok := m.Assoc("a -> b"); !ok || value != "root" {
		t.Fatalf("last separator lost: %q %v", value, ok)
	}
	if value, ok := m.Assoc("empty"); !ok || value != "" {
		t.Fatalf("explicit empty value lost: %q %v", value, ok)
	}
	if !slices.Equal(m.Values(), []string{"root", ""}) {
		t.Fatalf("associated values include plain patterns: %q", m.Values())
	}
	all := matcher(t, "Path f -> first", "Path f", "Path f -> second")
	if !slices.Equal(all.AssocAll("f"), []string{"first", "second"}) {
		t.Fatal("associated cancellation values were dropped")
	}
}

func TestSymbolicRegexConcurrentMatching(t *testing.T) {
	m := matcher(t, "Regex (f?){1000000000} -> selected")
	var wg sync.WaitGroup
	for range 8 {
		wg.Go(func() {
			for range 20 {
				if value, ok := m.Assoc("fff"); !ok || value != "selected" || m.Test("g") {
					t.Error("concurrent matching changed the result")
				}
			}
		})
	}
	wg.Wait()
}
