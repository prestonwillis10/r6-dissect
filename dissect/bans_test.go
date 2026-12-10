package dissect

import (
	"encoding/binary"
	"testing"

	"github.com/redraskal/r6-dissect/dissect/wire"
)

func banH(n uint64) wire.Handle { return wire.HandleOf(n) }

// banListTok is a reference from the HUD ban view model (object 1) to a slot object, at index i of
// team's list.
func banListTok(team int, i uint32, target wire.Handle) wire.Token {
	f := fieldTeam0Bans
	if team == 1 {
		f = fieldTeam1Bans
	}
	return wire.Token{Op: wire.OpRefIndexed, Object: banH(1), Field: f, Index: i, HasIndex: true, Target: target}
}

func banU32Tok(obj wire.Handle, f wire.FieldID, v uint32) wire.Token {
	b := make([]byte, 4)
	binary.LittleEndian.PutUint32(b, v)
	return wire.Token{Op: wire.OpValueNamed, Object: obj, Field: f, Value: b}
}

func banOpRefTok(slot, op wire.Handle) wire.Token {
	return wire.Token{Op: wire.OpRefNamed, Object: slot, Field: fieldBanOperator, Target: op}
}

func banOperatorToks(op wire.Handle, attacker bool, portrait uint64) []wire.Token {
	a := []byte{0}
	if attacker {
		a[0] = 1
	}
	p := make([]byte, 8)
	binary.LittleEndian.PutUint64(p, portrait)
	return []wire.Token{
		{Op: wire.OpValueNamed, Object: op, Field: fieldBanIsAttacker, Value: a},
		{Op: wire.OpValueNamed, Object: op, Field: fieldBanPortrait, Value: p},
	}
}

// banSlotToks is one used slot: list reference, state, result, operator reference and the operator.
func banSlotToks(team int, i uint32, slot, op wire.Handle, state, result uint32, attacker bool, portrait uint64) []wire.Token {
	toks := []wire.Token{
		banListTok(team, i, slot),
		banU32Tok(slot, fieldBanState, state),
		banU32Tok(slot, fieldBanResult, result),
		banOpRefTok(slot, op),
	}
	return append(toks, banOperatorToks(op, attacker, portrait)...)
}

func feedBans(bt *banTracker, tick uint32, prelude bool, toks []wire.Token) {
	for _, t := range toks {
		bt.hud(tick, prelude, t)
	}
}

const (
	portraitKaid   = 161289666206
	portraitBandit = 27880706734
	portraitWamai  = 104189663764
	portraitSnake  = 433090053400
	portraitDeimos = 374667786359
	portraitBlitz  = 27880706745
)

func TestBanTracker_FullRound(t *testing.T) {
	type want struct {
		team, slot int
		op         Operator
		attacker   bool
		portrait   uint64
	}
	wants := []want{
		{0, 0, Kaid, false, portraitKaid}, {0, 1, Bandit, false, portraitBandit}, {0, 2, Wamai, false, portraitWamai},
		{1, 0, SolidSnake, true, portraitSnake}, {1, 1, Deimos, true, portraitDeimos}, {1, 2, Blitz, true, portraitBlitz},
	}
	bt := makeBanTracker()
	// Team 1 first in the stream: the result is still team-then-slot order.
	for i := len(wants) - 1; i >= 0; i-- {
		w := wants[i]
		slot, op := banH(uint64(100+10*w.team+w.slot)), banH(uint64(200+10*w.team+w.slot))
		feedBans(bt, 0, true, banSlotToks(w.team, uint32(w.slot), slot, op, 3, 1, w.attacker, w.portrait))
	}
	seen, slots := bt.slots()
	if !seen {
		t.Fatal("view model not seen")
	}
	if len(slots) != 6 {
		t.Fatalf("got %d slots, want 6: %+v", len(slots), slots)
	}
	for i, w := range wants {
		s := slots[i]
		if s.Team != w.team || s.Slot != w.slot || s.State != 3 || s.Result != 1 || s.Portrait != w.portrait ||
			s.Attacker != w.attacker || !s.HasOperator || s.Operator != w.op || !s.Prelude || !s.Banned() {
			t.Errorf("slot %d = %+v, want %+v", i, s, w)
		}
	}
}

func TestBanTracker_LaterWriteWins(t *testing.T) {
	bt := makeBanTracker()
	feedBans(bt, 0, true, banSlotToks(0, 0, banH(10), banH(20), 3, 1, false, portraitKaid))
	// The stream re-points slot 0 to a new slot object with another operator.
	feedBans(bt, 44, false, banSlotToks(0, 0, banH(11), banH(21), 3, 1, false, portraitBandit))
	// And overwrites the result of the new object.
	bt.hud(50, false, banU32Tok(banH(11), fieldBanResult, 2))
	_, slots := bt.slots()
	if len(slots) != 1 {
		t.Fatalf("got %d slots, want 1: %+v", len(slots), slots)
	}
	s := slots[0]
	if s.Operator != Bandit || s.Result != 2 || s.Prelude || s.Tick != 50 || s.Banned() {
		t.Errorf("slot = %+v, want Bandit, result 2, from tick 50", s)
	}
}

