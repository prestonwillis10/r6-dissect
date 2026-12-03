# Discoverability 02: README, Moved Docs and Agent Entry Point Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Turn the README into a short landing page, move its reference material verbatim into `docs/`, add `AGENTS.md`, and make every code sample a tested file.

**Architecture:** Reference text leaves the README unchanged in wording and lands in `docs/` pages or (already, in plan 01) schema descriptions. Samples live under `examples/`, are run by a Go test against a fixture, and docs carry copies that a second test compares with the files. A docs lint test enforces the site-ready rules so a docs site can be switched on later without rewriting.

**Tech Stack:** Go 1.26 tests; Python 3 and Node (samples only, standard library only).

**Spec:** `/home/prest/projects/R6Stats/docs/superpowers/specs/2026-12-02-r6-dissect-discoverability-design.md` (sections 6.2, 6.4, 6.5, 7). Depends on plan 01 being merged. Series: 00, 01, **02**, 03, 04.

## Global Constraints

- Repo `prestonwillis10/r6-dissect`; fresh worktree from `origin/main`; `gh -R prestonwillis10/r6-dissect`; Go at `~/.local/go/bin`; module path unchanged; no parser output change; no new workflow file.
- **Verbatim rule.** Text moved out of the README is not reworded. Allowed: changing a heading's level or title, fixing a link target, adding a new sentence. Not allowed: editing a moved sentence or table cell.
- **Site-ready rules** for every user page (`docs/*.md`, `docs/guides/*.md`): first line is one `# ` title; the next paragraph is a single-sentence summary; links to other repo files are relative; no `{{` or `{%` anywhere.
- **Sample rule.** Program code and JSON output shown in `README.md`, `AGENTS.md` or a user page is a copy of a file under `examples/`, marked on the line before the fence with `<!-- sample: <path> -->` or `<!-- sample: <path> lines A-B -->`. Shell command lines are exempt; each one is run by hand in plan 04's newcomer test.
- User pages exclude `docs/runs/`, `docs/superpowers/`, `docs/research/`. Those directories are not moved or edited.
- Upstream links are repointed to this fork, except credit links. `FUNDING.yml` is untouched.
- No claim of `pip install`, npm or Docker in this plan. Python and Node are shown calling the binary as a subprocess.
- Before the PR, run the local CI list in `CONTRIBUTING.md`. Commit label `docs(...)` only for commits touching no code path. One PR into `main`, merge commit.

## Review Focus

1. **A moved sentence quietly changed.** The reader expects the reviewed semantics; Task 1's move check must fail on a single changed word.
2. **A sample that works only on the author's machine.** A replay path with spaces, or `r6-dissect` not on PATH and `R6_DISSECT_BIN` unset: the sample prints one clear line to stderr and exits non-zero. Test in Task 2.
3. **A round with no kills.** Samples print `opening kill: none` and do not crash. Test in Task 2 with `Y11S3/custom_clubhouse_short.rec` if it has no kill, otherwise with a synthesized JSON input through a `--json <file>` path.
4. **A broken relative link** after the move (`CONTRIBUTING.md` → `README.md#tests`, README → docs). Test in Task 4.
5. **A README claim with no backing**, such as a season in the "What you get" table. Every season in that table must appear in a schema description or a moved page. Reviewed by hand in Task 3, listed in the PR.

---

### Task 1: Move the reference sections out of the README

