package wire_test

import (
	"encoding/binary"
	"hash/crc32"
	"path/filepath"
	"reflect"
	"testing"

	wire "github.com/redraskal/r6-dissect/dissect/wire"
)

// seatB builds [account u64][image u64][side u32].
func seatB(account uint64, side uint32) []byte {
	return concat(le64(account), le64(0xABCD0000+account), le32(side))
}

const (
	accA, accB, accC = 0x1111, 0x2222, 0x3333
	weapon1, weapon2 = 0xAAAA0001, 0xAAAA0002
	source           = 0xBBBB0001
)

// taggedRec builds one tagged-form record: [kind u8][tick u32] body.
func taggedRec(kind uint8, tick uint32, body ...[]byte) []byte {
	return concat(append([][]byte{{kind}, le32(tick)}, body...)...)
}

// taggedSynthetic is one tagged entry holding every kind, a self-kill (kill whose actor is its
// target) and a synthetic suicide.
func taggedSynthetic() ([]byte, []wire.ChanEvent) {
	p := concat(le32(8),
		taggedRec(1, 100, le64(weapon1), le64(source), seatB(accA, 0), seatB(accB, 1), []byte{1}),
		taggedRec(2, 110, le64(weapon2), le64(source), seatB(accA, 0), seatB(accC, 0), []byte{0}),
		taggedRec(1, 120, le64(weapon1), le64(source), seatB(accB, 1), seatB(accB, 1), []byte{0}),
		taggedRec(3, 130, le64(weapon2), le64(source), seatB(accC, 16)),
		taggedRec(5, 140, le64(source), seatB(accA, 0), seatB(accB, 1)),
		taggedRec(7, 150, le64(source), seatB(accB, 1), seatB(accB, 1)),
		taggedRec(9, 160, le32(3)),
		taggedRec(10, 170, seatB(accA, 0), []byte{2}),
	)
	want := []wire.ChanEvent{
		{Kind: wire.ChanKill, Tick: 100, Actor: accA, Target: accB, Weapon: weapon1, Headshot: true},
		{Kind: wire.ChanTeamKill, Tick: 110, Actor: accA, Target: accC, Weapon: weapon2},
		{Kind: wire.ChanKill, Tick: 120, Actor: accB, Target: accB, Weapon: weapon1},
		{Kind: wire.ChanSuicide, Tick: 130, Target: accC, Weapon: weapon2},
		{Kind: wire.ChanDown, Tick: 140, Actor: accA, Target: accB},
		{Kind: wire.ChanRevive, Tick: 150, Actor: accB, Target: accB},
		{Kind: wire.ChanPhase, Tick: 160, Phase: 3},
		{Kind: wire.ChanDefuser, Tick: 170, Actor: accA, Action: 2},
	}
	return p, want
}

// fiveKill builds one five-list kill record.
func fiveKill(tick, kind uint32, actor, target uint64, weapon uint64, headshot byte) []byte {
	return concat(le32(tick), le32(kind), seatB(actor, 0), seatB(target, 1), le64(weapon), le64(source), []byte{headshot})
}

