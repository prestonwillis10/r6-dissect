package main

import (
	"bytes"
	"encoding/json"
	"testing"
)

func TestRun_Bans(t *testing.T) {
	var out, errb bytes.Buffer
	if code := run([]string{"bans", fixture(t, "Y11S3", "custom_lair_plant_stop.rec")}, &out, &errb); code != 0 {
		t.Fatal(code, errb.String())
	}
	type want struct {
		team, slot int
		op, side   string
	}
	wants := []want{
		{0, 0, "Kaid", "Defense"}, {0, 1, "Bandit", "Defense"}, {0, 2, "Wamai", "Defense"},
		{1, 0, "SolidSnake", "Attack"}, {1, 1, "Deimos", "Attack"}, {1, 2, "Blitz", "Attack"},
	}
	lines := nonEmptyLines(out.String())
	if len(lines) != len(wants) {
		t.Fatalf("got %d lines, want %d:\n%s", len(lines), len(wants), out.String())
	}
	for i, w := range wants {
		var ln map[string]any
		if err := json.Unmarshal([]byte(lines[i]), &ln); err != nil {
			t.Fatal(err)
		}
		for _, k := range []string{"team", "slot", "state", "result", "portrait", "operator", "side", "banned", "source"} {
			if _, ok := ln[k]; !ok {
				t.Errorf("line %d lacks %q: %s", i, k, lines[i])
			}
		}
		if ln["team"] != float64(w.team) || ln["slot"] != float64(w.slot) || ln["operator"] != w.op || ln["side"] != w.side ||
			ln["state"] != float64(3) || ln["result"] != float64(1) || ln["banned"] != true {
			t.Errorf("line %d = %s, want %+v", i, lines[i], w)
		}
		// This round's view model arrives in the stream at tick 45, not in the prelude block.
		if ln["source"] != float64(45) {
			t.Errorf("line %d source %v, want tick 45", i, ln["source"])
		}
	}
}

func TestRun_BansNoViewModel(t *testing.T) {
	var out, errb bytes.Buffer
	if code := run([]string{"bans", fixture(t, "Y9S1", "custom_1.rec")}, &out, &errb); code != 0 {
		t.Fatal(code, errb.String())
	}
	if out.Len() != 0 {
		t.Errorf("Y9S1 printed bans: %s", out.String())
	}
}
