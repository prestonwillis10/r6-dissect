package dissect

import (
	"encoding/binary"
	"encoding/json"
	"hash/crc32"
	"maps"
	"path/filepath"
	"reflect"
	"slices"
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
		out = binary.LittleEndian.AppendUint16(out, 0x0480)
		out = append(out, 0) // 0x0080 is specific to the older layout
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
	r.Header.CodeVersion = Y11S2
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

func TestCharacters_UnrecognisedControllerLayout(t *testing.T) {
	bad := []byte{1} // one element declared, none supplied
	for _, c := range []struct {
		name    string
		build   int
		entries [][]byte
		warn    bool
	}{
		{"first supported build", Y11S2, [][]byte{bad, bad}, true},
		{"later build", 10050079, [][]byte{bad}, true},
		{"older build", Y11S1, [][]byte{bad}, false},
		{"empty entries", Y11S2, [][]byte{nil, {}}, false},
		{"recognised layout", Y11S2, [][]byte{ctlEntry(101, trA)}, false},
		{"recognised layout with a collision", Y11S2, [][]byte{ctlEntry(101, trA, 102, trA)}, false},
	} {
		t.Run(c.name, func(t *testing.T) {
			p := controllerPass(nil, c.entries...)
			p.r.Header.CodeVersion = c.build
			p.r.wl = &wireLayoutCache{layout: p.layout, ok: true}
			p.r.runWirePass()
			var want []ReadWarning
			if c.warn {
				want = []ReadWarning{{
					Listener: "wirePass", Count: 1,
					Error: "characters: unrecognised Controller layout, no player is tied to a character",
				}}
			}
			if !reflect.DeepEqual(p.r.Warnings, want) {
				t.Errorf("warnings = %+v, want %+v", p.r.Warnings, want)
			}
		})
	}
}

func TestCharacterTracker(t *testing.T) {
	t.Run("characters are added in id order, existing entities keep theirs, players without one get none", func(t *testing.T) {
		tl := &Timeline{Entities: baseEntities()}
		p := controllerPass(tl, ctlEntry(101, trA, 102, trB), ctlEntry(101, trC, 999, wire.Handle{0xee}))
		newCharacterTracker(p).finish(p)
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
		newCharacterTracker(p).finish(p)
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
		newCharacterTracker(p).finish(p)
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
		newCharacterTracker(p).finish(p)
		if want := (map[wire.Handle]int{trA: 0}); !reflect.DeepEqual(p.characters, want) {
			t.Errorf("characters %v, want %v", p.characters, want)
		}
	})
	t.Run("an undetectable layout adds no characters", func(t *testing.T) {
		tl := &Timeline{Entities: baseEntities()}
		p := controllerPass(tl, ctlEntry(101, trA), append(ctlEntry(102, trB), 0))
		newCharacterTracker(p).finish(p)
		if !reflect.DeepEqual(tl.Entities, baseEntities()) || len(p.characters) != 0 {
			t.Errorf("entities %+v characters %v", tl.Entities, p.characters)
		}
		const warning = "characters: unrecognised Controller layout, no player is tied to a character"
		if warnings := p.r.Warnings; len(warnings) != 1 || warnings[0].Error != warning {
			t.Errorf("warnings = %+v, want exactly one with text %q", warnings, warning)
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

// TestCharacters_AtConstruction: a tracker constructed after the character tracker (order 41) sees
// p.characters already filled.
func TestCharacters_AtConstruction(t *testing.T) {
	saved := wireTrackers
	t.Cleanup(func() { wireTrackers = saved })
	wireTrackers = slices.Clone(saved) // registerWireTracker sorts in place
	seen := -1
	registerWireTracker(41, true, func(p *wirePass) wireTracker {
		seen = len(p.characters)
		return inertTracker{}
	})
	readFixtureRound(t, wirePassFixture("Y11S3", "custom_lair_plant_stop.rec"), true)
	if seen != 10 {
		t.Fatalf("a tracker at order 41 saw %d characters at construction, want 10", seen)
	}
}

// TestCharacters_LinkPanic: a panic inside the Controller link loses only the link. Read succeeds,
// the sidecar has no character entity and no positions and otherwise equals a normal read, the round JSON equals a
// normal read apart from one warning, and no player is tied to a character.
func TestCharacters_LinkPanic(t *testing.T) {
	path := wirePassFixture("Y11S3", "custom_lair_plant_stop.rec")
	normal := readFixtureRound(t, path, true)

	saved := linkControllers
	t.Cleanup(func() { linkControllers = saved })
	linkControllers = func([]byte, wire.Layout, wire.Prelude, []uint64) wire.ControllerLink { panic("test link") }
	var chars map[wire.Handle]int
	setWirePassHook(t, func(p *wirePass) { chars = p.characters })
	broken := readFixtureRound(t, path, true)

	const msg = "characters: link failed, no player is tied to a character"
	if n := len(broken.Warnings); n != len(normal.Warnings)+1 || broken.Warnings[n-1].Error != msg {
		t.Fatalf("warnings %+v, want the normal read's plus %q", broken.Warnings, msg)
	}
	if len(chars) != 0 {
		t.Errorf("p.characters has %d entries", len(chars))
	}
	tl1, err1 := normal.Timeline()
	tl2, err2 := broken.Timeline()
	if err1 != nil || err2 != nil {
		t.Fatalf("timeline errors %v %v", err1, err2)
	}
	if len(withoutCharacters(tl2.Entities)) != len(tl2.Entities) {
		t.Error("the sidecar has a character entity")
	}
	// positions (section 04) are of character entities, so they go with the link
	if tl1.Positions == nil || tl2.Positions != nil {
		t.Errorf("positions %v with the link, %v without, want present and absent", tl1.Positions != nil, tl2.Positions != nil)
	}
	c1, c2 := *tl1, *tl2
	stripCharacterAttribution(t, &c1, &c2)
	stripLookupRooms(t, &c1, &c2)
	c1.Entities = withoutCharacters(c1.Entities)
	c1.Positions = nil
	// Hits name their victim through the character link (section 06): without it there are none.
	if tl2.Effects == nil || len(tl2.Effects.Hits) != 0 || tl1.Effects == nil || len(tl1.Effects.Hits) == 0 {
		hits := func(e *TimelineEffects) int {
			if e == nil {
				return -1
			}
			return len(e.Hits)
		}
		t.Fatalf("%d hits with the link, %d without (-1: no effects); want some, then none", hits(tl1.Effects), hits(tl2.Effects))
	}
	c1.Effects, c2.Effects = effectsWithoutHits(tl1.Effects), effectsWithoutHits(tl2.Effects)
	j1, _ := json.Marshal(c1)
	j2, _ := json.Marshal(c2)
	if string(j1) != string(j2) {
		t.Error("the sidecar differs outside the character entities")
	}
	o1, o2 := normal.Output(), broken.Output()
	if o2.Bans == nil || !reflect.DeepEqual(o1.Bans, o2.Bans) {
		t.Error("bans differ")
	}
	o1.Warnings, o2.Warnings = nil, nil
	b1, _ := json.Marshal(o1)
	b2, _ := json.Marshal(o2)
	if string(b1) != string(b2) {
		t.Error("the round JSON differs outside the warnings")
	}
}

// TestCharacterTracker_Additive reads each Y11 fixture with and without the tracker registered: the
// round JSON and the sidecar are the same except for the character entities and their positions, and p.characters is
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
		// positions (section 04) are of character entities, so they go with the tracker
		if tl1.Positions == nil || tl2.Positions != nil {
			t.Errorf("%s: positions %v with the tracker, %v without, want present and absent", path, tl1.Positions != nil, tl2.Positions != nil)
		}
		c1, c2 := *tl1, *tl2
		stripCharacterAttribution(t, &c1, &c2)
		stripLookupRooms(t, &c1, &c2)
		c1.Entities, c2.Entities = nil, nil
		c1.Positions = nil
		// Hits name their victim through the character link (section 06): without it there are none.
		if tl2.Effects != nil && len(tl2.Effects.Hits) != 0 {
			t.Errorf("%s: %d hits without the character link", path, len(tl2.Effects.Hits))
		}
		c1.Effects, c2.Effects = effectsWithoutHits(tl1.Effects), effectsWithoutHits(tl2.Effects)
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

// stripLookupRooms checks that losing the character link also loses the position-based room and floor names.
func stripLookupRooms(t *testing.T, withLink, withoutLink *Timeline) {
	t.Helper()
	if rooms := withoutLink.Rooms; rooms != nil {
		if len(rooms.Floors) != 0 {
			t.Error("looked-up floors without the character link")
		}
		for i, change := range rooms.Changes {
			if change.Status == "lookup" {
				t.Errorf("room change %d was looked up without the character link", i)
			}
		}
	}
	if rooms := withLink.Rooms; rooms != nil {
		observed := slices.DeleteFunc(slices.Clone(rooms.Changes), func(change TimelineRoomChange) bool {
			return change.Status == "lookup"
		})
		withLink.Rooms = nil
		if len(observed) != 0 {
			withLink.Rooms = &TimelineRooms{Changes: observed}
		}
	}
}

// stripCharacterAttribution checks the fields that depend on character links, then
// excludes their expected differences from the caller's comparison of the sidecars.
func stripCharacterAttribution(t *testing.T, withLink, withoutLink *Timeline) {
	t.Helper()
	if pings := withoutLink.Pings; pings != nil {
		for i, ping := range pings.Events {
			if ping.Kind == "spot" {
				t.Errorf("without the character link: ping %d is a spot", i)
			}
		}
	}
	if impacts := withoutLink.Impacts; impacts != nil {
		for i, impact := range impacts.Events {
			if impact.Victim != "" {
				t.Errorf("without the character link: impact %d has a victim", i)
			}
		}
	}
	// The hit keys of Kill events (section 10) are read from the victim's character.
	hitKeys := [...]string{"hitZone", "hitSide", "damageClass"}
	for i, e := range withoutLink.Events {
		for _, key := range hitKeys {
			if _, ok := e.Data[key]; ok {
				t.Errorf("without the character link: event %d has %s", i, key)
			}
		}
	}
	events := slices.Clone(withLink.Events)
	for i, e := range events {
		if _, ok := e.Data["hitZone"]; !ok {
			continue
		}
		d := maps.Clone(e.Data)
		for _, key := range hitKeys {
			delete(d, key)
		}
		events[i].Data = d
	}
	withLink.Events = events
	if pings := withLink.Pings; pings != nil {
		withLink.Pings = &TimelinePings{Events: slices.DeleteFunc(slices.Clone(pings.Events), func(ping TimelinePing) bool {
			return ping.Kind == "spot"
		})}
	}
	if impacts := withLink.Impacts; impacts != nil {
		events := slices.Clone(impacts.Events)
		for i := range events {
			events[i].Victim = ""
		}
		withLink.Impacts = &TimelineImpacts{Events: events}
	}
}
