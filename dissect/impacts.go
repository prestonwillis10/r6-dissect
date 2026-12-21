package dissect

import (
	"encoding/hex"

	wire "github.com/redraskal/r6-dissect/dissect/wire"
)

func init() { registerWireTracker(86, true, newImpactsTracker) }

// impactsTracker fills the sidecar's impacts from the Decal channel (wire.ParseDecalEntry), with the
// same reading as the pings tracker: the channel's prelude block first, at the channel's opening
// frame, then every non-empty envelope in buffer order, and no key when any entry does not parse.
type impactsTracker struct{}

func newImpactsTracker(*wirePass) wireTracker { return &impactsTracker{} }

func (*impactsTracker) hud(uint32, bool, wire.Token) {}

func (*impactsTracker) finish(p *wirePass) {
	if p.tl == nil {
		return
	}
	entries, ok := channelEntries(p.r.b, p.layout, p.prelude, "Decal", wire.ParseDecalEntry)
	if !ok {
		return
	}
	p.tl.Impacts = &TimelineImpacts{Events: impactsFrom(entries, p.r.Header.Players, p.characters, p.r.frameSecondsAt)}
}

// decalAt is one parsed Decal channel entry.
type decalAt = entryAt[wire.DecalEntry]

// impactsFrom turns Decal entries, in the order given, into one impact per decal: every family
// (bullet, blood and the unnamed ones), with no de-duplication. The asset and the target handle are
// wire-order hex; victim is the owner of the target when it is a character in characters, whatever
// the asset. Zone records add nothing. The result is never nil.
func impactsFrom(entries []decalAt, players []Player, characters map[wire.Handle]int, seconds func(uint32) (float64, bool)) []TimelineImpact {
	out := []TimelineImpact{}
	for _, at := range entries {
		for _, d := range at.e.Decals {
			ev := TimelineImpact{
				Tick: at.tick, TimeSeconds: secondsAt(seconds, at.tick),
				Asset: hex.EncodeToString(d.Asset[:]),
				X:     d.X, Y: d.Y, Z: d.Z,
			}
			if !d.Target.IsNull() {
				ev.Entity = d.Target.String()
			}
			if i, ok := characters[d.Target]; ok && !d.Target.IsNull() && i >= 0 && i < len(players) {
				ev.Victim = players[i].Username
			}
			out = append(out, ev)
		}
	}
	return out
}
