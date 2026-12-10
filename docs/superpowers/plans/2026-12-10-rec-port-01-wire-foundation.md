# rec-port 01: Wire foundation Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Every Y10S4+ round is segmented from its exact prelude block chain, channels carry names, and the HUD decode runs through one wire pass that later sections plug trackers into, with no change to any output.

**Architecture:** `dissect/wire` learns the block chain at offset 0 and the channel-name table. `dissect` gets `wirePass`: one walk and one HUD decode per round, feeding trackers that register themselves; the existing clock, graph and reinforcement observers move into it. `dissect-lab` commands register themselves. The output structs gain the fields later sections fill, all empty for now.

**Tech Stack:** Go 1.27, standard library only (`hash/crc32`, `encoding/binary`).

**Spec:** `docs/superpowers/specs/2026-12-10-rec-port-design.md` sections 4.1, 5 and 6. Series: 00 index, **01 wire foundation**, 02 bans, 03 characters, 04 reinforcement placer, 05 timeline-channel events, 06 time base, 07 positions, 08 R6Stats ban ingest.

**Issue:** prestonwillis10/r6-dissect#79 (tracking: prestonwillis10/r6-dissect#78)

## Global Constraints

- Repo `prestonwillis10/r6-dissect`. Work in a fresh worktree cut from `origin/main`; the clone at `~/projects/R6Stats/r6-dissect` is stale and shared. Pass `-R prestonwillis10/r6-dissect` to every `gh` call. Never open a PR on `redraskal/r6-dissect`.
- Go is at `~/.local/go/bin` (not on PATH). The module path stays `github.com/redraskal/r6-dissect`.
- Replay files only: do not read, run or disassemble game binaries or game data. Do not build or run r6-rec-reverse code; read it at `e871d52` as reference text.
- This section changes no output: every golden in `dissect/test/data` and every existing test stays byte-identical and green.
- `dissect/wire` never imports `dissect` (its tests, in package `wire_test`, may).
- No committed file, PR or issue text names a player by username: P1…P10 plus operator.
- Before the PR: the local CI list in `CONTRIBUTING.md`; do not run `-race` on `dissect/test` alongside another heavy job. One PR, merge commit. The `docs(...)` label is only for commits that touch no code path.

## Review Focus

1. **A buffer whose first bytes look like a block chain but are not** (legacy layouts, truncated files): `ParsePrelude` must return false and `Walk` must behave exactly as today. Task 1.
2. **The timeline sidecar must not move by one byte**: coverage numbers, entity order, reinforcement section. Task 5 compares the sidecar of all five Y11 fixtures before and after.
3. **A default read (no `--timeline`) must not get slower**: with no always-on tracker registered the pass must not run at all. Task 5.
4. **A tracker that panics or a decode error in the pass** must not lose the round: wire facts absent, everything else as today. Task 5.
5. **A lab command registered twice or an unknown command** must fail loudly at start-up or with exit 2, as today. Task 4.

---

## Observed

At `6d126a6`, with the fork's own decoders:

