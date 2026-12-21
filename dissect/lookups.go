// Layout ported from github.com/SorrowXXX/r6-rec-reverse (commit 4a3e4cb, MIT); verified on our replays, see TestRoomCells_Synthetic.

package dissect

import (
	"bufio"
	"bytes"
	"fmt"
	"math"
	"sort"
	"strconv"
	"strings"
	"sync"

	"github.com/redraskal/r6-dissect/dissect/data"
	wire "github.com/redraskal/r6-dissect/dissect/wire"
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

// floorLevel is one floor of a map: the height players walk at, the lowest z that is on it (the
// midpoint to the level below; -Inf for the lowest) and its label ("B", "1F", "2F", "EXT").
type floorLevel struct {
	ZLo, WalkZ float32
	Label      string
}

// parseFloors reads the floor table (dissect/data/floors.tsv): rows of map id, walk height in metres
// and label, tab-separated, each map's rows together and in ascending height. A line starting with
// "#" is a comment. Every error fails the whole table.
func parseFloors(b []byte) (map[Map][]floorLevel, error) {
	out := map[Map][]floorLevel{}
	var current Map
	sc := bufio.NewScanner(bytes.NewReader(b))
	for n := 1; sc.Scan(); n++ {
		line := strings.TrimSuffix(sc.Text(), "\r")
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		f := strings.Split(line, "\t")
		if len(f) != 3 {
			return nil, fmt.Errorf("floor table line %d: %d columns, want 3", n, len(f))
		}
		id, err := strconv.ParseInt(f[0], 10, 64)
		if err != nil || id <= 0 {
			return nil, fmt.Errorf("floor table line %d: bad map id %q", n, f[0])
		}
		walk, err := strconv.ParseFloat(f[1], 32)
		if err != nil || math.IsNaN(walk) || math.IsInf(walk, 0) || strings.TrimSpace(f[2]) == "" {
			return nil, fmt.Errorf("floor table line %d: bad height %q or label %q", n, f[1], f[2])
		}
		m := Map(id)
		levels, seen := out[m]
		if seen && m != current {
			return nil, fmt.Errorf("floor table line %d: map %d is not in one block", n, id)
		}
		current = m
		l := floorLevel{ZLo: float32(math.Inf(-1)), WalkZ: float32(walk), Label: f[2]}
		if k := len(levels); k > 0 {
			below := levels[k-1].WalkZ
			l.ZLo = below + (l.WalkZ-below)/2
			if !(below < l.ZLo && l.ZLo < l.WalkZ) {
				return nil, fmt.Errorf("floor table line %d: height %v is not above %v", n, l.WalkZ, below)
			}
		}
		out[m] = append(levels, l)
	}
	if err := sc.Err(); err != nil {
		return nil, err
	}
	return out, nil
}

// floorAt returns the level z (metres, the feet) is on: the highest whose ZLo is at most z.
func floorAt(levels []floorLevel, z float32) (floorLevel, bool) {
	for i := len(levels) - 1; i >= 0; i-- {
		if z >= levels[i].ZLo {
			return levels[i], true
		}
	}
	return floorLevel{}, false
}

// floorTable is the embedded floor table, parsed once; nil when it does not parse.
var floorTable = sync.OnceValue(func() map[Map][]floorLevel {
	f, err := parseFloors(data.Floors)
	if err != nil {
		return nil
	}
	return f
})

// FloorAt returns the label and walk height of the floor at height z (metres, z up, the feet) on map
// m, from the embedded floor table. false when m has no table or z is not a number.
func FloorAt(m Map, z float32) (label string, walkZ float32, ok bool) {
	l, ok := floorAt(floorTable()[m], z)
	return l.Label, l.WalkZ, ok
}

// siteKey is a bomb site: the map and its two active bomb entities (16 hex digits), in order.
type siteKey struct {
	Map    Map
	Lo, Hi string
}

// newSiteKey returns the key of the bombs a and b on map m, in either order.
func newSiteKey(m Map, a, b string) siteKey {
	if b < a {
		a, b = b, a
	}
	return siteKey{m, a, b}
}

// isEntityID reports whether s is an entity id as the timeline writes it: 16 lower-case hex digits.
func isEntityID(s string) bool {
	if len(s) != 16 {
		return false
	}
	for _, c := range s {
		if (c < '0' || c > '9') && (c < 'a' || c > 'f') {
			return false
		}
	}
	return true
}

// parseSites reads the site table (dissect/data/sites.tsv): rows of map id, bomb entity, bomb entity
// and the site string as the round header writes it, tab-separated. A line starting with "#" is a
// comment. Every error fails the whole table, a key given twice included.
func parseSites(b []byte) (map[siteKey]string, error) {
	out := map[siteKey]string{}
	sc := bufio.NewScanner(bytes.NewReader(b))
	for n := 1; sc.Scan(); n++ {
		line := strings.TrimSuffix(sc.Text(), "\r")
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		f := strings.Split(line, "\t")
		if len(f) != 4 {
			return nil, fmt.Errorf("site table line %d: %d columns, want 4", n, len(f))
		}
		id, err := strconv.ParseInt(f[0], 10, 64)
		if err != nil || id <= 0 {
			return nil, fmt.Errorf("site table line %d: bad map id %q", n, f[0])
		}
		if !isEntityID(f[1]) || !isEntityID(f[2]) || f[1] == f[2] || strings.TrimSpace(f[3]) == "" {
			return nil, fmt.Errorf("site table line %d: bad bombs %q %q or site %q", n, f[1], f[2], f[3])
		}
		k := newSiteKey(Map(id), f[1], f[2])
		if _, dup := out[k]; dup {
			return nil, fmt.Errorf("site table line %d: the bombs %s %s are given twice", n, f[1], f[2])
		}
		out[k] = f[3]
	}
	if err := sc.Err(); err != nil {
		return nil, err
	}
	return out, nil
}

// siteTable is the embedded site table, parsed once; nil when it does not parse.
var siteTable = sync.OnceValue(func() map[siteKey]string {
	s, err := parseSites(data.Sites)
	if err != nil {
		return nil
	}
	return s
})

// LookupCoverage returns what the embedded tables hold for map m: its rooms, floor levels and bomb
// sites (pairs of active bombs).
func LookupCoverage(m Map) (rooms, floorLevels, siteKeys int) {
	if g, ok := roomCellsFor(m); ok {
		rooms = len(g.rooms)
	}
	for k := range siteTable() {
		if k.Map == m {
			siteKeys++
		}
	}
	return rooms, len(floorTable()[m]), siteKeys
}

func init() { registerWireTracker(90, true, newLookupsTracker) }

// statusLookup marks a value read from a table of dissect/data.
const statusLookup = "lookup"

// bombRoomLift is how far above a bomb's position its room is looked up: the bomb lies on the floor,
// at the bottom of a cell layer.
const bombRoomLift = 0.3

// lookupsTracker names, in finish, what earlier trackers wrote: each player's room (when the HUD named
// none) and floor at every position sample (section 04), and the bomb site and each bomb's room
// (section 07), from the tables of the round's map. A key whose table or input is missing stays absent.
// Timeline-only (order 90).
type lookupsTracker struct {
	m      Map
	rooms  *roomGrid          // nil: no room table for the map
	floors []floorLevel       // nil: no floor table
	sites  map[siteKey]string // the site table
}

func newLookupsTracker(p *wirePass) wireTracker {
	m := p.r.Header.Map
	g, _ := roomCellsFor(m)
	return newLookupsTrackerWith(m, g, floorTable()[m], siteTable())
}

func newLookupsTrackerWith(m Map, rooms *roomGrid, floors []floorLevel, sites map[siteKey]string) *lookupsTracker {
	return &lookupsTracker{m: m, rooms: rooms, floors: floors, sites: sites}
}

func (*lookupsTracker) hud(uint32, bool, wire.Token) {}

func (t *lookupsTracker) finish(p *wirePass) {
	if p.tl == nil {
		return
	}
	t.places(p)
	t.bombSite(p.tl.BombSite)
}

// places adds, per player, a "lookup" body room change at each change of the room of their position
// samples, and a floor change at each change of their floor level, up to their death (the earliest
// Kill they are the target of or Death they are the actor of). A sample in no room keeps the room
// before it. No room change is added when the HUD named a room in the round. Both lists are sorted by
// tick, then header index.
func (t *lookupsTracker) places(p *wirePass) {
	if p.tl.Positions == nil || (t.rooms == nil && t.floors == nil) {
		return
	}
	players := p.r.Header.Players
	owner := map[string]int{} // entity id → header index
	for h, i := range p.characters {
		if i >= 0 && i < len(players) {
			owner[h.String()] = i
		}
	}
	death := map[string]uint32{}
	dies := func(who string, tick uint32) {
		if d, ok := death[who]; who != "" && (!ok || tick < d) {
			death[who] = tick
		}
	}
	for _, e := range p.tl.Events {
		switch e.Type {
		case Kill:
			dies(e.Target, e.Tick)
		case Death:
			dies(e.Actor, e.Tick)
		}
	}
	rooms := t.rooms
	if p.tl.Rooms != nil {
		for _, c := range p.tl.Rooms.Changes {
			if c.Status == "observed" && c.Room != "" {
				rooms = nil // observed and looked-up names never mix
				break
			}
		}
	}
	type change struct {
		tick   uint32
		player int
		room   *TimelineRoomChange
		floor  *TimelineFloorChange
	}
	var out []change
	lastRoom := map[int]string{}
	lastLevel := map[int]float32{}
	samples := append([]TimelinePosition(nil), p.tl.Positions.Samples...)
	sort.SliceStable(samples, func(i, j int) bool { return samples[i].Tick < samples[j].Tick })
	for _, s := range samples {
		i, ok := owner[s.Entity]
		if !ok {
			continue
		}
		name := players[i].Username
		if d, dead := death[name]; dead && s.Tick > d {
			continue
		}
		var secs *float64
		if s.TimeSeconds != nil {
			v := *s.TimeSeconds
			secs = &v
		}
		if rooms != nil {
			if room, ok := rooms.at(s.X, s.Y, s.Z); ok && room != lastRoom[i] {
				lastRoom[i] = room
				out = append(out, change{tick: s.Tick, player: i, room: &TimelineRoomChange{
					Tick: s.Tick, TimeSeconds: secs, Player: name, Room: room, Via: viaBody, Status: statusLookup}})
			}
		}
		if l, ok := floorAt(t.floors, s.Z); ok {
			if prev, seen := lastLevel[i]; !seen || prev != l.WalkZ {
				lastLevel[i] = l.WalkZ
				out = append(out, change{tick: s.Tick, player: i, floor: &TimelineFloorChange{
					Tick: s.Tick, TimeSeconds: secs, Player: name, Floor: l.Label, Status: statusLookup}})
			}
		}
	}
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].tick != out[j].tick {
			return out[i].tick < out[j].tick
		}
		return out[i].player < out[j].player
	})
	var roomChanges []TimelineRoomChange
	var floorChanges []TimelineFloorChange
	for _, c := range out {
		if c.room != nil {
			roomChanges = append(roomChanges, *c.room)
		} else {
			floorChanges = append(floorChanges, *c.floor)
		}
	}
	if len(roomChanges) == 0 && len(floorChanges) == 0 {
		return
	}
	if p.tl.Rooms == nil {
		p.tl.Rooms = &TimelineRooms{Changes: []TimelineRoomChange{}}
	}
	p.tl.Rooms.Changes = append(p.tl.Rooms.Changes, roomChanges...)
	p.tl.Rooms.Floors = floorChanges
}

// bombSite names the site of the round's two active bombs and the room of each bomb, from the tables.
func (t *lookupsTracker) bombSite(bs *TimelineBombSite) {
	if bs == nil || len(bs.Bombs) != 2 {
		return
	}
	if site, ok := t.sites[newSiteKey(t.m, bs.Bombs[0].Entity, bs.Bombs[1].Entity)]; ok {
		bs.Site, bs.SiteStatus = site, statusLookup
	}
	if t.rooms == nil {
		return
	}
	for i := range bs.Bombs {
		b := &bs.Bombs[i]
		if room, ok := t.rooms.at(b.X, b.Y, b.Z+bombRoomLift); ok {
			b.Room = room
		}
	}
}
