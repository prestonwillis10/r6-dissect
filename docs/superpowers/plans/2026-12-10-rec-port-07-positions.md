# rec-port 07: Player positions Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** The timeline sidecar carries each player's position and facing twice a second, read from the Entity channel records of that player's character, if and only if a measurement on our own replays shows the transform layout holds.

**Architecture:** Research first. Task 1 builds a lab command that tries the reference transform layout on the records of character entities and scores it with checks that need no ground truth. Task 2 writes the evaluation and stops for the maintainer's look at one plotted round. Only then do Tasks 3–4 add `wire.ParseTransform` and a timeline-only tracker (order 70) that samples positions into `Timeline.Positions`.

**Tech Stack:** Go 1.27, standard library only.

**Spec:** `docs/superpowers/specs/2026-12-10-rec-port-design.md` sections 4.8, 5.2 and 6.2. Series: 00 index, 01 wire foundation, 02 bans, 03 characters, 04 reinforcement placer, 05 timeline-channel events, 06 time base, **07 positions**, 08 the downstream stats application ban ingest.

**Issue:** prestonwillis10/r6-dissect#85 (tracking: prestonwillis10/r6-dissect#78)

## Global Constraints

- Repo `prestonwillis10/r6-dissect`. Work in a fresh worktree cut from a branch that holds sections 01, 03 and 06. Pass `-R prestonwillis10/r6-dissect` to every `gh` call. Never open a PR on `redraskal/r6-dissect`.
- Go is at `~/.local/go/bin` (not on PATH). The module path stays `github.com/redraskal/r6-dissect`.
- Replay files only: no game binaries, no game data, no map files. Do not build or run r6-rec-reverse code; read it at `e871d52` as reference text. Its layout is a hypothesis here until Task 2 passes.
- Tasks 3–4 do not start until the gate result is written on the issue by the maintainer. A PR that ends at Task 2 is complete on its own.
- Do not edit `dissect/timeline.go`, `dissect/round_output.go`, `dissect/wirepass.go` or `cmd/dissect-lab/main.go`.
- No committed file, PR or issue text names a player by username.
- Before the PR: the rec-port local gates in the run log. One PR per part, merge commit.

## Review Focus

1. **A layout that parses but means something else** (plausible floats that are not a position): the gate uses continuity, death and spawn checks, and a human look at a plot, because exact parsing alone cannot tell. Task 2.
2. **Sidecar size**: 10 players at 2 samples a second for a 4-minute round is about 4,800 samples; the tracker must sample, not dump every record. Task 4 asserts an upper bound.
3. **A character with no transform records** (a player who never spawned): no samples for it, no error. Task 4.
4. **Rounds without a frame time table**: sampling falls back to every 60 ticks and `timeSeconds` is absent. Task 4.
5. **Dead players**: no samples after the character stops updating; the last sample is not repeated to the end of the round. Task 4.

---

## Observed

- Section 03's probe: each player's character is an entity in the Entity ("movement") channel, and the character stops getting records after the player is killed in 344 of 353 kills.
- The sidecar has a `positions` key that is reserved and always absent (`TimelinePositions` in `dissect/timeline.go`).
- `wire.DecodeMovement` yields `Record{Entity, Tag, Payload}` for every record of the channel; nothing interprets `Payload`.
- **We have not decoded a position.** The only description is the reference document (`docs/FORMAT.md` of r6-rec-reverse at `e871d52`, "FC-UPDATE body" and "Transform"): an update body starts with a mask byte `M`; when `M&0x80` a transform follows as `[S u8]`, then `X Y Z` as three `f32` and a zero `u32` if `S&1`, a quaternion of four `f32` if `S&2`, a `u8` if `S&4`, a `u16` if `S&8`, and an attachment list they do not decode if `S&0x10`. They report it on 22 rounds of their own.
- How that body maps onto our `Record` (which bytes of `Payload` are `M` and `S`, and which `Tag` values are updates) is not known.

## Inferred

- **Likely:** character records carry a position and a yaw-only quaternion in that form.
- **Guess:** our `Record.Payload` starts at or near `M` for update records.
- Everything here is unverified on our files. This issue is research until the gate passes.

## Scope

- In: a `dissect-lab positions` command with the gate checks; an evaluation note; after the gate, `wire.ParseTransform`, the tracker and `positions` in the sidecar.
- Out: aim pitch; other entities (drones, gadgets, projectiles); map names, floors or callouts; any coordinate transform to map images; the round JSON; the downstream stats application.
- One mechanism: the transform group of a character's update records.

## Acceptance

Part A (Tasks 1–2): the lab command and the evaluation note are merged. The note gives, for the five Y11 fixtures and (with `R6_DISSECT_REPLAY_DIRS`) the 42 local rounds, the figures of the four machine checks below and a top-down plot of one round.

Gate. Machine checks, all required:
1. At least 99% of character records that have the transform bit parse to their declared end with a zero pad word and a quaternion of length 1 within 0.01.
2. At least 99.5% of consecutive position samples of one character imply a speed of at most 15 m/s (by `timeSeconds`).
3. For at least 95% of kills, the victim's character has a position sample in the 2 seconds before the kill and none more than 5 seconds after.
4. At the first action-phase tick, the five attackers' positions are farther from the defenders' centroid than any defender is.

Then the maintainer looks at the plot of one round they know and writes on the issue whether the paths are that round.

Part B (Tasks 3–4, after the gate): `go test ./dissect/test -run TestTimeline_Positions -count=1` is green; `jq '.positions.sampleHz' <sidecar>` prints `2`; `go test ./... -count=1` is green with no golden diff in `dissect/test/data`.

## Tasks

### Task 1: The measurement command

