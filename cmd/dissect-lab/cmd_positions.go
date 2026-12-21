package main

import (
	"encoding/binary"
	"flag"
	"fmt"
	"math"

	"github.com/redraskal/r6-dissect/dissect"
	"github.com/redraskal/r6-dissect/dissect/wire"
)

func init() {
	register("positions", (*lab).positions)
}

// positionLine is one sample of the sidecar's positions, with the player as P1..P10.
type positionLine struct {
	Tick        uint32   `json:"tick"`
	TimeSeconds *float64 `json:"timeSeconds"`
	Player      string   `json:"player"` // P1..P10 by header order; "" when the entity names no header player
	Entity      string   `json:"entity"`
	X           float32  `json:"x"`
	Y           float32  `json:"y"`
	Z           float32  `json:"z"`
	Yaw         float32  `json:"yaw"`
}

// positionSummary counts the transform prefix of the round's Entity update records, read from the
// bytes, and checks the samples.
type positionSummary struct {
	Summary      bool `json:"summary"`
	Updates      int  `json:"updates"`      // update records (tag 60)
	WithPosition int  `json:"withPosition"` // M&0x80 and S&1
	ZeroWord     int  `json:"zeroWord"`     // of those, the u32 after x, y, z is 0
	InRange      int  `json:"inRange"`      // |x|, |y| ≤ 2000, |z| ≤ 500, not (0, 0, 0)
	ExactZero    int  `json:"exactZero"`    // (0, 0, 0)
	WithRotation int  `json:"withRotation"` // M&0x80 and S&2
	UnitQuat     int  `json:"unitQuat"`     // of those, ||q| − 1| ≤ 1e-3
	// Shift1, Shift2 and Shift4 are the shares of position records whose zero word is 0 when the
	// position is read 1, 2 or 4 bytes late (negative controls).
	Shift1           float64 `json:"shift1"`
	Shift2           float64 `json:"shift2"`
	Shift4           float64 `json:"shift4"`
	Characters       int     `json:"characters"`       // character entities of the sidecar
	Samples          int     `json:"samples"`          // position samples of the sidecar
	Over8            int     `json:"over8"`            // consecutive samples of an entity more than 8 m/s apart horizontally
	AttackersOutside bool    `json:"attackersOutside"` // every attacker's first sample is farther from the defenders' first-sample centroid than every defender's
}

// positions prints one line per position sample of the sidecar. --csv prints the same as CSV with
// a header row, for plotting; --summary prints one line of counts instead.
func (l *lab) positions(args []string) error {
	var csv, summary bool
	path, err := l.parse("positions", args, func(fs *flag.FlagSet) {
		fs.BoolVar(&csv, "csv", false, "print CSV with a header row")
		fs.BoolVar(&summary, "summary", false, "print one line of counts instead of the samples")
	})
	if err != nil {
		return err
	}
	if csv && summary {
		return usageError("--csv and --summary are exclusive")
	}
	r, b, tl, err := readRound(path)
	if err != nil {
		return err
	}
	players := r.Header.Players
	pnum := map[string]string{}
	for i, p := range players {
		if _, dup := pnum[p.Username]; !dup && p.Username != "" {
			pnum[p.Username] = fmt.Sprintf("P%d", i+1)
		}
	}
	owner := map[string]string{} // entity → P-number
	for _, e := range tl.Entities {
		if e.Kind == "character" {
			owner[e.ID] = pnum[e.Owner]
		}
	}
	var samples []dissect.TimelinePosition
	if tl.Positions != nil {
		samples = tl.Positions.Samples
	}

	if summary {
		lay, err := wire.Walk(b)
		if err != nil {
			return fmt.Errorf("%s: %w", path, err)
		}
		s, err := transformSummary(b, lay)
		if err != nil {
			return err
		}
		s.Characters, s.Samples = len(owner), len(samples)
		s.Over8, s.AttackersOutside = sampleChecks(r, owner, samples)
		return l.emit(s)
	}

	if csv {
		l.out.WriteString("tick,timeSeconds,player,entity,x,y,z,yaw\n")
	}
	for _, s := range samples {
		ln := positionLine{Tick: s.Tick, TimeSeconds: s.TimeSeconds, Player: owner[s.Entity], Entity: s.Entity, X: s.X, Y: s.Y, Z: s.Z, Yaw: s.Yaw}
		if !csv {
			if err := l.emit(ln); err != nil {
				return err
			}
			continue
		}
		secs := ""
		if s.TimeSeconds != nil {
			secs = fmt.Sprint(*s.TimeSeconds)
		}
		fmt.Fprintf(&l.out, "%d,%s,%s,%s,%v,%v,%v,%v\n", ln.Tick, secs, ln.Player, ln.Entity, ln.X, ln.Y, ln.Z, ln.Yaw)
	}
	return nil
}

