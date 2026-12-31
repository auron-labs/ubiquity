package session

import (
	"errors"
	"slices"
	"strings"

	"github.com/aaronflorey/unison-rs/internal/replica"
)

// bootIDs identifies the running systems of both replicas' hosts, in either
// root order; "" if one is unknown.
func bootIDs(targets [2]replica.Target) string {
	ids := []string{targets[0].BootID(), targets[1].BootID()}
	if slices.Contains(ids, "") {
		return ""
	}
	slices.Sort(ids)
	return strings.Join(ids, " ")
}

// flush makes the files behind recently written archive rows durable, so that
// the rows can be trusted after a restart. It covers earlier runs that were
// killed first. Rows it cannot settle stay listed for the next run.
func (r *syncRun) flush() error {
	paths, last, err := r.arch.Unflushed()
	if err != nil || last == 0 {
		return err
	}
	for i, target := range r.targets {
		if err := target.Flush(paths[i]); err != nil {
			// A lost connection says nothing about the remote files: its host
			// still holds them unless it restarts, which the next run detects.
			if _, ok := errors.AsType[*replica.ConnectionError](err); ok {
				return nil
			}
			return errors.Join(err, r.arch.DistrustUnflushed())
		}
	}
	// Failing to update the list only repeats the flush.
	_ = r.arch.MarkFlushed(last)
	return nil
}
