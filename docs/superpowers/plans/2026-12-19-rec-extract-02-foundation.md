# rec-extract 02: Foundation (HUD players, attacker spawn, output declarations, names) Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Declare every output field of the series, bind HUD objects to header players, name the HUD ids later sections need, find a channel's prelude block, and fix the attacker spawn.

**Architecture:** A tracker at order 15 (not timeline-only) keeps its own `wire.Graph` over the HUD prelude block and stream and binds `PlayerViewModel` objects to `Header.Players` by account id; any HUD object resolves to a player by an ancestor walk. A tracker at order 16 uses it to overwrite attacker spawns. `wire` gains the named-id table and a registry read of the file prefix, which maps prelude blocks to channels.

**Tech Stack:** Go 1.26, standard library only.

**Spec:** `docs/superpowers/specs/2026-12-19-rec-extract-design.md` sections 3 (decision 1, rules 7–9), 4, 5, 6.1 (`players[].spawn`), 6.2, 6.3 and 7. Evidence (private): survey `V2-hud-verified.md` A–D and `probes/V2-hud/confirmed-names.csv`, `V3-places-verified.md` D and `probes/V3-places/results/d_votes.txt`, `V6-container-verified.md` B and `probes/V6-container/v6-all.jsonl.gz`. Series: 00 index, 01 defect batch, **02 foundation**, 03 HUD stats, 04 positions, 05 watching, 06 effects, 07 bomb site, 08 rooms, 09 lookup tables, 10 pawn state, 11 pings and impacts.

**Issue:** prestonwillis10/r6-dissect#96 (the foundation) and #94 (attacker spawn); the PR closes both.

## Global Constraints

