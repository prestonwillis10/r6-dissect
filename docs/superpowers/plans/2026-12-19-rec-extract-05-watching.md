# rec-extract 05: Watching (time on drones and cameras) Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** The timeline sidecar gets a `watching` key: each period a player spent looking through a device,
and each player's device time in prep, in action and after death, read from the Controller channel.

**Architecture:** `wire.ControllerElement` keeps the three Controller fields the parser steps over today
(observed entity, view angles, spectated account). A timeline-only tracker (order 45) reads the prelude entry
then the stream, makes each change of a player's observed entity a session and closes them at the round end.

**Tech Stack:** Go 1.26, standard library only.

**Spec:** `docs/superpowers/specs/2026-12-19-rec-extract-design.md` sections 3, 5, 6.3, 7 and 9. Series:
00 index, 01 defect batch, 02 foundation, 03 HUD stats, 04 positions, **05 watching**, 06 effects,
07 bomb site, 08 rooms, 09 lookup tables, 10 pawn state, 11 pings and impacts.

**Issue:** prestonwillis10/r6-dissect#98

Evidence (private notes, above the line only): `V5-channels-verified.md`
A, `probes/V5-channels/main.go` (`parseController`, `controllerProbe`; portable). Leads: O05 F11, R06,
reference `format/controller.go` 13–88, 120–216.

## Global Constraints

- Repo `prestonwillis10/r6-dissect`: fresh worktree from `track/rec-extract` (cut from `main` after rec-port
  landed); `-R prestonwillis10/r6-dissect` on every `gh` call; never a PR on `redraskal/r6-dissect`.
- Go is at `~/.local/go/bin` (not on PATH); the module path stays `github.com/redraskal/r6-dissect`. Replay
  files only; r6-rec-reverse is read at `4a3e4cb` as reference text, never built or run.
- Contract rules 5 (Task 1), 6 (the Controller fixture test stays green), 7 (`ControllerY11S2` only), 8, 9.
- Edit only `dissect/wire/controller.go` and `dissect/timeline_watching.go`; create the files the tasks name.
  Not `dissect/{timeline,round_output,stats,wirepass,characters}.go`, `dissect/wire/controller_link.go`,
  `cmd/dissect-lab/main.go`.
- Additive: only the sidecar key `watching` (`sessions[]`, `totals[]`); nothing else changes; angles and the
  spectated account are not written (contract 9). No committed file, PR or issue names a player by username.
- Before the PR: `go build ./...`, `go vet ./...`, `gofmt -l .`, `go mod tidy -diff`, `staticcheck ./...`,
  `govulncheck ./...`, `GOMEMLIMIT=3GiB go test -p 1 -count=1 ./...`. Never `-race`. One PR, merge commit.

## Review Focus

1. **A defender killed on a camera:** the open session keeps `afterDeath: false`; time splits at death. Task 2.
2. **Skopos switching bodies** looks like observing a character: the player's own body ends a session and
   opens none; another player's character is a session. Task 2.
3. **The round end:** close at the World end entry, else `clock.tickLast`; not the file's last tick. Task 2.
4. **Missing inputs** (no layout, no Controller prelude entry, no frame table): no `watching`, no warning.
5. **Readers taking `entity` for a drone:** it may be a camera or a Skopos body; the README says so. Task 3.

---

## Observed

Measured on our 42 real rounds (19 Y11S2 build 9838928, 23 Y11S3 build 9950954), read as 47 files because
the five committed Y11 fixtures are copies of five of them; counts are over the 47 files. Wire order:

```
entry   = [n u8] n × element                     ends exactly at the payload end
element = [account u64][flags u16]               flags & 0xC000 == 0
          1 byte for each set bit of 0x0008 0x0010 0x0020 0x0040 0x0080, in that order
          [observed u64 handle]   if 0x0100      null: back in own character
          [yaw f32][pitch f32]    if 0x1000      radians
          8 bytes, skipped        if 0x0200      never seen
          [character u64 handle]  if 0x0400      (rec-port 03)
          [spectated u64 account] if 0x0800
          [cnt u32] cnt × 9 bytes if 0x2000
```

