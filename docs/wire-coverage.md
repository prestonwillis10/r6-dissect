# Wire decoder coverage

Measured with `dissect-lab coverage` and `dissect-lab movement --no-payload` on the Y11S2 and Y11S3 fixtures, at commit `ed23219` (the decoders under test are unchanged since the merged `dissect/wire` package on `track/rec-timeline`).

Command per fixture, run from the repository root:

```bash
go run ./cmd/dissect-lab coverage dissect/test/data/replays/valid/<season>/<file>.rec
go run ./cmd/dissect-lab movement --no-payload dissect/test/data/replays/valid/<season>/<file>.rec
```

Busy entities are movement entities with at least the stated number of records over the round. The size column is the decompressed buffer that the walker sees.

| File | Size (bytes) | Unplaced % | TLV envelopes | TLV tokens | TLV errors | Movement records | Movement bad % | Busy entities (>= 3000) | Busy entities (>= 1500) |
|---|---:|---:|---:|---:|---:|---:|---:|---:|---:|
| Y11S2/custom_early_plant | 27619511 | 0.294 | 2619 | 21498 | 0 | 60796 | 0.000 | 0 | 17 |
| Y11S2/custom_solid_snake | 49710628 | 0.171 | 4398 | 31469 | 0 | 109106 | 0.000 | 16 | 31 |
| Y11S3/custom_clubhouse_short | 53549064 | 0.156 | 5155 | 32996 | 0 | 126380 | 0.000 | 14 | 36 |
| Y11S3/custom_fortress_plant | 76179853 | 0.109 | 6123 | 42007 | 0 | 213613 | 0.000 | 40 | 51 |
| Y11S3/custom_lair_plant_stop | 66236205 | 0.128 | 5458 | 39243 | 0 | 164853 | 0.000 | 25 | 43 |

`custom_early_plant` is a short round: it has few movement groups in total, and each group carries at most one record per entity, so no entity can reach the 3000 mark. Its busy count is therefore stated at 1500, and the 1500 column is given for every fixture for comparison.

## Buffer grammar

The decompressed buffer (Y9S1 and later on the fixtures; the Y8 fixtures have no block chain) is:

```text
buffer   = block{x} trailer channel*
block    = [len u32][0 u32][payload: len bytes]        len may be 0
trailer  = [0 u32][N u32][x u32][0 u32]                N = last tick, N > 0; x = number of blocks
channel  = [kind u32][key u64][flag u8][count u64]     then its envelopes; kind = crc32 IEEE of "<Name>Channel"
envelope = [tick u32][len u32][0 u32][payload: len bytes]
```

- `wire.ParsePrelude` reads the block chain forward from offset 0 while the u32 at +4 is 0 and the block fits, and accepts it only when the 16 bytes where it stops are a trailer whose `x` equals the number of blocks. It never scans for the start: on one Y11S2 round three offsets satisfy a chain of exactly `x` blocks.
- `wire.Walk` starts at `Prelude.End + 4` when the chain parses and a valid first channel header is there, and falls back to its own search otherwise. Its 45-byte channel header model begins at the trailer's `N`, so `Layout.Prelude` is chain end + 4 and `UnplacedBytes` still counts it. On 42 rounds from real matches this boundary is right on all 42 (41 before the walk started from the chain).
- Block order is not channel order. One block is the HUD channel's initial state: it has the payload grammar of a TLV envelope (`0x04` and four slots, see `wire.Blocks`) without the trailing empty slots, and `wire.DecodePreludeTLV` decodes it (3,500 to 3,579 tokens, no errors, on the Y11 fixtures). It holds the initial value of the reinforcement counter.
- Fixture values: `Y11S3/custom_lair_plant_stop` 10 blocks `6 4 47722 261 0 582 1952 114 265 33460`, chain end 84446, N 38033. `Y11S2/custom_early_plant` 11 blocks `6 47144 90 221 1952 364 31350 24 0 59 20`, chain end 81318, N 12565. `Y9S1/custom_1` 8 blocks `43982 6 254 605 214 59 0 214081`, chain end 259265, N 44364.

### Channel names

The first four bytes of a channel header's id, read little-endian, are the CRC-32 (IEEE) of the channel's name followed by `Channel`. `wire.ChannelName` and `dissect-lab segments` (`name`) report it. Our `tlv` channel is HUD and our `movement` channel is Entity.

| Name | CRC-32 | Id bytes (wire order) | Our kind |
|---|---|---|---|
| Entity | `0xE3C4A520` | `20 a5 c4 e3` | movement |
| Sound | `0xD354FE63` | `63 fe 54 d3` | unknown |
| FX | `0x3D6AEEF5` | `f5 ee 6a 3d` | unknown |
| HUD | `0x0BDD8FA9` | `a9 8f dd 0b` | tlv |
| Controller | `0x35C4A4AC` | `ac a4 c4 35` | unknown |
| Decal | `0x6F97875F` | `5f 87 97 6f` | unknown |
| Marker | `0xC1C2B926` | `26 b9 c2 c1` | unknown |
| Timeline | `0x832DE4EE` | `ee e4 2d 83` | unknown |
| World | `0x1C78F6E3` | `e3 f6 78 1c` | unknown |
| CameraEffect | `0xF43A4E01` | `01 4e 3a f4` | unknown |
| Deferred | `0x67425EBE` | `be 5e 42 67` | unknown |

