# rec-extract 06: Effects (utility, reinforced wall, hits) Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or
> superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax.

**Goal:** The timeline sidecar gains `effects` (utility effects with place, start, end and duration, and who
was hit when) from the FX channel, and reinforcement `start` events gain their `object`.

**Architecture:** `dissect/wire/fx.go` parses an FX entry under the Y11 grammar, which must end on its last
byte. A timeline-only tracker (order 80) reads the FX prelude block, then the stream, pairs starts with ends
by live instance id, and writes events for its own table `dissect/fx_assets.go`, hits, and wall objects.

**Tech Stack:** Go 1.26, standard library only.

**Spec:** `docs/superpowers/specs/2026-12-19-rec-extract-design.md` §3 (rules 5–9), 4, 5, 6.3, 7, 8. Series:
00 index, 01 defect batch, 02 foundation, 03 HUD stats, 04 positions, 05 watching, **06 effects**, 07 bomb
site, 08 rooms, 09 lookup tables, 10 pawn state, 11 pings and impacts.

**Evidence (private):** survey V5 B, V6 B, `probes/V5-channels/`; 42-round figures: python over `v5out/Match*`.

**Issue:** prestonwillis10/r6-dissect#99

## Global Constraints

- Repo `prestonwillis10/r6-dissect`; worktree from `track/rec-extract` (cut from `main` after rec-port landed);
  `-R prestonwillis10/r6-dissect` on every `gh` call, never a PR on `redraskal`. Go at `~/.local/go/bin`;
  module path unchanged. Replay files only; r6-rec-reverse is read at `4a3e4cb`, never built or run.
- Contract rules 5 (shuffle control), 6 (exact parse on every Y11 fixture), 7 (an FX channel that does not
  parse: no `effects` key, no error), 8 (FX prelude block first), 9 (attribution comment in `wire/fx.go`).
- Needs 02 (`Prelude.ChannelPayload`, `Timeline.Effects`), rec-port 03 (`wirePass.characters`), rec-port 06
  (`Reader.frameSecondsAt`). Edits only `README.md` and doc comments in `dissect/timeline_effects.go`;
  never `timeline.go`, `round_output.go`, `stats.go`, `wirepass.go`, `cmd/dissect-lab/main.go`. Output is
  additive (keys in "Scope"); round JSON and goldens unchanged. No committed file, PR or issue names a
  player by username.
- Before the PR: `go build ./...`, `go vet ./...`, `gofmt -l .`, `go mod tidy -diff`, `staticcheck ./...`,
  `govulncheck ./...`, `GOMEMLIMIT=3GiB go test -p 1 -count=1 ./...`. Never `-race`. One PR, merge commit.

## Review Focus

1. **A count or `k` past the payload, a typed record of type 0 or 4+**: fails, no overread or big alloc. Task 1.
2. **A round with no blood effect** (every Y11S2 round we hold): `hits` absent, not `[]`. Task 2.
3. **One FX entry that does not parse** (an unknown build): no `effects` key, no warning. Task 2.
4. **A cancelled placement just before another**: it can take the next wall's effect (measured rule). Task 2.
5. **No position, or z exactly −100**: `hasPosition` false, x, y, z zero. Task 2.

---

## Observed

On our 42 real rounds (19 Y11S2 build 9838928, 23 Y11S3 build 9950954). "(47)": measured on those plus the
five committed Y11 fixtures, which are byte copies of five of them.

```
entry = [mask u8], then for each set bit, in this order, [n u32] and n records:
  0x01 start   36 B  [asset 8][owner handle 8][instance u32][u32][target handle 8][u32]
  0x04 int     12 B  [instance u32][param id 4][4 B]
  0x08 float   12 B  [instance u32][param id 4][f32]
  0x10 vector  24 B  [instance u32][param id 4][x y z w f32]     position: param id 5695b531
  0x20 quat    24 B  [instance u32][param id 4][x y z w f32]
  0x02 end      7 B  [instance u32][3 flag bytes]
  0x40 points        [instance u32][param id 4][k u32] k × 16 B
  0x80 typed         [type u8]…: type 1 is 34 B, 2 is 6 B, 3 is 41 B, type byte included; others fail
The entry must end on its last byte.
```

- 111,690 of 111,690 non-empty entries (40,298,582 B) parse; shuffled (`math/rand`, seed 1), 0 of 98,611
  payloads over 16 B do. 107,094 starts, 105,680 ends: 105,001 close a live instance, 679 an unknown one; none
  twice, no parameter after an end. Applying the prelude first leaves no unknown ends on the 42 rounds. Ids rise by exactly 1 on only 105,770 of 107,052 steps.
