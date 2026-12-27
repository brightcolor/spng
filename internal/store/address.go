package store

import (
	"context"
	"fmt"
	"time"

	"github.com/brightcolor/spng/internal/apperr"
)

// AddressChange is the moment a host moved to another address.
type AddressChange struct {
	At   time.Time `json:"at"`
	From string    `json:"from"`
	To   string    `json:"to"`
}

// ChangeAddress gives a host another address and remembers the moment. Its checks and measurements stay. The same
// address again changes nothing. The caller has checked the address.
func (s *Store) ChangeAddress(ctx context.Context, id int64, address string, at time.Time) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	kind, err := s.kindOf(ctx, tx, id)
	if err != nil {
		return err
	}
	if kind != KindHost {
		return apperr.New("target_not_host", "A folder has no address.", "Change the address of a host inside the folder.")
	}
	var former string
	if err := tx.QueryRowContext(ctx, "SELECT address FROM targets WHERE id = ?", id).Scan(&former); err != nil {
		return err
	}
	if former == address {
		return nil
	}
	if _, err := tx.ExecContext(ctx, "UPDATE targets SET address = ? WHERE id = ?", address, id); err != nil {
		return fmt.Errorf("saving the address: %w", err)
	}
	if _, err := tx.ExecContext(ctx, "INSERT OR REPLACE INTO address_changes (target_id, at, former, address) VALUES (?, ?, ?, ?)",
		id, at.UTC().UnixMilli(), former, address); err != nil {
		return err
	}
	return tx.Commit()
}

// AddressChanges returns when a host moved to another address from from up to and including to, oldest first.
func (s *Store) AddressChanges(ctx context.Context, id int64, from, to time.Time) ([]AddressChange, error) {
	rows, err := s.db.QueryContext(ctx, "SELECT at, former, address FROM address_changes WHERE target_id = ? AND at >= ? AND at <= ? ORDER BY at",
		id, from.UTC().UnixMilli(), to.UTC().UnixMilli())
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []AddressChange{}
	for rows.Next() {
		var c AddressChange
		var at int64
		if err := rows.Scan(&at, &c.From, &c.To); err != nil {
			return nil, err
		}
		c.At = time.UnixMilli(at).UTC()
		out = append(out, c)
	}
	return out, rows.Err()
}
