package store

import (
	"context"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestOlderRoundsFillInAndLeaveWhatIsThere(t *testing.T) {
	ctx := context.Background()
	s := openTemp(t)
	host, _ := s.CreateTarget(ctx, Target{Kind: KindHost, Name: "shop", Address: "192.0.2.1"})
	c, err := s.CreateCheck(ctx, Check{TargetID: host.ID, Kind: "icmp", Enabled: true})
	if err != nil {
		t.Fatal(err)
	}
	at := time.Date(2026, 3, 1, 10, 0, 0, 0, time.UTC)
	if err := s.AppendRound(ctx, Round{CheckID: c.ID, At: at, Sent: 2, RTTs: []float64{5, 6}}); err != nil {
		t.Fatal(err)
	}
	if _, ok, _ := s.OldestRollup(ctx, c.ID, 300); ok {
		t.Error("a check without condensed buckets names an oldest one")
	}
	older := []Round{
		{CheckID: c.ID, At: at, Sent: 2, RTTs: []float64{90, 91}}, // exists: stays
		{CheckID: c.ID, At: at.Add(-time.Hour), Sent: 2, RTTs: []float64{2, 1}, Stages: map[string]float64{"connect": 1.5}},
		{CheckID: c.ID + 99, At: at.Add(-time.Hour), Sent: 1, RTTs: []float64{1}}, // no such check: left out
	}
	for run, want := range []int{1, 0} {
		added, err := s.AddOlderRounds(ctx, older)
		if err != nil || added != want {
			t.Fatalf("run %d: added %d (%v), want %d", run, added, err, want)
		}
	}
	got, _ := s.Rounds(ctx, c.ID, at.Add(-2*time.Hour), at.Add(time.Second))
	if len(got) != 2 || got[0].RTTs[0] != 1 || got[1].RTTs[0] != 5 {
		t.Errorf("rounds = %+v, want the older one sorted and the own one untouched", got)
	}
	if first, ok, _ := s.OldestRound(ctx, c.ID); !ok || !first.Equal(at.Add(-time.Hour)) {
		t.Errorf("oldest round = %v %v", first, ok)
	}
	if _, err := s.ImportRollups(ctx, c.ID, 300, []Point{{At: at.Add(-24 * time.Hour), Sent: 10}}); err != nil {
		t.Fatal(err)
	}
	if first, ok, _ := s.OldestRollup(ctx, c.ID, 300); !ok || !first.Equal(at.Add(-24*time.Hour)) {
		t.Errorf("oldest bucket = %v %v", first, ok)
	}
}

func TestReadOnlyOpensARunningDatabaseAndRefusesAnotherLayout(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "spng.db")
	s, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	host, _ := s.CreateTarget(ctx, Target{Kind: KindHost, Name: "shop", Address: "192.0.2.1"})
	ro, err := OpenReadOnly(path)
	if err != nil {
		t.Fatal(err)
	}
	targets, err := ro.ListTargets(ctx)
	if err != nil || len(targets) != 1 || targets[0].ID != host.ID {
		t.Errorf("read-only targets = %v (%v)", targets, err)
	}
	if _, err := ro.CreateTarget(ctx, Target{Kind: KindHost, Name: "x", Address: "192.0.2.2"}); err == nil {
		t.Error("the read-only database took a write")
	}
	ro.Close()
	if _, err := s.db.Exec("PRAGMA user_version = 1"); err != nil {
		t.Fatal(err)
	}
	if _, err := OpenReadOnly(path); err == nil || !strings.Contains(err.Error(), "layout of another Smokeping-ng version") {
		t.Errorf("another layout: %v, want the reason and the next step", err)
	}
	if _, err := OpenReadOnly(filepath.Join(t.TempDir(), "missing.db")); err == nil {
		t.Error("a missing database opened")
	}
}
