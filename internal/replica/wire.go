package replica

import (
	"errors"
	"fmt"
	"os"
	"syscall"

	"github.com/aaronflorey/unison-rs/internal/core"
	"github.com/aaronflorey/unison-rs/internal/pred"
	"github.com/aaronflorey/unison-rs/internal/scan"
	"github.com/aaronflorey/unison-rs/internal/xattr"
)

// Wire protocol for `unison -server` over SSH: newline-delimited JSON
// on stdin/stdout. The initiator sends WireRequest values; the server
// replies with WireResponse values carrying the same id.
//
//	{"id":N,"op":"...",...}
//	{"id":N,"ok":true,"result":{...}}  or  {"id":N,"ok":false,"err":"...","code":"ENOENT"}
//
// readFile streams replies; writeTemp, dumpArchive and writeTestFile stream requests:
//
//	readFile:  one request -> many response frames
//	           {id,ok:true,result:{"data":"<b64>","more":true}} until
//	           a frame with "more":false (may carry final data).
//	writeTemp: many request frames -> one final response
//	           {id,op:"writeTemp","dst":...,"data":"<b64>","more":true}*
//	           then {"more":false} -> {id,ok,result:{"tmp":...}}.
//	           {"abort":true} abandons the temp file mid-stream.
//
// Ops: ping, scan, lstat, fingerprint, readFile, writeTemp, dumpArchive,
// writeTestFile, backupDirectory, rename,
// removeTmp, mkdir, symlink, removeAll, setprops, tempCleanup, quit.
//
// File data frames are capped at wireChunk bytes (base64 encoded).

const wireChunk = 256 * 1024

const ProtocolVersion = "unison-rs/0.13.0"

// WireRequest is the union of all op parameters; only fields relevant
// to Op are populated.
type WireRequest struct {
	XattrOpts xattr.Specs    `json:"xattrOpts,omitempty"`
	Version   string         `json:"version,omitempty"`
	Backup    *BackupOptions `json:"backup,omitempty"`
	ID        int            `json:"id"`
	Op        string         `json:"op"`
	Root      string         `json:"root,omitempty"`     // scan/tempCleanup
	Subpaths  []string       `json:"subpaths,omitempty"` // scan
	Opts      *WireScanOpts  `json:"opts,omitempty"`     // scan
	Path      string         `json:"path,omitempty"`     // lstat/fingerprint/readFile/removeTmp/removeAll/symlink
	Src       string         `json:"src,omitempty"`      // rename
	Dst       string         `json:"dst,omitempty"`      // writeTemp/rename path; dumpArchive diagnostic basename
	Target    string         `json:"target,omitempty"`   // symlink target text
	Mode      uint32         `json:"mode,omitempty"`     // mkdir
	Props     *WireProps     `json:"props,omitempty"`    // setprops
	POpts     *WirePropOpts  `json:"popts,omitempty"`    // setprops
	Data      string         `json:"data,omitempty"`     // writeTemp chunk (base64)
	More      bool           `json:"more,omitempty"`     // writeTemp: more frames follow
	Abort     bool           `json:"abort,omitempty"`    // writeTemp: abort transfer
	Scope     string         `json:"scope,omitempty"`    // writeTemp/tempCleanup: canonical root for temp infix
	Offset    int64          `json:"offset,omitempty"`   // readFile offset / partial prefix length
	Resume    bool           `json:"resume,omitempty"`   // writeTemp: retain a restartable partial
}

// WireResponse is a reply frame; Result is decoded per op.
type WireResponse struct {
	ID     int        `json:"id"`
	OK     bool       `json:"ok"`
	Err    string     `json:"err,omitempty"`
	Code   string     `json:"code,omitempty"` // ENOENT/EACCES when detectable
	Result WireResult `json:"result,omitempty"`
}

// WireResult carries any op's result fields (sparse union — keeps
// frames flat and forward-compatible).
type WireResult struct {
	Directory string `json:"directory,omitempty"`
	Xattrs    string `json:"xattrs,omitempty"`
	// ping
	Version     string `json:"version,omitempty"`
	ArchiveRoot string `json:"archiveRoot,omitempty"`
	RootPath    string `json:"rootPath,omitempty"`
	// scan
	Infos map[string]*WireInfo `json:"infos,omitempty"`
	Errs  map[string]string    `json:"errs,omitempty"`
	// lstat / mkdir / setprops
	Info   *WireInfo `json:"info,omitempty"`
	Exists bool      `json:"exists,omitempty"` // lstat
	// fingerprint
	Fp string `json:"fp,omitempty"` // hex digest
	// writeTemp
	Tmp string `json:"tmp,omitempty"`
	// readFile frames
	Data string `json:"data,omitempty"` // base64 chunk
	More bool   `json:"more,omitempty"` // another frame follows
}

