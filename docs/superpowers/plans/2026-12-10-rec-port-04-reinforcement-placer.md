# rec-port 04: Reinforcement placer Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Each reinforcement "start" event in the timeline sidecar names the defender who placed it, read from the reinforcement entity's own records, once a viewer check confirms the rule.

**Architecture:** A timeline-only tracker (order 50) that also receives Entity channel records. It notes the first tick of every entity and, for an entity's first 400 ticks, which player account ids its records contain. At `finish` it pairs each pool decrement from the existing `reinforceTracker` with the entity that first appeared 5–60 ticks later. The work is split by a gate: Tasks 1–2 ship the rule and its measurement; Task 3 writes to the sidecar only after the maintainer's check.

**Tech Stack:** Go 1.27, standard library only.

**Spec:** `docs/superpowers/specs/2026-12-10-rec-port-design.md` sections 4.4, 5.2 and 6.2. Series: 00 index, 01 wire foundation, 02 bans, 03 characters, **04 reinforcement placer**, 05 timeline-channel events, 06 time base, 07 positions, 08 the downstream stats application ban ingest.

**Issue:** prestonwillis10/r6-dissect#82 (tracking: prestonwillis10/r6-dissect#78)

## Global Constraints

- Repo `prestonwillis10/r6-dissect`. Work in a fresh worktree cut from the branch that holds section 01. Pass `-R prestonwillis10/r6-dissect` to every `gh` call. Never open a PR on `redraskal/r6-dissect`.
- Go is at `~/.local/go/bin` (not on PATH). The module path stays `github.com/redraskal/r6-dissect`.
- Replay files only: no game binaries or game data. Do not build or run r6-rec-reverse code. Take no archetype or object-kind table from it: the entity class is pinned by our own measurement.
- Do not edit `dissect/timeline.go`, `dissect/round_output.go`, `dissect/wirepass.go` or `cmd/dissect-lab/main.go`.
- Task 3 does not start until the viewer result is written on the issue by the maintainer. A PR that ends at Task 2 is complete on its own.
- A PR body must not use a closing keyword next to `#22`; write "leaves #22 open".
- No committed file, PR or issue text names a player by username.
- Before the PR: the rec-port local gates in the run log. One PR per part, merge commit.

## Review Focus

