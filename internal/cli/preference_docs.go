package cli

import (
	"bytes"
	"fmt"
	"io"
	"strings"

	profileschema "github.com/aaronflorey/unison-rs/pkl"
)

// PreferenceDocumentation emits native documentation fragments for manual
// builders. The schema is embedded; these commands do not evaluate profiles.
// Source's unknown prefsman formats deliberately produce no output.
func PreferenceDocumentation(w io.Writer, format string) {
	if format != "tex" && format != "short" && format != "full" {
		return
	}
	var text bytes.Buffer
	Help(&text)
	if format != "short" {
		fmt.Fprintf(&text, "\nNative profile schema and defaults\n\n%s", profileschema.Profile)
	}
	if format == "tex" {
		fmt.Fprintf(w, "\\begin{verbatim}\n%s\n\\end{verbatim}\n", text.String())
		return
	}
	fmt.Fprintln(w, ".Bd -literal")
	for line := range strings.SplitSeq(strings.TrimSuffix(text.String(), "\n"), "\n") {
		// Literal backslashes must not become roff escapes, and lines beginning
		// with a dot/apostrophe must not become requests or comments.
		fmt.Fprintln(w, `\&`+strings.ReplaceAll(line, `\`, `\e`))
	}
	fmt.Fprintln(w, ".Ed")
}
