package selftest

type FileOp struct {
	Op    string `json:"Op"` // write | mkdir | symlink | rm | chmod | append | touch | rename; parity tests also use xattr | rmxattr | acl | chgrp
	Path  string `json:"Path"`
	Data  string `json:"Data"`  // write/append content or symlink target
	Mode  int    `json:"Mode"`  // chmod target (octal via int, e.g. 0o600)
	Side  int    `json:"Side"`  // 0 = both roots, 1/2 = only that replica
	Mtime int64  `json:"Mtime"` // if != 0, set mtime (unix seconds)
	Nsec  int64  `json:"Nsec"`  // fractional mtime; also enables timestamp setting when Mtime is zero
	Attr  string `json:"Attr"`  // xattr name
}

type RunSpec struct {
	Flags []string // extra flags for this run (same spellings both binaries)
}

type Expect struct {
	Code  int  // expected exit code; -1 = don't check
	Items *int // expected reconcile decision count; nil = don't check
	Moves *int // expected successful native move operations; nil = don't check
}

// Invariants declares the paths intentionally excluded from convergence and the
// files whose old contents the scenario deliberately allows sync to discard.
// Enable only for successful, convergent steps: conflicts, noupdate, partial paths,
// metadata masks and fault probes can legitimately leave replicas different.
type Invariants struct {
	Ignored []string // exact paths or subtrees, not Unison patterns
	Discard []string // exact overwritten/deleted paths
}

type Step struct {
	Invariants *Invariants
	Name       string
	Input      string
	Ops        []FileOp // edits applied between runs
	Flags      []string
	Expect     Expect
	// SnapMtime lists tree paths whose mtime (nanoseconds) is also
	// recorded in the snapshot comparison. Needed for -times checks:
	// pair it with FileOp.Mtime so both sides start deterministic.
	SnapMtime     []string
	Checks        []FileCheck
	Moves         []MoveCheck
	SnapXattrs    []string
	SnapOwnership []string
	CompareOrder  bool
	OutputChecks  []OutputCheck
	// ReferenceTransferTemp asserts the reference's retained failed-transfer
	// artifact before removing it from comparison. Local port temps are
	// cleaned; remote staging is separately asserted on the parity SSH lane
	// (C-XFER-1.2). User files are still compared without exclusions.
	ReferenceTransferTemp *FileCheck
}

type OutputCheck struct {
	Pattern string
	Absent  bool
}

type MoveCheck struct {
	Side int
	From string
	To   string
}

type FileCheck struct {
	Side int // 1/2 = replica; 3 = central backup; 4 = state; 5 = SSH server backup
	Path string
	Kind string // file | match | directory | symlink | absent
	Data string // expected file content (or regexp for match); empty file data checks existence only
}

type Scenario struct {
	Name     string
	Init     []FileOp // ops applied to both roots before first run
	Steps    []Step
	Profiles *ProfileFixture
}

type ProfileFixture struct {
	Reference string
	Port      string
}

func All(remote bool) []Scenario {
	scenarios := append(Upstream(remote), Backups(remote)...)
	scenarios = append(scenarios, UnsafeFastcheck())
	scenarios = append(scenarios, Moves()...)
	if remote {
		scenarios = append(scenarios, RPC()...)
	}
	return scenarios
}
