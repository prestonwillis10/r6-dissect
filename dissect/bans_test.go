package dissect

import (
	"encoding/binary"
	"encoding/json"
	"strings"
	"testing"

	wire "github.com/redraskal/r6-dissect/dissect/wire"
)

// The ban view model's field ids in wire byte order (spec section 4.3).
var (
	tBanList     = [2]wire.FieldID{{0x56, 0x1e, 0x4c, 0x23}, {0xe6, 0x37, 0x2c, 0x1e}}
	tBanState    = wire.FieldID{0x60, 0x39, 0xd5, 0xb5}
	tBanResult   = wire.FieldID{0x32, 0x3d, 0xdc, 0xaa}
	tBanOperator = wire.FieldID{0xd7, 0xc5, 0xd0, 0x2e}
	tBanAttacker = wire.FieldID{0xb3, 0x6f, 0x6a, 0x4a}
	tBanPortrait = wire.FieldID{0x21, 0x13, 0xa4, 0x79}
)

const (
	portraitKaid   = 161289666206
	portraitBandit = 27880706734
	portraitWamai  = 104189663764
	portraitSnake  = 433090053400
	portraitDeimos = 374667786359
	portraitBlitz  = 27880706745
)

// banSlotToks is one slot of list team: list reference, state, result, operator reference and, when
// portrait is not 0, the operator object.
func banSlotToks(team int, i uint32, state, result uint32, attacker bool, portrait uint64) []wire.Token {
	slot, op := wire.HandleOf(uint64(100+10*team)+uint64(i)), wire.HandleOf(uint64(200+10*team)+uint64(i))
	u32 := func(f wire.FieldID, v uint32) wire.Token {
		return wire.Token{Op: wire.OpValueNamed, Object: slot, Field: f, Value: binary.LittleEndian.AppendUint32(nil, v)}
	}
	toks := []wire.Token{
		{Op: wire.OpRefIndexed, Object: wire.HandleOf(1), Field: tBanList[team], Index: i, HasIndex: true, Target: slot},
		u32(tBanState, state), u32(tBanResult, result),
	}
	if portrait == 0 {
		return toks
	}
	a := byte(0)
	if attacker {
		a = 1
	}
	return append(toks,
		wire.Token{Op: wire.OpRefNamed, Object: slot, Field: tBanOperator, Target: op},
		wire.Token{Op: wire.OpValueNamed, Object: op, Field: tBanAttacker, Value: []byte{a}},
		wire.Token{Op: wire.OpValueNamed, Object: op, Field: tBanPortrait, Value: binary.LittleEndian.AppendUint64(nil, portrait)},
	)
}

// runBans feeds toks to a new ban tracker of a round whose header team 0 plays role0, finishes it
// and returns the reader.
func runBans(role0 TeamRole, toks []wire.Token) *Reader {
	r := &Reader{}
	switch role0 {
	case Attack:
		r.Header.Teams[0].Role, r.Header.Teams[1].Role = Attack, Defense
	case Defense:
		r.Header.Teams[0].Role, r.Header.Teams[1].Role = Defense, Attack
	}
	p := &wirePass{r: r}
	bt := newBanTracker(p)
	for _, t := range toks {
		bt.hud(0, true, t)
	}
	bt.finish(p)
	return r
}

func banWarnings(r *Reader) []ReadWarning {
	var out []ReadWarning
	for _, w := range r.Warnings {
		if w.Listener == "bans" {
			out = append(out, w)
		}
	}
	return out
}

func TestBanTracker_FullRound(t *testing.T) {
	var toks []wire.Token
	// Team 1 first: the list is still team-then-slot order.
	toks = append(toks, banSlotToks(1, 0, 3, 1, true, portraitSnake)...)
	toks = append(toks, banSlotToks(1, 1, 3, 1, true, portraitDeimos)...)
	toks = append(toks, banSlotToks(1, 2, 3, 1, true, portraitBlitz)...)
	toks = append(toks, banSlotToks(0, 0, 3, 1, false, portraitKaid)...)
	toks = append(toks, banSlotToks(0, 1, 3, 1, false, portraitBandit)...)
	toks = append(toks, banSlotToks(0, 2, 3, 1, false, portraitWamai)...)
	r := runBans(Attack, toks)
	if !r.bansRead {
		t.Fatal("bansRead false")
	}
	want := []struct {
		team, slot int
		side       TeamRole
		op         Operator
		portrait   uint64
	}{
		{0, 0, Defense, Kaid, portraitKaid}, {0, 1, Defense, Bandit, portraitBandit}, {0, 2, Defense, Wamai, portraitWamai},
		{1, 0, Attack, SolidSnake, portraitSnake}, {1, 1, Attack, Deimos, portraitDeimos}, {1, 2, Attack, Blitz, portraitBlitz},
	}
	if len(r.bans) != len(want) {
		t.Fatalf("got %d bans, want %d: %+v", len(r.bans), len(want), r.bans)
	}
	for i, w := range want {
		b := r.bans[i]
		if b.TeamIndex != w.team || b.Slot != w.slot || b.Side != w.side || b.Operator == nil || *b.Operator != w.op || b.PortraitID != w.portrait {
			t.Errorf("ban %d = %+v, want %+v", i, b, w)
		}
	}
	if ws := banWarnings(r); len(ws) != 0 {
		t.Errorf("warnings %+v, want none", ws)
	}
	raw, err := json.Marshal(r.Output().Bans)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(string(raw), `[{"teamIndex":0,"side":"Defense","slot":0,"operator":{"name":"Kaid","id":`) {
		t.Errorf("json %s", raw)
	}
}

