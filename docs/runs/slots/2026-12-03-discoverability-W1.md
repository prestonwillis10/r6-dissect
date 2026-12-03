# Slot W1: output contract (JSON Schema), plan 01 Tasks 1–5

Branch `feat/disc-01-contract`, base `track/discoverability` at `393a8b7`. Code head when the gates below ran: `62afc5b`. This log is committed after that head and touches no code.

## What changed
- `schema/` package: `Bundle` (`schema/bundle.go`) turns the hand-written sources in `schema/src/` into self-contained draft 2020-12 files; `Reference` and `Splice` (`schema/reference.go`) render the field tables; `schema/cmd/schemagen` writes `docs/schema/*.schema.json` and the generated blocks of `docs/output-reference.md`; `//go:generate go run ./cmd/schemagen -root ..` in `schema/doc.go`.
- Schemas: `docs/schema/round.schema.json`, `match.schema.json`, `timeline.schema.json`.
- Sync tests: `dissect/test/schema_test.go` (`TestSchema_*`), `schema/bundle_test.go`, `schema/reference_test.go`.
- CLI: `--schema round|match|timeline` (`schema_cmd.go`, `printSchema`); `--version` prints `https://github.com/prestonwillis10/r6-dissect`.
- `go.mod`: `github.com/santhosh-tekuri/jsonschema/v6 v6.0.3`, imported only by `dissect/test/schema_test.go`.
- No parser change, no output change, no golden `.rec.json` change.

## Deviations from the plan
- Task 0 (agent baseline) skipped: the orchestrator runs it.
- PR base is `track/discoverability`, not `main` (lane rule).
- `TestSchema_UnknownOperatorValidates`: the plan says `Y11S2/custom_solid_snake.rec` holds an operator newer than the operator table. At `393a8b7` it does not: `SolidSnake` is in the table since `c07ab3e`, and no fixture holds an operator outside the table (probe below). The test builds an unknown-operator player through the exported `dissect.Player` (ID 999, `roleName` `NEW OPERATOR`; `Player.MarshalJSON` names it `NewOperator`), splices it into the `custom_solid_snake.rec` output and validates that.
- `schemaOnly` is not empty: `round:timelineError.coverage` and `match:rounds[].timelineError.coverage`, each with its reason. An entry covers the paths below it. The README documents `timelineError.coverage`; no committed fixture voids a timeline on coverage.
- The tested output set has a third match output (listener-failure round + `Y8S2/attacker_recorder_site_test.rec`, timeline on), so `rounds[].warnings`, `rounds[].timelineError`, `teamKill`, `message` and `playlistCategory` occur in a match output too.
- Extra test `TestSchema_KnownNamesMatchConstants`: the "Known names" listed in the descriptions of `matchType`, `map`, `gamemode`, `players[].operator`, `matchFeedback[].type` (round) and `events[].type` (timeline) equal the Go constants of `MatchType`, `Map`, `GameMode`, `Operator` and `MatchUpdateType` (read with `golang.org/x/tools/go/packages`, as `Test_operatorRolesDefined` does).
- The README rows "`DBNO` events" and "`Revive` events" describe event types, not properties: their cells appear verbatim in `matchFeedback[].type`'s description, each after the label `` `DBNO` events: `` / `` `Revive` events: ``.
- `TestSchema_RequiredNeverOmitempty` also reflects over the match output type (`(&dissect.MatchReader{}).Data()`), not only `RoundOutput` and `Timeline`.
- Reference sections: a `$defs` object reached from several properties (for example `namedId`) gets one section, named after the first path that references it; headings carry the schema name (`### round.players[]`) so anchors do not collide across the three blocks of one page.

## Red, then green, per task
```
$ go test ./schema/                                     # Task 1 red at 393a8b7 (file /tmp/disc/w1/task1-red.txt)
schema/bundle_test.go:39:12: undefined: bundleFrom
FAIL	github.com/redraskal/r6-dissect/schema [build failed]
$ go test -count=1 -p=1 -run TestSchema ./dissect/test   # Task 2 red at c5f6d0a, placeholder schemas
--- FAIL: TestSchema_NoUndeclaredOutput (0.01s)
--- FAIL: TestSchema_UnknownOperatorValidates (0.00s)
--- FAIL: TestSchema_KnownNamesMatchConstants (0.33s)
--- FAIL: TestSchema_PublishedUpToDate (0.00s)
$ go test -count=1 -p=1 -run TestSchema ./dissect/test   # Task 3 red at 1069a71, timeline added to schemaKinds
--- FAIL: TestSchema_NoUndeclaredOutput (0.02s)
--- FAIL: TestSchema_KnownNamesMatchConstants (0.24s)
--- FAIL: TestSchema_PublishedUpToDate (0.00s)
$ go test -count=1 -run TestPrintSchema .               # Task 4 red at 2e8947a
./main_test.go:564:14: undefined: printSchema
$ go test -count=1 ./schema/                             # Task 5 red at 355e2ac
schema/reference_test.go:38:12: undefined: referenceFrom
```
Each task's green run is the gate run at `62afc5b` below.

