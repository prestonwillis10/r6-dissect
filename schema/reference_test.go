package schema

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"
)

// refSource is a small source set for the reference tests: a root with properties in the
// order zeta, alpha, mid; mid is an object through a $ref, and list an array of that object.
func refSource() fstest.MapFS {
	return fstest.MapFS{
		"defs.json": {Data: []byte(`{
  "thing": {"description": "A thing.", "type": "object", "properties": {"b": {"description": "B.", "type": "integer"}}}
}`)},
		"round.json": {Data: []byte(`{
  "title": "T",
  "description": "Root.",
  "type": "object",
  "properties": {
    "zeta": {"description": "Z | with a pipe\nand a newline", "type": "string"},
    "alpha": {"description": "A.", "type": "boolean"},
    "mid": {"description": "M.", "$ref": "#/$defs/thing"},
    "list": {"description": "L.", "type": "array", "items": {"$ref": "#/$defs/thing"}},
    "tags": {"description": "Tags.", "type": "array", "items": {"type": "string"}}
  }
}`)},
		"match.json":    {Data: []byte(`{"type": "object"}`)},
		"timeline.json": {Data: []byte(`{"type": "object"}`)},
	}
}

func refTest(t *testing.T) string {
	t.Helper()
	b, err := referenceFrom(refSource(), "round")
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func TestReference_RowsInPropertyOrder(t *testing.T) {
	out := refTest(t)
	last := -1
	for _, f := range []string{"| `zeta` |", "| `alpha` |", "| `mid` |", "| `list` |", "| `tags` |"} {
		i := strings.Index(out, f)
		if i < 0 || i < last {
			t.Fatalf("row %s at %d, previous at %d:\n%s", f, i, last, out)
		}
		last = i
	}
	if !strings.HasPrefix(out, "### round (top level)\n") {
		t.Errorf("the root section does not come first:\n%s", out)
	}
	for _, want := range []string{"| `alpha` | boolean | A. |", "| `tags` | array of string | Tags. |"} {
		if !strings.Contains(out, want) {
			t.Errorf("missing row %q:\n%s", want, out)
		}
	}
}

func TestReference_EscapesPipesAndNewlines(t *testing.T) {
	out := refTest(t)
	if want := "| `zeta` | string | Z \\| with a pipe<br>and a newline |"; !strings.Contains(out, want) {
		t.Fatalf("missing %q:\n%s", want, out)
	}
}

func TestReference_NestedObjectGetsSection(t *testing.T) {
	out := refTest(t)
	// the object is described once, under the path that references it first, and both
	// references link to that section
	if n := strings.Count(out, "\n### "); n != 1 {
		t.Fatalf("want the root and one nested section, got %d nested:\n%s", n, out)
	}
	if !strings.Contains(out, "\n### round.mid\n") {
		t.Fatalf("no section for round.mid:\n%s", out)
	}
	if !strings.Contains(out, "| `mid` | [object](#roundmid) | M. |") || !strings.Contains(out, "| `list` | array of [object](#roundmid) | L. |") {
		t.Fatalf("rows do not link to the nested section:\n%s", out)
	}
	i := strings.Index(out, "### round.mid")
	if !strings.Contains(out[i:], "A thing.") || !strings.Contains(out[i:], "| `b` | integer | B. |") {
		t.Fatalf("nested section lacks its description or rows:\n%s", out[i:])
	}
}

func TestSplice_ReplacesOnlyBetweenMarkers(t *testing.T) {
	before := "# Title\n\nprose before\n<!-- BEGIN GENERATED: round -->\n"
	after := "<!-- END GENERATED: round -->\nprose after\n<!-- BEGIN GENERATED: match -->\nold match\n<!-- END GENERATED: match -->\n"
	page := before + "old round\n" + after
	got, err := Splice([]byte(page), "round", []byte("new round\n"))
	if err != nil {
		t.Fatal(err)
	}
	if want := before + "new round\n" + after; string(got) != want {
		t.Fatalf("got:\n%s\nwant:\n%s", got, want)
	}
	again, err := Splice(got, "round", []byte("new round\n"))
	if err != nil || !bytes.Equal(again, got) {
		t.Fatalf("splicing twice changed the page: %v\n%s", err, again)
	}
}

func TestSplice_MissingMarker(t *testing.T) {
	for _, page := range []string{
		"no markers\n",
		"<!-- BEGIN GENERATED: round -->\nno end\n",
		"no begin\n<!-- END GENERATED: round -->\n",
		"<!-- END GENERATED: round -->\n<!-- BEGIN GENERATED: round -->\n",
		"<!-- BEGIN GENERATED: round -->\n<!-- END GENERATED: round -->\n<!-- BEGIN GENERATED: round -->\n<!-- END GENERATED: round -->\n",
	} {
		if _, err := Splice([]byte(page), "round", []byte("x\n")); err == nil {
			t.Errorf("no error for %q", page)
		}
	}
}

func TestReferencePageUpToDate(t *testing.T) {
	file := filepath.Join("..", "docs", "output-reference.md")
	page, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	fresh := page
	for _, name := range Names {
		ref, err := Reference(name)
		if err != nil {
			t.Fatal(err)
		}
		if fresh, err = Splice(fresh, name, ref); err != nil {
			t.Fatal(err)
		}
	}
	if !bytes.Equal(fresh, page) {
		t.Errorf("%s is stale: run go generate ./schema/", file)
	}
}
