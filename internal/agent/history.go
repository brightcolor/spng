package agent

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/brightcolor/spng/internal/agenthub"
	"github.com/brightcolor/spng/internal/config"
	"github.com/brightcolor/spng/internal/store"
)

// HistoryServer is what handing over older measurements needs of the server.
type HistoryServer interface {
	HistoryPlan(ctx context.Context) (agenthub.HistoryPlan, error)
	PushHistory(ctx context.Context, b agenthub.HistoryBatch) (agenthub.HistoryAccepted, error)
}

// Measured is what handing over older measurements reads of the Smokeping-ng server on this machine.
type Measured interface {
	ListTargets(ctx context.Context) ([]store.Target, error)
	ListChecks(ctx context.Context) ([]store.Check, error)
	Rounds(ctx context.Context, checkID int64, from, to time.Time) ([]store.Round, error)
	Rollup(ctx context.Context, checkID int64, bucketSeconds int, from, to time.Time) ([]store.Point, error)
}

// HistoryOptions steer one run.
type HistoryOptions struct {
	// DryRun counts what would be handed over and sends nothing.
	DryRun bool
	// Only limits the run to these checks of the server; nil takes every check of the satellite.
	Only map[int64]bool
	// Version is the version of this program.
	Version string
}

// HistoryLine says what became of one check the satellite measures for the server.
type HistoryLine struct {
	Job agenthub.HistoryJob
	// Host and LocalCheck name the check of this machine that measured the same; LocalCheck is 0 without one.
	Host       string
	LocalCheck int64
	// Skipped says why nothing was handed over for the check.
	Skipped string
	// Found counts what this machine holds inside the span the server takes; Added what was new to the server.
	FoundRounds, FoundBuckets int
	AddedRounds, AddedBuckets int
	Dropped                   int
}

// HistoryReport is the result of one run.
type HistoryReport struct {
	Lines []HistoryLine
}

// Added sums up what was new to the server.
func (r HistoryReport) Added() (rounds, buckets int) {
	for _, l := range r.Lines {
		rounds += l.AddedRounds
		buckets += l.AddedBuckets
	}
	return rounds, buckets
}

func historyKey(address, kind, label string) string {
	return strings.ToLower(strings.TrimSpace(address)) + "\x00" + kind + "\x00" + label
}

// TransferHistory hands the measurements this machine took as a Smokeping-ng server to the server it now measures
// for as a satellite. A check of the satellite gets the history of the local check with the same address, kind and
// label. The server takes only what is older than everything it has of a check, so a second run sends what the
// first one did not finish and changes nothing else. Deliveries go newest first, which lets an interrupted run
// continue where it stopped.
func TransferHistory(ctx context.Context, srv HistoryServer, local Measured, o HistoryOptions) (HistoryReport, error) {
	plan, err := srv.HistoryPlan(ctx)
	if err != nil {
		return HistoryReport{}, err
	}
	targets, err := local.ListTargets(ctx)
	if err != nil {
		return HistoryReport{}, err
	}
	checks, err := local.ListChecks(ctx)
	if err != nil {
		return HistoryReport{}, err
	}
	hosts := map[int64]store.Target{}
	for _, t := range targets {
		if t.Kind == store.KindHost {
			hosts[t.ID] = t
		}
	}
	// The check itself holds what the server of this machine measured; its rows for other places stay out.
	own := map[string][]store.Check{}
	for _, c := range checks {
		host, ok := hosts[c.TargetID]
		if c.ParentID != 0 || !ok {
			continue
		}
		key := historyKey(host.Address, c.Kind, config.CheckLabel(c.Kind, c.Settings, host.Address))
		own[key] = append(own[key], c)
	}
	most := plan.MaxBatchBytes
	if most <= 0 {
		most = agenthub.DefaultMaxBatchBytes
	}
	var rep HistoryReport
	for _, job := range plan.Jobs {
		if o.Only != nil && !o.Only[job.ID] {
			continue
		}
		line := HistoryLine{Job: job}
		found := own[historyKey(job.Address, job.Kind, job.Label)]
		switch len(found) {
		case 0:
			line.Skipped = "This machine has no check of this kind for the address."
		case 1:
			line.LocalCheck, line.Host = found[0].ID, hosts[found[0].TargetID].Name
			if err := transferCheck(ctx, srv, local, o, most, &line); err != nil {
				rep.Lines = append(rep.Lines, line)
				return rep, err
			}
		default:
			line.Skipped = fmt.Sprintf("%d checks of this machine measure the address with this kind and name, so it is not clear whose history belongs here.", len(found))
		}
		rep.Lines = append(rep.Lines, line)
	}
	return rep, nil
}

// transferCheck hands over the condensed buckets and then the rounds of one check, newest first.
func transferCheck(ctx context.Context, srv HistoryServer, local Measured, o HistoryOptions, most int, line *HistoryLine) error {
	job := line.Job
	send := func(b agenthub.HistoryBatch) error {
		if o.DryRun {
			return nil
		}
		b.Version, b.CheckID = o.Version, job.ID
		res, err := srv.PushHistory(ctx, b)
		line.AddedRounds += res.Rounds
		line.AddedBuckets += res.Buckets
		line.Dropped += res.Dropped
		return err
	}
	for _, lv := range job.Levels {
		if !lv.From.Before(lv.Before) {
			continue
		}
		points, err := local.Rollup(ctx, line.LocalCheck, lv.BucketSeconds, lv.From, lv.Before)
		if err != nil {
			return err
		}
		line.FoundBuckets += len(points)
		for rest := newestFirst(points); len(rest) > 0; {
			var now []store.Point
			now, rest = within(rest, most)
			if err := send(agenthub.HistoryBatch{Rollups: []agenthub.HistoryRollup{{BucketSeconds: lv.BucketSeconds, Points: now}}}); err != nil {
				return err
			}
		}
	}
	if !job.RoundsFrom.Before(job.RoundsBefore) {
		return nil
	}
	stored, err := local.Rounds(ctx, line.LocalCheck, job.RoundsFrom, job.RoundsBefore)
	if err != nil {
		return err
	}
	rounds := make([]agenthub.Round, 0, len(stored))
	for _, r := range stored {
		rounds = append(rounds, agenthub.Round{At: r.At, Sent: r.Sent, RTTs: r.RTTs, Stages: r.Stages})
	}
	line.FoundRounds = len(rounds)
	for rest := newestFirst(rounds); len(rest) > 0; {
		var now []agenthub.Round
		now, rest = within(rest, most)
		if err := send(agenthub.HistoryBatch{Rounds: now}); err != nil {
			return err
		}
	}
	return nil
}

func newestFirst[T any](in []T) []T {
	out := make([]T, len(in))
	for i, v := range in {
		out[len(in)-1-i] = v
	}
	return out
}

// historyEnvelopeBytes is the room a delivery keeps for everything around its list of rounds or buckets.
const historyEnvelopeBytes = 512

// within takes items from the front while they stay within most bytes as JSON; it takes at least one.
func within[T any](items []T, most int) ([]T, []T) {
	size, n := historyEnvelopeBytes, 0
	for n < len(items) {
		raw, _ := json.Marshal(items[n])
		if n > 0 && size+len(raw)+1 > most {
			break
		}
		size += len(raw) + 1
		n++
	}
	return items[:n:n], items[n:]
}
