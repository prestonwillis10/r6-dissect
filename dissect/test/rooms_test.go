package test

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"

	"github.com/redraskal/r6-dissect/dissect"
	"github.com/redraskal/r6-dissect/dissect/wire"
)

// roomRound is what the room checks read from one round with the timeline on.
type roomRound struct {
	code                 int
	hasRooms             bool // the sidecar JSON has a rooms key
	observedChanges      int  // changes reported by the HUD
	body, device         int  // non-empty changes
	badPrefix            []string
	starting, startingOK int // players with a startingRoom, and those whose first body change is it at tick 0
	attackers, extOK     int // attackers, and those whose first body change starts with "EXT " after tick 0
	attackersNamed       int // attackers with a non-empty body change
	r                    *dissect.Reader
	locations            []string // what is wrong with the location objects (see locationProblems)
}

var roomFloors = []string{"B ", "1F ", "2F ", "EXT "}

// readRoomRound reads path with the timeline and checks its room changes.
func readRoomRound(t *testing.T, path string) roomRound {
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
	tl, err := r.Timeline()
	if err != nil {
		t.Fatal(err)
	}
	raw, err := json.Marshal(tl)
	if err != nil {
		t.Fatal(err)
	}
	var keys map[string]json.RawMessage
	if err := json.Unmarshal(raw, &keys); err != nil {
		t.Fatal(err)
	}
	rr := roomRound{code: r.Header.CodeVersion, r: r, locations: locationProblems(b, r.Header.Players)}
	_, rr.hasRooms = keys["rooms"]
	if tl.Rooms == nil {
		return rr
	}
	first := map[string]dissect.TimelineRoomChange{}
	for _, c := range tl.Rooms.Changes {
		if c.Status == "lookup" {
			continue
		}
		if c.Status != "observed" {
			t.Errorf("%s: unexpected room status %q", filepath.Base(path), c.Status)
			continue
		}
		rr.observedChanges++
		if c.Room == "" {
			continue
		}
		if c.Via == "body" {
			rr.body++
			if _, seen := first[c.Player]; !seen {
				first[c.Player] = c
			}
		} else {
			rr.device++
		}
		ok := false
		for _, p := range roomFloors {
			ok = ok || strings.HasPrefix(c.Room, p)
		}
		if !ok {
			rr.badPrefix = append(rr.badPrefix, c.Room)
		}
	}
	for _, p := range r.Header.Players {
		c, named := first[p.Username]
		if p.StartingRoom != "" {
			rr.starting++
			if named && c.Tick == 0 && c.Room == p.StartingRoom {
				rr.startingOK++
			}
		}
		if p.TeamIndex >= 0 && p.TeamIndex < len(r.Header.Teams) && r.Header.Teams[p.TeamIndex].Role == dissect.Attack {
			rr.attackers++
			if named {
				rr.attackersNamed++
				if c.Tick > 0 && strings.HasPrefix(c.Room, "EXT ") {
					rr.extOK++
				}
			}
		}
	}
	return rr
}

// HUD ids of the room chains (unexported in dissect; see dissect/rooms.go).
var (
	roomFieldLocation = wire.FieldID{0x9d, 0xeb, 0xe8, 0xa7}
	roomFieldDevice   = wire.FieldID{0xfb, 0x2c, 0xe4, 0x69}
)

