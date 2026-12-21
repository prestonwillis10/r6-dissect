# rec-extract 10: Pawn state (hit zone, dead and downed, stance) Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Sidecar `Kill` events get the victim's `hitZone`, `hitSide` and `damageClass` from the character state block of the Entity channel; stance totals follow after a ground-truth gate.

**Architecture:** `dissect/wire/animblock.go` finds the block in an Entity update by its length and schema-hash header and reads fixed offsets for the two schemas we hold. A timeline-only tracker (order 72) samples the blocks of character handles and, in `finish`, writes the hit fields onto matched `Kill` events, gated by the victim's dead state. Part B adds `pawnState.stance` behind a gate.

**Tech Stack:** Go 1.26, standard library only.

**Spec:** `docs/superpowers/specs/2026-12-19-rec-extract-design.md` sections 3 (rules 5–9), 4, 5, 6.3, 7, 8. Series: 00 index, 01 defect batch, 02 foundation, 03 HUD stats, 04 positions, 05 watching, 06 effects, 07 bomb site, 08 rooms, 09 lookup tables, **10 pawn state**, 11 pings and impacts.

**Issue:** prestonwillis10/r6-dissect#103. **Depends on:** 02; rec-port 03, 05, 06. If `wire.TimelineEvents` (rec-port 05, #83) is absent from the base, stop and report.

Evidence (private): survey `V4-timeline-pawnstate-verified.md` part 2; `probes/V4-timeline-pawnstate/main.go` (`findBlock`, `schemaOffs`, `isDeath`, tests 9–10); fixture figures from `probes/V4-timeline-pawnstate/out/*.json` of the byte-identical rounds.

## Global Constraints

- Repo `prestonwillis10/r6-dissect`. Work in a fresh worktree cut from `track/rec-extract` (cut from `main` after the rec-port track has landed). Pass `-R prestonwillis10/r6-dissect` to every `gh` call. Never open a PR on `redraskal/r6-dissect`.
- Go is at `~/.local/go/bin` (not on PATH). The module path stays `github.com/redraskal/r6-dissect`. Replay files only. Do not build or run r6-rec-reverse code; read it at `4a3e4cb` as reference text.
- Contract rules 5, 6 (every known-schema block on every Y11 fixture reads), 7 (unknown hash: no key, no warning), 9 (naming `TestReadAnimState_Fixtures`). Rule 8 does not apply.
- Do not edit `dissect/timeline.go`, `dissect/round_output.go`, `dissect/stats.go`, `dissect/wirepass.go`, `dissect/characters.go` or `cmd/dissect-lab/main.go`.
- Output is additive. Part A adds exactly `hitZone`, `hitSide`, `damageClass` (JSON numbers) to `events[].data` of `Kill` events; `headshot` never changes; the round JSON does not change. Part B adds only `pawnState`. No committed file, PR or issue text names a player by username.
- Before each PR: `go build ./...`, `go vet ./...`, `gofmt -l .`, `go mod tidy -diff`, `staticcheck ./...`, `govulncheck ./...`, `GOMEMLIMIT=3GiB go test -p 1 -count=1 ./...`. Never `go test -race`. Merge commits. Part A is one PR; Part B a second PR on the same issue, after its gate.

## Review Focus

1. **A length or `n1` that points past the payload**, or a known hash with the wrong length: rejected, no out-of-bounds read. Task 1 fuzz.
2. **A season we hold no replay of** (Y11S4 `181FA01D`, Y11S1 `AB54D542`): found, not read; no keys, no warning. Tasks 1 and 2.
3. **Kill-feed lag in a multi-kill** (up to 0.43 s): the window is anchored on the Timeline channel kill tick. Task 2.
4. **A victim with two characters or none**: samples of all their handles merge; none gives no keys. Task 2.
5. **A shotgun headshot the block calls torso**: keys written as read, `headshot` kept; the README says they can differ. Tasks 2, 3.

---

## Observed

Measured on our 42 real rounds (19 Y11S2 build 9838928, 23 Y11S3 build 9950954). Characters are the handles the
Controller link gives a header player (425); their tag-`60` Entity updates number 1,648,055.

```
update payload: ... [len u16][hash u32][n1 u32][n1 bytes][u32 16] ...   block = len bytes from the hash
hash = CRC-32 (IEEE) of 16·N zero bytes; n1 = len − 28
Y11S2: N 182, wire AC52FD93, len 717        Y11S3: N 184, wire 0A010524, len 722
from the hash, both: death word +16, stance +28, damage class +44, hit side +56, hit zone +60  (u32 LE)
Y11S2:               locomotion +68, lean f32 +184, gait +188, aim u32 +340, aim blend f32 +464
Y11S3:               locomotion +64, lean f32 +136, gait +144, aim u32 +348, aim blend f32 +484
```

