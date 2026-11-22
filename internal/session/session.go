// Package session orchestrates one synchronization run:
// profile/roots resolution -> archive open -> mountpoint check ->
// scan x2 -> detect x2 -> reconcile -> confirmbigdel -> report ->
// propagate -> archive save -> exit code (scan/recon/prop wired
// together; uitext.ml's batch/auto flow).
package session

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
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
	color                                              bool
	Fastcheck                                          bool
	IgnoreCase                                         bool
	Latin1                                             bool
	Times                                              bool
	Owner                                              bool
	Group                                              bool
	PS                                                 scan.PropsSync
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
	mergeOutput                                        io.Writer
	confirmMerge                                       func() (bool, error)
	input                                              *textInput
	ignores                                            *interactiveIgnores
}

type RootArgumentsError struct{ Message string }

func (e *RootArgumentsError) Error() string { return e.Message }

// ResolveRoots picks the final root pair and profile name from
// positional args (uicommon.ml getProfile/rules):
//
//	0 args: default profile
//	1 arg : profile name
//	2 args: root1 root2 ("default" profile)
//	3 args: profile root1 root2
//
// `root` pref values append positional roots.
func ResolveRoots(pos []string, cliRoots []string) (root1, root2, profile string, err error) {
	profile = "default"
	var roots []string
	switch len(pos) {
	case 0:
	case 1:
		profile = pos[0]
	case 2:
		roots = append(roots, pos...)
	case 3:
		profile = pos[0]
		roots = append(roots, pos[1:]...)
	default:
		return "", "", "", &RootArgumentsError{"too many positional arguments"}
	}
	roots = append(roots, cliRoots...)
	if len(roots) == 0 {
		return "", "", profile, nil
	}
	if len(roots) != 2 {
		return "", "", "", fmt.Errorf("Wrong number of roots: 2 expected, but %d provided", len(roots))
	}
	return roots[0], roots[1], profile, nil
}

// ParseRoot parses a root spec (plain path, file://, or
// ssh://[user@]host[:port]/path) into a structured replica.Root.
// socket:// is rejected (C-CLI-7).
func ParseRoot(s string) (replica.Root, error) {
	return replica.ParseRoot(s)
}

// Load builds effective settings.
func Load(ctx context.Context, stateDir string, pos []string, ov prefs.CliOverrides, options ...prefs.LoadOptions) (*Settings, error) {
	return load(ctx, stateDir, pos, ov, "", options...)
}