- Repo `prestonwillis10/r6-dissect`. Work in a fresh worktree cut from `track/rec-extract` after it includes the section 01 fix on main (#90 receiver rule fixed); it depends on 01 and on rec-port 01, 03 and 06. Pass `-R prestonwillis10/r6-dissect` to every `gh` call. Never open a PR on `redraskal/r6-dissect`.
- Go is at `~/.local/go/bin` (not on PATH). The module path stays `github.com/redraskal/r6-dissect`.
- Replay files only. Do not build or run r6-rec-reverse code; read it at `4a3e4cb` as reference text.
- Contract rules 5, 6 and 9 do not apply (no channel decoder ships here); rule 7 (season gate) and rule 8 (baselines: Task 3 provides the lookup) do.
- This section alone edits `dissect/wirepass.go`, `dissect/timeline.go`, `dissect/stats.go`, `dissect/header.go`, `dissect/player.go`, `dissect/characters.go` and `dissect/wire/prelude.go`. It does not edit `dissect/round_output.go`, `dissect/reader.go` or `cmd/dissect-lab/main.go`.
- Output is additive except one value: `players[].spawn` of attackers. No new key is ever written by this section; the declared keys stay absent until sections 03–11 fill them.
- No committed file, PR or issue text names a player by username. Tests compare usernames, never print them.
- Before the PR: `go build ./...`, `go vet ./...`, `gofmt -l .`, `go mod tidy -diff`, `staticcheck ./...`, `govulncheck ./...`, `GOMEMLIMIT=3GiB flock /home/prest/r6-dissect-worktrees/.rec-extract-test.lock go test -p 1 -count=1 ./...`. Never `go test -race`. One PR, merge commit.

## Review Focus

1. **An account id that binds badly** (two header players with one id, an id of 0, one handle carrying two accounts, a HUD account not in the header): nothing is bound for it and nothing panics. Task 4 synthetic test.
2. **A spawn input that is unusable**: a vote value that is not text (the field also carries 8-byte string ids, 1-byte and empty values), a round whose clock shows no Action phase, or an attacker with no vote object: nothing is written and the classic spawn stays. Task 5 synthetic test.
3. **A panic inside the Controller link at construction**: only the link is lost (no character entities, one warning); every other tracker's output stays. Task 4 Step 2b, `TestCharacters_LinkPanic`.
4. **A file prefix the registry read does not fit** (container v7, row count unequal to prelude blocks, a truncated history backing, a truncated registry row): `ChannelPayload` returns ok false, no error. Task 3 synthetic and fuzz tests.
5. **Names with a second CRC match** (`6D5B6D3E` also hashes `ShowTegulated`, `E788F6A5` also `TopBannedWeights`): they stand only because a fixture test shows their behaviour. Task 4 `TestHUDNames_Behaviour`.

---

## Observed

Measured on our 42 real rounds (19 Y11S2 build 9838928, 23 Y11S3 build 9950954), HUD decoded with the owner rule of #90:

```
PlayerViewModel object (class 2759E897), one per player, all ten written in the HUD prelude block
  EED445C8  u64   == Header.Players[i].ID
  07949BDC  text  == that player's header username
  977DEC49  ref → vote object (class ED2C6469)
                    AF9899CA  value; when text, the spawn the player's vote shows; rewritten on each change
```

- The prelude block alone binds 10 objects to 10 distinct header players in 42 of 42 rounds; every bound object has class `2759E897`; `EED445C8` equals the header id in 420 of 420; `07949BDC` agrees in 42 of 42 rounds.
- Attacker spawn today is the first vote value (210 of 210 attackers). The last text value at or before the Action phase tick differs for 61 of 210 (36 of 95 Y11S2, 25 of 115 Y11S3); 11 of those 61 print `RANDOM` today. Two independent checks side with the last value every time: the HUD body room at action start (36 of 36, Y11S2) and positions 1 s after action start (attackers under 5 m apart share it 88 of 88, against 59 of 88 today; over 30 m apart differ 242 of 242, against 198 of 242). No defender's vote has more than one value.
- On the five committed Y11 fixtures the change is: `custom_early_plant` RANDOM→Park, Helipad→Park twice, Generator→Helipad; `custom_solid_snake` Generator→Helipad; `custom_clubhouse_short` none; `custom_fortress_plant` Garden→Stable; `custom_lair_plant_stop` Gate→Shooting Range, Dock→Lift.
- File prefix (version 8): prelude block *i* is registry row *i* on 48 of 48 version-8 files (Y9S1, Y11S2, Y11S3); our trial-parse picks for HUD and Controller land on the registry row of that kind in every one. The HUD block index ranges 0 to 9. Our `Layout.Channels` order (stream order) equals registry order in 0 of 48 (checked over the per-file dump). So only the registry names a block.

```
prefix   = "dissect\0" [ver u32 = 8] [label str] [first u32] [last u32] [n u64] (key str, value str)×n
           [opaque u64] [n u32] time×12 B  [n u32] aux×20 B  [n u32] history×24 B
           [n u32] history dir×36 B  history backings (sum of the dir rows' sizes)  [n u32] registry×25 B
registry = [key u64] [kind u32 = CRC-32 of "<Name>Channel"] [first u32] [last u32] [flag u8] [bid u32]
dir row  = [bid u32] [off u64] [size u64] [16 B]
```

- The registry row's `first` equals the frame of the stream's opening record in 544 of 544 streams. It is 0 for channels that exist from the start and later for late channels: the Marker baseline of `custom_clubhouse_short` is at frame 4,590 (first Marker envelope 9,162), the Decal baseline of `custom_early_plant` at 434 (first envelope 859). Every late channel's baseline is non-empty and precedes its first envelope (140 of 140).
- Aux and history rows are 0 on every file; a late channel (Marker, Decal) holds its first state only in its baseline: `custom_lair_plant_stop` Marker baseline 114 bytes starting `02 00`, `custom_early_plant` 59 bytes.
- HUD names: of 484 field ids, 440 reproduce as the CRC-32 of a name in the reference's `data/hashes.csv`; 40 of its rows have a second name with the same CRC. 45 names behave as named on our rounds.

## Inferred

- **Certain:** `EED445C8` on a `2759E897` object is the account the object stands for; the last vote text at or before the Action phase is the attacker's spawn.
- **Likely:** registry row order is the format's rule for prelude blocks, on every version-8 build.
- **Guess:** the "free u32" at bytes 33..36 of our 45-byte channel header may carry the same opening frame; not checked, and not used (Task 3 Step 1 logs it).
- **Guess:** `RANDOM` is the vote's value until the attacker picks a spawn.
- Not shown: Y11S4 and later; Y11S2 builds before 9838928; history rows; a recording whose first frame is not 0; a round with no Action phase.

## Scope

- In: the declarations of contract 6.2 and 6.3; `wire/hudnames.go` with 25 names; `ParseRegistry`, `Prelude.Registry` and `ChannelPayload`; the `hudPlayers` tracker and `wirePass.players`; the attacker spawn tracker; `dissect-lab hud`.
- Out: any value for the declared keys (03–11); the site rule (agrees 42 of 42); defender spawn; rooms (08); names that pass only the CRC (`977DEC49`, `ED2C6469`, `AF9899CA` stay numbers with a comment).
- One mechanism: binding a HUD object to a header player by account id and an ancestor walk.

## Acceptance

- Red today (undefined), green when done: `go test ./dissect/wire -run 'TestHUDNames|Registry|ChannelPayload' -count=1`, `go test ./dissect -run 'TestOutputDeclarations|TestHUDPlayers|TestHUDNames_Behaviour|TestSpawn' -count=1`, `go test ./cmd/dissect-lab -run TestRun_HUD -count=1`.
- `go run ./cmd/dissect-lab hud --summary dissect/test/data/replays/valid/Y11S3/custom_lair_plant_stop.rec` prints `{"players":10,"bound":10,"boundFromPrelude":10,…}`.
- `GOMEMLIMIT=3GiB flock /home/prest/r6-dissect-worktrees/.rec-extract-test.lock go test -p 1 -count=1 ./...` is green; `git diff --stat` on `dissect/test/data` shows four changed Y11 `.rec.json` goldens after testing all five fixtures, with exactly 8 changed `spawn` values (list in Observed).
- With `R6_DISSECT_REPLAY_DIRS` set, `TestHUDPlayers_Local` requires 42 of 42 rounds with 10 bound from the prelude, and `TestSpawn_Local` requires 210 of 210 attackers resolved, 61 changed, 0 defenders changed.

## Tasks

### Task 1: Output declarations

**Files:** Create: `dissect/stats_hud.go`, `dissect/timeline_{health,watching,effects,bombsite,rooms,pawnstate,pings,impacts}.go`, `dissect/output_decl_test.go`. Modify: `dissect/header.go`, `dissect/stats.go`, `dissect/timeline.go`.

**Interfaces:** Produces every type and field of contract 6.2 and 6.3 verbatim, in the files it names: `Team.ResultCode *int \`json:"resultCode,omitempty"\``; `PlayerRoundStats.HUD *PlayerHUDStats \`json:"hud,omitempty"\``; `Timeline` gains `Health … Impacts` after `Reinforcements`, in contract order. That includes the fields other sections fill later: `PlayerHUDStats.AbilityUses`, `TimelineEffect.HasPosition`, `TimelineBombSite.PlantedSeconds`, and section 09's `TimelineRooms.Floors` with type `TimelineFloorChange` (in `timeline_rooms.go`), `TimelineBombSite.Site` and `SiteStatus`, and `TimelineBomb.Room`. Hand-over to section 03: `Player` gains an unexported `hud *PlayerHUDStats` (`json:"-" deep:"-"`); `dissect/stats_hud.go` adds `func (r *Reader) hudStatsOf(i int) *PlayerHUDStats` (returns `r.Header.Players[i].hud`, nil until 03 sets it from its tracker's `finish`), and `PlayerStats` sets `HUD: r.hudStatsOf(i)` in its row. The doc comment `// TimelinePositions is reserved for a later plan and always nil today.` becomes "TimelinePositions is the entity position samples, filled by section 04; positions name the entity, the player is entities[].owner." `Header.TimestampLocal` ships with section 01; add it with the contract's tag only if 01 did not. `omitempty` goes on every `*float64`, `*uint32`, on `TimeSeconds`, `StartSeconds`, `EndSeconds`, `EndTick`, `DurationSeconds`, `PlantedTick`, `PlantedSeconds`, and on `TimelineEffects.Hits`, `TimelineEffect.Entity`, `TimelinePing.Player`, `TimelinePing.TargetType`, `TimelinePing.Victim`, `TimelineImpact.Entity`, `TimelineImpact.Victim`, `TimelineRooms.Floors`, `TimelineBombSite.Site`, `TimelineBombSite.SiteStatus`, `TimelineBomb.Room`; on no other field.

