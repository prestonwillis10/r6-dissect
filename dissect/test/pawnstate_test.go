package test

import (
	"bytes"
	"encoding/json"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"

	"github.com/redraskal/r6-dissect/dissect"
	wire "github.com/redraskal/r6-dissect/dissect/wire"
)

// pawnKill is a Kill event of a fixture: its seq, the victim's P-number (header index + 1) and the
// kill feed's headshot.
type pawnKill struct {
	seq, victim int
	headshot    bool
}

// pNumber returns the P-number of the header player named username, or 0.
func pNumber(r *dissect.Reader, username string) int {
	for i, p := range r.Header.Players {
		if p.Username == username {
			return i + 1
		}
	}
	return 0
}

// isHead reports whether a hit zone is the head (zones 1 and 17).
func isHead(zone int) bool { return zone == 1 || zone == 17 }

// TestTimeline_PawnState: on every Y11 fixture every Kill event carries hitZone, hitSide and
// damageClass as JSON numbers, with a head zone (1 or 17) on exactly the kills the feed calls
// headshots; no other event carries them and pawnState is absent. The kills of two fixtures are
// pinned. (That the tracker changes nothing else is TestPawnStateTracker_Additive in dissect.)
func TestTimeline_PawnState(t *testing.T) {
	want := map[string][]pawnKill{
		"Y11S3/custom_lair_plant_stop.rec": {
			{3, 9, true}, {4, 1, false}, {5, 10, true}, {6, 5, true}, {7, 4, false}, {10, 8, true}, {11, 3, true}, {12, 2, false},
		},
		"Y11S2/custom_early_plant.rec": {
			{3, 5, true}, {5, 1, false}, {6, 9, false}, {7, 2, true}, {8, 6, true}, {9, 3, true}, {11, 7, false}, {14, 4, true},
		},
	}
	for _, path := range timelineFixtures(t, "Y11S2", "Y11S3") {
		key := filepath.Base(filepath.Dir(path)) + "/" + filepath.Base(path)
		t.Run(key, withFile(path, func(f *os.File, t *testing.T) {
			r, tl, err := readWithTimeline(t, f)
			if err != nil {
				t.Fatal(err)
			}
			if tl.PawnState != nil {
				t.Error("pawnState is present")
			}
			raw, err := json.Marshal(tl)
			if err != nil {
				t.Fatal(err)
			}
			var doc struct {
				Events []struct {
					Data map[string]any `json:"data"`
				} `json:"events"`
				PawnState json.RawMessage `json:"pawnState"`
			}
			if err := json.Unmarshal(raw, &doc); err != nil {
				t.Fatal(err)
			}
			if doc.PawnState != nil {
				t.Error("the JSON has pawnState")
			}
			if len(doc.Events) != len(tl.Events) {
				t.Fatalf("%d events in the JSON, %d in the sidecar", len(doc.Events), len(tl.Events))
			}
			var got []pawnKill
			for i, e := range tl.Events {
				data := doc.Events[i].Data // as JSON reads it
				zone, hasZone := data["hitZone"]
				side, hasSide := data["hitSide"]
				class, hasClass := data["damageClass"]
				if e.Type != dissect.Kill {
					if hasZone || hasSide || hasClass {
						t.Errorf("event %d (%s) has a hit key", e.Seq, e.Type)
					}
					continue
				}
				hs, _ := data["headshot"].(bool)
				k := pawnKill{seq: e.Seq, victim: pNumber(r, e.Target), headshot: hs}
				got = append(got, k)
				z, zOK := zone.(float64)
				_, sOK := side.(float64)
				_, cOK := class.(float64)
				if !zOK || !sOK || !cOK {
					t.Errorf("kill seq %d: hitZone %v, hitSide %v, damageClass %v; want three numbers", e.Seq, zone, side, class)
					continue
				}
				if isHead(int(z)) != hs {
					t.Errorf("kill seq %d: zone %v with headshot %v", e.Seq, z, hs)
				}
			}
			if len(got) == 0 {
				t.Error("no Kill event")
			}
			if w, pinned := want[key]; pinned && fmt.Sprint(got) != fmt.Sprint(w) {
				t.Errorf("kills %v, want %v", got, w)
			}
		}))
	}
}

