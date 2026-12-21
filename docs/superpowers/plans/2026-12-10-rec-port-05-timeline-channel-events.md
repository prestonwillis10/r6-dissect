# rec-port 05: Down and revive attribution from the Timeline channel Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** A `DBNO` event names the player who downed the target and a `Revive` event names the reviver from the replay's Timeline channel, replacing today's kill-feed and score-bonus inference wherever the channel names them.

**Architecture:** `dissect/wire` gets a strict parser for Timeline channel entries in the two forms we hold replays of, and a function that returns the union of a round's entries. `dissect` adds one step in `Read`, right after `resolveHealthEvents`: it pairs each channel down or revive with our event for the same target at the nearest tick and overwrites that event's `username`. If any entry of the round does not parse, the step does nothing.

**Tech Stack:** Go 1.27, standard library only.

**Spec:** `docs/superpowers/specs/2026-12-10-rec-port-design.md` sections 4.5, 5.2 and 6.1. Series: 00 index, 01 wire foundation, 02 bans, 03 characters, 04 reinforcement placer, **05 timeline-channel events**, 06 time base, 07 positions, 08 the downstream stats application ban ingest.

**Issue:** prestonwillis10/r6-dissect#83 (tracking: prestonwillis10/r6-dissect#78)

## Global Constraints

- Repo `prestonwillis10/r6-dissect`. Work in a fresh worktree cut from track/rec-extract after the rec-extract foundation lands. Pass `-R prestonwillis10/r6-dissect` to every `gh` call. Never open a PR on `redraskal/r6-dissect`.
- Go is at `~/.local/go/bin` (not on PATH). The module path stays `github.com/redraskal/r6-dissect`.
- Replay files only: no game binaries or game data. Do not build or run r6-rec-reverse code; read it at `e871d52` as reference text.
- Only the two entry forms we verified are parsed. No form is added for a season we hold no replay of.
- Do not edit `dissect/timeline.go`, `dissect/round_output.go`, `dissect/wirepass.go` or `cmd/dissect-lab/main.go`. In `dissect/reader.go` this section adds exactly one call in `Read`.
- No JSON key is added or removed. Kill credit, kill events, defuser events and stats do not change.
- No committed file, PR or issue text names a player by username.
- Before the PR: the rec-port local gates in the run log. One PR, merge commit.

## Review Focus

1. **One unreadable entry in a round**: nothing is applied for that round. A half-applied mix of channel and inferred names is worse than either. Task 2.
2. **A player downed twice in one round**: each channel down takes its own `DBNO` event (nearest tick), never the same one twice. Task 2.
3. **An actor that is not in the header** (account 0 or unknown): our event keeps what it had. Task 2.
4. **A self-revive** (actor equals target): the event names the player as their own reviver; today it is empty. Task 2, and the README says so.
5. **Seasons whose form we do not parse** (Y10S4–Y11S1, Y11S4): identical output to today, no warning. Task 3 on the Y8/Y9 fixtures and, when present, the Y11S1 corpus.

---

## Observed

Measured on our 42 distinct real rounds (19 Y11S2 and 23 Y11S3). The five committed Y11 fixtures are copies of corpus rounds and are tested separately.

- The channel whose id is the CRC-32 of `TimelineChannel` has 6–10 non-empty entries per round. Each entry is the full list so far. 283 of 283 parse to their last byte in one of two forms:

  ```
  seat = [account u64][image u64][side u32]            side ≤ 16
  tagged form (Y11S3):  [n u32] n × ( [kind u8][tick u32] body )
    kind 1 kill, 2 team kill:  [weapon u64][source u64][actor seat][target seat][headshot u8 ≤ 1]
    kind 3 suicide (synthetic): [weapon u64][source u64][target seat]
    kind 5 down, 7 revive:     [source u64][actor seat][target seat]
    kind 9 phase:              [raw u32]
    kind 10 defuser:           [actor seat][action u8]
  five-list form (Y11S2 build 9838928):
    [n u32] n × ( [tick u32][kind u32][actor seat][target seat][weapon u64][source u64][headshot u8] )   kills; kind 3 = team kill, kind 2 = self-kill when actor == target
    [n u32] n × ( [tick u32][actor seat][target seat][source u64] )                                      downs
    [n u32] n × ( same )                                                                                 revives
    [n u32] n × ( [tick u32][raw u32] )                                                                  phases
    [n u32] n × ( [tick u32][action u32][source u64][actor seat] )                                       defuser
  ```
- Every account id in every event is a header player id.
- **Kills:** 316 in the channel. 308 name the same killer and victim as our kill event. Six name the same victim and a different killer, five because our reader credits the downer. Two are five-list raw kind-2 records whose actor equals their target and correspond to our Death events. No tagged kind-3 record occurs in the 283 entries. The channel precedes our output by a median of 0.025 s and up to 0.432 s on 314 paired events.
- **Source handle:** on matched firearm kills it identifies the killer's character (294 of 294). On matched gadget or explosive kills it identifies the victim's character (13 of 13). The parser consumes the field and leaves it out of ChanEvent.
- **Downs:** 67 in the channel, each matched by a DBNO event of ours for the same target. 61 name the same attacker. Four have no attacker in our output and two name the other of two attackers. Six of our DBNO events have no channel down.
- **Revives:** three in the channel. Two name our reviver. One has actor equal to target, where ours is empty.
- **Defuser:** action 1 names the same planter on 13 plant starts and action 2 on seven plant completions. The corpus has no disable records.
- Fixture effect: in `Y11S3/custom_clubhouse_short` the `DBNO` of P4 (channel tick 37362) gains an attacker, P6. No other committed golden changes.

