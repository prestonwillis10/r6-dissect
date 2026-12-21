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
| 2 | 02 (#96, #94) | Verified `origin/main` | #113 MERGE-WITH-NITS, merged as `8cc4604` | #114 merged as `5cce667`. CI tree matched. |
| 3 | rec-port 05 (#83), 04 (#85), 03 (#97), 05 (#98), 06 (#99), 07 (#100), 08 (#101), 11 (#104) | Foundation | #115 corrections underway. #116 and #117 have revised heads. #118–#121 independently verified and in review. 11 implementing. | Pending |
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

worktree: /home/prest/r6-dissect-worktrees/recx-06 branch=feat/rec-extract-06-effects for=06
worktree: /home/prest/r6-dissect-worktrees/recx-07 branch=feat/rec-extract-07-bomb-site for=07
worktree: /home/prest/r6-dissect-worktrees/recx-08 branch=feat/rec-extract-08-rooms for=08
worktree: /home/prest/r6-dissect-worktrees/recx-rev-115 branch=(detached ba2bf3d) for=rev-115
worktree: /home/prest/r6-dissect-worktrees/recx-rev-116 branch=(detached d767a7b) for=rev-116

worktree: /home/prest/r6-dissect-worktrees/recx-rev-117 branch=(detached 73728b9) for=rev-117

worktree: /home/prest/r6-dissect-worktrees/recx-11 branch=feat/rec-extract-11-pings-impacts for=11

worktree: /home/prest/r6-dissect-worktrees/recx-rev-118 branch=(detached 27a521d) for=rev-118
worktree: /home/prest/r6-dissect-worktrees/recx-rev-119 branch=(detached d4e1e9e) for=rev-119
worktree: /home/prest/r6-dissect-worktrees/recx-rev-120 branch=(detached 1bd4836) for=rev-120
worktree: /home/prest/r6-dissect-worktrees/recx-rev-121 branch=(detached ef648e5) for=rev-121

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

### Maintainer approval checkpoint

The minimal integration follow-up updates README.md and the run log. Wave 2 PR #114 at `ee06ebf16628049c075467cab75e7e91f1be9956` passed the complete local gate set and GitHub Actions run 50601788154. The Go 1.27 job confirmed checkout of `b774567a6cf3864f846d7c79ef6a3fb662a744c5`, merging the head into main `2025dac495a74cffa9148342e695a6beee7e3759` for CI. The closing references are #94 and #96. The maintainer approved this exact head. The canonical merge guard landed it as `5cce667202fc754abc80aaaeeb2d9d1e5b0220e4` and reported TREE MATCH at `f60a1f3852eaeb90f721a3686923939d85446c56`. GitHub confirmed #94 and #96 closed. The track fast-forwarded to the landed commit with the same tree.

Wave 3 PR #115 at `ba2bf3df5325db87820c4e7a632864c40d38ba9b` passed independent acceptance with 283 of 283 entries, 316 kills, 67 of 67 downs and 3 of 3 revives. Review is underway. PR #116 at `d767a7bbbf9f831b9aafe4dd6d3489eb1fed3322` passed independent acceptance with 42 of 42 rounds sampled, 99.852% of records in range and one of 80,664 sample pairs over 8 m/s. It leaves #85 open for the plot gate. Section 05 hit the existing no-frame-table comparison test. The orchestrator added an omission assertion on the watching branch and passed the full gates and local corpus tests at `73728b90190eb6d5e58577029a96875d2d73f654`. PR #117 is open against the track and passed preflight.

### Wave 3 status at the Wave 2 approval gate

Reviewer rev-115 returned MERGE-AFTER-MECHANICAL on #115. The parser needs to reject five-list raw kind 2 when actor differs from target. The attribution step needs panic isolation around its wire read. Add a same-team attribution test and correct the season range, evidence and unsupported tick claim. Mechanical fixes and a delta review are pending.

Reviewer rev-116 returned MERGE-WITH-NITS on #116. An irregular frame-time sampling test and plan clarifications are due. The plot check for #85 can use:

```bash
go run ./cmd/dissect-lab positions dissect/test/data/replays/valid/Y11S3/custom_lair_plant_stop.rec --csv
```

After Wave 2 landed, the orchestrator reran the locked 42-round acceptance on the exact heads of #118 through #121. All four tests passed and returned exit 0. Evidence citations and mutation output in the PRs were corrected before review. The Wave 3 fixes for #115 through #117 use their existing slot branches.

The #116 fix head `0b97996fddcb210321046f1787ce46b02277c491` adds the irregular-rate regression and README clarification. The orchestrator reran its locked position acceptance on the 42 rounds and confirmed exit 0. The #117 fix head `03d5d00e73fdc6a13ea137c96ce66ca23ceae400` applies the registry frame in the lab and clarifies omission conditions. Recheck its local acceptance and consolidate its new lab test into the section’s existing lab test file before merging. Refresh both PR records at their revised heads.

CHECKPOINT: NOT safe to /compact — slot 11 and the #115 fixes are running, #118–#121 in review, and #116–#117 need final preflight on their revised heads.

### Section 12 main sync

Main advanced to `dabb8f1b56c512862d5feeab61184b1a531a54aa` when PR #112 merged. The track fast-forwarded to that commit. `dissect/data/embed.go` and `TestDataProvenance` are now in the base for section 09. Both `Player.LoadoutNames` and the foundation’s unexported HUD field are present. The foundation declaration tests, HUD stats hook, data provenance, loadout names and item-name fixture tests passed with Go 1.27.5.

Isolated merge simulations against this main tip found a README conflict for the Timeline-events slot (#115). The other seven slot heads merge cleanly individually. Item names overlap the Y11 fixture goldens owned by HUD stats and Timeline events. Reconcile the README and regenerate the combined fixture goldens when composing Wave 3, then run the composed gates and CI on the current main.

## Candidates

None recorded.

worktree: /home/prest/r6-dissect-worktrees/recx-rev-122 branch=(detached b6856cc) for=rev-122

### Wave 3 slot integration

PR #115 MERGED 30cc0e7e71c05ad979f38f76dd471f6355998c72 TREE MATCH 398e5bf3771fb0e66cad5d9033cb392d3f007788
PR #116 MERGED 19866984362f4238bb9c6f9885b4bbc88ab269be TREE MATCH cc3e49905a0575b4e468811d29bb7773e7d6818d
PR #117 MERGED 41383a1bf79319b72f0cf89aec9601f86b313c64 TREE MATCH 4c954a45d193ca7220fa790f4e74cd01555498c9
PR #118 MERGED ade534bebd7227a977b0799103a732c79b87caf7 TREE MATCH 48d06109aba358412ecf3da5601a9b10d1cf0982
PR #121 MERGED 66822e5088fed03a089609f429b64b67a16d27de TREE MATCH 2d037663666ede55f55a4fad6ffa93bc3419000d
PR #120 MERGED 76064fda82aa76fdbf14ad09b41ddd83238cb485 TREE MATCH cb6622e600f8fda9eb92b9699241417d54995b71
PR #119 MERGED 64c03b9c9f2f7bb6c80046af78a5dda898ea0a32 TREE MATCH fee6774b947286d82d80dca544e2f6ceb2a8cc87

finding: PR=115 round=2 tier=MECHANICAL origin=IN-DIFF kind=other author-catchable=yes. Opus confirmed the raw kind guard, layout panic fallback, same-team attribution test and README scope at the published head.

finding: PR=118 round=2 tier=MECHANICAL origin=IN-DIFF kind=vacuous-test author-catchable=yes. Opus confirmed the team-state width census and no-bound-player scenario. The prior WIP commits remain in the slot history under the merge-commit policy.

finding: PR=122 round=1 tier=MECHANICAL origin=IN-DIFF kind=vacuous-test author-catchable=yes. The production overlay dropping Marker character links made four positive fixtures fail after adding exact spot checks. The restored fixture test passed. The final composition exposed a duplicate package helper, evidenced by `f32At redeclared in this block`. The byte-for-byte equivalent helper from the positions slot now serves the Marker and Decal reads.

### Verified Wave 3 composition

Independent review ran in separate Claude Code Opus sessions. The exact slot merge results are below. Each merge tree matched its verified slot head.

| Section | PR | Verdict | Verified head | Track merge |
|---|---|---|---|---|
| Timeline attribution | #115 | MERGE after delta | `398e5bf3771fb0e66cad5d9033cb392d3f007788` | `30cc0e7e71c05ad979f38f76dd471f6355998c72` |
| Positions | #116 | MERGE-WITH-NITS, applied | `cc3e49905a0575b4e468811d29bb7773e7d6818d` | `19866984362f4238bb9c6f9885b4bbc88ab269be` |
| Watching | #117 | MERGE-WITH-NITS, applied | `4c954a45d193ca7220fa790f4e74cd01555498c9` | `41383a1bf79319b72f0cf89aec9601f86b313c64` |
| HUD stats | #118 | MERGE-WITH-NITS after delta | `48d06109aba358412ecf3da5601a9b10d1cf0982` | `ade534bebd7227a977b0799103a732c79b87caf7` |
| Effects | #121 | MERGE-WITH-NITS, applied | `2d037663666ede55f55a4fad6ffa93bc3419000d` | `66822e5088fed03a089609f429b64b67a16d27de` |
| Bomb site | #120 | MERGE-WITH-NITS, applied | `cb6622e600f8fda9eb92b9699241417d54995b71` | `76064fda82aa76fdbf14ad09b41ddd83238cb485` |
| Rooms | #119 | MERGE-WITH-NITS, applied | `fee6774b947286d82d80dca544e2f6ceb2a8cc87` | `64c03b9c9f2f7bb6c80046af78a5dda898ea0a32` |
| Pings and impacts | #122 | MERGE after delta | `5e67c8f6805286b3cc25d70ceca8fdce8ae1f914` | `7c66eb0e1ef8c9cde2d73586c766ebea51f9e05d` |

The following tests ran on the composed code head `5e67c8f6805286b3cc25d70ceca8fdce8ae1f914` before the evidence and plan commit.

```text
$ /tmp/recx/go-test --with-corpus -p 1 ./dissect/test -run '^(TestChanEvents_Local|TestPositions_Local|TestWatching_Local|TestHUDStats_Local|TestEffects_Local|TestBombSite_Local|TestRooms_Local|TestPingsImpacts_Local|TestItemNames_Local)$' -count=1 -v
    bombsite_test.go:434: 42 rounds, 42 Bomb rounds from Y11S2; 42 with 8 bomb records on 8 entities; 42 with bombSite
    bombsite_test.go:435: 12 site strings, 12 active pairs, 12 matched one to one
    bombsite_test.go:436: 32 bomb entities, 32 with one slot and position; 4 maps, 4 with 4 bombs of each slot
    bombsite_test.go:437: planted in 7 rounds; DefuserPlantComplete without planted in 1
    bombsite_test.go:438: records on bomb entities: 80 08: 8 in 2 rounds; long: 336 in 42 rounds; update mask 02: 72 in 36 rounds; update mask 08: 1164 in 42 rounds; update mask 0a: 12 in 6 rounds; global values [0 1 3 7 8 9]
--- PASS: TestBombSite_Local (9.28s)
    chanevents_local_test.go:244: rounds 42 (42 of build Y11S2 or later); entries 283, parsed 283
    chanevents_local_test.go:245: kill and team-kill records 316 (actor equal to target 2), kind-3 suicides 0; others paired with our Kill 314, same killer 308; self-kills and suicides paired with our Death 2
    chanevents_local_test.go:247: downs 67, paired 67, agree after the step 67, changed by the step 6
    chanevents_local_test.go:248: revives 3 (self 1), paired 3, agree after the step 3
    chanevents_local_test.go:249: changes (round, tick, target, old attacker, new attacker):
--- PASS: TestChanEvents_Local (4.61s)
    effects_test.go:358: rounds 42 (Y11S2 19, Y11S3 23)
    effects_test.go:359: FX entries 111690, parsed 111690, 40298582 bytes; control: 0 of 98611 shuffled entries over 16 B parse
    effects_test.go:361: stream starts 107094, stream ends 105680 (prelude block ends 202); stream alone: 105001 close a live instance, 679 an unknown one; unknown ends after the prelude 0
    effects_test.go:376: hits 702 (on Y11S2 0, without a victim 0); blood starts on Y11S3 702
    effects_test.go:377: reinforcement starts with an object 339 of 345
--- PASS: TestEffects_Local (5.44s)
    hudstats_test.go:643: 42 rounds at Y11S2 or later: deaths 316 of 316 within 0.5 s (rotated 4); downs 73 of 73 (rotated 1); killer fired within 3 s before 266 of 314 kills (rotated 56); hits 1028, gadgets 267, abilities 468, reloads 2193, shots 20508; shot events 17194 of 17194 falls of 1-5 (0 resets, 978 larger falls); 35763 values read, 0 of another width; 6 objects two slots reach; codes {lost 2: 42, won 3: 34, won 4: 7, won 5: 1}
--- PASS: TestHUDStats_Local (5.85s)
    items_test.go:245: 42 rounds, 420 loadouts, 157/159 loadout ids named, 60/62 operator abilities named, 308/314 kill ids matched a slot
    items_test.go:245: distinct ids by slot: primary=55 secondary=31 gadget=14 ability=65
    items_test.go:245: unnamed id 386098331518 (ability, Skopos)
    items_test.go:245: unnamed id 420075303436 (ability, Rauora)
--- PASS: TestItemNames_Local (4.48s)
    pings_impacts_local_test.go:181: files 47; keys: pings 47, impacts 47; baselines parsed: Marker 47, Decal 47
    pings_impacts_local_test.go:182: Marker: 1432 of 1432 entries parse, 1417 records, 1342 unique; flag 0: 667 records, 667 with a header account; flag != 0: 750 records, 750 on a character
    pings_impacts_local_test.go:184: Decal: 18236 of 18236 entries parse, 32840 decals, 1137 on a character, 0 blood decals on a character
--- PASS: TestPingsImpacts_Local (6.52s)
    positions_test.go:366: rounds 42; update records 6520055; with M&0x80 1532706; with S&1 1348715; zero word 1348715 (100.000%); in range 1346720 (99.852%); out of range 1995, of which (0, 0, 0) 1984
    positions_test.go:369: lowest in-range share of a round 99.711%
    positions_test.go:370: quaternions 855247, unit length 855247
    positions_test.go:382: rounds by character handles map[10:37 11:5]; characters 425, sampled 425; every header player sampled in 42; attackers outside in 42
    positions_test.go:384: samples 81089; pairs 80664, over 8 m/s 1 (0.001%)
--- PASS: TestPositions_Local (8.17s)
    rooms_test.go:292: 19 Y11S2 rounds: 3379 body and 2179 device non-empty changes; first body = startingRoom 95 of 95; attacker first body EXT 95 of 95
    rooms_test.go:294: 23 later rounds, 0 with a rooms key; 42 of 42 rounds with one body and one device location per player
--- PASS: TestRooms_Local (6.27s)
    watching_test.go:373: rounds 42, watching 42; Controller entries 35142 of 35142 parse, 328971 elements
    watching_test.go:374: angles 23504 (0 outside ±π); observed 5090 non-null, 1488 null, 0 without an Entity record; spectated 312, 285 a header account
    watching_test.go:376: observed characters: 15 the player's own, 10 another player's; sessions on the own character 0
    watching_test.go:377: sessions: attackers 3245 (1611 after death), defenders 1705 (1277 after death)
    watching_test.go:378: prep, alive attackers: 210 of 210 above 0.5, median 44.977 s (44.037–45.144)
    watching_test.go:380: prep, alive defenders: 0 of 210 above 0.5, 204 exactly 0
    watching_test.go:381: action, alive, device time: attackers 210 (median 11.1 s, max 62.5), defenders 44 (median 7.2 s, max 107.0)
--- PASS: TestWatching_Local (5.88s)
ok  	github.com/redraskal/r6-dissect/dissect/test	56.497s
```

Watching also ran against the original 47-file measurement input, including the five fixture copies.

```text
$ R6_DISSECT_REPLAY_DIRS=<42 local rounds plus the Y11 fixture folders> /tmp/recx/go-test -p 1 ./dissect/test -run '^TestWatching_Local$' -count=1 -v
    watching_test.go:373: rounds 47, watching 47; Controller entries 38899 of 38899 parse, 364147 elements
    watching_test.go:374: angles 25964 (0 outside ±π); observed 5572 non-null, 1637 null, 0 without an Entity record; spectated 443, 408 a header account
    watching_test.go:376: observed characters: 15 the player's own, 10 another player's; sessions on the own character 0
    watching_test.go:377: sessions: attackers 3488 (1739 after death), defenders 1924 (1420 after death)
    watching_test.go:378: prep, alive attackers: 235 of 235 above 0.5, median 44.982 s (44.037–45.144)
    watching_test.go:380: prep, alive defenders: 0 of 235 above 0.5, 228 exactly 0
    watching_test.go:381: action, alive, device time: attackers 235 (median 9.3 s, max 62.5), defenders 52 (median 7.2 s, max 107.0)
--- PASS: TestWatching_Local (5.17s)
```

The fixture comparison against the main base enumerated the changed JSON keys after regeneration.

```text
$ /tmp/recx/go-test -p 1 ./dissect/test -run '^TestReader_Read$' -update
$ python3 verify-w3-goldens.py dabb8f1b56c512862d5feeab61184b1a531a54aa combined
custom_early_plant.rec.json header.teams[].resultCode: 2
custom_solid_snake.rec.json header.teams[].resultCode: 2
custom_clubhouse_short.rec.json header.teams[].resultCode: 2, matchFeedback[].username for DBNO: 1
custom_fortress_plant.rec.json header.teams[].resultCode: 2
custom_lair_plant_stop.rec.json header.teams[].resultCode: 2
Changed JSON keys: {'header.teams[].resultCode': 10, 'matchFeedback[].username for DBNO': 1}
```

The reduced character-link mutation in PR #122 failed the production replay test. The restored code passed the Marker and Decal fixture tests.

```text
$ /tmp/recx/go-test -overlay=<pass nil character links to pingsFrom> -p 1 ./dissect/test -run '^TestTimeline_Pings$' -count=1
    pings_test.go:86: custom_early_plant.rec: got 0 emitted spots, want 2
    pings_test.go:86: custom_solid_snake.rec: got 0 emitted spots, want 6
    pings_test.go:86: custom_fortress_plant.rec: got 0 emitted spots, want 26
    pings_test.go:86: custom_lair_plant_stop.rec: got 0 emitted spots, want 9
FAIL	github.com/redraskal/r6-dissect/dissect/test	0.325s
$ /tmp/recx/go-test -p 1 ./dissect/test -run '^TestTimeline_(Pings|Impacts)$' -count=1
ok  	github.com/redraskal/r6-dissect/dissect/test	0.851s
```

Go 1.27.5 gated the composed code tree. The formatting check ran the selected toolchain's gofmt.

```text
$ go build ./...
build: exit 0
$ go vet ./...
vet: exit 0
$ format_check
gofmt: exit 0
$ go mod tidy -diff
tidy: exit 0
$ go run honnef.co/go/tools/cmd/staticcheck@v0.8.2 ./...
staticcheck: exit 0
$ go run golang.org/x/vuln/cmd/govulncheck@v1.9.0 ./...
No vulnerabilities found.
Your code is affected by 0 vulnerabilities.
govulncheck: exit 0
$ /tmp/recx/02/go-test -p 1 -count=1 ./...
ok  	github.com/redraskal/r6-dissect	3.098s
ok  	github.com/redraskal/r6-dissect/cmd/dissect-lab	4.620s
ok  	github.com/redraskal/r6-dissect/dissect	16.122s
?   	github.com/redraskal/r6-dissect/dissect/data	[no test files]
ok  	github.com/redraskal/r6-dissect/dissect/test	18.550s
?   	github.com/redraskal/r6-dissect/dissect/ubi	[no test files]
ok  	github.com/redraskal/r6-dissect/dissect/wire	7.456s
ok  	github.com/redraskal/r6-dissect/exports	0.443s
test: exit 0
```

Plan corrections: five-list raw kind 2 requires equal accounts and the measured Timeline corpus is distinct rounds. HUD round goldens carry result codes and the HUD API exposes player stats. The slot-selected ammo count differs from the all-object census while exceeding the original floor. Positions retain the aggregate and fixture-level thresholds and record the observed mask count. Watching distinguishes probe sessions from round-bounded sessions. Effects apply the prelude before pairing, which closes the stream-only unmatched ends. The bomb-site test checks the final round update ordering. Rooms resolve the initial graph at prelude completion. Decal output preserves repeated records. Tracker order 50 is reserved.

The plot check on #85 and the scripted stance gate on #103 remain open. The slot merge history retains the HUD implementation's original WIP-labelled commits under the handoff's merge-commit rule.

CHECKPOINT: safe to /compact — log docs/runs/2026-12-20-rec-extract.md; track track/rec-extract; open PRs none; reviewers owed none.

worktree: /home/prest/r6-dissect-worktrees/recx-09 branch=feat/rec-extract-09-lookup-tables for=09
worktree: /home/prest/r6-dissect-worktrees/recx-10 branch=feat/rec-extract-10-pawn-state for=10
worktree: /home/prest/r6-dissect-worktrees/recx-rev-123 branch=(detached a524283) for=rev-123

PR #123 targets main at dabb8f1b56c512862d5feeab61184b1a531a54aa; landing head a5242837a318cbea3833f71a698143b8cb825736. Verified closing references #83, #97, #98, #99, #100, #101 and #104. GitHub CI settle armed. Wave 4 uses independent branches while the landing waits.

### Wave 3 landing CI

GitHub CI verified the tested main and landing head in both race-test jobs.

```text
CI job 156442832859 tested synthetic merge 38614aa0a0c72695e2cd25c0850d1f5c5c159629
CI job 156442832866 tested synthetic merge 38614aa0a0c72695e2cd25c0850d1f5c5c159629
CI run 50698856062 HEAD a5242837a318cbea3833f71a698143b8cb825736 MAIN dabb8f1b56c512862d5feeab61184b1a531a54aa TREE MATCH
  build-test:pull_request@track/rec-extract/lint	completed	success	2026-12-21T00:09:31Z
  build-test:pull_request@track/rec-extract/test (1.26)	completed	success	2026-12-21T00:16:15Z
  build-test:pull_request@track/rec-extract/test (1.27)	completed	success	2026-12-21T00:17:12Z
  build-test:pull_request@track/rec-extract/vulncheck	completed	success	2026-12-21T00:09:20Z
SETTLED PASS a5242837a318cbea3833f71a698143b8cb825736 (555s)
```

Independent integration review rev-123 is underway at the published head. Opus implementers recx-09 and recx-10 are active on their separate branches. The initial room-cell corpus run measured 97.71% against the 90% gate.

### Wave 3 landed

The maintainer approved PR #123 at a5242837a318cbea3833f71a698143b8cb825736 with tested main dabb8f1b56c512862d5feeab61184b1a531a54aa. Opus rev-123 returned MERGE-WITH-NITS. Follow-up findings are recorded in the PR. The guard matched the tested tree after merging.

```text
RECORD OK home=body
GUARD PASS pr=123 head=a5242837a318cbea3833f71a698143b8cb825736 main=dabb8f1b56c512862d5feeab61184b1a531a54aa review-record=body
MERGED pr=123 merge-commit=a20491852056ba7ec10f78ccc1841a716f41ae2d tree=a6e13c819fee31d94aa4f03803916db5fad263a3 composed-tree=a6e13c819fee31d94aa4f03803916db5fad263a3
TREE MATCH: merged tree equals the tested composed tree
{"head":"a5242837a318cbea3833f71a698143b8cb825736","merge":"a20491852056ba7ec10f78ccc1841a716f41ae2d","state":"MERGED"}
```

Issues #83, #97, #98, #99, #100, #101 and #104 closed. Issue #85 remains open for the plot check. Issue #103 remains open for scripted stance. Track fast-forwarded to a20491852056ba7ec10f78ccc1841a716f41ae2d with the same tree as the tested landing head.

CHECKPOINT: NOT safe to /compact — slots 09 and 10 are implementing Wave 4.

worktree: /home/prest/r6-dissect-worktrees/recx-rev-124 branch=(detached 72f31c2) for=rev-124

Wave 4 pawn state part A passed exact corpus and full gates after the orchestrator resolved shared test expectations. PR #124 targets the track at the Wave 3 merge.

worktree: /home/prest/r6-dissect-worktrees/recx-verify-09 branch=(detached 0e80ff2) for=verify

worktree: /home/prest/r6-dissect-worktrees/recx-rev-125 branch=(detached 9dffdf65183b9fab281db211d134df4a94aa7a85) for=rev-125

### Verified Wave 4 composition

| Section | PR | Verdict | Verified head | Track merge |
|---|---|---|---|---|
| Pawn-state hit attribution | #124 | MERGE-WITH-NITS, applied | `106f82cb44ab7f6a4eb304c03babef0542b7714e` | `ce4f8468b740ed4d364ad0dae19ba2fa86ffc97a` |
| Room, floor and site lookups | #125 | MERGE-WITH-NITS, applied | `f0b2e26b0d93d7c7f3552d9eecfe828123601243` | `24522a9a3a91932c3edde3847c6b6d087daeb169` |

The composed corpus and full Go gates ran on `f0b2e26b0d93d7c7f3552d9eecfe828123601243`. The verified slot head and the last track merge had the same tree.

```text
$ /tmp/recx/go-test --with-corpus -p 1 ./dissect/test -run '^(TestRoomCells_Local|TestFloors_Local|TestSites_Local|TestPawnState_Local|TestPositions_Local|TestBombSite_Local|TestRooms_Local|TestChanEvents_Local|TestItemNames_Local)$' -count=1 -v
--- PASS: TestBombSite_Local (18.17s)
--- PASS: TestChanEvents_Local (11.21s)
--- PASS: TestItemNames_Local (3.74s)
    lookups_local_test.go:229: LairY10: 22190 samples; agreed 98.33%, unresolved 0.05%, wrong room on the same floor 1.32%, other 0.31%; flips 0.97 per minute; controls: 8 m off 8.56%, next player 6.94%
    lookups_local_test.go:229: NighthavenLabsY10: 11484 samples; agreed 96.51%, unresolved 1.73%, wrong room on the same floor 1.36%, other 0.40%; flips 0.99 per minute; controls: 8 m off 13.71%, next player 7.47%
    lookups_local_test.go:229: all 19 Y11S2 rounds: 33674 samples; agreed 97.71%, unresolved 0.62%, wrong room on the same floor 1.33%, other 0.34%; flips 0.98 per minute; controls: 8 m off 10.32%, next player 7.12%
--- PASS: TestRoomCells_Local (5.55s)
    lookups_local_test.go:326: 42 rounds, 66020 alive action-phase samples; within 0.3 m of the walk height 81.21%; lowest round 11 at 63.56%; control (2 m up) 0.85%
    lookups_local_test.go:328: Y11S2: label = HUD body room prefix at 72.03% of 26907 samples; 99.18% of the 19542 inside rooms (not EXT)
--- PASS: TestFloors_Local (5.41s)
    lookups_local_test.go:379: 42 rounds, 42 with the header's site; 24 distinct active bombs, 23 in a room of their site; unlifted comparison 24; shifted control (8 m off) 4
--- PASS: TestSites_Local (5.12s)
    pawnstate_test.go:277: rounds 42; character handles 425; character updates 1648055, blocks 1647598 (99.972%), unknown schema 0; non-character updates 4872000, blocks 24
    pawnstate_test.go:279: Kill events 314, keyed 314, head zone agrees with headshot 311; channel deaths 316, dead onset within 2 s 316; channel downs 67, downed onset within 2 s 66
--- PASS: TestPawnState_Local (6.81s)
--- PASS: TestPositions_Local (7.17s)
--- PASS: TestRooms_Local (6.22s)
ok  	github.com/redraskal/r6-dissect/dissect/test	69.405s
```

Room-cell agreement exceeded the 90% gate and reached the recorded 97% floor. The 63% floor for the generated level table comes from its lowest observed round. The earlier 66.7% number measured proximity to the five largest modes of each round. The site keys reproduced the measured 42-round match and 23 of 24 bomb-room check. The unlifted comparison resolved 24 and remains a follow-up. The room-cell table body independently matched the public Git blob d814a1362cf5ec2125c34374c82b42f1ca7c8fe6.

Shared tests assert the lookup provenance and retain the original checks on observed room text, bomb positions, attribution, and the remaining sidecar. The pawn-state boundary cases rejected overlays that changed the initial scan offset, minimum accepted length, exact-end comparison, or maximum schema variable count.

```text
$ go build ./...
build: exit 0
$ go vet ./...
vet: exit 0
$ format_check
gofmt: exit 0
$ go mod tidy -diff
tidy: exit 0
$ go run honnef.co/go/tools/cmd/staticcheck@v0.8.2 ./...
staticcheck: exit 0
$ go run golang.org/x/vuln/cmd/govulncheck@v1.9.0 ./...
No vulnerabilities found.
Your code is affected by 0 vulnerabilities.
govulncheck: exit 0
$ /tmp/recx/02/go-test -p 1 -count=1 ./...
ok  	github.com/redraskal/r6-dissect	3.677s
ok  	github.com/redraskal/r6-dissect/cmd/dissect-lab	12.206s
ok  	github.com/redraskal/r6-dissect/dissect	21.745s
?   	github.com/redraskal/r6-dissect/dissect/data	[no test files]
ok  	github.com/redraskal/r6-dissect/dissect/test	28.390s
?   	github.com/redraskal/r6-dissect/dissect/ubi	[no test files]
ok  	github.com/redraskal/r6-dissect/dissect/wire	20.719s
ok  	github.com/redraskal/r6-dissect/exports	0.480s
test: exit 0
```

The fixture goldens matched byte for byte. Issue #102 is the Wave 4 closing issue. Issue #103 remains open for the scripted stance round. Issue #85 remains open for the position plot.

CHECKPOINT: safe to /compact — log docs/runs/2026-12-20-rec-extract.md; track track/rec-extract; open PRs none; reviewers owed none.

worktree: /home/prest/r6-dissect-worktrees/recx-rev-126 branch=(detached 7159d68) for=rev-126

PR #126 targets main at a20491852056ba7ec10f78ccc1841a716f41ae2d; landing head 7159d68d3dea8ae58b4772921b55e700f1d9fd46. Verified closing issue #102. GitHub CI settle armed.

The completed Wave 2 and Wave 3 worktrees were clean and were removed after confirming their PRs had merged.

### Wave 4 landing CI

Both GitHub race jobs verified the exact composed tree. Opus integration review rev-126 started after preflight passed.

```text
CI job 156460829496 tested synthetic merge de7280fce197be054cccdd991f353cbb2ac36966
CI job 156460829597 tested synthetic merge de7280fce197be054cccdd991f353cbb2ac36966
CI run 50704505470 HEAD 7159d68d3dea8ae58b4772921b55e700f1d9fd46 MAIN a20491852056ba7ec10f78ccc1841a716f41ae2d TREE MATCH
  build-test:pull_request@track/rec-extract/lint	completed	success	2026-12-21T01:01:01Z
  build-test:pull_request@track/rec-extract/test (1.26)	completed	success	2026-12-21T01:07:10Z
  build-test:pull_request@track/rec-extract/test (1.27)	completed	success	2026-12-21T01:11:09Z
  build-test:pull_request@track/rec-extract/vulncheck	completed	success	2026-12-21T01:00:53Z
SETTLED PASS 7159d68d3dea8ae58b4772921b55e700f1d9fd46 (681s)
```

Opus rev-126 returned MERGE-WITH-NITS at 7159d68d3dea8ae58b4772921b55e700f1d9fd46. The follow-up documents the shipped floor labels and makes the no-table test remove only lookup-derived rooms and floors.

### Wave 4 final review

Opus rev-126 returned MERGE at the revised head after confirming both fixes. Final preflight passed and the closing reference remains #102. The maintainer’s approval is requested for the exact pins.

```text
CI job 156467534324 tested synthetic merge 2c072e6a52cda7388ffb550ffedd0b4b9d3e9621
CI job 156467534490 tested synthetic merge 2c072e6a52cda7388ffb550ffedd0b4b9d3e9621
CI run 50706637136 HEAD e9c587234ce27b1e4ee91b6a5f5a09ba5ebc8269 MAIN a20491852056ba7ec10f78ccc1841a716f41ae2d TREE MATCH
  build-test:pull_request@track/rec-extract/lint	completed	success	2026-12-21T01:19:43Z
  build-test:pull_request@track/rec-extract/test (1.26)	completed	success	2026-12-21T01:26:31Z
  build-test:pull_request@track/rec-extract/test (1.27)	completed	success	2026-12-21T01:26:26Z
  build-test:pull_request@track/rec-extract/vulncheck	completed	success	2026-12-21T01:19:23Z
SETTLED PASS e9c587234ce27b1e4ee91b6a5f5a09ba5ebc8269 (466s)
```

### Wave 4 landed

The maintainer approved PR #126 at e9c587234ce27b1e4ee91b6a5f5a09ba5ebc8269 with tested main a20491852056ba7ec10f78ccc1841a716f41ae2d. The guard verified the reviewed head and CI and matched the tested tree after merging.

```text
RECORD OK home=body
GUARD PASS pr=126 head=e9c587234ce27b1e4ee91b6a5f5a09ba5ebc8269 main=a20491852056ba7ec10f78ccc1841a716f41ae2d review-record=body
MERGED pr=126 merge-commit=f290c53bf292591ff09c57d15f82c1cc655651eb tree=6aca2ab114ada00c5b4e44e3424fe922738dc25e composed-tree=6aca2ab114ada00c5b4e44e3424fe922738dc25e
TREE MATCH: merged tree equals the tested composed tree
{"head":"e9c587234ce27b1e4ee91b6a5f5a09ba5ebc8269","merge":"f290c53bf292591ff09c57d15f82c1cc655651eb","state":"MERGED"}
```

Issue #102 closed. Issue #85 remains open for the position plot, and issue #103 remains open for scripted stance. All three landing PRs are merged. The intended Wave 4 fixture goldens matched Wave 3 main byte for byte. The completed slot and review worktrees were removed after their PRs merged. The verification patch was archived before its clean worktree was removed.

CHECKPOINT: safe to /compact — log docs/runs/2026-12-20-rec-extract.md; track track/rec-extract; open PRs none; reviewers owed none.
