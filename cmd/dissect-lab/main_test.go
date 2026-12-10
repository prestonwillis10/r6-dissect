package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/redraskal/r6-dissect/dissect"
	"github.com/redraskal/r6-dissect/dissect/wire"
)

func fixture(t *testing.T, season, name string) string {
	t.Helper()
	p, err := filepath.Abs(filepath.Join("..", "..", "dissect", "test", "data", "replays", "valid", season, name))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(p); err != nil {
		t.Fatalf("missing fixture: %v", err)
	}
	return p
}

func nonEmptyLines(s string) []string {
	var out []string
	for _, ln := range strings.Split(s, "\n") {
		if strings.TrimSpace(ln) != "" {
			out = append(out, ln)
		}
	}
	return out
}

func TestRun_Segments(t *testing.T) {
	var out, errb bytes.Buffer
	if code := run([]string{"segments", fixture(t, "Y11S3", "custom_clubhouse_short.rec")}, &out, &errb); code != 0 {
		t.Fatal(code, errb.String())
	}
	lines := nonEmptyLines(out.String())
	var last map[string]any
	if err := json.Unmarshal([]byte(lines[len(lines)-1]), &last); err != nil {
		t.Fatal(err)
	}
	if last["summary"] != true || last["unplacedFraction"].(float64) > 0.005 {
		t.Fatal(last)
	}
	var first map[string]any
	if err := json.Unmarshal([]byte(lines[0]), &first); err != nil {
		t.Fatal(err)
	}
	for _, k := range []string{"channel", "hasHeader", "id", "name", "kind", "start", "end", "envelopes", "tickFirst", "tickLast"} {
		if _, ok := first[k]; !ok {
			t.Errorf("channel line lacks %q: %v", k, first)
		}
	}

	// Every channel of a Y11S3 round is named.
	out.Reset()
	if code := run([]string{"segments", fixture(t, "Y11S3", "custom_fortress_plant.rec")}, &out, &errb); code != 0 {
		t.Fatal(code, errb.String())
	}
	channels := 0
	for _, ln := range nonEmptyLines(out.String()) {
		var c map[string]any
		if err := json.Unmarshal([]byte(ln), &c); err != nil {
			t.Fatal(err)
		}
		if _, ok := c["channel"]; !ok {
			continue
		}
		channels++
		if name, _ := c["name"].(string); name == "" {
			t.Errorf("channel without a name: %s", ln)
		}
	}
	if channels != 10 {
		t.Errorf("fortress: %d channel lines, want 10", channels)
	}
}

func TestRun_TLVLimit(t *testing.T) {
	var out, errb bytes.Buffer
	if code := run([]string{"tlv", "--limit", "3", fixture(t, "Y11S3", "custom_clubhouse_short.rec")}, &out, &errb); code != 0 {
		t.Fatal(code, errb.String())
	}
	lines := nonEmptyLines(out.String())
	if len(lines) != 3 {
		t.Fatalf("lines = %d", len(lines))
	}
	var tok map[string]any
	if err := json.Unmarshal([]byte(lines[0]), &tok); err != nil {
		t.Fatal(err)
	}
	for _, k := range []string{"tick", "offset", "op", "object", "field"} {
		if _, ok := tok[k]; !ok {
			t.Errorf("token lacks %q: %v", k, tok)
		}
	}
}

func TestRun_Movement(t *testing.T) {
	path := fixture(t, "Y11S3", "custom_clubhouse_short.rec")
	var out, errb bytes.Buffer
	if code := run([]string{"movement", "--limit", "2", "--no-payload", path}, &out, &errb); code != 0 {
		t.Fatal(code, errb.String())
	}
	lines := nonEmptyLines(out.String())
	if len(lines) != 2 {
		t.Fatalf("lines = %d", len(lines))
	}
	for _, ln := range lines {
		var rec map[string]any
		if err := json.Unmarshal([]byte(ln), &rec); err != nil {
			t.Fatal(err)
		}
		if _, ok := rec["entity"]; !ok {
			t.Errorf("record lacks entity: %v", rec)
		}
		if _, ok := rec["payload"]; ok {
			t.Errorf("--no-payload kept payload: %v", rec)
		}
	}
	// Without the flag the payload is present.
	out.Reset()
	errb.Reset()
	if code := run([]string{"movement", "--limit", "1", path}, &out, &errb); code != 0 {
		t.Fatal(code, errb.String())
	}
	var rec map[string]any
	if err := json.Unmarshal([]byte(nonEmptyLines(out.String())[0]), &rec); err != nil {
		t.Fatal(err)
	}
	if _, ok := rec["payload"]; !ok {
		t.Errorf("payload missing by default: %v", rec)
	}
}