- [ ] **Step 1: Write the failing tests.** `TestOutputDeclarations_NoNewKeys`: a `Team`, a `PlayerRoundStats` and a `Timeline` with the new fields at their zero value marshal with none of the keys `resultCode`, `hud`, `health`, `watching`, `effects`, `bombSite`, `rooms`, `pawnState`, `pings`, `impacts`. `TestOutputDeclarations_Tags`: by reflection over the 20 new types, every field's tag is its lower-camel name, with `,omitempty` on exactly the list above, and field order as in the contract (`abilityUses` after `gadgetsUsed`, `plantedSeconds` after `plantedTick`). `TestHUDStatsHook`: a `Player.hud` set by hand appears as `stats[i].hud` in `PlayerStats`; unset, the key is absent.
- [ ] **Step 2: Run** `go test ./dissect -run TestOutputDeclarations -count=1`. Expected: FAIL (undefined).
- [ ] **Step 3: Implement** the declarations; each type file holds only its types and a doc comment naming the section that fills it; reword the `TimelinePositions` comment as above.
- [ ] **Step 4: Run** `GOMEMLIMIT=3GiB flock /home/prest/r6-dissect-worktrees/.rec-extract-test.lock go test -p 1 -count=1 ./...`. Expected: PASS, no golden diff.
- [ ] **Step 5: Commit** `feat(output): declare the rec-extract round and timeline fields`.

