# Discoverability 01: Output Contract (JSON Schema) Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Publish a JSON Schema for the round, match and timeline output that `go test` keeps in step with the parser, print it from the CLI, and generate the field reference from it.

**Architecture:** Schema sources are hand-written once in `schema/src/` and bundled by a small Go package into three self-contained files under `docs/schema/`. Tests in `dissect/test` parse the committed fixtures and check the real output against the schemas in both directions. The CLI and the reference page read the same bundles.

**Tech Stack:** Go 1.26, JSON Schema draft 2020-12, `github.com/santhosh-tekuri/jsonschema` (test-only; take the current major from `go list -m -versions`).

**Spec:** `/home/prest/projects/R6Stats/docs/superpowers/specs/2026-12-02-r6-dissect-discoverability-design.md` (sections 6.3 and 7). Series: 00 settings, **01 contract**, 02 README and moved docs, 03 new docs pages, 04 release and Docker.

## Global Constraints

- Repo is `prestonwillis10/r6-dissect`. Work in a fresh worktree cut from `origin/main`; the clone at `~/projects/R6Stats/r6-dissect` is stale and shared with other sessions.
- `gh` resolves this clone to upstream by default: pass `-R prestonwillis10/r6-dissect`. Never open a PR on `redraskal/r6-dissect`.
- Go is at `~/.local/go/bin` (not on PATH by default).
- The module path stays `github.com/redraskal/r6-dissect`.
- **No change to the parser's JSON output.** No golden `.rec.json` file changes in this plan.
- No new workflow file. Every check runs in `go test ./...`.
- Schema descriptions that come from the README tables are copied **verbatim** (README at `origin/main`, sections "Player fields", "Stats fields", "Match feedback fields", "Round warnings", "Timeline").
- **Evidence rule:** a description says "since <season>" only when the code gates the field on a version or the README text says so. Otherwise it names the tested seasons it was seen in (fixtures: Y8S1, Y8S2, Y9S1, Y11S2, Y11S3; plus `R6_DISSECT_CORPUS` when set). A field whose meaning is not established says so. Nothing is guessed.
- Published schemas are open: no `additionalProperties: false`, no closed `enum` on operator, map, game mode, match type or event names.
- Before the PR, run the local CI list in `CONTRIBUTING.md`. Do not run `-race` on `dissect/test` alongside another heavy job (16 GB machine).
- Commit label `docs(...)` only for a commit that touches no code path.
- One PR into `main`, merge commit.

## Review Focus

1. **64-bit ids.** `players[].id`, `recordingPlayerID`, `weaponID` and loadout ids are `uint64`; fixtures hold values above 2^63. They must validate as `integer`, and their descriptions must say JavaScript's `JSON.parse` rounds them. Test in Task 2.
2. **An operator newer than the operator table** (`Y11S2/custom_solid_snake.rec`, name taken from `roleName`). It must validate: names are documented, not enumerated. Test in Task 2.
3. **Fields the parser omits.** A team in an abandoned round has no `winCondition` or `role`; many fields are `omitempty`. No `required` list may name an `omitempty` field. Test in Task 2.
4. **A round with nothing in it.** `matchFeedback` is `[]`, never `null`; a match with a skipped round has `skippedRounds`; a legacy round with the timeline on has `timelineError`. Each must be in the tested output set. Test in Task 2.
5. **`--schema` misuse.** An unknown name, or `--schema` given with an input path, prints one line to stderr, nothing to stdout, and exits 1. Test in Task 4.

---

### Task 0: Agent baseline

**Files:** none committed. Record the result in the PR description.

- [ ] **Step 1: Compute the reference answer.** For `dissect/test/data/replays/valid/Y11S3/custom_fortress_plant.rec`, print from Go (a throwaway test, not committed) each `PlayerStats()` row's `Username`, `Kills`, `Died`, and `r.OpeningKill()`'s `Username` and `Target`.
- [ ] **Step 2: Build a binary** from `origin/main`: `go build -o /tmp/baseline/r6-dissect .`
- [ ] **Step 3: Run three fresh general-purpose subagents**, each with only this prompt: the repo URL `https://github.com/prestonwillis10/r6-dissect`, the fixture path, `r6-dissect` on PATH, and "Write a script in Python or JavaScript that prints, for this round, each player's kills and whether they died, and the opening kill (killer and victim). Run it once and report its output and every file you opened."
- [ ] **Step 4: Record** per run: output equals the reference on first execution (yes/no); any `.go` file opened (yes/no).

