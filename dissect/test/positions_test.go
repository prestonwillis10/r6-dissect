package test

import (
	"encoding/binary"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"

	"github.com/redraskal/r6-dissect/dissect"
	wire "github.com/redraskal/r6-dissect/dissect/wire"
	"github.com/rs/zerolog"
)

// transformStats counts the raw transform prefix of a round's Entity update records (tag 60), read
// here from the bytes without wire.ParseTransform so that its checks are measured, not assumed.
type transformStats struct {
	updates       int // update records
	withTransform int // M&0x80
	withPosition  int // M&0x80 and S&1
	zeroWord      int // of those, the u32 after x, y, z is 0
	inRange       int // |x|, |y| ≤ 2000, |z| ≤ 500, not (0, 0, 0)
	exactZero     int // (0, 0, 0)
	quats         int // M&0x80 and S&2
	unitQuat      int // ||q| − 1| ≤ 1e-3
	masks         map[byte]int
}

func (s *transformStats) add(o transformStats) {
	s.updates += o.updates
	s.withTransform += o.withTransform
	s.withPosition += o.withPosition
	s.zeroWord += o.zeroWord
	s.inRange += o.inRange
	s.exactZero += o.exactZero
	s.quats += o.quats
	s.unitQuat += o.unitQuat
	if s.masks == nil {
		s.masks = map[byte]int{}
	}
	for m, n := range o.masks {
		s.masks[m] += n
	}
}

func rawF32(p []byte, i int) float32 { return math.Float32frombits(binary.LittleEndian.Uint32(p[i:])) }

