package test

import (
	"fmt"
	"math"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"

	"github.com/redraskal/r6-dissect/dissect"
)

// lookupLocalRounds returns the .rec files of the match folders in R6_DISSECT_REPLAY_DIRS (separated
// by ':'), sorted per folder; it skips the test when the variable is unset.
func lookupLocalRounds(t *testing.T) []string {
	t.Helper()
	dirs := os.Getenv("R6_DISSECT_REPLAY_DIRS")
	if dirs == "" {
		t.Skip("R6_DISSECT_REPLAY_DIRS not set")
	}
	var out []string
	for _, dir := range strings.Split(dirs, ":") {
		files, err := filepath.Glob(filepath.Join(dir, "*.rec"))
		if err != nil || len(files) == 0 {
			t.Fatal("no .rec files in a folder of R6_DISSECT_REPLAY_DIRS")
		}
		sort.Strings(files)
		out = append(out, files...)
	}
	return out
}

// lookupRead reads a round with the timeline on, its log silenced.
func lookupRead(t *testing.T, path string) (*dissect.Reader, *dissect.Timeline) {
	t.Helper()
	f, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	r, tl, err := readWithTimeline(t, f)
	if err != nil {
		t.Fatalf("timeline: %v", err)
	}
	return r, tl
}

// deathTicks returns each player's death tick: the earliest Kill they are the target of or Death
// they are the actor of.
func deathTicks(tl *dissect.Timeline) map[string]uint32 {
	death := map[string]uint32{}
	dies := func(who string, tick uint32) {
		if d, ok := death[who]; who != "" && (!ok || tick < d) {
			death[who] = tick
		}
	}
	for _, e := range tl.Events {
		switch e.Type {
		case dissect.Kill:
			dies(e.Target, e.Tick)
		case dissect.Death:
			dies(e.Actor, e.Tick)
		}
	}
	return death
}

// ownedSample is a position sample with the player whose character it is.
type ownedSample struct {
	player string
	s      dissect.TimelinePosition
}

// aliveSamples returns the samples of player characters up to their owner's death, in tick order.
func aliveSamples(tl *dissect.Timeline) []ownedSample {
	if tl.Positions == nil {
		return nil
	}
	owner := map[string]string{}
	for _, e := range tl.Entities {
		if e.Kind == "character" && e.Owner != "" {
			owner[e.ID] = e.Owner
		}
	}
	death := deathTicks(tl)
	var out []ownedSample
	for _, s := range tl.Positions.Samples {
		who, ok := owner[s.Entity]
		if !ok {
			continue
		}
		if d, dead := death[who]; dead && s.Tick > d {
			continue
		}
		out = append(out, ownedSample{who, s})
	}
	return out
}

// observedBody returns, per player, the observed body room changes in tick order.
func observedBody(tl *dissect.Timeline) map[string][]dissect.TimelineRoomChange {
	out := map[string][]dissect.TimelineRoomChange{}
	if tl.Rooms == nil {
		return out
	}
	for _, c := range tl.Rooms.Changes {
		if c.Via == "body" && c.Status == "observed" {
			out[c.Player] = append(out[c.Player], c)
		}
	}
	return out
}

// roomBefore returns the last room in changes at or before tick, "" when none.
func roomBefore(changes []dissect.TimelineRoomChange, tick uint32) string {
	i := sort.Search(len(changes), func(i int) bool { return changes[i].Tick > tick })
	if i == 0 {
		return ""
	}
	return changes[i-1].Room
}

// roomScore is the room-cell lookup against the HUD's body room, over samples where the HUD names one.
type roomScore struct {
	samples, agreed, unresolved, samePrefix int
	flips                                   int // a lookup room left and taken back within 2 s
	shifted, rotated                        int // agreed by the controls (8 m off in x and y; the next player's HUD room)
}

func (s *roomScore) add(o roomScore) {
	s.samples += o.samples
	s.agreed += o.agreed
	s.unresolved += o.unresolved
	s.samePrefix += o.samePrefix
	s.flips += o.flips
	s.shifted += o.shifted
	s.rotated += o.rotated
}

func floorPrefix(room string) string {
	p, _, _ := strings.Cut(room, " ")
	return p
}

