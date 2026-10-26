package session

import (
	"bufio"
	"context"
	"fmt"
	"io"
	"os"
	"os/signal"
	"strings"
	"sync"
	"syscall"
	"unicode/utf8"
	"unsafe"

	"golang.org/x/sys/unix"
)

// A single reader preserves responses buffered ahead of later prompts.
type textInput struct {
	reader      *bufio.Reader
	out         io.Writer
	pending     string
	err         error
	raw         bool
	restoreTerm func()
	resumeTerm  func()
}

type terminalInput struct {
	ctx  context.Context
	file *os.File
}

// Keep the kernel action opaque: only the all-zero SIG_DFL action is built
// here. Go's signal.Reset leaves its ignoring handler installed for SIGTSTP.
type terminalSignalAction [16]uint64

func terminalSigaction(sig syscall.Signal, action, previous *terminalSignalAction) error {
	_, _, err := unix.RawSyscall6(unix.SYS_RT_SIGACTION, uintptr(sig), uintptr(unsafe.Pointer(action)), uintptr(unsafe.Pointer(previous)), 8, 0, 0)
	if err != 0 {
		return err
	}
	return nil
}

func (in terminalInput) Read(b []byte) (int, error) {
	for {
		if err := in.ctx.Err(); err != nil {
			return 0, err
		}
		fds := []unix.PollFd{{Fd: int32(in.file.Fd()), Events: unix.POLLIN}}
		n, err := unix.Poll(fds, 100)
		if err == unix.EINTR {
			continue
		}
		if err != nil {
			return 0, err
		}
		if n > 0 {
			return in.file.Read(b)
		}
	}
}

func newTextInput(ctx context.Context, out io.Writer, raw bool) (*textInput, func()) {
	in := &textInput{reader: bufio.NewReader(terminalInput{ctx, os.Stdin}), out: out}
	restore := func() {}
	if raw {
		if old, err := unix.IoctlGetTermios(int(os.Stdin.Fd()), unix.TCGETS); err == nil {
			state := *old
			state.Lflag &^= unix.ICANON | unix.ECHO
			state.Cc[unix.VMIN], state.Cc[unix.VTIME] = 1, 0
			if unix.IoctlSetTermios(int(os.Stdin.Fd()), unix.TCSETS, &state) == nil {
				in.raw = true
				var mu sync.Mutex
				active := true
				set := func(raw bool) {
					term := old
					if raw {
						term = &state
					}
					_ = unix.IoctlSetTermios(int(os.Stdin.Fd()), unix.TCSETS, term)
				}
				in.restoreTerm = func() {
					mu.Lock()
					defer mu.Unlock()
					active = false
					set(false)
				}
				in.resumeTerm = func() {
					mu.Lock()
					defer mu.Unlock()
					active = true
					set(true)
				}
				signals := make(chan os.Signal, 2)
				done, stopped := make(chan struct{}), make(chan struct{})
				var goStop, defaultAction terminalSignalAction
				signal.Notify(signals, syscall.SIGTSTP, syscall.SIGCONT)
				if err := terminalSigaction(syscall.SIGTSTP, nil, &goStop); err != nil {
					signal.Stop(signals)
					in.restoreTerm()
					in.raw, in.restoreTerm, in.resumeTerm = false, nil, nil
					return in, func() {}
				}
				go func() {
					defer close(stopped)
					for {
						select {
						case <-done:
							return
						case sig := <-signals:
							mu.Lock()
							if sig == syscall.SIGTSTP {
								set(false)
								if terminalSigaction(syscall.SIGTSTP, &defaultAction, nil) == nil {
									_ = syscall.Kill(os.Getpid(), syscall.SIGTSTP)
								}
							} else {
								_ = terminalSigaction(syscall.SIGTSTP, &goStop, nil)
								set(active)
							}
							mu.Unlock()
						}
					}
				}()
				restore = func() {
					close(done)
					<-stopped
					signal.Stop(signals)
					_ = terminalSigaction(syscall.SIGTSTP, &goStop, nil)
					in.restoreTerm()
				}
			}
		}
	}
	return in, restore
}

func (in *textInput) key() (string, error) {
	if in.pending == "" {
		var line string
		var err error
		if in.raw {
			var b [9]byte
			n, readErr := in.reader.Read(b[:])
			line, err = string(b[:n]), readErr
		} else {
			line, err = in.reader.ReadString('\n')
		}
		if err != nil && (err != io.EOF || len(line) == 0) {
			message := err.Error()
			if err == io.EOF {
				message = "End of file"
			}
			in.err = fmt.Errorf("Failure reading from the standard input (%s)", message)
			if in.out != nil {
				fmt.Fprintln(in.out)
			}
			return "", in.err
		}
		in.pending = line
		if !in.raw {
			in.pending = strings.TrimSuffix(line, "\n")
		}
		if in.pending == "" {
			return "", nil
		}
	}
	r, n := utf8.DecodeRuneInString(in.pending)
	in.pending = in.pending[n:]
	if r == '\x1b' {
		n := strings.IndexByte(in.pending, '\x1b')
		if n < 0 {
			n = len(in.pending)
		}
		key := "\x1b" + in.pending[:n]
		in.pending = in.pending[n:]
		return key, nil
	}
	if r == '\r' || r == '\n' {
		return "", nil
	}
	return string(r), nil
}

func (in *textInput) ask(question, yes, no, defaultKey string) bool {
	for {
		fmt.Fprint(in.out, question)
		key, err := in.key()
		if err != nil {
			return false
		}
		fmt.Fprintln(in.out, key)
		if key == "" {
			key = defaultKey
		}
		if key != "" && strings.Contains(yes, key) {
			return true
		}
		if key != "" && strings.Contains(no, key) {
			return false
		}
		fmt.Fprintln(in.out, "Unrecognized command; try again.")
	}
}

func archiveWarning(root1, root2 string) string {
	return "Warning: No archive files were found for these roots, whose canonical names are:\n\t" + root1 + "\n\t" + root2 + `
This can happen either
because this is the first time you have synchronized these roots,
or because you have upgraded Unison to a new version with a different
archive format.

Update detection may take a while on this run if the replicas are
large.

Unison will assume that the 'last synchronized state' of both replicas
was completely empty.  This means that any files that are different
will be reported as conflicts, and any files that exist only on one
replica will be judged as new and propagated to the other replica.
If the two replicas are identical, then no changes will be reported.

If you see this message repeatedly, it may be because one of your machines
is getting its address from DHCP, which is causing its host name to change
between synchronizations.  See the documentation for the UNISONLOCALHOSTNAME
environment variable for advice on how to correct this.
`
}
