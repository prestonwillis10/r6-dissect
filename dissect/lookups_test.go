package dissect

import (
	"math"
	"testing"

	"github.com/redraskal/r6-dissect/dissect/data"
)

// roomCellsText is a two-room map: in layer 20 (z 30 to 31.5) row 10 (y 10 to 11), columns 5 to 7
// are room 0 and column 8 room 1, and the fine cell at row 20 column 10 (x 5 to 5.5, y 10 to 10.5)
// is room 1; in layer -3 (z -4.5 to -3) the coarse cell at row -3 column -2 is room 0.
const roomCellsText = "# comment\nmap LairY10\nroom 1F Alpha\nroom 2F Bravo\nc 20 10 5:0*3 8:1\nf 20 20 10:1\nc -3 -3 -2:0\n"

func TestRoomCells_Synthetic(t *testing.T) {
	maps, err := parseRoomCells([]byte(roomCellsText))
	if err != nil {
		t.Fatal(err)
	}
	g, ok := maps[LairY10]
	if !ok || len(maps) != 1 || len(g.rooms) != 2 {
		t.Fatalf("maps %v, want LairY10 with 2 rooms", maps)
	}
	for _, c := range []struct {
		what    string
		x, y, z float32
		want    string // "" for none
	}{
		{"the fine cell over its coarse cell", 5.2, 10.2, 30.5, "2F Bravo"},
		{"the coarse cell beside the fine one", 5.7, 10.2, 30.5, "1F Alpha"},
		{"a coarse cell", 8.5, 10.9, 31.4, "2F Bravo"},
		{"the nearest coarse cell 2 cells away in x", 10.5, 10.5, 30.5, "2F Bravo"},
		{"the nearest coarse cell 2 cells away in y", 6.5, 12.5, 30.5, "1F Alpha"},
		{"the nearer of two coarse cells", 4.2, 10.5, 30.5, "1F Alpha"},
		{"nothing 3 cells away", 11.5, 10.5, 30.5, ""},
		{"nothing one layer up", 6.5, 10.5, 31.6, ""},
		{"nothing one layer down", 6.5, 10.5, 29.9, ""},
		{"a negative layer, row and column round down", -1.5, -2.5, -4.45, "1F Alpha"},
		{"not a number", float32(math.NaN()), 10.5, 30.5, ""},
	} {
		got, ok := g.at(c.x, c.y, c.z)
		if got != c.want || ok != (c.want != "") {
			t.Errorf("%s: at(%v, %v, %v) = %q, %v; want %q", c.what, c.x, c.y, c.z, got, ok, c.want)
		}
	}

	for _, bad := range []string{
		"map Nowhere\nroom A\n",                      // unknown map
		"c 20 10 5:0\nmap LairY10\nroom A\n",         // a cell before any map
		"room A\nmap LairY10\n",                      // a room before any map
		"map LairY10\nroom A\nroom B\nc 20 10 5:2\n", // a room index past the list
		"map LairY10\nroom A\nc 20 10 5:-1\n",        // a negative room index
		"map LairY10\nroom A\nc 20 10 5:0*0\n",       // a run of 0
		"map LairY10\nroom A\nc 20 10 5:0*x\n",       // a non-numeric run
		"map LairY10\nroom A\nc z 10 5:0\n",          // a non-numeric layer
		"map LairY10\nroom A\nc 20 10 x:0\n",         // a non-numeric column
		"map LairY10\nroom A\nc 20 10 5\n",           // a run without a room
		"map LairY10\nroom A\nc 20 10\n",             // no run
		"map LairY10\nroom A\nc 20 10 5:0*2 6:0\n",   // a cell set twice
		"map LairY10\nroom A\nmap LairY10\nroom A\n", // a repeated map
		"map LairY10\nroom A\nx 20 10 5:0\n",         // an unknown word
	} {
		if _, err := parseRoomCells([]byte(bad)); err == nil {
			t.Errorf("parseRoomCells accepted %q", bad)
		}
	}
}

