// Layout ported from github.com/SorrowXXX/r6-rec-reverse (commit e871d52, MIT); verified on our replays, see TestTimelineEvents_Fixtures.

package wire

import (
	"encoding/binary"
	"sort"
)

// ChanEventKind is the kind of a Timeline channel event. The values are the tagged form's kind byte.
type ChanEventKind uint8

const (
	ChanKill     ChanEventKind = 1 // a kill; actor equal to target is a player killing themselves
	ChanTeamKill ChanEventKind = 2
	ChanSuicide  ChanEventKind = 3 // tagged form only; no record of this kind is on our replays
	ChanDown     ChanEventKind = 5
	ChanRevive   ChanEventKind = 7
	ChanPhase    ChanEventKind = 9
	ChanDefuser  ChanEventKind = 10
)

func (k ChanEventKind) String() string {
	switch k {
	case ChanKill:
		return "kill"
	case ChanTeamKill:
		return "teamKill"
	case ChanSuicide:
		return "suicide"
	case ChanDown:
		return "down"
	case ChanRevive:
		return "revive"
	case ChanPhase:
		return "phase"
	case ChanDefuser:
		return "defuser"
	default:
		return "unknown"
	}
}

// ChanEvent is one event of the Timeline channel. Players are account ids, equal to
// Header.Players[i].ID. The record's source handle is read and left out.
type ChanEvent struct {
	Kind          ChanEventKind
	Tick          uint32
	Actor, Target uint64 // account ids; 0 when the kind has none
	Weapon        uint64 // ChanKill, ChanTeamKill, ChanSuicide
	Headshot      bool   // ChanKill, ChanTeamKill
	Phase         uint32 // ChanPhase
	Action        uint8  // ChanDefuser: 1 plant start, 2 plant complete on our replays
}

// timelineMaxCount bounds every count of an entry. The largest list on our replays holds a few dozen
// events; the bound keeps a misread count from being taken as a list.
const timelineMaxCount = 4096

// timelineMaxSide bounds the side word of a seat.
const timelineMaxSide = 16

// The five-list form's kill kinds. Kind 2 is on our replays only with the actor equal to the target
// (2 of 2 records); it is read as a ChanKill, which a consumer treats as a self-kill, and a record of
// it with two accounts fails the entry.
const (
	fiveListKill     = 1
	fiveListSelfKill = 2
	fiveListTeamKill = 3
)

// chanReader reads little-endian values from p and records the first read past its end.
type chanReader struct {
	p   []byte
	q   int
	bad bool
}

func (r *chanReader) take(k int) []byte {
	if r.bad || k > len(r.p)-r.q {
		r.bad = true
		return nil
	}
	b := r.p[r.q : r.q+k]
	r.q += k
	return b
}

func (r *chanReader) u8() uint8 {
	if b := r.take(1); b != nil {
		return b[0]
	}
	return 0
}

func (r *chanReader) u32() uint32 {
	if b := r.take(4); b != nil {
		return binary.LittleEndian.Uint32(b)
	}
	return 0
}

func (r *chanReader) u64() uint64 {
	if b := r.take(8); b != nil {
		return binary.LittleEndian.Uint64(b)
	}
	return 0
}

// count reads a list count and fails it above timelineMaxCount.
func (r *chanReader) count() int {
	n := r.u32()
	if n > timelineMaxCount {
		r.bad = true
	}
	return int(n)
}

// seat reads [account u64][image u64][side u32] and returns the account; a side above
// timelineMaxSide fails the read.
func (r *chanReader) seat() uint64 {
	account := r.u64()
	r.u64()
	if r.u32() > timelineMaxSide {
		r.bad = true
	}
	return account
}

// done reports whether every read fitted and the last one ended at the end of p.
func (r *chanReader) done() bool { return !r.bad && r.q == len(r.p) }

// ParseTimelineEntry parses one Timeline channel entry payload: the tagged form (Y11S3), else the
// five-list form (Y11S2 build 9838928). It fails unless one of them reads p to its last byte; the
// result is nil whenever ok is false.
//
//	seat = [account u64][image u64][side u32]            side ≤ 16
//	tagged form:  [n u32] n × ( [kind u8][tick u32] body )
//	  kind 1 kill, 2 team kill:  [weapon u64][source u64][actor seat][target seat][headshot u8 ≤ 1]
//	  kind 3 suicide:            [weapon u64][source u64][target seat]
//	  kind 5 down, 7 revive:     [source u64][actor seat][target seat]
//	  kind 9 phase:              [raw u32]
//	  kind 10 defuser:           [actor seat][action u8]
//	five-list form:
//	  [n u32] n × ( [tick u32][kind u32][actor seat][target seat][weapon u64][source u64][headshot u8] )   kills; kind 3 = team kill
//	                                                     kind 1 kill, 2 kill of oneself (both ChanKill; kind 2 needs actor == target); headshot ≤ 1
//	  [n u32] n × ( [tick u32][actor seat][target seat][source u64] )                                      downs
//	  [n u32] n × ( same )                                                                                 revives
//	  [n u32] n × ( [tick u32][raw u32] )                                                                  phases
//	  [n u32] n × ( [tick u32][action u32][source u64][actor seat] )                                       defuser
//
// Every count is at most 4,096.
func ParseTimelineEntry(p []byte) ([]ChanEvent, bool) {
	if ev, ok := parseTimelineTagged(p); ok {
		return ev, true
	}
	return parseTimelineFiveList(p)
}