**Files:**
- Create: `docs/timeline.md`, `docs/dissect-lab.md`, `docs/development.md`, `docs/guides/go.md`, `docs/guides/ffi.md`
- Modify: `docs/output-reference.md` (hand-written prose outside the generated markers), `docs/wire-coverage.md` (only if it lacks the title-plus-summary opening), `CONTRIBUTING.md` (the `README.md#tests` link → `docs/development.md#tests`), `dissect/warning.go` (the comment citing the README's "Round warnings" → `docs/output-reference.md`)
- Not yet: `README.md` itself is rewritten in Task 3.

**Where each README section goes** (README at `origin/main`):

| README section | Destination | Title line |
|---|---|---|
| Paragraphs under "CLI Usage" after the example JSON (`matchFeedback` is always an array; loadouts; Y9S4+ no-result rounds; skipped round files) | `docs/output-reference.md`, section `## Notes` | (existing) |
| The notes paragraph after "Match feedback fields" (defuser attribution, scoreboard correction, downs and revives) and all of "Round warnings" | `docs/output-reference.md`, sections `## How events are attributed`, `## Round warnings` | (existing) |
| "Player fields", "Stats fields", "Match feedback fields" tables | already in schema descriptions (plan 01); the tables are dropped | — |
| "Timeline" incl. "timelineError" | `docs/timeline.md` | `# The r6-dissect round timeline sidecar` |
| "Importing a .rec file" | `docs/guides/go.md` | `# Use r6-dissect as a Go library` |
| "Shared Library (FFI)" | `docs/guides/ffi.md` | `# Call the r6-dissect shared library from any language` |
| "Research CLI (`dissect-lab`)" | `docs/dissect-lab.md` | `# dissect-lab, the .rec research CLI` |
| "Updating Operator Data", "Tests", "Acceptance on real replays" | `docs/development.md` | `# Developing r6-dissect: tests and operator data` |

- [ ] **Step 1: Write the move check** as a throwaway script (not committed): take the README at the merge base; for every non-empty line outside code fences in the moved sections, assert it appears as an exact line in one destination page; for every description cell of the three field tables, assert it is a prefix of exactly one schema `description` in `schema/src/`. Print each miss.
- [ ] **Step 2: Run it** — expect every line reported missing.
- [ ] **Step 3: Create the pages.** Each opens with its title and one new summary sentence, then the moved text. In `docs/guides/go.md`, add after the moved example a new section `## Using this fork from your own module` with the commands `go mod edit -replace github.com/redraskal/r6-dissect=github.com/prestonwillis10/r6-dissect@main` and `go mod tidy`, and one sentence saying why: the fork keeps upstream's module path. In `docs/guides/ffi.md`, add one sentence: the shared library is built for Linux (amd64, arm64) and Windows (amd64); there is no macOS build.
- [ ] **Step 4: Verify the `replace` commands** in a temp module outside the repo: `go mod init example.com/try`, a `main.go` importing `github.com/redraskal/r6-dissect/dissect`, the two commands, `go build`. Expect success, and `go list -m github.com/redraskal/r6-dissect` showing the `=> github.com/prestonwillis10/r6-dissect` replacement.
- [ ] **Step 5: Fix the two inbound links** (`CONTRIBUTING.md`, `dissect/warning.go`).
- [ ] **Step 6: Run the move check** — expect zero misses. Paste its output in the PR description.
- [ ] **Step 7: Run** `go generate ./schema/ && git diff --exit-code docs/schema` and `go test ./schema/ -count=1` — expect no diff and PASS (the reference page's generated blocks are intact).
- [ ] **Step 8: Commit** `docs: move README reference sections into docs/ verbatim` (the `warning.go` comment change goes in its own commit labelled `chore(dissect): point the warnings comment at docs/`).

### Task 2: Tested samples

**Files:**
- Delete: `examples/bun.ts`, `examples/example.py`, `examples/unranked.xlsx`, `examples/unranked_R01.json`
- Create: `examples/python/players.py`, `examples/node/players.mjs`, `examples/go/players/main.go`, `examples/python/ffi.py`
- Create: `examples/expected/players.txt`, `examples/output/round.json`, `examples/output/match.json`, `examples/output/timeline.json`
- Create: `examples/examples_test.go`
- Modify: `.github/workflows/build-test.yaml` (add `R6_DISSECT_REQUIRE_RUNTIMES: "1"` to the `env` of the Test step)
- Modify: `docs/guides/go.md`, `docs/guides/ffi.md` (their code blocks become copies of tested files; see Step 6)

**Interfaces:**
- Produces, used by plans 03 and 04:
  - Sample contract: `<sample> <round.rec>`. It runs the binary named by `R6_DISSECT_BIN`, or `r6-dissect` from PATH, with the path as its one argument, and parses stdout as JSON. It prints one line per `stats[]` row, `<username>\t<kills>\t<died>` with `died` as `true`/`false`, in `stats[]` order, then `opening kill: <username> -> <target>` or `opening kill: none`. The opening kill follows `Reader.OpeningKill` in `dissect/stats.go` exactly; the Go sample calls that method, the others mirror its rule.
  - A missing binary prints `r6-dissect not found: put it on PATH or set R6_DISSECT_BIN` to stderr and exits 1.
  - Test helpers in `examples/examples_test.go`: `func buildCLI(t *testing.T) string` (builds the root package once into a temp dir, returns the path); `func requireRuntime(t *testing.T, name string)` (skips when `name` is not on PATH, or fails when `R6_DISSECT_REQUIRE_RUNTIMES=1`); `var update = flag.Bool("update", false, …)` to rewrite `examples/expected/` and `examples/output/`.
  - Fixture for all samples and outputs: `dissect/test/data/replays/valid/Y11S3/custom_fortress_plant.rec`. `examples/output/match.json` is the match output of a folder holding `Y11S2/custom_early_plant.rec` and `Y11S2/custom_solid_snake.rec`. JSON output files are indented with two spaces.

- [ ] **Step 1: Write failing tests** in `examples/examples_test.go`:
  - `TestSamples_PrintExpected`: table over the three samples (`python3 examples/python/players.py`, `node examples/node/players.mjs`, `go run ./examples/go/players`); stdout equals `examples/expected/players.txt`.
  - `TestSamples_PathWithSpaces`: the fixture copied to a temp dir named `my replays`; same expected output.
  - `TestSamples_MissingBinary`: Python and Node with `R6_DISSECT_BIN=/nonexistent` and an empty PATH; exit code 1 and the stderr line above.
  - `TestSamples_NoKill`: the round-with-no-kill case from Review Focus 3; last line is `opening kill: none`.
  - `TestOutputs_UpToDate`: the three `examples/output/*.json` files equal fresh output from the built CLI (round and match from stdout, timeline from the `--timeline` sidecar), re-indented.
  - `TestExpected_MatchesParser`: `examples/expected/players.txt` equals lines built in Go from `PlayerStats()` and `OpeningKill()` for the fixture.
- [ ] **Step 2: Run** `go test ./examples/ -count=1` — expect FAIL.
- [ ] **Step 3: Write the three samples** to the contract. Standard library only. Under 40 lines each.
- [ ] **Step 4: Generate** `examples/expected/` and `examples/output/` with `go test ./examples/ -update`, then read `players.txt` once against the fixture's known result.
- [ ] **Step 5: Run** `R6_DISSECT_REQUIRE_RUNTIMES=1 go test ./examples/ -count=1` — expect PASS.
- [ ] **Step 6: Make the two moved code samples tested files.** The verbatim rule covers prose and table cells, not code blocks.
  - `docs/guides/go.md`: the moved Go snippet is replaced by `examples/go/players/main.go` under a sample marker. The three facts its comments carried become sentences below it, in the original wording: `r.ReadPartial()` for faster reads with less data; `dissect.Ok(err)` returns true if the error only pertains to EOF; `r.Warnings` lists listeners that failed while the rest of the round was read.
  - `docs/guides/ffi.md`: the moved `ctypes` snippet becomes `examples/python/ffi.py <shared library> <round.rec or match folder>`, which prints the same lines as `players.py` for a round. Add `TestFFISample`: builds the shared library with `go build -buildmode=c-shared` into a temp dir, runs `ffi.py`, compares with `examples/expected/players.txt`. It skips when `CGO_ENABLED=0` or no C compiler is found, unless `R6_DISSECT_REQUIRE_RUNTIMES=1`. The C declarations block stays as moved.
- [ ] **Step 7: Add the env line** to `build-test.yaml`. Run `go run github.com/rhysd/actionlint/cmd/actionlint@latest` — expect no findings.
- [ ] **Step 8: Commit** `test(examples): samples run against a fixture; replace the 2023 examples`.

### Task 3: The new README

**Files:**
- Modify: `README.md` (full rewrite, about 120 lines)

**Content, in this order:**

1. `# r6-dissect: Rainbow Six Siege replay parser`
2. Two sentences: it reads Rainbow Six Siege match replay (`.rec`) files and outputs JSON or Excel; the supported season range, taken from the current README's "Supports replays from" line. Badges: latest release and license for `prestonwillis10/r6-dissect`. No pkg.go.dev badge, no CI badge, no Discord badge (it is upstream's server).
3. One line: a maintained fork of [redraskal/r6-dissect](https://github.com/redraskal/r6-dissect). (The "What this fork adds" link is added by plan 03.)
4. `## Quickstart`: download from `https://github.com/prestonwillis10/r6-dissect/releases/latest` (Linux and macOS: the `curl -L …/releases/latest/download/r6-dissect-<os>-<arch>.tar.gz | tar xz` line; Windows: the zip from the releases page), then `r6-dissect <match folder> -o match.json`. Then lines 1–N of `examples/output/round.json` under a sample marker, enough to show the header and the first event.
5. `## What you get`: a table of data categories (match info, events, round timeline, scoreboard and stats, loadouts and kill weapons, damage taken, downs and revives, timeline sidecar) with an "Availability" column. Each availability value is copied from a schema description or a moved page; list the source of each in the PR description.
6. `## What you can build`: stats sites, scrim review, tournament stats, broadcast overlays. Then `### Built with r6-dissect` with an invitation to add a project by pull request and no entries yet (plan 00 adds the first).
7. `## Use it from`: CLI; Python (sample `examples/python/players.py`); Node.js (sample `examples/node/players.mjs`); Go (link to `docs/guides/go.md`, with the `replace` line); any language through the shared library (link to `docs/guides/ffi.md`).
8. `## Documentation`: links to `docs/quickstart.md`, `docs/output-reference.md`, the three schema files and `r6-dissect --schema`, `docs/timeline.md`, `docs/development.md`, `docs/dissect-lab.md`, `AGENTS.md`.
9. `## Contributing` (unchanged sentence), the credits paragraph (unchanged), and `r6-dissect is not affiliated with or endorsed by Ubisoft. Rainbow Six Siege is a trademark of Ubisoft Entertainment.`

- [ ] **Step 1: Write the README** to that outline. Plain statements; no superlatives; the words "Rainbow Six Siege", "replay", "parser", ".rec" and "JSON" each appear in the first three lines.
- [ ] **Step 2: Check** `grep -n 'redraskal' README.md` shows only the fork line and the credits paragraph.
- [ ] **Step 3: Check length** `wc -l README.md` is between 90 and 140.
- [ ] **Step 4: Commit** `docs: README as a landing page`.

### Task 4: `AGENTS.md`, `CLAUDE.md`, the docs index, quickstart, and the docs lint

**Files:**
- Create: `AGENTS.md`, `CLAUDE.md`, `docs/README.md`, `docs/quickstart.md`
- Create: `internal/docscheck/doc.go`, `internal/docscheck/docs_test.go`

**Interfaces:**
- Produces (tests later plans must keep green):
  - `TestUserPagesAreSiteReady`: for every user page, line 1 starts with `# `; the first paragraph after it is a single line that ends with `.` and contains no other `. ` (period, space); the page contains no `{{` or `{%`; it contains no `https://github.com/prestonwillis10/r6-dissect/blob/` or `/tree/` link.
  - `TestRelativeLinksResolve`: every relative Markdown link in `README.md`, `AGENTS.md`, `CONTRIBUTING.md` and the user pages points at an existing file, and a `#fragment` matches a heading in the target.
  - `TestSampleCopiesMatchFiles`: every `<!-- sample: … -->` marker in those files is followed by a fence whose content equals the named file (or the named line range), ignoring one trailing newline; and every fenced block tagged `python`, `js`, `javascript`, `ts`, `go` or `json` in those files has a marker. One page is exempt by an explicit path list: `docs/timeline.md`, whose `jsonc` and `json` blocks are shape sketches moved verbatim in Task 1.
  - `TestIndexListsEveryUserPage`: every user page other than `docs/README.md` is linked from `docs/README.md`.

**`AGENTS.md` content** (under 150 lines): the two parts and the caveat list from spec section 6.4, including the player-identity paragraph as written there. The seasons in which `profileID` can be absent are copied from the `profileID` schema description. Build, test and lint commands are copied from `CONTRIBUTING.md`. It ends with an index of the user docs. `CLAUDE.md` is the single line `@AGENTS.md`.

**`docs/README.md`**: title `# r6-dissect documentation`, one summary sentence, `## User documentation` (every user page with a one-line description), `## Schemas`, `## Development records` (names `runs/`, `superpowers/`, `research/` and says they are working records of how the parser was built, not user documentation).

**`docs/quickstart.md`**: title `# Parse your first Rainbow Six Siege replay`; where the game writes replays (the `MatchReplay` folder inside the game's install directory, one `Match-…` folder per match, one `.rec` per round); download; one round; a whole match; the timeline flag; what to read next. State only what the repo or the operator's own install backs (Steam path known: `…/steamapps/common/Tom Clancy's Rainbow Six Siege/MatchReplay`).

- [ ] **Step 1: Write the four tests** — run `go test ./internal/docscheck/` — expect FAIL (missing index, missing markers).
- [ ] **Step 2: Write the four documents.**
- [ ] **Step 3: Run** `go test ./internal/docscheck/ ./examples/ -count=1` — expect PASS. `wc -l AGENTS.md` under 150.
- [ ] **Step 4: Commit** `docs: AGENTS.md, docs index and quickstart` and `test(docs): lint user pages, links and sample copies` (two commits; the second touches a code path).

### Task 5: Social preview image

**Files:**
- Create: `.github/social-preview.png` (1280×640), `.github/social-preview.html` (its source)

- [ ] **Step 1: Write the HTML source**: project name, the About-box sentence from spec 6.1, and eight lines of `examples/output/round.json`. Dark background, monospace JSON, no Ubisoft artwork or logos.
- [ ] **Step 2: Render** at 1280×640 with a headless browser screenshot. Verify `file .github/social-preview.png` reports 1280 x 640 and the file is under 1 MB.
- [ ] **Step 3: Commit** `docs: social preview image and its source`.

### Task 6: Agent test, after

- [ ] **Step 1: Build** `go build -o /tmp/after/r6-dissect .` from this branch and push the branch.
- [ ] **Step 2: Run three fresh subagents** with the plan 01 Task 0 prompt, pointing at this branch's URL.
- [ ] **Step 3: Pass bar:** all three print the reference answer on the script's first execution and open no `.go` file. If a run fails, find what it could not learn from `AGENTS.md` or the README, fix the document, and rerun all three.
- [ ] **Step 4:** Put the before/after table in the PR description.

### Finish

- [ ] Run the full local CI list from `CONTRIBUTING.md`, with `R6_DISSECT_REQUIRE_RUNTIMES=1`.
- [ ] Open the PR into `main`. Description: move-check output, the availability-source list, the agent-test table, and the note that the Quickstart download link resolves once plan 04 publishes the release.
