# rec-extract 04: Positions Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** The timeline sidecar carries each player character's position and yaw twice a second, read from the Entity channel's update records of the entities the Controller channel links to header players.

**Architecture:** `dissect/wire/transform.go` reads the position and rotation at the start of an Entity update record's payload, with bit tests only. A timeline-only tracker (order 70) skips every record whose entity is not in `wirePass.characters` (filled before the passes since section 02), down-samples the rest to 2 Hz of recording time during the Entity pass, and in `finish` cuts each character at its owner's death and fills `Timeline.Positions`.

**Tech Stack:** Go 1.26, standard library only.

**Spec:** `docs/superpowers/specs/2026-12-19-rec-extract-design.md` sections 3 (rules 5–9), 4 (Entity update record, Controller link, dead characters), 5 (order 70; `p.characters` before the passes, from section 02) and 6.3 (`Positions`, declared by rec-port 01); rec-port spec 6.2 (`sampleHz`). Series: 00 index, 01 defect batch, 02 foundation, 03 HUD stats, **04 positions**, 05 watching, 06 effects, 07 bomb site, 08 rooms, 09 lookup tables, 10 pawn state, 11 pings and impacts.

**Issue:** prestonwillis10/r6-dissect#85 (re-scoped: the research gate of the old plan is met by the measurements below)

Evidence (private notes): `V1-positions-verified.md`, `probes/V1-positions/`. Replaces `docs/superpowers/plans/2026-12-10-rec-port-07-positions.md`.

## Global Constraints

- Repo `prestonwillis10/r6-dissect`. Work in a fresh worktree cut from `track/rec-extract` (cut from `main` after the rec-port track has landed, so rec-port 03 and 06 are in), with section 02 merged into it. Pass `-R prestonwillis10/r6-dissect` to every `gh` call. Never open a PR on `redraskal/r6-dissect`.
- Go is at `~/.local/go/bin` (not on PATH). The module path stays `github.com/redraskal/r6-dissect`.
- Replay files only. Do not build or run r6-rec-reverse code; read it at `4a3e4cb` as reference text.
- Contract rules 5 (negative controls: Task 1), 7 (season gate: Y11S2 build 9838928 and Y11S3 only), 9 (attribution comment in `transform.go` naming `TestParseTransform_Fixtures`). Rule 6 is met in the form stated under Scope. Rule 8 does not apply (no Entity prelude decode).
- Do not edit `dissect/timeline.go`, `dissect/round_output.go`, `dissect/stats.go`, `dissect/wirepass.go` or `cmd/dissect-lab/main.go`.
- Output is additive: only `positions.sampleHz` and `positions.samples[]` (`tick`, `timeSeconds`, `entity`, `x`, `y`, `z`, `yaw`) appear, in the sidecar only. The round JSON does not change.
- No committed file, PR or issue text names a player by username.
- The PR body says "Part of #85" and "leaves #85 open": the issue closes after the maintainer's look at a plot (Task 3), which is not a merge condition.
- Before the PR: `go build ./...`, `go vet ./...`, `gofmt -l .`, `go mod tidy -diff`, `staticcheck ./...`, `govulncheck ./...`, `GOMEMLIMIT=3GiB go test -p 1 -count=1 ./...`. Never `go test -race`. One PR, merge commit.

## Review Focus

1. **Whole-mask tests.** The most common position mask is `b8`, not `80`; code that compares `M` or `S` to a value instead of testing bits loses most records. Task 1 synthetic cases use `b8`, `dc` and `S = 13`.
2. **The 4-byte shift.** Reading 4 bytes late gives (y, z, pad): in range, continuous, wrong. Only the zero word catches it. Task 1 fixture controls.
3. **Dead and two-body characters.** Samples after the owner's death, and the second body of a two-body operator. Task 2 synthetic cases (e), (f).
4. **Order within an entity.** An entity's records are assumed to arrive in tick order (not measured); a late record must not emit a sample or move the sampler back. Task 2 case (h).
5. **Rounds without a frame table.** `positions` is absent, never sampled by ticks (tick rate 120 to 220 per second varies by round). Task 2 case (g).

---

## Observed

Measured on our 42 real rounds (19 Y11S2 build 9838928, 23 Y11S3 build 9950954), four maps, with our own code:

