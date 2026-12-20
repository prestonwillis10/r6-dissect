// Layout ported from github.com/SorrowXXX/r6-rec-reverse (commit 4a3e4cb, MIT); verified on our replays, see TestHUDStats_Fixtures.

package dissect

import (
	"encoding/binary"
	"fmt"
	"sort"

	wire "github.com/redraskal/r6-dissect/dissect/wire"
)

func init() { registerWireTracker(35, false, newHUDStatsTracker) }

// HUD ids whose names pass only the CRC check (decision 1 of the rec-extract design), so they stay
// numbers: the class of a weapon slot's target (WeaponViewModel), the class of a gadget slot's
// target (GadgetViewModel), and a weapon's second ammunition reference (AltAmmoVM).
var (
	classWeaponViewModel = wire.ClassID{0x0e, 0xaa, 0x2b, 0xe0} // 0EAA2BE0
	classGadgetViewModel = wire.ClassID{0x9f, 0x44, 0x69, 0x0a} // 9F44690A
	fieldAltAmmoVM       = wire.FieldID{0x2f, 0x4c, 0x6e, 0x7b} // 2F4C6E7B
)

// hudSlot is the loadout slot an object sits under.
type hudSlot int

const (
	slotNone            hudSlot = iota // the player's life object
	slotPrimary                        // PrimaryWeaponVM
	slotSecondary                      // SecondaryWeaponVM
	slotAbility                        // OperatorAbilityVM
	slotSecondaryGadget                // SecondaryGadgetVM
)

var slotOfField = map[wire.FieldID]hudSlot{
	wire.FieldPrimaryWeaponVM:   slotPrimary,
	wire.FieldSecondaryWeaponVM: slotSecondary,
	wire.FieldOperatorAbilityVM: slotAbility,
	wire.FieldSecondaryGadgetVM: slotSecondaryGadget,
}

// hudOwner is the header player and slot an object resolves to.
type hudOwner struct {
	Player int
	Slot   hudSlot
}

// hudWrite is one value written to a recorded field; Tick is 0 in the prelude.
type hudWrite struct {
	Tick    uint32
	Prelude bool
	Value   uint32
}

// hudStatsWidths is the value width, in bytes, of each field the tracker records.
var hudStatsWidths = map[wire.FieldID]int{
	wire.FieldHealth:           4,
	wire.FieldMaxHealth:        4,
	wire.FieldPlayerLifeState:  4,
	wire.FieldDamageTakenEvent: 1,
	wire.FieldAmmoInWeapon:     4,
	wire.FieldMagazineSize:     4,
	wire.FieldIsReloading:      1,
	wire.FieldAmmo:             4,
	wire.FieldTeam0RoundState:  4,
	wire.FieldTeam1RoundState:  4,
}

// maxShotFall is the largest fall of a magazine between two writes that counts as shots.
const maxShotFall = 5

// hudStatsTracker counts, per header player, what the HUD view model shows: shots per slot,
// reloads, secondary gadget and ability uses and damage pulses. It records the writes of the fields
// in hudStatsWidths per object and resolves each object to a player and a slot in finish, through
// the HUD players' graph:
//
//	PlayerViewModel ─PlayerLifeVM→ PlayerLifeViewModel (Health, MaxHealth, PlayerLifeState, DamageTakenEvent)
//	                └PlayerLoadoutVM→ loadout ─<slot field>→ WeaponViewModel (IsReloading)
//	                                  │          └PrimaryAmmoVM | AltAmmoVM→ WeaponAmmoViewModel (AmmoInWeapon, MagazineSize)
//	                                  └<slot field>→ GadgetViewModel (Ammo)
//	                                                 └PrimaryAmmoVM→ WeaponAmmoViewModel (an ability fired through
//	                                                   a weapon's alternate ammunition: the weapon's AltAmmoVM object)
//
// A weapon slot's target may also be a GadgetViewModel (a shield as the primary). It also sets each
// team's result code from Team0RoundState and Team1RoundState and, when the timeline is on, the
// health samples. Inert before Y11S2 and when the HUD players tracker is off.
type hudStatsTracker struct {
	h          *hudPlayers
	clock      *msClock // its own: the clock tracker runs only with the timeline
	writes     map[wire.Handle]map[wire.FieldID][]hudWrite
	roundState [2][]hudWrite       // stream writes of TeamNRoundState, N the header team
	badWidth   map[wire.Handle]int // writes of a recorded field whose value has another width; not recorded
	lifeOf     map[int]wire.Handle // header index → resolved life object; set by finish
}

