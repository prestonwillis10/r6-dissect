package dissect

import (
	"encoding/binary"
	"encoding/json"
	"hash/crc32"
	"path/filepath"
	"reflect"
	"testing"

	wire "github.com/redraskal/r6-dissect/dissect/wire"
)

// centiSeconds is a frame table of 0.01 s per tick that covers every tick.
func centiSeconds(tick uint32) (float64, bool) { return float64(tick) / 100, true }

// pawnState is a sample state; dead sets locomotion 6 and the death word 256.
func pawnState(dead bool, zone, side, class uint32) wire.AnimState {
	s := wire.AnimState{Schema: wire.AnimY11S3, HitZone: zone, HitSide: side, DamageClass: class}
	if dead {
		s.Locomotion, s.DeathWord = 6, 256
	}
	return s
}

func TestKillHit(t *testing.T) {
	const anchor = 10.0 // tick 1000
	// live samples 0.1 s apart from t − 1.5 s, without hit words
	base := func() []pawnSample {
		var s []pawnSample
		for tick := uint32(850); tick <= 1000; tick += 10 {
			s = append(s, pawnSample{tick, pawnState(false, 0, 0, 0)})
		}
		return s
	}
	with := func(extra ...pawnSample) []pawnSample {
		s := append(base(), extra...)
		sortSamples(s)
		return s
	}
	liveZone8 := pawnSample{950, pawnState(false, 8, 2, 1)} // t − 0.5
	deadZone17 := pawnSample{1002, pawnState(true, 17, 1, 3)}
	for _, tc := range []struct {
		name              string
		s                 []pawnSample
		zone, side, class uint32
		ok                bool
	}{
		{"dead at t + 0.02 wins over live at t − 0.5", with(liveZone8, deadZone17), 17, 1, 3, true},
		// The death onset has no hit words: later dead samples are hits on the body, not the killing hit.
		{"onset without hit words: the last live hit, not a later dead one",
			with(liveZone8, pawnSample{1002, pawnState(true, 0, 0, 0)}, pawnSample{1022, pawnState(true, 1, 1, 3)}), 8, 2, 1, true},
		{"onset without hit words and no live hit: none",
			with(pawnSample{1002, pawnState(true, 0, 0, 0)}, pawnSample{1022, pawnState(true, 1, 1, 3)}), 0, 0, 0, false},
		{"live at t − 0.5 without a dead one", with(liveZone8), 8, 2, 1, true},
		{"the first dead hit", with(deadZone17, pawnSample{1012, pawnState(true, 4, 3, 5)}), 17, 1, 3, true},
		{"the last live hit", with(liveZone8, pawnSample{1005, pawnState(false, 6, 4, 2)}), 6, 4, 2, true},
		{"live at t + 0.15", with(pawnSample{1015, pawnState(false, 6, 4, 2)}), 6, 4, 2, true},
		{"dead at t + 3", with(pawnSample{1300, pawnState(true, 9, 1, 0)}), 9, 1, 0, true},
		{"dead at t − 1", with(pawnSample{900, pawnState(true, 9, 1, 0)}), 9, 1, 0, true},
		{"side alone is a hit", with(pawnSample{1002, pawnState(true, 0, 6, 9)}), 0, 6, 9, true},
		{"live at t + 0.2", with(pawnSample{1020, pawnState(false, 8, 2, 1)}), 0, 0, 0, false},
		{"dead at t + 3.1", with(pawnSample{1310, pawnState(true, 17, 1, 3)}), 0, 0, 0, false},
		{"live at t − 1.1", with(pawnSample{890, pawnState(false, 8, 2, 1)}), 0, 0, 0, false},
		{"zero hit words", with(pawnSample{1002, pawnState(true, 0, 0, 7)}), 0, 0, 0, false},
		{"no samples", nil, 0, 0, 0, false},
	} {
		zone, side, class, ok := killHit(tc.s, centiSeconds, anchor)
		if zone != tc.zone || side != tc.side || class != tc.class || ok != tc.ok {
			t.Errorf("%s: zone %d side %d class %d ok %v, want %d %d %d %v", tc.name, zone, side, class, ok, tc.zone, tc.side, tc.class, tc.ok)
		}
	}
	// Dead since t − 1.2: the first dead sample in the window is the body, not the onset.
	var early []pawnSample
	for tick := uint32(850); tick <= 1100; tick += 10 {
		early = append(early, pawnSample{tick, pawnState(tick >= 880, 0, 0, 0)})
	}
	early[5].s.HitZone, early[5].s.HitSide = 9, 1 // tick 900, t − 1
	if zone, _, _, ok := killHit(early, centiSeconds, anchor); ok {
		t.Errorf("dead since before the window: zone %d, want none", zone)
	}
	// A live sample after an onset without hit words is not read.
	after := with(liveZone8, pawnSample{1002, pawnState(true, 0, 0, 0)}, pawnSample{1008, pawnState(false, 6, 4, 2)})
	if zone, _, _, ok := killHit(after, centiSeconds, anchor); !ok || zone != 8 {
		t.Errorf("live sample after the onset: zone %d ok %v, want the live zone 8 before it", zone, ok)
	}
	// A sample the frame table does not cover is not read.
	noTable := func(tick uint32) (float64, bool) { return float64(tick) / 100, tick != 1002 }
	if zone, _, _, ok := killHit(with(liveZone8, deadZone17), noTable, anchor); !ok || zone != 8 {
		t.Errorf("dead sample outside the table: zone %d ok %v, want the live zone 8", zone, ok)
	}
}

