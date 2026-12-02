package state

import (
	"context"
	"database/sql"
	"path/filepath"
	"strings"
	"testing"

	"github.com/aaronflorey/unison-rs/internal/core"
)

// Schema 4 did not record whether a time was synchronized. Its entries open
// as NotSynced, the state of an entry recorded without times (props.ml:464),
// and the flag round-trips afterwards.
func TestArchiveTimeSyncedUpgrade(t *testing.T) {
	path := filepath.Join(t.TempDir(), "archive.db")
	db, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	old := strings.ReplaceAll(schema, "  time_synced INTEGER NOT NULL DEFAULT 0,\n", "")
	if old == schema {
		t.Fatal("schema 4 fixture did not remove the time_synced column")
	}
	if _, err := db.Exec(old); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO meta VALUES('schema_version','4'); INSERT INTO entries(replica,path,typ,perm,uid,gid,mtime_ns,ctime_ns,size,inode) VALUES(1,'old',1,420,1,2,3000000000,4,5,6)`); err != nil {
		t.Fatal(err)
	}
	db.Close()

	a, err := Open(path, false)
	if err != nil {
		t.Fatal(err)
	}
	rows, err := a.Load(1)
	if err != nil {
		t.Fatal(err)
	}
	want := core.Props{Perm: 420, Uid: 1, Gid: 2, Mtime: 3000000000, Ctime: 4, Size: 5, Inode: 6}
	if e := rows["old"]; e == nil || e.Desc != want {
		t.Fatalf("upgraded entry = %+v, want %+v", e, want)
	}
	if v, err := a.meta("schema_version"); err != nil || v != schemaVersion {
		t.Fatalf("schema_version = %q, %v", v, err)
	}
	synced := &Entry{Replica: 1, Path: "synced", Typ: core.File, Desc: core.Props{Mtime: 9, TimeSynced: true}}
	if err := a.Tx(context.Background(), func(tx *sql.Tx) error { return a.PutEntry(tx, synced) }); err != nil {
		t.Fatal(err)
	}
	a.Close()

	a, err = Open(path, false)
	if err != nil {
		t.Fatal(err)
	}
	defer a.Close()
	rows, err = a.Load(1)
	if err != nil {
		t.Fatal(err)
	}
	if rows["synced"] == nil || !rows["synced"].Desc.TimeSynced || rows["old"].Desc.TimeSynced {
		t.Fatalf("time_synced not preserved across reopen: %+v %+v", rows["synced"], rows["old"])
	}
}
