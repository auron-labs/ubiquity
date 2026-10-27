package scan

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
		{"rounded equal", 2000000000000000001, 2000000000000000002, false, true},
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
