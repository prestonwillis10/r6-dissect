package test

import (
	"fmt"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/redraskal/r6-dissect/dissect"
	"github.com/rs/zerolog"
)

type itemOccurrence struct {
	id       uint64
	slot     dissect.WeaponSlot
	operator dissect.Operator
}

type itemNamesCoverage struct {
	ids           map[uint64]bool
	unnamed       map[itemOccurrence]bool
	idsBySlot     map[dissect.WeaponSlot]map[uint64]bool
	abilityNames  map[dissect.Operator]string
	rounds        int
	loadouts      int
	weaponKills   int
	matchingKills int
}

func newItemNamesCoverage(t *testing.T) *itemNamesCoverage {
	previousLevel := zerolog.GlobalLevel()
	zerolog.SetGlobalLevel(zerolog.Disabled)
	t.Cleanup(func() { zerolog.SetGlobalLevel(previousLevel) })

	return &itemNamesCoverage{
		ids:          make(map[uint64]bool),
		unnamed:      make(map[itemOccurrence]bool),
		idsBySlot:    make(map[dissect.WeaponSlot]map[uint64]bool),
		abilityNames: make(map[dissect.Operator]string),
	}
}

func (c *itemNamesCoverage) checkRound(t *testing.T, r *dissect.Reader, fixture bool) {
	t.Helper()
	c.rounds++
	players := make(map[string]dissect.Player)
	for i, p := range r.Header.Players {
		players[p.Username] = p
		if p.Loadout == nil {
			if p.LoadoutNames != nil {
				t.Errorf("round %d P%d has names without a loadout", c.rounds, i+1)
			}
			continue
		}
		c.loadouts++
		names := dissect.LoadoutNames{}
		if p.LoadoutNames != nil {
			names = *p.LoadoutNames
		}
		slots := []struct {
			slot dissect.WeaponSlot
			id   uint64
			name string
		}{
			{dissect.PrimarySlot, p.Loadout.Primary, names.Primary},
			{dissect.SecondarySlot, p.Loadout.Secondary, names.Secondary},
			{dissect.GadgetSlot, p.Loadout.Gadget, names.Gadget},
			{dissect.AbilitySlot, p.Loadout.Ability, names.Ability},
		}
		for _, s := range slots {
			item, found := dissect.LookupItem(s.id)
			if s.name != item.Name {
				t.Errorf("round %d P%d %s id %d name = %q, want %q", c.rounds, i+1, s.slot, s.id, s.name, item.Name)
			}
			if s.id == 0 {
				continue
			}
			c.ids[s.id] = s.name != ""
			if c.idsBySlot[s.slot] == nil {
				c.idsBySlot[s.slot] = make(map[uint64]bool)
			}
			c.idsBySlot[s.slot][s.id] = true
			if s.name == "" {
				c.unnamed[itemOccurrence{s.id, s.slot, p.Operator}] = true
			}
			gadgetCategory := item.Category == "gadget" || item.Category == "frag" || item.Category == "c4"
			switch s.slot {
			case dissect.GadgetSlot:
				if fixture && !gadgetCategory {
					t.Errorf("fixture gadget %d has category %q", s.id, item.Category)
				}
			case dissect.AbilitySlot:
				selectableGadget := p.Operator == dissect.Striker || p.Operator == dissect.Sentry
				disputed := (p.Operator == dissect.Skopos && s.id == 386098331518) ||
					(p.Operator == dissect.Rauora && s.id == 420075303436)
				switch {
				case selectableGadget:
					if !gadgetCategory {
						t.Errorf("%s ability %d has category %q, want gadget, frag or c4", p.Operator, s.id, item.Category)
					}
				case disputed:
					if found {
						t.Errorf("%s's disputed ability %d has a catalog name", p.Operator, s.id)
					}
				case p.Operator != dissect.Blackbeard && item.Category != "unique_gadget":
					t.Errorf("%s ability %d has category %q, want unique_gadget", p.Operator, s.id, item.Category)
				}
				if old, ok := c.abilityNames[p.Operator]; ok && old != s.name && !selectableGadget {
					t.Errorf("operator %s has two ability names %q and %q", p.Operator, old, s.name)
				}
				c.abilityNames[p.Operator] = s.name
			}
		}
		if names == (dissect.LoadoutNames{}) && p.LoadoutNames != nil {
			t.Errorf("round %d P%d has an empty loadoutNames object", c.rounds, i+1)
		}
	}

	for i, event := range r.MatchFeedback {
		if event.Type != dissect.Kill || event.WeaponID == 0 {
			if event.WeaponName != "" {
				t.Errorf("round %d event %d has a weapon name without a kill weapon id", c.rounds, i)
			}
			continue
		}
		c.weaponKills++
		item, _ := dissect.LookupItem(event.WeaponID)
		if event.WeaponName != item.Name {
			t.Errorf("round %d event %d weapon id %d name = %q, want %q", c.rounds, i, event.WeaponID, event.WeaponName, item.Name)
		}
		p := players[event.Username]
		slot := p.Loadout.Slot(event.WeaponID)
		if slot == "" {
			continue
		}
		c.matchingKills++
		names := dissect.LoadoutNames{}
		if p.LoadoutNames != nil {
			names = *p.LoadoutNames
		}
		name := map[dissect.WeaponSlot]string{
			dissect.PrimarySlot:   names.Primary,
			dissect.SecondarySlot: names.Secondary,
			dissect.GadgetSlot:    names.Gadget,
			dissect.AbilitySlot:   names.Ability,
		}[slot]
		if event.WeaponName != name {
			t.Errorf("round %d event %d disagrees with the matching %s loadout name", c.rounds, i, slot)
		}
	}
}

