package state

import (
	"context"
	"database/sql"
	"path/filepath"
	"strings"
	"testing"

	"github.com/aaronflorey/unison-rs/internal/core"
)

func TestArchiveIdentityUpgradeAndRestart(t *testing.T) {
	path := filepath.Join(t.TempDir(), "archive.db")
	db, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	old := strings.ReplaceAll(schema, "  uid_name TEXT NOT NULL DEFAULT '',\n", "")
	old = strings.ReplaceAll(old, "  gid_name TEXT NOT NULL DEFAULT '',\n", "")
	old = strings.ReplaceAll(old, "  time_synced INTEGER NOT NULL DEFAULT 0,\n", "")
	if _, err := db.Exec(old); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO meta VALUES('schema_version','3'); INSERT INTO entries(replica,path,typ,perm,uid,gid,mtime_ns,ctime_ns,size,inode) VALUES(1,'old',1,420,123,-1,0,0,5,6)`); err != nil {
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
	if e := rows["old"]; e == nil || e.Desc.Uid != 123 || e.Desc.Gid != -1 || e.Desc.UidName != "" || e.Desc.GidName != "" {
		t.Fatalf("old identity changed: %+v", e)
	}
	e := &Entry{Replica: 1, Path: "named", Typ: core.File, Desc: core.Props{Uid: 123, UidName: "alice", Gid: 456, GidName: "staff"}}
	if err := a.Tx(context.Background(), func(tx *sql.Tx) error { return a.PutEntry(tx, e) }); err != nil {
		t.Fatal(err)
	}
	a.Close()
	a, err = Open(path, false)
	if err != nil {
		t.Fatal(err)
	}
	defer a.Close()
	rows, err = a.Load(1)
	if err != nil || rows["named"] == nil || rows["named"].Desc != e.Desc {
		t.Fatalf("named identity lost: %v %v", rows, err)
	}
}
