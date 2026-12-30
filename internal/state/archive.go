// Package state is the SQLite archive: one DB per root pair, WAL mode,
// outside the synchronized roots. Replaces Unison's marshalled ar* files.
//
// Tables:
//
//	meta     schema_version, root1, root2 (stable replica order),
//	         initialized, directoryRoots
//	entries  one row per replica per path, mirroring Unison's per-root
//	         archives: each side records its own synced props (e.g. local
//	         mtimes when times=false)
//	ops      one row per propagated, skipped or failed item
//	runs     one row per completed run
//	unflushed
//	         propagated paths whose files may not be on disk yet
//
// Archives created by earlier versions may also contain an unused stats table.
package state

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"net/url"
	"os"
	"sync"

	_ "modernc.org/sqlite"

	"github.com/aaronflorey/unison-rs/internal/core"
)

// Entry is one archive row (flattened Common.archive).
type Entry struct {
	Pseudo    bool // fingerprint represents path/length rather than verified contents
	Replica   int  // 1 or 2
	Path      string
	Typ       core.Type
	Desc      core.Props
	Fp        core.Fingerprint
	StampKind core.StampKind
	StampVal  int64
	Link      string // symlink target
}

// Archive is an open archive DB.
type Archive struct {
	db           *sql.DB
	swapReplicas bool
	path         string
	ignoreLocks  bool
	opening      bool
	writes       sync.Mutex
}

const schemaVersion = "5"

var schema = `
PRAGMA journal_mode = WAL;
CREATE TABLE IF NOT EXISTS meta(
  key TEXT PRIMARY KEY,
  value TEXT NOT NULL
);
CREATE TABLE IF NOT EXISTS entries(
  replica INTEGER NOT NULL,
  path TEXT NOT NULL,
  typ INTEGER NOT NULL,
  perm INTEGER NOT NULL,
  uid INTEGER NOT NULL,
  gid INTEGER NOT NULL,
  uid_name TEXT NOT NULL DEFAULT '',
  gid_name TEXT NOT NULL DEFAULT '',
  mtime_ns INTEGER NOT NULL,
  time_synced INTEGER NOT NULL DEFAULT 0,
  ctime_ns INTEGER NOT NULL,
  size INTEGER NOT NULL,
  inode INTEGER NOT NULL,
  fp BLOB,
  stamp_kind INTEGER NOT NULL DEFAULT 0,
  stamp_val INTEGER NOT NULL DEFAULT 0,
  link TEXT NOT NULL DEFAULT '',
  xattrs TEXT NOT NULL DEFAULT '',
  fp_pseudo INTEGER NOT NULL DEFAULT 0,
  PRIMARY KEY (replica, path)
) WITHOUT ROWID;
CREATE TABLE IF NOT EXISTS ops(
  id INTEGER PRIMARY KEY AUTOINCREMENT,
  ts INTEGER NOT NULL,
  action TEXT NOT NULL,
  path TEXT NOT NULL,
  direction TEXT NOT NULL,
  bytes INTEGER NOT NULL DEFAULT 0,
  status TEXT NOT NULL
);
CREATE TABLE IF NOT EXISTS runs(
  id INTEGER PRIMARY KEY AUTOINCREMENT,
  ts INTEGER NOT NULL,
  duration_ms INTEGER NOT NULL,
  files INTEGER NOT NULL DEFAULT 0,
  bytes INTEGER NOT NULL DEFAULT 0,
  conflicts INTEGER NOT NULL DEFAULT 0,
  errors INTEGER NOT NULL DEFAULT 0,
  exit_code INTEGER NOT NULL
);
CREATE INDEX IF NOT EXISTS ops_ts ON ops(ts);
CREATE TABLE IF NOT EXISTS unflushed(
  id INTEGER PRIMARY KEY AUTOINCREMENT,
  path1 TEXT NOT NULL,
  path2 TEXT NOT NULL
);
`

const (
	metaInitialized    = "initialized"
	metaDirectoryRoots = "directoryRoots"
)

// dsn escapes path so URI syntax in it ('?', '#', '%') stays part of the file name.
func dsn(path, query string) string {
	return (&url.URL{Scheme: "file", Path: path, RawQuery: query}).String()
}

// durability applies to every pooled connection, which an Exec would not. In
// WAL mode NORMAL flushes at checkpoints, including the one in Close, instead
// of at every commit: a killed process loses nothing, and power loss can drop
// the newest commits but not corrupt the archive (C-PROP-4).
const durability = "_pragma=synchronous(NORMAL)"