func TestRun_Coverage(t *testing.T) {
	var out, errb bytes.Buffer
	if code := run([]string{"coverage", fixture(t, "Y11S3", "custom_clubhouse_short.rec")}, &out, &errb); code != 0 {
		t.Fatal(code, errb.String())
	}
	lines := nonEmptyLines(out.String())
	if len(lines) != 1 {
		t.Fatalf("lines = %d", len(lines))
	}
	var obj map[string]any
	if err := json.Unmarshal([]byte(lines[0]), &obj); err != nil {
		t.Fatal(err)
	}
	if obj["tlv"].(map[string]any)["errors"] != 0.0 {
		t.Fatal(obj["tlv"])
	}
	if obj["movement"].(map[string]any)["records"].(float64) <= 0 {
		t.Fatal(obj["movement"])
	}
}

func TestRun_Errors(t *testing.T) { // Review Focus 5
	for _, tc := range []struct {
		args []string
		code int
		msg  string
	}{
		{[]string{}, 2, "usage"},
		{[]string{"bogus", "x.rec"}, 2, "unknown command"},
		{[]string{"segments"}, 2, "missing"},
		{[]string{"segments", "/nonexistent.rec"}, 1, "nonexistent"},
		{[]string{"segments", t.TempDir()}, 2, "one round file"},
		{[]string{"tlv", "--limit", "x", fixture(t, "Y11S3", "custom_clubhouse_short.rec")}, 2, "-limit"},
		{[]string{"movement", "--bogus", fixture(t, "Y11S3", "custom_clubhouse_short.rec")}, 2, "bogus"},
		{[]string{"tlv", "--limit", "-1", fixture(t, "Y11S3", "custom_clubhouse_short.rec")}, 2, "limit"},
		{[]string{"movement", "--limit", "-1", fixture(t, "Y11S3", "custom_clubhouse_short.rec")}, 2, "limit"},
		{[]string{"join", "/nonexistent.rec"}, 1, "nonexistent"},
		{[]string{"graph", "/nonexistent.rec"}, 1, "nonexistent"},
		{[]string{"join"}, 2, "missing"},
		{[]string{"graph", t.TempDir()}, 2, "one round file"},
		{[]string{"reinforce", "/nonexistent.rec"}, 1, "nonexistent"},
		{[]string{"reinforce"}, 2, "missing"},
		{[]string{"reinforce", "-h"}, 2, "[--markdown]"},
		{[]string{"tlv", "-h"}, 2, "[--limit N]"},
		{[]string{"movement", "--help", fixture(t, "Y11S3", "custom_clubhouse_short.rec")}, 2, "[--no-payload]"},
	} {
		var out, errb bytes.Buffer
		code := run(tc.args, &out, &errb)
		if code != tc.code || out.Len() != 0 || len(nonEmptyLines(errb.String())) != 1 || !strings.Contains(errb.String(), tc.msg) {
			t.Errorf("%v: code=%d out=%q err=%q", tc.args, code, clip(out.String()), errb.String())
		}
	}
}

func TestRun_Join(t *testing.T) {
	path := fixture(t, "Y11S3", "custom_fortress_plant.rec")
	f, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	r, err := dissect.NewReader(f)
	if err != nil {
		t.Fatal(err)
	}
	if err := r.Read(); !dissect.Ok(err) {
		t.Fatal(err)
	}
	var out, errb bytes.Buffer
	if code := run([]string{"join", path}, &out, &errb); code != 0 {
		t.Fatal(code, errb.String())
	}
	lines := nonEmptyLines(out.String())
	if len(lines) != len(r.MatchFeedback) {
		t.Fatalf("lines = %d, matchFeedback = %d", len(lines), len(r.MatchFeedback))
	}
	found := false
	for i, ln := range lines {
		var ev map[string]any
		if err := json.Unmarshal([]byte(ln), &ev); err != nil {
			t.Fatal(err)
		}
		for _, k := range []string{"seq", "type", "tick", "elapsedMs", "roundClockMs", "phase", "status"} {
			if _, ok := ev[k]; !ok {
				t.Errorf("line %d lacks %q: %s", i, k, ln)
			}
		}
		if ev["type"] == "Kill" && ev["actor"] == "FallacyAsTR.NKG" && !found {
			found = true
			if ev["tick"] != 25743.0 || ev["roundClockMs"] != 106538.0 {
				t.Errorf("first fortress kill: %s", ln)
			}
		}
	}
	if !found {
		t.Error("no Kill by FallacyAsTR.NKG")
	}
}