func TestRoomCells_Embedded(t *testing.T) {
	maps, err := parseRoomCells(data.RoomCells)
	if err != nil {
		t.Fatal(err)
	}
	grids := map[*roomGrid]bool{}
	for _, g := range maps {
		grids[g] = true
	}
	if len(grids) != 10 || len(maps) != 11 {
		t.Errorf("%d maps under %d ids, want 10 under 11 (Oregon has two)", len(grids), len(maps))
	}
	if g := maps[Oregon]; g == nil || maps[Map(434715462383)] != g {
		t.Error("Oregon's two world ids do not share one grid")
	}
	for _, m := range []Map{LairY10, NighthavenLabsY10, FortressY10, ClubHouseY10} {
		if maps[m] == nil {
			t.Errorf("no grid for %v", m)
		}
	}
	if g := maps[LairY10]; g == nil || len(g.rooms) != 73 {
		t.Errorf("LairY10 has %d rooms, want 73", len(maps[LairY10].rooms))
	}
	if g, ok := roomCellsFor(LairY10); !ok || g != roomCells()[LairY10] {
		t.Error("roomCellsFor does not return the parsed table")
	}
	if _, ok := RoomAt(Map(1), 0, 0, 0); ok {
		t.Error("RoomAt names a room on a map without a table")
	}

	// Every body room the HUD names in the Y11S2 fixtures is a room of its map's table, but 2F Lobby.
	for _, name := range []string{"custom_early_plant.rec", "custom_solid_snake.rec"} {
		r := readFixtureRound(t, wirePassFixture("Y11S2", name), true)
		g, ok := roomCellsFor(r.Header.Map)
		if !ok || r.timeline == nil || r.timeline.Rooms == nil {
			t.Fatalf("%s: map %v has no grid, or the round has no rooms", name, r.Header.Map)
		}
		have := map[string]bool{}
		for _, room := range g.rooms {
			have[room] = true
		}
		named, missing := map[string]bool{}, map[string]bool{}
		for _, c := range r.timeline.Rooms.Changes {
			if c.Via != viaBody || c.Status != "observed" || c.Room == "" {
				continue
			}
			named[c.Room] = true
			if !have[c.Room] {
				missing[c.Room] = true
			}
		}
		t.Logf("%s (%v): %d body rooms named, %d not in the table", name, r.Header.Map, len(named), len(missing))
		for room := range missing {
			if room != "2F Lobby" {
				t.Errorf("%s: body room %q is not in the table of %v", name, room, r.Header.Map)
			}
		}
	}
}

func FuzzParseRoomCells(f *testing.F) {
	f.Add([]byte(roomCellsText))
	f.Add([]byte("map Oregon\nroom A\nc 0 0 0:0*3\nf 0 0 0:0\n"))
	f.Add([]byte("map LairY10\nroom A\nc 20 10 5:0*0\n"))
	f.Add(data.RoomCells[:min(len(data.RoomCells), 4096)])
	f.Fuzz(func(t *testing.T, b []byte) {
		maps, err := parseRoomCells(b)
		if err != nil {
			return
		}
		for m, g := range maps {
			for _, cells := range []map[roomKey]int{g.coarse, g.fine} {
				for k, id := range cells {
					if id < 0 || id >= len(g.rooms) {
						t.Fatalf("%v cell %v names room %d of %d", m, k, id, len(g.rooms))
					}
				}
			}
			g.at(0.5, 0.5, 0.5)
		}
	})
}

