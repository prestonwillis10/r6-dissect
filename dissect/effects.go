package dissect

import (
	"sort"

	wire "github.com/redraskal/r6-dissect/dissect/wire"
)

func init() { registerWireTracker(80, true, newEffectsTracker) }

// effectsTracker fills the sidecar's effects from the FX channel, and the object of reinforcement
// start events whose object is empty. It reads no HUD token; all its work is in finish.
//
// It reads the FX prelude block (the channel's first state, at the block's frame), then every
// stream entry, with wire.ParseFXEntry. When the channel, its prelude block or any one entry is
// missing or does not parse, it adds nothing and records no warning: the round's FX layout is not
// one we know.
type effectsTracker struct{}

func newEffectsTracker(*wirePass) wireTracker { return &effectsTracker{} }

func (*effectsTracker) hud(uint32, bool, wire.Token) {}

func (*effectsTracker) finish(p *wirePass) {
	if p.tl == nil {
		return
	}
	c, ok := p.layout.Channel("FX")
	if !ok {
		return
	}
	prelude, first, ok := p.prelude.ChannelPayload(p.r.b, p.layout, "FX")
	if !ok {
		return
	}
	lives, _, ok := readFX(prelude, first, c.Envelopes)
	if !ok {
		return
	}
	players := p.r.Header.Players
	victim := func(h wire.Handle) (string, bool) {
		i, ok := p.characters[h]
		if !ok || i >= len(players) {
			return "", false
		}
		return players[i].Username, true
	}
	p.tl.Effects = buildEffects(lives, p.r.frameSecondsAt, victim, killTicks(p.tl.Events))
	if p.tl.Reinforcements != nil {
		fillWallObjects(p.tl.Reinforcements.Events, lives)
	}
}

// fxLife is one effect instance, from its start to its end. Tick is the start's tick (the prelude
// block's frame for a life the prelude started); End is set when Ended. Pos is the first position
// vector given to the live instance, when HasPos.
type fxLife struct {
	Tick, End              uint32
	Prelude, Ended, HasPos bool
	Start                  wire.FXStart
	Pos                    [3]float32
}

// fxStats counts what readFX read. Entries are the non-empty stream entries and Parsed those that
// parsed; Starts and Ends exclude the prelude block's; UnknownEnds are ends of an instance that is
// not live; Restarts are starts of an instance that is still live; NoPosZ are position vectors with
// z exactly −100, which are not taken as a position.
type fxStats struct {
	Entries, Parsed, PreludeStarts, Starts, Ends, UnknownEnds, Restarts, NoPosZ int
}

// fxNoPositionZ is the z of a position vector that gives no position.
const fxNoPositionZ = -100

// readFX reads the FX prelude block (lives stamped with tick first) and then each envelope in buffer
// order. A start makes its instance id live (a restart takes the id over and leaves the earlier life
// unended); an end closes the live instance it names; lives pair by live id only. ok is false, with
// no lives, when the prelude block or any non-empty entry does not parse. An empty prelude block
// starts nothing.
func readFX(prelude []byte, first uint32, envs []wire.Envelope) ([]fxLife, fxStats, bool) {
	var st fxStats
	var lives []fxLife
	live := map[uint32]int{} // instance → index in lives
	apply := func(tick uint32, pre bool, e wire.FXEntry) {
		for _, s := range e.Starts {
			if _, on := live[s.Instance]; on {
				st.Restarts++
			}
			if pre {
				st.PreludeStarts++
			} else {
				st.Starts++
			}
			live[s.Instance] = len(lives)
			lives = append(lives, fxLife{Tick: tick, Prelude: pre, Start: s})
		}
		for _, v := range e.Vectors {
			i, on := live[v.Instance]
			if !on || v.Param != wire.FXParamPosition || lives[i].HasPos {
				continue
			}
			if v.Value[2] == fxNoPositionZ {
				st.NoPosZ++
				continue
			}
			lives[i].HasPos, lives[i].Pos = true, [3]float32{v.Value[0], v.Value[1], v.Value[2]}
		}
		for _, x := range e.Ends {
			if !pre {
				st.Ends++
			}
			i, on := live[x.Instance]
			if !on {
				st.UnknownEnds++
				continue
			}
			lives[i].End, lives[i].Ended = tick, true
			delete(live, x.Instance)
		}
	}
	if len(prelude) > 0 {
		e, ok := wire.ParseFXEntry(prelude)
		if !ok {
			return nil, st, false
		}
		apply(first, true, e)
	}
	failed := false
	for _, env := range envs {
		if len(env.Payload) == 0 {
			continue
		}
		st.Entries++
		e, ok := wire.ParseFXEntry(env.Payload)
		if !ok {
			failed = true
			continue
		}
		st.Parsed++
		if !failed {
			apply(env.Tick, false, e)
		}
	}
	if failed {
		return nil, st, false
	}
	return lives, st, true
}

