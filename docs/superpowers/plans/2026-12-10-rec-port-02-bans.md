# rec-port 02: Operator bans Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** The round JSON of every round that has a ban phase lists the operators banned in that round, per team, read from the replay.

**Architecture:** A HUD tracker (order 30, always on) follows the ban view model through prelude and stream tokens and keeps the latest state of the six slots. At `finish` it resolves each banned slot's portrait id to an `Operator` through a new portrait table and stores the list on the reader; `RoundOutput.Bans` (declared by section 01) carries it.

**Tech Stack:** Go 1.27, standard library only.

**Spec:** `docs/superpowers/specs/2026-12-10-rec-port-design.md` sections 4.3, 5.2 and 6.1. Series: 00 index, 01 wire foundation, **02 bans**, 03 characters, 04 reinforcement placer, 05 timeline-channel events, 06 time base, 07 positions, 08 the downstream stats application ban ingest.

**Issue:** prestonwillis10/r6-dissect#80 (tracking: prestonwillis10/r6-dissect#78)

## Global Constraints

- Repo `prestonwillis10/r6-dissect`. Work in a fresh worktree cut from the branch that holds section 01 (the track branch, or `origin/main` once 01 has landed). Pass `-R prestonwillis10/r6-dissect` to every `gh` call. Never open a PR on `redraskal/r6-dissect`.
- Go is at `~/.local/go/bin` (not on PATH). The module path stays `github.com/redraskal/r6-dissect`.
- Replay files only: no game binaries or game data. Do not build or run r6-rec-reverse code; read it at `e871d52` as reference text. The portrait table is the only data taken from it.
- Do not edit `dissect/timeline.go`, `dissect/round_output.go`, `dissect/wirepass.go` or `cmd/dissect-lab/main.go`.
- Output is additive: the only golden change allowed is an added `bans` key in Y11S2 and Y11S3 goldens.
- No committed file, PR or issue text names a player by username.
- Before the PR: use the rec-port local gates listed in the run log. GitHub CI runs the race suite on the landing PR. One PR, merge commit.

## Review Focus

1. **Slots used without a pick** (state 3, result 2: a team let the timer run out): the round gets `"bans": []`, never an entry without an operator and never an absent key. Task 2, fixture `Y11S3/custom_fortress_plant`.
2. **An operator newer than the portrait table**: the ban is listed with `portraitID` and no `operator`, and the round gets one warning naming the id. Task 2.
3. **A replay with no ban phase** (older seasons, modes without bans): the key is absent. `[]` appears only when the view model was seen. Task 2, Y8/Y9 fixtures.
4. **After the side swap** the same header team bans the other side: `teamIndex` follows the header team, `side` follows the operator. Task 4, local match.
5. **Read cost:** this is the first tracker that runs on a default read. Task 3 measures it.

---

## Observed

At `6d126a6`, with the fork's own decoders plus the prelude parse of section 01:

- Nothing in the fork reads operator bans: `grep -rn -i -e 234c1e56 -e Team0Bans -e OperatorBan dissect main.go` returns nothing, and the README's feature list has no entry for them. Downstream, bans are typed in by hand.
- The HUD carries a ban view model. Two reference arrays, fields `0x234C1E56` and `0x1E2C37E6`, each point at three slot objects. A slot has a u32 field `0xB5D53960` (0 empty, 3 used), a u32 field `0xAADC3D32` (1 = an operator was banned, 2 = used with no operator) and a reference `0x2ED0C5D7` to an operator object. That object has a one-byte field `0x4A6A6FB3` (1 for an attacker) and a u64 field `0x79A41321`.
- The u64 is in the id space of the header's `rolePortrait`. A 76-entry portrait-to-operator table (r6-rec-reverse `format/portraits.go`, built from replay headers) agrees with all 44 distinct `rolePortrait` values in our committed goldens; the only differences are diacritics in names.
- After the section 01 prelude fix, `TestBans_Local` read the ban view model in 42 of 42 custom-game rounds from five matches (Y11S2 build 9838928 and Y11S3). An operator was named in 40 rounds. The other two rounds had result 2 in every used slot.
- In the 40 rounds with a named ban, list 0 held operators of the side opposite header team 0 and list 1 held operators of the side opposite header team 1. No banned operator was on the same round's roster.
- Within a match the lists start with two bans per team, gain a third after three rounds, and are replaced at the side swap.
- The view model came from the HUD prelude in 27 local rounds and from the stream at ticks 3–55 in 15. The stream ticks in the committed `custom_fortress_plant` and `custom_lair_plant_stop` fixtures are 44 and 45, respectively.
- Fixtures (team 0 list / team 1 list):
  - `Y11S2/custom_early_plant` and `Y11S2/custom_solid_snake` (team 0 attacks): Kaid, Bandit / Ying, Deimos.
  - `Y11S3/custom_clubhouse_short` (team 0 defends): Solid Snake, Grim, Dokkaebi / Kaid, Bandit, Mira.
  - `Y11S3/custom_fortress_plant`: two used slots per team, all with result 2 and no operator.
  - `Y11S3/custom_lair_plant_stop` (team 0 attacks): Kaid, Bandit, Wamai / Solid Snake, Deimos, Blitz.

