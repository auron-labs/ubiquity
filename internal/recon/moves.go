// SPDX-License-Identifier: GPL-3.0-or-later
// Move recognition adapted from Unison v2.53.8 src/moves.ml.
// Copyright 1999-2020 Benjamin C. Pierce. See test/parity/LICENSE.upstream.
package recon

import (
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"path"
	"slices"
	"sort"
	"time"

	"github.com/aaronflorey/unison-rs/internal/core"
	"github.com/aaronflorey/unison-rs/internal/trace"
)

type moveGroup struct{ adds, deletes []int }

func detectMoves(items []core.ReconItem, opt *Options) []core.ReconItem {
	if opt.Context != nil && opt.Context.Err() != nil {
		return items
	}
	replacements := map[int]core.ReconItem{}
	hidden := map[int]bool{}
	var sizes [2]map[string]int64
	for side := 1; side <= 2; side++ {
		sizes[side-1] = map[string]int64{}
		snapshot := opt.Snapshot1
		if side == 2 {
			snapshot = opt.Snapshot2
		}
		for p, info := range snapshot {
			if info.Typ != core.File {
				continue
			}
			for parent := path.Dir(p); ; parent = path.Dir(parent) {
				if parent == "." {
					parent = ""
				}
				sizes[side-1][parent] += info.Desc.Size
				if parent == "" {
					break
				}
			}
		}
	}
	start := time.Now()
	for side := 1; side <= 2; side++ {
		snap, archive := opt.Snapshot1, opt.Archive1
		if side == 2 {
			snap, archive = opt.Snapshot2, opt.Archive2
		}
		current, previous := map[string]moveNode{}, map[string]moveNode{}
		for p, info := range snap {
			current[p] = moveNode{typ: info.Typ, fp: info.Fp, pseudo: info.Pseudo, link: info.Link, size: info.Desc.Size}
		}
		for p, entry := range archive {
			previous[p] = moveNode{typ: entry.Typ, fp: entry.Fp, pseudo: entry.Pseudo, link: entry.Link, size: entry.Desc.Size}
		}
		newDirs, oldDirs := directoryMoveKeys(current, opt), directoryMoveKeys(previous, opt)
		files, dirs := map[core.Fingerprint]*moveGroup{}, map[core.Fingerprint]*moveGroup{}
		for i, it := range items {
			if it.Problem != "" || it.Path == "" {
				continue
			}
			rc := it.Content(side)
			if rc.UI == nil || rc.UI.Kind != core.Updated {
				continue
			}
			var key core.Fingerprint
			var groups map[core.Fingerprint]*moveGroup
			switch {
			case rc.Status == core.Created && rc.Typ == core.File && rc.UI.New.Change == core.ContentsUpdated:
				if rc.Desc.Size == 0 || rc.UI.New.Pseudo || rc.UI.New.Fp == core.ZeroFp {
					continue
				}
				key, groups = rc.UI.New.Fp, files
			case rc.Status == core.Deleted && rc.UI.Prev == core.PrevFile:
				if old := archive[it.PathFor(side)]; old != nil && old.Pseudo {
					continue
				}
				if rc.UI.PrevFp == core.ZeroFp {
					continue
				}
				key, groups = rc.UI.PrevFp, files
			case rc.Status == core.Created && rc.Typ == core.Dir:
				d, ok := newDirs[it.PathFor(side)]
				if !ok {
					continue
				}
				key, groups = d.fp, dirs
			case rc.Status == core.Deleted && rc.UI.Prev == core.PrevDir:
				d, ok := oldDirs[it.PathFor(side)]
				if !ok {
					continue
				}
				key, groups = d.fp, dirs
			default:
				continue
			}
			g := groups[key]
			if g == nil {
				g = &moveGroup{}
				groups[key] = g
			}
			if rc.Status == core.Created {
				g.adds = append(g.adds, i)
			} else {
				g.deletes = append(g.deletes, i)
			}
		}
		for _, groups := range []map[core.Fingerprint]*moveGroup{files, dirs} {
			keys := make([]core.Fingerprint, 0, len(groups))
			for key := range groups {
				keys = append(keys, key)
			}
			sort.Slice(keys, func(i, j int) bool { return bytes.Compare(keys[i][:], keys[j][:]) < 0 })
			for _, key := range keys {
				g := groups[key]
				// Source hints prepend during sorted reconciliation traversal.
				slices.Reverse(g.adds)
				slices.Reverse(g.deletes)
				for _, deleted := range g.deletes {
					if time.Since(start) > 15*time.Second || opt.Context != nil && opt.Context.Err() != nil {
						return applyMovePairs(items, replacements, hidden)
					}
					best, score := -1, 128
					for i, added := range g.adds {
						s := movePreference(items[deleted], items[added], side, opt)
						if s < score {
							best, score = i, s
						}
						if s == -1 {
							break
						}
					}
					if best < 0 {
						continue
					}
					added := g.adds[best]
					g.adds = append(g.adds[:best], g.adds[best+1:]...)
					keep, other := moveAnchor(items[deleted], items[added], side)
					if keep < 0 {
						continue
					}
					indices := [2]int{deleted, added}
					a, b := indices[keep], indices[other]
					ri, paired := items[a], items[b]
					for replica := 1; replica <= 2; replica++ {
						for _, row := range []*core.ReconItem{&ri, &paired} {
							rc := row.Content(replica)
							tree := opt.Snapshot1
							if replica == 2 {
								tree = opt.Snapshot2
							}
							if info := tree[row.PathFor(replica)]; info != nil && rc.Status == core.Unchanged {
								rc.Desc = info.Desc
							}
							if rc.Typ == core.File && rc.Status != core.Deleted {
								rc.Size = rc.Desc.Size
							}
							if rc.Typ == core.Dir && rc.Status != core.Deleted {
								rc.Size = sizes[replica-1][row.PathFor(replica)]
							}
							row.SetContent(replica, rc)
						}
					}
					rc, otherRC := ri.Content(side), paired.Content(side)
					if rc.Status == core.Deleted {
						rc.Status, rc.Typ, rc.Size = core.MovedOut, otherRC.Typ, otherRC.Size
					} else {
						rc.Status = core.MovedIn
					}
					ri.SetContent(side, rc)
					ri.Move = &core.Move{Side: side, Other: paired}
					ri.Errors1 = append(append([]string(nil), ri.Errors1...), paired.Errors1...)
					ri.Errors2 = append(append([]string(nil), ri.Errors2...), paired.Errors2...)
					replacements[a], hidden[b] = ri, true
					if logger := trace.FromContext(opt.Context); logger != nil {
						logger.Debugf("moves", "Found a possible move in replica %d: %s to %s\n", side, items[deleted].Path, items[added].Path)
					}
				}
			}
		}
	}
	return applyMovePairs(items, replacements, hidden)
}

