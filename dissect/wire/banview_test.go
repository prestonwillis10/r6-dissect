package wire_test

import (
	"encoding/binary"
	"reflect"
	"testing"

	wire "github.com/redraskal/r6-dissect/dissect/wire"
)

// The ban view model's field ids, spelled here independently of banview.go.
var (
	tBanList0    = fid("561e4c23")
	tBanList1    = fid("e6372c1e")
	tBanState    = fid("6039d5b5")
	tBanResult   = fid("323ddcaa")
	tBanOperator = fid("d7c5d02e")
	tBanAttacker = fid("b36f6a4a")
	tBanPortrait = fid("2113a479")
)

// Portrait ids of operators banned in the Y11 fixtures (the header's rolePortrait).
const (
	pKaid   = 161289666206
	pBandit = 27880706734
	pWamai  = 104189663764
	pMira   = 39149215469
	pYing   = 39149215505
	pSnake  = 433090053400
	pDeimos = 374667786359
	pBlitz  = 27880706745
	pGrim   = 374667788040
	pDokk   = 39149215649
)

func banHandle(n uint64) wire.Handle { return wire.HandleOf(n) }

func banListTok(list int, i uint32, target wire.Handle) wire.Token {
	f := tBanList0
	if list == 1 {
		f = tBanList1
	}
	return wire.Token{Op: wire.OpRefIndexed, Object: banHandle(1), Field: f, Index: i, HasIndex: true, Target: target}
}

func banU32Tok(obj wire.Handle, f wire.FieldID, v uint32) wire.Token {
	return wire.Token{Op: wire.OpValueNamed, Object: obj, Field: f, Value: binary.LittleEndian.AppendUint32(nil, v)}
}

func banOpRefTok(slot, op wire.Handle) wire.Token {
	return wire.Token{Op: wire.OpRefNamed, Object: slot, Field: tBanOperator, Target: op}
}

func banOperatorToks(op wire.Handle, attacker bool, portrait uint64) []wire.Token {
	a := []byte{0}
	if attacker {
		a[0] = 1
	}
	return []wire.Token{
		{Op: wire.OpValueNamed, Object: op, Field: tBanAttacker, Value: a},
		{Op: wire.OpValueNamed, Object: op, Field: tBanPortrait, Value: binary.LittleEndian.AppendUint64(nil, portrait)},
	}
}

// banSlotToks is one used slot: list reference, state, result, operator reference and the operator.
func banSlotToks(list int, i uint32, slot, op wire.Handle, state, result uint32, attacker bool, portrait uint64) []wire.Token {
	toks := []wire.Token{
		banListTok(list, i, slot),
		banU32Tok(slot, tBanState, state),
		banU32Tok(slot, tBanResult, result),
		banOpRefTok(slot, op),
	}
	return append(toks, banOperatorToks(op, attacker, portrait)...)
}

func observe(v *wire.BanView, tick uint32, prelude bool, toks []wire.Token) {
	for _, t := range toks {
		v.Observe(tick, prelude, t)
	}
}

func TestBanView_FullRound(t *testing.T) {
	want := []wire.BanSlot{
		{List: 0, Slot: 0, State: 3, Result: 1, Portrait: pKaid, AttackerSeen: true, Prelude: true},
		{List: 0, Slot: 1, State: 3, Result: 1, Portrait: pBandit, AttackerSeen: true, Prelude: true},
		{List: 0, Slot: 2, State: 3, Result: 1, Portrait: pWamai, AttackerSeen: true, Prelude: true},
		{List: 1, Slot: 0, State: 3, Result: 1, Portrait: pSnake, Attacker: true, AttackerSeen: true, Prelude: true},
		{List: 1, Slot: 1, State: 3, Result: 1, Portrait: pDeimos, Attacker: true, AttackerSeen: true, Prelude: true},
		{List: 1, Slot: 2, State: 3, Result: 1, Portrait: pBlitz, Attacker: true, AttackerSeen: true, Prelude: true},
	}
	v := wire.NewBanView()
	// List 1 first in the tokens: the result is still list-then-slot order.
	for i := len(want) - 1; i >= 0; i-- {
		w := want[i]
		slot, op := banHandle(uint64(100+10*w.List+w.Slot)), banHandle(uint64(200+10*w.List+w.Slot))
		observe(v, 0, true, banSlotToks(w.List, uint32(w.Slot), slot, op, 3, 1, w.Attacker, w.Portrait))
	}
	seen, got := v.Slots()
	if !seen || !reflect.DeepEqual(got, want) {
		t.Fatalf("seen %v, slots\n%+v\nwant\n%+v", seen, got, want)
	}
	for _, s := range got {
		if !s.Banned() {
			t.Errorf("%+v not banned", s)
		}
	}
}

