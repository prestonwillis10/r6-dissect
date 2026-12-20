# rec-port: series index

Port of the structural decoders worth having from `github.com/SorrowXXX/r6-rec-reverse` (commit `e871d52`) into
`prestonwillis10/r6-dissect`, plus downstream ingest of the first result. Design contract:
`docs/superpowers/specs/2026-12-10-rec-port-design.md`. Written 2026-12-10 against r6-dissect `6d126a6`.

## Landing scope

The track landing covers sections 01, 02, 03 and 06. Section 04 stays held on its viewer check. Sections 05 and 07 continue in rec-extract. Section 08 is downstream ingest work.

## Sections

| # | Plan | Issue | Wave | Depends on | Gate |
|---|---|---|---|---|---|
| 01 | `2026-12-10-rec-port-01-wire-foundation.md` | r6-dissect #79 | 1 | — | none |
| 02 | `2026-12-10-rec-port-02-bans.md` | r6-dissect #80 | 2 | 01 | none |
| 03 | `2026-12-10-rec-port-03-characters.md` | r6-dissect #81 | 2 | 01 | none |
| 04 | `2026-12-10-rec-port-04-reinforcement-placer.md` | r6-dissect #82 | 2 | 01 | Part B waits on the maintainer's viewer check |
| 05 | `2026-12-10-rec-port-05-timeline-channel-events.md` | r6-dissect #83 | 2 | 01 | none |
| 06 | `2026-12-10-rec-port-06-time-base.md` | r6-dissect #84 | 2 | 01 | none |
| 07 | `2026-12-10-rec-port-07-positions.md` | r6-dissect #85 | 3 | 01, 03, 06 | Part B waits on four machine checks and the maintainer's look at a plot |
| 08 | Downstream ingest plan | Downstream tracking issue | 3 | 02 landed and vendored into the downstream stats application | none |

Tracking issue with the design contract: r6-dissect #78.

## Waves

```
wave 1   01 wire foundation
            │
wave 2   02 bans   03 characters   04 placer (part A)   05 down/revive names   06 time base      ← parallel
            │           │                                                          │
wave 3   08 ingest      └──────────────── 07 positions (part A) ───────────────────┘
gated    04 part B (viewer check)        07 part B (machine checks + plot)
```

- Wave 2 sections share no file except `README.md` (one bullet or section each; keep all, in section order),
  the fixture goldens (02 adds a `bans` key; 05 changes one line of one golden) and `dissect/reader.go`
  (05 adds one call in `Read`; 06 adds one call in `readChunkedData`).
- Sections 02–07 never edit `dissect/timeline.go`, `dissect/round_output.go`, `dissect/wirepass.go` or
  `cmd/dissect-lab/main.go`: section 01 declares every output field and registry they need.
- When two sections changed the same golden, regenerate it on the merged tree and check the diff holds only
  the keys those sections own.

## Running it

- One PR per section into a track branch (`track/rec-port`), merge commits; the track branch goes to `main`
  in one PR at the end of each wave. Slot PRs use the local gates in the run log. GitHub CI runs on PRs into `main`.
- Each section works in its own worktree cut from the track branch.
- Acceptance on uncommitted rounds needs `R6_DISSECT_REPLAY_DIRS` pointing at the maintainer's match folders
  (42 rounds). Without it those tests skip and the PR must say so.

## Decisions open with the maintainer

1. **Evidence rule.** The source project says part of its knowledge comes from engine disassembly and game
   files. The plans take only structures our own tests prove on our replays, and no name table except the
   portrait table and channel names (spec section 3.1). Confirm, tighten or relax.
2. **Viewer check for section 04**: 20 placements on two named rounds (same rounds as r6-dissect #22).
3. **Plot check for section 07**: one round the maintainer knows.
4. **Vendor bump** before section 08 can be verified end to end.

## Not in the series

Running or importing r6-rec-reverse; its deduced columns; its weapon, gadget and map catalogs; its hash-name
table as shipped data. Found on the way and not part of the port: `buildTimeline` rejects builds below
9838928, a late Y11S2 build, so earlier Y11S2 builds get no sidecar.