func newHUDStatsTracker(p *wirePass) wireTracker {
	if p.players == nil || p.r.Header.CodeVersion < Y11S2 {
		return inertTracker{}
	}
	return &hudStatsTracker{
		h:        p.players,
		clock:    newMsClock(),
		writes:   map[wire.Handle]map[wire.FieldID][]hudWrite{},
		badWidth: map[wire.Handle]int{},
	}
}

func (t *hudStatsTracker) hud(tick uint32, prelude bool, tk wire.Token) {
	if !prelude { // as the clock tracker: the prelude's clock values are not samples of this round
		t.clock.observe(tick, tk)
	}
	if !tk.Op.IsValue() {
		return
	}
	width, ok := hudStatsWidths[tk.Field]
	if !ok {
		return
	}
	if len(tk.Value) != width {
		t.badWidth[tk.Object]++
		return
	}
	v := uint32(tk.Value[0])
	if width == 4 {
		v = binary.LittleEndian.Uint32(tk.Value)
	}
	w := hudWrite{Tick: tick, Prelude: prelude, Value: v}
	switch tk.Field {
	case wire.FieldTeam0RoundState, wire.FieldTeam1RoundState:
		if !prelude { // the prelude holds earlier rounds' results
			n := 0
			if tk.Field == wire.FieldTeam1RoundState {
				n = 1
			}
			t.roundState[n] = append(t.roundState[n], w)
		}
		return
	}
	fields := t.writes[tk.Object]
	if fields == nil {
		fields = map[wire.FieldID][]hudWrite{}
		t.writes[tk.Object] = fields
	}
	fields[tk.Field] = append(fields[tk.Field], w)
}

// finish sets each team's result code, then Header.Players[i].hud for every player bound to a
// PlayerViewModel object and, when the timeline is on, the health samples. It does nothing when the
// HUD players tracker failed or bound no player; without an Action phase it sets only the codes.
func (t *hudStatsTracker) finish(p *wirePass) {
	if p.players == nil {
		return
	}
	players := p.r.Header.Players
	bound := make([]bool, len(players))
	anyBound := false
	for i := range players {
		_, bound[i] = t.h.playerObject(i)
		anyBound = anyBound || bound[i]
	}
	if !anyBound {
		return
	}
	t.setResultCodes(p.r)
	action, ok := firstActionTick(t.clock)
	if !ok {
		return
	}
	g := t.h.graph()
	stats := make([]PlayerHUDStats, len(players))
	t.lifeOf = map[int]wire.Handle{}
	for obj, o := range t.resolve(g) {
		w, s := t.writes[obj], &stats[o.Player]
		switch c, _ := g.Class(obj); c {
		case wire.ClassWeaponAmmoViewModel:
			shots, _ := countShots(w[wire.FieldAmmoInWeapon], w[wire.FieldMagazineSize])
			switch o.Slot {
			case slotPrimary:
				s.ShotsPrimary += shots
			case slotSecondary:
				s.ShotsSecondary += shots
			case slotAbility:
				s.ShotsAbility += shots
			}
		case classWeaponViewModel:
			s.Reloads += countReloads(w[wire.FieldIsReloading])
		case classGadgetViewModel:
			switch o.Slot {
			case slotSecondaryGadget:
				s.GadgetsUsed += countGadgetUses(w[wire.FieldAmmo], action)
			case slotAbility:
				s.AbilityUses += countGadgetUses(w[wire.FieldAmmo], action)
			}
		case wire.ClassPlayerLifeViewModel:
			t.lifeOf[o.Player] = obj
			for _, x := range w[wire.FieldDamageTakenEvent] {
				if !x.Prelude && x.Value != 0 {
					s.HitsTaken++
				}
			}
		}
	}
	for i := range players {
		if !bound[i] {
			continue
		}
		s := stats[i]
		s.ShotsFired = s.ShotsPrimary + s.ShotsSecondary + s.ShotsAbility
		players[i].hud = &s
	}
	t.warnLifeStates(p.r)
	if p.tl != nil && len(t.lifeOf) > 0 {
		p.tl.Health = &TimelineHealth{Samples: t.samples(p.r, action)}
	}
}

