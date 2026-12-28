package agent

import (
	"context"
	"errors"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/brightcolor/spng/internal/agenthub"
	"github.com/brightcolor/spng/internal/probe"
	"github.com/brightcolor/spng/internal/scheduler"
	"github.com/brightcolor/spng/internal/store"
	"github.com/brightcolor/spng/internal/trace"
)

// historyServer plays the server: it hands out a plan and remembers every delivery.
type historyServer struct {
	plan    agenthub.HistoryPlan
	planErr error
	failAt  int // the delivery that fails; 0 fails none
	batches []agenthub.HistoryBatch
}

func (f *historyServer) HistoryPlan(context.Context) (agenthub.HistoryPlan, error) {
	return f.plan, f.planErr
}

func (f *historyServer) PushHistory(_ context.Context, b agenthub.HistoryBatch) (agenthub.HistoryAccepted, error) {
	if f.failAt > 0 && len(f.batches)+1 == f.failAt {
		return agenthub.HistoryAccepted{}, errors.New("the server went away")
	}
	f.batches = append(f.batches, b)
	res := agenthub.HistoryAccepted{Rounds: len(b.Rounds)}
	for _, l := range b.Rollups {
		res.Buckets += len(l.Points)
	}
	return res, nil
}

var joinedAt = time.Date(2026, 3, 10, 12, 0, 0, 0, time.UTC)

