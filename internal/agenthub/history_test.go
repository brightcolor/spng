package agenthub

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/brightcolor/spng/internal/store"
)

// joined adds a check the satellite measures and one round it delivered an hour before t0.
func joined(t *testing.T, f *fixture) (store.Check, time.Time) {
	t.Helper()
	_, row := f.check("icmp", nil)
	first := t0.Add(-time.Hour)
	if err := f.st.AppendRound(context.Background(), store.Round{CheckID: row.ID, At: first, Sent: 5, RTTs: []float64{1, 2}}); err != nil {
		t.Fatal(err)
	}
	return row, first
}

func TestTheHistoryPlanNamesTheSpanBeforeTheFirstOwnRound(t *testing.T) {
	f := newFixture(t, map[string]string{"retention.raw_days": "2", "retention.rollups": "300:10,3600:40", "satellite.history_max_days": "30"})
	row, first := joined(t, f)
	plan, err := f.hub.HistoryPlan(context.Background(), f.path())
	if err != nil || len(plan.Jobs) != 1 {
		t.Fatalf("plan = %+v, %v", plan, err)
	}
	j := plan.Jobs[0]
	if j.ID != row.ID || j.Kind != "icmp" || j.Address != "192.0.2.1" || j.Label != "Ping" {
		t.Errorf("job = %+v", j)
	}
	if !j.RoundsBefore.Equal(first) || !j.RoundsFrom.Equal(t0.Add(-48*time.Hour)) {
		t.Errorf("rounds from %v before %v, want two days back up to the first own round %v", j.RoundsFrom, j.RoundsBefore, first)
	}
	if len(j.Levels) != 2 || !j.Levels[0].From.Equal(t0.Add(-240*time.Hour)) || !j.Levels[0].Before.Equal(floorTo(first, 300)) ||
		!j.Levels[1].From.Equal(t0.Add(-30*24*time.Hour)) || !j.Levels[1].Before.Equal(floorTo(first, 3600)) {
		t.Errorf("levels = %+v, want each level back to its days, capped at 30 days, up to the bucket of the first own round", j.Levels)
	}
	if plan.MaxBatchBytes != DefaultMaxBatchBytes {
		t.Errorf("largest delivery = %d", plan.MaxBatchBytes)
	}
}

