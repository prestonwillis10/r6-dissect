# Discoverability 04: First Fork Release and Docker Image Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Publish the fork's first release with stable download URLs and the schemas attached, and a Docker image on GHCR, so the README's quickstart works.

**Architecture:** The existing release workflow (fires when a release is published) keeps building everything. It gains stable asset names, the schema files as assets, and one job that builds and pushes a multi-arch image. Nothing runs on push.

**Tech Stack:** GitHub Actions (existing `release.yaml`), Docker Buildx, GHCR, `gh`.

**Spec:** `/home/prest/projects/R6Stats/docs/superpowers/specs/2026-12-02-r6-dissect-discoverability-design.md` (sections 6.6, 7, 8). Depends on plans 01–03 being merged. Series: 00, 01, 02, 03, **04**.

## Global Constraints

- Repo `prestonwillis10/r6-dissect`; fresh worktree from `origin/main`; `gh -R prestonwillis10/r6-dissect`; Go at `~/.local/go/bin`.
- No new workflow file: edit `.github/workflows/release.yaml` only. It must still not run on push or pull request.
- Actions are pinned by commit SHA with a version comment, as the existing steps are.
- Release version is `v0.25.0` unless the operator has said otherwise (spec section 8). It is a **full release**, not a pre-release, created on `main`.
- **Publishing the release is the operator's go.** Task 3 Step 3 does not run without it.
- Binary archive names carry no tag: `r6-dissect-<goos>-<goarch>.tar.gz` (`.zip` on Windows). The shared-library archives already have stable names (`libr6dissect-<goos>-<goarch>.tar.gz`); do not rename them.
- Image name `ghcr.io/prestonwillis10/r6-dissect`, tags `<release tag>` and `latest`, platforms `linux/amd64` and `linux/arm64`.
- Docs follow plan 02's site-ready and sample rules; the docs lint tests stay green.
- One PR into `main` for Tasks 1 and 2, merge commit. Task 3 runs after it merges.

## Review Focus

1. **A wrong asset name breaks every quickstart link silently.** After the release, each documented `releases/latest/download/…` URL must return 200. Check in Task 3.
2. **The container cannot read the user's replay folder** (mounted path, non-root user, a folder name with spaces). The documented `docker run` line must work on a folder with a space in its name. Test in Task 2.
3. **The container cannot write `-o` output or `--timeline` sidecars** into a mounted folder owned by the host user. The guide's command must produce files the host user owns or can read. Test in Task 2.
4. **The image is private by default.** A first push to GHCR can create a private package; `docker pull` without login must work. Check in Task 3.
5. **macOS and Windows binaries are never run by CI.** The Windows binary is run through WSL interop in Task 3; macOS cannot be run on this machine, and the PR and release notes say it was not run.

---

### Task 1: Stable asset names and schema assets

**Files:**
- Modify: `.github/workflows/release.yaml`

- [ ] **Step 1: Read the action's inputs** at the pinned SHA of `wangyoucao577/go-release-action` and confirm the input that sets the archive name (expected: `asset_name`).
- [ ] **Step 2: Set** `asset_name: r6-dissect-${{ matrix.goos }}-${{ matrix.goarch }}` on the binaries job.
- [ ] **Step 2b: Put the tag in the version string.** Today the "Set env variables" step writes `version=<short sha> (<branch> branch)`, so `--version` never names the release. On a release event write `version=<tag> (<short sha>)`; on a manual run keep today's string. The Docker job in Task 2 passes the same string as its `VERSION` build arg.
- [ ] **Step 3: Add a job `schemas`** (`ubuntu-latest`, `if: github.event_name == 'release'`, `contents: write` already granted at the top): checkout, then `gh release upload "$TAG" docs/schema/round.schema.json docs/schema/match.schema.json docs/schema/timeline.schema.json --clobber`, with `GH_TOKEN` and `TAG` set as the shared-library job sets them.
- [ ] **Step 4: Lint** `go run github.com/rhysd/actionlint/cmd/actionlint@latest .github/workflows/release.yaml` — expect no findings.
- [ ] **Step 5: Commit** `ci(release): stable asset names; attach the schemas`.

### Task 2: Docker image

**Files:**
- Create: `Dockerfile`, `.dockerignore`
- Create: `examples/docker/run.sh`, `examples/docker_test.go`
- Create: `docs/guides/docker.md`
- Modify: `.github/workflows/release.yaml`, `README.md` (a Docker entry under "Use it from"), `docs/README.md`, `AGENTS.md` (one install line), `docs/guides/go.md` (the `replace` line pins `@v0.25.0` in place of `@main`)

**Interfaces:**
- Produces:
  - `Dockerfile`: multi-stage; builds the root package with `CGO_ENABLED=0` and `-ldflags "-X 'main.Version=${VERSION}'"` from a build arg `VERSION`; final stage is a minimal static base running as a non-root user; `ENTRYPOINT ["/r6-dissect"]`; `WORKDIR /data`.
  - `examples/docker/run.sh <image> <match folder or round file>`: runs `docker run --rm --user "$(id -u):$(id -g)" -v "<absolute parent dir>:/data" <image> "<basename>"` and passes the JSON through on stdout. Quotes every path.
  - `examples/docker_test.go`: tests run only when `R6_DISSECT_DOCKER_TESTS=1` (same opt-in pattern as `R6_DISSECT_NETWORK_TESTS`); otherwise they skip.

