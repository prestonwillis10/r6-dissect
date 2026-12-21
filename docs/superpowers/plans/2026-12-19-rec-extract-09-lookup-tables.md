# rec-extract 09: Lookup tables (floors, room cells, site key) Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** The timeline sidecar gives each player a room on rounds whose HUD writes no room text, a floor for every
position sample, and the bomb site a language-independent name, each marked `"lookup"`.

**Architecture:** Three embedded data files under `dissect/data/` with provenance headers; a timeline-only tracker
(order 90) looks up, in `finish`, what 04, 07 and 08 wrote. Floors and sites are derived from our rounds by the lab.

**Tech Stack:** Go 1.26, standard library only (`embed`).

**Spec:** `docs/superpowers/specs/2026-12-19-rec-extract-design.md` sections 3 (decision 2), 5, 6.3 and 7. Series:
00 index, 01 defect batch, 02 foundation, 03 HUD stats, 04 positions, 05 watching, 06 effects, 07 bomb site, 08 rooms,
**09 lookup tables**, 10 pawn state, 11 pings and impacts, 12 item names.

**Issue:** prestonwillis10/r6-dissect#102

Evidence: survey `V1` test 5, `V3` A4 and C (`probes/V3-places/results/`), `V5` B; leads `R04` F2–F6, `O10` F5–F10.
A non-public source (per-map floor heights and bomb positions) was read and not copied; it states no licence.

## Global Constraints

- Repo `prestonwillis10/r6-dissect`; worktree from `track/rec-extract` after 04, 07, 08 merged; `-R` on every `gh`
  call; never a PR on `redraskal/r6-dissect`. Go at `~/.local/go/bin`. Replay files only; reference read at `4a3e4cb`.
- **Operator gate.** Commit today: `room_cells.txt` (MIT), our own `floors.tsv` and `sites.tsv`. Nothing from the
  contributor's tables (floors, bomb ids, items) until the operator records the owner's permission on the issue.
- Contract rules 7 (lookups only where section 04 wrote positions) and 9 (attribution in `lookups.go`). Output fields
  are declared by section 02; this section only fills them. Shared-file edits: `dissect/data/embed.go`,
  `TestDataProvenance`, `THIRD_PARTY_NOTICES.md`, `README.md`. Never `timeline*.go`, `round_output.go`, `stats.go`,
  `wirepass.go`, `cmd/dissect-lab/main.go`. Lab tests go in `cmd/dissect-lab/cmd_lookups_test.go`.
- Additive keys: `rooms.changes[]` with `status: "lookup"`, `rooms.floors`, `bombSite.site`, `bombSite.siteStatus`,
  `bombSite.bombs[].room`. Round JSON unchanged. No username in any committed file, PR or issue; lab prints P1…P10.
- Before the PR: `go build ./...`, `go vet ./...`, `gofmt -l .`, `go mod tidy -diff`, `staticcheck ./...`,
  `govulncheck ./...`, `GOMEMLIMIT=3GiB go test -p 1 -count=1 ./...`. Never `go test -race`. One PR, merge commit.

## Review Focus

1. **A round with HUD room text** (Y11S2) gets no lookup room change: observed and looked-up names never mix. Task 4.
2. **A reworked map** has a new world id; every table is keyed by `Header.Map`, so an unknown id gets nothing. Tasks 1–3.
3. **Doorways and stairs:** per-sample lookups can flip rooms or floors. Task 1 logs flips; Task 2 merges close modes.
4. **A dead player's body** sends positions for seconds after the kill: nothing after the death tick. Task 4.
5. **A malformed data file** fails the tests, never a read. Fuzz targets of Tasks 1–3 and `TestDataProvenance`.

---

## Observed

Measured on our 42 real rounds (19 Y11S2 build 9838928, 23 Y11S3 build 9950954), four maps.

```
room_cells.txt (github.com/SorrowXXX/r6-rec-reverse 4a3e4cb, cmd/recexport/, 7,405 lines, MIT by the repo LICENSE)
  map <name>                    10 maps, among them LairY10, NighthavenLabsY10, FortressY10, ClubHouseY10
  room <name>                   numbered from 0
  <c|f> <floor(z/1.5)> <floor(y/s)> <x0>:<room>[*<run>] ...   c: s = 1 m; f: s = 0.5 m, only where it differs
lookup(x, y, z of the feet): fine cell, else coarse cell, else the nearest coarse cell of the same z layer within
  ±2 cells in x and y (horizontal distance to the cell centre), else none
```

