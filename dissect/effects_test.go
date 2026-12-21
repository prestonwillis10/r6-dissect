package dissect

import (
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"hash/crc32"
	"math"
	"reflect"
	"slices"
	"strings"
	"testing"

	wire "github.com/redraskal/r6-dissect/dissect/wire"
)

// fxEntryBytes encodes one FX entry holding the given starts, vectors and ends (wire.ParseFXEntry's
// grammar); a section with no record is left out of the mask.
func fxEntryBytes(starts []wire.FXStart, vecs []wire.FXVector, ends []uint32) []byte {
	var mask byte
	var body []byte
	u32 := func(v uint32) { body = binary.LittleEndian.AppendUint32(body, v) }
	if len(starts) > 0 {
		mask |= 0x01
		u32(uint32(len(starts)))
		for _, s := range starts {
			body = append(body, s.Asset[:]...)
			body = append(body, s.Owner[:]...)
			u32(s.Instance)
			u32(s.Word20)
			body = append(body, s.Target[:]...)
			u32(s.Word32)
		}
	}
	if len(vecs) > 0 {
		mask |= 0x10
		u32(uint32(len(vecs)))
		for _, v := range vecs {
			u32(v.Instance)
			body = append(body, v.Param[:]...)
			for _, f := range v.Value {
				u32(math.Float32bits(f))
			}
		}
	}
	if len(ends) > 0 {
		mask |= 0x02
		u32(uint32(len(ends)))
		for _, e := range ends {
			u32(e)
			body = append(body, 0, 0, 0)
		}
	}
	return append([]byte{mask}, body...)
}

func fxAssetOf(hex16 string) wire.FXAsset {
	var a wire.FXAsset
	if n, err := hex.Decode(a[:], []byte(hex16)); err != nil || n != len(a) {
		panic("bad asset " + hex16)
	}
	return a
}

// effectsWithoutHits is a copy of e without its hits, for tests that compare sidecars read with and
// without the character link the hits depend on.
func effectsWithoutHits(e *TimelineEffects) *TimelineEffects {
	if e == nil {
		return nil
	}
	c := *e
	c.Hits = nil
	return &c
}

func dumpJSON(v any) string {
	b, _ := json.MarshalIndent(v, "", "  ")
	return string(b)
}

var (
	fxSmoke     = fxAssetOf("17f40c4a06000000")
	fxExplosion = fxAssetOf("862c0c4c09000000")
	fxFire      = fxAssetOf("c927cc0934000000")
	fxUntabled  = fxAssetOf("ac500e6c0c000000")
	fxOwnerA    = wire.Handle{0xa1, 0, 0, 0, 0, 0, 0, 0x20}
	fxOwnerB    = wire.Handle{0xb2, 0, 0, 0, 0, 0, 0, 0x20}
	fxCharP3    = wire.Handle{0xc3, 0, 0, 0, 0, 0, 0, 0x10}
	fxCharNone  = wire.Handle{0xc9, 0, 0, 0, 0, 0, 0, 0x10}
)

func fxPos(instance uint32, x, y, z float32) wire.FXVector {
	return wire.FXVector{Instance: instance, Param: wire.FXParamPosition, Value: [4]float32{x, y, z, 0}}
}

func TestFXKind(t *testing.T) {
	want := map[string]string{
		"e9e0554d00000000": "reinforcement", "17f40c4a06000000": "smoke", "862c0c4c09000000": "explosion",
		"b7dc848f10000000": "explosion", "17f8571003000000": "explosion", "c927cc0934000000": "fire",
	}
	for id, kind := range want {
		if got, ok := fxKind(fxAssetOf(id)); !ok || got != kind {
			t.Errorf("fxKind(%s) = %q, %v; want %q", id, got, ok, kind)
		}
	}
	if len(fxAssets) != len(want) {
		t.Errorf("table has %d rows, want the %d of the plan", len(fxAssets), len(want))
	}
	for _, id := range []string{"d56d415800000000", "ac500e6c0c000000", "fb26b0cc05000000", "0000000000000000"} {
		if got, ok := fxKind(fxAssetOf(id)); ok {
			t.Errorf("fxKind(%s) = %q, want no row", id, got)
		}
	}
	if fxBloodAsset.String() != "d56d415800000000" || fxWallAsset.String() != "e9e0554d00000000" {
		t.Errorf("blood %s wall %s", fxBloodAsset, fxWallAsset)
	}
}

