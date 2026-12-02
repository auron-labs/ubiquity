package pred

import "testing"

func TestSourceGlobComponentStarts(t *testing.T) {
	for _, tc := range []struct {
		spec, name string
		want       bool
	}{
		{`Name {,.}*{.cache}`, ".cache", false},
		{`Name {,.}*{.cache}`, ".other.cache", true},
		{`Name {,.}*{.cache}`, "ordinary.cache", true},
		{`Name [.]hidden`, ".hidden", false},
		{`Name *[.]hidden`, ".hidden", false},
		{`Name *[.]hidden`, "x.hidden", true},
		{`Name [a/.]`, "/", false},
		{`Name [z-a]`, "m", true},
		{`Name {a,b}*.tmp`, "a.tmp", true},
		{`Name {a,b}*.tmp`, "ab.tmp", true},
		{`Name {a\,b\{c\}}`, "a,b{c}", true},
		{`Name {a\,b\{c\}}`, "a", false},
		{`Name {*.bak,*.orig}`, "x.orig", true},
		{`Name {*.bak,*.orig}`, "x.txt", false},
		{`Name *`, "visible", true},
		{`Name *`, "d/.hidden", false},
		{`Name [!a]`, "a", false},
		{`Name [!a]`, "b", true},
		{`Name [a-]`, "-", true},
	} {
		if got := matcher(t, tc.spec).Test(tc.name); got != tc.want {
			t.Errorf("%q on %q: %v want %v", tc.spec, tc.name, got, tc.want)
		}
	}
}
