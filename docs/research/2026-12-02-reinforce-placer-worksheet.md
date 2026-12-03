# Reinforcement placer worksheet (issue #22 gate)

Issue #22 ships an inferred placer per reinforcement only if a simple rule matches what the in-game replay viewer shows on at least 18 of 20 placements. This worksheet holds the rule's answers. The operator fills in the last two columns from the viewer.

## The rule

For each reinforcement start (the defenders' counter `67DE20F8` goes down), take the players whose field `A4DC8DD4` takes the 1-byte value `00` within ticks `[t, t+70]` (about 0 to 0.3 s) of the counter change at tick `t`. The placer is the defender with the earliest such token. On a tie for the earliest tick, or with no defender candidate, the rule names nobody.

## Read this first

- **Only R02 is new data.** R01 (`Match-2026-10-18_18-19-54-14012-R01`) is byte-identical to the committed fixture `dissect/test/data/replays/valid/Y11S3/custom_fortress_plant.rec`.
- **R02 has one certain miss.** Row 8 has no candidate, so the rule names nobody. Score it ✗.
- **R02 has one count-2 placement (rows 3a and 3b).** At tick 3102 the counter drops by 2 in one frame. It counts as **two** placements. The rule names one defender per counter change, the earliest candidate, which is **D4**. That name applies to both rows. Score them like this:
  - **3a** is ✓ if D4 placed at least one of the two reinforcements. Otherwise ✗.
  - **3b** is ✓ only if D4 placed both. Otherwise ✗.
  - So D4 placing both gives 2 hits, D4 placing exactly one gives 1 hit and 1 miss, and D4 placing neither gives 2 misses. Write down who placed each one in the Notes line under the R02 table, whatever the score.
- **Pass rule: at least 18 hits out of 20 rows.** Rows 3a and 3b count as two rows. The two R01 cancels are not scored. If the gate fails, close the attribution part of #22 with an evaluation note that records the pattern of the misses, and ship nothing past the lab command.
- **Real handles.** Running `dissect-lab reinforce` again prints real player handles. In this worksheet the R02 defenders are slot labels D1–D5, numbered in header player order among that round's defenders. Map them with the private key file `/home/prest/r6-dissect-private/2026-12-02-reinforce-placer-key.md`. **Never commit the raw output of the command** for R02.
- **The clock may be off by 1 s.** Check row 1 of either round against the viewer before you score.

## How to regenerate

From the repository root, with Go on the PATH:

```bash
go run ./cmd/dissect-lab reinforce --markdown "/mnt/c/Users/prest/Downloads/TEST REPLAYS/Match-2026-10-18_19-08-03-14012/Match-2026-10-18_19-08-03-14012-R02.rec"
go run ./cmd/dissect-lab reinforce --markdown "/mnt/c/Users/prest/Downloads/TEST REPLAYS/Match-2026-10-18_18-19-54-14012/Match-2026-10-18_18-19-54-14012-R01.rec"
```

Leave out `--markdown` to get one JSON line per counter change, with the object handles and every candidate (attackers too). The tables below come from that output, with these edits made by hand:

- R02 handles are replaced with D-labels.
- The count-2 event is split into rows 3a and 3b.
- The cancels are moved to their own table.

## How to fill it in

- **Clock** is the countdown that the viewer shows for the phase: Prep counts down from 0:45, Action from 3:00. The value is the replay's millisecond clock rounded up.
- **Tick** and **Elapsed** come from the replay. Elapsed is negative in Prep: −39.4 means 39.4 s before Action starts.
- In the viewer, find who starts the reinforcement at that clock time. Write that player in **Actual placer (viewer)**, using the D-label for R02 players.
- In **Match**, put ✓ when the actual placer equals the rule's placer. Put ✗ when they differ, and also when the rule's placer is blank. Rows 3a and 3b follow the count-2 rule above.

## Round 1: `Match-2026-10-18_19-08-03-14012` R02 (ClubHouse, 10 placements)

Defenders (team 1), as slot labels in header order. The key is in the private file.

| Label | Operator |
|---|---|
| D1 | Mute |
| D2 | Noor |
| D3 | Mira |
| D4 | Warden |
| D5 | Thorn |

| # | Clock | Phase | Tick | Elapsed (s) | Remaining after | Rule's placer | Candidates (dt ticks; * = defender) | Actual placer (viewer) | Match ✓/✗ |
|---|---:|---|---:|---:|---:|---|---|---|---|
| 1 | 0:40 | Prep | 881 | −39.4 | 9 | D2 | D2* 0 | | |
| 2 | 0:32 | Prep | 2700 | −31.1 | 8 | D1 | D1* 22 | | |
| 3a | 0:30 | Prep | 3102 | −29.2 | 6 | D4 (count-2 rule) | D4* 0, D2* 46 | | |
| 3b | 0:30 | Prep | 3102 | −29.2 | 6 | D4 (count-2 rule) | D4* 0, D2* 46 | | |
| 4 | 0:27 | Prep | 3815 | −26.0 | 5 | D3 | D3* 48 | | |
| 5 | 0:26 | Prep | 3919 | −25.6 | 4 | D1 | D1* 24 | | |
| 6 | 0:24 | Prep | 4398 | −23.5 | 3 | D2 | D2* 49 | | |
| 7 | 0:15 | Prep | 6573 | −14.3 | 2 | D2 | D2* 54 | | |
| 8 | 0:09 | Prep | 8258 | −8.7 | 1 | | (none) | | ✗ |
| 9 | 2:56 | Action | 11147 | 4.2 | 0 | D3 | D3* 43 | | |

Rows 3a and 3b: the counter drops 8 → 6 in one frame, and two surfaces (`beab09f0`, `bfab09f0`) change state. D2 at dt 46 is listed as a candidate only. The rule does not name D2.

Notes (who placed each of 3a and 3b, and anything else seen):

## Round 2: `Match-2026-10-18_18-19-54-14012` R01 (Fortress, 10 placement starts, 2 cancels)

This round is byte-identical to the fixture `dissect/test/data/replays/valid/Y11S3/custom_fortress_plant.rec`, so its handles are already public.

Defenders (team 1): Ren.HRC (Mira), Breck.HRC (Warden), kodexHLB.HRC (Ela), ZagHLB.HRC (Azami), drew.DD (Wamai).

| # | Clock | Phase | Tick | Elapsed (s) | Remaining after | Rule's placer | Candidates (dt ticks; * = defender) | Actual placer (viewer) | Match ✓/✗ |
|---|---:|---|---:|---:|---:|---|---|---|---|
| 1 | 0:42 | Prep | 939 | −41.2 | 9 | kodexHLB.HRC | kodexHLB.HRC* 0 | | |
| 2 | 0:40 | Prep | 1283 | −39.8 | 8 | Ren.HRC | Ren.HRC* 0, ZagHLB.HRC* 53 | | |
| 3 | 0:40 | Prep | 1336 | −39.6 | 7 | ZagHLB.HRC | ZagHLB.HRC* 0 | | |
| 4 | 0:35 | Prep | 2632 | −34.0 | 6 | drew.DD | drew.DD* 48, ZagHLB.HRC* 56 | | |
| 5 | 0:29 | Prep | 3862 | −28.7 | 5 | drew.DD | drew.DD* 44 | | |
| 6 | 0:25 | Prep | 4670 | −25.0 | 4 | kodexHLB.HRC | kodexHLB.HRC* 24 | | |
| 7 | 0:24 | Prep | 4898 | −24.0 | 4 | kodexHLB.HRC | kodexHLB.HRC* 31 | | |
| 8 | 0:19 | Prep | 6239 | −18.7 | 3 | ZagHLB.HRC | ZagHLB.HRC* 52 | | |
| 9 | 0:17 | Prep | 6746 | −16.7 | 3 | ZagHLB.HRC | ZagHLB.HRC* 44 | | |
| 10 | 0:14 | Prep | 7466 | −13.6 | 2 | Ren.HRC | Ren.HRC* 51 | | |

Cancels (not scored). Each one undoes the start just before it on the same surface, and a new start follows shortly after:

| After row | Clock | Tick | Elapsed (s) | Remaining after |
|---|---:|---:|---:|---:|
| 6 | 0:25 | 4771 | −24.5 | 5 |
| 8 | 0:19 | 6355 | −18.3 | 4 |

While you are on these rows, also note whether the same player restarts the placement (rows 7 and 9). That decides whether a cancel should carry the placer of the start it undoes.

## Tally

| Round | Placements | ✓ | ✗ |
|---|---:|---:|---:|
| 19-08-03 R02 | 10 | | |
| 18-19-54 R01 | 10 | | |
| **Total** | **20** | | |

Gate: total ✓ ≥ 18.