- **Floors.** Pawn z modes (0.1 m bins): Lair 27.25 / 31.25 / 35.25 / 39.25; Nighthaven 27.95 / 32.35 / 36.75 / 41.35;
  Fortress 22.65 / 27.05 / 31.45; Clubhouse −4.45 / 4.35 / 8.25, its ground floor split into −0.45 and +0.45. Each mode
  is within one bin of a walk height in a table supplied by a contributor (permission pending). Samples within 0.3 m of
  a round's five largest modes: min 66.7 %, median 90.9 %. Parked z ≤ −90 never on a pawn.
- **Room names.** Y11S2 HUD body rooms read `<floor> <name>` (`B`, `1F`, `2F`, `EXT`). Lair 71 distinct, 71 in the
  room-cell table; Nighthaven 63, 62 in it (`2F Lobby` missing). Y11S3: 0 non-empty names in 23 rounds.
- **Bombs.** Exactly 2 of a map's 8 bomb entities are active in 42 of 42 rounds; each site string has one fixed pair
  (12 strings, 12 pairs); Lair keeps its ids from Y11S2 to Y11S3. Of the 24 active bombs, looked up at z + 0.3 m, 23 give
  a name of the header site string; one Lair bomb falls between cells.
- **Not measured:** room-cell agreement with the HUD body room at samples; floor label against the room prefix.

## Inferred

- **Certain:** geometry and bomb ids are fixed per world id across Y11S2 and Y11S3 (same Lair ids, same z modes).
  **Likely:** room cells hold on Y11S3 for the same world id (23 of 24 bombs resolve). **Guess:** the lookup agrees
  with the HUD room away from doors (Task 1 measures it). Not shown: other maps, Y11S4, non-English recordings.

## Scope

- In: `dissect/data/{room_cells.txt,floors.tsv,sites.tsv}`, parsers and lookups, the order-90 tracker that fills
  `rooms.floors`, `bombSite.site`/`siteStatus` and `bombs[].room` (declared by section 02), `dissect-lab lookups`, and
  three exported accessors: `RoomAt`, `FloorAt`, `LookupCoverage` (Task 1, 2, 5).
- Out: **item names** are section 12. **Effect names** are not in this series (`format/uids.csv` at `4a3e4cb`, Chisel
  names, MIT: 183 of 361 FX assets on our rounds). Maps we lack (operator gate).
- One mechanism: a table lookup keyed by `Header.Map`, applied in `finish` to what earlier trackers wrote.

## Acceptance

- `go test ./dissect -run 'TestRoomCells|TestFloors|TestSites|TestDataProvenance|TestLookupsTracker' -count=1` and
  `go test ./dissect/test -run TestTimeline_Lookups -count=1`: red today (undefined), green when done.