// Open opens or creates the archive at path and migrates its schema while
// holding the archive lock, unless ignoreLocks.
func Open(path string, ignoreLocks bool) (*Archive, error) {
	lockTarget, err := archiveLockTarget(path)
	if err != nil {
		return nil, err
	}
	unlock, err := acquireArchiveLock(lockTarget, ignoreLocks)
	if err != nil {
		return nil, err
	}
	defer unlock()
	db, err := sql.Open("sqlite", dsn(path, durability))
	if err != nil {
		return nil, err
	}
	if _, err := db.Exec(schema); err != nil {
		db.Close()
		return nil, fmt.Errorf("archive schema: %w", err)
	}
	a := &Archive{db: db, path: lockTarget, ignoreLocks: ignoreLocks, opening: true}
	var v string
	err = db.QueryRow(`SELECT value FROM meta WHERE key='schema_version'`).Scan(&v)
	switch {
	case errors.Is(err, sql.ErrNoRows):
		if _, err := db.Exec(`INSERT INTO meta(key,value) VALUES('schema_version',?)`, schemaVersion); err != nil {
			db.Close()
			return nil, err
		}
	case err != nil:
		db.Close()
		return nil, err
	case v == "1" || v == "2" || v == "3" || v == "4":
		if err := a.Tx(context.Background(), func(tx *sql.Tx) error {
			if v == "1" {
				if _, err := tx.Exec(`ALTER TABLE entries ADD COLUMN xattrs TEXT NOT NULL DEFAULT ''`); err != nil {
					return err
				}
			}
			if v == "1" || v == "2" {
				if _, err := tx.Exec(`ALTER TABLE entries ADD COLUMN fp_pseudo INTEGER NOT NULL DEFAULT 0`); err != nil {
					return err
				}
			}
			if v != "4" {
				if _, err := tx.Exec(`ALTER TABLE entries ADD COLUMN uid_name TEXT NOT NULL DEFAULT ''`); err != nil {
					return err
				}
				if _, err := tx.Exec(`ALTER TABLE entries ADD COLUMN gid_name TEXT NOT NULL DEFAULT ''`); err != nil {
					return err
				}
			}
			// Earlier schemas did not record whether a time was synchronized;
			// existing times are NotSynced until the next propagation or
			// markEqual rewrites them.
			if _, err := tx.Exec(`ALTER TABLE entries ADD COLUMN time_synced INTEGER NOT NULL DEFAULT 0`); err != nil {
				return err
			}
			_, err := tx.Exec(`UPDATE meta SET value=? WHERE key='schema_version'`, schemaVersion)
			return err
		}); err != nil {
			db.Close()
			return nil, fmt.Errorf("archive upgrade: %w", err)
		}
	case v != schemaVersion:
		db.Close()
		return nil, fmt.Errorf("archive schema version %s (want %s); delete %s to rebuild", v, schemaVersion, path)
	}
	a.opening = false
	return a, nil
}

func (a *Archive) Close() error { return a.db.Close() }

func setMeta(tx *sql.Tx, k, v string) error {
	_, err := tx.Exec(`INSERT INTO meta(key,value) VALUES(?,?)
	  ON CONFLICT(key) DO UPDATE SET value=excluded.value`, k, v)
	return err
}

// MarkInitialized records that a synchronization has checkpointed this archive.
func (a *Archive) MarkInitialized(tx *sql.Tx) error { return setMeta(tx, metaInitialized, "true") }

// MarkDirectoryRoots records that directory roots have their own rows;
// older archives omitted them.
func (a *Archive) MarkDirectoryRoots(tx *sql.Tx) error {
	return setMeta(tx, metaDirectoryRoots, "true")
}

func (a *Archive) DirectoryRootsRecorded() (bool, error) {
	v, err := a.meta(metaDirectoryRoots)
	return v != "", err
}

// meta reads a meta key ("" if absent).
func (a *Archive) meta(k string) (string, error) {
	var v string
	err := a.db.QueryRow(`SELECT value FROM meta WHERE key=?`, k).Scan(&v)
	if err == sql.ErrNoRows {
		return "", nil
	}
	return v, err
}

// Load reads all entries for replica r (1 or 2) into a path-keyed map.
func (a *Archive) Load(replica int) (map[string]*Entry, error) {
	return a.load(replica, a.db)
}

type archiveQuery interface {
	Query(string, ...any) (*sql.Rows, error)
}

