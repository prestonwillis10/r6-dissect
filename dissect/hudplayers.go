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
	bound   map[wire.Handle]int    // handle → header index, ended bindings included
	order   [][]wire.Handle        // per header index, the handles bound to it in binding order
	dropped map[wire.Handle]bool   // handles given two accounts; never bound again
	endedAt map[wire.Handle]uint32 // bound handles given a second account in the stream → that write's tick

	boundFromPrelude int // players with a PlayerViewModel object bound when the prelude ended
}

// binding is a PlayerViewModel object's hold on a header player. A binding that a second account
// ended holds only the ticks before end: the write that ended it, and every later one, belong to no
// player.
type binding struct {
	obj    wire.Handle
	player int
	ended  bool
	end    uint32 // exclusive; set when ended
}

// covers reports whether a write at tick (0 in the prelude) belongs to the binding's player.
func (b binding) covers(tick uint32) bool { return !b.ended || tick < b.end }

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
		endedAt: map[wire.Handle]uint32{},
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
	h.bind(tick, t.Object, binary.LittleEndian.Uint64(t.Value))
}

// bind gives obj the account id at tick. A zero id is no account. A handle given a second, different
// account is never bound again, with one warning: a binding it had ends at that tick (see binding),
// and one ended in the prelude (tick 0), which holds no tick, is removed.
func (h *hudPlayers) bind(tick uint32, obj wire.Handle, id uint64) {
	if id == 0 || h.dropped[obj] {
		return
	}
	if prev, seen := h.account[obj]; seen {
		if prev != id {
			h.dropped[obj] = true
			if i, ok := h.bound[obj]; ok {
				if tick > 0 {
					h.endedAt[obj] = tick
				} else {
					delete(h.bound, obj)
					h.order[i] = slices.DeleteFunc(h.order[i], func(x wire.Handle) bool { return x == obj })
				}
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

// isPlayerObject reports whether obj is bound to a player now (its binding not ended) and has the
// PlayerViewModel class.
func (h *hudPlayers) isPlayerObject(obj wire.Handle) bool {
	_, ended := h.endedAt[obj]
	return !ended && h.isBoundViewModel(obj)
}

// isBoundViewModel reports whether obj has been bound to a player, ended or not, and has the
// PlayerViewModel class.
func (h *hudPlayers) isBoundViewModel(obj wire.Handle) bool {
	if _, ok := h.bound[obj]; !ok {
		return false
	}
	c, ok := h.g.Class(obj)
	return ok && c == wire.ClassPlayerViewModel
}

// bindings returns Header.Players[i]'s bindings for the trackers that read the round as a whole: every
// PlayerViewModel object whose binding a second account ended, in binding order, then the object
// playerObject returns. Without an ended binding that is playerObject's choice alone.
func (h *hudPlayers) bindings(i int) []binding {
	if i < 0 || i >= len(h.order) {
		return nil
	}
	var out []binding
	for _, obj := range h.order[i] {
		if end, ended := h.endedAt[obj]; ended && h.isBoundViewModel(obj) {
			out = append(out, binding{obj: obj, player: i, ended: true, end: end})
		}
	}
	if obj, ok := h.playerObject(i); ok {
		out = append(out, binding{obj: obj, player: i})
	}
	return out
}

// bindingOf returns the binding of obj when obj is a PlayerViewModel object bound to a player, now or
// until a second account ended it.
func (h *hudPlayers) bindingOf(obj wire.Handle) (binding, bool) {
	if !h.isBoundViewModel(obj) {
		return binding{}, false
	}
	end, ended := h.endedAt[obj]
	return binding{obj: obj, player: h.bound[obj], ended: ended, end: end}, true
}

// playerObject returns the first PlayerViewModel object bound now to Header.Players[i].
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

// playerOf returns the header index of the player obj belongs to now: obj's own when obj is a bound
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