// locationProblems rebuilds the HUD graph of a round from dissect/wire and requires, for each header
// player, one PlayerViewModel object carrying the player's account id, which references exactly one
// body location object and, through exactly one device object, exactly one device location object.
func locationProblems(b []byte, players []dissect.Player) (problems []string) {
	lay, err := wire.Walk(b)
	if err != nil {
		return []string{"walk: " + err.Error()}
	}
	g := wire.NewGraph()
	account := map[wire.Handle]uint64{}
	add := func(tick uint32, tok wire.Token) error {
		g.Add(tick, tok)
		if tok.Op.IsValue() && tok.Field == wire.FieldOnlinePlayerID && len(tok.Value) == 8 {
			if _, seen := account[tok.Object]; !seen {
				account[tok.Object] = binary.LittleEndian.Uint64(tok.Value)
			}
		}
		return nil
	}
	pre, _ := wire.ParsePrelude(b)
	wire.DecodePreludeTLV(b, pre, func(tok wire.Token) error { return add(0, tok) })
	if _, err := wire.DecodeTLV(b, lay, add); err != nil {
		return []string{"tlv: " + err.Error()}
	}
	targets := func(owner wire.Handle, field wire.FieldID) []wire.Handle {
		seen := map[wire.Handle]bool{}
		var out []wire.Handle
		for _, e := range g.Children(owner) {
			if e.Field == field && !seen[e.Target] {
				seen[e.Target] = true
				out = append(out, e.Target)
			}
		}
		return out
	}
	for i, p := range players {
		var objs []wire.Handle
		for obj, id := range account {
			if c, _ := g.Class(obj); c == wire.ClassPlayerViewModel && id == p.ID && id != 0 {
				objs = append(objs, obj)
			}
		}
		if len(objs) != 1 {
			problems = append(problems, fmt.Sprintf("P%d: %d player objects", i+1, len(objs)))
			continue
		}
		body := targets(objs[0], roomFieldLocation)
		devs := targets(objs[0], roomFieldDevice)
		var device []wire.Handle
		for _, d := range devs {
			device = append(device, targets(d, roomFieldLocation)...)
		}
		if len(body) != 1 || len(devs) != 1 || len(device) != 1 {
			problems = append(problems, fmt.Sprintf("P%d: %d body locations, %d device objects, %d device locations",
				i+1, len(body), len(devs), len(device)))
		}
	}
	return problems
}

// goldenMatches reports whether r's round JSON, written as TestReader_Read writes it, equals the
// golden file of path.
func goldenMatches(t *testing.T, path string, r *dissect.Reader) bool {
	t.Helper()
	got, err := json.MarshalIndent(struct {
		Header        dissect.Header         `json:"header"`
		MatchFeedback []dissect.MatchUpdate  `json:"matchFeedback"`
		Bans          *[]dissect.OperatorBan `json:"bans,omitempty"`
	}{r.Header, r.MatchFeedback, r.Output().Bans}, "", "\t")
	if err != nil {
		t.Fatal(err)
	}
	want, err := os.ReadFile(path + ".json")
	if err != nil {
		t.Fatal(err)
	}
	return bytes.Equal(append(got, '\n'), want)
}

// TestTimeline_Rooms checks the room changes of the Y11S2 fixtures against the counts measured on
// them, and that the round JSON is unchanged with the timeline on.
func TestTimeline_Rooms(t *testing.T) {
	want := map[string][2]int{"custom_early_plant.rec": {100, 99}, "custom_solid_snake.rec": {123, 98}}
	paths := timelineFixtures(t, "Y11S2")
	if len(paths) != len(want) {
		t.Fatalf("%d Y11S2 fixtures, want %d", len(paths), len(want))
	}
	for _, path := range paths {
		name := filepath.Base(path)
		rr := readRoomRound(t, path)
		t.Logf("%s: %d body, %d device non-empty changes; first body = startingRoom %d of %d; attacker first body EXT %d of %d",
			name, rr.body, rr.device, rr.startingOK, rr.starting, rr.extOK, rr.attackers)
		if w := want[name]; !rr.hasRooms || rr.body != w[0] || rr.device != w[1] {
			t.Errorf("%s: rooms %v, %d body and %d device changes; want %d and %d", name, rr.hasRooms, rr.body, rr.device, w[0], w[1])
		}
		if len(rr.badPrefix) > 0 {
			t.Errorf("%s: rooms without a floor prefix: %q", name, rr.badPrefix)
		}
		if rr.starting != 5 || rr.startingOK != 5 {
			t.Errorf("%s: first body change at tick 0 = startingRoom for %d of %d; want 5 of 5", name, rr.startingOK, rr.starting)
		}
		if rr.attackers != 5 || rr.extOK != 5 {
			t.Errorf("%s: attacker first body change starts with EXT after tick 0 for %d of %d; want 5 of 5", name, rr.extOK, rr.attackers)
		}
		for _, s := range rr.locations {
			t.Errorf("%s: %s", name, s)
		}
		if !goldenMatches(t, path, rr.r) {
			t.Errorf("%s: the round JSON with the timeline on differs from its golden", name)
		}
	}
}