func applyMovePairs(items []core.ReconItem, replacements map[int]core.ReconItem, hidden map[int]bool) []core.ReconItem {
	out := make([]core.ReconItem, 0, len(items))
	for i, it := range items {
		if hidden[i] {
			continue
		}
		if replacement, ok := replacements[i]; ok {
			it = replacement
		}
		out = append(out, it)
	}
	return out
}

// The old path normally anchors the compound row. Preserve an existing
// conflict, or use the new path when it shadows another entity.
func moveAnchor(deleted, added core.ReconItem, side int) (int, int) {
	if deleted.Direction == core.MergeDir || added.Direction == core.MergeDir || deleted.Direction == core.Conflict && added.Direction == core.Conflict {
		return -1, -1
	}
	if deleted.Direction == core.Conflict {
		return 0, 1
	}
	if added.Direction == core.Conflict || added.Content(3-side).Typ != core.Absent {
		return 1, 0
	}
	return 0, 1
}

func movePreference(deleted, added core.ReconItem, side int, opt *Options) int {
	a, b := deleted.Content(side), added.Content(side)
	if a.Typ != core.Dir && b.Typ == core.File && a.UI.PrevStamp == core.StampInode && b.UI.New.Stamp == core.StampInode && a.UI.PrevStampVal == b.UI.New.StampVal {
		return -1
	}
	// Source compares stored timestamp values exactly, without sync tolerances.
	sameTime := core.FloatTime(a.Desc.Mtime) == core.FloatTime(b.Desc.Mtime)
	equal := func(a, b string) bool { return core.Compare(a, b, opt.IgnoreCase, opt.Latin1) == 0 }
	sameDir, sameName := equal(path.Dir(deleted.Path), path.Dir(added.Path)), equal(path.Base(deleted.Path), path.Base(added.Path))
	switch {
	case sameTime && sameDir:
		return 1
	case sameTime && sameName:
		return 2
	case sameDir:
		return 3
	case sameName:
		return 4
	case sameTime:
		return 5
	default:
		return 6
	}
}

type moveNode struct {
	typ    core.Type
	fp     core.Fingerprint
	pseudo bool
	link   string
	size   int64
}

// The archive is flat in the port. Build child lists once, then hash bottom-up
// in linear tree traversal, excluding properties and the candidate root name.
func directoryMoveKeys(entries map[string]moveNode, opt *Options) map[string]moveNode {
	children := map[string][]string{}
	var ensure func(string)
	ensure = func(p string) {
		if _, ok := children[p]; ok {
			return
		}
		children[p] = nil
		if _, ok := entries[p]; !ok {
			entries[p] = moveNode{typ: core.Dir}
		}
		if p == "" {
			return
		}
		parent := path.Dir(p)
		if parent == "." {
			parent = ""
		}
		ensure(parent)
		children[parent] = append(children[parent], p)
	}
	for p := range entries {
		ensure(p)
	}
	keys := map[string]moveNode{}
	var digest func(string) (moveNode, bool)
	digest = func(p string) (moveNode, bool) {
		n := entries[p]
		h := sha256.New()
		h.Write([]byte{byte(n.typ)})
		switch n.typ {
		case core.File:
			if n.pseudo || n.fp == core.ZeroFp {
				return n, false
			}
			h.Write(n.fp[:])
		case core.Symlink:
			h.Write([]byte(n.link))
		case core.Dir:
			n.size = 0
			valid := true
			list := children[p]
			name := func(p string) string {
				n := path.Base(p)
				if opt.IgnoreCase {
					n = core.FoldCase(n, opt.Latin1)
				}
				return n
			}
			sort.Slice(list, func(i, j int) bool { return name(list[i]) < name(list[j]) })
			previous := ""
			for i, child := range list {
				label := name(child)
				if i > 0 && label == previous {
					valid = false
				}
				previous = label
				value, ok := digest(child)
				if !ok {
					valid = false
					continue
				}
				var length [8]byte
				binary.LittleEndian.PutUint64(length[:], uint64(len(label)))
				h.Write(length[:])
				h.Write([]byte(label))
				h.Write(value.fp[:])
				n.size += value.size
			}
			if !valid {
				return n, false
			}
		default:
			return n, false
		}
		copy(n.fp[:], h.Sum(nil))
		if n.typ == core.Dir && len(children[p]) > 0 {
			keys[p] = n
		}
		return n, true
	}
	if len(entries) > 0 {
		digest("")
	}
	return keys
}