func TestBanView_LaterWriteWins(t *testing.T) {
	v := wire.NewBanView()
	observe(v, 0, true, banSlotToks(0, 0, banHandle(10), banHandle(20), 3, 1, false, pKaid))
	// The stream re-points slot 0 to a new slot object with another operator.
	observe(v, 44, false, banSlotToks(0, 0, banHandle(11), banHandle(21), 3, 1, false, pBandit))
	if _, s := v.Slots(); len(s) != 1 || s[0].Portrait != pBandit || !s[0].Banned() || s[0].Tick != 44 {
		t.Fatalf("after tick 44: %+v, want the Bandit slot from tick 44", s)
	}
	// And overwrites the result of the new object.
	v.Observe(50, false, banU32Tok(banHandle(11), tBanResult, 2))
	_, s := v.Slots()
	if len(s) != 1 || s[0].Portrait != pBandit || s[0].Result != 2 || s[0].Prelude || s[0].Tick != 50 || s[0].Banned() {
		t.Errorf("slots = %+v, want Bandit, result 2, from tick 50, not banned", s)
	}
}

// TestBanView_PreludeThenStream: tokens fed as the wire pass feeds them, the prelude block first,
// then the stream; the stream's value is the one kept and the source is the stream's tick.
func TestBanView_PreludeThenStream(t *testing.T) {
	v := wire.NewBanView()
	observe(v, 0, true, banSlotToks(1, 2, banHandle(10), banHandle(20), 3, 1, true, pSnake))
	if _, s := v.Slots(); len(s) != 1 || !s[0].Prelude || s[0].Portrait != pSnake {
		t.Fatalf("after the prelude: %+v, want one slot from the prelude", s)
	}
	// A write to the operator object counts as a write to the slot.
	observe(v, 7, false, banOperatorToks(banHandle(20), true, pDeimos))
	if _, s := v.Slots(); s[0].Prelude || s[0].Tick != 7 || s[0].Portrait != pDeimos {
		t.Errorf("after tick 7: %+v, want Deimos from tick 7", s[0])
	}
}

func TestBanView_UsedWithoutOperator(t *testing.T) {
	v := wire.NewBanView()
	for i := uint32(0); i < 2; i++ {
		slot := banHandle(uint64(10 + i))
		v.Observe(44, false, banListTok(0, i, slot))
		v.Observe(44, false, banU32Tok(slot, tBanState, 3))
		v.Observe(44, false, banU32Tok(slot, tBanResult, 2))
	}
	seen, slots := v.Slots()
	if !seen || len(slots) != 2 {
		t.Fatalf("seen %v, %d slots, want true and 2: %+v", seen, len(slots), slots)
	}
	for _, s := range slots {
		if s.State != 3 || s.Result != 2 || s.Portrait != 0 || s.AttackerSeen || s.Tick != 44 || s.Banned() {
			t.Errorf("slot %+v, want state 3, result 2, no operator, tick 44, not banned", s)
		}
	}
}

// TestBanView_NullOperatorClears: a later null operator reference leaves the slot without an
// operator, so it is no longer a ban.
func TestBanView_NullOperatorClears(t *testing.T) {
	v := wire.NewBanView()
	observe(v, 0, true, banSlotToks(0, 0, banHandle(10), banHandle(20), 3, 1, false, pKaid))
	v.Observe(9, false, banOpRefTok(banHandle(10), wire.Handle{}))
	_, s := v.Slots()
	if len(s) != 1 || s[0].Portrait != 0 || s[0].AttackerSeen || s[0].Banned() || s[0].Tick != 9 {
		t.Errorf("slots = %+v, want slot 0 without an operator, from tick 9", s)
	}
}

func TestBanView_NoViewModel(t *testing.T) {
	v := wire.NewBanView()
	// Slot fields alone, without a list reference, are not the view model.
	v.Observe(0, true, banU32Tok(banHandle(10), tBanState, 3))
	v.Observe(0, true, banU32Tok(banHandle(10), tBanResult, 1))
	if seen, slots := v.Slots(); seen || len(slots) != 0 {
		t.Errorf("seen %v, slots %+v; want false and none", seen, slots)
	}
}

