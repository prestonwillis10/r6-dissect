package main

import (
	"encoding/hex"
	"flag"
	"fmt"
	"math"
	"math/rand"
	"os"
	"slices"

	"github.com/redraskal/r6-dissect/dissect/wire"
)

func init() {
	register("marker", (*lab).marker)
}

// markerLine is one wire.MarkerRecord.
type markerLine struct {
	Channel  string  `json:"channel"` // "Marker"
	Tick     uint32  `json:"tick"`
	Baseline bool    `json:"baseline"` // from the channel's prelude block, stamped with its opening frame
	X        float32 `json:"x"`
	Y        float32 `json:"y"`
	Z        float32 `json:"z"`
	// Ref is the record's ref as a handle when it is not an account (flag != 0); an account is shown
	// only as Player.
	Ref        string `json:"ref,omitempty"`
	TargetType string `json:"targetType"`
	Flag       uint32 `json:"flag"`
	Audience   uint32 `json:"audience"`
	Source     uint32 `json:"source"`
	Number     uint32 `json:"number"`
	Kind       uint32 `json:"kind"`
	Cleared    byte   `json:"cleared"`
	Player     string `json:"player,omitempty"` // flag 0: the pinger, P1..P10 by header order
	Victim     string `json:"victim,omitempty"` // flag != 0: the owner of the character ref, P1..P10
}

// decalLine is one wire.DecalRecord.
type decalLine struct {
	Channel  string  `json:"channel"` // "Decal"
	Tick     uint32  `json:"tick"`
	Baseline bool    `json:"baseline"`
	Target   string  `json:"target"`
	Asset    string  `json:"asset"`
	Family   uint32  `json:"family"`
	X        float32 `json:"x"`
	Y        float32 `json:"y"`
	Z        float32 `json:"z"`
	NX       float32 `json:"nx"`
	NY       float32 `json:"ny"`
	NZ       float32 `json:"nz"`
	Victim   string  `json:"victim,omitempty"` // the owner of the target when it is a character, P1..P10
}

// markerSummary counts one channel's stream entries (the prelude block apart).
type markerSummary struct {
	Channel        string `json:"channel"`
	Entries        int    `json:"entries"`        // non-empty envelopes
	Parsed         int    `json:"parsed"`         // of those, the ones that parse to their last byte
	Records        int    `json:"records"`        // Marker records or decals in the parsed entries
	Unique         int    `json:"unique"`         // Marker: by (ref, target type, position bits, kind, flag, cleared); Decal: by (target, asset, position bits)
	BaselineParsed bool   `json:"baselineParsed"` // the channel's prelude block was found, is not empty and parses
	ShuffledParsed int    `json:"shuffledParsed"` // control: entries that parse after their bytes are shuffled (seed 1)
}