func sortSamples(s []pawnSample) {
	for i := 1; i < len(s); i++ {
		for j := i; j > 0 && s[j].tick < s[j-1].tick; j-- {
			s[j], s[j-1] = s[j-1], s[j]
		}
	}
}

// deadFrom is samples 0.1 s apart from tick 500 to 1500, dead from tick onset on.
func deadFrom(onset uint32) []pawnSample {
	var s []pawnSample
	for tick := uint32(500); tick <= 1500; tick += 10 {
		s = append(s, pawnSample{tick, pawnState(tick >= onset, 0, 0, 0)})
	}
	return s
}

func TestDeathNear(t *testing.T) {
	const anchor = 10.0
	for _, tc := range []struct {
		name string
		s    []pawnSample
		want bool
	}{
		{"onset at t + 1.9", deadFrom(1190), true},
		{"onset at t + 2", deadFrom(1200), true},
		{"onset at t + 2.1", deadFrom(1210), false},
		{"onset at t − 1.5", deadFrom(850), true},
		{"onset at t − 2.1", deadFrom(790), false},
		{"dead since t − 3", deadFrom(700), false},
		{"dead since the first sample", deadFrom(0), false},
		{"never dead", deadFrom(5000), false},
		{"no samples", nil, false},
	} {
		if got := deathNear(tc.s, centiSeconds, anchor, 2); got != tc.want {
			t.Errorf("%s: %v, want %v", tc.name, got, tc.want)
		}
	}
	// Downed (locomotion 7) is not dead; the death word alone is not dead.
	s := deadFrom(5000)
	s[60].s.Locomotion = 7
	s[61].s.DeathWord = 256
	if deathNear(s, centiSeconds, anchor, 2) {
		t.Error("a downed sample or a death word alone counted as a death")
	}
	// An onset the frame table does not cover does not count.
	if deathNear(deadFrom(1100), func(tick uint32) (float64, bool) { return float64(tick) / 100, tick != 1100 }, anchor, 2) {
		t.Error("an onset outside the table counted")
	}
}

// animPayload is an Entity update payload [C0 1F] and a Y11S3 (or schema-N) character state block
// with the given locomotion, death word and hit words.
func animPayload(vars int, loco, death, zone, side, class uint32) []byte {
	const length = 722
	p := make([]byte, 2+2+length)
	p[0], p[1] = 0xC0, 0x1F
	binary.LittleEndian.PutUint16(p[2:], length)
	blk := p[4:]
	binary.LittleEndian.PutUint32(blk, crc32.ChecksumIEEE(make([]byte, 16*vars)))
	binary.LittleEndian.PutUint32(blk[4:], length-28)
	binary.LittleEndian.PutUint32(blk[16:], death)
	binary.LittleEndian.PutUint32(blk[44:], class)
	binary.LittleEndian.PutUint32(blk[56:], side)
	binary.LittleEndian.PutUint32(blk[60:], zone)
	binary.LittleEndian.PutUint32(blk[64:], loco)
	binary.LittleEndian.PutUint32(blk[length-20:], 16)
	return p
}

var entityTag = [4]byte{0x60, 0x73, 0x85, 0xfe}

// pawnPass is a pass over three-second-long synthetic rounds of 0.01 s per tick.
func pawnPass(players []Player, characters map[wire.Handle]int, events []TimelineEvent, table bool) *wirePass {
	r := &Reader{Header: Header{Players: players}}
	if table {
		r.frameSeconds = make([]float64, 3000)
		for i := range r.frameSeconds {
			r.frameSeconds[i] = float64(i) / 100
		}
	}
	return &wirePass{r: r, characters: characters, tl: &Timeline{Events: events}}
}

