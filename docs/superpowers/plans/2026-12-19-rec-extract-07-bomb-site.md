# rec-extract 07: Bomb-site entities and the planted flag Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** The timeline sidecar names the round's two active bomb entities (entity, slot, position) and says
whether the replay marked the defuser planted, read from the Entity channel, in `bombSite`.

**Architecture:** Byte parsers in `dissect/wire/bomb.go` read the bomb's 43-byte record and its component
updates. A timeline-only Entity tracker (order 75) keeps the matched bombs and the global field on the active
two, and `finish` writes `Timeline.BombSite`. The active pair plus `Header.Map` is a site key with no text.

**Tech Stack:** Go 1.26, standard library only.

**Spec:** `docs/superpowers/specs/2026-12-19-rec-extract-design.md` sections 3, 4, 5 (order 75), 6.3, 7, 8.
Series: 00 index, 01 defect batch, 02 foundation, 03 HUD stats, 04 positions, 05 watching, 06 effects,
**07 bomb site**, 08 rooms, 09 lookup tables, 10 pawn state, 11 pings and impacts. Evidence (private): survey
`V3-places-verified.md` A, F, open questions 1–2; `probes/V3-places/` (`a_bomb_records.py`,
`results/a2_bomb_records.jsonl`, `run.sh`); leads `R04` F9, `O10` F9. "(byte search)": my regex over the 47
buffers in scratchpad `v3/dump/` and a recount of `a2` by update shape.

**Issue:** prestonwillis10/r6-dissect#100

## Global Constraints

- Repo `prestonwillis10/r6-dissect`. Work in a fresh worktree cut from `track/rec-extract` (cut from `main`
  after the rec-port track has landed). Pass `-R prestonwillis10/r6-dissect` to every `gh` call. Never open a
  PR on `redraskal/r6-dissect`.
- Go is at `~/.local/go/bin` (not on PATH). The module path stays `github.com/redraskal/r6-dissect`.
- Replay files only. Do not build or run r6-rec-reverse code; read it at `4a3e4cb` as reference text
  (`format/entity_ecs.go`, `DecodeBombDefuserState`). Needs section 02 (`dissect/timeline_bombsite.go`,
  `PlantedSeconds` included) and rec-port 06 (`Reader.frameSecondsAt`) on the track.
- Contract rules 5 (Task 1), 6 in this form: every Entity record on a matched bomb of every Y11 fixture is
  recognised (Task 2), 7 (Task 2) and 9 (Task 1). Rule 8 does not apply (Entity is not in its list).
- Do not edit `dissect/timeline.go`, `dissect/round_output.go`, `dissect/stats.go`, `dissect/wirepass.go`,
  `dissect/time.go`, `dissect/defuse.go` or `cmd/dissect-lab/main.go`.
- Output is additive: only the sidecar key `bombSite` (`bombs[]` with `entity`, `slot`, `x`, `y`, `z`;
  `planted`; `plantedTick`; `plantedSeconds`). The round JSON does not change.
- No committed file, PR or issue text names a player by username.
- Before the PR: `go build ./...`, `go vet ./...`, `gofmt -l .`, `go mod tidy -diff`, `staticcheck ./...`,
  `govulncheck ./...`, `GOMEMLIMIT=3GiB go test -p 1 -count=1 ./...`. Never `-race`. One PR, merge commit.

## Review Focus

1. **Plant done after the round was decided:** `planted: false` beside our event. Task 2 local test, Task 3.
2. **Slot read as A/B:** slot order ignores the site string. Task 2 `TestTimeline_BombSite`, Task 3 README.
3. **Non-bomb modes, builds before 9838928:** no key, no Entity pass. Task 2 `TestBombSiteTracker_Gates`.
4. **The component on another entity** (the defuser) never sets `planted`. Task 2 `TestBombSiteTracker`.
5. **Malformed bytes** are rejected without reading past the slice. Task 1 fuzz targets.

---

## Observed

Measured on our 42 real rounds (19 Y11S2 build 9838928, 23 Y11S3 build 9950954), four maps. Offsets in
`wire.Record.Payload`; ids in wire order.

