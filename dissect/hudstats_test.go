package dissect

import (
	"encoding/binary"
	"fmt"
	"reflect"
	"slices"
	"strings"
	"testing"

	wire "github.com/redraskal/r6-dissect/dissect/wire"
)

// sw is a stream write, pw a prelude write.
func sw(tick, v uint32) hudWrite { return hudWrite{Tick: tick, Value: v} }
func pw(v uint32) hudWrite       { return hudWrite{Prelude: true, Value: v} }

func TestCountShots(t *testing.T) {
	cases := []struct {
		name         string
		mag, magSize []hudWrite
		shots, large int
	}{
		{"falls of 1, 2 and 5, then a refill", []hudWrite{sw(1, 30), sw(2, 29), sw(3, 27), sw(4, 22), sw(5, 30)}, nil, 8, 0},
		{"a fall over 5 is no shot", []hudWrite{sw(1, 30), sw(2, 20)}, nil, 0, 1},
		{"down and up in one tick is a reset", []hudWrite{sw(5, 30), sw(5, 0), sw(5, 30)}, nil, 0, 0},
		{"a fall undone by a rise in its tick is a reset", []hudWrite{sw(1, 30), sw(2, 29), sw(2, 30)}, nil, 0, 0},
		{"a MagazineSize write in the tick is a swap", []hudWrite{sw(1, 30), sw(2, 29)}, []hudWrite{sw(2, 30)}, 0, 0},
		{"a MagazineSize write in another tick excuses nothing", []hudWrite{sw(1, 30), sw(2, 29)}, []hudWrite{sw(1, 30), pw(30)}, 1, 0},
		{"the first stream write is a baseline", []hudWrite{pw(30), sw(7, 5)}, nil, 0, 0},
		{"two shots in one tick", []hudWrite{sw(1, 30), sw(2, 29), sw(2, 28)}, nil, 2, 0},
		{"no writes", nil, nil, 0, 0},
	}
	for _, c := range cases {
		shots, large := countShots(c.mag, c.magSize)
		if shots != c.shots || large != c.large {
			t.Errorf("%s: %d shots, %d large; want %d and %d", c.name, shots, large, c.shots, c.large)
		}
	}
}

func TestCountReloads(t *testing.T) {
	cases := []struct {
		name string
		w    []hudWrite
		want int
	}{
		{"0, 1, 1, 0, 1", []hudWrite{sw(1, 0), sw(2, 1), sw(3, 1), sw(4, 0), sw(5, 1)}, 2},
		{"a reload already running in the prelude", []hudWrite{pw(1), sw(2, 1)}, 0},
		{"a lone stream 1", []hudWrite{sw(2, 1)}, 1},
		{"a prelude 1 alone is no reload", []hudWrite{pw(1)}, 0},
		{"a prelude 0 then a stream 1", []hudWrite{pw(0), sw(2, 1)}, 1},
	}
	for _, c := range cases {
		if got := countReloads(c.w); got != c.want {
			t.Errorf("%s: %d reloads, want %d", c.name, got, c.want)
		}
	}
}

func TestCountGadgetUses(t *testing.T) {
	const action = 100
	cases := []struct {
		name string
		w    []hudWrite
		want int
	}{
		{"prep falls do not count; action falls do", []hudWrite{sw(10, 3), sw(20, 2), sw(100, 1), sw(110, 0), sw(120, 1), sw(130, 0)}, 3},
		{"a recharge is no use and takes none back", []hudWrite{sw(110, 2), sw(120, 1), sw(130, 2), sw(140, 1), sw(150, 0)}, 3},
		{"the first write is a baseline", []hudWrite{sw(110, 1)}, 0},
		{"a prelude value is a baseline", []hudWrite{pw(2), sw(110, 1)}, 1},
		{"a fall of two is one use", []hudWrite{sw(110, 2), sw(120, 0)}, 1},
	}
	for _, c := range cases {
		if got := countGadgetUses(c.w, action); got != c.want {
			t.Errorf("%s: %d uses, want %d", c.name, got, c.want)
		}
	}
}