// buildEffects turns the lives into the sidecar's effects. Events are the lives the prelude did not
// start whose asset has a row in fxAssets, by tick and then buffer order. Hits are the blood lives the
// prelude did not start whose target victim names; a hit is AfterDeath when killed gives its victim's
// Kill event tick and the hit starts at a later tick (blood on a body is kept, and marked). The
// in-memory Hits is nil when there is no such
// blood life at all, and an empty slice when there is blood but on no linked player's character; the
// JSON omits the key for both (omitempty), so it is absent whenever no blood effect hits a linked
// player's character. seconds gives the frame time of a tick; a duration needs both ends' times.
func buildEffects(lives []fxLife, seconds func(uint32) (float64, bool), victim func(wire.Handle) (string, bool), killed map[string]uint32) *TimelineEffects {
	at := func(tick uint32) *float64 {
		if s, ok := seconds(tick); ok {
			return &s
		}
		return nil
	}
	out := &TimelineEffects{Events: []TimelineEffect{}}
	for _, l := range lives {
		if l.Prelude {
			continue
		}
		if l.Start.Asset == fxBloodAsset {
			if out.Hits == nil {
				out.Hits = []TimelineHit{}
			}
			if name, ok := victim(l.Start.Target); ok {
				k, dead := killed[name]
				out.Hits = append(out.Hits, TimelineHit{Tick: l.Tick, TimeSeconds: at(l.Tick), Victim: name, Entity: l.Start.Target.String(),
					AfterDeath: dead && l.Tick > k})
			}
			continue
		}
		kind, ok := fxKind(l.Start.Asset)
		if !ok {
			continue
		}
		ev := TimelineEffect{Tick: l.Tick, TimeSeconds: at(l.Tick), Asset: l.Start.Asset.String(), Kind: kind}
		if l.Ended {
			end := l.End
			ev.EndTick = &end
			if s0, s1 := at(l.Tick), at(end); s0 != nil && s1 != nil {
				d := *s1 - *s0
				ev.DurationSeconds = &d
			}
		}
		if l.HasPos {
			ev.HasPosition, ev.X, ev.Y, ev.Z = true, l.Pos[0], l.Pos[1], l.Pos[2]
		}
		if !l.Start.Owner.IsNull() {
			ev.Entity = l.Start.Owner.String()
		}
		out.Events = append(out.Events, ev)
	}
	sort.SliceStable(out.Events, func(i, j int) bool { return out.Events[i].Tick < out.Events[j].Tick })
	sort.SliceStable(out.Hits, func(i, j int) bool { return out.Hits[i].Tick < out.Hits[j].Tick })
	return out
}

// killTicks maps each Kill event's target to the tick of their earliest Kill event.
func killTicks(events []TimelineEvent) map[string]uint32 {
	out := map[string]uint32{}
	for _, e := range events {
		if e.Type != Kill || e.Target == "" {
			continue
		}
		if t, ok := out[e.Target]; !ok || e.Tick < t {
			out[e.Target] = e.Tick
		}
	}
	return out
}

// fxWallWindowTicks is how many ticks after a reinforcement start its wall effect may begin. Measured
// on our rounds: the delay is 0.48–0.64 s at p10–p90, and 339 of 345 starts find one within 200 ticks.
const fxWallWindowTicks = 200

// pairWalls pairs each reinforcement start with a wall effect. starts and walls are ticks in ascending
// order. Each start, in order, takes the earliest wall not taken yet that begins 0 to fxWallWindowTicks
// ticks after it; the result holds that wall's index, or -1 when there is none. A start whose
// placement was cancelled can take the next start's wall when it falls inside its window; that is the
// rule as measured, not a guess about which wall is whose.
func pairWalls(starts, walls []uint32) []int {
	out := make([]int, len(starts))
	used := make([]bool, len(walls))
	for i, s := range starts {
		out[i] = -1
		for j, w := range walls {
			if used[j] || w < s || w-s > fxWallWindowTicks {
				continue
			}
			if out[i] < 0 || w < walls[out[i]] {
				out[i] = j
			}
		}
		if out[i] >= 0 {
			used[out[i]] = true
		}
	}
	return out
}

// fillWallObjects sets Object on each reinforcement start event whose Object is empty to the owner of
// the wall effect pairWalls gives it, when that owner is not null. Nothing else in events changes.
func fillWallObjects(events []TimelineReinforcement, lives []fxLife) {
	var walls []fxLife
	var wallTicks []uint32
	for _, l := range lives {
		if !l.Prelude && l.Start.Asset == fxWallAsset {
			walls = append(walls, l)
			wallTicks = append(wallTicks, l.Tick)
		}
	}
	var idx []int
	var starts []uint32
	for i, e := range events {
		if e.Kind == "start" {
			idx = append(idx, i)
			starts = append(starts, e.Tick)
		}
	}
	for k, j := range pairWalls(starts, wallTicks) {
		if j < 0 {
			continue
		}
		if e := &events[idx[k]]; e.Object == "" && !walls[j].Start.Owner.IsNull() {
			e.Object = walls[j].Start.Owner.String()
		}
	}
}
