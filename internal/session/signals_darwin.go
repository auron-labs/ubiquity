//go:build darwin

package session

import "syscall"

const ocamlSigPoll = syscall.SIGIO
