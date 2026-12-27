package auth

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/base32"
	"errors"
	"strings"

	"github.com/brightcolor/spng/internal/apperr"
)

// ErrSamePassword answers a change to the password the account already has.
var ErrSamePassword = apperr.New("weak_password", "The new password is the same as the current one.", "Choose another password.")

// ChangePassword gives the own account a new password. It asks for the current one, and for a code when two-step
// sign-in is on. Every other session of the account ends; keepSessionID stays signed in.
func (s *Service) ChangePassword(ctx context.Context, userID int64, current, code, next, keepSessionID string) error {
	a, err := s.reauthenticate(ctx, userID, current, code)
	if err != nil {
		return err
	}
	if err := s.checkPassword(a.Name, next); err != nil {
		return err
	}
	if next == current {
		return ErrSamePassword
	}
	return s.savePassword(ctx, userID, next, keepSessionID)
}

// ResetPassword gives an account a new random password without any check, unlocks it and ends its sessions. It is
// meant for the operator on the server, when the password is lost. Two-step sign-in stays as it is.
func (s *Service) ResetPassword(ctx context.Context, username string) (string, error) {
	var id int64
	err := s.st.DB().QueryRowContext(ctx, "SELECT id FROM users WHERE name = ?", strings.TrimSpace(username)).Scan(&id)
	if errors.Is(err, sql.ErrNoRows) {
		return "", ErrUnknownUser
	}
	if err != nil {
		return "", err
	}
	next, err := randomPassword(s.values().Int("auth.password_min_length"))
	if err != nil {
		return "", err
	}
	return next, s.savePassword(ctx, id, next, "")
}

// randomPassword returns groups of four letters and digits that are easy to type, at least 20 characters and at
// least min characters long.
func randomPassword(min int) (string, error) {
	var groups []string
	for n := 0; n == 0 || n < max(min, 20); n = len(strings.Join(groups, "-")) {
		raw := make([]byte, 5) // 8 characters, 40 bits
		if _, err := rand.Read(raw); err != nil {
			return "", err
		}
		c := strings.ToLower(base32.StdEncoding.EncodeToString(raw))
		groups = append(groups, c[:4], c[4:])
	}
	return strings.Join(groups, "-"), nil
}

func (s *Service) savePassword(ctx context.Context, userID int64, password, keepSessionID string) error {
	release, err := s.hashSlot(ctx)
	if err != nil {
		return err
	}
	hash, err := hashPassword(password)
	release()
	if err != nil {
		return err
	}
	tx, err := s.st.DB().BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err := tx.ExecContext(ctx, "UPDATE users SET password_hash = ?, failed_logins = 0, locked_until = 0 WHERE id = ?", hash, userID); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, "DELETE FROM sessions WHERE user_id = ? AND id_hash <> ?", userID, hashID(keepSessionID)); err != nil {
		return err
	}
	return tx.Commit()
}
