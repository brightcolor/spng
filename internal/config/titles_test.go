package config

import (
	"strings"
	"testing"
)

func TestEverySettingHasATitleAndAGroup(t *testing.T) {
	known := map[string]bool{}
	for _, g := range Groups {
		known[g] = true
	}
	used := map[string]bool{}
	for _, s := range Registry() {
		used[s.Key] = true
		if TitleOf(s.Key) == "" {
			t.Errorf("%s has no title; add it to titles.go", s.Key)
		}
		if !known[GroupOf(s.Key)] {
			t.Errorf("%s is in the unknown group %q", s.Key, GroupOf(s.Key))
		}
		if (GroupOf(s.Key) == GroupChecks) != (SectionOf(s.Key) != "") {
			t.Errorf("%s: group %q and section %q do not fit", s.Key, GroupOf(s.Key), SectionOf(s.Key))
		}
	}
	for key := range titles {
		if !used[key] {
			t.Errorf("titles.go names the setting %s, which does not exist", key)
		}
	}
	for prefix := range groupOf {
		found := false
		for key := range used {
			found = found || strings.HasPrefix(key, prefix)
		}
		if !found {
			t.Errorf("titles.go groups %s, which no setting starts with", prefix)
		}
	}
	if GroupOf("target.denied_networks") != GroupHosts || GroupOf("target.dns_cache_seconds") != GroupMeasuring {
		t.Error("the longest prefix must win")
	}
}
