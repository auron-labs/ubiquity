package session

import (
	"bufio"
	"fmt"
	"io"
	"strings"
	"unicode/utf8"
)

// A single reader preserves responses buffered ahead of later prompts.
type textInput struct {
	reader  *bufio.Reader
	out     io.Writer
	pending string
	err     error
}

func (in *textInput) key() (string, error) {
	if in.pending == "" {
		line, err := in.reader.ReadString('\n')
		if err != nil && (err != io.EOF || len(line) == 0) {
			message := err.Error()
			if err == io.EOF {
				message = "End of file"
			}
			in.err = fmt.Errorf("Failure reading from the standard input (%s)", message)
			return "", in.err
		}
		in.pending = strings.TrimSuffix(line, "\n")
		if in.pending == "" {
			return "", nil
		}
	}
	r, n := utf8.DecodeRuneInString(in.pending)
	in.pending = in.pending[n:]
	if r == '\r' || r == '\n' {
		return "", nil
	}
	return string(r), nil
}

func (in *textInput) ask(question, yes, no, defaultKey string) bool {
	for {
		fmt.Fprint(in.out, question)
		key, err := in.key()
		if err != nil {
			return false
		}
		fmt.Fprintln(in.out, key)
		if key == "" {
			key = defaultKey
		}
		if key != "" && strings.Contains(yes, key) {
			return true
		}
		if key != "" && strings.Contains(no, key) {
			return false
		}
		fmt.Fprintln(in.out, "Unrecognized command; try again.")
	}
}

func archiveWarning(root1, root2 string) string {
	return "Warning: No archive files were found for these roots, whose canonical names are:\n\t" + root1 + "\n\t" + root2 + `
This can happen either
because this is the first time you have synchronized these roots,
or because you have upgraded Unison to a new version with a different
archive format.

Update detection may take a while on this run if the replicas are
large.

Unison will assume that the 'last synchronized state' of both replicas
was completely empty.  This means that any files that are different
will be reported as conflicts, and any files that exist only on one
replica will be judged as new and propagated to the other replica.
If the two replicas are identical, then no changes will be reported.

If you see this message repeatedly, it may be because one of your machines
is getting its address from DHCP, which is causing its host name to change
between synchronizations.  See the documentation for the UNISONLOCALHOSTNAME
environment variable for advice on how to correct this.
`
}