// pawnCounts are the measures of TestPawnState_Local.
type pawnCounts struct {
	rounds, handles                        int
	charUpdates, charBlocks, unknownSchema int
	nonCharUpdates, nonCharBlocks          int
	kills, keyed, headAgree                int
	deaths, deathOnsets, downs, downOnsets int
}

// timedSample is one character state read, with its seconds of recording time.
type timedSample struct {
	at float64
	s  wire.AnimState
}

// onsetNear reports whether a sample of s that starts the state (its previous sample is not in it)
// lies within 2 s of at.
func onsetNear(s []timedSample, in func(wire.AnimState) bool, at float64) bool {
	for k := 1; k < len(s); k++ {
		if in(s[k].s) && !in(s[k-1].s) && math.Abs(s[k].at-at) <= 2 {
			return true
		}
	}
	return false
}

// countPawnState adds one round's measures to c. The sidecar gives the keyed kills; the rest is
// recomputed from dissect/wire.
func countPawnState(t *testing.T, path string, c *pawnCounts) {
	t.Helper()
	name := filepath.Base(path)
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	r, err := dissect.NewReader(bytes.NewReader(raw))
	if err != nil {
		t.Fatal(err)
	}
	b := r.Data() // only available before Read; the slice stays valid after
	r.EnableTimeline()
	if err := r.Read(); !dissect.Ok(err) {
		t.Fatalf("%s: %v", name, err)
	}
	tl, err := r.Timeline()
	if err != nil {
		t.Fatalf("%s: timeline: %v", name, err)
	}
	c.rounds++
	for _, e := range tl.Events {
		if e.Type != dissect.Kill {
			continue
		}
		c.kills++
		zone, ok := e.Data["hitZone"].(int)
		if !ok {
			continue
		}
		c.keyed++
		if hs, _ := e.Data["headshot"].(bool); hs == isHead(zone) {
			c.headAgree++
		}
	}

	lay, err := wire.Walk(b)
	if err != nil {
		t.Fatalf("%s: Walk: %v", name, err)
	}
	pre, _ := wire.ParsePrelude(b)
	rows, _ := wire.ParseRegistry(raw)
	pre = pre.WithRegistry(rows)
	ids := make([]uint64, len(r.Header.Players))
	player := map[uint64]int{}
	for i, p := range r.Header.Players {
		ids[i] = p.ID
		player[p.ID] = i
	}
	characters := wire.LinkControllers(b, lay, pre, ids).Characters
	c.handles += len(characters)
	first, seconds, tableOK := wire.ParseFrameTable(raw)
	sec := func(tick uint32) (float64, bool) {
		if !tableOK || tick < first || int(tick-first) >= len(seconds) {
			return 0, false
		}
		return seconds[tick-first] - seconds[0], true
	}
	samples := map[int][]timedSample{}
	if _, err := wire.DecodeMovement(b, lay, func(g wire.Group) error {
		for _, rec := range g.Records {
			if rec.Tag[0] != 0x60 {
				continue
			}
			i, isChar := characters[rec.Entity]
			blk, found := wire.FindAnimBlock(rec.Payload)
			if !isChar {
				c.nonCharUpdates++
				if found {
					c.nonCharBlocks++
				}
				continue
			}
			c.charUpdates++
			if !found {
				continue
			}
			c.charBlocks++
			s, ok := wire.ReadAnimState(rec.Payload, blk)
			if !ok {
				c.unknownSchema++
				continue
			}
			if at, ok := sec(g.Envelope.Tick); ok {
				samples[i] = append(samples[i], timedSample{at, s})
			}
		}
		return nil
	}); err != nil {
		t.Fatalf("%s: DecodeMovement: %v", name, err)
	}
	for i := range samples {
		s := samples[i]
		sort.SliceStable(s, func(a, b int) bool { return s[a].at < s[b].at })
	}
	events, _, _ := wire.TimelineEvents(lay)
	for _, e := range events {
		at, ok := sec(e.Tick)
		i, known := player[e.Target]
		switch e.Kind {
		case wire.ChanKill, wire.ChanTeamKill:
			c.deaths++
			if ok && known && onsetNear(samples[i], wire.AnimState.Dead, at) {
				c.deathOnsets++
			}
		case wire.ChanDown:
			c.downs++
			if ok && known && onsetNear(samples[i], wire.AnimState.Downed, at) {
				c.downOnsets++
			}
		}
	}
}