func TestBanView_IgnoredListTokens(t *testing.T) {
	v := wire.NewBanView()
	v.Observe(0, true, banListTok(0, 3, banHandle(10)))                                     // index 3
	v.Observe(0, true, banListTok(1, 0, wire.Handle{}))                                     // null target
	v.Observe(0, true, wire.Token{Op: wire.OpRef, Field: tBanList0, Target: banHandle(11)}) // no index
	v.Observe(0, true, wire.Token{Op: wire.OpValueIndexed, Field: tBanList0, Index: 0, HasIndex: true,
		Value: []byte{1, 2, 3, 4, 5, 6, 7, 8}}) // a value, not a reference
	if seen, slots := v.Slots(); seen || len(slots) != 0 {
		t.Errorf("seen %v, slots %+v; want false and none", seen, slots)
	}
}

func TestBanView_WrongLengthValuesIgnored(t *testing.T) {
	v := wire.NewBanView()
	observe(v, 0, true, banSlotToks(0, 0, banHandle(10), banHandle(20), 3, 1, false, pKaid))
	v.Observe(5, false, wire.Token{Op: wire.OpValueNamed, Object: banHandle(10), Field: tBanState, Value: []byte{0}})
	v.Observe(5, false, wire.Token{Op: wire.OpValueNamed, Object: banHandle(20), Field: tBanPortrait, Value: []byte{1, 2, 3, 4}})
	v.Observe(5, false, wire.Token{Op: wire.OpValueNamed, Object: banHandle(20), Field: tBanAttacker, Value: []byte{1, 0}})
	_, s := v.Slots()
	if s[0].State != 3 || s[0].Portrait != pKaid || s[0].Attacker || !s[0].Prelude {
		t.Errorf("slot %+v, want the prelude values unchanged", s[0])
	}
}

// TestBanView_Fixtures decodes the five Y11 fixtures as the wire pass does (HUD prelude block, then
// the stream) and checks each list's banned portraits, sides and source.
func TestBanView_Fixtures(t *testing.T) {
	type ban struct {
		portrait uint64
		attacker bool
	}
	cases := []struct {
		season, name string
		list0, list1 []ban
		slots        int  // slots a list reference named
		prelude      bool // the view model came in the prelude block
		tick         uint32
	}{
		{"Y11S2", "custom_early_plant.rec", []ban{{pKaid, false}, {pBandit, false}}, []ban{{pYing, true}, {pDeimos, true}}, 6, true, 0},
		{"Y11S2", "custom_solid_snake.rec", []ban{{pKaid, false}, {pBandit, false}}, []ban{{pYing, true}, {pDeimos, true}}, 6, true, 0},
		{"Y11S3", "custom_clubhouse_short.rec", []ban{{pSnake, true}, {pGrim, true}, {pDokk, true}}, []ban{{pKaid, false}, {pBandit, false}, {pMira, false}}, 6, true, 0},
		{"Y11S3", "custom_fortress_plant.rec", nil, nil, 6, false, 44},
		{"Y11S3", "custom_lair_plant_stop.rec", []ban{{pKaid, false}, {pBandit, false}, {pWamai, false}}, []ban{{pSnake, true}, {pDeimos, true}, {pBlitz, true}}, 6, false, 45},
	}
	for _, c := range cases {
		t.Run(c.season+"/"+c.name, func(t *testing.T) {
			b := decompress(t, fixture(t, c.season, c.name))
			pre, ok := wire.ParsePrelude(b)
			if !ok {
				t.Fatal("no prelude")
			}
			lay, err := wire.Walk(b)
			if err != nil {
				t.Fatal(err)
			}
			v := wire.NewBanView()
			if _, _, ok := wire.DecodePreludeTLV(b, pre, func(tok wire.Token) error { v.Observe(0, true, tok); return nil }); !ok {
				t.Fatal("no HUD prelude block")
			}
			if _, err := wire.DecodeTLV(b, lay, func(tick uint32, tok wire.Token) error { v.Observe(tick, false, tok); return nil }); err != nil {
				t.Fatal(err)
			}
			seen, slots := v.Slots()
			if !seen || len(slots) != c.slots {
				t.Fatalf("seen %v, %d slots, want true and %d", seen, len(slots), c.slots)
			}
			got := [2][]ban{}
			for _, s := range slots {
				if s.Prelude != c.prelude || (!c.prelude && s.Tick != c.tick) {
					t.Errorf("slot %+v: source, want prelude %v tick %d", s, c.prelude, c.tick)
				}
				if s.Banned() {
					got[s.List] = append(got[s.List], ban{s.Portrait, s.Attacker})
				}
			}
			if !reflect.DeepEqual(got[0], c.list0) || !reflect.DeepEqual(got[1], c.list1) {
				t.Errorf("bans %v / %v, want %v / %v", got[0], got[1], c.list0, c.list1)
			}
		})
	}
}