- A forward parse from offset 0 (`[len u32][0 u32][payload]` repeated, then `[0 u32][N u32][x u32][0 u32]` with x equal to the number of blocks) succeeds on 48 of 48 files: the 5 Y11S2/Y11S3 fixtures, 42 custom-game rounds and `Y9S1/custom_1`. Block counts: 10 in 37 files, 11 in 10, 8 in the Y9S1 fixture.
- `Y11S3/custom_lair_plant_stop`: 10 blocks of `6 4 47722 261 0 582 1952 114 265 33460` bytes, chain end 84446, N 38033. `Y11S2/custom_early_plant`: 11 blocks `6 47144 90 221 1952 364 31350 24 0 59 20`, chain end 81318, N 12565. `Y9S1/custom_1`: 8 blocks `43982 6 254 605 214 59 0 214081`, chain end 259265, N 44364.
- `wire.Walk` puts `Layout.Prelude` at chain end + 4 in 47 of the 48. In one Y11S2 round (`Match-2026-08-25_19-56-00-32000-R01`) it returns 33170; the chain ends at 83042. Every decoder that needs the prelude fails on that round.
- Scanning backwards for a chain of exactly x blocks is ambiguous: another Y11S2 round has three start offsets that satisfy it (0, 35878, 35898).
- `dissect-lab segments dissect/test/data/replays/valid/Y11S3/custom_fortress_plant.rec` lists 10 channels and labels 8 of them `unknown`. The first four id bytes of each, read little-endian, equal the CRC-32 (IEEE) of `EntityChannel`, `SoundChannel`, `FXChannel`, `HUDChannel`, `ControllerChannel`, `DecalChannel`, `MarkerChannel`, `TimelineChannel`, `WorldChannel`, `CameraEffectChannel`.
- One prelude block starts with `0x04` and decodes with `wire.Blocks` and `wire.DecodeBlock` with zero errors (3,500–3,579 tokens on the fixtures). It holds the initial value 10 of the reinforcement pool, which `snapshotInitial` finds today by a byte search.
- `buildTimeline` (`dissect/timeline.go`) calls `clock.observe`, `graph.Add` and `reinf.observe` inline; `cmd/dissect-lab/main.go` has a `switch` and a `commandList` constant. Every later section would have to edit those same lines.

## Inferred

- **Certain:** the buffer begins with a chain of length-prefixed blocks followed by a 16-byte trailer that gives the last tick and the block count.
- **Likely:** there is one block per channel, holding that channel's initial state (11 blocks and 11 channels, 10 and 10 on the Y11 files; the Y9S1 fixture has 8 blocks where our walker finds 7 channels).
- **Certain:** channel ids are CRC-32 of the channel's name.
- **Guess:** the `Walk` miss happens because the Entity block of that round looks like movement envelopes.

## Scope

- In: `wire.ParsePrelude`, `Layout.PreludeBlocks`, `wire.ChannelName`, `Layout.Channel`, `wire.DecodePreludeTLV`; `wirePass` and the tracker registry; moving the clock, graph and reinforcement observers into it; the output fields of spec section 6 (declared, empty); the lab command registry; `THIRD_PARTY_NOTICES.md`; a measurement of the reference-op receiver rule.
- Out: any new output value; any new tracker; decoding other channels; layouts before Y10S4.
- One mechanism: the forward block-chain parse.

## Acceptance

- `go test ./dissect/wire -run 'TestParsePrelude|TestWalk_Prelude|TestChannelName|TestDecodePreludeTLV' -count=1` is red today (undefined) and green when done.
- `go test ./... -count=1` is green with **no golden diff**: `git status --porcelain dissect/test/data` prints nothing.
- For each of the five Y11 fixtures, `go run . --timeline <dir> <fixture>` writes a sidecar byte-identical to the one written at `6d126a6`.
- `go run ./cmd/dissect-lab segments dissect/test/data/replays/valid/Y11S3/custom_fortress_plant.rec` prints a `name` for all 10 channels.
- With `R6_DISSECT_REPLAY_DIRS` set to the maintainer's rounds, `TestWalk_PreludeBoundary_Local` reports 42 of 42 rounds with `Layout.Prelude == Prelude.End + 4` (41 of 42 today).
- `BenchmarkReadRound` is within noise of `6d126a6` (the pass does not run on a default read).

## Tasks

### Task 1: `wire.ParsePrelude`, and `Walk` starts from it

**Files:**
- Create: `dissect/wire/prelude.go`, `dissect/wire/prelude_test.go`
- Modify: `dissect/wire/container.go` (`Layout`, `Walk`)

**Interfaces:**
- Produces:
  ```go
  type PreludeBlock struct{ Start, End int } // payload bounds in the buffer
  type Prelude struct {
      Blocks   []PreludeBlock
      End      int    // offset just past the last block; the trailer starts here
      LastTick uint32
  }
  func ParsePrelude(b []byte) (Prelude, bool)
  func (p Prelude) Payload(b []byte, i int) []byte
  // Layout gains: PreludeBlocks []PreludeBlock
  ```

