package dissect

import (
	"encoding/json"
	"fmt"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	wire "github.com/redraskal/r6-dissect/dissect/wire"
)

var wirePassFixtureDir = filepath.Join("test", "data", "replays", "valid")

func wirePassFixture(season, name string) string {
	return filepath.Join(wirePassFixtureDir, season, name)
}

// resetWireTrackers empties the tracker registry for one test and restores it afterwards.
func resetWireTrackers(t *testing.T) {
	t.Helper()
	saved := wireTrackers
	wireTrackers = nil
	t.Cleanup(func() { wireTrackers = saved })
}

// setWirePassHook installs a hook that sees each pass after finish, for one test.
func setWirePassHook(t *testing.T, fn func(p *wirePass)) {
	t.Helper()
	saved := wirePassHook
	wirePassHook = fn
	t.Cleanup(func() { wirePassHook = saved })
}

// fakeTracker records what the pass gave it.
type fakeTracker struct {
	name     string
	finished *[]string
	panicHUD bool

	prelude, stream    int
	preludeAfterStream bool
	preludeTickNonZero bool
}

func (f *fakeTracker) hud(tick uint32, prelude bool, _ wire.Token) {
	if f.panicHUD {
		panic("fake tracker " + f.name)
	}
	if prelude {
		f.prelude++
		if f.stream > 0 {
			f.preludeAfterStream = true
		}
		if tick != 0 {
			f.preludeTickNonZero = true
		}
		return
	}
	f.stream++
}

func (f *fakeTracker) finish(*wirePass) {
	if f.finished != nil {
		*f.finished = append(*f.finished, f.name)
	}
}

// readFixtureRound reads one fixture with the timeline on or off.
func readFixtureRound(t *testing.T, path string, timeline bool) *Reader {
	t.Helper()
	r := openRec(t, path)
	if timeline {
		r.EnableTimeline()
	}
	if err := r.Read(); err != nil {
		t.Fatalf("Read: %v", err)
	}
	return r
}

func TestWirePass_Order(t *testing.T) {
	resetWireTrackers(t)
	var finished []string
	var trackers []*fakeTracker
	for _, order := range []int{30, 10, 20} {
		name := fmt.Sprint(order)
		registerWireTracker(order, false, func(*wirePass) wireTracker {
			f := &fakeTracker{name: name, finished: &finished}
			trackers = append(trackers, f)
			return f
		})
	}
	readFixtureRound(t, wirePassFixture("Y11S3", "custom_lair_plant_stop.rec"), true)
	if want := []string{"10", "20", "30"}; !reflect.DeepEqual(finished, want) {
		t.Fatalf("finish order %v, want %v", finished, want)
	}
	if len(trackers) != 3 {
		t.Fatalf("%d trackers constructed", len(trackers))
	}
	for _, f := range trackers {
		if f.prelude == 0 || f.stream == 0 || f.preludeAfterStream || f.preludeTickNonZero {
			t.Errorf("tracker %s: prelude %d stream %d preludeAfterStream %v preludeTickNonZero %v",
				f.name, f.prelude, f.stream, f.preludeAfterStream, f.preludeTickNonZero)
		}
	}
}

func TestRegisterWireTracker_DuplicateOrder(t *testing.T) {
	resetWireTrackers(t)
	mk := func(*wirePass) wireTracker { return &fakeTracker{} }
	registerWireTracker(10, false, mk)
	defer func() {
		if recover() == nil {
			t.Error("a second tracker of order 10 did not panic")
		}
	}()
	registerWireTracker(10, true, mk)
}

func TestWirePass_TimelineOnly(t *testing.T) {
	resetWireTrackers(t)
	built := map[string]int{}
	registerWireTracker(10, true, func(*wirePass) wireTracker { built["timelineOnly"]++; return &fakeTracker{} })
	registerWireTracker(20, false, func(*wirePass) wireTracker { built["always"]++; return &fakeTracker{} })
	path := wirePassFixture("Y11S3", "custom_lair_plant_stop.rec")
	readFixtureRound(t, path, false)
	if built["timelineOnly"] != 0 || built["always"] != 1 {
		t.Fatalf("without the timeline: %v", built)
	}
	readFixtureRound(t, path, true)
	if built["timelineOnly"] != 1 || built["always"] != 2 {
		t.Fatalf("with the timeline: %v", built)
	}
}

