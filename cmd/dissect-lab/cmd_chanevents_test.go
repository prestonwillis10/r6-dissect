package main

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"
)

type chanEventsTestLine struct {
	Tick     *uint32 `json:"tick"`
	Kind     string  `json:"kind"`
	Actor    string  `json:"actor"`
	Target   string  `json:"target"`
	Action   *uint8  `json:"action"`
	Headshot *bool   `json:"headshot"`
	Phase    *uint32 `json:"phase"`
	Ours     *uint32 `json:"ours"`
}

func runChanEvents(t *testing.T, path string) []chanEventsTestLine {
	t.Helper()
	var out, errb bytes.Buffer
	if code := run([]string{"chanevents", path}, &out, &errb); code != 0 {
		t.Fatal(code, errb.String())
	}
	names := headerUsernames(t, path)
	var lines []chanEventsTestLine
	for _, ln := range nonEmptyLines(out.String()) {
		for _, n := range names {
			if strings.Contains(ln, n) {
				t.Fatalf("line names a player by username: %s", ln)
			}
		}
		var c chanEventsTestLine
		if err := json.Unmarshal([]byte(ln), &c); err != nil {
			t.Fatal(err)
		}
		if c.Tick == nil || c.Kind == "" {
			t.Fatalf("line lacks tick or kind: %s", ln)
		}
		lines = append(lines, c)
	}
	return lines
}

func TestRun_ChanEvents(t *testing.T) {
	lines := runChanEvents(t, fixture(t, "Y11S2", "custom_early_plant.rec"))
	kinds := map[string]int{}
	for _, c := range lines {
		kinds[c.Kind]++
		switch c.Kind {
		case "kill", "teamKill":
			if c.Headshot == nil || !strings.HasPrefix(c.Actor, "P") || !strings.HasPrefix(c.Target, "P") || c.Ours == nil {
				t.Errorf("kill line: %+v", c)
			}
		case "down", "revive":
			if c.Headshot != nil || !strings.HasPrefix(c.Actor, "P") || !strings.HasPrefix(c.Target, "P") || c.Ours == nil {
				t.Errorf("%s line: %+v", c.Kind, c)
			}
		case "defuser":
			if c.Action == nil || (*c.Action != 1 && *c.Action != 2) || !strings.HasPrefix(c.Actor, "P") || c.Target != "" {
				t.Errorf("defuser line: %+v", c)
			}
		case "phase":
			if c.Phase == nil || *c.Phase != 3 || c.Actor != "" || c.Ours != nil {
				t.Errorf("phase line: %+v", c)
			}
		}
	}
	if want := map[string]int{"kill": 8, "down": 2, "phase": 1, "defuser": 2}; len(kinds) != len(want) || kinds["kill"] != 8 || kinds["down"] != 2 || kinds["phase"] != 1 || kinds["defuser"] != 2 {
		t.Errorf("kinds %v, want %v", kinds, want)
	}

	// The down of P4 by P6 that the attribution step names, paired with our DBNO.
	found := false
	for _, c := range runChanEvents(t, fixture(t, "Y11S3", "custom_clubhouse_short.rec")) {
		if c.Kind == "down" && *c.Tick == 37362 && c.Actor == "P6" && c.Target == "P4" && c.Ours != nil {
			found = true
		}
	}
	if !found {
		t.Error("no paired down of P4 by P6 at tick 37362")
	}

	var out, errb bytes.Buffer
	if code := run([]string{"chanevents", t.TempDir()}, &out, &errb); code == 0 || out.Len() != 0 {
		t.Errorf("a folder: code %d, out %q", code, out.String())
	}
}