func TestRun_JoinLegacy(t *testing.T) {
	var out, errb bytes.Buffer
	code := run([]string{"join", fixture(t, "Y8S1", "quick_1.rec")}, &out, &errb)
	if code != 1 || out.Len() != 0 || len(nonEmptyLines(errb.String())) != 1 || !strings.Contains(errb.String(), "no TLV channels") {
		t.Errorf("code=%d out=%q err=%q", code, clip(out.String()), errb.String())
	}
}

func TestRun_Graph(t *testing.T) {
	var out, errb bytes.Buffer
	if code := run([]string{"graph", fixture(t, "Y11S3", "custom_fortress_plant.rec")}, &out, &errb); code != 0 {
		t.Fatal(code, errb.String())
	}
	n := 0
	var last float64
	for i, ln := range nonEmptyLines(out.String()) {
		var e map[string]any
		if err := json.Unmarshal([]byte(ln), &e); err != nil {
			t.Fatal(err)
		}
		for _, k := range []string{"tick", "owner", "field", "target", "class", "index", "hasIndex"} {
			if _, ok := e[k]; !ok {
				t.Fatalf("line %d lacks %q: %s", i, k, ln)
			}
		}
		if tick := e["tick"].(float64); tick < last {
			t.Fatalf("line %d tick %v before %v", i, tick, last)
		} else {
			last = tick
		}
		if e["field"] == "27c08dca" && e["ownerPlayer"] != nil && e["ownerPlayer"] != "" {
			n++
		}
	}
	if n < 10 {
		t.Errorf("27c08dca edges with ownerPlayer = %d", n)
	}
	// The line count equals an independent decode's edge count (ref tokens with a target).
	if got, want := len(nonEmptyLines(out.String())), refEdges(t, fixture(t, "Y11S3", "custom_fortress_plant.rec")); got != want {
		t.Errorf("graph lines = %d, independent edge count = %d", got, want)
	}
}

