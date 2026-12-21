package main

import (
	"flag"
	"fmt"
	"math"
	"os"
	"sort"

	"github.com/redraskal/r6-dissect/dissect"
	"github.com/redraskal/r6-dissect/dissect/wire"
)

func init() {
	register("pawnstate", (*lab).pawnstate)
}

// pawnStateLine is one change of a character's stance, lean, aim or locomotion (the first block of
// each character included), read from its Entity update with wire.ReadAnimState.
type pawnStateLine struct {
	Tick        uint32   `json:"tick"`
	TimeSeconds *float64 `json:"timeSeconds"`
	Player      string   `json:"player"` // P1..P10 by header order
	Character   string   `json:"character"`
	Schema      string   `json:"schema"` // the block's hash in wire order
	Stance      uint32   `json:"stance"`
	Lean        float32  `json:"lean"`
	Aim         bool     `json:"aim"`
	AimBlend    float32  `json:"aimBlend"`
	Locomotion  uint32   `json:"locomotion"`
	Gait        uint32   `json:"gait"`
}

// pawnKillLine is the hit read for one Kill event of the sidecar (--kills). Method is "death" when
// the hit words come from the victim's first dead sample, "latched" when from the last live one, and
// "none" when no hit was read (then zone, side and class are absent, and anchorTick too when no
// channel kill anchors the event).
type pawnKillLine struct {
	Victim     string  `json:"victim"`
	AnchorTick *uint32 `json:"anchorTick,omitempty"`
	Method     string  `json:"method"`
	Zone       *uint32 `json:"zone,omitempty"`
	Side       *uint32 `json:"side,omitempty"`
	Class      *uint32 `json:"class,omitempty"`
	Headshot   *bool   `json:"headshot,omitempty"` // the kill feed's
}

// pawnSummary counts the character state blocks of the round's tag-60 Entity updates.
type pawnSummary struct {
	Summary            bool           `json:"summary"`
	CharacterUpdates   int            `json:"characterUpdates"`   // updates of a character the Controller channel gives a header player
	Blocks             map[string]int `json:"blocks"`             // blocks found in those, by schema in wire order
	UnknownSchema      int            `json:"unknownSchema"`      // of those, blocks wire.ReadAnimState does not read
	NonCharacterBlocks int            `json:"nonCharacterBlocks"` // blocks found in the other updates
	DeathOnsets        int            `json:"deathOnsets"`        // samples that start the dead state, per player
	DownOnsets         int            `json:"downOnsets"`         // samples that start the downed state, per player
}

// labPawnSample is one read block of a player's character, with its seconds of recording time.
type labPawnSample struct {
	tick  uint32
	at    float64
	timed bool
	s     wire.AnimState
}

