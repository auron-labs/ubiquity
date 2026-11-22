//go:build linux

package session

import "golang.org/x/sys/unix"

const (
	tcGetAttr = unix.TCGETS
	tcSetAttr = unix.TCSETS
)
