package config

import (
	"fmt"
	"sort"
	"strings"
)

// UnknownEnv returns a remark for every variable of environ ("NAME=value") that starts with EnvPrefix and matches
// neither a setting nor one of the other names the program reads. A mistyped name would otherwise have no effect and
// nobody would notice. The remark names the closest setting when one resembles it. Values stay out, because they can
// be secret.
func UnknownEnv(environ []string, others ...string) []string {
	known := make(map[string]bool, len(byKey)+len(legacyKeys)+len(others))
	var candidates []string
	for key := range byKey {
		known[EnvName(key)] = true
		candidates = append(candidates, EnvName(key))
	}
	for key := range legacyKeys {
		known[EnvName(key)] = true
	}
	for _, name := range others {
		known[name] = true
		candidates = append(candidates, name)
	}
	sort.Strings(candidates)
	var out []string
	for _, entry := range environ {
		name, _, _ := strings.Cut(entry, "=")
		if !strings.HasPrefix(name, EnvPrefix) || known[name] {
			continue
		}
		remark := fmt.Sprintf("The environment variable %s matches no setting and has no effect.", name)
		if guess := closest(name, candidates); guess != "" {
			remark += fmt.Sprintf(" Did you mean %s?", guess)
		} else {
			remark += " Check the spelling; the documentation lists all settings."
		}
		out = append(out, remark)
	}
	sort.Strings(out)
	return out
}

// closest returns the candidate with the fewest changed letters, or "" when more than a third of the name behind the
// prefix would have to change.
func closest(name string, candidates []string) string {
	best, least := "", (len(name)-len(EnvPrefix))/3+1
	for _, c := range candidates {
		if d := distance(name, c); d < least {
			best, least = c, d
		}
	}
	return best
}

// distance counts the letters to insert, delete or replace to turn a into b (Levenshtein distance).
func distance(a, b string) int {
	row := make([]int, len(b)+1)
	for j := range row {
		row[j] = j
	}
	for i := 1; i <= len(a); i++ {
		diagonal := row[0]
		row[0] = i
		for j := 1; j <= len(b); j++ {
			cost := diagonal
			if a[i-1] != b[j-1] {
				cost++
			}
			diagonal = row[j]
			row[j] = min(cost, row[j]+1, row[j-1]+1)
		}
	}
	return row[len(b)]
}
