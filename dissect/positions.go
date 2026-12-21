package dissect

import (
	"math"
	"sort"

	wire "github.com/redraskal/r6-dissect/dissect/wire"
)

func init() { registerWireTracker(70, true, newPositionsTracker) }

// positionsSampleHz is the rate of the position samples, in samples per second of recording time.
const positionsSampleHz = 2

// positionsTracker samples the position and yaw of every player character (p.characters, linked
// from the Controller channel) from the transform prefix of its Entity update records
// (wire.ParseTransform), at positionsSampleHz of recording time. Ticks are not time: a round
// without a frame time table gets no positions. Each entity's records are taken in tick order; a
// record earlier than the entity's last one is ignored.
type positionsTracker struct {
	p       *wirePass
	state   map[wire.Handle]*positionState
	samples []TimelinePosition
	timed   bool // an Entity record had a time
}

type positionState struct {
	last   uint32  // tick of the last record taken
	yaw    float32 // of the last rotation
	hasYaw bool
	next   float64 // the next sample is due at this many seconds
}

func newPositionsTracker(p *wirePass) wireTracker {
	return &positionsTracker{p: p, state: map[wire.Handle]*positionState{}}
}

func (*positionsTracker) hud(uint32, bool, wire.Token) {}

func (t *positionsTracker) entity(tick uint32, rec wire.Record) {
	if !t.timed {
		_, t.timed = t.p.r.frameSecondsAt(tick)
	}
	if _, ok := t.p.characters[rec.Entity]; !ok {
		return
	}
	tr, ok := wire.ParseTransform(rec.Tag, rec.Payload)
	if !ok {
		return
	}
	st := t.state[rec.Entity]
	if st == nil {
		st = &positionState{last: tick}
		t.state[rec.Entity] = st
	}
	if tick < st.last {
		return
	}
	st.last = tick
	if tr.HasRotation {
		st.yaw, st.hasYaw = tr.Yaw(), true
	}
	s, timed := t.p.r.frameSecondsAt(tick)
	if !timed || !tr.HasPosition || (tr.X == 0 && tr.Y == 0 && tr.Z == 0) || !st.hasYaw || s < st.next {
		return
	}
	t.samples = append(t.samples, TimelinePosition{
		Tick: tick, TimeSeconds: &s, Entity: rec.Entity.String(),
		X: tr.X, Y: tr.Y, Z: tr.Z, Yaw: st.yaw,
	})
	st.next = (math.Floor(s*positionsSampleHz) + 1) / positionsSampleHz
}

// finish cuts each player's samples at their death (the earliest Kill they are the target of or
// Death they are the actor of), on every character handle they own, and fills tl.Positions sorted
// by tick, then entity id. Positions stays nil without a sidecar, a character or an Entity record
// the frame table covers; it is an empty list when none of the characters' records was kept.
func (t *positionsTracker) finish(p *wirePass) {
	if p.tl == nil || len(p.characters) == 0 || !t.timed {
		return
	}
	death := map[string]uint32{}
	dies := func(who string, tick uint32) {
		if d, ok := death[who]; who != "" && (!ok || tick < d) {
			death[who] = tick
		}
	}
	for _, e := range p.tl.Events {
		switch e.Type {
		case Kill:
			dies(e.Target, e.Tick)
		case Death:
			dies(e.Actor, e.Tick)
		}
	}
	cut := map[string]uint32{} // entity id → death tick of its owner
	for h, i := range p.characters {
		if d, ok := death[p.r.Header.Players[i].Username]; ok {
			cut[h.String()] = d
		}
	}
	kept := make([]TimelinePosition, 0, len(t.samples))
	for _, s := range t.samples {
		if d, ok := cut[s.Entity]; ok && s.Tick > d {
			continue
		}
		kept = append(kept, s)
	}
	sort.SliceStable(kept, func(i, j int) bool {
		if kept[i].Tick != kept[j].Tick {
			return kept[i].Tick < kept[j].Tick
		}
		return kept[i].Entity < kept[j].Entity
	})
	p.tl.Positions = &TimelinePositions{SampleHz: positionsSampleHz, Samples: kept}
}