// WireScanOpts serializes scan.Options for remote scans. Ignore lists
// are raw PATHSPEC strings recompiled server-side (matchers are not
// serializable).
type WireScanOpts struct {
	Xattrs             xattr.Specs `json:"xattrs,omitempty"`
	AllowMissingRoot   bool        `json:"allowMissingRoot,omitempty"`
	IgnoreInodeNumbers bool        `json:"ignoreInodeNumbers,omitempty"`
	Perms              uint32      `json:"perms,omitempty"`
	SyncOwner          bool        `json:"syncOwner,omitempty"`
	SyncGroup          bool        `json:"syncGroup,omitempty"`
	SyncTimes          bool        `json:"syncTimes,omitempty"`
	NumericIDs         bool        `json:"numericIDs,omitempty"`
	IgnoreCase         bool        `json:"ignoreCase,omitempty"`
	Latin1             bool        `json:"latin1,omitempty"`
	PathPrefix         string      `json:"pathPrefix,omitempty"`
	Ignore             []string    `json:"ignore,omitempty"`
	IgnoreNot          []string    `json:"ignorenot,omitempty"`
	LinksOff           bool        `json:"linksOff,omitempty"`
	Follow             []string    `json:"follow,omitempty"`
}

// WirePropOpts serializes PropOpts for the setprops op.
type WirePropOpts struct {
	Xattrs     xattr.Specs `json:"xattrs,omitempty"`
	PermMask   uint32      `json:"permask,omitempty"`
	Times      bool        `json:"times,omitempty"`
	Owner      bool        `json:"owner,omitempty"`
	Group      bool        `json:"group,omitempty"`
	NumericIDs bool        `json:"numericIDs,omitempty"`
	DontChmod  bool        `json:"dontchmod,omitempty"`
}

// WireInfo is the JSON form of scan.Info.
type WireInfo struct {
	XattrPolicy  *xattr.Specs `json:"xattrPolicy,omitempty"`
	PermMask     uint32       `json:"permMask,omitempty"`
	ResolvedPath string       `json:"resolvedPath,omitempty"`
	Typ          core.Type    `json:"typ"`
	Desc         *WireProps   `json:"desc,omitempty"`
	Link         string       `json:"link,omitempty"`
	HasEntries   bool         `json:"hasEntries,omitempty"`
}

// WireProps is the JSON form of core.Props.
type WireProps struct {
	Xattrs  string `json:"xattrs,omitempty"`
	Perm    uint32 `json:"perm"`
	Uid     int    `json:"uid"`
	Gid     int    `json:"gid"`
	UidName string `json:"uidName,omitempty"`
	GidName string `json:"gidName,omitempty"`
	Mtime   int64  `json:"mtime"`
	// TimeSynced carries Time.Synced; absent means NotSynced.
	TimeSynced bool   `json:"timeSynced,omitempty"`
	Size       int64  `json:"size"`
	Inode      uint64 `json:"inode"`
	Ctime      int64  `json:"ctime"`
}

// ScanOptsToWire serializes scan.Options for a remote scan.
func ScanOptsToWire(o *scan.Options) *WireScanOpts {
	if o == nil {
		return &WireScanOpts{}
	}
	return &WireScanOpts{
		Xattrs:             o.Xattrs.Specs,
		AllowMissingRoot:   o.AllowMissingRoot,
		IgnoreInodeNumbers: o.IgnoreInodeNumbers,
		Perms:              o.Perms,
		SyncOwner:          o.SyncOwner,
		SyncGroup:          o.SyncGroup,
		SyncTimes:          o.SyncTimes,
		NumericIDs:         o.NumericIDs,
		IgnoreCase:         o.IgnoreCase,
		Latin1:             o.Latin1,
		PathPrefix:         o.PathPrefix,
		Ignore:             o.IgnoreSpecs,
		IgnoreNot:          o.IgnoreNotSpecs,
		LinksOff:           o.LinksOff,
		Follow:             o.FollowSpecs,
	}
}

// ScanOptsFromWire rebuilds scan.Options server-side, recompiling the
// ignore matchers from their raw specs.
func ScanOptsFromWire(w *WireScanOpts) (*scan.Options, error) {
	o := &scan.Options{}
	if w == nil {
		return o, nil
	}
	o.AllowMissingRoot = w.AllowMissingRoot
	o.IgnoreInodeNumbers = w.IgnoreInodeNumbers
	o.Perms = w.Perms
	o.SyncOwner = w.SyncOwner
	o.SyncGroup = w.SyncGroup
	o.SyncTimes = w.SyncTimes
	o.NumericIDs = w.NumericIDs
	o.IgnoreCase = w.IgnoreCase
	o.Latin1 = w.Latin1
	o.PathPrefix = w.PathPrefix
	attrs, err := xattr.Compile(w.Xattrs)
	if err != nil {
		return nil, err
	}
	o.Xattrs = attrs
	m, err := pred.NewMatcher(w.Ignore, w.IgnoreCase, w.Latin1)
	if err != nil {
		return nil, err
	}
	o.Ignore = m
	mn, err := pred.NewMatcher(w.IgnoreNot, w.IgnoreCase, w.Latin1)
	if err != nil {
		return nil, err
	}
	o.IgnoreNot = mn
	o.LinksOff = w.LinksOff
	fm, err := pred.NewMatcher(w.Follow, w.IgnoreCase, w.Latin1)
	if err != nil {
		return nil, err
	}
	o.Follow = fm
	o.FollowSpecs = w.Follow
	return o, nil
}