func TestReadFX(t *testing.T) {
	prelude := fxEntryBytes([]wire.FXStart{{Asset: fxSmoke, Instance: 5}}, nil, nil)
	envs := []wire.Envelope{
		{Tick: 5000, Payload: fxEntryBytes(
			[]wire.FXStart{{Asset: fxExplosion, Owner: fxOwnerA, Instance: 9}, {Asset: fxFire, Instance: 6}},
			[]wire.FXVector{fxPos(9, 1, 2, 3), fxPos(6, 7, 8, -100)}, nil)},
		{Tick: 5100, Payload: fxEntryBytes(nil, nil, []uint32{6})},
		{Tick: 5150, Payload: nil}, // an empty entry is no entry
		{Tick: 5200, Payload: fxEntryBytes(nil, nil, []uint32{5, 77})},
		{Tick: 5300, Payload: fxEntryBytes([]wire.FXStart{{Asset: fxExplosion, Instance: 9}}, nil, nil)},
		{Tick: 5400, Payload: fxEntryBytes(nil, nil, []uint32{9})},
	}
	lives, st, ok := readFX(prelude, 4590, envs)
	if !ok {
		t.Fatal("readFX failed")
	}
	want := []fxLife{
		{Tick: 4590, End: 5200, Prelude: true, Ended: true, Start: wire.FXStart{Asset: fxSmoke, Instance: 5}},
		{Tick: 5000, HasPos: true, Pos: [3]float32{1, 2, 3}, Start: wire.FXStart{Asset: fxExplosion, Owner: fxOwnerA, Instance: 9}},
		{Tick: 5000, End: 5100, Ended: true, Start: wire.FXStart{Asset: fxFire, Instance: 6}},
		{Tick: 5300, End: 5400, Ended: true, Start: wire.FXStart{Asset: fxExplosion, Instance: 9}},
	}
	if !reflect.DeepEqual(lives, want) {
		t.Errorf("lives\n%+v\nwant\n%+v", lives, want)
	}
	wantSt := fxStats{Entries: 5, Parsed: 5, PreludeStarts: 1, Starts: 3, Ends: 4, UnknownEnds: 1, Restarts: 1, NoPosZ: 1}
	if st != wantSt {
		t.Errorf("stats %+v, want %+v", st, wantSt)
	}

	// No prelude block: the prelude's instance 5 is unknown when it ends.
	if _, st, ok := readFX(nil, 0, envs); !ok || st.UnknownEnds != 2 || st.PreludeStarts != 0 {
		t.Errorf("without the prelude: ok %v %+v, want 2 unknown ends", ok, st)
	}

	bad := append(slices.Clone(envs), wire.Envelope{Tick: 5500, Payload: []byte{0x01}})
	if lives, _, ok := readFX(prelude, 4590, bad); ok || lives != nil {
		t.Errorf("a bad entry: ok %v, %d lives", ok, len(lives))
	}
	if lives, _, ok := readFX([]byte{0x01, 0}, 4590, envs); ok || lives != nil {
		t.Errorf("a bad prelude block: ok %v, %d lives", ok, len(lives))
	}
}