func parseTimelineTagged(p []byte) ([]ChanEvent, bool) {
	r := &chanReader{p: p}
	n := r.count()
	if r.bad {
		return nil, false
	}
	events := make([]ChanEvent, 0, n)
	for i := 0; i < n && !r.bad; i++ {
		e := ChanEvent{Kind: ChanEventKind(r.u8()), Tick: r.u32()}
		switch e.Kind {
		case ChanKill, ChanTeamKill:
			e.Weapon = r.u64()
			r.u64() // source
			e.Actor, e.Target = r.seat(), r.seat()
			switch r.u8() {
			case 0:
			case 1:
				e.Headshot = true
			default:
				r.bad = true
			}
		case ChanSuicide:
			e.Weapon = r.u64()
			r.u64() // source
			e.Target = r.seat()
		case ChanDown, ChanRevive:
			r.u64() // source
			e.Actor, e.Target = r.seat(), r.seat()
		case ChanPhase:
			e.Phase = r.u32()
		case ChanDefuser:
			e.Actor = r.seat()
			e.Action = r.u8()
		default:
			r.bad = true
		}
		events = append(events, e)
	}
	if !r.done() {
		return nil, false
	}
	return events, true
}

func parseTimelineFiveList(p []byte) ([]ChanEvent, bool) {
	r := &chanReader{p: p}
	var events []ChanEvent
	n := r.count()
	for i := 0; i < n && !r.bad; i++ {
		e := ChanEvent{Tick: r.u32()}
		raw := r.u32()
		switch raw {
		case fiveListKill, fiveListSelfKill:
			e.Kind = ChanKill
		case fiveListTeamKill:
			e.Kind = ChanTeamKill
		default:
			r.bad = true
		}
		e.Actor, e.Target = r.seat(), r.seat()
		if raw == fiveListSelfKill && e.Actor != e.Target {
			r.bad = true // kind 2 is observed only as a kill of oneself
		}
		e.Weapon = r.u64()
		r.u64() // source
		switch r.u8() {
		case 0:
		case 1:
			e.Headshot = true
		default:
			r.bad = true
		}
		events = append(events, e)
	}
	for _, kind := range [...]ChanEventKind{ChanDown, ChanRevive} {
		n = r.count()
		for i := 0; i < n && !r.bad; i++ {
			e := ChanEvent{Kind: kind, Tick: r.u32()}
			e.Actor, e.Target = r.seat(), r.seat()
			r.u64() // source
			events = append(events, e)
		}
	}
	n = r.count()
	for i := 0; i < n && !r.bad; i++ {
		events = append(events, ChanEvent{Kind: ChanPhase, Tick: r.u32(), Phase: r.u32()})
	}
	n = r.count()
	for i := 0; i < n && !r.bad; i++ {
		e := ChanEvent{Kind: ChanDefuser, Tick: r.u32()}
		action := r.u32()
		if action > 0xFF {
			r.bad = true
		}
		e.Action = uint8(action)
		r.u64() // source
		e.Actor = r.seat()
		events = append(events, e)
	}
	if !r.done() {
		return nil, false
	}
	if events == nil {
		events = []ChanEvent{}
	}
	return events, true
}

// chanEventKey is the union key of TimelineEvents.
type chanEventKey struct {
	kind          ChanEventKind
	tick          uint32
	actor, target uint64
	action        uint8
}

// TimelineEvents returns the union of the entries of every Timeline channel of l, sorted by tick,
// then kind, actor, target and action. Every non-empty entry is the whole list so far, so the union
// is keyed by (kind, tick, actor, target, action); the first record of a key is kept. entries counts
// the non-empty envelopes and parsed those that ParseTimelineEntry accepted. A consumer that needs
// the whole list uses the events only when parsed == entries.
func TimelineEvents(l Layout) (events []ChanEvent, entries, parsed int) {
	seen := map[chanEventKey]bool{}
	for _, c := range l.Channels {
		if !c.HasHeader || ChannelName(c.ID) != "Timeline" {
			continue
		}
		for _, env := range c.Envelopes {
			if len(env.Payload) == 0 {
				continue
			}
			entries++
			list, ok := ParseTimelineEntry(env.Payload)
			if !ok {
				continue
			}
			parsed++
			for _, e := range list {
				k := chanEventKey{e.Kind, e.Tick, e.Actor, e.Target, e.Action}
				if !seen[k] {
					seen[k] = true
					events = append(events, e)
				}
			}
		}
	}
	sort.SliceStable(events, func(i, j int) bool {
		a, b := events[i], events[j]
		switch {
		case a.Tick != b.Tick:
			return a.Tick < b.Tick
		case a.Kind != b.Kind:
			return a.Kind < b.Kind
		case a.Actor != b.Actor:
			return a.Actor < b.Actor
		case a.Target != b.Target:
			return a.Target < b.Target
		default:
			return a.Action < b.Action
		}
	})
	return events, entries, parsed
}
