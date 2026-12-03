# Run log: discoverability lane (2026-12-03)

Track `track/discoverability`, cut from `origin/main` `6d126a6`.
Spec: `docs/superpowers/specs/2026-12-02-r6-dissect-discoverability-design.md`.
Plans: `docs/superpowers/plans/2026-12-02-discoverability-0{0,1,2,3,4}-*.md`.
Mode: autonomous for slot PRs into the track (own PRs, `--merge`). Gated, operator's go:
the track→main landing, and publishing release `v0.25.0`.

Deviation from the plans' wording: each plan says "one PR into `main`". In this lane each
plan is a slot PR into the track, and the track lands on `main` once. GitHub CI runs only
on the landing PR; slot PRs are gated by local runs of the same commands.

## Waves

| Wave | Plan | Branch | PR | Verdict | Merged |
|---|---|---|---|---|---|
| W0 | 00 Task 1 (repo settings) | n/a | n/a | n/a | done 2026-12-03 |
| W1 | 01 contract | | | | |
| W2 | 02 README and moved docs | | | | |
| W3 | 03 new docs pages | | | | |
| W4 | 04 Tasks 1–2 (release workflow, Docker) | | | | |
| Land | track → main | | | | |
| Rel | 04 Task 3 (publish `v0.25.0`) | n/a | n/a | gated | |
| W5 | 00 Task 2 (operator checklist) | n/a | n/a | n/a | |

Waves run one at a time: W2–W4 each edit files the wave before it creates (`README.md`,
`AGENTS.md`, `docs/README.md`, `examples/examples_test.go`, `internal/docscheck/`).

## Gate zero

Source is an operator-approved spec, not an issue. Claims checked against `origin/main`
`6d126a6` by the spec's reviewer on 2026-12-02 and re-read here:

- CONFIRMED: fork has no releases; newest tag `v0.24.0`.
- CONFIRMED: `go.mod` module path is `github.com/redraskal/r6-dissect`.
- CONFIRMED: CI (`build-test.yaml`) runs on `pull_request` into `main` only.
- CONFIRMED: golden `.rec.json` files hold `{"header","matchFeedback"}`, not the `RoundOutput` shape.
- CONFIRMED: `players[].id` is not unique in `Y8S2/attacker_recorder_site_test.rec.json` (5 distinct of 10; `profileID` 10 of 10).
- CONFIRMED: no open PR, and no PR in any state, overlaps this work (`gh pr list`, 2026-12-03).

## W0: repo settings (plan 00 Task 1)

Before: description `Match Replay API/CLI for Rainbow Six: Siege's Dissect (.rec) format.`,
no topics, no homepage, Discussions off.

After (read back with `gh repo view`): the plan's description; 19 topics
(`json-schema` is held until W1 lands, per plan 00 Review Focus 3); Discussions on, with
categories Announcements, General, Ideas, Polls, Q&A, Show and tell.

## Worktree ledger

worktree: /home/prest/r6-dissect-worktrees/disc-orch branch=track/discoverability for=orchestrator

## Event log

- 2026-12-03: W0 done. Track cut from `6d126a6`; spec and plans committed.

## Findings

## Candidates

## Observations