// TestPawnState_Local measures the character state block and the hit keys on uncommitted rounds.
// Set R6_DISSECT_REPLAY_DIRS to a list of match folders separated by ':'. It reads every round there
// and requires the floors measured on our 42 rounds.
func TestPawnState_Local(t *testing.T) {
	dirs := os.Getenv("R6_DISSECT_REPLAY_DIRS")
	if dirs == "" {
		t.Skip("R6_DISSECT_REPLAY_DIRS not set")
	}
	var c pawnCounts
	for _, dir := range strings.Split(dirs, ":") {
		files, err := filepath.Glob(filepath.Join(dir, "*.rec"))
		if err != nil || len(files) == 0 {
			t.Fatalf("no .rec files in %s", dir)
		}
		sort.Strings(files)
		for _, path := range files {
			countPawnState(t, path, &c)
		}
	}
	t.Logf("rounds %d; character handles %d; character updates %d, blocks %d (%.3f%%), unknown schema %d; non-character updates %d, blocks %d",
		c.rounds, c.handles, c.charUpdates, c.charBlocks, 100*float64(c.charBlocks)/float64(max(c.charUpdates, 1)), c.unknownSchema, c.nonCharUpdates, c.nonCharBlocks)
	t.Logf("Kill events %d, keyed %d, head zone agrees with headshot %d; channel deaths %d, dead onset within 2 s %d; channel downs %d, downed onset within 2 s %d",
		c.kills, c.keyed, c.headAgree, c.deaths, c.deathOnsets, c.downs, c.downOnsets)

	for _, f := range []struct {
		name      string
		got, want int
	}{
		{"rounds", c.rounds, 42},
		{"character handles", c.handles, 425},
		{"character updates", c.charUpdates, 1648055},
		{"Kill events", c.kills, 314},
		{"head agreement", c.headAgree, 312}, // 311 while a later dead sample could supply the zone (#134)
		{"channel deaths", c.deaths, 316},
		{"channel downs", c.downs, 67},
		{"downed onsets", c.downOnsets, 66},
	} {
		if f.got < f.want {
			t.Errorf("%s: %d, want at least %d", f.name, f.got, f.want)
		}
	}
	if c.charUpdates == 0 || float64(c.charBlocks) < 0.999*float64(c.charUpdates) {
		t.Errorf("blocks on %d of %d character updates, want ≥ 99.9%%", c.charBlocks, c.charUpdates)
	}
	if c.unknownSchema != 0 {
		t.Errorf("%d character blocks of a schema not read, want 0", c.unknownSchema)
	}
	if c.nonCharBlocks > 30 {
		t.Errorf("%d blocks on non-character updates, want ≤ 30", c.nonCharBlocks)
	}
	if c.keyed != c.kills {
		t.Errorf("%d of %d Kill events keyed, want all", c.keyed, c.kills)
	}
	if c.deathOnsets != c.deaths {
		t.Errorf("dead onset for %d of %d channel deaths, want all", c.deathOnsets, c.deaths)
	}
}
