# rec-port 06: Time base (frame time table and round end) Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Every tick in the timeline sidecar has a real time in seconds, and the sidecar says at which tick the round ended and how many ticks per second the recording ran at.

**Architecture:** The reader parses the frame time table from the file prefix (before the compressed frames) when it opens a replay. `dissect/wire` gets a strict parser for World channel entries. A timeline-only tracker (order 60) stamps `timeSeconds` on events, phases and reinforcement events, and sets `clock.end` and `clock.ticksPerSecond`.

**Tech Stack:** Go 1.27, standard library only.

**Spec:** `docs/superpowers/specs/2026-12-10-rec-port-design.md` sections 4.6, 4.7, 5.2 and 6.2. Series: 00 index, 01 wire foundation, 02 bans, 03 characters, 04 reinforcement placer, 05 timeline-channel events, **06 time base**, 07 positions, 08 the downstream stats application ban ingest.

**Issue:** prestonwillis10/r6-dissect#84 (tracking: prestonwillis10/r6-dissect#78)

## Global Constraints

- Repo `prestonwillis10/r6-dissect`. Work in a fresh worktree cut from the branch that holds section 01. Pass `-R prestonwillis10/r6-dissect` to every `gh` call. Never open a PR on `redraskal/r6-dissect`.
- Go is at `~/.local/go/bin` (not on PATH). The module path stays `github.com/redraskal/r6-dissect`.
- Replay files only: no game binaries or game data. Do not build or run r6-rec-reverse code; read it at `e871d52` as reference text.
- Only container version 8 is parsed for the table; other versions leave it absent.
- Do not edit `dissect/timeline.go`, `dissect/round_output.go`, `dissect/wirepass.go` or `cmd/dissect-lab/main.go`. In `dissect/reader.go` this section touches `readChunkedData` only.
- The existing `elapsedMs` and `roundClockMs` values do not change. The round JSON does not change.
- No committed file, PR or issue text names a player by username.
- Before the PR: use the rec-port local gates listed in the run log. GitHub CI runs the race suite on the landing PR. One PR, merge commit.

## Review Focus

1. **A file whose prefix is not what we expect** (another container version, a truncated file, a count that does not match the frame range): no table, no error, the replay reads as today. Task 1.
2. **A count field of four billion**: the parser checks the count against the bytes that remain before it allocates. Task 1.
3. **A tick outside the table** (an event stamped one tick past the last frame): `timeSeconds` is absent on that event, not zero. Task 3.
4. **Memory on a match read**: the table (about 0.3 MB per round) is released with the buffer at the end of `Read`, so a 12-round match does not keep twelve of them. Task 1 test.
5. **Consumers assuming a fixed tick rate**: the README states that ticks per second differ between recordings and gives `ticksPerSecond` as the average. Task 4.

---

## Observed

At `6d126a6`, on 47 files (5 Y11S2/Y11S3 fixtures and 42 custom-game rounds), reading the raw file and using the fork's own walker:

- Before the first compressed frame, every file has this prefix (`str` = `[len u64][bytes]`):

  ```
  "dissect\0" [version u32 = 8] [label str] [firstFrame u32] [lastFrame u32]
  [pairs u64] pairs × ([key str][value str])
  [u64] [count u32] count × ([frame u32][seconds f64])
  ```
  In 47 of 47 files `count == lastFrame − firstFrame + 1`, the frames are consecutive, and the seconds never decrease. Our reader skips these bytes today while it searches for the first compressed frame.
- The frame numbers are the ticks our walker reads from envelopes: the first and last tick of every round and the tick of every event are in the table.
- `Y11S3/custom_lair_plant_stop`: 38,034 entries, frames 0..38033, span 195.947 s. `Y11S2/custom_early_plant`: 12,566 entries, frames 0..12565, span 104.614 s.
- **Ticks are not a fixed rate.** Average ticks per second range from 119.6 to 219.7 across the 47 files (194.1 and 120.1 on the two fixtures above).
- Against the HUD millisecond countdown (field `1837466C`): over consecutive countdown values less than a second apart, the table's time difference and the countdown's differ by a median of 0.3–0.4 ms per file; the 99th percentile is at most 10 ms in 45 of 47 files; the largest single difference is 0.26 s.
- The channel whose id is the CRC-32 of `WorldChannel` has 3 or 4 non-empty entries per round; 164 of 164 parse as `[mask u8]` (1..7), then `[duration u32 ms]` if mask&1, `[round u8]` if mask&2, `[phase u16]` if mask&4.
- Every file has a prep entry (phase `0x0004`, 45,000 ms), an action entry (`0x0008`, 180,000 ms) and an end entry (`0x0010`, 3,000 ms). The duration and the phase arrive in one entry in most rounds and in two entries a few ticks apart in the rest.
- The action entry's tick equals the tick of our clock's `Action` phase in 42 of 47 files; in the other 5 the phase arrives 6–24 ticks later in a separate entry.
- The implementation probe on 42 local Y11 rounds found the end-phase entry 337–792 ticks before the last decoded envelope tick. Our sidecar has no round-end mark today.
- `custom_lair_plant_stop` entries: tick 12 (45,000 ms), tick 45 (prep), tick 10321 (180,000 ms, action), tick 37448 (3,000 ms, end). `custom_early_plant`: tick 14 (45,000, prep), tick 5436 (180,000, action), tick 12220 (3,000, end).

