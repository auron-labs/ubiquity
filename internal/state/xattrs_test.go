package state

import (
	"context"
	"database/sql"
	"path/filepath"
	"strings"
	"testing"
)

func TestArchiveXattrUpgradePreservesEntries(t *testing.T) {
	path := filepath.Join(t.TempDir(), "archive.db")
	db, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	old := strings.Replace(schema, "  xattrs TEXT NOT NULL DEFAULT '',\n", "", 1)
	old = strings.Replace(old, "  fp_pseudo INTEGER NOT NULL DEFAULT 0,\n", "", 1)
	old = strings.ReplaceAll(old, "  uid_name TEXT NOT NULL DEFAULT '',\n", "")
	old = strings.ReplaceAll(old, "  gid_name TEXT NOT NULL DEFAULT '',\n", "")
	old = strings.ReplaceAll(old, "  time_synced INTEGER NOT NULL DEFAULT 0,\n", "")
	if old == schema {
		t.Fatal("old schema fixture did not remove xattrs column")
	}
	if _, err := db.Exec(old); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO meta VALUES('schema_version','1'); INSERT INTO entries(replica,path,typ,perm,uid,gid,mtime_ns,ctime_ns,size,inode,link) VALUES(1,'f',1,420,1,2,3,4,5,6,'')`); err != nil {
		t.Fatal(err)
	}
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}
	a, err := Open(path, false)
	if err != nil {
		t.Fatal(err)
	}
	rows, err := a.Load(1)
	if err != nil {
		t.Fatal(err)
	}
	e := rows["f"]
	if e == nil || e.Desc.Size != 5 || e.Desc.Perm != 420 || e.Desc.Xattrs != "" {
		t.Fatalf("lost migrated entry: %#v", e)
	}
	e.Desc.Xattrs = `[{"Name":"Zg==","Value":"AP8="}]`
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
	if err != nil || rows["f"].Desc.Xattrs != e.Desc.Xattrs {
		t.Fatal("xattrs did not survive reload", err)
	}
	if v, err := a.meta("schema_version"); err != nil || v != schemaVersion {
		t.Fatal("schema version", v, err)
	}
}