func setTimelineEvents(t *testing.T, events []wire.ChanEvent, entries, parsed int) {
	t.Helper()
	saved := timelineEvents
	timelineEvents = func(wire.Layout) ([]wire.ChanEvent, int, int) { return events, entries, parsed }
	t.Cleanup(func() { timelineEvents = saved })
}

func TestPawnStateTracker(t *testing.T) {
	players := []Player{{ID: 11, Username: "P1"}, {ID: 22, Username: "P2"}, {ID: 33, Username: "P3"}, {ID: 44, Username: "P4"}, {ID: 55, Username: "P5"}}
	h := func(b byte) wire.Handle { return wire.Handle{b, 0xc0} }
	characters := map[wire.Handle]int{h(1): 1, h(2): 1, h(3): 2, h(4): 3, h(5): 4}
	kill := func(seq int, tick uint32, target string, data map[string]any) TimelineEvent {
		return TimelineEvent{Seq: seq, Tick: tick, Type: Kill, Actor: "P1", Target: target, Data: data, Status: "observed"}
	}
	events := func() []TimelineEvent {
		return []TimelineEvent{
			kill(0, 1000, "P1", map[string]any{"headshot": true}),  // no handle
			kill(1, 1000, "P2", map[string]any{"headshot": false}), // two handles
			{Seq: 2, Tick: 1000, Type: Death, Actor: "P3"},
			kill(3, 1000, "P3", map[string]any{"headshot": true}), // unknown schema
			kill(4, 1100, "P4", nil),                              // nil data
			kill(5, 1100, "P5", map[string]any{"headshot": true}), // channel kill too early
		}
	}
	feed := func(tr *pawnStateTracker) {
		for tick := uint32(800); tick < 1300; tick += 10 {
			dead := tick > 1000
			loco, death := uint32(0), uint32(0)
			if dead {
				loco, death = 6, 256
			}
			// P2: handle 1 is alive until the kill, handle 2 carries the dead samples from tick 1010.
			if !dead {
				tr.entity(tick, wire.Record{Entity: h(1), Tag: entityTag, Payload: animPayload(184, 0, 0, 0, 0, 0)})
			} else {
				tr.entity(tick, wire.Record{Entity: h(2), Tag: entityTag, Payload: animPayload(184, 6, 256, 1, 1, 3)})
			}
			tr.entity(tick, wire.Record{Entity: h(3), Tag: entityTag, Payload: animPayload(179, loco, death, 1, 1, 3)})
			tr.entity(tick+100, wire.Record{Entity: h(4), Tag: entityTag, Payload: animPayload(184, loco, death, 8, 2, 5)})
			tr.entity(tick+100, wire.Record{Entity: h(5), Tag: entityTag, Payload: animPayload(184, loco, death, 8, 2, 5)})
			// another tag, and a handle that is no character, are not read
			tr.entity(tick, wire.Record{Entity: h(1), Tag: [4]byte{0x61, 0x73, 0x85, 0xfe}, Payload: animPayload(184, 6, 256, 9, 9, 9)})
			tr.entity(tick, wire.Record{Entity: h(9), Tag: entityTag, Payload: animPayload(184, 6, 256, 9, 9, 9)})
		}
	}
	chanKills := []wire.ChanEvent{
		{Kind: wire.ChanKill, Tick: 995, Actor: 11, Target: 22},
		{Kind: wire.ChanKill, Tick: 995, Actor: 22, Target: 11},
		{Kind: wire.ChanKill, Tick: 995, Actor: 11, Target: 33},
		{Kind: wire.ChanTeamKill, Tick: 1090, Actor: 55, Target: 44},
		{Kind: wire.ChanKill, Tick: 940, Actor: 11, Target: 55}, // 1.6 s before the event
		{Kind: wire.ChanDown, Tick: 1099, Actor: 11, Target: 55},
		{Kind: wire.ChanKill, Tick: 1101, Actor: 11, Target: 55}, // after the event
	}
	run := func(table bool) *wirePass {
		p := pawnPass(players, characters, events(), table)
		tr := newPawnStateTracker(p).(*pawnStateTracker)
		feed(tr)
		tr.finish(p)
		return p
	}

	setTimelineEvents(t, chanKills, 3, 3)
	p := run(true)
	if len(p.r.Warnings) != 0 {
		t.Errorf("warnings %+v", p.r.Warnings)
	}
	want := events()
	want[1].Data = map[string]any{"headshot": false, "hitZone": 1, "hitSide": 1, "damageClass": 3}
	want[4].Data = map[string]any{"hitZone": 8, "hitSide": 2, "damageClass": 5}
	if !reflect.DeepEqual(p.tl.Events, want) {
		t.Errorf("events\n%+v\nwant\n%+v", p.tl.Events, want)
	}
	if j, _ := json.Marshal(p.tl.Events[1].Data); string(j) != `{"damageClass":3,"headshot":false,"hitSide":1,"hitZone":1}` {
		t.Errorf("JSON %s", j)
	}
	if p.tl.PawnState != nil {
		t.Error("pawnState is set")
	}

	// No frame table: no keys, no warning.
	p = run(false)
	if !reflect.DeepEqual(p.tl.Events, events()) || len(p.r.Warnings) != 0 {
		t.Errorf("without a frame table: events %+v, warnings %+v", p.tl.Events, p.r.Warnings)
	}

	// A Timeline channel that does not parse: the event tick anchors the kill, so P5 is keyed too.
	setTimelineEvents(t, chanKills, 3, 2)
	p = run(true)
	want[5].Data = map[string]any{"headshot": true, "hitZone": 8, "hitSide": 2, "damageClass": 5}
	if !reflect.DeepEqual(p.tl.Events, want) {
		t.Errorf("channel not parsed: events\n%+v\nwant\n%+v", p.tl.Events, want)
	}

	// A channel without the victim's kill: no anchor, no keys.
	setTimelineEvents(t, nil, 1, 1)
	if p = run(true); !reflect.DeepEqual(p.tl.Events, events()) {
		t.Errorf("no channel kill: events %+v", p.tl.Events)
	}

	// No sidecar: nothing happens.
	pn := pawnPass(players, characters, nil, true)
	pn.tl = nil
	tr := newPawnStateTracker(pn).(*pawnStateTracker)
	feed(tr)
	tr.finish(pn)
}

