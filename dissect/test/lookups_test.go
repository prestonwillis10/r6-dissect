package test

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/redraskal/r6-dissect/dissect"
	"github.com/redraskal/r6-dissect/dissect/data"
)

// tableRooms reads the room names of each map of dissect/data/room_cells.txt, by map name, without
// the parser under test.
func tableRooms(t *testing.T) map[string]map[string]bool {
	t.Helper()
	out := map[string]map[string]bool{}
	var current map[string]bool
	for _, ln := range strings.Split(string(data.RoomCells), "\n") {
		switch word, rest, _ := strings.Cut(ln, " "); word {
		case "map":
			current = map[string]bool{}
			out[rest] = current
		case "room":
			current[rest] = true
		}
	}
	if len(out) == 0 {
		t.Fatal("no maps in room_cells.txt")
	}
	return out
}

// siteRooms returns the rooms a site string names: "2F A, 2F B" gives 2F A and 2F B.
func siteRooms(site string) map[string]bool {
	out := map[string]bool{}
	for _, s := range strings.Split(site, ", ") {
		out[s] = true
	}
	return out
}

// lookupCheck is what the lookup keys of one round's sidecar hold.
type lookupCheck struct {
	lookupRooms, observedRooms int             // non-empty body room changes by status
	playersWithRoom            map[string]bool // players with a lookup room change
	floors                     int
	notInTable                 []string // lookup rooms not in the map's table
	badFloor                   []string // floor changes with a label or status out of place
	afterDeath                 int      // lookup room or floor changes after the player's death
	unsorted                   bool
}

func checkLookups(t *testing.T, r *dissect.Reader, tl *dissect.Timeline, rooms map[string]map[string]bool) lookupCheck {
	t.Helper()
	c := lookupCheck{playersWithRoom: map[string]bool{}}
	if tl.Rooms == nil {
		return c
	}
	death := deathTicks(tl)
	table := rooms[r.Header.Map.String()]
	var last uint32
	for _, ch := range tl.Rooms.Changes {
		if ch.Room == "" {
			continue
		}
		switch ch.Status {
		case "observed":
			c.observedRooms++
			continue
		case "lookup":
		default:
			t.Errorf("room change status %q", ch.Status)
			continue
		}
		c.lookupRooms++
		c.playersWithRoom[ch.Player] = true
		if !table[ch.Room] || ch.Via != "body" || ch.TimeSeconds == nil {
			c.notInTable = append(c.notInTable, ch.Room)
		}
		if d, dead := death[ch.Player]; dead && ch.Tick > d {
			c.afterDeath++
		}
		c.unsorted = c.unsorted || ch.Tick < last
		last = ch.Tick
	}
	last = 0
	for _, f := range tl.Rooms.Floors {
		c.floors++
		switch {
		case f.Status != "lookup" || f.TimeSeconds == nil:
			c.badFloor = append(c.badFloor, f.Floor+" "+f.Status)
		case f.Floor != "B" && f.Floor != "1F" && f.Floor != "2F" && f.Floor != "EXT":
			c.badFloor = append(c.badFloor, f.Floor)
		}
		if d, dead := death[f.Player]; dead && f.Tick > d {
			c.afterDeath++
		}
		c.unsorted = c.unsorted || f.Tick < last
		last = f.Tick
	}
	return c
}

// TestTimeline_Lookups requires, on the Y11S3 fixtures, a lookup room change for every player, each
// a room of the map's table, and on the Y11S2 fixtures none (the HUD names rooms there); floor changes
// on all five, none after a player's death; the bomb site equal to the round JSON's site and a bomb
// in a room it names; and the round JSON unchanged.
func TestTimeline_Lookups(t *testing.T) {
	quietLogs(t)
	rooms := tableRooms(t)
	for _, path := range timelineFixtures(t, "Y11S2", "Y11S3") {
		name := filepath.Base(path)
		t.Run(name, func(t *testing.T) {
			r, tl := lookupRead(t, path)
			c := checkLookups(t, r, tl, rooms)
			t.Logf("%v: %d lookup and %d observed room changes, %d players with a lookup room, %d floor changes",
				r.Header.Map, c.lookupRooms, c.observedRooms, len(c.playersWithRoom), c.floors)
			if r.Header.CodeVersion == dissect.Y11S2 {
				if c.lookupRooms != 0 || c.observedRooms == 0 {
					t.Errorf("Y11S2: %d lookup and %d observed room changes; want none and some", c.lookupRooms, c.observedRooms)
				}
			} else if c.observedRooms != 0 || len(c.playersWithRoom) != len(r.Header.Players) {
				t.Errorf("Y11S3: %d observed room changes, %d of %d players with a lookup room; want none and all",
					c.observedRooms, len(c.playersWithRoom), len(r.Header.Players))
			}
			if len(c.notInTable) > 0 || len(c.badFloor) > 0 || c.afterDeath > 0 || c.unsorted || c.floors == 0 {
				t.Errorf("rooms not in the table %q, bad floors %q, %d after death, unsorted %v, %d floor changes",
					c.notInTable, c.badFloor, c.afterDeath, c.unsorted, c.floors)
			}
			bs := tl.BombSite
			if bs == nil || bs.Site != r.Header.Site || bs.SiteStatus != "lookup" {
				t.Fatalf("bomb site %+v, want the round's site", bs)
			}
			named := 0
			for _, b := range bs.Bombs {
				if siteRooms(bs.Site)[b.Room] {
					named++
				}
			}
			if named == 0 {
				t.Errorf("no bomb is in a room the site names: %+v", bs.Bombs)
			}
			if !goldenMatches(t, path, r) {
				t.Error("the round JSON with the timeline on differs from its golden")
			}
		})
	}
}
