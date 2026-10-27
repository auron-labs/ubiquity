package core

import "testing"

func TestFloatTime(t *testing.T) {
	for _, tc := range []struct {
		ns   int64
		want float64
	}{
		{0, 0},
		{-1900000000, -1.9},
		{1001900000000, 1001.9},
		{2000000000000000001, 2000000000},
		{2000000000000000002, 2000000000},
	} {
		if got := FloatTime(tc.ns); got != tc.want {
			t.Errorf("FloatTime(%d) = %.18g, want %.18g", tc.ns, got, tc.want)
		}
	}
}
