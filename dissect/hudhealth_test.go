package dissect

import (
	"fmt"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	wire "github.com/redraskal/r6-dissect/dissect/wire"
)

func TestLifeStateMap(t *testing.T) {
	for v, want := range map[uint32]string{0: "alive", 1: "alive", 2: "alive", 3: "downed", 4: "dead"} {
		if got, ok := lifeStateName(v); !ok || got != want {
			t.Errorf("lifeStateName(%d) = %q, %v; want %q", v, got, ok, want)
		}
	}
	for _, v := range []uint32{5, 7, 255} {
		if got, ok := lifeStateName(v); ok {
			t.Errorf("lifeStateName(%d) = %q, want not ok", v, got)
		}
	}
}

func TestHealthSamples(t *testing.T) {
	const action = 100
	health := []hudWrite{pw(0), sw(10, 0), sw(50, 100), sw(200, 65), sw(210, 65)}
	maxHealth := []hudWrite{pw(100), sw(50, 100)}
	state := []hudWrite{pw(4), sw(10, 2), sw(50, 0), sw(200, 3), sw(300, 7)}
	got := healthSamples("P1", health, maxHealth, state, action)
	want := []TimelineHealthSample{
		{Tick: 100, Player: "P1", Health: 100, MaxHealth: 100, State: "alive"}, // the values in force at the action start
		{Tick: 200, Player: "P1", Health: 65, MaxHealth: 100, State: "downed"}, // two changes in one tick
		{Tick: 300, Player: "P1", Health: 65, MaxHealth: 100, State: "downed"}, // an unknown state keeps the name
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("samples\n got %+v\nwant %+v", got, want)
	}
	if got := healthSamples("P1", nil, maxHealth, state, action); len(got) != 0 {
		t.Errorf("no Health write: %+v, want no sample", got)
	}
	if got := healthSamples("P1", health, maxHealth, []hudWrite{sw(50, 9), sw(200, 3)}, action); len(got) != 1 || got[0].Tick != 200 {
		t.Errorf("an unknown state with no name before it: %+v, want one sample at the first known state", got)
	}
}

// hudRound is a synthetic round for the HUD stats tracker: P1 and P2 bound, each with a life object,
// a loadout, a primary weapon with an ammunition object, a secondary gadget and an ability gadget.
type hudRound struct {
	p      *wirePass
	hp, tr wireTracker
	life   [2]wire.Handle
	weapon [2]wire.Handle
	ammo   [2]wire.Handle
	gadget [2]wire.Handle
	abil   [2]wire.Handle
	action uint32
}

func newHUDRound() *hudRound { return newHUDRoundOf(101, 102) }

// newHUDRoundOf is newHUDRound with the account ids the two player objects carry; the header
// players' ids stay 101 and 102, so other ids leave both unbound.
func newHUDRoundOf(accounts ...uint64) *hudRound {
	s := &hudRound{action: 100}
	s.p = hudPass(Y11S2, 101, 102)
	s.p.tl = &Timeline{}
	s.hp = newHUDPlayers(s.p)
	s.tr = newHUDStatsTracker(s.p)
	for i := range 2 {
		base := 100 * (i + 1)
		pl, loadout := hnd(base), hnd(base+1)
		s.life[i], s.weapon[i], s.ammo[i], s.gadget[i], s.abil[i] = hnd(base+2), hnd(base+3), hnd(base+4), hnd(base+5), hnd(base+6)
		s.feed(0, refTok(testRoot, testField, pl, wire.ClassPlayerViewModel))
		s.feed(0, accountTok(pl, accounts[i]))
		s.feed(0, refTok(pl, wire.FieldPlayerLifeVM, s.life[i], wire.ClassPlayerLifeViewModel))
		s.feed(0, refTok(pl, wire.FieldPlayerLoadoutVM, loadout, testClass))
		s.feed(0, refTok(loadout, wire.FieldPrimaryWeaponVM, s.weapon[i], classWeaponViewModel))
		s.feed(0, refTok(loadout, wire.FieldSecondaryGadgetVM, s.gadget[i], classGadgetViewModel))
		s.feed(0, refTok(loadout, wire.FieldOperatorAbilityVM, s.abil[i], classGadgetViewModel))
		s.feed(1, refTok(s.weapon[i], wire.FieldPrimaryAmmoVM, s.ammo[i], wire.ClassWeaponAmmoViewModel))
	}
	// the clock: prep from tick 2, action from s.action
	s.feed(1, clockTok(fieldRoundTimer, 44))
	s.feed(2, clockTok(fieldRoundClockMs, 44000))
	s.feed(5, clockTok(fieldRoundClockMs, 43000))
	return s
}

