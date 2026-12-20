# rec-extract 12: Item names Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** The round JSON names the weapon and gadget ids it already carries: `players[].loadoutNames` and
`matchFeedback[].weaponName`, from a public item table shipped as data.

**Architecture:** No wire pass, no channel decoder. An embedded `dissect/data/items.tsv`, taken once from the MIT
`format/catalogs.go` of r6-rec-reverse, is parsed by `dissect/items.go`; `applyLoadouts` and `classifyKillWeapons`
(`dissect/loadout.go`) fill the two new keys.

**Tech Stack:** Go 1.26, standard library only (`embed`).

**Spec:** `docs/superpowers/specs/2026-12-19-rec-extract-design.md` sections 3 (decision 2) and 6.2. Series: 00 index,
01 defect batch, 02 foundation, 03 HUD stats, 04 positions, 05 watching, 06 effects, 07 bomb site, 08 rooms, 09 lookup
tables, 10 pawn state, 11 pings and impacts, **12 item names**.

**Issue:** prestonwillis10/r6-dissect#105.

**Evidence:** survey `O09-id-catalogs.md` (F6–F9), `R06-…-catalogs.md`; counts: a `python3 -I` check over the goldens
at `6d126a6` and `format/catalogs.go`. O09's second, non-public table is not used and is not cited below.

## Global Constraints

- Repo `prestonwillis10/r6-dissect`. Base is `main` (`6d126a6`), like section 01, not the series track. Pass
  `-R prestonwillis10/r6-dissect` to every `gh` call. Never open a PR on `redraskal/r6-dissect`.
- Go is at `~/.local/go/bin` (not on PATH). The module path stays `github.com/redraskal/r6-dissect`.
- Read r6-rec-reverse at `4a3e4cb` as text only; never build, run or import it.
- Edits allowed: `dissect/loadout.go`, `dissect/feedback.go`, and one field on `Player` in `dissect/header.go`. Do not
  edit `dissect/reader.go`, `dissect/round_output.go`, `dissect/timeline.go` or `cmd/dissect-lab/main.go`.
- Contract rules 5–8 do not apply. Rule 9 becomes a provenance header on `items.tsv` plus an r6-rec-reverse entry
  (`4a3e4cb`) in `THIRD_PARTY_NOTICES.md`, new on `main`: reuse the `track/rec-port` copy's intro and licence block.
- Output is additive: existing keys keep value and type; only `loadoutNames` and `weaponName` appear. No committed
  file, PR or issue text names a player by username.
- Before the PR: `go build ./...`, `go vet ./...`, `gofmt -l .`, `go mod tidy -diff`, `staticcheck ./...`,
  `govulncheck ./...`, `GOMEMLIMIT=3GiB go test -p 1 -count=1 ./...`. Never `go test -race`. One PR, merge commit.

## Review Focus

1. **An id the table lacks, or id 0.** The key is omitted, never `""` or a placeholder; a loadout with no named slot
   gets no `loadoutNames` at all. Task 2, `TestLoadoutNames`.
2. **Skopós's ability `386098331518`**, left out of the table (see Scope): `loadoutNames` is present without
   `ability`. Task 2, `TestItemNames_Fixtures`.
3. **A kill by an item outside the killer's loadout** (another player's deployed gadget): `weaponName` comes from the
   id alone; `weaponSlot` is unchanged. Task 2, `TestLoadoutNames`.
4. **`ReadPartial`** runs no `applyLoadouts`: neither key, as no `loadout` today. Task 2, `TestItemNames_Fixtures`.
5. **A checkout that writes CRLF line ends** (Windows) or a BOM: the table still parses; a malformed file fails a
   test, never a read. Task 1, `TestItemsTable`, `FuzzParseItems`.

---

## Observed

At `6d126a6`, counted from the 14 committed goldens under `dissect/test/data/replays/valid/` (Y8S1 to Y11S3):

- 140 players carry `loadout`. Distinct ids: 53 primary, 30 secondary, 13 gadget, 55 ability; 149 in all
  (`133651070258` is a gadget and Sentry's ability; `395972905309`, a shield, is Blackbeard's primary and ability).
