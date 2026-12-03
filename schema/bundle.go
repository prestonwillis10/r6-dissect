package schema

import (
	"bytes"
	"embed"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"strings"
)

// BaseURL is where the published schema files live; a schema's $id is BaseURL + "<name>.schema.json".
const BaseURL = "https://raw.githubusercontent.com/prestonwillis10/r6-dissect/main/docs/schema/"

const draft = "https://json-schema.org/draft/2020-12/schema"

// Names are the schemas Bundle knows, in the order they are documented.
var Names = []string{"round", "match", "timeline"}

//go:embed src/*.json
var srcFS embed.FS

// Bundle returns the self-contained schema called name: the embedded src/<name>.json with
// $schema and $id in front and, in $defs, the definitions of src/defs.json it reaches through
// "$ref": "#/$defs/<x>". Keys keep their source order. The result is indented by two spaces and
// ends in a newline.
func Bundle(name string) ([]byte, error) {
	sub, err := fs.Sub(srcFS, "src")
	if err != nil {
		return nil, err
	}
	return bundleFrom(sub, name)
}

const defsPrefix = "#/$defs/"

func bundleFrom(fsys fs.FS, name string) ([]byte, error) {
	root, defs, err := load(fsys, name)
	if err != nil {
		return nil, err
	}
	reached, err := reachableDefs(root, defs)
	if err != nil {
		return nil, fmt.Errorf("schema %s: %w", name, err)
	}
	out := &node{kind: kindObject}
	out.set("$schema", &node{kind: kindScalar, scalar: draft})
	out.set("$id", &node{kind: kindScalar, scalar: BaseURL + name + ".schema.json"})
	for i, k := range root.keys {
		switch k {
		case "$schema", "$id", "$defs":
			return nil, fmt.Errorf("schema %s: the source sets %s, which the bundler writes", name, k)
		}
		out.set(k, root.vals[i])
	}
	if len(reached) > 0 {
		d := &node{kind: kindObject}
		for i, k := range defs.keys {
			if reached[k] {
				d.set(k, defs.vals[i])
			}
		}
		out.set("$defs", d)
	}
	var buf bytes.Buffer
	if err := out.write(&buf, ""); err != nil {
		return nil, err
	}
	buf.WriteByte('\n')
	return buf.Bytes(), nil
}

// load parses <name>.json and defs.json from fsys.
func load(fsys fs.FS, name string) (root, defs *node, err error) {
	known := false
	for _, n := range Names {
		known = known || n == name
	}
	if !known {
		return nil, nil, fmt.Errorf("unknown schema %q (valid: %s)", name, strings.Join(Names, ", "))
	}
	root, err = parseFile(fsys, name+".json")
	if err != nil {
		return nil, nil, err
	}
	defs, err = parseFile(fsys, "defs.json")
	if err != nil {
		return nil, nil, err
	}
	if root.kind != kindObject || defs.kind != kindObject {
		return nil, nil, fmt.Errorf("schema %s: %s.json and defs.json must hold an object", name, name)
	}
	return root, defs, nil
}

func parseFile(fsys fs.FS, file string) (*node, error) {
	b, err := fs.ReadFile(fsys, file)
	if err != nil {
		return nil, err
	}
	n, err := parse(b)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", file, err)
	}
	return n, nil
}

// reachableDefs returns the definitions root reaches, directly or through other definitions.
func reachableDefs(root, defs *node) (map[string]bool, error) {
	reached := map[string]bool{}
	queue := []*node{root}
	for len(queue) > 0 {
		n := queue[0]
		queue = queue[1:]
		var refs []string
		if err := collectRefs(n, &refs); err != nil {
			return nil, err
		}
		for _, r := range refs {
			if reached[r] {
				continue
			}
			def := defs.get(r)
			if def == nil {
				return nil, fmt.Errorf("$ref %q: no definition %q in defs.json", defsPrefix+r, r)
			}
			reached[r] = true
			queue = append(queue, def)
		}
	}
	return reached, nil
}

