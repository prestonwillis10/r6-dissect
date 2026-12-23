package dissect

import (
	"math"
	"sort"

	wire "github.com/redraskal/r6-dissect/dissect/wire"
)

func init() { registerWireTracker(72, true, newPawnStateTracker) }

// Windows of the hit read, in seconds of recording time around the anchor (the victim's channel kill).
const (
	pawnKillWindow  = 1.5  // a Timeline channel kill at most this long before the Kill event anchors it
	pawnDeathWindow = 2.0  // the victim's dead state starts at most this far from the anchor
	pawnHitBefore   = 1.0  // hit samples are taken from this long before the anchor
	pawnDeadAfter   = 3.0  // a dead sample counts up to this long after the anchor
	pawnLiveAfter   = 0.15 // a live sample counts up to this long after the anchor
)

// pawnSample is one character state block read from a character's Entity update.
type pawnSample struct {
	tick uint32
	s    wire.AnimState
}

// pawnStateTracker reads the character state block (wire.FindAnimBlock, wire.ReadAnimState) of every
// tag-60 Entity update of a character the Controller channel gives a header player (p.characters),
// and in finish writes the victim's hit zone, hit side and damage class onto the matched Kill events.
// A block of a schema we hold no replay of is not read, so such a round gets no key and no warning.
type pawnStateTracker struct {
	p       *wirePass
	samples map[int][]pawnSample // by header player index; every handle of the player
}

func newPawnStateTracker(p *wirePass) wireTracker {
	return &pawnStateTracker{p: p, samples: map[int][]pawnSample{}}
}

func (*pawnStateTracker) hud(uint32, bool, wire.Token) {}

func (t *pawnStateTracker) entity(tick uint32, rec wire.Record) {
	if rec.Tag[0] != 0x60 {
		return
	}
	i, ok := t.p.characters[rec.Entity]
	if !ok {
		return
	}
	b, ok := wire.FindAnimBlock(rec.Payload)
	if !ok {
		return
	}
	s, ok := wire.ReadAnimState(rec.Payload, b)
	if !ok {
		return
	}
	t.samples[i] = append(t.samples[i], pawnSample{tick: tick, s: s})
}

// finish writes hitZone, hitSide and damageClass into the data of each Kill event whose target is a
// header player with samples, when the victim's dead state starts near the anchor and a hit is read
// (killHit). The anchor is the latest Timeline channel kill (kind 1 or 2) of the same target account
// at most pawnKillWindow before the event; when the round's Timeline channel does not parse, it is
// the event's own tick. headshot, from the kill feed, is left as it is. Nothing is written without a
// sidecar or a frame time table.
func (t *pawnStateTracker) finish(p *wirePass) {
	if p.tl == nil || len(p.r.frameSeconds) == 0 || len(t.samples) == 0 {
		return
	}
	sec := p.r.frameSecondsAt
	for i := range t.samples {
		s := t.samples[i]
		sort.SliceStable(s, func(a, b int) bool { return s[a].tick < s[b].tick })
	}
	byName := map[string]int{}
	for i, pl := range p.r.Header.Players {
		if _, dup := byName[pl.Username]; !dup && pl.Username != "" {
			byName[pl.Username] = i
		}
	}
	accounts := p.r.playersByAccount()
	events, entries, parsed := timelineEvents(p.layout)
	chanOK := entries > 0 && parsed == entries
	for k := range p.tl.Events {
		e := &p.tl.Events[k]
		if e.Type != Kill {
			continue
		}
		i, ok := byName[e.Target]
		if !ok || len(t.samples[i]) == 0 {
			continue
		}
		at, ok := sec(e.Tick)
		if !ok {
			continue
		}
		anchor := at
		if chanOK {
			anchor, ok = chanKillAnchor(events, accounts, i, at, sec)
			if !ok {
				continue
			}
		}
		s := t.samples[i]
		if !deathNear(s, sec, anchor, pawnDeathWindow) {
			continue
		}
		zone, side, class, ok := killHit(s, sec, anchor)
		if !ok {
			continue
		}
		if e.Data == nil {
			e.Data = map[string]any{}
		}
		e.Data["hitZone"], e.Data["hitSide"], e.Data["damageClass"] = int(zone), int(side), int(class)
	}
}

// chanKillAnchor returns the seconds of the latest channel kill or team kill of header player i in
// [at − pawnKillWindow, at].
func chanKillAnchor(events []wire.ChanEvent, accounts map[uint64]int, i int, at float64, sec func(uint32) (float64, bool)) (float64, bool) {
	best, found := 0.0, false
	for _, c := range events {
		if c.Kind != wire.ChanKill && c.Kind != wire.ChanTeamKill {
			continue
		}
		if j, ok := accounts[c.Target]; !ok || j != i {
			continue
		}
		cs, ok := sec(c.Tick)
		if !ok || cs > at || cs < at-pawnKillWindow {
			continue
		}
		if !found || cs > best {
			best, found = cs, true
		}
	}
	return best, found
}

// killHit returns the hit words of the victim's samples s (in tick order) around the anchor: those
// of the death onset (the first dead sample in [anchor − 1 s, anchor + 3 s] whose previous sample is
// not dead) when it has a non-zero zone or side, else those of the last live sample in
// [anchor − 1 s, anchor + 0.15 s] with a non-zero zone or side, else none. Dead samples after the
// onset are not read: the body keeps taking hits, and those are not the killing hit.
func killHit(s []pawnSample, sec func(uint32) (float64, bool), anchor float64) (zone, side, class uint32, ok bool) {
	var live *wire.AnimState
	for k := range s {
		x := &s[k].s
		ts, timed := sec(s[k].tick)
		if !timed || ts < anchor-pawnHitBefore {
			continue
		}
		if ts > anchor+pawnDeadAfter {
			break
		}
		hit := x.HitZone != 0 || x.HitSide != 0
		if x.Dead() {
			if k == 0 || s[k-1].s.Dead() {
				continue // not the onset
			}
			if hit {
				return x.HitZone, x.HitSide, x.DamageClass, true
			}
			break // the onset carries no hit words
		}
		if hit && ts <= anchor+pawnLiveAfter {
			live = x
		}
	}
	if live == nil {
		return 0, 0, 0, false
	}
	return live.HitZone, live.HitSide, live.DamageClass, true
}

// deathNear reports whether the dead state starts within win seconds of the anchor in s (in tick
// order): a dead sample whose previous sample is not dead. A player dead since their first sample has
// no onset.
func deathNear(s []pawnSample, sec func(uint32) (float64, bool), anchor, win float64) bool {
	for k := 1; k < len(s); k++ {
		if !s[k].s.Dead() || s[k-1].s.Dead() {
			continue
		}
		if ts, ok := sec(s[k].tick); ok && math.Abs(ts-anchor) <= win {
			return true
		}
	}
	return false
}