- [ ] **Step 1: Write the failing tests** in `prelude_test.go`:
  - `TestParsePrelude_Synthetic`: a buffer of three blocks (payload lengths 6, 0, 5) + trailer `(0, 77, 3, 0)` + 40 filler bytes parses to `len(Blocks)==3`, `End==35`, `LastTick==77`, `Payload(b,1)` empty. Each of these returns `ok == false`: trailer x is 2; N is 0; the u32 after x is 1; the buffer is cut inside the second block; the buffer is cut inside the trailer; an empty buffer; a first block whose length runs past the buffer.
  - `TestParsePrelude_Fixtures`: table `{Y11S3/custom_lair_plant_stop, 10 blocks, sizes 6 4 47722 261 0 582 1952 114 265 33460, End 84446, LastTick 38033}`, `{Y11S2/custom_early_plant, 11, 6 47144 90 221 1952 364 31350 24 0 59 20, 81318, 12565}`, `{Y9S1/custom_1, 8, 43982 6 254 605 214 59 0 214081, 259265, 44364}`. Load with the existing `fixture` helper.
  - `TestParsePrelude_Legacy`: on every `Y8S1` and `Y8S2` fixture the result is whatever it is, but `Walk` returns the same error or layout as before this change (capture today's result per file first and hard-code it).
  - `TestWalk_PreludeBoundary`: on every Y9S1, Y11S2 and Y11S3 fixture, `Layout.Prelude == Prelude.End+4`, `len(Layout.PreludeBlocks) == len(Prelude.Blocks)`, and `len(Layout.Channels)`, `Layout.UnplacedBytes()` and the total envelope count equal the values at `6d126a6` (capture them first with `dissect-lab segments`).
  - `TestWalk_PreludeBoundary_Local`: skips unless `R6_DISSECT_REPLAY_DIRS` is set; over every `.rec` under it, logs and requires `Layout.Prelude == Prelude.End+4` for every round where `ParsePrelude` succeeds, and requires that it succeeds for every round with `CodeVersion >= Y11S2`.
- [ ] **Step 2: Run** `go test ./dissect/wire -run 'TestParsePrelude|TestWalk_Prelude' -count=1`. Expected: FAIL, `undefined: wire.ParsePrelude`.
- [ ] **Step 3: Implement `ParsePrelude`** in `prelude.go`. Start at offset 0. While at least 8 bytes remain and the u32 at +4 is 0: read `len`; stop with failure if `p+8+len+16 > len(b)`; append the block; advance. Then require at least one block and the 16 bytes at `p` to be `(0, N>0, x==len(Blocks), 0)`. Cap the block count at 64.
- [ ] **Step 4: Use it in `Walk`.** When `ParsePrelude` succeeds, set `Layout.PreludeBlocks` and start the first-channel search at `End+4` instead of searching from 0; if no valid first header is at `End+4`, fall back to today's search and leave `PreludeBlocks` nil. `UnplacedBytes` is unchanged.
- [ ] **Step 5: Run** the tests of step 2, then `go test ./dissect/wire ./cmd/dissect-lab -count=1`. Expected: PASS.
- [ ] **Step 6: Commit** `feat(wire): parse the prelude block chain and start the walk from it`.

### Task 2: Channel names

**Files:**
- Create: `dissect/wire/channels.go`, `dissect/wire/channels_test.go`
- Modify: `cmd/dissect-lab/commands.go` (`channelLine`, `channelLines`)

**Interfaces:**
- Produces: `func ChannelName(id [8]byte) string` and `func (l Layout) Channel(name string) (Channel, bool)` (the first channel with that name, in buffer order).

- [ ] **Step 1: Write the failing tests.** `TestChannelName`: for each of `Entity Sound FX HUD Controller Decal Marker Timeline World CameraEffect Deferred`, an id whose first four bytes are `crc32.ChecksumIEEE(name+"Channel")` little-endian returns that name; `HUD` is `a9 8f dd 0b`; an unknown id returns `""`. `TestLayoutChannel_Fixture`: on `Y11S3/custom_fortress_plant`, `Channel("HUD")` has `Kind == PayloadTLV`, `Channel("Entity")` has `Kind == PayloadMovement`, and all 10 channels have a non-empty name. In `cmd/dissect-lab/main_test.go`, extend `TestRun_Segments` to require a non-empty `name` on every channel line of that fixture.
- [ ] **Step 2: Run** them. Expected: FAIL (undefined).
- [ ] **Step 3: Implement.** Build the table once in a package `var` by computing the CRC of each name; do not paste the eleven constants. Add `Name string` with JSON key `name` to `channelLine`.
- [ ] **Step 4: Run** `go test ./dissect/wire ./cmd/dissect-lab -count=1`. Expected: PASS.
- [ ] **Step 5: Commit** `feat(wire): name channels by the CRC-32 of their name`.

### Task 3: `wire.DecodePreludeTLV`

**Files:**
- Modify: `dissect/wire/tlv.go`, `dissect/wire/tlv_test.go`

**Interfaces:**
- Consumes: `Prelude`, `Blocks`, `DecodeBlock`.
- Produces: `func DecodePreludeTLV(b []byte, p Prelude, emit func(Token) error) (block int, st TLVStats, ok bool)`. `block` is the index of the prelude block that was decoded; `ok` is false when no block has the TLV shape.

- [ ] **Step 1: Write the failing test** `TestDecodePreludeTLV_Fixtures`: on each Y11S2 and Y11S3 fixture `ok` is true, `len(st.Errors) == 0`, `st.Tokens` is between 3,000 and 4,000, and at least one emitted token has `Field == FieldID{0x67,0xde,0x20,0xf8}`, every such token with `Uint32() == 10`. `TestDecodePreludeTLV_None`: a prelude whose blocks are all empty returns `ok == false`.
- [ ] **Step 2: Run** it. Expected: FAIL (undefined).
- [ ] **Step 3: Implement.** Pick the first block whose payload passes the existing `sniffPayload` as `PayloadTLV`; wrap it as an `Envelope{Start: blk.Start-12, End: blk.End, Payload: ...}` so `Blocks` computes offsets as it does for stream envelopes; decode each block with `DecodeBlock`, collecting per-block errors into `st.Errors` as `DecodeTLV` does. Check the `Start-12` offset convention against `Blocks` before relying on it: token offsets must point into the prelude block.
- [ ] **Step 4: Run** `go test ./dissect/wire -count=1`. Expected: PASS.
- [ ] **Step 5: Commit** `feat(wire): decode the HUD prelude block`.

### Task 4: Lab commands register themselves

**Files:**
- Create: `cmd/dissect-lab/registry.go`
- Modify: `cmd/dissect-lab/main.go`, `cmd/dissect-lab/commands.go`, `cmd/dissect-lab/main_test.go`

**Interfaces:**
- Produces: `func register(name string, fn func(*lab, []string) error)`, called from `init()`. It panics on a duplicate name. The usage and unknown-command messages list the registered names sorted.

- [ ] **Step 1: Write the failing test** `TestRegistry`: the registered names are exactly `coverage graph join movement reinforce segments tlv`; registering `tlv` again panics; `run([]string{"nope"}, ...)` returns 2 and stderr names every registered command.
- [ ] **Step 2: Run** it. Expected: FAIL (undefined `register`).
- [ ] **Step 3: Implement.** Replace the `switch` and the `commandList` constant with a map filled by one `init()` in `commands.go`. Later sections add `cmd_<name>.go` with their own `init()`.
- [ ] **Step 4: Run** `go test ./cmd/dissect-lab -count=1`. Expected: PASS, including every existing `TestRun_*`.
- [ ] **Step 5: Commit** `refactor(lab): commands register themselves`.

### Task 5: The wire pass, the tracker registry and the declared output fields

**Files:**
- Create: `dissect/wirepass.go`, `dissect/wirepass_test.go`
- Modify: `dissect/timeline.go`, `dissect/reinforce.go`, `dissect/reader.go` (`Reader` fields, `Read`), `dissect/round_output.go`

**Interfaces:**
- Produces (exact; later sections compile against these):
  ```go
  type wirePass struct {
      r          *Reader
      layout     wire.Layout
      prelude    wire.Prelude
      hasPrelude bool
      clock      *msClock
      reinf      *reinforceTracker
      characters map[wire.Handle]int // set by section 03
      tl         *Timeline           // nil unless the timeline was enabled and built
  }
  type wireTracker interface {
      hud(tick uint32, prelude bool, t wire.Token)
      finish(p *wirePass)
  }
  type entityTracker interface {
      wireTracker
      entity(tick uint32, rec wire.Record)
  }
  func registerWireTracker(order int, timelineOnly bool, make func(p *wirePass) wireTracker)
  func (r *Reader) wireLayout() (wire.Layout, wire.Prelude, bool)

  // round_output.go
  type OperatorBan struct {
      TeamIndex  int       `json:"teamIndex"`
      Side       TeamRole  `json:"side"`
      Slot       int       `json:"slot"`
      Operator   *Operator `json:"operator,omitempty"` // marshals as players[].operator does
      PortraitID uint64    `json:"portraitID"`
  }
  // RoundOutput gains: Bans []OperatorBan `json:"bans,omitempty"`  — but see step 3 for nil against empty
  // Reader gains: bans []OperatorBan; bansRead bool; frameSeconds []float64; frameFirst uint32

  // timeline.go
  // TimelineEvent, TimelinePhase, TimelineReinforcement gain: TimeSeconds *float64 `json:"timeSeconds,omitempty"`
  // TimelineReinforcement gains: Player, PlayerStatus, Object string (all omitempty)
  // TimelineClock gains: End *TimelineClockEnd `json:"end,omitempty"`; TicksPerSecond float64 `json:"ticksPerSecond,omitempty"`
  type TimelineClockEnd struct {
      Tick        uint32   `json:"tick"`
      TimeSeconds *float64 `json:"timeSeconds,omitempty"`
  }
  type TimelinePosition struct {
      Tick        uint32   `json:"tick"`
      TimeSeconds *float64 `json:"timeSeconds,omitempty"`
      Entity      string   `json:"entity"`
      X, Y, Z     float32  // json x, y, z
      Yaw         float32  `json:"yaw"`
  }
  // TimelinePositions.Samples changes from []any to []TimelinePosition (always nil today)
  ```
- Order of work inside the pass, and when it runs: spec section 5.2, verbatim.

- [ ] **Step 1: Capture the baseline.** At `6d126a6`, write the sidecar of the five Y11 fixtures to a scratch directory outside the repo and keep it for step 6.
- [ ] **Step 2: Write the failing tests** in `wirepass_test.go` (package `dissect`):
  - `TestWirePass_Order`: register three fake trackers with orders 30, 10, 20 through a test-only registry reset; after a read of `Y11S3/custom_lair_plant_stop` with the timeline enabled, `finish` ran in order 10, 20, 30; each saw `prelude == true` tokens before any `prelude == false` token; prelude tokens carry tick 0.
  - `TestWirePass_TimelineOnly`: a `timelineOnly` tracker is not constructed on a read without `EnableTimeline`; an always-on one is.
  - `TestWirePass_SkippedWhenIdle`: with no always-on tracker registered and the timeline off, `wire.Walk` is not called (count calls through a package-level hook variable).
  - `TestWirePass_TrackerPanic`: a tracker whose `hud` panics leaves `Read` returning nil, the round's `MatchFeedback` equal to a read without it, and one `ReadWarning` naming the wire pass.
  - `TestWirePass_Legacy`: on a Y9S1 fixture (`CodeVersion < Y10S4`) no tracker is constructed.
  - `TestReinforce_InitialFromPrelude`: the reinforcement tracker gets its initial 10 from the prelude tokens on all five Y11 fixtures (assert through a counter on the tracker that the byte-search fallback was not used).
- [ ] **Step 3: Implement the output fields.** `RoundOutput.Bans` must distinguish "not read" (key absent) from "read, none" (`[]`): give `RoundOutput` a `Bans *[]OperatorBan` with `json:"bans,omitempty"`, set by `Output()` only when `r.bansRead`. `OperatorBan.Operator` reuses the marshalling `Player.Operator` has (name and id object, with the roleName fallback).
- [ ] **Step 4: Implement `wirepass.go`.** `wireLayout` walks once and caches on the reader; `Read` clears the cache, and `r.frameSeconds`, when it releases the buffer. Recover from panics around each tracker call and around the pass; a recovered panic adds one `ReadWarning` and disables that tracker for the rest of the pass.
- [ ] **Step 5: Move the observers.** `msClock` and `wire.Graph` become one tracker of order 10, `reinforceTracker` one of order 20, both `timelineOnly`; `buildTimeline` keeps its gates, error texts and assembly, and takes its tokens from the pass. The reinforcement tracker reads the initial value from prelude tokens and falls back to `snapshotInitial` only when the prelude has no such token.
- [ ] **Step 6: Run** `go test ./... -count=1` and compare the five sidecars with the baseline of step 1 using `cmp`. Expected: PASS and five identical files. `git status --porcelain dissect/test/data` prints nothing.
- [ ] **Step 7: Run** `go test ./dissect -run xxx -bench 'BenchmarkReadRound' -benchtime 5x -count 3` here and at `6d126a6`. Expected: within noise. Put both numbers in the PR.
- [ ] **Step 8: Commit** `refactor(dissect): one wire pass with self-registering trackers`.

### Task 6: Measure the reference-op receiver rule

Our decoder makes a reference's target the current object for the tokens that follow; r6-rec-reverse keeps the owner. Bans and the reinforcement counter read correctly under our rule, so nothing in the port depends on changing it. This task records which rule the data supports, so a later section that sees a field on an unexpected object knows where to look.

**Files:**
- Create: `cmd/dissect-lab/cmd_refrule.go`, test in `cmd/dissect-lab/main_test.go`
- Modify: `docs/wire-coverage.md`

- [ ] **Step 1: Write the failing test** `TestRun_RefRule`: `dissect-lab refrule <fixture>` prints one JSON line with integer fields `tokensAfterRef`, `fieldsMultiClassTarget`, `fieldsMultiClassOwner`.
- [ ] **Step 2: Implement.** For every value token without an explicit receiver that follows a reference op in the same block, compute the object under both rules (target; owner). For each rule count the fields that land on objects of more than one class (`Graph.Class`). The rule with the lower count is the supported one.
- [ ] **Step 3: Run** it on the five Y11 fixtures and add a short "Reference receiver rule" section to `docs/wire-coverage.md` with the five result lines and one sentence of conclusion. If the owner rule wins by a factor of two or more on every fixture, do **not** change `DecodeBlock` here: write that in the PR as a finding for the maintainer.
- [ ] **Step 4: Commit** `feat(lab): measure the reference-op receiver rule`.

### Task 7: Notices and documentation

**Files:**
- Create: `THIRD_PARTY_NOTICES.md`
- Modify: `README.md` ("Research CLI" section), `docs/wire-coverage.md`

- [ ] **Step 1:** `THIRD_PARTY_NOTICES.md` gets one entry: project `github.com/SorrowXXX/r6-rec-reverse`, commit `e871d52`, what was ported (the block-chain layout and channel names in this section; later sections append theirs), and the full text of its MIT licence copied from its `LICENSE` file.
- [ ] **Step 2:** `prelude.go` and `channels.go` start with the attribution comment of spec section 3.6, naming `TestParsePrelude_Fixtures` and `TestChannelName`.
- [ ] **Step 3:** In `docs/wire-coverage.md` add the buffer grammar of spec section 4.1 and the channel-name table; in the README's "Research CLI" section add one line saying channels are named and the prelude is parsed.
- [ ] **Step 4: Run** the local CI list in `CONTRIBUTING.md`. Expected: all green.
- [ ] **Step 5: Commit** `docs: prelude grammar, channel names and third-party notice`.