- 38,899 of 38,899 stream entries parse to their last byte; 364,147 elements, every account a header player.
- `0x0100` on 7,209 elements: 1,637 null, 5,572 not: 5,547 Entity-channel entities that are not characters,
  25 character handles (all a Skopos player's second body: 15 watched by that player, 10 by others), 0 with
  no Entity record. The `0x0040` byte comes with it 7,209 of 7,209. The prelude entry holds 235 non-null.
- Prep, alive attackers: median 1.000 of the phase on a device, 235 of 235 player-rounds above 0.5, median
  45.0 s (44.0–45.1). Alive defenders: median 0.000, 96.2 % exactly 0, none above 0.5.
- The measurement probe opened 5,572 sessions (attackers 3,546, defenders 2,026); 1,797 and 1,507 start after the death (the first Kill
  naming the player as target, or Death naming them). Those closed at the file's last tick, 304–791 ticks
  after the round end. The implemented sessions exclude own-character observations and close at the round end. Their totals use that closure rule.
- Alive, action, device time: attackers 235 player-rounds (median 9.3 s, max 62.5), defenders 53 (7.4, 107).
- `0x1000` on 25,964 elements: yaw −3.132 … 3.137, pitch −1.605 … 1.5708, none outside ±π; per-file median
  step within a session 0.011 rad, median spacing 7 ticks. `0x0800` on 443, 408 a header account.

## Inferred

- **Certain:** a non-null `0x0100` is the entity the player is looking through; null ends it.
- **Likely:** the angles are the view's yaw and pitch relative to the device (the reference fits them from
  pings; we tested range and smoothness only). `0x0800` is the account a dead player spectates (not tested).