func (c *itemNamesCoverage) log(t *testing.T) (named, namedAbilities int) {
	t.Helper()
	for _, present := range c.ids {
		if present {
			named++
		}
	}
	for _, name := range c.abilityNames {
		if name != "" {
			namedAbilities++
		}
	}
	t.Logf("%d rounds, %d loadouts, %d/%d loadout ids named, %d/%d operator abilities named, %d/%d kill ids matched a slot",
		c.rounds, c.loadouts, named, len(c.ids), namedAbilities, len(c.abilityNames), c.matchingKills, c.weaponKills)
	t.Logf("distinct ids by slot: primary=%d secondary=%d gadget=%d ability=%d",
		len(c.idsBySlot[dissect.PrimarySlot]), len(c.idsBySlot[dissect.SecondarySlot]),
		len(c.idsBySlot[dissect.GadgetSlot]), len(c.idsBySlot[dissect.AbilitySlot]))
	var unnamed []string
	for item := range c.unnamed {
		unnamed = append(unnamed, fmt.Sprintf("unnamed id %d (%s, %s)", item.id, item.slot, item.operator))
	}
	slices.Sort(unnamed)
	for _, entry := range unnamed {
		t.Log(entry)
	}
	return named, namedAbilities
}

func TestItemNames_Fixtures(t *testing.T) {
	coverage := newItemNamesCoverage(t)
	err := filepath.WalkDir("data/replays/valid", func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || !strings.HasSuffix(path, ".rec") {
			return err
		}
		t.Run(filepath.ToSlash(path), func(t *testing.T) {
			coverage.checkRound(t, readRound(t, path), true)
			withFile(path, func(f *os.File, t *testing.T) {
				r, err := dissect.NewReader(f)
				if err != nil {
					t.Fatal(err)
				}
				if err := r.ReadPartial(); !dissect.Ok(err) {
					t.Fatal(err)
				}
				for i, p := range r.Header.Players {
					if p.LoadoutNames != nil {
						t.Errorf("partial read gave P%d loadout names", i+1)
					}
				}
				for i, event := range r.MatchFeedback {
					if event.WeaponName != "" {
						t.Errorf("partial read gave event %d a weapon name", i)
					}
				}
			})(t)
		})
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	named, namedAbilities := coverage.log(t)
	if coverage.loadouts != 140 || coverage.matchingKills != 102 || coverage.weaponKills != 102 {
		t.Error("want 140 loadouts and 102 kills whose weapon id matches the credited player's loadout")
	}
	if named != 148 || len(coverage.ids) != 149 {
		t.Error("want 148 of 149 distinct loadout ids named")
	}
	if name, seen := coverage.abilityNames[dissect.Skopos]; !seen || name != "" || namedAbilities != 54 || len(coverage.abilityNames) != 55 {
		t.Error("want 54 of 55 operator abilities named, with Skopos unnamed")
	}
}

func TestItemNames_Local(t *testing.T) {
	dirs := os.Getenv("R6_DISSECT_REPLAY_DIRS")
	if dirs == "" {
		t.Skip("R6_DISSECT_REPLAY_DIRS not set")
	}
	coverage := newItemNamesCoverage(t)
	for _, dir := range filepath.SplitList(dirs) {
		files, err := filepath.Glob(filepath.Join(dir, "*.rec"))
		if err != nil || len(files) == 0 {
			t.Fatal("a replay directory has no .rec files")
		}
		for _, file := range files {
			coverage.checkRound(t, readRound(t, file), false)
		}
	}
	named, _ := coverage.log(t)
	if named != 157 || len(coverage.ids) != 159 {
		t.Error("want 157 of 159 distinct loadout ids named")
	}
	wantUnnamed := map[itemOccurrence]bool{
		{386098331518, dissect.AbilitySlot, dissect.Skopos}: true,
		{420075303436, dissect.AbilitySlot, dissect.Rauora}: true,
	}
	if !maps.Equal(coverage.unnamed, wantUnnamed) {
		t.Error("want only the two disputed ability ids for Skopos and Rauora unnamed")
	}
}
