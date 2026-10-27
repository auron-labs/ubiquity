package session

import (
	"os"

	"github.com/aaronflorey/unison-rs/internal/core"
	"github.com/aaronflorey/unison-rs/internal/replica"
	"github.com/aaronflorey/unison-rs/internal/state"
)

// Older native directory histories omitted the root row, but required both roots.
func restoreDirectoryRootHistory(archive *state.Archive, initialized bool, targets [2]replica.Target, entries [2]map[string]*state.Entry) ([]*state.Entry, error) {
	tracked, err := archive.Meta("directoryRoots")
	if err != nil || tracked != "" || !initialized || entries[0][""] != nil || entries[1][""] != nil {
		return nil, err
	}
	var props [2]core.Props
	var present [2]bool
	for i, target := range targets {
		info, err := target.Lstat(target.Abs(""))
		if err != nil {
			if !os.IsNotExist(err) {
				return nil, err
			}
			continue
		}
		if info.Typ != core.Dir {
			return nil, nil
		}
		props[i], present[i] = info.Desc, true
	}
	var restored []*state.Entry
	for i := range entries {
		if !present[i] {
			props[i] = props[1-i]
		}
		entry := &state.Entry{Replica: i + 1, Typ: core.Dir, Desc: props[i]}
		entries[i][""] = entry
		restored = append(restored, entry)
	}
	return restored, nil
}