## Inferred

- **Certain:** the six slots are the bans shown in the in-game ban panel for that round.
- **Likely:** list N belongs to header team N (40 of 40 rounds with named bans are consistent with "a team bans the side it is not playing").
- **Likely:** result 2 with no operator is a ban slot that expired without a pick.
- **Guess:** the third slot opening after three rounds is the game mode's ban schedule; nothing here depends on it.
- Not shown: ranked or league replays (all 47 files are custom games), and seasons before Y11S2.

## Scope

- In: the tracker; the portrait table; `bans` in the round JSON (CLI, match output and FFI share `RoundOutput`); a `dissect-lab bans` command; README.
- Out: a match-level ban summary; ban order or timing; who in the team picked; the downstream stats application (section 08); seasons before Y10S4.
- One mechanism: the HUD ban view model, latest write wins.

## Acceptance

- `go test ./dissect -run 'TestBanTracker|TestOperatorPortraits' -count=1` is red today (undefined) and green when done.
- `go test ./dissect/test -count=1` is green after regenerating goldens, and `git diff --stat dissect/test/data` shows only Y11S2 and Y11S3 goldens, each with only an added `bans` key.
- `go run . dissect/test/data/replays/valid/Y11S3/custom_lair_plant_stop.rec | jq -c '[.bans[] | [.teamIndex, .slot, .operator.name, .side]]'` prints `[[0,0,"Kaid","Defense"],[0,1,"Bandit","Defense"],[0,2,"Wamai","Defense"],[1,0,"SolidSnake","Attack"],[1,1,"Deimos","Attack"],[1,2,"Blitz","Attack"]]` (operator names as the fork spells them).
- The same command on `custom_fortress_plant.rec` with `jq -c .bans` prints `[]`; on a Y9S1 fixture it prints `null`.
- With `R6_DISSECT_REPLAY_DIRS` set to the maintainer's rounds, `TestBans_Local` reports 42 of 42 rounds read, 0 banned operators on a roster, 0 bans on a team's own side.
- `BenchmarkReadRound` on the Y11S3 fixture is at most 15% slower than on the section 01 base.

## Tasks

### Task 1: Portrait table

**Files:**
- Create: `dissect/operator_portraits.go`, `dissect/operator_portraits_test.go`

**Interfaces:**
- Produces: `func operatorByPortrait(id uint64) (Operator, bool)`.

- [ ] **Step 1: Write the failing test** `TestOperatorPortraits_Goldens`: walk every `*.rec.json` under `dissect/test/data/replays/valid`; for each player with a `rolePortrait`, `operatorByPortrait(rolePortrait)` returns that player's operator id. Require at least 44 distinct portraits checked. `TestOperatorPortraits_Unique`: no two portraits of the same side map to one operator twice with different ids, and `operatorByPortrait(0)` is false. `TestOperatorPortraits_FixtureBans`: the ids `27880706822` (Kapkan) and the portraits of Kaid, Bandit, Wamai, Mira, Ying, Deimos, Blitz, Grim, Dokkaebi and Solid Snake resolve.
- [ ] **Step 2: Run** it. Expected: FAIL (undefined).
- [ ] **Step 3: Build the table** from `format/portraits.go` of r6-rec-reverse at `e871d52`: one `map[uint64]Operator` literal. Match each of its 76 names to an `Operator` constant ignoring case, spaces and diacritics. Leave out any name with no constant and list those in the PR. The file starts with the attribution comment of spec section 3.6 naming `TestOperatorPortraits_Goldens`.
- [ ] **Step 4: Run** it. Expected: PASS.
- [ ] **Step 5: Commit** `feat(dissect): operator portrait table`.

### Task 2: The ban tracker

**Files:**
- Create: `dissect/bans.go`, `dissect/bans_test.go`

**Interfaces:**
- Consumes: `wireTracker`, `registerWireTracker`, `OperatorBan`, `Reader.bans`, `Reader.bansRead` (section 01); `operatorByPortrait`.
- Produces: `type banTracker` implementing `wireTracker`; `func newBanTracker(p *wirePass) wireTracker`. Not registered until Task 3.

