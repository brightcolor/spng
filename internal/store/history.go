package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"net/url"
	"path/filepath"
	"sort"
	"time"

	"github.com/brightcolor/spng/internal/apperr"
)

// OpenReadOnly opens the database of an instance that may be running, to read its measurements. It changes
// nothing: no upgrade step runs, so the file must have the layout this program knows.
func OpenReadOnly(path string) (*Store, error) {
	q := url.Values{}
	q.Set("mode", "ro")
	q.Add("_pragma", "busy_timeout(5000)")
	db, err := sql.Open("sqlite", "file:"+filepath.ToSlash(path)+"?"+q.Encode())
	if err != nil {
		return nil, openError(path, err)
	}
	var applied int
	if err := db.QueryRow("PRAGMA user_version").Scan(&applied); err != nil {
		db.Close()
		return nil, openError(path, err)
	}
	entries, err := migrationFiles.ReadDir("migrations")
	if err != nil {
		db.Close()
		return nil, err
	}
	if applied != len(entries) {
		db.Close()
		return nil, apperr.New("store_layout_differs",
			fmt.Sprintf("The database %q has the layout of another Smokeping-ng version (step %d, this program knows step %d).", path, applied, len(entries)),
			"Update the server that owns the database and this program to the same version, restart the server once, then try again.")
	}
	return &Store{db: db}, nil
}

// OldestRound returns the time of the oldest stored round of a check. The second result is false when there is none.
func (s *Store) OldestRound(ctx context.Context, checkID int64) (time.Time, bool, error) {
	var first sql.NullInt64
	if err := s.db.QueryRowContext(ctx, "SELECT MIN(at) FROM rounds WHERE check_id = ?", checkID).Scan(&first); err != nil || !first.Valid {
		return time.Time{}, false, err
	}
	return time.UnixMilli(first.Int64).UTC(), true, nil
}

// OldestRollup returns the start of the oldest condensed bucket of one level of a check, imported ones included.
// The second result is false when there is none.
func (s *Store) OldestRollup(ctx context.Context, checkID int64, bucketSeconds int) (time.Time, bool, error) {
	var first sql.NullInt64
	err := s.db.QueryRowContext(ctx, "SELECT MIN(at) FROM rollups WHERE check_id = ? AND bucket_seconds = ?", checkID, bucketSeconds).Scan(&first)
	if err != nil || !first.Valid {
		return time.Time{}, false, err
	}
	return time.UnixMilli(first.Int64).UTC(), true, nil
}

// AddOlderRounds stores rounds that were measured before a check came to this server. A round that exists already
// stays as it is, so handing the same rounds over twice changes nothing. The result is the number of new rounds.
func (s *Store) AddOlderRounds(ctx context.Context, rounds []Round) (int, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return 0, err
	}
	defer tx.Rollback()
	stmt, err := tx.PrepareContext(ctx,
		"INSERT OR IGNORE INTO rounds (check_id, at, sent, rtts) SELECT id, ?, ?, ? FROM checks WHERE id = ?")
	if err != nil {
		return 0, err
	}
	defer stmt.Close()
	stageStmt, err := tx.PrepareContext(ctx,
		"INSERT OR IGNORE INTO round_stages (check_id, at, stages) SELECT id, ?, ? FROM checks WHERE id = ?")
	if err != nil {
		return 0, err
	}
	defer stageStmt.Close()
	added := 0
	for _, r := range rounds {
		rtts := append([]float64(nil), r.RTTs...)
		sort.Float64s(rtts)
		res, err := stmt.ExecContext(ctx, r.At.UnixMilli(), r.Sent, encodeRTTs(rtts), r.CheckID)
		if err != nil {
			return 0, err
		}
		if n, _ := res.RowsAffected(); n == 0 {
			continue
		}
		added++
		if len(r.Stages) == 0 {
			continue
		}
		text, err := json.Marshal(roundedStages(r.Stages))
		if err != nil {
			return 0, err
		}
		if _, err := stageStmt.ExecContext(ctx, r.At.UnixMilli(), string(text), r.CheckID); err != nil {
			return 0, err
		}
	}
	return added, tx.Commit()
}
