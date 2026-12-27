package store

import (
	"context"
	"time"
)

// AuditEvent is one entry of the activity log: who did what, when and from where.
type AuditEvent struct {
	ID      int64     `json:"id"`
	At      time.Time `json:"at"`
	Action  string    `json:"action"`  // a fixed name such as setting_changed
	User    string    `json:"user"`    // the account; empty when the name at a failed sign-in belongs to nobody
	Client  string    `json:"client"`  // the address the request came from; empty for a command on the server
	Subject string    `json:"subject"` // the thing the action was about, for example a setting or a host
	Detail  string    `json:"detail"`  // how it changed
}

// maxAuditText is the longest subject or detail that is kept; a longer one is cut.
const maxAuditText = 500

func cut(text string, n int) string {
	if r := []rune(text); len(r) > n {
		return string(r[:n-1]) + "…"
	}
	return text
}

// AddAudit writes an entry of the activity log.
func (s *Store) AddAudit(ctx context.Context, e AuditEvent) error {
	_, err := s.db.ExecContext(ctx, "INSERT INTO audit_events (at, action, user, client, subject, detail) VALUES (?, ?, ?, ?, ?, ?)",
		e.At.UTC().UnixMilli(), e.Action, e.User, e.Client, cut(e.Subject, maxAuditText), cut(e.Detail, maxAuditText))
	return err
}

// ListAudit returns up to limit entries, newest first. With before it returns the entries older than that one.
func (s *Store) ListAudit(ctx context.Context, before int64, limit int) ([]AuditEvent, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT id, at, action, user, client, subject, detail FROM audit_events
		WHERE ? = 0 OR id < ? ORDER BY id DESC LIMIT ?`, before, before, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []AuditEvent{}
	for rows.Next() {
		var e AuditEvent
		var at int64
		if err := rows.Scan(&e.ID, &at, &e.Action, &e.User, &e.Client, &e.Subject, &e.Detail); err != nil {
			return nil, err
		}
		e.At = time.UnixMilli(at).UTC()
		out = append(out, e)
	}
	return out, rows.Err()
}

// PruneAudit deletes the entries from before a time, and the oldest beyond the newest keep.
func (s *Store) PruneAudit(ctx context.Context, before time.Time, keep int) (int64, error) {
	res, err := s.db.ExecContext(ctx, `DELETE FROM audit_events WHERE at < ?
		OR id <= (SELECT id FROM audit_events ORDER BY id DESC LIMIT 1 OFFSET ?)`, before.UTC().UnixMilli(), keep)
	if err != nil {
		return 0, err
	}
	return res.RowsAffected()
}
