# rec-port 03: Characters (controller link) Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** The timeline sidecar lists, for every player, the world entity that player controls (kind `character`), read from the Controller channel.

**Architecture:** `dissect/wire` gets a strict parser for Controller channel entries with one layout per verified season, chosen by which layout parses every entry of the round to its last byte. A timeline-only tracker (order 40) applies the prelude entry and the stream entries in order, fills `wirePass.characters` for section 07, and appends `character` entities to the sidecar.

**Tech Stack:** Go 1.27, standard library only.

**Spec:** `docs/superpowers/specs/2026-12-10-rec-port-design.md` sections 4.2, 5.2 and 6.2. Series: 00 index, 01 wire foundation, 02 bans, **03 characters**, 04 reinforcement placer, 05 timeline-channel events, 06 time base, 07 positions, 08 the downstream stats application ban ingest.

**Issue:** prestonwillis10/r6-dissect#81 (tracking: prestonwillis10/r6-dissect#78)

## Global Constraints

- Repo `prestonwillis10/r6-dissect`. Work in a fresh worktree cut from the branch that holds section 01. Pass `-R prestonwillis10/r6-dissect` to every `gh` call. Never open a PR on `redraskal/r6-dissect`.
- Go is at `~/.local/go/bin` (not on PATH). The module path stays `github.com/redraskal/r6-dissect`.
- Replay files only: no game binaries or game data. Do not build or run r6-rec-reverse code; read it at `e871d52` as reference text.
- A layout ships only if every Controller entry of every committed Y11 fixture parses to its last byte under it. A layout that cannot be tested on a replay we hold is not added.
- Do not edit `dissect/timeline.go`, `dissect/round_output.go`, `dissect/wirepass.go` or `cmd/dissect-lab/main.go`.
- Output is additive: existing `player` and `pawn` entities keep their ids, owners and order relative to each other; the round JSON does not change.
- No committed file, PR or issue text names a player by username.
- Before the PR: use the rec-port local gates listed in the run log. GitHub CI runs the race suite on the landing PR. One PR, merge commit.

## Review Focus

1. **A list count or element count that runs past the payload** must be rejected without reading out of bounds. Task 1 fuzz test.
2. **A build whose layout we do not know** (Y11S4, early Y11S2 builds): no layout parses every entry, so the sidecar has no `character` entities and nothing else changes. Task 2.
3. **A player with no character** (left during prep, a spectator slot): no entity for that player, no error. Task 2.
4. **One handle given to two accounts**: the handle is dropped for both. Task 2.
5. **Readers confusing `character` with the existing `pawn`** (which is a HUD object of the defuser view): the README states the difference. Task 3.

---

## Observed

At `6d126a6`, with the fork's own walker:

- The channel whose id is the CRC-32 of `ControllerChannel` (wire bytes `ac a4 c4 35`) has one entry per tick in which something changed. Under the layout below, 38,899 of 38,899 non-empty entries in 47 files (5 Y11S2/Y11S3 fixtures and 42 custom-game rounds) parse to their last byte:

  ```
  entry   = [n u8] n × element
  element = [account u64][flags u16]           flags & 0xC000 == 0
            1 byte for each set bit of 0x0008 0x0010 0x0020 0x0040 0x0080, in that order
            8 bytes if 0x0100; 8 bytes if 0x1000; 8 bytes if 0x0200
            8 bytes if 0x0400   (an entity handle)
            8 bytes if 0x0800
            [cnt u32] cnt × 9 bytes if 0x2000
  ```
