// Package selftest runs the -selftest scenarios (adapted from the source's
// test.ml) against two replicas whose roots name themselves as test roots.
package selftest

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"

	"github.com/aaronflorey/unison-rs/internal/cli"
	"github.com/aaronflorey/unison-rs/internal/core"
	"github.com/aaronflorey/unison-rs/internal/prefs"
	"github.com/aaronflorey/unison-rs/internal/replica"
	"github.com/aaronflorey/unison-rs/internal/scan"
	"github.com/aaronflorey/unison-rs/internal/session"
	"github.com/aaronflorey/unison-rs/internal/state"
	"github.com/aaronflorey/unison-rs/internal/trace"
)

// Fixtures are the temporary roots and backup directory created when the
// command line names none.
type Fixtures struct{ dirs []string }

// Provide fills in missing roots, log file and backup directory in
// overrides; positionals counts the command line's positional arguments.
func (f *Fixtures) Provide(overrides prefs.CliOverrides, positionals int) error {
	dir, err := os.MkdirTemp("", "unisontest-")
	if err != nil {
		return err
	}
	f.dirs = append(f.dirs, dir)
	if positionals < 2 && len(overrides["root"]) == 0 {
		overrides["root"] = []string{filepath.Join(dir, "a"), filepath.Join(dir, "b")}
		overrides["logfile"] = []string{filepath.Join(dir, "unison.log")}
	}
	backups := overrides["backupdir"]
	if len(backups) == 0 || backups[len(backups)-1] == "" {
		backup := dir + "-backup"
		if err := os.Mkdir(backup, 0o700); err != nil {
			return err
		}
		f.dirs = append(f.dirs, backup)
		overrides["backupdir"] = []string{backup}
	}
	return nil
}

func (f *Fixtures) Remove() {
	for _, dir := range f.dirs {
		os.RemoveAll(dir)
	}
}

// Run clears the approved test roots and runs the shared upstream cases.
func Run(ctx context.Context, s *session.Settings, overrides prefs.CliOverrides, out, errw io.Writer) int {
	t1, t2, err := s.Connect(ctx, errw)
	if err != nil {
		fmt.Fprintln(errw, err)
		return core.ExitFatal
	}
	defer t1.Close()
	defer t2.Close()
	targets := [2]replica.Target{t1, t2}
	if _, err := session.ArchiveNames(s, t1, t2); err != nil {
		fmt.Fprintln(errw, err)
		return core.ExitFatal
	}
	fmt.Fprintln(out, "Running internal tests...")
	for _, root := range []string{s.R1.Raw, s.R2.Raw} {
		if !strings.Contains(root, "test") {
			fmt.Fprintln(errw, "Self-tests can only be run if both roots include the string 'test'")
			return core.ExitFatal
		}
	}
	var backups [2]string
	for i, target := range targets {
		dir, err := target.CentralBackupDirectory(s.BackupOptions)
		if err != nil {
			fmt.Fprintln(errw, err)
			return core.ExitFatal
		}
		if !strings.Contains(dir, "test") {
			fmt.Fprintln(errw, "Self-tests can only be run if the backup directory includes the string 'test'")
			return core.ExitFatal
		}
		backups[i] = dir
	}
	stateDir, err := os.MkdirTemp("", "unisontest-state-")
	if err != nil {
		fmt.Fprintln(errw, err)
		return core.ExitFatal
	}
	defer os.RemoveAll(stateDir)
	remote := s.R1.Kind == replica.SSHKind || s.R2.Kind == replica.SSHKind
	cases := All(remote)
	failures := 0
	for i, scenario := range cases {
		if err := ctx.Err(); err != nil {
			fmt.Fprintln(errw, err)
			return core.ExitFatal
		}
		fmt.Fprintf(out, "%s...\n", scenario.Name)
		if err := runCase(ctx, s, overrides, targets, backups, filepath.Join(stateDir, strconv.Itoa(i)), scenario); err != nil {
			fmt.Fprintf(errw, "%s: %v\n", scenario.Name, err)
			failures++
		}
	}
	if failures > 0 {
		fmt.Fprintf(errw, "Self-tests failed: %d of %d cases\n", failures, len(cases))
		return core.ExitFatal
	}
	fmt.Fprintf(out, "Completed %d native cases.\nSuccess :-)\n", len(cases))
	return core.ExitPerfect
}

