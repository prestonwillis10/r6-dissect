package wire_test

import (
	"encoding/binary"
	"hash/crc32"
	"path/filepath"
	"reflect"
	"testing"

	wire "github.com/redraskal/r6-dissect/dissect/wire"
)

func TestParseWorldEntry(t *testing.T) {
	for _, tc := range []struct {
		name string
		p    []byte
		want wire.WorldEvent
	}{
		{"mask 1", concat([]byte{1}, le32(45000)), wire.WorldEvent{DurationMs: 45000, HasDuration: true}},
		{"mask 2", []byte{2, 3}, wire.WorldEvent{Round: 3, HasRound: true}},
		{"mask 4", concat([]byte{4}, le16(0x0010)), wire.WorldEvent{Phase: wire.WorldPhaseEnd, HasPhase: true}},
		{"mask 5", concat([]byte{5}, le32(180000), le16(0x0008)),
			wire.WorldEvent{DurationMs: 180000, HasDuration: true, Phase: wire.WorldPhaseAction, HasPhase: true}},
		{"mask 7", concat([]byte{7}, le32(45000), []byte{0}, le16(0x0004)),
			wire.WorldEvent{DurationMs: 45000, HasDuration: true, Round: 0, HasRound: true, Phase: wire.WorldPhasePrep, HasPhase: true}},
	} {
		got, ok := wire.ParseWorldEntry(tc.p)
		if !ok || got != tc.want {
			t.Errorf("%s: %+v ok %v, want %+v", tc.name, got, ok, tc.want)
		}
	}
	for _, tc := range []struct {
		name string
		p    []byte
	}{
		{"empty", nil},
		{"mask 0", []byte{0}},
		{"mask 8", concat([]byte{8}, le32(1))},
		{"mask 0x81", concat([]byte{0x81}, le32(1))},
		{"trailing byte", concat([]byte{5}, le32(180000), le16(0x0008), []byte{0})},
		{"short duration", []byte{1, 0xc8, 0xaf, 0}},
		{"short phase", []byte{4, 0x10}},
		{"mask 7 missing phase", concat([]byte{7}, le32(45000), []byte{0})},
	} {
		if got, ok := wire.ParseWorldEntry(tc.p); ok {
			t.Errorf("%s: parsed %+v", tc.name, got)
		}
	}
}

func worldID() [8]byte {
	var id [8]byte
	binary.LittleEndian.PutUint32(id[:], crc32.ChecksumIEEE([]byte("WorldChannel")))
	return id
}

func TestWorldEvents_Synthetic(t *testing.T) {
	l := wire.Layout{Channels: []wire.Channel{
		{HasHeader: true, ID: [8]byte{1}, Envelopes: []wire.Envelope{envelope(1, []byte{4, 0x10, 0})}},
		{HasHeader: true, ID: worldID(), Envelopes: []wire.Envelope{
			envelope(12, concat([]byte{1}, le32(45000))),
			{Tick: 13}, // an empty entry (ParseEnvelopeAt does not build one)
			envelope(45, concat([]byte{4}, le16(0x0004))),
			envelope(46, []byte{9}),
		}},
	}}
	events, entries, parsed := wire.WorldEvents(l)
	want := []wire.WorldEvent{
		{Tick: 12, DurationMs: 45000, HasDuration: true},
		{Tick: 45, Phase: wire.WorldPhasePrep, HasPhase: true},
	}
	if entries != 3 || parsed != 2 || !reflect.DeepEqual(events, want) {
		t.Fatalf("entries %d parsed %d events %+v", entries, parsed, events)
	}
	if events, entries, parsed := wire.WorldEvents(wire.Layout{}); events != nil || entries != 0 || parsed != 0 {
		t.Fatalf("no World channel: %+v %d %d", events, entries, parsed)
	}
}

func TestWorldEvents_Fixtures(t *testing.T) {
	want := map[string][]wire.WorldEvent{
		"custom_lair_plant_stop.rec": {
			{Tick: 12, DurationMs: 45000, HasDuration: true},
			{Tick: 45, Phase: wire.WorldPhasePrep, HasPhase: true},
			{Tick: 10321, DurationMs: 180000, HasDuration: true, Phase: wire.WorldPhaseAction, HasPhase: true},
			{Tick: 37448, DurationMs: 3000, HasDuration: true, Phase: wire.WorldPhaseEnd, HasPhase: true},
		},
		"custom_early_plant.rec": {
			{Tick: 14, DurationMs: 45000, HasDuration: true, Phase: wire.WorldPhasePrep, HasPhase: true},
			{Tick: 5436, DurationMs: 180000, HasDuration: true, Phase: wire.WorldPhaseAction, HasPhase: true},
			{Tick: 12220, DurationMs: 3000, HasDuration: true, Phase: wire.WorldPhaseEnd, HasPhase: true},
		},
	}
	for _, path := range fixtureRecs(t, "Y11S2", "Y11S3") {
		l, err := wire.Walk(decompress(t, path))
		if err != nil {
			t.Fatal(err)
		}
		events, entries, parsed := wire.WorldEvents(l)
		name := filepath.Base(path)
		if entries == 0 || entries != parsed {
			t.Errorf("%s: %d entries, %d parsed", name, entries, parsed)
		}
		ends := 0
		for _, e := range events {
			if e.HasPhase && e.Phase == wire.WorldPhaseEnd {
				ends++
			}
		}
		if ends != 1 {
			t.Errorf("%s: %d end events: %+v", name, ends, events)
		}
		if w, ok := want[name]; ok && !reflect.DeepEqual(events, w) {
			t.Errorf("%s:\n got %+v\nwant %+v", name, events, w)
		}
	}
}
