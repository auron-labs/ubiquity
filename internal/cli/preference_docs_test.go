package cli

import (
	"bytes"
	"strings"
	"testing"
)

func TestPreferenceDocumentationFormats(t *testing.T) {
	for _, format := range []string{"tex", "short", "full", "unknown", ""} {
		t.Run(format, func(t *testing.T) {
			var out bytes.Buffer
			PreferenceDocumentation(&out, format)
			if format == "unknown" || format == "" {
				if out.Len() != 0 {
					t.Fatal("unknown prefsman format produced output")
				}
				return
			}
			if !strings.Contains(out.String(), "-ignore") || !strings.Contains(out.String(), "-sshargs") {
				t.Fatal("preference documentation omits public options")
			}
			if strings.Contains(out.String(), "roots: Listing") != (format != "short") {
				t.Fatal("short/full schema selection is incorrect")
			}
			if format == "tex" {
				if !strings.HasPrefix(out.String(), "\\begin{verbatim}\n") || !strings.HasSuffix(out.String(), "\\end{verbatim}\n") {
					t.Fatal("TeX fragment is not a complete verbatim environment")
				}
			} else if !strings.HasPrefix(out.String(), ".Bd -literal\n") || !strings.HasSuffix(out.String(), ".Ed\n") {
				t.Fatal("man fragment does not delimit its literal text")
			}
		})
	}
}