func TestBuildEffects(t *testing.T) {
	seconds := func(tick uint32) (float64, bool) {
		if tick >= 9000 {
			return 0, false
		}
		return float64(tick) / 200, true
	}
	fxCharP4 := wire.Handle{0xc4, 0, 0, 0, 0, 0, 0, 0x10}
	victim := func(h wire.Handle) (string, bool) {
		switch h {
		case fxCharP3:
			return "P3", true
		case fxCharP4:
			return "P4", true
		}
		return "", false
	}
	killed := map[string]uint32{"P3": 500, "P1": 100} // P4 has no Kill event
	lives := []fxLife{
		{Tick: 50, Prelude: true, Start: wire.FXStart{Asset: fxSmoke, Instance: 1}},        // prelude: unlisted
		{Tick: 300, Start: wire.FXStart{Asset: fxExplosion, Owner: fxOwnerB, Instance: 3}}, // unended
		{Tick: 100, End: 2820, Ended: true, HasPos: true, Pos: [3]float32{1, -2, 3}, Start: wire.FXStart{Asset: fxSmoke, Owner: fxOwnerA, Instance: 2}},
		{Tick: 300, End: 9100, Ended: true, Start: wire.FXStart{Asset: fxFire, Instance: 4}},                // end past the table
		{Tick: 400, Start: wire.FXStart{Asset: fxUntabled, Instance: 5}},                                    // untabled
		{Tick: 500, Start: wire.FXStart{Asset: fxBloodAsset, Target: fxCharP3, Instance: 6}},                // a hit on P3
		{Tick: 600, Start: wire.FXStart{Asset: fxBloodAsset, Target: fxCharNone, Instance: 7}},              // blood on no player
		{Tick: 9500, Start: wire.FXStart{Asset: fxBloodAsset, Target: fxCharP3, Instance: 8}},               // a hit past the table
		{Tick: 700, Prelude: true, Start: wire.FXStart{Asset: fxBloodAsset, Target: fxCharP3, Instance: 9}}, // prelude blood: no hit
		{Tick: 501, Start: wire.FXStart{Asset: fxBloodAsset, Target: fxCharP3, Instance: 10}},               // one tick after P3's kill
		{Tick: 800, Start: wire.FXStart{Asset: fxBloodAsset, Target: fxCharP4, Instance: 11}},               // P4 was not killed
	}
	got := buildEffects(lives, seconds, victim, killed)
	f := func(v float64) *float64 { return &v }
	u := func(v uint32) *uint32 { return &v }
	want := &TimelineEffects{
		Events: []TimelineEffect{
			{Tick: 100, TimeSeconds: f(0.5), EndTick: u(2820), DurationSeconds: f(13.6), Asset: "17f40c4a06000000", Kind: "smoke",
				HasPosition: true, X: 1, Y: -2, Z: 3, Entity: fxOwnerA.String()},
			{Tick: 300, TimeSeconds: f(1.5), Asset: "862c0c4c09000000", Kind: "explosion", Entity: fxOwnerB.String()},
			{Tick: 300, TimeSeconds: f(1.5), EndTick: u(9100), Asset: "c927cc0934000000", Kind: "fire"},
		},
		Hits: []TimelineHit{
			{Tick: 500, TimeSeconds: f(2.5), Victim: "P3", Entity: fxCharP3.String()}, // at the kill tick: not after death
			{Tick: 501, TimeSeconds: f(2.505), Victim: "P3", Entity: fxCharP3.String(), AfterDeath: true},
			{Tick: 800, TimeSeconds: f(4), Victim: "P4", Entity: fxCharP4.String()},
			{Tick: 9500, Victim: "P3", Entity: fxCharP3.String(), AfterDeath: true}, // past the table: by tick, not by time
		},
	}
	if len(got.Events) == 3 && got.Events[0].DurationSeconds != nil && math.Abs(*got.Events[0].DurationSeconds-13.6) < 1e-9 {
		got.Events[0].DurationSeconds = f(13.6) // the subtraction of two table times need not be exact
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("buildEffects\n%s\nwant\n%s", dumpJSON(got), dumpJSON(want))
	}
	// In the JSON the key is written only when true.
	if len(got.Hits) == 4 {
		before, _ := json.Marshal(got.Hits[0])
		after, _ := json.Marshal(got.Hits[1])
		if strings.Contains(string(before), "afterDeath") || !strings.Contains(string(after), `"afterDeath":true`) {
			t.Errorf("JSON of a hit at the kill tick %s, one tick after %s; want the key only on the second", before, after)
		}
	}
	// Without any Kill event no hit is after death.
	for _, h := range buildEffects(lives, seconds, victim, nil).Hits {
		if h.AfterDeath {
			t.Errorf("no Kill events: the hit at %d is after death", h.Tick)
		}
	}

	noBlood := buildEffects(lives[:5], seconds, victim, killed)
	if noBlood.Hits != nil || len(noBlood.Events) != 3 {
		t.Errorf("no blood: hits %v (want nil), %d events", noBlood.Hits, len(noBlood.Events))
	}
	nothing := buildEffects([]fxLife{lives[0], lives[4]}, seconds, victim, killed)
	if nothing.Events == nil || len(nothing.Events) != 0 || nothing.Hits != nil {
		t.Errorf("no table life: %+v, want events [] and no hits", nothing)
	}
	missed := buildEffects([]fxLife{lives[6]}, seconds, victim, killed)
	if missed.Hits == nil || len(missed.Hits) != 0 {
		t.Errorf("blood on no player: hits %v, want [] (read, nothing hit)", missed.Hits)
	}
}

