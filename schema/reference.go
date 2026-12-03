package schema

import (
	"bytes"
	"fmt"
	"io/fs"
	"strings"
)

// Reference returns the field reference of the schema called name as Markdown: one "### "
// section per object, the top level first, then each nested object in the order it is first
// referenced. A section is a table of the object's properties in schema order. An object reached
// from several properties (one $defs entry) gets one section, named after the first of them.
func Reference(name string) ([]byte, error) {
	sub, err := fs.Sub(srcFS, "src")
	if err != nil {
		return nil, err
	}
	return referenceFrom(sub, name)
}

func referenceFrom(fsys fs.FS, name string) ([]byte, error) {
	b, err := bundleFrom(fsys, name)
	if err != nil {
		return nil, err
	}
	doc, err := parse(b)
	if err != nil {
		return nil, err
	}
	w := &refWriter{doc: doc, name: name, slugs: map[*node]string{}, used: map[string]bool{}}
	w.queue = []refSection{{heading: name + " (top level)", schema: doc, root: true}}
	var out bytes.Buffer
	for i := 0; i < len(w.queue); i++ {
		if i > 0 {
			out.WriteByte('\n')
		}
		if err := w.section(&out, w.queue[i]); err != nil {
			return nil, err
		}
	}
	return out.Bytes(), nil
}

type refSection struct {
	heading string
	path    string
	schema  *node
	root    bool
}

type refWriter struct {
	doc   *node
	name  string
	queue []refSection
	slugs map[*node]string // object schema -> anchor of its section
	used  map[string]bool
}

// resolve returns n followed by the definitions its "$ref" chain points to.
func (w *refWriter) resolve(n *node) ([]*node, error) {
	out := []*node{n}
	for depth := 0; ; depth++ {
		ref := n.str("$ref")
		if ref == "" {
			return out, nil
		}
		defs := w.doc.get("$defs")
		if depth > 32 || defs == nil || defs.get(strings.TrimPrefix(ref, defsPrefix)) == nil {
			return nil, fmt.Errorf("schema %s: cannot resolve $ref %q", w.name, ref)
		}
		n = defs.get(strings.TrimPrefix(ref, defsPrefix))
		out = append(out, n)
	}
}

// first returns the first value of key along a resolved chain.
func first(chain []*node, key string) *node {
	for _, n := range chain {
		if v := n.get(key); v != nil {
			return v
		}
	}
	return nil
}

func (w *refWriter) section(out *bytes.Buffer, s refSection) error {
	chain, err := w.resolve(s.schema)
	if err != nil {
		return err
	}
	fmt.Fprintf(out, "### %s\n\n", s.heading)
	// a nested section's own property description is in its parent's row; print only the
	// descriptions of the definitions it refers to
	intro := chain
	if !s.root {
		intro = chain[1:]
	}
	for _, n := range intro {
		if d := n.str("description"); d != "" {
			out.WriteString(d + "\n\n")
		}
	}
	props := first(chain, "properties")
	if props == nil || len(props.keys) == 0 {
		return fmt.Errorf("schema %s: %s has no properties", w.name, s.heading)
	}
	out.WriteString("| Field | Type | Description |\n|---|---|---|\n")
	for i, key := range props.keys {
		path := key
		if s.path != "" {
			path = s.path + "." + key
		}
		typ, err := w.typeCell(props.vals[i], path)
		if err != nil {
			return err
		}
		pchain, err := w.resolve(props.vals[i])
		if err != nil {
			return err
		}
		desc := ""
		if d := first(pchain, "description"); d != nil {
			desc, _ = d.scalar.(string)
		}
		fmt.Fprintf(out, "| `%s` | %s | %s |\n", cell(key), typ, cell(desc))
	}
	return nil
}

// typeCell returns the Type column for the schema n at path, queueing a section for an object.
func (w *refWriter) typeCell(n *node, path string) (string, error) {
	chain, err := w.resolve(n)
	if err != nil {
		return "", err
	}
	typ := ""
	if t := first(chain, "type"); t != nil {
		typ, _ = t.scalar.(string)
	}
	switch typ {
	case "array":
		items := first(chain, "items")
		if items == nil {
			return "array", nil
		}
		inner, err := w.typeCell(items, path+"[]")
		return "array of " + inner, err
	case "object":
		if p := first(chain, "properties"); p == nil || len(p.keys) == 0 {
			return "object", nil
		}
		obj := chain[len(chain)-1]
		slug, ok := w.slugs[obj]
		if !ok {
			heading := w.name + "." + path
			slug = anchor(heading)
			if w.used[slug] {
				return "", fmt.Errorf("schema %s: two sections share the anchor %q", w.name, slug)
			}
			w.used[slug] = true
			w.slugs[obj] = slug
			w.queue = append(w.queue, refSection{heading: heading, path: path, schema: n})
		}
		return "[object](#" + slug + ")", nil
	case "":
		return "any", nil
	}
	return typ, nil
}

// anchor is the id GitHub gives a heading: lower case, letters, digits, '-' and '_' kept, spaces
// turned into '-', everything else dropped.
func anchor(heading string) string {
	var sb strings.Builder
	for _, r := range strings.ToLower(heading) {
		switch {
		case r >= 'a' && r <= 'z', r >= '0' && r <= '9', r == '-', r == '_':
			sb.WriteRune(r)
		case r == ' ':
			sb.WriteByte('-')
		}
	}
	return sb.String()
}

// cell escapes text for a Markdown table cell.
func cell(s string) string {
	return strings.NewReplacer("|", `\|`, "\n", "<br>").Replace(s)
}

// Splice replaces the text between the lines <!-- BEGIN GENERATED: name --> and
// <!-- END GENERATED: name --> of page with generated. Each marker must occur once, begin first.
func Splice(page []byte, name string, generated []byte) ([]byte, error) {
	begin := []byte("<!-- BEGIN GENERATED: " + name + " -->")
	end := []byte("<!-- END GENERATED: " + name + " -->")
	if bytes.Count(page, begin) != 1 || bytes.Count(page, end) != 1 {
		return nil, fmt.Errorf("want one %s and one %s marker", begin, end)
	}
	start := bytes.Index(page, begin) + len(begin)
	if start < len(page) && page[start] == '\n' {
		start++
	}
	stop := bytes.Index(page, end)
	if stop < start {
		return nil, fmt.Errorf("%s comes before %s", end, begin)
	}
	out := make([]byte, 0, len(page)+len(generated))
	out = append(out, page[:start]...)
	out = append(out, generated...)
	return append(out, page[stop:]...), nil
}
