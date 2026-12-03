package dissect

import (
	"reflect"
	"testing"

	"github.com/redraskal/r6-dissect/dissect/wire"
)

var (
	reinfCtr = wire.Handle{0x0f, 0x73, 0x05, 0xf0}
	reinfW1  = wire.Handle{0x26, 0xc3, 0x04, 0xf0}
	reinfW2  = wire.Handle{0x27, 0xc3, 0x04, 0xf0}
)

func u32Tok(obj wire.Handle, f wire.FieldID, v uint32) wire.Token { return clockTokOn(obj, f, v) }

// fortressTracker feeds the custom_fortress_plant counter sequence, one state token per change.
func fortressTracker() *reinforceTracker {
	tr := newReinforceTracker(10, true)
	prev := 10
	for i, v := range []int{9, 8, 7, 6, 5, 4, 5, 4, 3, 4, 3, 2} {
		tick := uint32(100 * (i + 1))
		tr.observe(tick, u32Tok(reinfCtr, fieldReinforcementsLeft, uint32(v)))
		state := uint32(1)
		if v > prev {
			state = 0
		}
		tr.observe(tick, u32Tok(reinfW1, fieldObjectState, state))
		prev = v
	}
	return tr
}

func deltas(obs []reinforceObs) []int {
	out := make([]int, len(obs))
	for i, o := range obs {
		out[i] = o.Delta
	}
	return out
}

func TestReinforceTracker_FortressSequence(t *testing.T) {
	obs, initial, observed, ok := fortressTracker().observations()
	if !ok || initial != 10 || !observed || len(obs) != 12 {
		t.Fatal(ok, initial, observed, len(obs))
	}
	if d, want := deltas(obs), []int{-1, -1, -1, -1, -1, -1, 1, -1, -1, 1, -1, -1}; !reflect.DeepEqual(d, want) {
		t.Fatalf("deltas %v, want %v", d, want)
	}
	if obs[11].Remaining != 2 {
		t.Fatal(obs[11].Remaining)
	}
	for i, o := range obs {
		if !reflect.DeepEqual(o.Objects, []wire.Handle{reinfW1}) {
			t.Errorf("obs %d objects %v", i, o.Objects)
		}
	}
}

func TestReinforceTracker_CoalescedDrop(t *testing.T) {
	tr := newReinforceTracker(10, true)
	tr.observe(10, u32Tok(reinfCtr, fieldReinforcementsLeft, 9))
	tr.observe(20, u32Tok(reinfCtr, fieldReinforcementsLeft, 8))
	tr.observe(30, u32Tok(reinfCtr, fieldReinforcementsLeft, 6))
	tr.observe(30, u32Tok(reinfW1, fieldObjectState, 1))
	tr.observe(30, u32Tok(reinfW2, fieldObjectState, 1))
	obs, _, _, ok := tr.observations()
	if !ok || len(obs) != 3 || obs[2].Delta != -2 {
		t.Fatal(ok, obs)
	}
	if !reflect.DeepEqual(obs[2].Objects, []wire.Handle{reinfW1, reinfW2}) {
		t.Fatal(obs[2].Objects)
	}
}

func TestReinforceTracker_CancelAfterFirst(t *testing.T) {
	tr := newReinforceTracker(10, true)
	tr.observe(10, u32Tok(reinfCtr, fieldReinforcementsLeft, 9))
	tr.observe(20, u32Tok(reinfCtr, fieldReinforcementsLeft, 10))
	obs, _, _, ok := tr.observations()
	if !ok || !reflect.DeepEqual(deltas(obs), []int{-1, 1}) || obs[1].Remaining != 10 {
		t.Fatal(ok, obs)
	}
}

func TestReinforceTracker_SecondWriterVoids(t *testing.T) {
	tr := newReinforceTracker(10, true)
	tr.observe(10, u32Tok(reinfCtr, fieldReinforcementsLeft, 9))
	tr.observe(20, u32Tok(reinfW2, fieldReinforcementsLeft, 8))
	if _, _, _, ok := tr.observations(); ok {
		t.Fatal("a second writer must void the tracker")
	}
}

