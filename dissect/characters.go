package dissect

import (
	"fmt"
	"sort"

	wire "github.com/redraskal/r6-dissect/dissect/wire"
)

func init() { registerWireTracker(40, false, newCharacterTracker) }

// characterTracker links header players to the world entities they control, read from the
// Controller channel (wire.LinkControllers). It needs no HUD token. The link is made when the
// tracker is constructed, so that every later tracker (order above 40) can read p.characters in its
// constructor, hud and entity; finish adds the sidecar entities and the warnings.
type characterTracker struct {
	link   wire.ControllerLink
	linked bool // false when the link panicked
}

// linkControllers is wire.LinkControllers; tests replace it.
var linkControllers = wire.LinkControllers

// newCharacterTracker fills p.characters with every handle the Controller channel gives a header
// player. Header.Players is complete here: the wire pass runs after the whole legacy read. A panic
// inside the link loses only the link: p.characters stays empty, one warning is recorded, and finish
// adds nothing. The tracker also diagnoses unrecognised layouts on reads without a timeline.
func newCharacterTracker(p *wirePass) wireTracker {
	t := &characterTracker{}
	if p.r.Header.CodeVersion >= Y11S2 {
		t.linkFrom(p)
	}
	return t
}

func (t *characterTracker) linkFrom(p *wirePass) {
	defer func() {
		if rec := recover(); rec != nil {
			t.link, t.linked = wire.ControllerLink{}, false
			clear(p.characters)
			p.r.wirePassWarning("characters: link failed, no player is tied to a character")
		}
	}()
	players := p.r.Header.Players
	accounts := make([]uint64, len(players))
	for i, pl := range players {
		accounts[i] = pl.ID
	}
	t.link = linkControllers(p.r.b, p.layout, p.prelude, accounts)
	for h, i := range t.link.Characters {
		p.characters[h] = i
	}
	t.linked = true
}

func (*characterTracker) hud(uint32, bool, wire.Token) {}

// finish, when the sidecar was built, adds one entity of kind "character" per linked handle, owned
// by that player, keeping the list sorted by id as buildEntities does (a stable sort, so entities
// already there keep their order relative to each other). A handle given to two players was left
// out and is reported in one warning. A handle that is already an entity of the sidecar is not added
// again; it is reported in one warning.
func (t *characterTracker) finish(p *wirePass) {
	if !t.linked {
		return
	}
	link := t.link
	if !link.Detected && link.Entries > 0 {
		p.r.wirePassWarning("characters: unrecognised Controller layout, no player is tied to a character")
	}
	if p.tl == nil && !p.r.timelineEnabled {
		return
	}
	if n := len(link.Collisions); n > 0 {
		p.r.wirePassWarning(fmt.Sprintf("characters: %d handle(s) the Controller channel gives two players were left out", n))
	}
	if p.tl == nil || len(link.Characters) == 0 {
		return
	}
	players := p.r.Header.Players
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