func (s *hudRound) feed(tick uint32, tk wire.Token) {
	s.hp.hud(tick, tick == 0, tk)
	s.tr.hud(tick, tick == 0, tk)
}

func (s *hudRound) u32(tick uint32, obj wire.Handle, f wire.FieldID, v uint32) {
	s.feed(tick, u32Tok(obj, f, v))
}

// run plays the action start, then later, then finishes both trackers.
func (s *hudRound) run(later func()) {
	s.feed(s.action, clockTok(fieldRoundClockMs, 179000))
	s.feed(s.action+20, clockTok(fieldRoundClockMs, 178800))
	if later != nil {
		later()
	}
	s.hp.finish(s.p)
	s.tr.finish(s.p)
}

func hudWarnings(r *Reader) (out []string) {
	for _, w := range r.Warnings {
		if w.Listener == "hudStats" {
			out = append(out, w.Error)
		}
	}
	return out
}

func TestHealthSamples_Tracker(t *testing.T) {
	s := newHUDRound()
	for i, l := range s.life {
		s.u32(0, l, wire.FieldHealth, 100)
		s.u32(0, l, wire.FieldMaxHealth, 100)
		s.u32(0, l, wire.FieldPlayerLifeState, 0)
		s.u32(10, l, wire.FieldHealth, uint32(110+10*i))
		s.u32(10, l, wire.FieldMaxHealth, uint32(110+10*i))
	}
	s.run(func() {
		s.u32(150, s.life[1], wire.FieldHealth, 60)
		s.feed(150, valTok(s.life[1], wire.FieldDamageTakenEvent, []byte{1}))
		s.u32(160, s.life[0], wire.FieldPlayerLifeState, 7)
		s.u32(170, s.life[0], wire.FieldPlayerLifeState, 8)
		s.u32(180, s.life[0], wire.FieldHealth, 0)
		s.u32(180, s.life[0], wire.FieldPlayerLifeState, 4)
	})
	if s.p.tl.Health == nil {
		t.Fatal("no health")
	}
	var got []string
	for _, x := range s.p.tl.Health.Samples {
		got = append(got, fmt.Sprintf("%s %d %d %d %s", x.Player, x.Tick, x.Health, x.MaxHealth, x.State))
	}
	want := []string{
		"P1 100 110 110 alive", "P2 100 120 120 alive",
		"P2 150 60 120 alive",
		"P1 160 110 110 alive", "P1 170 110 110 alive",
		"P1 180 0 110 dead",
	}
	if !slices.Equal(got, want) {
		t.Errorf("samples\n got %q\nwant %q", got, want)
	}
	if ws := hudWarnings(s.p.r); len(ws) != 1 || !strings.Contains(ws[0], "PlayerLifeState") {
		t.Errorf("warnings %q, want one about the life state", ws)
	}
	if h := s.p.r.Header.Players[1].hud; h == nil || h.HitsTaken != 1 {
		t.Errorf("P2 hud %+v, want one hit", h)
	}
}