## Inferred

- **Certain:** the table gives the recording time of each tick, in seconds.
- **Likely:** a tick is one frame of the recording player's game, which is why the rate differs between recordings.
- **Likely:** the `0x0010` entry is the moment the round was decided.
- Not shown: container versions 4 and 7 (seasons before those we hold), and what the u64 before the count is.

## Scope

- In: the table parser and its hook in `readChunkedData`; `wire.ParseWorldEntry` and `wire.WorldEvents`; the tracker; `timeSeconds`, `clock.end`, `clock.ticksPerSecond` in the sidecar; a `dissect-lab timebase` command; README.
- Out: changing `elapsedMs`, `roundClockMs` or the round JSON's times; replacing the millisecond clock; versions other than 8; phase durations as output.
- One mechanism for time: the frame time table. One for the round end: the World channel's `0x0010` entry.

## Acceptance

- `go test ./dissect -run 'TestParseFrameTable|TestTimebase' -count=1` and `go test ./dissect/wire -run TestParseWorldEntry -count=1` are red today (undefined) and green when done.
- `go run . --timeline /tmp/tl dissect/test/data/replays/valid/Y11S3/custom_lair_plant_stop.rec >/dev/null && jq -c '.clock | {end: .end.tick, tps: .ticksPerSecond}' /tmp/tl/custom_lair_plant_stop.timeline.json` prints `{"end":37448,"tps":194.1}`.
- Every event of every Y11 fixture's sidecar has a `timeSeconds`, non-decreasing in tick order.
- `go test ./... -count=1` is green with no golden diff in `dissect/test/data`.
- With `R6_DISSECT_REPLAY_DIRS` set to the maintainer's rounds, `TestTimebase_Local` reports 42 of 42 tables parsed, 42 of 42 rounds with an end tick, and the 99th-percentile difference against the millisecond countdown at most 10 ms in at least 40 rounds.

## Tasks

### Task 1: The frame time table

**Files:**
- Create: `dissect/frametable.go`, `dissect/frametable_test.go`
- Modify: `dissect/reader.go` (`readChunkedData`: one call after `readHeader` succeeds)

**Interfaces:**
- Consumes: `Reader.frameSeconds []float64`, `Reader.frameFirst uint32` (declared by section 01, released at the end of `Read`).
- Produces:
  ```go
  // parseFrameTable reads the table from the raw file. seconds[i] belongs to frame first+i.
  func parseFrameTable(raw []byte) (first uint32, seconds []float64, ok bool)
  // frameSecondsAt returns the seconds since the first frame of the recording.
  func (r *Reader) frameSecondsAt(tick uint32) (float64, bool)
  ```

Validation, all required: magic `dissect\0`; version 8; every `str` length at most 1 MiB and within the buffer; pairs at most 4,096; `count == lastFrame − firstFrame + 1`, at most 4,194,304, and `count × 12` bytes remain; frames consecutive from `firstFrame`; every seconds value finite and not below the previous one.

- [ ] **Step 1: Write the failing tests.**
  - `TestParseFrameTable_Synthetic`: a hand-built prefix with two pairs and five frames starting at 3 parses to `first == 3` and five values; each of these returns `ok == false`: version 7; a count of 6 with five entries present; a count of `0xFFFFFFFF`; a frame out of order; a seconds value that goes down; a NaN; a string length past the buffer; a file cut inside the table.
  - `TestParseFrameTable_Fixtures`: `Y11S3/custom_lair_plant_stop` gives 38,034 values and a span of 195.947 s within 0.001; `Y11S2/custom_early_plant` gives 12,566 and 104.614 s; every Y8 and Y9 fixture returns without panic (log whether it parsed).
  - `TestFrameTable_ReleasedAfterRead`: after `Read`, `r.frameSeconds` is nil.
  - `FuzzParseFrameTable`: never panics and never allocates more than the input length allows.
- [ ] **Step 2: Run** them. Expected: FAIL (undefined).
- [ ] **Step 3: Implement** `frametable.go` and the call in `readChunkedData`, passing the whole raw file. The file starts with the attribution comment of spec section 3.6 naming `TestParseFrameTable_Fixtures`.
- [ ] **Step 4: Run** `go test ./dissect -count=1`. Expected: PASS.
- [ ] **Step 5: Commit** `feat(dissect): read the frame time table`.

### Task 2: `wire.ParseWorldEntry`

**Files:**
- Create: `dissect/wire/world.go`, `dissect/wire/world_test.go`