// marker prints one line per Marker record and per decal of a round, the prelude block first and
// then the stream in buffer order; --summary prints one line of counts per channel instead.
func (l *lab) marker(args []string) error {
	var summary bool
	path, err := l.parse("marker", args, func(fs *flag.FlagSet) {
		fs.BoolVar(&summary, "summary", false, "print one line of counts per channel instead of the records")
	})
	if err != nil {
		return err
	}
	r, b, tl, err := readRound(path)
	if err != nil {
		return err
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	lay, err := wire.Walk(b)
	if err != nil {
		return fmt.Errorf("%s: %w", path, err)
	}
	pre, _ := wire.ParsePrelude(b)
	rows, _ := wire.ParseRegistry(raw)
	pre = pre.WithRegistry(rows)

	players := r.Header.Players
	accounts := map[uint64]string{}
	byName := map[string]string{}
	for i, p := range players {
		pn := fmt.Sprintf("P%d", i+1)
		if _, dup := accounts[p.ID]; !dup && p.ID != 0 {
			accounts[p.ID] = pn
		}
		if _, dup := byName[p.Username]; !dup {
			byName[p.Username] = pn
		}
	}
	owners := map[string]string{} // character handle → P1..P10
	for _, e := range tl.Entities {
		if e.Kind == "character" {
			owners[e.ID] = byName[e.Owner]
		}
	}

	if summary {
		for _, s := range []markerSummary{
			summarize(b, lay, pre, "Marker", func(p []byte) ([]any, bool) {
				e, ok := wire.ParseMarkerEntry(p)
				keys := make([]any, len(e.Records))
				for i, m := range e.Records {
					keys[i] = struct {
						ref, target         [8]byte
						x, y, z, kind, flag uint32
						cleared             byte
					}{m.Ref, m.TargetType, math.Float32bits(m.X), math.Float32bits(m.Y), math.Float32bits(m.Z), m.Kind, m.Flag, m.Cleared}
				}
				return keys, ok
			}),
			summarize(b, lay, pre, "Decal", func(p []byte) ([]any, bool) {
				e, ok := wire.ParseDecalEntry(p)
				keys := make([]any, len(e.Decals))
				for i, d := range e.Decals {
					keys[i] = struct {
						target, asset [8]byte
						x, y, z       uint32
					}{d.Target, d.Asset, math.Float32bits(d.X), math.Float32bits(d.Y), math.Float32bits(d.Z)}
				}
				return keys, ok
			}),
		} {
			if err := l.emit(s); err != nil {
				return err
			}
		}
		return nil
	}

	for _, at := range channelPayloads(b, lay, pre, "Marker") {
		e, ok := wire.ParseMarkerEntry(at.payload)
		if !ok {
			continue
		}
		for _, m := range e.Records {
			ln := markerLine{
				Channel: "Marker", Tick: at.tick, Baseline: at.baseline, X: m.X, Y: m.Y, Z: m.Z,
				TargetType: hex.EncodeToString(m.TargetType[:]),
				Flag:       m.Flag, Audience: m.Audience, Source: m.Source, Number: m.Number, Kind: m.Kind, Cleared: m.Cleared,
			}
			if m.Flag == 0 {
				ln.Player = accounts[m.Account()]
			} else {
				ln.Ref, ln.Victim = m.Ref.String(), owners[m.Ref.String()]
			}
			if err := l.emit(ln); err != nil {
				return err
			}
		}
	}
	for _, at := range channelPayloads(b, lay, pre, "Decal") {
		e, ok := wire.ParseDecalEntry(at.payload)
		if !ok {
			continue
		}
		for _, d := range e.Decals {
			ln := decalLine{
				Channel: "Decal", Tick: at.tick, Baseline: at.baseline,
				Target: d.Target.String(), Asset: hex.EncodeToString(d.Asset[:]), Family: d.Family(),
				X: d.X, Y: d.Y, Z: d.Z, NX: d.NX, NY: d.NY, NZ: d.NZ, Victim: owners[d.Target.String()],
			}
			if err := l.emit(ln); err != nil {
				return err
			}
		}
	}
	return nil
}

// channelPayload is one entry of a channel: its prelude block or one non-empty envelope.
type channelPayload struct {
	tick     uint32
	baseline bool
	payload  []byte
}

// channelPayloads returns the prelude block of channel (when found and non-empty, at its opening
// frame) and then every non-empty envelope of every channel of that name, in buffer order.
func channelPayloads(b []byte, lay wire.Layout, pre wire.Prelude, channel string) []channelPayload {
	var out []channelPayload
	if base, first, ok := pre.ChannelPayload(b, lay, channel); ok && len(base) > 0 {
		out = append(out, channelPayload{tick: first, baseline: true, payload: base})
	}
	for _, c := range lay.Channels {
		if !c.HasHeader || wire.ChannelName(c.ID) != channel {
			continue
		}
		for _, env := range c.Envelopes {
			if len(env.Payload) > 0 {
				out = append(out, channelPayload{tick: env.Tick, payload: env.Payload})
			}
		}
	}
	return out
}

// summarize counts one channel; parse returns a comparable key per record and whether the entry parsed.
func summarize(b []byte, lay wire.Layout, pre wire.Prelude, channel string, parse func([]byte) ([]any, bool)) markerSummary {
	s := markerSummary{Channel: channel}
	rng := rand.New(rand.NewSource(1))
	seen := map[any]bool{}
	for _, at := range channelPayloads(b, lay, pre, channel) {
		keys, ok := parse(at.payload)
		if at.baseline {
			s.BaselineParsed = ok
			continue
		}
		s.Entries++
		if ok {
			s.Parsed++
			s.Records += len(keys)
			for _, k := range keys {
				if !seen[k] {
					seen[k] = true
					s.Unique++
				}
			}
		}
		sh := slices.Clone(at.payload)
		rng.Shuffle(len(sh), func(i, j int) { sh[i], sh[j] = sh[j], sh[i] })
		if _, ok := parse(sh); ok {
			s.ShuffledParsed++
		}
	}
	return s
}
