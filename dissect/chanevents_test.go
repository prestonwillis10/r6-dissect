package dissect

import (
	"reflect"
	"testing"

	wire "github.com/redraskal/r6-dissect/dissect/wire"
)

func TestPairChanEvents(t *testing.T) {
	names := map[uint64]string{1: "a", 2: "b", 3: "c"}
	username := func(account uint64) (string, bool) {
		n, ok := names[account]
		return n, ok
	}
	down := func(tick uint32, actor, target uint64) wire.ChanEvent {
		return wire.ChanEvent{Kind: wire.ChanDown, Tick: tick, Actor: actor, Target: target}
	}
	dbno := func(target string) MatchUpdate { return MatchUpdate{Type: DBNO, Target: target} }

	for _, tc := range []struct {
		name     string
		events   []wire.ChanEvent
		kind     wire.ChanEventKind
		typ      MatchUpdateType
		feedback []MatchUpdate
		ticks    []uint32
		want     []int
	}{
		{"one down, one DBNO of that target",
			[]wire.ChanEvent{down(1000, 1, 2)}, wire.ChanDown, DBNO,
			[]MatchUpdate{{Type: Kill, Target: "b"}, dbno("b")}, []uint32{1000, 1003}, []int{1}},
		{"two downs of one target 3,000 ticks apart take their own events in order",
			[]wire.ChanEvent{down(1000, 1, 2), down(4000, 3, 2)}, wire.ChanDown, DBNO,
			[]MatchUpdate{dbno("b"), dbno("b")}, []uint32{1002, 4001}, []int{0, 1}},
		{"the nearer of two DBNO events wins, and is not taken twice",
			[]wire.ChanEvent{down(4000, 3, 2), down(4100, 1, 2)}, wire.ChanDown, DBNO,
			[]MatchUpdate{dbno("b"), dbno("b")}, []uint32{3990, 4005}, []int{1, 0}},
		{"a DBNO 251 ticks away is not paired",
			[]wire.ChanEvent{down(1000, 1, 2)}, wire.ChanDown, DBNO,
			[]MatchUpdate{dbno("b")}, []uint32{1251}, []int{-1}},
		{"a DBNO 250 ticks away is paired",
			[]wire.ChanEvent{down(1000, 1, 2)}, wire.ChanDown, DBNO,
			[]MatchUpdate{dbno("b")}, []uint32{750}, []int{0}},
		{"an unknown actor is not paired",
			[]wire.ChanEvent{down(1000, 9, 2)}, wire.ChanDown, DBNO,
			[]MatchUpdate{dbno("b")}, []uint32{1000}, []int{-1}},
		{"account 0 as actor is not paired",
			[]wire.ChanEvent{down(1000, 0, 2)}, wire.ChanDown, DBNO,
			[]MatchUpdate{dbno("b")}, []uint32{1000}, []int{-1}},
		{"an unknown target is not paired",
			[]wire.ChanEvent{down(1000, 1, 9)}, wire.ChanDown, DBNO,
			[]MatchUpdate{dbno("b")}, []uint32{1000}, []int{-1}},
		{"a channel down with no DBNO",
			[]wire.ChanEvent{down(1000, 1, 2)}, wire.ChanDown, DBNO,
			[]MatchUpdate{{Type: Kill, Target: "b"}}, []uint32{1000}, []int{-1}},
		{"a DBNO of another target is never taken",
			[]wire.ChanEvent{down(1000, 1, 2)}, wire.ChanDown, DBNO,
			[]MatchUpdate{dbno("c")}, []uint32{1000}, []int{-1}},
		{"other kinds get -1 and are not paired",
			[]wire.ChanEvent{{Kind: wire.ChanKill, Tick: 1000, Actor: 1, Target: 2}, down(1001, 1, 2)}, wire.ChanDown, DBNO,
			[]MatchUpdate{dbno("b")}, []uint32{1000}, []int{-1, 0}},
		{"a self-revive pairs with the target's Revive",
			[]wire.ChanEvent{down(900, 1, 2), {Kind: wire.ChanRevive, Tick: 1000, Actor: 2, Target: 2}}, wire.ChanRevive, Revive,
			[]MatchUpdate{dbno("b"), {Type: Revive, Target: "b"}}, []uint32{900, 1001}, []int{-1, 1}},
	} {
		got := pairChanEvents(tc.events, tc.kind, tc.typ, tc.feedback, tc.ticks, username)
		if !reflect.DeepEqual(got, tc.want) {
			t.Errorf("%s: got %v, want %v", tc.name, got, tc.want)
		}
	}
}

const clubhouseShortFixture = "test/data/replays/valid/Y11S3/custom_clubhouse_short.rec"

// stubTimelineEvents replaces the Timeline channel parser for the test.
func stubTimelineEvents(t *testing.T, fn func(wire.Layout) ([]wire.ChanEvent, int, int)) {
	t.Helper()
	old := timelineEvents
	timelineEvents = fn
	t.Cleanup(func() { timelineEvents = old })
}

// readWithoutChanEvents reads path with the Timeline channel reported absent.
func readWithoutChanEvents(t *testing.T, path string) *Reader {
	t.Helper()
	stubTimelineEvents(t, func(wire.Layout) ([]wire.ChanEvent, int, int) { return nil, 0, 0 })
	r := readFixture(t, path)
	timelineEvents = wire.TimelineEvents
	return r
}

func TestApplyChanEvents_Fixture(t *testing.T) {
	base := readWithoutChanEvents(t, clubhouseShortFixture)
	r := readFixture(t, clubhouseShortFixture)
	if len(r.MatchFeedback) != len(base.MatchFeedback) {
		t.Fatalf("%d events, %d without the step", len(r.MatchFeedback), len(base.MatchFeedback))
	}
	p4, p6 := r.Header.Players[3], r.Header.Players[5]
	changed := 0
	for i, u := range r.MatchFeedback {
		b := base.MatchFeedback[i]
		if reflect.DeepEqual(u, b) {
			continue
		}
		changed++
		want := b
		want.Username = p6.Username
		if b.Type != DBNO || b.Target != p4.Username || b.Username != "" || !reflect.DeepEqual(u, want) {
			t.Errorf("event %d changed:\n got %+v\nfrom %+v", i, u, b)
		}
	}
	if changed != 1 {
		t.Errorf("%d events changed, want 1 (the DBNO of P4 gains P6)", changed)
	}
}

func TestApplyChanEvents_AllOrNothing(t *testing.T) {
	base := readWithoutChanEvents(t, clubhouseShortFixture)
	stubTimelineEvents(t, func(l wire.Layout) ([]wire.ChanEvent, int, int) {
		events, entries, parsed := wire.TimelineEvents(l)
		if entries == 0 || parsed != entries {
			t.Fatalf("fixture: %d entries, %d parsed", entries, parsed)
		}
		return events, entries, parsed - 1
	})
	r := readFixture(t, clubhouseShortFixture)
	if !reflect.DeepEqual(r.MatchFeedback, base.MatchFeedback) {
		t.Error("an entry that did not parse still changed the feedback")
	}
}
