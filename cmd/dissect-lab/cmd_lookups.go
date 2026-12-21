package main

import (
	"flag"
	"fmt"
	"io"
	"math"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"

	"github.com/redraskal/r6-dissect/dissect"
)

func init() {
	register("lookups", (*lab).lookups)
}

// lookups derives and summarises the lookup tables of dissect/data:
//
//	lookups floors [--tsv] <rounds or match folders…>   the floor levels of each map (floors.tsv)
//	lookups sites [--tsv] <rounds or match folders…>    the site string of each active bomb pair (sites.tsv)
//	lookups summary <round.rec>                          one line: the tables of the round's map and what the sidecar got
func (l *lab) lookups(args []string) error {
	if len(args) == 0 {
		return usageError("want lookups floors, sites or summary")
	}
	switch args[0] {
	case "floors":
		return l.lookupsFloors(args[1:])
	case "sites":
		return l.lookupsSites(args[1:])
	case "summary":
		return l.lookupsSummary(args[1:])
	}
	return usageError(fmt.Sprintf("unknown lookups command %q (want floors, sites or summary)", args[0]))
}

// lookupsSummaryLine is one round's lookups: what the tables hold for its map (dissect.LookupCoverage)
// and what its sidecar got from them.
type lookupsSummaryLine struct {
	Map          dissect.Map `json:"map"`
	Rooms        int         `json:"rooms"`
	FloorLevels  int         `json:"floorLevels"`
	SiteKeys     int         `json:"siteKeys"`
	Site         string      `json:"site"`         // bombSite.site; "" when the sidecar has none
	LookupRooms  int         `json:"lookupRooms"`  // rooms.changes with status "lookup"
	FloorChanges int         `json:"floorChanges"` // rooms.floors
}

// lookupsSummary prints one line for a round: the coverage of its map's tables and the counts of the
// sidecar's lookup keys. It names no player.
func (l *lab) lookupsSummary(args []string) error {
	path, err := l.parse("lookups summary", args, nil)
	if err != nil {
		return err
	}
	r, _, tl, err := readRound(path)
	if err != nil {
		return err
	}
	s := lookupsSummaryLine{Map: r.Header.Map}
	s.Rooms, s.FloorLevels, s.SiteKeys = dissect.LookupCoverage(r.Header.Map)
	if tl.BombSite != nil {
		s.Site = tl.BombSite.Site
	}
	if tl.Rooms != nil {
		for _, c := range tl.Rooms.Changes {
			if c.Status == "lookup" {
				s.LookupRooms++
			}
		}
		s.FloorChanges = len(tl.Rooms.Floors)
	}
	return l.emit(s)
}

