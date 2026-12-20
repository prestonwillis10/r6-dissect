package main

import (
	"encoding/hex"
	"flag"

	"github.com/redraskal/r6-dissect/dissect"
	"github.com/redraskal/r6-dissect/dissect/wire"
)

func init() {
	register("bombsite", (*lab).bombsite)
}

// bombSiteLine is the round's bomb site as the timeline sidecar has it. BombSite is absent when the
// sidecar has no bombSite (not a Bomb round, a build before Y11S2 build 9838928, or a layout the
// tracker does not recognise).
type bombSiteLine struct {
	Map      dissect.Map               `json:"map"`
	GameMode dissect.GameMode          `json:"gamemode"`
	BombSite *dissect.TimelineBombSite `json:"bombSite,omitempty"`
}

// bombUpdateLine is one Entity channel record on an active bomb (--updates).
type bombUpdateLine struct {
	Tick    uint32 `json:"tick"`
	Entity  string `json:"entity"`
	Len     int    `json:"len"` // L: the tag and the payload
	Payload string `json:"payload"`
}

// bombsite prints one line: the map, the game mode and the sidecar's bombSite. --updates adds one
// line per Entity channel record on the two active bombs, in buffer order.
func (l *lab) bombsite(args []string) error {
	var updates bool
	path, err := l.parse("bombsite", args, func(fs *flag.FlagSet) {
		fs.BoolVar(&updates, "updates", false, "add one line per Entity record on the two active bombs")
	})
	if err != nil {
		return err
	}
	r, b, tl, err := readRound(path)
	if err != nil {
		return err
	}
	if err := l.emit(bombSiteLine{Map: r.Header.Map, GameMode: r.Header.GameMode, BombSite: tl.BombSite}); err != nil {
		return err
	}
	if !updates || tl.BombSite == nil {
		return nil
	}
	active := map[string]bool{}
	for _, bomb := range tl.BombSite.Bombs {
		active[bomb.Entity] = true
	}
	lay, err := wire.Walk(b)
	if err != nil {
		return err
	}
	_, err = wire.DecodeMovement(b, lay, func(g wire.Group) error {
		for _, rec := range g.Records {
			id := rec.Entity.String()
			if !active[id] {
				continue
			}
			if err := l.emit(bombUpdateLine{Tick: g.Envelope.Tick, Entity: id, Len: len(rec.Tag) + len(rec.Payload), Payload: hex.EncodeToString(rec.Payload)}); err != nil {
				return err
			}
		}
		return nil
	})
	return err
}
