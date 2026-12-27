package config

import (
	"strings"
	"testing"
)

func TestRollupsRefuseABucketSizeThatAppearsTwice(t *testing.T) {
	err := Validate("retention.rollups", "300:90,300:91")
	if err == nil || !strings.Contains(err.Error(), "300 seconds appears twice") {
		t.Fatalf("want a message about the duplicate bucket size, got %v", err)
	}
	if err := Validate("retention.rollups", "60:7,300:90"); err != nil {
		t.Errorf("different bucket sizes are fine: %v", err)
	}
}

func TestCookieNameHasAnUpperBound(t *testing.T) {
	if err := Validate("session.cookie_name", strings.Repeat("x", 65)); err == nil || !strings.Contains(err.Error(), "64") {
		t.Fatalf("a long cookie name must be refused with its bound, got %v", err)
	}
	if err := Validate("session.cookie_name", strings.Repeat("x", 64)); err != nil {
		t.Errorf("64 characters are allowed: %v", err)
	}
	if s, _ := Lookup("session.cookie_name"); !strings.Contains(s.Help, "signs everyone out") {
		t.Errorf("the help must name the effect of a change: %q", s.Help)
	}
}

func TestRangeMessagePrintsPlainNumbers(t *testing.T) {
	err := Validate("server.compress_min_bytes", "99999999")
	if err == nil || !strings.Contains(err.Error(), "between 0 and 1048576") {
		t.Fatalf("the bounds must be plain numbers, got %v", err)
	}
}

func TestDeniedNetworksCoverMulticastAndBroadcast(t *testing.T) {
	s, _ := Lookup("target.denied_networks")
	for _, n := range []string{"224.0.0.0/4", "255.255.255.255/32", "ff00::/8"} {
		if !strings.Contains(s.Default, n) {
			t.Errorf("the default lacks %s: %s", n, s.Default)
		}
	}
}

func TestStatusLimitsAreCheckedAgainstEachOther(t *testing.T) {
	load := func(kv map[string]string) Values {
		v, err := Load("", noEnv, kv)
		if err != nil {
			t.Fatal(err)
		}
		return v
	}
	low := load(map[string]string{"status.down_loss_percent": "20"})
	if err := ValidatePair("status.degraded_loss_percent", "21", low); err == nil || !strings.Contains(err.Error(), "status.down_loss_percent") {
		t.Errorf("degraded above down must be refused and name the other setting, got %v", err)
	}
	if err := ValidatePair("status.degraded_loss_percent", "20", low); err != nil {
		t.Errorf("equal limits are allowed: %v", err)
	}
	high := load(map[string]string{"status.degraded_loss_percent": "50"})
	if err := ValidatePair("status.down_loss_percent", "49", high); err == nil || !strings.Contains(err.Error(), "status.degraded_loss_percent") {
		t.Errorf("down below degraded must be refused, got %v", err)
	}
	if err := ValidatePair("check.step_seconds", "60", low); err != nil {
		t.Errorf("a setting without a partner passes: %v", err)
	}
}

func TestUnknownEnvNamesTheClosestSetting(t *testing.T) {
	got := UnknownEnv([]string{
		"PATH=/bin", "SPNG_CHEK_STEP_SECONDS=10", "SPNG_CHECK_STEP_SECONDS=30", "SPNG_AGENT_POLL_SECONDS=9", "SPNG_CONFIG=x", "SPNG_OWN=1", "SPNG_ZZZZZZZZZZZZZZZZ=1",
	}, "SPNG_CONFIG", "SPNG_OWN")
	if len(got) != 2 {
		t.Fatalf("want two remarks, got %v", got)
	}
	all := strings.Join(got, "\n")
	if !strings.Contains(all, "SPNG_CHEK_STEP_SECONDS") || !strings.Contains(all, "Did you mean SPNG_CHECK_STEP_SECONDS?") {
		t.Errorf("the closest setting must be named: %v", got)
	}
	if strings.Contains(all, "=10") {
		t.Errorf("the value may be a secret and must stay out: %v", got)
	}
	if strings.Count(all, "Did you mean") != 1 {
		t.Errorf("a name that resembles nothing gets no guess: %v", got)
	}
}
