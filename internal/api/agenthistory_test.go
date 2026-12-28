package api

import (
	"context"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/brightcolor/spng/internal/agent"
	"github.com/brightcolor/spng/internal/agenthub"
	"github.com/brightcolor/spng/internal/store"
)

// A machine that measured a host as a server joins as a satellite: its rounds and condensed values from before
// reach the row of the satellite, and what the satellite measured for the server stays as it is.
func TestAJoiningServerHandsItsMeasurementsOver(t *testing.T) {
	ctx := context.Background()
	h := newHarnessWith(t, func(d *Deps) {
		hub := agenthub.New(d.Store, plainOptions{}, d.Settings.Current(), time.Now)
		d.Settings.OnChange(hub.SetValues) // as spng serve wires it
		d.Agents = hub
	})
	h.setup()
	token, _, row := h.agentWithCheck()
	now := time.Now().UTC()
	own := now.Add(-10 * time.Minute)
	if err := h.st.AppendRound(ctx, store.Round{CheckID: row, At: own, Sent: 3, RTTs: []float64{50}}); err != nil {
		t.Fatal(err)
	}

	local, err := store.Open(filepath.Join(t.TempDir(), "spng.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer local.Close()
	host, _ := local.CreateTarget(ctx, store.Target{Kind: store.KindHost, Name: "shop", Address: "192.0.2.1"})
	c, err := local.CreateCheck(ctx, store.Check{TargetID: host.ID, Kind: "icmp", Enabled: true})
	if err != nil {
		t.Fatal(err)
	}
	var rounds []store.Round
	for i := 0; i < 60; i++ { // one a minute: twenty after the first own round of the server, forty before
		rounds = append(rounds, store.Round{CheckID: c.ID, At: now.Add(-time.Duration(i)*time.Minute - 30*time.Second), Sent: 3, RTTs: []float64{1, 2}})
	}
	if err := local.AppendRounds(ctx, rounds); err != nil {
		t.Fatal(err)
	}
	day := now.Truncate(24 * time.Hour)
	if _, err := local.ImportRollups(ctx, c.ID, 86400, []store.Point{{At: day.Add(-48 * time.Hour), Sent: 900, Loss: 0.25}, {At: day.Add(-24 * time.Hour), Sent: 900}}); err != nil {
		t.Fatal(err)
	}

	client := agent.NewClient(agent.Config{Server: h.srv.URL, Token: token}, "test", 10*time.Second)
	for run, want := range [][2]int{{50, 2}, {0, 0}} {
		rep, err := agent.TransferHistory(ctx, client, local, agent.HistoryOptions{Version: "test"})
		if err != nil || len(rep.Lines) != 1 || rep.Lines[0].LocalCheck != c.ID {
			t.Fatalf("run %d: report = %+v, %v", run, rep, err)
		}
		if r, b := rep.Added(); r != want[0] || b != want[1] {
			t.Errorf("run %d: %d rounds and %d condensed values were new, want %d and %d", run, r, b, want[0], want[1])
		}
	}
	stored, _ := h.st.Rounds(ctx, row, now.Add(-2*time.Hour), now)
	if len(stored) != 51 || !stored[50].At.Equal(own.Truncate(time.Millisecond)) || stored[50].RTTs[0] != 50 {
		t.Errorf("the row holds %d rounds, want the 50 older ones and the own round last and untouched", len(stored))
	}
	if points, _ := h.st.Rollup(ctx, row, 86400, day.Add(-72*time.Hour), now); len(points) != 2 || points[0].Loss != 0.25 {
		t.Errorf("condensed values = %+v", points)
	}

	resp, out := h.agentCall("GET", "/api/v1/agent/history", "spng_wrong", nil)
	if resp.StatusCode != 401 {
		t.Errorf("a wrong token = %d %v", resp.StatusCode, out)
	}
	resp, out = h.agentCall("POST", "/api/v1/agent/history", token, map[string]any{"checkId": 99999, "rounds": []any{}})
	if resp.StatusCode != 404 || !strings.Contains(errMessage(out), "is not measured by the satellite") {
		t.Errorf("a foreign check = %d %v", resp.StatusCode, out)
	}
	h.call("PUT", "/api/v1/settings/satellite.history", map[string]any{"value": "off"})
	resp, out = h.agentCall("GET", "/api/v1/agent/history", token, nil)
	if resp.StatusCode != 403 || !strings.Contains(errMessage(out), "takes no older measurements") {
		t.Errorf("switched off = %d %v, want 403 with the reason", resp.StatusCode, out)
	}
}