func TestHUDStatsTracker_Finish(t *testing.T) {
	t.Run("counts per player and slot; rows for bound players only", func(t *testing.T) {
		s := newHUDRound()
		s.p.r.Header.Players = append(s.p.r.Header.Players, Player{ID: 103, Username: "P3"}) // never bound
		s.run(func() {
			for k, v := range []uint32{30, 29, 27, 20} { // 3 shots and a large fall
				s.u32(uint32(200+k), s.ammo[0], wire.FieldAmmoInWeapon, v)
			}
			for k, v := range []byte{0, 1, 0, 1} {
				s.feed(uint32(300+k), valTok(s.weapon[1], wire.FieldIsReloading, []byte{v}))
			}
			for k, v := range []uint32{2, 1, 0} {
				s.u32(uint32(400+k), s.gadget[0], wire.FieldAmmo, v)
				s.u32(uint32(500+k), s.abil[1], wire.FieldAmmo, v)
			}
		})
		want := []*PlayerHUDStats{
			{ShotsFired: 3, ShotsPrimary: 3, GadgetsUsed: 2},
			{Reloads: 2, AbilityUses: 2},
			nil,
		}
		for i, w := range want {
			if got := s.p.r.Header.Players[i].hud; !reflect.DeepEqual(got, w) {
				t.Errorf("player %d: hud %+v, want %+v", i, got, w)
			}
		}
		if s.p.tl.Health != nil {
			t.Errorf("health %+v without a Health write", s.p.tl.Health)
		}
	})
	t.Run("no action phase: no rows", func(t *testing.T) {
		s := newHUDRound()
		s.hp.finish(s.p)
		s.tr.finish(s.p)
		if s.p.r.Header.Players[0].hud != nil {
			t.Error("a row without an action phase")
		}
	})
	t.Run("the HUD players tracker failed: nothing", func(t *testing.T) {
		s := newHUDRound()
		s.u32(30, testRoot, wire.FieldTeam0RoundState, 4)
		s.p.players = nil
		s.run(nil)
		if s.p.r.Header.Players[0].hud != nil || s.p.r.Header.Teams[0].ResultCode != nil {
			t.Error("a row or a result code without HUD players")
		}
	})
	t.Run("no header player bound: no code, row or sample", func(t *testing.T) {
		// The same stream twice: bound to P1 and P2, then with account ids no header player has. Every
		// write is valid: both round states in the stream, health, ammunition, a reload and a gadget.
		play := func(accounts ...uint64) *hudRound {
			s := newHUDRoundOf(accounts...)
			for _, l := range s.life {
				s.u32(0, l, wire.FieldHealth, 100)
				s.u32(0, l, wire.FieldMaxHealth, 100)
			}
			s.run(func() {
				s.u32(200, s.life[0], wire.FieldHealth, 60)
				s.u32(200, s.ammo[0], wire.FieldAmmoInWeapon, 30)
				s.u32(201, s.ammo[0], wire.FieldAmmoInWeapon, 29)
				s.feed(202, valTok(s.weapon[1], wire.FieldIsReloading, []byte{1}))
				s.u32(203, s.gadget[0], wire.FieldAmmo, 2)
				s.u32(204, s.gadget[0], wire.FieldAmmo, 1)
				s.u32(210, hnd(901), wire.FieldTeam0RoundState, 4)
				s.u32(210, hnd(901), wire.FieldTeam1RoundState, 2)
			})
			return s
		}
		control := play(101, 102)
		ch := control.p.r.Header
		if ch.Teams[0].ResultCode == nil || ch.Teams[1].ResultCode == nil || ch.Players[0].hud == nil || control.p.tl.Health == nil {
			t.Fatalf("control, bound: codes %v, hud %+v, health %+v; want all set",
				deref([2]*int{ch.Teams[0].ResultCode, ch.Teams[1].ResultCode}), ch.Players[0].hud, control.p.tl.Health)
		}
		s := play(901, 902)
		if s.p.players == nil {
			t.Fatal("the HUD players tracker failed; the case is a tracker that is up and binds nobody")
		}
		for i := range s.p.r.Header.Players {
			if _, ok := s.p.players.playerObject(i); ok {
				t.Fatalf("header player %d is bound", i)
			}
		}
		got := [2]*int{s.p.r.Header.Teams[0].ResultCode, s.p.r.Header.Teams[1].ResultCode}
		if got != [2]*int{} {
			t.Errorf("result codes %v, want none", deref(got))
		}
		for i, pl := range s.p.r.Header.Players {
			if pl.hud != nil {
				t.Errorf("player %d: hud %+v, want none", i, pl.hud)
			}
		}
		if s.p.tl.Health != nil {
			t.Errorf("health %+v, want none", s.p.tl.Health)
		}
		if ws := hudWarnings(s.p.r); len(ws) != 0 {
			t.Errorf("warnings %q, want none", ws)
		}
	})
	t.Run("a value of another width is not recorded", func(t *testing.T) {
		s := newHUDRound()
		s.run(func() {
			s.u32(200, s.ammo[0], wire.FieldAmmoInWeapon, 30)
			s.feed(201, valTok(s.ammo[0], wire.FieldAmmoInWeapon, []byte{29}))
			s.u32(202, s.ammo[0], wire.FieldAmmoInWeapon, 28)
		})
		tr := s.tr.(*hudStatsTracker)
		if h := s.p.r.Header.Players[0].hud; h == nil || h.ShotsFired != 2 || tr.badWidth[s.ammo[0]] != 1 {
			t.Errorf("hud %+v, %d bad widths; want 2 shots and 1", h, tr.badWidth[s.ammo[0]])
		}
	})
}

