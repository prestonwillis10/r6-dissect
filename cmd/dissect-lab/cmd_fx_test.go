package main

import (
	"bytes"
	"encoding/json"
	"regexp"
	"strings"
	"testing"
)

func runFX(t *testing.T, args ...string) []string {
	t.Helper()
	var out, errb bytes.Buffer
	if code := run(append([]string{"fx"}, args...), &out, &errb); code != 0 {
		t.Fatal(code, errb.String())
	}
	return nonEmptyLines(out.String())
}

type fxTestLine struct {
	Tick            *uint32  `json:"tick"`
	Prelude         *bool    `json:"prelude"`
	Asset           *string  `json:"asset"`
	Instance        *uint32  `json:"instance"`
	Owner           string   `json:"owner"`
	Target          string   `json:"target"`
	TargetPlayer    string   `json:"targetPlayer"`
	X               *float32 `json:"x"`
	Y               *float32 `json:"y"`
	Z               *float32 `json:"z"`
	EndTick         *uint32  `json:"endTick"`
	DurationSeconds *float64 `json:"durationSeconds"`
}

func TestRun_FX(t *testing.T) {
	path := fixture(t, "Y11S3", "custom_lair_plant_stop.rec")
	names := headerUsernames(t, path)
	noName := func(ln string) {
		t.Helper()
		for i, n := range names {
			if strings.Contains(ln, n) {
				t.Fatalf("a line names header player %d by username", i+1) // the line itself is not printed
			}
		}
	}
	hex16 := regexp.MustCompile(`^[0-9a-f]{16}$`)
	plabel := regexp.MustCompile(`^P([1-9]|10)$`)

	lines := runFX(t, path)
	prelude, blood, bloodOnPlayer, positions, wallsEnded := 0, 0, 0, 0, 0
	var lastTick uint32
	for i, ln := range lines {
		noName(ln)
		var f fxTestLine
		if err := json.Unmarshal([]byte(ln), &f); err != nil {
			t.Fatal(err)
		}
		if f.Tick == nil || f.Prelude == nil || f.Asset == nil || f.Instance == nil || !hex16.MatchString(*f.Asset) {
			t.Fatalf("bad line %d: %s", i, ln)
		}
		if *f.Prelude {
			prelude++
			if i != prelude-1 {
				t.Errorf("prelude line %d after a stream line", i)
			}
		} else if *f.Tick < lastTick {
			t.Errorf("line %d: tick %d after %d", i, *f.Tick, lastTick)
		}
		lastTick = max(lastTick, *f.Tick)
		for _, h := range []string{f.Owner, f.Target} {
			if h != "" && !hex16.MatchString(h) {
				t.Errorf("line %d: handle %q", i, h)
			}
		}
		if f.TargetPlayer != "" && (!plabel.MatchString(f.TargetPlayer) || f.Target == "") {
			t.Errorf("line %d: targetPlayer %q of target %q", i, f.TargetPlayer, f.Target)
		}
		if (f.X == nil) != (f.Y == nil) || (f.X == nil) != (f.Z == nil) {
			t.Errorf("line %d: a partial position", i)
		}
		if f.X != nil {
			positions++
		}
		if f.DurationSeconds != nil && (f.EndTick == nil || *f.EndTick < *f.Tick) {
			t.Errorf("line %d: duration without an end", i)
		}
		switch *f.Asset {
		case "d56d415800000000":
			blood++
			if f.TargetPlayer != "" {
				bloodOnPlayer++
			}
		case "e9e0554d00000000":
			if !*f.Prelude && f.DurationSeconds != nil && *f.DurationSeconds > 0 {
				wallsEnded++
			}
		}
	}
	if len(lines) != 24+2246 || prelude != 24 {
		t.Errorf("%d lines, %d from the prelude; want 2270 lives, 24 from the prelude", len(lines), prelude)
	}
	if blood != 30 || bloodOnPlayer != 30 || wallsEnded != 9 || positions == 0 {
		t.Errorf("blood %d (%d on a player), walls ended %d, %d with a position; want 30, 30, 9, some", blood, bloodOnPlayer, wallsEnded, positions)
	}

	sum := runFX(t, "--summary", path)
	if len(sum) != 1 {
		t.Fatalf("summary %q", sum)
	}
	noName(sum[0])
	var s struct {
		Entries, Parsed, PreludeStarts, Starts, Ends, UnknownEnds, Restarts int
		Effects                                                             bool
		Events, Hits, WallStarts, WallsPaired                               int
		WallDelayTicks                                                      []uint32
		WallDelaySeconds                                                    []float64
	}
	if err := json.Unmarshal([]byte(sum[0]), &s); err != nil {
		t.Fatal(err)
	}
	if s.Entries != 2029 || s.Parsed != 2029 || s.PreludeStarts != 24 || s.Starts != 2246 || s.Ends != 2209 ||
		!s.Effects || s.Events != 17 || s.Hits != 30 || s.WallStarts != 9 || s.WallsPaired != 9 {
		t.Errorf("summary %s", sum[0])
	}
	if !strings.HasPrefix(sum[0], `{"entries":2029,"parsed":2029,"preludeStarts":24,"starts":2246,"ends":2209,"unknownEnds":`) {
		t.Errorf("summary %s does not start with the plan's keys", sum[0])
	}
	if len(s.WallDelayTicks) != 9 || len(s.WallDelaySeconds) != 9 {
		t.Fatalf("wall delays %v %v, want 9 of each", s.WallDelayTicks, s.WallDelaySeconds)
	}
	for i, d := range s.WallDelayTicks {
		if d > 200 || s.WallDelaySeconds[i] < 0.3 || s.WallDelaySeconds[i] > 1 {
			t.Errorf("wall delay %d ticks, %.3f s", d, s.WallDelaySeconds[i])
		}
	}

	type assetLine struct {
		Asset, Kind   string
		Starts, Ended int
		P10, P50, P90 *float64
	}
	byAsset := map[string]assetLine{}
	total := 0
	for _, ln := range runFX(t, path, "--assets") {
		noName(ln)
		var a assetLine
		if err := json.Unmarshal([]byte(ln), &a); err != nil {
			t.Fatal(err)
		}
		if _, dup := byAsset[a.Asset]; dup || !hex16.MatchString(a.Asset) || a.Ended > a.Starts {
			t.Errorf("asset line %s", ln)
		}
		if (a.P50 == nil) != (a.Ended == 0) || (a.P50 != nil && (*a.P10 > *a.P50 || *a.P50 > *a.P90)) {
			t.Errorf("asset line %s: lifetimes", ln)
		}
		byAsset[a.Asset] = a
		total += a.Starts
	}
	if total != 2246 {
		t.Errorf("assets total %d starts, want 2246", total)
	}
	for id, want := range map[string]struct {
		kind   string
		starts int
	}{
		"e9e0554d00000000": {"reinforcement", 9}, "17f40c4a06000000": {"smoke", 2}, "d56d415800000000": {"", 30},
	} {
		if a := byAsset[id]; a.Kind != want.kind || a.Starts != want.starts {
			t.Errorf("asset %s: %+v, want kind %q and %d starts", id, a, want.kind, want.starts)
		}
	}
	if a := byAsset["17f40c4a06000000"]; a.P50 == nil || *a.P50 < 13.9 || *a.P50 > 14.1 {
		t.Errorf("smoke lifetime %+v, want a median of 14 s", a)
	}

	for _, bad := range [][]string{{"--summary", "--assets", path}, {}, {"--nope", path}} {
		var out, errb bytes.Buffer
		if code := run(append([]string{"fx"}, bad...), &out, &errb); code == 0 {
			t.Errorf("fx %v exits 0", bad)
		}
	}
}