// fiveListSynthetic is one five-list entry with records in every list.
func fiveListSynthetic() ([]byte, []wire.ChanEvent) {
	p := concat(
		le32(4),
		fiveKill(100, 1, accA, accB, weapon1, 1),
		fiveKill(110, 3, accA, accC, weapon2, 0),
		fiveKill(120, 1, accB, accB, weapon1, 0),
		fiveKill(125, 2, accC, accC, weapon2, 0),
		le32(2),
		concat(le32(130), seatB(accA, 0), seatB(accB, 1), le64(source)),
		concat(le32(135), seatB(accC, 0), seatB(accA, 1), le64(source)),
		le32(1),
		concat(le32(140), seatB(accB, 1), seatB(accB, 1), le64(source)),
		le32(1),
		concat(le32(150), le32(3)),
		le32(2),
		concat(le32(160), le32(1), le64(source), seatB(accA, 0)),
		concat(le32(170), le32(2), le64(source), seatB(accA, 0)),
	)
	want := []wire.ChanEvent{
		{Kind: wire.ChanKill, Tick: 100, Actor: accA, Target: accB, Weapon: weapon1, Headshot: true},
		{Kind: wire.ChanTeamKill, Tick: 110, Actor: accA, Target: accC, Weapon: weapon2},
		{Kind: wire.ChanKill, Tick: 120, Actor: accB, Target: accB, Weapon: weapon1},
		{Kind: wire.ChanKill, Tick: 125, Actor: accC, Target: accC, Weapon: weapon2},
		{Kind: wire.ChanDown, Tick: 130, Actor: accA, Target: accB},
		{Kind: wire.ChanDown, Tick: 135, Actor: accC, Target: accA},
		{Kind: wire.ChanRevive, Tick: 140, Actor: accB, Target: accB},
		{Kind: wire.ChanPhase, Tick: 150, Phase: 3},
		{Kind: wire.ChanDefuser, Tick: 160, Actor: accA, Action: 1},
		{Kind: wire.ChanDefuser, Tick: 170, Actor: accA, Action: 2},
	}
	return p, want
}

// manyTaggedPhases is a tagged entry of n phase records.
func manyTaggedPhases(n int) []byte {
	p := le32(uint32(n))
	for i := 0; i < n; i++ {
		p = append(p, taggedRec(9, uint32(i), le32(3))...)
	}
	return p
}

// manyFiveListPhases is a five-list entry whose phase list holds n records.
func manyFiveListPhases(n int) []byte {
	p := concat(le32(0), le32(0), le32(0), le32(uint32(n)))
	for i := 0; i < n; i++ {
		p = append(p, concat(le32(uint32(i)), le32(3))...)
	}
	return append(p, le32(0)...)
}

// withU32 returns a copy of p with the u32 at off replaced.
func withU32(p []byte, off int, v uint32) []byte {
	out := append([]byte(nil), p...)
	binary.LittleEndian.PutUint32(out[off:], v)
	return out
}

// withByte returns a copy of p with the byte at off replaced.
func withByte(p []byte, off int, v byte) []byte {
	out := append([]byte(nil), p...)
	out[off] = v
	return out
}

func assertRejected(t *testing.T, name string, p []byte) {
	t.Helper()
	if ev, ok := wire.ParseTimelineEntry(p); ok || ev != nil {
		t.Errorf("%s: parsed to %d events (ok %v), want rejected", name, len(ev), ok)
	}
}

func TestParseTimelineEntry_Tagged(t *testing.T) {
	p, want := taggedSynthetic()
	got, ok := wire.ParseTimelineEntry(p)
	if !ok || !reflect.DeepEqual(got, want) {
		t.Fatalf("ok %v\n got %+v\nwant %+v", ok, got, want)
	}
	if got, ok := wire.ParseTimelineEntry(le32(0)); !ok || len(got) != 0 {
		t.Errorf("empty list: %+v ok %v", got, ok)
	}
	if got, ok := wire.ParseTimelineEntry(manyTaggedPhases(4096)); !ok || len(got) != 4096 {
		t.Errorf("4,096 records: %d events, ok %v", len(got), ok)
	}
	// offsets in the first record (kill): kind 4, tick 5, weapon 9, source 17, actor seat 25 (side at
	// 41), target seat 45, headshot 65.
	assertRejected(t, "empty", nil)
	assertRejected(t, "trailing byte", concat(p, []byte{0}))
	assertRejected(t, "missing byte", p[:len(p)-1])
	assertRejected(t, "count one too high", withU32(p, 0, 9))
	assertRejected(t, "count one too low", withU32(p, 0, 7))
	assertRejected(t, "kind 4", withByte(p, 4, 4))
	assertRejected(t, "kind 0", withByte(p, 4, 0))
	assertRejected(t, "side 17", withU32(p, 41, 17))
	assertRejected(t, "headshot 2", withByte(p, 65, 2))
	assertRejected(t, "count above 4,096", manyTaggedPhases(4097))
	assertRejected(t, "count 0xFFFFFFFF", withU32(p, 0, 0xFFFFFFFF))
}

