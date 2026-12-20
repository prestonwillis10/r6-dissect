package dissect

import (
	"sort"

	wire "github.com/redraskal/r6-dissect/dissect/wire"
)

func init() { registerWireTracker(45, true, newWatchingTracker) }

// watchingTracker fills the timeline's watching key from the Controller channel's observed entity
// (the 0x0100 field). It reads no HUD token: in finish it parses the Controller prelude entry and
// stream itself, and, finishing before the time base (order 60), it reads the frame table and the
// World channel itself.
type watchingTracker struct{}

func newWatchingTracker(*wirePass) wireTracker { return &watchingTracker{} }

func (*watchingTracker) hud(uint32, bool, wire.Token) {}

func (*watchingTracker) finish(p *wirePass) {
	if p.tl == nil {
		return
	}
	var stream []wire.Envelope
	if c, ok := p.layout.Channel("Controller"); ok {
		stream = c.Envelopes
	}
	pre, first, ok := p.prelude.ChannelPayload(p.r.b, p.layout, "Controller")
	if !ok {
		return
	}
	entries, ok := watchEntries(pre, first, stream)
	if !ok {
		return
	}
	players := p.r.Header.Players
	r := watchRound{
		players:  make([]string, len(players)),
		accounts: make([]uint64, len(players)),
		own:      p.characters,
		phases:   p.tl.Clock.Phases,
		first:    first,
		end:      p.tl.Clock.TickLast,
		deaths:   watchDeaths(players, p.tl.Events),
		seconds:  p.r.frameSecondsAt,
	}
	for i, pl := range players {
		r.players[i], r.accounts[i] = pl.Username, pl.ID
	}
	if events, n, parsed := wire.WorldEvents(p.layout); n > 0 && n == parsed {
		for _, ev := range events {
			if ev.HasPhase && ev.Phase == wire.WorldPhaseEnd {
				r.end = ev.Tick
				break
			}
		}
	}
	p.tl.Watching = buildWatching(r, entries)
}

// watchEntry is one parsed Controller entry and the tick it is read at.
type watchEntry struct {
	tick uint32
	els  []wire.ControllerElement
}

// watchEntries returns the Controller prelude entry at tick first, then every non-empty stream
// entry in buffer order. ok is false when no layout parses every non-empty stream entry, or when
// the prelude entry is empty or does not parse under that layout.
func watchEntries(prelude []byte, first uint32, stream []wire.Envelope) ([]watchEntry, bool) {
	payloads := make([][]byte, len(stream))
	for i, e := range stream {
		payloads[i] = e.Payload
	}
	l, ok := wire.DetectControllerLayout(payloads)
	if !ok {
		return nil, false
	}
	els, ok := wire.ParseControllerEntry(prelude, l)
	if !ok {
		return nil, false
	}
	out := []watchEntry{{tick: first, els: els}}
	for _, e := range stream {
		if len(e.Payload) == 0 {
			continue
		}
		els, _ := wire.ParseControllerEntry(e.Payload, l) // parses: the layout was detected on these payloads
		out = append(out, watchEntry{tick: e.Tick, els: els})
	}
	return out, true
}

// watchDeaths returns each player's death tick: the earliest Kill naming them as target or Death
// naming them as actor (the rule of Reader.isDead).
func watchDeaths(players []Player, events []TimelineEvent) map[int]uint32 {
	index := make(map[string]int, len(players))
	for i, pl := range players {
		if _, dup := index[pl.Username]; !dup {
			index[pl.Username] = i
		}
	}
	out := map[int]uint32{}
	for _, e := range events {
		var name string
		switch e.Type {
		case Kill:
			name = e.Target
		case Death:
			name = e.Actor
		default:
			continue
		}
		i, ok := index[name]
		if !ok {
			continue
		}
		if t, seen := out[i]; !seen || e.Tick < t {
			out[i] = e.Tick
		}
	}
	return out
}

// watchRound is what buildWatching needs to know about the round besides the Controller entries.
type watchRound struct {
	players  []string            // header usernames, in header order
	accounts []uint64            // header account ids, in header order
	own      map[wire.Handle]int // character entity → player index (wirePass.characters)
	phases   []TimelinePhase     // the clock phases, in tick order
	first    uint32              // the Controller prelude entry's frame (rule 8)
	end      uint32              // the round end: the World end entry, else the timeline's last tick
	deaths   map[int]uint32      // player index → death tick
	seconds  func(tick uint32) (float64, bool)
}

