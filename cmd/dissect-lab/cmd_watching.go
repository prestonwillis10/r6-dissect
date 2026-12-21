package main

import (
	"flag"
	"fmt"
	"os"

	"github.com/redraskal/r6-dissect/dissect"
	"github.com/redraskal/r6-dissect/dissect/wire"
)

func init() {
	register("watching", (*lab).watching)
}

// watchingLine is one session of the sidecar's watching key.
type watchingLine struct {
	Player     string             `json:"player"` // P1..P10 by header order
	Entity     string             `json:"entity"`
	StartTick  uint32             `json:"startTick"`
	EndTick    uint32             `json:"endTick"`
	Seconds    *float64           `json:"seconds,omitempty"` // endSeconds − startSeconds; omitted without a frame table
	Phase      dissect.RoundPhase `json:"phase"`
	AfterDeath bool               `json:"afterDeath"`
}

// watchAngleLine is one Controller element carrying view angles (--angles).
type watchAngleLine struct {
	Tick     uint32  `json:"tick"`     // the Controller registry row's first frame for the prelude entry
	Player   string  `json:"player"`   // P1..P10; "" when the account is not a header player
	Observed string  `json:"observed"` // the entity the player looks through at that element; "" when their own character
	Yaw      float32 `json:"yaw"`
	Pitch    float32 `json:"pitch"`
}

// watchSpectatedLine is one Controller element carrying a spectated account (--spectated).
type watchSpectatedLine struct {
	Tick      uint32 `json:"tick"`
	Player    string `json:"player"`
	Spectated string `json:"spectated"` // P1..P10, or "other" when the account is not a header player
}

type watchingSummary struct {
	Summary   bool   `json:"summary"`
	Entries   int    `json:"entries"` // non-empty Controller stream entries
	Parsed    int    `json:"parsed"`  // of those, the most that parse to their last byte under one layout
	Layout    string `json:"layout"`  // "" when none was detected
	Prelude   bool   `json:"prelude"` // a Controller prelude entry was found
	Elements  int    `json:"elements"`
	Observed  int    `json:"observed"`  // elements with a non-null observed entity
	Null      int    `json:"null"`      // elements with a null observed entity
	Angles    int    `json:"angles"`    // elements with view angles
	Spectated int    `json:"spectated"` // elements with a spectated account
	SpecOther int    `json:"specOther"` // of those, accounts that are not header players
	Watching  bool   `json:"watching"`  // the sidecar has the watching key
	Sessions  int    `json:"sessions"`
	After     int    `json:"afterDeath"` // sessions that start after the player's death
}

// controllerEntry is one parsed Controller entry and the tick it is read at.
type controllerEntry struct {
	tick uint32
	els  []wire.ControllerElement
}

// controllerEntries returns the Controller prelude entry, then every non-empty stream entry in buffer
// order. The prelude entry is read at the first frame of its registry row (rule 8 of the rec-extract
// design), which is later than 0 for a channel that opens mid-round. It is read at 0 when the prelude
// has no registry row for that block, since the lab still prints what it can there. Nothing is
// returned when the layout was not detected.
func controllerEntries(b []byte, pre wire.Prelude, link wire.ControllerLink, stream []wire.Envelope) []controllerEntry {
	if !link.Detected {
		return nil
	}
	var entries []controllerEntry
	if link.PreludeBlock >= 0 {
		var first uint32
		if i := link.PreludeBlock; i < len(pre.Registry) && pre.Registry[i].Kind == "Controller" {
			first = pre.Registry[i].First
		}
		els, _ := wire.ParseControllerEntry(pre.Payload(b, link.PreludeBlock), link.Layout)
		entries = append(entries, controllerEntry{first, els})
	}
	for _, e := range stream {
		if len(e.Payload) > 0 {
			els, _ := wire.ParseControllerEntry(e.Payload, link.Layout)
			entries = append(entries, controllerEntry{e.Tick, els})
		}
	}
	return entries
}

