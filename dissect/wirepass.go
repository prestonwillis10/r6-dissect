package dissect

import (
	"fmt"
	"sort"

	wire "github.com/redraskal/r6-dissect/dissect/wire"
)

// wirePass is one walk of a round's decompressed buffer through the dissect/wire decoders. Read
// runs it once, after the listeners and the end-of-round work: the HUD prelude tokens (tick 0),
// then the HUD stream, then the Entity stream (only when an active tracker implements
// entityTracker), then the timeline sidecar is assembled, then every tracker's finish in ascending
// order. The pass never fails a round: when anything in it fails, the wire facts are absent and the
// rest of the round is as it would be without the pass.
type wirePass struct {
	r          *Reader
	layout     wire.Layout
	prelude    wire.Prelude
	hasPrelude bool
	clock      *msClock            // complete when finish runs
	reinf      *reinforceTracker   // complete before the Entity pass starts
	characters map[wire.Handle]int // character entity → index in Header.Players; set when the character tracker is constructed
	tl         *Timeline           // nil unless the timeline was enabled and built
	players    *hudPlayers         // HUD objects bound to header players; nil when the tracker is off or panicked
}

// wireTracker consumes the tokens of a wire pass.
type wireTracker interface {
	hud(tick uint32, prelude bool, t wire.Token) // prelude block first (tick 0), then the stream in buffer order
	finish(p *wirePass)                          // after all passes; may set fields on p.r and p.tl
}

// entityTracker is a wireTracker that also reads the Entity channel's records.
type entityTracker interface {
	wireTracker
	entity(tick uint32, rec wire.Record)
}

// preludeFinisher is implemented by a tracker that acts between the HUD prelude and the HUD
// stream (the reinforcement counter settles its initial value there).
type preludeFinisher interface {
	preludeDone(p *wirePass)
}

type wireTrackerReg struct {
	order        int
	timelineOnly bool
	make         func(p *wirePass) wireTracker
}

// wireTrackers is the registry, sorted by order.
var wireTrackers []wireTrackerReg

// registerWireTracker adds a tracker to every later wire pass. Call it from init(). order fixes
// the order of construction and of finish (ascending) and must be unique; a timelineOnly tracker
// is active only when the timeline is enabled and its gates pass. It panics on a duplicate order.
func registerWireTracker(order int, timelineOnly bool, make func(p *wirePass) wireTracker) {
	for _, t := range wireTrackers {
		if t.order == order {
			panic(fmt.Sprintf("dissect: wire tracker order %d registered twice", order))
		}
	}
	wireTrackers = append(wireTrackers, wireTrackerReg{order: order, timelineOnly: timelineOnly, make: make})
	sort.SliceStable(wireTrackers, func(i, j int) bool { return wireTrackers[i].order < wireTrackers[j].order })
}

// wireWalk is wire.Walk; tests replace it to count walks.
var wireWalk = wire.Walk

// wirePassHook, when set (tests only), sees each pass after its trackers finished.
var wirePassHook func(p *wirePass)

// wireLayoutCache is the walked layout of the buffer Read is reading.
type wireLayoutCache struct {
	layout  wire.Layout
	prelude wire.Prelude
	ok      bool
}

// wireLayout walks the buffer once and caches the result until Read releases the buffer. ok is
// false when the walk failed (legacy layouts) or the buffer was released. The prelude is the zero
// value when the buffer does not start with a block chain (see wire.ParsePrelude); its Registry is
// the header's registry when that fits the blocks (wire.Prelude.WithRegistry).
func (r *Reader) wireLayout() (wire.Layout, wire.Prelude, bool) {
	if r.wl == nil {
		if r.b == nil {
			return wire.Layout{}, wire.Prelude{}, false
		}
		c := &wireLayoutCache{}
		l, err := wireWalk(r.b)
		c.layout, c.ok = l, err == nil
		if pre, ok := wire.ParsePrelude(r.b); ok {
			c.prelude = pre.WithRegistry(r.Header.registry)
		}
		r.wl = c
	}
	return r.wl.layout, r.wl.prelude, r.wl.ok
}

// activeTracker is a tracker constructed for one pass.
type activeTracker struct {
	t      wireTracker
	entity entityTracker // nil when t does not read the Entity channel
	name   string
	off    bool   // disabled after a panic
	failed string // what disabled it
}

// wireRun is the state of one pass.
type wireRun struct {
	p      *wirePass
	active []*activeTracker
}

// wirePassWarning records a failure inside the wire pass in r.Warnings.
func (r *Reader) wirePassWarning(msg string) {
	r.Warnings = append(r.Warnings, ReadWarning{Listener: "wirePass", Error: msg, Count: 1})
}

// recoverTracker disables a tracker whose call panicked. It is deferred by every tracker call.
func (w *wireRun) recoverTracker(a *activeTracker, call string) {
	if rec := recover(); rec != nil {
		a.off = true
		a.failed = fmt.Sprintf("panic in tracker %s (%s): %v", a.name, call, rec)
		w.p.r.wirePassWarning(a.failed)
		if _, isHP := a.t.(*hudPlayers); isHP {
			w.p.players = nil // a half-built binding is not handed to later trackers
		}
	}
}

