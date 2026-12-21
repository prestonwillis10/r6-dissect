# rec-extract 03: HUD stats Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Each bound player's `stats[]` row gains `hud` (shots by slot, reloads, gadget and ability uses, hits
taken), each team gains `resultCode`, and the timeline sidecar gains `health.samples`, all read from HUD tokens.

**Architecture:** One tracker (order 35, not timeline-only) records the writes of the named HUD fields and, in
`finish`, resolves each object through `wirePass.players` and the graph to a player and a slot. It keeps its own
`msClock`, so phases are known with the timeline off. Counting rules are pure functions.

**Tech Stack:** Go 1.26, standard library only.

**Spec:** `docs/superpowers/specs/2026-12-19-rec-extract-design.md` sections 3, 4, 5, 6.2, 6.3, 7, 8. Series: 00
index, 01 defect batch, 02 foundation, **03 HUD stats**, 04 positions, 05 watching, 06 effects, 07 bomb site, 08
rooms, 09 lookup tables, 10 pawn state, 11 pings and impacts.

**Issue:** prestonwillis10/r6-dissect#97

Evidence (private): survey `V2-hud-verified.md` E–J, `probes/V2-hud/`, `probes/lead-roundstate/`.

## Global Constraints

- Repo `prestonwillis10/r6-dissect`. Depends on 02 and rec-port 06 (`frameSecondsAt`): fresh worktree cut from
  `track/rec-extract` once both are in it. Pass `-R prestonwillis10/r6-dissect` to every `gh` call. Never open a
  PR on `redraskal/r6-dissect`.
- Go is at `~/.local/go/bin` (not on PATH); the module path stays `github.com/redraskal/r6-dissect`. Replay files
  only; r6-rec-reverse is reference text at `4a3e4cb`, never built or run.
- Contract rules 7 and 9 (attribution in `hudstats.go`, naming `TestHUDStats_Fixtures`) apply; 5, 6 and 8 do not
  (no new byte parser). Assumes #90.
- Do not edit `dissect/timeline.go`, `round_output.go`, `stats.go`, `wirepass.go`, `health.go` or
  `cmd/dissect-lab/main.go`. The one shared file edited here is `dissect/timeline_health.go`; `stats_hud.go` stays
  as 02 left it.
- Additive. New keys: `stats[].hud` (the eight `PlayerHUDStats` fields, `abilityUses` included),
  `teams[].resultCode`, sidecar `health.samples[]`; `damageTaken` is unchanged. No committed text names a player
  by username.
- Before the PR: `go build ./...`, `go vet ./...`, `gofmt -l .`, `go mod tidy -diff`, `staticcheck ./...`,
  `govulncheck ./...`, `GOMEMLIMIT=3GiB go test -p 1 -count=1 ./...`. Never `-race`. One PR, merge commit.

## Review Focus

1. **The previous round's objects in the prelude:** only the last link counts. Task 1 `TestHUDResolve`.
2. **A reset read as a shot or as damage** (down and up in a tick, `MagazineSize` in the tick, prep resets). Task
   1 `TestCountShots`, Task 2 `TestHealthSamples`.
3. **Life state 1 or a value above 4**, never seen on our rounds. Task 2 `TestLifeStateMap`.
4. **No HUD player bound** (older or unknown build): no new key. Task 2 `TestHUDStats_OlderSeasonsOmitted`.
5. **HUD health disagreeing with `damageTaken`.** Task 2 `TestHUDHealth_AgreesWithDamageTaken`.

---

## Observed

Measured on our 42 real rounds (19 Y11S2 build 9838928, 23 Y11S3 build 9950954). Ids in wire order.

```
PlayerViewModel 2759E897 (bound to Header.Players by section 02)
 ├─ PlayerLifeVM 4154DCC4 → PlayerLifeViewModel 0C98C63F
 │     Health 252676C9 u32 · MaxHealth 1149A672 u32 · PlayerLifeState E788F6A5 u32 · DamageTakenEvent 99FC61D9 u8
 └─ PlayerLoadoutVM E8D1E539
       ├─ PrimaryWeaponVM 9327A12B | SecondaryWeaponVM 03994083 | OperatorAbilityVM 4CD6A0C7
       │     → WeaponViewModel 0EAA2BE0: IsReloading F8885FD5 u8
       │        → PrimaryAmmoVM 1ED17FD6 → WeaponAmmoViewModel AF99E10B: AmmoInWeapon 77CA96DE,
       │          AmmoLeft 6D5B6D3E, TotalAmmo 400AC829, MagazineSize 56F5440A (u32)
       └─ SecondaryGadgetVM D890B5F7 | OperatorAbilityVM → GadgetViewModel 9F44690A: Ammo 14D1BD4F u32
RoundsHistoryItemViewModel D3F2C068: Team0RoundState 31B1ADA0, Team1RoundState F16E2361 (u32)
```

