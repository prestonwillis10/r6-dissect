package test

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"

	"github.com/redraskal/r6-dissect/dissect"
)

// Invariant kinds reported by checkMatchJSON and matched against knownMatchFailures.
const (
	kindUnknownID = "unknown-id"     // an Operator(N), Map(N) or GameMode(N) name in the output
	kindNotArray  = "not-array"      // a round's matchFeedback or stats is not a JSON array
	kindScoreDrop = "score-drop"     // a player's cumulative score went down between rounds
	kindNondet    = "nondeterminism" // two reads of the same match differ
	kindNoScores  = "no-scores"      // every round's scores are 0, so the score check had nothing to compare
	kindWarnings  = "warnings"       // a round carries warnings: a listener failed on that replay
)

// knownFailure is a corpus folder that fails an invariant today because of a bug another issue owns.
type knownFailure struct {
	kind  string
	count int // how many findings of this kind the folder produces today
	owner string
	// flaky marks a failure that depends on map iteration order, so one run may not show it.
	// It is allowed to be absent but is never allowed to be a different kind, and when it is
	// present its count must still match.
	flaky bool
}

// knownMatchFailures lists the corpus folders (see scripts/corpus) that fail today. The test is
// green while exactly these fail: each entry is matched by kind AND finding count, so a second
// finding of a known kind turns it red. (Counts, not messages: messages carry round numbers and
// scores, which change with every corpus refresh; the count is the stable cheap signal.) If one starts passing, the test goes red and the entry must be
// removed; if any other folder or invariant fails, it goes red as well.
var knownMatchFailures = map[string][]knownFailure{
	// round 5 is decided, but the score reader drops the round-start snapshot row, so a player who
	// scored nothing in that round reads 0 (rev-43 F3)
	"nick-Match-2026-03-08_19-55-32-21916": {
		{kind: kindScoreDrop, count: 1, owner: "fork-ports candidate 6 (the Y10S4+ score reader drops round-start snapshot rows)"},
	},
}

// TestAcceptance_Matches checks match-level invariants of the JSON output on real match folders
// that are not committed (third-party data, or too large). Set R6_DISSECT_CORPUS to a directory
// whose subdirectories each hold the .rec files of one match (see scripts/corpus/README.md).
// Without it the test is skipped, which is what CI does.
func TestAcceptance_Matches(t *testing.T) {
	root := os.Getenv("R6_DISSECT_CORPUS")
	if root == "" {
		t.Skip("R6_DISSECT_CORPUS not set")
	}
	matches := corpusMatchDirs(t, root)
	if len(matches) == 0 {
		t.Fatalf("no match folders with .rec files under %s", root)
	}
	seen := map[string]bool{}
	for _, dir := range matches {
		name := filepath.Base(dir)
		seen[name] = true
		t.Run(name, func(t *testing.T) {
			first := readMatchJSON(t, dir)
			found := checkMatchJSON(first)
			if second := readMatchJSON(t, dir); !bytes.Equal(first, second) {
				found = append(found, finding{kindNondet, "output differs between two reads of the same match"})
			}
			for _, e := range knownMismatches(found, knownMatchFailures[name]) {
				t.Error(e)
			}
		})
	}
	// An expected-failure entry for a folder that is not in the corpus is stale only when the
	// corpus claims to be the Y11S1 one, so a user's own matches do not trip it.
	for name := range knownMatchFailures {
		if !seen[name] && len(seen) > 0 && anyPrefix(seen, "nick-", "arnaud-") {
			t.Errorf("expected-failure entry %q has no folder in the corpus", name)
		}
	}
}

func anyPrefix(set map[string]bool, prefixes ...string) bool {
	for name := range set {
		for _, p := range prefixes {
			if strings.HasPrefix(name, p) {
				return true
			}
		}
	}
	return false
}

type finding struct {
	kind string
	msg  string
}

// knownMismatches returns one error per finding kind that is not expected, whose count differs
// from the expected count, or that is expected (non-flaky) but missing.
func knownMismatches(found []finding, known []knownFailure) []string {
	got := map[string][]string{}
	for _, f := range found {
		got[f.kind] = append(got[f.kind], f.msg)
	}
	want := map[string]knownFailure{}
	for _, k := range known {
		want[k.kind] = k
	}
	var kinds []string
	for k := range got {
		kinds = append(kinds, k)
	}
	sort.Strings(kinds)
	var errs []string
	for _, kind := range kinds {
		msgs := got[kind]
		k, ok := want[kind]
		switch {
		case !ok:
			errs = append(errs, fmt.Sprintf("unexpected %s failure: %s (and %d more)", kind, msgs[0], len(msgs)-1))
		case len(msgs) != k.count:
			errs = append(errs, fmt.Sprintf("%s: %d finding(s), expected %d (owner %s); first: %s; update count or fix the new finding", kind, len(msgs), k.count, k.owner, msgs[0]))
		}
	}
	for _, k := range known {
		if _, ok := got[k.kind]; !ok && !k.flaky {
			errs = append(errs, fmt.Sprintf("%s no longer fails (owner %s): remove it from knownMatchFailures", k.kind, k.owner))
		}
	}
	return errs
}

