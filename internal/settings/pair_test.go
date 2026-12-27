package settings

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/brightcolor/spng/internal/store"
)

func TestResetKeepsPairsOfLimitsInOrder(t *testing.T) {
	st, err := store.Open(filepath.Join(t.TempDir(), "spng.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	m, err := New(t.Context(), st, "", func(string) string { return "" })
	if err != nil {
		t.Fatal(err)
	}
	for _, kv := range [][2]string{{"status.degraded_loss_percent", "1"}, {"status.down_loss_percent", "2"}} {
		if err := m.Set(t.Context(), kv[0], kv[1]); err != nil {
			t.Fatal(err)
		}
	}
	err = m.Reset(t.Context(), "status.degraded_loss_percent") // the default is above 2
	if err == nil || !strings.Contains(err.Error(), "status.down_loss_percent") {
		t.Errorf("the reset must name the other limit, got %v", err)
	}
	if got := m.Current().Int("status.degraded_loss_percent"); got != 1 {
		t.Errorf("a refused reset changes nothing, got %d", got)
	}
	if err := m.Reset(t.Context(), "status.down_loss_percent"); err != nil {
		t.Errorf("the reset of the upper limit fits: %v", err)
	}
	if err := m.Reset(t.Context(), "status.degraded_loss_percent"); err != nil {
		t.Errorf("then the lower one fits as well: %v", err)
	}
}
