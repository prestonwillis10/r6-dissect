# Every field of the r6-dissect round and match JSON

The tables below list each field of the round, match and timeline JSON with its type and meaning; they are generated from the JSON Schemas in [`schema/`](schema/) by `go generate ./schema/`, so edit the schema sources in `schema/src/`, not this page.

## Round

The output of `r6-dissect <round>.rec`, and each entry of the match output's `rounds`. Schema: [`round.schema.json`](schema/round.schema.json).

<!-- BEGIN GENERATED: round -->
### round (top level)

The JSON r6-dissect writes for one round (`r6-dissect <round>.rec`). The schema is open: a newer parser can add properties.

One round. The CLI single-round output, each entry of the match output's `rounds` and the shared library's single-round export all use this shape (`RoundOutput` in `dissect/round_output.go`). The replay header fields come first, then the events, the per-player stats and the optional `timelineError` and `warnings`.

| Field | Type | Description |
|---|---|---|
| `gameVersion` | string | The game version from the replay header (`version`), for example `Y8S1` or `Y11S3_Alpha04` in the tested fixtures. |
| `codeVersion` | integer | The game build number from the replay header (`code`). The parser gates its decoding on it: the season builds are the constants in `dissect/version.go`, for example Y9S4 = 8673114, Y10S4 = 9394857 and Y11S2 = 9838928. Where this schema says "Y10S4+", it means a `codeVersion` of at least that season's build. |
| `timestamp` | string | When the round was recorded: the replay header's `datetime`, read without a time zone and written in RFC 3339 form with `Z`. Whether the game records UTC or local time is not established. |
| `matchType` | [object](#roundmatchtype) | The match type, as `name` and `id`. Known names: CustomGameLocal, CustomGameOnline, QuickMatch, Ranked, Standard, Unranked. An id missing from the parser's table is named `MatchType(<id>)`. Seen in the tested fixtures: `QuickMatch` and `Ranked` (Y8S1), `Ranked` and `Standard` (Y8S2), `CustomGameOnline` (Y9S1, Y11S2, Y11S3). |
| `map` | [object](#roundmatchtype) | The map, as `name` and `id`. Known names: Bank, BankY10, BartlettU, Border, BorderY10, CalypsoCasino, Chalet, ChaletY10, ClubHouse, ClubHouseY10, Coastline, CoastlineY10, Consulate, ConsulateY10, ConsulateY7, EmeraldPlains, Favela, Fortress, FortressY10, HerefordBase, House, KafeDostoyevsky, KafeDostoyevskyY10, Kanal, Lair, LairY10, NighthavenLabs, NighthavenLabsY10, Oregon, Outback, PresidentialPlane, Skyscraper, Stadium2020, StadiumBravo, ThemePark, Tower, TowerY10, Villa, VillaY10, Yacht. An id missing from the parser's table is named `Map(<id>)`, and the parser logs a warning. |
| `site` | string | The defended site: its room names joined with `, `, for example `2F Gym, 2F Bedroom`. Defenders' `spawn` holds the same text. Omitted when the parser found no site. Seen in every tested season (Y8S1, Y8S2, Y9S1, Y11S2, Y11S3). |
| `recordingPlayerID` | integer | The replay header's `recordingplayerid`. Its meaning is not established: in some tested fixtures it equals one `players[].id` (the Y8S1, Y9S1 and Y11S3 ones and the Y8S2 defender-recorded ones), in others none (the Y11S2 ones and the Y8S2 attacker-recorded and spectator-recorded ones), and `players[].id` is not unique in older replays. An unsigned 64-bit integer (Go `uint64`): JavaScript's `JSON.parse` rounds values above 2^53 − 1 (`Number.MAX_SAFE_INTEGER`), so read it as a string or a BigInt there. |
| `recordingProfileID` | string | The replay header's `recordingprofileid`, a profile UUID. It equals one `players[].profileID` in some tested fixtures and none in others (the Y11S2 fixtures and the Y8S2 spectator fixtures). The parser reads players' `profileID` only when this header value is present. Omitted when the header has none. Seen in every tested season (Y8S1, Y8S2, Y9S1, Y11S2, Y11S3). |
| `additionalTags` | string | The replay header's `additionaltags`, as text. Meaning not established; every tested fixture holds `423855620`. |
| `gamemode` | [object](#roundmatchtype) | The game mode, as `name` and `id`. Known names: Bomb, Hostage, QuickMatchBomb, SecureArea. An id missing from the parser's table is named `GameMode(<id>)`. Every tested fixture is `Bomb`. |
| `roundsPerMatch` | integer | The replay header's `roundspermatch`. Values in the tested fixtures: 4, 6, 12 and 20. |
| `roundsPerMatchOvertime` | integer | The replay header's `roundspermatchovertime`. Values in the tested fixtures: 0, 1 and 3. |
| `roundNumber` | integer | The replay header's `roundnumber`. Whether it counts from 0 or from 1 is not established; the tested fixtures hold values from 0 to 11. |
| `overtimeRoundNumber` | integer | The replay header's `overtimeroundnumber`. Every tested fixture holds 0. |
| `teams` | array of [object](#roundteams) | The two teams; `players[].teamIndex` indexes this array. |
| `players` | array of [object](#roundplayers) | The players of the round, from the replay header and the player records. |
| `gmSettings` | array of integer | The replay header's `gmsetting` values, in header order. Meaning not established. |
| `playlistCategory` | integer | The replay header's `playlistcategory`. Meaning not established. Omitted when the header has none or it is 0. Seen in the tested Y8S1 and Y8S2 fixtures only. |
| `matchID` | string | The replay header's `id`, a UUID in every tested fixture. |
| `matchFeedback` | array of [object](#roundmatchfeedback) | `matchFeedback` is always an array: `[]` for a round with no events. Order or compare events by `elapsedSeconds`, not by `time`. |
| `stats` | array of [object](#roundstats) | One row per entry of `players`, in the same order, computed from `matchFeedback` and the scoreboard packets of the round. |
| `timelineError` | [object](#roundtimelineerror) | The timeline never fails a parse. When it cannot be built, for example on replays older than Y11S2, no sidecar is written and the round JSON (and the round entry in the match JSON) gains a `timelineError` with a `reason`. The CLI still exits 0 when the timeline cannot be built; only an output error (an unwritable sidecar directory, a failed write) fails the run. When decoder coverage voids the timeline (more than 0.5 % of the bytes left unplaced by the segmenter, or a TLV or movement decode failure), it also carries `coverage` with the sidecar's coverage fields. A listener that fails no longer stops the round read: it is listed in the round's `warnings`, and the timeline is still built; a replay older than Y11S2 whose layout walks gives `unsupported version …`. The sidecar directory must be writable; a failure to create it or to write a sidecar is an output error that fails the run like any other output error (it is not a parse failure). The field is only present when `--timeline` was given. |
| `warnings` | array of [object](#roundwarnings) | A round can carry `warnings` when a part of the replay could not be read, for example because a newer game build moved a marker the parser looks for. The packet that failed is skipped and the rest of the round is still read; each entry says what may be missing: `listener` (the parser function), `pattern` (the bytes it looks for), `error`, `count` (how many packets failed that way) and `firstOffset` (where the first failing match starts in the decompressed round). The key is absent when nothing failed.<br>A `readPlayer` warning means a player record was lost. That player can be missing from `players` and `stats`, and events about them can be missing, left without a `username`, or credited to another player by one of the parser's fallbacks. For example:<br>- On Y10S4+, a plant or disable whose player cannot be resolved can be credited to the only player still alive on the acting team, or to an acting-team player whose score then rises by exactly 100 (the plant/disable bonus).<br>- A kill whose target is the lost player is never moved by the scoreboard correction, so it keeps the kill feed's credit.<br>- In a round without scoreboard entity links, scoreboard values (score, kills, assists) are paired with players in the order the player records were read, so a player read after a lost record can get another player's values. |

### round.matchType

| Field | Type | Description |
|---|---|---|
| `name` | string | The name for `id`: the constant name in the parser's table, or the fallback the enclosing field describes for an id the table lacks. Names are documented, not enumerated: a newer game build can produce names that are not listed. |
| `id` | integer | The numeric id read from the replay. |

### round.teams[]

| Field | Type | Description |
|---|---|---|
| `name` | string | The team name from the replay header (`teamname0` or `teamname1`), for example `YOUR TEAM` and `OPPONENTS`, or a custom team name. |
| `startingScore` | integer | The replay header's `startingteamscore0` or `startingteamscore1`. The parser reads it on Y9S4+ replays only; it is 0 on older ones. On Y9S4+ replays the team whose `score` is above its `startingScore` won the round. |
| `score` | integer | The replay header's `teamscore0` or `teamscore1`. On Y9S4+ replays the parser finds the winner by comparing it with `startingScore`; on older replays it does not use it. |
| `won` | boolean | Whether the team won the round. On Y9S4+ replays the parser takes it from the header scores; on older replays it infers it from the events (a defuser disable, a plant, a team whose players all died, or otherwise the defending team on time). On Y9S4+ replays, a round whose replay holds no result (neither header score moved: the round was abandoned or remade, or the recording ended first) has `"won": false` on both teams and no `winCondition`, and credits no 1vX. |
| `winCondition` | string | How the winning team won. The parser sets `KilledOpponents`, `DefusedBomb`, `DisabledDefuser` or `Time`; the code also declares `SecuredArea` and `ExtractedHostage` but never sets them. Omitted on the losing team, on a round without a result, and when no condition applies (for example a Y9S4+ Hostage round that the defense won on time). |
| `role` | string | `Attack` or `Defense`. The parser derives it from the operators: the first player in `players` with a known operator other than `Recruit` sets their team's side, and the other team gets the opposite side. Omitted when no such player was found. |

### round.players[]

| Field | Type | Description |
|---|---|---|
| `id` | integer | The player id from the replay header (`playerid`); for a player the header does not list, a value read from the player record. Do not key a player on it: it is not unique per player in older replays (in the Y8S2 fixture `attacker_recorder_site_test.rec`, 10 players share 5 distinct ids while all 10 `profileID`s are distinct). Key a player on `profileID`. Omitted when 0. An unsigned 64-bit integer (Go `uint64`): JavaScript's `JSON.parse` rounds values above 2^53 − 1 (`Number.MAX_SAFE_INTEGER`), so read it as a string or a BigInt there. |
| `profileID` | string | The player's Ubisoft profile ID, a UUID string. This is the field to key a player on across rounds and matches. The parser reads it only when the header has a `recordingProfileID`; in which seasons that is missing is not established. Present for every player in the tested fixtures (Y8S1, Y8S2, Y9S1, Y11S2, Y11S3). Omitted when empty. |
| `username` | string | The player name. Events (`matchFeedback[].username`, `target`) and `stats` rows name players by this field only. |
| `teamIndex` | integer | The index in `teams` of the player's team: 0 or 1. |
| `operator` | [object](#roundmatchtype) | `name` and `id`. An operator ID newer than this build's operator table gets its `name` from the header `roleName` (for example `SOLID SNAKE` becomes `SolidSnake`); the `id` is unchanged. An `OperatorSwap` event to such an ID is named the same way when it is that player's final operator. Known names: Ace, Alibi, Amaru, Aruni, Ash, Azami, Bandit, Blackbeard, Blitz, Brava, Buck, Capitao, Castle, Caveira, Clash, Deimos, Denari, Doc, Dokkaebi, Echo, Ela, Fenrir, Finka, Flores, Frost, Fuze, Glaz, Goyo, Gridlock, Grim, Hibana, Iana, IQ, Jackal, Jager, Kaid, Kali, Kapkan, Lesion, Lion, Maestro, Maverick, Melusi, Mira, Montagne, Mozzie, Mute, Nokk, Nomad, Noor, Oryx, Osa, Pulse, Ram, Rauora, Recruit, Rook, Sens, Sentry, Skopos, Sledge, Smoke, SolidSnake, Solis, Striker, Tachanka, Thatcher, Thermite, Thorn, Thunderbird, Tubarao, Twitch, Valkyrie, Vigil, Wamai, Warden, Ying, Zero, Zofia. When `roleName` gives no name either, `name` is `Operator(<id>)`. This is the operator the player ended the round on: an `OperatorSwap` event updates it. |
| `heroName` | integer | The replay header's `heroname`. Meaning not established. Omitted when 0. Present for every player in the Y11S2 and Y11S3 fixtures and for some players in the Y8S1, Y8S2 and Y9S1 fixtures. |
| `alliance` | integer | The replay header's `alliance`. Meaning not established. Values in the tested fixtures: 0, 3 and 4. |
| `roleImage` | integer | The replay header's `roleimage`. Meaning not established. Omitted when 0. Present for every player in the Y11S2 and Y11S3 fixtures and for some players in the Y8S1, Y8S2 and Y9S1 fixtures. |
| `roleName` | string | The operator name as the replay header writes it (`rolename`), in capitals and with accents, for example `SKOPÓS` and `JÄGER` in the fixtures. The parser derives `operator.name` from it for an operator ID its table lacks. Omitted when empty. Present for every player in the Y11S2 and Y11S3 fixtures and for some players in the Y8S1, Y8S2 and Y9S1 fixtures. |
| `rolePortrait` | integer | The replay header's `roleportrait`. Meaning not established. Omitted when 0. Present for every player in the Y11S2 and Y11S3 fixtures and for some players in the Y8S1, Y8S2 and Y9S1 fixtures. |
| `spawn` | string | The attacker spawn location. For defenders, this is the defended site. Values seen include `RANDOM`. Omitted when empty. Seen in every tested season (Y8S1, Y8S2, Y9S1, Y11S2, Y11S3). |
| `startingRoom` | string | The room a defender was in when the round started (Y9S1–Y11S2; Y11S3 replays no longer contain per-player room names). Omitted when empty. Seen in the tested Y9S1 and Y11S2 fixtures, for some players. |
| `loadout` | [object](#roundplayersloadout) | Loadouts (Y8S1+) are the game's asset IDs for the primary/secondary weapon, secondary gadget and operator ability at the end of the preparation phase. IDs are stable across seasons and shared by every operator who can equip the item; names are not resolved. Omitted when no slot was read. Present for every player in the tested fixtures. |

### round.matchFeedback[]

| Field | Type | Description |
|---|---|---|
| `type` | [object](#roundmatchtype) | The event type, as `name` and `id`. Known names: Battleye, DBNO, Death, DefuserDisableComplete, DefuserDisableStart, DefuserDisableStop, DefuserPlantComplete, DefuserPlantStart, DefuserPlantStop, Kill, LocateObjective, OperatorSwap, Other, PlayerLeave, Revive. `Death` is a kill-feed entry without a killer: `username` is the player who died. `LocateObjective`, `Battleye`, `PlayerLeave` and `Other` come from kill-feed messages, which the parser reads on replays older than Y9S1 only. `DBNO` events: Y10S4+. `target` is the downed player. `username` is the player credited with the kill if the downed player died, otherwise empty (the replay does not say who downed a player who was revived or bled out). `Revive` events: Y10S4+. `target` is the revived player. `username` is the reviver, if one could be found. |
| `username` | string | The player who acted: the killer of a `Kill`, the player who died in a `Death`, the planter or disabler of a defuser event, the player of an `OperatorSwap`, the first word of the message of a `LocateObjective`, `Battleye` or `PlayerLeave`. For `DBNO` and `Revive`, see `type`. Omitted when empty. |
| `target` | string | The player acted on: the victim of a `Kill`, the downed player of a `DBNO`, the revived player of a `Revive`. Omitted when empty. |
| `headshot` | boolean | `Kill` events: whether the kill packet marks a headshot. Omitted on other events. |
| `time` | string | The in-game timer when the event happened. The timer restarts its countdown in every phase, so after a plant it shows the defuser timer, and after the action timer runs out without a plant it shows the end-of-round countdown. When a round ends early it reads 0:00 for the events that end the round. `time` is the timer as text (`m:ss`). |
| `timeInSeconds` | number | The in-game timer when the event happened. The timer restarts its countdown in every phase, so after a plant it shows the defuser timer, and after the action timer runs out without a plant it shows the end-of-round countdown. When a round ends early it reads 0:00 for the events that end the round. `timeInSeconds` is the timer in seconds. |
| `phase` | string | `Prep`, `Action` or `PostPlant` (after the defuser was planted). Rounds without a plant have no `PostPlant` events. Omitted when the parser could assign no phase; present on every event in the tested fixtures. |
| `elapsedSeconds` | number | Seconds since the action phase started. Always increases during a round; negative during the preparation phase. Use this to order or compare events. |
| `message` | string | `Other` events: the text of a kill-feed message the parser did not classify, for example `Friendly Fire is now active`. The parser reads kill-feed messages on replays older than Y9S1 only. Omitted when empty. Seen in the tested Y8S1 and Y8S2 fixtures. |
| `operator` | [object](#roundmatchtype) | `OperatorSwap` events: the operator the player swapped to, as `name` and `id`, named as in `players[].operator`. Omitted on other events. |
| `teamKill` | boolean | The kill was a teamkill. Teamkills count as a death for the victim but not as a kill. On a `DBNO`, the down ended in a teamkill. Omitted when false. Seen in the tested Y8S2 fixtures. |
| `weaponID` | integer | Kill events. The asset ID of the item that made the kill, read from the kill packet: the same IDs as a player's `loadout` fields. It can be another player's deployed gadget. Omitted when the kill packet has no weapon field. Tested fixture values are below 2^53. An unsigned 64-bit integer (Go `uint64`): JavaScript's `JSON.parse` rounds values above 2^53 − 1 (`Number.MAX_SAFE_INTEGER`), so read it as a string or a BigInt there. |
| `weaponSlot` | string | Kill events. `primary`, `secondary`, `gadget` or `ability`: the slot `weaponID` has in the loadout of the player the kill packet names. On Y10S4+ that player can differ from `username`, which can be corrected from the scoreboard to the player who downed the target. Omitted when the ID is in none of that player's slots. |

### round.stats[]

| Field | Type | Description |
|---|---|---|
| `username` | string | The player, as in `players[].username`. |
| `score` | integer | The player's score from the last scoreboard score packet of the round; 0 when no packet named the player. Whether it is the round's score or the match's running score is not established. |
| `kills` | integer | `Kill` events credited to the player in `matchFeedback`. Teamkills are not counted. |
| `died` | boolean | Whether the player is the target of a `Kill` (teamkills included) or the player of a `Death` event. |
| `assists` | integer | Assists in this round, counted from the scoreboard assist packets of the round. |
| `headshots` | integer | Kills counted in `kills` whose `headshot` is true. |
| `headshotPercentage` | number | `headshots` / `kills` × 100, or 0 when `kills` is 0. |
| `1vX` | integer | The clutch credited to the winning team's last player standing (the only winner alive at the end, or the last winner to die when none is alive): the number of opponents alive when that player was left alone (`clutchDetail.opponentsAlive` when `clutchDetail` is present). Set on that one player only, and only on a round with a result. Omitted when 0. Seen in the tested Y11S2 fixtures. |
| `clutchDetail` | [object](#roundstatsclutchdetail) | The clutch of the player credited with `1vX`. Omitted when there is no clutch. Seen in the tested Y11S2 fixtures. |
| `damageTaken` | integer | Y10S4+, on round and match `stats[]`. HP the player lost that round from any source (enemies, self, falls, teammates, Rook armor HP), read from the player's health component. Boost-health decay (Finka) is not counted, revives and armor are not subtracted, and overkill is not visible (clamped at the player's remaining HP). A match row sums only the rounds in which that player has health records, so a match total can be a partial sum: the match-level `stats[]` row's `rounds` counts every round the player appears in, and no field says how many of them the `damageTaken` sum covers, but that count can be read from `rounds[].stats[]`, where a player's row carries `damageTaken` only in those rounds. Absent before Y10S4 and in rounds without health data. Not checked against replays with other heal sources (Doc's stim pistol, Thunderbird's Kóna station), Skopos body swaps, or disconnects and reconnects; treat the value as unvalidated for such rounds. Seen in the tested Y11S2 and Y11S3 fixtures. |

### round.timelineError

| Field | Type | Description |
|---|---|---|
| `reason` | string | Why the timeline could not be built, for example `no TLV channels (legacy or unsupported layout)`. |
| `coverage` | [object](#roundtimelineerrorcoverage) | The sidecar's coverage fields, present when decoder coverage voids the timeline. No tested fixture produces it. |

### round.warnings[]

| Field | Type | Description |
|---|---|---|
| `listener` | string | The parser function that failed, for example `readPlayer`. |
| `pattern` | string | The bytes it looks for, as space-separated hex, for example `22 07 94 9B DC`. |
| `error` | string | The error, for example `EOF`. |
| `count` | integer | How many packets failed that way. |
| `firstOffset` | integer | Where the first failing match starts in the decompressed round. |

### round.players[].loadout

| Field | Type | Description |
|---|---|---|
| `primary` | integer | The asset ID of the primary weapon (or shield). Omitted when 0. Tested fixture values are below 2^53. An unsigned 64-bit integer (Go `uint64`): JavaScript's `JSON.parse` rounds values above 2^53 − 1 (`Number.MAX_SAFE_INTEGER`), so read it as a string or a BigInt there. |
| `secondary` | integer | The asset ID of the secondary weapon. Omitted when 0. Tested fixture values are below 2^53. An unsigned 64-bit integer (Go `uint64`): JavaScript's `JSON.parse` rounds values above 2^53 − 1 (`Number.MAX_SAFE_INTEGER`), so read it as a string or a BigInt there. |
| `gadget` | integer | The asset ID of the selectable secondary gadget. Omitted when 0. Tested fixture values are below 2^53. An unsigned 64-bit integer (Go `uint64`): JavaScript's `JSON.parse` rounds values above 2^53 − 1 (`Number.MAX_SAFE_INTEGER`), so read it as a string or a BigInt there. |
| `ability` | integer | The asset ID of the operator's unique gadget or ability (an extra gadget for Sentry and Striker). Omitted when 0. Tested fixture values are below 2^53. An unsigned 64-bit integer (Go `uint64`): JavaScript's `JSON.parse` rounds values above 2^53 − 1 (`Number.MAX_SAFE_INTEGER`), so read it as a string or a BigInt there. |

### round.stats[].clutchDetail

| Field | Type | Description |
|---|---|---|
| `opponentsAlive` | integer | Opponents alive when the clutch started (when the player became the last one alive on the team). |
| `elapsedSeconds` | number | When the clutch started, in seconds since the start of the action phase, as `matchFeedback[].elapsedSeconds`. |
| `kills` | integer | Kills by the player during the clutch. Teamkills are not counted. |

### round.timelineError.coverage

| Field | Type | Description |
|---|---|---|
| `unplacedFraction` | number | The share of the decompressed round's bytes that the segmenter placed in no channel. Above 0.005 (0.5 %) the timeline is void. |
| `tlvErrors` | integer | The number of TLV decode errors. |
| `tlvTokens` | integer | The number of TLV tokens decoded. |
| `movementRecords` | integer | The number of movement records decoded. |
| `movementBadFraction` | number | The share of movement envelopes that failed to decode. |
<!-- END GENERATED: round -->

## Match

The output of `r6-dissect <match folder>`. Schema: [`match.schema.json`](schema/match.schema.json).

<!-- BEGIN GENERATED: match -->
### match (top level)

The JSON r6-dissect writes for a match folder (`r6-dissect <match folder>`). The schema is open: a newer parser can add properties.

| Field | Type | Description |
|---|---|---|
| `rounds` | array of [object](#matchrounds) | The rounds that could be read, in file order. A skipped round is left out and listed in `skippedRounds`. |
| `stats` | array of [object](#matchstats) | One row per player over the match, matched across rounds by `username`. |
| `skippedRounds` | array of [object](#matchskippedrounds) | A round file that cannot be read (empty, unreadable, or cut inside a zstd frame) is skipped: the match JSON lists it under `skippedRounds` (`file`, `index` = its 0-based position in the folder, `error`), stderr gets a `round skipped` line, and the CLI still exits 0. If no round file in the folder can be read, it exits 1. A file cut exactly at a zstd frame boundary is not detected: it reads as a shorter round, with no warning. |

### match.rounds[]

One round. The CLI single-round output, each entry of the match output's `rounds` and the shared library's single-round export all use this shape (`RoundOutput` in `dissect/round_output.go`). The replay header fields come first, then the events, the per-player stats and the optional `timelineError` and `warnings`.

| Field | Type | Description |
|---|---|---|
| `gameVersion` | string | The game version from the replay header (`version`), for example `Y8S1` or `Y11S3_Alpha04` in the tested fixtures. |
| `codeVersion` | integer | The game build number from the replay header (`code`). The parser gates its decoding on it: the season builds are the constants in `dissect/version.go`, for example Y9S4 = 8673114, Y10S4 = 9394857 and Y11S2 = 9838928. Where this schema says "Y10S4+", it means a `codeVersion` of at least that season's build. |
| `timestamp` | string | When the round was recorded: the replay header's `datetime`, read without a time zone and written in RFC 3339 form with `Z`. Whether the game records UTC or local time is not established. |
| `matchType` | [object](#matchroundsmatchtype) | The match type, as `name` and `id`. Known names: CustomGameLocal, CustomGameOnline, QuickMatch, Ranked, Standard, Unranked. An id missing from the parser's table is named `MatchType(<id>)`. Seen in the tested fixtures: `QuickMatch` and `Ranked` (Y8S1), `Ranked` and `Standard` (Y8S2), `CustomGameOnline` (Y9S1, Y11S2, Y11S3). |
| `map` | [object](#matchroundsmatchtype) | The map, as `name` and `id`. Known names: Bank, BankY10, BartlettU, Border, BorderY10, CalypsoCasino, Chalet, ChaletY10, ClubHouse, ClubHouseY10, Coastline, CoastlineY10, Consulate, ConsulateY10, ConsulateY7, EmeraldPlains, Favela, Fortress, FortressY10, HerefordBase, House, KafeDostoyevsky, KafeDostoyevskyY10, Kanal, Lair, LairY10, NighthavenLabs, NighthavenLabsY10, Oregon, Outback, PresidentialPlane, Skyscraper, Stadium2020, StadiumBravo, ThemePark, Tower, TowerY10, Villa, VillaY10, Yacht. An id missing from the parser's table is named `Map(<id>)`, and the parser logs a warning. |
| `site` | string | The defended site: its room names joined with `, `, for example `2F Gym, 2F Bedroom`. Defenders' `spawn` holds the same text. Omitted when the parser found no site. Seen in every tested season (Y8S1, Y8S2, Y9S1, Y11S2, Y11S3). |
| `recordingPlayerID` | integer | The replay header's `recordingplayerid`. Its meaning is not established: in some tested fixtures it equals one `players[].id` (the Y8S1, Y9S1 and Y11S3 ones and the Y8S2 defender-recorded ones), in others none (the Y11S2 ones and the Y8S2 attacker-recorded and spectator-recorded ones), and `players[].id` is not unique in older replays. An unsigned 64-bit integer (Go `uint64`): JavaScript's `JSON.parse` rounds values above 2^53 − 1 (`Number.MAX_SAFE_INTEGER`), so read it as a string or a BigInt there. |
| `recordingProfileID` | string | The replay header's `recordingprofileid`, a profile UUID. It equals one `players[].profileID` in some tested fixtures and none in others (the Y11S2 fixtures and the Y8S2 spectator fixtures). The parser reads players' `profileID` only when this header value is present. Omitted when the header has none. Seen in every tested season (Y8S1, Y8S2, Y9S1, Y11S2, Y11S3). |
| `additionalTags` | string | The replay header's `additionaltags`, as text. Meaning not established; every tested fixture holds `423855620`. |
| `gamemode` | [object](#matchroundsmatchtype) | The game mode, as `name` and `id`. Known names: Bomb, Hostage, QuickMatchBomb, SecureArea. An id missing from the parser's table is named `GameMode(<id>)`. Every tested fixture is `Bomb`. |
| `roundsPerMatch` | integer | The replay header's `roundspermatch`. Values in the tested fixtures: 4, 6, 12 and 20. |
| `roundsPerMatchOvertime` | integer | The replay header's `roundspermatchovertime`. Values in the tested fixtures: 0, 1 and 3. |
| `roundNumber` | integer | The replay header's `roundnumber`. Whether it counts from 0 or from 1 is not established; the tested fixtures hold values from 0 to 11. |
| `overtimeRoundNumber` | integer | The replay header's `overtimeroundnumber`. Every tested fixture holds 0. |
| `teams` | array of [object](#matchroundsteams) | The two teams; `players[].teamIndex` indexes this array. |
| `players` | array of [object](#matchroundsplayers) | The players of the round, from the replay header and the player records. |
| `gmSettings` | array of integer | The replay header's `gmsetting` values, in header order. Meaning not established. |
| `playlistCategory` | integer | The replay header's `playlistcategory`. Meaning not established. Omitted when the header has none or it is 0. Seen in the tested Y8S1 and Y8S2 fixtures only. |
| `matchID` | string | The replay header's `id`, a UUID in every tested fixture. |
| `matchFeedback` | array of [object](#matchroundsmatchfeedback) | `matchFeedback` is always an array: `[]` for a round with no events. Order or compare events by `elapsedSeconds`, not by `time`. |
| `stats` | array of [object](#matchroundsstats) | One row per entry of `players`, in the same order, computed from `matchFeedback` and the scoreboard packets of the round. |
| `timelineError` | [object](#matchroundstimelineerror) | The timeline never fails a parse. When it cannot be built, for example on replays older than Y11S2, no sidecar is written and the round JSON (and the round entry in the match JSON) gains a `timelineError` with a `reason`. The CLI still exits 0 when the timeline cannot be built; only an output error (an unwritable sidecar directory, a failed write) fails the run. When decoder coverage voids the timeline (more than 0.5 % of the bytes left unplaced by the segmenter, or a TLV or movement decode failure), it also carries `coverage` with the sidecar's coverage fields. A listener that fails no longer stops the round read: it is listed in the round's `warnings`, and the timeline is still built; a replay older than Y11S2 whose layout walks gives `unsupported version …`. The sidecar directory must be writable; a failure to create it or to write a sidecar is an output error that fails the run like any other output error (it is not a parse failure). The field is only present when `--timeline` was given. |
| `warnings` | array of [object](#matchroundswarnings) | A round can carry `warnings` when a part of the replay could not be read, for example because a newer game build moved a marker the parser looks for. The packet that failed is skipped and the rest of the round is still read; each entry says what may be missing: `listener` (the parser function), `pattern` (the bytes it looks for), `error`, `count` (how many packets failed that way) and `firstOffset` (where the first failing match starts in the decompressed round). The key is absent when nothing failed.<br>A `readPlayer` warning means a player record was lost. That player can be missing from `players` and `stats`, and events about them can be missing, left without a `username`, or credited to another player by one of the parser's fallbacks. For example:<br>- On Y10S4+, a plant or disable whose player cannot be resolved can be credited to the only player still alive on the acting team, or to an acting-team player whose score then rises by exactly 100 (the plant/disable bonus).<br>- A kill whose target is the lost player is never moved by the scoreboard correction, so it keeps the kill feed's credit.<br>- In a round without scoreboard entity links, scoreboard values (score, kills, assists) are paired with players in the order the player records were read, so a player read after a lost record can get another player's values. |

### match.stats[]

| Field | Type | Description |
|---|---|---|
| `username` | string | The player. Rows are matched across rounds by `username` only. |
| `rounds` | integer | The number of rounds in `rounds` with a `stats` row for the player. |
| `kills` | integer | The sum of the player's round `kills`. |
| `deaths` | integer | The number of rounds in which the player `died`. |
| `assists` | integer | The sum of the player's round `assists`. |
| `headshots` | integer | The sum of the player's round `headshots`. |
| `headshotPercentage` | number | `headshots` / `kills` × 100 over the match, or 0 when `kills` is 0. |
| `damageTaken` | integer | Y10S4+, on round and match `stats[]`. HP the player lost that round from any source (enemies, self, falls, teammates, Rook armor HP), read from the player's health component. Boost-health decay (Finka) is not counted, revives and armor are not subtracted, and overkill is not visible (clamped at the player's remaining HP). A match row sums only the rounds in which that player has health records, so a match total can be a partial sum: the match-level `stats[]` row's `rounds` counts every round the player appears in, and no field says how many of them the `damageTaken` sum covers, but that count can be read from `rounds[].stats[]`, where a player's row carries `damageTaken` only in those rounds. Absent before Y10S4 and in rounds without health data. Not checked against replays with other heal sources (Doc's stim pistol, Thunderbird's Kóna station), Skopos body swaps, or disconnects and reconnects; treat the value as unvalidated for such rounds. Omitted when no round has it. |

### match.skippedRounds[]

| Field | Type | Description |
|---|---|---|
| `file` | string | The name of the round file that could not be read. |
| `index` | integer | Its 0-based position among the `.rec` files of the folder, in name order. |
| `error` | string | Why the file could not be read. |

### match.rounds[].matchType

| Field | Type | Description |
|---|---|---|
| `name` | string | The name for `id`: the constant name in the parser's table, or the fallback the enclosing field describes for an id the table lacks. Names are documented, not enumerated: a newer game build can produce names that are not listed. |
| `id` | integer | The numeric id read from the replay. |

### match.rounds[].teams[]

| Field | Type | Description |
|---|---|---|
| `name` | string | The team name from the replay header (`teamname0` or `teamname1`), for example `YOUR TEAM` and `OPPONENTS`, or a custom team name. |
| `startingScore` | integer | The replay header's `startingteamscore0` or `startingteamscore1`. The parser reads it on Y9S4+ replays only; it is 0 on older ones. On Y9S4+ replays the team whose `score` is above its `startingScore` won the round. |
| `score` | integer | The replay header's `teamscore0` or `teamscore1`. On Y9S4+ replays the parser finds the winner by comparing it with `startingScore`; on older replays it does not use it. |
| `won` | boolean | Whether the team won the round. On Y9S4+ replays the parser takes it from the header scores; on older replays it infers it from the events (a defuser disable, a plant, a team whose players all died, or otherwise the defending team on time). On Y9S4+ replays, a round whose replay holds no result (neither header score moved: the round was abandoned or remade, or the recording ended first) has `"won": false` on both teams and no `winCondition`, and credits no 1vX. |
| `winCondition` | string | How the winning team won. The parser sets `KilledOpponents`, `DefusedBomb`, `DisabledDefuser` or `Time`; the code also declares `SecuredArea` and `ExtractedHostage` but never sets them. Omitted on the losing team, on a round without a result, and when no condition applies (for example a Y9S4+ Hostage round that the defense won on time). |
| `role` | string | `Attack` or `Defense`. The parser derives it from the operators: the first player in `players` with a known operator other than `Recruit` sets their team's side, and the other team gets the opposite side. Omitted when no such player was found. |

### match.rounds[].players[]

| Field | Type | Description |
|---|---|---|
| `id` | integer | The player id from the replay header (`playerid`); for a player the header does not list, a value read from the player record. Do not key a player on it: it is not unique per player in older replays (in the Y8S2 fixture `attacker_recorder_site_test.rec`, 10 players share 5 distinct ids while all 10 `profileID`s are distinct). Key a player on `profileID`. Omitted when 0. An unsigned 64-bit integer (Go `uint64`): JavaScript's `JSON.parse` rounds values above 2^53 − 1 (`Number.MAX_SAFE_INTEGER`), so read it as a string or a BigInt there. |
| `profileID` | string | The player's Ubisoft profile ID, a UUID string. This is the field to key a player on across rounds and matches. The parser reads it only when the header has a `recordingProfileID`; in which seasons that is missing is not established. Present for every player in the tested fixtures (Y8S1, Y8S2, Y9S1, Y11S2, Y11S3). Omitted when empty. |
| `username` | string | The player name. Events (`matchFeedback[].username`, `target`) and `stats` rows name players by this field only. |
| `teamIndex` | integer | The index in `teams` of the player's team: 0 or 1. |
| `operator` | [object](#matchroundsmatchtype) | `name` and `id`. An operator ID newer than this build's operator table gets its `name` from the header `roleName` (for example `SOLID SNAKE` becomes `SolidSnake`); the `id` is unchanged. An `OperatorSwap` event to such an ID is named the same way when it is that player's final operator. Known names: Ace, Alibi, Amaru, Aruni, Ash, Azami, Bandit, Blackbeard, Blitz, Brava, Buck, Capitao, Castle, Caveira, Clash, Deimos, Denari, Doc, Dokkaebi, Echo, Ela, Fenrir, Finka, Flores, Frost, Fuze, Glaz, Goyo, Gridlock, Grim, Hibana, Iana, IQ, Jackal, Jager, Kaid, Kali, Kapkan, Lesion, Lion, Maestro, Maverick, Melusi, Mira, Montagne, Mozzie, Mute, Nokk, Nomad, Noor, Oryx, Osa, Pulse, Ram, Rauora, Recruit, Rook, Sens, Sentry, Skopos, Sledge, Smoke, SolidSnake, Solis, Striker, Tachanka, Thatcher, Thermite, Thorn, Thunderbird, Tubarao, Twitch, Valkyrie, Vigil, Wamai, Warden, Ying, Zero, Zofia. When `roleName` gives no name either, `name` is `Operator(<id>)`. This is the operator the player ended the round on: an `OperatorSwap` event updates it. |
| `heroName` | integer | The replay header's `heroname`. Meaning not established. Omitted when 0. Present for every player in the Y11S2 and Y11S3 fixtures and for some players in the Y8S1, Y8S2 and Y9S1 fixtures. |
| `alliance` | integer | The replay header's `alliance`. Meaning not established. Values in the tested fixtures: 0, 3 and 4. |
| `roleImage` | integer | The replay header's `roleimage`. Meaning not established. Omitted when 0. Present for every player in the Y11S2 and Y11S3 fixtures and for some players in the Y8S1, Y8S2 and Y9S1 fixtures. |
| `roleName` | string | The operator name as the replay header writes it (`rolename`), in capitals and with accents, for example `SKOPÓS` and `JÄGER` in the fixtures. The parser derives `operator.name` from it for an operator ID its table lacks. Omitted when empty. Present for every player in the Y11S2 and Y11S3 fixtures and for some players in the Y8S1, Y8S2 and Y9S1 fixtures. |
| `rolePortrait` | integer | The replay header's `roleportrait`. Meaning not established. Omitted when 0. Present for every player in the Y11S2 and Y11S3 fixtures and for some players in the Y8S1, Y8S2 and Y9S1 fixtures. |
| `spawn` | string | The attacker spawn location. For defenders, this is the defended site. Values seen include `RANDOM`. Omitted when empty. Seen in every tested season (Y8S1, Y8S2, Y9S1, Y11S2, Y11S3). |
| `startingRoom` | string | The room a defender was in when the round started (Y9S1–Y11S2; Y11S3 replays no longer contain per-player room names). Omitted when empty. Seen in the tested Y9S1 and Y11S2 fixtures, for some players. |
| `loadout` | [object](#matchroundsplayersloadout) | Loadouts (Y8S1+) are the game's asset IDs for the primary/secondary weapon, secondary gadget and operator ability at the end of the preparation phase. IDs are stable across seasons and shared by every operator who can equip the item; names are not resolved. Omitted when no slot was read. Present for every player in the tested fixtures. |

### match.rounds[].matchFeedback[]

| Field | Type | Description |
|---|---|---|
| `type` | [object](#matchroundsmatchtype) | The event type, as `name` and `id`. Known names: Battleye, DBNO, Death, DefuserDisableComplete, DefuserDisableStart, DefuserDisableStop, DefuserPlantComplete, DefuserPlantStart, DefuserPlantStop, Kill, LocateObjective, OperatorSwap, Other, PlayerLeave, Revive. `Death` is a kill-feed entry without a killer: `username` is the player who died. `LocateObjective`, `Battleye`, `PlayerLeave` and `Other` come from kill-feed messages, which the parser reads on replays older than Y9S1 only. `DBNO` events: Y10S4+. `target` is the downed player. `username` is the player credited with the kill if the downed player died, otherwise empty (the replay does not say who downed a player who was revived or bled out). `Revive` events: Y10S4+. `target` is the revived player. `username` is the reviver, if one could be found. |
| `username` | string | The player who acted: the killer of a `Kill`, the player who died in a `Death`, the planter or disabler of a defuser event, the player of an `OperatorSwap`, the first word of the message of a `LocateObjective`, `Battleye` or `PlayerLeave`. For `DBNO` and `Revive`, see `type`. Omitted when empty. |
| `target` | string | The player acted on: the victim of a `Kill`, the downed player of a `DBNO`, the revived player of a `Revive`. Omitted when empty. |
| `headshot` | boolean | `Kill` events: whether the kill packet marks a headshot. Omitted on other events. |
| `time` | string | The in-game timer when the event happened. The timer restarts its countdown in every phase, so after a plant it shows the defuser timer, and after the action timer runs out without a plant it shows the end-of-round countdown. When a round ends early it reads 0:00 for the events that end the round. `time` is the timer as text (`m:ss`). |
| `timeInSeconds` | number | The in-game timer when the event happened. The timer restarts its countdown in every phase, so after a plant it shows the defuser timer, and after the action timer runs out without a plant it shows the end-of-round countdown. When a round ends early it reads 0:00 for the events that end the round. `timeInSeconds` is the timer in seconds. |
| `phase` | string | `Prep`, `Action` or `PostPlant` (after the defuser was planted). Rounds without a plant have no `PostPlant` events. Omitted when the parser could assign no phase; present on every event in the tested fixtures. |
| `elapsedSeconds` | number | Seconds since the action phase started. Always increases during a round; negative during the preparation phase. Use this to order or compare events. |
| `message` | string | `Other` events: the text of a kill-feed message the parser did not classify, for example `Friendly Fire is now active`. The parser reads kill-feed messages on replays older than Y9S1 only. Omitted when empty. Seen in the tested Y8S1 and Y8S2 fixtures. |
| `operator` | [object](#matchroundsmatchtype) | `OperatorSwap` events: the operator the player swapped to, as `name` and `id`, named as in `players[].operator`. Omitted on other events. |
| `teamKill` | boolean | The kill was a teamkill. Teamkills count as a death for the victim but not as a kill. On a `DBNO`, the down ended in a teamkill. Omitted when false. Seen in the tested Y8S2 fixtures. |
| `weaponID` | integer | Kill events. The asset ID of the item that made the kill, read from the kill packet: the same IDs as a player's `loadout` fields. It can be another player's deployed gadget. Omitted when the kill packet has no weapon field. Tested fixture values are below 2^53. An unsigned 64-bit integer (Go `uint64`): JavaScript's `JSON.parse` rounds values above 2^53 − 1 (`Number.MAX_SAFE_INTEGER`), so read it as a string or a BigInt there. |
| `weaponSlot` | string | Kill events. `primary`, `secondary`, `gadget` or `ability`: the slot `weaponID` has in the loadout of the player the kill packet names. On Y10S4+ that player can differ from `username`, which can be corrected from the scoreboard to the player who downed the target. Omitted when the ID is in none of that player's slots. |

### match.rounds[].stats[]

| Field | Type | Description |
|---|---|---|
| `username` | string | The player, as in `players[].username`. |
| `score` | integer | The player's score from the last scoreboard score packet of the round; 0 when no packet named the player. Whether it is the round's score or the match's running score is not established. |
| `kills` | integer | `Kill` events credited to the player in `matchFeedback`. Teamkills are not counted. |
| `died` | boolean | Whether the player is the target of a `Kill` (teamkills included) or the player of a `Death` event. |
| `assists` | integer | Assists in this round, counted from the scoreboard assist packets of the round. |
| `headshots` | integer | Kills counted in `kills` whose `headshot` is true. |
| `headshotPercentage` | number | `headshots` / `kills` × 100, or 0 when `kills` is 0. |
| `1vX` | integer | The clutch credited to the winning team's last player standing (the only winner alive at the end, or the last winner to die when none is alive): the number of opponents alive when that player was left alone (`clutchDetail.opponentsAlive` when `clutchDetail` is present). Set on that one player only, and only on a round with a result. Omitted when 0. Seen in the tested Y11S2 fixtures. |
| `clutchDetail` | [object](#matchroundsstatsclutchdetail) | The clutch of the player credited with `1vX`. Omitted when there is no clutch. Seen in the tested Y11S2 fixtures. |
| `damageTaken` | integer | Y10S4+, on round and match `stats[]`. HP the player lost that round from any source (enemies, self, falls, teammates, Rook armor HP), read from the player's health component. Boost-health decay (Finka) is not counted, revives and armor are not subtracted, and overkill is not visible (clamped at the player's remaining HP). A match row sums only the rounds in which that player has health records, so a match total can be a partial sum: the match-level `stats[]` row's `rounds` counts every round the player appears in, and no field says how many of them the `damageTaken` sum covers, but that count can be read from `rounds[].stats[]`, where a player's row carries `damageTaken` only in those rounds. Absent before Y10S4 and in rounds without health data. Not checked against replays with other heal sources (Doc's stim pistol, Thunderbird's Kóna station), Skopos body swaps, or disconnects and reconnects; treat the value as unvalidated for such rounds. Seen in the tested Y11S2 and Y11S3 fixtures. |

### match.rounds[].timelineError

| Field | Type | Description |
|---|---|---|
| `reason` | string | Why the timeline could not be built, for example `no TLV channels (legacy or unsupported layout)`. |
| `coverage` | [object](#matchroundstimelineerrorcoverage) | The sidecar's coverage fields, present when decoder coverage voids the timeline. No tested fixture produces it. |

### match.rounds[].warnings[]

| Field | Type | Description |
|---|---|---|
| `listener` | string | The parser function that failed, for example `readPlayer`. |
| `pattern` | string | The bytes it looks for, as space-separated hex, for example `22 07 94 9B DC`. |
| `error` | string | The error, for example `EOF`. |
| `count` | integer | How many packets failed that way. |
| `firstOffset` | integer | Where the first failing match starts in the decompressed round. |

### match.rounds[].players[].loadout

| Field | Type | Description |
|---|---|---|
| `primary` | integer | The asset ID of the primary weapon (or shield). Omitted when 0. Tested fixture values are below 2^53. An unsigned 64-bit integer (Go `uint64`): JavaScript's `JSON.parse` rounds values above 2^53 − 1 (`Number.MAX_SAFE_INTEGER`), so read it as a string or a BigInt there. |
| `secondary` | integer | The asset ID of the secondary weapon. Omitted when 0. Tested fixture values are below 2^53. An unsigned 64-bit integer (Go `uint64`): JavaScript's `JSON.parse` rounds values above 2^53 − 1 (`Number.MAX_SAFE_INTEGER`), so read it as a string or a BigInt there. |
| `gadget` | integer | The asset ID of the selectable secondary gadget. Omitted when 0. Tested fixture values are below 2^53. An unsigned 64-bit integer (Go `uint64`): JavaScript's `JSON.parse` rounds values above 2^53 − 1 (`Number.MAX_SAFE_INTEGER`), so read it as a string or a BigInt there. |
| `ability` | integer | The asset ID of the operator's unique gadget or ability (an extra gadget for Sentry and Striker). Omitted when 0. Tested fixture values are below 2^53. An unsigned 64-bit integer (Go `uint64`): JavaScript's `JSON.parse` rounds values above 2^53 − 1 (`Number.MAX_SAFE_INTEGER`), so read it as a string or a BigInt there. |

### match.rounds[].stats[].clutchDetail

| Field | Type | Description |
|---|---|---|
| `opponentsAlive` | integer | Opponents alive when the clutch started (when the player became the last one alive on the team). |
| `elapsedSeconds` | number | When the clutch started, in seconds since the start of the action phase, as `matchFeedback[].elapsedSeconds`. |
| `kills` | integer | Kills by the player during the clutch. Teamkills are not counted. |

### match.rounds[].timelineError.coverage

| Field | Type | Description |
|---|---|---|
| `unplacedFraction` | number | The share of the decompressed round's bytes that the segmenter placed in no channel. Above 0.005 (0.5 %) the timeline is void. |
| `tlvErrors` | integer | The number of TLV decode errors. |
| `tlvTokens` | integer | The number of TLV tokens decoded. |
| `movementRecords` | integer | The number of movement records decoded. |
| `movementBadFraction` | number | The share of movement envelopes that failed to decode. |
<!-- END GENERATED: match -->

## Timeline

The sidecar `--timeline <dir>` writes for each round. Schema: [`timeline.schema.json`](schema/timeline.schema.json).

<!-- BEGIN GENERATED: timeline -->
### timeline (top level)

`--timeline <dir>` writes one sidecar per round next to the normal output. The round or match JSON is unchanged. The sidecar is named after the `.rec` file without its extension plus `.timeline.json`, and `<dir>` is created if missing. It is compact JSON. Excel output ignores the flag. The schema is open: a newer parser can add properties.

| Field | Type | Description |
|---|---|---|
| `version` | integer | The sidecar format version: 1 for this schema. |
| `clock` | [object](#timelineclock) | The round clock: the tick range of the round and where each clock phase starts. |
| `entities` | array of [object](#timelineentities) | `entities` lists the player objects and the defuser pawns that resolve to a player (`owner`). |
| `events` | array of [object](#timelineevents) | `events` has one entry per `matchFeedback` entry, in the same order, with the same `type`, `actor`/`target` and `phase`. `seq` is the index into `matchFeedback`. |
| `reinforcements` | [object](#timelinereinforcements) | `reinforcements` (Y11S2+, omitted when the round has no single reinforcement counter) is the defending team's pool: `team` (header team index), `initial` (`initialStatus` `observed` from the round-start snapshot, or `assumed`), `remaining`, `used` (`initial − remaining`), `started` and `cancelled` (`started − cancelled == used`). Its `events` hold one entry per counter change, `kind` `start` or `cancel`, with `tick`, `elapsedMs`, `roundClockMs`, `phase`, `count`, `remaining` and the round-local `objects` whose state changed in that tick. The sidecar does not say who placed a reinforcement. |
| `coverage` | [object](#timelinecoverage) | How much of the round the decoders read. A round whose coverage voids the timeline gets no sidecar but a `timelineError` with these fields (see the round schema). |

### timeline.clock

| Field | Type | Description |
|---|---|---|
| `tickFirst` | integer | The lowest replay tick of the round's TLV envelopes. |
| `tickLast` | integer | The highest replay tick of the round's TLV envelopes. A derived event at round end takes this tick. |
| `phases` | array of [object](#timelineclockphases) | `phases` lists the clock phases (`Prep`, `Action`, `PostPlant`) with the tick and clock value where each starts. |

### timeline.entities[]

| Field | Type | Description |
|---|---|---|
| `id` | string | The object handle, as 16 hex digits. |
| `kind` | string | `player` for a player object or `pawn` for a defuser pawn. |
| `owner` | string | The `username` of the player the object belongs to. Omitted when empty; set on every entity in the tested fixtures. |
| `class` | string | The object class, as 8 hex digits, or empty when the class is not known. Empty on every `player` entity in the tested fixtures. |
| `status` | string | `observed`: the object was read from the replay. |

### timeline.events[]

| Field | Type | Description |
|---|---|---|
| `seq` | integer | `seq` is the index into `matchFeedback`. |
| `tick` | integer | `tick` is the replay tick of the packet the event was read from. |
| `elapsedMs` | integer | `elapsedMs` is the time since the action phase began (negative during prep), from the millisecond round clock; `elapsedSeconds` in the round JSON is unchanged. |
| `roundClockMs` | integer | The millisecond round clock at `tick`: milliseconds remaining in the current phase. 0 when the clock has no value at that tick. |
| `phase` | string | The `phase` of the `matchFeedback` entry: `Prep`, `Action` or `PostPlant`, or empty when that entry has none. |
| `type` | [object](#timelineeventstype) | The `type` of the `matchFeedback` entry, as `name` and `id`. Known names: Battleye, DBNO, Death, DefuserDisableComplete, DefuserDisableStart, DefuserDisableStop, DefuserPlantComplete, DefuserPlantStart, DefuserPlantStop, Kill, LocateObjective, OperatorSwap, Other, PlayerLeave, Revive. |
| `actor` | string | The `username` of the `matchFeedback` entry. Omitted when empty. |
| `target` | string | The `target` of the `matchFeedback` entry. Omitted when empty. |
| `data` | [object](#timelineeventsdata) | More fields of the event, as an object; omitted when the event has none. The keys seen in the tested fixtures are declared below. The code (`buildEvent` in `dissect/timeline.go`) can also set `teamKill` (true on a teamkill) and `message` (the round JSON's `message`), which no tested timeline holds. |
| `status` | string | `status` is `observed` for events read from a packet and `derived` for events the reader inferred, such as a defuser disable at round end or a defuser actor resolved from the score bonus. A derived event at round end takes the last tick. |

### timeline.reinforcements

| Field | Type | Description |
|---|---|---|
| `team` | integer | The header team index of the defending team (an index into the round JSON's `teams`), or -1 when it is not known. |
| `initial` | integer | The counter value at round start: read from the round-start snapshot (`initialStatus` `observed`), or else assumed to be one more than the first counter value (`assumed`). |
| `initialStatus` | string | `observed` when `initial` was read from the round-start snapshot, `assumed` otherwise. `observed` in every tested fixture. |
| `remaining` | integer | The last counter value: `initial` when the counter never changed. |
| `used` | integer | `initial − remaining`. |
| `started` | integer | The number of reinforcements started (the sum of `count` over `start` events). |
| `cancelled` | integer | The number of reinforcements cancelled (the sum of `count` over `cancel` events). `started − cancelled == used`. |
| `events` | array of [object](#timelinereinforcementsevents) | One entry per counter change. |
| `status` | string | `observed`. |

### timeline.coverage

| Field | Type | Description |
|---|---|---|
| `unplacedFraction` | number | The share of the decompressed round's bytes that the segmenter placed in no channel. Above 0.005 (0.5 %) the timeline is void. |
| `tlvErrors` | integer | The number of TLV decode errors. |
| `tlvTokens` | integer | The number of TLV tokens decoded. |
| `movementRecords` | integer | The number of movement records decoded. |
| `movementBadFraction` | number | The share of movement envelopes that failed to decode. |

### timeline.clock.phases[]

| Field | Type | Description |
|---|---|---|
| `phase` | string | `Prep`, `Action` or `PostPlant`. |
| `tick` | integer | The replay tick where the phase starts. |
| `roundClockMs` | integer | The millisecond round clock (milliseconds remaining in the phase) where the phase starts. |

### timeline.events[].type

| Field | Type | Description |
|---|---|---|
| `name` | string | The name for `id`: the constant name in the parser's table, or the fallback the enclosing field describes for an id the table lacks. Names are documented, not enumerated: a newer game build can produce names that are not listed. |
| `id` | integer | The numeric id read from the replay. |

### timeline.events[].data

| Field | Type | Description |
|---|---|---|
| `headshot` | boolean | `Kill` events: the round JSON's `headshot`. Seen in the tested Y11S2 and Y11S3 fixtures. |
| `operator` | [object](#timelineeventstype) | `OperatorSwap` events: the operator swapped to, as `name` and `id`, named as in the round JSON's `matchFeedback[].operator`. Seen in the tested Y11S2 and Y11S3 fixtures. |

### timeline.reinforcements.events[]

| Field | Type | Description |
|---|---|---|
| `tick` | integer | The replay tick of the counter change. |
| `elapsedMs` | integer | The time since the action phase began, in milliseconds (negative during prep), as for `events[].elapsedMs`. |
| `roundClockMs` | integer | The millisecond round clock at `tick`, as for `events[].roundClockMs`. |
| `phase` | string | The clock phase at `tick`: `Prep`, `Action` or `PostPlant`. Omitted when the clock has none. `Prep` on every tested event. |
| `kind` | string | `start` (the counter went down) or `cancel` (it went back up). |
| `count` | integer | By how much the counter changed. |
| `remaining` | integer | The counter after the change. |
| `objects` | array of string | The round-local objects whose state changed in that tick, as hex handles. Omitted when none. |
| `status` | string | `observed`. |
<!-- END GENERATED: timeline -->
