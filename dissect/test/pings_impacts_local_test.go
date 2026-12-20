package test

import (
	"bytes"
	"math"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"

	"github.com/redraskal/r6-dissect/dissect"
	wire "github.com/redraskal/r6-dissect/dissect/wire"
)

// pingsImpactsCounts are the Marker and Decal measures of TestPingsImpacts_Local. Stream entries
// only: the prelude blocks are counted apart (baselines).
type pingsImpactsCounts struct {
	files                                          int
	markerEntries, markerParsed, records, unique   int
	flag0, pingers, spotRecords, spots             int
	decalEntries, decalParsed, decals, onCharacter int
	bloodOnCharacter                               int
	markerBaselines, decalBaselines                int
	pingsKeys, impactsKeys                         int
}

// markerRecordKey identifies a Marker record by (ref, target type, position bits, kind, flag, cleared).
type markerRecordKey struct {
	ref        wire.Handle
	target     [8]byte
	x, y, z    uint32
	kind, flag uint32
	cleared    byte
}

// countPingsImpacts adds one round's measures to c.
func countPingsImpacts(t *testing.T, path string, c *pingsImpactsCounts) {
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
	c.files++
	if tl.Pings != nil {
		c.pingsKeys++
	}
	if tl.Impacts != nil {
		c.impactsKeys++
	}

	lay, err := wire.Walk(b)
	if err != nil {
		t.Fatalf("%s: Walk: %v", name, err)
	}
	pre, _ := wire.ParsePrelude(b)
	rows, _ := wire.ParseRegistry(raw)
	pre = pre.WithRegistry(rows)
	accounts := map[uint64]bool{}
	ids := make([]uint64, len(r.Header.Players))
	for i, p := range r.Header.Players {
		ids[i] = p.ID
		if p.ID != 0 {
			accounts[p.ID] = true
		}
	}
	characters := wire.LinkControllers(b, lay, pre, ids).Characters

	if base, _, ok := pre.ChannelPayload(b, lay, "Marker"); ok {
		if _, ok := wire.ParseMarkerEntry(base); ok {
			c.markerBaselines++
		}
	}
	if base, _, ok := pre.ChannelPayload(b, lay, "Decal"); ok {
		if _, ok := wire.ParseDecalEntry(base); ok {
			c.decalBaselines++
		}
	}

	seen := map[markerRecordKey]bool{}
	for _, ch := range lay.Channels {
		if !ch.HasHeader {
			continue
		}
		switch wire.ChannelName(ch.ID) {
		case "Marker":
			for _, env := range ch.Envelopes {
				if len(env.Payload) == 0 {
					continue
				}
				c.markerEntries++
				e, ok := wire.ParseMarkerEntry(env.Payload)
				if !ok {
					continue
				}
				c.markerParsed++
				for _, rec := range e.Records {
					c.records++
					k := markerRecordKey{rec.Ref, rec.TargetType, math.Float32bits(rec.X), math.Float32bits(rec.Y), math.Float32bits(rec.Z), rec.Kind, rec.Flag, rec.Cleared}
					if !seen[k] {
						seen[k] = true
						c.unique++
					}
					if rec.Flag == 0 {
						c.flag0++
						if accounts[rec.Account()] {
							c.pingers++
						}
						continue
					}
					c.spotRecords++
					if _, ok := characters[rec.Ref]; ok {
						c.spots++
					}
				}
			}
		case "Decal":
			for _, env := range ch.Envelopes {
				if len(env.Payload) == 0 {
					continue
				}
				c.decalEntries++
				e, ok := wire.ParseDecalEntry(env.Payload)
				if !ok {
					continue
				}
				c.decalParsed++
				for _, d := range e.Decals {
					c.decals++
					if _, ok := characters[d.Target]; !ok {
						continue
					}
					c.onCharacter++
					if f := d.Family(); f == 3 || f == 6 {
						c.bloodOnCharacter++
					}
				}
			}
		}
	}
}

// TestPingsImpacts_Local measures the Marker and Decal channels on uncommitted rounds. Set
// R6_DISSECT_REPLAY_DIRS to a list of match folders separated by ':'. It reads every round there and
// the five committed Y11 fixtures (byte copies of five of those rounds, so they count twice), and
// requires the floors measured on our 47 files.
func TestPingsImpacts_Local(t *testing.T) {
	dirs := os.Getenv("R6_DISSECT_REPLAY_DIRS")
	if dirs == "" {
		t.Skip("R6_DISSECT_REPLAY_DIRS not set")
	}
	var paths []string
	for _, dir := range strings.Split(dirs, ":") {
		files, err := filepath.Glob(filepath.Join(dir, "*.rec"))
		if err != nil || len(files) == 0 {
			t.Fatalf("no .rec files in %s", dir)
		}
		sort.Strings(files)
		paths = append(paths, files...)
	}
	paths = append(paths, timelineFixtures(t, "Y11S2", "Y11S3")...)

	var c pingsImpactsCounts
	for _, path := range paths {
		countPingsImpacts(t, path, &c)
	}
	t.Logf("files %d; keys: pings %d, impacts %d; baselines parsed: Marker %d, Decal %d", c.files, c.pingsKeys, c.impactsKeys, c.markerBaselines, c.decalBaselines)
	t.Logf("Marker: %d of %d entries parse, %d records, %d unique; flag 0: %d records, %d with a header account; flag != 0: %d records, %d on a character",
		c.markerParsed, c.markerEntries, c.records, c.unique, c.flag0, c.pingers, c.spotRecords, c.spots)
	t.Logf("Decal: %d of %d entries parse, %d decals, %d on a character, %d blood decals on a character",
		c.decalParsed, c.decalEntries, c.decals, c.onCharacter, c.bloodOnCharacter)

	for _, f := range []struct {
		name      string
		got, want int
	}{
		{"files", c.files, 47},
		{"Marker entries", c.markerEntries, 1432},
		{"Marker records", c.records, 1417},
		{"unique Marker records", c.unique, 1342},
		{"pings with a header pinger", c.pingers, 667},
		{"spots on a character", c.spots, 750},
		{"Decal entries", c.decalEntries, 18236},
		{"decals", c.decals, 32840},
		{"decals on a character", c.onCharacter, 1137},
	} {
		if f.got < f.want {
			t.Errorf("%s: %d, want at least %d", f.name, f.got, f.want)
		}
	}
	if c.markerParsed != c.markerEntries || c.decalParsed != c.decalEntries {
		t.Errorf("entries that do not parse: Marker %d, Decal %d", c.markerEntries-c.markerParsed, c.decalEntries-c.decalParsed)
	}
	if c.pingers != c.flag0 || c.spots != c.spotRecords {
		t.Errorf("flag-0 records without a header account %d; spot records not on a character %d", c.flag0-c.pingers, c.spotRecords-c.spots)
	}
	if c.bloodOnCharacter != 0 {
		t.Errorf("%d blood decals on a character, want 0", c.bloodOnCharacter)
	}
	if c.markerBaselines != c.files || c.decalBaselines != c.files || c.pingsKeys != c.files || c.impactsKeys != c.files {
		t.Errorf("of %d files: Marker baseline parses on %d, Decal baseline on %d; pings on %d, impacts on %d",
			c.files, c.markerBaselines, c.decalBaselines, c.pingsKeys, c.impactsKeys)
	}
}
