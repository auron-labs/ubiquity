package replica

import (
	"testing"

	"github.com/aaronflorey/unison-rs/internal/core"
	"github.com/aaronflorey/unison-rs/internal/scan"
)

func TestWireInfoPreservesDirectoryEntries(t *testing.T) {
	for _, occupied := range []bool{true, false} {
		decoded := InfoFromWire(InfoToWire(&scan.Info{Typ: core.Dir, HasEntries: occupied}))
		if decoded.HasEntries != occupied {
			t.Fatalf("HasEntries = %v, want %v", decoded.HasEntries, occupied)
		}
	}
}