- 102 kills carry `weaponID` (44 distinct); all 102 equal an id in the loadout of the kill's `username` and have a
  `weaponSlot`. Each of the 55 ability ids belongs to one operator, and each operator has one ability id.
- `format/catalogs.go` at `4a3e4cb`: `Weapons` (lines 284–374, 144 ids, `{name, category}`), `UniqueGadgets` (lines
  923–1000, 76 ids, name only). No id in both, no empty name; five names on two ids each (old and re-issued icons).
- The table names all 149 fixture ids. Gadget-slot ids are all `gadget`, `frag` or `c4`; 53 of 55 ability ids are
  `UniqueGadgets` rows (not the Sentry and Blackbeard ids above).
- Four ids are left unnamed on purpose. `386098331518`: `catalogs.go` says `PANOPTES`, the reference's own
  `format/items.go` names Skopós's gadget "V10 Pantheon Shells"; our Y11S2 fixture gives Skopós this id.
  `70077334926`: `catalogs.go` says "Explosion", the reference's `format/uids.csv` names the texture
  `Default_Killlog_MapDesc` (a default kill icon). `133651070300` and `420075303436`: left unnamed: sources disagree
  on what this id is. Only `386098331518` is on a fixture; no replay we hold carries `133651070300`.
- Corrected 2026-12-20 from the 42 real rounds: `420075303436` is Rauora's ability (2 player-rounds). The table
  names it "Tupara Quake Charge", which is not the published name of Rauora's gadget, so the name does not fit the
  operator and the id stays unnamed. Striker and Sentry have no ability of their own: their ability slot holds an
  ordinary gadget the player picked (Stun Grenade, Hard Breach Charge, Frag Grenade; Nitro Cell, Barbed Wire), so
  "one ability per operator" holds for every operator but those two. Real rounds: 157 of 159 distinct ids named.

The data file, ids in decimal as the JSON writes them, ascending, tab-separated:

```
# Source: github.com/SorrowXXX/r6-rec-reverse, commit 4a3e4cb, format/catalogs.go, maps Weapons and UniqueGadgets
# Licence: MIT; the project's LICENSE is copied in THIRD_PARTY_NOTICES.md
# Generated: <date>, by reading that file as text
# Checked by: TestItemNames_Fixtures
# Left out: 386098331518 70077334926 133651070300 420075303436 (unnamed on purpose; see the PR)
1366019208	416-C Carbine	ar
...
133651069174	Prisma	unique_gadget
```

## Inferred

- **Certain:** loadout ids and kill `weaponID` share one id space (102 of 102 kills), so one table names both.
- **Likely:** the ids are icon textures, fixed across seasons. **Not checkable from a replay:** whether a name is
  right; the table is trusted as data (README says so), and a replay checks only consistency (Task 2).
- Measured 2026-12-20 on our 42 real rounds (19 Y11S2 build 9838928, 23 Y11S3 build 9950954): see the correction in Observed.

## Scope

- In: `items.tsv` with 216 rows (144 + 76 − 4; an earlier draft said 215, an arithmetic slip): every row of `Weapons` (category as written) and of `UniqueGadgets` (category
  `unique_gadget`), minus the four ids above. Its parser and lookup; the two keys; goldens; README; notices.
- Out: other `catalogs.go` maps (operators, worlds, modes, portraits, archetypes, HUD names, decals, sounds, markers,
  VFX, holsters) and `format/items.go`: no item id our output carries. Categories; Excel; R6Stats ingest.
- One mechanism: an id→name lookup over an embedded table, applied where the ids are written today.
- Names: the table's wording is kept. An id with two names, or whose identity is disputed, is left out and listed in
  the PR as "unnamed on purpose"; a row is added later only when a replay of ours shows the id on an operator and
  slot that fits the name. A fixture id the table lacks stays unnamed and is listed in the PR. Nothing is guessed.

## Acceptance

