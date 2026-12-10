package dissect

import (
	"encoding/binary"
	"hash/crc32"
	"testing"

	wire "github.com/redraskal/r6-dissect/dissect/wire"
)

// worldLayout is a layout with one World channel whose entries are payloads at ticks.
func worldLayout(entries map[uint32][]byte, ticks ...uint32) wire.Layout {
	var id [8]byte
	binary.LittleEndian.PutUint32(id[:], crc32.ChecksumIEEE([]byte("WorldChannel")))
	c := wire.Channel{HasHeader: true, ID: id}
	for _, tick := range ticks {
		c.Envelopes = append(c.Envelopes, wire.Envelope{Tick: tick, Payload: entries[tick]})
	}
	return wire.Layout{Channels: []wire.Channel{c}}
}

func worldEntry(mask byte, durationMs uint32, phase uint16) []byte {
	b := []byte{mask}
	if mask&1 != 0 {
		b = binary.LittleEndian.AppendUint32(b, durationMs)
	}
	if mask&2 != 0 {
		b = append(b, 0)
	}
	if mask&4 != 0 {
		b = binary.LittleEndian.AppendUint16(b, phase)
	}
	return b
}

func timebaseTimeline() *Timeline {
	return &Timeline{
		Clock: TimelineClock{TickFirst: 10, TickLast: 14, Phases: []TimelinePhase{{Tick: 10}, {Tick: 12}}},
		Events: []TimelineEvent{
			{Tick: 10}, {Tick: 13}, {Tick: 15}, // 15 is one tick past the table
		},
		Reinforcements: &TimelineReinforcements{Events: []TimelineReinforcement{{Tick: 11}, {Tick: 20}}},
	}
}

func runTimebase(r *Reader, l wire.Layout, tl *Timeline) {
	p := &wirePass{r: r, layout: l, tl: tl}
	newTimebaseTracker(p).finish(p)
}

func secondsOf(v *float64) any {
	if v == nil {
		return nil
	}
	return *v
}

func TestTimebaseTracker(t *testing.T) {
	// frames 10..14; ticks per second (5 − 1) / (2.04 − 0.04) = 2
	table := []float64{0.04, 0.54, 1.04, 1.54, 2.04}
	entries := map[uint32][]byte{
		11: worldEntry(1, 45000, 0),
		12: worldEntry(5, 3000, 0x0000), // an unknown phase value is not the end
		13: worldEntry(5, 3000, 0x0020),
		14: worldEntry(4, 0, wire.WorldPhaseEnd), // the end phase arrives apart from its 3,000 ms entry
		16: worldEntry(4, 0, wire.WorldPhaseEnd), // a later end entry does not move the end
	}
	world := worldLayout(entries, 11, 12, 13, 14, 16)

	tl := timebaseTimeline()
	runTimebase(&Reader{frameFirst: 10, frameSeconds: table}, world, tl)
	want := []any{0.0, 1.5, nil}
	for i, e := range tl.Events {
		if got := secondsOf(e.TimeSeconds); got != want[i] {
			t.Errorf("event %d (tick %d): %v, want %v", i, e.Tick, got, want[i])
		}
	}
	if a, b := secondsOf(tl.Clock.Phases[0].TimeSeconds), secondsOf(tl.Clock.Phases[1].TimeSeconds); a != 0.0 || b != 1.0 {
		t.Errorf("phases: %v %v", a, b)
	}
	if a, b := secondsOf(tl.Reinforcements.Events[0].TimeSeconds), secondsOf(tl.Reinforcements.Events[1].TimeSeconds); a != 0.5 || b != nil {
		t.Errorf("reinforcements: %v %v", a, b)
	}
	if tl.Clock.TicksPerSecond != 2 {
		t.Errorf("ticksPerSecond %v", tl.Clock.TicksPerSecond)
	}
	if e := tl.Clock.End; e == nil || e.Tick != 14 || secondsOf(e.TimeSeconds) != 2.0 {
		t.Errorf("end %+v", e)
	}
	if tl.Events[0].TimeSeconds == tl.Clock.Phases[0].TimeSeconds {
		t.Error("an event and a phase share one pointer")
	}

	// No table: no seconds, no tick rate, still the end tick.
	tl = timebaseTimeline()
	runTimebase(&Reader{}, world, tl)
	for i, e := range tl.Events {
		if e.TimeSeconds != nil {
			t.Errorf("no table: event %d has %v", i, *e.TimeSeconds)
		}
	}
	if tl.Clock.Phases[0].TimeSeconds != nil || tl.Reinforcements.Events[0].TimeSeconds != nil || tl.Clock.TicksPerSecond != 0 {
		t.Errorf("no table: %+v %+v", tl.Clock, tl.Reinforcements.Events)
	}
	if e := tl.Clock.End; e == nil || e.Tick != 14 || e.TimeSeconds != nil {
		t.Errorf("no table: end %+v", e)
	}

	// An end tick past the table has no seconds.
	tl = timebaseTimeline()
	runTimebase(&Reader{frameFirst: 10, frameSeconds: table[:4]}, world, tl)
	if e := tl.Clock.End; e == nil || e.Tick != 14 || e.TimeSeconds != nil {
		t.Errorf("end past the table: %+v", e)
	}

	// A World channel with an entry that does not parse gives no end.
	entries[15] = []byte{9}
	tl = timebaseTimeline()
	runTimebase(&Reader{frameFirst: 10, frameSeconds: table}, worldLayout(entries, 11, 14, 15), tl)
	if tl.Clock.End != nil {
		t.Errorf("unparsed World channel: end %+v", tl.Clock.End)
	}

	// No end-phase entry: no end.
	tl = timebaseTimeline()
	runTimebase(&Reader{frameFirst: 10, frameSeconds: table}, worldLayout(entries, 11, 12, 13), tl)
	if tl.Clock.End != nil {
		t.Errorf("no end entry: end %+v", tl.Clock.End)
	}

	// A one-frame table has no tick rate; a table of equal times has none either.
	tl = timebaseTimeline()
	runTimebase(&Reader{frameFirst: 10, frameSeconds: []float64{1}}, world, tl)
	if tl.Clock.TicksPerSecond != 0 || secondsOf(tl.Events[0].TimeSeconds) != 0.0 {
		t.Errorf("one frame: %v %v", tl.Clock.TicksPerSecond, secondsOf(tl.Events[0].TimeSeconds))
	}
	tl = timebaseTimeline()
	runTimebase(&Reader{frameFirst: 10, frameSeconds: []float64{1, 1, 1}}, world, tl)
	if tl.Clock.TicksPerSecond != 0 {
		t.Errorf("flat table: %v", tl.Clock.TicksPerSecond)
	}

	// No timeline: nothing to do, no panic.
	runTimebase(&Reader{frameFirst: 10, frameSeconds: table}, world, nil)
}

func TestTimebaseTracker_Registered(t *testing.T) {
	for _, reg := range wireTrackers {
		if reg.order == 60 {
			if !reg.timelineOnly {
				t.Fatal("order 60 is not timeline-only")
			}
			if _, ok := reg.make(&wirePass{}).(*timebaseTracker); !ok {
				t.Fatal("order 60 is not the time-base tracker")
			}
			return
		}
	}
	t.Fatal("no tracker at order 60")
}
