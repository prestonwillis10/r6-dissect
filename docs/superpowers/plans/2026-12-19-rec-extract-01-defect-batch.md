# rec-extract 01: Defect batch Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Four defects in what the parser reads or outputs today are fixed: the HUD receiver rule, the 16-bit frame limit, the round timestamp, and the win condition after a plant.

**Architecture:** Four independent changes, one file each plus tests, one commit each. None adds a tracker or a channel. Two of them change committed goldens, and only in the keys named below.

**Tech Stack:** Go 1.26, standard library only.

**Spec:** `docs/superpowers/specs/2026-12-19-rec-extract-design.md` sections 3 (decision 3), 6.1 and 6.2 (`timestampLocal`). Series: 00 index, **01 defect batch**, 02 foundation, 03 HUD stats, 04 positions, 05 watching, 06 effects, 07 bomb site, 08 rooms, 09 lookup tables, 10 pawn state, 11 pings and impacts.

**Issues:** prestonwillis10/r6-dissect#90, #91, #92, #93. Each issue holds the measurements; this plan holds the tasks. The fifth defect, #94 (attacker spawn), needs the wire pass and is in section 02.

**Evidence (private notes):** reports `V2-hud-verified.md` (C), `V6-container-verified.md` (D, I), `V3-places-verified.md` (F), and the two lead checks `probes/lead-receiver-rule/`, `probes/lead-roundstate/`.

## Global Constraints

- Repo `prestonwillis10/r6-dissect`. Base is `main` (`6d126a6`), not the series track: this batch does not need the rec-port work. Run it with `/fix-loop`, one slot per issue. Pass `-R prestonwillis10/r6-dissect` to every `gh` call. Never open a PR on `redraskal/r6-dissect`.
- Go is at `~/.local/go/bin` (not on PATH). The module path stays `github.com/redraskal/r6-dissect`.
- A golden changes only in the keys its task names. Regenerate with `go test ./dissect/test -run TestReader -update` and read the diff.
- No committed file, PR or issue text names a player by username.
- Commit messages start with `fix(...)`. Never label a code change `docs(...)`.
- Before each PR: `go build ./...`, `go vet ./...`, `gofmt -l .`, `go mod tidy -diff`, `staticcheck ./...`, `govulncheck ./...`, `GOMEMLIMIT=3GiB go test -p 1 -count=1 ./...`. Never `go test -race`.
- After the batch lands on `main`, `track/rec-port` merges `main` before its own landing. `wire/tlv.go` and `wire/container.go` differ on the track only by additions, so no conflict is expected in the changed lines.

## Review Focus

1. **A block whose first token carries no handle.** Its `Object` stays the zero handle, as today. Task 1.
2. **A header first word that is a multiple of 65,536** (low half zero). It was rejected before for a second reason and must be accepted now; only an all-zero word is rejected. Task 2.
3. **A `starttime` that is present but empty, not a number, or not positive.** The round falls back to `datetime` with `timestampLocal: true`; it never fails the read. Task 3.
4. **An attacking winner after a plant with one defender still alive** (a detonation, or a defender who left). It stays `DefusedBomb`. Task 4.
5. **The lab `graph` command.** Its ancestor answers move with task 1; its test must be re-read, not blindly regenerated. Task 1.

---

## Observed

At `6d126a6`, measured on our 42 real rounds (19 Y11S2 build 9838928, 23 Y11S3 build 9950954):

- **#90.** `DecodeBlock` makes a reference's target the current object. 47,181 unnamed value tokens get a different object than under the owner reading, and the owner reading puts gadget and reload fields on the right class (4,562 of 4,593 against 2,554). The fields today's output reads are not among them: `FFFD5262`, `67DE20F8`, `1837466C` and `1F07EFC9` have the same object under both readings on all 42 rounds. 22,524 of 69,277 reference tokens change owner, so `wire.Graph` edges move.
- **#91.** `parseHeader` requires the high half of the header's first u32 to be zero. That word is the round's last frame number. Raising it by 65,536 on three real buffers gives 0 channels and `ErrNoEnvelopes`. Our highest real value is 48,636.
- **#92.** `datetime` is the recorder's local time, parsed as UTC. On 23 of 23 Y11S3 rounds it is exactly 4.000 h behind `starttime` (Unix epoch milliseconds, Y11S3 only).
- **#93.** 8 of 8 attacker wins after a completed plant are labelled `DefusedBomb`. In all 8 every defender is dead and the round ended 0.03 to 0.17 s after the last death, at most 34.7 s after the plant. Three of them are committed fixtures.

## Inferred

- **Certain:** each defect is in the lines the task names; none is missing data.
- **Likely:** task 1 changes no golden. The check above covers the fields read today; `buildEntities` uses `Graph.Class` only.
- **Not shown:** a detonation, a completed disable, a defender win after a plant, a real round past 65,536 frames. Tasks 2 and 4 cover them with synthetic input.

## Scope

