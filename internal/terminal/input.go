// Package terminal reads interactive answers from standard input and probes
// the terminal for colour support.
package terminal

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

	"github.com/mattn/go-isatty"
	"golang.org/x/sys/unix"
)

// Input reads keys and answers. A single reader preserves responses
// buffered ahead of later prompts, so one Input serves a whole process.
type Input struct {
	reader      *bufio.Reader
	file        *os.File // nil when not reading a file descriptor
	ctx         context.Context
	out         io.Writer
	pending     string
	err         error
	raw         bool
	restoreTerm func()
	resumeTerm  func()
}

// Stdin reads the process's standard input.
var Stdin = NewInput(os.Stdin)

func NewInput(r io.Reader) *Input {
	in := &Input{ctx: context.Background()}
	if f, ok := r.(*os.File); ok {
		in.file = f
		r = pollReader{in}
	}
	in.reader = bufio.NewReader(r)
	return in
}

// pollReader makes reads cancellable by the current run's context; a
// blocking read of a terminal cannot be interrupted otherwise.
type pollReader struct{ in *Input }

func (r pollReader) Read(b []byte) (int, error) {
	for {
		if err := r.in.ctx.Err(); err != nil {
			return 0, err
		}
		fds := []unix.PollFd{{Fd: int32(r.in.file.Fd()), Events: unix.POLLIN}}
		n, err := unix.Poll(fds, 100)
		if err == unix.EINTR {
			continue
		}
		if err != nil {
			return 0, err
		}
		if n > 0 {
			return r.in.file.Read(b)
		}
	}
}

// Open starts a series of prompts written to out, cancelled by ctx, and
// clears any earlier read failure. With cbreak, a terminal delivers keys
// without Enter or echo until restore is called.
func (in *Input) Open(ctx context.Context, out io.Writer, cbreak bool) (restore func()) {
	in.ctx, in.out, in.err = ctx, out, nil
	in.raw, in.restoreTerm, in.resumeTerm = false, nil, nil
	if !cbreak || in.file == nil {
		return func() {}
	}
	fd := int(in.file.Fd())
	old, err := unix.IoctlGetTermios(fd, tcGetAttr)
	if err != nil {
		return func() {}
	}
	state := *old
	state.Lflag &^= unix.ICANON | unix.ECHO
	state.Cc[unix.VMIN], state.Cc[unix.VTIME] = 1, 0
	if unix.IoctlSetTermios(fd, tcSetAttr, &state) != nil {
		return func() {}
	}
	in.raw = true
	var mu sync.Mutex
	active := true
	set := func(raw bool) {
		term := old
		if raw {
			term = &state
		}
		_ = unix.IoctlSetTermios(fd, tcSetAttr, term)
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
	var goStop, defaultAction signalAction
	signal.Notify(signals, syscall.SIGTSTP, syscall.SIGCONT)
	if err := sigaction(syscall.SIGTSTP, nil, &goStop); err != nil {
		signal.Stop(signals)
		in.restoreTerm()
		in.raw, in.restoreTerm, in.resumeTerm = false, nil, nil
		return func() {}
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
					if sigaction(syscall.SIGTSTP, &defaultAction, nil) == nil {
						_ = syscall.Kill(os.Getpid(), syscall.SIGTSTP)
					}
				} else {
					_ = sigaction(syscall.SIGTSTP, &goStop, nil)
					set(active)
				}
				mu.Unlock()
			}
		}
	}()
	return func() {
		close(done)
		<-stopped
		signal.Stop(signals)
		_ = sigaction(syscall.SIGTSTP, &goStop, nil)
		in.restoreTerm()
	}
}

// Err is the read failure that ended the current series of prompts.
func (in *Input) Err() error { return in.err }

// Suspend returns the terminal to its normal mode, e.g. while a pager runs.
func (in *Input) Suspend() (resume func()) {
	if in.restoreTerm == nil {
		return func() {}
	}
	in.restoreTerm()
	return in.resumeTerm
}

func (in *Input) Key() (string, error) {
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

// Ask repeats question until the key is in yes or no; Enter selects
// defaultKey. A read failure answers no.
func (in *Input) Ask(question, yes, no, defaultKey string) bool {
	for {
		fmt.Fprint(in.out, question)
		key, err := in.Key()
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

// Colors reports whether ANSI colour suits out and errw: both terminals,
// not dumb, and colour not disabled by NO_COLOR or TERM=dumb.
func Colors(out, errw io.Writer, dumb bool) bool {
	_, noColor := os.LookupEnv("NO_COLOR")
	terminal := func(w io.Writer) bool {
		f, ok := w.(*os.File)
		return ok && isatty.IsTerminal(f.Fd())
	}
	return !dumb && !noColor && os.Getenv("TERM") != "dumb" && terminal(out) && terminal(errw)
}

// Style wraps s in the ANSI SGR code when on.
func Style(on bool, code, s string) string {
	if !on {
		return s
	}
	return "\x1b[" + code + "m" + s + "\x1b[0m"
}
