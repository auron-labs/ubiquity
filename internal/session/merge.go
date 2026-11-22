package session

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"github.com/aaronflorey/unison-rs/internal/core"
	"github.com/aaronflorey/unison-rs/internal/pred"
	"github.com/aaronflorey/unison-rs/internal/prop"
	"github.com/aaronflorey/unison-rs/internal/replica"
	"github.com/aaronflorey/unison-rs/internal/scan"
	"github.com/aaronflorey/unison-rs/internal/state"
	"github.com/aaronflorey/unison-rs/internal/trace"
)

func mergeQuote(s string) string { return "'" + strings.ReplaceAll(s, "'", "'\"'\"'") + "'" }

// files.ml formatMergeCmd replaces longer tokens before their prefixes.
func mergeCommand(template, path string, inputs, outputs [2]string, archive, newArchive string, batch bool) (string, error) {
	template = strings.ReplaceAll(template, "CURRENT1", mergeQuote(inputs[0]))
	template = strings.ReplaceAll(template, "CURRENT2", mergeQuote(inputs[1]))
	optional := ""
	if archive != "" {
		optional = mergeQuote(archive)
	}
	template = strings.ReplaceAll(template, "CURRENTARCHOPT", optional)
	if strings.Contains(template, "CURRENTARCH") && archive == "" {
		return "", errors.New("no archive found, but the merge command expects CURRENTARCH; enable backupcurrent or use CURRENTARCHOPT")
	}
	template = strings.ReplaceAll(template, "CURRENTARCH", optional)
	for _, token := range []struct{ name, value string }{
		{"NEW1", outputs[0]}, {"NEW2", outputs[1]}, {"NEWARCH", newArchive}, {"NEW", outputs[0]},
	} {
		template = strings.ReplaceAll(template, token.name, mergeQuote(token.value))
	}
	mode := ""
	if batch {
		mode = "batch"
	}
	template = strings.ReplaceAll(template, "BATCHMODE", mode)
	return strings.ReplaceAll(template, "PATH", mergeQuote(path)), nil
}

type mergeFile struct {
	path string
	info *scan.Info
}

type invalidMergeOutputsError struct{}

func (*invalidMergeOutputsError) Error() string {
	return "unsupported combination of merge output files"
}

func readMergeFile(path string) (mergeFile, error) {
	local := &replica.Local{}
	info, err := local.Lstat(path)
	if os.IsNotExist(err) {
		return mergeFile{path: path}, nil
	}
	if err != nil {
		return mergeFile{}, err
	}
	if info.Typ != core.File {
		return mergeFile{}, fmt.Errorf("merge result is not a regular file: %s", path)
	}
	info.Fp, err = local.Fingerprint(path)
	return mergeFile{path: path, info: info}, err
}

// files.ml deliberately accepts some nonzero exits: the files define success.
func mergeResults(inputs, outputs [2]mergeFile, newArchive mergeFile, before [2]core.Fingerprint, exitOK bool) ([2]mergeFile, bool, error) {
	fail := func(message string) ([2]mergeFile, bool, error) {
		return [2]mergeFile{}, false, errors.New(message)
	}
	if outputs[0].info != nil && outputs[1].info != nil {
		if outputs[0].info.Fp == outputs[1].info.Fp {
			return outputs, true, nil
		}
		if exitOK {
			return [2]mergeFile{outputs[0], outputs[0]}, true, nil
		}
		return outputs, false, nil
	}
	if outputs[0].info != nil && outputs[1].info == nil && newArchive.info == nil {
		if !exitOK {
			return fail("one output detected but merge command returned nonzero exit status")
		}
		return [2]mergeFile{outputs[0], outputs[0]}, true, nil
	}
	if outputs[0].info != nil || outputs[1].info != nil || newArchive.info != nil {
		return [2]mergeFile{}, false, &invalidMergeOutputsError{}
	}
	a, b := inputs[0].info, inputs[1].info
	if a != nil && b != nil {
		if a.Fp == before[0] && b.Fp == before[1] {
			return fail("merge program didn't change either temp file")
		}
		if a.Fp == b.Fp || b.Fp == before[1] {
			return [2]mergeFile{inputs[0], inputs[0]}, true, nil
		}
		if a.Fp == before[0] || exitOK {
			return [2]mergeFile{inputs[1], inputs[1]}, true, nil
		}
		return fail("merge program changed both inputs but did not make them equal")
	}
	if exitOK {
		if a != nil {
			return [2]mergeFile{inputs[0], inputs[0]}, true, nil
		}
		if b != nil {
			return [2]mergeFile{inputs[1], inputs[1]}, true, nil
		}
	}
	return fail("merge program failed or deleted both inputs without producing output")
}