### Task 1: Schema bundler

**Files:**
- Create: `schema/doc.go`, `schema/bundle.go`, `schema/bundle_test.go`
- Create: `schema/src/defs.json`, `schema/src/round.json`, `schema/src/match.json`, `schema/src/timeline.json` (minimal placeholders here; content comes in Tasks 2 and 3)

**Interfaces:**
- Produces:
  - `const BaseURL = "https://raw.githubusercontent.com/prestonwillis10/r6-dissect/main/docs/schema/"`
  - `var Names = []string{"round", "match", "timeline"}`
  - `func Bundle(name string) ([]byte, error)`: reads the embedded `src/<name>.json` and `src/defs.json`; returns one JSON document with, in this order, `$schema` (`https://json-schema.org/draft/2020-12/schema`), `$id` (`BaseURL + name + ".schema.json"`), the fragment's own keys in source order, then `$defs` holding only the definitions reachable from the fragment through `"$ref": "#/$defs/<x>"`, in `defs.json` order. Two-space indent, trailing newline. Unknown name returns an error naming the valid names.
- `src/defs.json` is one object mapping definition name to schema. `src/<name>.json` is a root fragment.

- [ ] **Step 1: Write failing tests** in `schema/bundle_test.go`, using a test-only source set passed through an unexported `bundleFrom(fsys fs.FS, name string)` that `Bundle` wraps:
  - `TestBundle_HeaderKeys`: `$schema` and `$id` have the exact values above and are the first two keys.
  - `TestBundle_OnlyReachableDefs`: a def referenced only by an unreferenced def is absent; a def referenced two levels deep is present.
  - `TestBundle_PreservesPropertyOrder`: source `properties` in order `zeta, alpha, mid` come out in that order (compare byte offsets).
  - `TestBundle_UnknownName`: error text contains `round, match, timeline`.
  - `TestBundle_DanglingRef`: a `$ref` to a missing def is an error naming it.
- [ ] **Step 2: Run** `go test ./schema/` — expect FAIL (undefined).
- [ ] **Step 3: Implement.** `encoding/json` maps lose key order, so decode with `json.Decoder` tokens into an ordered tree and write it back; keep it in `bundle.go`.
- [ ] **Step 4: Run** `go test ./schema/` — expect PASS.
- [ ] **Step 5: Commit** `feat(schema): bundler for self-contained JSON Schema files`.

### Task 2: Round and match schemas with sync tests

**Files:**
- Create: `dissect/test/schema_test.go`
- Modify: `schema/src/defs.json`, `schema/src/round.json`, `schema/src/match.json`
- Create: `docs/schema/round.schema.json`, `docs/schema/match.schema.json` (written from `schema.Bundle`)
- Modify: `go.mod`, `go.sum` (validator, test-only)

**Interfaces:**
- Consumes: `schema.Bundle`, `schema.Names`.
- Produces (test helpers, same package as the existing `dissect/test` helpers `readFixture`, `matchFolder`, `timelineFixtures`, `readWithTimeline`):
  - `type schemaOutput struct{ name, kind string; json []byte }` where `kind` is `round`, `match` or `timeline`.
  - `func schemaOutputs(t *testing.T) []schemaOutput`: the tested output set, built once. It holds: `Reader.Output()` of every `.rec` under `data/replays/valid/`, with the timeline off and again with it on (legacy fixtures then carry `timelineError`); a round with a listener failure, built the way `lastByteFailure` in the root `main_test.go` does it (so `warnings` is present); `MatchReader.Data()` for a folder of `Y11S2/custom_early_plant.rec` + `Y11S2/custom_solid_snake.rec`; the same folder with an empty `R03.rec` (so `skippedRounds` is present); and, for Task 3, every timeline `readWithTimeline` returns.
  - `func outputPaths(v any, prefix string, into map[string]bool)`: key paths of decoded JSON, arrays written as `[]`, e.g. `players[].operator.name`.
  - `func schemaPaths(t *testing.T, name string) map[string]bool`: the same notation, from the bundled schema, following `properties`, `items` and `$ref`.
