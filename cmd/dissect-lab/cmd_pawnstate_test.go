package main

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"

	"github.com/redraskal/r6-dissect/dissect"
)

func runPawnState(t *testing.T, args ...string) []string {
	t.Helper()
	var out, errb bytes.Buffer
	if code := run(append([]string{"pawnstate"}, args...), &out, &errb); code != 0 {
		t.Fatal(code, errb.String())
	}
	return nonEmptyLines(out.String())
}

func TestRun_PawnState(t *testing.T) {
	path := fixture(t, "Y11S3", "custom_lair_plant_stop.rec")
	names := headerUsernames(t, path)
	noNames := func(ln string) {
		t.Helper()
		for _, n := range names {
			if strings.Contains(ln, n) {
				t.Fatalf("line names a player by username: %s", ln)
			}
		}
	}

	// One line per change of stance, lean, aim or locomotion per character.
	lines := runPawnState(t, path)
	if len(lines) == 0 {
		t.Fatal("no lines")
	}
	type change struct {
		Tick        *uint32  `json:"tick"`
		TimeSeconds *float64 `json:"timeSeconds"`
		Player      *string  `json:"player"`
		Character   *string  `json:"character"`
		Schema      *string  `json:"schema"`
		Stance      *uint32  `json:"stance"`
		Lean        *float32 `json:"lean"`
		Aim         *bool    `json:"aim"`
		AimBlend    *float32 `json:"aimBlend"`
		Locomotion  *uint32  `json:"locomotion"`
		Gait        *uint32  `json:"gait"`
	}
	players, last := map[string]bool{}, map[string]change{}
	for _, ln := range lines {
		noNames(ln)
		var c change
		if err := json.Unmarshal([]byte(ln), &c); err != nil {
			t.Fatal(err)
		}
		if c.Tick == nil || c.TimeSeconds == nil || c.Player == nil || c.Character == nil || c.Schema == nil || c.Stance == nil ||
			c.Lean == nil || c.Aim == nil || c.AimBlend == nil || c.Locomotion == nil || c.Gait == nil {
			t.Fatalf("line lacks a key: %s", ln)
		}
		if !strings.HasPrefix(*c.Player, "P") || len(*c.Character) != 16 || *c.Schema != "0A010524" {
			t.Fatalf("bad player, character or schema: %s", ln)
		}
		if *c.Stance > 2 || (*c.Lean != 0 && *c.Lean != 90 && *c.Lean != -90) || *c.Gait > 5 || *c.AimBlend < 0 || *c.AimBlend > 1 {
			t.Fatalf("value outside the observed sets: %s", ln)
		}
		if p, seen := last[*c.Character]; seen && *p.Stance == *c.Stance && *p.Lean == *c.Lean && *p.Aim == *c.Aim && *p.Locomotion == *c.Locomotion {
			t.Fatalf("line changes nothing: %s", ln)
		}
		players[*c.Player], last[*c.Character] = true, c
	}
	if len(players) != 10 {
		t.Errorf("%d players, want 10", len(players))
	}

	// --kills: one line per Kill event; the hit read here is the one the sidecar carries.
	_, _, tl, err := readRound(path)
	if err != nil {
		t.Fatal(err)
	}
	var feed []dissect.TimelineEvent
	for _, e := range tl.Events {
		if e.Type == dissect.Kill {
			feed = append(feed, e)
		}
	}
	kills := runPawnState(t, path, "--kills")
	if len(kills) != len(feed) || len(feed) != 8 {
		t.Fatalf("%d kill lines, %d Kill events; want 8", len(kills), len(feed))
	}
	victims := map[string]bool{}
	for k, ln := range kills {
		noNames(ln)
		var c struct {
			Victim     *string `json:"victim"`
			AnchorTick *uint32 `json:"anchorTick"`
			Method     *string `json:"method"`
			Zone       *int    `json:"zone"`
			Side       *int    `json:"side"`
			Class      *int    `json:"class"`
			Headshot   *bool   `json:"headshot"`
		}
		if err := json.Unmarshal([]byte(ln), &c); err != nil {
			t.Fatal(err)
		}
		if c.Victim == nil || c.AnchorTick == nil || c.Method == nil || c.Zone == nil || c.Side == nil || c.Class == nil || c.Headshot == nil {
			t.Fatalf("kill line lacks a key: %s", ln)
		}
		if *c.Method != "death" && *c.Method != "latched" {
			t.Errorf("method %q: %s", *c.Method, ln)
		}
		e := feed[k]
		if *c.AnchorTick > e.Tick {
			t.Errorf("anchor tick %d after the event tick %d", *c.AnchorTick, e.Tick)
		}
		if e.Data["hitZone"] != *c.Zone || e.Data["hitSide"] != *c.Side || e.Data["damageClass"] != *c.Class || e.Data["headshot"] != *c.Headshot {
			t.Errorf("kill %d: %s, sidecar zone %v side %v class %v headshot %v", k, ln, e.Data["hitZone"], e.Data["hitSide"], e.Data["damageClass"], e.Data["headshot"])
		}
		if head := *c.Zone == 1 || *c.Zone == 17; head != *c.Headshot {
			t.Errorf("zone %d with headshot %v", *c.Zone, *c.Headshot)
		}
		victims[*c.Victim] = true
	}
	if len(victims) != 8 {
		t.Errorf("%d victims, want 8", len(victims))
	}

	// --summary
	sum := runPawnState(t, path, "--summary")
	if len(sum) != 1 {
		t.Fatalf("summary: %d lines", len(sum))
	}
	noNames(sum[0])
	t.Log(sum[0])
	var s struct {
		CharacterUpdates   *int           `json:"characterUpdates"`
		Blocks             map[string]int `json:"blocks"`
		UnknownSchema      *int           `json:"unknownSchema"`
		NonCharacterBlocks *int           `json:"nonCharacterBlocks"`
		DeathOnsets        *int           `json:"deathOnsets"`
		DownOnsets         *int           `json:"downOnsets"`
	}
	if err := json.Unmarshal([]byte(sum[0]), &s); err != nil {
		t.Fatal(err)
	}
	if s.CharacterUpdates == nil || s.Blocks == nil || s.UnknownSchema == nil || s.NonCharacterBlocks == nil || s.DeathOnsets == nil || s.DownOnsets == nil {
		t.Fatalf("summary lacks a key: %s", sum[0])
	}
	if *s.CharacterUpdates != 39525 || len(s.Blocks) != 1 || s.Blocks["0A010524"] != 39515 || *s.UnknownSchema != 0 || *s.NonCharacterBlocks != 0 {
		t.Errorf("summary %s; want 39525 character updates, blocks {\"0A010524\": 39515}, none unknown, none on other entities", sum[0])
	}
	if *s.DeathOnsets != len(feed) {
		t.Errorf("%d death onsets, want one per kill (%d)", *s.DeathOnsets, len(feed))
	}

	var out, errb bytes.Buffer
	if code := run([]string{"pawnstate", path, "--kills", "--summary"}, &out, &errb); code != 2 || out.Len() != 0 {
		t.Errorf("--kills --summary: exit %d, stdout %q", code, out.String())
	}
}