func TestFloors_Synthetic(t *testing.T) {
	const table = "# comment\n417890697769\t0\tB\n417890697769\t4\t1F\n417890697769\t8\t2F\n398899676157\t-4.45\tEXT\n"
	maps, err := parseFloors([]byte(table))
	if err != nil {
		t.Fatal(err)
	}
	levels := maps[LairY10]
	if len(maps) != 2 || len(levels) != 3 || len(maps[FortressY10]) != 1 {
		t.Fatalf("maps %v, want LairY10 with 3 levels and FortressY10 with 1", maps)
	}
	if !math.IsInf(float64(levels[0].ZLo), -1) || levels[1].ZLo != 2 || levels[2].ZLo != 6 {
		t.Errorf("levels %+v, want ZLo -Inf, 2, 6", levels)
	}
	for _, c := range []struct {
		z    float32
		want string
	}{{-50, "B"}, {1.99, "B"}, {2.0, "1F"}, {5.99, "1F"}, {6, "2F"}, {100, "2F"}} {
		if got, ok := floorAt(levels, c.z); !ok || got.Label != c.want {
			t.Errorf("floorAt(%v) = %+v, %v; want %s", c.z, got, ok, c.want)
		}
	}
	if got, ok := floorAt(levels, float32(math.NaN())); ok {
		t.Errorf("floorAt(NaN) = %+v, want none", got)
	}
	if _, ok := floorAt(nil, 0); ok {
		t.Error("floorAt of no levels found one")
	}

	for _, bad := range []string{
		"417890697769\t4\t1F\n417890697769\t0\tB\n",                     // unsorted rows
		"417890697769\t4\t1F\n417890697769\t4\t2F\n",                    // a repeated height
		"417890697769\t0\tB\n398899676157\t0\tB\n417890697769\t4\t1F\n", // a repeated map block
		"417890697769\tNaN\tB\n",                                        // not a number
		"417890697769\t+Inf\tB\n",                                       // infinite
		"417890697769\t0\t\n",                                           // no label
		"417890697769\t0\n",                                             // two columns
		"417890697769\t0\tB\tx\n",                                       // four columns
		"x\t0\tB\n",                                                     // a non-numeric map
		"0\t0\tB\n",                                                     // map 0
	} {
		if _, err := parseFloors([]byte(bad)); err == nil {
			t.Errorf("parseFloors accepted %q", bad)
		}
	}
}

// floorModes is the pawn z modes (0.1 m bins) measured on our 42 real rounds, per map. The table
// keeps those holding 5 % of a map's samples: not the top one of each map, which holds 2 to 5 %.
var floorModes = map[Map][]float32{
	LairY10:           {27.25, 31.25, 35.25, 39.25},
	NighthavenLabsY10: {27.95, 32.35, 36.75, 41.35},
	FortressY10:       {22.65, 27.05, 31.45},
	ClubHouseY10:      {-4.45, 4.35, 8.25}, // and one ground floor level between -0.5 and +0.5
}

// TestFloors_Embedded requires the floor table to hold the four maps of our rounds, each level within
// 0.1 m of a measured mode, and on Clubhouse one ground floor level between -0.5 and +0.5.
func TestFloors_Embedded(t *testing.T) {
	maps, err := parseFloors(data.Floors)
	if err != nil {
		t.Fatal(err)
	}
	if len(maps) != 4 {
		t.Errorf("%d maps, want 4", len(maps))
	}
	for m, modes := range floorModes {
		levels := maps[m]
		var ground []floorLevel
		matched := 0
		for _, l := range levels {
			near := false
			for _, z := range modes {
				near = near || math.Abs(float64(l.WalkZ-z)) <= 0.1
			}
			switch {
			case near:
				matched++
			case m == ClubHouseY10 && l.WalkZ >= -0.5 && l.WalkZ <= 0.5:
				ground = append(ground, l)
			default:
				t.Errorf("%v: level %+v is not near a measured mode", m, l)
			}
		}
		t.Logf("%v: %d levels, %d near the %d measured modes", m, len(levels), matched, len(modes))
		if matched < 2 || (m == ClubHouseY10) != (len(ground) == 1) || len(ground) > 1 {
			t.Errorf("%v: %d modes matched, %d ground levels; levels %+v", m, matched, len(ground), levels)
		}
		if label, walk, ok := FloorAt(m, modes[0]); !ok || walk != levels[0].WalkZ || label != levels[0].Label {
			t.Errorf("FloorAt(%v, %v) = %q, %v, %v; want the lowest level", m, modes[0], label, walk, ok)
		}
	}
	if _, _, ok := FloorAt(Map(1), 0); ok {
		t.Error("FloorAt names a floor on a map without a table")
	}
}

func FuzzParseFloors(f *testing.F) {
	f.Add([]byte("417890697769\t0\tB\n417890697769\t4\t1F\n"))
	f.Add([]byte("# c\n398899676157\t-4.45\tEXT\n"))
	f.Add([]byte("417890697769\tNaN\tB\n"))
	f.Fuzz(func(t *testing.T, b []byte) {
		maps, err := parseFloors(b)
		if err != nil {
			return
		}
		for m, levels := range maps {
			if len(levels) == 0 || !math.IsInf(float64(levels[0].ZLo), -1) {
				t.Fatalf("%v: levels %+v", m, levels)
			}
			for i := 1; i < len(levels); i++ {
				if !(levels[i].WalkZ > levels[i-1].WalkZ) || !(levels[i].ZLo > levels[i-1].WalkZ) || !(levels[i].ZLo < levels[i].WalkZ) {
					t.Fatalf("%v: levels %+v out of order", m, levels)
				}
			}
			floorAt(levels, 0)
		}
	})
}

