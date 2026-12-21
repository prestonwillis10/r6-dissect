package test

import (
	"bytes"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/redraskal/r6-dissect/dissect"
	wire "github.com/redraskal/r6-dissect/dissect/wire"
)

// assetFamily returns the u32 at +4 of a 16-hex-digit asset id (wire.DecalRecord.Family).
func assetFamily(asset string) (uint32, bool) {
	b, err := hex.DecodeString(asset)
	if err != nil || len(b) != 8 {
		return 0, false
	}
	return binary.LittleEndian.Uint32(b[4:]), true
}

// decalCount returns the number of decals in the Decal prelude block and in the stream of one round,
// read with dissect/wire alone. ok is false when an entry does not parse.
func decalCount(t *testing.T, raw []byte) (int, bool) {
	t.Helper()
	r, err := dissect.NewReader(bytes.NewReader(raw))
	if err != nil {
		t.Fatal(err)
	}
	b := r.Data()
	lay, err := wire.Walk(b)
	if err != nil {
		t.Fatal(err)
	}
	pre, _ := wire.ParsePrelude(b)
	rows, _ := wire.ParseRegistry(raw)
	base, _, ok := pre.WithRegistry(rows).ChannelPayload(b, lay, "Decal")
	if !ok {
		return 0, false
	}
	e, ok := wire.ParseDecalEntry(base)
	if !ok {
		return 0, false
	}
	n := len(e.Decals)
	for _, c := range lay.Channels {
		if !c.HasHeader || wire.ChannelName(c.ID) != "Decal" {
			continue
		}
		for _, env := range c.Envelopes {
			if len(env.Payload) == 0 {
				continue
			}
			e, ok := wire.ParseDecalEntry(env.Payload)
			if !ok {
				return 0, false
			}
			n += len(e.Decals)
		}
	}
	return n, true
}

func TestTimeline_Impacts(t *testing.T) {
	for _, path := range timelineFixtures(t, "Y11S2", "Y11S3") {
		name := filepath.Base(path)
		raw, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		r, tl := readRaw(t, raw, true)
		if tl.Impacts == nil {
			t.Errorf("%s: no impacts", name)
			continue
		}
		usernames, characters := roundNames(r, tl)
		events := tl.Impacts.Events
		if len(events) == 0 {
			t.Errorf("%s: no impact events", name)
			continue
		}
		if n, ok := decalCount(t, raw); !ok || n != len(events) {
			t.Errorf("%s: %d events, %d decals in the channel (ok %v)", name, len(events), n, ok)
		}
		victims, blood := 0, 0
		for i, e := range events {
			if i > 0 && e.Tick < events[i-1].Tick {
				t.Errorf("%s: event %d at tick %d before the previous %d", name, i, e.Tick, events[i-1].Tick)
			}
			if e.TimeSeconds == nil {
				t.Errorf("%s: event %d (tick %d) has no timeSeconds", name, i, e.Tick)
			}
			fam, ok := assetFamily(e.Asset)
			if !ok || len(e.Entity) != 16 {
				t.Errorf("%s: event %d has asset %q, entity %q", name, i, e.Asset, e.Entity)
			}
			if fam == 3 || fam == 6 {
				blood++
			}
			if e.Victim == "" {
				if characters[e.Entity] {
					t.Errorf("%s: event %d landed on a character and names no victim", name, i)
				}
				continue
			}
			victims++
			if name == "custom_clubhouse_short.rec" {
				switch e.Asset {
				case "fc5e7f4d02000000", "fd5e7f4d02000000", "fe5e7f4d02000000":
				default:
					t.Errorf("%s: event %d names a victim with unobserved asset %s", name, i, e.Asset)
				}
			}
			if !usernames[e.Victim] || !characters[e.Entity] {
				t.Errorf("%s: event %d (tick %d) victim is not a header player or its entity is not a character", name, i, e.Tick)
			}
			if fam == 3 || fam == 6 {
				t.Errorf("%s: blood decal %d (tick %d, asset %s) has a victim", name, i, e.Tick, e.Asset)
			}
		}
		if name == "custom_early_plant.rec" && events[0].Tick != 434 {
			t.Errorf("%s: earliest event at tick %d, want 434 (the Decal baseline)", name, events[0].Tick)
		}
		t.Logf("%s: %d events, %d with a victim, %d blood; earliest at tick %d", name, len(events), victims, blood, events[0].Tick)
	}
}

// TestTimeline_Impacts_Corrupt corrupts one Decal entry of the early-plant fixture in place: impacts
// is absent, and nothing else in the sidecar or the round JSON changes.
func TestTimeline_Impacts_Corrupt(t *testing.T) {
	raw, err := os.ReadFile("data/replays/valid/Y11S2/custom_early_plant.rec")
	if err != nil {
		t.Fatal(err)
	}
	r0, tl0 := readRaw(t, raw, true)
	if tl0.Impacts == nil {
		t.Fatal("no impacts on the intact round")
	}

	r, err := dissect.NewReader(bytes.NewReader(raw))
	if err != nil {
		t.Fatal(err)
	}
	lay, err := wire.Walk(r.Data())
	if err != nil {
		t.Fatal(err)
	}
	corrupted := false
	for _, c := range lay.Channels {
		if corrupted || !c.HasHeader || wire.ChannelName(c.ID) != "Decal" {
			continue
		}
		for _, env := range c.Envelopes {
			e, ok := wire.ParseDecalEntry(env.Payload)
			if !ok || len(e.Decals) == 0 || e.Zones != 0 {
				continue
			}
			// One decal more than the entry holds: an empty zone list is 4 bytes, short of a decal.
			binary.LittleEndian.PutUint32(env.Payload, uint32(len(e.Decals)+1))
			if _, ok := wire.ParseDecalEntry(env.Payload); ok {
				t.Fatal("the corrupted entry still parses")
			}
			corrupted = true
			break
		}
	}
	if !corrupted {
		t.Fatal("no Decal entry to corrupt")
	}
	r.EnableTimeline()
	if err := r.Read(); !dissect.Ok(err) {
		t.Fatal(err)
	}
	tl, err := r.Timeline()
	if err != nil {
		t.Fatal(err)
	}
	if tl.Impacts != nil {
		t.Errorf("impacts with %d events from a round whose Decal entry does not parse", len(tl.Impacts.Events))
	}
	if tl.Pings == nil {
		t.Error("pings dropped with the corrupted Decal entry")
	}
	if len(r.Warnings) != len(r0.Warnings) {
		t.Errorf("%d warnings, %d on the intact round", len(r.Warnings), len(r0.Warnings))
	}
	want, _ := json.Marshal(r0.Output())
	got, _ := json.Marshal(r.Output())
	if !bytes.Equal(got, want) {
		t.Error("the round JSON changed with the corrupted Decal entry")
	}
	tl.Impacts, tl0.Impacts = nil, nil
	want, _ = json.Marshal(tl0)
	got, _ = json.Marshal(tl)
	if !bytes.Equal(got, want) {
		t.Error("the sidecar changed beyond impacts")
	}
}
