package test

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/redraskal/r6-dissect/dissect"
	wire "github.com/redraskal/r6-dissect/dissect/wire"
)

// roundNames returns the header usernames and the character entity ids of a round's sidecar.
func roundNames(r *dissect.Reader, tl *dissect.Timeline) (usernames, characters map[string]bool) {
	usernames, characters = map[string]bool{}, map[string]bool{}
	for _, p := range r.Header.Players {
		usernames[p.Username] = true
	}
	for _, e := range tl.Entities {
		if e.Kind == "character" {
			characters[e.ID] = true
		}
	}
	return usernames, characters
}

func TestTimeline_Pings(t *testing.T) {
	wantSpots := map[string]int{
		"custom_early_plant.rec":     2,
		"custom_solid_snake.rec":     6,
		"custom_clubhouse_short.rec": 0,
		"custom_fortress_plant.rec":  26,
		"custom_lair_plant_stop.rec": 9,
	}
	for _, path := range timelineFixtures(t, "Y11S2", "Y11S3") {
		name := filepath.Base(path)
		raw, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		r, tl := readRaw(t, raw, true)
		if tl.Pings == nil {
			t.Errorf("%s: no pings", name)
			continue
		}
		usernames, characters := roundNames(r, tl)
		events := tl.Pings.Events
		if len(events) == 0 {
			t.Errorf("%s: no ping events", name)
			continue
		}
		pings, spots, typed := 0, 0, 0
		for i, e := range events {
			if i > 0 && e.Tick < events[i-1].Tick {
				t.Errorf("%s: event %d at tick %d before the previous %d", name, i, e.Tick, events[i-1].Tick)
			}
			if e.TimeSeconds == nil {
				t.Errorf("%s: event %d (tick %d) has no timeSeconds", name, i, e.Tick)
			}
			if e.TargetType != "" {
				typed++
				if len(e.TargetType) != 16 || characters[e.TargetType] {
					t.Errorf("%s: event %d has target type %s, not an asset id", name, i, e.TargetType)
				}
			}
			switch e.Kind {
			case "ping":
				pings++
				if !usernames[e.Player] || e.Player == "" || e.Victim != "" {
					t.Errorf("%s: ping %d (tick %d) does not name one header player as pinger and no victim", name, i, e.Tick)
				}
			case "spot":
				spots++
				if e.Player != "" {
					t.Errorf("%s: spot %d (tick %d) names a pinger", name, i, e.Tick)
				}
				if !usernames[e.Victim] || e.Victim == "" || e.TargetType != "" {
					t.Errorf("%s: spot %d (tick %d) victim is not a header player, or it has a target type", name, i, e.Tick)
				}
			default:
				t.Errorf("%s: event %d has kind %q", name, i, e.Kind)
			}
		}
		if want, ok := wantSpots[name]; ok && spots != want {
			t.Errorf("%s: got %d emitted spots, want %d", name, spots, want)
		}
		if name == "custom_clubhouse_short.rec" && events[0].Tick != 4590 {
			t.Errorf("%s: earliest event at tick %d, want 4590 (the Marker baseline)", name, events[0].Tick)
		}
		t.Logf("%s: %d events (%d pings, %d with a target type; %d spots), earliest at tick %d", name, len(events), pings, typed, spots, events[0].Tick)
	}
}

// TestTimeline_Pings_Corrupt corrupts one Marker entry of the clubhouse fixture in place, so that it
// no longer parses to its last byte: pings is absent, nothing else in the sidecar or the round JSON
// changes, and no warning is added.
func TestTimeline_Pings_Corrupt(t *testing.T) {
	raw, err := os.ReadFile("data/replays/valid/Y11S3/custom_clubhouse_short.rec")
	if err != nil {
		t.Fatal(err)
	}
	r0, tl0 := readRaw(t, raw, true)
	if tl0.Pings == nil {
		t.Fatal("no pings on the intact round")
	}

	r, err := dissect.NewReader(bytes.NewReader(raw))
	if err != nil {
		t.Fatal(err)
	}
	b := r.Data()
	lay, err := wire.Walk(b)
	if err != nil {
		t.Fatal(err)
	}
	corrupted := false
	for _, c := range lay.Channels {
		if corrupted || !c.HasHeader || wire.ChannelName(c.ID) != "Marker" {
			continue
		}
		for _, env := range c.Envelopes {
			e, ok := wire.ParseMarkerEntry(env.Payload)
			if !ok || len(e.Actions) != 0 {
				continue
			}
			// The second list's count goes from 0 to 1: the entry now ends 42 bytes short.
			env.Payload[len(env.Payload)-2] = 1
			if _, ok := wire.ParseMarkerEntry(env.Payload); ok {
				t.Fatal("the corrupted entry still parses")
			}
			corrupted = true
			break
		}
	}
	if !corrupted {
		t.Fatal("no Marker entry to corrupt")
	}
	r.EnableTimeline()
	if err := r.Read(); !dissect.Ok(err) {
		t.Fatal(err)
	}
	tl, err := r.Timeline()
	if err != nil {
		t.Fatal(err)
	}
	if tl.Pings != nil {
		t.Errorf("pings with %d events from a round whose Marker entry does not parse", len(tl.Pings.Events))
	}
	if len(r.Warnings) != len(r0.Warnings) {
		t.Errorf("%d warnings, %d on the intact round", len(r.Warnings), len(r0.Warnings))
	}
	want, _ := json.Marshal(r0.Output())
	got, _ := json.Marshal(r.Output())
	if !bytes.Equal(got, want) {
		t.Error("the round JSON changed with the corrupted Marker entry")
	}
	tl.Pings, tl0.Pings = nil, nil
	want, _ = json.Marshal(tl0)
	got, _ = json.Marshal(tl)
	if !bytes.Equal(got, want) {
		t.Error("the sidecar changed beyond pings")
	}
}