- Life: 470 life objects for 420 player-rounds (the prelude also carries the previous round's). `PlayerLifeState`
  takes 0, 2, 3, 4; never 1. Its first 4 matches 316 of 316 Kill/Death events by victim within 0.5 s (303 within
  0.1 s); entries to 3 equal DBNO events, 73 of 73. State 2: 329 writes, 158 in prep with health 0 (a reset).
- Health drops: 891 (861 action; 30 prep, 24 of them resets). `DamageTakenEvent`: 1,028 stream writes, all `01`,
  within 0.15 s of 860 of 861 action-phase drops; 65 pulses with no drop.
- Ammo: 918 ammo objects, all bound. `AmmoInWeapon + AmmoLeft = TotalAmmo` at 22,681 of 22,681 ticks. Decrements
  by 1 / 2 / 3–5 / over 5: 14,343 / 2,674 / 212 / 980 (the last not split into bursts, swaps and resets).
  `IsReloading` 01→00 spans: 2,161 (median 1.80 s); 2,674 of 2,697 refills follow one within 10 s. The killer's
  last decrement is within 3 s before the kill in 269 of 314 kills.
- `Ammo`, action phase: `SecondaryGadgetVM` 633 objects, 267 falls, 4 rises; `OperatorAbilityVM` 412 objects, 467
  falls, 200 rises (charges that come back). Prep changes were not counted, so a recharge is not told apart from a
  reset at the prep/action boundary.
- Result code: all stream writes of `TeamNRoundState` (N = header team) in a round agree. Loser 2: 42 of 42.
  Winner 3: 34 (33 `KilledOpponents`, 1 `DefusedBomb` that #93 relabels); 4: 7; 5: 1 (`Time`).
- Refuted: the damage pulse carries no amount (always 1) and no source; `Count` `666B1844` is not a gadget count;
  there is no per-player reinforcement counter (`Ammo` under the team gadget slot `EDE5ACBC` never falls).

## Inferred

- **Certain:** the paths tie objects to slot and player; `AmmoInWeapon` is the magazine; state 3 is down, 4 death.
- **Likely:** result code 2 lost, 3 won by elimination, 4 won with the defuser planted, 5 won on time (one round).
  Other values may exist (disable, detonation): the mapping is incomplete, so the code ships raw.
- **Guess:** life state 1 is over-heal (never seen). **Not shown:** falls over 5 that are real bursts; Y11S4.

## Scope

- In: tracker `hudstats.go`; `stats[].hud`; `teams[].resultCode`; `health.samples`; lab `hudstats`.
- Out: damage amounts and sources, hits dealt, accuracy; an ammunition series (contract 9); drones, status
  effects; reinforcements per player; any change to `damageTaken`.
- One mechanism: per-object write lists resolved through the graph's last link to a player and a slot.

## Acceptance

- `go test ./dissect -run 'TestCount|TestHUDResolve|TestLifeState|TestHealthSamples' -count=1` and `go test
  ./dissect/test -run TestHUD -count=1`: red today, green when done.
- `go run . dissect/test/data/replays/valid/Y11S3/custom_fortress_plant.rec | jq -c '[.teams[].resultCode]'`
  prints `[4,2]`; with `jq '.stats[0].hud | length'` it prints `8`.
- `TestReader_Read` is green after `-update`; the round golden diff holds only `header.teams[].resultCode`. HUD statistics are verified through `PlayerStats()`.
- `TestHUDStats_Local` (skips unless `R6_DISSECT_REPLAY_DIRS` is set), floors on the 42 rounds: deaths 316 of 316
  and downs 73 of 73 within 0.5 s; result codes as Observed; hits taken ≥ 1,007; gadget uses ≥ 262; ability uses ≥
  458; reloads ≥ 2,117; shot events (falls of 1–5) ≥ 16,368 of 17,229; killer fired within 3 s before the kill ≥
  264 of 314. The all-object census measured 17,229 small and 980 large falls. The output uses the selected slot objects and measured 17,194 and 978. The floor stays 16,368.

## Tasks

### Task 1: Write lists, resolution, shots, reloads, gadget and ability uses

**Files:**
- Create: `dissect/hudstats.go`, `dissect/hudstats_test.go`

**Interfaces:**
- Consumes: `registerWireTracker`, `wirePass.players`, `newMsClock`, `wire.Field<Name>`/`wire.Class<Name>` of
  `hudnames.go`; section 02's unexported `Player.hud *PlayerHUDStats`, which its `hudStatsOf` hook already reads
  into `stats[].hud`. `WeaponViewModel` `0EAA2BE0`, `GadgetViewModel` `9F44690A` and `AltAmmoVM` `2F4C6E7B` are
  CRC-only names: local numeric constants in `hudstats.go` with a comment (decision 1).
- Produces:
  ```go
  type hudSlot int // slotPrimary, slotSecondary, slotAbility, slotSecondaryGadget
  type hudOwner struct{ Player int; Slot hudSlot }
  type hudWrite struct{ Tick uint32; Prelude bool; Value uint32 }
  func newHUDStatsTracker(p *wirePass) wireTracker // *hudStatsTracker
  func (t *hudStatsTracker) resolve(g *wire.Graph) map[wire.Handle]hudOwner
  func countShots(mag, magSize []hudWrite) (shots, large int)
  func countReloads(reloading []hudWrite) int
  func countGadgetUses(ammo []hudWrite, actionStart uint32) int
  ```

Rules. **Resolution:** an object counts when it is the last target, in the final graph, of its parent field
(`PlayerLifeVM`, `PlayerLoadoutVM`, a slot field, `PrimaryAmmoVM` or `2F4C6E7B`), has the expected class, and
`playerOf` finds a player; its slot is the first slot field above it. **Shot:** between consecutive stream writes
of `AmmoInWeapon` on one object, a fall of 1 to 5 counts that many shots. Not a shot: the first stream write (a
baseline); a fall undone by a rise on the object in the same tick, or with a `MagazineSize` write there in that
tick (reset or swap); a fall over 5 (`large`). **Reload:** an `IsReloading` write of 1 whose previous value
(prelude included) was 0 or absent. **Gadget use** and **ability use:** each fall of `Ammo` on a `GadgetViewModel`
under `SecondaryGadgetVM` (gadget) or `OperatorAbilityVM` (ability), at or after the action start; a rise is never
a use and never subtracts, it only sets a new baseline. Counting starts at the action start because the evidence
does not separate a recharge from a reset at the boundary.

- [ ] **Step 1: Write the failing tests.**
  - `TestCountShots`: 30, 29, 27, 22, 30 gives 8; 30, 20 gives 0 and `large` 1; 30, 0, 30 in one tick gives 0; 30,
    29 with a `MagazineSize` write in the second tick gives 0; prelude 30 then stream 5 gives 0.
  - `TestCountReloads`: 0, 1, 1, 0, 1 gives 2; prelude 1 then stream 1 gives 0; a lone stream 1 gives 1.
    `TestCountGadgetUses`: 3, 2 in prep, then 1, 0, 1, 0 after the action start gives 3; ability-style 2, 1, 2
    (recharge), 1, 0 gives 3.
  - `TestHUDResolve` (synthetic graph): of two `PlayerLifeVM` targets of one bound player only the second
    resolves; an ammo object under `OperatorAbilityVM` gives `slotAbility`; an object under an unbound
    `PlayerViewModel`, and one of class `ShellLifeViewModel` (`441EEDA2`), resolve to nothing.
  - `FuzzHUDStatsTracker`: random token sequences through `hud` and `finish` never panic.
- [ ] **Step 2: Run** `go test ./dissect -run 'TestCount|TestHUDResolve' -count=1`. Expected: FAIL.
- [ ] **Step 3: Implement.** Order 35, `timelineOnly == false`; record only the named fields; `finish` does
      nothing when `CodeVersion < Y11S2` or `p.players` is nil or binds no player. Set `r.Header.Players[i].hud`:
      one row per bound player, zeros included; `ShotsFired` sums the three slots; `GadgetsUsed` and `AbilityUses`
      use `countGadgetUses` on their slot's objects; `HitsTaken` counts stream `DamageTakenEvent` writes on the
      player's life object.
- [ ] **Step 4: Run** the tests and the fuzz target for 30 s. Expected: PASS.
- [ ] **Step 5: Commit** `feat(dissect): HUD shots, reloads, gadget and ability uses, hits per player`.

### Task 2: Health samples, result code, lab command and README

**Files:**
- Create: `dissect/hudhealth_test.go`, `dissect/test/hudstats_test.go`, `cmd/dissect-lab/cmd_hudstats.go`,
  `cmd/dissect-lab/cmd_hudstats_test.go`
- Modify: `dissect/hudstats.go`, `dissect/timeline_health.go`, `README.md`, goldens

**Interfaces:**
- Consumes: Task 1; `(*Reader).frameSecondsAt` (rec-port 06); `damageTakenFromSeries`, `healthSample` (read only).
- Produces:
  ```go
  func lifeStateName(v uint32) (string, bool) // 0, 1, 2 "alive"; 3 "downed"; 4 "dead"; otherwise false
  func healthSamples(player string, health, max, state []hudWrite, actionStart uint32) []TimelineHealthSample
  func (t *hudStatsTracker) healthSeries(player int) []healthSample // prelude value first, started false
  ```

Rules. Samples start at the action phase: one per player at the first action tick with the values in force, then
one per tick in which `Health`, `MaxHealth` or the state changed; prep resets are never samples. An unknown state
keeps the previous name and adds one `ReadWarning{Listener: "hudStats"}` per round. `timeSeconds` is omitted when
`frameSecondsAt` fails; `p.tl.Health` is set only when `p.tl != nil`. Result code: the last stream write of
`TeamNRoundState` sets `Header.Teams[N].ResultCode`; disagreeing writes keep the last and add one warning; prelude
writes are ignored.

- [ ] **Step 1: Write the failing tests.**
  - `TestLifeStateMap`: 0, 1, 2 → `alive`; 3 → `downed`; 4 → `dead`; 5 and 255 → not ok. `TestHealthSamples`: prep
    writes (health 0, state 2) give no sample; the action start gives one; 100→65 and state 0→3 in one tick give
    one; a rewrite gives none; state 7 gives one with the previous name and one warning.
  - `TestHUDStats_Fixtures` (five Y11 fixtures): ten `hud` rows; `resultCode` winner 4, loser 2 on
    `custom_early_plant`, `custom_solid_snake`, `custom_fortress_plant`, and 3, 2 on `custom_clubhouse_short`,
    `custom_lair_plant_stop`; a `dead` sample per Kill/Death victim and a `downed` one per DBNO within 0.5 s;
    slots sum to `shotsFired`; total shots above 0; `hitsTaken` ≥ 1 for each player with an action-phase drop;
    summed over the five fixtures, `gadgetsUsed` and `abilityUses` are each above 0 (not measured per fixture; if
    one is 0, report it).
  - `TestHUDHealth_AgreesWithDamageTaken`: per player on each Y11 fixture, `damageTakenFromSeries` over
    `healthSeries` equals `stats[].damageTaken`. Equality is expected, not measured. If a fixture differs, report
    it in the PR; do not loosen the test or edit `health.go`.
  - `TestHUDStats_OlderSeasonsOmitted`: the Y8S1, Y8S2 and Y9S1 fixtures have no `hud`, no `resultCode`, no new
    warning. `TestHUDStats_Local`: the Acceptance floors.
  - `TestRun_HUDStats`: `dissect-lab hudstats <fortress fixture>` prints one JSON line per player (`player`
    P1…P10, the eight counts, `largeDrops`, `resets`) and a `teams` line; `--samples` prints the health samples.
    The counts, codes and samples come from the exported output (`PlayerStats()[i].HUD`,
    `Header.Teams[].ResultCode`, `Timeline().Health`); `largeDrops` and `resets` are recomputed in the lab from
    `wire` tokens, rebuilding the binding from `wire.Graph` as `dissect-lab hud` does in section 02. No tracker
    internals are exported for it. Test file: `cmd/dissect-lab/cmd_hudstats_test.go`.
- [ ] **Step 2: Run** them. Expected: FAIL.
- [ ] **Step 3: Implement** the samples, result code and lab command (own `init()`); regenerate goldens with
      `-update` (round diff: only `header.teams[].resultCode`). README: "`stats[].hud`: shots per slot, reloads, secondary
      gadgets and ability charges used, and hits taken (Y11S2+); a hit is a damage pulse with no amount or
      source." "`teams[].resultCode`: the game's own code, raw; seen 2 lost, 3 won by elimination, 4 won with the
      defuser planted, 5 won on time; other values may exist." "Timeline `health.samples`: health, max health and
      `alive`/`downed`/`dead` per change. The last stream result code is available whenever the HUD binds a player. The HUD statistics and health samples additionally need an Action phase."
- [ ] **Step 4: Run** the list in Global Constraints. Expected: all green.
- [ ] **Step 5: Commit** `feat(dissect): HUD health samples and team result code; lab hudstats; docs`.