- `go test ./dissect -run 'TestItemsTable|TestDataProvenance|TestLoadoutNames' -count=1` and
  `go test ./dissect/test -run TestItemNames_Fixtures -count=1`: red today (undefined), green when done.
- `go run . dissect/test/data/replays/valid/Y11S3/custom_lair_plant_stop.rec | jq -r '[.matchFeedback[] |
  select(.weaponID) | .weaponName] | join(", ")'` prints `MPX, P9, SMG-11, 417, P9, 9x19VSN, 417, 417`
  (today: blanks).
- `go run . dissect/test/data/replays/valid/Y11S2/custom_solid_snake.rec | jq -c '.players[] |
  select(.operator.name=="Skopos") | .loadoutNames'` prints `{"primary":"PCX-33","secondary":"P229","gadget":"Impact
  Grenade"}`.
- `GOMEMLIMIT=3GiB go test -p 1 -count=1 ./...` green; the golden diff holds only the two new keys.
- With `R6_DISSECT_REPLAY_DIRS` set, `TestItemNames_Local` passes the fixture checks on every round; no coverage
  floor (not measured): its logged named share goes in the PR body.

## Tasks

### Task 1: The table, its parser and its provenance

**Files:** Create `dissect/data/{items.tsv,embed.go}`, `dissect/items.go`, `dissect/items_test.go`,
`THIRD_PARTY_NOTICES.md`.

**Interfaces:** Produces:
  ```go
  // package data (dissect/data/embed.go): //go:embed items.tsv
  var Items []byte
  // package dissect (dissect/items.go)
  type Item struct{ ID uint64; Name, Category string }
  func parseItems(b []byte) (map[uint64]Item, error)
  func LookupItem(id uint64) (Item, bool) // parsed once; false for 0, an absent id, or an unparsable table
  ```

- [ ] **Step 1: Write the failing tests.**
  - `TestItemsTable`: a synthetic two-row table parses to two `Item`s; with `\r\n` line ends and a leading BOM it
    parses the same. Each of these fails: a row with an empty name; a duplicate id; id `0`; a non-decimal id; two or
    four columns; an empty category. The embedded table parses to 216 rows in ascending id order; it has none
    of `386098331518`, `70077334926`, `133651070300`, `420075303436` (a refresh cannot bring them back silently);
    `1366019496` → `P12`/`pistol`, `133651070288` → `Stun Grenade`, `133651069198` → `G52-Tactical Shield`/`shield`.
  - `TestDataProvenance`: every file in `dissect/data` but `embed.go` opens with `# Source:`, `# Licence:` and
    `# Checked by:` lines, and the test the last one names exists in the module.
  - `FuzzParseItems`: never panics; on success each row has a non-zero id, a name and a category.
- [ ] **Step 2: Run** them. Expected: FAIL (undefined). **Step 3: Generate `items.tsv` once** with a `python3 -I`
  one-liner over `format/catalogs.go` read as text: the two map literals at the lines in Observed, one row per entry,
  sorted by id, minus the four ids, under the header of Observed; the command goes in the PR body. Implement
  `parseItems` (`#` lines skipped) and `LookupItem`.
- [ ] **Step 4: Notices.** r6-rec-reverse, `4a3e4cb`, "item names (`dissect/data/items.tsv`), copied as data from
  `format/catalogs.go`", and its `LICENSE` text. Whichever of this and the track lands second keeps both entries.
- [ ] **Step 5: Run** `go test ./dissect -count=1` and the fuzz target for 30 seconds. Expected: PASS. **Step 6:
  Commit** `feat(dissect): item name table from r6-rec-reverse`.

### Task 2: `loadoutNames` and `weaponName`

**Files:** Modify `dissect/header.go` and `dissect/feedback.go` (one field each), `dissect/loadout.go`, the goldens
under `dissect/test/data/replays/valid/`, `dissect/items_test.go`. Create `dissect/test/items_test.go`.