// TestPawnStateTracker_Additive: on every Y11 fixture the tracker changes the sidecar only by the three
// hit keys of Kill events, and the round JSON not at all.
func TestPawnStateTracker_Additive(t *testing.T) {
	paths, _ := filepath.Glob(wirePassFixture("Y11S[23]", "*.rec"))
	if len(paths) != 5 {
		t.Fatalf("%d Y11S2/Y11S3 fixtures, want 5", len(paths))
	}
	saved := wireTrackers
	t.Cleanup(func() { wireTrackers = saved })
	for _, path := range paths {
		r1 := readFixtureRound(t, path, true)
		var kept []wireTrackerReg
		for _, reg := range saved {
			if reg.order != 72 {
				kept = append(kept, reg)
			}
		}
		wireTrackers = kept
		r2 := readFixtureRound(t, path, true)
		wireTrackers = saved
		tl1, err1 := r1.Timeline()
		tl2, err2 := r2.Timeline()
		if err1 != nil || err2 != nil {
			t.Fatalf("%s: timeline errors %v %v", path, err1, err2)
		}
		keyed := 0
		c1 := *tl1
		c1.Events = make([]TimelineEvent, len(tl1.Events))
		for i, e := range tl1.Events {
			_, z := e.Data["hitZone"]
			_, s := e.Data["hitSide"]
			_, c := e.Data["damageClass"]
			if (z || s || c) && (!z || !s || !c || e.Type != Kill) {
				t.Errorf("%s: event %d (%s) has keys zone %v side %v class %v", path, i, e.Type, z, s, c)
			}
			if z {
				keyed++
				d := map[string]any{}
				for k, v := range e.Data {
					if k != "hitZone" && k != "hitSide" && k != "damageClass" {
						d[k] = v
					}
				}
				e.Data = d
			}
			c1.Events[i] = e
		}
		if keyed == 0 {
			t.Errorf("%s: no Kill event keyed", path)
		}
		j1, _ := json.Marshal(c1)
		j2, _ := json.Marshal(tl2)
		if string(j1) != string(j2) {
			t.Errorf("%s: the sidecar differs outside the hit keys", path)
		}
		o1, _ := json.Marshal(r1.Output())
		o2, _ := json.Marshal(r2.Output())
		if string(o1) != string(o2) {
			t.Errorf("%s: the round JSON differs", path)
		}
	}
}
