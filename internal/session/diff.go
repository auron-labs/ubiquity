package session

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"strings"
	"syscall"

	"github.com/aaronflorey/unison-rs/internal/core"
	"github.com/aaronflorey/unison-rs/internal/prop"
	"github.com/aaronflorey/unison-rs/internal/replica"
	"github.com/aaronflorey/unison-rs/internal/scan"
	"github.com/aaronflorey/unison-rs/internal/shell"
	"github.com/aaronflorey/unison-rs/internal/terminal"
)

func (r *syncRun) showDiff(ctx context.Context, it core.ReconItem) error {
	if it.Problem != "" {
		return errors.New("Can't diff files: there was a problem during update detection")
	}
	targets := r.targets
	infos := [2]*scan.Info{r.snaps[0][livePath(it, 1)], r.snaps[1][livePath(it, 2)]}
	paths := [2]string{}
	local := -1
	for i, target := range targets {
		if infos[i] == nil || infos[i].Typ != core.File {
			return errors.New("Can't diff: path doesn't refer to a file in both replicas")
		}
		paths[i] = physicalPath(target, livePath(it, i+1), infos[i])
		if replica.IsLocal(target) {
			local = i
		} else if err := prop.Verify(target, paths[i], livePath(it, i+1), infos[i], r.Prop.Scan); err != nil {
			return err
		}
	}
	if local < 0 {
		return errors.New("diff requires a local replica")
	}
	for i, target := range targets {
		if replica.IsLocal(target) {
			continue
		}
		temp := replica.TempName(r.Root1+"\x00"+r.Root2, paths[local]+"-diff")
		destination := &replica.Local{}
		defer func() { _ = destination.RemoveAll(temp) }()
		options := *r.Prop
		options.Rsync, options.FullCopy = false, true
		if _, err := prop.CopyFile(target, destination, paths[i], temp, infos[i], &options, nil); err != nil {
			return err
		}
		paths[i] = temp
	}
	command := r.Prof.Diff
	switch {
	case strings.Contains(command, "NEWER"):
		newer, older := paths[1], paths[0]
		if infos[0].Desc.Mtime > infos[1].Desc.Mtime {
			newer, older = paths[0], paths[1]
		}
		command = strings.NewReplacer("OLDER", shell.Quote(older), "NEWER", shell.Quote(newer)).Replace(command)
	case strings.Contains(command, "CURRENT1"):
		command = strings.NewReplacer("CURRENT1", shell.Quote(paths[0]), "CURRENT2", shell.Quote(paths[1])).Replace(command)
	default:
		command += " " + shell.Quote(paths[0]) + " " + shell.Quote(paths[1])
	}
	cmd := shell.Command(ctx, "/bin/sh", "-c", command)
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	err := cmd.Run()
	if ctx.Err() != nil {
		return ctx.Err()
	}
	text, diagnostic := strings.Trim(stdout.String(), " \t\r\n"), strings.Trim(stderr.String(), " \t\r\n")
	if text != "" && diagnostic != "" {
		text += "\n\nError Output:" + diagnostic
	} else {
		text += diagnostic
	}
	if err != nil {
		exit, exited := errors.AsType[*exec.ExitError](err)
		if !exited {
			return err
		}
		if exit.ExitCode() >= 0 {
			text += fmt.Sprintf("\n\nExited with status %d", exit.ExitCode())
		} else {
			text += fmt.Sprintf("\n\nKilled by signal %d", ocamlSignal(exit.Sys().(syscall.WaitStatus).Signal()))
		}
	}
	if text == "" {
		return nil
	}
	if r.color {
		lines := strings.SplitAfter(text, "\n")
		for i, line := range lines {
			if line == "" {
				continue
			}
			color := ""
			switch line[0] {
			case '+':
				color = "32"
			case '-':
				color = "31"
			case '@':
				color = "36"
			}
			if color != "" {
				body, newline := strings.CutSuffix(line, "\n")
				lines[i] = terminal.Style(true, color, body)
				if newline {
					lines[i] += "\n"
				}
			}
		}
		text = strings.Join(lines, "")
	}
	display := fmt.Sprintf("\n%s\n\n%s\n\n", command, text)
	if pager, ok := os.LookupEnv("PAGER"); ok {
		defer r.ui.Suspend()()
		cmd := shell.Command(ctx, "/bin/sh", "-c", pager)
		cmd.Stdin, cmd.Stdout, cmd.Stderr = strings.NewReader(display), r.out, r.out
		_ = cmd.Run()
		return ctx.Err()
	}
	_, err = fmt.Fprint(r.out, display)
	return err
}

// OCaml exposes portable negative signal numbers in process-status messages.
func ocamlSignal(signal syscall.Signal) int {
	for i, value := range []syscall.Signal{
		syscall.SIGABRT, syscall.SIGALRM, syscall.SIGFPE, syscall.SIGHUP,
		syscall.SIGILL, syscall.SIGINT, syscall.SIGKILL, syscall.SIGPIPE,
		syscall.SIGQUIT, syscall.SIGSEGV, syscall.SIGTERM, syscall.SIGUSR1,
		syscall.SIGUSR2, syscall.SIGCHLD, syscall.SIGCONT, syscall.SIGSTOP,
		syscall.SIGTSTP, syscall.SIGTTIN, syscall.SIGTTOU, syscall.SIGVTALRM,
		syscall.SIGPROF, syscall.SIGBUS, ocamlSigPoll, syscall.SIGSYS,
		syscall.SIGTRAP, syscall.SIGURG, syscall.SIGXCPU, syscall.SIGXFSZ,
	} {
		if value == signal {
			return -i - 1
		}
	}
	return int(signal)
}