func TestWirePass_SkippedWhenIdle(t *testing.T) {
	resetWireTrackers(t)
	walks := 0
	saved := wireWalk
	wireWalk = func(b []byte) (wire.Layout, error) { walks++; return saved(b) }
	t.Cleanup(func() { wireWalk = saved })

	registerWireTracker(10, true, func(*wirePass) wireTracker { return &fakeTracker{} })
	path := wirePassFixture("Y11S3", "custom_lair_plant_stop.rec")
	readFixtureRound(t, path, false)
	if walks != 0 {
		t.Fatalf("a default read with only timeline trackers walked %d times", walks)
	}
	// The hook does count: one always-on tracker makes the pass walk once.
	registerWireTracker(20, false, func(*wirePass) wireTracker { return &fakeTracker{} })
	readFixtureRound(t, path, false)
	if walks != 1 {
		t.Fatalf("with an always-on tracker: %d walks, want 1", walks)
	}
}

func TestWirePass_TrackerPanic(t *testing.T) {
	path := wirePassFixture("Y11S3", "custom_lair_plant_stop.rec")
	base := readFixtureRound(t, path, true)
	baseTL, err := base.Timeline()
	if err != nil {
		t.Fatal(err)
	}

	saved := wireTrackers
	t.Cleanup(func() { wireTrackers = saved })
	registerWireTracker(99, false, func(*wirePass) wireTracker { return &fakeTracker{name: "boom", panicHUD: true} })
	r := readFixtureRound(t, path, true)
	if !reflect.DeepEqual(r.MatchFeedback, base.MatchFeedback) {
		t.Error("MatchFeedback differs from a read without the panicking tracker")
	}
	if len(r.Warnings) != 1 || r.Warnings[0].Listener != "wirePass" || !strings.Contains(r.Warnings[0].Error, "panic") {
		t.Fatalf("warnings %+v", r.Warnings)
	}
	tl, err := r.Timeline()
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(tl, baseTL) {
		t.Error("timeline differs from a read without the panicking tracker")
	}
}

func TestWirePass_ConstructorPanic(t *testing.T) {
	// A panic in the pass itself (here: a tracker constructor) loses the wire facts, not the round.
	saved := wireTrackers
	t.Cleanup(func() { wireTrackers = saved })
	registerWireTracker(98, true, func(*wirePass) wireTracker { panic("constructor") })
	path := wirePassFixture("Y11S3", "custom_lair_plant_stop.rec")
	base := readFixtureRound(t, path, false)
	r := readFixtureRound(t, path, true)
	if !reflect.DeepEqual(r.MatchFeedback, base.MatchFeedback) {
		t.Error("MatchFeedback differs")
	}
	if len(r.Warnings) != 1 || r.Warnings[0].Listener != "wirePass" {
		t.Fatalf("warnings %+v", r.Warnings)
	}
	if _, err := r.Timeline(); err == nil || !strings.Contains(err.Error(), "wire pass") {
		t.Fatalf("timeline error %v", err)
	}
}

func TestWirePass_Legacy(t *testing.T) {
	resetWireTrackers(t)
	built := 0
	registerWireTracker(10, true, func(*wirePass) wireTracker { built++; return &fakeTracker{} })
	registerWireTracker(20, false, func(*wirePass) wireTracker { built++; return &fakeTracker{} })
	r := readFixtureRound(t, wirePassFixture("Y9S1", "custom_1.rec"), true)
	if r.Header.CodeVersion >= Y10S4 {
		t.Fatalf("fixture is code version %d", r.Header.CodeVersion)
	}
	if built != 0 {
		t.Fatalf("%d trackers constructed on a pre-Y10S4 round", built)
	}
}

func TestWirePass_LayoutReleased(t *testing.T) {
	r := readFixtureRound(t, wirePassFixture("Y11S3", "custom_lair_plant_stop.rec"), true)
	if r.wl != nil || r.frameSeconds != nil || r.b != nil {
		t.Fatal("Read kept the layout cache, the frame table or the buffer")
	}
	if _, _, ok := r.wireLayout(); ok {
		t.Fatal("wireLayout walks after the buffer was released")
	}
}

