package replica

import "golang.org/x/sys/unix"

// macOS flushes every filesystem or none, and sync may return before the
// writes complete.
func flushFilesystem(string) error { return unix.Sync() }

// bootID identifies the running system; it changes when the host restarts.
func bootID() string {
	id, err := unix.Sysctl("kern.bootsessionuuid")
	if err != nil {
		return ""
	}
	return id
}
