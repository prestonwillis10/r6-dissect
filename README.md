# r6-dissect
[![](https://discordapp.com/api/guilds/936737628756271114/widget.png?style=shield)](https://discord.gg/XdEXWQZZAa)
[![Go Reference](https://pkg.go.dev/badge/github.com/redraskal/r6-dissect.svg)](https://pkg.go.dev/github.com/redraskal/r6-dissect)

Match Replay API/CLI for Rainbow Six: Siege's Dissect (.rec) format.

Supports replays from **Y7S1 through Y11S2** (and counting).

Download the latest version here: https://github.com/redraskal/r6-dissect/releases

## Features
- **Match Info** — Game version, map, gamemode, match type, teams, players, operators
- **Match Feedback** — Kills, teamkills, headshots, DBNOs (downs) and revives (Y10S4+), objective locates, defuser plants/disables, BattlEye bans, DCs
- **Operator Bans** — The operators each team banned, per round (Y10S4+ replays that have a ban phase, checked on Y11S2 to Y11S4)
- **Round Timeline** — Every event has a round phase and a monotonic time since the action phase started
- **Scoreboard** — Per-player kills, assists, deaths, and scores with kill/death reconciliation
- **Output Formats** — JSON or Excel (.xlsx)

### See roadmap at https://github.com/users/redraskal/projects/1.

## CLI Usage
Print a match overview by specifying a match folder or .rec file:
```bash
r6-dissect --info Match-2026-03-26_21-19-17-21932
# or
r6-dissect --info Match-2026-03-26_21-19-17-21932-R01.rec
```
Export round stats to a JSON file:
```bash
r6-dissect Match-2026-03-26_21-19-17-21932-R01.rec -o round.json
```
Example output (abbreviated):
```json
{
  "gameVersion": "Y11S1_Alpha03",
  "codeVersion": 9578674,
  "timestamp": "2026-03-25T23:16:52Z",
  "matchType": { "name": "Ranked", "id": 2 },
  "map": { "name": "KafeDostoyevskyY10", "id": 413845419788 },
  "gamemode": { "name": "Bomb", "id": 327933806 },
  "teams": [
    { "name": "YOUR TEAM", "score": 1, "won": true, "winCondition": "KilledOpponents", "role": "Attack" },
    { "name": "OPPONENTS", "score": 0, "won": false, "role": "Defense" }
  ],
  "players": [
    {
      "id": 1830934665040226621,
      "username": "IanFiftyForty",
      "teamIndex": 0,
      "operator": { "name": "Oryx", "id": 104189664155 },
      "loadout": { "primary": 53995319912, "secondary": 127174503972, "gadget": 127363389074, "ability": 201523838476 }
    }
  ],
  "matchFeedback": [
    {
      "type": { "name": "Kill", "id": 0 },
      "username": "ReithYT",
      "target": "Ambatakum.",
      "headshot": false,
      "time": "1:51",
      "timeInSeconds": 111,
      "phase": "Action",
      "elapsedSeconds": 68
    }
  ]
}
```
`timestamp` is UTC when the replay carries a usable start time (Y11S3 and later). Otherwise, it preserves the recorder's local time and `timestampLocal` is `true`.

`matchFeedback` is always an array: `[]` for a round with no events.

Loadouts (Y8S1+) are the game's asset IDs for the primary/secondary weapon, secondary gadget and operator ability at the end of the preparation phase. IDs are stable across seasons and shared by operators who can equip the item. `loadoutNames` gives each slot's name from `dissect/data/items.tsv`, a table copied from r6-rec-reverse (MIT). A replay carries IDs, not names, so the names are trusted as data and cannot be checked against the game. A slot whose ID is absent from the table has no name.

On Y9S4+ replays, a round whose replay holds no result (neither header score moved: the round was abandoned or remade, or the recording ended first) has `"won": false` on both teams and no `winCondition`, and credits no 1vX.

Export the entire match:
```bash
r6-dissect Match-2026-03-26_21-19-17-21932 -o match.json
```
A round file that cannot be read (empty, unreadable, or cut inside a zstd frame) is skipped: the match JSON lists it under `skippedRounds` (`file`, `index` = its 0-based position in the folder, `error`), stderr gets a `round skipped` line, and the CLI still exits 0. If no round file in the folder can be read, it exits 1. A file cut exactly at a zstd frame boundary is not detected: it reads as a shorter round, with no warning.

Export an Excel spreadsheet:
```bash
r6-dissect Match-2026-03-26_21-19-17-21932 -o match.xlsx
```
Output JSON to stdout:
```bash
# entire match
r6-dissect Match-2026-03-26_21-19-17-21932
# single round
r6-dissect Match-2026-03-26_21-19-17-21932-R01.rec
```

See example outputs in [/examples](https://github.com/redraskal/r6-dissect/tree/main/examples).

### Player fields
| Field | Description |
|---|---|
| `spawn` | The attacker spawn location. For defenders, this is the defended site. For attackers, a full read on Y11S2 build 9838928 and later reports the vote at action start. Earlier builds and partial reads report the first vote. |
| `operator` | `name` and `id`. An operator ID newer than this build's operator table gets its `name` from the header `roleName` (for example `SOLID SNAKE` becomes `SolidSnake`); the `id` is unchanged. An `OperatorSwap` event to such an ID is named the same way when it is that player's final operator. |
| `startingRoom` | The room a defender was in when the round started (Y9S1–Y11S2; Y11S3 replays no longer contain per-player room names). |

### Team fields
| Field | Description |
|---|---|
| `resultCode` | Y11S2+. The game's own round result code for the team, raw, read from the HUD. Seen on our Y11S2 to Y11S4 rounds: 2 on every losing team; 3 on wins by elimination, by either side; 4 on wins in a round where the plant counted, by either side (attackers by elimination after the plant, and on Y11S4 defenders by disabling the defuser); 5 on defender wins at the end of the clock, one of which the header gives as `KilledOpponents` (its last kill at 0:00). One attacker win by elimination has code 3 with a plant in the feed that finished after the round was decided. A code does not map one to one onto the winner's `role` or `winCondition`. Read it alongside both values. No round we hold ends in a detonation; other values may exist. It is the last value the round's own recording writes for the team; the values in the prelude are earlier rounds' results and are ignored. If the round writes two different values for a team, the last is kept and a `hudStats` warning is added. Absent before Y11S2, for a team with no such write in the round, and on both teams when the HUD binds no player (no header player is matched to a HUD player object). A round with no action phase still has the codes. |

### Stats fields
| Field | Description |
|---|---|
| `damageTaken` | Y10S4+, on round and match `stats[]`. HP the player lost that round from any source (enemies, self, falls, teammates, Rook armor HP), read from the player's health component. Boost-health decay (Finka) is not counted, revives and armor are not subtracted, and overkill is not visible (clamped at the player's remaining HP). A match row sums only the rounds in which that player has health records, so a match total can be a partial sum: the match-level `stats[]` row's `rounds` counts every round the player appears in, and no field says how many of them the `damageTaken` sum covers, but that count can be read from `rounds[].stats[]`, where a player's row carries `damageTaken` only in those rounds. Absent before Y10S4 and in rounds without health data. Not checked against replays with other heal sources (Doc's stim pistol, Thunderbird's Kóna station), Skopos body swaps, or disconnects and reconnects; treat the value as unvalidated for such rounds. |
| `hud` | Y11S2+, round `stats[]`. What the player's HUD counted: shots per slot (`shotsPrimary`, `shotsSecondary`, `shotsAbility`, summed in `shotsFired`; a shot is a fall of 1 to 5 rounds in a magazine count between two consecutive writes in the round, the first write being only a baseline; a larger fall is not counted, and neither is a fall in a tick in which the count also rises or the magazine size is written, which is a reset or a weapon swap), `reloads`, secondary gadgets (`gadgetsUsed`) and ability charges (`abilityUses`) used in the action phase, and `hitsTaken`. A hit is a damage pulse, with no amount or source. Health above `maxHealth` (over-heal) can decay without a damage pulse, so `health.samples` can show a fall while `hitsTaken` stays unchanged. A row exists for each header player matched to a HUD player object, so a player the HUD does not match has none. No player has a row before Y11S2, when the HUD binds no player, or when the round has no action phase. |

### Match feedback fields
| Field | Description |
|---|---|
| `time` / `timeInSeconds` | The in-game timer when the event happened. The timer restarts its countdown in every phase, so after a plant it shows the defuser timer, and after the action timer runs out without a plant it shows the end-of-round countdown. When a round ends early it reads 0:00 for the events that end the round. |
| `phase` | `Prep`, `Action` or `PostPlant` (after the defuser was planted). Rounds without a plant have no `PostPlant` events. |
| `elapsedSeconds` | Seconds since the action phase started. Always increases during a round; negative during the preparation phase. Use this to order or compare events. |
| `teamKill` | The kill was a teamkill. Teamkills count as a death for the victim but not as a kill. On a `DBNO`, the player in `username` is on the downed player's team. A player who downs themself is not a teamkill: such a `DBNO` has `username` equal to `target` and no `teamKill`. |
| `weaponID` | Kill events. The asset ID of the item that made the kill, read from the kill packet: the same IDs as a player's `loadout` fields. It can be another player's deployed gadget. Omitted when the kill packet has no weapon field. |
| `weaponSlot` | Kill events. `primary`, `secondary`, `gadget` or `ability`: the slot `weaponID` has in the loadout of the player the kill packet names. On Y10S4+ that player can differ from `username`, which can be corrected from the scoreboard to the player who downed the target. Omitted when the ID is in none of that player's slots. |
| `weaponName` | Kill events. The name of `weaponID` from the same table. Omitted when the ID is absent from the table. |
| `DBNO` events | Y10S4+. `target` is the downed player. `username` is the player who downed `target`: read from the replay's Timeline channel when it has one (checked on Y11S2 and Y11S3, with 117 paired channel downs naming header players on the Y11S4 timelines measured), otherwise the player the kill feed credits with the kill; empty when neither names one. |
| `Revive` events | Y10S4+. `target` is the revived player. `username` is the reviver, from the Timeline channel when present, otherwise the teammate with a matching +50 score; a self-revive names the player as their own reviver. |

On Y10S4+ replays, the defuser planter/disabler is read from the defuser packets; if that player cannot be resolved, they are inferred from the +100 score bonus or the last player alive. A `DefuserDisableComplete` is added when defense wins a round after a plant without one being recorded. On Y10S4+ replays, the killer of a kill can be corrected from the scoreboard when the kill feed and the scoreboard disagree. Downs and revives are read from each player's health state; the reviver is inferred from the +50 score bonus of a teammate within 3 seconds of the revive. When the replay's Timeline channel lists a down or a revive, the player it names replaces the inferred one; if any entry of that channel cannot be read, the round keeps the inferred names throughout.

### Bans
Round JSON, Y10S4+. `bans` lists the operators banned in the round, read from the ban panel data the replay carries:

```jsonc
"bans": [
  { "teamIndex": 0,          // header team that made the ban
    "side": "Defense",       // side of the banned operator: the side teamIndex is not playing this round
    "slot": 0,               // 0..2, position in that team's list
    "operator": { "name": "Kapkan", "id": 92270641980 },  // as players[].operator; omitted when the portrait is unknown
    "portraitID": 27880706822 }
]
```

- The key is absent when the replay has no ban phase data (older seasons, modes without bans) or the wire pass did not run. `[]` means the ban phase data is there and no operator is banned, for example when every ban slot ran out of time without a pick.
- A team's list is what the in-game ban panel shows for that round; the first round a ban appears in is the round it took effect.
- The replay stores the two lists from the recording player's point of view: the first is the recording player's team and the second the other team. When the recording player is not among the players (a spectator recording), the first list is header team 0. `teamIndex` is the header team either way. The entries follow the replay's list order.
- `portraitID` is the id space of `players[].rolePortrait`. A ban whose portrait is absent from the table omits `operator` and adds a `bans` warning with the ID. Osa and Jackal are among the operators whose portraits are missing.
- A team's bans are operators of the side it is not playing. A replay where that does not hold once each list is attached to its team keeps the bans as read and gets one `bans` warning.
- Checked on custom games of Y11S2 (build 9838928), Y11S3 (builds 9950954 and 10010432) and Y11S4 (build 10050079) only: the committed fixtures and 121 local rounds from 13 matches, in which the ban data was read in 121 and an operator was named in 119. The recording player was on header team 0 in 8 of those matches, on header team 1 in 3 and a spectator in 2; no match recorded from both teams has been checked. This check covered custom-game recordings from Y11S2 through Y11S4.

### Round warnings
A round can carry `warnings` when a part of the replay could not be read, for example because a newer game build moved a marker the parser looks for. The packet that failed is skipped and the rest of the round is still read; each entry says what may be missing: `listener` (the parser function), `pattern` (the bytes it looks for), `error`, `count` (how many packets failed that way) and `firstOffset` (where the first failing match starts in the decompressed round). The key is absent when nothing failed.

A `readPlayer` warning means a player record was lost. That player can be missing from `players` and `stats`, and events about them can be missing, left without a `username`, or credited to another player by one of the parser's fallbacks. For example:
- On Y10S4+, a plant or disable whose player cannot be resolved can be credited to the only player still alive on the acting team, or to an acting-team player whose score then rises by exactly 100 (the plant/disable bonus).
- A kill whose target is the lost player is never moved by the scoreboard correction, so it keeps the kill feed's credit.
- In a round without scoreboard entity links, scoreboard values (score, kills, assists) are paired with players in the order the player records were read, so a player read after a lost record can get another player's values.

## Timeline

`--timeline <dir>` writes one sidecar per round next to the normal output. Warnings from timeline processing and `timelineError` can appear in the round or match JSON.

```bash
r6-dissect --timeline out/ Match-2026-10-18_18-19-54-14012 -o match.json
# out/Match-2026-10-18_18-19-54-14012-R01.timeline.json, one per round file
```

The sidecar is named after the `.rec` file without its extension plus `.timeline.json`, and `<dir>` is created if missing. It is compact JSON. Excel output ignores the flag.

```jsonc
{
  "version": 1,
  "clock": { "tickFirst": 7, "tickLast": 47357,
             "phases": [{ "phase": "Prep", "tick": 44, "roundClockMs": 44832 }] },
  "entities": [{ "id": "<16 hex>", "kind": "player" | "pawn" | "character", "owner": "<username>", "class": "<8 hex or empty>", "status": "observed" }],
  "events": [{ "seq": 0, "tick": 25743, "elapsedMs": 73379, "roundClockMs": 106538, "phase": "Action",
               "type": { "name": "Kill", "id": 0 }, "actor": "...", "target": "...",
               "data": { "headshot": true }, "status": "observed" }],
  "coverage": { "unplacedFraction": 0, "tlvErrors": 0, "tlvTokens": 0, "movementRecords": 0, "movementBadFraction": 0 }
}
```

- `events` has one entry per `matchFeedback` entry, in the same order, with the same `type`, `actor`/`target` and `phase`. `seq` is the index into `matchFeedback`.
- `tick` is the replay tick of the packet the event was read from. `elapsedMs` is the time since the action phase began (negative during prep), from the millisecond round clock; `elapsedSeconds` in the round JSON is unchanged.
- `status` is `observed` for events read from a packet and `derived` for events the reader inferred, such as a defuser disable at round end or a defuser actor resolved from the score bonus. A derived event at round end takes the last tick.
- `phases` lists the clock phases (`Prep`, `Action`, `PostPlant`) with the tick and clock value where each starts.
- `entities` lists the player objects and the defuser pawns that resolve to a player (`owner`).
- `entities` of kind `character` are the world entities players control, linked to the player by the Controller channel. The link covered every header player in all 71 measured rounds of Y11S4 build 10050079 and was also checked on Y11S2 and Y11S3. A round of Y11S2 or later with non-empty Controller entries and an unrecognised layout carries a warning. They are not the `pawn` entities, which are HUD objects of the defuser view. A player can own more than one `character` entity in a round: in the original 42-round sample this happened only to players on Skopos (5 of 9 such player-rounds), whose Controller entries switch the player between two handles, and both entities have Entity channel records from the first tick of the round. The character link is used for these entities, `positions`, `watching`, lookup room and floor changes, `effects.hits`, the character state fields on `Kill` events, spots, and `victim` on impacts.
- `reinforcements` (Y11S2+, omitted when the round has no single reinforcement counter) is the defending team's pool: `team` (header team index), `initial` (`initialStatus` `observed` from the round-start snapshot, or `assumed`), `remaining`, `used` (`initial − remaining`), `started` and `cancelled` (`started − cancelled == used`). Its `events` hold one entry per counter change, `kind` `start` or `cancel`, with `tick`, `elapsedMs`, `roundClockMs`, `phase`, `count`, `remaining` and the round-local `objects` whose state changed in that tick. The sidecar does not say who placed a reinforcement.
- `health.samples` (Y11S2+) is each player's health from the HUD: `health`, `maxHealth` and `state` (`alive`, `downed` or `dead`), one sample per player at the start of the action phase and one per later tick in which any of the three changed, with `tick`, `timeSeconds` and `player`. Prep-phase values are not sampled. A player's first `dead` sample can retain the last health shown by the HUD. This happened in 77 of 316 deaths on our 42 older rounds. Use `state` to identify a death.
- `timeSeconds` (on `events`, `clock.phases` and `reinforcements.events`) is the recording time of a tick, in seconds since the first frame, read from the replay's frame time table; it is omitted when the replay has no such table or the table does not cover the tick. Ticks are frames of the recording player's game, so the tick rate differs between recordings (between about 120 and 220 ticks per second on the Y11 files we measured); `clock.ticksPerSecond` is the round's average. `clock.end` (`tick`, and `timeSeconds` when the table covers it) is the tick the round was decided.
- `positions` samples each player character's position (metres, z up, the game's own axes) and yaw (degrees, counter-clockwise from +x) in half-second slots (`sampleHz`), until the player dies. The `entity` is a `character` entity. A slot has a sample only when the replay wrote a transform in it. Samples can pause while the character stands still. It needs two inputs: the frame time table, which turns ticks into recording time, and the Controller link from a player to their character. It is absent if either input is missing. It appeared in all 63 Y11S4 timelines in the Controller verification.
- `watching` lists each period a player looked through something other than their own character (a drone, a camera, or another player's Skopos body; the Controller channel does not say which), with each player's seconds in prep, in action while alive, and after death. Each of its `sessions` has `player`, `entity`, `startTick`, `endTick` (the round end, `clock.end` or else `clock.tickLast`, for a session still open then), `startSeconds`, `endSeconds`, `phase` and `afterDeath` (the session started after the player died). Its `totals` hold one entry per player in header order: `prepSeconds`, `actionSeconds` (`PostPlant` included), `afterDeathSeconds`, `sessions` and `devices` (distinct entities). It appeared in all 63 Y11S4 timelines measured. It is omitted when the channel's layout is not recognised, the channel has no prelude entry (or it is empty or does not parse), the round clock has no known phase, or the frame time table does not cover both the prelude entry's frame and the round end.
- `effects` is read from the FX channel and is omitted when an entry fails to parse. All 63 Y11S4 timelines measured had both `effects.events` and `effects.hits`. `effects.events`: known utility effects (`kind` `smoke`, `explosion`, `fire`, `reinforcement`; the labels are ours, not the game's) with place (`x`, `y`, `z` when `hasPosition`), start (`tick`), end (`endTick`) and `durationSeconds`, and the owner `entity` when the record names one. `effects.hits`: who was hit (`victim`, their character `entity`) and when, never who fired; absent when no blood effect hits a linked player's character (our Y11S2 rounds). A hit that starts after its victim's `Kill` tick carries `afterDeath: true`. Filter out flagged entries when counting hits on living players. A reinforcement `start` event's `object` is the wall, from the wall effect that begins within 200 ticks after it.
- `bombSite` lists the round's two active bomb entities (id, slot 1 or 2, position) and whether the replay marked the defuser planted. The slot is not A or B and carries no name. The planted flag comes from the bomb records. A plant event can still appear after the final bomb round update. All 63 Y11S4 timelines measured had `bombSite`.
- `rooms.changes`: each change of the room name the HUD shows for a player's body (`via: "body"`) and for the drone or camera they look through (`via: "device"`), as the game wrote it (`status: "observed"`). Y11S3 replays carry no names, so there are no observed changes there. `players[].startingRoom` is unchanged.
- `rooms.changes` with `status: "lookup"`, `rooms.floors` and `bombSite.site` come from tables in `dissect/data`; each file names its source. A `lookup` room change is the room of the cell a player's `positions` sample falls in (`via: "body"`, only in rounds whose HUD names no room); `rooms.floors` is each change of the floor (`B`, `1F` or `2F` in the shipped table) a player's samples are on; both stop at the player's death. `bombSite.site` is the round's site string, found from its two active bombs (`siteStatus: "lookup"`), and `bombSite.bombs[].room` the room of each bomb. Lookup room changes appeared in all 63 Y11S4 timelines measured, and floor changes appeared in 53. Only maps in the tables get these keys: on our rounds, Lair, Nighthaven Labs, Fortress and Clubhouse (room cells also cover Bank, Border, Chalet, Consulate, Kafe and Oregon). Heights above the highest listed level use that level’s label. The sidecar’s room-change `status` identifies the source for the rows printed by `dissect-lab rooms`.
- `Kill` events carry `hitZone`, `hitSide` and `damageClass` in `data` from the victim's character state (Y11S2 build 9838928, Y11S3): the sample where the death starts, or, when that sample has no hit, the last hit while alive from 1 s before the kill to 0.15 s after it. Hits on the body after the death are not read. Zones 1 and 17 are the head. `headshot` stays the kill feed's; on shotgun kills the two can differ. A kill has none of the three when the victim's character state was not read or does not show the death near the kill.
- `pings` lists player pings (`player`, position, `targetType`: the type of thing pinged) and spots (`victim`: whose character was marked; the spotter is not recorded). `impacts` lists every bullet and blood decal with its asset, place and the handle it landed on; `victim` is set only when that handle is a player's character. No record names a shooter, and blood decals sit on the world surface, not on the player hit. The parser reads both from the Marker and Decal channels, starting with the entry at the frame the channel opens and then reading the stream. Both keys appeared in all 63 Y11S4 timelines measured, with spots in 60 and impact victims in 63. The parser omits re-sent and cleared pings. Each key is omitted when the round has no such channel, its prelude entry is unavailable, or an entry does not have the layout we measured.

### timelineError

The timeline never fails a parse. When it cannot be built, for example on replays older than Y11S2, no sidecar is written and the round JSON (and the round entry in the match JSON) gains a `timelineError` with a `reason`. The CLI still exits 0 when the timeline cannot be built; only an output error (an unwritable sidecar directory, a failed write) fails the run. When decoder coverage voids the timeline (more than 0.5 % of the bytes left unplaced by the segmenter, or a TLV or movement decode failure), it also carries `coverage` with the sidecar's coverage fields. A listener that fails no longer stops the round read: it is listed in the round's `warnings`, and the timeline is still built; a replay older than Y11S2 whose layout walks gives `unsupported version …`. The sidecar directory must be writable; a failure to create it or to write a sidecar is an output error that fails the run like any other output error (it is not a parse failure). The field is only present when `--timeline` was given.

```json
"timelineError": { "reason": "no TLV channels (legacy or unsupported layout)" }
```

## Importing a .rec file
```go
package main

import (
	"log"
	"os"

	"github.com/redraskal/r6-dissect/dissect"
)

func main() {
	f, err := os.Open("Match-2026-03-26_21-19-17-21932-R01.rec")
	if err != nil {
		log.Fatal(err)
	}
	defer f.Close()
	r, err := dissect.NewReader(f)
	if err != nil {
		log.Fatal(err)
	}
	// Use r.ReadPartial() for faster reads with less data
	// dissect.Ok(err) returns true if the error only pertains to EOF (read was successful)
	if err := r.Read(); !dissect.Ok(err) {
		log.Fatal(err)
	}
	// r.Warnings lists listeners that failed; the rest of the round was read
	print(r.Header.GameVersion) // Y11S1_Alpha03
}
```

## Shared Library (FFI)
Each release includes `libr6dissect` for Linux and Windows, for use from other languages via FFI.
```c
char* dissect_read(char* path); // returns {"data": ...} or {"error": "..."} as JSON
void dissect_free(char* ptr);   // release the string returned by dissect_read
```
Example with Python's `ctypes`:
```python
import ctypes, json
lib = ctypes.CDLL("./libr6dissect-linux-amd64.so")
lib.dissect_read.restype = ctypes.c_void_p
lib.dissect_read.argtypes = [ctypes.c_char_p]
lib.dissect_free.argtypes = [ctypes.c_void_p]
ptr = lib.dissect_read(b"Match-2026-03-26_21-19-17-21932")
result = json.loads(ctypes.string_at(ptr))
lib.dissect_free(ptr)
```

## Research CLI (`dissect-lab`)
`dissect-lab` is a research tool for the `.rec` wire format. It opens one round file, decompresses it, and prints what the byte-level decoders in `dissect/wire` find, one JSON object per line. It is built from `cmd/dissect-lab` with `go run ./cmd/dissect-lab <command> <round.rec>`, is not part of releases, and does not change the per-round JSON.

| Command | Output |
|---|---|
| `segments <round.rec>` | One line per channel, one per unplaced gap, then a summary with `unplacedFraction`. |
| `tlv <round.rec> [--limit N]` | One line per TLV token with tick, offset, op, object, field and value or target. |
| `movement <round.rec> [--limit N] [--no-payload]` | One line per movement record with tick, entity, tag and payload hex. |
| `coverage <round.rec>` | A single line with layout, TLV and movement statistics. |
| `join <round.rec>` | One line per timeline event with seq, type, actor, target, tick, elapsed and round-clock milliseconds, phase and status. Fails on layouts the timeline cannot read. |
| `graph <round.rec>` | One line per ownership edge in tick order, with `ownerPlayer` set when the owner belongs to a player. Fails on layouts the timeline cannot read. |
| `refrule <round.rec>` | A single line measuring which object a value token after a reference op belongs to (see `docs/wire-coverage.md`, "Reference receiver rule"). |
| `reinforce <round.rec> [--markdown]` | One line per reinforcement counter change with candidate players. The flag prints a Markdown table. |
| `timebase <round.rec>` | A single line with container version, frame time table statistics, and decoded World entries. |
| `bans <round.rec>` | One line per ban slot of the HUD ban view model with team, slot, state, result, portrait, operator, side, banned and source (`"prelude"` or the tick). Prints nothing when the round has no ban view model. |
| `controller <round.rec> [--summary] [--characters]` | One line per change of an account's character handle with tick, player as P1…P10 when known, flags, and handle. `--summary` prints counts. `--characters` prints one line per character handle with its Entity channel records. |
| `hudstats <round.rec> [--samples]` | One line per player as P1…P10 with the round's `hud` counts, `largeDrops` (magazine falls over 5 that are not resets) and `resets` (falls, of any size, in a tick in which the count also rises or the magazine size is written), then a `teams` line with each team's `resultCode`. `--samples` prints the timeline's health samples instead. Fails on layouts the timeline cannot read. |
| `positions <round.rec> [--csv] [--summary]` | One line per sidecar position sample with tick, timeSeconds, player as P1…P10, entity, x, y, z and yaw. `--csv` prints the same as CSV with a header row. `--summary` prints counts of the Entity update records' transform prefix and checks of the samples. Fails on layouts the timeline cannot read. |
| `watching <round.rec> [--angles] [--spectated] [--summary]` | One line per session of the sidecar's `watching` key, player as P1…P10, with `seconds`. `--angles` prints one line per Controller element with view angles (yaw, pitch in radians, and the entity observed then); `--spectated` one per element with a spectated account (P1…P10 or `other`); `--summary` prints counts. Angles and the spectated account are not in the sidecar. |
| `fx <round.rec> [--summary] [--assets]` | One line per FX effect instance (prelude block first) with tick, asset, instance, owner, target and target player as P1…P10, position, end tick and duration. `--summary` prints counts beside the sidecar's effects, hits and wall pairs. `--assets` prints one line per asset with starts, ends and lifetime p10, p50, p90. |
| `lookups floors\|sites [--tsv] <rounds or match folders…>`, `lookups summary <round.rec>` | `floors` derives each map's floor levels from the rounds' position samples, `sites` each active bomb pair's site string; `--tsv` prints the rows of `dissect/data/floors.tsv` or `sites.tsv`. `summary` prints one line: what the tables hold for the round's map (`rooms`, `floorLevels`, `siteKeys`) and the sidecar's `site`, `lookupRooms` and `floorChanges`. |
| `pawnstate <round.rec> [--kills] [--summary]` | One line per change of a character's stance, lean, aim or locomotion with tick, timeSeconds, player as P1…P10, character, schema, stance, lean, aim, aimBlend, locomotion and gait. `--kills` prints one line per `Kill` event with the victim, the anchor tick, `method` (`death` or `latched`, `none` when no hit was read), zone, side, class and the feed's headshot, read again from the bytes. `--summary` prints counts of the character state blocks and of dead and downed onsets. |
| `marker <round.rec> [--summary]` | One line per Marker record and per decal with `channel`, `tick`, `baseline` (from the channel's prelude block), the raw fields, and `player`/`victim` as P1…P10. `--summary` prints one line per channel with `entries`, `parsed`, `records`, `unique`, `baselineParsed` and `shuffledParsed` (a shuffled-bytes control). |

Channels are named from their header id (`HUD`, `Entity`, `Timeline`, ...; `name` in `segments` and `coverage`), and the walk starts right after the block chain at the start of the buffer (the prelude); both are described in `docs/wire-coverage.md`.

Exit codes are 0 on success, 2 on a usage error and 1 on a runtime error. A failed run prints one line to stderr and nothing to stdout.

The byte grammar is documented in `docs/research/2026-10-19-rec-format-findings.md`; measured decoder coverage on the fixtures is in `docs/wire-coverage.md`.

## Updating Operator Data
When new operators are added to the game, regenerate the operator roles mapping:
```bash
go generate ./dissect/...
```
This scrapes the current operator list from Ubisoft's website and updates `dissect/operator_roles.go`.

The tests comparing our operators with Ubisoft's website only run when `R6_DISSECT_NETWORK_TESTS=1` is set, and weekly in the Operators workflow.

## Tests
Each `.rec` file in `dissect/test/data/replays/valid` is parsed and compared with the `.rec.json` file next to it. After an intended change in output, regenerate them with:
```bash
go test ./dissect/test -run TestReader_Read -update
```
Whole matches that are too large to commit can be checked with `TestAcceptance_Replays` (event order, downs and revives, phases, gmSettings):
```bash
R6_DISSECT_REPLAY_DIRS=/path/to/Match-A:/path/to/Match-B go test ./dissect/test -run TestAcceptance -v
```

### Acceptance on real replays
Two opt-in checks run on replays that are not committed and are skipped when their variable is unset, which is how CI runs them. `R6_DISSECT_CORPUS` is a directory of match folders for the match-level `TestAcceptance_Matches`. `R6_DISSECT_REPLAY_DIRS` is for the round-level `TestAcceptance_Replays`. See [scripts/corpus/README.md](scripts/corpus/README.md) for building the Y11S1 fork corpus.

## Contributing
Contributions are welcome. See [CONTRIBUTING.md](CONTRIBUTING.md) for how pull requests are reviewed and merged.

#
I would like to thank [stnokott](https://github.com/stnokott) for their work on r6-dissect, along with [draguve](https://github.com/draguve) & other contributors at [draguve/R6-Replays](https://github.com/draguve/R6-Replays) for their additional reverse engineering work.
