// Package schema bundles the hand-written JSON Schema sources in src/ into the self-contained
// files published in docs/schema/, and renders the field tables of docs/output-reference.md from
// them. Tests in dissect/test keep the schemas in step with the parser's output.
package schema

//go:generate go run ./cmd/schemagen -root ..
