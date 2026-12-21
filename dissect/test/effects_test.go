package test

import (
	"bytes"
	"encoding/json"
	"fmt"
	"math"
	"math/rand"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"testing"

	"github.com/redraskal/r6-dissect/dissect"
	wire "github.com/redraskal/r6-dissect/dissect/wire"
)

// effectsRound is one round read with the timeline on, with what the effects checks need from the
// wire: the FX channel, its prelude block and the Entity channel's entity ids.
type effectsRound struct {
	r        *dissect.Reader
	tl       *dissect.Timeline
	fx       wire.Channel
	pre      []byte // the FX prelude block
	preOK    bool
	entities map[string]bool // every entity id with an Entity channel record
}

func readEffectsRound(t *testing.T, path string) effectsRound {
	t.Helper()
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	r, err := dissect.NewReader(bytes.NewReader(raw))
	if err != nil {
		t.Fatal(err)
	}
	r.EnableTimeline()
	b := r.Data() // only available before Read
	if err := r.Read(); !dissect.Ok(err) {
		t.Fatal(err)
	}
	tl, err := r.Timeline()
	if err != nil {
		t.Fatalf("%s: timeline: %v", path, err)
	}
	lay, err := wire.Walk(b)
	if err != nil {
		t.Fatal(err)
	}
	out := effectsRound{r: r, tl: tl, entities: map[string]bool{}}
	out.fx, _ = lay.Channel("FX")
	if pre, ok := wire.ParsePrelude(b); ok {
		rows, _ := wire.ParseRegistry(raw)
		out.pre, _, out.preOK = pre.WithRegistry(rows).ChannelPayload(b, lay, "FX")
	}
	if _, err := wire.DecodeMovement(b, lay, func(g wire.Group) error {
		for _, rec := range g.Records {
			out.entities[rec.Entity.String()] = true
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	return out
}

// effectCounts counts the events of each kind.
func effectCounts(e *dissect.TimelineEffects) map[string]int {
	out := map[string]int{}
	for _, ev := range e.Events {
		out[ev.Kind]++
	}
	return out
}

var hex16 = regexp.MustCompile(`^[0-9a-f]{16}$`)

func TestTimeline_Effects(t *testing.T) {
	type want struct {
		reinforcement, smoke, explosion, fire int
		hits                                  int // -1: no hits key
		starts, objects                       int // reinforcement start events, and those with an object
	}
	wants := map[string]want{
		"custom_early_plant.rec":     {3, 0, 0, 0, -1, 3, 3},
		"custom_solid_snake.rec":     {8, 0, 3, 0, -1, 8, 8},
		"custom_clubhouse_short.rec": {10, 0, 3, 3, 41, 10, 10},
		"custom_fortress_plant.rec":  {8, 4, 3, 1, 40, 10, 8},
		"custom_lair_plant_stop.rec": {9, 2, 5, 1, 30, 9, 9},
	}
	paths := timelineFixtures(t, "Y11S2", "Y11S3")
	if len(paths) != len(wants) {
		t.Fatalf("%d Y11 fixtures, the table lists %d", len(paths), len(wants))
	}
	for _, path := range paths {
		name := filepath.Base(path)
		t.Run(name, func(t *testing.T) {
			w, ok := wants[name]
			if !ok {
				t.Fatalf("no expectation for %s", name)
			}
			c := readEffectsRound(t, path)
			e := c.tl.Effects
			if e == nil {
				t.Fatal("no effects")
			}
			got := effectCounts(e)
			if got["reinforcement"] != w.reinforcement || got["smoke"] != w.smoke || got["explosion"] != w.explosion ||
				got["fire"] != w.fire || len(got) > 4 {
				t.Errorf("events by kind %v, want reinforcement/smoke/explosion/fire %d/%d/%d/%d",
					got, w.reinforcement, w.smoke, w.explosion, w.fire)
			}
			for i, ev := range e.Events {
				if i > 0 && ev.Tick < e.Events[i-1].Tick {
					t.Errorf("event %d at tick %d after tick %d", i, ev.Tick, e.Events[i-1].Tick)
				}
				if !hex16.MatchString(ev.Asset) || ev.TimeSeconds == nil || (ev.Entity != "" && !hex16.MatchString(ev.Entity)) {
					t.Errorf("event %+v", ev)
				}
				if !ev.HasPosition && (ev.X != 0 || ev.Y != 0 || ev.Z != 0) {
					t.Errorf("event without a position has x, y, z %v %v %v", ev.X, ev.Y, ev.Z)
				}
				if (ev.EndTick == nil) != (ev.DurationSeconds == nil) || (ev.EndTick != nil && *ev.EndTick < ev.Tick) {
					t.Errorf("event %d: end %v duration %v", ev.Tick, ev.EndTick, ev.DurationSeconds)
				}
				if ev.Kind == "smoke" && ev.DurationSeconds != nil && (*ev.DurationSeconds < 13.9 || *ev.DurationSeconds > 14.1) {
					t.Errorf("ended smoke at %d lasts %.3f s, want 13.9–14.1", ev.Tick, *ev.DurationSeconds)
				}
			}

			raw, err := json.Marshal(e)
			if err != nil {
				t.Fatal(err)
			}
			var keys map[string]json.RawMessage
			if err := json.Unmarshal(raw, &keys); err != nil {
				t.Fatal(err)
			}
			_, hasHits := keys["hits"]
			if w.hits < 0 {
				if hasHits {
					t.Errorf("a %s round has a hits key", "Y11S2")
				}
			} else if len(e.Hits) != w.hits {
				t.Errorf("%d hits, want %d", len(e.Hits), w.hits)
			}
			owners := map[string]string{}
			for _, en := range c.tl.Entities {
				if en.Kind == "character" {
					owners[en.ID] = en.Owner
				}
			}
			usernames := map[string]bool{}
			for _, p := range c.r.Header.Players {
				usernames[p.Username] = true
			}
			for _, h := range e.Hits {
				if !usernames[h.Victim] || owners[h.Entity] != h.Victim || h.TimeSeconds == nil {
					t.Errorf("hit at %d: victim is not the header player owning character %s", h.Tick, h.Entity)
				}
			}
			var ad afterDeathCounts
			checkAfterDeath(t, name, c.r, c.tl, &ad)
			if w.hits > 0 && ad.after == 0 {
				t.Errorf("no hit after its victim's Kill event: the afterDeath rule was not exercised")
			}

			rf := c.tl.Reinforcements
			if rf == nil {
				t.Fatal("no reinforcements")
			}
			starts, objects := 0, 0
			for _, ev := range rf.Events {
				if ev.Kind != "start" {
					if ev.Object != "" {
						t.Errorf("a %s event has an object", ev.Kind)
					}
					continue
				}
				starts++
				if ev.Object == "" {
					continue
				}
				objects++
				if !c.entities[ev.Object] {
					t.Errorf("start at %d: object %s is not an Entity channel handle", ev.Tick, ev.Object)
				}
			}
			if starts != w.starts || objects != w.objects {
				t.Errorf("%d of %d reinforcement starts have an object, want %d of %d", objects, starts, w.objects, w.starts)
			}
			if rf.Started-rf.Cancelled != rf.Used || rf.Initial-rf.Remaining != rf.Used {
				t.Errorf("reinforcement counters: initial %d remaining %d used %d started %d cancelled %d",
					rf.Initial, rf.Remaining, rf.Used, rf.Started, rf.Cancelled)
			}
			t.Logf("events %v; hits %d (after the victim's Kill event %d); starts with an object %d/%d", got, len(e.Hits), ad.after, objects, starts)
		})
	}
}

// afterDeathCounts are the hits of a sidecar measured against the tick of their victim's Kill event.
type afterDeathCounts struct {
	hits, after, flagged, over025 int     // over025: after, and more than 0.25 s after the Kill event
	latest                        float64 // seconds from the Kill event to the latest hit after it
}

// checkAfterDeath adds tl's hits to c and reports every hit whose afterDeath is not "its tick is
// later than the tick of its victim's earliest Kill event". Victims are named by P-number.
func checkAfterDeath(t *testing.T, name string, r *dissect.Reader, tl *dissect.Timeline, c *afterDeathCounts) {
	t.Helper()
	if tl.Effects == nil {
		return
	}
	kills := map[string]dissect.TimelineEvent{}
	for _, e := range tl.Events {
		if k, seen := kills[e.Target]; e.Type == dissect.Kill && (!seen || e.Tick < k.Tick) {
			kills[e.Target] = e
		}
	}
	for _, h := range tl.Effects.Hits {
		c.hits++
		k, killed := kills[h.Victim]
		after := killed && h.Tick > k.Tick
		if after {
			c.after++
			if h.TimeSeconds != nil && k.TimeSeconds != nil {
				d := *h.TimeSeconds - *k.TimeSeconds
				if d > 0.25 {
					c.over025++
				}
				c.latest = max(c.latest, d)
			}
		}
		if h.AfterDeath {
			c.flagged++
		}
		if h.AfterDeath != after {
			t.Errorf("%s: hit on P%d at tick %d: afterDeath %v; the victim's Kill event is at tick %d (killed %v)",
				name, pNumber(r, h.Victim), h.Tick, h.AfterDeath, k.Tick, killed)
		}
	}
}

// TestEffects_AfterDeath_Local: on every round, a hit carries afterDeath exactly when it starts at a
// tick later than its victim's Kill event. A rule, so it holds on any set of rounds. Set
// R6_DISSECT_REPLAY_DIRS to a list of match folders separated by ':'.
func TestEffects_AfterDeath_Local(t *testing.T) {
	dirs := os.Getenv("R6_DISSECT_REPLAY_DIRS")
	if dirs == "" {
		t.Skip("R6_DISSECT_REPLAY_DIRS not set")
	}
	var c afterDeathCounts
	rounds, noTimeline, withHits := 0, 0, 0
	for _, dir := range strings.Split(dirs, ":") {
		files, err := filepath.Glob(filepath.Join(dir, "*.rec"))
		if err != nil || len(files) == 0 {
			t.Fatalf("no .rec files in %s", dir)
		}
		sort.Strings(files)
		for _, file := range files {
			rounds++
			name := fmt.Sprintf("round %d", rounds) // not the file name: those of some rounds are private
			withFile(file, func(f *os.File, t *testing.T) {
				r, tl, err := readWithTimeline(t, f)
				if err != nil {
					noTimeline++ // no sidecar, so no hit to check
					return
				}
				if tl.Effects != nil && len(tl.Effects.Hits) > 0 {
					withHits++
				}
				checkAfterDeath(t, name, r, tl, &c)
			})(t)
		}
	}
	t.Logf("rounds %d (%d without a timeline), %d with hits; hits %d, after the victim's Kill event tick %d (flagged %d), more than 0.25 s after %d, latest %.2f s",
		rounds, noTimeline, withHits, c.hits, c.after, c.flagged, c.over025, c.latest)
	if c.hits == 0 || c.after == 0 {
		t.Errorf("%d hits, %d after a kill: the rule was not exercised", c.hits, c.after)
	}
}

// percentile is the value at fraction q of sorted v (nearest rank below).
func percentile(v []float64, q float64) float64 {
	if len(v) == 0 {
		return math.NaN()
	}
	return v[int(q*float64(len(v)-1))]
}

// TestEffects_Local checks the plan's figures on match folders too large to commit. Set
// R6_DISSECT_REPLAY_DIRS to a list of match folders separated by ':'.
func TestEffects_Local(t *testing.T) {
	dirs := os.Getenv("R6_DISSECT_REPLAY_DIRS")
	if dirs == "" {
		t.Skip("R6_DISSECT_REPLAY_DIRS not set")
	}
	type rowFloor struct {
		asset, kind string
		starts      int
		median      float64 // checked to within 0.05 s when non-zero
	}
	floors := []rowFloor{
		{"e9e0554d00000000", "reinforcement", 340, 0},
		{"17f40c4a06000000", "smoke", 31, 14.01},
		{"862c0c4c09000000", "explosion", 66, 6.51},
		{"b7dc848f10000000", "explosion", 22, 6.52},
		{"17f8571003000000", "explosion", 20, 0},
		{"c927cc0934000000", "fire", 117, 0},
	}
	const blood = "d56d415800000000"

	var rounds, y11s2, y11s3, entries, parsed, over16, shuffled int
	var payloadBytes int64
	var streamStarts, ends, preludeEnds, unknownEnds, closeBare, unknownBare int
	var hits, hitsY11S2, bloodY11S3, wallStarts, paired, noVictim int
	starts, ended := map[string]int{}, map[string]int{}
	roundsWith := map[string]map[int]bool{}
	lifetimes := map[string][]float64{}
	rng := rand.New(rand.NewSource(1))
	for _, dir := range strings.Split(dirs, ":") {
		files, err := filepath.Glob(filepath.Join(dir, "*.rec"))
		if err != nil || len(files) == 0 {
			t.Fatalf("no .rec files in %s", dir)
		}
		sort.Strings(files)
		for _, file := range files {
			c := readEffectsRound(t, file)
			name := filepath.Base(file)
			rounds++
			s3 := c.r.Header.CodeVersion > dissect.Y11S2
			if s3 {
				y11s3++
			} else {
				y11s2++
			}

			// Exact parse and the control, on the wire. Ends are paired by live id twice: with the
			// prelude block applied first (as the tracker does), and on the stream alone (as the
			// plan's figures of 105,001 closing a live instance and 679 an unknown one were measured).
			live, bare := map[uint32]bool{}, map[uint32]bool{}
			apply := func(e wire.FXEntry, prelude bool) {
				for _, s := range e.Starts {
					live[s.Instance] = true
					if prelude {
						continue
					}
					bare[s.Instance] = true
					streamStarts++
					if s.Asset.String() == blood && s3 {
						bloodY11S3++
					}
				}
				for _, x := range e.Ends {
					if prelude {
						preludeEnds++
						delete(live, x.Instance)
						continue
					}
					ends++
					if !live[x.Instance] {
						unknownEnds++
					}
					if bare[x.Instance] {
						closeBare++
					} else {
						unknownBare++
					}
					delete(live, x.Instance)
					delete(bare, x.Instance)
				}
			}
			if !c.preOK {
				t.Errorf("%s: no FX prelude block", name)
			} else if e, ok := wire.ParseFXEntry(c.pre); ok {
				apply(e, true)
			} else {
				t.Errorf("%s: the FX prelude block does not parse", name)
			}
			for _, env := range c.fx.Envelopes {
				if len(env.Payload) == 0 {
					continue
				}
				entries++
				payloadBytes += int64(len(env.Payload))
				e, ok := wire.ParseFXEntry(env.Payload)
				if !ok {
					t.Errorf("%s: tick %d: %d-byte FX entry does not parse", name, env.Tick, len(env.Payload))
					continue
				}
				parsed++
				apply(e, false)
				if len(env.Payload) > 16 {
					over16++
					q := append([]byte(nil), env.Payload...)
					rng.Shuffle(len(q), func(i, j int) { q[i], q[j] = q[j], q[i] })
					if _, ok := wire.ParseFXEntry(q); ok {
						shuffled++
					}
				}
			}

			// The sidecar.
			e := c.tl.Effects
			if e == nil {
				t.Errorf("%s: no effects", name)
				continue
			}
			for _, ev := range e.Events {
				starts[ev.Asset]++
				if roundsWith[ev.Asset] == nil {
					roundsWith[ev.Asset] = map[int]bool{}
				}
				roundsWith[ev.Asset][rounds] = true
				if ev.DurationSeconds != nil {
					ended[ev.Asset]++
					lifetimes[ev.Asset] = append(lifetimes[ev.Asset], *ev.DurationSeconds)
				}
			}
			for _, h := range e.Hits {
				hits++
				if !s3 {
					hitsY11S2++
				}
				if h.Victim == "" {
					noVictim++
				}
			}
			if rf := c.tl.Reinforcements; rf != nil {
				for _, ev := range rf.Events {
					if ev.Kind == "start" {
						wallStarts++
						if ev.Object != "" {
							paired++
						}
					}
				}
			}
		}
	}

	t.Logf("rounds %d (Y11S2 %d, Y11S3 %d)", rounds, y11s2, y11s3)
	t.Logf("FX entries %d, parsed %d, %d bytes; control: %d of %d shuffled entries over 16 B parse",
		entries, parsed, payloadBytes, shuffled, over16)
	t.Logf("stream starts %d, stream ends %d (prelude block ends %d); stream alone: %d close a live instance, %d an unknown one; "+
		"unknown ends after the prelude %d", streamStarts, ends, preludeEnds, closeBare, unknownBare, unknownEnds)
	for _, f := range floors {
		l := lifetimes[f.asset]
		sort.Float64s(l)
		t.Logf("%s %-13s starts %4d in %2d rounds, ended %4d, lifetime p10/p50/p90 %.2f / %.2f / %.2f s",
			f.asset, f.kind, starts[f.asset], len(roundsWith[f.asset]), ended[f.asset],
			percentile(l, 0.1), percentile(l, 0.5), percentile(l, 0.9))
		if starts[f.asset] < f.starts {
			t.Errorf("%s: %d starts, want at least %d", f.asset, starts[f.asset], f.starts)
		}
		if f.median != 0 && !(math.Abs(percentile(l, 0.5)-f.median) <= 0.05) {
			t.Errorf("%s: median lifetime %.3f s, want %.2f ± 0.05", f.asset, percentile(l, 0.5), f.median)
		}
	}
	t.Logf("hits %d (on Y11S2 %d, without a victim %d); blood starts on Y11S3 %d", hits, hitsY11S2, noVictim, bloodY11S3)
	t.Logf("reinforcement starts with an object %d of %d", paired, wallStarts)

	if rounds < 42 {
		t.Errorf("%d rounds, want the 42", rounds)
	}
	if parsed != entries || entries == 0 {
		t.Errorf("%d of %d FX entries parse, want all", parsed, entries)
	}
	if shuffled*1000 >= over16 {
		t.Errorf("control: %d of %d shuffled entries parse, want under 1 in 1,000", shuffled, over16)
	}
	if hits < 702 || hitsY11S2 != 0 || noVictim != 0 || hits != bloodY11S3 {
		t.Errorf("%d hits (%d on Y11S2, %d without a victim) of %d Y11S3 blood starts; want at least 702, all with a victim, only on Y11S3",
			hits, hitsY11S2, noVictim, bloodY11S3)
	}
	if paired < 339 || wallStarts < 345 {
		t.Errorf("%d of %d reinforcement starts paired, want at least 339 of 345", paired, wallStarts)
	}
	// The 679 unmatched ends are those of the stream alone; with the prelude block applied first, none is.
	if unknownEnds != 0 {
		t.Errorf("%d unknown ends after the prelude, want 0 (%d on the stream alone)", unknownEnds, unknownBare)
	}
}
