package trace

import (
	"fmt"
	"io"
	"strings"
	"time"
)

// enabled matches Trace.enabled, including base/verbose module qualifiers.
// The caller holds mu.
func (l *Logger) enabled(module string) bool {
	if len(l.config.Debug) == 0 {
		return false
	}
	if module == "" {
		return true
	}
	for _, name := range l.config.Debug {
		if name == "verbose" || name == "all+" || name == module || name == module+"+" ||
			name == "all" && !strings.HasSuffix(module, "+") {
			return true
		}
	}
	return false
}

func (l *Logger) DebugEnabled(module string) bool {
	if l == nil {
		return false
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	return !l.closed && l.enabled(module)
}

func (l *Logger) debug(module, message string) {
	if l.config.DebugTimes {
		stamp := time.Now().Format("15:04:05")
		if module == "" {
			module = stamp
		} else {
			module = stamp + ": " + module
		}
	}
	if module != "" {
		_, _ = fmt.Fprintf(l.console, "[%s] ", module)
	}
	_, _ = io.WriteString(l.console, message)
}

// Debugf emits selected diagnostics to stderr, independently of log/silent.
// Diagnostic messages do not enter the action log.
func (l *Logger) Debugf(module, format string, args ...any) {
	if l == nil {
		return
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.closed || l.console == nil || !l.enabled(module) {
		return
	}
	l.debug(module, fmt.Sprintf(format, args...))
}

// Timer measures an actual phase. Like Trace.message, timing messages are
// suppressed by terse/silent and are never written to the action log.
func (l *Logger) Timer(description string) func() {
	if l == nil {
		return func() {}
	}
	l.mu.Lock()
	show := !l.closed && l.console != nil && l.config.Timers && !l.config.Terse && !l.config.Silent
	if show {
		l.message(description + "...\n")
	}
	l.mu.Unlock()
	if !show {
		return func() {}
	}
	start := time.Now()
	return func() {
		l.mu.Lock()
		defer l.mu.Unlock()
		if !l.closed && l.config.Timers && !l.config.Terse && !l.config.Silent {
			l.message(fmt.Sprintf("%s (%.2f seconds)\n", description, time.Since(start).Seconds()))
		}
	}
}

func (l *Logger) message(message string) {
	if l.enabled("") {
		l.debug("", message)
	} else {
		_, _ = io.WriteString(l.console, message)
	}
}
