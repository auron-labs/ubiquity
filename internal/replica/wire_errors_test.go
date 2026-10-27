package replica

import (
	"errors"
	"os"
	"strings"
	"syscall"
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

func TestCrossDeviceErrorSurvivesWire(t *testing.T) {
	err := &os.LinkError{Op: "rename", Old: "old", New: "new", Err: syscall.EXDEV}
	code := WireErrCode(err)
	if code != "EXDEV" {
		t.Fatalf("cross-device code=%q", code)
	}
	if got := wireError(&WireResponse{Err: err.Error(), Code: code}); !errors.Is(got, syscall.EXDEV) {
		t.Fatalf("errno lost: %v", got)
	}
	if errors.Is(wireError(&WireResponse{Err: "EXDEV appears in a filename"}), syscall.EXDEV) {
		t.Fatal("untyped error text triggered move fallback")
	}
}
