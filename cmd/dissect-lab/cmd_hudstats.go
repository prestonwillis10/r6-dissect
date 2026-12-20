package main

import (
	"flag"
	"fmt"

	"github.com/redraskal/r6-dissect/dissect"
	"github.com/redraskal/r6-dissect/dissect/wire"
)

func init() {
	register("hudstats", (*lab).hudstats)
}

// HUD ids that pass only the CRC check; dissect/hudstats.go holds the same numbers.
var (
	labClassWeapon    = wire.ClassID{0x0e, 0xaa, 0x2b, 0xe0} // WeaponViewModel
	labClassGadget    = wire.ClassID{0x9f, 0x44, 0x69, 0x0a} // GadgetViewModel
	labFieldAltAmmoVM = wire.FieldID{0x2f, 0x4c, 0x6e, 0x7b} // AltAmmoVM
)

// hudStatsLine is one player's HUD stats. The eight counts are stats[].hud of the round output and
// are absent when it is; largeDrops and resets are recomputed here from the wire tokens.
type hudStatsLine struct {
	Player string `json:"player"` // P1..P10 by header order
	*dissect.PlayerHUDStats
	LargeDrops int `json:"largeDrops"` // magazine falls over 5 between two writes: not counted as shots
	Resets     int `json:"resets"`     // falls undone by a rise in their tick, or with a MagazineSize write there
}

// hudTeamsLine is the result code of each header team, null when not read.
type hudTeamsLine struct {
	Teams []*int `json:"teams"`
}

// hudSampleLine is one sample of the timeline's health.samples, the player as a P label.
type hudSampleLine struct {
	Tick        uint32   `json:"tick"`
	TimeSeconds *float64 `json:"timeSeconds,omitempty"`
	Player      string   `json:"player"`
	Health      int      `json:"health"`
	MaxHealth   int      `json:"maxHealth"`
	State       string   `json:"state"`
}

// hudstats prints one line per header player with its HUD stats and the magazine falls the stats
// leave out, then the teams' result codes; --samples prints the health samples instead. The counts,
// codes and samples are the exported output; the falls are recomputed from wire tokens, with the
// binding of objects to players rebuilt as hud does and each ammunition object resolved through the
// last reference at every level, as the HUD stats tracker does.
func (l *lab) hudstats(args []string) error {
	var samples bool
	path, err := l.parse("hudstats", args, func(fs *flag.FlagSet) {
		fs.BoolVar(&samples, "samples", false, "print the health samples instead of the counts")
	})
	if err != nil {
		return err
	}
	r, b, tl, err := readRound(path)
	if err != nil {
		return err
	}
	label := map[string]string{}
	for i, p := range r.Header.Players {
		label[p.Username] = fmt.Sprintf("P%d", i+1)
	}
	if samples {
		if tl.Health == nil {
			return fmt.Errorf("%s: no health samples", path)
		}
		for _, s := range tl.Health.Samples {
			ln := hudSampleLine{Tick: s.Tick, TimeSeconds: s.TimeSeconds, Player: label[s.Player], Health: s.Health, MaxHealth: s.MaxHealth, State: s.State}
			if err := l.emit(ln); err != nil {
				return err
			}
		}
		return nil
	}
	large, resets, err := magazineFalls(b, r.Header.Players)
	if err != nil {
		return fmt.Errorf("%s: %w", path, err)
	}
	stats := r.PlayerStats()
	for i := range r.Header.Players {
		ln := hudStatsLine{Player: fmt.Sprintf("P%d", i+1), LargeDrops: large[i], Resets: resets[i]}
		if i < len(stats) {
			ln.PlayerHUDStats = stats[i].HUD
		}
		if err := l.emit(ln); err != nil {
			return err
		}
	}
	teams := hudTeamsLine{}
	for _, t := range r.Header.Teams {
		teams.Teams = append(teams.Teams, t.ResultCode)
	}
	return l.emit(teams)
}

