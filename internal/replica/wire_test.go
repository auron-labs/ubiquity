package replica

import (
	"testing"

	"github.com/aaronflorey/unison-rs/internal/scan"
)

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
