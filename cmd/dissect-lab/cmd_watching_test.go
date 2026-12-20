package main

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"math"
	"os"
	"regexp"
	"strings"
	"testing"

	"github.com/redraskal/r6-dissect/dissect"
	"github.com/redraskal/r6-dissect/dissect/wire"
)

var watchPlayerRE = regexp.MustCompile(`^P([1-9]|10)$`)

func runWatching(t *testing.T, args ...string) []string {
	t.Helper()
	var out, errb bytes.Buffer
	if code := run(append([]string{"watching"}, args...), &out, &errb); code != 0 {
		t.Fatal(code, errb.String())
	}
	return nonEmptyLines(out.String())
}

// strictUnmarshal decodes ln into v and fails on a key v does not have.
func strictUnmarshal(t *testing.T, ln string, v any) {
	t.Helper()
	dec := json.NewDecoder(strings.NewReader(ln))
	dec.DisallowUnknownFields()
	if err := dec.Decode(v); err != nil {
		t.Fatalf("%v: %s", err, ln)
	}
}

func TestRun_Watching(t *testing.T) {
	path := fixture(t, "Y11S3", "custom_lair_plant_stop.rec")
	names := headerUsernames(t, path)
	noNames := func(ln string) {
		t.Helper()
		for _, n := range names {
			if strings.Contains(ln, n) {
				t.Fatalf("line names a player by username: %s", ln)
			}
		}
	}

	// The sidecar, read directly, for the session count.
	f, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	r, err := dissect.NewReader(f)
	if err != nil {
		t.Fatal(err)
	}
	r.EnableTimeline()
	if err := r.Read(); !dissect.Ok(err) {
		t.Fatal(err)
	}
	f.Close()
	tl, err := r.Timeline()
	if err != nil || tl.Watching == nil {
		t.Fatalf("timeline %v, watching %v", err, tl)
	}

	sessions := runWatching(t, path)
	if len(sessions) != len(tl.Watching.Sessions) || len(sessions) == 0 {
		t.Fatalf("%d session lines, sidecar has %d", len(sessions), len(tl.Watching.Sessions))
	}
	for _, ln := range sessions {
		noNames(ln)
		var s struct {
			Player     *string  `json:"player"`
			Entity     *string  `json:"entity"`
			StartTick  *uint32  `json:"startTick"`
			EndTick    *uint32  `json:"endTick"`
			Seconds    *float64 `json:"seconds"`
			Phase      *string  `json:"phase"`
			AfterDeath *bool    `json:"afterDeath"`
		}
		strictUnmarshal(t, ln, &s)
		if s.Player == nil || s.Entity == nil || s.StartTick == nil || s.EndTick == nil || s.Seconds == nil ||
			s.Phase == nil || s.AfterDeath == nil {
			t.Fatalf("line lacks a key: %s", ln)
		}
		if !watchPlayerRE.MatchString(*s.Player) || len(*s.Entity) != 16 || *s.StartTick >= *s.EndTick ||
			*s.Seconds <= 0 || *s.Phase == "" {
			t.Errorf("bad session: %s", ln)
		}
	}

	var sum struct {
		Summary   bool   `json:"summary"`
		Entries   int    `json:"entries"`
		Parsed    int    `json:"parsed"`
		Layout    string `json:"layout"`
		Prelude   bool   `json:"prelude"`
		Elements  int    `json:"elements"`
		Observed  int    `json:"observed"`
		Null      int    `json:"null"`
		Angles    int    `json:"angles"`
		Spectated int    `json:"spectated"`
		SpecOther int    `json:"specOther"`
		Watching  bool   `json:"watching"`
		Sessions  int    `json:"sessions"`
		After     int    `json:"afterDeath"`
	}
	lines := runWatching(t, "--summary", path)
	if len(lines) != 1 {
		t.Fatalf("--summary printed %d lines", len(lines))
	}
	noNames(lines[0])
	strictUnmarshal(t, lines[0], &sum)
	if !sum.Summary || sum.Entries == 0 || sum.Parsed != sum.Entries || sum.Layout != "Y11S2" || !sum.Prelude ||
		!sum.Watching || sum.Sessions != len(sessions) || sum.Observed == 0 || sum.Angles == 0 || sum.Elements == 0 {
		t.Errorf("summary %s", lines[0])
	}
	t.Logf("summary %s", lines[0])

	angles := runWatching(t, "--angles", path)
	if len(angles) != sum.Angles {
		t.Errorf("%d angle lines, summary %d", len(angles), sum.Angles)
	}
	observedLines := 0
	for _, ln := range angles {
		noNames(ln)
		var a struct {
			Tick     *uint32  `json:"tick"`
			Player   *string  `json:"player"`
			Observed *string  `json:"observed"`
			Yaw      *float64 `json:"yaw"`
			Pitch    *float64 `json:"pitch"`
		}
		strictUnmarshal(t, ln, &a)
		if a.Tick == nil || a.Player == nil || a.Observed == nil || a.Yaw == nil || a.Pitch == nil {
			t.Fatalf("line lacks a key: %s", ln)
		}
		if !watchPlayerRE.MatchString(*a.Player) || math.Abs(*a.Yaw) > math.Pi || math.Abs(*a.Pitch) > math.Pi {
			t.Errorf("bad angle line: %s", ln)
		}
		if *a.Observed != "" {
			observedLines++
		}
	}
	if observedLines == 0 {
		t.Error("no angle line names an observed entity")
	}

	spec := runWatching(t, "--spectated", path)
	if len(spec) != sum.Spectated {
		t.Errorf("%d spectated lines, summary %d", len(spec), sum.Spectated)
	}
	other := 0
	for _, ln := range spec {
		noNames(ln)
		var s struct {
			Tick      *uint32 `json:"tick"`
			Player    *string `json:"player"`
			Spectated *string `json:"spectated"`
		}
		strictUnmarshal(t, ln, &s)
		if s.Tick == nil || s.Player == nil || s.Spectated == nil {
			t.Fatalf("line lacks a key: %s", ln)
		}
		if *s.Spectated == "other" {
			other++
		} else if !watchPlayerRE.MatchString(*s.Spectated) {
			t.Errorf("spectated is neither P1..P10 nor other: %s", ln)
		}
	}
	if other != sum.SpecOther {
		t.Errorf("%d other, summary %d", other, sum.SpecOther)
	}

	var out, errb bytes.Buffer
	if code := run([]string{"watching", "--angles", "--summary", path}, &out, &errb); code == 0 {
		t.Error("--angles with --summary was accepted")
	}
}

