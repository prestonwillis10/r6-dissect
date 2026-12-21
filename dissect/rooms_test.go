package dissect

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"reflect"
	"testing"
	"unicode/utf8"

	wire "github.com/redraskal/r6-dissect/dissect/wire"
)

// roomSetup is a synthetic round for the room tracker: header players P1 and P2, each with a
// PlayerViewModel object (a and a2), and the frame table of a round at 100 ticks per second. Tokens
// at tick 0 are the prelude block; the first later token ends it, as the wire pass does.
type roomSetup struct {
	p          *wirePass
	hp         wireTracker
	rt         wireTracker
	a, a2      wire.Handle
	streamSeen bool
}

// newRoomSetup binds both objects at the start of the prelude.
func newRoomSetup(t *testing.T, noPlayers bool) *roomSetup {
	t.Helper()
	s := newRoomPass(t, noPlayers)
	s.bind(0, 0)
	s.bind(0, 1)
	return s
}

// bind gives player i's object its class and account id at tick.
func (s *roomSetup) bind(tick uint32, i int) {
	o := []wire.Handle{s.a, s.a2}[i]
	s.feed(tick, refTok(testRoot, testField, o, wire.ClassPlayerViewModel))
	s.feed(tick, accountTok(o, uint64(101+i)))
}

// newRoomPass builds the pass and both trackers, with no object bound.
func newRoomPass(t *testing.T, noPlayers bool) *roomSetup {
	t.Helper()
	s := &roomSetup{p: hudPass(Y11S2, 101, 102), a: hnd(80), a2: hnd(81)}
	s.p.tl = &Timeline{}
	s.p.r.frameSeconds = make([]float64, 251) // ticks 0..250; 300 is outside the table
	for i := range s.p.r.frameSeconds {
		s.p.r.frameSeconds[i] = 10 + float64(i)/100
	}
	s.hp = newHUDPlayers(s.p)
	if noPlayers {
		s.p.players = nil
	}
	s.rt = newRoomTracker(s.p)
	return s
}

func (s *roomSetup) feed(tick uint32, t wire.Token) {
	if tick > 0 {
		s.endPrelude()
	}
	s.hp.hud(tick, tick == 0, t)
	s.rt.hud(tick, tick == 0, t)
}

// endPrelude calls preludeDone once, in tracker order.
func (s *roomSetup) endPrelude() {
	if s.streamSeen {
		return
	}
	s.streamSeen = true
	for _, tr := range []wireTracker{s.hp, s.rt} {
		if f, ok := tr.(preludeFinisher); ok {
			f.preludeDone(s.p)
		}
	}
}

// name writes an index-0 AF9899CA text on obj, as op 27.
func (s *roomSetup) name(tick uint32, obj wire.Handle, text string) {
	s.feed(tick, roomTok(obj, 0, []byte(text)))
}

func (s *roomSetup) finish() *TimelineRooms {
	s.endPrelude()
	s.hp.finish(s.p)
	s.rt.finish(s.p)
	if s.p.tl == nil {
		return nil
	}
	return s.p.tl.Rooms
}

// roomTok is an op-27 AF9899CA value on obj at index.
func roomTok(obj wire.Handle, index uint32, v []byte) wire.Token {
	return wire.Token{Op: wire.OpValueNamedIndexed, Object: obj, Field: fieldRoomName, Index: index, HasIndex: true, Value: v}
}

func secs(v float64) *float64 { return &v }

var roomClass = wire.ClassID{0x41, 0x36, 0x0c, 0xe6} // 41360CE6, the class of a location object

func TestRoomTracker_Chains(t *testing.T) {
	s := newRoomSetup(t, false)
	l1, o, l2 := hnd(90), hnd(91), hnd(92)
	s.feed(0, refTok(s.a, fieldLocation, l1, roomClass))
	s.feed(0, refTok(s.a, fieldDevice, o, testClass))
	s.feed(0, refTok(o, fieldLocation, l2, roomClass))
	s.name(0, l1, "1F Bar")
	s.name(50, l2, "")
	s.name(60, l2, "EXT Park")
	s.name(100, l1, "1F Bar")
	s.name(200, l1, "2F Office")
	s.name(300, l1, "")
	got := s.finish()
	want := &TimelineRooms{Changes: []TimelineRoomChange{
		{Tick: 0, TimeSeconds: secs(0), Player: "P1", Room: "1F Bar", Via: "body", Status: "observed"},
		{Tick: 60, TimeSeconds: secs(0.6), Player: "P1", Room: "EXT Park", Via: "device", Status: "observed"},
		{Tick: 200, TimeSeconds: secs(2), Player: "P1", Room: "2F Office", Via: "body", Status: "observed"},
		{Tick: 300, Player: "P1", Room: "", Via: "body", Status: "observed"},
	}}
	if !roomsEqual(got, want) {
		t.Errorf("rooms\n got %s\nwant %s", roomsString(got), roomsString(want))
	}
}