func hudStatsWarning(r *Reader, msg string) {
	r.Warnings = append(r.Warnings, ReadWarning{Listener: "hudStats", Error: msg, Count: 1})
}

// setResultCodes sets Header.Teams[N].ResultCode to the last stream write of TeamNRoundState. The
// game writes one code per team per round; writes that disagree keep the last, with one warning.
func (t *hudStatsTracker) setResultCodes(r *Reader) {
	warned := false
	for n, ws := range t.roundState {
		if len(ws) == 0 {
			continue
		}
		code := int(ws[len(ws)-1].Value)
		for _, w := range ws {
			if int(w.Value) != code && !warned {
				hudStatsWarning(r, fmt.Sprintf("Team%dRoundState is written as %d and as %d in one round; the last is kept", n, w.Value, code))
				warned = true
			}
		}
		r.Header.Teams[n].ResultCode = &code
	}
}

// lifeStateName names a PlayerLifeState value: 0 and 2 (wounded, after a revive) are alive, 3 is
// downed, 4 dead. 1 is taken as alive (over-heal is the guess; our rounds never show it).
func lifeStateName(v uint32) (string, bool) {
	switch v {
	case 0, 1, 2:
		return "alive", true
	case 3:
		return "downed", true
	case 4:
		return "dead", true
	}
	return "", false
}

// warnLifeStates adds one warning when a resolved life object carries a state lifeStateName does
// not know.
func (t *hudStatsTracker) warnLifeStates(r *Reader) {
	for i := range r.Header.Players {
		obj, ok := t.lifeOf[i]
		if !ok {
			continue
		}
		for _, w := range t.writes[obj][wire.FieldPlayerLifeState] {
			if _, known := lifeStateName(w.Value); !known {
				hudStatsWarning(r, fmt.Sprintf("PlayerLifeState %d is not a known life state", w.Value))
				return
			}
		}
	}
}

// samples returns every resolved player's health samples, in tick order, with timeSeconds when the
// frame table has the tick.
func (t *hudStatsTracker) samples(r *Reader, action uint32) []TimelineHealthSample {
	out := []TimelineHealthSample{}
	for i, pl := range r.Header.Players {
		obj, ok := t.lifeOf[i]
		if !ok {
			continue
		}
		w := t.writes[obj]
		out = append(out, healthSamples(pl.Username, w[wire.FieldHealth], w[wire.FieldMaxHealth], w[wire.FieldPlayerLifeState], action)...)
	}
	sort.SliceStable(out, func(a, b int) bool { return out[a].Tick < out[b].Tick })
	for i := range out {
		if s, ok := r.frameSecondsAt(out[i].Tick); ok {
			out[i].TimeSeconds = &s
		}
	}
	return out
}

