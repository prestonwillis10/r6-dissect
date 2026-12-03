# Discoverability 03: New Docs Pages Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Add the user pages people search for (language guides, recipes, season support, the file format, what the fork adds, FAQ, a stats-site guide), each one backed by code, a fixture or a merged PR.

**Architecture:** Every page is plain Markdown under `docs/`, held to the site-ready rules by plan 02's lint tests. Code in a page is a tested file under `examples/`. Tables of facts carry an evidence column that cites where each row comes from.

**Tech Stack:** Markdown; Python 3 (standard library) for recipe code; Go tests.

**Spec:** `/home/prest/projects/R6Stats/docs/superpowers/specs/2026-12-02-r6-dissect-discoverability-design.md` (section 6.5). Depends on plans 01 and 02 being merged. Series: 00, 01, 02, **03**, 04.

## Global Constraints

- Repo `prestonwillis10/r6-dissect`; fresh worktree from `origin/main`; `gh -R prestonwillis10/r6-dissect`; Go at `~/.local/go/bin`; no parser output change; no new workflow file.
- Plan 02's tests stay green: `TestUserPagesAreSiteReady`, `TestRelativeLinksResolve`, `TestSampleCopiesMatchFiles`, `TestIndexListsEveryUserPage`. Each new page is added to `docs/README.md`; the README's "Documentation" list gains the pages named in Task 6.
- **Checked content.** No sentence states a fact about the parser, a season or the game that is not backed by code, a fixture, a merged PR, the schema descriptions, or the operator. A fact that cannot be backed is left out; the PR description lists what was left out and why.
- **Evidence rule for seasons**, as in plan 01: "since <season>" only from a version gate in code or the reviewed text; otherwise "seen in <tested seasons>".
- No `pip install`, npm or Docker instructions (Docker comes with plan 04).
- The stats-site guide publishes no R6Stats code and no R6Stats table definitions.
- Titles use the words in the table of spec 6.5. No superlatives, no keyword lists.
- Commit label `docs(...)` only for commits touching no code path. One PR into `main`, merge commit.

## Review Focus

1. **A recipe that disagrees with the parser.** Opening kill, opening death and trades have parser implementations (`OpeningKill`, `OpeningDeath`, `Trades` in `dissect/stats.go`); a recipe that computes them differently teaches every reader the wrong rule. Test in Task 2.
2. **A recipe run on a season that lacks its inputs** (for example downs on Y8S1). It prints `not available: needs <season>` for that metric and still prints the rest. Test in Task 2.
3. **Teamkills.** A teamkill is a death for the victim and not a kill for the killer; K/D, opening kill and trades must follow that. Test in Task 2 with a synthesized round JSON containing a teamkill.
4. **Rounding of 64-bit ids in the Node guide.** The guide's sample must not read `players[].id`; the page says why. Reviewed in Task 1; the lint keeps the sample tied to its file.
5. **Season rows with no evidence.** Each row of `season-support.md` and `fork.md` cites a file and line, a fixture, or a PR number. Test in Task 3.

---

### Task 1: Python and Node guides

**Files:**
- Create: `docs/guides/python.md`, `docs/guides/node.md`
- Create: `examples/python/match_summary.py`, `examples/node/match_summary.mjs`, `examples/expected/match_summary.txt`
- Modify: `examples/examples_test.go`, `docs/README.md`

**Interfaces:**
- Consumes: plan 02's sample contract, `buildCLI`, `requireRuntime`, `-update`.
- Produces: sample contract `<sample> <match folder>`: runs the binary on the folder, prints one line per match `stats[]` row, `<username>\t<rounds>\t<kills>\t<deaths>\t<assists>\t<headshotPercentage>`, in output order, then `skipped rounds: <n>` (length of `skippedRounds`, 0 when absent).

- [ ] **Step 1: Add failing tests**: `TestMatchSummary_PrintExpected` (both languages, on a temp folder holding `Y11S2/custom_early_plant.rec` and `Y11S2/custom_solid_snake.rec`), and `TestMatchSummary_SkippedRound` (the same folder plus an empty `R03.rec`; last line `skipped rounds: 1`, exit code 0).
- [ ] **Step 2: Run** `go test ./examples/ -run TestMatchSummary` — expect FAIL.
- [ ] **Step 3: Write the two samples**, then `go test ./examples/ -update -run TestMatchSummary`, and read the expected file against the fixtures once.
- [ ] **Step 4: Write the guides.** `# Parse a Rainbow Six Siege replay in Python` and `# Parse a Rainbow Six Siege replay in Node.js or TypeScript`. Sections: get the binary; parse one round (`examples/<lang>/players.*`); parse a match (`match_summary.*`); the timeline sidecar (the `--timeline <dir>` flag and where the files land, linking `../timeline.md`); validating against the schema (link to `../schema/`, and `r6-dissect --schema round`); pitfalls. Pitfalls are the `AGENTS.md` caveats; the Node page adds that `JSON.parse` rounds `players[].id`, `recordingPlayerID`, `weaponID` and the loadout ids, and that `profileID` and `username` are the fields to key on.
- [ ] **Step 5: Run** `go test ./examples/ ./internal/docscheck/ -count=1` — expect PASS.
- [ ] **Step 6: Commit** `docs: Python and Node guides with tested samples`.

