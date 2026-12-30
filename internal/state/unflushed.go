package state

import (
	"context"
	"database/sql"
)

// Rows written by propagation can reach the disk before the files they
// describe. Each such row is therefore listed in the unflushed table, in the
// same transaction, until its files are known to be on disk too. If a host
// restarts first, the rows may describe files that no longer exist, and
// DropUnflushed forgets them.

const metaUnflushedBoot = "unflushedBoot"

// MarkUnflushed lists the rows of one propagated path, given as each side names it.
func (a *Archive) MarkUnflushed(tx *sql.Tx, path1, path2 string) error {
	if a.swapReplicas {
		path1, path2 = path2, path1
	}
	_, err := tx.Exec(`INSERT INTO unflushed(path1,path2) VALUES(?,?)`, path1, path2)
	return err
}

// Unflushed returns each side's listed paths and the last list entry read.
func (a *Archive) Unflushed() (paths [2][]string, last int64, err error) {
	rows, err := a.db.Query(`SELECT id, path1, path2 FROM unflushed ORDER BY id`)
	if err != nil {
		return paths, 0, err
	}
	defer rows.Close()
	for rows.Next() {
		var pair [2]string
		if err := rows.Scan(&last, &pair[0], &pair[1]); err != nil {
			return paths, 0, err
		}
		for i := range paths {
			paths[i] = append(paths[i], pair[a.replica(i+1)-1])
		}
	}
	return paths, last, rows.Err()
}

// MarkFlushed removes the list entries up to last, whose files were flushed
// after Unflushed returned it. Entries added since then stay.
func (a *Archive) MarkFlushed(last int64) error {
	return a.Tx(context.Background(), func(tx *sql.Tx) error {
		_, err := tx.Exec(`DELETE FROM unflushed WHERE id<=?`, last)
		return err
	})
}

// DistrustUnflushed makes the next DropUnflushed forget the listed rows even
// if no host restarts: flushing their files failed.
func (a *Archive) DistrustUnflushed() error {
	return a.Tx(context.Background(), func(tx *sql.Tx) error { return setMeta(tx, metaUnflushedBoot, "") })
}

// DropUnflushed deletes the listed rows if boot, which identifies the running
// systems of both replicas, differs from the one they were written under; an
// empty boot is unknown and always differs. It returns the number of paths
// forgotten and must run before the first MarkUnflushed.
func (a *Archive) DropUnflushed(ctx context.Context, boot string) (dropped int, err error) {
	previous, err := a.meta(metaUnflushedBoot)
	if err != nil || previous == boot && boot != "" {
		return 0, err
	}
	err = a.Tx(ctx, func(tx *sql.Tx) error {
		if err := tx.QueryRow(`SELECT COUNT(DISTINCT path1) FROM unflushed`).Scan(&dropped); err != nil {
			return err
		}
		for _, statement := range []string{
			`DELETE FROM entries WHERE replica=1 AND path IN (SELECT path1 FROM unflushed)`,
			`DELETE FROM entries WHERE replica=2 AND path IN (SELECT path2 FROM unflushed)`,
			`DELETE FROM unflushed`,
		} {
			if _, err := tx.Exec(statement); err != nil {
				return err
			}
		}
		return setMeta(tx, metaUnflushedBoot, boot)
	})
	return dropped, err
}
