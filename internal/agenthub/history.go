package agenthub

import (
	"context"
	"fmt"
	"math"
	"time"

	"github.com/brightcolor/spng/internal/apperr"
	"github.com/brightcolor/spng/internal/config"
	"github.com/brightcolor/spng/internal/probe"
	"github.com/brightcolor/spng/internal/store"
)

// HistoryLevel says which condensed buckets of one level the server takes for a row: those that start at or after
// From and before Before.
type HistoryLevel struct {
	BucketSeconds int       `json:"bucketSeconds"`
	From          time.Time `json:"from"`
	Before        time.Time `json:"before"`
}

// HistoryJob is one row of a satellite with the span of older measurements the server takes for it. A machine
// that measured the same address with the same kind of check before it became a satellite fills the span.
type HistoryJob struct {
	ID      int64  `json:"id"`
	Kind    string `json:"kind"`
	Address string `json:"address"`
	// Label is what people see of the check, for example "TCP 22"; it tells two checks of one kind apart.
	Label string `json:"label"`
	// The server takes rounds with RoundsFrom <= at < RoundsBefore: after the oldest raw round it keeps and before
	// the oldest round it has of the row.
	RoundsFrom   time.Time      `json:"roundsFrom"`
	RoundsBefore time.Time      `json:"roundsBefore"`
	Levels       []HistoryLevel `json:"levels"`
}

// HistoryPlan is the answer to a satellite that asks which older measurements the server takes.
type HistoryPlan struct {
	Jobs          []HistoryJob `json:"jobs"`
	MaxBatchBytes int          `json:"maxBatchBytes"`
}

// HistoryRollup holds condensed buckets of one level.
type HistoryRollup struct {
	BucketSeconds int           `json:"bucketSeconds"`
	Points        []store.Point `json:"points"`
}

// HistoryBatch is one delivery of older measurements of one row.
type HistoryBatch struct {
	Version string          `json:"version"`
	CheckID int64           `json:"checkId"`
	Rounds  []Round         `json:"rounds"`
	Rollups []HistoryRollup `json:"rollups"`
}

// HistoryAccepted says what became of a delivery of older measurements. Dropped counts what lies outside the span
// the server takes; a round or bucket the server had already is neither new nor dropped.
type HistoryAccepted struct {
	Rounds  int `json:"rounds"`
	Buckets int `json:"buckets"`
	Dropped int `json:"dropped"`
}

func historyOff() error {
	return apperr.New("history_off", "This server takes no older measurements from satellites.",
		"An administrator of the server can allow it with the setting satellite.history.")
}

// historySpan is what the server takes for one row at one moment.
type historySpan struct {
	roundsFrom, roundsBefore time.Time
	levels                   []HistoryLevel
}

func floorTo(t time.Time, bucketSeconds int) time.Time {
	ms := int64(bucketSeconds) * 1000
	return time.UnixMilli(t.UnixMilli() - t.UnixMilli()%ms).UTC()
}

// span works out what the server takes for a row: only measurements older than everything it has of the row, so
// that handed-over history never changes or doubles what the satellite measured for the server, and nothing older
// than satellite.history_max_days or than the server would keep.
func (h *Hub) span(ctx context.Context, v config.Values, now time.Time, rowID int64) (historySpan, error) {
	oldest := now.Add(-time.Duration(v.Int("satellite.history_max_days")) * 24 * time.Hour)
	later := func(a, b time.Time) time.Time {
		if a.After(b) {
			return a
		}
		return b
	}
	sp := historySpan{roundsFrom: later(oldest, now.Add(-time.Duration(v.Int("retention.raw_days"))*24*time.Hour)), roundsBefore: now}
	if first, ok, err := h.st.OldestRound(ctx, rowID); err != nil {
		return sp, err
	} else if ok && first.Before(now) {
		sp.roundsBefore = first
	}
	levels, err := store.ParseLevels(v.List("retention.rollups"))
	if err != nil {
		return sp, err
	}
	for _, lv := range levels {
		l := HistoryLevel{BucketSeconds: lv.BucketSeconds, From: later(oldest, now.Add(-time.Duration(lv.RetentionDays)*24*time.Hour)),
			Before: floorTo(sp.roundsBefore, lv.BucketSeconds)}
		if first, ok, err := h.st.OldestRollup(ctx, rowID, lv.BucketSeconds); err != nil {
			return sp, err
		} else if ok && first.Before(l.Before) {
			l.Before = first
		}
		sp.levels = append(sp.levels, l)
	}
	return sp, nil
}