// healthSamples returns one player's samples: one at the action start with the values in force
// then, one per later tick in which Health, MaxHealth or PlayerLifeState changed. Writes before the
// action start (the prep resets among them) are never samples. No sample is made before all three
// values are known and a state has been named; an unknown state keeps the name before it.
func healthSamples(player string, health, maxHealth, state []hudWrite, actionStart uint32) []TimelineHealthSample {
	type change struct {
		hudWrite
		field int // 0 Health, 1 MaxHealth, 2 PlayerLifeState
	}
	var all []change
	for f, ws := range [][]hudWrite{health, maxHealth, state} {
		for _, w := range ws {
			all = append(all, change{w, f})
		}
	}
	sort.SliceStable(all, func(a, b int) bool { return all[a].Tick < all[b].Tick })

	var cur, last [3]uint32
	var known [3]bool
	name, emitted := "", false
	var out []TimelineHealthSample
	emit := func(tick uint32) {
		if !known[0] || !known[1] || !known[2] || name == "" || (emitted && cur == last) {
			return
		}
		out = append(out, TimelineHealthSample{Tick: tick, Player: player, Health: int(cur[0]), MaxHealth: int(cur[1]), State: name})
		last, emitted = cur, true
	}
	// apply takes in every change up to and including tick, from all[i] on, and returns the next i.
	apply := func(i int, tick uint32) int {
		for ; i < len(all) && all[i].Tick <= tick; i++ {
			c := all[i]
			cur[c.field], known[c.field] = c.Value, true
			if n, ok := lifeStateName(c.Value); ok && c.field == 2 {
				name = n
			}
		}
		return i
	}
	i := apply(0, actionStart)
	emit(actionStart)
	for i < len(all) {
		tick := all[i].Tick
		i = apply(i, tick)
		emit(tick)
	}
	return out
}

// healthSeries returns the Health values of a player's resolved life object in HUD order, in the
// form damageTakenFromSeries reads: prelude values first, not started; a stream value is started
// once the HUD clock has a sample, with its phase.
func (t *hudStatsTracker) healthSeries(player int) []healthSample {
	obj, ok := t.lifeOf[player]
	if !ok {
		return nil
	}
	var out []healthSample
	for _, w := range t.writes[obj][wire.FieldHealth] {
		s := healthSample{hp: w.Value}
		if !w.Prelude {
			if phase, _, elapsedMs, ok := t.clock.at(w.Tick); ok {
				s.started, s.phase, s.elapsed = true, phase, float64(elapsedMs)/1000
			}
		}
		out = append(out, s)
	}
	return out
}

// firstActionTick returns the tick the clock's first Action phase starts.
func firstActionTick(c *msClock) (uint32, bool) {
	for _, ph := range c.phases() {
		if ph.Phase == ActionPhase {
			return ph.Tick, true
		}
	}
	return 0, false
}

// resolve maps every object the tracker recorded a write on to its player and slot. An object
// resolves when each reference on its path, from the object up to the PlayerViewModel object, is
// the last its owner made through that field in g (the prelude also holds the objects of the
// previous round and of operators swapped out), each target has the class its field expects, and the
// path ends at a PlayerViewModel object bound to a header player.
func (t *hudStatsTracker) resolve(g *wire.Graph) map[wire.Handle]hudOwner {
	out := map[wire.Handle]hudOwner{}
	for obj := range t.writes {
		if o, ok := t.owner(g, obj); ok {
			out[obj] = o
		}
	}
	return out
}

func (t *hudStatsTracker) owner(g *wire.Graph, obj wire.Handle) (hudOwner, bool) {
	e, ok := lastLink(g, obj)
	switch {
	case !ok:
		return hudOwner{}, false
	case e.Field == wire.FieldPlayerLifeVM:
		if e.Class != wire.ClassPlayerLifeViewModel {
			return hudOwner{}, false
		}
		return t.playerAt(e.Owner, slotNone)
	case e.Field == wire.FieldPrimaryAmmoVM || e.Field == fieldAltAmmoVM:
		if e.Class != wire.ClassWeaponAmmoViewModel {
			return hudOwner{}, false
		}
		// The owner is a slot's weapon, or a slot's gadget: an ability fired through a weapon's
		// alternate ammunition references that weapon's AltAmmoVM object as its own PrimaryAmmoVM.
		slotLink, ok := lastLink(g, e.Owner)
		if !ok {
			return hudOwner{}, false
		}
		return t.slotOwner(g, slotLink)
	default:
		return t.slotOwner(g, e)
	}
}

// slotOwner resolves e, a slot field's reference to a weapon or a gadget, through the loadout.
func (t *hudStatsTracker) slotOwner(g *wire.Graph, e wire.Edge) (hudOwner, bool) {
	slot, ok := slotOfField[e.Field]
	if !ok || !(e.Class == classGadgetViewModel || e.Class == classWeaponViewModel && slot != slotSecondaryGadget) {
		return hudOwner{}, false
	}
	loadout, ok := lastLink(g, e.Owner)
	if !ok || loadout.Field != wire.FieldPlayerLoadoutVM {
		return hudOwner{}, false
	}
	return t.playerAt(loadout.Owner, slot)
}

