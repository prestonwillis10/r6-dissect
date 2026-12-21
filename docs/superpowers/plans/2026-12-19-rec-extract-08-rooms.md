# rec-extract 08: Rooms from the HUD (Y11S2) Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** The timeline sidecar lists, per player, every change of the room name the HUD shows for the player's
body and for the device they look through, in `rooms.changes` with `status: "observed"`.

**Architecture:** A timeline-only HUD tracker (order 37) keeps every index-0 `AF9899CA` text set and, at that
token, resolves its object through the reference graph of section 02 to a player and to `body` or `device`.
`finish` collapses repeats and writes `Timeline.Rooms` only when the round carried at least one non-empty name.

**Tech Stack:** Go 1.26, standard library only.

**Spec:** `docs/superpowers/specs/2026-12-19-rec-extract-design.md` sections 4, 5, 6.3 and 7. Series: 00 index,
01 defect batch, 02 foundation, 03 HUD stats, 04 positions, 05 watching, 06 effects, 07 bomb site, **08 rooms**,
09 lookup tables, 10 pawn state, 11 pings and impacts.
Evidence (private): survey `V3-places-verified.md` C, `probes/V3-places/` (`c_rooms.py`, `c_rooms_stats.py`,
`results/c_rooms_stats.txt`, `results/c_rooms.jsonl` for fixture counts, `run.sh`); V2 C (receiver rule).

**Issue:** prestonwillis10/r6-dissect#101

## Global Constraints

- Repo `prestonwillis10/r6-dissect`. Work in a fresh worktree cut from `track/rec-extract` (cut from `main`
  after the rec-port track has landed). Pass `-R prestonwillis10/r6-dissect` to every `gh` call. Never open a
  PR on `redraskal/r6-dissect`. Go is at `~/.local/go/bin` (not on PATH); the module path stays
  `github.com/redraskal/r6-dissect`. Replay files only; r6-rec-reverse at `4a3e4cb` is reference text only.
