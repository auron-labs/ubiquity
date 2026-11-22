//go:build linux

package session

import "syscall"

const ocamlSigPoll = syscall.SIGPOLL