```
long record    L = 47, tag 60 73 85 FE, payload 43 bytes, in the Entity stream at tick 2..10
  [0:2]   C0 1F                      mask 0x80|0x40, sub 0x1F
  [2:14]  x, y, z f32 (metres)       [14:18] 00 00 00 00
  [18:34] not checked                [34:38] 01 00 C0 00 on active bombs, 00 00 C0 00 on the others
  [38:43] component body: 07 <active 00|01> FF <slot 01|02> 00
component body = [mask u8, bits 0x0F only] + 1 byte per set bit, in order
                 0x01 active, 0x02 round flag, 0x04 slot, 0x08 global field g   + [00]
update record  payload = [40] + component body, on the same entity
  40 08 g 00        g = global field        40 02 00 00   round flag 00 (round end)
  40 0A 00 g 00     both                    80 08 00 80|C0   another form, undecoded, ignored
```

- Long record: 1 per bomb, 8 per round, 42 of 42; no other entity, and nothing in the 9 Y8/Y9 fixtures,
  matches (byte search). 2 active in 42 of 42, always slots 1 and 2; 4 bombs of each slot per map (byte
  search). Active pair = header site string 42 of 42 (12 strings, 12 pairs). Slot and position per entity
  fixed (32 of 32 entities, 376 records; Lair across seasons). Of 23 resolved active bombs, slot 1 is the
  string's first name in 13 and the second in 10.
- Updates (byte search): `40 08 g 00` 1,164 in 42 rounds; `40 02 00 00` 72 in 36; `40 0A 00 g 00` 12 in the
  other 6; `80 08 00 80|C0` 8. g seen: `00 01 03 07 08 09`.
- g bit `0x02`: set in 7 of 7 rounds with a plant completed in-round, in no other, never cleared. Unset where
  our `DefuserPlantComplete` (tick 47947) followed the round-end update (47940). Bit `0x04`: 2 rounds, ~2,000
  ticks after a plant, no completed disable. No detonation or completed disable in the corpus.
- Corrections to the measurement: the `80 08` form is in 2 rounds, not 1. The prelude holds a 131-byte
  `62 73 85 FE` record, not a copy of the long record. 12 updates are the 5-byte `40 0A 00 g 00` form.
- Committed fixtures (slot 1 first; positions to 0.001 m):

| Fixture | Slot 1 | Slot 2 | Planted |
|---|---|---|---|
| Y11S2 `custom_early_plant` | `acbdd65961000000` (70.2, 3.59, 32.3) | `21c4d65961000000` (64.5, 15.71, 32.3) | tick 12148 |
| Y11S2 `custom_solid_snake` | `b1d5d65961000000` (36.7, 0.2, 36.7) | `a3d9d65961000000` (47.3, -3.7, 36.7) | tick 17514 |
| Y11S3 `custom_clubhouse_short` | `8e5ea2ce5e000000` (-58.098, 87.471, 4.303) | `a94da2ce5e000000` (-57.85, 79.367, 4.302) | no |
| Y11S3 `custom_fortress_plant` | `550a46e05c000000` (-62.03, 84.93, 27.0) | `531d46e05c000000` (-51.97, 83.3, 27.0) | tick 45865 |
| Y11S3 `custom_lair_plant_stop` | `aa6e3a4c61000000` (56.3, 6.1, 35.2) | `3e763a4c61000000` (83.097, 6.193, 35.202) | no |

## Inferred