func load(ctx context.Context, stateDir string, pos []string, ov prefs.CliOverrides, selected string, options ...prefs.LoadOptions) (*Settings, error) {
	r1, r2, profile, err := ResolveRoots(pos, nil)
	if err != nil {
		return nil, err
	}
	if selected != "" {
		profile = selected
	}
	if len(pos) == 1 || len(pos) == 3 {
		path := prefs.ProfilePath(stateDir, profile)
		if _, err := os.Stat(path); err != nil {
			return nil, &prefs.ProfileNotFoundError{Profile: profile, Path: path}
		}
	}
	prof, err := prefs.LoadProfile(ctx, stateDir, profile, ov, options...)
	if err != nil {
		return nil, err
	}
	if logger := trace.FromContext(ctx); logger != nil {
		logger.Configure(trace.Config{Enabled: prof.Log, Filename: prof.Logfile, Silent: prof.Silent, Terse: prof.Terse || prof.Silent,
			Debug: prof.Debug, DebugTimes: prof.Debugtimes, Timers: prof.Timers})
	}
	var roots []string
	if r1 != "" {
		roots = append(roots, r1, r2)
	}
	roots = append(roots, prof.Roots...)
	if logger := trace.FromContext(ctx); logger != nil {
		if err := logger.Start(roots); err != nil {
			return nil, err
		}
	}
	for i, p := range prof.Path {
		prof.Path[i], err = core.NormalizePath(p)
		if err != nil {
			return nil, err
		}
	}
	if len(roots) == 0 {
		return nil, &RootArgumentsError{"requires two roots or a profile with two roots"}
	}
	if len(roots) != 2 {
		return nil, fmt.Errorf("Wrong number of roots: 2 expected, but %d provided", len(roots))
	}
	r1, r2 = roots[0], roots[1]
	R1, err := ParseRoot(r1)
	if err != nil {
		return nil, err
	}
	R2, err := ParseRoot(r2)
	if err != nil {
		return nil, err
	}
	r1, r2 = R1.Canon, R2.Canon

	// Resolve tri-states and derived prefs.
	fc := prefs.Tristate(prof.Fastcheck, true) // unix default = true
	ic := prefs.Tristate(prof.Ignorecase, false)
	links := prefs.Tristate(prof.Links, true)
	latin1 := !prefs.Tristate(prof.Unicode, true)
	dumb := prefs.Tristate(prof.Dumbtty, os.Getenv("EMACS") != "")
	batch := prof.Batch || prof.Silent || prof.Repeat != "" || prof.Daemon
	terse := prof.Terse || prof.Silent
	if prof.Silent {
		dumb = true
	}

	// props.ml validatePrefs: dontchmod requires the perm mask to be 0.
	if prof.Dontchmod && prof.Perms != 0 {
		return nil, fmt.Errorf("If the 'dontchmod' preference is set, the 'perms' preference should be 0")
	}
	if prof.Backups {
		if len(prof.Backup) != 0 || len(prof.Backupnot) != 0 {
			return nil, fmt.Errorf("both old 'backups' preference and new 'backup' preference are set")
		}
		// v2.53.8 initializes both local roots in one process, translating twice.
		if R1.Kind == replica.LocalKind && R2.Kind == replica.LocalKind {
			return nil, fmt.Errorf("both old 'backups' preference and new 'backup' preference are set")
		}
		prof.Backup, prof.Backuploc = []string{"Name *"}, "local"
	}
	if prof.Backuploc != "central" && prof.Backuploc != "local" {
		return nil, fmt.Errorf("backuploc must be central or local")
	}
	prefix := prof.Backupprefix
	if !strings.Contains(filepath.Base(prefix)+prof.Backupsuffix, "$VERSION") {
		return nil, fmt.Errorf("either backupprefix or backupsuffix must contain '$VERSION'")
	}
	if strings.Count(prefix, "$VERSION") > 1 || strings.Count(prof.Backupsuffix, "$VERSION") > 1 {
		return nil, fmt.Errorf("$VERSION should only appear once in each backup naming preference")
	}
	// Backup files are excluded on every run, not just after their creation.
	prof.Ignore = append(prof.Ignore, "Name *.unison.bak")
	if prof.Backuploc == "local" {
		pattern := func(s string) string { return strings.ReplaceAll(regexp.QuoteMeta(s), `\$VERSION`, "[0-9]+") }
		rx := "(.*/)?" + pattern(filepath.Base(prefix)) + ".*" + pattern(prof.Backupsuffix)
		if dir := filepath.Dir(prefix); dir != "." {
			rx = "(.*/)?" + regexp.QuoteMeta(filepath.ToSlash(dir))
		}
		prof.Ignore = append(prof.Ignore, "Regex "+rx)
	}

	mk := func(specs []string) *pred.Matcher {
		if len(specs) == 0 {
			return nil
		}
		m, err := pred.NewMatcher(specs, ic, latin1)
		if err != nil {
			panic(err)
		}
		return m
	}
	var ig, ign *pred.Matcher
	if ig, err = pred.NewMatcher(prof.Ignore, ic, latin1); err != nil {
		return nil, err
	}
	if ign, err = pred.NewMatcher(prof.Ignorenot, ic, latin1); err != nil {
		return nil, err
	}
	s := &Settings{
		ignores: &interactiveIgnores{},
		Prof:    prof, ProfileName: profile, StateDir: stateDir,
		Root1: r1, Root2: r2, R1: R1, R2: R2, Subpaths: prof.Path,
		Batch: batch, Auto: prof.Auto, Silent: prof.Silent, Terse: terse,
		DumbTTY: dumb, Fastcheck: fc, IgnoreCase: ic, Latin1: latin1,
		Times: prof.Times, Owner: prof.Owner, Group: prof.Group,
		ConfirmBigDel: prof.Confirmbigdel,
		LinksOff:      !links,
		PS: scan.PropsSync{
			PermMask: uint32(prof.Perms), Times: prof.Times,
			Owner: prof.Owner, Group: prof.Group,
			NumericIDs: prof.Numericids,
		},
		IgnoreNot: ign,
		Follow:    mk(prof.Follow),
		Atomic:    mk(prof.Atomic),
		Merge:     mk(prof.Merge),
	}
	s.Matcher = ig // pred.Ignored(s.Matcher, s.IgnoreNot, p) at use sites
	s.Xattrs, err = xattr.Compile(xattr.Specs{Enabled: prof.Xattrs, Ignore: prof.Xattrignore, IgnoreNot: prof.Xattrignorenot, IgnoreCase: ic, Latin1: latin1})
	if err != nil {
		return nil, err
	}
	s.PS.Xattrs = prof.Xattrs
	for _, entry := range []struct {
		specs []string
		dst   **pred.Matcher
	}{
		{prof.Backup, &s.Backup}, {prof.Backupnot, &s.BackupNot},
		{prof.Backupcurr, &s.BackupCurrent}, {prof.Backupcurrnot, &s.BackupCurrentNot},
		{prof.Immutable, &s.Immutable}, {prof.Immutablenot, &s.ImmutableNot},
	} {
		if len(entry.specs) == 0 {
			continue
		}
		if *entry.dst, err = pred.NewMatcher(entry.specs, ic, latin1); err != nil {
			return nil, err
		}
	}
	s.BackupOptions = replica.BackupOptions{Location: prof.Backuploc, Directory: prof.Backupdir, Prefix: prefix, Suffix: prof.Backupsuffix, Max: int(prof.Maxbackups)}
	s.Recon = &recon.Options{
		PS: s.PS, Atomic: s.Atomic, Merge: s.Merge,
		Force: prof.Force, Prefer: prof.Prefer,
		ForcePartial:      mk(prof.Forcepartial),
		PreferPartial:     mk(prof.Preferpartial),
		NoDeletion:        prof.Nodeletion,
		NoUpdate:          prof.Noupdate,
		NoCreation:        prof.Nocreation,
		NoDeletionPartial: mk(prof.Nodeletionpartial),
		NoUpdatePartial:   mk(prof.Noupdatepartial),
		NoCreationPartial: mk(prof.Nocreationpartial),
		MaxSizeThreshold:  int64(prof.Maxsizethreshold),
		IgnoreCase:        ic,
		Latin1:            latin1,
		Root:              recon.Roots{Root1: r1, Root2: r2, Raw1: R1.Raw, Raw2: R2.Raw, Host1: R1.Host, Host2: R2.Host},
	}
	if err := recon.ValidateOptions(s.Recon); err != nil {
		return nil, err
	}
	if s.sortFirst, err = pred.NewMatcher(prof.Sortfirst, ic, latin1); err != nil {
		return nil, err
	}
	if s.sortLast, err = pred.NewMatcher(prof.Sortlast, ic, latin1); err != nil {
		return nil, err
	}
	s.Prop = &prop.Options{
		PS: s.PS, DontChmod: prof.Dontchmod,
		CopyOnConflict: prof.Copyonconflict,
		Rsync:          prof.Rsync, RsyncCmd: "rsync",
		MaxErrors: int(prof.Maxerrors),
		CopyProg:  prof.Copyprog, CopyProgRest: prof.Copyprogrest, CopyThreshold: int64(prof.Copythreshold),
	}
	return s, nil
}

// ArchivePath locates the archive for a default-host local root pair.
// Run resolves remote identities and preference overrides after connecting.
func ArchivePath(stateDir, r1, r2 string) string {
	p1, p2 := r1, r2
	r1 = replica.ArchiveRootName(replica.CanonicalHostName(), r1)
	r2 = replica.ArchiveRootName(replica.CanonicalHostName(), r2)
	if r2 < r1 {
		r1, r2 = r2, r1
	}
	canonical := orderedArchivePath(stateDir, r1, r2)
	// Reuse an existing pre-fix archive in either ordering, without moving
	// SQLite's database/WAL files underneath another process.
	if _, err := os.Stat(canonical); err == nil {
		return canonical
	}
	legacy := orderedArchivePath(stateDir, p1, p2)
	if _, err := os.Stat(legacy); err == nil {
		return legacy
	}
	legacy = orderedArchivePath(stateDir, p2, p1)
	if _, err := os.Stat(legacy); err == nil {
		return legacy
	}
	return canonical
}