Channels per fixture, in buffer order: the three Y11S3 fixtures have Controller, World, Entity, FX, Sound, HUD, Deferred, Timeline, Decal, Marker; `Y11S2/custom_early_plant` has the same plus CameraEffect; `Y11S2/custom_solid_snake` has them with Sound after Timeline; `Y9S1/custom_1` has World, Entity, FX, Sound, HUD, Decal, Marker.

## Check against the acceptance limits

| Limit | Result |
|---|---|
| Unplaced bytes at most 0.5 % | Every row passes. |
| TLV decode errors equal to 0 | Every row passes. |
| Movement bytes skipped at most 0.3 % | Every row passes; no movement envelope was rejected. |

Movement ticks are monotonic within each movement channel in every row. The unplaced bytes are the prelude before the first channel and the short tail after the last envelope.

## Known fields

Fields the timeline reads beyond the clock. Evidence is from the issue #21 probe (plan `2026-10-21-fork-port-10-reinforcement-counter.md`, Part A) over 47 Y11S2/Y11S3 rounds: the 5 fixtures above and 42 rounds from real matches.

| Field | Type | Meaning | Evidence |
|---|---|---|---|
| `67DE20F8` | u32 | Defending team's reinforcements remaining. Read by `reinforceTracker` into `Timeline.Reinforcements`. | Exactly one object writes it per round (47/47); the handle changes only at the side swap. The initial value is in the pre-TLV snapshot as `22 67DE20F8 04 <u32>`, 10 in 47/47 rounds; it is a token of the HUD prelude block, where the reinforcement tracker reads it (the byte search remains as a fallback). TLV values move by ±1 (one coalesced −2) within 0..9; a +1 is a cancelled placement (15 in 47 rounds, 0.3 to 2.9 s after the preceding drop). |
| `FFFD5262` | u32 | Generic object state. Right after a counter change it goes to 1 on the object being reinforced, and back to 0 on the same object on a cancel. | 399/399 counter tokens are followed in the same tick by a state token, direction-consistent in every case; two follow the coalesced −2. It also takes other values (for example 2) on unrelated objects, so it is only read in the run after a counter token. The handles are round-local. |

Fixture values (team = header index of the defenders):

| Fixture | Team | Counter values (TLV) | Used | Cancelled |
|---|---:|---|---:|---:|
| Y11S2/custom_early_plant | 1 | 9 8 7 | 3 | 0 |
| Y11S2/custom_solid_snake | 1 | 9 8 7 6 5 4 3 2 | 8 | 0 |
| Y11S3/custom_clubhouse_short | 0 | 9 8 7 6 5 4 3 2 1 0 | 10 | 0 |
| Y11S3/custom_fortress_plant | 1 | 9 8 7 6 5 4 5 4 3 4 3 2 | 8 | 2 |
| Y11S3/custom_lair_plant_stop | 1 | 9 8 7 6 5 4 3 2 1 | 9 | 0 |

## Reference receiver rule

`wire.DecodeBlock` makes a reference op's target the current object for the value tokens without an explicit receiver that follow it in the same block (the target rule). r6-rec-reverse keeps the reference's owner as the current object (the owner rule). `dissect-lab refrule <round.rec>` decodes the HUD prelude block and the HUD stream, places every such token under both rules, and counts the fields whose tokens land on objects of more than one class (`wire.Graph.Class`); the rule with the lower count is the one the data supports. Run from the repository root, at the commit that added the command:

```text
Y11S2/custom_early_plant     {"tokensAfterRef":1642,"tokensDiffer":1048,"fieldsTarget":63,"fieldsOwner":63,"fieldsMultiClassTarget":25,"fieldsMultiClassOwner":5,"supported":"owner"}
Y11S2/custom_solid_snake     {"tokensAfterRef":1974,"tokensDiffer":1220,"fieldsTarget":63,"fieldsOwner":63,"fieldsMultiClassTarget":26,"fieldsMultiClassOwner":5,"supported":"owner"}
Y11S3/custom_clubhouse_short {"tokensAfterRef":1558,"tokensDiffer":1039,"fieldsTarget":59,"fieldsOwner":59,"fieldsMultiClassTarget":25,"fieldsMultiClassOwner":6,"supported":"owner"}
Y11S3/custom_fortress_plant  {"tokensAfterRef":1444,"tokensDiffer":883,"fieldsTarget":71,"fieldsOwner":71,"fieldsMultiClassTarget":26,"fieldsMultiClassOwner":5,"supported":"owner"}
Y11S3/custom_lair_plant_stop {"tokensAfterRef":1759,"tokensDiffer":1174,"fieldsTarget":59,"fieldsOwner":59,"fieldsMultiClassTarget":25,"fieldsMultiClassOwner":5,"supported":"owner"}
```

The owner rule leaves 4.2 to 5.2 times fewer fields on more than one class on every fixture, so the data supports the owner rule; `DecodeBlock` is not changed here (bans and the reinforcement counter read correctly under the target rule), and a field that shows up on an unexpected object after a reference is most likely the reference owner's.
