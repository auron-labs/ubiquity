// Package session runs one synchronization: connect both replicas, open the
// archive, scan, detect, reconcile, confirm (batch listing or the text UI),
// propagate and checkpoint the archive (uitext.ml's batch/auto flow).
package session

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"time"

	"github.com/aaronflorey/unison-rs/internal/core"
	"github.com/aaronflorey/unison-rs/internal/pred"
	"github.com/aaronflorey/unison-rs/internal/prefs"
	"github.com/aaronflorey/unison-rs/internal/prop"
	"github.com/aaronflorey/unison-rs/internal/recon"
	"github.com/aaronflorey/unison-rs/internal/replica"
	"github.com/aaronflorey/unison-rs/internal/scan"
	"github.com/aaronflorey/unison-rs/internal/state"
	"github.com/aaronflorey/unison-rs/internal/terminal"
	"github.com/aaronflorey/unison-rs/internal/trace"
	"github.com/aaronflorey/unison-rs/internal/xattr"
)

// Settings are fully-resolved preferences for one run.
type Settings struct {
	Xattrs                                             xattr.Options
	Prof                                               *prefs.Profile
	ProfileName                                        string
	StateDir                                           string
	Root1, Root2                                       string       // canonical strings (abs path or ssh:// URI)
	R1, R2                                             replica.Root // parsed roots (transport + host/path)
	Subpaths                                           []string
	Batch                                              bool
	Auto                                               bool
	Silent                                             bool
	Terse                                              bool
	TestServer                                         bool // CLI-only: connect and validate, then exit before archive/scans
	DumpArchives                                       bool // CLI-only: export the loaded native history before scanning
	DumbTTY                                            bool
	Fastcheck                                          bool
	Case                                               core.CaseMode
	PS                                                 core.PropsSync
	Matcher                                            *pred.Matcher // ignore/ignorenot combined
	IgnoreNot                                          *pred.Matcher
	sortFirst, sortLast                                *pred.Matcher
	Immutable, ImmutableNot                            *pred.Matcher
	Follow                                             *pred.Matcher
	Atomic                                             *pred.Matcher
	Merge                                              *pred.Matcher
	Backup, BackupNot, BackupCurrent, BackupCurrentNot *pred.Matcher
	BackupOptions                                      replica.BackupOptions
	LinksOff                                           bool
	ConfirmBigDel                                      bool
	Recon                                              *recon.Options
	Prop                                               *prop.Options
	// Like the source's ignore preference, patterns added from the text UI
	// apply to every later run of these settings.
	ignores *interactiveIgnores
}

// RootArgumentsError reports an invalid root count; Message is empty when no
// roots were given at all.
type RootArgumentsError struct{ Message string }

func (e *RootArgumentsError) Error() string { return e.Message }

// Load resolves positional arguments (uicommon.ml getProfile/rules) and
// builds the run's settings:
//
//	0 args: default profile
//	1 arg : profile name
//	2 args: root1 root2 ("default" profile)
//	3 args: profile root1 root2
//
// The profile's `root` values follow the positional roots.
func Load(ctx context.Context, stateDir string, pos []string, ov prefs.CliOverrides, options ...prefs.LoadOptions) (*Settings, error) {
	profile := "default"
	var roots []string
	switch len(pos) {
	case 0:
	case 1:
		profile = pos[0]
	case 2:
		roots = pos
	case 3:
		profile, roots = pos[0], pos[1:]
	default:
		return nil, &RootArgumentsError{"unison was invoked incorrectly (too many roots)"}
	}
	if len(pos) == 1 || len(pos) == 3 {
		path := prefs.ProfilePath(stateDir, profile)
		if _, err := os.Stat(path); err != nil {
			return nil, &prefs.ProfileNotFoundError{Profile: profile, Path: path}
		}
	}
	// An empty first root leaves both roots to the profile.
	if len(roots) > 0 && roots[0] == "" {
		roots = nil
	}
	return load(ctx, stateDir, profile, roots, ov, options...)
}