func TestKillTicks(t *testing.T) {
	got := killTicks([]TimelineEvent{
		{Tick: 300, Type: Kill, Target: "P2"},
		{Tick: 200, Type: Kill, Target: "P2"}, // the earliest Kill event of a target counts
		{Tick: 100, Type: DBNO, Target: "P3"}, // not a Kill event
		{Tick: 150, Type: Kill},               // no target
		{Tick: 400, Type: Kill, Target: "P4"},
	})
	if want := map[string]uint32{"P2": 200, "P4": 400}; !reflect.DeepEqual(got, want) {
		t.Errorf("killTicks %v, want %v", got, want)
	}
}

func TestPairWalls(t *testing.T) {
	for _, tc := range []struct {
		name          string
		starts, walls []uint32
		want          []int
	}{
		{"two in order", []uint32{100, 400}, []uint32{160, 520}, []int{0, 1}},
		{"window edges", []uint32{100, 1000}, []uint32{100, 1200}, []int{0, 1}},
		{"201 after", []uint32{100}, []uint32{301}, []int{-1}},
		{"before", []uint32{300}, []uint32{99, 299}, []int{-1}},
		{"no wall twice", []uint32{100, 110}, []uint32{150}, []int{0, -1}},
		{"earliest unused", []uint32{100, 110}, []uint32{150, 160}, []int{0, 1}},
		{"unpaired does not shift", []uint32{100, 1000, 1100}, []uint32{1050, 1150}, []int{-1, 0, 1}},
		{"cancelled takes the next", []uint32{100, 250}, []uint32{290}, []int{0, -1}},
		{"no walls", []uint32{5}, nil, []int{-1}},
		{"no starts", nil, []uint32{5}, []int{}},
	} {
		if got := pairWalls(tc.starts, tc.walls); !slices.Equal(got, tc.want) {
			t.Errorf("%s: pairWalls(%v, %v) = %v, want %v", tc.name, tc.starts, tc.walls, got, tc.want)
		}
	}
}

// fxPass builds a wire pass whose only channel is an FX channel with the given envelopes, whose FX
// prelude block is prelude (frame 4590), with players P1..P4 and an empty sidecar.
func fxPass(prelude []byte, envs ...wire.Envelope) *wirePass {
	var id [8]byte
	binary.LittleEndian.PutUint32(id[:], crc32.ChecksumIEEE([]byte("FXChannel")))
	r := &Reader{b: prelude}
	for i := 0; i < 4; i++ {
		r.Header.Players = append(r.Header.Players, Player{ID: uint64(101 + i), Username: "P" + string(rune('1'+i))})
	}
	pre := wire.Prelude{
		Blocks:   []wire.PreludeBlock{{Start: 0, End: len(prelude)}},
		Registry: []wire.RegistryRow{{Kind: "FX", First: 4590}},
	}
	return &wirePass{
		r: r, layout: wire.Layout{Channels: []wire.Channel{{HasHeader: true, ID: id, Envelopes: envs}}},
		prelude: pre, hasPrelude: true, characters: map[wire.Handle]int{}, tl: &Timeline{},
	}
}

func TestEffectsTracker_Registered(t *testing.T) {
	for _, reg := range wireTrackers {
		if reg.order != 80 {
			continue
		}
		if _, ok := reg.make(fxPass(nil)).(*effectsTracker); !ok || !reg.timelineOnly {
			t.Errorf("order 80 makes %T, timeline-only %v; want the effects tracker, timeline-only", reg.make(fxPass(nil)), reg.timelineOnly)
		}
		return
	}
	t.Error("no tracker at order 80")
}

func TestEffectsTracker_Unparsed(t *testing.T) {
	prelude := fxEntryBytes([]wire.FXStart{{Asset: fxSmoke, Instance: 1}}, nil, nil)
	good := wire.Envelope{Tick: 5000, Payload: fxEntryBytes([]wire.FXStart{{Asset: fxSmoke, Owner: fxOwnerA, Instance: 2}}, nil, nil)}
	bad := wire.Envelope{Tick: 5100, Payload: append(fxEntryBytes(nil, nil, []uint32{2}), 0)}

	p := fxPass(prelude, good)
	newEffectsTracker(p).finish(p)
	if p.tl.Effects == nil || len(p.tl.Effects.Events) != 1 || len(p.r.Warnings) != 0 {
		t.Fatalf("a channel that parses: effects %+v, warnings %v", p.tl.Effects, p.r.Warnings)
	}

	p = fxPass(prelude, good, bad)
	newEffectsTracker(p).finish(p)
	if p.tl.Effects != nil || len(p.r.Warnings) != 0 {
		t.Errorf("one entry that does not parse: effects %+v, warnings %v; want neither", p.tl.Effects, p.r.Warnings)
	}

	p = fxPass(prelude, good)
	p.prelude.Registry = nil // no FX prelude block can be found
	newEffectsTracker(p).finish(p)
	if p.tl.Effects != nil || len(p.r.Warnings) != 0 {
		t.Errorf("no FX prelude block: effects %+v, warnings %v; want neither", p.tl.Effects, p.r.Warnings)
	}

	p = fxPass(prelude, good)
	p.layout = wire.Layout{}
	newEffectsTracker(p).finish(p)
	if p.tl.Effects != nil || len(p.r.Warnings) != 0 {
		t.Errorf("no FX channel: effects %+v, warnings %v", p.tl.Effects, p.r.Warnings)
	}

	p = fxPass(prelude, good)
	p.tl = nil
	newEffectsTracker(p).finish(p) // no sidecar: nothing to fill, no panic
}

