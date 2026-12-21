# rec-extract: design contract

Written 2026-12-19 against `prestonwillis10/r6-dissect` `main` `6d126a6` and `track/rec-port` `d0379fa`.
Follows `docs/superpowers/specs/2026-12-10-rec-port-design.md` (called "rec-port spec" below); where this
document is silent, that one holds.

## 1. Purpose

Fix five defects in what the parser outputs today, and add the data that the 2026-12-19 survey proved
readable on our own replays: player positions, health and ammunition, device watching, effects, bomb-site
entities, rooms, pawn state, pings and bullet impacts. Every addition is read from the replay's own
structure, with no change to the meaning of an existing key except the three defect fixes listed in 6.1.

## 2. Evidence

- Measurement notes: kept in the maintainer's private checkout, not in this repository. Start at their
  `00-SUMMARY.md`.
- Only the `V1`–`V6` reports hold measurements on our replays. Each names its probe under `probes/` and a
  `run.sh`. A number in a plan comes from a `V` report or from a check the plan names.
- Corpus: **42 distinct real rounds from 5 matches**: 19 at Y11S2 build 9838928, 23 at Y11S3 build 9950954,
  on four maps. The five committed Y11 fixtures are byte copies of five of those rounds. Counts in the
  rec-port documents that say "47 files" count those five twice.
- Reference text: `github.com/SorrowXXX/r6-rec-reverse` at `4a3e4cb` (v0.4.0, MIT). Read, never built or run.

## 3. Decisions and rules

Operator decisions of 2026-12-19:

1. **Names.** A field or class name may be used in code when the CRC-32 (IEEE) of the name equals the id
   **and** a test on our fixtures shows a behaviour the name implies. A name that passes only the CRC check
   stays a number with a comment. The origin of each name is recorded in `dissect/wire/hudnames.go`.
   (40 ids in the reference table match two different names, so a CRC match alone proves nothing.)
2. **Lookup tables are allowed.** Tables of game-file origin (item names, effect names, floor heights, room
   cells, bomb positions) may ship as data, each with a provenance header and, wherever our replays can
   check it, a test that does. A value that comes from a table is marked `"lookup"` in the output.
   A table copied from a non-public source needs its owner's permission before it is committed to the
   public fork; section 09 carries that gate.
3. **Win condition.** Attackers who plant and then kill every defender before the defuser goes off win by
   `KilledOpponents`.
4. **No outside fixtures.** Branches our corpus cannot reach are covered by synthetic tests, and section 8
   lists the controlled rounds worth recording.

Rules carried over from the rec-port spec, unchanged: their code is never built or run; nothing is guessed
(a fact the replay does not carry stays absent); output is additive and sidecar `version` stays 1; issues,
PRs and committed files name players as P1…P10, never by username; no replay is committed that is not
already in the repository; ticks are not time (durations use the frame time table).

Rules new to this series:

5. **Controls.** A new decoder's fixture test includes one negative control: the same parse on a payload
   shifted by one byte, or with its bytes shuffled, must fail or score far below the real parse.
6. **Exact parse.** A channel decoder ships only if every entry of that channel on every committed Y11
   fixture parses to its last byte. A decoder that reads only part of a record (positions, pawn state)
   instead requires that every record carrying the bits it reads parses on every committed Y11 fixture.
7. **Season gate.** Verified: Y11S2 build 9838928 and Y11S3. A layout for a season we hold no replay of is
   not added. A round whose layout is not recognised gets no new key and no error.
8. **Baselines.** A channel's first state is in its prelude block. A decoder for the Controller, FX, Marker
   or Decal channel applies the prelude block before the stream; for Marker the block is the first ping.
   A value taken from a prelude block carries the block's frame as its tick (0 for the HUD; `first` from
   `Prelude.ChannelPayload` for the others) and gets `timeSeconds` from the frame table like any other tick.
   `frameSecondsAt(0)` is 0 on every file we hold, because the table starts at frame 0.
9. **Attribution.** A file that ports a layout carries
   `// Layout ported from github.com/SorrowXXX/r6-rec-reverse (commit 4a3e4cb, MIT); verified on our replays, see <test name>.`
