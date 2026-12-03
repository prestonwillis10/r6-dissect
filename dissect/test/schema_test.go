package test

import (
	"bytes"
	"encoding/json"
	"errors"
	"go/types"
	"io/fs"
	"math"
	"os"
	"path/filepath"
	"reflect"
	"sort"
	"strconv"
	"strings"
	"testing"

	"github.com/klauspost/compress/zstd"
	"github.com/redraskal/r6-dissect/dissect"
	"github.com/redraskal/r6-dissect/schema"
	"github.com/santhosh-tekuri/jsonschema/v6"
)

// attackerY8S2 is a round whose players[].id values are not unique: 10 players, 5 distinct ids.
const attackerY8S2 = "data/replays/valid/Y8S2/attacker_recorder_site_test.rec"

// schemaOutput is one JSON document the parser produced for the schema tests.
type schemaOutput struct {
	name string
	kind string // "round", "match" or "timeline"
	json []byte
}

var schemaOutputCache []schemaOutput

// schemaOutputs returns the tested output set, built once: the round output of every valid fixture
// with the timeline off and on, a round with a listener failure, two match outputs (one with a
// skipped round) and the timeline of every fixture that has one.
func schemaOutputs(t *testing.T) []schemaOutput {
	t.Helper()
	if schemaOutputCache != nil {
		return schemaOutputCache
	}
	var out []schemaOutput
	add := func(name, kind string, v any) {
		b, err := json.Marshal(v)
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		out = append(out, schemaOutput{name, kind, b})
	}
	var recs []string
	err := filepath.WalkDir("data/replays/valid", func(p string, d fs.DirEntry, err error) error {
		if err == nil && !d.IsDir() && strings.HasSuffix(p, ".rec") {
			recs = append(recs, p)
		}
		return err
	})
	if err != nil || len(recs) == 0 {
		t.Fatalf("no fixtures: %v", err)
	}
	sort.Strings(recs)
	for _, p := range recs {
		r, err := dissect.NewReader(bytes.NewReader(readFixture(t, p)))
		if err != nil {
			t.Fatal(p, err)
		}
		if err := r.Read(); !dissect.Ok(err) {
			t.Fatal(p, err)
		}
		add(p+" (timeline off)", "round", r.Output())

		f, err := os.Open(p)
		if err != nil {
			t.Fatal(err)
		}
		r, tl, err := readWithTimeline(t, f)
		f.Close()
		add(p+" (timeline on)", "round", r.Output())
		var te *dissect.TimelineError
		switch {
		case err == nil:
			add(p+" (timeline)", "timeline", tl)
		case !errors.As(err, &te):
			t.Fatal(p, err)
		}
	}

	r, err := dissect.NewReader(bytes.NewReader(listenerFailureRound(t)))
	if err != nil {
		t.Fatal(err)
	}
	if err := r.Read(); !dissect.Ok(err) {
		t.Fatal(err)
	}
	if len(r.Warnings) == 0 {
		t.Fatal("the listener-failure round has no warnings")
	}
	add("listener failure round", "round", r.Output())

	good := map[string][]byte{"R01.rec": readFixture(t, earlyPlant), "R02.rec": readFixture(t, solidSnake)}
	m, err := dissect.NewMatchReader(matchFolder(t, good))
	if err != nil {
		t.Fatal(err)
	}
	if err := m.Read(); err != nil {
		t.Fatal(err)
	}
	add("match R01 early_plant + R02 solid_snake", "match", m.Data())

	good["R03.rec"] = []byte{}
	m, err = dissect.NewMatchReader(matchFolder(t, good))
	if err != nil {
		t.Fatal(err)
	}
	var incomplete *dissect.IncompleteMatchError
	if err := m.Read(); !errors.As(err, &incomplete) {
		t.Fatalf("Read() = %v, want *IncompleteMatchError", err)
	}
	add("match with empty R03 (skipped round)", "match", m.Data())

	// round-level fields that only some rounds carry, inside a match: warnings (a listener
	// failure), timelineError (a legacy round with the timeline on), teamKill, message and
	// playlistCategory (the Y8S2 round)
	mixed := map[string][]byte{"R01.rec": listenerFailureRound(t), "R02.rec": readFixture(t, attackerY8S2)}
	m, err = dissect.NewMatchReader(matchFolder(t, mixed))
	if err != nil {
		t.Fatal(err)
	}
	m.EnableTimeline()
	if err := m.Read(); err != nil {
		t.Fatal(err)
	}
	add("match R01 listener failure + R02 Y8S2 attacker, timeline on", "match", m.Data())

	schemaOutputCache = out
	return out
}