### Task 2: Recipes

**Files:**
- Create: `docs/recipes.md`, `examples/python/recipes.py`, `examples/expected/recipes_round.json`, `examples/expected/recipes_match.json`
- Create: `examples/recipes_test.go`
- Modify: `docs/README.md`

**Interfaces:**
- Produces: `recipes.py <round.rec | match folder> [--json-input <file>]` prints one JSON object. For a round: `openingKill` and `openingDeath` (`{username, target}` or `null`), `trades` (list of `[kill, trade]` pairs as `{username, target}`), `plants` and `disables` (usernames from `DefuserPlantComplete` / `DefuserDisableComplete`), `clutches` (rows with `1vX`), `downs` and `revives` (or the string `not available: needs Y10S4`). For a match: per player `kills`, `deaths`, `kd` (kills / max(deaths, 1), two decimals), `headshotPercentage`, `kost` (two decimals), `openingKills`, `openingDeaths`. `--json-input` reads already-parsed JSON and skips the binary.
- **KOST** is defined on the page and in the code as: the share of a player's rounds in which they got a kill, completed a plant or a disable, survived, or had their death traded.
- Every function in `recipes.py` that mirrors a parser function names it in its docstring.

- [ ] **Step 1: Read** `OpeningKill`, `OpeningDeath` and `Trades` in `dissect/stats.go` and write down each rule (event filter, teamkill handling, trade window and its unit) in the PR description.
- [ ] **Step 2: Write failing tests** in `examples/recipes_test.go`:
  - `TestRecipes_MatchParser`: for every `.rec` under `dissect/test/data/replays/valid/`, `openingKill`, `openingDeath` and `trades` from `recipes.py` equal what the three `Reader` methods return.
  - `TestRecipes_StatsMatchParser`: per-player `kills`, `deaths` and `headshotPercentage` for the two-round Y11S2 folder equal the match output's `stats[]`.
  - `TestRecipes_Teamkill`: a synthesized round JSON (through `--json-input`) where the first kill is a teamkill: `openingKill` is the next kill; the teamkiller's `kills` is unchanged; the victim's `deaths` is 1.
  - `TestRecipes_LegacySeason`: on a Y8S1 fixture, `downs` and `revives` are `not available: needs Y10S4` and every other key is present.
  - `TestRecipes_Expected`: output for `Y11S3/custom_fortress_plant.rec` and for the Y11S2 folder equals the two expected files.
- [ ] **Step 3: Run** `go test ./examples/ -run TestRecipes` — expect FAIL.
- [ ] **Step 4: Write `recipes.py`** (standard library only), then generate the expected files with `-update` and check them by hand against the fixtures' events.
- [ ] **Step 5: Write `docs/recipes.md`**: `# Compute K/D, opening kills, trades, clutches and KOST from r6-dissect JSON`. One section per metric: its definition in one sentence, the seasons it needs, and its function from `recipes.py` under a sample marker with a line range.
- [ ] **Step 6: Run** `go test ./examples/ ./internal/docscheck/ -count=1` — expect PASS.
- [ ] **Step 7: Commit** `docs: stat recipes checked against the parser`.

### Task 3: Season support and "what this fork adds"

**Files:**
- Create: `docs/season-support.md`, `docs/fork.md`
- Modify: `internal/docscheck/docs_test.go`, `docs/README.md`, `README.md` (the fork line links to `docs/fork.md`)

**Interfaces:**
- Produces: `TestEvidenceColumns`: in `docs/season-support.md` and `docs/fork.md`, every table has a last column named `Evidence`, and every cell in it contains a relative link to an existing repo file, or `#<number>` for a pull request or issue of this repo.

- [ ] **Step 1: Write the failing test** `TestEvidenceColumns`. Run — expect FAIL (files missing).
- [ ] **Step 2: Collect season facts**: `git grep -nE 'Y[0-9]+S[0-9]' -- 'dissect/*.go' ':!*_test.go'` for version gates; the schema descriptions; the fixture seasons. With `R6_DISSECT_CORPUS` set, also record which seasons the corpus covers.
- [ ] **Step 3: Write `docs/season-support.md`**: `# What r6-dissect can read from each Rainbow Six Siege season`. A table `| Data | Available | Evidence |`, one row per data category of the README's "What you get" table and per season-gated field. A short section lists the seasons with committed fixtures and says other seasons in the supported range are covered by code paths but have no committed fixture.
- [ ] **Step 4: Collect fork facts**: `gh pr list -R prestonwillis10/r6-dissect --state merged -L 200 --json number,title,mergedAt`. Group by what a user gets, not by PR.
- [ ] **Step 5: Write `docs/fork.md`**: `# What this fork adds to r6-dissect`. One paragraph on the relationship (independent maintenance, upstream credit, same module path and why that needs `replace`), then `| Addition | Seasons | Evidence |`. Only merged work; nothing planned.
- [ ] **Step 6: Run** `go test ./internal/docscheck/ -count=1` — expect PASS.
- [ ] **Step 7: Commit** `docs: season support and fork additions, with evidence` and `test(docs): evidence columns must cite a file or PR`.

