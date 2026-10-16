// Package server implements the remote execution endpoint: the same
// binary spawned over SSH (`unison -server`). Remote execution is a
// later slice; for now it fails clearly.
package server

import (
	"fmt"
	"io"
)

// Run serves one remote session on the given streams (stdio).
func Run(r io.Reader, w io.Writer) int {
	fmt.Fprintln(w, "unison-rs server: remote execution not yet implemented")
	return 3
}