// listenerFailureRound returns the early-plant fixture with its round data cut right after the
// last clock pattern, so readTime fails on the last byte and the round carries warnings. It is
// built the way lastByteFailure in the root main_test.go builds it.
func listenerFailureRound(t *testing.T) []byte {
	t.Helper()
	raw := readFixture(t, earlyPlant)
	r, err := dissect.NewReader(bytes.NewReader(raw))
	if err != nil {
		t.Fatal(err)
	}
	var data bytes.Buffer
	if _, err := r.Write(&data); err != nil {
		t.Fatal(err)
	}
	b := data.Bytes()
	clock := []byte{0x1F, 0x07, 0xEF, 0xC9}
	last := bytes.LastIndex(b, clock)
	headerEnd := bytes.Index(raw, zstdMagic)
	if last < 0 || headerEnd < 0 {
		t.Fatal("no clock packet or no zstd frame in the fixture")
	}
	enc, err := zstd.NewWriter(nil, zstd.WithEncoderLevel(zstd.SpeedFastest), zstd.WithEncoderConcurrency(1))
	if err != nil {
		t.Fatal(err)
	}
	defer enc.Close()
	return enc.EncodeAll(b[:last+len(clock)], bytes.Clone(raw[:headerEnd]))
}

// decodeNumbers decodes b keeping numbers as json.Number, so 64-bit ids are not rounded.
func decodeNumbers(t *testing.T, b []byte) any {
	t.Helper()
	dec := json.NewDecoder(bytes.NewReader(b))
	dec.UseNumber()
	var v any
	if err := dec.Decode(&v); err != nil {
		t.Fatal(err)
	}
	return v
}

// outputPaths adds the key paths of v to into, arrays written as [], e.g. players[].operator.name.
func outputPaths(v any, prefix string, into map[string]bool) {
	switch x := v.(type) {
	case map[string]any:
		for k, child := range x {
			p := k
			if prefix != "" {
				p = prefix + "." + k
			}
			into[p] = true
			outputPaths(child, p, into)
		}
	case []any:
		for _, child := range x {
			outputPaths(child, prefix+"[]", into)
		}
	}
}

func bundled(t *testing.T, name string) map[string]any {
	t.Helper()
	b, err := schema.Bundle(name)
	if err != nil {
		t.Fatal(err)
	}
	var doc map[string]any
	if err := json.Unmarshal(b, &doc); err != nil {
		t.Fatal(err)
	}
	return doc
}

// resolve returns s and, through "$ref", the definitions it points to.
func resolve(t *testing.T, doc, s map[string]any) []map[string]any {
	t.Helper()
	out := []map[string]any{s}
	for depth := 0; ; depth++ {
		ref, ok := s["$ref"].(string)
		if !ok {
			return out
		}
		if depth > 32 {
			t.Fatalf("$ref chain too deep at %s", ref)
		}
		defs, _ := doc["$defs"].(map[string]any)
		def, ok := defs[strings.TrimPrefix(ref, "#/$defs/")].(map[string]any)
		if !ok {
			t.Fatalf("dangling $ref %s", ref)
		}
		out = append(out, def)
		s = def
	}
}

