//go:build linux

package terminal

import (
	"syscall"
	"unsafe"

	"golang.org/x/sys/unix"
)

// Keep the kernel action opaque: only the all-zero SIG_DFL action is built
// here. Go's signal.Reset leaves its ignoring handler installed for SIGTSTP.
type signalAction [16]uint64

func sigaction(sig syscall.Signal, action, previous *signalAction) error {
	_, _, err := unix.RawSyscall6(unix.SYS_RT_SIGACTION, uintptr(sig), uintptr(unsafe.Pointer(action)), uintptr(unsafe.Pointer(previous)), 8, 0, 0)
	if err != 0 {
		return err
	}
	return nil
}