func mergeItem(ctx context.Context, s *Settings, t1, t2 replica.Target, it core.ReconItem, snap1, snap2 map[string]*scan.Info, arch *state.Archive) error {
	targets := [2]replica.Target{t1, t2}
	paths := [2]string{it.PathFor(1), it.PathFor(2)}
	infos := [2]*scan.Info{snap1[paths[0]], snap2[paths[1]]}
	sides := [2]int{1, 2}
	if !replica.IsLocal(targets[0]) {
		targets[0], targets[1] = targets[1], targets[0]
		paths[0], paths[1] = paths[1], paths[0]
		infos[0], infos[1] = infos[1], infos[0]
		sides[0], sides[1] = sides[1], sides[0]
	}
	if !replica.IsLocal(targets[0]) {
		return errors.New("merging requires a local replica")
	}
	template, ok := s.Merge.Assoc(it.Path)
	if !ok || template == "" {
		return fmt.Errorf("merge preference does not provide a command for %s", it.Path)
	}
	abs := [2]string{}
	for i := range targets {
		if infos[i] == nil || infos[i].Typ != core.File {
			return errors.New("merge inputs must both be regular files")
		}
		abs[i] = targets[i].Abs(paths[i])
		if infos[i].ResolvedPath != "" {
			abs[i] = infos[i].ResolvedPath
		}
		if err := prop.Verify(targets[i], abs[i], paths[i], infos[i], s.Prop.Scan); err != nil {
			return err
		}
	}
	temp := func(prefix string) string {
		return filepath.Join(filepath.Dir(abs[0]), ".unison."+prefix+filepath.Base(abs[0]))
	}
	inputs := [2]string{temp("merge1-"), temp("merge2-")}
	outputs := [2]string{temp("mergenew1-"), temp("mergenew2-")}
	workingArchive, newArchive := temp("mergearch-"), temp("mergenewarch-")
	local := &replica.Local{}
	cleanup := !s.Prof.Keeptempfilesaftermerge
	temps := []string{inputs[0], inputs[1], workingArchive, outputs[0], outputs[1], newArchive}
	defer func() {
		if cleanup {
			for _, path := range temps {
				_ = local.RemoveAll(path)
			}
		}
	}()
	for _, path := range temps {
		if err := local.RemoveAll(path); err != nil {
			return err
		}
	}
	options := *s.Prop
	options.Rsync = false
	options.FullCopy = true
	for i := range targets {
		if _, err := prop.CopyFile(targets[i], local, abs[i], inputs[i], infos[i], &options, nil); err != nil {
			return err
		}
	}
	archive, err := mergeArchive(s, targets[0], paths[0], sides[0], arch)
	if err != nil {
		return err
	}
	if archive != "" {
		file, err := readMergeFile(archive)
		if err != nil {
			return err
		}
		// Upstream preserves a working copy but passes the writable stash to the command.
		if _, err := prop.CopyFile(local, local, file.path, workingArchive, file.info, &options, nil); err != nil {
			return err
		}
	}
	command, err := mergeCommand(template, it.Path, inputs, outputs, archive, newArchive, s.Batch)
	if err != nil {
		return err
	}
	logger := trace.FromContext(ctx)
	if logger != nil {
		if err := logger.Log("Merge command: " + command + "\n"); err != nil {
			return err
		}
	}
	cmd := exec.CommandContext(ctx, "/bin/sh", "-c", command)
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	cmd.Cancel = func() error { return syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL) }
	cmd.WaitDelay = time.Second
	log, commandErr := cmd.CombinedOutput()
	if logger != nil {
		status := "exited (0)"
		if commandErr != nil {
			status = commandErr.Error()
			var exit *exec.ExitError
			if errors.As(commandErr, &exit) {
				if wait, ok := exit.Sys().(syscall.WaitStatus); ok {
					if wait.Signaled() {
						status = fmt.Sprintf("killed with signal %d", wait.Signal())
					} else {
						status = fmt.Sprintf("exited (%d)", wait.ExitStatus())
					}
				}
			}
		}
		if err := logger.Log(fmt.Sprintf("Merge result (%s):\n%s\n", status, log)); err != nil {
			return err
		}
	} else if s.mergeOutput != nil {
		fmt.Fprintf(s.mergeOutput, "Merge command: %s\n%s\n", command, log)
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	if s.confirmMerge != nil {
		accepted, err := s.confirmMerge()
		if err != nil {
			cleanup = false
			return err
		}
		if !accepted {
			return errors.New("merge command canceled by the user")
		}
	}
	var in, out [2]mergeFile
	for i := range inputs {
		if in[i], err = readMergeFile(inputs[i]); err != nil {
			return err
		}
		if out[i], err = readMergeFile(outputs[i]); err != nil {
			return err
		}
	}
	newArch, err := readMergeFile(newArchive)
	if err != nil {
		return err
	}
	results, common, err := mergeResults(in, out, newArch, [2]core.Fingerprint{infos[0].Fp, infos[1].Fp}, commandErr == nil)
	if err != nil {
		var invalidErr *invalidMergeOutputsError
		if errors.As(err, &invalidErr) {
			cleanup = false // Upstream's assertion bypasses its transient-error finalizer.
		}
		return err
	}
	if s.Prof.Keeptempfilesaftermerge {
		copies := []struct {
			from mergeFile
			to   string
		}{{results[0], inputs[0]}, {results[1], inputs[1]}, {results[0], workingArchive}}
		if !common {
			copies = copies[:2]
		}
		for _, cp := range copies {
			if cp.from.path == cp.to {
				continue
			}
			old, err := readMergeFile(cp.to)
			if err != nil {
				return err
			}
			if _, err := prop.CopyFile(local, local, cp.from.path, cp.to, cp.from.info, &options, old.info); err != nil {
				return err
			}
		}
	}
	// Verify both replicas before touching either; CopyFile verifies each again.
	for i := range targets {
		if err := prop.Verify(targets[i], abs[i], paths[i], infos[i], s.Prop.Scan); err != nil {
			return err
		}
	}
	for i := range targets {
		if err := ctx.Err(); err != nil {
			return err
		}
		if pred.Ignored(s.Backup, s.BackupNot, paths[i]) {
			if err := targets[i].Backup(targets[i].Abs(""), paths[i], abs[i], s.BackupOptions); err != nil {
				return err
			}
		}
		result := *results[i].info
		// Keep the replica's properties, taking length/time from the common result.
		result.Desc = infos[i].Desc
		result.Desc.Size = results[i].info.Desc.Size
		if common {
			result.Desc.Mtime = results[0].info.Desc.Mtime
		}
		post, err := prop.CopyFile(local, targets[i], results[i].path, abs[i], &result, &options, infos[i])
		if err != nil {
			return err
		}
		if common {
			if err := stashCurrent(s, targets[i], abs[i], paths[i]); err != nil {
				return err
			}
			if err := arch.Tx(ctx, func(tx *sql.Tx) error {
				return arch.PutEntry(tx, entryFor(s, sides[i], paths[i], post, result.Fp))
			}); err != nil {
				return err
			}
		}
	}
	return nil
}

// Only a stash with the previous common fingerprint can supply CURRENTARCH.
func mergeArchive(s *Settings, local replica.Target, path string, side int, arch *state.Archive) (string, error) {
	entries, err := arch.Load(side)
	if err != nil {
		return "", err
	}
	previous := entries[path]
	if previous == nil || previous.Typ != core.File {
		return "", nil
	}
	for version := 0; version <= s.BackupOptions.Max; version++ {
		candidate, err := replica.BackupPath(local.Abs(""), path, version, s.BackupOptions)
		if err != nil {
			return "", err
		}
		file, err := readMergeFile(candidate)
		if err != nil {
			return "", err
		}
		if file.info != nil && file.info.Fp == previous.Fp {
			return candidate, nil
		}
	}
	return "", nil
}