```
Entity record   Tag[0] == 0x60 (update); Payload = bytes after the 4-byte tag
Payload[0]      M      transform present when M & 0x80
Payload[1]      S      (only when M & 0x80); S & 0xE0 never set
S & 1           Payload[2:14]  x, y, z  f32 LE, metres, z up
                Payload[14:18] u32 == 0                       (the zero word)
S & 2           x, y, z, w f32 LE unit quaternion at [18:34], or at [2:18] when S & 1 is clear
S & 4, 8, 0x10  follow; not read here (the position comes first, so these bits do not matter)
```

- 6,520,055 update records; 1,532,706 have `M&0x80`; 1,348,715 of those have `S&1`. The zero word is 0 on 100.000 % of
  them; every value is finite; 99.852 % are in range (|x|, |y| ≤ 2000, |z| ≤ 500, not (0, 0, 0)). 1,984 of the 1,995
  out of range are exactly (0, 0, 0), never on a player character. 855,247 of 855,247 quaternions are unit length.
- Masks: `b8` 693,493 position records, `b0` 293,315, `c0` 165,604, `e0` 93,490, `80` 53,877, then 27 others; S values
  on them include `1f`, `14`, `16`, `18`, `07`, `05`.
- Controls (in range / zero word): 1 byte late 7.2 % / 52.3 %; 2 late 5.8 % / 52.2 %; shuffled 16.1 % / 13.1 %;
  4 late 99.9 % / 42.2 %, with the third value exactly 0 on 100 % (it reads y, z and the zero word).
- Players: Controller link in 42/42 rounds; 10 character handles in 37, 11 in 5 (a two-body operator); 425 of 425
  characters have positions. By motion alone 12 to 20 entities a round move like a person, so the link selects.
- Character records: every 0.033 to 0.042 s (median per round); longest step 2.03 m; 0.030 % of steps over 8 m/s
  horizontally. At the first sample every attacker is farther from the defenders' centroid than any defender: 42/42.
- z has the smallest range in 42/42 rounds; 99.69 % of 658,207 character quaternions are pure yaw. Forward is local +Y:
  `atan2(1 − 2(x² + z²), 2(xy − wz))` is within 45° of travel on 99.4 % of 24,432 windows (conjugate: median 87.7°).
- Deaths (314 kills): a record in the 2 s before the kill in 303; still (< 0.5 m) or silent from kill + 3 s in 309;
  85 move 0.5 to 4.4 m after kill + 1 s. Records go on for a median 3.05 s after the kill (p99 20.1 s, max ~40 s).

## Inferred

- **Certain:** the layout above, for Y11S2 build 9838928 and Y11S3; yaw as defined above; metres with z up.
- **Likely:** the 0.5 to 4.4 m moved after a kill is the body settling; (0, 0, 0) is a "no position" sentinel.
- **Guess:** a two-body player's second handle is the second body; which one is driven is not used here.
- **Not shown:** other seasons; whether x is east; the Entity prelude block; pitch; per-entity record order.

## Scope

- In: the transform parser, the tracker, `positions` in the sidecar, the lab command, one README bullet.
- Out: pitch and the rest of the update body (10); non-player movers; floors, rooms, map alignment (09); the Entity
  prelude block; the round JSON; R6Stats; the `TimelinePositions` comment in `timeline.go` (02 owns it).
- Rule 6 in the contract's prefix form: every update record carrying the bits it reads (`M&0x80` and `S&3`) parses
  on every committed Y11 fixture.
- Old plan: no offset search (M, S at offset 0 of tag `60`) and no gate; records with `S&0x10` are kept, not rejected.
  Its 60-tick fallback without a frame table is dropped (`positions` is absent instead).
- One mechanism: the transform prefix of a character's update records.

## Acceptance

- `go test ./dissect/wire -run TestParseTransform -count=1`, `go test ./dissect/test -run TestTimeline_Positions
  -count=1`: red today (undefined), green when done.
- After `go run . --timeline /tmp/tl <Y11S3 lair fixture>`, `jq .positions.sampleHz` on its sidecar prints `2` and
  `jq '[.positions.samples[].entity] | unique | length'` prints `10` (today `null` and `0`).