func load(ctx context.Context, stateDir, profile string, roots []string, ov prefs.CliOverrides, options ...prefs.LoadOptions) (*Settings, error) {
	prof, err := prefs.LoadProfile(ctx, stateDir, profile, ov, options...)
	if err != nil {
		return nil, err
	}
	roots = append(slices.Clip(roots), prof.Roots...)
	logger := trace.FromContext(ctx)
	logger.Configure(traceConfig(prof))
	if err := logger.Start(roots); err != nil {
		return nil, err
	}
	for i, p := range prof.Path {
		prof.Path[i], err = core.NormalizePath(p)
		if err != nil {
			return nil, err
		}
	}
	if len(roots) == 0 {
		return nil, &RootArgumentsError{}
	}
	if len(roots) != 2 {
		return nil, fmt.Errorf("Wrong number of roots: 2 expected, but %d provided", len(roots))
	}
	R1, err := replica.ParseRoot(roots[0])
	if err != nil {
		return nil, err
	}
	R2, err := replica.ParseRoot(roots[1])
	if err != nil {
		return nil, err
	}
	r1, r2 := R1.Canon, R2.Canon

	fc := prefs.Tristate(prof.Fastcheck, true) // unix default = true
	ic := prefs.Tristate(prof.Ignorecase, false)
	links := prefs.Tristate(prof.Links, true)
	unicode := prefs.Tristate(prof.Unicode, true)
	mode := core.NewCaseMode(ic, unicode)
	batch := prof.Batch || prof.Silent || prof.Repeat != "" || prof.Daemon

	// props.ml validatePrefs: dontchmod requires the perm mask to be 0.
	if prof.Dontchmod && prof.Perms != 0 {
		return nil, errors.New("If the 'dontchmod' preference is set, the 'perms' preference should be 0")
	}
	if prof.Backups {
		if len(prof.Backup) != 0 || len(prof.Backupnot) != 0 {
			return nil, errors.New("both old 'backups' preference and new 'backup' preference are set")
		}
		// v2.53.8 initializes both local roots in one process, translating twice.
		if R1.Kind == replica.LocalKind && R2.Kind == replica.LocalKind {
			return nil, errors.New("both old 'backups' preference and new 'backup' preference are set")
		}
		prof.Backup, prof.Backuploc = []string{"Name *"}, "local"
	}
	if prof.Backuploc != "central" && prof.Backuploc != "local" {
		return nil, errors.New("backuploc must be central or local")
	}
	backups := replica.BackupOptions{Location: prof.Backuploc, Directory: prof.Backupdir, Prefix: prof.Backupprefix, Suffix: prof.Backupsuffix, Max: prof.Maxbackups}
	if !strings.Contains(filepath.Base(backups.Prefix)+backups.Suffix, "$VERSION") {
		return nil, errors.New("either backupprefix or backupsuffix must contain '$VERSION'")
	}
	if strings.Count(backups.Prefix, "$VERSION") > 1 || strings.Count(backups.Suffix, "$VERSION") > 1 {
		return nil, errors.New("$VERSION should only appear once in each backup naming preference")
	}
	// Backup files are excluded on every run, not just after their creation.
	prof.Ignore = append(prof.Ignore, "Name *.unison.bak")
	if pattern := backups.LocalIgnore(); pattern != "" {
		prof.Ignore = append(prof.Ignore, pattern)
	}

	s := &Settings{
		ignores: &interactiveIgnores{},
		Prof:    prof, ProfileName: profile, StateDir: stateDir,
		Root1: r1, Root2: r2, R1: R1, R2: R2, Subpaths: prof.Path,
		Batch: batch, Auto: prof.Auto, Silent: prof.Silent, Terse: prof.Terse || prof.Silent,
		DumbTTY: dumbTTY(prof) || prof.Silent, Fastcheck: fc, Case: mode,
		ConfirmBigDel: prof.Confirmbigdel,
		LinksOff:      !links,
		PS: core.PropsSync{
			PermMask: uint32(prof.Perms), Times: prof.Times,
			Owner: prof.Owner, Group: prof.Group,
			NumericIDs: prof.Numericids, Xattrs: prof.Xattrs,
		},
		BackupOptions: backups,
	}
	s.Xattrs, err = xattr.Compile(xattr.Specs{Enabled: prof.Xattrs, Ignore: prof.Xattrignore, IgnoreNot: prof.Xattrignorenot, IgnoreCase: ic, Latin1: !unicode})
	if err != nil {
		return nil, err
	}
	s.Recon = &recon.Options{
		PS:    s.PS,
		Force: prof.Force, Prefer: prof.Prefer,
		NoDeletion:       prof.Nodeletion,
		NoUpdate:         prof.Noupdate,
		NoCreation:       prof.Nocreation,
		MaxSizeThreshold: int64(prof.Maxsizethreshold),
		Case:             mode,
		Root:             recon.Roots{Root1: r1, Root2: r2, Raw1: R1.Raw, Raw2: R2.Raw, Host1: R1.Host, Host2: R2.Host},
		Moves:            prof.MovesExperimental,
	}
	// Every pattern preference is user input: a malformed one is a load error.
	for _, pattern := range []struct {
		specs []string
		dst   **pred.Matcher
	}{
		{prof.Ignore, &s.Matcher},
		{prof.Ignorenot, &s.IgnoreNot},
		{prof.Follow, &s.Follow},
		{prof.Atomic, &s.Atomic},
		{prof.Merge, &s.Merge},
		{prof.Backup, &s.Backup},
		{prof.Backupnot, &s.BackupNot},
		{prof.Backupcurr, &s.BackupCurrent},
		{prof.Backupcurrnot, &s.BackupCurrentNot},
		{prof.Immutable, &s.Immutable},
		{prof.Immutablenot, &s.ImmutableNot},
		{prof.Sortfirst, &s.sortFirst},
		{prof.Sortlast, &s.sortLast},
		{prof.Forcepartial, &s.Recon.ForcePartial},
		{prof.Preferpartial, &s.Recon.PreferPartial},
		{prof.Nodeletionpartial, &s.Recon.NoDeletionPartial},
		{prof.Noupdatepartial, &s.Recon.NoUpdatePartial},
		{prof.Nocreationpartial, &s.Recon.NoCreationPartial},
	} {
		if len(pattern.specs) == 0 {
			continue
		}
		if *pattern.dst, err = pred.NewMatcher(pattern.specs, mode); err != nil {
			return nil, err
		}
	}
	s.Recon.Atomic, s.Recon.Merge = s.Atomic, s.Merge
	if err := recon.ValidateOptions(s.Recon); err != nil {
		return nil, err
	}
	s.Prop = &prop.Options{
		PS: s.PS, DontChmod: prof.Dontchmod,
		CopyOnConflict: prof.Copyonconflict,
		Rsync:          prof.Rsync,
		CopyProg:       prof.Copyprog, CopyProgRest: prof.Copyprogrest, CopyThreshold: int64(prof.Copythreshold),
	}
	return s, nil
}

