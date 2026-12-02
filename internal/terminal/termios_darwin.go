//go:build darwin

package terminal

import "golang.org/x/sys/unix"

const (
	tcGetAttr = unix.TIOCGETA
	tcSetAttr = unix.TIOCSETA
)