- Prelude block: 21 starts (Clubhouse) or 24 per round, ids `dc11e43467000000`, `bd754ef465000000`,
  `bc754ef465000000`, two each of bomb effects `fb26b0cc05000000`, `58842f4e03000000`. A position comes
  in its start's entry (84,716) or never (33,122); z = −100 exactly occurs and is omitted.
- Table rows; lifetime is end minus start through the frame table, p10 / p50 / p90 seconds:

| Asset (wire order) | Kind (ours) | Starts | Rounds | Ended | Lifetime | Told apart by |
|---|---|---:|---:|---:|---|---|
| `e9e0554d00000000` | reinforcement | 340 | 42 | 340 | 5.58 / 8.99 / 9.02 | one per counter start |
| `17f40c4a06000000` | smoke | 31 | 17 | 28 | 13.99 / 14.01 / 14.03 | 14 s life |
| `862c0c4c09000000` | explosion | 66 | 28 | 64 | 6.49 / 6.51 / 6.53 | 6.5 s life |
| `b7dc848f10000000` | explosion | 22 | 9 | 21 | 6.50 / 6.52 / 6.53 | 6.5 s life |
| `17f8571003000000` | explosion | 20 | 15 | 19 | 5.00 / 5.01 / 5.03 | 5.0 s life |
| `c927cc0934000000` | fire | 117 | 30 | 110 | 1.82 / 1.86 / 19.84 | 1.85 s or 19.8 s life |

- **Walls.** Each `start` event, in tick order, takes the earliest unused `e9e0554d00000000` start 0–200 ticks
  later: 339/345 paired, 1 over (47: 377/385; delay 0.48–0.64 s p10–p90); owner first seen 8–134 ticks before.
- **Hits.** `d56d415800000000` (blood): 702 starts in the 23 Y11S3 rounds, 0 in the 19 Y11S2; target a
  linked character on every emitted hit; the 47-file census counted 813/813 blood starts on a character, owner null. Its player was downed or killed within 1 s in 53.1 % of cases versus 0.7 % at random (47).
- Left out: `ac500e6c0c000000` (67 starts, 4 rounds), `7f6e2cb922000000` (1.50 s life), `1ad37f073a000000` (fits
  the counter in 32 of 47), spread or rare ids, bomb effects (07), shell ejects, impacts (11 reads Decal).

## Inferred

- **Certain:** the grammar; ends close the live instance named; the wall effect's owner is the new wall.
  **Likely:** the blood target is the player hit (most hits do not kill: 53 % fits); the 679 unknown ends
  close prelude instances; z = −100 means "no position".
- **Guess:** the 6 unpaired starts are cancelled placements; no blood on Y11S2 is a build difference or a
  recording setting (our Y11S2 rounds are other matches). **Not shown:** a hit's attacker; the game's names
  for these assets (labels are ours); what the two fire lifetimes are; builds but 9838928 and 9950954.

## Scope

- In: `wire.ParseFXEntry`; the tracker; `effects.events` (six rows); `effects.hits` (only with a blood start);
  `object` where empty; `dissect-lab fx`. `hasPosition` and `hits,omitempty` are declared by section 02;
  this section only fills them. No attacker key. Out: bomb effects, shell ejects, impacts, point clouds,
  other assets, asset names (09), round JSON, other seasons. One mechanism: exact parse, pairing by live id.

## Acceptance

- `go test -count=1 ./dissect/wire -run TestParseFXEntry`, `./dissect -run 'TestReadFX|TestBuildEffects|`
  `TestEffectsTracker|TestPairWalls'` and `./dissect/test -run TestTimeline_Effects`: red today, then green.
- After `go run . --timeline /tmp/tl dissect/test/data/replays/valid/Y11S3/custom_lair_plant_stop.rec`,
  `jq -c '.effects.events|group_by(.kind)|map({(.[0].kind):length})|add'` on its sidecar prints
  `{"explosion":5,"fire":1,"reinforcement":9,"smoke":2}` and `jq '.effects.hits|length'` prints `30`; on
  `Y11S2/custom_early_plant.rec`, `jq '.effects|has("hits")'` prints `false`. No golden diff.
