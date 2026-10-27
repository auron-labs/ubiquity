// Package replica abstracts one replica root — a local directory or an
// ssh:// remote directory reached by spawning this binary's `-server`
// mode over OpenSSH pipes (plan §6 SSH slice; C-XFER-2).
//
// The initiator keeps all smarts (scan-driving, reconcile, archive);
// the remote side is a thin filesystem-access layer speaking
// newline-delimited JSON. This is a NEW wire protocol — no legacy
// Unison protocol compatibility (plan scope).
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

// RootKind is the transport class of a root.
type RootKind int

const (
	LocalKind RootKind = iota // plain path or file:// URI
	SSHKind                   // ssh://[user@]host[:port]/path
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
	// Path is the absolute path: local path for LocalKind, remote
	// absolute path for SSHKind.
	Path string
}

// ParseRoot parses a root spec into a structured Root. Local paths are
// canonicalized to absolute symlink-resolved form; ssh:// URIs keep
// their canonical URI form (ssh://[user@]host[:port]/abs/path).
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
		return Root{}, fmt.Errorf("bad ssh root %q: %v", s, err)
	}
	if u.Hostname() == "" {
		return Root{}, fmt.Errorf("bad ssh root %q: missing host", s)
	}
	user := u.User.Username()
	host := u.Hostname()
	port := u.Port()
	path := u.EscapedPath()
	if p, err := url.PathUnescape(path); err == nil {
		path = p
	}
	// ssh://host/path denotes the ABSOLUTE remote path /path (this port
	// does not implement upstream's home-relative shorthand; the
	// upstream absolute form ssh://host//path is also accepted and
	// normalized — see docs/CONTRACTS.md C-XFER-2).
	if strings.HasPrefix(path, "//") {
		path = path[1:]
	}
	if path == "" {
		path = "/"
	}
	// Canonical display: ssh://[user@]host[:port]/path
	var b strings.Builder
	b.WriteString("ssh://")
	if user != "" {
		b.WriteString(user)
		b.WriteString("@")
	}
	if strings.Contains(host, ":") {
		b.WriteString("[" + host + "]")
	} else {
		b.WriteString(host)
	}
	if port != "" {
		b.WriteString(":" + port)
	}
	b.WriteString(path)
	return Root{Kind: SSHKind, Raw: s, Canon: b.String(), Host: host, User: user, Port: port, Path: path}, nil
}

// PropOpts are the metadata-propagation settings used by SetProps
// (prop.Options subset that must cross the wire).
type PropOpts struct {
	Xattrs    xattr.Options
	PS        scan.PropsSync
	DontChmod bool
}

// Target abstracts every filesystem operation scan/prop perform on one
// replica root, so the same orchestration drives a local directory or
// a remote replica over SSH.
type Target interface {
	// CentralBackupDirectory resolves the directory on the filesystem's host.
	CentralBackupDirectory(BackupOptions) (string, error)
	// WriteTestFile edits fixture contents in place, retaining inode/mode.
	// It may leave partial test data on failure; propagation uses WriteTemp.
	WriteTestFile(abs string, data io.Reader) error
	// DumpArchive writes private diagnostic metadata in stateDir locally,
	// or in the SSH server's own UNISON directory on a remote replica.
	DumpArchive(stateDir, name string, data io.Reader) error
	Backup(root, path, abs string, o BackupOptions) error
	// Canon returns the canonical root string (display/archives).
	Canon() string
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
	// Fingerprint returns the content digest of a file.
	Fingerprint(abs string) (core.Fingerprint, error)
	FingerprintPrefix(abs string, length int64) (core.Fingerprint, error)
	// ReadFile opens a file's contents for streaming reads.
	ReadFile(abs string) (io.ReadCloser, error)
	ReadFileAt(abs string, offset int64) (io.ReadCloser, error)
	// WriteTemp streams data into a fresh temp file in dstAbs's
	// directory (".unison.<name>.<hash>.unison.tmp") and returns the
	// temp path.
	WriteTemp(dstAbs string, data io.Reader) (string, error)
	// WritePartial retains interrupted data at PartialName for a later process.
	WritePartial(dstAbs string, offset int64, data io.Reader) (string, error)
	// Rename atomically replaces dst with tmp.
	Rename(tmp, dst string) error
	// RemoveTmp removes a leftover temp file; missing is not an error.
	RemoveTmp(tmp string) error
	// Mkdir creates abs (recursively) with the given mode and returns
	// its post-create Info.
	Mkdir(abs string, mode os.FileMode) (*scan.Info, error)
	// Symlink creates a symlink at abs pointing to target.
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
	// Close releases resources (kills the SSH subprocess).
	Close() error
}

func CanonicalHostName() string {
	if host, ok := os.LookupEnv("UNISONLOCALHOSTNAME"); ok {
		return host
	}
	host, _ := os.Hostname()
	return host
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
	// the client appends " -server". Default: this executable.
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

// IsLocal reports whether t is a local-directory target (used to keep
// the rsync fast path restricted to local↔local copies).
func IsLocal(t Target) bool {
	_, ok := t.(*Local)
	return ok
}

// TempInfix is the ".<hash>." fragment identifying temps owned by one
// replica pairing — upstream embeds the replica's archive hash
// (os.ml:50, update.ml:251); this port uses FNV of the canonical root
// (D-8). TempCleanup deletes only names carrying this infix so foreign
// instances' temps survive.
func TempInfix(scope string) string {
	h := fnv.New64a()
	h.Write([]byte(scope))
	return fmt.Sprintf(".%x.", h.Sum64())
}

// TempName mirrors Os.tempPath: ".unison.<name><infix>unison.tmp" in
// the same directory (name truncated).
func TempName(scope, abs string) string {
	dir := filepath.Dir(abs)
	name := tempBase(abs)
	return filepath.Join(dir, fmt.Sprintf(".unison.%s%s%s.unison.tmp",
		name, TempInfix(scope), rand.Text()))
}

// PartialName is stable across restarts; ordinary staging names remain fresh.
func PartialName(scope, abs string) string {
	name := tempBase(abs)
	hash := fnv.New64a()
	hash.Write([]byte(abs))
	return filepath.Join(filepath.Dir(abs), fmt.Sprintf(".unison.%s%s%x.unison.tmp", name, TempInfix(scope), hash.Sum64()))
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
