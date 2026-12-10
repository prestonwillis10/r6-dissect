package dissect

import (
	"math"

	wire "github.com/redraskal/r6-dissect/dissect/wire"
)

func init() { registerWireTracker(60, true, newTimebaseTracker) }

// timebaseTracker puts recording time on the timeline sidecar. In finish, when the reader kept a
// frame time table: timeSeconds on every event, phase and reinforcement event whose tick the table
// covers, and clock.ticksPerSecond from the table alone. When the World channel parsed completely
// and has an entry whose phase is the end phase: clock.end at the first such entry's tick, with
// its timeSeconds when the table covers it. It reads no HUD tokens.
type timebaseTracker struct{}

func newTimebaseTracker(*wirePass) wireTracker { return &timebaseTracker{} }

func (*timebaseTracker) hud(uint32, bool, wire.Token) {}

func (*timebaseTracker) finish(p *wirePass) {
	tl := p.tl
	if tl == nil {
		return
	}
	at := func(tick uint32) *float64 {
		s, ok := p.r.frameSecondsAt(tick)
		if !ok {
			return nil
		}
		return &s
	}
	for i := range tl.Events {
		tl.Events[i].TimeSeconds = at(tl.Events[i].Tick)
	}
	for i := range tl.Clock.Phases {
		tl.Clock.Phases[i].TimeSeconds = at(tl.Clock.Phases[i].Tick)
	}
	if tl.Reinforcements != nil {
		for i := range tl.Reinforcements.Events {
			tl.Reinforcements.Events[i].TimeSeconds = at(tl.Reinforcements.Events[i].Tick)
		}
	}
	if n := len(p.r.frameSeconds); n > 1 {
		if span := p.r.frameSeconds[n-1] - p.r.frameSeconds[0]; span > 0 {
			tl.Clock.TicksPerSecond = math.Round(float64(n-1)/span*100) / 100
		}
	}
	events, entries, parsed := wire.WorldEvents(p.layout)
	if entries == 0 || entries != parsed {
		return
	}
	for _, ev := range events {
		if ev.HasPhase && ev.Phase == wire.WorldPhaseEnd {
			tl.Clock.End = &TimelineClockEnd{Tick: ev.Tick, TimeSeconds: at(ev.Tick)}
			return
		}
	}
}