// classShellLifeViewModel is the class of a PlayerLifeVM target that is not a player's life.
var classShellLifeViewModel = wire.ClassID{0x44, 0x1e, 0xed, 0xa2}

func TestHUDResolve(t *testing.T) {
	p := hudPass(Y11S2, 101, 102)
	hp := newHUDPlayers(p)
	tr := newHUDStatsTracker(p).(*hudStatsTracker)
	feed := func(tick uint32, tk wire.Token) {
		hp.hud(tick, tick == 0, tk)
		tr.hud(tick, tick == 0, tk)
	}
	pl, pl2, unbound := hnd(1), hnd(2), hnd(3)
	life1, life2, shell, unboundLife := hnd(10), hnd(11), hnd(12), hnd(13)
	loadout, ability, abilityAmmo, gadget := hnd(20), hnd(21), hnd(22), hnd(23)
	oldPrimary, oldAmmo, primary, altAmmo := hnd(30), hnd(31), hnd(32), hnd(33)
	for i, o := range []wire.Handle{pl, pl2, unbound} {
		feed(0, refTok(testRoot, testField, o, wire.ClassPlayerViewModel))
		feed(0, accountTok(o, []uint64{101, 102, 999}[i]))
	}
	feed(0, refTok(pl, wire.FieldPlayerLifeVM, life1, wire.ClassPlayerLifeViewModel)) // the previous round's
	feed(0, refTok(pl, wire.FieldPlayerLifeVM, life2, wire.ClassPlayerLifeViewModel))
	feed(0, refTok(pl2, wire.FieldPlayerLifeVM, shell, classShellLifeViewModel))
	feed(0, refTok(unbound, wire.FieldPlayerLifeVM, unboundLife, wire.ClassPlayerLifeViewModel))
	// The previous round's loadout: each reference below it stays its owner's last, but the loadout
	// itself is replaced in the prelude, so nothing under it is held at any tick.
	prevLoadout, prevWeapon, prevAmmo := hnd(50), hnd(51), hnd(52)
	feed(0, refTok(pl, wire.FieldPlayerLoadoutVM, prevLoadout, testClass))
	feed(0, refTok(prevLoadout, wire.FieldPrimaryWeaponVM, prevWeapon, classWeaponViewModel))
	feed(0, refTok(prevWeapon, wire.FieldPrimaryAmmoVM, prevAmmo, wire.ClassWeaponAmmoViewModel))
	feed(0, refTok(pl, wire.FieldPlayerLoadoutVM, loadout, testClass))
	feed(0, refTok(loadout, wire.FieldOperatorAbilityVM, ability, classWeaponViewModel))
	feed(0, refTok(loadout, wire.FieldSecondaryGadgetVM, gadget, classGadgetViewModel))
	feed(0, refTok(loadout, wire.FieldPrimaryWeaponVM, oldPrimary, classWeaponViewModel))
	feed(5, refTok(oldPrimary, wire.FieldPrimaryAmmoVM, oldAmmo, wire.ClassWeaponAmmoViewModel))
	feed(6, refTok(ability, wire.FieldPrimaryAmmoVM, abilityAmmo, wire.ClassWeaponAmmoViewModel))
	feed(7, refTok(loadout, wire.FieldPrimaryWeaponVM, primary, classWeaponViewModel)) // an operator swap
	feed(8, refTok(primary, fieldAltAmmoVM, altAmmo, wire.ClassWeaponAmmoViewModel))
	// P2: an ability gadget fired through the primary's alternate ammunition references that object
	// last, as its own PrimaryAmmoVM.
	loadout2, primary2, abilityGadget2, shared := hnd(40), hnd(41), hnd(42), hnd(43)
	feed(0, refTok(pl2, wire.FieldPlayerLoadoutVM, loadout2, testClass))
	feed(0, refTok(loadout2, wire.FieldPrimaryWeaponVM, primary2, classWeaponViewModel))
	feed(0, refTok(loadout2, wire.FieldOperatorAbilityVM, abilityGadget2, classGadgetViewModel))
	feed(8, refTok(primary2, fieldAltAmmoVM, shared, wire.ClassWeaponAmmoViewModel))
	feed(8, refTok(abilityGadget2, wire.FieldPrimaryAmmoVM, shared, wire.ClassWeaponAmmoViewModel))
	for _, o := range []wire.Handle{life1, life2, shell, unboundLife} {
		feed(9, u32Tok(o, wire.FieldHealth, 100))
	}
	for _, o := range []wire.Handle{abilityAmmo, oldAmmo, altAmmo, shared, prevAmmo} {
		feed(9, u32Tok(o, wire.FieldAmmoInWeapon, 3))
	}
	feed(9, valTok(ability, wire.FieldIsReloading, []byte{1}))
	feed(9, u32Tok(gadget, wire.FieldAmmo, 2))

	got := tr.resolve(p.players.graph())
	want := map[wire.Handle]hudOwner{
		life2:       {Player: 0, Slot: slotNone},
		abilityAmmo: {Player: 0, Slot: slotAbility},
		ability:     {Player: 0, Slot: slotAbility},
		gadget:      {Player: 0, Slot: slotSecondaryGadget},
		altAmmo:     {Player: 0, Slot: slotPrimary},
		shared:      {Player: 1, Slot: slotAbility},
	}
	for h, w := range want {
		if g, ok := got[h]; !ok || g.Player != w.Player || g.Slot != w.Slot || g.Via.ended {
			t.Errorf("%s resolves to %+v, %v; want %+v", h, g, ok, w)
		}
	}
	for _, h := range []wire.Handle{life1, shell, unboundLife, oldAmmo, prevAmmo} {
		if g, ok := got[h]; ok {
			t.Errorf("%s resolves to %+v; want nothing", h, g)
		}
	}
	if len(got) != len(want) {
		t.Errorf("%d objects resolve, want %d: %+v", len(got), len(want), got)
	}

	// P1's primary weapon, its ammunition, its secondary gadget and its life are given new objects in
	// the action phase, as a Skopós player's are. What the first objects carried before that tick
	// stays P1's; what they carry in it and after belongs to no one.
	t.Run("objects replaced mid-stream", func(t *testing.T) {
		const swap = 300
		s := newHUDRound()
		pl, loadout := hnd(100), hnd(101)
		weapon, ammo, gadget, life := hnd(910), hnd(911), hnd(912), hnd(913)
		for _, l := range s.life {
			s.u32(0, l, wire.FieldHealth, 100)
			s.u32(0, l, wire.FieldMaxHealth, 100)
			s.u32(0, l, wire.FieldPlayerLifeState, 0)
		}
		s.run(func() {
			for k, v := range []uint32{30, 29, 27} { // 3 shots from the first ammunition object
				s.u32(uint32(200+k), s.ammo[0], wire.FieldAmmoInWeapon, v)
			}
			s.feed(210, valTok(s.weapon[0], wire.FieldIsReloading, []byte{1})) // 1 reload
			s.u32(220, s.gadget[0], wire.FieldAmmo, 2)
			s.u32(221, s.gadget[0], wire.FieldAmmo, 1) // 1 use
			s.feed(230, valTok(s.life[0], wire.FieldDamageTakenEvent, []byte{1}))
			s.u32(230, s.life[0], wire.FieldHealth, 80)

			s.feed(swap, refTok(loadout, wire.FieldPrimaryWeaponVM, weapon, classWeaponViewModel))
			s.feed(swap, refTok(weapon, wire.FieldPrimaryAmmoVM, ammo, wire.ClassWeaponAmmoViewModel))
			s.feed(swap, refTok(loadout, wire.FieldSecondaryGadgetVM, gadget, classGadgetViewModel))
			s.feed(swap, refTok(pl, wire.FieldPlayerLifeVM, life, wire.ClassPlayerLifeViewModel))
			s.u32(swap, life, wire.FieldHealth, 100)
			s.u32(swap, life, wire.FieldMaxHealth, 100)
			s.u32(swap, life, wire.FieldPlayerLifeState, 0)

			// No one's: the first objects in the replacement's tick and after.
			s.u32(swap, s.ammo[0], wire.FieldAmmoInWeapon, 26)
			s.u32(swap+5, s.ammo[0], wire.FieldAmmoInWeapon, 25)
			s.feed(swap+5, valTok(s.weapon[0], wire.FieldIsReloading, []byte{0}))
			s.feed(swap+6, valTok(s.weapon[0], wire.FieldIsReloading, []byte{1}))
			s.u32(swap+5, s.gadget[0], wire.FieldAmmo, 0)
			s.feed(swap+5, valTok(s.life[0], wire.FieldDamageTakenEvent, []byte{1}))
			s.u32(swap+5, s.life[0], wire.FieldHealth, 0)

			for k, v := range []uint32{20, 19, 17} { // 3 shots from the new ammunition object
				s.u32(uint32(swap+10+k), ammo, wire.FieldAmmoInWeapon, v)
			}
			s.feed(swap+20, valTok(weapon, wire.FieldIsReloading, []byte{1})) // 1 reload
			s.u32(swap+30, gadget, wire.FieldAmmo, 3)
			s.u32(swap+31, gadget, wire.FieldAmmo, 2) // 1 use
			s.feed(swap+40, valTok(life, wire.FieldDamageTakenEvent, []byte{1}))
			s.u32(swap+40, life, wire.FieldHealth, 60)
		})
		want := []*PlayerHUDStats{
			{ShotsFired: 6, ShotsPrimary: 6, Reloads: 2, GadgetsUsed: 2, HitsTaken: 2},
			{},
		}
		for i, w := range want {
			if got := s.p.r.Header.Players[i].hud; !reflect.DeepEqual(got, w) {
				t.Errorf("player %d: hud %+v, want %+v", i, got, w)
			}
		}
		var got []string
		if s.p.tl.Health != nil {
			for _, x := range s.p.tl.Health.Samples {
				if x.Player == "P1" {
					got = append(got, fmt.Sprintf("%d %d %s", x.Tick, x.Health, x.State))
				}
			}
		}
		if want := []string{"100 100 alive", "230 80 alive", "300 100 alive", "340 60 alive"}; !slices.Equal(got, want) {
			t.Errorf("P1 samples\n got %q\nwant %q", got, want)
		}
	})
}