## Mutation evidence
One mutant per new test. Each run: apply one edit, run the named test (red), put the file back from the copy taken before the edit, `git diff --quiet` (Task 2–5 runs print `tree clean`), run again (green). Captures: `/tmp/disc/w1/mutant-<label>.txt`, each starting with `pwd`, the head sha and `git status --short`.

| Label | Head | Mutant | Red test | Red / restored |
|---|---|---|---|---|
| t1-header | c5f6d0a | `bundle.go`: `$id` written before `$schema` | `TestBundle_HeaderKeys` | exit=1 / exit=0 |
| t1-reach | c5f6d0a | `bundle.go`: `if reached[k]` → `if true` | `TestBundle_OnlyReachableDefs` | exit=1 / exit=0 |
| t1-order | c5f6d0a | `bundle.go`: `node.set` prepends keys | `TestBundle_PreservesPropertyOrder` | exit=1 / exit=0 |
| t1-unknown | c5f6d0a | `bundle.go`: `if !known` → `if false` | `TestBundle_UnknownName` | exit=1 / exit=0 |
| t1-dangling | c5f6d0a | `bundle.go`: missing def → `continue` | `TestBundle_DanglingRef` | exit=1 / exit=0 |
| t1-html | c5f6d0a | `bundle.go`: `SetEscapeHTML(true)` | `TestBundle_EscapesNoHTML` | exit=1 / exit=0 |
| t2-undeclared | 1069a71 | `defs.json`: `matchID` property removed | `TestSchema_NoUndeclaredOutput` | exit=1 / exit=0 |
| t2-dead | 1069a71 | `defs.json`: bogus property added to `round` | `TestSchema_NoDeadProperties` | exit=1 / exit=0 |
| t2-required | 1069a71 | `defs.json`: omitempty `site` added to `round.required` | `TestSchema_RequiredNeverOmitempty` | exit=1 / exit=0 |
| t2-published | 1069a71 | `docs/schema/round.schema.json` title edited by hand | `TestSchema_PublishedUpToDate` | exit=1 / exit=0 |
| t2-validate | 1069a71 | `defs.json`: `teamIndex` type `string` | `TestSchema_OutputsValidate` | exit=1 / exit=0 |
| t2-bigid | 1069a71 | `defs.json`: `players[].id` `maximum` 2^63−1 | `TestSchema_BigIDsValidate` | exit=1 / exit=0 |
| t2-unknownop-enum | 1069a71 | `defs.json`: `namedId.name` `enum: ["Ace"]` | `TestSchema_UnknownOperatorValidates` | exit=1 / exit=0 |
| t2-unknownop-fallback | 1069a71 | `dissect/operator_fallback.go`: `Player.MarshalJSON` skips the roleName name | `TestSchema_UnknownOperatorValidates` | exit=1 / exit=0 |
| t2-described | 1069a71 | `defs.json`: `overtimeRoundNumber` description `" "` | `TestSchema_EveryPropertyDescribed` | exit=1 / exit=0 |
| t2-knownnames | 1069a71 | `defs.json`: `Yacht` dropped from the map names | `TestSchema_KnownNamesMatchConstants` | exit=1 / exit=0 |
| t3-undeclared | 2e8947a | `timeline.json`: `reinforcements` points at `timelineCoverage` | `TestSchema_NoUndeclaredOutput` | exit=1 / exit=0 |
| t3-dead | 2e8947a | `defs.json`: bogus property added to `timelineEntity` | `TestSchema_NoDeadProperties` | exit=1 / exit=0 |
| t3-validate | 2e8947a | `defs.json`: reinforcement `kind` type `integer` | `TestSchema_OutputsValidate` | exit=1 / exit=0 |
| t4-known | 355e2ac | `schema_cmd.go`: last byte not written | `TestPrintSchema_KnownNames` | exit=1 / exit=0 |
| t4-unknown | 355e2ac | `schema_cmd.go`: name check disabled | `TestPrintSchema_UnknownName` | exit=1 / exit=0 |
| t4-input | 355e2ac | `schema_cmd.go`: `extraArgs > 0` → `> 1` | `TestPrintSchema_WithInput` | exit=1 / exit=0 |
| t5-order | 62afc5b | `reference.go`: rows in reverse order | `TestReference_RowsInPropertyOrder` | exit=1 / exit=0 |
| t5-escape | 62afc5b | `reference.go`: `|` not escaped | `TestReference_EscapesPipesAndNewlines` | exit=1 / exit=0 |
| t5-nested | 62afc5b | `reference.go`: no per-object dedupe | `TestReference_NestedObjectGetsSection` | exit=1 / exit=0 |
| t5-splice | 62afc5b | `reference.go`: newline after BEGIN not kept | `TestSplice_ReplacesOnlyBetweenMarkers` | exit=1 / exit=0 |
| t5-markers | 62afc5b | `reference.go`: duplicate markers accepted | `TestSplice_MissingMarker` | exit=1 / exit=0 |
| t5-page | 62afc5b | `docs/output-reference.md` row edited by hand | `TestReferencePageUpToDate` | exit=1 / exit=0 |
| t5-generate | 62afc5b | `defs.json`: `tickFirst` description changed, page not regenerated | `TestReferencePageUpToDate` | exit=1 / exit=0 |

