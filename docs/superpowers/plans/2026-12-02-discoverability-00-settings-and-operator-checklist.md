# Discoverability 00: Repo Settings and Operator Checklist Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Set the repo's About box, topics and Discussions now, and after the release hand the operator a ready-to-post checklist for the steps only they can take.

**Architecture:** Task 1 is three `gh` commands with no code and can run today, before any other plan. Task 2 runs after plan 04 and produces drafts, not posts: anything that goes out under the operator's name is theirs to send.

**Tech Stack:** `gh`.

**Spec:** `/home/prest/projects/R6Stats/docs/superpowers/specs/2026-12-02-r6-dissect-discoverability-design.md` (sections 6.1, 6.7). Series: **00**, 01 contract, 02 README and moved docs, 03 new docs pages, 04 release and Docker.

## Global Constraints

- Repo `prestonwillis10/r6-dissect`; every `gh` call passes `-R prestonwillis10/r6-dissect`.
- The repo stays a fork. Nothing here touches `redraskal/r6-dissect`.
- Description, exactly: `Rainbow Six Siege replay parser. Reads .rec match replay files and outputs JSON or Excel: kills, downs, plants, operators, loadouts, scoreboard and a round timeline. CLI, Go library and C shared library.`
- Topics, exactly these 20: `rainbow-six-siege`, `rainbow6`, `r6`, `r6s`, `siege`, `replay-parser`, `replay-analysis`, `match-replay`, `replay`, `esports`, `esports-analytics`, `game-stats`, `parser`, `golang`, `go`, `cli`, `json`, `json-schema`, `dissect`, `r6-dissect`.
- Homepage stays empty. `FUNDING.yml` is not changed.
- No post, pull request or issue is opened on anyone else's repository or community space by an agent. Drafts only.

## Review Focus

1. **The description is cut off.** GitHub limits the About text to 350 characters; the string above is under that. Verify by reading it back in Task 1.
2. **A topic is rejected** (GitHub allows lowercase letters, digits and hyphens, 50 characters, 20 topics). Verify all 20 read back in Task 1.
3. **`json-schema` is claimed before the schemas exist.** If plan 01 is not merged when Task 1 runs, leave `json-schema` out and add it when plan 01 lands.
4. **A "Built with" entry points at a site that is not public yet.** `replay.collegiater6.com` is listed only after it answers 200 from outside. Check in Task 2.
5. **A curated list whose rules the project does not meet.** Each list's contribution rules are read before a draft is written for it. Check in Task 2.

---

### Task 1: About box, topics, Discussions

**Files:** none.

- [ ] **Step 1: Record the current state** for rollback: `gh repo view -R prestonwillis10/r6-dissect --json description,homepageUrl,repositoryTopics,hasDiscussionsEnabled`.
- [ ] **Step 2: Set the description and Discussions**: `gh repo edit prestonwillis10/r6-dissect --description "<the exact description>" --enable-discussions`.
- [ ] **Step 3: Set the topics**: `gh repo edit prestonwillis10/r6-dissect --add-topic <the 20, comma-separated>` (19 if plan 01 is not merged; see Review Focus 3).
- [ ] **Step 4: Read back** with the Step 1 command. Expect the exact description, 20 (or 19) topics, `hasDiscussionsEnabled: true`.
- [ ] **Step 5: Check the Discussions categories** include Q&A and Show and tell (GitHub's defaults): `gh api graphql -f query='{ repository(owner:"prestonwillis10", name:"r6-dissect") { discussionCategories(first:20) { nodes { name } } } }'`.

### Task 2: Operator checklist (after plan 04)

**Files:**
- Create: `/home/prest/projects/R6Stats/docs/research/2026-12-discoverability-operator-checklist.md` (in the R6Stats workspace, not the public repo)

The checklist document has one section per item below. Each section says what to do, gives the exact text or file to use, and says how to tell it worked.

- [ ] **Step 1: Social preview.** Instructions: Settings → General → Social preview → upload `.github/social-preview.png` from the repo. Check: paste the repo URL into a link-preview debugger and see the image.
- [ ] **Step 2: "Built with" first entry.** `curl -sI https://replay.collegiater6.com` from outside the host. If it answers 200, prepare a one-line PR adding it to the README's "Built with r6-dissect" list. If not, note in the checklist that the entry waits on the tunnel.
- [ ] **Step 3: R6Stats footer.** File an issue on `prestonwillis10/R6Stats`: add a "Powered by r6-dissect" footer link to `https://github.com/prestonwillis10/r6-dissect`. Record the issue number in the checklist.
- [ ] **Step 4: Announcement draft.** A post of under 150 words: what the parser does, what is new in this fork (three items from `docs/fork.md`), the quickstart line, the repo link, credit to upstream. Plain statements, no superlatives. Offer a short version (two sentences) for chat servers. Leave the choice of where to post to the operator.
- [ ] **Step 5: Curated lists.** Search for lists that accept this kind of project (Go tools, esports or game-data tooling, Rainbow Six community tooling). For each candidate, read its contribution rules and record: URL, the rule that applies (stars, age, docs, license), whether the project meets it today, and a draft entry line in the list's own format. Lists whose rules are not met are recorded with what is missing.
- [ ] **Step 6: Monthly numbers.** Record today's baseline: stars, forks, `gh api repos/prestonwillis10/r6-dissect/traffic/views`, `…/traffic/popular/referrers`, and release download counts (`gh api repos/prestonwillis10/r6-dissect/releases -q '.[].assets[] | "\(.name) \(.download_count)"'`). Note that GitHub keeps traffic for 14 days only, so a monthly look loses data; give the two commands to save a snapshot.
- [ ] **Step 7: Hand the checklist to the operator** with a five-line summary of what is done and what is theirs.
