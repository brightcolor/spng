package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/brightcolor/spng/internal/store"
)

// The tests run on machines of every kind: none of them counts as one with a Smokeping-ng server unless a test
// says so.
func init() { localServerData = func() string { return "" } }

func withLocalServerData(t *testing.T, dir string) {
	t.Helper()
	old := localServerData
	localServerData = func() string { return dir }
	t.Cleanup(func() { localServerData = old })
}

// historyServer answers the satellite like a server that measures 192.0.2.1 by ping over it and takes everything
// of the last day. posted counts the rounds that arrived.
type historyTestServer struct {
	*httptest.Server
	mu     sync.Mutex
	jobs   bool
	posted int
}

func newHistoryServer(t *testing.T, jobs bool) *historyTestServer {
	t.Helper()
	s := &historyTestServer{jobs: jobs}
	s.Server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		now := time.Now().UTC()
		switch {
		case r.URL.Path == "/api/v1/agent/jobs":
			_, _ = fmt.Fprintf(w, `{"jobs":[],"traces":[],"allowedNetworks":[],"pollSeconds":15,"pushSeconds":10,"bufferHours":24,"serverTime":%q,"maxClockSkewSeconds":30}`, now.Format(time.RFC3339Nano))
		case r.Method == http.MethodGet && r.URL.Path == "/api/v1/agent/history":
			list := "[]"
			if s.jobs {
				list = fmt.Sprintf(`[{"id":71,"kind":"icmp","address":"192.0.2.1","label":"Ping","roundsFrom":%q,"roundsBefore":%q,"levels":[]}]`,
					now.Add(-24*time.Hour).Format(time.RFC3339Nano), now.Format(time.RFC3339Nano))
			}
			_, _ = fmt.Fprintf(w, `{"jobs":%s,"maxBatchBytes":524288}`, list)
		case r.Method == http.MethodPost && r.URL.Path == "/api/v1/agent/history":
			var b struct {
				Rounds []json.RawMessage `json:"rounds"`
			}
			raw, _ := io.ReadAll(r.Body)
			_ = json.Unmarshal(raw, &b)
			s.mu.Lock()
			s.posted += len(b.Rounds)
			s.mu.Unlock()
			_, _ = fmt.Fprintf(w, `{"rounds":%d,"buckets":0,"dropped":0}`, len(b.Rounds))
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	t.Cleanup(s.Close)
	return s
}

// serverData makes the data folder of a server that measured 192.0.2.1 by ping five times in the last minutes.
func serverData(t *testing.T) string {
	t.Helper()
	ctx := context.Background()
	dir := t.TempDir()
	st, err := store.Open(filepath.Join(dir, "spng.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	host, _ := st.CreateTarget(ctx, store.Target{Kind: store.KindHost, Name: "shop", Address: "192.0.2.1"})
	c, err := st.CreateCheck(ctx, store.Check{TargetID: host.ID, Kind: "icmp", Enabled: true})
	if err != nil {
		t.Fatal(err)
	}
	for i := 1; i <= 5; i++ {
		if err := st.AppendRound(ctx, store.Round{CheckID: c.ID, At: time.Now().Add(-time.Duration(i) * time.Minute), Sent: 3, RTTs: []float64{1}}); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

func history(t *testing.T, args ...string) (int, string) {
	t.Helper()
	t.Setenv("SPNG_SATELLITE_SERVER", "")
	t.Setenv("SPNG_SATELLITE_TOKEN", "")
	t.Setenv("SPNG_SATELLITE_HISTORY", "")
	var out bytes.Buffer
	code := run(context.Background(), append([]string{"satellite", "history"}, args...), &out)
	return code, out.String()
}

func TestSatelliteHistoryHandsTheMeasurementsOfThisMachineOver(t *testing.T) {
	withInstalledAgentConfig(t, "")
	srv := newHistoryServer(t, true)
	dir := serverData(t)
	code, out := history(t, "--server", srv.URL, "--token", "spng_good", "--data-dir", dir, "--dry-run")
	if code != 0 || srv.posted != 0 || !strings.Contains(out, "PLAN Ping 192.0.2.1 (shop): 5 rounds and 0 condensed values") || !strings.Contains(out, "Dry run: nothing was sent.") {
		t.Fatalf("dry run: exit %d, %d rounds sent, output %q", code, srv.posted, out)
	}
	code, out = history(t, "--server", srv.URL, "--token", "spng_good", "--data-dir", dir)
	if code != 0 || srv.posted != 5 || !strings.Contains(out, "OK   Ping 192.0.2.1 (shop): 5 rounds and 0 condensed values are new on the server.") || !strings.Contains(out, "Done: 5 rounds") {
		t.Errorf("exit %d, %d rounds sent, output %q", code, srv.posted, out)
	}
	if strings.Contains(out, "spng_good") {
		t.Errorf("the output shows the token: %q", out)
	}
}

func TestSatelliteHistoryReadsTheInstalledSatelliteAndServer(t *testing.T) {
	srv := newHistoryServer(t, true)
	dir := serverData(t)
	conf := filepath.Join(t.TempDir(), "satellite.conf")
	writeFile(t, conf, "server = "+srv.URL+"\ntoken = spng_good\nhistory = "+dir+"\n")
	withInstalledAgentConfig(t, conf)
	if code, out := history(t); code != 0 || srv.posted != 5 {
		t.Errorf("with the folder from the configuration: exit %d, %d rounds sent, output %q", code, srv.posted, out)
	}
	writeFile(t, conf, "server = "+srv.URL+"\ntoken = spng_good\n")
	withLocalServerData(t, dir)
	if code, out := history(t); code != 0 || srv.posted != 10 {
		t.Errorf("with the installed server: exit %d, %d rounds sent, output %q", code, srv.posted, out)
	}
}

func TestSatelliteHistorySaysWhatIsMissing(t *testing.T) {
	withInstalledAgentConfig(t, "")
	srv := newHistoryServer(t, false)
	empty := t.TempDir()
	for _, c := range []struct {
		args []string
		want string
	}{
		{[]string{"--server", srv.URL, "--token", "spng_good"}, "no Smokeping-ng server was found on this machine. Give its data folder with --data-dir."},
		{[]string{"--server", srv.URL, "--token", "spng_good", "--data-dir", empty}, "holds no Smokeping-ng database (spng.db)"},
		{[]string{"--data-dir", empty}, "does not know its server"},
	} {
		if code, out := history(t, c.args...); code != 1 || !strings.Contains(out, c.want) {
			t.Errorf("%v: exit %d, output %q; want %q", c.args, code, out, c.want)
		}
	}
	code, out := history(t, "--server", srv.URL, "--token", "spng_good", "--data-dir", serverData(t))
	if code != 0 || !strings.Contains(out, "gave this satellite no checks yet") {
		t.Errorf("a satellite without checks: exit %d, output %q; want the next step", code, out)
	}
}

func TestSatelliteInstallTakesTheHistoryOfAServerOnThisMachine(t *testing.T) {
	withPingCheck(t, nil)
	srv := newHistoryServer(t, false)
	dir := serverData(t)
	install := func(extra ...string) (*recSystem, string) {
		rec := withSystem(t, true, "")
		var out bytes.Buffer
		args := append([]string{"satellite", "install", "--server", srv.URL, "--token", "spng_good", "--config", filepath.Join(t.TempDir(), "satellite.conf"), "--yes"}, extra...)
		if code := run(context.Background(), args, &out); code != 0 {
			t.Fatalf("exit %d: %s", code, out.String())
		}
		return rec, out.String()
	}
	if rec, out := install(); strings.Contains(rec.agentConfig, "history") || strings.Contains(out, "History:") {
		t.Errorf("a machine without a server: configuration %q, output %q", rec.agentConfig, out)
	}
	withLocalServerData(t, dir)
	rec, out := install()
	if !strings.Contains(rec.agentConfig, "history = "+dir+"\n") || !strings.Contains(out, "History: this machine runs a Smokeping-ng server ("+dir+")") {
		t.Errorf("a machine with a server: configuration %q, output %q; want the folder and the note", rec.agentConfig, out)
	}
	if rec, out := install("--history", "off"); strings.Contains(rec.agentConfig, "history") || strings.Contains(out, "History:") {
		t.Errorf("--history off: configuration %q, output %q", rec.agentConfig, out)
	}
	other := t.TempDir()
	if rec, _ := install("--history", other); !strings.Contains(rec.agentConfig, "history = "+other+"\n") {
		t.Errorf("--history with a folder: configuration %q", rec.agentConfig)
	}
}

func writeFile(t *testing.T, path, content string) {
	t.Helper()
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
}