- **Guess:** the 24 targets both sides watched are hacked cameras. The `0x0040` byte: values not tabulated.
- **Not shown:** drone versus camera (defenders' targets are 2,017 of 2,026 in the prelude snapshot, but so
  are the attackers' starting drones); Y11S4 (the reference gives it other bits); devices kept past death.

## Scope

- In: three `wire.ControllerElement` fields; the tracker; `watching` (no field added to the contract's types).
- Out: angles and spectated account in the sidecar; device type; round JSON; R6Stats ingest; other layouts.
- One mechanism: changes of the Controller `0x0100` value per header player.

## Acceptance

- `go test -count=1` with `-run TestParseControllerEntry_Watching` on `./dissect/wire`, `TestBuildWatching`
  on `./dissect` and `TestTimeline_Watching` on `./dissect/test` is red today (undefined), green when done.
- `go run . --timeline /tmp/tl dissect/test/data/replays/valid/Y11S3/custom_lair_plant_stop.rec >/dev/null &&
  jq '.watching.totals | length' /tmp/tl/custom_lair_plant_stop.timeline.json` prints `10`.
- `go test ./... -count=1` is green with no golden diff in `dissect/test/data`.
- With `R6_DISSECT_REPLAY_DIRS` set to the maintainer's rounds, `TestWatching_Local` reports 100 % of
  entries parsed (35,142 distinct-round entries and 38,899 with the fixture copies included), `watching` on every round, every alive attacker on a device above 0.5 of prep with a median
  of 44–45.1 s, no alive defender above 0.5, no target without an Entity record, every angle within ±π.

## Tasks

### Task 1: Keep the observed entity, angles and spectated account

**Files:**
- Modify: `dissect/wire/controller.go`, `dissect/wire/controller_test.go`

**Interfaces:**
- Produces (fields on `ControllerElement`; `ParseControllerEntry` keeps its signature):
  ```go
  Observed Handle; HasObserved bool    // 0x0100; null = own character
  Yaw, Pitch float32; HasAngles bool   // 0x1000, radians
  Spectated uint64; HasSpectated bool  // 0x0800, an account id
  ```
- [ ] **Step 1: Write the failing tests.**
  - `TestParseControllerEntry_Watching`: flags `0x1D40` (`0x0040 0x0100 0x0400 0x0800 0x1000`) with bytes
    in the order of "Observed" give Observed `0102030405060708`, Yaw `1.5`, Pitch `-0.25`, Character
    `1112131415161718`, Spectated `0x0A0B0C0D0E0F1011`, every Has* true; flags `0x0400` leaves the three new
    Has* false; swapping the observed and angle blocks changes both values.
  - `TestParseControllerEntry_FixtureAngles`: on each Y11 fixture every angle is finite and within ±π, and
    every non-null Observed has an Entity record (prelude groups included).
  - `TestDetectControllerLayout_ShiftedControl` (rule 5): each Y11 fixture's stream payloads with the first
    byte dropped make `DetectControllerLayout` return false.
  - `FuzzParseControllerEntry` gains: on success each Has* equals its flag bit.
- [ ] **Step 2: Run** them. Expected: FAIL (unknown fields).
- [ ] **Step 3: Implement.** Read `0x0100`, `0x1000`, `0x0800` where they are skipped today (`0x0200` stays
  skipped); under the existing attribution add the rule 9 line (`4a3e4cb`, `TestParseControllerEntry_Watching`).
- [ ] **Step 4: Run** `go test ./dissect/wire -count=1` and the fuzz target for 30 s. Expected: PASS.
- [ ] **Step 5: Commit** `feat(wire): keep Controller observed entity, view angles and spectated account`.

### Task 2: The watching tracker

**Files:**
- Create: `dissect/watching.go`, `dissect/watching_test.go`, `dissect/test/watching_test.go`
- Modify: `dissect/timeline_watching.go` (doc comments only; types as section 02 declared them)

**Interfaces:**
- Consumes: `registerWireTracker`, `wirePass.{r,layout,prelude,characters,tl}`, `wire.DetectControllerLayout`,
  `Prelude.ChannelPayload(b, l, "Controller")` (section 02), `wire.WorldEvents`, `frameSecondsAt`, Task 1.
- Produces:
  ```go
  type watchEntry struct { tick uint32; els []wire.ControllerElement }
  type watchRound struct {
      players []string; accounts []uint64; own map[wire.Handle]int // header order; own = wirePass.characters
      phases []TimelinePhase; first, end uint32 // ChannelPayload's frame (rule 8); World end, else tickLast
      deaths map[int]uint32; seconds func(tick uint32) (float64, bool) // player index → death tick
  }
  func buildWatching(r watchRound, entries []watchEntry) *TimelineWatching
  ```

Rules: `tl.Watching` stays nil unless the layout is detected, `ChannelPayload` returns a block that parses
under it and `seconds` covers `first` and `end`. The prelude entry at its frame `first` (rule 8; 0 on our
files), then stream entries in buffer order up to `end`. Per header account, an element with `HasObserved`
and a value other than the current one closes the open session at the entry tick and opens one unless the
value is null or the player's own character (`own[h] == i`).
Zero-length sessions are dropped; open ones close at `end`. `Phase` = the last phase at or before `StartTick`
(else the first). Death tick = the earliest Kill with `target` = the player or Death with `actor` = the player
(`isDead`'s rule); `AfterDeath` = `StartTick` ≥ it. Totals, per header player in header order: each span, cut
at the Prep, Action and death ticks, adds to `prepSeconds` (Prep→Action, alive), `actionSeconds` (from Action,
PostPlant included, alive) or `afterDeathSeconds`; time before Prep counts nowhere. `devices` = distinct
entities. Sessions sort by start tick, then header order.

- [ ] **Step 1: Write the failing tests.**
  - `TestBuildWatching` (synthetic; Prep 100, Action 1100, end 3000, 1 tick = 0.01 s; one player per case):
    a prelude drone (`first` 0) closed by null at 1300 gives one Prep session, prep `10`, action `2`; a repeated
    value opens nothing; the own character closes the session and opens none; another player's character is
    a session; "death mid-session" (1500–2500, death 2000) gives afterDeath false, action `5`, after-death
    `5`; a session from 2600, death 2000, open at the end gives afterDeath true and `4`; an entry at 3100 and
    a foreign account are ignored; a player with no session gets zeros; no prelude entry, layout or table: nil.
  - `TestTimeline_Watching` (fixtures): each Y11 fixture has 10 totals; no entity is null or the player's own
    character; `startTick < endTick ≤ clock.end.tick`; each attacker alive at Action has prepSeconds ≥ 22.5
    and each defender < 22.5; the three totals sum to the spans after Prep within 0.001 s; round JSON as base.
  - `TestWatching_Local` (skips unless `R6_DISSECT_REPLAY_DIRS` is set): the floors of "Acceptance".
- [ ] **Step 2: Run** them. Expected: FAIL.
- [ ] **Step 3: Implement** `watching.go`: order 45, `timelineOnly == true`; `finish` sets `p.tl.Watching`.
  It finishes before the time base (60), so it reads the frame table and the World channel itself.
- [ ] **Step 4: Run** `go test ./... -count=1`. Expected: PASS, no golden diff.
- [ ] **Step 5: Commit** `feat(timeline): watching sessions and totals from the Controller channel`.

### Task 3: Lab command and README

**Files:**
- Create: `cmd/dissect-lab/cmd_watching.go`, `cmd/dissect-lab/cmd_watching_test.go`
- Modify: `README.md` (one bullet in "Timeline")

- [ ] **Step 1: Write the failing test** `TestRun_Watching`: `dissect-lab watching <lair fixture>` prints a
  JSON line per session (`player` P1…P10, `entity`, `startTick`, `endTick`, `seconds`, `phase`, `afterDeath`);
  `--angles` one per `0x1000` element (`tick`, `player`, `observed`, `yaw`, `pitch`); `--spectated` one per
  `0x0800` element (`spectated`: P1…P10 or `"other"`); `--summary` one line of counts; never a username.
- [ ] **Step 2: Implement** the command (its own `init()`, `register("watching", …)`).
- [ ] **Step 3: README bullet:** "`watching` lists each period a player looked through something other than
  their own character (a drone, a camera, or another player's Skopos body; the Controller channel does not
  say which), with each player's seconds in prep, in action while alive, and after death."
- [ ] **Step 4: Run** the full list of "Global Constraints". Expected: all green.
- [ ] **Step 5: Commit** `feat(lab): watching command; docs: watching key`.
