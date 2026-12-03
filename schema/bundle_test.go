package schema

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"
	"testing/fstest"
)

// testSource is a small source set: round references a, a references b, and c (unreferenced)
// references d, so only a and b are reachable from round.
func testSource(round string) fstest.MapFS {
	return fstest.MapFS{
		"defs.json": {Data: []byte(`{
  "a": {"type": "object", "properties": {"b": {"$ref": "#/$defs/b"}}},
  "b": {"type": "string"},
  "c": {"type": "object", "properties": {"d": {"$ref": "#/$defs/d"}}},
  "d": {"type": "integer"}
}`)},
		"round.json":    {Data: []byte(round)},
		"match.json":    {Data: []byte(`{"type": "object"}`)},
		"timeline.json": {Data: []byte(`{"type": "object"}`)},
	}
}

const testRound = `{
  "title": "t",
  "type": "object",
  "properties": {
    "zeta": {"description": "z", "$ref": "#/$defs/a"},
    "alpha": {"description": "a"},
    "mid": {"description": "m"}
  }
}`

func bundleTest(t *testing.T, round string) []byte {
	t.Helper()
	b, err := bundleFrom(testSource(round), "round")
	if err != nil {
		t.Fatal(err)
	}
	return b
}

// topKeys returns the keys of the top-level object of b in document order.
func topKeys(t *testing.T, b []byte) []string {
	t.Helper()
	dec := json.NewDecoder(bytes.NewReader(b))
	if tok, err := dec.Token(); err != nil || tok != json.Delim('{') {
		t.Fatalf("not an object: %v %v", tok, err)
	}
	var keys []string
	for dec.More() {
		tok, err := dec.Token()
		if err != nil {
			t.Fatal(err)
		}
		keys = append(keys, tok.(string))
		var skip json.RawMessage
		if err := dec.Decode(&skip); err != nil {
			t.Fatal(err)
		}
	}
	return keys
}

func TestBundle_HeaderKeys(t *testing.T) {
	b := bundleTest(t, testRound)
	keys := topKeys(t, b)
	if len(keys) < 2 || keys[0] != "$schema" || keys[1] != "$id" {
		t.Fatalf("first keys = %v, want $schema, $id", keys)
	}
	var doc map[string]any
	if err := json.Unmarshal(b, &doc); err != nil {
		t.Fatal(err)
	}
	if doc["$schema"] != "https://json-schema.org/draft/2020-12/schema" {
		t.Errorf("$schema = %v", doc["$schema"])
	}
	if want := BaseURL + "round.schema.json"; doc["$id"] != want {
		t.Errorf("$id = %v, want %s", doc["$id"], want)
	}
	if want := []string{"$schema", "$id", "title", "type", "properties", "$defs"}; strings.Join(keys, ",") != strings.Join(want, ",") {
		t.Errorf("keys = %v, want %v", keys, want)
	}
	if !bytes.HasSuffix(b, []byte("}\n")) || !bytes.HasPrefix(b, []byte("{\n  \"$schema\"")) {
		t.Errorf("want two-space indent and a trailing newline, got:\n%s", b)
	}
}

func TestBundle_OnlyReachableDefs(t *testing.T) {
	var doc struct {
		Defs map[string]any `json:"$defs"`
	}
	if err := json.Unmarshal(bundleTest(t, testRound), &doc); err != nil {
		t.Fatal(err)
	}
	if _, ok := doc.Defs["a"]; !ok {
		t.Error("a (referenced from the root) is missing")
	}
	if _, ok := doc.Defs["b"]; !ok {
		t.Error("b (referenced two levels deep) is missing")
	}
	for _, name := range []string{"c", "d"} {
		if _, ok := doc.Defs[name]; ok {
			t.Errorf("%s is not reachable but is in $defs", name)
		}
	}
	// no $defs at all when nothing is referenced
	b := bundleTest(t, `{"type": "object"}`)
	if bytes.Contains(b, []byte(`"$defs"`)) {
		t.Errorf("unreferenced $defs emitted:\n%s", b)
	}
}

func TestBundle_PreservesPropertyOrder(t *testing.T) {
	b := bundleTest(t, testRound)
	z := bytes.Index(b, []byte(`"zeta"`))
	a := bytes.Index(b, []byte(`"alpha"`))
	m := bytes.Index(b, []byte(`"mid"`))
	if z < 0 || a < 0 || m < 0 || !(z < a && a < m) {
		t.Fatalf("offsets zeta=%d alpha=%d mid=%d, want increasing:\n%s", z, a, m, b)
	}
	// defs come out in defs.json order
	da := bytes.Index(b, []byte(`"a": {`))
	db := bytes.Index(b, []byte(`"b": {`))
	if da < 0 || db < 0 || da > db {
		t.Fatalf("defs offsets a=%d b=%d, want a first:\n%s", da, db, b)
	}
}

func TestBundle_UnknownName(t *testing.T) {
	_, err := bundleFrom(testSource(testRound), "rounds")
	if err == nil || !strings.Contains(err.Error(), "round, match, timeline") {
		t.Fatalf("err = %v, want it to name round, match, timeline", err)
	}
	if _, err := Bundle("rounds"); err == nil {
		t.Fatal("Bundle accepted an unknown name")
	}
}

func TestBundle_DanglingRef(t *testing.T) {
	_, err := bundleFrom(testSource(`{"properties": {"x": {"$ref": "#/$defs/missing"}}}`), "round")
	if err == nil || !strings.Contains(err.Error(), "missing") {
		t.Fatalf("err = %v, want it to name the missing def", err)
	}
	// a dangling ref inside a reachable def is found too
	src := testSource(`{"$ref": "#/$defs/a"}`)
	src["defs.json"] = &fstest.MapFile{Data: []byte(`{"a": {"$ref": "#/$defs/gone"}}`)}
	if _, err := bundleFrom(src, "round"); err == nil || !strings.Contains(err.Error(), "gone") {
		t.Fatalf("err = %v, want it to name gone", err)
	}
}

func TestBundle_EscapesNoHTML(t *testing.T) {
	b := bundleTest(t, `{"description": "a < b & c > d \"q\""}`)
	if !bytes.Contains(b, []byte(`"a < b & c > d \"q\""`)) {
		t.Fatalf("description re-encoded with HTML escapes:\n%s", b)
	}
}