// measuredHere builds the database of a server that measured a router by ping and by TCP 22 and a printer by ping:
// forty rounds a minute apart and three hourly buckets each, all before joinedAt.
func measuredHere(t *testing.T) (*store.Store, map[string]int64) {
	t.Helper()
	ctx := context.Background()
	st, err := store.Open(filepath.Join(t.TempDir(), "spng.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	ids := map[string]int64{}
	add := func(name, address, kind string, settings map[string]any) {
		host, err := st.CreateTarget(ctx, store.Target{Kind: store.KindHost, Name: name + " " + kind, Address: address})
		if err != nil {
			t.Fatal(err)
		}
		c, err := st.CreateCheck(ctx, store.Check{TargetID: host.ID, Kind: kind, Enabled: true, Settings: settings})
		if err != nil {
			t.Fatal(err)
		}
		ids[name+"/"+kind] = c.ID
		var rounds []store.Round
		for i := 1; i <= 40; i++ {
			rounds = append(rounds, store.Round{CheckID: c.ID, At: joinedAt.Add(-time.Duration(i) * time.Minute), Sent: 3, RTTs: []float64{1, 2, float64(i)}})
		}
		if err := st.AppendRounds(ctx, rounds); err != nil {
			t.Fatal(err)
		}
		var points []store.Point
		for i := 1; i <= 3; i++ {
			points = append(points, store.Point{At: joinedAt.Add(-time.Duration(i) * time.Hour), Sent: 180, Loss: 0.1, Ranks: []float64{1, 2}})
		}
		if _, err := st.ImportRollups(ctx, c.ID, 3600, points); err != nil {
			t.Fatal(err)
		}
	}
	add("router", "192.0.2.1", "icmp", nil)
	add("router", "192.0.2.1", "tcp", map[string]any{"port": 22})
	add("printer", "192.0.2.2", "icmp", nil)
	return st, ids
}

func jobFor(id int64, kind, address, label string) agenthub.HistoryJob {
	return agenthub.HistoryJob{ID: id, Kind: kind, Address: address, Label: label,
		RoundsFrom: joinedAt.Add(-30 * time.Minute), RoundsBefore: joinedAt.Add(-10 * time.Minute),
		Levels: []agenthub.HistoryLevel{{BucketSeconds: 3600, From: joinedAt.Add(-2 * time.Hour), Before: joinedAt}}}
}

func TestHistoryGoesToTheCheckWithTheSameAddressKindAndLabel(t *testing.T) {
	local, ids := measuredHere(t)
	srv := &historyServer{plan: agenthub.HistoryPlan{Jobs: []agenthub.HistoryJob{
		jobFor(71, "icmp", " 192.0.2.1 ", "Ping"),
		jobFor(72, "tcp", "192.0.2.1", "TCP 22"),
		jobFor(73, "tcp", "192.0.2.1", "TCP 443"), // this machine measured another port
		jobFor(74, "icmp", "192.0.2.9", "Ping"),   // this machine never measured the address
	}}}
	rep, err := TransferHistory(context.Background(), srv, local, HistoryOptions{Version: "1.2.3"})
	if err != nil || len(rep.Lines) != 4 {
		t.Fatalf("report = %+v, %v", rep, err)
	}
	for i, want := range []int64{ids["router/icmp"], ids["router/tcp"], 0, 0} {
		l := rep.Lines[i]
		if l.LocalCheck != want || (want == 0) != (l.Skipped != "") {
			t.Errorf("job %d: local check %d, skipped %q; want check %d", l.Job.ID, l.LocalCheck, l.Skipped, want)
		}
	}
	if l := rep.Lines[0]; l.FoundRounds != 20 || l.FoundBuckets != 2 || l.AddedRounds != 20 || l.AddedBuckets != 2 || l.Host != "router icmp" {
		t.Errorf("line of the ping = %+v, want the 20 rounds and 2 buckets of the span", l)
	}
	if !strings.Contains(rep.Lines[3].Skipped, "no check of this kind for the address") {
		t.Errorf("reason = %q", rep.Lines[3].Skipped)
	}
	if rounds, buckets := rep.Added(); rounds != 40 || buckets != 4 {
		t.Errorf("added %d rounds and %d buckets, want 40 and 4", rounds, buckets)
	}
	// The buckets go first, then the rounds, each newest first, so that an interrupted run continues below.
	if len(srv.batches) != 4 {
		t.Fatalf("%d deliveries, want buckets and rounds for two checks", len(srv.batches))
	}
	first, second := srv.batches[0], srv.batches[1]
	if first.CheckID != 71 || first.Version != "1.2.3" || len(first.Rounds) != 0 || len(first.Rollups) != 1 ||
		!first.Rollups[0].Points[0].At.Equal(joinedAt.Add(-time.Hour)) || !first.Rollups[0].Points[1].At.Equal(joinedAt.Add(-2*time.Hour)) {
		t.Errorf("first delivery = %+v, want the buckets of check 71, newest first", first)
	}
	if second.CheckID != 71 || len(second.Rounds) != 20 || !second.Rounds[0].At.Equal(joinedAt.Add(-11*time.Minute)) || !second.Rounds[19].At.Equal(joinedAt.Add(-30*time.Minute)) {
		t.Errorf("second delivery = %d rounds from %v, want the rounds newest first", len(second.Rounds), second.Rounds[0].At)
	}
}

func TestHistoryIsNotGuessedBetweenTwoChecksThatLookAlike(t *testing.T) {
	local, _ := measuredHere(t)
	ctx := context.Background()
	twin, _ := local.CreateTarget(ctx, store.Target{Kind: store.KindHost, Name: "router again", Address: "192.0.2.1"})
	if _, err := local.CreateCheck(ctx, store.Check{TargetID: twin.ID, Kind: "icmp", Enabled: true}); err != nil {
		t.Fatal(err)
	}
	srv := &historyServer{plan: agenthub.HistoryPlan{Jobs: []agenthub.HistoryJob{jobFor(71, "icmp", "192.0.2.1", "Ping")}}}
	rep, err := TransferHistory(ctx, srv, local, HistoryOptions{})
	if err != nil || len(srv.batches) != 0 || !strings.Contains(rep.Lines[0].Skipped, "2 checks of this machine") {
		t.Errorf("report = %+v, %v, %d deliveries; want the check skipped with the reason", rep, err, len(srv.batches))
	}
}

func TestADryRunCountsAndSendsNothing(t *testing.T) {
	local, _ := measuredHere(t)
	srv := &historyServer{plan: agenthub.HistoryPlan{Jobs: []agenthub.HistoryJob{jobFor(71, "icmp", "192.0.2.1", "Ping")}}}
	rep, err := TransferHistory(context.Background(), srv, local, HistoryOptions{DryRun: true})
	if err != nil || len(srv.batches) != 0 || rep.Lines[0].FoundRounds != 20 || rep.Lines[0].FoundBuckets != 2 || rep.Lines[0].AddedRounds != 0 {
		t.Errorf("report = %+v, %v, %d deliveries", rep, err, len(srv.batches))
	}
}

func TestHistoryStaysBelowTheLargestDeliveryAndKeepsToTheChosenChecks(t *testing.T) {
	local, _ := measuredHere(t)
	srv := &historyServer{plan: agenthub.HistoryPlan{MaxBatchBytes: 1200, Jobs: []agenthub.HistoryJob{
		jobFor(71, "icmp", "192.0.2.1", "Ping"), jobFor(75, "icmp", "192.0.2.2", "Ping")}}}
	rep, err := TransferHistory(context.Background(), srv, local, HistoryOptions{Only: map[int64]bool{75: true}})
	if err != nil || len(rep.Lines) != 1 || rep.Lines[0].Job.ID != 75 || rep.Lines[0].AddedRounds != 20 {
		t.Fatalf("report = %+v, %v; want the chosen check alone", rep, err)
	}
	var last time.Time
	parts := 0
	for _, b := range srv.batches {
		if len(b.Rounds) == 0 {
			continue
		}
		parts++
		for _, r := range b.Rounds {
			if !last.IsZero() && !r.At.Before(last) {
				t.Fatalf("round %v follows %v: the order across deliveries must stay newest first", r.At, last)
			}
			last = r.At
		}
	}
	if parts < 2 {
		t.Errorf("%d deliveries of rounds, want the rounds split to stay below the limit", parts)
	}
}

func TestAnInterruptedRunReportsWhatArrived(t *testing.T) {
	local, _ := measuredHere(t)
	srv := &historyServer{failAt: 2, plan: agenthub.HistoryPlan{Jobs: []agenthub.HistoryJob{jobFor(71, "icmp", "192.0.2.1", "Ping")}}}
	rep, err := TransferHistory(context.Background(), srv, local, HistoryOptions{})
	if err == nil || len(rep.Lines) != 1 || rep.Lines[0].AddedBuckets != 2 || rep.Lines[0].AddedRounds != 0 {
		t.Errorf("report = %+v, %v; want the error and the buckets that arrived", rep, err)
	}
	if _, err := TransferHistory(context.Background(), &historyServer{planErr: errors.New("history is off")}, local, HistoryOptions{}); err == nil {
		t.Error("a refused plan gave no error")
	}
}

func TestTheHistoryFolderComesFromFileEnvironmentAndFlags(t *testing.T) {
	none := func(string) string { return "" }
	file := "server = https://spng.example.org\ntoken = spng_a\nhistory = /var/lib/spng\n"
	c, err := Parse(file, none, Config{})
	if err != nil || c.History != "/var/lib/spng" {
		t.Fatalf("config = %+v, %v", c, err)
	}
	if again, err := Parse(c.Content(), none, Config{}); err != nil || again.History != c.History {
		t.Errorf("round trip = %+v, %v", again, err)
	}
	if c, _ := Parse(file, func(k string) string { return map[string]string{EnvHistory: "/srv/spng"}[k] }, Config{}); c.History != "/srv/spng" {
		t.Errorf("environment must win over the file: %+v", c)
	}
	for _, off := range []string{"off", " OFF "} {
		if c, _ := Parse(file, none, Config{History: off}); c.History != "" {
			t.Errorf("--history %q left %q, want nothing handed over", off, c.History)
		}
	}
	if strings.Contains((Config{Server: "https://x", Token: "spng_a"}).Content(), "history") {
		t.Error("a satellite without a history folder writes the line")
	}
}

func TestTheRunnerAsksForHistoryOncePerCheck(t *testing.T) {
	srv := &fakeServer{jobs: agenthub.Jobs{PollSeconds: 15, PushSeconds: 10, BufferHours: 24, Jobs: []agenthub.Job{{ID: 7, Kind: "icmp", Address: "192.0.2.1", StepSeconds: 60}}}}
	f := &probe.Fake{Results: []probe.Result{{Sent: 3, RTTs: []time.Duration{time.Millisecond}}}}
	r := NewRunner(srv, map[string]probe.Probe{"icmp": f}, &trace.Fake{}, nil, scheduler.NewFakeClock(t0), "test")
	asked := make(chan map[int64]bool, 4)
	r.SetHistory(func(_ context.Context, only map[int64]bool) { asked <- only })
	ctx, cancel := context.WithCancel(context.Background())
	var wg sync.WaitGroup
	r.refresh(ctx, &wg)
	r.refresh(ctx, &wg)
	srv.mu.Lock()
	srv.jobs.Jobs = append(srv.jobs.Jobs, agenthub.Job{ID: 8, Kind: "icmp", Address: "192.0.2.2", StepSeconds: 60})
	srv.mu.Unlock()
	r.refresh(ctx, &wg)
	// Each call runs on its own; which of the two arrives first is open.
	first, second := <-asked, <-asked
	if len(first) != 1 || len(second) != 1 || !(first[7] && second[8] || first[8] && second[7]) {
		t.Errorf("asked for %v and %v; want check 7 alone and check 8 alone", first, second)
	}
	select {
	case more := <-asked:
		t.Errorf("asked again for %v", more)
	case <-time.After(50 * time.Millisecond):
	}
	cancel()
	wg.Wait()
}