10. **Host rules for workers.** Go is at `~/.local/go/bin`. Before a PR run: `go build ./...`, `go vet ./...`,
    `gofmt -l .`, `go mod tidy -diff`, `go run honnef.co/go/tools/cmd/staticcheck@v0.8.2 ./...`,
    `go run golang.org/x/vuln/cmd/govulncheck@v1.9.0 ./...`, and `GOMEMLIMIT=3GiB go test -p 1 -count=1 ./...`.
    Never run `go test -race`. One heavy run at a time.

## 4. Format facts

Each section plan states the layout it ports under "Observed", with the numbers measured on our rounds.
Facts shared by several sections:

- Ids are written in wire order (`67DE20F8`); the reference writes the same id as a little-endian u32
  (`0xF820DE67`). A HUD field id is the CRC-32 of the field name; a class id is the CRC-32 of the class name.
- HUD receiver rule (r6-dissect #90): the current object moves only on a token that carries its own handle.
  Every HUD tracker in this series assumes #90 is fixed.
- A HUD player object (class `2759E897`) carries the account id in `EED445C8`, equal to
  `Header.Players[i].ID` (420 of 420 on our rounds). Ten are bound per round from the prelude block alone.
- Entity update record: tag byte 0 is `0x60`; `Payload[0]` is a mask; when `mask & 0x80`, `Payload[1]` is a
  sub-mask; when `sub & 1`, `Payload[2:14]` is x, y, z as f32 metres with z up and `Payload[14:18]` is zero;
  when `sub & 2` a unit quaternion x, y, z, w follows. Test bits, never whole mask values.
- A player is tied to the entity they control by the Controller channel (rec-port section 03). Movement
  alone finds 12 to 20 person-like entities per round.
- A dead character keeps sending stationary records for a median of 3 s and up to about 40 s.

## 5. Architecture

Unchanged: `dissect/wire` holds bytes and grammar and never imports `dissect`; `dissect` runs one wire pass
per round and trackers register themselves with an order (rec-port spec 5.2); lab commands register from
`cmd/dissect-lab/cmd_<name>.go`.

Section 02 adds the shared pieces. Later sections use them and do not edit the files that hold them.

```go
// dissect/hudplayers.go — order 15, not timeline-only; reads the prelude block and the stream
type hudPlayers struct{ /* unexported */ }
func (h *hudPlayers) graph() *wire.Graph                    // every reference seen so far, prelude included
func (h *hudPlayers) playerObject(i int) (wire.Handle, bool) // HUD player object of Header.Players[i]
func (h *hudPlayers) playerOf(obj wire.Handle) (int, bool)   // obj itself or its nearest bound ancestor
// wirePass gains:  players *hudPlayers   // nil when the tracker is off

// dissect/wire/hudnames.go — named ids (decision 1), each with its origin and the test that confirms it
// dissect/wire/prelude.go gains:
// ChannelPayload returns the channel's prelude block and the frame it is stamped with (the channel's
// opening frame, which is later than 0 for a channel that starts mid-round). Rule 8.
func (p Prelude) ChannelPayload(b []byte, l Layout, channel string) (payload []byte, first uint32, ok bool)

// dissect/characters.go (rec-port 03) — section 02 moves the Controller link from finish to construction:
// newCharacterTracker(p) calls wire.LinkControllers and fills p.characters; finish keeps the entities and
// the warnings. Header.Players is complete by then (the wire pass runs after the whole legacy read).
```

A tracker with an order above 40 may therefore read `p.characters` in its constructor, in `hud` and in
`entity`. No tracker calls `wire.LinkControllers` a second time.

Tracker orders (existing: 10 clock and graph, 20 reinforcement counter, 30 bans, 40 characters,
60 time base; 50 reserved for a reinforcement placer):

| Order | Tracker | Section | Timeline-only | Reads |
|---|---|---|---|---|
| 15 | HUD players | 02 | no | HUD |
| 16 | attacker spawn | 02 | no | HUD |
| 35 | HUD stats | 03 | no (round JSON); health series only when the timeline is on | HUD |
| 37 | rooms | 08 | yes | HUD |
| 45 | watching | 05 | yes | Controller |
| 70 | positions | 04 | yes | Entity, Controller link |
| 72 | pawn state | 10 | yes | Entity |
| 75 | bomb site | 07 | yes | Entity |
| 80 | effects | 06 | yes | FX |
| 85 | pings | 11 | yes | Marker |
| 86 | impacts | 11 | yes | Decal |
| 90 | lookups | 09 | yes | none (names what earlier trackers wrote) |

A tracker that needs the Entity stream is timeline-only, so an ordinary read never pays for the Entity pass.
The timeline is not built below Y11S2 (`timelineGates`), so a timeline-only tracker is never constructed
there and needs no version check of its own. A tracker that is not timeline-only (02, 03) checks
`CodeVersion >= Y11S2` itself.

A lab command is package `main`. It reads the exported output (`dissect.Timeline`, the round JSON types)
and `dissect/wire`; it cannot call an unexported function of `dissect`, so anything it shows beyond the
output it recomputes from `wire`. Its test goes in `cmd/dissect-lab/cmd_<name>_test.go`.
Every tracker has its own order: `registerWireTracker` panics on a duplicate.

## 6. Output contract

Section 02 declares every field below in the shared structs, with the type in the file named. A later
section changes only its own file. A key is absent when the fact was not read; an empty list means it was
read and nothing happened.

### 6.1 Changes to existing values (defect fixes)

| Key | Change | Issue |
|---|---|---|
| `teams[].winCondition` | `KilledOpponents` when attackers eliminate the defenders after a plant | #93 |
| `timestamp` | the UTC instant of `starttime` when the header has it; else unchanged, with `timestampLocal: true` | #92 |
| `players[].spawn` (attackers) | the last spawn vote at or before the action phase | #94 |

### 6.2 Round JSON, new keys

```go
// header.go
TimestampLocal bool `json:"timestampLocal,omitempty"` // on Header (01)
ResultCode     *int `json:"resultCode,omitempty"`     // on Team (03): the game's own code; seen: 2 lost, 3 won by elimination, 4 won with the defuser planted, 5 won on time

// (12) a name beside each item id already output, omitted when the id is not in the table. These keys are
// lookup values by definition, so they carry no status field; the README says so.
LoadoutNames *LoadoutNames `json:"loadoutNames,omitempty"` // on Player (header.go)
WeaponName   string        `json:"weaponName,omitempty"`   // on MatchUpdate (feedback.go), Kill only
type LoadoutNames struct { // dissect/items.go; each omitempty
	Primary, Secondary, Gadget, Ability string
}

// stats.go — PlayerRoundStats gains  HUD *PlayerHUDStats `json:"hud,omitempty"`
// header.go — Player gains the unexported field  hud *PlayerHUDStats ; section 03's tracker sets it, and
// (r *Reader) hudStatsOf(i int) *PlayerHUDStats in stats_hud.go (02) hands it to PlayerStats.
// dissect/stats_hud.go (02 declares, 03 fills through Player.hud and does not edit the file)
type PlayerHUDStats struct {
	ShotsFired     int `json:"shotsFired"` // rounds that left a magazine, all slots
	ShotsPrimary   int `json:"shotsPrimary"`
	ShotsSecondary int `json:"shotsSecondary"`
	ShotsAbility   int `json:"shotsAbility"`
	Reloads        int `json:"reloads"`
	GadgetsUsed    int `json:"gadgetsUsed"` // falls of the secondary gadget count in the action phase
	AbilityUses    int `json:"abilityUses"` // falls of the operator ability's charge count in the action phase
	HitsTaken      int `json:"hitsTaken"`   // damage pulses
}
```

### 6.3 Timeline sidecar, new keys (all pointers, `omitempty`)

```go
// timeline.go — Timeline gains
Health    *TimelineHealth    `json:"health,omitempty"`    // 03  dissect/timeline_health.go
Watching  *TimelineWatching  `json:"watching,omitempty"`  // 05  dissect/timeline_watching.go
Effects   *TimelineEffects   `json:"effects,omitempty"`   // 06  dissect/timeline_effects.go
BombSite  *TimelineBombSite  `json:"bombSite,omitempty"`  // 07  dissect/timeline_bombsite.go
Rooms     *TimelineRooms     `json:"rooms,omitempty"`     // 08  dissect/timeline_rooms.go
PawnState *TimelinePawnState `json:"pawnState,omitempty"` // 10  dissect/timeline_pawnstate.go
Pings     *TimelinePings     `json:"pings,omitempty"`     // 11  dissect/timeline_pings.go
Impacts   *TimelineImpacts   `json:"impacts,omitempty"`   // 11  dissect/timeline_impacts.go
// Positions (04) is already declared by rec-port section 01. Its samples name the entity; the player is
// entities[].owner. Section 02 removes the "reserved, always nil" wording from its comment.
```

Fields every list item uses, with these names and types: `tick uint32`; `timeSeconds *float64` (omitted
when the round has no frame table); `player` or `victim` (a header username, as `entities[].owner`);
`entity` (16 hex digits); `x`, `y`, `z` (`float32`, metres, z up); `status` (`"observed"`, `"derived"` or
`"lookup"`). A type has only the fields its definition lists; `status` is not added to the others.

```go
type TimelineHealth struct{ Samples []TimelineHealthSample `json:"samples"` }
type TimelineHealthSample struct { // one per change
	Tick uint32; TimeSeconds *float64; Player string
	Health int; MaxHealth int; State string // "alive" | "downed" | "dead"
}

type TimelineWatching struct {
	Sessions []TimelineWatchSession `json:"sessions"` // one per change of observed device
	Totals   []TimelineWatchTotal   `json:"totals"`   // one per player
}
type TimelineWatchSession struct {
	Player, Entity string; StartTick, EndTick uint32; StartSeconds, EndSeconds *float64
	Phase RoundPhase; AfterDeath bool
}
type TimelineWatchTotal struct {
	Player string; PrepSeconds, ActionSeconds, AfterDeathSeconds float64; Sessions, Devices int
}

type TimelineEffects struct {
	Events []TimelineEffect `json:"events"` // only assets in the section's own table
	Hits   []TimelineHit    `json:"hits,omitempty"` // blood effects: who was hit; absent when the
	                                                 // recording has no blood effect at all (our Y11S2 rounds)
}
type TimelineEffect struct {
	Tick uint32; TimeSeconds *float64; EndTick *uint32; DurationSeconds *float64
	Asset string // 16 hex digits
	Kind  string // from the section's table: "frag", "smoke", …
	HasPosition bool               // false: the record gave no position, and x, y, z are 0
	X, Y, Z float32; Entity string // owner entity, when the record names one
}
// Section 06 also fills reinforcements.events[].object (declared by rec-port 01) where it is empty.
type TimelineHit struct {
	Tick uint32; TimeSeconds *float64; Victim, Entity string
	AfterDeath bool // omitempty; true when the hit starts at a tick later than the victim's Kill event (#134)
}

type TimelineBombSite struct {
	Bombs []TimelineBomb `json:"bombs"` // the two active bombs
	Planted bool `json:"planted"`; PlantedTick *uint32 `json:"plantedTick,omitempty"`
	PlantedSeconds *float64 `json:"plantedSeconds,omitempty"`
	Site, SiteStatus string // both omitempty; filled by section 09 ("lookup")
}
type TimelineBomb struct{ Entity string; Slot int; X, Y, Z float32; Room string /* omitempty; section 09 */ }

type TimelineRooms struct {
	Changes []TimelineRoomChange  `json:"changes"`
	Floors  []TimelineFloorChange `json:"floors,omitempty"` // section 09
}
type TimelineFloorChange struct{ Tick uint32; TimeSeconds *float64; Player, Floor, Status string }
type TimelineRoomChange struct {
	Tick uint32; TimeSeconds *float64; Player, Room string
	Via string    // "body" | "device"
	Status string // "observed" (HUD text) | "lookup" (position in a room cell, section 09)
}

type TimelinePawnState struct{ Stance []TimelineStanceTotal `json:"stance"` } // gated, section 10 part B
type TimelineStanceTotal struct {
	Player string; StandSeconds, CrouchSeconds, ProneSeconds, LeanSeconds, AimSeconds float64
}
// Section 10 part A writes hitZone, hitSide and damageClass into events[].data of the matched Kill events:
// those of the death-onset sample, else of the last live hit; later dead samples are not read (#134).
// Part B totals count only pairs of consecutive samples at most 0.5 s apart whose first sample is neither
// dead nor downed; each pair's time goes to the first sample's state.

type TimelinePings struct{ Events []TimelinePing `json:"events"` }
type TimelinePing struct {
	Tick uint32; TimeSeconds *float64
	Player string // the pinger; omitted on a "spot", which names no pinger
	Kind string   // "ping" | "spot"
	X, Y, Z float32; TargetType string // asset id of the thing pinged, 16 hex digits, when present
	Victim string // "spot" only: whose character was marked
}

type TimelineImpacts struct{ Events []TimelineImpact `json:"events"` }
type TimelineImpact struct {
	Tick uint32; TimeSeconds *float64; Asset string; X, Y, Z float32
	Entity string // what was hit, when the record names one
	Victim string // when that entity is a player's character
}
```

Every struct field carries a lower-camel-case JSON tag of its own name; optional ones add `omitempty`. The
fields above are all of them: section 02 declares every one, section 09's included, and its
`TestOutputDeclarations_Tags` pins tags and order. A section that needs another field changes this contract
and section 02's list first.

## 7. Sections, waves and file ownership

| # | Section | Wave | Depends on | Issue | Evidence |
|---|---|---|---|---|---|
| 01 | Defect batch: receiver rule, frame limit, timestamp, win condition | 1 | — | #90 #91 #92 #93 | V2 C, V6 I, V6 D, V3 F |
| 02 | Foundation: HUD players, attacker spawn, output declarations, names | 2 | 01; rec-port 01, 03, 06 | #96, #94 | V2 A–D, V3 D |
| 03 | HUD stats: health, shots, reloads, gadget and ability uses, result code | 3 | 02; rec-port 06 | #97 | V2 E–J |
| 04 | Positions (replaces rec-port 07) | 3 | 02; rec-port 03, 06 | #85 | V1 |
| 05 | Watching: time on drones and cameras | 3 | 02, rec-port 03, 06 | #98 | V5 A |
| 06 | Effects: utility, reinforced wall, hits | 3 | 02, rec-port 03, 06 | #99 | V5 B |
| 07 | Bomb-site entities and the planted flag | 3 | 02; rec-port 06 | #100 | V3 A |
| 08 | Rooms from the HUD (Y11S2) | 3 | 02; rec-port 06 | #101 | V3 C |
| 09 | Lookup tables for map geometry: floors, room cells, site key | 4 | 04, 07, 08 | #102 | O10, R04, V1, V3 |
| 10 | Pawn state: hit zone, dead and downed, stance | 4 | 02; rec-port 03, 05, 06 | #103 | V4 part 2 |
| 11 | Pings and bullet impacts | 3 | 02, rec-port 03, 06 | #104 | V5 C, V5 D |
| 12 | Item names for the ids the round JSON already carries | 1 | — (base `main`) | #105 | O09 (reading notes; the table is public, MIT) |

Files:

| Section | Creates | Edits |
|---|---|---|
| 01 | tests | `wire/tlv.go`, `wire/container.go`, `dissect/header.go`, `dissect/time.go`, goldens |
| 02 | `dissect/hudplayers.go`, `dissect/spawn.go`, `wire/hudnames.go`, the eight `dissect/timeline_*.go` type files, `dissect/stats_hud.go`, `cmd/dissect-lab/cmd_hud.go`, tests | `dissect/wirepass.go`, `dissect/timeline.go`, `dissect/stats.go`, `dissect/header.go`, `wire/prelude.go`, `dissect/player.go`, `dissect/characters.go`, goldens (`spawn`), `README.md` |
| 03 | `dissect/hudstats.go`, `cmd/dissect-lab/cmd_hudstats.go`, tests | `dissect/timeline_health.go`, goldens (`hud`, `resultCode`), `README.md` |
| 04 | `wire/transform.go`, `dissect/positions.go`, `cmd/dissect-lab/cmd_positions.go`, tests | `README.md` |
| 05 | `dissect/watching.go`, `cmd/dissect-lab/cmd_watching.go`, tests | `wire/controller.go`, `dissect/timeline_watching.go`, `README.md` |
| 06 | `wire/fx.go`, `dissect/effects.go`, `dissect/fx_assets.go`, `cmd/dissect-lab/cmd_fx.go`, tests | `dissect/timeline_effects.go`, `README.md` |
| 07 | `wire/bomb.go`, `dissect/bombsite.go`, `cmd/dissect-lab/cmd_bombsite.go`, tests | `dissect/timeline_bombsite.go`, `README.md` |
| 08 | `dissect/rooms.go`, `cmd/dissect-lab/cmd_rooms.go`, tests | `dissect/timeline_rooms.go`, `README.md` |
| 09 | `dissect/data/*` tables with provenance headers, `dissect/lookups.go` (exports `RoomAt`, `FloorAt`, `LookupCoverage`), `cmd/dissect-lab/cmd_lookups.go`, tests | `dissect/data/embed.go` and `TestDataProvenance` (both from 12), `THIRD_PARTY_NOTICES.md`, `README.md` |
| 10 | `wire/animblock.go`, `dissect/pawnstate.go`, `cmd/dissect-lab/cmd_pawnstate.go`, tests | `dissect/timeline_pawnstate.go`, `README.md` |
| 11 | `wire/marker.go`, `wire/decal.go`, `dissect/pings.go`, `dissect/impacts.go`, `cmd/dissect-lab/cmd_marker.go`, tests | `dissect/timeline_pings.go`, `dissect/timeline_impacts.go`, `README.md` |
| 12 | `dissect/items.go`, `dissect/data/items.tsv`, `dissect/data/embed.go`, `THIRD_PARTY_NOTICES.md` (new on `main`), tests | `dissect/loadout.go`, `dissect/feedback.go`, `dissect/header.go` (one `Player` field), goldens (`loadoutNames`, `weaponName`), `README.md` |

One PR per section. A section with a gated part (04's issue close, 10 part B) ships the ungated part
first; the gated part is a second PR on the same issue once its gate is met.

Section 10 needs `wire.TimelineEvents` from rec-port 05 (#83). Wave 3 landed that dependency in PR #123,
from the amended rec-port plan.

Section 12 and the rec-port track both add `THIRD_PARTY_NOTICES.md` (12 on `main`, the track for its own
ports): whichever lands second keeps both entries (r6-rec-reverse at `e871d52` and at `4a3e4cb`). Sections
01 and 12 both edit `dissect/header.go` on `main`, in different structs.

Sections 03–11 never edit `dissect/timeline.go`, `dissect/round_output.go`, `dissect/stats.go`,
`dissect/wirepass.go` or `cmd/dissect-lab/main.go`. README bullets from different sections conflict
textually: keep all of them, in section order. Regenerate a golden two sections changed on the merged tree
and check the diff holds only the keys those sections own.

## 8. Test data, acceptance and corpus gaps

- Fixtures and the `R6_DISSECT_REPLAY_DIRS` / `R6_DISSECT_CORPUS` variables work as in the rec-port spec
  section 8. A test that needs uncommitted rounds skips when the variable is unset, and the PR says so.
- The figures in a section's "Observed" are the floor its local acceptance test must reproduce on the 42 rounds.
  A plan may instead use figures measured on 47 files (the 42 rounds plus the five committed Y11 fixtures,
  which are byte copies of five of them) when it says so and its local test reads the same 47 files.
- The corpus holds none of the following. Code for them is tested with synthetic input, and each is a
  controlled custom game worth recording:

| Gap | Affects | What to record |
|---|---|---|
| Detonation; completed disable; defender win after a plant | 01 (#93), 07 | one round of each |
| More than one time win | 03 result code | two rounds won on time, one per side |
| Over-heal (life state 1) | 03 | a round with Doc or Finka healing above 100 |
| A round of 65,536 frames or more | 01 (#91) | a planted round run to the full clock at an uncapped frame rate |
| Y11S4 and any later build | all | one full match |
| Maps beyond the four we hold | 04, 07, 09 | one round per map as they come up |
| Stance, lean and aim ground truth | 10 | a scripted round: stand, crouch, prone, lean each way, aim, with times noted |

## 9. Out of scope

R6Stats ingest of any new key (follows the vendor bump, R6Stats #35). `gmSettings` key names. The Sound
channel. Seasons before Y11S2 build 9838928. View angles in the output (measured for range and smoothness
only). Replacing the container walker with the block grammar. Reading header pairs by count. Shooter
attribution for hits and impacts. An ammunition time series in the sidecar.
