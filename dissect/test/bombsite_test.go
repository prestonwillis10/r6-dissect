package test

import (
	"bytes"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"testing"

	"github.com/redraskal/r6-dissect/dissect"
	wire "github.com/redraskal/r6-dissect/dissect/wire"
)

// bombWant is one active bomb of a committed fixture, measured on the fixture.
type bombWant struct {
	entity  string
	x, y, z float32
}

// bombFixture is what each committed Y11 fixture holds: the active bombs in slot order and the tick
// of the first global field with bit 0x02 on them (0: never set).
type bombFixture struct {
	path    string
	slots   [2]bombWant
	planted uint32
}

var bombFixtures = []bombFixture{
	{"Y11S2/custom_early_plant.rec", [2]bombWant{{"acbdd65961000000", 70.2, 3.59, 32.3}, {"21c4d65961000000", 64.5, 15.71, 32.3}}, 12148},
	{"Y11S2/custom_solid_snake.rec", [2]bombWant{{"b1d5d65961000000", 36.7, 0.2, 36.7}, {"a3d9d65961000000", 47.3, -3.7, 36.7}}, 17514},
	{"Y11S3/custom_clubhouse_short.rec", [2]bombWant{{"8e5ea2ce5e000000", -58.098, 87.471, 4.303}, {"a94da2ce5e000000", -57.85, 79.367, 4.302}}, 0},
	{"Y11S3/custom_fortress_plant.rec", [2]bombWant{{"550a46e05c000000", -62.03, 84.93, 27.0}, {"531d46e05c000000", -51.97, 83.3, 27.0}}, 45865},
	{"Y11S3/custom_lair_plant_stop.rec", [2]bombWant{{"aa6e3a4c61000000", 56.3, 6.1, 35.2}, {"3e763a4c61000000", 83.097, 6.193, 35.202}}, 0},
}

// bombNear reports whether a and b differ by at most 0.001 m.
func bombNear(a, b float32) bool { return math.Abs(float64(a)-float64(b)) <= 0.001 }

// bombRotate returns p moved left by one byte, its first byte last.
func bombRotate(p []byte) []byte {
	if len(p) == 0 {
		return nil
	}
	return append(append([]byte{}, p[1:]...), p[0])
}

// bombOnEntity is one Entity record on a bomb entity, its payload copied out of the buffer.
type bombOnEntity struct {
	tick    uint32
	entity  wire.Handle
	tag     [4]byte
	payload []byte
}

// bombScan is what the Entity channel of one round holds about bombs.
type bombScan struct {
	records int                               // Entity records
	long    map[wire.Handle][]wire.BombRecord // the long records of each bomb entity
	rotated int                               // records whose payload rotated by one byte parses as a long record
	onBombs []bombOnEntity                    // every record on a bomb entity, in buffer order
	byForm  map[string]int                    // records on bomb entities by form (bombForm)
	globals map[byte]bool                     // global field values read on bomb entities
}

// bombForm names the shape of a record on a bomb entity: "long", "update 40 08 g 00" and so on, or
// "80 08" for the undecoded form, or "unrecognised".
func bombForm(tag [4]byte, p []byte) string {
	if _, ok := wire.ParseBombRecord(tag, p); ok {
		return "long"
	}
	if c, ok := wire.ParseBombUpdate(tag, p); ok {
		return fmt.Sprintf("update mask %02x", c.Mask)
	}
	if tag[0] == 0x60 && len(p) == 4 && p[0] == 0x80 && p[1] == 0x08 && p[2] == 0x00 && (p[3] == 0x80 || p[3] == 0xC0) {
		return "80 08"
	}
	return "unrecognised"
}

