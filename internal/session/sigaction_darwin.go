//go:build darwin

package session

import (
	"syscall"
	"unsafe"

	"golang.org/x/sys/unix"
)

// Keep the kernel action opaque: only the all-zero SIG_DFL action is built
// here. Go's signal.Reset leaves its ignoring handler installed for SIGTSTP.
type terminalSignalAction struct {
	handler uintptr
	mask    uint32
	flags   int32
}

func terminalSigaction(sig syscall.Signal, action, previous *terminalSignalAction) error {
	_, _, err := unix.RawSyscall(unix.SYS_SIGACTION, uintptr(sig), uintptr(unsafe.Pointer(action)), uintptr(unsafe.Pointer(previous))) //nolint:staticcheck // SA1019: no libSystem sigaction wrapper exists without cgo.
	if err != 0 {
		return err
	}
	return nil
}
