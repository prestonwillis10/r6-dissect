package main

import (
	"fmt"
	"io"
	"slices"

	"github.com/redraskal/r6-dissect/schema"
)

// printSchema writes the JSON Schema called name to stdout and returns the exit code. It fails,
// with one line on stderr and nothing on stdout, for an unknown name or when an input path was
// also given (extraArgs > 0).
func printSchema(stdout, stderr io.Writer, name string, extraArgs int) int {
	if extraArgs > 0 {
		fmt.Fprintln(stderr, "--schema takes no input")
		return 1
	}
	if !slices.Contains(schema.Names, name) {
		fmt.Fprintf(stderr, "unknown schema %q: want round, match or timeline\n", name)
		return 1
	}
	b, err := schema.Bundle(name)
	if err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}
	if _, err := stdout.Write(b); err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}
	return 0
}
