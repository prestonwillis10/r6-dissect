package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"testing"
)

func runHUDStats(t *testing.T, args ...string) []string {
	t.Helper()
	var out, errb bytes.Buffer
	if code := run(append([]string{"hudstats"}, args...), &out, &errb); code != 0 {
		t.Fatal(code, errb.String())
	}
	return nonEmptyLines(out.String())
}

// hudCountKeys are the eight PlayerHUDStats keys.
var hudCountKeys = []string{"shotsFired", "shotsPrimary", "shotsSecondary", "shotsAbility", "reloads", "gadgetsUsed", "abilityUses", "hitsTaken"}

// TestRun_HUDStats: on the Fortress fixture, one line per player with the eight counts, largeDrops
// and resets, then the teams' result codes; with --samples the health samples. Figures as measured by
// TestHUDStats_Fixtures on the same round: 494 shots, 26 falls over 5, no reset, codes 4 and 2, eight deaths.
func TestRun_HUDStats(t *testing.T) {
	path := fixture(t, "Y11S3", "custom_fortress_plant.rec")
	names := headerUsernames(t, path)
	noNames := func(ln string) {
		t.Helper()
		for _, n := range names {
			if strings.Contains(ln, n) {
				t.Fatalf("line names a player by username: %s", ln)
			}
		}
	}

	lines := runHUDStats(t, path)
	if len(lines) != 11 {
		t.Fatalf("%d lines, want 10 players and a teams line", len(lines))
	}
	shots, large, resets := 0, 0, 0
	for i, ln := range lines[:10] {
		noNames(ln)
		var m map[string]any
		if err := json.Unmarshal([]byte(ln), &m); err != nil {
			t.Fatal(err)
		}
		if m["player"] != fmt.Sprintf("P%d", i+1) {
			t.Errorf("line %d: player %v, want P%d", i, m["player"], i+1)
		}
		for _, k := range append(slices.Clone(hudCountKeys), "largeDrops", "resets") {
			if _, ok := m[k].(float64); !ok {
				t.Errorf("P%d: %s missing: %s", i+1, k, ln)
			}
		}
		if len(m) != 11 {
			t.Errorf("P%d: %d keys, want 11: %s", i+1, len(m), ln)
		}
		shots += int(m["shotsFired"].(float64))
		large += int(m["largeDrops"].(float64))
		resets += int(m["resets"].(float64))
	}
	if shots != 494 || large != 26 || resets != 0 {
		t.Errorf("%d shots, %d large drops, %d resets; want 494, 26 and 0", shots, large, resets)
	}
	if lines[10] != `{"teams":[4,2]}` {
		t.Errorf("teams line %s, want [4,2]", lines[10])
	}

	samples := runHUDStats(t, "--samples", path)
	players, dead, state := map[string]bool{}, 0, map[string]string{}
	var first uint32
	for k, ln := range samples {
		noNames(ln)
		var s struct {
			Tick        *uint32
			TimeSeconds *float64
			Player      string
			Health      *int
			MaxHealth   *int
			State       string
		}
		if err := json.Unmarshal([]byte(ln), &s); err != nil {
			t.Fatal(err)
		}
		if s.Tick == nil || s.TimeSeconds == nil || s.Health == nil || s.MaxHealth == nil || !slices.Contains([]string{"alive", "downed", "dead"}, s.State) {
			t.Fatalf("bad sample: %s", ln)
		}
		if k == 0 {
			first = *s.Tick
		}
		if *s.Tick == first {
			players[s.Player] = true
		}
		if s.State == "dead" && state[s.Player] != "dead" {
			dead++
		}
		state[s.Player] = s.State
	}
	if len(players) != 10 || dead != 8 {
		t.Errorf("%d players sampled at the action start, %d entries into dead; want 10 and 8", len(players), dead)
	}
	for p := range players {
		if !strings.HasPrefix(p, "P") {
			t.Errorf("sample player %q is not a P label", p)
		}
	}
}

func TestRun_HUDStatsUsage(t *testing.T) {
	var out, errb bytes.Buffer
	if code := run([]string{"hudstats"}, &out, &errb); code != 2 {
		t.Errorf("no path: exit %d, want 2", code)
	}
}
