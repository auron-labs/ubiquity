package replica

import (
	"testing"

	"github.com/aaronflorey/unison-rs/internal/core"
	"github.com/aaronflorey/unison-rs/internal/scan"
)

func TestIdentityWireRoundTrip(t *testing.T) {
	p := core.Props{Uid: 1000, UidName: "alice", Gid: 1001, GidName: "staff"}
	if got := PropsFromWire(PropsToWire(&p)); *got != p {
		t.Fatalf("identities lost: %+v", got)
	}
	for _, numeric := range []bool{false, true} {
		s, err := ScanOptsFromWire(ScanOptsToWire(&scan.Options{PS: core.PropsSync{Owner: true, Group: true, NumericIDs: numeric}}))
		if err != nil || s.PS.NumericIDs != numeric || !s.PS.Owner || !s.PS.Group {
			t.Fatal(s, err)
		}
		p, err := PropOptsFromWire(PropOptsToWire(&PropOpts{PS: core.PropsSync{Owner: true, Group: true, NumericIDs: numeric}}))
		if err != nil || p.PS.NumericIDs != numeric || !p.PS.Owner || !p.PS.Group {
			t.Fatal(p, err)
		}
	}
}

func TestScanOptionsWireRoundTripPathPrefix(t *testing.T) {
	wire := ScanOptsToWire(&scan.Options{PathPrefix: "d", IgnoreSpecs: []string{"Path d/skip"}, LinksOff: true})
	got, err := ScanOptsFromWire(wire)
	if err != nil {
		t.Fatal(err)
	}
	if got.PathPrefix != "d" || got.Ignore == nil || !got.Ignore.Test("d/skip") || !got.LinksOff {
		t.Fatalf("round trip lost scan options: %+v", got)
	}
}

func TestTimeSyncedWireRoundTrip(t *testing.T) {
	p := core.Props{Mtime: 5, TimeSynced: true}
	if got := PropsFromWire(PropsToWire(&p)); *got != p {
		t.Fatalf("synced time lost: %+v", got)
	}
	s, err := ScanOptsFromWire(ScanOptsToWire(&scan.Options{PS: core.PropsSync{Times: true}}))
	if err != nil || !s.PS.Times {
		t.Fatal(s, err)
	}
}