// TestHUDStats_SecondAccount: when P1's PlayerViewModel object is given a second account in the
// action phase, P1 keeps the row and the health samples of the writes before that tick; the writes in
// that tick and after belong to no one. P2 is untouched.
func TestHUDStats_SecondAccount(t *testing.T) {
	const conflict = 300
	s := newHUDRound()
	for _, l := range s.life {
		s.u32(0, l, wire.FieldHealth, 100)
		s.u32(0, l, wire.FieldMaxHealth, 100)
		s.u32(0, l, wire.FieldPlayerLifeState, 0)
	}
	s.run(func() {
		for k, v := range []uint32{30, 29, 28} { // 2 shots before the second account
			s.u32(uint32(200+k), s.ammo[0], wire.FieldAmmoInWeapon, v)
		}
		s.u32(250, s.gadget[0], wire.FieldAmmo, 2)
		s.u32(251, s.gadget[0], wire.FieldAmmo, 1) // 1 use before it
		s.u32(conflict-1, s.life[0], wire.FieldHealth, 80)
		// In the second account's tick but written before it: no one's.
		s.u32(conflict, s.life[0], wire.FieldHealth, 70)
		s.u32(conflict, s.ammo[0], wire.FieldAmmoInWeapon, 26)
		s.feed(conflict, accountTok(hnd(100), 999))
		for k, v := range []uint32{25, 24} {
			s.u32(uint32(conflict+10+k), s.ammo[0], wire.FieldAmmoInWeapon, v)
		}
		s.u32(conflict+20, s.gadget[0], wire.FieldAmmo, 0)
		s.feed(conflict+30, valTok(s.life[0], wire.FieldDamageTakenEvent, []byte{1}))
		s.u32(conflict+30, s.life[0], wire.FieldHealth, 0)
		s.u32(conflict+30, s.life[0], wire.FieldPlayerLifeState, 4)
		s.u32(conflict+40, s.life[1], wire.FieldHealth, 60)
	})
	want := []*PlayerHUDStats{
		{ShotsFired: 2, ShotsPrimary: 2, GadgetsUsed: 1},
		{},
	}
	for i, w := range want {
		if got := s.p.r.Header.Players[i].hud; !reflect.DeepEqual(got, w) {
			t.Errorf("player %d: hud %+v, want %+v", i, got, w)
		}
	}
	var got []string
	if s.p.tl.Health != nil {
		for _, x := range s.p.tl.Health.Samples {
			got = append(got, fmt.Sprintf("%s %d %d %s", x.Player, x.Tick, x.Health, x.State))
		}
	}
	wantSamples := []string{"P1 100 100 alive", "P2 100 100 alive", "P1 299 80 alive", "P2 340 60 alive"}
	if !slices.Equal(got, wantSamples) {
		t.Errorf("samples\n got %q\nwant %q", got, wantSamples)
	}
	warned := 0
	for _, w := range s.p.r.Warnings {
		if strings.Contains(w.Error, "two accounts") {
			warned++
		}
	}
	if warned != 1 {
		t.Errorf("warnings %+v, want one about two accounts", s.p.r.Warnings)
	}
}