func TestReinforceTracker_ObjectRunStops(t *testing.T) {
	tr := newReinforceTracker(10, true)
	tr.observe(10, u32Tok(reinfCtr, fieldReinforcementsLeft, 8))
	tr.observe(10, u32Tok(reinfCtr, wire.FieldID{0xfc, 0xc6, 0xa8, 0x60}, 0)) // on the counter: skipped
	tr.observe(10, u32Tok(reinfW1, fieldObjectState, 1))
	tr.observe(10, u32Tok(reinfW2, wire.FieldID{1, 2, 3, 4}, 0)) // unrelated: ends the run
	tr.observe(10, u32Tok(reinfW2, fieldObjectState, 1))
	tr.observe(11, u32Tok(reinfW2, fieldObjectState, 1))
	obs, _, _, ok := tr.observations()
	if !ok || len(obs) != 1 || obs[0].Delta != -2 {
		t.Fatal(ok, obs)
	}
	if !reflect.DeepEqual(obs[0].Objects, []wire.Handle{reinfW1}) {
		t.Fatal(obs[0].Objects)
	}
}

func TestReinforceTracker_LaterTickStopsRun(t *testing.T) {
	tr := newReinforceTracker(10, true)
	tr.observe(10, u32Tok(reinfCtr, fieldReinforcementsLeft, 9))
	tr.observe(11, u32Tok(reinfW1, fieldObjectState, 1))
	obs, _, _, _ := tr.observations()
	if len(obs) != 1 || len(obs[0].Objects) != 0 {
		t.Fatal(obs)
	}
}

func TestReinforceTracker_NoTokens(t *testing.T) {
	obs, initial, observed, ok := newReinforceTracker(10, true).observations()
	if !ok || len(obs) != 0 || initial != 10 || !observed {
		t.Fatal(ok, obs, initial, observed)
	}
}

func TestReinforceTracker_AssumedInitial(t *testing.T) {
	tr := newReinforceTracker(0, false)
	tr.observe(10, u32Tok(reinfCtr, fieldReinforcementsLeft, 9))
	tr.observe(20, u32Tok(reinfCtr, fieldReinforcementsLeft, 8))
	obs, initial, observed, ok := tr.observations()
	if !ok || initial != 10 || observed || obs[0].Delta != -1 {
		t.Fatal(ok, initial, observed, obs)
	}
}

func TestReinforceTracker_RunCappedAtCount(t *testing.T) {
	tr := newReinforceTracker(10, true)
	tr.observe(10, u32Tok(reinfCtr, fieldReinforcementsLeft, 9))
	tr.observe(10, u32Tok(reinfW1, fieldObjectState, 1))
	tr.observe(10, u32Tok(reinfW2, fieldObjectState, 2)) // unrelated state change in the same tick
	obs, _, _, _ := tr.observations()
	if len(obs) != 1 || !reflect.DeepEqual(obs[0].Objects, []wire.Handle{reinfW1}) {
		t.Fatal(obs)
	}
}

func TestSnapshotInitial(t *testing.T) {
	b := append([]byte{0, 0, 0x22, 0x67, 0xde, 0x20, 0xf8, 0x04, 0x0a, 0, 0, 0}, 0x22, 0x67, 0xde, 0x20, 0xf8, 0x04, 0x07, 0, 0, 0)
	if v, ok := snapshotInitial(b, len(b)); !ok || v != 10 {
		t.Fatal(v, ok)
	}
	if v, ok := snapshotInitial(b, 5); ok {
		t.Fatal(v, ok)
	}
	if v, ok := snapshotInitial(b[:10], 10); ok {
		t.Fatal(v, ok)
	}
	if v, ok := snapshotInitial(b, 11); ok {
		t.Fatal("the u32 must lie before the limit", v)
	}
	if v, ok := snapshotInitial(b, len(b)+100); !ok || v != 10 {
		t.Fatal("a limit past the buffer is clamped", v, ok)
	}
}

func reinfClock() *msClock {
	c := newMsClock()
	c.observe(1, clockTok(fieldRoundTimer, 44))
	c.observe(50, clockTok(fieldRoundClockMs, 44000))
	return c
}

func TestReinforcementsResult_Fortress(t *testing.T) {
	res := reinforcementsResult(fortressTracker(), reinfClock(), 1)
	if res == nil {
		t.Fatal("nil result")
	}
	if res.Team != 1 || res.Initial != 10 || res.InitialStatus != "observed" || res.Remaining != 2 || res.Used != 8 ||
		res.Started != 10 || res.Cancelled != 2 || len(res.Events) != 12 || res.Status != "observed" {
		t.Fatalf("%+v", res)
	}
	if e := res.Events[6]; e.Kind != "cancel" || e.Count != 1 || e.Remaining != 5 {
		t.Fatalf("%+v", e)
	}
	e := res.Events[0]
	if e.Kind != "start" || e.Tick != 100 || e.Phase != PrepPhase || e.RoundClockMs != 44000 || e.ElapsedMs != -44000 || e.Status != "observed" {
		t.Fatalf("%+v", e)
	}
	if !reflect.DeepEqual(e.Objects, []string{"26c304f000000000"}) {
		t.Fatal(e.Objects)
	}
}

