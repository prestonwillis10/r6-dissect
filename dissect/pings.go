package dissect

import (
	"encoding/hex"
	"math"

	wire "github.com/redraskal/r6-dissect/dissect/wire"
)

func init() { registerWireTracker(85, true, newPingsTracker) }

// pingsTracker fills the sidecar's pings from the Marker channel (wire.ParseMarkerEntry). It reads no
// HUD token; finish does all the work: the channel's prelude block first, stamped with the channel's
// opening frame (rule 8 of the rec-extract design), then every non-empty envelope in buffer order.
// When the round has no Marker channel, its prelude block is not found, or any entry does not parse
// exactly, Pings stays nil: a layout we do not recognise gets no key and no error.
type pingsTracker struct{}

func newPingsTracker(*wirePass) wireTracker { return &pingsTracker{} }

func (*pingsTracker) hud(uint32, bool, wire.Token) {}

func (*pingsTracker) finish(p *wirePass) {
	if p.tl == nil {
		return
	}
	entries, ok := channelEntries(p.r.b, p.layout, p.prelude, "Marker", wire.ParseMarkerEntry)
	if !ok {
		return
	}
	p.tl.Pings = &TimelinePings{Events: pingsFrom(entries, p.r.Header.Players, p.characters, p.r.frameSecondsAt)}
}

// entryAt is one parsed channel entry and the tick it is stamped with.
type entryAt[E any] struct {
	tick uint32
	e    E
}

// markerAt is one parsed Marker channel entry.
type markerAt = entryAt[wire.MarkerEntry]

// channelEntries parses the prelude block of channel (tick: Prelude.ChannelPayload's first) and then
// every non-empty envelope of every channel of that name, in buffer order. An empty prelude block adds
// nothing, as an empty envelope does. ok is false when the layout has no such channel, the prelude
// block is not found, or any entry does not parse.
func channelEntries[E any](b []byte, l wire.Layout, pre wire.Prelude, channel string, parse func([]byte) (E, bool)) ([]entryAt[E], bool) {
	base, first, ok := pre.ChannelPayload(b, l, channel)
	if !ok {
		return nil, false
	}
	var out []entryAt[E]
	if len(base) > 0 {
		e, ok := parse(base)
		if !ok {
			return nil, false
		}
		out = append(out, entryAt[E]{tick: first, e: e})
	}
	for _, c := range l.Channels {
		if !c.HasHeader || wire.ChannelName(c.ID) != channel {
			continue
		}
		for _, env := range c.Envelopes {
			if len(env.Payload) == 0 {
				continue
			}
			e, ok := parse(env.Payload)
			if !ok {
				return nil, false
			}
			out = append(out, entryAt[E]{tick: env.Tick, e: e})
		}
	}
	return out, true
}

// secondsAt returns seconds(tick) as a pointer, nil when the frame table does not cover tick.
func secondsAt(seconds func(uint32) (float64, bool), tick uint32) *float64 {
	s, ok := seconds(tick)
	if !ok {
		return nil
	}
	return &s
}

// markerKey identifies a Marker record; a record whose key was seen before is a re-send.
type markerKey struct {
	ref        wire.Handle
	targetType [8]byte
	x, y, z    uint32
	kind, flag uint32
	cleared    byte
}

// pingsFrom turns Marker entries, in the order given, into pings and spots. A record whose key (ref,
// target type, position bits, kind, flag, cleared) was seen before is a re-send and is dropped, and a
// cleared record (the removal of a ping) adds nothing. A flag-0 record whose ref is a header account
// is a "ping" by that player, with its target type when non-zero. A flag-non-zero kind-6 record whose
// ref is a character in characters is a "spot" of that character's owner; no record names the
// spotter. Any other record is skipped. The result is never nil.
func pingsFrom(entries []markerAt, players []Player, characters map[wire.Handle]int, seconds func(uint32) (float64, bool)) []TimelinePing {
	accounts := make(map[uint64]int, len(players))
	for i, pl := range players {
		if _, dup := accounts[pl.ID]; !dup && pl.ID != 0 {
			accounts[pl.ID] = i
		}
	}
	seen := map[markerKey]bool{}
	out := []TimelinePing{}
	for _, at := range entries {
		for _, r := range at.e.Records {
			k := markerKey{
				ref: r.Ref, targetType: r.TargetType,
				x: math.Float32bits(r.X), y: math.Float32bits(r.Y), z: math.Float32bits(r.Z),
				kind: r.Kind, flag: r.Flag, cleared: r.Cleared,
			}
			if seen[k] {
				continue
			}
			seen[k] = true
			if r.Cleared != 0 {
				continue
			}
			ev := TimelinePing{Tick: at.tick, X: r.X, Y: r.Y, Z: r.Z}
			switch {
			case r.Flag == 0:
				i, ok := accounts[r.Account()]
				if !ok {
					continue
				}
				ev.Kind, ev.Player = "ping", players[i].Username
				if r.TargetType != ([8]byte{}) {
					ev.TargetType = hex.EncodeToString(r.TargetType[:])
				}
			case r.Kind == 6:
				i, ok := characters[r.Ref]
				if !ok || i < 0 || i >= len(players) {
					continue
				}
				ev.Kind, ev.Victim = "spot", players[i].Username
			default:
				continue
			}
			ev.TimeSeconds = secondsAt(seconds, at.tick)
			out = append(out, ev)
		}
	}
	return out
}
