package dissect

import (
	"fmt"
	"sort"

	wire "github.com/redraskal/r6-dissect/dissect/wire"
)

func init() { registerWireTracker(40, true, newCharacterTracker) }

// characterTracker links header players to the world entities they control, read from the
// Controller channel (wire.LinkControllers). It needs no HUD token; all its work is in finish.
type characterTracker struct{}

func newCharacterTracker(*wirePass) wireTracker { return &characterTracker{} }

func (*characterTracker) hud(uint32, bool, wire.Token) {}

// finish fills p.characters with every handle the Controller channel gives a header player, and,
// when the sidecar was built, adds one entity of kind "character" per handle, owned by that player,
// keeping the list sorted by id as buildEntities does (a stable sort, so entities already there keep
// their order relative to each other). A handle given to two players is left out and
// reported in one warning. A handle that is already an entity of the sidecar is not added again; it
// is reported in one warning.
func (*characterTracker) finish(p *wirePass) {
	players := p.r.Header.Players
	accounts := make([]uint64, len(players))
	for i, pl := range players {
		accounts[i] = pl.ID
	}
	link := wire.LinkControllers(p.r.b, p.layout, p.prelude, accounts)
	for h, i := range link.Characters {
		p.characters[h] = i
	}
	if n := len(link.Collisions); n > 0 {
		p.r.wirePassWarning(fmt.Sprintf("characters: %d handle(s) the Controller channel gives two players were left out", n))
	}
	if p.tl == nil || len(link.Characters) == 0 {
		return
	}
	have := make(map[string]bool, len(p.tl.Entities))
	for _, e := range p.tl.Entities {
		have[e.ID] = true
	}
	dup := 0
	for h, i := range link.Characters {
		id := h.String()
		if have[id] {
			dup++
			continue
		}
		p.tl.Entities = append(p.tl.Entities, TimelineEntity{ID: id, Kind: "character", Owner: players[i].Username, Status: "observed"})
	}
	if dup > 0 {
		p.r.wirePassWarning(fmt.Sprintf("characters: %d character handle(s) are already sidecar entities and were not added again", dup))
	}
	sort.SliceStable(p.tl.Entities, func(i, j int) bool { return p.tl.Entities[i].ID < p.tl.Entities[j].ID })
}