func TestHistoryFillsOnlyTheTimeBeforeWhatTheServerHas(t *testing.T) {
	ctx := context.Background()
	f := newFixture(t, map[string]string{"retention.raw_days": "2", "retention.rollups": "3600:40"})
	row, first := joined(t, f)
	median := 3.0
	bucket := floorTo(first, 3600)
	batch := HistoryBatch{CheckID: row.ID,
		Rounds: []Round{
			{At: first.Add(-time.Minute), Sent: 20, RTTs: []float64{4, 3}},    // older, more packets than the check sends today: taken
			{At: first, Sent: 5, RTTs: []float64{9}},                          // the server has this moment: dropped
			{At: first.Add(time.Minute), Sent: 5, RTTs: []float64{9}},         // newer than the first own round: dropped
			{At: t0.Add(-49 * time.Hour), Sent: 5, RTTs: []float64{9}},        // older than the server keeps rounds: dropped
			{At: first.Add(-2 * time.Minute), Sent: 1, RTTs: []float64{1, 2}}, // more answers than packets: dropped
			{At: first.Add(-3 * time.Minute), Sent: 5, RTTs: []float64{-1}},   // cannot be true: dropped
			{At: first.Add(-4 * time.Minute), Sent: 0},                        // did not run: dropped
		},
		Rollups: []HistoryRollup{
			{BucketSeconds: 3600, Points: []store.Point{
				{At: bucket.Add(-time.Hour), Sent: 100, Loss: 0.1, Median: &median, Ranks: []float64{2, 3, 4}}, // taken
				{At: bucket, Sent: 100},                                // the bucket of the first own round: dropped
				{At: bucket.Add(-90 * time.Minute), Sent: 100},         // not the start of a bucket: dropped
				{At: bucket.Add(-2 * time.Hour), Sent: 100, Loss: 1.5}, // cannot be true: dropped
				{At: bucket.Add(-41 * 24 * time.Hour), Sent: 100},      // older than the level keeps: dropped
			}},
			{BucketSeconds: 60, Points: []store.Point{{At: bucket.Add(-time.Hour), Sent: 1}}}, // a level the server does not keep: dropped
		}}
	res, err := f.hub.AcceptHistory(ctx, f.path(), batch)
	if err != nil || res.Rounds != 1 || res.Buckets != 1 || res.Dropped != 11 {
		t.Fatalf("result = %+v, %v; want 1 round, 1 bucket, 11 dropped", res, err)
	}
	rounds, _ := f.st.Rounds(ctx, row.ID, t0.Add(-72*time.Hour), t0)
	if len(rounds) != 2 || rounds[0].Sent != 20 || rounds[1].RTTs[0] != 1 {
		t.Errorf("rounds = %+v, want the older round before the untouched own one", rounds)
	}
	points, _ := f.st.Rollup(ctx, row.ID, 3600, t0.Add(-72*time.Hour), t0)
	if len(points) != 1 || points[0].Sent != 100 || points[0].Median == nil || *points[0].Median != 3 {
		t.Errorf("buckets = %+v", points)
	}
	if len(f.obs.rounds) != 0 {
		t.Errorf("%d older rounds reached the alarms", len(f.obs.rounds))
	}
	// A second run finds the span closed up to the oldest round and bucket: nothing is new, nothing changes.
	again, err := f.hub.AcceptHistory(ctx, f.path(), batch)
	if err != nil || again.Rounds != 0 || again.Buckets != 0 {
		t.Errorf("second run = %+v, %v; want nothing new", again, err)
	}
	// What is older still goes in: the span moves back with every delivery.
	older, err := f.hub.AcceptHistory(ctx, f.path(), HistoryBatch{CheckID: row.ID, Rounds: []Round{{At: first.Add(-10 * time.Minute), Sent: 5, RTTs: []float64{7}}}})
	if err != nil || older.Rounds != 1 {
		t.Errorf("an older delivery = %+v, %v; want 1 round", older, err)
	}
}

func TestHistoryOfARowWithoutRoundsReachesUpToNow(t *testing.T) {
	f := newFixture(t, nil)
	_, row := f.check("icmp", nil)
	res, err := f.hub.AcceptHistory(context.Background(), f.path(), HistoryBatch{CheckID: row.ID, Rounds: []Round{
		{At: t0.Add(-time.Second), Sent: 5, RTTs: []float64{1}},
		{At: t0.Add(time.Second), Sent: 5, RTTs: []float64{1}}, // lies in the future
	}})
	if err != nil || res.Rounds != 1 || res.Dropped != 1 {
		t.Errorf("result = %+v, %v; want 1 round, 1 dropped", res, err)
	}
}

func TestHistoryIsRefusedForForeignChecksAndWhenSwitchedOff(t *testing.T) {
	ctx := context.Background()
	f := newFixture(t, nil)
	c, row := f.check("icmp", nil)
	for _, id := range []int64{c.ID, 999} {
		_, err := f.hub.AcceptHistory(ctx, f.path(), HistoryBatch{CheckID: id, Rounds: []Round{{At: t0.Add(-time.Hour), Sent: 5}}})
		if err == nil || !strings.Contains(err.Error(), "is not measured by the satellite Office") {
			t.Errorf("check %d: %v, want the reason", id, err)
		}
	}
	if own, _ := f.st.Rounds(ctx, c.ID, t0.Add(-2*time.Hour), t0); len(own) != 0 {
		t.Errorf("history wrote %d rounds into the row of the server", len(own))
	}
	off := newFixture(t, map[string]string{"satellite.history": "off"})
	_, row = off.check("icmp", nil)
	if _, err := off.hub.HistoryPlan(ctx, off.path()); err == nil || !strings.Contains(err.Error(), "takes no older measurements") {
		t.Errorf("plan while off: %v", err)
	}
	if _, err := off.hub.AcceptHistory(ctx, off.path(), HistoryBatch{CheckID: row.ID}); err == nil || !strings.Contains(err.Error(), "satellite.history") {
		t.Errorf("delivery while off: %v, want the setting named", err)
	}
}