func traceConfig(prof *prefs.Profile) trace.Config {
	return trace.Config{
		Enabled: prof.Log, Filename: prof.Logfile, Silent: prof.Silent, Terse: prof.Terse || prof.Silent,
		Debug: prof.Debug, DebugTimes: prof.Debugtimes, Timers: prof.Timers,
	}
}

// dumbTTY resolves the dumbtty preference; it defaults on under Emacs.
func dumbTTY(prof *prefs.Profile) bool {
	return prefs.Tristate(prof.Dumbtty, os.Getenv("EMACS") != "")
}

func colors(prof *prefs.Profile, dumb bool, out, errw io.Writer) bool {
	return prefs.Tristate(prof.Color, terminal.Colors(out, errw, dumb))
}

// Connect announces the connection on status unless asked to be quiet, then
// opens both replicas (a local directory or an ssh:// server, C-XFER-2).
func (s *Settings) Connect(ctx context.Context, status io.Writer) (t1, t2 replica.Target, err error) {
	if !s.Silent && !s.Terse && !s.Prof.Contactquietly {
		fmt.Fprintln(status, trace.Version+": Contacting server...")
	}
	options := replica.SSHOptions{SSHCmd: s.Prof.Sshcmd, SSHArgs: s.Prof.Sshargs, ServerCmd: s.Prof.Servercmd, AddVersionNo: s.Prof.Addversionno}
	if t1, err = replica.Open(ctx, s.R1, options); err != nil {
		return nil, nil, err
	}
	if t2, err = replica.Open(ctx, s.R2, options); err != nil {
		t1.Close()
		return nil, nil, err
	}
	return t1, t2, nil
}

func (s *Settings) ScanOptions() *scan.Options {
	return &scan.Options{
		IgnoreInodeNumbers: s.Prof.Ignoreinodenumbers,
		PS:                 s.PS,
		Case:               s.Case,
		Subpaths:           s.Subpaths,
		FastCheck:          s.Fastcheck,
		Ignore:             s.Matcher,
		UnsafeNewFiles:     s.Prof.FastercheckUNSAFE,
		Xattrs:             s.Xattrs,
		IgnoreNot:          s.IgnoreNot,
		Immutable:          s.Immutable,
		ImmutableNot:       s.ImmutableNot,
		LinksOff:           s.LinksOff,
		Follow:             s.Follow,
		// Raw specs ride along so remote scans recompile identical matchers.
		IgnoreSpecs:    s.ignoreSpecs(),
		IgnoreNotSpecs: s.Prof.Ignorenot,
		FollowSpecs:    s.Prof.Follow,
	}
}

