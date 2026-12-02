// Package shell holds the shell-facing conventions Unison shares between
// profiles, ssh, and external commands (diff, merge, rsync).
package shell

import (
	"context"
	"os/exec"
	"strings"
	"syscall"
	"time"
)

// Quote single-quotes s for /bin/sh.
func Quote(s string) string {
	return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'"
}

// SplitWords matches Util.splitIntoWords s ' ': only spaces separate words,
// backslash escapes any following byte, and quotes are literal. A final
// backslash is discarded, including when it forms an empty word.
func SplitWords(s string) []string {
	var out []string
	var cur strings.Builder
	open := false
	for i := 0; i < len(s); i++ {
		switch s[i] {
		case ' ':
			if open {
				out = append(out, cur.String())
				cur.Reset()
				open = false
			}
		case '\\':
			open = true
			i++
			if i < len(s) {
				cur.WriteByte(s[i])
			}
		default:
			cur.WriteByte(s[i])
			open = true
		}
	}
	if open {
		out = append(out, cur.String())
	}
	return out
}

// Command runs name in its own process group so cancelling ctx kills the
// whole pipeline the command may have started, not just the shell.
func Command(ctx context.Context, name string, args ...string) *exec.Cmd {
	cmd := exec.CommandContext(ctx, name, args...)
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	cmd.Cancel = func() error { return syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL) }
	cmd.WaitDelay = time.Second
	return cmd
}