## Premises probed
```
$ go test -count=1 -run TestZZPremises -v ./dissect/test   # throwaway probe test at 62afc5b, not committed
validate 18446744073709551615 against {type: integer, minimum: 0}: err=false
validate 18300370083005520407 against {type: integer, minimum: 0}: err=false
validate 1.5 against {type: integer, minimum: 0}: err=true
validate -1 against {type: integer, minimum: 0}: err=true
data/replays/valid/Y8S2/attacker_recorder_site_test.rec: players=10 distinct ids=5 distinct profileIDs=10
fixtures=14 operators outside the table=0
timelines with positions=0
--- PASS: TestZZPremises (2.47s)
```
```
$ go list -m -versions github.com/santhosh-tekuri/jsonschema/v6
github.com/santhosh-tekuri/jsonschema/v6 v6.0.0-alpha.1 v6.0.0-beta1 v6.0.0 v6.0.1 v6.0.2 v6.0.3
$ go list -m -versions github.com/santhosh-tekuri/jsonschema/v7
github.com/santhosh-tekuri/jsonschema/v7
$ go list -deps . ./exports ./dissect/... ./schema/... | grep -c santhosh-tekuri
0
$ go list -test -deps ./dissect/test | grep santhosh-tekuri | head -1
github.com/santhosh-tekuri/jsonschema/v6/kind
$ echo ${R6_DISSECT_CORPUS-unset}
unset
$ grep -rn "Positions" dissect/*.go | grep -v _test.go
dissect/timeline.go:19:	Positions *TimelinePositions `json:"positions,omitempty"`
dissect/timeline.go:59:// TimelinePositions is reserved for a later plan and always nil today.
dissect/timeline.go:60:type TimelinePositions struct {
$ git diff --stat 393a8b7 HEAD -- dissect/ exports/ ":(exclude)dissect/test/schema_test.go"
(end of diff stat)
$ git diff --name-only 393a8b7 HEAD | grep -c "rec.json$"
0
```
README verbatim rule, checked by a one-off script over `schema/src/defs.json` (not committed):
```
OK  ### Player fields `spawn` -> player.spawn starts with cell
OK  ### Player fields `operator` -> player.operator starts with cell
OK  ### Player fields `startingRoom` -> player.startingRoom starts with cell
OK  ### Stats fields `damageTaken` -> roundStats.damageTaken starts with cell
OK  ### Stats fields `damageTaken` -> matchStats.damageTaken starts with cell
OK  ### Match feedback fields `time` / `timeInSeconds` -> matchFeedbackEvent.time starts with cell
OK  ### Match feedback fields `time` / `timeInSeconds` -> matchFeedbackEvent.timeInSeconds starts with cell
OK  ### Match feedback fields `phase` -> matchFeedbackEvent.phase starts with cell
OK  ### Match feedback fields `elapsedSeconds` -> matchFeedbackEvent.elapsedSeconds starts with cell
OK  ### Match feedback fields `teamKill` -> matchFeedbackEvent.teamKill starts with cell
OK  ### Match feedback fields `weaponID` -> matchFeedbackEvent.weaponID starts with cell
OK  ### Match feedback fields `weaponSlot` -> matchFeedbackEvent.weaponSlot starts with cell
OK  ### Match feedback fields `DBNO` events -> matchFeedbackEvent.type contains "`DBNO` events: <cell>"
OK  ### Match feedback fields `Revive` events -> matchFeedbackEvent.type contains "`Revive` events: <cell>"
OK  ### Round warnings -> round.warnings starts with the section text
OK  ### timelineError -> round.timelineError starts with the section text
checks=16 bad=0
```