// scoreRooms compares dissect.RoomAt at every alive character sample with the player's last observed
// body room at or before the sample's tick.
func scoreRooms(r *dissect.Reader, tl *dissect.Timeline) roomScore {
	var sc roomScore
	body := observedBody(tl)
	next := map[string]string{} // player → the next header player, for the rotated control
	n := len(r.Header.Players)
	for i, p := range r.Header.Players {
		next[p.Username] = r.Header.Players[(i+1)%n].Username
	}
	type run struct {
		room string
		tick uint32
		prev string
	}
	last := map[string]*run{}
	for _, o := range aliveSamples(tl) {
		want := roomBefore(body[o.player], o.s.Tick)
		if want == "" {
			delete(last, o.player)
			continue
		}
		got, ok := dissect.RoomAt(r.Header.Map, o.s.X, o.s.Y, o.s.Z)
		if ok {
			if l := last[o.player]; l == nil {
				last[o.player] = &run{room: got, tick: o.s.Tick}
			} else if got != l.room {
				if got == l.prev && o.s.Tick-l.tick <= 2*uint32(tl.Clock.TicksPerSecond) {
					sc.flips++
				}
				l.prev, l.room, l.tick = l.room, got, o.s.Tick
			}
		}
		sc.samples++
		switch {
		case !ok:
			sc.unresolved++
		case got == want:
			sc.agreed++
		case floorPrefix(got) == floorPrefix(want):
			sc.samePrefix++
		}
		if g, ok := dissect.RoomAt(r.Header.Map, o.s.X+8, o.s.Y+8, o.s.Z); ok && g == want {
			sc.shifted++
		}
		if ok && got == roomBefore(body[next[o.player]], o.s.Tick) {
			sc.rotated++
		}
	}
	return sc
}

// roomCellFloor is the room-cell agreement measured on the 19 Y11S2 rounds of our 42 real rounds,
// 97.71 % of 33,674 samples, rounded down.
const roomCellFloor = 97.0

// TestRoomCells_Local measures the room-cell table against the room the HUD names for each player's
// body on the Y11S2 rounds of R6_DISSECT_REPLAY_DIRS: at every character sample up to the owner's
// death where the HUD names a room, the share of samples whose dissect.RoomAt equals it. Logs per map
// the samples, the shares agreed, unresolved and wrong on the same floor prefix, and the lookup's
// flips per minute of samples. Controls (rule 5): the same lookup 8 m off in x and y, and against
// the next player's HUD room, agree far less. Rounds and players are not named.
func TestRoomCells_Local(t *testing.T) {
	quietLogs(t)
	perMap := map[dissect.Map]*roomScore{}
	var all roomScore
	rounds := 0
	for _, file := range lookupLocalRounds(t) {
		r, tl := lookupRead(t, file)
		if r.Header.CodeVersion != dissect.Y11S2 {
			continue
		}
		rounds++
		sc := scoreRooms(r, tl)
		if perMap[r.Header.Map] == nil {
			perMap[r.Header.Map] = &roomScore{}
		}
		perMap[r.Header.Map].add(sc)
		all.add(sc)
	}
	logScore := func(name string, s roomScore) {
		minutes := float64(s.samples) / 2 / 60
		t.Logf("%s: %d samples; agreed %.2f%%, unresolved %.2f%%, wrong room on the same floor %.2f%%, other %.2f%%; flips %.2f per minute; controls: 8 m off %.2f%%, next player %.2f%%",
			name, s.samples, pct(s.agreed, s.samples), pct(s.unresolved, s.samples), pct(s.samePrefix, s.samples),
			pct(s.samples-s.agreed-s.unresolved-s.samePrefix, s.samples), float64(s.flips)/math.Max(minutes, 1e-9),
			pct(s.shifted, s.samples), pct(s.rotated, s.samples))
	}
	maps := make([]dissect.Map, 0, len(perMap))
	for m := range perMap {
		maps = append(maps, m)
	}
	sort.Slice(maps, func(i, j int) bool { return maps[i] < maps[j] })
	for _, m := range maps {
		logScore(m.String(), *perMap[m])
	}
	logScore(fmt.Sprintf("all %d Y11S2 rounds", rounds), all)

	agreed := pct(all.agreed, all.samples)
	if rounds < 19 || all.samples == 0 || agreed < roomCellFloor {
		t.Errorf("%d Y11S2 rounds, agreement %.2f%%; want at least 19 rounds and %.0f%%", rounds, agreed, roomCellFloor)
	}
	if pct(all.shifted, all.samples) > agreed/2 || pct(all.rotated, all.samples) > agreed/2 {
		t.Errorf("controls agree %.2f%% and %.2f%%, want at most half of %.2f%%", pct(all.shifted, all.samples), pct(all.rotated, all.samples), agreed)
	}
}