func orderedArchivePath(stateDir, r1, r2 string) string {
	h := sha256.Sum256([]byte(r1 + "\x00" + r2))
	return filepath.Join(stateDir, "db", "ar"+hex.EncodeToString(h[:8])+".db")
}

func runOnce(ctx context.Context, s *Settings, out, errw io.Writer, retryable *bool) (exitCode int) {
	runStart := time.Now()
	logger := trace.FromContext(ctx)
	if logger == nil {
		logger = trace.New(s.StateDir, errw)
		defer logger.Close()
		logger.Configure(trace.Config{Enabled: s.Prof.Log, Filename: s.Prof.Logfile, Silent: s.Silent, Terse: s.Terse,
			Debug: s.Prof.Debug, DebugTimes: s.Prof.Debugtimes, Timers: s.Prof.Timers})
		ctx = trace.WithLogger(ctx, logger)
		if err := logger.Start([]string{s.R1.Raw, s.R2.Raw}); err != nil {
			fmt.Fprintln(errw, err)
			return core.ExitFatal
		}
	}
	// Resolve automatic color before wrapping stderr for fatal diagnostics;
	// terminal detection needs the original file descriptor.
	color := prefs.Tristate(s.Prof.Color, terminalColors(out, errw, s.DumbTTY))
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
	resolved := *s
	s = &resolved
	if s.ignores != nil {
		var err error
		s.Matcher, err = pred.NewMatcher(s.ignoreSpecs(), s.IgnoreCase, s.Latin1)
		if err != nil {
			fmt.Fprintln(errw, err)
			return core.ExitFatal
		}
	}
	s.color = color
	// Resolve each root to a replica.Target (local dir or ssh://
	// remote server — C-XFER-2).
	if !s.Silent && !s.Terse && !s.Prof.Contactquietly {
		fmt.Fprintln(out, "Contacting server")
	}
	ssho := replica.SSHOptions{
		SSHCmd:       s.Prof.Sshcmd,
		SSHArgs:      s.Prof.Sshargs,
		ServerCmd:    s.Prof.Servercmd,
		AddVersionNo: s.Prof.Addversionno,
	}
	t1, err := replica.Open(ctx, s.R1, ssho)
	if err != nil {
		fmt.Fprintln(errw, err)
		return core.ExitFatal
	}
	defer t1.Close()
	t2, err := replica.Open(ctx, s.R2, ssho)
	if err != nil {
		fmt.Fprintln(errw, err)
		return core.ExitFatal
	}
	defer t2.Close()
	if s.TestServer {
		names, err := archiveIdentities(s, t1, t2)
		if err != nil {
			fmt.Fprintln(errw, err)
			return core.ExitFatal
		}
		if !s.Silent && !s.Terse && !s.Prof.Contactquietly && (s.R1.Kind == replica.SSHKind || s.R2.Kind == replica.SSHKind) {
			sort.Strings(names[:])
			fmt.Fprintf(out, "Connected [%s -> %s]\n", names[0], names[1])
		}
		return core.ExitPerfect
	}
	ui, restore := newTextInput(ctx, out, !s.Batch && !s.DumbTTY)
	if s.input != nil && !s.Batch {
		if s.input.reader != nil {
			ui.reader, ui.pending = s.input.reader, s.input.pending
		}
		*s.input = *ui
		ui = s.input
	}
	defer restore()
	defer func() {
		if ui.err != nil {
			fmt.Fprintln(errw, ui.err)
		}
	}()

	// Mountpoint guard (update.ml: mountpoint pref).
	for _, mp := range s.Prof.Mountpoint {
		if _, err := t1.Lstat(t1.Abs(mp)); err != nil {
			fmt.Fprintf(errw, "Path %s does not exist in root %s (mountpoint check)\n", mp, s.Root1)
			return core.ExitFatal
		}
		if _, err := t2.Lstat(t2.Abs(mp)); err != nil {
			fmt.Fprintf(errw, "Path %s does not exist in root %s (mountpoint check)\n", mp, s.Root2)
			return core.ExitFatal
		}
	}

	names, err := archiveIdentities(s, t1, t2)
	if err != nil {
		fmt.Fprintln(errw, err)
		return core.ExitFatal
	}
	if s.Prof.Showarchive {
		showArchiveNames(out, names)
	}
	archPath, legacyRoots, err := identityArchivePath(s, names)
	if err != nil {
		fmt.Fprintln(errw, err)
		return core.ExitFatal
	}
	if err := os.MkdirAll(filepath.Dir(archPath), 0o755); err != nil {
		fmt.Fprintln(errw, err)
		return core.ExitFatal
	}
	arch, err := state.Open(archPath, s.Prof.Ignorelocks)
	if err != nil {
		fmt.Fprintln(errw, err)
		return core.ExitFatal
	}
	defer arch.Close()
	if err := arch.BindRoots(names[0], names[1], legacyRoots[0], legacyRoots[1]); err != nil {
		fmt.Fprintln(errw, err)
		return core.ExitFatal
	}

	t1.TempCleanup()
	t2.TempCleanup()

	scanStart := time.Now()
	opt := &scan.Options{
		IgnoreInodeNumbers: s.Prof.Ignoreinodenumbers,
		Perms:              s.PS.PermMask,
		SyncOwner:          s.Owner,
		SyncGroup:          s.Group,
		SyncTimes:          s.PS.Times,
		NumericIDs:         s.Prof.Numericids,
		IgnoreCase:         s.IgnoreCase,
		Latin1:             s.Latin1,
	}
	opt.Ignore = s.Matcher
	opt.UnsafeNewFiles = s.Prof.FastercheckUNSAFE
	opt.Xattrs = s.Xattrs
	opt.IgnoreNot = s.IgnoreNot
	opt.Immutable = s.Immutable
	opt.ImmutableNot = s.ImmutableNot
	opt.LinksOff = s.LinksOff
	opt.Follow = s.Follow
	// Raw specs ride along so remote scans recompile identical matchers.
	opt.IgnoreSpecs = s.ignoreSpecs()
	opt.IgnoreNotSpecs = s.Prof.Ignorenot
	opt.FollowSpecs = s.Prof.Follow
	propOpts := *s.Prop
	propOpts.Scan = opt
	propOpts.Context, propOpts.Output = ctx, out
	propOpts.DebugCopy = logger.DebugEnabled("copy")
	propSettings := *s
	propSettings.Prop = &propOpts
	propSettings.mergeOutput = out
	propSettings.confirmMerge = func() (bool, error) {
		if s.Batch || !s.Prof.Confirmmerge {
			return true, nil
		}
		accepted := ui.ask("Commit results of merge? [y/n] ", "yg", "n", "")
		return accepted, ui.err
	}

	entries, initialized, err := arch.Snapshot(ctx)
	if err != nil {
		fmt.Fprintln(errw, err)
		return core.ExitFatal
	}
	arch1, arch2 := entries[0], entries[1]
	foundArchives := initialized || len(arch1)+len(arch2) > 0
	if s.Prof.Ignorearchives {
		arch1, arch2 = map[string]*state.Entry{}, map[string]*state.Entry{}
		foundArchives = false
	} else if !foundArchives {
		fmt.Fprintln(out, archiveWarning(s.Root1, s.Root2))
		if !s.Batch && !ui.ask("Press return to continue.[<ret>] ", " y", "nqx", "y") {
			return core.ExitFatal
		}
	}

	if s.DumpArchives {
		for i, archive := range []map[string]*state.Entry{arch1, arch2} {
			target := t1
			if i == 1 {
				target = t2
			}
			if err := dumpArchive(target, s.StateDir, names[i], names, archive); err != nil {
				fmt.Fprintln(errw, err)
				return core.ExitFatal
			}
		}
	}
	rootHistory, err := restoreDirectoryRootHistory(arch, foundArchives, [2]replica.Target{t1, t2}, [2]map[string]*state.Entry{arch1, arch2})
	if err != nil {
		fmt.Fprintln(errw, err)
		return core.ExitFatal
	}
	opt.TrackRoot = true
	opt.AllowMissingRoot = true

	finishScanTimer := logger.Timer("Collecting changes")
	logger.Debugf("update", "findOnRoot %s\n", s.Root1)
	snap1, errs1, err := t1.Tree(s.Subpaths, opt)
	if err != nil {
		fmt.Fprintln(errw, err)
		return core.ExitFatal
	}
	logger.Debugf("update", "findOnRoot %s\n", s.Root2)
	snap2, errs2, err := t2.Tree(s.Subpaths, opt)
	if err != nil {
		fmt.Fprintln(errw, err)
		return core.ExitFatal
	}

	// Per-side options: content fingerprinting goes through the side's
	// Target (remote files hash server-side). The root argument becomes
	// the absolute base used to join paths for fingerprinting.
	o1 := *opt
	o1.Fingerprint = t1.Fingerprint
	o2 := *opt
	o2.Fingerprint = t2.Fingerprint
	det1 := scan.Detect(t1.Abs(""), s.Subpaths, snap1, errs1, arch1, s.Fastcheck, scanStart, &o1, s.PS)
	det2 := scan.Detect(t2.Abs(""), s.Subpaths, snap2, errs2, arch2, s.Fastcheck, scanStart, &o2, s.PS)
	traceUpdates(logger, t1, det1)
	traceUpdates(logger, t2, det2)
	finishScanTimer()

	reconOptions := *s.Recon
	reconOptions.Snapshot1, reconOptions.Snapshot2 = snap1, snap2
	reconOptions.Archive1, reconOptions.Archive2 = arch1, arch2
	reconOptions.Moves, reconOptions.Context = s.Prof.MovesExperimental, ctx
	if !s.Silent {
		fmt.Fprintln(out, "Reconciling changes")
	}
	logger.Debugf("recon", "reconcileAll\n")
	out_ := recon.Reconcile(det1.Updates, det2.Updates, &reconOptions)
	if out_.Err != nil {
		fmt.Fprintln(errw, "reconcile:", out_.Err)
		return core.ExitFatal
	}
	logger.Debugf("recon", "reconcile: %d results, %d equal versions\n", len(out_.Items), len(out_.Equal))
	items := out_.Items
	ordering := newSortOrder(s, det1, det2, arch1, arch2)
	ordering.sort(items, true)
	for _, path := range out_.Equal {
		for side, target := range []replica.Target{t1, t2} {
			p := out_.Path(side+1, path)
			snapshot := snap1
			if side == 1 {
				snapshot = snap2
			}
			// Equal directory properties do not settle conflicting children.
			if info := snapshot[p]; info != nil && info.Typ == core.Dir {
				continue
			}
			if err := stashCurrent(s, target, target.Abs(p), p); err != nil {
				fmt.Fprintln(errw, "backup current:", err)
				return core.ExitFailed
			}
		}
	}

	// Reconciliation checkpoints first-sync history before any item prompt.
	saveFixes := func(tx *sql.Tx) error {
		for _, entry := range rootHistory {
			if err := arch.PutEntry(tx, entry); err != nil {
				return err
			}
		}
		if _, err := tx.ExecContext(ctx, `INSERT INTO meta(key,value) VALUES('directoryRoots','true')
		  ON CONFLICT(key) DO UPDATE SET value=excluded.value`); err != nil {
			return err
		}
		for side, det := range []*scan.Result{det1, det2} {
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
	scanSaved := !foundArchives || len(out_.Equal) > 0
	if scanSaved {
		if err := arch.Tx(ctx, func(tx *sql.Tx) error {
			if err := saveFixes(tx); err != nil {
				return err
			}
			for _, p := range out_.Equal {
				p1, p2 := out_.Path(1, p), out_.Path(2, p)
				var fp core.Fingerprint
				if inf := snap1[p1]; inf != nil {
					fp = inf.Fp
				} else if inf := snap2[p2]; inf != nil {
					fp = inf.Fp
				}
				for side, item := range map[int]struct {
					p   string
					inf *scan.Info
				}{1: {p1, snap1[p1]}, 2: {p2, snap2[p2]}} {
					if item.inf != nil {
						if err := arch.PutEntry(tx, entryFor(s, side, item.p, item.inf, fp)); err != nil {
							return err
						}
					} else if err := arch.DeleteEntry(tx, side, item.p); err != nil {
						return err
					}
				}
			}
			_, err := tx.ExecContext(ctx, `INSERT INTO meta(key,value) VALUES('initialized','true')
			  ON CONFLICT(key) DO UPDATE SET value=excluded.value`)
			return err
		}); err != nil {
			fmt.Fprintln(errw, "saving archive:", err)
			if state.IsLocked(err) {
				return core.ExitFatal
			}
			return core.ExitFailed
		}
		foundArchives = true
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
				return arch[sp] != nil || hasArchiveBelow(arch, sp, s.IgnoreCase, s.Latin1)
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
				if p == sp || strings.Count(p, "/")+1 != childDepth || !core.UnderFold(p, sp, s.IgnoreCase, s.Latin1) {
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
	var knownPaths []string
	for _, sp := range subpathsOrDefault(s.Subpaths) {
		known := true
		for _, errs := range []map[string]error{errs1, errs2} {
			for p := range errs {
				if core.UnderFold(sp, p, s.IgnoreCase, s.Latin1) {
					known = false
				}
			}
		}
		if known {
			knownPaths = append(knownPaths, sp)
		}
	}
	dangerous := recon.DangerousPaths(knownPaths, emptied(snap1, arch1, det1.Updates), emptied(snap2, arch2, det2.Updates))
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
		if !ui.ask("Do you really want to proceed? [y/n] ", "y", "nqx", "n") {
			return core.ExitFatal
		}
	}

	if s.Batch {
		report(out, s, items)
	} else {
		items, err = ui.reconcile(ctx, items, s, ordering, func(it core.ReconItem) error {
			return ui.showDiff(ctx, &propSettings, t1, t2, it, snap1, snap2)
		})
		if err != nil {
			if ui.err == nil {
				fmt.Fprintln(errw, err)
			}
			return core.ExitFatal
		}
	}

	// Scan refreshes must precede both equal-version and propagated rows.
	if !scanSaved {
		if err := arch.Tx(ctx, saveFixes); err != nil {
			fmt.Fprintln(errw, "saving archive:", err)
			if state.IsLocked(err) {
				return core.ExitFatal
			}
			return core.ExitFailed
		}
	}

	// Propagate.
	if message := plannedLog(s, items, t1, t2); message != "" {
		if err := logger.File(message); err != nil {
			fmt.Fprintln(errw, err)
			return core.ExitFatal
		}
	}
	if !s.Silent {
		fmt.Fprintln(out, "Propagating updates")
	}
	var skipped, failed, transferred int
	var failedPaths []string
	var totalBytes int64
	updates := 0
	for _, it := range items {
		if it.Problem == "" && it.Direction != core.Conflict {
			updates++
		}
	}
	transportStart := time.Now()
	finishTransportTimer := func() {}
	if updates > 0 {
		finishTransportTimer = logger.Timer("Transmitting all files")
		if err := logger.Verbose(transportMessage(s, transportStart, true, 0)); err != nil {
			fmt.Fprintln(errw, err)
			return core.ExitFatal
		}
		transportActive = true
	}
	for _, it := range items {
		begin, end := actionMessages(it, t1, t2)
		if updates > 0 && begin != "" {
			if err := logger.Log(begin); err != nil {
				fmt.Fprintln(errw, err)
				return core.ExitFatal
			}
		}
		res := propagateItem(ctx, &propSettings, t1, t2, it, snap1, snap2, arch)
		if ui.err != nil {
			return core.ExitFatal
		}
		var logErr error
		if res.OK && end != "" {
			logErr = logger.Log(end)
		} else if res.Err != nil {
			side := 2
			if it.Direction == core.Replica2ToReplica1 {
				side = 1
			}
			logErr = logger.Only(fmt.Sprintf("Failed [%s]: %v\n", it.PathFor(side), res.Err))
		}
		if logErr != nil {
			fmt.Fprintln(errw, logErr)
			return core.ExitFatal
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
			fmt.Fprintf(errw, "Failed: %s: %v\n", it.Path, res.Err)
			if state.IsLocked(res.Err) {
				return core.ExitFatal
			}
			if _, fatal := res.Err.(*invalidMergeOutputs); fatal {
				return core.ExitFatal
			}
		}
	}
	if updates > 0 {
		if err := logger.Verbose(transportMessage(s, time.Now(), false, time.Since(transportStart))); err != nil {
			fmt.Fprintln(errw, err)
			return core.ExitFatal
		}
		transportActive = false
		finishTransportTimer()
	}

	// Final archive checkpoint after propagation.
	if !s.Silent {
		fmt.Fprintln(out, "Saving synchronizer state")
	}
	saveErr := arch.Tx(ctx, func(tx *sql.Tx) error {
		_, err := tx.ExecContext(ctx, `INSERT INTO meta(key,value) VALUES('initialized','true')
		  ON CONFLICT(key) DO UPDATE SET value=excluded.value`)
		return err
	})
	if saveErr != nil {
		fmt.Fprintln(errw, "saving archive:", saveErr)
		if state.IsLocked(saveErr) {
			return core.ExitFatal
		}
		return core.ExitFailed
	}

	if !s.Silent || transferred+skipped+failed > 0 {
		status := "complete"
		if failed > 0 {
			status = "incomplete"
		}
		plural := "s"
		if transferred == 1 {
			plural = ""
		}
		message := fmt.Sprintf("Synchronization %s at %s  (%d item%s transferred, %d skipped, %d failed)\n", status,
			time.Now().Format("15:04:05"), transferred, plural, skipped, failed)
		if !s.Silent {
			fmt.Fprint(out, message)
		}
		if transferred+skipped+failed > 0 {
			if err := logger.File(message); err != nil {
				fmt.Fprintln(errw, err)
				return core.ExitFatal
			}
			for _, it := range items {
				if it.Problem != "" || it.Direction == core.Conflict {
					reason := it.Reason
					if it.Problem != "" {
						reason = it.Problem
					}
					if err := logger.Log(fmt.Sprintf("  skipped: %s (%s)\n", it.PathFor(1), reason)); err != nil {
						fmt.Fprintln(errw, err)
						return core.ExitFatal
					}
				}
			}
			for _, path := range failedPaths {
				if err := logger.Log("  failed: " + path + "\n"); err != nil {
					fmt.Fprintln(errw, err)
					return core.ExitFatal
				}
			}
		}
	}
	code := core.ExitPerfect
	switch {
	case failed > 0:
		code = core.ExitFailed
	case skipped > 0:
		code = core.ExitSkippy
	}
	// Statistics (plan §6): one runs row per completed sync; per-item
	// ops rows are written inside propagateItem. Best-effort — never
	// fail a synchronization over bookkeeping.
	_ = arch.LogRun(runStart.Unix(), time.Since(runStart).Milliseconds(),
		int64(transferred), totalBytes, int64(skipped), int64(failed), int64(code))
	if retryable != nil {
		*retryable = failed > 0
	}
	return code
}

// opBytes is the byte count reported for one recon item in the ops/runs
// statistics tables. The changed side's size wins; for deletions (where
// the changed side records the PREVIOUS props) the archived size of the
// removed content is used.
func opBytes(it core.ReconItem) int64 {
	if it.Move != nil {
		return it.MoveLength()
	}
	b := it.Rc1.Size
	if it.Rc2.Size > b {
		b = it.Rc2.Size
	}
	if b == 0 {
		if it.Rc1.Desc.Size > b {
			b = it.Rc1.Desc.Size
		}
		if it.Rc2.Desc.Size > b {
			b = it.Rc2.Desc.Size
		}
	}
	return b
}

// logOp writes one ops row for a recon item — the action mirrors the
// riAction selection below (copy/delete/setprops; "conflict"/"problem"
// for non-propagated items) with a Unison-style direction arrow and a
// status of ok|skip|fail. Best-effort: errors are ignored.
func logOp(arch *state.Archive, it core.ReconItem, r *prop.Result) {
	action, arrow := "copy", "---->"
	src, dst := it.Rc1, it.Rc2
	switch it.Direction {
	case core.Replica2ToReplica1:
		src, dst = it.Rc2, it.Rc1
		arrow = "<----"
	case core.Conflict:
		action, arrow = "conflict", "<-?->"
	case core.MergeDir:
		action, arrow = "merge", "<-M->"
	}
	if it.Problem != "" {
		action = "problem"
	}
	if it.Move != nil && it.Direction != core.Conflict && it.Direction != core.MergeDir && it.Problem == "" {
		action = "copy+delete"
	}
	if r.Moved {
		action = "move"
	}
	if action == "copy" {
		switch {
		case src.Status == core.Deleted || src.Typ == core.Absent:
			action = "delete"
		case (src.Status == core.Unchanged || src.Status == core.PropsChanged) &&
			(dst.Status == core.Unchanged || dst.Status == core.PropsChanged):
			action = "setprops"
		}
	}
	status := "ok"
	if r.Skipped {
		status = "skip"
	}
	if r.Err != nil {
		status = "fail"
	}
	_ = arch.LogOp(time.Now().Unix(), action, it.Path, arrow, opBytes(it), status)
}

// propagateItem executes one recon item and updates the archive in a
// per-action transaction (state advances only after the operation
// succeeds — plan §5).
func propagateItem(ctx context.Context, s *Settings, t1, t2 replica.Target, it core.ReconItem,
	snap1, snap2 map[string]*scan.Info, arch *state.Archive) (r prop.Result) {
	r = prop.Result{Path: it.Path}
	// Statistics (plan §6): log every propagated/skipped/failed item.
	// Deferred so all return paths are covered exactly once.
	defer func() { logOp(arch, it, &r) }()
	if it.Move != nil && it.Problem == "" && it.Direction != core.Conflict && it.Direction != core.MergeDir {
		return propagateMove(ctx, s, t1, t2, it, snap1, snap2, arch)
	}
	return propagatePlainItem(ctx, s, t1, t2, it, snap1, snap2, arch)
}

func propagatePlainItem(ctx context.Context, s *Settings, t1, t2 replica.Target, it core.ReconItem,
	snap1, snap2 map[string]*scan.Info, arch *state.Archive) (r prop.Result) {
	r = prop.Result{Path: it.Path}
	if it.Problem != "" {
		r.Skipped = true
		return r
	}
	if it.Direction == core.MergeDir {
		r.Err = mergeItem(ctx, s, t1, t2, it, snap1, snap2, arch)
		r.OK = r.Err == nil
		return r
	}
	if it.Direction == core.Conflict {
		r.Skipped = true // conflicts stay unresolved this run
		return r
	}
	srcSide, dstSide := 1, 2
	if it.Direction == core.Replica2ToReplica1 {
		srcSide, dstSide = 2, 1
	}
	srcT, dstT := t1, t2
	srcSnap, dstSnap := snap1, snap2
	if srcSide == 2 {
		srcT, dstT = t2, t1
		srcSnap, dstSnap = snap2, snap1
	}
	srcPath, dstPath := it.PathFor(srcSide), it.PathFor(dstSide)
	srcInfo := srcSnap[srcPath]
	dstInfo := dstSnap[dstPath]

	srcAbs := srcT.Abs(srcPath)
	dstAbs := dstT.Abs(dstPath)
	if srcInfo != nil && srcInfo.ResolvedPath != "" {
		srcAbs = srcInfo.ResolvedPath
	}
	if dstInfo != nil && dstInfo.ResolvedPath != "" {
		dstAbs = dstInfo.ResolvedPath
	}

	// files.ml finishCopy: when a conflicted item was resolved by
	// force/prefer, preserve the loser's content before overwriting.
	if s.Prop.CopyOnConflict && it.DefaultDirection == core.Conflict &&
		(it.Direction == core.Replica1ToReplica2 || it.Direction == core.Replica2ToReplica1) {
		if err := preserveConflict(dstT, dstAbs, dstInfo); err != nil {
			r.Err = err
			return r
		}
	}

	// riAction: Deleted src -> delete; both Unchanged/PropsChanged ->
	// SetProps; else Copy (common.ml riAction).
	srcStatus := map[bool]core.ReplicaContent{true: it.Rc1, false: it.Rc2}[srcSide == 1]
	dstStatus := map[bool]core.ReplicaContent{true: it.Rc1, false: it.Rc2}[dstSide == 1]
	// A props update from an unchanged side propagates the archived
	// descriptor, so the time keeps the archive's synced state (files.ml
	// setProp; props.ml:510-514). A changed side contributes its scan.
	propagatedTimeSynced := srcStatus.Desc.TimeSynced
	if srcStatus.Status != core.Unchanged {
		propagatedTimeSynced = s.PS.Times
	}
	// An override can choose the unchanged side. Its actual snapshot owns
	// the metadata and digest; the changed side's previous props do not.
	if srcInfo != nil {
		srcStatus.Desc = srcInfo.Desc
	}
	action := core.ActCopy
	if srcStatus.Status == core.Deleted || srcStatus.Typ == core.Absent {
		action = core.ActDelete
	} else if (srcStatus.Status == core.Unchanged || srcStatus.Status == core.PropsChanged) &&
		(dstStatus.Status == core.Unchanged || dstStatus.Status == core.PropsChanged) {
		action = core.ActSetProps
	}

	// fingerprint of the synced content (from the src update item)
	if action != core.ActSetProps && dstInfo != nil && pred.Ignored(s.Backup, s.BackupNot, dstPath) {
		if err := prop.Verify(dstT, dstAbs, dstPath, dstInfo, s.Prop.Scan); err != nil {
			r.Err = err
			return r
		}
		if err := dstT.Backup(dstT.Abs(""), dstPath, dstAbs, s.BackupOptions); err != nil {
			r.Err = err
			return r
		}
	}
	fp := core.ZeroFp
	if srcInfo != nil && srcInfo.Typ == core.File {
		fp = srcInfo.Fp
	}
	writeEntries := func(dstInfoRes *scan.Info, timeSynced *bool) error {
		if err := stashCurrent(s, dstT, dstAbs, dstPath); err != nil {
			return err
		}
		if err := stashCurrent(s, srcT, srcAbs, srcPath); err != nil {
			return err
		}
		return arch.Tx(ctx, func(tx *sql.Tx) error {
			if srcInfo != nil {
				entry := entryFor(s, srcSide, srcPath, srcInfo, fp)
				if timeSynced != nil {
					entry.Desc.TimeSynced = *timeSynced && entry.Typ == core.File
				}
				if err := arch.PutEntry(tx, entry); err != nil {
					return err
				}
			}
			if dstInfoRes != nil {
				dstFp := fp
				if dstInfoRes.Typ == core.File {
					dstFp = dstInfoRes.Fp
				}
				entry := entryFor(s, dstSide, dstPath, dstInfoRes, dstFp)
				if timeSynced != nil {
					entry.Desc.TimeSynced = *timeSynced && entry.Typ == core.File
				}
				if err := arch.PutEntry(tx, entry); err != nil {
					return err
				}
			}
			return nil
		})
	}

	switch action {
	case core.ActDelete:
		if err := prop.Delete(dstT, dstAbs, s.Prop, dstInfo); err != nil {
			r.Err = err
			return r
		}
		err := arch.Tx(ctx, func(tx *sql.Tx) error {
			if err := arch.DeleteUnder(tx, dstSide, dstPath); err != nil {
				return err
			}
			return arch.DeleteUnder(tx, srcSide, srcPath)
		})
		if err != nil {
			r.Err = err
			return r
		}
		r.OK = true
		return r

	case core.ActSetProps:
		if err := prop.VerifyXattrs(srcT, srcAbs, srcInfo); err != nil {
			r.Err = err
			return r
		}
		post, err := prop.SetProps(dstT, dstAbs, dstPath, srcStatus.Desc, s.Prop, dstInfo)
		if err != nil {
			r.Err = err
			return r
		}
		if err := writeEntries(post, &propagatedTimeSynced); err != nil {
			r.Err = err
			return r
		}
		r.OK = true
		return r

	case core.ActCopy:
		switch srcStatus.Typ {
		case core.File:
			post, err := prop.CopyFile(srcT, dstT, srcAbs, dstAbs, srcInfo, s.Prop, dstInfo)
			if err != nil {
				r.Err = err
				return r
			}
			if err := writeEntries(post, nil); err != nil {
				r.Err = err
				return r
			}
		case core.Dir:
			if err := copySubtree(s, srcPath, dstPath, srcT, dstT, srcSnap, dstSnap, srcSide, dstSide, arch, ctx); err != nil {
				r.Err = err
				return r
			}
		case core.Symlink:
			post, err := prop.MkSymlink(dstT, dstAbs, srcInfo.Link, s.Prop, dstInfo)
			if err != nil {
				r.Err = err
				return r
			}
			if err := writeEntries(post, nil); err != nil {
				r.Err = err
				return r
			}
		default:
			r.Err = fmt.Errorf("unsupported copy type %v", srcStatus.Typ)
			return r
		}
		r.OK = true
		return r
	}
	r.OK = true
	return r
}

// preserveConflict saves the losing replica's content as
// "<abs> (conflict_on_YYYY-MM-DD)" (numbered " #N" on collision);
// when the losing side was already absent it writes an empty
// "..._was_deleted" marker (files.ml finishCopy).
func preserveConflict(t replica.Target, abs string, dstInfo *scan.Info) error {
	if dstInfo != nil && dstInfo.Typ == core.Dir {
		return nil // directories are not preserved (files.ml)
	}
	suffix := "_was_deleted"
	if dstInfo != nil && dstInfo.Typ == core.File {
		suffix = ""
	}
	date := time.Now().Format("2006-01-02")
	var dst string
	for n := 0; ; n++ {
		extra := ""
		if n > 0 {
			extra = fmt.Sprintf(" #%d", n)
		}
		cand := fmt.Sprintf("%s (conflict%s_on_%s%s)", abs, extra, date, suffix)
		if _, err := t.Lstat(cand); os.IsNotExist(err) {
			dst = cand
			break
		} else if err != nil {
			return err
		}
	}
	var data io.Reader = strings.NewReader("")
	if suffix == "" {
		rc, err := t.ReadFile(abs)
		if err != nil {
			return err
		}
		defer rc.Close()
		data = rc
	}
	tmp, err := t.WriteTemp(dst, data)
	if err != nil {
		return err
	}
	if suffix == "" {
		// The conflict copy keeps the original file's permission bits
		// (files.ml keeps the copied temp's props).
		t.SetProps(tmp, core.Props{Perm: dstInfo.Desc.Perm},
			&replica.PropOpts{PS: scan.PropsSync{PermMask: 0o7777}})
	}
	return t.Rename(tmp, dst)
}

func mustStat(t replica.Target, abs string) *scan.Info {
	i, _ := t.Lstat(abs)
	return i
}

// copySubtree copies all descendants of a directory creation/update
// (flat equivalent of Unison's recursive dir copy under a covering item).
func copySubtree(s *Settings, dir, dstDir string, srcT, dstT replica.Target,
	srcSnap, dstSnap map[string]*scan.Info,
	srcSide, dstSide int, arch *state.Archive, ctx context.Context) error {
	srcRoot, dstRoot := srcT.Abs(dir), dstT.Abs(dstDir)
	if inf := srcSnap[dir]; inf != nil && inf.ResolvedPath != "" {
		srcRoot = inf.ResolvedPath
	}
	if inf := dstSnap[dstDir]; inf != nil && inf.ResolvedPath != "" {
		dstRoot = inf.ResolvedPath
	}
	stage := replica.TempName(dstT.Canon(), dstRoot)
	committed := false
	defer func() {
		if !committed {
			dstT.RemoveAll(stage)
		}
	}()
	var paths []string
	for p := range srcSnap {
		if core.Under(p, dir) {
			paths = append(paths, p)
		}
	}
	sort.Slice(paths, func(i, j int) bool { return core.Compare(paths[i], paths[j], false) < 0 })
	stagedPath := func(p string) string {
		if p == dir {
			return stage
		}
		rel := p
		if dir != "" {
			rel = strings.TrimPrefix(p, dir+"/")
		}
		if s.IgnoreCase && !s.Latin1 {
			rel = core.ComposePath(rel)
		}
		return filepath.Join(stage, filepath.FromSlash(rel))
	}
	for _, p := range paths {
		inf := srcSnap[p]
		sa, da := srcT.Abs(p), stagedPath(p)
		var err error
		switch inf.Typ {
		case core.Dir:
			_, err = dstT.Mkdir(da, 0o777)
		case core.File:
			_, err = prop.CopyFile(srcT, dstT, sa, da, inf, s.Prop, nil)
		case core.Symlink:
			_, err = prop.MkSymlink(dstT, da, inf.Link, s.Prop, nil)
		}
		if err != nil {
			return fmt.Errorf("%s: %w", p, err)
		}
	}
	// Apply directory properties deepest-first after all data is present.
	// A read-only source directory must not prevent staging its children.
	for i := len(paths) - 1; i >= 0; i-- {
		p := paths[i]
		if srcSnap[p].Typ != core.Dir {
			continue
		}
		options := *s.Prop
		options.PS.Times = false
		if _, err := prop.MkDir(dstT, stagedPath(p), srcSnap[p], &options); err != nil {
			return err
		}
	}
	if err := prop.Verify(srcT, srcRoot, dir, srcSnap[dir], s.Prop.Scan); err != nil {
		return err
	}
	if err := prop.CommitReplacement(dstT, stage, dstRoot, dstSnap[dstDir]); err != nil {
		return err
	}
	committed = true
	if err := stashCurrent(s, dstT, dstRoot, dstDir); err != nil {
		return err
	}
	if err := stashCurrent(s, srcT, srcRoot, dir); err != nil {
		return err
	}
	// The complete directory is now installed. Replace stale descendant
	// history and save actual post-rename metadata in one transaction.
	return arch.Tx(ctx, func(tx *sql.Tx) error {
		if err := arch.DeleteUnder(tx, srcSide, dir); err != nil {
			return err
		}
		if err := arch.DeleteUnder(tx, dstSide, dstDir); err != nil {
			return err
		}
		for _, p := range paths {
			inf := srcSnap[p]
			rel := strings.TrimPrefix(p, dir)
			if s.IgnoreCase && !s.Latin1 {
				rel = core.ComposePath(rel)
			}
			dp := dstDir + rel
			postAbs := filepath.Join(dstRoot, filepath.FromSlash(strings.TrimPrefix(rel, "/")))
			post, err := dstT.Lstat(postAbs)
			if err != nil {
				return err
			}
			post.Desc.Xattrs, post.XattrPolicy = inf.Desc.Xattrs, inf.XattrPolicy
			post.Desc = s.PS.StripIdentities(post.Desc)
			post.Pseudo = inf.Pseudo
			if err := arch.PutEntry(tx, entryFor(s, srcSide, p, inf, inf.Fp)); err != nil {
				return err
			}
			if err := arch.PutEntry(tx, entryFor(s, dstSide, dp, post, inf.Fp)); err != nil {
				return err
			}
		}
		return nil
	})
}

// report prints the reconcile listing (Unison text-UI format).
func report(w io.Writer, s *Settings, items []core.ReconItem) {
	synced := 0
	skipped := 0
	var bytesL, bytesR int64
	for _, it := range items {
		if it.Problem != "" {
			fmt.Fprintln(w, decisionLine(s, it))
			skipped++
			continue
		}
		if s.Silent && it.Direction != core.Conflict {
			continue
		}
		fmt.Fprintln(w, decisionLine(s, it))
		if it.Direction == core.Conflict {
			skipped++
		} else {
			synced++
		}
		_ = bytesL
		_ = bytesR
	}
	if !s.Silent {
		fmt.Fprintf(w, "\n%d items will be synced, %d skipped\n", synced, skipped)
	}
}

// statusWord renders the replica status column like Unison's listing.
func statusWord(rc core.ReplicaContent, dir core.Direction) string {
	if rc.Status == core.Unchanged {
		return ""
	}
	if rc.Status == core.MovedIn || rc.Status == core.MovedOut {
		if rc.Typ == core.Dir {
			return "rnmd dir"
		}
		return "renamed"
	}
	t := "file"
	switch rc.Typ {
	case core.Dir:
		t = "dir"
	case core.Symlink:
		t = "link"
	case core.Absent:
		t = "deleted"
	}
	switch rc.Status {
	case core.Created:
		return "new " + t
	case core.Deleted:
		return "deleted"
	case core.PropsChanged:
		return "props"
	case core.Modified:
		switch rc.Typ {
		case core.Dir:
			return "chgd dir"
		case core.Symlink:
			return "chgd lnk"
		case core.Absent, core.File:
			return "changed"
		default:
			return "changed"
		}
	}
	return t
}

// entryFor builds the archive row for one replica's scanned state. A synced
// file's time is recorded as Time.Synced exactly when times are being
// synchronized (props.ml:573-579, Time.override at props.ml:510-514).
func entryFor(s *Settings, rep int, p string, inf *scan.Info, fp core.Fingerprint) *state.Entry {
	e := &state.Entry{Replica: rep, Path: p, Typ: inf.Typ, Desc: inf.Desc, Link: inf.Link}
	e.Desc.TimeSynced = s.PS.Times && inf.Typ == core.File
	if inf.Typ == core.File {
		e.Fp = fp
		e.Pseudo = inf.Pseudo
		e.StampKind, e.StampVal = scan.StampFor(inf, &scan.Options{})
	}
	return e
}

func subpathsOrDefault(sp []string) []string {
	if len(sp) == 0 {
		return []string{""}
	}
	return sp
}

// hasArchiveBelow reports whether the archive records any path strictly below dir.
func hasArchiveBelow(arch map[string]*state.Entry, dir string, fold, latin1 bool) bool {
	for p := range arch {
		if p != dir && core.UnderFold(p, dir, fold, latin1) {
			return true
		}
	}
	return false
}