// TestTimeline_RoomsY11S3: Y11S3 writes only empty names, so any room changes come from lookups.
func TestTimeline_RoomsY11S3(t *testing.T) {
	paths := timelineFixtures(t, "Y11S3")
	if len(paths) != 3 {
		t.Fatalf("%d Y11S3 fixtures, want 3", len(paths))
	}
	for _, path := range paths {
		rr := readRoomRound(t, path)
		if rr.observedChanges != 0 {
			t.Errorf("%s: the sidecar has %d observed room changes", filepath.Base(path), rr.observedChanges)
		}
		for _, s := range rr.locations {
			t.Errorf("%s: %s", filepath.Base(path), s)
		}
	}
}

// TestRooms_Local requires, on the uncommitted rounds, the figures measured on our 42 real rounds:
// on the 19 Y11S2 rounds 3,379 non-empty body changes and 2,179 device changes, the first body change
// equal to startingRoom for 95 of 95 players that have one, and the attackers' first body change
// starting with EXT for 95 of 95; no observed changes on the 23 Y11S3 rounds; and one body and one device
// location object per player in every round. Rounds are numbered; file names are not printed.
func TestRooms_Local(t *testing.T) {
	dirs := os.Getenv("R6_DISSECT_REPLAY_DIRS")
	if dirs == "" {
		t.Skip("R6_DISSECT_REPLAY_DIRS not set")
	}
	var files []string
	for _, dir := range strings.Split(dirs, ":") {
		m, err := filepath.Glob(filepath.Join(dir, "*.rec"))
		if err != nil || len(m) == 0 {
			t.Fatal("no .rec files in a folder of R6_DISSECT_REPLAY_DIRS")
		}
		sort.Strings(m)
		files = append(files, m...)
	}
	var s2, later, laterObserved, body, device, starting, startingOK, attackers, extOK, locOK int
	for k, file := range files {
		rr := readRoomRound(t, file)
		if rr.code < dissect.Y11S2 {
			continue
		}
		if len(rr.locations) == 0 {
			locOK++
		}
		for _, s := range rr.locations {
			t.Errorf("round %d: %s", k+1, s)
		}
		if rr.code > dissect.Y11S2 {
			later++
			if rr.observedChanges != 0 {
				laterObserved++
				t.Errorf("round %d (build %d): %d observed room changes", k+1, rr.code, rr.observedChanges)
			}
			continue
		}
		s2++
		body, device = body+rr.body, device+rr.device
		starting, startingOK = starting+rr.starting, startingOK+rr.startingOK
		attackers, extOK = attackers+rr.attackers, extOK+rr.extOK
		if len(rr.badPrefix) > 0 {
			t.Errorf("round %d: rooms without a floor prefix: %q", k+1, rr.badPrefix)
		}
	}
	t.Logf("%d Y11S2 rounds: %d body and %d device non-empty changes; first body = startingRoom %d of %d; attacker first body EXT %d of %d",
		s2, body, device, startingOK, starting, extOK, attackers)
	t.Logf("%d later rounds, %d with observed room changes; %d of %d rounds with one body and one device location per player",
		later, laterObserved, locOK, s2+later)
	if s2 < 19 || later < 23 || body < 3379 || device < 2179 || starting < 95 || startingOK != starting ||
		attackers < 95 || extOK != attackers || laterObserved != 0 || locOK != s2+later {
		t.Errorf("want at least 19 Y11S2 and 23 later rounds, 3379 body and 2179 device changes, 95 of 95 startingRoom, 95 of 95 EXT, no observed changes after Y11S2, every round with one location of each kind per player")
	}
	if s2 == 19 && (body != 3379 || device != 2179) {
		t.Errorf("on the 19 Y11S2 rounds measured: %d body and %d device changes; want exactly 3379 and 2179", body, device)
	}
}