func TestHUDStatsTracker_ResultCode(t *testing.T) {
	cases := []struct {
		name     string
		writes   func(s *hudRound)
		want     [2]*int
		warnings int
	}{
		{"the last stream write; prelude writes ignored", func(s *hudRound) {
			s.u32(0, hnd(900), wire.FieldTeam0RoundState, 9)
			s.u32(0, hnd(900), wire.FieldTeam1RoundState, 9)
			s.u32(200, hnd(901), wire.FieldTeam0RoundState, 4)
			s.u32(200, hnd(901), wire.FieldTeam1RoundState, 2)
			s.u32(210, hnd(901), wire.FieldTeam0RoundState, 4)
		}, [2]*int{ptr(4), ptr(2)}, 0},
		{"disagreeing writes keep the last, with one warning", func(s *hudRound) {
			s.u32(200, hnd(901), wire.FieldTeam0RoundState, 3)
			s.u32(210, hnd(901), wire.FieldTeam0RoundState, 5)
			s.u32(200, hnd(901), wire.FieldTeam1RoundState, 1)
			s.u32(210, hnd(901), wire.FieldTeam1RoundState, 2)
		}, [2]*int{ptr(5), ptr(2)}, 1},
		{"only prelude writes: no code", func(s *hudRound) {
			s.u32(0, hnd(900), wire.FieldTeam0RoundState, 2)
		}, [2]*int{nil, nil}, 0},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			s := newHUDRound()
			c.writes(s)
			s.run(nil)
			got := [2]*int{s.p.r.Header.Teams[0].ResultCode, s.p.r.Header.Teams[1].ResultCode}
			if !reflect.DeepEqual(got, c.want) || len(hudWarnings(s.p.r)) != c.warnings {
				t.Errorf("codes %v, warnings %q; want %v and %d", deref(got), hudWarnings(s.p.r), deref(c.want), c.warnings)
			}
		})
	}
}

func deref(p [2]*int) (out [2]any) {
	for i, x := range p {
		if x != nil {
			out[i] = *x
		}
	}
	return out
}

// hudStatsOfPass reads path with the timeline on and returns the HUD stats tracker of its pass.
func hudStatsOfPass(t *testing.T, path string) (*Reader, *hudStatsTracker) {
	t.Helper()
	saved := wireTrackers
	t.Cleanup(func() { wireTrackers = saved })
	var tracker *hudStatsTracker
	wireTrackers = slices.Clone(saved)
	for i, reg := range wireTrackers {
		if reg.order == 35 {
			mk := reg.make
			wireTrackers[i].make = func(p *wirePass) wireTracker {
				tr := mk(p)
				tracker, _ = tr.(*hudStatsTracker)
				return tr
			}
		}
	}
	r := readFixtureRound(t, path, true)
	if tracker == nil {
		t.Fatalf("%s: no HUD stats tracker", filepath.Base(path))
	}
	return r, tracker
}

// TestHUDHealth_AgreesWithDamageTaken: per player on each Y11 fixture, the legacy damage rule over
// the HUD's Health series equals stats[].damageTaken, which the legacy read takes from its own
// byte-pattern health samples.
func TestHUDHealth_AgreesWithDamageTaken(t *testing.T) {
	paths, _ := filepath.Glob(wirePassFixture("Y11S[23]", "*.rec"))
	if len(paths) != 5 {
		t.Fatalf("%d Y11 fixtures, want 5", len(paths))
	}
	for _, path := range paths {
		name := filepath.Base(path)
		r, tr := hudStatsOfPass(t, path)
		died := map[string]bool{}
		for _, u := range r.MatchFeedback {
			switch u.Type {
			case Kill:
				died[u.Target] = true
			case Death:
				died[u.Username] = true
			}
		}
		stats := r.PlayerStats()
		for i, p := range r.Header.Players {
			series := tr.healthSeries(i)
			if len(series) == 0 || series[0].started {
				t.Errorf("%s: P%d: %d values, the first started %v; want a prelude value first", name, i+1, len(series), len(series) > 0 && series[0].started)
				continue
			}
			attacker := r.Header.Teams[p.TeamIndex].Role == Attack
			got := damageTakenFromSeries(series, attacker, died[p.Username])
			if stats[i].DamageTaken == nil || *stats[i].DamageTaken != got {
				t.Errorf("%s: P%d: HUD damage %d, damageTaken %v", name, i+1, got, deref([2]*int{stats[i].DamageTaken})[0])
			}
		}
	}
}