### Task 2: Named HUD ids

**Files:** Create: `dissect/wire/hudnames.go`, `dissect/wire/hudnames_test.go`.

**Interfaces:** Produces:
```go
type HUDName struct {
	ID          [4]byte // wire order
	Name        string
	Class       bool   // a class id; false for a field id
	Origin      string // where the name came from
	ConfirmedBy string // the test that shows the behaviour the name implies
}
var HUDNames []HUDName
func HUDNameByName(name string) (HUDName, bool)
// one exported FieldID or ClassID per entry: FieldOnlinePlayerID, ClassPlayerViewModel, FieldHealth, …
```
Entries (origin: r6-rec-reverse `data/hashes.csv` at `4a3e4cb`, replay statistics, unless marked):
- `TestHUDPlayers_Fixtures`: `2759E897` PlayerViewModel (class), `EED445C8` OnlinePlayerID, `07949BDC` ReplayUserName.
- `TestHUDNames_Behaviour`: `4154DCC4` PlayerLifeVM, `0C98C63F` PlayerLifeViewModel (class), `252676C9` Health, `1149A672` MaxHealth, `E788F6A5` PlayerLifeState, `99FC61D9` DamageTakenEvent, `E8D1E539` PlayerLoadoutVM, `9327A12B` PrimaryWeaponVM, `03994083` SecondaryWeaponVM, `4CD6A0C7` OperatorAbilityVM, `D890B5F7` SecondaryGadgetVM, `1ED17FD6` PrimaryAmmoVM, `AF99E10B` WeaponAmmoViewModel (class), `77CA96DE` AmmoInWeapon, `6D5B6D3E` AmmoLeft, `400AC829` TotalAmmo, `56F5440A` MagazineSize, `F8885FD5` IsReloading, `14D1BD4F` Ammo, `3EB243DC` MaxAmmo, `31B1ADA0` Team0RoundState and `F16E2361` Team1RoundState (origin: the executable, per the reference's notes).

- [ ] **Step 1: Write the failing test** `TestHUDNames_CRC`: for each of the 25 entries the little-endian bytes of `crc32.ChecksumIEEE(Name)` equal `ID`; names and ids are unique; every exported variable equals its entry; `Origin` and `ConfirmedBy` are non-empty and `ConfirmedBy` is one of the two test names above.
- [ ] **Step 2: Run** `go test ./dissect/wire -run TestHUDNames -count=1`. Expected: FAIL (undefined).
- [ ] **Step 3: Implement** the table; a comment above it states decision 1 and that a CRC match alone is no name.
- [ ] **Step 4: Run** the test. Expected: PASS.
- [ ] **Step 5: Commit** `feat(wire): named HUD ids confirmed by behaviour`.

### Task 3: Registry and `Prelude.ChannelPayload`

**Files:** Modify: `dissect/wire/prelude.go`, `dissect/wire/prelude_test.go`, `dissect/header.go` (an unexported `registry []wire.RegistryRow` field on `Header`, tagged `deep:"-"`, set in `readHeader` while `r.b` is still the raw file, as `ParseFrameTable` is), `dissect/wirepass.go` (`wireLayout` attaches it).

**Interfaces:** Consumes: `frameTableCursor` (`wire/frametable.go`), `channelNames`, `Layout.Channel`. Produces:
```go
type RegistryRow struct{ Kind string; Key uint64; First, Last uint32 } // Kind "" when the CRC is unknown
func ParseRegistry(raw []byte) ([]RegistryRow, bool)      // the prefix layout of Observed; raw file bytes
// Prelude gains: Registry []RegistryRow // row i describes block i; nil when not read or not fitting
func (p Prelude) WithRegistry(rows []RegistryRow) Prelude // sets Registry only when len(rows) == len(p.Blocks)
                                                          // and every Kind is non-empty and distinct
func (p Prelude) ChannelPayload(b []byte, l Layout, channel string) (payload []byte, first uint32, ok bool)
// the payload of the block whose row is channel, and that row's First (the channel's opening frame);
// ok false when Registry is nil or l has no such channel
```

- [ ] **Step 1: Write the failing tests.** `TestParseRegistry_Synthetic`: a prefix with two pairs, three time entries, one history row with a 5-byte backing and three registry rows gives kinds `HUD`, `Controller`, `""` and their `First`; each fails: version 7, a truncated registry row, registry count 65, a history size past the end. `TestParseRegistry_Fixtures`: on every Y11 and the Y9S1 fixture the row count equals the prelude blocks and every kind is named; on Y8 fixtures it fails. `TestChannelPayload_Fixtures`: on every Y11 fixture the HUD block is `DecodePreludeTLV`'s and the Controller block is `LinkControllers(...).PreludeBlock`; the Marker payload is 114 bytes starting `02 00` on `custom_lair_plant_stop` and 59 bytes on `custom_early_plant`; `first` is 0 for HUD and Controller on every Y11 fixture, 4,590 for Marker on `custom_clubhouse_short` and 434 for Decal on `custom_early_plant`, and for every channel it is at or before the channel's first envelope tick; a mismatched row count and a channel absent from `l` return ok false. `TestChannelHeaderFreeWord` (logs only, decides nothing shipped): for each fixture channel, whether header bytes 33..36 equal the registry `first`; the result goes in the PR body. `FuzzParseRegistry`: never panics.
- [ ] **Step 2: Run** `go test ./dissect/wire -run 'Registry|ChannelPayload' -count=1`. Expected: FAIL.
- [ ] **Step 3: Implement**; `first` comes only from the registry row, never from the channel header: without a registry there is no baseline and no frame. Counts are bounded (registry ≤ 64 rows, aux and history ≤ 65,536) and every read checked.
- [ ] **Step 4: Run** the tests, the fuzz target for 30 s, and `GOMEMLIMIT=3GiB flock /home/prest/r6-dissect-worktrees/.rec-extract-test.lock go test -p 1 -count=1 ./...`. Expected: PASS.
- [ ] **Step 5: Commit** `feat(wire): registry read of the file prefix; Prelude.ChannelPayload`.

### Task 4: `hudPlayers` (order 15)

**Files:** Create: `dissect/hudplayers.go`, `dissect/hudplayers_test.go`, `dissect/hudnames_behaviour_test.go`. Modify: `dissect/wirepass.go` (`players *hudPlayers`; a panic in it sets `p.players = nil`), `dissect/characters.go`, `dissect/characters_test.go`.

**Interfaces:** Consumes: `registerWireTracker`, `preludeFinisher`, Task 2 names. Produces the contract API (`graph`, `playerObject`, `playerOf`) and `func newHUDPlayers(p *wirePass) wireTracker`.

Rules: off (`p.players` nil) when `CodeVersion < Y11S2`. Every token goes to the graph. A value token of `FieldOnlinePlayerID` with 8 bytes binds its `Object` to the one header player with that non-zero id. A handle given two accounts is dropped with one `ReadWarning`; an id held by two header players binds no one. The class check (`ClassPlayerViewModel`) is made at query time. `playerObject` returns the first handle bound; `playerOf` returns the player of `obj` or of its nearest bound ancestor (`Graph.Ancestor`, 16 steps). `preludeDone` records how many players are bound.

- [ ] **Step 1: Write the failing tests.** `TestHUDPlayers` (synthetic): one bound object, its child and grandchild resolve to the player; an unknown account, a wrong class and a chain of 17 steps do not; a handle with two accounts gives no binding and one warning; duplicate header ids bind no one; `CodeVersion` Y11S1 gives nil. `TestHUDPlayers_Fixtures`: on each Y11 fixture 10 bound after the prelude, 10 distinct handles, and the `FieldReplayUserName` text on each equals the bound player's header username. `TestHUDNames_Behaviour`, on the five Y11 fixtures (timeline on, seconds from `TicksPerSecond`): every `Health` and `PlayerLifeState` object and every `PlayerLifeVM` target from a bound player has class `PlayerLifeViewModel`; `MaxHealth` values on `PlayerLifeViewModel` objects lie in {0, 100, 110, 125, 135, 150}; `PlayerLifeState` values in {0, 2, 3, 4}, and the players reaching 4 are exactly the Kill and Death victims; `DamageTakenEvent` is always `01`; at most one action-phase `Health` drop per round has no `DamageTakenEvent` within 0.15 s; every `AmmoInWeapon` object has class `WeaponAmmoViewModel` and resolves to a player; every `PrimaryAmmoVM` target reached from a bound player through `PlayerLoadoutVM` and `PrimaryWeaponVM`, `SecondaryWeaponVM` or `OperatorAbilityVM` has class `WeaponAmmoViewModel`; on those objects `AmmoInWeapon + AmmoLeft = TotalAmmo` on every tick all three are known; `AmmoInWeapon` ≤ `MagazineSize` + 1; at least 95% of magazine refills follow an `IsReloading` 1 on the parent weapon object within 10 s (a chosen floor; the corpus share is 2,674 of 2,697); under `SecondaryGadgetVM`, `MaxAmmo` lies in {0, 1, 2, 3} and `Ammo` rises at most 4 times per round in the action phase; every stream write of `TeamNRoundState` is 2 when header team N lost the round and 3, 4 or 5 when it won. `TestHUDPlayers_Local`: the floors of Acceptance, plus 420 of 420 ids.
- [ ] **Step 2: Run** `go test ./dissect -run 'TestHUDPlayers|TestHUDNames_Behaviour' -count=1`. Expected: FAIL.
- [ ] **Step 2b: Link characters at construction.** Entity trackers (70, 72, 75) read `p.characters` in `entity()`, but `characterTracker.finish` fills it after the Entity pass. Write `TestCharacters_AtConstruction`: a test tracker registered at order 41 (registry restored after) records `len(p.characters)` in its constructor and sees 10 on `custom_lair_plant_stop`. Run it: FAIL (0). Move the work into `newCharacterTracker(p)`: build the accounts from `p.r.Header.Players` (complete: the pass runs after the listeners and `roundEnd`), call `wire.LinkControllers(p.r.b, p.layout, p.prelude, accounts)`, fill `p.characters` and keep the link; `finish` still appends the entities and emits the two warnings from the kept link. The link runs through a package variable `linkControllers = wire.LinkControllers` (tests replace it) inside a function with a deferred recover: on a panic `p.characters` stays empty, `p.r.wirePassWarning("characters: link failed, no player is tied to a character")` records one warning, and `finish` adds no entity. `TestCharacters_LinkPanic`: with `linkControllers` replaced by a panicking function on `custom_lair_plant_stop` (timeline on), Read succeeds, the sidecar has no `character` entity, bans, spawns and the other sidecar keys equal a normal read, and `Warnings` holds that one message. Run `go test ./dissect/... -run 'Character' -count=1`: PASS, existing characters tests unchanged.
- [ ] **Step 3: Implement**; register with order 15, `timelineOnly == false`.
- [ ] **Step 4: Run** `GOMEMLIMIT=3GiB flock /home/prest/r6-dissect-worktrees/.rec-extract-test.lock go test -p 1 -count=1 ./...`. Expected: PASS, no golden diff.
- [ ] **Step 5: Commit** `feat(dissect): bind HUD objects to header players; link characters at construction`.

### Task 5: Attacker spawn (order 16), #94

**Files:** Create: `dissect/spawn.go`, `dissect/spawn_test.go`. Modify: `dissect/player.go` (comment at the spawn read: attackers are overwritten by `spawn.go`), the four Y11 `.rec.json` goldens with spawn changes, and `dissect/player_retag_test.go` to keep the legacy tag comparison independent of the spawn tracker.

**Interfaces:** Consumes: `p.players`, `newMsClock`. Produces: `func newSpawnTracker(p *wirePass) wireTracker`.

Rules: inert when `p.players` is nil. `hud` feeds stream tokens to its own `msClock` (the clock tracker is timeline-only), like the existing clock tracker. It records each prelude or stream value of field `AF9899CA` that is non-empty, valid UTF-8 with no byte below 0x20, with its object, tick (0 for the prelude) and order. `finish`: the action tick is the first Action phase; without one, nothing changes. For each player on the team whose role is `Attack`, the candidates are the targets of `977DEC49` refs owned by `playerObject(i)` with class `ED2C6469`; the last recorded text on them at or before the action tick replaces `Player.Spawn`. Otherwise the classic value stays. Defenders, `ReadPartial` and builds before Y11S2 keep today's value.

- [ ] **Step 1: Write the failing tests.** `TestSpawnTracker` (synthetic): texts `A` (prelude), `B` (before action) and `C` (after) give `B`; a text at the action tick counts; an 8-byte string id containing non-text bytes, an empty value and a value with byte 0x07 are ignored; a defender, an attacker without a vote object, a vote object of another class, a round with no Action phase and nil `p.players` keep the classic value. `TestSpawn_Fixtures`: each Y11 fixture read with and without the order-16 registration (restored after) differs in exactly the spawns of Observed and in nothing else. `TestSpawn_Local`: the floors of Acceptance.
- [ ] **Step 2: Run** `go test ./dissect -run TestSpawn -count=1`. Expected: FAIL.
- [ ] **Step 3: Implement**; register with order 16, `timelineOnly == false`. Regenerate the goldens and check the diff holds only those 8 values. In the synthetic retag tests, omit the order-16 tracker during both reads so they continue to compare legacy player-tag behavior across the build boundary.
- [ ] **Step 4: Run** `GOMEMLIMIT=3GiB flock /home/prest/r6-dissect-worktrees/.rec-extract-test.lock go test -p 1 -count=1 ./...`. Expected: PASS.
- [ ] **Step 5: Commit** `fix(dissect): attacker spawn is the vote at action start (#94)`.

### Task 6: Lab command and README

**Files:** Create: `cmd/dissect-lab/cmd_hud.go`, `cmd/dissect-lab/cmd_hud_test.go`. Modify: `README.md`.

- [ ] **Step 1: Write the failing test** `TestRun_HUD`: `dissect-lab hud --field Health <lair fixture>` prints one JSON line per write on an object that resolves to a player, with `tick` (0 for the prelude), `player` (P1…P10 by header order), `object` and `value` (hex; `u32` and `f32` too for 4 bytes); a value equal to a header username prints as that P label; `--field` takes a `HUDNames` name or 8 hex digits; `--summary` prints `players`, `bound`, `boundFromPrelude` and `writes`, with 10, 10, 10 on that fixture. The binding is rebuilt from `wire.Graph` with the Task 4 rules, so it cross-checks the tracker.
- [ ] **Step 2: Implement** the command (its own `init()`).
- [ ] **Step 3: README Player fields table, spawn row:** "`players[].spawn` for attackers is the spawn their vote showed when the action phase began (Y11S2 build 9838928 and later; earlier builds keep the first vote value)."
- [ ] **Step 4: Run** the list in Global Constraints. Expected: all green.
- [ ] **Step 5: Commit** `feat(lab): hud command; docs: attacker spawn`.
