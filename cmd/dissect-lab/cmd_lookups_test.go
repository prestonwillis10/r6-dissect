package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/redraskal/r6-dissect/dissect/data"
)

// lookupFixtures is the five committed Y11 fixtures.
func lookupFixtures(t *testing.T) []string {
	t.Helper()
	return []string{
		fixture(t, "Y11S2", "custom_early_plant.rec"),
		fixture(t, "Y11S2", "custom_solid_snake.rec"),
		fixture(t, "Y11S3", "custom_clubhouse_short.rec"),
		fixture(t, "Y11S3", "custom_fortress_plant.rec"),
		fixture(t, "Y11S3", "custom_lair_plant_stop.rec"),
	}
}

// runLookups runs dissect-lab lookups and returns its lines, failing on a username of the rounds.
func runLookups(t *testing.T, rounds []string, args ...string) []string {
	t.Helper()
	var out, errb bytes.Buffer
	if code := run(append([]string{"lookups"}, args...), &out, &errb); code != 0 {
		t.Fatal(code, errb.String())
	}
	lines := nonEmptyLines(out.String())
	for _, path := range rounds {
		for _, n := range headerUsernames(t, path) {
			if strings.Contains(out.String(), n) {
				t.Fatal("output names a player by username")
			}
		}
	}
	return lines
}

func TestRun_LookupsFloors(t *testing.T) {
	rounds := lookupFixtures(t)
	lines := runLookups(t, rounds, append([]string{"floors"}, rounds...)...)
	levels := map[int64][]floorRow{}
	for _, ln := range lines {
		var row floorRow
		if err := json.Unmarshal([]byte(ln), &row); err != nil {
			t.Fatal(err)
		}
		levels[row.Map] = append(levels[row.Map], row)
	}
	if len(levels) != 4 {
		t.Errorf("%d maps, want the 4 of the fixtures", len(levels))
	}
	for m, rows := range levels {
		for i, row := range rows {
			if row.Level != i || row.Label == "" || row.Samples == 0 || row.Share <= 0 || row.Share > 1 {
				t.Errorf("map %d level %d: %+v", m, i, row)
			}
			if (i == 0) != (row.ZLo == nil) || (i > 0 && !(rows[i-1].WalkZ < *row.ZLo && *row.ZLo < row.WalkZ)) {
				t.Errorf("map %d level %d: zLo %v between %v and %v", m, i, row.ZLo, rows[max(i-1, 0)].WalkZ, row.WalkZ)
			}
			if i > 0 && row.WalkZ-rows[i-1].WalkZ < floorMerge {
				t.Errorf("map %d: levels %v and %v are closer than %v m", m, rows[i-1].WalkZ, row.WalkZ, floorMerge)
			}
		}
		t.Logf("map %d (%s): %d levels", m, rows[0].MapName, len(rows))
	}

	tsv := runLookups(t, rounds, append([]string{"floors", "--tsv"}, rounds...)...)
	if len(tsv) != len(lines) {
		t.Fatalf("--tsv printed %d rows, want %d", len(tsv), len(lines))
	}
	for i, row := range tsv {
		if f := strings.Split(row, "\t"); len(f) != 3 {
			t.Errorf("tsv row %d %q: %d columns", i, row, len(f))
		}
	}
}

// dataRows returns the rows of a dissect/data table, without its comments.
func dataRows(b []byte) []string {
	var out []string
	for _, ln := range nonEmptyLines(string(b)) {
		if !strings.HasPrefix(ln, "#") {
			out = append(out, strings.TrimSuffix(ln, "\r"))
		}
	}
	return out
}

// TestRun_LookupsSites requires each site row the lab prints for the five fixtures to be a row of
// dissect/data/sites.tsv, and the JSON lines to match the TSV rows.
func TestRun_LookupsSites(t *testing.T) {
	rounds := lookupFixtures(t)
	tsv := runLookups(t, rounds, append([]string{"sites", "--tsv"}, rounds...)...)
	want := map[string]bool{}
	for _, row := range dataRows(data.Sites) {
		want[row] = true
	}
	if len(tsv) != 5 {
		t.Errorf("%d site rows for the 5 fixtures, want 5", len(tsv))
	}
	for _, row := range tsv {
		if !want[row] {
			t.Errorf("row %q is not in dissect/data/sites.tsv", row)
		}
	}
	lines := runLookups(t, rounds, append([]string{"sites"}, rounds...)...)
	if len(lines) != len(tsv) {
		t.Fatalf("%d JSON lines, %d rows", len(lines), len(tsv))
	}
	for i, ln := range lines {
		var row siteRow
		if err := json.Unmarshal([]byte(ln), &row); err != nil {
			t.Fatal(err)
		}
		if f := strings.Join([]string{strconv.FormatInt(row.Map, 10), row.Lo, row.Hi, row.Site}, "\t"); f != tsv[i] || row.Rounds != 1 || row.Lo >= row.Hi {
			t.Errorf("line %d %s does not match row %q", i, ln, tsv[i])
		}
	}
}