// actionSamples returns aliveSamples from the first tick of the action phase to the round's end.
func actionSamples(tl *dissect.Timeline) []ownedSample {
	from, found := uint32(0), false
	for _, p := range tl.Clock.Phases {
		if p.Phase == dissect.ActionPhase {
			from, found = p.Tick, true
			break
		}
	}
	to := tl.Clock.TickLast
	if tl.Clock.End != nil {
		to = tl.Clock.End.Tick
	}
	var out []ownedSample
	for _, o := range aliveSamples(tl) {
		if found && o.s.Tick >= from && o.s.Tick <= to {
			out = append(out, o)
		}
	}
	return out
}

// floorShareFloor is the lowest per-round share of alive action-phase samples within 0.3 m of their
// floor's walk height, measured on our 42 real rounds (63.56 %; 81.21 % of all 66,020), rounded down.
const floorShareFloor = 63.0

// TestFloors_Local measures the floor table on the rounds of R6_DISSECT_REPLAY_DIRS: per round, the
// share of alive action-phase character samples within 0.3 m of the walk height dissect.FloorAt gives
// them. On the Y11S2 rounds it logs the floor label against the prefix of the HUD's body room. Control
// (rule 5): the same share with every z raised by half a floor (2 m) is far lower. Rounds are numbered.
func TestFloors_Local(t *testing.T) {
	quietLogs(t)
	lowest, lowestRound := 100.0, 0
	var rounds, samples, near, shifted, labelled, labelOK, inside, insideOK int
	for k, file := range lookupLocalRounds(t) {
		r, tl := lookupRead(t, file)
		if r.Header.CodeVersion < dissect.Y11S2 {
			continue
		}
		rounds++
		body := observedBody(tl)
		var n, in, off int
		for _, o := range actionSamples(tl) {
			label, walk, ok := dissect.FloorAt(r.Header.Map, o.s.Z)
			if !ok {
				t.Errorf("round %d: %v has no floor table", k+1, r.Header.Map)
				break
			}
			n++
			if math.Abs(float64(o.s.Z-walk)) <= 0.3 {
				in++
			}
			if _, w, _ := dissect.FloorAt(r.Header.Map, o.s.Z+2); math.Abs(float64(o.s.Z+2-w)) <= 0.3 {
				off++
			}
			if room := roomBefore(body[o.player], o.s.Tick); room != "" {
				labelled++
				if floorPrefix(room) == label {
					labelOK++
				}
				if floorPrefix(room) != "EXT" {
					inside++
					if floorPrefix(room) == label {
						insideOK++
					}
				}
			}
		}
		samples, near, shifted = samples+n, near+in, shifted+off
		if share := pct(in, n); n == 0 || share < lowest {
			lowest, lowestRound = share, k+1
		}
	}
	t.Logf("%d rounds, %d alive action-phase samples; within 0.3 m of the walk height %.2f%%; lowest round %d at %.2f%%; control (2 m up) %.2f%%",
		rounds, samples, pct(near, samples), lowestRound, lowest, pct(shifted, samples))
	t.Logf("Y11S2: label = HUD body room prefix at %.2f%% of %d samples; %.2f%% of the %d inside rooms (not EXT)",
		pct(labelOK, labelled), labelled, pct(insideOK, inside), inside)
	if rounds < 42 || lowest < floorShareFloor {
		t.Errorf("%d rounds, lowest share %.2f%%; want at least 42 rounds and %.0f%%", rounds, lowest, floorShareFloor)
	}
	if pct(shifted, samples) > pct(near, samples)/2 {
		t.Errorf("control %.2f%%, want at most half of %.2f%%", pct(shifted, samples), pct(near, samples))
	}
}