// watching prints one line per session of the sidecar's watching key, players as P1..P10.
// --angles prints one line per Controller element with view angles, --spectated one per element with
// a spectated account, and --summary one line of counts. The angles and the spectated account are
// read here from dissect/wire; the sidecar does not carry them.
func (l *lab) watching(args []string) error {
	var angles, spectated, summary bool
	path, err := l.parse("watching", args, func(fs *flag.FlagSet) {
		fs.BoolVar(&angles, "angles", false, "print one line per Controller element with view angles")
		fs.BoolVar(&spectated, "spectated", false, "print one line per Controller element with a spectated account")
		fs.BoolVar(&summary, "summary", false, "print one line of counts")
	})
	if err != nil {
		return err
	}
	modes := 0
	for _, m := range []bool{angles, spectated, summary} {
		if m {
			modes++
		}
	}
	if modes > 1 {
		return usageError("--angles, --spectated and --summary are exclusive")
	}
	r, b, tl, err := readRound(path)
	if err != nil {
		return err
	}
	players := r.Header.Players
	byName := map[string]string{}
	accounts := make([]uint64, len(players))
	index := map[uint64]int{}
	for i, p := range players {
		accounts[i] = p.ID
		if _, dup := byName[p.Username]; !dup {
			byName[p.Username] = fmt.Sprintf("P%d", i+1)
		}
		if _, dup := index[p.ID]; !dup && p.ID != 0 {
			index[p.ID] = i
		}
	}
	pname := func(account uint64) (string, bool) {
		if i, ok := index[account]; ok {
			return fmt.Sprintf("P%d", i+1), true
		}
		return "", false
	}

	if !angles && !spectated && !summary {
		if tl.Watching == nil {
			return nil
		}
		for _, s := range tl.Watching.Sessions {
			ln := watchingLine{
				Player: byName[s.Player], Entity: s.Entity, StartTick: s.StartTick, EndTick: s.EndTick,
				Phase: s.Phase, AfterDeath: s.AfterDeath,
			}
			if s.StartSeconds != nil && s.EndSeconds != nil {
				d := *s.EndSeconds - *s.StartSeconds
				ln.Seconds = &d
			}
			if err := l.emit(ln); err != nil {
				return err
			}
		}
		return nil
	}

	lay, err := wire.Walk(b)
	if err != nil {
		return fmt.Errorf("%s: %w", path, err)
	}
	pre, _ := wire.ParsePrelude(b)
	raw, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	if rows, ok := wire.ParseRegistry(raw); ok {
		pre = pre.WithRegistry(rows)
	}
	link := wire.LinkControllers(b, lay, pre, accounts)
	c, _ := lay.Channel("Controller")
	entries := controllerEntries(b, pre, link, c.Envelopes)

	s := watchingSummary{Summary: true, Entries: link.Entries, Parsed: link.Parsed, Prelude: link.PreludeBlock >= 0}
	if link.Detected {
		s.Layout = link.Layout.String()
	}
	current := map[uint64]wire.Handle{}
	for _, en := range entries {
		for _, e := range en.els {
			s.Elements++
			if e.HasObserved {
				current[e.Account] = e.Observed
				if e.Observed.IsNull() {
					s.Null++
				} else {
					s.Observed++
				}
			}
			p, _ := pname(e.Account)
			if e.HasAngles {
				s.Angles++
				if angles {
					ln := watchAngleLine{Tick: en.tick, Player: p, Yaw: e.Yaw, Pitch: e.Pitch}
					h := current[e.Account]
					owner, isChar := link.Characters[h]
					pi, inHeader := index[e.Account]
					if !h.IsNull() && !(isChar && inHeader && owner == pi) {
						ln.Observed = h.String()
					}
					if err := l.emit(ln); err != nil {
						return err
					}
				}
			}
			if e.HasSpectated {
				s.Spectated++
				who, ok := pname(e.Spectated)
				if !ok {
					who = "other"
					s.SpecOther++
				}
				if spectated {
					if err := l.emit(watchSpectatedLine{Tick: en.tick, Player: p, Spectated: who}); err != nil {
						return err
					}
				}
			}
		}
	}
	if !summary {
		return nil
	}
	if w := tl.Watching; w != nil {
		s.Watching, s.Sessions = true, len(w.Sessions)
		for _, ses := range w.Sessions {
			if ses.AfterDeath {
				s.After++
			}
		}
	}
	return l.emit(s)
}
