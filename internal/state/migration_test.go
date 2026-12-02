package state

import (
	"context"
	"database/sql"
	"fmt"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/aaronflorey/unison-rs/internal/core"
)

// Each schema version's archive opens with its rows intact, and the columns
// added since then round-trip after the upgrade.
func TestArchiveSchemaUpgrade(t *testing.T) {
	added := map[int][]string{
		2: {"xattrs TEXT NOT NULL DEFAULT ''"},
		3: {"fp_pseudo INTEGER NOT NULL DEFAULT 0"},
		4: {"uid_name TEXT NOT NULL DEFAULT ''", "gid_name TEXT NOT NULL DEFAULT ''"},
		5: {"time_synced INTEGER NOT NULL DEFAULT 0"},
	}
	for version := 1; version <= 4; version++ {
		t.Run(fmt.Sprint("version-", version), func(t *testing.T) {
			old := schema
			for v := version + 1; v <= 5; v++ {
				for _, column := range added[v] {
					line := "  " + column + ",\n"
					if !strings.Contains(old, line) {
						t.Fatalf("schema has no %q", column)
					}
					old = strings.Replace(old, line, "", 1)
				}
			}
			path := filepath.Join(t.TempDir(), "archive.db")
			db, err := sql.Open("sqlite", path)
			if err != nil {
				t.Fatal(err)
			}
			if _, err := db.Exec(old); err != nil {
				t.Fatal(err)
			}
			want := core.Props{Perm: 420, Uid: 1, Gid: -1, Mtime: 3, Ctime: 4, Size: 5, Inode: 6}
			oldFp := core.Fingerprint{99}
			if version >= 2 {
				want.Xattrs = "[]"
				_, err = db.Exec(`INSERT INTO entries(replica,path,typ,perm,uid,gid,mtime_ns,ctime_ns,size,inode,fp,xattrs) VALUES(1,'old',1,420,1,-1,3,4,5,6,?,'[]')`, oldFp[:])
			} else {
				_, err = db.Exec(`INSERT INTO entries(replica,path,typ,perm,uid,gid,mtime_ns,ctime_ns,size,inode,fp) VALUES(1,'old',1,420,1,-1,3,4,5,6,?)`, oldFp[:])
			}
			if err != nil {
				t.Fatal(err)
			}
			if _, err := db.Exec(`INSERT INTO meta VALUES('schema_version',?)`, strconv.Itoa(version)); err != nil {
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
			if e := rows["old"]; e == nil || e.Desc != want || e.Fp != oldFp || e.Pseudo {
				t.Fatalf("upgraded entry = %+v, want %+v", e, want)
			}
			if v, err := a.meta("schema_version"); err != nil || v != schemaVersion {
				t.Fatalf("schema_version = %q, %v", v, err)
			}
			fresh := &Entry{Replica: 1, Path: "new", Typ: core.File, Pseudo: true, Fp: core.PseudoFingerprint("new", 5), Desc: core.Props{
				Uid: 123, UidName: "alice", Gid: 456, GidName: "staff", Mtime: 9, TimeSynced: true, Size: 5,
				Xattrs: `[{"Name":"Zg==","Value":"AP8="}]`,
			}}
			if err := a.Tx(context.Background(), func(tx *sql.Tx) error { return a.PutEntry(tx, fresh) }); err != nil {
				t.Fatal(err)
			}
			if err := a.Close(); err != nil {
				t.Fatal(err)
			}

			a, err = Open(path, false)
			if err != nil {
				t.Fatal(err)
			}
			defer a.Close()
			rows, err = a.Load(1)
			if err != nil {
				t.Fatal(err)
			}
			if e := rows["new"]; e == nil || *e != *fresh {
				t.Fatalf("new columns did not round-trip: %+v", e)
			}
		})
	}
}