- `TestEffects_Local` (needs `R6_DISSECT_REPLAY_DIRS`), 42 rounds: all entries parse; shuffle under 1/1,000; row
  starts ≥ 340, 31, 66, 22, 20, 117; smoke and 6.5 s medians within 0.05 s; 702 hits, all with a victim, only
  in Y11S3; ≥ 339 of 345 starts paired; the stream-only census records 679 unmatched ends, and none remain after the prelude is applied.

## Tasks

### Task 1: `wire.ParseFXEntry`

**Files:** Create `dissect/wire/fx.go`, `dissect/wire/fx_test.go`. **Interfaces:** Produces:
```go
type FXAsset [8]byte // wire order; String() is 16 lowercase hex digits, like Handle
var FXParamPosition = FieldID{0x56, 0x95, 0xb5, 0x31}
// Owner +8, Instance +16, Word20 +20 (meaning not shown), Target +24, Word32 +32; a null handle is none.
type FXStart struct{ Asset FXAsset; Owner, Target Handle; Instance, Word20, Word32 uint32 }
type FXEnd struct{ Instance uint32; Flags [3]byte }
type FXVector struct{ Instance uint32; Param FieldID; Value [4]float32 }
type FXEntry struct{ Mask byte; Starts []FXStart; Vectors []FXVector; Ends []FXEnd
	Ints, Floats, Quats, Points, Typed int } // the last five: records parsed and skipped
func ParseFXEntry(p []byte) (FXEntry, bool) // true only when the entry ends on its last byte
```
- [ ] **Step 1: Write the failing tests.** `TestParseFXEntry_Synthetic`: mask `0x13` (start, position, end)
  gives those values; mask `0xC0` with k = 2 points and typed 1, 2, 3 gives `Points` 1, `Typed` 3; fail: a
  trailing or missing byte, n = `0xFFFFFFFF`, k past the end, typed 0 or 4, empty. `TestParseFXEntry_Fixtures`
  (early_plant, solid_snake, clubhouse_short, fortress_plant, lair_plant_stop): all 905, 3817, 1642, 2452,
  2029 non-empty FX envelopes parse; the FX `ChannelPayload` has 24, 24, 21, 24, 24 starts; control: payloads
  shuffled by one `rand.New(rand.NewSource(1))` in buffer order, of those over 16 B (633, 3750, 1315, 2098,
  1654) under 1 in 1,000 parse (measured 0). `FuzzParseFXEntry`: no panic; if `p` parses, `p`+1 byte fails.
- [ ] **Step 2: Run** them. Expected: FAIL (undefined).
- [ ] **Step 3: Implement** the grammar, counts bounded by bytes left; the rule 9 comment names the test.
- [ ] **Step 4: Run** `go test ./dissect/wire -count=1` and the fuzz target for 30 s. Expected: PASS.
- [ ] **Step 5: Commit** `feat(wire): exact FX channel entry parser`.

### Task 2: Effect lives, the table, events, hits and walls

**Files:** Create `dissect/effects.go`, `dissect/fx_assets.go`, `dissect/effects_test.go`,
`dissect/test/effects_test.go`. Modify `dissect/timeline_effects.go` (doc comments only).