// PropOptsToWire serializes PropOpts.
func PropOptsToWire(o *PropOpts) *WirePropOpts {
	if o == nil {
		return nil
	}
	return &WirePropOpts{
		Xattrs:   o.Xattrs.Specs,
		PermMask: o.PS.PermMask, Times: o.PS.Times,
		Owner: o.PS.Owner, Group: o.PS.Group, DontChmod: o.DontChmod,
		NumericIDs: o.PS.NumericIDs,
	}
}

// PropOptsFromWire rebuilds PropOpts server-side.
func PropOptsFromWire(w *WirePropOpts) (*PropOpts, error) {
	if w == nil {
		return &PropOpts{}, nil
	}
	attrs, err := xattr.Compile(w.Xattrs)
	if err != nil {
		return nil, err
	}
	return &PropOpts{
		Xattrs: attrs,
		PS: scan.PropsSync{
			Xattrs:   w.Xattrs.Enabled,
			PermMask: w.PermMask, Times: w.Times,
			Owner: w.Owner, Group: w.Group,
			NumericIDs: w.NumericIDs,
		},
		DontChmod: w.DontChmod,
	}, nil
}

// InfoToWire serializes scan.Info.
func InfoToWire(i *scan.Info) *WireInfo {
	if i == nil {
		return nil
	}
	return &WireInfo{Typ: i.Typ, Desc: PropsToWire(&i.Desc), Link: i.Link, ResolvedPath: i.ResolvedPath, PermMask: i.PermMask, XattrPolicy: i.XattrPolicy, HasEntries: i.HasEntries}
}

// InfoFromWire deserializes scan.Info.
func InfoFromWire(w *WireInfo) *scan.Info {
	if w == nil {
		return nil
	}
	i := &scan.Info{Typ: w.Typ, Link: w.Link, ResolvedPath: w.ResolvedPath, PermMask: w.PermMask, XattrPolicy: w.XattrPolicy, HasEntries: w.HasEntries}
	if w.Desc != nil {
		i.Desc = *PropsFromWire(w.Desc)
	}
	return i
}

// InfosToWire serializes a path->Info map.
func InfosToWire(m map[string]*scan.Info) map[string]*WireInfo {
	if len(m) == 0 {
		return nil
	}
	res := make(map[string]*WireInfo, len(m))
	for k, v := range m {
		res[k] = InfoToWire(v)
	}
	return res
}

// InfosFromWire deserializes a path->Info map.
func InfosFromWire(m map[string]*WireInfo) map[string]*scan.Info {
	res := make(map[string]*scan.Info, len(m))
	for k, v := range m {
		res[k] = InfoFromWire(v)
	}
	return res
}

// PropsToWire serializes core.Props.
func PropsToWire(p *core.Props) *WireProps {
	if p == nil {
		return nil
	}
	return &WireProps{
		Xattrs: p.Xattrs, Perm: p.Perm, Uid: p.Uid, Gid: p.Gid, UidName: p.UidName, GidName: p.GidName,
		Mtime: p.Mtime, TimeSynced: p.TimeSynced, Size: p.Size, Inode: p.Inode, Ctime: p.Ctime,
	}
}

// PropsFromWire deserializes core.Props.
func PropsFromWire(w *WireProps) *core.Props {
	if w == nil {
		return &core.Props{}
	}
	return &core.Props{
		Xattrs: w.Xattrs, Perm: w.Perm, Uid: w.Uid, Gid: w.Gid, UidName: w.UidName, GidName: w.GidName,
		Mtime: w.Mtime, TimeSynced: w.TimeSynced, Size: w.Size, Inode: w.Inode, Ctime: w.Ctime,
	}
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
		return fmt.Errorf("%s", msg)
	}
}

// WireErrCode maps a local error to a wire code.
func WireErrCode(err error) string {
	switch {
	case errors.Is(err, syscall.EXDEV):
		return "EXDEV"
	case os.IsNotExist(err):
		return "ENOENT"
	case os.IsPermission(err):
		return "EACCES"
	default:
		return ""
	}
}
