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

// LivePath/LiveContent refer to the current object when a moved-out row is
// displayed at its old name. Diff and detail commands use the new object.
func (r ReconItem) LivePath(side int) string {
	if r.Move != nil && r.Content(side).Status == MovedOut {
		return r.Move.Other.PathFor(side)
	}
	return r.PathFor(side)
}

func (r ReconItem) LiveContent(side int) ReplicaContent {
	if r.Move != nil && r.Content(side).Status == MovedOut {
		return r.Move.Other.Content(side)
	}
	return r.Content(side)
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

func (r ReconItem) DisplayPath() string {
	if r.Move == nil {
		return r.Path
	}
	rc := r.Content(r.Move.Side)
	if rc.Status == MovedIn {
		return r.Path + " (<-- previous name: " + r.Move.Other.Path + ")"
	}
	path := r.Path + " (--> new name: " + r.Move.Other.Path + ")"
	other := r.Move.Other.Content(3 - r.Move.Side)
	if other.Typ != Absent {
		kind := other.Typ.String()
		path += " <will overwrite a " + kind + " in the other replica>"
	}
	return path
}

// MoveLength is the source estimate, including a moved-in destination whose
// contents must also be restored when reverting an overwritten move target.
func (r ReconItem) MoveLength() int64 {
	side := 1
	if r.Direction == Replica2ToReplica1 {
		side = 2
	} else if r.Direction != Replica1ToReplica2 {
		return 0
	}
	src, dst := r.Content(side), r.Content(3-side)
	n := src.Size
	if src.Status == Deleted || src.Typ == Absent {
		n = 0
	}
	if dst.Status == MovedIn {
		n += dst.Size
	}
	return n
}
