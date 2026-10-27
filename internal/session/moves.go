package session

import (
	"context"

	"github.com/aaronflorey/unison-rs/internal/core"
	"github.com/aaronflorey/unison-rs/internal/prop"
	"github.com/aaronflorey/unison-rs/internal/replica"
	"github.com/aaronflorey/unison-rs/internal/scan"
	"github.com/aaronflorey/unison-rs/internal/state"
	"github.com/aaronflorey/unison-rs/internal/trace"
)

// moveFallback in transport.ml executes two ordinary actions, retaining one
// UI decision/audit row. Each successful subaction checkpoints its own history.
func propagateMoveFallback(ctx context.Context, s *Settings, t1, t2 replica.Target, it core.ReconItem,
	snap1, snap2 map[string]*scan.Info, arch *state.Archive) prop.Result {
	result := prop.Result{Path: it.Path}
	side := 1
	if it.Direction == core.Replica2ToReplica1 {
		side = 2
	}
	primary, other := it.WithoutMove(), it.Move.Other
	rows := []core.ReconItem{primary, other}
	if it.Content(side).Status == core.MovedOut || it.Content(3-side).Status == core.MovedIn {
		rows[0], rows[1] = rows[1], rows[0]
	}
	logger := trace.FromContext(ctx)
	for _, row := range rows {
		row.Direction = it.Direction
		row.DefaultDirection = it.DefaultDirection
		begin, end := actionMessages(row, t1, t2)
		if logger != nil && begin != "" {
			if err := logger.Log(begin); err != nil {
				result.Err = err
				return result
			}
		}
		r := propagatePlainItem(ctx, s, t1, t2, row, snap1, snap2, arch)
		if !r.OK {
			result.Err, result.Skipped = r.Err, r.Skipped
			return result
		}
		if logger != nil && end != "" {
			if err := logger.Log(end); err != nil {
				result.Err = err
				return result
			}
		}
	}
	result.OK = true
	return result
}