**Interfaces:**
- Produces:
  ```go
  const (WorldPhasePrep uint16 = 0x0004; WorldPhaseAction uint16 = 0x0008; WorldPhaseEnd uint16 = 0x0010)
  type WorldEvent struct {
      Tick        uint32
      DurationMs  uint32; HasDuration bool
      Round       uint8;  HasRound bool
      Phase       uint16; HasPhase bool
  }
  func ParseWorldEntry(p []byte) (WorldEvent, bool) // Tick is left 0
  func WorldEvents(l Layout) (events []WorldEvent, entries, parsed int)
  ```

- [ ] **Step 1: Write the failing tests.** `TestParseWorldEntry`: masks 1, 2, 4, 5 and 7 with their bodies parse; mask 0, mask 8, a trailing byte and a short body fail. `TestWorldEvents_Fixtures`: the two entry lists at the end of "Observed", exactly; on every Y11 fixture `entries == parsed` and there is exactly one event with `Phase == WorldPhaseEnd`.
- [ ] **Step 2: Run** them. Expected: FAIL (undefined).
- [ ] **Step 3: Implement.** The file starts with the attribution comment naming `TestWorldEvents_Fixtures`.
- [ ] **Step 4: Run** `go test ./dissect/wire -count=1`. Expected: PASS.
- [ ] **Step 5: Commit** `feat(wire): strict World channel entry parser`.

### Task 3: The time-base tracker

**Files:**
- Create: `dissect/timebase.go`, `dissect/timebase_test.go`, `dissect/test/timebase_test.go`

**Interfaces:**
- Consumes: `wireTracker`, `registerWireTracker`, `wirePass.tl`, `wirePass.layout`, and the fields `TimeSeconds`, `TimelineClock.End`, `TimelineClock.TicksPerSecond`, `TimelineClockEnd` (section 01); Tasks 1 and 2.

Rules, all in `finish`, all skipped when `p.tl` is nil:
- When the table is present: set `TimeSeconds` on every event, every phase and every reinforcement event whose tick is in the table. Set `TicksPerSecond` to `(tickLast − tickFirst) / (seconds(tickLast) − seconds(tickFirst))`, rounded to two decimals, when the divisor is positive.
- When the World channel parsed completely (`entries == parsed`) and has an event with phase `WorldPhaseEnd`: set `Clock.End` to the first one's tick, with its `TimeSeconds` when the table has it.
- Register with `registerWireTracker(60, true, newTimebaseTracker)`.

- [ ] **Step 1: Write the failing tests.**
  - `TestTimebaseTracker` (package `dissect`, a hand-built `Timeline` and table): events inside the table get seconds; an event one tick past the table gets none; no table gives no `timeSeconds` and no `ticksPerSecond` but still an end tick; an unparsed World channel gives no end.
  - `TestTimeline_Timebase` (package `dissect/test`): for `custom_lair_plant_stop`, `clock.end.tick == 37448` and `ticksPerSecond` within 0.05 of 194.10; for `custom_early_plant`, 12220 and 120.11; on every Y11 fixture every event has `timeSeconds`, the values never decrease in tick order, `clock.end.tick` is after the last phase's tick, and for two consecutive events of one phase whose `roundClockMs` are both above 0 the difference in `timeSeconds` is within 0.05 s of the difference in `roundClockMs`.
  - `TestTimebase_Local` (skips unless `R6_DISSECT_REPLAY_DIRS` is set): per round, parse the table, decode the countdown field and log the median and 99th-percentile difference; apply the floors of "Acceptance".
- [ ] **Step 2: Run** them. Expected: FAIL.
- [ ] **Step 3: Implement** `timebase.go`.
- [ ] **Step 4: Run** `go test ./... -count=1`. Expected: PASS, no golden diff.
- [ ] **Step 5: Commit** `feat(timeline): seconds for every tick and the round-end tick`.

### Task 4: Lab command and README

**Files:**
- Create: `cmd/dissect-lab/cmd_timebase.go`; test in `cmd/dissect-lab/main_test.go`
- Modify: `README.md` (one bullet in "Timeline")

- [ ] **Step 1: Write the failing test** `TestRun_Timebase`: `dissect-lab timebase <lair fixture>` prints one JSON line with `frames`, `firstFrame`, `lastFrame`, `spanSeconds`, `ticksPerSecond` and a `world` array of `{tick, durationMs, phase}`.
- [ ] **Step 2: Implement** the command (its own `init()`).
- [ ] **Step 3: README bullet:** "`timeSeconds` is the recording time of a tick, in seconds since the first frame, read from the replay's frame time table. Ticks are frames of the recording player's game, so ticks per second differ between recordings (about 120 to 220 on the Y11 files we measured); `clock.ticksPerSecond` is the round's average. `clock.end` is the tick the round was decided."
- [ ] **Step 4: Run** the rec-port local gates listed in the run log. Expected: all green.
- [ ] **Step 5: Commit** `feat(lab): timebase command; docs: timeSeconds and the round end`.