// TestRoomTracker_PreludeBinding: the prelude writes the location objects and their names before the
// account ids, as real files do; its names resolve through the binding of the whole block. A stream
// name resolves when it is written: one written before its player is bound is not kept.
func TestRoomTracker_PreludeBinding(t *testing.T) {
	s := newRoomPass(t, false)
	l1, o, l2, m1 := hnd(90), hnd(91), hnd(92), hnd(93)
	s.feed(0, refTok(s.a, fieldLocation, l1, roomClass))
	s.feed(0, refTok(s.a, fieldDevice, o, testClass))
	s.feed(0, refTok(o, fieldLocation, l2, roomClass))
	s.feed(0, refTok(s.a2, fieldLocation, m1, roomClass))
	s.name(0, l1, "1F Bar")
	s.name(0, l2, "EXT Park")
	s.bind(0, 0)
	s.name(3, m1, "2F Early")
	s.bind(4, 1)
	s.name(5, m1, "2F Late")
	got := s.finish()
	want := &TimelineRooms{Changes: []TimelineRoomChange{
		{Tick: 0, TimeSeconds: secs(0), Player: "P1", Room: "1F Bar", Via: "body", Status: "observed"},
		{Tick: 0, TimeSeconds: secs(0), Player: "P1", Room: "EXT Park", Via: "device", Status: "observed"},
		{Tick: 5, TimeSeconds: secs(0.05), Player: "P2", Room: "2F Late", Via: "body", Status: "observed"},
	}}
	if !roomsEqual(got, want) {
		t.Errorf("rooms\n got %s\nwant %s", roomsString(got), roomsString(want))
	}
}

// TestRoomTracker_Order sorts by tick, then header index, then body before device, and keeps two
// changes of one chain at one tick in the order they were written.
func TestRoomTracker_Order(t *testing.T) {
	s := newRoomSetup(t, false)
	l1, o, l2, m1 := hnd(90), hnd(91), hnd(92), hnd(93)
	s.feed(0, refTok(s.a, fieldLocation, l1, roomClass))
	s.feed(0, refTok(s.a, fieldDevice, o, testClass))
	s.feed(0, refTok(o, fieldLocation, l2, roomClass))
	s.feed(0, refTok(s.a2, fieldLocation, m1, roomClass))
	s.name(10, l2, "1F Device")
	s.name(10, m1, "2F Other")
	s.name(10, l1, "1F Body")
	s.name(20, l1, "B Cellar")
	s.name(20, l1, "B Wine")
	got := s.finish()
	if got == nil {
		t.Fatal("no rooms")
	}
	var order []string
	for _, c := range got.Changes {
		order = append(order, c.Player+" "+c.Via+" "+c.Room)
	}
	want := []string{"P1 body 1F Body", "P1 device 1F Device", "P2 body 2F Other", "P1 body B Cellar", "P1 body B Wine"}
	if !reflect.DeepEqual(order, want) {
		t.Errorf("order\n got %q\nwant %q", order, want)
	}
}

func TestRoomTracker_Ignores(t *testing.T) {
	s := newRoomSetup(t, false)
	l1, drone, l3, o2, l4, orphan := hnd(90), hnd(93), hnd(94), hnd(95), hnd(96), hnd(97)
	s.feed(0, refTok(s.a, fieldLocation, l1, roomClass))
	s.feed(0, refTok(s.a, testField, drone, testClass)) // a drone item A owns
	s.feed(0, refTok(drone, fieldLocation, l3, roomClass))
	s.feed(0, refTok(s.a, fieldDevice, o2, testClass))
	s.feed(0, refTok(o2, testField, l4, roomClass)) // FB2CE469, then another field
	s.feed(10, roomTok(l1, 1, []byte("1F Index One")))
	s.feed(11, wire.Token{Op: wire.OpValueNamed, Object: l1, Field: fieldRoomName, Value: bytes.Repeat([]byte{0xff}, 8)})
	s.feed(12, wire.Token{Op: wire.OpValueNamed, Object: l1, Field: fieldRoomName, Value: []byte("1F Op 23")})
	s.feed(13, roomTok(l1, 0, []byte("1F Other Field")))
	s.feed(13, wire.Token{Op: wire.OpValueNamedIndexed, Object: l1, Field: testField, Index: 0, HasIndex: true, Value: []byte("2F Wrong")})
	s.name(14, l3, "EXT Drone Item")
	s.name(15, l4, "EXT Wrong Field")
	s.name(16, orphan, "B No Parent")
	got := s.finish()
	// The one change is the op-27 write on l1 at tick 13; each other write is one of the cases.
	if got == nil || len(got.Changes) != 1 || got.Changes[0].Room != "1F Other Field" || got.Changes[0].Via != "body" {
		t.Errorf("rooms %s; want only P1 body 1F Other Field", roomsString(got))
	}
}