- In: the four changes; their tests; the three goldens' `winCondition`; every Y11 golden's `timestamp` or `timestampLocal`; one README line for `timestampLocal`.
- Out: attacker spawn (#94, section 02); reading header pairs by count and `endtime`; the result code from the HUD (section 03); replacing the container walker.

## Acceptance

- `go test ./dissect/wire -run 'TestDecodeBlock_UnnamedAfterRefKeepsOwner|TestWalk_LastFrameAbove16Bits' -count=1` and `go test ./dissect -run 'TestHeader_Timestamp|TestRoundEnd_EliminationAfterPlant' -count=1` are red at `6d126a6` and green when done.
- `go test ./... -count=1` is green. Golden diff: `winCondition` on `Y11S2/custom_early_plant`, `Y11S2/custom_solid_snake` and `Y11S3/custom_fortress_plant`; `timestamp` on the three Y11S3 goldens; an added `timestampLocal: true` on every other golden. Nothing else.
- With `R6_DISSECT_REPLAY_DIRS` set: `TestReceiverRule_Local` finds no `14D1BD4F` or `3EB243DC` token on an object of class `5F85CC85`; `TestWinCondition_Local` finds 8 rounds with a completed plant and an attacking winner, all `KilledOpponents`.

## Tasks

### Task 1: Receiver rule in `DecodeBlock` (#90)

**Files:**
- Modify: `dissect/wire/tlv.go` (the doc comment above `DecodeBlock` and the `switch` that sets `cur`, lines 236-246), `dissect/wire/tlv_test.go`, `cmd/dissect-lab/main_test.go` only if the `graph` expectation moves

**Interfaces:**
- Produces: `DecodeBlock` keeps its signature. `Token.Object` of a token without its own handle is the handle of the last token in the block that carried one (lot header, named value, named reference). A reference's `Target` never becomes the current object.

- [ ] **Step 1: Write the failing test** `TestDecodeBlock_UnnamedAfterRefKeepsOwner`, with the helpers already in `tlv_test.go` and handles A, B, C:
  - `tlvValueNamed(A,…)`, `tlvRef(→B)`, `tlvValue(…)`: tokens 2 and 3 have `Object == A`.
  - `tlvRefNamed(A, →B)`, `tlvValue(…)`: token 2 has `Object == A`.
  - `tlvBatch(A,…)`, `tlvRef(→B)`, `tlvRef(→C)`, `tlvValueIndexed(…)`: tokens 2, 3 and 4 have `Object == A`.
  - `tlvRefNamed(A, →null)`, `tlvValue(…)`: token 2 has `Object == A` (unchanged behaviour).
  - a block that starts with `tlvValue(…)`: `Object` is the zero handle.
- [ ] **Step 2: Run** `go test ./dissect/wire -run TestDecodeBlock -count=1`. Expected: the new test FAILS with `Object == B`; note which existing cases of `TestDecodeBlock_EveryOpcode` encode the old rule.
- [ ] **Step 3: Implement.** `cur = t.Object` whenever the token is named; nothing else moves `cur`. Rewrite the doc comment to state the rule. Update the existing cases noted in step 2.
- [ ] **Step 4: Add** `TestReceiverRule_Local` in `dissect/wire` (skips unless `R6_DISSECT_REPLAY_DIRS` is set): over the HUD stream of every round (`main` has no prelude reader; the prelude block is covered later by section 02's `TestHUDNames_Behaviour`), build a `wire.Graph` and require that no `14D1BD4F` or `3EB243DC` value token has an `Object` whose `Graph.Class` is `5F85CC85`.
- [ ] **Step 5: Run** `GOMEMLIMIT=3GiB go test -p 1 -count=1 ./...`. Expected: PASS with no golden diff. If the `dissect-lab graph` test fails, compare old and new output by hand, keep the new one only where an edge's owner moved from a reference target to the object that named itself, and list the changed lines in the PR.
- [ ] **Step 6: Commit** `fix(wire): a reference does not change the receiver of unnamed tokens`.

### Task 2: Frame numbers above 16 bits (#91)

**Files:**
- Modify: `dissect/wire/container.go` (`parseHeader`, line 106, and the comment above it), `dissect/wire/container_test.go`

**Interfaces:**
- Produces: `parseHeader` accepts any non-zero first u32. `Walk` is otherwise unchanged.

- [ ] **Step 1: Write the failing tests.**
  - `TestWalk_LastFrameAbove16Bits`: for each Y11S2 and Y11S3 fixture, walk the decompressed buffer, then walk a copy in which the u32 at `Channel.Start` of every channel with `HasHeader`, and the u32 at `len(b)-12` (the terminator), are raised by 65,536, and require the same channel ids, the same envelope count per channel and the same `UnplacedBytes()`.
  - `TestParseChannelHeaderAt` gains two cases: first u32 `0x00010000` is accepted; `0x00000000` is rejected.
  - `TestWalk_Synthetic` gains a variant built with `channelHeaderN(id, 70000, …)` and `terminator(70000)`.
- [ ] **Step 2: Run** them. Expected: FAIL with `wire: no channels or envelopes found`.
- [ ] **Step 3: Implement:** replace `(x[0] == 0 && x[1] == 0) || x[2] != 0 || x[3] != 0` by a test that all four bytes are zero. Correct the comment "a non-zero low half and a zero high half".
- [ ] **Step 4: Run** `go test ./dissect/wire -count=1`. Expected: PASS, and `TestWalk_Fixtures` still reports `unplaced == prelude + 12` on every fixture (the removed condition also filtered false headers; this is the check that it was not needed for that).
- [ ] **Step 5: Commit** `fix(wire): accept channel headers whose frame number needs more than 16 bits`.

### Task 3: Round timestamp (#92)

**Files:**
- Modify: `dissect/header.go` (`Header`, `readHeader` lines 497-502), `dissect/print.go` (line 17), `dissect/header_test.go`, goldens, `README.md`

**Interfaces:**
- Produces: `Header.TimestampLocal bool` with tag `json:"timestampLocal,omitempty"`, declared directly after `Timestamp`; and
  ```go
  // headerTimestamp returns the round's start. With a usable starttime (Unix epoch milliseconds) it is
  // that instant in UTC, truncated to the second, and local is false. Otherwise it is datetime parsed
  // as written, and local is true: the recorder's wall clock, offset unknown.
  func headerTimestamp(props map[string]string) (t time.Time, local bool, err error)
  ```

- [ ] **Step 1: Write the failing tests** in `dissect/header_test.go`:
  - `TestHeader_TimestampFromStartTime`: `datetime` `2026-10-18-19-55-48` with `starttime` `1792367748554` gives `2026-10-18T23:55:48Z`, `local == false`.
  - `TestHeader_TimestampLocalWithoutStartTime`: the same `datetime` with no `starttime` gives `2026-10-18T19:55:48Z`, `local == true`.
  - `TestHeader_TimestampBadStartTime`: `starttime` of `""`, `"abc"`, `"0"` and `"-5"` each give the `datetime` value and `local == true`; a `datetime` that does not parse is still an error.
- [ ] **Step 2: Run** `go test ./dissect -run TestHeader_Timestamp -count=1`. Expected: FAIL (undefined).
- [ ] **Step 3: Implement** `headerTimestamp` and call it from `readHeader`. In `print.go` print `Timestamp.UTC()` and append ` (recorder local time)` when `TimestampLocal` is set, instead of `Timestamp.Local()`.
- [ ] **Step 4: Regenerate the goldens** and read the diff: `timestamp` moves on the three Y11S3 goldens by a whole number of hours; every other golden gains `"timestampLocal": true`; nothing else.
- [ ] **Step 5: README:** in the output description, one line: "`timestamp` is UTC when the replay carries a start time (Y11S3 and later). On older replays it is the recording machine's local time and `timestampLocal` is `true`."
- [ ] **Step 6: Commit** `fix(header): take the round timestamp from starttime, mark local time`.

### Task 4: Elimination after a plant (#93)

**Files:**
- Modify: `dissect/time.go` (the `switch` at lines 335-359), `dissect/roundend_test.go`, three goldens

**Interfaces:**
- Produces: for `CodeVersion >= Y9S4`, an attacking winner whose opponents are all dead gets `KilledOpponents` whether or not the defuser was planted. Every other branch is unchanged.

- [ ] **Step 1: Write the failing tests** in `dissect/roundend_test.go`, built like `TestRoundEnd_DecidedConditions` (attack on team 0 with the score, `roundEndPlayers()`):
  - `TestRoundEnd_EliminationAfterPlant`: feed `DefuserPlantComplete` by `a1`, then `Death` of `d1` and `d2`: want `KilledOpponents`.
  - the same with the two deaths before the plant: want `KilledOpponents`.
  - `TestRoundEnd_PlantWithDefenderAlive`: plant, then `Death` of `d1` only: want `DefusedBomb`.
  - the existing case "plant, attack wins" (no deaths) still wants `DefusedBomb`, and `TestRoundEnd_UnattributedPlantDefenseWin` still wants `DisabledDefuser`.
- [ ] **Step 2: Run** `go test ./dissect -run TestRoundEnd -count=1`. Expected: the two elimination cases FAIL with `DefusedBomb`.
- [ ] **Step 3: Implement:** insert, after the `planted && roles[winner] == Defense` case and before `case planted:`, a case `roles[winner] == Attack && sizes[loser] > 0 && deaths[loser] >= sizes[loser]` that sets `KilledOpponents`.
- [ ] **Step 4: Add** `TestWinCondition_Local` in `dissect/test` (skips unless `R6_DISSECT_REPLAY_DIRS` is set): every round with a `DefuserPlantComplete` and an attacking winner whose five opponents all have a `Kill` or `Death` event is `KilledOpponents`; require at least 8 such rounds.
- [ ] **Step 5: Regenerate the goldens** and read the diff: `winCondition` on `Y11S2/custom_early_plant`, `Y11S2/custom_solid_snake`, `Y11S3/custom_fortress_plant`; nothing else.
- [ ] **Step 6: Commit** `fix(time): an elimination after a plant is KilledOpponents`.