- Definition names in `defs.json` that later tasks use: `round` (the whole round output; the header fields are its own properties, as `RoundOutput` embeds `Header`), `team`, `player`, `loadout`, `namedId` (the `{name, id}` object the five enum types marshal to), `matchFeedbackEvent`, `roundStats`, `clutchDetail`, `matchStats`, `skippedRound`, `readWarning`, `timelineError`, `timelineCoverage`.

- [ ] **Step 1: Write failing tests** in `dissect/test/schema_test.go`:
  - `TestSchema_OutputsValidate`: every `schemaOutputs` entry of kind `round` and `match` validates against its bundled schema. Decode with `UseNumber` so 64-bit ids are not rounded before validation.
  - `TestSchema_NoUndeclaredOutput`: every path from `outputPaths` over the set is in `schemaPaths`.
  - `TestSchema_NoDeadProperties`: every `schemaPaths` entry appears in `outputPaths` over the set, or is a key of `var schemaOnly = map[string]string{}` (path to reason). The map starts empty.
  - `TestSchema_RequiredNeverOmitempty`: reflect over `dissect.RoundOutput`, `dissect.Timeline` and the struct types they reach; for each field whose JSON tag has `omitempty`, find the schema object at the field's parent JSON path and assert its `required` list does not name the field.
  - `TestSchema_BigIDsValidate`: the set contains a `players[].id` above `math.MaxInt64` (assert that first, so the test cannot pass vacuously) and it validates.
  - `TestSchema_UnknownOperatorValidates`: `Y11S2/custom_solid_snake.rec` output has an operator name absent from the names the schema's description lists, and validates.
  - `TestSchema_EveryPropertyDescribed`: every property in the round and match bundles has a non-empty `description`.
  - `TestSchema_PublishedUpToDate`: `../../docs/schema/<name>.schema.json` equals `schema.Bundle(name)` byte for byte, for `round` and `match`.
- [ ] **Step 2: Run** `go test ./dissect/test -run TestSchema -count=1` — expect FAIL.
- [ ] **Step 3: Write the schema content** in `schema/src/` until the tests pass. Types follow the Go fields in `dissect/header.go`, `feedback.go`, `stats.go`, `loadout.go`, `warning.go`, `match.go`, `round_output.go` and the custom `MarshalJSON` methods (five enum types marshal to `{name, id}`; `Player` and `MatchUpdate` override only the operator name). Root `title`s: `r6-dissect round output`, `r6-dissect match output`. Descriptions follow the verbatim and evidence rules above. For each README table row, the row's description cell is the start of the property's description, unchanged; evidence text may follow it.
- [ ] **Step 4: Write the published files**: a tiny `go run` of `schema.Bundle` for now (Task 5 adds the generator command), into `docs/schema/`.
- [ ] **Step 5: Run** `go test ./dissect/test -run TestSchema -count=1` — expect PASS. Then `go mod tidy -diff` — expect no output.
- [ ] **Step 6: Commit** `feat(schema): round and match schemas, tied to fixture output by tests`.

### Task 3: Timeline schema

**Files:**
- Modify: `schema/src/defs.json`, `schema/src/timeline.json`, `dissect/test/schema_test.go`
- Create: `docs/schema/timeline.schema.json`

**Interfaces:**
- Consumes: `schemaOutputs` (kind `timeline`), `schemaPaths`, `outputPaths`.
- Produces: defs `timelineClock`, `timelinePhase`, `timelineEntity`, `timelineEvent`, `timelineReinforcements`, `timelineReinforcement`. Root `title`: `r6-dissect round timeline (version 1)`.

- [ ] **Step 1: Extend the tests** so `TestSchema_OutputsValidate`, `NoUndeclaredOutput`, `NoDeadProperties`, `EveryPropertyDescribed` and `PublishedUpToDate` cover `timeline`. `events[].data` is a free map in Go: its keys seen in the output set are declared too, each with the event types it appears on.
- [ ] **Step 2: Run** — expect FAIL on timeline paths.
- [ ] **Step 3: Write the timeline schema.** Declare only what the fixtures emit: if `positions` is never set by `buildTimeline`, leave it undeclared (the schema is open) and do not add it to `schemaOnly`. Timeline text from the README's "Timeline" section is verbatim.
- [ ] **Step 4: Run** `go test ./dissect/test -run TestSchema -count=1` — expect PASS.
- [ ] **Step 5: Commit** `feat(schema): timeline schema`.

### Task 4: `--schema` and the `--version` URL

**Files:**
- Modify: `main.go` (flag list near line 78; version block near line 94)
- Create: `schema_cmd.go`
- Test: `main_test.go`