func TestSites_Synthetic(t *testing.T) {
	const a, b, c = "aa6e3a4c61000000", "3e763a4c61000000", "0102030405060708"
	if newSiteKey(LairY10, b, a) != newSiteKey(LairY10, a, b) {
		t.Error("the key depends on the order of the bombs")
	}
	if k := newSiteKey(LairY10, a, b); k.Lo != b || k.Hi != a {
		t.Errorf("key %+v, want Lo %s and Hi %s", k, b, a)
	}
	table := "# comment\n417890697769\t" + a + "\t" + b + "\t2F Master Office, 2F R6 Room\n" +
		"417890697769\t" + c + "\t" + b + "\t1F Lab, 1F Lab Support\n"
	sites, err := parseSites([]byte(table))
	if err != nil {
		t.Fatal(err)
	}
	if len(sites) != 2 || sites[newSiteKey(LairY10, b, a)] != "2F Master Office, 2F R6 Room" || sites[newSiteKey(LairY10, c, b)] != "1F Lab, 1F Lab Support" {
		t.Errorf("sites %v", sites)
	}
	if _, ok := sites[newSiteKey(FortressY10, a, b)]; ok {
		t.Error("the pair is found under another map")
	}
	for _, bad := range []string{
		"417890697769\t" + a + "\t2F A, 2F B\n",                                                            // one entity
		"417890697769\t" + a + "\t" + a + "\t2F A, 2F B\n",                                                 // equal entities
		"417890697769\t" + a + "\t" + b + "\t2F A, 2F B\n417890697769\t" + b + "\t" + a + "\t1F C\n",       // two strings for one key
		"417890697769\t" + a + "\t" + b + "\t2F A, 2F B\n417890697769\t" + a + "\t" + b + "\t2F A, 2F B\n", // a repeated key
		"417890697769\t" + a + "\t" + b + "\t\n",                                                           // no site
		"417890697769\tAA6E3A4C61000000\t" + b + "\t2F A\n",                                                // upper case
		"417890697769\taa6e3a4c610000\t" + b + "\t2F A\n",                                                  // 14 digits
		"417890697769\t" + a + "\tzz763a4c61000000\t2F A\n",                                                // not hex
		"x\t" + a + "\t" + b + "\t2F A\n",                                                                  // a non-numeric map
		"0\t" + a + "\t" + b + "\t2F A\n",                                                                  // map 0
	} {
		if _, err := parseSites([]byte(bad)); err == nil {
			t.Errorf("parseSites accepted %q", bad)
		}
	}
}

// TestSites_Embedded requires the site table to parse with the 12 site strings of our 42 real rounds,
// each key on a map of the floor table.
func TestSites_Embedded(t *testing.T) {
	sites, err := parseSites(data.Sites)
	if err != nil {
		t.Fatal(err)
	}
	strs := map[string]bool{}
	for k, s := range sites {
		strs[s] = true
		if _, ok := floorTable()[k.Map]; !ok {
			t.Errorf("key %+v is on a map without a floor table", k)
		}
	}
	if len(sites) != 12 || len(strs) != 12 {
		t.Errorf("%d keys with %d site strings, want 12 and 12", len(sites), len(strs))
	}
}

func FuzzParseSites(f *testing.F) {
	f.Add([]byte("417890697769\taa6e3a4c61000000\t3e763a4c61000000\t2F A, 2F B\n"))
	f.Add([]byte("# c\n1\t0000000000000001\t0000000000000002\tx\n"))
	f.Add([]byte("417890697769\taa6e3a4c61000000\taa6e3a4c61000000\t2F A\n"))
	f.Fuzz(func(t *testing.T, b []byte) {
		sites, err := parseSites(b)
		if err != nil {
			return
		}
		for k, s := range sites {
			if k.Map <= 0 || len(k.Lo) != 16 || len(k.Hi) != 16 || k.Lo >= k.Hi || s == "" {
				t.Fatalf("bad entry %+v %q", k, s)
			}
		}
	})
}
