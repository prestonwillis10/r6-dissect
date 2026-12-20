package dissect

import (
	"encoding/binary"
	"hash/crc32"
	"math"
	"testing"

	wire "github.com/redraskal/r6-dissect/dissect/wire"
)

// markerRec builds a Marker record whose Ref holds the account as a little-endian u64.
func markerRec(account uint64, flag, kind uint32, x float32, cleared byte) wire.MarkerRecord {
	var ref wire.Handle
	binary.LittleEndian.PutUint64(ref[:], account)
	return wire.MarkerRecord{X: x, Y: 2, Z: 3, Ref: ref, Flag: flag, Kind: kind, Cleared: cleared, Audience: 3}
}

func markerEntry(recs ...wire.MarkerRecord) wire.MarkerEntry { return wire.MarkerEntry{Records: recs} }

// halfSeconds is a frame table of 0.5 s per tick that covers ticks below 1000.
func halfSeconds(tick uint32) (float64, bool) { return float64(tick) / 2, tick < 1000 }

func TestPingTracker(t *testing.T) {
	players := []Player{{ID: 11, Username: "P1"}, {ID: 22, Username: "P2"}, {ID: 33, Username: "P3"}}
	character := wire.Handle{0xc1, 0xc2}
	characters := map[wire.Handle]int{character: 2}

	base := markerRec(11, 0, 3, 1, 0)
	resend := base
	cleared := base
	cleared.Cleared = 1
	spot := wire.MarkerRecord{X: 4, Ref: character, Flag: 2, Kind: 6, Audience: 5}
	typed := markerRec(22, 0, 1, 7, 0)
	typed.TargetType = [8]byte{0x22, 0x6a, 0xe8, 0x12, 0x30}
	unknownAccount := markerRec(99, 0, 3, 8, 0)
	unknownHandle := wire.MarkerRecord{X: 9, Ref: wire.Handle{0xde, 0xad}, Flag: 1, Kind: 6}
	spotWrongKind := wire.MarkerRecord{X: 10, Ref: character, Flag: 1, Kind: 3}
	late := markerRec(22, 0, 3, 12, 0)

	entries := []markerAt{
		{tick: 50, e: markerEntry(base)},
		{tick: 120, e: markerEntry(resend)},
		{tick: 200, e: markerEntry(cleared)},
		{tick: 210, e: markerEntry(spot, typed)},
		{tick: 220, e: markerEntry(unknownAccount, unknownHandle, spotWrongKind)},
		{tick: 2000, e: markerEntry(late)},
	}
	got := pingsFrom(entries, players, characters, halfSeconds)
	want := []TimelinePing{
		{Tick: 50, Player: "P1", Kind: "ping", X: 1, Y: 2, Z: 3},
		{Tick: 210, Kind: "spot", X: 4, Victim: "P3"},
		{Tick: 210, Player: "P2", Kind: "ping", X: 7, Y: 2, Z: 3, TargetType: "226ae81230000000"},
		{Tick: 2000, Player: "P2", Kind: "ping", X: 12, Y: 2, Z: 3},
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

	// A position differing in its bits alone is not a re-send.
	negZero := markerRec(11, 0, 3, float32(math.Copysign(0, -1)), 0)
	posZero := markerRec(11, 0, 3, 0, 0)
	if got := pingsFrom([]markerAt{{tick: 1, e: markerEntry(posZero, negZero)}}, players, characters, halfSeconds); len(got) != 2 {
		t.Errorf("+0 and -0: %d events, want 2", len(got))
	}
	if got := pingsFrom(nil, players, characters, halfSeconds); got == nil || len(got) != 0 {
		t.Errorf("no entries: %+v, want an empty list", got)
	}
}

// channelIDOf returns a channel header id that wire.ChannelName reads as name.
func channelIDOf(name string) [8]byte {
	var id [8]byte
	binary.LittleEndian.PutUint32(id[:], crc32.ChecksumIEEE([]byte(name+"Channel")))
	return id
}

func TestChannelEntries(t *testing.T) {
	one := func(x float32) []byte {
		rec := make([]byte, 55)
		binary.LittleEndian.PutUint32(rec, math.Float32bits(x))
		return append(append([]byte{1, 0}, rec...), 0, 0)
	}
	base, env1, env2 := one(1), one(2), one(3)
	b := append(append(append([]byte{}, base...), env1...), env2...)
	env := func(tick uint32, start, end int) wire.Envelope {
		return wire.Envelope{Tick: tick, Payload: b[start:end]}
	}
	n := len(base)
	lay := wire.Layout{Channels: []wire.Channel{
		{HasHeader: true, ID: channelIDOf("HUD")},
		{HasHeader: true, ID: channelIDOf("Marker"), Envelopes: []wire.Envelope{env(90, n, 2*n), env(95, 0, 0), env(100, 2*n, 3*n)}},
	}}
	pre := wire.Prelude{Blocks: []wire.PreludeBlock{{Start: 0, End: 0}, {Start: 0, End: n}}}.
		WithRegistry([]wire.RegistryRow{{Kind: "HUD"}, {Kind: "Marker", First: 50}})

	got, ok := channelEntries(b, lay, pre, "Marker", wire.ParseMarkerEntry)
	if !ok || len(got) != 3 {
		t.Fatalf("ok %v, %d entries, want 3", ok, len(got))
	}
	for i, w := range []struct {
		tick uint32
		x    float32
	}{{50, 1}, {90, 2}, {100, 3}} {
		if got[i].tick != w.tick || got[i].e.Records[0].X != w.x {
			t.Errorf("entry %d: tick %d x %v, want %d %v", i, got[i].tick, got[i].e.Records[0].X, w.tick, w.x)
		}
	}

	// One entry that does not parse exactly drops the channel.
	bad := wire.Layout{Channels: []wire.Channel{lay.Channels[0], lay.Channels[1]}}
	bad.Channels[1].Envelopes = append([]wire.Envelope{}, lay.Channels[1].Envelopes...)
	bad.Channels[1].Envelopes[2].Payload = b[2*n : 3*n-1]
	if got, ok := channelEntries(b, bad, pre, "Marker", wire.ParseMarkerEntry); ok || got != nil {
		t.Errorf("a short entry: ok %v, %d entries", ok, len(got))
	}
	// A baseline that does not parse drops the channel.
	badPre := wire.Prelude{Blocks: []wire.PreludeBlock{{Start: 0, End: 0}, {Start: 0, End: n - 1}}}.
		WithRegistry([]wire.RegistryRow{{Kind: "HUD"}, {Kind: "Marker", First: 50}})
	if _, ok := channelEntries(b, lay, badPre, "Marker", wire.ParseMarkerEntry); ok {
		t.Error("a short baseline parsed")
	}
	// No registry: the baseline cannot be found, so the channel is not read.
	if _, ok := channelEntries(b, lay, wire.Prelude{Blocks: pre.Blocks}, "Marker", wire.ParseMarkerEntry); ok {
		t.Error("read without a registry")
	}
	// No Marker channel.
	if _, ok := channelEntries(b, wire.Layout{Channels: lay.Channels[:1]}, pre, "Marker", wire.ParseMarkerEntry); ok {
		t.Error("read without a Marker channel")
	}
	// An empty baseline adds nothing.
	emptyPre := wire.Prelude{Blocks: []wire.PreludeBlock{{Start: 0, End: 0}, {Start: 0, End: 0}}}.
		WithRegistry([]wire.RegistryRow{{Kind: "HUD"}, {Kind: "Marker", First: 50}})
	if got, ok := channelEntries(b, lay, emptyPre, "Marker", wire.ParseMarkerEntry); !ok || len(got) != 2 || got[0].tick != 90 {
		t.Errorf("an empty baseline: ok %v, %d entries", ok, len(got))
	}
}
