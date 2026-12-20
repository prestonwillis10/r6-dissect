package dissect

import (
	"encoding/binary"
	"math"
	"reflect"
	"testing"

	wire "github.com/redraskal/r6-dissect/dissect/wire"
)

var (
	posA = wire.Handle{0x30, 1, 0, 0, 0, 0, 0, 0x10} // P1
	posB = wire.Handle{0x50, 2, 0, 0, 0, 0, 0, 0x10} // P2
	posC = wire.Handle{0x70, 3, 0, 0, 0, 0, 0, 0x10} // P2's second body
	posX = wire.Handle{0x90, 4, 0, 0, 0, 0, 0, 0x10} // no player's character
)

// posRecord builds an Entity update record with M=b8 and the given S: position (x, 2x, 3) when
// S&1, the quaternion of a turn by yawDeg−90 about z when S&2.
func posRecord(h wire.Handle, s byte, x float32, yawDeg float64) wire.Record {
	p := []byte{0xb8, s}
	f := func(v float32) { p = binary.LittleEndian.AppendUint32(p, math.Float32bits(v)) }
	if s&1 != 0 {
		f(x)
		f(2 * x)
		f(3)
		f(0) // the zero word
	}
	if s&2 != 0 {
		half := (yawDeg - 90) * math.Pi / 360
		f(0)
		f(0)
		f(float32(math.Sin(half)))
		f(float32(math.Cos(half)))
	}
	return wire.Record{Entity: h, Tag: [4]byte{0x60, 0x73, 0x85, 0xfe}, Payload: p}
}

type posInput struct {
	tick uint32
	rec  wire.Record
}

// positionsPass builds a wire pass with players P1 and P2, the characters A (P1), B and C (P2), a
// frame table of 120 frames a second over ticks 0..599 unless noTable, and tl.
func positionsPass(tl *Timeline, noTable bool) *wirePass {
	r := &Reader{}
	r.Header.Players = []Player{{Username: "P1"}, {Username: "P2"}}
	if !noTable {
		r.frameSeconds = make([]float64, 600)
		for i := range r.frameSeconds {
			r.frameSeconds[i] = float64(i) / 120
		}
	}
	return &wirePass{r: r, tl: tl, characters: map[wire.Handle]int{posA: 0, posB: 1, posC: 1}}
}

func runPositions(p *wirePass, in []posInput) *TimelinePositions {
	t := newPositionsTracker(p).(*positionsTracker)
	for _, x := range in {
		t.entity(x.tick, x.rec)
	}
	t.finish(p)
	if p.tl == nil {
		return nil
	}
	return p.tl.Positions
}

// steady gives every handle a full record (position and yaw 90) at each tick in [from, to].
func steady(from, to uint32, hs ...wire.Handle) []posInput {
	var out []posInput
	for tick := from; tick <= to; tick++ {
		for _, h := range hs {
			out = append(out, posInput{tick, posRecord(h, 3, float32(tick), 90)})
		}
	}
	return out
}

type posKey struct {
	tick   uint32
	entity string
	x, yaw float32
}

func posKeys(tp *TimelinePositions) []posKey {
	var out []posKey
	for _, s := range tp.Samples {
		out = append(out, posKey{s.Tick, s.Entity, s.X, s.Yaw})
	}
	return out
}