func TestParseTimelineEntry_FiveList(t *testing.T) {
	p, want := fiveListSynthetic()
	got, ok := wire.ParseTimelineEntry(p)
	if !ok || !reflect.DeepEqual(got, want) {
		t.Fatalf("ok %v\n got %+v\nwant %+v", ok, got, want)
	}
	if got, ok := wire.ParseTimelineEntry(make([]byte, 20)); !ok || got == nil || len(got) != 0 {
		t.Errorf("five empty lists: %+v ok %v", got, ok)
	}
	if got, ok := wire.ParseTimelineEntry(manyFiveListPhases(4096)); !ok || len(got) != 4096 {
		t.Errorf("4,096 records: %d events, ok %v", len(got), ok)
	}
	// offsets in the first kill: tick 4, kind 8, actor seat 12 (side at 28), target seat 32, weapon
	// 52, source 60, headshot 68.
	assertRejected(t, "trailing byte", concat(p, []byte{0}))
	assertRejected(t, "missing byte", p[:len(p)-1])
	assertRejected(t, "count one too high", withU32(p, 0, 5))
	assertRejected(t, "kill kind 4", withU32(p, 8, 4))
	assertRejected(t, "kill kind 0", withU32(p, 8, 0))
	assertRejected(t, "side 17", withU32(p, 28, 17))
	assertRejected(t, "headshot 2", withByte(p, 68, 2))
	// Kind 2 is observed only as a kill of oneself: a record of it that names two accounts is rejected.
	oneKill := func(kind uint32, actor, target uint64) []byte {
		return concat(le32(1), fiveKill(125, kind, actor, target, weapon2, 0), le32(0), le32(0), le32(0), le32(0))
	}
	assertRejected(t, "kind 2 with different accounts", oneKill(2, accA, accC))
	if got, ok := wire.ParseTimelineEntry(oneKill(2, accC, accC)); !ok || !reflect.DeepEqual(got,
		[]wire.ChanEvent{{Kind: wire.ChanKill, Tick: 125, Actor: accC, Target: accC, Weapon: weapon2}}) {
		t.Errorf("kind 2 with actor equal to target: ok %v, %+v", ok, got)
	}
	if got, ok := wire.ParseTimelineEntry(oneKill(1, accA, accC)); !ok || len(got) != 1 || got[0].Kind != wire.ChanKill {
		t.Errorf("kind 1 with different accounts: ok %v, %+v", ok, got)
	}
	assertRejected(t, "defuser action 256", withU32(p, len(p)-2*(4+4+8+20)+4, 256))
	assertRejected(t, "count above 4,096", manyFiveListPhases(4097))
	assertRejected(t, "four lists", make([]byte, 16))
}

func timelineID() [8]byte {
	var id [8]byte
	binary.LittleEndian.PutUint32(id[:], crc32.ChecksumIEEE([]byte("TimelineChannel")))
	return id
}

func TestTimelineEvents_Union(t *testing.T) {
	kill := taggedRec(1, 200, le64(weapon1), le64(source), seatB(accA, 0), seatB(accB, 1), []byte{0})
	down := taggedRec(5, 100, le64(source), seatB(accA, 0), seatB(accB, 1))
	phase := taggedRec(9, 100, le32(3))
	l := wire.Layout{Channels: []wire.Channel{
		{HasHeader: true, ID: worldID(), Envelopes: []wire.Envelope{envelope(1, concat(le32(1), down))}},
		{HasHeader: true, ID: timelineID(), Envelopes: []wire.Envelope{
			envelope(10, concat(le32(1), down)),
			{Tick: 11}, // an empty entry
			envelope(12, concat(le32(3), kill, down, phase)),
			envelope(13, []byte{1, 2, 3}),
		}},
	}}
	events, entries, parsed := wire.TimelineEvents(l)
	want := []wire.ChanEvent{
		{Kind: wire.ChanDown, Tick: 100, Actor: accA, Target: accB},
		{Kind: wire.ChanPhase, Tick: 100, Phase: 3},
		{Kind: wire.ChanKill, Tick: 200, Actor: accA, Target: accB, Weapon: weapon1},
	}
	if entries != 3 || parsed != 2 || !reflect.DeepEqual(events, want) {
		t.Fatalf("entries %d parsed %d\n got %+v\nwant %+v", entries, parsed, events, want)
	}
	if events, entries, parsed := wire.TimelineEvents(wire.Layout{}); events != nil || entries != 0 || parsed != 0 {
		t.Fatalf("no Timeline channel: %+v %d %d", events, entries, parsed)
	}
}

