package main

import (
	"fmt"

	"github.com/redraskal/r6-dissect/dissect"
	"github.com/redraskal/r6-dissect/dissect/wire"
)

func init() {
	register("bans", (*lab).bans)
}

// banLine is the latest state of one ban slot of the HUD ban view model.
type banLine struct {
	Team     int    `json:"team"`
	Slot     int    `json:"slot"`
	State    uint32 `json:"state"`
	Result   uint32 `json:"result"`
	Portrait uint64 `json:"portrait"`           // 0 when the slot has no operator object
	Operator string `json:"operator,omitempty"` // omitted when the portrait is not in the table
	Side     string `json:"side,omitempty"`     // side of the banned operator; omitted when the slot's operator has no is-attacker byte
	Banned   bool   `json:"banned"`             // state 3, result 1 and a portrait: the round JSON lists it
	Source   any    `json:"source"`             // "prelude", or the tick of the stream envelope of the latest write
}

// bans prints one line per ban slot a list reference named, in team-then-slot order. A round without
// the ban view model prints nothing.
func (l *lab) bans(args []string) error {
	path, err := l.parse("bans", args, nil)
	if err != nil {
		return err
	}
	b, lay, err := loadLayout(path)
	if err != nil {
		return err
	}
	view := wire.NewBanView()
	if p, ok := wire.ParsePrelude(b); ok {
		wire.DecodePreludeTLV(b, p, func(t wire.Token) error {
			view.Observe(0, true, t)
			return nil
		})
	}
	if _, err := wire.DecodeTLV(b, lay, func(tick uint32, t wire.Token) error {
		view.Observe(tick, false, t)
		return nil
	}); err != nil {
		return fmt.Errorf("%s: %w", path, err)
	}
	_, slots := view.Slots()
	for _, s := range slots {
		ln := banLine{Team: s.List, Slot: s.Slot, State: s.State, Result: s.Result, Portrait: s.Portrait, Banned: s.Banned()}
		if op, ok := dissect.OperatorByPortrait(s.Portrait); ok {
			ln.Operator = op.String()
		}
		if s.AttackerSeen {
			ln.Side = string(dissect.Defense)
			if s.Attacker {
				ln.Side = string(dissect.Attack)
			}
		}
		if s.Prelude {
			ln.Source = "prelude"
		} else {
			ln.Source = s.Tick
		}
		if err := l.emit(ln); err != nil {
			return err
		}
	}
	return nil
}
