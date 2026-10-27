// Code generated from Pkl module `unison_rs.Profile`. DO NOT EDIT.
package prefs

import (
	"context"

	"github.com/aaronflorey/unison-rs/internal/prefs/tristate"
	"github.com/apple/pkl-go/pkl"
)

// unison-rs profile configuration.
//
// This schema replaces Unison `.prf` profile files. Property names that match
// an original Unison preference keep that preference's exact lowercase
// spelling where Pkl identifiers allow it (preferences containing '-' or
// camelCase are mapped as documented in docs/CONTRACTS.md), so `key = value`
// lines in a `.prf` map nearly 1:1 to `key = value` here. New preferences
// (no Unison equivalent) use camelCase and are intentional differences.
//
// CLI-only Unison preferences (-server, -socket, -doc, -ui, -version,
// -selftest, -testserver, -i, -dumparchives, -prefsman, -prefsdocs, -listen,
// -source/-include) are handled by the flag layer and are not
// part of this schema. Internal pseudo-preferences are likewise omitted.
type Profile struct {
	// Roots to synchronize: at most two (local paths or ssh:// URIs),
	// mirroring `root =` lines and positional CLI arguments.
	Roots []string `pkl:"roots"`

	// Restrict synchronization to these relative subdirectories
	// (`path =` preference; may be repeated). Literal paths, not patterns.
	Path []string `pkl:"path"`

	// Map a canonical root to a display alias (`name -> alias`).
	Rootalias []string `pkl:"rootalias"`

	// Refuse to synchronize paths matching these PATHSPEC patterns.
	Ignore []string `pkl:"ignore"`

	// Rules maintained by the text UI. Kept separate so saving a rule preserves
	// user-written ignore expressions. Reserved byte strings use ~unison-bytes:.
	InteractiveIgnore []string `pkl:"interactiveIgnore"`

	// Destination profile for new preferences; empty uses the selected profile.
	Addprefsto string `pkl:"addprefsto"`

	// Re-include paths that `ignore` would exclude.
	Ignorenot []string `pkl:"ignorenot"`

	// Follow symlinks matching these patterns, syncing their targets.
	Follow []string `pkl:"follow"`

	// Treat matching directories as immutable (children assumed unchanged).
	Immutable []string `pkl:"immutable"`

	// Re-include directories that `immutable` would cover.
	Immutablenot []string `pkl:"immutablenot"`

	// Directories whose contents must sync atomically or conflict.
	Atomic []string `pkl:"atomic"`

	// Choose this replica's version for conflicting changes
	// ("", a root spec, or "newer"/"older").
	Prefer string `pkl:"prefer"`

	// Force ALL changes to flow from this replica ("" = none;
	// accepts same root specs as prefer).
	Force string `pkl:"force"`

	// Per-path conflict preference: PATHSPEC -> root spec.
	Preferpartial []string `pkl:"preferpartial"`

	// Per-path forced direction: PATHSPEC -> root spec.
	Forcepartial []string `pkl:"forcepartial"`

	// Refuse deletions on these root specs (any non-empty = applies to roots
	// whose spec matches; "true" applies to both).
	Nodeletion []string `pkl:"nodeletion"`

	// Refuse updates to existing files on these root specs.
	Noupdate []string `pkl:"noupdate"`

	// Refuse creation of new files on these root specs.
	Nocreation []string `pkl:"nocreation"`

	// Per-path variants: PATHSPEC -> root spec.
	Nodeletionpartial []string `pkl:"nodeletionpartial"`

	Noupdatepartial []string `pkl:"noupdatepartial"`

	Nocreationpartial []string `pkl:"nocreationpartial"`

	// Prevent transfer of files bigger than this many KiB (-1 = unlimited;
	// Unison compares size >= maxsizethreshold * 1000 bytes).
	Maxsizethreshold int `pkl:"maxsizethreshold"`

	// Ask about whole-replica/subtree deletes (Unison default: true).
	Confirmbigdel bool `pkl:"confirmbigdel"`

	// Fast update detection: "default" resolves to true.
	Fastcheck tristate.TriState `pkl:"fastcheck"`

	// UNSAFE: identify newly discovered files by path and length without hashing.
	// Same-size differing creations can be treated as equal. Default is false.
	FastercheckUNSAFE bool `pkl:"fastercheckUNSAFE"`

	// Identify upper/lowercase filenames: "default" resolves per platform.
	Ignorecase tristate.TriState `pkl:"ignorecase"`

	// Unicode case normalization: "default" = true; false compares Latin-1 bytes.
	Unicode tristate.TriState `pkl:"unicode"`

	// Ignore inode numbers during fast update detection.
	Ignoreinodenumbers bool `pkl:"ignoreinodenumbers"`

	// Ignore existing archives (first-sync behavior).
	Ignorearchives bool `pkl:"ignorearchives"`

	// Ignore lock files left by a crashed run.
	Ignorelocks bool `pkl:"ignorelocks"`

	// Show archive file names on startup.
	Showarchive bool `pkl:"showarchive"`

	// Abort if any of these paths do not exist (mount-point guard).
	Mountpoint []string `pkl:"mountpoint"`

	// Use external filesystem monitor for update detection (Unison `watch`).
	Watch bool `pkl:"watch"`

	// Enable experimental move detection (Unison `moves-experimental`).
	MovesExperimental bool `pkl:"movesExperimental"`

	// Abort a single transfer after this many errors.
	Maxerrors int `pkl:"maxerrors"`

	// Synchronize modification times (files only).
	Times bool `pkl:"times"`

	// Synchronize owner (uid).
	Owner bool `pkl:"owner"`

	// Synchronize group (gid).
	Group bool `pkl:"group"`

	// Mask of permission bits to synchronize (Unison default: rwx + sticky).
	Perms int `pkl:"perms"`

	// Never chmod (skip permission propagation entirely).
	Dontchmod bool `pkl:"dontchmod"`

	// Compare/set uids/gids numerically rather than by name.
	Numericids bool `pkl:"numericids"`

	// Synchronize extended attributes.
	Xattrs bool `pkl:"xattrs"`

	// Synchronize ACLs.
	Acl bool `pkl:"acl"`

	// Synchronize symlinks ("default" = true on POSIX).
	Links tristate.TriState `pkl:"links"`

	// Synchronize macOS resource forks (no-op elsewhere).
	Rsrc tristate.TriState `pkl:"rsrc"`

	// FAT filesystem quirks for this replica pair (`fat`).
	Fat bool `pkl:"fat"`

	// Exclude matching attribute names (not filesystem paths).
	Xattrignore []string `pkl:"xattrignore"`

	// Re-include attribute names excluded by xattrignore.
	Xattrignorenot []string `pkl:"xattrignorenot"`

	// Use the rsync transfer mode for file data.
	Rsync bool `pkl:"rsync"`

	// Command used for full-file copy fallback (Unison default
	// "rsync --partial --inplace --compress").
	Copyprog string `pkl:"copyprog"`

	// Command used for resuming partial transfers
	// ("rsync --partial --append-verify --compress").
	Copyprogrest string `pkl:"copyprogrest"`

	// File size in KiB above which block transfer (not whole copy) is used
	// (-1 = off, 0 = always copy).
	Copythreshold int `pkl:"copythreshold"`

	// Parallel copy-program invocations bound.
	Copymax int `pkl:"copymax"`

	// Optimize transfers using local copies.
	Xferbycopying bool `pkl:"xferbycopying"`

	// Maximum concurrent transfer threads (0 = 1000 streaming / 20 not).
	Maxthreads int `pkl:"maxthreads"`

	// Keep copies of files overwritten during conflict sync.
	Copyonconflict bool `pkl:"copyonconflict"`

	// Diff command for `diff` display ("diff -u OLDER NEWER").
	Diff string `pkl:"diff"`

	// Where backups go: "central" (backupdir) or "local" (in replica).
	Backuploc string `pkl:"backuploc"`

	// Prefix for backup names; $VERSION is replaced by the generation number.
	Backupprefix string `pkl:"backupprefix"`

	// Suffix for backup names.
	Backupsuffix string `pkl:"backupsuffix"`

	// Back up all changed files (implies `backup = Name *`).
	Backups bool `pkl:"backups"`

	// PATHSPEC patterns selecting files to back up.
	Backup []string `pkl:"backup"`

	// PATHSPEC patterns excluded from backup.
	Backupnot []string `pkl:"backupnot"`

	// PATHSPEC patterns to back up the CURRENT (pre-sync) version of.
	Backupcurr []string `pkl:"backupcurr"`

	// PATHSPEC patterns excluded from backupcurr.
	Backupcurrnot []string `pkl:"backupcurrnot"`

	// Max backup versions kept per file.
	Maxbackups int `pkl:"maxbackups"`

	// Central backup directory ("" = UNISONBACKUPDIR env or ~/.unison/backup).
	Backupdir string `pkl:"backupdir"`

	// Path to the ssh executable.
	Sshcmd string `pkl:"sshcmd"`

	// Extra arguments passed to ssh.
	Sshargs string `pkl:"sshargs"`

	// Name/path of this executable on the remote server.
	Servercmd string `pkl:"servercmd"`

	// Append the version number to the remote server command.
	Addversionno bool `pkl:"addversionno"`

	// Stream file contents (vs store-and-forward) where possible.
	Stream bool `pkl:"stream"`

	// Half-duplex remote communication (for very old links).
	Halfduplex bool `pkl:"halfduplex"`

	// Kill the remote server when done (vs leaving it for reuse).
	Killserver bool `pkl:"killserver"`

	// Canonical client host name used for archive identity. The loader supplies
	// UNISONLOCALHOSTNAME or gethostname(); an explicit value overrides it.
	ClientHostName string `pkl:"clientHostName"`

	// Automatically accept default (non-conflicting) actions.
	Auto bool `pkl:"auto"`

	// Batch mode: ask no questions at all.
	Batch bool `pkl:"batch"`

	// Print nothing except error messages (implies batch+terse+dumbtty).
	Silent bool `pkl:"silent"`

	// Print status summaries only.
	Terse bool `pkl:"terse"`

	// Do not change terminal settings (emits plain output).
	// "default" resolves from $EMACS.
	Dumbtty tristate.TriState `pkl:"dumbtty"`

	// Use colors in the text UI ("default" = when terminal supports it).
	Color tristate.TriState `pkl:"color"`

	// Suppress the "contacting server" startup message.
	Contactquietly bool `pkl:"contactquietly"`

	// Label shown in place of a root in listings.
	Label string `pkl:"label"`

	// Key for marking the conflict-resolution preference line.
	Key string `pkl:"key"`

	// Number of display lines in interactive listings.
	Height int `pkl:"height"`

	// Sort changed items by size instead of name.
	Sortbysize bool `pkl:"sortbysize"`

	// Sort new files first in listings.
	Sortnewfirst bool `pkl:"sortnewfirst"`

	// PATHSPEC patterns sorted first in interactive listings.
	Sortfirst []string `pkl:"sortfirst"`

	// PATHSPEC patterns sorted last in interactive listings.
	Sortlast []string `pkl:"sortlast"`

	// Confirm before committing merge results (ignored in batch mode).
	Confirmmerge bool `pkl:"confirmmerge"`

	// Retain temporary merge inputs and outputs for diagnosis.
	Keeptempfilesaftermerge bool `pkl:"keeptempfilesaftermerge"`

	// Merge commands: PATHSPEC -> shell command template.
	Merge []string `pkl:"merge"`

	// Enable action logging (Unison default: on).
	Log bool `pkl:"log"`

	// Log file name (relative to the Unison state dir).
	Logfile string `pkl:"logfile"`

	// Debug modules to enable (e.g. ["all"], ["recon"]).
	Debug []string `pkl:"debug"`

	// Print timing in debug output.
	Debugtimes bool `pkl:"debugtimes"`

	// Print garbage-collection/perf timers.
	Timers bool `pkl:"timers"`

	// Repeat synchronization: "" (once), "watch", "watch+N", or "N" seconds.
	// Any non-empty value (or `daemon = true`) selects foreground daemon
	// mode: an immediate sync, then serialized runs triggered by watcher
	// notifications and/or the poll interval.
	Repeat string `pkl:"repeat"`

	// Run as a foreground daemon (systemd/launchd style — no forking):
	// serialized sync runs driven by filesystem notifications, the
	// `repeat` poll interval, and the `watchScanInterval` safety rescan.
	// NEW preference (no Unison equivalent).
	Daemon bool `pkl:"daemon"`

	// Re-run failed paths this many times per cycle in repeat mode.
	Retry int `pkl:"retry"`

	// Filesystem watch backend for daemon mode.
	// NEW preference (no Unison equivalent): "fsnotify" needs no extra
	// software; "watchman" uses the installed watchman CLI and reports an
	// actionable startup error when unavailable; "none" disables watchers
	// entirely (polling only).
	WatchBackend string `pkl:"watchBackend"`

	// Seconds between periodic full scans while watching (0 = startup only).
	// Events only ever schedule scans; they never authorize copies.
	WatchScanInterval int `pkl:"watchScanInterval"`
}

// LoadFromPath loads the pkl module at the given path and evaluates it into a Profile
func LoadFromPath(ctx context.Context, path string) (ret Profile, err error) {
	evaluator, err := pkl.NewEvaluator(ctx, pkl.PreconfiguredOptions)
	if err != nil {
		return ret, err
	}
	defer func() {
		cerr := evaluator.Close()
		if err == nil {
			err = cerr
		}
	}()
	ret, err = Load(ctx, evaluator, pkl.FileSource(path))
	return ret, err
}

// Load loads the pkl module at the given source and evaluates it with the given evaluator into a Profile
func Load(ctx context.Context, evaluator pkl.Evaluator, source *pkl.ModuleSource) (Profile, error) {
	var ret Profile
	err := evaluator.EvaluateModule(ctx, source, &ret)
	return ret, err
}
