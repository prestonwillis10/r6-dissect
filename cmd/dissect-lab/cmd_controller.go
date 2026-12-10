package main

import (
	"flag"
	"fmt"
	"os"

	"github.com/redraskal/r6-dissect/dissect"
	"github.com/redraskal/r6-dissect/dissect/wire"
	"github.com/rs/zerolog"
)

func init() {
	register("controller", (*lab).controller)
}

// controllerLayouts are the layouts the summary counts parsed entries under when none is detected.
var controllerLayouts = []wire.ControllerLayout{wire.ControllerY11S2}

type controllerLine struct {
	Tick      uint32 `json:"tick"`      // 0 for the Controller prelude entry
	Player    string `json:"player"`    // P1..P10 by header order; "" when the account is not a header player
	Flags     string `json:"flags"`     // u16, 4 hex digits
	Character string `json:"character"` // the entity handle, file byte order
}

type controllerSummary struct {
	Summary    bool     `json:"summary"`
	Entries    int      `json:"entries"`    // non-empty Controller stream entries
	Parsed     int      `json:"parsed"`     // of those, entries that parse to their last byte under layout
	Layout     string   `json:"layout"`     // the detected layout; "" when none
	Prelude    int      `json:"prelude"`    // index of the prelude block used as the Controller prelude entry; -1 when none
	Characters int      `json:"characters"` // distinct handles linked to a header player, collisions removed
	Players    int      `json:"players"`    // header players with at least one character
	Missing    []string `json:"missing"`    // header players without one, P1..P10
	Collisions int      `json:"collisions"` // handles linked to two different header players (dropped)
	NoRecords  int      `json:"noRecords"`  // characters with no record in the Entity channel
}

// controller prints, for each Controller element that carries a character handle, the tick, the
// player as P1..P10, the flags and the handle: the prelude entry first (tick 0), then the stream.
// With --summary it prints one line of counts instead. It does not read the round, only the header.
func (l *lab) controller(args []string) error {
	var summary bool
	path, err := l.parse("controller", args, func(fs *flag.FlagSet) {
		fs.BoolVar(&summary, "summary", false, "print one line of counts instead of the elements")
	})
	if err != nil {
		return err
	}
	players, b, lay, err := loadHeaderLayout(path)
	if err != nil {
		return err
	}
	index := map[uint64]int{}
	for i, p := range players {
		if _, dup := index[p.ID]; !dup && p.ID != 0 {
			index[p.ID] = i
		}
	}
	pname := func(account uint64) string {
		if i, ok := index[account]; ok {
			return fmt.Sprintf("P%d", i+1)
		}
		return ""
	}

	type tickedEntry struct {
		tick uint32
		els  []wire.ControllerElement
	}
	var stream [][]byte
	var ticks []uint32
	if c, ok := lay.Channel("Controller"); ok {
		for _, e := range c.Envelopes {
			stream = append(stream, e.Payload)
			ticks = append(ticks, e.Tick)
		}
	}
	s := controllerSummary{Summary: true, Prelude: -1, Missing: []string{}}
	for _, p := range stream {
		if len(p) > 0 {
			s.Entries++
		}
	}
	layout, detected := wire.DetectControllerLayout(stream)
	counted := controllerLayouts
	if detected {
		s.Layout, counted = layout.String(), []wire.ControllerLayout{layout}
	}
	for _, cl := range counted {
		n := 0
		for _, p := range stream {
			if _, ok := wire.ParseControllerEntry(p, cl); ok {
				n++
			}
		}
		s.Parsed = max(s.Parsed, n)
	}

	var entries []tickedEntry
	if detected {
		for i, blk := range lay.PreludeBlocks {
			els, ok := wire.ParseControllerEntry(b[blk.Start:blk.End], layout)
			if !ok {
				continue
			}
			named := false
			for _, e := range els {
				_, named = index[e.Account]
				if named {
					break
				}
			}
			if named {
				s.Prelude = i
				entries = append(entries, tickedEntry{0, els})
				break
			}
		}
		for i, p := range stream {
			if els, ok := wire.ParseControllerEntry(p, layout); ok {
				entries = append(entries, tickedEntry{ticks[i], els})
			}
		}
	}

	owner := map[wire.Handle]int{}
	dropped := map[wire.Handle]bool{}
	for _, te := range entries {
		for _, e := range te.els {
			if !e.HasCharacter || e.Character.IsNull() {
				continue
			}
			if !summary {
				if err := l.emit(controllerLine{
					Tick: te.tick, Player: pname(e.Account), Flags: fmt.Sprintf("%04x", e.Flags), Character: e.Character.String(),
				}); err != nil {
					return err
				}
			}
			pi, ok := index[e.Account]
			if !ok || dropped[e.Character] {
				continue
			}
			if prev, seen := owner[e.Character]; seen && prev != pi {
				delete(owner, e.Character)
				dropped[e.Character] = true
				continue
			}
			owner[e.Character] = pi
		}
	}
	if !summary {
		return nil
	}

	s.Characters, s.Collisions = len(owner), len(dropped)
	has := map[int]bool{}
	for _, pi := range owner {
		has[pi] = true
	}
	s.Players = len(has)
	for i := range players {
		if !has[i] {
			s.Missing = append(s.Missing, fmt.Sprintf("P%d", i+1))
		}
	}
	recorded := map[wire.Handle]bool{}
	if _, err := wire.DecodeMovement(b, lay, func(g wire.Group) error {
		for _, r := range g.Records {
			if _, ok := owner[r.Entity]; ok {
				recorded[r.Entity] = true
			}
		}
		return nil
	}); err != nil {
		return err
	}
	s.NoRecords = len(owner) - len(recorded)
	return l.emit(s)
}

// loadHeaderLayout reads the header players and the decompressed buffer of one replay and walks it.
func loadHeaderLayout(path string) ([]dissect.Player, []byte, wire.Layout, error) {
	st, err := os.Stat(path)
	if err != nil {
		return nil, nil, wire.Layout{}, err
	}
	if st.IsDir() {
		return nil, nil, wire.Layout{}, usageError("dissect-lab works on one round file")
	}
	f, err := os.Open(path)
	if err != nil {
		return nil, nil, wire.Layout{}, err
	}
	defer f.Close()
	zerolog.SetGlobalLevel(zerolog.Disabled)
	r, err := dissect.NewReader(f)
	if err != nil {
		return nil, nil, wire.Layout{}, fmt.Errorf("%s: %w", path, err)
	}
	b := r.Data()
	lay, err := wire.Walk(b)
	if err != nil {
		return nil, nil, lay, fmt.Errorf("%s: %w", path, err)
	}
	return r.Header.Players, b, lay, nil
}