- **Found** by a byte scan for that header: 671,071 of 671,286 Y11S2 and 976,527 of 976,769 Y11S3 updates
  (99.97 %, 99.98 %); one hash and length per season. Not tied to packet bit `0x10` (271 updates with it lack a
  block; some blocks occur without it). **Negative control:** 24 blocks in 4,872,000 non-character updates.
- **Checked against independent facts:** dead (locomotion 6; the death word is 256 on exactly those samples):
  an onset within 2 s of the channel kill tick for 316 of 316 deaths (lag ≤ 0.047 s), none without a death.
  Downed (locomotion 7): onset for 66 of 67 channel downs (lag ≤ 0.400 s); 2 onsets with no down. Head zone
  (1 or 17) against the feed `headshot`: 311 of 314 kills agree; every kill has a hit value. The 3 others: two
  shotgun kills (class 5, zones 8 and 3) the feed calls headshots, one class-0 zone-1 kill it calls a body shot.
- **Plausible only:** stance 0/1/2; lean −90/0/+90; aim 0/1; blend in [0, 1]; gait 0–5; locomotion 0, 1, 2, 4,
  5, 6, 7, 8, 12, 14. On foot: 6.6 stance and 14.7 lean changes a minute; 37 of 6,063 stance dwells < 0.1 s.
- **At kills:** side 1: 260, 2: 18, 3: 16, 4: 17, 6: 3; class 0: 113, 1: 92, 2: 2, 3: 19, 4: 19, 5: 27,
  6: 29, 9: 13; zones 1–17. Side 5 and class 11 appear only outside kills.

## Inferred

- **Certain:** the hash names the layout; dead, downed and head zone mean what the checks show.
- **Likely** (reference names): stance stand/crouch/prone; aim down sights; side front/back/left/right/blast; zones 2–16 body; classes by weapon family.
- **Guess:** the 24 non-character blocks are unlisted characters. **Not shown:** locomotion 1, 8; side 5; class 11.

## Scope

- In: `wire.FindAnimBlock`, `wire.ReadAnimState` (two schemas); the tracker; three `Kill` data keys; `dissect-lab
  pawnstate`; README. Part B, gated: `pawnState.stance` (`TimelineStanceTotal`).
- Out: bullet traces (pattern-scanned only); the second player link (the last 8 bytes of a mask-`0x04` update
  carry the Controller-link owner on 423 of 425 handles and never another player: a tail read, not a parse, that
  never disagreed, so it would correct nothing); new death or down events; aim pitch; action words.
- One mechanism: the header-checked block scan with a per-schema offsets table.

## Acceptance

- Red today (undefined), green when done: `go test ./dissect/wire -run Anim -count=1`, `go test ./dissect -run
  'TestKillHit|TestDeathNear|TestPawnState' -count=1`, `go test ./dissect/test -run TestTimeline_PawnState -count=1`.
- `go run . --timeline /tmp/tl dissect/test/data/replays/valid/Y11S3/custom_lair_plant_stop.rec >/dev/null`, then on its sidecar
  `jq '[.events[]|select(.type=="Kill" and (.data.hitZone|type)=="number")]|length'` prints `8`, `jq 'has("pawnState")'` `false`.
- `TestPawnState_Local` (skips unless `R6_DISSECT_REPLAY_DIRS` is set), 42 rounds: blocks on ≥ 99.9 % of
  character updates; 0 unknown-schema blocks on characters; ≤ 30 on non-characters; 314 of 314 `Kill` events
  keyed; head agreement ≥ 311; death onset 316 of 316 channel deaths; downed onset ≥ 66 of 67 channel downs. The part A
  corpus run keyed 314 of 314 kills, with 311 head-zone matches, 316 death onsets and 66 downed onsets.
  The shared comparison tests check that all hit keys are omitted if the victim's character link or
  the frame table is unavailable, and still compare the rest of the sidecar.

## Tasks

### Task 1: `wire.FindAnimBlock` and `wire.ReadAnimState`

**Files:** Create `dissect/wire/animblock.go`, `dissect/wire/animblock_test.go`