// HistoryPlan lists the rows of a satellite with the span of older measurements the server takes for each.
func (h *Hub) HistoryPlan(ctx context.Context, p store.Path) (HistoryPlan, error) {
	v := h.values()
	if v.String("satellite.history") != "on" {
		return HistoryPlan{}, historyOff()
	}
	now := h.now().UTC()
	checks, err := h.st.ListChecks(ctx)
	if err != nil {
		return HistoryPlan{}, err
	}
	targets, err := h.st.ListTargets(ctx)
	if err != nil {
		return HistoryPlan{}, err
	}
	hosts := map[int64]string{}
	for _, t := range targets {
		if t.Kind == store.KindHost {
			hosts[t.ID] = t.Address
		}
	}
	byID := make(map[int64]store.Check, len(checks))
	for _, c := range checks {
		byID[c.ID] = c
	}
	out := HistoryPlan{Jobs: []HistoryJob{}, MaxBatchBytes: DefaultMaxBatchBytes}
	for _, row := range checks {
		parent, ok := byID[row.ParentID]
		address, isHost := hosts[row.TargetID]
		if row.ParentID == 0 || row.PathID != p.ID || !ok || !isHost {
			continue
		}
		sp, err := h.span(ctx, v, now, row.ID)
		if err != nil {
			return HistoryPlan{}, err
		}
		out.Jobs = append(out.Jobs, HistoryJob{ID: row.ID, Kind: parent.Kind, Address: address, Label: config.CheckLabel(parent.Kind, parent.Settings, address),
			RoundsFrom: sp.roundsFrom, RoundsBefore: sp.roundsBefore, Levels: sp.levels})
	}
	return out, nil
}

func sound(values []float64) bool {
	for _, v := range values {
		if v < 0 || math.IsNaN(v) || math.IsInf(v, 0) {
			return false
		}
	}
	return true
}

// AcceptHistory stores older measurements of one row of a satellite. It takes only what lies inside the span of
// the row and never replaces a round or bucket the server has. No alarm hears of them.
func (h *Hub) AcceptHistory(ctx context.Context, p store.Path, b HistoryBatch) (HistoryAccepted, error) {
	v := h.values()
	if v.String("satellite.history") != "on" {
		return HistoryAccepted{}, historyOff()
	}
	row, err := h.st.GetCheck(ctx, b.CheckID)
	if err != nil || row.ParentID == 0 || row.PathID != p.ID {
		return HistoryAccepted{}, apperr.New("history_foreign_check",
			fmt.Sprintf("The check %d is not measured by the satellite %s, so the server takes no older measurements for it.", b.CheckID, p.Name),
			"Ask the server again which checks the satellite measures (spng satellite history).")
	}
	sp, err := h.span(ctx, v, h.now().UTC(), row.ID)
	if err != nil {
		return HistoryAccepted{}, err
	}
	var res HistoryAccepted
	for _, level := range b.Rollups {
		var span *HistoryLevel
		for i := range sp.levels {
			if sp.levels[i].BucketSeconds == level.BucketSeconds {
				span = &sp.levels[i]
			}
		}
		var keep []store.Point
		for _, pt := range level.Points {
			at := pt.At.UTC()
			if span == nil || at.Before(span.From) || !at.Before(span.Before) || !at.Equal(floorTo(at, level.BucketSeconds)) ||
				pt.Sent < 0 || pt.Loss < 0 || pt.Loss > 1 || math.IsNaN(pt.Loss) || !sound(pt.Ranks) || (pt.Median != nil && !sound([]float64{*pt.Median})) {
				res.Dropped++
				continue
			}
			pt.At = at
			keep = append(keep, pt)
		}
		if len(keep) == 0 {
			continue
		}
		added, err := h.st.ImportRollups(ctx, row.ID, level.BucketSeconds, keep)
		if err != nil {
			return HistoryAccepted{}, err
		}
		res.Buckets += added
	}
	var keep []store.Round
	for _, r := range b.Rounds {
		at := r.At.UTC()
		if r.Sent <= 0 || len(r.RTTs) > r.Sent || !sound(r.RTTs) || at.Before(sp.roundsFrom) || !at.Before(sp.roundsBefore) {
			res.Dropped++
			continue
		}
		keep = append(keep, store.Round{CheckID: row.ID, At: at, Sent: r.Sent, RTTs: r.RTTs, Stages: probe.CleanStages(r.Stages)})
	}
	if len(keep) > 0 {
		added, err := h.st.AddOlderRounds(ctx, keep)
		if err != nil {
			return HistoryAccepted{}, err
		}
		res.Rounds = added
	}
	h.log.Info("A satellite handed over older measurements of a check.", "path", p.Name, "check", row.ID, "rounds", res.Rounds, "buckets", res.Buckets, "dropped", res.Dropped)
	return res, nil
}
