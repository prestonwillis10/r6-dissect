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
