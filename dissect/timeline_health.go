package dissect

import (
	"fmt"
	"sort"

	wire "github.com/redraskal/r6-dissect/dissect/wire"
)

// TimelineHealth is every player's health over the round, read from the HUD by the HUD stats tracker
// (hudstats.go). Nil before Y11S2, when the HUD binds no player's life object, and in a round whose
// clock shows no Action phase.
type TimelineHealth struct {
	Samples []TimelineHealthSample `json:"samples"`
}

// TimelineHealthSample is one change of a player's health or life state: one per player at the start
// of the action phase, then one per tick in which Health, MaxHealth or PlayerLifeState changed.
type TimelineHealthSample struct {
	Tick        uint32   `json:"tick"`
	TimeSeconds *float64 `json:"timeSeconds,omitempty"`
	Player      string   `json:"player"`
	Health      int      `json:"health"`
	MaxHealth   int      `json:"maxHealth"`
	State       string   `json:"state"` // "alive" | "downed" | "dead"
}

// lifeStateName names a PlayerLifeState value: 0 and 2 (wounded, after a revive) are alive, 3 is
// downed, 4 dead. 1 is taken as alive (over-heal is the guess; our rounds never show it).
func lifeStateName(v uint32) (string, bool) {
	switch v {
	case 0, 1, 2:
		return "alive", true
	case 3:
		return "downed", true
	case 4:
		return "dead", true
	}
	return "", false
}

// warnLifeStates adds one warning when a resolved life object carries a state lifeStateName does
// not know.
func (t *hudStatsTracker) warnLifeStates(r *Reader) {
	for i := range r.Header.Players {
		for _, w := range t.lifeWrites(i, wire.FieldPlayerLifeState) {
			if _, known := lifeStateName(w.Value); !known {
				hudStatsWarning(r, fmt.Sprintf("PlayerLifeState %d is not a known life state", w.Value))
				return
			}
		}
	}
}

// samples returns every resolved player's health samples, in tick order, with timeSeconds when the
// frame table has the tick.
func (t *hudStatsTracker) samples(r *Reader, action uint32) []TimelineHealthSample {
	out := []TimelineHealthSample{}
	for i, pl := range r.Header.Players {
		if len(t.lifeOf[i]) == 0 {
			continue
		}
		health, maxHealth, state := t.lifeWrites(i, wire.FieldHealth), t.lifeWrites(i, wire.FieldMaxHealth), t.lifeWrites(i, wire.FieldPlayerLifeState)
		out = append(out, healthSamples(pl.Username, health, maxHealth, state, action)...)
	}
	sort.SliceStable(out, func(a, b int) bool { return out[a].Tick < out[b].Tick })
	for i := range out {
		if s, ok := r.frameSecondsAt(out[i].Tick); ok {
			out[i].TimeSeconds = &s
		}
	}
	return out
}

// healthSamples returns one player's samples: one at the action start with the values in force
// then, one per later tick in which Health, MaxHealth or PlayerLifeState changed. Writes before the
// action start (the prep resets among them) are never samples. No sample is made before all three
// values are known and a state has been named; an unknown state keeps the name before it.
func healthSamples(player string, health, maxHealth, state []hudWrite, actionStart uint32) []TimelineHealthSample {
	type change struct {
		hudWrite
		field int // 0 Health, 1 MaxHealth, 2 PlayerLifeState
	}
	var all []change
	for f, ws := range [][]hudWrite{health, maxHealth, state} {
		for _, w := range ws {
			all = append(all, change{w, f})
		}
	}
	sort.SliceStable(all, func(a, b int) bool { return all[a].Tick < all[b].Tick })

	var cur, last [3]uint32
	var known [3]bool
	name, emitted := "", false
	var out []TimelineHealthSample
	emit := func(tick uint32) {
		if !known[0] || !known[1] || !known[2] || name == "" || (emitted && cur == last) {
			return
		}
		out = append(out, TimelineHealthSample{Tick: tick, Player: player, Health: int(cur[0]), MaxHealth: int(cur[1]), State: name})
		last, emitted = cur, true
	}
	// apply takes in every change up to and including tick, from all[i] on, and returns the next i.
	apply := func(i int, tick uint32) int {
		for ; i < len(all) && all[i].Tick <= tick; i++ {
			c := all[i]
			cur[c.field], known[c.field] = c.Value, true
			if n, ok := lifeStateName(c.Value); ok && c.field == 2 {
				name = n
			}
		}
		return i
	}
	i := apply(0, actionStart)
	emit(actionStart)
	for i < len(all) {
		tick := all[i].Tick
		i = apply(i, tick)
		emit(tick)
	}
	return out
}