- Needs section 01 (#90, receiver rule) and section 02 (`wirePass.players`, `TimelineRooms`) on the track.
- Contract rules 5 (negative control, Task 2) and 7 (no new key on a round without names). Rules 6, 8, 9 do
  not apply: no channel decoder and no ported layout (`dissect/site.go` already reads this object).
- Do not edit `dissect/timeline.go`, `dissect/round_output.go`, `dissect/stats.go`, `dissect/wirepass.go`,
  `dissect/site.go`, `dissect/player.go` or `cmd/dissect-lab/main.go`.
- Output is additive: only the sidecar key `rooms` (`changes[]`: `tick`, `timeSeconds`, `player`, `room`, `via`,
  `status`). The round JSON, `startingRoom` included, does not change. No text names a player by username.
- Before the PR: `go build ./...`, `go vet ./...`, `gofmt -l .`, `go mod tidy -diff`, `staticcheck ./...`,
  `govulncheck ./...`, `GOMEMLIMIT=3GiB go test -p 1 -count=1 ./...`. Never `go test -race`. One PR, merge
  commit.

## Review Focus

1. **A device room filed as a body room.** `playerOf` walks to any bound ancestor, so a location under a
   drone item or the device object resolves to the player too; only the exact chains count. Task 1 `_Ignores`.
2. **Y11S3 and later rounds whose names are all empty** must have no `rooms` key (not `[]`): section 09 fills
   exactly those rounds from positions. Task 1 `TestRoomTracker_NoNames`, Task 2 `TestTimeline_RoomsY11S3`.
3. **A name cleared at death, or rewritten unchanged.** An empty name after a non-empty one is kept as
   `room: ""`; a value equal to the previous one is dropped. Task 1 `TestRoomTracker_Chains`.
4. **Values before the action phase** (tick 0 prelude, attackers' drone rooms in prep) are kept; readers filter
   by phase. `startingRoom` stays as it is. Task 2 `TestTimeline_Rooms`.
5. **Text not valid UTF-8, or not English** is kept as written (bad bytes become U+FFFD). Task 1 `FuzzRoomName`.

---

## Observed

Measured on our 42 real rounds (19 Y11S2 build 9838928, 23 Y11S3 build 9950954), ids in wire order:

```
player object (class 2759E897), EED445C8 = Header.Players[i].ID       section 02: playerObject(i)
 |- ref 9DEBE8A7 ---------------------------> body location object   (class 41360CE6)
 '- ref FB2CE469 -> object (class D135E272)
                     '- ref 9DEBE8A7 -------> device location object (class not checked)
on a location object:
  23 <obj> AF9899CA 08 FF x 8                          not a name
  26|27 AF9899CA index 0 <len u8> <text bytes>          the room name; "" = none shown
creation bytes (what dissect/site.go reads for startingRoom today):
  1A 9DEBE8A7 <obj> 41360CE6 23 <obj> AF9899CA 08 <FF x 8> 26 AF9899CA 00000000 <len> <name>
```

- One body and one device location object per player, 10 of 10 players in 42 of 42 rounds.
- Y11S2, 190 player-rounds, non-empty values after collapsing repeats: body 3,379 changes (defenders 2,236,
  median 22, max 54; attackers 1,143, median 10, max 30); device 2,179 (defenders 395, median 1; attackers
  1,784, median 16). Fixtures: `custom_early_plant` body 100, device 99; `custom_solid_snake` 123 and 98.
- First body value = `startingRoom` for 95 of 95 players where `startingRoom` is set (defenders, written in
  the prelude). Attackers have no `startingRoom` (0 of 95); their first body value comes about 215 ticks
  before the action phase and starts with `EXT` in 95 of 95.
- At death: the body name ends empty in 128 of 146 player-rounds with a death; it stays non-empty in 44 of 44
  without one. 18 deaths do not clear it.
- Names: `<floor> <name>`, floors `B`, `1F`, `2F`, `EXT`; 71 distinct on Lair, 63 on Nighthaven. All English;
  a replay recorded in another language was not measured. Y11S3: both objects exist for every player, and
  0 non-empty names (body or device) in 23 of 23 rounds.
- Under the old target rule the device chain's unnamed `9DEBE8A7` ref gets a drone item as its object, so the
  chain does not resolve. Not measured: the body chain under the old rule; raw counts of repeated or empty
  writes before collapsing; the index-1 value.

## Inferred

- **Certain:** the body chain is the object `startingRoom` reads; its values are the body's room over time.
- **Likely:** the device object is the reference's `ObservationalToolsViewModel`; its values read as drone
  rooms for attackers in prep and camera rooms for defenders, i.e. the room of the device in use.
- **Guess:** the 18 deaths that keep a name are late writes. Not shown: Y11S4 and later, other languages, maps
  beyond Lair and Nighthaven (the only Y11S2 maps we hold).

## Scope

- In: `dissect/rooms.go` (order 37, timeline-only); `Timeline.Rooms`, `status: "observed"`; `dissect-lab rooms`;
  one README bullet. No field is added to `TimelineRoomChange`.
- Out: rooms from positions (`status: "lookup"`, section 09); `startingRoom` and `dissect/site.go`;
  attackers' starting room in the round JSON; translating or normalising names.
- One mechanism: resolve each index-0 `AF9899CA` set through the exact chain at the tick it is written.

## Acceptance

- `go test ./dissect ./dissect/test -run 'Room' -count=1` is red today (undefined) and green when done.
- `go run . --timeline /tmp/tl dissect/test/data/replays/valid/Y11S2/custom_early_plant.rec >/dev/null && jq
  '[.rooms.changes[] | select(.room != "") | .via] | group_by(.) | map(length)'
  /tmp/tl/custom_early_plant.timeline.json` prints `[100,99]` (body, device).
- The same on `Y11S3/custom_lair_plant_stop.rec` with `jq 'has("rooms")'` prints `false`.
- `GOMEMLIMIT=3GiB go test -p 1 -count=1 ./...` is green with no golden diff in `dissect/test/data`.
- With `R6_DISSECT_REPLAY_DIRS` set to the maintainer's rounds, `TestRooms_Local` reproduces the Y11S2 floors:
  3,379 body and 2,179 device non-empty changes on the 19 Y11S2 rounds, first body = `startingRoom` 95 of 95,
  attacker first body `EXT` 95 of 95, and no `rooms` key on 23 of 23 Y11S3 rounds.

## Tasks

### Task 1: The room tracker

**Files:**
- Create: `dissect/rooms.go`, `dissect/rooms_test.go`; Modify: `dissect/timeline_rooms.go` (doc comments only)

**Interfaces:**
- Consumes: `registerWireTracker`, `wireTracker`, `wirePass.players`, `wirePass.tl`, `(*Reader).frameSecondsAt`
  (rec-port 06); `(*hudPlayers).graph`, `(*hudPlayers).playerObject` (section 02); `wire.Graph.Parent`.
- Produces:
  ```go
  // roomLinks is what the tracker needs from section 02; *hudPlayers satisfies it.
  type roomLinks interface {
      graph() *wire.Graph
      playerObject(i int) (wire.Handle, bool)
  }
  func newRoomTracker(p *wirePass) wireTracker          // inert when p.players is nil
  func newRoomTrackerWith(l roomLinks, players int) *roomTracker
  func (t *roomTracker) hud(tick uint32, prelude bool, tok wire.Token)
  func (t *roomTracker) finish(p *wirePass)
  func (t *roomTracker) changes(usernames []string, secondsAt func(uint32) (float64, bool)) []TimelineRoomChange
  // roomName returns the text of an index-0 AF9899CA set (op 26 or 27); false for any other token.
  func roomName(tok wire.Token) (string, bool)
  ```

Rules: resolve accepted prelude tokens after the tick-zero block has established the player graph. Resolve stream tokens in `hud` as encountered. For a token `roomName` accepts, take `Parent(tok.Object)`; its field must be `9DEBE8A7`. Owner
`playerObject(i)`: player i, `body`. Else `Parent(owner)` with field `FB2CE469` and owner `playerObject(i)`:
`device`. Anything else is ignored; never use `playerOf`. Per (player, via) drop empty values before the first
non-empty one and any value equal to the last kept one. Prelude values get tick 0; `timeSeconds` comes from
`frameSecondsAt` and is omitted when it fails. Sort by tick, header index, body before device. `finish` sets
`p.tl.Rooms` only when `p.tl != nil` and a non-empty name was kept. Text is `strings.ToValidUTF8(…, "\uFFFD")`.
Field ids are unexported `wire.FieldID`s named by role and commented with the reference name, unless section 02
named them in `wire/hudnames.go`. A test-only `roomTrackerHook func(*roomTracker)`, called in `finish`, exposes
the raw (tick, object, value bytes) list for the control in Task 2.

- [ ] **Step 1: Write the failing tests** (package `dissect`, synthetic tokens into a `wire.Graph`):
  - `TestRoomTracker_Chains`: player object A (player 0) refs L1 by `9DEBE8A7` and O by `FB2CE469`; O refs L2
    by `9DEBE8A7`. L1 gets `1F Bar` (prelude), `1F Bar` (tick 100), `2F Office` (200), `""` (300). L2 gets
    `""` (50) and `EXT Park` (60). Expected, in order: `{0, 1F Bar, body}`, `{60, EXT Park, device}`,
    `{200, 2F Office, body}`, `{300, "", body}`, all `status: "observed"`.
  - `TestRoomTracker_Ignores`: none of these yields a change: an index-1 set; the `23` FF x 8 value; a
    location referenced from a drone item that A owns; a location reached by `FB2CE469` then a field other
    than `9DEBE8A7`; `AF9899CA` on an object with no parent.
  - `TestRoomTracker_NoNames`: only empty values, or a nil `players`, leave `Rooms` nil; nil `tl` is safe.
  - `FuzzRoomName`: never panics; `ok` only for op 26 or 27, field `AF9899CA`, index 0; output is valid UTF-8.
  - `FuzzRoomTracker`: arbitrary bytes through `wire.DecodeBlock` into a tracker with a fixed fake graph never
    panic, and every change has via `body` or `device`.
- [ ] **Step 2: Run** `go test ./dissect -run 'TestRoomTracker|Fuzz' -count=1`. Expected: FAIL (undefined).
- [ ] **Step 3: Implement** `rooms.go` with `init() { registerWireTracker(37, true, newRoomTracker) }`.
- [ ] **Step 4: Run** the tests and both fuzz targets for 30 seconds each. Expected: PASS.
- [ ] **Step 5: Commit** `feat(timeline): per-player room changes from the HUD location objects`.

### Task 2: Fixture tests, control and local floors

**Files:**
- Create: `dissect/test/rooms_test.go`; add `TestRooms_FixtureControl` to `dissect/rooms_test.go`

- [ ] **Step 1: Write the failing tests.**
  - `TestTimeline_Rooms` (both Y11S2 fixtures): non-empty body changes 100 and 123, device 99 and 98; every
    non-empty room starts with `B `, `1F `, `2F ` or `EXT `; each of the 5 players with a `startingRoom` has a
    first body change at tick 0 equal to it; each attacker's first non-empty body room starts with `EXT ` and
    has tick > 0; the round JSON equals its golden.
  - `TestTimeline_RoomsY11S3` (three Y11S3 fixtures): the sidecar JSON has no `rooms` key.
  - `TestRooms_FixtureControl` (rule 5, package `dissect`, via `roomTrackerHook`): on each Y11S2 fixture the
    first body values match `startingRoom` 5 of 5; the same bytes read one byte shifted match 0 of 5.
  - `TestRooms_Local` (skips unless `R6_DISSECT_REPLAY_DIRS` is set): logs and requires the floors of
    "Acceptance", plus one body and one device location per player in every Y11 round read.
- [ ] **Step 2: Run** `go test ./dissect/test ./dissect -run Rooms -count=1`. Expected: PASS (Task 1 is in;
  each test fails with Task 1's `finish` stubbed). If a fixture count is not 100/99/123/98, stop and report:
  these were measured under the owner rule #90 adopts, so a difference means the rule or chain differs.
- [ ] **Step 3: Commit** `test(timeline): room changes on the Y11 fixtures, negative control, local floors`.

### Task 3: Lab command and README

**Files:**
- Create: `cmd/dissect-lab/cmd_rooms.go`, `cmd/dissect-lab/cmd_rooms_test.go`; Modify: `README.md`

- [ ] **Step 1: Write the failing test** `TestRun_Rooms`: `dissect-lab rooms <early_plant fixture>` prints one
  JSON line per change with `tick`, `timeSeconds`, `player` (P1…P10 by header order, never a username), `via`
  and `room`; `--summary` prints one line with `rooms: true`, `bodyChanges` 100 and `deviceChanges` 99 (non-
  empty); on the Y11S3 lair fixture it prints `rooms: false` and the command prints no change lines.
- [ ] **Step 2: Implement** the command (its own `init()`; exported API only: `EnableTimeline`, `Timeline`).
- [ ] **Step 3: README bullet:** "`rooms.changes`: each change of the room name the HUD shows for a player's
  body (`via: "body"`) and for the drone or camera they look through (`via: "device"`), as the game wrote it.
  Y11S3 replays carry no names, so the key is absent there. `players[].startingRoom` is unchanged."
- [ ] **Step 4: Run** the full list under "Global Constraints". Expected: all green.
- [ ] **Step 5: Commit** `feat(lab): rooms command; docs: room changes`.
