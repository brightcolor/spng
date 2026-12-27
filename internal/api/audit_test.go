package api

import (
	"fmt"
	"net/http"
	"os"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/brightcolor/spng/internal/config"
	"github.com/brightcolor/spng/internal/store"
)

func (h *harness) audit(query string) []map[string]any {
	h.t.Helper()
	resp, out := h.call("GET", "/api/v1/audit"+query, nil)
	if resp.StatusCode != 200 {
		h.t.Fatalf("audit = %d %v", resp.StatusCode, out)
	}
	var list []map[string]any
	for _, e := range out["events"].([]any) {
		list = append(list, e.(map[string]any))
	}
	return list
}

func TestTheAuditLogTellsWhoChangedWhat(t *testing.T) {
	h := newHarness(t)
	h.setup()
	h.call("PUT", "/api/v1/settings/check.step_seconds", map[string]any{"value": "60"})
	h.call("PUT", "/api/v1/settings/check.step_seconds", map[string]any{"value": "2"}) // refused, so nothing changed
	_, made := h.call("POST", "/api/v1/alert-rules", map[string]any{"name": "Loss", "metric": "loss", "raiseAbove": 20})
	id := itoa(int64(made["rule"].(map[string]any)["id"].(float64)))
	h.call("PATCH", "/api/v1/alert-rules/"+id, map[string]any{"enabled": false})
	h.call("DELETE", "/api/v1/alert-rules/"+id, nil)

	list := h.audit("")
	var got []string
	for i := len(list) - 1; i >= 0; i-- {
		got = append(got, fmt.Sprintf("%s|%s", list[i]["action"], list[i]["subject"]))
		if list[i]["user"] != "admin" || list[i]["client"] != "127.0.0.1" || list[i]["title"] == "" {
			t.Errorf("entry %v lacks who, where from or a readable title", list[i])
		}
	}
	want := "setup| setting_changed|check.step_seconds rule_created|Loss rule_changed|Loss rule_deleted|Loss"
	if strings.Join(got, " ") != want {
		t.Errorf("log = %q\nwant  %q", strings.Join(got, " "), want)
	}
	for _, e := range list {
		if e["action"] == "setting_changed" && e["detail"] != "30 → 60" {
			t.Errorf("detail = %q, want the old and the new value", e["detail"])
		}
	}
	if page := h.audit("?limit=2"); len(page) != 2 || page[0]["action"] != "rule_deleted" {
		t.Errorf("limit 2 = %v", page)
	} else if next := h.audit("?limit=2&before=" + itoa(int64(page[1]["id"].(float64)))); len(next) != 2 || next[0]["action"] != "rule_created" {
		t.Errorf("the page after it = %v", next)
	}
}

func TestSignInsAndTheirFailuresAreLogged(t *testing.T) {
	h := newHarness(t)
	h.setup()
	h.call("PUT", "/api/v1/settings/auth.max_failed_logins", map[string]any{"value": "2"})
	h.call("DELETE", "/api/v1/session", nil)
	h.call("POST", "/api/v1/session", map[string]any{"username": "my secret password", "password": "x"})
	h.call("POST", "/api/v1/session", map[string]any{"username": "admin", "password": "wrong one 1"})
	h.call("POST", "/api/v1/session", map[string]any{"username": "admin", "password": "wrong one 2"})
	events, err := h.st.ListAudit(t.Context(), 0, 50)
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for i := len(events) - 1; i >= 0; i-- {
		got = append(got, events[i].Action+"|"+events[i].User)
		if text := fmt.Sprint(events[i]); strings.Contains(text, "secret password") || strings.Contains(text, "wrong one") {
			t.Errorf("what was typed must stay out of the log: %s", text)
		}
	}
	want := "setup|admin setting_changed|admin sign_out|admin sign_in_failed| sign_in_failed|admin account_locked|admin sign_in_failed|admin"
	if strings.Join(got, " ") != want {
		t.Errorf("log = %q\nwant  %q", strings.Join(got, " "), want)
	}
}

func TestABlockedAddressIsLoggedOnce(t *testing.T) {
	h := newHarness(t)
	h.setup()
	h.call("PUT", "/api/v1/settings/auth.max_failures_per_address", map[string]any{"value": "5"})
	for i := 0; i < 8; i++ {
		h.call("POST", "/api/v1/session", map[string]any{"username": "nobody", "password": "x"})
	}
	blocked, failed := 0, 0
	events, _ := h.st.ListAudit(t.Context(), 0, 50)
	for _, e := range events {
		switch e.Action {
		case "address_blocked":
			blocked++
		case "sign_in_failed":
			failed++
		}
	}
	if blocked != 1 || failed != 5 {
		t.Errorf("%d blocks and %d failures, want 1 and 5", blocked, failed)
	}
}