1. **Another object the same or another defender deploys in the window** (a gadget placed 20 ticks after someone else's reinforcement): 60–108 entities per round carry an account id. Task 2 pins the entity class so only reinforcement entities are candidates.
2. **A coalesced decrement** (one event with `count` 2): no player is named. Task 1.
3. **A cancelled placement** (a start followed by a +1): the entity may never appear; the event stays unnamed and its window does not leak into the next decrement. Task 1.
4. **Two defenders reinforcing within 60 ticks of each other**: each entity is used once; a tie on distance names nobody. Task 1.
5. **Recordings run at 120 to 220 ticks per second**: the windows are in ticks and were measured on both ends of that range; the code says so where the constants are defined. Task 1.

---

## Observed

At `6d126a6`, with the fork's own decoders, on 42 custom-game rounds (5 matches, Y11S2 build 9838928 and Y11S3):

- The sidecar already has one event per pool decrement (field `67DE20F8`, issue #21). Nothing names the placer; #22 proposes an inferred rule from a player flag (`A4DC8DD4`), which had a unique candidate in 305 of 345 decrements and waits on a ground-truth check.
- For 340 of 346 decrements, an Entity channel entity with no earlier record gets its first record 5–60 ticks after the decrement (typically 21–32), and one of its records within the next 400 ticks (typically 70–115 ticks in) contains the 8-byte account id of a player. In 339 of the 340 that player is a defender.
- The 6 decrements without such an entity look like cancelled placements; the 1 non-defender (`Match-2026-08-25_19-56-00-32000-R05`) was not investigated.
- The HUD field `0x60A8C6FC` that the reference calls `IsReinforcing` cannot do this job: on all five fixtures it is written on the same object as the pool counter, and it goes to 1 only on some decrements.
- 60 to 108 entities per round carry some player's account id, so "an entity with an account id" is not specific to reinforcements.

## Inferred

- **Likely:** the entity is the reinforcement being built and the account id in it is the player building it.
- **Not shown:** that the nearest new entity is the reinforcement and not another object deployed in the same fraction of a second; that the named defender is the right one of five. The probe took the first account id it found in each entity and did not record the entity's class.
- **Guess:** the six misses are placements cancelled before the entity spawned.

## Scope

- In: the pairing rule as a pure function; a tracker that feeds it; a `dissect-lab placer` command that prints this rule next to #22's; an evaluation note; after the gate, `player`, `playerStatus` and `object` on start events.
- Out: wall position or identity; barricades and other deployables; the round JSON; closing #22 (the maintainer decides once this has landed).
- One mechanism: a new entity of the pinned class after a decrement, carrying one defender's account id.

## Acceptance

Part A (Tasks 1–2):
- `go test ./dissect -run TestMatchPlacers -count=1` is red today (undefined) and green.
- With `R6_DISSECT_REPLAY_DIRS` set to the maintainer's rounds, `dissect-lab placer --summary` over the 42 rounds reports at least 340 of 346 decrements paired before the class is pinned, and the note states how many remain after pinning and how often this rule and #22's rule name the same player where both name one.
- The evaluation note is committed under `docs/research/`.

Gate (the maintainer): on `Match-2026-10-18_19-08-03-14012-R02` and `Match-2026-10-18_18-19-54-14012-R01`, watched in the in-game replay viewer, the rule names the right player for at least 18 of 20 placements. The result is written on the issue.

Part B (Task 3, after the gate):
- `go test ./dissect/test -run TestTimeline_ReinforcementPlacer -count=1` is green: every named player is a defender, `playerStatus` is `"observed"`, `object` is an Entity channel handle, and `used`, `started` and `cancelled` are unchanged.
- `go test ./... -count=1` is green with no golden diff in `dissect/test/data`.

## Tasks

### Task 1: The pairing rule

**Files:**
- Create: `dissect/reinforce_placer.go`, `dissect/reinforce_placer_test.go`

**Interfaces:**
- Consumes: `entityTracker`, `wirePass.reinf` (section 01).
- Produces:
  ```go
  type placerCandidate struct {
      Entity    wire.Handle
      FirstTick uint32
      Class     [4]byte // Tag of the entity's first record
      Players   []int   // distinct header player indices whose account id its records carried in the window
  }
  type placerMatch struct {
      Decrement int // index into the decrement list
      Entity    wire.Handle
      Player    int // index in Header.Players
  }
  // matchPlacers pairs decrement ticks (ascending) with candidates.
  func matchPlacers(decrements []uint32, counts []int, cands []placerCandidate, defender func(int) bool, class *[4]byte) []placerMatch
  type placerTracker struct{ /* implements entityTracker */ }
  ```
  Constants, each with a comment that it is in ticks and was measured at 120 and 190–220 ticks per second: `placerMinTicks = 5`, `placerMaxTicks = 60`, `placerIDWindowTicks = 400`.

Rules for `matchPlacers`: walk decrements in order. Skip a decrement whose count is not 1. A candidate qualifies when it is unused, `FirstTick − tick` is within 5..60, it has exactly one player, that player is a defender, and (when `class` is not nil) its class equals `*class`. Take the qualifying candidate with the smallest distance; if two share it, name nobody. Mark the taken candidate used.

Rules for the tracker: on each Entity record, note the entity's first tick and first record tag; while `tick − FirstTick <= 400`, search the record payload for each header player's account id as 8 little-endian bytes and add the player index if new. Only entities whose first tick is within 60 ticks after some decrement need the search: the decrement list is complete before the Entity pass starts.

- [ ] **Step 1: Write the failing test** `TestMatchPlacers` with hand-built inputs: one decrement and one candidate 25 ticks later pairs them; a candidate 4 or 61 ticks later does not; a candidate with two players does not; an attacker does not; a count-2 decrement is skipped and does not consume a candidate; two decrements 30 ticks apart with two candidates each get their own; two candidates at the same distance name nobody; a candidate is never used twice; with `class` set, a nearer candidate of another class is passed over.
- [ ] **Step 2: Run** it. Expected: FAIL (undefined).
- [ ] **Step 3: Implement** `matchPlacers` and the tracker. Do not register the tracker.
- [ ] **Step 4: Run** `go test ./dissect -run 'TestMatchPlacers|TestPlacerTracker' -count=1`. Expected: PASS.
- [ ] **Step 5: Commit** `feat(dissect): reinforcement placer pairing rule (not wired)`.

### Task 2: Lab command, class pinning, evaluation note

**Files:**
- Create: `cmd/dissect-lab/cmd_placer.go`; test in `cmd/dissect-lab/main_test.go`; `docs/research/2026-12-reinforcement-placer-eval.md`

- [ ] **Step 1: Write the failing test** `TestRun_Placer`: `dissect-lab placer <fortress fixture>` prints one JSON line per decrement with `tick`, `count`, `entity`, `class`, `ticksAfter`, `player` (P1…P10, never a username), `flagRulePlayer` (the earliest-defender answer of the existing `reinforce` command) and `agree`; `--summary` prints one line with `decrements`, `paired`, `defender`, `bothNamed`, `agree` and a `classes` histogram.
- [ ] **Step 2: Implement** the command by running the tracker of Task 1 directly on the round; reuse `placerCandidates` and `earliestDefender` from `commands.go` for the flag rule.
- [ ] **Step 3: Measure** on the five Y11 fixtures and, with `R6_DISSECT_REPLAY_DIRS`, on the 42 rounds. From the `classes` histogram, pin the class: it is the single tag that at least 95% of paired entities share. If no tag reaches 95%, stop: write the histogram in the note and end the work at this task.
- [ ] **Step 4: Re-measure with the class pinned** and write the note: the rule, the constants, paired and defender counts before and after pinning, agreement with the flag rule, the rounds and ticks of every decrement where the two rules disagree, and what the maintainer needs for the gate (for the two gate rounds: one line per placement with round clock, P-number and operator).
- [ ] **Step 5: Commit** `feat(lab): placer command; docs(research): reinforcement placer evaluation` (two commits: the note alone may carry the `docs` label).
- [ ] **Step 6: Open the Part A PR** and post the gate table on the issue. Stop here until the gate result is recorded.

### Task 3 (after the gate passes): write to the sidecar

**Files:**
- Modify: `dissect/reinforce_placer.go` (`init`, `finish`), `README.md` (one bullet in "Timeline")
- Create: `dissect/test/reinforce_placer_test.go`

**Interfaces:**
- Consumes: `TimelineReinforcement.Player`, `.PlayerStatus`, `.Object` (declared by section 01); `wirePass.tl`.

- [ ] **Step 1: Write the failing test** `TestTimeline_ReinforcementPlacer`: on each Y11 fixture, the number of start events with a `player` equals the count the lab command printed in Task 2 (hard-code the five numbers); every named player is on the defending team; `playerStatus == "observed"`; `object` parses as 16 hex digits; `initial`, `used`, `started`, `cancelled` and the event count equal today's values.
- [ ] **Step 2: Run** it. Expected: FAIL (no `player`).
- [ ] **Step 3: Implement** `finish`: pair with the pinned class and set the three fields on the matching start events. Register with `registerWireTracker(50, true, newPlacerTracker)`.
- [ ] **Step 4: README bullet:** "A reinforcement `start` event names its `player` when a reinforcement entity carrying that defender's account id appears right after the pool counter drops; `object` is that entity."
- [ ] **Step 5: Run** the rec-port local gates in the run log. Expected: all green, no golden diff.
- [ ] **Step 6: Commit** `feat(timeline): reinforcement placer on start events`. The PR body says it leaves #22 open.
