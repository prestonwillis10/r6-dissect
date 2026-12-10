package dissect

import (
	"encoding/binary"
	"encoding/json"
	"hash/crc32"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	wire "github.com/redraskal/r6-dissect/dissect/wire"
)

// ctlEntry builds one Controller entry (ControllerY11S2 layout) whose elements give each account the
// handle after it: ctlEntry(101, h1, 102, h2).
func ctlEntry(pairs ...any) []byte {
	out := []byte{byte(len(pairs) / 2)}
	for i := 0; i < len(pairs); i += 2 {
		h := pairs[i+1].(wire.Handle)
		out = binary.LittleEndian.AppendUint64(out, uint64(pairs[i].(int)))
		out = binary.LittleEndian.AppendUint16(out, 0x0400)
		out = append(out, h[:]...)
	}
	return out
}

// controllerPass builds a wire pass over a layout whose only channel is a Controller channel with
// the given entries (no prelude) and a reader with players P1..P4 (ids 101..104).
func controllerPass(tl *Timeline, entries ...[]byte) *wirePass {
	var id [8]byte
	binary.LittleEndian.PutUint32(id[:], crc32.ChecksumIEEE([]byte("ControllerChannel")))
	c := wire.Channel{HasHeader: true, ID: id}
	for i, e := range entries {
		c.Envelopes = append(c.Envelopes, wire.Envelope{Tick: uint32(10 * (i + 1)), Payload: e})
	}
	r := &Reader{}
	for i := 0; i < 4; i++ {
		r.Header.Players = append(r.Header.Players, Player{ID: uint64(101 + i), Username: "P" + string(rune('1'+i))})
	}
	return &wirePass{r: r, layout: wire.Layout{Channels: []wire.Channel{c}}, characters: map[wire.Handle]int{}, tl: tl}
}

var (
	trA = wire.Handle{0x30, 1, 0, 0, 0, 0, 0, 0x10}
	trB = wire.Handle{0x50, 2, 0, 0, 0, 0, 0, 0x10}
	trC = wire.Handle{0x70, 3, 0, 0, 0, 0, 0, 0x10}
)

// baseEntities is a sidecar entity list as buildEntities leaves it (sorted by id).
func baseEntities() []TimelineEntity {
	return []TimelineEntity{
		{ID: "1000000000000000", Kind: "player", Owner: "P1", Class: "aabbccdd", Status: "observed"},
		{ID: "6000000000000000", Kind: "pawn", Owner: "P2", Status: "observed"},
		{ID: "9000000000000000", Kind: "player", Owner: "P2", Class: "aabbccdd", Status: "observed"},
	}
}

