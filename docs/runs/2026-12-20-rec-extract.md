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
| 2 | 02 (#96, #94) | Verified `origin/main` | #113 MERGE-WITH-NITS, merged as `8cc4604` | #114, integration review with nits applied, revised CI pending |
| 3 | rec-port 05 (#83), 04 (#85), 03 (#97), 05 (#98), 06 (#99), 07 (#100), 08 (#101), 11 (#104) | Foundation | 83, 04, 03, 05 dispatched | Pending |
| 4 | 09 (#102), 10A (#103) | Positions, bomb site, rooms and 12 for 09. rec-port 05 for 10A. | Pending | Pending |

Wave 3 dispatch order follows the table with at most four implementers. Section 04 leaves #85 open for the plot check. Section 09 stops if room-cell agreement falls below 90%. Section 10 leaves #103 open for scripted stance validation.

## Worktree ledger

worktree: /home/prest/r6-dissect-worktrees/recx-orch branch=track/rec-extract for=orchestrator
worktree: /home/prest/r6-dissect-worktrees/recx-02 branch=feat/rec-extract-02-foundation for=02
worktree: /home/prest/r6-dissect-worktrees/recx-rev-113 branch=(detached 01e3c48) for=rev-113

worktree: /home/prest/r6-dissect-worktrees/recx-83 branch=feat/rec-port-05-timeline-channel-events for=rec-port-05
worktree: /home/prest/r6-dissect-worktrees/recx-04 branch=feat/rec-extract-04-positions for=04
worktree: /home/prest/r6-dissect-worktrees/recx-03 branch=feat/rec-extract-03-hud-stats for=03
worktree: /home/prest/r6-dissect-worktrees/recx-05 branch=feat/rec-extract-05-watching for=05
worktree: /home/prest/r6-dissect-worktrees/recx-rev-114 branch=(detached 8e08839) for=rev-114
worktree: /home/prest/r6-dissect-worktrees/recx-verify-base branch=(detached 2025dac) for=verify

## Event log

- Gate zero passed. Created the track worktree at the verified main commit.
- The rec-port 05 plan and its evidence rows use the 42 distinct rounds. The changes follow the amendments on #83.

- Published the scanned setup at `82e6c23` and started the section 02 implementer in its own worktree using Opus.
- Compared each committed Y11 replay byte-for-byte with corpus candidates of the same size and found one duplicate per fixture.
- Section 03 goldens can overlap rec-port 05 at `custom_clubhouse_short.rec.json`. Regenerate that golden on the composed tree and check the changed paths against the plans.

## Wave 2 slot evidence

PR #113 targeted `track/rec-extract`. Opus review at `01e3c485e328a18e2b69436653d5c9d0ab0ba480` returned MERGE-WITH-NITS. The post-review head was `101f60cd04beaaa2c8819e7ff8a53720e21a5c81`. Preflight found no failures. The canonical fork confirmed the author and merged the slot as `8cc4604b17ca90b27d158534a009bb8431b34c9f`.

- The reviewer identified the contradictory history-row requirement and golden-file count in the plan. The amended plan uses Task 3’s bounded history backing and records the expected golden diff.
- The reviewer identified a missing panic-discard assertion. The new test failed with only the discard guard removed and passed when the guard was restored.
- The unmodified base and the slot head returned the same standard-library scan findings with the local default Go 1.27.2. The full rerun and corpus acceptance used the cached Go 1.27.5 toolchain.
- An intermediate implementer package run missed the shared lock. The implementer was paused and resumed with the lock enforced. Its corrected registration test clones the tracker slice before registering a new order, and the locked suite passed.
- Tasks 1 and 2 recorded test-first red runs. Tasks 3–6 added their tests alongside the implementation. The subsequent mutation runs verified their failure controls.

```text
$ GOTOOLCHAIN=go1.27.5 go build ./...
exit 0
$ GOTOOLCHAIN=go1.27.5 go vet ./...
exit 0
$ ! gofmt -l . | grep .
exit 0
$ GOTOOLCHAIN=go1.27.5 go mod tidy -diff
exit 0
$ GOTOOLCHAIN=go1.27.5 go run honnef.co/go/tools/cmd/staticcheck@v0.8.2 ./...
exit 0
$ GOTOOLCHAIN=go1.27.5 go run golang.org/x/vuln/cmd/govulncheck@v1.9.0 ./...
Your code is affected by 0 vulnerabilities.
exit 0
$ GOMEMLIMIT=3GiB flock /home/prest/r6-dissect-worktrees/.rec-extract-test.lock go test -p 1 -count=1 ./...
ok  	github.com/redraskal/r6-dissect	2.183s
ok  	github.com/redraskal/r6-dissect/cmd/dissect-lab	1.837s
ok  	github.com/redraskal/r6-dissect/dissect	13.088s
ok  	github.com/redraskal/r6-dissect/dissect/test	8.722s
?   	github.com/redraskal/r6-dissect/dissect/ubi	[no test files]
ok  	github.com/redraskal/r6-dissect/dissect/wire	5.377s
ok  	github.com/redraskal/r6-dissect/exports	0.410s
exit 0
```

Locked replay acceptance with R6_DISSECT_REPLAY_DIRS set and Go 1.27.5

```text
$ GOMEMLIMIT=3GiB flock /home/prest/r6-dissect-worktrees/.rec-extract-test.lock go test -p 1 ./dissect -run '^(TestHUDPlayers_Local|TestSpawn_Local)$' -count=1 -v
    hudplayers_test.go:349: 42 rounds at Y11S2 or later; 42 bind 10 players from the prelude; 420 of 420 player objects carry a header id
--- PASS: TestHUDPlayers_Local (4.02s)
    spawn_test.go:265: 42 rounds; 210 of 210 attackers resolved; 61 changed (36 at Y11S2 build 9838928, 25 later), 11 of them from RANDOM; 0 rounds with a defender changed
--- PASS: TestSpawn_Local (6.53s)
ok  	github.com/redraskal/r6-dissect/dissect	10.570s
```

The corpus counts equal the plan’s 42 rounds, 420 matching bindings, 210 resolved attackers and 61 corrected attacker spawns. The JSON comparison found the eight expected changes to `header.players[].spawn` across four of the five fixtures.

The plan records the stream-only spawn clock, the legacy retag test isolation, the ammo parent edge used for reload checks, the per-round health and gadget checks, and the README Player fields row. The registry’s first frame is compared to the opening envelope with an inclusive bound. The lab summary displayed `{"players":10,"bound":10,"boundFromPrelude":10,"writes":28564}`.

## Wave 2 landing

PR #114 targets main with head `8e08839684def7cc178010297b82e3d5ae4f8116`. Closing references are #94 and #96. GitHub Actions run 50600485718 checked out the synthetic merge commit `2c16be5679660bd18217e99cf87890f140d1c3a9`, whose main parent is `2025dac495a74cffa9148342e695a6beee7e3759`.

```text
build-test:pull_request@track/rec-extract/lint          completed success
build-test:pull_request@track/rec-extract/test (1.26)   completed success
build-test:pull_request@track/rec-extract/test (1.27)   completed success
build-test:pull_request@track/rec-extract/vulncheck     completed success
SETTLED PASS 8e08839684def7cc178010297b82e3d5ae4f8116
```

The composed local build, vet, formatting, module tidy, staticcheck, govulncheck and locked suite also passed at this head. The independent Opus integration review at this head returned MERGE-WITH-NITS. The orchestrator confirmed the PR metadata and CI checkout directly. The README now describes first-vote behavior on partial reads. The revised head needs its own CI check. Worktrees 83, 04, 03 and 05 were dispatched in order for Wave 3 using the pinned integration base.

### Default-read cost check

Built the main base and reviewed head with Go 1.27.5. Ran their command-line binaries on the same committed `custom_lair_plant_stop.rec` with default options and discarded the output. After a warmup, interleaved runs measured with `/usr/bin/time -f "%e %M"` gave medians of base 0.07 s and 101,220 KiB; head 0.08 s and 102,376 KiB. RSS is in KiB.

```text
base 0.07 100804
head 0.08 102532
base 0.08 101220
head 0.08 102088
base 0.07 101220
head 0.07 101480
base 0.06 101420
head 0.08 102376
base 0.07 102788
head 0.08 103720
```

## Candidates

None recorded.
