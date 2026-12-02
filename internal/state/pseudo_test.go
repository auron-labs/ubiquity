package state

import (
	"context"
	"database/sql"
	"path/filepath"
	"strings"
	"testing"

	"github.com/aaronflorey/unison-rs/internal/core"
)

func TestSchemaTwoUpgradeAndPseudoRoundTrip(t *testing.T) {
	path := filepath.Join(t.TempDir(), "archive.db")
	db, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	old := strings.Replace(schema, "  fp_pseudo INTEGER NOT NULL DEFAULT 0,\n", "", 1)
	old = strings.ReplaceAll(old, "  uid_name TEXT NOT NULL DEFAULT '',\n", "")
	old = strings.ReplaceAll(old, "  gid_name TEXT NOT NULL DEFAULT '',\n", "")
	old = strings.ReplaceAll(old, "  time_synced INTEGER NOT NULL DEFAULT 0,\n", "")
	if old == schema {
		t.Fatal("schema-2 fixture did not remove pseudo column")
	}
	if _, err := db.Exec(old); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO meta VALUES('schema_version','2'); INSERT INTO entries(replica,path,typ,perm,uid,gid,mtime_ns,ctime_ns,size,inode,link,xattrs) VALUES(1,'f',1,420,1,2,3,4,5,6,'','[]')`); err != nil {
		t.Fatal(err)
	}
	oldFp := core.Fingerprint{99}
	if _, err := db.Exec(`UPDATE entries SET fp=? WHERE path='f'`, oldFp[:]); err != nil {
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
	e := rows["f"]
	if e == nil || e.Pseudo || e.Fp != oldFp || e.Desc.Xattrs != "[]" || e.Desc.Size != 5 {
		t.Fatalf("lost schema-2 metadata: %#v", e)
	}
	e.Fp, e.Pseudo = core.PseudoFingerprint("f", 5), true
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
	if err != nil || rows["f"] == nil || !rows["f"].Pseudo || rows["f"].Fp != e.Fp || rows["f"].Desc.Xattrs != "[]" {
		t.Fatal("pseudo marker/version lost on reopen", err)
	}
}
