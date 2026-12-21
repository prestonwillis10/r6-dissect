# rec-extract 11: Pings and bullet impacts Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** The timeline sidecar lists every player ping and every spotted character (`pings`) and every bullet or blood decal (`impacts`), read from the Marker and Decal channels.

**Architecture:** `dissect/wire` gets two strict entry parsers, `ParseMarkerEntry` and `ParseDecalEntry`, each with one layout that must consume every byte. Two timeline-only trackers (`pings.go` order 85, `impacts.go` order 86) do all their work in `finish`: apply the channel's prelude block first (contract rule 8), then the stream in buffer order, and name players through the header roster and `wirePass.characters`.

**Tech Stack:** Go 1.26, standard library only.

**Spec:** `docs/superpowers/specs/2026-12-19-rec-extract-design.md` sections 3 (rules 5–9), 5, 6.3 (`TimelinePings`, `TimelineImpacts`) and 7. Series: 00 index, 01 defect batch, 02 foundation, 03 HUD stats, 04 positions, 05 watching, 06 effects, 07 bomb site, 08 rooms, 09 lookup tables, 10 pawn state, **11 pings and impacts**.

**Issue:** prestonwillis10/r6-dissect#104

Evidence (private, not for the issue): survey `V5-channels-verified.md` C, D, surprises, reproduce;
`probes/V5-channels/main.go` (`markerProbe`, `decalProbe`), `decal_assets.csv`, `analyze-out.txt`, `analyze2-out.txt`;
`V6-container-verified.md` B (late channels, baselines). V5 counts cover 47 files: the 42 rounds plus the 5 fixtures.
V5 did not apply the Marker or Decal baseline; V6 measured the baseline frames and shapes cited below.

## Global Constraints

- Repo `prestonwillis10/r6-dissect`. Work in a fresh worktree cut from `track/rec-extract` (cut from `main` after the rec-port track has landed). Pass `-R prestonwillis10/r6-dissect` to every `gh` call. Never open a PR on `redraskal/r6-dissect`.
- Go is at `~/.local/go/bin` (not on PATH). The module path stays `github.com/redraskal/r6-dissect`.
- Replay files only. Do not build or run r6-rec-reverse code; read it at `4a3e4cb` as reference text (`format/channels.go`).
- Contract rules 5 (negative control), 6 (exact parse), 7 (season gate), 8 (baselines) and 9 (attribution comment) all apply.
- Do not edit `dissect/timeline.go`, `dissect/round_output.go`, `dissect/stats.go`, `dissect/wirepass.go` or `cmd/dissect-lab/main.go`.
- Output is additive: only the sidecar keys `pings` and `impacts` appear. The round JSON does not change.
- No committed file, PR or issue text names a player by username. Lab output names players P1…P10.
- Before the PR: `go build ./...`, `go vet ./...`, `gofmt -l .`, `go mod tidy -diff`, `staticcheck ./...`, `govulncheck ./...`, `GOMEMLIMIT=3GiB go test -p 1 -count=1 ./...`. Never `go test -race`. One PR, merge commit.

## Review Focus