func (w *wireRun) hud(a *activeTracker, tick uint32, prelude bool, t wire.Token) {
	defer w.recoverTracker(a, "hud")
	a.t.hud(tick, prelude, t)
}

func (w *wireRun) hudAll(tick uint32, prelude bool, t wire.Token) {
	for _, a := range w.active {
		if !a.off {
			w.hud(a, tick, prelude, t)
		}
	}
}

func (w *wireRun) preludeDone(a *activeTracker, f preludeFinisher) {
	defer w.recoverTracker(a, "preludeDone")
	f.preludeDone(w.p)
}

func (w *wireRun) entity(a *activeTracker, tick uint32, rec wire.Record) {
	defer w.recoverTracker(a, "entity")
	a.entity.entity(tick, rec)
}

func (w *wireRun) finish(a *activeTracker) {
	defer w.recoverTracker(a, "finish")
	a.t.finish(w.p)
}

// wantsEntity reports whether an active tracker reads the Entity channel.
func (w *wireRun) wantsEntity() bool {
	for _, a := range w.active {
		if !a.off && a.entity != nil {
			return true
		}
	}
	return false
}

// runWirePass runs the wire pass of a fully read round, and builds the timeline when it is enabled.
// A default read (timeline off) with no always-on tracker registered does not walk the buffer.
func (r *Reader) runWirePass() {
	defer func() {
		if rec := recover(); rec != nil {
			msg := fmt.Sprintf("panic: %v", rec)
			r.wirePassWarning(msg)
			r.bans, r.bansRead = nil, false
			if r.timelineEnabled {
				r.timeline, r.timelineErr = nil, &TimelineError{Reason: "wire pass: " + msg}
			}
		}
	}()
	always := false
	for _, reg := range wireTrackers {
		always = always || !reg.timelineOnly
	}
	if !r.timelineEnabled && (!always || r.Header.CodeVersion < Y10S4) {
		return
	}
	l, pre, ok := r.wireLayout()
	var idx *tickIndex
	timelineActive := false
	if r.timelineEnabled {
		var tlErr *TimelineError
		idx, tlErr = timelineGates(r, l, ok)
		r.timelineErr, timelineActive = tlErr, tlErr == nil
	}
	if !ok || r.Header.CodeVersion < Y10S4 {
		return
	}
	p := &wirePass{r: r, layout: l, prelude: pre, hasPrelude: len(pre.Blocks) > 0, characters: map[wire.Handle]int{}}
	w := &wireRun{p: p}
	var clockGraph *clockGraphTracker
	for _, reg := range wireTrackers {
		if reg.timelineOnly && !timelineActive {
			continue
		}
		t := reg.make(p)
		a := &activeTracker{t: t, name: fmt.Sprintf("%T", t)}
		a.entity, _ = t.(entityTracker)
		if cg, isCG := t.(*clockGraphTracker); isCG {
			clockGraph = cg
		}
		w.active = append(w.active, a)
	}
	if len(w.active) == 0 && !timelineActive {
		return
	}

	if p.hasPrelude {
		wire.DecodePreludeTLV(r.b, pre, func(t wire.Token) error {
			w.hudAll(0, true, t)
			return nil
		})
	}
	for _, a := range w.active {
		if f, isPF := a.t.(preludeFinisher); isPF && !a.off {
			w.preludeDone(a, f)
		}
	}
	st, tlvErr := wire.DecodeTLV(r.b, l, func(tick uint32, t wire.Token) error {
		w.hudAll(tick, false, t)
		return nil
	})

	var ms wire.MovementStats
	var msErr error
	movementDone := false
	if w.wantsEntity() {
		ms, msErr = wire.DecodeMovement(r.b, l, func(g wire.Group) error {
			for _, rec := range g.Records {
				for _, a := range w.active {
					if !a.off && a.entity != nil {
						w.entity(a, g.Envelope.Tick, rec)
					}
				}
			}
			return nil
		})
		movementDone = true
	}

	if timelineActive {
		switch failed := w.coreFailure(); {
		case failed != "":
			r.timelineErr = &TimelineError{Reason: "wire pass: " + failed}
		case clockGraph == nil || p.clock == nil || p.reinf == nil:
			r.timelineErr = &TimelineError{Reason: "wire pass: the clock or reinforcement tracker is not registered"}
		default:
			if !movementDone {
				ms, msErr = wire.DecodeMovement(r.b, l, nil)
			}
			r.timeline, r.timelineErr = assembleTimeline(r, l, idx, st, tlvErr, ms, msErr, p.clock, clockGraph.graph, p.reinf)
			p.tl = r.timeline
		}
	}

	for _, a := range w.active {
		if !a.off {
			w.finish(a)
		}
	}
	if wirePassHook != nil {
		wirePassHook(p)
	}
}

// coreFailure returns why a tracker the sidecar is assembled from was disabled, or "".
func (w *wireRun) coreFailure() string {
	for _, a := range w.active {
		if !a.off {
			continue
		}
		switch a.t.(type) {
		case *clockGraphTracker, *reinforceWireTracker:
			return a.failed
		}
	}
	return ""
}