func TestSecretsStayOutOfTheAuditLog(t *testing.T) {
	h := newHarness(t)
	h.setup()
	id := h.hostAt("Shop", "192.0.2.10")
	h.call("POST", "/api/v1/targets/"+itoa(id)+"/checks", map[string]any{"kind": "imap", "settings": map[string]any{"username": "u", "password": "topsecret1"}})
	h.call("POST", "/api/v1/account/password", map[string]any{"password": "correct horse battery", "newPassword": "another long secret"})
	for _, e := range h.audit("") {
		if text := fmt.Sprint(e); strings.Contains(text, "topsecret1") || strings.Contains(text, "horse") || strings.Contains(text, "long secret") {
			t.Errorf("the entry shows a secret: %s", text)
		}
	}
}

// Every address that changes something is either in the audit log or listed here with the reason.
func TestEveryChangeIsLogged(t *testing.T) {
	src, err := os.ReadFile("server.go")
	if err != nil {
		t.Fatal(err)
	}
	exempt := map[string]string{
		"POST /api/v1/account/totp/setup":  "changes nothing before the first code",
		"POST /api/v1/checks/test":         "only measures",
		"POST /api/v1/targets/{id}/traces": "only measures",
		"POST /api/v1/detect":              "only measures",
		"POST /api/v1/imports/preview":     "only reads",
		"POST /api/v1/imports/rrd/match":   "only reads",
		"POST /api/v1/notification-tests":  "sends a test message",
		"POST /api/v1/paths/test":          "only measures",
	}
	for _, m := range regexp.MustCompile(`"((?:POST|PUT|PATCH|DELETE) /api/[^"]+)", s\.authed\(`).FindAllStringSubmatch(string(src), -1) {
		_, logged := auditActions[m[1]]
		if _, skip := exempt[m[1]]; logged == skip {
			t.Errorf("%s: logged %v, exempt %v; exactly one must hold", m[1], logged, skip)
		}
	}
}

func TestTheOwnPasswordCanBeChanged(t *testing.T) {
	h := newHarness(t)
	h.setup()
	other := h.auth
	second, err := other.Login(t.Context(), "admin", "correct horse battery")
	if err != nil {
		t.Fatal(err)
	}
	change := func(current, next string) (int, string) {
		resp, out := h.call("POST", "/api/v1/account/password", map[string]any{"password": current, "newPassword": next})
		return resp.StatusCode, errMessage(out)
	}
	if code, msg := change("wrong password", "a brand new password"); code != 403 && code != 401 || !strings.Contains(msg, "password") {
		t.Errorf("a wrong current password = %d %q", code, msg)
	}
	if code, msg := change("correct horse battery", "short"); code != 422 || !strings.Contains(msg, "at least") {
		t.Errorf("a short password = %d %q", code, msg)
	}
	if code, msg := change("correct horse battery", "correct horse battery"); code != 422 || !strings.Contains(msg, "same") {
		t.Errorf("the same password = %d %q", code, msg)
	}
	if code, msg := change("correct horse battery", "a brand new password"); code != 204 {
		t.Fatalf("change = %d %q", code, msg)
	}
	if resp, _ := h.call("GET", "/api/v1/session", nil); resp.StatusCode != 200 {
		t.Error("the session that changed the password stays signed in")
	}
	if _, err := h.auth.Session(t.Context(), second.ID); err == nil {
		t.Error("every other session must end")
	}
	if _, err := h.auth.Login(t.Context(), "admin", "correct horse battery"); err == nil {
		t.Error("the old password must stop working")
	}
	if _, err := h.auth.Login(t.Context(), "admin", "a brand new password"); err != nil {
		t.Errorf("the new password must work: %v", err)
	}
}