// timelinePayloads returns the non-empty Timeline channel payloads of l.
func timelinePayloads(t *testing.T, l wire.Layout) [][]byte {
	t.Helper()
	c, ok := l.Channel("Timeline")
	if !ok {
		t.Fatal("no Timeline channel")
	}
	var out [][]byte
	for _, e := range c.Envelopes {
		if len(e.Payload) > 0 {
			out = append(out, e.Payload)
		}
	}
	return out
}

func TestTimelineEvents_Fixtures(t *testing.T) {
	want := map[string]struct {
		entries int
		kinds   map[wire.ChanEventKind]int
	}{
		"custom_lair_plant_stop.rec": {7, map[wire.ChanEventKind]int{wire.ChanKill: 8, wire.ChanPhase: 1, wire.ChanDefuser: 1}},
		"custom_early_plant.rec":     {8, map[wire.ChanEventKind]int{wire.ChanKill: 8, wire.ChanDown: 2, wire.ChanPhase: 1, wire.ChanDefuser: 2}},
	}
	for _, path := range fixtureRecs(t, "Y11S2", "Y11S3") {
		name := filepath.Base(path)
		t.Run(name, func(t *testing.T) {
			accounts, b := controllerAccounts(t, path)
			ids := map[uint64]bool{}
			for _, a := range accounts {
				ids[a] = true
			}
			l, err := wire.Walk(b)
			if err != nil {
				t.Fatal(err)
			}
			events, entries, parsed := wire.TimelineEvents(l)
			// Rule 6: every entry parses to its last byte.
			if entries == 0 || parsed != entries {
				t.Fatalf("%d entries, %d parsed", entries, parsed)
			}
			kinds := map[wire.ChanEventKind]int{}
			for _, e := range events {
				kinds[e.Kind]++
				for _, a := range []uint64{e.Actor, e.Target} {
					if a != 0 && !ids[a] {
						t.Errorf("event %+v names account %d, not a header player", e, a)
					}
				}
			}
			if w, ok := want[name]; ok && (entries != w.entries || !reflect.DeepEqual(kinds, w.kinds)) {
				t.Errorf("entries %d kinds %v, want %d %v", entries, kinds, w.entries, w.kinds)
			}
			// Rule 5: the same parse one byte off, either way, reads none of the entries.
			shifted := 0
			for _, p := range timelinePayloads(t, l) {
				if _, ok := wire.ParseTimelineEntry(p[1:]); ok {
					shifted++
				}
				if _, ok := wire.ParseTimelineEntry(concat([]byte{0}, p)); ok {
					shifted++
				}
			}
			if shifted != 0 {
				t.Errorf("%d of %d entries shifted by one byte still parse", shifted, 2*entries)
			}
			t.Logf("%d entries, %d events %v", entries, len(events), kinds)
		})
	}
}

func FuzzParseTimelineEntry(f *testing.F) {
	tagged, _ := taggedSynthetic()
	five, _ := fiveListSynthetic()
	f.Add(tagged)
	f.Add(five)
	f.Add([]byte{})
	f.Add(le32(0))
	f.Add(make([]byte, 20))
	f.Add(le32(0xFFFFFFFF))
	f.Fuzz(func(t *testing.T, p []byte) {
		events, ok := wire.ParseTimelineEntry(p)
		if !ok && events != nil {
			t.Fatalf("rejected entry returned %d events", len(events))
		}
		if ok && len(events) > 5*4096 {
			t.Fatalf("%d events", len(events))
		}
	})
}
