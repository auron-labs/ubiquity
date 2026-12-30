// Package replica abstracts one replica root — a local directory or an
// ssh:// remote directory reached by spawning this binary's `-server`
// mode over OpenSSH pipes (C-XFER-2).
//
// The initiator keeps all smarts (scan-driving, reconcile, archive);
// the remote side is a thin filesystem-access layer speaking the gob
// protocol in wire.go. This is a NEW wire protocol — no legacy
// Unison protocol compatibility.
package replica

import (
	"context"
	"crypto/rand"
	"fmt"
	"hash/fnv"
	"io"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"unicode/utf8"

	"github.com/aaronflorey/unison-rs/internal/core"
	"github.com/aaronflorey/unison-rs/internal/scan"
	"github.com/aaronflorey/unison-rs/internal/xattr"
)

type RootKind int

const (
	LocalKind RootKind = iota // plain path or file:// URI
	SSHKind                   // ssh://[user@]host[:port][/path]
)

// Root is a parsed replica root (clroot.ml analogue).
type Root struct {
	Kind  RootKind
	Raw   string // as given on the command line / profile
	Canon string // canonical form: archive key + display + root-spec matching
	// SSH only:
	Host string
	User string
	Port string
	// Path is the absolute local path for LocalKind. For SSHKind it is the
	// path as written: absolute, or relative to the home directory on the
	// host ("" is the home directory itself). A connected SSH target
	// reports the server's canonical absolute path instead.
	Path string
}

// authority is the ssh://[user@]host[:port] part of an SSH root.
func (r Root) authority() string {
	var b strings.Builder
	b.WriteString("ssh://")
	if r.User != "" {
		b.WriteString(r.User + "@")
	}
	if strings.Contains(r.Host, ":") {
		b.WriteString("[" + r.Host + "]")
	} else {
		b.WriteString(r.Host)
	}
	if r.Port != "" {
		b.WriteString(":" + r.Port)
	}
	return b.String()
}

// LegacyArchiveRoot names the absolute path on r's host the way archives did
// before host-qualified names: the path itself, or an SSH authority followed
// by it.
func (r Root) LegacyArchiveRoot(path string) string {
	if r.Kind == SSHKind {
		return r.authority() + path
	}
	return path
}

// ParseRoot parses a root spec into a structured Root. Local paths are
// canonicalized to absolute symlink-resolved form; ssh:// URIs keep
// their canonical URI form (ssh://[user@]host[:port][/path]).
// socket:// is rejected (out of scope, C-CLI-7).
func ParseRoot(s string) (Root, error) {
	if strings.HasPrefix(s, "socket://") {
		return Root{}, fmt.Errorf("socket:// roots are not supported (out of scope): %s", s)
	}
	if strings.HasPrefix(s, "ssh://") {
		return parseSSHRoot(s)
	}
	p := s
	if strings.HasPrefix(s, "file://") {
		// clroot.ml:251-256: file://h/p -> "//h/p"; file:///p -> "p"
		// (relative); file://h -> "//h/".
		rest := s[len("file://"):]
		switch i := strings.Index(rest, "/"); {
		case i < 0:
			p = "//" + rest + "/"
		case rest[:i] == "":
			p = rest[i+1:]
		default:
			p = "//" + rest
		}
	}
	abs, err := CanonicalRootPath(p)
	if err != nil {
		return Root{}, err
	}
	return Root{Kind: LocalKind, Raw: s, Canon: abs, Path: abs}, nil
}

func parseSSHRoot(s string) (Root, error) {
	u, err := url.Parse(s)
	if err != nil {
		return Root{}, fmt.Errorf("bad ssh root %q: %w", s, err)
	}
	if u.Hostname() == "" {
		return Root{}, fmt.Errorf("bad ssh root %q: missing host", s)
	}
	path := u.EscapedPath()
	if p, err := url.PathUnescape(path); err == nil {
		path = p
	}
	// clroot.ml parseUri: the slash after the host only separates it from
	// the path, so ssh://host/dir is relative to the home directory on the
	// host, ssh://host//dir is absolute and ssh://host is the home directory.
	root := Root{Kind: SSHKind, Raw: s, Host: u.Hostname(), User: u.User.Username(), Port: u.Port(), Path: strings.TrimPrefix(path, "/")}
	root.Canon = root.authority()
	if root.Path != "" {
		root.Canon += "/" + root.Path
	}
	return root, nil
}

// PropOpts are the metadata-propagation settings used by SetProps
// (prop.Options subset that must cross the wire).
type PropOpts struct {
	Xattrs    xattr.Options
	PS        core.PropsSync
	DontChmod bool
}

