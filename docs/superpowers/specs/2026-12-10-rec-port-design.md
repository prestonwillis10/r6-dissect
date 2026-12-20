# Structural decode port (rec-port): design

Date: 2026-12-10. Target: `prestonwillis10/r6-dissect` (sections 01–07) and the downstream stats application (section 08).
Source of the ideas: `github.com/SorrowXXX/r6-rec-reverse` at commit `e871d52` (MIT), reviewed 2026-12-10.
Plans: `docs/superpowers/plans/2026-12-10-rec-port-0N-*.md`; index in `2026-12-10-rec-port-00-index.md`.
Verified against r6-dissect `6d126a6`.

## 1. Purpose

Move the parts of r6-rec-reverse that are worth having into our parser, as code we own and test on our own
replays. After this work the parser reads, from the replay's structure and without score-bonus inference:

- operator bans per round (today typed in by hand in the downstream stats application);
- which world entity (the "character") each player controls;
- who placed each reinforcement (issue #22);
- who downed and who revived a player, by account id;
- real time in seconds for every tick, and the tick the round ended;
- player positions (section 07, still research).

It is a port, not a dependency. We do not import their module: the joins we need live in their
`cmd/recexport` package main, their exported API grows daily, and a round would be decompressed twice. We do
not adopt their "deduced" columns (distance and time rules with no ground truth).

## 2. Evidence

Measured 2026-12-10 with our own decoders (`dissect/wire` at `6d126a6`) and throwaway probes, without building
or running their code. Files: the 5 committed Y11S2/Y11S3 fixtures plus 42 custom-game rounds from 5 matches
the maintainer recorded (Y11S2 build 9838928, Y11S3 build 9950954). "47 files" below means these.

The ban and Controller rows include the implementation rechecks in the run log.

| Claim | Result on our files |
|---|---|
| The buffer starts with a chain of length-prefixed blocks, then a trailer | 48 of 48 files parse from offset 0 to a valid trailer (47 plus a Y9S1 fixture) |
| Today's `wire.Walk` finds the same first-channel boundary | 47 of 48; the miss is a Y11S2 round where it stops 49,876 bytes early |
| Channel ids are `crc32("<Name>Channel")` | 10 of 10 channels of a Y11S3 round carry a named id |
| HUD field names | 311 of 332 distinct fields in the 5 fixtures are in their table |
| Operator bans in the HUD ban view model | 42 of 42 rounds read after the prelude boundary fix; no banned operator on a roster |
| Ban list N belongs to header team N; a team bans the side it is not playing | 40 of 40 rounds with named bans |
| The ban portrait id is the header `rolePortrait` id | their 76-entry table agrees with all 44 portraits in our goldens |
| Controller channel links account id to character entity | 38,899 of 38,899 entries exact; 470 of 470 player-rounds linked. Distinct handles: 10 in 42 rounds and 11 in five Skopos rounds |
| A character stops updating after its player is killed | 344 of 353 resolved kills |
| A reinforcement's own records carry the placer's account id | 340 of 346 placements; 339 are defenders |
| HUD `IsReinforcing` names the placer | **False.** It sits on the pool object; it is a team-level flag |
| Timeline channel entries decode exactly | 283 of 283 non-empty entries on the 42 distinct rounds (tagged form on Y11S3, five-list form on Y11S2) |
| Timeline channel kills are our kills | 308 of 316 same killer and victim on the 42 distinct rounds. Six have the same victim and a different killer, five from our downer credit. Two are self-kills reported as Death. |
| Timeline channel names who downed a player | 67 downs on the 42 distinct rounds. 61 agree with ours, four fill an empty attacker, and two contradict ours. |
| Timeline channel names the reviver | 3 revives: 2 agree, 1 fills a reviver we leave empty |
| Timeline channel names the planter | 13 plant starts and seven plant completions on the 42 distinct rounds name the player we name. The corpus has no disable records. |
| World channel entries decode exactly | 164 of 164; every file has prep, action and end entries; the action entry is at our clock's action tick in 42 of 47 files and 6–24 ticks after it in the other 5 |
| Frame time table parses | 47 of 47 (container version 8); one entry per tick; monotonic |
| Frame time table agrees with the HUD millisecond countdown | median step difference 0.3–0.4 ms; 99th percentile at most 10 ms in 45 of 47 files |
| Ticks are a fixed rate | **False.** 119.6 to 219.7 ticks per second across the 47 files |

Not measured by us: entity transforms (section 07), anything on Y10S4–Y11S1, a completed defuser disable,
container versions 4 and 7.

## 3. Decisions and assumptions

1. **Evidence rule (assumed; the maintainer has not ruled on it).** Their documentation says part of their
   knowledge comes from engine disassembly and game files (`docs/FORMAT.md` "Sources"). This project
   analyses replay files only. Until the maintainer decides otherwise, the port takes a structure only when
   our own tests prove it on our replays (it parses every entry to its last byte and its values agree with
   facts we already read), and takes **no name table or catalog** from them except two: the operator
   portrait table (derived from replay headers; checked against ours) and channel names (checked by CRC-32).
   Field hashes are used as numbers; a comment may give their name as a label.
2. **Their code is not built or run** in any section. It is read as reference text at `e871d52`.
3. **Nothing is guessed.** A fact the replay does not carry stays absent. A research section whose gate
   fails ships its lab command and an evaluation note, and nothing in the output.
4. **Additive output.** No existing key changes meaning or disappears. Sidecar `version` stays 1.
5. **Season scope.** Verified: Y11S2 build 9838928 and Y11S3. Y11S1 is measured where the fork corpus
   (`scripts/corpus/README.md`) is present. Layouts for seasons we hold no replay of are not ported.
6. **Attribution.** A file that ports a layout from r6-rec-reverse carries this header comment:
   `// Layout ported from github.com/SorrowXXX/r6-rec-reverse (commit e871d52, MIT); verified on our replays, see <test name>.`
   `THIRD_PARTY_NOTICES.md` gets one entry with their MIT notice (section 01).
7. **Ticks are not time.** New rules that need a duration use the frame time table when it is present.
   Tick windows measured before it existed (sections 03, 04) stay in ticks and say so.

## 4. Format facts (verified, normative for the port)

Hashes are little-endian u32 on the wire. Existing code writes them in wire byte order
(`wire.FieldID{0x67,0xde,0x20,0xf8}`); their documents write the number (`0xF820DE67`). Same bytes.

### 4.1 Decompressed buffer

```
buffer   = block{x} trailer channel*
block    = [len u32][0 u32][payload: len bytes]        len may be 0
trailer  = [0 u32][N u32][x u32][0 u32]                N = last tick, N > 0; x = number of blocks
channel  = [kind u32][key u64][flag u8][count u64]     then its envelopes; kind = crc32 IEEE of "<Name>Channel"
envelope = [tick u32][len u32][0 u32][payload: len bytes]
```

- The block chain starts at **offset 0**. Parse forward while the u32 at +4 is 0 and the block fits; the
  chain ends at the first position where that u32 is not 0 (it is N). Accept only if the 16 bytes there are
  a valid trailer with `x == number of blocks parsed`. Never scan for the chain start: a Y11S2 round has
  three offsets that satisfy an exact-count chain.
- Fixture values: `Y11S3/custom_lair_plant_stop` 10 blocks `6 4 47722 261 0 582 1952 114 265 33460`,
  chain end 84446, N 38033. `Y11S2/custom_early_plant` 11 blocks `6 47144 90 221 1952 364 31350 24 0 59 20`,
  chain end 81318, N 12565. `Y9S1/custom_1` 8 blocks `43982 6 254 605 214 59 0 214081`, chain end 259265,
  N 44364.
- Block order is not channel order. A consumer finds its block by a strict parse with its own grammar.
- Today's walker models a channel as a 45-byte header that begins at the trailer's N (chain end + 4). That
  model stays; `Layout.Prelude` therefore stays "chain end + 4" and `UnplacedBytes` keeps counting it.
- Channel names: Entity `0xE3C4A520`, Sound `0xD354FE63`, FX `0x3D6AEEF5`, HUD `0x0BDD8FA9`, Controller
  `0x35C4A4AC`, Decal `0x6F97875F`, Marker `0xC1C2B926`, Timeline `0x832DE4EE`, World `0x1C78F6E3`,
  CameraEffect `0xF43A4E01`, Deferred `0x67425EBE`. `Channel.ID[:4]` little-endian is the kind. Our "TLV"
  channel is HUD; our "movement" channel is Entity.

### 4.2 Controller channel entry (verified on Y11S2 9838928 and Y11S3)

```
entry   = [n u8] n × element                 must end exactly at the payload end
element = [account u64][flags u16]           flags & 0xC000 must be 0
          1 byte for each set bit of 0x0008 0x0010 0x0020 0x0040 0x0080, in that order
          8 bytes if 0x0100   (entity the player observes)
          8 bytes if 0x1000
          8 bytes if 0x0200
          8 bytes if 0x0400   → character entity handle
          8 bytes if 0x0800   (account being spectated)
          [cnt u32] cnt × 9 bytes if 0x2000
```

`account` equals `Header.Players[i].ID`. Defenders get their character in the Controller prelude block;
attackers get it in the stream when the action phase spawns them.

### 4.3 Ban view model (HUD tokens)

`Team0Bans` `0x234C1E56` and `Team1Bans` `0x1E2C37E6` are reference arrays (index 0..2) to slot objects.
A slot has `BanState` `0xB5D53960` (0 empty, 3 used), `ResultType` `0xAADC3D32` (1 operator banned, 2 used
with no operator) and a reference `0x2ED0C5D7` to an operator object with `IsAttacker` `0x4A6A6FB3` (u8) and
`OperatorPortraitSmall` `0x79A41321` (u64, the header `rolePortrait` id space). The data is in the HUD
prelude block in most rounds and re-sent in the stream (ticks 2–55) in others; the latest write wins.

### 4.4 Reinforcement placer

After a pool-counter decrement at tick t (field `67DE20F8`, read today by `reinforceTracker`), an Entity
channel entity that was never seen before gets its first record 5–60 ticks later, and within 400 ticks of
that first record one of its records contains a player's 8-byte account id. The probe took the first id
it found and did not record the entity's class; 60–108 entities per round carry some account id, so
section 04 must pin the class of reinforcement entities before anything is written to the output.

### 4.5 Timeline channel entry

Every non-empty entry is the whole list so far (cumulative): take the union, keyed by
(kind, tick, actor, target, action). `seat = [account u64][image u64][side u32]`, side ≤ 16.

```
tagged form (Y11S3):   [n u32] n × ( [kind u8][tick u32] body )
  kind 1 kill, 2 team kill:  [weapon u64][source u64][actor seat][target seat][headshot u8 ≤ 1]
  kind 3 suicide:            [weapon u64][source u64][target seat]
  kind 5 down, 7 revive:     [source u64][actor seat][target seat]
  kind 9 phase:              [raw u32]
  kind 10 defuser:           [actor seat][action u8]
five-list form (Y11S2 9838928):
  [n u32] n × ( [tick u32][kind u32][actor seat][target seat][weapon u64][source u64][headshot u8] )   kills; kind 3 = team kill
  [n u32] n × ( [tick u32][actor seat][target seat][source u64] )                                      downs
  [n u32] n × ( same )                                                                                 revives
  [n u32] n × ( [tick u32][raw u32] )                                                                  phases
  [n u32] n × ( [tick u32][action u32][source u64][actor seat] )                                       defuser
```

Observed: phase raw 3 once per round, 2–3 ticks before the action phase starts. Defuser action 1 at a plant
start, action 2 at a plant completion. A kill's tick is 1–8 ticks before the tick we give the kill today
(median 3, maximum 80).

### 4.6 World channel entry

`[mask u8]`, mask in 1..7; `[duration u32 ms]` if mask&1; `[round u8]` if mask&2; `[phase u16]` if mask&4.
Phase `0x0004` prep (45,000 ms), `0x0008` action (180,000 ms), `0x0010` round end (3,000 ms).

### 4.7 Frame time table (file prefix, before the compressed frames)

```
"dissect\0" [version u32] [label str] [firstFrame u32] [lastFrame u32]
[pairs u64] pairs × ([key str][value str])       str = [len u64][bytes]
[opaque u64] [count u32] count × ([frame u32][seconds f64])
```

Verified for version 8 only: `count == lastFrame − firstFrame + 1`, frames consecutive, seconds
non-decreasing. A frame is a tick.

### 4.8 Entity transform (reference only, **not verified by us**)

Their document: an Entity update body starts `[M u8]`; if `M&0x80` a transform follows:
`[S u8]`, `S&1` → `X Y Z f32` + `u32 0`, `S&2` → quaternion `4 × f32`, `S&4` → `u8`, `S&8` → `u16`,
`S&0x10` → an attachment list they do not decode. Section 07 must establish this on our files first.

## 5. Architecture (normative interfaces; section 01 builds them)

### 5.1 `dissect/wire` (bytes only, no game meaning, never imports `dissect`)

```go
// prelude.go
type PreludeBlock struct{ Start, End int } // payload bounds in the buffer
type Prelude struct {
	Blocks   []PreludeBlock
	End      int    // offset just past the last block; the trailer starts here
	LastTick uint32
}
func ParsePrelude(b []byte) (Prelude, bool)
func (p Prelude) Payload(b []byte, i int) []byte

// channels.go
func ChannelName(id [8]byte) string // "HUD", "Entity", ...; "" when unknown
func (l Layout) Channel(name string) (Channel, bool)

// tlv.go
func DecodePreludeTLV(b []byte, p Prelude, emit func(Token) error) (block int, st TLVStats, ok bool)
```

`Layout` gains `PreludeBlocks []PreludeBlock`. `Walk` starts its channel search at `Prelude.End + 4` when
`ParsePrelude` succeeds and falls back to today's search when it does not.

### 5.2 `dissect`: one wire pass per round; trackers register themselves

```go
// wirepass.go
type wirePass struct {
	r          *Reader
	layout     wire.Layout
	prelude    wire.Prelude
	hasPrelude bool
	clock      *msClock                // complete when finish runs
	reinf      *reinforceTracker       // complete before the Entity pass starts
	characters map[wire.Handle]int     // character entity → index in Header.Players; set by section 03
	tl         *Timeline               // nil unless the timeline was enabled and built
}
type wireTracker interface {
	hud(tick uint32, prelude bool, t wire.Token) // prelude block first (tick 0), then the stream in buffer order
	finish(p *wirePass)                          // after all passes; may set fields on p.r and p.tl
}
type entityTracker interface { // optional
	wireTracker
	entity(tick uint32, rec wire.Record)
}
func registerWireTracker(order int, timelineOnly bool, make func(p *wirePass) wireTracker)
func (r *Reader) wireLayout() (wire.Layout, wire.Prelude, bool) // cached; usable in Read until the buffer is released
```

- `Read` runs the pass once, after the listeners and the end-of-round work, when the round is not a
  partial read, `CodeVersion >= Y10S4`, the layout walks and at least one registered tracker is active.
  A `timelineOnly` tracker is active only when the timeline is enabled and its existing gates pass.
- Order of work: HUD prelude tokens, HUD stream, then the Entity stream (only if an active tracker
  implements `entityTracker`), then the sidecar is assembled, then `finish` in ascending `order`.
- The pass never fails a round. If anything in it fails, wire facts are absent and the rest is unchanged.
- Orders: 10 clock and graph, 20 reinforcement counter (existing, moved in by 01), 30 bans (02),
  40 characters (03), 50 reinforcement placer (04), 60 time base (06), 70 positions (07). A section adds its
  tracker in its own file with `func init() { registerWireTracker(...) }`.
- Section 05 is not a tracker. It reads the Timeline channel through `r.wireLayout()` before
  `resolveHealthEvents`, because it changes how existing events are attributed.

### 5.3 `cmd/dissect-lab`

Commands register themselves from `init()` in `cmd_<name>.go` with
`func register(name string, fn func(*lab, []string) error)`. `main.go` holds no command list.

## 6. Output contract (section 01 declares the fields; later sections fill them)

### 6.1 Round JSON (`RoundOutput`)

```jsonc
"bans": [
  { "teamIndex": 0,          // header team that made the ban
    "side": "Defense",       // side of the banned operator: the side teamIndex is not playing this round
    "slot": 0,               // 0..2, position in that team's list
    "operator": { "name": "Kapkan", "id": 92270641980 },  // as players[].operator; omitted when the portrait is unknown
    "portraitID": 27880706822 }
]
```

Key absent: no ban view model in the replay, or the wire pass did not run. `[]`: the view model is there and
no operator is banned. A slot used without an operator is not listed. The list is what is in force in that
round; a consumer takes the first round a ban appears in as its activation round.

Section 05 changes values, not keys: the `username` of a `DBNO` and of a `Revive` event comes from the
Timeline channel when it names one.

### 6.2 Timeline sidecar (`Timeline`), every new key `omitempty`

```jsonc
"entities": [ { "id": "<16 hex>", "kind": "character", "owner": "<username>", "class": "", "status": "observed" } ],
"reinforcements": { "events": [ { "kind": "start", "player": "<username>", "playerStatus": "observed", "object": "<16 hex>" } ] },
"clock": { "end": { "tick": 37448, "timeSeconds": 193.1 }, "ticksPerSecond": 194.1,
           "phases": [ { "timeSeconds": 0.0 } ] },
"events": [ { "timeSeconds": 0.0 } ],            // also on reinforcements.events[]
"positions": { "sampleHz": 2, "samples": [ { "tick": 0, "timeSeconds": 0.0, "entity": "<16 hex>", "x": 0.0, "y": 0.0, "z": 0.0, "yaw": 0.0 } ] }
```

`timeSeconds` is seconds since the first frame of the recording, from the frame time table.

## 7. Sections, waves and file ownership

| # | Section | Wave | Depends on | Repo | State of the evidence |
|---|---|---|---|---|---|
| 01 | Wire foundation: prelude, channel names, wire pass, lab registry | 1 | — | r6-dissect | measured |
| 02 | Operator bans | 2 | 01 | r6-dissect | measured |
| 03 | Characters (controller link) | 2 | 01 | r6-dissect | measured |
| 04 | Reinforcement placer | 2 | 01 | r6-dissect | measured; the maintainer's viewer check decides the output |
| 05 | Down and revive attribution from the Timeline channel | 2 | 01 | r6-dissect | measured |
| 06 | Time base: frame time table and round end | 2 | 01 | r6-dissect | measured |
| 07 | Positions | 3 | 03, 06 | r6-dissect | research: gate first |
| 08 | the downstream stats application: bans from the replay | 3 | 02 landed and vendored | the downstream stats application | — |

Wave 2 sections run in parallel. Files each section may touch:

| Section | Creates | Edits |
|---|---|---|
| 01 | `wire/prelude.go`, `wire/channels.go`, `dissect/wirepass.go`, `cmd/dissect-lab/registry.go`, `THIRD_PARTY_NOTICES.md`, tests | `wire/container.go`, `wire/tlv.go`, `dissect/timeline.go`, `dissect/round_output.go`, `dissect/reader.go`, `dissect/reinforce.go`, `cmd/dissect-lab/main.go`, `cmd/dissect-lab/commands.go`, `README.md`, `docs/wire-coverage.md` |
| 02 | `dissect/bans.go`, `dissect/operator_portraits.go`, `cmd/dissect-lab/cmd_bans.go`, tests | fixture goldens (`bans` key), `README.md` (new "Bans" section) |
| 03 | `wire/controller.go`, `dissect/characters.go`, `cmd/dissect-lab/cmd_controller.go`, tests | `README.md` (one Timeline bullet) |
| 04 | `dissect/reinforce_placer.go`, `cmd/dissect-lab/cmd_placer.go`, tests | `README.md` (one Timeline bullet) |
| 05 | `wire/timelinechan.go`, `dissect/chanevents.go`, `cmd/dissect-lab/cmd_chanevents.go`, tests | `dissect/reader.go` (one call in `Read`), `dissect/health.go`, fixture goldens, `README.md` (feedback table rows) |
| 06 | `dissect/frametable.go`, `wire/world.go`, `dissect/timebase.go`, `cmd/dissect-lab/cmd_timebase.go`, tests | `dissect/reader.go` (`readChunkedData` only), `README.md` (one Timeline bullet) |
| 07 | `wire/transform.go`, `dissect/positions.go`, `cmd/dissect-lab/cmd_positions.go`, tests | `README.md` (one Timeline bullet) |

Rules for whoever merges: sections 02–07 never edit `timeline.go`, `round_output.go`, `wirepass.go` or
`cmd/dissect-lab/main.go`. Sections 05 and 06 both edit `reader.go`, in different functions. README bullets
from different sections conflict textually: keep all of them, in section order. When two sections changed
the same golden, regenerate it on the merged tree (`go test ./dissect/test -run TestReader -update`) and
check the diff holds only the keys those sections own.

## 8. Test data and acceptance

- Committed fixtures: `dissect/test/data/replays/valid/{Y8S1,Y8S2,Y9S1,Y11S2,Y11S3}`. Every section's unit
  and golden tests run on these in `go test ./...`.
- Uncommitted rounds come through the existing variables `R6_DISSECT_REPLAY_DIRS` (rounds) and
  `R6_DISSECT_CORPUS` (matches, including the 46-round Y11S1 fork corpus). Tests that need them skip when
  the variable is unset. The figures in section 2 are the floor a section must reproduce on the
  maintainer's 42 rounds.
- No section commits a replay that is not already in the repository.
- Issues, PRs and committed files name players as P1…P10 with their operator, never by username.
- Before a PR: the rec-port local gates in the run log.

## 9. Out of scope

Their deduced columns (damage cause, shooter, gadget destroyer); weapon, gadget and map name catalogs; their
hash-name table as shipped data; sounds, effects, decals, markers; shots and bullet rays; ammo and
inventory; player actions; layouts before Y10S4; replacing the classic listeners; removing `DBNO` events
the Timeline channel does not list (7 on our files, each at the tick of a kill by the same attacker: needs
a viewer check first).

Found on the way, not part of this port: `buildTimeline` rejects builds below 9838928, which is a late
Y11S2 build, so earlier Y11S2 builds get no sidecar.