## Inferred

- **Certain:** the channel is the game's own list of kills, downs, revives and defuser actions, by account id.
- **Likely:** our two contradicting downs are wrong and the channel is right: ours come from the kill feed's credited killer, the channel names the attacker directly.
- **Likely:** actor equal to target on a revive is a self-revive.
- **Guess:** our six extra `DBNO` events are a health state that passes through "downed" on the way to "dead". This plan leaves them alone (spec section 9).

## Scope

- In: `wire.ParseTimelineEntry`, `wire.TimelineEvents`; the attribution step for `DBNO` and `Revive`; a `dissect-lab chanevents` command; README rows.
- Out: kill credit and kill ticks; planter and disabler (already right on every sample); removing our extra `DBNO` events; the Y11S1 kill-only form; the sidecar.
- One mechanism: the channel's down and revive records, matched to our events by target and nearest tick.

## Acceptance

- `go test ./dissect/wire -run TestParseTimelineEntry -count=1` and `go test ./dissect -run TestApplyChanEvents -count=1` are red today (undefined) and green when done.
- After regenerating goldens, `git diff dissect/test/data` shows exactly one changed line: a `username` added to one `DBNO` event in `Y11S3/custom_clubhouse_short.rec.json`.
- `go test ./... -count=1` is green.
- With `R6_DISSECT_REPLAY_DIRS` set to the maintainer's rounds, `TestChanEvents_Local` reports 283 of 283 entries parsed and at least 316 kill and team-kill records in the 42-round corpus, including the two five-list kind-2 self-kills, with every channel down matched to a `DBNO` event, and after the step 0 `DBNO` or `Revive` events that disagree with a matched channel record.

## Tasks

### Task 1: `wire.ParseTimelineEntry`

**Files:**
- Create: `dissect/wire/timelinechan.go`, `dissect/wire/timelinechan_test.go`

**Interfaces:**
- Produces:
  ```go
  type ChanEventKind uint8
  const (
      ChanKill ChanEventKind = 1; ChanTeamKill ChanEventKind = 2; ChanSuicide ChanEventKind = 3
      ChanDown ChanEventKind = 5; ChanRevive ChanEventKind = 7
      ChanPhase ChanEventKind = 9; ChanDefuser ChanEventKind = 10
  )
  type ChanEvent struct {
      Kind          ChanEventKind
      Tick          uint32
      Actor, Target uint64 // account ids; 0 when the kind has none
      Weapon        uint64
      Headshot      bool
      Phase         uint32 // ChanPhase
      Action        uint8  // ChanDefuser
  }
  // ParseTimelineEntry parses one entry payload: the tagged form, else the five-list form.
  func ParseTimelineEntry(p []byte) ([]ChanEvent, bool)
  // TimelineEvents returns the union of the round's entries, sorted by tick then kind.
  // entries counts non-empty envelopes, parsed those that parsed.
  func TimelineEvents(l Layout) (events []ChanEvent, entries, parsed int)
  ```
  The union key is (kind, tick, actor, target, action). Preserve the kind on the wire. Treat ChanKill records with Actor == Target as self-kills when interpreting the events. Reject a five-list raw kind-2 record when Actor and Target differ. ChanSuicide remains available for tagged kind 3 and is covered by a synthetic payload. ChanEvent has no Source field.

- [ ] **Step 1: Write the failing tests.**
  - `TestParseTimelineEntry_Tagged` and `_FiveList`: one hand-built payload per form covering every supported kind; assert every field. Include an actor-equals-target ChanKill record and a synthetic tagged ChanSuicide. Each of these fails to parse: one trailing byte; a count one too high; kind 4 (tagged); side 17; headshot 2 (tagged); a count above 4,096.
  - `TestTimelineEvents_Fixtures`: `Y11S3/custom_lair_plant_stop` has `entries == parsed == 7` and kinds `{kill: 8, phase: 1, defuser: 1}`; `Y11S2/custom_early_plant` has `entries == parsed == 8` and `{kill: 8, down: 2, phase: 1, defuser: 2}`; on every Y11 fixture `entries == parsed` and every non-zero account is a header player id.
  - `FuzzParseTimelineEntry`: never panics.
- [ ] **Step 2: Run** them. Expected: FAIL (undefined).
- [ ] **Step 3: Implement** both forms exactly as in "Observed". The file starts with the attribution comment of spec section 3.6 naming `TestTimelineEvents_Fixtures`.
- [ ] **Step 4: Run** `go test ./dissect/wire -count=1`. Expected: PASS.
- [ ] **Step 5: Commit** `feat(wire): strict Timeline channel entry parser`.