- [ ] **Step 1: Write failing tests** (run with `R6_DISSECT_DOCKER_TESTS=1`):
  - `TestDocker_RoundEqualsCLI`: build the image as `r6-dissect:test`; `run.sh` on `Y11S3/custom_fortress_plant.rec` copied into a temp dir named `my replays`; stdout equals the locally built CLI's stdout for the same file.
  - `TestDocker_WritesOutputAndSidecars`: `docker run --rm --user "$(id -u):$(id -g)" -v "<tmp>:/data" r6-dissect:test --timeline out custom_fortress_plant.rec -o round.json`; afterwards `<tmp>/round.json` and `<tmp>/out/custom_fortress_plant.timeline.json` exist and are owned by the current user.
  - `TestDocker_Version`: `--version` output contains the `VERSION` build arg and the fork URL.
- [ ] **Step 2: Run** `R6_DISSECT_DOCKER_TESTS=1 go test ./examples/ -run TestDocker` — expect FAIL (no Dockerfile).
- [ ] **Step 3: Write** `Dockerfile`, `.dockerignore` (exclude `.git`, `docs/`, `dissect/test/data/`) and `run.sh`.
- [ ] **Step 4: Run** the Docker tests — expect PASS. Run `go test ./examples/ -count=1` without the variable — expect the Docker tests SKIP and the rest PASS.
- [ ] **Step 5: Add the `docker` job** to `release.yaml` (`if: github.event_name == 'release'`, job-level `permissions: { contents: read, packages: write }`): checkout, QEMU and Buildx setup, GHCR login with `GITHUB_TOKEN`, build and push for `linux/amd64,linux/arm64` with tags `${{ github.event.release.tag_name }}` and `latest`, build arg `VERSION` set to the Step 2b version string, and the OCI labels `org.opencontainers.image.source=https://github.com/prestonwillis10/r6-dissect` and `org.opencontainers.image.licenses=MIT`. Pin each action by SHA. Lint with actionlint.
- [ ] **Step 6: Write `docs/guides/docker.md`**: `# Run the r6-dissect replay parser in Docker`. One summary sentence; pull; parse a match folder (the `run.sh` content under a sample marker); write `-o` and `--timeline` output to the mounted folder (the command from the second test); pin a version tag in production; link to the stats-site guide. Add the README entry, the index entry and the `AGENTS.md` line.
- [ ] **Step 7: Update `docs/guides/go.md`** to `@v0.25.0`. (Verified after the release in Task 3.)
- [ ] **Step 8: Run** `go test ./internal/docscheck/ ./examples/ -count=1` — expect PASS. Run the full local CI list.
- [ ] **Step 9: Commit** `feat(docker): image built on release`, `docs: Docker guide; pin the Go replace line to the release`. Open the PR into `main`.

### Task 3: Publish `v0.25.0` and verify

Runs after the Task 1–2 PR is merged, and after plans 01–03 are on `main`.

**Files:**
- Create (not committed): `/tmp/release-notes-v0.25.0.md`

- [ ] **Step 1: Write the release notes.** Title `v0.25.0: first release of the prestonwillis10 fork`. Opening sentence in plain words: a Rainbow Six Siege replay parser that reads `.rec` match replays and outputs JSON or Excel. Then: what the fork adds since upstream `v0.24.0`, taken from `docs/fork.md` with PR numbers; the supported seasons; the new JSON Schemas and `--schema`; how to install (binary, Docker, Go `replace`); which shared-library platforms are built; "the macOS binaries are built but were not run before release"; credit to upstream.
- [ ] **Step 2: Preflight.** `git fetch origin && git log origin/main -1`; confirm plans 01–03 and the Task 1–2 PR are merged; `gh release list -R prestonwillis10/r6-dissect` is empty; `git ls-remote --tags origin v0.25.0` is empty.
- [ ] **Step 3: With the operator's go**, publish: `gh release create v0.25.0 -R prestonwillis10/r6-dissect --target main --title "v0.25.0: first release of the prestonwillis10 fork" --notes-file /tmp/release-notes-v0.25.0.md --latest`. No `--prerelease`, no `--draft`.
- [ ] **Step 4: Watch the workflow** `gh run watch -R prestonwillis10/r6-dissect` until every job ends. Expected: all green.
- [ ] **Step 5: Verify assets.** `gh release view v0.25.0 -R prestonwillis10/r6-dissect --json assets -q '.assets[].name'` lists six binary archives named `r6-dissect-<goos>-<goarch>` (`.tar.gz`, `.zip` for Windows), three `libr6dissect-…tar.gz`, and three `*.schema.json`. For each URL the README and docs mention, `curl -sIL -o /dev/null -w '%{http_code}'` returns 200.
- [ ] **Step 6: Newcomer test, Linux.** In an empty temp dir, run the README's Quickstart lines exactly as written on a fixture match folder. Expect a `match.json` that validates against `match.schema.json`.
- [ ] **Step 7: Newcomer test, Windows.** Download the Windows zip, unpack it under `/mnt/c/…`, and run `r6-dissect.exe --version` and one round parse through WSL interop. Expect a version line that starts with `v0.25.0 (` and valid JSON.
- [ ] **Step 8: Image.** `docker logout ghcr.io; docker pull ghcr.io/prestonwillis10/r6-dissect:v0.25.0`. If it is refused, the package is private: report to the operator that the package's visibility must be set to public in its GitHub package settings (this cannot be done from here), and recheck after. Then run `examples/docker/run.sh ghcr.io/prestonwillis10/r6-dissect:v0.25.0 <fixture>`.
- [ ] **Step 9: Go `replace` line.** Repeat plan 02 Task 1 Step 4 with `@v0.25.0`. Expect a successful build.
- [ ] **Step 10: Report** to the operator: assets, the three checks' results, what was not verified (macOS binaries, arm64 image at runtime), and the release URL.
