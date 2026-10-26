package pred

import "testing"

func TestByteWildcardsAndCaseModes(t *testing.T) {
	for _, tc := range []struct {
		pattern, path      string
		fold, latin1, want bool
	}{
		{"Name ??", "é", false, false, true},
		{"Name ?", "é", false, false, false},
		{"Name ???", "É", true, false, true},
		{"Name ??", "É", true, false, false},
		{"Name ä", "Ä", true, false, true},
		{"Name ä", "Ä", true, true, false},
		{"Name \xe0", "\xc0", true, true, true},
		{"Name é", "e\u0301", true, false, true},
	} {
		m, err := NewMatcher([]string{tc.pattern}, tc.fold, tc.latin1)
		if err != nil {
			t.Fatal(err)
		}
		if got := m.Test(tc.path); got != tc.want {
			t.Errorf("%q on %q (fold=%v Latin1=%v): %v", tc.pattern, tc.path, tc.fold, tc.latin1, got)
		}
	}
}

func matcher(t *testing.T, specs ...string) *Matcher {
	t.Helper()
	m, err := NewMatcher(specs, false)
	if err != nil {
		t.Fatalf("compile %v: %v", specs, err)
	}
	return m
}

func TestNameMatchesBasename(t *testing.T) {
	m := matcher(t, "Name *.tmp")
	for _, p := range []string{"x.tmp", "a/b/c.tmp"} {
		if !m.Test(p) {
			t.Errorf("Name *.tmp should match %q", p)
		}
	}
	if m.Test("x.txt") || m.Test("a/x.txt") {
		t.Error("should not match non-.tmp")
	}
}

func TestPathMatchesWhole(t *testing.T) {
	m := matcher(t, "Path foo/bar")
	if !m.Test("foo/bar") {
		t.Error("Path should match exactly")
	}
	if m.Test("x/foo/bar") || m.Test("foo/bar/baz") {
		t.Error("Path must match the whole path")
	}
	// glob inside Path
	m2 := matcher(t, "Path foo/*")
	if !m2.Test("foo/x") {
		t.Error("Path foo/* should match foo/x")
	}
	if m2.Test("foo/x/y") {
		t.Error("Path foo/* must not cross components")
	}
}

func TestBelowPath(t *testing.T) {
	m := matcher(t, "BelowPath dir")
	for _, p := range []string{"dir", "dir/x", "dir/a/b/c"} {
		if !m.Test(p) {
			t.Errorf("BelowPath dir should match %q", p)
		}
	}
	if m.Test("dir2/x") || m.Test("other/dir") {
		t.Error("BelowPath over-matched")
	}
}

func TestRegex(t *testing.T) {
	m := matcher(t, "Regex .*\\.o$")
	if !m.Test("a/x.o") {
		t.Error("Regex should match")
	}
	if m.Test("a/x.c") {
		t.Error("Regex over-matched")
	}
}

func TestBraceAlternation(t *testing.T) {
	m := matcher(t, "Name {*.bak,*.orig}")
	if !m.Test("x.bak") || !m.Test("x.orig") {
		t.Error("brace alternation failed")
	}
	if m.Test("x.txt") {
		t.Error("brace alternation over-matched")
	}
}

func TestLeadingDotNotMatched(t *testing.T) {
	m := matcher(t, "Name *")
	if m.Test(".hidden") || m.Test("d/.hidden") {
		t.Error("* must not match a component starting with '.'")
	}
	if !m.Test("visible") {
		t.Error("* should match normal names")
	}
}

func TestIgnoreNot(t *testing.T) {
	ig := matcher(t, "Name *.tmp")
	ign := matcher(t, "Name keep.tmp")
	if Ignored(ig, ign, "x.tmp") == false {
		t.Error("x.tmp should be ignored")
	}
	if Ignored(ig, ign, "keep.tmp") {
		t.Error("keep.tmp should be un-ignored")
	}
}

func TestValueAssoc(t *testing.T) {
	m := matcher(t, "Name *.txt -> rootA")
	v, ok := m.Assoc("x.txt")
	if !ok || v != "rootA" {
		t.Fatalf("assoc = %q %v", v, ok)
	}
}