func TestEffectsTracker_HitsAndWalls(t *testing.T) {
	wallA := wire.Handle{0xe1, 0, 0, 0, 0, 0, 0, 0x30}
	wallB := wire.Handle{0xe2, 0, 0, 0, 0, 0, 0, 0x30}
	envs := []wire.Envelope{
		{Tick: 1060, Payload: fxEntryBytes([]wire.FXStart{{Asset: fxWallAsset, Owner: wallA, Instance: 10}}, nil, nil)},
		{Tick: 1500, Payload: fxEntryBytes([]wire.FXStart{{Asset: fxBloodAsset, Target: fxCharP3, Instance: 11}}, nil, nil)},
		{Tick: 2100, Payload: fxEntryBytes([]wire.FXStart{{Asset: fxWallAsset, Owner: wallB, Instance: 12}}, nil, nil)},
		{Tick: 3100, Payload: fxEntryBytes([]wire.FXStart{{Asset: fxWallAsset, Instance: 13}}, nil, nil)}, // null owner
	}
	p := fxPass(nil, envs...)
	p.characters[fxCharP3] = 2
	events := []TimelineReinforcement{
		{Tick: 1000, Kind: "start", Count: 1, Remaining: 9, Objects: []string{"aa"}, Status: "observed"},
		{Tick: 1200, Kind: "cancel", Count: 1, Remaining: 10, Status: "observed"},
		{Tick: 2000, Kind: "start", Count: 1, Remaining: 9, Object: "keepme0000000000", Status: "observed"},
		{Tick: 3000, Kind: "start", Count: 1, Remaining: 8, Status: "observed"},
		{Tick: 4000, Kind: "start", Count: 1, Remaining: 7, Status: "observed"},
	}
	p.tl.Reinforcements = &TimelineReinforcements{Team: 1, Initial: 10, InitialStatus: "observed", Remaining: 7, Used: 3,
		Started: 4, Cancelled: 1, Events: slices.Clone(events), Status: "observed"}
	before := *p.tl.Reinforcements
	before.Events = slices.Clone(events)
	// P3's Kill event is one tick before the blood on P3; P2's later one does not concern P3.
	p.tl.Events = []TimelineEvent{
		{Seq: 0, Tick: 1499, Type: Kill, Actor: "P1", Target: "P3", Status: "observed"},
		{Seq: 1, Tick: 1600, Type: Kill, Actor: "P3", Target: "P2", Status: "observed"},
	}

	newEffectsTracker(p).finish(p)

	if p.tl.Effects == nil || len(p.tl.Effects.Hits) != 1 || p.tl.Effects.Hits[0].Victim != "P3" || p.tl.Effects.Hits[0].Entity != fxCharP3.String() {
		t.Errorf("hits %+v, want one on P3", p.tl.Effects)
	} else if !p.tl.Effects.Hits[0].AfterDeath {
		t.Errorf("hit on P3 at 1500 after P3's Kill event at 1499: afterDeath false, want true")
	}
	if n := len(p.tl.Effects.Events); n != 3 {
		t.Errorf("%d wall events, want 3", n)
	}
	got := p.tl.Reinforcements
	want := before
	want.Events = slices.Clone(events)
	want.Events[0].Object = wallA.String() // paired, was empty
	// 2000 keeps the value it had; 3000's wall names no owner; 4000 has no wall.
	if !reflect.DeepEqual(*got, want) {
		t.Errorf("reinforcements\n%s\nwant\n%s", dumpJSON(got), dumpJSON(want))
	}
}