// parseRounds handles one lookups command's flags and returns its round files: each argument is a
// round file or a match folder, whose .rec files are taken in name order. Flags may come anywhere.
func parseRounds(name string, args []string, setup func(*flag.FlagSet)) ([]string, error) {
	fs := flag.NewFlagSet(name, flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	if setup != nil {
		setup(fs)
	}
	var paths []string
	for {
		if err := fs.Parse(args); err != nil {
			return nil, flagError(fs, name, err)
		}
		if fs.NArg() == 0 {
			break
		}
		paths = append(paths, fs.Arg(0))
		args = fs.Args()[1:]
	}
	if len(paths) == 0 {
		return nil, usageError("missing <round.rec>")
	}
	var out []string
	for _, p := range paths {
		st, err := os.Stat(p)
		if err != nil {
			return nil, err
		}
		if !st.IsDir() {
			out = append(out, p)
			continue
		}
		m, err := filepath.Glob(filepath.Join(p, "*.rec"))
		if err != nil || len(m) == 0 {
			return nil, fmt.Errorf("%s: no .rec files", p)
		}
		sort.Strings(m)
		out = append(out, m...)
	}
	return out, nil
}

// Floor derivation: 0.1 m bins of z; a bin holding at least floorModeShare of a map's samples is a
// mode; modes closer than floorMerge keep the larger; a level's label is read from samples within
// floorNear of its walk height.
const (
	floorBin       = 0.1
	floorModeShare = 0.05
	floorMerge     = 1.5
	floorNear      = 0.3
)

// placedSample is an alive action-phase character sample with the floor prefix of its room ("B",
// "1F", …; "" when no room is known).
type placedSample struct {
	z      float32
	prefix string
}

// actionSpan returns the first tick of the action phase and the round's end tick (the last tick of
// the clock when the end is not known); false when the round has no action phase.
func actionSpan(tl *dissect.Timeline) (from, to uint32, ok bool) {
	for _, p := range tl.Clock.Phases {
		if p.Phase == dissect.ActionPhase {
			from, ok = p.Tick, true
			break
		}
	}
	to = tl.Clock.TickLast
	if tl.Clock.End != nil {
		to = tl.Clock.End.Tick
	}
	return from, to, ok
}

// roomPrefix is the floor prefix of a room name: "1F Lobby" gives "1F".
func roomPrefix(room string) string {
	p, _, _ := strings.Cut(room, " ")
	return p
}

// placedSamples returns the character samples of a round from the action phase to its end, each up to
// its owner's death (the earliest Kill they are the target of or Death they are the actor of), with the
// floor prefix of the HUD's body room when the round has observed rooms (Y11S2), else of dissect.RoomAt.
func placedSamples(r *dissect.Reader, tl *dissect.Timeline) []placedSample {
	from, to, ok := actionSpan(tl)
	if tl.Positions == nil || !ok {
		return nil
	}
	owner := map[string]string{}
	for _, e := range tl.Entities {
		if e.Kind == "character" && e.Owner != "" {
			owner[e.ID] = e.Owner
		}
	}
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
	body := map[string][]dissect.TimelineRoomChange{}
	if tl.Rooms != nil {
		for _, c := range tl.Rooms.Changes {
			if c.Via == "body" && c.Status == "observed" {
				body[c.Player] = append(body[c.Player], c)
			}
		}
	}
	var out []placedSample
	for _, s := range tl.Positions.Samples {
		who, ok := owner[s.Entity]
		if !ok || s.Tick < from || s.Tick > to {
			continue
		}
		if d, dead := death[who]; dead && s.Tick > d {
			continue
		}
		room := ""
		if len(body) > 0 {
			ch := body[who]
			i := sort.Search(len(ch), func(i int) bool { return ch[i].Tick > s.Tick })
			if i > 0 {
				room = ch[i-1].Room
			}
		} else {
			room, _ = dissect.RoomAt(r.Header.Map, s.X, s.Y, s.Z)
		}
		out = append(out, placedSample{z: s.Z, prefix: roomPrefix(room)})
	}
	return out
}

// floorRow is one floor level of a map.
type floorRow struct {
	Map     int64    `json:"map"`
	MapName string   `json:"mapName"`
	Level   int      `json:"level"` // from 0, the lowest
	WalkZ   float32  `json:"walkZ"`
	ZLo     *float32 `json:"zLo,omitempty"` // the midpoint to the level below; absent on the lowest
	Samples int      `json:"samples"`       // the map's samples within 0.3 m of walkZ
	Share   float64  `json:"share"`         // of all the map's samples
	Label   string   `json:"label"`
}

// deriveFloors returns the floor levels of one map's samples: the centres of the 0.1 m bins holding at
// least 5 % of them, a bin within 1.5 m of a larger one dropped, from the lowest; the label is the most
// common prefix other than EXT of the samples within 0.3 m of the walk height (EXT when there is none;
// ties go to the first in name order).
func deriveFloors(m dissect.Map, samples []placedSample) []floorRow {
	bins := map[int]int{}
	for _, s := range samples {
		bins[int(math.Floor(float64(s.z)/floorBin))]++
	}
	var modes []int
	for b, n := range bins {
		if float64(n) >= floorModeShare*float64(len(samples)) {
			modes = append(modes, b)
		}
	}
	sort.Slice(modes, func(i, j int) bool {
		if bins[modes[i]] != bins[modes[j]] {
			return bins[modes[i]] > bins[modes[j]]
		}
		return modes[i] < modes[j]
	})
	centre := func(b int) float32 { return float32((float64(b) + 0.5) * floorBin) }
	var kept []float32
	for _, b := range modes {
		z, far := centre(b), true
		for _, k := range kept {
			far = far && math.Abs(float64(z-k)) >= floorMerge
		}
		if far {
			kept = append(kept, z)
		}
	}
	sort.Slice(kept, func(i, j int) bool { return kept[i] < kept[j] })
	rows := make([]floorRow, 0, len(kept))
	for i, walk := range kept {
		row := floorRow{Map: int64(m), MapName: m.String(), Level: i, WalkZ: walk, Label: "EXT"}
		if i > 0 {
			lo := kept[i-1] + (walk-kept[i-1])/2
			row.ZLo = &lo
		}
		prefixes := map[string]int{}
		for _, s := range samples {
			if math.Abs(float64(s.z-walk)) <= floorNear {
				row.Samples++
				if s.prefix != "" && s.prefix != "EXT" {
					prefixes[s.prefix]++
				}
			}
		}
		row.Share = float64(row.Samples) / float64(len(samples))
		best := 0
		for p, n := range prefixes {
			if n > best || (n == best && p < row.Label) {
				row.Label, best = p, n
			}
		}
		rows = append(rows, row)
	}
	return rows
}

// lookupsFloors prints the floor levels of each map of the rounds, from their alive action-phase
// character samples (see deriveFloors), one JSON line per level; --tsv prints the rows of floors.tsv
// instead (map id, walk height, label).
func (l *lab) lookupsFloors(args []string) error {
	var tsv bool
	files, err := parseRounds("lookups floors", args, func(fs *flag.FlagSet) {
		fs.BoolVar(&tsv, "tsv", false, "print the rows of dissect/data/floors.tsv")
	})
	if err != nil {
		return err
	}
	samples := map[dissect.Map][]placedSample{}
	for _, f := range files {
		r, _, tl, err := readRound(f)
		if err != nil {
			return err
		}
		samples[r.Header.Map] = append(samples[r.Header.Map], placedSamples(r, tl)...)
	}
	maps := make([]dissect.Map, 0, len(samples))
	for m, s := range samples {
		if len(s) > 0 {
			maps = append(maps, m)
		}
	}
	sort.Slice(maps, func(i, j int) bool { return maps[i] < maps[j] })
	for _, m := range maps {
		for _, row := range deriveFloors(m, samples[m]) {
			if tsv {
				fmt.Fprintf(&l.out, "%d\t%s\t%s\n", row.Map, strconv.FormatFloat(float64(row.WalkZ), 'f', 2, 32), row.Label)
				continue
			}
			if err := l.emit(row); err != nil {
				return err
			}
		}
	}
	return nil
}

// siteRow is one bomb site: a map's two active bombs (in order) and the round header's site string.
type siteRow struct {
	Map     int64  `json:"map"`
	MapName string `json:"mapName"`
	Lo      string `json:"lo"`
	Hi      string `json:"hi"`
	Site    string `json:"site"`
	Rounds  int    `json:"rounds"` // rounds with this pair
}

// lookupsSites prints, for each pair of active bombs of the rounds' bombSite, the header's site string,
// one JSON line per pair sorted by map and bombs; --tsv prints the rows of sites.tsv instead (map id,
// bombs, site). A round with no bombSite or no site string is skipped; a pair with two site strings
// is an error.
func (l *lab) lookupsSites(args []string) error {
	var tsv bool
	files, err := parseRounds("lookups sites", args, func(fs *flag.FlagSet) {
		fs.BoolVar(&tsv, "tsv", false, "print the rows of dissect/data/sites.tsv")
	})
	if err != nil {
		return err
	}
	rows := map[[3]string]*siteRow{}
	for _, f := range files {
		r, _, tl, err := readRound(f)
		if err != nil {
			return err
		}
		if tl.BombSite == nil || len(tl.BombSite.Bombs) != 2 || r.Header.Site == "" {
			continue
		}
		lo, hi := tl.BombSite.Bombs[0].Entity, tl.BombSite.Bombs[1].Entity
		if hi < lo {
			lo, hi = hi, lo
		}
		k := [3]string{strconv.FormatInt(int64(r.Header.Map), 10), lo, hi}
		row := rows[k]
		if row == nil {
			row = &siteRow{Map: int64(r.Header.Map), MapName: r.Header.Map.String(), Lo: lo, Hi: hi, Site: r.Header.Site}
			rows[k] = row
		}
		if row.Site != r.Header.Site {
			return fmt.Errorf("%s: the bombs %s %s have two site strings", f, lo, hi)
		}
		row.Rounds++
	}
	out := make([]*siteRow, 0, len(rows))
	for _, row := range rows {
		out = append(out, row)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Map != out[j].Map {
			return out[i].Map < out[j].Map
		}
		if out[i].Lo != out[j].Lo {
			return out[i].Lo < out[j].Lo
		}
		return out[i].Hi < out[j].Hi
	})
	for _, row := range out {
		if tsv {
			fmt.Fprintf(&l.out, "%d\t%s\t%s\t%s\n", row.Map, row.Lo, row.Hi, row.Site)
			continue
		}
		if err := l.emit(row); err != nil {
			return err
		}
	}
	return nil
}