// scanBombs walks a round file's Entity channel twice: once for the long records, once for every
// record on the entities that have one.
func scanBombs(t *testing.T, path string) bombScan {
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
	b := r.Data()
	lay, err := wire.Walk(b)
	if err != nil {
		t.Fatalf("%s: %v", filepath.Base(path), err)
	}
	s := bombScan{long: map[wire.Handle][]wire.BombRecord{}, byForm: map[string]int{}, globals: map[byte]bool{}}
	if _, err := wire.DecodeMovement(b, lay, func(g wire.Group) error {
		for _, rec := range g.Records {
			s.records++
			if br, ok := wire.ParseBombRecord(rec.Tag, rec.Payload); ok {
				s.long[rec.Entity] = append(s.long[rec.Entity], br)
			}
			if _, ok := wire.ParseBombRecord(rec.Tag, bombRotate(rec.Payload)); ok {
				s.rotated++
			}
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := wire.DecodeMovement(b, lay, func(g wire.Group) error {
		for _, rec := range g.Records {
			if _, ok := s.long[rec.Entity]; !ok {
				continue
			}
			s.onBombs = append(s.onBombs, bombOnEntity{g.Envelope.Tick, rec.Entity, rec.Tag, bytes.Clone(rec.Payload)})
			form := bombForm(rec.Tag, rec.Payload)
			s.byForm[form]++
			if c, ok := wire.ParseBombUpdate(rec.Tag, rec.Payload); ok && c.Mask&wire.BombGlobal != 0 {
				s.globals[c.Global] = true
			}
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	return s
}

// activePair returns the active bombs' entity ids by slot ("" when a slot has none or several).
func (s bombScan) activePair() (pair [2]string, active int) {
	var n [3]int
	for h, brs := range s.long {
		if br := brs[0]; br.Active {
			active++
			n[br.Slot]++
			pair[br.Slot-1] = h.String()
		}
	}
	for i := range pair {
		if n[i+1] != 1 {
			pair[i] = ""
		}
	}
	return pair, active
}

// TestParseBombRecord_Fixtures requires, on each committed Y11 fixture, eight bomb entities with one
// long record each, two of them active with slots 1 and 2 at the measured positions. Control (rule
// 5): every Entity record payload rotated by one byte matches no bomb record.
func TestParseBombRecord_Fixtures(t *testing.T) {
	for _, fx := range bombFixtures {
		t.Run(filepath.Base(fx.path), func(t *testing.T) {
			s := scanBombs(t, filepath.Join("data/replays/valid", fx.path))
			matched := 0
			for _, brs := range s.long {
				matched += len(brs)
			}
			t.Logf("%d Entity records; %d bomb records on %d entities; %d match rotated", s.records, matched, len(s.long), s.rotated)
			if matched != 8 || len(s.long) != 8 {
				t.Errorf("%d bomb records on %d entities, want 8 on 8", matched, len(s.long))
			}
			if s.rotated != 0 {
				t.Errorf("control: %d rotated payloads match, want 0", s.rotated)
			}
			pair, active := s.activePair()
			if active != 2 || pair[0] != fx.slots[0].entity || pair[1] != fx.slots[1].entity {
				t.Errorf("%d active, slots %v; want 2, [%s %s]", active, pair, fx.slots[0].entity, fx.slots[1].entity)
			}
			for h, brs := range s.long {
				br := brs[0]
				if !br.Active || h.String() != fx.slots[br.Slot-1].entity {
					continue
				}
				if w := fx.slots[br.Slot-1]; !bombNear(br.X, w.x) || !bombNear(br.Y, w.y) || !bombNear(br.Z, w.z) {
					t.Errorf("slot %d %s at (%v, %v, %v), want (%v, %v, %v)", br.Slot, h, br.X, br.Y, br.Z, w.x, w.y, w.z)
				}
			}
		})
	}
}

// bombReadTimeline reads a round with the timeline on.
func bombReadTimeline(t *testing.T, path string) (*dissect.Reader, *dissect.Timeline) {
	t.Helper()
	f, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	r, tl, err := readWithTimeline(t, f)
	if err != nil {
		t.Fatalf("%s: timeline: %v", filepath.Base(path), err)
	}
	return r, tl
}

// bombPlantEvent returns the tick of the round's first DefuserPlantComplete event.
func bombPlantEvent(tl *dissect.Timeline) (uint32, bool) {
	for _, e := range tl.Events {
		if e.Type == dissect.DefuserPlantComplete {
			return e.Tick, true
		}
	}
	return 0, false
}

// bombPlantText prints the plant fields of a bombSite with their pointers followed.
func bombPlantText(bs *dissect.TimelineBombSite) string {
	tick, sec := "-", "-"
	if bs.PlantedTick != nil {
		tick = fmt.Sprint(*bs.PlantedTick)
	}
	if bs.PlantedSeconds != nil {
		sec = fmt.Sprint(*bs.PlantedSeconds)
	}
	return fmt.Sprintf("planted %v at tick %s (%s s)", bs.Planted, tick, sec)
}

// TestTimeline_BombSite requires each committed Y11 fixture's bombSite to hold the measured bombs,
// slots, positions and plant, and every Entity record on its eight bombs to be the long record or a
// component update to its last byte (rule 6).
func TestTimeline_BombSite(t *testing.T) {
	for _, fx := range bombFixtures {
		t.Run(filepath.Base(fx.path), func(t *testing.T) {
			path := filepath.Join("data/replays/valid", fx.path)
			r, tl := bombReadTimeline(t, path)
			bs := tl.BombSite
			if bs == nil {
				t.Fatal("no bombSite")
			}
			if len(bs.Bombs) != 2 {
				t.Fatalf("%d bombs, want 2", len(bs.Bombs))
			}
			for i, b := range bs.Bombs {
				w := fx.slots[i]
				if b.Entity != w.entity || b.Slot != i+1 || !bombNear(b.X, w.x) || !bombNear(b.Y, w.y) || !bombNear(b.Z, w.z) {
					t.Errorf("bomb %d: %+v, want %s slot %d at (%v, %v, %v)", i, b, w.entity, i+1, w.x, w.y, w.z)
				}
			}
			if bs.Site != r.Header.Site || bs.SiteStatus != "lookup" {
				t.Errorf("site %q status %q, want header site %q and status lookup", bs.Site, bs.SiteStatus, r.Header.Site)
			}
			switch {
			case fx.planted == 0 && (bs.Planted || bs.PlantedTick != nil || bs.PlantedSeconds != nil):
				t.Errorf("%s, want not planted", bombPlantText(bs))
			case fx.planted != 0 && (!bs.Planted || bs.PlantedTick == nil || *bs.PlantedTick != fx.planted || bs.PlantedSeconds == nil || *bs.PlantedSeconds <= 0):
				t.Errorf("%s, want planted at %d with seconds", bombPlantText(bs), fx.planted)
			}
			if ev, ok := bombPlantEvent(tl); ok && bs.PlantedTick != nil {
				t.Logf("plantedTick %d, DefuserPlantComplete at %d: %+d ticks", *bs.PlantedTick, ev, int64(*bs.PlantedTick)-int64(ev))
			}

			s := scanBombs(t, path)
			t.Logf("records on the %d bombs by form: %v; global values %v", len(s.long), s.byForm, sortedBytes(s.globals))
			for _, r := range s.onBombs {
				if form := bombForm(r.tag, r.payload); form == "unrecognised" || form == "80 08" {
					t.Errorf("tick %d on %s: % x under tag % x is not a long record or a component update", r.tick, r.entity, r.payload, r.tag)
				}
			}
		})
	}
}

func sortedBytes(m map[byte]bool) []byte {
	out := make([]byte, 0, len(m))
	for v := range m {
		out = append(out, v)
	}
	slices.Sort(out)
	return out
}

// bombLocalRounds returns the .rec files of the match folders in R6_DISSECT_REPLAY_DIRS (separated
// by ':'), sorted per folder; it skips the test when the variable is unset.
func bombLocalRounds(t *testing.T) []string {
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

// TestBombSite_Local measures the bomb site on the uncommitted rounds. Measured on our 42 real
// rounds: every round holds 8 bomb records on 8 entities and a bombSite; the 12 site strings and the
// 12 active pairs match one to one; every bomb entity keeps one slot and position in every round, 4
// of each slot per map; planted is set in exactly 7 rounds, each with a DefuserPlantComplete event,
// and 1 round has the event but is not planted. Rounds are numbered in the log; file names, player
// names and site strings are not printed.
func TestBombSite_Local(t *testing.T) {
	files := bombLocalRounds(t)
	rounds, bombRounds, eightOnEight, withKey, planted, eventUnplanted, unrecognised := 0, 0, 0, 0, 0, 0, 0
	type place struct {
		slot    int
		x, y, z float32
	}
	places := map[string]map[place]bool{} // bomb entity → every slot and position it had
	mapOf := map[string]dissect.Map{}     // bomb entity → map
	pairsOf := map[string]map[[2]string]bool{}
	stringsOf := map[[2]string]map[string]bool{}
	forms := map[string]int{}
	formRounds := map[string]int{}
	globals := map[byte]bool{}
	for _, file := range files {
		rounds++
		r, tl := bombReadTimeline(t, file)
		h := r.Header
		if (h.GameMode != dissect.Bomb && h.GameMode != dissect.QuickMatchBomb) || h.CodeVersion < dissect.Y11S2 {
			t.Logf("round %d: game mode %v, code %d: not read", rounds, h.GameMode, h.CodeVersion)
			continue
		}
		bombRounds++
		s := scanBombs(t, file)
		matched := 0
		for e, brs := range s.long {
			matched += len(brs)
			id := e.String()
			if places[id] == nil {
				places[id] = map[place]bool{}
			}
			for _, br := range brs {
				places[id][place{br.Slot, br.X, br.Y, br.Z}] = true
			}
			mapOf[id] = h.Map
		}
		if matched == 8 && len(s.long) == 8 {
			eightOnEight++
		} else {
			t.Errorf("round %d: %d bomb records on %d entities, want 8 on 8", rounds, matched, len(s.long))
		}
		for form, n := range s.byForm {
			forms[form] += n
			formRounds[form]++
		}
		unrecognised += s.byForm["unrecognised"]
		for g := range s.globals {
			globals[g] = true
		}

		bs := tl.BombSite
		if bs == nil {
			t.Errorf("round %d: no bombSite", rounds)
			continue
		}
		withKey++
		pair, _ := s.activePair()
		if pair != [2]string{bs.Bombs[0].Entity, bs.Bombs[1].Entity} {
			t.Errorf("round %d: bombSite %+v disagrees with the long records %v", rounds, bs.Bombs, pair)
		}
		site := fmt.Sprintf("%d|%s", h.Map, h.Site)
		if pairsOf[site] == nil {
			pairsOf[site] = map[[2]string]bool{}
		}
		pairsOf[site][pair] = true
		if stringsOf[pair] == nil {
			stringsOf[pair] = map[string]bool{}
		}
		stringsOf[pair][site] = true

		ev, hasEvent := bombPlantEvent(tl)
		switch {
		case bs.Planted && !hasEvent:
			t.Errorf("round %d: planted at %d with no DefuserPlantComplete event", rounds, *bs.PlantedTick)
		case bs.Planted:
			planted++
			t.Logf("round %d: plantedTick %d, DefuserPlantComplete at %d: %+d ticks", rounds, *bs.PlantedTick, ev, int64(*bs.PlantedTick)-int64(ev))
		case hasEvent:
			eventUnplanted++
			last := uint32(0)
			for _, r := range s.onBombs {
				if c, ok := wire.ParseBombUpdate(r.tag, r.payload); ok && c.Mask == wire.BombRoundFlag {
					last = r.tick
				}
			}
			if last == 0 || last >= ev {
				t.Errorf("round %d: defuser plant event %d without planted flag must follow a bomb round update, got %d", rounds, ev, last)
			}
			lastKill := uint32(0)
			for _, e := range tl.Events {
				if e.Type == dissect.Kill && e.Tick < ev {
					lastKill = e.Tick
				}
			}
			t.Logf("round %d: DefuserPlantComplete at %d, not planted; last round-flag update at %d; last kill before it at %d", rounds, ev, last, lastKill)
		}
	}

	oneToOne := 0
	for _, pairs := range pairsOf {
		for pair := range pairs {
			if len(pairs) == 1 && len(stringsOf[pair]) == 1 {
				oneToOne++
			}
		}
	}
	fixed, maps := 0, map[dissect.Map][3]int{}
	for id, ps := range places {
		if len(ps) == 1 {
			fixed++
		}
		for p := range ps {
			n := maps[mapOf[id]]
			n[p.slot]++
			maps[mapOf[id]] = n
		}
	}
	perMap := 0
	for _, n := range maps {
		if n[1] == 4 && n[2] == 4 {
			perMap++
		}
	}
	formLog := make([]string, 0, len(forms))
	for form, n := range forms {
		formLog = append(formLog, fmt.Sprintf("%s: %d in %d rounds", form, n, formRounds[form]))
	}
	sort.Strings(formLog)
	t.Logf("%d rounds, %d Bomb rounds from Y11S2; %d with 8 bomb records on 8 entities; %d with bombSite", rounds, bombRounds, eightOnEight, withKey)
	t.Logf("%d site strings, %d active pairs, %d matched one to one", len(pairsOf), len(stringsOf), oneToOne)
	t.Logf("%d bomb entities, %d with one slot and position; %d maps, %d with 4 bombs of each slot", len(places), fixed, len(maps), perMap)
	t.Logf("planted in %d rounds; DefuserPlantComplete without planted in %d", planted, eventUnplanted)
	t.Logf("records on bomb entities: %s; global values %v", strings.Join(formLog, "; "), sortedBytes(globals))

	if rounds < 42 || bombRounds != rounds || eightOnEight != bombRounds || withKey != bombRounds {
		t.Errorf("want every one of at least 42 rounds a Bomb round with 8 bomb records and a bombSite; got %d rounds, %d Bomb, %d with 8, %d with bombSite",
			rounds, bombRounds, eightOnEight, withKey)
	}
	if len(pairsOf) < 12 || len(stringsOf) != len(pairsOf) || oneToOne != len(pairsOf) {
		t.Errorf("want at least 12 site strings matching the active pairs one to one; got %d strings, %d pairs, %d one to one", len(pairsOf), len(stringsOf), oneToOne)
	}
	if fixed != len(places) || len(places) != 8*len(maps) || perMap != len(maps) || len(maps) < 4 {
		t.Errorf("want one slot and position per bomb entity, 8 per map, 4 of each slot, at least 4 maps; got %d of %d fixed, %d maps, %d with 4 and 4",
			fixed, len(places), len(maps), perMap)
	}
	if planted < 7 || (rounds == 42 && (planted != 7 || eventUnplanted != 1)) {
		t.Errorf("want planted in 7 rounds and 1 round with the event not planted (floors beyond 42 rounds); got %d and %d", planted, eventUnplanted)
	}
	if unrecognised != 0 {
		t.Errorf("%d records on bomb entities are not a long record, a component update or the 80 08 form", unrecognised)
	}
}