// TestHUDStats_SecondAccountThenNewObject: P1's first object is given a second account, then a new
// PlayerViewModel object is bound to P1. P1's row and samples hold the first object's writes before
// the second account and every write of the new object.
func TestHUDStats_SecondAccountThenNewObject(t *testing.T) {
	const conflict, rebound = 300, 350
	s := newHUDRound()
	for _, l := range s.life {
		s.u32(0, l, wire.FieldHealth, 100)
		s.u32(0, l, wire.FieldMaxHealth, 100)
		s.u32(0, l, wire.FieldPlayerLifeState, 0)
	}
	pl, life, loadout, weapon, ammo := hnd(900), hnd(901), hnd(902), hnd(903), hnd(904)
	s.run(func() {
		for k, v := range []uint32{30, 29, 28} { // 2 shots on the first object
			s.u32(uint32(200+k), s.ammo[0], wire.FieldAmmoInWeapon, v)
		}
		s.u32(conflict-1, s.life[0], wire.FieldHealth, 80)
		s.feed(conflict, accountTok(hnd(100), 999))
		s.u32(conflict+5, s.ammo[0], wire.FieldAmmoInWeapon, 27) // no one's
		s.u32(conflict+5, s.life[0], wire.FieldHealth, 10)       // no one's
		s.feed(rebound, refTok(testRoot, testField, pl, wire.ClassPlayerViewModel))
		s.feed(rebound, accountTok(pl, 101))
		s.feed(rebound, refTok(pl, wire.FieldPlayerLifeVM, life, wire.ClassPlayerLifeViewModel))
		s.feed(rebound, refTok(pl, wire.FieldPlayerLoadoutVM, loadout, testClass))
		s.feed(rebound, refTok(loadout, wire.FieldPrimaryWeaponVM, weapon, classWeaponViewModel))
		s.feed(rebound, refTok(weapon, wire.FieldPrimaryAmmoVM, ammo, wire.ClassWeaponAmmoViewModel))
		s.u32(rebound+5, life, wire.FieldHealth, 90)
		s.u32(rebound+5, life, wire.FieldMaxHealth, 100)
		s.u32(rebound+5, life, wire.FieldPlayerLifeState, 0)
		for k, v := range []uint32{30, 29, 27} { // 3 shots on the new object
			s.u32(uint32(rebound+10+k), ammo, wire.FieldAmmoInWeapon, v)
		}
		s.u32(rebound+20, life, wire.FieldHealth, 40)
	})
	if got, want := s.p.r.Header.Players[0].hud, (&PlayerHUDStats{ShotsFired: 5, ShotsPrimary: 5}); !reflect.DeepEqual(got, want) {
		t.Errorf("P1 hud %+v, want %+v", got, want)
	}
	var got []string
	if s.p.tl.Health != nil {
		for _, x := range s.p.tl.Health.Samples {
			if x.Player == "P1" {
				got = append(got, fmt.Sprintf("%d %d %s", x.Tick, x.Health, x.State))
			}
		}
	}
	if want := []string{"100 100 alive", "299 80 alive", "355 90 alive", "370 40 alive"}; !slices.Equal(got, want) {
		t.Errorf("P1 samples\n got %q\nwant %q", got, want)
	}
}

