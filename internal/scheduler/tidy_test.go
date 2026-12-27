package scheduler

import (
	"context"
	"strings"
	"testing"

	"github.com/brightcolor/spng/internal/config"
	"github.com/brightcolor/spng/internal/store"
)

// brokenLevels are settings with a list of levels that store.ParseLevels refuses, as an older version could save it.
type brokenLevels struct{ config.Values }

func (b brokenLevels) List(key string) []string {
	if key == "retention.rollups" {
		return []string{"300:90", "300:91"}
	}
	return b.Values.List(key)
}

func TestTidyEmptiesTheTrashAlsoWhenCondensingIsNotPossible(t *testing.T) {
	e := newEnv(t, nil, map[string]string{"trash.keep_days": "1"})
	ctx := context.Background()
	tg, err := e.st.CreateTarget(ctx, store.Target{Kind: "folder", Name: "old"})
	if err != nil {
		t.Fatal(err)
	}
	if err := e.st.DeleteTarget(ctx, tg.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := e.st.DB().Exec("UPDATE targets SET deleted_at = 1"); err != nil {
		t.Fatal(err)
	}
	good := e.sched.values()
	e.sched.SetValues(brokenLevels{good})
	e.sched.tidy(ctx)
	var left int
	if err := e.st.DB().QueryRow("SELECT COUNT(*) FROM targets").Scan(&left); err != nil || left != 0 {
		t.Errorf("the trash must be emptied, %d items left (%v)", left, err)
	}
	problems := strings.Join(e.sched.Health().Problems, " ")
	if !strings.Contains(problems, "Old rounds are not condensed") || !strings.Contains(problems, "retention.rollups") {
		t.Errorf("the health must name the problem and the setting: %q", problems)
	}
	e.sched.SetValues(good)
	e.sched.tidy(ctx)
	if p := e.sched.Health().Problems; len(p) != 0 {
		t.Errorf("the problem must go away with the next good run: %v", p)
	}
}