// syncRun is one run's connected replicas, archive and scan results, shared
// by planning, the text UI and propagation. Its Settings are a per-run copy
// (see startRun).
type syncRun struct {
	*Settings
	targets [2]replica.Target
	arch    *state.Archive
	snaps   [2]map[string]*scan.Info
	ui      *terminal.Input
	out     io.Writer
	status  io.Writer // progress lines for the user, apart from the action log
	color   bool
	// foundArchive: the archive held history; otherwise rows say "file", not "new file".
	foundArchive bool
	planLogged   bool
}

// logPlan records the planned-transfer summary once per run, when the user is
// first asked to proceed or propagation begins.
func (r *syncRun) logPlan(ctx context.Context, items []core.ReconItem) error {
	if r.planLogged {
		return nil
	}
	r.planLogged = true
	if message := r.plannedLog(items); message != "" {
		return trace.FromContext(ctx).Log(message)
	}
	return nil
}

func (r *syncRun) target(side int) replica.Target      { return r.targets[side-1] }
func (r *syncRun) snap(side int) map[string]*scan.Info { return r.snaps[side-1] }

// plan is the archived, scanned and reconciled state of both replicas.
type plan struct {
	archives    [2]map[string]*state.Entry
	found       bool // the archive held history for these roots
	rootHistory []*state.Entry
	errs        [2]map[string]error
	dets        [2]*scan.Result
	recon       *recon.Out
}

// errDeclined reports that the user chose not to continue.
var errDeclined = errors.New("declined")

// startRun opens the archive of the connected replicas and plans one run
// with its own copy of s, carrying this run's ignore patterns, scan start,
// context and output.
func startRun(ctx context.Context, s *Settings, t1, t2 replica.Target, ui *terminal.Input, out, status io.Writer, color bool) (r *syncRun, p *plan, err error) {
	resolved := *s
	s = &resolved
	if s.Matcher, err = pred.NewMatcher(s.ignoreSpecs(), s.Case); err != nil {
		return nil, nil, err
	}
	if !s.Terse {
		fmt.Fprintln(status, "Looking for changes")
	}
	arch, names, err := openArchive(s, t1, t2, out)
	if err != nil {
		return nil, nil, err
	}
	defer func() {
		if err != nil {
			arch.Close()
		}
	}()
	t1.TempCleanup()
	t2.TempCleanup()
	opt := s.ScanOptions()
	opt.ScanStart, opt.AllowMissingRoot = time.Now(), true
	propOpts := *s.Prop
	propOpts.Scan, propOpts.Context, propOpts.Output = opt, ctx, out
	s.Prop = &propOpts
	r = &syncRun{Settings: s, targets: [2]replica.Target{t1, t2}, arch: arch, ui: ui, out: out, status: status, color: color}

	p = &plan{}
	dropped, err := arch.DropUnflushed(ctx, bootIDs(r.targets))
	if err != nil {
		return nil, nil, err
	}
	if dropped > 0 && !s.Terse {
		fmt.Fprintf(status, "The last run's changes to %d paths may not have reached the disk; comparing them again\n", dropped)
	}
	entries, initialized, err := arch.Snapshot(ctx)
	if err != nil {
		return nil, nil, err
	}
	p.archives = entries
	p.found = initialized || len(entries[0])+len(entries[1]) > 0
	if s.Prof.Ignorearchives {
		p.archives = [2]map[string]*state.Entry{{}, {}}
		p.found = false
	} else if !p.found {
		fmt.Fprintln(out, archiveWarning(s.Root1, s.Root2))
		if !s.Batch && !ui.AskWithHelp("Press return to continue.[<ret>] ", " y", "nqx", "y", archiveWarningHelp) {
			return nil, nil, errDeclined
		}
	}
	if s.DumpArchives {
		for i, target := range r.targets {
			if err := dumpArchive(target, s.StateDir, names[i], names, p.archives[i]); err != nil {
				return nil, nil, err
			}
		}
	}
	if p.rootHistory, err = restoreDirectoryRootHistory(arch, p.found, r.targets, p.archives); err != nil {
		return nil, nil, err
	}
	r.foundArchive = p.found
	if err := r.scan(ctx, p); err != nil {
		return nil, nil, err
	}
	return r, p, nil
}

