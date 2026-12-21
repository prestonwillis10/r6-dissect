package dissect

import (
	"encoding/binary"
	"math"
	"testing"

	wire "github.com/redraskal/r6-dissect/dissect/wire"
)

// watchTestHandle is a non-null handle whose first byte is b.
func watchTestHandle(b byte) wire.Handle { return wire.Handle{b, 0xAA, 0, 0, 0, 0, 0, 1} }

var (
	watchDrone = watchTestHandle(0x01)
	watchCam   = watchTestHandle(0x02)
	watchOwn0  = watchTestHandle(0x10) // P1's character
	watchOwn1  = watchTestHandle(0x11) // P2's character
)

// watchTestRound: P1 (account 1) and P2 (account 2); Prep at 100, Action at 1100, end 3000; one tick
// is 0.01 s and the table covers ticks 0 to 5000.
func watchTestRound() watchRound {
	return watchRound{
		players:  []string{"P1", "P2"},
		accounts: []uint64{1, 2},
		own:      map[wire.Handle]int{watchOwn0: 0, watchOwn1: 1},
		phases:   []TimelinePhase{{Phase: PrepPhase, Tick: 100}, {Phase: ActionPhase, Tick: 1100}},
		first:    0,
		end:      3000,
		deaths:   map[int]uint32{},
		seconds: func(tick uint32) (float64, bool) {
			if tick > 5000 {
				return 0, false
			}
			return float64(tick) / 100, true
		},
	}
}

// obs is an element of account that observes h.
func obs(account uint64, h wire.Handle) wire.ControllerElement {
	return wire.ControllerElement{Account: account, Flags: 0x0140, Observed: h, HasObserved: true}
}

func entry(tick uint32, els ...wire.ControllerElement) watchEntry {
	return watchEntry{tick: tick, els: els}
}

func near(a, b float64) bool { return math.Abs(a-b) < 1e-9 }

func checkTotal(t *testing.T, got TimelineWatchTotal, prep, action, after float64, sessions, devices int) {
	t.Helper()
	if !near(got.PrepSeconds, prep) || !near(got.ActionSeconds, action) || !near(got.AfterDeathSeconds, after) ||
		got.Sessions != sessions || got.Devices != devices {
		t.Errorf("total %+v, want prep %v action %v afterDeath %v sessions %d devices %d", got, prep, action, after, sessions, devices)
	}
}

