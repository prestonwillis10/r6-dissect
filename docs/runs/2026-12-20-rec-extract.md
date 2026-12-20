# rec-extract run log, 2026-12-20

Track `track/rec-extract` starts from `origin/main` at `2025dac495a74cffa9148342e695a6beee7e3759`. Tracking issue #95. Slot PRs target the track. Each wave lands through its own integration review, main CI and maintainer approval.

## Gate zero

`git fetch -q origin` completed. `git log -1 --format='%H %s' origin/main` returned:

```text
2025dac495a74cffa9148342e695a6beee7e3759 Merge pull request #108 from prestonwillis10/track/rec-port
```

`git grep -n -E 'func registerWireTracker\(|func LinkControllers\(|func \(r \*Reader\) frameSecondsAt\(|func ParsePrelude\(|func TestDecodeBlock_UnnamedAfterRefKeepsOwner\(' origin/main -- dissect` confirmed the code prerequisites:

```text
dissect/frametable.go:6:frameSecondsAt
dissect/wire/controller_link.go:40:LinkControllers
dissect/wire/prelude.go:32:ParsePrelude
dissect/wire/tlv_test.go:106:TestDecodeBlock_UnnamedAfterRefKeepsOwner
dissect/wirepass.go:57:registerWireTracker
```

`gh issue list -R prestonwillis10/r6-dissect --state all --limit 100 --json number,state` confirmed #79–#81, #84 and #90–#93 closed and the lane issues open. Every index row has an issue number. `gh pr list -R prestonwillis10/r6-dissect --state open` returned no PRs. The local branch listing had no track match and `git ls-remote --exit-code --heads origin refs/heads/track/rec-extract` returned exit 2 with no output. Both replay roots are available. Their five match folders hold 7, 12, 4, 10 and 9 rounds. Corpus acceptance is pending.

private-name scan: 0 hits

## Waves

| Wave | Sections | Dependency | Slot PRs | Landing PR |
|---|---|---|---|---|
| 2 | 02 (#96, #94) | Verified `origin/main` | Pending | Pending |
| 3 | rec-port 05 (#83), 04 (#85), 03 (#97), 05 (#98), 06 (#99), 07 (#100), 08 (#101), 11 (#104) | Foundation | Pending | Pending |
| 4 | 09 (#102), 10A (#103) | Positions, bomb site, rooms and 12 for 09. rec-port 05 for 10A. | Pending | Pending |

Wave 3 dispatch order follows the table with at most four implementers. Section 04 leaves #85 open for the plot check. Section 09 stops if room-cell agreement falls below 90%. Section 10 leaves #103 open for scripted stance validation.

## Worktree ledger

worktree: /home/prest/r6-dissect-worktrees/recx-orch branch=track/rec-extract for=orchestrator

## Event log

- Gate zero passed. Created the track worktree at the verified main commit.
- The rec-port 05 plan and its evidence rows use the 42 distinct rounds. The changes follow the amendments on #83.

## Candidates

None recorded.
