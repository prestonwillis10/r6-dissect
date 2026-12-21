package dissect

import (
	"unicode/utf8"

	wire "github.com/redraskal/r6-dissect/dissect/wire"
)

func init() { registerWireTracker(16, false, newSpawnTracker) }

// HUD ids the attacker spawn is read from. Their names pass only the CRC check (decision 1 of the
// rec-extract design), so they stay numbers: the PlayerViewModel field that references the player's
// spawn vote object, the vote object's class, and the vote's value, which is the spawn name the vote
// shows when it is text and is rewritten on each change.
var (
	fieldSpawnVote = wire.FieldID{0x97, 0x7d, 0xec, 0x49} // 977DEC49
	classSpawnVote = wire.ClassID{0xed, 0x2c, 0x64, 0x69} // ED2C6469
	fieldVoteValue = wire.FieldID{0xaf, 0x98, 0x99, 0xca} // AF9899CA, the field the legacy player read takes as the spawn
)

// spawnVote is one text written to fieldVoteValue, in HUD order.
type spawnVote struct {
	obj  wire.Handle
	tick uint32 // 0 for the prelude
	text string
}

// spawnTracker replaces each attacker's spawn with the spawn their vote showed when the action
// phase began (#94). The legacy read takes the first vote value, which is the vote before the
// attacker changed it. Inert when the HUD players tracker is off (before Y11S2).
type spawnTracker struct {
	clock    *msClock // its own: the clock tracker runs only with the timeline
	votes    []spawnVote
	resolved int // attackers whose spawn finish read from a vote
}

func newSpawnTracker(p *wirePass) wireTracker {
	if p.players == nil {
		return inertTracker{}
	}
	return &spawnTracker{clock: newMsClock()}
}

func (s *spawnTracker) hud(tick uint32, prelude bool, t wire.Token) {
	if !prelude { // as the clock tracker: the prelude's clock values are not samples of this round
		s.clock.observe(tick, t)
	}
	if t.Op.IsValue() && t.Field == fieldVoteValue && isVoteText(t.Value) {
		s.votes = append(s.votes, spawnVote{obj: t.Object, tick: tick, text: string(t.Value)})
	}
}

// isVoteText reports whether v is a spawn name: non-empty valid UTF-8 with no control byte. The
// field also carries 8-byte string ids, single bytes and empty values.
func isVoteText(v []byte) bool {
	if len(v) == 0 || !utf8.Valid(v) {
		return false
	}
	for _, c := range v {
		if c < 0x20 {
			return false
		}
	}
	return true
}

// finish sets the spawn of every attacker whose PlayerViewModel object references a vote object to
// the last vote text on those objects at or before the first Action phase tick. The objects are those
// of every binding hudPlayers.bindings returns, and a binding a second account ended reads only the
// texts before its end. Without an Action phase, without a vote object or without a text, the legacy
// value stays.
func (s *spawnTracker) finish(p *wirePass) {
	h := p.players
	if h == nil {
		return
	}
	action, ok := uint32(0), false
	for _, ph := range s.clock.phases() {
		if ph.Phase == ActionPhase {
			action, ok = ph.Tick, true
			break
		}
	}
	if !ok {
		return
	}
	teams := p.r.Header.Teams
	for i := range p.r.Header.Players {
		pl := &p.r.Header.Players[i]
		if pl.TeamIndex < 0 || pl.TeamIndex >= len(teams) || teams[pl.TeamIndex].Role != Attack {
			continue
		}
		boxes := map[wire.Handle][]binding{} // vote object → the bindings that reference it
		for _, b := range h.bindings(i) {
			for _, e := range h.graph().Children(b.obj) {
				if e.Field == fieldSpawnVote && e.Class == classSpawnVote {
					boxes[e.Target] = append(boxes[e.Target], b)
				}
			}
		}
		spawn := ""
		for _, v := range s.votes {
			if v.tick > action {
				continue
			}
			for _, b := range boxes[v.obj] {
				if b.covers(v.tick) {
					spawn = v.text
					break
				}
			}
		}
		if spawn != "" {
			pl.Spawn = spawn
			s.resolved++
		}
	}
}