// Target abstracts every filesystem operation scan/prop perform on one
// replica root, so the same orchestration drives a local directory or
// a remote replica over SSH.
type Target interface {
	// Root describes the replica; its Kind is the one locality test.
	Root() Root
	// CentralBackupDirectory resolves the directory on the filesystem's host.
	CentralBackupDirectory(BackupOptions) (string, error)
	// WriteTestFile edits fixture contents in place, retaining inode/mode.
	// It may leave partial test data on failure; propagation uses WriteTemp.
	WriteTestFile(abs string, data io.Reader) error
	// DumpArchive writes private diagnostic metadata in stateDir locally,
	// or in the SSH server's own UNISON directory on a remote replica.
	DumpArchive(stateDir, name string, data io.Reader) error
	// Backup keeps a copy of abs (root-relative path) before it is replaced.
	Backup(path, abs string, o BackupOptions) error
	// Abs joins a root-relative '/'-separated path to the absolute
	// path form valid on that replica.
	Abs(rel string) string
	// Tree scans the replica restricted to subpaths, returning per-path
	// Info, per-path scan errors, and fatal error (scan.Tree analogue;
	// for SSH the walk runs server-side).
	// TreeAt verifies an explicitly followed physical subtree.
	TreeAt(abs string, opt *scan.Options) (map[string]*scan.Info, map[string]error, error)
	Tree(subpaths []string, opt *scan.Options) (map[string]*scan.Info, map[string]error, error)
	// Lstat stats one absolute path. A missing path yields an error for
	// which os.IsNotExist reports true.
	Lstat(abs string) (*scan.Info, error)
	ReadXattrs(abs string, policy xattr.Specs) (string, error)
	Fingerprint(abs string) (core.Fingerprint, error)
	FingerprintPrefix(abs string, length int64) (core.Fingerprint, error)
	ReadFileAt(abs string, offset int64) (io.ReadCloser, error)
	// WriteTemp streams data into a fresh temp file in dstAbs's
	// directory (".unison.<name>.<hash>.unison.tmp") and returns the
	// temp path.
	WriteTemp(dstAbs string, data io.Reader) (string, error)
	// WritePartial retains interrupted data at PartialName for a later process.
	WritePartial(dstAbs string, offset int64, data io.Reader) error
	// Rename atomically replaces dst with tmp.
	Rename(tmp, dst string) error
	// RemoveTmp removes a leftover temp file; missing is not an error.
	RemoveTmp(tmp string) error
	// Mkdir creates abs (recursively) with the given mode and returns
	// its post-create Info.
	Mkdir(abs string, mode os.FileMode) (*scan.Info, error)
	Symlink(abs, target string) error
	// RemoveAll deletes abs recursively (unwritable entries get
	// chmod'd first — os.ml delete).
	RemoveAll(abs string) error
	// SetProps applies the synced subset of src's props to abs and
	// returns the post-change Info (Props.set semantics).
	SetProps(abs string, src core.Props, o *PropOpts) (*scan.Info, error)
	// TempCleanup removes stale .unison.*.unison.tmp files under the
	// root (os.ml:125-155).
	TempCleanup()
	// Flush writes everything changed at the root-relative paths to disk.
	Flush(paths []string) error
	// BootID changes when the replica's host restarts, which loses changes
	// that were not flushed; "" if unknown.
	BootID() string
	// Close releases resources (kills the SSH subprocess).
	Close() error
}

func ArchiveRootName(host, path string) string { return "//" + host + "/" + path }

func ArchiveRoot(t Target, clientHost string) string {
	if remote, ok := t.(*SSH); ok {
		return remote.archiveRoot
	}
	return ArchiveRootName(clientHost, t.Abs(""))
}

// SSHOptions are the resolved preferences for spawning a remote server.
type SSHOptions struct {
	SSHCmd    string // `sshcmd` (default "ssh")
	SSHArgs   string // `sshargs` — space-separated, with backslash escapes
	ServerCmd string // `servercmd` — remote executable name/path;
	// the client appends " -server". Default: this program's own bare name.
	AddVersionNo bool // append the client application's X.Y version to the executable
}

// Open resolves a parsed Root to a Target: Local for plain paths,
// SSH for ssh:// (spawning `ssh host <exe> -server`).
func Open(ctx context.Context, r Root, o SSHOptions) (Target, error) {
	switch r.Kind {
	case LocalKind:
		return &Local{RootPath: r.Path}, nil
	case SSHKind:
		return dialSSH(ctx, r, o)
	}
	return nil, fmt.Errorf("unknown root kind for %q", r.Raw)
}

func IsLocal(t Target) bool { return t.Root().Kind == LocalKind }

// tempInfix is the ".<hash>." fragment identifying temps owned by one
// replica pairing — upstream embeds the replica's archive hash
// (os.ml:50, update.ml:251); this port uses FNV of the canonical root
// (D-8). TempCleanup deletes only names carrying this infix so foreign
// instances' temps survive.
func tempInfix(t Target) string {
	h := fnv.New64a()
	h.Write([]byte(t.Root().Canon))
	return fmt.Sprintf(".%x.", h.Sum64())
}

// TempName mirrors Os.tempPath: a fresh temp name in abs's directory
// (name truncated) that t's TempCleanup recognizes.
func TempName(t Target, abs string) string {
	return filepath.Join(filepath.Dir(abs), core.TempPrefix+tempBase(abs)+tempInfix(t)+rand.Text()+core.TempSuffix)
}

// PartialName is stable across restarts; ordinary staging names remain fresh.
func PartialName(t Target, abs string) string {
	hash := fnv.New64a()
	hash.Write([]byte(abs))
	return filepath.Join(filepath.Dir(abs), fmt.Sprintf("%s%s%s%x%s", core.TempPrefix, tempBase(abs), tempInfix(t), hash.Sum64(), core.TempSuffix))
}

func tempBase(abs string) string {
	name := filepath.Base(abs)
	if len(name) > 120 {
		limit := 120
		if utf8.ValidString(name) {
			for !utf8.RuneStart(name[limit]) {
				limit--
			}
		}
		name = name[:limit]
	}
	return name
}
