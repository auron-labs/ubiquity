package replica

import (
	"errors"
	"os"
	"strings"
	"testing"
)

func TestWireErrorsSupportFilesystemPredicates(t *testing.T) {
	for _, test := range []struct {
		code      string
		sentinel  error
		predicate func(error) bool
	}{{"ENOENT", os.ErrNotExist, os.IsNotExist}, {"EACCES", os.ErrPermission, os.IsPermission}} {
		t.Run(test.code, func(t *testing.T) {
			err := wireError(&WireResponse{Code: test.code, Err: "remote operation failed for /root/f"})
			if !test.predicate(err) || !errors.Is(err, test.sentinel) {
				t.Fatalf("filesystem error classification lost: %v", err)
			}
			if !strings.Contains(err.Error(), "/root/f") {
				t.Fatal("remote diagnostic lost")
			}
		})
	}
}
