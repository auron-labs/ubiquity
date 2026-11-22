package session

import (
	"bytes"
	"context"
	"database/sql"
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
	"github.com/aaronflorey/unison-rs/internal/testcases"
	"github.com/aaronflorey/unison-rs/internal/trace"
)

// RunSelfTests clears the approved test roots and runs the shared upstream cases.
func RunSelfTests(ctx context.Context, s *Settings, overrides prefs.CliOverrides, out, errw io.Writer) int {
	if !s.Silent && !s.Terse && !s.Prof.Contactquietly {
		fmt.Fprintln(out, "Contacting server")
	}
	options := replica.SSHOptions{SSHCmd: s.Prof.Sshcmd, SSHArgs: s.Prof.Sshargs, ServerCmd: s.Prof.Servercmd, AddVersionNo: s.Prof.Addversionno}
	var targets [2]replica.Target
	for i, root := range []replica.Root{s.R1, s.R2} {
		target, err := replica.Open(ctx, root, options)
		if err != nil {
			fmt.Fprintln(errw, err)
			return core.ExitFatal
		}
		targets[i] = target
		defer target.Close()
	}
	if _, err := archiveIdentities(s, targets[0], targets[1]); err != nil {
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
	cases := testcases.All(remote)
	failures := 0
	for i, scenario := range cases {
		if err := ctx.Err(); err != nil {
			fmt.Fprintln(errw, err)
			return core.ExitFatal
		}
		fmt.Fprintf(out, "%s...\n", scenario.Name)
		if err := runSelfTestCase(ctx, s, overrides, targets, backups, filepath.Join(stateDir, strconv.Itoa(i)), scenario); err != nil {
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

func runSelfTestCase(ctx context.Context, s *Settings, baseline prefs.CliOverrides, targets [2]replica.Target, backups [2]string, stateDir string, scenario testcases.Scenario) error {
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
	if err := selfTestOps(targets, scenario.Init); err != nil {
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
		if err := selfTestOps(targets, step.Ops); err != nil {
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
		settings, loadErr := Load(stepCtx, stateDir, []string{s.R1.Raw, s.R2.Raw}, overrides, prefs.LoadOptions{IgnoreProfile: true})
		code, items, moves := core.ExitFatal, 0, 0
		if loadErr != nil {
			fmt.Fprintln(&output, loadErr)
		} else {
			// The internal test API bypasses the text UI's retry policy.
			settings.Prof.Retry = 0
			settings.DumpArchives = s.DumpArchives
			names, err := archiveIdentities(settings, targets[0], targets[1])
			if err != nil {
				return err
			}
			archivePath, _, err := identityArchivePath(settings, names)
			if err != nil {
				return err
			}
			watermark, _, _, err := selfTestAudit(archivePath, 0)
			if err != nil {
				return err
			}
			code = Run(stepCtx, settings, &output, &output)
			_, items, moves, err = selfTestAudit(archivePath, watermark)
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
			if err := selfTestFile(targets, backups, stateDir, check); err != nil {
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
			if err := selfTestTrees(targets, settings); err != nil {
				return fmt.Errorf("%s: %w", step.Name, err)
			}
		}
	}
	return nil
}

func selfTestAudit(path string, after int64) (last int64, items, moves int, err error) {
	if _, err := os.Stat(path); os.IsNotExist(err) {
		return 0, 0, 0, nil
	}
	db, err := sql.Open("sqlite", "file:"+filepath.ToSlash(path)+"?mode=ro")
	if err != nil {
		return 0, 0, 0, err
	}
	defer db.Close()
	err = db.QueryRow(`SELECT COALESCE(MAX(id),0), COUNT(*), COALESCE(SUM(action='move' AND status='ok'),0) FROM ops WHERE id > ?`, after).Scan(&last, &items, &moves)
	return
}

func selfTestOps(targets [2]replica.Target, ops []testcases.FileOp) error {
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
					old, err := selfTestRead(target, abs)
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
					_, err = target.SetProps(abs, info.Desc, &replica.PropOpts{PS: scan.PropsSync{PermMask: 0o7777}})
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
				if _, err := target.SetProps(abs, info.Desc, &replica.PropOpts{PS: scan.PropsSync{Times: true}}); err != nil {
					return err
				}
			}
		}
	}
	return nil
}

func selfTestRead(target replica.Target, path string) ([]byte, error) {
	file, err := target.ReadFile(path)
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

func selfTestFile(targets [2]replica.Target, backups [2]string, stateDir string, check testcases.FileCheck) error {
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
		data, err := selfTestRead(target, path)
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

func selfTestTrees(targets [2]replica.Target, s *Settings) error {
	var trees [2]map[string]*scan.Info
	for i, target := range targets {
		infos, errors, err := target.Tree(nil, &scan.Options{
			Ignore: s.Matcher, IgnoreNot: s.IgnoreNot, LinksOff: s.LinksOff, Follow: s.Follow, Perms: s.PS.PermMask,
			IgnoreSpecs: s.ignoreSpecs(), IgnoreNotSpecs: s.Prof.Ignorenot, FollowSpecs: s.Prof.Follow, IgnoreCase: s.IgnoreCase, Latin1: s.Latin1,
			SyncOwner: s.Owner, SyncGroup: s.Group, SyncTimes: s.Times, Xattrs: s.Xattrs,
		})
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
			if left != right || (s.Times && !s.PS.Similar(a.Desc, b.Desc)) {
				return fmt.Errorf("replica contents/properties differ at %q", path)
			}
		}
	}
	return nil
}
