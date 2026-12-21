package main

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"
)

func runMarker(t *testing.T, args ...string) []string {
	t.Helper()
	var out, errb bytes.Buffer
	if code := run(append([]string{"marker"}, args...), &out, &errb); code != 0 {
		t.Fatal(code, errb.String())
	}
	return nonEmptyLines(out.String())
}

func TestRun_Marker(t *testing.T) {
	path := fixture(t, "Y11S3", "custom_clubhouse_short.rec")
	names := headerUsernames(t, path)
	isP := func(s string) bool { return strings.HasPrefix(s, "P") && len(s) >= 2 && len(s) <= 3 }

	lines := runMarker(t, path)
	var markers, decals, pingers, victims, baselines int
	var firstMarker *uint32
	for _, ln := range lines {
		for _, n := range names {
			if strings.Contains(ln, n) {
				t.Fatal("a line names a player by username") // the line is not printed: it would carry the name
			}
		}
		var c struct {
			Channel    string   `json:"channel"`
			Tick       *uint32  `json:"tick"`
			Baseline   *bool    `json:"baseline"`
			Ref        string   `json:"ref"`
			TargetType *string  `json:"targetType"`
			Flag       *uint32  `json:"flag"`
			Kind       *uint32  `json:"kind"`
			Player     string   `json:"player"`
			Target     *string  `json:"target"`
			Asset      *string  `json:"asset"`
			Family     *uint32  `json:"family"`
			NZ         *float32 `json:"nz"`
			Victim     string   `json:"victim"`
		}
		if err := json.Unmarshal([]byte(ln), &c); err != nil {
			t.Fatal(err)
		}
		if c.Tick == nil || c.Baseline == nil {
			t.Fatalf("line lacks tick or baseline: %s", ln)
		}
		if *c.Baseline {
			baselines++
		}
		if c.Victim != "" {
			victims++
			if !isP(c.Victim) {
				t.Errorf("victim is not P1..P10: %s", ln)
			}
		}
		switch c.Channel {
		case "Marker":
			markers++
			if firstMarker == nil {
				firstMarker = c.Tick
				if !*c.Baseline {
					t.Errorf("the first Marker line is not the baseline: %s", ln)
				}
			}
			if c.TargetType == nil || len(*c.TargetType) != 16 || c.Flag == nil || c.Kind == nil {
				t.Errorf("Marker line lacks a raw field: %s", ln)
				continue
			}
			if *c.Flag == 0 {
				if c.Ref != "" {
					t.Errorf("a flag-0 line shows its account: %s", ln)
				}
				if c.Player != "" {
					pingers++
					if !isP(c.Player) {
						t.Errorf("player is not P1..P10: %s", ln)
					}
				}
			} else if c.Player != "" || len(c.Ref) != 16 {
				t.Errorf("a spot line names a pinger or lacks its ref: %s", ln)
			}
		case "Decal":
			decals++
			if c.Target == nil || len(*c.Target) != 16 || c.Asset == nil || len(*c.Asset) != 16 || c.Family == nil || c.NZ == nil {
				t.Errorf("Decal line lacks a raw field: %s", ln)
			}
		default:
			t.Errorf("unknown channel: %s", ln)
		}
	}
	if firstMarker == nil {
		t.Error("no Marker line")
	} else if *firstMarker != 4590 {
		t.Errorf("first Marker line at tick %d, want 4590", *firstMarker)
	}
	if markers == 0 || decals == 0 || pingers == 0 || victims == 0 || baselines != 2 {
		t.Errorf("%d Marker lines (%d with a pinger), %d Decal lines, %d with a victim, %d baseline lines (want 2)", markers, pingers, decals, victims, baselines)
	}

	lines = runMarker(t, "--summary", path)
	if len(lines) != 2 {
		t.Fatalf("--summary printed %d lines, want 2", len(lines))
	}
	for i, want := range []string{"Marker", "Decal"} {
		var s struct {
			Channel        string `json:"channel"`
			Entries        int    `json:"entries"`
			Parsed         int    `json:"parsed"`
			Records        int    `json:"records"`
			Unique         *int   `json:"unique"`
			BaselineParsed bool   `json:"baselineParsed"`
			ShuffledParsed *int   `json:"shuffledParsed"`
		}
		if err := json.Unmarshal([]byte(lines[i]), &s); err != nil {
			t.Fatal(err)
		}
		if s.Channel != want || s.Entries == 0 || s.Parsed != s.Entries || s.Records == 0 || s.Unique == nil || *s.Unique == 0 ||
			*s.Unique > s.Records || !s.BaselineParsed || s.ShuffledParsed == nil || *s.ShuffledParsed*20 > s.Entries {
			t.Errorf("summary %s", lines[i])
		}
	}
}