func runCase(ctx context.Context, s *session.Settings, baseline prefs.CliOverrides, targets [2]replica.Target, backups [2]string, stateDir string, scenario Scenario) error {
	for i, target := range targets {
		if err := target.RemoveAll(target.Abs("")); err != nil {
			return err
		}
		if _, err := target.Mkdir(target.Abs(""), 0o755); err != nil {
			return err
		}
		if err := target.RemoveAll(backups[i]); err != nil {
			return err
		}
	}
	if err := os.MkdirAll(stateDir, 0o700); err != nil {
		return err
	}
	if err := applyOps(targets, scenario.Init); err != nil {
		return err
	}
	for _, step := range scenario.Steps {
		identities := make([]uint64, len(step.Moves))
		for i, move := range step.Moves {
			info, err := targets[move.Side-1].Lstat(targets[move.Side-1].Abs(move.From))
			if err != nil {
				return fmt.Errorf("%s: capture move: %w", step.Name, err)
			}
			identities[i] = info.Desc.Inode
		}
		if err := applyOps(targets, step.Ops); err != nil {
			return fmt.Errorf("%s: %w", step.Name, err)
		}
		parsed, err := cli.Parse(step.Flags)
		if err != nil {
			return err
		}
		overrides := prefs.CliOverrides{}
		for key, values := range baseline {
			if key != "root" {
				overrides[key] = append([]string(nil), values...)
			}
		}
		expand := strings.NewReplacer("@A", s.Root1, "@B", s.Root2, "@STATE", stateDir, "@BACKUP", backups[0])
		for key, values := range parsed.Overrides {
			for _, value := range values {
				overrides[key] = append(overrides[key], expand.Replace(value))
			}
		}
		for key, value := range map[string]string{"batch": "true", "terse": "true", "log": "false", "dumbtty": "true", "silent": "false"} {
			overrides[key] = []string{value}
		}
		var output bytes.Buffer
		logger := trace.New(stateDir, io.Discard)
		defer logger.Close()
		stepCtx := trace.WithLogger(ctx, logger)
		settings, loadErr := session.Load(stepCtx, stateDir, []string{s.R1.Raw, s.R2.Raw}, overrides, prefs.LoadOptions{IgnoreProfile: true})
		code, items, moves := core.ExitFatal, 0, 0
		if loadErr != nil {
			fmt.Fprintln(&output, loadErr)
		} else {
			// The internal test API bypasses the text UI's retry policy.
			settings.Prof.Retry = 0
			settings.DumpArchives = s.DumpArchives
			names, err := session.ArchiveNames(settings, targets[0], targets[1])
			if err != nil {
				return err
			}
			archivePath, _, err := session.LocateArchive(settings, names)
			if err != nil {
				return err
			}
			watermark, _, _, err := state.AuditOps(archivePath, 0)
			if err != nil {
				return err
			}
			code = session.Run(stepCtx, settings, &output, &output)
			_, items, moves, err = state.AuditOps(archivePath, watermark)
			if err != nil {
				return err
			}
		}
		if step.Expect.Code >= 0 && code != step.Expect.Code {
			return fmt.Errorf("%s: exit %d, want %d\n%s", step.Name, code, step.Expect.Code, output.String())
		}
		for _, check := range []struct {
			name string
			want *int
			got  int
		}{{"items", step.Expect.Items, items}, {"moves", step.Expect.Moves, moves}} {
			if check.want != nil && check.got != *check.want {
				return fmt.Errorf("%s: %s = %d, want %d\n%s", step.Name, check.name, check.got, *check.want, output.String())
			}
		}
		for i, move := range step.Moves {
			info, err := targets[move.Side-1].Lstat(targets[move.Side-1].Abs(move.To))
			if err != nil || info.Desc.Inode != identities[i] {
				return fmt.Errorf("%s: move %s -> %s did not preserve identity: %w", step.Name, move.From, move.To, err)
			}
		}
		for _, check := range step.Checks {
			if err := checkFile(targets, backups, stateDir, check); err != nil {
				return fmt.Errorf("%s: %w", step.Name, err)
			}
		}
		for _, check := range step.OutputChecks {
			pattern, err := regexp.Compile(check.Pattern)
			if err != nil {
				return err
			}
			if pattern.Match(output.Bytes()) == check.Absent {
				return fmt.Errorf("%s: output assertion %q failed", step.Name, check.Pattern)
			}
		}
		if code == 0 {
			if err := compareTrees(targets, settings); err != nil {
				return fmt.Errorf("%s: %w", step.Name, err)
			}
		}
	}
	return nil
}

