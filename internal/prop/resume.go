package prop

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"github.com/aaronflorey/unison-rs/internal/core"
	"github.com/aaronflorey/unison-rs/internal/replica"
	"github.com/aaronflorey/unison-rs/internal/scan"
	"github.com/aaronflorey/unison-rs/internal/trace"
)

func copySpec(target replica.Target, abs string) (string, error) {
	if !strings.HasPrefix(target.Canon(), "ssh://") {
		return abs, nil
	}
	root, err := replica.ParseRoot(target.Canon())
	if err != nil {
		return "", err
	}
	host := root.Host
	if strings.Contains(host, ":") {
		host = "[" + host + "]"
	}
	if root.User != "" {
		host = root.User + "@" + host
	}
	// copy.ml formatConnectionInfo deliberately omits the SSH port.
	return host + ":" + abs, nil
}

func copyResumable(src, dst replica.Target, srcAbs, dstAbs string, source, expected *scan.Info, o *Options) (string, error) {
	tmp := replica.PartialName(dst.Canon(), dstAbs)
	partial, err := dst.Lstat(tmp)
	if err != nil && !os.IsNotExist(err) {
		return tmp, err
	}
	if os.IsNotExist(err) {
		partial = nil
	}
	if partial != nil && partial.Typ != core.File {
		if err := dst.RemoveAll(tmp); err != nil {
			return tmp, err
		}
		partial = nil
	}
	if partial != nil && partial.Desc.Size == source.Desc.Size {
		fp, err := dst.Fingerprint(tmp)
		if err != nil {
			return tmp, err
		}
		wanted := source.Fp
		if source.Pseudo {
			wanted, err = src.Fingerprint(srcAbs)
			if err != nil {
				return tmp, err
			}
		}
		if fp == wanted {
			return tmp, nil
		}
	}
	external := o.CopyProg != "" && o.CopyThreshold >= 0 && source.Desc.Size > 0 &&
		source.Desc.Size/1000 >= o.CopyThreshold &&
		(o.FullCopy || expected == nil || expected.Typ != core.File)
	if external {
		program := o.CopyProg
		if partial != nil && partial.Desc.Size > 0 {
			program = o.CopyProgRest
		} else {
			if partial != nil {
				if err := dst.RemoveTmp(tmp); err != nil {
					return tmp, err
				}
			}
			if _, err := dst.WritePartial(dstAbs, 0, strings.NewReader("")); err != nil {
				return tmp, err
			}
		}
		args := strings.Fields(program) // upstream splits only unquoted whitespace
		if len(args) == 0 {
			return tmp, errors.New("empty external copy program")
		}
		from, err := copySpec(src, srcAbs)
		if err != nil {
			return tmp, err
		}
		to, err := copySpec(dst, tmp)
		if err != nil {
			return tmp, err
		}
		ctx := o.Context
		if ctx == nil {
			ctx = context.Background()
		}
		cmd := exec.CommandContext(ctx, args[0], append(args[1:], from, to)...)
		cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
		cmd.Cancel = func() error { return syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL) }
		cmd.WaitDelay = time.Second
		output, runErr := cmd.CombinedOutput()
		if o.Output != nil && len(output) > 0 {
			fmt.Fprintln(o.Output, string(output))
		}
		if err := ctx.Err(); err != nil {
			return tmp, err
		}
		// Upstream judges the resulting bytes, even if the program exits nonzero.
		got, err := dst.Lstat(tmp)
		if err != nil {
			return tmp, err
		}
		if got.Typ != core.File || got.Desc.Size != source.Desc.Size {
			return tmp, fmt.Errorf("external copy program left an incomplete file: %w", runErr)
		}
		return tmp, nil
	}
	var offset int64
	if partial != nil && partial.Desc.Size >= 1024*1024 && partial.Desc.Size < source.Desc.Size {
		from, sourceErr := src.FingerprintPrefix(srcAbs, partial.Desc.Size)
		to, targetErr := dst.FingerprintPrefix(tmp, partial.Desc.Size)
		if sourceErr == nil && targetErr == nil && from == to {
			offset = partial.Desc.Size
		}
	}
	if offset == 0 && partial != nil {
		if err := dst.RemoveTmp(tmp); err != nil {
			return tmp, err
		}
	}
	if offset > 0 {
		if logger := trace.FromContext(o.Context); logger != nil {
			logger.Debugf("copy", "Keeping %d bytes previously transferred for file %s\n", offset, filepath.Base(srcAbs))
		} else if o.DebugCopy && o.Output != nil {
			fmt.Fprintf(o.Output, "Keeping %d bytes previously transferred for file %s\n", offset, filepath.Base(srcAbs))
		}
	}
	var reader io.ReadCloser
	if offset == 0 {
		reader, err = src.ReadFile(srcAbs)
	} else {
		reader, err = src.ReadFileAt(srcAbs, offset)
	}
	if err != nil {
		return tmp, err
	}
	_, err = dst.WritePartial(dstAbs, offset, reader)
	closeErr := reader.Close()
	if err == nil {
		err = closeErr
	}
	return tmp, err
}