// TestHUDStatsTracker_Registered: the tracker runs on a default read (not timeline-only), at order 35.
func TestHUDStatsTracker_Registered(t *testing.T) {
	for _, reg := range wireTrackers {
		if reg.order != 35 {
			continue
		}
		if reg.timelineOnly {
			t.Error("order 35 is timeline-only")
		}
		p := hudPass(Y11S2, 101)
		newHUDPlayers(p)
		if _, ok := reg.make(p).(*hudStatsTracker); !ok {
			t.Errorf("order 35 makes %T", reg.make(p))
		}
		if _, ok := reg.make(hudPass(Y11S2, 101)).(inertTracker); !ok {
			t.Error("order 35 is active without HUD players")
		}
		return
	}
	t.Error("no tracker registered at order 35")
}

// fuzzFields are the fields a fuzzed token may carry: every recorded one, a reference field of each
// level and the clock.
var fuzzFields = []wire.FieldID{
	wire.FieldOnlinePlayerID, wire.FieldPlayerLifeVM, wire.FieldPlayerLoadoutVM, wire.FieldPrimaryWeaponVM,
	wire.FieldSecondaryWeaponVM, wire.FieldOperatorAbilityVM, wire.FieldSecondaryGadgetVM, wire.FieldPrimaryAmmoVM,
	fieldAltAmmoVM, wire.FieldHealth, wire.FieldMaxHealth, wire.FieldPlayerLifeState, wire.FieldDamageTakenEvent,
	wire.FieldAmmoInWeapon, wire.FieldMagazineSize, wire.FieldIsReloading, wire.FieldAmmo,
	wire.FieldTeam0RoundState, wire.FieldTeam1RoundState, fieldRoundTimer, fieldRoundClockMs, testField,
}