- **Certain:** the record is a map bomb; the active pair is the site; g bit `0x02` = plant completed in-round.
- **Likely:** the component layout is general (the reference's reading, fits our records); `QuickMatchBomb`
  rounds carry the same records (none measured).
- **Guess:** g `0x01` "site discovered", `0x08` "defuser dropped" (untested); `0x04` "disabled" not supported.
- **Not shown:** slot 1 = in-game A; detonation; completed disable; Y11S4; other maps; the `80 08` form; the
  gap between `plantedTick` and our `DefuserPlantComplete` (Task 2 logs it).

## Scope

- In: the wire parsers; the tracker; `bombSite` (Bomb, QuickMatchBomb, from 9838928); `dissect-lab bombsite`.
- Out: A/B, site or room names and the site key itself (section 09); the win condition (section 01); g bits
  other than `0x02`; detonation or disable states; the defuser entity; the prelude record; the round JSON.
- One mechanism: the bomb component body on the bomb's own Entity records.

## Acceptance

- `go test ./dissect/wire ./dissect ./dissect/test -run 'Bomb' -count=1`: red today (undefined), green when done.
- `go run . --timeline /tmp/tl dissect/test/data/replays/valid/Y11S2/custom_early_plant.rec >/dev/null &&
  jq -c '[.bombSite.bombs[] | .entity, .slot] + [.bombSite.planted, .bombSite.plantedTick]'
  /tmp/tl/custom_early_plant.timeline.json` prints `["acbdd65961000000",1,"21c4d65961000000",2,true,12148]`.
- `go test ./... -count=1` is green with no golden diff.
- `TestBombSite_Local` (`R6_DISSECT_REPLAY_DIRS`): 42 of 42 rounds with `bombSite`, 8 bombs; 12 strings/pairs;
  one slot per entity; `planted` in exactly 7 rounds, all with our event; exactly 1 with the event, unplanted.

## Tasks

### Task 1: Bomb record and component parsers

**Files:**
- Create: `dissect/wire/bomb.go`, `dissect/wire/bomb_test.go`, `dissect/test/bombsite_test.go`

**Interfaces:**
- Produces:
  ```go
  type BombComponent struct{ Mask, Active, RoundFlag, Slot, Global byte } // field valid if its mask bit set
  func ParseBombComponent(b []byte) (BombComponent, bool)            // consumes b exactly
  type BombRecord struct{ Active bool; Slot int; X, Y, Z float32 }
  func ParseBombRecord(tag [4]byte, p []byte) (BombRecord, bool)     // the 43-byte record
  func ParseBombUpdate(tag [4]byte, p []byte) (BombComponent, bool)  // [40] + component body
  ```

Rules: `tag[0] == 0x60`. Record: `len(p) == 43`, `C0 1F`, `p[14:18]` zero, `p[38:]` of mask exactly `0x07`,
flag `FF`, slot 1 or 2. Update: `p[0] == 0x40`, component in `p[1:]`. Active above 1 always fails.

- [ ] **Step 1: Write the failing tests.**
  - `TestParseBombComponent`: `07 01 FF 02 00` gives mask 7, active 1, flag FF, slot 2; `08 03 00` gives g 3;
    `0A 00 09 00` gives flag 0, g 9; each fails: `17 …` (bit 0x10), `08 03` (no tail), `08 03 01`,
    `07 02 FF 01 00` (active 2), one trailing byte, empty.
  - `TestParseBombRecord_Synthetic`: a built record gives (1.5, -2, 3), active, slot 1; each fails: tag `62`,
    length 42 and 44, `C0 1E`, a non-zero byte in 14..17, slot 0 and 3, round flag 00.
  - `TestParseBombRecord_Fixtures` (package `dissect/test`, via `wire.DecodeMovement`): on each Y11 fixture
    8 entities match, each once, 2 active with slots 1 and 2, the table's values; control (rule 5): each
    record payload rotated by one byte matches 0 times on every fixture.
  - `FuzzParseBombComponent`, `FuzzParseBombRecord`, `FuzzParseBombUpdate`: never panic; a component that
    parses consumed exactly its input.
- [ ] **Step 2: Run** them. Expected: FAIL (undefined).
- [ ] **Step 3: Implement** `wire/bomb.go`, starting with the rule 9 comment naming the fixture test.
- [ ] **Step 4: Run** `go test ./dissect/wire ./dissect/test -run Bomb -count=1`, each fuzz target 30 s. PASS.
- [ ] **Step 5: Commit** `feat(wire): bomb record and component parsers`.

### Task 2: The bomb-site tracker

**Files:**
- Create: `dissect/bombsite.go`, `dissect/bombsite_test.go`. Modify: `dissect/test/bombsite_test.go`

**Interfaces:**
- Consumes: `entityTracker`, `registerWireTracker`, `wirePass.r`, `wirePass.tl`, `Reader.frameSecondsAt`,
  `Header.GameMode`, `Header.CodeVersion`, `Bomb`, `QuickMatchBomb`, `Y11S2`, `wire.Handle.String`; Task 1.
- Produces:
  ```go
  func newBombSiteTracker(p *wirePass) wireTracker // an inert type without entity() when gated off
  func (t *bombSiteTracker) entity(tick uint32, rec wire.Record)
  func (t *bombSiteTracker) finish(p *wirePass)
  ```

Rules: on only for `Bomb` or `QuickMatchBomb` with `CodeVersion >= Y11S2`. `entity` tests the 43-byte shape
before any map lookup; keeps the first long record per handle (a different second one drops the handle); for
known handles, keeps the earliest tick with g bit `0x02` and whether any g was read. Earlier updates and the
`80 08` form are ignored. `finish` writes `p.tl.BombSite` only if `p.tl != nil`, exactly 2 bombs are active
with slots 1 and 2, and a g was read on them: `Bombs` in slot order, `Planted`/`PlantedTick` from the active
pair only, `PlantedSeconds` from `frameSecondsAt`. Otherwise no key and no warning.

- [ ] **Step 1: Write the failing tests.**
  - `TestBombSiteTracker` (synthetic): 8 bombs, active slots 2 then 1, `40 08 01 00`@100, `40 08 03 00`@200,
    `40 02 00 00`@300 → slot 1 first, planted at 200; `40 0A 00 09 00` alone → not planted; bit 0x02 only on
    an inactive bomb or an unknown handle → not planted; g `03`, `07`, `01` (synthetic detonation and disable
    sequences) → planted at the `03`; `80 08 00 80` changes nothing; three active, one active, two of slot 1,
    or no g read → no key.
  - `TestBombSiteTracker_Gates`: Hostage, SecureArea, Y11S1 → no key, tracker lacks `entityTracker`.
  - `TestTimeline_BombSite` (package `dissect/test`): each Y11 fixture has the table's bombs, slots, positions
    (0.001 m), `planted` and `plantedTick`, and `plantedSeconds` when planted; every Entity record on its 8
    matched bombs is the long record or an accepted update (rule 6).
  - `TestBombSite_Local` (needs `R6_DISSECT_REPLAY_DIRS`): Acceptance floors; logs plantedTick − our event.
- [ ] **Step 2: Run** them. Expected: FAIL.
- [ ] **Step 3: Implement** the tracker; register with order 75, `timelineOnly == true`.
- [ ] **Step 4: Run** `go test ./... -count=1`. Expected: PASS, no golden diff.
- [ ] **Step 5: Commit** `feat(timeline): bomb-site entities and the planted flag`.

### Task 3: Lab command and README

**Files:**
- Create: `cmd/dissect-lab/cmd_bombsite.go`, `cmd/dissect-lab/cmd_bombsite_test.go`
- Modify: `README.md` (one bullet in "Timeline", after section 06's)

- [ ] **Step 1: Write the failing test** `TestRun_BombSite`: `dissect-lab bombsite <early_plant fixture>` prints
  one JSON line with `map` (418119057546), `gamemode` and the sidecar's `bombSite`; `--updates` adds one line
  per Entity record on the two active bombs (`tick`, `entity`, `len`, `payload` hex): 10 on this fixture.
- [ ] **Step 2: Implement** the command (own `init()`; the lab's `readRound` gives the exported
  `dissect.Timeline`; `wire.DecodeMovement` for `--updates`; no unexported `dissect` function).
- [ ] **Step 3: README bullet:** "`bombSite` lists the round's two active bomb entities (id, slot 1 or 2,
  position) and whether the replay marked the defuser planted. The slot is not A or B and carries no name.
  A plant can appear in the Timeline events without a planted tick in the bomb state. The corpus has a case whose event follows the final round update."
- [ ] **Step 4: Run** the Global Constraints list. Expected: all green.
- [ ] **Step 5: Commit** `feat(lab): bombsite command; docs: bombSite key`.