func TestReinforce_InitialFromPrelude(t *testing.T) {
	for _, season := range []string{"Y11S2", "Y11S3"} {
		paths, err := filepath.Glob(filepath.Join(wirePassFixtureDir, season, "*.rec"))
		if err != nil || len(paths) == 0 {
			t.Fatal(season, err)
		}
		for _, path := range paths {
			var got *reinforceTracker
			setWirePassHook(t, func(p *wirePass) { got = p.reinf })
			readFixtureRound(t, path, true)
			if got == nil {
				t.Errorf("%s: no reinforcement tracker", path)
				continue
			}
			if got.snapshotLookups != 0 || !got.haveInitial || got.initial != 10 {
				t.Errorf("%s: snapshot lookups %d, initial %d (observed %v)", path, got.snapshotLookups, got.initial, got.haveInitial)
			}
		}
	}
}

// When the HUD prelude carries no counter token, the counter's initial value comes from the byte
// search before the first TLV envelope, as it did before the wire pass.
func TestReinforce_InitialFallback(t *testing.T) {
	for _, season := range []string{"Y11S2", "Y11S3"} {
		paths, err := filepath.Glob(filepath.Join(wirePassFixtureDir, season, "*.rec"))
		if err != nil || len(paths) == 0 {
			t.Fatal(season, err)
		}
		for _, path := range paths {
			var got *reinforceTracker
			// The hook runs before Read releases the buffer, so the search sees the round's bytes.
			setWirePassHook(t, func(p *wirePass) {
				w := &reinforceWireTracker{t: newReinforceTracker(0, false)}
				w.preludeDone(p)
				got = w.t
			})
			readFixtureRound(t, path, true)
			if got == nil {
				t.Errorf("%s: the wire pass did not run", path)
				continue
			}
			if got.snapshotLookups != 1 || !got.haveInitial || got.initial != 10 {
				t.Errorf("%s: snapshot lookups %d, initial %d (found %v)", path, got.snapshotLookups, got.initial, got.haveInitial)
			}
		}
	}
}

// A panic in a tracker the sidecar is assembled from loses the sidecar, not the round.
func TestWirePass_CoreTrackerPanic(t *testing.T) {
	resetWireTrackers(t)
	registerWireTracker(10, true, newClockGraphTracker)
	registerWireTracker(20, true, func(p *wirePass) wireTracker {
		p.reinf = newReinforceTracker(0, false)
		return &reinforceWireTracker{} // nil tracker: its first stream token panics
	})
	r := readFixtureRound(t, wirePassFixture("Y11S3", "custom_lair_plant_stop.rec"), true)
	if len(r.Warnings) != 1 || r.Warnings[0].Listener != "wirePass" || !strings.Contains(r.Warnings[0].Error, "reinforceWireTracker") {
		t.Fatalf("warnings %+v", r.Warnings)
	}
	if _, err := r.Timeline(); err == nil || !strings.Contains(err.Error(), "wire pass: panic in tracker") {
		t.Fatalf("timeline error %v", err)
	}
}

func TestOutput_Bans(t *testing.T) {
	keyOf := func(r *Reader) (json.RawMessage, bool) {
		b, err := json.Marshal(r.Output())
		if err != nil {
			t.Fatal(err)
		}
		var m map[string]json.RawMessage
		if err := json.Unmarshal(b, &m); err != nil {
			t.Fatal(err)
		}
		v, ok := m["bans"]
		return v, ok
	}
	if v, ok := keyOf(&Reader{}); ok {
		t.Errorf("not read: bans = %s, want the key absent", v)
	}
	if v, ok := keyOf(&Reader{bansRead: true}); !ok || string(v) != "[]" {
		t.Errorf("read, none: bans = %s (present %v), want []", v, ok)
	}
	kapkan := Operator(92270641980)
	unknown := Operator(123456789)
	r := &Reader{bansRead: true, bans: []OperatorBan{
		{TeamIndex: 0, Side: Defense, Slot: 0, Operator: &kapkan, PortraitID: 27880706822},
		{TeamIndex: 1, Side: Attack, Slot: 2, PortraitID: 1},
		{TeamIndex: 1, Side: Attack, Slot: 1, Operator: &unknown, PortraitID: 2, operatorName: "NewOp"},
	}}
	v, _ := keyOf(r)
	want := `[{"teamIndex":0,"side":"Defense","slot":0,"operator":{"name":"` + kapkan.String() + `","id":92270641980},"portraitID":27880706822},` +
		`{"teamIndex":1,"side":"Attack","slot":2,"portraitID":1},` +
		// a renamed operator's key moves to the end, as Player and MatchUpdate do
		`{"teamIndex":1,"side":"Attack","slot":1,"portraitID":2,"operator":{"name":"NewOp","id":123456789}}]`
	if string(v) != want {
		t.Errorf("bans = %s\nwant   %s", v, want)
	}
}