func TestPositionsTracker(t *testing.T) {
	a, b, c := posA.String(), posB.String(), posC.String()

	t.Run("a two characters at 2 Hz, i ordered by tick then entity", func(t *testing.T) {
		got := runPositions(positionsPass(&Timeline{}, false), steady(0, 359, posB, posA))
		if got == nil || got.SampleHz != 2 {
			t.Fatalf("positions %+v", got)
		}
		var want []posKey
		for _, tick := range []uint32{0, 60, 120, 180, 240, 300} {
			want = append(want, posKey{tick, a, float32(tick), 90}, posKey{tick, b, float32(tick), 90})
		}
		if k := posKeys(got); !reflect.DeepEqual(k, want) {
			t.Errorf("samples %v, want %v", k, want)
		}
		s := got.Samples[2] // tick 60 of A
		if s.TimeSeconds == nil || *s.TimeSeconds != 0.5 || s.Y != 120 || s.Z != 3 {
			t.Errorf("sample %+v", s)
		}
	})

	t.Run("b a non-character entity gives none", func(t *testing.T) {
		got := runPositions(positionsPass(&Timeline{}, false), steady(0, 359, posX))
		if got == nil || got.Samples == nil || len(got.Samples) != 0 {
			t.Errorf("positions %+v, want an empty list", got)
		}
	})

	t.Run("c the origin is skipped", func(t *testing.T) {
		in := steady(0, 59, posA)
		in = append(in, posInput{60, posRecord(posA, 3, 0, 90)})
		in[len(in)-1].rec.Payload[2+8] = 0 // z too: (0, 0, 0)
		in[len(in)-1].rec.Payload[2+9] = 0
		in[len(in)-1].rec.Payload[2+10] = 0
		in[len(in)-1].rec.Payload[2+11] = 0
		in = append(in, steady(61, 70, posA)...)
		got := posKeys(runPositions(positionsPass(&Timeline{}, false), in))
		want := []posKey{{0, a, 0, 90}, {61, a, 61, 90}}
		if !reflect.DeepEqual(got, want) {
			t.Errorf("samples %v, want %v", got, want)
		}
	})

	t.Run("d no yaw before the first rotation, then the last yaw", func(t *testing.T) {
		var in []posInput
		for tick := uint32(0); tick < 60; tick++ {
			in = append(in, posInput{tick, posRecord(posA, 1, float32(tick), 0)})
		}
		in = append(in, posInput{60, posRecord(posA, 2, 0, 135)})
		for tick := uint32(61); tick < 130; tick++ {
			in = append(in, posInput{tick, posRecord(posA, 1, float32(tick), 0)})
		}
		got := posKeys(runPositions(positionsPass(&Timeline{}, false), in))
		want := []posKey{{61, a, 61, 135}, {120, a, 120, 135}}
		if len(got) != 2 || got[0].tick != want[0].tick || got[1].tick != want[1].tick ||
			math.Abs(float64(got[0].yaw-135)) > 1e-3 || math.Abs(float64(got[1].yaw-135)) > 1e-3 {
			t.Errorf("samples %v, want %v", got, want)
		}
	})

	t.Run("e death cuts the samples", func(t *testing.T) {
		for _, ev := range []TimelineEvent{
			{Tick: 150, Type: Kill, Actor: "P2", Target: "P1"},
			{Tick: 150, Type: Death, Actor: "P1"},
		} {
			tl := &Timeline{Events: []TimelineEvent{{Tick: 250, Type: Kill, Actor: "P2", Target: "P1"}, ev}}
			got := posKeys(runPositions(positionsPass(tl, false), steady(0, 359, posA)))
			want := []posKey{{0, a, 0, 90}, {60, a, 60, 90}, {120, a, 120, 90}}
			if !reflect.DeepEqual(got, want) {
				t.Errorf("%v: samples %v, want %v", ev.Type, got, want)
			}
		}
		// a kill the player made is not their death
		tl := &Timeline{Events: []TimelineEvent{{Tick: 150, Type: Kill, Actor: "P1", Target: "P2"}}}
		if got := runPositions(positionsPass(tl, false), steady(0, 359, posA)); len(got.Samples) != 6 {
			t.Errorf("killer's samples %v, want 6", posKeys(got))
		}
	})

	t.Run("f two bodies stop at the death", func(t *testing.T) {
		tl := &Timeline{Events: []TimelineEvent{{Tick: 130, Type: Kill, Actor: "P1", Target: "P2"}}}
		got := posKeys(runPositions(positionsPass(tl, false), steady(0, 359, posB, posC)))
		want := []posKey{{0, b, 0, 90}, {0, c, 0, 90}, {60, b, 60, 90}, {60, c, 60, 90}, {120, b, 120, 90}, {120, c, 120, 90}}
		if !reflect.DeepEqual(got, want) {
			t.Errorf("samples %v, want %v", got, want)
		}
	})

	t.Run("g absent without a table, a sidecar or characters", func(t *testing.T) {
		if got := runPositions(positionsPass(&Timeline{}, true), steady(0, 359, posA)); got != nil {
			t.Errorf("no frame table: %+v", got)
		}
		p := positionsPass(nil, false)
		if runPositions(p, steady(0, 359, posA)); p.tl != nil {
			t.Errorf("tl nil: %+v", p.tl)
		}
		p = positionsPass(&Timeline{}, false)
		p.characters = map[wire.Handle]int{}
		if got := runPositions(p, steady(0, 359, posA)); got != nil {
			t.Errorf("no characters: %+v", got)
		}
	})

	t.Run("h a late record changes nothing", func(t *testing.T) {
		in := []posInput{
			{0, posRecord(posA, 3, 1, 90)},
			{100, posRecord(posA, 1, 2, 0)},
			{50, posRecord(posA, 3, 3, 45)}, // late: neither sampled nor its yaw kept
			{110, posRecord(posA, 1, 4, 0)}, // sampled only if tick 50 had moved the sampler back
			{120, posRecord(posA, 1, 5, 0)}, // carries yaw 90, not the late record's 45
		}
		got := posKeys(runPositions(positionsPass(&Timeline{}, false), in))
		want := []posKey{{0, a, 1, 90}, {100, a, 2, 90}, {120, a, 5, 90}}
		if !reflect.DeepEqual(got, want) {
			t.Errorf("samples %v, want %v", got, want)
		}
	})

	t.Run("i the rate follows the frame table, not a tick count", func(t *testing.T) {
		// 120 frames a second over ticks 0..119 (one second), then 240 a second.
		p := positionsPass(&Timeline{}, false)
		p.r.frameSeconds = make([]float64, 600)
		for i := range p.r.frameSeconds {
			if i < 120 {
				p.r.frameSeconds[i] = float64(i) / 120
			} else {
				p.r.frameSeconds[i] = 1 + float64(i-120)/240
			}
		}
		// Due at 0, 0.5, 1, 1.5, 2 and 2.5 s. A sampler fixed at 60 ticks would take 0, 60, 120, 180,
		// 240 and 300 instead: tick 180 is 1.25 s, and tick 300 is 1.75 s.
		var want []posKey
		for _, tick := range []uint32{0, 60, 120, 240, 360, 480} {
			want = append(want, posKey{tick, a, float32(tick), 90})
		}
		got := runPositions(p, steady(0, 599, posA))
		if k := posKeys(got); !reflect.DeepEqual(k, want) {
			t.Fatalf("samples %v, want %v", k, want)
		}
		for i, wantSeconds := range []float64{0, 0.5, 1, 1.5, 2, 2.5} {
			if s := got.Samples[i]; s.TimeSeconds == nil || *s.TimeSeconds != wantSeconds {
				t.Errorf("sample %d: time %v, want %v", i, s.TimeSeconds, wantSeconds)
			}
		}
	})
}