// walkSchema calls visit for every schema object reachable from s through properties and items,
// with the path of the JSON value it describes.
func walkSchema(t *testing.T, doc, s map[string]any, path string, visit func(path string, s []map[string]any)) {
	t.Helper()
	all := resolve(t, doc, s)
	visit(path, all)
	for _, o := range all {
		if props, ok := o["properties"].(map[string]any); ok {
			for k, child := range props {
				p := k
				if path != "" {
					p = path + "." + k
				}
				walkSchema(t, doc, child.(map[string]any), p, visit)
			}
		}
		if items, ok := o["items"].(map[string]any); ok {
			walkSchema(t, doc, items, path+"[]", visit)
		}
	}
}

// schemaPaths returns the property paths the bundled schema declares, in outputPaths notation.
func schemaPaths(t *testing.T, name string) map[string]bool {
	t.Helper()
	doc := bundled(t, name)
	into := map[string]bool{}
	walkSchema(t, doc, doc, "", func(path string, _ []map[string]any) {
		if path != "" && !strings.HasSuffix(path, "[]") {
			into[path] = true
		}
	})
	return into
}

// schemaKinds are the output kinds the schema tests cover.
var schemaKinds = []string{"round", "match", "timeline"}

// schemaOnly lists declared properties no tested output contains, as "<schema>:<path>", each
// with the reason it is kept. An entry covers the properties below its path too.
var schemaOnly = map[string]string{
	"round:timelineError.coverage":          "set only when decoder coverage voids a Y11S2+ timeline (README, timelineError); no committed fixture does",
	"match:rounds[].timelineError.coverage": "as round:timelineError.coverage",
}

// schemaOnlyReason returns the schemaOnly reason covering path of schema kind, or "".
func schemaOnlyReason(kind, path string) string {
	for p := path; ; {
		if r := schemaOnly[kind+":"+p]; r != "" {
			return r
		}
		i := strings.LastIndex(p, ".")
		if i < 0 {
			return ""
		}
		p = p[:i]
	}
}

