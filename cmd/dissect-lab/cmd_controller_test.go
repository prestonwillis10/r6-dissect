package main

import (
	"bytes"
	"encoding/json"
	"os"
	"strings"
	"testing"

	"github.com/redraskal/r6-dissect/dissect"
	"github.com/redraskal/r6-dissect/dissect/wire"
)

// headerUsernames returns the header usernames of one round, to check that no line names a player.
func headerUsernames(t *testing.T, path string) []string {
	t.Helper()
	f, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	r, err := dissect.NewReader(f)
	if err != nil {
		t.Fatal(err)
	}
	var out []string
	for _, p := range r.Header.Players {
		if p.Username != "" {
			out = append(out, p.Username)
		}
	}
	return out
}

func runController(t *testing.T, args ...string) []string {
	t.Helper()
	var out, errb bytes.Buffer
	if code := run(append([]string{"controller"}, args...), &out, &errb); code != 0 {
		t.Fatal(code, errb.String())
	}
	return nonEmptyLines(out.String())
}

func TestRun_Controller(t *testing.T) {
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

	lines := runController(t, path)
	if len(lines) == 0 {
		t.Fatal("no lines")
	}
	players, prelude := map[string]bool{}, 0
	last := map[string]string{}
	for _, ln := range lines {
		noNames(ln)
		var c struct {
			Tick      *uint32 `json:"tick"`
			Player    *string `json:"player"`
			Flags     *string `json:"flags"`
			Character *string `json:"character"`
		}
		if err := json.Unmarshal([]byte(ln), &c); err != nil {
			t.Fatal(err)
		}
		if c.Tick == nil || c.Player == nil || c.Flags == nil || c.Character == nil {
			t.Fatalf("line lacks a key: %s", ln)
		}
		if len(*c.Character) != 16 || *c.Character == "0000000000000000" {
			t.Errorf("bad character: %s", ln)
		}
		if !strings.HasPrefix(*c.Player, "P") {
			t.Errorf("player is not P1..P10: %s", ln)
		}
		if last[*c.Player] == *c.Character {
			t.Errorf("a line repeats the player's current character: %s", ln)
		}
		last[*c.Player] = *c.Character
		players[*c.Player] = true
		if *c.Tick == 0 {
			prelude++
		}
	}
	if len(players) != 10 || prelude == 0 {
		t.Errorf("%d players, %d prelude lines; want 10 players and some prelude lines", len(players), prelude)
	}

	lines = runController(t, "--summary", path)
	if len(lines) != 1 {
		t.Fatalf("--summary printed %d lines", len(lines))
	}
	var s struct {
		Entries    int      `json:"entries"`
		Parsed     int      `json:"parsed"`
		Layout     string   `json:"layout"`
		Prelude    int      `json:"prelude"`
		Characters int      `json:"characters"`
		Players    int      `json:"players"`
		Missing    []string `json:"missing"`
		Collisions int      `json:"collisions"`
		NoRecords  int      `json:"noRecords"`
		LastTick   uint32   `json:"lastTick"`
	}
	if err := json.Unmarshal([]byte(lines[0]), &s); err != nil {
		t.Fatal(err)
	}
	if s.Entries == 0 || s.Parsed != s.Entries || s.Layout != "Y11S2" || s.Prelude < 0 || s.Characters != 10 || s.Players != 10 ||
		s.Missing == nil || len(s.Missing) != 0 || s.Collisions != 0 || s.NoRecords != 0 || s.LastTick == 0 {
		t.Errorf("summary %s", lines[0])
	}

	lines = runController(t, "--characters", path)
	if len(lines) != 10 {
		t.Fatalf("--characters printed %d lines, want 10", len(lines))
	}
	for _, ln := range lines {
		noNames(ln)
		var c struct {
			Player      string `json:"player"`
			Operator    string `json:"operator"`
			Character   string `json:"character"`
			Records     int    `json:"records"`
			FirstRecord uint32 `json:"firstRecord"`
			LastRecord  uint32 `json:"lastRecord"`
		}
		if err := json.Unmarshal([]byte(ln), &c); err != nil {
			t.Fatal(err)
		}
		if !strings.HasPrefix(c.Player, "P") || c.Operator == "" || strings.HasPrefix(c.Operator, "Operator(") || len(c.Character) != 16 || c.Records == 0 || c.LastRecord < c.FirstRecord {
			t.Errorf("bad --characters line: %s", ln)
		}
	}

	var out, errb bytes.Buffer
	if code := run([]string{"controller", "--summary", "--characters", path}, &out, &errb); code != 2 || out.Len() != 0 {
		t.Errorf("--summary --characters: code %d, out %q", code, out.String())
	}
}

func TestControllerCharactersSkipsUnknownAccount(t *testing.T) {
	character := wire.Handle{1}
	link := wire.ControllerLink{
		Characters: map[wire.Handle]int{character: 0},
		Assignments: []wire.ControllerAssignment{
			{Account: 99, Tick: 5, Character: character},
			{Account: 1, Tick: 12, Character: character},
		},
	}
	var l lab
	players := []dissect.Player{{ID: 1}}
	index := map[uint64]int{1: 0}
	records := map[wire.Handle]*characterRecords{character: {}}
	if err := l.emitControllerCharacters(players, index, link, records); err != nil {
		t.Fatal(err)
	}
	lines := nonEmptyLines(l.out.String())
	if len(lines) != 1 {
		t.Fatalf("got %d character lines, want 1", len(lines))
	}
	var line characterLine
	if err := json.Unmarshal([]byte(lines[0]), &line); err != nil {
		t.Fatal(err)
	}
	if line.Player != "P1" || line.Assigned != 12 {
		t.Fatalf("character assigned to %q at tick %d, want P1 at tick 12", line.Player, line.Assigned)
	}
}
