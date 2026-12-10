// Layout ported from github.com/SorrowXXX/r6-rec-reverse (commit e871d52, MIT); verified on our replays, see TestWorldEvents_Fixtures.

package wire

import "encoding/binary"

// Phases carried by a World channel entry.
const (
	WorldPhasePrep   uint16 = 0x0004 // preparation phase (45,000 ms on our files)
	WorldPhaseAction uint16 = 0x0008 // action phase (180,000 ms)
	WorldPhaseEnd    uint16 = 0x0010 // the round is decided (3,000 ms)
)

// WorldEvent is one World channel entry:
//
//	[mask u8]                 mask in 1..7
//	[duration u32 ms]         if mask&1
//	[round u8]                if mask&2
//	[phase u16]               if mask&4
type WorldEvent struct {
	Tick        uint32
	DurationMs  uint32
	HasDuration bool
	Round       uint8
	HasRound    bool
	Phase       uint16
	HasPhase    bool
}

// ParseWorldEntry parses one World channel payload. It fails unless the mask is 1..7 and the
// fields it announces end exactly at the end of p. Tick is left 0.
func ParseWorldEntry(p []byte) (WorldEvent, bool) {
	if len(p) == 0 || p[0] == 0 || p[0]&^0x07 != 0 {
		return WorldEvent{}, false
	}
	mask, q := p[0], 1
	var ev WorldEvent
	if mask&1 != 0 {
		if len(p)-q < 4 {
			return WorldEvent{}, false
		}
		ev.DurationMs, ev.HasDuration = binary.LittleEndian.Uint32(p[q:]), true
		q += 4
	}
	if mask&2 != 0 {
		if len(p)-q < 1 {
			return WorldEvent{}, false
		}
		ev.Round, ev.HasRound = p[q], true
		q++
	}
	if mask&4 != 0 {
		if len(p)-q < 2 {
			return WorldEvent{}, false
		}
		ev.Phase, ev.HasPhase = binary.LittleEndian.Uint16(p[q:]), true
		q += 2
	}
	if q != len(p) {
		return WorldEvent{}, false
	}
	return ev, true
}

// WorldEvents parses every non-empty envelope of every World channel of l, in buffer order.
// entries counts the non-empty envelopes and parsed those that ParseWorldEntry accepted; events
// holds the parsed ones with their envelope's tick.
func WorldEvents(l Layout) (events []WorldEvent, entries, parsed int) {
	for _, c := range l.Channels {
		if !c.HasHeader || ChannelName(c.ID) != "World" {
			continue
		}
		for _, e := range c.Envelopes {
			if len(e.Payload) == 0 {
				continue
			}
			entries++
			ev, ok := ParseWorldEntry(e.Payload)
			if !ok {
				continue
			}
			ev.Tick = e.Tick
			events = append(events, ev)
			parsed++
		}
	}
	return events, entries, parsed
}
