package dissect

import (
	"fmt"
	"sort"

	wire "github.com/redraskal/r6-dissect/dissect/wire"
)

// chanPairWindowTicks is the largest tick distance at which a Timeline channel record names one of
// our events.
const chanPairWindowTicks = 250

// timelineEvents is wire.TimelineEvents; tests replace it.
var timelineEvents = wire.TimelineEvents

// applyChanEvents names the downer of each DBNO and the reviver of each Revive from the replay's
// Timeline channel, which lists them by account id. It changes nothing unless every entry of the
// channel parses: a round half named by the channel and half by inference is worse than either.
// Events the channel does not name keep what resolveHealthEvents gave them.
func (r *Reader) applyChanEvents() {
	if r.readPartial || r.Header.CodeVersion < Y10S4 || !r.hasDownOrRevive() {
		return
	}
	l, ok := r.chanLayout()
	if !ok {
		return
	}
	events, entries, parsed := timelineEvents(l)
	if entries == 0 || parsed != entries {
		return
	}
	idx := newTickIndex(l)
	if len(idx.spans) == 0 {
		return
	}
	ticks := make([]uint32, len(r.MatchFeedback))
	for i, u := range r.MatchFeedback {
		ticks[i] = idx.tickAt(u.offset)
	}
	players := r.playersByAccount()
	username := func(account uint64) (string, bool) {
		i, ok := players[account]
		if !ok {
			return "", false
		}
		return r.Header.Players[i].Username, true
	}
	for i, k := range pairChanEvents(events, wire.ChanDown, DBNO, r.MatchFeedback, ticks, username) {
		if k >= 0 {
			actor, target := players[events[i].Actor], players[events[i].Target]
			r.MatchFeedback[k].Username = r.Header.Players[actor].Username
			// A self-inflicted down is not a team kill, as a self-inflicted kill is a Death.
			r.MatchFeedback[k].TeamKill = actor != target && r.Header.Players[actor].TeamIndex == r.Header.Players[target].TeamIndex
		}
	}
	for i, k := range pairChanEvents(events, wire.ChanRevive, Revive, r.MatchFeedback, ticks, username) {
		if k >= 0 {
			r.MatchFeedback[k].Username = r.Header.Players[players[events[i].Actor]].Username
		}
	}
}

// chanLayout reads the walked layout for applyChanEvents. A panic in the walk loses the layout, not
// the round: it is recorded as a wire-pass warning, and the cache is left as a failed walk so that
// runWirePass takes the same fallback as for a layout that does not walk, without repeating the panic
// or warning again.
func (r *Reader) chanLayout() (l wire.Layout, ok bool) {
	defer func() {
		if rec := recover(); rec != nil {
			r.wl = &wireLayoutCache{}
			r.wirePassWarning(fmt.Sprintf("panic reading the layout for Timeline channel events: %v", rec))
			l, ok = wire.Layout{}, false
		}
	}()
	l, _, ok = r.wireLayout()
	return l, ok
}

// hasDownOrRevive reports whether the feedback holds an event the channel could name; without one
// the buffer is not walked for this step.
func (r *Reader) hasDownOrRevive() bool {
	for _, u := range r.MatchFeedback {
		if u.Type == DBNO || u.Type == Revive {
			return true
		}
	}
	return false
}

// playersByAccount maps each account id to its header player. Account 0, a player without a
// username and an account two header players with different names or teams share are left out.
func (r *Reader) playersByAccount() map[uint64]int {
	out := map[uint64]int{}
	ambiguous := map[uint64]bool{}
	for i, p := range r.Header.Players {
		if p.ID == 0 || p.Username == "" {
			continue
		}
		if j, seen := out[p.ID]; seen {
			q := r.Header.Players[j]
			if q.Username != p.Username || q.TeamIndex != p.TeamIndex {
				ambiguous[p.ID] = true
			}
			continue
		}
		out[p.ID] = i
	}
	for id := range ambiguous {
		delete(out, id)
	}
	return out
}

// pairChanEvents returns, for each channel event index, the index of the feedback event it
// pairs with, or -1. ticks[i] is the tick of feedback event i.
//
// The channel events of kind are taken in tick order. Each takes, among the feedback events of typ
// whose Target is the channel target's username and that no earlier record took, the one nearest in
// tick, when it is at most chanPairWindowTicks away. A record whose actor or target username does
// not know is not paired.
func pairChanEvents(events []wire.ChanEvent, kind wire.ChanEventKind, typ MatchUpdateType,
	feedback []MatchUpdate, ticks []uint32, username func(account uint64) (string, bool)) []int {
	out := make([]int, len(events))
	var order []int
	for i, e := range events {
		out[i] = -1
		if e.Kind == kind {
			order = append(order, i)
		}
	}
	sort.SliceStable(order, func(a, b int) bool { return events[order[a]].Tick < events[order[b]].Tick })
	taken := make([]bool, len(feedback))
	for _, i := range order {
		e := events[i]
		if _, ok := username(e.Actor); !ok {
			continue
		}
		target, ok := username(e.Target)
		if !ok {
			continue
		}
		best, bestDist := -1, uint32(0)
		for j, u := range feedback {
			if taken[j] || u.Type != typ || u.Target != target {
				continue
			}
			dist := ticks[j] - e.Tick
			if ticks[j] < e.Tick {
				dist = e.Tick - ticks[j]
			}
			if dist <= chanPairWindowTicks && (best < 0 || dist < bestDist) {
				best, bestDist = j, dist
			}
		}
		if best >= 0 {
			taken[best] = true
			out[i] = best
		}
	}
	return out
}