1. **The first ping or decal of a round lives only in the prelude block**, at the channel's opening frame, not in an envelope. Dropping it, or stamping it tick 0 instead of `ChannelPayload`'s `first`, passes every envelope-only test. Task 3 and Task 4 (fixture ticks 4,590 and 434).
2. **Re-sent and cleared Marker records** double-count pings and spots if output as they come. Task 3 (`TestPingTracker`).
3. **A build whose Marker or Decal layout differs** (Y11S4, the reference's 112-byte Marker record): one entry that does not parse exactly drops that key for the round, with no error and no partial list. Task 3 and Task 4.
4. **A list count that runs past the payload** (`n` u16 or u32, the decal zone count) must be rejected without a large allocation or an out-of-bounds read. Task 1 and Task 2 fuzz tests.
5. **Readers taking `impacts[].victim` for a shooter, or blood decals for hits on a player**: no record names a shooter, and blood decals sit on the world surface. Task 5 README bullet.

---

## Observed

Measured on 47 files: our 42 real rounds (19 Y11S2 build 9838928, 23 Y11S3 build 9950954) plus the 5 committed Y11 fixtures, which are byte copies of 5 of those rounds (so 5 rounds count twice). Channel ids in wire order: Marker `26b9c2c1`, Decal `5f87976f`. All integers little-endian; ids below are wire-order hex.

```
marker entry  = [n u16] n × ping(55 B) [m u16] m × tracked(42 B)      len == 2 + 55n + 2 + 42m
ping    +0  x, y, z f32 (m, z up)   +12 4 B unread
        +16 ref [8]   flag 0: the pinger's account (Header.Players[i].ID); flag != 0: a character handle
        +24 target type [8]   0, or an icon asset id (the type of thing pinged)
        +32 flag u32 (0 player ping; 1, 2 spot)   +36 audience u32 (3 attack, 4 defense, 5 all, 0)
        +40 source u32   +44 number u32 (1..5 on player pings, 0 on spots)   +48 kind u32 (3, 6, 1, 2)
        +52 cleared u8   +53 2 B unread
tracked +0  action u32 (1, 2, 3)    +4 38 B unread
decal entry   = [n u32] n × decal(82 B) [ [z u32] z × zone ]           zone list only when bytes remain; exact end
decal   +0  target handle [8]   +8 asset [8] (u32 at +12 is the family)   +16 16 B unread
        +32 x, y, z f32 (m)     +44 normal x, y, z f32 (unit)              +56 26 B unread
zone    = [action u8] 1 → 28 more bytes | 0 → 12 more bytes | else fail
```

- **Marker:** 1,432 of 1,432 entries parse exactly, all with the 55-byte record (0 with the reference's 112-byte record). Byte-shuffled control: 22 of 1,432 parse (short payloads). 1,417 records, 1,342 unique by (ref, target, position, kind, flag, cleared): 75 re-sends (5 %); an entry mostly carries one record, not the whole list. 408 records have `cleared != 0`. Second list: 180 records, action 1: 72, 2: 72, 3: 36.
- **Pingers:** flag 0 on 667 records; `ref` is a header account 667 of 667; audience is the pinger's side 667 of 667 (attack → 3: 402, defense → 4: 265). Kinds on flag 0: 3 (485), 1 (158), 2 (24).
- **Spots:** flag 1 (114) or 2 (636), all kind 6; `ref` is a character handle (Controller link) 750 of 750. Audience 3: 273 (defender spotted), 4: 107 (attacker spotted), 5: 357, 0: 13.
- **Target type:** non-zero on 223 records (all 158 kind 1, all 24 kind 2, 41 of 485 kind 3); 0 of 223 are entity handles; 28 distinct values, icon asset ids such as `226ae81230000000` (drone icon), `fe69e81230000000`, `16d6cc0c3f000000` (deployable shield).
- **Pings per player-round:** 263 of 470 player-rounds have a unique non-cleared ping: 1 (105), 2 (66), 3 (44), 4–13 (48).
- **Decal:** 18,236 of 18,236 entries parse exactly; shuffled control 0 of 18,236. 32,840 decals, 18 zone records; the normal is a unit vector on 32,840 of 32,840; no decal has a zero target.
- **Asset families** (u32 at +12): 2: 30,715 (bullet: material × blocked / penetrated / exit, e.g. `525f7f4d02000000` concrete blocked 9,933, `455f7f4d02000000` wood penetrated 1,157, `445f7f4d02000000` wood exit 881); 3: 1,231 (`4ceb1cf503000000` blood spatter); 6: 430 (`3ee9390e06000000` blood trail); 88: 362, 92: 71, 93: 30, 104: 1 (unnamed). 49 distinct assets.
- **Targets:** bullet decals: 1,137 on a character, 3,983 on another entity, 25,595 on a handle with no Entity record. Blood spatter and blood trail: **0** on a character (1,661 decals). The 1,137 on characters use only `fe5e7f4d02000000` (687), `fd5e7f4d02000000` (437), `fc5e7f4d02000000` (13); that player is downed or killed within 1 s in 50.7 % (random-tick control under 5 %).
- **Baselines:** Marker and Decal start late on every Y11 file (47 of 47), and the baseline (prelude block) is non-empty and comes before the first envelope: Marker 4,590 against the first envelope 9,162 on `custom_clubhouse_short`; Decal 434 against 859 on `custom_early_plant`. The Marker baseline has the entry shape: 59 bytes, `n = 1` on `custom_early_plant` (whose 13 stream entries are 59 bytes each); 114 bytes, `n = 2` on `custom_lair_plant_stop`.

## Inferred

- **Certain:** the two layouts; on flag 0 `ref` is the pinger, on flag != 0 the spotted character; the target type is a type id, not an entity; a bullet decal whose target is a character means that player was hit. No field names a shooter or a spotter.
- **Likely:** `cleared != 0` is the removal of a ping (the reference: set exactly when the position is zero); family 2 is bullets and 3, 6 blood.
- **Guess:** families 88, 92, 93 and 104 are gadget or explosion marks; the 42-byte records are tracked-marker lifecycles (reference: create / remove / update).
- **Not shown:** the Decal baseline's shape (only its frame was measured); spot durations (clear pairing); who spotted; Y11S4; output size per round beyond the means below.
- **Output size:** means per round from the counts above: about 30 Marker records (fewer events once re-sends and clears go) and about 700 decals. At roughly 150 JSON bytes an impact, about 100 KB per round (estimate, not measured).

## Scope

- In: `wire.ParseMarkerEntry`, `wire.ParseDecalEntry`; the pings tracker (order 85) and impacts tracker (order 86); `pings` and `impacts` in the sidecar; `dissect-lab marker`. `impacts` keeps every decal (bullet, blood and unnamed), because wallbang counts and hit places need all three families. `TimelinePing.player` is `omitempty` in the contract: a spot has no pinger.
- Out: names of materials and icons (section 09 lookup); shooter attribution; spot durations; the 42-byte list and zone records in the output; the 112-byte Marker record; the Sound channel.
- One mechanism: strict entry parse, baseline first, then the stream in buffer order.

## Acceptance

- `go test ./dissect/wire -run 'TestParse(Marker|Decal)Entry' -count=1` and `go test ./dissect/test -run 'TestTimeline_(Pings|Impacts)' -count=1` are red today (undefined) and green when done.
- `go run . --timeline /tmp/tl dissect/test/data/replays/valid/Y11S3/custom_clubhouse_short.rec >/dev/null && jq '.pings.events[0].tick, ([.pings.events[] | select(.kind=="spot" and has("player"))] | length)' /tmp/tl/custom_clubhouse_short.timeline.json` prints `4590` then `0`.
- The integration fixture test pins the observed spot counts and verifies that omitting character links from the Marker tracker fails the positive fixture cases.
- On the same file, `jq '[.impacts.events[] | select(.victim) | .asset] | unique'` prints a subset of `["fc5e7f4d02000000","fd5e7f4d02000000","fe5e7f4d02000000"]`.
- `GOMEMLIMIT=3GiB go test -p 1 -count=1 ./...` is green with no golden diff in `dissect/test/data`.
- With `R6_DISSECT_REPLAY_DIRS` set to the maintainer's rounds, `TestPingsImpacts_Local` reads those 42 rounds plus the 5 Y11 fixtures, the same 47 files as "Observed", in which 5 rounds are byte copies and count twice; it reproduces these exact floors, stream entries only: Marker 1,432 / 1,432 parsed, 1,417 records, 1,342 unique, 667 pings with a header pinger, 750 spots on a character; Decal 18,236 / 18,236, 32,840 decals, 1,137 on a character, 0 blood decals on a character. It also requires the baseline of both channels to parse on 47 of 47.

## Tasks

### Task 1: `wire.ParseMarkerEntry`

**Files:** Create `dissect/wire/marker.go`, `dissect/wire/marker_test.go`

**Interfaces:**
- Consumes: `wire.Layout.Channel`; `func (p Prelude) ChannelPayload(b []byte, l Layout, channel string) (payload []byte, first uint32, ok bool)` (section 02: `first` is the channel's opening frame).
- Produces:
  ```go
  type MarkerRecord struct {
      X, Y, Z    float32
      Ref        Handle  // +16: account bytes (Flag 0) or a character handle
      TargetType [8]byte // +24
      Flag, Audience, Source, Number, Kind uint32
      Cleared    byte
  }
  func (m MarkerRecord) Account() uint64 // Ref as a little-endian u64
  type MarkerEntry struct { Records []MarkerRecord; Actions []uint32 }
  func ParseMarkerEntry(p []byte) (MarkerEntry, bool)
  ```

- [ ] **Step 1: Write the failing tests.**
  - `TestParseMarkerEntry_Synthetic`: a 101-byte entry (one ping: flag 0, kind 3, number 2, account `0807060504030201`, position (1.5, −2, 3), audience 3; one 42-byte record with action 1) parses to those values and `Actions == [1]`; `[0 0 0 0]` parses to an empty entry; each fails: one trailing byte; one byte short; `n = 2` with one record; a 112-byte record with `n = 1`; fewer than 4 bytes.
  - `TestParseMarkerEntry_Fixtures`: on each Y11S2 and Y11S3 fixture every non-empty Marker envelope parses; the baseline parses with `n = 1` on `custom_early_plant` and `n = 2` on `custom_lair_plant_stop`; `ChannelPayload`'s `first` for Marker is 4,590 on `custom_clubhouse_short` (a consumer check; section 02 pins it). Negative control: payloads shuffled with seed 1 parse for at most 5 % of entries, and no shuffled record with flag 0 carries a header account.
  - `FuzzParseMarkerEntry`: never panics; on success `len(p) == 2 + 55·len(Records) + 2 + 42·len(Actions)`.
- [ ] **Step 2: Run** them. Expected: FAIL (undefined).
- [ ] **Step 3: Implement** the layout of "Observed". The file opens with the rule 9 attribution naming `TestParseMarkerEntry_Fixtures`.
- [ ] **Step 4: Run** `go test ./dissect/wire -count=1` and the fuzz target for 30 s. Expected: PASS.
- [ ] **Step 5: Commit** `feat(wire): strict Marker channel entry parser`.

### Task 2: `wire.ParseDecalEntry`

**Files:** Create `dissect/wire/decal.go`, `dissect/wire/decal_test.go`

**Interfaces:**
- Produces:
  ```go
  type DecalRecord struct {
      Target     Handle  // +0
      Asset      [8]byte // +8
      X, Y, Z    float32 // +32
      NX, NY, NZ float32 // +44
  }
  func (d DecalRecord) Family() uint32 // u32 at +12: 2 bullet, 3 blood spatter, 6 blood trail on our files
  type DecalEntry struct { Decals []DecalRecord; Zones int }
  func ParseDecalEntry(p []byte) (DecalEntry, bool) // n <= 4096, z <= 32 (caps; real maxima not measured)
  ```

- [ ] **Step 1: Write the failing tests.**
  - `TestParseDecalEntry_Synthetic`: two decals with no zone list (168 bytes) parse to their targets, assets, positions and normals; one decal plus a zone list of an action-1 and an action-0 zone (132 bytes) gives `Zones == 2`; each fails: zone action 2; `z = 33`; `n = 4097`; 1 to 3 bytes after the decals; one trailing byte after a zone list; `n` larger than the decals present.
  - `TestParseDecalEntry_Fixtures`: every non-empty Decal envelope and the Decal baseline of every Y11 fixture parse; `ChannelPayload`'s `first` for Decal is 434 on `custom_early_plant` (a consumer check; section 02 pins it). Negative control: shuffled payloads parse for at most 1 % of entries, and every payload shifted by one byte fails.
  - `FuzzParseDecalEntry`: never panics; on success the walk ends at `len(p)`.
- [ ] **Step 2: Run** them. Expected: FAIL. **Step 3: Implement** with the rule 9 attribution. If the Decal baseline does not parse on all 5 fixtures, stop and report: its shape is not measured.
- [ ] **Step 4: Run** the package and the fuzz target for 30 s. Expected: PASS. **Step 5: Commit** `feat(wire): strict Decal channel entry parser`.

### Task 3: The pings tracker

**Files:** Create `dissect/pings.go`, `dissect/pings_test.go`, `dissect/test/pings_test.go`; Modify `dissect/timeline_pings.go` (comments only)

**Interfaces:**
- Consumes: `registerWireTracker`, `wirePass.layout`, `.prelude`, `.characters` (order 40), `.tl`, `Reader.frameSecondsAt`; Task 1.
- Produces: `p.tl.Pings`; `func pingsFrom(entries []markerAt, players []Player, characters map[wire.Handle]int, seconds func(uint32) (float64, bool)) []TimelinePing` with `type markerAt struct{ tick uint32; e wire.MarkerEntry }`.

Rules: register order 85, timeline-only; `hud` is a no-op. In `finish`: return when `p.tl == nil` or the round has no Marker channel; parse the baseline from `ChannelPayload(p.r.b, p.layout, "Marker")` (tick = its `first`) and every non-empty envelope; if any fails, leave `Pings` nil. Walk records in that order; drop a record whose key (ref, target type, position bits, kind, flag, cleared) was seen before; drop cleared records. Flag 0 and `ref` a header account → `ping` with `player` and `targetType` (when non-zero). Flag != 0, kind 6 and `ref` in `characters` → `spot` with `victim`, no `player`. Anything else is skipped. An empty list means the channel was read and held nothing.

- [ ] **Step 1: Write the failing tests.**
  - `TestPingTracker` (synthetic): a baseline ping at 50 comes first with tick 50; a re-send at 120 is dropped; its cleared copy at 200 adds nothing; a flag-2 kind-6 record on a character gives a `spot` naming that character's owner; a kind-1 ping keeps its target type as `226ae81230000000`; an unknown account and an unknown handle are skipped.
  - `TestTimeline_Pings` (fixtures): the earliest event on `custom_clubhouse_short` has tick 4,590; every `ping` player and `spot` victim is a header username; no `spot` has a player; no target type is a character handle; one entry corrupted by one trailing byte leaves `pings` absent and the round JSON unchanged.
- [ ] **Step 2: Run.** Expected: FAIL. **Step 3: Implement.** **Step 4: Run** `go test ./... -count=1`. Expected: PASS.
- [ ] **Step 5: Commit** `feat(timeline): pings and spots from the Marker channel`.

### Task 4: The impacts tracker

**Files:** Create `dissect/impacts.go`, `dissect/impacts_test.go`, `dissect/test/impacts_test.go`, `dissect/test/pings_impacts_local_test.go`; Modify `dissect/timeline_impacts.go` (comments only)

**Interfaces:** Consumes as Task 3, plus Task 2. Produces `p.tl.Impacts`; `func impactsFrom(entries []decalAt, players []Player, characters map[wire.Handle]int, seconds func(uint32) (float64, bool)) []TimelineImpact`.

Rules: register order 86 (85 is pings; orders are unique), timeline-only, same baseline-then-stream and all-or-nothing rules. One event per decal, retaining repetitions and stream order: `asset` and `entity` as wire-order hex, `victim` only when the target is in `characters`, whatever the asset. Zone records are not output.

- [ ] **Step 1: Write the failing tests.**
  - `TestImpactTracker` (synthetic): a baseline decal precedes the stream; a decal on a character names its owner as victim; a blood-family decal on a map handle has no victim; a zone-only entry adds nothing.
  - `TestTimeline_Impacts` (fixtures): the earliest event on `custom_early_plant` has tick 434; every victim is a header username; no family 3 or 6 decal has a victim.
  - `TestPingsImpacts_Local` (skips unless `R6_DISSECT_REPLAY_DIRS` is set): the floors in "Acceptance", logged and required.
- [ ] **Step 2: Run.** Expected: FAIL. **Step 3: Implement.** **Step 4: Run** the full list in Global Constraints. Expected: PASS.
- [ ] **Step 5: Commit** `feat(timeline): bullet and blood impacts from the Decal channel`.

### Task 5: Lab command and README

**Files:** Create `cmd/dissect-lab/cmd_marker.go`, `cmd/dissect-lab/cmd_marker_test.go`. Modify `README.md` ("Timeline").

- [ ] **Step 1: Write the failing test** `TestRun_Marker`: `dissect-lab marker <clubhouse fixture>` prints one JSON line per Marker record and per decal with `channel`, `tick`, `baseline`, raw fields, and `player`/`victim` as P1…P10, never a username; `--summary` prints one line per channel with `entries`, `parsed`, `records`, `unique`, `baselineParsed`, `shuffledParsed`.
- [ ] **Step 2: Implement** the command (its own `init()`). The lab is package `main`: it uses only `dissect/wire` (Tasks 1–2, `ChannelPayload`) and exported `dissect` API (the reader's `Header` for P1…P10 by header order, and `dissect.Timeline` entities of kind `character` to map a handle to its owner); no unexported tracker code.
- [ ] **Step 3: README bullet:** "`pings` lists player pings (`player`, position, `targetType`: the type of thing pinged) and spots (`victim`: whose character was marked; the spotter is not recorded). `impacts` lists every bullet and blood decal with its asset, place and the handle it landed on; `victim` is set only when that handle is a player's character. No record names a shooter, and blood decals sit on the world surface, not on the player hit."
- [ ] **Step 4: Run** the list in Global Constraints. Expected: all green.
- [ ] **Step 5: Commit** `feat(lab): marker command; docs: pings and impacts`.