**Interfaces:** Produces:
```go
type AnimSchema uint32 // hash as a little-endian u32; String() prints wire order
const (
    AnimY11S2 AnimSchema = 0x93FD52AC // wire AC52FD93, N 182, len 717
    AnimY11S3 AnimSchema = 0x2405010A // wire 0A010524, N 184, len 722
)
type AnimBlock struct{ Offset, Len, Vars int; Schema AnimSchema } // Offset of the hash
// FindAnimBlock: first header-checked block whose hash is CRC-32 of 16·N zeros, N in 1..512, len ≥ 100.
func FindAnimBlock(p []byte) (AnimBlock, bool)
type AnimState struct {
    Schema AnimSchema; Lean, AimBlend float32; Aim bool
    DeathWord, Stance, Locomotion, Gait, DamageClass, HitSide, HitZone uint32
}
// ReadAnimState: false for any other schema or length (season gate).
func ReadAnimState(p []byte, b AnimBlock) (AnimState, bool)
func (s AnimState) Dead() bool   // Locomotion == 6 && DeathWord == 256
func (s AnimState) Downed() bool // Locomotion == 7
```

- [ ] **Step 1: Write the failing tests.**
  - `TestFindAnimBlock_Synthetic`: CRC-32 of 2,912 / 2,944 zero bytes is `AnimY11S2` / `AnimY11S3`, printed
    `AC52FD93` / `0A010524`. A 722-byte Y11S3 block after 37 junk bytes is found at offset 39, `Vars` 184;
    each fails: `n1` off by one, trailer 17, `len` one past the payload, a hash not in the table. A block with
    the N-179 hash is found and `ReadAnimState` returns false.
  - `TestReadAnimState_Synthetic`: a Y11S2 and a Y11S3 block with distinct values at every offset read back
    exactly; `Dead()` needs both words; `Downed()` on locomotion 7.
  - `TestReadAnimState_Fixtures`: per Y11 fixture, ≥ 99.9 % of character updates hold a block of the season's
    schema (39,515 of 39,525 on the lair fixture), all read, stance ∈ {0,1,2}, lean ∈ {−90,0,90}, gait ≤ 5.
    Controls: non-character blocks ≤ 0.02 % (7 of 78,065 on the solid-snake fixture, 0 elsewhere); reading
    each field one byte later meets the stance and lean sets on < 5 % of samples (not measured).
  - `FuzzFindAnimBlock`, `FuzzReadAnimState`: never panic; a found block lies inside `p`.
- [ ] **Step 2: Run** `go test ./dissect/wire -run 'Anim' -count=1`. Expected: FAIL (undefined).
- [ ] **Step 3: Implement**, with the rule 9 comment; the N table is built once. **Step 4: Run** the tests and
  each fuzz target for 30 s. Expected: PASS.
- [ ] **Step 5: Commit** `feat(wire): character state block scan for Y11S2 and Y11S3`.

### Task 2: The pawn state tracker and the hit keys

**Files:** Create `dissect/pawnstate.go`, `dissect/pawnstate_test.go`, `dissect/test/pawnstate_test.go`