func TestBuildWatching(t *testing.T) {
	t.Run("prelude drone closed by null", func(t *testing.T) {
		w := buildWatching(watchTestRound(), []watchEntry{
			entry(0, obs(1, watchDrone)),
			entry(1300, obs(1, wire.Handle{})),
		})
		if w == nil || len(w.Sessions) != 1 || len(w.Totals) != 2 {
			t.Fatalf("got %+v", w)
		}
		s := w.Sessions[0]
		if s.Player != "P1" || s.Entity != watchDrone.String() || s.StartTick != 0 || s.EndTick != 1300 ||
			s.Phase != PrepPhase || s.AfterDeath || s.StartSeconds == nil || *s.StartSeconds != 0 ||
			s.EndSeconds == nil || !near(*s.EndSeconds, 13) {
			t.Errorf("session %+v", s)
		}
		checkTotal(t, w.Totals[0], 10, 2, 0, 1, 1)
		// A player with no session gets zeros.
		if w.Totals[1] != (TimelineWatchTotal{Player: "P2"}) {
			t.Errorf("P2 total %+v, want zeros", w.Totals[1])
		}
	})

	t.Run("repeated value opens nothing", func(t *testing.T) {
		w := buildWatching(watchTestRound(), []watchEntry{
			entry(0, obs(1, watchDrone)),
			entry(500, obs(1, watchDrone)),
			entry(1300, obs(1, wire.Handle{})),
		})
		if w == nil || len(w.Sessions) != 1 || w.Sessions[0].StartTick != 0 || w.Sessions[0].EndTick != 1300 {
			t.Fatalf("got %+v", w)
		}
	})

	t.Run("own character closes and opens none", func(t *testing.T) {
		w := buildWatching(watchTestRound(), []watchEntry{
			entry(0),
			entry(200, obs(1, watchDrone)),
			entry(400, obs(1, watchOwn0)),
			entry(600, obs(1, watchOwn0)),
		})
		if w == nil || len(w.Sessions) != 1 || w.Sessions[0].EndTick != 400 {
			t.Fatalf("got %+v", w)
		}
		checkTotal(t, w.Totals[0], 2, 0, 0, 1, 1)
	})

	t.Run("another player's character is a session", func(t *testing.T) {
		w := buildWatching(watchTestRound(), []watchEntry{
			entry(0),
			entry(1200, obs(1, watchOwn1)),
			entry(1400, obs(1, wire.Handle{})),
		})
		if w == nil || len(w.Sessions) != 1 || w.Sessions[0].Entity != watchOwn1.String() || w.Sessions[0].Phase != ActionPhase {
			t.Fatalf("got %+v", w)
		}
		checkTotal(t, w.Totals[0], 0, 2, 0, 1, 1)
	})

	t.Run("death mid-session", func(t *testing.T) {
		r := watchTestRound()
		r.deaths[0] = 2000
		w := buildWatching(r, []watchEntry{
			entry(0),
			entry(1500, obs(1, watchCam)),
			entry(2500, obs(1, wire.Handle{})),
		})
		if w == nil || len(w.Sessions) != 1 || w.Sessions[0].AfterDeath {
			t.Fatalf("got %+v", w)
		}
		checkTotal(t, w.Totals[0], 0, 5, 5, 1, 1)
	})

	t.Run("after death, open at the end", func(t *testing.T) {
		r := watchTestRound()
		r.deaths[0] = 2000
		w := buildWatching(r, []watchEntry{
			entry(0),
			entry(2600, obs(1, watchCam)),
			entry(3100, obs(1, watchDrone)), // after the end: ignored
			entry(2700, obs(9, watchDrone)), // not a header account: ignored
		})
		if w == nil || len(w.Sessions) != 1 || !w.Sessions[0].AfterDeath || w.Sessions[0].EndTick != 3000 ||
			w.Sessions[0].Entity != watchCam.String() {
			t.Fatalf("got %+v", w)
		}
		checkTotal(t, w.Totals[0], 0, 0, 4, 1, 1)
	})

	t.Run("sessions sort by start then header order", func(t *testing.T) {
		w := buildWatching(watchTestRound(), []watchEntry{
			entry(0, obs(2, watchCam), obs(1, watchDrone)),
			entry(200, obs(2, watchDrone)),
			entry(300, obs(1, wire.Handle{}), obs(2, wire.Handle{})),
		})
		if w == nil || len(w.Sessions) != 3 {
			t.Fatalf("got %+v", w)
		}
		got := []string{w.Sessions[0].Player, w.Sessions[1].Player, w.Sessions[2].Player}
		if got[0] != "P1" || got[1] != "P2" || got[2] != "P2" || w.Sessions[2].StartTick != 200 {
			t.Errorf("order %v %+v", got, w.Sessions)
		}
		checkTotal(t, w.Totals[1], 2, 0, 0, 2, 2)
	})

	t.Run("zero-length session dropped", func(t *testing.T) {
		w := buildWatching(watchTestRound(), []watchEntry{
			entry(0),
			entry(500, obs(1, watchDrone)),
			entry(500, obs(1, watchCam)),
			entry(700, obs(1, wire.Handle{})),
		})
		if w == nil || len(w.Sessions) != 1 || w.Sessions[0].Entity != watchCam.String() {
			t.Fatalf("got %+v", w)
		}
	})

	t.Run("missing inputs", func(t *testing.T) {
		if w := buildWatching(watchTestRound(), nil); w != nil {
			t.Errorf("no prelude entry: %+v", w)
		}
		r := watchTestRound()
		r.seconds = nil
		if w := buildWatching(r, []watchEntry{entry(0)}); w != nil {
			t.Errorf("no frame table: %+v", w)
		}
		r = watchTestRound()
		r.end = 6000
		if w := buildWatching(r, []watchEntry{entry(0)}); w != nil {
			t.Errorf("table does not cover the end: %+v", w)
		}
		r = watchTestRound()
		r.phases = nil
		if w := buildWatching(r, []watchEntry{entry(0)}); w != nil {
			t.Errorf("no phase: %+v", w)
		}
		if w := buildWatching(watchTestRound(), []watchEntry{entry(0)}); w == nil || len(w.Sessions) != 0 || len(w.Totals) != 2 {
			t.Errorf("an empty round: %+v", w)
		}
	})
}

// watchPayload is a Controller entry of one element: account with flags 0x0140 observing h.
func watchPayload(account uint64, h wire.Handle) []byte {
	p := []byte{1}
	p = binary.LittleEndian.AppendUint64(p, account)
	p = binary.LittleEndian.AppendUint16(p, 0x0140)
	p = append(p, 0)
	return append(p, h[:]...)
}

func TestBuildWatching_Entries(t *testing.T) {
	stream := []wire.Envelope{
		{Tick: 10, Payload: watchPayload(1, watchDrone)},
		{Tick: 11},
		{Tick: 20, Payload: watchPayload(1, wire.Handle{})},
	}
	pre := watchPayload(1, watchCam)
	got, ok := watchEntries(pre, 7, stream)
	if !ok || len(got) != 3 || got[0].tick != 7 || got[0].els[0].Observed != watchCam ||
		got[1].tick != 10 || got[1].els[0].Observed != watchDrone || got[2].tick != 20 {
		t.Fatalf("ok %v entries %+v", ok, got)
	}
	if _, ok := watchEntries(nil, 0, stream); ok {
		t.Error("no prelude entry gave entries")
	}
	if _, ok := watchEntries(pre[:len(pre)-1], 0, stream); ok {
		t.Error("a prelude entry that does not parse gave entries")
	}
	bad := append([]wire.Envelope{{Tick: 5, Payload: []byte{1, 2, 3}}}, stream...)
	if _, ok := watchEntries(pre, 0, bad); ok {
		t.Error("no layout gave entries")
	}
	if _, ok := watchEntries(pre, 0, nil); ok {
		t.Error("an empty stream gave entries")
	}
}