// TestBanTracker_UsedWithoutOperator: slots used with no pick (result 2) give "bans": [].
func TestBanTracker_UsedWithoutOperator(t *testing.T) {
	var toks []wire.Token
	for team := 0; team < 2; team++ {
		toks = append(toks, banSlotToks(team, 0, 3, 2, false, 0)...)
		toks = append(toks, banSlotToks(team, 1, 3, 2, false, 0)...)
		toks = append(toks, banSlotToks(team, 2, 0, 0, false, 0)...)
	}
	r := runBans(Attack, toks)
	if !r.bansRead || r.bans == nil || len(r.bans) != 0 {
		t.Fatalf("bansRead %v, bans %#v; want true and an empty, non-nil list", r.bansRead, r.bans)
	}
	out := r.Output()
	raw, err := json.Marshal(out)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(raw), `"bans":[]`) {
		t.Errorf("round JSON lacks \"bans\":[]: %s", raw)
	}
	if ws := banWarnings(r); len(ws) != 0 {
		t.Errorf("warnings %+v, want none", ws)
	}
}

// TestBanTracker_NoViewModel: no list reference leaves bansRead false and the key absent.
func TestBanTracker_NoViewModel(t *testing.T) {
	toks := banSlotToks(0, 0, 3, 1, false, portraitKaid)[1:] // everything but the list reference
	r := runBans(Attack, toks)
	if r.bansRead || r.bans != nil {
		t.Fatalf("bansRead %v, bans %+v; want false and nil", r.bansRead, r.bans)
	}
	raw, err := json.Marshal(r.Output())
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(raw), `"bans"`) {
		t.Errorf("round JSON has a bans key: %s", raw)
	}
	if ws := banWarnings(r); len(ws) != 0 {
		t.Errorf("warnings %+v, want none", ws)
	}
}

// TestBanTracker_UnknownPortrait: an operator newer than the table is listed by portrait only, and
// the round gets one warning naming the id.
func TestBanTracker_UnknownPortrait(t *testing.T) {
	toks := append(banSlotToks(0, 0, 3, 1, false, portraitKaid), banSlotToks(0, 1, 3, 1, false, 999)...)
	r := runBans(Attack, toks)
	if len(r.bans) != 2 {
		t.Fatalf("got %+v, want two bans", r.bans)
	}
	if b := r.bans[1]; b.Operator != nil || b.PortraitID != 999 || b.Side != Defense || b.Slot != 1 {
		t.Errorf("ban %+v, want portrait 999 without an operator", b)
	}
	ws := banWarnings(r)
	if len(ws) != 1 || !strings.Contains(ws[0].Error, "999") {
		t.Fatalf("warnings %+v, want one naming 999", ws)
	}
	raw, err := json.Marshal(r.bans[1])
	if err != nil {
		t.Fatal(err)
	}
	if string(raw) != `{"teamIndex":0,"side":"Defense","slot":1,"portraitID":999}` {
		t.Errorf("json %s", raw)
	}
}

// TestBanTracker_OwnSide: a ban on the side its own team plays is kept, not swapped, and the round
// gets one warning however many such bans there are.
func TestBanTracker_OwnSide(t *testing.T) {
	// Team 0 defends, yet its list holds defenders.
	toks := append(banSlotToks(0, 0, 3, 1, false, portraitKaid), banSlotToks(0, 1, 3, 1, false, portraitBandit)...)
	toks = append(toks, banSlotToks(1, 0, 3, 1, false, portraitWamai)...) // team 1 attacks: fine
	r := runBans(Defense, toks)
	if len(r.bans) != 3 || r.bans[0].TeamIndex != 0 || r.bans[0].Side != Defense || *r.bans[0].Operator != Kaid {
		t.Fatalf("bans %+v, want three, kept as read", r.bans)
	}
	ws := banWarnings(r)
	if len(ws) != 1 || !strings.Contains(ws[0].Error, "team roles") {
		t.Fatalf("warnings %+v, want one about the team roles", ws)
	}
	// The same lists with team 0 attacking match the roles: no warning.
	if ws := banWarnings(runBans(Attack, toks[:len(toks)-6])); len(ws) != 0 {
		t.Errorf("team 0 attacking: warnings %+v, want none", ws)
	}
}

// TestBanTracker_Registered: the tracker runs on a default read (not timeline-only), at order 30.
func TestBanTracker_Registered(t *testing.T) {
	for _, reg := range wireTrackers {
		if reg.order != 30 {
			continue
		}
		if reg.timelineOnly {
			t.Error("bans tracker is timeline-only")
		}
		if _, ok := reg.make(&wirePass{r: &Reader{}}).(*banTracker); !ok {
			t.Errorf("order 30 makes %T", reg.make(&wirePass{r: &Reader{}}))
		}
		return
	}
	t.Error("no tracker registered at order 30")
}
