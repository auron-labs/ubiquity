// Package trace implements the client action log (upstream ubase/trace.ml).
package trace

import (
	"context"
	"fmt"
	"io"
	"os"
	"os/signal"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/aaronflorey/unison-rs/internal/version"
)

const Version = "Unison " + version.Full + " (Go)"

type Config struct {
	Enabled       bool
	Filename      string
	Silent, Terse bool
	Debug         []string
	DebugTimes    bool
	Timers        bool
}

// Logger belongs to the client process, including all repeat-mode runs.
// Close releases its signal subscription and current file.
type Logger struct {
	mu              sync.Mutex
	stateDir        string
	console         io.Writer
	config          Config
	file            *os.File
	filename        string
	started, closed bool
	signals         chan os.Signal
	stop            chan struct{}
	done            chan struct{}
	closeOnce       sync.Once
}

func New(stateDir string, console io.Writer) *Logger {
	l := &Logger{
		stateDir: stateDir, console: console,
		config:  Config{Enabled: true, Filename: "unison.log"},
		signals: make(chan os.Signal, 1), stop: make(chan struct{}), done: make(chan struct{}),
	}
	signal.Notify(l.signals, syscall.SIGUSR1)
	go func() {
		defer close(l.done)
		for {
			select {
			case <-l.signals:
				l.mu.Lock()
				l.closeFile()
				l.mu.Unlock()
			case <-l.stop:
				return
			}
		}
	}()
	return l
}

func (l *Logger) Configure(c Config) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.config = c
}

func (l *Logger) Started() bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.started
}

func (l *Logger) closeFile() {
	if l.file != nil {
		_ = l.file.Close()
		l.file = nil
	}
}

func (l *Logger) Close() {
	l.closeOnce.Do(func() {
		signal.Stop(l.signals)
		close(l.stop)
		<-l.done
		l.mu.Lock()
		defer l.mu.Unlock()
		l.closed = true
		l.closeFile()
	})
}

type key struct{}

func WithLogger(ctx context.Context, l *Logger) context.Context {
	return context.WithValue(ctx, key{}, l)
}

func FromContext(ctx context.Context) *Logger {
	if ctx == nil {
		return nil
	}
	l, _ := ctx.Value(key{}).(*Logger)
	return l
}

var colors = regexp.MustCompile("\x1b\\[[0-9;:]*m")

type logMode uint8

const (
	logNormal logMode = iota
	logOnly
	logFile
	logVerbose
)

// write emits console messages independently of the log preference. Opening
// failures are fatal; write failures are ignored, as in upstream Trace.writeLog.
func (l *Logger) write(message string, mode logMode, stripColor bool) error {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.closed {
		return os.ErrClosed
	}
	console := !l.config.Silent && (mode == logNormal || mode == logVerbose && !l.config.Terse)
	// Source logging-only and terse/silent suppression still allow console
	// messages when any debugging was requested.
	console = console || mode != logFile && len(l.config.Debug) > 0
	if console && l.console != nil {
		_, _ = io.WriteString(l.console, message)
	}
	if !l.config.Enabled {
		return nil
	}
	// Upstream compares the raw preference against the resolved filename.
	// Relative filenames therefore reopen on every message; absolute filenames
	// retain their descriptor until the preference changes or SIGUSR1 arrives.
	if l.file != nil && l.config.Filename != l.filename {
		l.closeFile()
	}
	if l.file == nil {
		name := l.config.Filename
		if !filepath.IsAbs(name) && l.stateDir != "" {
			// Filename.concat preserves a leading "./". Cleaning it would
			// change the raw-versus-resolved comparison on the next write.
			name = strings.TrimSuffix(l.stateDir, string(os.PathSeparator)) + string(os.PathSeparator) + name
		}
		if err := os.MkdirAll(l.stateDir, 0o700); err != nil {
			return fmt.Errorf("getLogch: %w", err)
		}
		file, err := os.OpenFile(name, os.O_WRONLY|os.O_CREATE|os.O_APPEND, 0o600)
		if err != nil {
			return fmt.Errorf("getLogch: %w", err)
		}
		l.file, l.filename = file, name
	}
	if stripColor {
		message = colors.ReplaceAllString(message, "")
	}
	_, _ = io.WriteString(l.file, message)
	return nil
}

func (l *Logger) Only(message string) error { return l.write(message, logOnly, false) }

// File records a message already rendered by the UI, without echoing it again.
func (l *Logger) File(message string) error    { return l.write(message, logFile, false) }
func (l *Logger) Log(message string) error     { return l.write(message, logNormal, false) }
func (l *Logger) Color(message string) error   { return l.write(message, logNormal, true) }
func (l *Logger) Verbose(message string) error { return l.write(message, logVerbose, false) }

// Start is called after profile evaluation and before root validation. Repeat
// mode reuses this header and logs each subsequent propagation separately.
func (l *Logger) Start(roots []string) error {
	l.mu.Lock()
	if l.started {
		l.mu.Unlock()
		return nil
	}
	l.started = true
	l.mu.Unlock()
	now := time.Now()
	stamp := fmt.Sprintf("%s at %2d:%s", now.Format("2006-01-02"), now.Hour(), now.Format("04:05"))
	if err := l.Only("\n" + Version + " log started at " + stamp + "\n\n"); err != nil {
		return err
	}
	if len(roots) == 0 {
		return nil
	}
	if err := l.Only("Roots:\n"); err != nil {
		return err
	}
	for _, root := range roots {
		if err := l.Only("  " + root + "\n"); err != nil {
			return err
		}
	}
	return l.Only("\n")
}
