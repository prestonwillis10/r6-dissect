package main

import (
	"fmt"

	"github.com/redraskal/r6-dissect/dissect"
	"github.com/redraskal/r6-dissect/dissect/wire"
)

func init() {
	register("chanevents", (*lab).chanevents)
}

// chanPairWindowTicks is dissect's window for pairing a channel record with one of our events.
const chanPairWindowTicks = 250

// chanEventLine is one event of the round's Timeline channel (wire.TimelineEvents).
type chanEventLine struct {
	Tick     uint32  `json:"tick"`
	Kind     string  `json:"kind"`
	Actor    string  `json:"actor,omitempty"`  // P1..P10 by header order; "unknown" for another account
	Target   string  `json:"target,omitempty"` // as Actor
	Action   *uint8  `json:"action,omitempty"` // defuser
	Headshot *bool   `json:"headshot,omitempty"`
	Phase    *uint32 `json:"phase,omitempty"`
	// Ours is the tick of the timeline event the record pairs with: a down with our DBNO and a revive
	// with our Revive of the same target (the pairs the attribution step names), a kill with our Kill
	// of the same target, a kill of oneself with our Death. Omitted when none is within 250 ticks.
	Ours *uint32 `json:"ours,omitempty"`
}

// chanevents prints one line per event of the round's Timeline channel, union of all its entries,
// with the tick of our event it pairs with.
func (l *lab) chanevents(args []string) error {
	path, err := l.parse("chanevents", args, nil)
	if err != nil {
		return err
	}
	r, b, tl, err := readRound(path)
	if err != nil {
		return err
	}
	lay, err := wire.Walk(b)
	if err != nil {
		return fmt.Errorf("%s: %w", path, err)
	}
	events, _, _ := wire.TimelineEvents(lay)
	pnum, name := map[uint64]string{}, map[uint64]string{}
	for i, p := range r.Header.Players {
		if _, dup := pnum[p.ID]; !dup && p.ID != 0 {
			pnum[p.ID], name[p.ID] = fmt.Sprintf("P%d", i+1), p.Username
		}
	}
	player := func(account uint64) string {
		if account == 0 {
			return ""
		}
		if p, ok := pnum[account]; ok {
			return p
		}
		return "unknown"
	}
	ours := pairOurEvents(events, tl.Events, name)
	for i, e := range events {
		ln := chanEventLine{Tick: e.Tick, Kind: e.Kind.String(), Actor: player(e.Actor), Target: player(e.Target), Ours: ours[i]}
		switch e.Kind {
		case wire.ChanKill, wire.ChanTeamKill:
			ln.Headshot = &e.Headshot
		case wire.ChanDefuser:
			ln.Action = &e.Action
		case wire.ChanPhase:
			ln.Phase = &e.Phase
		}
		if err := l.emit(ln); err != nil {
			return err
		}
	}
	return nil
}

// pairOurEvents returns, per channel event, the tick of the timeline event it pairs with: in tick
// order, the nearest one not yet taken of the matching type and player, within chanPairWindowTicks.
func pairOurEvents(events []wire.ChanEvent, ours []dissect.TimelineEvent, name map[uint64]string) []*uint32 {
	out := make([]*uint32, len(events))
	taken := make([]bool, len(ours))
	for i, e := range events {
		target, ok := name[e.Target]
		if !ok {
			continue
		}
		self := e.Kind == wire.ChanSuicide || ((e.Kind == wire.ChanKill || e.Kind == wire.ChanTeamKill) && e.Actor == e.Target)
		var match func(dissect.TimelineEvent) bool
		switch {
		case self:
			match = func(ev dissect.TimelineEvent) bool { return ev.Type == dissect.Death && ev.Actor == target }
		case e.Kind == wire.ChanKill || e.Kind == wire.ChanTeamKill:
			match = func(ev dissect.TimelineEvent) bool { return ev.Type == dissect.Kill && ev.Target == target }
		case e.Kind == wire.ChanDown:
			match = func(ev dissect.TimelineEvent) bool { return ev.Type == dissect.DBNO && ev.Target == target }
		case e.Kind == wire.ChanRevive:
			match = func(ev dissect.TimelineEvent) bool { return ev.Type == dissect.Revive && ev.Target == target }
		default:
			continue
		}
		best, bestDist := -1, uint32(0)
		for j, ev := range ours {
			if taken[j] || !match(ev) {
				continue
			}
			dist := ev.Tick - e.Tick
			if ev.Tick < e.Tick {
				dist = e.Tick - ev.Tick
			}
			if dist <= chanPairWindowTicks && (best < 0 || dist < bestDist) {
				best, bestDist = j, dist
			}
		}
		if best >= 0 {
			taken[best] = true
			tick := ours[best].Tick
			out[i] = &tick
		}
	}
	return out
}