func TestCharacterTracker(t *testing.T) {
	t.Run("characters are added in id order and existing entities keep theirs", func(t *testing.T) {
		tl := &Timeline{Entities: baseEntities()}
		p := controllerPass(tl, ctlEntry(101, trA, 102, trB), ctlEntry(101, trC, 999, wire.Handle{0xee}))
		(&characterTracker{}).finish(p)
		want := []TimelineEntity{
			{ID: "1000000000000000", Kind: "player", Owner: "P1", Class: "aabbccdd", Status: "observed"},
			{ID: trA.String(), Kind: "character", Owner: "P1", Status: "observed"},
			{ID: trB.String(), Kind: "character", Owner: "P2", Status: "observed"},
			{ID: "6000000000000000", Kind: "pawn", Owner: "P2", Status: "observed"},
			{ID: trC.String(), Kind: "character", Owner: "P1", Status: "observed"},
			{ID: "9000000000000000", Kind: "player", Owner: "P2", Class: "aabbccdd", Status: "observed"},
		}
		if !reflect.DeepEqual(tl.Entities, want) {
			t.Errorf("entities\n%+v\nwant\n%+v", tl.Entities, want)
		}
		if wantC := (map[wire.Handle]int{trA: 0, trB: 1, trC: 0}); !reflect.DeepEqual(p.characters, wantC) {
			t.Errorf("characters %v, want %v", p.characters, wantC)
		}
		if len(p.r.Warnings) != 0 {
			t.Errorf("warnings %+v", p.r.Warnings)
		}
	})
	t.Run("a handle given to two players is left out with one warning", func(t *testing.T) {
		tl := &Timeline{Entities: baseEntities()}
		p := controllerPass(tl, ctlEntry(101, trA, 102, trA), ctlEntry(103, trA, 104, trB))
		(&characterTracker{}).finish(p)
		var kinds []string
		for _, e := range tl.Entities {
			if e.Kind == "character" {
				kinds = append(kinds, e.ID+" "+e.Owner)
			}
		}
		if want := []string{trB.String() + " P4"}; !reflect.DeepEqual(kinds, want) {
			t.Errorf("characters %v, want %v", kinds, want)
		}
		if _, ok := p.characters[trA]; ok || len(p.characters) != 1 {
			t.Errorf("p.characters %v", p.characters)
		}
		if len(p.r.Warnings) != 1 || !strings.Contains(p.r.Warnings[0].Error, "two players") {
			t.Errorf("warnings %+v, want one about two players", p.r.Warnings)
		}
	})
	t.Run("a handle that is already an entity is not added again", func(t *testing.T) {
		tl := &Timeline{Entities: baseEntities()}
		taken := wire.Handle{0x60}
		p := controllerPass(tl, ctlEntry(101, taken, 102, trB))
		(&characterTracker{}).finish(p)
		n := 0
		for _, e := range tl.Entities {
			if e.ID == taken.String() {
				n++
			}
		}
		if n != 1 || len(tl.Entities) != 4 {
			t.Errorf("%d entities with id %s, %d entities; want 1 and 4", n, taken, len(tl.Entities))
		}
		if len(p.r.Warnings) != 1 || !strings.Contains(p.r.Warnings[0].Error, "already") {
			t.Errorf("warnings %+v, want one about a handle already listed", p.r.Warnings)
		}
	})
	t.Run("without a sidecar only p.characters is set", func(t *testing.T) {
		p := controllerPass(nil, ctlEntry(101, trA))
		(&characterTracker{}).finish(p)
		if want := (map[wire.Handle]int{trA: 0}); !reflect.DeepEqual(p.characters, want) {
			t.Errorf("characters %v, want %v", p.characters, want)
		}
	})
	t.Run("an undetectable layout adds nothing and warns nothing", func(t *testing.T) {
		tl := &Timeline{Entities: baseEntities()}
		p := controllerPass(tl, ctlEntry(101, trA), append(ctlEntry(102, trB), 0))
		(&characterTracker{}).finish(p)
		if !reflect.DeepEqual(tl.Entities, baseEntities()) || len(p.characters) != 0 || len(p.r.Warnings) != 0 {
			t.Errorf("entities %+v characters %v warnings %+v", tl.Entities, p.characters, p.r.Warnings)
		}
	})
	t.Run("a player with no character gets no entity", func(t *testing.T) {
		tl := &Timeline{Entities: baseEntities()}
		p := controllerPass(tl, ctlEntry(101, trA))
		(&characterTracker{}).finish(p)
		for _, e := range tl.Entities {
			if e.Kind == "character" && e.Owner != "P1" {
				t.Errorf("unexpected character %+v", e)
			}
		}
	})
}

// withoutCharacters drops the character entities from a copy of tl's entities.
func withoutCharacters(es []TimelineEntity) []TimelineEntity {
	out := []TimelineEntity{}
	for _, e := range es {
		if e.Kind != "character" {
			out = append(out, e)
		}
	}
	return out
}

// TestCharacterTracker_Additive reads each Y11 fixture with and without the tracker registered: the
// round JSON and the sidecar are the same except for the character entities, and p.characters is
// set only with the tracker.
func TestCharacterTracker_Additive(t *testing.T) {
	paths, _ := filepath.Glob(wirePassFixture("Y11S[23]", "*.rec"))
	if len(paths) != 5 {
		t.Fatalf("%d Y11S2/Y11S3 fixtures, want 5", len(paths))
	}
	for _, path := range paths {
		var with, without map[wire.Handle]int
		setWirePassHook(t, func(p *wirePass) { with = p.characters })
		r1 := readFixtureRound(t, path, true)
		saved := wireTrackers
		var kept []wireTrackerReg
		for _, reg := range saved {
			if reg.order != 40 {
				kept = append(kept, reg)
			}
		}
		wireTrackers = kept
		setWirePassHook(t, func(p *wirePass) { without = p.characters })
		r2 := readFixtureRound(t, path, true)
		wireTrackers = saved

		tl1, err1 := r1.Timeline()
		tl2, err2 := r2.Timeline()
		if err1 != nil || err2 != nil {
			t.Fatalf("%s: timeline errors %v %v", path, err1, err2)
		}
		chars := len(tl1.Entities) - len(withoutCharacters(tl1.Entities))
		if chars != len(with) || chars == 0 || len(without) != 0 {
			t.Errorf("%s: %d character entities, %d with the tracker, %d without", path, chars, len(with), len(without))
		}
		if !reflect.DeepEqual(withoutCharacters(tl1.Entities), tl2.Entities) {
			t.Errorf("%s: player and pawn entities differ", path)
		}
		c1, c2 := *tl1, *tl2
		c1.Entities, c2.Entities = nil, nil
		j1, _ := json.Marshal(c1)
		j2, _ := json.Marshal(c2)
		if string(j1) != string(j2) {
			t.Errorf("%s: the sidecar differs outside entities", path)
		}
		o1, _ := json.Marshal(r1.Output())
		o2, _ := json.Marshal(r2.Output())
		if string(o1) != string(o2) {
			t.Errorf("%s: the round JSON differs", path)
		}
	}
}
