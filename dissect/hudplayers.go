package dissect

import (
	"encoding/binary"
	"fmt"
	"slices"

	wire "github.com/redraskal/r6-dissect/dissect/wire"
)

func init() { registerWireTracker(15, false, newHUDPlayers) }

// hudPlayers binds HUD objects to header players. A PlayerViewModel object (class
// wire.ClassPlayerViewModel) carries its player's account id in wire.FieldOnlinePlayerID, equal to
// Header.Players[i].ID; any other HUD object belongs to the player of its nearest bound ancestor.
// It keeps its own graph of every HUD reference, prelude included, because the clock tracker's graph
// exists only when the timeline is on. Off (p.players nil) before Y11S2.
type hudPlayers struct {
	r       *Reader
	g       *wire.Graph
	index   map[uint64]int         // account → header index, for ids held by exactly one header player
	account map[wire.Handle]uint64 // the account each handle was given first (any non-zero id)
	bound   map[wire.Handle]int    // handle → header index
	order   [][]wire.Handle        // per header index, the handles bound to it in binding order
	dropped map[wire.Handle]bool   // handles given two accounts; never bound again

	boundFromPrelude int // players with a PlayerViewModel object bound when the prelude ended
}

// inertTracker is the tracker of a pass a tracker does not apply to.
type inertTracker struct{}

func (inertTracker) hud(uint32, bool, wire.Token) {}
func (inertTracker) finish(*wirePass)             {}

func newHUDPlayers(p *wirePass) wireTracker {
	if p.r.Header.CodeVersion < Y11S2 {
		return inertTracker{}
	}
	players := p.r.Header.Players
	h := &hudPlayers{
		r:       p.r,
		g:       wire.NewGraph(),
		index:   map[uint64]int{},
		account: map[wire.Handle]uint64{},
		bound:   map[wire.Handle]int{},
		order:   make([][]wire.Handle, len(players)),
		dropped: map[wire.Handle]bool{},
	}
	held := map[uint64]int{}
	for _, pl := range players {
		held[pl.ID]++
	}
	for i, pl := range players {
		if pl.ID != 0 && held[pl.ID] == 1 {
			h.index[pl.ID] = i
		}
	}
	p.players = h
	return h
}

func (h *hudPlayers) hud(tick uint32, _ bool, t wire.Token) {
	h.g.Add(tick, t)
	if !t.Op.IsValue() || t.Field != wire.FieldOnlinePlayerID || len(t.Value) != 8 {
		return
	}
	h.bind(t.Object, binary.LittleEndian.Uint64(t.Value))
}

// bind gives obj the account id. A zero id is no account. A handle given a second, different
// account is unbound for good, with one warning.
func (h *hudPlayers) bind(obj wire.Handle, id uint64) {
	if id == 0 || h.dropped[obj] {
		return
	}
	if prev, seen := h.account[obj]; seen {
		if prev != id {
			h.dropped[obj] = true
			if i, ok := h.bound[obj]; ok {
				delete(h.bound, obj)
				h.order[i] = slices.DeleteFunc(h.order[i], func(x wire.Handle) bool { return x == obj })
			}
			h.r.wirePassWarning(fmt.Sprintf("hud players: HUD object %s carries two accounts and is bound to no player", obj))
		}
		return
	}
	h.account[obj] = id
	if i, ok := h.index[id]; ok {
		h.bound[obj] = i
		h.order[i] = append(h.order[i], obj)
	}
}

func (h *hudPlayers) preludeDone(*wirePass) {
	for i := range h.order {
		if _, ok := h.playerObject(i); ok {
			h.boundFromPrelude++
		}
	}
}

func (h *hudPlayers) finish(*wirePass) {}

// graph returns every HUD reference seen so far, prelude included.
func (h *hudPlayers) graph() *wire.Graph { return h.g }

// isPlayerObject reports whether obj is bound to a player and has the PlayerViewModel class.
func (h *hudPlayers) isPlayerObject(obj wire.Handle) bool {
	if _, ok := h.bound[obj]; !ok {
		return false
	}
	c, ok := h.g.Class(obj)
	return ok && c == wire.ClassPlayerViewModel
}

// playerObject returns the first PlayerViewModel object bound to Header.Players[i].
func (h *hudPlayers) playerObject(i int) (wire.Handle, bool) {
	if i < 0 || i >= len(h.order) {
		return wire.Handle{}, false
	}
	for _, obj := range h.order[i] {
		if h.isPlayerObject(obj) {
			return obj, true
		}
	}
	return wire.Handle{}, false
}

// playerOf returns the header index of the player obj belongs to: obj's own when obj is a bound
// PlayerViewModel object, else that of its nearest such ancestor within 16 steps.
func (h *hudPlayers) playerOf(obj wire.Handle) (int, bool) {
	if !h.isPlayerObject(obj) {
		var ok bool
		if obj, ok = h.g.Ancestor(obj, h.isPlayerObject); !ok {
			return 0, false
		}
	}
	return h.bound[obj], true
}
