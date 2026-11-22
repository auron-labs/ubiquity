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
	"time"

	"github.com/aaronflorey/unison-rs/internal/core"
	"github.com/aaronflorey/unison-rs/internal/prop"
	"github.com/aaronflorey/unison-rs/internal/replica"
	"github.com/aaronflorey/unison-rs/internal/scan"
)

func (in *textInput) showDiff(ctx context.Context, s *Settings, t1, t2 replica.Target, it core.ReconItem, snap1, snap2 map[string]*scan.Info) error {
	if it.Problem != "" {
		return errors.New("Can't diff files: there was a problem during update detection")
	}
	targets := [2]replica.Target{t1, t2}
	infos := [2]*scan.Info{snap1[it.LivePath(1)], snap2[it.LivePath(2)]}
	paths := [2]string{}
	local := -1
	for i, target := range targets {
		if infos[i] == nil || infos[i].Typ != core.File {
			return errors.New("Can't diff: path doesn't refer to a file in both replicas")
		}
		paths[i] = target.Abs(it.LivePath(i + 1))
		if infos[i].ResolvedPath != "" {
			paths[i] = infos[i].ResolvedPath
		}
		if replica.IsLocal(target) {
			local = i
		} else if err := prop.Verify(target, paths[i], it.LivePath(i+1), infos[i], s.Prop.Scan); err != nil {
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
		temp := replica.TempName(s.Root1+"\x00"+s.Root2, paths[local]+"-diff")
		destination := &replica.Local{}
		defer func() { _ = destination.RemoveAll(temp) }()
		options := *s.Prop
		options.Rsync, options.FullCopy = false, true
		if _, err := prop.CopyFile(target, destination, paths[i], temp, infos[i], &options, nil); err != nil {
			return err
		}
		paths[i] = temp
	}
	command := s.Prof.Diff
	switch {
	case strings.Contains(command, "NEWER"):
		newer, older := paths[1], paths[0]
		if infos[0].Desc.Mtime > infos[1].Desc.Mtime {
			newer, older = paths[0], paths[1]
		}
		command = strings.NewReplacer("OLDER", mergeQuote(older), "NEWER", mergeQuote(newer)).Replace(command)
	case strings.Contains(command, "CURRENT1"):
		command = strings.NewReplacer("CURRENT1", mergeQuote(paths[0]), "CURRENT2", mergeQuote(paths[1])).Replace(command)
	default:
		command += " " + mergeQuote(paths[0]) + " " + mergeQuote(paths[1])
	}
	cmd := exec.CommandContext(ctx, "/bin/sh", "-c", command)
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	cmd.Cancel = func() error { return syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL) }
	cmd.WaitDelay = time.Second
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
		exit := &exec.ExitError{}
		exited := errors.As(err, &exit)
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
	if s.color {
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
				lines[i] = "\x1b[" + color + "m" + strings.TrimSuffix(line, "\n") + "\x1b[0m"
				if strings.HasSuffix(line, "\n") {
					lines[i] += "\n"
				}
			}
		}
		text = strings.Join(lines, "")
	}
	display := fmt.Sprintf("\n%s\n\n%s\n\n", command, text)
	if pager, ok := os.LookupEnv("PAGER"); ok {
		if in.restoreTerm != nil {
			in.restoreTerm()
			defer in.resumeTerm()
		}
		cmd := exec.CommandContext(ctx, "/bin/sh", "-c", pager)
		cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
		cmd.Cancel = func() error { return syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL) }
		cmd.Stdin, cmd.Stdout, cmd.Stderr = strings.NewReader(display), in.out, in.out
		cmd.WaitDelay = time.Second
		_ = cmd.Run()
		return ctx.Err()
	}
	_, err = fmt.Fprint(in.out, display)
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
