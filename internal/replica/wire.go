package replica

import (
	"errors"
	"io/fs"
	"os"
	"syscall"

	"github.com/aaronflorey/unison-rs/internal/core"
	"github.com/aaronflorey/unison-rs/internal/pred"
	"github.com/aaronflorey/unison-rs/internal/scan"
	"github.com/aaronflorey/unison-rs/internal/xattr"
)

// Wire protocol for `unison -server` over SSH: an encoding/gob stream on
// stdin/stdout. The initiator sends WireRequest values; the server replies
// with WireResponse values carrying the same ID. Ping comes first and fixes
// the served root for the rest of the connection.
//
// Op names match the Target methods. OpReadFile replies with data frames
// until one has More unset. The write ops (OpWriteTemp, OpWritePartial,
// OpWriteTestFile, OpDumpArchive) send a header request followed by
// {ID, Data, More: true} frames and a final {ID} frame, or {ID, Abort: true}
// when the source fails; one response follows. Data frames carry at most
// WireChunk bytes.
const (
	OpPing              = "ping"
	OpQuit              = "quit"
	OpTree              = "tree"
	OpTreeAt            = "treeAt"
	OpLstat             = "lstat"
	OpReadXattrs        = "readXattrs"
	OpFingerprint       = "fingerprint"
	OpFingerprintPrefix = "fingerprintPrefix"
	OpReadFile          = "readFile"
	OpWriteTemp         = "writeTemp"
	OpWritePartial      = "writePartial"
	OpWriteTestFile     = "writeTestFile"
	OpDumpArchive       = "dumpArchive"
	OpRename            = "rename"
	OpRemoveTmp         = "removeTmp"
	OpMkdir             = "mkdir"
	OpSymlink           = "symlink"
	OpRemoveAll         = "removeAll"
	OpSetProps          = "setProps"
	OpBackup            = "backup"
	OpBackupDirectory   = "backupDirectory"
	OpTempCleanup       = "tempCleanup"
)

const WireChunk = 256 * 1024

const ProtocolVersion = "unison-rs/0.14.0"

// WireRequest is the union of all op parameters; only fields relevant
// to Op are populated. Decode each frame into a fresh value: gob leaves
// fields that the sender omitted (zero values) untouched.
type WireRequest struct {
	ID       int
	Op       string
	Version  string // ping
	Root     string // ping: root path to serve
	Scope    string // ping: the client's canonical root, which scopes temp names
	Path     string // the absolute path the op acts on; rename source
	Dst      string // rename destination
	Name     string // backup: root-relative path; dumpArchive: file name
	Target   string // symlink target text
	Subpaths []string
	Scan     WireScanOpts
	Mode     uint32
	Props    core.Props
	PropOpts WirePropOpts
	Xattrs   xattr.Specs
	Backup   BackupOptions
	Offset   int64 // readFile/writePartial offset; fingerprintPrefix length
	Data     []byte
	More     bool
	Abort    bool
}

// WireResponse is a reply frame.
type WireResponse struct {
	ID     int
	OK     bool
	Err    string
	Code   string // ENOENT/EACCES/EXDEV when detectable
	Result WireResult
}

// WireResult carries any op's result fields.
type WireResult struct {
	Version     string
	ArchiveRoot string
	RootPath    string
	Directory   string
	Xattrs      string
	Infos       map[string]*scan.Info
	Errs        map[string]string
	Info        *scan.Info
	Fp          core.Fingerprint
	Tmp         string
	Data        []byte
	More        bool
}

// WireScanOpts carries scan.Options. Matchers are not serializable, so the
// raw PATHSPEC strings travel and are recompiled server-side.
type WireScanOpts struct {
	Xattrs             xattr.Specs
	PS                 core.PropsSync
	Case               core.CaseMode
	AllowMissingRoot   bool
	IgnoreInodeNumbers bool
	LinksOff           bool
	PathPrefix         string
	Ignore             []string
	IgnoreNot          []string
	Follow             []string
}

// WirePropOpts carries PropOpts; the xattr matchers are recompiled server-side.
type WirePropOpts struct {
	Xattrs    xattr.Specs
	PS        core.PropsSync
	DontChmod bool
}

func ScanOptsToWire(o *scan.Options) WireScanOpts {
	if o == nil {
		return WireScanOpts{}
	}
	return WireScanOpts{
		Xattrs:             o.Xattrs.Specs,
		PS:                 o.PS,
		Case:               o.Case,
		AllowMissingRoot:   o.AllowMissingRoot,
		IgnoreInodeNumbers: o.IgnoreInodeNumbers,
		LinksOff:           o.LinksOff,
		PathPrefix:         o.PathPrefix,
		Ignore:             o.IgnoreSpecs,
		IgnoreNot:          o.IgnoreNotSpecs,
		Follow:             o.FollowSpecs,
	}
}

func ScanOptsFromWire(w WireScanOpts) (*scan.Options, error) {
	o := &scan.Options{
		PS:                 w.PS,
		Case:               w.Case,
		AllowMissingRoot:   w.AllowMissingRoot,
		IgnoreInodeNumbers: w.IgnoreInodeNumbers,
		LinksOff:           w.LinksOff,
		PathPrefix:         w.PathPrefix,
		IgnoreSpecs:        w.Ignore,
		IgnoreNotSpecs:     w.IgnoreNot,
		FollowSpecs:        w.Follow,
	}
	var err error
	if o.Xattrs, err = xattr.Compile(w.Xattrs); err != nil {
		return nil, err
	}
	if o.Ignore, err = pred.NewMatcher(w.Ignore, o.Case); err != nil {
		return nil, err
	}
	if o.IgnoreNot, err = pred.NewMatcher(w.IgnoreNot, o.Case); err != nil {
		return nil, err
	}
	if o.Follow, err = pred.NewMatcher(w.Follow, o.Case); err != nil {
		return nil, err
	}
	return o, nil
}

func PropOptsToWire(o *PropOpts) WirePropOpts {
	return WirePropOpts{Xattrs: o.Xattrs.Specs, PS: o.PS, DontChmod: o.DontChmod}
}

func PropOptsFromWire(w WirePropOpts) (*PropOpts, error) {
	attrs, err := xattr.Compile(w.Xattrs)
	if err != nil {
		return nil, err
	}
	return &PropOpts{Xattrs: attrs, PS: w.PS, DontChmod: w.DontChmod}, nil
}

// wireError converts a failed response into an error; ENOENT/EACCES
// codes map to wrapped fs.ErrNotExist/fs.ErrPermission so os.IsNotExist
// and friends keep working.
func wireError(r *WireResponse) error {
	msg := r.Err
	if msg == "" {
		msg = "remote operation failed"
	}
	switch r.Code {
	case "ENOENT":
		return &os.PathError{Op: "remote", Path: msg, Err: os.ErrNotExist}
	case "EACCES":
		return &os.PathError{Op: "remote", Path: msg, Err: os.ErrPermission}
	case "EXDEV":
		return &os.PathError{Op: "remote", Path: msg, Err: syscall.EXDEV}
	default:
		return errors.New(msg)
	}
}

// WireErrCode maps a local error to a wire code.
func WireErrCode(err error) string {
	switch {
	case errors.Is(err, syscall.EXDEV):
		return "EXDEV"
	case errors.Is(err, fs.ErrNotExist):
		return "ENOENT"
	case errors.Is(err, fs.ErrPermission):
		return "EACCES"
	default:
		return ""
	}
}