var fuzzClasses = []wire.ClassID{
	wire.ClassPlayerViewModel, wire.ClassPlayerLifeViewModel, wire.ClassWeaponAmmoViewModel,
	classWeaponViewModel, classGadgetViewModel, classShellLifeViewModel, testClass,
}

// FuzzHUDStatsTracker: any token sequence through hud and finish never panics.
func FuzzHUDStatsTracker(f *testing.F) {
	f.Add([]byte{0, 1, 0, 0, 0, 1, 2, 3, 4, 5, 6, 7})
	f.Add([]byte{1, 9, 1, 4, 100, 0, 0, 0, 0, 3, 2, 1, 0, 2, 0, 0, 4, 7, 7, 7, 7, 1, 2})
	f.Fuzz(func(t *testing.T, data []byte) {
		p := hudPass(Y11S2, 101, 102)
		p.tl = &Timeline{}
		hp := newHUDPlayers(p)
		tr := newHUDStatsTracker(p)
		tick := uint32(0)
		next := func() byte {
			if len(data) == 0 {
				return 0
			}
			b := data[0]
			data = data[1:]
			return b
		}
		for len(data) > 0 {
			op, obj, field := next(), hnd(int(next()%8)), fuzzFields[int(next())%len(fuzzFields)]
			tick += uint32(next() % 4)
			var tk wire.Token
			if op%2 == 0 {
				tk = refTok(obj, field, hnd(int(next()%8)), fuzzClasses[int(next())%len(fuzzClasses)])
			} else {
				n := int(next() % 9)
				v := make([]byte, 0, n)
				for range n {
					v = append(v, next())
				}
				if field == wire.FieldOnlinePlayerID && op%4 == 1 {
					v = binary.LittleEndian.AppendUint64(nil, uint64(101+next()%3))
				}
				tk = valTok(obj, field, v)
			}
			prelude := op&0x80 != 0 && tick == 0
			hp.hud(tick, prelude, tk)
			tr.hud(tick, prelude, tk)
		}
		hp.(preludeFinisher).preludeDone(p)
		hp.finish(p)
		tr.finish(p)
	})
}