func compiled(t *testing.T, name string) *jsonschema.Schema {
	t.Helper()
	b, err := schema.Bundle(name)
	if err != nil {
		t.Fatal(err)
	}
	doc, err := jsonschema.UnmarshalJSON(bytes.NewReader(b))
	if err != nil {
		t.Fatal(err)
	}
	c := jsonschema.NewCompiler()
	url := schema.BaseURL + name + ".schema.json"
	if err := c.AddResource(url, doc); err != nil {
		t.Fatal(err)
	}
	s, err := c.Compile(url)
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func outputsOfKind(t *testing.T, kind string) []schemaOutput {
	t.Helper()
	var out []schemaOutput
	for _, o := range schemaOutputs(t) {
		if o.kind == kind {
			out = append(out, o)
		}
	}
	if len(out) == 0 {
		t.Fatalf("no %s outputs in the tested set", kind)
	}
	return out
}

func TestSchema_OutputsValidate(t *testing.T) {
	for _, kind := range schemaKinds {
		s := compiled(t, kind)
		for _, o := range outputsOfKind(t, kind) {
			if err := s.Validate(decodeNumbers(t, o.json)); err != nil {
				t.Errorf("%s: %v", o.name, err)
			}
		}
	}
}

func TestSchema_NoUndeclaredOutput(t *testing.T) {
	for _, kind := range schemaKinds {
		declared := schemaPaths(t, kind)
		seen := map[string]string{}
		for _, o := range outputsOfKind(t, kind) {
			paths := map[string]bool{}
			outputPaths(decodeNumbers(t, o.json), "", paths)
			for p := range paths {
				if _, ok := seen[p]; !ok {
					seen[p] = o.name
				}
			}
		}
		var missing []string
		for p, from := range seen {
			if !declared[p] {
				missing = append(missing, p+" (in "+from+")")
			}
		}
		sort.Strings(missing)
		for _, m := range missing {
			t.Errorf("%s schema does not declare %s", kind, m)
		}
	}
}

func TestSchema_NoDeadProperties(t *testing.T) {
	for _, kind := range schemaKinds {
		seen := map[string]bool{}
		for _, o := range outputsOfKind(t, kind) {
			outputPaths(decodeNumbers(t, o.json), "", seen)
		}
		var dead []string
		for p := range schemaPaths(t, kind) {
			if !seen[p] && schemaOnlyReason(kind, p) == "" {
				dead = append(dead, p)
			}
		}
		sort.Strings(dead)
		for _, p := range dead {
			t.Errorf("%s schema declares %s, which no tested output contains", kind, p)
		}
	}
}

// jsonFields walks the JSON fields of struct type typ (embedded structs inline) and calls visit
// with each field's parent path, JSON name and whether its tag has omitempty. It recurses into
// struct, pointer, slice and array types.
func jsonFields(typ reflect.Type, path string, visit func(parent, name string, omitempty bool), seen map[reflect.Type]int) {
	for typ.Kind() == reflect.Pointer || typ.Kind() == reflect.Slice || typ.Kind() == reflect.Array {
		// only an array adds a path segment: a pointer marshals as the object itself
		if typ.Kind() != reflect.Pointer {
			path += "[]"
		}
		typ = typ.Elem()
	}
	if typ.Kind() != reflect.Struct || seen[typ] > 2 {
		return
	}
	seen[typ]++
	defer func() { seen[typ]-- }()
	for i := 0; i < typ.NumField(); i++ {
		f := typ.Field(i)
		tag := f.Tag.Get("json")
		if tag == "-" || !f.IsExported() && !f.Anonymous {
			continue
		}
		name, opts, _ := strings.Cut(tag, ",")
		if f.Anonymous && name == "" {
			jsonFields(f.Type, path, visit, seen)
			continue
		}
		if name == "" {
			name = f.Name
		}
		visit(path, name, strings.Contains(","+opts+",", ",omitempty,"))
		child := name
		if path != "" {
			child = path + "." + name
		}
		jsonFields(f.Type, child, visit, seen)
	}
}

// requiredAt returns the required names of the schema objects at path of the named bundle.
func requiredAt(t *testing.T, name string) map[string]map[string]bool {
	t.Helper()
	doc := bundled(t, name)
	out := map[string]map[string]bool{}
	walkSchema(t, doc, doc, "", func(path string, s []map[string]any) {
		for _, o := range s {
			req, _ := o["required"].([]any)
			for _, r := range req {
				if out[path] == nil {
					out[path] = map[string]bool{}
				}
				out[path][r.(string)] = true
			}
		}
	})
	return out
}

// schemaTypes maps each schema to the Go types whose JSON it describes.
func schemaTypes() map[string][]reflect.Type {
	return map[string][]reflect.Type{
		"round":    {reflect.TypeOf(dissect.RoundOutput{})},
		"match":    {reflect.TypeOf((&dissect.MatchReader{}).Data())},
		"timeline": {reflect.TypeOf(dissect.Timeline{})},
	}
}

func TestSchema_RequiredNeverOmitempty(t *testing.T) {
	types := schemaTypes()
	for _, kind := range schemaKinds {
		required := requiredAt(t, kind)
		checked := 0
		for _, typ := range types[kind] {
			jsonFields(typ, "", func(parent, name string, omitempty bool) {
				checked++
				if omitempty && required[parent][name] {
					t.Errorf("%s schema: %q at %q is omitempty in Go but required", kind, name, parent)
				}
			}, map[reflect.Type]int{})
		}
		if checked == 0 {
			t.Errorf("%s: no Go fields checked", kind)
		}
	}
}

// TestSchema_EmptyAndNoResultRoundValidates covers two shapes no committed fixture has: a round
// with no events (matchFeedback is [], never null) and a round without a result (no winCondition
// or role on either team). Both are marshalled from the real output type.
func TestSchema_EmptyAndNoResultRoundValidates(t *testing.T) {
	r, err := dissect.NewReader(bytes.NewReader(readFixture(t, "data/replays/valid/Y11S3/custom_fortress_plant.rec")))
	if err != nil {
		t.Fatal(err)
	}
	if err := r.Read(); !dissect.Ok(err) {
		t.Fatal(err)
	}
	o := r.Output()
	o.MatchFeedback = []dissect.MatchUpdate{}
	for i := range o.Teams {
		o.Teams[i].Won = false
		o.Teams[i].WinCondition = ""
		o.Teams[i].Role = ""
	}
	b, err := json.Marshal(o)
	if err != nil {
		t.Fatal(err)
	}
	var top map[string]json.RawMessage
	if err := json.Unmarshal(b, &top); err != nil {
		t.Fatal(err)
	}
	if string(top["matchFeedback"]) != "[]" {
		t.Fatalf("matchFeedback = %s, want []", top["matchFeedback"])
	}
	if bytes.Contains(top["teams"], []byte("winCondition")) || bytes.Contains(top["teams"], []byte(`"role"`)) {
		t.Fatalf("teams still carry winCondition or role: %s", top["teams"])
	}
	if err := compiled(t, "round").Validate(decodeNumbers(t, b)); err != nil {
		t.Errorf("empty, no-result round: %v", err)
	}
}

// bigID reports whether n is an unsigned integer above math.MaxInt64.
func bigID(n json.Number) bool {
	u, err := strconv.ParseUint(n.String(), 10, 64)
	return err == nil && u > math.MaxInt64
}

func TestSchema_BigIDsValidate(t *testing.T) {
	s := compiled(t, "round")
	found := 0
	for _, o := range outputsOfKind(t, "round") {
		var out struct {
			Players []struct {
				ID json.Number `json:"id"`
			} `json:"players"`
		}
		dec := json.NewDecoder(bytes.NewReader(o.json))
		dec.UseNumber()
		if err := dec.Decode(&out); err != nil {
			t.Fatal(err)
		}
		big := false
		for _, p := range out.Players {
			big = big || bigID(p.ID)
		}
		if !big {
			continue
		}
		found++
		if err := s.Validate(decodeNumbers(t, o.json)); err != nil {
			t.Errorf("%s (players[].id above 2^63-1): %v", o.name, err)
		}
	}
	if found == 0 {
		t.Fatal("no tested round has a players[].id above math.MaxInt64; the test would pass vacuously")
	}
}

// knownNames returns the names a description lists after "Known names: " up to the next ". ".
func knownNames(t *testing.T, desc string) map[string]bool {
	t.Helper()
	_, list, ok := strings.Cut(desc, "Known names: ")
	if !ok {
		t.Fatalf("description lists no known names: %q", desc)
	}
	list, _, _ = strings.Cut(list, ".")
	names := map[string]bool{}
	for _, n := range strings.Split(list, ", ") {
		names[strings.Trim(n, "`")] = true
	}
	return names
}

// describedNames returns the names listed by the description of the property at path of the
// named bundle (its own description and those of the definitions it references).
func describedNames(t *testing.T, name, path string) map[string]bool {
	t.Helper()
	doc := bundled(t, name)
	desc := ""
	walkSchema(t, doc, doc, "", func(p string, s []map[string]any) {
		if p != path {
			return
		}
		for _, o := range s {
			if d, ok := o["description"].(string); ok {
				desc += d + " "
			}
		}
	})
	return knownNames(t, desc)
}

// TestSchema_UnknownOperatorValidates checks that an operator ID newer than the operator table,
// named from the header roleName by Player.MarshalJSON, still validates: operator names are
// documented, not enumerated. The committed fixtures hold no such operator (the operator table
// covers every operator in them), so the player is built through the exported Player type and
// spliced into the custom_solid_snake.rec output.
func TestSchema_UnknownOperatorValidates(t *testing.T) {
	known := describedNames(t, "round", "players[].operator")
	newOp, err := json.Marshal(dissect.Player{ID: 1, ProfileID: "p", Username: "new", Operator: 999, RoleName: "NEW OPERATOR"})
	if err != nil {
		t.Fatal(err)
	}
	var player map[string]any
	if err := json.Unmarshal(newOp, &player); err != nil {
		t.Fatal(err)
	}
	name := player["operator"].(map[string]any)["name"].(string)
	if name != "NewOperator" || known[name] {
		t.Fatalf("operator name %q: want NewOperator, absent from the described names", name)
	}
	s := compiled(t, "round")
	found := false
	for _, o := range outputsOfKind(t, "round") {
		if !strings.Contains(o.name, "custom_solid_snake.rec") {
			continue
		}
		found = true
		out := decodeNumbers(t, o.json).(map[string]any)
		players := out["players"].([]any)
		players[0] = decodeNumbers(t, newOp)
		if err := s.Validate(out); err != nil {
			t.Errorf("%s with an unknown operator: %v", o.name, err)
		}
	}
	if !found {
		t.Fatal("no custom_solid_snake.rec output in the tested set")
	}
}

// TestSchema_KnownNamesMatchConstants checks that the names a description lists are exactly the
// constants of the Go type the field marshals.
func TestSchema_KnownNamesMatchConstants(t *testing.T) {
	pkg, err := loadPackage()
	if err != nil {
		t.Fatal(err)
	}
	constNames := func(typeName string) map[string]bool {
		obj := pkg.Types.Scope().Lookup(typeName)
		if obj == nil {
			t.Fatalf("no type %s", typeName)
		}
		names := map[string]bool{}
		for _, n := range pkg.Types.Scope().Names() {
			if c, ok := pkg.Types.Scope().Lookup(n).(*types.Const); ok && types.Identical(c.Type(), obj.Type()) {
				names[n] = true
			}
		}
		return names
	}
	for _, c := range []struct{ schema, path, typeName string }{
		{"round", "matchType", "MatchType"},
		{"round", "map", "Map"},
		{"round", "gamemode", "GameMode"},
		{"round", "players[].operator", "Operator"},
		{"round", "matchFeedback[].type", "MatchUpdateType"},
		{"timeline", "events[].type", "MatchUpdateType"},
	} {
		got, want := describedNames(t, c.schema, c.path), constNames(c.typeName)
		for n := range want {
			if !got[n] {
				t.Errorf("%s %s: description does not list %s", c.schema, c.path, n)
			}
		}
		for n := range got {
			if !want[n] {
				t.Errorf("%s %s: description lists %s, which is not a %s constant", c.schema, c.path, n, c.typeName)
			}
		}
	}
}

func TestSchema_EveryPropertyDescribed(t *testing.T) {
	for _, kind := range schemaKinds {
		doc := bundled(t, kind)
		walkSchema(t, doc, doc, "", func(path string, s []map[string]any) {
			if path == "" || strings.HasSuffix(path, "[]") {
				return
			}
			for _, o := range s {
				if d, ok := o["description"].(string); ok && strings.TrimSpace(d) != "" {
					return
				}
			}
			t.Errorf("%s schema: %s has no description", kind, path)
		})
	}
}

func TestSchema_PublishedUpToDate(t *testing.T) {
	for _, kind := range schemaKinds {
		want, err := schema.Bundle(kind)
		if err != nil {
			t.Fatal(err)
		}
		file := filepath.Join("..", "..", "docs", "schema", kind+".schema.json")
		got, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		if !bytes.Equal(got, want) {
			t.Errorf("%s is stale: run go generate ./schema/", file)
		}
	}
}
