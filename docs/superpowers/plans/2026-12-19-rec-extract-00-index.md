# rec-extract: series index

Defect fixes and new data for `prestonwillis10/r6-dissect`, from the 2026-12-19 survey of other replay
decoders and its verification on our own 42 rounds. Design contract:
`docs/superpowers/specs/2026-12-19-rec-extract-design.md`. Evidence: the maintainer's private
measurement notes, not in this repository (start at their `00-SUMMARY.md`). Written 2026-12-19 against
r6-dissect `main` `6d126a6` and `track/rec-port` `d0379fa`.

## Sections

| # | Plan | Issue | Wave | Depends on | Gate |
|---|---|---|---|---|---|
| 01 | `2026-12-19-rec-extract-01-defect-batch.md` | r6-dissect #90 #91 #92 #93 | 1 | — | none |
| 12 | `2026-12-19-rec-extract-12-item-names.md` | r6-dissect #105 | 1 | — (base `main`) | none |
| 02 | `2026-12-19-rec-extract-02-foundation.md` | r6-dissect #96 (foundation), #94 (attacker spawn) | 2 | 01; rec-port track landed | none |
| 03 | `2026-12-19-rec-extract-03-hud-stats.md` | r6-dissect #97 | 3 | 02; rec-port 06 | none |
| 04 | `2026-12-19-rec-extract-04-positions.md` | r6-dissect #85 (re-scoped) | 3 | 02; rec-port 03, 06 | the maintainer's look at a plot, before the issue closes |
| 05 | `2026-12-19-rec-extract-05-watching.md` | r6-dissect #98 | 3 | 02; rec-port 03, 06 | none |
| 06 | `2026-12-19-rec-extract-06-effects.md` | r6-dissect #99 | 3 | 02; rec-port 03, 06 | none |
| 07 | `2026-12-19-rec-extract-07-bomb-site.md` | r6-dissect #100 | 3 | 02; rec-port 06 | none |
| 08 | `2026-12-19-rec-extract-08-rooms.md` | r6-dissect #101 | 3 | 02; rec-port 06 | none |
| 11 | `2026-12-19-rec-extract-11-pings-impacts.md` | r6-dissect #104 | 3 | 02; rec-port 03, 06 | none |
| 09 | `2026-12-19-rec-extract-09-lookup-tables.md` | r6-dissect #102 | 4 | 04, 07, 08 | first task measures the room-cell agreement and stops below 90%; tables for maps we lack wait on permission |
| 10 | `2026-12-19-rec-extract-10-pawn-state.md` | r6-dissect #103 | 4 | 02; rec-port 03, 05, 06 | stance output (part B, a second PR) waits on a scripted round |

## Waves

```
wave 0   finish rec-port: #87 (time base), #88 (bans), #89 (characters) → track/rec-port → main      ← existing lane
wave 1   01 defect batch (base main, /fix-loop)        12 item names (base main)                      ← can run beside wave 0
            │
wave 2   02 foundation: HUD players, attacker spawn (#94), every output declaration
            │
wave 3   03 HUD stats   04 positions   05 watching   06 effects   07 bomb site   08 rooms   11 pings  ← parallel
         rec-port 05 (Timeline channel events, #83, amended below)                                   ← same wave
            │               │                            │            │             │
wave 4   09 lookup tables (floors, room cells, site key)               10 pawn state
gated    09 tables from a non-public source      10 part B (stance)      04 issue close (plot)
```

- Wave 0 is not new work. It is the open rec-port lane: PR #87 has one advisory nit, #88 and #89 have had
  no reviewer. Sections 02 and later need rec-port 01 (wire pass), 03 (Controller link) and 06 (time base)
  in their base. Resume it with `/resume-lane`; landing the track on `main` needs the maintainer's go.
- Wave 1 needs none of that and can start now. Section 12 and the rec-port track each add
  `THIRD_PARTY_NOTICES.md`; whichever lands on `main` second keeps both entries.
