package dissect

import (
	wire "github.com/redraskal/r6-dissect/dissect/wire"
)

func init() { registerWireTracker(75, true, newBombSiteTracker) }

// bombSiteTracker reads the map's bomb entities from the Entity channel: each bomb's long record
// (wire.ParseBombRecord) and the component updates on it (wire.ParseBombUpdate). finish writes
// Timeline.BombSite from the two active bombs. The slot is not A or B and is not tied to the order of
// Header.Site; naming the site is section 09's.
type bombSiteTracker struct {
	bombs   map[wire.Handle]*bombState
	dropped map[wire.Handle]bool // handles with two different long records
}

// bombState is what one bomb entity's records said.
type bombState struct {
	rec         wire.BombRecord
	globalRead  bool   // an update with the global field came after the long record
	planted     bool   // the global field had wire.BombPlanted
	plantedTick uint32 // the first such update
}

// bombSiteOff is the tracker of a round it does not apply to. It does not read the Entity channel.
type bombSiteOff struct{}

func (bombSiteOff) hud(uint32, bool, wire.Token) {}
func (bombSiteOff) finish(*wirePass)             {}

// newBombSiteTracker reads the Entity channel only in Bomb and QuickMatchBomb rounds from Y11S2
// build 9838928, the layouts we verified.
func newBombSiteTracker(p *wirePass) wireTracker {
	h := p.r.Header
	if (h.GameMode != Bomb && h.GameMode != QuickMatchBomb) || h.CodeVersion < Y11S2 {
		return bombSiteOff{}
	}
	return &bombSiteTracker{bombs: map[wire.Handle]*bombState{}, dropped: map[wire.Handle]bool{}}
}

func (*bombSiteTracker) hud(uint32, bool, wire.Token) {}

// entity keeps the first long record of each handle; a second, different one drops the handle. On a
// known bomb it notes that a global field was read and the first tick whose global field has
// wire.BombPlanted. Updates before the long record, and every other record shape, are ignored.
func (t *bombSiteTracker) entity(tick uint32, rec wire.Record) {
	if br, ok := wire.ParseBombRecord(rec.Tag, rec.Payload); ok {
		if t.dropped[rec.Entity] {
			return
		}
		switch s := t.bombs[rec.Entity]; {
		case s == nil:
			t.bombs[rec.Entity] = &bombState{rec: br}
		case s.rec != br:
			delete(t.bombs, rec.Entity)
			t.dropped[rec.Entity] = true
		}
		return
	}
	c, ok := wire.ParseBombUpdate(rec.Tag, rec.Payload)
	if !ok || c.Mask&wire.BombGlobal == 0 {
		return
	}
	s := t.bombs[rec.Entity]
	if s == nil {
		return
	}
	s.globalRead = true
	if c.Global&wire.BombPlanted != 0 && !s.planted {
		s.planted, s.plantedTick = true, tick
	}
}

// finish writes Timeline.BombSite when exactly two bombs are active, with slots 1 and 2, and a global
// field was read on either of them. Planted is read from those two only. Otherwise the key is absent.
func (t *bombSiteTracker) finish(p *wirePass) {
	if p.tl == nil {
		return
	}
	var pair [2]wire.Handle
	var bySlot [2]*bombState
	active := 0
	for h, s := range t.bombs {
		if !s.rec.Active {
			continue
		}
		active++
		if i := s.rec.Slot - 1; bySlot[i] == nil { // Slot is 1 or 2 (wire.ParseBombRecord)
			pair[i], bySlot[i] = h, s
		}
	}
	if active != 2 || bySlot[0] == nil || bySlot[1] == nil || (!bySlot[0].globalRead && !bySlot[1].globalRead) {
		return
	}
	out := &TimelineBombSite{Bombs: make([]TimelineBomb, 0, 2)}
	for i, s := range bySlot {
		out.Bombs = append(out.Bombs, TimelineBomb{Entity: pair[i].String(), Slot: s.rec.Slot, X: s.rec.X, Y: s.rec.Y, Z: s.rec.Z})
		if s.planted && (!out.Planted || s.plantedTick < *out.PlantedTick) {
			tick := s.plantedTick
			out.Planted, out.PlantedTick = true, &tick
		}
	}
	if out.Planted {
		if sec, ok := p.r.frameSecondsAt(*out.PlantedTick); ok {
			out.PlantedSeconds = &sec
		}
	}
	p.tl.BombSite = out
}