**Interfaces:** Consumes `LookupItem` (Task 1), `applyLoadouts`, `classifyKillWeapons`. Produces:
  ```go
  type LoadoutNames struct { // each omitted when the id is 0 or not in the table
      Primary   string `json:"primary,omitempty"`
      Secondary string `json:"secondary,omitempty"`
      Gadget    string `json:"gadget,omitempty"`
      Ability   string `json:"ability,omitempty"`
  }
  func (l *Loadout) Names() *LoadoutNames // nil for a nil Loadout or when no slot is named
  // Player, after Loadout:            LoadoutNames *LoadoutNames `json:"loadoutNames,omitempty"`
  // MatchUpdate, after WeaponSlot:    WeaponName   string        `json:"weaponName,omitempty"`
  ```

Rules: `applyLoadouts` sets `LoadoutNames` beside every `Loadout` it sets. `classifyKillWeapons` sets `WeaponName`
on every Kill with a non-zero `WeaponID` before it looks for the killer, so the name never depends on who killed.
The `Loadout` doc comment drops "Names are not resolved" and points to `loadoutNames` and `items.tsv`.

- [ ] **Step 1: Write the failing tests.**
  - `TestLoadoutNames` (package `dissect`): `{Primary: 133651069198, Secondary: 1366019496, Gadget: 133651070288}`
    names three slots and omits `ability`; an all-unknown loadout gives nil; nil gives nil. After
    `classifyKillWeapons`, a Kill with `WeaponID` `133651070294` whose killer's loadout lacks it has `WeaponName`
    `Nitro Cell` and `WeaponSlot` `""`; a Kill with an unknown id has `WeaponName` `""`.
  - `TestItemNames_Fixtures` (package `dissect/test`, every committed fixture): for every kill whose `WeaponID` equals
    a slot of its `Username`'s loadout, `WeaponName` equals that slot's `LoadoutNames` value (102 kills); per operator
    one ability name, except Striker and Sentry, whose every ability id must be a row of category `gadget`, `frag` or
    `c4`; 54 of 55 operators named (Skopós not); every gadget-slot id has category `gadget`, `frag` or
    `c4`; every ability id is a `unique_gadget` row except Striker's, Sentry's and Blackbeard's; 148 of 149 distinct
    ids named;
    after `ReadPartial`, no player has `loadoutNames`.
  - `TestItemNames_Local` (skips unless `R6_DISSECT_REPLAY_DIRS` is set): the kill and ability checks on every round, with
    the same Striker and Sentry rule; the only unnamed ids allowed are `386098331518` (Skopós) and `420075303436`
    (Rauora), each in the ability slot; logs distinct ids per slot, the named share, and each unnamed id with its slot
    and operator.
- [ ] **Step 2: Run** them. Expected: FAIL. **Step 3: Implement** the two fields and the two assignments.
- [ ] **Step 4: Goldens.** `go test ./dissect/test -run TestReader_Read -update`. The diff adds `loadoutNames` to the
  140 players and `weaponName` to the 102 kills; every removed line returns with only a trailing comma added.
- [ ] **Step 5: Run** `go test ./... -count=1` (PASS). **Step 6: Commit** `feat(dissect): loadout and kill weapon names`.

### Task 3: README, PR lists, no lab command

**Files:** Modify `README.md` (the loadout paragraph; one row in "Match feedback fields").

- [ ] **Step 1: README.** Replace "names are not resolved" with: "`loadoutNames` gives each slot's name from
  `dissect/data/items.tsv`, a table copied from r6-rec-reverse (MIT). A replay carries ids, not names, so the names
  are trusted as data and cannot be checked against the game; a slot whose id is not in the table has no name." Add
  the row: "`weaponName` | Kill events. The name of `weaponID` from the same table. Omitted when the id is not in it."
- [ ] **Step 2: No lab command** (names are in the round JSON). PR body: the four ids "unnamed on purpose", each with
  its reason and the add-back rule; ids the table lacks (none on the fixtures); the generation command.
  **Step 3: Run** the pre-PR list. Expected: all green.
  **Step 4: Commit** `docs: item names in the round JSON` (README only; the code is in Tasks 1 and 2).
