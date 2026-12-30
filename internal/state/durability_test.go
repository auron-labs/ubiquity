package state

import (
	"context"
	"database/sql"
	"path/filepath"
	"testing"
)

// Every commit must not flush the disk, on any pooled connection: with the
// default FULL, propagation costs at least one flush per file.
func TestEveryPooledConnectionIsSynchronousNormal(t *testing.T) {
	a, err := Open(filepath.Join(t.TempDir(), "archive.db"), false)
	if err != nil {
		t.Fatal(err)
	}
	defer a.Close()
	ctx := context.Background()
	// Holding each connection makes the pool open another.
	var held []*sql.Conn
	for range 4 {
		conn, err := a.db.Conn(ctx)
		if err != nil {
			t.Fatal(err)
		}
		held = append(held, conn)
	}
	for i, conn := range held {
		var synchronous int
		var journal string
		if err := conn.QueryRowContext(ctx, `PRAGMA synchronous`).Scan(&synchronous); err != nil {
			t.Fatal(err)
		}
		if err := conn.QueryRowContext(ctx, `PRAGMA journal_mode`).Scan(&journal); err != nil {
			t.Fatal(err)
		}
		if synchronous != 1 || journal != "wal" { // 1 = NORMAL
			t.Errorf("connection %d: synchronous=%d journal_mode=%s", i, synchronous, journal)
		}
		if err := conn.Close(); err != nil {
			t.Fatal(err)
		}
	}
}
