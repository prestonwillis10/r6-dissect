package test

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"testing"

	"github.com/redraskal/r6-dissect/dissect"
	wire "github.com/redraskal/r6-dissect/dissect/wire"
)

// readRaw reads one round from raw bytes, with the timeline on or off.
func readRaw(t *testing.T, raw []byte, timeline bool) (*dissect.Reader, *dissect.Timeline) {
	t.Helper()
	r, err := dissect.NewReader(bytes.NewReader(raw))
	if err != nil {
		t.Fatal(err)
	}
	if timeline {
		r.EnableTimeline()
	}
	if err := r.Read(); !dissect.Ok(err) {
		t.Fatal(err)
	}
	if !timeline {
		return r, nil
	}
	tl, err := r.Timeline()
	if err != nil {
		t.Fatal(err)
	}
	return r, tl
}

func TestTimeline_Timebase(t *testing.T) {
	want := map[string]struct {
		end uint32
		tps float64
	}{
		"custom_lair_plant_stop.rec": {37448, 194.10},
		"custom_early_plant.rec":     {12220, 120.11},
		// the 3,000 ms entry is at 46668; the end phase arrives in its own entry
		"custom_fortress_plant.rec": {46693, 216.47},
	}
	for _, path := range timelineFixtures(t, "Y11S2", "Y11S3") {
		name := filepath.Base(path)
		raw, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		_, tl := readRaw(t, raw, true)
		c := tl.Clock
		if c.End == nil || c.End.TimeSeconds == nil || c.TicksPerSecond <= 0 {
			t.Errorf("%s: end %+v ticksPerSecond %v", name, c.End, c.TicksPerSecond)
			continue
		}
		if w, ok := want[name]; ok && (c.End.Tick != w.end || c.TicksPerSecond != w.tps) {
			t.Errorf("%s: end %d ticksPerSecond %v, want %d %v", name, c.End.Tick, c.TicksPerSecond, w.end, w.tps)
		}
		if n := len(c.Phases); n == 0 || c.End.Tick <= c.Phases[n-1].Tick {
			t.Errorf("%s: end %d not after the last phase %+v", name, c.End.Tick, c.Phases)
		}
		for i, ph := range c.Phases {
			if ph.TimeSeconds == nil {
				t.Errorf("%s: phase %d has no timeSeconds", name, i)
			}
		}
		if tl.Reinforcements != nil {
			for i, e := range tl.Reinforcements.Events {
				if e.TimeSeconds == nil {
					t.Errorf("%s: reinforcement event %d has no timeSeconds", name, i)
				}
			}
		}
		var prev *dissect.TimelineEvent
		pairs := 0
		for i := range tl.Events {
			e := &tl.Events[i]
			if e.TimeSeconds == nil {
				t.Errorf("%s: event %d (tick %d) has no timeSeconds", name, i, e.Tick)
				continue
			}
			if prev != nil && prev.TimeSeconds != nil {
				if *e.TimeSeconds < *prev.TimeSeconds {
					t.Errorf("%s: event %d at %v s, before the previous %v s", name, i, *e.TimeSeconds, *prev.TimeSeconds)
				}
				// The round clock counts down: its drop between two events of one phase is the time between them.
				if e.Phase == prev.Phase && e.RoundClockMs > 0 && prev.RoundClockMs > 0 {
					pairs++
					dt := *e.TimeSeconds - *prev.TimeSeconds
					dc := (float64(prev.RoundClockMs) - float64(e.RoundClockMs)) / 1000
					if math.Abs(dt-dc) > 0.05 {
						t.Errorf("%s: events %d–%d: %.3f s on the table, %.3f s on the round clock", name, i-1, i, dt, dc)
					}
				}
			}
			prev = e
		}
		t.Logf("%s: end %d (%.3f s) ticksPerSecond %v, %d event pairs compared", name, c.End.Tick, *c.End.TimeSeconds, c.TicksPerSecond, pairs)
	}
}

