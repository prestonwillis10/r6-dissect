package dissect

import (
	"bytes"
	"encoding/json"
	"errors"
	"reflect"
	"strings"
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

// A panic while the layout is read for the channel step costs that step and nothing else: the round
// reads in full with the legacy names, the loss is one wire-pass warning, and runWirePass neither
// walks again (which would repeat the panic) nor warns a second time.
func TestApplyChanEvents_LayoutPanic(t *testing.T) {
	base := readWithoutChanEvents(t, clubhouseShortFixture)
	normal := readFixture(t, clubhouseShortFixture)
	if reflect.DeepEqual(normal.MatchFeedback, base.MatchFeedback) {
		t.Fatal("fixture: the channel step changes nothing, the test would prove nothing")
	}

	saved := wireWalk
	t.Cleanup(func() { wireWalk = saved })
	wireWalk = func([]byte) (wire.Layout, error) { return wire.Layout{}, errors.New("walk failed") }
	failed := readFixtureRound(t, clubhouseShortFixture, false)
	if len(failed.Warnings) != 0 {
		t.Fatalf("a walk that returns an error warns: %+v", failed.Warnings)
	}

	walks := 0
	wireWalk = func([]byte) (wire.Layout, error) { walks++; panic("walk boom") }
	r := readFixtureRound(t, clubhouseShortFixture, false)
	if walks != 1 {
		t.Errorf("%d walks, want 1: runWirePass walked again after the panic", walks)
	}
	if !reflect.DeepEqual(r.MatchFeedback, base.MatchFeedback) {
		t.Error("MatchFeedback differs from the read without the channel step")
	}
	if !reflect.DeepEqual(r.MatchFeedback, failed.MatchFeedback) || r.bansRead != failed.bansRead || !reflect.DeepEqual(r.bans, failed.bans) {
		t.Error("the round differs from one whose walk returned an error")
	}
	if len(r.Warnings) != 1 {
		t.Fatalf("%d warnings, want 1: %+v", len(r.Warnings), r.Warnings)
	}
	w := r.Warnings[0]
	if w.Listener != "wirePass" || w.Count != 1 || !strings.Contains(w.Error, "panic") || !strings.Contains(w.Error, "walk boom") {
		t.Errorf("warning %+v", w)
	}
}

// The channel names a teammate of P4 as the downer of P4: the DBNO takes that name and is marked as
// a team kill. The fixture's own downer is on the other team, so its TeamKill stays false.
func TestApplyChanEvents_SameTeamDown(t *testing.T) {
	base := readWithoutChanEvents(t, clubhouseShortFixture)
	p4, p6 := base.Header.Players[3], base.Header.Players[5]
	if p4.TeamIndex == p6.TeamIndex {
		t.Fatal("fixture: P4 and P6 share a team")
	}
	mate := -1
	for i, p := range base.Header.Players {
		if i != 3 && p.TeamIndex == p4.TeamIndex && p.ID != 0 && p.ID != p4.ID && p.Username != "" {
			mate = i
			break
		}
	}
	if mate < 0 {
		t.Fatal("fixture: P4 has no teammate")
	}
	stubTimelineEvents(t, func(l wire.Layout) ([]wire.ChanEvent, int, int) {
		events, entries, parsed := wire.TimelineEvents(l)
		for i := range events {
			if events[i].Kind == wire.ChanDown && events[i].Actor == p6.ID {
				events[i].Actor = base.Header.Players[mate].ID
			}
		}
		return events, entries, parsed
	})
	r := readFixture(t, clubhouseShortFixture)
	changed := 0
	for i, u := range r.MatchFeedback {
		b := base.MatchFeedback[i]
		if reflect.DeepEqual(u, b) {
			continue
		}
		changed++
		want := b
		want.Username = base.Header.Players[mate].Username
		want.TeamKill = true
		if b.Type != DBNO || b.Target != p4.Username || !reflect.DeepEqual(u, want) {
			t.Errorf("event %d changed unexpectedly: type %v, teamKill %v, names teammate P%d: %v",
				i, u.Type, u.TeamKill, mate+1, u.Username == want.Username)
		}
	}
	if changed != 1 {
		t.Errorf("%d events changed, want 1 (the DBNO of P4 gains teammate P%d and TeamKill)", changed, mate+1)
	}
}

// The channel names P4 as the downer of P4: the DBNO takes P4's own name and is not a team kill. In
// the round feedback and in the timeline, the teamKill key is left out.
func TestApplyChanEvents_SelfDown(t *testing.T) {
	base := readWithoutChanEvents(t, clubhouseShortFixture)
	p4, p6 := base.Header.Players[3], base.Header.Players[5]
	if p4.ID == 0 || p4.Username == "" || p6.ID == 0 {
		t.Fatal("fixture: P4 or P6 has no account")
	}
	seen := false
	stubTimelineEvents(t, func(l wire.Layout) ([]wire.ChanEvent, int, int) {
		events, entries, parsed := wire.TimelineEvents(l)
		for i := range events {
			if events[i].Kind == wire.ChanDown && events[i].Actor == p6.ID && events[i].Target == p4.ID {
				events[i].Actor = p4.ID
				seen = true
			}
		}
		return events, entries, parsed
	})
	r := readFixtureRound(t, clubhouseShortFixture, true)
	if !seen {
		t.Fatal("fixture: the channel has no down of P4 by P6")
	}
	tl, err := r.Timeline()
	if err != nil {
		t.Fatalf("timeline: %v", err)
	}
	if len(r.MatchFeedback) != len(base.MatchFeedback) {
		t.Fatalf("%d events, %d without the step", len(r.MatchFeedback), len(base.MatchFeedback))
	}
	changed := 0
	for i, u := range r.MatchFeedback {
		b := base.MatchFeedback[i]
		if reflect.DeepEqual(u, b) {
			continue
		}
		changed++
		want := b
		want.Username = p4.Username
		if !reflect.DeepEqual(u, want) {
			t.Errorf("event %d changed unexpectedly: type %v, teamKill %v, names P4: %v",
				i, u.Type, u.TeamKill, u.Username == p4.Username)
		}
		if b.Type != DBNO || b.Target != p4.Username {
			continue
		}
		raw, err := json.Marshal(u)
		if err != nil {
			t.Fatal(err)
		}
		if bytes.Contains(raw, []byte(`"teamKill"`)) {
			t.Errorf("event %d: the self-down's round JSON carries teamKill", i)
		}
		found := false
		for _, e := range tl.Events {
			if e.Seq != i {
				continue
			}
			found = true
			if e.Type != DBNO || e.Actor != p4.Username || e.Target != p4.Username {
				t.Errorf("timeline event %d: type %v, actor is P4: %v, target is P4: %v",
					i, e.Type, e.Actor == p4.Username, e.Target == p4.Username)
			}
			if v, ok := e.Data["teamKill"]; ok {
				t.Errorf("timeline event %d: the self-down carries teamKill %v", i, v)
			}
		}
		if !found {
			t.Errorf("no timeline event %d", i)
		}
	}
	if changed != 1 {
		t.Errorf("%d events changed, want 1 (the DBNO of P4 names P4)", changed)
	}
}