// playerAt resolves obj when it is a PlayerViewModel object bound to a header player.
func (t *hudStatsTracker) playerAt(obj wire.Handle, slot hudSlot) (hudOwner, bool) {
	if !t.h.isPlayerObject(obj) {
		return hudOwner{}, false
	}
	i, ok := t.h.playerOf(obj)
	return hudOwner{Player: i, Slot: slot}, ok
}

// lastLink returns the reference that last targeted h, ok when it is also the last reference its
// owner made through that field.
func lastLink(g *wire.Graph, h wire.Handle) (wire.Edge, bool) {
	e, ok := g.Parent(h)
	if !ok {
		return e, false
	}
	kids := g.Children(e.Owner)
	for i := len(kids) - 1; i >= 0; i-- {
		if kids[i].Field == e.Field {
			return e, kids[i].Target == h
		}
	}
	return e, false
}

// fallKind is what a fall of a magazine count was read as.
type fallKind int

const (
	fallShot  fallKind = iota // 1 to maxShotFall rounds fired
	fallLarge                 // more than maxShotFall: a burst, a swap or a reset, not told apart
	fallReset                 // undone by a rise in its tick, or with a MagazineSize write there
)

// magFall is one fall of AmmoInWeapon between two consecutive stream writes on one object.
type magFall struct {
	Tick uint32
	N    uint32
	Kind fallKind
}

// magFalls returns the falls of one ammunition object's AmmoInWeapon writes. Prelude writes are
// ignored and the first stream write is a baseline. A fall in a tick in which the count also rises,
// or MagazineSize is written, is a reset or a swap.
func magFalls(mag, magSize []hudWrite) []magFall {
	excused := map[uint32]bool{}
	for _, w := range magSize {
		if !w.Prelude {
			excused[w.Tick] = true
		}
	}
	var stream []hudWrite
	for _, w := range mag {
		if !w.Prelude {
			stream = append(stream, w)
		}
	}
	for i := 1; i < len(stream); i++ {
		if stream[i].Value > stream[i-1].Value {
			excused[stream[i].Tick] = true
		}
	}
	var out []magFall
	for i := 1; i < len(stream); i++ {
		a, b := stream[i-1].Value, stream[i].Value
		if b >= a {
			continue
		}
		f := magFall{Tick: stream[i].Tick, N: a - b}
		switch {
		case excused[f.Tick]:
			f.Kind = fallReset
		case f.N > maxShotFall:
			f.Kind = fallLarge
		}
		out = append(out, f)
	}
	return out
}

// countShots returns the rounds fired from one ammunition object, and the falls too large to count.
func countShots(mag, magSize []hudWrite) (shots, large int) {
	for _, f := range magFalls(mag, magSize) {
		switch f.Kind {
		case fallShot:
			shots += int(f.N)
		case fallLarge:
			large++
		}
	}
	return shots, large
}

// countReloads counts the stream writes of IsReloading 1 whose previous value, prelude included,
// was 0 or absent.
func countReloads(reloading []hudWrite) int {
	n, running := 0, false
	for _, w := range reloading {
		if w.Value == 1 && !running && !w.Prelude {
			n++
		}
		running = w.Value == 1
	}
	return n
}

// countGadgetUses counts the falls of a gadget's Ammo at or after the action start. A rise is
// never a use and takes none back; it only sets a new baseline. Earlier writes, prelude included,
// are baselines only: the evidence does not tell a recharge from a reset at the phase boundary.
func countGadgetUses(ammo []hudWrite, actionStart uint32) int {
	n := 0
	for i := 1; i < len(ammo); i++ {
		w := ammo[i]
		if !w.Prelude && w.Tick >= actionStart && w.Value < ammo[i-1].Value {
			n++
		}
	}
	return n
}