- `account` equals `Header.Players[i].ID`. One prelude block parses as an entry and carries the defenders' handles; the attackers' handles arrive in the stream when the action phase starts.
- Across the five fixtures and 42 local rounds, 470 of 470 player-rounds have at least one character handle with Entity channel records. There are 10 distinct handles in 42 rounds and 11 in five rounds. The additional handle belonged to a Skopos player in each of those rounds.
- Of 353 kills whose victim has a handle, the victim's entity stops getting records shortly after the kill in 344; of 112 players who survive, 110 have records to the end of the round. 9 kills and 2 survivors do not fit and were not investigated.
- The sidecar today has `player` entities (inventory objects) and `pawn` entities (the defuser view's HUD objects). Neither is the entity that moves in the world.

## Inferred

- **Certain:** the 0x0400 field is the entity the account controls; it links a header player to an Entity channel entity.
- **Likely:** 0x0100 is the entity the account is looking through and 0x0800 the account being spectated (reference names; we did not test them).
- **Observed:** The five Skopos players with a second handle had Entity channel records for both handles from the first tick.
- Not shown: Y11S1 and earlier, Y11S4, and Y11S2 builds before 9838928. The reference describes different bit assignments for Y11S1 and Y11S4.

## Scope

- In: `wire.ParseControllerEntry` with the Y11S2/Y11S3 layout; a Y11S1 layout only if the fork corpus is present and every entry parses; the tracker; `character` entities in the sidecar; `wirePass.characters`; a `dissect-lab controller` command.
- Out: positions (section 07); spectator or camera data; the round JSON; layouts we cannot test.
- One mechanism: the strict Controller entry parse.

## Acceptance

- `go test ./dissect/wire -run TestParseControllerEntry -count=1` and `go test ./dissect/test -run TestTimeline_Characters -count=1` are red today (undefined) and green when done.
- `go run . --timeline /tmp/tl dissect/test/data/replays/valid/Y11S3/custom_lair_plant_stop.rec >/dev/null && jq '[.entities[] | select(.kind=="character")] | length' /tmp/tl/custom_lair_plant_stop.timeline.json` prints `10`, and the `player` and `pawn` entities are the same as before.
- `go test ./... -count=1` is green with no golden diff in `dissect/test/data`.
- With `R6_DISSECT_REPLAY_DIRS` set to the maintainer's rounds, `TestCharacters_Local` reports every entry parsed and at least 41 of 42 rounds in which every header player owns a character. It reports the handle-count distribution separately.

## Tasks

### Task 1: `wire.ParseControllerEntry`

**Files:**
- Create: `dissect/wire/controller.go`, `dissect/wire/controller_test.go`

**Interfaces:**
- Produces:
  ```go
  type ControllerLayout int
  const ControllerY11S2 ControllerLayout = 1 // Y11S2 build 9838928 and Y11S3
  type ControllerElement struct {
      Account      uint64
      Flags        uint16
      Character    Handle
      HasCharacter bool
  }
  func ParseControllerEntry(p []byte, l ControllerLayout) ([]ControllerElement, bool)
  // DetectControllerLayout returns the one layout under which every non-empty payload parses
  // exactly; false when none or more than one does.
  func DetectControllerLayout(payloads [][]byte) (ControllerLayout, bool)
  ```

- [ ] **Step 1: Write the failing tests.**
  - `TestParseControllerEntry_Synthetic`: an entry with two elements, one with flags `0x0418` (two one-byte fields and a handle) and one with flags `0x2000` and a two-item list, parses to accounts, flags and the one handle; each of these fails: one trailing byte; one missing byte; flags `0x4000`; `n` larger than the elements present; a list count of `0xFFFFFFFF`.
  - `TestParseControllerEntry_Fixtures`: on each Y11S2 and Y11S3 fixture, every non-empty envelope of `Layout.Channel("Controller")` parses under `ControllerY11S2`, `DetectControllerLayout` returns it, and exactly one prelude block parses as an entry that names at least one header player id.
  - `FuzzParseControllerEntry`: never panics, and on success the consumed length equals the payload length.
- [ ] **Step 2: Run** them. Expected: FAIL (undefined).
- [ ] **Step 3: Implement** the layout of "Observed". The file starts with the attribution comment of spec section 3.6 naming `TestParseControllerEntry_Fixtures`.
- [ ] **Step 4 (only if `R6_DISSECT_CORPUS` holds the Y11S1 fork corpus):** add `ControllerY11S1` from the reference (`format/controller.go` lines 112–273 at `e871d52`) and a corpus test that requires every entry of every Y11S1 round to parse and `DetectControllerLayout` to pick it. If any entry fails, leave the layout out and say so in the PR.
- [ ] **Step 5: Run** `go test ./dissect/wire -count=1` and the fuzz target for 30 seconds. Expected: PASS.
- [ ] **Step 6: Commit** `feat(wire): strict Controller channel entry parser`.

### Task 2: The character tracker

**Files:**
- Create: `dissect/characters.go`, `dissect/characters_test.go`, `dissect/test/characters_test.go`

**Interfaces:**
- Consumes: `wireTracker`, `registerWireTracker`, `wirePass.layout`, `wirePass.prelude`, `wirePass.tl`, `wirePass.characters` (section 01); Task 1.
- Produces: `wirePass.characters` filled (every handle ever assigned → index in `Header.Players`); sidecar entities `{id: handle hex, kind: "character", owner: username, class: "", status: "observed"}`.

Rules: the tracker does its work in `finish`. Collect the Controller prelude entry (the first prelude block that parses under the detected layout and names a header player) and then the stream entries in buffer order. For each element with a non-null character handle whose account is a header player, record `handle → player index`. A handle recorded for two different players is removed and one `ReadWarning` is added. Append one entity per remaining handle and re-sort `Entities` by id, as `buildEntities` does. Register with order 40, `timelineOnly == true`.

- [ ] **Step 1: Write the failing tests.**
  - `TestCharacterTracker` (package `dissect`, synthetic payloads): a prelude entry and two stream entries give three characters; a second handle for the same player gives two entities with that owner; the same handle for two players gives none and one warning; an account that is not in the header is ignored; an undetectable layout gives no entities and no warning.
  - `TestTimeline_Characters` (package `dissect/test`): on each Y11S2 and Y11S3 fixture the sidecar has 10 `character` entities with 10 distinct owners, every owner is a header username, every id has at least one record in the Entity channel, and the list of `player` and `pawn` entities equals the list at the section 01 base.
  - `TestCharacters_Local` (skips unless `R6_DISSECT_REPLAY_DIRS` is set) requires every Controller entry to parse and every header player to own a character in at least 41 of 42 rounds. It also reports distinct-handle counts and the share of kills whose victim's characters have no record more than 2,000 ticks later.
- [ ] **Step 2: Run** them. Expected: FAIL.
- [ ] **Step 3: Implement** `characters.go`.
- [ ] **Step 4: Run** `go test ./... -count=1`. Expected: PASS, no golden diff. If an existing timeline test pins the exact entity list, change that test to compare `player` and `pawn` entities only.
- [ ] **Step 5: Commit** `feat(timeline): character entities from the Controller channel`.

### Task 3: Lab command and README

**Files:**
- Create: `cmd/dissect-lab/cmd_controller.go`; test in `cmd/dissect-lab/main_test.go`
- Modify: `README.md` (one bullet in "Timeline")

- [ ] **Step 1: Write the failing test** `TestRun_Controller`: `dissect-lab controller <lair fixture>` prints one JSON line per element that carries a character handle, with `tick` (0 for the prelude), `player` (P1…P10 by header order, never a username), `flags` and `character`; `--summary` prints one line with `entries`, `parsed`, `layout` and `characters`.
- [ ] **Step 2: Implement** the command (its own `init()`).
- [ ] **Step 3: README bullet:** "`entities` of kind `character` are the world entities players control, linked to the player by the Controller channel. They are not the `pawn` entities, which are HUD objects of the defuser view."
- [ ] **Step 4: Run** the rec-port local gates listed in the run log. Expected: all green.
- [ ] **Step 5: Commit** `feat(lab): controller command; docs: character entities`.