// scan scans both replicas, detects their updates against the archived
// state and reconciles them.
func (r *syncRun) scan(ctx context.Context, p *plan) error {
	logger := trace.FromContext(ctx)
	opt := r.Prop.Scan
	finishScanTimer := logger.Timer("Collecting changes")
	for i, t := range r.targets {
		logger.Debugf("update", "findOnRoot %s\n", []string{r.Root1, r.Root2}[i])
		var err error
		if r.snaps[i], p.errs[i], err = t.Tree(r.Subpaths, opt); err != nil {
			return err
		}
	}
	// Detection reads files through each side's Target (remote files hash
	// server-side).
	for i, t := range r.targets {
		o := *opt
		o.Lstat = t.Lstat
		o.Fingerprint = func(abs string) (core.Fingerprint, error) {
			if err := ctx.Err(); err != nil {
				return core.ZeroFp, err
			}
			return t.Fingerprint(abs)
		}
		p.dets[i] = scan.Detect(t.Abs(""), r.snaps[i], p.errs[i], p.archives[i], &o)
	}
	for i, t := range r.targets {
		traceUpdates(logger, t, p.dets[i])
	}
	finishScanTimer()

	options := *r.Recon
	options.Snapshot1, options.Snapshot2 = r.snaps[0], r.snaps[1]
	options.Archive1, options.Archive2 = p.archives[0], p.archives[1]
	options.Context = ctx
	if !r.Terse {
		fmt.Fprintln(r.status, "Reconciling changes")
	}
	logger.Debugf("recon", "reconcileAll\n")
	p.recon = recon.Reconcile(p.dets[0].Updates, p.dets[1].Updates, &options)
	if p.recon.Err != nil {
		return fmt.Errorf("reconcile: %w", p.recon.Err)
	}
	logger.Debugf("recon", "reconcile: %d results, %d equal versions\n", len(p.recon.Items), len(p.recon.Equal))
	return nil
}

func openArchive(s *Settings, t1, t2 replica.Target, out io.Writer) (*state.Archive, [2]string, error) {
	names, err := ArchiveNames(s, t1, t2)
	if err != nil {
		return nil, names, err
	}
	if s.Prof.Showarchive {
		showArchiveNames(out, names)
	}
	path, legacyRoots, err := LocateArchive(s, names)
	if err != nil {
		return nil, names, err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return nil, names, err
	}
	arch, err := state.Open(path, s.Prof.Ignorelocks)
	if err != nil {
		return nil, names, err
	}
	if err := arch.BindRoots(names[0], names[1], legacyRoots[0], legacyRoots[1]); err != nil {
		arch.Close()
		return nil, names, err
	}
	return arch, names, nil
}