// TestSites_Local checks the bomb site and the bomb rooms on the rounds of R6_DISSECT_REPLAY_DIRS.
// Rounds are numbered.
//
// "site": the timeline's bomb site equals the header's site string in every round, over at least 42
// rounds and 24 distinct active bombs (our 42 older rounds). Control (rule 5): looked up 8 m off in x
// and y, at most half as many bombs lie in a room of their site.
//
// "every bomb in a room of its site", on any rounds: every distinct active bomb of a round with a
// timeline, a header site and a room table for its map lies in a room the header's site names (24 of
// 24 on our 42 older rounds). Rounds whose timeline does not build are left out of this rule only, and
// counted. It logs how many bombs the 0.3 m lift alone, the lookup before own height came first, puts
// in a room of their site.
func TestSites_Local(t *testing.T) {
	quietLogs(t)
	type bomb struct {
		m       dissect.Map
		x, y, z float32
		room    string
		site    string // the header's
	}
	bombs := map[string]bomb{} // of the rounds whose bomb site is the header's
	ruled := map[string]bomb{} // of the rounds with a timeline, a header site and a room table
	rounds, keyed := 0, 0
	var noTimeline, notKeyed []int // round numbers
	for k, file := range lookupLocalRounds(t) {
		rounds++
		f, err := os.Open(file)
		if err != nil {
			t.Fatal(err)
		}
		r, tl, err := readWithTimeline(t, f)
		f.Close()
		if err != nil {
			noTimeline = append(noTimeline, k+1)
			continue
		}
		bs := tl.BombSite
		if rooms, _, _ := dissect.LookupCoverage(r.Header.Map); bs != nil && r.Header.Site != "" && rooms > 0 {
			for _, b := range bs.Bombs {
				ruled[b.Entity] = bomb{r.Header.Map, b.X, b.Y, b.Z, b.Room, r.Header.Site}
			}
		}
		if bs == nil || bs.Site == "" || bs.Site != r.Header.Site || bs.SiteStatus != "lookup" {
			notKeyed = append(notKeyed, k+1)
			continue
		}
		keyed++
		for _, b := range bs.Bombs {
			bombs[b.Entity] = bomb{r.Header.Map, b.X, b.Y, b.Z, b.Room, bs.Site}
		}
	}
	inSite := func(set map[string]bomb) (in, liftOnly, shifted int) {
		for _, b := range set {
			names := siteRooms(b.site)
			if names[b.room] {
				in++
			}
			if room, ok := dissect.RoomAt(b.m, b.x, b.y, b.z+0.3); ok && names[room] {
				liftOnly++
			}
			if room, ok := dissect.RoomAt(b.m, b.x+8, b.y+8, b.z+0.3); ok && names[room] {
				shifted++
			}
		}
		return in, liftOnly, shifted
	}
	in, _, shifted := inSite(bombs)
	ruledIn, liftOnly, _ := inSite(ruled)
	t.Logf("%d rounds, %d with the header's site, %d with no timeline; %d distinct active bombs, %d in a room of their site; shifted control (8 m off) %d",
		rounds, keyed, len(noTimeline), len(bombs), in, shifted)
	t.Logf("every bomb in a room of its site: %d of %d bombs of rounds with a timeline, a site and a room table; 0.3 m lift alone %d",
		ruledIn, len(ruled), liftOnly)

	t.Run("site", func(t *testing.T) {
		for _, k := range noTimeline {
			t.Errorf("round %d: no timeline", k)
		}
		for _, k := range notKeyed {
			t.Errorf("round %d: the bomb site is not the header's site", k)
		}
		if rounds < 42 || keyed != rounds || len(bombs) < 24 {
			t.Errorf("want the site in every one of at least 42 rounds and at least 24 bombs")
		}
		if shifted > in/2 {
			t.Errorf("control %d, want at most half of %d", shifted, in)
		}
	})
	t.Run("every bomb in a room of its site", func(t *testing.T) {
		if len(ruled) == 0 || ruledIn != len(ruled) {
			t.Errorf("%d of %d bombs in a room of their site, want all and at least one", ruledIn, len(ruled))
		}
	})
}