- `go run . --timeline /tmp/tl dissect/test/data/replays/valid/Y11S3/custom_fortress_plant.rec -o /tmp/r.json && jq -r
  '.bombSite.site, .bombSite.siteStatus, ([.rooms.changes[]|select(.status=="lookup")]|length>0)'
  /tmp/tl/custom_fortress_plant.timeline.json`
  prints the `site` of `/tmp/r.json`, `lookup`, `true` (when Task 1's gate passed; otherwise `false`).
- `GOMEMLIMIT=3GiB go test -p 1 -count=1 ./...` green, no golden diff in `dissect/test/data`.
- With `R6_DISSECT_REPLAY_DIRS` set: `TestRoomCells_Local` and `TestFloors_Local` at the floors Tasks 1 and 2 record;
  `TestSites_Local` 42 of 42 rounds keyed and at least 23 of 24 bombs in a room of their site. The room-cell probe
  measured 97.71 % on 33,674 samples, so the acceptance floor is 97 % after passing the 90 % task gate.
  The shipped floor table has 11 replay-derived levels on four maps. It covers 81.21 % of alive
  action-phase samples within 0.3 m. Its lowest round measured 63.56 %, so the table's floor is 63 %.
  The five-mode statistics in Observed are the earlier per-round probe.

## Tasks

### Task 1: Room cells, and the measurement that sets their floor

**Files:** Create `dissect/data/room_cells.txt`, `dissect/lookups.go`, `dissect/lookups_test.go`,
`dissect/test/lookups_local_test.go`. Modify, from section 12: `dissect/data/embed.go`, the file of
`TestDataProvenance`, `THIRD_PARTY_NOTICES.md` (room cells, `4a3e4cb`). One absent: 12 has not landed; stop, report.

**Interfaces:** Produces:
```go
// dissect/data/embed.go gains: //go:embed of room_cells.txt floors.tsv sites.tsv → var RoomCells, Floors, Sites []byte
func parseRoomCells(b []byte) (map[Map]*roomGrid, error) // names via Map.String(); "Oregon" also 434715462383
func (g *roomGrid) at(x, y, z float32) (string, bool)
func roomCellsFor(m Map) (*roomGrid, bool)                // parsed once
func RoomAt(m Map, x, y, z float32) (string, bool)        // exported, for the lab and dissect/test
```

- [ ] **Step 1: Write the failing tests.**
  - `TestRoomCells_Synthetic`: a two-room block gives the fine cell over its coarse cell, a coarse cell, the nearest
    coarse cell 2 cells away, nothing 3 away, nothing one layer up; fail: unknown map, a cell before any `map`, a room
    index past the list, a run `*0`, a non-numeric key.
  - `TestRoomCells_Embedded`: 10 maps; `LairY10` has 73 rooms; each Y11S2 fixture body room but `2F Lobby` is in it.
  - `TestDataProvenance` (extend): it also covers `room_cells.txt`, `floors.tsv`, `sites.tsv` (same three header keys).
  - `FuzzParseRoomCells`: never panics; on success every room index is in range.
  - `TestRoomCells_Local` (skips without `R6_DISSECT_REPLAY_DIRS`): every Y11S2 character sample before its owner's
    death, by `RoomAt`, against that player's last observed body room at or before the tick. Logs per map: samples,
    agreed %, unresolved %, wrong room on the same floor prefix %, flips per minute.
- [ ] **Step 2: Run.** Expected: FAIL (undefined). **Step 3: Implement.** Copy `cmd/recexport/room_cells.txt` byte for
  byte below a header (source, `4a3e4cb`, MIT, "learned by that project from Y11S1 and Y11S2 replays", checked by
  `TestRoomCells_Local`). `lookups.go` carries the rule 9 comment naming `TestRoomCells_Synthetic`.
- [ ] **Step 4: Measure.** Run `TestRoomCells_Local`; write the overall agreed %, rounded down, into the test as its
  floor and the PR body. Under 90 % (a chosen gate, not a measurement): stop, report, ship Task 4 without lookup rooms.
- [ ] **Step 5: Commit** `feat(dissect): room-cell table from r6-rec-reverse and its lookup`.

### Task 2: Floors derived from our rounds

**Files:** Create `dissect/data/floors.tsv`, `cmd/dissect-lab/cmd_lookups.go`, `cmd_lookups_test.go`; Task 1's tests.

**Interfaces:** Produces `type floorLevel struct{ ZLo, WalkZ float32; Label string }` (lowest `ZLo` −Inf), `parseFloors(b
[]byte) (map[Map][]floorLevel, error)`, `floorAt(levels []floorLevel, z float32) (floorLevel, bool)`, exported
`func FloorAt(m Map, z float32) (label string, walkZ float32, ok bool)`.

`dissect-lab lookups floors <rounds…>` (package `main`, exported output only: `Timeline` positions, `character`
entities, events, rooms, and `Header`): per map, pawn z of alive action-phase samples in 0.1 m bins; modes holding at
least 5 % of samples; modes under 1.5 m apart merge (larger kept); `ZLo` = midpoint to the level below. Label = most
common non-`EXT` prefix of the observed body room (Y11S2) or of `dissect.RoomAt` (others) within 0.3 m; else `EXT`.

- [ ] **Step 1: Write the failing tests.** `TestFloors_Synthetic`: levels 0 / 4 / 8 give `floorAt(-50)` and
  `floorAt(1.99)` level 0, `floorAt(2.0)` 1, `floorAt(100)` 2; unsorted rows, a repeated map block, NaN fail.
  `FuzzParseFloors` never panics. `TestFloors_Embedded`: four maps, walk heights within 0.1 m of the modes in Observed,
  one Clubhouse level between −0.5 and +0.5. `TestFloors_Local` (`dissect/test`): per round, the share of alive
  action-phase pawn samples within 0.3 m of a `FloorAt` walk height; logs label against observed room prefix (Y11S2).
  `TestRun_LookupsFloors` (lab): on the five fixtures, one row per level, no usernames.
- [ ] **Step 2: Run.** Expected: FAIL. **Step 3: Implement**; generate `floors.tsv` from the 42 rounds (header: derived
  by `dissect-lab lookups floors`, checked by `TestFloors_Local`). Run `TestFloors_Local`; its floor is the measured
  lowest per-round share, rounded down (not measured today; five modes gave min 66.7 %). **Step 4: Run.** Expected:
  PASS. **Step 5: Commit** `feat(dissect): floor table derived from our own positions`.

### Task 3: Site key from our rounds

**Files:** Create `dissect/data/sites.tsv`; modify `cmd_lookups.go` (`lookups sites`), its test, Task 1's test files.

**Interfaces:** Consumes (the lab, exported) `BombSite.Bombs[].Entity`, `Header.Map`, `Header.Site`. Produces
`type siteKey struct{ Map Map; Lo, Hi string }`, `newSiteKey(m Map, a, b string) siteKey` (sorts),
`parseSites(b []byte) (map[siteKey]string, error)` (rows: map id, entity, entity, site string).

- [ ] **Step 1: Write the failing tests.** `TestSites_Synthetic`: `newSiteKey(m, b, a) == newSiteKey(m, a, b)`; the
  pair under another map misses; one entity, equal entities, or two strings for one key fail. `FuzzParseSites` never
  panics. `TestRun_LookupsSites` (lab): on the five fixtures each printed row is a row of `data.Sites`.
- [ ] **Step 2: Run.** Expected: FAIL. **Step 3: Implement**; generate `sites.tsv`. **Step 4: Run.** Expected: PASS.
  **Step 5: Commit** `feat(dissect): site key table from our rounds`.

### Task 4: The lookups tracker

**Files:** Create `dissect/test/lookups_test.go`; modify `dissect/lookups.go` (the tracker), `dissect/lookups_test.go`.

**Interfaces:** Consumes `p.tl` Positions, Entities (`character`), Events, Rooms, BombSite; `p.r.Header.Map`. Fills
(declared by section 02) `TimelineRooms.Floors`, `TimelineBombSite.Site`/`.SiteStatus`, `TimelineBomb.Room`. Produces
`func newLookupsTracker(p *wirePass) wireTracker`, order 90, `timelineOnly == true`, `hud` a no-op.

Rules in `finish`: no positions or no table → that key absent. Per player, samples in tick order up to the death tick
(the earliest `Kill` whose `target` is the player or `Death` whose `actor` is the player). A `body` room change
(`status: "lookup"`) when the room differs from the last (unresolved samples keep it), only if `Rooms` has no
`observed` non-empty room. A floor change per level change. Bomb room at z + 0.3 m. Sorted by tick, then player.

- [ ] **Step 1: Write the failing tests.** `TestLookupsTracker` (synthetic): a player walking through rooms A, B, C and
  up one floor gets 3 room and 2 floor changes, none after the death tick; with one observed room change, no lookup room
  change but the floor changes; an unknown map, nothing and no warning. `TestTimeline_Lookups`: Y11S3 fixtures, every
  player has a lookup room change (if Task 1's gate passed), each a room of the map; Y11S2 fixtures, none; all five,
  `bombSite.site` equals the round JSON `site` and a bomb room is named in it. `TestSites_Local` (`dissect/test`):
  `bombSite.site` equals `Header.Site` in 42 of 42 rounds; at least 23 of 24 distinct active bombs have such a `room`.
- [ ] **Step 2: Run.** Expected: FAIL. **Step 3: Implement.** **Step 4: Run** `go test ./... -count=1`. Expected: PASS.
  **Step 5: Commit** `feat(timeline): rooms, floors and site name by lookup`.

### Task 5: Lab summary and README

**Files:** Modify `dissect/lookups.go` (adds `func LookupCoverage(m Map) (rooms, floorLevels, siteKeys int)`),
`cmd/dissect-lab/cmd_lookups.go`, `cmd/dissect-lab/cmd_lookups_test.go`, `README.md`.

- [ ] **Step 1:** `TestRun_LookupsSummary`: `dissect-lab lookups summary <rec>` prints one line: `map`, `rooms`,
  `floorLevels`, `siteKeys` (`LookupCoverage`), `site`, `lookupRooms`, `floorChanges` (the `Timeline`). Implement it.
  **Step 2: README bullet** (Timeline): "`rooms.changes` with `status: \"lookup\"`, `rooms.floors` and `bombSite.site`
  come from tables in `dissect/data`; each file names its source." **Step 3:** run the pre-PR list. **Step 4: Commit**
  `feat(lab): lookups command; docs: lookup tables`.