func TestBanTracker_SourceIsLatestWrite(t *testing.T) {
	bt := makeBanTracker()
	feedBans(bt, 0, true, banSlotToks(1, 2, banH(10), banH(20), 3, 1, true, portraitSnake))
	_, slots := bt.slots()
	if len(slots) != 1 || !slots[0].Prelude {
		t.Fatalf("after the prelude: %+v, want one slot from the prelude", slots)
	}
	// A write to the operator object counts as a write to the slot.
	feedBans(bt, 7, false, banOperatorToks(banH(20), true, portraitDeimos))
	_, slots = bt.slots()
	if s := slots[0]; s.Prelude || s.Tick != 7 || s.Operator != Deimos {
		t.Errorf("after tick 7: %+v, want Deimos from tick 7", s)
	}
}

func TestBanTracker_UsedWithoutOperator(t *testing.T) {
	bt := makeBanTracker()
	for i := uint32(0); i < 2; i++ {
		slot := banH(uint64(10 + i))
		bt.hud(44, false, banListTok(0, i, slot))
		bt.hud(44, false, banU32Tok(slot, fieldBanState, 3))
		bt.hud(44, false, banU32Tok(slot, fieldBanResult, 2))
	}
	seen, slots := bt.slots()
	if !seen || len(slots) != 2 {
		t.Fatalf("seen %v, %d slots, want true and 2: %+v", seen, len(slots), slots)
	}
	for _, s := range slots {
		if s.State != 3 || s.Result != 2 || s.HasOperator || s.Portrait != 0 || s.Tick != 44 || s.Banned() {
			t.Errorf("slot %+v, want state 3, result 2, no operator, tick 44", s)
		}
	}
}

func TestBanTracker_NoViewModel(t *testing.T) {
	bt := makeBanTracker()
	// Slot fields alone, without a list reference, are not the view model.
	bt.hud(0, true, banU32Tok(banH(10), fieldBanState, 3))
	bt.hud(0, true, banU32Tok(banH(10), fieldBanResult, 1))
	if seen, slots := bt.slots(); seen || len(slots) != 0 {
		t.Errorf("seen %v, slots %+v; want false and none", seen, slots)
	}
}

func TestBanTracker_UnknownPortrait(t *testing.T) {
	bt := makeBanTracker()
	feedBans(bt, 0, true, banSlotToks(0, 1, banH(10), banH(20), 3, 1, true, 999))
	_, slots := bt.slots()
	if len(slots) != 1 {
		t.Fatalf("got %d slots, want 1", len(slots))
	}
	if s := slots[0]; s.Portrait != 999 || s.HasOperator || s.Operator != 0 || !s.Attacker || s.Slot != 1 || !s.Banned() {
		t.Errorf("slot %+v, want portrait 999 and no operator", s)
	}
}

func TestBanTracker_IgnoredListTokens(t *testing.T) {
	bt := makeBanTracker()
	bt.hud(0, true, banListTok(0, 3, banH(10)))                                          // index 3
	bt.hud(0, true, banListTok(1, 0, wire.Handle{}))                                     // null target
	bt.hud(0, true, wire.Token{Op: wire.OpRef, Field: fieldTeam0Bans, Target: banH(11)}) // no index
	bt.hud(0, true, wire.Token{Op: wire.OpValueIndexed, Field: fieldTeam0Bans, Index: 0, HasIndex: true,
		Value: []byte{1, 2, 3, 4, 5, 6, 7, 8}}) // a value, not a reference
	if seen, slots := bt.slots(); seen || len(slots) != 0 {
		t.Errorf("seen %v, slots %+v; want false and none", seen, slots)
	}
}

func TestBanTracker_WrongLengthValuesIgnored(t *testing.T) {
	bt := makeBanTracker()
	feedBans(bt, 0, true, banSlotToks(0, 0, banH(10), banH(20), 3, 1, false, portraitKaid))
	bt.hud(5, false, wire.Token{Op: wire.OpValueNamed, Object: banH(10), Field: fieldBanState, Value: []byte{0}})
	bt.hud(5, false, wire.Token{Op: wire.OpValueNamed, Object: banH(20), Field: fieldBanPortrait, Value: []byte{1, 2, 3, 4}})
	bt.hud(5, false, wire.Token{Op: wire.OpValueNamed, Object: banH(20), Field: fieldBanIsAttacker, Value: []byte{1, 0}})
	_, slots := bt.slots()
	if s := slots[0]; s.State != 3 || s.Operator != Kaid || s.Attacker || !s.Prelude {
		t.Errorf("slot %+v, want the prelude values unchanged", s)
	}
}
