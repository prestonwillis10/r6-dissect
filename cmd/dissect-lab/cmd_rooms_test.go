package main

import (
	"bytes"
	"encoding/json"
	"regexp"
	"strings"
	"testing"
)

func runRooms(t *testing.T, args ...string) []string {
	t.Helper()
	var out, errb bytes.Buffer
	if code := run(append([]string{"rooms"}, args...), &out, &errb); code != 0 {
		t.Fatal(code, errb.String())
	}
	return nonEmptyLines(out.String())
}

type roomsTestLine struct {
	Tick        *uint32  `json:"tick"`
	TimeSeconds *float64 `json:"timeSeconds"`
	Player      *string  `json:"player"`
	Via         *string  `json:"via"`
	Room        *string  `json:"room"`
}

type roomsTestSummary struct {
	Rooms         *bool `json:"rooms"`
	BodyChanges   *int  `json:"bodyChanges"`
	DeviceChanges *int  `json:"deviceChanges"`
}

func TestRun_Rooms(t *testing.T) {
	path := fixture(t, "Y11S2", "custom_early_plant.rec")
	names := headerUsernames(t, path)
	plabel := regexp.MustCompile(`^P([1-9]|10)$`)

	lines := runRooms(t, path)
	body, device, empty := 0, 0, 0
	players := map[string]bool{}
	var last uint32
	for _, ln := range lines {
		for _, n := range names {
			if strings.Contains(ln, n) {
				t.Fatalf("line names a player by username: %s", ln)
			}
		}
		var r roomsTestLine
		if err := json.Unmarshal([]byte(ln), &r); err != nil {
			t.Fatal(err)
		}
		if r.Tick == nil || r.TimeSeconds == nil || r.Player == nil || r.Via == nil || r.Room == nil || !plabel.MatchString(*r.Player) {
			t.Fatalf("bad line: %s", ln)
		}
		if *r.Tick < last {
			t.Errorf("tick %d after %d: %s", *r.Tick, last, ln)
		}
		last = *r.Tick
		players[*r.Player] = true
		switch {
		case *r.Room == "":
			empty++
		case *r.Via == "body":
			body++
		case *r.Via == "device":
			device++
		default:
			t.Errorf("via %q: %s", *r.Via, ln)
		}
	}
	if body != 100 || device != 99 || len(players) != 10 || len(lines) != body+device+empty {
		t.Errorf("%d lines: %d body, %d device non-empty, %d empty, %d players; want 100 body and 99 device for 10 players",
			len(lines), body, device, empty, len(players))
	}

	summary := func(path string) roomsTestSummary {
		t.Helper()
		out := runRooms(t, "--summary", path)
		if len(out) != 1 {
			t.Fatalf("--summary printed %d lines", len(out))
		}
		var s roomsTestSummary
		if err := json.Unmarshal([]byte(out[0]), &s); err != nil {
			t.Fatal(err)
		}
		if s.Rooms == nil || s.BodyChanges == nil || s.DeviceChanges == nil {
			t.Fatalf("bad summary: %s", out[0])
		}
		return s
	}
	if s := summary(path); !*s.Rooms || *s.BodyChanges != 100 || *s.DeviceChanges != 99 {
		t.Errorf("summary %+v; want rooms true, 100 body, 99 device", s)
	}

	lair := fixture(t, "Y11S3", "custom_lair_plant_stop.rec")
	lookedUp := runRooms(t, lair)
	if s := summary(lair); !*s.Rooms || *s.BodyChanges != len(lookedUp) || *s.DeviceChanges != 0 || len(lookedUp) == 0 {
		t.Errorf("Y11S3: rooms %t, %d body changes, %d device changes, %d lines; want body changes only",
			*s.Rooms, *s.BodyChanges, *s.DeviceChanges, len(lookedUp))
	}
	for i, line := range lookedUp {
		var change roomsTestLine
		if err := json.Unmarshal([]byte(line), &change); err != nil {
			t.Fatal(err)
		}
		if change.Via == nil || *change.Via != "body" || change.Room == nil || *change.Room == "" ||
			change.Player == nil || !plabel.MatchString(*change.Player) {
			t.Errorf("Y11S3 change %d should be a named body room with an anonymized player", i)
		}
	}
}