func labF32(p []byte, i int) float32 { return math.Float32frombits(binary.LittleEndian.Uint32(p[i:])) }

// transformSummary counts the transform prefix of every Entity update record from the bytes,
// without wire.ParseTransform, so that the checks it makes are measured here.
func transformSummary(b []byte, lay wire.Layout) (positionSummary, error) {
	s := positionSummary{Summary: true}
	var shift [3]int // zero word 0 when read 1, 2, 4 bytes late
	_, err := wire.DecodeMovement(b, lay, func(g wire.Group) error {
		for _, rec := range g.Records {
			if rec.Tag[0] != 0x60 {
				continue
			}
			s.Updates++
			p := rec.Payload
			if len(p) < 2 || p[0]&0x80 == 0 {
				continue
			}
			sub, q := p[1], 2
			if sub&1 != 0 {
				s.WithPosition++
				if len(p) < 18 {
					continue
				}
				x, y, z := labF32(p, 2), labF32(p, 6), labF32(p, 10)
				if binary.LittleEndian.Uint32(p[14:]) == 0 {
					s.ZeroWord++
				}
				for i, k := range []int{1, 2, 4} {
					if len(p) >= 18+k && binary.LittleEndian.Uint32(p[14+k:]) == 0 {
						shift[i]++
					}
				}
				if x == 0 && y == 0 && z == 0 {
					s.ExactZero++
				} else if math.Abs(float64(x)) <= 2000 && math.Abs(float64(y)) <= 2000 && math.Abs(float64(z)) <= 500 {
					s.InRange++
				}
				q = 18
			}
			if sub&2 != 0 {
				s.WithRotation++
				if len(p) < q+16 {
					continue
				}
				var n float64
				for i := 0; i < 4; i++ {
					v := float64(labF32(p, q+4*i))
					n += v * v
				}
				if math.Abs(math.Sqrt(n)-1) <= 1e-3 {
					s.UnitQuat++
				}
			}
		}
		return nil
	})
	if s.WithPosition > 0 {
		s.Shift1 = float64(shift[0]) / float64(s.WithPosition)
		s.Shift2 = float64(shift[1]) / float64(s.WithPosition)
		s.Shift4 = float64(shift[2]) / float64(s.WithPosition)
	}
	return s, err
}

// sampleChecks counts consecutive samples of an entity more than 8 m/s apart horizontally, and
// reports whether every attacker's first sample is farther from the defenders' first-sample
// centroid than every defender's.
func sampleChecks(r *dissect.Reader, owner map[string]string, samples []dissect.TimelinePosition) (int, bool) {
	role := map[string]dissect.TeamRole{}
	for i, p := range r.Header.Players {
		role[fmt.Sprintf("P%d", i+1)] = r.Header.Teams[p.TeamIndex].Role
	}
	type xy struct{ x, y float64 }
	first := map[string]xy{}
	last := map[string]dissect.TimelinePosition{}
	over8 := 0
	for _, s := range samples {
		if who := owner[s.Entity]; who != "" {
			if _, seen := first[who]; !seen {
				first[who] = xy{float64(s.X), float64(s.Y)}
			}
		}
		if prev, seen := last[s.Entity]; seen && s.TimeSeconds != nil && prev.TimeSeconds != nil {
			if dt := *s.TimeSeconds - *prev.TimeSeconds; dt > 0 && math.Hypot(float64(s.X-prev.X), float64(s.Y-prev.Y))/dt > 8 {
				over8++
			}
		}
		last[s.Entity] = s
	}
	var centre xy
	var defenders []xy
	for who, p := range first {
		if role[who] == dissect.Defense {
			defenders = append(defenders, p)
			centre.x, centre.y = centre.x+p.x, centre.y+p.y
		}
	}
	if len(defenders) == 0 {
		return over8, false
	}
	centre.x /= float64(len(defenders))
	centre.y /= float64(len(defenders))
	far := 0.0
	for _, p := range defenders {
		far = math.Max(far, math.Hypot(p.x-centre.x, p.y-centre.y))
	}
	attackers := 0
	for who, p := range first {
		if role[who] == dissect.Attack {
			attackers++
			if math.Hypot(p.x-centre.x, p.y-centre.y) <= far {
				return over8, false
			}
		}
	}
	return over8, attackers > 0
}
