package core

import "testing"

func TestSameTimeFractionalSeconds(t *testing.T) {
	for _, tc := range []struct {
		name         string
		a, b         int64
		synced, want bool
	}{
		{"truncated seconds", 1000100000000, 1001900000000, true, true},
		{"two seconds", 1000100000000, 1002100000000, true, false},
		{"negative truncation", -1900000000, 100000000, true, true},
		{"DST", 1000000000, 3601000000000, false, true},
		{"fractional DST mismatch", 1000000001, 3601000000000, false, false},
		{"unsynced fractional drift", 1000100000000, 1001900000000, false, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := SameTime(tc.a, tc.b, tc.synced); got != tc.want {
				t.Fatalf("SameTime(%d, %d, %t) = %t, want %t", tc.a, tc.b, tc.synced, got, tc.want)
			}
		})
	}
}

func TestSimilarSyncedAndNotSyncedTimes(t *testing.T) {
	synced := func(mtime int64) Props { return Props{Mtime: mtime, TimeSynced: true} }
	notSynced := func(mtime int64) Props { return Props{Mtime: mtime} }
	for _, tc := range []struct {
		name  string
		times bool
		a, b  Props
		want  bool
	}{
		{"synced within a second", true, synced(1000100000000), synced(1001900000000), true},
		{"synced two seconds apart", true, synced(1000100000000), synced(1002100000000), false},
		{"not synced always similar", true, notSynced(1000000000), notSynced(9000000000), true},
		{"synced against not synced", true, synced(1000000000), notSynced(1000000000), false},
		{"not synced against synced", true, notSynced(1000000000), synced(1000000000), false},
		{"times off ignores the distinction", false, synced(1000000000), notSynced(9000000000), true},
		{"times off ignores synced differences", false, synced(1000000000), synced(9000000000), true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := (PropsSync{Times: tc.times}).Similar(tc.a, tc.b); got != tc.want {
				t.Fatalf("Similar = %t, want %t", got, tc.want)
			}
		})
	}
}

func TestPropsSyncIdentities(t *testing.T) {
	a, b := Props{Uid: 1000, UidName: "alice", Gid: 1000, GidName: "staff"}, Props{Uid: 1001, UidName: "bob", Gid: 1001, GidName: "staff"}
	if (PropsSync{Owner: true}).Similar(a, b) {
		t.Fatal("different owners matched")
	}
	if !(PropsSync{}).Similar(a, b) {
		t.Fatal("disabled identities affected comparison")
	}
	if stripped := (PropsSync{}).StripIdentities(a); stripped.Uid != -1 || stripped.Gid != -1 || stripped.UidName != "" || stripped.GidName != "" {
		t.Fatal(stripped)
	}
	ps := PropsSync{Owner: true, Group: true, NumericIDs: true}
	if stripped := ps.StripIdentities(a); stripped.Uid != a.Uid || stripped.Gid != a.Gid || stripped.UidName != "" || stripped.GidName != "" {
		t.Fatal(stripped)
	}
}