// pawnstate prints one line per change of stance, lean, aim or locomotion of each character, in
// buffer order. --kills prints one line per Kill event of the sidecar with the hit read again here
// from the blocks, the Timeline channel and the frame table, so the command cross-checks the dissect
// pawn state tracker; --summary prints one line of counts.
func (l *lab) pawnstate(args []string) error {
	var kills, summary bool
	path, err := l.parse("pawnstate", args, func(fs *flag.FlagSet) {
		fs.BoolVar(&kills, "kills", false, "print one line per Kill event instead of the changes")
		fs.BoolVar(&summary, "summary", false, "print one line of counts instead of the changes")
	})
	if err != nil {
		return err
	}
	if kills && summary {
		return usageError("pawnstate takes --kills or --summary, not both")
	}
	r, b, tl, err := readRound(path)
	if err != nil {
		return err
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	lay, err := wire.Walk(b)
	if err != nil {
		return fmt.Errorf("%s: %w", path, err)
	}
	pre, _ := wire.ParsePrelude(b)
	if rows, ok := wire.ParseRegistry(raw); ok {
		pre = pre.WithRegistry(rows)
	}
	players := r.Header.Players
	accounts := make([]uint64, len(players))
	for i, p := range players {
		accounts[i] = p.ID
	}
	characters := wire.LinkControllers(b, lay, pre, accounts).Characters
	tableFirst, table, hasTable := wire.ParseFrameTable(raw)
	seconds := func(tick uint32) (float64, bool) {
		if !hasTable || tick < tableFirst || uint64(tick-tableFirst) >= uint64(len(table)) {
			return 0, false
		}
		return table[tick-tableFirst] - table[0], true
	}

	sum := pawnSummary{Summary: true, Blocks: map[string]int{}}
	samples := map[int][]labPawnSample{}
	last := map[wire.Handle]wire.AnimState{}
	_, err = wire.DecodeMovement(b, lay, func(g wire.Group) error {
		for _, rec := range g.Records {
			if rec.Tag[0] != 0x60 {
				continue
			}
			i, isChar := characters[rec.Entity]
			blk, found := wire.FindAnimBlock(rec.Payload)
			if !isChar {
				if found {
					sum.NonCharacterBlocks++
				}
				continue
			}
			sum.CharacterUpdates++
			if !found {
				continue
			}
			sum.Blocks[blk.Schema.String()]++
			s, ok := wire.ReadAnimState(rec.Payload, blk)
			if !ok {
				sum.UnknownSchema++
				continue
			}
			tick := g.Envelope.Tick
			at, timed := seconds(tick)
			samples[i] = append(samples[i], labPawnSample{tick: tick, at: at, timed: timed, s: s})
			if kills || summary {
				continue
			}
			prev, seen := last[rec.Entity]
			last[rec.Entity] = s
			if seen && prev.Stance == s.Stance && prev.Lean == s.Lean && prev.Aim == s.Aim && prev.Locomotion == s.Locomotion {
				continue
			}
			ln := pawnStateLine{
				Tick: tick, Player: fmt.Sprintf("P%d", i+1), Character: rec.Entity.String(), Schema: s.Schema.String(),
				Stance: s.Stance, Lean: s.Lean, Aim: s.Aim, AimBlend: s.AimBlend, Locomotion: s.Locomotion, Gait: s.Gait,
			}
			if timed {
				ln.TimeSeconds = &at
			}
			if err := l.emit(ln); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return fmt.Errorf("%s: %w", path, err)
	}
	for i := range samples {
		s := samples[i]
		sort.SliceStable(s, func(a, b int) bool { return s[a].tick < s[b].tick })
	}

	switch {
	case summary:
		for _, s := range samples {
			for k := 1; k < len(s); k++ {
				if s[k].s.Dead() && !s[k-1].s.Dead() {
					sum.DeathOnsets++
				}
				if s[k].s.Downed() && !s[k-1].s.Downed() {
					sum.DownOnsets++
				}
			}
		}
		return l.emit(sum)
	case kills:
		return l.pawnKills(players, lay, tl, samples, seconds)
	}
	return nil
}

// pawnKills prints the --kills lines. The anchor is the latest channel kill or team kill of the
// victim's account at most 1.5 s before the event, or the event tick when an entry of the Timeline
// channel does not parse; a hit is read only when the victim's dead state starts within 2 s of it.
func (l *lab) pawnKills(players []dissect.Player, lay wire.Layout, tl *dissect.Timeline, samples map[int][]labPawnSample, seconds func(uint32) (float64, bool)) error {
	index := map[string]int{}
	for i, p := range players {
		if _, dup := index[p.Username]; !dup && p.Username != "" {
			index[p.Username] = i
		}
	}
	events, entries, parsed := wire.TimelineEvents(lay)
	chanOK := entries > 0 && parsed == entries
	for _, e := range tl.Events {
		if e.Type != dissect.Kill {
			continue
		}
		i, ok := index[e.Target]
		if !ok {
			continue
		}
		ln := pawnKillLine{Victim: fmt.Sprintf("P%d", i+1), Method: "none"}
		if hs, ok := e.Data["headshot"].(bool); ok {
			ln.Headshot = &hs
		}
		anchorTick, anchor, ok := e.Tick, 0.0, false
		if at, timed := seconds(e.Tick); timed {
			anchor, ok = at, true
			if chanOK {
				ok = false
				for _, c := range events {
					if (c.Kind != wire.ChanKill && c.Kind != wire.ChanTeamKill) || c.Target != players[i].ID {
						continue
					}
					if cs, timed := seconds(c.Tick); timed && cs <= at && cs >= at-1.5 && (!ok || cs > anchor) {
						anchorTick, anchor, ok = c.Tick, cs, true
					}
				}
			}
		}
		if ok {
			ln.AnchorTick = &anchorTick
			if s := samples[i]; labDeathNear(s, anchor) {
				if hit, method := labKillHit(s, anchor); hit != nil {
					ln.Method, ln.Zone, ln.Side, ln.Class = method, &hit.HitZone, &hit.HitSide, &hit.DamageClass
				}
			}
		}
		if err := l.emit(ln); err != nil {
			return err
		}
	}
	return nil
}

// labDeathNear reports whether a sample within 2 s of the anchor starts the dead state.
func labDeathNear(s []labPawnSample, anchor float64) bool {
	for k := 1; k < len(s); k++ {
		if s[k].s.Dead() && !s[k-1].s.Dead() && s[k].timed && math.Abs(s[k].at-anchor) <= 2 {
			return true
		}
	}
	return false
}

// labKillHit returns the first dead sample in [anchor − 1 s, anchor + 3 s] with a non-zero zone or
// side ("death"), else the last live one in [anchor − 1 s, anchor + 0.15 s] ("latched"), else nil.
func labKillHit(s []labPawnSample, anchor float64) (*wire.AnimState, string) {
	var live *wire.AnimState
	for k := range s {
		x := &s[k]
		if !x.timed || (x.s.HitZone == 0 && x.s.HitSide == 0) || x.at < anchor-1 || x.at > anchor+3 {
			continue
		}
		if x.s.Dead() {
			return &x.s, "death"
		}
		if x.at <= anchor+0.15 {
			live = &x.s
		}
	}
	if live == nil {
		return nil, ""
	}
	return live, "latched"
}