func runOnce(ctx context.Context, s *Settings, out, errw io.Writer, retryable *bool) (exitCode int) {
	runStart := time.Now()
	fatal := func(err any) int {
		fmt.Fprintln(errw, err)
		return core.ExitFatal
	}
	saveFailed := func(err error) int {
		fmt.Fprintln(errw, "saving archive:", err)
		if state.IsLocked(err) {
			return core.ExitFatal
		}
		return core.ExitFailed
	}
	logger := trace.FromContext(ctx)
	// Resolve automatic color before wrapping stderr for fatal diagnostics;
	// terminal detection needs the original file descriptor.
	color := colors(s.Prof, s.DumbTTY, out, errw)
	status := errw
	diagnostics := &diagnosticWriter{Writer: errw}
	errw = diagnostics
	transportActive := false
	defer func() {
		if exitCode == core.ExitFatal {
			if transportActive {
				status, reason := "failed", "due to a fatal error"
				if ctx.Err() != nil {
					status, reason = "interrupted", "by user request"
				}
				_ = logger.File(fmt.Sprintf("\nSynchronization %s at %s %s\n\n", status, time.Now().Format("15:04:05"), reason))
			}
			if diagnostics.last != "" {
				_ = logger.File("Error: " + diagnostics.last)
			}
		}
	}()
	t1, t2, err := s.Connect(ctx, status)
	if err != nil {
		return fatal(err)
	}
	defer t1.Close()
	defer t2.Close()
	if s.TestServer {
		names, err := ArchiveNames(s, t1, t2)
		if err != nil {
			return fatal(err)
		}
		if !s.Silent && !s.Terse && !s.Prof.Contactquietly && (s.R1.Kind == replica.SSHKind || s.R2.Kind == replica.SSHKind) {
			sort.Strings(names[:])
			fmt.Fprintf(out, "Connected [%s -> %s]\n", names[0], names[1])
		}
		return core.ExitPerfect
	}
	ui := terminal.Stdin
	defer ui.Open(ctx, out, !s.Batch && !s.DumbTTY)()
	defer func() {
		if ui.Err() != nil {
			// The prompt line ends before the diagnostic.
			fmt.Fprintln(out)
			fmt.Fprintf(errw, "Error: %v\n\n", ui.Err())
		}
	}()

	// Mountpoint guard (update.ml: mountpoint pref).
	for _, mp := range s.Prof.Mountpoint {
		for i, t := range []replica.Target{t1, t2} {
			if _, err := t.Lstat(t.Abs(mp)); err != nil {
				fmt.Fprintf(errw, "Path %s does not exist in root %s (mountpoint check)\n", mp, []string{s.Root1, s.Root2}[i])
				return core.ExitFatal
			}
		}
	}

	const terminated = "Terminated!"
	r, scanned, err := startRun(ctx, s, t1, t2, ui, out, status, color)
	if errors.Is(err, errDeclined) {
		return core.ExitFatal
	}
	if err != nil {
		if ctx.Err() != nil {
			return fatal(terminated)
		}
		return fatal(err)
	}
	s, arch := r.Settings, r.arch
	defer arch.Close()
	defer func() {
		if err := r.flush(); err != nil {
			fmt.Fprintln(errw, "Changes may not have reached the disk:", err)
			exitCode = max(exitCode, core.ExitFailed)
		}
	}()
	// A scan cut short is not evidence about either replica.
	if ctx.Err() != nil {
		return fatal(terminated)
	}
	archives, foundArchives := scanned.archives, scanned.found
	reconciled := scanned.recon
	items := reconciled.Items
	ordering := newSortOrder(s, scanned.dets[0], scanned.dets[1], archives[0], archives[1])
	ordering.sort(items, true)
	for _, path := range reconciled.Equal {
		for side, target := range r.targets {
			p := reconciled.Path(side+1, path)
			// Equal directory properties do not settle conflicting children.
			if info := r.snaps[side][p]; info != nil && info.Typ == core.Dir {
				continue
			}
			if err := s.stashCurrent(target, target.Abs(p), p); err != nil {
				fmt.Fprintln(errw, "backup current:", err)
				return core.ExitFailed
			}
		}
	}

	// Reconciliation checkpoints first-sync history before any item prompt.
	saveFixes := func(tx *sql.Tx) error {
		for _, entry := range scanned.rootHistory {
			if err := arch.PutEntry(tx, entry); err != nil {
				return err
			}
		}
		if err := arch.MarkDirectoryRoots(tx); err != nil {
			return err
		}
		for side, det := range scanned.dets {
			for _, p := range det.ArchDelete {
				if err := arch.DeleteEntry(tx, side+1, p); err != nil {
					return err
				}
			}
			for _, e := range det.ArchFix {
				e2 := *e
				e2.Replica = side + 1
				if err := arch.PutEntry(tx, &e2); err != nil {
					return err
				}
			}
		}
		return nil
	}
	scanSaved := !foundArchives || len(reconciled.Equal) > 0
	if scanSaved {
		if err := arch.Tx(ctx, func(tx *sql.Tx) error {
			if err := saveFixes(tx); err != nil {
				return err
			}
			for _, path := range reconciled.Equal {
				paths := [2]string{reconciled.Path(1, path), reconciled.Path(2, path)}
				var fp core.Fingerprint
				if inf := r.snaps[0][paths[0]]; inf != nil {
					fp = inf.Fp
				} else if inf := r.snaps[1][paths[1]]; inf != nil {
					fp = inf.Fp
				}
				for i, p := range paths {
					if inf := r.snaps[i][p]; inf != nil {
						if err := arch.PutEntry(tx, s.entryFor(i+1, p, inf, fp)); err != nil {
							return err
						}
					} else if err := arch.DeleteEntry(tx, i+1, p); err != nil {
						return err
					}
				}
			}
			return arch.MarkInitialized(tx)
		}); err != nil {
			return saveFailed(err)
		}
	}

	// confirmbigdel (recon.ml dangerousPath at sync-path level): a requested
	// path is emptied on a side when the archived path is now absent
	// (update.ml:2069-2071), or is a directory with archived children and no
	// entries at all (update.ml:1964-1966). Ignored entries still count as
	// present. Ignore patterns apply per child afterwards, so a directory
	// whose archived children are all ignored is flagged only when its own
	// properties changed (update.ml:1969-1976, 2169-2173).
	emptied := func(snap map[string]*scan.Info, arch map[string]*state.Entry, updates map[string]*core.UpdateItem) func(string) bool {
		return func(sp string) bool {
			inf, present := snap[sp]
			if !present {
				return arch[sp] != nil || hasArchiveBelow(arch, sp, s.Case)
			}
			if inf.Typ != core.Dir || inf.HasEntries {
				return false
			}
			childDepth := 1
			if sp != "" {
				childDepth = strings.Count(sp, "/") + 2
			}
			hadChildren := false
			for p := range arch {
				if p == sp || strings.Count(p, "/")+1 != childDepth || !core.UnderFold(p, sp, s.Case) {
					continue
				}
				hadChildren = true
				if !pred.Ignored(s.Matcher, s.IgnoreNot, p) {
					return true
				}
			}
			ui := updates[sp]
			return hadChildren && ui != nil && ui.New.PermChg == core.PropsUpdated
		}
	}
	// A failed scan cannot establish that a requested path is empty.
	// Reconciliation reports the covering Problem and preserves its archive.
	requested := s.Subpaths
	if len(requested) == 0 {
		requested = []string{""}
	}
	var knownPaths []string
	for _, sp := range requested {
		known := true
		for _, errs := range scanned.errs {
			for p := range errs {
				if core.UnderFold(sp, p, s.Case) {
					known = false
				}
			}
		}
		if known {
			knownPaths = append(knownPaths, sp)
		}
	}
	dangerous := recon.DangerousPaths(knownPaths, emptied(r.snaps[0], archives[0], scanned.dets[0].Updates), emptied(r.snaps[1], archives[1], scanned.dets[1].Updates))
	if len(dangerous) > 0 && s.ConfirmBigDel {
		msg := "The following paths have been completely emptied in one replica:\n"
		for _, d := range dangerous {
			if d == "" {
				msg = "The root of one of the replicas has been completely emptied.\n"
				break
			}
			msg += "  '" + d + "'\n"
		}
		msg += "Unison may delete everything in the other replica. (Set the 'confirmbigdel' preference to false to disable this check.)"
		fmt.Fprintln(errw, msg)
		if s.Batch {
			fmt.Fprintln(errw, "Aborting...")
			return core.ExitFatal
		}
		if !ui.AskWithHelp("Do you really want to proceed? [] ", "y", "nqx", "n", dangerousPathHelp) {
			return core.ExitFatal
		}
	}

	if s.Batch {
		r.report(items)
	} else if items, err = r.reconcile(ctx, items, ordering); err != nil {
		if ui.Err() == nil {
			fmt.Fprintln(errw, err)
		}
		return core.ExitFatal
	}

	// Scan refreshes must precede both equal-version and propagated rows.
	if !scanSaved {
		if err := arch.Tx(ctx, saveFixes); err != nil {
			return saveFailed(err)
		}
	}

	if err := r.logPlan(ctx, items); err != nil {
		return fatal(err)
	}
	updates := 0
	for _, it := range items {
		if !it.Skipped() {
			updates++
		}
	}
	if len(items) == 0 {
		if !s.Terse {
			message := "replicas have not changed since last sync."
			if len(reconciled.Equal) > 0 {
				message = "replicas have been changed only in identical ways since last sync."
			}
			fmt.Fprintln(status, "Nothing to do: "+message)
		}
		// Statistics never fail a synchronization.
		_ = arch.LogRun(runStart.Unix(), time.Since(runStart).Milliseconds(), 0, 0, 0, 0, int64(core.ExitPerfect))
		return core.ExitPerfect
	}
	if updates == 0 {
		fmt.Fprintln(out, "No updates to propagate")
	} else if !s.Terse {
		fmt.Fprintln(status, "Propagating updates")
	}
	var skipped, failed, transferred, notStarted int
	var failedPaths []string
	var totalBytes int64
	transportStart := time.Now()
	finishTransportTimer := func() {}
	meter := newProgressMeter(out, items, !s.Terse && len(s.Prof.Debug) == 0)
	if updates > 0 {
		meter.start()
		finishTransportTimer = logger.Timer("Transmitting all files")
		if err := meter.around(func() error { return logger.Verbose(transportMessage(s, transportStart, true, 0)) }); err != nil {
			return fatal(err)
		}
		transportActive = true
	}
	for _, it := range items {
		if ctx.Err() != nil && !it.Skipped() {
			notStarted++
			continue
		}
		begin, end := actionMessages(it, t1, t2)
		if updates > 0 && begin != "" {
			if err := meter.around(func() error { return logger.Log(begin) }); err != nil {
				return fatal(err)
			}
		}
		meter.addBytes(transferBytes(it))
		res := r.propagateItem(ctx, it)
		if ui.Err() != nil {
			return core.ExitFatal
		}
		var logErr error
		if res.OK && end != "" {
			logErr = meter.around(func() error { return logger.Log(end) })
		} else if res.Err != nil {
			_, dst := it.Sides()
			logErr = meter.around(func() error {
				return logger.Only(fmt.Sprintf("Failed [%s]: %v\n", it.PathFor(dst), res.Err))
			})
		}
		if logErr != nil {
			return fatal(logErr)
		}
		if !it.Skipped() {
			meter.itemDone()
		}
		switch {
		case res.Skipped:
			skipped++
		case res.OK:
			transferred++
			totalBytes += opBytes(it)
		default:
			failed++
			failedPaths = append(failedPaths, it.PathFor(1))
			_ = meter.around(func() error {
				fmt.Fprintf(errw, "Failed: %s: %v\n", it.Path, res.Err)
				return nil
			})
			if state.IsLocked(res.Err) {
				return core.ExitFatal
			}
			if _, ok := errors.AsType[*invalidMergeOutputsError](res.Err); ok {
				return core.ExitFatal
			}
		}
	}
	if updates > 0 {
		if err := meter.around(func() error {
			return logger.Verbose(transportMessage(s, time.Now(), false, time.Since(transportStart)))
		}); err != nil {
			return fatal(err)
		}
		transportActive = false
		finishTransportTimer()
		meter.finish()
	}

	if updates > 0 && !s.Terse {
		fmt.Fprintln(status, "Saving synchronizer state")
	}
	interrupted := ctx.Err() != nil
	if err := arch.Tx(context.WithoutCancel(ctx), arch.MarkInitialized); err != nil {
		return saveFailed(err)
	}

	outcome := "complete"
	if failed > 0 || interrupted {
		outcome = "incomplete"
	}
	plural := "s"
	if transferred == 1 {
		plural = ""
	}
	remaining := ""
	if notStarted > 0 {
		remaining = fmt.Sprintf(", %d not started", notStarted)
	}
	if err := logger.Log(fmt.Sprintf("Synchronization %s at %s  (%d item%s transferred, %d skipped, %d failed%s)\n", outcome,
		time.Now().Format("15:04:05"), transferred, plural, skipped, failed, remaining)); err != nil {
		return fatal(err)
	}
	for _, it := range items {
		if it.Skipped() {
			reason := it.Reason
			if it.Problem != "" {
				reason = it.Problem
			}
			if err := logger.Log(fmt.Sprintf("  skipped: %s (%s)\n", it.PathFor(1), reason)); err != nil {
				return fatal(err)
			}
		}
	}
	for _, path := range failedPaths {
		if err := logger.Log("  failed: " + path + "\n"); err != nil {
			return fatal(err)
		}
	}
	code := core.ExitPerfect
	switch {
	case interrupted:
		code = core.ExitFatal
		fmt.Fprintln(errw, "\n"+terminated)
	case failed > 0:
		code = core.ExitFailed
	case skipped > 0:
		code = core.ExitSkippy
	}
	// Statistics never fail a synchronization.
	_ = arch.LogRun(runStart.Unix(), time.Since(runStart).Milliseconds(),
		int64(transferred), totalBytes, int64(skipped), int64(failed), int64(code))
	if retryable != nil {
		*retryable = failed > 0
	}
	return code
}

