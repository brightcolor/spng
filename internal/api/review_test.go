package api

import (
	"strings"
	"testing"
)

func errorCode(out map[string]any) string {
	e, _ := out["error"].(map[string]any)
	code, _ := e["code"].(string)
	return code
}

func TestAWrongJSONTypeNamesTheFieldAndTheTypeItNeeds(t *testing.T) {
	h := newHarness(t)
	h.setup()
	for _, tc := range []struct {
		method, path string
		body         map[string]any
		want         []string
	}{
		{"PUT", "/api/v1/settings/auth.max_concurrent_logins", map[string]any{"value": 4}, []string{`"value"`, "text", "number"}},
		{"POST", "/api/v1/alert-rules", map[string]any{"metric": "loss", "raiseAbove": "20"}, []string{`"raiseAbove"`, "number", "text"}},
		{"POST", "/api/v1/targets", map[string]any{"kind": "host", "name": true}, []string{`"name"`, "text", "true or false"}},
	} {
		resp, out := h.call(tc.method, tc.path, tc.body)
		if resp.StatusCode != 400 || errorCode(out) != "wrong_type" {
			t.Errorf("%s = %d %v, want 400 wrong_type", tc.path, resp.StatusCode, out)
		}
		for _, w := range tc.want {
			if !strings.Contains(errMessage(out), w) {
				t.Errorf("%s: the message %q lacks %s", tc.path, errMessage(out), w)
			}
		}
	}
}

func TestAnUnknownFieldIsRefusedWithItsName(t *testing.T) {
	h := newHarness(t)
	h.setup()
	id := h.hostAt("Router", "192.0.2.1")
	resp, out := h.call("PATCH", "/api/v1/targets/"+itoa(id), map[string]any{"name": "New", "kind": "folder"})
	if resp.StatusCode != 400 || errorCode(out) != "unknown_field" || !strings.Contains(errMessage(out), `"kind"`) {
		t.Errorf("= %d %v, want a refusal that names the field", resp.StatusCode, out)
	}
	if tg, _ := h.st.GetTarget(t.Context(), id); tg.Name != "Router" {
		t.Errorf("a refused request must change nothing, name = %q", tg.Name)
	}
}

func TestACheckWithTheSameSettingsIsRefused(t *testing.T) {
	h := newHarness(t)
	h.setup()
	id := h.hostAt("Router", "192.0.2.1")
	url := "/api/v1/targets/" + itoa(id) + "/checks"
	add := func(body map[string]any) (int, map[string]any) {
		resp, out := h.call("POST", url, body)
		return resp.StatusCode, out
	}
	if code, out := add(map[string]any{"kind": "tcp", "settings": map[string]any{"port": 443}}); code != 201 {
		t.Fatalf("first = %d %v", code, out)
	}
	code, out := add(map[string]any{"kind": "tcp", "stepSeconds": 60, "settings": map[string]any{"port": "443"}})
	if code != 409 || errorCode(out) != "duplicate_check" || !strings.Contains(errMessage(out), "TCP 443") {
		t.Errorf("second = %d %v, want 409 duplicate_check with the label", code, out)
	}
	if code, _ := add(map[string]any{"kind": "icmp"}); code != 201 {
		t.Errorf("a ping = %d", code)
	}
	if code, _ := add(map[string]any{"kind": "icmp"}); code != 409 {
		t.Errorf("a second ping with the same settings = %d, want 409", code)
	}
	if code, _ := add(map[string]any{"kind": "icmp", "settings": map[string]any{"ipVersion": "6"}}); code != 201 {
		t.Errorf("a ping over another IP version measures something else = %d, want 201", code)
	}
}

func TestSealedSettingsAreComparedByTheirContent(t *testing.T) {
	h := newHarness(t)
	h.setup()
	id := h.hostAt("Shop", "192.0.2.10")
	url := "/api/v1/targets/" + itoa(id) + "/checks"
	body := func(value string) map[string]any {
		return map[string]any{"kind": "http", "settings": map[string]any{"headers": []string{"X-Site: " + value}}}
	}
	if resp, out := h.call("POST", url, body("one")); resp.StatusCode != 201 {
		t.Fatalf("first = %d %v", resp.StatusCode, out)
	}
	if resp, _ := h.call("POST", url, body("one")); resp.StatusCode != 409 {
		t.Errorf("the same header = %d, want 409", resp.StatusCode)
	}
	if resp, _ := h.call("POST", url, body("two")); resp.StatusCode != 201 {
		t.Errorf("another header value = %d, want 201", resp.StatusCode)
	}
}

func TestChangingACheckIntoACopyOfAnotherIsRefused(t *testing.T) {
	h := newHarness(t)
	h.setup()
	id := h.hostAt("Router", "192.0.2.1")
	url := "/api/v1/targets/" + itoa(id) + "/checks"
	h.call("POST", url, map[string]any{"kind": "tcp", "settings": map[string]any{"port": 22}})
	_, out := h.call("POST", url, map[string]any{"kind": "tcp", "settings": map[string]any{"port": 443}})
	second := "/api/v1/checks/" + itoa(int64(out["check"].(map[string]any)["id"].(float64)))
	if resp, out := h.call("PATCH", second, map[string]any{"settings": map[string]any{"port": 22}}); resp.StatusCode != 409 {
		t.Errorf("= %d %v, want 409", resp.StatusCode, out)
	}
	if resp, out := h.call("PATCH", second, map[string]any{"settings": map[string]any{"port": 443}, "stepSeconds": 60}); resp.StatusCode != 200 {
		t.Errorf("saving the own settings again = %d %v, want 200", resp.StatusCode, out)
	}
}

func TestALossRuleNeedsALimitItCanExceed(t *testing.T) {
	h := newHarness(t)
	h.setup()
	resp, out := h.call("POST", "/api/v1/alert-rules", map[string]any{"metric": "loss", "raiseAbove": 100})
	if resp.StatusCode != 422 || !strings.Contains(errMessage(out), "99") {
		t.Errorf("= %d %v, want a refusal that names 99", resp.StatusCode, out)
	}
	if resp, out := h.call("POST", "/api/v1/alert-rules", map[string]any{"metric": "loss", "raiseAbove": 99}); resp.StatusCode != 201 {
		t.Errorf("99 = %d %v", resp.StatusCode, out)
	}
}

func TestStatusLimitsAreCheckedAgainstEachOtherWhenSaved(t *testing.T) {
	h := newHarness(t)
	h.setup()
	if resp, _ := h.call("PUT", "/api/v1/settings/status.down_loss_percent", map[string]any{"value": "20"}); resp.StatusCode != 200 {
		t.Fatal(resp.StatusCode)
	}
	resp, out := h.call("PUT", "/api/v1/settings/status.degraded_loss_percent", map[string]any{"value": "50"})
	if resp.StatusCode != 422 || !strings.Contains(errMessage(out), "status.down_loss_percent") {
		t.Errorf("= %d %v", resp.StatusCode, out)
	}
}
