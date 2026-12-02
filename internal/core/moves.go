package core

// Move embeds the other half of a create/delete pair. Side identifies the
// replica where the move was detected; direction choices still belong to the
// retained ReconItem. Other remains an original, ungrouped row.
type Move struct {
	Side  int
	Other ReconItem
}

func (r ReconItem) Content(side int) ReplicaContent {
	if side == 2 {
		return r.Rc2
	}
	return r.Rc1
}

func (r *ReconItem) SetContent(side int, content ReplicaContent) {
	if side == 2 {
		r.Rc2 = content
	} else {
		r.Rc1 = content
	}
}

// WithoutMove restores the original create/delete row (Moves.originalRc).
func (r ReconItem) WithoutMove() ReconItem {
	if r.Move == nil {
		return r
	}
	side := r.Move.Side
	rc := r.Content(side)
	if rc.Status == MovedOut {
		rc.Status, rc.Typ = Deleted, Absent
	} else {
		rc.Status = Created
	}
	r.SetContent(side, rc)
	r.Move = nil
	return r
}

// MoveLength is the source estimate, including a moved-in destination whose
// contents must also be restored when reverting an overwritten move target.
func (r ReconItem) MoveLength() int64 {
	if !r.Propagates() {
		return 0
	}
	s, d := r.Sides()
	src, dst := r.Content(s), r.Content(d)
	n := src.Size
	if src.Status == Deleted || src.Typ == Absent {
		n = 0
	}
	if dst.Status == MovedIn {
		n += dst.Size
	}
	return n
}
