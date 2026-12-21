package dissect

import (
	"testing"

	wire "github.com/redraskal/r6-dissect/dissect/wire"
)

func TestImpactTracker(t *testing.T) {
	players := []Player{{ID: 11, Username: "P1"}, {ID: 22, Username: "P2"}}
	character := wire.Handle{0xc1, 0xc2, 0xc3, 0xc4, 0xc5, 0xc6, 0xc7, 0xc8}
	characters := map[wire.Handle]int{character: 1}
	bullet := [8]byte{0xfe, 0x5e, 0x7f, 0x4d, 0x02, 0, 0, 0}
	concrete := [8]byte{0x52, 0x5f, 0x7f, 0x4d, 0x02, 0, 0, 0}
	blood := [8]byte{0x4c, 0xeb, 0x1c, 0xf5, 0x03, 0, 0, 0}
	wall := wire.Handle{0x01, 0x02}

	entries := []decalAt{
		{tick: 50, e: wire.DecalEntry{Decals: []wire.DecalRecord{{Target: wall, Asset: concrete, X: 1, Y: 2, Z: 3, NZ: 1}}}},
		{tick: 120, e: wire.DecalEntry{Decals: []wire.DecalRecord{
			{Target: character, Asset: bullet, X: 4, Y: 5, Z: 6, NX: 1},
			{Target: wall, Asset: blood, X: 7, Y: 8, Z: 9, NZ: 1},
		}}},
		{tick: 130, e: wire.DecalEntry{Zones: 2}},
		{tick: 2000, e: wire.DecalEntry{Decals: []wire.DecalRecord{{Asset: blood, X: 10}}}},
	}
	got := impactsFrom(entries, players, characters, halfSeconds)
	want := []TimelineImpact{
		{Tick: 50, Asset: "525f7f4d02000000", X: 1, Y: 2, Z: 3, Entity: "0102000000000000"},
		{Tick: 120, Asset: "fe5e7f4d02000000", X: 4, Y: 5, Z: 6, Entity: "c1c2c3c4c5c6c7c8", Victim: "P2"},
		{Tick: 120, Asset: "4ceb1cf503000000", X: 7, Y: 8, Z: 9, Entity: "0102000000000000"},
		{Tick: 2000, Asset: "4ceb1cf503000000", X: 10},
	}
	if len(got) != len(want) {
		t.Fatalf("%d events, want %d: %+v", len(got), len(want), got)
	}
	for i := range want {
		g := got[i]
		ts := g.TimeSeconds
		g.TimeSeconds = nil
		if g != want[i] {
			t.Errorf("event %d: %+v, want %+v", i, g, want[i])
		}
		switch {
		case want[i].Tick < 1000 && (ts == nil || *ts != float64(want[i].Tick)/2):
			t.Errorf("event %d: timeSeconds %v, want %v", i, ts, float64(want[i].Tick)/2)
		case want[i].Tick >= 1000 && ts != nil:
			t.Errorf("event %d: timeSeconds %v beyond the frame table", i, *ts)
		}
	}
	if got := impactsFrom(nil, players, characters, halfSeconds); got == nil || len(got) != 0 {
		t.Errorf("no entries: %+v, want an empty list", got)
	}
	// A zero target is never a character, even if the map holds it.
	if got := impactsFrom([]decalAt{{tick: 1, e: wire.DecalEntry{Decals: []wire.DecalRecord{{Asset: bullet}}}}}, players,
		map[wire.Handle]int{{}: 0}, halfSeconds); len(got) != 1 || got[0].Victim != "" || got[0].Entity != "" {
		t.Errorf("a zero target: %+v", got)
	}
}