### Task 4: The `.rec` format page and the FAQ

**Files:**
- Create: `docs/rec-format.md`, `docs/faq.md`
- Modify: `docs/README.md`

- [ ] **Step 1: Write `docs/rec-format.md`**: `# The Rainbow Six Siege .rec replay file format`. A summary of `docs/research/2026-10-19-rec-format-findings.md` in under 80 lines: one file per round; zstd-compressed; the header and its properties; the tick-stamped channels; what `dissect-lab` shows. Each statement is one the research document makes; link to it and to `dissect-lab.md` for detail. Say plainly that this describes the replay file only, from reading replay files.
- [ ] **Step 2: Write `docs/faq.md`**: `# r6-dissect frequently asked questions`. Candidate questions; keep each only if its answer can be backed, and note the backing in the PR description:
  - Where does the game save replays? (quickstart's backed statement)
  - Does a replay contain player positions? (answer from the timeline schema and `wire-coverage.md`)
  - Why is `username` empty on some `DBNO` events? (schema description)
  - Why do two players share an `id`? Which id should I store? (`AGENTS.md`)
  - Why does `time` jump or read 0:00? (schema description of `time`)
  - What do `warnings` and `skippedRounds` mean? (output reference)
  - Can I get operator bans? (only if the code or an open issue states it)
  - Which seasons are supported? (link to `season-support.md`)
  - Is this affiliated with Ubisoft? (no)
- [ ] **Step 3: Run** `go test ./internal/docscheck/ -count=1` — expect PASS.
- [ ] **Step 4: Commit** `docs: .rec format overview and FAQ`.

### Task 5: Stats-site guide

**Files:**
- Create: `docs/guides/build-a-stats-site.md`
- Modify: `docs/README.md`

- [ ] **Step 1: Read the source**: the replay ingestion code under `api/` on `origin/main` of the private repo at `/home/prest/projects/R6Stats` (`git -C /home/prest/projects/R6Stats show origin/main:<path>`). Note what it does for: upload format, one parse per match folder, how the binary is invoked and its exit codes handled, the key that makes re-import idempotent, `skippedRounds` and `warnings`, player identity, season-gated stats.
- [ ] **Step 2: Write the guide**: `# Build a Rainbow Six Siege stats site with r6-dissect`. Sections: the pipeline (upload → unpack → parse → store → aggregate); what to store per match, round, player and event, described in words; idempotent re-import and what to key on (`matchID`, round number, `profileID`); partial data (`skippedRounds`, `warnings`, `timelineError`) and what to show users; season-gated stats and how to avoid averaging a stat over rounds that lack it (the `damageTaken` note in the schema is the worked example); running the parser as a worker (subprocess, timeouts, one match at a time per worker); links to recipes. It may say the approach is the one behind CollegiateR6's replay stats. No R6Stats code, table definitions or file paths.
- [ ] **Step 3: Check** the page against the non-disclosure rule: `grep -nE 'sqlalchemy|alembic|CREATE TABLE|api/' docs/guides/build-a-stats-site.md` — expect no output.
- [ ] **Step 4: Run** `go test ./internal/docscheck/ -count=1` — expect PASS.
- [ ] **Step 5: Commit** `docs: guide to building a stats site on the parser`.

### Task 6: Index and README links

**Files:**
- Modify: `README.md`, `AGENTS.md`

- [ ] **Step 1:** Add to the README's "Documentation" list: the Python and Node guides, recipes, season support, the stats-site guide, the format page, the FAQ. Point the "Use it from" Python and Node entries at their guides. Add the same pages to the `AGENTS.md` index (keep it under 150 lines).
- [ ] **Step 2: Run** `go test ./internal/docscheck/ ./examples/ -count=1` — expect PASS.
- [ ] **Step 3: Commit** `docs: link the new pages from the README and AGENTS.md`.

### Finish

- [ ] Run the full local CI list from `CONTRIBUTING.md`, with `R6_DISSECT_REQUIRE_RUNTIMES=1`.
- [ ] Open the PR into `main`. Description: the three parser rules from Task 2 Step 1, the FAQ backing list, and what was left out for lack of evidence.