func (a *Archive) load(replica int, query archiveQuery) (map[string]*Entry, error) {
	rows, err := query.Query(
		`SELECT path, typ, perm, uid, gid, mtime_ns, time_synced, ctime_ns, size, inode,
		        fp, stamp_kind, stamp_val, link, xattrs, fp_pseudo, uid_name, gid_name
		 FROM entries WHERE replica=?`, a.replica(replica))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	res := map[string]*Entry{}
	for rows.Next() {
		e := &Entry{Replica: replica}
		var fp []byte
		err := rows.Scan(&e.Path, &e.Typ, &e.Desc.Perm, &e.Desc.Uid, &e.Desc.Gid,
			&e.Desc.Mtime, &e.Desc.TimeSynced, &e.Desc.Ctime, &e.Desc.Size, &e.Desc.Inode,
			&fp, &e.StampKind, &e.StampVal, &e.Link, &e.Desc.Xattrs, &e.Pseudo, &e.Desc.UidName, &e.Desc.GidName)
		if err != nil {
			return nil, err
		}
		if len(fp) == 32 {
			copy(e.Fp[:], fp)
		}
		res[e.Path] = e
	}
	return res, rows.Err()
}

// Tx runs fn in one transaction while holding the cross-process archive
// lock, which every write takes for its own duration only.
func (a *Archive) Tx(ctx context.Context, fn func(tx *sql.Tx) error) error {
	if !a.opening {
		a.writes.Lock()
		defer a.writes.Unlock()
		unlock, err := acquireArchiveLock(a.path, a.ignoreLocks)
		if err != nil {
			return err
		}
		defer unlock()
	}
	tx, err := a.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	if err := fn(tx); err != nil {
		_ = tx.Rollback()
		return err
	}
	return tx.Commit()
}

func putEntry(tx *sql.Tx, e *Entry) error {
	_, err := tx.Exec(
		`INSERT INTO entries(replica,path,typ,perm,uid,gid,mtime_ns,time_synced,ctime_ns,
		     size,inode,fp,stamp_kind,stamp_val,link,xattrs,fp_pseudo,uid_name,gid_name)
		 VALUES(?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?)
		 ON CONFLICT(replica,path) DO UPDATE SET
		   typ=excluded.typ, perm=excluded.perm, uid=excluded.uid,
		   gid=excluded.gid, mtime_ns=excluded.mtime_ns,
		   time_synced=excluded.time_synced,
		   ctime_ns=excluded.ctime_ns, size=excluded.size,
		   inode=excluded.inode, fp=excluded.fp,
		   stamp_kind=excluded.stamp_kind, stamp_val=excluded.stamp_val,
		   link=excluded.link, xattrs=excluded.xattrs, fp_pseudo=excluded.fp_pseudo,
		   uid_name=excluded.uid_name, gid_name=excluded.gid_name`,
		e.Replica, e.Path, e.Typ, e.Desc.Perm, e.Desc.Uid, e.Desc.Gid,
		e.Desc.Mtime, e.Desc.TimeSynced, e.Desc.Ctime, e.Desc.Size, e.Desc.Inode,
		fpOrNil(e.Fp), e.StampKind, e.StampVal, e.Link, e.Desc.Xattrs, e.Pseudo, e.Desc.UidName, e.Desc.GidName)
	return err
}

func fpOrNil(fp core.Fingerprint) []byte {
	if fp == core.ZeroFp {
		return nil
	}
	return fp[:]
}

func deleteEntry(tx *sql.Tx, replica int, path string) error {
	_, err := tx.Exec(`DELETE FROM entries WHERE replica=? AND path=?`, replica, path)
	return err
}

func deleteUnder(tx *sql.Tx, replica int, dir string) error {
	_, err := tx.Exec(
		`DELETE FROM entries WHERE replica=? AND
          (?='' OR path=? OR substr(path,1,length(?)+1)=? || '/')`,
		replica, dir, dir, dir, dir)
	return err
}

// Op is one ops row.
type Op struct {
	Time                    int64
	Action, Path, Direction string
	Bytes                   int64
	Status                  string
}

func (a *Archive) LogOp(tx *sql.Tx, op Op) error {
	_, err := tx.Exec(
		`INSERT INTO ops(ts,action,path,direction,bytes,status) VALUES(?,?,?,?,?,?)`,
		op.Time, op.Action, op.Path, op.Direction, op.Bytes, op.Status)
	return err
}

func (a *Archive) LogRun(ts, durationMs, files, bytes, conflicts, errs, exitCode int64) error {
	return a.Tx(context.Background(), func(tx *sql.Tx) error {
		_, err := tx.Exec(
			`INSERT INTO runs(ts,duration_ms,files,bytes,conflicts,errors,exit_code)
		 VALUES(?,?,?,?,?,?,?)`,
			ts, durationMs, files, bytes, conflicts, errs, exitCode)
		return err
	})
}