// magazineFalls returns, per header player, the falls of AmmoInWeapon over 5 that are not resets,
// and the resets, on the ammunition objects of the player's loadout.
func magazineFalls(b []byte, players []dissect.Player) (large, resets []int, err error) {
	lay, err := wire.Walk(b)
	if err != nil {
		return nil, nil, err
	}
	pre, _ := wire.ParsePrelude(b)
	hb := newHUDBinding(players)
	type write struct{ tick, v uint32 }
	mags := map[wire.Handle][]write{}
	magSizeTicks := map[wire.Handle]map[uint32]bool{}
	observe := func(tick uint32, prelude bool, t wire.Token) {
		hb.add(tick, t)
		if prelude || !t.Op.IsValue() {
			return
		}
		v, ok := t.Uint32()
		if !ok {
			return
		}
		switch t.Field {
		case wire.FieldAmmoInWeapon:
			mags[t.Object] = append(mags[t.Object], write{tick, v})
		case wire.FieldMagazineSize:
			if magSizeTicks[t.Object] == nil {
				magSizeTicks[t.Object] = map[uint32]bool{}
			}
			magSizeTicks[t.Object][tick] = true
		}
	}
	wire.DecodePreludeTLV(b, pre, func(t wire.Token) error { observe(0, true, t); return nil })
	if _, err := wire.DecodeTLV(b, lay, func(tick uint32, t wire.Token) error { observe(tick, false, t); return nil }); err != nil {
		return nil, nil, err
	}
	large, resets = make([]int, len(players)), make([]int, len(players))
	for obj, ws := range mags {
		i, ok := hb.ammoOwner(obj)
		if !ok {
			continue
		}
		excused := magSizeTicks[obj]
		if excused == nil {
			excused = map[uint32]bool{}
		}
		for k := 1; k < len(ws); k++ {
			if ws[k].v > ws[k-1].v {
				excused[ws[k].tick] = true
			}
		}
		for k := 1; k < len(ws); k++ {
			switch fall := int64(ws[k-1].v) - int64(ws[k].v); {
			case fall <= 0:
			case excused[ws[k].tick]:
				resets[i]++
			case fall > 5:
				large[i]++
			}
		}
	}
	return large, resets, nil
}

// lastLink returns the reference that last targeted h, ok when it is also the last reference its
// owner made through that field.
func (hb *hudBinding) lastLink(h wire.Handle) (wire.Edge, bool) {
	e, ok := hb.g.Parent(h)
	if !ok {
		return e, false
	}
	kids := hb.g.Children(e.Owner)
	for i := len(kids) - 1; i >= 0; i-- {
		if kids[i].Field == e.Field {
			return e, kids[i].Target == h
		}
	}
	return e, false
}

// ammoOwner resolves an ammunition object to its header player: ammunition ← PrimaryAmmoVM or
// AltAmmoVM ← a slot's weapon or gadget ← the loadout ← PlayerLoadoutVM ← a bound PlayerViewModel
// object, each the last reference of its field.
func (hb *hudBinding) ammoOwner(obj wire.Handle) (int, bool) {
	a, ok := hb.lastLink(obj)
	if !ok || a.Class != wire.ClassWeaponAmmoViewModel || (a.Field != wire.FieldPrimaryAmmoVM && a.Field != labFieldAltAmmoVM) {
		return 0, false
	}
	s, ok := hb.lastLink(a.Owner)
	switch {
	case !ok:
		return 0, false
	case s.Field == wire.FieldSecondaryGadgetVM:
		ok = s.Class == labClassGadget
	case s.Field == wire.FieldPrimaryWeaponVM || s.Field == wire.FieldSecondaryWeaponVM || s.Field == wire.FieldOperatorAbilityVM:
		ok = s.Class == labClassGadget || s.Class == labClassWeapon
	default:
		ok = false
	}
	if !ok {
		return 0, false
	}
	lo, ok := hb.lastLink(s.Owner)
	if !ok || lo.Field != wire.FieldPlayerLoadoutVM || !hb.isPlayerObject(lo.Owner) {
		return 0, false
	}
	return hb.bound[lo.Owner], true
}