// archiveWarning is uitext.ml's text, whose trailing spaces and final blank
// line are part of the upstream output.
func archiveWarning(root1, root2 string) string {
	return "Warning: No archive files were found for these roots, whose canonical names are:\n\t" + root1 + "\n\t" + root2 + "\n" +
		"This can happen either\n" +
		"because this is the first time you have synchronized these roots, \n" +
		"or because you have upgraded Unison to a new version with a different\n" +
		"archive format.  \n" +
		"\n" +
		"Update detection may take a while on this run if the replicas are \n" +
		"large.\n" +
		"\n" +
		"Unison will assume that the 'last synchronized state' of both replicas\n" +
		"was completely empty.  This means that any files that are different\n" +
		"will be reported as conflicts, and any files that exist only on one\n" +
		"replica will be judged as new and propagated to the other replica.\n" +
		"If the two replicas are identical, then no changes will be reported.\n" +
		"\n" +
		"If you see this message repeatedly, it may be because one of your machines\n" +
		"is getting its address from DHCP, which is causing its host name to change\n" +
		"between synchronizations.  See the documentation for the UNISONLOCALHOSTNAME\n" +
		"environment variable for advice on how to correct this.\n" +
		"\n"
}

func hasArchiveBelow(arch map[string]*state.Entry, dir string, mode core.CaseMode) bool {
	for p := range arch {
		if p != dir && core.UnderFold(p, dir, mode) {
			return true
		}
	}
	return false
}