**Interfaces:**
- Consumes: `registerWireTracker`, `entityTracker`, `wirePass.{r,layout,characters,tl}` (`characters` filled in the
  characters tracker's constructor, section 02); `wire.TimelineEvents` (rec-port 05); `frameSecondsAt` (rec-port 06).
- Produces:
  ```go
  type pawnSample struct{ tick uint32; s wire.AnimState }
  func newPawnStateTracker(p *wirePass) wireTracker // order 72, timelineOnly
  func (t *pawnStateTracker) entity(tick uint32, rec wire.Record)
  func (t *pawnStateTracker) finish(p *wirePass)
  func killHit(s []pawnSample, sec func(uint32) (float64, bool), anchor float64) (zone, side, class uint32, ok bool)
  func deathNear(s []pawnSample, sec func(uint32) (float64, bool), anchor, win float64) bool // Dead() onset
  ```

Rules. `entity` keeps the readable tag-`60` blocks of handles in `p.characters` (filled before the passes, section 02;
this tracker never calls `wire.LinkControllers`); `finish` does nothing without `p.tl` or a frame table. Per `Kill`
whose `Target` is a header player: anchor t = seconds of the nearest channel kill (kind 1 or 2, same target account)
at most 1.5 s before the event; the event tick only when the round's Timeline channel does not parse. Keys only if `deathNear(…, t, 2)`. Hit = the first `Dead()` sample in
[t − 1 s, t + 3 s] with zone or side non-zero, else the last live one in [t − 1 s, t + 0.15 s], else none.

- [ ] **Step 1: Write the failing tests.**
  - `TestKillHit` (samples 0.1 s apart): a dead zone-17 sample at t + 0.02 wins over a live zone-8 one at
    t − 0.5; without it the zone-8 one is used; a live hit at t + 0.2 and a dead one at t + 3.1 are not; zero
    hit words give none. `TestDeathNear`: an onset at t + 1.9 counts, at t + 2.1 not; dead since t − 3 does not.
  - `TestPawnStateTracker`: two handles of one victim merge; no handle, an unknown schema or no frame table give
    no keys and no warning; nil `Data` gets a map; `headshot` false stays false beside zone 1.
  - `TestTimeline_PawnState`: on `Y11S3/custom_lair_plant_stop` and `Y11S2/custom_early_plant`, each of the 8
    `Kill` events, named in the test by `seq`, victim P-number and `headshot`, carries `hitZone`, `hitSide` and
    `damageClass` as numbers, with `hitZone` ∈ {1,17} on exactly the 5 with `headshot` true; on every Y11 fixture
    entities and non-`Kill` events are unchanged and `pawnState` is absent.
  - `TestPawnState_Local`: logs and requires the floors of "Acceptance".
- [ ] **Step 2: Run** the commands of "Acceptance". Expected: FAIL.
- [ ] **Step 3: Implement** `pawnstate.go` (order 72). **Step 4: Run** `GOMEMLIMIT=3GiB go test -p 1 -count=1 ./...`. Expected: PASS.
  No golden diff in `dissect/test/data`; the hit keys are checked by `TestTimeline_PawnState`. **Step 5: Commit** `feat(timeline): hit zone, side and damage class on kills`.

### Task 3: Lab command and README (end of the Part A PR)

**Files:** Create `cmd/dissect-lab/cmd_pawnstate.go`, `cmd/dissect-lab/cmd_pawnstate_test.go`; Modify `README.md`

- [ ] **Step 1: Write the failing test** `TestRun_PawnState` on the lair fixture: one JSON line per change of
  stance, lean, aim or locomotion per character (`tick`, `timeSeconds`, `player` P1…P10, `character`, `schema`,
  `stance`, `lean`, `aim`, `aimBlend`, `locomotion`, `gait`); `--kills` one line per kill (`victim`,
  `anchorTick`, `method` death|latched, `zone`, `side`, `class`, `headshot`); `--summary` with
  `characterUpdates`, `blocks` by schema (`{"0A010524": 39515}`), `unknownSchema`, `nonCharacterBlocks`, `deathOnsets`, `downOnsets`.
- [ ] **Step 2: Implement** (own `init()`; package `main`, so only `dissect/wire` functions and the exported
  `dissect.Timeline` read through the existing `readTimeline` helper, for the `--kills` events; times from `wire.ParseFrameTable`).
- [ ] **Step 3: README bullet** (Timeline, after section 09's): "`Kill` events carry `hitZone`, `hitSide` and
  `damageClass` from the victim's character state (Y11S2 build 9838928, Y11S3). Zones 1 and 17 are the head.
  `headshot` stays the kill feed's; on shotgun kills the two can differ."
- [ ] **Step 4: Run** the list of "Global Constraints". Expected: green. **Step 5: Commit** `feat(lab): pawnstate command; docs: hit keys`. The PR body says Part B is gated and
  leaves the issue open.

### Task 4 (Part B, gated): `pawnState.stance`

Gate: start only after the maintainer has recorded the scripted round of contract section 8 (stand, crouch, prone, lean
each way, aim, times noted), compared `dissect-lab pawnstate` with it and written the result on the issue; else absent.

**Files:** Modify `dissect/pawnstate.go`, `dissect/timeline_pawnstate.go` (comments), tests, `README.md`. **Interfaces:** Produces `p.tl.PawnState` and
`func stanceTotals(s map[int][]pawnSample, sec func(uint32) (float64, bool)) []TimelineStanceTotal`.

Rule (contract 6.3): per player (handles merged), each pair of consecutive samples at most 0.5 s apart whose first
is neither `Dead()` nor `Downed()` gives its time to the first sample's state (stance; `LeanSeconds` if lean ≠ 0; `AimSeconds` if `Aim`); header order.

- [ ] **Step 1: Write the failing test** `TestStanceTotals`: 1 s standing, 0.5 s crouched and leaning left, a 2 s
  gap, then dead: Stand 1, Crouch 0.5, Prone 0, Lean 0.5, Aim 0.
- [ ] **Step 2: Run.** Expected: FAIL. **Step 3: Implement.** **Step 4: Run** the full list. Expected: PASS.
- [ ] **Step 5: Commit** `feat(timeline): stance, lean and aim totals`; the second PR closes the issue.
