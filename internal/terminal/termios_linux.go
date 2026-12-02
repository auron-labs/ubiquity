//go:build linux

package terminal

import "golang.org/x/sys/unix"

const (
	tcGetAttr = unix.TCGETS
	tcSetAttr = unix.TCSETS
)
