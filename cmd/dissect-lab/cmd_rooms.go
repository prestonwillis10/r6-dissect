package main

import (
	"flag"
	"fmt"
)

func init() {
	register("rooms", (*lab).rooms)
}

// roomLine is one change of the timeline's rooms.changes.
type roomLine struct {
	Tick        uint32   `json:"tick"`
	TimeSeconds *float64 `json:"timeSeconds,omitempty"`
	Player      string   `json:"player"` // P1..P10 by header order
	Via         string   `json:"via"`    // "body" | "device"
	Room        string   `json:"room"`   // "" when the HUD stopped showing a room
}

type roomsSummary struct {
	Rooms         bool `json:"rooms"`         // the sidecar has a rooms key
	BodyChanges   int  `json:"bodyChanges"`   // changes to a non-empty name, via body
	DeviceChanges int  `json:"deviceChanges"` // the same, via device
}

// rooms prints one line per room change of the round's timeline sidecar (rooms.changes), naming
// players P1…P10 by header order; --summary prints one line of counts instead. A round whose HUD
// wrote no room name (Y11S3) has no rooms key: no change lines, and rooms false in the summary.
func (l *lab) rooms(args []string) error {
	var summary bool
	path, err := l.parse("rooms", args, func(fs *flag.FlagSet) {
		fs.BoolVar(&summary, "summary", false, "print one line of counts instead of the changes")
	})
	if err != nil {
		return err
	}
	r, _, tl, err := readRound(path)
	if err != nil {
		return err
	}
	labels := map[string]string{}
	for i, p := range r.Header.Players {
		if p.Username != "" {
			labels[p.Username] = fmt.Sprintf("P%d", i+1)
		}
	}
	s := roomsSummary{Rooms: tl.Rooms != nil}
	if tl.Rooms != nil {
		for _, c := range tl.Rooms.Changes {
			switch {
			case c.Room == "":
			case c.Via == "body":
				s.BodyChanges++
			case c.Via == "device":
				s.DeviceChanges++
			}
			if summary {
				continue
			}
			label, ok := labels[c.Player]
			if !ok {
				label = "unknown" // never the username
			}
			ln := roomLine{Tick: c.Tick, TimeSeconds: c.TimeSeconds, Player: label, Via: c.Via, Room: c.Room}
			if err := l.emit(ln); err != nil {
				return err
			}
		}
	}
	if summary {
		return l.emit(s)
	}
	return nil
}