// ctlObserved is a Controller entry in the Y11S2 layout with one element: the account looking through
// the handle (flags 0x0100).
func ctlObserved(account uint64, observed wire.Handle) []byte {
	out := []byte{1}
	out = binary.LittleEndian.AppendUint64(out, account)
	out = binary.LittleEndian.AppendUint16(out, 0x0100)
	return append(out, observed[:]...)
}

// TestControllerEntries_PreludeTick checks the tick the Controller prelude entry is read at: the first
// frame of its registry row, which real Controller fixtures all have at 0.
func TestControllerEntries_PreludeTick(t *testing.T) {
	hud := []byte{0xff, 0xff, 0xff}
	obs := wire.Handle{0xa1, 0, 0, 0, 0, 0, 0, 0x10}
	prelude := ctlObserved(101, obs)
	b := append(append([]byte{}, hud...), prelude...)
	pre := wire.Prelude{Blocks: []wire.PreludeBlock{
		{Start: 0, End: len(hud)},
		{Start: len(hud), End: len(b)},
	}}
	link := wire.ControllerLink{Detected: true, Layout: wire.ControllerY11S2, PreludeBlock: 1}
	stream := []wire.Envelope{
		{Tick: 10, Payload: ctlObserved(101, wire.Handle{})},
		{Tick: 15}, // empty: skipped
		{Tick: 20, Payload: ctlObserved(102, obs)},
	}
	rows := func(controllerFirst uint32) []wire.RegistryRow {
		return []wire.RegistryRow{{Kind: "HUD"}, {Kind: "Controller", First: controllerFirst}}
	}

	cases := []struct {
		name     string
		registry []wire.RegistryRow
		link     wire.ControllerLink
		want     []uint32 // the tick of each entry
	}{
		{"opens mid-round", rows(412), link, []uint32{412, 10, 20}},
		{"opens at the start", rows(0), link, []uint32{0, 10, 20}},
		{"no registry", nil, link, []uint32{0, 10, 20}},
		{"row of another channel", []wire.RegistryRow{{Kind: "HUD"}, {Kind: "Entity", First: 412}}, link, []uint32{0, 10, 20}},
		{"registry shorter than the block index", rows(412)[:1], link, []uint32{0, 10, 20}},
		{"no prelude entry", rows(412), wire.ControllerLink{Detected: true, Layout: wire.ControllerY11S2, PreludeBlock: -1}, []uint32{10, 20}},
		{"layout not detected", rows(412), wire.ControllerLink{PreludeBlock: 1}, nil},
	}
	for _, tc := range cases {
		p := pre
		p.Registry = tc.registry
		got := controllerEntries(b, p, tc.link, stream)
		if len(got) != len(tc.want) {
			t.Errorf("%s: %d entries, want %d", tc.name, len(got), len(tc.want))
			continue
		}
		for i, en := range got {
			if en.tick != tc.want[i] {
				t.Errorf("%s: entry %d at tick %d, want %d", tc.name, i, en.tick, tc.want[i])
			}
			if len(en.els) != 1 {
				t.Errorf("%s: entry %d has %d elements, want 1", tc.name, i, len(en.els))
			}
		}
	}
}
