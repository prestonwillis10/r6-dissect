package main

import (
	"encoding/binary"
	"encoding/hex"
	"flag"
	"fmt"
	"math"
	"strings"

	"github.com/redraskal/r6-dissect/dissect"
	"github.com/redraskal/r6-dissect/dissect/wire"
)

func init() {
	register("hud", (*lab).hud)
}

// hudLine is one write of the chosen field on an object that resolves to a header player.
type hudLine struct {
	Tick   uint32   `json:"tick"`   // 0 for the prelude
	Player string   `json:"player"` // P1..P10 by header order
	Object string   `json:"object"` // the object written, file byte order
	Value  string   `json:"value"`  // hex; a header username prints as that player's P label
	U32    *uint32  `json:"u32,omitempty"`
	F32    *float32 `json:"f32,omitempty"` // omitted when not finite
}

type hudSummary struct {
	Players          int `json:"players"`          // header players
	Bound            int `json:"bound"`            // players with a PlayerViewModel object at the end of the round
	BoundFromPrelude int `json:"boundFromPrelude"` // the same, when the prelude ended
	Writes           int `json:"writes"`           // value writes (of --field, when given) on objects that resolve to a player
}

// hud prints one line per write of --field (a wire.HUDNames name or 8 hex digits in wire order) on
// an HUD object that resolves to a header player; --summary prints one line of counts instead. The
// binding of objects to players is rebuilt here from wire.Graph with the rules of the dissect HUD
// players tracker, so the command cross-checks it: an 8-byte OnlinePlayerID binds its object to the
// one header player with that non-zero id, a handle given two accounts binds no one, the object must
// have the PlayerViewModel class, and any other object belongs to its nearest bound ancestor within
// 16 steps.
func (l *lab) hud(args []string) error {
	var fieldArg string
	var summary bool
	path, err := l.parse("hud", args, func(fs *flag.FlagSet) {
		fs.StringVar(&fieldArg, "field", "", "the field to print: a HUD name (Health, AmmoInWeapon, …) or 8 hex digits")
		fs.BoolVar(&summary, "summary", false, "print one line of counts instead of the writes")
	})
	if err != nil {
		return err
	}
	var field wire.FieldID
	hasField := fieldArg != ""
	if hasField {
		if field, err = parseHUDField(fieldArg); err != nil {
			return err
		}
	} else if !summary {
		return usageError("hud needs --field or --summary")
	}
	players, b, lay, err := loadHeaderLayout(path)
	if err != nil {
		return err
	}
	pre, _ := wire.ParsePrelude(b)
	hb := newHUDBinding(players)
	type write struct {
		tick uint32
		t    wire.Token
	}
	var writes []write
	observe := func(tick uint32, t wire.Token) {
		hb.add(tick, t)
		if t.Op.IsValue() && (!hasField || t.Field == field) {
			writes = append(writes, write{tick, t})
		}
	}
	if _, _, ok := wire.DecodePreludeTLV(b, pre, func(t wire.Token) error { observe(0, t); return nil }); !ok {
		return fmt.Errorf("%s: no HUD prelude block", path)
	}
	fromPrelude := hb.boundPlayers()
	if _, err := wire.DecodeTLV(b, lay, func(tick uint32, t wire.Token) error { observe(tick, t); return nil }); err != nil {
		return err
	}

	labels := map[string]string{}
	for i, p := range players {
		if p.Username != "" {
			labels[p.Username] = fmt.Sprintf("P%d", i+1)
		}
	}
	s := hudSummary{Players: len(players), Bound: hb.boundPlayers(), BoundFromPrelude: fromPrelude}
	for _, w := range writes {
		i, ok := hb.playerOf(w.t.Object)
		if !ok {
			continue
		}
		s.Writes++
		if summary {
			continue
		}
		ln := hudLine{Tick: w.tick, Player: fmt.Sprintf("P%d", i+1), Object: w.t.Object.String(), Value: hex.EncodeToString(w.t.Value)}
		if label, isName := labels[string(w.t.Value)]; isName {
			ln.Value = label
		} else if u, ok := w.t.Uint32(); ok {
			ln.U32 = &u
			if f := math.Float32frombits(u); !math.IsNaN(float64(f)) && !math.IsInf(float64(f), 0) {
				ln.F32 = &f
			}
		}
		if err := l.emit(ln); err != nil {
			return err
		}
	}
	if summary {
		return l.emit(s)
	}
	return nil
}

// parseHUDField reads a wire.HUDNames field name or 8 hex digits in wire order.
func parseHUDField(s string) (wire.FieldID, error) {
	if n, ok := wire.HUDNameByName(s); ok {
		if n.Class {
			return wire.FieldID{}, usageError(s + " is a class, not a field")
		}
		return wire.FieldID(n.ID), nil
	}
	var f wire.FieldID
	raw, err := hex.DecodeString(strings.TrimPrefix(strings.ToLower(s), "0x"))
	if err != nil || len(raw) != len(f) {
		return f, usageError("--field " + s + ": not a HUD name nor 8 hex digits")
	}
	copy(f[:], raw)
	return f, nil
}

// hudBinding binds HUD objects to header players (see hud).
type hudBinding struct {
	g       *wire.Graph
	index   map[uint64]int
	account map[wire.Handle]uint64
	bound   map[wire.Handle]int
	dropped map[wire.Handle]bool
}

func newHUDBinding(players []dissect.Player) *hudBinding {
	hb := &hudBinding{g: wire.NewGraph(), index: map[uint64]int{}, account: map[wire.Handle]uint64{},
		bound: map[wire.Handle]int{}, dropped: map[wire.Handle]bool{}}
	held := map[uint64]int{}
	for _, p := range players {
		held[p.ID]++
	}
	for i, p := range players {
		if p.ID != 0 && held[p.ID] == 1 {
			hb.index[p.ID] = i
		}
	}
	return hb
}

func (hb *hudBinding) add(tick uint32, t wire.Token) {
	hb.g.Add(tick, t)
	if !t.Op.IsValue() || t.Field != wire.FieldOnlinePlayerID || len(t.Value) != 8 {
		return
	}
	id := binary.LittleEndian.Uint64(t.Value)
	if id == 0 || hb.dropped[t.Object] {
		return
	}
	if prev, seen := hb.account[t.Object]; seen {
		if prev != id {
			hb.dropped[t.Object] = true
			delete(hb.bound, t.Object)
		}
		return
	}
	hb.account[t.Object] = id
	if i, ok := hb.index[id]; ok {
		hb.bound[t.Object] = i
	}
}

func (hb *hudBinding) isPlayerObject(h wire.Handle) bool {
	if _, ok := hb.bound[h]; !ok {
		return false
	}
	c, ok := hb.g.Class(h)
	return ok && c == wire.ClassPlayerViewModel
}

func (hb *hudBinding) playerOf(h wire.Handle) (int, bool) {
	if !hb.isPlayerObject(h) {
		var ok bool
		if h, ok = hb.g.Ancestor(h, hb.isPlayerObject); !ok {
			return 0, false
		}
	}
	return hb.bound[h], true
}

// boundPlayers counts the players with at least one PlayerViewModel object bound.
func (hb *hudBinding) boundPlayers() int {
	has := map[int]bool{}
	for h, i := range hb.bound {
		if hb.isPlayerObject(h) {
			has[i] = true
		}
	}
	return len(has)
}
