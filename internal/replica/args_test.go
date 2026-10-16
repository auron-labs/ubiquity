package replica

import (
	"reflect"
	"testing"
)

func TestSplitShellWords(t *testing.T) {
	cases := []struct {
		in   string
		want []string
	}{
		{"", nil},
		{"  \t ", nil},
		{"-o BatchMode=yes", []string{"-o", "BatchMode=yes"}},
		{"-o BatchMode=yes -o ConnectTimeout=5", []string{"-o", "BatchMode=yes", "-o", "ConnectTimeout=5"}},
		{`-o "ProxyCommand nc -x %h %p"`, []string{"-o", "ProxyCommand nc -x %h %p"}},
		{`-o 'ProxyCommand nc -x %h %p'`, []string{"-o", "ProxyCommand nc -x %h %p"}},
		{`-F/my\ config/file`, []string{"-F/my config/file"}},
		{`"-o"BatchMode=yes`, []string{"-oBatchMode=yes"}}, // adjacent quoting concatenates
		{`a "" b`, []string{"a", "", "b"}},                // empty quoted word kept
		{`"a\"b"`, []string{`a"b`}},
		{`-v -v -v`, []string{"-v", "-v", "-v"}},
	}
	for _, c := range cases {
		got, err := splitShellWords(c.in)
		if err != nil {
			t.Fatalf("%q: %v", c.in, err)
		}
		if !reflect.DeepEqual(got, c.want) {
			t.Errorf("%q: got %q want %q", c.in, got, c.want)
		}
	}
	for _, bad := range []string{`'x`, `"x`, `x\`} {
		if _, err := splitShellWords(bad); err == nil {
			t.Errorf("%q: expected error", bad)
		}
	}
}