func TestTheAddressOfAHostCanBeChanged(t *testing.T) {
	h := newHarness(t)
	h.setup()
	h.call("PUT", "/api/v1/settings/target.denied_networks", map[string]any{"value": "10.9.0.0/16"})
	id := h.hostAt("Shop", "192.0.2.10")
	url := "/api/v1/targets/" + itoa(id)
	_, made := h.call("POST", url+"/checks", map[string]any{"kind": "icmp"})
	check := int64(made["check"].(map[string]any)["id"].(float64))
	if err := h.st.AppendRound(t.Context(), store.Round{CheckID: check, At: time.Now().UTC().Add(-time.Minute), Sent: 3, RTTs: []float64{1}}); err != nil {
		t.Fatal(err)
	}
	before := h.sched.reloads.Load()
	resp, out := h.call("PATCH", url, map[string]any{"address": " https://new.example.org/x "})
	if resp.StatusCode != 200 || out["target"].(map[string]any)["address"] != "new.example.org" {
		t.Fatalf("= %d %v", resp.StatusCode, out)
	}
	if h.sched.reloads.Load() == before {
		t.Error("the checks must measure the new address at once")
	}
	_, series := h.call("GET", url+"/series", nil)
	if points := series["points"].([]any); len(points) != 1 {
		t.Errorf("the measurements must stay, got %d points", len(points))
	}
	changes := series["addressChanges"].([]any)
	if len(changes) != 1 || changes[0].(map[string]any)["from"] != "192.0.2.10" || changes[0].(map[string]any)["to"] != "new.example.org" {
		t.Errorf("addressChanges = %v", changes)
	}
	if resp, out := h.call("PATCH", url, map[string]any{"address": "10.9.1.1"}); resp.StatusCode != 422 || !strings.Contains(errMessage(out), "target.denied_networks") {
		t.Errorf("a denied address = %d %v", resp.StatusCode, out)
	}
	h.call("PATCH", url, map[string]any{"address": "new.example.org"}) // the same one again is no change
	_, series = h.call("GET", url+"/series", nil)
	if n := len(series["addressChanges"].([]any)); n != 1 {
		t.Errorf("saving the same address counts as a change: %d", n)
	}
	h.call("POST", url+"/checks", map[string]any{"kind": "dns"})
	if resp, out := h.call("PATCH", url, map[string]any{"address": "192.0.2.77"}); resp.StatusCode != 422 || !strings.Contains(errMessage(out), "DNS") {
		t.Errorf("a DNS check without a name needs a host name: %d %v", resp.StatusCode, out)
	}
	_, folder := h.call("POST", "/api/v1/targets", map[string]any{"kind": "folder", "name": "F"})
	fid := itoa(int64(folder["target"].(map[string]any)["id"].(float64)))
	if resp, _ := h.call("PATCH", "/api/v1/targets/"+fid, map[string]any{"address": "192.0.2.1"}); resp.StatusCode != 409 {
		t.Errorf("a folder has no address: %d", resp.StatusCode)
	}
}

func TestAHostWithoutAnswersSaysSinceWhen(t *testing.T) {
	h := newHarness(t)
	h.setup()
	id := h.hostAt("Shop", "192.0.2.10")
	_, made := h.call("POST", "/api/v1/targets/"+itoa(id)+"/checks", map[string]any{"kind": "icmp"})
	check := int64(made["check"].(map[string]any)["id"].(float64))
	now := time.Now().UTC().Truncate(time.Second)
	add := func(ago time.Duration, rtts ...float64) {
		t.Helper()
		if err := h.st.AppendRound(t.Context(), store.Round{CheckID: check, At: now.Add(-ago), Sent: 3, RTTs: rtts}); err != nil {
			t.Fatal(err)
		}
	}
	since := func() any {
		_, out := h.call("GET", "/api/v1/targets", nil)
		st, _ := out["checks"].([]any)[0].(map[string]any)["status"].(map[string]any)
		return st["silentSince"]
	}
	add(5*time.Minute, 1, 2, 3)
	if got := since(); got != nil {
		t.Errorf("a host that answers has no silentSince: %v", got)
	}
	for m := 4; m >= 1; m-- {
		add(time.Duration(m) * time.Minute)
	}
	want := now.Add(-4 * time.Minute).Format(time.RFC3339)
	if got := since(); got != want {
		t.Errorf("silentSince = %v, want %s", got, want)
	}
	if got := since(); got != want {
		t.Errorf("asked again = %v, want the same", got)
	}
	add(10*time.Second, 5)
	if got := since(); got != nil {
		t.Errorf("after an answer it is gone: %v", got)
	}
}

func TestSettingsCarryAReadableTitleAndTheirGroup(t *testing.T) {
	h := newHarness(t)
	h.setup()
	_, out := h.call("GET", "/api/v1/settings", nil)
	groups := map[string]bool{}
	for _, x := range out["settings"].([]any) {
		it := x.(map[string]any)
		title, _ := it["title"].(string)
		if title == "" || strings.ContainsAny(title, "._") {
			t.Errorf("%v has no readable title: %q", it["key"], title)
		}
		groups[fmt.Sprint(it["group"])] = true
	}
	if len(groups) != len(config.Groups) {
		t.Errorf("groups = %v, want %v", groups, config.Groups)
	}
	resp, out := h.call("PUT", "/api/v1/settings/check.step_seconds", map[string]any{"value": "2"})
	if resp.StatusCode != http.StatusUnprocessableEntity || !strings.Contains(errMessage(out), "Time between two rounds") {
		t.Errorf("the message must name the setting as the page does: %q", errMessage(out))
	}
}