- Wave 3 sections share no file except `README.md` (each lab test is its own `cmd_<name>_test.go`; rec-port
  05's lab test moves out of `main_test.go` the same way). Section 02 declares every output field and type, so
  sections 03–11 never edit `timeline.go`, `round_output.go`, `stats.go`, `wirepass.go` or the lab's `main.go`.
- Value order inside wave 3, if not all are run: 04 positions, 03 HUD stats, 05 watching, 06 effects,
  07 bomb site, 08 rooms, 11 pings.

## Running it

- Wave 1: `/fix-loop` on #90–#93, base `main`. Section 12 is one more PR on `main`, by `/ship-pr`.
- Waves 2–4: `/wave-ship-loop` on a new track `track/rec-extract`, cut from `main` after the rec-port track
  has landed and wave 1 is in. One PR per section into the track, merge commits; the track goes to `main`
  at the end of each wave. CI runs locally and on PRs into `main` only.
- Workers never run `go test -race`. The contract's rule 10 lists the commands; put them in every brief.
- Acceptance on uncommitted rounds needs `R6_DISSECT_REPLAY_DIRS` pointing at the 42 rounds. Without it
  those tests skip and the PR must say so.
- Issues for sections 02–12 were filed on 2026-12-19: tracking #95 (body: the contract), sections #96–#105 as in
  the table, section 04 on #85 (re-scoped), rec-port 05 on #83 (amendments in a comment); label `rec-extract`.
  Each section issue body is the plan file from its `---` line down, built by the handoff's `make-issue-body.py`.
- The series was checked once across plans on 2026-12-19 (shared names, types, orders, file ownership,
  dependencies, contract rules, key figures against the measurements); the 17 findings are applied.

## Changes to the rec-port series

- **rec-port 07 (positions, #85)** is replaced by section 04 here. Its research gate (find the offset, then
  four machine checks) is met by the survey's measurement; only the look at a plot remains.
- **rec-port 05 (Timeline channel events, #83)** is not implemented yet and section 10 needs it
  (`wire.TimelineEvents`, for the kill tick). It runs in wave 3 of this series on `track/rec-extract`. It
  stands as written, with three amendments measured on the 42 rounds:
  - A `ChanKill` whose actor is its target is a self-kill and is handled as one. `ChanSuicide = 3` stays as
    a constant but no record of that kind exists on our rounds (0 of 283 entries), so it is covered by a
    synthetic test only.
  - `ChanEvent` has no `Source` field and does not gain one. The record's source handle is the killer's
    character on firearm kills and the victim's on gadget kills; it never names a device.
  - The counts in the plan and in the rec-port spec section 2 fall to 283 entries and 316 kills, because
    the five fixtures are copies of corpus rounds.
- **rec-port 04 (reinforcement placer, #82)**: section 06 finds the reinforced wall from its own effect
  (377 of 385 placements) and can replace the "new entity 5 to 60 ticks later" search. The placer itself
  is still open and still gated on the viewer check.
- **rec-port 08 (R6Stats ban ingest)** is unchanged and still waits on the vendor bump (R6Stats #35).

## Decisions

Settled by the maintainer on 2026-12-19 (contract section 3): names are used when the CRC matches and a
test shows the behaviour; lookup tables of game-file origin are allowed; a planted-then-eliminated round is
`KilledOpponents`; no outside fixtures are expected, so gaps are covered with synthetic tests and our own
controlled rounds.

Still open:

1. **Tables for maps we hold no round of** (section 09): floor heights and bomb ids exist only in a
   non-public source and wait for its owner's permission. Everything section 09 ships today is either
   derived from our own rounds or copied from the MIT reference. Section 09's first task also measures how
   often a room looked up from a position agrees with the HUD room, and stops below 90% (a chosen bar).
2. **Four item ids left unnamed on purpose** (section 12): a row is added when a replay of ours shows the
   id on an operator and slot that fits the name.
3. **New exported functions** (section 09): `dissect.RoomAt`, `dissect.FloorAt` and
   `dissect.LookupCoverage` become public API of the parser.
4. **Plot check for section 04**: one round the maintainer knows.
5. **Scripted round for section 10 part B**: stand, crouch, prone, lean each way, aim, with times noted.
6. **Trade window.** Ours is 3 s between consecutive kills; the reference uses 5 s. Not part of this series.
7. **Controlled rounds** worth recording, in the contract's section 8 table.

## Not in the series

R6Stats ingest of the new keys. `gmSettings` key names (nobody has them; they need controlled custom
games). The Sound channel. Seasons before Y11S2 build 9838928 (four blockers measured: the walker finds no
channels on Y8, the frame-table reader takes the newer container only, Entity record lengths are 16-bit
before Y11, and the channel sniffer mislabels Y9S1 HUD). Y11S4 layouts (no replay of ours). Reading header
pairs by count (`endtime`). Replacing the container walker with the block grammar. Map and game-mode ids we
cannot test on a replay we hold.