// TestRun_LookupsTables_Local derives the floor and site tables from the match folders of
// R6_DISSECT_REPLAY_DIRS (separated by ':') and requires them to equal dissect/data/floors.tsv and
// sites.tsv on our 42 real rounds; on more rounds it logs the differences only. It logs the derived
// rows (map ids, heights and labels; bomb entities and site strings).
func TestRun_LookupsTables_Local(t *testing.T) {
	dirs := os.Getenv("R6_DISSECT_REPLAY_DIRS")
	if dirs == "" {
		t.Skip("R6_DISSECT_REPLAY_DIRS not set")
	}
	folders := strings.Split(dirs, ":")
	var rounds []string
	for _, d := range folders {
		m, _ := filepath.Glob(filepath.Join(d, "*.rec"))
		rounds = append(rounds, m...)
	}
	for _, table := range []struct {
		name string
		data []byte
	}{{"floors", data.Floors}, {"sites", data.Sites}} {
		got := runLookups(t, rounds, append([]string{table.name, "--tsv"}, folders...)...)
		for _, row := range got {
			t.Logf("%s: %s", table.name, row)
		}
		want := dataRows(table.data)
		same := slices.Equal(got, want)
		t.Logf("%s: %d rows derived from %d rounds, %d in the table; equal %v", table.name, len(got), len(rounds), len(want), same)
		if len(rounds) == 42 && !same {
			t.Errorf("%s: the derived rows differ from dissect/data", table.name)
		}
	}
}

func TestRun_LookupsSummary(t *testing.T) {
	type summary struct {
		Map struct {
			Name string `json:"name"`
		} `json:"map"`
		Rooms, FloorLevels, SiteKeys *int
		Site                         *string
		LookupRooms, FloorChanges    *int
	}
	for _, c := range []struct {
		season, name, mapName, site string
		rooms                       int // 0: some
		lookupRooms                 bool
	}{
		{"Y11S2", "custom_early_plant.rec", "NighthavenLabsY10", "1F Kitchen, 1F Cafeteria", 0, false},
		{"Y11S3", "custom_lair_plant_stop.rec", "LairY10", "2F Master Office, 2F R6 Room", 73, true},
	} {
		path := fixture(t, c.season, c.name)
		lines := runLookups(t, []string{path}, "summary", path)
		if len(lines) != 1 {
			t.Fatalf("%s: %d lines, want 1", c.name, len(lines))
		}
		var s summary
		if err := json.Unmarshal([]byte(lines[0]), &s); err != nil {
			t.Fatal(err)
		}
		if s.Rooms == nil || s.FloorLevels == nil || s.SiteKeys == nil || s.Site == nil || s.LookupRooms == nil || s.FloorChanges == nil {
			t.Fatalf("%s: bad summary %s", c.name, lines[0])
		}
		if s.Map.Name != c.mapName || *s.Rooms == 0 || (c.rooms != 0 && *s.Rooms != c.rooms) || *s.FloorLevels != 3 || *s.SiteKeys != 3 ||
			*s.Site != c.site || (*s.LookupRooms > 0) != c.lookupRooms || *s.FloorChanges == 0 {
			t.Errorf("%s: summary %s", c.name, lines[0])
		}
	}
}

func TestRun_LookupsUsage(t *testing.T) {
	for _, args := range [][]string{
		{"lookups"}, {"lookups", "nope"}, {"lookups", "floors"}, {"lookups", "floors", "--nope", "x.rec"},
		{"lookups", "sites"}, {"lookups", "summary"},
	} {
		var out, errb bytes.Buffer
		if code := run(args, &out, &errb); code != 2 || out.Len() != 0 {
			t.Errorf("%q: exit %d, stdout %q; want 2 and nothing", args, code, out.String())
		}
	}
}
