package core

// PropsSync describes which Props fields take part in similarity
// comparisons and get propagated (resolved preferences).
type PropsSync struct {
	Xattrs     bool
	PermMask   uint32
	Times      bool
	Owner      bool
	Group      bool
	NumericIDs bool
}

func (ps PropsSync) StripIdentities(p Props) Props {
	if !ps.Owner {
		p.Uid, p.UidName = -1, ""
	} else if ps.NumericIDs {
		p.UidName = ""
	}
	if !ps.Group {
		p.Gid, p.GidName = -1, ""
	} else if ps.NumericIDs {
		p.GidName = ""
	}
	return p
}

// Similar mirrors Props.similar (props.ml:1374): compare only the parts
// being synced. Time.similar (props.ml:498-508) is true for any pair when
// times are not synced. Otherwise two Synced values match within the +/-1s
// granularity tolerance, two NotSynced values always match, and a Synced
// value never matches a NotSynced one.
func (ps PropsSync) Similar(a, b Props) bool {
	if ps.Xattrs && a.Xattrs != b.Xattrs {
		return false
	}
	if (a.Perm^b.Perm)&ps.PermMask != 0 {
		return false
	}
	if ps.Owner && !SameIdentity(a.Uid, a.UidName, b.Uid, b.UidName) {
		return false
	}
	if ps.Group && !SameIdentity(a.Gid, a.GidName, b.Gid, b.GidName) {
		return false
	}
	if ps.Times && (a.TimeSynced != b.TimeSynced ||
		a.TimeSynced && !SameTime(a.Mtime, b.Mtime, true)) {
		return false
	}
	return a.Size == b.Size
}

// SimilarDir compares directory properties; modification times are file-only.
func (ps PropsSync) SimilarDir(a, b Props) bool { ps.Times = false; return ps.Similar(a, b) }

// SameTime mirrors Props.same_time (props.ml:599-605). bothSynced is true
// when both values are Time.Synced: truncated seconds then differ by at
// most one. Otherwise a delta of exactly one hour is tolerated (DST).
func SameTime(a, b int64, bothSynced bool) bool {
	if bothSynced {
		d := int64(FloatTime(a)) - int64(FloatTime(b))
		return d >= -1 && d <= 1
	}
	d := FloatTime(a) - FloatTime(b)
	return d == 0 || d == 3600 || d == -3600
}