func countTransforms(t *testing.T, b []byte) transformStats {
	t.Helper()
	l, err := wire.Walk(b)
	if err != nil {
		t.Fatal(err)
	}
	st := transformStats{masks: map[byte]int{}}
	if _, err := wire.DecodeMovement(b, l, func(g wire.Group) error {
		for _, rec := range g.Records {
			if rec.Tag[0] != 0x60 {
				continue
			}
			st.updates++
			p := rec.Payload
			if len(p) < 2 || p[0]&0x80 == 0 {
				continue
			}
			st.withTransform++
			s, q := p[1], 2
			if s&1 != 0 {
				st.withPosition++
				st.masks[p[0]]++
				if len(p) < 18 {
					continue
				}
				x, y, z := rawF32(p, 2), rawF32(p, 6), rawF32(p, 10)
				if binary.LittleEndian.Uint32(p[14:]) == 0 {
					st.zeroWord++
				}
				if x == 0 && y == 0 && z == 0 {
					st.exactZero++
				} else if math.Abs(float64(x)) <= 2000 && math.Abs(float64(y)) <= 2000 && math.Abs(float64(z)) <= 500 {
					st.inRange++
				}
				q = 18
			}
			if s&2 != 0 {
				st.quats++
				if len(p) < q+16 {
					continue
				}
				var n float64
				for i := 0; i < 4; i++ {
					v := float64(rawF32(p, q+4*i))
					n += v * v
				}
				if math.Abs(math.Sqrt(n)-1) <= 1e-3 {
					st.unitQuat++
				}
			}
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	return st
}

// positionRound is one round read with the timeline on, with its frame table span and its raw counts.
type positionRound struct {
	r    *dissect.Reader
	tl   *dissect.Timeline
	span float64 // seconds from the first to the last frame of the table
	raw  transformStats
}

// quietLogs silences the reader's log, which names players, for the rest of the test.
func quietLogs(t *testing.T) {
	previous := zerolog.GlobalLevel()
	zerolog.SetGlobalLevel(zerolog.Disabled)
	t.Cleanup(func() { zerolog.SetGlobalLevel(previous) })
}

func readPositionRound(t *testing.T, path string) positionRound {
	t.Helper()
	f, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	r, err := dissect.NewReader(f)
	if err != nil {
		t.Fatal(err)
	}
	r.EnableTimeline()
	out := positionRound{r: r, raw: countTransforms(t, r.Data())} // Data is only available before Read
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if _, secs, ok := wire.ParseFrameTable(raw); ok && len(secs) > 1 { // the table is in the raw file
		out.span = secs[len(secs)-1] - secs[0]
	}
	if err := r.Read(); !dissect.Ok(err) {
		t.Fatal(err)
	}
	if out.tl, err = r.Timeline(); err != nil {
		t.Fatalf("%s: timeline: %v", path, err)
	}
	return out
}

// positionCheck is what the sample checks found in one round.
type positionCheck struct {
	entities         map[string]string // sampled entity → owner
	owners           map[string]int    // owner → samples
	afterDeath       int               // samples of a player after their death tick
	pairs, over8     int               // consecutive samples of an entity; of those, over 8 m/s horizontally
	attackersOutside bool              // every attacker's first sample is farther from the defenders' first-sample centroid than every defender's
	bad              []string          // samples that are not finite, have no time, a yaw out of range, or name no character
}

func checkPositions(r *dissect.Reader, tl *dissect.Timeline) positionCheck {
	c := positionCheck{entities: map[string]string{}, owners: map[string]int{}}
	character := map[string]string{}
	for _, e := range tl.Entities {
		if e.Kind == "character" {
			character[e.ID] = e.Owner
		}
	}
	death := map[string]uint32{}
	dies := func(who string, tick uint32) {
		if d, ok := death[who]; !ok || tick < d {
			death[who] = tick
		}
	}
	for _, e := range tl.Events {
		switch {
		case e.Type == dissect.Kill && e.Target != "":
			dies(e.Target, e.Tick)
		case e.Type == dissect.Death && e.Actor != "":
			dies(e.Actor, e.Tick)
		}
	}
	role := map[string]dissect.TeamRole{}
	for _, p := range r.Header.Players {
		role[p.Username] = r.Header.Teams[p.TeamIndex].Role
	}
	type xy struct{ x, y float64 }
	first := map[string]xy{}
	last := map[string]dissect.TimelinePosition{}
	for i, s := range tl.Positions.Samples {
		owner, ok := character[s.Entity]
		finite := true
		for _, v := range []float32{s.X, s.Y, s.Z, s.Yaw} {
			finite = finite && !math.IsNaN(float64(v)) && !math.IsInf(float64(v), 0)
		}
		if !ok || !finite || s.TimeSeconds == nil || s.Yaw <= -180 || s.Yaw > 180 {
			c.bad = append(c.bad, fmt.Sprintf("sample %d %+v", i, s))
			continue
		}
		c.entities[s.Entity] = owner
		c.owners[owner]++
		if d, dead := death[owner]; dead && s.Tick > d {
			c.afterDeath++
		}
		if _, seen := first[owner]; !seen {
			first[owner] = xy{float64(s.X), float64(s.Y)}
		}
		if prev, seen := last[s.Entity]; seen {
			c.pairs++
			if dt := *s.TimeSeconds - *prev.TimeSeconds; dt > 0 && math.Hypot(float64(s.X-prev.X), float64(s.Y-prev.Y))/dt > 8 {
				c.over8++
			}
		}
		last[s.Entity] = s
	}
	var centre xy
	var defenders []xy
	for who, p := range first {
		if role[who] == dissect.Defense {
			defenders = append(defenders, p)
			centre.x += p.x
			centre.y += p.y
		}
	}
	if len(defenders) == 0 {
		return c
	}
	centre.x /= float64(len(defenders))
	centre.y /= float64(len(defenders))
	far := 0.0
	for _, p := range defenders {
		far = math.Max(far, math.Hypot(p.x-centre.x, p.y-centre.y))
	}
	attackers := 0
	c.attackersOutside = true
	for who, p := range first {
		if role[who] == dissect.Attack {
			attackers++
			c.attackersOutside = c.attackersOutside && math.Hypot(p.x-centre.x, p.y-centre.y) > far
		}
	}
	c.attackersOutside = c.attackersOutside && attackers > 0
	return c
}

func TestTimeline_Positions(t *testing.T) {
	quietLogs(t)
	for _, path := range timelineFixtures(t, "Y11S2", "Y11S3") {
		t.Run(filepath.Base(path), func(t *testing.T) {
			pr := readPositionRound(t, path)
			pos := pr.tl.Positions
			if pos == nil || pos.SampleHz != 2 {
				t.Fatalf("positions %+v, want sampleHz 2", pos)
			}
			c := checkPositions(pr.r, pr.tl)
			for _, b := range c.bad[:min(len(c.bad), 5)] {
				t.Error(b)
			}
			owners := map[string]bool{}
			for _, o := range c.entities {
				owners[o] = true
			}
			if len(c.entities) != 10 || len(owners) != 10 {
				t.Errorf("%d sampled entities with %d owners, want 10 and 10", len(c.entities), len(owners))
			}
			if limit := int(2*pr.span*10) + 10; pr.span == 0 || len(pos.Samples) > limit {
				t.Errorf("%d samples over %.1f s, want at most %d", len(pos.Samples), pr.span, limit)
			}
			if c.afterDeath != 0 {
				t.Errorf("%d samples after their player's death", c.afterDeath)
			}
			if !c.attackersOutside {
				t.Error("an attacker's first sample is inside the defenders' spread")
			}
			for i := 1; i < len(pos.Samples); i++ {
				a, b := pos.Samples[i-1], pos.Samples[i]
				if a.Tick > b.Tick || (a.Tick == b.Tick && a.Entity >= b.Entity) {
					t.Errorf("samples %d and %d out of order: %+v %+v", i-1, i, a, b)
					break
				}
			}
			t.Logf("samples %d over %.1f s; pairs %d, over 8 m/s %d", len(pos.Samples), pr.span, c.pairs, c.over8)
		})
	}
}

// TestPositions_Local checks positions on match folders too large to commit. Set
// R6_DISSECT_REPLAY_DIRS to a list of match folders separated by ':'. In every round: each header
// player has samples, the zero word is 0 and the quaternion unit length on every record that
// carries them, at least 99.5 % of positions are in range (the fixture floor), every attacker
// starts outside the defenders, and no sample follows its player's death. Over all rounds at least
// 99.8 % of positions are in range (99.852 % measured on our 42 rounds) and at most 0.1 % of sample
// pairs move faster than 8 m/s horizontally.
func TestPositions_Local(t *testing.T) {
	dirs := os.Getenv("R6_DISSECT_REPLAY_DIRS")
	if dirs == "" {
		t.Skip("R6_DISSECT_REPLAY_DIRS not set")
	}
	quietLogs(t)
	var total transformStats
	minIn := 100.0 // lowest in-range share of a round
	var rounds, fullPlayers, outside, characters, sampled, samples, pairs, over8 int
	handles := map[int]int{}
	for _, dir := range strings.Split(dirs, ":") {
		files, err := filepath.Glob(filepath.Join(dir, "*.rec"))
		if err != nil || len(files) == 0 {
			t.Fatalf("no .rec files in %s", dir)
		}
		sort.Strings(files)
		for _, file := range files {
			rounds++
			name := fmt.Sprintf("round %d", rounds)
			pr := readPositionRound(t, file)
			total.add(pr.raw)
			if pr.raw.zeroWord != pr.raw.withPosition || pr.raw.unitQuat != pr.raw.quats {
				t.Errorf("%s: zero word %d of %d, unit quaternion %d of %d", name, pr.raw.zeroWord, pr.raw.withPosition, pr.raw.unitQuat, pr.raw.quats)
			}
			in := pct(pr.raw.inRange, pr.raw.withPosition)
			minIn = min(minIn, in)
			if pr.raw.withPosition == 0 || in < 99.5 {
				t.Errorf("%s: in range %d of %d, want ≥ 99.5%%", name, pr.raw.inRange, pr.raw.withPosition)
			}
			n := 0
			for _, e := range pr.tl.Entities {
				if e.Kind == "character" {
					n++
				}
			}
			handles[n]++
			characters += n
			if pr.tl.Positions == nil {
				t.Errorf("%s: no positions", name)
				continue
			}
			c := checkPositions(pr.r, pr.tl)
			for _, b := range c.bad[:min(len(c.bad), 3)] {
				t.Errorf("%s: %s", name, b)
			}
			sampled += len(c.entities)
			samples += len(pr.tl.Positions.Samples)
			pairs += c.pairs
			over8 += c.over8
			missing := 0
			for _, p := range pr.r.Header.Players {
				if c.owners[p.Username] == 0 {
					missing++
				}
			}
			if missing == 0 {
				fullPlayers++
			} else {
				t.Errorf("%s: %d of %d header players have no sample", name, missing, len(pr.r.Header.Players))
			}
			if c.attackersOutside {
				outside++
			} else {
				t.Errorf("%s: an attacker's first sample is inside the defenders' spread", name)
			}
			if c.afterDeath != 0 {
				t.Errorf("%s: %d samples after their player's death", name, c.afterDeath)
			}
		}
	}
	t.Logf("rounds %d; update records %d; with M&0x80 %d; with S&1 %d; zero word %d (%.3f%%); in range %d (%.3f%%); out of range %d, of which (0, 0, 0) %d",
		rounds, total.updates, total.withTransform, total.withPosition, total.zeroWord, pct(total.zeroWord, total.withPosition),
		total.inRange, pct(total.inRange, total.withPosition), total.withPosition-total.inRange, total.exactZero)
	t.Logf("lowest in-range share of a round %.3f%%", minIn)
	t.Logf("quaternions %d, unit length %d", total.quats, total.unitQuat)
	var masks []string
	for m, n := range total.masks {
		masks = append(masks, fmt.Sprintf("%02x:%d", m, n))
	}
	sort.Slice(masks, func(i, j int) bool {
		var a, b int
		fmt.Sscanf(masks[i][3:], "%d", &a)
		fmt.Sscanf(masks[j][3:], "%d", &b)
		return a > b
	})
	t.Logf("position masks %v", masks)
	t.Logf("rounds by character handles %v; characters %d, sampled %d; every header player sampled in %d; attackers outside in %d",
		handles, characters, sampled, fullPlayers, outside)
	t.Logf("samples %d; pairs %d, over 8 m/s %d (%.3f%%)", samples, pairs, over8, pct(over8, pairs))
	// The counts measured on our 42 rounds are floors: more rounds only add records.
	if rounds < 42 || total.updates < 6520055 || total.withTransform < 1532706 || total.withPosition < 1348715 || total.quats < 855247 {
		t.Errorf("rounds %d, update records %d, with M&0x80 %d, with S&1 %d, quaternions %d; want at least 42, 6520055, 1532706, 1348715, 855247",
			rounds, total.updates, total.withTransform, total.withPosition, total.quats)
	}
	if characters < 425 || sampled != characters {
		t.Errorf("%d of %d character handles sampled, want all of at least 425", sampled, characters)
	}
	if total.withPosition == 0 || pct(total.inRange, total.withPosition) < 99.8 {
		t.Errorf("in range %d of %d over all rounds, want ≥ 99.8%%", total.inRange, total.withPosition)
	}
	if pairs == 0 || pct(over8, pairs) > 0.1 {
		t.Errorf("%d of %d sample pairs over 8 m/s, want at most 0.1%%", over8, pairs)
	}
}

func pct(n, d int) float64 {
	if d == 0 {
		return 0
	}
	return 100 * float64(n) / float64(d)
}
