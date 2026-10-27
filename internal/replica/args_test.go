package replica

import (
	"reflect"
	"testing"
)

func TestSplitSSHArgs(t *testing.T) {
	cases := []struct {
		in   string
		want []string
	}{
		{"", nil},
		{"   ", nil},
		{"  \t ", []string{"\t"}},
		{"-o BatchMode=yes", []string{"-o", "BatchMode=yes"}},
		{"-o BatchMode=yes -o ConnectTimeout=5", []string{"-o", "BatchMode=yes", "-o", "ConnectTimeout=5"}},
		{`-o "ProxyCommand nc -x %h %p"`, []string{"-o", `"ProxyCommand`, "nc", "-x", "%h", `%p"`}},
		{`-o 'ProxyCommand nc -x %h %p'`, []string{"-o", "'ProxyCommand", "nc", "-x", "%h", "%p'"}},
		{`-o LogLevel\ ERROR`, []string{"-o", "LogLevel ERROR"}},
		{`-F/my\ config/file`, []string{"-F/my config/file"}},
		{`"-o"BatchMode=yes`, []string{`"-o"BatchMode=yes`}},
		{`a "" b`, []string{"a", `""`, "b"}},
		{`"a\"b"`, []string{`"a"b"`}},
		{`'x`, []string{`'x`}},
		{`"x`, []string{`"x`}},
		{`x\`, []string{"x"}},
		{`\`, []string{""}},
		{"a\tb\nc", []string{"a\tb\nc"}},
		{"a\\\nb", []string{"a\nb"}},
		{`-v -v -v`, []string{"-v", "-v", "-v"}},
	}
	for _, c := range cases {
		got := splitSSHArgs(c.in)
		if !reflect.DeepEqual(got, c.want) {
			t.Errorf("%q: got %q want %q", c.in, got, c.want)
		}
	}
}