func collectRefs(n *node, into *[]string) error {
	switch n.kind {
	case kindObject:
		for i, k := range n.keys {
			v := n.vals[i]
			if k == "$ref" && v.kind == kindScalar {
				s, ok := v.scalar.(string)
				if !ok || !strings.HasPrefix(s, defsPrefix) {
					return fmt.Errorf("$ref %v: only %q<name> is supported", v.scalar, defsPrefix)
				}
				*into = append(*into, strings.TrimPrefix(s, defsPrefix))
				continue
			}
			if err := collectRefs(v, into); err != nil {
				return err
			}
		}
	case kindArray:
		for _, v := range n.items {
			if err := collectRefs(v, into); err != nil {
				return err
			}
		}
	}
	return nil
}

type nodeKind int

const (
	kindScalar nodeKind = iota
	kindObject
	kindArray
)

// node is a JSON value that keeps the key order of objects, which a Go map loses.
type node struct {
	kind   nodeKind
	scalar any // string, json.Number, bool or nil
	keys   []string
	vals   []*node
	items  []*node
}

func (n *node) get(key string) *node {
	for i, k := range n.keys {
		if k == key {
			return n.vals[i]
		}
	}
	return nil
}

func (n *node) set(key string, v *node) {
	for i, k := range n.keys {
		if k == key {
			n.vals[i] = v
			return
		}
	}
	n.keys = append(n.keys, key)
	n.vals = append(n.vals, v)
}

// str returns the string value of key, or "".
func (n *node) str(key string) string {
	if v := n.get(key); v != nil && v.kind == kindScalar {
		if s, ok := v.scalar.(string); ok {
			return s
		}
	}
	return ""
}

func parse(b []byte) (*node, error) {
	dec := json.NewDecoder(bytes.NewReader(b))
	dec.UseNumber()
	n, err := parseValue(dec)
	if err != nil {
		return nil, err
	}
	if _, err := dec.Token(); err != io.EOF {
		return nil, errors.New("trailing data after the JSON value")
	}
	return n, nil
}

func parseValue(dec *json.Decoder) (*node, error) {
	tok, err := dec.Token()
	if err != nil {
		return nil, err
	}
	switch tok {
	case json.Delim('{'):
		n := &node{kind: kindObject}
		for dec.More() {
			kt, err := dec.Token()
			if err != nil {
				return nil, err
			}
			k := kt.(string)
			if n.get(k) != nil {
				return nil, fmt.Errorf("duplicate key %q", k)
			}
			v, err := parseValue(dec)
			if err != nil {
				return nil, err
			}
			n.set(k, v)
		}
		_, err := dec.Token() // '}'
		return n, err
	case json.Delim('['):
		n := &node{kind: kindArray, items: []*node{}}
		for dec.More() {
			v, err := parseValue(dec)
			if err != nil {
				return nil, err
			}
			n.items = append(n.items, v)
		}
		_, err := dec.Token() // ']'
		return n, err
	}
	return &node{kind: kindScalar, scalar: tok}, nil
}

func (n *node) write(w *bytes.Buffer, indent string) error {
	switch n.kind {
	case kindObject:
		if len(n.keys) == 0 {
			w.WriteString("{}")
			return nil
		}
		w.WriteString("{\n")
		inner := indent + "  "
		for i, k := range n.keys {
			w.WriteString(inner)
			if err := writeScalar(w, k); err != nil {
				return err
			}
			w.WriteString(": ")
			if err := n.vals[i].write(w, inner); err != nil {
				return err
			}
			if i < len(n.keys)-1 {
				w.WriteByte(',')
			}
			w.WriteByte('\n')
		}
		w.WriteString(indent + "}")
	case kindArray:
		if len(n.items) == 0 {
			w.WriteString("[]")
			return nil
		}
		w.WriteString("[\n")
		inner := indent + "  "
		for i, v := range n.items {
			w.WriteString(inner)
			if err := v.write(w, inner); err != nil {
				return err
			}
			if i < len(n.items)-1 {
				w.WriteByte(',')
			}
			w.WriteByte('\n')
		}
		w.WriteString(indent + "]")
	default:
		return writeScalar(w, n.scalar)
	}
	return nil
}

// writeScalar encodes v without HTML escaping, so descriptions keep their <, > and &.
func writeScalar(w *bytes.Buffer, v any) error {
	var b bytes.Buffer
	enc := json.NewEncoder(&b)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(v); err != nil {
		return err
	}
	w.Write(bytes.TrimSuffix(b.Bytes(), []byte("\n")))
	return nil
}