func TestRoomTracker_NoNames(t *testing.T) {
	s := newRoomSetup(t, false)
	l1 := hnd(90)
	s.feed(0, refTok(s.a, fieldLocation, l1, roomClass))
	s.name(0, l1, "")
	s.name(10, l1, "")
	if got := s.finish(); got != nil {
		t.Errorf("only empty names: rooms %s; want nil", roomsString(got))
	}

	s = newRoomSetup(t, true)
	if _, inert := s.rt.(inertTracker); !inert {
		t.Errorf("nil players: tracker %T; want inertTracker", s.rt)
	}
	s.feed(0, refTok(s.a, fieldLocation, l1, roomClass))
	s.name(10, l1, "1F Bar")
	if got := s.finish(); got != nil {
		t.Errorf("nil players: rooms %s; want nil", roomsString(got))
	}

	s = newRoomSetup(t, false)
	s.feed(0, refTok(s.a, fieldLocation, l1, roomClass))
	s.name(10, l1, "1F Bar")
	s.p.tl = nil
	s.finish() // must not panic

	// A binding discarded after a panic of the HUD players tracker is not used.
	s = newRoomSetup(t, false)
	s.feed(0, refTok(s.a, fieldLocation, l1, roomClass))
	s.name(10, l1, "1F Bar")
	s.p.players = nil
	if got := s.finish(); got != nil {
		t.Errorf("discarded binding: rooms %s; want nil", roomsString(got))
	}
}

func TestRoomTracker_Text(t *testing.T) {
	s := newRoomSetup(t, false)
	l1 := hnd(90)
	s.feed(0, refTok(s.a, fieldLocation, l1, roomClass))
	s.feed(10, roomTok(l1, 0, []byte("1F Caf\xe9")))
	s.name(20, l1, "2F Büro")
	got := s.finish()
	if got == nil || len(got.Changes) != 2 || got.Changes[0].Room != "1F Caf\uFFFD" || got.Changes[1].Room != "2F Büro" {
		t.Errorf("rooms %s; want the invalid byte as U+FFFD and the rest as written", roomsString(got))
	}
}

func FuzzRoomName(f *testing.F) {
	f.Add(byte(wire.OpValueNamedIndexed), fieldRoomName[:], uint32(0), true, []byte("1F Bar"))
	f.Add(byte(wire.OpValueIndexed), fieldRoomName[:], uint32(0), true, []byte{0xff, 0xfe})
	f.Add(byte(wire.OpValueNamed), fieldRoomName[:], uint32(0), false, bytes.Repeat([]byte{0xff}, 8))
	f.Add(byte(wire.OpValueNamedIndexed), fieldRoomName[:], uint32(1), true, []byte("x"))
	f.Fuzz(func(t *testing.T, op byte, field []byte, index uint32, hasIndex bool, v []byte) {
		tok := wire.Token{Op: wire.Op(op), Index: index, HasIndex: hasIndex, Value: v}
		copy(tok.Field[:], field)
		name, ok := roomName(tok)
		want := (tok.Op == wire.OpValueIndexed || tok.Op == wire.OpValueNamedIndexed) &&
			tok.Field == fieldRoomName && hasIndex && index == 0
		if ok != want {
			t.Fatalf("roomName(%+v) ok = %v; want %v", tok, ok, want)
		}
		if !ok && name != "" {
			t.Fatalf("roomName(%+v) = %q, false; want no text", tok, name)
		}
		if !utf8.ValidString(name) {
			t.Fatalf("roomName(%+v) = %q is not valid UTF-8", tok, name)
		}
		if ok && utf8.Valid(v) && name != string(v) {
			t.Fatalf("roomName(%+v) = %q; want the text as written", tok, name)
		}
	})
}

// fuzzLinks is a fixed graph: player 0's object A refs L1 by fieldLocation and O by fieldDevice,
// O refs L2 by fieldLocation; player 1's object B refs M1 by fieldLocation.
type fuzzLinks struct {
	g    *wire.Graph
	objs []wire.Handle
}

func (f fuzzLinks) graph() *wire.Graph { return f.g }

func (f fuzzLinks) playerObject(i int) (wire.Handle, bool) {
	if i < 0 || i >= len(f.objs) {
		return wire.Handle{}, false
	}
	return f.objs[i], true
}

