package dissect

import (
	"bytes"
	"fmt"
	"math"
	"path/filepath"
	"slices"
	"testing"

	wire "github.com/redraskal/r6-dissect/dissect/wire"
)

// TestHUDNames_Behaviour shows, on the five Y11 fixtures, the behaviour each name confirmed by it
// implies (decision 1 of the rec-extract design: a CRC match alone is no name). Names with a second
// CRC match, AmmoLeft (also ShowTegulated) and PlayerLifeState (also TopBannedWeights), stand only
// because of the checks below.
func TestHUDNames_Behaviour(t *testing.T) {
	paths, _ := filepath.Glob(wirePassFixture("Y11S[23]", "*.rec"))
	if len(paths) != 5 {
		t.Fatalf("%d Y11 fixtures, want 5", len(paths))
	}
	toks, passes := recordHUD(t)
	var total hudBehaviour
	for k, path := range paths {
		name := filepath.Base(path)
		r := readFixtureRound(t, path, true)
		tl, err := r.Timeline()
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		b := checkHUDBehaviour(r, tl, (*passes)[k].players, (*toks)[k])
		for _, s := range b.problems {
			t.Errorf("%s: %s", name, s)
		}
		t.Logf("%s: %s", name, b)
		total.add(b)
	}
	t.Logf("all: %s", total)
	if total.refills == 0 || total.refillsAfterReload*100 < total.refills*95 {
		t.Errorf("%d of %d magazine refills follow an IsReloading 1 within 10 s; want at least 95%%", total.refillsAfterReload, total.refills)
	}
}

// hudBehaviour is what checkHUDBehaviour counted on one round.
type hudBehaviour struct {
	problems                    []string
	lifeWrites, maxHealthWrites int
	damagePulses, healthDrops   int
	unexplainedDrops            int // action-phase Health drops with no DamageTakenEvent within 0.15 s
	ammoObjects, ammoSums       int // WeaponAmmoViewModel objects on a player's loadout; ticks with all three counts known
	refills, refillsAfterReload int
	gadgets, gadgetRises        int
	roundStates                 int
}

func (b *hudBehaviour) add(o hudBehaviour) {
	b.lifeWrites += o.lifeWrites
	b.maxHealthWrites += o.maxHealthWrites
	b.damagePulses += o.damagePulses
	b.healthDrops += o.healthDrops
	b.unexplainedDrops += o.unexplainedDrops
	b.ammoObjects += o.ammoObjects
	b.ammoSums += o.ammoSums
	b.refills += o.refills
	b.refillsAfterReload += o.refillsAfterReload
	b.gadgets += o.gadgets
	b.gadgetRises += o.gadgetRises
	b.roundStates += o.roundStates
}

func (b hudBehaviour) String() string {
	return fmt.Sprintf("%d life writes, %d MaxHealth, %d damage pulses, %d action-phase Health drops (%d without a pulse), "+
		"%d ammo objects, %d ammo sums, %d refills (%d after a reload), %d gadget objects (%d action-phase rises), %d round states",
		b.lifeWrites, b.maxHealthWrites, b.damagePulses, b.healthDrops, b.unexplainedDrops,
		b.ammoObjects, b.ammoSums, b.refills, b.refillsAfterReload, b.gadgets, b.gadgetRises, b.roundStates)
}