- `GOMEMLIMIT=3GiB go test -p 1 -count=1 ./...` is green with no golden diff in `dissect/test/data`.
- With `R6_DISSECT_REPLAY_DIRS` set, `TestPositions_Local` requires on 42 of 42 rounds: every header player has
  samples; zero word and unit quaternion on 100 %; aggregate in range ≥ 99.8 % (99.5 % per tested round, lowest observed 99.711 %); attackers outside the defenders at the first
  sample; no sample after a death; sample pairs over 8 m/s horizontally ≤ 0.1 % (0.030 % measured at full rate).

## Tasks

### Task 1: `wire.ParseTransform`

**Files:** Create `dissect/wire/transform.go`, `dissect/wire/transform_test.go`

**Interfaces:**
- Produces:
  ```go
  type Transform struct {
      HasPosition bool
      X, Y, Z     float32    // metres, z up
      HasRotation bool
      Quat        [4]float32 // x, y, z, w
  }
  // ParseTransform reads the transform prefix of an Entity update record. ok is false when tag[0] != 0x60, M&0x80
  // or S&3 is clear, S&0xE0 is set, a field runs short, the zero word is not 0, a value is not finite, or
  // ||q| − 1| > 1e-3. (0, 0, 0) parses; callers drop it.
  func ParseTransform(tag [4]byte, payload []byte) (Transform, bool)
  // Yaw is the heading of local +Y in degrees, counter-clockwise from world +X, in (−180, 180].
  func (t Transform) Yaw() float32
  ```

- [ ] **Step 1: Write the failing tests.**
  - `TestParseTransform_Synthetic`: `M=b8 S=03`, position (1.5, −2.25, 31.25), zero word, quaternion
    (0, 0, sin 22.5°, cos 22.5°) parses both; `M=dc S=13` (attachment bit) parses both; `M=c0 S=02` reads the
    quaternion at `[2:18]`; `M=80 S=01` gives position only; (0, 0, 0) parses. Each fails: tag `61`; `M=38`;
    `S=20`; `S=04`; zero word 1; quaternion length 1.01; x NaN; payload cut at 13 bytes and at 33.
  - `TestTransformYaw`: identity gives 90; the 22.5° half-angle quaternion above gives 135; (0, 0, 1, 0) gives −90.
  - `TestParseTransform_Fixtures`: on each Y11S2 and Y11S3 fixture, over update records with `M&0x80`: none has
    `S&0xE0`; every one with `S&3` parses; ≥ 99.5 % of positions are in range. Controls on the position records
    (`S&1`), payload rebuilt as `p[:2]` + `p[2+k:]`: for k = 1, 2 and 4 at most 60 % parse, and for k = 4 the read
    position is in range on ≥ 99 % with z exactly 0 on ≥ 99 % (the trap the zero word catches); with `p[2:]`
    shuffled by a fixed seed at most 20 % parse.
  - `FuzzParseTransform`: never panics; on success every value is finite and the read ends inside the payload.
- [ ] **Step 2: Run** them. Expected: FAIL (undefined).
- [ ] **Step 3: Implement**, bit tests only. The file starts with the rule 9 attribution naming `TestParseTransform_Fixtures`.
- [ ] **Step 4: Run** `go test ./dissect/wire -count=1`, and the fuzz target for 30 s. Expected: PASS.
- [ ] **Step 5: Commit** `feat(wire): Entity update transform parser`.

### Task 2: The positions tracker

**Files:** Create `dissect/positions.go`, `dissect/positions_test.go`, `dissect/test/positions_test.go`

**Interfaces:**
- Consumes: `entityTracker`, `registerWireTracker`, `wirePass.characters` (section 02: filled by the order-40
  constructor, so readable in `entity`), `wirePass.tl`, `TimelinePositions`, `TimelinePosition`, `Reader.frameSecondsAt` (rec-port 06), Task 1.
- Produces (registered with order 70, timeline-only):
  ```go
  const positionsSampleHz = 2
  func newPositionsTracker(p *wirePass) wireTracker
  func (t *positionsTracker) hud(uint32, bool, wire.Token)
  func (t *positionsTracker) entity(tick uint32, rec wire.Record)
  func (t *positionsTracker) finish(p *wirePass)
  ```

