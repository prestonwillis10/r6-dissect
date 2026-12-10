package dissect

import (
	"bytes"
	"encoding/binary"

	wire "github.com/redraskal/r6-dissect/dissect/wire"
)

var (
	// fieldReinforcementsLeft is the defending team's reinforcements remaining (u32), written by
	// one object per round. Its initial value sits in the pre-TLV snapshot.
	fieldReinforcementsLeft = wire.FieldID{0x67, 0xde, 0x20, 0xf8}
	// fieldObjectState is a generic object state (u32). Right after a counter change it goes to 1
	// on the object being reinforced (0 again on a cancel).
	fieldObjectState = wire.FieldID{0xff, 0xfd, 0x52, 0x62}
)

// reinforceObs is one change of the reinforcement counter.
type reinforceObs struct {
	Tick      uint32
	Delta     int           // new value − previous value; previous is the initial for the first token
	Remaining int           // the new value
	Objects   []wire.Handle // fieldObjectState run that followed in the same tick (at most |Delta|)
}

// reinforceTracker follows the single writer of fieldReinforcementsLeft and the run of
// fieldObjectState tokens that follows each change in the same tick.
type reinforceTracker struct {
	initial     int
	haveInitial bool
	counter     wire.Handle
	haveCounter bool
	voided      bool
	last        int
	obs         []reinforceObs

	runOpen bool
	runTick uint32
	runWant int

	// snapshotLookups counts the times the initial value was looked up with the byte search
	// (snapshotInitial) because the HUD prelude had no counter token.
	snapshotLookups int
}

func newReinforceTracker(initial int, haveInitial bool) *reinforceTracker {
	return &reinforceTracker{initial: initial, haveInitial: haveInitial}
}

func abs(n int) int {
	if n < 0 {
		return -n
	}
	return n
}

// observe feeds one TLV token.
func (t *reinforceTracker) observe(tick uint32, tok wire.Token) {
	if !tok.Op.IsValue() {
		return
	}
	if tok.Field == fieldReinforcementsLeft {
		if v, ok := tok.Uint32(); ok {
			t.counterToken(tick, tok.Object, int(v))
			return
		}
	}
	if !t.runOpen {
		return
	}
	switch {
	case tick != t.runTick:
		t.runOpen = false
	case tok.Object == t.counter:
		// other fields of the counter object do not end the run
	case tok.Field == fieldObjectState && len(tok.Value) == 4:
		o := &t.obs[len(t.obs)-1]
		o.Objects = append(o.Objects, tok.Object)
		if len(o.Objects) >= t.runWant {
			t.runOpen = false
		}
	default:
		t.runOpen = false
	}
}

func (t *reinforceTracker) counterToken(tick uint32, obj wire.Handle, v int) {
	t.runOpen = false
	if !t.haveCounter {
		t.counter, t.haveCounter = obj, true
		if !t.haveInitial {
			// No snapshot value: assume the first token is a single placement, as on every
			// round of the corpus (47/47 start with a down step of 1).
			t.initial = v + 1
		}
		t.last = t.initial
	} else if obj != t.counter {
		t.voided = true
		return
	}
	d := v - t.last
	t.last = v
	if d == 0 {
		return
	}
	t.obs = append(t.obs, reinforceObs{Tick: tick, Delta: d, Remaining: v})
	t.runOpen, t.runTick, t.runWant = true, tick, abs(d)
}

// observations returns the counter changes. ok is false when two objects wrote the counter.
// initialObserved is true when the initial value came from the snapshot.
func (t *reinforceTracker) observations() (obs []reinforceObs, initial int, initialObserved bool, ok bool) {
	return t.obs, t.initial, t.haveInitial, !t.voided
}

func init() { registerWireTracker(20, true, newReinforceWireTracker) }

// reinforceWireTracker feeds the wire pass to a reinforceTracker. The counter's initial value is
// the first counter token of the HUD prelude; when the prelude has none, it is looked up with the
// byte search before the first TLV envelope (snapshotInitial), as before the wire pass.
type reinforceWireTracker struct {
	t *reinforceTracker
}