### Task 2: The attribution step

**Files:**
- Create: `dissect/chanevents.go`, `dissect/chanevents_test.go`
- Modify: `dissect/reader.go` (`Read`: one call after `r.resolveHealthEvents()`), `dissect/health.go` (the comment on `resolveHealthEvents` that says the replay does not name the downer)

**Interfaces:**
- Consumes: `r.wireLayout()` (section 01); `newTickIndex`; `MatchUpdate.offset`; Task 1.
- Produces: `func (r *Reader) applyChanEvents()` and the pure helper
  ```go
  // pairChanEvents returns, for each channel event index, the index of the feedback event it
  // pairs with, or -1. ticks[i] is the tick of feedback event i.
  func pairChanEvents(events []wire.ChanEvent, kind wire.ChanEventKind, typ MatchUpdateType,
      feedback []MatchUpdate, ticks []uint32, username func(account uint64) (string, bool)) []int
  ```
  Constant `chanPairWindowTicks = 250`.

Rules:
- Return without doing anything when the round is a partial read, `CodeVersion < Y10S4`, the layout does not walk, the channel is absent, or `parsed != entries`.
- For each channel down in tick order: among `DBNO` events whose `Target` is the channel target's username and that are not yet paired, take the one with the smallest tick distance, if within 250 ticks. Set its `Username` to the actor's username and `TeamKill` to whether actor and target share a team. Skip the record when the actor or the target is not a header player.
- The same for channel revives and `Revive` events, setting `Username` only. Actor equal to target is allowed.
- Events with no paired channel record keep what `resolveHealthEvents` gave them.

- [ ] **Step 1: Write the failing tests** in `chanevents_test.go`:
  - `TestPairChanEvents`: one down pairs with the one `DBNO` of that target; two downs of one target 3,000 ticks apart pair with their own events in order; a `DBNO` 251 ticks away is not paired; an unknown account is not paired; a channel down with no `DBNO` returns -1; a `DBNO` of another target is never taken.
  - `TestApplyChanEvents_Fixture`: after a full read of `Y11S3/custom_clubhouse_short`, the `DBNO` whose target is header player 4 and that had no `username` at the section 01 base now has header player 6's; every other event is unchanged (compare with a read where the step is disabled through a package-level test switch).
  - `TestApplyChanEvents_AllOrNothing`: with the parser stubbed to report `parsed < entries`, the feedback equals the feedback without the step.
- [ ] **Step 2: Run** `go test ./dissect -run 'TestPairChanEvents|TestApplyChanEvents' -count=1`. Expected: FAIL (undefined).
- [ ] **Step 3: Implement** `chanevents.go` and add the call in `Read`. Update the `resolveHealthEvents` comment to say the Timeline channel names the downer when present and the kill-feed rule is the fallback.
- [ ] **Step 4: Run** the tests. Expected: PASS.
- [ ] **Step 5: Commit** `feat(dissect): name downers and revivers from the Timeline channel`.

### Task 3: Goldens, local acceptance, lab command, README

**Files:**
- Create: `cmd/dissect-lab/cmd_chanevents.go`; test in `cmd/dissect-lab/cmd_chanevents_test.go`; `dissect/test/chanevents_local_test.go`
- Modify: `dissect/test/data/replays/valid/Y11S3/custom_clubhouse_short.rec.json`, `README.md` ("Match feedback fields")

- [ ] **Step 1: Regenerate goldens** with `go test ./dissect/test -run TestReader_Read -update` and read the diff. Expected: one added `username` on one `DBNO` event in `custom_clubhouse_short.rec.json`. Any other change is a defect: stop and find it.
- [ ] **Step 2: Write** `TestChanEvents_Local` (skips unless `R6_DISSECT_REPLAY_DIRS` is set): logs entries and parsed per round and in total; counts channel kills, self-kills, downs and revives, how many paired, how many changed our event, and lists each change as `round, tick, target P-number, old attacker P-number or "-", new attacker P-number`; fails if any entry of a `CodeVersion >= Y11S2` round does not parse or a channel down is unpaired.
- [ ] **Step 3: Write the failing test** `TestRun_ChanEvents` and implement `dissect-lab chanevents <round>`: one JSON line per channel event with `tick`, `kind`, `actor` and `target` as P-numbers, `action`, `headshot`, and `ours` (the tick of the paired feedback event, when there is one).
- [ ] **Step 4: README:** in the feedback table, the `DBNO` row says "`username` is the player who downed `target`: read from the replay's Timeline channel when it has one (checked on Y11S2 and Y11S3), otherwise the player the kill feed credits with the kill; empty when neither names one". The `Revive` row says "`username` is the reviver, from the Timeline channel when present, otherwise the teammate with a matching +50 score; a self-revive names the player as their own reviver".
- [ ] **Step 5: Run** the rec-port local gates in the run log. Expected: all green.
- [ ] **Step 6: Commit** `feat(lab): chanevents command; docs: where down and revive names come from`.