```
entity: skip if rec.Entity not in p.characters; tr := ParseTransform; skip if !ok or tick < entity's last tick
        if HasRotation: yaw := tr.Yaw()
        if HasPosition and not (0,0,0) and yaw known and s := frameSecondsAt(tick) ok and s >= next:
            keep {tick, s, x, y, z, yaw}; next = (floor(s*2)+1) / 2
finish: tl nil, no character, or no record had a time -> Positions stays nil
        death = earliest Kill (target) or Death (actor) tick of the owner;
        drop samples with tick > death, for every handle of that owner; sort by tick, then entity id
        tl.Positions = {SampleHz: 2, Samples: kept}   // [] when characters exist and nothing was kept
```

- [ ] **Step 1: Write the failing tests.**
  - `TestPositionsTracker` (package `dissect`, synthetic records, frame table at 120 ticks a second): (a) two
    characters updating ticks 0–359 give 6 samples each, at ticks 0, 60, 120, 180, 240, 300; (b) a non-character
    entity gives none; (c) a (0, 0, 0) record at tick 60 is skipped and tick 61 is sampled; (d) position-only
    records before the first rotation give none, later ones carry the last yaw; (e) a Kill event targeting the
    owner at tick 150 leaves ticks 0, 60, 120, and a Death event with that actor does the same; (f) a player with
    two handles gets samples on both and both stop at the death tick; (g) no frame table, `tl == nil`, or an empty
    character map leave `Positions` nil; (h) a record at tick 50 after one at tick 100 changes nothing; (i)
    samples are ordered by tick, then entity id.
  - `TestTimeline_Positions` (package `dissect/test`, each Y11S2 and Y11S3 fixture): `sampleHz == 2`; 10 distinct
    entities, each a `character` entity with 10 distinct owners; at most `2 × spanSeconds × 10 + 10` samples;
    every value finite and `timeSeconds` set; yaw in (−180, 180]; no sample of a player after their death tick;
    each attacker's first sample is farther from the defenders' first-sample centroid than every defender's.
  - `TestPositions_Local` (skips without `R6_DISSECT_REPLAY_DIRS`): the floors under Acceptance.
- [ ] **Step 2: Run** them. Expected: FAIL.
- [ ] **Step 3: Implement** `positions.go`.
- [ ] **Step 4: Run** `GOMEMLIMIT=3GiB go test -p 1 -count=1 ./dissect/...`. Expected: PASS, no golden diff.
- [ ] **Step 5: Commit** `feat(timeline): player positions from the Entity channel`.

### Task 3: Lab command, README, and the plot for the issue

**Files:** Create `cmd/dissect-lab/cmd_positions.go`, `cmd/dissect-lab/cmd_positions_test.go`; Modify `README.md`

- [ ] **Step 1: Write the failing test** `TestRun_Positions`: `dissect-lab positions <lair fixture>` prints one JSON
  line per sample with `tick`, `timeSeconds`, `player` (P1…P10 by header order), `entity`, `x`, `y`, `z`, `yaw`;
  `--csv` prints the same as `tick,timeSeconds,player,entity,x,y,z,yaw`; `--summary` prints one line with `updates`,
  `withPosition`, `zeroWord`, `inRange`, `exactZero`, `unitQuat`, `shift1`, `shift2`, `shift4` (zero-word rates),
  `characters`, `samples`, `over8` and `attackersOutside`, and on the lair fixture `zeroWord == withPosition`.
- [ ] **Step 2: Implement** the command (its own `init()`), samples from `Reader.Timeline`, the summary from `wire`.
- [ ] **Step 3: README bullet** under "Timeline": "`positions` (Y11S2 and Y11S3) samples each player character's
  position (metres, z up, the game's own axes) and yaw (degrees, counter-clockwise from +x) twice a second of
  recording time, until the player dies; `entity` is a `character` entity. Absent without a frame time table."
- [ ] **Step 4: Run** the full list under Global Constraints. Expected: all green.
- [ ] **Step 5: Commit** `feat(lab): positions command; docs: positions`; open the PR ("Part of #85; leaves #85 open").
- [ ] **Step 6: After merge,** post on #85 a top-down `--csv` plot (x against y, colour per P-number) of a round the
  maintainer played; the maintainer closes #85 if the paths are that round.