func newReinforceWireTracker(p *wirePass) wireTracker {
	w := &reinforceWireTracker{t: newReinforceTracker(0, false)}
	p.reinf = w.t
	return w
}

func (w *reinforceWireTracker) hud(tick uint32, prelude bool, tok wire.Token) {
	if !prelude {
		w.t.observe(tick, tok)
		return
	}
	if w.t.haveInitial || !tok.Op.IsValue() || tok.Field != fieldReinforcementsLeft {
		return
	}
	if v, ok := tok.Uint32(); ok {
		w.t.initial, w.t.haveInitial = int(v), true
	}
}

func (w *reinforceWireTracker) preludeDone(p *wirePass) {
	if w.t.haveInitial {
		return
	}
	w.t.snapshotLookups++
	w.t.initial, w.t.haveInitial = snapshotInitial(p.r.b, firstTLVEnvelopeStart(p.layout))
}

func (w *reinforceWireTracker) finish(*wirePass) {}

// firstTLVEnvelopeStart is the buffer offset of the first TLV envelope, or -1 when there is none.
func firstTLVEnvelopeStart(l wire.Layout) int {
	first := -1
	for _, c := range l.ChannelsOf(wire.PayloadTLV) {
		if len(c.Envelopes) > 0 && (first < 0 || c.Envelopes[0].Start < first) {
			first = c.Envelopes[0].Start
		}
	}
	return first
}

// snapshotInitialPattern is a value token of fieldReinforcementsLeft with a 4-byte payload.
var snapshotInitialPattern = []byte{0x22, 0x67, 0xde, 0x20, 0xf8, 0x04}

// snapshotInitial reads the counter's initial value from the first snapshot token before
// limit (the first TLV envelope). The token, value included, must end at or before limit.
func snapshotInitial(b []byte, limit int) (int, bool) {
	if limit > len(b) {
		limit = len(b)
	}
	if limit < 0 {
		return 0, false
	}
	i := bytes.Index(b[:limit], snapshotInitialPattern)
	if i < 0 || i+len(snapshotInitialPattern)+4 > limit {
		return 0, false
	}
	return int(binary.LittleEndian.Uint32(b[i+len(snapshotInitialPattern):])), true
}

// defenseTeam returns the header index of the first team with the Defense role, else -1.
func defenseTeam(r *Reader) int {
	for i, t := range r.Header.Teams {
		if t.Role == Defense {
			return i
		}
	}
	return -1
}

// reinforcementsResult turns the tracker into the sidecar section. It is nil when two objects
// wrote the counter, or when the field is absent (no tokens and no snapshot value).
func reinforcementsResult(t *reinforceTracker, clock *msClock, team int) *TimelineReinforcements {
	obs, initial, observed, ok := t.observations()
	if !ok || (len(obs) == 0 && !observed) {
		return nil
	}
	res := &TimelineReinforcements{
		Team:          team,
		Initial:       initial,
		InitialStatus: "assumed",
		Remaining:     initial,
		Events:        make([]TimelineReinforcement, 0, len(obs)),
		Status:        "observed",
	}
	if observed {
		res.InitialStatus = "observed"
	}
	for _, o := range obs {
		e := TimelineReinforcement{Tick: o.Tick, Kind: "start", Count: abs(o.Delta), Remaining: o.Remaining, Status: "observed"}
		if o.Delta > 0 {
			e.Kind = "cancel"
			res.Cancelled += e.Count
		} else {
			res.Started += e.Count
		}
		if p, ms, el, ok := clock.at(o.Tick); ok {
			e.Phase, e.RoundClockMs, e.ElapsedMs = p, ms, el
		}
		for _, h := range o.Objects {
			e.Objects = append(e.Objects, h.String())
		}
		res.Events = append(res.Events, e)
		res.Remaining = o.Remaining
	}
	res.Used = res.Initial - res.Remaining
	return res
}