**Files:**
- Create: `cmd/dissect-lab/cmd_positions.go`; test in `cmd/dissect-lab/main_test.go`

**Interfaces:**
- Consumes: `wire.DecodeMovement`, the character map of section 03 (build it in the command the way `dissect/characters.go` does), `Reader.frameSecondsAt` semantics of section 06 (parse the table in the command).

- [ ] **Step 1: Establish the record shape.** For the ten characters of `Y11S3/custom_lair_plant_stop`, histogram `Record.Tag` and the first two payload bytes. Find the offset at which the reference's `M` and `S` sit by trying offsets 0–8 and scoring check 1 of the gate; record the winning offset and tag set in the command's source as named constants with a comment giving the scores. If no offset reaches 90% on check 1, stop: write what was tried in the note (Task 2) and end the work there.
- [ ] **Step 2: Write the failing test** `TestRun_Positions`: `dissect-lab positions --summary <lair fixture>` prints one JSON line with `characters`, `records`, `withTransform`, `parsed`, `unitQuat`, `steps`, `stepsOver15`, `killsChecked`, `killsOK`, `spawnCheck`; without `--summary` it prints one line per sample with `tick`, `timeSeconds`, `player` (P1…P10), `x`, `y`, `z`, `yaw`; `--csv` writes `tick,timeSeconds,player,x,y,z,yaw` for plotting.
- [ ] **Step 3: Implement** the command and the four checks. Yaw is the rotation about the vertical axis derived from the quaternion; state in a comment which axis is vertical and how that was decided from the data (the axis with the smallest range over a round).
- [ ] **Step 4: Run** it on the five Y11 fixtures. Expected: the test passes; note the numbers.
- [ ] **Step 5: Commit** `feat(lab): positions measurement command`.

### Task 2: Evaluation note and gate

**Files:**
- Create: `docs/research/2026-12-positions-eval.md`, and a plot image beside it

- [ ] **Step 1: Measure** on the five fixtures and, with `R6_DISSECT_REPLAY_DIRS`, the 42 rounds. Write the note: the record shape found in Task 1, the four check figures per file and in total, every file that fails a check, and what is still unknown (units, axis orientation, origin).
- [ ] **Step 2: Plot** one round the maintainer recorded (top-down, x against the horizontal axis that is not vertical, one colour per P-number, attackers and defenders marked) from the `--csv` output with any plotting tool available locally; commit the image only, not the tool's output data.
- [ ] **Step 3: Commit** `docs(research): positions evaluation` and open the Part A PR. Post the four totals and the plot on the issue. Stop here until the gate result is recorded.

### Task 3 (after the gate passes): `wire.ParseTransform`

**Files:**
- Create: `dissect/wire/transform.go`, `dissect/wire/transform_test.go`

**Interfaces:**
- Produces:
  ```go
  type Transform struct {
      HasPosition bool
      X, Y, Z     float32
      HasRotation bool
      Quat        [4]float32
  }
  // ParseTransform reads the transform group of an Entity update record payload.
  // ok is false when the record has no transform or it does not parse.
  func ParseTransform(tag [4]byte, payload []byte) (t Transform, ok bool)
  ```

- [ ] **Step 1: Write the failing tests**: hand-built payloads for position only, rotation only, both, and with the optional `u8` and `u16`; a truncated payload, a non-zero pad word and a non-finite float fail; `TestParseTransform_Fixtures` requires check 1 of the gate on every Y11 fixture; a fuzz target that never panics.
- [ ] **Step 2: Run** them. Expected: FAIL (undefined).
- [ ] **Step 3: Implement** with the offset and tag set found in Task 1. Records with the attachment-list bit are rejected (`ok == false`). The file starts with the attribution comment of spec section 3.6 naming `TestParseTransform_Fixtures`.
- [ ] **Step 4: Run** `go test ./dissect/wire -count=1`. Expected: PASS.
- [ ] **Step 5: Commit** `feat(wire): Entity transform parser`.

### Task 4 (after the gate passes): the positions tracker

**Files:**
- Create: `dissect/positions.go`, `dissect/positions_test.go`, `dissect/test/positions_test.go`
- Modify: `README.md` (one bullet in "Timeline")

**Interfaces:**
- Consumes: `entityTracker`, `registerWireTracker`, `wirePass.characters` (section 03), `wirePass.tl`, `TimelinePositions`, `TimelinePosition` (section 01), `Reader.frameSecondsAt` (section 06), Task 3.

Rules: for each record of a character entity, parse the transform and keep the character's latest position and rotation. Emit one sample per character each time half a second of `timeSeconds` has passed since that character's previous sample and its position was updated since then; without a frame table use 60 ticks and leave `timeSeconds` absent. `sampleHz` is 2. Samples are ordered by tick, then by entity id. Register with `registerWireTracker(70, true, newPositionsTracker)`.

- [ ] **Step 1: Write the failing tests.** `TestPositionsTracker` (synthetic records): two characters updating every tick for 3 seconds give 6 or 7 samples each; a character that stops updating gets no further samples; an entity that is not a character gives none; no frame table gives samples 60 ticks apart without `timeSeconds`. `TestTimeline_Positions` (fixtures): `positions.sampleHz == 2`; 10 distinct entities, all of kind `character`; at most `2.2 × roundSeconds × 10` samples; every value finite; check 2 of the gate holds on the samples.
- [ ] **Step 2: Run** them. Expected: FAIL.
- [ ] **Step 3: Implement** `positions.go`.
- [ ] **Step 4: README bullet:** "`positions.samples` gives each player's character position and yaw twice a second, in the game's own world units and axes; no map alignment is applied."
- [ ] **Step 5: Run** the rec-port local gates in the run log. Expected: all green, no golden diff.
- [ ] **Step 6: Commit** `feat(timeline): player positions`.