**Interfaces:** Consumes `registerWireTracker`, `wirePass.{r,layout,prelude,characters,tl}`,
`Prelude.ChannelPayload` (payload, first, ok), `Reader.frameSecondsAt`, Task 1. Produces:
```go
func init() { registerWireTracker(80, true, newEffectsTracker) } // all work in finish
type fxLife struct{ Tick, End uint32; Prelude, Ended, HasPos bool; Start wire.FXStart; Pos [3]float32 }
type fxStats struct{ Entries, Parsed, PreludeStarts, Starts, Ends, UnknownEnds, Restarts, NoPosZ int }
func readFX(prelude []byte, first uint32, envs []wire.Envelope) ([]fxLife, fxStats, bool) // first: prelude Tick
var fxBloodAsset, fxWallAsset wire.FXAsset
func fxKind(a wire.FXAsset) (string, bool) // the six rows of "Observed"
func buildEffects(lives []fxLife, seconds func(uint32) (float64, bool),
	victim func(wire.Handle) (string, bool)) *TimelineEffects
const fxWallWindowTicks = 200 // ticks, as measured; delays p10–p90 0.48–0.64 s
// pairWalls: per start tick (ascending), the index of the earliest unused wall tick 0..200 after it, or -1.
func pairWalls(starts, walls []uint32) []int
```
Rules: prelude (lives at tick `first`), then each envelope; one failure: false. Pairing by live id only.
Events: non-prelude lives with a table row, tick then buffer order; `entity` = non-null owner. Hits: blood
starts whose target is in `wirePass.characters`. `object` only where empty (a rec-port 04 value is kept),
owner not null. `fx_assets.go` comments each row's evidence and says the labels are ours.
- [ ] **Step 1: Write the failing tests.** `TestReadFX`: a prelude start (first = 4,590) has `Tick` 4590 and,
  ended in the stream, is no unknown end; ids 5, 9, 6 ended out of order pair; an end for id 77 is one
  unknown end; a restart counts; z = −100 leaves `HasPos` false; a bad envelope returns false.
  `TestBuildEffects`: smoke from tick 100 to 2,820 with seconds = tick / 200 gives `endTick` 2820,
  `durationSeconds` 13.6; unended: neither; untabled and prelude lives unlisted; blood on a linked
  character: one hit, that victim; no blood: nil `Hits`; no table life: `[]`.
  `TestPairWalls`: starts 100, 400, walls 160, 520 give 0, 1; a wall 201 ticks after or before its start is
  not taken; no wall twice; an unpaired start gets -1 and does not shift the next.
  `TestEffectsTracker_Unparsed` (synthetic pass): one failing envelope leaves `tl.Effects` nil, no warning.
  `TestTimeline_Effects`, reinforcement/smoke/explosion/fire: early_plant 3/0/0/0, solid_snake 8/0/3/0,
  clubhouse_short 10/0/3/3, fortress_plant 8/4/3/1, lair_plant_stop 9/2/5/1; hits 41, 40, 30 on the Y11S3
  ones, victims header usernames, no `hits` key on Y11S2; ended smokes 13.9–14.1 s; starts with an `object`
  3/3, 8/8, 10/10, 8/10, 9/9, each an Entity handle, counters unchanged. `TestEffects_Local`: "Acceptance".
- [ ] **Step 2: Run** them. Expected: FAIL.
- [ ] **Step 3: Implement** `fx_assets.go`, `effects.go` and the `timeline_effects.go` doc comments.
- [ ] **Step 4: Run** `GOMEMLIMIT=3GiB go test -p 1 -count=1 ./dissect/...`. Expected: PASS, no golden diff.
- [ ] **Step 5: Commit** `feat(timeline): effects, hits and wall objects from the FX channel`.

### Task 3: Lab command and README

**Files:** Create `cmd/dissect-lab/cmd_fx.go`, `cmd/dissect-lab/cmd_fx_test.go`. Modify `README.md`.

- [ ] **Step 1: Write the failing test** `TestRun_FX` on the lair fixture: one JSON line per life (`tick`,
  `prelude`, `asset`, `instance`, `owner`, `target`, `targetPlayer` P1…P10, `x`/`y`/`z`, `endTick`,
  `durationSeconds`); `--summary`: `entries`/`parsed` 2029, `preludeStarts` 24, `starts` 2246, `ends` 2209,
  `unknownEnds`, `restarts`, `events` 17, `hits` 30, `wallsPaired` 9 of 9 with delays; `--assets`: per asset
  `starts`, `ended`, lifetime p10, p50, p90.
- [ ] **Step 2: Implement** the command (its own `init()`; the lab is package `main`, so nothing unexported
  of `dissect` is used and no API is exported for it). Lines and `--assets`: re-read the FX channel with
  `wire.ParseFXEntry` (prelude block from `Prelude.ChannelPayload`, then the envelopes), pair by live id in
  the lab, seconds from `wire.ParseFrameTable`, `targetPlayer` from `wire.LinkControllers`. `events`, `hits`
  and objects come from the `dissect.Timeline` of `readRound` (`commands.go`); `wallsPaired` counts start
  events whose `object` is the owner of a parsed `e9e0554d00000000` start, and each delay is recomputed
  from those two ticks. A field that cannot be had this way is dropped from the expected output.
- [ ] **Step 3: README bullet** under "Timeline": "`effects.events`: known utility effects (smoke, explosion,
  fire, reinforcement) with place, start, end, duration. `effects.hits`: who was hit and when, never who fired;
  absent when the recording has no blood effect (our Y11S2 rounds). A `start` event's `object` is the wall."
- [ ] **Step 4: Run** the full list under "Global Constraints". Expected: all green.
- [ ] **Step 5: Commit** `feat(lab): fx command; docs: effects and hits`.
