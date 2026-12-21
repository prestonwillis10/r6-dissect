// Layout ported from github.com/SorrowXXX/r6-rec-reverse (commit 4a3e4cb, MIT); verified on our replays, see TestRoomCells_Synthetic.

package dissect

import (
	"bufio"
	"bytes"
	"fmt"
	"math"
	"strconv"
	"strings"
	"sync"

	"github.com/redraskal/r6-dissect/dissect/data"
)

// The room-cell grid (dissect/data/room_cells.txt): coarse cells of 1 m and fine cells of 0.5 m in x
// and y, in layers of 1.5 m in z; a place no cell covers takes the nearest coarse cell of its layer
// within roomSearch cells in x and y.
const (
	roomCoarse = 1.0
	roomFine   = 0.5
	roomLayer  = 1.5
	roomSearch = 2
)

// roomKey is a cell: its layer, row and column.
type roomKey struct{ z, y, x int }

// roomGrid is one map's rooms and cells. A cell holds an index into rooms.
type roomGrid struct {
	rooms        []string
	coarse, fine map[roomKey]int
}

// roomMapAliases are world ids the table names under a map name other than their Map.String().
var roomMapAliases = map[string][]Map{"Oregon": {Map(434715462383)}}

// roomMapsByName returns every Map known by name, with the aliases.
func roomMapsByName() map[string][]Map {
	out := map[string][]Map{}
	for m, name := range _Map_map {
		out[name] = append(out[name], m)
	}
	for name, ms := range roomMapAliases {
		out[name] = append(out[name], ms...)
	}
	return out
}

// parseRoomCells reads the room-cell table: "map <name>" opens a map, "room <name>" adds its next
// room (numbered from 0), and "<c|f> <layer> <row> <col>:<room>[*<run>] ..." sets run cells of one
// row from col on (c: coarse, f: fine). A line starting with "#" is a comment. Every error fails
// the whole table.
func parseRoomCells(b []byte) (map[Map]*roomGrid, error) {
	byName := roomMapsByName()
	out := map[Map]*roomGrid{}
	seen := map[string]bool{}
	var g *roomGrid
	sc := bufio.NewScanner(bytes.NewReader(b))
	sc.Buffer(make([]byte, 0, 64*1024), 1<<20)
	for n := 1; sc.Scan(); n++ {
		line := strings.TrimSuffix(sc.Text(), "\r")
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		word, rest, _ := strings.Cut(line, " ")
		switch word {
		case "map":
			ms, ok := byName[rest]
			if !ok || seen[rest] {
				return nil, fmt.Errorf("room cells line %d: unknown or repeated map %q", n, rest)
			}
			seen[rest] = true
			g = &roomGrid{coarse: map[roomKey]int{}, fine: map[roomKey]int{}}
			for _, m := range ms {
				out[m] = g
			}
		case "room":
			if g == nil || rest == "" {
				return nil, fmt.Errorf("room cells line %d: a room outside a map", n)
			}
			g.rooms = append(g.rooms, rest)
		case "c", "f":
			if g == nil {
				return nil, fmt.Errorf("room cells line %d: cells outside a map", n)
			}
			cells := g.coarse
			if word == "f" {
				cells = g.fine
			}
			if err := readRoomRow(cells, len(g.rooms), strings.Fields(rest)); err != nil {
				return nil, fmt.Errorf("room cells line %d: %w", n, err)
			}
		default:
			return nil, fmt.Errorf("room cells line %d: unknown word %q", n, word)
		}
	}
	if err := sc.Err(); err != nil {
		return nil, err
	}
	return out, nil
}

// readRoomRow reads "<layer> <row> <col>:<room>[*<run>] ..." into cells. A room index outside
// [0, rooms), a run below 1 or a cell set twice is an error.
func readRoomRow(cells map[roomKey]int, rooms int, f []string) error {
	if len(f) < 3 {
		return fmt.Errorf("%d fields, want at least 3", len(f))
	}
	z, errZ := strconv.Atoi(f[0])
	y, errY := strconv.Atoi(f[1])
	if errZ != nil || errY != nil {
		return fmt.Errorf("bad layer or row %q %q", f[0], f[1])
	}
	for _, run := range f[2:] {
		at, what, ok := strings.Cut(run, ":")
		room, count, many := strings.Cut(what, "*")
		x, errX := strconv.Atoi(at)
		id, errID := strconv.Atoi(room)
		n, errN := 1, error(nil)
		if many {
			n, errN = strconv.Atoi(count)
		}
		if !ok || errX != nil || errID != nil || errN != nil || id < 0 || id >= rooms || n < 1 || n > 1<<16 {
			return fmt.Errorf("bad cells %q", run)
		}
		for i := range n {
			k := roomKey{z, y, x + i}
			if _, dup := cells[k]; dup {
				return fmt.Errorf("cell %v set twice", k)
			}
			cells[k] = id
		}
	}
	return nil
}

// at returns the room at x, y, z (metres, z up, the feet): the fine cell's, else the coarse cell's,
// else that of the nearest coarse cell of the same layer within roomSearch cells in x and y, by the
// horizontal distance to the cell's centre. false when there is none or a coordinate is not finite.
func (g *roomGrid) at(x, y, z float32) (string, bool) {
	fx, fy, fz := float64(x), float64(y), float64(z)
	for _, v := range []float64{fx, fy, fz} {
		if math.IsNaN(v) || math.IsInf(v, 0) || math.Abs(v) > 1e6 {
			return "", false
		}
	}
	key := func(size float64) roomKey {
		return roomKey{int(math.Floor(fz / roomLayer)), int(math.Floor(fy / size)), int(math.Floor(fx / size))}
	}
	if id, ok := g.fine[key(roomFine)]; ok {
		return g.rooms[id], true
	}
	c := key(roomCoarse)
	if id, ok := g.coarse[c]; ok {
		return g.rooms[id], true
	}
	best, found := math.Inf(1), -1
	for dy := -roomSearch; dy <= roomSearch; dy++ {
		for dx := -roomSearch; dx <= roomSearch; dx++ {
			k := roomKey{c.z, c.y + dy, c.x + dx}
			if id, ok := g.coarse[k]; ok {
				if d := math.Hypot(float64(k.x)+0.5-fx, float64(k.y)+0.5-fy); d < best {
					best, found = d, id
				}
			}
		}
	}
	if found < 0 {
		return "", false
	}
	return g.rooms[found], true
}

// roomCells is the embedded room-cell table, parsed once; nil when it does not parse (the tests
// fail then, a read never does).
var roomCells = sync.OnceValue(func() map[Map]*roomGrid {
	g, err := parseRoomCells(data.RoomCells)
	if err != nil {
		return nil
	}
	return g
})

// roomCellsFor returns the room grid of m.
func roomCellsFor(m Map) (*roomGrid, bool) {
	g, ok := roomCells()[m]
	return g, ok
}

// RoomAt returns the room of the embedded room-cell table at x, y, z (metres, z up, the feet) on
// map m, as the HUD of Y11S2 names it ("1F Lobby"). false when m has no table or no room is near.
func RoomAt(m Map, x, y, z float32) (string, bool) {
	g, ok := roomCellsFor(m)
	if !ok {
		return "", false
	}
	return g.at(x, y, z)
}
