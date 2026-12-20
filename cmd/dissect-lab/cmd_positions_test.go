package main

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"
)

func runPositions(t *testing.T, args ...string) []string {
	t.Helper()
	var out, errb bytes.Buffer
	if code := run(append([]string{"positions"}, args...), &out, &errb); code != 0 {
		t.Fatal(code, errb.String())
	}
	return nonEmptyLines(out.String())
}

func TestRun_Positions(t *testing.T) {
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

	lines := runPositions(t, path)
	if len(lines) == 0 {
		t.Fatal("no lines")
	}
	players, entities := map[string]bool{}, map[string]bool{}
	for _, ln := range lines {
		noNames(ln)
		var s struct {
			Tick        *uint32  `json:"tick"`
			TimeSeconds *float64 `json:"timeSeconds"`
			Player      *string  `json:"player"`
			Entity      *string  `json:"entity"`
			X, Y, Z     *float32
			Yaw         *float32 `json:"yaw"`
		}
		if err := json.Unmarshal([]byte(ln), &s); err != nil {
			t.Fatal(err)
		}
		if s.Tick == nil || s.TimeSeconds == nil || s.Player == nil || s.Entity == nil || s.X == nil || s.Y == nil || s.Z == nil || s.Yaw == nil {
			t.Fatalf("line lacks a key: %s", ln)
		}
		if !strings.HasPrefix(*s.Player, "P") || len(*s.Entity) != 16 {
			t.Fatalf("bad player or entity: %s", ln)
		}
		players[*s.Player], entities[*s.Entity] = true, true
	}
	if len(players) != 10 || len(entities) != 10 {
		t.Errorf("%d players and %d entities, want 10 and 10", len(players), len(entities))
	}

	csv := runPositions(t, path, "--csv")
	if len(csv) != len(lines)+1 || csv[0] != "tick,timeSeconds,player,entity,x,y,z,yaw" {
		t.Fatalf("csv: %d lines, header %q; want %d and the column list", len(csv), csv[0], len(lines)+1)
	}
	for i, row := range csv[1:] {
		noNames(row)
		var s struct {
			Tick   uint32 `json:"tick"`
			Player string `json:"player"`
			Entity string `json:"entity"`
		}
		if err := json.Unmarshal([]byte(lines[i]), &s); err != nil {
			t.Fatal(err)
		}
		f := strings.Split(row, ",")
		if len(f) != 8 || f[0] != jsonNumber(s.Tick) || f[2] != s.Player || f[3] != s.Entity {
			t.Fatalf("csv row %d %q does not match %s", i, row, lines[i])
		}
	}

	sum := runPositions(t, path, "--summary")
	if len(sum) != 1 {
		t.Fatalf("summary: %d lines", len(sum))
	}
	noNames(sum[0])
	var s struct {
		Updates          *int     `json:"updates"`
		WithPosition     *int     `json:"withPosition"`
		ZeroWord         *int     `json:"zeroWord"`
		InRange          *int     `json:"inRange"`
		ExactZero        *int     `json:"exactZero"`
		WithRotation     *int     `json:"withRotation"`
		UnitQuat         *int     `json:"unitQuat"`
		Shift1           *float64 `json:"shift1"`
		Shift2           *float64 `json:"shift2"`
		Shift4           *float64 `json:"shift4"`
		Characters       *int     `json:"characters"`
		Samples          *int     `json:"samples"`
		Over8            *int     `json:"over8"`
		AttackersOutside *bool    `json:"attackersOutside"`
	}
	if err := json.Unmarshal([]byte(sum[0]), &s); err != nil {
		t.Fatal(err)
	}
	if s.Updates == nil || s.WithPosition == nil || s.ZeroWord == nil || s.InRange == nil || s.ExactZero == nil || s.WithRotation == nil ||
		s.UnitQuat == nil || s.Shift1 == nil || s.Shift2 == nil || s.Shift4 == nil || s.Characters == nil || s.Samples == nil ||
		s.Over8 == nil || s.AttackersOutside == nil {
		t.Fatalf("summary lacks a key: %s", sum[0])
	}
	t.Log(sum[0])
	if *s.WithPosition == 0 || *s.ZeroWord != *s.WithPosition || *s.UnitQuat != *s.WithRotation || *s.Updates < *s.WithPosition {
		t.Errorf("zero word %d and unit quaternions %d of %d positions and %d rotations", *s.ZeroWord, *s.UnitQuat, *s.WithPosition, *s.WithRotation)
	}
	if 1000*(*s.InRange) < 995*(*s.WithPosition) || *s.InRange+*s.ExactZero > *s.WithPosition {
		t.Errorf("in range %d, exactly zero %d of %d", *s.InRange, *s.ExactZero, *s.WithPosition)
	}
	if *s.Shift1 > 0.6 || *s.Shift2 > 0.6 || *s.Shift4 > 0.6 {
		t.Errorf("zero-word rates read late %v %v %v, want each ≤ 0.6", *s.Shift1, *s.Shift2, *s.Shift4)
	}
	if *s.Characters != 10 || *s.Samples != len(lines) || *s.Over8 != 0 || !*s.AttackersOutside {
		t.Errorf("characters %d, samples %d (lines %d), over8 %d, attackersOutside %v", *s.Characters, *s.Samples, len(lines), *s.Over8, *s.AttackersOutside)
	}

	var out, errb bytes.Buffer
	if code := run([]string{"positions", path, "--csv", "--summary"}, &out, &errb); code != 2 || out.Len() != 0 {
		t.Errorf("--csv --summary: exit %d, stdout %q", code, out.String())
	}
}

func jsonNumber(v uint32) string {
	b, _ := json.Marshal(v)
	return string(b)
}
