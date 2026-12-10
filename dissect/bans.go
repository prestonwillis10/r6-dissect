package dissect

import (
	"fmt"
	"strings"

	wire "github.com/redraskal/r6-dissect/dissect/wire"
)

func init() { registerWireTracker(30, false, newBanTracker) }

// banTracker reads the operator bans of a round from the HUD ban view model (wire.BanView). List N
// is header team N's list: on every round we hold, a team's bans are operators of the side it is
// not playing.
type banTracker struct {
	view *wire.BanView
}

func newBanTracker(*wirePass) wireTracker { return &banTracker{view: wire.NewBanView()} }

func (b *banTracker) hud(tick uint32, prelude bool, t wire.Token) { b.view.Observe(tick, prelude, t) }

// finish sets r.bansRead when the view model was seen, and r.bans to its banned slots, list 0 then
// list 1 and slot 0..2. A ban whose portrait the operator table does not know is kept without an
// Operator; a ban on the side its own team plays is kept as it is. Each case adds one warning.
func (b *banTracker) finish(p *wirePass) {
	seen, slots := b.view.Slots()
	if !seen {
		return
	}
	r := p.r
	bans := []OperatorBan{}
	var unknown []string
	ownSide := false
	for _, s := range slots {
		if !s.Banned() {
			continue
		}
		ban := OperatorBan{TeamIndex: s.List, Side: Defense, Slot: s.Slot, PortraitID: s.Portrait}
		if s.Attacker {
			ban.Side = Attack
		}
		if op, ok := OperatorByPortrait(s.Portrait); ok {
			ban.Operator = &op
		} else {
			unknown = append(unknown, fmt.Sprint(s.Portrait))
		}
		if role := r.Header.Teams[s.List].Role; role != "" && role == ban.Side {
			ownSide = true
		}
		bans = append(bans, ban)
	}
	r.bans, r.bansRead = bans, true
	if len(unknown) > 0 {
		r.Warnings = append(r.Warnings, ReadWarning{Listener: "bans", Count: 1,
			Error: "banned operator portrait not in the operator table: " + strings.Join(unknown, ", ")})
	}
	if ownSide {
		r.Warnings = append(r.Warnings, ReadWarning{Listener: "bans", Count: 1,
			Error: "the ban lists do not match the team roles: a team banned an operator of the side it plays"})
	}
}