**Interfaces:**
- Consumes: `schema.Bundle`, `schema.Names`.
- Produces: `func printSchema(stdout, stderr io.Writer, name string, extraArgs int) int`. Flag: `pflag.String("schema", "", "prints the JSON Schema of an output: round, match or timeline")`.

- [ ] **Step 1: Write failing tests** in `main_test.go`:
  - `TestPrintSchema_KnownNames`: for each of `round`, `match`, `timeline`, returns 0, stderr empty, stdout equals `docs/schema/<name>.schema.json`.
  - `TestPrintSchema_UnknownName`: `printSchema(…, "rounds", 0)` returns 1, stdout empty, stderr is `unknown schema "rounds": want round, match or timeline` plus newline.
  - `TestPrintSchema_WithInput`: `extraArgs` 1 returns 1, stdout empty, stderr `--schema takes no input` plus newline.
- [ ] **Step 2: Run** `go test . -run TestPrintSchema` — expect FAIL.
- [ ] **Step 3: Implement** `printSchema`, and call it in `setup()` right after the version block: when the flag is set, `os.Exit(printSchema(os.Stdout, os.Stderr, name, len(pflag.Args())))`, before any input is opened.
- [ ] **Step 4: Change the version URL** in `main.go` to `https://github.com/prestonwillis10/r6-dissect`. Verify: `grep -n 'redraskal/r6-dissect' main.go` shows import lines only.
- [ ] **Step 5: Run** `go test . -count=1` — expect PASS. Run `go run . --schema round | head -3` — expect the `$schema` and `$id` lines.
- [ ] **Step 6: Commit** `feat(cli): --schema prints the output schemas; --version names this fork`.

### Task 5: Generator command and the field reference

**Files:**
- Create: `schema/reference.go`, `schema/reference_test.go`, `schema/cmd/schemagen/main.go`
- Create: `docs/output-reference.md`
- Modify: `schema/doc.go` (the `go:generate` line), `dissect/test/schema_test.go` (drop the Task 2 one-off writer if it was committed)

**Interfaces:**
- Produces:
  - `func Reference(name string) ([]byte, error)`: Markdown for one schema. One `### <path>` section per object, root first, then nested objects in first-reference order; each section is a table `| Field | Type | Description |` with rows in property order. `Type` is the JSON type, with `array of <type>` and a link to the nested section for objects. In cells, `|` becomes `\|` and a newline becomes `<br>`.
  - `func Splice(page []byte, name string, generated []byte) ([]byte, error)`: replaces the text between `<!-- BEGIN GENERATED: <name> -->` and `<!-- END GENERATED: <name> -->`; error if either marker is missing or they are out of order.
  - `schemagen -root <repo root>`: writes the three `docs/schema/*.schema.json` files and splices the three blocks of `docs/output-reference.md`.
  - `schema/doc.go`: `//go:generate go run ./cmd/schemagen -root ..`

- [ ] **Step 1: Write failing tests** in `schema/reference_test.go`:
  - `TestReference_RowsInPropertyOrder`, `TestReference_EscapesPipesAndNewlines`, `TestReference_NestedObjectGetsSection` on a small test source set.
  - `TestSplice_ReplacesOnlyBetweenMarkers` (text outside is byte-identical), `TestSplice_MissingMarker`.
  - `TestReferencePageUpToDate`: `../docs/output-reference.md` equals itself after splicing fresh `Reference` output for all three names.
- [ ] **Step 2: Run** `go test ./schema/` — expect FAIL.
- [ ] **Step 3: Implement** `Reference`, `Splice` and the command.
- [ ] **Step 4: Create `docs/output-reference.md`**: first line `# Every field of the r6-dissect round and match JSON`, then one summary sentence, then `## Round`, `## Match`, `## Timeline`, each holding its marker pair. Run `go generate ./schema/`.
- [ ] **Step 5: Run** `go test ./... -count=1` — expect PASS. Run `go generate ./schema/ && git diff --exit-code` — expect no diff.
- [ ] **Step 6: Commit** `feat(schema): generated field reference page`.

### Finish

- [ ] Run the full local CI list from `CONTRIBUTING.md`.
- [ ] Open the PR into `main` with `-R prestonwillis10/r6-dissect`. The description carries the Task 0 baseline table and states: no output change, no golden file change, one test-only dependency.