func applyOps(targets [2]replica.Target, ops []FileOp) error {
	for _, op := range ops {
		for i, target := range targets {
			if op.Side != 0 && op.Side != i+1 {
				continue
			}
			abs := target.Abs(op.Path)
			var err error
			switch op.Op {
			case "write", "append", "symlink", "rename":
				_, err = target.Mkdir(filepath.Dir(abs), 0o755)
				if err != nil {
					return err
				}
			}
			switch op.Op {
			case "write", "append":
				data := op.Data
				if op.Op == "append" {
					old, err := readFile(target, abs)
					if err != nil {
						return err
					}
					data = string(old) + data
				}
				err = target.WriteTestFile(abs, strings.NewReader(data))
				if err != nil {
					return err
				}
			case "mkdir":
				_, err = target.Mkdir(abs, 0o755)
			case "rm":
				err = target.RemoveAll(abs)
			case "symlink":
				err = target.Symlink(abs, op.Data)
			case "rename":
				destination := target.Abs(op.Data)
				if _, err = target.Mkdir(filepath.Dir(destination), 0o755); err == nil {
					err = target.Rename(abs, destination)
				}
			case "touch", "chmod":
				info, statErr := target.Lstat(abs)
				if statErr != nil {
					return statErr
				}
				if op.Op == "chmod" {
					info.Desc.Perm = uint32(op.Mode)
					_, err = target.SetProps(abs, info.Desc, &replica.PropOpts{PS: core.PropsSync{PermMask: 0o7777}})
				}
			default:
				return fmt.Errorf("unknown selftest operation %q", op.Op)
			}
			if err != nil {
				return err
			}
			if op.Mtime != 0 || op.Nsec != 0 || op.Op == "touch" {
				info, err := target.Lstat(abs)
				if err != nil {
					return err
				}
				info.Desc.Mtime = op.Mtime*1e9 + op.Nsec
				if _, err := target.SetProps(abs, info.Desc, &replica.PropOpts{PS: core.PropsSync{Times: true}}); err != nil {
					return err
				}
			}
		}
	}
	return nil
}

func readFile(target replica.Target, path string) ([]byte, error) {
	file, err := target.ReadFileAt(path, 0)
	if err != nil {
		return nil, err
	}
	data, readErr := io.ReadAll(file)
	closeErr := file.Close()
	if readErr != nil {
		return nil, readErr
	}
	return data, closeErr
}

func checkFile(targets [2]replica.Target, backups [2]string, stateDir string, check FileCheck) error {
	var target replica.Target
	var path string
	switch check.Side {
	case 1, 2:
		target = targets[check.Side-1]
		path = target.Abs(check.Path)
	case 3, 5:
		i := 0
		if check.Side == 5 {
			i = 1
		}
		target, path = targets[i], filepath.Join(backups[i], check.Path)
	case 4:
		target, path = &replica.Local{}, filepath.Join(stateDir, check.Path)
	default:
		return fmt.Errorf("invalid selftest check side %d", check.Side)
	}
	info, err := target.Lstat(path)
	if check.Kind == "absent" && os.IsNotExist(err) {
		return nil
	}
	if err != nil {
		return err
	}
	switch check.Kind {
	case "absent":
		return fmt.Errorf("%s unexpectedly exists", path)
	case "directory":
		if info.Typ == core.Dir {
			return nil
		}
	case "symlink":
		if info.Typ == core.Symlink && info.Link == check.Data {
			return nil
		}
	case "file", "match":
		if info.Typ != core.File {
			break
		}
		data, err := readFile(target, path)
		if err != nil {
			return err
		}
		if check.Kind == "match" {
			pattern, err := regexp.Compile(check.Data)
			if err != nil {
				return err
			}
			if pattern.Match(data) {
				return nil
			}
		} else if check.Data == "" || string(data) == check.Data {
			return nil
		}
	}
	return fmt.Errorf("%s does not match expected %s %q", path, check.Kind, check.Data)
}

// compareTrees checks that both replicas converged, scanning them as the
// run did.
func compareTrees(targets [2]replica.Target, s *session.Settings) error {
	var trees [2]map[string]*scan.Info
	options := s.ScanOptions()
	for i, target := range targets {
		infos, errors, err := target.Tree(nil, options)
		if err != nil {
			return err
		}
		for _, err := range errors {
			return err
		}
		trees[i] = infos
	}
	if len(trees[0]) != len(trees[1]) {
		return fmt.Errorf("replica tree sizes differ: %d / %d", len(trees[0]), len(trees[1]))
	}
	for path, a := range trees[0] {
		b := trees[1][path]
		if b == nil || a.Typ != b.Typ || a.Link != b.Link || a.Desc.Perm&s.PS.PermMask != b.Desc.Perm&s.PS.PermMask {
			return fmt.Errorf("replicas differ at %q", path)
		}
		if a.Typ == core.File {
			var left, right core.Fingerprint
			if s.Prof.FastercheckUNSAFE {
				// This mode deliberately equates initial same-size contents.
				// The case's independent file checks assert that divergence.
				left, right = core.PseudoFingerprint(path, a.Desc.Size), core.PseudoFingerprint(path, b.Desc.Size)
			} else {
				var err error
				left, err = targets[0].Fingerprint(targets[0].Abs(path))
				if err != nil {
					return err
				}
				right, err = targets[1].Fingerprint(targets[1].Abs(path))
				if err != nil {
					return err
				}
			}
			if left != right || (s.PS.Times && !s.PS.Similar(a.Desc, b.Desc)) {
				return fmt.Errorf("replica contents/properties differ at %q", path)
			}
		}
	}
	return nil
}