// refEdges counts the tokens wire.Graph.Add records: ref ops with a non-null target.
func refEdges(t *testing.T, path string) int {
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
	b := r.Data()
	l, err := wire.Walk(b)
	if err != nil {
		t.Fatal(err)
	}
	n := 0
	if _, err := wire.DecodeTLV(b, l, func(_ uint32, tk wire.Token) error {
		if tk.Op.IsRef() && !tk.Target.IsNull() {
			n++
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	return n
}

func TestRun_GraphLegacy(t *testing.T) {
	var out, errb bytes.Buffer
	code := run([]string{"graph", fixture(t, "Y8S1", "quick_1.rec")}, &out, &errb)
	if code != 1 || out.Len() != 0 || len(nonEmptyLines(errb.String())) != 1 || !strings.Contains(errb.String(), "no TLV channels") {
		t.Errorf("code=%d out=%q err=%q", code, clip(out.String()), errb.String())
	}
}

func TestRun_Reinforce(t *testing.T) {
	path := fixture(t, "Y11S3", "custom_fortress_plant.rec")
	var out, errb bytes.Buffer
	if code := run([]string{"reinforce", path}, &out, &errb); code != 0 {
		t.Fatal(code, errb.String())
	}
	lines := nonEmptyLines(out.String())
	if len(lines) != 12 {
		t.Fatalf("lines = %d", len(lines))
	}
	f, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	r, err := dissect.NewReader(f)
	if err != nil {
		t.Fatal(err)
	}
	if err := r.Read(); !dissect.Ok(err) {
		t.Fatal(err)
	}
	defenders := map[string]bool{}
	for _, p := range r.Header.Players {
		if p.TeamIndex == 1 { // fortress: team 1 defends
			defenders[p.Username] = true
		}
	}
	withRule := 0
	for i, ln := range lines {
		var e struct {
			Tick       uint32   `json:"tick"`
			Kind       string   `json:"kind"`
			Count      int      `json:"count"`
			Remaining  int      `json:"remaining"`
			Clock      string   `json:"clock"`
			Phase      string   `json:"phase"`
			Objects    []string `json:"objects"`
			Candidates []struct {
				Player   string `json:"player"`
				Dt       int    `json:"dt"`
				Defender bool   `json:"defender"`
			} `json:"candidates"`
			Rule string `json:"rule"`
		}
		if err := json.Unmarshal([]byte(ln), &e); err != nil {
			t.Fatal(err)
		}
		if (i == 6 || i == 9) != (e.Kind == "cancel") || e.Count != 1 || len(e.Objects) != 1 || e.Clock == "" || e.Phase == "" {
			t.Errorf("line %d: %s", i, ln)
		}
		last := -1
		for _, c := range e.Candidates {
			if c.Dt < 0 || c.Dt > 70 || c.Dt < last || c.Player == "" || c.Defender != defenders[c.Player] {
				t.Errorf("line %d candidate %+v", i, c)
			}
			last = c.Dt
		}
		if e.Rule != "" {
			withRule++
			if e.Kind != "start" || !defenders[e.Rule] {
				t.Errorf("line %d rule %q", i, e.Rule)
			}
		}
	}
	if withRule < 8 {
		t.Errorf("rule names a placer on %d of 10 starts", withRule)
	}
	out.Reset()
	if code := run([]string{"reinforce", "--markdown", path}, &out, &errb); code != 0 {
		t.Fatal(code, errb.String())
	}
	md := nonEmptyLines(out.String())
	if len(md) != 2+12 || !strings.HasPrefix(md[0], "| # |") || !strings.Contains(md[2+6], "cancel") {
		t.Fatalf("markdown:\n%s", out.String())
	}
}

func TestRoundClock(t *testing.T) {
	for _, tc := range []struct {
		ms   uint32
		want string
	}{{0, "0:00"}, {1, "0:01"}, {1000, "0:01"}, {44000, "0:44"}, {44001, "0:45"}, {179917, "3:00"}, {60000, "1:00"}} {
		if got := roundClock(tc.ms); got != tc.want {
			t.Errorf("roundClock(%d) = %s, want %s", tc.ms, got, tc.want)
		}
	}
}

func TestPlacerCandidates(t *testing.T) {
	flags := map[string][]uint32{"atk": {95, 100}, "d1": {99, 170}, "d2": {171}, "d3": {130}, "d4": {130}}
	got := placerCandidates(flags, map[string]bool{"d1": true, "d2": true, "d3": true, "d4": true}, 100)
	want := []reinforceCandidate{{"atk", 0, false}, {"d3", 30, true}, {"d4", 30, true}, {"d1", 70, true}}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %+v, want %+v", got, want)
	}
	if r := earliestDefender(got); r != "" {
		t.Errorf("tie: %q", r)
	}
	if r := earliestDefender(want[:2]); r != "d3" {
		t.Errorf("earlier attacker must not win: %q", r)
	}
	if r := earliestDefender(want[:1]); r != "" {
		t.Errorf("no defender: %q", r)
	}
	if r := earliestDefender([]reinforceCandidate{{"d1", 5, true}, {"d2", 6, true}}); r != "d1" {
		t.Errorf("unique earliest: %q", r)
	}
}

func TestIsPlayerFlagClear(t *testing.T) {
	for _, tc := range []struct {
		tok  wire.Token
		want bool
	}{
		{wire.Token{Op: wire.OpValueNamed, Field: fieldPlayerFlag, Value: []byte{0}}, true},
		{wire.Token{Op: wire.OpValue, Field: fieldPlayerFlag, Value: []byte{0}}, true},
		{wire.Token{Op: wire.OpValueNamed, Field: fieldPlayerFlag, Value: []byte{1}}, false},
		{wire.Token{Op: wire.OpValueNamed, Field: fieldPlayerFlag, Value: []byte{0, 0, 0, 0}}, false},
		{wire.Token{Op: wire.OpValueNamed, Field: wire.FieldID{1, 2, 3, 4}, Value: []byte{0}}, false},
		{wire.Token{Op: wire.OpRefNamed, Field: fieldPlayerFlag}, false},
	} {
		if got := isPlayerFlagClear(tc.tok); got != tc.want {
			t.Errorf("%+v: %v", tc.tok, got)
		}
	}
}

func TestRun_Timebase(t *testing.T) {
	var out, errb bytes.Buffer
	if code := run([]string{"timebase", fixture(t, "Y11S3", "custom_lair_plant_stop.rec")}, &out, &errb); code != 0 {
		t.Fatal(code, errb.String())
	}
	lines := nonEmptyLines(out.String())
	if len(lines) != 1 {
		t.Fatalf("%d lines: %s", len(lines), clip(out.String()))
	}
	var got struct {
		Container      uint32  `json:"container"`
		Table          bool    `json:"table"`
		Frames         int     `json:"frames"`
		FirstFrame     uint32  `json:"firstFrame"`
		LastFrame      uint32  `json:"lastFrame"`
		SpanSeconds    float64 `json:"spanSeconds"`
		TicksPerSecond float64 `json:"ticksPerSecond"`
		LastTick       uint32  `json:"lastTick"`
		TicksOutside   int     `json:"ticksOutside"`
		WorldEntries   int     `json:"worldEntries"`
		WorldParsed    int     `json:"worldParsed"`
		World          []struct {
			Tick       uint32  `json:"tick"`
			DurationMs *uint32 `json:"durationMs"`
			Phase      *uint16 `json:"phase"`
		} `json:"world"`
	}
	if err := json.Unmarshal([]byte(lines[0]), &got); err != nil {
		t.Fatal(err)
	}
	if got.Container != 8 || !got.Table || got.Frames != 38034 || got.FirstFrame != 0 || got.LastFrame != 38033 ||
		got.SpanSeconds < 195.946 || got.SpanSeconds > 195.948 || got.TicksPerSecond != 194.1 ||
		got.LastTick != 38032 || got.TicksOutside != 0 || got.WorldEntries != 4 || got.WorldParsed != 4 {
		t.Errorf("%+v", got)
	}
	if len(got.World) != 4 {
		t.Fatalf("world %+v", got.World)
	}
	end := got.World[3]
	if end.Tick != 37448 || end.DurationMs == nil || *end.DurationMs != 3000 || end.Phase == nil || *end.Phase != 0x10 {
		t.Errorf("end entry %+v", end)
	}
	if first := got.World[0]; first.Tick != 12 || first.DurationMs == nil || *first.DurationMs != 45000 || first.Phase != nil {
		t.Errorf("first entry %+v", first)
	}

	// A file whose table lives inside the compressed data (container 7 or earlier) reports no table.
	out.Reset()
	if code := run([]string{"timebase", fixture(t, "Y8S1", "quick_1.rec")}, &out, &errb); code != 0 {
		t.Fatal(code, errb.String())
	}
	var legacy map[string]any
	if err := json.Unmarshal(out.Bytes(), &legacy); err != nil {
		t.Fatal(err)
	}
	if legacy["table"] != false || legacy["container"] != float64(7) || legacy["walkError"] == nil {
		t.Errorf("Y8S1: %v", legacy)
	}
	for _, k := range []string{"frames", "spanSeconds", "ticksPerSecond"} {
		if _, ok := legacy[k]; ok {
			t.Errorf("Y8S1 has %q without a table: %v", k, legacy)
		}
	}
}

// clip keeps a failure message readable when a command wrongly writes a whole stream to stdout.
func clip(s string) string {
	if len(s) > 200 {
		return s[:200] + "…"
	}
	return s
}

func TestRegistry(t *testing.T) {
	want := []string{"coverage", "graph", "join", "movement", "refrule", "reinforce", "segments", "timebase", "tlv"}
	if got := commandNames(); !reflect.DeepEqual(got, want) {
		t.Fatalf("registered %v, want %v", got, want)
	}
	func() {
		defer func() {
			if recover() == nil {
				t.Error("registering tlv twice did not panic")
			}
		}()
		register("tlv", (*lab).tlv)
	}()
	var out, errb bytes.Buffer
	if code := run([]string{"nope"}, &out, &errb); code != 2 || out.Len() != 0 {
		t.Fatalf("code %d out %q", code, out.String())
	}
	for _, name := range want {
		if !strings.Contains(errb.String(), name) {
			t.Errorf("stderr does not name %q: %s", name, errb.String())
		}
	}
	errb.Reset()
	if code := run(nil, &out, &errb); code != 2 || !strings.Contains(errb.String(), strings.Join(want, ", ")) {
		t.Errorf("usage: code %d err %q", code, errb.String())
	}
}

func TestRun_RefRule(t *testing.T) {
	var out, errb bytes.Buffer
	if code := run([]string{"refrule", fixture(t, "Y11S3", "custom_lair_plant_stop.rec")}, &out, &errb); code != 0 {
		t.Fatal(code, errb.String())
	}
	lines := nonEmptyLines(out.String())
	if len(lines) != 1 {
		t.Fatalf("lines = %d", len(lines))
	}
	var obj map[string]any
	if err := json.Unmarshal([]byte(lines[0]), &obj); err != nil {
		t.Fatal(err)
	}
	for _, k := range []string{"tokensAfterRef", "fieldsMultiClassTarget", "fieldsMultiClassOwner"} {
		v, ok := obj[k].(float64)
		if !ok || v < 0 || v != float64(int64(v)) {
			t.Errorf("%s = %v, want a non-negative integer", k, obj[k])
		}
	}
	if obj["tokensAfterRef"].(float64) == 0 {
		t.Error("no value token follows a reference")
	}
	for _, args := range [][]string{{"refrule"}, {"refrule", "/nonexistent.rec"}} {
		out.Reset()
		errb.Reset()
		if code := run(args, &out, &errb); code == 0 || out.Len() != 0 {
			t.Errorf("%v: code %d out %q", args, code, out.String())
		}
	}
}
