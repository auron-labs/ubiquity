// Package core holds the shared data model for the synchronizer:
// file types, per-path metadata (Props), per-replica update items and
// reconciliation results. It is a semantic port of Unison's
// src/common.ml / src/fileinfo.ml type lattice, flattened so that scan,
// reconcile and propagate operate on path-keyed maps instead of the
// original recursive tree type.
package core

// Type is the kind of a filesystem object at a path (Fileinfo.typ).
type Type int

const (
	Absent Type = iota
	File
	Dir
	Symlink
)

func (t Type) String() string {
	switch t {
	case File:
		return "file"
	case Dir:
		return "dir"
	case Symlink:
		return "symlink"
	default:
		return "absent"
	}
}

// StampKind is the fast-detection stamp stored in the archive
// (Fileinfo.stamp: InodeStamp / NoStamp / RescanStamp).
type StampKind int

const (
	StampNoStamp StampKind = iota // no inode info available
	StampInode                    // inode number
	StampRescan                   // previous transfer failed: always rescan
)

// Fingerprint is the content digest stored in the archive.
// (The reference uses MD5; this port uses SHA-256 — see PARITY.md.)
type Fingerprint [32]byte

// ZeroFp is the absent fingerprint.
var ZeroFp = Fingerprint{}

// Props is the synchronized metadata descriptor for a path
// (subset of Props.t: perm, uid, gid, time, length, ctime;
// TypeCreator/ACL are out of scope — see CONTRACTS.md).
type Props struct {
	Xattrs  string `json:"Xattrs"`  // canonical selected attributes; empty means disabled/unsupported
	Perm    uint32 `json:"Perm"`    // permission bits (already masked)
	Uid     int    `json:"Uid"`     // -1 = not synced
	Gid     int    `json:"Gid"`     // -1 = not synced
	UidName string `json:"UidName"` // nonempty selects a named identity instead of the local numeric ID
	GidName string `json:"GidName"`
	Mtime   int64  `json:"Mtime"` // modification time, ns since epoch
	// TimeSynced is Time.Synced (props.ml:464): the modification time was
	// recorded while times were synchronized. Otherwise it is NotSynced and
	// compares equal only to another NotSynced value.
	TimeSynced bool   `json:"TimeSynced"`
	Size       int64  `json:"Size"`
	Inode      uint64 `json:"Inode"` // inode number (0 when unavailable)
	Ctime      int64  `json:"Ctime"` // ctime, ns since epoch (used for props-rescan bookkeeping)
}

// PermChange records whether a directory's own properties changed
// (Common.permchange).
type PermChange int

const (
	PropsSame    PermChange = iota
	PropsUpdated            // directory/file props changed
)

// ChangeKind records how file contents changed relative to the archive
// (Common.contentschange).
type ChangeKind int

const (
	ContentsSame    ChangeKind = iota // only props (or nothing) changed
	ContentsUpdated                   // fingerprint differs
)

// Content is one replica's new state at a path inside an UpdateItem
// (Common.updateContent).
type Content struct {
	Pseudo   bool // Fp identifies path/length, not verified file contents
	Typ      Type
	Desc     Props       // current props (File/Dir); dummy for Symlink/Absent
	Change   ChangeKind  // files only
	Fp       Fingerprint // files only
	Stamp    StampKind   // files only
	StampVal int64       // inode when Stamp==StampInode
	PermChg  PermChange  // dirs only
	LinkText string      // symlinks only
}

// PrevKind summarizes the archive state a change was computed against
// (Common.prevState).
type PrevKind int

const (
	PrevNew PrevKind = iota // no archive entry
	PrevFile
	PrevDir
	PrevSymlink
)

// UpdateItem is one replica's detected update at a path
// (Common.updateItem). Kind=Error carries Err.
type UpdateItem struct {
	Kind         UIKind
	Err          string
	New          Content
	Prev         PrevKind
	PrevDesc     Props       // previous props for UI/archive use
	PrevFp       Fingerprint // previous fingerprint (PrevFile)
	PrevStamp    StampKind
	PrevStampVal int64
}

type UIKind int

const (
	NoUpdates UIKind = iota
	Updated
	UIError
)

// Status is the per-replica classification shown in the UI
// (Common.status).
type Status int

const (
	Unchanged Status = iota
	Created
	Modified
	PropsChanged
	Deleted
	MovedOut
	MovedIn
)

// Direction of propagation or conflict (Common.direction).
type Direction int

const (
	Conflict Direction = iota
	Replica1ToReplica2
	Replica2ToReplica1
	MergeDir
)

// ReplicaContent is one side of a Difference (Common.replicaContent).
type ReplicaContent struct {
	Typ    Type
	Status Status
	Desc   Props
	Size   int64
	UI     *UpdateItem
}

// ReconItem is one reconcile result (Common.reconItem).
// Problem is set when update detection hit an error on one side.
type ReconItem struct {
	Path1, Path2     string // physical root-relative names; Path is the display name
	Path             string
	Problem          string // non-empty => Problem
	Rc1, Rc2         ReplicaContent
	Direction        Direction
	DefaultDirection Direction
	Reason           string // conflict reason
	Move             *Move
}

// ActionKind is what propagation must do to the destination replica.
type ActionKind int

const (
	ActCopy     ActionKind = iota // file/dir/symlink content copy (incl. props)
	ActDelete                     // delete on destination
	ActSetProps                   // only metadata differs: set props on destination
)

// ContentUnchanged reports a side whose contents are unchanged; its
// properties may have changed.
func (rc ReplicaContent) ContentUnchanged() bool {
	return rc.Status == Unchanged || rc.Status == PropsChanged
}

// Propagates reports whether the direction copies one replica onto the other.
func (r ReconItem) Propagates() bool {
	return r.Direction == Replica1ToReplica2 || r.Direction == Replica2ToReplica1
}

// Skipped reports an item that propagation leaves alone: a Problem or a conflict.
func (r ReconItem) Skipped() bool {
	return r.Problem != "" || r.Direction == Conflict
}

// Arrow is the direction as Unison displays and logs it.
func (d Direction) Arrow() string {
	switch d {
	case Replica1ToReplica2:
		return "---->"
	case Replica2ToReplica1:
		return "<----"
	case MergeDir:
		return "<-M->"
	}
	return "<-?->"
}

// Sides returns the source and destination replicas (1 or 2) of the
// direction; Conflict and MergeDir orient like Replica1ToReplica2.
func (r ReconItem) Sides() (src, dst int) {
	if r.Direction == Replica2ToReplica1 {
		return 2, 1
	}
	return 1, 2
}

// Action classifies propagation along the direction (common.ml riAction).
func (r ReconItem) Action() ActionKind {
	s, d := r.Sides()
	src, dst := r.Content(s), r.Content(d)
	switch {
	case src.Status == Deleted || src.Typ == Absent:
		return ActDelete
	case src.ContentUnchanged() && dst.ContentUnchanged():
		return ActSetProps
	}
	return ActCopy
}

// Exit codes (uicommon.ml: perfectExit/skippyExit/failedExit/fatalExit).
const (
	ExitPerfect = 0
	ExitSkippy  = 1
	ExitFailed  = 2
	ExitFatal   = 3
)

func (r ReconItem) PathFor(side int) string {
	p := r.Path1
	if side == 2 {
		p = r.Path2
	}
	if p == "" && r.Path != "" {
		return r.Path
	}
	return p
}