// buildWatching makes each change of a header player's observed entity a session. Entries are read
// in order up to r.end; an element changes the player's observed entity when it carries one that
// differs from the current one. The change closes the open session at the entry's tick and opens a
// new one unless the entity is null or the player's own character. Sessions still open close at
// r.end; sessions of no length are dropped. It returns nil when there is no entry (no prelude
// entry), no phase, or when the frame table does not cover r.first and r.end.
func buildWatching(r watchRound, entries []watchEntry) *TimelineWatching {
	if len(entries) == 0 || len(r.phases) == 0 || r.seconds == nil || r.end < r.first {
		return nil
	}
	if _, ok := r.seconds(r.first); !ok {
		return nil
	}
	if _, ok := r.seconds(r.end); !ok {
		return nil
	}
	index := make(map[uint64]int, len(r.accounts))
	for i, a := range r.accounts {
		if _, dup := index[a]; !dup && a != 0 {
			index[a] = i
		}
	}

	type open struct {
		entity wire.Handle
		start  uint32
		active bool
	}
	type span struct {
		player     int
		entity     wire.Handle
		start, end uint32
	}
	current := make([]wire.Handle, len(r.players))
	opened := make([]open, len(r.players))
	var spans []span
	closeAt := func(i int, tick uint32) {
		if o := opened[i]; o.active && tick > o.start {
			spans = append(spans, span{player: i, entity: o.entity, start: o.start, end: tick})
		}
		opened[i] = open{}
	}
	for _, en := range entries {
		if en.tick > r.end {
			continue
		}
		for _, e := range en.els {
			i, ok := index[e.Account]
			if !ok || !e.HasObserved || e.Observed == current[i] {
				continue
			}
			current[i] = e.Observed
			closeAt(i, en.tick)
			if e.Observed.IsNull() {
				continue
			}
			if j, isChar := r.own[e.Observed]; isChar && j == i {
				continue
			}
			opened[i] = open{entity: e.Observed, start: en.tick, active: true}
		}
	}
	for i := range opened {
		closeAt(i, r.end)
	}
	sort.SliceStable(spans, func(a, b int) bool {
		if spans[a].start != spans[b].start {
			return spans[a].start < spans[b].start
		}
		return spans[a].player < spans[b].player
	})

	// Boundaries of the totals: counting starts at the first phase (Prep when the clock has one);
	// action time starts at the first phase that is not Prep.
	countFrom := r.phases[0].Tick
	action, hasAction := uint32(0), false
	for _, ph := range r.phases {
		if ph.Phase != PrepPhase {
			action, hasAction = ph.Tick, true
			break
		}
	}
	at := func(tick uint32) float64 {
		s, _ := r.seconds(tick) // covered: every tick used lies in [r.first, r.end]
		return s
	}
	ptr := func(v float64) *float64 { return &v }

	out := &TimelineWatching{Sessions: []TimelineWatchSession{}, Totals: make([]TimelineWatchTotal, len(r.players))}
	devices := make([]map[wire.Handle]bool, len(r.players))
	for i, name := range r.players {
		out.Totals[i].Player = name
		devices[i] = map[wire.Handle]bool{}
	}
	for _, s := range spans {
		death, dead := r.deaths[s.player]
		out.Sessions = append(out.Sessions, TimelineWatchSession{
			Player:       r.players[s.player],
			Entity:       s.entity.String(),
			StartTick:    s.start,
			EndTick:      s.end,
			StartSeconds: ptr(at(s.start)),
			EndSeconds:   ptr(at(s.end)),
			Phase:        watchPhaseAt(r.phases, s.start),
			AfterDeath:   dead && s.start >= death,
		})
		tot := &out.Totals[s.player]
		tot.Sessions++
		devices[s.player][s.entity] = true

		// Cut the span at the counting start, the action start and the death tick, and add each
		// piece to its bucket.
		cuts := []uint32{s.start, s.end}
		for _, c := range []struct {
			tick uint32
			has  bool
		}{{countFrom, true}, {action, hasAction}, {death, dead}} {
			if c.has && c.tick > s.start && c.tick < s.end {
				cuts = append(cuts, c.tick)
			}
		}
		sort.Slice(cuts, func(a, b int) bool { return cuts[a] < cuts[b] })
		for k := 0; k+1 < len(cuts); k++ {
			from, to := cuts[k], cuts[k+1]
			d := at(to) - at(from)
			switch {
			case from < countFrom:
			case dead && from >= death:
				tot.AfterDeathSeconds += d
			case hasAction && from >= action:
				tot.ActionSeconds += d
			default:
				tot.PrepSeconds += d
			}
		}
	}
	for i := range out.Totals {
		out.Totals[i].Devices = len(devices[i])
	}
	return out
}

// watchPhaseAt is the last phase at or before tick, else the first.
func watchPhaseAt(phases []TimelinePhase, tick uint32) RoundPhase {
	ph := phases[0].Phase
	for _, p := range phases {
		if p.Tick > tick {
			break
		}
		ph = p.Phase
	}
	return ph
}