// TestTimeline_Timebase_NoTable reads a round whose frame time table fails the strict parse: the
// round reads as with no table, the sidecar has no time fields and keeps the end tick.
func TestTimeline_Timebase_NoTable(t *testing.T) {
	path := filepath.Join("data/replays/valid", "Y11S3", "custom_lair_plant_stop.rec")
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	// Find the table entry of frame 1000 (followed by frame 1001) and make it frame 999.
	bad := append([]byte(nil), raw...)
	at := -1
	for off := 0; off+16 <= len(bad); {
		i := bytes.Index(bad[off:], binary.LittleEndian.AppendUint32(nil, 1000))
		if i < 0 {
			break
		}
		if p := off + i; p+16 <= len(bad) && binary.LittleEndian.Uint32(bad[p+12:]) == 1001 {
			at = p
			break
		}
		off += i + 1
	}
	if at < 0 {
		t.Fatal("frame 1000 not found")
	}
	binary.LittleEndian.PutUint32(bad[at:], 999)
	if _, _, ok := wire.ParseFrameTable(bad); ok {
		t.Fatal("the altered table still parses")
	}

	// Default read: the round JSON is the same with and without the table.
	good, _ := readRaw(t, raw, false)
	noTable, _ := readRaw(t, bad, false)
	g, err := json.Marshal(good.Output())
	if err != nil {
		t.Fatal(err)
	}
	n, err := json.Marshal(noTable.Output())
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(g, n) || len(noTable.Warnings) != 0 {
		t.Fatalf("round JSON differs without the table (%d vs %d bytes), warnings %+v", len(g), len(n), noTable.Warnings)
	}

	// Timeline read: no time fields, the end tick stays; the rest is unchanged.
	_, tlGood := readRaw(t, raw, true)
	r, tl := readRaw(t, bad, true)
	if len(r.Warnings) != 0 || tl.Clock.TicksPerSecond != 0 || tl.Clock.End == nil || tl.Clock.End.Tick != 37448 || tl.Clock.End.TimeSeconds != nil {
		t.Fatalf("no table: warnings %+v clock %+v", r.Warnings, tl.Clock)
	}
	for i, e := range tl.Events {
		if e.TimeSeconds != nil {
			t.Fatalf("no table: event %d has timeSeconds", i)
		}
	}
	// positions (section 04) are sampled by recording time, so a round without the table has none
	if tlGood.Positions == nil || tl.Positions != nil {
		t.Fatalf("positions %v with the table, %v without, want present and absent", tlGood.Positions != nil, tl.Positions != nil)
	}
	tlGood.Positions = nil
	// Position-based room and floor lookups need the frame table. Observed rooms still
	// participate in the sidecar comparison.
	if tlGood.Rooms == nil || len(tlGood.Rooms.Floors) == 0 {
		t.Fatal("no lookup floors with the frame table")
	}
	if tl.Rooms != nil {
		if len(tl.Rooms.Floors) != 0 {
			t.Fatal("lookup floors without the frame table")
		}
		for i, change := range tl.Rooms.Changes {
			if change.Status == "lookup" {
				t.Fatalf("room change %d is a lookup without the frame table", i)
			}
		}
	}
	tlGood.Rooms.Changes = slices.DeleteFunc(tlGood.Rooms.Changes, func(change dissect.TimelineRoomChange) bool {
		return change.Status == "lookup"
	})
	tlGood.Rooms.Floors = nil
	if len(tlGood.Rooms.Changes) == 0 {
		tlGood.Rooms = nil
	}
	if tl.Health == nil || tlGood.Health == nil {
		t.Fatal("no health samples")
	}
	for i, s := range tl.Health.Samples {
		if s.TimeSeconds != nil {
			t.Fatalf("no table: health sample %d has timeSeconds", i)
		}
	}
	tlGood.Clock.TicksPerSecond, tlGood.Clock.End.TimeSeconds = 0, nil
	if tl.Watching != nil {
		t.Fatal("watching is present without a frame table")
	}
	tlGood.Watching = nil // Watching requires the frame table.
	for i := range tlGood.Events {
		tlGood.Events[i].TimeSeconds = nil
	}
	for i := range tlGood.Clock.Phases {
		tlGood.Clock.Phases[i].TimeSeconds = nil
	}
	if tlGood.Reinforcements != nil {
		for i := range tlGood.Reinforcements.Events {
			tlGood.Reinforcements.Events[i].TimeSeconds = nil
		}
	}
	for i := range tlGood.Health.Samples {
		tlGood.Health.Samples[i].TimeSeconds = nil
	}
	// Effects and hits (section 06) take their times from the table too.
	if tl.Effects == nil || tlGood.Effects == nil {
		t.Fatal("no effects")
	}
	for _, e := range tl.Effects.Events {
		if e.TimeSeconds != nil || e.DurationSeconds != nil {
			t.Fatalf("no table: effect at %d has timeSeconds or durationSeconds", e.Tick)
		}
	}
	for _, h := range tl.Effects.Hits {
		if h.TimeSeconds != nil {
			t.Fatalf("no table: hit at %d has timeSeconds", h.Tick)
		}
	}
	for i := range tlGood.Effects.Events {
		tlGood.Effects.Events[i].TimeSeconds, tlGood.Effects.Events[i].DurationSeconds = nil, nil
	}
	for i := range tlGood.Effects.Hits {
		tlGood.Effects.Hits[i].TimeSeconds = nil
	}
	if tl.Pings != nil {
		for i, e := range tl.Pings.Events {
			if e.TimeSeconds != nil {
				t.Errorf("no table: ping %d has timeSeconds", i)
			}
		}
	}
	if tl.Impacts != nil {
		for i, e := range tl.Impacts.Events {
			if e.TimeSeconds != nil {
				t.Errorf("no table: impact %d has timeSeconds", i)
			}
		}
	}
	if tlGood.Pings != nil {
		for i := range tlGood.Pings.Events {
			tlGood.Pings.Events[i].TimeSeconds = nil
		}
	}
	if tlGood.Impacts != nil {
		for i := range tlGood.Impacts.Events {
			tlGood.Impacts.Events[i].TimeSeconds = nil
		}
	}
	// The hit keys of Kill events (section 10) are read by recording time, so a round without the
	// table has none.
	hitKeys := [...]string{"hitZone", "hitSide", "damageClass"}
	for i, e := range tl.Events {
		for _, key := range hitKeys {
			if _, ok := e.Data[key]; ok {
				t.Fatalf("no table: event %d has %s", i, key)
			}
		}
	}
	for _, e := range tlGood.Events {
		for _, key := range hitKeys {
			delete(e.Data, key)
		}
	}
	a, _ := json.Marshal(tlGood)
	b, _ := json.Marshal(tl)
	if !bytes.Equal(a, b) {
		t.Fatal("the sidecar without the table differs in more than the time fields")
	}
}