func TestReinforcementsResult_AssumedInitial(t *testing.T) {
	tr := newReinforceTracker(0, false)
	tr.observe(10, u32Tok(reinfCtr, fieldReinforcementsLeft, 9))
	res := reinforcementsResult(tr, reinfClock(), 0)
	if res == nil || res.InitialStatus != "assumed" || res.Initial != 10 || res.Used != 1 {
		t.Fatalf("%+v", res)
	}
	if e := res.Events[0]; e.Phase != "" || e.RoundClockMs != 0 || e.ElapsedMs != 0 {
		t.Fatalf("before the first clock sample the time fields stay zero: %+v", e)
	}
}

func TestReinforcementsResult_NoPlacements(t *testing.T) {
	res := reinforcementsResult(newReinforceTracker(10, true), reinfClock(), 0)
	if res == nil || res.Used != 0 || res.Remaining != 10 || res.Events == nil || len(res.Events) != 0 {
		t.Fatalf("%+v", res)
	}
}

func TestReinforcementsResult_Absent(t *testing.T) {
	if res := reinforcementsResult(newReinforceTracker(0, false), reinfClock(), 0); res != nil {
		t.Fatalf("%+v", res)
	}
}

func TestReinforcementsResult_Voided(t *testing.T) {
	tr := newReinforceTracker(10, true)
	tr.observe(10, u32Tok(reinfCtr, fieldReinforcementsLeft, 9))
	tr.observe(20, u32Tok(reinfW2, fieldReinforcementsLeft, 8))
	if res := reinforcementsResult(tr, reinfClock(), 0); res != nil {
		t.Fatalf("%+v", res)
	}
}

func TestDefenseTeam(t *testing.T) {
	r := &Reader{}
	if defenseTeam(r) != -1 {
		t.Fatal("no roles")
	}
	r.Header.Teams[1].Role = Defense
	if defenseTeam(r) != 1 {
		t.Fatal("team 1")
	}
	r.Header.Teams[0].Role = Defense
	if defenseTeam(r) != 0 {
		t.Fatal("first defense team")
	}
}

// A counter token that repeats the last value is no change: no observation, and it opens no
// run, so a state token after it in the same tick is not credited to it.
func TestReinforceTracker_RepeatedValueIgnored(t *testing.T) {
	tr := newReinforceTracker(10, true)
	tr.observe(100, u32Tok(reinfCtr, fieldReinforcementsLeft, 9))
	tr.observe(100, u32Tok(reinfW1, fieldObjectState, 1))
	tr.observe(200, u32Tok(reinfCtr, fieldReinforcementsLeft, 9))
	tr.observe(200, u32Tok(reinfW2, fieldObjectState, 1))
	obs, _, _, ok := tr.observations()
	if !ok || len(obs) != 1 || !reflect.DeepEqual(obs[0].Objects, []wire.Handle{reinfW1}) {
		t.Fatalf("want one change with [W1], got %+v", obs)
	}
}

// Only a u32 state value joins the run: a state token of another width ends it.
func TestReinforceTracker_StateMustBeU32(t *testing.T) {
	tr := newReinforceTracker(10, true)
	tr.observe(100, u32Tok(reinfCtr, fieldReinforcementsLeft, 9))
	short := u32Tok(reinfW1, fieldObjectState, 1)
	short.Value = short.Value[:1]
	tr.observe(100, short)
	tr.observe(100, u32Tok(reinfW2, fieldObjectState, 1))
	obs, _, _, _ := tr.observations()
	if len(obs) != 1 || len(obs[0].Objects) != 0 {
		t.Fatalf("want one change with no objects, got %+v", obs)
	}
}

// A reference token in the same tick neither feeds nor ends the run: only value tokens count.
func TestReinforceTracker_RefTokenIgnored(t *testing.T) {
	tr := newReinforceTracker(10, true)
	tr.observe(100, u32Tok(reinfCtr, fieldReinforcementsLeft, 9))
	tr.observe(100, wire.Token{Op: wire.OpRefNamed, Object: reinfW2, Field: wire.FieldID{1, 2, 3, 4}, Target: reinfW1})
	tr.observe(100, u32Tok(reinfW1, fieldObjectState, 1))
	obs, _, _, _ := tr.observations()
	if len(obs) != 1 || !reflect.DeepEqual(obs[0].Objects, []wire.Handle{reinfW1}) {
		t.Fatalf("want one change with [W1], got %+v", obs)
	}
}
