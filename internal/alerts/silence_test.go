package alerts

import (
	"testing"

	"github.com/brightcolor/spng/internal/store"
)

func TestALatencyRuleWaitsDuringAnOutageThatALossRuleReports(t *testing.T) {
	for _, tc := range []struct {
		setting  string
		withLoss bool
		want     int
	}{
		{"covered", true, 1}, {"covered", false, 1}, {"raise", true, 2}, {"quiet", true, 1}, {"quiet", false, 0},
	} {
		f := newFixture(t)
		f.e.SetValues(values(t, map[string]string{"alerts.median_without_answers": tc.setting}))
		_, ping := f.host(0, "router")
		f.rule(store.AlertRule{Metric: store.MetricMedian, RaiseAbove: 100, RaiseRounds: 2, ClearBelow: 80, ClearRounds: 1})
		if tc.withLoss {
			f.rule(store.AlertRule{Metric: store.MetricLoss, RaiseAbove: 50, RaiseRounds: 2, ClearBelow: 10, ClearRounds: 1})
		}
		for i := 0; i < 4; i++ {
			f.observe(lostAll(ping.ID))
		}
		if n := len(f.active()); n != tc.want {
			t.Errorf("%s, loss rule %v: %d alarms, want %d", tc.setting, tc.withLoss, n, tc.want)
		}
	}
}