Field ids in wire byte order: lists `56 1e 4c 23` (team 0) and `e6 37 2c 1e` (team 1); slot state `60 39 d5 b5`; slot result `32 3d dc aa`; operator reference `d7 c5 d0 2e`; is-attacker `b3 6f 6a 4a`; portrait `21 13 a4 79`.

Rules, in token order, latest write wins:
- A reference token on a list field with a non-null target and an index 0..2 sets `slot[team][index] = Target`. Seeing one marks the view model as present.
- A reference token on the operator-reference field sets `operatorOf[Object] = Target`.
- State and result are u32 values keyed by `Object`; is-attacker is a one-byte value; portrait is a u64.
- At `finish`, if the view model was never seen, leave `bansRead` false. Otherwise set `bansRead` and, for team 0 then 1 and slot 0..2, emit a ban when state is 3, result is 1 and the slot's operator object has a portrait. `Side` is `Attack` when is-attacker is 1, else `Defense`. `Operator` is set when the table knows the portrait.
- If a ban's side equals the role of its own team in the header, keep it and add one `ReadWarning` for the round saying the ban lists do not match the team roles. Do not swap anything.

- [ ] **Step 1: Write the failing tests** in `bans_test.go` with hand-built `wire.Token` values: a full six-slot round gives six bans in team-then-slot order; a later write to a slot replaces the earlier one; state 3 with result 2 gives no entry and `bansRead == true` with an empty, non-nil list; no list token gives `bansRead == false`; an unknown portrait gives a ban with a nil `Operator` and one warning; index 3 is ignored; a null target is ignored; a ban on the team's own side gives the ban plus one warning.
- [ ] **Step 2: Run** `go test ./dissect -run TestBanTracker -count=1`. Expected: FAIL (undefined).
- [ ] **Step 3: Implement** `bans.go` to the rules above.
- [ ] **Step 4: Run** it. Expected: PASS.
- [ ] **Step 5: Commit** `feat(dissect): ban tracker over the HUD ban view model`.

### Task 3: Register it, fixtures, goldens, cost

**Files:**
- Modify: `dissect/bans.go` (`init`), `dissect/test/reader_test.go` or a new `dissect/test/bans_test.go`, goldens under `dissect/test/data/replays/valid/Y11S2` and `Y11S3`

- [ ] **Step 1: Write the failing test** `TestBans_Fixtures` in `dissect/test`: the five rows of the fixture table in "Observed", asserting team index, slot, operator and side of every ban (4, 4, 6, 0 and 6 bans); `Output().Bans` is a non-nil empty list for `custom_fortress_plant` and nil for every Y8 and Y9 fixture.
- [ ] **Step 2: Run** it. Expected: FAIL (no bans).
- [ ] **Step 3: Register** the tracker: `func init() { registerWireTracker(30, false, newBanTracker) }`.
- [ ] **Step 4: Regenerate goldens** with the `-update` flag of `dissect/test` and read the diff: only Y11S2 and Y11S3 goldens change, each by one added `bans` key.
- [ ] **Step 5: Run** `go test ./... -count=1`. Expected: PASS.
- [ ] **Step 6: Measure** `go test ./dissect -run xxx -bench BenchmarkReadRound -benchtime 5x -count 3` here and on the section 01 base. If the Y11S3 figure is more than 15% slower, stop and report the numbers instead of opening the PR.
- [ ] **Step 7: Commit** `feat(dissect): operator bans in the round JSON`.

### Task 4: Lab command, local acceptance, README

**Files:**
- Create: `cmd/dissect-lab/cmd_bans.go`; test in `cmd/dissect-lab/main_test.go`; `dissect/test/bans_local_test.go`
- Modify: `README.md` (new "Bans" section after "Match feedback fields"; add operator bans to the feature list)

- [ ] **Step 1: Write the failing tests.** `TestRun_Bans`: `dissect-lab bans <lair fixture>` prints one JSON line per slot with `team`, `slot`, `state`, `result`, `portrait`, `operator`, `side` and `source` (`"prelude"` or the tick). `TestBans_Local` (skips unless `R6_DISSECT_REPLAY_DIRS` is set): for every round with `CodeVersion >= Y11S2`, bans were read; no banned operator is on the round's roster; no ban is on its own team's side; within one match folder, a team's list changes only at a side swap or by growing. It logs the totals.
- [ ] **Step 2: Implement** the command (register it in its own `init()`).
- [ ] **Step 3: Write the README section**: the JSON shape of spec section 6.1, the meaning of an absent key against `[]`, and the sentence "A team's list is what the in-game ban panel shows for that round; the first round a ban appears in is the round it took effect."
- [ ] **Step 4: Run** the rec-port local gates listed in the run log. Expected: all green.
- [ ] **Step 5: Commit** `feat(lab): bans command; docs: bans in the round JSON`.
