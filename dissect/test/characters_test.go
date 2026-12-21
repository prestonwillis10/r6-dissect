package test

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"

	"github.com/redraskal/r6-dissect/dissect"
	wire "github.com/redraskal/r6-dissect/dissect/wire"
)

// characterRound is what the character checks need from one round read with the timeline on.
type characterRound struct {
	r       *dissect.Reader
	tl      *dissect.Timeline
	tlErr   error
	link    wire.ControllerLink
	records map[string][]uint32 // Entity channel record ticks of each character entity id
}

func readCharacterRound(t *testing.T, path string) characterRound {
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
	r.EnableTimeline()
	b := r.Data() // only available before Read
	if err := r.Read(); !dissect.Ok(err) {
		t.Fatal(err)
	}
	tl, tlErr := r.Timeline()
	lay, err := wire.Walk(b)
	if err != nil {
		t.Fatal(err)
	}
	pre, _ := wire.ParsePrelude(b)
	ids := make([]uint64, len(r.Header.Players))
	for i, p := range r.Header.Players {
		ids[i] = p.ID
	}
	out := characterRound{r: r, tl: tl, tlErr: tlErr, link: wire.LinkControllers(b, lay, pre, ids), records: map[string][]uint32{}}
	if tlErr != nil {
		return out
	}
	for _, e := range tl.Entities {
		if e.Kind == "character" {
			out.records[e.ID] = nil
		}
	}
	if _, err := wire.DecodeMovement(b, lay, func(g wire.Group) error {
		for _, rec := range g.Records {
			if ticks, ok := out.records[rec.Entity.String()]; ok {
				out.records[rec.Entity.String()] = append(ticks, g.Envelope.Tick)
			}
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	return out
}

// characterOwners returns the owners of the character entities, each once, sorted.
func characterOwners(tl *dissect.Timeline) []string {
	seen := map[string]bool{}
	var out []string
	for _, e := range tl.Entities {
		if e.Kind == "character" && !seen[e.Owner] {
			seen[e.Owner] = true
			out = append(out, e.Owner)
		}
	}
	sort.Strings(out)
	return out
}

func TestTimeline_Characters(t *testing.T) {
	for _, path := range timelineFixtures(t, "Y11S2", "Y11S3") {
		t.Run(filepath.Base(path), func(t *testing.T) {
			c := readCharacterRound(t, path)
			if c.tlErr != nil {
				t.Fatalf("timeline: %v", c.tlErr)
			}
			usernames := map[string]bool{}
			for _, p := range c.r.Header.Players {
				usernames[p.Username] = true
			}
			n := 0
			ids := map[string]bool{}
			for i, e := range c.tl.Entities {
				if i > 0 && c.tl.Entities[i-1].ID > e.ID {
					t.Errorf("entities not sorted by id at %d", i)
				}
				if ids[e.ID] {
					t.Errorf("entity id %s listed twice", e.ID)
				}
				ids[e.ID] = true
				if e.Kind != "character" {
					continue
				}
				n++
				if !usernames[e.Owner] || e.Class != "" || e.Status != "observed" {
					t.Errorf("character %+v", e)
				}
				if len(c.records[e.ID]) == 0 {
					t.Errorf("character %s has no Entity channel record", e.ID)
				}
			}
			if c.link.Layout == wire.ControllerY11S4 {
				y11s4++
				linked := make(map[int]bool, len(c.r.Header.Players))
				for _, i := range c.link.Characters {
					linked[i] = true
				}
				if len(linked) != len(c.r.Header.Players) {
					t.Errorf("%s: Controller linked %d of %d header players", name, len(linked), len(c.r.Header.Players))
				} else {
					y11s4Full++
				}
			}
			if c.tlErr != nil {
				if c.link.Layout != wire.ControllerY11S4 {
					t.Fatalf("%s: timeline: %v", name, c.tlErr)
				}
				continue
			}
			timelines++
			if owners := characterOwners(c.tl); n != 10 || len(owners) != 10 {
				t.Errorf("%d character entities with %d owners, want 10 and 10", n, len(owners))
			}
			if len(c.r.Warnings) != 0 {
				t.Errorf("warnings %+v", c.r.Warnings)
			}
		})
	}
}

// TestCharacters_Local measures the character link on match folders too large to commit. Set
// R6_DISSECT_REPLAY_DIRS to a list of match folders separated by ':'. It requires every non-empty
// Controller entry to parse. Every player in a Y11S4 round must be linked even when the round
// has no timeline. Among rounds with a timeline, every player owns a character in at least 41 of 42.
// It logs the rounds by number of distinct character handles and the share of kills after which
// none of the victim's characters gets an Entity channel record more than 2,000 ticks later.
func TestCharacters_Local(t *testing.T) {
	dirs := os.Getenv("R6_DISSECT_REPLAY_DIRS")
	if dirs == "" {
		t.Skip("R6_DISSECT_REPLAY_DIRS not set")
	}
	quietLogs(t)
	var rounds, timelines, full, entries, parsed, kills, silent, y11s4, y11s4Full int
	handles := map[int]int{}
	for _, dir := range strings.Split(dirs, ":") {
		files, err := filepath.Glob(filepath.Join(dir, "*.rec"))
		if err != nil || len(files) == 0 {
			t.Fatalf("no .rec files in %s", dir)
		}
		sort.Strings(files)
		for _, file := range files {
			c := readCharacterRound(t, file)
			rounds++
			name := fmt.Sprintf("round %d", rounds)
			entries += c.link.Entries
			parsed += c.link.Parsed
			if c.link.Parsed != c.link.Entries || !c.link.Detected {
				t.Errorf("%s: %d of %d Controller entries parse, layout detected %v", name, c.link.Parsed, c.link.Entries, c.link.Detected)
			}
			if c.link.Layout == wire.ControllerY11S4 {
				y11s4++
				linked := make(map[int]bool, len(c.r.Header.Players))
				for _, i := range c.link.Characters {
					linked[i] = true
				}
				if len(linked) != len(c.r.Header.Players) {
					t.Errorf("%s: Controller linked %d of %d header players", name, len(linked), len(c.r.Header.Players))
				} else {
					y11s4Full++
				}
			}
			if c.tlErr != nil {
				if c.link.Layout != wire.ControllerY11S4 {
					t.Fatalf("%s: timeline: %v", name, c.tlErr)
				}
				continue
			}
			timelines++
			if owners := characterOwners(c.tl); len(owners) == len(c.r.Header.Players) {
				full++
			} else {
				t.Logf("%s: %d of %d header players own a character", name, len(owners), len(c.r.Header.Players))
			}
			handles[len(c.records)]++
			byOwner := map[string][]string{}
			for _, e := range c.tl.Entities {
				if e.Kind == "character" {
					byOwner[e.Owner] = append(byOwner[e.Owner], e.ID)
				}
			}
			for _, e := range c.tl.Events {
				if e.Type != dissect.Kill || len(byOwner[e.Target]) == 0 {
					continue
				}
				kills++
				later := false
				for _, id := range byOwner[e.Target] {
					for _, tick := range c.records[id] {
						if tick > e.Tick+2000 {
							later = true
						}
					}
				}
				if !later {
					silent++
				}
			}
		}
	}
	t.Logf("rounds %d; Controller entries %d, parsed %d; rounds where each header player owns a character %d", rounds, entries, parsed, full)
	t.Logf("timelines %d; rounds by distinct character handles: %v", timelines, handles)
	t.Logf("Y11S4 rounds with all players linked by Controller: %d of %d", y11s4Full, y11s4)
	if kills > 0 {
		t.Logf("kills of a player with a character %d; no record of the victim's characters more than 2000 ticks later %d (%.1f%%)",
			kills, silent, 100*float64(silent)/float64(kills))
	}
	if full*42 < timelines*41 {
		t.Errorf("each header player owns a character in %d of %d rounds, want at least 41 in 42", full, timelines)
	}
}