func fuzzRoomGraph() fuzzLinks {
	g := wire.NewGraph()
	a, b := wire.Handle{0xa1}, wire.Handle{0xb1}
	g.Add(0, refTok(testRoot, testField, a, wire.ClassPlayerViewModel))
	g.Add(0, refTok(testRoot, testField, b, wire.ClassPlayerViewModel))
	g.Add(0, refTok(a, fieldLocation, wire.Handle{0x11}, roomClass))
	g.Add(0, refTok(a, fieldDevice, wire.Handle{0x0d}, testClass))
	g.Add(0, refTok(wire.Handle{0x0d}, fieldLocation, wire.Handle{0x12}, roomClass))
	g.Add(0, refTok(b, fieldLocation, wire.Handle{0x21}, roomClass))
	return fuzzLinks{g: g, objs: []wire.Handle{a, b}}
}

// op27 is the bytes of an op-27 token: obj's field at index, with value v.
func op27(obj wire.Handle, field wire.FieldID, index uint32, v []byte) []byte {
	b := append([]byte{byte(wire.OpValueNamedIndexed)}, obj[:]...)
	b = append(b, field[:]...)
	b = binary.LittleEndian.AppendUint32(b, index)
	b = append(b, byte(len(v)))
	return append(b, v...)
}

func FuzzRoomTracker(f *testing.F) {
	f.Add(op27(wire.Handle{0x11}, fieldRoomName, 0, []byte("1F Bar")))
	f.Add(append(op27(wire.Handle{0x12}, fieldRoomName, 0, []byte("EXT Park")), op27(wire.Handle{0x21}, fieldRoomName, 0, []byte{0xc3})...))
	f.Add(op27(wire.Handle{0x11}, fieldRoomName, 1, []byte("x")))
	f.Fuzz(func(t *testing.T, b []byte) {
		rt := newRoomTrackerWith(fuzzRoomGraph(), 2)
		_ = wire.DecodeBlock(b, wire.Block{Start: 0, End: len(b)}, func(tok wire.Token) error {
			rt.hud(1, false, tok)
			return nil
		})
		for _, c := range rt.changes([]string{"P1", "P2"}, func(uint32) (float64, bool) { return 0, false }) {
			if c.Via != "body" && c.Via != "device" || c.Status != "observed" || !utf8.ValidString(c.Room) {
				t.Fatalf("change %+v", c)
			}
		}
	})
}

// TestRooms_FixtureControl is the negative control of contract rule 5. On each Y11S2 fixture, each
// player's first non-empty body name matches the header's startingRoom (5 of 5, the defenders); the
// same bytes read one byte later, or one byte earlier, match 0 of 5.
func TestRooms_FixtureControl(t *testing.T) {
	saved := roomTrackerHook
	t.Cleanup(func() { roomTrackerHook = saved })
	for _, name := range []string{"custom_early_plant.rec", "custom_solid_snake.rec"} {
		var real, late, early, set, hooked int
		roomTrackerHook = func(rt *roomTracker) {
			hooked++
			b := rt.pass.r.b
			first := map[int]bool{}
			for _, w := range rt.writes {
				if !w.resolved || w.device || w.room == "" || first[w.player] {
					continue
				}
				first[w.player] = true
				start := rt.pass.r.Header.Players[w.player].StartingRoom
				if start == "" {
					continue
				}
				set++
				if w.at < 1 || w.at+len(w.value)+1 > len(b) || !bytes.Equal(b[w.at:w.at+len(w.value)], w.value) {
					t.Errorf("%s: player %d: the write's value is not at its offset", name, w.player)
					continue
				}
				read := func(shift int) string {
					s, _ := roomName(roomTok(w.obj, 0, b[w.at+shift:w.at+shift+len(w.value)]))
					return s
				}
				if read(0) == start {
					real++
				}
				if read(1) == start {
					late++
				}
				if read(-1) == start {
					early++
				}
			}
		}
		readFixtureRound(t, wirePassFixture("Y11S2", name), true)
		t.Logf("%s: first body name = startingRoom for %d of %d; read one byte late %d, one byte early %d", name, real, set, late, early)
		if hooked != 1 || set != 5 || real != 5 || late != 0 || early != 0 {
			t.Errorf("%s: %d passes; %d of %d real, %d late, %d early; want 1 pass, 5 of 5, 0, 0", name, hooked, real, set, late, early)
		}
	}
}

// roomsEqual compares two room lists, with times to the millisecond.
func roomsEqual(a, b *TimelineRooms) bool { return roomsString(a) == roomsString(b) }

func roomsString(r *TimelineRooms) string {
	if r == nil {
		return "<nil>"
	}
	var buf bytes.Buffer
	for _, c := range r.Changes {
		ts := "-"
		if c.TimeSeconds != nil {
			ts = fmt.Sprintf("%.3f", *c.TimeSeconds)
		}
		fmt.Fprintf(&buf, "{%d %s %s %s %s %q} ", c.Tick, ts, c.Player, c.Via, c.Status, c.Room)
	}
	if r.Floors != nil {
		fmt.Fprintf(&buf, "floors %d", len(r.Floors))
	}
	return buf.String()
}