func checkHUDBehaviour(r *Reader, tl *Timeline, h *hudPlayers, toks []hudToken) (b hudBehaviour) {
	bad := func(format string, a ...any) { b.problems = append(b.problems, fmt.Sprintf(format, a...)) }
	if h == nil {
		bad("p.players is nil")
		return b
	}
	tps := tl.Clock.TicksPerSecond
	action, hasAction := uint32(0), false
	for _, ph := range tl.Clock.Phases {
		if ph.Phase == ActionPhase {
			action, hasAction = ph.Tick, true
			break
		}
	}
	if tps <= 0 || !hasAction {
		bad("ticks per second %v, action phase %v", tps, hasAction)
		return b
	}
	seconds := func(from, to uint32) float64 { return (float64(to) - float64(from)) / tps }
	g := h.graph()
	classOf := func(x wire.Handle) wire.ClassID { c, _ := g.Class(x); return c }
	u32 := func(x hudToken) int {
		v, ok := x.t.Uint32()
		if !ok {
			bad("%s on %s is %d bytes, want 4", x.t.Field, x.t.Object, len(x.t.Value))
		}
		return int(v)
	}

	// Life: Health, MaxHealth, PlayerLifeState, DamageTakenEvent and the PlayerLifeVM reference.
	victims := map[string]bool{}
	for _, u := range r.MatchFeedback {
		switch u.Type {
		case Kill:
			victims[u.Target] = true
		case Death:
			victims[u.Username] = true
		}
	}
	dead := map[string]bool{}
	health := map[wire.Handle]int{}
	pulses := map[wire.Handle][]uint32{}
	type drop struct {
		obj  wire.Handle
		tick uint32
	}
	var drops []drop
	for _, x := range toks {
		tk := x.t
		switch {
		case tk.Op.IsRef():
			if tk.Field == wire.FieldPlayerLifeVM {
				if _, bound := h.playerOf(tk.Object); bound && tk.Class != wire.ClassPlayerLifeViewModel {
					bad("a PlayerLifeVM target from a player has class %s", tk.Class)
				}
			}
		case tk.Field == wire.FieldHealth || tk.Field == wire.FieldPlayerLifeState:
			b.lifeWrites++
			if c := classOf(tk.Object); c != wire.ClassPlayerLifeViewModel {
				bad("%s written on an object of class %s", tk.Field, c)
			}
			v := u32(x)
			if tk.Field == wire.FieldHealth {
				if prev, seen := health[tk.Object]; seen && v < prev && !x.prelude && x.tick >= action {
					drops = append(drops, drop{tk.Object, x.tick})
				}
				health[tk.Object] = v
				continue
			}
			if !slices.Contains([]int{0, 2, 3, 4}, v) {
				bad("PlayerLifeState %d", v)
			}
			if i, bound := h.playerOf(tk.Object); bound && v == 4 {
				dead[r.Header.Players[i].Username] = true
			}
		case tk.Field == wire.FieldMaxHealth && classOf(tk.Object) == wire.ClassPlayerLifeViewModel:
			b.maxHealthWrites++
			if v := u32(x); !slices.Contains([]int{0, 100, 110, 125, 135, 150}, v) {
				bad("MaxHealth %d", v)
			}
		case tk.Field == wire.FieldDamageTakenEvent:
			b.damagePulses++
			if !bytes.Equal(tk.Value, []byte{1}) {
				bad("DamageTakenEvent % x", tk.Value)
			}
			pulses[tk.Object] = append(pulses[tk.Object], x.tick)
		case tk.Field == wire.FieldAmmoInWeapon:
			if _, bound := h.playerOf(tk.Object); !bound || classOf(tk.Object) != wire.ClassWeaponAmmoViewModel {
				bad("AmmoInWeapon on %s: class %s, resolves to a player %v", tk.Object, classOf(tk.Object), bound)
			}
		}
	}
	if len(dead) != len(victims) {
		bad("%d players reach PlayerLifeState 4, %d are Kill or Death victims", len(dead), len(victims))
	}
	for name := range victims {
		if !dead[name] {
			bad("a Kill or Death victim never reaches PlayerLifeState 4")
		}
	}
	b.healthDrops = len(drops)
	for _, d := range drops {
		if !slices.ContainsFunc(pulses[d.obj], func(p uint32) bool { return math.Abs(seconds(d.tick, p)) <= 0.15 }) {
			b.unexplainedDrops++
		}
	}
	if b.unexplainedDrops > 1 {
		bad("%d action-phase Health drops have no DamageTakenEvent within 0.15 s; want at most 1", b.unexplainedDrops)
	}

	// Loadout: the weapons' ammunition objects and the secondary gadget, reached from each player.
	ammo, gadgets := map[wire.Handle]bool{}, map[wire.Handle]bool{}
	weaponFields := []wire.FieldID{wire.FieldPrimaryWeaponVM, wire.FieldSecondaryWeaponVM, wire.FieldOperatorAbilityVM}
	for i := range r.Header.Players {
		obj, ok := h.playerObject(i)
		if !ok {
			bad("player %d has no object", i)
			continue
		}
		for _, lo := range g.Children(obj) {
			if lo.Field != wire.FieldPlayerLoadoutVM {
				continue
			}
			for _, e := range g.Children(lo.Target) {
				switch {
				case e.Field == wire.FieldSecondaryGadgetVM:
					gadgets[e.Target] = true
				case slices.Contains(weaponFields, e.Field):
					for _, a := range g.Children(e.Target) {
						if a.Field != wire.FieldPrimaryAmmoVM {
							continue
						}
						if a.Class != wire.ClassWeaponAmmoViewModel {
							bad("a PrimaryAmmoVM target has class %s", a.Class)
							continue
						}
						ammo[a.Target] = true
					}
				}
			}
		}
	}
	b.ammoObjects, b.gadgets = len(ammo), len(gadgets)

	// Ammunition counts, checked at the end of every tick.
	type counts struct{ in, left, total, mag, inOK, leftOK, totalOK, magOK int }
	state := map[wire.Handle]*counts{}
	touched := map[wire.Handle]bool{}
	reloads := map[wire.Handle][]uint32{} // IsReloading 1 per weapon object
	gadgetAmmo := map[wire.Handle]int{}
	check := func() {
		for obj := range touched {
			c := state[obj]
			if c.inOK+c.leftOK+c.totalOK == 3 {
				b.ammoSums++
				if c.in+c.left != c.total {
					bad("AmmoInWeapon %d + AmmoLeft %d != TotalAmmo %d", c.in, c.left, c.total)
				}
			}
			if c.inOK+c.magOK == 2 && c.in > c.mag+1 {
				bad("AmmoInWeapon %d > MagazineSize %d + 1", c.in, c.mag)
			}
		}
		clear(touched)
	}
	cur := uint32(0)
	for _, x := range toks {
		tk := x.t
		if x.tick != cur {
			check()
			cur = x.tick
		}
		if !tk.Op.IsValue() {
			continue
		}
		switch {
		case tk.Field == wire.FieldIsReloading:
			if bytes.Equal(tk.Value, []byte{1}) {
				reloads[tk.Object] = append(reloads[tk.Object], x.tick)
			}
		case gadgets[tk.Object] && tk.Field == wire.FieldMaxAmmo:
			if v := u32(x); !slices.Contains([]int{0, 1, 2, 3}, v) {
				bad("a secondary gadget's MaxAmmo is %d", v)
			}
		case gadgets[tk.Object] && tk.Field == wire.FieldAmmo:
			v := u32(x)
			if prev, seen := gadgetAmmo[tk.Object]; seen && v > prev && x.tick >= action {
				b.gadgetRises++
			}
			gadgetAmmo[tk.Object] = v
		case ammo[tk.Object]:
			c := state[tk.Object]
			if c == nil {
				c = &counts{}
				state[tk.Object] = c
			}
			switch tk.Field {
			case wire.FieldAmmoInWeapon:
				v := u32(x)
				if c.inOK == 1 && v > c.in {
					b.refills++
					weapon, _ := g.Parent(tk.Object)
					if slices.ContainsFunc(reloads[weapon.Owner], func(r uint32) bool { s := seconds(r, x.tick); return s >= 0 && s <= 10 }) {
						b.refillsAfterReload++
					}
				}
				c.in, c.inOK = v, 1
			case wire.FieldAmmoLeft:
				c.left, c.leftOK = u32(x), 1
			case wire.FieldTotalAmmo:
				c.total, c.totalOK = u32(x), 1
			case wire.FieldMagazineSize:
				c.mag, c.magOK = u32(x), 1
			default:
				continue
			}
			touched[tk.Object] = true
		case tk.Field == wire.FieldTeam0RoundState || tk.Field == wire.FieldTeam1RoundState:
			if x.prelude {
				continue
			}
			b.roundStates++
			team := 0
			if tk.Field == wire.FieldTeam1RoundState {
				team = 1
			}
			v, won := u32(x), r.Header.Teams[team].Won
			if (won && (v < 3 || v > 5)) || (!won && v != 2) {
				bad("Team%dRoundState %d, the header says won %v", team, v, won)
			}
		}
	}
	check()
	if b.gadgetRises > 4 {
		bad("secondary gadget counts rise %d times in the action phase; want at most 4", b.gadgetRises)
	}
	if b.lifeWrites == 0 || b.maxHealthWrites == 0 || b.damagePulses == 0 || b.ammoObjects == 0 || b.ammoSums == 0 ||
		b.gadgets == 0 || b.roundStates != 2 {
		bad("a check saw nothing: %s", b)
	}
	return b
}