func TestKnownMismatches(t *testing.T) {
	two := []finding{{kindScoreDrop, "a"}, {kindScoreDrop, "b"}}
	one := two[:1]
	cases := []struct {
		name    string
		found   []finding
		known   []knownFailure
		wantErr string // substring of the single expected error, "" for none
	}{
		{"extra same-kind finding", two, []knownFailure{{kind: kindScoreDrop, count: 1}}, "2 finding(s), expected 1"},
		{"fewer than expected", one, []knownFailure{{kind: kindScoreDrop, count: 2}}, "1 finding(s), expected 2"},
		{"count matches", two, []knownFailure{{kind: kindScoreDrop, count: 2}}, ""},
		{"flaky absent", nil, []knownFailure{{kind: kindScoreDrop, count: 1, flaky: true}}, ""},
		{"flaky present wrong count", two, []knownFailure{{kind: kindScoreDrop, count: 1, flaky: true}}, "expected 1"},
		{"non-flaky absent", nil, []knownFailure{{kind: kindScoreDrop, count: 1}}, "no longer fails"},
		{"unexpected kind", []finding{{kindWarnings, "w"}}, nil, "unexpected warnings failure"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			errs := knownMismatches(c.found, c.known)
			if c.wantErr == "" {
				if len(errs) != 0 {
					t.Fatalf("errors = %q, want none", errs)
				}
				return
			}
			if len(errs) != 1 || !strings.Contains(errs[0], c.wantErr) {
				t.Fatalf("errors = %q, want one containing %q", errs, c.wantErr)
			}
		})
	}
}

func corpusMatchDirs(t *testing.T, root string) []string {
	t.Helper()
	entries, err := os.ReadDir(root)
	if err != nil {
		t.Fatal(err)
	}
	var dirs []string
	for _, e := range entries {
		if !e.IsDir() {
			continue
		}
		d := filepath.Join(root, e.Name())
		if recs, _ := filepath.Glob(filepath.Join(d, "*.rec")); len(recs) > 0 {
			dirs = append(dirs, d)
		}
	}
	sort.Strings(dirs)
	return dirs
}

func readMatchJSON(t *testing.T, dir string) []byte {
	t.Helper()
	f, err := os.Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	m, err := dissect.NewMatchReader(f)
	if err != nil {
		t.Fatalf("NewMatchReader: %v", err)
	}
	if err := m.Read(); !dissect.Ok(err) {
		t.Fatalf("Read: %v", err)
	}
	b, err := json.Marshal(m.Data())
	if err != nil {
		t.Fatal(err)
	}
	return b
}

// checkMatchJSON returns every invariant violation in one match's JSON output.
func checkMatchJSON(b []byte) []finding {
	var found []finding
	for _, unknown := range []string{`"Operator(`, `"Map(`, `"GameMode(`} {
		if bytes.Contains(b, []byte(unknown)) {
			found = append(found, finding{kindUnknownID, "output names an unknown ID: " + unknown})
		}
	}
	var out struct {
		Rounds []map[string]json.RawMessage `json:"rounds"`
	}
	if err := json.Unmarshal(b, &out); err != nil {
		return append(found, finding{kindNotArray, "output is not valid JSON: " + err.Error()})
	}
	prev := map[string]int{}
	scored := 0
	for i, r := range out.Rounds {
		for _, key := range []string{"matchFeedback", "stats"} {
			if v := strings.TrimSpace(string(r[key])); !strings.HasPrefix(v, "[") {
				found = append(found, finding{kindNotArray, fmt.Sprintf("round %d: %q is %s, want a JSON array", i, key, v)})
			}
		}
		if v := strings.TrimSpace(string(r["warnings"])); v != "" && v != "null" && v != "[]" {
			found = append(found, finding{kindWarnings, fmt.Sprintf("round %d: warnings %s", i, v)})
		}
		var stats []struct {
			Username string `json:"username"`
			Score    int    `json:"score"`
		}
		_ = json.Unmarshal(r["stats"], &stats)
		allZero := true
		for _, s := range stats {
			if s.Score != 0 {
				allZero = false
			}
		}
		if allZero { // no scoreboard recorded (e.g. a round forfeited in prep)
			continue
		}
		scored++
		cur := map[string]int{}
		for _, s := range stats {
			cur[s.Username] = s.Score
			if p, ok := prev[s.Username]; ok && s.Score < p {
				found = append(found, finding{kindScoreDrop, fmt.Sprintf("round %d: a player's cumulative score went down %d -> %d", i, p, s.Score)})
			}
		}
		prev = cur
	}
	if scored == 0 {
		found = append(found, finding{kindNoScores, fmt.Sprintf("none of %d rounds has a non-zero score", len(out.Rounds))})
	}
	return found
}

// A round with warnings is a finding: since #31 a failing listener no longer fails the read, so
// the warnings key is the only sign of it.
func TestCheckMatchJSON_Warnings(t *testing.T) {
	b := []byte(`{"rounds":[{"matchFeedback":[],"stats":[{"username":"a","score":10}],` +
		`"warnings":[{"listener":"readTime","error":"EOF","count":1}]}]}`)
	var got []finding
	for _, f := range checkMatchJSON(b) {
		if f.kind == kindWarnings {
			got = append(got, f)
		}
	}
	if len(got) != 1 {
		t.Fatalf("warnings findings = %+v, want exactly one", got)
	}
	clean := []byte(`{"rounds":[{"matchFeedback":[],"stats":[{"username":"a","score":10}]}]}`)
	for _, f := range checkMatchJSON(clean) {
		if f.kind == kindWarnings {
			t.Fatalf("clean round gave a warnings finding: %+v", f)
		}
	}
}