// countdownField is the HUD field of the round clock's milliseconds remaining; roundTimerField
// (seconds) names the game-state object that carries it.
var (
	countdownField  = wire.FieldID{0x18, 0x37, 0x46, 0x6c}
	roundTimerField = wire.FieldID{0x1f, 0x07, 0xef, 0xc9}
)

// countdownDiffs returns, for consecutive countdown samples less than a second apart, the
// difference in milliseconds between the table's time step and the countdown's drop.
func countdownDiffs(b []byte, first uint32, seconds []float64) ([]float64, error) {
	l, err := wire.Walk(b)
	if err != nil {
		return nil, err
	}
	type sample struct {
		tick uint32
		ms   uint32
	}
	var gs wire.Handle
	haveGS := false
	var samples []sample
	_, err = wire.DecodeTLV(b, l, func(tick uint32, tok wire.Token) error {
		if !tok.Op.IsValue() {
			return nil
		}
		if !haveGS {
			if tok.Field == roundTimerField {
				gs, haveGS = tok.Object, true
			}
			return nil
		}
		if tok.Field == countdownField && tok.Object == gs {
			if ms, ok := tok.Uint32(); ok {
				samples = append(samples, sample{tick, ms})
			}
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	at := func(tick uint32) (float64, bool) {
		if tick < first || int(tick-first) >= len(seconds) {
			return 0, false
		}
		return seconds[tick-first], true
	}
	var out []float64
	for i := 1; i < len(samples); i++ {
		a, b := samples[i-1], samples[i]
		if b.ms >= a.ms || a.ms-b.ms >= 1000 || b.tick <= a.tick {
			continue
		}
		sa, okA := at(a.tick)
		sb, okB := at(b.tick)
		if !okA || !okB {
			continue
		}
		out = append(out, math.Abs((sb-sa)*1000-float64(a.ms-b.ms)))
	}
	return out, nil
}

// TestTimebase_Local checks the time base on uncommitted rounds. Set R6_DISSECT_REPLAY_DIRS to a
// list of match folders separated by ':'.
func TestTimebase_Local(t *testing.T) {
	dirs := os.Getenv("R6_DISSECT_REPLAY_DIRS")
	if dirs == "" {
		t.Skip("R6_DISSECT_REPLAY_DIRS not set")
	}
	var rounds, tables, ends, within int
	for _, dir := range strings.Split(dirs, ":") {
		files, err := filepath.Glob(filepath.Join(dir, "*.rec"))
		if err != nil || len(files) == 0 {
			t.Fatalf("no .rec files in %s", dir)
		}
		sort.Strings(files)
		for _, file := range files {
			name := filepath.Base(dir) + "/" + filepath.Base(file)
			raw, err := os.ReadFile(file)
			if err != nil {
				t.Fatal(err)
			}
			rounds++
			first, seconds, ok := wire.ParseFrameTable(raw)
			if !ok {
				t.Errorf("%s: no frame time table", name)
			} else {
				tables++
			}
			r, err := dissect.NewReader(bytes.NewReader(raw))
			if err != nil {
				t.Fatal(err)
			}
			var p50, p99 float64
			if ok {
				diffs, err := countdownDiffs(r.Data(), first, seconds)
				if err != nil || len(diffs) == 0 {
					t.Errorf("%s: no countdown steps (%v)", name, err)
				} else {
					sort.Float64s(diffs)
					p50, p99 = diffs[len(diffs)/2], diffs[(len(diffs)*99)/100]
					if p99 <= 10 {
						within++
					}
				}
			}
			r.EnableTimeline()
			if err := r.Read(); !dissect.Ok(err) {
				t.Fatal(err)
			}
			tl, err := r.Timeline()
			if err != nil {
				t.Errorf("%s: timeline: %v", name, err)
				continue
			}
			if tl.Clock.End != nil {
				ends++
			} else {
				t.Errorf("%s: no end tick", name)
			}
			t.Logf("%s: ticksPerSecond %v end %+v countdown diff median %.2f ms p99 %.2f ms", name, tl.Clock.TicksPerSecond, tl.Clock.End, p50, p99)
		}
	}
	t.Logf("rounds %d, tables %d, end ticks %d, p99 <= 10 ms in %d", rounds, tables, ends, within)
	// the floor of the plan: 40 of 42 rounds
	if within*21 < rounds*20 {
		t.Errorf("p99 <= 10 ms in %d of %d rounds", within, rounds)
	}
}