// Snapshot reads both replicas and initialization state under one checkpoint lock.
func (a *Archive) Snapshot(ctx context.Context) (entries [2]map[string]*Entry, initialized bool, err error) {
	err = a.Tx(ctx, func(tx *sql.Tx) error {
		for i := range entries {
			var err error
			entries[i], err = a.load(i+1, tx)
			if err != nil {
				return err
			}
		}
		return tx.QueryRow(`SELECT EXISTS(SELECT 1 FROM meta WHERE key=? AND value<>'') OR EXISTS(SELECT 1 FROM runs)`, metaInitialized).Scan(&initialized)
	})
	return
}

// BindRoots maps this run's display order onto the archive's stable replicas.
func (a *Archive) BindRoots(root1, root2 string, legacy ...string) error {
	var stored1, stored2 string
	err := a.Tx(context.Background(), func(tx *sql.Tx) error {
		for i, key := range []string{"root1", "root2"} {
			var value string
			err := tx.QueryRow(`SELECT value FROM meta WHERE key=?`, key).Scan(&value)
			if err != nil && err != sql.ErrNoRows {
				return err
			}
			if i == 0 {
				stored1 = value
			} else {
				stored2 = value
			}
		}
		if stored1 == "" && stored2 == "" {
			for key, value := range map[string]string{"root1": root1, "root2": root2} {
				if _, err := tx.Exec(`INSERT INTO meta(key,value) VALUES(?,?)`, key, value); err != nil {
					return err
				}
			}
			stored1, stored2 = root1, root2
		}
		if len(legacy) == 2 && (stored1 == legacy[0] && stored2 == legacy[1] || stored1 == legacy[1] && stored2 == legacy[0]) {
			new1, new2 := root1, root2
			if stored1 != legacy[0] {
				new1, new2 = root2, root1
			}
			for key, value := range map[string]string{"root1": new1, "root2": new2} {
				if _, err := tx.Exec(`UPDATE meta SET value=? WHERE key=?`, value, key); err != nil {
					return err
				}
			}
			stored1, stored2 = new1, new2
		}
		if (stored1 != root1 || stored2 != root2) && (stored1 != root2 || stored2 != root1) {
			return fmt.Errorf("archive belongs to different roots: %q and %q", stored1, stored2)
		}
		return nil
	})
	if err == nil {
		a.swapReplicas = stored1 != root1
	}
	return err
}

// ReadRoots returns the root names stored in the archive at path without
// taking the archive lock.
func ReadRoots(path string) (string, string, error) {
	db, err := sql.Open("sqlite", dsn(path, "mode=ro"))
	if err != nil {
		return "", "", err
	}
	defer db.Close()
	var roots [2]string
	rows, err := db.Query(`SELECT key,value FROM meta WHERE key IN ('root1','root2')`)
	if err != nil {
		return "", "", err
	}
	defer rows.Close()
	for rows.Next() {
		var key, value string
		if err := rows.Scan(&key, &value); err != nil {
			return "", "", err
		}
		if key == "root1" {
			roots[0] = value
		} else {
			roots[1] = value
		}
	}
	return roots[0], roots[1], rows.Err()
}

func (a *Archive) replica(side int) int {
	if a.swapReplicas {
		return 3 - side
	}
	return side
}

func (a *Archive) PutEntry(tx *sql.Tx, entry *Entry) error {
	cp := *entry
	cp.Replica = a.replica(entry.Replica)
	return putEntry(tx, &cp)
}

func (a *Archive) DeleteEntry(tx *sql.Tx, side int, path string) error {
	return deleteEntry(tx, a.replica(side), path)
}

func (a *Archive) DeleteUnder(tx *sql.Tx, side int, path string) error {
	return deleteUnder(tx, a.replica(side), path)
}

// AuditOps summarizes the ops rows with id > after in the archive at path:
// the highest id, the row count and the completed native moves. A missing
// archive has none.
func AuditOps(path string, after int64) (last int64, items, moves int, err error) {
	if _, err := os.Stat(path); os.IsNotExist(err) {
		return 0, 0, 0, nil
	}
	db, err := sql.Open("sqlite", dsn(path, "mode=ro"))
	if err != nil {
		return 0, 0, 0, err
	}
	defer db.Close()
	err = db.QueryRow(`SELECT COALESCE(MAX(id),0), COUNT(*), COALESCE(SUM(action='move' AND status='ok'),0) FROM ops WHERE id > ?`, after).Scan(&last, &items, &moves)
	return last, items, moves, err
}
