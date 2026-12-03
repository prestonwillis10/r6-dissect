// Command schemagen writes the bundled schemas to docs/schema/ and the generated tables of
// docs/output-reference.md. Run it through go generate ./schema/.
package main

import (
	"flag"
	"fmt"
	"os"
	"path/filepath"

	"github.com/redraskal/r6-dissect/schema"
)

func main() {
	root := flag.String("root", ".", "the repository root")
	flag.Parse()
	if err := run(*root); err != nil {
		fmt.Fprintln(os.Stderr, "schemagen:", err)
		os.Exit(1)
	}
}

func run(root string) error {
	pagePath := filepath.Join(root, "docs", "output-reference.md")
	page, err := os.ReadFile(pagePath)
	if err != nil {
		return err
	}
	for _, name := range schema.Names {
		b, err := schema.Bundle(name)
		if err != nil {
			return err
		}
		if err := os.WriteFile(filepath.Join(root, "docs", "schema", name+".schema.json"), b, 0o644); err != nil {
			return err
		}
		ref, err := schema.Reference(name)
		if err != nil {
			return err
		}
		if page, err = schema.Splice(page, name, ref); err != nil {
			return fmt.Errorf("%s: %w", pagePath, err)
		}
	}
	return os.WriteFile(pagePath, page, 0o644)
}
