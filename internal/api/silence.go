package api

import (
	"context"
	"log/slog"
	"sync"
	"time"
)

// silences remembers per check row when it stopped answering, so that a page that asks every few seconds reads only
// the rounds since its last question, also for a host that has been down for days.
type silences struct {
	mu   sync.Mutex
	rows map[int64]silence
}

type silence struct{ since, looked time.Time }

func (m *silences) forget(row int64) {
	m.mu.Lock()
	delete(m.rows, row)
	m.mu.Unlock()
}

// silentSince returns since when a row that is down got no answer at all, or nil when that is unknown. newest is
// the start of its newest round.
func (s *server) silentSince(ctx context.Context, row int64, newest time.Time) *time.Time {
	s.silent.mu.Lock()
	known, ok := s.silent.rows[row]
	s.silent.mu.Unlock()
	last, answered, err := s.Store.LastAnswer(ctx, row, known.looked)
	if err == nil && (!ok || answered) {
		var found bool
		if known.since, found, err = s.Store.SilentSince(ctx, row, last); !found {
			return nil
		}
	}
	if err != nil {
		slog.Error("since when a check gets no answer could not be read", "check", row, "problem", err.Error())
		return nil
	}
	known.looked = newest
	s.silent.mu.Lock()
	if s.silent.rows == nil {
		s.silent.rows = map[int64]silence{}
	}
	s.silent.rows[row] = known
	s.silent.mu.Unlock()
	return &known.since
}
