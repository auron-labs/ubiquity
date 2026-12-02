package cli

import (
	"bytes"
	"strings"
	"testing"
)

func TestPreferenceDocumentationFormats(t *testing.T) {
	for _, tc := range []struct {
		name   string
		args   []string
		format string // "" means no output
	}{
		{"tex", []string{"-prefsdocs"}, "tex"},
		{"short", []string{"-prefsman", "short"}, "short"},
		{"full", []string{"-prefsman", "full"}, "full"},
		{"tex-is-not-a-man-format", []string{"-prefsman", "tex"}, ""},
		{"unknown", []string{"-prefsman", "unknown"}, ""},
		{"empty", []string{"-prefsman", ""}, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			parsed, err := Parse(tc.args)
			if err != nil {
				t.Fatal(err)
			}
			var stdout, stderr bytes.Buffer
			if !parsed.PrintEarly(&stdout, &stderr) {
				t.Fatal("documentation option did not run")
			}
			out := stdout.String() + stderr.String()
			if tc.format == "" {
				if out != "" {
					t.Fatal("unknown prefsman format produced output")
				}
				return
			}
			if !strings.Contains(out, "-ignore") || !strings.Contains(out, "-sshargs") {
				t.Fatal("preference documentation omits public options")
			}
			if strings.Contains(out, "roots: Listing") != (tc.format != "short") {
				t.Fatal("short/full schema selection is incorrect")
			}
			if tc.format == "tex" {
				if stdout.Len() != 0 || !strings.HasPrefix(out, "\\begin{verbatim}\n") || !strings.HasSuffix(out, "\\end{verbatim}\n") {
					t.Fatal("TeX fragment is not a complete verbatim environment on stderr")
				}
			} else if !strings.HasPrefix(out, ".Bd -literal\n") || !strings.HasSuffix(out, ".Ed\n") {
				t.Fatal("man fragment does not delimit its literal text")
			}
		})
	}
}