## Gates at 62afc5b
Captures: `/tmp/disc/w1/gates-62afc5b/*.txt`.
```
$ go build ./...                                                            exit=0
$ go build -buildmode=c-shared -o /tmp/disc/w1/libr6dissect exports/exports.go   exit=0
$ go test -count=1 -p=1 ./...
ok  	github.com/redraskal/r6-dissect	5.255s
ok  	github.com/redraskal/r6-dissect/cmd/dissect-lab	2.497s
ok  	github.com/redraskal/r6-dissect/dissect	11.868s
ok  	github.com/redraskal/r6-dissect/dissect/test	17.385s
?   	github.com/redraskal/r6-dissect/dissect/ubi	[no test files]
ok  	github.com/redraskal/r6-dissect/dissect/wire	6.003s
ok  	github.com/redraskal/r6-dissect/exports	0.560s
ok  	github.com/redraskal/r6-dissect/schema	0.008s
?   	github.com/redraskal/r6-dissect/schema/cmd/schemagen	[no test files]
exit=0
$ GOMAXPROCS=2 go test -race -count=1 -p=1 ./schema/... .
ok  	github.com/redraskal/r6-dissect/schema	1.052s
?   	github.com/redraskal/r6-dissect/schema/cmd/schemagen	[no test files]
ok  	github.com/redraskal/r6-dissect	58.811s
exit=0
$ ! gofmt -l . | grep .                                                     exit=0
$ go vet ./...                                                              exit=0
$ go mod tidy -diff                                                         exit=0
$ go run honnef.co/go/tools/cmd/staticcheck@v0.8.2 ./...                    exit=0
$ go generate ./schema/ && git diff --exit-code                             exit=0
```
Not run here: `-race` on `./dissect/test` and `./...` (memory rule; the orchestrator runs it), `govulncheck`.

## Candidates

### C1: `Header.RecordingPlayer()` returns no player for a Y8S2 round whose recorder is a player
Observed (throwaway probe test at `62afc5b`; usernames masked, then compared without printing them):
```
data/replays/valid/Y8S2/attacker_recorder_site_test.rec        RecordingPlayer()=""               player with recordingProfileID="<name>"
data/replays/valid/Y8S2/defender_recorder_site_test_1.rec      RecordingPlayer()="<name>"      player with recordingProfileID="<name>"
```
`dissect/header.go`, `func (h Header) RecordingPlayer() Player`, matches on `if val.ID == h.RecordingPlayerID`. In `attacker_recorder_site_test.rec` the header's `recordingPlayerID` equals no `players[].id` (10 players share 5 ids there), while `recordingProfileID` equals one player's `profileID`.
Acceptance: `RecordingPlayer()` returns the player whose `profileID` equals `recordingProfileID` when there is one, falling back to the `ID` match; the attacker fixture returns that player.
Verified-against: 62afc5b

## Observations
- `players[].id` is not unique in the Y8S2 and Y9S1 fixtures (Y9S1 `custom_1.rec`: 10 players, 6 distinct ids, from the dumped outputs). `readPlayer` in `dissect/player.go` merges a player record into an existing player on `(r.Header.CodeVersion < Y8S2 && existing.ID == p.ID && p.ID != 0)`. If ids also repeat before Y8S2, two players could be merged into one. Not reproduced: no committed fixture is older than Y8S1 and the Y8S1 fixtures have 10 distinct ids.
- Some `Other` events in the Y8S1 and Y8S2 fixtures have `message` `3` or `0` rather than text. Meaning not established; not investigated.
- `WinCondition` declares `SecuredArea` and `ExtractedHostage` (`// TODO` in `dissect/header.go`); no code path sets them. The schema description says so.
- The plan's Review Focus 2 premise (an operator newer than the table in `custom_solid_snake.rec`) is stale since `c07ab3e`; see Deviations.
