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

// controllerLine is one wire.ControllerAssignment.
type controllerLine struct {
	Tick      uint32 `json:"tick"`      // 0 for the Controller prelude entry
	Player    string `json:"player"`    // P1..P10 by header order; "" when the account is not a header player
	Flags     string `json:"flags"`     // u16, 4 hex digits
	Character string `json:"character"` // the entity handle, file byte order
}

type controllerSummary struct {
	Summary    bool     `json:"summary"`
	Entries    int      `json:"entries"`    // non-empty Controller stream entries
	Parsed     int      `json:"parsed"`     // of those, the most that parse to their last byte under one layout
	Layout     string   `json:"layout"`     // the detected layout; "" when none
	Prelude    int      `json:"prelude"`    // index of the prelude block read as the Controller prelude entry; -1 when none
	Characters int      `json:"characters"` // distinct handles linked to a header player, collisions left out
	Players    int      `json:"players"`    // header players with at least one character
	Missing    []string `json:"missing"`    // header players without one, P1..P10
	Collisions int      `json:"collisions"` // handles given to two different header players (left out)
	NoRecords  int      `json:"noRecords"`  // characters with no record in the Entity channel
	LastTick   uint32   `json:"lastTick"`   // the prelude trailer's last tick; 0 without a prelude
}

// characterLine describes one character handle (--characters).
type characterLine struct {
	Player      string `json:"player"`
	Operator    string `json:"operator"`
	Character   string `json:"character"`
	Assigned    uint32 `json:"assigned"` // tick of the first assignment (0: the prelude entry)
	Flags       string `json:"flags"`    // flags of that assignment
	Records     int    `json:"records"`  // Entity channel records of the handle
	FirstRecord uint32 `json:"firstRecord"`
	LastRecord  uint32 `json:"lastRecord"`
	// NextAssigned is the tick at which the same player is next given a different handle; omitted
	// when that never happens. RecordsAfterNext counts this handle's records after that tick.
	NextAssigned     *uint32 `json:"nextAssigned,omitempty"`
	RecordsAfterNext *int    `json:"recordsAfterNext,omitempty"`
	// Reassigned lists the later ticks at which the player is given this handle again after another.
	Reassigned []uint32 `json:"reassigned,omitempty"`
}

// controller prints one line per wire.ControllerAssignment: the tick (0 for the prelude entry), the
// player as P1..P10, the flags and the handle. --summary prints one line of counts instead;
// --characters prints one line per character handle with its Entity channel records.
func (l *lab) controller(args []string) error {
	var summary, characters bool
	path, err := l.parse("controller", args, func(fs *flag.FlagSet) {
		fs.BoolVar(&summary, "summary", false, "print one line of counts instead of the assignments")
		fs.BoolVar(&characters, "characters", false, "print one line per character handle instead of the assignments")
	})
	if err != nil {
		return err
	}
	if summary && characters {
		return usageError("--summary and --characters are exclusive")
	}
	players, b, lay, err := loadHeaderLayout(path)
	if err != nil {
		return err
	}
	accounts := make([]uint64, len(players))
	index := map[uint64]int{}
	for i, p := range players {
		accounts[i] = p.ID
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
	pre, _ := wire.ParsePrelude(b)
	link := wire.LinkControllers(b, lay, pre, accounts)

	if !summary && !characters {
		for _, a := range link.Assignments {
			if err := l.emit(controllerLine{Tick: a.Tick, Player: pname(a.Account), Flags: fmt.Sprintf("%04x", a.Flags), Character: a.Character.String()}); err != nil {
				return err
			}
		}
		return nil
	}

	records := map[wire.Handle]*characterRecords{}
	for h := range link.Characters {
		records[h] = &characterRecords{}
	}
	if _, err := wire.DecodeMovement(b, lay, func(g wire.Group) error {
		for _, r := range g.Records {
			if c := records[r.Entity]; c != nil {
				if c.n == 0 {
					c.first = g.Envelope.Tick
				}
				c.n, c.last = c.n+1, g.Envelope.Tick
				c.ticks = append(c.ticks, g.Envelope.Tick)
			}
		}
		return nil
	}); err != nil {
		return err
	}

	if summary {
		s := controllerSummary{
			Summary: true, Entries: link.Entries, Parsed: link.Parsed, Prelude: link.PreludeBlock,
			Characters: len(link.Characters), Collisions: len(link.Collisions), Missing: []string{}, LastTick: pre.LastTick,
		}
		if link.Detected {
			s.Layout = link.Layout.String()
		}
		has := map[int]bool{}
		for _, i := range link.Characters {
			has[i] = true
		}
		s.Players = len(has)
		for i := range players {
			if !has[i] {
				s.Missing = append(s.Missing, fmt.Sprintf("P%d", i+1))
			}
		}
		for _, c := range records {
			if c.n == 0 {
				s.NoRecords++
			}
		}
		return l.emit(s)
	}

	return l.emitControllerCharacters(players, index, link, records)
}

type characterRecords struct {
	n           int
	first, last uint32
	ticks       []uint32
}

// emitControllerCharacters lists each handle in the order it was assigned to its owner.
func (l *lab) emitControllerCharacters(players []dissect.Player, index map[uint64]int, link wire.ControllerLink, records map[wire.Handle]*characterRecords) error {
	seen := map[wire.Handle]bool{}
	for k, a := range link.Assignments {
		pi, linked := link.Characters[a.Character]
		if ai, ok := index[a.Account]; !linked || seen[a.Character] || !ok || ai != pi {
			continue
		}
		seen[a.Character] = true
		c := records[a.Character]
		ln := characterLine{
			Player: fmt.Sprintf("P%d", pi+1), Operator: players[pi].Operator.String(), Character: a.Character.String(),
			Assigned: a.Tick, Flags: fmt.Sprintf("%04x", a.Flags), Records: c.n, FirstRecord: c.first, LastRecord: c.last,
		}
		other := false
		for _, later := range link.Assignments[k+1:] {
			if later.Account != a.Account {
				continue
			}
			if later.Character != a.Character && ln.NextAssigned == nil {
				next, after := later.Tick, 0
				for _, t := range c.ticks {
					if t > next {
						after++
					}
				}
				ln.NextAssigned, ln.RecordsAfterNext = &next, &after
			}
			if later.Character != a.Character {
				other = true
			} else if other {
				ln.Reassigned = append(ln.Reassigned, later.Tick)
			}
		}
		if err := l.emit(ln); err != nil {
			return err
		}
	}
	return nil
}

// loadHeaderLayout reads one replay (timeline off) and returns its header players, its decompressed
// buffer and the buffer's layout. The round is read so that the players' operators are known.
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
	b := r.Data() // only available before Read
	if err := r.Read(); !dissect.Ok(err) {
		return nil, nil, wire.Layout{}, fmt.Errorf("%s: %w", path, err)
	}
	lay, err := wire.Walk(b)
	if err != nil {
		return nil, nil, lay, fmt.Errorf("%s: %w", path, err)
	}
	return r.Header.Players, b, lay, nil
}
